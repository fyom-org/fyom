//go:build desktop && !server

package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/egoist/mygo"
	web "github.com/fyom/fyom/frontend"
	"github.com/fyom/fyom/internal/app"
	"github.com/fyom/fyom/internal/desktop"
)

// desktopRuntime holds the runtime reference for the MyGo shutdown
// path (assigned in main.go's runDesktop, read at the end of
// runDesktopWithRuntime). Non-desktop builds define it in
// desktop_stub.go instead.
var desktopRuntime *app.DesktopRuntime

// trayIcon is the tray PNG (64x64), generated from build/appicon.png.
//
//go:embed tray.png
var trayIcon []byte

// desktopDebug enables per-request and page-load logging in desktop mode.
var desktopDebug = os.Getenv("FYOM_DESKTOP_DEBUG") == "1" || os.Getenv("FYOM_DESKTOP_DEBUG") == "true"

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func debugHandler(next http.Handler) http.Handler {
	if !desktopDebug {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, req)
		log.Printf("desktop http %s %s -> %d", req.Method, req.URL, rec.status)
	})
}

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
	handler = debugHandler(handler)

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
		page := win.Page()
		page.OnDidFailLoad(func(err *mygo.LoadError) {
			log.Printf("desktop page load failed: %v", err)
		})
		if desktopDebug {
			page.OnDidNavigate(func(url string) {
				log.Printf("desktop page navigated: %s", url)
			})
			page.OnDOMReady(func() {
				log.Print("desktop page DOM ready")
			})
			page.OnDidFinishLoad(func() {
				log.Print("desktop page did finish load")
			})
		}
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
