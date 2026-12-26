<div align="center">
<br />

# fyom - *For Your Own Media*

**A lightweight, self-hosted media catalog — no transcoding, no scraping, no fuss.**

[![License](https://img.shields.io/badge/LICENSE-GPL--3.0--only-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/Status-Stable-green.svg)]()
[![Go](https://img.shields.io/badge/Go-v1.27+-00add8.svg?logo=go)](https://go.dev)
[![Vue](https://img.shields.io/badge/Vue-v3-42b883.svg?logo=vuedotjs)](https://vuejs.org)
[![MyGo](https://img.shields.io/badge/MyGo-blue)](https://github.com/egoist/mygo)

</div>

---

> ✅ **Current Release**
>
> fyom `v26.12.26` is the latest release, published on 2026-12-26.
> The first formal release was `v26.12.24` (2026-12-24).
>
> Core features are working; expect rough edges, breaking changes, and missing polish as development continues.
>
> If something breaks, open an issue — you're helping build this thing.

---

## What Is fyom?

**fyom is not a media server — it's a media catalog and resource dispatcher.**

Your media files are already organized. Your NFO metadata is already tagged. fyom respects that. It doesn't transcode. It doesn't proxy. It doesn't scrape. It catalogs what you have and hands your media player a time-limited, signed URL to stream directly from the source.

The result? A beautiful, snappy library interface that lets you decide **what to watch in under 3 seconds** — and then actually watches it.

**Two modes, one binary:**

- **Server/Headless** — `./dist/fyom` (default `--mode serve`), browser opens `http://your-server:27402`, done.
- **Desktop** — MyGo native UI in a native window by default (consumer and admin pages, no WebView; built-in libmpv-based player with subtitle/audio track selection, external player one click away). The desktop app runs standalone by default and can also add and switch to fyom servers on the network from the same shell; set `FYOM_DESKTOP_UI=web` for the standalone-only Vue-in-WebView shell (the same UI as the browser, in-page Liberika playback where supported).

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
| Desktop | MyGo   | Pure Go (no cgo), native UI by default (Vue system-webview shell via `FYOM_DESKTOP_UI=web`), window/tray lifecycle |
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
- Media detail pages: immersive backdrop, labeled details (genres, directors, writers, studios, countries, tags, per-source ratings), cast photos with localized actor thumbs, guest stars, external ID links (IMDb/TMDB/TVDB), technical metadata
- Logo rendering (clearlogo.png / logo.png auto-discovery)
- Multiple versions of the same movie (Jellyfin-style) with a version picker on detail/play pages

**Playback**
- Liberika (WASM) in-browser player: raw MKV via FFmpeg WASM demux + WebCodecs decode, ASS subtitles/fonts via libass (serve/browser modes); pitch-preserving trick-play rates via SoundTouch tempo in the worker (`@fyom-org/liberika-web`, the fyom-org fork build of liberika)
- Episode binge flow: player auto-advances to the next episode on end, with prev/next episode buttons in both the player controls and the episode detail page
- Touch gestures on the player canvas: a horizontal swipe seeks (preview while dragging, committed on release), left-half vertical swipe adjusts brightness (dimming overlay), right-half adjusts volume, long-press temporarily boosts playback speed; fullscreen on handhelds hides the system bars, locks landscape, runs the video under the cutout and carries over to the next episode
- Mouse wheel or touchpad scrolling over the desktop player adjusts the volume
- Desktop playback: the native desktop UI plays local files and streamed (S3) sources in the built-in libmpv-based player (subtitle/audio track selection, chapters, resume write-back) and can open any item in a detected external player (mpv/VLC-class) with the saved resume position instead; the `FYOM_DESKTOP_UI=web` shell falls back to the external player when its WebView lacks WebCodecs (e.g. Linux WebKitGTK) or the codec is unsupported — desktop runtime only, never launched by a server host
- Capability probe (Worker + OffscreenCanvas) diagnoses in-page playback support up front instead of failing mid-stream
- Presigned URLs (HMAC-SHA256, path-bound signatures) — works with S3, local disk, CDN
- Watch progress tracking with auto-status transitions (none → watching → watched)

**Access Control**
- JWT authentication with bcrypt password hashing
- RBAC: Admin / User roles enforced server-side (no client-side role storage)
- Per-library access control with practical UI
- Optional OIDC single sign-on (browser mode, the web desktop shell, and the native desktop UI via loopback callback — config `auth.oidc`, see docs/ARCHITECTURE.md Section 9)
- Optional read-only guest browsing (disabled by default; admin enables it in Settings and grants libraries in Permissions; both login pages offer a guest entry when enabled)
- RBAC route guards verified via API on every admin navigation
- First-run self-registration: with zero users, `/register` is open
  and the first registered account becomes admin

**Import Pipeline**
- Context-driven scan pipeline: filesystem snapshot → classify → parse → reconcile, with pre-parse signatures that skip NFO reads for unchanged non-versioned candidates
- Batched commits make ordinary media visible during scans; Web and native Libraries refresh loaded cards while imports are active and reconcile once more on completion
- Re-import idempotent (INSERT OR IGNORE with stable show IDs)
- Grouping/container directory traversal
- Import job progress with real-time polling (scaleX progress bar)
- Auto-refresh schedules (manual / hourly / 6h / daily / weekly)

**Admin**
- Dedicated `/admin` layout (visually decoupled from user experience)
- System health overview with responsive metrics, import/storage status, and confirmed clearing of finished import history while preserving active jobs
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
- Native UI (`internal/desktopui`) talks to the embedded standalone runtime through the in-process Chi router (`internal/client.NewInProcess`) and to saved remote servers over HTTP; no WebView, no sidecar process, no local TCP port for local mode; `FYOM_DESKTOP_UI=web` keeps the standalone WebView shell served in-process via the `mygo` protocol scheme
- Web shell requests stay same-origin at `mygo://localhost/` (web shell only)

**Security**
- Role removed from localStorage entirely — all admin checks use Pinia store populated server-side
- CORS middleware for desktop WebView (chi preflight fix)
- Strict static asset fallback (no HTML for 404s on assets)
- Immutable cache for hashed assets, `no-cache` for HTML

### 🚧 What's Coming

- See [ROADMAP](docs/ROADMAP.md) for planned work and
  [CHANGELOG](docs/CHANGELOG.md) for shipped changes
- Mobile clients are out: the Android and iOS apps connect to a fyom
  server on the same network; since `v26.12.24` mobile packages are
  client-only (no embedded server or web frontend)

---

## Quick Start

### Prerequisites

- **Go** 1.27+
- **Bun** (package manager & script runner; provided by `nix develop`) + **Node.js ≥26** (some build scripts call `node` directly)
- **MyGo desktop prerequisites** (Linux only): GTK 4 (`nix develop` provides it; WebKitGTK 6.0 only for the `FYOM_DESKTOP_UI=web` shell; packaged desktop builds bundle a self-contained libmpv runtime, and for source runs `task desktop:mpv-lib` downloads the pinned bundle into `.mygo/native` — otherwise playback falls back to the external player)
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

For a server that other devices reach over the network, put it behind
HTTPS (a reverse proxy with a trusted certificate). Over plain HTTP the
session token travels in request headers, so keep HTTP to a trusted LAN
or VPN.

### Desktop Mode

```bash
# Build the MyGo desktop binary (same binary; --mode desktop opens the window)
task build:desktop

# Run it (native UI by default; FYOM_DESKTOP_UI=web for the Vue WebView shell)
./dist/fyom --mode desktop

# Dev: native UI by default (embedded frontend only needed for the web shell)
# (for frontend HMR use dev:frontend + dev:backend in browser mode)
task dev:desktop          # native UI
task dev:desktop:web      # Vue WebView shell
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

### Mobile

Tagged releases include mobile packages built from the same Go app (first
shipped in `v26.12.20-alpha-12`):

| Platform | Assets |
|---|---|
| Android phones (arm64-v8a) | `fyom-android-VERSION-arm64-v8a.apk` |
| Android emulators (x86_64) | `fyom-android-VERSION-x86_64.apk` |
| Google Play | `fyom-android-VERSION.aab` (both ABIs; Play serves per device) |
| iOS arm64 | `fyom-ios-VERSION.ipa` |

On a phone-width window the same UI switches to a compact layout: a top
bar with a back button, Home/Library/Profile/Admin tabs at the bottom, and
player settings in a bottom sheet. In the player, a horizontal swipe
seeks, a vertical swipe on the left half dims the picture, a vertical
swipe on the right half changes the volume, and a long press plays faster
until released. Fullscreen hides the system bars, turns the phone on its
side and runs the video under the cutout, with the controls padded clear
of it; a tap reveals the controls and a quick second tap pauses or
resumes, the next episode opens fullscreen too, and Back leaves
fullscreen before it leaves the player.

The mobile apps are LAN clients: they keep a list of fyom servers, each
with its own session, and libraries are created and scanned on the
server rather than on the device (see
[docs/mobile-client.md](docs/mobile-client.md)). Because "play in an
external player" starts a program on the server's machine, the server
answers it only for local callers; the phone hands the stream address to
an app on the phone instead, through **Copy stream URL** and **Open in
another app** in the player's settings sheet (and in the fallback view).

They target Android 8.0 (API 26) and iOS 17.0; session tokens are kept in
the platform credential store (Android Keystore, iOS Keychain). Plain
HTTP is for a trusted LAN; over HTTPS a public certificate needs nothing
extra, and a self-signed one needs the per-server **Allow a self-signed
certificate** option.

The Android APKs are signed with the debug key and the iOS package is unsigned: they are for sideloading and testing, not store uploads. Install the `arm64-v8a` APK on phones (about half the universal size); the `x86_64` APK is for emulators. Build them locally with `task mobile:android` (Android SDK/NDK + JDK 17 + jq) or a single ABI with `task mobile:android:arm64` / `task mobile:android:x86_64`; `task mobile:ios` needs macOS + Xcode. All bundle the pinned libmpv runtime.

### Docker

Multi-arch server image (linux/amd64 + linux/arm64):

```bash
docker run -d --name fyom -p 27402:27402 -v fyom-data:/app/data ghcr.io/fyom-org/fyom:TAG
```

Data persists in the `/app/data` volume (SQLite at `/app/data/fyom.db`); open `http://localhost:27402/` and register the first account as admin. Release tags also attach per-arch image tarballs (`fyom-TAG-linux-ARCH.tar.gz`). See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) Section 10.

### Nix

Run fyom without installing it:

```bash
nix run github:fyom-org/fyom
```

Then visit <http://localhost:27402/> and register the first account (it automatically becomes admin). Data defaults to `./fyom.db` in the current directory when the binary directory is not writable (e.g. the Nix store); set `FYOM_DATABASE_DB_PATH` (or other `FYOM_*` variables) to relocate it.

### NixOS flake

Add this to `inputs` in `flake.nix`:

```nix
# flake.nix
inputs = {
  fyom = {
    url = "github:fyom-org/fyom";
    inputs.nixpkgs.follows = "nixpkgs";
  };
};
```

Then import the module in your `nixosSystem` modules:

```nix
# flake.nix
outputs = { self, nixpkgs, fyom, ... } @ inputs:
  nixpkgs.lib.nixosSystem {
    specialArgs = {
      inherit inputs;
    };
    modules = [
      inputs.fyom.nixosModules.default
      ./fyom.nix
    ];
  };
```

Create `fyom.nix` with your configuration:

```nix
# fyom.nix
{ inputs, ... }: {
  nixpkgs.overlays = [inputs.fyom.overlays.default];
  services.fyom = {
    enable = true;
    openFirewall = true; # optional; opens settings.server.port (default 27402)
    environmentFile = "/run/secrets/fyom.env"; # FYOM_AUTH_JWT_SECRET etc.
    settings = {
      server.port = 27402;
    };
  };
}
```

Then rebuild your system:

```bash
sudo nixos-rebuild switch --flake .#your-host
```

Visit <http://localhost:27402/> and register the first account.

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
  db_path: "./data/fyom.db" # empty = <binary-dir>/fyom.db (working-directory fallback when unwritable, e.g. Nix store); override with --db-path or FYOM_DB_PATH
  max_open_conns: 25
  max_idle_conns: 5
  conn_max_lifetime_seconds: 300

auth:
  jwt_secret: "" # empty = auto-generated random secret persisted in the database on first startup
  token_expiry_hours: 24
  presign_expiry_hours: 24

log:
  level: "info"
  format: "json"
```

Libraries and storage providers are **not** declared in YAML — they
are DB-managed via the admin UI/API (`/api/v1/admin/libraries`,
`/api/v1/admin/providers`).

Precedence: defaults < config file < `FYOM_*` env vars
(e.g. `FYOM_SERVER_PORT`, `FYOM_AUTH_JWT_SECRET`,
`FYOM_DATABASE_DB_PATH`, `FYOM_AUTH_PRESIGN_EXPIRY_HOURS`,
`FYOM_LOG_LEVEL`; `FYOM_DB_PATH` is an alias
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
| `GET` | `/media/external-players` | Detected external players (desktop runtime only, and only for a caller on the host; 404 otherwise) |
| `POST` | `/media/:id/external-play` | Launch external player at saved position (desktop runtime only, local callers only) |
| `GET` | `/media/:id/poster` · `/backdrop` · `/logo` · `/actor-thumb` | Poster / backdrop / logo / actor thumb (signed URL) |
| `GET` | `/admin/*` | Stats, media, settings, libraries, permissions, providers (admin only) |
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
├── docs/                # Architecture, roadmap, changelog and translations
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
│   ├── client/            # Go API client shared by the native desktop UI
│   ├── desktopui/         # MyGo native desktop UI (consumer + admin pages)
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
- Provide a MyGo desktop app with native UI (default) or the same Vue UI in a WebView shell, with external player delegation
- User management (JWT auth, RBAC, per-library access control)

### What fyom DOES NOT do (At least for now):
- Real-time transcoding (no FFmpeg on the server)
- Metadata scraping / agent lookups (no TMDB/TVDB API calls)
- Media file probing (no ffprobe)
- Live TV / DVR
- Plugin system
- Modify your media files or NFO sidecars — they are read-only inputs (for now); admin metadata edits change only the fyom catalog database and are overwritten on re-import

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
