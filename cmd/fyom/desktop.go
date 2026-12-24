//go:build (desktop || android || ios) && !server

package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/protocol"
	"github.com/egoist/mygo/ui"
	web "github.com/fyom-org/fyom/frontend"
	"github.com/fyom-org/fyom/internal/app"
	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/desktop"
	"github.com/fyom-org/fyom/internal/desktopui"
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

// appIcon is the application icon PNG (256x256), scaled from
// build/appicon.png; it is the icon of every window.
//
//go:embed icon.png
var appIcon []byte

// setAppIcon gives every window the application icon, best-effort: a
// platform that cannot take it keeps its default.
func setAppIcon() {
	if err := mygo.App.Dock.SetIcon(appIcon); err != nil {
		log.Printf("set app icon: %v", err)
	}
}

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

// nativeUIRequested reports whether the desktop window shows the MyGo
// native UI. Native is the default; FYOM_DESKTOP_UI=web (or 0, false,
// off) opts back into the Vue-in-WebView shell.
func nativeUIRequested() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("FYOM_DESKTOP_UI"))) {
	case "web", "0", "false", "off":
		return false
	}
	return true
}

// phoneBuild reports whether this binary targets a phone.
func phoneBuild() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

// lanClientRequested reports whether this binary is a phone client.
// Phones never start the embedded runtime; desktops always keep it
// available as the built-in "this device" server.
func lanClientRequested() bool { return phoneBuild() }

// desktopServersRequested starts the desktop shell on the server list
// (kept for FYOM_REMOTE=1); the local runtime remains selectable.
func desktopServersRequested() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("FYOM_REMOTE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// runLANDesktop runs the phone-native UI as a client of saved remote
// fyom servers (phones have no standalone runtime).
func runLANDesktop() error {
	mygo.App.WhenReady(func() {
		setAppIcon()
		dataDir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Printf("resolve user data directory: %v", err)
			dataDir = "."
		}
		lan := desktopui.NewLAN(desktopui.LANOptions{
			Servers:     desktopui.NewFileServerStore(dataDir),
			Tokens:      desktopui.NewSecretsTokenStoreIn(dataDir),
			Preferences: desktopui.NewUserPreferencesStore(),
		})
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "fyom",
			Width:     1280,
			Height:    800,
			MinWidth:  360,
			MinHeight: 480,
			StateKey:  "fyom-main",
			Content:   ui.View(lan.View),
		})
		lan.BindWindow(win)
		if phoneBuild() {
			return
		}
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
					mygo.App.Quit()
				}},
			}),
		})
		if err != nil {
			log.Printf("create tray: %v", err)
			return
		}
		_ = tray
	})
	log.Print("fyom desktop started (LAN client)")
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run mygo desktop app: %w", err)
	}
	return nil
}

func runNativeDesktop(rt *app.DesktopRuntime) error {
	mygo.App.WhenReady(func() {
		setAppIcon()
		dataDir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Printf("resolve user data directory: %v", err)
			dataDir = "."
		}
		lan := desktopui.NewLAN(desktopui.LANOptions{
			Servers:     desktopui.NewFileServerStore(dataDir),
			Tokens:      desktopui.NewSecretsTokenStoreIn(dataDir),
			Preferences: desktopui.NewUserPreferencesStore(),
			LocalApp: func() *desktopui.App {
				return desktopui.NewLocalApp(
					client.NewInProcess(rt.HTTPHandler()),
					desktopui.NewSecretsTokenStore(),
					rt,
				)
			},
		})
		if desktopServersRequested() {
			lan.ShowServers()
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "fyom",
			Width:     1280,
			Height:    800,
			MinWidth:  720,
			MinHeight: 520,
			StateKey:  "fyom-main",
			Content:   ui.View(lan.View),
		})
		lan.BindWindow(win)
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
			log.Printf("create tray: %v", err)
			return
		}
		_ = tray
	})
	log.Print("fyom desktop started (native UI); standalone runtime plus remote fyom servers")
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run mygo desktop app: %w", err)
	}
	if desktopRuntime != nil {
		if err := desktopRuntime.Shutdown(context.Background()); err != nil {
			log.Printf("shutdown desktop runtime: %v", err)
		}
	}
	return nil
}

func runDesktopWithRuntime(_ context.Context, rt *app.DesktopRuntime) error {
	if rt == nil {
		return fmt.Errorf("desktop runtime is nil")
	}
	if nativeUIRequested() || desktopServersRequested() {
		return runNativeDesktop(rt)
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
	if err := protocol.Handle("mygo", handler); err != nil {
		return fmt.Errorf("register mygo protocol: %w", err)
	}

	mygo.App.WhenReady(func() {
		setAppIcon()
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
