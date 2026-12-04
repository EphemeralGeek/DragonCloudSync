package mesh

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestDiscovererDiscoverContextCancelledReturnsError verifies a cancelled
// context fails the mDNS discovery query.
func TestDiscovererDiscoverContextCancelledReturnsError(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := d.Discover(ctx, 100*time.Millisecond)
	require.Error(t, err)
}

// TestDiscovererDiscoverPeersContextCancelledReturnsError verifies peer
// discovery propagates context cancellation as an error.
func TestDiscovererDiscoverPeersContextCancelledReturnsError(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := d.DiscoverPeers(ctx, 100*time.Millisecond)
	require.Error(t, err)
}

// TestDiscovererStartReturnsOnContextCancel verifies the discovery loop exits
// when the context is cancelled.
func TestDiscovererStartReturnsOnContextCancel(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, d.Start(ctx))
}

// TestTrustAddAndContains verifies peers can be registered and checked.
func TestTrustAddAndContains(t *testing.T) {
	tr := NewTrust()
	require.False(t, tr.Contains("peer-a"))

	tr.Add(&Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"})
	require.True(t, tr.Contains("peer-a"))

	require.True(t, tr.Remove("peer-a"))
	require.False(t, tr.Contains("peer-a"))
	// Removing an unknown node ID is a no-op that reports false.
	require.False(t, tr.Remove("peer-a"))
}

// TestTrustPeersSortedByNodeID verifies trusted peers are returned sorted by
// node ID so sync passes are deterministic.
func TestTrustPeersSortedByNodeID(t *testing.T) {
	tr := NewTrust()
	tr.Add(&Peer{NodeID: "peer-b", Addr: "10.0.0.3:50051"})
	tr.Add(&Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"})
	tr.Add(&Peer{NodeID: "", Addr: "10.0.0.9:50051"})

	peers := tr.Peers()
	require.Len(t, peers, 2)
	require.Equal(t, "peer-a", peers[0].NodeID)
	require.Equal(t, "10.0.0.2:50051", peers[0].Addr)
	require.Equal(t, "peer-b", peers[1].NodeID)
	require.Equal(t, "10.0.0.3:50051", peers[1].Addr)
}

// TestDiscovererToPeersMapsRegistry verifies discovered node IDs are turned
// into peers via the address registry, skipping unknown entries.
func TestDiscovererToPeersMapsRegistry(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	d.SetRegistry(map[string]string{
		"peer-a": "10.0.0.2:50051",
		"peer-b": "10.0.0.3:50051",
	})

	peers := d.toPeers([]string{"peer-b", "peer-a", "unknown"})
	require.Len(t, peers, 2)
	require.Equal(t, "peer-a", peers[0].NodeID)
	require.Equal(t, "10.0.0.2:50051", peers[0].Addr)
	require.Equal(t, "peer-b", peers[1].NodeID)
	require.Equal(t, "10.0.0.3:50051", peers[1].Addr)
}

// TestDiscovererToPeersEmptyRegistry verifies no peers resolve without a registry.
func TestDiscovererToPeersEmptyRegistry(t *testing.T) {
	d := NewDiscoverer(DragonCloudServiceType, "node", time.Second)
	require.Empty(t, d.toPeers([]string{"peer-a"}))
}
