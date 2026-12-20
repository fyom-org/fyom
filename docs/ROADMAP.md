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

- [ ] Episode multiple versions (movies only today; Jellyfin groups
      same-episode files in a season folder the same way)
- [ ] In-player version switching (selection happens on the detail page today)
- [ ] Collection / franchise grouping (from `set_name` field; set/collection
      metadata is displayed on the detail page; collection browse/grouping
      not implemented)
- [ ] FTS5 full-text search (SQLite virtual table for sub-second search)
- [ ] Deduplication detection (same movie in multiple libraries)
- [ ] Global search across local, object storage, and federated providers
- [ ] Local network discovery (find other fyom nodes on LAN via mDNS)

## Desktop

- [ ] MKV/HEVC parity verification for the embedded player on macOS (the old
      `ui.Video`/AVFoundation MKV gap no longer applies to the desktop
      embedded path, but macOS playback is unverified in fyom CI)
- [ ] Code signing / notarization (still unsigned; releases ship SHA256SUMS,
      signing shelved pending certificate procurement)

## Mobile

The same Go app builds for phones with the fork's libmpv runtimes
bundled: `task mobile:android` (`.apk`/`.aab`) and `task mobile:ios`
(unsigned `.ipa`), and tagged releases attach both.

Phones are **clients of fyom servers on the same network**, not
standalone servers with their own libraries: the app keeps a list of
servers, signs in to each with its own session, and libraries are
created and scanned on the server. The decision, its rationale and the
alternatives are in [mobile-client.md](mobile-client.md). Store signing
and device QA remain.

- [x] Android — server setup, several servers with per-server sessions,
      remote API and playback
- [ ] Android — device/tablet QA and a signed Google Play upload
- [x] iOS — the same client model (shared Go UI)
- [ ] iOS — device/tablet QA and App Store signing / TestFlight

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
