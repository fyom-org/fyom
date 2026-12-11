-- Migration 0023 down: drop multiple-version grouping columns.
DROP INDEX IF EXISTS idx_media_version_group;
ALTER TABLE media_items DROP COLUMN version_group_id;
ALTER TABLE media_items DROP COLUMN version_label;
ALTER TABLE media_items DROP COLUMN version_is_default;
