// Package components keeps each project's content model: its components and
// their fields, stored in the database and edited in Studio (redesign PR 3).
// The Service holds the rules of a change (names, kinds, what a change may do
// to stored documents); a Store keeps the rows, in Postgres under row level
// security or in memory for dev and tests. Registries turns the rows into the
// per-project schema.Registry that every reader of documents uses.
package components

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Errors a change can end in. httpapi maps them to status codes.
var (
	ErrNotFound = errors.New("components: component not found")
	// ErrNameTaken: another component of the project has the name.
	ErrNameTaken = errors.New("components: the name is already used")
	// ErrStale: the component changed since the version the save named.
	ErrStale = errors.New("components: the component changed since you read it")
	// ErrKindChange: a component's kind is fixed after create (US-R205).
	ErrKindChange = errors.New("components: the kind of a component cannot be changed")
	// ErrFieldTaken: the component already has a field of that name, active
	// or removed (a removed one is restored instead).
	ErrFieldTaken = errors.New("components: the component already has a field of that name")
	// ErrFieldNotFound: no field of that name (or not a removed one, on restore).
	ErrFieldNotFound = errors.New("components: field not found")
	// ErrCondition: a field another field's "Show only when" names cannot
	// be deleted before that is changed (US-R243). See ConditionError.
	ErrCondition = errors.New("components: another field is shown only when this one is filled in")
	// ErrNotNavigation: only a navigation is removed with what it holds; any
	// other component is deleted when nothing uses it (US-R153, US-R204).
	ErrNotNavigation = errors.New("components: the component is not a navigation")
	// ErrFieldDropped: a save left out an existing field. Fields are deleted
	// one at a time with Delete field, which keeps their values.
	ErrFieldDropped = errors.New("components: a save cannot leave out a field; delete it with Delete field")
)

// Store keeps a project's components. Change runs fn in one transaction: a
// change to the model and the rewrite of stored documents it causes are
// atomic (US-R203, US-R218).
type Store interface {
	List(ctx context.Context, project uuid.UUID) ([]schema.Component, error)
	Change(ctx context.Context, project uuid.UUID, fn func(Tx) error) error
}

// Held says how many documents hold a component: as the document itself,
// anywhere inside one, and either way.
type Held struct{ AsDocument, Inside, Either int }

// Tx is one transaction of a Store, scoped to one project.
type Tx interface {
	// Components lists the project's components, oldest first.
	Components() ([]schema.Component, error)
	// Insert stores a new component at version 1. ErrNameTaken if the
	// database's unique index refuses it.
	Insert(c schema.Component) (schema.Component, error)
	// Update stores c (by c.ID) if its stored version is ifVersion, and bumps
	// the version. ErrStale otherwise, ErrNotFound if it is gone.
	Update(c schema.Component, ifVersion int) (schema.Component, error)
	// Delete removes a component.
	Delete(id uuid.UUID) error
	// PurgeType removes every document of a type for good, in the bin or not,
	// with its draft, history and planned publish (content.PurgeType).
	PurgeType(docType string) error
	// Lock keeps documents from being written until the transaction ends, so
	// what is read of them here is what is changed (content.LockModel). A
	// change of the model takes it first.
	Lock() error
	// Lists are the project's lists in this transaction; nil when the store has
	// none, and then what a field takes from a list is not checked.
	Lists() lists.Store
	// Record writes what the change did in Activity (US-R341). The entries are
	// there when the change is.
	Record(entries ...activity.Entry) error
	// Bodies runs fn over every document body of the project, live, in the
	// bin, in drafts and, when history is asked for, in history, and stores
	// the ones it changes.
	Bodies(history bool, fn content.BodyVisitor) error
	// Current runs fn over the bodies documents have now, live or in the bin,
	// and their unpublished drafts, never the history. docType limits it to
	// documents of one type; "" is all of them.
	Current(docType string, fn func(content.Body) error) error
	// Held counts the documents that hold each component, by its name, over
	// the same bodies as Current.
	Held() (map[string]Held, error)
	// RenameType moves documents of type from to type to, and the type's
	// entry in the project's enabled types.
	RenameType(from, to string) error
	// MoveSingleton follows the rename of a global component, after
	// RenameType and before Update: its document and draft get the slug of the
	// new name, and when it is live the old name is kept as the component's
	// LiveName until it is published again.
	MoveSingleton(from, to string) error
}

// Ensure adds the components of cs that the project does not have yet (same
// name and kind), in one transaction, and returns how many it added. The dev
// seed uses it to give its project the model its content needs.
func Ensure(ctx context.Context, st Store, project uuid.UUID, cs []schema.Component) (int, error) {
	added := 0
	err := st.Change(ctx, project, func(tx Tx) error {
		have, err := tx.Components()
		if err != nil {
			return err
		}
		for _, c := range cs {
			exists := false
			for _, h := range have {
				if h.Name == c.Name && h.Kind == c.Kind {
					exists = true
					break
				}
			}
			if exists {
				continue
			}
			c, err := tx.Insert(c)
			if err != nil {
				return err
			}
			if err := tx.Record(created(project, c)); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	return added, err
}
