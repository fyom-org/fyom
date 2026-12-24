package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
)

const repairShowNFO = `<?xml version="1.0" encoding="UTF-8"?>
<tvshow>
    <title>Show A</title>
    <year>2022</year>
    <uniqueid type="imdb">tt0000002</uniqueid>
</tvshow>`

const repairEpisodeNFO = `<?xml version="1.0" encoding="UTF-8"?>
<episodedetails>
    <title>Pilot</title>
    <season>1</season>
    <episode>1</episode>
    <plot>First episode.</plot>
    <uniqueid type="imdb">tt1111111</uniqueid>
    <uniqueid type="tmdb">222</uniqueid>
</episodedetails>`

const repairMovieNFO = `<?xml version="1.0" encoding="UTF-8"?>
<movie>
    <title>Movie X</title>
    <year>2021</year>
    <uniqueid type="imdb">tt9999999</uniqueid>
    <uniqueid type="tmdb">999</uniqueid>
</movie>`

type repairFixture struct {
	root        string
	showDir     string
	seasonDir   string
	movieDir    string
	movieFile   string
	ep1File     string
	ep3Fixed    string
	containerID string
}

func buildRepairFixture(t *testing.T) repairFixture {
	t.Helper()
	root := t.TempDir()
	showDir := filepath.Join(root, "ShowA")
	seasonDir := filepath.Join(showDir, "Season 01")
	movieDir := filepath.Join(root, "MovieX")
	containerDir := filepath.Join(root, "ContainerDir")

	fx := repairFixture{
		root:        root,
		showDir:     showDir,
		seasonDir:   seasonDir,
		movieDir:    movieDir,
		movieFile:   filepath.Join(movieDir, "MovieX.mkv"),
		ep1File:     filepath.Join(seasonDir, "S01E01.mkv"),
		ep3Fixed:    filepath.Join(seasonDir, "S01E03.mkv"),
		containerID: "movie-container",
	}

	writeFileHelper(t, filepath.Join(showDir, "tvshow.nfo"), repairShowNFO)
	writeFileHelper(t, filepath.Join(seasonDir, "S01E01.nfo"), repairEpisodeNFO)
	writeFileHelper(t, fx.ep1File, "")
	writeFileHelper(t, filepath.Join(seasonDir, "S01E02.mkv"), "")
	writeFileHelper(t, fx.ep3Fixed, "")
	writeFileHelper(t, filepath.Join(seasonDir, "S01E04.mkv"), "")
	writeFileHelper(t, filepath.Join(movieDir, "movie.nfo"), repairMovieNFO)
	writeFileHelper(t, fx.movieFile, "")
	writeFileHelper(t, filepath.Join(containerDir, "MovieY", "MovieY.mkv"), "")
	return fx
}

func crossedIDs(pairs [][2]string) string {
	ids := make([]model.NFOUniqueID, 0, len(pairs))
	for _, p := range pairs {
		ids = append(ids, model.NFOUniqueID{Type: p[0], Value: p[1]})
	}
	return uniqueIDsToJSON(ids)
}

func seedRepairRows(t *testing.T, db *repository.DB, libID string, fx repairFixture) {
	t.Helper()
	ctx := context.Background()
	mediaRepo := repository.NewMediaRepository(db)

	now := "2024-01-01T00:00:00Z"
	later := "2024-06-01T00:00:00Z"
	season1 := 1

	rows := []*model.MediaItem{
		{ // canonical show, legacy 0016-backfilled paths
			ID: "show-1", Type: "show", Title: "Show A (stale)",
			FilePath: fx.showDir, PrimaryPath: fx.showDir, RootPath: fx.root,
			ProviderID: "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
		{ // duplicate show from unstable-ID era, current-style root.
			// file_path carries a trailing slash: the column is UNIQUE,
			// so historical duplicates necessarily differed there.
			ID: "show-2", Type: "show", Title: "Show A",
			FilePath: fx.showDir + "/", PrimaryPath: fx.showDir, RootPath: fx.showDir,
			ProviderID: "local", LibraryID: libID, CreatedAt: later, UpdatedAt: later,
		},
		{ // episode under duplicate show, wrong title + crossed IDs
			ID: "ep-1", Type: "episode", Title: "Wrong Title",
			FilePath: fx.ep1File, PrimaryPath: fx.ep1File, RootPath: fx.root,
			ParentID: "show-2", Season: &season1, Episode: repository.IntPtr(1),
			UniqueIDs:  crossedIDs([][2]string{{"imdb", "222"}, {"tmdb", "tt1111111"}}),
			ProviderID: "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
		{ // episode under canonical show
			ID: "ep-2", Type: "episode", Title: "Second",
			FilePath: filepath.Join(fx.seasonDir, "S01E02.mkv"), PrimaryPath: filepath.Join(fx.seasonDir, "S01E02.mkv"),
			ParentID: "show-1", Season: &season1, Episode: repository.IntPtr(2),
			ProviderID: "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
		{ // double-nested episode path under duplicate show
			ID:       "ep-3",
			Type:     "episode",
			Title:    "Third",
			FilePath: filepath.Join(fx.ep3Fixed, "S01E03.mkv"), PrimaryPath: filepath.Join(fx.ep3Fixed, "S01E03.mkv"),
			ParentID: "show-2", Season: &season1, Episode: repository.IntPtr(3),
			ProviderID: "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
		// ep-4 (orphan) is seeded separately below with FK enforcement
		// temporarily off, mirroring how such rows were historically written.
		{ // legacy movie: empty primary, wrong title + crossed IDs
			ID:         "movie-1",
			Type:       "movie",
			Title:      "Wrong Episode Title",
			FilePath:   fx.movieFile,
			RootPath:   fx.root,
			UniqueIDs:  crossedIDs([][2]string{{"imdb", "999"}, {"tmdb", "tt9999999"}}),
			ProviderID: "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
		{ // the real movie living under the container directory
			ID:          "movie-y",
			Type:        "movie",
			Title:       "Movie Y",
			FilePath:    filepath.Join(fx.root, "ContainerDir", "MovieY", "MovieY.mkv"),
			PrimaryPath: filepath.Join(fx.root, "ContainerDir", "MovieY", "MovieY.mkv"),
			RootPath:    filepath.Join(fx.root, "ContainerDir", "MovieY"),
			ProviderID:  "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
		{ // container directory persisted as a movie (report-only)
			ID:          fx.containerID,
			Type:        "movie",
			Title:       "ContainerDir",
			FilePath:    filepath.Join(fx.root, "ContainerDir"),
			PrimaryPath: filepath.Join(fx.root, "ContainerDir"),
			RootPath:    fx.root,
			ProviderID:  "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
		},
	}
	for _, row := range rows {
		if err := mediaRepo.Create(ctx, row); err != nil {
			t.Fatalf("seed row %s: %v", row.ID, err)
		}
	}

	orphan := &model.MediaItem{
		ID: "ep-4", Type: "episode", Title: "Fourth",
		FilePath: filepath.Join(fx.seasonDir, "S01E04.mkv"), PrimaryPath: filepath.Join(fx.seasonDir, "S01E04.mkv"),
		RootPath: fx.root, ParentID: "show-1", Season: repository.IntPtr(1), Episode: repository.IntPtr(4),
		ProviderID: "local", LibraryID: libID, CreatedAt: now, UpdatedAt: now,
	}
	if err := mediaRepo.Create(ctx, orphan); err != nil {
		t.Fatalf("seed orphan ep-4: %v", err)
	}
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatalf("disable FK for orphan seed: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE media_items SET parent_id = 'missing-show-id' WHERE id = 'ep-4'`); err != nil {
		t.Fatalf("orphan ep-4 parent: %v", err)
	}
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys=ON`); err != nil {
		t.Fatalf("re-enable FK: %v", err)
	}

	// Legacy movie row: Create's write normalization backfills
	// primary_path from file_path, so restore the historical empty
	// primary with a raw update.
	if _, err := db.ExecContext(ctx, `UPDATE media_items SET primary_path = '' WHERE id = 'movie-1'`); err != nil {
		t.Fatalf("restore legacy empty primary_path: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, username, password, role, preferred_language, created_at, updated_at)
		 VALUES ('user-1', 'alice', 'x', 'user', '', ?, ?)`, now, now); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO user_media_status (user_id, media_item_id, status) VALUES ('user-1', 'show-2', 'watching')`); err != nil {
		t.Fatalf("seed status: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO watch_progress (user_id, media_item_id, position, duration, finished) VALUES ('user-1', 'show-2', 42, 3600, 0)`); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
}

func decodeIDs(t *testing.T, raw string) map[string]string {
	t.Helper()
	if raw == "" {
		return map[string]string{}
	}
	// Storage format written by uniqueIDsToJSON is a JSON object map.
	var out map[string]string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode unique_ids %q: %v", raw, err)
	}
	return out
}

func TestRepairRefreshesLegacyTVDBMapping(t *testing.T) {
	root := t.TempDir()
	movieDir := filepath.Join(root, "Movie")
	movieFile := filepath.Join(movieDir, "Movie.mkv")
	nfoPath := filepath.Join(movieDir, "movie.nfo")
	writeFileHelper(t, nfoPath, `<?xml version="1.0" encoding="UTF-8"?>
<movie>
    <title>Movie</title>
    <imdbid>tt0347246</imdbid>
    <tmdbid>12140</tmdbid>
    <id>tt0347246</id>
</movie>`)
	writeFileHelper(t, movieFile, "")

	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	mediaRepo := repository.NewMediaRepository(db)
	ctx := context.Background()
	now := "2024-01-01T00:00:00Z"
	item := &model.MediaItem{
		ID:          "movie-legacy-ids",
		Type:        "movie",
		Title:       "Movie",
		FilePath:    movieFile,
		PrimaryPath: movieFile,
		RootPath:    movieDir,
		NFOPath:     nfoPath,
		UniqueIDs:   `{"imdb":"tt0347246","tmdb":"12140","tvdb":"tt0347246"}`,
		ProviderID:  "local",
		LibraryID:   lib.ID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := mediaRepo.Create(ctx, item); err != nil {
		t.Fatalf("seed movie: %v", err)
	}

	svc := NewRepairService(db, mediaRepo, repository.NewLibraryRepository(db), repository.NewProviderRepository(db))

	dry, err := svc.Repair(ctx, RepairOptions{LibraryID: lib.ID, Apply: false})
	if err != nil {
		t.Fatalf("dry repair: %v", err)
	}
	if dry.Fixes["metadata_refreshed"] == 0 {
		t.Fatalf("dry repair did not report metadata refresh: %+v", dry.Fixes)
	}
	before, err := mediaRepo.Get(ctx, item.ID)
	if err != nil || before == nil {
		t.Fatalf("get before apply: %v", err)
	}
	if got := decodeIDs(t, before.UniqueIDs); got["tvdb"] != "tt0347246" {
		t.Fatalf("dry run mutated unique_ids: %v", got)
	}

	if _, err := svc.Repair(ctx, RepairOptions{LibraryID: lib.ID, Apply: true}); err != nil {
		t.Fatalf("apply repair: %v", err)
	}
	after, err := mediaRepo.Get(ctx, item.ID)
	if err != nil || after == nil {
		t.Fatalf("get after apply: %v", err)
	}
	got := decodeIDs(t, after.UniqueIDs)
	if got["imdb"] != "tt0347246" || got["tmdb"] != "12140" {
		t.Fatalf("repaired unique_ids = %v, want imdb=tt0347246 tmdb=12140", got)
	}
	if _, ok := got["tvdb"]; ok {
		t.Fatalf("repaired unique_ids still contains invalid tvdb: %v", got)
	}
}

func TestRepairDryRunThenApply(t *testing.T) {
	fx := buildRepairFixture(t)
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, fx.root)
	seedRepairRows(t, db, lib.ID, fx)

	mediaRepo := repository.NewMediaRepository(db)
	svc := NewRepairService(db, mediaRepo, repository.NewLibraryRepository(db), repository.NewProviderRepository(db))
	ctx := context.Background()

	// ── Dry run: report only, DB untouched ──
	dry, err := svc.Repair(ctx, RepairOptions{LibraryID: lib.ID, Apply: false})
	if err != nil {
		t.Fatalf("dry repair: %v", err)
	}
	if !dry.DryRun {
		t.Fatalf("dry report DryRun = false")
	}
	for _, category := range []string{"shows_merged", "episodes_repointed", "orphans_reassigned", "double_nested_fixed", "nfo_backfilled", "metadata_refreshed", "paths_normalized", "suspect_containers"} {
		if dry.Fixes[category] == 0 {
			t.Fatalf("dry run: expected fixes[%q] > 0, got %v", category, dry.Fixes)
		}
	}

	items, err := mediaRepo.ListByLibrary(ctx, lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 9 {
		t.Fatalf("dry run mutated DB: %d items, want 9", len(items))
	}
	movie, err := mediaRepo.Get(ctx, "movie-1")
	if err != nil || movie == nil {
		t.Fatal(err)
	}
	if movie.Title != "Wrong Episode Title" || movie.PrimaryPath != "" {
		t.Fatalf("dry run mutated movie row: %+v", movie)
	}

	// ── Apply ──
	applied, err := svc.Repair(ctx, RepairOptions{LibraryID: lib.ID, Apply: true})
	if err != nil {
		t.Fatalf("apply repair: %v", err)
	}
	if applied.DryRun {
		t.Fatalf("apply report DryRun = true")
	}

	// Duplicate show merged; canonical (earliest) survives.
	shows, err := mediaRepo.ListByLibrary(ctx, lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	showCount := 0
	for _, it := range shows {
		if it.Type == "show" {
			showCount++
			if it.ID != "show-1" {
				t.Fatalf("surviving show = %s, want show-1", it.ID)
			}
			if it.RootPath != fx.showDir || it.PrimaryPath != fx.showDir || it.FilePath != fx.showDir {
				t.Fatalf("show paths not normalized: root=%q primary=%q file=%q", it.RootPath, it.PrimaryPath, it.FilePath)
			}
			if it.NFOPath == "" {
				t.Fatalf("show nfo_path not backfilled")
			}
		}
	}
	if showCount != 1 {
		t.Fatalf("shows after repair = %d, want 1", showCount)
	}

	// Episodes repointed (incl. orphan) to canonical show.
	for _, epID := range []string{"ep-1", "ep-2", "ep-3", "ep-4"} {
		ep, err := mediaRepo.Get(ctx, epID)
		if err != nil || ep == nil {
			t.Fatalf("get %s: %v", epID, err)
		}
		if ep.ParentID != "show-1" {
			t.Fatalf("%s parent = %q, want show-1", epID, ep.ParentID)
		}
	}

	// Double-nested episode path fixed to the existing file.
	ep3, _ := mediaRepo.Get(ctx, "ep-3")
	if ep3.PrimaryPath != fx.ep3Fixed || ep3.FilePath != fx.ep3Fixed {
		t.Fatalf("ep-3 paths = %q/%q, want %q", ep3.PrimaryPath, ep3.FilePath, fx.ep3Fixed)
	}
	if _, err := os.Stat(fx.ep3Fixed); err != nil {
		t.Fatalf("fixed ep-3 target should exist: %v", err)
	}

	// Metadata refreshed from NFO on disk.
	ep1, _ := mediaRepo.Get(ctx, "ep-1")
	if ep1.Title != "Pilot" {
		t.Fatalf("ep-1 title = %q, want Pilot", ep1.Title)
	}
	if got := decodeIDs(t, ep1.UniqueIDs); got["imdb"] != "tt1111111" || got["tmdb"] != "222" {
		t.Fatalf("ep-1 unique_ids = %v, want imdb=tt1111111 tmdb=222", got)
	}
	movie, err = mediaRepo.Get(ctx, "movie-1")
	if err != nil || movie == nil {
		t.Fatalf("re-get movie-1 after apply: %v", err)
	}
	if movie.Title != "Movie X" {
		t.Fatalf("movie title = %q, want Movie X", movie.Title)
	}
	if movie.PrimaryPath != fx.movieFile || movie.RootPath != fx.movieDir || movie.NFOPath == "" {
		t.Fatalf("movie paths not repaired: primary=%q root=%q nfo=%q", movie.PrimaryPath, movie.RootPath, movie.NFOPath)
	}
	if got := decodeIDs(t, movie.UniqueIDs); got["imdb"] != "tt9999999" || got["tmdb"] != "999" {
		t.Fatalf("movie unique_ids = %v, want imdb=tt9999999 tmdb=999", got)
	}

	// User state merged onto the canonical show.
	var status string
	err = db.QueryRowContext(ctx, `SELECT status FROM user_media_status WHERE user_id='user-1' AND media_item_id='show-1'`).Scan(&status)
	if err != nil {
		t.Fatalf("merged status missing: %v", err)
	}
	if status != "watching" {
		t.Fatalf("merged status = %q, want watching", status)
	}
	var pos int
	err = db.QueryRowContext(ctx, `SELECT position FROM watch_progress WHERE user_id='user-1' AND media_item_id='show-1'`).Scan(&pos)
	if err != nil || pos != 42 {
		t.Fatalf("merged progress position = %d err=%v, want 42", pos, err)
	}

	// Container row is report-only: still present.
	container, err := mediaRepo.Get(ctx, fx.containerID)
	if err != nil || container == nil {
		t.Fatalf("container row should be retained (report-only): %v", err)
	}

	// ── Idempotency: second apply finds nothing fixable ──
	second, err := svc.Repair(ctx, RepairOptions{LibraryID: lib.ID, Apply: true})
	if err != nil {
		t.Fatalf("second repair: %v", err)
	}
	for _, category := range []string{"shows_merged", "duplicates_merged", "episodes_repointed", "orphans_reassigned", "double_nested_fixed", "nfo_backfilled", "metadata_refreshed", "paths_normalized"} {
		if second.Fixes[category] != 0 {
			t.Fatalf("second run fixes[%q] = %d, want 0 (report: %+v actions: %+v)", category, second.Fixes[category], second.Fixes, second.Actions)
		}
	}
	if second.Fixes["suspect_containers"] != 1 {
		t.Fatalf("second run suspect_containers = %d, want 1 (still reported)", second.Fixes["suspect_containers"])
	}
}
