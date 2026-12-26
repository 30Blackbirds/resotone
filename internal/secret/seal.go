package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// MinKeyLen is the shortest key an operator may set for sealed values.
const MinKeyLen = 32

// sealVersion is the first byte of a sealed value, so the format can change
// without guessing which one a stored row is in.
const sealVersion byte = 1

// ErrSealed is a stored value that does not open: another key, another row, or
// damage. The message never says which and never holds the value.
var ErrSealed = errors.New("secret: stored value cannot be opened")

// Sealer encrypts values the server must be able to read again, with
// AES-256-GCM. What a value belongs to is authenticated with it (the context
// of Seal and Open), so a sealed value copied to another row does not open.
type Sealer struct{ aead cipher.AEAD }

// NewSealer derives the encryption key from the operator's key for one
// purpose: values sealed for another purpose do not open, even under the same
// key. A short key is refused rather than stretched.
func NewSealer(key, purpose string) (*Sealer, error) {
	if len(key) < MinKeyLen {
		return nil, fmt.Errorf("secret: key must be at least %d characters", MinKeyLen)
	}
	derived, err := hkdf.Key(sha256.New, []byte(key), nil, purpose, 32)
	if err != nil {
		return nil, fmt.Errorf("secret: derive key: %w", err)
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, fmt.Errorf("secret: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secret: gcm: %w", err)
	}
	return &Sealer{aead: aead}, nil
}

// Seal encrypts value for context.
func (s *Sealer) Seal(context, value string) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	_, _ = rand.Read(nonce) // never returns an error since Go 1.24: it crashes the program instead
	out := append([]byte{sealVersion}, nonce...)
	return s.aead.Seal(out, nonce, []byte(value), []byte(context))
}

// Open decrypts a value sealed for exactly this context.
func (s *Sealer) Open(context string, sealed []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(sealed) < 1+n || sealed[0] != sealVersion {
		return "", ErrSealed
	}
	plain, err := s.aead.Open(nil, sealed[1:1+n], sealed[1+n:], []byte(context))
	if err != nil {
		return "", ErrSealed
	}
	return string(plain), nil
}
