# fyom — Architecture

> **Source of truth:** the code. Route registration in
> `internal/server/server.go`, configuration structs in
> `internal/config/config.go` and `internal/desktop/config.go`, domain
> types in `internal/model/`, and schema in `migrations/` override this
> document (and the README) when they disagree. Historical migration
> records in `docs/history/` (`move-tauri-to-wails.md`, `move-wails-to-mygo.md`,
> Production Phases 1–5 in `roadmap-2026-12.md`) describe past states and are
> not current architecture.

## 1. Project Identity

**Name**: fyom (For Your Own Media)
**Tagline**: A lightweight, self-hosted media catalog — no server-side
transcoding, no metadata scraping. You bring the files, we bring the
library.

fyom is a **media catalog and resource dispatcher**, not a media
server: it imports pre-organized libraries (NFO sidecars), manages
catalog/permissions/watch state, and issues time-limited signed URLs
so clients stream directly from the source (local disk, S3, or CDN).
The server never transcodes and never proxies media traffic.

## 2. Design Principles

1. **No server-side transcoding** — playback is entirely client-decoded.
2. **No metadata scraping** — assumes files are already organized and
   tagged by tools like tinyMediaManager/Kodi. fyom is a pure *importer*
   of NFO metadata.
3. **Dual-mode, one binary** — `--mode serve` (default) listens on TCP;
   `--mode desktop` opens a MyGo window and serves the same Chi router
   in-process via the `mygo://` protocol. No sidecar process, no extra
   local port in desktop mode.
4. **Single-binary deployment** — the Go binary embeds the built Vue
   frontend (`frontend/embed.go`); one binary, one SQLite file.
5. **Batteries included, but removable** — sensible defaults, minimal
   config; libraries and providers are managed in the database via the
   admin API, not in `fyom.yaml`.
6. **Source files are read-only** — fyom never modifies media files or
   NFO sidecars (at least through alpha). Catalog metadata lives only
   in fyom's database; admin metadata edits are DB-only and are
   overwritten by the next import. There is no NFO write-back.

## 3. Runtime Modes

Entry point: `cmd/fyom/main.go` for server/desktop and
`cmd/fyom-mobile/main.go` for the client-only mobile build. Flags only: `--mode` (`serve` |
`desktop` | `repair` | `backup`, default `serve`), `--db-path`,
`--log-level`, `--log-format`, repair-only `--apply` / `--library-id`,
and backup-only `--backup-path` (required). There is **no** `serve`
subcommand, no `--config` flag, and no `--no-ui` flag.

| Mode | Command | Behavior |
|------|---------|----------|
| Server (default) | `./dist/fyom [--mode serve]` | Chi router + embedded SPA on `server.host:server.port` (`0.0.0.0:27402` by default); library auto-refresh scheduler; graceful shutdown on SIGINT/SIGTERM |
| Desktop | `./dist/fyom --mode desktop` | MyGo native-UI window by default (1280×800, close-to-tray, tray Show/Quit; `internal/desktopui`, consumer and admin pages, talking to the same in-process Chi router through `internal/client`; playback via the embedded libmpv player (`arixbit/mygo-player`) with external-player fallback). `FYOM_DESKTOP_UI=web` selects the Vue-in-WebView shell instead: `internal/desktop.NewHandler` routes `/api/v1/*` to the in-process Chi router and everything else to embedded assets; playback runs in-page via Liberika with a user-operated external-player fallback (desktop only) |
-| Mobile (Android/iOS) | `task mobile:android` · `task mobile:ios` | Client of fyom servers on the same network: the client-only `cmd/fyom-mobile` entry with the fork's libmpv runtime, connecting through `internal/client`'s remote transport to one of several saved servers, with a session per server and no local library. It does not import the embedded server or web frontend (see [mobile-client.md](mobile-client.md)). Packages are debug-signed/unsigned test artifacts, not store uploads |
| Repair (one-shot) | `./dist/fyom --mode repair [--apply] [--library-id ID] [--db-path …]` | Legacy-corruption repair/backfill (`internal/service.RepairService`), **dry-run by default**; `--apply` writes fixes (path normalization, double-nested path correction verified against the filesystem, NFO sidecar backfill, duplicate-show merging with episode repointing and user-state merge, orphan-episode reassignment, title/unique-id refresh from the NFO on disk). Container-like rows are report-only. Same operation via `POST /api/v1/admin/repair`. Idempotent; re-running after apply reports zero fixable items |
| Backup (one-shot) | `./dist/fyom --mode backup --backup-path PATH [--db-path …]` | Consistent SQLite snapshot (`VACUUM INTO`, `internal/app/backup.go`), safe while the server runs; the destination must not already exist |


## 4. Technology Layer

| Layer          | Choice                              | Rationale                                      |
|----------------|-------------------------------------|------------------------------------------------|
| Language       | Go 1.27.3                           | Single binary, fast, great stdlib              |
| HTTP Framework | Chi v5                              | Lightweight, stdlib-compatible, composable     |
| Frontend       | Vue 3 + Vite 8 + TypeScript         | Lightweight, great DX, easy to embed           |
| Desktop Shell  | MyGo v1.0.0-beta.13 (pure Go, no cgo) | Native UI by default (`internal/desktopui`); Vue shell via system WebView + `mygo://` protocol when `FYOM_DESKTOP_UI=web`; window/tray |
| In-page player | `@aimessoft/liberika-web` | FFmpeg WASM demux + WebCodecs decode; SoundTouch tempo in the worker keeps pitch at trick-play rates |
| Database       | SQLite via modernc.org/sqlite       | Zero-config, file-based, no CGO dependency     |
| Migrations     | Embedded SQL runner (`migrations/`) | `0001`–`0029`, no external tooling required   |
| Config         | Koanf (defaults < YAML < env < flags) | Multi-source, struct-mapped; see §9           |
| Object storage | AWS SDK Go v2 (S3)                  | Presigned URLs, CDN host replacement           |
| Logging        | slog (stdlib)                       | Structured, performant                         |
| Linting        | golangci-lint + ESLint              | Comprehensive, configurable                    |
| Build          | Taskfile (`task build:backend` etc.) | YAML-based, cross-platform task runner        |

## 5. Project Boundaries

### What fyom DOES:

- Import pre-organized media libraries (user points at a directory or
  S3 bucket, fyom reads NFO/XML sidecar files) via a context-driven
  pipeline: filesystem snapshot → classify → parse → reconcile.
- Catalog media items (movies, TV shows, episodes) with rich metadata
  from sidecar files (Jellyfin/Kodi-compliant NFO, incl. ratings,
  unique IDs, sets, cast/guest stars, technical stream info, logos).
- Issue time-limited signed URLs for direct streaming from the source.
  `LocalProvider` serves them through presigned `/media/{id}/…`
  routes (Range support); `S3Provider` returns direct S3 presigned
  URLs. Media bytes are never proxied for S3/CDN sources.
- Provide a REST API (`/api/v1/`, see §6) and a Vue 3 web UI.
- Provide a MyGo desktop client wrapping the same UI/router, with
  fire-and-forget external-player playback.
- User management: JWT auth (bcrypt), server-verified RBAC
  (admin/user), per-library permissions, watch progress/status.

### What fyom DOES NOT do:

- Real-time transcoding (no FFmpeg on server).
- Metadata scraping / agent lookups (no TMDB/TVDB API calls).
- Trailer playback or linking from NFO `<trailer>` (parsed but
  deliberately not stored or rendered: trailer values are typically
  provider watch pages rather than direct media, and fyom never
  fetches or hotlinks remote artwork/media references).
- Media file probing (no ffprobe).
- Modify media files or NFO sidecars on disk (sources are read-only,
  at least through alpha; no NFO write-back, no layered overrides).
- Live TV / DVR.
- Plugin system.

## 6. API Contract

All endpoints under `/api/v1/` unless noted. JSON request/response
(unified envelope in `pkg/response`, with a stable `error_code` from
`pkg/errors`). Route registration: `internal/server/server.go` is
authoritative; this table is a summary.

### Public

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/health`, `/api/v1/version` | Health / build version |
| GET | `/healthz`, `/readyz`, `/version` | Diagnostics (no prefix) |
| GET | `/api/v1/system/status` | System status (`supported_locales`, …) |
| POST | `/api/v1/system/initialize` | Legacy first-run setup endpoint; not part of the normal flow (see below) |
| POST | `/api/v1/auth/register`, `/api/v1/auth/login` | Register / login (JWT) |
| GET | `/api/v1/auth/oidc/config` | OIDC availability probe (`enabled`, `display_name`) |
| GET | `/api/v1/auth/oidc/login` | Start OIDC flow (302 to provider; 404 when disabled) |
| GET | `/api/v1/auth/oidc/callback` | Provider callback; redirects to login with a one-time exchange code or a generic error flag |
| POST | `/api/v1/auth/oidc/exchange` | Redeem one-time code for a session (same payload as login) |
| POST | `/api/v1/auth/oidc/native/start` | Begin native-app flow for a loopback redirect URI; returns authorize URL + state (PKCE verifier/nonce kept server-side) |
| POST | `/api/v1/auth/oidc/native/finish` | Complete native flow with code + state; returns a session payload (same as login) |

First run has **zero users by design** — the backend generates no
admin account or password. Registration is open while zero users
exist; the first account created via `/auth/register` becomes admin
(existing `Register` role rule). Once any user exists, registration
follows the `allow_registration` setting (default closed), reported
effectively by `/system/status` (`allow_registration=true` while
zero users). There is no `/setup` route and no desktop auto-auth
session: desktop mode lands on `/login` like the browser. System
status `initialized` is derived (`userCount > 0` or the legacy
setting); the frontend treats the zero-user state as ready, not an
error.

### Authenticated (JWT Bearer; user record re-checked against DB)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/auth/me` | Current user info |
| PUT | `/api/v1/auth/me/password` | Change password |
| PUT | `/api/v1/auth/me/preferences` | Locale preferences |
| GET | `/api/v1/libraries` | Accessible libraries |
| GET | `/api/v1/library` | List media (paginated, filterable) |
| GET | `/api/v1/library/continue` | Continue-watching list. Default 20 items, newest unfinished progress first. Optional `limit` (1–100) and `show_id` (episodes of one show). |
| GET | `/api/v1/library/by-status` | Media by user status |
| GET | `/api/v1/library/jobs/{id}` | Import job status |
| GET | `/api/v1/library/{id}/episodes` | Episodes of a show |
| GET | `/api/v1/library/{id}` | Single item detail |
| GET/PUT | `/api/v1/media/{id}/progress` | Watch progress (`{position,duration,finished}` or `{played:true}`) |
| GET/PUT | `/api/v1/media/{id}/status` | User status (watching/want_to_watch/watched/dropped/none) |
| POST | `/api/v1/library/import` | Trigger import (admin only) |
| DELETE | `/api/v1/library/{id}` | Remove item from catalog (admin only) |

There is no `/auth/refresh` endpoint.

The singleton `guest` account (role `guest`, migration 0025)
enables anonymous read-only browsing when an admin turns it on in
Settings (`guest_enabled`). It is seeded disabled at startup via
`EnsureGuest`, can never password- or OIDC-login, and is excluded
from user counts (first-run/admin semantics) and from bulk library
grants. Without an Authorization header the auth middleware
injects the guest identity (401 with reason `guest_disabled`
while it is off; a bad token never downgrades to guest), and
`GET /auth/me` then returns the guest profile for frontend
probing. Guest library access resolves through the same
`library_permissions` rows as any user (grant them in the
Permissions page). All writes (progress, status, preferences,
password, external play) are rejected for guest by
`RequireNotGuest`. The generic `users.disabled` flag also blocks
login and token use for ordinary disabled accounts.

### Admin (JWT + `RequireAdmin`, under `/api/v1/admin`)

Stats, import jobs, settings (GET/PUT), media list/delete,
missing-item list/delete, libraries CRUD + `DELETE /libraries/{id}/items`
+ `POST /libraries/{id}/refresh` + `POST /libraries/{id}/check-missing`,
permissions (GET/PUT), providers CRUD, and `POST /repair` (legacy
corruption repair, dry-run unless `dry_run:false` / `--apply`).
See `registerAdminRoutes`.

### Presigned media (signed URL required, not JWT)

`RequireValidPresign` (HMAC-SHA256, path-bound) authorizes:

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/media/{id}/stream` | Media file (Range support) |
| GET | `/api/v1/media/{id}/poster` | Poster/thumbnail image |
| GET | `/api/v1/media/{id}/backdrop` | Backdrop image |
| GET | `/api/v1/media/{id}/logo` | Logo image |

## 7. Data Model

Authoritative schema: `migrations/0001`–`0029` (embedded, applied by
`internal/repository`); Go types in `internal/model/models.go`. Core
tables:

- `users` — UUID, username (unique), bcrypt password, `role`
  (admin/user), `preferred_language`.
- `media_items` — movie/show/episode catalog: title/year/rating,
  `file_path` (legacy) plus `root_path`/`primary_path`/`nfo_path`,
  poster/backdrop/logo paths, `parent_id` (episode → show),
  season/episode, `provider_id`, `library_id`, status, rich NFO
  fields (genres, studios, actors, unique IDs, set, technical stream
  info, and the 0015 Jellyfin-extension columns). Variable-length
  fields (genres/actors/unique IDs/subtitle languages/...) are stored as
  JSON strings in SQLite and filtered server-side via `json_each()`
  membership queries (see "Architecture Note — JSON Storage & the Query
  Debt" in `docs/history/roadmap-2026-12.md`).
  Multiple versions of one movie in a folder and of one episode in a
  season folder (Jellyfin-style naming) are grouped via
  `version_group_id`/`version_label`/`version_is_default` (migrations
  0023 and 0031); only the default version is list-visible, detail
  responses carry every version for source selection, and progress/
  status are canonicalized to the default version. Episode groups use a
  deterministic group id (show root + season folder + filename
  SxxEyy); multi-episode files and files without filename episode
  identity are never grouped.
- `libraries` + `library_permissions` — DB-managed libraries and
  per-library access control.
- `providers` — storage providers (`local` seeded; S3 etc. via admin API).
- `user_media_status` — per-user intent state; `watch_progress` —
  per-user playback position.
- `import_jobs` — import tracking incl. the 0017 summary fields
  (scanned/imported/updated/skipped/warnings/duration).
- `system_settings` — key/value settings (registration toggle,
  `default_locale`, per-library refresh intervals).

## 8. Directory Structure

```
fyom/
├── cmd/fyom/            # main.go (--mode dispatch), desktop.go (MyGo shell)
├── cmd/fyom-mobile/     # client-only Android/iOS entry (no server or frontend)
├── internal/
│   ├── app/             # Runtime orchestration: serve Run, DesktopRuntime
│   ├── config/          # Server config loading (koanf)
│   ├── discovery/       # mDNS advertise/browse, node identity, candidates
│   ├── desktop/         # In-process handler, static serving, fyom-desktop.json config
│   ├── handler/         # HTTP handlers (auth, media, admin, system, health)
│   ├── middleware/      # Auth (DB-backed), RBAC/permissions, presign, error, logging
│   ├── model/           # Domain types (MediaItem, User, ImportJob, NFO)
│   ├── playback/        # Lean external-player invoker (fire-and-forget)
│   ├── client/          # Go API client for the native desktop UI
│   ├── desktopui/       # MyGo native desktop UI (consumer + admin pages, embedded player)
│   ├── provider/        # MediaProvider interface + Registry (Local, S3)
│   ├── repository/      # Database access layer + migration runner
│   ├── service/         # Business logic (auth, importer pipeline, NFO parser)
│   ├── server/          # HTTP wiring, route registration, static embed serving, scheduler
│   └── version/         # Build-time version variables (ldflags)
├── pkg/
│   ├── errors/          # Error taxonomy (51 codes / 7 domains)
│   ├── locale/          # SupportedLocales single source of truth
│   ├── logger/          # slog setup
│   ├── presign/         # HMAC-SHA256 path-bound URL signer
│   └── response/        # Standard API response envelope (error_code + message)
├── frontend/            # Vue 3 frontend (embed.go embeds dist/)
├── migrations/          # Embedded SQL migrations 0001–0029
├── configs/             # fyom.yaml ONLY (see §9)
├── docs/                # This file, i18n, desktop-config, migration records
├── test/integration/    # Integration tests
├── docker/ scripts/ nix/ build/
├── Taskfile.yml         # Build/dev/test/lint/CI tasks
└── go.mod / go.sum
```

## 9. Configuration

### Server config — `configs/fyom.yaml`

The only config file committed to the repo. Loaded (when `<cfgPath>`
is empty, as in both entry points) from `configs/fyom.yaml`, falling
back to `./fyom.yaml`. Keys (struct: `internal/config/config.go`):

```yaml
server:   { host: "0.0.0.0", port: 27402, mode: "release" }
database: { db_path: "./data/fyom.db", max_open_conns: 25, max_idle_conns: 5,
            conn_max_lifetime_seconds: 300 }
auth:     { jwt_secret: "",   # empty = resolved at startup, see below
            token_expiry_hours: 24, presign_expiry_hours: 24 }
log:      { level: "info", format: "json" }
discovery: { enabled: true, name: "" }  # serve mode only; empty name = hostname
```

- Precedence implemented in code (see `config.Load` doc comment for
  the authoritative definition): built-in defaults < config file(s)
  (`configs/fyom.yaml`, then `./fyom.yaml` — later wins key-by-key)
  < `FYOM_*` environment < CLI flags (`--db-path`, `--log-level`,
  `--log-format`) applied by `app.Run` / `app.NewDesktopRuntime` in
  both modes. Env names are the key path with underscores
  (  `FYOM_SERVER_PORT`, `FYOM_LOG_LEVEL`, `FYOM_AUTH_JWT_SECRET`,
  `FYOM_AUTH_TOKEN_EXPIRY_HOURS`, `FYOM_AUTH_PRESIGN_EXPIRY_HOURS`,
  `FYOM_DATABASE_DB_PATH`, … via
  `envKeyMap`); `FYOM_DB_PATH` is a documented alias for the db path
  and wins over `FYOM_DATABASE_DB_PATH` when both are set.
- Empty `database.db_path` ⇒ `<binary-dir>/fyom.db`.
- **JWT secret**: there is no default signing secret.
  `resolveJWTSecret` (internal/app) uses the explicitly configured
  secret when set; otherwise it reuses a random secret persisted in
  the database (`system_settings.auth_jwt_secret`), generating one
  on first use. The former well-known default
  (`change-me-in-production`) is treated as unconfigured, so
  deployments still carrying it rotate to a persisted random secret
  on upgrade (one-time re-login; passwords unaffected). Set
  `FYOM_AUTH_JWT_SECRET` or `auth.jwt_secret` to manage/rotate
  explicitly; the value is never logged.
- Libraries and providers are **not** in YAML; they are DB-managed
  via `/api/v1/admin/libraries` and `/api/v1/admin/providers`.
- **LAN discovery**: when `discovery.enabled` is true, `serve` mode
  advertises `_fyom._tcp` over mDNS after its TCP listener is bound.
  The TXT record carries a protocol version, a persistent random node
  id (migration 0032), and the display name (`discovery.name`, else the
  hostname). The desktop runtime is in-process and never advertises.
  `FYOM_DISCOVERY_ENABLED=false` disables the announcement; loopback
  and point-to-point interfaces are skipped. The client shell
  (`internal/desktopui.LAN`) browses the same service from the server
  page. Phones use it for saved remote servers only; the native desktop
  shell uses the same page with a built-in "This device" entry backed
  by the embedded standalone runtime, starts there by default, remembers
  the last choice, and administers both the local runtime and a
  connected remote server. The `FYOM_DESKTOP_UI=web` fallback remains
  standalone-only. A scan only builds a candidate
  list; the user must add an entry, which probes the normal status
  endpoint before saving and connecting. On Android the
  `internal/discovery/mobileplugin` package browses with `NsdManager`
  instead of Go's raw multicast sockets, which Android 11+ cannot use
  to list interfaces. On iOS it uses Network.framework
  Bonjour (`NWBrowser`/`NWConnection`) instead of raw multicast sockets;
  the app declares `NSLocalNetworkUsageDescription` and the
  `_fyom._tcp` Bonjour service, and no separately approved multicast
  entitlement is needed. Native compilation and device QA remain
  environment-gated.


### OIDC single sign-on — `auth.oidc`

Optional single-issuer OIDC login: authorization-code flow with PKCE, ID token verified via provider discovery/JWKS (`coreos/go-oidc`). Disabled unless `enabled` is true and `issuer`/`client_id` are set; while disabled the OIDC endpoints behave as 404 and the login pages hide the SSO button. Identity is keyed by `(issuer, sub)` (migration 0024) and a successful login issues the same session JWT as password login. The callback hands the frontend a one-time exchange code, so the session token never appears in a redirect URL. The native desktop UI brokers SSO over a one-shot loopback listener (RFC 8252): `native/start` stores the PKCE verifier, nonce and redirect URI server-side keyed by state and returns the authorize URL for the system browser; the provider redirects to the loopback URI, and `native/finish` consumes the single-use state and exchanges the code for a normal session payload. Only plain loopback redirect URIs (`127.0.0.1`/`localhost`/`::1`, http, no query/fragment) are accepted.

| Key | Purpose |
|---|---|
| `issuer` | Provider discovery base URL |
| `client_id` / `client_secret` | OAuth client credentials; prefer `FYOM_AUTH_OIDC_CLIENT_SECRET` env over the file |
| `redirect_uri` | Exact callback URL registered with the provider (default: derived from the request origin, `/api/v1/auth/oidc/callback`) |
| `scopes` | Default `openid`, `profile`, `email` |
| `display_name` | Login button label suffix (default `SSO`) |
| `auto_register` | Provision a fyom user on first OIDC login (default true) |
| `link_by_verified_email` | Link an existing account when the verified email matches its username (default false) |
| `username_claim` | Claim tried first for the username (default `preferred_username`; fallback chain: email, name, subject-derived) |
| `admin_claim` / `admin_values` | Claim values that grant the admin role on provisioning |

The same keys are manageable from the Admin panel (Settings page,
OIDC section), stored in `system_settings` under `oidc_*` keys and
applied on the next login without a restart (provider discovery is
cached per issuer/client/secret). Precedence, lowest to highest:
config file, DB panel values, then `FYOM_AUTH_OIDC_*` environment
variables re-read on each resolution, so env always wins over the
panel. Settings API notes: `oidc_client_secret` is write-only
(GET returns `oidc_client_secret_configured` instead, an empty PUT
keeps the stored secret), issuer/redirect URI must be http(s) URLs,
and scopes/admin values are JSON arrays of strings in the DB.
### Desktop config — `fyom-desktop.json` (NOT in this repo)

Desktop player settings live outside the repo and outside
`fyom.yaml`. `internal/desktop.LoadConfig("")` reads only the
platform user config path (`PlatformConfigPath()`); there is no
repo-local `configs/fyom-desktop.json` fallback in the current code.

- Windows: `%APPDATA%\fyom\fyom-desktop.json`
- macOS: `~/Library/Application Support/fyom/fyom-desktop.json`
- Linux: `${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

Schema (`internal/desktop.Config`):

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

Missing file ⇒ defaults (no error). Env overrides applied after the
file, and empty values never overwrite file config:
`FYOM_EXTERNAL_PLAYER`, `FYOM_EXTERNAL_PLAYER_ARGS` (comma-separated),
`FYOM_ALLOWED_ROOTS` (OS path-list separator). There is no
`FYOM_DESKTOP_CONFIG` or `FYOM_MPV_BIN` handling in the current code.
See `docs/desktop-config.md`.

## 10. Deployment

### Single binary (default)

```bash
task build:backend                 # → dist/fyom (frontend embedded)
./dist/fyom                        # serve mode (default): :27402 + embedded UI
./dist/fyom --mode desktop         # MyGo desktop window, same binary
```

Release packages are split by variant: `fyom-server-...` archives
carry the server binary `fyom` (built without the desktop tag,
bare run defaults to serve) and `fyom-desktop-...` archives carry
the desktop binary `fyom-desktop` (desktop-tagged; bare run
defaults to desktop via executable-name dispatch in `cmd/fyom`,
and `-mode` overrides either way). The Linux `.deb` is
desktop-only, and the macOS `.dmg` bundles only the desktop
`.app`.

The Go binary embeds the built Vue frontend via `//go:embed` in
`frontend/embed.go`. One binary, one SQLite file — no separate
frontend deployment needed. There is no API-only/`--no-ui` mode:
serve mode always registers the embedded static routes.

### Docker / packaging

See `docker/Dockerfile` and `task build:docker` (BuildKit required;
the Taskfile auto-provisions the buildx plugin from the Nix store
when missing). The image is **multi-arch** (`linux/amd64` +
`linux/arm64`): the `build-docker` workflow pushes a multi-arch
manifest to GHCR and, on tags, per-arch image tarballs
(`fyom-<tag>-linux-{amd64,arm64}.tar.gz`). The Dockerfile
cross-compiles from `$BUILDPLATFORM` stages (frontend + Go build
run natively; only the Alpine runtime stage is target-arch), and
server builds use `-tags server` with the MyGo shell gated behind
the `desktop` build tag (`cmd/fyom/desktop.go`), yielding a
statically linked binary suitable for the Alpine runtime. Desktop
release artifacts are built by the `build-desktop` workflow and
staged into tagged GitHub Releases:

| Artifact | Task | Produced by |
|---|---|---|
| Linux server tarball (`fyom-server-VERSION-linux-ARCH.tar.gz`, binary `fyom`; ARCH is amd64/arm64) | `FYOM_VARIANT=server task build:tarball` | nix CI job (cross-compiled, CGO off) |
| Linux desktop tarball (`fyom-desktop-VERSION-linux-ARCH.tar.gz`, `fyom-desktop` + desktop entry + icon) | `FYOM_VARIANT=desktop task build:tarball` | nix CI job (cross-compiled, CGO off) |
| Linux desktop `.deb` (`fyom-desktop-VERSION-linux-ARCH.deb`, `/usr/bin/fyom-desktop` + desktop entry + icon) | `task package:linux:deb` (needs `dpkg-deb`, in the Nix shell) | nix CI job (cross-compiled, CGO off) |
| macOS server zip (`fyom-server-VERSION-macos-ARCH.zip`, bare `fyom` binary) | `task package:macos:server` | Linux CI job (cross-compiled, CGO off) |
| macOS desktop zip + dmg (`fyom-desktop-VERSION-macos-ARCH.zip/.dmg`, `fyom.app` bundle) | `task package:macos:app` | Linux CI job (cross-compiled, CGO off; dmg only when a packager is available) |
| Windows zips (`fyom-server-VERSION-windows-ARCH.zip` / `fyom-desktop-VERSION-windows-ARCH.zip`, one binary each; ARCH is x64/arm64) | `FYOM_VARIANT=... task package:windows:zip` | Windows CI job (x64 native, arm64 cross-compiled, CGO off) |

Artifact file names embed `VERSION` (Taskfile var, from the git tag
in CI; `.deb` versions are normalized to start with a digit).
Bundles are currently **unsigned** (no code signing/notarization —
Gatekeeper/SmartScreen warnings expected; tracked in
[ROADMAP](ROADMAP.md) under "Desktop").

### Secure deployment expectations

fyom ships no built-in TLS and no token revocation list; deployment hardening is the operator's responsibility.

- **Exposure level**: the desktop app binds no TCP port (in-process handler), so its trust boundary is the local OS user. Serve mode binds the configured host and port (default 0.0.0.0:27402 from `configs/fyom.yaml`): treat LAN exposure as trusted-network only, and never expose a plain-HTTP instance to the public internet. Serve mode also announces its name and port via mDNS by default; a discovered node is only a candidate address, not a trusted identity, and clients still perform the normal reachability check and login.
- **TLS and reverse proxies**: terminate HTTPS at a reverse proxy (for example Caddy or nginx) in front of serve mode. This is also required for in-page playback, which needs a secure context (localhost or HTTPS). Preserve the Authorization header, disable proxy caching for `/api/`, and allow Range requests and long timeouts so local-provider streaming through fyom keeps working.
- **Auth boundaries**: browser sessions are stateless JWTs (access token 24h by default) rechecked against the DB on every request, so deleted users and role changes take effect immediately; password changes do not revoke existing tokens. Rotating `FYOM_AUTH_JWT_SECRET` invalidates every session at once. The desktop runtime trusts the local OS user, and external playback is desktop-only (a server host never launches a player on a client's request).
- **Data safety**: back up with `./dist/fyom --mode backup --backup-path PATH` (a consistent `VACUUM INTO` snapshot, safe while the server runs; the destination must not already exist). Protect read permissions on the database file and `configs/fyom.yaml`: the DB contains password hashes and the persisted JWT secret when none is configured.
