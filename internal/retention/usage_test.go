package retention

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
)

// Every live project is measured, also after one that fails.
func TestUsageMeasuresEveryLiveProject(t *testing.T) {
	bad, good := uuid.New(), uuid.New()
	c := &fakeCatalog{exp: orgs.Expired{Projects: []uuid.UUID{uuid.New()}, Live: []uuid.UUID{bad, good}}}
	var measured []uuid.UUID
	u := &Usage{Catalog: c, Log: quiet, Now: func() time.Time { return now }, Measure: func(_ context.Context, p uuid.UUID) error {
		measured = append(measured, p)
		if p == bad {
			return errDown
		}
		return nil
	}}
	if err := u.Sweep(context.Background()); !errors.Is(err, errDown) || !slices.Equal(measured, []uuid.UUID{bad, good}) {
		t.Errorf("measured %v, %v", measured, err)
	}
	c.listFail = true
	if err := u.Sweep(context.Background()); !errors.Is(err, errDown) || len(measured) != 2 {
		t.Errorf("a list that fails = %v, measured %v", err, measured)
	}
}

// It measures when the server starts, and then again and again.
func TestUsageRunMeasuresAtOnceAndUntilStopped(t *testing.T) {
	measured := make(chan struct{})
	u := &Usage{Catalog: &fakeCatalog{exp: orgs.Expired{Live: []uuid.UUID{uuid.New()}}}, Log: quiet, Measure: func(ctx context.Context, _ uuid.UUID) error {
		select {
		case measured <- struct{}{}:
		case <-ctx.Done():
		}
		return errDown
	}}
	for _, interval := range []time.Duration{time.Hour, time.Millisecond} {
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			u.Run(ctx, interval)
		}()
		<-measured
		if interval < time.Second {
			<-measured
		}
		stop()
		<-done
	}
}
