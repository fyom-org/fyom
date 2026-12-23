package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/fyom-org/fyom/internal/model"
)

// ListVersions returns every version row belonging to a multi-version
// group, in presentation order (default version first, then descending
// resolution / alphabetical by label).
func (r *MediaRepository) ListVersions(ctx context.Context, groupID string) ([]model.MediaItem, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+mediaColumns+` FROM media_items WHERE version_group_id = ?`, groupID)
	if err != nil {
		return nil, err
	}

	items, err := ScanMediaItemRows(rows)
	if err != nil {
		return nil, err
	}
	model.SortMediaVersions(items)
	return items, nil
}

// FindVersionGroupByRoot returns the version group already attached to a
// movie/show root path, or "" when the root has no grouped members. It is
// used when a newly added version file becomes the default before any
// row for that file exists.
func (r *MediaRepository) FindVersionGroupByRoot(ctx context.Context, libraryID, rootPath, mediaType string) (string, error) {
	var groupID string
	err := r.db.QueryRowContext(ctx,
		`SELECT version_group_id FROM media_items
		 WHERE library_id = ? AND root_path = ? AND type = ?
		   AND version_group_id IS NOT NULL AND version_group_id != ''
		 ORDER BY version_is_default DESC, id ASC
		 LIMIT 1`,
		libraryID, rootPath, mediaType,
	).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return groupID, nil
}

// VersionGroupExists reports whether any media row still belongs to the
// group. It is used when deciding whether a newly discovered lone file
// should rejoin a pre-existing version group.
func (r *MediaRepository) VersionGroupExists(ctx context.Context, groupID string) (bool, error) {
	if groupID == "" {
		return false, nil
	}
	var one int
	err := r.db.QueryRowContext(ctx,
		`SELECT 1 FROM media_items WHERE version_group_id = ? LIMIT 1`, groupID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// FindVersionGroupDefaultID returns the current default row of a group,
// or "" when the group has no default.
func (r *MediaRepository) FindVersionGroupDefaultID(ctx context.Context, groupID string) (string, error) {
	if groupID == "" {
		return "", nil
	}
	var id string
	err := r.db.QueryRowContext(ctx,
		`SELECT id FROM media_items
		 WHERE version_group_id = ? AND version_is_default = 1
		 ORDER BY id ASC LIMIT 1`, groupID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

// PromoteAvailableVersionDefaults moves the default flag (and the
// watch state attached to it) to an available sibling when a group's
// current default is unavailable. Groups whose default is available
// are untouched. It is safe to call after any status change: groups
// that already have an available default are skipped. Returns the
// number of promoted groups.
func (r *MediaRepository) PromoteAvailableVersionDefaults(ctx context.Context, libraryID string) (int, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT g.version_group_id, g.id, d.id
		FROM media_items d
		JOIN media_items g ON g.version_group_id = d.version_group_id
		WHERE d.library_id = ?
		  AND d.version_group_id IS NOT NULL AND d.version_group_id != ''
		  AND d.version_is_default = 1
		  AND d.status != 'available'
		  AND g.status = 'available'
		  AND g.id != d.id
		ORDER BY g.version_group_id, g.version_is_default DESC, g.id ASC`, libraryID)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	type promotion struct {
		groupID, fromID, toID string
	}
	seen := map[string]bool{}
	var promotions []promotion
	for rows.Next() {
		var groupID, candidateID, defaultID string
		if err := rows.Scan(&groupID, &candidateID, &defaultID); err != nil {
			return 0, err
		}
		if seen[groupID] {
			continue
		}
		seen[groupID] = true
		promotions = append(promotions, promotion{groupID: groupID, fromID: defaultID, toID: candidateID})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	promoted := 0
	for _, p := range promotions {
		if err := r.SetVersionGroupDefault(ctx, p.groupID, p.toID, p.fromID); err != nil {
			return promoted, err
		}
		promoted++
	}
	return promoted, nil
}

// SetVersionGroupDefault atomically makes defaultID the only default of
// the group. Watch progress and user status follow the logical media
// item, so when the default changes they are moved from
// previousDefaultID to the new default (newer rows win on conflict).
func (r *MediaRepository) SetVersionGroupDefault(ctx context.Context, groupID, defaultID, previousDefaultID string) error {
	if groupID == "" || defaultID == "" {
		return nil
	}
	return WithSQLiteBusyRetry(ctx, func() error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()

		if _, err := tx.ExecContext(ctx,
			`UPDATE media_items SET version_is_default = 0 WHERE version_group_id = ?`, groupID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE media_items SET version_is_default = 1 WHERE id = ? AND version_group_id = ?`,
			defaultID, groupID); err != nil {
			return err
		}
		if previousDefaultID != "" && previousDefaultID != defaultID {
			if err := transferVersionStateTx(ctx, tx, previousDefaultID, defaultID); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}

// transferVersionStateTx moves watch state from one version row to
// another. If the destination already has a row for a user, the row with
// the newer updated_at wins.
func transferVersionStateTx(ctx context.Context, tx *sql.Tx, fromID, toID string) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO watch_progress (user_id, media_item_id, position, duration, finished, updated_at)
		SELECT user_id, ?, position, duration, finished, updated_at
		FROM watch_progress WHERE media_item_id = ?
		ON CONFLICT(user_id, media_item_id) DO UPDATE SET
			position = CASE WHEN excluded.updated_at > watch_progress.updated_at
				THEN excluded.position ELSE watch_progress.position END,
			duration = CASE WHEN excluded.updated_at > watch_progress.updated_at
				THEN excluded.duration ELSE watch_progress.duration END,
			finished = CASE WHEN excluded.updated_at > watch_progress.updated_at
				THEN excluded.finished ELSE watch_progress.finished END,
			updated_at = MAX(excluded.updated_at, watch_progress.updated_at)`,
		toID, fromID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM watch_progress WHERE media_item_id = ?`, fromID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_media_status (user_id, media_item_id, status, created_at, updated_at)
		SELECT user_id, ?, status, created_at, updated_at
		FROM user_media_status WHERE media_item_id = ?
		ON CONFLICT(user_id, media_item_id) DO UPDATE SET
			status = CASE WHEN excluded.updated_at > user_media_status.updated_at
				THEN excluded.status ELSE user_media_status.status END,
			updated_at = MAX(excluded.updated_at, user_media_status.updated_at)`,
		toID, fromID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`DELETE FROM user_media_status WHERE media_item_id = ?`, fromID)
	return err
}

// VisibleVersionPredicate returns a SQL predicate selecting exactly one
// representative row per version group: the default when it is
// available, otherwise an available sibling, otherwise the default /
// lowest id. Standalone items are always visible. This keeps listings
// to one row per logical item even if the default file is missing.
func VisibleVersionPredicate(alias string) string {
	return fmt.Sprintf(`(
	%[1]s.version_group_id IS NULL OR %[1]s.version_group_id = ''
	OR %[1]s.id = (
		SELECT v.id FROM media_items v
		WHERE v.version_group_id = %[1]s.version_group_id
		ORDER BY CASE WHEN v.status = 'available' THEN 0 ELSE 1 END,
			v.version_is_default DESC, v.id ASC
		LIMIT 1
	))`, alias)
}

// VisibleVersionPredicateDefaultFirst is the navigation-oriented
// representative predicate: the default row is preferred regardless of
// availability, falling back to the lowest id only when no default
// exists. Episode navigation anchors on the default version ID, so this
// keeps the list and detail page in agreement.
func VisibleVersionPredicateDefaultFirst(alias string) string {
	return fmt.Sprintf(`(
	%[1]s.version_group_id IS NULL OR %[1]s.version_group_id = ''
	OR %[1]s.id = (
		SELECT v.id FROM media_items v
		WHERE v.version_group_id = %[1]s.version_group_id
		ORDER BY v.version_is_default DESC, v.id ASC
		LIMIT 1
	))`, alias)
}
