package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testS3Config = `{"bucket":"media","region":"us-east-1","access_key_id":"AKIATEST","secret_access_key":"topsecret-value","session_token":"session-token-value"}`

func setupProviderHandlerTest(t *testing.T) (*repository.DB, *repository.ProviderRepository, *AdminProviderHandler) {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	repo := repository.NewProviderRepository(db)
	return db, repo, NewAdminProviderHandler(repo, slog.Default())
}

func seedS3Provider(t *testing.T, repo *repository.ProviderRepository) *model.ProviderRecord {
	t.Helper()
	rec := &model.ProviderRecord{
		ID:          "wasabi-main",
		Type:        "s3",
		DisplayName: "Wasabi US-East",
		Config:      testS3Config,
		Enabled:     true,
	}
	require.NoError(t, repo.Create(context.Background(), rec))
	return rec
}

type providerListItem struct {
	ID           string `json:"id"`
	Config       string `json:"config"`
	ConfigValid  bool   `json:"config_valid"`
	ConfigError  string `json:"config_error"`
	ItemCount    int    `json:"item_count"`
	LibraryCount int    `json:"library_count"`
}

func decodeProviderList(t *testing.T, rec *httptest.ResponseRecorder) []providerListItem {
	t.Helper()
	var envelope struct {
		Data []providerListItem `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	return envelope.Data
}

func TestListProviders_RedactsSecretAndAnnotatesUsage(t *testing.T) {
	db, repo, handler := setupProviderHandlerTest(t)
	seedS3Provider(t, repo)

	// One library and one media item referencing the provider.
	libRepo := repository.NewLibraryRepository(db)
	lib := &model.Library{
		Name:           "Movies",
		Type:           "movie",
		SourcePath:     "/media/movies",
		ProviderID:     "wasabi-main",
		MetadataSource: "nfo",
	}
	require.NoError(t, libRepo.Create(context.Background(), lib))

	_, err := db.ExecContext(context.Background(),
		"INSERT INTO media_items (id, type, title, file_path, provider_id) VALUES (?, 'movie', ?, ?, 'wasabi-main')",
		"item-1", "Some Movie", "/media/movies/some.mkv")
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/providers", nil)
	rec := httptest.NewRecorder()
	handler.ListProviders(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	items := decodeProviderList(t, rec)
	var got *providerListItem
	for i := range items {
		if items[i].ID == "wasabi-main" {
			got = &items[i]
		}
	}
	require.NotNil(t, got, "wasabi-main provider must be listed")
	assert.Equal(t, "wasabi-main", got.ID)
	assert.NotContains(t, got.Config, "topsecret-value", "secret must never be echoed back")
	assert.NotContains(t, got.Config, "session-token-value", "session token must never be echoed back")
	assert.Contains(t, got.Config, `"********"`)
	assert.True(t, got.ConfigValid)
	assert.Empty(t, got.ConfigError)
	assert.Equal(t, 1, got.ItemCount)
	assert.Equal(t, 1, got.LibraryCount)
}

func TestUpdateProvider_KeepsSecretWhenSentinelSent(t *testing.T) {
	_, repo, handler := setupProviderHandlerTest(t)
	seedS3Provider(t, repo)

	body := strings.NewReader(`{"config":{"bucket":"other","region":"eu-west-1","access_key_id":"AKIATEST","secret_access_key":"********","session_token":"********"}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/providers/wasabi-main", body)
	req.SetPathValue("id", "wasabi-main")
	rec := httptest.NewRecorder()
	handler.UpdateProvider(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	stored, err := repo.GetByID(context.Background(), "wasabi-main")
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Contains(t, stored.Config, `"other"`)
	assert.Contains(t, stored.Config, "topsecret-value", "stored secret must be preserved")
	assert.Contains(t, stored.Config, "session-token-value", "stored session token must be preserved")

	// Partial update of display_name only must not touch config/enabled.
	req2 := httptest.NewRequest(http.MethodPut, "/api/v1/admin/providers/wasabi-main",
		strings.NewReader(`{"display_name":"Renamed"}`))
	req2.SetPathValue("id", "wasabi-main")
	rec2 := httptest.NewRecorder()
	handler.UpdateProvider(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code, rec2.Body.String())

	stored2, err := repo.GetByID(context.Background(), "wasabi-main")
	require.NoError(t, err)
	assert.Equal(t, "Renamed", stored2.DisplayName)
	assert.True(t, stored2.Enabled)
	assert.Contains(t, stored2.Config, "topsecret-value")
}

func TestCreateProvider_RejectsIncompleteS3Config(t *testing.T) {
	_, _, handler := setupProviderHandlerTest(t)

	body := strings.NewReader(`{"id":"bad-s3","type":"s3","display_name":"Bad","config":{"region":"us-east-1"},"enabled":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/providers", body)
	rec := httptest.NewRecorder()
	handler.CreateProvider(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "bucket")
}

func TestLocalProvider_CannotBeDeletedOrDisabled(t *testing.T) {
	_, repo, handler := setupProviderHandlerTest(t)
	require.NoError(t, repo.EnsureLocalProvider(context.Background()))

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/providers/local", nil)
	delReq.SetPathValue("id", "local")
	delRec := httptest.NewRecorder()
	handler.DeleteProvider(delRec, delReq)
	assert.Equal(t, http.StatusConflict, delRec.Code)

	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/providers/local",
		strings.NewReader(`{"enabled":false}`))
	putReq.SetPathValue("id", "local")
	putRec := httptest.NewRecorder()
	handler.UpdateProvider(putRec, putReq)
	assert.Equal(t, http.StatusConflict, putRec.Code)

	stored, err := repo.GetByID(context.Background(), "local")
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.True(t, stored.Enabled, "local provider must remain enabled")
}
