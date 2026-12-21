package desktopui

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// screenOps is what fullscreen means on the platform: a desktop window
// enters fullscreen, while a phone's window already fills the screen, so
// its system bars hide and the screen turns on its side instead
// (mygo.Window.SetFullScreen does nothing on mobile).
type screenOps struct {
	phone  bool
	bars   func(hidden bool)
	orient func(landscape bool)
}

// defaultScreenOps hides the system bars and limits the orientation on
// phones, where the player fills the whole screen; elsewhere the window's
// own fullscreen is enough.
func defaultScreenOps() screenOps {
	phone := runtime.GOOS == "android" || runtime.GOOS == "ios"
	return screenOps{
		phone: phone,
		bars: func(hidden bool) {
			style := mygo.BarStyleAuto
			if hidden {
				style = mygo.BarStyleLight
			}
			mygo.SystemBars.SetStyle(style)
			mygo.SystemBars.SetHidden(hidden)
		},
		orient: func(landscape bool) {
			if landscape {
				mygo.SetOrientations(mygo.OrientationLandscape)
				return
			}
			mygo.SetOrientations(mygo.OrientationAny)
		},
	}
}

// phone reports whether the app runs on a phone. It is not the compact
// layout: a narrow desktop window keeps the desktop's powers.
func (a *App) phone() bool { return a.screen.phone }

// enterPlayerFullscreen fills the screen and remembers the choice, so
// the next episode opens the same way.
func (a *App) enterPlayerFullscreen() {
	if a.fullscreenSig.Peek() {
		return
	}
	if !a.screen.phone {
		win := a.Window()
		if win == nil {
			return
		}
		a.mu.Lock()
		a.playerFullscreen = true
		a.mu.Unlock()
		a.fullscreenSig.Set(true)
		win.SetFullScreen(true)
		return
	}
	a.mu.Lock()
	a.playerFullscreen = true
	a.mu.Unlock()
	a.fullscreenSig.Set(true)
	// Rotate first, so the bars settle once on the screen's new shape.
	a.screen.orient(true)
	a.screen.bars(true)
}

// leavePlayerFullscreen leaves fullscreen and clears the choice: the
// user asked for the controls back.
func (a *App) leavePlayerFullscreen() {
	a.mu.Lock()
	a.playerFullscreen = false
	a.mu.Unlock()
	a.exitFullscreen()
}

// exitFullscreen restores the system without changing the choice: it is
// what a page teardown or an episode change calls.
func (a *App) exitFullscreen() {
	if !a.fullscreenSig.Peek() {
		return
	}
	a.fullscreenSig.Set(false)
	if a.screen.phone {
		a.screen.bars(false)
		a.screen.orient(false)
		return
	}
	if win := a.Window(); win != nil {
		win.SetFullScreen(false)
	}
}

// playerFullscreenWanted reports whether the viewer chose fullscreen and
// the next player page should restore it.
func (a *App) playerFullscreenWanted() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.playerFullscreen
}

// endPlayerScreen leaves fullscreen as the player page closes. A change
// to the next episode keeps it: the route is still /play/, and the new
// page restores it after the teardown.
func (a *App) endPlayerScreen() {
	if a.playerFullscreenWanted() && strings.HasPrefix(a.router.Path(), "/play/") {
		return
	}
	a.leavePlayerFullscreen()
}

// playerInset is how far the system covers an edge while the player
// fills the window: overlays pad by it, as the video runs under a cutout.
// It reads signals, so call it from a binding or a style function.
func (a *App) playerInset(pick func(ui.Insets) float32) float32 {
	if !a.fullscreenSig.Get() {
		return 0
	}
	c := ui.Current()
	if c == nil {
		return 0
	}
	return pick(c.SafeArea().Get())
}

// playerStageStyle fills the page; in fullscreen it bleeds under the
// window's insets so the video and its gestures reach the screen's edges,
// while the overlays above pad themselves with playerInset.
func (a *App) playerStageStyle() s.Attr {
	black := s.Background(s.RGB(0, 0, 0))
	if !a.fullscreenSig.Get() {
		return s.Of(s.Size(s.Fill), black)
	}
	c := ui.Current()
	if c == nil {
		return s.Of(s.Size(s.Fill), black)
	}
	safe := c.SafeArea().Get()
	return s.Of(s.Position(s.Absolute), black,
		s.Top(-safe.Top), s.Right(-safe.Right), s.Bottom(-safe.Bottom), s.Left(-safe.Left))
}
