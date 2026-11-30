package webhooks

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeSender answers from a script and records what it was asked to send.
type fakeSender struct {
	mu       sync.Mutex
	answer   func(n int, req *http.Request) (int, error)
	requests []*http.Request
	bodies   []string
}

func (f *fakeSender) Send(req *http.Request) (int, error) {
	body, _ := io.ReadAll(req.Body)
	f.mu.Lock()
	f.requests = append(f.requests, req)
	f.bodies = append(f.bodies, string(body))
	n := len(f.requests)
	f.mu.Unlock()
	return f.answer(n, req)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// rig is a dispatcher on an in-memory queue with a clock the test moves.
type rig struct {
	q      queueUnderTest
	mem    *MemoryQueue
	d      *Dispatcher
	sender *fakeSender
	clock  *clock
}

func newRig(t *testing.T, policy Policy, answer func(int, *http.Request) (int, error)) *rig {
	t.Helper()
	q := memoryQueue(t)
	mem := q.Queue.(*MemoryQueue)
	c := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	mem.now = c.now
	sender := &fakeSender{answer: answer}
	d := NewDispatcher(mem, q.svc, sender, policy, nil)
	d.now = c.now
	d.jitter = func() float64 { return 0.5 } // exactly the nominal wait
	return &rig{q: q, mem: mem, d: d, sender: sender, clock: c}
}

func (r *rig) pass(t *testing.T) int {
	t.Helper()
	n, err := r.d.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (r *rig) row(t *testing.T, tenant uuid.UUID, target Target) Delivery {
	t.Helper()
	rows, err := r.q.svc.Log(context.Background(), tenant, target.ID, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("log = %+v, %v; want one row", rows, err)
	}
	return rows[0]
}

func TestDispatcherDeliversOnce(t *testing.T) {
	r := newRig(t, Policy{}, func(int, *http.Request) (int, error) { return 204, nil })
	tenant := uuid.New()
	target := mustTarget(t, r.q.svc, tenant, func(in *Input) {
		in.Secret = ptr("signing-value-for-tests-wxyz")
		in.HeaderName, in.HeaderValue = "Authorization", ptr("header-value-for-tests-9876")
	})
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))

	if n := r.pass(t); n != 1 {
		t.Fatalf("attempted %d, want 1", n)
	}
	row := r.row(t, tenant, target)
	if row.State != StateSucceeded || row.Attempts != 1 || row.LastStatus == nil || *row.LastStatus != 204 || row.LastError != "" {
		t.Fatalf("row = %+v", row)
	}
	req := r.sender.requests[0]
	if req.Header.Get("Authorization") != "header-value-for-tests-9876" || req.Header.Get(HeaderIdempotency) != row.ID.String() {
		t.Errorf("headers = %v", req.Header)
	}
	ts, _ := strconv.ParseInt(req.Header.Get(HeaderTimestamp), 10, 64)
	if !Verify("signing-value-for-tests-wxyz", req.Header.Get(HeaderSignature), ts, []byte(r.sender.bodies[0]), r.clock.now(), time.Minute) {
		t.Error("the request does not verify with the target's secret")
	}
	// Nothing is due any more: further passes send nothing.
	r.clock.add(time.Hour)
	if n := r.pass(t); n != 0 || len(r.sender.requests) != 1 {
		t.Fatalf("a later pass attempted %d and sent %d in total; want a single request ever", n, len(r.sender.requests))
	}
}

// A failing target: retried on the documented schedule, with the same
// idempotency key, until the attempts run out.
func TestDispatcherBacksOffAndGivesUp(t *testing.T) {
	policy := Policy{MaxAttempts: 5, BaseBackoff: 10 * time.Second, MaxBackoff: 60 * time.Second}
	r := newRig(t, policy, func(int, *http.Request) (int, error) { return 500, nil })
	tenant := uuid.New()
	target := mustTarget(t, r.q.svc, tenant, nil)
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))

	wantWaits := []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second}
	for attempt := 1; attempt <= 5; attempt++ {
		if n := r.pass(t); n != 1 {
			t.Fatalf("attempt %d: the pass attempted %d", attempt, n)
		}
		row := r.row(t, tenant, target)
		if row.Attempts != attempt || row.LastError != "http 500" || *row.LastStatus != 500 {
			t.Fatalf("attempt %d: row = %+v", attempt, row)
		}
		if attempt == 5 {
			if row.State != StateFailed || row.CompletedAt == nil || row.NextAttemptAt != nil {
				t.Fatalf("after the last attempt: %+v; want failed", row)
			}
			break
		}
		wait := wantWaits[attempt-1]
		if row.State != StatePending || row.NextAttemptAt == nil || row.NextAttemptAt.Sub(r.clock.now()) != wait {
			t.Fatalf("after attempt %d: state %s, next in %v; want pending, next in %v",
				attempt, row.State, row.NextAttemptAt.Sub(r.clock.now()), wait)
		}
		// One second early: not due.
		r.clock.add(wait - time.Second)
		if n := r.pass(t); n != 0 {
			t.Fatalf("attempt %d was retried a second before it was due", attempt)
		}
		r.clock.add(time.Second)
	}
	r.clock.add(24 * time.Hour)
	if n := r.pass(t); n != 0 || len(r.sender.requests) != 5 {
		t.Fatalf("a failed delivery was tried again: %d requests in total, want 5", len(r.sender.requests))
	}
	first := r.sender.requests[0].Header.Get(HeaderIdempotency)
	for i, req := range r.sender.requests {
		if req.Header.Get(HeaderIdempotency) != first || first == "" {
			t.Fatalf("attempt %d carried idempotency key %q, the first carried %q", i+1, req.Header.Get(HeaderIdempotency), first)
		}
	}
}

func TestDispatcherRecoversAfterFailures(t *testing.T) {
	r := newRig(t, Policy{BaseBackoff: time.Second}, func(n int, _ *http.Request) (int, error) {
		switch n {
		case 1:
			return 0, errors.New(`Post "https://hooks.example.org/build": dial tcp 192.0.2.1:443: connect: connection refused`)
		case 2:
			return 302, nil
		default:
			return 200, nil
		}
	})
	tenant := uuid.New()
	target := mustTarget(t, r.q.svc, tenant, nil)
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))

	r.pass(t)
	row := r.row(t, tenant, target)
	if row.State != StatePending || row.LastStatus != nil || strings.Contains(row.LastError, "hooks.example.org") || !strings.Contains(row.LastError, "connection refused") {
		t.Fatalf("after a connection error: %+v; want pending, no status, an error without the url", row)
	}
	r.clock.add(time.Minute)
	r.pass(t)
	if row = r.row(t, tenant, target); row.State != StatePending || row.LastError != "http 302" {
		t.Fatalf("after a redirect answer: %+v; want pending, http 302", row)
	}
	r.clock.add(time.Minute)
	r.pass(t)
	if row = r.row(t, tenant, target); row.State != StateSucceeded || row.Attempts != 3 || row.LastError != "" {
		t.Fatalf("after the third attempt: %+v", row)
	}
}

func TestBackoffSchedule(t *testing.T) {
	p := DefaultPolicy()
	var got []string
	for attempt := 1; attempt < p.MaxAttempts; attempt++ {
		got = append(got, p.Backoff(attempt).String())
	}
	if strings.Join(got, " ") != "15s 30s 1m0s 2m0s 4m0s 8m0s 15m0s" {
		t.Fatalf("default waits = %v", got)
	}
	if p.Backoff(1000) != p.MaxBackoff {
		t.Error("the wait is not capped")
	}
	if p.Lease <= DefaultTimeout {
		t.Error("the lease is not longer than the request timeout: a slow request would be sent twice")
	}
}

func TestDispatcherJitterStaysWithinAFifth(t *testing.T) {
	for _, j := range []float64{0, 0.999} {
		r := newRig(t, Policy{BaseBackoff: 100 * time.Second}, func(int, *http.Request) (int, error) { return 500, nil })
		r.d.jitter = func() float64 { return j }
		tenant := uuid.New()
		target := mustTarget(t, r.q.svc, tenant, nil)
		r.q.record(t, changeEvent(tenant, EventPublished, "post"))
		r.pass(t)
		wait := r.row(t, tenant, target).NextAttemptAt.Sub(r.clock.now())
		if wait < 80*time.Second || wait > 120*time.Second {
			t.Errorf("jitter %v gave a wait of %v; want 80s to 120s", j, wait)
		}
	}
}

// A process that dies between the request and recording its outcome sends the
// delivery again once the lease is over: at least once, not at most once.
func TestDispatcherSendsAgainAfterALostOutcome(t *testing.T) {
	r := newRig(t, Policy{Lease: time.Minute}, func(int, *http.Request) (int, error) { return 200, nil })
	tenant := uuid.New()
	target := mustTarget(t, r.q.svc, tenant, nil)
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))
	// The first process claimed it and never came back.
	if jobs, _ := r.mem.Claim(context.Background(), tenant, 10, time.Minute); len(jobs) != 1 {
		t.Fatal("control: nothing to claim")
	}
	if n := r.pass(t); n != 0 {
		t.Fatal("a leased delivery was sent by a second dispatcher")
	}
	r.clock.add(61 * time.Second)
	if n := r.pass(t); n != 1 {
		t.Fatalf("after the lease ran out the pass attempted %d, want 1", n)
	}
	if row := r.row(t, tenant, target); row.State != StateSucceeded || row.Attempts != 2 {
		t.Fatalf("row = %+v; want succeeded on attempt 2", row)
	}
}

func TestDispatcherDoesNotSendToATargetDisabledAfterTheEvent(t *testing.T) {
	r := newRig(t, Policy{}, func(int, *http.Request) (int, error) { return 200, nil })
	tenant := uuid.New()
	target := mustTarget(t, r.q.svc, tenant, nil)
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))
	in := validInput()
	in.Enabled = ptr(false)
	if _, err := r.q.svc.Update(context.Background(), tenant, target.ID, in); err != nil {
		t.Fatal(err)
	}
	r.pass(t)
	row := r.row(t, tenant, target)
	if len(r.sender.requests) != 0 || row.State != StateFailed || !strings.Contains(row.LastError, "disabled") {
		t.Fatalf("%d requests, row = %+v; want none sent and a failed row that says why", len(r.sender.requests), row)
	}
	// A test event to the same disabled target is sent: that is what a test is for.
	if err := r.mem.EnqueueTest(context.Background(), Event{ID: uuid.New(), TenantID: tenant, Type: EventTest}, target.ID); err != nil {
		t.Fatal(err)
	}
	r.pass(t)
	if len(r.sender.requests) != 1 || r.sender.requests[0].Header.Get(HeaderEvent) != EventTest {
		t.Fatalf("the test event was not sent: %d requests", len(r.sender.requests))
	}
}

// A stored secret that no longer opens is a failed attempt, not an unsigned
// request.
func TestDispatcherDoesNotSendUnsignedWhenTheSecretCannotBeOpened(t *testing.T) {
	r := newRig(t, Policy{MaxAttempts: 1}, func(int, *http.Request) (int, error) { return 200, nil })
	tenant := uuid.New()
	target := mustTarget(t, r.q.svc, tenant, func(in *Input) { in.Secret = ptr("signing-value-for-tests-wxyz") })
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))
	other, _ := NewSealer(testKey + "-another")
	r.d.secrets = NewService(NewMemoryStore(), other)
	r.pass(t)
	if len(r.sender.requests) != 0 {
		t.Fatal("a request went out although the secret could not be opened")
	}
	if row := r.row(t, tenant, target); row.State != StateFailed || row.LastError == "" || strings.Contains(row.LastError, "signing-value") {
		t.Fatalf("row = %+v", row)
	}
}

func TestDispatcherBoundsConcurrency(t *testing.T) {
	var inFlight, peak atomic.Int32
	release := make(chan struct{})
	r := newRig(t, Policy{Concurrency: 3, Batch: 50}, func(int, *http.Request) (int, error) {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		<-release
		inFlight.Add(-1)
		return 200, nil
	})
	for range 4 { // several tenants, so the bound is across tenants
		tenant := uuid.New()
		mustTarget(t, r.q.svc, tenant, nil)
		for range 5 {
			r.q.record(t, changeEvent(tenant, EventPublished, "post"))
		}
	}
	done := make(chan int)
	go func() { n, _ := r.d.RunOnce(context.Background()); done <- n }()
	deadline := time.After(5 * time.Second)
	for peak.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("never reached 3 requests in flight (peak %d)", peak.Load())
		default:
			time.Sleep(time.Millisecond)
		}
	}
	time.Sleep(50 * time.Millisecond) // room for a fourth to start, if it could
	close(release)
	if n := <-done; n != 20 {
		t.Fatalf("attempted %d, want 20", n)
	}
	if peak.Load() != 3 {
		t.Fatalf("peak requests in flight = %d, want exactly the limit of 3", peak.Load())
	}
}

// End to end over real HTTP: Run picks up an event and a receiver verifies it.
func TestDispatcherRunDeliversOverHTTP(t *testing.T) {
	type got struct {
		header http.Header
		body   []byte
	}
	received := make(chan got, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- got{r.Header.Clone(), body}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	q := memoryQueue(t)
	tenant := uuid.New()
	target := mustTarget(t, q.svc, tenant, func(in *Input) { in.Secret = ptr("signing-value-for-tests-wxyz") })
	// The URL rule is https; the test receiver is plain http on loopback, so
	// the stored target is pointed at it directly.
	mem := q.Queue.(*MemoryQueue)
	stored, _ := mem.targets.Get(context.Background(), tenant, target.ID)
	stored.URL = srv.URL + "/hook"
	if _, err := mem.targets.Replace(context.Background(), stored); err != nil {
		t.Fatal(err)
	}

	d := NewDispatcher(q.Queue, q.svc, NewHTTPSender(nil, 2*time.Second), Policy{Interval: 10 * time.Millisecond}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() { d.Run(ctx); close(finished) }()

	ev := changeEvent(tenant, EventPublished, "post")
	q.record(t, ev)
	select {
	case g := <-received:
		ts, _ := strconv.ParseInt(g.header.Get(HeaderTimestamp), 10, 64)
		if !Verify("signing-value-for-tests-wxyz", g.header.Get(HeaderSignature), ts, g.body, time.Now(), time.Minute) {
			t.Error("the receiver cannot verify the request")
		}
		if g.header.Get(HeaderEventID) != ev.ID.String() || !strings.Contains(string(g.body), ev.DocumentID.String()) {
			t.Errorf("received %v %s", g.header, g.body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was delivered within 5s")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		rows, _ := q.svc.Log(context.Background(), tenant, target.ID, 0)
		if len(rows) == 1 && rows[0].State == StateSucceeded && *rows[0].LastStatus == 202 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the log never showed the success: %+v", rows)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after its context was canceled")
	}
	if len(received) != 0 {
		t.Fatalf("%d more requests arrived for one event", len(received))
	}
}

// failingQueue fails where asked; the dispatcher must report it and go on.
type failingQueue struct {
	Queue
	due, claim error
}

func (f failingQueue) DueTenants(ctx context.Context, n int) ([]uuid.UUID, error) {
	if f.due != nil {
		return nil, f.due
	}
	return f.Queue.DueTenants(ctx, n)
}

func (f failingQueue) Claim(ctx context.Context, tenant uuid.UUID, n int, lease time.Duration) ([]Job, error) {
	if f.claim != nil {
		return nil, f.claim
	}
	return f.Queue.Claim(ctx, tenant, n, lease)
}

func TestDispatcherReportsQueueErrors(t *testing.T) {
	q := memoryQueue(t)
	tenant := uuid.New()
	mustTarget(t, q.svc, tenant, nil)
	q.record(t, changeEvent(tenant, EventPublished, "post"))
	sender := &fakeSender{answer: func(int, *http.Request) (int, error) { return 200, nil }}
	down := errors.New("queue down")
	for name, fq := range map[string]failingQueue{"due": {Queue: q.Queue, due: down}, "claim": {Queue: q.Queue, claim: down}} {
		d := NewDispatcher(fq, q.svc, sender, Policy{}, nil)
		if n, err := d.RunOnce(context.Background()); !errors.Is(err, down) || n != 0 {
			t.Errorf("%s failing: RunOnce = %d, %v", name, n, err)
		}
	}
	if len(sender.requests) != 0 {
		t.Fatal("something was sent although the queue failed")
	}
}

// purgeCounter records what Run asks the queue to purge.
type purgeCounter struct {
	Queue
	mu      sync.Mutex
	cutoffs []time.Time
}

func (p *purgeCounter) Purge(ctx context.Context, before time.Time) (int, error) {
	p.mu.Lock()
	p.cutoffs = append(p.cutoffs, before)
	p.mu.Unlock()
	return p.Queue.Purge(ctx, before)
}

// Run removes old events once an hour, with the retention as the cutoff.
func TestDispatcherRunPurgesHourly(t *testing.T) {
	q := memoryQueue(t)
	counter := &purgeCounter{Queue: q.Queue}
	c := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	d := NewDispatcher(counter, q.svc, &fakeSender{answer: func(int, *http.Request) (int, error) { return 200, nil }},
		Policy{Interval: 2 * time.Millisecond, Retention: 48 * time.Hour}, nil)
	d.now = c.now
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	purges := func() int {
		counter.mu.Lock()
		defer counter.mu.Unlock()
		return len(counter.cutoffs)
	}

	time.Sleep(40 * time.Millisecond) // many passes, no hour gone
	if n := purges(); n != 0 {
		t.Fatalf("purged %d times within the first hour", n)
	}
	c.add(61 * time.Minute)
	deadline := time.Now().Add(5 * time.Second)
	for purges() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no purge after an hour")
		}
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(40 * time.Millisecond)
	cancel()
	<-done
	counter.mu.Lock()
	defer counter.mu.Unlock()
	if len(counter.cutoffs) != 1 {
		t.Fatalf("purged %d times for one hour gone", len(counter.cutoffs))
	}
	if want := c.now().Add(-48 * time.Hour); !counter.cutoffs[0].Equal(want) {
		t.Fatalf("cutoff = %v, want now minus the retention (%v)", counter.cutoffs[0], want)
	}
}
