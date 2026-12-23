package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// setupMigrationTestDB opens a fresh DB and runs all migrations.
func setupMigrationTestDB(t *testing.T) *DB {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "fyom.db")
	db, err := Open(dbPath, 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
	})
	return db
}

// TestMigration_EmptyToLatest verifies all migrations apply cleanly from
// an empty database and the final schema includes Phase 8 columns.
func TestMigration_EmptyToLatest(t *testing.T) {
	db := setupMigrationTestDB(t)
	ctx := context.Background()

	// Verify media_items table exists with Phase 8 columns
	rows, err := db.QueryContext(ctx, "PRAGMA table_info(media_items)")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	columns := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		require.NoError(t, rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk))
		columns[name] = true
	}

	// Spot-check Phase 8 / 0015 columns
	assert.True(t, columns["set_overview"], "set_overview column should exist")
	assert.True(t, columns["language"], "language column should exist")
	assert.True(t, columns["country_code"], "country_code column should exist")
	assert.True(t, columns["custom_rating"], "custom_rating column should exist")
	assert.True(t, columns["collection_number"], "collection_number column should exist")
	assert.True(t, columns["end_date"], "end_date column should exist")
	assert.True(t, columns["release_date"], "release_date column should exist")
	assert.True(t, columns["display_order"], "display_order column should exist")
	assert.True(t, columns["original_title"], "original_title column should exist")
	assert.True(t, columns["user_rating"], "user_rating column should exist")
	assert.True(t, columns["date_added"], "date_added column should exist")
	assert.True(t, columns["last_played"], "last_played column should exist")
	assert.True(t, columns["playcount"], "playcount column should exist")

	// Verify earlier columns still exist
	assert.True(t, columns["id"], "id column should exist")
	assert.True(t, columns["title"], "title column should exist")
	assert.True(t, columns["type"], "type column should exist")
	assert.True(t, columns["year"], "year column should exist")
	assert.True(t, columns["file_path"], "file_path column should exist")
	assert.True(t, columns["mpaa"], "mpaa column should exist")
	assert.True(t, columns["genres"], "genres column should exist")
	assert.True(t, columns["actors"], "actors column should exist")
	assert.True(t, columns["video_codec"], "video_codec column should exist")
	assert.True(t, columns["logo_path"], "logo_path column should exist")

	// Verify schema_migrations has every migration applied (counted
	// dynamically from the migrations directory to avoid hardcoding).
	var count int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&count)
	require.NoError(t, err)
	entries, err := os.ReadDir(findMigrationsDir())
	require.NoError(t, err)
	expected := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			expected++
		}
	}
	assert.Equal(t, expected, count, "all migrations should be applied")

	// The password_change_required column was dropped in 0020 (the
	// forced-change flow was removed with first-run self-registration).
	userRows, err := db.QueryContext(ctx, "PRAGMA table_info(users)")
	require.NoError(t, err)
	defer func() { _ = userRows.Close() }()
	userColumns := make(map[string]bool)
	for userRows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		require.NoError(t, userRows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk))
		userColumns[name] = true
	}
	assert.False(t, userColumns["password_change_required"], "password_change_required column should be dropped")
}

// TestMigration_PrePhase8ToLatest simulates a database at schema version 0011
// (just before Phase 8's first migration 0012) and runs remaining migrations.
func TestMigration_PrePhase8ToLatest(t *testing.T) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/fyom.db"
	dsn := "file:" + dbPath + "?_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL"

	sqlDB, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = sqlDB.Close()
		_ = os.RemoveAll(tmpDir)
	})

	// Create schema_migrations table manually
	_, err = sqlDB.Exec(`CREATE TABLE schema_migrations (
                version INTEGER PRIMARY KEY,
                applied_at TEXT NOT NULL DEFAULT (datetime('now'))
        )`)
	require.NoError(t, err)

	// Run migrations 0001 through 0011 manually
	migrationDir := findMigrationsDir()
	require.NotEmpty(t, migrationDir, "migrations directory must be found")

	for v := 1; v <= 11; v++ {
		name := ""
		entries, _ := os.ReadDir(migrationDir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), padInt(v)+"_") && strings.HasSuffix(e.Name(), ".up.sql") {
				name = e.Name()
				break
			}
		}
		require.NotEmpty(t, name, "migration %d not found", v)

		content, err := os.ReadFile(migrationDir + "/" + name)
		require.NoError(t, err)

		_, err = sqlDB.Exec(string(content))
		require.NoError(t, err, "migration %d should apply cleanly", v)

		_, err = sqlDB.Exec("INSERT INTO schema_migrations (version) VALUES (?)", v)
		require.NoError(t, err)
	}

	// Insert a sample media_items row using only pre-Phase-8 columns
	_, err = sqlDB.Exec(`INSERT INTO media_items (id, type, title, year, file_path, metadata_source)
                VALUES (?, ?, ?, ?, ?, ?)`,
		"test-1", "movie", "Test Movie", 2020, "/test.mkv", "filename")
	require.NoError(t, err)

	// Now open via the normal path — this should run remaining migrations (0012-0016)
	_ = sqlDB.Close()
	db, err := Open(dbPath, 5, 2, 60)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	ctx := context.Background()

	// Verify the pre-existing row survived
	var title string
	err = db.QueryRowContext(ctx, "SELECT title FROM media_items WHERE id = ?", "test-1").Scan(&title)
	require.NoError(t, err)
	assert.Equal(t, "Test Movie", title)

	// Verify new columns exist and have defaults
	var setOverview, language, countryCode string
	err = db.QueryRowContext(ctx,
		"SELECT set_overview, language, country_code FROM media_items WHERE id = ?",
		"test-1").Scan(&setOverview, &language, &countryCode)
	require.NoError(t, err)
	assert.Equal(t, "", setOverview, "set_overview should default to empty string")
	assert.Equal(t, "", language, "language should default to empty string")
	assert.Equal(t, "", countryCode, "country_code should default to empty string")

	// Verify schema_migrations has every migration applied (counted
	// dynamically from the migrations directory to avoid hardcoding).
	var count int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&count)
	require.NoError(t, err)
	entries, err := os.ReadDir(findMigrationsDir())
	require.NoError(t, err)
	expected := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			expected++
		}
	}
	assert.Equal(t, expected, count, "all migrations should be applied")

	// The password_change_required column was dropped in 0020 (the
	// forced-change flow was removed with first-run self-registration).
	userRows, err := db.QueryContext(ctx, "PRAGMA table_info(users)")
	require.NoError(t, err)
	defer func() { _ = userRows.Close() }()
	userColumns := make(map[string]bool)
	for userRows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		require.NoError(t, userRows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk))
		userColumns[name] = true
	}
	assert.False(t, userColumns["password_change_required"], "password_change_required column should be dropped")
}

// TestMigration_MediaSearchFTSBackfillsExistingRows verifies that an
// existing database receives the FTS tables, backfills current media,
// and maintains them through the triggers added by migration 0030.
func TestMigration_MediaSearchFTSBackfillsExistingRows(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "fyom.db")
	db, err := Open(dbPath, 5, 2, 60)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	sqlDB, err := sql.Open("sqlite", sqliteDSN(dbPath))
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	// Drop the new objects, seed rows, then rewind schema_migrations so
	// Open() applies 0030 through the normal migration runner.
	for _, stmt := range []string{
		`DROP TRIGGER IF EXISTS media_items_fts_ai`,
		`DROP TRIGGER IF EXISTS media_items_fts_ad`,
		`DROP TRIGGER IF EXISTS media_items_fts_au`,
		`DROP TABLE IF EXISTS media_items_fts`,
		`DROP TABLE IF EXISTS media_search_documents`,
		`DELETE FROM schema_migrations WHERE version = 30`,
		`INSERT INTO media_items (id, type, title, sort_title, file_path, provider_id, library_id, status)
		 VALUES ('old-1', 'movie', 'Old Movie', 'Old Movie', '/old/1.mkv', 'local', 'lib', 'available')`,
		`INSERT INTO media_items (id, type, title, sort_title, file_path, provider_id, library_id, status)
		 VALUES ('old-2', 'show', 'Another Show', 'Another Show', '/old/2.mkv', 'local', 'lib', 'available')`,
	} {
		_, err = sqlDB.Exec(stmt)
		require.NoError(t, err)
	}
	require.NoError(t, sqlDB.Close())

	db, err = Open(dbPath, 5, 2, 60)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	var migrationVersion int
	require.NoError(t, db.QueryRow(
		`SELECT version FROM schema_migrations WHERE version = 30`).Scan(&migrationVersion))
	require.Equal(t, 30, migrationVersion)

	for _, table := range []string{"media_items_fts", "media_search_documents"} {
		var name string
		require.NoError(t, db.QueryRow(
			`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name))
		require.Equal(t, table, name)
	}

	var docCount, ftsCount int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM media_search_documents`).Scan(&docCount))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM media_items_fts`).Scan(&ftsCount))
	require.Equal(t, 2, docCount)
	require.Equal(t, 2, ftsCount)

	repo := NewMediaRepository(db)
	items, total, err := repo.ListPaged(context.Background(), 1, 20, MediaListFilter{Query: "old movie"})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, "old-1", items[0].ID)
}

// padInt zero-pads an integer to 4 digits for migration filename matching.
func padInt(n int) string {
	return fmt.Sprintf("%04d", n)
}

// TestMigration_StableVersionGroups verifies that migration 0031
// normalizes duplicate defaults and enforces one default per group while
// leaving standalone rows untouched.
func TestMigration_StableVersionGroups(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "fyom.db")
	db, err := Open(dbPath, 5, 2, 60)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	sqlDB, err := sql.Open("sqlite", sqliteDSN(dbPath))
	require.NoError(t, err)

	for _, stmt := range []string{
		`DROP INDEX IF EXISTS idx_media_episode_version_group`,
		`DROP INDEX IF EXISTS idx_media_version_group_default`,
		`DELETE FROM schema_migrations WHERE version = 31`,
		`INSERT INTO media_items (id, type, title, file_path, provider_id, library_id, status, version_group_id, version_is_default)
		 VALUES
		 ('g1-a', 'episode', 'E1 A', '/e/a.mkv', 'local', 'lib', 'available', 'g1', 1),
		 ('g1-b', 'episode', 'E1 B', '/e/b.mkv', 'local', 'lib', 'available', 'g1', 1),
		 ('g2-a', 'episode', 'E2 A', '/e/c.mkv', 'local', 'lib', 'available', 'g2', 0),
		 ('solo', 'episode', 'E3', '/e/d.mkv', 'local', 'lib', 'available', NULL, 0)`,
	} {
		_, err = sqlDB.Exec(stmt)
		require.NoError(t, err)
	}
	require.NoError(t, sqlDB.Close())

	db, err = Open(dbPath, 5, 2, 60)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	var version int
	require.NoError(t, db.QueryRow(`SELECT version FROM schema_migrations WHERE version = 31`).Scan(&version))
	require.Equal(t, 31, version)

	// Duplicate defaults were normalized deterministically (lowest rowid
	// wins), and the unique partial index now rejects a second default.
	var defaults int
	require.NoError(t, db.QueryRow(
		`SELECT COUNT(*) FROM media_items WHERE version_group_id = 'g1' AND version_is_default = 1`).Scan(&defaults))
	require.Equal(t, 1, defaults)
	require.NoError(t, db.QueryRow(
		`SELECT COUNT(*) FROM media_items WHERE version_group_id = 'g2' AND version_is_default = 1`).Scan(&defaults))
	require.Equal(t, 0, defaults)
	require.NoError(t, db.QueryRow(
		`SELECT COUNT(*) FROM media_items WHERE id = 'solo' AND version_group_id IS NULL`).Scan(&defaults))
	require.Equal(t, 1, defaults)

	_, err = db.Exec(`INSERT INTO media_items (id, type, title, file_path, provider_id, library_id, status, version_group_id, version_is_default)
		VALUES ('g1-c', 'episode', 'E1 C', '/e/e.mkv', 'local', 'lib', 'available', 'g1', 1)`)
	require.Error(t, err, "the partial unique index must reject a second default")
}
