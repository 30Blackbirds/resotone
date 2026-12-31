// Package activity is the record of who changed what, in a project and in an
// organisation (US-R341).
//
// Every change writes one entry with Record, in the transaction that makes the
// change: a change that is rolled back leaves none, and an entry that cannot be
// written fails the change. An entry is built from an action in the one list
// (actions.go), which says what it may hold:
//
//	activity.Record(ctx, tx, activity.TagCreated.In(project, tag.ID, tag.Label, activity.None{}))
//
// So an unknown action, or a detail an action does not allow, does not compile.
// Titles and details are cut to size here, so their length never stops a
// change.
//
// An entry never holds the value of a field, the text of a comment, the name of
// a file, a secret, a webhook's address, or a person's name or email. A person
// is an id. Refused attempts are not entries.
//
// Who made the change comes from the context (actor.go).
//
// What a project uses, the other half of the Activity screen, is counted and
// read in usage*.go. It has nothing to do with the entries.
package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/rls"
)

// The longest title and text of a detail, in characters, and the most items in
// a detail that is a list. Longer ones are cut.
const (
	maxTitle  = 200
	maxDetail = 100
	maxList   = 20
)

// Entry is one change, ready for Record. Only an action makes one.
type Entry struct {
	def     *Definition
	place   uuid.UUID
	target  uuid.UUID
	title   string
	details json.RawMessage
}

// Row is an entry as it is stored.
type Row struct {
	ID uuid.UUID
	// Project or Org is set, never both: whose entry it is.
	Project, Org uuid.UUID
	At           time.Time
	// Person is who made the change, or planned it, or made the API key it was
	// made with. Zero when that is not known.
	Person     uuid.UUID
	Actor      ActorKind
	Action     string
	Kind       Kind
	TargetType string
	Target     uuid.UUID
	Title      string
	Details    json.RawMessage
}

func newEntry(def *Definition, place, target uuid.UUID, title string, details any) Entry {
	raw, err := json.Marshal(trimmed(details))
	if err != nil {
		// Not reachable: a test holds every detail to types that marshal.
		raw = json.RawMessage(`{}`)
	}
	return Entry{def: def, place: place, target: target, title: cut(title, maxTitle), details: raw}
}

// row is e as it is stored for a change made in ctx. The zero Entry, which no
// action made, has none: it is a mistake in the caller, which is logged and
// does not cost anybody their change.
func (e Entry) row(ctx context.Context) (Row, bool) {
	if e.def == nil {
		slog.ErrorContext(ctx, "activity_entry_without_action")
		return Row{}, false
	}
	if ctx.Value(quietKey{}) != nil {
		return Row{}, false
	}
	who := actorOf(ctx)
	r := Row{
		Person: who.Person, Actor: who.Kind, Action: e.def.Name, Kind: e.def.Kind,
		TargetType: e.def.TargetType, Target: e.target, Title: e.title, Details: e.details,
	}
	if e.def.Scope == InOrganisation {
		r.Org = e.place
	} else {
		r.Project = e.place
	}
	return r, true
}

// Execer is the part of a transaction Record uses; pgx.Tx is one.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Record writes the entries of one change, in their order and in one statement,
// in the caller's transaction, whose row security scope must be the entries'
// project or organisation (rls.Set).
func Record(ctx context.Context, tx Execer, entries ...Entry) error {
	var projects, orgs, people []*uuid.UUID
	var targets []uuid.UUID
	var actors, actions, kinds, types, titles, details []string
	for _, e := range entries {
		r, ok := e.row(ctx)
		if !ok {
			continue
		}
		projects, orgs, people = append(projects, orNull(r.Project)), append(orgs, orNull(r.Org)), append(people, orNull(r.Person))
		actors, actions, kinds = append(actors, string(r.Actor)), append(actions, r.Action), append(kinds, string(r.Kind))
		types, targets = append(types, r.TargetType), append(targets, r.Target)
		titles, details = append(titles, r.Title), append(details, string(r.Details))
	}
	if len(actions) == 0 {
		return nil
	}
	// Two rows can be written within one tick of the clock, so each is placed
	// after the one before it.
	if _, err := tx.Exec(ctx, `insert into resonans_app.activity
		(at, tenant_id, org_id, person_id, actor, action, kind, target_type, target_id, title, details)
		select clock_timestamp() + n * interval '1 microsecond', p, o, w, a, c, k, y, g, t, d::jsonb
		from unnest($1::uuid[], $2::uuid[], $3::uuid[], $4::text[], $5::text[], $6::text[], $7::text[], $8::uuid[], $9::text[], $10::text[])
			with ordinality as e(p, o, w, a, c, k, y, g, t, d, n) order by n`,
		projects, orgs, people, actors, actions, kinds, types, targets, titles, details); err != nil {
		return fmt.Errorf("activity: record %s: %w", strings.Join(slices.Compact(actions), ", "), err)
	}
	return nil
}

// RecordScoped is Record for a change in several projects and organisations. It
// writes the entries of each in the scope of that one alone, and leaves the last
// one's scope set, so it is the last thing a transaction does.
func RecordScoped(ctx context.Context, tx Execer, entries ...Entry) error {
	for len(entries) > 0 {
		first := entries[0]
		var here, rest []Entry
		for _, e := range entries {
			if e.scope() == first.scope() && e.place == first.place {
				here = append(here, e)
			} else {
				rest = append(rest, e)
			}
		}
		if err := rls.Set(ctx, tx, first.scope(), first.place.String()); err != nil {
			return err
		}
		if err := Record(ctx, tx, here...); err != nil {
			return err
		}
		entries = rest
	}
	return nil
}

// scope is the row security setting that names the place of e.
func (e Entry) scope() string {
	if e.def != nil && e.def.Scope == InOrganisation {
		return "app.org_id"
	}
	return "app.tenant_id"
}

func orNull(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// cut is s as Postgres can store it, at most limit characters long.
func cut(s string, limit int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}

// trimmed is a copy of the details struct d with every text cut to size.
func trimmed(d any) any {
	out := reflect.New(reflect.TypeOf(d)).Elem()
	out.Set(reflect.ValueOf(d))
	for i := range out.NumField() {
		switch f := out.Field(i); v := f.Interface().(type) {
		case string:
			f.SetString(cut(v, maxDetail))
		case []string:
			short := make([]string, 0, min(len(v), maxList))
			for _, s := range v[:min(len(v), maxList)] {
				short = append(short, cut(s, maxDetail))
			}
			f.Set(reflect.ValueOf(short))
		case []uuid.UUID:
			f.Set(reflect.ValueOf(v[:min(len(v), maxList)]))
		}
	}
	return out.Interface()
}
