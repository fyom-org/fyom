-- Migration 0031: stable version-group identity.
--
-- Version groups were originally identified by the default version's
-- media_items.id. That id changes when the default file disappears and a
-- sibling is promoted, which breaks the association with watch state and
-- makes concurrent/default bookkeeping fragile. New groups use a UUID
-- independent of any member row.
--
-- Existing movie rows keep their current (default-id) group identifier:
-- it is already stable enough for movies and is referenced by clients,
-- imports, and tests. The importer now prefers the existing group id
-- before allocating a new one.

-- Normalize any legacy duplicate defaults before enforcing one default
-- per group. The lowest rowid keeps the flag; this is deterministic and
-- only touches data that already violates the invariant.
UPDATE media_items SET version_is_default = 0
WHERE version_is_default = 1
  AND version_group_id IS NOT NULL
  AND version_group_id != ''
  AND rowid NOT IN (
      SELECT MIN(rowid) FROM media_items
      WHERE version_is_default = 1
        AND version_group_id IS NOT NULL
        AND version_group_id != ''
      GROUP BY version_group_id
  );

CREATE UNIQUE INDEX IF NOT EXISTS idx_media_version_group_default
    ON media_items(version_group_id)
    WHERE version_group_id IS NOT NULL
      AND version_group_id != ''
      AND version_is_default = 1;

CREATE INDEX IF NOT EXISTS idx_media_episode_version_group
    ON media_items(parent_id, season, episode, version_group_id);
