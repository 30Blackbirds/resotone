package accounts

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Rule is at most Limit counted events per Window. A window starts at the
// first event and the count starts over when it ends.
type Rule struct {
	Limit  int
	Window time.Duration
}

// ParseRule reads "10/15m": a count, a slash and a Go duration.
func ParseRule(s string) (Rule, error) {
	n, d, ok := strings.Cut(strings.TrimSpace(s), "/")
	limit, err := strconv.Atoi(n)
	if !ok || err != nil || limit < 1 {
		return Rule{}, fmt.Errorf("%q is not a limit like 10/15m", s)
	}
	window, err := time.ParseDuration(d)
	if err != nil || window < time.Second {
		return Rule{}, fmt.Errorf("%q is not a limit like 10/15m", s)
	}
	return Rule{Limit: limit, Window: window}, nil
}

func (r Rule) String() string { return strconv.Itoa(r.Limit) + "/" + r.Window.String() }

// Limits are the operator's rate limits (US-R004, decision on C-2).
type Limits struct {
	// Account is wrong passwords per account address.
	Account Rule
	// Source is requests to the sign-in routes per source address.
	Source Rule
	// Mail is mails asked for per address: sign-up, resend, link, reset.
	Mail Rule
}

// DefaultLimits: 10 wrong passwords per address in 15 minutes; 100 sign-in
// requests per source address in 15 minutes; 5 mails per address an hour.
// An account is never locked for good: that would let anyone lock anyone out.
var DefaultLimits = Limits{
	Account: Rule{Limit: 10, Window: 15 * time.Minute},
	Source:  Rule{Limit: 100, Window: 15 * time.Minute},
	Mail:    Rule{Limit: 5, Window: time.Hour},
}

// Limiter counts events per key. Take counts one and says how long to wait
// when the rule is now exceeded. Give takes one back from the current window:
// a password check counts before it runs, so concurrent guesses cannot all
// slip under the limit, and a right password gives its count back.
type Limiter interface {
	Take(ctx context.Context, key []byte, r Rule, now time.Time) (time.Duration, error)
	Give(ctx context.Context, key []byte, r Rule, now time.Time) error
}

// throttleKey is what a limiter stores for a counted value: a hash, so the
// table holds no address.
func throttleKey(kind, value string) []byte {
	h := sha256.Sum256([]byte(kind + "\x00" + strings.ToLower(value)))
	return h[:]
}

// wait is how long until a window that holds count events lets one more in.
func wait(count int, start time.Time, r Rule, now time.Time) time.Duration {
	if count <= r.Limit {
		return 0
	}
	d := start.Add(r.Window).Sub(now)
	if d < time.Second {
		d = time.Second
	}
	return d
}

// MemoryLimiter is a Limiter in this process: for tests and for a server
// without a database.
type MemoryLimiter struct {
	mu sync.Mutex
	m  map[string]window
}

type window struct {
	start time.Time
	count int
}

// NewMemoryLimiter returns an empty limiter.
func NewMemoryLimiter() *MemoryLimiter { return &MemoryLimiter{m: map[string]window{}} }

func (l *MemoryLimiter) current(key []byte, r Rule, now time.Time) window {
	w, ok := l.m[string(key)]
	if !ok || !now.Before(w.start.Add(r.Window)) {
		return window{start: now}
	}
	return w
}

// Take counts one event.
func (l *MemoryLimiter) Take(_ context.Context, key []byte, r Rule, now time.Time) (time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.current(key, r, now)
	w.count++
	l.m[string(key)] = w
	return wait(w.count, w.start, r, now), nil
}

// Give takes one event back from the current window.
func (l *MemoryLimiter) Give(_ context.Context, key []byte, r Rule, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.m[string(key)]
	if !ok || !now.Before(w.start.Add(r.Window)) || w.count == 0 {
		return nil
	}
	w.count--
	l.m[string(key)] = w
	return nil
}
