package service

import "context"

// importWriteBatchSize bounds the NFO parsing work before each committed
// batch. It keeps writes visible during a scan without giving up the bounded
// concurrency inside reconciliation.
const importWriteBatchSize = 8

func progressiveCandidateTotal(candidates []ImportCandidate, versioned map[string]bool) int {
	early := 0
	late := make([]ImportCandidate, 0)
	for i := range candidates {
		if versioned[candidates[i].ID] {
			late = append(late, candidates[i])
		} else {
			early++
		}
	}
	return early + len(groupEpisodeVersions(late))
}

// reconcileCandidatesProgressively commits ordinary candidates in batches so
// library readers can see them before the whole import finishes. Shows are
// committed before movies/episodes to establish parent rows. Version groups
// keep the original parse-then-group-then-reconcile path and converge last.
func (imp *Importer) reconcileCandidatesProgressively(
	ctx context.Context,
	candidates []ImportCandidate,
	precheck *candidatePrecheck,
	onProgress func(done, total int),
) (*ReconcileResult, error) {
	earlyShows := make([]ImportCandidate, 0)
	earlyOthers := make([]ImportCandidate, 0)
	late := make([]ImportCandidate, 0)
	for i := range candidates {
		c := candidates[i]
		if precheck.versioned[c.ID] {
			late = append(late, c)
			continue
		}
		if c.Kind == ImportEntityShow {
			earlyShows = append(earlyShows, c)
		} else {
			earlyOthers = append(earlyOthers, c)
		}
	}
	early := append(earlyShows, earlyOthers...)
	total := progressiveCandidateTotal(candidates, precheck.versioned)
	result := &ReconcileResult{
		Accepted:        make([]ResolvedItem, 0, total),
		Rejected:        make([]RejectedItem, 0),
		Unknown:         make([]ImportCandidate, 0),
		TotalCandidates: total,
	}

	merge := func(part *ReconcileResult) {
		result.Accepted = append(result.Accepted, part.Accepted...)
		result.Rejected = append(result.Rejected, part.Rejected...)
		result.Unknown = append(result.Unknown, part.Unknown...)
		result.DoneCandidates += part.DoneCandidates
		if onProgress != nil {
			onProgress(result.DoneCandidates, total)
		}
	}
	reconcileBatch := func(batch []ImportCandidate) error {
		imp.parseCandidateMetadata(ctx, batch, precheck.unchanged)
		part, err := imp.reconcileCandidates(ctx, batch, precheck.unchanged, nil)
		merge(part)
		return err
	}

	for start := 0; start < len(early); start += importWriteBatchSize {
		end := min(start+importWriteBatchSize, len(early))
		if err := reconcileBatch(early[start:end]); err != nil {
			return result, err
		}
	}

	// Parse version members before grouping so per-version NFO payloads are
	// preserved exactly as in the original pipeline.
	imp.parseCandidateMetadata(ctx, late, precheck.unchanged)
	late = groupEpisodeVersions(late)
	part, err := imp.reconcileCandidates(ctx, late, precheck.unchanged, nil)
	merge(part)
	if err != nil {
		return result, err
	}
	return result, nil
}
