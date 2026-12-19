// Package secret makes the random tokens Resotone hands out in links and
// sessions, and the hash it keeps of them instead.
//
// A token is 32 random bytes as URL-safe base64 (43 characters). The database
// stores only its SHA-256, so a copy of the database holds no usable link.
package secret

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// Len is the length of a token without a prefix.
const Len = 43

// New is a fresh token and its hash.
func New() (string, []byte) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	raw := base64.RawURLEncoding.EncodeToString(b[:])
	return raw, Hash(raw)
}

// Hash is the SHA-256 of a token, as stored.
func Hash(raw string) []byte {
	h := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return h[:]
}

// WellFormed reports whether raw could be a token at all, so a request with
// garbage is refused before any lookup.
func WellFormed(raw string) bool {
	if len(raw) != Len {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(raw)
	return err == nil
}
