package handler

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedServeRoot points lib-allowed at root and inserts a media item whose
// file (and optionally poster) lives at the given paths. root_path is left
// empty so only the library source_path can authorize serving.
func seedServeRoot(t *testing.T, f *mediaAccessFixtures, root string) {
	t.Helper()
	_, err := f.db.ExecContext(context.Background(),
		`UPDATE libraries SET source_path = ? WHERE id = 'lib-allowed'`, root)
	require.NoError(t, err)
}

func insertServeItem(t *testing.T, f *mediaAccessFixtures, id, filePath, posterPath string) {
	t.Helper()
	_, err := f.db.ExecContext(context.Background(),
		`INSERT INTO media_items (id, type, title, file_path, poster_path, provider_id, library_id, status)
		 VALUES (?, 'movie', ?, ?, ?, 'local', 'lib-allowed', 'available')`,
		id, id, filePath, posterPath)
	require.NoError(t, err)
}

func writeServeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestServePath_RootEnforcement(t *testing.T) {
	t.Run("inside root is served", func(t *testing.T) {
		f := setupMediaAccessRouter(t)
		root := t.TempDir()
		file := filepath.Join(root, "movie.mkv")
		writeServeFile(t, file, "inside-bytes")
		seedServeRoot(t, f, root)
		insertServeItem(t, f, "serve-inside", file, "")

		rec := doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/serve-inside/stream"), f.normalToken, "")
		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), "inside-bytes")
	})

	t.Run("outside root is forbidden", func(t *testing.T) {
		f := setupMediaAccessRouter(t)
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "evil.mkv")
		writeServeFile(t, outside, "evil-bytes")
		seedServeRoot(t, f, root)
		insertServeItem(t, f, "serve-outside", outside, "")

		rec := doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/serve-outside/stream"), f.normalToken, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "evil-bytes")
	})

	t.Run("textual traversal out of root is forbidden", func(t *testing.T) {
		f := setupMediaAccessRouter(t)
		base := t.TempDir()
		root := filepath.Join(base, "inner")
		require.NoError(t, os.MkdirAll(root, 0o755))
		writeServeFile(t, filepath.Join(base, "secret.mkv"), "secret-bytes")
		seedServeRoot(t, f, root)
		insertServeItem(t, f, "serve-traversal", filepath.Join(root, "..", "secret.mkv"), "")

		rec := doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/serve-traversal/stream"), f.normalToken, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})

	t.Run("symlink escape from root is forbidden", func(t *testing.T) {
		f := setupMediaAccessRouter(t)
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "evil.mkv")
		writeServeFile(t, outside, "evil-bytes")
		link := filepath.Join(root, "link.mkv")
		require.NoError(t, os.Symlink(outside, link))
		seedServeRoot(t, f, root)
		insertServeItem(t, f, "serve-symlink-escape", link, "")

		rec := doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/serve-symlink-escape/stream"), f.normalToken, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "evil-bytes")
	})

	t.Run("symlinked library root still serves real files", func(t *testing.T) {
		f := setupMediaAccessRouter(t)
		realRoot := t.TempDir()
		file := filepath.Join(realRoot, "movie.mkv")
		writeServeFile(t, file, "via-real-root")
		linkRoot := filepath.Join(t.TempDir(), "linkroot")
		require.NoError(t, os.Symlink(realRoot, linkRoot))
		seedServeRoot(t, f, linkRoot)
		insertServeItem(t, f, "serve-via-link-root", file, "")
		insertServeItem(t, f, "serve-via-link-path", filepath.Join(linkRoot, "movie.mkv"), "")

		for _, id := range []string{"serve-via-link-root", "serve-via-link-path"} {
			rec := doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/"+id+"/stream"), f.normalToken, "")
			require.Equal(t, http.StatusOK, rec.Code, "id=%s body=%s", id, rec.Body.String())
			assert.Contains(t, rec.Body.String(), "via-real-root")
		}
	})

	t.Run("poster outside root is forbidden while stream serves", func(t *testing.T) {
		f := setupMediaAccessRouter(t)
		root := t.TempDir()
		file := filepath.Join(root, "movie.mkv")
		writeServeFile(t, file, "inside-bytes")
		poster := filepath.Join(t.TempDir(), "poster.jpg")
		writeServeFile(t, poster, "poster-bytes")
		seedServeRoot(t, f, root)
		insertServeItem(t, f, "serve-poster-outside", file, poster)

		rec := doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/serve-poster-outside/stream"), f.normalToken, "")
		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

		rec = doReq(t, f.router, http.MethodGet, f.presignURL("/api/v1/media/serve-poster-outside/poster"), f.normalToken, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})
}
