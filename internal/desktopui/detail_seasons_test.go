package desktopui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type multiSeasonAPI struct {
	*fakeAPI
}

func (f *multiSeasonAPI) Episodes(_ context.Context, showID string) ([]client.MediaItem, error) {
	if showID != "show1" {
		return nil, nil
	}
	return []client.MediaItem{
		{ID: "ep1", Type: "episode", Title: "Episode 1", Season: new(1), Episode: new(1)},
		{ID: "ep2", Type: "episode", Title: "Episode 2", Season: new(1), Episode: new(2)},
		{ID: "ep3", Type: "episode", Title: "Season Two Premiere", Season: new(2), Episode: new(1)},
		{ID: "sp1", Type: "episode", Title: "Holiday Special", Season: new(0), Episode: new(1)},
	}, nil
}

func TestShowDetailGroupsAndTogglesSeasons(t *testing.T) {
	app := NewApp(&multiSeasonAPI{fakeAPI: &fakeAPI{}}, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/show1")
	waitForText(t, tt, "Season 1")
	waitForText(t, tt, "Season 2")
	waitForText(t, tt, "Specials")
	waitForText(t, tt, "Episode 1")
	waitForText(t, tt, "Season Two Premiere")
	waitForText(t, tt, "Holiday Special")

	clickWithScroll(t, tt, "Toggle Season 1")
	waitFor(t, tt, "season 1 collapsed", func() bool {
		return !tt.HasText("Episode 1") && tt.HasText("Season Two Premiere")
	})

	clickWithScroll(t, tt, "Toggle Season 1")
	waitForText(t, tt, "Episode 1")
}

func TestShowDetailHonorsCollapsedSeasonDefault(t *testing.T) {
	store := &MemoryPreferencesStore{Prefs: LibraryPreferences{SeasonsCollapsed: true}}
	app := NewApp(&multiSeasonAPI{fakeAPI: &fakeAPI{}}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1100, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/show1")
	waitForText(t, tt, "Season 1")
	waitForText(t, tt, "Season 2")
	settle(tt, 20)
	if tt.HasText("Episode 1") || tt.HasText("Season Two Premiere") {
		t.Fatalf("collapsed default still shows episodes; texts=%q", tt.Texts())
	}

	clickWithScroll(t, tt, "Toggle Season 2")
	waitForText(t, tt, "Season Two Premiere")
	if tt.HasText("Episode 1") {
		t.Fatalf("expanding season 2 also showed season 1; texts=%q", tt.Texts())
	}
}

func TestDefaultExpandSeasonsPreferencePersists(t *testing.T) {
	store := &MemoryPreferencesStore{}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Default expand seasons")
	settle(tt, 20)

	if !app.SeasonsExpanded() {
		t.Fatal("default expand seasons = false, want true")
	}
	if !tt.Checked("Default expand seasons") {
		t.Fatalf("default expand seasons is not checked; texts=%q", tt.Texts())
	}

	clickWithScroll(t, tt, "Default expand seasons")
	waitFor(t, tt, "seasons collapsed preference", func() bool { return !app.SeasonsExpanded() })
	if tt.Checked("Default expand seasons") {
		t.Fatalf("default expand seasons stayed checked; texts=%q", tt.Texts())
	}
	if !store.Load().SeasonsCollapsed {
		t.Fatal("saved seasons_collapsed = false, want true")
	}
}

func TestDefaultExpandSeasonsRestoredFromPreferences(t *testing.T) {
	store := &MemoryPreferencesStore{Prefs: LibraryPreferences{SeasonsCollapsed: true}}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Default expand seasons")
	settle(tt, 20)
	if app.SeasonsExpanded() {
		t.Fatal("restored expand seasons = true, want false")
	}
	if tt.Checked("Default expand seasons") {
		t.Fatalf("restored collapsed preference is still checked; texts=%q", tt.Texts())
	}
}
