package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/fyom/fyom/internal/model"
)

// UserMediaStatusRepository manages user media status (watching, want_to_watch, etc.).
type UserMediaStatusRepository struct {
	db *DB
}

// NewUserMediaStatusRepository creates a new UserMediaStatusRepository.
func NewUserMediaStatusRepository(db *DB) *UserMediaStatusRepository {
	return &UserMediaStatusRepository{db: db}
}

var validStatuses = map[string]bool{
	"none":          true,
	"want_to_watch": true,
	"watching":      true,
	"watched":       true,
	"dropped":       true,
}

// SetStatus sets the user's status for a media item.
func (r *UserMediaStatusRepository) SetStatus(ctx context.Context, userID, mediaItemID, status string) error {
	if !validStatuses[status] {
		return fmt.Errorf("invalid status: %s", status)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_media_status (user_id, media_item_id, status, created_at, updated_at)
		VALUES (?, ?, ?, datetime('now'), datetime('now'))
		ON CONFLICT(user_id, media_item_id) DO UPDATE SET
			status = excluded.status,
			updated_at = datetime('now')
	`, userID, mediaItemID, status)
	return err
}

// GetStatus returns the user's status for a media item.
func (r *UserMediaStatusRepository) GetStatus(ctx context.Context, userID, mediaItemID string) (string, error) {
	var status string
	err := r.db.QueryRowContext(ctx,
		"SELECT status FROM user_media_status WHERE user_id = ? AND media_item_id = ?",
		userID, mediaItemID,
	).Scan(&status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "none", nil
		}
		return "", err
	}
	return status, nil
}

// showEpisodeAggCTE aggregates per-show episode counts for one user.
// Only available, default-version episodes aired up to today count
// toward the denominator; empty aired (legacy rows) counts as aired.
const showEpisodeAggCTE = `WITH agg AS (
	SELECT e.parent_id AS show_id,
		COUNT(*) AS total,
		SUM(CASE WHEN es.status = 'watched' THEN 1 ELSE 0 END) AS watched_cnt,
		SUM(CASE WHEN es.status = 'watching' THEN 1 ELSE 0 END) AS watching_cnt,
		MAX(es.updated_at) AS agg_updated_at
	FROM media_items e
	LEFT JOIN user_media_status es ON es.media_item_id = e.id AND es.user_id = ?
	WHERE e.type = 'episode' AND e.status = 'available'
		AND (e.version_group_id IS NULL OR e.version_group_id = '' OR e.version_is_default = 1)
		AND (e.aired IS NULL OR e.aired = '' OR substr(e.aired, 1, 10) <= date('now'))
	GROUP BY e.parent_id
)`

// showEffectiveStatusCase is the derived-effective-status expression
// for a media_items row aliased m with LEFT JOINs s (explicit user
// status for m) and agg (episode aggregates for shows). Explicit
// want_to_watch/dropped on a show win (user intent); otherwise a
// show's status derives from its episodes (facts). Non-shows always
// use the explicit row status.
const showEffectiveStatusCase = `CASE
	WHEN m.type = 'show' AND COALESCE(a.total, 0) > 0 AND (s.status IS NULL OR s.status NOT IN ('want_to_watch', 'dropped'))
		THEN CASE WHEN a.watched_cnt = a.total THEN 'watched'
			WHEN a.watching_cnt > 0 OR a.watched_cnt > 0 THEN 'watching'
			ELSE 'none' END
	ELSE COALESCE(s.status, 'none')
END`

// GetItemsByStatus returns media items whose effective status
// (explicit row, or derived for shows) matches status, paginated.
// total is the full matching count ignoring limit/offset.
// allowedLibraryIDs nil means unrestricted; empty matches nothing.
func (r *UserMediaStatusRepository) GetItemsByStatus(ctx context.Context, userID, status string, limit, offset int, allowedLibraryIDs []string) ([]model.MediaItem, int, error) {
	if allowedLibraryIDs != nil && len(allowedLibraryIDs) == 0 {
		return []model.MediaItem{}, 0, nil
	}

	from := `FROM media_items m
	LEFT JOIN user_media_status s ON s.media_item_id = m.id AND s.user_id = ?
	LEFT JOIN agg a ON a.show_id = m.id`
	where := "(" + showEffectiveStatusCase + ") = ? AND m.status = 'available' AND (m.version_group_id IS NULL OR m.version_group_id = '' OR m.version_is_default = 1)"
	args := []interface{}{userID, userID, status}
	if allowedLibraryIDs != nil {
		placeholders := make([]string, len(allowedLibraryIDs))
		for i := range allowedLibraryIDs {
			placeholders[i] = "?"
		}
		where += fmt.Sprintf(" AND m.library_id IN (%s)", strings.Join(placeholders, ","))
		for _, id := range allowedLibraryIDs {
			args = append(args, id)
		}
	}

	var total int
	countQuery := showEpisodeAggCTE + " SELECT COUNT(*) " + from + " WHERE " + where
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataQuery := showEpisodeAggCTE + " SELECT " + PrefixedMediaColumns("m") + " " + from + " WHERE " + where + " ORDER BY COALESCE(s.updated_at, a.agg_updated_at, m.updated_at) DESC LIMIT ? OFFSET ?"
	dataArgs := append(append([]interface{}{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items, err := ScanMediaItemRows(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// GetShowEffectiveStatuses returns the effective status per show ID
// for one user (see showEffectiveStatusCase). Shows whose effective
// status is none/unknown are omitted from the map.
func (r *UserMediaStatusRepository) GetShowEffectiveStatuses(ctx context.Context, userID string, showIDs []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(showIDs) == 0 {
		return result, nil
	}

	placeholders := make([]string, len(showIDs))
	args := []interface{}{userID, userID}
	for i, id := range showIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}

	query := showEpisodeAggCTE + " SELECT m.id, " + showEffectiveStatusCase + ` FROM media_items m
	LEFT JOIN user_media_status s ON s.media_item_id = m.id AND s.user_id = ?
	LEFT JOIN agg a ON a.show_id = m.id
	WHERE m.type = 'show' AND m.id IN (` + strings.Join(placeholders, ",") + ")"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var id string
		var effective sql.NullString
		if err := rows.Scan(&id, &effective); err != nil {
			return nil, err
		}
		if effective.Valid && effective.String != "" && effective.String != "none" {
			result[id] = effective.String
		}
	}
	return result, rows.Err()
}

// GetStatusesForItems returns a map of media_item_id -> status for the given item IDs.
func (r *UserMediaStatusRepository) GetStatusesForItems(ctx context.Context, userID string, itemIDs []string) (map[string]string, error) {
	if len(itemIDs) == 0 {
		return map[string]string{}, nil
	}
	placeholders := make([]string, len(itemIDs))
	args := make([]interface{}, 0, len(itemIDs)+1)
	args = append(args, userID)
	for i, id := range itemIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	query := fmt.Sprintf(
		"SELECT media_item_id, status FROM user_media_status WHERE user_id = ? AND media_item_id IN (%s)",
		strings.Join(placeholders, ","),
	)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make(map[string]string, len(itemIDs))
	for rows.Next() {
		var itemID, status string
		if err := rows.Scan(&itemID, &status); err != nil {
			return nil, err
		}
		result[itemID] = status
	}
	return result, rows.Err()
}
