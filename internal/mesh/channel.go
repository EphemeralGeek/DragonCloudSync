// Channel encrypts and signs document content for transport over a mesh peer
// channel. Encryption uses an AES-256-GCM key derived via ECDH P-256 between
// the two nodes; every payload is signed with the sender's ECDSA P-256 key over
// its SHA-256 digest. The wire format is the Envelope type.
package mesh

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"errors"

	"github.com/dragon-enterprises/dragoncloudsync/internal/crypto"
)

// Envelope is a single signed + encrypted sync payload.
type Envelope struct {
	// Path is the document path the payload targets.
	Path string
	// Ciphertext is the AES-256-GCM ciphertext plus auth tag.
	Ciphertext []byte
	// Nonce is the AES-256-GCM nonce used for this payload.
	Nonce []byte
	// Signature is the ECDSA P-256 signature over the SHA-256 digest of the
	// plaintext content.
	Signature []byte
	// SignerNodeID is the node ID of the sender, used for trust checks.
	SignerNodeID string
}

// Channel wraps peer content in signed, encrypted envelopes. Encryption uses an
// AES-256-GCM key derived via ECDH P-256 between the two nodes; every payload
// is signed with the sender's ECDSA P-256 key over its SHA-256 digest. The
// receiver verifies incoming signatures against the peer's ECDSA public key.
type Channel struct {
	signer      *crypto.KeyPair
	peerPub     ecdsa.PublicKey
	localEcdh   *crypto.EcdhKeyPair
	peerEcdhPub *ecdh.PublicKey
	key         [32]byte
}

// NewChannel builds a channel that encrypts content destined for the given
// peer. Both nodes must hold ECDH key pairs; the AES key is derived from the
// P-256 shared secret between them. peerPub is the peer's ECDSA public key,
// used to verify the signatures on incoming envelopes.
func NewChannel(signer *crypto.KeyPair, peerPub ecdsa.PublicKey, localEcdh *crypto.EcdhKeyPair, peerEcdhPub *ecdh.PublicKey) (*Channel, error) {
	if signer == nil || peerPub.X == nil || localEcdh == nil || peerEcdhPub == nil {
		return nil, errors.New("mesh: channel requires signer, peer public keys and local ECDH key pair")
	}
	key, err := localEcdh.DeriveSharedKey(peerEcdhPub)
	if err != nil {
		return nil, err
	}
	return &Channel{
		signer:      signer,
		peerPub:     peerPub,
		localEcdh:   localEcdh,
		peerEcdhPub: peerEcdhPub,
		key:         key,
	}, nil
}

// Encrypt seals content for the peer: AES-256-GCM encryption plus an ECDSA
// P-256 signature over the SHA-256 digest of the plaintext.
func (c *Channel) Encrypt(path string, content string) (*Envelope, error) {
	nonce, ciphertext, err := crypto.AEADEncrypt(c.key, []byte(content))
	if err != nil {
		return nil, err
	}
	sig, err := c.signer.Sign([]byte(content))
	if err != nil {
		return nil, err
	}
	return &Envelope{
		Path:         path,
		Ciphertext:   ciphertext,
		Nonce:        nonce,
		Signature:    sig,
		SignerNodeID: c.signer.NodeID(),
	}, nil
}

// Decrypt opens and verifies the envelope produced by the peer.
func (c *Channel) Decrypt(env *Envelope) (string, error) {
	if env == nil {
		return "", errors.New("mesh: nil envelope")
	}
	content, err := crypto.AEADDecrypt(c.key, env.Nonce, env.Ciphertext)
	if err != nil {
		return "", err
	}
	if err := crypto.Verify(c.peerPub, []byte(content), env.Signature); err != nil {
		return "", err
	}
	return string(content), nil
}
