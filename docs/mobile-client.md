# Mobile Clients: Phones Are LAN Clients

Status: accepted and implemented 2026-12-20. The Android and iOS
packages run as clients of saved fyom servers; desktop and server code
paths are unchanged.

## Background (What)

`task mobile:android` and `task mobile:ios` build the same Go program
for phones with the fork's libmpv runtimes, and the native UI adapts to
phone sizes (top bar, bottom tabs, bottom-sheet player controls). What
those packages should *be* was still open. Today they inherit the
desktop shape: the process starts its own in-process runtime with an
empty SQLite database, and the admin pages offer "create library".

That last part does not work well on a phone:

1. **Android returns no paths.** Scoped storage gives a directory
   picker `content://` tree URIs instead of filesystem paths. fyom's
   importer (`service.ImportFS`) and player (`ResolvePlaybackSource`)
   are path-based, and Go cannot open `content://` URIs.
2. **The MyGo picker copies the tree.** `Dialog.Open` with
   `Directories: true` copies every file of the selected folder into app
   storage before returning a path, so "choose the folder with my
   movies" duplicates the whole library into the app's sandbox.
3. **A phone is a poor media host.** Its storage is small, it sleeps,
   and it is not reachable from other devices the way a server is.

## Decision

**A phone is a client of a fyom server on the same network — LAN,
VPN, or a host exposed through a reverse proxy — not a standalone
server with its own catalog. A device keeps several servers and
switches between them, each with its own session.**

Concretely:

- On first run the app asks for the server address and persists it;
  the bearer token is stored per server. The server list supports
  adding, editing, removing, and switching, and the active server is
  remembered across launches.
- The app talks to the server through `internal/client`'s remote
  transport (`client.New`), not `NewInProcess`.
- Libraries are created, scanned, and repaired on the server, through
  the web UI or a desktop admin session. The mobile admin pages manage
  users, settings, and metadata, but library source selection stays on
  the machine that owns the files.
- Playback uses the server's stream URLs (Range-capable local streams
  or S3 presigned URLs) in the embedded libmpv player, the same URLs
  the web UI and external-player fallback use.
- The phone never copies media into its sandbox.
- The desktop binary runs the same client when `FYOM_REMOTE=1` is set,
  which is how the client is exercised without a phone.

The embedded runtime remains the desktop mode. Mobile builds do not
start it and do not offer library creation.

## Rationale

- **No duplication.** Streaming from the server avoids copying media
  twice and keeps a single source of truth for files, metadata, watch
  state, and users.
- **Storage and lifecycle.** The server is always on, has the disks,
  and handles scanning and scheduling; a phone does neither well.
- **Correct platform behavior.** Remote HTTP is the supported way for
  apps to reach files they do not own; it needs no SAF bridge, no
  ContentResolver JNI, and no persistent URI grants that the user can
  revoke.
- **Multi-device by construction.** Phone, desktop, and web share one
  catalog, so "continue watching" and progress already line up.
- **Smaller change.** Reusing `internal/client` and the existing stream
  endpoints is far less work than making every path-based subsystem
  content-URI aware.

## Consequences

- **A server is required.** The app shows a connection error with retry
  when the server is unreachable; it does not fall back to a local
  library. Offline playback is out of scope.
- **Credentials live on the device.** The token is kept in the system
  credential store (Android Keystore, iOS Keychain) and cleared on
  sign-out; plaintext token files written by older builds are migrated
  and removed. The server address is kept so the next sign-in needs no
  retyping. Transport security is whatever the server uses — plain HTTP
  is acceptable only on a trusted LAN.
- **No migration of phone-local catalogs.** Databases created by earlier
  test builds are not imported; resetting app data is acceptable.
- **Asset naming and release flow are unchanged.** The packages are
  still unsigned test artifacts built by `build-desktop.yaml`.
- **Admin scope is explicit.** Library creation is hidden on mobile
  with a hint pointing at the server's admin UI.

## Alternatives considered

| Option | Verdict | Reason |
|---|---|---|
| Keep the in-app server and copy picked folders (current behavior) | Rejected as the primary path | Duplicates entire libraries into app storage, fills the phone, is slow, and loses the copy if app data is cleared. The copying picker also blocks on large trees. Kept only as a possible explicit "copy a small folder into the app" mode, and not planned. |
| SAF libraries in place (`takePersistableUriPermission` + ContentResolver) | Deferred, not rejected forever | The correct standalone design, but it needs a JNI bridge for listing/reading documents, a `service.ImportFS` implementation over `content://`, playback via SAF file descriptors or a localhost Range proxy, subtitle resolution over SAF, and re-authorization UI. Revisit only if offline or standalone operation becomes a product requirement. |
| MediaStore fast path for videos | Rejected | `_data` paths are unreliable on recent Android versions and give no access to sidecar subtitles or NFO files. |
| Desktop only, no mobile packages | Rejected | The packages already build and run; the missing piece is the product model, not the toolchain. |

## Plan

1. **First-run server setup** — done: a screen asks for the server URL,
   validates it, tests the connection, and persists it in app data.
2. **Remote transport on mobile** — done: the UI runs against
   `client.New(baseURL)` and phones skip the embedded runtime.
3. **Multiple servers** — done: the server list adds, edits, removes,
   and switches servers; sessions are stored per server, and switching
   back restores the session without signing in again.
4. **Admin scope** — done: library creation, editing, and deletion are
   hidden on mobile with a pointer to the server's web admin; users,
   permissions, settings, repair, refresh, and missing-file checks stay.
5. **Playback** — done: the embedded player opens server stream URLs
   over HTTP Range and fetches external subtitles with the session
   token; the token is only sent to the configured server.
6. **Failure states** — done: an unreachable server shows the address,
   the error, Retry, and Change server; an unreachable boot does not
   discard the saved session.
7. **Docs and release notes** — this document and the README describe
   the client model; the copy-import wording is removed from the mobile
   docs.

## Verification

- Android 16 emulator against two servers on the host: first run, add
  and test a server, sign in, browse, play a local-provider file over
  Range, fetch an external subtitle, add a second server, switch to it
  and sign in there, switch back and resume the first session, restart
  the app (server, active server, and sessions persist), and start with
  an unreachable server (error plus Retry; the session is kept).
- `TestLANClientPlaysAndLoadsSubtitlesOverHTTP` covers the same path in
  CI: a real HTTP server, Range stream, token-authorized subtitle, and
  an external subtitle track in libmpv.
- Unit tests cover URL normalization, the server stores, per-server
  tokens, the remote resolver, connection retry, and the hidden admin
  actions.
- No database is created on the phone; state is `servers.json` plus
  per-server credentials under app data.
- Desktop and server modes are unchanged (existing suites).
- S3 presigned playback and iOS device testing remain untested here;
  iOS builds compile in the release workflow and device QA stays gated
  on signing.

## Open questions

- Pairing by QR code versus typing the address (the address is short
  enough to type; QR can come later).
- Self-signed TLS: whether to accept a pinned certificate or require a
  proper one.
- Multiple servers are supported; richer profiles (icons, reordering)
  can wait for a request.
