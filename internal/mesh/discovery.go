// Package mesh implements the DragonCloudSync LAN mesh: device discovery,
// trust, per-peer channels and the state-vector sync exchange.
package mesh

import (
	"context"
	"fmt"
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

// Discoverer discovers live DragonCloudSync peers on the local network via
// multicast DNS-SD (service type _dragoncloud._udp.local).
type Discoverer struct {
	service  string
	nodeID   string
	interval time.Duration
	client   *dns.Client
}

// NewDiscoverer creates a Discoverer for the given service type. nodeID is
// the local node's identity used to name its service instance.
func NewDiscoverer(service, nodeID string, interval time.Duration) *Discoverer {
	return &Discoverer{
		service:  service,
		nodeID:   nodeID,
		interval: interval,
		client:   new(dns.Client),
	}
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
	return out, nil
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
