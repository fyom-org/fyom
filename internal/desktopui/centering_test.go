package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWideDesktopPagesCenterContent(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1680, 900)
	loginAs(t, tt, "admin", "secret1")

	app.router.Push("/profile")
	settle(tt, 90)
	waitForText(t, tt, "Username")
	r, ok := tt.Find("Username")
	if !ok {
		t.Fatalf("profile Username label not found; texts=%q", tt.Texts())
	}
	if want := float32(208 + (1680-208-520)/2); r.X < want-2 || r.X > want+2 {
		t.Errorf("profile starts at x=%v, want centered at %v", r.X, want)
	}

	app.router.Push("/admin/settings")
	settle(tt, 90)
	waitForText(t, tt, "Allow registration")
	r, ok = tt.Find("Allow registration")
	if !ok {
		t.Fatalf("settings checkbox not found; texts=%q", tt.Texts())
	}
	if want := float32(208 + (1680-208-560)/2); r.X < want-2 || r.X > want+2 {
		t.Errorf("settings starts at x=%v, want centered at %v", r.X, want)
	}

	app.router.Push("/media/m1")
	settle(tt, 90)
	waitForText(t, tt, "A film about things.")
	r, ok = tt.Find("A film about things.")
	if !ok {
		t.Fatalf("detail overview not found; texts=%q", tt.Texts())
	}
	if want := float32(208 + (1680-208-980)/2 + 28); r.X < want-2 || r.X > want+2 {
		t.Errorf("detail body starts at x=%v, want centered at %v", r.X, want)
	}
}
