# DragonCloudSync

A sync daemon that keeps `.md` files coordinated and conflict-free between computers.

## Overview

DragonCloudSync keeps plain-text Markdown notes (`.md`) coordinated and
conflict-free between a set of computers on a LAN. Every application in the
suite (contacts, passwords, OTP calendar notes, alarms, kanban, recipes, grocery
home-ERP, notifications) is a thin front-end over plain-text `.md` files that
flow through the sync daemon.

The daemon:

- discovers other devices on the LAN,
- authenticates / trusts them,
- shares the current set of `.md` files it takes in,
- encrypts at rest (FIPS toggle),
- signs every change,
- merges in the background,
- serves files to apps by app ID.

See `docs/architecture.md` for the authoritative design record, including the
security model and merge / de-conflict behaviour.

## Configuration

DragonCloudSync is configured through a YAML file at `<data_dir>/config.yaml`.
The default data directory is `/var/lib/dragoncloudsync`, so the default config
file is `/var/lib/dragoncloudsync/config.yaml`.

When the config file is absent, built-in defaults are used.

| Option | YAML key | Default | Description |
| --- | --- | --- | --- |
| Data directory | `data_dir` | `/var/lib/dragoncloudsync` | Root directory for daemon state, RPC sockets and documents. |
| FIPS mode | `fips` | `false` | Enables FIPS-approved cryptographic algorithms. |
| Sync enabled | `sync.enabled` | `true` | Master sync switch. |
| Sync interval (seconds) | `sync.interval_seconds` | `30` | Periodic sync tick. |
| Sync remote URL | `sync.remote_url` | `""` | Legacy / manual sync endpoint. |
| Mesh discovery interval (seconds) | `mesh.discovery_interval_seconds` | `10` | mDNS discovery cadence. |
| Mesh port | `mesh.port` | `5353` | UDP port used for mDNS discovery. |
| Mesh sync port | `mesh.sync_port` | `50051` | TCP port the encrypted/signed mesh sync channel listens on. |
| Max group size | `groups.max_group_size` | `16` | Maximum members allowed in a group. |
| Scheduler enabled | `scheduler.enabled` | `true` | Alarm / notification scheduler switch. |
| Plugin directories | `plugin_dirs` | `<data_dir>/plugins` | Extra plugin directories. |

Example configuration file (`config.yaml`):

```yaml
data_dir: /var/lib/dragoncloudsync
fips: false
sync:
  enabled: true
  interval_seconds: 30
  remote_url: ""
mesh:
  discovery_interval_seconds: 10
  port: 5353
  sync_port: 50051
groups:
  max_group_size: 16
scheduler:
  enabled: true
plugin_dirs:
  - /var/lib/dragoncloudsync/plugins
```

## Building and running

```bash
./scripts/ci.sh     # gofmt + vet + build + test (with coverage)
go build ./...      # build all binaries
go test ./...       # run tests
```

Binaries:

- `cmd/dragoncloudsync` — the sync daemon.
- `cmd/dragoncloudsync-tray` — Fyne system tray applet.
- `cmd/drcl` — CLI (`status`, `version`).

## Status

- [x] Architecture document scaffold
- [x] SBOM generation (`docs/sbom.json`)
- [x] Unit test scaffold for implemented packages (see `scripts/ci.sh`)
- [x] Daemon gRPC serving loop (`internal/daemon.SyncEngine`)
- [x] Full mesh sync exchange
- [ ] Fyne tray binary packaging (macOS / Windows / Linux)
- [ ] FIPS build flags
