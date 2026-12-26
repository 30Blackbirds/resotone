//go:build integration

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/internal/users"
)

// The server as an operator runs it: /delivery answers a project's own key and
// nobody else, over a real Postgres. US-R336
// AC-5 and AC-8, US-R337 AC-2, US-R366 AC-4.
func TestRunServesOnlyDeliveryKeys(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	admin, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, admin); err != nil {
		t.Fatal(err)
	}
	// The server's own role: row level security holds for it.
	pool := testpg.AppPool(t, admin, scopedDSN, "app_it_keys")
	t.Setenv("DATABASE_URL", pool.Config().ConnString())
	t.Setenv("NODE_ENV", "production")
	t.Setenv("RESONANS_DEV_AUTH", "")
	t.Setenv("PUBLIC_URL", base)
	stop := start(t, ctx, base)
	defer func() { _ = stop() }()

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	keys, docs, projects := users.NewPostgresStore(pool), content.NewPostgresStore(pool), orgs.NewStore(pool)
	a, b := uuid.New(), uuid.New()
	key, keyID, doc := map[uuid.UUID]string{}, map[uuid.UUID]uuid.UUID{}, map[uuid.UUID]string{}
	for i, project := range []uuid.UUID{a, b} {
		_, err := projects.EnsureProject(ctx, project)
		must(err)
		k, secret, err := keys.CreateKey(ctx, project, users.NewAPIKey{Name: testfake.Venue(0).Name, Access: auth.DeliveryPreview})
		must(err)
		d, err := docs.Create(ctx, project, content.CreateInput{Type: "page", Slug: "tour", Title: testfake.Tour(i).Name, Body: json.RawMessage(`{}`)})
		must(err)
		_, err = docs.Publish(ctx, project, d.ID)
		must(err)
		key[project], keyID[project], doc[project] = secret, k.ID, d.ID.String()
	}
	status := func(path, bearer, scope string) int {
		t.Helper()
		h := map[string]string{}
		if bearer != "" {
			h["Authorization"] = "Bearer " + bearer
		}
		if scope != "" {
			h[auth.ScopeOrgHeader] = scope
		}
		code, _ := fetch(t, http.MethodGet, base+path, h)
		return code
	}
	tour := "/delivery/v1/by-id/page/"
	for _, c := range []struct {
		name, path, bearer, scope string
		want                      int
	}{
		{"A's key, A's page", tour + doc[a], key[a], "", 200},
		{"A's key, A's page by slug", "/delivery/v1/page/tour", key[a], a.String(), 200},
		{"A's key, B's page", tour + doc[b], key[a], "", 404},
		{"A's key, B's draft", tour + doc[b] + "?draft=true", key[a], "", 404},
		{"A's key, B's header", tour + doc[b], key[a], b.String(), 403},
		{"A's key moved to B", tour + doc[b], strings.Replace(key[a], strings.ReplaceAll(a.String(), "-", ""), strings.ReplaceAll(b.String(), "-", ""), 1), "", 401},
		{"a header alone", tour + doc[a], "", a.String(), 401},
		{"a blank bearer", tour + doc[a], " ", a.String(), 401},
		{"no credential", tour + doc[a], "", "", 401},
		{"the editor API", "/api/v1/documents", key[a], "", 401},
	} {
		if got := status(c.path, c.bearer, c.scope); got != c.want {
			t.Errorf("%s = %d, want %d", c.name, got, c.want)
		}
	}

	// Only a hash is stored, with the four characters the list shows.
	var row string
	must(admin.QueryRow(ctx, `select k::text || encode(k.secret_hash, 'escape') from resonans_app.api_keys k where id = $1`, keyID[a]).Scan(&row))
	if secret := key[a][len(key[a])-43:]; strings.Contains(row, secret) || strings.Contains(row, secret[:39]) || !strings.Contains(row, secret[39:]) {
		t.Error("the stored row is not the hash and the last four characters")
	}

	// A revoked key, and a key of a deleted project, stop at the next call.
	_, err := keys.RevokeKey(ctx, a, keyID[a])
	must(err)
	if got, body := fetch(t, http.MethodGet, base+tour+doc[a], map[string]string{"Authorization": "Bearer " + key[a]}); got != http.StatusUnauthorized || !strings.Contains(body, "revoked delivery key") {
		t.Errorf("a revoked key = %d %s, want 401 and the reason", got, body)
	}
	if got := status(tour+doc[b], key[b], ""); got != http.StatusOK {
		t.Fatalf("control, B's key = %d", got)
	}
	tag, err := admin.Exec(ctx, `update resonans_app.projects set deleted_at = now() where id = $1`, b)
	must(err)
	if tag.RowsAffected() != 1 {
		t.Fatal("the project was not deleted")
	}
	if got := status(tour+doc[b], key[b], ""); got != http.StatusUnauthorized {
		t.Errorf("a key of a deleted project = %d, want 401", got)
	}
}
