// Package daemon runs the long-running DragonCloudSync sync process and
// exposes the gRPC control / sync surface consumed by the tray GUI, CLI and
// app front-ends.
package daemon

import (
	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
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
	syncEngine *SyncEngine
	running    bool
}

// SyncEngine coordinates background sync cycles.
type SyncEngine struct {
	cfg      *config.Config
	interval int
	running  bool
}

// New creates a new Daemon.
func New(cfg *config.Config) *Daemon {
	return &Daemon{cfg: cfg}
}

// Start initializes the daemon and begins serving RPC requests.
func (d *Daemon) Start() error {
	srv, err := NewGRPCServer()
	if err != nil {
		return err
	}
	d.server = srv
	return nil
}

// Stop shuts down the daemon gracefully.
func (d *Daemon) Stop() error {
	d.running = false
	return nil
}

// Status returns a snapshot of the daemon state.
func (d *Daemon) Status() map[string]interface{} {
	return map[string]interface{}{
		"running":   d.running,
		"version":   Version,
		"buildTime": BuildTime,
	}
}
