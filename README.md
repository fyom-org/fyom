<div align="center">
<br />

# fyom - *For Your Own Media*

**A lightweight, self-hosted media catalog — no transcoding, no scraping, no fuss.**

[![License](https://img.shields.io/badge/LICENSE-GPL--3.0--only-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/Status-Alpha-orange.svg)]()
[![Go](https://img.shields.io/badge/Go-v1.27+-00add8.svg?logo=go)](https://go.dev)
[![Vue](https://img.shields.io/badge/Vue-v3-42b883.svg?logo=vuedotjs)](https://vuejs.org)
[![MyGo](https://img.shields.io/badge/MyGo-v1.0.0--beta.11-blue)](https://github.com/egoist/mygo)

</div>

---

> ⚠️ **Early Access**
>
> fyom is in **early access** (alpha) stage and under active development.
>
> Core features are working, but expect rough edges, breaking changes, and missing polish.
>
> We ship fast, iterate faster, and welcome brave early adopters.
>
> If something breaks, open an issue — you're helping build this thing.

---

## What Is fyom?

**fyom is not a media server — it's a media catalog and resource dispatcher.**

Your media files are already organized. Your NFO metadata is already tagged. fyom respects that. It doesn't transcode. It doesn't proxy. It doesn't scrape. It catalogs what you have and hands your media player a time-limited, signed URL to stream directly from the source.

The result? A beautiful, snappy library interface that lets you decide **what to watch in under 3 seconds** — and then actually watches it.

**Two modes, one binary:**

- **Server/Headless** — `./dist/fyom` (default `--mode serve`), browser opens `http://your-server:27402`, done.
- **Desktop** — MyGo shell wraps the same UI in a native window; in-page Liberika playback where the WebView supports it, otherwise external-player launch (desktop only).

---

## Architecture at a Glance

```
┌──────────────────────────────────────────────────────────────────┐
│                                                                  │
│  ┌────────────┐    ┌──────────────┐    ┌──────────────────────┐  │
│  │  Vue 3 UI  │◄──►│  Go Backend  │◄──►│  Liberika Player     │  │
│  │  (embedded)│    │              │    │                      │  │
│  └────────────┘    └──────┬───────┘    └──────────────────────┘  │
│                           │                                      │
└───────────────────────────┼──────────────────────────────────────┘
                            │ SQLite (fyom.db)
                    ┌───────▼───────┐
                    │  Media Items  │
                    │  Users        │
                    │  Libraries    │
                    │  Import Jobs  │
                    └───────────────┘
```

**Technology choices that earn their keep:**

| Layer | Choice | Why |
|---|---|---|
| Backend | Go | Single binary, fast, great stdlib |
| HTTP | Chi | Lightweight, composable, stdlib-compatible |
| Frontend | Vue   + Vite | Reactive, great DX, trivially embeddable |
| Desktop | MyGo   | Pure Go (no cgo), system webview, native window/tray lifecycle |
| Database | SQLite (modernc) | Zero-config, file-based, no CGO dependency |
| Auth | JWT | Stateless, user re-checked against DB, works in both modes |
| Build | Taskfile | Easy to use, one `task` to rule them all |
| i18n | vue-i18n | en, zh, ja — hot-swap without refresh |

---

## Features

### ✅ What's Here Now

**Library & Catalog**
- Dark-themed poster wall grid that feels like a real media center
- NFO import (Kodi / tinyMediaManager format) — movies, shows, episodes
- Per-item metadata: genres, studios, cast, crew, ratings, tags, sets/collections
- Jellyfin-compliant NFO spec with 13 extended DB columns
- Show → Episodes hierarchy with season navigation
- Search with debounced input and AbortController
- Type filter, genre filter, sort (title, year, rating, date added)
- Dashboard with "Continue Watching", "Want to Watch", "Recently Added" rows (CSS scroll-snap horizontal)
- Media detail pages: immersive backdrop, cast avatars, guest stars, guest star sections, technical metadata
- Logo rendering (clearlogo.png / logo.png auto-discovery)
- Multiple versions of the same movie (Jellyfin-style) with a version picker on detail/play pages

**Playback**
- Liberika (WASM) in-browser player: raw MKV via FFmpeg WASM demux + WebCodecs decode, ASS subtitles/fonts via libass (serve/browser modes)
- Desktop external-player fallback: when the WebView lacks WebCodecs (e.g. Linux WebKitGTK) or the codec is unsupported, launch a detected native player (mpv/VLC-class) with the file path and saved resume position — desktop runtime only, never launched by a server host
- Capability probe (Worker + OffscreenCanvas) diagnoses in-page playback support up front instead of failing mid-stream
- Presigned URLs (HMAC-SHA256, path-bound signatures) — works with S3, local disk, CDN
- Watch progress tracking with auto-status transitions (none → watching → watched)

**Access Control**
- JWT authentication with bcrypt password hashing
- RBAC: Admin / User roles enforced server-side (no client-side role storage)
- Per-library access control with practical UI
- Optional OIDC single sign-on (browser mode; config `auth.oidc`, see docs/ARCHITECTURE.md Section 9)
- Optional read-only guest browsing (disabled by default; admin enables it in Settings and grants libraries in Permissions)
- RBAC route guards verified via API on every admin navigation
- First-run self-registration: with zero users, `/register` is open
  and the first registered account becomes admin

**Import Pipeline**
- Context-driven scan pipeline: filesystem snapshot → classify → parse → reconcile
- Re-import idempotent (INSERT OR IGNORE with stable show IDs)
- Grouping/container directory traversal
- Import job progress with real-time polling (scaleX progress bar)
- Auto-refresh schedules (manual / hourly / 6h / daily / weekly)

**Admin**
- Dedicated `/admin` layout (visually decoupled from user experience)
- System health panel (library stats, import job history, storage distribution)
- Provider management (CRUD, enable/disable)
- User management (list, promote/demote, delete, last-admin protection)
- Library CRUD with missing-item detection
- Legacy data repair (`./dist/fyom --mode repair`, dry-run by default; `--apply` to write) — fixes duplicate shows, stale paths, and bad NFO-derived IDs from older importer bugs
- Settings page (registration toggle, system default language, per-library auto-refresh)

**Internationalization**
- 3 locales: English, Simplified Chinese (中文), Japanese (日本語)
- Locale-aware date/time/duration/number/file-size formatting
- Dynamic `supported_locales` driven by backend
- Language switcher with flags, keyboard navigation, ARIA semantics
- No page refresh needed — hot-swap via vue-i18n

**Desktop Runtime**
- MyGo system tray with close-to-tray (window close hides) and real quit sequencing from the tray menu
- In-process API serving via the `mygo` protocol scheme — no sidecar process, no local TCP port
- Frontend requests stay same-origin at `mygo://localhost/`

**Security**
- Role removed from localStorage entirely — all admin checks use Pinia store populated server-side
- CORS middleware for desktop WebView (chi preflight fix)
- Strict static asset fallback (no HTML for 404s on assets)
- Immutable cache for hashed assets, `no-cache` for HTML

### 🚧 What's Coming

- See [ROADMAP](ROADMAP.md) for more information

---

## Quick Start

### Prerequisites

- **Go** 1.27+
- **Bun** (package manager & script runner; provided by `nix develop`) + **Node.js ≥26** (some build scripts call `node` directly)
- **MyGo desktop prerequisites** (Linux only): GTK 4 and WebKitGTK 6.0 (`nix develop` provides them)
- **Task** — `go install github.com/go-task/task/v3/cmd/task@latest`
- **Nix (Optional but recommended)** — <https://nixos.org> (Use `nix develop` to get into full development environment)
  Nix dev shell covers Linux (amd64/arm64) and Apple Silicon; on Intel Macs install Go/Bun/Node/Task directly (versions as in the macOS CI job).

### Server / Headless Mode

```bash
# Clone
git clone https://github.com/fyom-org/fyom.git
cd fyom

# Build frontend + backend (one binary, embedded UI)
task build:backend

# Run — on first boot there are no accounts yet: open the app and
# register the first account, which automatically becomes admin
./dist/fyom --db-path ./dist/fyom.db

# Open browser → http://localhost:27402/
```

### Desktop Mode

```bash
# Build the MyGo desktop binary (same binary; --mode desktop opens the window)
task build:desktop

# Run it
./dist/fyom --mode desktop

# Dev: embedded frontend, rebuild to refresh
# (for frontend HMR use dev:frontend + dev:backend in browser mode)
task dev:desktop
```
**In-page playback requires a secure context.** Open fyom via `http://localhost:27402` or HTTPS. Accessing via a LAN IP over HTTP disables WebCodecs in browsers (every decoder reports missing); use localhost/HTTPS, the desktop app with an external player, or Copy stream URL instead.

### Verify It Works

```bash
# Run Go + frontend tests
task test

# Run frontend unit tests
cd frontend && bunx vitest run

# Smoke test (production bundle)
task test:smoke
```

---
## Downloads

Tagged releases on GitHub include desktop binaries for:

| Platform | Assets |
|---|---|
| Linux amd64 / arm64 | `fyom-server-VERSION-linux-ARCH.tar.gz` (server) · `fyom-desktop-VERSION-linux-ARCH.tar.gz` and `fyom-desktop-VERSION-linux-ARCH.deb` (desktop) |
| macOS arm64 / Intel (x64) | `fyom-server-VERSION-macos-ARCH.zip` (bare server binary) · `fyom-desktop-VERSION-macos-ARCH.zip` / `.dmg` (`fyom.app` bundle) |
| Windows x64 | `fyom-server-VERSION-windows-x64.zip` (`fyom.exe`) · `fyom-desktop-VERSION-windows-x64.zip` (`fyom-desktop.exe`) |

Server and desktop are separate packages — download only the one you need. The server package's `fyom` binary defaults to serve mode; the desktop package's `fyom-desktop` binary defaults to the desktop window (macOS: inside `fyom.app`). Linux desktop packages also install a desktop entry launching `fyom-desktop`. macOS bundles are **unsigned**: Gatekeeper warns on first launch (right-click, Open, bypasses). Windows SmartScreen warnings are likewise expected.

### Docker

Multi-arch server image (linux/amd64 + linux/arm64):

```bash
docker run -d --name fyom -p 27402:27402 -v fyom-data:/app/data ghcr.io/fyom-org/fyom:TAG
```

Data persists in the `/app/data` volume (SQLite at `/app/data/fyom.db`); open `http://localhost:27402/` and register the first account as admin. Release tags also attach per-arch image tarballs (`fyom-TAG-linux-ARCH.tar.gz`). See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) Section 10.

---

## Configuration

> Authoritative structs: `internal/config/config.go` (server) and
> `internal/desktop/config.go` (desktop). See
> [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §9 for precedence
> (defaults < file < env < flags).

### Server [fyom.yaml](configs/fyom.yaml)

The only config file committed to the repo. Loaded from
`configs/fyom.yaml` (fallback `./fyom.yaml`) when present.

```yaml
server:
  host: "0.0.0.0"
  port: 27402
  mode: "release"

database:
  db_path: "./data/fyom.db" # empty = <binary-dir>/fyom.db; override with --db-path or FYOM_DB_PATH
  max_open_conns: 25
  max_idle_conns: 5
  conn_max_lifetime_seconds: 300

auth:
  jwt_secret: "" # empty = auto-generated random secret persisted in the database on first startup
  token_expiry_hours: 24
  refresh_expiry_hours: 168

log:
  level: "info"
  format: "json"
```

Libraries and storage providers are **not** declared in YAML — they
are DB-managed via the admin UI/API (`/api/v1/admin/libraries`,
`/api/v1/admin/providers`).

Precedence: defaults < config file < `FYOM_*` env vars
(e.g. `FYOM_SERVER_PORT`, `FYOM_AUTH_JWT_SECRET`,
`FYOM_DATABASE_DB_PATH`, `FYOM_LOG_LEVEL`; `FYOM_DB_PATH` is an alias
for the db path) < CLI flags (`--db-path`, `--log-level`,
`--log-format`). With no JWT secret configured, fyom generates a
random one and persists it in the database on first startup — set
`FYOM_AUTH_JWT_SECRET` explicitly in production (changing it
invalidates existing sessions). See
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §9.

### Desktop `fyom-desktop.json` (per-user, not in this repo)

Desktop player settings live in the platform user config directory
(not `configs/`), separate from `fyom.yaml`. Create the file
manually if needed; a missing file means defaults.

- Windows: `%APPDATA%\fyom\fyom-desktop.json`
- macOS: `~/Library/Application Support/fyom/fyom-desktop.json`
- Linux: `${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

Environment overrides (applied on top of the file; empty values are
ignored):

- `FYOM_EXTERNAL_PLAYER` — overrides `player.command`
- `FYOM_EXTERNAL_PLAYER_ARGS` — comma-separated `player.args`
- `FYOM_ALLOWED_ROOTS` — `player.allowedRoots` (OS path-list separator)

See [docs/desktop-config.md](docs/desktop-config.md).

---

## API Contract

All endpoints live under `/api/v1/` (plus unprefixed `/healthz`,
`/readyz`, `/version` diagnostics). JWT Bearer token is required for
protected routes and re-checked against the DB on each request;
presigned media routes below instead require a valid signed URL.
Route registration in `internal/server/server.go` is authoritative,
and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §6 lists the full
contract (auth, admin, system). Highlights:

| Method | Path | Description |
|---|---|---|
| `POST` | `/auth/register` / `/auth/login` | Register / returns access token |
| `GET` | `/auth/me` | Current user info |
| `PUT` | `/auth/me/password` / `/auth/me/preferences` | Change password / locale preferences |
| `GET` | `/system/status` | System status (incl. `supported_locales`) |
| `GET` | `/libraries` | Accessible libraries |
| `GET` | `/library` | List media (paginated, filterable) |
| `GET` | `/library/continue` / `/library/by-status` | Continue watching / by user status |
| `GET` | `/library/:id` | Single item detail |
| `GET` | `/library/:id/episodes` | List episodes for a show |
| `GET` | `/library/jobs/:id` | Import job status |
| `POST` | `/library/import` | Trigger NFO import (admin only) |
| `GET`/`PUT` | `/media/:id/progress` | Watch progress (`{position,duration,finished}` or `{played:true}`) |
| `GET`/`PUT` | `/media/:id/status` | User status (watching/want_to_watch/watched/dropped/none) |
| `GET` | `/media/:id/stream` | Presigned stream (Range supported; signed URL, not JWT) |
| `GET` | `/media/external-players` | Detected external players (desktop runtime only; 404 in serve mode) |
| `POST` | `/media/:id/external-play` | Launch external player at saved position (desktop runtime only) |
| `GET` | `/media/:id/poster` · `/backdrop` · `/logo` | Poster / backdrop / logo (signed URL) |
| `GET` | `/admin/*` | Stats, settings, libraries, permissions, providers (admin only) |
| `GET` | `/health` · `/version` (also `/healthz`, `/readyz`) | Health check / build info |

---

## Project Structure

```
fyom/
├── cmd/fyom/              # Main entry point (--mode serve|desktop|repair)
├── configs/               # fyom.yaml only (desktop fyom-desktop.json is per-user, not committed)
├── build/                 # App icon source asset
├── packaging/           # Linux .desktop entry, macOS Info.plist, zip helper
├── docker/              # Multi-arch server image (Dockerfile + entrypoint)
├── frontend/              # Vue 3 frontend
│   ├── src/
│   │   ├── views/         # PlayerView, LibraryView, DashboardView, admin views
│   │   ├── components/    # MediaCard, MediaRow, EpisodeList, LanguageSwitcher
│   │   ├── composables/   # useLocale, useLocaleFormat, useNotifications
│   │   ├── stores/        # user, system
│   │   ├── lib/           # API client, runtime detection, resource URL normalization
│   │   ├── plugins/       # i18n
│   │   └── locales/       # json files of locales
│   └── tests/             # Vitest unit tests
├── internal/
│   ├── app/               # Runtime orchestration (serve Run, desktop runtime)
│   ├── config/            # Server config loading (koanf)
│   ├── desktop/           # In-process desktop handler + fyom-desktop.json config
│   ├── handler/           # HTTP handlers (Chi)
│   ├── middleware/        # Auth, CORS, error, permissions
│   ├── model/             # Data models
│   ├── pathguard/           # Filesystem path validation (allowed roots, symlink-safe)
│   ├── playback/          # External-player invoker (fire-and-forget)
│   ├── provider/          # MediaProvider interface + registry (Local, S3)
│   ├── repository/        # Database access layer
│   ├── service/           # Business logic (auth, import)
│   ├── version/           # Build-time version variables
│   └── server/            # HTTP server setup & graceful shutdown
├── pkg/
│   ├── errors/            # Taxonomy of 53 error codes across 9 domains
│   ├── locale/            # Supported locales validation
│   ├── logger/            # slog setup
│   ├── presign/           # HMAC-SHA256 path-bound URL signer
│   └── response/          # Standard API response envelope (error_code + message)
├── migrations/            # Embedded SQL migrations
├── scripts/             # Smoke test and helper scripts
├── test/                # Integration tests
└── Taskfile.yml           # Build, dev, test, lint, CI tasks
```

---

## Design Boundaries

### What fyom DOES:
- Import pre-organized media libraries (you point at a directory, fyom reads NFO/XML sidecar files)
- Catalog media items with metadata from those sidecar files
- Serve presigned URLs for direct streaming from source (local disk, S3, CDN)
- Provide a polished Vue 3 web UI for browsing, managing, and playing
- Provide a MyGo desktop client wrapping the same UI with external player delegation
- User management (JWT auth, RBAC, per-library access control)

### What fyom DOES NOT do (At least not in early access stage):
- Real-time transcoding (no FFmpeg on the server)
- Metadata scraping / agent lookups (no TMDB/TVDB API calls)
- Media file probing (no ffprobe)
- Live TV / DVR
- Plugin system
- Modify your media files or NFO sidecars — they are read-only inputs (at least through alpha); admin metadata edits change only the fyom catalog database and are overwritten on re-import

---

## Contributing

Contributions are welcome — especially in:

- Bug reports and edge cases, wrong behavior (Especially in NFO parsing)
- Additional locale translations (just add a JSON file + document)
- Provider implementations (More provider are considered: SMB, Webdav and so on)
- UI/UX polish (mobile responsiveness, empty states, error handling)
- Backend reliability (Robustness and resilience in handling boundary cases)

```bash
# Minimal development workflow
nix develop       # Setup nix develop environment
task build        # Build fyom binary
task dev          # Go backend with Air hot-reload
task dev:frontend      # Vite dev server (separate terminal)
task lint         # Lint code by `golangci-lint`
task test         # Go test suite
```

---

## License

fyom is licensed under the [GPL-3.0-only](LICENSE) license.

---

## Acknowledgements

- [Jellyfin](https://github.com/jellyfin/jellyfin)
- [Kyoo](https://github.com/zoriya/Kyoo)
- [Kodi](https://github.com/xbmc/xbmc)
- [mpv](https://github.com/mpv-player/mpv)
- [tinyMediaManager](https://www.tinymediamanager.org)
