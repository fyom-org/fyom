package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/require"
)

type countingImportFS struct {
	ImportFS
	mu        sync.Mutex
	opens     map[string]int
	calls     int
	blockAt   int
	started   chan struct{}
	release   chan struct{}
	blockOnce sync.Once
}

func newCountingImportFS(base ImportFS) *countingImportFS {
	return &countingImportFS{ImportFS: base, opens: make(map[string]int)}
}

func (f *countingImportFS) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	f.mu.Lock()
	f.opens[name]++
	f.calls++
	call := f.calls
	started := f.started
	release := f.release
	f.mu.Unlock()
	if f.blockAt == call {
		f.blockOnce.Do(func() { close(started) })
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.ImportFS.Open(ctx, name)
}

func (f *countingImportFS) reset() {
	f.mu.Lock()
	f.opens = make(map[string]int)
	f.mu.Unlock()
}

func (f *countingImportFS) totalOpens() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for _, count := range f.opens {
		total += count
	}
	return total
}

func (f *countingImportFS) pathOpens(suffix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for path, count := range f.opens {
		if strings.HasSuffix(path, suffix) {
			total += count
		}
	}
	return total
}

func TestIncrementalImportSkipsUnchangedNFOReads(t *testing.T) {
	root := buildFixtureLibrary(t)
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	fs := newCountingImportFS(NewLocalImportFS())
	importer := NewImporter(fs, "local", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()

	first, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 3, first.ImportedItems)
	require.Equal(t, 3, fs.totalOpens(), "first import reads movie, show, and episode NFO once: %v", fs.opens)

	fs.reset()
	second, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 3, second.UnchangedItems)
	require.Zero(t, second.UpdatedItems)
	require.Zero(t, fs.totalOpens(), "unchanged candidates must not read NFO during another scan")

	episodeNFO := filepath.Join(root, "Show (2022)", "Season 01", "S1E1.nfo")
	future := time.Now().Add(2 * time.Second)
	require.NoError(t, os.Chtimes(episodeNFO, future, future))
	fs.reset()
	third, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 1, third.UpdatedItems)
	require.Equal(t, 2, third.UnchangedItems)
	require.Equal(t, 1, fs.totalOpens())
	require.Equal(t, 1, fs.pathOpens("S1E1.nfo"))
}

func TestIncrementalImportAsyncSkipsUnchangedNFOReads(t *testing.T) {
	root := t.TempDir()
	writeEpisodeVersionShow(t, root, map[string]string{"S01E01.mkv": ""})
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	jobRepo := repository.NewImportJobRepository(db)
	fs := newCountingImportFS(NewLocalImportFS())
	importer := NewImporter(fs, "local", db, repository.NewMediaRepository(db), jobRepo)
	importer.SetLibraryID(lib.ID)
	ctx := context.Background()

	job1, err := importer.ImportRequest(ctx, root)
	require.NoError(t, err)
	waitForJob(t, jobRepo, job1.ID)
	finished1, err := jobRepo.Get(ctx, job1.ID)
	require.NoError(t, err)
	require.Equal(t, "done", finished1.Status)

	fs.reset()
	job2, err := importer.ImportRequest(ctx, root)
	require.NoError(t, err)
	waitForJob(t, jobRepo, job2.ID)
	finished2, err := jobRepo.Get(ctx, job2.ID)
	require.NoError(t, err)
	require.Equal(t, "done", finished2.Status)
	require.Zero(t, finished2.UpdatedItems)
	require.Zero(t, fs.totalOpens())
}

func TestIncrementalImportLeavesVersionGroupsOnFullReconcile(t *testing.T) {
	root := t.TempDir()
	movieDir := filepath.Join(root, "Movie (2024)")
	writeFileHelper(t, filepath.Join(movieDir, "movie.nfo"), movieNFOFixture)
	writeFileHelper(t, filepath.Join(movieDir, "Movie (2024) - 2160p.mkv"), "")
	writeFileHelper(t, filepath.Join(movieDir, "Movie (2024) - 1080p.mkv"), "")
	writeEpisodeVersionShow(t, root, map[string]string{
		"Show A - S01E01 - 2160p.mkv": "",
		"Show A - S01E01 - 1080p.mkv": "",
		"Show A - S01E02.mkv":         "",
	})

	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	importer := NewImporter(NewLocalImportFS(), "local", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()
	_, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)

	second, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 2, second.UpdatedItems, "movie and episode version groups still reconcile")
	require.Equal(t, 2, second.UnchangedItems, "show and standalone episode use the fast path")
}

func TestIncrementalImportDetectsConventionalArtworkChanges(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Movie (2020)")
	writeFileHelper(t, filepath.Join(dir, "movie.nfo"), movieNFOFixture)
	writeFileHelper(t, filepath.Join(dir, "movie.mkv"), "")
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	importer := NewImporter(NewLocalImportFS(), "local", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()

	_, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	second, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 1, second.UnchangedItems)

	writeFileHelper(t, filepath.Join(dir, "poster.jpg"), "poster")
	third, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 1, third.UpdatedItems)
	fourth, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 1, fourth.UnchangedItems)
}

func TestIncrementalImportPreservesInvalidStandardNFOFallback(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Movie (2020)")
	writeFileHelper(t, filepath.Join(dir, "movie.nfo"), "<not-xml")
	writeFileHelper(t, filepath.Join(dir, "Other.nfo"), movieNFOFixture)
	writeFileHelper(t, filepath.Join(dir, "movie.mkv"), "")
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	repo := repository.NewMediaRepository(db)
	importer := NewImporter(NewLocalImportFS(), "local", db, repo, repository.NewImportJobRepository(db))
	ctx := context.Background()

	_, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	items, err := repo.ListByLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "Movie A", items[0].Title)
	require.Equal(t, filepath.Join(dir, "Other.nfo"), items[0].NFOPath)

	second, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 1, second.UnchangedItems)
}

func TestImportCommitsBatchesBeforeWholeScanFinishes(t *testing.T) {
	root := t.TempDir()
	for i := range 9 {
		dir := filepath.Join(root, fmt.Sprintf("Movie %02d", i))
		writeFileHelper(t, filepath.Join(dir, "movie.nfo"), movieNFOFixture)
		writeFileHelper(t, filepath.Join(dir, "movie.mkv"), "")
	}
	fs := newCountingImportFS(NewLocalImportFS())
	fs.blockAt = 9
	fs.started = make(chan struct{})
	fs.release = make(chan struct{})
	var unblockOnce sync.Once
	unblock := func() { unblockOnce.Do(func() { close(fs.release) }) }
	t.Cleanup(unblock)

	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)
	jobRepo := repository.NewImportJobRepository(db)
	mediaRepo := repository.NewMediaRepository(db)
	importer := NewImporter(fs, "local", db, mediaRepo, jobRepo)
	importer.SetLibraryID(lib.ID)
	job, err := importer.ImportRequest(context.Background(), root)
	require.NoError(t, err)

	select {
	case <-fs.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the ninth NFO was not reached")
	}
	visibleTotal := 0
	for range 100 {
		_, visibleTotal, err = mediaRepo.ListPaged(context.Background(), 1, 100, repository.MediaListFilter{
			AllowedLibraryIDs: []string{lib.ID}, HideMissing: true,
		})
		require.NoError(t, err)
		if visibleTotal == 8 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	require.Equal(t, 8, visibleTotal, "the first committed batch is visible while the ninth NFO is blocked")
	running, err := jobRepo.Get(context.Background(), job.ID)
	require.NoError(t, err)
	require.Equal(t, "running", running.Status)

	unblock()
	waitForJob(t, jobRepo, job.ID)
	finished, err := jobRepo.Get(context.Background(), job.ID)
	require.NoError(t, err)
	require.Equal(t, "done", finished.Status)
	_, visibleTotal, err = mediaRepo.ListPaged(context.Background(), 1, 100, repository.MediaListFilter{
		AllowedLibraryIDs: []string{lib.ID}, HideMissing: true,
	})
	require.NoError(t, err)
	require.Equal(t, 9, visibleTotal)
}

func TestIncrementalImportS3SkipsUnchangedNFODownloads(t *testing.T) {
	modTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	objects := map[string]string{
		"Movie (2020)/movie.nfo":        movieNFOFixture,
		"Movie (2020)/Movie (2020).mkv": "video",
		"Show A/tvshow.nfo":             showNFOFixture,
		"Show A/Season 01/S01E01.mkv":   "video",
		"Show A/Season 01/S01E01.nfo":   episodeNFOFixture,
	}
	index := make(map[string]s3ObjectMeta, len(objects))
	for key, body := range objects {
		index[key] = s3ObjectMeta{modTime: modTime, size: int64(len(body)), etag: `"v1"`}
	}

	var mu sync.Mutex
	downloads := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/bucket/")
		body, ok := objects[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		downloads[key]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(server.URL),
		Region:       "us-east-1",
		UsePathStyle: true,
		Credentials: aws.NewCredentialsCache(
			credentials.NewStaticCredentialsProvider("test", "test", ""),
		),
	})
	fs := &S3ImportFS{
		client: client, bucket: "bucket", index: index,
		children: buildS3ChildrenIndex(index, ""), loaded: true,
	}
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, "")
	importer := NewImporter(fs, "s3-test", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()

	first, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 3, first.ImportedItems)

	mu.Lock()
	downloads = make(map[string]int)
	mu.Unlock()
	second, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 3, second.UnchangedItems)
	mu.Lock()
	require.Empty(t, downloads, "unchanged S3 candidates must not download NFO")
	downloads = make(map[string]int)
	mu.Unlock()

	changedKey := "Show A/Season 01/S01E01.nfo"
	meta := index[changedKey]
	meta.etag = `"v2"`
	index[changedKey] = meta
	third, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, 1, third.UpdatedItems)
	require.Equal(t, 2, third.UnchangedItems)
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, map[string]int{changedKey: 1}, downloads, fmt.Sprintf("only the changed S3 NFO should download: %v", downloads))
}
