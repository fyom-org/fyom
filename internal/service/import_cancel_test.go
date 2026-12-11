package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fyom/fyom/internal/repository"
)

// blockingImportFS blocks the first ReadDir below the root until released
// or its context is cancelled, simulating a long-running scan.
type blockingImportFS struct {
	ImportFS
	root    string
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (fs *blockingImportFS) ReadDir(ctx context.Context, dir string) ([]DirEntry, error) {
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

// Regression test: cancelling an in-flight import (what the library delete
// handlers do) must stop the run, mark the job cancelled, and leave no
// media items behind.
func TestCancelLibraryImport_StopsRunningImport(t *testing.T) {
	root := buildFixtureLibrary(t)
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)

	fs := &blockingImportFS{
		ImportFS: NewLocalImportFS(),
		root:     root,
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
	}
	defer close(fs.release)

	mediaRepo := repository.NewMediaRepository(db)
	jobRepo := repository.NewImportJobRepository(db)
	importer := NewImporter(fs, "local", db, mediaRepo, jobRepo)
	importer.SetLibraryID(lib.ID)

	ctx := context.Background()
	job, err := importer.ImportRequest(ctx, root)
	if err != nil {
		t.Fatalf("ImportRequest failed: %v", err)
	}

	select {
	case <-fs.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("import never reached the blocking ReadDir")
	}

	if !CancelLibraryImportAndWait(lib.ID, 5*time.Second) {
		t.Fatal("expected a running import to be cancelled and stop")
	}

	jobFinal, err := jobRepo.Get(ctx, job.ID)
	if err != nil {
		t.Fatalf("Get job failed: %v", err)
	}
	if jobFinal.Status != "cancelled" {
		t.Errorf("expected job status cancelled, got %q (stage=%q)", jobFinal.Status, jobFinal.Stage)
	}
	if jobFinal.Stage != "" {
		t.Errorf("expected empty stage on cancelled job, got %q", jobFinal.Stage)
	}

	libRepo := repository.NewLibraryRepository(db)
	count, err := libRepo.ItemCount(ctx, lib.ID)
	if err != nil {
		t.Fatalf("ItemCount failed: %v", err)
	}
	if count != 0 {
		t.Errorf("cancelled import left %d media items behind", count)
	}

	if CancelLibraryImport(lib.ID) {
		t.Error("second cancel should report no running import (registry cleaned up)")
	}
	if CancelLibraryImportAndWait("no-such-library", time.Second) {
		t.Error("cancelling an unknown library should report false")
	}
}

func TestAsyncImport_CompletesWithDoneStageAndFullProgress(t *testing.T) {
	root := buildFixtureLibrary(t)
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)

	mediaRepo := repository.NewMediaRepository(db)
	jobRepo := repository.NewImportJobRepository(db)
	importer := NewImporter(NewLocalImportFS(), "local", db, mediaRepo, jobRepo)
	importer.SetLibraryID(lib.ID)

	ctx := context.Background()
	job, err := importer.ImportRequest(ctx, root)
	if err != nil {
		t.Fatalf("ImportRequest failed: %v", err)
	}

	waitForJob(t, jobRepo, job.ID)

	jobFinal, err := jobRepo.Get(ctx, job.ID)
	if err != nil {
		t.Fatalf("Get job failed: %v", err)
	}
	if jobFinal.Status != "done" {
		t.Fatalf("expected job done, got %q (%s)", jobFinal.Status, jobFinal.ErrorMsg)
	}
	if jobFinal.Stage != ImportStageDone {
		t.Errorf("expected stage %q, got %q", ImportStageDone, jobFinal.Stage)
	}
	if jobFinal.Progress != 100 {
		t.Errorf("expected progress 100, got %d", jobFinal.Progress)
	}
	if jobFinal.TotalItems <= 0 || jobFinal.DoneItems != jobFinal.TotalItems {
		t.Errorf("expected done==total>0, got done=%d total=%d", jobFinal.DoneItems, jobFinal.TotalItems)
	}
}
