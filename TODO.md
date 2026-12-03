# DragonCloudSync — TODO

Living todo list for the DragonCloudSync sync daemon. Check items off as they
land; unchecks are pending. Keep this file updated when pausing or resuming
work so state is always clear.

## Status

- [x] Architecture document scaffold (`docs/architecture.md`)
- [x] SBOM generation (`docs/sbom.json`)
- [x] Unit test scaffold for implemented packages (see `scripts/ci.sh`)
- [x] Daemon gRPC serving loop (`internal/daemon.SyncEngine`)
- [ ] Full mesh sync exchange
- [ ] Fyne tray binary packaging (macOS / Windows / Linux)
- [ ] FIPS build flags

## Active

- [ ] Conflict-aware merge in the sync path (three-way merge via
      `internal/merge.Merge3`, surfaced via `ConflictInfo`).

## Backlog

- [ ] Full mesh sync exchange: mDNS discovery -> peer trust -> encrypted,
      signed, merged sync over peer channels.
- [ ] Tray / CLI conflict resolution UX.
- [ ] Fyne tray binary packaging (macOS / Windows / Linux).
- [ ] FIPS build flags.
- [ ] Ops runbook: `drcl status`, config reference, data dir layout.

## Done

- [x] Initial skeleton + all packages scaffolded and unit-tested.
- [x] Config / crypto / merge / JSON-RPC / client / CLI / tray / UI green via
      `scripts/ci.sh`.
- [x] Wire `SyncEngine` document store into gRPC `Server`; implement real
      `Sync` semantics (store + return content) with tests.
