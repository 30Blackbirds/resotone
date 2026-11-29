package webhooks

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// MinKeyLen is the shortest RESONANS_WEBHOOK_KEY accepted.
const MinKeyLen = 32

// The two sealed fields. The name is bound into the ciphertext.
const (
	fieldSecret = "secret"
	fieldHeader = "header"
)

// sealVersion is the first byte of a sealed value, so the format can change
// without guessing which one a stored row is in.
const sealVersion byte = 1

// ErrSealed is a stored value that does not open: another key, another row, or
// damage. The message never says which and never holds the value.
var ErrSealed = errors.New("webhooks: stored secret cannot be opened")

// Sealer encrypts the write-only values with AES-256-GCM. The key is derived
// from the operator's RESONANS_WEBHOOK_KEY, and the tenant, target and field
// are authenticated with every value, so a sealed value copied to another row
// or another column does not open there.
type Sealer struct{ aead cipher.AEAD }

// NewSealer derives the key. A short key is refused rather than stretched.
func NewSealer(key string) (*Sealer, error) {
	if len(key) < MinKeyLen {
		return nil, fmt.Errorf("webhooks: key must be at least %d characters", MinKeyLen)
	}
	derived, err := hkdf.Key(sha256.New, []byte(key), nil, "resotone webhook secrets v1", 32)
	if err != nil {
		return nil, fmt.Errorf("webhooks: derive key: %w", err)
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, fmt.Errorf("webhooks: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webhooks: gcm: %w", err)
	}
	return &Sealer{aead: aead}, nil
}

func aad(tenant, target uuid.UUID, field string) []byte {
	return []byte(tenant.String() + "|" + target.String() + "|" + field)
}

// Seal encrypts value for one field of one target.
func (s *Sealer) Seal(tenant, target uuid.UUID, field, value string) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("webhooks: nonce: %w", err)
	}
	out := append([]byte{sealVersion}, nonce...)
	return s.aead.Seal(out, nonce, []byte(value), aad(tenant, target, field)), nil
}

// Open decrypts a value sealed for exactly this field of this target.
func (s *Sealer) Open(tenant, target uuid.UUID, field string, sealed []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(sealed) < 1+n || sealed[0] != sealVersion {
		return "", ErrSealed
	}
	plain, err := s.aead.Open(nil, sealed[1:1+n], sealed[1+n:], aad(tenant, target, field))
	if err != nil {
		return "", ErrSealed
	}
	return string(plain), nil
}
