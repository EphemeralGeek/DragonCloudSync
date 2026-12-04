package daemon

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/internal/crypto"
	"github.com/dragon-enterprises/dragoncloudsync/internal/mesh"
	"github.com/stretchr/testify/require"
)

// meshTestNode is a self-contained mesh node: a sync engine, a trust registry,
// a transport serving that engine's document set, and a MeshSyncer tying them
// together. The transport handler serves the engine's store to trusted peers.
type meshTestNode struct {
	engine    *SyncEngine
	trust     *mesh.Trust
	transport *mesh.Transport
	syncer    *MeshSyncer
}

func newMeshTestNode(t *testing.T, engine *SyncEngine) *meshTestNode {
	t.Helper()
	signer, err := crypto.NewKeyPair()
	require.NoError(t, err)
	ecdh, err := crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	trust := mesh.NewTrust()

	transport, err := mesh.NewTransport("127.0.0.1:0", signer, ecdh, func(ctx context.Context, peer *mesh.Peer, ch *mesh.Channel, paths []string) ([]*mesh.Envelope, error) {
		// Mirror the real meshHandler: refuse to serve untrusted peers.
		if !trust.Contains(peer.NodeID) {
			return nil, fmt.Errorf("peer %s is not trusted", peer.NodeID)
		}
		var all []string
		if len(paths) == 0 {
			all = engine.localPaths()
		} else {
			all = paths
		}
		envs := make([]*mesh.Envelope, 0, len(all))
		for _, path := range all {
			content, ok := engine.Load(path)
			if !ok {
				continue
			}
			env, err := ch.Encrypt(path, content)
			if err != nil {
				return nil, err
			}
			envs = append(envs, env)
		}
		return envs, nil
	})
	require.NoError(t, err)

	syncer := NewMeshSyncer(mesh.NewDiscoverer(mesh.DragonCloudServiceType, signer.NodeID(), time.Second), trust, engine, time.Second)
	syncer.SetTransport(transport)
	return &meshTestNode{engine: engine, trust: trust, transport: transport, syncer: syncer}
}

// serve starts the node's transport in the background for the duration of the
// test.
func (n *meshTestNode) serve(t *testing.T, ctx context.Context) {
	t.Helper()
	go func() { _ = n.transport.Serve(ctx) }()
	t.Cleanup(func() { _ = n.transport.Close() })
}

// TestMeshSyncerSyncMeshSyncsTrustedPeer verifies a full mesh exchange: A
// fetches B's document over the encrypted/signed channel and reconciles it.
// B's content matches A's merge base, so A's local edit is preserved and the
// base is unchanged.
func TestMeshSyncerSyncMeshSyncsTrustedPeer(t *testing.T) {
	aEngine := NewSyncEngine(&config.Config{}, time.Second)
	aEngine.MarkSynced("/notes/todo.md", "base")
	aEngine.Store("/notes/todo.md", "left-edit")
	a := newMeshTestNode(t, aEngine)

	bEngine := NewSyncEngine(&config.Config{}, time.Second)
	bEngine.MarkSynced("/notes/todo.md", "base")
	b := newMeshTestNode(t, bEngine)

	// Both sides must trust each other: A fetches from B, B serves to A.
	a.trust.Add(&mesh.Peer{NodeID: b.syncer.NodeID(), Addr: b.transport.Addr()})
	b.trust.Add(&mesh.Peer{NodeID: a.syncer.NodeID(), Addr: a.transport.Addr()})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b.serve(t, ctx)

	require.NoError(t, a.syncer.SyncMesh(ctx))

	content, ok := aEngine.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "left-edit", content)
	base, ok := aEngine.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "base", base)
}

// TestMeshSyncerSyncMeshMergesCleanlyAndAdvancesBase verifies that when A has
// no local edit and B has a new version, the clean merge adopts B's content and
// advances the merge base.
func TestMeshSyncerSyncMeshMergesCleanlyAndAdvancesBase(t *testing.T) {
	aEngine := NewSyncEngine(&config.Config{}, time.Second)
	aEngine.MarkSynced("/notes/todo.md", "base")
	a := newMeshTestNode(t, aEngine)

	bEngine := NewSyncEngine(&config.Config{}, time.Second)
	bEngine.MarkSynced("/notes/todo.md", "peer-edit")
	b := newMeshTestNode(t, bEngine)

	a.trust.Add(&mesh.Peer{NodeID: b.syncer.NodeID(), Addr: b.transport.Addr()})
	b.trust.Add(&mesh.Peer{NodeID: a.syncer.NodeID(), Addr: a.transport.Addr()})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b.serve(t, ctx)

	require.NoError(t, a.syncer.SyncMesh(ctx))

	content, ok := aEngine.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "peer-edit", content)
	base, ok := aEngine.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "peer-edit", base)
}

// TestMeshSyncerSyncMeshReportsConflict verifies that when both sides diverged,
// the merge does not overwrite A's local edit and the merge base is left
// untouched (the conflict path).
func TestMeshSyncerSyncMeshReportsConflict(t *testing.T) {
	aEngine := NewSyncEngine(&config.Config{}, time.Second)
	aEngine.MarkSynced("/notes/todo.md", "base")
	aEngine.Store("/notes/todo.md", "left-edit")
	a := newMeshTestNode(t, aEngine)

	bEngine := NewSyncEngine(&config.Config{}, time.Second)
	bEngine.MarkSynced("/notes/todo.md", "right-edit")
	b := newMeshTestNode(t, bEngine)

	a.trust.Add(&mesh.Peer{NodeID: b.syncer.NodeID(), Addr: b.transport.Addr()})
	b.trust.Add(&mesh.Peer{NodeID: a.syncer.NodeID(), Addr: a.transport.Addr()})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b.serve(t, ctx)

	require.NoError(t, a.syncer.SyncMesh(ctx))

	// The conflict path stores the merged draft (the base line) rather than
	// overwriting with B's content, and leaves the merge base untouched.
	content, ok := aEngine.Load("/notes/todo.md")
	require.True(t, ok)
	require.NotEqual(t, "right-edit", content)
	base, ok := aEngine.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "base", base)
}

// TestMeshSyncerSyncMeshIgnoresUntrustedPeer verifies a peer that does not trust
// A is not served to: the exchange fails because B rejects A's connection.
func TestMeshSyncerSyncMeshIgnoresUntrustedPeer(t *testing.T) {
	aEngine := NewSyncEngine(&config.Config{}, time.Second)
	aEngine.MarkSynced("/notes/todo.md", "base")
	a := newMeshTestNode(t, aEngine)

	bEngine := NewSyncEngine(&config.Config{}, time.Second)
	bEngine.MarkSynced("/notes/todo.md", "base")
	b := newMeshTestNode(t, bEngine)

	// A trusts B, but B does not trust A.
	a.trust.Add(&mesh.Peer{NodeID: b.syncer.NodeID(), Addr: b.transport.Addr()})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b.serve(t, ctx)

	require.Error(t, a.syncer.SyncMesh(ctx))
}

// TestMeshSyncerSyncMeshUnreachablePeer verifies a peer whose address is closed
// surfaces an error rather than panicking or hanging.
func TestMeshSyncerSyncMeshUnreachablePeer(t *testing.T) {
	aEngine := NewSyncEngine(&config.Config{}, time.Second)
	aEngine.MarkSynced("/notes/todo.md", "base")
	a := newMeshTestNode(t, aEngine)

	a.trust.Add(&mesh.Peer{NodeID: "peer-x", Addr: "127.0.0.1:1"})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	require.Error(t, a.syncer.SyncMesh(ctx))
}

// TestMeshHandlerRejectsUntrustedPeer verifies the transport server-side
// handler refuses to serve an untrusted peer.
func TestMeshHandlerRejectsUntrustedPeer(t *testing.T) {
	engine := NewSyncEngine(&config.Config{}, time.Second)
	engine.MarkSynced("/notes/todo.md", "hello")
	trust := mesh.NewTrust()
	syncer := NewMeshSyncer(mesh.NewDiscoverer(mesh.DragonCloudServiceType, "node", time.Second), trust, engine, time.Second)

	signer, err := crypto.NewKeyPair()
	require.NoError(t, err)
	ecdh, err := crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	peerEcdh, err := crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	peerSigner, err := crypto.NewKeyPair()
	require.NoError(t, err)
	ch, err := mesh.NewChannel(signer, peerSigner.Pub, ecdh, peerEcdh.Pub)
	require.NoError(t, err)

	_, err = syncer.meshHandler(context.Background(), &mesh.Peer{NodeID: "untrusted", Addr: "127.0.0.1:1"}, ch, nil)
	require.Error(t, err)
}

// TestMeshHandlerServesTrustedPeer verifies the transport server-side handler
// encrypts and returns the local document set for a trusted peer.
func TestMeshHandlerServesTrustedPeer(t *testing.T) {
	engine := NewSyncEngine(&config.Config{}, time.Second)
	engine.MarkSynced("/notes/todo.md", "hello")
	trust := mesh.NewTrust()
	trust.Add(&mesh.Peer{NodeID: "peer-a", Addr: "127.0.0.1:1"})
	syncer := NewMeshSyncer(mesh.NewDiscoverer(mesh.DragonCloudServiceType, "node", time.Second), trust, engine, time.Second)

	signer, err := crypto.NewKeyPair()
	require.NoError(t, err)
	ecdh, err := crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	peerEcdh, err := crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	peerSigner, err := crypto.NewKeyPair()
	require.NoError(t, err)
	ch, err := mesh.NewChannel(signer, peerSigner.Pub, ecdh, peerEcdh.Pub)
	require.NoError(t, err)

	envs, err := syncer.meshHandler(context.Background(), &mesh.Peer{NodeID: "peer-a", Addr: "127.0.0.1:1"}, ch, nil)
	require.NoError(t, err)
	require.Len(t, envs, 1)
	require.Equal(t, "/notes/todo.md", envs[0].Path)
}
