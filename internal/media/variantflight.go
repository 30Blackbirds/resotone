package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// A flight is one transform that any number of requests for the same variant
// wait on. Without it, a page that asks for one new variant from many visitors
// at once runs the transform once per visitor, each in its own worker.
type flight struct {
	started chan struct{} // closed once the transform holds its workers
	done    chan struct{} // closed once body and err are set
	body    []byte
	err     error

	// waiters is guarded by variantConfig.mu. When the last waiter leaves
	// before the transform has started, cancelWait gives its queue place
	// back, as a lone request leaving did before flights existed.
	waiters    int
	cancelWait context.CancelFunc
}

// produce returns the variant id, computing it at most once however many
// requests ask for it at the same time. load reads the source; it is only
// called by the request that starts the flight.
func (c *variantConfig) produce(ctx context.Context, id string, load func() ([]byte, error), mime string, p imagevariant.Params, out imagevariant.Format) ([]byte, error) {
	c.mu.Lock()
	f := c.flights[id]
	if f == nil {
		c.mu.Unlock()
		data, err := load()
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		if f = c.flights[id]; f == nil {
			waitCtx, cancel := context.WithTimeout(context.Background(), c.wait)
			f = &flight{started: make(chan struct{}), done: make(chan struct{}), cancelWait: cancel}
			c.flights[id] = f
			go c.fly(waitCtx, id, f, data, mime, p, out)
		}
	}
	f.waiters++
	c.mu.Unlock()
	defer c.leave(id, f)

	select {
	case <-f.started:
	case <-f.done:
		return f.body, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	timer := time.NewTimer(c.deadline)
	defer timer.Stop()
	select {
	case <-f.done:
		return f.body, f.err
	case <-timer.C:
		return nil, errDeadline
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *variantConfig) leave(id string, f *flight) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f.waiters--
	if f.waiters > 0 {
		return
	}
	select {
	case <-f.started:
		// Running: it finishes and fills the cache whether or not anyone
		// still waits, and keeps its workers until then.
	default:
		// Nobody wants it and it holds no worker yet: give the queue place
		// back, and let a later request start afresh rather than join a
		// flight that is about to fail with context.Canceled.
		f.cancelWait()
		if c.flights[id] == f {
			delete(c.flights, id)
		}
	}
}

// fly takes the workers, transforms, stores the result, and gives the workers
// back when the transform has finished — which can be after every request
// has stopped waiting for it.
func (c *variantConfig) fly(waitCtx context.Context, id string, f *flight, data []byte, mime string, p imagevariant.Params, out imagevariant.Format) {
	defer func() {
		c.mu.Lock()
		if c.flights[id] == f {
			delete(c.flights, id)
		}
		c.mu.Unlock()
		f.cancelWait()
		close(f.done)
	}()
	release, err := c.acquire(waitCtx, out)
	if err != nil {
		f.err = err
		return
	}
	defer release()
	close(f.started)

	body, err := c.transformSafely(data, mime, p, out)
	if err == nil && c.cache != nil {
		c.cache.put(id, body)
	}
	f.body, f.err = body, err
}

// acquire takes the AVIF gate first when the output is AVIF, then a general
// worker: one fixed order, so two flights can never each hold the slot the
// other waits for.
func (c *variantConfig) acquire(ctx context.Context, out imagevariant.Format) (func(), error) {
	gates := []*imagevariant.Limiter{c.limiter}
	if out == imagevariant.FormatAVIF {
		gates = []*imagevariant.Limiter{c.avif, c.limiter}
	}
	var held []func()
	release := func() {
		for i := len(held) - 1; i >= 0; i-- {
			held[i]()
		}
	}
	for _, g := range gates {
		r, err := g.Acquire(ctx)
		if err != nil {
			release()
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, imagevariant.ErrBusy
			}
			return nil, err
		}
		held = append(held, r)
	}
	return release, nil
}

// transformSafely turns a panic inside a decoder fed with hostile bytes into
// an error: it must cost one request, not the process.
func (c *variantConfig) transformSafely(data []byte, mime string, p imagevariant.Params, out imagevariant.Format) (body []byte, err error) {
	defer func() {
		if v := recover(); v != nil {
			body, err = nil, fmt.Errorf("image transform panicked: %v", v)
		}
	}()
	return c.transform(data, mime, p, out)
}
