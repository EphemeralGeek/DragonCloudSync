package mesh

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDiscovererDiscoverContextCancelledReturnsError(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := d.Discover(ctx, 100*time.Millisecond)
	require.Error(t, err)
}

func TestDiscovererStartReturnsOnContextCancel(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, d.Start(ctx))
}
