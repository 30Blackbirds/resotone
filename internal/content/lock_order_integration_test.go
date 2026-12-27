//go:build integration

package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Every path that takes a document and its schedule takes the schedule first.
// Each cell stops one path at a gate while it holds its locks, lets a second
// path in, and opens the gate: with the orders reversed, Postgres ends one of
// them as a deadlock (40P01).

// gate runs sql in a transaction of its own; open commits it.
func gate(t *testing.T, s *PostgresStore, sql string, args ...any) (open func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("gate: %v", err)
	}
	return func() {
		t.Helper()
		if err := tx.Commit(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Fatalf("open gate: %v", err)
		}
	}
}

// goUntilBlocked starts op and returns once it has finished, or once n
// sessions of the test's database wait for a lock.
func goUntilBlocked(t *testing.T, s *PostgresStore, n int, op func() error) <-chan error {
	t.Helper()
	res, finished := make(chan error, 1), make(chan struct{})
	go func() {
		res <- op()
		close(finished)
	}()
	deadline := time.After(30 * time.Second)
	for {
		var waiting int
		if err := s.pool.QueryRow(context.Background(), `select count(*) from pg_stat_activity
			where datname = current_database() and wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting >= n {
			return res
		}
		select {
		case <-finished:
			return res
		case <-deadline:
			t.Fatalf("%d sessions wait for a lock, want %d", waiting, n)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// expiredWithSchedule is a published document with a planned publish and a
// comment, in the bin.
func expiredWithSchedule(t *testing.T, app, migrator *PostgresStore, tenant uuid.UUID) (id uuid.UUID, due time.Time) {
	t.Helper()
	ctx := context.Background()
	d := pgDraft(t, app, tenant, "page", genreName(0))
	if _, err := app.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	due = time.Now().Add(time.Hour)
	if _, err := app.SetSchedule(ctx, tenant, d.ID, due); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.pool.Exec(ctx, `insert into resonans_app.document_comments (tenant_id, id, document_id, body, author)
		values ($1, gen_random_uuid(), $2, 'b', 'a')`, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SoftDelete(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	return d.ID, due.Add(time.Second)
}

func TestPostgresPurgeBinTakesLocksInOrder(t *testing.T) {
	ctx := context.Background()
	for name, other := range map[string]func(s *PostgresStore, tenant, id uuid.UUID, due time.Time) error{
		"restore": func(s *PostgresStore, tenant, id uuid.UUID, _ time.Time) error {
			if _, err := s.Restore(ctx, tenant, id, ""); !errors.Is(err, ErrNotFound) {
				return errors.Join(errors.New("restore of a purged document is not ErrNotFound"), err)
			}
			return nil
		},
		"planned publish": func(s *PostgresStore, _, _ uuid.UUID, due time.Time) error {
			run, err := s.RunDueSchedules(ctx, due, nil)
			if run.Published != 0 {
				err = errors.Join(err, errors.New("a binned document was published"))
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			app, migrator := stores(t)
			tenant := uuid.New()
			id, due := expiredWithSchedule(t, app, migrator, tenant)
			// The comments go first, so the purge stops here with its locks held.
			open := gate(t, migrator, `select 1 from resonans_app.document_comments where document_id = $1 for update`, id)
			var purged int
			purge := goUntilBlocked(t, migrator, 1, func() (err error) {
				purged, err = app.PurgeBin(ctx, tenant, time.Now().Add(time.Hour))
				return err
			})
			second := goUntilBlocked(t, migrator, 2, func() error { return other(app, tenant, id, due) })
			open()
			if err := <-purge; err != nil || purged != 1 {
				t.Errorf("purge = %d, %v; want 1 document", purged, err)
			}
			if err := <-second; err != nil {
				t.Errorf("%s during the purge: %v", name, err)
			}
		})
	}
}

// A restore that is first wins: the purge waits for it and leaves the document.
func TestPostgresPurgeBinSparesADocumentBeingRestored(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenant := uuid.New()
	id, _ := expiredWithSchedule(t, app, migrator, tenant)
	open := gate(t, migrator, `select 1 from resonans_app.documents where id = $1 for update`, id)
	restore := goUntilBlocked(t, migrator, 1, func() error {
		_, err := app.Restore(ctx, tenant, id, "")
		return err
	})
	var purged int
	purge := goUntilBlocked(t, migrator, 2, func() (err error) {
		purged, err = app.PurgeBin(ctx, tenant, time.Now().Add(time.Hour))
		return err
	})
	open()
	if err := <-restore; err != nil {
		t.Errorf("restore: %v", err)
	}
	if err := <-purge; err != nil || purged != 0 {
		t.Errorf("purge = %d, %v; want nothing purged", purged, err)
	}
	if d, err := app.Get(ctx, tenant, id); err != nil || d.IsDeleted() || d.Status != StatusDraft {
		t.Errorf("after both = %+v, %v; want the restored draft", d, err)
	}
	if h, err := app.History(ctx, tenant, id, HistoryPage{}); err != nil || len(h) < 2 {
		t.Errorf("history = %+v, %v; want it kept", h, err)
	}
}

func TestPostgresReschedulingTakesLocksInOrder(t *testing.T) {
	ctx := context.Background()
	app, migrator := stores(t)
	tenant := uuid.New()
	d := pgDraft(t, app, tenant, "page", genreName(0))
	due := time.Now().Add(time.Hour)
	if _, err := app.SetSchedule(ctx, tenant, d.ID, due); err != nil {
		t.Fatal(err)
	}
	// Reading the draft comes after the document's lock, so rescheduling stops here.
	open := gate(t, migrator, `lock table resonans_app.document_drafts in access exclusive mode`)
	later := due.Add(time.Hour)
	set := goUntilBlocked(t, migrator, 1, func() error {
		_, err := app.SetSchedule(ctx, tenant, d.ID, later)
		return err
	})
	run := goUntilBlocked(t, migrator, 2, func() error {
		_, err := app.RunDueSchedules(ctx, due.Add(time.Second), nil)
		return err
	})
	open()
	if err := <-set; err != nil {
		t.Errorf("reschedule: %v", err)
	}
	if err := <-run; err != nil {
		t.Errorf("planned publish during the reschedule: %v", err)
	}
	if sc, err := app.GetSchedule(ctx, tenant, d.ID); err != nil || sc.PublishAt.Sub(later).Abs() > time.Millisecond {
		t.Errorf("schedule = %+v, %v; want the new time", sc, err)
	}
}
