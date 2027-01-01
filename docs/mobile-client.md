# Mobile Clients: Phones Are LAN Clients

Status: accepted and implemented 2026-12-20. The Android and iOS
packages run as clients of saved fyom servers. The native desktop shell
now shares that saved-server client while keeping its embedded runtime
as the built-in standalone "This device" server; server code paths are
unchanged. An Android television uses the same client with a remote-first
layout: a section rail, shelves and a poster grid the arrows walk, and a
player the media keys drive.

## Background (What)

`task mobile:android` and `task mobile:ios` build the client-only
`cmd/fyom-mobile` entry point for phones with the fork's libmpv
runtimes, and the native UI adapts to phone sizes (top bar, bottom
tabs, bottom-sheet player controls). What
those packages should *be* was still open. At the time they inherited
the desktop shape: the process started its own in-process runtime with
an empty SQLite database, and the admin pages offered "create library".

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
- The native desktop shell exposes the same server list and client
  alongside its built-in standalone runtime. It starts in the local app
  unless a remote server is active and persists the last choice;
  "Change server" switches between local and remote. Local keeps full
  administration; remote and phone clients stay read-only for
  server-owned libraries. `FYOM_DESKTOP_UI=web` remains local-only.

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
  retyping. Plain HTTP is acceptable only on a trusted LAN; see
  [Transport security](#transport-security).
- **No migration of phone-local catalogs.** Databases created by earlier
  test builds are not imported; resetting app data is acceptable.
- **Asset naming and release flow are unchanged.** The packages are
  still unsigned test artifacts built by `build-desktop.yaml`.
- **Client-only packages.** Mobile builds use `cmd/fyom-mobile` and do
  not import the embedded server runtime or web frontend, so the Go
  package carries neither SQLite/AWS server code nor `frontend/dist`.
- **Admin scope is explicit.** Every admin page is read-only on mobile:
  settings, permissions, providers, media, missing items and library
  maintenance show the server's state and disable their controls. The
  server's web admin is where they change.

## External players

The server's external-player actions launch programs on the machine
running fyom. They answer only requests from that machine (the desktop
app's in-process client, its shell, or a loopback peer) and return 404
to every other client; `fyom serve` does not mount them at all. A phone
is a client, so the native UI hides "Play with external player" and the
player's "Open external player", and offers the hand-off instead:

- **Copy stream URL** puts a freshly resolved presigned URL on the
  clipboard.
- **Open in another app** hands the same URL to the system share sheet,
  where VLC, mpv, Infuse and the like appear if installed.

Both resolve the address again on every tap (presigned URLs expire, 24
hours by default) and carry no session token, so the receiving app
needs nothing else. Picture-in-picture is not available: the native
player renders through libmpv rather than a platform video layer, and
the web player's button was removed instead of left inert.

## Transport security

The server speaks HTTP by default, so the session token travels in the
`Authorization` header of every request. Use plain HTTP only on a
trusted LAN or through a VPN; for anything else, put the server behind
HTTPS.

The client verifies TLS certificates against the system roots. A
self-signed certificate is supported through a per-server option,
"Allow a self-signed certificate", which turns verification off for
that server's API, posters, streams and subtitles. Use it only for a
server you control: it also accepts a replaced certificate. External
URLs (S3 presigned links, peer servers) keep verification. A
certificate from a public CA needs no option. A private CA works where
the Go runtime reads the OS trust store (macOS, iOS, Linux); Android
reads only the system store, so a user-installed CA does not reach the
app there. Certificate pinning and importing a CA into the app are not
implemented.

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
4. **Admin scope** — done: every admin page is read-only on mobile. The
   controls for settings, permissions, providers, media deletion, missing
   items and library maintenance are disabled, and a notice points at the
   server's web admin.
5. **Playback** — done: the embedded player opens server stream URLs
   over HTTP Range and fetches external subtitles with the session
   token; the token is only sent to the configured server.
6. **Failure states** — done: an unreachable server shows the address,
   the error, Retry, and Change server; an unreachable boot does not
   discard the saved session.
7. **Docs and release notes** — this document and the README describe
   the client model; the copy-import wording is removed from the mobile
   docs.
8. **Server discovery (LAN client side)** — done: the server page's
   “Nearby servers” scan browses `_fyom._tcp` over mDNS through
   `internal/discovery`, lists candidates with their addresses, and
   only saves one after the user taps “Add and connect” and the normal
   status check succeeds. Scans never auto-save, auto-connect, or trust
   a certificate.
9. **Mobile platform discovery (P3)** — implemented in
   `internal/discovery/mobileplugin`:
   - Android browses `_fyom._tcp` with `NsdManager` instead of Go's raw
     multicast sockets. Android 11+ denies untrusted apps `bind()` on
     `NETLINK_ROUTE`, so `net.Interfaces()` cannot drive the Go browser.
   - iOS uses `NWBrowser`/`NWConnection` from Network.framework instead
     of Go's raw multicast sockets, so the separately approved Apple
     multicast entitlement is not required. The plugin declares
     `NSLocalNetworkUsageDescription` and the `_fyom._tcp` Bonjour
     service in Info.plist.
   - The mobile browser normalizes native candidates before they reach
  the same check-before-save flow. Native compilation is covered when
  the Android/iOS toolchains are present; Linux CI still covers only
  the Go dispatch and candidate normalization.
10. **Android TV** — done: the same `cmd/fyom-mobile` package, with
    `android.tvBanner` so the app appears on a television launcher.
    `internal/tvplatform` reports a television or set-top box and
    carries the remote's media keys through a MediaSession. With no
    saved server the TV client scans the LAN once by itself. Selects
    open on OK, not on Down, so the arrows keep walking the page.

## Verification

- Android 16 emulator against two servers on the host: first run, add
  and test a server, sign in, browse, play a local-provider file over
  Range, fetch an external subtitle, add a second server, switch to it
  and sign in there, switch back and resume the first session, restart
  the app (server, active server, and sessions persist), and start with
  an unreachable server (error plus Retry; the session is kept).
- The external-player hand-off is covered by
  `TestPhoneHidesServerSideExternalPlayback`,
  `TestPhonePlayerCopiesAndSharesTheStreamAddress` and
  `TestPhonePlayerSheetOffersCopyAndShare`, and the server's host-only
  gate by `TestExternalPlay_RejectsLANClients` /
  `TestExternalPlay_ServesTheHost`.
- `TestLANClientPlaysAndLoadsSubtitlesOverHTTP` covers the same path in
  CI: a real HTTP server, Range stream, token-authorized subtitle, and
  an external subtitle track in libmpv.
- Unit tests cover URL normalization, the server stores, per-server
  tokens, the remote resolver, connection retry, and the hidden admin
  actions. Browser tests cover TXT parsing, address filtering, candidate
  merging, snapshots, and scan errors; LAN UI tests cover the
  check-before-save path, multi-address fallback, and the no-multicast
  error state. Mobile-plugin tests cover platform dispatch, Android
  native-NSD selection, iOS native-Bonjour selection, permission errors,
  and native candidate normalization.
- Android and iOS native sources are under
  `internal/discovery/mobileplugin/{android,ios}` and are included by
  MyGo through `mygo-plugin.json`. An Android 16 emulator build of the
  NSD scanner completes Nearby servers without "Could not scan this
  network."; iOS native compilation and phone discovery of a live
  server remain environment-gated.
- No database is created on the phone; state is `servers.json` plus
  per-server credentials under app data.
- Desktop and server modes are unchanged (existing suites).
- Read-only admin pages are covered by `TestLANAdminPagesAreReadOnly`:
  each mutation control was pressed and none reached the API.
- TLS is covered by `TestSelfSignedTLSIsPerServerOptIn` (a self-signed
  server is rejected by default and accepted with the option, while an
  external URL stays verified) and by the server-store and LAN form
  tests.
- S3 presigned playback and iOS device testing remain untested here;
  iOS builds compile in the release workflow and device QA stays gated
  on signing.

## Open questions

- Pairing by QR code versus typing the address (the address is short
  enough to type; QR can come later).
- Certificate pinning: the self-signed opt-in trusts any certificate for
  that server; pinning would narrow it to the first one seen.
- Multiple servers are supported; richer profiles (icons, reordering)
  can wait for a request.
