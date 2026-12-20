package repository

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSQLiteDSNUsesPragmaParametersAndDoesNotHTMLEscapeAmpersands(t *testing.T) {
	t.Parallel()

	dsn := sqliteDSN(filepath.Join("tmp", "fyom.db"))

	if strings.Contains(dsn, "&amp;") {
		t.Fatalf("sqliteDSN() contains HTML-escaped ampersand: %q", dsn)
	}

	for _, want := range []string{
		"_pragma=busy_timeout%285000%29",
		"_pragma=foreign_keys%28ON%29",
		"_pragma=journal_mode%28" + sqliteJournalMode + "%29",
		"_pragma=synchronous%28NORMAL%29",
	} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("sqliteDSN() = %q, missing %q", dsn, want)
		}
	}
}

func TestOpenAppliesSQLitePragmas(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "fyom.db")

	db, err := Open(dbPath, 0, 0, 0)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()

	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}

	if want := strings.ToLower(sqliteJournalMode); strings.ToLower(journalMode) != want {
		t.Fatalf("journal_mode = %q, want %q", journalMode, want)
	}

	var busyTimeout int
	if err := db.QueryRowContext(ctx, "PRAGMA busy_timeout;").Scan(&busyTimeout); err != nil {
		t.Fatalf("query busy_timeout: %v", err)
	}

	if busyTimeout < defaultSQLiteBusyTimeoutMS {
		t.Fatalf("busy_timeout = %d, want at least %d", busyTimeout, defaultSQLiteBusyTimeoutMS)
	}

	var foreignKeys int
	if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}

	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	var synchronous int
	if err := db.QueryRowContext(ctx, "PRAGMA synchronous;").Scan(&synchronous); err != nil {
		t.Fatalf("query synchronous: %v", err)
	}

	if synchronous != 1 {
		t.Fatalf("synchronous = %d, want 1", synchronous)
	}

	stats := db.Stats()
	if stats.MaxOpenConnections != 1 {
		t.Fatalf("MaxOpenConnections = %d, want 1", stats.MaxOpenConnections)
	}
}

func TestIsMigrationAppliedHandlesErrNoRows(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "fyom.db")

	db, err := Open(dbPath, 0, 0, 0)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	applied, err := db.isMigrationApplied(context.Background(), 999999)
	if err != nil {
		t.Fatalf("isMigrationApplied() error = %v", err)
	}

	if applied {
		t.Fatalf("isMigrationApplied() = true, want false")
	}
}

func TestSQLiteDSNRelativePathsAreAbsolutized(t *testing.T) {
	t.Parallel()

	for _, dbPath := range []string{
		"./data/fyom.db",
		"data/fyom.db",
		"fyom.db",
		filepath.Join("tmp", "fyom.db"),
	} {
		dsn := sqliteDSN(dbPath)

		if strings.Contains(dsn, "file:.") {
			t.Fatalf("sqliteDSN(%q) = %q, must not embed a relative path as URI authority", dbPath, dsn)
		}

		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("sqliteDSN(%q) = %q does not parse: %v", dbPath, dsn, err)
		}
		if u.Scheme != "file" {
			t.Fatalf("sqliteDSN(%q) scheme = %q, want file", dbPath, u.Scheme)
		}
		if !filepath.IsAbs(filepath.FromSlash(u.Path)) {
			t.Fatalf("sqliteDSN(%q) path = %q, want absolute", dbPath, u.Path)
		}
		if filepath.Base(u.Path) != "fyom.db" {
			t.Fatalf("sqliteDSN(%q) path base = %q, want fyom.db", dbPath, filepath.Base(u.Path))
		}
	}
}

func TestSQLiteDSNMemory(t *testing.T) {
	t.Parallel()

	dsn := sqliteDSN(":memory:")
	if !strings.HasPrefix(dsn, "file::memory:") {
		t.Fatalf("sqliteDSN(\":memory:\") = %q, want file::memory: DSN", dsn)
	}
}

func TestOpenWithDotRelativePath(t *testing.T) {
	// Regression: configs/fyom.yaml (db_path: ./data/fyom.db),
	// --db-path ./dist/fyom.db and FYOM_DB_PATH=./tmp/fyom.db all use
	// ./-prefixed paths, which previously produced
	// "SQL logic error: invalid uri authority: ." at ping time.
	t.Chdir(t.TempDir())

	db, err := Open("./data/fyom.db", 0, 0, 0)
	if err != nil {
		t.Fatalf("Open() with ./-relative path error = %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := os.Stat(filepath.Join("data", "fyom.db")); err != nil {
		t.Fatalf("expected database file to exist: %v", err)
	}
}

func TestOpenAppliesEmbeddedMigrationsOutsideRepo(t *testing.T) {
	// Regression: migrations used to be located on the filesystem at
	// runtime and silently skipped when not found, so a binary
	// started outside the repo tree (or in the Docker image) got a
	// table-less database. Embedded migrations must apply anywhere.
	t.Chdir(t.TempDir())

	db, err := Open(filepath.Join(t.TempDir(), "fyom.db"), 0, 0, 0)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	for _, table := range []string{"users", "media_items", "system_settings", "libraries", "providers"} {
		var name string
		err := db.QueryRowContext(context.Background(),
			"SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Fatalf("expected table %q from embedded migrations: %v", table, err)
		}
	}
}

func TestIsSQLiteBusy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil",
			err:  nil,
			want: false,
		},
		{
			name: "database is locked",
			err:  errors.New("database is locked (5) (SQLITE_BUSY)"),
			want: true,
		},
		{
			name: "database table is locked",
			err:  errors.New("database table is locked"),
			want: true,
		},
		{
			name: "sqlite busy",
			err:  errors.New("SQLITE_BUSY"),
			want: true,
		},
		{
			name: "other error",
			err:  sql.ErrNoRows,
			want: false,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := IsSQLiteBusy(tt.err)
			if got != tt.want {
				t.Fatalf("IsSQLiteBusy() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWithSQLiteBusyRetryEventuallySucceeds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	attempts := 0

	err := WithSQLiteBusyRetry(ctx, func() error {
		attempts++
		if attempts < 3 {
			return errors.New("database is locked (5) (SQLITE_BUSY)")
		}

		return nil
	})
	if err != nil {
		t.Fatalf("WithSQLiteBusyRetry() error = %v", err)
	}

	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}
