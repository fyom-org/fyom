package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/fyom-org/fyom/internal/model"
)

// Scan-time missing reconciliation: after a successful import, items
// whose files were not seen in the snapshot are marked missing (the
// row and its watch progress are kept), and items that reappear are
// restored to available. Items under directories the snapshot could
// not read are exempt — absence there proves nothing. This runs as
// part of every scan; the admin check-missing endpoint remains as a
// manual re-check for local libraries.

// reconcileMissing diffs the library's rows against the paths present
// in this scan's candidate set and updates statuses accordingly.
// Returns (markedMissing, restored, error).
func (imp *Importer) reconcileMissing(ctx context.Context, candidates []ImportCandidate, failedDirs []string) (int, int, error) {
	present := make(map[string]bool)
	for i := range candidates {
		c := &candidates[i]
		if c.RootPath != "" {
			present[c.RootPath] = true
		}
		if c.PrimaryPath != "" {
			present[c.PrimaryPath] = true
		}
		for _, v := range c.Versions {
			present[v.Path] = true
		}
	}

	items, err := imp.mediaRepo.ListLibraryItemPaths(ctx, imp.libraryID)
	if err != nil {
		return 0, 0, err
	}

	var missingIDs, restoredIDs []string
	for _, it := range items {
		key := it.FilePath
		if key == "" {
			key = it.RootPath
		}
		if present[key] {
			if it.Status == "missing" {
				restoredIDs = append(restoredIDs, it.ID)
			}
			continue
		}
		if underFailedDirs(key, failedDirs) {
			continue
		}
		if it.Status == "available" {
			missingIDs = append(missingIDs, it.ID)
		}
	}

	if len(missingIDs) > 0 {
		if err := imp.mediaRepo.MarkItemsMissing(ctx, missingIDs); err != nil {
			return 0, 0, err
		}
	}
	if len(restoredIDs) > 0 {
		if err := imp.mediaRepo.MarkItemsAvailable(ctx, restoredIDs); err != nil {
			return len(missingIDs), 0, err
		}
	}
	if len(missingIDs) > 0 || len(restoredIDs) > 0 {
		// If a group's default file disappeared, keep the logical
		// episode/movie visible and move its watch state to an available
		// sibling. Restored rows are marked first so a returning sibling
		// can be selected immediately.
		if _, err := imp.mediaRepo.PromoteAvailableVersionDefaults(ctx, imp.libraryID); err != nil {
			return 0, 0, err
		}
	}
	return len(missingIDs), len(restoredIDs), nil
}

// applyMissingReconciliation runs reconcileMissing and folds the
// counts into the job summary. Best-effort: failures are logged and
// leave the counts zero, never failing an otherwise successful import.
func (imp *Importer) applyMissingReconciliation(ctx context.Context, candidates []ImportCandidate, failedDirs []string, summary *model.ImportSummary) {
	if ctx.Err() != nil {
		return
	}
	marked, restored, err := imp.reconcileMissing(ctx, candidates, failedDirs)
	if err != nil {
		slog.Warn("import missing reconciliation failed", "library_id", imp.libraryID, "error", err)
		return
	}
	summary.MissingMarked = marked
	summary.RestoredItems = restored
	if marked > 0 || restored > 0 || len(failedDirs) > 0 {
		slog.Info("import missing reconciliation",
			"library_id", imp.libraryID,
			"marked_missing", marked,
			"restored", restored,
			"unreadable_dirs", len(failedDirs))
	}
}

// underFailedDirs reports whether path is one of the unreadable
// snapshot directories or lives beneath one.
func underFailedDirs(path string, failedDirs []string) bool {
	for _, d := range failedDirs {
		d = strings.TrimSuffix(d, "/")
		if path == d || strings.HasPrefix(path, d+"/") {
			return true
		}
	}
	return false
}
