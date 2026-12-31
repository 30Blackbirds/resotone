package content

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
)

// What the stores write in Activity (US-R341). Both decide it here, from the
// document as it was and as it is.

// Subject is what an entry about a document is about.
type Subject struct {
	Title string
	// Global is the global component the document has the values of; zero for a
	// page.
	Global uuid.UUID
}

type plainAction = activity.Named[activity.None]

// ofGlobal is what an action on a page is called on a global component.
var ofGlobal = map[plainAction]plainAction{
	activity.DocumentDraftSaved:       activity.GlobalDraftSaved,
	activity.DocumentPublished:        activity.GlobalPublished,
	activity.DocumentChangesDiscarded: activity.GlobalChangesDiscarded,
	activity.DocumentVersionRestored:  activity.GlobalVersionRestored,
}

// subject is what an editor calls d.
func subject(ctx context.Context, d Document) Subject {
	if of := changeFrom(ctx).Subject; of != nil {
		return of(d)
	}
	return Subject{Title: d.Title}
}

// entry is a on d, called what an editor calls it.
func entry(ctx context.Context, a plainAction, d Document) activity.Entry {
	s := subject(ctx, d)
	if g, ok := ofGlobal[a]; ok && s.Global != uuid.Nil {
		return g.In(d.TenantID, s.Global, s.Title, activity.None{})
	}
	return a.In(d.TenantID, d.ID, s.Title, activity.None{})
}

// entries is one entry on d for each of list.
func entries(ctx context.Context, d Document, list ...plainAction) []activity.Entry {
	out := make([]activity.Entry, len(list))
	for i, a := range list {
		out[i] = entry(ctx, a, d)
	}
	return out
}

// edited is the document with the content the editor edits.
func (st editState) edited() Document {
	title, slug, body := st.current()
	return draftSaved(st.doc, title, slug, body)
}

// created is the action of a new document.
func (in CreateInput) created() plainAction {
	switch {
	case in.Copy:
		return activity.DocumentDuplicated
	case in.SavedDraft:
		return activity.DocumentDraftSaved
	}
	return activity.DocumentCreated
}

// saved is the actions of a save that made was into now, both as they are
// edited; content is the action of another title or body. A document that is
// only moved has another address too: that is the folder's, and one action.
func saved(content plainAction, was, now Document) []plainAction {
	var out []plainAction
	if was.Title != now.Title || !jsonEqual(was.Body, now.Body) {
		out = append(out, content)
	}
	_, before := SplitSlug(was.Slug)
	if _, after := SplitSlug(now.Slug); before != after {
		out = append(out, activity.DocumentSlugChanged)
	}
	if !sameFolder(was.FolderID, now.FolderID) {
		out = append(out, activity.DocumentMoved)
	}
	return out
}

// saves is the action of a draft's new title or body.
func (in DraftInput) saves() plainAction {
	if in.Rename {
		return activity.DocumentRenamed
	}
	return activity.DocumentDraftSaved
}

// answers is the action of an answer to a review.
func (in ReviewAnswer) answers() plainAction {
	if in.Approve {
		return activity.ReviewApproved
	}
	return activity.ReviewSentBack
}

// updated is the actions of an update that made was into now. An edit of a
// document that is live publishes it; its tags are live at once, so new tags
// alone publish nothing.
func (in UpdateInput) updated(was, now Document) []plainAction {
	content := activity.DocumentDraftSaved
	if now.Status == StatusPublished {
		content = activity.DocumentPublished
	}
	var out []plainAction
	if was.Type != now.Type || was.Title != now.Title || !jsonEqual(was.Body, now.Body) {
		out = append(out, content)
	}
	if !sameTags(was.Tags, now.Tags) {
		out = append(out, activity.DocumentTagsChanged)
	}
	return out
}

func sameTags(a, b []string) bool {
	return Document{Tags: a}.HasTags(b) && Document{Tags: b}.HasTags(a)
}

// record writes one entry on d for each of list, in the change's transaction.
func record(ctx context.Context, tx pgx.Tx, d Document, list ...plainAction) error {
	return activity.Record(ctx, tx, entries(ctx, d, list...)...)
}

// scheduled is ctx for a publish that editor planned; planner is the person
// that is, nil when that is not known.
func scheduled(ctx context.Context, editor string, planner *uuid.UUID) context.Context {
	c := changeFrom(ctx)
	c.Editor = editor
	who := activity.Actor{Kind: activity.BySchedule}
	if planner != nil {
		who.Person = *planner
	}
	return activity.WithActor(WithChange(ctx, c), who)
}

// SetActivity makes the in-memory store write its entries to log. Call it
// before the store is used; nil writes none.
func (s *MemoryStore) SetActivity(log *activity.MemoryStore) { s.log = log }

func (s *MemoryStore) mrecord(ctx context.Context, d Document, list ...plainAction) {
	s.log.Record(ctx, entries(ctx, d, list...)...)
}

func folderEntry(a plainAction, project uuid.UUID, f Folder) activity.Entry {
	return a.In(project, f.ID, f.Name, activity.None{})
}

// editedTx reads what the subject of each document of ids is read from, as the
// document is edited, the one longest in the bin first.
func editedTx(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Document, error) {
	rows, err := tx.Query(ctx, `select d.tenant_id, d.id, d.type, coalesce(dr.title, d.title), coalesce(dr.body, d.body)
		from resonans_app.documents d
		left join resonans_app.document_drafts dr on dr.tenant_id = d.tenant_id and dr.document_id = d.id
		where d.id = any($1) order by d.deleted_at, d.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("content: titles: %w", err)
	}
	docs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (d Document, err error) {
		err = row.Scan(&d.TenantID, &d.ID, &d.Type, &d.Title, &d.Body)
		return readDoc(ctx, d), err
	})
	if err != nil {
		return nil, fmt.Errorf("content: titles: %w", err)
	}
	return docs, nil
}

// TitleTx is what an entry about something on a document calls the document,
// read in the caller's transaction; "" when there is no such document.
func TitleTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	docs, err := editedTx(ctx, tx, []uuid.UUID{id})
	if err != nil || len(docs) == 0 {
		return "", err
	}
	return subject(ctx, docs[0]).Title, nil
}

// Title is TitleTx for the in-memory store.
func (s *MemoryStore) Title(ctx context.Context, tenantID, id uuid.UUID) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return ""
	}
	return subject(ctx, s.saved(ctx, d)).Title
}
