package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/repository"
)

// BackupOptions holds one-shot backup mode settings.
type BackupOptions struct {
	// DBPath is the raw --db-path flag value; empty means
	// "use koanf/env/default" like the other modes.
	DBPath string
	// DestPath is the destination file for the backup. It must not
	// already exist.
	DestPath string
}

// BackupDatabase writes a consistent SQLite snapshot of the fyom
// database to DestPath using VACUUM INTO. Unlike copying the .db
// file, the result is transactionally consistent without its WAL
// side files, and it is safe to run while the server is up. The
// destination's parent directory must already exist.
func BackupDatabase(ctx context.Context, opts BackupOptions) error {
	if strings.TrimSpace(opts.DestPath) == "" {
		return fmt.Errorf("backup destination is required (--backup-path)")
	}
	if strings.HasPrefix(opts.DestPath, "file:") {
		return fmt.Errorf("backup destination must be a plain file path, not a DSN")
	}
	if _, err := os.Stat(opts.DestPath); err == nil {
		return fmt.Errorf("backup destination already exists: %s", opts.DestPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat backup destination: %w", err)
	}
	parent := filepath.Dir(opts.DestPath)
	if info, err := os.Stat(parent); err != nil {
		return fmt.Errorf("backup parent directory %q: %w", parent, err)
	} else if !info.IsDir() {
		return fmt.Errorf("backup parent %q is not a directory", parent)
	}

	cfg, err := config.Load("")
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = cfg.Database.DBPath
	}
	if dbPath == "" {
		exePath, err := os.Executable()
		if err != nil {
			return fmt.Errorf("get executable path: %w", err)
		}
		dbPath = filepath.Join(filepath.Dir(exePath), "fyom.db")
	}

	db, err := repository.Open(dbPath, cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	quoted := "'" + strings.ReplaceAll(opts.DestPath, "'", "''") + "'"
	if _, err := db.ExecContext(ctx, "VACUUM INTO "+quoted); err != nil {
		return fmt.Errorf("vacuum into backup: %w", err)
	}

	info, err := os.Stat(opts.DestPath)
	if err != nil {
		return fmt.Errorf("stat backup result: %w", err)
	}
	fmt.Printf("backup written to %s (%d bytes)\n", opts.DestPath, info.Size())
	return nil
}
