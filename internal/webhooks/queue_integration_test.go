//go:build integration

package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

func pgQueue(t *testing.T) (queueUnderTest, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	svc, app, admin := pgService(t)
	q := NewPostgresQueue(app)
	svc.SetQueue(q)
	return queueUnderTest{
		Queue: q, svc: svc,
		// As the content store calls it: inside a transaction that has the
		// tenant set.
		record: func(t *testing.T, ev content.Event) {
			t.Helper()
			ctx := context.Background()
			tx, err := app.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", ev.TenantID.String()); err != nil {
				t.Fatal(err)
			}
			if err := q.Record(ctx, tx, ev); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		},
		test: q.EnqueueTest,
		age: func(t *testing.T, tenant uuid.UUID, d time.Duration) {
			t.Helper()
			if _, err := admin.Exec(context.Background(),
				`update resonans_app.webhook_events set occurred_at = occurred_at - make_interval(secs => $2) where tenant_id = $1`,
				tenant, d.Seconds()); err != nil {
				t.Fatal(err)
			}
		},
		later: func(t *testing.T, tenant uuid.UUID, d time.Duration) {
			t.Helper()
			for _, sql := range []string{
				`update resonans_app.webhook_deliveries set next_attempt_at = next_attempt_at - make_interval(secs => $2),
				   created_at = created_at - make_interval(secs => $2) where tenant_id = $1`,
				`update resonans_app.webhook_targets set bundled_at = bundled_at - make_interval(secs => $2),
				   manual_at = manual_at - make_interval(secs => $2) where tenant_id = $1`,
			} {
				if _, err := admin.Exec(context.Background(), sql, tenant, d.Seconds()); err != nil {
					t.Fatal(err)
				}
			}
		},
		due: func(t *testing.T, tenant uuid.UUID) {
			t.Helper()
			if _, err := admin.Exec(context.Background(),
				`update resonans_app.webhook_deliveries set next_attempt_at = now() where tenant_id = $1`, tenant); err != nil {
				t.Fatal(err)
			}
		},
	}, app, admin
}

func TestPostgresQueue(t *testing.T) {
	q, _, _ := pgQueue(t)
	runQueueCases(t, q)
	runCallCases(t, q)
}

// An event nobody asked for stores nothing at all.
func TestPostgresRecordStoresNothingWithoutATarget(t *testing.T) {
	ctx := context.Background()
	q, _, admin := pgQueue(t)
	tenant := uuid.New()
	mustTarget(t, q.svc, tenant, func(in *Input) { in.Events = []string{EventDeleted} })
	q.record(t, changeEvent(tenant, EventPublished, "post"))
	var events, deliveries int
	_ = admin.QueryRow(ctx, `select count(*) from resonans_app.webhook_events where tenant_id = $1`, tenant).Scan(&events)
	_ = admin.QueryRow(ctx, `select count(*) from resonans_app.webhook_deliveries where tenant_id = $1`, tenant).Scan(&deliveries)
	if events != 0 || deliveries != 0 {
		t.Fatalf("an unwanted event left %d event rows and %d deliveries", events, deliveries)
	}
	q.record(t, changeEvent(tenant, EventDeleted, "post")) // control: a wanted one is stored
	_ = admin.QueryRow(ctx, `select count(*) from resonans_app.webhook_events where tenant_id = $1`, tenant).Scan(&events)
	if events != 1 {
		t.Fatalf("control: a wanted event left %d event rows", events)
	}
}

// The real path: a document published through the content store, on the app
// role, leaves a pending delivery in the same transaction, and the dispatcher
// sends it.
func TestPublishThroughTheContentStoreIsDelivered(t *testing.T) {
	for name, in := range map[string]content.CreateInput{
		"a document":       {Type: "post", Slug: "hello", Title: "Hello"},
		"a global setting": {Type: "site", Slug: schema.SingletonSlug("site"), Title: "Hello"}, // US-R155
	} {
		t.Run(name, func(t *testing.T) { publishIsDelivered(t, in) })
	}
}

func publishIsDelivered(t *testing.T, in content.CreateInput) {
	t.Helper()
	ctx := context.Background()
	q, app, admin := pgQueue(t)
	docs := content.NewPostgresStore(app)
	docs.SetOutbox(q.Queue.(*PostgresQueue))
	tenant := uuid.New()
	target := mustTarget(t, q.svc, tenant, func(in *Input) { in.Secret = ptr("signing-value-for-tests-wxyz") })

	change := content.WithChange(ctx, content.Change{Editor: "user-1", Locales: func(content.Document) []string { return []string{"da", "en"} }})
	in.Body = json.RawMessage(`{"secret-looking":"BODY-TEXT-MUST-NOT-LEAVE"}`)
	doc, err := docs.Create(change, tenant, in)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	_ = admin.QueryRow(ctx, `select count(*) from resonans_app.webhook_deliveries where tenant_id = $1`, tenant).Scan(&n)
	if n != 0 {
		t.Fatalf("creating a draft queued %d deliveries", n)
	}
	published, err := docs.Publish(change, tenant, doc.ID)
	if err != nil {
		t.Fatal(err)
	}

	sender := &fakeSender{answer: func(int, *http.Request) (int, error) { return 200, nil }}
	d := NewDispatcher(q.Queue, q.svc, sender, Policy{}, nil)
	if attempted, err := d.RunOnce(ctx); err != nil || attempted != 1 {
		t.Fatalf("RunOnce = %d, %v; want 1", attempted, err)
	}
	var payload Payload
	if err := json.Unmarshal([]byte(sender.bodies[0]), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Type != EventPublished || payload.Tenant != tenant || payload.ContentType != in.Type ||
		payload.DocumentID == nil || *payload.DocumentID != doc.ID || payload.Slug != in.Slug ||
		payload.Version != published.Version || payload.Editor != "user-1" ||
		!slices.Equal(payload.Locales, []string{"da", "en"}) || time.Since(payload.OccurredAt) > time.Minute {
		t.Fatalf("payload = %+v", payload)
	}
	if strings.Contains(sender.bodies[0], "BODY-TEXT") || strings.Contains(sender.bodies[0], "Hello") {
		t.Fatalf("the payload holds document content: %s", sender.bodies[0])
	}
	rows, _ := q.svc.Log(ctx, tenant, target.ID, 0)
	if len(rows) != 1 || rows[0].State != StateSucceeded || rows[0].Attempts != 1 {
		t.Fatalf("log = %+v", rows)
	}
	if attempted, _ := d.RunOnce(ctx); attempted != 0 {
		t.Fatal("a second pass sent it again")
	}
}

// A build hook's minute holds across processes (US-R372): however many claim at
// the moment it ends, the hook gets one call and no change is lost, those that
// are stored in the same moment included.
func TestPostgresBundlesOnceAcrossProcesses(t *testing.T) {
	ctx := context.Background()
	q, _, _ := pgQueue(t)
	tenant := uuid.New()
	hook := mustTarget(t, q.svc, tenant, buildHook)
	for range 10 {
		q.record(t, changeEvent(tenant, EventPublished, "post"))
	}
	q.later(t, tenant, time.Minute)
	claims := make(chan int, 8)
	for range 8 {
		go func() {
			jobs, err := q.Claim(ctx, tenant, 10, time.Minute)
			if err != nil {
				t.Error(err)
			}
			claims <- len(jobs)
		}()
	}
	for range 5 {
		q.record(t, changeEvent(tenant, EventPublished, "post"))
	}
	calls := 0
	for range 8 {
		calls += <-claims
	}
	if calls != 1 {
		t.Fatalf("8 processes sent the hook %d calls, want 1", calls)
	}
	rows, err := q.svc.Log(ctx, tenant, hook.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	for _, row := range rows {
		told += row.Changes
	}
	if told != 15 {
		t.Fatalf("the log tells of %d changes, want 15", told)
	}
}

// Two dispatchers on one database never hold the same delivery at once.
func TestPostgresClaimIsExclusive(t *testing.T) {
	ctx := context.Background()
	q, _, _ := pgQueue(t)
	tenant := uuid.New()
	mustTarget(t, q.svc, tenant, nil)
	for range 40 {
		q.record(t, changeEvent(tenant, EventPublished, "post"))
	}
	results := make(chan []Job, 8)
	for range 8 {
		go func() {
			jobs, err := q.Claim(ctx, tenant, 10, time.Minute)
			if err != nil {
				t.Error(err)
			}
			results <- jobs
		}()
	}
	seen := map[uuid.UUID]int{}
	for range 8 {
		for _, j := range <-results {
			seen[j.DeliveryID]++
		}
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("delivery %s was claimed %d times", id, n)
		}
	}
	if len(seen) != 40 {
		t.Fatalf("8 claims of 10 took %d of 40 deliveries", len(seen))
	}
}

// The dispatcher's cross-tenant policy: SELECT only, only with its own GUC,
// and only on the two queue tables.
func TestDispatcherPolicyIsSelectOnly(t *testing.T) {
	ctx := context.Background()
	q, app, _ := pgQueue(t)
	a, b := uuid.New(), uuid.New()
	mustTarget(t, q.svc, a, nil)
	mustTarget(t, q.svc, b, nil)
	q.record(t, changeEvent(a, EventPublished, "post"))
	q.record(t, changeEvent(b, EventPublished, "post"))

	// run executes stmt in a transaction with the given settings and reports
	// the rows it touched.
	run := func(tenant uuid.UUID, dispatcher bool, stmt string) (int64, error) {
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
			t.Fatal(err)
		}
		if dispatcher {
			if _, err := tx.Exec(ctx, "select set_config('app.webhook_dispatcher', 'on', true)"); err != nil {
				t.Fatal(err)
			}
		}
		tag, err := tx.Exec(ctx, stmt)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), tx.Commit(ctx)
	}
	count := func(tenant uuid.UUID, dispatcher bool, table string) int64 {
		t.Helper()
		n, err := run(tenant, dispatcher, `select 1 from resonans_app.`+table)
		if err != nil {
			t.Fatalf("select from %s: %v", table, err)
		}
		return n
	}

	// Control: with the GUC the scan sees both tenants' rows.
	if n := count(uuid.Nil, true, "webhook_deliveries"); n < 2 {
		t.Fatalf("control: the dispatcher scan sees %d deliveries, want at least the 2 just queued", n)
	}
	if n := count(uuid.Nil, true, "webhook_events"); n < 2 {
		t.Fatalf("control: the dispatcher scan sees %d events", n)
	}
	// Without it, a tenant sees its own only, and the nil tenant nothing.
	if n := count(a, false, "webhook_deliveries"); n != 1 {
		t.Errorf("tenant A sees %d deliveries without the dispatcher setting, want 1", n)
	}
	if n := count(uuid.Nil, false, "webhook_deliveries"); n != 0 {
		t.Errorf("the nil tenant sees %d deliveries without the dispatcher setting", n)
	}
	// The setting opens nothing else: not the targets (URLs, sealed secrets),
	// not documents, not users.
	for _, table := range []string{"webhook_targets", "documents", "users", "assets"} {
		if n := count(uuid.Nil, true, table); n != 0 {
			t.Errorf("the dispatcher setting shows %d rows of %s", n, table)
		}
	}
	// And it writes nothing across tenants.
	for name, stmt := range map[string]string{
		"update deliveries": `update resonans_app.webhook_deliveries set state = 'failed'`,
		"delete deliveries": `delete from resonans_app.webhook_deliveries`,
		"update events":     `update resonans_app.webhook_events set slug = 'x'`,
		"delete events":     `delete from resonans_app.webhook_events`,
	} {
		if n, err := run(uuid.Nil, true, stmt); err != nil || n != 0 {
			t.Errorf("%s with the dispatcher setting touched %d rows (%v), want 0", name, n, err)
		}
	}
	if _, err := run(uuid.Nil, true, `insert into resonans_app.webhook_events (id, tenant_id, event_type) values (gen_random_uuid(), '`+a.String()+`', 'test')`); err == nil {
		t.Error("the dispatcher setting allowed an insert for tenant A")
	}
	// A session-level setting left behind by a pooled connection would be a
	// leak; set_config(..., true) is transaction-local, so it is gone here.
	var after string
	if err := app.QueryRow(ctx, `select coalesce(current_setting('app.webhook_dispatcher', true), '')`).Scan(&after); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	if after == "on" {
		t.Error("app.webhook_dispatcher outlived its transaction")
	}
	// A delivery cannot point at another tenant's event or target.
	var eventA, targetB uuid.UUID
	_ = app.QueryRow(ctx, `select 1`).Scan(new(int))
	tx, _ := app.Begin(ctx)
	_, _ = tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", a.String())
	_ = tx.QueryRow(ctx, `select id from resonans_app.webhook_events limit 1`).Scan(&eventA)
	_ = tx.Rollback(ctx)
	tx, _ = app.Begin(ctx)
	_, _ = tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", b.String())
	_ = tx.QueryRow(ctx, `select id from resonans_app.webhook_targets limit 1`).Scan(&targetB)
	_, err := tx.Exec(ctx, `insert into resonans_app.webhook_deliveries (tenant_id, event_id, target_id) values ($1, $2, $3)`, b, eventA, targetB)
	_ = tx.Rollback(ctx)
	if eventA == uuid.Nil || targetB == uuid.Nil {
		t.Fatal("control: could not read the ids to cross")
	}
	if err == nil {
		t.Error("tenant B queued a delivery of tenant A's event")
	}
}

// I-12: the dispatcher claims nothing for a project that has been deleted.
func TestPostgresClaimSkipsADeletedProject(t *testing.T) {
	ctx := context.Background()
	q, _, admin := pgQueue(t)
	tenant := uuid.New()
	mustTarget(t, q.svc, tenant, nil)
	q.record(t, changeEvent(tenant, EventPublished, "post"))
	org := uuid.New()
	for _, stmt := range []string{
		`insert into resonans_app.organisations (id, name, slug) select $1::uuid, 'O', 'o-' || left($1::uuid::text, 8) where $2::uuid is not null`,
		`insert into resonans_app.projects (id, org_id, name, slug, deleted_at) values ($2, $1, 'P', 'p', now())`,
	} {
		if _, err := admin.Exec(ctx, stmt, org, tenant); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if jobs, err := q.Claim(ctx, tenant, 10, time.Minute); err != nil || len(jobs) != 0 {
		t.Fatalf("claim for a deleted project = %d jobs, %v", len(jobs), err)
	}
	// Control: the same delivery is claimed once the project is live again.
	if _, err := admin.Exec(ctx, `update resonans_app.projects set deleted_at = null where id = $1`, tenant); err != nil {
		t.Fatal(err)
	}
	if jobs, err := q.Claim(ctx, tenant, 10, time.Minute); err != nil || len(jobs) != 1 {
		t.Fatalf("claim for the restored project = %d jobs, %v", len(jobs), err)
	}
}
