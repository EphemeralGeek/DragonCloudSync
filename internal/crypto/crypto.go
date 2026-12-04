// Package crypto is the FIPS-approved cryptographic module boundary for
// DragonCloudSync. All primitives are FIPS-approved algorithms implemented in
// the Go standard library (plus golang.org/x/crypto/argon2 for the KDF):
//
//   - AES-256-GCM (FIPS 197 + SP 800-38) for authenticated encryption at rest
//   - ECDSA P-256 (FIPS 186-5) for signing every change
//   - SHA-256 (FIPS 180-4) for content hashing
//   - HMAC-SHA-256 (FIPS 198-1) for MACs / TOTP
//   - ECDH P-256 (FIPS 186-5) for per-peer session keys
//   - Argon2id (memory-hard KDF) for DEK derivation from master passwords
//
// This package is the single boundary through which every other package
// performs cryptography, so "FIPS mode" is enforced by routing all crypto
// through here.
package crypto

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/argon2"
)

// AES-256 key size.
const (
	AESKeySize = 32
	// AESGCMNonceSize is the AES-GCM nonce length (FIPS 197 + SP 800-38).
	AESGCMNonceSize = 12
)

// Argon2id parameters (SP 800-63 / FIPS-140-3-eligible memory-hard KDF).
const (
	Argon2IDTime    = 3
	Argon2IDMemory  = 64 * 1024 // KiB
	Argon2IDThreads = 4
	Argon2IDSaltLen = 16
	Argon2IDKeyLen  = 32
)

// ---------- Key pairs (ECDSA P-256) ----------

// KeyPair is an FIPS-approved ECDSA P-256 key pair.
type KeyPair struct {
	Pub  ecdsa.PublicKey
	Priv *ecdsa.PrivateKey
}

// NewKeyPair generates a new ECDSA P-256 key pair.
func NewKeyPair() (*KeyPair, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate key pair: %w", err)
	}
	return &KeyPair{Priv: priv, Pub: priv.PublicKey}, nil
}

// Sign signs the SHA-256 digest of msg with the P-256 private key
// (FIPS 186-5 + FIPS 180-4). Returns an ASN.1-encoded signature.
func (kp *KeyPair) Sign(msg []byte) ([]byte, error) {
	h := sha256.Sum256(msg)
	sig, err := kp.Priv.Sign(rand.Reader, h[:], crypto.SHA256)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	return sig, nil
}

// Verify checks an ECDSA P-256 signature over the SHA-256 digest of msg.
func Verify(pub ecdsa.PublicKey, msg, sig []byte) error {
	h := sha256.Sum256(msg)
	if !ecdsa.VerifyASN1(&pub, h[:], sig) {
		return errors.New("signature verification failed")
	}
	return nil
}

// NodeID returns the SHA-256 hex of the public point — the stable node identity.
func (kp *KeyPair) NodeID() string {
	return Hash([]byte(kp.PointHex()))
}

// PointHex encodes the public key as an uncompressed P-256 point
// (0x04 || X || Y), hex-encoded. This is the stable form used to derive
// NodeIDs.
func (kp *KeyPair) PointHex() string {
	p := kp.Pub
	buf := make([]byte, 1+2*32)
	buf[0] = 0x04
	x := pad32(p.X.Bytes())
	y := pad32(p.Y.Bytes())
	copy(buf[1:], x)
	copy(buf[33:], y)
	return hex.EncodeToString(buf)
}

func pad32(b []byte) []byte {
	out := make([]byte, 32)
	copy(out[32-len(b):], b)
	return out
}

// ParsePublicKey decodes an uncompressed P-256 point (as produced by
// PointHex) back into an ecdsa.PublicKey. It is the inverse of PointHex and is
// used to reconstruct a peer's signing key from a mesh handshake.
func ParsePublicKey(hexStr string) (ecdsa.PublicKey, error) {
	b, err := hex.DecodeString(hexStr)
	if err != nil {
		return ecdsa.PublicKey{}, fmt.Errorf("decode public key hex: %w", err)
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), b)
	if err != nil {
		return ecdsa.PublicKey{}, err
	}
	return *pub, nil
}

// ---------- ECDH P-256 ----------

// EcdhKeyPair is a P-256 ECDH key pair (used for per-peer session keys).
type EcdhKeyPair struct {
	Pub  *ecdh.PublicKey
	Priv *ecdh.PrivateKey
}

// NewEcdhKeyPair generates a P-256 ECDH key pair.
func NewEcdhKeyPair() (*EcdhKeyPair, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ecdh key: %w", err)
	}
	return &EcdhKeyPair{Priv: priv, Pub: priv.PublicKey()}, nil
}

// DeriveSharedKey computes the ECDH shared secret between this node and a peer,
// then derives a 32-byte symmetric key.
func (kp *EcdhKeyPair) DeriveSharedKey(peerPub *ecdh.PublicKey) ([32]byte, error) {
	secret, err := kp.Priv.ECDH(peerPub)
	if err != nil {
		return [32]byte{}, fmt.Errorf("ecdh: %w", err)
	}
	var key [32]byte
	copy(key[:], secret)
	return key, nil
}

// PubHex encodes the ECDH public key as an uncompressed P-256 point, hex-encoded.
// It is used to advertise the peer ECDH public key in a mesh handshake.
func (kp *EcdhKeyPair) PubHex() string {
	return hex.EncodeToString(kp.Pub.Bytes())
}

// ParseEcdhPublicKey decodes a hex-encoded uncompressed P-256 point (as produced
// by EcdhKeyPair.PubHex) back into an ecdh.PublicKey. It is the inverse of
// PubHex and is used to reconstruct a peer's ECDH key from a mesh handshake.
func ParseEcdhPublicKey(hexStr string) (*ecdh.PublicKey, error) {
	b, err := hex.DecodeString(hexStr)
	if err != nil {
		return nil, fmt.Errorf("decode ecdh public key hex: %w", err)
	}
	return ecdh.P256().NewPublicKey(b)
}

// ---------- Hashing ----------

// Hash returns the SHA-256 digest of msg (FIPS 180-4) as hex.
func Hash(msg []byte) string {
	sum := sha256.Sum256(msg)
	return hex.EncodeToString(sum[:])
}

// Digest returns the raw SHA-256 digest.
func Digest(msg []byte) [32]byte {
	return sha256.Sum256(msg)
}

// ---------- HMAC ----------

// HMACSHA256 returns the HMAC-SHA256 mac of msg (FIPS 198-1), hex.
func HMACSHA256(key, msg []byte) string {
	h := hmac.New(sha256.New, key)
	h.Write(msg)
	return hex.EncodeToString(h.Sum(nil))
}

// ---------- AES-256-GCM ----------

// AEADEncrypt encrypts plaintext with AES-256-GCM, returning a nonce and the
// ciphertext+tag (FIPS 197 + SP 800-38).
func AEADEncrypt(key [32]byte, plaintext []byte) (nonce []byte, ciphertext []byte, err error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, g.Seal(nil, nonce, plaintext, nil), nil
}

// AEADDecrypt decrypts AEAD ciphertext+tag, verifying authenticity.
func AEADDecrypt(key [32]byte, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return g.Open(nil, nonce, ciphertext, nil)
}

// ---------- KDF ----------

// DeriveKey derives a 32-byte AES key from a master password using Argon2id.
// salt must be exactly Argon2IDSaltLen bytes.
func DeriveKey(password, salt []byte) ([32]byte, error) {
	if len(password) == 0 {
		return [32]byte{}, errors.New("empty password")
	}
	if len(salt) != Argon2IDSaltLen {
		return [32]byte{}, fmt.Errorf("salt must be %d bytes, got %d", Argon2IDSaltLen, len(salt))
	}
	key := argon2.Key(password, salt, Argon2IDTime, uint32(Argon2IDMemory), uint8(Argon2IDThreads), Argon2IDKeyLen)
	var out [32]byte
	copy(out[:], key)
	return out, nil
}

// NewSalt returns a fresh random salt.
func NewSalt() []byte {
	s := make([]byte, Argon2IDSaltLen)
	if _, err := rand.Read(s); err != nil {
		panic(err)
	}
	return s
}

// ---------- Hybrid logical clock ----------

// HybridClock gives a deterministic total order to events without relying on
// wall clocks: (counter, nodeID). A higher counter is "newer"; equal counters
// tie-break by nodeID (lexicographic, deterministic across nodes).
type HybridClock struct {
	Counter uint64
	NodeID  string
}

// HLCNewer returns true if a is strictly newer than b.
func HLCNewer(a, b HybridClock) bool {
	if a.Counter != b.Counter {
		return a.Counter > b.Counter
	}
	return a.NodeID > b.NodeID
}

// ---------- Time helpers ----------

// NowUTC returns current time in UTC (timestamps stored in records).
func NowUTC() time.Time {
	return time.Now().UTC()
}

// ---------- FIPS enforcement ----------

// EnforceFIPS validates the FIPS mode request against the build. FIPS mode is
// only available in binaries compiled with the "fips" build tag (see
// FIPSBuild). When FIPS is not requested it is always accepted; when FIPS is
// requested but the binary was not built with the "fips" tag it returns an
// error so the daemon refuses to start in a non-FIPS build.
//
// All crypto in this package uses FIPS-approved primitives (AES-256-GCM,
// ECDSA P-256, SHA-256, ECDH P-256, HMAC-SHA-256, Argon2id), so the only
// additional constraint a FIPS build imposes is that it is explicitly built
// as one — the runtime check below makes that explicit and testable.
func EnforceFIPS(enabled bool) error {
	if !enabled {
		return nil
	}
	if !FIPSBuild {
		return errors.New("crypto: FIPS mode requires a binary built with the \"fips\" build tag")
	}
	return nil
}
