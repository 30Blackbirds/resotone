//go:build integration

package comments

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func TestPostgresActivity(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, dsn, "comments_it_app")
	s := NewPostgresStore(app)
	rows := func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, pool, place) }
	runActivityContract(t, s, content.NewPostgresStore(app), &activitytest.Watch{Rows: rows})

	tenant := uuid.New()
	c, err := s.Add(ctx, tenant, New{DocumentID: uuid.New(), Text: "a"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Add(ctx, tenant, New{DocumentID: c.DocumentID, ParentID: &c.ID, Text: "b"})
	if err != nil {
		t.Fatal(err)
	}
	activitytest.OneTransaction(t, pool, []string{"document_comments"}, map[string]func() error{
		"add":            func() error { _, err := s.Add(ctx, tenant, New{DocumentID: c.DocumentID, Text: "c"}); return err },
		"edit":           func() error { _, err := s.Edit(ctx, tenant, c.ID, Edit{Text: "c"}); return err },
		"resolve":        func() error { _, err := s.SetResolved(ctx, tenant, c.ID, true, ""); return err },
		"delete":         func() error { return s.Delete(ctx, tenant, r.ID) },
		"empty a thread": func() error { return s.Delete(ctx, tenant, c.ID) },
	})

	// The comment that sends a page back is told by the review's own entry.
	before := len(rows(tenant))
	if err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		_, err := s.AddTx(ctx, tx, tenant, New{DocumentID: c.DocumentID, Text: "d"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if now := len(rows(tenant)); now != before {
		t.Errorf("a review's comment wrote %d entries", now-before)
	}
}
