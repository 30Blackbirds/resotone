package lists

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/rls"
)

// PostgresStore is the Store production runs. Every method is one transaction
// scoped to the tenant (app.tenant_id), so row level security holds it to the
// tenant's rows. A change to a list's entries first locks the list's row, so
// two changes to one list's order never interleave.
type PostgresStore struct {
	pool *pgxpool.Pool
	tx   pgx.Tx // set when the store works in the transaction of another
}

// NewPostgresStore wraps a pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

// InTx is the store in a transaction that is already scoped to the tenant: what
// it does is stored when that transaction is.
func InTx(tx pgx.Tx) *PostgresStore { return &PostgresStore{tx: tx} }

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) inTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	var err error
	if s.tx != nil {
		err = fn(s.tx)
	} else {
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := rls.Set(ctx, tx, "app.tenant_id", tenant.String()); err != nil {
				return err
			}
			return fn(tx)
		})
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

const listColumns = `l.id, l.name, l.label, l.created_at, l.updated_at,
	(select count(*) from resonans_app.list_entries e where e.list_id = l.id)`

func scanList(r pgx.Row) (List, error) {
	var l List
	err := r.Scan(&l.ID, &l.Name, &l.Label, &l.CreatedAt, &l.UpdatedAt, &l.Entries)
	if errors.Is(err, pgx.ErrNoRows) {
		return List{}, ErrNotFound
	}
	return l, err
}

// Every statement names the tenant as well as relying on row level security,
// so a role that bypasses it (a superuser in development) still cannot mix
// two projects' lists of the same name.

// lock locks a list's row for a change to it or its entries, and returns its id
// and names.
func lock(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, name string) (List, error) {
	l := List{Name: name}
	err := tx.QueryRow(ctx, `select id, label from resonans_app.lists where tenant_id = $1 and name = $2 for update`,
		tenant, name).Scan(&l.ID, &l.Label)
	if errors.Is(err, pgx.ErrNoRows) {
		return List{}, ErrNotFound
	}
	return l, err
}

// listID is a list's id without a lock, for reads.
func listID(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `select id from resonans_app.lists where tenant_id = $1 and name = $2`, tenant, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	return id, err
}

func touch(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update resonans_app.lists set updated_at = now() where id = $1`, id)
	return err
}

func (s *PostgresStore) Lists(ctx context.Context, tenant uuid.UUID) ([]List, error) {
	out := []List{}
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+listColumns+` from resonans_app.lists l
			where l.tenant_id = $1 order by lower(l.label), l.name`, tenant)
		if err != nil {
			return fmt.Errorf("lists: list: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (List, error) { return scanList(r) })
		return err
	})
	return out, err
}

func (s *PostgresStore) Get(ctx context.Context, tenant uuid.UUID, name string) (List, error) {
	var l List
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		if l, err = scanList(tx.QueryRow(ctx, `select `+listColumns+` from resonans_app.lists l
			where l.tenant_id = $1 and l.name = $2`, tenant, name)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select distinct k from resonans_app.list_entries e,
			jsonb_object_keys(e.names) as k where e.list_id = $1 order by k`, l.ID)
		if err != nil {
			return fmt.Errorf("lists: languages: %w", err)
		}
		l.Languages, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return l, err
}

func (s *PostgresStore) Create(ctx context.Context, tenant uuid.UUID, in NewList) (List, error) {
	var l List
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		l, err = scanList(tx.QueryRow(ctx, `insert into resonans_app.lists as l (tenant_id, name, label)
			values ($1, $2, $3) returning `+listColumns, tenant, in.Name, in.Label))
		if err != nil {
			return err
		}
		return activity.Record(ctx, tx, entry(activity.ListCreated, tenant, l))
	})
	return l, err
}

func (s *PostgresStore) Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (List, error) {
	var l List
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		was, err := lock(ctx, tx, tenant, name)
		if err != nil {
			return err
		}
		l, err = scanList(tx.QueryRow(ctx, `update resonans_app.lists as l set
			  name = coalesce($2, name), label = coalesce($3, label), updated_at = now()
			where l.tenant_id = $4 and l.name = $1 returning `+listColumns, name, p.Name, p.Label, tenant))
		if err != nil || (l.Name == was.Name && l.Label == was.Label) {
			return err
		}
		return activity.Record(ctx, tx, entry(activity.ListRenamed, tenant, l))
	})
	return l, err
}

func (s *PostgresStore) Delete(ctx context.Context, tenant uuid.UUID, name string) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		l, err := lock(ctx, tx, tenant, name)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from resonans_app.lists where id = $1`, l.ID); err != nil {
			return err
		}
		return activity.Record(ctx, tx, entry(activity.ListDeleted, tenant, l))
	})
}

// ordered numbers a list's entries from 0 in the list's order; search
// narrows it after numbering, so a found entry keeps its real place.
const ordered = `with o as (
	select value, names, (row_number() over (order by position, value))::int - 1 as idx
	from resonans_app.list_entries where list_id = $1)`

func scanEntries(rows pgx.Rows) ([]Entry, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := r.Scan(&e.Value, &e.Names, &e.Position)
		if e.Names == nil {
			e.Names = map[string]string{}
		}
		return e, err
	})
}

func (s *PostgresStore) Entries(ctx context.Context, tenant uuid.UUID, list string, q Query) (Page, error) {
	page := Page{Entries: []Entry{}}
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		id, err := listID(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		// Search is a substring: escape LIKE's own characters in it.
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q.Search) + "%"
		where := ` where ($2 = '' or value ilike $3 or exists (
			select 1 from jsonb_each_text(names) as n where n.value ilike $3))`
		if err := tx.QueryRow(ctx, ordered+` select count(*) from o`+where, id, q.Search, like).Scan(&page.Total); err != nil {
			return fmt.Errorf("lists: count entries: %w", err)
		}
		rows, err := tx.Query(ctx, ordered+` select value, names, idx from o`+where+
			` order by idx limit $4 offset $5`, id, q.Search, like, q.Limit, q.Offset)
		if err != nil {
			return fmt.Errorf("lists: entries: %w", err)
		}
		page.Entries, err = scanEntries(rows)
		return err
	})
	return page, err
}

func allEntries(ctx context.Context, tx pgx.Tx, id uuid.UUID) ([]Entry, error) {
	rows, err := tx.Query(ctx, ordered+` select value, names, idx from o order by idx`, id)
	if err != nil {
		return nil, fmt.Errorf("lists: entries: %w", err)
	}
	return scanEntries(rows)
}

func (s *PostgresStore) AllEntries(ctx context.Context, tenant uuid.UUID, list string) ([]Entry, error) {
	var out []Entry
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		id, err := listID(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		out, err = allEntries(ctx, tx, id)
		return err
	})
	return out, err
}

// next is the position after the list's last entry, and its number of entries.
func next(ctx context.Context, tx pgx.Tx, id uuid.UUID) (pos, n int, err error) {
	err = tx.QueryRow(ctx, `select coalesce(max(position) + 1, 0), count(*)
		from resonans_app.list_entries where list_id = $1`, id).Scan(&pos, &n)
	return pos, n, err
}

func insert(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID, e Entry, pos int) error {
	_, err := tx.Exec(ctx, `insert into resonans_app.list_entries (tenant_id, list_id, value, names, position)
		values ($1, $2, $3, $4, $5)`, tenant, id, e.Value, e.Names, pos)
	return err
}

func (s *PostgresStore) AddEntries(ctx context.Context, tenant uuid.UUID, list string, in []Entry) ([]Entry, error) {
	out := make([]Entry, 0, len(in))
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		l, err := lock(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		id := l.ID
		pos, n, err := next(ctx, tx, id)
		if err != nil {
			return err
		}
		for i, e := range in {
			if err := insert(ctx, tx, tenant, id, e, pos+i); err != nil {
				return err
			}
			out = append(out, cloneEntry(e, n+i))
		}
		if err := activity.Record(ctx, tx, counted(activity.ListEntriesAdded, tenant, l, len(in))); err != nil {
			return err
		}
		return touch(ctx, tx, id)
	})
	return out, err
}

func oneEntry(ctx context.Context, tx pgx.Tx, id uuid.UUID, value string) (Entry, error) {
	rows, err := tx.Query(ctx, ordered+` select value, names, idx from o where value = $2`, id, value)
	if err != nil {
		return Entry{}, fmt.Errorf("lists: entry: %w", err)
	}
	found, err := scanEntries(rows)
	if err != nil || len(found) == 0 {
		return Entry{}, cmp.Or(err, ErrNotFound)
	}
	return found[0], nil
}

func (s *PostgresStore) Entry(ctx context.Context, tenant uuid.UUID, list, value string) (Entry, error) {
	var e Entry
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		id, err := listID(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		e, err = oneEntry(ctx, tx, id, value)
		return err
	})
	return e, err
}

func (s *PostgresStore) UpdateEntry(ctx context.Context, tenant uuid.UUID, list, value string, p EntryPatch) (Entry, error) {
	var e Entry
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		l, err := lock(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		id := l.ID
		was, err := oneEntry(ctx, tx, id, value)
		if err != nil {
			return err
		}
		var names any
		if p.Names != nil {
			names = *p.Names
		}
		if _, err := tx.Exec(ctx, `update resonans_app.list_entries set
			  value = coalesce($3, value), names = coalesce($4::jsonb, names), updated_at = now()
			where list_id = $1 and value = $2`, id, value, p.Value, names); err != nil {
			return err
		}
		v := value
		if p.Value != nil {
			v = *p.Value
		}
		if e, err = oneEntry(ctx, tx, id, v); err != nil {
			return err
		}
		if e.Value != was.Value || !maps.Equal(e.Names, was.Names) {
			if err := activity.Record(ctx, tx, entry(activity.ListEntryUpdated, tenant, l)); err != nil {
				return err
			}
		}
		return touch(ctx, tx, id)
	})
	return e, err
}

func (s *PostgresStore) MoveEntry(ctx context.Context, tenant uuid.UUID, list, value string, to int) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		l, err := lock(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		id := l.ID
		all, err := allEntries(ctx, tx, id)
		if err != nil {
			return err
		}
		from := -1
		values := make([]string, len(all))
		for i, e := range all {
			values[i] = e.Value
			if e.Value == value {
				from = i
			}
		}
		if from < 0 {
			return ErrNotFound
		}
		values = moved(values, from, to)
		if values[from] == value {
			return nil
		}
		positions := make([]int32, len(values))
		for i := range positions {
			positions[i] = int32(i)
		}
		// Renumbering every entry keeps positions dense, so the next move or
		// add starts from a clean order.
		if _, err := tx.Exec(ctx, `update resonans_app.list_entries e set position = n.pos
			from unnest($2::text[], $3::int[]) as n(value, pos)
			where e.list_id = $1 and e.value = n.value and e.position <> n.pos`, id, values, positions); err != nil {
			return fmt.Errorf("lists: move: %w", err)
		}
		if err := activity.Record(ctx, tx, entry(activity.ListEntryMoved, tenant, l)); err != nil {
			return err
		}
		return touch(ctx, tx, id)
	})
}

func (s *PostgresStore) DeleteEntry(ctx context.Context, tenant uuid.UUID, list, value string) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		l, err := lock(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		id := l.ID
		tag, err := tx.Exec(ctx, `delete from resonans_app.list_entries where list_id = $1 and value = $2`, id, value)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := activity.Record(ctx, tx, entry(activity.ListEntryDeleted, tenant, l)); err != nil {
			return err
		}
		return touch(ctx, tx, id)
	})
}

func (s *PostgresStore) Put(ctx context.Context, tenant uuid.UUID, list string, plan func([]Entry) ([]Entry, error)) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		l, err := lock(ctx, tx, tenant, list)
		if err != nil {
			return err
		}
		id := l.ID
		have, err := allEntries(ctx, tx, id)
		if err != nil {
			return err
		}
		put, err := plan(have)
		if err != nil || len(put) == 0 {
			return err
		}
		values, names := make([]string, len(put)), make([]string, len(put))
		for i, e := range put {
			said, err := json.Marshal(e.Names)
			if err != nil {
				return fmt.Errorf("lists: encode names: %w", err)
			}
			values[i], names[i] = e.Value, string(said)
		}
		// One statement, whatever the number of rows. A value the list has keeps
		// its place.
		if _, err := tx.Exec(ctx, `insert into resonans_app.list_entries as e (tenant_id, list_id, value, names, position)
			select $1, $2, n.value, n.names::jsonb,
			       (select coalesce(max(position) + 1, 0) from resonans_app.list_entries where list_id = $2) + n.at - 1
			  from unnest($3::text[], $4::text[]) with ordinality as n(value, names, at)
			on conflict (tenant_id, list_id, value) do update set names = excluded.names, updated_at = now()`,
			tenant, id, values, names); err != nil {
			return fmt.Errorf("lists: import: %w", err)
		}
		if err := activity.Record(ctx, tx, counted(activity.ListImported, tenant, l, len(put))); err != nil {
			return err
		}
		return touch(ctx, tx, id)
	})
}

// pgxTx is pgx.Tx, named for the integration cells.
type pgxTx = pgx.Tx
