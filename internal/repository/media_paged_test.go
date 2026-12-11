package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/fyom/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

// seedPagedCatalog inserts a fixed catalog exercising every JSON-column
// filter plus the legacy shapes importers/hand-edited DBs produce:
// NULL columns, empty strings, whitespace-padded values, and malformed
// or wrong-type JSON.
func seedPagedCatalog(t *testing.T) (*MediaRepository, context.Context) {
	t.Helper()
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	items := []model.MediaItem{
		{
			ID: "a", Type: "movie", Title: "Alpha", FilePath: "/movies/alpha.mkv",
			Genres:            `["Action","Drama"]`,
			Studios:           `["Studio A"]`,
			Countries:         `["US"]`,
			Directors:         `["Dee Director"]`,
			Credits:           `["Writer One"]`,
			Tags:              `["classic"]`,
			Actors:            `[{"name":"Ada Lovelace","type":"Actor","sort_order":0},{"name":"Bob","type":"Director","sort_order":1},{"name":"Grace Guest","type":"GuestStar","sort_order":2}]`,
			UniqueIDs:         `{"imdb":"tt0000001","tmdb":"101"}`,
			SubtitleLanguages: `["eng","spa"]`,
		},
		{
			ID: "b", Type: "movie", Title: "Beta", FilePath: "/movies/beta.mkv",
			Genres:            `["action","Comedy"]`,
			Actors:            `[{"name":"Ada Lovelace","type":"Actor","sort_order":0}]`,
			UniqueIDs:         `{"imdb":"tt0000002"}`,
			SubtitleLanguages: `["eng"]`,
		},
		{
			ID: "c", Type: "movie", Title: "Gamma", FilePath: "/movies/gamma.mkv",
			Genres:            `["Drama"]`,
			Actors:            `[{"name":"Cyd Charisse","type":"Actor","sort_order":0}]`,
			UniqueIDs:         `{"tmdb":"303"}`,
			SubtitleLanguages: `["fra"]`,
		},
		{
			ID: "d", Type: "movie", Title: "Delta", FilePath: "/movies/delta.mkv",
			Genres: `["Comedy"]`,
		},
		{
			ID: "g", Type: "movie", Title: "Whitespace", FilePath: "/movies/whitespace.mkv",
			Genres: `["  Drama  ",""]`,
		},
		{
			ID: "f", Type: "movie", Title: "Malformed", FilePath: "/movies/malformed.mkv",
			Genres:            `not-json`,
			Studios:           `42`,
			Actors:            `{broken`,
			UniqueIDs:         `["imdb"]`,
			SubtitleLanguages: `{"eng":true}`,
		},
	}
	for i := range items {
		require.NoError(t, repo.Create(ctx, &items[i]))
	}

	// Legacy row: every JSON column NULL (written by older importers).
	_, err := db.ExecContext(ctx,
		`INSERT INTO media_items (id, type, title, file_path, provider_id, library_id, status)
		 VALUES ('e', 'movie', 'Legacy', '/movies/legacy.mkv', 'local', 'default', 'available')`)
	require.NoError(t, err)

	return repo, ctx
}

func pagedIDs(items []model.MediaItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}

func listPagedIDs(ctx context.Context, t *testing.T, repo *MediaRepository, filter MediaListFilter) ([]string, int) {
	t.Helper()
	items, total, err := repo.ListPaged(ctx, 1, 100, filter)
	require.NoError(t, err)
	return pagedIDs(items), total
}

func TestListPaged_GenreFilterIsServerSideAndPaginated(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	// Case-insensitive exact match across both stored casings.
	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{Genre: "ACTION"})
	require.Equal(t, 2, total)
	require.ElementsMatch(t, []string{"a", "b"}, ids)

	// The filtered total drives pagination: page 2 returns the remaining
	// match instead of an empty/unfiltered page.
	page1, total, err := repo.ListPaged(ctx, 1, 1, MediaListFilter{Genre: "Action"})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, page1, 1)

	page2, total, err := repo.ListPaged(ctx, 2, 1, MediaListFilter{Genre: "Action"})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, page2, 1)
	require.NotEqual(t, page1[0].ID, page2[0].ID)
}

func TestListPaged_StringArrayFilters(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	cases := []struct {
		name   string
		filter MediaListFilter
		want   []string
	}{
		{"studio", MediaListFilter{Studio: "studio a"}, []string{"a"}},
		{"country", MediaListFilter{Country: "us"}, []string{"a"}},
		{"director", MediaListFilter{Director: "Dee Director"}, []string{"a"}},
		{"credit", MediaListFilter{Credit: "writer one"}, []string{"a"}},
		{"tag", MediaListFilter{Tag: "CLASSIC"}, []string{"a"}},
		{"subtitle_language", MediaListFilter{SubtitleLanguage: "ENG"}, []string{"a", "b"}},
		{"subtitle_language_fra", MediaListFilter{SubtitleLanguage: "fra"}, []string{"c"}},
		{"genre_whitespace_value", MediaListFilter{Genre: "drama"}, []string{"a", "c", "g"}},
		{"no_match", MediaListFilter{Genre: "Horror"}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids, total := listPagedIDs(ctx, t, repo, tc.filter)
			require.Equal(t, len(tc.want), total)
			require.ElementsMatch(t, tc.want, ids)
		})
	}
}

func TestListPaged_ActorFilter(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{Actor: "ada lovelace"})
	require.Equal(t, 2, total)
	require.ElementsMatch(t, []string{"a", "b"}, ids)

	// Any credited person matches, not only type=Actor entries.
	ids, _ = listPagedIDs(ctx, t, repo, MediaListFilter{Actor: "Bob"})
	require.ElementsMatch(t, []string{"a"}, ids)
	// GuestStar entries live in the same actors JSON and match too.
	ids, _ = listPagedIDs(ctx, t, repo, MediaListFilter{Actor: "grace guest"})
	require.ElementsMatch(t, []string{"a"}, ids)
}

func TestListPaged_UniqueIDFilter(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	cases := []struct {
		name   string
		filter MediaListFilter
		want   []string
	}{
		{"imdb", MediaListFilter{UniqueID: "imdb:tt0000001"}, []string{"a"}},
		{"case_insensitive", MediaListFilter{UniqueID: "IMDB:TT0000001"}, []string{"a"}},
		{"tmdb_only", MediaListFilter{UniqueID: "tmdb:303"}, []string{"c"}},
		{"wrong_value", MediaListFilter{UniqueID: "imdb:tt9999999"}, []string{}},
		{"wrong_provider", MediaListFilter{UniqueID: "tvdb:tt0000001"}, []string{}},
		{"malformed_no_colon", MediaListFilter{UniqueID: "tt0000001"}, []string{}},
		{"malformed_empty_value", MediaListFilter{UniqueID: "imdb:"}, []string{}},
		{"malformed_empty_provider", MediaListFilter{UniqueID: ":tt0000001"}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids, total := listPagedIDs(ctx, t, repo, tc.filter)
			require.Equal(t, len(tc.want), total)
			require.ElementsMatch(t, tc.want, ids)
		})
	}
}

func TestListPaged_CombinedJSONFiltersAreConjunctive(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{Genre: "Drama", Actor: "cyd charisse"})
	require.Equal(t, 1, total)
	require.ElementsMatch(t, []string{"c"}, ids)

	ids, total = listPagedIDs(ctx, t, repo, MediaListFilter{Genre: "Drama", SubtitleLanguage: "eng"})
	require.Equal(t, 1, total)
	require.ElementsMatch(t, []string{"a"}, ids)
}

// Malformed/NULL/empty JSON rows must never fail a listing or match a
// membership filter (json_each errors on ” and malformed input, hence
// the safe-array guards in the WHERE builder).
func TestListPaged_MalformedRowsAreSafe(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{})
	require.Equal(t, 7, total)
	require.ElementsMatch(t, []string{"a", "b", "c", "d", "e", "f", "g"}, ids)

	for _, filter := range []MediaListFilter{
		{Genre: "Drama"},
		{Actor: "Ada Lovelace"},
		{UniqueID: "imdb:tt0000001"},
		{SubtitleLanguage: "eng"},
		{Studio: "Studio A"},
	} {
		ids, _ := listPagedIDs(ctx, t, repo, filter)
		require.NotContains(t, ids, "e", "legacy NULL row matched filter %+v", filter)
		require.NotContains(t, ids, "f", "malformed row matched filter %+v", filter)
	}
}

func TestListPaged_EmptyAllowedLibrariesMatchesNothing(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	ids, total := listPagedIDs(ctx, t, repo, MediaListFilter{AllowedLibraryIDs: []string{}})
	require.Equal(t, 0, total)
	require.Empty(t, ids)
}

func loweredStrings(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

func TestDistinctGenres(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	genres, err := repo.DistinctGenres(ctx, MediaListFilter{})
	require.NoError(t, err)

	require.ElementsMatch(t, []string{"action", "comedy", "drama"}, loweredStrings(genres))
}

func TestDistinctGenresRespectsOtherFiltersButNotGenre(t *testing.T) {
	repo, ctx := seedPagedCatalog(t)

	// The genre filter itself is ignored for facets.
	genres, err := repo.DistinctGenres(ctx, MediaListFilter{Genre: "Comedy"})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"action", "comedy", "drama"}, loweredStrings(genres))

	// Title query narrows the facet source rows.
	genres, err = repo.DistinctGenres(ctx, MediaListFilter{Query: "alpha"})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"Action", "Drama"}, genres)

	// Library scoping applies to facets exactly as to listings.
	genres, err = repo.DistinctGenres(ctx, MediaListFilter{AllowedLibraryIDs: []string{"no-such-library"}})
	require.NoError(t, err)
	require.Empty(t, genres)

	genres, err = repo.DistinctGenres(ctx, MediaListFilter{AllowedLibraryIDs: []string{}})
	require.NoError(t, err)
	require.Empty(t, genres)
}
