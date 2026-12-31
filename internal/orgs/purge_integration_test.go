//go:build integration

package orgs_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// Purging a deleted project removes every row that holds its id, in every
// table (read from the catalog, so a table added later is checked too),
// queues its files, and leaves the organisation's other project alone. The
// running server's sweep then deletes the files' bytes.
func TestPurgeProjectRemovesEveryRowAndItsFiles(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	gone := e.project("ada", org, "Gone")
	kept := e.project("ada", org, "Kept")
	e.grant("ada", gone.ID, e.join("ada", org, "bo", "member"), "editor")

	backend := media.NewMemoryBackend()
	svc := media.NewService(media.NewPostgresStore(e.app), backend, media.NewURLBuilder("https://cdn.test"))
	pngFile := tinyPNG(t)
	var keys []string
	for _, p := range []uuid.UUID{gone.ID, gone.ID, kept.ID} {
		a, err := svc.Upload(e.ctx, p, "stage.png", "", pngFile)
		if err != nil {
			t.Fatalf("upload: %v", err)
		}
		if p == gone.ID {
			keys = append(keys, a.StorageKey)
		}
	}
	if _, err := svc.CreateFolder(e.ctx, gone.ID, "Press"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'page', 'home', 'Home')`,
		`insert into resonans_app.activity (tenant_id, actor, action, kind, target_type, target_id) values ($1, 'person', 'tag.created', 'components', 'tag', gen_random_uuid())`,
		`insert into resonans_app.usage_daily (tenant_id, day, requests) values ($1, '2026-12-18', 7)`,
		`insert into resonans_app.getting_started (tenant_id, done) values ($1, '{page}')`,
		`insert into resonans_app.getting_started_dismissed (tenant_id, person_id) values ($1, gen_random_uuid())`,
	} {
		if _, err := e.admin.Exec(e.ctx, q, gone.ID); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := e.store.OperatorPurgeProject(e.ctx, gone.ID); !errors.Is(err, orgs.ErrConflict) {
		t.Fatalf("purging a live project = %v, want a conflict", err)
	}
	if _, err := e.store.OperatorPurgeProject(e.ctx, uuid.New()); !errors.Is(err, orgs.ErrNotFound) {
		t.Fatalf("purging an unknown project = %v, want ErrNotFound", err)
	}
	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+gone.ID.String()+"?confirm="+gone.Slug, "", nil)
	got, err := e.store.OperatorPurgeProject(e.ctx, gone.ID)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if got.Files != 2 || got.Rows == 0 {
		t.Errorf("purged = %+v", got)
	}

	for table, n := range e.rowsOf(gone.ID) {
		if table != "storage_deletions" && n != 0 {
			t.Errorf("%s still holds %d rows of the purged project", table, n)
		}
	}
	if n := e.rowsOf(kept.ID)["assets"]; n != 1 {
		t.Errorf("the other project's assets = %d, want 1", n)
	}

	n, err := svc.SweepDeletions(e.ctx)
	if n != 2 || err != nil {
		t.Fatalf("sweep = %d, %v", n, err)
	}
	for _, k := range keys {
		if _, ok := backend.Get(k); ok {
			t.Errorf("%s is still stored", k)
		}
	}
	if left := e.rowsOf(gone.ID)["storage_deletions"]; left != 0 {
		t.Errorf("queued files left after the sweep = %d", left)
	}
	if _, err := e.store.OperatorPurgeProject(e.ctx, gone.ID); !errors.Is(err, orgs.ErrNotFound) {
		t.Errorf("a second purge = %v, want ErrNotFound", err)
	}
}

// tinyPNG is a 2×2 image.
func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rowsOf counts, as the migrator, the rows that hold id in every column named
// tenant_id or project_id, and the project row itself, by table.
func (e *env) rowsOf(id uuid.UUID) map[string]int {
	e.t.Helper()
	rows, err := e.admin.Query(e.ctx, `select table_name, column_name from information_schema.columns
		where table_schema = 'resonans_app' and column_name in ('tenant_id', 'project_id')
		  and table_name in (select table_name from information_schema.tables where table_schema = 'resonans_app' and table_type = 'BASE TABLE')`)
	if err != nil {
		e.t.Fatal(err)
	}
	type col struct{ table, column string }
	cols, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (col, error) {
		var c col
		return c, r.Scan(&c.table, &c.column)
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if len(cols) < 20 {
		e.t.Fatalf("found %d tenant columns: looking in the wrong schema", len(cols))
	}
	cols = append(cols, col{"projects", "id"})
	out := map[string]int{}
	for _, c := range cols {
		var n int
		q := `select count(*) from resonans_app.` + pgx.Identifier{c.table}.Sanitize() + ` where ` + pgx.Identifier{c.column}.Sanitize() + ` = $1`
		if err := e.admin.QueryRow(context.Background(), q, id).Scan(&n); err != nil {
			e.t.Fatalf("count %s: %v", c.table, err)
		}
		out[c.table] += n
	}
	return out
}
