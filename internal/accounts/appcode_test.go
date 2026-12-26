package accounts

import (
	"bytes"
	"encoding/base32"
	"encoding/base64"
	"image/png"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// US-R016 AC-1: RFC 6238 appendix B, the SHA-1 rows. The RFC prints eight
// digits; six digits are the last six of them.
func TestCodesFollowTheRFC(t *testing.T) {
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	for at, want := range map[int64]string{
		59: "94287082", 1111111109: "07081804", 1111111111: "14050471",
		1234567890: "89005924", 2000000000: "69279037", 20000000000: "65353130",
	} {
		step, ok, err := codeStep(secret, want[2:], time.Unix(at, 0))
		if err != nil || !ok || step != at/codePeriod {
			t.Errorf("at %d: step %d, %v, %v; want step %d", at, step, ok, err, at/codePeriod)
		}
	}
}

// One step of drift each way, and no more.
func TestACodeWorksOneStepEarlyAndLate(t *testing.T) {
	secret := newAppSecret()
	now := time.Unix(1_800_000_015, 0)
	for steps, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		_, ok, err := codeStep(secret, codeAt(t, secret, now.Add(time.Duration(steps*codePeriod)*time.Second)), now)
		if err != nil || ok != want {
			t.Errorf("a code %d steps away = %v, %v; want %v", steps, ok, err, want)
		}
	}
	if _, _, err := codeStep("not base32!", "123456", now); err == nil {
		t.Error("a broken secret gave no error")
	}
}

// The app shows the installation and the address, and the picture is of the
// same address as the text.
func TestEnrolment(t *testing.T) {
	secret := newAppSecret()
	if raw, err := base32.StdEncoding.DecodeString(secret); err != nil || len(raw) != 20 || newAppSecret() == secret {
		t.Fatalf("secret of %d bytes, %v", len(raw), err)
	}
	uri, qr, err := enrolment(secret, "The: Studio & Co", majaPerson.Email)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/The  Studio & Co:"+majaPerson.Email ||
		q.Get("issuer") != "The  Studio & Co" || q.Get("secret") != secret || q.Get("algorithm") != "SHA1" || q.Get("digits") != "6" || q.Get("period") != "30" {
		t.Errorf("uri = %s", uri)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(qr, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(raw)); err != nil || img.Bounds().Dx() != qrSize {
		t.Errorf("picture: %v", err)
	}
	for name, bad := range map[string][3]string{
		"secret": {"!", "Studio", majaPerson.Email}, "no address": {secret, "Studio", ""}, "too long": {secret, strings.Repeat("x", 4000), majaPerson.Email},
	} {
		if _, _, err := enrolment(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// US-R016 AC-2: ten different codes, stored as hashes that belong to one person.
func TestRecoveryCodes(t *testing.T) {
	me := uuid.New()
	codes, hashes := newRecoveryCodes(me)
	seen := map[string]bool{}
	for i, c := range codes {
		seen[c] = true
		if len(c) != recoveryLen+3 || bytes.Contains(hashes[i], []byte(c)) {
			t.Errorf("code %q", c)
		}
		// People copy them by hand.
		for _, typed := range []string{c, strings.ToUpper(c), " " + strings.ReplaceAll(c, "-", " ") + " ", strings.NewReplacer("1", "l", "0", "O").Replace(c)} {
			if h, ok := recoveryHash(me, typed); !ok || !bytes.Equal(h, hashes[i]) {
				t.Errorf("%q typed as %q is another code", c, typed)
			}
		}
		if h, _ := recoveryHash(uuid.New(), c); bytes.Equal(h, hashes[i]) {
			t.Error("the hash is the same for another person")
		}
	}
	if len(seen) != 10 || len(hashes) != 10 {
		t.Errorf("%d codes, %d hashes", len(seen), len(hashes))
	}
	for _, bad := range []string{"", "123456", codes[0] + "0", strings.Replace(codes[0], codes[0][:1], "u", 1), strings.Replace(codes[0], codes[0][:1], "é", 1)} {
		if _, ok := recoveryHash(me, bad); ok {
			t.Errorf("%q passes for a recovery code", bad)
		}
	}
}

func TestAppCodeInput(t *testing.T) {
	for in, want := range map[string]bool{"123456": true, " 123 456 ": true, "12345": false, "1234567": false, "12345a": false, "": false, "１２３４５６": false} {
		if _, ok := appCode(in); ok != want {
			t.Errorf("%q = %v, want %v", in, ok, want)
		}
	}
}
