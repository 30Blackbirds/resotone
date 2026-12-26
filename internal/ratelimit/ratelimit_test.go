package ratelimit

import (
	"fmt"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/testfake"
)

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

func TestMemory(t *testing.T) {
	l := NewMemory(1)
	r := Rule{Limit: 2, Window: time.Minute}
	now := time.Unix(1000, 0)
	key := Key("account", "A@x")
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
	if d, _ := l.Take(t.Context(), Key("account", "a@X"), r, now.Add(59*time.Second+900*time.Millisecond)); d != time.Second {
		t.Errorf("take over the limit = %v, want the 1s floor (keys ignore case)", d)
	}
	if d, _ := l.Take(t.Context(), key, r, now.Add(time.Minute)); d != 0 {
		t.Errorf("a new window = %v", d)
	}
}

// A full counter lets no new key in until a window ends, and forgets nobody:
// what it holds never passes its size.
func TestMemoryIsBounded(t *testing.T) {
	const size = 3
	l := NewMemory(size)
	r := Rule{Limit: 1, Window: time.Minute}
	now := time.Unix(1000, 0)
	take := func(name string, now time.Time) time.Duration {
		d, _ := l.Take(t.Context(), Key("source", name), r, now)
		if len(l.m) > size {
			t.Fatalf("holds %d keys, want at most %d", len(l.m), size)
		}
		return d
	}
	for i := range size {
		if d := take(testfake.Venue(i).Name, now.Add(time.Duration(i)*time.Second)); d != 0 {
			t.Errorf("key %d = %v", i, d)
		}
	}
	for i := range 50 {
		if d := take(fmt.Sprint("new ", i), now.Add(10*time.Second)); d != time.Minute {
			t.Fatalf("a new key in a full counter = %v, want the whole window", d)
		}
	}
	if d := take(testfake.Venue(0).Name, now.Add(10*time.Second)); d != 50*time.Second {
		t.Errorf("a key it holds = %v, want its own 50s", d)
	}
	// The first window ends: one place, for one new key.
	if d := take("new", now.Add(time.Minute)); d != 0 {
		t.Errorf("a new key after a window ended = %v", d)
	}
	if d := take("newer", now.Add(time.Minute)); d != time.Minute {
		t.Errorf("a second new key = %v, want the whole window", d)
	}
	// It looks for ended windows at most once a second.
	if d := take("newer", now.Add(time.Minute+sweepEvery)); d != 0 {
		t.Errorf("a second later, with another window ended = %v", d)
	}
}

// Requests at the same time are all counted: exactly Limit of them get in.
func TestPerSourceCountsConcurrentRequests(t *testing.T) {
	const calls, limit = 200, 50
	now := time.Unix(1000, 0)
	count := PerSource(Rule{Limit: limit, Window: time.Minute}, DefaultTrustedProxies, func() time.Time { return now })
	var within atomic.Int32
	var wg sync.WaitGroup
	for range calls {
		wg.Go(func() {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = "203.0.113.7:5555"
			if count(r) == 0 {
				within.Add(1)
			}
		})
	}
	wg.Wait()
	if within.Load() != limit {
		t.Errorf("%d within the limit, want %d", within.Load(), limit)
	}
}

func TestRetryAfterRoundsUp(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Second: "1", 1001 * time.Millisecond: "2", time.Hour: "3600"} {
		if got := RetryAfter(d); got != want {
			t.Errorf("RetryAfter(%s) = %s, want %s", d, got, want)
		}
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
