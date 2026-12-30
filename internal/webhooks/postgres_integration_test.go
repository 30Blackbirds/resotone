//go:build integration

package webhooks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// pgService returns the service on the app role (RLS applies), that app pool,
// and the migrator pool for inspecting rows the app role may not see.
func pgService(t *testing.T) (*Service, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	admin, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testpg.AppPool(t, admin, dsn, "webhooks_store_app")
	sealer, err := NewSealer(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(NewPostgresStore(app), sealer), app, admin
}

func TestPostgresRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, _, admin := pgService(t)
	tenant := uuid.New()
	const secret, token = "signing-value-for-tests-wxyz", "header-value-for-tests-9876"
	in := validInput()
	in.Events = []string{EventDeleted, EventPublished}
	in.ContentTypes = []string{"post"}
	in.BodyMode = BodyEmpty
	in.Secret, in.HeaderName, in.HeaderValue = ptr(secret), "Authorization", ptr(token)
	created, err := s.Create(ctx, tenant, in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, tenant, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Site rebuild" || got.URL != in.URL || !got.Enabled || got.BodyMode != BodyEmpty ||
		strings.Join(got.Events, ",") != "published,deleted" || strings.Join(got.ContentTypes, ",") != "post" ||
		!got.HasSecret || got.SecretHint != "…wxyz" || got.HeaderName != "Authorization" || got.HeaderHint != "…9876" ||
		got.CreatedAt.IsZero() || got.TenantID != tenant {
		t.Fatalf("read back = %+v", got)
	}
	if v, err := s.Secret(got); err != nil || v != secret {
		t.Fatalf("secret read back = %q, %v", v, err)
	}
	if v, err := s.HeaderValue(got); err != nil || v != token {
		t.Fatalf("header read back = %q, %v", v, err)
	}

	// The database holds neither value readable, in any column.
	var row string
	if err := admin.QueryRow(ctx, `select row_to_json(w)::text from resonans_app.webhook_targets w where id = $1`, created.ID).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(row, "hooks.example.org") {
		t.Fatalf("control: the row read as the migrator is not this target: %s", row)
	}
	// bytea prints as hex in JSON, so look for the hex of the values too.
	for _, leak := range []string{secret, token, hexOf(secret), hexOf(token)} {
		if strings.Contains(row, leak) {
			t.Fatalf("the stored row holds a secret readable")
		}
	}

	upd := validInput()
	upd.Name, upd.Enabled, upd.HeaderName = "Renamed", ptr(false), "Authorization"
	updated, err := s.Update(ctx, tenant, created.ID, upd)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Renamed" || updated.Enabled || updated.BodyMode != BodyJSON || len(updated.ContentTypes) != 0 ||
		!updated.HasSecret || !updated.UpdatedAt.After(updated.CreatedAt) && !updated.UpdatedAt.Equal(updated.CreatedAt) {
		t.Fatalf("updated = %+v", updated)
	}
	if v, _ := s.Secret(updated); v != secret {
		t.Fatalf("secret after an update that left it out = %q", v)
	}
	clear := validInput()
	clear.Secret = ptr("")
	cleared, err := s.Update(ctx, tenant, created.ID, clear)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.HasSecret || cleared.HeaderName != "" || len(cleared.SecretSealed) != 0 || len(cleared.HeaderSealed) != 0 {
		t.Fatalf("cleared = %+v", cleared)
	}

	list, err := s.List(ctx, tenant)
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := s.Delete(ctx, tenant, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, tenant, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get after delete = %v", err)
	}
	if err := s.Delete(ctx, tenant, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
	if list, _ := s.List(ctx, tenant); list == nil || len(list) != 0 {
		t.Fatalf("empty list = %#v; want an empty, non-nil list", list)
	}
}

func hexOf(s string) string {
	const digits = "0123456789abcdef"
	var b strings.Builder
	for i := range len(s) {
		b.WriteByte(digits[s[i]>>4])
		b.WriteByte(digits[s[i]&0xf])
	}
	return b.String()
}

// Another tenant cannot read, change or delete the target through the store.
func TestPostgresStoreIsScopedToTheTenant(t *testing.T) {
	ctx := context.Background()
	s, _, admin := pgService(t)
	a, b := uuid.New(), uuid.New()
	mine, err := s.Create(ctx, a, validInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, b, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Get = %v", err)
	}
	if _, err := s.Update(ctx, b, mine.ID, validInput()); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Update = %v", err)
	}
	stolen := mine.Target
	stolen.TenantID, stolen.Name = b, "stolen"
	if _, err := s.store.Replace(ctx, stolen); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Replace = %v", err)
	}
	if err := s.Delete(ctx, b, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Delete = %v", err)
	}
	if list, _ := s.List(ctx, b); len(list) != 0 {
		t.Errorf("other tenant lists %d", len(list))
	}
	var name string
	if err := admin.QueryRow(ctx, `select name from resonans_app.webhook_targets where id = $1`, mine.ID).Scan(&name); err != nil || name != "Site rebuild" {
		t.Fatalf("the row after tenant B's attempts: %q, %v", name, err)
	}
	// Control: the owner can.
	if _, err := s.Get(ctx, a, mine.ID); err != nil {
		t.Fatal(err)
	}
}

// The policy itself, without the store's own tenant conditions: raw statements
// on the app role see and touch only the tenant in the GUC, and nothing at all
// without one.
func TestWebhookTargetsRowLevelSecurity(t *testing.T) {
	ctx := context.Background()
	s, app, _ := pgService(t)
	a, b := uuid.New(), uuid.New()
	mine, err := s.Create(ctx, a, validInput())
	if err != nil {
		t.Fatal(err)
	}
	as := func(tenant uuid.UUID, stmt string, args ...any) (int64, error) {
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
			t.Fatal(err)
		}
		tag, err := tx.Exec(ctx, stmt, args...)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), tx.Commit(ctx)
	}
	if n, err := as(a, `select 1 from resonans_app.webhook_targets`); err != nil || n != 1 {
		t.Fatalf("control: the owner sees %d rows, %v; want 1", n, err)
	}
	if n, err := as(b, `select 1 from resonans_app.webhook_targets`); err != nil || n != 0 {
		t.Errorf("tenant B sees %d rows, %v", n, err)
	}
	if n, err := as(b, `update resonans_app.webhook_targets set name = 'x'`); err != nil || n != 0 {
		t.Errorf("tenant B updated %d rows, %v", n, err)
	}
	if n, err := as(b, `delete from resonans_app.webhook_targets`); err != nil || n != 0 {
		t.Errorf("tenant B deleted %d rows, %v", n, err)
	}
	// with check: tenant B cannot write a row that belongs to tenant A.
	if _, err := as(b, `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events)
		values ($1, $2, 'planted', 'https://x.example/', '{published}')`, uuid.New(), a); err == nil {
		t.Error("tenant B inserted a row owned by tenant A")
	}
	// No GUC at all: the query raises rather than returning nothing.
	if _, err := app.Exec(ctx, `select 1 from resonans_app.webhook_targets`); err == nil {
		t.Error("a query without app.tenant_id did not raise")
	}
	_ = mine
}

func TestPostgresTargetLimitAndConstraints(t *testing.T) {
	ctx := context.Background()
	s, _, admin := pgService(t)
	tenant := uuid.New()
	for i := range MaxTargets {
		if _, err := s.Create(ctx, tenant, validInput()); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if _, err := s.Create(ctx, tenant, validInput()); !errors.Is(err, ErrTooMany) {
		t.Fatalf("create past the limit = %v", err)
	}
	if _, err := s.Create(ctx, uuid.New(), validInput()); err != nil {
		t.Fatalf("another tenant at zero: %v", err)
	}
	// The table refuses what the application would never send.
	for name, stmt := range map[string]string{
		"unknown event":        `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events) values (gen_random_uuid(), gen_random_uuid(), 'n', 'https://x.example/', '{saved}')`,
		"no events":            `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events) values (gen_random_uuid(), gen_random_uuid(), 'n', 'https://x.example/', '{}')`,
		"unknown body mode":    `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events, body_mode) values (gen_random_uuid(), gen_random_uuid(), 'n', 'https://x.example/', '{published}', 'xml')`,
		"header without value": `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events, header_name) values (gen_random_uuid(), gen_random_uuid(), 'n', 'https://x.example/', '{published}', 'X-Token')`,
	} {
		if _, err := admin.Exec(ctx, stmt); err == nil {
			t.Errorf("%s: the table accepted it", name)
		}
	}
	if _, err := admin.Exec(ctx, `insert into resonans_app.webhook_targets (id, tenant_id, name, url, events) values (gen_random_uuid(), gen_random_uuid(), 'n', 'https://x.example/', '{published}')`); err != nil {
		t.Fatalf("control: a valid row was refused: %v", err)
	}
	// Every body mode the application knows is one the table accepts.
	for _, mode := range BodyModes {
		in := validInput()
		in.BodyMode = mode
		got, err := s.Create(ctx, uuid.New(), in)
		if err != nil || got.BodyMode != mode {
			t.Errorf("body mode %q: %q, %v", mode, got.BodyMode, err)
		}
	}
}
