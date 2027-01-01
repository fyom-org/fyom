//go:build desktop && !server

package main

import "github.com/egoist/mygo"

// bindCloseToTray makes closing win hide it, which keeps the app running
// in the tray. A quit (Cmd+Q, the Dock, the tray menu, SIGTERM) closes
// every window too, and a window that stays open cancels it, so those
// closes go through.
func bindCloseToTray(win *mygo.Window) {
	win.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting {
			return
		}
		e.PreventDefault()
		win.Hide()
	})
	// Clicking the Dock icon brings the hidden window back (macOS).
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			win.Show()
			win.Focus()
		}
	})
}
