//go:build integration

package mail

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// script is a Sender that answers by recipient: nil when it has no answer.
type script struct {
	mu      sync.Mutex
	answers map[string]error
}

func (s *script) Send(_ context.Context, m Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.answers[m.To]
}

type row struct {
	attempts   int
	sent, gone bool
	hasBody    bool
	lastError  string
	next       time.Time
}

func TestOutbox(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	app := testpg.AppPool(t, pool, dsn, "mail_it_app")
	now := time.Now().UTC().Truncate(time.Microsecond)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }
	box := NewOutbox(app, clock)
	read := func(to string) row {
		t.Helper()
		var r row
		var lastErr *string
		if err := pool.QueryRow(ctx, `select attempts, sent_at is not null, failed_at is not null, body is not null,
			last_error, next_attempt_at from resonans_app.mail_outbox where to_addr = $1`, to).
			Scan(&r.attempts, &r.sent, &r.gone, &r.hasBody, &lastErr, &r.next); err != nil {
			t.Fatal(err)
		}
		if lastErr != nil {
			r.lastError = *lastErr
		}
		return r
	}
	msg := func(to string) Message { return Message{Kind: "confirm", To: to, Subject: "s", Body: "b"} }

	if err := box.Enqueue(ctx, Message{Kind: "x"}); err == nil {
		t.Error("an invalid message was queued")
	}
	for _, to := range []string{okPerson.Email, laterPerson.Email, neverPerson.Email} {
		if err := box.Enqueue(ctx, msg(to)); err != nil {
			t.Fatal(err)
		}
	}
	s := &script{answers: map[string]error{
		laterPerson.Email: errors.New("421 try later"),
		neverPerson.Email: errors.Join(ErrPermanent, errors.New("550 no such user")),
	}}
	w := &Worker{Outbox: box, Sender: s, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Batch: 2}
	n, err := w.Once(ctx)
	if err != nil || n != 3 {
		t.Fatalf("once = %d, %v", n, err)
	}
	if r := read(okPerson.Email); !r.sent || r.hasBody || r.attempts != 1 {
		t.Errorf("sent mail = %+v (a sent mail keeps no body)", r)
	}
	if r := read(laterPerson.Email); r.sent || r.gone || !r.hasBody || r.attempts != 1 || !r.next.Equal(now.Add(time.Minute)) || r.lastError != "421 try later" {
		t.Errorf("retried mail = %+v", r)
	}
	if r := read(neverPerson.Email); !r.gone || r.hasBody || r.attempts != 1 {
		t.Errorf("refused mail = %+v", r)
	}
	// Not due yet: nothing to do.
	if n, err := w.Once(ctx); n != 0 || err != nil {
		t.Errorf("before the retry is due = %d, %v", n, err)
	}
	// Every retry fails: given up after len(Backoff)+1 tries.
	for i := range Backoff {
		advance(Backoff[i])
		if n, err := w.Once(ctx); n != 1 || err != nil {
			t.Fatalf("retry %d = %d, %v", i+1, n, err)
		}
	}
	if r := read(laterPerson.Email); !r.gone || r.hasBody || r.attempts != len(Backoff)+1 {
		t.Errorf("after every retry = %+v", r)
	}

	// A lease keeps a second worker off a mail being sent, until it runs out.
	if err := box.Enqueue(ctx, msg(leasePerson.Email)); err != nil {
		t.Fatal(err)
	}
	if ps, err := box.claim(ctx, 10); err != nil || len(ps) != 1 {
		t.Fatalf("claim = %v, %v", ps, err)
	}
	if ps, _ := box.claim(ctx, 10); len(ps) != 0 {
		t.Errorf("a leased mail was claimed twice")
	}
	advance(lease)
	if ps, _ := box.claim(ctx, 10); len(ps) != 1 {
		t.Errorf("an expired lease was not taken over")
	}

	// Run stops with its context.
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		(&Worker{Outbox: box, Sender: s, Logger: w.Logger, Every: time.Millisecond}).Run(runCtx)
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if NewOutbox(app, nil).now == nil {
		t.Error("no default clock")
	}
}

// US-R380 AC-6: what the newest mail about someone or something came to, so
// that whoever asked for it can be told, and only that.
func TestUndelivered(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	box := NewOutbox(testpg.AppPool(t, pool, dsn, "mail_it_about"), func() time.Time { return now })
	refused := &script{answers: map[string]error{neverPerson.Email: errors.Join(ErrPermanent, errors.New("550")), laterPerson.Email: errors.New("421")}}
	w := &Worker{Outbox: box, Sender: refused, Logger: slog.New(slog.DiscardHandler)}
	send := func(to string, about uuid.UUID) {
		t.Helper()
		if err := box.Enqueue(ctx, Message{Kind: "invitation", To: to, Subject: "s", Body: "b", About: about}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Once(ctx); err != nil {
			t.Fatal(err)
		}
	}
	gone, waits, sent, again, never := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	send(neverPerson.Email, gone)
	send(laterPerson.Email, waits)
	send(okPerson.Email, sent)
	send(neverPerson.Email, again)
	send(okPerson.Email, again)
	send(neverPerson.Email, uuid.Nil)
	got, err := box.Undelivered(ctx, gone, waits, sent, again, never, uuid.Nil)
	if err != nil || len(got) != 1 || !got[gone] {
		t.Errorf("undelivered = %v, %v; want only %s", got, err, gone)
	}
	if got, err := box.Undelivered(ctx); err != nil || len(got) != 0 {
		t.Errorf("about nothing = %v, %v", got, err)
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := box.Undelivered(ended, gone); err == nil {
		t.Error("a query that failed read as nothing undelivered")
	}
}
