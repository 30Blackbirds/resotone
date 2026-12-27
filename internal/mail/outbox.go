package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/rls"
)

// Backoff is the pause after each failed try: the first retry comes after
// Backoff[0], and a mail that failed len(Backoff)+1 times is given up on.
var Backoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}

// lease is how long a worker owns a mail it is sending. A worker that dies
// mid-send leaves the mail to the next worker once the lease runs out.
const lease = 2 * time.Minute

// Outbox is the durable queue in Postgres. It is reached under the accounts
// row security scope (app.auth), which nothing else uses.
type Outbox struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewOutbox returns the queue on pool; now is the clock (time.Now if nil).
func NewOutbox(pool *pgxpool.Pool, now func() time.Time) *Outbox {
	if now == nil {
		now = time.Now
	}
	return &Outbox{pool: pool, now: now}
}

func (o *Outbox) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, o.pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.auth", "on"); err != nil {
			return err
		}
		return fn(tx)
	})
}

// Enqueue stores m for sending.
func (o *Outbox) Enqueue(ctx context.Context, m Message) error {
	if err := m.Valid(); err != nil {
		return err
	}
	return o.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into resonans_app.mail_outbox (kind, to_addr, subject, body, about, next_attempt_at)
			values ($1, $2, $3, $4, $5, $6)`, m.Kind, m.To, m.Subject, m.Body, uuid.NullUUID{UUID: m.About, Valid: m.About != uuid.Nil}, o.now())
		if err != nil {
			return fmt.Errorf("mail: enqueue: %w", err)
		}
		return nil
	})
}

// Undelivered reads which of about had their newest mail given up. A mail that
// still waits for a retry is not one of them.
func (o *Outbox) Undelivered(ctx context.Context, about ...uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(about) == 0 {
		return out, nil
	}
	err := o.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select about from (
				select distinct on (about) about, failed_at from resonans_app.mail_outbox
				where about = any($1) order by about, created_at desc) newest
			where failed_at is not null`, about)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		for _, id := range ids {
			out[id] = true
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("mail: undelivered: %w", err)
	}
	return out, nil
}

// pending is one claimed mail.
type pending struct {
	id       uuid.UUID
	attempts int
	msg      Message
}

// claim takes up to n due mails and leases them to this worker.
func (o *Outbox) claim(ctx context.Context, n int) ([]pending, error) {
	var out []pending
	err := o.inTx(ctx, func(tx pgx.Tx) error {
		now := o.now()
		rows, err := tx.Query(ctx, `update resonans_app.mail_outbox set lease_until = $2
			where id in (select id from resonans_app.mail_outbox
			             where sent_at is null and failed_at is null and next_attempt_at <= $1
			               and (lease_until is null or lease_until <= $1)
			             order by next_attempt_at, created_at limit $3 for update skip locked)
			returning id, attempts, kind, to_addr, subject, body`, now, now.Add(lease), n)
		if err != nil {
			return fmt.Errorf("mail: claim: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var p pending
			if err := rows.Scan(&p.id, &p.attempts, &p.msg.Kind, &p.msg.To, &p.msg.Subject, &p.msg.Body); err != nil {
				return fmt.Errorf("mail: claim: %w", err)
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

// outcome records what one try did: sent, retry later, or given up.
func (o *Outbox) outcome(ctx context.Context, p pending, sendErr error) (string, error) {
	now := o.now()
	attempts := p.attempts + 1
	var (
		sql   string
		args  []any
		state string
	)
	switch {
	case sendErr == nil:
		state, sql, args = "sent", `update resonans_app.mail_outbox set sent_at = $2, attempts = $3, body = null,
			lease_until = null, last_error = null where id = $1`, []any{p.id, now, attempts}
	case errors.Is(sendErr, ErrPermanent) || attempts > len(Backoff):
		state, sql, args = "failed", `update resonans_app.mail_outbox set failed_at = $2, attempts = $3, body = null,
			lease_until = null, last_error = $4 where id = $1`, []any{p.id, now, attempts, sendErr.Error()}
	default:
		state, sql, args = "retry", `update resonans_app.mail_outbox set next_attempt_at = $2, attempts = $3,
			lease_until = null, last_error = $4 where id = $1`, []any{p.id, now.Add(Backoff[attempts-1]), attempts, sendErr.Error()}
	}
	err := o.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("mail: record outcome: %w", err)
	}
	return state, nil
}

// Worker sends what the outbox holds.
type Worker struct {
	Outbox *Outbox
	Sender Sender
	Logger *slog.Logger
	// Every is the pause between two looks at the queue; 0 is 10 seconds.
	Every time.Duration
	// Batch is how many mails one look takes; 0 is 20.
	Batch int
}

// Run sends until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	every := w.Every
	if every == 0 {
		every = 10 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := w.Once(ctx); err != nil && ctx.Err() == nil {
			w.Logger.Error("mail_outbox_failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Once sends every mail that is due now, one batch at a time, and returns
// how many it handled.
func (w *Worker) Once(ctx context.Context) (int, error) {
	batch := w.Batch
	if batch == 0 {
		batch = 20
	}
	done := 0
	for {
		ps, err := w.Outbox.claim(ctx, batch)
		if err != nil {
			return done, err
		}
		for _, p := range ps {
			sendErr := w.Sender.Send(ctx, p.msg)
			state, err := w.Outbox.outcome(ctx, p, sendErr)
			if err != nil {
				return done, err
			}
			done++
			// The id and the kind, never the address or the body.
			switch state {
			case "sent":
				w.Logger.Info("mail_sent", "id", p.id, "kind", p.msg.Kind)
			case "retry":
				w.Logger.Warn("mail_retry", "id", p.id, "kind", p.msg.Kind, "attempt", p.attempts+1, "err", sendErr)
			default:
				w.Logger.Error("mail_failed", "id", p.id, "kind", p.msg.Kind, "attempt", p.attempts+1, "err", sendErr)
			}
		}
		if len(ps) < batch {
			return done, nil
		}
	}
}
