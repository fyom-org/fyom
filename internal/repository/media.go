package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/google/uuid"
)

const (
	defaultMediaStatus         = "available"
	defaultMediaProviderID     = "local"
	defaultMediaLibraryID      = "default"
	defaultMediaMetadataSource = "nfo"
)

// IntPtr returns a pointer to the given int value.
func IntPtr(v int) *int {
	return &v
}

// MediaRepository provides access to media_items.
type MediaRepository struct {
	db *DB
}

// NewMediaRepository creates a new MediaRepository.
func NewMediaRepository(db *DB) *MediaRepository {
	return &MediaRepository{db: db}
}

// MediaColumns is the canonical column list for media_items SELECT queries.
// Exported so handlers can build dynamic queries without hardcoding column names.
const MediaColumns = `id, type, title, sort_title, year, overview, rating, duration,
        file_path, root_path, primary_path, nfo_path, poster_path, backdrop_path, parent_id, season, episode,
        metadata_source, provider_id, library_id, status, created_at, updated_at,
        mpaa, genres, studios, actors, unique_ids, premiered, outline, tagline,
        countries, directors, credits, tags, set_name, set_overview, video_codec,
        video_width, video_height, video_duration_seconds, audio_codec, audio_channels,
        subtitle_languages, aired, logo_path, language, country_code, custom_rating,
        collection_number, end_date, release_date, display_order, original_title,
        user_rating, date_added, last_played, playcount, version_group_id, version_label, version_is_default, ratings, import_signature`

// PrefixedMediaColumns returns MediaColumns with every column qualified
// by the given table alias, for JOIN queries against media_items. The
// column set and order always follow MediaColumns, so scans built in
// MediaColumns order (see scanMediaItem) stay in sync by construction.
func PrefixedMediaColumns(prefix string) string {
	cols := strings.Split(MediaColumns, ",")
	for i, c := range cols {
		cols[i] = prefix + "." + strings.TrimSpace(c)
	}
	return strings.Join(cols, ", ")
}

const mediaColumns = MediaColumns

const mediaInsertColumns = `(id, type, title, sort_title, year, overview, rating, duration,
        file_path, root_path, primary_path, nfo_path, poster_path, backdrop_path, parent_id, season, episode,
        metadata_source, provider_id, library_id, status, created_at, updated_at,
        mpaa, genres, studios, actors, unique_ids, premiered, outline, tagline,
        countries, directors, credits, tags, set_name, set_overview, video_codec,
        video_width, video_height, video_duration_seconds, audio_codec, audio_channels,
        subtitle_languages, aired, logo_path, language, country_code, custom_rating,
        collection_number, end_date, release_date, display_order, original_title,
        user_rating, date_added, last_played, playcount, version_group_id, version_label, version_is_default, ratings, import_signature)`

// mediaInsertPlaceholders is built in init() from mediaInsertColumns so
// the placeholder count can never drift from the column list.
var mediaInsertPlaceholders string

func init() {
	columns := strings.Count(mediaInsertColumns, ",") + 1
	parts := make([]string, columns)
	for i := range parts {
		parts[i] = "?"
	}
	mediaInsertPlaceholders = "(" + strings.Join(parts, ", ") + ")"
}

func nullableParentID(parentID string) any {
	if parentID == "" {
		return nil
	}

	return parentID
}

func stringFromNullString(v sql.NullString) string {
	if !v.Valid {
		return ""
	}

	return v.String
}

func intPtrFromNullInt64(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}

	return IntPtr(int(v.Int64))
}

func normalizeMediaItemForWrite(m *model.MediaItem) {
	if m.ProviderID == "" {
		m.ProviderID = defaultMediaProviderID
	}

	if m.LibraryID == "" {
		m.LibraryID = defaultMediaLibraryID
	}

	if m.MetadataSource == "" {
		m.MetadataSource = defaultMediaMetadataSource
	}

	if m.Status == "" {
		m.Status = defaultMediaStatus
	}

	if m.PrimaryPath == "" && m.FilePath != "" {
		m.PrimaryPath = m.FilePath
	}

	if m.RootPath == "" {
		m.RootPath = "/"
	}
}

func scanMediaItem(scanner interface{ Scan(dest ...any) error }, m *model.MediaItem) error {
	// Legacy rows may carry NULLs in nullable text/numeric columns
	// (written by older importers or hand-edited DBs); scan through
	// sql.Null* wrappers so repair/listing tooling can read them
	// instead of failing with "converting NULL to string".
	var parentID sql.NullString
	var season sql.NullInt64
	var episode sql.NullInt64

	var sortTitle, overview, rootPath, primaryPath, nfoPath, posterPath, backdropPath sql.NullString
	var year, duration sql.NullInt64
	var rating sql.NullFloat64
	var metadataSource, providerID, libraryID, status, createdAt, updatedAt sql.NullString
	var mpaa, genres, studios, actors, uniqueIDs, premiered, outline, tagline sql.NullString
	var countries, directors, credits, tags, setName, setOverview, videoCodec sql.NullString
	var videoWidth, videoHeight, videoDurationSeconds sql.NullInt64
	var audioCodec sql.NullString
	var audioChannels sql.NullInt64
	var subtitleLanguages, aired, logoPath, language, countryCode, customRating sql.NullString
	var collectionNumber, endDate, releaseDate, displayOrder, originalTitle sql.NullString
	var userRating sql.NullFloat64
	var dateAdded, lastPlayed sql.NullString
	var playcount sql.NullInt64
	var versionGroupID, versionLabel sql.NullString
	var versionIsDefault sql.NullInt64
	var ratings sql.NullString
	var importSignature sql.NullString

	if err := scanner.Scan(
		&m.ID,
		&m.Type,
		&m.Title,
		&sortTitle,
		&year,
		&overview,
		&rating,
		&duration,
		&m.FilePath,
		&rootPath,
		&primaryPath,
		&nfoPath,
		&posterPath,
		&backdropPath,
		&parentID,
		&season,
		&episode,
		&metadataSource,
		&providerID,
		&libraryID,
		&status,
		&createdAt,
		&updatedAt,
		&mpaa,
		&genres,
		&studios,
		&actors,
		&uniqueIDs,
		&premiered,
		&outline,
		&tagline,
		&countries,
		&directors,
		&credits,
		&tags,
		&setName,
		&setOverview,
		&videoCodec,
		&videoWidth,
		&videoHeight,
		&videoDurationSeconds,
		&audioCodec,
		&audioChannels,
		&subtitleLanguages,
		&aired,
		&logoPath,
		&language,
		&countryCode,
		&customRating,
		&collectionNumber,
		&endDate,
		&releaseDate,
		&displayOrder,
		&originalTitle,
		&userRating,
		&dateAdded,
		&lastPlayed,
		&playcount,
		&versionGroupID,
		&versionLabel,
		&versionIsDefault,
		&ratings,
		&importSignature,
	); err != nil {
		return err
	}

	m.SortTitle = stringFromNullString(sortTitle)
	m.Year = intFromNullInt64(year)
	m.Overview = stringFromNullString(overview)
	m.Rating = floatFromNullFloat64(rating)
	m.Duration = intFromNullInt64(duration)
	m.RootPath = stringFromNullString(rootPath)
	m.PrimaryPath = stringFromNullString(primaryPath)
	m.NFOPath = stringFromNullString(nfoPath)
	m.PosterPath = stringFromNullString(posterPath)
	m.BackdropPath = stringFromNullString(backdropPath)
	m.ParentID = stringFromNullString(parentID)
	m.Season = intPtrFromNullInt64(season)
	m.Episode = intPtrFromNullInt64(episode)
	m.MetadataSource = stringFromNullString(metadataSource)
	m.ProviderID = stringFromNullString(providerID)
	m.LibraryID = stringFromNullString(libraryID)
	m.Status = stringFromNullString(status)
	m.CreatedAt = stringFromNullString(createdAt)
	m.UpdatedAt = stringFromNullString(updatedAt)
	m.MPAA = stringFromNullString(mpaa)
	m.Genres = stringFromNullString(genres)
	m.Studios = stringFromNullString(studios)
	m.Actors = stringFromNullString(actors)
	m.UniqueIDs = stringFromNullString(uniqueIDs)
	m.Premiered = stringFromNullString(premiered)
	m.Outline = stringFromNullString(outline)
	m.Tagline = stringFromNullString(tagline)
	m.Countries = stringFromNullString(countries)
	m.Directors = stringFromNullString(directors)
	m.Credits = stringFromNullString(credits)
	m.Tags = stringFromNullString(tags)
	m.SetName = stringFromNullString(setName)
	m.SetOverview = stringFromNullString(setOverview)
	m.VideoCodec = stringFromNullString(videoCodec)
	m.VideoWidth = intFromNullInt64(videoWidth)
	m.VideoHeight = intFromNullInt64(videoHeight)
	m.VideoDurationSeconds = intFromNullInt64(videoDurationSeconds)
	m.AudioCodec = stringFromNullString(audioCodec)
	m.AudioChannels = intFromNullInt64(audioChannels)
	m.SubtitleLanguages = stringFromNullString(subtitleLanguages)
	m.Aired = stringFromNullString(aired)
	m.LogoPath = stringFromNullString(logoPath)
	m.Language = stringFromNullString(language)
	m.CountryCode = stringFromNullString(countryCode)
	m.CustomRating = stringFromNullString(customRating)
	m.CollectionNumber = stringFromNullString(collectionNumber)
	m.EndDate = stringFromNullString(endDate)
	m.ReleaseDate = stringFromNullString(releaseDate)
	m.DisplayOrder = stringFromNullString(displayOrder)
	m.OriginalTitle = stringFromNullString(originalTitle)
	m.UserRating = floatFromNullFloat64(userRating)
	m.DateAdded = stringFromNullString(dateAdded)
	m.LastPlayed = stringFromNullString(lastPlayed)
	m.Playcount = intFromNullInt64(playcount)
	m.VersionGroupID = stringFromNullString(versionGroupID)
	m.VersionLabel = stringFromNullString(versionLabel)
	m.VersionIsDefault = versionIsDefault.Valid && versionIsDefault.Int64 == 1
	m.Ratings = stringFromNullString(ratings)
	m.ImportSignature = stringFromNullString(importSignature)

	return nil
}

func intFromNullInt64(v sql.NullInt64) int {
	if !v.Valid {
		return 0
	}
	return int(v.Int64)
}

func floatFromNullFloat64(v sql.NullFloat64) float64 {
	if !v.Valid {
		return 0
	}
	return v.Float64
}

// ScanMediaItemRows hydrates media rows using the same order as MediaColumns.
func ScanMediaItemRows(rows *sql.Rows) ([]model.MediaItem, error) {
	var items []model.MediaItem

	for rows.Next() {
		var m model.MediaItem
		if err := scanMediaItem(rows, &m); err != nil {
			return nil, err
		}

		items = append(items, m)
	}

	return items, rows.Err()
}

func scanMediaRow(row *sql.Row, m *model.MediaItem) error {
	return scanMediaItem(row, m)
}

// List returns all media items, optionally filtered by type.
func (r *MediaRepository) List(ctx context.Context, mediaType string) ([]model.MediaItem, error) {
	query := `SELECT ` + mediaColumns + ` FROM media_items`
	args := []interface{}{}

	if mediaType != "" {
		query += " WHERE type = ?"
		args = append(args, mediaType)
	}

	query += " ORDER BY sort_title ASC, title ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var items []model.MediaItem

	for rows.Next() {
		var m model.MediaItem
		if err := scanMediaItem(rows, &m); err != nil {
			return nil, err
		}

		items = append(items, m)
	}

	return items, rows.Err()
}

// ListByLibrary returns all media items belonging to a library,
// ordered deterministically (type, then creation) for repair/scan
// tooling that needs stable iteration over the full catalog.
func (r *MediaRepository) ListByLibrary(ctx context.Context, libraryID string) ([]model.MediaItem, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+mediaColumns+` FROM media_items WHERE library_id = ? ORDER BY type ASC, created_at ASC, id ASC`,
		libraryID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var items []model.MediaItem
	for rows.Next() {
		var m model.MediaItem
		if err := scanMediaItem(rows, &m); err != nil {
			return nil, err
		}
		items = append(items, m)
	}

	return items, rows.Err()
}

// Get returns a single media item by ID.
func (r *MediaRepository) Get(ctx context.Context, id string) (*model.MediaItem, error) {
	var m model.MediaItem

	err := scanMediaRow(r.db.QueryRowContext(ctx, `SELECT `+mediaColumns+` FROM media_items WHERE id = ?`, id), &m)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &m, nil
}

// Create inserts a new media item.
func (r *MediaRepository) Create(ctx context.Context, m *model.MediaItem) error {
	if m.ID == "" {
		m.ID = uuid.New().String()
	}

	now := time.Now().UTC().Format(time.RFC3339)
	m.CreatedAt = now
	m.UpdatedAt = now

	normalizeMediaItemForWrite(m)

	season := 0
	if m.Season != nil {
		season = *m.Season
	}

	episode := 0
	if m.Episode != nil {
		episode = *m.Episode
	}

	return WithSQLiteBusyRetry(ctx, func() error {
		_, err := r.db.ExecContext(ctx, `INSERT INTO media_items
            `+mediaInsertColumns+`
            VALUES `+mediaInsertPlaceholders,
			m.ID,
			m.Type,
			m.Title,
			m.SortTitle,
			m.Year,
			m.Overview,
			m.Rating,
			m.Duration,
			m.FilePath,
			m.RootPath,
			m.PrimaryPath,
			m.NFOPath,
			m.PosterPath,
			m.BackdropPath,
			nullableParentID(m.ParentID),
			season,
			episode,
			m.MetadataSource,
			m.ProviderID,
			m.LibraryID,
			m.Status,
			m.CreatedAt,
			m.UpdatedAt,
			m.MPAA,
			m.Genres,
			m.Studios,
			m.Actors,
			m.UniqueIDs,
			m.Premiered,
			m.Outline,
			m.Tagline,
			m.Countries,
			m.Directors,
			m.Credits,
			m.Tags,
			m.SetName,
			m.SetOverview,
			m.VideoCodec,
			m.VideoWidth,
			m.VideoHeight,
			m.VideoDurationSeconds,
			m.AudioCodec,
			m.AudioChannels,
			m.SubtitleLanguages,
			m.Aired,
			m.LogoPath,
			m.Language,
			m.CountryCode,
			m.CustomRating,
			m.CollectionNumber,
			m.EndDate,
			m.ReleaseDate,
			m.DisplayOrder,
			m.OriginalTitle,
			m.UserRating,
			m.DateAdded,
			m.LastPlayed,
			m.Playcount,
			m.VersionGroupID,
			m.VersionLabel,
			boolToInt(m.VersionIsDefault),
			m.Ratings,
			m.ImportSignature,
		)

		return err
	})
}

// Update modifies an existing media item by ID.
// Only updates user-editable/metadata fields; does not touch status.
func (r *MediaRepository) Update(ctx context.Context, m *model.MediaItem) error {
	now := time.Now().UTC().Format(time.RFC3339)
	m.UpdatedAt = now

	normalizeMediaItemForWrite(m)

	season := 0
	if m.Season != nil {
		season = *m.Season
	}

	episode := 0
	if m.Episode != nil {
		episode = *m.Episode
	}

	return WithSQLiteBusyRetry(ctx, func() error {
		_, err := r.db.ExecContext(ctx, `UPDATE media_items SET
            title = ?, sort_title = ?, year = ?, overview = ?, rating = ?,
            duration = ?, file_path = ?, root_path = ?, primary_path = ?, nfo_path = ?, poster_path = ?, backdrop_path = ?,
            parent_id = ?, season = ?, episode = ?, metadata_source = ?,
            provider_id = ?, library_id = ?, updated_at = ?,
            mpaa = ?, genres = ?, studios = ?, actors = ?, unique_ids = ?,
            premiered = ?, outline = ?, tagline = ?, countries = ?, directors = ?,
            credits = ?, tags = ?, set_name = ?, set_overview = ?, video_codec = ?,
            video_width = ?, video_height = ?, video_duration_seconds = ?,
            audio_codec = ?, audio_channels = ?, subtitle_languages = ?,
            aired = ?, logo_path = ?, language = ?, country_code = ?,
            custom_rating = ?, collection_number = ?, end_date = ?, release_date = ?,
            display_order = ?, original_title = ?, user_rating = ?, date_added = ?,
            last_played = ?, playcount = ?, version_group_id = ?, version_label = ?, version_is_default = ?, ratings = ?, import_signature = ?
            WHERE id = ?`,
			m.Title,
			m.SortTitle,
			m.Year,
			m.Overview,
			m.Rating,
			m.Duration,
			m.FilePath,
			m.RootPath,
			m.PrimaryPath,
			m.NFOPath,
			m.PosterPath,
			m.BackdropPath,
			nullableParentID(m.ParentID),
			season,
			episode,
			m.MetadataSource,
			m.ProviderID,
			m.LibraryID,
			m.UpdatedAt,
			m.MPAA,
			m.Genres,
			m.Studios,
			m.Actors,
			m.UniqueIDs,
			m.Premiered,
			m.Outline,
			m.Tagline,
			m.Countries,
			m.Directors,
			m.Credits,
			m.Tags,
			m.SetName,
			m.SetOverview,
			m.VideoCodec,
			m.VideoWidth,
			m.VideoHeight,
			m.VideoDurationSeconds,
			m.AudioCodec,
			m.AudioChannels,
			m.SubtitleLanguages,
			m.Aired,
			m.LogoPath,
			m.Language,
			m.CountryCode,
			m.CustomRating,
			m.CollectionNumber,
			m.EndDate,
			m.ReleaseDate,
			m.DisplayOrder,
			m.OriginalTitle,
			m.UserRating,
			m.DateAdded,
			m.LastPlayed,
			m.Playcount,
			m.VersionGroupID,
			m.VersionLabel,
			boolToInt(m.VersionIsDefault),
			m.Ratings,
			m.ImportSignature,
			m.ID,
		)

		return err
	})
}

// FindExistingItem returns the ID of a media item matching the given
// library_id, file_path, and type. Returns empty string if not found.
func (r *MediaRepository) FindExistingItem(ctx context.Context, libraryID, filePath, mediaType string) (string, error) {
	var id string

	err := r.db.QueryRowContext(ctx,
		"SELECT id FROM media_items WHERE library_id = ? AND file_path = ? AND type = ?",
		libraryID,
		filePath,
		mediaType,
	).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	return id, nil
}

// GetImportSignature returns the stored importer change-detection
// signature for an item ("" when never written by a signature-aware
// importer, e.g. rows predating migration 0027).
func (r *MediaRepository) GetImportSignature(ctx context.Context, id string) (string, error) {
	var sig sql.NullString
	err := r.db.QueryRowContext(ctx,
		"SELECT import_signature FROM media_items WHERE id = ?", id,
	).Scan(&sig)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return stringFromNullString(sig), nil
}

// LibraryItemPath is the minimal per-item location/status row the
// importer needs for scan-time missing reconciliation.
type LibraryItemPath struct {
	ID       string
	FilePath string
	RootPath string
	Status   string
}

// ListLibraryItemPaths returns id/path/status for every item in a library.
func (r *MediaRepository) ListLibraryItemPaths(ctx context.Context, libraryID string) ([]LibraryItemPath, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, COALESCE(file_path, ''), COALESCE(root_path, ''), COALESCE(status, '') FROM media_items WHERE library_id = ?",
		libraryID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []LibraryItemPath
	for rows.Next() {
		var it LibraryItemPath
		if err := rows.Scan(&it.ID, &it.FilePath, &it.RootPath, &it.Status); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// MarkItemsMissing sets status='missing' for the given item IDs.
func (r *MediaRepository) MarkItemsMissing(ctx context.Context, ids []string) error {
	return r.markItemsStatus(ctx, ids, "missing")
}

// MarkItemsAvailable sets status='available' for the given item IDs.
func (r *MediaRepository) MarkItemsAvailable(ctx context.Context, ids []string) error {
	return r.markItemsStatus(ctx, ids, "available")
}

// markItemsStatus updates status in chunks so the IN list stays well
// under SQLite's variable limit on huge libraries.
func (r *MediaRepository) markItemsStatus(ctx context.Context, ids []string, status string) error {
	const chunk = 500
	for start := 0; start < len(ids); start += chunk {
		end := start + chunk
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		placeholders := make([]string, len(batch))
		args := make([]any, 0, len(batch)+1)
		args = append(args, status)
		for i, id := range batch {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query := "UPDATE media_items SET status = ? WHERE id IN (" + strings.Join(placeholders, ",") + ")"
		if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return nil
}

// FindByRootPath returns the ID of a media item matching the given
// library_id, root_path, and type. Returns empty string if not found.
// Used for show lookups where file_path is empty and root_path is the show directory.
func (r *MediaRepository) FindByRootPath(ctx context.Context, libraryID, rootPath, mediaType string) (string, error) {
	var id string

	err := r.db.QueryRowContext(ctx,
		"SELECT id FROM media_items WHERE library_id = ? AND root_path = ? AND type = ?",
		libraryID,
		rootPath,
		mediaType,
	).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	return id, nil
}

// Delete removes a media item by ID. Watch progress is deleted in the
// same transaction: watch_progress.media_item_id has no ON DELETE
// CASCADE, so leaving those rows behind would make this delete fail
// with an FK constraint error (or orphan the progress).
func (r *MediaRepository) Delete(ctx context.Context, id string) error {
	return WithSQLiteBusyRetry(ctx, func() error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()

		if _, err := tx.ExecContext(ctx, "DELETE FROM watch_progress WHERE media_item_id = ?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM media_items WHERE id = ?", id); err != nil {
			return err
		}
		return tx.Commit()
	})
}

// DeleteShowWithEpisodes deletes a show and all its episodes plus watch progress in a transaction.
func (r *MediaRepository) DeleteShowWithEpisodes(ctx context.Context, showID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM watch_progress WHERE media_item_id IN (SELECT id FROM media_items WHERE parent_id = ?)", showID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM watch_progress WHERE media_item_id = ?", showID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM media_items WHERE parent_id = ?", showID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM media_items WHERE id = ?", showID); err != nil {
		return err
	}

	return tx.Commit()
}

// Count returns the total number of media items.
func (r *MediaRepository) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM media_items").Scan(&count)
	return count, err
}

// ListAiredRepresentativeEpisodeIDs returns the available representative
// episodes of a show that have aired, matching the denominator used for
// derived show watch status.
func (r *MediaRepository) ListAiredRepresentativeEpisodeIDs(ctx context.Context, showID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT e.id FROM media_items e
		WHERE e.parent_id = ? AND e.type = 'episode' AND e.status = 'available'
		AND `+VisibleVersionPredicate("e")+`
		AND (e.aired IS NULL OR e.aired = '' OR substr(e.aired, 1, 10) <= date('now'))
		ORDER BY e.id`, showID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetEpisodesByShowID returns all episodes for a given show, sorted by season and episode.
func (r *MediaRepository) GetEpisodesByShowID(ctx context.Context, showID string) ([]model.MediaItem, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, type, title, season, episode, duration, overview, poster_path, backdrop_path, provider_id, library_id, status
        FROM media_items WHERE parent_id = ? AND type = 'episode' AND `+VisibleVersionPredicateDefaultFirst("media_items")+`
        ORDER BY season ASC, episode ASC`, showID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var items []model.MediaItem

	for rows.Next() {
		var m model.MediaItem
		var season sql.NullInt64
		var episode sql.NullInt64

		if err := rows.Scan(
			&m.ID,
			&m.Type,
			&m.Title,
			&season,
			&episode,
			&m.Duration,
			&m.Overview,
			&m.PosterPath,
			&m.BackdropPath,
			&m.ProviderID,
			&m.LibraryID,
			&m.Status,
		); err != nil {
			return nil, err
		}

		m.Season = intPtrFromNullInt64(season)
		m.Episode = intPtrFromNullInt64(episode)

		items = append(items, m)
	}

	return items, rows.Err()
}
