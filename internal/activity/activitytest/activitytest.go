// Package activitytest reads the entries of Activity in tests.
package activitytest

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
)

// Rows are the entries of the project or organisation place, oldest first.
// admin is a pool that row level security does not hold.
func Rows(t testing.TB, admin *pgxpool.Pool, place uuid.UUID) []activity.Row {
	t.Helper()
	rows, err := admin.Query(context.Background(), `select id, coalesce(tenant_id, $2), coalesce(org_id, $2), at,
			coalesce(person_id, $2), actor, action, kind, target_type, target_id, title, details
		from resonans_app.activity where tenant_id = $1 or org_id = $1 order by at, id`, place, uuid.Nil)
	if err != nil {
		t.Fatalf("read the entries: %v", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[activity.Row])
	if err != nil {
		t.Fatalf("read the entries: %v", err)
	}
	return out
}
