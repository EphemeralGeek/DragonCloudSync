package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/internal/mesh"
	"github.com/stretchr/testify/require"
)

func TestSyncEngineRunningFalseWhenNew(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.False(t, s.Running())
}

func TestSyncEngineStartStop(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	ctx := context.Background()
	require.NoError(t, s.Start(ctx))
	require.True(t, s.Running())
	require.NoError(t, s.Stop())
	require.False(t, s.Running())
}

func TestSyncEngineStoreAndLoad(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.Store("/notes/todo.md", "hello world")
	content, ok := s.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", content)
	_, ok = s.Load("/missing.md")
	require.False(t, ok)
}

// TestSyncEngineSyncNowIsNoopWhenIdle verifies a manual sync pass succeeds
// without errors on a freshly created engine.
func TestSyncEngineSyncNowIsNoopWhenIdle(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.NoError(t, s.SyncNow(context.Background()))
}

// TestSyncEngineStopWhenNotRunningIsNoop verifies stopping an idle engine is safe.
func TestSyncEngineStopWhenNotRunningIsNoop(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.NoError(t, s.Stop())
}

func TestSyncEngineBaseFalseWhenNew(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	_, ok := s.Base("/notes/todo.md")
	require.False(t, ok)
}

func TestSyncEngineMarkSyncedStoresAndBases(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.MarkSynced("/notes/todo.md", "hello world")
	content, ok := s.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", content)
	base, ok := s.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", base)
}

func TestSyncEngineStoreDoesNotChangeBase(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.MarkSynced("/notes/todo.md", "base content")
	s.Store("/notes/todo.md", "local edit")
	content, ok := s.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "local edit", content)
	base, ok := s.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "base content", base)
}

// TestSyncEngineReconcileAdoptsIncomingWhenNoLocalContent verifies that a
// first sync against a peer adopts the peer content as the document.
func TestSyncEngineReconcileAdoptsIncomingWhenNoLocalContent(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	result, err := s.Reconcile("/notes/todo.md", "hello world")
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", result.Path)
	require.Equal(t, "hello world", result.Content)
	require.Empty(t, result.Conflicts)

	base, ok := s.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", base)
}

// TestSyncEngineReconcileMergesCleanlyAndAdvancesBase verifies a clean merge
// returns the merged content and advances the merge base.
func TestSyncEngineReconcileMergesCleanlyAndAdvancesBase(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.MarkSynced("/notes/todo.md", "base")
	result, err := s.Reconcile("/notes/todo.md", "peer-edit")
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", result.Path)
	require.Equal(t, "peer-edit", result.Content)
	require.Empty(t, result.Conflicts)

	base, ok := s.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "peer-edit", base)
}

// TestSyncEngineReconcileReportsConflictAndKeepsBase verifies a diverged sync
// surfaces the conflict while leaving the merge base untouched.
func TestSyncEngineReconcileReportsConflictAndKeepsBase(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.MarkSynced("/notes/todo.md", "base")
	s.Store("/notes/todo.md", "left-edit")

	result, err := s.Reconcile("/notes/todo.md", "right-edit")
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", result.Path)
	require.Len(t, result.Conflicts, 1)
	require.Equal(t, "base", result.Conflicts[0].Base)
	require.Equal(t, "left-edit", result.Conflicts[0].Left)
	require.Equal(t, "right-edit", result.Conflicts[0].Right)

	base, ok := s.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "base", base)
}

// TestSyncEngineRegisterUnregisterPeer verifies the trusted peer registry used
// by mesh sync passes.
func TestSyncEngineRegisterUnregisterPeer(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.Empty(t, s.Peers())

	s.RegisterPeer(&mesh.Peer{NodeID: "peer-b", Addr: "10.0.0.3:50051"})
	s.RegisterPeer(&mesh.Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"})
	peers := s.Peers()
	require.Len(t, peers, 2)
	require.Equal(t, "peer-a", peers[0].NodeID)
	require.Equal(t, "10.0.0.2:50051", peers[0].Addr)
	require.Equal(t, "peer-b", peers[1].NodeID)

	s.UnregisterPeer("peer-a")
	require.Len(t, s.Peers(), 1)
	require.Equal(t, "peer-b", s.Peers()[0].NodeID)
}

// TestSyncEngineSyncPeerExchangesAndMerges verifies a mesh sync pass asks the
// peer channel for content and reconciles the response into the local store.
func TestSyncEngineSyncPeerExchangesAndMerges(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.RegisterPeer(&mesh.Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"})
	s.MarkSynced("/notes/todo.md", "base")

	var fetchedPath string
	results, err := s.SyncPeer(context.Background(), &mesh.Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"}, func(ctx context.Context, peer *mesh.Peer, path string) (string, error) {
		fetchedPath = path
		return "peer-edit", nil
	})
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", fetchedPath)
	require.Len(t, results, 1)
	require.Equal(t, "/notes/todo.md", results[0].Path)
	require.Equal(t, "peer-edit", results[0].Content)
	require.Empty(t, results[0].Conflicts)

	base, ok := s.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "peer-edit", base)
}

// TestSyncEngineSyncPeerReportsConflict verifies a diverged peer exchange
// surfaces the conflict instead of silently overwriting local content.
func TestSyncEngineSyncPeerReportsConflict(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.RegisterPeer(&mesh.Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"})
	s.MarkSynced("/notes/todo.md", "base")
	s.Store("/notes/todo.md", "left-edit")

	results, err := s.SyncPeer(context.Background(), &mesh.Peer{NodeID: "peer-a", Addr: "10.0.0.2:50051"}, func(ctx context.Context, peer *mesh.Peer, path string) (string, error) {
		return "right-edit", nil
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Len(t, results[0].Conflicts, 1)
}

// TestSyncEngineSyncPeerRequiresPeer verifies a mesh sync pass without a peer
// is rejected.
func TestSyncEngineSyncPeerRequiresPeer(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	_, err := s.SyncPeer(context.Background(), nil, func(ctx context.Context, peer *mesh.Peer, path string) (string, error) {
		return "", nil
	})
	require.Error(t, err)
}
