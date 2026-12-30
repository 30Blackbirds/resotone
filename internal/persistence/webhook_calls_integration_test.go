//go:build integration

package persistence

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testpg"
)

// 0059 on an installation that has webhooks: the last call is read from the
// log, a webhook that was never called has none, and the version before this
// one goes on writing deliveries.
func TestUpgradeKeepsTheLastCallOfAWebhook(t *testing.T) {
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0059")); err != nil {
		t.Fatalf("migrate to 0058: %v", err)
	}
	project, called, quiet := uuid.New(), uuid.New(), uuid.New()
	for _, target := range []uuid.UUID{called, quiet} {
		if _, err := pool.Exec(ctx, `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events)
			values ($1, $2, 'n', 'https://hooks.example.org/build', '{published}')`, target, project); err != nil {
			t.Fatal(err)
		}
	}
	// What the version before this one runs.
	const write = `with ev as (
		insert into resonans_app.webhook_events (id, tenant_id, event_type) values (gen_random_uuid(), $1, 'published') returning id)
		insert into resonans_app.webhook_deliveries (tenant_id, event_id, target_id, state, attempts, last_status, last_error, last_duration_ms, updated_at)
		select $1, ev.id, $2, $3, $4, $5, $6, $7, now() - make_interval(hours => $8) from ev`
	for _, row := range [][]any{
		{project, called, "succeeded", 1, 200, "", 12, 2},
		{project, called, "failed", 8, 502, "http 502", 12, 1},
		{project, called, "pending", 0, nil, "", nil, 0}, // waits, so it is no call
		{project, quiet, "pending", 0, nil, "", nil, 0},
	} {
		if _, err := pool.Exec(ctx, write, row...); err != nil {
			t.Fatal(err)
		}
	}
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) == 0 || applied[0] != "0059_webhook_calls.sql" {
		t.Fatalf("migrate = %v, %v; want 0059 and what came after it", applied, err)
	}
	var kept, none bool
	if err := pool.QueryRow(ctx, `select
		(select last_call->>'state' = 'failed' and (last_call->>'status')::int = 502 and (last_call->>'attempts')::int = 8
		   and last_call->>'error' = 'http 502' and (last_call->>'at')::timestamptz < now() - interval '30 minutes'
		 from resonans_app.webhook_targets where id = $1),
		(select last_call is null from resonans_app.webhook_targets where id = $2)`, called, quiet).Scan(&kept, &none); err != nil || !kept || !none {
		t.Errorf("the last call is kept = %v, none where there was none = %v, %v", kept, none, err)
	}
	if _, err := pool.Exec(ctx, write, project, quiet, "pending", 0, nil, "", nil, 0); err != nil {
		t.Errorf("the version before this one can no longer write: %v", err)
	}
}
