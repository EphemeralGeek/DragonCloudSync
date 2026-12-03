// Package daemon runs the long-running DragonCloudSync sync process and
// exposes the gRPC control / sync surface consumed by the tray GUI, CLI and
// app front-ends.
package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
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

// Start launches the sync engine, JSON-RPC server and gRPC server, then blocks
// until the context is cancelled. Shutdown is performed via Stop once Start
// returns.
func (d *Daemon) Start(ctx context.Context) error {
	if err := d.engine.Start(ctx); err != nil {
		return err
	}
	if err := d.startRPCC(ctx); err != nil {
		return err
	}
	if err := d.startGRPC(ctx); err != nil {
		return err
	}
	d.mutex.Lock()
	d.running = true
	d.mutex.Unlock()
	<-ctx.Done()
	return nil
}

// Stop shuts the daemon down gracefully: sync engine, JSON-RPC and gRPC
// servers.
func (d *Daemon) Stop() error {
	d.engine.Stop()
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

// newControlHandler builds the JSON-RPC method registry for the control plane.
func (d *Daemon) newControlHandler() *rpc.Handler {
	h := rpc.NewHandler()
	h.Register("status", d.handleStatus)
	h.Register("version", d.handleVersion)
	h.Register("plugins.list", d.handlePluginsList)
	h.Register("sync.status", d.handleSyncStatus)
	h.Register("sync.now", d.handleSyncNow)
	h.Register("conflicts.list", d.handleConflictsList)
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
