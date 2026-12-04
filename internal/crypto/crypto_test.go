package crypto

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestHash verifies SHA-256 (FIPS 180-4) hashing and hex encoding.
func TestHash(t *testing.T) {
	require.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", Hash([]byte("hello")))
}

// TestDigest verifies the raw SHA-256 digest.
func TestDigest(t *testing.T) {
	d := Digest([]byte("hello"))
	require.Len(t, d[:], 32)
}

// TestHMACSHA256 verifies HMAC-SHA256 (FIPS 198-1) computation.
func TestHMACSHA256(t *testing.T) {
	// RFC 4231 test case 2: key="Jefe", data="what do ya want for nothing?"
	got := HMACSHA256([]byte("Jefe"), []byte("what do ya want for nothing?"))
	require.Equal(t, "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843", got)
}

// TestAEADRoundTrip verifies AES-256-GCM encrypt/decrypt round trip.
func TestAEADRoundTrip(t *testing.T) {
	key := [32]byte{}
	for i := range key {
		key[i] = byte(i + 1)
	}
	nonce, ciphertext, err := AEADEncrypt(key, []byte("top secret"))
	require.NoError(t, err)
	require.Len(t, nonce, AESGCMNonceSize)
	require.NotEmpty(t, ciphertext)

	plain, err := AEADDecrypt(key, nonce, ciphertext)
	require.NoError(t, err)
	require.Equal(t, "top secret", string(plain))
}

// TestAEADTamperFails verifies ciphertext tampering is detected.
func TestAEADTamperFails(t *testing.T) {
	key := [32]byte{}
	for i := range key {
		key[i] = byte(i + 1)
	}
	nonce, ciphertext, err := AEADEncrypt(key, []byte("top secret"))
	require.NoError(t, err)

	ciphertext[0] ^= 0xff
	_, err = AEADDecrypt(key, nonce, ciphertext)
	require.Error(t, err)
}

// TestDeriveKey verifies Argon2id key derivation and salt validation.
func TestDeriveKey(t *testing.T) {
	salt := NewSalt()
	require.Len(t, salt, Argon2IDSaltLen)

	key, err := DeriveKey([]byte("master-password"), salt)
	require.NoError(t, err)
	require.Len(t, key[:], 32)

	_, err = DeriveKey([]byte("master-password"), []byte("short"))
	require.Error(t, err)

	_, err = DeriveKey([]byte(""), salt)
	require.Error(t, err)
}

// TestKeyPairSignVerify verifies ECDSA P-256 sign/verify.
func TestKeyPairSignVerify(t *testing.T) {
	kp, err := NewKeyPair()
	require.NoError(t, err)

	sig, err := kp.Sign([]byte("document-content"))
	require.NoError(t, err)
	require.NotEmpty(t, sig)

	require.NoError(t, Verify(kp.Pub, []byte("document-content"), sig))
	require.Error(t, Verify(kp.Pub, []byte("tampered-content"), sig))
}

// TestNodeID verifies stable node identity derivation.
func TestNodeID(t *testing.T) {
	kp, err := NewKeyPair()
	require.NoError(t, err)
	id1 := kp.NodeID()
	id2 := kp.NodeID()
	require.Equal(t, id1, id2)
	require.NotEmpty(t, id1)
}

// TestEcdhSharedKey verifies both peers derive the same shared key.
func TestEcdhSharedKey(t *testing.T) {
	a, err := NewEcdhKeyPair()
	require.NoError(t, err)
	b, err := NewEcdhKeyPair()
	require.NoError(t, err)

	ka, err := a.DeriveSharedKey(b.Pub)
	require.NoError(t, err)
	kb, err := b.DeriveSharedKey(a.Pub)
	require.NoError(t, err)
	require.Equal(t, ka, kb)
}

// TestHybridClock verifies deterministic ordering.
func TestHybridClock(t *testing.T) {
	a := HybridClock{Counter: 5, NodeID: "node-a"}
	b := HybridClock{Counter: 5, NodeID: "node-b"}
	require.True(t, HLCNewer(b, a))
	require.False(t, HLCNewer(a, b))
}

// TestEnforceFIPSDisabled verifies that not requesting FIPS mode is always
// accepted, regardless of the build tag.
func TestEnforceFIPSDisabled(t *testing.T) {
	require.NoError(t, EnforceFIPS(false))
}
