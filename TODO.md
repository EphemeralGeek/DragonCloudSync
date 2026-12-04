# DragonCloudSync — TODO

Living todo list for the DragonCloudSync sync daemon. Check items off as they
land; unchecks are pending. Keep this file updated when pausing or resuming
work so state is always clear.

## Status

- [x] Architecture document scaffold (`docs/architecture.md`)
- [x] SBOM generation (`docs/sbom.json`)
- [x] Unit test scaffold for implemented packages (see `scripts/ci.sh`)
- [x] Daemon gRPC serving loop (`internal/daemon.SyncEngine`)
- [x] Full mesh sync exchange
- [x] Fyne tray binary packaging (macOS / Windows / Linux)
- [x] FIPS build flags

## Active

- [x] Full mesh sync exchange: mDNS discovery -> peer trust -> encrypted,
      signed, merged sync over peer channels.
    - [x] mDNS discovery (`internal/mesh.Discoverer`) + peer trust registry
          (`internal/mesh.Trust`).
    - [x] Conflict-aware merge in the sync path (three-way merge via
          `internal/merge.Merge3`, surfaced via `ConflictInfo`).
    - [x] Encrypted / signed sync channel (`internal/mesh.Channel`) over
          ECDH-derived AES-256-GCM + ECDSA P-256 signatures.
    - [x] TCP transport (`internal/mesh.Transport`) with a public-key
          handshake (ECDSA + ECDH) and per-peer channels.
    - [x] `internal/daemon.MeshSyncer` orchestrates discovery -> trust ->
          transport -> `SyncEngine.Reconcile`; runs after each local sync.
    - [x] JSON-RPC trust control plane (`mesh.trust.add` / `.remove` / `.list`).
- [x] FIPS build flags: `fips` build tag + runtime enforcement
      (`crypto.EnforceFIPS`) wired into the daemon startup.
- [x] Fyne tray binary packaging: `scripts/package-tray.sh` builds the tray
      binary for the host and cross-compiles for linux/darwin/windows when the
      target toolchain is present.

## Backlog

- [ ] Tray / CLI conflict resolution UX.
- [ ] Ops runbook: `drcl status`, config reference, data dir layout.

## Done

- [x] Initial skeleton + all packages scaffolded and unit-tested.
- [x] Config / crypto / merge / JSON-RPC / client / CLI / tray / UI green via
      `scripts/ci.sh`.
- [x] Wire `SyncEngine` document store into gRPC `Server`; implement real
      `Sync` semantics (store + return content) with tests.
- [x] Conflict-aware merge in the sync path (three-way merge via
      `internal/merge.Merge3`, surfaced via `ConflictInfo`).
- [x] Centralized conflict-aware merge behind `SyncEngine.Reconcile`, shared by
      the gRPC sync handler and mesh sync passes.
- [x] Full mesh sync exchange: TCP transport with public-key handshake,
      `MeshSyncer` orchestrating discovery -> trust -> encrypted/signed channel
      -> `SyncEngine.Reconcile`, plus the JSON-RPC trust control plane.
- [x] FIPS build flags: `fips` build tag (`crypto/fips.go` / `fips_default.go`),
      `crypto.EnforceFIPS` runtime check, and daemon startup enforcement, with
      build-tagged tests for both build variants.
- [x] Fyne tray binary packaging: `scripts/package-tray.sh` (host build +
      cross-compile for linux/darwin/windows when the target toolchain is
      present) with tests for the script and host build.
