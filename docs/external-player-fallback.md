# External Player Fallback: User-Operated Playback on Desktop

## Background (What)

Playback is unified on the in-page Liberika WASM player:
the server issues Range-capable presigned stream URLs and never
transcodes. Two facts limit that path:

1. **Liberika is infeasible in the Linux MyGo desktop shell.** Verified
   2026-12-11: WebKitGTK does not expose the WebCodecs APIs Liberika
   needs. This is an absent-API problem in that WebView, not a
   configuration problem. Browser playback on capable runtimes is
   unaffected.
2. **Codec coverage differs per runtime.** Even where WebCodecs exists,
   browser codec support is narrower than a native player's (for
   example HEVC Rext is not decodable in Chrome on Linux), and fyom
   does not transcode by design. Unsupported files need somewhere to go.

Desktop architecture constraint: in desktop mode the Go process binds
no TCP port (the one exception is the native UI's one-shot OIDC
loopback listener); the Vue frontend (web shell) and the Chi API are
served in-process through MyGo's `mygo://` protocol, while the
default native UI talks to the same in-process Chi router through a
Go API client. An external player cannot reach `mygo://`, so
whatever fyom hands it must be a filesystem path or a URL reachable
without fyom (for example an S3 presigned URL).

Supersedes the playback parts of the Wails-era blueprint in
`history/local-provider-implement.md` (fire-and-forget file URI issuance),
whose path-validation guidance was already adopted for server-side
file serving. The Tauri-era sidecar+IPC design in
`history/external-mpv-sidecar-playback.md` remains superseded.

### Alternatives considered

| Option | Verdict | Reason |
|---|---|---|
| `arixbit/mygo-player` (libmpv in MyGo native UI) | Planned (successor integration) | Re-verified against the repo: it now targets `egoist/mygo v1.0.0-beta.13` (the same line fyom builds against), is zero-cgo on desktops with prebuilt libmpv libraries, and provides track selection, subtitle/audio timing and chapters. The successor work integrates it as the desktop player (replacing the `ui.Video` streamed path in the native UI) and must reconcile libmpv bundling with fyom's Taskfile packaging builds; fyom has not yet measured its own 4K content with it. The earlier deferral (2026-12, pinned to `v0.11.1`) is superseded by this plan. |
| MyGo CEF mode | Rejected for now | Stock CEF builds ship without proprietary codecs (H.264, AAC) that most fyom media needs; large bundle. Not verified by this project. |
| Hand playback to the system browser | Rejected | Needs a local TCP listener, breaking the desktop zero-port invariant. |

---

## Decision (What will be)

**Two playback paths, operated by the user.** Liberika in-page remains
the default everywhere it works. An external native player is the
fallback for runtimes or codecs where in-page playback cannot work.
The capability probe only **diagnoses**; it never silently switches
paths, and it never chooses a player for the user.

```
detail page / player page
        |
        |-- Play (in-page Liberika) ......... default everywhere
        |
        `-- Play with external player ....... desktop runtime only
                |
                +-- player selection list (detected drivers,
                |    last choice remembered)
                |
                `-- POST /api/v1/media/{id}/external-play
```

Rules:

1. **External playback exists only in the desktop runtime.** The
   routes are always registered, but the handler refuses with 404
   unless the desktop runtime supplied an external launcher. A
   server host never starts a process on a client's request.
2. **Local targets are plain absolute OS paths passed as argv**,
   never `file://` URIs and never shell strings. Skipping URI
   construction removes the percent-encoding/UNC-form bug class for
   subprocess launch; the remaining `--` separator protects names
   starting with a dash.
3. **Remote (redirectable) targets are presigned URLs** minted with a
   long expiry for the launch (a one-hour URL dies mid-movie on a
   later seek). The opener fallback is never used for URL targets.
4. **Launch is fire-and-forget with reap-only waiting**: start,
   detach, reap the zombie, return. No IPC, no lifecycle monitoring,
   no live progress write-back during external playback.
5. **Resume is seeded from fyom's database at launch**: the saved
   canonical progress position is passed as the player's start offset
   (mpv/VLC dialect; unsupported drivers launch from the beginning
   and say so in the selection list). Launch also performs the same
   status transition as in-page playback start (none/want-to-watch
   becomes watching, dropped preserved), canonicalized to the
   default version for grouped items. Progress during external
   playback is not synced back; users finish with Mark as Watched.
   This is a deliberate trade-off (see Negative), kept because the
   alternative (player-native resume memory) would fork progress
   between windows.
6. **In a browser** the fallback for an incapable runtime or an
   unsupported codec is an error card with "Copy stream URL" and
   "Download original file". A browser cannot start a local process;
   headless servers must never start one either.

---

## Engineering Details (How to do)

### 1. Capability probe (frontend, diagnostic only)

Pure injectable function, unit-tested with a fake environment:
`frontend/src/lib/player/capability.ts` exposing
`probePlaybackCapability()` returning `{ ok, missing }` over
`secure_context`, `video_decoder`, `audio_decoder`,
`offscreen_canvas`, `webgl2`, `web_audio`.

Notes:

- The `secure_context` item must be validated against the `mygo://`
  scheme on each desktop platform before it is trusted to gate
  anything; a custom scheme may not count as a secure context even
  where WebCodecs exists. The probe result feeds card copy, never an
  automatic switch.
- Codec support for a specific file is only known when Liberika
  fails to open it; that error routes to the same fallback card.
- `webgl2` is required in practice: Liberika aborts with a WebGL2
  unavailable error on WebKitGTK, which the probe now catches up
  front instead of after a failed init.

### 2. Player drivers and selection

The backend owns a small driver registry; each driver knows how to
detect itself, whether it supports a start offset, and how to build
argv. The frontend selection list is populated from
`GET /api/v1/media/external-players` (desktop-mounted alongside the
launch endpoint) and shows only detected drivers.

Both endpoints answer only a caller on the host: the desktop app's
in-process transport (no `RemoteAddr`), the desktop shell's `mygo://`
scheme, or a loopback TCP peer, and never a forwarded request. Every
other client gets 404, because the drivers start programs on the
machine running fyom. A phone is a client, so its player offers **Copy
stream URL** and **Open in another app** instead (see
[mobile-client.md](mobile-client.md#external-players)).

| Driver | Platforms | Detection | Start offset | Notes |
|---|---|---|---|---|
| mpv | Linux/macOS/Windows | `LookPath("mpv")`, then well-known paths (`/opt/homebrew/bin/mpv`, `/usr/local/bin/mpv`, `/opt/local/bin/mpv`, `%ProgramFiles%\mpv\mpv.exe`); on macOS also `mpv.app` under `/Applications` and `~/Applications` | `--start=N` | Also `--sub-auto=fuzzy` for same-directory sidecars |
| VLC | Linux/Windows CLI; macOS app bundle | macOS: `VLC.app` under `/Applications` and `~/Applications`, then `LookPath("vlc")` and well-known CLI paths; other platforms: `LookPath("vlc")` then well-known CLI paths | `--start-time=N` | macOS launches `VLC.app/Contents/MacOS/VLC` |
| IINA | macOS only | `IINA.app` under `/Applications` and `~/Applications`, requiring `Contents/MacOS/iina-cli` or `IINA` | `--no-stdin` and `--mpv-start=Ns` via `iina-cli` | App bundles are directories; detection checks the bundle executable, not `fileExists` on the `.app` path |
| Generic opener | all | `xdg-open` / `open` / `explorer.exe` | unsupported (labelled in UI) | Local path targets only; never URL targets |

Resolution order for an unrequested launch: configured command
(desktop config, driver kind inferred from its basename) wins, then
the first detected driver in mpv, VLC, IINA, generic order. A
configured command with a `{target}` placeholder in `player.args`
gets substitution; without one, the target is appended last (after
a `--` separator where the driver supports it). The user's last
choice is remembered in frontend local storage and preselected.

macOS launches IINA and VLC through the executables inside the
detected `.app` bundle. Detached process creation is shared with
Linux. Bundle detection is covered by unit tests with fake `.app`
trees; a packaged macOS desktop build still needs a manual launch
check on that OS.

### 3. Endpoint contract

```
POST /api/v1/media/{id}/external-play
Authorization: Bearer token

200  { "launched": true, "player": "mpv", "position": 123 }
```

Request may carry an optional JSON body `{ "player": "vlc" }` naming a
driver id from the players list; omitted means resolution order.
Errors use the existing envelope with a new `playback_*` code family
(add codes to `pkg/errors/codes.go` plus `api_error.*` keys in en, zh,
and ja with full parity):

| Code | HTTP | When |
---|---|---|
| `playback_not_playable` | 400 | Item is a show (not a playable file) |
| `playback_file_not_found` | 404 | Local file missing or item flagged missing |
| `playback_path_not_allowed` | 403 | Path escapes allowed roots (textual or symlink) |
| `playback_player_not_found` | 503 | No usable player resolved |
| `playback_launch_failed` | 500 | Process start failed |

Auth, library-access and not-found errors reuse existing codes.

### 4. Mounting (desktop-only)

The server gains an optional external-launcher dependency, supplied
only by the desktop runtime (MyGo in-process). The routes are always
registered; without a launcher the handlers refuse with 404 before
touching any target, so no code path can start a process on a server
host. Conditional mounting was avoided because the presigned-media
mount under the same prefix intercepts unmatched paths first
(chi mount middleware runs before miss handling).
The desktop runtime loads player configuration from the desktop
config file (see
`docs/desktop-config.md` schema: `player.command`, `player.args`,
`player.allowedRoots`, plus `FYOM_EXTERNAL_PLAYER`,
`FYOM_EXTERNAL_PLAYER_ARGS`, `FYOM_ALLOWED_ROOTS` overrides) and
passes it into the launcher at construction.

### 5. Target resolution (service layer)

Order matters; RBAC is first, before any path or URL exists:

1. Library access check via the same access path as other media
   reads (denied library is indistinguishable from missing).
2. Load the item; reject shows as not playable. Grouped items launch
   the requested version's own file; progress and status still
   canonicalize to the default version.
3. Dispatch on provider:
   - local: validate the primary file path (below), target kind path.
   - redirectable (S3 and peers): presigned URL minted with a long
     expiry, target kind url. The generic opener is never used here.
4. Read canonical saved position for the start offset.
5. Resolve the player driver, build argv, launch.

Local path validation (shared with HTTP file serving via a common
path-guard helper; roots loaded at call time because libraries are
created and removed at runtime):

1. `filepath.Clean`; path must be absolute.
2. Under an allowed root textually (library `source_path`, falling
   back to the item import root; desktop-config `allowedRoots`, when
   non-empty, narrows further). For launches specifically, an empty
   effective root set denies everything (HTTP serving keeps its
   legacy fallbacks).
3. `os.Stat`; missing maps to `playback_file_not_found`.
4. `filepath.EvalSymlinks`; re-check against resolved roots.
5. Hand the resolved native path to the launcher as one argv element.

### 6. Launcher

- Always `exec.Command` with an argv slice. Never a shell string.
- Detach per platform: `Setsid` on Unix; detached-process creation
  flags on Windows (build-tagged files, no cgo).
- Standard streams are nil. After `Start`, a reap-only goroutine
  calls `Wait` so the child does not linger as a zombie; its result
  is logged at debug level and otherwise ignored (fire-and-forget).
- Launching is an explicit user click; buttons disable while the
  request is in flight so a double click cannot double-launch.

### 7. Frontend flow

- PlayerView probes capability on mount. Capable runtimes keep the
  current Liberika flow unchanged.
- Incapable runtime, or Liberika open failure: fallback card with a
  localized reason. Desktop shell: player selection list (detected
  drivers, preselected remembered choice, unsupported-capability
  labels) whose buttons call the launch endpoint. Browser: copy
  stream URL and download actions. The card never auto-launches.
- Detail page: a secondary "Play with external player" action in
  desktop mode opens the same selection list for the currently
  selected version.

---

## Key Invariants

1. Authorization precedes resolution. No path or URL is computed
   before the library-access check passes.
2. Launch routes exist only when the desktop runtime supplies a
   launcher; serve mode has no process-start code path.
3. Local targets pass both Clean-based and EvalSymlinks-based root
   checks.
4. No shell is involved in launching; file names are data.
5. The resolved path or URL never reaches the frontend and is never
   logged at info level.
6. One authentication mechanism (Bearer JWT via existing middleware);
   no MyGo native launch binding as a second authorization path.
7. The probe diagnoses; the user chooses. Nothing launches
   automatically on mount.

---

## Boundary Conditions

- File names with spaces, CJK characters, ampersands, percent signs,
  quotes, or a leading dash (absolute paths plus `--` where the
  driver supports it cover these).
- Windows drive-letter and UNC paths are passed as plain argv paths
  (no URI conversion), so no UNC URI form is needed.
- macOS GUI-launched apps have a minimal PATH; well-known CLI
  locations and `.app` bundles under `/Applications` and
  `~/Applications` are probed in addition to PATH.
- `player.command` may be an `.app` bundle path; fyom resolves it to
  the bundle executable before launch.
- Network mounts (SMB/NFS at an OS path) look local and are served as
  local paths.
- Library removed between page load and click: roots resolve at call
  time, so the launch fails closed as path-not-allowed or
  file-not-found.
- Items flagged missing fail as file-not-found without launching.
- Flatpak/Snap confinement of fyom itself can block host process
  execution; out of scope.

---

## Failure Modes

| Failure | Behavior |
|---|---|
| No player installed | `playback_player_not_found`; UI shows install hint |
| Process start fails | `playback_launch_failed`; detail logged, not returned |
| Player starts but cannot open file | Invisible to fyom (known fire-and-forget cost) |
| Symlink inside library points outside | `playback_path_not_allowed` |
| Probe passes but codec unsupported | Same fallback card via the open-error path |
| Zombie after player exit | Prevented by reap-only Wait |
| Request in serve mode | 404 from handler (no launcher configured) |

---

## How to Verify

- Unit: path validation matrix (traversal, sibling-prefix roots,
  symlink escape, symlinked root allowed, empty roots denied for
  launch), argv construction per driver, player resolution order,
  route mounting (nil launcher gives 404; fake launcher gives 200).
- Integration: fake player script first on PATH records argv; assert
  the recorded argv ends with the resolved absolute path for local
  items, and that the child was reaped (no zombie while the test
  process lives).
- Frontend: probe function with each capability removed in turn;
  fallback card states for desktop vs browser; launch button
  pending-disable; localized error rendering in three locales.
- Manual (Linux desktop): desktop build with mpv installed, open a
  grouped movie, select the 1080p version, launch externally; expect
  an mpv window at the saved position with same-directory subtitles;
  quit fyom and expect mpv to keep playing; remove mpv from PATH and
  expect the localized not-found message; confirm logs carry media
  id and player name but no path or URL.

---

## Key Points and Boundary

### Should

- Select fallback offering by capability probe; select player by user.
- Mount launch routes only with a desktop-supplied launcher.
- RBAC first, then resolve; keep targets inside Go.
- Validate with Clean plus EvalSymlinks against call-time roots.
- Launch via argv slice, detach, and reap.

### Should not

- Add a TCP listener for desktop playback.
- Add a MyGo native launch binding (second auth path).
- Build shell command strings.
- Use the platform opener for URL targets.
- Return or info-log resolved paths/URLs.
- Add IPC or live progress syncing in this iteration.
- Auto-launch on page mount.

### Documents to update with the implementation

- `docs/CHANGELOG.md` (fallback shipped, limitations).
- `docs/ARCHITECTURE.md` desktop playback row.
- `docs/desktop-config.md` if the implemented schema differs.
- `docs/i18n.md` for the `playback_*` error family.

## Runtime capability matrix (measured, 2026-12)

In-page playback support is a property of the runtime browser/WebView, not of fyom. Measured states ("probe" = `probePlaybackCapability` existence checks; "config" = Liberika `isConfigSupported` gate):

| Runtime | Probe | In-page result | Guidance |
|---|---|---|---|
| Chrome/Brave, secure context (localhost/HTTPS) | pass | Plays, incl. HEVC Main10 on Windows (Brave) | Default path |
| Safari, macOS (Sonoma Intel, localhost) | audio_decoder missing | Blocked at probe | Desktop: external player. Browser: Copy stream URL |
| MyGo WKWebView, macOS (Sonoma Intel) | audio_decoder missing | Blocked at probe; external launch verified working | External player |
| MyGo WebKitGTK, Linux | WebCodecs absent | Blocked at probe (worker WebGL2 also) | External player |
| MyGo WebView2, Windows | pass | HEVC Main10 configs rejected on one test machine; other files play | External player for affected files (HEVC-extension distinguishing test shelved) |

Accessing the server over plain HTTP via a LAN address is not a secure context: browsers then expose neither VideoDecoder nor AudioDecoder, and every codec reports missing. Open fyom via localhost or HTTPS for in-page playback. Codec-level preflight (`frontend/src/lib/player/codecSupport.ts`) flags likely-unsupported files on the detail page before playback is attempted.

---

## Implementation Notes (future)

- Tracked mode: short post-start exit check or mpv IPC position
  report-back, if knowing whether playback worked becomes important.
- Launch preference: remember per-user default player server-side, or
  skip selection when a preference exists.
- URL secrecy on shared machines: hand the player a temporary 0600
  playlist file instead of a URL in argv.
- `mygo-player` revisited after measuring fyom 4K content with its
  benchmark harness and after its MyGo version line converges.
- Flutter native client remains the long-term home for embedded
  playback.