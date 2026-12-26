package accounts

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// This file is the arithmetic of the second sign-in step (US-R016): codes from
// an app by RFC 6238, and recovery codes. It keeps nothing; appstep.go does.

// The code's shape is the one every authenticator app reads: SHA-1, six digits,
// a new one every 30 seconds. One step of clock drift is allowed each way.
const (
	codeDigits = 6
	codePeriod = 30
	codeDrift  = 1
)

// qrSize is the width of the QR code's picture in pixels.
const qrSize = 264

// newAppSecret is a fresh 160-bit secret in base32, as an app reads it.
func newAppSecret() string {
	var b [20]byte
	_, _ = rand.Read(b[:]) // never returns an error since Go 1.24: it crashes the program instead
	return base32.StdEncoding.EncodeToString(b[:])
}

// codeStep is the 30-second step whose code is code, among the ones allowed at
// now; ok is false when it is none of them.
func codeStep(secret, code string, now time.Time) (step int64, ok bool, err error) {
	current := now.Unix() / codePeriod
	for s := current - codeDrift; s <= current+codeDrift; s++ {
		want, err := totp.GenerateCode(secret, time.Unix(s*codePeriod, 0))
		if err != nil {
			return 0, false, fmt.Errorf("accounts: app code: %w", err)
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok, nil
}

// enrolment is what an app needs to be set up: the otpauth address, and the
// same as a QR code. The picture is made here, so the secret goes nowhere else.
func enrolment(secret, installation, email string) (uri, qr string, err error) {
	if _, err := base32.StdEncoding.DecodeString(secret); err != nil {
		return "", "", fmt.Errorf("accounts: app secret: %w", err)
	}
	if email == "" {
		return "", "", errors.New("accounts: app address: no email address")
	}
	// Written here, since the library leaves an "&" in the name as it is. A
	// colon separates the two parts of the label an app shows, and apps want
	// %20 for a space.
	issuer := strings.ReplaceAll(installation, ":", " ")
	query := url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {strconv.Itoa(codePeriod)}}
	uri = (&url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + email, RawQuery: strings.ReplaceAll(query.Encode(), "+", "%20")}).String()
	key, err := otp.NewKeyFromURL(uri)
	if err != nil {
		return "", "", fmt.Errorf("accounts: app address: %w", err)
	}
	img, err := key.Image(qrSize, qrSize)
	if err != nil {
		return "", "", fmt.Errorf("accounts: QR code: %w", err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return "", "", fmt.Errorf("accounts: QR code: %w", err)
	}
	return uri, "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

// recoveryCodes is how many recovery codes a person gets.
const recoveryCodes = 10

// recoveryAlphabet is Crockford's base32 in lower case: no i, l, o or u.
const recoveryAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// recoveryLen is the number of characters in a recovery code: 80 random bits,
// far too many to find from a hash.
const recoveryLen = 16

// newRecoveryCodes are ten codes like "k3m9-x2p7-…", and the hashes to keep.
func newRecoveryCodes(person uuid.UUID) (codes []string, hashes [][]byte) {
	for range recoveryCodes {
		var b [recoveryLen]byte
		_, _ = rand.Read(b[:])
		var code strings.Builder
		for i, c := range b {
			if i > 0 && i%4 == 0 {
				code.WriteByte('-')
			}
			code.WriteByte(recoveryAlphabet[int(c)%len(recoveryAlphabet)]) // 256 is a multiple of 32: no bias
		}
		codes = append(codes, code.String())
		h, _ := recoveryHash(person, code.String())
		hashes = append(hashes, h)
	}
	return codes, hashes
}

// likeWritten undoes how people copy a recovery code: case, spaces, dashes and
// the letters that look like digits.
var likeWritten = strings.NewReplacer(" ", "", "-", "", "i", "1", "l", "1", "o", "0")

// recoveryHash is what is kept of a recovery code: its SHA-256 with the
// person's id. ok is false for what cannot be one.
func recoveryHash(person uuid.UUID, code string) (hash []byte, ok bool) {
	c := likeWritten.Replace(strings.ToLower(code))
	if len(c) != recoveryLen || strings.Trim(c, recoveryAlphabet) != "" {
		return nil, false
	}
	h := sha256.Sum256([]byte(person.String() + "|" + c))
	return h[:], true
}

// appCode is code as six digits, without the space an app may show in the
// middle; ok is false when it is not six digits.
func appCode(code string) (string, bool) {
	c := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	return c, len(c) == codeDigits && strings.Trim(c, "0123456789") == ""
}
