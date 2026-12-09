package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/repository"
)

func openSecretTestDB(t *testing.T) *repository.DB {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 0, 0, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestResolveJWTSecretConfiguredWins(t *testing.T) {
	db := openSecretTestDB(t)
	cfg := &config.Config{}
	cfg.Auth.JWTSecret = "operator-managed-secret-value-0123456789"

	got, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)
	require.Equal(t, "operator-managed-secret-value-0123456789", got)

	// Explicit configuration must not persist anything.
	repo := repository.NewSystemSettingRepository(db)
	_, err = repo.GetSetting(context.Background(), jwtSecretSettingKey)
	require.Error(t, err)
}

func TestResolveJWTSecretGeneratesAndPersists(t *testing.T) {
	db := openSecretTestDB(t)
	cfg := &config.Config{} // no secret configured

	first, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)
	require.Len(t, first, 64) // 32 random bytes, hex encoded
	require.NotEqual(t, legacyDefaultJWTSecret, first)

	second, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)
	require.Equal(t, first, second, "persisted secret must be reused across restarts")

	repo := repository.NewSystemSettingRepository(db)
	stored, err := repo.GetSetting(context.Background(), jwtSecretSettingKey)
	require.NoError(t, err)
	require.Equal(t, first, stored)
}

func TestResolveJWTSecretLegacyDefaultIsIgnored(t *testing.T) {
	db := openSecretTestDB(t)
	cfg := &config.Config{}
	cfg.Auth.JWTSecret = legacyDefaultJWTSecret

	got, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)
	require.NotEqual(t, legacyDefaultJWTSecret, got)
	require.Len(t, got, 64)

	// A subsequent call with the legacy value still resolves to the
	// persisted secret, never to the well-known default.
	again, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)
	require.Equal(t, got, again)
}

func TestResolveJWTSecretConfiguredOverridesPersisted(t *testing.T) {
	db := openSecretTestDB(t)

	cfg := &config.Config{}
	generated, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)

	cfg.Auth.JWTSecret = "operator-rotated-secret-value-0123456789"
	got, err := resolveJWTSecret(context.Background(), cfg, db)
	require.NoError(t, err)
	require.Equal(t, "operator-rotated-secret-value-0123456789", got)
	require.NotEqual(t, generated, got)
}
