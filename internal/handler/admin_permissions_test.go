package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/fyom/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decodePermissionMatrix(t *testing.T, body []byte) []repository.UserLibraryPermission {
	t.Helper()
	var envelope struct {
		Data []repository.UserLibraryPermission `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))
	return envelope.Data
}

// TestAdminPermissionsMatrixAndBatch covers the full-matrix listing
// (every user, with roles) and the atomic batch update endpoint behind
// the admin-only route group.
func TestAdminPermissionsMatrixAndBatch(t *testing.T) {
	fx := setupMediaAccessRouter(t)

	// Fixtures: u-normal (user, granted lib-allowed only) and
	// u-admin (admin, no permission rows) x 2 libraries.
	rec := doReq(t, fx.router, http.MethodGet, "/api/v1/admin/permissions", fx.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	perms := decodePermissionMatrix(t, rec.Body.Bytes())
	require.Len(t, perms, 4, "2 users x 2 libraries, including users without rows")

	byKey := make(map[string]repository.UserLibraryPermission, len(perms))
	for _, p := range perms {
		byKey[p.UserID+"::"+p.LibraryID] = p
	}
	assert.Equal(t, "admin", byKey["u-admin::lib-allowed"].Role)
	assert.True(t, byKey["u-normal::lib-allowed"].CanView)
	assert.False(t, byKey["u-normal::lib-denied"].CanView)

	// Regular users cannot list or batch-update permissions.
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/admin/permissions", fx.normalToken, "")
	assert.Equal(t, http.StatusForbidden, rec.Code)

	batchBody := `{"updates":[
		{"user_id":"u-normal","library_id":"lib-denied","can_view":true},
		{"user_id":"u-normal","library_id":"lib-allowed","can_view":false}
	]}`
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/permissions/batch", fx.normalToken, batchBody)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Admin batch update applies atomically.
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/permissions/batch", fx.adminToken, batchBody)
	require.Equal(t, http.StatusNoContent, rec.Code, "body=%s", rec.Body.String())

	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/admin/permissions", fx.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code)
	perms = decodePermissionMatrix(t, rec.Body.Bytes())
	for _, p := range perms {
		if p.UserID == "u-normal" && p.LibraryID == "lib-denied" {
			assert.True(t, p.CanView)
		}
		if p.UserID == "u-normal" && p.LibraryID == "lib-allowed" {
			assert.False(t, p.CanView)
		}
	}

	// Malformed batches are rejected.
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/permissions/batch", fx.adminToken, `{"updates":[]}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/permissions/batch", fx.adminToken,
		`{"updates":[{"user_id":"","library_id":"lib-allowed","can_view":true}]}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
