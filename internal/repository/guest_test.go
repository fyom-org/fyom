package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureGuestLifecycle(t *testing.T) {
	db := setupTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	require.NoError(t, repo.EnsureGuest(ctx))
	guest, err := repo.GetGuest(ctx)
	require.NoError(t, err)
	require.NotNil(t, guest)
	assert.Equal(t, "guest", guest.Username)
	assert.Equal(t, "guest", guest.Role)
	assert.True(t, guest.Disabled)

	// Idempotent: second call keeps the same row.
	require.NoError(t, repo.EnsureGuest(ctx))
	again, err := repo.GetGuest(ctx)
	require.NoError(t, err)
	require.NotNil(t, again)
	assert.Equal(t, guest.ID, again.ID)

	// Count excludes the guest so first-run semantics hold.
	count, err := repo.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	// Disable flag flips both ways.
	require.NoError(t, repo.SetDisabled(ctx, guest.ID, false))
	enabled, err := repo.GetGuest(ctx)
	require.NoError(t, err)
	assert.False(t, enabled.Disabled)
}
