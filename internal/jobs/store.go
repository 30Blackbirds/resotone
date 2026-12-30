package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/rls"
)

// Store keeps the jobs. Every time in it is the database's, so processes whose
// clocks differ agree on when a claim runs out.
type Store struct {
	pool *pgxpool.Pool
	// wake tells the runner of this process that a job was added.
	wake chan struct{}
}

// NewStore returns the store of the jobs in pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, wake: make(chan struct{}, 1)}
}

const jobCols = `id, tenant_id, kind, state, requested_by, created_at, finished_at, attempts,
	coalesce(claim, '00000000-0000-0000-0000-000000000000'), done, total, coalesce(storage_key, ''), size_bytes, expires_at, error_code,
	target_id, input, missing`

// scanJob reads jobCols, and what comes after them into more.
func scanJob(r pgx.Row, more ...any) (Job, error) {
	var j Job
	err := r.Scan(append([]any{
		&j.ID, &j.TenantID, &j.Kind, &j.State, &j.RequestedBy, &j.CreatedAt, &j.FinishedAt, &j.Attempts, &j.claim,
		&j.Done, &j.Total, &j.StorageKey, &j.SizeBytes, &j.ExpiresAt, &j.ErrorCode,
		&j.TargetID, &j.Input, &j.Missing,
	}, more...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	return j, err
}

// inTx runs fn in a transaction in the project's scope.
func (s *Store) inTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := scope(ctx, tx, tenant); err != nil {
			return err
		}
		return fn(tx)
	})
}

func scope(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) error {
	return rls.Set(ctx, tx, "app.tenant_id", tenant.String())
}

// Enqueue adds a job by a person. The project's row is locked against a delete
// at the same time, and Postgres keeps a second one of the kind out.
func (s *Store) Enqueue(ctx context.Context, tenant uuid.UUID, kind Kind, by uuid.UUID) (Job, error) {
	var j Job
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var live bool
		err := tx.QueryRow(ctx, `select true from resonans_app.projects where id = $1 and deleted_at is null and copying_from is null for share`, tenant).Scan(&live)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		j, err = Add(ctx, tx, Job{TenantID: tenant, Kind: kind, RequestedBy: by})
		return err
	})
	switch {
	case errors.Is(err, ErrActive), errors.Is(err, ErrNotFound):
		return Job{}, err
	case err != nil:
		return Job{}, fmt.Errorf("jobs: enqueue: %w", err)
	}
	s.Wake()
	return j, nil
}

// Add adds j in the caller's transaction and the project's scope, for one that
// has more to write with it. It takes the project, the kind, the person, the
// target and the input from j. ErrActive ends the transaction. The caller has
// locked the project's row, and calls Wake after the commit.
func Add(ctx context.Context, tx pgx.Tx, j Job) (Job, error) {
	if j.Input == nil {
		j.Input = json.RawMessage(`{}`)
	}
	out, err := scanJob(tx.QueryRow(ctx, `insert into resonans_app.project_jobs (tenant_id, kind, requested_by, target_id, input, lease_until)
		values ($1, $2, $3, $4, $5, now() + $6::interval) returning `+jobCols, j.TenantID, j.Kind, j.RequestedBy, j.TargetID, []byte(j.Input), waitLease))
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.ConstraintName == "project_jobs_active_idx" {
		return Job{}, ErrActive
	}
	return out, err
}

// Wake tells this process's runner that a job was added.
func (s *Store) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Get returns one job of a project.
func (s *Store) Get(ctx context.Context, tenant, id uuid.UUID) (Job, error) {
	var j Job
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		j, err = one(ctx, tx, `id = $1`, id)
		return err
	})
	return j, err
}

// Standing returns the newest job of a kind that a person asked for, or nil,
// and whether one of that kind waits or runs in the project, theirs or another
// person's. A job may end between the two reads. running is then still true, so
// whoever follows it asks once more: false with a job that runs would leave
// them waiting for ever.
func (s *Store) Standing(ctx context.Context, tenant uuid.UUID, kind Kind, by uuid.UUID) (mine *Job, running bool, err error) {
	err = s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select exists (select from resonans_app.project_jobs where kind = $1 and state in ('queued', 'running'))`, kind).Scan(&running); err != nil {
			return fmt.Errorf("jobs: read: %w", err)
		}
		j, err := one(ctx, tx, `kind = $1 and requested_by = $2 order by created_at desc, id limit 1`, kind, by)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		mine, running = &j, running || j.State == Queued || j.State == Running
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return mine, running, nil
}

func one(ctx context.Context, tx pgx.Tx, where string, args ...any) (Job, error) {
	j, err := scanJob(tx.QueryRow(ctx, `select `+jobCols+` from resonans_app.project_jobs where `+where, args...))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Job{}, fmt.Errorf("jobs: read: %w", err)
	}
	return j, err
}

// CopyTo returns the newest job that copies to target, in the caller's
// transaction and the scope of the project it copies.
func CopyTo(ctx context.Context, tx pgx.Tx, target uuid.UUID) (Job, error) {
	return one(ctx, tx, `target_id = $1 order by created_at desc limit 1`, target)
}

// claimable is a job a process may start on: one that waits, or one whose
// process stopped renewing its claim.
const claimable = `(state = 'queued' or (state = 'running' and lease_until < now()))`

// projectsWith lists the projects with a row that where holds for. It reads
// project ids and nothing else, through the runner's policy.
func (s *Store) projectsWith(ctx context.Context, where string, args ...any) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := s.inTx(ctx, uuid.Nil, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select set_config('app.job_runner', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select tenant_id from resonans_app.project_jobs where `+where+`
			group by tenant_id order by min(created_at) limit 100`, args...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: projects: %w", err)
	}
	return out, nil
}

// claim takes the project's oldest claimable job, skipping one another process
// is taking. ErrNotFound when there is none. A job that has been started
// MaxAttempts times is failed instead, and returned as that.
func (s *Store) claim(ctx context.Context, tenant uuid.UUID, handlers map[Kind]Handler) (Job, error) {
	kinds := make([]string, 0, len(handlers))
	for k := range handlers {
		kinds = append(kinds, string(k))
	}
	var j Job
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		old, err := scanJob(tx.QueryRow(ctx, `select `+jobCols+` from resonans_app.project_jobs
			where `+claimable+` and kind = any($1) order by created_at limit 1 for update skip locked`, kinds))
		if err != nil {
			return err
		}
		if err := dropFile(ctx, tx, old); err != nil { // what a dead process left
			return err
		}
		h, last := handlers[old.Kind], old.Attempts >= MaxAttempts
		if err := h.undo(ctx, tx, old, last); err != nil {
			return err
		}
		if last {
			j, err = failTx(ctx, tx, old, CodeInterrupted)
			return err
		}
		old.Attempts++
		j, err = scanJob(tx.QueryRow(ctx, `update resonans_app.project_jobs set state = 'running', attempts = $2,
			claim = gen_random_uuid(), lease_until = now() + $3::interval, done = 0, total = 0, missing = 0,
			storage_key = nullif($4, '') where id = $1 returning `+jobCols, old.ID, old.Attempts, Lease, h.key(old)))
		return err
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Job{}, fmt.Errorf("jobs: claim: %w", err)
	}
	return j, err
}

// undo runs Undo, which may change the scope, and gives back the project's.
func (h Handler) undo(ctx context.Context, tx pgx.Tx, j Job, last bool) error {
	if h.Undo == nil {
		return nil
	}
	if err := h.Undo(ctx, tx, j, last); err != nil {
		return err
	}
	return scope(ctx, tx, j.TenantID)
}

// dropFile queues a job's file for deletion. The caller's update takes the key
// off the job in the same transaction.
func dropFile(ctx context.Context, tx pgx.Tx, j Job) error {
	if j.StorageKey == "" {
		return nil
	}
	return media.QueueDeletion(ctx, tx, j.TenantID, j.StorageKey)
}

func failTx(ctx context.Context, tx pgx.Tx, j Job, code string) (Job, error) {
	return scanJob(tx.QueryRow(ctx, `update resonans_app.project_jobs
		set state = 'failed', finished_at = now(), claim = null, storage_key = null, error_code = $2
		where id = $1 returning `+jobCols, j.ID, code))
}

// Held runs fn in a transaction in which this process holds j, so nobody ends
// or takes over the job before it is over; ErrLost when it is not held any
// more. fn begins in the project's scope and may take another. Renewals wait
// for it, so it is short.
func (s *Store) Held(ctx context.Context, j Job, fn func(pgx.Tx) error) error {
	err := s.inTx(ctx, j.TenantID, func(tx pgx.Tx) error {
		var ok bool
		err := tx.QueryRow(ctx, `select true from resonans_app.project_jobs where id = $1 and claim = $2 for update`, j.ID, j.claim).Scan(&ok)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLost
		}
		if err != nil {
			return err
		}
		return fn(tx)
	})
	if err != nil && !errors.Is(err, ErrLost) {
		return fmt.Errorf("jobs: update: %w", err)
	}
	return err
}

// renew holds on to a job and records how far it is.
func (s *Store) renew(ctx context.Context, j Job, done, total int64) error {
	return s.Held(ctx, j, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update resonans_app.project_jobs set lease_until = now() + $2::interval, done = $3, total = $4
			where id = $1`, j.ID, Lease, done, total)
		return err
	})
}

// finish records a job as done. The person's earlier file of the kind in the
// project goes: they have a newer one, and storage holds one at a time.
func (s *Store) finish(ctx context.Context, j Job, size int64, h Handler) error {
	return s.Held(ctx, j, func(tx pgx.Tx) error {
		if _, err := dropFiles(ctx, tx, `state = 'done' and kind = $1 and requested_by = $2`, j.Kind, j.RequestedBy); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update resonans_app.project_jobs set state = 'done', finished_at = now(), claim = null,
			done = total, size_bytes = $2, expires_at = now() + $3::interval where id = $1`, j.ID, size, h.Keep); err != nil {
			return err
		}
		if h.Finish == nil {
			return nil
		}
		return h.Finish(ctx, tx, j)
	})
}

// drop takes away all that an attempt made.
func (h Handler) drop(ctx context.Context, tx pgx.Tx, j Job, last bool) error {
	if err := dropFile(ctx, tx, j); err != nil {
		return err
	}
	return h.undo(ctx, tx, j, last)
}

// AddMissing counts a file the storage did not have.
func (s *Store) AddMissing(ctx context.Context, j Job) error {
	return s.Held(ctx, j, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update resonans_app.project_jobs set missing = missing + 1 where id = $1`, j.ID)
		return err
	})
}

// fail records why a job could not be done, and lets its file go.
func (s *Store) fail(ctx context.Context, j Job, code string, h Handler) error {
	return s.Held(ctx, j, func(tx pgx.Tx) error {
		if err := h.drop(ctx, tx, j, true); err != nil {
			return err
		}
		_, err := failTx(ctx, tx, j, code)
		return err
	})
}

// release gives a job back when this process stops, for another to start on
// at once. It does not count as an attempt.
func (s *Store) release(ctx context.Context, j Job, h Handler) error {
	return s.Held(ctx, j, func(tx pgx.Tx) error {
		if err := h.drop(ctx, tx, j, false); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `update resonans_app.project_jobs set state = 'queued', attempts = attempts - 1, claim = null,
			storage_key = null, lease_until = now() + $2::interval where id = $1`, j.ID, waitLease)
		return err
	})
}

// End makes way for deleting a project, in the caller's transaction and the
// project's scope. While a job is being done it returns ErrActive and that job,
// and changes nothing. One that nobody has worked on for as long as a claim
// holds is failed instead, so it cannot keep the project for ever; End returns
// those, and the caller undoes what they made besides a file.
func End(ctx context.Context, tx pgx.Tx, project uuid.UUID) ([]Job, error) {
	rows, err := tx.Query(ctx, `select `+jobCols+`, lease_until > now() from resonans_app.project_jobs
		where tenant_id = $1 and state in ('queued', 'running') for update`, project)
	if err != nil {
		return nil, fmt.Errorf("jobs: end: %w", err)
	}
	var busy []Job
	left, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Job, error) {
		var held bool
		j, err := scanJob(r, &held)
		if held {
			busy = append(busy, j)
		}
		return j, err
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: end: %w", err)
	}
	if len(busy) > 0 {
		return busy, ErrActive
	}
	for _, j := range left {
		if err := dropFile(ctx, tx, j); err != nil {
			return nil, err
		}
		if _, err := failTx(ctx, tx, j, CodeInterrupted); err != nil {
			return nil, fmt.Errorf("jobs: end: %w", err)
		}
	}
	return left, nil
}

// forget queues the file of a job this process lost. Whoever took the job did
// that already; this is for one that was made after it had been deleted.
func (s *Store) forget(ctx context.Context, j Job) error {
	return s.inTx(ctx, j.TenantID, func(tx pgx.Tx) error { return dropFile(ctx, tx, j) })
}

// dropFiles queues the files of the jobs where holds for, and takes them off
// the jobs. It returns how many there were.
func dropFiles(ctx context.Context, tx pgx.Tx, where string, args ...any) (int, error) {
	rows, err := tx.Query(ctx, `select `+jobCols+` from resonans_app.project_jobs
		where storage_key is not null and `+where+` for update`, args...)
	if err != nil {
		return 0, err
	}
	old, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Job, error) { return scanJob(r) })
	if err != nil {
		return 0, err
	}
	for _, j := range old {
		if err := dropFile(ctx, tx, j); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `update resonans_app.project_jobs set storage_key = null where id = $1`, j.ID); err != nil {
			return 0, err
		}
	}
	return len(old), nil
}

// sweep lets the files go whose time is up, and forgets jobs that finished
// long ago. It returns how many files went.
func (s *Store) sweep(ctx context.Context) (int, error) {
	const (
		expired = `state = 'done' and expires_at <= now()`
		old     = `finished_at < now() - $1::interval`
	)
	projects, err := s.projectsWith(ctx, `(storage_key is not null and `+expired+`) or `+old, keepRows)
	if err != nil {
		return 0, err
	}
	files := 0
	for _, tenant := range projects {
		err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
			n, err := dropFiles(ctx, tx, expired)
			if err != nil {
				return err
			}
			files += n
			_, err = tx.Exec(ctx, `delete from resonans_app.project_jobs where storage_key is null and `+old, keepRows)
			return err
		})
		if err != nil {
			return files, fmt.Errorf("jobs: sweep: %w", err)
		}
	}
	return files, nil
}
