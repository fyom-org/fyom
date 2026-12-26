package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/config"
	"github.com/fyom-org/fyom/internal/middleware"
	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/provider"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/fyom-org/fyom/internal/service"
	"github.com/fyom-org/fyom/pkg/presign"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeTestToken(secret string) string {
	return makeTestTokenWithRole(secret, "user")
}

func makeTestTokenWithRole(secret, role string) string {
	claims := jwt.MapClaims{
		"sub":      "test-user-id",
		"username": "testuser",
		"role":     role,
		"iat":      time.Now().Unix(),
		"exp":      time.Now().Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, _ := token.SignedString([]byte(secret))
	return s
}

func setupTestRouter(t *testing.T) http.Handler {
	t.Helper()

	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	cfg := &config.Config{
		Auth: config.Auth{
			JWTSecret:   "test-secret",
			TokenExpiry: 24,
		},
	}

	r := chi.NewRouter()
	r.Use(middleware.ErrorHandler())

	mediaRepo := repository.NewMediaRepository(db)
	userRepo := repository.NewUserRepository(db)
	jobRepo := repository.NewImportJobRepository(db)
	providerRepo := repository.NewProviderRepository(db)
	settingRepo := repository.NewSystemSettingRepository(db)
	libRepo := repository.NewLibraryRepository(db)
	libPermRepo := repository.NewLibraryPermissionRepository(db)
	statusRepo := repository.NewUserMediaStatusRepository(db)

	require.NoError(t, userRepo.Create(context.Background(), &model.User{
		ID:       "test-user-id",
		Username: "testuser",
		Password: "hash",
		Role:     "user",
	}))

	healthHandler := NewHealthHandler("test", "abc123", "now", "go1.26")

	reg := provider.NewRegistry()
	reg.Register(provider.NewLocalProvider(presign.NewSigner("test-secret", 3600)))

	// Mock refresh coordinator for tests
	mockCoordinator := &mockRefreshCoordinator{}

	mediaHandler := NewMediaHandler(reg, db, mediaRepo, jobRepo, providerRepo, libRepo, statusRepo, slog.Default(), mockCoordinator)

	authHandler := NewAuthHandler(userRepo, libPermRepo, settingRepo, cfg.Auth.JWTSecret, cfg.Auth.TokenExpiry)

	r.Get("/api/v1/health", healthHandler.Health)
	r.Get("/api/v1/version", healthHandler.Version)
	r.Post("/api/v1/auth/login", authHandler.Login)
	r.Post("/api/v1/auth/register", authHandler.Register)

	r.Group(func(r chi.Router) {
		r.Use(middleware.AuthMiddlewareWithUserRepo(cfg.Auth.JWTSecret, userRepo))
		r.Get("/api/v1/library", mediaHandler.List)
		r.Get("/api/v1/library/{id}", mediaHandler.Get)
	})

	return r
}

func setupAdminMediaTestRouter(t *testing.T) (*repository.DB, *repository.MediaRepository, http.Handler) {
	t.Helper()

	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, repository.NewUserRepository(db).Create(context.Background(), &model.User{
		ID:       "test-user-id",
		Username: "testuser",
		Password: "hash",
		Role:     "admin",
	}))

	mediaRepo := repository.NewMediaRepository(db)
	adminRepo := repository.NewAdminRepository(db)
	settingRepo := repository.NewSystemSettingRepository(db)
	libPermRepo := repository.NewLibraryPermissionRepository(db)
	adminHandler := NewAdminHandler(adminRepo, mediaRepo, settingRepo, libPermRepo, repository.NewUserRepository(db), db)

	r := chi.NewRouter()
	r.Use(middleware.ErrorHandler())
	r.Route("/api/v1/admin", func(r chi.Router) {
		r.Use(middleware.AuthMiddleware("test-secret"))
		r.Use(middleware.RequireAdmin)
		r.Get("/import-jobs", adminHandler.ListImportJobs)
		r.Delete("/import-jobs", adminHandler.ClearFinishedImportJobs)
		r.Get("/media", adminHandler.ListMedia)
		r.Delete("/media/{id}", adminHandler.DeleteMedia)
		r.Get("/media/missing", adminHandler.ListMissing)
		r.Delete("/media/missing", adminHandler.DeleteMissing)
	})
	return db, mediaRepo, r
}

func setupAdminSecurityRouter(t *testing.T) (*repository.DB, *repository.UserRepository, *repository.LibraryRepository, http.Handler) {
	t.Helper()

	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	userRepo := repository.NewUserRepository(db)
	libRepo := repository.NewLibraryRepository(db)
	settingRepo := repository.NewSystemSettingRepository(db)
	libPermRepo := repository.NewLibraryPermissionRepository(db)
	adminRepo := repository.NewAdminRepository(db)
	providerRepo := repository.NewProviderRepository(db)
	mediaRepo := repository.NewMediaRepository(db)
	adminHandler := NewAdminHandler(adminRepo, mediaRepo, settingRepo, libPermRepo, userRepo, db)
	adminLibHandler := NewAdminLibraryHandler(libRepo, providerRepo, libPermRepo)
	authService := service.NewAuthService(userRepo, libPermRepo, "test-secret", 24)
	systemHandler := NewSystemHandler(settingRepo, authService, userRepo)

	r := chi.NewRouter()
	r.Use(middleware.ErrorHandler())
	r.Post("/api/v1/system/initialize", systemHandler.Initialize)
	r.Route("/api/v1/admin", func(r chi.Router) {
		r.Use(middleware.AuthMiddlewareWithUserRepo("test-secret", userRepo))
		r.Use(middleware.RequireAdmin)
		r.Post("/libraries", adminLibHandler.Create)
		r.Get("/stats", adminHandler.GetStats)
	})
	return db, userRepo, libRepo, r
}

// mockRefreshCoordinator implements RefreshCoordinator for testing.
type mockRefreshCoordinator struct {
	running map[string]bool
	mu      sync.Mutex
}

func (m *mockRefreshCoordinator) TryStart(libraryID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running == nil {
		m.running = make(map[string]bool)
	}
	if m.running[libraryID] {
		return false
	}
	m.running[libraryID] = true
	return true
}

func (m *mockRefreshCoordinator) Finish(libraryID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running != nil {
		delete(m.running, libraryID)
	}
}

func TestHealthHandler_Health(t *testing.T) {
	router := setupTestRouter(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(0), resp["code"])
	assert.Equal(t, "ok", resp["message"])
}

func TestHealthHandler_Version(t *testing.T) {
	router := setupTestRouter(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/version", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "test", data["version"])
	assert.Equal(t, "abc123", data["git_commit"])
}

func TestMediaHandler_ListEmpty(t *testing.T) {
	router := setupTestRouter(t)
	token := makeTestToken("test-secret")

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/library", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]interface{})
	items := data["items"].([]interface{})
	assert.Equal(t, 0, len(items))
}

func TestMediaHandler_GetNotFound(t *testing.T) {
	router := setupTestRouter(t)
	token := makeTestToken("test-secret")

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/library/non-existent", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(w, req)

	assert.Equal(t, 404, w.Code)
}

func TestAdminListMedia_ReturnsItemsAfterImporterSchemaExpansion(t *testing.T) {
	_, mediaRepo, router := setupAdminMediaTestRouter(t)

	item := &model.MediaItem{
		ID:             "admin-media-expanded-schema",
		Type:           "movie",
		Title:          "Admin Media Expanded Schema",
		SortTitle:      "admin media expanded schema",
		FilePath:       "/media/Admin Media Expanded Schema/movie.mkv",
		RootPath:       "/media/Admin Media Expanded Schema",
		PrimaryPath:    "/media/Admin Media Expanded Schema/movie.mkv",
		NFOPath:        "/media/Admin Media Expanded Schema/movie.nfo",
		MetadataSource: "nfo",
		ProviderID:     "local",
		LibraryID:      "lib-admin-media",
		Status:         "available",
	}
	require.NoError(t, mediaRepo.Create(context.Background(), item))

	w := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "/api/v1/admin/media?limit=20", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	router.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items []model.MediaItem `json:"items"`
			Total int               `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, 0, resp.Code)
	require.Len(t, resp.Data.Items, 1)
	assert.Equal(t, 1, resp.Data.Total)
	assert.Equal(t, item.ID, resp.Data.Items[0].ID)
	assert.Equal(t, item.Title, resp.Data.Items[0].Title)
	assert.Equal(t, item.Type, resp.Data.Items[0].Type)
}

func TestAdminListMedia_ResponseIncludesNewPathFields(t *testing.T) {
	_, mediaRepo, router := setupAdminMediaTestRouter(t)

	item := &model.MediaItem{
		ID:             "admin-media-path-fields",
		Type:           "episode",
		Title:          "Path Fields Episode",
		FilePath:       "/media/Show/Season 01/episode.mkv",
		RootPath:       "/media/Show",
		PrimaryPath:    "/media/Show/Season 01/episode.mkv",
		NFOPath:        "/media/Show/Season 01/episode.nfo",
		MetadataSource: "nfo",
		ProviderID:     "local",
		LibraryID:      "lib-admin-media-paths",
		Status:         "available",
	}
	require.NoError(t, mediaRepo.Create(context.Background(), item))

	w := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "/api/v1/admin/media?limit=20", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	router.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)
	var resp struct {
		Data struct {
			Items []model.MediaItem `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Data.Items, 1)
	got := resp.Data.Items[0]
	assert.Equal(t, item.RootPath, got.RootPath)
	assert.Equal(t, item.PrimaryPath, got.PrimaryPath)
	assert.Equal(t, item.NFOPath, got.NFOPath)
	assert.Equal(t, item.FilePath, got.FilePath)
	assert.Equal(t, item.Title, got.Title)
	assert.Equal(t, item.Type, got.Type)
}

func TestAdminListMedia_WithRealImportedData_NoLongerReturnsEmpty(t *testing.T) {
	db, _, router := setupAdminMediaTestRouter(t)
	ctx := context.Background()

	libRepo := repository.NewLibraryRepository(db)
	lib := &model.Library{
		Name:           "Admin Media Real Import",
		Type:           "movie",
		SourcePath:     filepath.Join(t.TempDir(), "library"),
		ProviderID:     "local",
		MetadataSource: "nfo",
	}
	require.NoError(t, libRepo.Create(ctx, lib))
	require.NoError(t, os.MkdirAll(lib.SourcePath, 0755))

	movieDir := filepath.Join(lib.SourcePath, "Imported Movie (2024)")
	require.NoError(t, os.MkdirAll(movieDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(movieDir, "movie.nfo"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Imported Movie</title>
  <year>2024</year>
  <plot>Real import regression fixture.</plot>
  <genre>Drama</genre>
  <uniqueid type="imdb">tt0000002</uniqueid>
</movie>`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(movieDir, "movie.mkv"), []byte(""), 0644))

	jobRepo := repository.NewImportJobRepository(db)
	importer := service.NewImporter(service.NewLocalImportFS(), "local", db, repository.NewMediaRepository(db), jobRepo)
	importer.SetLibraryID(lib.ID)
	job, err := importer.ImportRequest(ctx, lib.SourcePath)
	require.NoError(t, err)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		stored, err := jobRepo.Get(ctx, job.ID)
		require.NoError(t, err)
		if stored != nil && stored.Status == "done" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	stored, err := jobRepo.Get(ctx, job.ID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, "done", stored.Status)

	w := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "/api/v1/admin/media?limit=20", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	router.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)
	var resp struct {
		Data struct {
			Items []model.MediaItem `json:"items"`
			Total int               `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.NotEmpty(t, resp.Data.Items)
	assert.Equal(t, 1, resp.Data.Total)
	assert.Equal(t, "movie", resp.Data.Items[0].Type)
	assert.NotEmpty(t, resp.Data.Items[0].RootPath)
	assert.NotEmpty(t, resp.Data.Items[0].PrimaryPath)
	assert.NotEmpty(t, resp.Data.Items[0].NFOPath)
}

// seedAdminMediaItem creates an item with a controlled created_at so
// ListMedia ordering assertions are deterministic (Create stamps now).
func seedAdminMediaItem(t *testing.T, db *repository.DB, repo *repository.MediaRepository, item *model.MediaItem, createdAt string) {
	t.Helper()
	require.NoError(t, repo.Create(context.Background(), item))
	_, err := db.ExecContext(context.Background(), "UPDATE media_items SET created_at = ? WHERE id = ?", createdAt, item.ID)
	require.NoError(t, err)
}

func newAdminMediaItem(id, typ, title string) *model.MediaItem {
	return &model.MediaItem{
		ID:             id,
		Type:           typ,
		Title:          title,
		SortTitle:      title,
		FilePath:       "/media/" + id + ".mkv",
		RootPath:       "/media/" + id,
		PrimaryPath:    "/media/" + id + ".mkv",
		MetadataSource: "nfo",
		ProviderID:     "local",
		LibraryID:      "lib-1",
		Status:         "available",
	}
}

func getAdminMedia(t *testing.T, _ *repository.DB, router http.Handler, path string) (int, []adminMediaItem, int, int, int) {
	t.Helper()
	w := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "/api/v1/admin/media?"+path, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		return w.Code, nil, 0, 0, 0
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Items      []adminMediaItem `json:"items"`
			Total      int              `json:"total"`
			Page       int              `json:"page"`
			Limit      int              `json:"limit"`
			TotalPages int              `json:"total_pages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, 0, resp.Code)
	require.NotNil(t, resp.Data.Items, "items must encode as [] not null")
	return w.Code, resp.Data.Items, resp.Data.Total, resp.Data.Limit, resp.Data.TotalPages
}

func TestAdminListMedia_GroupsEpisodesUnderShowAcrossPages(t *testing.T) {
	db, repo, router := setupAdminMediaTestRouter(t)

	seedAdminMediaItem(t, db, repo, newAdminMediaItem("show-1", "show", "Grouped Show"), "2024-01-01T00:00:00Z")
	ep2 := newAdminMediaItem("ep-2", "episode", "Second")
	ep2.ParentID, ep2.Season, ep2.Episode = "show-1", repository.IntPtr(1), repository.IntPtr(2)
	seedAdminMediaItem(t, db, repo, ep2, "2024-01-02T00:00:00Z")
	ep1 := newAdminMediaItem("ep-1", "episode", "First")
	ep1.ParentID, ep1.Season, ep1.Episode = "show-1", repository.IntPtr(1), repository.IntPtr(1)
	seedAdminMediaItem(t, db, repo, ep1, "2024-01-03T00:00:00Z")
	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-1", "movie", "Some Movie"), "2024-01-04T00:00:00Z")
	orphan := newAdminMediaItem("ep-orphan", "episode", "Orphan Episode")
	seedAdminMediaItem(t, db, repo, orphan, "2024-01-05T00:00:00Z")

	// Roots are movie, orphan episode, show: episodes of show-1 must not
	// consume page slots even though they were created after the show.
	code, items, total, _, totalPages := getAdminMedia(t, db, router, "limit=2&page=1&sort=created_at_desc")
	require.Equal(t, 200, code)
	assert.Equal(t, 3, total)
	assert.Equal(t, 2, totalPages)
	require.Len(t, items, 2)
	assert.Equal(t, "ep-orphan", items[0].ID)
	assert.Equal(t, "movie-1", items[1].ID)

	code, items, total, _, _ = getAdminMedia(t, db, router, "limit=2&page=2&sort=created_at_desc")
	require.Equal(t, 200, code)
	assert.Equal(t, 3, total)
	require.Len(t, items, 1)
	show := items[0]
	assert.Equal(t, "show-1", show.ID)
	assert.Equal(t, 2, show.EpisodeCount)
	require.Len(t, show.Episodes, 2)
	// Episodes attach in season/episode order, not creation order.
	assert.Equal(t, "ep-1", show.Episodes[0].ID)
	assert.Equal(t, "ep-2", show.Episodes[1].ID)
}

func TestAdminListMedia_EpisodeModeIsFlatWithParentTitle(t *testing.T) {
	db, repo, router := setupAdminMediaTestRouter(t)

	seedAdminMediaItem(t, db, repo, newAdminMediaItem("show-1", "show", "Parent Show"), "2024-01-01T00:00:00Z")
	ep := newAdminMediaItem("ep-1", "episode", "Child Episode")
	ep.ParentID, ep.Season, ep.Episode = "show-1", repository.IntPtr(2), repository.IntPtr(3)
	seedAdminMediaItem(t, db, repo, ep, "2024-01-02T00:00:00Z")

	code, items, total, _, _ := getAdminMedia(t, db, router, "type=episode&limit=20")
	require.Equal(t, 200, code)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "episode", items[0].Type)
	assert.Equal(t, "Parent Show", items[0].ParentTitle)
	assert.Equal(t, 0, items[0].EpisodeCount)
	assert.Empty(t, items[0].Episodes)
}

func TestAdminListMedia_SearchMatchesEpisodesAndEscapesWildcards(t *testing.T) {
	db, repo, router := setupAdminMediaTestRouter(t)

	seedAdminMediaItem(t, db, repo, newAdminMediaItem("show-1", "show", "Alpha Show"), "2024-01-01T00:00:00Z")
	ep1 := newAdminMediaItem("ep-1", "episode", "Alpha Pilot")
	ep1.ParentID, ep1.Season, ep1.Episode = "show-1", repository.IntPtr(1), repository.IntPtr(1)
	seedAdminMediaItem(t, db, repo, ep1, "2024-01-02T00:00:00Z")
	ep2 := newAdminMediaItem("ep-2", "episode", "Beta Finale")
	ep2.ParentID, ep2.Season, ep2.Episode = "show-1", repository.IntPtr(1), repository.IntPtr(2)
	seedAdminMediaItem(t, db, repo, ep2, "2024-01-03T00:00:00Z")
	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-pct", "movie", "100% Real"), "2024-01-04T00:00:00Z")
	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-plain", "movie", "Other Film"), "2024-01-05T00:00:00Z")

	// Episode-title search surfaces the parent show with only the match.
	code, items, total, _, _ := getAdminMedia(t, db, router, "q=Beta&limit=20")
	require.Equal(t, 200, code)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "show-1", items[0].ID)
	assert.Equal(t, 1, items[0].EpisodeCount)
	require.Len(t, items[0].Episodes, 1)
	assert.Equal(t, "ep-2", items[0].Episodes[0].ID)

	// Show-title search attaches all episodes.
	_, items, total, _, _ = getAdminMedia(t, db, router, "q=Alpha&limit=20")
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, 2, items[0].EpisodeCount)

	// % and _ are literals, not LIKE wildcards.
	_, items, total, _, _ = getAdminMedia(t, db, router, "q=%25&limit=20")
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "movie-pct", items[0].ID)

	_, items, total, _, _ = getAdminMedia(t, db, router, "q=_&limit=20")
	assert.Equal(t, 0, total)
	assert.Empty(t, items)
}

func TestAdminListMedia_ValidationLimitClampAndTitleSort(t *testing.T) {
	db, repo, router := setupAdminMediaTestRouter(t)

	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-z", "movie", "Zulu"), "2024-01-01T00:00:00Z")
	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-a", "movie", "alpha"), "2024-01-02T00:00:00Z")

	for _, path := range []string{"type=bogus", "sort=bogus", "page=abc", "page=0", "limit=abc", "limit=-1"} {
		code, _, _, _, _ := getAdminMedia(t, db, router, path)
		assert.Equal(t, http.StatusBadRequest, code, "path %s", path)
	}

	code, _, _, limit, _ := getAdminMedia(t, db, router, "limit=500")
	require.Equal(t, 200, code)
	assert.Equal(t, 100, limit)

	_, items, _, _, _ := getAdminMedia(t, db, router, "sort=title_asc&limit=20")
	require.Len(t, items, 2)
	assert.Equal(t, "movie-a", items[0].ID)
	assert.Equal(t, "movie-z", items[1].ID)
}

func TestAdminDeleteMedia_RemovesWatchProgress(t *testing.T) {
	db, repo, router := setupAdminMediaTestRouter(t)
	ctx := context.Background()

	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-1", "movie", "Watched Movie"), "2024-01-01T00:00:00Z")
	seedAdminMediaItem(t, db, repo, newAdminMediaItem("show-1", "show", "Watched Show"), "2024-01-02T00:00:00Z")
	ep := newAdminMediaItem("ep-1", "episode", "Watched Episode")
	ep.ParentID, ep.Season, ep.Episode = "show-1", repository.IntPtr(1), repository.IntPtr(1)
	seedAdminMediaItem(t, db, repo, ep, "2024-01-03T00:00:00Z")

	for _, id := range []string{"movie-1", "ep-1", "show-1"} {
		_, err := db.ExecContext(ctx, "INSERT INTO watch_progress (user_id, media_item_id, position, duration, finished, updated_at) VALUES ('test-user-id', ?, 10, 100, 0, '2024-01-04T00:00:00Z')", id)
		require.NoError(t, err)
	}

	deleteMedia := func(id string) int {
		w := httptest.NewRecorder()
		req, err := http.NewRequest(http.MethodDelete, "/api/v1/admin/media/"+id, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
		router.ServeHTTP(w, req)
		return w.Code
	}
	progressCount := func(id string) int {
		var n int
		require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM watch_progress WHERE media_item_id = ?", id).Scan(&n))
		return n
	}

	// watch_progress has no ON DELETE CASCADE: a single delete must
	// clean it up or the FK constraint rejects the delete outright.
	assert.Equal(t, http.StatusNoContent, deleteMedia("movie-1"))
	assert.Equal(t, 0, progressCount("movie-1"))
	got, err := repo.Get(ctx, "movie-1")
	require.NoError(t, err)
	assert.Nil(t, got)

	assert.Equal(t, http.StatusNoContent, deleteMedia("ep-1"))
	assert.Equal(t, 0, progressCount("ep-1"))

	assert.Equal(t, http.StatusNoContent, deleteMedia("show-1"))
	assert.Equal(t, 0, progressCount("show-1"))
}

func TestAdminRequest_WithTokenForDeletedOrMissingUser_IsRejected(t *testing.T) {
	db, userRepo, libRepo, router := setupAdminSecurityRouter(t)
	ctx := context.Background()

	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "test-user-id", Username: "admin", Password: "hash", Role: "admin"}))
	token := makeTestTokenWithRole("test-secret", "admin")
	_, err := db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", "test-user-id")
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req, err := http.NewRequest("POST", "/api/v1/admin/libraries", strings.NewReader(`{"name":"Missing User Library","type":"movie","provider_id":"local","source_path":"/tmp/media"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, 401, w.Code)
	libs, err := libRepo.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, libs)
}

func TestAdminRequest_WithStaleToken_AfterDBReset_IsRejected(t *testing.T) {
	db, userRepo, libRepo, router := setupAdminSecurityRouter(t)
	ctx := context.Background()

	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "test-user-id", Username: "admin", Password: "hash", Role: "admin"}))
	token := makeTestTokenWithRole("test-secret", "admin")
	_, err := db.ExecContext(ctx, "DELETE FROM users")
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req, err := http.NewRequest("POST", "/api/v1/admin/libraries", strings.NewReader(`{"name":"Reset DB Library","type":"movie","provider_id":"local","source_path":"/tmp/media"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, 401, w.Code)
	libs, err := libRepo.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, libs)
}

func TestAdminRequest_RequiresCurrentDBAdminRole_NotJustTokenClaim(t *testing.T) {
	db, userRepo, libRepo, router := setupAdminSecurityRouter(t)
	ctx := context.Background()

	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "test-user-id", Username: "admin", Password: "hash", Role: "admin"}))
	token := makeTestTokenWithRole("test-secret", "admin")
	_, err := db.ExecContext(ctx, "UPDATE users SET role = 'user' WHERE id = ?", "test-user-id")
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req, err := http.NewRequest("POST", "/api/v1/admin/libraries", strings.NewReader(`{"name":"Downgraded Library","type":"movie","provider_id":"local","source_path":"/tmp/media"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, 403, w.Code)
	libs, err := libRepo.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, libs)
}

func TestSetupMode_DoesNotAcceptOrphanedAdminToken(t *testing.T) {
	_, _, _, router := setupAdminSecurityRouter(t)
	token := makeTestTokenWithRole("test-secret", "admin")

	w := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "/api/v1/admin/stats", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(w, req)
	assert.Equal(t, 401, w.Code)

	w = httptest.NewRecorder()
	req, err = http.NewRequest("POST", "/api/v1/system/initialize", strings.NewReader(`{"username":"setup-admin","password":"setup-password","allow_registration":false}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	assert.Equal(t, 200, w.Code)

	w = httptest.NewRecorder()
	req, err = http.NewRequest("GET", "/api/v1/admin/stats", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(w, req)
	assert.Equal(t, 401, w.Code)
}

func TestImportJobStatusResponse_IncludesImportSummary(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	jobRepo := repository.NewImportJobRepository(db)
	job, err := jobRepo.Create(context.Background(), "/tmp/source", "lib-1")
	require.NoError(t, err)
	require.NoError(t, jobRepo.UpdateProgress(context.Background(), job.ID, 4, 2, "running", "importing"))

	summary := &model.ImportSummary{
		ScannedFiles:  7,
		ImportedItems: 3,
		UpdatedItems:  1,
		SkippedFiles:  2,
		ParseWarnings: []string{"bad.nfo: malformed XML"},
		Duration:      1234 * time.Millisecond,
	}
	require.NoError(t, jobRepo.UpdateSummary(context.Background(), job.ID, summary))

	claims := jwt.MapClaims{
		"sub":      "test-user-id",
		"username": "testuser",
		"role":     "admin",
		"iat":      time.Now().Unix(),
		"exp":      time.Now().Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte("test-secret"))
	require.NoError(t, err)

	r := chi.NewRouter()
	mediaHandler := NewMediaHandler(nil, db, nil, jobRepo, nil, nil, nil, slog.Default(), &mockRefreshCoordinator{})
	r.Group(func(r chi.Router) {
		r.Use(middleware.AuthMiddleware("test-secret"))
		r.Get("/api/v1/library/jobs/{id}", mediaHandler.GetJob)
	})

	w := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "/api/v1/library/jobs/"+job.ID, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+signed)
	r.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	dataBytes, err := json.Marshal(resp["data"])
	require.NoError(t, err)
	var got model.ImportJob
	require.NoError(t, json.Unmarshal(dataBytes, &got))

	assert.Equal(t, job.ID, got.ID)
	assert.Equal(t, summary.ScannedFiles, got.ScannedFiles)
	assert.Equal(t, summary.ImportedItems, got.ImportedItems)
	assert.Equal(t, summary.UpdatedItems, got.UpdatedItems)
	assert.Equal(t, summary.SkippedFiles, got.SkippedFiles)
	assert.Equal(t, summary.ParseWarnings, got.ParseWarnings)
	assert.Equal(t, summary.Duration.Milliseconds(), got.DurationMS)
	assert.Equal(t, 4, got.TotalItems)
	assert.Equal(t, 2, got.DoneItems)
	assert.Equal(t, "importing", got.Stage)
	assert.Equal(t, 50, got.Progress)
}
