package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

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

	items, err := repo.GetContinueWatching(ctx, "u-1", 20, nil, "")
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

	items, err := repo.GetContinueWatching(ctx, "u-1", 20, nil, "")
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Empty(t, items[0].ShowTitle)
}

func TestContinueWatchingCapsAtTwentyNewestItems(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	repo := NewMediaRepository(db)

	userRepo := NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-1", Username: "alice", Password: "x", Role: "user"}))

	for i := 0; i < 21; i++ {
		id := fmt.Sprintf("movie-%02d", i)
		require.NoError(t, repo.Create(ctx, &model.MediaItem{
			ID: id, Type: "movie", Title: id, FilePath: "/movies/" + id + ".mkv",
			ProviderID: "local", LibraryID: "lib-1", Status: "available",
		}))
		require.NoError(t, repo.UpsertProgress(ctx, "u-1", id, 30, 600, false))
		ts := time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC).Format(time.RFC3339)
		_, err := db.ExecContext(ctx, `UPDATE watch_progress SET updated_at = ? WHERE media_item_id = ?`, ts, id)
		require.NoError(t, err)
	}

	items, err := repo.GetContinueWatching(ctx, "u-1", 20, nil, "")
	require.NoError(t, err)
	require.Len(t, items, 20)
	require.Equal(t, "movie-20", items[0].ID)
	require.Equal(t, "movie-01", items[19].ID)
}

func TestFinishProgressRemovesContinueWatching(t *testing.T) {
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

	require.NoError(t, repo.FinishProgress(ctx, "u-1", []string{"movie-1"}))
	progress, err := repo.GetProgress(ctx, "u-1", "movie-1")
	require.NoError(t, err)
	require.NotNil(t, progress)
	require.True(t, progress.Finished)
	require.Equal(t, 120, progress.Position)

	items, err := repo.GetContinueWatching(ctx, "u-1", 20, nil, "")
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestContinueWatchingShowIDFindsEpisodeOutsideHomeWindow(t *testing.T) {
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
		ID: "ep-old", Type: "episode", Title: "Older Episode", FilePath: "/shows/a/s01e02.mkv",
		ParentID: "show-1", Season: &season, Episode: &episode,
		ProviderID: "local", LibraryID: "lib-1", Status: "available",
	}))
	require.NoError(t, repo.UpsertProgress(ctx, "u-1", "ep-old", 120, 2400, false))
	_, err := db.ExecContext(ctx, `UPDATE watch_progress SET updated_at = ? WHERE media_item_id = ?`,
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339), "ep-old")
	require.NoError(t, err)

	for i := 0; i < 20; i++ {
		id := fmt.Sprintf("movie-%02d", i)
		require.NoError(t, repo.Create(ctx, &model.MediaItem{
			ID: id, Type: "movie", Title: id, FilePath: "/movies/" + id + ".mkv",
			ProviderID: "local", LibraryID: "lib-1", Status: "available",
		}))
		require.NoError(t, repo.UpsertProgress(ctx, "u-1", id, 30, 600, false))
		ts := time.Date(2026, 1, 1, 0, 1, i, 0, time.UTC).Format(time.RFC3339)
		_, err := db.ExecContext(ctx, `UPDATE watch_progress SET updated_at = ? WHERE media_item_id = ?`, ts, id)
		require.NoError(t, err)
	}

	home, err := repo.GetContinueWatching(ctx, "u-1", 20, nil, "")
	require.NoError(t, err)
	require.Len(t, home, 20)
	for _, item := range home {
		require.NotEqual(t, "ep-old", item.ID)
	}

	showItems, err := repo.GetContinueWatching(ctx, "u-1", 100, nil, "show-1")
	require.NoError(t, err)
	require.Len(t, showItems, 1)
	require.Equal(t, "ep-old", showItems[0].ID)
}
