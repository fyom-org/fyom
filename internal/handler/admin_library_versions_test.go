package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CheckMissing must mark a missing default version and promote an
// available sibling, preserving the logical episode in listings.
func TestAdminCheckMissing_PromotesAvailableVersion(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	libRepo := repository.NewLibraryRepository(db)
	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, libRepo.Create(ctx, &model.Library{
		ID: "lib-1", Name: "Lib", Type: "show", ProviderID: "local",
		SourcePath: tmpDir, MetadataSource: "nfo",
	}))

	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "show-1", Type: "show", Title: "Show", FilePath: filepath.Join(tmpDir, "tvshow.nfo"),
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
	}))
	defaultPath := filepath.Join(tmpDir, "gone.mkv")
	siblingPath := filepath.Join(tmpDir, "here.mkv")
	require.NoError(t, os.WriteFile(siblingPath, []byte("video"), 0o644))
	season, episode := 1, 1
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "ep-default", Type: "episode", Title: "Episode", FilePath: defaultPath,
		ParentID: "show-1", Season: &season, Episode: &episode,
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
		VersionGroupID: "eg", VersionLabel: "2160p", VersionIsDefault: true,
	}))
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "ep-alt", Type: "episode", Title: "Episode", FilePath: siblingPath,
		ParentID: "show-1", Season: &season, Episode: &episode,
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
		VersionGroupID: "eg", VersionLabel: "1080p",
	}))

	h := NewAdminLibraryHandler(libRepo, nil, nil)
	h.SetMediaRepository(mediaRepo)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/libraries/lib-1/check-missing", nil)
	req.SetPathValue("id", "lib-1")
	rec := httptest.NewRecorder()
	h.CheckMissing(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	versions, err := mediaRepo.ListVersions(ctx, "eg")
	require.NoError(t, err)
	require.Len(t, versions, 2)
	assert.Equal(t, "ep-alt", versions[0].ID)
	assert.True(t, versions[0].VersionIsDefault)
	assert.Equal(t, "ep-default", versions[1].ID)
	assert.False(t, versions[1].VersionIsDefault)

	items, total, err := mediaRepo.ListPaged(ctx, 1, 20, repository.MediaListFilter{
		Type: "episode", AllowedLibraryIDs: []string{"lib-1"}, HideMissing: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "ep-alt", items[0].ID)
}
