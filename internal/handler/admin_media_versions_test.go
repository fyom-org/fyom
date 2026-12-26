package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

func TestAdminListMediaCollapsesMovieVersionGroups(t *testing.T) {
	_, mediaRepo, router := setupAdminMediaTestRouter(t)
	ctx := context.Background()
	items := []*model.MediaItem{
		{
			ID: "movie-a-2160p", Type: "movie", Title: "Movie A", FilePath: "/movies/a-2160p.mkv",
			LibraryID: "lib1", ProviderID: "local", Status: "available",
			VersionGroupID: "movie-a", VersionLabel: "2160p", VersionIsDefault: true,
		},
		{
			ID: "movie-a-1080p", Type: "movie", Title: "Movie A", FilePath: "/movies/a-1080p.mkv",
			LibraryID: "lib1", ProviderID: "local", Status: "available",
			VersionGroupID: "movie-a", VersionLabel: "1080p",
		},
		{
			ID: "movie-b-2160p", Type: "movie", Title: "Movie B", FilePath: "/movies/b-2160p.mkv",
			LibraryID: "lib1", ProviderID: "local", Status: "missing",
			VersionGroupID: "movie-b", VersionLabel: "2160p", VersionIsDefault: true,
		},
		{
			ID: "movie-b-1080p", Type: "movie", Title: "Movie B", FilePath: "/movies/b-1080p.mkv",
			LibraryID: "lib1", ProviderID: "local", Status: "available",
			VersionGroupID: "movie-b", VersionLabel: "1080p",
		},
	}
	for _, item := range items {
		require.NoError(t, mediaRepo.Create(ctx, item))
	}

	w := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, "/api/v1/admin/media?type=movie&limit=20", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		Data struct {
			Items      []model.MediaItem `json:"items"`
			Total      int               `json:"total"`
			TotalPages int               `json:"total_pages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, 2, resp.Data.Total)
	require.Equal(t, 1, resp.Data.TotalPages)
	require.Len(t, resp.Data.Items, 2)

	ids := make([]string, len(resp.Data.Items))
	for i := range resp.Data.Items {
		ids[i] = resp.Data.Items[i].ID
	}
	require.ElementsMatch(t, []string{"movie-a-2160p", "movie-b-1080p"}, ids,
		"show the available default, or an available sibling when the default is missing")
}
