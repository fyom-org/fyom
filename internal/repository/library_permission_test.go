package repository

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fyom/fyom/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedPermissionMatrix(t *testing.T) (*LibraryPermissionRepository, context.Context) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	userRepo := NewUserRepository(db)
	libRepo := NewLibraryRepository(db)
	permRepo := NewLibraryPermissionRepository(db)

	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-alice", Username: "alice", Password: "x", Role: "admin"}))
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-bob", Username: "bob", Password: "x", Role: "user"}))
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-carol", Username: "carol", Password: "x", Role: "user"}))
	require.NoError(t, libRepo.Create(ctx, &model.Library{ID: "lib-a", Name: "Alpha", Type: "movie", ProviderID: "local", SourcePath: "/tmp/a", MetadataSource: "nfo"}))
	require.NoError(t, libRepo.Create(ctx, &model.Library{ID: "lib-b", Name: "Beta", Type: "show", ProviderID: "local", SourcePath: "/tmp/b", MetadataSource: "nfo"}))

	// Only carol has a permission row; alice and bob have none.
	require.NoError(t, permRepo.SetPermission(ctx, "u-carol", "lib-a", true))

	return permRepo, ctx
}

// GetAllPermissions must return the full user x library matrix (including
// users with no permission rows) with roles, so the admin UI can render
// every user instead of deriving rows from existing grants.
func TestGetAllPermissionsReturnsFullMatrix(t *testing.T) {
	permRepo, ctx := seedPermissionMatrix(t)

	perms, err := permRepo.GetAllPermissions(ctx)
	require.NoError(t, err)
	require.Len(t, perms, 6, "3 users x 2 libraries")

	byKey := make(map[string]UserLibraryPermission, len(perms))
	for _, p := range perms {
		byKey[p.UserID+"::"+p.LibraryID] = p
	}

	adminRow := byKey["u-alice::lib-a"]
	assert.Equal(t, "admin", adminRow.Role)
	assert.False(t, adminRow.CanView)

	bobRow := byKey["u-bob::lib-b"]
	assert.Equal(t, "user", bobRow.Role)
	assert.Equal(t, "Beta", bobRow.LibraryName)
	assert.False(t, bobRow.CanView, "users without permission rows must appear with can_view=false")

	assert.True(t, byKey["u-carol::lib-a"].CanView)
	assert.False(t, byKey["u-carol::lib-b"].CanView)
}

func TestSetPermissionsBatchIsAtomic(t *testing.T) {
	permRepo, ctx := seedPermissionMatrix(t)

	// A batch containing an unknown library must fail as a whole.
	err := permRepo.SetPermissions(ctx, []PermissionUpdate{
		{UserID: "u-bob", LibraryID: "lib-a", CanView: true},
		{UserID: "u-bob", LibraryID: "lib-missing", CanView: true},
	})
	require.Error(t, err)

	perms, err := permRepo.GetUserPermissions(ctx, "u-bob")
	require.NoError(t, err)
	assert.NotEqual(t, true, perms["lib-a"], "failed batch must not partially apply")

	// A valid batch applies every update.
	require.NoError(t, permRepo.SetPermissions(ctx, []PermissionUpdate{
		{UserID: "u-bob", LibraryID: "lib-a", CanView: true},
		{UserID: "u-carol", LibraryID: "lib-b", CanView: true},
		{UserID: "u-carol", LibraryID: "lib-a", CanView: false},
	}))

	bobPerms, err := permRepo.GetUserPermissions(ctx, "u-bob")
	require.NoError(t, err)
	assert.True(t, bobPerms["lib-a"])

	carolPerms, err := permRepo.GetUserPermissions(ctx, "u-carol")
	require.NoError(t, err)
	assert.True(t, carolPerms["lib-b"])
	assert.NotEqual(t, true, carolPerms["lib-a"])
}
