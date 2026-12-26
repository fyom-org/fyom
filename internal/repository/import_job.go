package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/google/uuid"
)

// ImportJobRepository provides access to import_jobs.
type ImportJobRepository struct {
	db *DB
}

// NewImportJobRepository creates a new ImportJobRepository.
func NewImportJobRepository(db *DB) *ImportJobRepository {
	return &ImportJobRepository{db: db}
}

// Create inserts a new import job.
func (r *ImportJobRepository) Create(ctx context.Context, sourcePath, libraryID string) (*model.ImportJob, error) {
	job := &model.ImportJob{
		ID:            uuid.New().String(),
		SourcePath:    sourcePath,
		Status:        "pending",
		LibraryID:     libraryID,
		ParseWarnings: []string{},
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO import_jobs (id, source_path, status, library_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		job.ID, job.SourcePath, job.Status, job.LibraryID, job.CreatedAt, job.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return job, nil
}

// ListActive returns pending/running jobs for library-facing refresh
// indicators. Callers still apply per-library permission filtering.
func (r *ImportJobRepository) ListActive(ctx context.Context) ([]model.ImportJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, library_id, status, total_items, done_items, stage, created_at, updated_at
		FROM import_jobs WHERE status IN ('pending', 'running') ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	jobs := make([]model.ImportJob, 0)
	for rows.Next() {
		var job model.ImportJob
		if err := rows.Scan(&job.ID, &job.LibraryID, &job.Status, &job.TotalItems, &job.DoneItems, &job.Stage, &job.CreatedAt, &job.UpdatedAt); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

// Get returns a single import job by ID.
func (r *ImportJobRepository) Get(ctx context.Context, id string) (*model.ImportJob, error) {
	var j model.ImportJob
	var errorMsg sql.NullString
	var parseWarnings sql.NullString
	err := r.db.QueryRowContext(ctx,
		"SELECT id, source_path, status, total_items, done_items, stage, library_id, error_msg, scanned_files, imported_items, updated_items, skipped_files, parse_warnings, duration_ms, created_at, updated_at FROM import_jobs WHERE id = ?", id,
	).Scan(
		&j.ID,
		&j.SourcePath,
		&j.Status,
		&j.TotalItems,
		&j.DoneItems,
		&j.Stage,
		&j.LibraryID,
		&errorMsg,
		&j.ScannedFiles,
		&j.ImportedItems,
		&j.UpdatedItems,
		&j.SkippedFiles,
		&parseWarnings,
		&j.DurationMS,
		&j.CreatedAt,
		&j.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if errorMsg.Valid {
		j.ErrorMsg = errorMsg.String
	}
	j.ParseWarnings = parseWarningsFromDB(parseWarnings)
	j.Progress = computeJobProgress(&j)
	return &j, nil
}

// UpdateProgress updates the job's progress counters, status and stage.
// Stage is one of scanning / parsing / importing / done, or "" when unknown.
func (r *ImportJobRepository) UpdateProgress(ctx context.Context, id string, total, done int, status, stage string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE import_jobs SET total_items = ?, done_items = ?, status = ?, stage = ?, updated_at = ? WHERE id = ?",
		total, done, status, stage, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

// computeJobProgress derives the 0-100 progress percentage for API consumers.
// A finished job is 100; a running job only reports a determinate percentage
// once the candidate total is known. Failed jobs keep their partial ratio.
func computeJobProgress(j *model.ImportJob) int {
	if j.Status == "done" || j.Status == "completed" || j.Status == "success" {
		return 100
	}
	if j.TotalItems <= 0 {
		return 0
	}
	if j.DoneItems >= j.TotalItems {
		return 100
	}
	if j.DoneItems <= 0 {
		return 0
	}
	return j.DoneItems * 100 / j.TotalItems
}

// UpdateCancelled marks a job cancelled (e.g. its library was deleted
// mid-import), preserving the counters reached before cancellation.
func (r *ImportJobRepository) UpdateCancelled(ctx context.Context, id string, total, done int) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE import_jobs SET total_items = ?, done_items = ?, status = 'cancelled', stage = '', updated_at = ? WHERE id = ?",
		total, done, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

// UpdateError sets the job status to error with a message.
func (r *ImportJobRepository) UpdateError(ctx context.Context, id, msg string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE import_jobs SET status = 'error', error_msg = ?, updated_at = ? WHERE id = ?",
		msg, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

// UpdateSummary persists the final import summary on a completed job.
func (r *ImportJobRepository) UpdateSummary(ctx context.Context, id string, summary *model.ImportSummary) error {
	if summary == nil {
		return nil
	}

	warnings := summary.ParseWarnings
	if warnings == nil {
		warnings = []string{}
	}
	warningsJSON, err := json.Marshal(warnings)
	if err != nil {
		return err
	}
	if warningsJSON == nil {
		warningsJSON = []byte("[]")
	}

	_, err = r.db.ExecContext(ctx,
		"UPDATE import_jobs SET scanned_files = ?, imported_items = ?, updated_items = ?, skipped_files = ?, parse_warnings = ?, duration_ms = ?, updated_at = ? WHERE id = ?",
		summary.ScannedFiles,
		summary.ImportedItems,
		summary.UpdatedItems,
		summary.SkippedFiles,
		string(warningsJSON),
		summary.Duration.Milliseconds(),
		time.Now().UTC().Format(time.RFC3339),
		id,
	)
	return err
}

func parseWarningsFromDB(warnings sql.NullString) []string {
	if !warnings.Valid || warnings.String == "" {
		return []string{}
	}

	var parsed []string
	if err := json.Unmarshal([]byte(warnings.String), &parsed); err != nil {
		return []string{warnings.String}
	}
	if parsed == nil {
		return []string{}
	}
	return parsed
}
