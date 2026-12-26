package service

import (
	"context"
	"path/filepath"
)

type candidatePrecheck struct {
	unchanged map[string]ResolvedItem
	versioned map[string]bool
}

// precheckCandidates finds non-versioned candidates whose source stat state
// is unchanged and identifies groups that must stay on the full reconcile
// path. It runs before NFO parsing and keeps the complete candidate set for
// progress and missing-item detection.
func (imp *Importer) precheckCandidates(ctx context.Context, candidates []ImportCandidate) (*candidatePrecheck, error) {
	result := &candidatePrecheck{
		unchanged: make(map[string]ResolvedItem),
		versioned: make(map[string]bool),
	}
	episodeCounts := episodeIdentityCounts(candidates)
	for i := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c := &candidates[i]
		versioned, err := imp.candidateNeedsVersionReconcile(ctx, c, episodeCounts)
		if err != nil {
			return nil, err
		}
		if versioned {
			result.versioned[c.ID] = true
			continue
		}

		existingID, err := imp.candidateExistingID(ctx, c)
		if err != nil {
			return nil, err
		}
		if existingID == "" {
			continue
		}
		existing, err := imp.mediaRepo.Get(ctx, existingID)
		if err != nil {
			return nil, err
		}
		if existing == nil || existing.ImportSignature == "" {
			continue
		}

		var selectedArtwork []string
		switch c.Kind {
		case ImportEntityShow, ImportEntityMovie:
			selectedArtwork = []string{existing.PosterPath, existing.BackdropPath, existing.LogoPath}
		case ImportEntityEpisode:
			selectedArtwork = []string{existing.PosterPath}
		}
		sig := imp.candidateImportSignature(ctx, c, selectedArtwork)
		if !signatureUnchanged(existing.ImportSignature, sig) {
			continue
		}

		resolved := ResolvedItem{
			CandidateID: c.ID,
			MediaID:     existingID,
			Kind:        c.Kind,
			Action:      ReconcileSkip,
			PrimaryPath: c.PrimaryPath,
		}
		if c.Kind != ImportEntityEpisode {
			resolved.RootPath = c.RootPath
		}
		result.unchanged[c.ID] = resolved
	}
	return result, nil
}

func (imp *Importer) candidateExistingID(ctx context.Context, c *ImportCandidate) (string, error) {
	if c.Kind == ImportEntityShow {
		return imp.mediaRepo.FindByRootPath(ctx, imp.libraryID, c.RootPath, string(c.Kind))
	}
	if c.PrimaryPath == "" {
		return "", nil
	}
	return imp.mediaRepo.FindExistingItem(ctx, imp.libraryID, c.PrimaryPath, string(c.Kind))
}

type episodeIdentity struct {
	showID     string
	seasonRoot string
	season     int
	episode    int
}

func candidateEpisodeIdentity(c *ImportCandidate) (episodeIdentity, bool) {
	if c.Kind != ImportEntityEpisode || c.MultiEpisode || !c.HasEpisodeIdentity ||
		c.SeasonNumber == nil || c.EpisodeNumber == nil {
		return episodeIdentity{}, false
	}
	return episodeIdentity{
		showID: c.ShowID, seasonRoot: c.SeasonRootPath,
		season: *c.SeasonNumber, episode: *c.EpisodeNumber,
	}, true
}

func episodeIdentityCounts(candidates []ImportCandidate) map[episodeIdentity]int {
	counts := make(map[episodeIdentity]int)
	for i := range candidates {
		if key, ok := candidateEpisodeIdentity(&candidates[i]); ok {
			counts[key]++
		}
	}
	return counts
}

// candidateNeedsVersionReconcile conservatively excludes every candidate
// that is, or could become, part of a version group. P1 deliberately leaves
// those candidates on the existing full parse/reconcile path.
func (imp *Importer) candidateNeedsVersionReconcile(ctx context.Context, c *ImportCandidate, episodeCounts map[episodeIdentity]int) (bool, error) {
	switch c.Kind {
	case ImportEntityShow:
		return false, nil
	case ImportEntityMovie:
		if len(c.Versions) > 1 {
			return true, nil
		}
		groupID, err := imp.mediaRepo.FindVersionGroupByRoot(ctx, imp.libraryID, c.RootPath, "movie")
		return groupID != "", err
	case ImportEntityEpisode:
		if len(c.Versions) != 0 {
			return true, nil
		}
		key, hasIdentity := candidateEpisodeIdentity(c)
		if !hasIdentity {
			return false, nil
		}
		if episodeCounts[key] > 1 || c.ShowRootPath == "" {
			return true, nil
		}
		groupID := episodeVersionGroupID(imp.libraryID, c.ShowRootPath, c.SeasonRootPath, key.season, key.episode)
		exists, err := imp.mediaRepo.VersionGroupExists(ctx, groupID)
		return exists, err
	default:
		return true, nil
	}
}

func candidateVideoPaths(c *ImportCandidate) []string {
	if len(c.Versions) == 0 {
		if c.PrimaryPath == "" {
			return nil
		}
		return []string{c.PrimaryPath}
	}
	paths := make([]string, 0, len(c.Versions))
	for _, v := range c.Versions {
		paths = append(paths, v.Path)
	}
	return paths
}

// conventionalArtworkPaths returns the paths that can be discovered without
// reading NFO. They are included both by the pre-parse check and by the final
// write, so a conventional artwork addition/removal changes the signature.
func (imp *Importer) conventionalArtworkPaths(c *ImportCandidate) []string {
	if _, ok := imp.fs.(*LocalImportFS); !ok {
		return nil
	}
	switch c.Kind {
	case ImportEntityShow:
		base := baseName(c.RootPath)
		return []string{
			FindPosterPath(c.RootPath, base, ""),
			FindBackdropPath(c.RootPath, base, ""),
			FindLogoPath(c.RootPath),
		}
	case ImportEntityMovie:
		base := trimExt(baseName(c.PrimaryPath))
		return []string{
			FindPosterPath(c.RootPath, base, ""),
			FindBackdropPath(c.RootPath, base, ""),
			FindLogoPath(c.RootPath),
		}
	case ImportEntityEpisode:
		dir := filepath.Dir(c.PrimaryPath)
		return []string{FindEpisodeThumbnailPath(dir, trimExt(baseName(c.PrimaryPath)), "")}
	default:
		return nil
	}
}

func (imp *Importer) candidateImportSignature(ctx context.Context, c *ImportCandidate, selectedArtwork []string) string {
	images := append([]string(nil), selectedArtwork...)
	images = append(images, imp.conventionalArtworkPaths(c)...)
	return imp.computeImportSignature(ctx, c.NFOPath, candidateVideoPaths(c), images)
}
