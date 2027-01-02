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

// clickLAN presses label after scrolling a phone-sized admin page.
func clickLAN(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if !tt.HasText(label) {
		for range 12 {
			tt.Scroll(ui.Point{X: 195, Y: 420}, 0, 400)
			settle(tt, 2)
			if tt.HasText(label) {
				break
			}
		}
	}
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
			return
		}
	}
	t.Fatalf("could not press %q; texts=%q", label, tt.Texts())
}

// A remote client can change the connected server from the admin pages.
func TestLANAdminPagesAreEditable(t *testing.T) {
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
		if tt.HasText("Read-only on phones") {
			t.Fatalf("%s still claims to be read-only; texts=%q", page.route, tt.Texts())
		}
	}

	app.router.Push("/admin/settings")
	waitForText(t, tt, "Save settings")
	clickLAN(t, tt, "Save settings")
	waitFor(t, tt, "settings saved", func() bool { return fake.settingsSaved != nil })

	app.router.Push("/admin/permissions")
	waitForText(t, tt, "Grant all alice")
	clickLAN(t, tt, "Grant all alice")
	waitFor(t, tt, "permissions written", func() bool { return fake.permBatch != 0 })

	app.router.Push("/admin/libraries")
	waitForText(t, tt, "Refresh Movies")
	if tt.HasText("Browse folder") {
		t.Fatal("remote library form offered a local folder picker")
	}
	clickLAN(t, tt, "Refresh Movies")
	waitFor(t, tt, "library refresh", func() bool { return fake.imports != 0 })
	clickLAN(t, tt, "Check missing Movies")
	waitFor(t, tt, "missing check", func() bool { return fake.checkMissing != 0 })

	app.router.Push("/admin/media")
	waitForText(t, tt, "Delete Film One")
	clickLAN(t, tt, "Delete Film One")
	waitForText(t, tt, "Confirm delete")
	clickLAN(t, tt, "Confirm delete")
	waitFor(t, tt, "media deleted", func() bool { return fake.mediaDeletes != 0 })

	app.router.Push("/admin/missing")
	waitForText(t, tt, "Delete all missing")
	clickLAN(t, tt, "Delete all missing")
	waitForText(t, tt, "Confirm delete")
	clickLAN(t, tt, "Confirm delete")
	waitFor(t, tt, "missing deleted", func() bool { return fake.missingDeletes != 0 })

	app.router.Push("/admin/providers")
	waitForText(t, tt, "Toggle Cloud")
	clickLAN(t, tt, "Toggle Cloud")
	waitFor(t, tt, "provider toggled", func() bool { return fake.providerUpdates != 0 })
	clickLAN(t, tt, "Delete Cloud")
	waitForText(t, tt, "Confirm delete")
	clickLAN(t, tt, "Confirm delete")
	waitFor(t, tt, "provider deleted", func() bool { return fake.providerDeletes != 0 })
	if !tt.HasText("Submit provider") {
		t.Fatalf("the provider form is hidden on a remote client; texts=%q", tt.Texts())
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
