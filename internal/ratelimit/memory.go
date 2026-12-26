package ratelimit

import (
	"context"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// Memory counts events per key in this process, for at most max keys at once.
//
// When it is full, windows that ended make room first. If none did, a new key
// is over its limit from the start. The alternative, forgetting a key to admit
// another, would let whoever brings enough keys start their own count over.
type Memory struct {
	mu    sync.Mutex
	max   int
	m     map[string]window
	swept time.Time
}

type window struct {
	end   time.Time
	count int
}

// sweepEvery bounds what a full counter costs: it looks through its keys at
// most this often.
const sweepEvery = time.Second

// NewMemory returns an empty counter that holds at most max keys.
func NewMemory(max int) *Memory { return &Memory{max: max, m: map[string]window{}} }

// Take counts one event against key and says how long to wait when the rule is
// now exceeded. The error is always nil.
func (l *Memory) Take(_ context.Context, key []byte, r Rule, now time.Time) (time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.m[string(key)]
	if !ok && !l.room(now) {
		return r.Window, nil
	}
	if !ok || !now.Before(w.end) {
		w = window{end: now.Add(r.Window)}
	}
	w.count++
	l.m[string(key)] = w
	return r.Wait(w.count, w.end, now), nil
}

// room reports whether one more key fits.
func (l *Memory) room(now time.Time) bool {
	if len(l.m) >= l.max && now.Sub(l.swept) >= sweepEvery {
		l.swept = now
		for k, w := range l.m {
			if !now.Before(w.end) {
				delete(l.m, k)
			}
		}
	}
	return len(l.m) < l.max
}

// Give takes one event back from the current window. The error is always nil.
func (l *Memory) Give(_ context.Context, key []byte, _ Rule, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.m[string(key)]
	if !ok || !now.Before(w.end) || w.count == 0 {
		return nil
	}
	w.count--
	l.m[string(key)] = w
	return nil
}

// MaxSources is how many source addresses PerSource keeps count of at once:
// about 2 MB when full.
const MaxSources = 10_000

// PerSource returns a function that counts one event against a request's
// source address and says how long that source should wait, 0 while it is
// within the rule. The count is this process's own.
func PerSource(r Rule, trusted []netip.Prefix, now func() time.Time) func(*http.Request) time.Duration {
	l := NewMemory(MaxSources)
	return func(req *http.Request) time.Duration {
		wait, _ := l.Take(req.Context(), Key("source", Source(req, trusted)), r, now())
		return wait
	}
}
