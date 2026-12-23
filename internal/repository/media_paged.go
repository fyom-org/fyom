package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/fyom-org/fyom/internal/model"
)

// MediaListFilter describes the server-side filters for media listing.
//
// The string-array fields (Genre, Studio, …) and Actor/UniqueID match
// against the JSON columns on media_items via SQLite json_each(); see
// arrayMembershipClause. Matching is exact after trimming whitespace and
// case-insensitive. Empty fields add no clause.
//
// AllowedLibraryIDs: nil means no library filter (admin), empty means no
// results, non-empty filters by library_id IN (...).
type MediaListFilter struct {
	Type              string
	Query             string
	Sort              string
	HideMissing       bool
	AllowedLibraryIDs []string

	Genre            string
	Studio           string
	Country          string
	Director         string
	Credit           string
	Tag              string
	SubtitleLanguage string

	// Actor matches $.name of any element of the actors JSON array,
	// regardless of the element's credit type (Actor/GuestStar/…).
	Actor string

	// UniqueID is "provider:value" (e.g. "imdb:tt0816692") matched against
	// the unique_ids JSON object. A malformed value matches nothing; the
	// HTTP handler rejects it with 400 before it gets here.
	UniqueID string
}

// safeJSONArrayExpr returns a SQL expression yielding the column when it
// holds a JSON array and '[]' otherwise. Importers write ” for "no
// values" and legacy/hand-edited rows may hold NULL or malformed JSON;
// json_each() on any of those would error (or worse, fail the whole
// listing query), so every value must pass through here first. The CASE
// arms evaluate in order, so json_valid/json_type only run on non-empty
// text. col must be a hardcoded column name, never user input.
func safeJSONArrayExpr(col string) string {
	return fmt.Sprintf(
		"(CASE WHEN %s IS NULL THEN '[]' WHEN trim(%s) = '' THEN '[]' WHEN NOT json_valid(%s) THEN '[]' WHEN json_type(%s) != 'array' THEN '[]' ELSE %s END)",
		col, col, col, col, col,
	)
}

// safeJSONObjectExpr is safeJSONArrayExpr for JSON-object columns
// (unique_ids); non-object values fall back to '{}'.
func safeJSONObjectExpr(col string) string {
	return fmt.Sprintf(
		"(CASE WHEN %s IS NULL THEN '{}' WHEN trim(%s) = '' THEN '{}' WHEN NOT json_valid(%s) THEN '{}' WHEN json_type(%s) != 'object' THEN '{}' ELSE %s END)",
		col, col, col, col, col,
	)
}

// arrayMembershipClause builds an EXISTS clause testing membership of one
// value in a JSON-array column via json_each(). col must be a hardcoded
// column name; val is bound as a parameter.
func arrayMembershipClause(col, val string) (string, []interface{}) {
	clause := fmt.Sprintf(
		"EXISTS (SELECT 1 FROM json_each(%s) AS je WHERE trim(CAST(je.value AS TEXT)) COLLATE NOCASE = ?)",
		safeJSONArrayExpr(col),
	)
	return clause, []interface{}{strings.TrimSpace(val)}
}

// buildMediaListWhere assembles the WHERE clause shared by ListPaged and
// DistinctGenres. includeGenre=false drops only the genre clause, so facet
// queries keep listing every genre the other filters still allow. useFTS
// controls the title-search candidate index; the final LIKE predicate is
// always present.
func buildMediaListWhere(filter MediaListFilter, includeGenre, useFTS bool) (string, []interface{}) {
	var whereClauses []string
	var whereArgs []interface{}

	if filter.Type != "" {
		if strings.Contains(filter.Type, ",") {
			types := strings.Split(filter.Type, ",")
			placeholders := make([]string, len(types))
			for i, t := range types {
				placeholders[i] = "?"
				whereArgs = append(whereArgs, strings.TrimSpace(t))
			}
			whereClauses = append(whereClauses, fmt.Sprintf("media_items.type IN (%s)", strings.Join(placeholders, ",")))
		} else {
			whereClauses = append(whereClauses, "media_items.type = ?")
			whereArgs = append(whereArgs, filter.Type)
		}
	}

	if filter.Query != "" {
		pattern := "%" + filter.Query + "%"
		clause, args := MediaTitleSearchPredicate("media_items", filter.Query, pattern, false, useFTS)
		whereClauses = append(whereClauses, clause)
		whereArgs = append(whereArgs, args...)
	}

	if filter.AllowedLibraryIDs != nil {
		if len(filter.AllowedLibraryIDs) == 0 {
			whereClauses = append(whereClauses, "1 = 0")
		} else {
			placeholders := make([]string, len(filter.AllowedLibraryIDs))
			for i, id := range filter.AllowedLibraryIDs {
				placeholders[i] = "?"
				whereArgs = append(whereArgs, id)
			}
			whereClauses = append(whereClauses, fmt.Sprintf("media_items.library_id IN (%s)", strings.Join(placeholders, ",")))
		}
	}

	if filter.HideMissing {
		whereClauses = append(whereClauses, "media_items.status = 'available'")
	}

	// Only one representative version of a multi-version group is
	// list-visible. Prefer the default when it is available so a missing
	// default does not hide a playable sibling.
	whereClauses = append(whereClauses, VisibleVersionPredicate("media_items"))

	arrayFilters := []struct {
		col string
		val string
	}{
		{"genres", filter.Genre},
		{"studios", filter.Studio},
		{"countries", filter.Country},
		{"directors", filter.Director},
		{"credits", filter.Credit},
		{"tags", filter.Tag},
		{"subtitle_languages", filter.SubtitleLanguage},
	}
	for _, af := range arrayFilters {
		if af.col == "genres" && !includeGenre {
			continue
		}
		if strings.TrimSpace(af.val) == "" {
			continue
		}
		clause, args := arrayMembershipClause(af.col, af.val)
		whereClauses = append(whereClauses, clause)
		whereArgs = append(whereArgs, args...)
	}

	if actor := strings.TrimSpace(filter.Actor); actor != "" {
		clause := fmt.Sprintf(
			"EXISTS (SELECT 1 FROM json_each(%s) AS je WHERE trim(CAST(json_extract(je.value, '$.name') AS TEXT)) COLLATE NOCASE = ?)",
			safeJSONArrayExpr("actors"),
		)
		whereClauses = append(whereClauses, clause)
		whereArgs = append(whereArgs, actor)
	}

	if uniqueID := strings.TrimSpace(filter.UniqueID); uniqueID != "" {
		providerID, value, found := strings.Cut(uniqueID, ":")
		providerID = strings.TrimSpace(providerID)
		value = strings.TrimSpace(value)
		if !found || providerID == "" || value == "" {
			whereClauses = append(whereClauses, "1 = 0")
		} else {
			clause := fmt.Sprintf(
				"EXISTS (SELECT 1 FROM json_each(%s) AS je WHERE je.key COLLATE NOCASE = ? AND trim(CAST(je.value AS TEXT)) COLLATE NOCASE = ?)",
				safeJSONObjectExpr("unique_ids"),
			)
			whereClauses = append(whereClauses, clause)
			whereArgs = append(whereArgs, providerID, value)
		}
	}

	var where string
	if len(whereClauses) > 0 {
		where = " WHERE " + strings.Join(whereClauses, " AND ")
	}
	return where, whereArgs
}

// ListPaged returns a paginated, filtered, and sorted list of media items
// and the total count matching the filters. A read may find the FTS index
// missing or corrupt; in that case the original LIKE-only path is used.
func (r *MediaRepository) ListPaged(ctx context.Context, page, limit int, filter MediaListFilter) ([]model.MediaItem, int, error) {
	useFTS, err := r.ShouldUseMediaSearchFTS(ctx, filter.Query)
	if err != nil {
		return nil, 0, err
	}

	items, total, err := r.listPaged(ctx, page, limit, filter, useFTS)
	if err != nil && useFTS && CanUseMediaSearchFTS(filter.Query) && IsMediaSearchFTSError(err) {
		return r.listPaged(ctx, page, limit, filter, false)
	}
	return items, total, err
}

// listPaged runs the listing with or without the FTS candidate index. A
// failed FTS lookup is retried through the original LIKE path by
// ListPaged, so a missing/corrupt index cannot break search.
func (r *MediaRepository) listPaged(ctx context.Context, page, limit int, filter MediaListFilter, useFTS bool) ([]model.MediaItem, int, error) {
	where, whereArgs := buildMediaListWhere(filter, true, useFTS)

	orderBy := "CASE WHEN sort_title IS NULL OR sort_title = '' THEN title ELSE sort_title END ASC, title ASC"
	switch filter.Sort {
	case "title_desc":
		orderBy = "sort_title DESC, title DESC"
	case "year_asc":
		orderBy = "CASE WHEN year IS NULL OR year = 0 THEN 1 ELSE 0 END, year ASC, title ASC"
	case "year_desc":
		orderBy = "CASE WHEN year IS NULL OR year = 0 THEN 1 ELSE 0 END, year DESC, title ASC"
	case "rating_desc":
		orderBy = "CASE WHEN rating IS NULL OR rating = 0 THEN 1 ELSE 0 END, rating DESC, title ASC"
	case "created_desc":
		orderBy = "created_at DESC, title ASC"
	}

	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM media_items%s", where)
	if err := r.db.QueryRowContext(ctx, countQuery, whereArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	dataQuery := fmt.Sprintf(`SELECT %s FROM media_items%s
		ORDER BY %s LIMIT ? OFFSET ?`, mediaColumns, where, orderBy)
	dataArgs := append(whereArgs, limit, offset)

	rows, err := r.db.QueryContext(ctx, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	var items []model.MediaItem
	for rows.Next() {
		var m model.MediaItem
		if err := scanMediaItem(rows, &m); err != nil {
			return nil, 0, err
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

// DistinctGenres returns the sorted, de-duplicated genre facet values over
// the items matching filter (with the genre filter itself ignored, so a
// selected genre does not collapse the facet list to just itself). Values
// are trimmed, empty and non-text elements are skipped, and case variants
// of the same genre merge into one entry. Like ListPaged, it falls back
// to the original LIKE-only path if the FTS index is unavailable.
func (r *MediaRepository) DistinctGenres(ctx context.Context, filter MediaListFilter) ([]string, error) {
	useFTS, err := r.ShouldUseMediaSearchFTS(ctx, filter.Query)
	if err != nil {
		return nil, err
	}

	genres, err := r.distinctGenres(ctx, filter, useFTS)
	if err != nil && useFTS && CanUseMediaSearchFTS(filter.Query) && IsMediaSearchFTSError(err) {
		return r.distinctGenres(ctx, filter, false)
	}
	return genres, err
}

func (r *MediaRepository) distinctGenres(ctx context.Context, filter MediaListFilter, useFTS bool) ([]string, error) {
	where, whereArgs := buildMediaListWhere(filter, false, useFTS)

	facetClause := "typeof(je.value) = 'text' AND trim(je.value) != ''"
	if where == "" {
		where = " WHERE " + facetClause
	} else {
		where += " AND " + facetClause
	}

	query := fmt.Sprintf(
		"SELECT trim(je.value) AS genre FROM media_items, json_each(%s) AS je%s GROUP BY genre COLLATE NOCASE ORDER BY genre COLLATE NOCASE ASC",
		safeJSONArrayExpr("genres"), where,
	)

	rows, err := r.db.QueryContext(ctx, query, whereArgs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	genres := []string{}
	for rows.Next() {
		var genre string
		if err := rows.Scan(&genre); err != nil {
			return nil, err
		}
		genres = append(genres, genre)
	}
	return genres, rows.Err()
}
