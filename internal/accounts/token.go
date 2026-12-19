package accounts

import (
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/secret"
)

// SessionPrefix starts every session token, the way the API key prefix starts
// every key: it tells the auth middleware what it holds without a lookup.
const SessionPrefix = auth.SessionPrefix

// newToken is a link token and its hash.
func newToken() (string, []byte) { return secret.New() }

// newSessionToken is a token with the SessionPrefix, and its hash.
func newSessionToken() (string, []byte) {
	raw, _ := secret.New()
	raw = SessionPrefix + raw
	return raw, secret.Hash(raw)
}

// HashToken is the SHA-256 of a token: what the database keeps.
func HashToken(raw string) []byte { return secret.Hash(raw) }

// wellFormed reports whether raw could be a link token.
func wellFormed(raw string) bool { return secret.WellFormed(raw) }
