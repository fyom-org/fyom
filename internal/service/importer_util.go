package service

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/fyom-org/fyom/internal/model"
)

// ── JSON helpers ──────────────────────────────────────────────────────────

func stringsToJSON(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	b, _ := json.Marshal(ss)
	return string(b)
}

type actorJSON struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	Type      string `json:"type"`
	SortOrder int    `json:"sort_order"`
	Thumb     string `json:"thumb,omitempty"`
}

func actorsToJSON(actors []model.NFOActor) string {
	if len(actors) == 0 {
		return ""
	}
	out := make([]actorJSON, 0, len(actors))
	for _, a := range actors {
		if a.Name != "" {
			out = append(out, actorJSON{Name: a.Name, Role: a.Role, Type: a.Type, SortOrder: a.SortOrder, Thumb: a.Thumb})
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// localizeActorThumbs rewrites actor thumb entries to local files under
// dir (absolute paths kept when they exist, relative paths resolved
// against dir). Remote URLs and missing files become empty, matching
// the poster/backdrop convention of never fetching artwork remotely.
func localizeActorThumbs(actorsJSON string, dir string) string {
	if actorsJSON == "" {
		return ""
	}
	var actors []actorJSON
	if err := json.Unmarshal([]byte(actorsJSON), &actors); err != nil {
		return actorsJSON
	}
	for i := range actors {
		actors[i].Thumb = resolveLocalThumb(dir, actors[i].Thumb)
	}
	b, _ := json.Marshal(actors)
	return string(b)
}

func resolveLocalThumb(dir string, thumb string) string {
	if thumb == "" {
		return ""
	}
	if filepath.IsAbs(thumb) {
		if fileExists(thumb) {
			return thumb
		}
		return ""
	}
	candidate := filepath.Join(dir, thumb)
	if fileExists(candidate) {
		return candidate
	}
	return ""
}

// ratingsToJSON serializes the per-source NFO ratings (name/max/value/
// votes/default), keeping only named entries with a positive value.
func ratingsToJSON(ratings []model.NFORatingValue) string {
	type ratingJSON struct {
		Name    string  `json:"name"`
		Max     float64 `json:"max,omitempty"`
		Value   float64 `json:"value"`
		Votes   int     `json:"votes,omitempty"`
		Default bool    `json:"default,omitempty"`
	}
	out := make([]ratingJSON, 0, len(ratings))
	for _, r := range ratings {
		if r.Name == "" || r.Value <= 0 {
			continue
		}
		out = append(out, ratingJSON{
			Name:    r.Name,
			Max:     r.Max,
			Value:   r.Value,
			Votes:   r.Votes,
			Default: r.Default == "true",
		})
	}
	if len(out) == 0 {
		return ""
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func hasUniqueID(ids []model.NFOUniqueID, idType string) bool {
	for _, id := range ids {
		if id.Type == idType {
			return true
		}
	}
	return false
}

// collectUniqueIDs merges explicit <uniqueid> entries with the older
// scalar NFO fields. Explicit entries win; <id> is inferred from its
// shape because some writers use it for IMDb ("tt...") while very old
// Kodi NFOs used numeric TVDB IDs.
func collectUniqueIDs(base []model.NFOUniqueID, imdbID, tmdbID, tvdbID, legacyID string) []model.NFOUniqueID {
	ids := make([]model.NFOUniqueID, len(base))
	copy(ids, base)
	add := func(idType, value string) {
		value = strings.TrimSpace(value)
		if value == "" || hasUniqueID(ids, idType) {
			return
		}
		ids = append(ids, model.NFOUniqueID{Type: idType, Value: value})
	}
	add("imdb", imdbID)
	add("tmdb", tmdbID)
	add("tvdb", tvdbID)

	legacy := strings.TrimSpace(legacyID)
	switch {
	case isIMDbID(legacy):
		add("imdb", legacy)
	case isNumericID(legacy):
		// A legacy <id> repeating <tmdbid> is not a TVDB movie ID.
		if tmdb := strings.TrimSpace(tmdbID); tmdb == "" || legacy != tmdb {
			add("tvdb", legacy)
		}
	}
	return ids
}

func isIMDbID(value string) bool {
	value = strings.ToLower(value)
	if len(value) < 3 || !strings.HasPrefix(value, "tt") {
		return false
	}
	for i := 2; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func isNumericID(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func uniqueIDsToJSON(ids []model.NFOUniqueID) string {
	if len(ids) == 0 {
		return ""
	}
	m := make(map[string]string)
	for _, id := range ids {
		if id.Type != "" && id.Value != "" {
			m[id.Type] = id.Value
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func subtitlesToJSON(subs []model.NFOSubtitle) string {
	if len(subs) == 0 {
		return ""
	}
	var langs []string
	for _, s := range subs {
		if s.Language != "" {
			langs = append(langs, s.Language)
		}
	}
	return stringsToJSON(langs)
}

// ── NFO discovery helpers ────────────────────────────────────────────────

// findMovieNFO prefers the standard movie.nfo without reading it when the
// directory contains video: such a directory is already a movie candidate via
// the filename fallback. Validation is deferred to parseMovieMetadata so an
// unchanged movie needs no NFO read during classification.
func (imp *Importer) findMovieNFO(ctx context.Context, dir string) string {
	entries, err := imp.fs.ReadDir(ctx, dir)
	if err != nil {
		return ""
	}
	hasVideo := false
	for _, entry := range entries {
		if !entry.IsDir && imp.classifyNodeFile(entry.Name) == ImportNodeVideo {
			hasVideo = true
			break
		}
	}
	if hasVideo {
		for _, entry := range entries {
			if !entry.IsDir && strings.EqualFold(entry.Name, "movie.nfo") {
				return imp.fs.Join(dir, entry.Name)
			}
		}
	}
	return imp.findValidMovieNFOEntries(ctx, dir, entries)
}

// findValidMovieNFO looks for a .nfo file with a valid <movie> root. It
// prefers movie.nfo and falls back to other NFO files when it is invalid.
func (imp *Importer) findValidMovieNFO(ctx context.Context, dir string) string {
	entries, err := imp.fs.ReadDir(ctx, dir)
	if err != nil {
		return ""
	}
	return imp.findValidMovieNFOEntries(ctx, dir, entries)
}

func (imp *Importer) findValidMovieNFOEntries(ctx context.Context, dir string, entries []DirEntry) string {
	// First pass: look for the standard "movie.nfo"
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		name := entry.Name
		if strings.EqualFold(name, "movie.nfo") {
			path := imp.fs.Join(dir, name)
			if nf, err := imp.fs.Open(ctx, path); err == nil {
				var movie model.NFOMovie
				err = xml.NewDecoder(nf).Decode(&movie)
				_ = nf.Close()
				if err == nil {
					return path
				}
			}
		}
	}

	// Second pass: fall back to any other .nfo with a valid <movie> root
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		name := entry.Name
		if strings.EqualFold(name, "movie.nfo") {
			continue
		}
		ext := ""
		if idx := strings.LastIndex(name, "."); idx >= 0 {
			ext = strings.ToLower(name[idx:])
		}
		if ext != ".nfo" {
			continue
		}
		path := imp.fs.Join(dir, name)
		f, err := imp.fs.Open(ctx, path)
		if err != nil {
			continue
		}
		var movie model.NFOMovie
		err = xml.NewDecoder(f).Decode(&movie)
		_ = f.Close()
		if err == nil && movie.Title != "" {
			return path
		}
	}
	return ""
}

// findVideoFileInDir finds a video file in the directory, preferring one matching the title.
func (imp *Importer) findVideoFileInDir(ctx context.Context, dir, title string) string {
	entries, err := imp.fs.ReadDir(ctx, dir)
	if err != nil {
		return ""
	}

	var firstVideo string
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		name := entry.Name
		ext := ""
		if idx := strings.LastIndex(name, "."); idx >= 0 {
			ext = strings.ToLower(name[idx:])
		}
		if !videoExtensions[ext] {
			continue
		}
		if firstVideo == "" {
			firstVideo = imp.fs.Join(dir, entry.Name)
		}
		baseNameNoExt := trimExt(entry.Name)
		if strings.EqualFold(baseNameNoExt, title) {
			return imp.fs.Join(dir, entry.Name)
		}
	}
	return firstVideo
}

// ── Path/name helpers ────────────────────────────────────────────────────

func extractEpisodeInfo(filename string) (season, episode int) {
	if m := episodePattern.FindStringSubmatch(filename); m != nil {
		season, _ = strconv.Atoi(m[1])
		episode, _ = strconv.Atoi(m[2])
		return
	}
	if m := altEpisodePattern.FindStringSubmatch(filename); m != nil {
		season, _ = strconv.Atoi(m[1])
		episode, _ = strconv.Atoi(m[2])
		return
	}
	return 0, 0
}

func cleanTitle(s string) string {
	s = strings.ReplaceAll(s, ".", " ")
	s = strings.ReplaceAll(s, "_", " ")
	return strings.TrimSpace(s)
}

func extractNFOPosterThumb(thumbs []model.NFOThumb) string {
	for _, t := range thumbs {
		if strings.ToLower(t.Aspect) == "poster" && t.URL != "" {
			return t.URL
		}
	}
	for _, t := range thumbs {
		if t.URL != "" {
			return t.URL
		}
	}
	return ""
}

func extractNFOFanartPath(fanart *model.NFOFanart) string {
	if fanart == nil {
		return ""
	}
	for _, t := range fanart.Thumbs {
		if t.URL != "" {
			return t.URL
		}
	}
	return ""
}

func extractNFOEpisodeThumb(thumbs []model.NFOThumb) string {
	for _, t := range thumbs {
		if t.URL != "" {
			return t.URL
		}
	}
	return ""
}

func baseName(path string) string {
	if path == "" {
		return ""
	}
	normalized := strings.ReplaceAll(path, "\\", "/")
	normalized = strings.TrimRight(normalized, "/")
	if normalized == "" {
		return ""
	}
	idx := strings.LastIndex(normalized, "/")
	if idx < 0 {
		return normalized
	}
	return normalized[idx+1:]
}

func trimExt(name string) string {
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		return name[:idx]
	}
	return name
}

// getShowRootPath returns the show root path for an episode candidate.
// It walks up from the episode's directory to find the show root.
func (imp *Importer) getShowRootPath(c *ImportCandidate) string {
	videoPath := c.PrimaryPath
	if videoPath == "" {
		return ""
	}

	dir := filepath.Dir(videoPath)
	for dir != "" && dir != "/" && dir != "." {
		tvshowPath := imp.fs.Join(dir, "tvshow.nfo")
		if imp.fs.Exists(context.Background(), tvshowPath) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// ── Misc helpers ──────────────────────────────────────────────────────────

func (imp *Importer) buildRejectWarnings(rejected []RejectedItem) []string {
	warnings := make([]string, 0, len(rejected))
	for _, r := range rejected {
		warnings = append(warnings, fmt.Sprintf("%s: %s", r.Path, r.Reason))
	}
	return warnings
}
