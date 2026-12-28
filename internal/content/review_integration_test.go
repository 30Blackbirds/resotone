//go:build integration

package content

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// The review contract as the app role: the triggers of migrations/0054 count
// the changes, and the reviews are isolated by their policy alone.
func TestPostgresReviewContract(t *testing.T) {
	runReviewContract(t, func(t *testing.T) reviewWorld {
		app, migrator := stores(t)
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := migrator.pool.Exec(context.Background(), q, args...); err != nil {
				t.Fatal(err)
			}
		}
		exec(`insert into resonans_app.components (id, tenant_id, name, kind, fields) values ($1, $2, $3, 'global', '[]')`, uuid.New(), tenantE, globalType)
		return reviewWorld{T: t, s: app, require: func(on bool) {
			exec(`insert into resonans_app.tenant_settings (tenant_id, approval_required) values ($1, $2)
				on conflict (tenant_id) do update set approval_required = excluded.approval_required`, tenantE, on)
		}}
	})
}

// The version before this one runs beside it for a while. It sets no actor and
// knows no review, and its writes end an approval all the same.
func TestPostgresAnOlderVersionEndsAnApproval(t *testing.T) {
	app, migrator := stores(t)
	w := reviewWorld{T: t, s: app}
	never, live := w.approved(w.page("a").ID), w.approved(w.published("b", true).ID)
	for q, id := range map[string]uuid.UUID{
		`update resonans_app.documents set body = '{"h":"old"}' where id = $1`:                never.ID,
		`update resonans_app.document_drafts set body = '{"h":"old"}' where document_id = $1`: live.ID,
	} {
		if _, err := migrator.pool.Exec(context.Background(), q, id); err != nil {
			t.Fatal(err)
		}
		if r := w.read(id).Review; r == nil || !r.Changed {
			t.Errorf("after %s: review = %+v", q, r)
		}
	}
}
