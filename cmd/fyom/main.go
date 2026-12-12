// Package main is the entry point for the fyom server and desktop application.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/fyom/fyom/internal/app"
)

// defaultMode is the run mode used when -mode is not given. Release
// builds set it to desktop for the fyom-desktop variant via
// -X main.defaultMode=desktop; the server binary keeps serve.
var defaultMode = "serve"

func main() {
	logLevel := flag.String("log-level", "", "log level: debug, info, warn, error")
	logFormat := flag.String("log-format", "", "log format: text, json")
	dbPath := flag.String("db-path", "", "path to sqlite database file")
	mode := flag.String("mode", defaultMode, "run mode: serve, desktop, repair (one-shot, dry-run unless --apply), or backup (one-shot, requires --backup-path)")
	apply := flag.Bool("apply", false, "repair mode only: actually write fixes (default is dry-run)")
	libraryID := flag.String("library-id", "", "repair mode only: limit repair to one library")
	backupPath := flag.String("backup-path", "", "backup mode only: destination file for the SQLite backup (must not exist)")
	flag.Parse()

	switch *mode {
	case "serve":
		if err := runServe(*logLevel, *logFormat, *dbPath); err != nil {
			slog.Error("server error", "error", err)
			fmt.Fprintln(os.Stderr, "server stopped with error")
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "server stopped gracefully")

	case "desktop":
		if err := runDesktop(*dbPath, *logLevel, *logFormat); err != nil {
			slog.Error("desktop error", "error", err)
			fmt.Fprintln(os.Stderr, "desktop stopped with error")
			os.Exit(1)
		}

	case "repair":
		if err := runRepair(*dbPath, *libraryID, *apply); err != nil {
			slog.Error("repair error", "error", err)
			fmt.Fprintln(os.Stderr, "repair stopped with error")
			os.Exit(1)
		}
	case "backup":
		if err := runBackup(*dbPath, *backupPath); err != nil {
			slog.Error("backup error", "error", err)
			fmt.Fprintln(os.Stderr, "backup stopped with error")
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q; expected serve, desktop, repair, or backup\n", *mode)
		os.Exit(1)
	}
}

func runServe(logLevel, logFormat, dbPath string) error {
	opts := app.DefaultRunOptions()

	if logLevel != "" {
		opts.LogLevel = logLevel
	}
	if logFormat != "" {
		opts.LogFormat = logFormat
	}
	opts.DBPath = dbPath

	return app.Run(opts)
}

func runRepair(dbPath, libraryID string, apply bool) error {
	return app.RunRepair(app.RepairOptions{
		DBPath:    dbPath,
		LibraryID: libraryID,
		Apply:     apply,
	})
}

func runBackup(dbPath, backupPath string) error {
	return app.BackupDatabase(context.Background(), app.BackupOptions{
		DBPath:   dbPath,
		DestPath: backupPath,
	})
}

func runDesktop(dbPath, logLevel, logFormat string) error {
	ctx := context.Background()

	rt, err := app.NewDesktopRuntime(ctx, dbPath, logLevel, logFormat)
	if err != nil {
		return fmt.Errorf("new desktop runtime: %w", err)
	}

	if err := rt.Startup(ctx); err != nil {
		return fmt.Errorf("desktop startup: %w", err)
	}

	// Store reference for shutdown hook in desktop.go.
	desktopRuntime = rt

	return runDesktopWithRuntime(ctx, rt)
}
