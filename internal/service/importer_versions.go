package service

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/google/uuid"
)

// ── Multiple versions (Jellyfin-style) ────────────────────────────────────
//
// Movies: videos in one movie folder whose names begin with the folder
// name plus a separator/label are versions of one movie.
//
// Episodes: videos in one season folder identified by the same
// SxxEyy (or 1x01) token in the filename are versions of one episode.
// Multi-episode files (S01E01E02, S01E01-E02) are excluded so they can
// never be swallowed into a single-episode version group.
//
// Every version remains a media_items row. Grouped rows share a stable
// version_group_id; exactly one row per group is the default (list-
// visible) version.

var (
	episodeTokenPattern = regexp.MustCompile(`(?i)[Ss]\d{1,2}[Ee]\d{1,3}|\d{1,2}[xX]\d{1,3}`)
	multiEpisodePattern = regexp.MustCompile(`(?i)[Ee]\d{1,3}(?:[Ee]\d{1,3}|[-_. ]+[Ee]\d{1,3})`)
)

// movieVersionFiles returns the version files of a movie folder node,
// sorted Jellyfin-style (descending resolution, then alphabetical).
// sharedNFO is used for versions without their own matching .nfo.
func (imp *Importer) movieVersionFiles(node *FSNode, sharedNFO string) []CandidateVersion {
	folder := node.Name
	versions := make([]CandidateVersion, 0, len(node.Children))
	for _, child := range node.Children {
		if child.IsDir || child.Kind != ImportNodeVideo {
			continue
		}
		base := trimExt(child.Name)
		var label string
		if base == folder {
			label = ""
		} else {
			if !strings.HasPrefix(base, folder) {
				continue
			}
			parsed, ok := versionLabel(base[len(folder):])
			if !ok {
				continue
			}
			label = parsed
		}
		nfoPath := imp.findVersionNFO(node, base)
		if nfoPath == "" {
			nfoPath = sharedNFO
		}
		versions = append(versions, CandidateVersion{
			Path:    child.Path,
			Label:   label,
			NFOPath: nfoPath,
		})
	}
	sortCandidateVersions(versions)
	return versions
}

// sortCandidateVersions orders version candidates the same way as
// persisted versions: resolution descending, label alphabetical, path
// as a stable tie-breaker.
func sortCandidateVersions(versions []CandidateVersion) {
	sort.SliceStable(versions, func(i, j int) bool {
		if cmp := model.CompareVersionLabels(versions[i].Label, versions[j].Label); cmp != 0 {
			return cmp == -1
		}
		return strings.Compare(versions[i].Path, versions[j].Path) == -1
	})
}

// versionLabel parses the part of a filename after a prefix: a
// separator (-, _, ., or bracketed label) is required.
func versionLabel(rest string) (string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	if strings.HasPrefix(rest, "[") {
		end := strings.Index(rest, "]")
		if end == -1 {
			return "", false
		}
		label := strings.TrimSpace(rest[1:end])
		return label, label != ""
	}
	first := rest[0]
	if first != '-' && first != '_' && first != '.' {
		return "", false
	}
	label := strings.TrimSpace(rest[1:])
	if strings.HasPrefix(label, "[") && strings.HasSuffix(label, "]") {
		label = strings.TrimSpace(label[1 : len(label)-1])
	}
	return label, label != ""
}

// isMultiEpisodeFile reports whether a filename carries more than one
// episode token (S01E01E02, S01E01-E02). Such files are not grouped as
// single-episode versions.
func isMultiEpisodeFile(filename string) bool {
	return multiEpisodePattern.MatchString(filename)
}

// episodeVersionLabel extracts the free-form label after the first
// SxxEyy / 1x01 token, e.g. "Show - S01E01 - 2160p.mkv" -> "2160p".
// Unlike movie version names, episode labels may be separated from the
// token by whitespace alone ("S01E01 2160p").
func episodeVersionLabel(filename string) string {
	base := trimExt(filepath.Base(filename))
	loc := episodeTokenPattern.FindStringIndex(base)
	if loc == nil {
		return ""
	}
	rest := strings.TrimSpace(base[loc[1]:])
	if rest == "" {
		return ""
	}
	if strings.HasPrefix(rest, "[") {
		if end := strings.Index(rest, "]"); end != -1 {
			return strings.TrimSpace(rest[1:end])
		}
	}
	rest = strings.TrimSpace(strings.TrimLeft(rest, "-_. "))
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
		rest = strings.TrimSpace(rest[1 : len(rest)-1])
	}
	return rest
}

// groupEpisodeVersions merges candidates that are versions of the same
// logical episode (same show, same season directory, same season/episode
// numbers) into one candidate. Multi-episode files and candidates
// without a parseable episode identity are left untouched.
//
// The merged candidate uses the best-ranked version as its primary file
// and carries every file in Versions. Metadata parsing has already run,
// so each version keeps its own parsed NFO.
func groupEpisodeVersions(candidates []ImportCandidate) []ImportCandidate {
	type key struct {
		showID     string
		seasonRoot string
		season     int
		episode    int
	}

	groups := make(map[key][]int)
	for i := range candidates {
		c := &candidates[i]
		if c.Kind != ImportEntityEpisode || c.MultiEpisode || !c.HasEpisodeIdentity ||
			c.SeasonNumber == nil || c.EpisodeNumber == nil {
			continue
		}
		// Grouping is keyed by the explicit filename identity, not
		// NFO overrides: two files with different filename episodes
		// must never merge even if their NFOs disagree.
		k := key{
			showID:     c.ShowID,
			seasonRoot: c.SeasonRootPath,
			season:     valueOrZero(c.SeasonNumber),
			episode:    valueOrZero(c.EpisodeNumber),
		}
		groups[k] = append(groups[k], i)
	}

	grouped := make(map[int]bool)
	out := make([]ImportCandidate, 0, len(candidates))
	for i := range candidates {
		if grouped[i] {
			continue
		}
		c := candidates[i]
		if c.Kind != ImportEntityEpisode || c.MultiEpisode || !c.HasEpisodeIdentity {
			out = append(out, c)
			continue
		}
		k := key{
			showID:     c.ShowID,
			seasonRoot: c.SeasonRootPath,
			season:     valueOrZero(c.SeasonNumber),
			episode:    valueOrZero(c.EpisodeNumber),
		}
		idxs := groups[k]
		if len(idxs) < 2 {
			out = append(out, c)
			continue
		}

		versions := make([]CandidateVersion, 0, len(idxs))
		for _, idx := range idxs {
			vc := candidates[idx]
			versions = append(versions, CandidateVersion{
				Path:       vc.PrimaryPath,
				Label:      episodeVersionLabel(vc.PrimaryPath),
				NFOPath:    vc.NFOPath,
				EpisodeNFO: vc.EpisodeNFO,
			})
			grouped[idx] = true
		}
		sortCandidateVersions(versions)

		// The primary candidate is the one owning the selected default
		// file, so its ID and show context are preserved.
		primary := c
		for _, idx := range idxs {
			if candidates[idx].PrimaryPath == versions[0].Path {
				primary = candidates[idx]
				break
			}
		}
		primary.Versions = versions
		primary.PrimaryPath = versions[0].Path
		primary.NFOPath = versions[0].NFOPath
		primary.EpisodeNFO = versions[0].EpisodeNFO
		out = append(out, primary)
	}
	return out
}

func valueOrZero(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

// findVersionNFO returns the .nfo sitting next to a specific video file
// (same basename), or "" when the version has none of its own.
func (imp *Importer) findVersionNFO(node *FSNode, base string) string {
	want := strings.ToLower(base + ".nfo")
	for _, child := range node.Children {
		if child.IsDir {
			continue
		}
		if strings.ToLower(child.Name) == want {
			return imp.fs.Join(node.Path, child.Name)
		}
	}
	return ""
}

// episodeVersionGroupID returns a stable group identity for one logical
// episode. It is derived from library, show, season folder and episode
// numbers, so repeated scans (and multiple candidates discovered in
// different passes) converge on the same group.
func episodeVersionGroupID(libraryID, showID, seasonRoot string, season, episode int) string {
	key := "fyom-episode-version\x00" + libraryID + "\x00" + showID + "\x00" +
		seasonRoot + "\x00" + fmt.Sprintf("%d\x00%d", season, episode)
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String()
}

// versionItemBuilder creates one non-default version row from the
// primary version of the same group.
type versionItemBuilder func(v CandidateVersion, primary *model.MediaItem) *model.MediaItem

// persistVersionGroup writes every non-primary version row, then makes
// the primary the single default of its group. The primary has already
// been written with version_is_default=0 by the caller, so this can
// demote stale defaults without transiently violating the unique
// default-per-group index.
func (imp *Importer) persistVersionGroup(
	ctx context.Context,
	c *ImportCandidate,
	primary *model.MediaItem,
	mediaType string,
	previousDefaultID string,
	build versionItemBuilder,
) error {
	if primary.VersionGroupID == "" {
		return nil
	}
	groupID := primary.VersionGroupID

	// A standalone item that gains its first version has no default
	// yet. Move its state to the new default too; the existing row is
	// one of the version paths and would otherwise keep the state on a
	// non-default sibling.
	stateSourceID := previousDefaultID
	if stateSourceID == "" {
		for _, v := range c.Versions {
			id, _ := imp.mediaRepo.FindExistingItem(ctx, imp.libraryID, v.Path, mediaType)
			if id != "" && id != primary.ID {
				stateSourceID = id
				break
			}
		}
	}

	for _, v := range c.Versions {
		if v.Path == primary.FilePath {
			continue
		}
		item := build(v, primary)
		item.VersionGroupID = groupID
		item.VersionIsDefault = false
		item.VersionLabel = v.Label

		existingID, _ := imp.mediaRepo.FindExistingItem(ctx, imp.libraryID, v.Path, mediaType)
		item.ID = existingID
		if item.ID == "" {
			item.ID = uuid.New().String()
		}
		if existingID != "" {
			if err := imp.mediaRepo.Update(ctx, item); err != nil {
				return err
			}
		} else if err := imp.mediaRepo.Create(ctx, item); err != nil {
			return err
		}
	}

	if err := imp.mediaRepo.Update(ctx, primary); err != nil {
		return err
	}
	primary.VersionIsDefault = true
	primary.VersionGroupID = groupID
	return imp.mediaRepo.SetVersionGroupDefault(ctx, groupID, primary.ID, stateSourceID)
}

// persistMovieVersions writes the non-default version rows of a grouped
// movie candidate and makes primary the default.
func (imp *Importer) persistMovieVersions(ctx context.Context, c *ImportCandidate, primary *model.MediaItem, previousDefaultID string) error {
	return imp.persistVersionGroup(ctx, c, primary, "movie", previousDefaultID, func(v CandidateVersion, p *model.MediaItem) *model.MediaItem {
		item := *p
		item.ID = ""
		item.FilePath = v.Path
		item.PrimaryPath = v.Path
		item.NFOPath = v.NFOPath

		if v.NFOPath != "" && v.NFOPath != c.NFOPath {
			if f, err := imp.fs.Open(ctx, v.NFOPath); err == nil {
				versionNFO, parseErr := ParseMovieNFO(f)
				_ = f.Close()
				if parseErr == nil && versionNFO != nil {
					poster, backdrop, logo := item.PosterPath, item.BackdropPath, item.LogoPath
					applyMovieNFOFields(&item, versionNFO)
					item.PosterPath, item.BackdropPath, item.LogoPath = poster, backdrop, logo
					item.FilePath = v.Path
					item.PrimaryPath = v.Path
					item.NFOPath = v.NFOPath
				}
			}
		}
		return &item
	})
}

// persistEpisodeVersions writes the non-default version rows of a
// grouped episode candidate. Each version keeps its own episode NFO
// metadata when one exists.
func (imp *Importer) persistEpisodeVersions(ctx context.Context, c *ImportCandidate, primary *model.MediaItem, previousDefaultID string) error {
	return imp.persistVersionGroup(ctx, c, primary, "episode", previousDefaultID, func(v CandidateVersion, p *model.MediaItem) *model.MediaItem {
		item := *p
		item.ID = ""
		item.FilePath = v.Path
		item.PrimaryPath = v.Path
		item.NFOPath = v.NFOPath

		if v.EpisodeNFO != nil {
			poster, backdrop := item.PosterPath, item.BackdropPath
			applyEpisodeNFOFields(&item, v.EpisodeNFO)
			item.PosterPath, item.BackdropPath = poster, backdrop
			item.FilePath = v.Path
			item.PrimaryPath = v.Path
			item.NFOPath = v.NFOPath
		}
		return &item
	})
}
