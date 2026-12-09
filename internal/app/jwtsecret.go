package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/repository"
)

// legacyDefaultJWTSecret was the hardcoded fallback secret shipped in
// configs/fyom.yaml and the koanf defaults. It is public knowledge,
// so it must never actually sign tokens: a configured value equal to
// it is treated as "not configured" and replaced.
const legacyDefaultJWTSecret = "change-me-in-production"

// jwtSecretSettingKey is the system_settings key under which the
// auto-generated JWT signing secret is persisted. Storing it in the
// database keeps fyom.db self-contained: moving the database file
// moves the signing identity with it, so sessions survive migration.
const jwtSecretSettingKey = "auth_jwt_secret"

// resolveJWTSecret determines the effective JWT signing secret.
//
// Precedence: an explicitly configured secret (config file or
// FYOM_AUTH_JWT_SECRET env, already merged into cfg) wins when it is
// non-empty and not the legacy well-known default. Otherwise the
// secret persisted in the database is reused, or a new 256-bit random
// secret is generated, persisted, and returned. Persisting on first
// use means upgrades from the old well-known default rotate signing
// secrets once (existing sessions must log in again; passwords are
// unaffected). The secret value itself is never logged.
func resolveJWTSecret(ctx context.Context, cfg *config.Config, db *repository.DB) (string, error) {
	configured := cfg.Auth.JWTSecret
	if configured != "" && configured != legacyDefaultJWTSecret {
		if len(configured) < 32 {
			slog.Warn("configured JWT secret is short; use at least 32 random characters", "length", len(configured))
		}
		slog.Info("jwt secret source=configured")
		return configured, nil
	}
	if configured == legacyDefaultJWTSecret {
		slog.Warn("jwt_secret is set to the legacy well-known default; ignoring it and using a generated secret instead. Set a unique FYOM_AUTH_JWT_SECRET to manage the secret explicitly.")
	}

	repo := repository.NewSystemSettingRepository(db)
	stored, err := repo.GetSetting(ctx, jwtSecretSettingKey)
	switch {
	case err == nil && stored != "" && stored != legacyDefaultJWTSecret:
		slog.Info("jwt secret source=database (persisted)")
		return stored, nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("load persisted jwt secret: %w", err)
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate jwt secret: %w", err)
	}
	generated := hex.EncodeToString(raw)
	if err := repo.SetSetting(ctx, jwtSecretSettingKey, generated); err != nil {
		return "", fmt.Errorf("persist jwt secret: %w", err)
	}
	slog.Warn("no JWT secret configured; generated a random secret and persisted it in the database. Set FYOM_AUTH_JWT_SECRET or auth.jwt_secret to manage it explicitly (changing it invalidates existing sessions).")
	return generated, nil
}
