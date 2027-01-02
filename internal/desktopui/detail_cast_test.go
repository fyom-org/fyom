package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShowCastPreferencePersists(t *testing.T) {
	store := &MemoryPreferencesStore{}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Show cast")
	settle(tt, 20)

	if !app.ShowCast() {
		t.Fatal("default show cast = false, want true")
	}
	if !tt.Checked("Show cast") {
		t.Fatalf("show cast is not checked; texts=%q", tt.Texts())
	}

	clickWithScroll(t, tt, "Show cast")
	waitFor(t, tt, "cast hidden preference", func() bool { return !app.ShowCast() })
	if tt.Checked("Show cast") {
		t.Fatalf("show cast stayed checked; texts=%q", tt.Texts())
	}
	if !store.Load().CastHidden {
		t.Fatal("saved cast_hidden = false, want true")
	}
}

func TestShowCastRestoredFromPreferences(t *testing.T) {
	store := &MemoryPreferencesStore{Prefs: LibraryPreferences{CastHidden: true}}
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Show cast")
	settle(tt, 20)
	if app.ShowCast() {
		t.Fatal("restored show cast = true, want false")
	}
	if tt.Checked("Show cast") {
		t.Fatalf("restored hidden cast preference is still checked; texts=%q", tt.Texts())
	}
}

func TestMovieDetailHidesCastWhenPreferenceOff(t *testing.T) {
	store := &MemoryPreferencesStore{Prefs: LibraryPreferences{CastHidden: true}}
	app := newTestApp()
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "A film about things.")
	settle(tt, 90)
	for range 12 {
		tt.Scroll(ui.Point{X: 600, Y: 500}, 0, 500)
		settle(tt, 2)
	}
	if tt.HasText("Ada Lovelace") || tt.HasText("Cast") {
		t.Fatalf("hidden cast still visible; texts=%q", tt.Texts())
	}
}
