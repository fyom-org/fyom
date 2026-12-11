package service

import (
	"context"
	"sort"
	"strings"

	"github.com/fyom/fyom/internal/model"
	"github.com/google/uuid"
)

// ── Multiple versions (Jellyfin-style) ────────────────────────────────────
//
// Videos in a single movie folder are versions of one movie when each
// filename begins exactly with the folder name, followed by a separator
// (-, _, ., or [...]) and a free-form label, e.g.:
//
//	Movie (2021)
//	├── Movie (2021) - 2160p.mkv
//	├── Movie (2021) - 1080p.BDRemux.mkv
//	└── Movie (2021).mkv
//
// A file named exactly like the folder (no label) is a version too.
// Files not matching the rule are ignored by grouping; when no file
// matches, classification falls back to the legacy single-file pick.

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
	sort.SliceStable(versions, func(i, j int) bool {
		if cmp := model.CompareVersionLabels(versions[i].Label, versions[j].Label); cmp != 0 {
			return cmp == -1
		}
		return strings.Compare(versions[i].Path, versions[j].Path) == -1
	})
	return versions
}

// versionLabel parses the part of a filename after the folder-name
// prefix: a separator (-, _, ., or bracketed label) is required.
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

// persistMovieVersions writes the non-default version rows of a grouped
// movie candidate and demotes any stale default left behind by a
// previous import (e.g. the old default file was removed).
func (imp *Importer) persistMovieVersions(ctx context.Context, c *ImportCandidate, primary *model.MediaItem) error {
	currentPaths := make(map[string]bool, len(c.Versions))
	for _, v := range c.Versions {
		currentPaths[v.Path] = true
		if v.Path == primary.FilePath {
			continue
		}
		existingID, _ := imp.mediaRepo.FindExistingItem(ctx, imp.libraryID, v.Path, "movie")

		item := *primary
		item.ID = existingID
		if item.ID == "" {
			item.ID = uuid.New().String()
		}
		item.FilePath = v.Path
		item.PrimaryPath = v.Path
		item.NFOPath = v.NFOPath
		item.VersionGroupID = primary.ID
		item.VersionIsDefault = false
		item.VersionLabel = v.Label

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
					item.VersionGroupID = primary.ID
					item.VersionIsDefault = false
					item.VersionLabel = v.Label
				}
			}
		}

		if existingID != "" {
			if err := imp.mediaRepo.Update(ctx, &item); err != nil {
				return err
			}
		} else if err := imp.mediaRepo.Create(ctx, &item); err != nil {
			return err
		}
	}

	members, err := imp.mediaRepo.ListVersions(ctx, primary.ID)
	if err != nil {
		return err
	}
	for i := range members {
		if members[i].VersionIsDefault && !currentPaths[members[i].FilePath] {
			members[i].VersionIsDefault = false
			if err := imp.mediaRepo.Update(ctx, &members[i]); err != nil {
				return err
			}
		}
	}
	return nil
}
