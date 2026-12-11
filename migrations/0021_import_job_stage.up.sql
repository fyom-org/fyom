-- Migration 0021: Track the current import stage on import jobs
-- (scanning / parsing / importing / done) so progress can be visualized
-- while a job runs, not only after it finishes.
ALTER TABLE import_jobs ADD COLUMN stage TEXT NOT NULL DEFAULT '';
