//go:build integration

// The backfill's Postgres store against a real Postgres, as the migrator
// (BYPASSRLS), which is the role it runs as in production. RLS does not fence
// it, so the two guards that matter live in its SQL and are tested here:
//
//   - the lost-write guard `and body = $4`: a save between scan and update
//     must not be overwritten with the older one converted. The unit test runs
//     against a fake store with a guard of its own; the real one is this SQL.
//   - the tenant in the WHERE: with RLS bypassed it is the only thing that
//     keeps an update on its own tenant's row.
package backfill

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testpg"
)

const dirty = `{"body":[{"_type":"rich_text","format":"html","value":{"da":"<p>ok</p><img src=x onerror=alert(1)>"}}]}`

func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testpg.Pool(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

func insertDoc(t *testing.T, pool *pgxpool.Pool, tenant uuid.UUID, slug, body string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `insert into resonans_app.documents (tenant_id, type, slug, title, status, body)
		values ($1, 'page', $2, 'T', 'draft', $3) returning id`, tenant, slug, body).Scan(&id); err != nil {
		t.Fatalf("insert %s: %v", slug, err)
	}
	return id
}

func storedBody(t *testing.T, pool *pgxpool.Pool, table string, id uuid.UUID) string {
	t.Helper()
	key := map[string]string{TableDocuments: "id", TableDrafts: "document_id"}[table]
	var b string
	if err := pool.QueryRow(context.Background(), `select body::text from resonans_app.`+table+` where `+key+` = $1`, id).Scan(&b); err != nil {
		t.Fatalf("read %s %s: %v", table, id, err)
	}
	return b
}

// scanned returns the row exactly as Scan hands it to the backfill.
func scanned(t *testing.T, st PostgresStore, table string, id uuid.UUID) Row {
	t.Helper()
	var found *Row
	if err := st.Scan(context.Background(), table, func(r Row) error {
		if r.ID == id {
			rr := r
			found = &rr
		}
		return nil
	}); err != nil {
		t.Fatalf("scan %s: %v", table, err)
	}
	if found == nil {
		t.Fatalf("scan %s did not return %s", table, id)
	}
	return *found
}

func TestPostgresUpdateRefusesALostWrite(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	st := PostgresStore{Pool: pool}
	tenant := uuid.New()
	id := insertDoc(t, pool, tenant, "lost-write", dirty)
	row := scanned(t, st, TableDocuments, id)

	// An editor saves between the scan and the update.
	const saved = `{"body":[{"_type":"rich_text","value":{"da":"the editor's new text"}}]}`
	if _, err := pool.Exec(ctx, `update resonans_app.documents set body = $1 where id = $2`, saved, id); err != nil {
		t.Fatal(err)
	}
	converted := json.RawMessage(`{"body":[{"_type":"rich_text","value":{"da":[]}}]}`)
	if err := st.Update(ctx, TableDocuments, row, converted); !errors.Is(err, ErrConcurrentChange) {
		t.Fatalf("Update over a newer save = %v, want ErrConcurrentChange", err)
	}
	if got := storedBody(t, pool, TableDocuments, id); !strings.Contains(got, "the editor's new text") {
		t.Fatalf("the editor's save was overwritten: %s", got)
	}

	// Control: with the row as it now is, the same update goes through.
	fresh := scanned(t, st, TableDocuments, id)
	if err := st.Update(ctx, TableDocuments, fresh, converted); err != nil {
		t.Fatalf("control: Update on the current body = %v", err)
	}
	if got := storedBody(t, pool, TableDocuments, id); strings.Contains(got, "editor's new text") {
		t.Errorf("after the control update: %s", got)
	}
}

func TestPostgresUpdateStaysOnItsTenant(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	st := PostgresStore{Pool: pool}
	tenantA, tenantB := uuid.New(), uuid.New()
	id := insertDoc(t, pool, tenantA, "owned-by-a", dirty)
	row := scanned(t, st, TableDocuments, id)

	// The same id and body, but claimed for another tenant: no row may change.
	forged := row
	forged.TenantID = tenantB
	if err := st.Update(ctx, TableDocuments, forged, json.RawMessage(`{"body":[]}`)); !errors.Is(err, ErrConcurrentChange) {
		t.Fatalf("Update with another tenant = %v, want ErrConcurrentChange (0 rows)", err)
	}
	if got := storedBody(t, pool, TableDocuments, id); !strings.Contains(got, "onerror") {
		t.Fatalf("tenant B's update changed tenant A's row: %s", got)
	}
}

func insertDraft(t *testing.T, pool *pgxpool.Pool, tenant, doc uuid.UUID, body string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor)
		values ($1, $2, 'T', 't', $3, '')`, tenant, doc, body); err != nil {
		t.Fatalf("insert draft: %v", err)
	}
}

// Nobody edited a converted document: neither when it was changed nor its
// version moves.
func TestPostgresUpdateIsNoEdit(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	st := PostgresStore{Pool: pool}
	tenant := uuid.New()
	id := insertDoc(t, pool, tenant, "no-edit", dirty)
	insertDraft(t, pool, tenant, id, dirty)
	state := func() (out string) {
		if err := pool.QueryRow(ctx, `select d.updated_at::text || dr.updated_at::text || d.version from resonans_app.documents d
			join resonans_app.document_drafts dr on dr.document_id = d.id where d.id = $1`, id).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := state()
	for _, table := range []string{TableDocuments, TableDrafts} {
		if err := st.Update(ctx, table, scanned(t, st, table, id), json.RawMessage(`{"body":[]}`)); err != nil {
			t.Fatal(err)
		}
	}
	if after := state(); after != before {
		t.Errorf("updated_at and version: %s -> %s", before, after)
	}
}

// Scan reads every tenant (it runs as the migrator).
func TestPostgresScanSeesEveryTenant(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	st := PostgresStore{Pool: pool}
	tenantA := uuid.New()
	a := insertDoc(t, pool, tenantA, "in-a", `{}`)
	b := insertDoc(t, pool, uuid.New(), "in-b", `{}`)
	insertDraft(t, pool, tenantA, a, dirty)
	for table, want := range map[string][]uuid.UUID{TableDocuments: {a, b}, TableDrafts: {a}} {
		seen := map[uuid.UUID]string{}
		if err := st.Scan(ctx, table, func(r Row) error { seen[r.ID] = r.Type; return nil }); err != nil {
			t.Fatal(err)
		}
		for _, id := range want {
			if seen[id] != "page" {
				t.Errorf("%s scan saw %v; want %s with its document's type", table, seen, id)
			}
		}
	}

	slugs := map[uuid.UUID]string{}
	if err := st.ScanSlugs(ctx, func(r SlugRow) error { slugs[r.ID] = r.Slug; return nil }); err != nil {
		t.Fatal(err)
	}
	if slugs[a] != "in-a" || slugs[b] != "in-b" {
		t.Errorf("ScanSlugs = %v; want both tenants", slugs)
	}

	for _, err := range []error{
		st.Scan(ctx, "users", func(Row) error { return nil }),
		st.Update(ctx, "users", Row{}, nil),
	} {
		if err == nil || !strings.Contains(err.Error(), "unknown table") {
			t.Errorf("an unknown table = %v; want a refusal", err)
		}
	}
}

// End to end over the real store: a document, one in the bin and a draft are
// converted, history is not, and a second run finds nothing left to do.
func TestPostgresRunConvertsAndConverges(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	st := PostgresStore{Pool: pool}
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatal(err)
	}
	tenant := uuid.New()
	id, binned := insertDoc(t, pool, tenant, "older", dirty), insertDoc(t, pool, tenant, "binned", dirty)
	insertDraft(t, pool, tenant, id, dirty)
	if _, err := pool.Exec(ctx, `update resonans_app.documents set deleted_at = now() where id = $1`, binned); err != nil {
		t.Fatal(err)
	}
	var version string
	if err := pool.QueryRow(ctx, `insert into resonans_app.document_versions (tenant_id, document_id, version, title, body, status)
		values ($1, $2, 1, 'T', $3, 'published') returning body::text`, tenant, id, dirty).Scan(&version); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		reps, err := Run(ctx, st, schema.Static{R: reg}, true)
		if err != nil {
			t.Fatalf("Run apply: %v", err)
		}
		for _, r := range reps {
			n += r.Changed
		}
		return n
	}
	if n := count(); n != 3 {
		t.Errorf("first apply changed %d rows, want 3", n)
	}
	for _, got := range []string{
		storedBody(t, pool, TableDocuments, id), storedBody(t, pool, TableDocuments, binned), storedBody(t, pool, TableDrafts, id),
	} {
		if strings.Contains(got, "onerror") || !strings.Contains(got, `"text": "ok"`) {
			t.Errorf("after apply: %s", got)
		}
	}
	var after string
	if err := pool.QueryRow(ctx, `select body::text from resonans_app.document_versions where document_id = $1`, id).Scan(&after); err != nil || after != version {
		t.Errorf("history changed: %s (%v)", after, err)
	}
	if n := count(); n != 0 {
		t.Errorf("second apply changed %d rows; the backfill must converge", n)
	}
}

// Failures are failures, each kind kept apart from the others: a callback that
// stops the scan stops it; a pool that cannot answer is an error, never an
// empty scan; and a body Postgres refuses is an error, NOT ErrConcurrentChange,
// which the backfill would count as "skipped" and carry on past.
func TestPostgresStoreFailuresAreNotSkips(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	st := PostgresStore{Pool: pool}
	id := insertDoc(t, pool, uuid.New(), "failures", dirty)
	stop := errors.New("stop here")

	if err := st.Scan(ctx, TableDocuments, func(Row) error { return stop }); !errors.Is(err, stop) {
		t.Errorf("Scan with a failing callback = %v, want that error", err)
	}
	if err := st.ScanSlugs(ctx, func(SlugRow) error { return stop }); !errors.Is(err, stop) {
		t.Errorf("ScanSlugs with a failing callback = %v, want that error", err)
	}

	row := scanned(t, st, TableDocuments, id)
	err := st.Update(ctx, TableDocuments, row, json.RawMessage(`{"not json`))
	if err == nil || errors.Is(err, ErrConcurrentChange) {
		t.Errorf("Update with a body Postgres refuses = %v; want an error that is not a skip", err)
	}
	if got := storedBody(t, pool, TableDocuments, id); !strings.Contains(got, "onerror") {
		t.Errorf("a refused update changed the row: %s", got)
	}

	closed, err := pgxpool.New(ctx, pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	dead := PostgresStore{Pool: closed}
	if err := dead.Scan(ctx, TableDocuments, func(Row) error { return nil }); err == nil {
		t.Error("Scan on a closed pool returned nil")
	}
	if err := dead.ScanSlugs(ctx, func(SlugRow) error { return nil }); err == nil {
		t.Error("ScanSlugs on a closed pool returned nil")
	}
	if err := dead.Update(ctx, TableDocuments, row, json.RawMessage(`{}`)); err == nil || errors.Is(err, ErrConcurrentChange) {
		t.Errorf("Update on a closed pool = %v; want an error that is not a skip", err)
	}
}
