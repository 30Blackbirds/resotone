package webhooks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/content"
)

// PostgresQueue is the persistent Queue, and the content store's Outbox.
//
// Every read of a row's content and every write runs in a transaction scoped
// to one tenant, like the other stores. The two exceptions are DueTenants and
// Purge's search for tenants, which have no tenant to start from: they set
// app.webhook_dispatcher, which migration 0012 lets SELECT across tenants, and
// read tenant ids only.
type PostgresQueue struct{ pool *pgxpool.Pool }

// NewPostgresQueue wraps a pool that connects as the (non-bypass) app role.
func NewPostgresQueue(pool *pgxpool.Pool) *PostgresQueue { return &PostgresQueue{pool: pool} }

var (
	_ Queue          = (*PostgresQueue)(nil)
	_ content.Outbox = (*PostgresQueue)(nil)
)

// Record implements content.Outbox. One statement, in the transaction that
// changes the document: it finds the tenant's targets that want this event,
// and only if there is one stores the event and a pending delivery per target.
// The tenant GUC is already set by the store, so the policies apply; the tenant
// is named in the statement as well.
func (q *PostgresQueue) Record(ctx context.Context, tx pgx.Tx, ev content.Event) error {
	if ev.Type == EventPublished {
		if _, err := tx.Exec(ctx, `
			delete from resonans_app.webhook_events e
			where tenant_id = $1 and document_id = $2 and event_type = 'draft_saved'
			  and not exists (select 1 from resonans_app.webhook_deliveries d
			                  where d.tenant_id = $1 and d.event_id = e.id and d.attempts > 0)`,
			ev.TenantID, ev.DocumentID); err != nil {
			return fmt.Errorf("webhooks: drop saved drafts: %w", err)
		}
	}
	return record(ctx, tx, eventFrom(ev), uuid.Nil)
}

// record stores ev for the targets that want it, or, with only set, for that
// one target whatever it subscribes to (a test event).
func record(ctx context.Context, tx pgx.Tx, ev Event, only uuid.UUID) error {
	var document any
	if ev.DocumentID != uuid.Nil {
		document = ev.DocumentID
	}
	locales := ev.Locales
	if locales == nil {
		locales = []string{}
	}
	_, err := tx.Exec(ctx, `
		with wanted as (
		  select id from resonans_app.webhook_targets
		  where tenant_id = $1
		    and case when $10::uuid is null
		          then enabled and $3 = any(events)
		               and (cardinality(content_types) = 0 or $4 = any(content_types))
		          else id = $10 end
		), ev as (
		  insert into resonans_app.webhook_events
		    (id, tenant_id, event_type, content_type, document_id, slug, locales, version, editor, previous_slug)
		  select $2, $1, $3, $4, $5, $6, $7, $8, $9, $11
		  where exists (select 1 from wanted)
		  returning id
		)
		insert into resonans_app.webhook_deliveries (tenant_id, event_id, target_id, next_attempt_at)
		select $1, ev.id, wanted.id, now() + make_interval(secs => $12) from ev, wanted`,
		ev.TenantID, ev.ID, ev.Type, ev.DocType, document, ev.Slug, locales, ev.Version, ev.Editor, nullUUID(only), ev.PreviousSlug, hold(ev.Type).Seconds())
	if err != nil {
		return fmt.Errorf("webhooks: record event: %w", err)
	}
	return nil
}

func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func (q *PostgresQueue) inTx(ctx context.Context, tenant uuid.UUID, dispatcher bool, fn func(pgx.Tx) error) error {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("webhooks: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		return fmt.Errorf("webhooks: set tenant: %w", err)
	}
	if dispatcher {
		if _, err := tx.Exec(ctx, "select set_config('app.webhook_dispatcher', 'on', true)"); err != nil {
			return fmt.Errorf("webhooks: set dispatcher: %w", err)
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("webhooks: commit: %w", err)
	}
	return nil
}

func tenantIDs(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("webhooks: scan tenants: %w", err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("webhooks: scan tenants: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DueTenants implements Queue. Tenant ids only, read through the dispatcher
// policy; the nil UUID keeps the tenant policy from raising and owns no rows.
func (q *PostgresQueue) DueTenants(ctx context.Context, limit int) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := q.inTx(ctx, uuid.Nil, true, func(tx pgx.Tx) (err error) {
		out, err = tenantIDs(ctx, tx, `
			select distinct tenant_id from resonans_app.webhook_deliveries
			where state = 'pending' and next_attempt_at <= now() limit $1`, limit)
		return err
	})
	return out, err
}

// Claim implements Queue.
func (q *PostgresQueue) Claim(ctx context.Context, tenant uuid.UUID, limit int, lease time.Duration) ([]Job, error) {
	var jobs []Job
	err := q.inTx(ctx, tenant, false, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			with due as (
			  select id from resonans_app.webhook_deliveries
			  where tenant_id = $1 and state = 'pending' and next_attempt_at <= now()
			    -- A deleted project sends nothing more. Deleting fails its
			    -- pending deliveries; this covers one queued in the same moment.
			    and not exists (select 1 from resonans_app.projects p
			                    where p.id = $1 and p.deleted_at is not null)
			  order by next_attempt_at
			  limit $2
			  for update skip locked
			), claimed as (
			  update resonans_app.webhook_deliveries d
			  set attempts = d.attempts + 1,
			      next_attempt_at = now() + make_interval(secs => $3),
			      updated_at = now()
			  from due where d.id = due.id
			  returning d.id, d.attempts, d.event_id, d.target_id
			)
			select c.id, c.attempts,
			       e.id, e.event_type, e.content_type, e.document_id, e.slug, e.previous_slug, e.locales, e.version, e.editor, e.occurred_at,
			       `+prefixed("t", columns)+`
			from claimed c
			join resonans_app.webhook_events e on e.tenant_id = $1 and e.id = c.event_id
			join resonans_app.webhook_targets t on t.tenant_id = $1 and t.id = c.target_id`,
			tenant, limit, lease.Seconds())
		if err != nil {
			return fmt.Errorf("webhooks: claim: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				j        Job
				document *uuid.UUID
				t        = &j.Target
			)
			j.Event.TenantID = tenant
			if err := rows.Scan(&j.DeliveryID, &j.Attempt,
				&j.Event.ID, &j.Event.Type, &j.Event.DocType, &document, &j.Event.Slug, &j.Event.PreviousSlug, &j.Event.Locales,
				&j.Event.Version, &j.Event.Editor, &j.Event.OccurredAt,
				&t.ID, &t.TenantID, &t.Name, &t.URL, &t.Enabled, &t.Events, &t.ContentTypes, &t.BodyMode,
				&t.SecretSealed, &t.SecretHint, &t.HeaderName, &t.HeaderSealed, &t.HeaderHint, &t.CreatedAt, &t.UpdatedAt,
			); err != nil {
				return fmt.Errorf("webhooks: claim scan: %w", err)
			}
			if document != nil {
				j.Event.DocumentID = *document
			}
			t.HasSecret = len(t.SecretSealed) > 0
			jobs = append(jobs, j)
		}
		return rows.Err()
	})
	return jobs, err
}

// Finish implements Queue.
func (q *PostgresQueue) Finish(ctx context.Context, tenant, delivery uuid.UUID, r Result) error {
	var next any
	if r.State == StatePending {
		next = r.NextAttempt
	}
	return q.inTx(ctx, tenant, false, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			update resonans_app.webhook_deliveries set
			  state = $3,
			  last_status = $4,
			  last_error = $5,
			  last_duration_ms = $6,
			  next_attempt_at = coalesce($7, next_attempt_at),
			  completed_at = case when $3 = 'pending' then null else now() end,
			  updated_at = now()
			where tenant_id = $1 and id = $2`,
			tenant, delivery, r.State, r.Status, r.Error, r.Duration.Milliseconds(), next)
		if err != nil {
			return fmt.Errorf("webhooks: finish: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// Log implements Queue.
func (q *PostgresQueue) Log(ctx context.Context, tenant, target uuid.UUID, limit int) ([]Delivery, error) {
	out := []Delivery{}
	err := q.inTx(ctx, tenant, false, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			select d.id, d.target_id, d.state, d.attempts, d.next_attempt_at, d.last_status, d.last_error,
			       d.last_duration_ms, d.created_at, d.updated_at, d.completed_at,
			       e.id, e.event_type, e.content_type, e.document_id, e.slug, e.previous_slug, e.version, e.occurred_at
			from resonans_app.webhook_deliveries d
			join resonans_app.webhook_events e on e.tenant_id = d.tenant_id and e.id = d.event_id
			where d.tenant_id = $1 and d.target_id = $2
			order by d.created_at desc, d.id
			limit $3`, tenant, target, limit)
		if err != nil {
			return fmt.Errorf("webhooks: log: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				d    Delivery
				next time.Time
			)
			if err := rows.Scan(&d.ID, &d.TargetID, &d.State, &d.Attempts, &next, &d.LastStatus, &d.LastError,
				&d.LastDuration, &d.CreatedAt, &d.UpdatedAt, &d.CompletedAt,
				&d.Event.ID, &d.Event.Type, &d.Event.ContentType, &d.Event.DocumentID, &d.Event.Slug, &d.Event.PreviousSlug,
				&d.Event.Version, &d.Event.OccurredAt); err != nil {
				return fmt.Errorf("webhooks: log scan: %w", err)
			}
			if d.State == StatePending {
				d.NextAttemptAt = &next
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

// Purge implements Queue. The search for tenants reads tenant ids through the
// dispatcher policy; each delete runs as that tenant.
func (q *PostgresQueue) Purge(ctx context.Context, before time.Time) (int, error) {
	var tenants []uuid.UUID
	err := q.inTx(ctx, uuid.Nil, true, func(tx pgx.Tx) (err error) {
		tenants, err = tenantIDs(ctx, tx, `
			select distinct tenant_id from resonans_app.webhook_events where occurred_at < $1 limit 1000`, before)
		return err
	})
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, tenant := range tenants {
		err := q.inTx(ctx, tenant, false, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `
				delete from resonans_app.webhook_events e
				where e.tenant_id = $1 and e.occurred_at < $2
				  and not exists (select 1 from resonans_app.webhook_deliveries d
				                  where d.tenant_id = $1 and d.event_id = e.id and d.state = 'pending')`,
				tenant, before)
			if err != nil {
				return fmt.Errorf("webhooks: purge: %w", err)
			}
			total += int(tag.RowsAffected())
			return nil
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// EnqueueTest stores a test event for one target, whatever it subscribes to
// and whether or not it is enabled.
func (q *PostgresQueue) EnqueueTest(ctx context.Context, ev Event, target uuid.UUID) error {
	return q.inTx(ctx, ev.TenantID, false, func(tx pgx.Tx) error { return record(ctx, tx, ev, target) })
}
