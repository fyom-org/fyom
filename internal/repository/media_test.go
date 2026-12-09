package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

func setupTestDB(t *testing.T) *DB {
	t.Helper()
	tmpDir := t.TempDir()

	dbPath := filepath.Join(tmpDir, "fyom.db")
	db, err := Open(dbPath, 5, 2, 60)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
	})

	return db
}

func TestMediaRepository_CreateAndGet(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)

	ctx := context.Background()
	item := &model.MediaItem{
		Type:     "movie",
		Title:    "Test Movie",
		Year:     2024,
		FilePath: "/movies/test.mkv",
	}

	if err := repo.Create(ctx, item); err != nil {
		t.Fatalf("Create() error: %v", err)
	}

	if item.ID == "" {
		t.Error("expected ID to be set after create")
	}

	got, err := repo.Get(ctx, item.ID)
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if got == nil {
		t.Fatal("expected item, got nil")
	}
	if got.Title != "Test Movie" {
		t.Errorf("expected title 'Test Movie', got '%s'", got.Title)
	}
	if got.Year != 2024 {
		t.Errorf("expected year 2024, got %d", got.Year)
	}
}

func TestMediaRepository_List(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	items := []*model.MediaItem{
		{Type: "movie", Title: "Movie A", FilePath: "/movies/a.mkv"},
		{Type: "movie", Title: "Movie B", FilePath: "/movies/b.mkv"},
		{Type: "show", Title: "Show A", FilePath: "/shows/a.mkv"},
	}

	for _, item := range items {
		if err := repo.Create(ctx, item); err != nil {
			t.Fatalf("Create() error: %v", err)
		}
	}

	all, err := repo.List(ctx, "")
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(all) != 3 {
		t.Errorf("expected 3 items, got %d", len(all))
	}

	movies, err := repo.List(ctx, "movie")
	if err != nil {
		t.Fatalf("List(movie) error: %v", err)
	}
	if len(movies) != 2 {
		t.Errorf("expected 2 movies, got %d", len(movies))
	}
}

// TestMediaRepository_ScanToleratesNullLegacyColumns: rows written
// by older importers (or hand-edited DBs) can carry NULLs in nullable
// text/numeric columns; scanning them must yield zero values instead
// of failing, so listing/repair tooling can read legacy catalogs.
func TestMediaRepository_ScanToleratesNullLegacyColumns(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO media_items (id, type, title, file_path, provider_id, library_id)
		 VALUES ('legacy-nulls', 'movie', 'Legacy', '/movies/legacy.mkv', 'local', 'default')`); err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}

	repo := NewMediaRepository(db)
	got, err := repo.Get(ctx, "legacy-nulls")
	if err != nil {
		t.Fatalf("Get() with NULL columns: %v", err)
	}
	if got == nil {
		t.Fatal("expected row to be returned")
	}
	if got.Title != "Legacy" || got.SortTitle != "" || got.Overview != "" || got.Year != 0 {
		t.Fatalf("unexpected scan result: %+v", got)
	}

	items, err := repo.ListByLibrary(ctx, "default")
	if err != nil {
		t.Fatalf("ListByLibrary() with NULL columns: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("ListByLibrary() = %d items, want 1", len(items))
	}
}

func TestMediaRepository_Get_NotFound(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	got, err := repo.Get(ctx, "non-existent-id")
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if got != nil {
		t.Error("expected nil for non-existent id")
	}
}

func TestMediaRepository_Delete(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	item := &model.MediaItem{
		Type:     "movie",
		Title:    "To Delete",
		FilePath: "/movies/delete.mkv",
	}
	if err := repo.Create(ctx, item); err != nil {
		t.Fatalf("Create() error: %v", err)
	}

	if err := repo.Delete(ctx, item.ID); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}

	got, err := repo.Get(ctx, item.ID)
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if got != nil {
		t.Error("expected item to be deleted")
	}
}

func TestMediaRepository_Count(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMediaRepository(db)
	ctx := context.Background()

	count, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count() error: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 items, got %d", count)
	}

	require.NoError(t, repo.Create(ctx, &model.MediaItem{Type: "movie", Title: "T", FilePath: "/t.mkv"}))

	count, err = repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count() error: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 item, got %d", count)
	}
}
