//go:build integration

package persistence

// The upgrade into components in the database (0019 + 0020) on an
// installation that already has projects: every project keeps the model it
// was served before, as rows, and the opt-in demo types go only where they
// were used.

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func TestUpgradeGivesEveryProjectItsCompiledModel(t *testing.T) {
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0019")); err != nil {
		t.Fatalf("migrate to 0018: %v", err)
	}
	const (
		org     = "00000000-0000-4000-8000-0000000000a0"
		plain   = "00000000-0000-4000-8000-0000000000a1"
		withDem = "00000000-0000-4000-8000-0000000000a2"
	)
	owner, band := testfake.Organisation(0), testfake.Band(0)
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`insert into resonans_app.organisations (id, name, slug) values ($1, $2, $3)`, []any{org, owner.Name, owner.Slug}},
		{`insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, 'Plain', 'plain')`, []any{plain, org}},
		{`insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, 'Demo', 'demo')`, []any{withDem, org}},
		{`insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'band', 'b', $2)`, []any{withDem, band.Name}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) != 0 {
		t.Fatalf("second migrate = %v, %v", applied, err)
	}

	// The rows equal the fixture: the model the binary compiled in before. That
	// had alt text beside the image, which the fixture has since moved to the
	// file; a project from then keeps the fields.
	altBeside := map[string]struct {
		name string
		at   int
	}{"image/nestable": {"alt", 1}, "hero/nestable": {"imageAlt", 4}}
	want := map[string]string{}
	model, err := fixture.WithDemo()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Components(model) {
		key := c.Name + "/" + string(c.Kind)
		if alt, ok := altBeside[key]; ok {
			c.Fields = slices.Insert(slices.Clone(c.Fields), alt.at, schema.Field{Name: alt.name, Type: "string", I18n: true})
		}
		f, err := json.Marshal(c.Fields)
		if err != nil {
			t.Fatal(err)
		}
		want[key] = string(f)
	}
	demo := map[string]bool{"album/content_type": true, "band/content_type": true, "tour/content_type": true}
	for _, tc := range []struct {
		project  string
		wantDemo bool
	}{{plain, false}, {withDem, true}} {
		got := map[string]string{}
		r, err := pool.Query(ctx, `select name || '/' || kind, fields::text from resonans_app.components where tenant_id = $1`, tc.project)
		if err != nil {
			t.Fatal(err)
		}
		for r.Next() {
			var k, f string
			if err := r.Scan(&k, &f); err != nil {
				t.Fatal(err)
			}
			got[k] = f
		}
		r.Close()
		for k, f := range want {
			if demo[k] && !tc.wantDemo {
				if _, ok := got[k]; ok {
					t.Errorf("project %s got demo component %s it never used", tc.project, k)
				}
				continue
			}
			g, ok := got[k]
			if !ok {
				t.Errorf("project %s lacks %s", tc.project, k)
				continue
			}
			if !sameJSON(t, g, f) {
				t.Errorf("project %s %s fields = %s; want %s", tc.project, k, g, f)
			}
		}
		if extra := len(got) - countWanted(want, demo, tc.wantDemo); extra != 0 {
			t.Errorf("project %s has %d component(s) beyond the compiled model", tc.project, extra)
		}
	}
	// The doc-type and the block "quiz" both came over.
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from resonans_app.components where tenant_id = $1 and name = 'quiz'`, plain).Scan(&n); err != nil || n != 2 {
		t.Fatalf("quiz rows = %d, %v; want 2", n, err)
	}
}

func countWanted(want map[string]string, demo map[string]bool, withDemo bool) int {
	n := 0
	for k := range want {
		if !demo[k] || withDemo {
			n++
		}
	}
	return n
}

func sameJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal([]byte(a), &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(b), &y); err != nil {
		t.Fatal(err)
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return string(xa) == string(ya)
}
