package webhooks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Policy is how the dispatcher delivers. The zero value of a field means its
// default.
type Policy struct {
	// Interval is how often the queue is asked for due work.
	Interval time.Duration
	// Concurrency bounds the requests in flight at once.
	Concurrency int
	// Batch is how many deliveries of one tenant are claimed per pass.
	Batch int
	// MaxAttempts is how many times one delivery is tried before it fails for
	// good.
	MaxAttempts int
	// BaseBackoff is the wait after the first failed attempt; it doubles after
	// each further one, up to MaxBackoff, give or take a fifth.
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
	// Lease is how long a claimed delivery is held before it becomes due again
	// by itself. It must be longer than the sender's timeout.
	Lease time.Duration
	// Retention is how long an event and its log rows are kept.
	Retention time.Duration
}

// DefaultPolicy is what a server runs with: 8 attempts over about half an
// hour of waiting (15s, 30s, 1m, 2m, 4m, 8m, 15m).
func DefaultPolicy() Policy {
	return Policy{
		Interval: time.Second, Concurrency: 4, Batch: 20, MaxAttempts: 8,
		BaseBackoff: 15 * time.Second, MaxBackoff: 15 * time.Minute,
		Lease: 2 * time.Minute, Retention: 30 * 24 * time.Hour,
	}
}

func (p Policy) withDefaults() Policy {
	d := DefaultPolicy()
	if p.Interval <= 0 {
		p.Interval = d.Interval
	}
	if p.Concurrency <= 0 {
		p.Concurrency = d.Concurrency
	}
	if p.Batch <= 0 {
		p.Batch = d.Batch
	}
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = d.MaxAttempts
	}
	if p.BaseBackoff <= 0 {
		p.BaseBackoff = d.BaseBackoff
	}
	if p.MaxBackoff <= 0 {
		p.MaxBackoff = d.MaxBackoff
	}
	if p.Lease <= 0 {
		p.Lease = d.Lease
	}
	if p.Retention <= 0 {
		p.Retention = d.Retention
	}
	return p
}

// Backoff is the wait after failed attempt number attempt (1 = the first),
// before jitter.
func (p Policy) Backoff(attempt int) time.Duration {
	d := p.BaseBackoff
	for i := 1; i < attempt && d < p.MaxBackoff; i++ {
		d *= 2
	}
	return min(d, p.MaxBackoff)
}

// maxTenantsPerPass bounds one pass; the rest is due again at the next.
const maxTenantsPerPass = 100

// purgeEvery is how often old events are removed.
const purgeEvery = time.Hour

// Dispatcher delivers the queue's pending deliveries, at least once each.
//
// At least once, not exactly once: a delivery is leased before the request and
// its outcome recorded after, so a process that dies in between sends it again
// when the lease runs out. Receivers get the delivery id as Idempotency-Key.
// Deliveries are independent: there is no ordering, between targets or within
// one.
type Dispatcher struct {
	queue   Queue
	secrets *Service
	sender  Sender
	policy  Policy
	log     *slog.Logger
	now     func() time.Time
	jitter  func() float64 // in [0,1)
}

// NewDispatcher wires a dispatcher. secrets opens the targets' stored values.
func NewDispatcher(queue Queue, secrets *Service, sender Sender, policy Policy, logger *slog.Logger) *Dispatcher {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Dispatcher{
		queue: queue, secrets: secrets, sender: sender, policy: policy.withDefaults(),
		log: logger, now: time.Now, jitter: rand.Float64,
	}
}

// Run delivers until ctx is canceled, then waits for the requests in flight.
func (d *Dispatcher) Run(ctx context.Context) {
	tick := time.NewTicker(d.policy.Interval)
	defer tick.Stop()
	lastPurge := d.now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if _, err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
			d.log.Error("webhook_dispatch_failed", "err", err)
		}
		if d.now().Sub(lastPurge) >= purgeEvery {
			lastPurge = d.now()
			if n, err := d.queue.Purge(ctx, d.now().Add(-d.policy.Retention)); err != nil {
				d.log.Error("webhook_purge_failed", "err", err)
			} else if n > 0 {
				d.log.Info("webhook_events_purged", "events", n)
			}
		}
	}
}

// RunOnce makes one pass over the due deliveries and returns how many it
// attempted. It returns when every request it started has an outcome.
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	tenants, err := d.queue.DueTenants(ctx, maxTenantsPerPass)
	if err != nil {
		return 0, err
	}
	var (
		wg    sync.WaitGroup
		slots = make(chan struct{}, d.policy.Concurrency)
		total int
		first error
	)
	for _, tenant := range tenants {
		jobs, err := d.queue.Claim(ctx, tenant, d.policy.Batch, d.policy.Lease)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		total += len(jobs)
		for _, job := range jobs {
			slots <- struct{}{}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-slots }()
				d.deliver(ctx, tenant, job)
			}()
		}
	}
	wg.Wait()
	return total, first
}

// deliver makes one attempt and records its outcome.
func (d *Dispatcher) deliver(ctx context.Context, tenant uuid.UUID, job Job) {
	start := d.now()
	status, err := d.attempt(ctx, job)
	res := Result{Duration: d.now().Sub(start)}
	if status != 0 {
		res.Status = &status
	}
	switch {
	case err == nil && status >= 200 && status < 300:
		res.State = StateSucceeded
	default:
		if err != nil {
			res.Error = strings.ReplaceAll(describeError(err), job.Target.URL, "[url]")
		} else {
			res.Error = fmt.Sprintf("http %d", status)
		}
		res.NotSent = errors.Is(err, errTargetDisabled)
		// Out of attempts, a failure no later attempt can change, or a build
		// somebody started and is watching: they start it again themselves.
		if job.Attempt >= d.policy.MaxAttempts || res.NotSent || job.Event.Type == EventRun {
			res.State = StateFailed
		} else {
			res.State = StatePending
			wait := d.policy.Backoff(job.Attempt)
			// 80% to 120% of the wait, so targets that failed together do not
			// all come back in the same second.
			wait = time.Duration(float64(wait) * (0.8 + 0.4*d.jitter()))
			res.NextAttempt = d.now().Add(wait)
		}
	}
	// The outcome is recorded even when ctx was canceled mid-request: without
	// it the delivery would look untried and be sent again after the lease.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := d.queue.Finish(fctx, tenant, job.DeliveryID, res); err != nil {
		d.log.Error("webhook_finish_failed", "delivery", job.DeliveryID.String(), "err", err)
		return
	}
	// Ids and the outcome only: a target's URL can carry a token.
	d.log.Info("webhook_delivery", "tenant", tenant.String(), "delivery", job.DeliveryID.String(),
		"webhook", job.Target.ID.String(), "event", job.Event.Type, "attempt", job.Attempt,
		"state", res.State, "status", status, "ms", res.Duration.Milliseconds())
}

// attempt sends job once. A delivery whose target was disabled after the event
// is not sent.
func (d *Dispatcher) attempt(ctx context.Context, job Job) (int, error) {
	if !job.Target.Enabled && job.Event.Type != EventTest {
		return 0, errTargetDisabled
	}
	secret, err := d.secrets.Secret(job.Target)
	if err != nil {
		return 0, err
	}
	header, err := d.secrets.HeaderValue(job.Target)
	if err != nil {
		return 0, err
	}
	req, err := BuildRequest(ctx, job, secret, header, d.now())
	if err != nil {
		return 0, err
	}
	return d.sender.Send(req)
}

var errTargetDisabled = errors.New("the webhook was disabled before this was sent")
