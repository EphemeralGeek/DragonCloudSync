package mesh

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/crypto"
	"github.com/stretchr/testify/require"
)

// testNode is a minimal mesh node for transport tests: key material, a document
// store, and a transport serving that store. The handler serves every requested
// path (trust checking is exercised at the MeshSyncer level, not here).
type testNode struct {
	signer    *crypto.KeyPair
	ecdh      *crypto.EcdhKeyPair
	store     map[string]string
	transport *Transport
}

func newTestNode(t *testing.T, store map[string]string) *testNode {
	t.Helper()
	signer, err := crypto.NewKeyPair()
	require.NoError(t, err)
	ecdh, err := crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	transport, err := NewTransport("127.0.0.1:0", signer, ecdh, func(ctx context.Context, peer *Peer, ch *Channel, paths []string) ([]*Envelope, error) {
		var all []string
		if len(paths) == 0 {
			all = storeKeys(store)
		} else {
			all = paths
		}
		envs := make([]*Envelope, 0, len(all))
		for _, path := range all {
			content, ok := store[path]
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
	return &testNode{signer: signer, ecdh: ecdh, store: store, transport: transport}
}

func storeKeys(store map[string]string) []string {
	out := make([]string, 0, len(store))
	for k := range store {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestTransportRoundTrip verifies a full mesh sync exchange over TCP: A serves
// its document set, B fetches it, and B decrypts the envelopes back to A's
// content.
func TestTransportRoundTrip(t *testing.T) {
	a := newTestNode(t, map[string]string{
		"/notes/todo.md":  "hello world",
		"/notes/other.md": "other content",
	})
	b := newTestNode(t, map[string]string{})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go func() { _ = a.transport.Serve(ctx) }()
	defer a.transport.Close()

	ch, envs, err := b.transport.Fetch(ctx, a.transport.Addr(), nil)
	require.NoError(t, err)
	require.Len(t, envs, 2)

	for _, env := range envs {
		content, err := ch.Decrypt(env)
		require.NoError(t, err)
		require.Equal(t, a.store[env.Path], content)
	}
}

// TestTransportRoundTripSpecificPath verifies a request for a single path
// returns only that path's envelope.
func TestTransportRoundTripSpecificPath(t *testing.T) {
	a := newTestNode(t, map[string]string{
		"/notes/todo.md":  "hello world",
		"/notes/other.md": "other content",
	})
	b := newTestNode(t, map[string]string{})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go func() { _ = a.transport.Serve(ctx) }()
	defer a.transport.Close()

	ch, envs, err := b.transport.Fetch(ctx, a.transport.Addr(), []string{"/notes/todo.md"})
	require.NoError(t, err)
	require.Len(t, envs, 1)
	require.Equal(t, "/notes/todo.md", envs[0].Path)

	content, err := ch.Decrypt(envs[0])
	require.NoError(t, err)
	require.Equal(t, "hello world", content)
}

// TestTransportFetchUnreachable verifies fetching from a closed address returns
// an error rather than hanging.
func TestTransportFetchUnreachable(t *testing.T) {
	b := newTestNode(t, map[string]string{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, _, err := b.transport.Fetch(ctx, "127.0.0.1:1", nil)
	require.Error(t, err)
}

// TestTransportServeReturnsOnContextCancel verifies the serve loop exits when the
// context is cancelled.
func TestTransportServeReturnsOnContextCancel(t *testing.T) {
	a := newTestNode(t, map[string]string{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, a.transport.Serve(ctx))
}

// TestTransportNewRequiresArgs verifies the transport cannot be built without
// key material and a handler.
func TestTransportNewRequiresArgs(t *testing.T) {
	_, err := NewTransport("127.0.0.1:0", nil, nil, nil)
	require.Error(t, err)
}
