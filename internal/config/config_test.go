package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoad_Defaults(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	require.NoError(t, os.Chdir(tmpDir))
	defer func() { require.NoError(t, os.Chdir(origDir)) }()

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, "0.0.0.0", cfg.Server.Host)
	require.Equal(t, 27402, cfg.Server.Port)
	require.Equal(t, "", cfg.Database.DBPath) // empty = use default-binary-dir
	require.Equal(t, "", cfg.Auth.JWTSecret)  // empty = resolved at startup (persisted generated secret)
	require.Equal(t, 24, cfg.Auth.TokenExpiry)
	require.Equal(t, 24, cfg.Auth.PresignExpiry)
	require.Equal(t, "info", cfg.Log.Level)
	require.Equal(t, "json", cfg.Log.Format)
	require.True(t, cfg.Discovery.Enabled)
	require.Equal(t, "", cfg.Discovery.Name)
}

func TestLoad_FromFile(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	require.NoError(t, os.Chdir(tmpDir))
	defer func() { require.NoError(t, os.Chdir(origDir)) }()

	cfgContent := `
server:
  port: 9090
database:
  db_path: "./test_data/foo.db"
log:
  level: "debug"
  format: "text"
`
	require.NoError(t, os.WriteFile("fyom.yaml", []byte(cfgContent), 0644))

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, 9090, cfg.Server.Port)
	require.Equal(t, "./test_data/foo.db", cfg.Database.DBPath)
	require.Equal(t, "debug", cfg.Log.Level)
	require.Equal(t, "text", cfg.Log.Format)
}

func TestLoad_EnvOverride(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	require.NoError(t, os.Chdir(tmpDir))
	defer func() { require.NoError(t, os.Chdir(origDir)) }()

	t.Setenv("FYOM_SERVER_PORT", "7777")
	t.Setenv("FYOM_LOG_LEVEL", "warn")
	t.Setenv("FYOM_DB_PATH", "/tmp/env.db")
	defer func() { _ = os.Unsetenv("FYOM_DB_PATH") }()
	// Keys whose leaf names contain underscores must map to their
	// full koanf paths (previously silently ignored).
	t.Setenv("FYOM_AUTH_JWT_SECRET", "env-secret-value")
	t.Setenv("FYOM_AUTH_TOKEN_EXPIRY_HOURS", "48")
	t.Setenv("FYOM_AUTH_PRESIGN_EXPIRY_HOURS", "72")
	t.Setenv("FYOM_DATABASE_MAX_OPEN_CONNS", "7")
	t.Setenv("FYOM_DISCOVERY_ENABLED", "false")
	t.Setenv("FYOM_DISCOVERY_NAME", "Cinema")

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, 7777, cfg.Server.Port)
	require.Equal(t, "warn", cfg.Log.Level)
	require.Equal(t, "/tmp/env.db", cfg.Database.DBPath)
	require.Equal(t, "env-secret-value", cfg.Auth.JWTSecret)
	require.Equal(t, 48, cfg.Auth.TokenExpiry)
	require.Equal(t, 72, cfg.Auth.PresignExpiry)
	require.Equal(t, 7, cfg.Database.MaxOpenConns)
	require.False(t, cfg.Discovery.Enabled)
	require.Equal(t, "Cinema", cfg.Discovery.Name)
}

func TestLoad_ExplicitPath(t *testing.T) {
	tmpDir := t.TempDir()

	cfgPath := filepath.Join(tmpDir, "custom.yaml")
	cfgContent := "server:\n  port: 3000\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0644))

	cfg, err := Load(cfgPath)
	_ = cfg
	_ = err
}

func TestServer_Address(t *testing.T) {
	s := Server{Host: "127.0.0.1", Port: 27402}
	require.Equal(t, "127.0.0.1:27402", s.Address())
}
