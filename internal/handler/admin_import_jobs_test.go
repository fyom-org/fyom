package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/require"
)

func TestAdminClearFinishedImportJobsPreservesActiveJobs(t *testing.T) {
	db, _, router := setupAdminMediaTestRouter(t)
	jobs := repository.NewImportJobRepository(db)
	ids := make(map[string]string)
	for _, status := range []string{"done", "error", "cancelled", "pending", "running"} {
		job, err := jobs.Create(t.Context(), "/media/"+status, "lib1")
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), "UPDATE import_jobs SET status = ? WHERE id = ?", status, job.ID)
		require.NoError(t, err)
		ids[status] = job.ID
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/import-jobs", nil)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var clearResponse struct {
		Data struct {
			Deleted int64 `json:"deleted"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &clearResponse))
	require.Equal(t, int64(3), clearResponse.Data.Deleted)

	for _, status := range []string{"done", "error", "cancelled"} {
		job, err := jobs.Get(t.Context(), ids[status])
		require.NoError(t, err)
		require.Nil(t, job, "%s history should be deleted", status)
	}
	for _, status := range []string{"pending", "running"} {
		job, err := jobs.Get(t.Context(), ids[status])
		require.NoError(t, err)
		require.NotNil(t, job, "%s job must be preserved", status)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/import-jobs?limit=20", nil)
	req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var listResponse struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResponse))
	require.Equal(t, 2, listResponse.Data.Total)
}
