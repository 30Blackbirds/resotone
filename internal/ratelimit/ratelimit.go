// Package ratelimit counts events and says when there were too many: the rules
// operators write (10/15m), the source address an event is counted against and
// a counter in this process. Sign-in and the delivery API share it.
package ratelimit

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strconv"
	"strings"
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

// Wait is how long until a window that ends at end and holds count events lets
// one more in.
func (r Rule) Wait(count int, end, now time.Time) time.Duration {
	if count <= r.Limit {
		return 0
	}
	return max(end.Sub(now), time.Second)
}

// Key is what a counter stores for a counted value: a hash, so it holds no
// address and every key has the same size.
func Key(kind, value string) []byte {
	h := sha256.Sum256([]byte(kind + "\x00" + strings.ToLower(value)))
	return h[:]
}

// RetryAfter is a wait as the Retry-After header writes it: whole seconds,
// rounded up.
func RetryAfter(d time.Duration) string { return strconv.Itoa(int(math.Ceil(d.Seconds()))) }
