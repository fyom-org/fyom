package repository

import (
	"context"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func seedManagedUser(t *testing.T, repo *UserRepository, id, username, role string, disabled bool) *model.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	require.NoError(t, err)
	u := &model.User{
		ID:       id,
		Username: username,
		Password: string(hash),
		Role:     role,
		Disabled: disabled,
	}
	require.NoError(t, repo.Create(context.Background(), u))
	return u
}

func TestAdminUserManagementProtectsLastActiveAdmin(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	repo := NewUserRepository(db)

	seedManagedUser(t, repo, "admin-1", "alice", model.RoleAdmin, false)
	seedManagedUser(t, repo, "user-1", "bob", model.RoleUser, false)

	// The only active admin cannot demote or disable themselves.
	require.ErrorIs(t, repo.UpdateAccess(ctx, "admin-1", model.RoleUser, false), ErrLastActiveAdmin)
	require.ErrorIs(t, repo.UpdateAccess(ctx, "admin-1", model.RoleAdmin, true), ErrLastActiveAdmin)
	require.ErrorIs(t, repo.DeleteManagedUser(ctx, "admin-1"), ErrLastActiveAdmin)

	// A second admin makes the first one manageable. A disabled admin does
	// not count as active, so this also verifies that edge.
	seedManagedUser(t, repo, "admin-2", "carol", model.RoleAdmin, false)
	require.NoError(t, repo.UpdateAccess(ctx, "admin-1", model.RoleAdmin, true))
	require.NoError(t, repo.UpdateAccess(ctx, "admin-1", model.RoleUser, true))
	require.NoError(t, repo.DeleteManagedUser(ctx, "admin-1"))

	active, err := repo.CountActiveAdmins(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, active)

	// The final active admin is still protected.
	require.ErrorIs(t, repo.UpdateAccess(ctx, "admin-2", model.RoleUser, false), ErrLastActiveAdmin)
	require.ErrorIs(t, repo.DeleteManagedUser(ctx, "admin-2"), ErrLastActiveAdmin)
}

func TestAdminUserManagementProtectsGuestAndCleansUpUserRows(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	users := NewUserRepository(db)
	libs := NewLibraryRepository(db)
	perms := NewLibraryPermissionRepository(db)

	seedManagedUser(t, users, "admin-1", "alice", model.RoleAdmin, false)
	target := seedManagedUser(t, users, "user-1", "bob", model.RoleUser, false)
	require.NoError(t, users.EnsureGuest(ctx))
	guest, err := users.GetGuest(ctx)
	require.NoError(t, err)
	require.NotNil(t, guest)

	require.ErrorIs(t, users.UpdateAccess(ctx, guest.ID, model.RoleUser, false), ErrSystemUser)
	require.ErrorIs(t, users.DeleteManagedUser(ctx, guest.ID), ErrSystemUser)

	require.NoError(t, libs.Create(ctx, &model.Library{
		ID: "lib-1", Name: "Movies", Type: "movie", ProviderID: "local",
		SourcePath: "/tmp/movies", MetadataSource: "nfo",
	}))
	require.NoError(t, perms.SetPermission(ctx, target.ID, "lib-1", true))
	mediaRepo := NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "media-1", Type: "movie", Title: "Film", FilePath: "/tmp/film.mkv",
		LibraryID: "lib-1", ProviderID: "local", Status: "available",
	}))
	_, err = db.ExecContext(ctx, `INSERT INTO watch_progress (user_id, media_item_id, position) VALUES (?, 'media-1', 12)`, target.ID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO user_media_status (user_id, media_item_id, status) VALUES (?, 'media-1', 'watching')`, target.ID)
	require.NoError(t, err)

	require.NoError(t, users.DeleteManagedUser(ctx, target.ID))
	deleted, err := users.GetByID(ctx, target.ID)
	require.NoError(t, err)
	require.Nil(t, deleted)

	for _, table := range []string{"watch_progress", "user_media_status", "library_permissions"} {
		var count int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM `+table+` WHERE user_id = ?`, target.ID,
		).Scan(&count), table)
		require.Zero(t, count, table)
	}
}

func TestAdminUserManagementListsAllUsersIncludingGuest(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	repo := NewUserRepository(db)
	seedManagedUser(t, repo, "admin-1", "alice", model.RoleAdmin, false)
	seedManagedUser(t, repo, "user-1", "bob", model.RoleUser, true)
	require.NoError(t, repo.EnsureGuest(ctx))

	users, err := repo.ListForAdmin(ctx)
	require.NoError(t, err)
	require.Len(t, users, 3)
	require.Equal(t, "alice", users[0].Username)
	require.Equal(t, "bob", users[1].Username)
	require.Equal(t, model.RoleGuest, users[2].Role)
	require.Empty(t, users[0].Password, "admin listing must not load password hashes")
}

func TestAdminUserManagementAcceptsUnicodeUsername(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	repo := NewUserRepository(db)
	seedManagedUser(t, repo, "admin-1", "管理员一", model.RoleAdmin, false)
	seedManagedUser(t, repo, "user-1", "ユーザー一", model.RoleUser, false)
	users, err := repo.ListForAdmin(ctx)
	require.NoError(t, err)
	require.Len(t, users, 2)
}
