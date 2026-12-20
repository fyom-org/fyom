// Package main is the entry point for the fyom server and desktop application.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/fyom-org/fyom/internal/app"
	"path/filepath"
	"strings"
)

// defaultMode is the fallback run mode when -mode is not given and
// the executable name does not select one (see resolveDefaultMode).
// Release builds may override it via -X main.defaultMode=... .
var defaultMode = "serve"

// resolveDefaultMode picks the implicit run mode from the executable
// name: fyom-desktop (optionally .exe) defaults to desktop, anything
// else uses the build-time defaultMode. Release packages ship the
// same desktop-tagged binary under both names so users pick by
// renaming/launching; an explicit -mode flag always wins.
func resolveDefaultMode(argv0 string) string {
	name := filepath.Base(strings.ReplaceAll(argv0, "\\", "/"))
	name = strings.TrimSuffix(name, ".exe")
	if name == "fyom-desktop" {
		return "desktop"
	}
	return defaultMode
}

func main() {
	logLevel := flag.String("log-level", "", "log level: debug, info, warn, error")
	logFormat := flag.String("log-format", "", "log format: text, json")
	dbPath := flag.String("db-path", "", "path to sqlite database file")
	mode := flag.String("mode", resolveDefaultMode(os.Args[0]), "run mode: serve, desktop, repair (one-shot, dry-run unless --apply), or backup (one-shot, requires --backup-path)")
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

	// Phones are LAN clients of a fyom server: they neither start the
	// embedded runtime nor keep a library of their own.
	if lanClientRequested() {
		return runLANDesktop()
	}

	if dbPath == "" {
		defaultPath, err := defaultDesktopDBPath()
		if err != nil {
			return fmt.Errorf("resolve desktop database path: %w", err)
		}
		dbPath = defaultPath
	}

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
