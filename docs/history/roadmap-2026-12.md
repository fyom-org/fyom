# fyom — Roadmap Archive (through 2026-12)

> **Historical record.** This is the completed portion of the roadmap as of
> `v26.12.16-alpha-10`, retained for traceability. It describes past states;
> where it conflicts with the code or with [docs/ARCHITECTURE.md](../ARCHITECTURE.md),
> those win. Current plans live in [docs/ROADMAP.md](../ROADMAP.md) and
> shipped changes in [CHANGELOG.md](../CHANGELOG.md).
> Section numbers (9.x, Production Phase N) are kept verbatim because other
> documents reference them.

---

# MVP: The Action-Oriented Media Center

The goal of the MVP is to deliver an immersive media experience with
professional-grade library management. Users decide "what to watch" within
3 seconds. Admins have full control over library organization, content
lifecycle, and access permissions. Every media item carries both physical
state (where did I stop?) and emotional state (do I still care?), enriched
by deep, Kodi-compliant metadata.

## Phase 1: Core Foundation & Auth ✅

- [x] Login flow (JWT auth, form validation)
- [x] Setup Wizard (first-run admin creation + library creation + registration toggle)
- [x] Main layout (header, sidebar, content area)
- [x] Job status polling component
- [x] RBAC (Admin/User roles, RequireAdmin middleware)
- [x] S3-style Presigned URLs for all media resources (HMAC-SHA256, path-bound signatures)

## Phase 2: Media Catalog & Provider Architecture ✅

- [x] Library list view (dark-themed poster wall grid)
- [x] NFO Parser (Kodi/tinyMediaManager XML format for Movies, Shows, Episodes)
- [x] Detail page for individual media items (backdrop, metadata, overview)
- [x] Show → Episodes hierarchy navigation
- [x] Native HTML5 video player (autoplay, fullscreen, seek via Range requests)
- [x] Search, Type Filter & Sort (Debounced input, AbortController, CASE WHEN SQL)
- [x] `MediaProvider` interface & Registry (concurrency-safe, graceful degradation)
- [x] `LocalProvider` implementation (wraps presign.Signer, SupportsRedirect → false)
- [x] `ImportFS` abstraction (ReadDir, Open, Exists, Join)
- [x] `LocalImportFS` implementation (wraps os.ReadDir, os.Open, os.Stat)
- [x] Season 0 serialization fix (*int + omitempty pattern for JSON zero-values)

## Phase 3: Cloud Native & S3 Storage ✅

- [x] `S3Provider` implementation (AWS SDK v2 presigned URL generation)
- [x] `S3ImportFS` implementation (ListObjectsV2 with delimiter, GetObject, HeadObject)
- [x] Import from S3 bucket (read NFO from object storage, catalog metadata locally)
- [x] CDN integration (replaceCDNHost swaps S3 host for CDN while preserving signatures)
- [x] Admin Provider CRUD API (`/api/v1/admin/providers`)
- [x] Provider config persistence (providers table, factory pattern)

## Phase 4: The 3-Second Experience ✅

- [x] Dashboard View as default landing page
- [x] "Continue Watching" row (horizontal scroll, always first)
- [x] "Recently Added" row (horizontal scroll, freshness)
- [x] `MediaRow.vue` component (unified horizontal scroll paradigm, CSS scroll-snap)
- [x] Enhanced `MediaCard` (year, type badge, progress bar, hover preview)
- [x] Watch progress tracking (position, duration, finished, 10s fire-and-forget)
- [x] Visually dominant "▶ Play" button, collapsed overview/episodes, resume state

## Phase 5: Admin Control Hub ✅

- [x] Dedicated `/admin` layout (visually decoupled from user experience)
- [x] Content/Admin route decoupling (RBAC route guards, server-side role verification)
- [x] System Health Panel (library stats, import job history, storage distribution)
- [x] Provider management page (CRUD, enable/disable toggle)
- [x] Settings page (registration toggle, system configuration API)
- [x] Metadata editing (PUT /admin/media/:id, inline edit on detail page for admins)
- [x] User management (list, promote/demote, delete, last-admin protection)
- [x] Import progress UI (real-time polling with scaleX progress bar)

## Phase 6: Library Management & Access Control ✅

- [x] `libraries` table + `media_items.library_id` (migration, backfill)
- [x] Admin CRUD API for libraries (`/api/v1/admin/libraries`)
- [x] Admin Libraries page (create, delete, refresh, check-missing, auto-refresh schedule)
- [x] "local" provider accepted as built-in; Setup wizard creates first library
- [x] Content Lifecycle (cascade/orphan delete, INSERT OR IGNORE refresh, missing detection)
- [x] Per-Library Access Control (`library_permissions`, auto-grant, matrix UI)
- [x] Library-Aware Browsing (sidebar switcher, filtered grid, library tags)

## Phase 7: User Status & Intent ✅

- [x] `user_media_status` table (watching, want_to_watch, watched, dropped, none)
- [x] Status API endpoints (PUT/GET status, GET by-status)
- [x] Auto-transition: none/want → watching on play; → watched on finish (respects dropped)
- [x] Status in API responses (bulk attachment per page)
- [x] MediaCard status icon (top-left, colored circle, click to cycle)
- [x] Status filter in LibraryView (colored buttons)
- [x] Status toggle on detail page (with clear option)
- [x] Dashboard "Want to Watch" row (Continue → Want → Recent)

## Phase 8: Rich Metadata & NFO Compliance ✅

### 8.1 NFO Parser & Data Model ✅

- [x] Kodi-standard `<ratings>` block (child `<value>/<votes>`, named rating sets)
- [x] `<uniqueid type="...">` multi-source ID parsing (new Kodi format)
- [x] Old-format ID fields: `<imdb_id>`, `<tvdbid>`, `<tmdbid>`, `<id>` (classic Kodi)
- [x] `<set>` support (franchise/collection grouping pointer, with `<overview>`)
- [x] Multi-episode NFO file support (`ParseEpisodeNFOs` — splits on
      `<episodedetails>`, single-episode fallback)

- [x] Deep metadata fields: genres, studios, mpaa, tagline, outline, premiered,
      set_name, directors, credits, tags, countries

- [x] Actor extraction from `<actor>` blocks (name, role, type, sortorder, thumb)
- [x] Technical stream metadata from `<fileinfo>`
      (video codec/res/fps, audio codec/channels/lang, subtitle lang list)

- [x] JSON string storage in SQLite for variable-length arrays/objects
      (MVP trade-off; query debt resolved via `json_each()` - see Architecture Note below)

- [x] `actorsToJSON`, `uniqueIDsToJSON`, `subtitlesToJSON`, `stringsToJSON`
      helpers in importer

- [x] `NFOActor.Type` field — distinguishes Actor/GuestStar/Producer/Director/Writer
- [x] `NFOActor.SortOrder` xml tag corrected to `xml:"sortorder"`
- [x] `NFOVideo.Aspect` changed from float64 to string (Kodi format: `"16:9"`)
- [x] `logo_path` column — logo.png/clearlogo.png discovery during import, presigned URL serving

- [x] **Jellyfin NFO spec compliance** — full movie metadata alignment:
      `<sortname>`, `<releasedate>`, `<enddate>`, `<customrating>`,
      `<collectionnumber>`, `<language>`, `<countrycode>`,
      `<dateadded>`, `<lastplayed>`, `<playcount>`, `<userrating>`,
      `<displayorder>`, `<set><overview>`

- [x] 13 new DB columns (migration 0015): `set_overview`, `language`, `country_code`,
      `custom_rating`, `collection_number`, `end_date`, `release_date`,
      `display_order`, `original_title`, `user_rating`, `date_added`,
      `last_played`, `playcount`

- [x] All new fields mapped in `applyMovieNFOFields()` importer
- [x] All new fields exposed in `MediaItemResponse` API
- [x] Admin handler queries updated to use `MediaColumns` constant
      (prevents column-count mismatch on SELECT/Scan)

- [x] Frontend: movie detail page shows original title, language, country code,
      custom rating, release/end dates, play count, user rating, collection/set info

---

### 8.2 Import Pipeline: Normalization ✅

- [x] Title safety: `if nfo.Title != "" { item.Title = nfo.Title }`
      across all media types

- [x] ID merge: old-format fields folded into `UniqueIDs` slice, deduped
      (precedence: `<uniqueid type="...">` > old-format fields)

- [x] Episode `BackdropPath` set to thumbnail path for backdrop rendering
- [x] `FindLogoPath()` — discovers logo.png in show/movie directories

- [x] **NFO file selection fix** — `findMovieNFO()` now prefers `movie.nfo`
      (Kodi/Jellyfin standard) over per-episode NFO files in the same directory.
      Previously, alphabetically-first `.nfo` was selected, causing movie titles
      to be set to per-episode filenames when both `movie.nfo` and per-episode
      NFO files coexisted.

---

### 8.3 API Response Layer ✅

- [x] `ActorResponse` struct (`name`, `role`, `type`, `sort_order`, `thumb`)
- [x] `decodeActors` — filters to `type=Actor`/`""`,
      sorts by `sortorder`, limits to 6

- [x] `decodeGuestStars` — filters to `type=GuestStar`,
      sorts by `sortorder`, limits to 12

- [x] `GuestStars []ActorResponse` as distinct field in `MediaItemResponse`
- [x] `LogoURL` on Provider interface; `logo_url` in `MediaItemResponse`
- [x] All extended metadata fields exposed in `MediaItemResponse`

---

### 8.4 Frontend Metadata Display ✅

- [x] Genre tag pills, MPAA badge, tagline on detail page
- [x] Cast section with avatar-initial circles (filtered to Actors only)
- [x] GuestStars section on episode detail pages
- [x] Client-side genre filter row in `LibraryView`
- [x] Logo image rendering on media detail page
      (replaces text title when present)

- [x] Full-viewport immersive backdrop with deep blur and gradient overlay

---

### 8.5 Episode Detail UX ✅

- [x] Episode row title in `EpisodeList`
      is a router-link → `/media/:episode_id`

- [x] Detail page renders `type=episode` context:
      episode plot, S×E label, aired date, individual rating

- [x] GuestStars section on episode detail
- [x] `"← Back to show"` contextual link on episode detail pages
- [x] Episode backdrop rendered from episode thumbnail

---

### 8.6 Security Hardening ✅

- [x] Role removed from localStorage entirely —
      all admin checks use Pinia store populated server-side
      via `/auth/v1/auth/me`

- [x] Router guard verifies admin role via API call
      on each admin navigation

- [x] `isAdmin` computed in Pinia store
      derived from in-memory user object

- [x] Login page style unified with register page
      (dark card layout)

---

### 8.7 Admin UX Improvements ✅

- [x] `/admin/import` page removed —
      functionality fully superseded by Libraries page
      (create + refresh with live JobStatus progress)

- [x] Auto-refresh schedule selector per library
      (manual/hourly/6h/daily/weekly)

- [x] Server-side scheduler goroutine checks every 60s
      and triggers overdue refreshes

- [x] Admin Media view:
      episodes grouped under parent shows (expandable),
      movies standalone

- [x] Settings save fixed
      (axios 204 No Content response handling)

- [x] Library page empty-state flash eliminated
      (loading guard fix)

---

### 8.8 Static Asset Serving ✅

- [x] **embed FS serving** —
      replaced `http.ServeFile`
      (which internally uses `os.Open` and is unaware of `embed.FS`)
      with `fs.ReadFile(web.Dist, ...)` + direct response streaming.
      This was the root cause of static asset 404s.

- [x] **Content-Type detection** —
      MIME type is now derived from the original asset filename
      (e.g. `.css`, `.js`) instead of compressed filenames
      (`.css.br`, `.js.gz`) which previously caused invalid MIME responses.

- [x] **Compression negotiation** —
      brotli → gzip → raw fallback chain,
      all served directly from embed FS with correct
      `Content-Encoding` and `Vary: Accept-Encoding` headers.

- [x] **HEAD support** —
      added explicit `HEAD` route handling
      (chi `r.Get()` alone does not handle HEAD),
      fixing CSS preload failures and browser asset probing.

- [x] **Cache-Control policy** —
      versioned `assets/*` use immutable long-term caching,
      HTML uses `no-cache`,
      404 responses use `no-store`.

- [x] **Strict static asset fallback** —
      requests under `assets/` never fall back to SPA `index.html`;
      missing assets now correctly return 404,
      preventing CSS preload requests from receiving HTML.

- [x] **Strict non-asset file handling** —
      requests for non-SPA files with extensions
      (`favicon.ico`, `robots.txt`, `manifest.webmanifest`, etc.)
      now return proper 404s instead of incorrectly falling back
      to `index.html`.

- [x] **Immutable cache scope fix** —
      immutable caching now applies only to hashed files under `assets/`,
      preventing accidental long-term caching of `index.html`.

- [x] **auth_test.go build fix** —
      added missing `libPermRepo` argument
      to `NewAuthService`.

---

### 8.9 Multiple Versions (Jellyfin-style)

- [x] **Grouping at import** - video files in one movie folder whose
      names begin with the folder name plus separator and label (or
      the exact folder name) become versions of one movie (migration
      0023: `version_group_id` / `version_label` / `version_is_default`;
      versions stay individual `media_items` rows). Presentation order
      is descending resolution, then alphabetical; the first version
      is the default. Non-matching files keep the legacy single-file
      behavior. Re-import is idempotent and stale defaults are demoted.

- [x] **Listing visibility** - only the default version appears in
      listings, facets, by-status and continue-watching.

- [x] **Selection UX** - detail responses carry `versions[]` (label,
      resolution, codec, stream URL); the detail page shows a
      selectable version list and Play targets the selected version.
      Progress and status canonicalize to the default version
      server-side.

- [ ] Episode multiple versions (movies only today; Jellyfin groups
      same-episode files in a season folder the same way).

- [ ] In-player version switching (selection happens on the detail
      page today).

---

## Architecture Note — JSON Storage & the Query Debt (Resolved)

Genres, actors, and other variable-length fields remain stored as JSON
strings in SQLite (no join tables). Server-side filtering uses SQLite
`json_each()` (the bundled modernc.org/sqlite ships JSON1):

- `GET /api/v1/library` accepts membership filters `genre`, `studio`,
  `country`, `director`, `credit`, `tag`, `subtitle_language`, `actor`
  (matched on `actors[].name`, any credit type), and `unique_id`
  (`provider:value`, e.g. `imdb:tt0816692`). Matching is trimmed,
  case-insensitive exact; multiple filters are ANDed. NULL, empty,
  malformed, or wrong-type JSON never matches and never fails the query
  (safe-array guards in `internal/repository/media_paged.go`).
- `GET /api/v1/library/genres` returns the distinct genre facets under
  the same library/type/query scoping (the genre filter itself ignored),
  so the frontend no longer derives facets or filters from the loaded
  page. The old client-side genre filter (loaded-page only, incomplete
  facets, wrong totals) was removed from LibraryView.

Join tables were considered and rejected for now: personal catalogs are
small enough that a `json_each()` EXISTS scan over the already
library/type-filtered set is cheap, and dual storage would need
trigger- or app-level sync on every write path for no measured benefit.
Revisit only if latency at real catalog sizes demands it. FTS5 (still a
later phase) owns free-text search; membership filtering does not
replace it.

## Phase 9: Stabilization & Release Readiness

### 9.1 Static Asset & Build Reliability ✅

- [x] Add regression tests for embedded static asset serving
      (`index.html`, JS, CSS, `.br`, `.gz`, missing assets)

- [x] Verify `HEAD` and `GET` behavior for all static asset types
      (`.js`, `.css`, `.html`, `.svg`, `.json`, `.ico`)

- [x] Add smoke test script for production bundle:
      - `/`
      - `/assets/index-*.js`
      - `/assets/*.css`
      - brotli response
      - gzip response
      - missing asset 404
      - SPA route fallback

- [x] Ensure `index.html` always uses `Cache-Control: no-cache`

- [x] Ensure hashed `assets/*` always use
      `Cache-Control: public, max-age=31536000, immutable`

- [x] Ensure missing static files return `404` with `Cache-Control: no-store`

- [x] Add build artifact verification:
      - no `.map` files in production bundle
      - `.br` and `.gz` exist for compressible assets
      - `index.html` references files that exist in `dist/assets`

- [x] Document embed FS serving rules:
      - never use `http.ServeFile` for embed FS
      - MIME type based on original filename
      - compression path separate from logical request path

- [x] **BUG FIX: static asset MIME type for `.webmanifest`**
      `detectContentType` did not recognize `.webmanifest` and returned
      `application/octet-stream` instead of `application/json`.
      Fixed by treating `.webmanifest` as JSON in the static asset
      content type switch in `internal/server/server.go`.

- [x] **Frontend toolchain baseline: Bun + Node 26**
      migrated the frontend package manager from pnpm to Bun 1.4.4
      (`frontend/bun.lock` committed; Taskfile/CI/Docker/Air and the
      Nix shell use Bun) and raised the Node baseline to `>=26`
      (`engines.node`, `@types/node` 26, Nix `nodejs_26`)

- [x] **Update all frontend npm dependencies to latest**
      majors landed together: Pinia 4, Vitest/@vitest/browser 5,
      jsdom 31, Vite 8.4, ESLint 10.16, TypeScript 7 via the official
      side-by-side layout (`typescript` → `@typescript/typescript6`
      for typescript-eslint, `@typescript/native` providing the
      TS 7 `tsc`), and Vitest browser mode migrated to the
      `@vitest/browser-playwright` provider. Playwright
      (`playwright`, `playwright-core`, `@playwright/test`) stays
      exact-pinned to the nixpkgs `playwright-driver` version
      (currently 1.64.1) so Nix-provided browsers always match the
      npm client revisions

### 9.2 Importer Robustness & Idempotency ✅

- [x] Re-import idempotency test:
      repeated library refresh does not duplicate media, actors, unique IDs,
      genres, or technical metadata

- [x] NFO fallback behavior tests:
      - `movie.nfo`
      - per-file movie NFO
      - mixed movie + episode NFO files
      - missing title
      - old-format IDs
      - new-format unique IDs

- [x] Episode import edge cases:
      - multi-episode NFO
      - missing season/episode numbers
      - special episodes
      - episode thumbnail backdrop fallback

- [x] Logo discovery tests:
      - `logo.png`
      - `clearlogo.png`
      - movie directory
      - show directory

- [x] Import error reporting:
      failed NFO parse should be visible in job status/logs
      without aborting entire library import

- [x] Add import summary:
      scanned files, imported items, updated items, skipped files,
      parse warnings, duration

- [x] Rebuild importer around a context-driven pipeline:
      - filesystem snapshot
      - typed candidate classification
      - metadata parsing by entity type
      - reconcile / persistence stage

- [x] Add explicit media path semantics for imported entities:
      - `root_path`
      - `primary_path`
      - `nfo_path`
      while keeping legacy `file_path` compatibility for API/storage transition

- [x] Fix episode import path handling:
      prevent `dir/file/file` double-nesting and ensure episode playable
      path points to the real media file

- [x] Fix show / movie / episode classification ownership:
      show subtree files are no longer re-imported as standalone movies,
      season/episode traversal is context-aware, and library-type policy is
      enforced during classification

- [x] Fix episode NFO application and unique ID parsing:
      - episode title/overview/rating/aired now respect episode NFO
      - `imdbid` XML tag fixed
      - IMDB / TMDB / TVDB fields no longer cross-map incorrectly

- [x] Add explicit grouping / container directory traversal:
      importer now treats wrapper / intermediate directories as transparent
      traversal layers rather than terminal unknowns, while ensuring such
      directories are never persisted as media items

- [x] Add grouping/container regression coverage:
      - one extra grouping directory
      - multiple nested grouping directories
      - grouping directory must not become persisted media
      - show-only policy under grouping directories
      - movie-only policy under grouping directories

- [x] Fix provider integrity for imported media:
      `providers.id='local'` is now seeded/made durable so library/media rows
      no longer depend on disabled foreign keys to remain valid

- [x] **BUG FIX: show re-import duplication**
      `processShowDir` generated a new UUID on every import run, bypassing
      the `INSERT OR IGNORE` dedup on `file_path`. Fixed by adding
      `FindExistingItem(library_id, file_path, type)` lookup before INSERT,
      reusing the existing show ID and calling `Update` instead. Added
      `MediaRepository.Update()` and `FindExistingItem()` methods.
      Show ID is now stable across re-imports, keeping episode `parent_id`
      foreign keys intact.

- [x] Split oversized importer implementation into stage-focused files
      inside `internal/service/` to make snapshot/classify/metadata/reconcile
      control flow inspectable and maintainable

> **Phase 9.2 is complete.** Importer robustness objectives met, key
> re-import duplication bug fixed, context-driven scan pipeline established,
> grouping/container directory traversal supported, and importer regression
> coverage significantly strengthened.
>
> **Follow-up notes:**
> - `ImportSummary` is persisted on async import jobs and exposed through
>   job status responses (`scanned_files`, `imported_items`,
>   `updated_items`, `skipped_files`, `parse_warnings`, `duration_ms`),
>   and the admin UI now visualizes live import progress from it
>   (Libraries/System views), including cancelling a running import
>   when its library is deleted.
> - `MediaRepository.Update()` excludes `status`. NFO-derived fields
>   such as `playcount` and `last_played` are refreshed on re-import
>   by design. Future product decisions may revisit whether these
>   should be treated as user-state instead. (Not a current-phase
>   blocker.)
> - Historical pre-fix media rows are covered by a dedicated repair
>   path: a dry-run-first repair service with an admin endpoint and a
>   CLI mode (`internal/service/repair.go`, documented in
>   `docs/ARCHITECTURE.md`) fixes legacy importer corruption without
>   touching source media files.

### 9.3 API Contract & Test Cleanup ✅

> The goal is not enterprise IAM completeness. The goal is to ensure fyom's
> core security invariants hold under realistic self-hosted usage:
> browser local storage, long-lived sessions, DB resets, setup re-entry,
> desktop sidecar runtime, and mixed admin/non-admin use.

- [x] Fix failing integration/auth/startup test drift and restore
      green `go test ./...` execution across the repository

- [x] Remove machine-specific hardcoded media paths from default tests;
      keep real-media corpus coverage opt-in via environment variable
      (`FYOM_TEST_MEDIA_ROOT`) rather than hardcoded `/root/...` paths

- [x] Add API response snapshot tests for `MediaItemResponse` (TestMediaItemResponseSnapshot pins the full JSON shape, incl. omissions)

- [x] Add tests for:
      - actors filtering
      - guest stars filtering
      - logo URL generation
      - extended metadata fields
      - admin media grouping
      (all covered: repository filter tests incl. guest-star actor matching, handler guest-star decode + response snapshot for extended fields, frontend admin grouping unit tests)

- [x] Ensure admin and non-admin authorization behavior is covered:
      - unauthenticated access to admin routes is rejected
      - non-admin access to admin read routes is rejected or constrained
      - non-admin access to admin mutate routes is rejected
      - admin access succeeds only when backed by a current DB admin user
      - deleted/missing-user token is rejected
      - downgraded admin token is rejected after role change
      - DB reset / zero-user state does not preserve old admin access
      - setup/bootstrap state does not inherit stale admin tokens

- [x] Add auth/session regression coverage for stale-session invalidation:
      - server rejects orphaned tokens whose backing user no longer exists
      - frontend clears stored auth state on unauthorized stale-session response
      - browser-visible login state cannot outlive server-side auth truth

- [x] Add migration test path from empty DB to latest schema

- [x] Add migration test path from pre-Phase-8 DB to latest schema

- [x] Ensure `MediaColumns` constant is used consistently
      for SELECT/Scan safety
      (JOIN queries now select via `PrefixedMediaColumns`; by-status scans via `ScanMediaItemRows`; `GetEpisodesByShowID` keeps an intentional subset projection)

> **Follow-up notes:**
> - This section is intentionally focused on DB-backed auth truth and
>   authorization correctness, not on advanced identity features such as
>   refresh-token rotation, multi-device session management, SSO, or
>   audit-trail expansion.
> - Frontend auth UX polish is secondary to server-side authorization
>   correctness. The server must reject stale/orphaned tokens even if the
>   browser still holds them.

### 9.4 Frontend Reliability & UX Polish ✅

- [x] **Replace axios with ofetch in frontend HTTP layer**
  - Removed `axios` dependency, added `ofetch: 1.5.1`
  - Rewrote `web/src/api/request.ts` with ofetch-based adapter preserving
    auth token injection, Accept-Language header, 401/403 auth failure
    event dispatch, 10s timeout, and browser-only guards
  - Replaced axios `params` → ofetch `query` in `web/src/api/library.ts`
  - Replaced `AxiosError` type import with duck-type `isApiError` guard
    in `web/src/lib/api/errors.ts`
  - Updated Vite manual chunk name from `axios` to `ofetch`
  - All 149 frontend tests pass, lint clean, build passes

- [x] Add production-mode frontend smoke test:
      load app, login, open library, open media detail,
      open episode detail, open settings
      (`playback-flow.e2e.test.ts`: API-seeded fixtures, UI login, library, movie detail, episode detail, settings)

- [x] Verify dynamic route chunks load correctly in fresh/incognito browser (fresh-context e2e: no failed asset requests across library/admin routes)

- [x] Verify CSS preload works for all lazy-loaded views (fresh-context e2e asserts CSS 200s and applied stylesheets per lazy route)

- [x] Add empty/error/loading states for:
      - library detail
      - media detail
      - provider unavailable
      - failed import job
      - missing poster/backdrop/logo
      (audited: library/detail/dashboard/missing states verified; EpisodeList gained loading/error+retry/empty states; poster/backdrop/logo fallbacks already present)

- [x] Responsive design improvements (mobile-friendly catalog)

- [x] Mobile catalog pass:
      - library grid
      - media cards
      - detail backdrop
      - episode list
      - admin library page
      (all five surfaces carry responsive rules; EpisodeList @media added at the 600px breakpoint)

- [x] Normalize frontend API error handling
      with consistent toast/error display (loads render inline error states, actions toast via notifyApiError or context-local inline errors; silent catches fixed in EpisodeList/MediaView/MissingView/MediaCard; convention documented in lib/api/errors.ts)

- [x] **Overhaul admin storage providers page**
      consolidated S3 provider configuration and reworked the page
      layout/actions for consistency with other admin surfaces

- [x] **Overhaul admin permissions page**
      full user × library matrix including zero-grant users and roles,
      search/role filters, usage statistics, sticky headers, and
      row/column bulk grant/revoke via the atomic batch endpoint

### 9.5 Observability & Diagnostics

- [x] Add `/healthz` endpoint
- [x] Add `/readyz` endpoint for serve/desktop readiness checks
- [x] Add `/version` endpoint:
      version, commit, build time, Go version, frontend asset hash
- [x] Add structured logs for:
      - server start
      - database open/migrate
      - library scan start/end
      - import warnings
      - static asset 404s
      - auth failures
      (all covered: server start, `database migrations complete`, import scan started/finished/cancelled, import parse warnings (count + first sample), static asset not found in serve+desktop handlers, auth_rejected per failure reason)

- [x] Add debug-safe startup diagnostics:
      data directory, DB path, web asset mode, listening address

- [x] Add optional verbose logging flag:
      `--log-level debug`

- [x] **Propagate ImportSummary through async import job / API
      status responses** (follow-up from Phase 9.2):
      scheduler/admin views can now surface `scanned_files`,
      `imported_items`, `updated_items`, `skipped_files`,
      `parse_warnings`, and `duration_ms` from persisted import jobs,
      while `done_items` / `total_items` progress counters remain intact.

### 9.6 Configuration & Data Safety ✅

> fyom should provide safe operational defaults for self-hosted users.
> The minimum target is not "perfect security", but reliable safety rails:
> - predictable config precedence
> - no dangerous identity carry-over after DB/bootstrap reset
> - safe startup/runtime defaults
> - clear operator-facing configuration/docs for auth and data paths
>
> This section should bias toward secure defaults and explicit operator
> understanding, especially for local-network, family/shared, and
> accidentally-public self-hosted deployments.

- [x] Define production config precedence:
      CLI flags > env vars > config file > defaults
      (documented in `docs/ARCHITECTURE.md` §9; implemented in `internal/config` via koanf)

- [x] Validate data directory permissions on startup
      (parent dir auto-created, then a write probe verifies writability with an actionable error)

- [x] Add DB backup/export command or documented manual backup path
      (`--mode backup --backup-path` writes a VACUUM INTO snapshot; destination must not exist)

- [x] Add safe shutdown handling:
      stop scheduler, finish in-flight import safely, close DB

- [x] Ensure scheduler does not start duplicate refresh jobs
      for the same library

- [x] Prevent duplicate built-in `local` provider registration
      during server bootstrap:
      DB seed / ensure remains separate from in-memory provider
      registry registration, avoiding startup panic on fresh DBs

- [x] Restrict local file serving to library roots: stream, poster,
      backdrop, logo and subtitle paths must stay under the owning
      library's `source_path` (falling back to the item import root)
      after `Clean` and symlink resolution; outside paths get 403.

- [x] Add explicit auth/session safety rules for reset/bootstrap states:
      - DB reset / zero-user state must invalidate effective admin access
      - setup/bootstrap mode must not trust stale existing tokens
      - old sessions must not survive identity-store replacement
      - auth truth must remain anchored to current DB state

- [x] Document secure deployment expectations for self-hosted use:
      - local-only vs LAN vs public exposure
      - reverse proxy / TLS expectations
      - desktop sidecar vs browser runtime auth boundaries
      - safe handling of long-lived browser sessions
      (docs/ARCHITECTURE.md Section 10, Secure deployment expectations)

- [x] Add config documentation for:
      - data directory
      - server address
      - auth/session settings
      - library paths
      - object storage providers
      (covered by README Configuration section + `docs/ARCHITECTURE.md` §9)

> **Follow-up notes:**
> - This section is not intended to introduce full enterprise-grade
>   security controls. It is meant to ensure safe defaults and clear
>   behavior for real fyom deployment modes.
> - Advanced security controls such as session revocation sets, token
>   epochs, multi-device session management, rate limiting, or hardened
>   public-edge policies can follow later if fyom's deployment surface
>   expands further.

### 9.7 Native Playback Failure Fallback (Pre-Desktop Guardrail) (superseded)

> **Superseded.** Playback no longer has a native/external split:
> the external player launcher was removed and playback unified on
> the Liberika WASM player in-page (see 9.10). Retained as
> historical record.

- [x] Add explicit native player state model:
      `idle / initializing / ready / failed / unavailable`
- [x] Add `attempted` flag to distinguish browser-by-default from
      browser-as-fallback-after-native-failure
- [x] Reuse repo's canonical `isTauriEnvironment()` for runtime detection
      instead of ad-hoc globals
- [x] Add `tryInitializeNativePlayer()` bridge function encapsulating
      invoke/catch/failure-mapping in one place
- [x] PlayerView renders loading state during native init, HTML5 fallback
      on failure, native surface on success
- [x] Visible fallback banner on native init failure:
      `Native player unavailable, using browser playback`
- [x] Fallback banner only shown when native was attempted and failed;
      not shown during normal browser playback
- [x] PlayerView attempts native init exactly once per mount lifecycle;
      no retry loops
- [x] Wire vitest into frontend: `package.json` test script,
      `vitest.config.ts`, jsdom environment
- [x] Add 5 component-level tests for PlayerView fallback behavior:
      browser-default, loading, fallback-on-failure, native-success, no-retry
- [x] Add 25 helper/bridge tests for native player state model
- [x] All 30 frontend tests pass (`vitest run`); frontend build passes

> **Follow-up notes:**
> - `tryInitializeNativePlayer` calls `invoke('play_media')` which is a
>   placeholder. The actual libmpv Tauri command name and contract will be
>   defined in Production Phase 2.
> - Desktop runtime E2E verification not possible in current environment
>   (Tauri CLI not available). Component tests validate the fallback path
>   through mocking.
> - Historical corrupted DB rows from pre-fix importer output are now
>   covered by the repair service (see 9.2 follow-up notes).

### 9.8 First-Run Bootstrap & Entry Routing Simplification ✅ (superseded)

> **Superseded.** The generated-admin bootstrap, the blocking
> password-change modal, and the desktop bootstrap session described
> below were removed in favor of first-run self-registration: a
> fresh install has zero users, registration is open while zero
> users exist, and the first registered account becomes admin (see
> `docs/ARCHITECTURE.md`). Retained as historical record.

> The goal of this phase is to:
> - remove `/setup` from normal frontend routing
> - simplify production entry semantics to `anonymous -> /login`,
>   `authenticated -> /`
> - keep bootstrap logic in the backend where it belongs
> - preserve database portability across machines
> - support both server/headless mode and Tauri desktop mode without
>   reintroducing route-state pollution

- [x] **Remove `/setup` as a frontend/browser route**
      - `/setup` must no longer exist as a normal route in the SPA
      - direct browser access to `/setup` must no longer act as a valid
        initialization flow
      - initialized systems must never route anonymous users to `/setup`

- [x] **Replace browser setup with backend first-run bootstrap**
      - when `userCount == 0`, backend performs initial admin bootstrap
      - frontend should no longer depend on `/api/v1/system/initialize`
        as part of normal browser first-run flow
      - bootstrap becomes a backend/system concern, not a route concern

- [x] **Server mode first-run bootstrap**
      - on first boot with zero users:
        - create admin user `admin`
        - generate a strong random password
        - print credentials once to stdout/stderr in a clearly readable block
      - frontend unauthenticated landing remains `/login`
      - no browser setup wizard/page is involved

- [x] **Desktop mode first-run bootstrap**
      - on first boot with zero users:
        - create a local admin user
        - issue a local bootstrap session for the Tauri desktop runtime
      - desktop app should enter the main UI directly on first run
      - browser `/setup` does not exist here either
      - bootstrap session must remain local-only and must not become a
        remote/public auth bypass

- [x] **Introduce `password_change_required` as a user attribute**
      - add persistent user-level field:
        - `password_change_required BOOLEAN NOT NULL DEFAULT FALSE`
      - bootstrap-created admin accounts must be created with
        `password_change_required = true`
      - this flag is a user/auth concern, not a system/bootstrap route state

- [x] **Extend auth responses with password-change requirement**
      - login/session bootstrap responses must include:
        - `access_token`
        - current `user`
        - `password_change_required`
      - both server-mode manual login and desktop-mode bootstrap session
        must converge on the same frontend auth state shape

- [x] **Replace `/setup` UX with a blocking password-change modal**
      - when `userStore.isAuthenticated && userStore.requiresPasswordChange`,
        show a global blocking modal/overlay from `App.vue`
      - the modal is:
        - not a route
        - not directly addressable by URL
        - not dismissible without completing the password change
      - after successful password update:
        - backend sets `password_change_required = false`
        - frontend updates current user state
        - modal disappears automatically

- [x] **Ensure migration-safe credential semantics**
      - credentials must live in the database, not only in local device state
      - desktop auto-session is only a convenience layer
      - if the database is moved to another machine:
        - server mode: user logs in with the password they set
        - desktop mode: if no local session exists, user logs in normally
      - database portability must not depend on the original device retaining
        a hidden session secret

- [x] **Simplify frontend entry-state semantics**
      - after this refactor, frontend system state should no longer model
        `needs_setup` as a stable routing destination
      - production route semantics should simplify to:
        - initialized + anonymous -> `/login`
        - initialized + authenticated -> `/`
        - authenticated + non-admin -> no `/admin`
      - `/setup` must not remain as a generic or accidental fallback

- [x] **Refactor route gate and route revalidation around the simplified model**
      - route decisions must be based on:
        - system initialized truth
        - auth session truth
        - current user role
      - removing `/setup` should reduce route leakage and eliminate a major
        source of route/bootstrap ambiguity
      - login success and logout must revalidate the current route correctly

- [x] **Deprecate or demote `/api/v1/system/initialize`**
      - frontend must stop using it as a normal browser bootstrap endpoint
      - if retained, it should be clearly scoped to controlled internal/admin
        or recovery use only
      - it must not imply that `/setup` remains part of the normal UI flow

- [x] **Add backend bootstrap regression coverage**
      - zero-user server bootstrap creates admin exactly once
      - zero-user desktop bootstrap creates admin and local bootstrap session
      - existing users prevent repeated bootstrap
      - generated credentials are not static/predictable
      - stdout credential output is emitted once, not on every restart

- [x] **Add frontend regression coverage for the post-`/setup` world**
      - initialized fresh anonymous session lands on `/login`
      - `/setup` is no longer reachable as a normal route
      - login success lands on `/`
      - logout from protected routes lands on `/login`
      - password-change modal appears when required
      - password-change modal blocks app use until completion
      - completion clears `password_change_required` and unlocks the app

> **Follow-up notes:**
> - This phase intentionally does **not** introduce guest/public capability
>   policy yet. Public browsing, demo behavior, and guest/user/admin
>   capability configuration should be layered on top of the simplified
>   entry/auth model afterward.
> - The `password_change_required` flow is intentionally modeled as a
>   user-level auth property, not a route or system bootstrap state.
> - Desktop bootstrap convenience must never supersede the long-term truth
>   that database-backed credentials are the portable source of identity.

### 9.9 Internationalization (i18n) ✅

**Status:** Complete through Phase 11. The i18n initiative is considered
fully shipped. Three locales (`en`, `zh`, `ja`) are supported end-to-end:
frontend strings, locale-aware date / time / duration / number / file-size
formatting, backend `error_code` taxonomy with localized messages, dynamic
backend-driven locale list, per-user persistence, and admin-configurable
system default. Phase 12+ (additional locales, RTL) are explicitly out of
scope for this initiative.

**Goal:** Ship a fully internationalized UI without regressing the existing
English-only behavior, and lay the groundwork for additional locales
without further architectural changes.

**Scope decisions (locked):**

- **Supported locales (v1 shipped):** `en` (source), `zh` (Simplified
  Chinese), `ja` (Japanese). Additional locales require only a new JSON
  file plus a one-line entry in two arrays (`BUNDLED_LOCALES` on the
  frontend, `SupportedLocales` on the backend); no other code changes.
- **Anonymous locale resolution:** `navigator.language` →
  `system_settings.default_locale` → `en`. Not persisted (no user context).
- **Authenticated locale resolution:** `users.preferred_language` (DB) →
  `system_settings.default_locale` → `navigator.language` → `en`.
- **`default_locale` ownership:** admin-only. Configured via the "System
  Default Language" selector in the admin Settings page.
- **`supported_locales` ownership:** backend-driven. `pkg/locale.SupportedLocales`
  is the single source of truth; `GET /system/status` broadcasts it; the
  frontend `runtimeSupportedLocales` ref reactively overrides the build-time
  `BUNDLED_LOCALES` list. LanguageSwitcher, ProfileView, and SettingsView
  all read from the same reactive computed — no duplicated locale lists.
- **CLI / stderr banner:** NOT translated. Operator-facing output stays
  English for log-grepping and crash diagnostics. (Phase 10 was
  originally scoped to extract these strings but was reclassified as a
  non-goal — see Non-goals below.)
- **Media metadata:** NOT translated. NFO-imported titles, overviews, plots,
  actor names, genres, etc. remain in their source language. Documented as a
  non-goal in `docs/i18n.md`.
- **RTL layouts:** NOT in scope for v1. New CSS uses logical properties
  (`padding-inline-start`, `margin-inline-end`, `text-align: start`) to keep
  the option open; full RTL is a future initiative (Phase 13, deferred).
- **Locale switching:** MUST NOT require a page refresh. vue-i18n's reactive
  `locale.value` reassignment triggers re-render automatically. The
  `useLocaleFormat` composable memoizes `Intl.*` instances per-locale via
  `computed`, so date / time / duration / number formatters also hot-swap
  without a refresh.
- **Locale-aware formatting:** All date, time, datetime, relative-time,
  duration, number, file-size, and list formatting MUST render in the active
  app locale (not the browser locale). Centralized in the
  `useLocaleFormat` composable; consumers must not call
  `toLocaleDateString(undefined, …)` or hand-roll English-only duration
  strings.

**Architecture:**

```
Frontend (vue-i18n v9)                 Backend (error_code layer)
┌──────────────────────────────────┐  ┌────────────────────────────────┐
│ locales/{en,zh,ja}.json          │  │ Response envelope:             │
│ plugins/i18n.ts                  │  │  { code: <http>,               │
│   BUNDLED_LOCALES (build-time)   │  │    error_code: "domain.reason",│
│   runtimeSupportedLocales (ref)  │◄─│    message: "english context" }│
│   setSupportedLocales(codes)     │  │                                │
│   localeDisplayName / localeFlag │  │ pkg/locale.SupportedLocales    │
│ composables/useLocale.ts         │  │ pkg/errors/codes.go            │
│ composables/useLocaleFormat.ts   │  │  (domain-prefixed Code consts  │
│   formatDate / formatDateTime    │  │   + default-message map)       │
│   formatRelativeTime             │  └────────────────────────────────┘
│   formatDuration / formatNumber           ▲
│   formatFileSize / formatList            │ Accept-Language header
│ components/LanguageSwitcher.vue          │ (best-effort; backend stays
│   (custom dropdown, flags, keyboard nav) │  English; frontend translates)
└──────────────────────────────────┘
         ▲
         │ user.preferred_language
         │ system_settings.default_locale
         │ navigator.language
         └─────────────────────────────────
```

The backend does NOT translate messages. It emits a stable `error_code`
field; the frontend maps `error_code` → `t('api_error.<code>')`. The
existing `message` field is retained for logs and as a fallback.

**Implementation phases:**

- [x] **Phase 0 — Infrastructure scaffold**
  - Add `vue-i18n@^9` dependency
  - Create `web/src/locales/en.json` (empty namespace skeleton)
  - Create `web/src/plugins/i18n.ts` (vue-i18n initialization)
  - Create `web/src/composables/useLocale.ts` (locale detection + switching)
  - Wire `app.use(i18n)` in `web/src/main.ts`
  - Add `Accept-Language` header to HTTP client in `web/src/api/request.ts`
  - Create `docs/i18n.md` with namespace conventions, non-goals, and
    contributor guide
  - *Verification:* `pnpm run dev` boots, all strings still English, no
    console errors.

- [x] **Phase 1 — Locale persistence layer**
  - Migration `0019_user_preferred_language`: `ALTER TABLE users ADD COLUMN
    preferred_language TEXT NOT NULL DEFAULT '';`
  - `model.User.PreferredLanguage` field + `repository/user.go` scan/create/
    `UpdatePreferredLanguage` method
  - `GET /api/v1/auth/me` returns `preferred_language`
  - New `PUT /api/v1/auth/me/preferences` handler (validates against
    supported locale list)
  - `GET /api/v1/system/status` returns `default_locale` +
    `supported_locales`
  - New `system_settings.default_locale` key (default `'en'`, admin-mutable)
  - Admin Settings page: "System Default Language" selector
  - Profile page: per-user language selector (Preferences section)
  - `stores/user.ts` + `stores/system.ts` read/persist locale state
  - `useLocale` composable wires the 3-tier priority chain
  - *Verification:* logged-in user switches language, refreshes, language
    persists. Anonymous `/login` follows `navigator.language`.

- [x] **Phase 2 — Frontend string extraction (primary work)**
  - Extracted ~310 hardcoded strings into `en.json` (namespaced:
    `common.*`, `auth.*`, `library.*`, `media.*`, `admin.*`, `errors.*`)
  - Produced `zh.json` (Simplified Chinese translation)
  - Replaced `getApiErrorMessage` (copy-pasted in 6 files) with a single
    helper in `api/library.ts` that reads `error_code` first, falls back
    to `message`
  - Replaced `alert()` / `confirm()` (8 call sites in 4 admin views) with
    `ConfirmDialog.vue` + `AlertDialog.vue` components (Promise-based)
  - Replaced hand-rolled plurals (`${n} item${n===1?'':'s'}`, 7+ sites) with
    vue-i18n plural rules
  - Replaced `toLocaleDateString(undefined, …)` (2 sites) + raw ISO string
    display (4 sites) with vue-i18n datetime formatters
  - Converted `AdminLayout.navItems` array and `MediaDetailView.statusOptions`
    / `metadataChips` / `dateChips` config arrays to i18n keys
  - Set `<html lang>` dynamically via `useLocale`
  - *Verification:* browser language = zh → entire UI renders in Chinese
    (media metadata excepted). `pnpm run lint` clean.

- [x] **Phase 3 — Backend error_code layer (quality hardening)**
  - Added `ErrorCode string` to `pkg/response.Response`
    (`json:"error_code,omitempty"`) and `pkg/errors.AppError`
  - Created `pkg/errors/codes.go` with domain-prefixed constants
    (`media.not_found`, `auth.invalid_credentials`, etc.) — 51 codes across
    7 domains, each with a non-empty default English message
  - Retrofitted all 164 `response.Error` / `jsonError` call sites with codes
  - Consolidated `media.go` local `jsonError` into `response.Error`
  - Converted 4 `http.Error` calls (presign.go ×3, server.go ×1) to JSON
    `response.Error` (restored envelope contract)
  - Wrapped repository `err.Error()` leaks as `AppError` with codes
  - Wrapped JWT parse error leaks as coded `AppError`
  - `middleware/error.go` implicit fallback emits
    `error_code: "common.http_<status>"`
  - Frontend `api_error.*` namespace populated in `en.json` + `zh.json`
    (+ `ja.json` as of Phase 7)
  - *Verification:* any backend error → response has `error_code` →
    frontend shows translated text. Unknown code → fallback to `message`.

- [x] **Phase 4 — Dynamic supported_locales (backend-driven locale list)**
  - `pkg/locale.SupportedLocales` is the single source of truth on the
    backend; `IsValid(code)` validates against it
  - `system/status` exposes `supported_locales: ["en", "zh", "ja"]`
  - `UpdatePreferences` validates `preferred_language` ∈ supported list;
    invalid → 400 `error_code: "system.unsupported_locale"`
  - Admin Settings `default_locale` write validates against the same list
  - Frontend `plugins/i18n.ts` introduces `BUNDLED_LOCALES` (build-time
    immutable) vs `runtimeSupportedLocales` (runtime ref, filterable to
    bundled locales). `setSupportedLocales(codes)` is called from
    `stores/system.ts` after fetching `/system/status`.
  - `supportedLocales` is a `computed` over the runtime ref, so
    LanguageSwitcher, ProfileView, and SettingsView all re-render
    reactively when the backend advertises a new locale list — no
    duplicated locale arrays in component code.
  - *Verification:* invalid locale POST returns 400 with
    `error_code: "system.unsupported_locale"`. Adding a locale to the
    backend list appears in all three UI surfaces without code changes.

- [x] **Phase 5 — Go unit tests for the error_code taxonomy**
  *(Originally scoped as "Tauri shell i18n (stretch)"; repurposed because
  the Tauri shell is handled under Production Phase 1, and locking the
  error_code contract with tests delivered higher value.)*
  - `pkg/errors/codes_test.go` — locks all 51 Code constants are registered,
    snake_case naming, default messages non-empty
  - `pkg/errors/errors_test.go` — locks `AppError` constructor, `Wrap` /
    `Unwrap` chain, HTTP status mapping
  - `pkg/response/response_test.go` — locks `error_code` JSON serialization,
    HTTP status synchronization, omitempty on success
  - `pkg/locale/locale_test.go` — locks `SupportedLocales` invariants and
    the `IsValid` decision matrix
  - *Verification:* `go test ./...` — all packages pass.

- [x] **Phase 6 — Vitest stabilization**
  - Fixed pre-existing test failures in auth / store / setup-handoff suites
    that were unrelated to i18n but blocked green CI
  - Added route-revalidation and auth-browser-lifecycle regression tests
  - *Verification:* `vitest run` — 145/145 pass.

- [x] **Phase 7 — Third locale (Japanese `ja`) end-to-end**
  - Created `web/src/locales/ja.json` (full parity with `en.json` — 513 leaf
    keys across 13 namespaces including `api_error.*` and `format.*`)
  - Added `ja` to `BUNDLED_LOCALES` (frontend) and `SupportedLocales`
    (backend) — the only two code changes required, validating the Phase 4
    dynamic architecture
  - Added `LOCALE_DISPLAY_LABELS.ja = "日本語"` and `LOCALE_FLAGS.ja = "🇯🇵"`
  - Added `matchBrowserLanguageTag` mapping for `ja-JP` / `ja-*` → `ja`
  - Added ja row to the locale-format test table
  - *Verification:* `navigator.language = "ja-JP"` → Japanese UI on first
    visit. Authenticated users can select "日本語" in ProfileView. Admins
    can set `default_locale = "ja"`. All API error messages render in
    Japanese.

- [x] **Phase 8 — Locale-aware formatting composable + LanguageSwitcher polish**
  - Created `web/src/composables/useLocaleFormat.ts` — 8 reactive formatters
    (`formatDate`, `formatDateTime`, `formatTime`, `formatRelativeTime`,
    `formatDuration`, `formatNumber`, `formatFileSize`, `formatList`) with
    per-locale memoized `Intl.*` instances. Plus standalone
    `formatDurationForLocale` for non-component callers.
  - Fixed a real i18n correctness bug: `SystemView.formatDate` and
    `MediaView.formatDate` called `date.toLocaleDateString(undefined, …)`
    which resolved to the BROWSER locale, not the app locale. A Japanese-UI
    user saw English-formatted dates. Now all four format helpers
    (MediaView, SystemView, MediaDetailView duration, EpisodeList duration)
    delegate to the composable.
  - Added `format` namespace to all three locale JSON files (10 keys each,
    full parity): `durationHours` / `durationMinutes` / `durationSeconds` /
    `durationSeparator` (locale-aware: en joins with space, CJK with empty
    string) / `fileSizeBytes`…`fileSizePB`.
  - Redesigned `LanguageSwitcher.vue` from a native `<select>` into a custom
    dropdown: flag emojis, checkmark on active locale, smooth open/close
    transitions (opacity + translateY + scale, 160ms, `prefers-reduced-motion`
    aware), full keyboard navigation (ArrowUp/Down/Home/End/Enter/Space/Esc/
    Tab), ARIA listbox semantics, click-outside-to-close.
  - Added `LOCALE_FLAGS` map + `localeFlag()` helper to `plugins/i18n.ts`
    (single source of truth; falls back to 🌐 for unknown codes).
  - Added `tests/locale-format.test.ts` — 33 tests locking the composable
    contract (locale-aware output, fallback for invalid input, reactive
    hot-swap, unit selection ladders).
  - *Verification:* `tsc --noEmit` clean. `vite build` success.
    `vitest run` 145/145 pass. `go test ./...` all pass.

- [x] **Phase 9 — Deferred: lint cleanup in test files**
  - ~16 `@typescript-eslint/no-explicit-any` warnings remain in 4 test files.
    Test-only code; does not affect production bundles or runtime behavior.
    Deferred indefinitely — low priority.

- [x] **Phase 10 — Non-goal: CLI / stderr string extraction**
  - Originally listed as a candidate phase to extract CLI banner and stderr
    strings into a unified fallback table. Reclassified as a **non-goal**:
    operator-facing output stays English for log-grepping and crash
    diagnostics (per the locked scope decision above). No work planned.

- [x] **Phase 11 — Apply `useLocaleFormat` to remaining surfaces (final phase)**
  - Adopted the `useLocaleFormat` composable across all remaining surfaces
    that previously rendered locale-sensitive values with browser-locale or
    English-only helpers:
    - `PlayerView.vue` — current-time / remaining-time / duration display
      now uses `formatDuration` (was English-only "0:00 / 0:00" hand-rolled)
    - `MediaCard.vue` — duration badge and file-size metadata use
      `formatDuration` / `formatFileSize`
    - `MediaRow.vue` — item-count summary uses `formatNumber`
    - `DashboardView.vue` — "Continue Watching" progress and stats use
      `formatDuration` / `formatNumber`
    - `LibraryView.vue` — result-count and library-size use `formatNumber`
    - `admin/LibrariesView.vue` — media-count and storage-size columns use
      `formatNumber` / `formatFileSize`
    - `admin/MediaView.vue` — table rows (duration, file size, added date)
      fully delegated to the composable
    - `admin/SystemView.vue` — job-history timestamps use `formatDateTime`
    - `admin/PermissionsView.vue` — granted-at timestamps use `formatDate`
  - Added locale-aware `<html lang>` and `dir` attribute sync via
    `useLocale` (logical-properties CSS already in place — RTL-ready if a
    future RTL locale is added).
  - Added skeleton loaders and transition polish to `MediaCard`,
    `MediaRow`, and `DashboardView` for smoother loading states.
  - *Verification:* `tsc --noEmit` clean. `vitest run` all pass.
    `vite build` success. `go test ./...` all pass. A Japanese-UI user now
    sees "1時間23分" in the player time display, "1.5 キロバイト" in the
    file-size column, and "1,234 件" in result counts — consistent with the
    rest of the UI.

**Non-goals (documented in `docs/i18n.md`):**

- Translating media metadata (titles, overviews, actor names, genres) —
  these are NFO-imported source-language content.
- Translating CLI / stderr banner output (Phase 10 reclassified as non-goal).
- RTL layout support (v1; deferred to a future initiative — Phase 13).
- Per-user timezone (timestamps stay UTC; frontend formats via
  `Intl.DateTimeFormat` with active locale).
- Backend message translation (backend emits codes, frontend translates).
- Adding more locales beyond `en` / `zh` / `ja` in this initiative
  (Phase 12 — the architecture supports it, but it is out of scope here).

**Files added (i18n initiative):**

| Path | Phase |
|------|-------|
| `web/src/locales/en.json` | P0 |
| `web/src/locales/zh.json` | P2 |
| `web/src/locales/ja.json` | P7 |
| `web/src/plugins/i18n.ts` | P0 |
| `web/src/composables/useLocale.ts` | P0 |
| `web/src/composables/useLocaleFormat.ts` | P8 |
| `web/src/components/ConfirmDialog.vue` | P2 |
| `docs/i18n.md` | P0 |
| `pkg/errors/codes.go` | P3 |
| `pkg/errors/codes_test.go` | P5 |
| `pkg/errors/errors_test.go` | P5 |
| `pkg/response/response_test.go` | P5 |
| `pkg/locale/locale_test.go` | P5 |
| `migrations/0019_user_preferred_language.up.sql` | P1 |
| `migrations/0019_user_preferred_language.down.sql` | P1 |
| `web/tests/locale-format.test.ts` | P8 |

**Files modified (i18n initiative):** all `web/src/views/*.vue` (user +
admin), `web/src/components/*.vue` (LanguageSwitcher, MediaCard, MediaRow,
EpisodeList, PlayerFallbackNotice, etc.), `web/src/layouts/*.vue`,
`web/src/stores/*.ts` (user, system), `web/src/api/*.ts` (request, types,
errors), `web/src/main.ts`, `web/index.html`, `pkg/response/response.go`,
`pkg/errors/errors.go`, `pkg/locale/locale.go`, `internal/handler/*.go`
(auth, system, admin, admin_library, admin_provider, media),
`internal/middleware/*.go` (error, auth, permissions),
`internal/server/server.go`, `internal/repository/*.go`,
`internal/model/models.go`, `internal/service/auth.go`.

### 9.10 Browser Playback via Liberika (WASM)

- [x] **Unify playback on the Liberika WASM player**
      `Player` owns demux, WebCodecs decode, libass subtitle rendering,
      chapters, screenshots, and danmaku in-page; the server still only
      issues Range-capable presigned stream URLs (no transcoding, no
      media proxying). Embedded ASS/SSA tracks are preselected by the
      player on open
- [x] Remove the external player launcher (`open_external_player`)
      and orphaned desktop playback helpers; one playback path for
      browser and desktop shells
- [x] Serve WASM assets with `application/wasm` MIME type so the
      player workers/modules load from the embedded bundle
- [x] **Same-directory external subtitles**
      Jellyfin-style sidecars (`<media>.en.sdh.srt`,
      `<media>.ja.zh.default.ass`, …) are discovered next to the media
      file, listed/served via `/api/v1/media/{id}/subtitles[/{index}]`
      behind library-access checks, transcoded to UTF-8 on serve
      (UTF-16/GBK/Shift_JIS legacy encodings), and loaded through
      liberika `addSubtitle`. External sidecars always outrank
      embedded tracks: one is loaded by default on open (default
      flag → UI-language match → first), and manual selection can
      still switch to embedded tracks or Off
- [x] Browser codec limits accepted as a known limitation (e.g. HEVC
      ReXt undecodable in Chrome/Linux WebCodecs); fyom does not
      transcode by design, so such files surface a playback error
      in-browser — desktop mitigates via the external-player fallback
- [x] **Pitch-shifted trick-play audio fixed via fyom-org fork
      package** — `@aimessoft/liberika-web` ≤ 0.3.9 applies playback
      rate through Web Audio resampling, so non-1× rates shift pitch
      (upstream limitation; fyom has no `@aimessoft` publish rights).
      The fix (SoundTouch tempo in the worker, +36 KB on `media.wasm`)
      ships in fyom-org/fork-liberika as `@fyom-org/liberika-web`
      0.3.12 (butt-joined stretched blocks, decoupled audio supply;
      tempo crackle fixed); fyom depends on it — no player UI/API change
- [x] **Liberika in the MyGo desktop shell verified infeasible on
      Linux WebKitGTK (2026-12-11)** - in-page WASM playback does not
      work there; browser playback is unaffected
- [x] **External-player fallback for desktop playback (user-selected,
      shipped)** - detail page and player fallback card launch a
      native player via POST /api/v1/media/{id}/external-play
      (desktop runtime only; serve mode refuses with 404). Local
      targets are validated absolute paths (Clean + EvalSymlinks
      against library roots, see 9.6) passed as argv - no file:// URI;
      remote targets use long-lived presigned URLs. Player drivers
      (mpv/VLC/IINA/generic opener) are detected on the machine and
      chosen by the user; launch seeds the saved position and marks
      watching, with no live progress sync during external playback
      (see docs/external-player-fallback.md). Linux verified via fake
      player integration; macOS/Windows launch paths are implemented
      per the driver table; macOS (Sonoma Intel) and Windows external launches verified 2026-12 (see below).
- [x] **macOS measured (2026-12, Sonoma Intel)**: Safari (localhost) and MyGo WKWebView both report missing audio_decoder at the capability probe; Brave on localhost plays. External launch verified working.
- [x] **Windows measured (2026-12)**: MyGo WebView2 passes the existence probe but rejects HEVC Main10 configs at decode time (hvc1.2.4.H150.90, 1920x1040, MediaInfo-confirmed) while Brave and mpv play the same files. HEVC-extension distinguishing test shelved; documented known gap covered by external fallback. See the matrix in `docs/external-player-fallback.md`.

### 9.11 OIDC Single Sign-On ✅

- [x] Config-gated OIDC login (auth.oidc.* via config/env; provider discovery via issuer)
- [x] Authorization-code flow with state, nonce and PKCE; ID token verified via go-oidc (JWKS)
- [x] One-time exchange-code handoff to the frontend (fyom token never in a redirect URL)
- [x] Identity columns (issuer + subject, partial unique index) and auto-provisioning (username claim chain, first-user admin, admin-claim role mapping)
- [x] Verified-email linking behind explicit opt-in (default off); desktop loopback flow deferred
- [x] Fake-IdP tests (provisioning, linking, role mapping, state/nonce, one-time code)
- [x] Admin panel OIDC configuration (Settings page, `oidc_*` system settings; env wins over panel, secret write-only)

### 9.12 Guest User ✅

- [x] Singleton guest account (role `guest`, seeded disabled, partial unique index); anonymous requests resolve to it when enabled, 401 while disabled
- [x] Read-only RBAC: writes rejected via `RequireNotGuest`; library access via `library_permissions`; excluded from user counts and bulk library grants
- [x] Generic `users.disabled` flag enforced at login and in middleware; admin Settings toggle (`guest_enabled`)
- [x] Frontend guest session via anonymous `GET /auth/me` probe, navigation resolver + write-UI gating
- [x] Guest entry on both login pages when enabled: the public system status exposes `guest_enabled`; the Vue login page probes the anonymous session on click, and the native desktop login page re-probes on click (cold start still auto-probes as before)

### 9.13 Post-Alpha Playback & Detail Polish (2026-12) ✅

Work shipped after v26.12.13-alpha-7:

- [x] **Episode navigation & autoplay-next** — episode detail pages link to the previous/next episode (cross-season sequential, from the show's ordered episode list); the in-page player auto-advances to the next episode on ended and gains prev/next buttons flanking play/pause
- [x] **Touch gestures** — left-half vertical swipe adjusts brightness (dimming overlay; the web has no screen-brightness API), right-half adjusts volume, and long-press temporarily boosts playback rate (double current, capped at 4×, restored on release), all behind a tap-threshold state machine that leaves tap/double-tap behavior unchanged
- [x] **Labeled details section** — Genres, Directors, Writers (NFO `credits`), Studios, Countries, and Tags render as labeled chip rows on the detail page; duplicate back-to-show / episode-plot blocks removed, episode rating deduplicated into the facts row, and the episode aired date moved into facts
- [x] **Per-source ratings** — migration 0026 stores the full NFO `<ratings>` list (name/max/value/votes/default) instead of discarding all but the first positive value; the primary `rating` selection is unchanged and the detail page lists each source
- [x] **NFO outline display** — the short `<outline>` synopsis backs up missing overviews and shows as a lead paragraph when it is not a prefix of the full plot
- [x] **External ID links** — `unique_ids` render as IMDb/TMDB/TVDB title links (movie vs series aware) on the detail page
- [x] **Localized actor thumbs** — actor thumbs resolve like posters at import (local files only; remote URLs are dropped, never fetched or hotlinked) and are served as presigned URLs over initial-letter avatars; actor/guest-star ordering now uses a stable sort
- [x] **Presigned URL lifetime 24h, configurable** — local signer is no longer hardcoded to 1h (`auth.presign_expiry_hours` / `FYOM_AUTH_PRESIGN_EXPIRY_HOURS`, default 24); S3 stream default aligned to 24h (per-provider `sign_url_expire` still overrides), so long playback no longer outlives its stream URL
- [x] **Default DB path fallback** — when the implicit binary-dir database location is not writable (e.g. a Nix store path under `nix run`), the working directory is used instead of failing to open the database
- [x] **Nix package & NixOS module** — `nix run github:fyom-org/fyom`, flake `packages` built from the working tree, overlay/NixOS module (`services.fyom`) serving the tagged release source, with a hermetic fixed-output bun dependency build for the embedded SPA; documented in README/ARCHITECTURE
- [x] **Trailer deliberately not handled** — NFO `<trailer>` is parsed but not stored or rendered (provider watch pages, not direct media; see the non-goals list in ARCHITECTURE)

### 9.14 Native Desktop UI (MyGo ui.View)

- [x] **Go API client** (`internal/client`) — same `/api/v1` contract as the Vue frontend (envelope, stable `error_code`, JWT); in-process transport dispatching straight to the Chi handler (no TCP port) plus remote HTTP transport; admin surface included
- [x] **Consumer pages** (`internal/desktopui`) — login/register (incl. guest entry, see 9.12), dashboard (continue watching + recently added), library (virtualized poster grid, search/filter/sort, load-more pagination), media detail (status, versions, episodes, cast), player, profile; poster/backdrop decoding via a deduplicating downscaled-bitmap cache
- [x] **Admin pages** — libraries (CRUD with native folder picker, per-library auto-refresh schedule, refresh triggering import with job polling, missing check, cascade delete), media (filters, pagination, episode expansion, delete), missing (scoped bulk delete), permissions matrix (single + batch grant/revoke), providers (structured S3 form with secret-redaction sentinel on edit), system (stats + import jobs), settings (incl. OIDC fields)
- [x] **Native UI is the desktop default** — `FYOM_DESKTOP_UI=web` (also `0`/`false`/`off`) opts back into the Vue WebView shell; Taskfile `run`/`linux:run`/`dev:desktop` pin the default and `dev:desktop:web` runs the web shell
- [x] **Playback strategy in the native UI** — embedded player is `arixbit/mygo-player` v0.9.0 (libmpv, targets MyGo beta.13): local files open by validated absolute path resolved in-process via `playback.Service.ResolveTarget` (paths never leave the Go process or reach HTTP DTOs), streamed sources by presigned URL; controls include play/pause, seek, volume/mute, speed, chapters, subtitle/audio track selection (external sidecars outrank embedded tracks; the default subtitle pick follows user PreferredSubtitleLangs, then the `default` flag, then UI-language match, then first, with an embedded fallback running the same chain when no sidecar is chosen); audio tracks follow user PreferredAudioLangs, then original language, default flag, and UI locale), fullscreen and throttled progress write-back; when libmpv is unavailable at runtime the page falls back to the external player, which remains one click away in all states
- [x] **Tests** — headless `ui.NewTester` interaction tests (login, guest entry, admin flow, non-admin route guard), client transport/contract tests, desktop toggle unit test; binaries smoke-verified on a real display
- [x] **OIDC broker flow in the native UI** — system-browser authorization over a one-shot loopback listener (RFC 8252): `POST /auth/oidc/native/start` keeps the PKCE verifier/nonce server-side keyed by state (loopback redirect URIs only), `POST /auth/oidc/native/finish` exchanges the code for a normal session payload; covered by fake-IdP service/handler tests and a loopback UI test
- [x] Subtitle/audio-track selection for native playback — delivered by the `arixbit/mygo-player` integration (per-track pickers fed from libmpv track metadata, preferred languages seeded from the UI locale)

# Production: Scaling & Ecosystem

> **⚠️ Historical snapshots — read before citing.** Production
> Phases 1–3 below describe the desktop shell *as it was at the
> time* (Tauri 2 + Go sidecar on `:27403`, then the Wails migration)
> and are retained for traceability only. They were superseded by
> **Production Phase 5 (Wails3 → MyGo ✅)**: the current desktop is a
> single pure-Go binary (MyGo v1.0.0-beta.13) showing the MyGo
> native UI by default (`internal/desktopui` over `internal/client`,
> in-process; see 9.14), or the Vue shell in a WebView served
> in-process via the `mygo://` protocol (`internal/desktop.NewHandler`,
> `FYOM_DESKTOP_UI=web`), with no sidecar, no local TCP port, and no
> Rust/Wails code in the tree.
> In particular, the following Phase 1–3 claims no longer describe
> the code: the `:27403` sidecar and `FYOM_READY` flow as the
> desktop entry path, repo-local `configs/fyom-desktop.json` as a
> dev fallback, and `FYOM_DESKTOP_CONFIG` / `FYOM_MPV_BIN` env
> overrides (none of these are read by the current Go code — see
> `docs/ARCHITECTURE.md` §9 and `docs/desktop-config.md`). Where any
> section below conflicts with the code, **the code wins**; the
> living architecture doc is `docs/ARCHITECTURE.md`.
> The old external-player launcher (`open_external_player`) is likewise
> gone; playback in the web shell is in-page via Liberika with a
> desktop-only external-player fallback (see 9.10); the native UI
> plays local files via the external player and streamed sources via
> `ui.Video` (see 9.14 and Future Plan 4).

## Production Phase 1: Desktop Shell & Tauri & fyom-desktop config ✅

> Phase 1 desktop runtime is now functionally in place.
> Tauri shell, Go sidecar bootstrap, desktop DB path handling, tray/window lifecycle,
> explicit sidecar shutdown on real quit, runtime-aware frontend API routing,
> desktop auth flow hardening, media/resource URL normalization, and external
> player based desktop playback are implemented.
>
> fyom Desktop now treats playback as an external-player responsibility instead
> of embedding mpv into the Tauri window. This establishes a cleaner and more
> portable product boundary: fyom Desktop owns the media library shell and local
> orchestration, the Go sidecar owns server/API/data responsibilities, and mpv or
> another configured external player owns native media playback.
>
> Desktop player configuration is intentionally Tauri-local and separate from
> the Go backend `fyom.yaml`. The launcher resolves player configuration in the
> following order: explicit environment overrides, `configs/fyom-desktop.json`,
> then the platform default opener.
>

- [x] Tauri 2 desktop shell (wrapping the Web UI)
- [x] Go sidecar `--sidecar` mode with fixed loopback port `127.0.0.1:27403`
- [x] `FYOM_READY` readiness signal and `/readyz` confirmation flow
- [x] Desktop DB path resolution (`fyom.db` colocated with desktop app executable)
- [x] Sidecar bootstrap / runtime lifecycle stabilization
- [x] Tauri system tray, window lifecycle, close-to-tray behavior, and real quit sequencing
- [x] Frontend API base URL adapts to Tauri vs browser runtime
- [x] Desktop auth/network hardening (CORS / preflight handling for sidecar-backed API flows)
- [x] Runtime-aware media/resource URL normalization for Tauri desktop
- [x] External player launcher command for desktop playback
- [x] Desktop playback architecture simplified to “media library + external player”
- [x] Native mpv embedding path removed from the primary desktop playback flow
- [x] Cross-platform playback behavior unified around independent external player windows
- [x] `FYOM_EXTERNAL_PLAYER`, `FYOM_EXTERNAL_PLAYER_ARGS`, and `FYOM_MPV_BIN` environment overrides
- [x] Desktop-local player configuration via `configs/fyom-desktop.json`
- [x] External player resolution priority: environment overrides → desktop config → OS default opener
- [x] mpv supported as a desktop-managed external player / sidecar-style launcher target
- [x] Go backend remains isolated from local desktop player configuration
- [x] Build workflow: `task sidecar`, `task dev:desktop`, `task dev:desktop-mpv`, `task build:desktop`
- [x] Production-ready desktop config path resolution
- [x] Platform user config path support for `fyom-desktop.json`
  - Windows: `%APPDATA%\fyom\fyom-desktop.json`
  - macOS: `~/Library/Application Support/fyom/fyom-desktop.json`
  - Linux: `${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

- [x] Keep `FYOM_DESKTOP_CONFIG` as the highest-priority explicit override
- [x] Keep dev fallback support for repo-local `configs/fyom-desktop.json`
- [x] Stop relying on process current working directory for production config discovery
- [x] Ensure desktop player config remains Tauri-local and separate from Go backend `fyom.yaml`

## Production Phase 2: External Launcher & Web Shell Transition ✅ (superseded by Liberika playback, see 9.10)

> **Superseded.** The launcher architecture below was replaced when
> playback unified on the Liberika WASM player in-page (9.10);
> `open_external_player` and the external-player flow no longer
> exist. Retained as historical record.

> **Strategic Pivot:** Phase 2 originally attempted deep integration with `libmpv` via `mpv_render_context` and native window embedding (`--wid`). Due to insurmountable cross-platform compositor complexities (macOS Metal deprecation, Wayland native embedding limits) and the strategic decision to build a future native client in Flutter, Phase 2 is radically simplified.
>
> fyom Desktop (Tauri) transitions to a **Launcher Architecture**. It acts purely as a metadata catalog and media launcher. Playback is delegated to the user's system default or configured external player.

### Headline Decisions (Confirmed)

- **Architecture: Launcher Mode.** fyom resolves playable URLs and hands them to the OS. No video rendering occurs inside the Tauri window.
- **Dependency Stripping:** `libmpv`, `mpv` sidecar binaries, and all related FFI/IPC Rust modules are permanently removed from the Tauri codebase.
- **State Degradation:** Playback progress is simplified from timestamp tracking to a boolean "Watched/Unwatched" state.
- **Flutter Transition:** This Tauri build serves as the stable, transitional Web Shell. Deep playback features (hardware decoding sync, subtitle rendering, precise progress tracking) are deferred to the future Flutter desktop client.

### Implementation Blueprint

#### 1. Rust Backend (OS Integration)
- **External Execution (`launcher.rs`):**
  - [x] Implement a Tauri command `open_external_player(url: String)`.
  - [x] Execute via `std::process::Command`:
    - macOS: `open <url>`
    - Windows: `cmd /C start <url>`
    - Linux: `xdg-open <url>`
- **Codebase Purge:**
  - [x] Delete `src-tauri/src/platform/` (macOS, Windows, Linux surface code).
  - [x] Delete `src-tauri/src/mpv/` (event loops, IPC, render context).
  - [x] Delete `src-tauri/src/subtitles.rs` (local subtitle discovery, no longer needed without embedded player).
  - [x] Delete `src-tauri/src/commands/playback.rs` (mpv command surface).
  - [x] Delete `src-tauri/.cargo/config.toml` and `src-tauri/libs/` (libmpv build artifacts).
  - [x] Remove `libmpv2`, `raw-window-handle`, `objc2`, `cocoa`, `glow`, `atomic-wait`, `flume`, `arc-swap`, `libc`, `windows-sys`, `x11-dl`, `tauri-plugin-updater`, `macos-private-api` from `Cargo.toml`.
  - [x] Simplify `state.rs` to `SidecarState` only (remove `MpvState`).
  - [x] Simplify `build.rs` to bare `tauri_build::build()`.
  - [x] Remove `macOSPrivateApi` and `transparent` window from `tauri.conf.json`.

#### 2. Frontend (Vue) Simplification
- **API Refactor:**
  - [x] Remove `native-player.ts` IPC wrappers and event subscribers.
  - [x] Remove `PlayerControls.vue` and `PlayerFallbackNotice.vue` (native player UI).
  - [x] Remove all mpv-related composables: `useAppPlaybackEvents`, `useMediaTracks`, `usePlaybackAdjustments`, `usePlaybackHistory`, `usePlaybackSeekActions`, `usePlaybackSpeed`.
  - [x] Rewrite `PlayerView.vue` as external launcher: resolves presigned stream URL via `resolveResourceUrl()`, invokes `open_external_player` (Tauri) or `window.open` (browser), fire-and-forget `{played:true}` progress on launch.
  - [x] Remove obsolete native-player and PlayerView fallback test files.

#### 3. Backend API Adjustments
- [x] Ensure the media streaming endpoint fully supports presigned URLs, as external players cannot attach custom Authorization headers.
- [x] Extend `PUT /media/{id}/progress` to accept `{ "played": true }` shorthand alongside legacy `{ "position", "duration", "finished" }`.
- [x] `MediaProgressInput` frontend type updated with optional `played` field.

#### 4. Remove useless scripts, clean up ci workflow and deps
- [x] Remove scripts for libmpv runtime on different platforms
- [x] Fix and clean up ci stages [build-desktop.yaml](../../.github/workflows/build-desktop.yaml)
- [x] Clean up `flake.nix` dependencies

### Positive Consequences

- **Compositional Stability:** Eliminates 100% of rendering crashes, GL context drops, and Wayland/X11 conflicts.
- **Rapid Delivery:** Unblocks the desktop release immediately without waiting for C-library compilation or graphics API debugging.
- **Focus Realignment:** Engineering effort is redirected to metadata scraping, library management, and the future Flutter client architecture.

### Negative Consequences & Mitigations

- **Loss of Playback Control:** Users manage their own player state.
  - *Mitigation:* Power users likely already prefer their own tuned players (IINA, mpv, PotPlayer). fyom embraces this by getting out of their way.
- **No Progress Sync:** fyom cannot resume playback where the user left off in the external player.
  - *Mitigation:* Acceptable tradeoff for the Tauri Web Shell. Exact progress resuming will be a headline feature of the future Flutter native client.

> **Production Phase 2 is complete.** 
>
> **Follow-up notes:**
> In the plan, there would be a pure fyom-client for fyom-server / fyom-desktop
> The brand new client for fyom may use `Dart + Flutter` and to bring a native experience for multipal platforms
> Multiple playback backends are considered: libmpv, [Erika](https://github.com/AimesSoft/Erika), FVP (libmdk), Media Kit, Video Player
> This would be another project under [fyom-org](https://github.com/fyom-org/fyom)
>

---

## Production Phase 3: Architecture Migration: Tauri to Wails ✅ (superseded by Phase 5)

> **Superseded.** This phase completed the Tauri → Wails jump, but
> the Wails shell itself was then replaced by MyGo in
> **Production Phase 5** below; Wails dependencies, `wails.json`,
> generated bindings, and AssetServer routing no longer exist in
> the tree. Every "Wails …" statement and every unchecked box in
> this section is a historical plan snapshot, not current status:
> the tray, in-process API routing, and embedded-asset serving it
> planned were ultimately delivered through MyGo
> (`cmd/fyom/desktop.go`, `internal/desktop.NewHandler`), dual-mode
> is `--mode serve|desktop` (there is no `./fyom serve` subcommand),
> and desktop player config moved to Go-native structs in
> `internal/desktop/config.go` reading the platform user config
> path (see [`../desktop-config.md`](../desktop-config.md)). Do not track remaining work
> from the checkboxes below — see Phase 4/5 and
> [move-wails-to-mygo.md](move-wails-to-mygo.md) for current state.

More info about this Phase:

- [move-tauri-to-wails.md](move-tauri-to-wails.md)
- [local-provider-implement.md](local-provider-implement.md)
- [local-provider-implement-full-workload.md](local-provider-implement-full-workload.md)


> **Production Phase 3 is in progress.** *(historical — see
> superseded notice above; completed via Phase 5)*
>After this phase complete, the desktop application is a pure Go+Wails build
>
>perfectly aligned with the project's "media scheduler, not media proxy/monitor" philosophy. 

> The Tauri/Rust shell and the Go sidecar process model have been permanently
> deprecated. fyom Desktop now runs as a true single-binary, single-process
> application built with Wails v2, with Go reinstated as the first-class backend
> citizen. 
>
> This phase eliminated all Sidecar lifecycle management, local TCP port 
> conflicts, and cross-language (Go-Rust) communication overhead. The Wails 
> `AssetServer` mechanism was utilized to intercept frontend HTTP requests 
> directly in Go memory, completely bypassing the local network stack for API calls.
>
> Furthermore, the `LocalProvider` playback architecture underwent a radical
> simplification ("Lean Edition"). All IPC state synchronization, real-time
> progress polling, and player lifecycle monitoring code were stripped out. 
> fyom now acts purely as a credential/URI issuer and immediately detaches 
> from the external player process.

### Headline Decisions (Confirmed)

- **Architecture: Unified Go Single-Process.** Wails wraps the Go backend natively. The Chi router handles both Wails internal WebView requests and headless C/S mode requests seamlessly.
- **Zero Local TCP Ports for Desktop.** The desktop app no longer binds to `127.0.0.1:27403`. API requests from the Vue frontend are routed directly to the Chi handler via Wails' internal `http.Handler` adapter.
- **Playback: Fire-and-Forget.** `LocalFileResolver` resolves the `file://` URI, launches the external player via `exec.Command`, and immediately returns. No IPC, no goroutines monitoring player state.
- **Progress Tracking Delegation.** Resume playback for local desktop media is delegated entirely to the external player's native memory (e.g., mpv's `--resume-playback`). fyom only tracks manual "Watched/Unwatched" states.

### Implementation Blueprint

#### 1. Scaffolding & Core Integration
- [x] Purge `src-tauri/` directory, Rust dependencies, and Tauri configuration files.
- [x] Initialize Wails project structure (`desktop.go`, `wails.json`).
- [x] Bind Wails `OnStartup` and `OnShutdown` lifecycle hooks to Go's DB initialization and graceful shutdown logic (done via MyGo Phase 5: `cmd/fyom/desktop.go` lifecycle + `internal/app` bootstrap shutdown)
- [x] Embed Vue `dist/` directory via `//go:embed` and register it with Wails `AssetServer`. (embedded via go:embed; served in-process through the `mygo://` protocol handler — see Phase 5)
- [x] Enable tray for Wails in fyom desktop mode (MyGo tray Show/Quit, Phase 5)

#### 2. API Routing & AssetServer Interception
- [x] Implement Wails custom `AssetServer` request handler. (`internal/desktop.NewHandler` served via the mygo protocol)
- [x] Route all `/api/v1/*` requests directly to the existing Go Chi router in-memory. (desktop mode: in-process Chi handler, no TCP port)
- [x] Serve static frontend assets for all non-API routes directly from the embedded `fs.FS`. (embedded frontend FS in the `internal/desktop` handler)
- [x] Ensure frontend Vue code requires zero changes (standard `fetch('/api/v1/...')` works transparently). (same-origin requests at `mygo://localhost/` in desktop mode)
- [x] Preserve dual-mode capability: `--mode serve` (headless HTTP server) vs desktop execution.

#### 3. Build Workflow & Config Resolution
- [x] Update `Taskfile.yml`: replace Tauri build commands with wails.
- [x] Update `flake.nix`: remove Rust + Tauri toolchain and introduce `wails3`
- [x] Fix and maintain build & release workflows for all build targets. (CI builds Linux amd64/arm64, macOS arm64/x64, Windows x64 plus multi-arch Docker; packaging in Phase 5)
- [x] Consolidate desktop player configuration into Go-native structs, loading from `fyom-desktop.json` or environment variables (`FYOM_EXTERNAL_PLAYER`, etc.) without Rust intervention. (`internal/desktop/config.go` + `FYOM_EXTERNAL_PLAYER*` env overrides; see `docs/desktop-config.md`)

> **Superseded (2026-12-11).** The lean file-URI playback below was not
> adopted; playback unified on in-page Liberika (9.10) and the external
> player launcher was removed. Its path-validation steps were adopted
> for server-side file serving (9.6). An external-player fallback has
> since shipped as a later, user-selected iteration (see 9.10).

#### 4. LocalProvider Lean Playback (Direct File URI)
- [x] Define `PlaybackURIResolver` interface and `PlaybackInfo` struct (simplified, no IPC fields). (superseded — not adopted; resolution lives in the desktop handler + `internal/pathguard`)
- [x] Implement `LocalFileResolver` with strict security checks: `filepath.Clean` prefix validation + `filepath.EvalSymlinks` re-validation against `AllowedRoots`. (equivalent checks in `internal/pathguard`; see 9.6)
- [x] Implement cross-platform `localPathToFileURI` using `url.URL` for safe percent-encoding (handling Windows drive letters `C:/` and UNC paths `//NAS/`). (superseded — `file://` URIs rejected by decision; plain absolute argv paths are passed instead, see note above)
- [x] Implement lean `PlayerInvoker`: translates `PlaybackInfo` to `exec.Command`, calls `cmd.Start()`, and immediately detaches. (`internal/playback` fire-and-forget launcher)
- [x] Remove all mpv JSON RPC, Unix Socket, and Windows Named Pipe communication code. (no such code exists in the tree)
- [x] Remove backend logic for real-time progress polling and `watch_progress` auto-updating during local desktop playback. (external playback has no live sync; resume position is seeded from the DB at launch)


### Positive Consequences

- **Elimination of Sidecar Overhead:** No more orphaned Go processes, port conflicts (`:27403`), or `FYOM_READY` readiness signal complexities. The app starts and stops instantly.
- **Unified Developer Experience:** The entire desktop application (frontend, backend, native OS integration) is now governed by a single language (Go) and a single build tool. Cross-language IPC debugging is permanently eliminated.
- **Extreme Codebase Reduction:** Removing IPC state syncing, Tauri event bridges, and Rust platform-specific surface code resulted in a massive "subtraction" of maintenance burden.
- **Seamless Cross-Compilation:** Building Windows `.exe` or macOS `.app` from Linux is now a single command, unblocked by the absence of CGO.

### Negative Consequences & Mitigations

- **Loss of Centralized Progress Tracking (Desktop):** Because fyom does not monitor the external player, the database will not record exact stop positions for local desktop playback.
  - *Mitigation:* Accepted trade-off. Users rely on the external player's native resume memory. The UI provides a prominent manual "Mark as Watched" toggle. Exact progress syncing is deferred to the future Flutter native client.
- **Slightly Larger Bundle Size:** Wails binaries include the Go runtime, making them slightly larger (10-15MB) than Tauri's ultra-small Rust bundles (3-8MB).
  - *Mitigation:* Irrelevant for a local media catalog tool. The benefits of Go's ecosystem and development speed far outweigh a few megabytes of disk space.

> 
> **Follow-up notes:**
> The Tauri era is officially over. The codebase is now primed for the upcoming Phase 4 (UI/UX Polish) and the eventual transition to the `Dart + Flutter` native client, which will consume the exact same REST API contract established here.



## Production Phase 4: Polish UI/UX & Metadata

> **Removed from scope** (deliberate, see Design North Star):
> per-item metadata overrides (layered global → library → item) and
> NFO write-back (Jellyfin-style bidirectional sync). Media files and
> NFO sidecars are read-only inputs at least through alpha; fyom
> never writes back to them. Catalog metadata lives only in fyom's
> database. Revisit only after alpha if the read-only stance changes.

- [x] Server-side genre filtering (query param, not client-side; done via `json_each()` membership filters - see Architecture Note)
- [x] Show-level status aggregation (derived at read time: explicit want_to_watch/dropped win, otherwise watched/watching derive from aired default-version episodes)
- [x] by-status pagination (page/limit with full total; library filtering applied in SQL)
- [ ] Code signing / notarization (still unsigned; releases ship SHA256SUMS, signing shelved pending certificate procurement)

## Production Phase 5: Desktop Migration: Wails3 to MyGo ✅

> The desktop shell moved from Wails v3 (`github.com/wailsapp/wails/v3`,
> alpha) to MyGo (`github.com/egoist/mygo`, currently
> `v1.0.0-beta.13`, pure Go, no cgo).
> Same single-binary, single-process shape: the Vue frontend and the Chi
> API are served in-process — now through MyGo's `mygo` protocol scheme
> (`mygo.Protocol.Handle("mygo", handler)`) instead of Wails' AssetServer.
> The existing `internal/desktop.NewHandler` (API + embedded assets + SPA
> fallback) is reused unchanged; only `cmd/fyom/desktop.go` was rewritten.
> Since 9.14 the default shell is the native `ui.View` UI and the
> WebView/`mygo://` path above remains as the `FYOM_DESKTOP_UI=web` opt-out.

- [x] Replace Wails shell with MyGo: window (1280x800), close-to-tray, tray
      Show/Quit menu, quit-time runtime shutdown after `App.Run` returns
- [x] Frontend runtime detection: `window.mygo` replaces `__WAILS__`
- [x] Delete Wails scaffolding (`build/{darwin,windows,linux,android,ios,docker}`,
      `build/config.yml`, `cmd/fyom/wails.json`, `nix/wails3.nix`,
      generated `frontend/bindings`); remove wails3 from Taskfile/flake/CI
- [x] CI platform jobs build with `task build:desktop` (CGO off, cross-compiled per-arch on one runner per OS)
      (Tauri/Rust leftovers removed); artifact is the plain `dist/fyom` binary
- [x] Go baseline raised 1.26.3 → 1.27.3 (MyGo requires Go ≥ 1.27)
- [x] Release packaging: Linux `.deb`, macOS `.app` (+ zip, and dmg
      when `hdiutil` is available), Windows zip, and Linux tarball
      via Taskfile packaging tasks; CI publishes per-arch desktop
      artifacts
- [x] Multi-arch Docker images (amd64/arm64) built from
      BUILDPLATFORM stages and published by CI, plus per-arch
      tarballs

> Trade-offs: Linux desktop requires GTK 4 at runtime (the Nix dev
> shell provides it); WebKitGTK 6.0 is only needed by the opt-out web
> shell, and libmpv (system library or `MYGO_NATIVE_MPV`) only by the
> embedded player. Liberika in-page playback was verified
> infeasible on Linux WebKitGTK (2026-12-11, see 9.10); the web shell
> therefore falls back to a user-selected external player (desktop
> runtime only), the native UI uses the external player for local
> files, and browser playback remains in-page.
> Packaging uses the Taskfile packaging tasks above rather than the
> `mygo` CLI.
> See [move-wails-to-mygo.md](move-wails-to-mygo.md).

---

