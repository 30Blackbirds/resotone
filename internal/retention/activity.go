package retention

import (
	"context"
	"log/slog"
	"time"
)

// ActivityBatch is how many entries one transaction removes, so that a large
// clean-up never holds its locks for long.
const ActivityBatch = 1000

// Entries removes old entries of Activity. activity.Store implements it.
type Entries interface {
	DeleteBefore(ctx context.Context, before time.Time, limit int) (int, error)
}

// Activity removes the entries of Activity that are older than Period, in every
// project and organisation (US-R341). It is separate from the Sweeper: an
// installation that keeps its bin for ever still removes old entries.
type Activity struct {
	Entries Entries
	// Period is how long an entry is kept. 0 or less keeps it.
	Period time.Duration
	Log    *slog.Logger
	Now    func() time.Time
}

// Sweep removes what is older than Period, batch by batch, and returns how many
// entries went.
func (a *Activity) Sweep(ctx context.Context) (int, error) {
	if a.Period <= 0 {
		return 0, nil
	}
	before, total := cutoff(a.Now, a.Period), 0
	for {
		n, err := a.Entries.DeleteBefore(ctx, before, ActivityBatch)
		total += n
		if err != nil || n < ActivityBatch {
			return total, err
		}
	}
}

// Run sweeps every interval until ctx ends. A sweep that fails is logged and
// tried again at the next tick.
func (a *Activity) Run(ctx context.Context, interval time.Duration) {
	every(ctx, interval, func() {
		n, err := a.Sweep(ctx)
		if err != nil && ctx.Err() == nil {
			logger(a.Log).ErrorContext(ctx, "activity_expire_failed", "count", n, "err", err)
		} else if n > 0 {
			logger(a.Log).InfoContext(ctx, "activity_expired", "count", n)
		}
	})
}
