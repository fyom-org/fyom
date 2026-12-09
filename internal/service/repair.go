package service

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
)

// RepairService fixes legacy media_items corruption written by older
// importer versions, with a dry-run-first workflow:
//
//   - shows imported before stable show IDs existed can be duplicated
//     per directory, with episodes split across the copies;
//   - pre-0016 rows carry backfilled path semantics that do not match
//     the current importer (root_path = library source for every item,
//     primary_path copied from a possibly wrong legacy file_path,
//     nfo_path always empty);
//   - a historical episode-import bug double-nested playable paths
//     (dir/file/file);
//   - old NFO parsing cross-mapped unique IDs and could take a
//     movie's title from a per-episode NFO in the same directory.
//
// Repairs are deterministic and idempotent: path normalization is
// derived from current importer invariants, double-nest fixes are
// only applied when the corrected path exists on the library
// filesystem, NFO backfill only when the sidecar file exists, and
// metadata refresh re-parses the actual NFO on disk. Container-like
// rows (a "movie" whose primary path is a directory containing other
// items) are reported but never deleted automatically.
//
// With Apply=false nothing is written. The report describes exactly
// what would (or did) change, so an operator can review a dry run
// before applying. Re-running after a successful apply reports zero
// fixable actions (report-only findings may remain).
type RepairService struct {
	db           *repository.DB
	mediaRepo    *repository.MediaRepository
	libraryRepo  *repository.LibraryRepository
	providerRepo *repository.ProviderRepository
}

// NewRepairService creates a RepairService.
func NewRepairService(db *repository.DB, mediaRepo *repository.MediaRepository, libraryRepo *repository.LibraryRepository, providerRepo *repository.ProviderRepository) *RepairService {
	return &RepairService{
		db:           db,
		mediaRepo:    mediaRepo,
		libraryRepo:  libraryRepo,
		providerRepo: providerRepo,
	}
}

// RepairOptions controls a repair run.
type RepairOptions struct {
	// LibraryID limits the repair to one library; empty means all.
	LibraryID string
	// Apply writes changes; false is a dry run (default-safe).
	Apply bool
}

// RepairAction describes the changes (or planned changes) for one item.
type RepairAction struct {
	MediaID   string   `json:"media_id"`
	Type      string   `json:"type"`
	LibraryID string   `json:"library_id"`
	Actions   []string `json:"actions"`
}

// RepairReport summarizes a repair run.
type RepairReport struct {
	DryRun         bool           `json:"dry_run"`
	Libraries      int            `json:"libraries"`
	ItemsScanned   int            `json:"items_scanned"`
	Fixes          map[string]int `json:"fixes"`
	Actions        []RepairAction `json:"actions,omitempty"`
	SuspectRows    []RepairAction `json:"suspect_rows,omitempty"`
	Unresolved     []RepairAction `json:"unresolved,omitempty"`
	SkippedSources []string       `json:"skipped_sources,omitempty"`

	actionIndex map[string]int `json:"-"`
}

type repairWork struct {
	item    model.MediaItem
	dirty   bool
	deleted bool
}

type repairMerge struct {
	fromID string
	toID   string
	kind   string // show | movie | episode
}

// Repair runs the repair pipeline over one library (LibraryID set) or
// all libraries. It is safe to run in dry-run mode against a live
// database; apply mode performs writes with SQLite busy retries.
func (s *RepairService) Repair(ctx context.Context, opts RepairOptions) (*RepairReport, error) {
	report := &RepairReport{
		DryRun:  !opts.Apply,
		Fixes:   map[string]int{},
		Actions: []RepairAction{},
	}

	var libs []model.Library
	if opts.LibraryID != "" {
		lib, err := s.libraryRepo.GetByID(ctx, opts.LibraryID)
		if err != nil || lib == nil {
			return nil, fmt.Errorf("library not found: %s", opts.LibraryID)
		}
		libs = []model.Library{*lib}
	} else {
		var err error
		libs, err = s.libraryRepo.List(ctx)
		if err != nil {
			return nil, fmt.Errorf("list libraries: %w", err)
		}
	}
	report.Libraries = len(libs)

	for i := range libs {
		if err := s.repairLibrary(ctx, &libs[i], opts.Apply, report); err != nil {
			return report, fmt.Errorf("repair library %s: %w", libs[i].ID, err)
		}
	}

	return report, nil
}

func (r *RepairReport) addFix(work *repairWork, category, msg string) {
	r.Fixes[category]++
	work.dirty = true
	if r.actionIndex == nil {
		r.actionIndex = map[string]int{}
	}
	if idx, ok := r.actionIndex[work.item.ID]; ok {
		r.Actions[idx].Actions = append(r.Actions[idx].Actions, msg)
		return
	}
	r.Actions = append(r.Actions, RepairAction{
		MediaID:   work.item.ID,
		Type:      work.item.Type,
		LibraryID: work.item.LibraryID,
		Actions:   []string{msg},
	})
	r.actionIndex[work.item.ID] = len(r.Actions) - 1
}

func (s *RepairService) repairLibrary(ctx context.Context, lib *model.Library, apply bool, report *RepairReport) error {
	items, err := s.mediaRepo.ListByLibrary(ctx, lib.ID)
	if err != nil {
		return fmt.Errorf("list items: %w", err)
	}
	report.ItemsScanned += len(items)

	impFS, fsOK := s.fsForLibrary(ctx, lib)
	if !fsOK {
		report.SkippedSources = append(report.SkippedSources, lib.ID)
	}

	works := make([]*repairWork, 0, len(items))
	byID := make(map[string]*repairWork, len(items))
	for i := range items {
		cp := items[i]
		w := &repairWork{item: cp}
		works = append(works, w)
		byID[cp.ID] = w
	}

	// Stage 1: path semantics normalization (DB-internal).
	for _, w := range works {
		normalizeItemPaths(w, lib, report)
	}

	// Stage 2: double-nested playable path fix (FS-verified).
	if fsOK {
		for _, w := range works {
			fixDoubleNestedPaths(ctx, impFS, w, report)
		}
	}

	// Stage 3: NFO sidecar backfill (FS-verified, only fills empties).
	if fsOK {
		for _, w := range works {
			backfillNFOPath(ctx, impFS, w, report)
		}
	}

	// Stage 4: merge duplicate rows per effective identity.
	merges := mergeDuplicates(works, report)
	// (merges are executed in stage 7 after item updates)

	// Stage 5: reassign orphan episodes to the owning show.
	reassignOrphanEpisodes(works, byID, report)

	// Stage 6: refresh title/unique IDs from the NFO actually on disk.
	if fsOK {
		for _, w := range works {
			if !w.deleted {
				refreshMetadataFromNFO(ctx, impFS, w, report)
			}
		}
	}

	// Stage 7: container-like rows are reported, never deleted.
	reportSuspectContainers(ctx, impFS, fsOK, works, lib, report)

	if !apply {
		return nil
	}

	// Persist dirty surviving items first (paths, parents, metadata).
	for _, w := range works {
		if w.deleted || !w.dirty {
			continue
		}
		item := w.item
		if err := s.mediaRepo.Update(ctx, &item); err != nil {
			return fmt.Errorf("update item %s: %w", w.item.ID, err)
		}
	}

	// Execute merges: move statuses/progress, then delete duplicates.
	for _, m := range merges {
		if err := s.mergeUserState(ctx, m.fromID, m.toID); err != nil {
			return fmt.Errorf("merge user state %s -> %s: %w", m.fromID, m.toID, err)
		}
		if err := s.mediaRepo.Delete(ctx, m.fromID); err != nil {
			return fmt.Errorf("delete duplicate %s (%s): %w", m.fromID, m.kind, err)
		}
	}

	return nil
}

// fsForLibrary resolves the ImportFS for a library. It reports false
// (with a nil FS) when the backing storage is unavailable; DB-internal
// repairs still run, FS-verified repairs are skipped.
func (s *RepairService) fsForLibrary(ctx context.Context, lib *model.Library) (ImportFS, bool) {
	providerID := lib.ProviderID
	if providerID == "" || providerID == "local" {
		return NewLocalImportFS(), true
	}
	if s.providerRepo == nil {
		return nil, false
	}
	rec, err := s.providerRepo.GetByID(ctx, providerID)
	if err != nil || rec == nil {
		return nil, false
	}
	if rec.Type != "s3" {
		return nil, false
	}
	s3fs, err := NewS3ImportFS(ctx, rec, lib.SourcePath)
	if err != nil {
		return nil, false
	}
	return s3fs, true
}

func isVideoPath(p string) bool {
	return videoExtensions[strings.ToLower(filepath.Ext(p))]
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// normalizeItemPaths applies current-importer path invariants to one
// legacy row (in memory only; caller persists in apply mode).
func normalizeItemPaths(w *repairWork, lib *model.Library, report *RepairReport) {
	item := &w.item

	switch item.Type {
	case "show":
		showDir := effectiveShowDir(item, lib.SourcePath)
		if showDir == "" {
			return
		}
		if item.RootPath != showDir {
			report.addFix(w, "paths_normalized", fmt.Sprintf("root_path: %q -> %q", item.RootPath, showDir))
			item.RootPath = showDir
		}
		// file_path is UNIQUE NOT NULL, so a show's directory is its
		// stored identity path in all three columns (the current
		// importer writes "" there, which collides for a second show).
		if item.PrimaryPath != showDir {
			report.addFix(w, "paths_normalized", fmt.Sprintf("primary_path: %q -> %q", item.PrimaryPath, showDir))
			item.PrimaryPath = showDir
		}
		if item.FilePath != showDir {
			report.addFix(w, "paths_normalized", fmt.Sprintf("file_path: %q -> %q", item.FilePath, showDir))
			item.FilePath = showDir
		}

	case "movie", "episode":
		primary := firstNonEmpty(item.PrimaryPath, item.FilePath)
		if primary == "" {
			report.Unresolved = append(report.Unresolved, RepairAction{
				MediaID:   item.ID,
				Type:      item.Type,
				LibraryID: item.LibraryID,
				Actions:   []string{"no primary/file path known; cannot normalize paths"},
			})
			return
		}
		if item.PrimaryPath != primary {
			report.addFix(w, "paths_normalized", fmt.Sprintf("primary_path: %q -> %q", item.PrimaryPath, primary))
			item.PrimaryPath = primary
		}
		if item.FilePath != primary {
			report.addFix(w, "paths_normalized", fmt.Sprintf("file_path: %q -> %q", item.FilePath, primary))
			item.FilePath = primary
		}
		wantRoot := ""
		if item.Type == "movie" {
			wantRoot = filepath.Dir(primary)
		}
		// Episodes intentionally keep root_path unset, matching the
		// current importer (reconcileEpisode never sets it). The
		// repository write normalization stores "/" for empty root
		// paths, so "/" is the canonical stored value here;
		// normalizing to "" would flip-flop on every repair run.
		if item.Type == "episode" {
			wantRoot = "/"
		}
		if item.RootPath != wantRoot {
			report.addFix(w, "paths_normalized", fmt.Sprintf("root_path: %q -> %q", item.RootPath, wantRoot))
			item.RootPath = wantRoot
		}
	}
}

func effectiveShowDir(item *model.MediaItem, librarySource string) string {
	for _, c := range []string{item.PrimaryPath, item.FilePath, item.RootPath} {
		if c != "" && c != librarySource && !isVideoPath(c) {
			return c
		}
	}
	for _, c := range []string{item.PrimaryPath, item.FilePath} {
		if c == "" {
			continue
		}
		if isVideoPath(c) {
			return filepath.Dir(c)
		}
		return c
	}
	return item.RootPath
}

// denestedPath collapses a dir/file/file double-nesting: the parent
// directory name repeats the file name (e.g. ".../ep.mkv/ep.mkv").
func denestedPath(p string) string {
	if !isVideoPath(p) {
		return p
	}
	dir := filepath.Dir(p)
	if filepath.Base(dir) != filepath.Base(p) {
		return p
	}
	return filepath.Join(filepath.Dir(dir), filepath.Base(p))
}

func fixDoubleNestedPaths(ctx context.Context, impFS ImportFS, w *repairWork, report *RepairReport) {
	item := &w.item
	if item.Type != "movie" && item.Type != "episode" {
		return
	}
	fixedPrimary := denestedPath(item.PrimaryPath)
	if fixedPrimary != item.PrimaryPath && impFS.Exists(ctx, fixedPrimary) {
		report.addFix(w, "double_nested_fixed", fmt.Sprintf("primary_path: %q -> %q", item.PrimaryPath, fixedPrimary))
		item.PrimaryPath = fixedPrimary
		item.FilePath = fixedPrimary
		return
	}
	fixedFile := denestedPath(item.FilePath)
	if fixedFile != item.FilePath && impFS.Exists(ctx, fixedFile) {
		report.addFix(w, "double_nested_fixed", fmt.Sprintf("file_path: %q -> %q", item.FilePath, fixedFile))
		item.FilePath = fixedFile
		if item.PrimaryPath == item.FilePath || denestedPath(item.PrimaryPath) == item.PrimaryPath {
			item.PrimaryPath = fixedFile
		}
	}
}

func backfillNFOPath(ctx context.Context, impFS ImportFS, w *repairWork, report *RepairReport) {
	item := &w.item
	if item.NFOPath != "" {
		return
	}

	var candidates []string
	switch item.Type {
	case "show":
		if item.RootPath != "" {
			candidates = []string{impFS.Join(item.RootPath, "tvshow.nfo")}
		}
	case "movie":
		dir := filepath.Dir(item.PrimaryPath)
		candidates = []string{
			impFS.Join(dir, "movie.nfo"),
			impFS.Join(dir, trimExt(baseName(item.PrimaryPath))+".nfo"),
		}
	case "episode":
		dir := filepath.Dir(item.PrimaryPath)
		candidates = []string{impFS.Join(dir, trimExt(baseName(item.PrimaryPath))+".nfo")}
	default:
		return
	}

	for _, cand := range candidates {
		if impFS.Exists(ctx, cand) {
			report.addFix(w, "nfo_backfilled", fmt.Sprintf("nfo_path: \"\" -> %q", cand))
			item.NFOPath = cand
			return
		}
	}
}

func mergeDuplicates(works []*repairWork, report *RepairReport) []repairMerge {
	var merges []repairMerge
	groups := map[string][]*repairWork{}

	for _, w := range works {
		var key string
		switch w.item.Type {
		case "show":
			if w.item.RootPath == "" {
				continue
			}
			key = "show|" + w.item.LibraryID + "|" + w.item.RootPath
		case "movie", "episode":
			if w.item.PrimaryPath == "" {
				continue
			}
			key = w.item.Type + "|" + w.item.LibraryID + "|" + w.item.PrimaryPath
		default:
			continue
		}
		groups[key] = append(groups[key], w)
	}

	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			if group[i].item.CreatedAt != group[j].item.CreatedAt {
				return group[i].item.CreatedAt < group[j].item.CreatedAt
			}
			return group[i].item.ID < group[j].item.ID
		})
		canonical := group[0]
		for _, dup := range group[1:] {
			kind := dup.item.Type
			category := "duplicates_merged"
			if kind == "show" {
				category = "shows_merged"
			}
			report.addFix(dup, category, fmt.Sprintf("duplicate %s merged into %s", kind, canonical.item.ID))
			dup.deleted = true
			merges = append(merges, repairMerge{fromID: dup.item.ID, toID: canonical.item.ID, kind: kind})

			if kind == "show" {
				// Repoint episodes of the duplicate show (in memory;
				// persisted with the episode updates in apply mode).
				for _, w := range works {
					if w.deleted || w.item.Type != "episode" {
						continue
					}
					if w.item.ParentID == dup.item.ID {
						report.addFix(w, "episodes_repointed", fmt.Sprintf("parent_id: %q -> %q", dup.item.ID, canonical.item.ID))
						w.item.ParentID = canonical.item.ID
					}
				}
			}
		}
	}

	return merges
}

func reassignOrphanEpisodes(works []*repairWork, byID map[string]*repairWork, report *RepairReport) {
	showsByLibrary := map[string][]*repairWork{}
	for _, w := range works {
		if w.deleted || w.item.Type != "show" {
			continue
		}
		showsByLibrary[w.item.LibraryID] = append(showsByLibrary[w.item.LibraryID], w)
	}

	for _, w := range works {
		if w.deleted || w.item.Type != "episode" {
			continue
		}
		parent := byID[w.item.ParentID]
		if parent != nil && !parent.deleted && parent.item.Type == "show" {
			continue
		}

		primary := w.item.PrimaryPath
		best := ""
		bestLen := -1
		for _, show := range showsByLibrary[w.item.LibraryID] {
			root := show.item.RootPath
			if root == "" {
				continue
			}
			if primary == root || strings.HasPrefix(primary, strings.TrimSuffix(root, "/")+"/") {
				if len(root) > bestLen {
					best = show.item.ID
					bestLen = len(root)
				}
			}
		}
		if best != "" {
			report.addFix(w, "orphans_reassigned", fmt.Sprintf("parent_id: %q -> %q", w.item.ParentID, best))
			w.item.ParentID = best
		} else {
			report.Unresolved = append(report.Unresolved, RepairAction{
				MediaID:   w.item.ID,
				Type:      w.item.Type,
				LibraryID: w.item.LibraryID,
				Actions:   []string{fmt.Sprintf("orphan episode (parent_id=%q) has no owning show by path prefix", w.item.ParentID)},
			})
		}
	}
}

func refreshMetadataFromNFO(ctx context.Context, impFS ImportFS, w *repairWork, report *RepairReport) {
	item := &w.item
	if item.NFOPath == "" || !impFS.Exists(ctx, item.NFOPath) {
		return
	}

	f, err := impFS.Open(ctx, item.NFOPath)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	scratch := *item
	switch item.Type {
	case "movie":
		nfo, err := ParseMovieNFO(f)
		if err != nil || nfo == nil {
			return
		}
		applyMovieNFOFields(&scratch, nfo)
		scratch.Title = nfo.Title
	case "show":
		nfo, err := ParseShowNFO(f)
		if err != nil || nfo == nil {
			return
		}
		applyShowNFOFields(&scratch, nfo)
	case "episode":
		eps, err := ParseEpisodeNFOs(f)
		if err != nil || len(eps) == 0 {
			return
		}
		picked := eps[0]
		for i := range eps {
			if item.Season != nil && item.Episode != nil && eps[i].Season == *item.Season && eps[i].Episode == *item.Episode {
				picked = eps[i]
				break
			}
		}
		applyEpisodeNFOFields(&scratch, &picked)
	default:
		return
	}

	changed := []string{}
	if scratch.Title != "" && scratch.Title != item.Title {
		changed = append(changed, fmt.Sprintf("title: %q -> %q", item.Title, scratch.Title))
		item.Title = scratch.Title
	}
	if scratch.UniqueIDs != "" && scratch.UniqueIDs != item.UniqueIDs {
		changed = append(changed, "unique_ids refreshed from NFO")
		item.UniqueIDs = scratch.UniqueIDs
	}
	for _, msg := range changed {
		report.addFix(w, "metadata_refreshed", msg)
	}
}

func reportSuspectContainers(ctx context.Context, impFS ImportFS, fsOK bool, works []*repairWork, lib *model.Library, report *RepairReport) {
	for _, w := range works {
		if w.deleted || w.item.Type != "movie" {
			continue
		}
		primary := w.item.PrimaryPath
		if primary == "" {
			continue
		}
		isDirLike := !isVideoPath(primary)
		if fsOK && impFS != nil {
			if _, err := impFS.ReadDir(ctx, primary); err == nil {
				isDirLike = true
			}
		}
		if !isDirLike {
			continue
		}
		prefix := strings.TrimSuffix(primary, "/") + "/"
		hasDescendant := false
		for _, other := range works {
			if other == w || other.deleted || other.item.LibraryID != lib.ID {
				continue
			}
			if strings.HasPrefix(other.item.PrimaryPath, prefix) || strings.HasPrefix(other.item.RootPath, prefix) {
				hasDescendant = true
				break
			}
		}
		if hasDescendant {
			report.Fixes["suspect_containers"]++
			report.SuspectRows = append(report.SuspectRows, RepairAction{
				MediaID:   w.item.ID,
				Type:      w.item.Type,
				LibraryID: w.item.LibraryID,
				Actions:   []string{fmt.Sprintf("movie primary_path %q is a directory containing other items; reported only, not deleted (re-import the library or delete manually)", primary)},
			})
		}
	}
}

// mergeUserState moves per-user status/progress rows from a duplicate
// item to its canonical survivor (canonical rows win on conflict),
// then removes the duplicate's rows.
func (s *RepairService) mergeUserState(ctx context.Context, fromID, toID string) error {
	return repository.WithSQLiteBusyRetry(ctx, func() error {
		if _, err := s.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO user_media_status (user_id, media_item_id, status, created_at, updated_at)
			 SELECT user_id, ?, status, created_at, updated_at FROM user_media_status WHERE media_item_id = ?`,
			toID, fromID); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO watch_progress (user_id, media_item_id, position, duration, finished, updated_at)
			 SELECT user_id, ?, position, duration, finished, updated_at FROM watch_progress WHERE media_item_id = ?`,
			toID, fromID); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM user_media_status WHERE media_item_id = ?`, fromID); err != nil {
			return err
		}
		_, err := s.db.ExecContext(ctx, `DELETE FROM watch_progress WHERE media_item_id = ?`, fromID)
		return err
	})
}
