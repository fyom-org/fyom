package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/internal/service"
)

// RepairOptions controls the one-shot repair command (--mode repair).
type RepairOptions struct {
	// DBPath is the raw --db-path flag value; empty means
	// "use koanf/env/default" like the other modes.
	DBPath string
	// LibraryID limits the repair to one library; empty means all.
	LibraryID string
	// Apply writes changes; false (default) is a dry run.
	Apply bool
}

// RunRepair opens the database (applying embedded migrations) and
// runs the legacy-corruption repair service once, printing the JSON
// report to stdout. It does not start the HTTP server or the desktop
// shell, and it does not need a JWT secret.
func RunRepair(opts RepairOptions) error {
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

	svc := service.NewRepairService(
		db,
		repository.NewMediaRepository(db),
		repository.NewLibraryRepository(db),
		repository.NewProviderRepository(db),
	)

	report, err := svc.Repair(context.Background(), service.RepairOptions{
		LibraryID: opts.LibraryID,
		Apply:     opts.Apply,
	})
	if err != nil {
		return fmt.Errorf("repair: %w", err)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
