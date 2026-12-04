# DragonCloudSync — Architecture

This document describes the architecture of the DragonCloudSync sync daemon, the
Go classes required to build it, and the security model that governs them.

It is the authoritative design record for the project and is written before the
implementation so that follows are built against a shared mental model.

---

## 1. Purpose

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

---

## 2. Go Package Layout — The Go Classes Needed

The implementation is organised into packages under `internal/` plus the
`pkg/` client contract.

### 2.1 `internal/crypto` — FIPS cryptographic boundary

Single boundary through which every other package performs cryptography.

| Type / Func | Purpose |
|---|---|
| `KeyPair` | ECDSA P-256 keypair (`Pub`, `Priv`) |
| `(*KeyPair).Sign(msg)` | FIPS 186-5 sign over SHA-256 digest; ASN.1 sig |
| `Verify(pub, msg, sig)` | FIPS 186-5 verify |
| `(*KeyPair).NodeID()` / `PointHex()` | Stable node identity = SHA-256 of the point encoding |
| `ParsePublicKey(hex)` | Decode an uncompressed P-256 point back into an `ecdsa.PublicKey` (inverse of `PointHex`) |
| `EcdhKeyPair` | P-256 ECDH keypair for per-peer session keys |
| `(*EcdhKeyPair).DeriveSharedKey(peerPub)` | ECDH → 32-byte symmetric key |
| `(*EcdhKeyPair).PubHex()` | Encode the ECDH public key as an uncompressed P-256 point, hex |
| `ParseEcdhPublicKey(hex)` | Decode a hex P-256 point back into an `ecdh.PublicKey` (inverse of `PubHex`) |
| `Hash(msg)` / `Digest(msg)` | SHA-256 (FIPS 180-4) hex / raw |
| `HMACSHA256(key, msg)` | HMAC-SHA256 (FIPS 198-1) hex |
| `AEADEncrypt(key, plaintext)` | AES-256-GCM (FIPS 197 + SP 800-38) → nonce + ct+tag |
| `AEADDecrypt(key, nonce, ct)` | AES-256-GCM open (verify) |
| `DeriveKey(password, salt)` | Argon2id (SP 800-63) KDF → 32-byte AES key |
| `NewSalt()` | Fresh random salt (16 bytes) |
| `HybridClock{Counter, NodeID}` | Deterministic total order (counter, nodeID) |
| `HLCNewer(a, b)` | Strict newer-than comparison |
| `NowUTC()` | UTC timestamp helper |

Constants: `AESKeySize = 32`, `AESGCMNonceSize = 12`, Argon2id params
(`Argon2IDTime=3`, `Argon2IDMemory=64KiB`, `Argon2IDThreads=4`,
`Argon2IDSaltLen=16`, `Argon2IDKeyLen=32).

### 2.2 `internal/config` — daemon configuration

- `FIPSMode` (bool) — FIPS toggle.
- `Config{DataDir, FIPS, Sync, Mesh, Groups, Scheduler, PluginDirs}`.
- `SyncConfig{Enabled, IntervalSeconds, RemoteURL}`.
- `MeshConfig{DiscoveryIntervalSeconds, Port}`.
- `GroupsConfig{MaxGroupSize}`.
- `SchedulerConfig{Enabled}`.
- `DefaultConfig()`, `Load()`, `LoadFrom(path)`, `ConfigFilePath()`,
  `DataDirOrDefault()`, `SyncInterval()`.

### 2.3 `internal/daemon` — long-running process + gRPC surface

- `daemon.Daemon{cfg, server, syncEngine, meshSyncer, transport, signer, ecdh, running}` — orchestrates start/stop.
- `daemon.SyncEngine{cfg, interval, running, files, bases, peers, meshSync}` — background sync cycles.
- `daemon.Version`, `daemon.BuildTime`, `daemon.SetVersion(v, bt)`.
- `daemon.DragonCloudServer` — gRPC service interface:
  - `Sync(ctx, *DragonSyncRequest) (*DragonSyncResponse, error)`.
- `daemon.DragonSyncRequest{PeerID, Path, Content}` — JSON field names
  `peer_id`, `path`, `content`.
- `daemon.DragonSyncResponse{Path, Content, Conflicts}`.
- `daemon.ServiceDesc` — `dragoncloudsync.DragonCloud` with method `Sync`.
- `daemon.Server{srv}` — wraps `*grpc.Server`; `NewGRPCServer()`,
  `Start(net.Listener)`, `Stop()`, `Sync(...)`.
- `daemon.MeshSyncer{discoverer, trust, transport, engine, interval}` —
  orchestrates the full mesh sync exchange (discovery → trust → encrypted/signed
  channel → `SyncEngine.Reconcile`); `NewMeshSyncer()`, `SetTransport()`,
  `Start(ctx)`, `SyncMesh(ctx)`, `AddPeer()`, `RemovePeer()`, `TrustedPeers()`.
- JSON-RPC trust control plane: `mesh.trust.add`, `mesh.trust.remove`,
  `mesh.trust.list`.

### 2.4 `internal/mesh` — LAN discovery / trust / sync channel

- `mesh.DragonCloudServiceType = "_dragoncloud._udp.local"`.
- `mesh.mDNSMulticastAddr = "224.0.0.251"`, `mesh.mDNSPort = 5353`.
- `mesh.Discoverer{service, nodeID, interval, client}` — periodic mDNS-SD
  discovery via `github.com/miekg/dns`.
- `mesh.NewDiscoverer(service, nodeID, interval)`, `Discover(ctx, timeout) ([]string, error)`, `Start(ctx)`.
- `mesh.Peer{NodeID, Addr}` — a remote node identity + sync-channel endpoint.
- `mesh.Trust{peers}` — peer trust registry; `NewTrust()`, `Add()`, `Remove()`,
  `Contains()`, `Peers()`.
- `mesh.Channel{signer, peerPub, localEcdh, peerEcdhPub, key}` — encrypted/signed
  channel; `NewChannel(signer, peerPub, localEcdh, peerEcdhPub)`, `Encrypt(path,
  content)`, `Decrypt(env)`.
- `mesh.Envelope{Path, Ciphertext, Nonce, Signature, SignerNodeID}` — a signed +
  encrypted sync payload.
- `mesh.Transport{lis, signer, ecdh, handler}` — TCP transport for mesh sync
  exchanges; `NewTransport(addr, signer, ecdh, handler)`, `Serve(ctx)`,
  `Fetch(ctx, peerAddr, paths)`, `Addr()`, `NodeID()`, `Close()`.
- `mesh.Handshake{NodeID, EcdsaPub, EcdhPub}` — public-key handshake exchanged
  at the start of every mesh connection.
- `mesh.SyncRequest{Paths}` / `mesh.SyncResponse{Envelopes}` — per-connection
  request / response.

### 2.5 `internal/merge` — background conflict resolution

- `merge.Merge3(base, left, right string) (string, []ConflictInfo, error)` —
  deterministic three-way text merge (base/left/right).
- `merge.ConflictInfo{Line, Base, Left, Right}` — conflict region record.
- `merge.SortConflicts([]ConflictInfo)`.
- Uses `github.com/pmezard/go-difflib/difflib` internally.

### 2.6 `internal/tray` — system tray applet

- `tray.TrayApp{client, statusText, mu}` — Fyne app + `fyne.io/systray`.
- `tray.New()`, `tray.Run()`, `tray.fetchStatus(item)`, `tray.setStatus(text)`.

### 2.7 `internal/ui` — Fyne GUI control plane

- `ui.GUI{mu, fyneApp, client, version}` — Fyne window with tabs
  (Plugins / Sync / Settings), Refresh button, `Run()`, `buildUI()`,
  `refreshStatus(...)`.

### 2.8 `internal/cli` — command line

- `cli.Runner{client}` — subcommands `status`, `version`; `Run(args []string)`.

### 2.9 `pkg/client` — shared RPC client contract

- `client.Client{transport, baseURL}` — JSON-RPC over HTTP.
- `client.New(dataDir)` (unix socket `<dataDir>/daemon.sock`, base
  `http://localhost/rpc`), `client.NewTestClient(addr)`.
- `client.RPCRequest{Method, Params}`, `client.RPCResponse{Result, Error}`.
- `client.(*Client).Call(method, params, v) error`.

### 2.10 `cmd/` — executables

- `cmd/dragoncloudsync` — daemon binary.
- `cmd/dragoncloudsync-tray` — Fyne tray binary.
- `cmd/drcl` — CLI binary.

---

## 3. Architecture Diagram

```mermaid
flowchart TB
    subgraph Clients["Client Applications"]
        Tray["internal/tray<br/>Fyne app tray"]
        CLI["internal/cli<br/>drcl"]
        Apps["internal/plugin<br/>App front-ends"]
    end

    subgraph Daemon["internal/daemon"]
        DaemonSvc["Daemon"]
        SyncEng["SyncEngine"]
        GRPC["GRPC Server<br/>dragoncloudsync.DragonCloud"]
        Mesh["internal/mesh"]
        Merge["internal/merge"]
        Crypto["internal/crypto"]
    end

    subgraph Storage["Storage"]
        DataDir["DataDir<br/>.md files + DEKs"]
    end

    Tray -->|JSON-RPC status / sync / conflicts / settings| DaemonSvc
    CLI -->|JSON-RPC| DaemonSvc
    Apps -->|gRPC Sync| GRPC
    DaemonSvc --> SyncEng
    SyncEng --> Mesh
    Mesh --> Crypto
    SyncEng --> Merge
    Merge --> Crypto
    GRPC --> Crypto
    DaemonSvc --> DataDir
    Tray --> Apps
```

### 3.1 Mesh sync sequence (happy path)

```mermaid
sequenceDiagram
    participant A as Node A (SyncEngine)
    participant TA as A Transport
    participant TB as B Transport
    participant B as Node B (SyncEngine)

    A->>TA: discover peers (mDNS _dragoncloud._udp.local)
    A->>TA: trust peer B (mesh.trust.add)
    A->>TB: Fetch (dial B's sync port)
    A->>TB: Handshake{NodeID, EcdsaPub, EcdhPub}
    TB->>A: Handshake{NodeID, EcdsaPub, EcdhPub}
    A->>TB: SyncRequest{Paths}
    TB->>B: verify trust, encrypt local docs (AES-256-GCM)
    TB->>A: SyncResponse{Envelopes}
    A->>A: decrypt + verify ECDSA sig per envelope
    A->>A: Merge3(base, local, incoming) per path
    A->>A: MarkSynced (clean) / Store + ConflictInfo (conflict)
```

---

## 4. Security Model (FIPS toggle)

- **At rest:** AES-256-GCM (FIPS 197 + SP 800-38) — key derived via Argon2id
  (SP 800-63) from a master password + per-file/per-peer salt.
- **Auth gate:** SP 800-63 (FIDO-style password / KDF strength) via Argon2id.
- **Sign-on-write / verify-on-read:** ECDSA P-256 (FIPS 186-5) over SHA-256
  (FIPS 180-4); signature appended to each change for auditability.
- **FIPS toggle:** `internal/config.FIPSMode` — when enabled the daemon refuses
  to use non-FIPS primitives; all crypto is routed through `internal/crypto`.

---

## 5. Merge & De-conflict

- Background merge via `internal/merge.Merge3` (three-way, deterministic).
- Conflicts surfaced via `ConflictInfo` and resolved by the tray / user.
- Apps tag incoming `.md` with their app ID; the daemon de-conflicts against
  existing documents across all devices and merges by path.

---

## 6. External Dependencies (SBOM)

The authoritative list of external dependencies is generated with
[Syft](https://github.com/anchore/syft) into `docs/sbom.json` (CycloneDX).

```bash
syft . -o cyclonedx-json > docs/sbom.json
```

---

## 7. Status

- [x] Architecture document scaffold
- [x] SBOM generation (`docs/sbom.json`)
- [x] Unit test scaffold for implemented packages (see `scripts/ci.sh`)
- [x] Daemon gRPC serving loop (`internal/daemon.SyncEngine`)
- [x] Full mesh sync exchange
- [ ] Fyne tray binary packaging (macOS / Windows / Linux)
- [ ] FIPS build flags
