package desktopui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// recordingScreen captures what fullscreen asks of the system.
type recordingScreen struct {
	calls []string
}

func (r *recordingScreen) ops() screenOps {
	return screenOps{
		phone: true,
		bars: func(hidden bool) {
			if hidden {
				r.calls = append(r.calls, "bars:hide")
				return
			}
			r.calls = append(r.calls, "bars:show")
		},
		orient: func(landscape bool) {
			if landscape {
				r.calls = append(r.calls, "orient:landscape")
				return
			}
			r.calls = append(r.calls, "orient:any")
		},
	}
}

func TestPlayerFullscreenHidesBarsAndLocksLandscape(t *testing.T) {
	app := newTestApp()
	rec := &recordingScreen{}
	app.screen = rec.ops()

	app.enterPlayerFullscreen()
	if got := len(rec.calls); got != 2 {
		t.Fatalf("enter calls = %v, want a hide and a landscape lock", rec.calls)
	}
	if rec.calls[0] != "orient:landscape" || rec.calls[1] != "bars:hide" {
		t.Fatalf("enter calls = %v, want orient first then bars", rec.calls)
	}
	if !app.fullscreenSig.Peek() {
		t.Fatal("entering fullscreen must set the signal")
	}
	if !app.playerFullscreenWanted() {
		t.Fatal("entering fullscreen must remember the choice")
	}

	rec.calls = nil
	app.leavePlayerFullscreen()
	want := []string{"bars:show", "orient:any"}
	if len(rec.calls) != len(want) {
		t.Fatalf("leave calls = %v, want %v", rec.calls, want)
	}
	for i := range want {
		if rec.calls[i] != want[i] {
			t.Fatalf("leave calls = %v, want %v", rec.calls, want)
		}
	}
	if app.fullscreenSig.Peek() {
		t.Fatal("leaving fullscreen must clear the signal")
	}
	if app.playerFullscreenWanted() {
		t.Fatal("leaving fullscreen must forget the choice")
	}
}

func TestExitFullscreenKeepsTheChoice(t *testing.T) {
	app := newTestApp()
	rec := &recordingScreen{}
	app.screen = rec.ops()
	app.enterPlayerFullscreen()
	rec.calls = nil

	app.exitFullscreen()
	if app.fullscreenSig.Peek() {
		t.Fatal("exitFullscreen must clear the signal")
	}
	if !app.playerFullscreenWanted() {
		t.Fatal("a teardown must keep the choice for the next episode")
	}
	if len(rec.calls) != 2 {
		t.Fatalf("exit calls = %v, want the bars and the orientation restored", rec.calls)
	}
}

func TestDesktopFullscreenWithoutWindowDoesNothing(t *testing.T) {
	app := newTestApp()
	app.screen = screenOps{phone: false}

	app.enterPlayerFullscreen()
	if app.fullscreenSig.Peek() {
		t.Fatal("no host window means no desktop fullscreen")
	}
	if app.playerFullscreenWanted() {
		t.Fatal("no host window must not remember a fullscreen choice")
	}
}

func TestFullscreenKeptAcrossEpisodesOnly(t *testing.T) {
	app := newTestApp()
	rec := &recordingScreen{}
	app.screen = rec.ops()
	app.enterPlayerFullscreen()
	rec.calls = nil

	// The next episode: the route is still the player's, so the choice
	// survives the old page's teardown.
	app.router.Replace("/play/ep2")
	app.endPlayerScreen()
	if !app.fullscreenSig.Peek() || !app.playerFullscreenWanted() {
		t.Fatal("an episode change must keep fullscreen")
	}
	if len(rec.calls) != 0 {
		t.Fatalf("episode change calls = %v, want none", rec.calls)
	}

	// Leaving the player page restores the system.
	app.router.Replace("/library")
	app.endPlayerScreen()
	if app.fullscreenSig.Peek() || app.playerFullscreenWanted() {
		t.Fatal("leaving the player must leave fullscreen")
	}
	if len(rec.calls) != 2 {
		t.Fatalf("leaving calls = %v, want the bars and the orientation restored", rec.calls)
	}
}

func TestPlayerStageBleedsUnderTheInsetsInFullscreen(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Size(s.Fill)).Children(func() {
			ui.Box().Label("stage").Style(s.Dynamic(app.playerStageStyle))
		})
	}, 390, 844)
	tt.SetInsets(24, 0, 34, 0)

	// Windowed: the stage keeps to the safe area.
	rect, ok := tt.Find("stage")
	if !ok {
		t.Fatal("stage not found")
	}
	if rect.X != 0 || rect.Y != 24 || rect.W != 390 || rect.H != 786 {
		t.Fatalf("windowed stage = %+v, want 0,24 390x786", rect)
	}

	// Fullscreen: it runs under the top and bottom insets.
	app.fullscreenSig.Set(true)
	tt.Frame()
	rect, ok = tt.Find("stage")
	if !ok {
		t.Fatal("stage not found after entering fullscreen")
	}
	if rect.X != 0 || rect.Y != 0 || rect.W != 390 || rect.H != 844 {
		t.Fatalf("fullscreen stage = %+v, want the whole window 390x844", rect)
	}
}

func TestPlayerCursorAutoHidesOnDesktop(t *testing.T) {
	app := newTestApp()
	chrome := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Size(s.Fill), app.playerCursorStyle(chrome)).
			OnPointerMove(func(_, _ float32) { chrome.Set(true) })
	}, 800, 600)
	defer tt.Close()

	tt.MoveTo(ui.Point{X: 400, Y: 300})
	if got := tt.Cursor(); got != s.CursorDefault {
		t.Fatalf("visible chrome cursor = %v, want default", got)
	}

	chrome.Set(false)
	tt.Frame()
	if got := tt.Cursor(); got != s.CursorNone {
		t.Fatalf("hidden chrome cursor = %v, want none", got)
	}

	tt.MoveTo(ui.Point{X: 401, Y: 300})
	if got := tt.Cursor(); got != s.CursorDefault {
		t.Fatalf("cursor after mouse movement = %v, want default", got)
	}

	app.screen.phone = true
	chrome.Set(false)
	tt.Frame()
	if got := tt.Cursor(); got != s.CursorDefault {
		t.Fatalf("mobile cursor = %v, want default", got)
	}
}

func TestPlayerInsetFollowsFullscreen(t *testing.T) {
	app := newTestApp()
	var got float32
	tt := ui.NewTester(func() {
		app.fullscreenSig.Get()
		ui.Box().Style(s.Dynamic(func() s.Attr {
			got = app.playerInset(func(i ui.Insets) float32 { return i.Top })
			return s.Size(10, 10)
		}))
	}, 390, 844)
	tt.SetInsets(24, 0, 0, 0)
	if got != 0 {
		t.Fatalf("windowed inset = %v, want 0", got)
	}
	app.fullscreenSig.Set(true)
	tt.Frame()
	if got != 24 {
		t.Fatalf("fullscreen inset = %v, want 24", got)
	}
}
