package apidocs

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/users"
)

// Every delivery route needs a delivery key of the project it reads.
//
// NewRouter wraps the whole mux in the middleware, so a route added to that mux
// inherits the guard. A route registered anywhere else would not.
//
// So this cell enumerates the delivery routes from the SOURCE of every package
// that registers one, not from the router it is testing. A route registered
// somewhere else is therefore in the denominator.
const probeTenant = "11111111-1111-1111-1111-111111111111"

// concrete fills a route pattern's wildcards so it can actually be requested.
// Unknown wildcards are a FAILURE rather than a guess: a pattern this cannot
// instantiate is a route this cell would silently skip, and a skipped route is
// exactly the one that would be unguarded.
func concrete(t *testing.T, pattern string) string {
	t.Helper()
	repl := map[string]string{"{type}": "page", "{slug}": "some-slug", "{version}": "1", "{id}": "00000000-0000-0000-0000-000000000000"}
	out := pattern
	for k, v := range repl {
		out = strings.ReplaceAll(out, k, v)
	}
	if strings.ContainsAny(out, "{}") {
		t.Fatalf("cannot instantiate %q — it still holds a wildcard this cell does not know, and skipping it would hide the one route that matters", pattern)
	}
	return out
}

func TestEveryDeliveryRouteRequiresACredential(t *testing.T) {
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	keys, project := users.NewMemoryStore(), uuid.MustParse(probeTenant)
	made, key, err := keys.CreateKey(t.Context(), project, users.NewAPIKey{Name: "probe", Access: auth.DeliveryPublished})
	if err != nil {
		t.Fatal(err)
	}
	revoked, revokedKey, err := keys.CreateKey(t.Context(), project, users.NewAPIKey{Name: "revoked", Access: auth.DeliveryPreview})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := keys.RevokeKey(t.Context(), project, revoked.ID); err != nil || made.ID == revoked.ID {
		t.Fatal(err)
	}
	h := delivery.NewRouter(delivery.Deps{
		Store:   content.NewMemoryStore(),
		Schemas: schema.Static{R: reg},
		Keys:    keys,
	})

	var paths []string
	for _, r := range routesFromSource(t) {
		if strings.HasPrefix(r.path, "/delivery/") {
			paths = append(paths, r.path)
		}
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		t.Fatal("found no /delivery/ routes at all — the enumerator, not the guard, is what failed")
	}

	req := func(path, token string) int {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		// A tenant scope on purpose: without it a refusal could be the SCOPE
		// check rather than the key check, and the two answer differently (403
		// against 401). The cell has to fail for the reason it names.
		r.Header.Set("X-Scope-OrgID", probeTenant)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}

	for _, p := range paths {
		url := concrete(t, p)
		t.Run(p, func(t *testing.T) {
			if got := req(url, ""); got != http.StatusUnauthorized {
				t.Errorf("no key: status = %d, want 401 — this route answers without a credential", got)
			}
			if got := req(url, key+"x"); got != http.StatusUnauthorized {
				t.Errorf("wrong key: status = %d, want 401", got)
			}
			if got := req(url, revokedKey); got != http.StatusUnauthorized {
				t.Errorf("revoked delivery key: status = %d, want 401", got)
			}
			// Positive control, per route. Without it a router that refused
			// everything — a broken mount, a panic recovered into 401 — would
			// satisfy the assertions above and read as a guarded surface.
			if got := req(url, key); got == http.StatusUnauthorized {
				t.Errorf("right key: status = 401, so this route refuses a VALID key and the assertions above prove nothing")
			}
		})
	}
	t.Logf("%d delivery routes, each refused without a key and reached with it", len(paths))
}
