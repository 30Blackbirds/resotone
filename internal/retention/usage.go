package retention

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Usage writes down, for every live project, how much it stores now, and lets
// the measuring remove the days that are too old (US-R347). So a day on which
// nobody called has a row too.
type Usage struct {
	Catalog Catalog
	Measure func(ctx context.Context, project uuid.UUID) error
	Log     *slog.Logger
	Now     func() time.Time
}

// Sweep measures every live project. One that fails does not stop the others.
func (u *Usage) Sweep(ctx context.Context) error {
	found, err := u.Catalog.OperatorExpired(ctx, cutoff(u.Now, 0))
	if err != nil {
		return err
	}
	var errs []error
	for _, project := range found.Live {
		errs = append(errs, u.Measure(ctx, project))
	}
	return errors.Join(errs...)
}

// Run sweeps at once, so that a server that is often started anew measures too,
// and then every interval until ctx ends.
func (u *Usage) Run(ctx context.Context, interval time.Duration) {
	sweep := func() {
		if err := u.Sweep(ctx); err != nil && ctx.Err() == nil {
			logger(u.Log).ErrorContext(ctx, "usage_measure_failed", "err", err)
		}
	}
	sweep()
	every(ctx, interval, sweep)
}
