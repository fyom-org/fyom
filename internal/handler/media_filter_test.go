package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedJSONFieldsOnFixtures gives the allowed/denied fixture items matching
// JSON-column values so library scoping (not just the filter) decides who
// sees what. The denied item shares the same genre/actor/unique_id/subtitle
// values and adds a denied-only genre.
func seedJSONFieldsOnFixtures(t *testing.T, f *mediaAccessFixtures) {
	t.Helper()
	ctx := context.Background()

	allowed := `["Action","Drama"]`
	denied := `["Action","SecretGenre"]`
	actors := `[{"name":"Ada Lovelace","type":"Actor","sort_order":0}]`
	uniqueIDs := `{"imdb":"tt0000001"}`
	subs := `["eng"]`

	_, err := f.db.ExecContext(ctx,
		`UPDATE media_items SET genres = ?, actors = ?, unique_ids = ?, subtitle_languages = ?
		 WHERE id = ?`,
		allowed, actors, uniqueIDs, subs, f.mediaAllowed)
	require.NoError(t, err)
	_, err = f.db.ExecContext(ctx,
		`UPDATE media_items SET genres = ?, actors = ?, unique_ids = ?, subtitle_languages = ?
		 WHERE id = ?`,
		denied, actors, uniqueIDs, subs, f.mediaDenied)
	require.NoError(t, err)
}

func listResponseIDs(t *testing.T, recBody []byte) ([]string, int) {
	t.Helper()
	var resp struct {
		Data struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
			Total int `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recBody, &resp))
	ids := make([]string, len(resp.Data.Items))
	for i, item := range resp.Data.Items {
		ids[i] = item.ID
	}
	return ids, resp.Data.Total
}

func TestMediaList_JSONFiltersAreServerSideAndLibraryScoped(t *testing.T) {
	f := setupMediaAccessRouter(t)
	seedJSONFieldsOnFixtures(t, f)

	cases := []struct {
		name  string
		query string
		token string
		want  []string
	}{
		{"genre_normal_user", "genre=action", f.normalToken, []string{f.mediaAllowed}},
		{"genre_admin", "genre=action", f.adminToken, []string{f.mediaAllowed, f.mediaDenied}},
		{"unique_id_normal_user", "unique_id=imdb:tt0000001", f.normalToken, []string{f.mediaAllowed}},
		{"actor_normal_user", "actor=ada%20lovelace", f.normalToken, []string{f.mediaAllowed}},
		{"subtitle_language_normal_user", "subtitle_language=eng", f.normalToken, []string{f.mediaAllowed}},
		{"denied_only_genre_normal_user", "genre=SecretGenre", f.normalToken, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doReq(t, f.router, http.MethodGet, "/api/v1/library?"+tc.query, tc.token, "")
			require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
			ids, total := listResponseIDs(t, rec.Body.Bytes())
			assert.Equal(t, len(tc.want), total)
			assert.ElementsMatch(t, tc.want, ids)
		})
	}
}

func TestMediaList_SearchQueryStaysLibraryScoped(t *testing.T) {
	f := setupMediaAccessRouter(t)

	cases := []struct {
		name  string
		query string
		token string
		want  []string
	}{
		{"normal_user_common_term", "q=movie", f.normalToken, []string{f.mediaAllowed}},
		{"admin_common_term", "q=movie", f.adminToken, []string{f.mediaAllowed, f.mediaDenied}},
		{"normal_user_denied_title", "q=Denied", f.normalToken, []string{}},
		{"admin_denied_title", "q=Denied", f.adminToken, []string{f.mediaDenied}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doReq(t, f.router, http.MethodGet, "/api/v1/library?"+tc.query, tc.token, "")
			require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
			ids, total := listResponseIDs(t, rec.Body.Bytes())
			assert.Equal(t, len(tc.want), total)
			assert.ElementsMatch(t, tc.want, ids)
		})
	}
}

func TestMediaList_InvalidUniqueIDReturns400(t *testing.T) {
	f := setupMediaAccessRouter(t)

	for _, query := range []string{"unique_id=tt0000001", "unique_id=imdb:", "unique_id=:tt0000001"} {
		rec := doReq(t, f.router, http.MethodGet, "/api/v1/library?"+query, f.adminToken, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code, "query=%s body=%s", query, rec.Body.String())
	}
}

func TestMediaListGenres_LibraryScopedFacets(t *testing.T) {
	f := setupMediaAccessRouter(t)
	seedJSONFieldsOnFixtures(t, f)

	loweredGenres := func(recBody []byte) []string {
		var resp struct {
			Data struct {
				Genres []string `json:"genres"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(recBody, &resp))
		out := make([]string, len(resp.Data.Genres))
		for i, g := range resp.Data.Genres {
			out[i] = strings.ToLower(g)
		}
		return out
	}

	// Normal user: only their library's genres, never the denied-only one.
	rec := doReq(t, f.router, http.MethodGet, "/api/v1/library/genres", f.normalToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.ElementsMatch(t, []string{"action", "drama"}, loweredGenres(rec.Body.Bytes()))

	// Admin: unrestricted, sees both libraries' genres.
	rec = doReq(t, f.router, http.MethodGet, "/api/v1/library/genres", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.ElementsMatch(t, []string{"action", "drama", "secretgenre"}, loweredGenres(rec.Body.Bytes()))

	// Naming a forbidden library in the facet query follows the same
	// anti-enumeration contract as List: 404, not an empty facet list.
	rec = doReq(t, f.router, http.MethodGet, "/api/v1/library/genres?library_id="+f.libDenied, f.normalToken, "")
	requireDenied404(t, rec, "genres for forbidden library")
}
