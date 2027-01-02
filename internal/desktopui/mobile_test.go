package desktopui

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A phone-width window swaps the sidebar and toolbar for a top bar and
// bottom tabs, and a wide one brings the desktop chrome back.
func TestCompactShellSwitchesChrome(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "admin", "secret1")

	for _, label := range []string{"Home", "Library", "Profile", "Admin"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("compact bottom bar lacks %q; texts=%q", label, tt.Texts())
		}
	}
	if r, ok := tt.Find("Profile"); !ok || r.Y < 700 {
		t.Errorf("Profile is not a bottom tab: %+v ok=%v", r, ok)
	} else if r.H < 44 {
		t.Errorf("bottom tab is %v DIPs tall, want at least 44", r.H)
	}
	if tt.HasText("Sign out") {
		t.Errorf("sidebar is visible in the compact layout; texts=%q", tt.Texts())
	}

	if err := tt.Click("Library"); err != nil {
		t.Fatalf("tap Library tab: %v; texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Search")

	app.router.Push("/media/m1")
	waitForText(t, tt, "Film One")
	waitForText(t, tt, "Details")
	if r, ok := tt.Find("Back"); !ok || r.H < 44 {
		t.Errorf("header back button is %+v, want at least 44 DIPs tall", r)
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("tap header back: %v; texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Search")

	app.router.Replace("/admin")
	settle(tt, 30)
	if r, ok := tt.Find("Libraries"); !ok || r.H < 44 {
		t.Errorf("admin row is %+v, want at least 44 DIPs tall", r)
	}
	tt.Resize(1000, 760)
	settle(tt, 30)
	waitForText(t, tt, "fyom")
	if tt.HasText("Sign out") {
		t.Errorf("sidebar still shows Sign out after resizing; texts=%q", tt.Texts())
	}
	if r, ok := tt.Find("Profile"); !ok || r.Y > 400 {
		t.Errorf("Profile is not in the sidebar after resizing: %+v ok=%v", r, ok)
	}
}

// The play route keeps the phone chrome out of the way, like the desktop
// shell's sidebar and toolbar.
func TestCompactPlayerHidesShellChrome(t *testing.T) {
	app := newTestApp()
	app.SetPlaybackResolver(fakeResolver{err: errors.New("boom")})
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForText(t, tt, "Open external player")
	settle(tt, 60)
	for _, gone := range []string{"Home", "Library", "Profile", "Details"} {
		if tt.HasText(gone) {
			t.Errorf("shell chrome text %q still visible on the compact play route; texts=%q", gone, tt.Texts())
		}
	}
}

// A touch selects a grid cell; unlike the desktop's double click, the
// phone layout must open it on that first tap.
func TestCompactGridOpensOnSingleTap(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "admin", "secret1")
	waitForText(t, tt, "Series Two")
	if err := tt.Click("Series Two"); err != nil {
		t.Fatalf("tap cell: %v; texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Details")
}
