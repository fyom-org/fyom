package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/fyom-org/fyom/internal/model"
)

// WatchProgress represents a user's playback position for a media item.
type WatchProgress struct {
	UserID      string `db:"user_id"`
	MediaItemID string `db:"media_item_id"`
	Position    int    `db:"position"`
	Duration    int    `db:"duration"`
	Finished    bool   `db:"finished"`
	UpdatedAt   string `db:"updated_at"`
}

// MediaItemWithProgress joins media_items with watch_progress.
type MediaItemWithProgress struct {
	model.MediaItem
	Position  int    `db:"position"`
	Duration  int    `db:"duration"`
	Finished  bool   `db:"finished"`
	ShowTitle string `db:"show_title"`
}

// UpsertProgress inserts or updates watch progress for a user/media pair.
func (r *MediaRepository) UpsertProgress(ctx context.Context, userID, mediaItemID string, position, duration int, finished bool) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `INSERT INTO watch_progress
		(user_id, media_item_id, position, duration, finished, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, media_item_id) DO UPDATE SET
			position = excluded.position,
			duration = excluded.duration,
			finished = excluded.finished,
			updated_at = excluded.updated_at`,
		userID, mediaItemID, position, duration, boolToInt(finished), now)
	return err
}

// GetProgress returns watch progress for a user/media pair.
func (r *MediaRepository) GetProgress(ctx context.Context, userID, mediaItemID string) (*WatchProgress, error) {
	var wp WatchProgress
	err := r.db.QueryRowContext(ctx, `SELECT user_id, media_item_id, position, duration, finished, updated_at
		FROM watch_progress WHERE user_id = ? AND media_item_id = ?`, userID, mediaItemID,
	).Scan(&wp.UserID, &wp.MediaItemID, &wp.Position, &wp.Duration, &wp.Finished, &wp.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &wp, nil
}

// FinishProgress marks existing unfinished progress rows as finished.
// Missing rows are left untouched: Continue Watching only lists rows that
// already have a position.
func (r *MediaRepository) FinishProgress(ctx context.Context, userID string, mediaItemIDs []string) error {
	if len(mediaItemIDs) == 0 {
		return nil
	}
	placeholders := make([]string, len(mediaItemIDs))
	args := make([]interface{}, 0, len(mediaItemIDs)+2)
	args = append(args, time.Now().UTC().Format(time.RFC3339), userID)
	for i, id := range mediaItemIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	_, err := r.db.ExecContext(ctx, `UPDATE watch_progress
		SET finished = 1, updated_at = ?
		WHERE user_id = ? AND finished = 0 AND media_item_id IN (`+strings.Join(placeholders, ",")+`)`,
		args...)
	return err
}

// GetContinueWatching returns media items with unfinished progress for a user.
// allowedLibraryIDs: nil means no filter (admin), non-empty filters by m.library_id IN (...).
// showID, when set, keeps only episodes of that show.
func (r *MediaRepository) GetContinueWatching(ctx context.Context, userID string, limit int, allowedLibraryIDs []string, showID string) ([]MediaItemWithProgress, error) {
	query := "SELECT " + PrefixedMediaColumns("m") + `,
		w.position, w.duration, w.finished,
		COALESCE(parent.title, '') AS show_title
		FROM watch_progress w
		JOIN media_items m ON m.id = w.media_item_id
		LEFT JOIN media_items parent ON parent.id = m.parent_id AND parent.library_id = m.library_id
		WHERE w.user_id = ? AND w.finished = 0 AND w.position > 0`
	args := []interface{}{userID}

	if allowedLibraryIDs != nil {
		placeholders := make([]string, len(allowedLibraryIDs))
		for i, id := range allowedLibraryIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query += fmt.Sprintf(" AND m.library_id IN (%s)", strings.Join(placeholders, ","))
	}
	if showID != "" {
		query += " AND m.parent_id = ?"
		args = append(args, showID)
	}

	query += " AND m.status = 'available' AND " + VisibleVersionPredicate("m")
	query += " ORDER BY w.updated_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var items []MediaItemWithProgress
	for rows.Next() {
		var item MediaItemWithProgress
		// Scan order must match MediaColumns (see PrefixedMediaColumns),
		// followed by the watch_progress columns. Nullable columns scan
		// through sql.Null* temporaries, mirroring scanMediaItem.
		var parentID sql.NullString
		var season, episode sql.NullInt64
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
		if err := rows.Scan(
			&item.ID, &item.Type, &item.Title, &sortTitle, &year, &overview, &rating, &duration,
			&item.FilePath, &rootPath, &primaryPath, &nfoPath, &posterPath, &backdropPath,
			&parentID, &season, &episode,
			&metadataSource, &providerID, &libraryID, &status, &createdAt, &updatedAt,
			&mpaa, &genres, &studios, &actors, &uniqueIDs, &premiered, &outline, &tagline,
			&countries, &directors, &credits, &tags, &setName, &setOverview, &videoCodec,
			&videoWidth, &videoHeight, &videoDurationSeconds, &audioCodec, &audioChannels,
			&subtitleLanguages, &aired, &logoPath, &language, &countryCode, &customRating,
			&collectionNumber, &endDate, &releaseDate, &displayOrder, &originalTitle,
			&userRating, &dateAdded, &lastPlayed, &playcount, &versionGroupID, &versionLabel, &versionIsDefault, &ratings, &importSignature,
			&item.Position, &item.Duration, &item.Finished, &item.ShowTitle,
		); err != nil {
			return nil, err
		}
		item.SortTitle = stringFromNullString(sortTitle)
		item.Year = intFromNullInt64(year)
		item.Overview = stringFromNullString(overview)
		item.Rating = floatFromNullFloat64(rating)
		item.MediaItem.Duration = intFromNullInt64(duration)
		item.RootPath = stringFromNullString(rootPath)
		item.PrimaryPath = stringFromNullString(primaryPath)
		item.NFOPath = stringFromNullString(nfoPath)
		item.PosterPath = stringFromNullString(posterPath)
		item.BackdropPath = stringFromNullString(backdropPath)
		item.ParentID = stringFromNullString(parentID)
		item.Season = intPtrFromNullInt64(season)
		item.Episode = intPtrFromNullInt64(episode)
		item.MetadataSource = stringFromNullString(metadataSource)
		item.ProviderID = stringFromNullString(providerID)
		item.LibraryID = stringFromNullString(libraryID)
		item.Status = stringFromNullString(status)
		item.CreatedAt = stringFromNullString(createdAt)
		item.UpdatedAt = stringFromNullString(updatedAt)
		item.MPAA = stringFromNullString(mpaa)
		item.Genres = stringFromNullString(genres)
		item.Studios = stringFromNullString(studios)
		item.Actors = stringFromNullString(actors)
		item.UniqueIDs = stringFromNullString(uniqueIDs)
		item.Premiered = stringFromNullString(premiered)
		item.Outline = stringFromNullString(outline)
		item.Tagline = stringFromNullString(tagline)
		item.Countries = stringFromNullString(countries)
		item.Directors = stringFromNullString(directors)
		item.Credits = stringFromNullString(credits)
		item.Tags = stringFromNullString(tags)
		item.SetName = stringFromNullString(setName)
		item.SetOverview = stringFromNullString(setOverview)
		item.VideoCodec = stringFromNullString(videoCodec)
		item.VideoWidth = intFromNullInt64(videoWidth)
		item.VideoHeight = intFromNullInt64(videoHeight)
		item.VideoDurationSeconds = intFromNullInt64(videoDurationSeconds)
		item.AudioCodec = stringFromNullString(audioCodec)
		item.AudioChannels = intFromNullInt64(audioChannels)
		item.SubtitleLanguages = stringFromNullString(subtitleLanguages)
		item.Aired = stringFromNullString(aired)
		item.LogoPath = stringFromNullString(logoPath)
		item.Language = stringFromNullString(language)
		item.CountryCode = stringFromNullString(countryCode)
		item.CustomRating = stringFromNullString(customRating)
		item.CollectionNumber = stringFromNullString(collectionNumber)
		item.EndDate = stringFromNullString(endDate)
		item.ReleaseDate = stringFromNullString(releaseDate)
		item.DisplayOrder = stringFromNullString(displayOrder)
		item.OriginalTitle = stringFromNullString(originalTitle)
		item.UserRating = floatFromNullFloat64(userRating)
		item.DateAdded = stringFromNullString(dateAdded)
		item.LastPlayed = stringFromNullString(lastPlayed)
		item.Playcount = intFromNullInt64(playcount)
		item.VersionGroupID = stringFromNullString(versionGroupID)
		item.VersionLabel = stringFromNullString(versionLabel)
		item.VersionIsDefault = versionIsDefault.Valid && versionIsDefault.Int64 == 1
		item.Ratings = stringFromNullString(ratings)
		item.ImportSignature = stringFromNullString(importSignature)
		items = append(items, item)
	}
	return items, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
