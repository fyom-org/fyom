package repository

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

func TestMediaSearchFTSMatchesLegacyLike(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	items := []model.MediaItem{
		{ID: "m1", Type: "movie", Title: "The Matrix Reloaded", SortTitle: "Matrix Reloaded, The", FilePath: "/m/1.mkv", LibraryID: "lib", Status: "available", Genres: `["Action"]`},
		{ID: "m2", Type: "movie", Title: "黑客帝国", SortTitle: "黑客帝国", FilePath: "/m/2.mkv", LibraryID: "lib", Status: "available", Genres: `["Sci-Fi"]`},
		{ID: "m3", Type: "movie", Title: "100% Real_Movie", SortTitle: "100% Real_Movie", FilePath: "/m/3.mkv", LibraryID: "lib", Status: "available"},
		{ID: "m4", Type: "movie", Title: "Amélie", SortTitle: "Amelie", FilePath: "/m/4.mkv", LibraryID: "lib", Status: "available", Genres: `["Drama"]`},
		{ID: "m5", Type: "movie", Title: "a b c", SortTitle: "", FilePath: "/m/5.mkv", LibraryID: "lib", Status: "available", Genres: `["Comedy"]`},
	}
	for i := range items {
		require.NoError(t, repo.Create(ctx, &items[i]))
	}

	cases := []struct {
		query string
		want  []string
	}{
		{query: "matrix", want: []string{"m1"}},
		{query: "THE MATRIX", want: []string{"m1"}},
		{query: "黑客", want: []string{"m2"}}, // short query: LIKE fallback
		{query: "黑客帝国", want: []string{"m2"}},
		{query: "你好", want: []string{}},
		{query: "100%", want: []string{"m3"}}, // wildcard syntax must stay literal-safe
		// Public library search keeps LIKE wildcard behavior: '_' matches
		// every non-empty title.
		{query: "_", want: []string{"m1", "m2", "m3", "m4", "m5"}},
		{query: "real_movie", want: []string{"m3"}},
		{query: "100% real_movie", want: []string{"m3"}},
		{query: "amélie", want: []string{"m4"}},
		{query: "Amé", want: []string{"m4"}},
		{query: "ab", want: []string{}},
		{query: "a b c", want: []string{"m5"}},
		{query: "no such title", want: []string{}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%q", tc.query), func(t *testing.T) {
			ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{Query: tc.query})
			require.Equal(t, len(tc.want), total)
			require.ElementsMatch(t, tc.want, ids)
		})
	}
}

func TestMediaSearchFTSIndexMaintainedByTriggers(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	item := &model.MediaItem{
		ID: "movie-1", Type: "movie", Title: "Before", SortTitle: "Before",
		FilePath: "/m/1.mkv", LibraryID: "lib", Status: "available",
	}
	require.NoError(t, repo.Create(ctx, item))

	// Raw SQL writes (importer, repair, tests) must maintain the index too.
	_, err := db.ExecContext(ctx,
		`UPDATE media_items SET title = ?, sort_title = ? WHERE id = ?`,
		"After Midnight", "Midnight, After", item.ID)
	require.NoError(t, err)

	ids, _ := listPagedIDs(ctx, t, repo, MediaListFilter{Query: "midnight"})
	require.Equal(t, []string{"movie-1"}, ids)
	ids, _ = listPagedIDs(ctx, t, repo, MediaListFilter{Query: "before"})
	require.Empty(t, ids)

	// Updating the public ID must move the mapping, not orphan the FTS row.
	_, err = db.ExecContext(ctx, `UPDATE media_items SET id = ? WHERE id = ?`, "movie-2", item.ID)
	require.NoError(t, err)
	ids, _ = listPagedIDs(ctx, t, repo, MediaListFilter{Query: "midnight"})
	require.Equal(t, []string{"movie-2"}, ids)
	var mappedID string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT item_id FROM media_search_documents WHERE item_id = ?`, "movie-2").Scan(&mappedID))
	require.Equal(t, "movie-2", mappedID)

	_, err = db.ExecContext(ctx, `DELETE FROM media_items WHERE id = ?`, "movie-2")
	require.NoError(t, err)

	var docCount, ftsCount int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM media_search_documents WHERE item_id = ?`, "movie-2").Scan(&docCount))
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM media_items_fts WHERE media_items_fts MATCH ?`, `"midnight"`).Scan(&ftsCount))
	require.Zero(t, docCount)
	require.Zero(t, ftsCount)
}

func TestMediaSearchFTSAndLikeOnlyReturnSameRows(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	items := []model.MediaItem{
		{ID: "m1", Type: "movie", Title: "The Matrix Reloaded", SortTitle: "Matrix Reloaded, The", FilePath: "/x/1", LibraryID: "lib-a", Status: "available", Genres: `["Action"]`},
		{ID: "m2", Type: "movie", Title: "黑客帝国", SortTitle: "黑客帝国", FilePath: "/x/2", LibraryID: "lib-a", Status: "available"},
		{ID: "m3", Type: "movie", Title: "你好世界", SortTitle: "", FilePath: "/x/3", LibraryID: "lib-b", Status: "available"},
		{ID: "m4", Type: "movie", Title: "Amélie", SortTitle: "Amelie", FilePath: "/x/4", LibraryID: "lib-b", Status: "available"},
		{ID: "m5", Type: "movie", Title: "Älg", SortTitle: "", FilePath: "/x/5", LibraryID: "lib-a", Status: "available"},
		{ID: "m6", Type: "movie", Title: "älg", SortTitle: "", FilePath: "/x/6", LibraryID: "lib-a", Status: "available"},
		{ID: "m7", Type: "movie", Title: "ÉCOLE", SortTitle: "", FilePath: "/x/7", LibraryID: "lib-a", Status: "available"},
		{ID: "m8", Type: "movie", Title: "École", SortTitle: "", FilePath: "/x/8", LibraryID: "lib-a", Status: "available"},
		{ID: "m9", Type: "movie", Title: "100% Real_Movie", SortTitle: "", FilePath: "/x/9", LibraryID: "lib-a", Status: "available"},
		{ID: "m10", Type: "movie", Title: `foo "bar" baz`, SortTitle: "", FilePath: "/x/10", LibraryID: "lib-a", Status: "available"},
		{ID: "m11", Type: "movie", Title: "a b c", SortTitle: "", FilePath: "/x/11", LibraryID: "lib-a", Status: "available"},
		{ID: "m12", Type: "movie", Title: "😀😀😀", SortTitle: "", FilePath: "/x/12", LibraryID: "lib-a", Status: "available"},
		{ID: "m13", Type: "movie", Title: "éclair", SortTitle: "", FilePath: "/x/13", LibraryID: "lib-a", Status: "available"},
	}
	for i := range items {
		require.NoError(t, repo.Create(ctx, &items[i]))
	}

	queries := []string{
		"matrix", "THE MATRIX", "The Mat", "black",
		"黑客", "黑客帝国", "你好", "你好世界",
		"Amélie", "amélie", "AMÉLIE", "Amé",
		"Älg", "älg", "ÄLG", "ÄL",
		"ÉCOLE", "école", "École", "ÉCO",
		"100%", "100% Real", "_", "real_movie",
		"a", "ab", "abc", "a b c", `foo "bar"`, `foo "bar`,
		"😀😀", "😀😀😀", "éc", "no such", "",
	}
	for _, query := range queries {
		t.Run(fmt.Sprintf("%q", query), func(t *testing.T) {
			filter := MediaListFilter{Query: query, AllowedLibraryIDs: []string{"lib-a", "lib-b"}}
			ftsItems, ftsTotal, err := repo.listPaged(ctx, 1, 100, filter, true)
			require.NoError(t, err)
			likeItems, likeTotal, err := repo.listPaged(ctx, 1, 100, filter, false)
			require.NoError(t, err)
			require.Equal(t, likeTotal, ftsTotal)
			require.Equal(t, pagedIDs(likeItems), pagedIDs(ftsItems))
		})
	}
}

func TestMediaSearchFTSQueryPlan(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	plan := func(where string, args []any) string {
		t.Helper()
		rows, err := db.QueryContext(ctx,
			"EXPLAIN QUERY PLAN SELECT COUNT(*) FROM media_items"+where, args...)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var details []string
		for rows.Next() {
			var id, parent, notUsed int
			var detail string
			require.NoError(t, rows.Scan(&id, &parent, &notUsed, &detail))
			details = append(details, detail)
		}
		require.NoError(t, rows.Err())
		return strings.Join(details, "\n")
	}

	where, args := buildMediaListWhere(MediaListFilter{Query: "matrix"}, true, true)
	require.Contains(t, plan(where, args), "VIRTUAL TABLE INDEX")

	where, args = buildMediaListWhere(MediaListFilter{Query: "matrix"}, true, false)
	require.NotContains(t, plan(where, args), "VIRTUAL TABLE INDEX")

	where, args = buildMediaListWhere(MediaListFilter{Query: "ab"}, true, true)
	require.NotContains(t, plan(where, args), "VIRTUAL TABLE INDEX")
}

func TestMediaSearchFallsBackWhenFTSUnavailable(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	for _, item := range []model.MediaItem{
		{ID: "a", Type: "movie", Title: "Alpha Adventure", FilePath: "/a", LibraryID: "lib", Status: "available", Genres: `["Action","Drama"]`},
		{ID: "b", Type: "movie", Title: "Beta", FilePath: "/b", LibraryID: "lib", Status: "available", Genres: `["Comedy"]`},
	} {
		require.NoError(t, repo.Create(ctx, &item))
	}
	_, err := db.ExecContext(ctx, `DROP TABLE media_items_fts`)
	require.NoError(t, err)

	items, total, err := repo.ListPaged(ctx, 1, 100, MediaListFilter{Query: "alpha"})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Equal(t, []string{"a"}, pagedIDs(items))

	genres, err := repo.DistinctGenres(ctx, MediaListFilter{Query: "alpha"})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"Action", "Drama"}, genres)
}

func TestMediaSearchFTSSurvivesVacuum(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	for i := range 10 {
		require.NoError(t, repo.Create(ctx, &model.MediaItem{
			ID: fmt.Sprintf("m%d", i), Type: "movie", Title: fmt.Sprintf("Vacuum Movie %d", i),
			FilePath: fmt.Sprintf("/m/%d.mkv", i), LibraryID: "lib", Status: "available",
		}))
	}
	_, err := db.ExecContext(ctx, `VACUUM`)
	require.NoError(t, err)

	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{Query: "vacuum movie"})
	require.Equal(t, 10, total)
	require.Len(t, ids, 10)
}

func TestCanUseMediaSearchFTS(t *testing.T) {
	cases := []struct {
		query string
		want  bool
	}{
		{"ab", false},
		{"abc", true},
		{"黑客", false},
		{"黑客帝国", true},
		{"100%", false},
		{"_", false},
		{"100% Real", false},
		{`foo "bar"`, true},
		{"a b c", true},
		{"😀😀", false},
		{"😀😀😀", true},
		{"a\x00b", false},
		{string([]byte{'a', 0xff, 'b'}), false},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, CanUseMediaSearchFTS(tc.query), "query=%q", tc.query)
	}
}

func TestIsMediaSearchFTSError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"missing fts", errors.New("SQL logic error: no such table: main.media_items_fts"), true},
		{"missing docs", errors.New("SQL logic error: no such table: main.media_search_documents"), true},
		{"fts syntax", errors.New("SQL logic error: fts5: syntax error near \"%\""), true},
		{"corrupt index", errors.New("database disk image is malformed (11)"), true},
		{"locked", errors.New("database is locked"), false},
		{"canceled", context.Canceled, false},
		{"wrapped canceled", fmt.Errorf("query: %w", context.Canceled), false},
		{"deadline", context.DeadlineExceeded, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, IsMediaSearchFTSError(tc.err))
		})
	}
}

func TestMediaSearchFTSMatchesLikeProperty(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	rng := rand.New(rand.NewPCG(7, 7))
	alphabet := []rune("abcXYZ019 .-\"'()[]{}!?,;:/\\|@#$&*+=<>\t\n中文字幕テスト한글😀éÉäÄß")
	randomText := func(maxLen int) string {
		n := rng.IntN(maxLen + 1)
		var b strings.Builder
		for range n {
			b.WriteRune(alphabet[rng.IntN(len(alphabet))])
		}
		return b.String()
	}

	for i := range 300 {
		title := randomText(24)
		sortTitle := randomText(16)
		require.NoError(t, repo.Create(ctx, &model.MediaItem{
			ID: fmt.Sprintf("rand-%d", i), Type: "movie", Title: title, SortTitle: sortTitle,
			FilePath: fmt.Sprintf("/rand/%d.mkv", i), LibraryID: "lib", Status: "available",
		}))
	}

	for range 400 {
		query := randomText(10)
		filter := MediaListFilter{Query: query, AllowedLibraryIDs: []string{"lib"}}
		ftsItems, ftsTotal, err := repo.listPaged(ctx, 1, 100, filter, true)
		require.NoError(t, err)
		likeItems, likeTotal, err := repo.listPaged(ctx, 1, 100, filter, false)
		require.NoError(t, err)
		require.Equal(t, likeTotal, ftsTotal, "query=%q", query)
		require.Equal(t, pagedIDs(likeItems), pagedIDs(ftsItems), "query=%q", query)
	}
}

func TestMediaSearchFTSCombinedWithFiltersAndFacets(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	for _, item := range []model.MediaItem{
		{ID: "a", Type: "movie", Title: "Alpha Adventure", FilePath: "/a", LibraryID: "lib-a", Status: "available", Genres: `["Action","Drama"]`},
		{ID: "b", Type: "movie", Title: "Alpha Beta", FilePath: "/b", LibraryID: "lib-b", Status: "available", Genres: `["Comedy"]`},
		{ID: "c", Type: "show", Title: "Another Alpha", FilePath: "/c", LibraryID: "lib-a", Status: "available", Genres: `["Action"]`},
	} {
		require.NoError(t, repo.Create(ctx, &item))
	}

	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{
		Query: "alpha", Genre: "action", AllowedLibraryIDs: []string{"lib-a"}, HideMissing: true,
	})
	require.Equal(t, 2, total)
	require.ElementsMatch(t, []string{"a", "c"}, ids)

	genres, err := repo.DistinctGenres(ctx, MediaListFilter{
		Query: "alpha", AllowedLibraryIDs: []string{"lib-a"},
	})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"Action", "Drama"}, genres)
}
