package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarCollapseButtonHidesAndRestoresSidebar(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	waitForText(t, tt, "fyom")

	if err := tt.Click("Collapse sidebar"); err != nil {
		t.Fatalf("collapse sidebar: %v; texts=%q", err, tt.Texts())
	}
	settle(tt, 30)
	if tt.HasText("fyom") {
		t.Fatalf("sidebar still visible after collapse; texts=%q", tt.Texts())
	}
	if !app.SidebarCollapsed() {
		t.Fatal("SidebarCollapsed = false after clicking Collapse sidebar")
	}

	if err := tt.Click("Expand sidebar"); err != nil {
		t.Fatalf("expand sidebar: %v; texts=%q", err, tt.Texts())
	}
	settle(tt, 30)
	waitForText(t, tt, "fyom")
	if app.SidebarCollapsed() {
		t.Fatal("SidebarCollapsed = true after clicking Expand sidebar")
	}
}

func TestSidebarCollapsedPreferencePersists(t *testing.T) {
	store := &MemoryPreferencesStore{}
	app := silenceEmbeddedAudio(NewApp(&fakeAPI{}, &MemoryTokenStore{}))
	app.SetPreferencesStore(store)
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	waitForText(t, tt, "fyom")

	if err := tt.Click("Collapse sidebar"); err != nil {
		t.Fatalf("collapse sidebar: %v; texts=%q", err, tt.Texts())
	}
	settle(tt, 30)
	if !store.Load().SidebarCollapsed {
		t.Fatal("collapsed sidebar was not saved to preferences")
	}

	reopened := silenceEmbeddedAudio(NewApp(&fakeAPI{}, &MemoryTokenStore{}))
	reopened.SetPreferencesStore(store)
	if !reopened.SidebarCollapsed() {
		t.Fatal("SidebarCollapsed = false after restoring preferences")
	}
	tt2 := ui.NewTester(reopened.View, 1000, 760)
	loginAs(t, tt2, "alice", "secret")
	settle(tt2, 30)
	if tt2.HasText("fyom") {
		t.Fatalf("restored sidebar is visible; texts=%q", tt2.Texts())
	}

	if err := tt2.Click("Expand sidebar"); err != nil {
		t.Fatalf("expand sidebar after restore: %v; texts=%q", err, tt2.Texts())
	}
	settle(tt2, 30)
	if store.Load().SidebarCollapsed {
		t.Fatal("expanded sidebar was not saved to preferences")
	}
}
