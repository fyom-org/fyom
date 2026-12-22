package desktopui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type libraryPageAPI struct {
	*fakeAPI
	items        []client.MediaItem
	total        int
	libraryCalls int
	block        chan struct{}
}

func (f *libraryPageAPI) ListMedia(_ context.Context, p client.ListParams) (*client.MediaList, error) {
	// Dashboard's recently-added row also uses ListMedia, with a
	// different page size. Count only the library page's requests.
	if p.PageSize == libraryPageSize {
		f.libraryCalls++
		if f.block != nil {
			<-f.block
		}
	}
	return &client.MediaList{Items: f.items, Total: f.total, Page: 1, PageSize: libraryPageSize}, nil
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
	waitForText(t, tt, "2024 · Movies")
}

func TestLibraryGridCellHeightFitsContent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width float32
		phone bool
	}{
		{"desktop", 1000, false},
		{"phone", 390, true},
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
			tt := ui.NewTester(app.View, tc.width, 900)
			loginAs(t, tt, "alice", "secret")
			app.router.Push("/library")
			waitForText(t, tt, "Watching")
			settle(tt, 30)

			card, ok := tt.Find("Film One")
			if !ok {
				t.Fatalf("card not found; texts=%q", tt.Texts())
			}
			status, ok := tt.Find("Watching")
			if !ok {
				t.Fatalf("status not found; texts=%q", tt.Texts())
			}
			if status.Y+status.H > card.Y+card.H {
				t.Errorf("status badge %v exceeds card %v", status, card)
			}
		})
	}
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
	waitFor(t, tt, "first library request", func() bool { return fake.libraryCalls >= 1 })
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
	waitFor(t, tt, "coalesced reload", func() bool { return fake.libraryCalls >= 2 })
	for range 30 {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if fake.libraryCalls != 2 {
		t.Errorf("library calls = %d, want 2 (initial + one coalesced reload)", fake.libraryCalls)
	}
}
