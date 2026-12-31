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

// UsageMonths is how many months a day of usage is kept: enough to compare
// twelve with the twelve before.
const UsageMonths = 25

// UsageDay is what a project used on one day (DayOf).
type UsageDay struct {
	Day time.Time
	Tally
	// Stored is the bytes in Media as last measured that day, or nil.
	Stored *int64
}

// UsageStore keeps the usage of projects by day.
type UsageStore interface {
	// Add adds t to the project's day. A project that is gone has no days, and
	// is no error.
	Add(ctx context.Context, project uuid.UUID, day time.Time, t Tally) error
	// Measure says how much the project stores on day, today, and removes its
	// days older than UsageMonths.
	Measure(ctx context.Context, project uuid.UUID, day time.Time, stored int64) error
	// Days are the project's days from and to these, the first one first, and
	// the first day of all that there is, or nil.
	Days(ctx context.Context, project uuid.UUID, from, to time.Time) ([]UsageDay, *time.Time, error)
}

var (
	_ UsageStore = (*PostgresUsage)(nil)
	_ UsageStore = (*MemoryUsage)(nil)
)

// PostgresUsage is the UsageStore production runs.
type PostgresUsage struct{ pool *pgxpool.Pool }

// NewPostgresUsage wraps a pool.
func NewPostgresUsage(pool *pgxpool.Pool) *PostgresUsage { return &PostgresUsage{pool: pool} }

func (s *PostgresUsage) inProject(ctx context.Context, project uuid.UUID, what string, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", project.String()); err != nil {
			return err
		}
		return fn(tx)
	})
	if err != nil {
		return fmt.Errorf("usage: %s: %w", what, err)
	}
	return nil
}

// Add adds to the row, so several server processes add up.
func (s *PostgresUsage) Add(ctx context.Context, project uuid.UUID, day time.Time, t Tally) error {
	return s.inProject(ctx, project, "add", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into resonans_app.usage_daily as u (tenant_id, day, requests, sent)
			select id, $2, $3, $4 from resonans_app.projects where id = $1
			on conflict (tenant_id, day) do update set requests = u.requests + excluded.requests, sent = u.sent + excluded.sent`,
			project, day, t.Requests, t.Sent)
		return err
	})
}

// Measure implements UsageStore.
func (s *PostgresUsage) Measure(ctx context.Context, project uuid.UUID, day time.Time, stored int64) error {
	return s.inProject(ctx, project, "measure", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into resonans_app.usage_daily (tenant_id, day, stored)
			select id, $2, $3 from resonans_app.projects where id = $1
			on conflict (tenant_id, day) do update set stored = excluded.stored`, project, day, stored); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `delete from resonans_app.usage_daily where tenant_id = $1 and day < $2`, project, usageKeptFrom(day))
		return err
	})
}

// Days implements UsageStore.
func (s *PostgresUsage) Days(ctx context.Context, project uuid.UUID, from, to time.Time) (days []UsageDay, first *time.Time, err error) {
	err = s.inProject(ctx, project, "read", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select min(day) from resonans_app.usage_daily where tenant_id = $1`, project).Scan(&first); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select day, requests, sent, stored from resonans_app.usage_daily
			where tenant_id = $1 and day between $2 and $3 order by day`, project, from, to)
		if err != nil {
			return err
		}
		days, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (d UsageDay, err error) {
			return d, r.Scan(&d.Day, &d.Requests, &d.Sent, &d.Stored)
		})
		return err
	})
	return days, first, err
}

// usageKeptFrom is the first day that is kept on today.
func usageKeptFrom(today time.Time) time.Time { return firstOfMonth(today).AddDate(0, -UsageMonths, 0) }

// MemoryUsage is the dev and test UsageStore. It is not persistent.
type MemoryUsage struct {
	mu   sync.Mutex
	days map[uuid.UUID][]UsageDay // the first one first
}

// NewMemoryUsage returns an empty store.
func NewMemoryUsage() *MemoryUsage { return &MemoryUsage{days: map[uuid.UUID][]UsageDay{}} }

// on changes the project's day, which it makes when there is none.
func (m *MemoryUsage) on(project uuid.UUID, day time.Time, change func(*UsageDay)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	days := m.days[project]
	i, found := slices.BinarySearchFunc(days, day, func(d UsageDay, t time.Time) int { return d.Day.Compare(t) })
	if !found {
		days = slices.Insert(days, i, UsageDay{Day: day})
	}
	change(&days[i])
	m.days[project] = days
}

// Add implements UsageStore.
func (m *MemoryUsage) Add(_ context.Context, project uuid.UUID, day time.Time, t Tally) error {
	m.on(project, day, func(d *UsageDay) { d.Tally = d.plus(t) })
	return nil
}

// Measure implements UsageStore.
func (m *MemoryUsage) Measure(_ context.Context, project uuid.UUID, day time.Time, stored int64) error {
	m.on(project, day, func(d *UsageDay) { d.Stored = &stored })
	m.mu.Lock()
	defer m.mu.Unlock()
	m.days[project] = slices.DeleteFunc(m.days[project], func(d UsageDay) bool { return d.Day.Before(usageKeptFrom(day)) })
	return nil
}

// Days implements UsageStore.
func (m *MemoryUsage) Days(_ context.Context, project uuid.UUID, from, to time.Time) ([]UsageDay, *time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := m.days[project]
	if len(all) == 0 {
		return nil, nil, nil
	}
	first := all[0].Day
	return slices.DeleteFunc(slices.Clone(all), func(d UsageDay) bool { return d.Day.Before(from) || d.Day.After(to) }), &first, nil
}
