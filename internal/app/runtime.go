package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/desktop"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/internal/server"
	"github.com/fyom/fyom/internal/service"
	"github.com/fyom/fyom/internal/version"
)

// DesktopRuntime holds the initialized application state for desktop mode.
// It exposes Startup/Shutdown lifecycle hooks for the desktop shell.
type DesktopRuntime struct {
	cfg        *config.Config
	db         *repository.DB
	router     *server.Server
	logger     *slog.Logger
	desktopCfg desktop.Config
}

// NewDesktopRuntime initializes backend services: config, database, router.
// It does not start any HTTP listener. Call Startup after creation.
//
// logLevel and logFormat are CLI flag values ("" = unset); when
// non-empty they override file/env configuration, matching the
// precedence in serve mode (flags > env > file > defaults).
func NewDesktopRuntime(ctx context.Context, dbPath, logLevel, logFormat string) (*DesktopRuntime, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled before init: %w", err)
	}

	cfg, err := config.Load("")
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if logLevel != "" {
		cfg.Log.Level = logLevel
	}
	if logFormat != "" {
		cfg.Log.Format = logFormat
	}

	// Resolve database path.
	if dbPath == "" {
		dbPath = cfg.Database.DBPath
	}
	if dbPath == "" {
		exePath, _ := os.Executable()
		dbPath = filepath.Join(filepath.Dir(exePath), "fyom.db")
	}

	slog.Info("database path resolved", "path", dbPath, "mode", "desktop")

	if dir := filepath.Dir(dbPath); dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db parent dir %s: %w", dir, err)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled before database open: %w", err)
	}

	db, err := repository.Open(
		dbPath,
		cfg.Database.MaxOpenConns,
		cfg.Database.MaxIdleConns,
		cfg.Database.ConnMaxLifetime,
	)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// Resolve the effective JWT secret before constructing the server.
	secret, err := resolveJWTSecret(ctx, cfg, db)
	if err != nil {
		return nil, fmt.Errorf("resolve jwt secret: %w", err)
	}
	cfg.Auth.JWTSecret = secret

	log := newStderrLogger(cfg.Log.Level, cfg.Log.Format)
	slog.SetDefault(log)

	srv := server.New(
		cfg,
		log,
		db,
		version.Version,
		version.Commit,
		version.BuildTime,
		runtime.Version(),
		service.BootstrapModeDesktop,
	)

	// Load desktop player config (optional, does not fail startup).
	desktopCfg, err := desktop.LoadConfig("")
	if err != nil {
		slog.Warn("failed to load desktop config", "error", err)
		desktopCfg = desktop.DefaultConfig()
	} else {
		desktopCfg = desktop.ApplyDesktopEnvOverrides(desktopCfg, func(key string) (string, bool) {
			v, ok := os.LookupEnv(key)
			return v, ok
		})
		slog.Info("desktop config loaded",
			"player", desktopCfg.Player.Command,
			"allowed_roots", len(desktopCfg.Player.AllowedRoots),
		)
	}

	return &DesktopRuntime{
		cfg:        cfg,
		db:         db,
		router:     srv,
		logger:     log,
		desktopCfg: desktopCfg,
	}, nil
}

// Startup performs post-initialization steps: runs bootstrap admin creation
// and logs startup diagnostics. It is safe to call after NewDesktopRuntime
// succeeds.
func (r *DesktopRuntime) Startup(ctx context.Context) error {
	if r == nil {
		return fmt.Errorf("desktop runtime is nil")
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context canceled before startup: %w", err)
	}

	r.logger.Info("desktop runtime starting",
		"version", version.Version,
		"commit", version.Commit,
		"db_path", r.cfg.Database.DBPath,
	)

	// Run bootstrap: auto-create initial admin if zero users.
	bootstrapResult, err := r.router.RunBootstrap(ctx, service.BootstrapModeDesktop)
	if err != nil {
		r.logger.Error("bootstrap failed", "error", err)
		return fmt.Errorf("bootstrap: %w", err)
	}

	if bootstrapResult.Created {
		r.logger.Info("desktop first run — auto-created admin",
			"username", bootstrapResult.Username,
			"user_id", bootstrapResult.UserID,
		)
	}

	r.logger.Info("desktop runtime started")
	return nil
}

// Shutdown gracefully releases resources. It is safe to call multiple times.
// Shutdown does not panic.
func (r *DesktopRuntime) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}

	if err := ctx.Err(); err != nil {
		r.logger.Info("shutdown requested with canceled context", "error", err)
	} else {
		r.logger.Info("desktop runtime shutting down")
	}

	var shutdownErr error

	if r.db != nil {
		if err := r.db.Close(); err != nil {
			r.logger.Error("database close error", "error", err)
			shutdownErr = err
		} else {
			r.logger.Info("database closed")
		}
	}

	return shutdownErr
}

// Router returns the Chi router for use by the desktop protocol handler.
func (r *DesktopRuntime) Router() *server.Server {
	if r == nil {
		return nil
	}
	return r.router
}

// DesktopConfig returns the loaded desktop player configuration.
func (r *DesktopRuntime) DesktopConfig() desktop.Config {
	if r == nil {
		return desktop.DefaultConfig()
	}
	return r.desktopCfg
}

// HTTPHandler returns the Chi router as an http.Handler for in-process
// request dispatching via the desktop protocol handler.
func (r *DesktopRuntime) HTTPHandler() http.Handler {
	if r == nil {
		return nil
	}
	if r.router == nil {
		return nil
	}
	return r.router.Router()
}

// newStderrLogger builds the desktop logger honoring the resolved
// log level/format (flags > env > file > defaults), writing to
// stderr like the rest of desktop startup logging.
func newStderrLogger(level, format string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if strings.EqualFold(format, "text") {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}
