package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"

	"github.com/egoist/mygo"
	web "github.com/fyom/fyom/frontend"
	"github.com/fyom/fyom/internal/app"
	"github.com/fyom/fyom/internal/desktop"
)

// trayIcon is the tray PNG (64x64), generated from build/appicon.png.
//
//go:embed tray.png
var trayIcon []byte

func runDesktopWithRuntime(_ context.Context, rt *app.DesktopRuntime) error {
	if rt == nil {
		return fmt.Errorf("desktop runtime is nil")
	}

	// One handler serves the whole desktop origin:
	//   /api/v1/* → Chi router (in-process)
	//   everything else → embedded Vue assets with SPA fallback
	handler, err := desktop.NewHandler(desktop.HandlerOptions{
		API:    rt.HTTPHandler(),
		Assets: web.Dist,
	})
	if err != nil {
		return fmt.Errorf("desktop handler: %w", err)
	}

	// Handling the "mygo" scheme replaces MyGo's frontend serving, so the
	// Vue app and its relative /api/v1/* fetches stay same-origin at
	// mygo://localhost/ (http://mygo.localhost/ on Windows).
	if err := mygo.Protocol.Handle("mygo", handler); err != nil {
		return fmt.Errorf("register mygo protocol: %w", err)
	}

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:  "fyom",
			Width:  1280,
			Height: 800,
			URL:    "/",
		})
		// Close-to-tray: closing the window hides it; quit from the tray.
		win.OnClose(func(e *mygo.CloseEvent) {
			e.PreventDefault()
			win.Hide()
		})

		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    trayIcon,
			ToolTip: "fyom",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "Show / Open fyom", Click: func(*mygo.MenuItem, *mygo.Window) {
					win.Show()
					win.Focus()
				}},
				mygo.Separator(),
				{Label: "Quit", Click: func(*mygo.MenuItem, *mygo.Window) {
					log.Print("quit requested from tray")
					mygo.App.Quit()
				}},
			}),
		})
		if err != nil {
			// Tray is best-effort (e.g. no StatusNotifierItem panel on
			// Linux); the window still works without it.
			log.Printf("create tray: %v", err)
			return
		}
		_ = tray
	})

	log.Print("fyom desktop started; serving API in-process via MyGo")

	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run mygo desktop app: %w", err)
	}

	// App.Run has returned: the event loop stopped (quit). Shut the
	// backend runtime down synchronously.
	if desktopRuntime != nil {
		if err := desktopRuntime.Shutdown(context.Background()); err != nil {
			log.Printf("shutdown desktop runtime: %v", err)
		}
	}
	return nil
}
