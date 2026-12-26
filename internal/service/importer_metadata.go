package service

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/fyom-org/fyom/internal/model"
)

// ensure io is used
var _ = io.Discard

func (imp *Importer) parseCandidateMetadata(ctx context.Context, candidates []ImportCandidate, unchanged map[string]ResolvedItem) {
	for i := range candidates {
		if ctx.Err() != nil {
			return
		}
		c := &candidates[i]
		if _, ok := unchanged[c.ID]; ok {
			continue
		}

		switch c.Kind {
		case ImportEntityShow:
			imp.parseShowMetadata(ctx, c)
		case ImportEntityMovie:
			imp.parseMovieMetadata(ctx, c)
		case ImportEntityEpisode:
			imp.parseEpisodeMetadata(ctx, c)
		}
	}
}

// parseShowMetadata reads and parses the tvshow.nFO for a show candidate.
func (imp *Importer) parseShowMetadata(ctx context.Context, c *ImportCandidate) {
	if c.NFOPath == "" {
		return
	}
	f, err := imp.fs.Open(ctx, c.NFOPath)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	showNFO, err := ParseShowNFO(f)
	if err != nil {
		return
	}

	c.ShowNFO = showNFO
	c.Evidence = append(c.Evidence, ImportEvidence{
		Rule:    "show_nfo_parsed",
		Weight:  100,
		Message: fmt.Sprintf("show title: %s", showNFO.Title),
	})
	c.Confidence = 100
}

// parseMovieMetadata reads and parses the movie NFO for a movie candidate.
func (imp *Importer) parseMovieMetadata(ctx context.Context, c *ImportCandidate) {
	if c.NFOPath == "" {
		return
	}
	movieNFO, err := imp.readMovieNFO(ctx, c.NFOPath)
	if err != nil {
		// Classification can defer validation of a standard movie.nfo in
		// a directory that already contains video. Preserve the original
		// fallback behavior here, after the unchanged precheck.
		original := c.NFOPath
		fallback := imp.findValidMovieNFO(ctx, c.RootPath)
		replaceMovieNFOPath(c, original, fallback)
		if fallback == "" {
			return
		}
		movieNFO, err = imp.readMovieNFO(ctx, fallback)
		if err != nil {
			replaceMovieNFOPath(c, fallback, "")
			return
		}
	}

	c.MovieNFO = movieNFO
	c.Evidence = append(c.Evidence, ImportEvidence{
		Rule:    "movie_nfo_parsed",
		Weight:  100,
		Message: fmt.Sprintf("movie title: %s", movieNFO.Title),
	})
	c.Confidence = 100
}

// parseEpisodeMetadata reads and parses the episode NFO for an episode candidate.
func (imp *Importer) parseEpisodeMetadata(ctx context.Context, c *ImportCandidate) {
	if c.NFOPath == "" {
		return
	}
	f, err := imp.fs.Open(ctx, c.NFOPath)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	episodes, err := ParseEpisodeNFOs(f)
	if err != nil || len(episodes) == 0 {
		return
	}

	ep := episodes[0]
	c.EpisodeNFO = &ep
	c.Evidence = append(c.Evidence, ImportEvidence{
		Rule:    "episode_nfo_parsed",
		Weight:  100,
		Message: fmt.Sprintf("episode title: %s", episodes[0].Title),
	})
}

func (imp *Importer) readMovieNFO(ctx context.Context, path string) (*model.NFOMovie, error) {
	f, err := imp.fs.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ParseMovieNFO(f)
}

func replaceMovieNFOPath(c *ImportCandidate, oldPath, newPath string) {
	c.NFOPath = newPath
	for i := range c.Versions {
		if c.Versions[i].NFOPath == oldPath {
			c.Versions[i].NFOPath = newPath
		}
	}
}

// ── Metadata enrichment helpers ──────────────────────────────────────────

// primaryRatingValue picks the headline rating from an NFO ratings
// list on the canonical 0–10 scale. The entry marked default="true"
// wins (the first such entry); otherwise the first positive entry.
// Values are normalized by their declared max (max 10 or unset means
// as-is) and clamped to [0, 10]. Returns 0 when no usable entry
// exists. Callers only use it when the top-level <rating> element did
// not already provide a value.
func primaryRatingValue(ratings []model.NFORatingValue) float64 {
	pick := -1
	for i := range ratings {
		if ratings[i].Value <= 0 {
			continue
		}
		if ratings[i].Default == "true" {
			pick = i
			break
		}
		if pick < 0 {
			pick = i
		}
	}
	if pick < 0 {
		return 0
	}
	r := ratings[pick]
	v := r.Value
	if r.Max > 0 && r.Max != 10 {
		v = r.Value * 10 / r.Max
	}
	if v < 0 {
		return 0
	}
	if v > 10 {
		return 10
	}
	return v
}

// applyMovieNFOFields populates enhanced fields from parsed NFO onto a MediaItem.
// Aligned with Jellyfin NFO spec for full movie metadata support.
func applyMovieNFOFields(item *model.MediaItem, nfo *model.NFOMovie) {
	if nfo.Title != "" {
		item.Title = nfo.Title
	}
	item.MPAA = nfo.MPAA
	item.Genres = stringsToJSON(nfo.Genres)
	item.Studios = stringsToJSON(nfo.Studios)
	item.Actors = actorsToJSON(nfo.Actors)

	item.UniqueIDs = uniqueIDsToJSON(collectUniqueIDs(
		nfo.UniqueIDs, nfo.ImdbID, nfo.TmdbID, nfo.TvdbID, nfo.LegacyID,
	))
	if nfo.OriginalTitle != "" {
		item.OriginalTitle = nfo.OriginalTitle
	}
	if nfo.SortTitle != "" {
		item.SortTitle = nfo.SortTitle
	} else if nfo.SortName != "" {
		item.SortTitle = nfo.SortName
	}

	item.Premiered = nfo.Premiered
	item.ReleaseDate = nfo.ReleaseDate
	item.EndDate = nfo.EndDate
	item.Outline = nfo.Outline
	item.Tagline = nfo.Tagline
	item.Countries = stringsToJSON(nfo.Countries)
	item.CountryCode = nfo.CountryCode
	item.Language = nfo.Language
	item.Directors = stringsToJSON(nfo.Directors)
	item.Credits = stringsToJSON(nfo.Credits)
	item.Tags = stringsToJSON(nfo.Tags)

	if nfo.Set != nil {
		item.SetName = nfo.Set.Name
		item.SetOverview = nfo.Set.Overview
	}
	item.CollectionNumber = nfo.CollectionNumber
	item.CustomRating = nfo.CustomRating
	item.UserRating = nfo.UserRating
	item.LastPlayed = nfo.LastPlayed
	item.Playcount = nfo.Playcount
	item.DateAdded = nfo.DateAdded
	item.DisplayOrder = nfo.DisplayOrder
	item.VideoCodec = nfo.FileInfo.StreamDetails.Video.Codec
	item.VideoWidth = nfo.FileInfo.StreamDetails.Video.Width
	item.VideoHeight = nfo.FileInfo.StreamDetails.Video.Height
	item.VideoDurationSeconds = nfo.FileInfo.StreamDetails.Video.DurationInSeconds
	if len(nfo.FileInfo.StreamDetails.Audios) > 0 {
		item.AudioCodec = nfo.FileInfo.StreamDetails.Audios[0].Codec
		item.AudioChannels = nfo.FileInfo.StreamDetails.Audios[0].Channels
	}
	item.SubtitleLanguages = subtitlesToJSON(nfo.FileInfo.StreamDetails.Subtitles)

	if item.Year == 0 && nfo.Premiered != "" && len(nfo.Premiered) >= 4 {
		if y, err := strconv.Atoi(nfo.Premiered[:4]); err == nil {
			item.Year = y
		}
	}
	if item.Duration == 0 && nfo.FileInfo.StreamDetails.Video.DurationInSeconds > 0 {
		item.Duration = nfo.FileInfo.StreamDetails.Video.DurationInSeconds
	}
	if item.Rating == 0 {
		item.Rating = primaryRatingValue(nfo.Ratings.Rating)
	}
	item.Ratings = ratingsToJSON(nfo.Ratings.Rating)
}

// applyShowNFOFields populates enhanced fields from parsed NFO onto a MediaItem (show).
func applyShowNFOFields(item *model.MediaItem, nfo *model.NFOTVShow) {
	if nfo.Title != "" {
		item.Title = nfo.Title
	}
	item.Genres = stringsToJSON(nfo.Genres)
	item.Studios = stringsToJSON(nfo.Studios)
	item.Actors = actorsToJSON(nfo.Actors)

	item.UniqueIDs = uniqueIDsToJSON(collectUniqueIDs(
		nfo.UniqueIDs, nfo.ImdbID, nfo.TmdbID, nfo.TvdbID, nfo.LegacyID,
	))

	item.Premiered = nfo.Premiered
	item.Outline = nfo.Outline
	item.Tags = stringsToJSON(nfo.Tags)
	item.MPAA = nfo.MPAA

	// nfo.Status is a passthrough — stored in a dedicated column if present.

	if item.Year == 0 && nfo.Premiered != "" && len(nfo.Premiered) >= 4 {
		if y, err := strconv.Atoi(nfo.Premiered[:4]); err == nil {
			item.Year = y
		}
	}
	if item.Rating == 0 {
		item.Rating = primaryRatingValue(nfo.Ratings.Rating)
	}
	item.Ratings = ratingsToJSON(nfo.Ratings.Rating)
}

// applyEpisodeNFOFields populates enhanced fields from parsed NFO onto a MediaItem (episode).
func applyEpisodeNFOFields(item *model.MediaItem, nfoEp *model.NFOEpisode) {
	if nfoEp.Title != "" {
		item.Title = nfoEp.Title
	}
	item.MPAA = nfoEp.MPAA
	item.Genres = stringsToJSON(nfoEp.Genres)
	item.Studios = stringsToJSON(nfoEp.Studios)
	item.Actors = actorsToJSON(nfoEp.Actors)
	item.UniqueIDs = uniqueIDsToJSON(collectUniqueIDs(
		nfoEp.UniqueIDs, nfoEp.ImdbID, nfoEp.TmdbID, nfoEp.TvdbID, nfoEp.LegacyID,
	))
	item.Outline = nfoEp.Outline
	item.Premiered = nfoEp.Premiered
	item.Directors = stringsToJSON(nfoEp.Directors)
	item.Credits = stringsToJSON(nfoEp.Credits)
	item.VideoCodec = nfoEp.FileInfo.StreamDetails.Video.Codec
	item.VideoWidth = nfoEp.FileInfo.StreamDetails.Video.Width
	item.VideoHeight = nfoEp.FileInfo.StreamDetails.Video.Height
	if len(nfoEp.FileInfo.StreamDetails.Audios) > 0 {
		item.AudioCodec = nfoEp.FileInfo.StreamDetails.Audios[0].Codec
		item.AudioChannels = nfoEp.FileInfo.StreamDetails.Audios[0].Channels
	}
	item.SubtitleLanguages = subtitlesToJSON(nfoEp.FileInfo.StreamDetails.Subtitles)
	item.Aired = nfoEp.Aired
	if nfoEp.Plot != "" {
		item.Overview = nfoEp.Plot
	}

	if item.Rating == 0 {
		item.Rating = primaryRatingValue(nfoEp.Ratings.Rating)
	}
	item.Ratings = ratingsToJSON(nfoEp.Ratings.Rating)
}

// parseShowNFO is a helper to parse a show NFO from a reader.
// (Already exists in nfo_parser.go; this is a local alias for convenience.)
var _ = io.Discard // ensure io import is used
