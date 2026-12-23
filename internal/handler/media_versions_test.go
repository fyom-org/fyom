package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedGroupedMovie turns media-allowed into the default (2160p) version
// of a two-version group and adds its 1080p sibling in the same library.
func seedGroupedMovie(t *testing.T, f *mediaAccessFixtures) {
	t.Helper()
	ctx := context.Background()

	_, err := f.db.ExecContext(ctx,
		`UPDATE media_items SET version_group_id = 'media-allowed', version_is_default = 1,
			version_label = '2160p', genres = '["Action"]', video_width = 3840, video_height = 2160
		 WHERE id = 'media-allowed'`)
	require.NoError(t, err)
	_, err = f.db.ExecContext(ctx,
		`INSERT INTO media_items (id, type, title, file_path, provider_id, library_id, status,
			genres, version_group_id, version_label, version_is_default, video_width, video_height, video_codec)
		 VALUES ('media-allowed-1080p', 'movie', 'Allowed Movie', '/tmp/allowed-1080p.mkv', 'local',
			'lib-allowed', 'available', '["Action"]', 'media-allowed', '1080p', 0, 1920, 1080, 'h264')`)
	require.NoError(t, err)
}

type detailVersion struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	IsDefault bool   `json:"is_default"`
	StreamURL string `json:"stream_url"`
}

func detailVersions(t *testing.T, body []byte) []detailVersion {
	t.Helper()
	var resp struct {
		Data struct {
			Versions []detailVersion `json:"versions"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &resp))
	return resp.Data.Versions
}

func TestMediaVersions_DetailListsGroupVersions(t *testing.T) {
	f := setupMediaAccessRouter(t)
	seedGroupedMovie(t, f)

	// From the default item: both versions, default first, each playable.
	rec := doReq(t, f.router, http.MethodGet, "/api/v1/library/"+f.mediaAllowed, f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	versions := detailVersions(t, rec.Body.Bytes())
	require.Len(t, versions, 2)
	assert.Equal(t, f.mediaAllowed, versions[0].ID)
	assert.Equal(t, "2160p", versions[0].Label)
	assert.True(t, versions[0].IsDefault)
	assert.NotEmpty(t, versions[0].StreamURL)
	assert.Equal(t, "media-allowed-1080p", versions[1].ID)
	assert.Equal(t, "1080p", versions[1].Label)
	assert.False(t, versions[1].IsDefault)
	assert.NotEmpty(t, versions[1].StreamURL)

	// From a non-default member: the same group is returned.
	rec = doReq(t, f.router, http.MethodGet, "/api/v1/library/media-allowed-1080p", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	versions = detailVersions(t, rec.Body.Bytes())
	require.Len(t, versions, 2)
	assert.Equal(t, "2160p", versions[0].Label)
}

func TestMediaVersions_ListHidesNonDefaultVersion(t *testing.T) {
	f := setupMediaAccessRouter(t)
	seedGroupedMovie(t, f)

	rec := doReq(t, f.router, http.MethodGet, "/api/v1/library?genre=Action", f.normalToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	ids, total := listResponseIDs(t, rec.Body.Bytes())
	assert.Equal(t, 1, total)
	assert.Equal(t, []string{f.mediaAllowed}, ids)
}

func TestMediaVersions_ProgressAndStatusCanonicalizeToDefault(t *testing.T) {
	f := setupMediaAccessRouter(t)
	seedGroupedMovie(t, f)

	// Record progress against the non-default version...
	rec := doReq(t, f.router, http.MethodPut, "/api/v1/media/media-allowed-1080p/progress", f.adminToken,
		`{"position":120,"duration":6000,"finished":false}`)
	require.Equal(t, http.StatusNoContent, rec.Code, "body=%s", rec.Body.String())

	// ...and it lands on the default version.
	rec = doReq(t, f.router, http.MethodGet, "/api/v1/media/"+f.mediaAllowed+"/progress", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	var progressResp struct {
		Data struct {
			Position int `json:"position"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &progressResp))
	assert.Equal(t, 120, progressResp.Data.Position)

	// Status behaves the same way.
	rec = doReq(t, f.router, http.MethodPut, "/api/v1/media/media-allowed-1080p/status", f.adminToken,
		`{"status":"watching"}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	rec = doReq(t, f.router, http.MethodGet, "/api/v1/media/"+f.mediaAllowed+"/status", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	var statusResp struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &statusResp))
	assert.Equal(t, "watching", statusResp.Data.Status)
}

func TestMediaVersions_EpisodeDetailListsVersions(t *testing.T) {
	f := setupMediaAccessRouter(t)
	ctx := context.Background()

	_, err := f.db.ExecContext(ctx, `INSERT INTO media_items (id, type, title, file_path, parent_id, season, episode, duration,
		overview, poster_path, backdrop_path, provider_id, library_id, status,
		version_group_id, version_label, version_is_default)
		VALUES
		('ep-allowed-2160p', 'episode', 'Allowed Episode', '/tmp/ep-2160p.mkv', 'show-allowed', 1, 1, 0,
		'', '', '', 'local', 'lib-allowed', 'available', 'ep-group', '2160p', 1),
		('ep-allowed-1080p', 'episode', 'Allowed Episode', '/tmp/ep-1080p.mkv', 'show-allowed', 1, 1, 0,
		'', '', '', 'local', 'lib-allowed', 'available', 'ep-group', '1080p', 0)`)
	require.NoError(t, err)

	// Non-default member resolves the whole group.
	rec := doReq(t, f.router, http.MethodGet, "/api/v1/library/ep-allowed-1080p", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	versions := detailVersions(t, rec.Body.Bytes())
	require.Len(t, versions, 2)
	assert.Equal(t, "ep-allowed-2160p", versions[0].ID)
	assert.True(t, versions[0].IsDefault)
	assert.Equal(t, "ep-allowed-1080p", versions[1].ID)
	assert.False(t, versions[1].IsDefault)
	assert.NotEmpty(t, versions[1].StreamURL)

	// The episode list returns one row per logical episode. The fixture
	// already has ep-allowed (S01E01), so the seeded versions must share
	// its identity for the grouping to be exercised: only the seeded
	// default remains visible for our group.
	rec = doReq(t, f.router, http.MethodGet, "/api/v1/library/show-allowed/episodes", f.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	var episodesResp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &episodesResp))
	episodeIDs := make([]string, len(episodesResp.Data))
	for i := range episodesResp.Data {
		episodeIDs[i] = episodesResp.Data[i].ID
	}
	assert.ElementsMatch(t, []string{"ep-allowed", "ep-allowed-2160p"}, episodeIDs)
}
