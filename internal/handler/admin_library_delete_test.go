package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blockingDeleteFS blocks the first ReadDir below the root until released
// or its context is cancelled, simulating a long-running scan.
type blockingDeleteFS struct {
	service.ImportFS
	root    string
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (fs *blockingDeleteFS) ReadDir(ctx context.Context, dir string) ([]service.DirEntry, error) {
	if dir != fs.root {
		fs.once.Do(func() { close(fs.entered) })
		select {
		case <-fs.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return fs.ImportFS.ReadDir(ctx, dir)
}

// Regression test for "library deleted while its import is running": the
// delete handlers cancel the in-flight import (and wait for it to stop)
// before deleting, so the job ends cancelled instead of running to
// completion and resurrecting items for the deleted library.
func TestDeleteLibrary_CancelsRunningImport(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	sourceDir := filepath.Join(tmpDir, "media")
	require.NoError(t, os.MkdirAll(filepath.Join(sourceDir, "Show", "Season 01"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sourceDir, "Show", "Season 01", "S01E01.mkv"), nil, 0o644))

	libRepo := repository.NewLibraryRepository(db)
	lib := &model.Library{
		Name:           "Doomed Library",
		Type:           "mixed",
		SourcePath:     sourceDir,
		ProviderID:     "local",
		MetadataSource: "nfo",
	}
	require.NoError(t, libRepo.Create(context.Background(), lib))
	require.NotEmpty(t, lib.ID)

	fs := &blockingDeleteFS{
		ImportFS: service.NewLocalImportFS(),
		root:     sourceDir,
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
	}
	defer close(fs.release)

	mediaRepo := repository.NewMediaRepository(db)
	jobRepo := repository.NewImportJobRepository(db)
	importer := service.NewImporter(fs, "local", db, mediaRepo, jobRepo)
	importer.SetLibraryID(lib.ID)

	job, err := importer.ImportRequest(context.Background(), sourceDir)
	require.NoError(t, err)

	select {
	case <-fs.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("import never reached the blocking ReadDir")
	}

	adminHandler := NewAdminLibraryHandler(libRepo, nil, nil)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/libraries/"+lib.ID, nil)
	req.SetPathValue("id", lib.ID)
	rec := httptest.NewRecorder()
	adminHandler.Delete(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)

	jobFinal, err := jobRepo.Get(context.Background(), job.ID)
	require.NoError(t, err)
	require.NotNil(t, jobFinal)
	assert.Equal(t, "cancelled", jobFinal.Status, "import job must end cancelled, not keep running after delete")

	gotLib, err := libRepo.GetByID(context.Background(), lib.ID)
	require.NoError(t, err)
	assert.Nil(t, gotLib, "library should be deleted")
}
