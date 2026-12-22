package content

import (
	"context"
	"log/slog"
	"time"

	"github.com/30blackbirds/resotone/internal/observability"
)

// ScheduleInterval is how often the runner looks for due schedules: a page
// goes live at most this long after its time (US-R133).
const ScheduleInterval = 30 * time.Second

// RunSchedules publishes due schedules every interval until ctx is done. It
// runs in every Resotone process; the store makes sure each schedule runs
// once. A failed pass is logged and tried again at the next tick.
func RunSchedules(ctx context.Context, ed Editorial, check ScheduleCheck, interval time.Duration, log *slog.Logger) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		run, err := ed.RunDueSchedules(ctx, time.Now(), check)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("document.schedule_failed", "err", err)
		case run.Published > 0 || run.Failed > 0:
			observability.DocumentsPublished(ctx, "schedule", run.Published)
			log.Info("document.schedule_ran", "published", run.Published, "failed", run.Failed)
		}
	}
}
