package desktopui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type libraryPageAPI struct {
	*fakeAPI
	mu             sync.Mutex
	items          []client.MediaItem
	statusItems    []client.MediaItem
	libraries      []client.Library
	total          int
	libraryCalls   int
	librariesCalls int
	statusCalls    int
	lastStatus     string
	lastLibrary    string
	lastStatusPage int
	lastQuery      string
	block          chan struct{}
}

func (f *libraryPageAPI) libraryCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.libraryCalls
}

func (f *libraryPageAPI) statusCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statusCalls
}

func (f *libraryPageAPI) librariesCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.librariesCalls
}

func (f *libraryPageAPI) status() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastStatus
}

func (f *libraryPageAPI) query() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastQuery
}

func (f *libraryPageAPI) Libraries(context.Context) ([]client.Library, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.librariesCalls++
	return f.libraries, nil
}

func paginateMedia(items []client.MediaItem, page, pageSize int) []client.MediaItem {
	if pageSize <= 0 {
		pageSize = libraryPageSize
	}
	if page < 1 {
		page = 1
	}
	start := (page - 1) * pageSize
	if start >= len(items) {
		return nil
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end]
}

func (f *libraryPageAPI) ListByStatus(_ context.Context, status string, page, _ int, libraryID string) (*client.MediaList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statusCalls++
	f.lastStatus = status
	f.lastStatusPage = page
	f.lastLibrary = libraryID
	return &client.MediaList{Items: paginateMedia(f.statusItems, page, libraryPageSize), Total: len(f.statusItems), Page: page, PageSize: libraryPageSize}, nil
}

func (f *libraryPageAPI) ListMedia(_ context.Context, p client.ListParams) (*client.MediaList, error) {
	f.mu.Lock()
	f.lastLibrary = p.LibraryID
	f.lastQuery = p.Query
	items := f.items
	total := f.total
	block := f.block
	// Dashboard's recently-added row also uses ListMedia, with a
	// different page size. Count only the library page's requests.
	count := p.PageSize == libraryPageSize
	if count {
		f.libraryCalls++
		items = paginateMedia(items, p.Page, p.PageSize)
	}
	f.mu.Unlock()
	if count && block != nil {
		<-block
	}
	page := p.Page
	if page < 1 {
		page = 1
	}
	return &client.MediaList{Items: items, Total: total, Page: page, PageSize: p.PageSize}, nil
}

func TestStatusColorsMatchSharedWebPalette(t *testing.T) {
	for _, tc := range []struct {
		status string
		hex    string
	}{
		{"watching", "#6c63ff"},
		{"want_to_watch", "#2196f3"},
		{"watched", "#4caf50"},
		{"dropped", "#ff6b6b"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			bg, fg := statusColors(tc.status)
			want := s.Hex(tc.hex)
			if bg.R != want.R || bg.G != want.G || bg.B != want.B {
				t.Errorf("background = %#v, want %s", bg, tc.hex)
			}
			if fg.R != 0 || fg.G != 0 || fg.B != 0 {
				t.Errorf("foreground = %#v, want dark text", fg)
			}
		})
	}
}

// libraryCardAndLabels resolves a library card and the given labels in
// one accessibility snapshot. The library grid has the accessible label
// "library", which distinguishes it from the dashboard grids that remain
// mounted during a route transition. Using one snapshot also prevents
// mixing card bounds from one frame with labels from another.
//
// The public AccessInfo has no parent links. AccessAll returns the tree
// in reading order, so a list item's descendants are the nodes between it
// and the next list item or list. UnclippedBounds keeps the layout box of
// nodes scrolled outside the viewport; Bounds would be empty for those.
func libraryCardAndLabels(tt *ui.Tester, title string, labels ...string) (ui.Rect, []ui.Rect, bool) {
	all := tt.AccessAll()
	inside := func(r, outer ui.Rect) bool {
		return r.X >= outer.X && r.X+r.W <= outer.X+outer.W &&
			r.Y >= outer.Y && r.Y+r.H <= outer.Y+outer.H
	}
	for i, a := range all {
		if a.Role != ui.RoleList || a.Name != "library" {
			continue
		}
		for j := i + 1; j < len(all); j++ {
			item := all[j]
			if item.Role == ui.RoleList {
				break
			}
			if item.Role != ui.RoleListItem || item.Name != title {
				continue
			}
			card := item.UnclippedBounds
			end := j + 1
			for end < len(all) && all[end].Role != ui.RoleList && all[end].Role != ui.RoleListItem {
				end++
			}
			found := make([]ui.Rect, 0, len(labels))
			for _, label := range labels {
				for _, n := range all[j+1 : end] {
					if n.Name == label && inside(n.UnclippedBounds, card) {
						found = append(found, n.UnclippedBounds)
						break
					}
				}
			}
			if len(found) == len(labels) {
				return card, found, true
			}
		}
	}
	return ui.Rect{}, nil, false
}

func waitForCardParts(t *testing.T, tt *ui.Tester, cardText, statusText, metaText string) (ui.Rect, ui.Rect, ui.Rect) {
	t.Helper()
	var card ui.Rect
	for range 200 {
		var labels []ui.Rect
		var ok bool
		card, labels, ok = libraryCardAndLabels(tt, cardText, statusText, metaText)
		if ok {
			return card, labels[0], labels[1]
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("library card %q with labels %q/%q not found; texts=%q",
		cardText, statusText, metaText, tt.Texts())
	return ui.Rect{}, ui.Rect{}, ui.Rect{}
}

func TestLibraryGridCardsAndStatusBadge(t *testing.T) {
	fake := &libraryPageAPI{
		fakeAPI: &fakeAPI{},
		items: []client.MediaItem{
			{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024), PosterURL: new("/p1"), UserStatus: "watching"},
			{ID: "m2", Type: "show", Title: "Series Two", Year: new(2023), PosterURL: new("/p2"), UserStatus: "want_to_watch"},
		},
		total: 2,
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film One")
	waitForText(t, tt, "Watching")
	waitForText(t, tt, "Want to watch")
	waitForText(t, tt, "2024 · Movie")
}

func TestLibraryGridCellHeightFitsContent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		width   float32
		density string
	}{
		{"desktop comfortable", 1000, libraryDensityComfortable},
		{"desktop compact", 1000, libraryDensityCompact},
		{"phone comfortable", 390, libraryDensityComfortable},
		{"phone compact", 390, libraryDensityCompact},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &libraryPageAPI{
				fakeAPI: &fakeAPI{},
				items: []client.MediaItem{
					{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024), PosterURL: new("/p1"), UserStatus: "watching"},
					{ID: "m2", Type: "movie", Title: "Film Two", Year: new(2023), PosterURL: new("/p2")},
				},
				total: 2,
			}
			app := NewApp(fake, &MemoryTokenStore{})
			app.SetPreferencesStore(&MemoryPreferencesStore{
				Prefs: LibraryPreferences{LibraryDensity: tc.density},
			})
			tt := ui.NewTester(app.View, tc.width, 900)
			t.Cleanup(tt.Close)
			loginAs(t, tt, "alice", "secret")
			app.router.Push("/library")
			waitForText(t, tt, "2 items")
			card, status, meta := waitForCardParts(t, tt, "Film One", "Watching", "2024 · Movie")

			if status.Y+status.H > card.Y+card.H {
				t.Errorf("status badge %v exceeds card %v", status, card)
			}
			if status.X < card.X || status.X+status.W > card.X+card.W {
				t.Errorf("status badge %v exceeds card width %v", status, card)
			}
			if status.Y < meta.Y+meta.H {
				t.Errorf("status badge %v overlaps metadata %v", status, meta)
			}
		})
	}
}

func TestLibraryCompactCardKeepsStatusPill(t *testing.T) {
	for _, tc := range []struct {
		name    string
		width   float32
		density string
	}{
		{"desktop compact", 1000, libraryDensityCompact},
		{"phone compact", 390, libraryDensityCompact},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := NewApp(&libraryPageAPI{
				fakeAPI: &fakeAPI{},
				items: []client.MediaItem{
					{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024), UserStatus: "want_to_watch"},
				},
				total: 1,
			}, &MemoryTokenStore{})
			app.SetPreferencesStore(&MemoryPreferencesStore{
				Prefs: LibraryPreferences{LibraryDensity: tc.density},
			})
			tt := ui.NewTester(app.View, tc.width, 900)
			t.Cleanup(tt.Close)
			loginAs(t, tt, "alice", "secret")
			app.router.Push("/library")
			waitForText(t, tt, "1 items")
			card, status, _ := waitForCardParts(t, tt, "Film One", "Want to watch", "2024 · Movie")
			if status.X < card.X || status.X+status.W > card.X+card.W {
				t.Errorf("status badge %v exceeds card width %v", status, card)
			}
		})
	}
}

func TestLibraryLocalizedStatusPillsFitCompactPhone(t *testing.T) {
	cases := []struct {
		locale   string
		statuses []string
		labels   []string
	}{
		{"en", []string{"watching", "want_to_watch", "watched", "dropped"}, []string{"Watching", "Want to watch", "Watched", "Dropped"}},
		{"zh", []string{"watching", "want_to_watch", "watched", "dropped"}, []string{"在看", "想看", "看过", "弃剧"}},
		{"ja", []string{"watching", "want_to_watch", "watched", "dropped"}, []string{"視聴中", "視聴したい", "視聴済み", "中止"}},
	}
	for _, tc := range cases {
		t.Run(tc.locale, func(t *testing.T) {
			items := make([]client.MediaItem, 0, len(tc.statuses))
			for i, status := range tc.statuses {
				items = append(items, client.MediaItem{
					ID: "m" + string(rune('1'+i)), Type: "movie",
					Title: "Film " + string(rune('A'+i)), Year: new(2024), UserStatus: status,
				})
			}
			app := NewApp(&libraryPageAPI{fakeAPI: &fakeAPI{}, items: items, total: len(items)}, &MemoryTokenStore{})
			app.SetPreferencesStore(&MemoryPreferencesStore{
				Prefs: LibraryPreferences{LibraryDensity: libraryDensityCompact},
			})
			tt := ui.NewTester(app.View, 390, 844)
			t.Cleanup(tt.Close)
			loginAs(t, tt, "alice", "secret")
			app.locale.Set(tc.locale)
			app.router.Push("/library")

			// The grid re-renders while pages and locale changes settle.
			// Resolve each title/status pair in the same frame so a status
			// label is never paired with a stale or unrelated card.
			var lastErr string
			for range 200 {
				missing := ""
				for i, label := range tc.labels {
					_, _, ok := libraryCardAndLabels(tt, "Film "+string(rune('A'+i)), label)
					if !ok {
						missing = "card/status for " + label
						break
					}
				}
				if missing == "" {
					return
				}
				lastErr = missing
				tt.Frame()
				time.Sleep(2 * time.Millisecond)
			}
			t.Fatalf("%s not found; texts=%q", lastErr, tt.Texts())
		})
	}
}

func TestLibraryRefreshesDuringAndAfterImport(t *testing.T) {
	fake := &fakeAPI{
		items: []client.MediaItem{{ID: "m1", Type: "movie", Title: "Initial Film"}},
		activeJobs: []client.ImportJob{
			{ID: "job1", LibraryID: "lib1", Status: "running"},
		},
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Initial Film")

	fake.appendItem(client.MediaItem{ID: "m2", Type: "movie", Title: "Imported Film"})
	tt.Advance(libraryImportPollInterval)
	waitFor(t, tt, "first active import poll", func() bool { return fake.activeImportPolls() >= 1 })
	waitForText(t, tt, "Imported Film")

	fake.setActiveJobs(nil)
	fake.appendItem(client.MediaItem{ID: "m3", Type: "movie", Title: "Final Film"})
	tt.Advance(libraryImportPollInterval)
	waitFor(t, tt, "final active import poll", func() bool { return fake.activeImportPolls() >= 2 })
	waitForText(t, tt, "Final Film")
}

func TestLibraryLoadingClearsAfterInitialRequest(t *testing.T) {
	fake := &libraryPageAPI{
		fakeAPI: &fakeAPI{},
		items:   []client.MediaItem{{ID: "m1", Type: "movie", Title: "Loaded Film"}},
		total:   1,
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Loaded Film")
	// Cross the initial query watcher's debounce window, then wait for
	// every scheduled reload to finish instead of assuming a fixed number
	// of frames gives the API goroutines enough time to post their results.
	tt.Advance(350 * time.Millisecond)
	waitFor(t, tt, "library loading to clear", func() bool {
		return !tt.HasText("Loading…")
	})
	waitForText(t, tt, "Loaded Film")
}

func TestLibraryFilterReloadCoalescesWhileBusy(t *testing.T) {
	block := make(chan struct{})
	fake := &libraryPageAPI{
		fakeAPI: &fakeAPI{},
		items:   []client.MediaItem{{ID: "m1", Type: "movie", Title: "Film One"}},
		total:   1,
		block:   block,
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	// Wait for the page to mount and the first request to block.
	waitFor(t, tt, "first library request", func() bool { return fake.libraryCallCount() >= 1 })
	// Type twice inside the 350ms debounce window while the first request
	// is still in flight; the debounce must leave one pending reload.
	if err := tt.Focus("Search"); err == nil {
		tt.Type("one")
		tt.Type(" two")
	}
	for range 40 {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	close(block)
	waitFor(t, tt, "coalesced reload", func() bool { return fake.libraryCallCount() >= 2 })
	for range 30 {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if fake.libraryCallCount() != 2 {
		t.Errorf("library calls = %d, want 2 (initial + one coalesced reload)", fake.libraryCallCount())
	}
}

func TestLibraryStatusFilterUsesByStatus(t *testing.T) {
	fake := &libraryPageAPI{
		fakeAPI:     &fakeAPI{},
		items:       []client.MediaItem{{ID: "m1", Type: "movie", Title: "Film One"}},
		statusItems: []client.MediaItem{{ID: "m1", Type: "movie", Title: "Watching Film", UserStatus: "watching"}},
		total:       1,
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film One")
	waitForText(t, tt, "Status")

	clickWithScroll(t, tt, "Status")
	waitForText(t, tt, "Watching")
	if err := tt.Click("Watching"); err != nil {
		t.Fatalf("choose status: %v", err)
	}
	waitFor(t, tt, "status request", func() bool { return fake.statusCallCount() >= 1 })
	if fake.status() != "watching" {
		t.Errorf("status = %q, want watching", fake.status())
	}
	waitForText(t, tt, "Watching Film")
}

func TestLibrarySelectorShownOnlyWithMultipleLibraries(t *testing.T) {
	for _, tc := range []struct {
		name string
		libs []client.Library
		want bool
	}{
		{"single", []client.Library{{ID: "l1", Name: "Movies"}}, false},
		{"multiple", []client.Library{{ID: "l1", Name: "Movies"}, {ID: "l2", Name: "Shows"}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &libraryPageAPI{
				fakeAPI:   &fakeAPI{},
				items:     []client.MediaItem{{ID: "m1", Type: "movie", Title: "Film One"}},
				total:     1,
				libraries: tc.libs,
			}
			app := NewApp(fake, &MemoryTokenStore{})
			tt := ui.NewTester(app.View, 1000, 760)
			t.Cleanup(tt.Close)
			loginAs(t, tt, "alice", "secret")
			app.router.Push("/library")
			waitForText(t, tt, "1 items")
			waitFor(t, tt, "library metadata", func() bool {
				_, visible := tt.Find("All libraries")
				return fake.librariesCallCount() >= 1 && visible == tc.want
			})
			_, hasAllLibraries := tt.Find("All libraries")
			if hasAllLibraries != tc.want {
				t.Fatalf("library selector presence = %v, want %v; texts=%q", hasAllLibraries, tc.want, tt.Texts())
			}
		})
	}
}

func TestLibraryDensitySwitchUpdatesAndPersists(t *testing.T) {
	store := &MemoryPreferencesStore{}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Library density")
	settle(tt, 30)

	if app.LibraryDensity() != libraryDensityComfortable {
		t.Fatalf("default density = %q, want comfortable", app.LibraryDensity())
	}
	if !tt.Checked("Comfortable") {
		t.Fatalf("comfortable is not selected; texts=%q", tt.Texts())
	}

	clickWithScroll(t, tt, "Compact")
	waitFor(t, tt, "compact density", func() bool { return app.LibraryDensity() == libraryDensityCompact })
	if !tt.Checked("Compact") {
		t.Fatalf("compact is not selected; texts=%q", tt.Texts())
	}
	if store.Load().LibraryDensity != libraryDensityCompact {
		t.Fatalf("saved density = %q, want compact", store.Load().LibraryDensity)
	}
}

func TestLibraryViewSwitchUpdatesAndPersists(t *testing.T) {
	store := &MemoryPreferencesStore{}
	fake := &libraryPageAPI{
		fakeAPI: &fakeAPI{},
		items:   []client.MediaItem{{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024)}},
		total:   1,
	}
	app := NewApp(fake, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Library view")
	settle(tt, 30)

	if app.LibraryView() != libraryViewGrid {
		t.Fatalf("default view = %q, want grid", app.LibraryView())
	}
	if !tt.Checked("Grid") {
		t.Fatalf("grid is not selected; texts=%q", tt.Texts())
	}

	clickWithScroll(t, tt, "List")
	waitFor(t, tt, "list view", func() bool { return app.LibraryView() == libraryViewList })
	if !tt.Checked("List") {
		t.Fatalf("list is not selected; texts=%q", tt.Texts())
	}
	if store.Load().LibraryView != libraryViewList {
		t.Fatalf("saved view = %q, want list", store.Load().LibraryView)
	}

	app.router.Push("/library")
	waitFor(t, tt, "library request", func() bool { return fake.libraryCallCount() >= 1 })
	waitForText(t, tt, "Film One")
}

func TestLibraryViewRestoredFromPreferences(t *testing.T) {
	store := &MemoryPreferencesStore{Prefs: LibraryPreferences{LibraryView: libraryViewList}}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "List")
	if !tt.Checked("List") {
		t.Fatalf("restored list view is not selected; texts=%q", tt.Texts())
	}
}

func TestLibraryDensityRestoredFromPreferences(t *testing.T) {
	store := &MemoryPreferencesStore{Prefs: LibraryPreferences{LibraryDensity: libraryDensityCompact}}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Compact")
	if !tt.Checked("Compact") {
		t.Fatalf("restored compact density is not selected; texts=%q", tt.Texts())
	}
}

// waitForStableLibraryCalls waits until catalog reloads, including the
// 350ms search debounce, have stopped changing the request count.
func waitForStableLibraryCalls(t *testing.T, tt *ui.Tester, fake *libraryPageAPI) {
	t.Helper()
	last := -1
	stableSince := time.Now()
	for i := 0; i != 1000; i++ {
		n := fake.libraryCallCount()
		if n != last {
			last = n
			stableSince = time.Now()
		} else if n > 0 && time.Since(stableSince) >= 450*time.Millisecond {
			return
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for catalog requests to settle; calls=%d texts=%q", fake.libraryCallCount(), tt.Texts())
}

func TestLibraryStatusModeHidesCatalogControlsAndClearsSearch(t *testing.T) {
	fake := &libraryPageAPI{
		fakeAPI:     &fakeAPI{},
		items:       []client.MediaItem{{ID: "m1", Type: "movie", Title: "Film One"}},
		statusItems: []client.MediaItem{{ID: "m1", Type: "movie", Title: "Watching Film", UserStatus: "watching"}},
		total:       1,
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film One")
	waitForStableLibraryCalls(t, tt, fake)

	if !tt.HasText("Search") || !tt.HasText("Type") || !tt.HasText("Genre") || !tt.HasText("Sort") {
		t.Fatalf("catalog controls missing before status filter; texts=%q", tt.Texts())
	}

	// Put the catalog into a filtered state, then switch to status mode.
	if err := tt.Focus("Search"); err != nil {
		t.Fatalf("focus search: %v; texts=%q", err, tt.Texts())
	}
	catalogCallsBeforeSearch := fake.libraryCallCount()
	tt.Type("Film")
	waitFor(t, tt, "filtered catalog request", func() bool {
		return fake.libraryCallCount() > catalogCallsBeforeSearch && fake.query() == "Film"
	})
	waitForStableLibraryCalls(t, tt, fake)
	catalogCallsBeforeStatus := fake.libraryCallCount()
	clickWithScroll(t, tt, "Status")
	waitForText(t, tt, "Watching")
	if err := tt.Click("Watching"); err != nil {
		t.Fatalf("choose status: %v", err)
	}
	waitFor(t, tt, "status request", func() bool {
		return fake.statusCallCount() >= 1 && fake.libraryCallCount() == catalogCallsBeforeStatus
	})
	waitForText(t, tt, "Watching Film")
	settle(tt, 20)

	if tt.HasText("Search") || tt.HasText("Type") || tt.HasText("Genre") || tt.HasText("Sort") {
		t.Errorf("catalog controls still visible in status mode; texts=%q", tt.Texts())
	}
	if fake.status() != "watching" {
		t.Errorf("status = %q, want watching", fake.status())
	}

	// Returning to the catalog must not restore the now-hidden query.
	clickWithScroll(t, tt, "Status")
	waitForText(t, tt, "All")
	if err := tt.Click("All"); err != nil {
		t.Fatalf("clear status: %v; texts=%q", err, tt.Texts())
	}
	waitFor(t, tt, "catalog request after status", func() bool {
		return fake.libraryCallCount() > catalogCallsBeforeStatus
	})
	settle(tt, 20)
	if fake.query() != "" {
		t.Errorf("catalog query after status = %q, want cleared", fake.query())
	}
}

func TestLibraryGridCompactUsesMoreColumnsAndKeepsStatus(t *testing.T) {
	newApp := func() (*App, *libraryPageAPI) {
		fake := &libraryPageAPI{
			fakeAPI: &fakeAPI{},
			items: []client.MediaItem{
				{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024), UserStatus: "watching"},
				{ID: "m2", Type: "movie", Title: "Film Two", Year: new(2023)},
				{ID: "m3", Type: "movie", Title: "Film Three", Year: new(2022)},
				{ID: "m4", Type: "movie", Title: "Film Four", Year: new(2021)},
				{ID: "m5", Type: "movie", Title: "Film Five", Year: new(2020)},
				{ID: "m6", Type: "movie", Title: "Film Six", Year: new(2019)},
				{ID: "m7", Type: "movie", Title: "Film Seven", Year: new(2018)},
				{ID: "m8", Type: "movie", Title: "Film Eight", Year: new(2017)},
			},
			total: 8,
		}
		return NewApp(fake, &MemoryTokenStore{}), fake
	}
	visibleCards := func(tt *ui.Tester) int {
		n := 0
		for _, label := range []string{
			"Film One", "Film Two", "Film Three", "Film Four",
			"Film Five", "Film Six", "Film Seven", "Film Eight",
		} {
			if _, ok := tt.Find(label); ok {
				n++
			}
		}
		return n
	}

	comfortable, comfortableAPI := newApp()
	ttComfortable := ui.NewTester(comfortable.View, 1000, 760)
	loginAs(t, ttComfortable, "alice", "secret")
	comfortable.router.Push("/library")
	waitFor(t, ttComfortable, "comfortable library request", func() bool { return comfortableAPI.libraryCallCount() >= 1 })
	waitForText(t, ttComfortable, "8 items")
	settle(ttComfortable, 30)
	comfortableCards := visibleCards(ttComfortable)

	compact, compactAPI := newApp()
	compact.SetPreferencesStore(&MemoryPreferencesStore{
		Prefs: LibraryPreferences{LibraryDensity: libraryDensityCompact},
	})
	ttCompact := ui.NewTester(compact.View, 1000, 760)
	loginAs(t, ttCompact, "alice", "secret")
	compact.router.Push("/library")
	waitFor(t, ttCompact, "compact library request", func() bool { return compactAPI.libraryCallCount() >= 1 })
	waitForText(t, ttCompact, "8 items")
	waitForText(t, ttCompact, "Watching")
	settle(ttCompact, 30)
	compactCards := visibleCards(ttCompact)
	if compactCards < comfortableCards {
		t.Errorf("compact cards = %d, comfortable cards = %d; compact should not show fewer", compactCards, comfortableCards)
	}
	comfortableFifth, ok := ttComfortable.Find("Film Five")
	if !ok {
		t.Fatalf("comfortable fifth card not found; texts=%q", ttComfortable.Texts())
	}
	compactFifth, ok := ttCompact.Find("Film Five")
	if !ok {
		t.Fatalf("compact fifth card not found; texts=%q", ttCompact.Texts())
	}
	if compactFifth.Y >= comfortableFifth.Y {
		t.Errorf("compact fifth card y=%v, comfortable y=%v; compact should fit more columns", compactFifth.Y, comfortableFifth.Y)
	}
	if !ttCompact.HasText("2024 · Movie") {
		t.Errorf("compact card lost metadata; texts=%q", ttCompact.Texts())
	}
	if !ttCompact.HasText("Watching") {
		t.Errorf("compact card lost status badge; texts=%q", ttCompact.Texts())
	}
}

func libraryItemVisible(tt *ui.Tester, title string) bool {
	r, ok := tt.Find(title)
	return ok && r.H > 0 && r.W > 0
}

func TestLibraryScrollHidesAndRestoresChrome(t *testing.T) {
	items := make([]client.MediaItem, 80)
	for i := range items {
		items[i] = client.MediaItem{
			ID:    fmt.Sprintf("m%02d", i+1),
			Type:  "movie",
			Title: fmt.Sprintf("Film %02d", i+1),
			Year:  new(2020),
		}
	}
	fake := &libraryPageAPI{fakeAPI: &fakeAPI{}, items: items, total: len(items)}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 700)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film 01")
	waitForText(t, tt, "Search")
	waitForText(t, tt, "80 items")
	waitFor(t, tt, "library loading finished", func() bool {
		return !tt.HasText("Loading…")
	})
	settle(tt, 4)
	grid := libraryGrid(t, tt)
	shownY, shownH := grid.Y, grid.H
	center := ui.Point{X: grid.X + grid.W/2, Y: grid.Y + grid.H/2}
	tt.Scroll(center, 0, 480)
	if tt.HasText("Search") || tt.HasText("80 items") {
		t.Fatalf("library chrome stayed visible after scrolling down; texts=%q", tt.Texts())
	}
	tt.Advance(64 * time.Millisecond)
	mid := libraryGrid(t, tt)
	if mid.Y >= shownY-1 || mid.H <= shownH+1 {
		t.Fatalf("hiding chrome did not start growing the poster wall; shown y=%v h=%v, mid y=%v h=%v", shownY, shownH, mid.Y, mid.H)
	}
	tt.Advance(libraryChromeMotionDuration)
	hidden := libraryGrid(t, tt)
	if hidden.Y >= mid.Y-1 || hidden.H <= mid.H+1 {
		t.Fatalf("hiding chrome jumped instead of collapsing; mid y=%v h=%v, hidden y=%v h=%v", mid.Y, mid.H, hidden.Y, hidden.H)
	}

	tt.Scroll(center, 0, -480)
	if !tt.HasText("Search") || !tt.HasText("80 items") {
		t.Fatalf("library chrome did not return after scrolling up; texts=%q", tt.Texts())
	}
	tt.Advance(64 * time.Millisecond)
	restoring := libraryGrid(t, tt)
	if restoring.Y <= hidden.Y+1 || restoring.H >= hidden.H-1 {
		t.Fatalf("showing chrome did not start shrinking the poster wall; hidden y=%v h=%v, restoring y=%v h=%v", hidden.Y, hidden.H, restoring.Y, restoring.H)
	}
	tt.Advance(libraryChromeMotionDuration)
	restored := libraryGrid(t, tt)
	if restored.Y <= restoring.Y+1 || restored.H >= restoring.H-1 {
		t.Fatalf("showing chrome jumped instead of growing back; restoring y=%v h=%v, restored y=%v h=%v", restoring.Y, restoring.H, restored.Y, restored.H)
	}
	if restored.Y < shownY-2 || restored.Y > shownY+2 {
		t.Fatalf("poster wall did not return to its original place; shown y=%v, restored y=%v", shownY, restored.Y)
	}
}

func libraryGrid(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	r, ok := tt.Find("library")
	if !ok {
		t.Fatalf("library grid not found; texts=%q", tt.Texts())
	}
	return r
}

func TestLibraryLoadMoreShowsOneLoading(t *testing.T) {
	items := make([]client.MediaItem, 80)
	for i := range items {
		items[i] = client.MediaItem{
			ID:    fmt.Sprintf("m%02d", i+1),
			Type:  "movie",
			Title: fmt.Sprintf("Film %02d", i+1),
			Year:  new(2020),
		}
	}
	fake := &libraryPageAPI{fakeAPI: &fakeAPI{}, items: items, total: len(items)}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 700)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film 01")
	waitFor(t, tt, "library loading finished", func() bool {
		return !tt.HasText("Loading…")
	})

	block := make(chan struct{})
	fake.mu.Lock()
	fake.block = block
	fake.mu.Unlock()

	clickWithScroll(t, tt, "Load more")
	waitFor(t, tt, "second library page", func() bool { return fake.libraryCallCount() >= 2 })
	waitForText(t, tt, "Loading…")
	n := 0
	for _, text := range tt.Texts() {
		if strings.Contains(text, "Loading…") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("load more showed %d Loading texts, want 1; texts=%q", n, tt.Texts())
	}
	close(block)
	waitFor(t, tt, "load more finished", func() bool { return !tt.HasText("Loading…") })
}

func TestLibraryLoadMoreDoesNotDimPosterWall(t *testing.T) {
	items := make([]client.MediaItem, 80)
	for i := range items {
		items[i] = client.MediaItem{
			ID:    fmt.Sprintf("m%02d", i+1),
			Type:  "movie",
			Title: fmt.Sprintf("Film %02d", i+1),
			Year:  new(2020),
		}
	}
	fake := &libraryPageAPI{fakeAPI: &fakeAPI{}, items: items, total: len(items)}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 700)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film 01")
	waitFor(t, tt, "library loading finished", func() bool { return !tt.HasText("Loading…") })
	settle(tt, 8)

	grid, ok := tt.AccessByRole(ui.RoleList, "library")
	if !ok {
		t.Fatalf("library grid not found; texts=%q", tt.Texts())
	}
	center := ui.Point{X: grid.Bounds.X + grid.Bounds.W/2, Y: grid.Bounds.Y + grid.Bounds.H/2}
	for range 24 {
		if libraryItemVisible(tt, "Load more") {
			break
		}
		tt.Scroll(center, 0, 480)
		settle(tt, 2)
	}
	if !libraryItemVisible(tt, "Load more") {
		t.Fatalf("could not scroll Load more into view; texts=%q", tt.Texts())
	}
	tt.Advance(libraryChromeMotionDuration)
	settle(tt, 4)
	grid, ok = tt.AccessByRole(ui.RoleList, "library")
	if !ok {
		t.Fatalf("library grid not found after scrolling to Load more; texts=%q", tt.Texts())
	}
	before := libraryGridLuma(tt, grid.Bounds)

	block := make(chan struct{})
	fake.mu.Lock()
	fake.block = block
	fake.mu.Unlock()

	if err := tt.Click("Load more"); err != nil {
		t.Fatalf("click Load more: %v; texts=%q", err, tt.Texts())
	}
	waitFor(t, tt, "second library page", func() bool { return fake.libraryCallCount() >= 2 })
	waitForText(t, tt, "Loading…")
	during, ok := tt.AccessByRole(ui.RoleList, "library")
	if !ok {
		t.Fatalf("library grid not found during load more; texts=%q", tt.Texts())
	}
	busy := libraryGridLuma(tt, during.Bounds)
	if busy < before-8 || busy > before+8 {
		t.Fatalf("load more changed poster wall brightness from %.1f to %.1f", before, busy)
	}
	close(block)
	waitFor(t, tt, "load more finished", func() bool { return !tt.HasText("Loading…") })
}

func libraryGridLuma(tt *ui.Tester, r ui.Rect) float64 {
	img := tt.Image()
	b := img.Bounds()
	x0 := max(b.Min.X, int(r.X))
	y0 := max(b.Min.Y, int(r.Y))
	x1 := min(b.Max.X, int(r.X+r.W))
	y1 := min(b.Max.Y, int(r.Y+r.H))
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	var sum float64
	n := 0
	for y := y0; y < y1; y += 4 {
		for x := x0; x < x1; x += 4 {
			c := img.RGBAAt(x, y)
			sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func TestLibraryLoadMoreKeepsScroll(t *testing.T) {
	for _, view := range []string{libraryViewGrid, libraryViewList} {
		t.Run(view, func(t *testing.T) {
			testLibraryLoadMoreKeepsScroll(t, view)
		})
	}
}

func testLibraryLoadMoreKeepsScroll(t *testing.T, view string) {
	t.Helper()
	items := make([]client.MediaItem, 80)
	for i := range items {
		items[i] = client.MediaItem{
			ID:    fmt.Sprintf("m%02d", i+1),
			Type:  "movie",
			Title: fmt.Sprintf("Film %02d", i+1),
			Year:  new(2020),
		}
	}
	fake := &libraryPageAPI{fakeAPI: &fakeAPI{}, items: items, total: len(items)}
	app := NewApp(fake, &MemoryTokenStore{})
	app.SetPreferencesStore(&MemoryPreferencesStore{Prefs: LibraryPreferences{LibraryView: view}})
	tt := ui.NewTester(app.View, 1000, 700)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film 01")
	waitForText(t, tt, "80 items")
	settle(tt, 20)

	grid, ok := tt.AccessByRole(ui.RoleList, "library")
	if !ok {
		t.Fatalf("library grid not found; texts=%q", tt.Texts())
	}
	center := ui.Point{X: grid.Bounds.X + grid.Bounds.W/2, Y: grid.Bounds.Y + grid.Bounds.H/2}
	for range 24 {
		if !libraryItemVisible(tt, "Film 01") {
			break
		}
		tt.Scroll(center, 0, 480)
		settle(tt, 4)
	}
	if libraryItemVisible(tt, "Film 01") {
		t.Fatalf("could not scroll the first card out of view; texts=%q", tt.Texts())
	}
	var anchor string
	for i := 2; i <= 60; i++ {
		title := fmt.Sprintf("Film %02d", i)
		if libraryItemVisible(tt, title) {
			anchor = title
			break
		}
	}
	if anchor == "" {
		t.Fatalf("no later card stayed in view after scrolling; texts=%q", tt.Texts())
	}

	clickWithScroll(t, tt, "Load more")
	waitFor(t, tt, "second library page", func() bool { return fake.libraryCallCount() >= 2 })
	waitFor(t, tt, "load more finished", func() bool { return !tt.HasText("Loading…") })
	settle(tt, 20)

	if libraryItemVisible(tt, "Film 01") {
		t.Fatalf("load more jumped back to the top; texts=%q", tt.Texts())
	}
	if !libraryItemVisible(tt, anchor) {
		t.Fatalf("load more lost the scrolled card %q; texts=%q", anchor, tt.Texts())
	}
}

// TestLibraryOpenDoesNotReloadAfterFirstPage covers entering the library.
// Filter watches fire once with their current values, and the search box
// schedules a debounce. Neither should fetch again after the first page
// is on screen, or the poster wall dims and the page flashes.
func TestLibraryOpenDoesNotReloadAfterFirstPage(t *testing.T) {
	items := make([]client.MediaItem, 12)
	for i := range items {
		items[i] = client.MediaItem{
			ID:    fmt.Sprintf("m%02d", i+1),
			Type:  "movie",
			Title: fmt.Sprintf("Film %02d", i+1),
			Year:  new(2020),
		}
	}
	fake := &libraryPageAPI{fakeAPI: &fakeAPI{}, items: items, total: len(items)}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 700)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/library")
	waitForText(t, tt, "Film 01")
	waitFor(t, tt, "library loading finished", func() bool { return !tt.HasText("Loading…") })
	settle(tt, 8)
	if fake.libraryCallCount() != 1 {
		t.Fatalf("opening library made %d catalog requests, want 1", fake.libraryCallCount())
	}
	grid, ok := tt.AccessByRole(ui.RoleList, "library")
	if !ok {
		t.Fatalf("library grid not found; texts=%q", tt.Texts())
	}
	before := libraryGridLuma(tt, grid.Bounds)

	deadline := time.Now().Add(500 * time.Millisecond)
	minLuma := before
	for time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
		if tt.HasText("Loading…") {
			t.Fatalf("opening library showed Loading again; texts=%q", tt.Texts())
		}
		if during, found := tt.AccessByRole(ui.RoleList, "library"); found {
			if luma := libraryGridLuma(tt, during.Bounds); luma < minLuma {
				minLuma = luma
			}
		}
	}
	if fake.libraryCallCount() != 1 {
		t.Fatalf("opening library reloaded; catalog requests = %d, want 1", fake.libraryCallCount())
	}
	if minLuma < before-8 {
		t.Fatalf("opening library dimmed the poster wall from %.1f to %.1f", before, minLuma)
	}
}
