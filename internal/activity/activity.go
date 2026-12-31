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
package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// The longest title and text of a detail, in characters, and the most texts in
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

// Record writes e in the caller's transaction, whose row security scope must be
// e's project or organisation (rls.Set).
func Record(ctx context.Context, tx Execer, e Entry) error {
	r, ok := e.row(ctx)
	if !ok {
		return nil
	}
	if _, err := tx.Exec(ctx, `insert into resonans_app.activity
		(tenant_id, org_id, person_id, actor, action, kind, target_type, target_id, title, details)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		orNull(r.Project), orNull(r.Org), orNull(r.Person), r.Actor, r.Action, r.Kind, r.TargetType, r.Target, r.Title, r.Details); err != nil {
		return fmt.Errorf("activity: record %s: %w", r.Action, err)
	}
	return nil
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
		}
	}
	return out.Interface()
}
