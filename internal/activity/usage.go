package activity

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const (
	// UsageInterval is how often what was counted is written, and so the most
	// that a crash loses.
	UsageInterval = 30 * time.Second
	// usageTimeout is how long one write of everything may take; the last one,
	// at shutdown, has less.
	usageTimeout     = 20 * time.Second
	usageLastTimeout = 5 * time.Second
	// usagePart is how closely the time of a count is kept while it waits to be
	// written. The day begins at a whole quarter of an hour of UTC in every time
	// zone in use.
	usagePart = 15 * time.Minute
	// maxUsageParts is how many of them wait for one project: two days. After
	// that what is counted is added to the last one.
	maxUsageParts = 192
)

// Tally is what was counted: delivery calls that were answered, and the bytes
// this server sent.
type Tally struct{ Requests, Sent int64 }

func (t Tally) plus(o Tally) Tally { return Tally{t.Requests + o.Requests, t.Sent + o.Sent} }

// UsageCounter counts what each project uses (US-R347). Counting is two atomic
// additions: it asks nothing of the database, and no call waits for another.
// Run writes the counts down now and then. It keeps two numbers for each
// project that was served since the start, and what could not be written yet.
//
// A write whose answer is lost can have happened, and is then counted twice:
// the database was away at the very moment it committed.
type UsageCounter struct {
	Store UsageStore
	// Zone is the time zone of a project's days. It is asked when counts are
	// written, never when they are made.
	Zone func(ctx context.Context, project uuid.UUID) (*time.Location, error)
	Log  *slog.Logger
	Now  func() time.Time

	counts sync.Map // uuid.UUID -> *usageCount

	// mu is held while counts are written, which counting does not wait for.
	mu      sync.Mutex
	since   time.Time // when the counts were last taken
	waiting map[uuid.UUID][]usagePartial
}

type usageCount struct{ requests, sent atomic.Int64 }

// usagePartial is what a project used around at.
type usagePartial struct {
	at time.Time
	Tally
}

// Count adds t to what the project used.
func (c *UsageCounter) Count(project uuid.UUID, t Tally) {
	v, ok := c.counts.Load(project)
	if !ok {
		v, _ = c.counts.LoadOrStore(project, new(usageCount))
	}
	n := v.(*usageCount)
	n.requests.Add(t.Requests)
	n.sent.Add(t.Sent)
}

// Run writes the counts every UsageInterval, and a last time when ctx ends. End
// it after the last call was answered.
func (c *UsageCounter) Run(ctx context.Context) {
	c.start()
	for {
		wait := time.NewTimer(nextUsageWrite(c.now()))
		select {
		case <-ctx.Done():
			wait.Stop()
			if failed, err := c.flushWithin(context.WithoutCancel(ctx), usageLastTimeout); err != nil {
				c.Log.Error("usage_lost", "projects", failed, "err", err)
			}
			return
		case <-wait.C:
			if failed, err := c.flushWithin(ctx, usageTimeout); err != nil && ctx.Err() == nil {
				c.Log.Warn("usage_write_failed", "projects", failed, "err", err, "detail", "kept, and tried again")
			}
		}
	}
}

// nextUsageWrite is how long to wait from now: at most UsageInterval, and no
// longer than to the next quarter of an hour, so that what was counted before
// midnight is not added to what comes after it.
func nextUsageWrite(now time.Time) time.Duration {
	return min(UsageInterval, now.Truncate(usagePart).Add(usagePart).Sub(now))
}

func (c *UsageCounter) flushWithin(ctx context.Context, limit time.Duration) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return c.Flush(ctx)
}

// Flush writes what was counted. What fails is kept for the next time; it
// answers for how many projects, and the first error.
func (c *UsageCounter) Flush(ctx context.Context) (failed int, first error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.take()
	for project := range c.waiting {
		if err := c.write(ctx, project); err != nil {
			failed++
			if first == nil {
				first = err
			}
		}
	}
	return failed, first
}

func (c *UsageCounter) start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.since = c.now()
}

// take moves the counts to what waits. They were made between the last time and
// now, and get the time in the middle: the clock may be a little early or late.
func (c *UsageCounter) take() {
	now := c.now()
	if c.since.IsZero() {
		c.since = now
	}
	at := c.since.Add(now.Sub(c.since) / 2).Truncate(usagePart)
	c.since = now
	if c.waiting == nil {
		c.waiting = map[uuid.UUID][]usagePartial{}
	}
	c.counts.Range(func(k, v any) bool {
		project, n := k.(uuid.UUID), v.(*usageCount)
		t := Tally{n.requests.Swap(0), n.sent.Swap(0)}
		if t == (Tally{}) {
			return true
		}
		parts := c.waiting[project]
		if last := len(parts) - 1; last >= 0 && (parts[last].at.Equal(at) || len(parts) >= maxUsageParts) {
			parts[last].Tally = parts[last].plus(t)
		} else {
			c.waiting[project] = append(parts, usagePartial{at, t})
		}
		return true
	})
}

// write adds what waits for a project to its days, and forgets each day as it
// is written.
func (c *UsageCounter) write(ctx context.Context, project uuid.UUID) error {
	zone, err := c.Zone(ctx, project)
	if err != nil {
		return err
	}
	for parts := c.waiting[project]; len(parts) > 0; c.waiting[project] = parts {
		day, sum, n := DayOf(parts[0].at, zone), Tally{}, 0
		for n < len(parts) && DayOf(parts[n].at, zone).Equal(day) {
			sum = sum.plus(parts[n].Tally)
			n++
		}
		if err := c.Store.Add(ctx, project, day, sum); err != nil {
			return err
		}
		parts = parts[n:]
	}
	delete(c.waiting, project)
	return nil
}

func (c *UsageCounter) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

// DayOf is the date t has in zone, as midnight UTC of that date. Days of usage
// are dates of a calendar and no moments, so they are counted in UTC.
func DayOf(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
