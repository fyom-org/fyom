package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/require"
)

// episodeVersionRow is the subset of media_items the episode version
// tests assert on.
type episodeVersionRow struct {
	id        string
	filePath  string
	groupID   string
	label     string
	season    int
	episode   int
	isDefault int
	status    string
}

func loadEpisodeVersions(t *testing.T, db *repository.DB, libraryID string) []episodeVersionRow {
	t.Helper()
	rows, err := db.Query(`SELECT id, file_path, COALESCE(version_group_id,''), version_label,
		season, episode, version_is_default, status
		FROM media_items WHERE library_id = ? AND type = 'episode'`, libraryID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []episodeVersionRow
	for rows.Next() {
		var r episodeVersionRow
		require.NoError(t, rows.Scan(&r.id, &r.filePath, &r.groupID, &r.label,
			&r.season, &r.episode, &r.isDefault, &r.status))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

func importEpisodeVersionLibrary(t *testing.T, root string) (*repository.DB, string, *Importer) {
	t.Helper()
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	importer := NewImporter(NewLocalImportFS(), "local", db,
		repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	return db, lib.ID, importer
}

func writeEpisodeVersionShow(t *testing.T, root string, files map[string]string) {
	t.Helper()
	showDir := filepath.Join(root, "Show A")
	writeFileHelper(t, filepath.Join(showDir, "tvshow.nfo"), showNFOFixture)
	for name, content := range files {
		writeFileHelper(t, filepath.Join(showDir, "Season 01", name), content)
	}
}

func TestGroupEpisodeVersions_KeyedByFilenameIdentity(t *testing.T) {
	mk := func(id, show, root string, s, e int, identity, multi bool, nfoS, nfoE int) ImportCandidate {
		c := ImportCandidate{
			ID: id, Kind: ImportEntityEpisode, ShowID: show, SeasonRootPath: root,
			SeasonNumber: &s, EpisodeNumber: &e,
			PrimaryPath: root + "/" + id + ".mkv", NFOPath: root + "/" + id + ".nfo",
			HasEpisodeIdentity: identity, MultiEpisode: multi,
		}
		if nfoS > 0 {
			c.EpisodeNFO = &model.NFOEpisode{Season: nfoS, Episode: nfoE}
		}
		return c
	}

	candidates := []ImportCandidate{
		mk("a", "show-1", "/lib/Show/Season 01", 1, 1, true, false, 0, 0),
		mk("b", "show-1", "/lib/Show/Season 01", 1, 1, true, false, 0, 0),
		mk("other-season", "show-1", "/lib/Show/Season 01", 2, 1, true, false, 0, 0),
		mk("other-root", "show-1", "/lib/Show/Season 02", 1, 1, true, false, 0, 0),
		mk("other-show", "show-2", "/lib/Show/Season 01", 1, 1, true, false, 0, 0),
		mk("multi", "show-1", "/lib/Show/Season 01", 1, 2, true, true, 0, 0),
		mk("no-identity", "show-1", "/lib/Show/Season 01", 1, 0, false, false, 0, 0),
		// NFO disagreement must not merge different filename episodes.
		mk("nfo-a", "show-1", "/lib/Show/Season 01", 1, 3, true, false, 1, 9),
		mk("nfo-b", "show-1", "/lib/Show/Season 01", 1, 4, true, false, 1, 9),
	}

	out := groupEpisodeVersions(candidates)
	byID := map[string]ImportCandidate{}
	for _, c := range out {
		byID[c.ID] = c
	}
	// "a" owns the merged candidate; both source files are versions.
	require.Equal(t, 2, len(byID["a"].Versions))
	require.ElementsMatch(t,
		[]string{"/lib/Show/Season 01/a.mkv", "/lib/Show/Season 01/b.mkv"},
		[]string{byID["a"].Versions[0].Path, byID["a"].Versions[1].Path})
	require.NotContains(t, byID, "b")
	for _, id := range []string{"other-season", "other-root", "other-show", "multi", "no-identity", "nfo-a", "nfo-b"} {
		require.Empty(t, byID[id].Versions, "%s must stay standalone", id)
	}
	require.Len(t, out, 8)
}

func TestEpisodeVersionLabel_IgnoresDirectoryToken(t *testing.T) {
	require.Equal(t, "2160p", episodeVersionLabel("/tmp/nix-shell.M9X9za/Show/Season 01/Show - S01E01 - 2160p.mkv"))
}

func TestEpisodeVersionLabel_WhitespaceAndBrackets(t *testing.T) {
	require.Equal(t, "2160p", episodeVersionLabel("Show - S01E01 2160p.mkv"))
	require.Equal(t, "2160p", episodeVersionLabel("Show.S01E01.2160p.mkv"))
	require.Equal(t, "720p.WEB", episodeVersionLabel("Show - S01E01 - [720p.WEB].mkv"))
	require.Equal(t, "", episodeVersionLabel("Show - S01E01.mkv"))
	require.Equal(t, "", episodeVersionLabel("Show - 720p.mkv"))
}

// TestImport_EpisodeMultipleVersions verifies Jellyfin-style grouping:
// same show / season folder / SxxEyy files become one logical episode
// with one default (highest resolution) and one listing row.
func TestImport_EpisodeMultipleVersions(t *testing.T) {
	root := t.TempDir()
	writeEpisodeVersionShow(t, root, map[string]string{
		"Show A - S01E01 - 2160p.mkv":  "",
		"Show A - S01E01 - 1080p.mkv":  "",
		"Show A - S01E01 - [720p].mkv": "",
		"Show A - S01E02 - 1080p.mkv":  "",
	})

	db, libID, importer := importEpisodeVersionLibrary(t, root)
	ctx := context.Background()
	_, err := importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows := loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 4)

	var defaults []episodeVersionRow
	groupIDs := map[string]string{}
	for _, r := range rows {
		if r.isDefault == 1 {
			defaults = append(defaults, r)
		}
		groupIDs[filepath.Base(r.filePath)] = r.groupID
		if filepath.Base(r.filePath) == "Show A - S01E02 - 1080p.mkv" {
			// A different logical episode is its own standalone row, not a
			// member of the E01 version group.
			require.Empty(t, r.groupID)
			continue
		}
		require.NotEmpty(t, r.groupID)
	}
	require.Len(t, defaults, 1)
	require.Equal(t, "Show A - S01E01 - 2160p.mkv", filepath.Base(defaults[0].filePath))
	require.Equal(t, "2160p", defaults[0].label)
	require.Equal(t, 1, defaults[0].season)
	require.Equal(t, 1, defaults[0].episode)

	// All E01 files share one episode group; E02 has a different logical
	// episode identity.
	require.NotEqual(t, groupIDs["Show A - S01E01 - 2160p.mkv"], groupIDs["Show A - S01E02 - 1080p.mkv"])
	for _, r := range rows {
		if r.season == 1 && r.episode == 1 {
			require.Equal(t, defaults[0].groupID, r.groupID)
		}
	}

	// One logical row per episode in listings.
	mediaRepo := repository.NewMediaRepository(db)
	items, total, err := mediaRepo.ListPaged(ctx, 1, 100, repository.MediaListFilter{
		Type: "episode", AllowedLibraryIDs: []string{libID}, HideMissing: true,
	})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.NotEmpty(t, items[0].ID)
	require.NotEmpty(t, items[1].ID)

	// Idempotent re-import keeps rows and group.
	_, err = importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)
	rows2 := loadEpisodeVersions(t, db, libID)
	require.Len(t, rows2, 4)
	for _, r := range rows2 {
		if filepath.Base(r.filePath) == "Show A - S01E02 - 1080p.mkv" {
			require.Empty(t, r.groupID)
			continue
		}
		require.Equal(t, defaults[0].groupID, r.groupID)
		if r.isDefault == 1 {
			require.Equal(t, defaults[0].id, r.id)
		}
	}
}

// TestImport_EpisodeVersionGroupingExclusions verifies multi-episode
// files, files without filename episode identity, and different
// seasons/shows never join a version group.
func TestImport_EpisodeVersionGroupingExclusions(t *testing.T) {
	root := t.TempDir()
	writeEpisodeVersionShow(t, root, map[string]string{
		"Show A - S01E01 - 2160p.mkv":    "",
		"Show A - S01E01 - 1080p.mkv":    "",
		"Show A - S01E01E02 - 1080p.mkv": "",
		"Show A - S01E01-E02 - 720p.mkv": "",
		"Show A - 720p.mkv":              "",
		"Show A - S01E02 - 1080p.mkv":    "",
	})

	db, libID, importer := importEpisodeVersionLibrary(t, root)
	ctx := context.Background()
	_, err := importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows := loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 6)

	byBase := map[string]episodeVersionRow{}
	for _, r := range rows {
		byBase[filepath.Base(r.filePath)] = r
	}

	// Single-episode pair groups.
	require.Equal(t,
		byBase["Show A - S01E01 - 2160p.mkv"].groupID,
		byBase["Show A - S01E01 - 1080p.mkv"].groupID)
	require.NotEmpty(t, byBase["Show A - S01E01 - 2160p.mkv"].groupID)

	// Multi-episode files are standalone and must not join the E01 group.
	require.Empty(t, byBase["Show A - S01E01E02 - 1080p.mkv"].groupID)
	require.Empty(t, byBase["Show A - S01E01-E02 - 720p.mkv"].groupID)

	// No filename episode identity -> not grouped.
	require.Empty(t, byBase["Show A - 720p.mkv"].groupID)

	// Different episode -> own group identity, not the E01 group.
	require.NotEqual(t,
		byBase["Show A - S01E01 - 2160p.mkv"].groupID,
		byBase["Show A - S01E02 - 1080p.mkv"].groupID)
}

// TestImport_EpisodeVersionDefaultSwitchTransfersState verifies that a
// rescan which promotes another version moves watch progress and user
// status to the new default and keeps one logical episode row.
func TestImport_EpisodeVersionDefaultSwitchTransfersState(t *testing.T) {
	root := t.TempDir()
	writeEpisodeVersionShow(t, root, map[string]string{
		"Show A - S01E01 - 2160p.mkv": "",
		"Show A - S01E01 - 1080p.mkv": "",
	})
	db, libID, importer := importEpisodeVersionLibrary(t, root)
	ctx := context.Background()
	_, err := importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows := loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 2)
	var defaultID, siblingID string
	for _, r := range rows {
		if r.isDefault == 1 {
			defaultID = r.id
		} else {
			siblingID = r.id
		}
	}
	require.NotEmpty(t, defaultID)
	require.NotEmpty(t, siblingID)

	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-episode-version", Username: "episode-version", Password: "x", Role: "user"}))
	require.NoError(t, repository.NewMediaRepository(db).UpsertProgress(ctx, "u-episode-version", defaultID, 90, 3600, false))
	require.NoError(t, repository.NewUserMediaStatusRepository(db).SetStatus(ctx, "u-episode-version", defaultID, "watching"))

	// Replace the 2160p file with an even better version: it becomes the
	// new default and inherits progress/status from the old default.
	require.NoError(t, os.Remove(filepath.Join(root, "Show A", "Season 01", "Show A - S01E01 - 2160p.mkv")))
	writeFileHelper(t, filepath.Join(root, "Show A", "Season 01", "Show A - S01E01 - 4K.mkv"), "")
	_, err = importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows = loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 3)
	var newDefault *episodeVersionRow
	for i := range rows {
		require.Equal(t, rows[0].groupID, rows[i].groupID)
		if rows[i].isDefault == 1 {
			newDefault = &rows[i]
		}
	}
	require.NotNil(t, newDefault)
	require.Equal(t, "4K", newDefault.label)
	require.NotEqual(t, defaultID, newDefault.id)

	progress, err := repository.NewMediaRepository(db).GetProgress(ctx, "u-episode-version", newDefault.id)
	require.NoError(t, err)
	require.NotNil(t, progress)
	require.Equal(t, 90, progress.Position)
	oldProgress, err := repository.NewMediaRepository(db).GetProgress(ctx, "u-episode-version", defaultID)
	require.NoError(t, err)
	require.Nil(t, oldProgress)

	status, err := repository.NewUserMediaStatusRepository(db).GetStatus(ctx, "u-episode-version", newDefault.id)
	require.NoError(t, err)
	require.Equal(t, "watching", status)
	oldStatus, err := repository.NewUserMediaStatusRepository(db).GetStatus(ctx, "u-episode-version", defaultID)
	require.NoError(t, err)
	require.Equal(t, "none", oldStatus)

	// Listings still show exactly one row for the logical episode.
	mediaRepo := repository.NewMediaRepository(db)
	items, total, err := mediaRepo.ListPaged(ctx, 1, 100, repository.MediaListFilter{
		Type: "episode", AllowedLibraryIDs: []string{libID}, HideMissing: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, newDefault.id, items[0].ID)
}

// TestImport_EpisodeVersionDefaultFileDisappears verifies that when the
// default file is removed, an available sibling becomes the default and
// inherits watch state, while the logical episode stays visible.
func TestImport_EpisodeVersionDefaultFileDisappears(t *testing.T) {
	root := t.TempDir()
	writeEpisodeVersionShow(t, root, map[string]string{
		"Show A - S01E01 - 2160p.mkv": "",
		"Show A - S01E01 - 1080p.mkv": "",
	})
	db, libID, importer := importEpisodeVersionLibrary(t, root)
	ctx := context.Background()
	_, err := importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows := loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 2)
	var defaultID string
	for _, r := range rows {
		if r.isDefault == 1 {
			defaultID = r.id
		}
	}
	require.NotEmpty(t, defaultID)

	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-episode-missing", Username: "episode-missing", Password: "x", Role: "user"}))
	require.NoError(t, repository.NewMediaRepository(db).UpsertProgress(ctx, "u-episode-missing", defaultID, 30, 1800, false))

	require.NoError(t, os.Remove(filepath.Join(root, "Show A", "Season 01", "Show A - S01E01 - 2160p.mkv")))
	_, err = importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows = loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 2)
	var newDefault *episodeVersionRow
	for i := range rows {
		require.Equal(t, rows[0].groupID, rows[i].groupID)
		if rows[i].isDefault == 1 {
			newDefault = &rows[i]
		}
	}
	require.NotNil(t, newDefault)
	require.NotEqual(t, defaultID, newDefault.id)
	require.Equal(t, "1080p", newDefault.label)

	progress, err := repository.NewMediaRepository(db).GetProgress(ctx, "u-episode-missing", newDefault.id)
	require.NoError(t, err)
	require.NotNil(t, progress)
	require.Equal(t, 30, progress.Position)

	items, total, err := repository.NewMediaRepository(db).ListPaged(ctx, 1, 100, repository.MediaListFilter{
		Type: "episode", AllowedLibraryIDs: []string{libID}, HideMissing: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, newDefault.id, items[0].ID)
}

// TestImport_EpisodeVersionAddedToStandaloneTransfersState verifies
// that adding a second file to an already-imported lone episode keeps
// the logical episode's watch state on the new default row.
func TestImport_EpisodeVersionAddedToStandaloneTransfersState(t *testing.T) {
	root := t.TempDir()
	writeEpisodeVersionShow(t, root, map[string]string{
		"Show A - S01E01 - 1080p.mkv": "",
	})
	db, libID, importer := importEpisodeVersionLibrary(t, root)
	ctx := context.Background()
	_, err := importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows := loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 1)
	require.Empty(t, rows[0].groupID)
	standaloneID := rows[0].id

	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.Create(ctx, &model.User{ID: "u-standalone", Username: "standalone", Password: "x", Role: "user"}))
	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.UpsertProgress(ctx, "u-standalone", standaloneID, 55, 1800, false))
	require.NoError(t, repository.NewUserMediaStatusRepository(db).SetStatus(ctx, "u-standalone", standaloneID, "watching"))

	writeFileHelper(t, filepath.Join(root, "Show A", "Season 01", "Show A - S01E01 - 2160p.mkv"), "")
	_, err = importer.ImportLibrary(ctx, libID)
	require.NoError(t, err)

	rows = loadEpisodeVersions(t, db, libID)
	require.Len(t, rows, 2)
	var newDefault *episodeVersionRow
	for i := range rows {
		require.NotEmpty(t, rows[i].groupID)
		require.Equal(t, rows[0].groupID, rows[i].groupID)
		if rows[i].isDefault == 1 {
			newDefault = &rows[i]
		}
	}
	require.NotNil(t, newDefault)
	require.Equal(t, "2160p", newDefault.label)
	require.NotEqual(t, standaloneID, newDefault.id)

	progress, err := mediaRepo.GetProgress(ctx, "u-standalone", newDefault.id)
	require.NoError(t, err)
	require.NotNil(t, progress)
	require.Equal(t, 55, progress.Position)
	old, err := mediaRepo.GetProgress(ctx, "u-standalone", standaloneID)
	require.NoError(t, err)
	require.Nil(t, old)

	status, err := repository.NewUserMediaStatusRepository(db).GetStatus(ctx, "u-standalone", newDefault.id)
	require.NoError(t, err)
	require.Equal(t, "watching", status)
}
