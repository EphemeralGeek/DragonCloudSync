// Package daemon runs the long-running DragonCloudSync sync process and
// exposes the gRPC control / sync surface consumed by the tray GUI, CLI and
// app front-ends.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/internal/crypto"
	"github.com/dragon-enterprises/dragoncloudsync/internal/mesh"
	"github.com/dragon-enterprises/dragoncloudsync/internal/rpc"
)

// Version and BuildTime are set at build time via ldflags.
var (
	Version   = "dev"
	BuildTime = "unknown"
)

// SetVersion overrides the version info from ldflags.
func SetVersion(v, bt string) {
	Version = v
	BuildTime = bt
}

// Daemon is the long-running background process.
type Daemon struct {
	cfg        *config.Config
	server     *Server
	rpcServer  *rpc.Server
	engine     *SyncEngine
	meshSyncer *MeshSyncer
	transport  *mesh.Transport
	signer     *crypto.KeyPair
	ecdh       *crypto.EcdhKeyPair
	running    bool
	mutex      sync.Mutex
	socketPath string
}

// New creates a new Daemon.
func New(cfg *config.Config) *Daemon {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	return &Daemon{
		cfg:    cfg,
		engine: NewSyncEngine(cfg, cfg.SyncInterval()),
	}
}

// Start launches the sync engine, JSON-RPC server, gRPC server and the mesh
// sync exchange, then blocks until the context is cancelled. Shutdown is
// performed via Stop once Start returns.
func (d *Daemon) Start(ctx context.Context) error {
	// Enforce FIPS mode against the build before doing any work: the daemon
	// refuses to start in FIPS mode unless it was built with the "fips" tag.
	if err := crypto.EnforceFIPS(bool(d.cfg.FIPS)); err != nil {
		return err
	}
	if err := d.engine.Start(ctx); err != nil {
		return err
	}
	if err := d.startRPCC(ctx); err != nil {
		return err
	}
	if err := d.startGRPC(ctx); err != nil {
		return err
	}
	if err := d.startMesh(ctx); err != nil {
		return err
	}
	d.mutex.Lock()
	d.running = true
	d.mutex.Unlock()
	<-ctx.Done()
	return nil
}

// Stop shuts the daemon down gracefully: sync engine, mesh, JSON-RPC and gRPC
// servers.
func (d *Daemon) Stop() error {
	d.engine.Stop()
	if d.transport != nil {
		_ = d.transport.Close()
	}
	if d.rpcServer != nil {
		_ = d.rpcServer.Stop()
	}
	if d.server != nil {
		_ = d.server.Stop()
	}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.running = false
	return nil
}

// Status returns a snapshot of the daemon state.
func (d *Daemon) Status() map[string]interface{} {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return map[string]interface{}{
		"running":   d.running,
		"version":   Version,
		"buildTime": BuildTime,
	}
}

// startRPCC prepares the JSON-RPC control socket at <dataDir>/daemon.sock and
// serves the control plane until the context is cancelled.
func (d *Daemon) startRPCC(ctx context.Context) error {
	dataDir := d.cfg.DataDirOrDefault()
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	socketPath := filepath.Join(dataDir, "daemon.sock")
	if err := os.Remove(socketPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove stale rpc socket: %w", err)
	}
	lis, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("listen json-rpc: %w", err)
	}
	d.rpcServer = rpc.NewServer(d.newControlHandler())
	go func() { _ = d.rpcServer.Serve(ctx, lis) }()
	d.socketPath = socketPath
	return nil
}

// startGRPC prepares and serves the gRPC sync socket until the context is
// cancelled.
func (d *Daemon) startGRPC(ctx context.Context) error {
	dataDir := d.cfg.DataDirOrDefault()
	lis, err := net.Listen("unix", filepath.Join(dataDir, "grpc.sock"))
	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}
	g, err := NewGRPCServer(d.engine)
	if err != nil {
		return fmt.Errorf("create grpc server: %w", err)
	}
	go func() { _ = g.Serve(ctx, lis) }()
	d.server = g
	return nil
}

// startMesh generates the node key material, starts the mesh transport, and
// begins the discovery loop. The mesh sync pass is wired into the sync engine
// so it runs after each local sync.
func (d *Daemon) startMesh(ctx context.Context) error {
	// Generate the node's signing (ECDSA P-256) and ECDH (P-256) key pairs.
	signer, err := crypto.NewKeyPair()
	if err != nil {
		return fmt.Errorf("generate signing key: %w", err)
	}
	ecdh, err := crypto.NewEcdhKeyPair()
	if err != nil {
		return fmt.Errorf("generate ecdh key: %w", err)
	}
	d.signer = signer
	d.ecdh = ecdh

	// Trust registry and mDNS discoverer. The discoverer's address registry is
	// seeded from the trust registry; it is the source of known peer addresses.
	trust := mesh.NewTrust()
	discoverer := mesh.NewDiscoverer(mesh.DragonCloudServiceType, signer.NodeID(), d.cfg.DiscoveryInterval())

	// Transport serving the local document set to trusted peers.
	addr := fmt.Sprintf(":%d", d.cfg.MeshSyncPort())
	transport, err := mesh.NewTransport(addr, signer, ecdh, d.meshHandler)
	if err != nil {
		return fmt.Errorf("create mesh transport: %w", err)
	}
	d.transport = transport

	// MeshSyncer ties discovery, trust, transport and the sync engine together.
	d.meshSyncer = NewMeshSyncer(discoverer, trust, d.engine, d.cfg.DiscoveryInterval())
	d.meshSyncer.SetTransport(transport)

	// The mesh sync pass runs after each local sync.
	d.engine.SetMeshSync(func(ctx context.Context) error {
		return d.meshSyncer.SyncMesh(ctx)
	})

	// Serve the transport and run the discovery loop.
	go func() { _ = transport.Serve(ctx) }()
	go func() { _ = d.meshSyncer.Start(ctx) }()
	return nil
}

// meshHandler is the transport server-side handler bound to this daemon. It
// verifies the connecting peer is trusted and encrypts the local document set.
func (d *Daemon) meshHandler(ctx context.Context, peer *mesh.Peer, ch *mesh.Channel, paths []string) ([]*mesh.Envelope, error) {
	if d.meshSyncer == nil {
		return nil, errors.New("daemon: mesh syncer not initialized")
	}
	return d.meshSyncer.meshHandler(ctx, peer, ch, paths)
}

// newControlHandler builds the JSON-RPC method registry for the control plane.
func (d *Daemon) newControlHandler() *rpc.Handler {
	h := rpc.NewHandler()
	h.Register("status", d.handleStatus)
	h.Register("version", d.handleVersion)
	h.Register("plugins.list", d.handlePluginsList)
	h.Register("sync.status", d.handleSyncStatus)
	h.Register("sync.now", d.handleSyncNow)
	h.Register("conflicts.list", d.handleConflictsList)
	h.Register("mesh.trust.add", d.handleTrustAdd)
	h.Register("mesh.trust.remove", d.handleTrustRemove)
	h.Register("mesh.trust.list", d.handleTrustList)
	return h
}

// handleStatus returns the daemon status snapshot.
func (d *Daemon) handleStatus(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(d.Status())
}

// handleVersion returns the daemon version metadata.
func (d *Daemon) handleVersion(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]string{
		"version":   Version,
		"buildTime": BuildTime,
	})
}

// handlePluginsList returns the list of loaded plugins.
func (d *Daemon) handlePluginsList(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	return json.Marshal([]map[string]string{})
}

// handleSyncStatus returns the background sync configuration and state.
func (d *Daemon) handleSyncStatus(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"enabled":  d.cfg.Sync.Enabled,
		"interval": d.cfg.Sync.IntervalSeconds,
	})
}

// handleSyncNow triggers a manual sync pass.
func (d *Daemon) handleSyncNow(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	if err := d.engine.SyncNow(ctx); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]interface{}{"ok": true})
}

// handleConflictsList returns the list of unresolved merge conflicts.
func (d *Daemon) handleConflictsList(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{"conflicts": []interface{}{}})
}

// handleTrustAdd records a peer as trusted.
func (d *Daemon) handleTrustAdd(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	var req struct {
		NodeID string `json:"node_id"`
		Addr   string `json:"addr"`
	}
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, fmt.Errorf("decode trust add: %w", err)
	}
	if req.NodeID == "" || req.Addr == "" {
		return nil, errors.New("trust add requires node_id and addr")
	}
	if d.meshSyncer == nil {
		return nil, errors.New("daemon: mesh syncer not initialized")
	}
	d.meshSyncer.AddPeer(&mesh.Peer{NodeID: req.NodeID, Addr: req.Addr})
	return json.Marshal(map[string]interface{}{"ok": true})
}

// handleTrustRemove drops the trust entry for a node ID.
func (d *Daemon) handleTrustRemove(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	var req struct {
		NodeID string `json:"node_id"`
	}
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, fmt.Errorf("decode trust remove: %w", err)
	}
	if req.NodeID == "" {
		return nil, errors.New("trust remove requires node_id")
	}
	if d.meshSyncer == nil {
		return nil, errors.New("daemon: mesh syncer not initialized")
	}
	removed := d.meshSyncer.RemovePeer(req.NodeID)
	return json.Marshal(map[string]interface{}{"removed": removed})
}

// handleTrustList returns the list of trusted peers.
func (d *Daemon) handleTrustList(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
	if d.meshSyncer == nil {
		return nil, errors.New("daemon: mesh syncer not initialized")
	}
	peers := d.meshSyncer.TrustedPeers()
	out := make([]map[string]string, 0, len(peers))
	for _, p := range peers {
		out = append(out, map[string]string{"node_id": p.NodeID, "addr": p.Addr})
	}
	return json.Marshal(map[string]interface{}{"peers": out})
}
