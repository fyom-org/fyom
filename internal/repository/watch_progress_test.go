package repository

import (
	"context"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

func TestContinueWatchingIncludesParentShowTitle(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	repo := NewMediaRepository(db)

	userRepo := NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-1", Username: "alice", Password: "x", Role: "user"}))
	require.NoError(t, repo.Create(ctx, &model.MediaItem{
		ID: "show-1", Type: "show", Title: "A Show", FilePath: "/shows/a",
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
	}))
	season, episode := 1, 2
	require.NoError(t, repo.Create(ctx, &model.MediaItem{
		ID: "ep-1", Type: "episode", Title: "The Second Episode", FilePath: "/shows/a/s01e02.mkv",
		ParentID: "show-1", Season: &season, Episode: &episode,
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
	}))
	require.NoError(t, repo.UpsertProgress(ctx, "u-1", "ep-1", 120, 2400, false))

	items, err := repo.GetContinueWatching(ctx, "u-1", 20, nil)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "The Second Episode", items[0].Title)
	require.Equal(t, "A Show", items[0].ShowTitle)
}

func TestContinueWatchingShowTitleEmptyWithoutParent(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	repo := NewMediaRepository(db)

	userRepo := NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-1", Username: "alice", Password: "x", Role: "user"}))
	require.NoError(t, repo.Create(ctx, &model.MediaItem{
		ID: "movie-1", Type: "movie", Title: "A Movie", FilePath: "/movies/a.mkv",
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
	}))
	require.NoError(t, repo.UpsertProgress(ctx, "u-1", "movie-1", 120, 2400, false))

	items, err := repo.GetContinueWatching(ctx, "u-1", 20, nil)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Empty(t, items[0].ShowTitle)
}
