package content

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The changes a store reports. All but the last are a change to what the
// delivery API serves:
//
//   - published: a document was published, or a published document was edited
//     (an edit of a published document is live at once).
//   - unpublished: a published document went back to a draft (rollback).
//   - deleted: a published document was put in the bin, or removed with its
//     component.
//   - draft_saved: a draft was saved (US-R130), also by a restored version.
//     Nothing visitors see changed.
const (
	EventPublished   = "published"
	EventUnpublished = "unpublished"
	EventDeleted     = "deleted"
	EventDraftSaved  = "draft_saved"
)

// Event is one such change. It names the document and holds none of its
// content: whoever is told re-reads the document through the API.
type Event struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Type       string
	DocType    string
	DocumentID uuid.UUID
	Slug       string
	// PreviousSlug is the address visitors had until this change, "" when it is
	// the same one.
	PreviousSlug string
	// Status is what the document is after the change: published, draft, changed
	// (published, with a newer draft) or deleted.
	Status string
	// Version is the document's version after the change.
	Version int
	// Locales are the languages the document has text in after the change.
	Locales []string
	// Editor identifies who made the change: Resotone's user id, or the token's
	// subject where there is no user record. Never a name or an email.
	Editor string
}

// Change is what a caller knows about a write that the store does not: who
// makes it, and how to read a document's languages and what Activity calls it
// (both need the schema).
type Change struct {
	Editor string
	// Person is who the change counts as made by when that is not Editor: the
	// person who made the API key that Editor names.
	Person  string
	Locales func(Document) []string
	// Subject is what an entry about the document is about; nil: its own title.
	Subject func(Document) Subject
}

type changeKey struct{}

// WithChange attaches c to ctx for the store calls made with it.
func WithChange(ctx context.Context, c Change) context.Context {
	return context.WithValue(ctx, changeKey{}, c)
}

func changeFrom(ctx context.Context) Change {
	c, _ := ctx.Value(changeKey{}).(Change)
	return c
}

// draftSaved is d as its draft now is: what a draft_saved event tells of.
func draftSaved(d Document, title, slug string, body json.RawMessage) Document {
	d.Title, d.Slug, d.Body = title, slug, body
	return d
}

// newEvent builds the event for d after a change of the given type. before is
// the document as it was.
func newEvent(ctx context.Context, typ string, before, d Document) Event {
	c := changeFrom(ctx)
	ev := Event{
		ID: uuid.New(), TenantID: d.TenantID, Type: typ, DocType: d.Type,
		DocumentID: d.ID, Slug: d.Slug, Status: statusAfter(typ, d), Version: d.Version, Editor: c.Editor, Locales: []string{},
	}
	if before.Status == StatusPublished && before.Slug != d.Slug {
		ev.PreviousSlug = before.Slug
	}
	if c.Locales != nil {
		if l := c.Locales(d); l != nil {
			ev.Locales = l
		}
	}
	return ev
}

// statusDeleted is the status an event gives a document that was put in the bin.
// It is never stored with the document, which keeps the one it had.
const statusDeleted = "deleted"

// statusAfter is what d is once the change is made.
func statusAfter(typ string, d Document) string {
	if typ == EventDeleted {
		return statusDeleted
	}
	return editorStatus(d.Status, typ == EventDraftSaved)
}

// Outbox receives the events of a PostgresStore INSIDE the transaction that
// makes the change, so the event is stored if and only if the change is. An
// error from Record rolls the change back.
type Outbox interface {
	Record(ctx context.Context, tx pgx.Tx, ev Event) error
}

// SetOutbox makes the store report its changes to o. Call it before the store
// is used; nil (the default) reports nothing.
func (s *PostgresStore) SetOutbox(o Outbox) { s.outbox = o }

func (s *PostgresStore) emit(ctx context.Context, tx pgx.Tx, typ string, before, d Document) error {
	return report(ctx, tx, s.outbox, typ, before, d)
}

func report(ctx context.Context, tx pgx.Tx, o Outbox, typ string, before, d Document) error {
	if o == nil {
		return nil
	}
	return o.Record(ctx, tx, newEvent(ctx, typ, before, d))
}

// SetOutbox makes the in-memory store report its changes to fn, called with
// the store's lock held: fn must not call the store. nil reports nothing.
func (s *MemoryStore) SetOutbox(fn func(context.Context, Event)) { s.outbox = fn }

func (s *MemoryStore) emit(ctx context.Context, typ string, before, d Document) {
	if s.outbox != nil {
		s.outbox(ctx, newEvent(ctx, typ, before, d))
	}
}
