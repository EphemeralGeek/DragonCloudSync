// Package mesh implements the DragonCloudSync LAN mesh: device discovery,
// trust, per-peer channels and the state-vector sync exchange.
package mesh

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// DragonCloudServiceType is the mDNS service type advertised by every
// DragonCloudSync node: _dragoncloud._udp.local.
const DragonCloudServiceType = "_dragoncloud._udp.local"

// mDNS multicast address / port used for service discovery.
const (
	mDNSMulticastAddr = "224.0.0.251"
	mDNSPort          = 5353
)

// Peer identifies a remote DragonCloudSync node on the local network together
// with the endpoint of its sync channel.
type Peer struct {
	// NodeID is the stable node identity (SHA-256 of the public key).
	NodeID string
	// Addr is the host:port endpoint of the peer's sync channel.
	Addr string
}

// Trust tracks which peers are allowed to take part in sync with this node.
type Trust struct {
	mu    sync.Mutex
	peers map[string]*Peer
}

// NewTrust returns an empty trust store.
func NewTrust() *Trust {
	return &Trust{peers: make(map[string]*Peer)}
}

// Add records peer as trusted. Passing a nil peer or an empty node ID is a no-op.
func (t *Trust) Add(peer *Peer) {
	if peer == nil || peer.NodeID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.peers[peer.NodeID] = peer
}

// Remove drops the trust entry for nodeID and reports whether it was present.
func (t *Trust) Remove(nodeID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.peers[nodeID]
	if ok {
		delete(t.peers, nodeID)
	}
	return ok
}

// Contains reports whether nodeID is currently trusted.
func (t *Trust) Contains(nodeID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.peers[nodeID]
	return ok
}

// Peers returns the trusted peers sorted by node ID for deterministic sync passes.
func (t *Trust) Peers() []*Peer {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]*Peer, 0, len(t.peers))
	for _, p := range t.peers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out
}

// Discoverer discovers live DragonCloudSync peers on the local network via
// multicast DNS-SD (service type _dragoncloud._udp.local).
type Discoverer struct {
	service  string
	nodeID   string
	interval time.Duration
	client   *dns.Client
	registry map[string]string
}

// NewDiscoverer creates a Discoverer for the given service type. nodeID is
// the local node's identity used to name its service instance.
func NewDiscoverer(service, nodeID string, interval time.Duration) *Discoverer {
	return NewDiscovererWithRegistry(service, nodeID, interval, nil)
}

// NewDiscovererWithRegistry creates a Discoverer that resolves discovered node
// IDs to sync channel addresses through the given registry (node ID -> addr).
func NewDiscovererWithRegistry(service, nodeID string, interval time.Duration, registry map[string]string) *Discoverer {
	return &Discoverer{
		service:  service,
		nodeID:   nodeID,
		interval: interval,
		client:   new(dns.Client),
		registry: registry,
	}
}

// SetRegistry replaces the node ID -> sync address registry used when turning
// discovery results into peers.
func (d *Discoverer) SetRegistry(registry map[string]string) {
	d.registry = registry
}

// Discover sends an mDNS service discovery query and returns the node IDs of
// peers currently advertising on the LAN.
func (d *Discoverer) Discover(ctx context.Context, timeout time.Duration) ([]string, error) {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(d.service), dns.TypePTR)
	m.RecursionDesired = false

	c := new(dns.Client)
	c.Net = "udp"
	c.Timeout = timeout
	resp, _, err := c.Exchange(m, fmt.Sprintf("%s:%d", mDNSMulticastAddr, mDNSPort))
	if err != nil {
		return nil, fmt.Errorf("mDNS discovery query failed: %w", err)
	}
	if resp == nil || len(resp.Answer) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, ans := range resp.Answer {
		ptr, ok := ans.(*dns.PTR)
		if !ok {
			continue
		}
		instance := ptr.Ptr
		if instance == "" {
			continue
		}
		if _, dup := seen[instance]; dup {
			continue
		}
		seen[instance] = struct{}{}
		out = append(out, instance)
	}
	sort.Strings(out)
	return out, nil
}

// DiscoverPeers runs an mDNS discovery query and resolves the answers into
// peers using this node's address registry. Node IDs without a registered sync
// address are skipped.
func (d *Discoverer) DiscoverPeers(ctx context.Context, timeout time.Duration) ([]*Peer, error) {
	nodeIDs, err := d.Discover(ctx, timeout)
	if err != nil {
		return nil, err
	}
	return d.toPeers(nodeIDs), nil
}

// toPeers converts discovered node IDs into peers via the address registry.
func (d *Discoverer) toPeers(nodeIDs []string) []*Peer {
	out := make([]*Peer, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		addr, ok := d.registry[id]
		if !ok || addr == "" {
			continue
		}
		out = append(out, &Peer{NodeID: id, Addr: addr})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out
}

// Start begins the periodic discovery loop. It blocks until the context is
// cancelled.
func (d *Discoverer) Start(ctx context.Context) error {
	ticker := time.NewTicker(d.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := d.runOnce(ctx); err != nil {
				return err
			}
		}
	}
}

func (d *Discoverer) runOnce(ctx context.Context) error {
	peers, err := d.Discover(ctx, 3*time.Second)
	if err != nil {
		return err
	}
	_ = peers
	return nil
}
