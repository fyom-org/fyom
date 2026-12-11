package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/stretchr/testify/require"
)

func TestBackupDatabase(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "src.db")

	db, err := repository.Open(src, 0, 0, 0)
	require.NoError(t, err)
	libRepo := repository.NewLibraryRepository(db)
	require.NoError(t, libRepo.Create(ctx, &model.Library{
		ID:             "lib-1",
		Name:           "Example",
		Type:           "movie",
		ProviderID:     "local",
		SourcePath:     "/media",
		MetadataSource: "nfo",
	}))
	require.NoError(t, db.Close())

	dest := filepath.Join(dir, "backup.db")
	require.NoError(t, BackupDatabase(ctx, BackupOptions{DBPath: src, DestPath: dest}))
	if info, err := os.Stat(dest); err != nil || info.Size() == 0 {
		t.Fatalf("backup file missing or empty: info=%v err=%v", info, err)
	}

	backupDB, err := repository.Open(dest, 0, 0, 0)
	require.NoError(t, err)
	defer func() { _ = backupDB.Close() }()
	lib, err := repository.NewLibraryRepository(backupDB).GetByID(ctx, "lib-1")
	require.NoError(t, err)
	require.NotNil(t, lib)
	require.Equal(t, "Example", lib.Name)

	// Existing destination and missing destination are both rejected.
	err = BackupDatabase(ctx, BackupOptions{DBPath: src, DestPath: dest})
	require.Error(t, err)
	require.Contains(t, err.Error(), "already exists")

	err = BackupDatabase(ctx, BackupOptions{DBPath: src, DestPath: ""})
	require.Error(t, err)
}
