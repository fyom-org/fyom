package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestAuthService_GuestGuards(t *testing.T) {
	svc, cleanup := setupAuthTest(t)
	defer cleanup()
	ctx := context.Background()

	// Seeded guest does not consume the first-user admin slot.
	require.NoError(t, svc.userRepo.EnsureGuest(ctx))
	first, err := svc.Register(ctx, "alice", "password123")
	require.NoError(t, err)
	assert.Equal(t, "admin", first.Role)

	// The reserved guest username cannot be registered.
	_, err = svc.Register(ctx, "guest", "password123")
	require.Error(t, err)
	_, err = svc.Register(ctx, "Guest", "password123")
	require.Error(t, err)

	// Guest cannot password-login even with a known hash set.
	guest, err := svc.userRepo.GetGuest(ctx)
	require.NoError(t, err)
	require.NotNil(t, guest)
	hashed, err := bcrypt.GenerateFromPassword([]byte("guestpass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, svc.userRepo.UpdatePassword(ctx, guest.ID, string(hashed)))
	_, _, err = svc.Login(ctx, "guest", "guestpass123")
	require.Error(t, err)

	// Disabled real users cannot login either.
	require.NoError(t, svc.userRepo.SetDisabled(ctx, first.ID, true))
	_, _, err = svc.Login(ctx, "alice", "password123")
	require.Error(t, err)
}
