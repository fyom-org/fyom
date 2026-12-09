# Desktop migration: Wails3 → MyGo

Date: 2026-12-09. Desktop shell only; server mode, API, and frontend are
unchanged in behavior.

## Why

- Wails v3 was an alpha dependency with a large generated scaffold
  (`build/{darwin,windows,linux,android,ios,docker}`, `build/config.yml`,
  `nix/wails3.nix`, generated TS bindings) that fyom carried for a shell
  of ~90 lines.
- MyGo (`github.com/egoist/mygo`) is pure Go (no cgo), uses the OS webview
  (WKWebView / WebKitGTK 6 / WebView2), and exposes window, tray, and
  custom-protocol APIs directly — no CLI or code generation required.

## Mapping

| Wails3 (before) | MyGo (now) |
|---|---|
| `application.New(Options{Assets: AssetOptions{Handler}})` | `mygo.Protocol.Handle("mygo", handler)` — handling the `mygo` scheme replaces frontend serving |
| `Window.NewWithOptions{...URL: "/"}` | `mygo.NewWindow(WindowOptions{Title, Width, Height, URL: "/"})` in `App.WhenReady` |
| `SystemTray` + menu + `tray.Run()` | `mygo.NewTray(TrayOptions{Icon, ToolTip, Menu})` |
| `OnShutdown` hook → runtime shutdown | `defer`-style shutdown after `mygo.App.Run()` returns |
| Window close (Wails default) | `Window.OnClose` → `PreventDefault()` + `Hide()` (close-to-tray) |
| Frontend global `window.__WAILS__` / `window.wails` | `window.mygo` (injected into every hosted page) |

The HTTP side is unchanged: `internal/desktop.NewHandler` routes
`/api/v1/*` to the in-process Chi router and everything else to the
embedded Vue `dist` with SPA fallback. Requests arrive at the handler
with `mygo://localhost/...` URLs, so the frontend's relative
`/api/v1/...` fetches stay same-origin with zero frontend changes
(other than runtime detection).

## Requirements and caveats

- **Go ≥ 1.27** (MyGo's module requires it; fyom's `go.mod` moved
  1.26.3 → 1.27.3).
- **Linux runtime**: GTK 4.14+ and WebKitGTK 6.0 must be present
  (`nix develop` provides them). macOS needs nothing extra; Windows
  needs the WebView2 runtime (bundled with Windows 11).
- **Linux `<video>`**: WebKitGTK cannot play media from a custom scheme.
  Desktop playback is external-player-only (unchanged), and the HTML5
  player remains a browser-mode feature.
- **Packaging**: builds produce the plain `dist/fyom` binary. App
  bundles/installers via the `mygo` CLI are a future follow-up.

## Build / run

```bash
task build:desktop                    # → dist/fyom
./dist/fyom --mode desktop            # desktop window
task dev:desktop                      # go run --mode desktop (embedded frontend)
task build:backend && ./dist/fyom     # server mode, unchanged
```
