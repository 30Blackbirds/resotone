package comments

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/content"
)

// What the stores write in Activity (US-R341): which comment on which page,
// never its words. A comment that sends a page back writes nothing here: the
// review's own entry says it.

type action = activity.Named[activity.Comment]

func added(c Comment) action {
	if c.ParentID != nil {
		return activity.CommentReplied
	}
	return activity.CommentCreated
}

func resolves(resolved bool) action {
	if resolved {
		return activity.CommentResolved
	}
	return activity.CommentReopened
}

func record(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, a action, doc, id uuid.UUID) error {
	title, err := content.TitleTx(ctx, tx, doc)
	if err != nil {
		return err
	}
	return activity.Record(ctx, tx, a.In(tenant, doc, title, activity.Comment{Comment: id}))
}

// SetActivity makes the in-memory store write its entries to log; title is what
// an entry calls a document. Call it before the store is used.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore, title func(ctx context.Context, tenant, documentID uuid.UUID) string) {
	m.log, m.title = log, title
}

func (m *MemoryStore) record(ctx context.Context, tenant uuid.UUID, a action, doc, id uuid.UUID) {
	if m.log != nil {
		m.log.Record(ctx, a.In(tenant, doc, m.title(ctx, tenant, doc), activity.Comment{Comment: id}))
	}
}
