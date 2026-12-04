// MeshSyncer wires mDNS discovery, the peer trust registry, encrypted/signed
// peer channels, and the sync engine into a full mesh sync exchange.
//
// The exchange for a single peer is:
//
//  1. connect to the peer over the mesh transport (TCP),
//  2. handshake to exchange ECDSA + ECDH public keys,
//  3. fetch the peer's document set as signed, encrypted envelopes,
//  4. decrypt each envelope (verifying the peer's signature) and reconcile it
//     against the local store via a three-way merge.
//
// Only peers present in the trust registry are synced with (both as a client
// and as a server: the transport handler rejects untrusted peers).
package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/mesh"
)

// discoveryTimeout bounds a single mDNS discovery query.
const discoveryTimeout = 3 * time.Second

// MeshSyncer wires mDNS discovery, the peer trust registry, encrypted/signed
// peer channels, and the sync engine into a full mesh sync exchange.
type MeshSyncer struct {
	discoverer *mesh.Discoverer
	trust      *mesh.Trust
	transport  *mesh.Transport
	engine     *SyncEngine
	interval   time.Duration
}

// NewMeshSyncer creates a MeshSyncer. The transport is assigned via SetTransport
// after construction because the transport's handler references the MeshSyncer.
func NewMeshSyncer(discoverer *mesh.Discoverer, trust *mesh.Trust, engine *SyncEngine, interval time.Duration) *MeshSyncer {
	return &MeshSyncer{
		discoverer: discoverer,
		trust:      trust,
		engine:     engine,
		interval:   interval,
	}
}

// SetTransport assigns the transport used for mesh sync exchanges.
func (m *MeshSyncer) SetTransport(t *mesh.Transport) {
	m.transport = t
}

// NodeID returns this node's identity (derived from the signing key).
func (m *MeshSyncer) NodeID() string {
	return m.transport.NodeID()
}

// Start begins the periodic discovery loop. It blocks until the context is
// cancelled.
func (m *MeshSyncer) Start(ctx context.Context) error {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			m.discoverAndTrust(ctx)
		}
	}
}

// discoverAndTrust runs an mDNS discovery query and adds any discovered peers
// (with a known sync address) to the trust registry.
func (m *MeshSyncer) discoverAndTrust(ctx context.Context) {
	peers, err := m.discoverer.DiscoverPeers(ctx, discoveryTimeout)
	if err != nil {
		return
	}
	for _, peer := range peers {
		m.trust.Add(peer)
	}
}

// SyncMesh runs a single mesh sync pass: for every trusted peer, exchange
// encrypted, signed, merged document content over the peer channel. Failures
// for individual peers are collected and returned together.
func (m *MeshSyncer) SyncMesh(ctx context.Context) error {
	var errs []error
	for _, peer := range m.trust.Peers() {
		if err := m.syncWithPeer(ctx, peer); err != nil {
			errs = append(errs, fmt.Errorf("peer %s: %w", peer.NodeID, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

// syncWithPeer runs a single mesh sync exchange against peer: fetch the peer's
// document set over the encrypted/signed channel and reconcile each document
// against the local store.
func (m *MeshSyncer) syncWithPeer(ctx context.Context, peer *mesh.Peer) error {
	ch, envs, err := m.transport.Fetch(ctx, peer.Addr, nil)
	if err != nil {
		return err
	}
	for _, env := range envs {
		content, err := ch.Decrypt(env)
		if err != nil {
			return fmt.Errorf("decrypt %s: %w", env.Path, err)
		}
		if _, err := m.engine.Reconcile(env.Path, content); err != nil {
			return fmt.Errorf("reconcile %s: %w", env.Path, err)
		}
	}
	return nil
}

// meshHandler implements the transport server-side handler: it verifies the
// connecting peer is trusted and encrypts the local document set for it. An
// empty path list requests the entire local document set.
func (m *MeshSyncer) meshHandler(ctx context.Context, peer *mesh.Peer, ch *mesh.Channel, paths []string) ([]*mesh.Envelope, error) {
	if !m.trust.Contains(peer.NodeID) {
		return nil, fmt.Errorf("peer %s is not trusted", peer.NodeID)
	}
	var all []string
	if len(paths) == 0 {
		all = m.engine.localPaths()
	} else {
		all = paths
	}
	envelopes := make([]*mesh.Envelope, 0, len(all))
	for _, path := range all {
		content, ok := m.engine.Load(path)
		if !ok {
			continue
		}
		env, err := ch.Encrypt(path, content)
		if err != nil {
			return nil, fmt.Errorf("encrypt %s: %w", path, err)
		}
		envelopes = append(envelopes, env)
	}
	return envelopes, nil
}

// AddPeer records peer as trusted.
func (m *MeshSyncer) AddPeer(peer *mesh.Peer) {
	m.trust.Add(peer)
}

// RemovePeer drops the trust entry for nodeID and reports whether it was present.
func (m *MeshSyncer) RemovePeer(nodeID string) bool {
	return m.trust.Remove(nodeID)
}

// TrustedPeers returns the trusted peers sorted by node ID.
func (m *MeshSyncer) TrustedPeers() []*mesh.Peer {
	return m.trust.Peers()
}
