// Transport serves mesh sync exchanges over TCP. The server side accepts
// connections, performs the handshake, and responds to sync requests with
// signed, encrypted envelopes. The client side connects to a peer, performs
// the handshake, requests document paths, and receives the peer's envelopes.
//
// The wire protocol is one JSON document per direction:
//
//	client -> server: Handshake{NodeID, EcdsaPub, EcdhPub}
//	server -> client: Handshake{NodeID, EcdsaPub, EcdhPub}
//	client -> server: SyncRequest{Paths}
//	server -> client: SyncResponse{Envelopes}
//
// The handshake carries each side's ECDSA public key (used to verify
// signatures) and ECDH public key (used to derive the AES-256-GCM session key).
package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/crypto"
)

// defaultReadTimeout bounds a blocking read when the context carries no
// deadline, so a stuck connection cannot block a handler forever.
const defaultReadTimeout = 10 * time.Second

// dialTimeout bounds the TCP dial to a peer.
const dialTimeout = 5 * time.Second

// Handshake is exchanged at the start of every mesh sync connection. Each side
// advertises its ECDSA public key (used to verify signatures) and ECDH public
// key (used to derive the session key). The node ID is derived from the ECDSA
// public key and is used for trust checks.
type Handshake struct {
	NodeID   string `json:"node_id"`
	EcdsaPub string `json:"ecdsa_pub"`
	EcdhPub  string `json:"ecdh_pub"`
}

// SyncRequest is a client's list of document paths it wants to fetch from the
// peer. An empty path list requests the peer's entire document set.
type SyncRequest struct {
	Paths []string `json:"paths"`
}

// SyncResponse carries the peer's envelopes for the requested paths.
type SyncResponse struct {
	Envelopes []*Envelope `json:"envelopes"`
}

// Transport serves mesh sync exchanges over TCP. signer and ecdh are the local
// key material used to build per-peer channels; handler produces the encrypted
// envelopes for a connection's requested paths.
type Transport struct {
	lis     net.Listener
	signer  *crypto.KeyPair
	ecdh    *crypto.EcdhKeyPair
	handler func(ctx context.Context, peer *Peer, ch *Channel, paths []string) ([]*Envelope, error)
}

// NewTransport creates a Transport listening on addr. signer and ecdh are the
// local key material used to build per-peer channels; handler produces the
// encrypted envelopes for a connection's requested paths.
func NewTransport(addr string, signer *crypto.KeyPair, ecdh *crypto.EcdhKeyPair, handler func(ctx context.Context, peer *Peer, ch *Channel, paths []string) ([]*Envelope, error)) (*Transport, error) {
	if signer == nil || ecdh == nil || handler == nil {
		return nil, errors.New("mesh: transport requires signer, ecdh key pair and handler")
	}
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen mesh transport: %w", err)
	}
	return &Transport{lis: lis, signer: signer, ecdh: ecdh, handler: handler}, nil
}

// Addr returns the local address the transport is listening on.
func (t *Transport) Addr() string {
	return t.lis.Addr().String()
}

// NodeID returns this node's identity (derived from the signing key).
func (t *Transport) NodeID() string {
	return t.signer.NodeID()
}

// Serve accepts connections and serves mesh sync exchanges until the context
// is cancelled, at which point the listener is closed and Serve returns nil.
func (t *Transport) Serve(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		_ = t.lis.Close()
	}()
	for {
		conn, err := t.lis.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil // clean shutdown
			}
			return err
		}
		go t.serveConn(ctx, conn)
	}
}

// Fetch connects to the peer at peerAddr, performs the handshake, requests the
// given paths, and returns the channel to the peer (for decrypting envelopes)
// plus the peer's envelopes. An empty paths slice requests the peer's entire
// document set.
func (t *Transport) Fetch(ctx context.Context, peerAddr string, paths []string) (*Channel, []*Envelope, error) {
	conn, err := net.DialTimeout("tcp", peerAddr, dialTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf("dial mesh peer: %w", err)
	}
	defer conn.Close()

	// Send our handshake and read the peer's.
	if err := t.writeJSON(conn, t.handshake()); err != nil {
		return nil, nil, fmt.Errorf("send handshake: %w", err)
	}
	var theirHS Handshake
	if err := t.readJSON(ctx, conn, &theirHS); err != nil {
		return nil, nil, fmt.Errorf("read handshake: %w", err)
	}

	// Build the channel to the peer from the advertised public keys.
	peerPub, err := crypto.ParsePublicKey(theirHS.EcdsaPub)
	if err != nil {
		return nil, nil, fmt.Errorf("parse peer ecdsa public key: %w", err)
	}
	peerEcdhPub, err := crypto.ParseEcdhPublicKey(theirHS.EcdhPub)
	if err != nil {
		return nil, nil, fmt.Errorf("parse peer ecdh public key: %w", err)
	}
	ch, err := NewChannel(t.signer, peerPub, t.ecdh, peerEcdhPub)
	if err != nil {
		return nil, nil, fmt.Errorf("build channel: %w", err)
	}

	// Send the sync request and read the response.
	if err := t.writeJSON(conn, SyncRequest{Paths: paths}); err != nil {
		return nil, nil, fmt.Errorf("send sync request: %w", err)
	}
	var resp SyncResponse
	if err := t.readJSON(ctx, conn, &resp); err != nil {
		return nil, nil, fmt.Errorf("read sync response: %w", err)
	}
	return ch, resp.Envelopes, nil
}

// handshake builds this node's handshake advertisement.
func (t *Transport) handshake() Handshake {
	return Handshake{
		NodeID:   t.signer.NodeID(),
		EcdsaPub: t.signer.PointHex(),
		EcdhPub:  t.ecdh.PubHex(),
	}
}

// serveConn handles a single incoming mesh sync connection: handshake, then a
// sync request/response exchange.
func (t *Transport) serveConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()

	// Read the client's handshake.
	var hs Handshake
	if err := t.readJSON(ctx, conn, &hs); err != nil {
		return
	}

	// Parse the client's public keys and build the channel to the client.
	peerPub, err := crypto.ParsePublicKey(hs.EcdsaPub)
	if err != nil {
		return
	}
	peerEcdhPub, err := crypto.ParseEcdhPublicKey(hs.EcdhPub)
	if err != nil {
		return
	}
	ch, err := NewChannel(t.signer, peerPub, t.ecdh, peerEcdhPub)
	if err != nil {
		return
	}

	// Send our handshake and read the sync request.
	if err := t.writeJSON(conn, t.handshake()); err != nil {
		return
	}
	var req SyncRequest
	if err := t.readJSON(ctx, conn, &req); err != nil {
		return
	}

	// Produce the envelopes via the handler and send the response.
	peer := &Peer{NodeID: hs.NodeID, Addr: conn.RemoteAddr().String()}
	envs, err := t.handler(ctx, peer, ch, req.Paths)
	if err != nil {
		return
	}
	if err := t.writeJSON(conn, SyncResponse{Envelopes: envs}); err != nil {
		return
	}
}

// readJSON reads a single JSON document from conn into v. The read is bounded
// by the context deadline, or defaultReadTimeout when the context has none.
func (t *Transport) readJSON(ctx context.Context, conn net.Conn, v any) error {
	deadline := effectiveDeadline(ctx)
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	return json.NewDecoder(conn).Decode(v)
}

// writeJSON writes a single JSON document to conn.
func (t *Transport) writeJSON(conn net.Conn, v any) error {
	return json.NewEncoder(conn).Encode(v)
}

// effectiveDeadline returns the context deadline, or now + defaultReadTimeout
// when the context has none.
func effectiveDeadline(ctx context.Context) time.Time {
	if d, ok := ctx.Deadline(); ok {
		return d
	}
	return time.Now().Add(defaultReadTimeout)
}

// Close shuts down the transport listener.
func (t *Transport) Close() error {
	return t.lis.Close()
}
