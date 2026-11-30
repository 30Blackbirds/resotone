package imagevariant

import (
	"context"
	"errors"
)

// ErrBusy is returned when every worker is busy and the queue is full.
var ErrBusy = errors.New("image transforms are at capacity")

// Limiter bounds how many transforms run at once and how many may wait.
//
// A transform holds tens to hundreds of megabytes and a full core for up to
// seconds, on a route that needs no login. Without a bound, the number of
// concurrent requests decides the memory of the process. With one, the worst
// case is workers × (one decode + one encode), whatever arrives.
//
// The queue is bounded too: an unbounded queue only moves the pile-up from
// memory in use to goroutines waiting, and makes every caller wait behind work
// that nobody is listening for any more.
type Limiter struct {
	workers chan struct{}
	admit   chan struct{}
}

// NewLimiter allows workers transforms at once and queue more to wait.
func NewLimiter(workers, queue int) *Limiter {
	workers, queue = max(1, workers), max(0, queue)
	return &Limiter{
		workers: make(chan struct{}, workers),
		admit:   make(chan struct{}, workers+queue),
	}
}

// Acquire waits for a worker. It returns ErrBusy at once when the queue is
// full, or the context's error if the caller gives up while waiting. The
// returned release must be called exactly once, when the work has FINISHED —
// not when the caller stops waiting for it.
func (l *Limiter) Acquire(ctx context.Context) (release func(), err error) {
	select {
	case l.admit <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	select {
	case l.workers <- struct{}{}:
		return func() { <-l.workers; <-l.admit }, nil
	case <-ctx.Done():
		<-l.admit
		return nil, ctx.Err()
	}
}
