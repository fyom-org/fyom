// Package config loads and validates fyom application configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Server holds HTTP server configuration.
type Server struct {
	Host string `koanf:"host"`
	Port int    `koanf:"port"`
	Mode string `koanf:"mode"` // debug, release, test
}

// Database holds database configuration.
type Database struct {
	DBPath          string `koanf:"db_path"`
	MaxOpenConns    int    `koanf:"max_open_conns"`
	MaxIdleConns    int    `koanf:"max_idle_conns"`
	ConnMaxLifetime int    `koanf:"conn_max_lifetime_seconds"`
}

// Auth holds authentication configuration.
type Auth struct {
	JWTSecret     string `koanf:"jwt_secret"`
	TokenExpiry   int    `koanf:"token_expiry_hours"`
	RefreshExpiry int    `koanf:"refresh_expiry_hours"`
}

// Log holds logging configuration.
type Log struct {
	Level  string `koanf:"level"`  // debug, info, warn, error
	Format string `koanf:"format"` // json, text
}

// Config is the root configuration struct.
type Config struct {
	Server   Server   `koanf:"server"`
	Database Database `koanf:"database"`
	Auth     Auth     `koanf:"auth"`
	Log      Log      `koanf:"log"`
}

// Address returns the full server address.
func (s Server) Address() string {
	return fmt.Sprintf("%s:%d", s.Host, s.Port)
}

// envKeyMap maps environment variable names whose leaf key contains
// underscores to their full koanf key paths. The generic
// underscore-to-dot transform would turn FYOM_AUTH_JWT_SECRET into
// "auth.jwt.secret", which does not match the "auth.jwt_secret"
// struct tag and would be silently ignored.
var envKeyMap = map[string]string{
	"FYOM_DATABASE_DB_PATH":                   "database.db_path",
	"FYOM_DATABASE_MAX_OPEN_CONNS":            "database.max_open_conns",
	"FYOM_DATABASE_MAX_IDLE_CONNS":            "database.max_idle_conns",
	"FYOM_DATABASE_CONN_MAX_LIFETIME_SECONDS": "database.conn_max_lifetime_seconds",
	"FYOM_AUTH_JWT_SECRET":                    "auth.jwt_secret",
	"FYOM_AUTH_TOKEN_EXPIRY_HOURS":            "auth.token_expiry_hours",
	"FYOM_AUTH_REFRESH_EXPIRY_HOURS":          "auth.refresh_expiry_hours",
}

// Load reads configuration from file, env, and defaults using Koanf.
//
// Precedence (lowest to highest): built-in defaults < config file
// (when cfgPath is empty: configs/fyom.yaml, then ./fyom.yaml — later
// files win key-by-key) < FYOM_* environment variables < CLI flags
// applied by the caller after Load (see app.Run /
// app.NewDesktopRuntime; only --db-path, --log-level and
// --log-format flags exist).
//
// Environment variables use the FYOM_ prefix followed by the key
// path with underscores, e.g. FYOM_SERVER_PORT, FYOM_LOG_LEVEL, and
// (via envKeyMap) FYOM_AUTH_JWT_SECRET, FYOM_DATABASE_DB_PATH.
// FYOM_DB_PATH is a documented alias for the database path and, when
// set, wins over FYOM_DATABASE_DB_PATH.
//
// auth.jwt_secret has no default value: empty means "resolve at
// startup" (explicit configured secret, else a random secret
// generated once and persisted in the database — see
// internal/app.resolveJWTSecret).
func Load(cfgPath string) (*Config, error) {
	k := koanf.New(".")

	// Defaults via confmap provider
	defaults := map[string]interface{}{
		"server.host":                        "0.0.0.0",
		"server.port":                        27402,
		"server.mode":                        "release",
		"database.db_path":                   "",
		"database.max_open_conns":            25,
		"database.max_idle_conns":            5,
		"database.conn_max_lifetime_seconds": 300,
		"auth.jwt_secret":                    "", // empty = resolved at startup (see resolveJWTSecret in internal/app)
		"auth.token_expiry_hours":            24,
		"auth.refresh_expiry_hours":          168,
		"log.level":                          "info",
		"log.format":                         "json",
	}
	if err := k.Load(confmap.Provider(defaults, "."), nil); err != nil {
		return nil, fmt.Errorf("load defaults: %w", err)
	}

	// Config file (YAML)
	if cfgPath != "" {
		f := file.Provider(cfgPath)
		if err := k.Load(f, yaml.Parser()); err != nil {
			var pathErr *os.PathError
			if !errors.As(err, &pathErr) {
				return nil, fmt.Errorf("read config file: %w", err)
			}
			// Config file not found is OK — use defaults + env
		}
	} else {
		// Try default locations (ignore errors — files may not exist)
		for _, path := range []string{"configs/fyom.yaml", "fyom.yaml"} {
			f := file.Provider(path)
			_ = k.Load(f, yaml.Parser())
		}
	}

	// Environment variables with FYOM_ prefix
	_ = k.Load(env.Provider("FYOM_", ".", func(s string) string {
		normalized := strings.ToUpper(s)
		if !strings.HasPrefix(normalized, "FYOM_") {
			normalized = "FYOM_" + normalized
		}
		if mapped, ok := envKeyMap[normalized]; ok {
			return mapped
		}
		s = strings.TrimPrefix(s, "FYOM_")
		return strings.ReplaceAll(strings.ToLower(s), "_", ".")
	}), nil)

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	// Apply FYOM_DB_PATH as a documented alias after koanf; when set
	// it wins over FYOM_DATABASE_DB_PATH. (FYOM_DATABASE_DB_PATH itself
	// is handled by envKeyMap above.)
	// Flag-level overrides are applied later by the caller.
	if envDBPath := os.Getenv("FYOM_DB_PATH"); envDBPath != "" {
		cfg.Database.DBPath = envDBPath
	}

	return &cfg, nil
}
