package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	// MinPasswordLen is the shortest password that can be chosen (US-R001).
	// The other half of the rule is that it is not a well-known one.
	MinPasswordLen = 12
	// MaxPasswordLen bounds what is hashed, in bytes.
	MaxPasswordLen = 1024
)

// argonParams are the argon2id settings. These are OWASP's recommendation
// (19 MiB, 2 passes, 1 lane); a hash records its own, so raising them later
// keeps every stored hash checkable.
type argonParams struct {
	memory  uint32 // KiB
	time    uint32
	threads uint8
	keyLen  uint32
	saltLen int
}

var defaultParams = argonParams{memory: 19 * 1024, time: 2, threads: 1, keyLen: 32, saltLen: 16}

// passwordRule says why a password cannot be chosen, or nil. Every way to set
// one asks it: signing up, an invitation, a confirmation or reset link and My
// account. Signing in does not, so a password chosen earlier keeps working.
func passwordRule(pw string) error {
	switch {
	case utf8.RuneCountInString(pw) < MinPasswordLen:
		return fieldError("password", "at least %d characters", MinPasswordLen)
	case len(pw) > MaxPasswordLen:
		return fieldError("password", "at most %d bytes", MaxPasswordLen)
	case commonPassword(pw):
		e := refusal(http.StatusBadRequest, "password_common", "this password is well known and easy to guess; choose another one")
		e.Field = "password"
		return e
	}
	return nil
}

// HashPassword is pw's argon2id hash in the PHC string format.
func HashPassword(pw string) string {
	p := defaultParams
	salt := make([]byte, p.saltLen)
	_, _ = rand.Read(salt) // never returns an error since Go 1.24: it crashes the program instead
	key := argon2.IDKey([]byte(pw), salt, p.time, p.memory, p.threads, p.keyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads,
		enc.EncodeToString(salt), enc.EncodeToString(key))
}

var errBadHash = errors.New("accounts: not an argon2id hash")

// CheckPassword reports whether pw matches encoded. The comparison takes the
// same time whatever the bytes are.
func CheckPassword(encoded, pw string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var p argonParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return false, errBadHash
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil || len(want) != int(defaultParams.keyLen) {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(pw), salt, p.time, p.memory, p.threads, defaultParams.keyLen)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash is checked against when no account can sign in with a password, so
// a sign-in for such an address takes as long as one for a known address. It is
// of a random password nobody has.
var dummyHash = HashPassword(rand.Text())
