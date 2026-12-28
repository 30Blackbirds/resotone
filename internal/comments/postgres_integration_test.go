//go:build integration

// The comment store against a real Postgres, as a role WITHOUT bypassrls
// (testpg.AppPool), so the tenant policy is what keeps tenants apart.
package comments

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func TestPostgresContract(t *testing.T) {
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "comments_it_app"))
	runContract(t, func(*testing.T) Store { return app }, func(t *testing.T, tenant, doc uuid.UUID, in bool) {
		if _, err := pool.Exec(context.Background(), `insert into resonans_app.documents (id, tenant_id, type, slug, title, deleted_at)
			values ($1, $2, 'page', gen_random_uuid()::text, 'x', case when $3 then now() end)
			on conflict (id) do update set deleted_at = excluded.deleted_at`, doc, tenant, in); err != nil {
			t.Fatal(err)
		}
	})
}

// A deleted comment's words, author and mentions are nowhere in its row, and
// the database refuses a row that says it is deleted and still has them.
func TestADeletedCommentLeavesNothingInTheDatabase(t *testing.T) {
	ctx := context.Background()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	s := NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "comments_it_app"))
	tenant, doc, author, who := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	words := testfake.Text(0)
	root, err := s.Add(ctx, tenant, New{DocumentID: doc, Text: words, Author: author.String(), Mentions: []uuid.UUID{who}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(ctx, tenant, New{DocumentID: doc, ParentID: &root.ID, Text: testfake.Text(1), Author: "u2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, tenant, root.ID); err != nil {
		t.Fatal(err)
	}
	var row string
	if err := pool.QueryRow(ctx, `select to_jsonb(c)::text from resonans_app.document_comments c where id = $1`, root.ID).Scan(&row); err != nil {
		t.Fatal(err)
	}
	for _, left := range []string{words, author.String(), who.String()} {
		if strings.Contains(row, left) {
			t.Errorf("the row still has %q: %s", left, row)
		}
	}
	if _, err := pool.Exec(ctx, `update resonans_app.document_comments set body = 'x' where id = $1`, root.ID); err == nil {
		t.Error("the database took a deleted comment with a text")
	}
}

// A reply and the deletion of what it answers at the same time: the thread is
// kept, or the reply is refused; never a reply to nothing.
func TestReplyingWhileTheCommentIsDeleted(t *testing.T) {
	ctx := context.Background()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	s := NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "comments_it_app"))
	for range 25 {
		tenant, doc := uuid.New(), uuid.New()
		root, err := s.Add(ctx, tenant, New{DocumentID: doc, Text: "a", Author: "u1"})
		if err != nil {
			t.Fatal(err)
		}
		replied := make(chan error)
		go func() {
			_, err := s.Add(ctx, tenant, New{DocumentID: doc, ParentID: &root.ID, Text: "b", Author: "u2"})
			replied <- err
		}()
		if err := s.Delete(ctx, tenant, root.ID); err != nil {
			t.Fatal(err)
		}
		err = <-replied
		left, _ := s.List(ctx, tenant, doc)
		if (err == nil && len(left) != 2) || (err != nil && (!errors.Is(err, ErrNotFound) || len(left) != 0)) {
			t.Fatalf("reply = %v, left = %+v", err, left)
		}
	}
}
