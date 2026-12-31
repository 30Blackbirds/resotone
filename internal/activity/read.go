package activity

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/rls"
)

const (
	// pageDays is how many days a page covers: the day of its newest entry and
	// the six before it. Days with nothing are skipped, not counted as a page.
	pageDays = 7
	// maxPage is the most entries read for one page, so that a very busy week
	// takes several.
	maxPage = 500
	// uploadGap is the longest time between two uploads of one row.
	uploadGap = 10 * time.Minute
)

// Place is whose entries are read, and which of them the reader may see.
type Place struct {
	scope Scope
	id    uuid.UUID
	sees  func(Audience) bool
}

// OfProject is a project's entries, for somebody with role in it.
func OfProject(project uuid.UUID, role auth.Role) Place {
	return Place{scope: InProject, id: project, sees: func(a Audience) bool { return a.Includes(role) }}
}

// OfOrganisation is an organisation's entries, for its owners and admins. The
// caller has checked that the reader is one.
func OfOrganisation(org uuid.UUID) Place {
	return Place{scope: InOrganisation, id: org, sees: func(a Audience) bool { return a == OrgAdmins }}
}

// Nothing is p for somebody who may see none of it.
func Nothing(p Place) Place {
	p.sees = func(Audience) bool { return false }
	return p
}

// Query asks for one page of the entries of a place, newest first.
type Query struct {
	Place Place
	// Kind keeps the entries of one kind; "" keeps all.
	Kind Kind
	// Person keeps the entries of one person; uuid.Nil keeps all.
	Person uuid.UUID
	// Before starts the page after the last entry of the one before it.
	Before *Cursor
	// Zone is where a day begins and ends; nil is UTC.
	Zone *time.Location
	// Each keeps every entry a row of its own, and a page as long as it can be
	// whatever days it covers: for a file, which nobody reads a week at a time.
	Each bool
}

// Page is one page of entries.
type Page struct {
	Rows []Group
	// Next is where the next page starts, nil when there is nothing older.
	Next *Cursor
}

// Group is one entry, or several that are read as one: the saves of a page in
// a row, or uploads close together. Row is the newest of them.
type Group struct {
	Row
	Count int
}

// Cursor is a position in the entries, newest first.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// String is the cursor as a client keeps it, which is not to be read there.
func (c Cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.At.UnixNano(), 10) + "." + c.ID.String()))
}

// ParseCursor reads what String wrote.
func ParseCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	at, id, _ := strings.Cut(string(raw), ".")
	ns, errAt := strconv.ParseInt(at, 10, 64)
	u, errID := uuid.Parse(id)
	if errors.Join(err, errAt, errID) != nil {
		return Cursor{}, errors.New("invalid cursor")
	}
	return Cursor{At: time.Unix(0, ns).UTC(), ID: u}, nil
}

// newestFirst orders entries as a page has them.
func newestFirst(a, b Row) int {
	if c := b.At.Compare(a.At); c != 0 {
		return c
	}
	return bytes.Compare(b.ID[:], a.ID[:])
}

// actions are the names of the actions q can answer with: those of its place
// and kind that the reader may see.
func (q *Query) actions() []string {
	var out []string
	for _, d := range registry {
		if d.Scope == q.Place.scope && q.Place.sees(d.See) && (q.Kind == "" || d.Kind == q.Kind) {
			out = append(out, d.Name)
		}
	}
	return out
}

// page makes the page out of the newest entries that q asks for, at most
// maxPage and one more. It ends at the first entry before the page's days,
// unless q wants each.
func (q *Query) page(rows []Row) Page {
	var p Page
	if len(rows) == 0 {
		return p
	}
	first := q.midnight(rows[0].At, 1-pageDays)
	n := 0
	for n < len(rows) && n < maxPage && (q.Each || !rows[n].At.Before(first)) {
		r := rows[n]
		r.Details = q.visible(r.Action, r.Details)
		if last := len(p.Rows) - 1; last >= 0 && !q.Each && q.together(rows[n-1], r) {
			g := &p.Rows[last]
			g.Count++
			if !bytes.Equal(g.Details, r.Details) {
				g.Details = json.RawMessage(`{}`) // several kinds of file
			}
		} else {
			p.Rows = append(p.Rows, Group{Row: r, Count: 1})
		}
		n++
	}
	if n < len(rows) {
		p.Next = &Cursor{At: rows[n-1].At, ID: rows[n-1].ID}
	}
	return p
}

// midnight is when the day of t begins in the zone of q, some days later.
func (q *Query) midnight(t time.Time, days int) time.Time {
	return Midnight(t, q.Zone, days)
}

// Midnight is when the day of t begins in zone (nil is UTC), some days later or,
// with a negative number, earlier.
func Midnight(t time.Time, zone *time.Location, days int) time.Time {
	if zone == nil {
		zone = time.UTC
	}
	y, m, d := t.In(zone).Date()
	return time.Date(y, m, d+days, 0, 0, 0, 0, zone)
}

// together reports whether an entry and the one before it are one row.
func (q *Query) together(newer, older Row) bool {
	if newer.Action != older.Action || newer.Person != older.Person || newer.Actor != older.Actor ||
		!q.midnight(newer.At, 0).Equal(q.midnight(older.At, 0)) {
		return false
	}
	switch newer.Action {
	case DocumentDraftSaved.Name(), GlobalDraftSaved.Name():
		return newer.Target == older.Target
	case MediaUploaded.Name():
		return newer.At.Sub(older.At) <= uploadGap
	}
	return false
}

// visible is the details of an action without those the reader may not see.
func (q *Query) visible(action string, details json.RawMessage) json.RawMessage {
	i := slices.IndexFunc(registry, func(d *Definition) bool { return d.Name == action })
	if i < 0 || !slices.ContainsFunc(registry[i].Details, func(d Detail) bool { return !q.Place.sees(d.See) }) {
		return details
	}
	var all map[string]json.RawMessage
	if json.Unmarshal(details, &all) != nil {
		return json.RawMessage(`{}`)
	}
	for _, d := range registry[i].Details {
		if !q.Place.sees(d.See) {
			delete(all, d.Name)
		}
	}
	out, err := json.Marshal(all)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return out
}

// Querier is the part of a transaction Read uses; pgx.Tx is one.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Read is one page of entries, in one statement, in the caller's transaction,
// whose row security scope must be the place's.
func Read(ctx context.Context, tx Querier, q Query) (Page, error) {
	actions := q.actions()
	if len(actions) == 0 {
		return Page{}, nil
	}
	column := "tenant_id"
	if q.Place.scope == InOrganisation {
		column = "org_id"
	}
	args := []any{q.Place.id, actions, maxPage + 1}
	where := column + " = $1 and action = any($2)"
	add := func(cond string, values ...any) {
		for _, v := range values {
			args = append(args, v)
			cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		where += " and " + cond
	}
	if q.Kind != "" {
		add("kind = ?", string(q.Kind))
	}
	if q.Person != uuid.Nil {
		add("person_id = ?", q.Person)
	}
	if q.Before != nil {
		add("(at, id) < (?, ?)", q.Before.At, q.Before.ID)
	}
	rows, err := tx.Query(ctx, `select id, at, coalesce(person_id, '00000000-0000-0000-0000-000000000000'), actor, action, kind,
		target_type, target_id, title, details from resonans_app.activity
		where `+where+` order by at desc, id desc limit $3`, args...)
	if err != nil {
		return Page{}, fmt.Errorf("activity: read: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Row, error) {
		var r Row
		if q.Place.scope == InOrganisation {
			r.Org = q.Place.id
		} else {
			r.Project = q.Place.id
		}
		err := row.Scan(&r.ID, &r.At, &r.Person, &r.Actor, &r.Action, &r.Kind, &r.TargetType, &r.Target, &r.Title, &r.Details)
		return r, err
	})
	if err != nil {
		return Page{}, fmt.Errorf("activity: read: %w", err)
	}
	return q.page(found), nil
}

// ReadProject implements Store.
func (s *PostgresStore) ReadProject(ctx context.Context, q Query) (Page, error) {
	var p Page
	err := s.inProject(ctx, q.Place.id, func(tx pgx.Tx) (err error) {
		p, err = Read(ctx, tx, q)
		return err
	})
	return p, err
}

// publishesSQL counts by the place of an entry among the days $2. The actions
// are spelled out for the index that has only them.
const publishesSQL = `select width_bucket(at, $2::timestamptz[]) - 1, count(*) from resonans_app.activity
	where tenant_id = $1 and action in ('document.published', 'global.published') and at >= $3 and at < $4
	group by 1`

// Publishes implements Store.
func (s *PostgresStore) Publishes(ctx context.Context, project uuid.UUID, days []time.Time) ([]int, error) {
	counts := make([]int, len(days)-1)
	err := s.inProject(ctx, project, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, publishesSQL, project, days, days[0], days[len(days)-1])
		if err != nil {
			return err
		}
		var day, n int
		_, err = pgx.ForEachRow(rows, []any{&day, &n}, func() error {
			counts[day] = n
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("activity: publishes: %w", err)
	}
	return counts, nil
}

// Exported implements Store.
func (s *PostgresStore) Exported(ctx context.Context, project uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", project.String()); err != nil {
			return err
		}
		var name string
		if err := tx.QueryRow(ctx, `select name from resonans_app.projects where id = $1`, project).Scan(&name); err != nil {
			return fmt.Errorf("activity: read the project: %w", err)
		}
		return Record(ctx, tx, ActivityExported.In(project, project, name, None{}))
	})
}

func (s *PostgresStore) inProject(ctx context.Context, project uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", project.String()); err != nil {
			return err
		}
		return fn(tx)
	})
}

// ReadProject implements Store.
func (m *MemoryStore) ReadProject(_ context.Context, q Query) (Page, error) {
	actions := q.actions()
	rows := slices.DeleteFunc(m.Rows(q.Place.id), func(r Row) bool {
		return !slices.Contains(actions, r.Action) || (q.Person != uuid.Nil && r.Person != q.Person) ||
			(q.Before != nil && newestFirst(Row{ID: q.Before.ID, At: q.Before.At}, r) >= 0)
	})
	slices.SortFunc(rows, newestFirst)
	return q.page(rows[:min(len(rows), maxPage+1)]), nil
}

// Publishes implements Store.
func (m *MemoryStore) Publishes(_ context.Context, project uuid.UUID, days []time.Time) ([]int, error) {
	counts := make([]int, len(days)-1)
	for _, r := range m.Rows(project) {
		if r.Action != DocumentPublished.Name() && r.Action != GlobalPublished.Name() {
			continue
		}
		for i := range counts {
			if !r.At.Before(days[i]) && r.At.Before(days[i+1]) {
				counts[i]++
			}
		}
	}
	return counts, nil
}

// Exported implements Store. The names of projects are not kept in memory.
func (m *MemoryStore) Exported(ctx context.Context, project uuid.UUID) error {
	m.Record(ctx, ActivityExported.In(project, project, "", None{}))
	return nil
}
