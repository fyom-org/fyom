# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Releases use a calendar version scheme `vYY.M.DD-alpha-N`; alpha releases
do not promise stability.

## [Unreleased]

## [v27.01.03] - 2027-01-03

### Changed
- Desktop: the detail page Status control and Clear button share one row
  with the status label, matching the web UI.
- Desktop: the detail page backdrop fills the whole content viewport
  and stays fixed behind the scrolling content, matching the web page's
  immersive background, with the bottom progress bar.
- Desktop: page content is centered in the window; wide pages cap at
  a maximum width and center instead of stretching to the right edge.
- Library: scrolling the poster wall down hides the title and
  filters so more posters fit; scrolling up shows them again.
  On the desktop app, that hide and show is animated.
- Desktop media detail uses the same watch-status labels and Clear
  action as the web UI.
- Frontend HTTP requests use the native `fetch` API. The `ofetch`
  dependency is removed.
- The Nix dev shell keeps the tools the Taskfile and CI invoke, and drops
  unused packages such as CMake, Ninja, libclang, dbmate, and a global
  TypeScript install.
- Nix flake inputs are refreshed. Playwright is pinned to 1.65.2 to match
  nixpkgs `playwright-driver`.
- Frontend packages are updated, including Vue 3.5.49, vue-i18n 11.7.4,
  vue-router 5.7.7, Pinia 4.1.1, and Vite 8.4.6.
- `/api/v1/library/continue` accepts optional `limit` (1–100, default 20)
  and `show_id`. Home Continue Watching still shows the 20 newest items.
- The sidebar no longer shows the signed-in username or a Sign out
  button in the desktop app or the web UI. Sign out remains on the
  Profile page.
- A fyom client connected to a remote server can change that server's
  admin settings, users, libraries, permissions, providers, and media.
  Remote library forms take a server path; the local folder picker
  stays on the machine that owns the files.
- Library density is now set on the Profile page in both the desktop
  app and the web UI. Library pages still apply the saved comfortable
  or compact grid.
- Embedded playback uses `mygo-player` v0.9.7, matching MyGo
  v1.0.0-beta.20.
- Browser playback uses upstream `@aimessoft/liberika-web` 0.4.0
  instead of the fyom-org fork. Pitch-preserving trick-play stays in
  the upstream package.

### Added
- Desktop: a toolbar button collapses and expands the sidebar, and
  the choice persists between launches.
- Browser player: the subtitle menu lists playable embedded SubRip,
  WebVTT and PGS tracks, not only ASS/SSA.
- Native UI: TV show pages group episodes by season and can expand or
  collapse each group. Profile has the same **Default expand seasons**
  control as the web UI; the choice stays on this device.
- Library: a list view alongside the poster grid. Profile now has a
  Grid/List control on both the desktop app and the web UI; the choice
  stays on this device.
- Profile: a **Show cast** control on both the desktop app and the web
  UI. Turning it off hides the cast list on media detail pages; the
  choice stays on this device.
- Release: Windows ARM64 server and desktop zips
  (`fyom-server-VERSION-windows-arm64.zip`,
  `fyom-desktop-VERSION-windows-arm64.zip`). The Windows CI job
  cross-compiles arm64 on the x64 runner.

### Fixed
- Desktop player: Forward after leaving a finished title opens the
  built-in player again, instead of saying it is unavailable.
- Desktop library: Load more now shows one Loading label, next to the
  button. The extra Loading above the poster wall is gone, including the
  one that appeared once when the library opened.
- Desktop library: Load more no longer dims the poster wall and then
  restores it, which made the page flash.
- Desktop library: opening the page no longer fetches the first page
  again after the posters appear, which dimmed the wall and flashed.
- Marking a movie, episode, or show as Watched now shows Watched in the
  library and detail pages. A show marks its aired episodes watched, and
  leftover progress leaves Continue Watching.
- Clearing a show after it was marked Watched also clears those episode
  statuses, so episodes no longer stay Watched.
- Series detail Play resumes an in-progress episode even when that
  episode is outside the home Continue Watching window of 20 items.
- Browser player: the audio and subtitle menus show the track that is
  selected after a switch, and after the preferred default track is
  applied on open.
- Desktop: Profile change-password fields now show the current, new,
  and confirm labels and placeholders, matching the rest of the native
  forms.
- Desktop: **Load more** on the library page keeps the current scroll
  position instead of jumping back to the top.
- Release: Windows CI accepts the Taskfile output names `dist/fyom`
  and `dist/fyom-desktop` as well as the `.exe` suffixed copies, so
  the collect step no longer fails after a successful zip package.
- Desktop (macOS): **Play with external player** detects IINA and VLC
  from their `.app` bundles under `/Applications` and `~/Applications`,
  including a configured `.app` path. IINA launches through `iina-cli`
  with `--no-stdin` and the saved start offset; VLC launches through
  the bundle executable. A machine with only IINA or VLC installed no
  longer falls through to the system opener or reports that no player
  was found.

## [v27.01.02] - 2027-01-02

### Added
- Android TV: the Android package appears on a television launcher and uses
  a remote-first layout. The D-pad walks the section rail, shelves and poster
  grid; OK opens a title or a select, and the player follows OK, arrows, Back
  and the remote's media keys. With no saved server the TV client scans the
  LAN once.

### Changed
- MyGo (native desktop/mobile UI) is upgraded to `v1.0.0-beta.20`.
- Release: macOS server and desktop packages are cross-compiled on
  Linux. Tagged releases no longer attach an unsigned iOS IPA.

### Fixed
- Desktop: quitting works again from Cmd+Q, the app menu, the Dock and the
  tray menu. Close-to-tray no longer cancels the quit by keeping the window
  open; closing the window still hides it.
- Desktop (macOS): clicking the Dock icon brings the hidden window back.
- Android: Nearby servers scan uses the system NSD browser, so Android 11+
  no longer fails with "Could not scan this network."

## [v26.12.26] - 2026-12-26

### Added
- Admin System: Recent Imports can clear completed, failed, and cancelled
  history after confirmation. Pending/running imports are preserved and the
  statistics/list refresh immediately after deletion.
- Import: ordinary candidates are parsed and committed in small batches, so
  Library readers can see new media before the whole scan finishes. Web and
  native Libraries poll permission-filtered active imports, refresh loaded
  cards during the scan, and reconcile once more when the import ends.
- Import: unchanged shows and non-versioned movies/episodes now skip NFO
  parsing on rescans through pre-parse signature checks. Full snapshots and
  missing-item reconciliation still run; version groups intentionally keep
  the existing full reconcile path in this increment.
- Desktop (native UI): the mouse pointer hides with the playback controls
  after an idle period and reappears when the mouse moves.

### Changed
- Admin System: redesigned health overview with actionable status, clearer
  metric cards, responsive import/storage panels, storage percentages, and
  refresh timestamps. Refresh failures now preserve already loaded data.
- Local artwork URLs stay stable within one-hour signing windows instead of
  changing on every API response. Poster, backdrop and logo URLs include an
  artwork revision so library refreshes can reuse browser/native caches while
  artwork updates still produce a new URL; actor thumbnails use the same
  hourly signing window.

### Removed
- Desktop (native UI): removed the redundant **Mark as played** button from
  media details. Watch status remains available through the status selector.

### Fixed
- Admin Media: multiple versions of one movie now appear as one logical row
  and one paginated result, using the same representative-version rule as
  the media library. Version details and playback are unchanged.
- Desktop (native UI): Library clears its Loading indicator after the page
  request finishes. The footer indicator now follows the reactive busy
  signal instead of remaining mounted from the initial render.
- Desktop (native UI): movie Cast now appears for NFO actor types with casing
  or whitespace variations. Media responses accept those variants when
  splitting cast and guest stars instead of filtering every actor out.
- Desktop (native UI): saving Profile preferences preserves the administrator
  role and Admin navigation. The native API client now unwraps the updated
  user returned by the preferences endpoint.
- Desktop (native UI): external subtitle labels match the web player,
  including language, title, default/forced/hearing-impaired flags and the
  original filename fallback instead of temporary download paths.
- Desktop (native UI): **Play with external player** now launches remote
  media on the client using its presigned URL and saved position. Local
  playback with mpv no longer fails on resume because of an invalid start
  offset.
- Desktop (native UI): the Profile page places its primary Save button below
  the preferred audio/subtitle language fields. The same action saves the
  interface, audio and subtitle language preferences.

## [v26.12.25] - 2026-12-25

### Added
- Desktop (native UI): scrolling over the player adjusts the volume.

### Changed
- MyGo (native desktop/mobile UI) is upgraded to `v1.0.0-beta.16`.
- Runtime: bundled libmpv is updated to `v0.42.0-r2-fyom`, including
  native Linux HTTPS support.

### Fixed
- Desktop (native UI): remote HTTPS media uses libmpv's native transport
  without a Go bridge. Remote subtitles use the authenticated API, and
  asynchronous player-open failures are shown instead of leaving playback
  stuck at 0:00.

## [v26.12.24] - 2026-12-24

### Added
- Mobile: Android and iOS packages now build from the client-only
  `cmd/fyom-mobile` entry point, keeping the server runtime, SQLite/AWS
  dependencies and embedded web frontend out of the packages. Mobile
  builds no longer require `frontend/dist`, and a dependency-graph check
  guards the boundary in CI.
- Desktop (native UI): the desktop shell now combines the embedded
  standalone runtime with the mobile-style saved-server client. "This
  device" is a built-in, non-removable server and the default first-run
  choice; "Change server" switches between local and remote servers
  while remembering the last choice. Local keeps full administration
  and remote servers stay read-only. The `FYOM_DESKTOP_UI=web` fallback
  remains standalone-only.
- LAN discovery (server): `serve` mode advertises `_fyom._tcp` over mDNS
  after binding its listener, with a persistent random node id and a
  configurable display name. `discovery.enabled` / `FYOM_DISCOVERY_ENABLED`
  controls the announcement; desktop mode never advertises, and the node
  id is not an authentication credential.
- LAN discovery (client): the native LAN server page can scan for
  `_fyom._tcp` candidates, show their addresses, and add one after a
  normal status check. Scanning never auto-saves, auto-connects, or
  changes certificate trust; multi-address candidates try each address.
- LAN discovery (mobile): `internal/discovery/mobileplugin` gives
  Android a Wi-Fi multicast lock for the Go mDNS browser and uses
  Network.framework Bonjour on iOS, avoiding the separately approved
  raw-multicast entitlement there. Native candidates are normalized
  before the same check-before-save flow; native builds and device QA
  remain environment-gated.
- Packaging: 19 assets ship for this release (desktop builds, server
  archives, per-ABI Android APKs plus the universal AAB, unsigned iOS IPA
  and SHA256SUMS): Android arm64-v8a 43.3 MB, x86_64 49.7 MB, AAB 39.8 MB,
  iOS IPA 18.9 MB. Container image
  `ghcr.io/fyom-org/fyom:v26.12.24`, digest
  `sha256:b4eb2ecf506dca1040d05d778e74b9ea235c3cd84e9cb0493ab12af46234affe`.
  The Nix flake package tracks `26.12.24` with refreshed vendor and
  release-source hashes, and release builds pin macOS desktop jobs to
  `macos-15`.

### Changed
- Native dashboard: clicking a Continue Watching card now opens the
  item detail page, matching the web UI, instead of starting playback
  directly.
- Go module dependencies refreshed, including `mygo-player` v0.9.5.

### Fixed
- NFO external IDs: legacy `<id>` values shaped like IMDb IDs (`tt...`)
  are no longer stored as TVDB IDs, so movie NFOs without a real
  `<tvdbid>` no longer generate broken TVDB links. Episode NFOs now also
  map legacy `<imdbid>`, `<tmdbid>`, and `<tvdbid>` fields. Existing
  rows can be corrected with `fyom --mode repair` (dry-run by default,
  then `--apply`).
- iOS discovery plugin: fixed the Network.framework browse handler
  signature and removed redundant optional chaining so the iOS client
  compiles in CI.

## [v26.12.23-alpha-15] - 2026-12-23

### Added
- Episode multiple versions: files in one show and season directory
  with the same filename episode identity (`SxxEyy` or `1x01`) group as
  versions of one logical episode regardless of resolution or edition
  label, using the filename identity rather than NFO season/episode
  overrides. Multi-episode files and files without a filename identity
  stay standalone.
- Each episode version remains a separate media row with exactly one
  default; listings, counts, Continue Watching and navigation use one
  representative row, while the detail page lists every version and
  Play targets the selected one. A missing default falls back to an
  available sibling and promotes it, and Admin **Check missing** now
  checks episodes too.
- Episode watch progress and user status follow the logical episode:
  switching the default transfers them, with the newer `updated_at`
  winning on conflict. Existing movie version groups keep their
  identity and behavior.
- FTS5 media title search: public and admin search use a trigram
  candidate index over `title` and `sort_title`, verified with the
  original `LIKE` predicate, while preserving result semantics. The
  stable rowid mapping in `media_search_documents` survives `VACUUM`
  and renumbering; triggers keep it in sync and the migration backfills
  existing rows. Short queries, wildcards, invalid UTF-8, broad matches
  and a missing/corrupt index fall back to `LIKE`; admin escaping and
  show/episode grouping remain unchanged.
- Migrations: `0030_media_search_fts` creates the FTS5 table, triggers
  and backfill; `0031_stable_version_groups` normalizes duplicate
  defaults, enforces one default per non-empty version group, and adds
  an episode version-group index while preserving movie group IDs.
- Packaging: the Nix flake package tracks release `26.12.23-alpha-15`,
  with refreshed Go module vendor hash and release-source hash;
  `nix build .#fyom` was verified on x86_64-linux.

### Changed
- MyGo (native desktop/mobile UI) upgraded to `v1.0.0-beta.15`; the
  custom scheme handler moved to its new protocol package.
- Episode lists, counts, show episode listings, user status aggregation
  and Continue Watching deduplicate version groups to one representative
  row.
- Episode navigation in Web and MyGo anchors on the default version ID,
  keeping the list, detail page, player and next-episode action aligned
  even when a non-default version is selected.

## [v26.12.22-alpha-14] - 2026-12-22

### Added
- Libraries in Web and MyGo: a visual pass adds skeleton loading, clearer
  empty/error states, localized sort labels and status badges, and a
  comfortable/compact density control; cards keep metadata together and
  genres/filters are easier to scan. Status filtering reaches
  `/api/v1/library/by-status` (including derived show statuses and a
  validated `library_id`), and MyGo gains a multi-library selector while
  cancelling stale debounced catalog requests.
- Continue Watching is a horizontal, touch-friendly strip with 16:9
  artwork, progress and remaining time; films without a backdrop fall
  back to their poster. Episodes identify the show instead of the
  episode as the title and show the show title, episode code and
  episode title, with `/library/continue` returning `show_title`.
- Player (Web and MyGo): an aspect-ratio selector offers Auto, 16:9,
  4:3, 1:1 and 21:9; Auto restores the source ratio and native playback
  maps the choice to mpv's `video-aspect-override`.
- User management: a new Web admin page at `/admin/users` and matching
  desktop MyGo controls list, search, create local users, change roles,
  enable/disable accounts, reset passwords and delete users. Server-side
  admin-user endpoints protect guest accounts, prevent admin lockout or
  self-password resets, require at least one active admin, clean up
  user state on deletion and grant the default library to new users;
  LAN and phone admin pages stay read-only.
- Sessions: a foreground 401 ends the session once and returns to
  sign-in with an expired-session notice, preserving the current page
  as the post-login destination and prefilling the last non-guest
  username. Background progress and polling stay silent; 403 and
  wrong-password responses do not end the session. Web and MyGo desktop
  and phone clients share this behavior.
- Packaging: 19 assets ship for this release (desktop builds, server
  archives, per-ABI Android APKs plus the universal AAB, unsigned iOS IPA
  and SHA256SUMS): Android arm64-v8a 63.7 MB, x86_64 70.3 MB, AAB 57.0 MB,
  iOS IPA 27.4 MB. Container image
  `ghcr.io/fyom-org/fyom:v26.12.22-alpha-14`, digest
  `sha256:dd5528b49be9aa82bb9dcfe8b9005784d00bd946ab7d4a22d38ba099395fdf77`.

### Changed
- Watch-status labels use localized, accessible pills with a colored
  dot; long labels truncate without escaping cards and wording is
  consistent across filters, cards and detail pages.
- MyGo media grids compute row height from density, window width and
  sidebar instead of a fixed cell height.
- The Nix dev shell supplies `pango` in its runtime library path, fixing
  text-less MyGo test output in CI without changing installed runtime
  requirements.

## [v26.12.21-alpha-13] - 2026-12-21

### Added
- Mobile: the player takes touch gestures. A horizontal swipe seeks,
  a vertical swipe on the left half dims the picture and on the right
  half changes the volume, and a long press plays faster until released;
  a gesture chip names the value while it lasts.
- Mobile: fullscreen hides the system bars, turns the phone on its side
  and runs the video under the cutout, with the controls padded clear of
  it; the choice carries over to the next episode, and Back leaves
  fullscreen before it leaves the player.
- Mobile: in fullscreen a tap reveals the controls and a quick second tap
  pauses or resumes; swipes that begin in a system gesture strip are left
  to the system.
- Mobile: a saved server can allow a self-signed TLS certificate. The
  per-server option covers that server's API, posters, streams and
  subtitles; external URLs keep certificate verification.

### Changed
- Mobile: the player hands its stream address to another app instead of
  offering the server's external players: **Copy stream URL** and **Open
  in another app** (the system share sheet) resolve a fresh presigned URL
  on every tap. The server's external-player endpoints now answer only
  local callers, so a client on the LAN can no longer start a player on
  the server's machine.
- Player (web): the picture-in-picture button was removed, along with its
  `p` shortcut and strings. The native player never had one: it renders
  through libmpv rather than a platform video layer.
- Mobile: the admin pages are read-only. Settings, permissions, providers,
  media deletion, missing items and library maintenance show the server's
  state with their controls disabled, and point at the server's web admin.
- Docs: transport security is written down — plain HTTP carries the
  session token, so use a trusted LAN or HTTPS; a self-signed certificate
  needs the per-server opt-in.
- Packaging: the Nix flake package tracks this release — the version, the
  Go module vendor hash and the release-source hash were refreshed, and
  `nix build .#fyom` was verified on x86_64-linux.

## [v26.12.20-alpha-12] - 2026-12-20

### Added
- The native desktop UI adapts to phone widths: a compact header with a
  back button, bottom tabs (Home, Library, Profile, Admin), an admin hub
  of list rows, 44-DIP touch targets and bottom-sheet player settings.
- Mobile build groundwork: the bundled libmpv fork (`fyom-org/fork-mpv`)
  publishes Android (arm64-v8a, x86_64) and iOS (device and simulator)
  runtime artifacts as `v0.42.0-r1-fyom`; the mobile builds bundle them.
- Mobile packages: tagged releases build per-ABI Android `.apk` files
  (arm64-v8a for phones, x86_64 for emulators) plus a universal `.aab`,
  and an unsigned iOS `.ipa`, from the same Go app, bundling the pinned
  libmpv runtimes; they are debug-signed/unsigned for sideloading, not
  stores.
- Mobile: phones are LAN clients. The app keeps a list of fyom servers
  (add, edit, remove, switch), stores a session per server, reconnects
  to the active one on launch, and streams from the server with the
  embedded player; an unreachable server shows Retry and Change server
  without discarding the session. Library creation is hidden on phones
  with a pointer to the server's web admin.
- Mobile: a touch opens a poster on the first tap (desktop keeps its
  double click), and server, profile, and worker settings follow the
  phone layout.

### Fixed
- Mobile: an episode auto-advances into the next one against a LAN
  server, whose item responses name the show in `show_id` rather than
  `parent_id`.
- Mobile: session tokens are kept in the platform credential store
  (Android Keystore, iOS Keychain); older builds' plaintext token files
  are migrated on launch and removed. Desktops keep their file fallback
  only where no credential store exists.
- Desktop and mobile: poster cards in the Home and Library grids fill
  their cell again instead of shrinking to the title text's width (a
  regression from the phone layout).
- Android: creating a library works end to end. The form names the missing
  field instead of a generic message, the folder picker runs off the UI
  thread with a "copying" status and reports its errors, and folders the
  picker copies are moved from the cache into app data so a library keeps
  its files when the system clears the cache.
- Native desktop: creating an account returns to the sign-in form with a
  success notice and the username filled in, matching the web UI;
  registration no longer signs in automatically.
- Android: the app no longer crashes at startup on x86_64 emulators
  (SQLite's raw `unlink` syscall is blocked by the app seccomp policy;
  Android now keeps a truncated rollback journal and in-memory temp
  tables instead of WAL).

### Changed
- Mobile: documented the client model — phones connect to a fyom server on
  the same network, and libraries are created and scanned there instead of
  on the device (`docs/mobile-client.md`); the app-side work is tracked in
  ROADMAP.
- Docs: `CHANGELOG.md` moved to `docs/CHANGELOG.md`; the documentation
  site, README and ROADMAP links were updated.
- Desktop packaging: bundled libmpv updated from v0.42.0-fyom to
  v0.42.0-r1-fyom.

## [v26.12.18-alpha-11] - 2026-12-18

### Added
- Player: horizontal touch swipe on the canvas seeks (preview while
  dragging, committed on release).
- Desktop: playback speeds up to 4x (0.50, 1.00, 1.25, 1.50, 2.00, 3.00,
  4.00x).
- Desktop: hold the mouse button or an arrow key on the stage to play at a
  boosted speed until release.
- Browser playback: hold the mouse button or an arrow key on the stage to
  play at a boosted speed until release; an arrow key still seeks when
  tapped.
- Browser playback: the player keys work as soon as the page opens, with
  no need to click the video first.
- Browser playback: the Up/Down keys and M show the volume when they
  change it.
- Desktop: the app icon on the windows.
- Docs: a documentation site (Rspress, GitHub Pages) at
  https://fyom.yon.im/, in English, Simplified Chinese and Japanese.

### Changed
- Go module path renamed from `github.com/fyom/fyom` to
  `github.com/fyom-org/fyom`, matching the repository host.
- Removed the unused `auth.refresh_expiry_hours` config key and the
  unreachable sidecar run mode (`RunModeSidecar`, port `:27403`).
- Desktop packaging: bundled libmpv updated from v0.41.0-r1-fyom to
  v0.42.0-fyom.
- Dependencies: Go modules updated, among them mygo v1.0.0-beta.14 and
  mygo-player v0.9.2.

### Fixed
- Desktop: a held arrow key no longer steps before the speed boost, and
  holding one no longer steps repeatedly.
- Desktop packaging: on a bundled libmpv upgrade, the previous version's
  libraries no longer stay beside the new ones.
- Dev shell (Nix): the desktop app can open the file chooser again; the
  GTK 4 settings schemas were missing from `XDG_DATA_DIRS`.
- Frontend: `show_id` and `language` are declared on `MediaItem`.

## [v26.12.16-alpha-10] - 2026-12-16

### Added
- Browser playback: persist and resume playback progress across sessions.
- Desktop: resume directly from "Continue Watching".
- Series play button resolves the last-watched episode.
- Desktop: immersive player window with gradient chrome scrims.
- Desktop: immersive detail hero with poster and title logo.
- Client: logo and detail fields on the media item DTO.

### Changed
- Frontend: removed the status icon badge from media cards.

### Fixed
- Frontend: normalized the continue-watching response shape.

## [v26.12.15-alpha-9] - 2026-12-15

### Added
- Importer: skip unchanged items via a stored import signature (migration 0027).
- Importer: reconcile missing items during the scan itself.
- Importer: enforce single-flight imports per library.
- Importer: bounded-concurrency snapshot and reconciliation.
- Per-user preferred audio and subtitle languages (migrations 0028, 0029),
  driving the default track pick in the web and desktop players.
- Native desktop UI (MyGo `ui.View`) as the default desktop shell;
  `FYOM_DESKTOP_UI=web` opts back into the Vue WebView shell.
- Go API client (`internal/client`) for the native UI, plus consumer and
  admin pages (login, dashboard, library, detail, player, profile,
  libraries, media, missing, permissions, providers, system, settings).
- Embedded libmpv player (`arixbit/mygo-player` v0.9.0) with subtitle and
  audio track selection, chapters, speed and auto-next episode.
- Native OIDC sign-in over a one-shot loopback listener (RFC 8252).
- libmpv runtime bundled into packaged desktop builds.
- Guest entry on the web login page.
- `guest_enabled` exposed in the system status.

### Fixed
- Importer: primary rating follows the NFO default flag, normalized to /10.
- Player: touch swipes stream continuously on the canvas.
- Detail: NFO paragraph breaks preserved in the overview text.
- Desktop: player icons, chrome hide timing, auto-next episode and audio
  track selection repairs.
- Desktop: programmatic track sync no longer disables audio.

## [v26.12.14-alpha-8] - 2026-12-14

### Added
- Episode detail: previous/next episode navigation.
- Player: auto-advance to the next episode, with prev/next buttons.
- Player: touch gestures for brightness, volume and long-press speed boost.
- Detail: per-source NFO ratings (migration 0026).
- Detail: NFO outline backs up a missing overview.
- Detail: external IDs rendered as IMDb/TMDB/TVDB links.
- Detail: labeled rows for genres, directors, writers, studios, countries
  and tags.
- Actor thumbs resolved at import and served as presigned URLs.
- Player: absolute stream URL copy for external players.

### Fixed
- Detail: release date chip falls back to premiered.
- Detail: MPAA badge shown once; episode rating deduplicated.
- Media: `file_name` exposed on item responses; downloads named after the file.
- i18n: corrected the zh episode label to 单集.

## [v26.12.13-alpha-7] - 2026-12-13

### Added
- Nix package, NixOS module and `nix run` support.
- `auth.presign_expiry_hours` config and `FYOM_AUTH_PRESIGN_EXPIRY_HOURS`
  env var; presigned URL lifetime defaults to 24h.
- Default DB path falls back to the working directory when the binary
  directory is not writable.
- Player: landscape lock on handheld fullscreen.
- Releases publish SHA256SUMS.

### Changed
- Player: `@fyom-org/liberika-web` 0.3.12 for pitch-preserving trick-play.

### Fixed
- Admin: missing-item deletion scoped by library; show deletes cascade
  from the library endpoint.
- Admin media page rebuilt on the grouped listing API.

## [v26.12.12-alpha-6] - 2026-12-12

### Added
- Server and desktop release packages distributed separately.
- CLI: default run mode chosen by executable name and overridable at build
  time.
- Guest user: optional read-only anonymous browsing (migration 0025).
- OIDC single sign-on (migration 0024), including panel configuration with
  env precedence.
- By-status endpoint pagination and derived show status.

### Fixed
- Build: zip entries actually deflated.
- Build: real UTC build timestamps in CI.
- Lint: revive checks in OIDC and test code.
- Web: guest session probing during bootstrap.

## [v26.12.11-alpha-5] - 2026-12-11

### Added
- Same-directory external subtitles, loaded by default.
- Server-side filters for JSON columns via `json_each()`.
- Multiple versions of one movie (migration 0023) with a version picker on
  the detail page.
- Capability probe and external player selection UI (web).
- External player fallback backend.
- Import progress visualization; cancel a running import on library delete.
- Overhauled storage providers and library permissions admin pages.
- Release packaging: `.deb`, macOS `.app`, Windows zip.

### Fixed
- Server: local file serving restricted to library roots.
- Build: desktop shell gated behind the `desktop` build tag.
- CI: macOS Intel and Linux ARM64 artifacts.

## [v26.12.10-alpha-4] - 2026-12-10

### Added
- In-page Liberika WASM player with modern controls.

### Changed
- Desktop: external player launcher removed; playback unified on Liberika.
- Docker: multi-arch image (amd64/arm64) built from BUILDPLATFORM stages.

### Fixed
- Static: WASM assets served with `application/wasm` MIME type.

## [v26.12.09-alpha-3] - 2026-12-09

### Added
- First-run self-registration: zero users by design, the first registered
  account becomes admin.
- JWT secret resolved from config or a DB-persisted generated value.
- Repair mode: dry-run-first repair service for legacy importer corruption.
- Build: frontend package manager migrated from pnpm to Bun.

### Changed
- Desktop shell migrated from Wails3 to MyGo.
- SQL migrations embedded in the binary.
- Config: `db_path` replaces the unknown `data_dir` key.

### Fixed
- Config: `FYOM_*` env mapping for keys containing underscores.
- Build: frontend install/build serialized under a single lock.
- Repository: relative SQLite paths absolutized.

## [v26.06.20-alpha-2] - 2026-06-20

### Changed
- Build: default server port changed to 27402; Docker assets moved under
  `docker/`.
- Frontend: axios replaced with ofetch.
- Taskfile consolidated internal helpers.

### Fixed
- Desktop: config path resolution hardened.
- Repository: nullable media parent IDs stored as null.

## [v26.06.20-alpha-1] - 2026-06-20

Initial alpha.
