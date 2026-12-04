//go:build !fips

package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/stretchr/testify/require"
)

// TestDaemonStartRejectsFIPSModeInNonFipsBuild verifies the daemon refuses to
// start when FIPS mode is requested but the binary was not built with the
// "fips" build tag.
func TestDaemonStartRejectsFIPSModeInNonFipsBuild(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FIPS = true
	d := New(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() { errCh <- d.Start(ctx) }()

	select {
	case err := <-errCh:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not return an error for FIPS mode in a non-FIPS build")
	}
}
