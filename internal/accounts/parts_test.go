package accounts

import (
	"net/http/httptest"
	"net/netip"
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

func TestParseRule(t *testing.T) {
	r, err := ParseRule(" 10/15m ")
	if err != nil || r != (Rule{Limit: 10, Window: 15 * time.Minute}) || r.String() != "10/15m0s" {
		t.Fatalf("ParseRule = %+v, %v", r, err)
	}
	for _, bad := range []string{"", "10", "x/1m", "0/1m", "5/x", "5/10ms"} {
		if _, err := ParseRule(bad); err == nil {
			t.Errorf("ParseRule(%q) accepted", bad)
		}
	}
}

func TestMemoryLimiter(t *testing.T) {
	l := NewMemoryLimiter()
	r := Rule{Limit: 2, Window: time.Minute}
	now := time.Unix(1000, 0)
	key := throttleKey("account", "A@x")
	if err := l.Give(t.Context(), key, r, now); err != nil {
		t.Errorf("give on nothing = %v", err)
	}
	for i := range 2 {
		if d, _ := l.Take(t.Context(), key, r, now); d != 0 {
			t.Errorf("take %d = %v", i+1, d)
		}
	}
	// One given back makes room for one more; giving below zero does not.
	_ = l.Give(t.Context(), key, r, now)
	_ = l.Give(t.Context(), key, r, now)
	_ = l.Give(t.Context(), key, r, now)
	for i := range 2 {
		if d, _ := l.Take(t.Context(), key, r, now.Add(5*time.Second)); d != 0 {
			t.Errorf("take %d after giving back = %v", i+1, d)
		}
	}
	if d, _ := l.Take(t.Context(), key, r, now.Add(10*time.Second)); d != 50*time.Second {
		t.Errorf("take over the limit = %v, want 50s", d)
	}
	// Giving back in a window that ended changes nothing.
	_ = l.Give(t.Context(), key, r, now.Add(time.Minute))
	if d, _ := l.Take(t.Context(), throttleKey("account", "a@X"), r, now.Add(59*time.Second+900*time.Millisecond)); d != time.Second {
		t.Errorf("take over the limit = %v, want the 1s floor (keys ignore case)", d)
	}
	if d, _ := l.Take(t.Context(), key, r, now.Add(time.Minute)); d != 0 {
		t.Errorf("a new window = %v", d)
	}
}

func TestSource(t *testing.T) {
	trusted := DefaultTrustedProxies
	for _, tc := range []struct {
		remote, xff, want string
	}{
		{"203.0.113.7:5555", "", "203.0.113.7"},
		{"203.0.113.7:5555", "198.51.100.1", "203.0.113.7"},                // an untrusted peer's header is ignored
		{"10.0.0.2:80", "198.51.100.1", "198.51.100.1"},                    // the proxy names the client
		{"10.0.0.2:80", "6.6.6.6, 198.51.100.1", "198.51.100.1"},           // a client's own header is skipped
		{"127.0.0.1:1", "6.6.6.6, 198.51.100.1, 10.0.0.9", "198.51.100.1"}, // two trusted hops
		{"10.0.0.2:80", "garbage", "10.0.0.2"},
		{"[::1]:80", "2001:db8::1", "2001:db8::1"},
		{"not-an-address", "", "not-an-address"},
		{"192.0.2.1", "", "192.0.2.1"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = tc.remote
		if tc.xff != "" {
			r.Header.Set("X-Forwarded-For", tc.xff)
		}
		if got := Source(r, trusted); got != tc.want {
			t.Errorf("Source(%s, %q) = %s, want %s", tc.remote, tc.xff, got, tc.want)
		}
	}
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "10.0.0.2:80"
	r.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := Source(r, []netip.Prefix{}); got != "10.0.0.2" {
		t.Errorf("with no trusted proxies = %s", got)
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
