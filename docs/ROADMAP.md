# fyom — Roadmap

## Design North Star

fyom is not a media server — it is a **media catalog and resource dispatcher**.
The server never transcodes and never proxies media traffic. It only manages
metadata and issues time-limited, signed URLs (Presigned URLs) that allow
clients to stream directly from the source (Local Disk, S3, or Remote fyom Node).

**Source files are read-only.** Media files and their NFO sidecars are inputs
fyom never modifies — at least through the alpha stage. Catalog metadata lives
in fyom's own SQLite database (admin edits there are DB-only and are
overwritten by the next import); there is no NFO write-back and no layered
per-item override system, deliberately.

Shipped work is recorded in [CHANGELOG.md](CHANGELOG.md); design notes and
migration records that are no longer current live in [docs/history/](history/).

---

## Current Focus

Ship the alpha toward a beta: freeze the architecture, close the onboarding
gap for first-run users, and make the catalog cheap to extend.

## Catalog & Playback

- [x] Movie and episode multiple versions (Jellyfin-style grouping
      within one movie folder / same season folder; one logical item
      with selectable versions)
- [ ] In-player version switching (selection happens on the detail page today)
- [ ] Collection / franchise grouping (from `set_name` field; set/collection
      metadata is displayed on the detail page; collection browse/grouping
      not implemented)
- [x] FTS5 full-text search (SQLite virtual table for title/sort-title
      search, with trigram candidates and LIKE-compatible fallback)
- [ ] Deduplication detection (same movie in multiple libraries)
- [ ] Global search across local, object storage, and federated providers
- [x] Local network discovery (serve advertises `_fyom._tcp`; LAN clients
      browse candidates and add one after a normal server check)

## Desktop

- [x] MKV/HEVC playback on macOS verified manually (2026-12-21); CI does
      not cover macOS playback yet
- [ ] Code signing / notarization (still unsigned; releases ship SHA256SUMS,
      signing shelved pending certificate procurement)

## Mobile

The same Go app builds for phones with the fork's libmpv runtimes
bundled: `task mobile:android` (per-ABI `.apk` files and a `.aab`) and
`task mobile:ios` (unsigned `.ipa`). Tagged releases have attached them
since `v26.12.20-alpha-12`.

Phones are **clients of fyom servers on the same network**, not
standalone servers with their own libraries: the app keeps a list of
servers, signs in to each with its own session, and libraries are
created and scanned on the server. The decision, its rationale and the
alternatives are in [mobile-client.md](mobile-client.md). Store signing
and device QA remain.

- [x] Android — packages, server setup, several servers with per-server
      sessions, remote API and playback
- [ ] Android — real-device and tablet QA, and a signed Google Play upload
- [x] iOS — the same client model (shared Go UI), built in CI
- [ ] iOS — real-device and tablet QA, and App Store signing / TestFlight
- [x] Mobile — server discovery (mDNS): Android multicast lock, iOS
      Network.framework Bonjour; native builds and device QA pending
- [ ] Mobile — QR pairing
- [ ] Mobile — verify S3 pre-signed playback on a device
- [ ] Mobile — ship a client-only build without the embedded server and
      web frontend to shrink the package
- [ ] Mobile — picture-in-picture: the native player draws through libmpv,
      not a platform video layer, so it waits on upstream sample-buffer
      output. The web player's button was removed rather than left inert.

## Ecosystem: Federation & Remote Nodes

Validate demand with a minimal implementation before investing further.

- [ ] `RemoteFyomProvider` implementation (`SupportsRedirect() → true`)
- [ ] Peer token exchange
- [ ] 302 Redirect streaming (zero local bandwidth)
- [ ] Metadata proxying (cache remote library metadata locally)
- [ ] Cross-instance watch status sync

## Multi-User Experience (not scheduled)

These items are parked: they do not serve the current positioning and are
not planned until after the beta.

- [ ] Watch history timeline (per-user activity feed)
- [ ] Parental controls (content ratings, time-based access)
- [ ] Social features (share status, recommend to friends)

## Out of Scope (deliberate)

- Per-item metadata overrides (layered global → library → item) and NFO
  write-back (Jellyfin-style bidirectional sync). Revisit only after alpha if
  the read-only stance changes.
- Server-side transcoding, metadata scraping, trailer playback, live TV/DVR,
  a plugin system — see the non-goals list in
  [ARCHITECTURE.md](ARCHITECTURE.md) §5.
