-- Rebuild import_jobs with the original status CHECK (no 'cancelled').
-- Fails if cancelled jobs exist; delete or update those rows first.
CREATE TABLE import_jobs_old (
    id              TEXT PRIMARY KEY,
    source_path     TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending', 'running', 'done', 'error')),
    total_items     INTEGER DEFAULT 0,
    done_items      INTEGER DEFAULT 0,
    error_msg       TEXT,
    created_at      TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at      TEXT NOT NULL DEFAULT (datetime('now')),
    library_id      TEXT NOT NULL DEFAULT 'default',
    scanned_files   INTEGER NOT NULL DEFAULT 0,
    imported_items  INTEGER NOT NULL DEFAULT 0,
    updated_items   INTEGER NOT NULL DEFAULT 0,
    skipped_files   INTEGER NOT NULL DEFAULT 0,
    parse_warnings  TEXT NOT NULL DEFAULT '[]',
    duration_ms     INTEGER NOT NULL DEFAULT 0,
    stage           TEXT NOT NULL DEFAULT ''
);

INSERT INTO import_jobs_old (
    id, source_path, status, total_items, done_items, error_msg,
    created_at, updated_at, library_id, scanned_files, imported_items,
    updated_items, skipped_files, parse_warnings, duration_ms, stage
)
SELECT
    id, source_path, status, total_items, done_items, error_msg,
    created_at, updated_at, library_id, scanned_files, imported_items,
    updated_items, skipped_files, parse_warnings, duration_ms, stage
FROM import_jobs;

DROP TABLE import_jobs;
ALTER TABLE import_jobs_old RENAME TO import_jobs;

CREATE INDEX IF NOT EXISTS idx_import_status ON import_jobs(status);
CREATE INDEX IF NOT EXISTS idx_import_jobs_library ON import_jobs(library_id);
