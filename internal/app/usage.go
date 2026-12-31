package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/observability"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/retention"
	"github.com/30blackbirds/resotone/internal/settings"
)

// projectUsage is what counts, measures and keeps the usage of projects
// (US-R347).
type projectUsage struct {
	store   activity.UsageStore
	counter *activity.UsageCounter
	// sweeper is nil without a database: what is stored today is always known.
	sweeper *retention.Usage
}

func newUsage(pool *pgxpool.Pool, catalog *orgs.Store, conf settings.Store, files *media.Service, logger *slog.Logger) projectUsage {
	zone := func(ctx context.Context, project uuid.UUID) (*time.Location, error) {
		return settings.Zone(ctx, conf, project)
	}
	var store activity.UsageStore = activity.NewMemoryUsage()
	if pool != nil {
		store = activity.NewPostgresUsage(pool)
	}
	u := projectUsage{store: store, counter: &activity.UsageCounter{Store: store, Zone: zone, Log: logger}}
	if catalog != nil {
		u.sweeper = &retention.Usage{Catalog: catalog, Log: logger, Measure: func(ctx context.Context, project uuid.UUID) error {
			in, err := zone(ctx, project)
			if err != nil {
				return err
			}
			_, stored, err := files.Stored(ctx, project)
			if err != nil {
				return err
			}
			return store.Measure(ctx, project, activity.DayOf(time.Now(), in), stored)
		}}
	}
	return u
}

// run counts and measures until stop, which returns when what was counted is
// written. Call it after the last request was answered.
func (u projectUsage) run(ctx context.Context) (stop func()) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	counted, measured := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(counted)
		u.counter.Run(ctx)
	}()
	go func() {
		defer close(measured)
		if u.sweeper != nil {
			u.sweeper.Run(ctx, retention.Interval)
		}
	}()
	return func() {
		cancel()
		<-counted
		<-measured
	}
}

// delivered counts a delivery call that was answered.
func (u projectUsage) delivered(project uuid.UUID, sent int64) {
	u.counter.Count(project, activity.Tally{Requests: 1, Sent: sent})
}

// files counts the bytes of the files that next, the public file route, sends.
func (u projectUsage) files(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, sent := observability.Sent(next, w, r)
		if project := media.KeyProject(r.PathValue("key")); status/100 == 2 && sent > 0 && project != uuid.Nil {
			u.counter.Count(project, activity.Tally{Sent: sent})
		}
	})
}
