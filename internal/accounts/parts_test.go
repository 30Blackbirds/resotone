package accounts

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordHash(t *testing.T) {
	h := HashPassword(goodPassword)
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash = %q", h)
	}
	if HashPassword(goodPassword) == h {
		t.Error("two hashes of one password are equal: no salt")
	}
	if ok, err := CheckPassword(h, goodPassword); !ok || err != nil {
		t.Errorf("right password = %v, %v", ok, err)
	}
	if ok, err := CheckPassword(h, goodPassword+"!"); ok || err != nil {
		t.Errorf("wrong password = %v, %v", ok, err)
	}
	parts := strings.Split(h, "$")
	for name, bad := range map[string]string{
		"empty":       "",
		"bcrypt":      "$2a$10$abcdefghijklmnopqrstuv",
		"version":     strings.Replace(h, "v=19", "v=16", 1),
		"version nan": strings.Replace(h, "v=19", "v=x", 1),
		"params":      strings.Replace(h, "m=19456,t=2,p=1", "m=x", 1),
		"salt":        strings.Join([]string{"", parts[1], parts[2], parts[3], "!!", parts[5]}, "$"),
		"key":         strings.Join([]string{"", parts[1], parts[2], parts[3], parts[4], "!!"}, "$"),
		"short key":   strings.Join([]string{"", parts[1], parts[2], parts[3], parts[4], "AAAA"}, "$"),
	} {
		if ok, err := CheckPassword(bad, goodPassword); ok || err == nil {
			t.Errorf("%s: CheckPassword = %v, %v; want an error", name, ok, err)
		}
	}
	// Twelve characters, not twelve bytes.
	if err := passwordRule("æøåæøåæøåæøå"); err != nil {
		t.Errorf("12 characters refused: %v", err)
	}
}

func TestSmallParts(t *testing.T) {
	if d := time.Since(SystemClock{}.Now()); d < 0 || d > time.Minute {
		t.Errorf("SystemClock = %v off", d)
	}
	if ErrCredentials.Error() != "wrong email or password" {
		t.Errorf("Error() = %q", ErrCredentials.Error())
	}
	for p, want := range map[Purpose]time.Duration{PurposeSignIn: 15 * time.Minute, PurposeReset: time.Hour, PurposeConfirm: 24 * time.Hour, PurposeEmailChange: 24 * time.Hour} {
		if p.Lifetime() != want {
			t.Errorf("%s lifetime = %v", p, p.Lifetime())
		}
	}
}
