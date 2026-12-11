package repository

import (
	"context"
	"testing"

	"github.com/fyom/fyom/internal/model"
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
