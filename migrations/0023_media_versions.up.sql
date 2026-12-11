-- Migration 0023: Multiple versions of the same movie (Jellyfin-like).
-- Each version remains a media_items row (own file_path/playback); rows
-- belonging to one movie share version_group_id (the default version's
-- id). Listings show only the default version of a group; standalone
-- items keep version_group_id NULL.
ALTER TABLE media_items ADD COLUMN version_group_id TEXT;
ALTER TABLE media_items ADD COLUMN version_label TEXT NOT NULL DEFAULT '';
ALTER TABLE media_items ADD COLUMN version_is_default INTEGER NOT NULL DEFAULT 0;

CREATE INDEX idx_media_version_group ON media_items(version_group_id);
