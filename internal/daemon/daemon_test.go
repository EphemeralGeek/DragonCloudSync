package daemon

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/stretchr/testify/require"
)

// TestDaemonStartStopWithMesh verifies the full daemon boots with the mesh
// transport and discovery loop wired in, and shuts down cleanly. The mesh
// sync port is allocated from a free port so the test is hermetic.
func TestDaemonStartStopWithMesh(t *testing.T) {
	dataDir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.DataDir = dataDir
	cfg.Sync.IntervalSeconds = 1
	cfg.Mesh.DiscoveryIntervalSeconds = 1

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg.Mesh.SyncPort = port

	d := New(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() { errCh <- d.Start(ctx) }()

	// Give the daemon a moment to come up, then cancel.
	time.Sleep(200 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not return after context cancel")
	}

	require.NoError(t, d.Stop())
}
