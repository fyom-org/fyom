package desktopui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// providerAPI adds a second, editable provider to the fake so the
// provider row actions exist on the page.
type providerAPI struct{ *fakeAPI }

func (p *providerAPI) AdminProviders(context.Context) ([]client.Provider, error) {
	return []client.Provider{
		{ID: "local", Type: "local", DisplayName: "Local disk", Config: "{}", Enabled: true, ConfigValid: true},
		{ID: "cloud", Type: "s3", DisplayName: "Cloud", Config: "{}", Enabled: true, ConfigValid: true},
	}, nil
}

func lanAdminApp(t *testing.T, api API) (*App, *ui.Tester) {
	t.Helper()
	app := newLANApp(api, &MemoryTokenStore{}, Server{ID: "s1", Name: "Test", URL: "http://test.local"}, fakeResolver{})
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "admin", "secret1")
	return app, tt
}

// attemptClick presses label after scrolling to it, and reports whether
// a press landed. A disabled control may still take the press at the
// hit-test level, so the caller checks that no mutation resulted.
func attemptClick(t *testing.T, tt *ui.Tester, label string) bool {
	t.Helper()
	if !tt.HasText(label) {
		t.Fatalf("%q is missing; texts=%q", label, tt.Texts())
	}
	for _, dy := range []float32{0, -300, -600, 300, 600, -900} {
		if dy != 0 {
			tt.Scroll(ui.Point{X: 195, Y: 420}, 0, dy)
			tt.Frame()
		}
		if err := tt.Click(label); err == nil {
			settle(tt, 20)
			return true
		}
	}
	return false
}

// The admin pages show what the server holds but change nothing on a
// phone: every mutation control is disabled or absent.
func TestLANAdminPagesAreReadOnly(t *testing.T) {
	fake := &fakeAPI{}
	app, tt := lanAdminApp(t, &providerAPI{fakeAPI: fake})

	pages := []struct {
		route string
		title string
	}{
		{"/admin/users", "Users"},
		{"/admin/libraries", "Libraries"},
		{"/admin/media", "Media"},
		{"/admin/missing", "Missing"},
		{"/admin/permissions", "Permissions"},
		{"/admin/providers", "Providers"},
		{"/admin/settings", "Settings"},
	}
	for _, page := range pages {
		app.router.Push(page.route)
		waitForText(t, tt, page.title)
		waitForText(t, tt, "Read-only on phones")
	}

	app.router.Push("/admin/settings")
	waitForText(t, tt, "Save settings")
	if !attemptClick(t, tt, "Save settings") {
		t.Fatalf("could not press Save settings; texts=%q", tt.Texts())
	}
	if fake.settingsSaved != nil {
		t.Fatalf("settings were saved: %+v", fake.settingsSaved)
	}

	app.router.Push("/admin/permissions")
	waitForText(t, tt, "Grant all alice")
	if !attemptClick(t, tt, "Grant all alice") {
		t.Fatalf("could not press Grant all alice; texts=%q", tt.Texts())
	}
	if fake.permBatch != 0 || fake.permSet != nil {
		t.Fatalf("permissions were written: batch=%d set=%+v", fake.permBatch, fake.permSet)
	}

	app.router.Push("/admin/libraries")
	waitForText(t, tt, "Refresh Movies")
	if !attemptClick(t, tt, "Refresh Movies") {
		t.Fatalf("could not press Refresh Movies; texts=%q", tt.Texts())
	}
	if !attemptClick(t, tt, "Check missing Movies") {
		t.Fatalf("could not press Check missing Movies; texts=%q", tt.Texts())
	}
	if fake.imports != 0 || fake.checkMissing != 0 || fake.libraryDeletes != 0 {
		t.Fatalf("library work ran: imports=%d missing=%d deletes=%d", fake.imports, fake.checkMissing, fake.libraryDeletes)
	}

	app.router.Push("/admin/media")
	waitForText(t, tt, "Delete Film One")
	if !attemptClick(t, tt, "Delete Film One") {
		t.Fatalf("could not press Delete Film One; texts=%q", tt.Texts())
	}
	if tt.HasText("Confirm delete") {
		attemptClick(t, tt, "Confirm delete")
	}
	if fake.mediaDeletes != 0 {
		t.Fatalf("media deletions ran: %d", fake.mediaDeletes)
	}

	app.router.Push("/admin/missing")
	waitForText(t, tt, "Delete all missing")
	if !attemptClick(t, tt, "Delete all missing") {
		t.Fatalf("could not press Delete all missing; texts=%q", tt.Texts())
	}
	if tt.HasText("Confirm delete") {
		attemptClick(t, tt, "Confirm delete")
	}
	if fake.missingDeletes != 0 {
		t.Fatalf("missing deletions ran: %d", fake.missingDeletes)
	}

	app.router.Push("/admin/providers")
	waitForText(t, tt, "Toggle Cloud")
	if !attemptClick(t, tt, "Toggle Cloud") {
		t.Fatalf("could not press Toggle Cloud; texts=%q", tt.Texts())
	}
	if !attemptClick(t, tt, "Delete Cloud") {
		t.Fatalf("could not press Delete Cloud; texts=%q", tt.Texts())
	}
	if tt.HasText("Confirm delete") {
		attemptClick(t, tt, "Confirm delete")
	}
	if fake.providerUpdates != 0 || fake.providerDeletes != 0 {
		t.Fatalf("provider writes ran: updates=%d deletes=%d", fake.providerUpdates, fake.providerDeletes)
	}
	if tt.HasText("Submit provider") {
		t.Fatal("the provider form is shown on a phone")
	}
}

// The desktop keeps the editable admin pages.
func TestDesktopAdminStaysEditable(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 1600)
	loginAs(t, tt, "admin", "secret1")
	app.router.Push("/admin/settings")
	waitForText(t, tt, "Save settings")
	if tt.HasText("Read-only on phones") {
		t.Fatal("desktop admin claims to be read-only")
	}
	clickWithScroll(t, tt, "Save settings")
	waitFor(t, tt, "settings saved", func() bool { return fake.settingsSaved != nil })
}
