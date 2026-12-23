package repository

import (
	"context"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

func TestMediaVersions_ListingVisibilityAndOrder(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	items := []*model.MediaItem{
		{
			ID: "p1", Type: "movie", Title: "Grouped", FilePath: "/m/movie-2160p.mkv",
			VersionGroupID: "p1", VersionLabel: "2160p", VersionIsDefault: true,
		},
		{
			ID: "p2", Type: "movie", Title: "Grouped", FilePath: "/m/movie-1080p.mkv",
			VersionGroupID: "p1", VersionLabel: "1080p",
		},
		{
			ID: "solo", Type: "movie", Title: "Solo", FilePath: "/m/solo.mkv",
		},
	}
	for _, item := range items {
		require.NoError(t, repo.Create(ctx, item))
	}

	// Listings hide non-default versions.
	listed, total, err := repo.ListPaged(ctx, 1, 100, MediaListFilter{Type: "movie", HideMissing: true})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.ElementsMatch(t, []string{"p1", "solo"}, pagedIDs(listed))

	// Group members come back in presentation order (2160p default first).
	versions, err := repo.ListVersions(ctx, "p1")
	require.NoError(t, err)
	require.Len(t, versions, 2)
	require.Equal(t, "p1", versions[0].ID)
	require.Equal(t, "2160p", versions[0].VersionLabel)
	require.True(t, versions[0].VersionIsDefault)
	require.Equal(t, "p2", versions[1].ID)
	require.Equal(t, "1080p", versions[1].VersionLabel)

	// Unknown group yields no versions.
	versions, err = repo.ListVersions(ctx, "no-such-group")
	require.NoError(t, err)
	require.Empty(t, versions)
}

func TestMediaVersions_SetDefaultTransfersStateAndKeepsOneVisibleRow(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	userRepo := NewUserRepository(db)
	ctx := context.Background()

	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-1", Username: "alice", Password: "x", Role: "user"}))
	require.NoError(t, repo.Create(ctx, &model.MediaItem{
		ID: "show", Type: "show", Title: "Show", FilePath: "/s/tvshow.nfo",
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
	}))
	season, episode := 1, 1
	for _, item := range []*model.MediaItem{
		{ID: "ep-default", Type: "episode", Title: "Episode", FilePath: "/s/e-2160p.mkv",
			ParentID: "show", Season: &season, Episode: &episode, Status: "available",
			ProviderID: "local", LibraryID: "lib-1", VersionGroupID: "eg", VersionLabel: "2160p", VersionIsDefault: true},
		{ID: "ep-alt", Type: "episode", Title: "Episode", FilePath: "/s/e-1080p.mkv",
			ParentID: "show", Season: &season, Episode: &episode, Status: "available",
			ProviderID: "local", LibraryID: "lib-1", VersionGroupID: "eg", VersionLabel: "1080p"},
	} {
		require.NoError(t, repo.Create(ctx, item))
	}
	require.NoError(t, repo.UpsertProgress(ctx, "u-1", "ep-default", 42, 100, false))
	require.NoError(t, NewUserMediaStatusRepository(db).SetStatus(ctx, "u-1", "ep-default", "watching"))

	require.NoError(t, repo.SetVersionGroupDefault(ctx, "eg", "ep-alt", "ep-default"))

	versions, err := repo.ListVersions(ctx, "eg")
	require.NoError(t, err)
	require.Len(t, versions, 2)
	require.Equal(t, "ep-alt", versions[0].ID)
	require.True(t, versions[0].VersionIsDefault)
	require.Equal(t, "ep-default", versions[1].ID)
	require.False(t, versions[1].VersionIsDefault)

	progress, err := repo.GetProgress(ctx, "u-1", "ep-alt")
	require.NoError(t, err)
	require.NotNil(t, progress)
	require.Equal(t, 42, progress.Position)
	old, err := repo.GetProgress(ctx, "u-1", "ep-default")
	require.NoError(t, err)
	require.Nil(t, old)

	status, err := NewUserMediaStatusRepository(db).GetStatus(ctx, "u-1", "ep-alt")
	require.NoError(t, err)
	require.Equal(t, "watching", status)
	oldStatus, err := NewUserMediaStatusRepository(db).GetStatus(ctx, "u-1", "ep-default")
	require.NoError(t, err)
	require.Equal(t, "none", oldStatus)

	eps, err := repo.GetEpisodesByShowID(ctx, "show")
	require.NoError(t, err)
	require.Len(t, eps, 1)
	require.Equal(t, "ep-alt", eps[0].ID)
}

func TestMediaVersions_VisibleRepresentativePrefersAvailableSibling(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	for _, item := range []*model.MediaItem{
		{ID: "m-default", Type: "movie", Title: "Movie", FilePath: "/m/2160p.mkv", Status: "missing",
			ProviderID: "local", LibraryID: "lib-1", VersionGroupID: "mg", VersionLabel: "2160p", VersionIsDefault: true},
		{ID: "m-alt", Type: "movie", Title: "Movie", FilePath: "/m/1080p.mkv", Status: "available",
			ProviderID: "local", LibraryID: "lib-1", VersionGroupID: "mg", VersionLabel: "1080p"},
	} {
		require.NoError(t, repo.Create(ctx, item))
	}

	items, total, err := repo.ListPaged(ctx, 1, 100, MediaListFilter{Type: "movie", HideMissing: true})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, "m-alt", items[0].ID)
}
