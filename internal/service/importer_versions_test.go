package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fyom/fyom/internal/repository"
	"github.com/stretchr/testify/require"
)

// TestImport_MovieMultipleVersions verifies Jellyfin-style grouping:
// video files in one movie folder whose names begin with the folder
// name plus a version label become one grouped movie whose default is
// the highest-resolution version; non-matching files are ignored.
func TestImport_MovieMultipleVersions(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Movie (2024)")
	writeFileHelper(t, filepath.Join(dir, "movie.nfo"), movieNFOFixture)
	for _, name := range []string{
		"Movie (2024) - 2160p.mkv",
		"Movie (2024) - 1080p.BDRemux.mkv",
		"Movie (2024) - [720p.WEB].mkv",
		"Movie (2024).mkv",
		"Unrelated Cut.mkv",
	} {
		writeFileHelper(t, filepath.Join(dir, name), "")
	}

	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	mediaRepo := repository.NewMediaRepository(db)
	jobRepo := repository.NewImportJobRepository(db)
	importer := NewImporter(NewLocalImportFS(), "local", db, mediaRepo, jobRepo)
	ctx := context.Background()

	_, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)

	type versionRow struct {
		id        string
		filePath  string
		groupID   string
		label     string
		isDefault int
	}
	loadVersions := func() []versionRow {
		rows, err := db.Query(`SELECT id, file_path, COALESCE(version_group_id,''), version_label, version_is_default
			FROM media_items WHERE library_id = ? AND type = 'movie'`, lib.ID)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var out []versionRow
		for rows.Next() {
			var r versionRow
			require.NoError(t, rows.Scan(&r.id, &r.filePath, &r.groupID, &r.label, &r.isDefault))
			out = append(out, r)
		}
		require.NoError(t, rows.Err())
		return out
	}

	versions := loadVersions()
	// 4 version files matched; "Unrelated Cut.mkv" ignored by the prefix rule.
	require.Len(t, versions, 4)

	var defaultRow *versionRow
	for i := range versions {
		if versions[i].isDefault == 1 {
			require.Nil(t, defaultRow, "exactly one default version")
			defaultRow = &versions[i]
		}
	}
	require.NotNil(t, defaultRow)
	require.Equal(t, "2160p", defaultRow.label)
	require.Contains(t, defaultRow.filePath, "2160p")
	for _, v := range versions {
		require.Equal(t, defaultRow.id, v.groupID, "version %s group", v.filePath)
	}

	// Listings show only the default version.
	items, total, err := mediaRepo.ListPaged(ctx, 1, 100, repository.MediaListFilter{Type: "movie", AllowedLibraryIDs: []string{lib.ID}, HideMissing: true})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, defaultRow.id, items[0].ID)

	// Re-import is idempotent: same rows, same default, same group.
	_, err = importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	versions2 := loadVersions()
	require.Len(t, versions2, 4)
	for _, v := range versions2 {
		require.Equal(t, defaultRow.id, v.groupID)
		if v.isDefault == 1 {
			require.Equal(t, defaultRow.id, v.id)
		}
	}
}
