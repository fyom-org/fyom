package repository

import (
	"context"

	"github.com/fyom/fyom/internal/model"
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
