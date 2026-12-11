package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fyom/fyom/internal/middleware"
	"github.com/fyom/fyom/internal/playback"
	"github.com/fyom/fyom/internal/provider"
	"github.com/fyom/fyom/internal/repository"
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
