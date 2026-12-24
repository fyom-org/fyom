package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/fyom-org/fyom/internal/config"
	"github.com/fyom-org/fyom/internal/discovery"
	"github.com/fyom-org/fyom/internal/repository"
	fyomserver "github.com/fyom-org/fyom/internal/server"
	"github.com/fyom-org/fyom/internal/version"
	"github.com/fyom-org/fyom/pkg/logger"
)

// Run executes the application with the given options.
func Run(opts RunOptions) error {
	// Load koanf config: defaults < file < env.
	cfg, err := config.Load("")
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Apply flag overrides on top of koanf-resolved config.
	// Flag > env > default is enforced here: if the user passed a non-empty
	// flag value, it wins over whatever koanf resolved from env/default.
	if opts.DBPath != "" {
		cfg.Database.DBPath = opts.DBPath
	}
	if opts.LogLevel != "" {
		cfg.Log.Level = opts.LogLevel
	}
	if opts.LogFormat != "" {
		cfg.Log.Format = opts.LogFormat
	}

	// Initialize slog with the resolved log level.
	var level slog.Level
	switch cfg.Log.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	logHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(logHandler))

	// Resolve final DB path.
	dbPath := cfg.Database.DBPath
	dbSource := "default"
	if opts.DBPath != "" {
		dbSource = "flag"
	} else if os.Getenv("FYOM_DB_PATH") != "" {
		dbSource = "env"
	}

	// If still empty (no flag, no env, no config file), default to
	// <binary-dir>/fyom.db — unless that directory is not writable
	// (e.g. a nix store path), in which case fall back to the working
	// directory instead of failing to open the database.
	if dbPath == "" {
		exePath, exeErr := os.Executable()
		if exeErr != nil {
			return fmt.Errorf("get executable path: %w", exeErr)
		}
		cwd, err := os.Getwd()
		if err != nil {
			cwd = filepath.Dir(exePath)
		}
		dbPath, dbSource = resolveDefaultDBPath(filepath.Dir(exePath), cwd, isWritableDir)
		if dbSource == "default-cwd-fallback" {
			slog.Warn("default database directory is not writable; falling back to the working directory",
				"binary_dir", filepath.Dir(exePath), "db_path", dbPath)
		}
	}

	// Ensure parent directory exists.
	dbDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return fmt.Errorf("create db parent dir %s: %w", dbDir, err)
	}

	emitStartupDiagnostics(slog.Default(), newStartupDiagnostics(dbPath, cfg))

	slog.Info("fyom starting",
		"mode", opts.Mode,
		"version", version.Version,
		"commit", version.Commit,
		"db_path", dbPath,
		"db_source", dbSource,
	)

	// Open database.
	db, err := repository.Open(dbPath, cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	slog.Info("database connected", "db_path", dbPath)

	// Resolve the effective JWT secret before constructing the server
	// (signer and auth handler read it from cfg).
	secret, err := resolveJWTSecret(context.Background(), cfg, db)
	if err != nil {
		return fmt.Errorf("resolve jwt secret: %w", err)
	}
	cfg.Auth.JWTSecret = secret

	// Initialize structured logger.
	log := logger.New(cfg.Log.Level, cfg.Log.Format)

	// Create and run server. First run has zero users by design:
	// the first account is created via /auth/register (and becomes
	// admin), so no bootstrap admin is generated here.
	serverOpts := discoveryOptions(cfg, db)
	srv := fyomserver.New(cfg, log, db, version.Version, version.Commit, version.BuildTime, runtime.Version(), serverOpts...)

	return srv.Run()
}

// discoveryOptions builds the serve-mode advertiser. Desktop runtime
// does not call this path, so it never advertises or opens a LAN
// listener. Failures to create an identity disable discovery without
// preventing the server from starting.
func discoveryOptions(cfg *config.Config, db *repository.DB) []fyomserver.Option {
	if cfg == nil || !cfg.Discovery.Enabled || !discovery.AdvertisableHost(cfg.Server.Host) {
		return nil
	}
	id, err := discovery.EnsureNodeID(context.Background(), repository.NewNodeIdentityRepository(db))
	if err != nil {
		slog.Warn("LAN discovery disabled: cannot persist node identity", "error", err)
		return nil
	}
	hostname, _ := os.Hostname()
	return []fyomserver.Option{
		fyomserver.WithDiscovery(discovery.NewMDNSAdvertiser(), discovery.Node{
			ID:   id,
			Name: discovery.DisplayName(cfg.Discovery.Name, hostname),
			Port: cfg.Server.Port,
			Host: cfg.Server.Host,
		}),
	}
}

// resolveDefaultDBPath picks the implicit database location: next to the
// executable when writable, otherwise the working directory.
func resolveDefaultDBPath(exeDir, cwd string, isWritable func(string) bool) (string, string) {
	if isWritable(exeDir) {
		return filepath.Join(exeDir, "fyom.db"), "default-binary-dir"
	}
	return filepath.Join(cwd, "fyom.db"), "default-cwd-fallback"
}

func isWritableDir(dir string) bool {
	probe, err := os.CreateTemp(dir, ".fyom-write-check-*")
	if err != nil {
		return false
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return true
}
