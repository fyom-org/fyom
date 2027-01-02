package repository

import (
	"context"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

func seedStatusCatalog(t *testing.T) (context.Context, *UserMediaStatusRepository) {
	t.Helper()
	db := setupTestDB(t)
	ctx := context.Background()

	userRepo := NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-1", Username: "alice", Password: "x", Role: "user"}))

	mediaRepo := NewMediaRepository(db)
	statusRepo := NewUserMediaStatusRepository(db)
	mk := func(item *model.MediaItem) {
		item.ProviderID = "local"
		item.LibraryID = "lib-1"
		item.Status = "available"
		require.NoError(t, mediaRepo.Create(ctx, item))
	}
	setStatus := func(itemID, status string) {
		require.NoError(t, statusRepo.SetStatus(ctx, "u-1", itemID, status))
	}

	// show-watching: one watched, one watching, one unset episode.
	mk(&model.MediaItem{ID: "show-watching", Type: "show", Title: "Watching Show", FilePath: "/shows/watching"})
	mk(&model.MediaItem{ID: "e1", Type: "episode", Title: "E1", FilePath: "/shows/watching/e1.mkv", ParentID: "show-watching", Season: IntPtr(1), Episode: IntPtr(1), Aired: "2020-01-01"})
	mk(&model.MediaItem{ID: "e2", Type: "episode", Title: "E2", FilePath: "/shows/watching/e2.mkv", ParentID: "show-watching", Season: IntPtr(1), Episode: IntPtr(2), Aired: "2020-01-08"})
	mk(&model.MediaItem{ID: "e3", Type: "episode", Title: "E3", FilePath: "/shows/watching/e3.mkv", ParentID: "show-watching", Season: IntPtr(1), Episode: IntPtr(3), Aired: "2020-01-15"})
	setStatus("e1", "watched")
	setStatus("e2", "watching")

	// show-watched: every aired episode watched.
	mk(&model.MediaItem{ID: "show-watched", Type: "show", Title: "Watched Show", FilePath: "/shows/watched"})
	mk(&model.MediaItem{ID: "e4", Type: "episode", Title: "E4", FilePath: "/shows/watched/e4.mkv", ParentID: "show-watched", Season: IntPtr(1), Episode: IntPtr(1), Aired: "2020-02-01"})
	mk(&model.MediaItem{ID: "e5", Type: "episode", Title: "E5", FilePath: "/shows/watched/e5.mkv", ParentID: "show-watched", Season: IntPtr(1), Episode: IntPtr(2), Aired: "2020-02-08"})
	setStatus("e4", "watched")
	setStatus("e5", "watched")

	// show-want: explicit want_to_watch wins over a watching episode.
	mk(&model.MediaItem{ID: "show-want", Type: "show", Title: "Want Show", FilePath: "/shows/want"})
	mk(&model.MediaItem{ID: "e6", Type: "episode", Title: "E6", FilePath: "/shows/want/e6.mkv", ParentID: "show-want", Season: IntPtr(1), Episode: IntPtr(1), Aired: "2020-03-01"})
	setStatus("show-want", "want_to_watch")
	setStatus("e6", "watching")

	// show-dropped: explicit dropped wins over watched episodes.
	mk(&model.MediaItem{ID: "show-dropped", Type: "show", Title: "Dropped Show", FilePath: "/shows/dropped"})
	mk(&model.MediaItem{ID: "e7", Type: "episode", Title: "E7", FilePath: "/shows/dropped/e7.mkv", ParentID: "show-dropped", Season: IntPtr(1), Episode: IntPtr(1), Aired: "2020-04-01"})
	setStatus("show-dropped", "dropped")
	setStatus("e7", "watched")

	// show-future: unwatched future episode excluded from denominator.
	mk(&model.MediaItem{ID: "show-future", Type: "show", Title: "Future Show", FilePath: "/shows/future"})
	mk(&model.MediaItem{ID: "e8", Type: "episode", Title: "E8", FilePath: "/shows/future/e8.mkv", ParentID: "show-future", Season: IntPtr(1), Episode: IntPtr(1), Aired: "2020-05-01"})
	mk(&model.MediaItem{ID: "e9", Type: "episode", Title: "E9", FilePath: "/shows/future/e9.mkv", ParentID: "show-future", Season: IntPtr(1), Episode: IntPtr(2), Aired: "2099-01-01"})
	setStatus("e8", "watched")

	// Movies for pagination totals.
	for _, id := range []string{"m1", "m2", "m3"} {
		mk(&model.MediaItem{ID: id, Type: "movie", Title: "Movie " + id, FilePath: "/movies/" + id + ".mkv"})
		setStatus(id, "want_to_watch")
	}

	return ctx, statusRepo
}

func byStatusIDs(ctx context.Context, t *testing.T, repo *UserMediaStatusRepository, status string) []string {
	t.Helper()
	items, _, err := repo.GetItemsByStatus(ctx, "u-1", status, 100, 0, nil)
	require.NoError(t, err)
	return pagedIDs(items)
}

func TestGetItemsByStatusDerivedShows(t *testing.T) {
	ctx, repo := seedStatusCatalog(t)

	watching := byStatusIDs(ctx, t, repo, "watching")
	require.Contains(t, watching, "show-watching")
	require.NotContains(t, watching, "show-want")

	watched := byStatusIDs(ctx, t, repo, "watched")
	require.Contains(t, watched, "show-watched")
	require.Contains(t, watched, "show-future")
	require.NotContains(t, watched, "show-dropped")
	require.NotContains(t, watched, "show-watching")

	want := byStatusIDs(ctx, t, repo, "want_to_watch")
	require.Contains(t, want, "show-want")

	dropped := byStatusIDs(ctx, t, repo, "dropped")
	require.Contains(t, dropped, "show-dropped")
}

func TestExplicitShowWatchedDoesNotOverrideWatchingEpisodes(t *testing.T) {
	ctx, repo := seedStatusCatalog(t)
	require.NoError(t, repo.SetStatus(ctx, "u-1", "show-watching", "watched"))

	got, err := repo.GetShowEffectiveStatuses(ctx, "u-1", []string{"show-watching"})
	require.NoError(t, err)
	require.Equal(t, "watching", got["show-watching"])
}

func TestGetShowEffectiveStatuses(t *testing.T) {
	ctx, repo := seedStatusCatalog(t)

	got, err := repo.GetShowEffectiveStatuses(ctx, "u-1", []string{
		"show-watching", "show-watched", "show-want", "show-dropped", "show-future",
	})
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"show-watching": "watching",
		"show-watched":  "watched",
		"show-want":     "want_to_watch",
		"show-dropped":  "dropped",
		"show-future":   "watched",
	}, got)
}

func TestGetItemsByStatusPaginationAndLibraryFilter(t *testing.T) {
	ctx, repo := seedStatusCatalog(t)

	page1, total, err := repo.GetItemsByStatus(ctx, "u-1", "want_to_watch", 2, 0, nil)
	require.NoError(t, err)
	require.Equal(t, 4, total)
	require.Len(t, page1, 2)

	page2, total2, err := repo.GetItemsByStatus(ctx, "u-1", "want_to_watch", 2, 2, nil)
	require.NoError(t, err)
	require.Equal(t, 4, total2)
	require.Len(t, page2, 2)

	union := append(pagedIDs(page1), pagedIDs(page2)...)
	require.ElementsMatch(t, []string{"show-want", "m1", "m2", "m3"}, union)

	none, totalNone, err := repo.GetItemsByStatus(ctx, "u-1", "want_to_watch", 100, 0, []string{})
	require.NoError(t, err)
	require.Equal(t, 0, totalNone)
	require.Empty(t, none)

	otherLib, totalOther, err := repo.GetItemsByStatus(ctx, "u-1", "want_to_watch", 100, 0, []string{"no-such-lib"})
	require.NoError(t, err)
	require.Equal(t, 0, totalOther)
	require.Empty(t, otherLib)
}
