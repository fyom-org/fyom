-- Migration 0025 down: drop guest singleton index and disabled column.
DROP INDEX IF EXISTS idx_users_guest_singleton;
ALTER TABLE users DROP COLUMN disabled;
