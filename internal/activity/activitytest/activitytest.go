// Package activitytest reads the entries of Activity in tests.
package activitytest

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
)

// Rows are the entries of the project or organisation place, oldest first.
// admin is a pool that row level security does not hold.
func Rows(t testing.TB, admin *pgxpool.Pool, place uuid.UUID) []activity.Row {
	t.Helper()
	return rowsWhere(t, admin, ` where tenant_id = $2 or org_id = $2`, place)
}

// AllRows are the entries of every project and organisation, oldest first.
func AllRows(t testing.TB, admin *pgxpool.Pool) []activity.Row {
	t.Helper()
	return rowsWhere(t, admin, "")
}

func rowsWhere(t testing.TB, admin *pgxpool.Pool, where string, args ...any) []activity.Row {
	t.Helper()
	rows, err := admin.Query(context.Background(), `select id, coalesce(tenant_id, $1), coalesce(org_id, $1), at,
			coalesce(person_id, $1), actor, action, kind, target_type, target_id, title, details
		from resonans_app.activity`+where+` order by at, id`, append([]any{uuid.Nil}, args...)...)
	if err != nil {
		t.Fatalf("read the entries: %v", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[activity.Row])
	if err != nil {
		t.Fatalf("read the entries: %v", err)
	}
	return out
}

// Watch compares the entries that were written since it last looked.
type Watch struct {
	// Rows reads the entries of a project or an organisation, oldest first.
	Rows func(place uuid.UUID) []activity.Row
	// By is who has to have made the change of each entry.
	By   activity.Actor
	seen map[uuid.UUID]int
}

// New are the entries of place since the last call for it.
func (w *Watch) New(place uuid.UUID) []activity.Row {
	if w.seen == nil {
		w.seen = map[uuid.UUID]int{}
	}
	rows := w.Rows(place)
	fresh := rows[w.seen[place]:]
	w.seen[place] = len(rows)
	return fresh
}

// Expect fails the test unless the new entries of place are want, in order,
// each as Line writes it.
func (w *Watch) Expect(t testing.TB, what string, place uuid.UUID, want ...string) {
	t.Helper()
	fresh := w.New(place)
	got := make([]string, len(fresh))
	for i, r := range fresh {
		got[i] = Line(r)
		if r.Actor != w.By.Kind || r.Person != w.By.Person {
			t.Errorf("%s: %s is by %s %s, want %s %s", what, got[i], r.Actor, r.Person, w.By.Kind, w.By.Person)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: new entries\n got %q\nwant %q", what, got, want)
	}
}

// Line is an entry on one line: its action, its title and its details in the
// order of their names, each left out when there is none.
func Line(r activity.Row) string {
	s := r.Action
	if r.Title != "" {
		s += " " + r.Title
	}
	var details map[string]any
	if err := json.Unmarshal(r.Details, &details); err != nil {
		return s + " " + err.Error()
	}
	if len(details) > 0 {
		sorted, _ := json.Marshal(details) //nolint:errchkjson // it was JSON a moment ago
		s += " " + string(sorted)
	}
	return s
}

// OneTransaction makes each of changes while every transaction that wrote an
// entry fails when it commits, and checks that it left tables, and the entries,
// as they were: a change that is there was made outside the transaction of its
// entry. A change that succeeds wrote no entry. admin is a pool of the owner of
// the tables, which are named without their schema.
func OneTransaction(t *testing.T, admin *pgxpool.Pool, tables []string, changes map[string]func() error) {
	t.Helper()
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatalf("make commits fail: %v", err)
		}
	}
	state := func() (all []string) {
		t.Helper()
		for _, table := range append([]string{"activity"}, tables...) {
			var rows string
			if err := admin.QueryRow(ctx, `select coalesce(string_agg(r::text, E'\n' order by r::text), '') from resonans_app.`+
				pgx.Identifier{table}.Sanitize()+` r`).Scan(&rows); err != nil {
				t.Fatalf("read %s: %v", table, err)
			}
			all = append(all, table+": "+rows)
		}
		return all
	}
	exec(`create or replace function resonans_app.test_fail_commit() returns trigger language plpgsql as
		$$ begin raise exception 'the test fails this commit'; end $$;
		create constraint trigger test_fail_commit after insert on resonans_app.activity
		deferrable initially deferred for each row execute function resonans_app.test_fail_commit()`)
	defer exec(`drop trigger test_fail_commit on resonans_app.activity`)
	before := state()
	for name, change := range changes {
		if err := change(); err == nil {
			t.Fatalf("%s: the commit was to fail; it wrote no entry", name)
		} else if !strings.Contains(err.Error(), "the test fails this commit") {
			t.Errorf("%s failed before its commit: %v", name, err)
		}
		for i, now := range state() {
			if now != before[i] {
				t.Fatalf("%s is there without its entry:\n%s\nwas\n%s", name, now, before[i])
			}
		}
	}
}
