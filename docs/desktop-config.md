# fyom Desktop Config

Desktop player settings for the MyGo desktop shell
(`--mode desktop`). This file configures only desktop-local external
player behavior; it is intentionally separate from the Go backend
`fyom.yaml` (server, database, auth). Implementation:
`internal/desktop/config.go`; loaded by
`internal/app.NewDesktopRuntime` via `desktop.LoadConfig("")`.

> **Not in the repository.** `fyom-desktop.json` is a per-user file
> in the platform config directory. `configs/` in the repo contains
> only `fyom.yaml`; there is no repo-local dev fallback
> `configs/fyom-desktop.json` in the current code. (Earlier Tauri-era
> docs described such a fallback plus `FYOM_DESKTOP_CONFIG` /
> `FYOM_MPV_BIN` overrides — neither exists in the current Go code.)

## Resolution

1. Platform user config path (below) — the only file read.
2. Missing file ⇒ `DefaultConfig()` (empty player command), no error.
   Invalid JSON ⇒ startup continues with a warning and defaults.
3. Environment overrides are applied on top of the file config
   (`ApplyDesktopEnvOverrides`); empty env values never overwrite
   file config.

## Platform user config paths

From `PlatformConfigPath()` in `internal/desktop/config.go`:

- Windows: `%APPDATA%\fyom\fyom-desktop.json`
- macOS: `~/Library/Application Support/fyom/fyom-desktop.json`
- Linux: `${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

## Schema

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

- `player.command` — external player binary or macOS `.app` bundle
  (e.g. `mpv`, `iina`, `vlc`, `/Applications/IINA.app`). Playback is
  fire-and-forget via `internal/playback.Service`; fyom does not
  monitor it.
- `player.args` — extra arguments passed before the media URI.
- `player.allowedRoots` — roots the local file resolver restricts
  playback to (normalized to absolute paths on load).

## Environment overrides

Applied after the file, in this order of precedence (env > file):

1. `FYOM_EXTERNAL_PLAYER` — overrides `player.command`
2. `FYOM_EXTERNAL_PLAYER_ARGS` — overrides `player.args` (comma-separated)
3. `FYOM_ALLOWED_ROOTS` — overrides `player.allowedRoots`
   (OS path-list separator: `:` on Unix, `;` on Windows)

## Important boundary

Do not move desktop-local player configuration into Go backend
`fyom.yaml`, and do not commit a machine-local `fyom-desktop.json`
to the repo.
