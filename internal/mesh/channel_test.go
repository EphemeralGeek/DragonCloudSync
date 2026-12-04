package mesh

import (
	"crypto/ecdsa"
	"testing"

	"github.com/dragon-enterprises/dragoncloudsync/internal/crypto"
	"github.com/stretchr/testify/require"
)

// newTestNodes generates the full key material for two mesh nodes (A and B):
// an ECDSA signing key pair and an ECDH key pair each.
func newTestNodes(t *testing.T) (a, b *crypto.KeyPair, aEcdh, bEcdh *crypto.EcdhKeyPair) {
	t.Helper()
	var err error
	a, err = crypto.NewKeyPair()
	require.NoError(t, err)
	b, err = crypto.NewKeyPair()
	require.NoError(t, err)
	aEcdh, err = crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	bEcdh, err = crypto.NewEcdhKeyPair()
	require.NoError(t, err)
	return a, b, aEcdh, bEcdh
}

// newTestChannels builds the two directional channels for a real exchange:
// chAB encrypts for B (signs with A, verifies against B's public key) and
// chBA encrypts for A (signs with B, verifies against A's public key).
func newTestChannels(t *testing.T) (*Channel, *Channel) {
	t.Helper()
	a, b, aEcdh, bEcdh := newTestNodes(t)
	chAB, err := NewChannel(a, b.Pub, aEcdh, bEcdh.Pub)
	require.NoError(t, err)
	chBA, err := NewChannel(b, a.Pub, bEcdh, aEcdh.Pub)
	require.NoError(t, err)
	return chAB, chBA
}

// TestChannelEncryptDecryptRoundTrip verifies a real two-node exchange: A
// encrypts and signs, B decrypts and verifies the signature against A's
// public key.
func TestChannelEncryptDecryptRoundTrip(t *testing.T) {
	a, b, aEcdh, bEcdh := newTestNodes(t)
	chAB, err := NewChannel(a, b.Pub, aEcdh, bEcdh.Pub)
	require.NoError(t, err)
	chBA, err := NewChannel(b, a.Pub, bEcdh, aEcdh.Pub)
	require.NoError(t, err)

	env, err := chAB.Encrypt("/notes/todo.md", "hello world")
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", env.Path)
	require.NotEmpty(t, env.Ciphertext)
	require.NotEmpty(t, env.Nonce)
	require.NotEmpty(t, env.Signature)
	require.Equal(t, a.NodeID(), env.SignerNodeID)

	// B's channel decrypts and verifies against A's public key.
	content, err := chBA.Decrypt(env)
	require.NoError(t, err)
	require.Equal(t, "hello world", content)
}

// TestChannelDecryptRejectsTamperedCiphertext verifies ciphertext tampering
// breaks the AES-256-GCM authentication.
func TestChannelDecryptRejectsTamperedCiphertext(t *testing.T) {
	chAB, chBA := newTestChannels(t)
	env, err := chAB.Encrypt("/notes/todo.md", "hello world")
	require.NoError(t, err)
	env.Ciphertext[0] ^= 0xff
	_, err = chBA.Decrypt(env)
	require.Error(t, err)
}

// TestChannelDecryptRejectsBadSignature verifies content with a forged
// signature is rejected.
func TestChannelDecryptRejectsBadSignature(t *testing.T) {
	chAB, chBA := newTestChannels(t)
	env, err := chAB.Encrypt("/notes/todo.md", "hello world")
	require.NoError(t, err)
	env.Signature = []byte("forged-signature")
	_, err = chBA.Decrypt(env)
	require.Error(t, err)
}

// TestChannelDecryptRejectsForeignSignature verifies an envelope signed by a
// third node is rejected: the receiver verifies against the peer's public key,
// not its own. The channel reuses the same ECDH keys as chBA so the AES keys
// match; only the signing key differs, isolating the signature check.
func TestChannelDecryptRejectsForeignSignature(t *testing.T) {
	_, chBA := newTestChannels(t)
	other, _, _, _ := newTestNodes(t)
	chForeign, err := NewChannel(other, chBA.peerPub, chBA.localEcdh, chBA.peerEcdhPub)
	require.NoError(t, err)
	env, err := chForeign.Encrypt("/notes/todo.md", "hello world")
	require.NoError(t, err)
	_, err = chBA.Decrypt(env)
	require.Error(t, err)
}

// TestChannelDecryptRejectsNilEnvelope verifies nil envelopes are rejected.
func TestChannelDecryptRejectsNilEnvelope(t *testing.T) {
	_, chBA := newTestChannels(t)
	_, err := chBA.Decrypt(nil)
	require.Error(t, err)
}

// TestChannelRequiresKeyPairs verifies the channel cannot be built without
// crypto material.
func TestChannelRequiresKeyPairs(t *testing.T) {
	ch, err := NewChannel(nil, ecdsa.PublicKey{}, nil, nil)
	require.Error(t, err)
	require.Nil(t, ch)
}
