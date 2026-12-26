// Package service implements the media import pipeline for fyom.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/fyom-org/fyom/pkg/errors"
	"github.com/google/uuid"
)

// Import stages reported on import jobs while a run is in flight.
const (
	ImportStageScanning  = "scanning"
	ImportStageParsing   = "parsing"
	ImportStageImporting = "importing"
	ImportStageDone      = "done"
)

// importProgressInterval throttles progress writes to import_jobs during
// reconciliation so a large library does not cause a DB write per item.
const importProgressInterval = 200 * time.Millisecond

// Importer handles asynchronous NFO-based media library imports.
type Importer struct {
	fs          ImportFS
	providerID  string
	libraryID   string
	libraryType string
	mediaRepo   *repository.MediaRepository
	jobRepo     *repository.ImportJobRepository
	db          *repository.DB
	onDone      func()
}

// NewImporter creates a new Importer.
func NewImporter(fs ImportFS, providerID string, db *repository.DB, mediaRepo *repository.MediaRepository, jobRepo *repository.ImportJobRepository) *Importer {
	return &Importer{
		fs:         fs,
		providerID: providerID,
		libraryID:  "default",
		mediaRepo:  mediaRepo,
		jobRepo:    jobRepo,
		db:         db,
	}
}

// SetLibraryID sets the library ID for imported items.
func (imp *Importer) SetLibraryID(id string) {
	if id != "" {
		imp.libraryID = id
	}
}

// ImportLibrary synchronously imports all media items from the library's
// source directory. Returns an ImportSummary with counts and warnings.
// This is the primary import entry point for admin-triggered scans.
func (imp *Importer) ImportLibrary(ctx context.Context, libraryID string) (*model.ImportSummary, error) {
	imp.SetLibraryID(libraryID)

	// Single-flight: refuse to run concurrently with an async import
	// of the same library (and register so library deletion can
	// cancel this run too). The run context derives from the
	// caller's ctx, so caller cancellation still applies.
	runCtx, cleanup, started := beginLibraryImport(ctx, libraryID)
	if !started {
		return nil, ErrImportAlreadyRunning
	}
	defer cleanup()
	ctx = runCtx

	// Look up the library to get its source path and type.
	var sourcePath string
	var libType string
	err := imp.db.QueryRowContext(ctx,
		"SELECT source_path, type FROM libraries WHERE id = ?", libraryID,
	).Scan(&sourcePath, &libType)
	if err != nil {
		return nil, &errors.AppError{Code: 404, Message: "library not found"}
	}
	imp.libraryType = libType
	slog.Info("import scan started", "library_id", libraryID, "source_path", sourcePath, "library_type", libType)

	startTime := time.Now()

	// Stage 1: Build filesystem snapshot
	rootNode, failedDirs, err := imp.buildSnapshot(ctx, sourcePath)
	if err != nil {
		slog.Error("import snapshot failed", "library_id", libraryID, "source_path", sourcePath, "error", err)
		return nil, err
	}

	// Stage 2: Classify nodes into typed candidates
	walkCtx := &WalkContext{
		ScanID:       uuid.New().String(),
		LibraryID:    libraryID,
		SourceRoot:   sourcePath,
		ClaimedPaths: make(map[string]PathClaim),
	}
	classResult := imp.classifyTree(ctx, rootNode, walkCtx)

	// Stage 3: Skip unchanged non-versioned candidates before parsing NFO.
	unchanged, err := imp.unchangedCandidateSkips(ctx, classResult.Candidates)
	if err != nil {
		return nil, err
	}
	imp.parseCandidateMetadata(ctx, classResult.Candidates, unchanged)

	// Stage 3b: group same-episode files into multi-version candidates.
	// Runs after metadata parsing so NFO season/episode overrides and
	// per-version NFO payloads are available.
	classResult.Candidates = groupEpisodeVersions(classResult.Candidates)

	// Stage 4: Reconcile candidates into DB writes
	reconResult, err := imp.reconcileCandidates(ctx, classResult.Candidates, unchanged, nil)

	summary := imp.buildImportSummary(startTime, classResult, reconResult, err)
	imp.applyMissingReconciliation(ctx, classResult.Candidates, failedDirs, summary)
	imp.logImportFinished("", summary)
	return summary, nil
}

func (imp *Importer) buildImportSummary(startTime time.Time, classResult *ClassificationResult, reconResult *ReconcileResult, reconErr error) *model.ImportSummary {
	summary := &model.ImportSummary{}
	if classResult != nil {
		summary.ScannedFiles = classResult.ScannedDirs
	}
	if reconResult != nil {
		for _, r := range reconResult.Accepted {
			switch r.Action {
			case ReconcileCreate:
				summary.ImportedItems++
			case ReconcileUpdate:
				summary.UpdatedItems++
			case ReconcileSkip:
				summary.UnchangedItems++
			}
		}
		summary.SkippedFiles = len(reconResult.Rejected)
		summary.ParseWarnings = append(summary.ParseWarnings, imp.buildRejectWarnings(reconResult.Rejected)...)
	}
	if reconErr != nil {
		summary.ParseWarnings = append(summary.ParseWarnings, fmt.Sprintf("reconcile error: %v", reconErr))
	}
	summary.Duration = time.Since(startTime)
	return summary
}
func (imp *Importer) logImportFinished(jobID string, summary *model.ImportSummary) {
	attrs := []any{"library_id", imp.libraryID}
	if jobID != "" {
		attrs = append(attrs, "job_id", jobID)
	}
	attrs = append(attrs,
		"scanned_files", summary.ScannedFiles,
		"imported_items", summary.ImportedItems,
		"updated_items", summary.UpdatedItems,
		"unchanged_items", summary.UnchangedItems,
		"missing_marked", summary.MissingMarked,
		"restored_items", summary.RestoredItems,
		"skipped_files", summary.SkippedFiles,
		"duration_ms", summary.Duration.Milliseconds(),
	)
	slog.Info("import scan finished", attrs...)
	if len(summary.ParseWarnings) > 0 {
		warnAttrs := []any{"library_id", imp.libraryID, "count", len(summary.ParseWarnings), "first", summary.ParseWarnings[0]}
		if jobID != "" {
			warnAttrs = append(warnAttrs, "job_id", jobID)
		}
		slog.Warn("import parse warnings", warnAttrs...)
	}
}

// SetOnDone registers a hook invoked exactly once when an async import
// launched via ImportRequest ends (success, error, or cancellation).
// Callers use it to release per-library resources such as the refresh
// coordinator slot taken before the import was started.
func (imp *Importer) SetOnDone(fn func()) {
	imp.onDone = fn
}

// ImportRequest triggers an asynchronous import.
func (imp *Importer) ImportRequest(ctx context.Context, sourcePath string) (*model.ImportJob, error) {
	if _, err := imp.fs.ReadDir(ctx, sourcePath); err != nil {
		return nil, &errors.AppError{Code: 404, Message: "directory not found"}
	}

	runCtx, cleanup, started := beginLibraryImport(context.Background(), imp.libraryID)
	if !started {
		return nil, ErrImportAlreadyRunning
	}

	job, err := imp.jobRepo.Create(ctx, sourcePath, imp.libraryID)
	if err != nil {
		cleanup()
		return nil, errors.Wrap(err, errors.ErrInternal)
	}

	go func() {
		defer cleanup()
		imp.runImport(runCtx, job.ID, sourcePath)
	}()

	return job, nil
}

// runImport does the actual directory scanning and DB insertion in a goroutine.
// ctx is cancelled when the import's library is deleted (see
// CancelLibraryImport); every stage boundary and every reconciled candidate
// checks it, and a cancelled run ends with the job marked "cancelled"
// instead of writing items for a deleted library.
func (imp *Importer) runImport(ctx context.Context, jobID, sourcePath string) {
	// dbCtx is never cancelled: job bookkeeping must land even when the
	// pipeline ctx was cancelled.
	dbCtx := context.Background()
	if imp.onDone != nil {
		defer imp.onDone()
	}
	startTime := time.Now()

	total := 0
	markCancelled := func(done int) {
		slog.Info("import scan cancelled", "job_id", jobID, "library_id", imp.libraryID, "done", done, "total", total)
		_ = imp.jobRepo.UpdateCancelled(dbCtx, jobID, total, done)
	}

	_ = imp.jobRepo.UpdateProgress(dbCtx, jobID, 0, 0, "running", ImportStageScanning)
	slog.Info("import scan started", "job_id", jobID, "library_id", imp.libraryID, "source_path", sourcePath)

	// Stage 1: Build filesystem snapshot
	rootNode, failedDirs, err := imp.buildSnapshot(ctx, sourcePath)
	if err != nil {
		if ctx.Err() != nil {
			markCancelled(0)
		} else {
			slog.Error("import snapshot failed", "job_id", jobID, "library_id", imp.libraryID, "error", err)
			_ = imp.jobRepo.UpdateError(dbCtx, jobID, fmt.Sprintf("snapshot error: %v", err))
		}
		return
	}

	// Stage 2: Classify nodes into typed candidates
	walkCtx := &WalkContext{
		ScanID:       uuid.New().String(),
		LibraryID:    imp.libraryID,
		SourceRoot:   sourcePath,
		ClaimedPaths: make(map[string]PathClaim),
	}
	classResult := imp.classifyTree(ctx, rootNode, walkCtx)
	total = len(classResult.Candidates)

	if ctx.Err() != nil {
		markCancelled(0)
		return
	}

	// Stage 3: Skip unchanged non-versioned candidates before parsing NFO.
	_ = imp.jobRepo.UpdateProgress(dbCtx, jobID, total, 0, "running", ImportStageParsing)
	unchanged, err := imp.unchangedCandidateSkips(ctx, classResult.Candidates)
	if err != nil {
		if ctx.Err() != nil {
			markCancelled(0)
		} else {
			_ = imp.jobRepo.UpdateError(dbCtx, jobID, fmt.Sprintf("incremental precheck error: %v", err))
		}
		return
	}
	imp.parseCandidateMetadata(ctx, classResult.Candidates, unchanged)

	// Stage 3b: group same-episode files into multi-version candidates.
	classResult.Candidates = groupEpisodeVersions(classResult.Candidates)
	total = len(classResult.Candidates)

	if ctx.Err() != nil {
		markCancelled(0)
		return
	}

	// Stage 4: Reconcile candidates into DB writes, reporting progress.
	_ = imp.jobRepo.UpdateProgress(dbCtx, jobID, total, 0, "running", ImportStageImporting)
	reconResult, err := imp.reconcileCandidates(ctx, classResult.Candidates, unchanged, func(done, total int) {
		_ = imp.jobRepo.UpdateProgress(dbCtx, jobID, total, done, "running", ImportStageImporting)
	})
	if err != nil {
		if ctx.Err() != nil {
			done := 0
			if reconResult != nil {
				done = reconResult.DoneCandidates
			}
			markCancelled(done)
		} else {
			slog.Error("import reconcile failed", "job_id", jobID, "library_id", imp.libraryID, "error", err)
			_ = imp.jobRepo.UpdateError(dbCtx, jobID, fmt.Sprintf("reconcile error: %v", err))
		}
		return
	}

	done := reconResult.DoneCandidates
	_ = imp.jobRepo.UpdateProgress(dbCtx, jobID, total, done, "done", ImportStageDone)
	summary := imp.buildImportSummary(startTime, classResult, reconResult, nil)
	imp.applyMissingReconciliation(ctx, classResult.Candidates, failedDirs, summary)
	_ = imp.jobRepo.UpdateSummary(dbCtx, jobID, summary)
	imp.logImportFinished(jobID, summary)
}
