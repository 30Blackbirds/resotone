package activity

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/rls"
)

// Store is the entries, to read and to clean up. Writing one is Record, or
// MemoryStore.Record, in the change it is about.
type Store interface {
	// DeleteBefore removes at most limit entries older than before, the oldest
	// first, in every project and organisation, and returns how many. It
	// returns 0 while another process is removing entries.
	DeleteBefore(ctx context.Context, before time.Time, limit int) (int, error)
	// ReadProject is a page of a project's entries. An organisation's are read
	// with Read, in the transaction that checks who asks.
	ReadProject(ctx context.Context, q Query) (Page, error)
	// Publishes counts the publishes of a project between each of days and the
	// next one, so it answers one number fewer than there are days.
	Publishes(ctx context.Context, project uuid.UUID, days []time.Time) ([]int, error)
	// Exported writes the entry that somebody took a copy of the entries of a
	// project. Reading changes nothing, so this entry has no change to be with.
	Exported(ctx context.Context, project uuid.UUID) error
}

// PostgresStore is the Store production runs.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore wraps a pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var (
	_ Store = (*PostgresStore)(nil)
	_ Store = (*MemoryStore)(nil)
)

// DeleteBefore is one transaction. An advisory lock keeps two processes from
// the same rows: locking the rows themselves needs a policy for update, and an
// entry has none.
func (s *PostgresStore) DeleteBefore(ctx context.Context, before time.Time, limit int) (int, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.activity_sweep", "on"); err != nil {
			return err
		}
		var mine bool
		if err := tx.QueryRow(ctx, `select pg_try_advisory_xact_lock(hashtext('resonans_app.activity'))`).Scan(&mine); err != nil || !mine {
			return err
		}
		tag, err := tx.Exec(ctx, `delete from resonans_app.activity where id in
			(select id from resonans_app.activity where at < $1 order by at limit $2)`, before, limit)
		n = tag.RowsAffected()
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("activity: delete old entries: %w", err)
	}
	return int(n), nil
}

// MemoryStore is the dev and test Store. It is not persistent. The memory
// stores of the other packages record in it; a nil one records nothing.
type MemoryStore struct {
	mu   sync.Mutex
	rows []Row
	now  func() time.Time
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{now: time.Now} }

// Record is the package's Record for a memory store. Call it when the change is
// made: there is no transaction to roll back.
func (m *MemoryStore) Record(ctx context.Context, entries ...Entry) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range entries {
		if r, ok := e.row(ctx); ok {
			r.ID, r.At = uuid.New(), m.now().UTC()
			// Two entries can be made within one tick of the clock.
			if n := len(m.rows); n > 0 && !r.At.After(m.rows[n-1].At) {
				r.At = m.rows[n-1].At.Add(time.Microsecond)
			}
			m.rows = append(m.rows, r)
		}
	}
}

// Rows are the entries of the project or organisation place, oldest first.
func (m *MemoryStore) Rows(place uuid.UUID) []Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Row
	for _, r := range m.rows {
		if r.Project == place || r.Org == place {
			out = append(out, r)
		}
	}
	return out
}

// DeleteBefore implements Store. The rows are in the order of their time.
func (m *MemoryStore) DeleteBefore(_ context.Context, before time.Time, limit int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for n < len(m.rows) && n < limit && m.rows[n].At.Before(before) {
		n++
	}
	m.rows = slices.Delete(m.rows, 0, n)
	return n, nil
}
