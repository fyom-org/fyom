package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/middleware"
	"github.com/fyom-org/fyom/internal/playback"
	"github.com/fyom-org/fyom/internal/provider"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupExternalPlayRouter builds a minimal router with the external
// playback endpoints mounted and a fake-player launcher whose argv is
// recorded to a file.
func setupExternalPlayRouter(t *testing.T, f *mediaAccessFixtures, withLauncher bool) (http.Handler, string) {
	t.Helper()

	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	script := filepath.Join(t.TempDir(), "fakempv")
	content := "#!/bin/sh\nprintf '%s\n' \"$@\" > '" + argvFile + "'\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))

	userRepo := repository.NewUserRepository(f.db)
	libRepo := repository.NewLibraryRepository(f.db)
	libPermRepo := repository.NewLibraryPermissionRepository(f.db)
	registry := provider.NewRegistry()
	registry.Register(provider.NewLocalProvider(f.signer))
	mh := NewMediaHandler(
		registry,
		f.db,
		repository.NewMediaRepository(f.db),
		repository.NewImportJobRepository(f.db),
		repository.NewProviderRepository(f.db),
		libRepo,
		repository.NewUserMediaStatusRepository(f.db),
		slog.Default(),
		&mockRefreshCoordinator{},
	)
	if withLauncher {
		svc := playback.NewService(playback.Config{Command: script}, libRepo, registry, slog.Default())
		mh.SetExternalLauncher(svc)
	}

	r := chi.NewRouter()
	r.Use(middleware.ErrorHandler())
	r.Group(func(r chi.Router) {
		r.Use(middleware.AuthMiddlewareWithUserRepo("test-secret", userRepo))
		r.Use(middleware.ResolvePermissions(libPermRepo))
		r.Get("/api/v1/media/external-players", mh.ListExternalPlayers)
		r.Post("/api/v1/media/{id}/external-play", mh.ExternalPlay)
		r.Get("/api/v1/media/{id}/status", mh.GetStatus)
	})
	return r, argvFile
}

func TestExternalPlay_LaunchesAndMarksWatching(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, argvFile := setupExternalPlayRouter(t, f, true)

	root := t.TempDir()
	file := filepath.Join(root, "movie.mkv")
	writeServeFile(t, file, "movie-bytes")
	seedServeRoot(t, f, root)
	insertServeItem(t, f, "ext-movie", file, "")

	rec := doReq(t, router, http.MethodPost, "/api/v1/media/ext-movie/external-play", f.adminToken, `{"player":"configured"}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	var resp struct {
		Data struct {
			Launched bool   `json:"launched"`
			Player   string `json:"player"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.True(t, resp.Data.Launched)
	assert.Equal(t, "mpv", resp.Data.Player)

	require.Eventually(t, func() bool {
		data, err := os.ReadFile(argvFile)
		if err != nil {
			return false
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		return len(lines) > 0 && lines[len(lines)-1] == file
	}, 5*time.Second, 10*time.Millisecond)

	// Launch performs the same status transition as in-page playback.
	rec = doReq(t, router, http.MethodGet, "/api/v1/media/ext-movie/status", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), "watching")
}

func TestExternalPlay_DeniedLibraryReturns404(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, _ := setupExternalPlayRouter(t, f, true)

	rec := doReq(t, router, http.MethodPost, "/api/v1/media/"+f.mediaDenied+"/external-play", f.normalToken, `{}`)
	requireDenied404(t, rec, "external play on denied library")
}

func TestExternalPlay_ShowIsNotPlayable(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, _ := setupExternalPlayRouter(t, f, true)

	rec := doReq(t, router, http.MethodPost, "/api/v1/media/"+f.showAllowed+"/external-play", f.adminToken, `{}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, "body=%s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), "playback_not_playable")
}

func TestExternalPlayers_ListAndNilLauncherGate(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, _ := setupExternalPlayRouter(t, f, true)

	rec := doReq(t, router, http.MethodGet, "/api/v1/media/external-players", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"configured"`)
	assert.Contains(t, rec.Body.String(), `"found":true`)
}

func TestExternalPlay_NilLauncherReturns404(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, _ := setupExternalPlayRouter(t, f, false)

	rec := doReq(t, router, http.MethodPost, "/api/v1/media/"+f.mediaAllowed+"/external-play", f.adminToken, `{}`)
	assert.Equal(t, http.StatusNotFound, rec.Code, "body=%s", rec.Body.String())
	rec = doReq(t, router, http.MethodGet, "/api/v1/media/external-players", f.adminToken, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, "body=%s", rec.Body.String())
}

// doReqFrom is doReq with a caller address: the external-player
// endpoints answer only the host, so tests need a LAN peer too.
func doReqFrom(t *testing.T, router http.Handler, method, path, token, body, remoteAddr, forwardedFor string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, path, reader)
	require.NoError(t, err)
	req.RemoteAddr = remoteAddr
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// A LAN client must not start players on the server's machine: the
// endpoints look absent from anywhere but the host.
func TestExternalPlay_RejectsLANClients(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, argvFile := setupExternalPlayRouter(t, f, true)

	for _, tc := range []struct {
		name         string
		remoteAddr   string
		forwardedFor string
	}{
		{"lan peer", "192.168.1.50:5555", ""},
		{"proxied", "127.0.0.1:5555", "203.0.113.9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doReqFrom(t, router, http.MethodGet, "/api/v1/media/external-players", f.adminToken, "", tc.remoteAddr, tc.forwardedFor)
			require.Equal(t, http.StatusNotFound, rec.Code, "body=%s", rec.Body.String())

			rec = doReqFrom(t, router, http.MethodPost, "/api/v1/media/"+f.mediaAllowed+"/external-play", f.adminToken, `{}`, tc.remoteAddr, tc.forwardedFor)
			require.Equal(t, http.StatusNotFound, rec.Code, "body=%s", rec.Body.String())
		})
	}
	_, err := os.Stat(argvFile)
	assert.True(t, os.IsNotExist(err), "a LAN request launched a player")
}

func TestExternalPlay_ServesTheHost(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, _ := setupExternalPlayRouter(t, f, true)

	for _, addr := range []string{"", "mygo:7", "127.0.0.1:1234", "[::1]:1234"} {
		rec := doReqFrom(t, router, http.MethodGet, "/api/v1/media/external-players", f.adminToken, "", addr, "")
		require.Equalf(t, http.StatusOK, rec.Code, "addr=%q body=%s", addr, rec.Body.String())
	}
}

func TestExternalPlay_EpisodeLaunches(t *testing.T) {
	f := setupMediaAccessRouter(t)
	router, argvFile := setupExternalPlayRouter(t, f, true)

	root := t.TempDir()
	file := filepath.Join(root, "ep.mkv")
	writeServeFile(t, file, "episode-bytes")
	seedServeRoot(t, f, root)
	_, err := f.db.ExecContext(context.Background(),
		`INSERT INTO media_items (id, type, title, file_path, provider_id, library_id, status, parent_id, season, episode)
		 VALUES (?, 'episode', ?, ?, 'local', 'lib-allowed', 'available', ?, 1, 1)`,
		"ext-episode", "ext-episode", file, f.showAllowed)
	require.NoError(t, err)

	rec := doReq(t, router, http.MethodPost, "/api/v1/media/ext-episode/external-play", f.adminToken, `{"player":"configured"}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	require.Eventually(t, func() bool {
		data, err := os.ReadFile(argvFile)
		if err != nil {
			return false
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		return len(lines) > 0 && lines[len(lines)-1] == file
	}, 5*time.Second, 10*time.Millisecond)
}
