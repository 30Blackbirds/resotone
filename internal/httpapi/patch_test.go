package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
)

const (
	patchTenant = "33333333-3333-3333-3333-333333333333"
	otherTenant = "44444444-4444-4444-4444-444444444444"
)

// patchFixture is a router over a small schema (internal/query/testdata) and one
// article: an i18n headline, a number, a list of strings and two keyed links.
type patchFixture struct {
	h   http.Handler
	s   *content.MemoryStore
	id  string
	url string
}

func newPatchFixture(t *testing.T) patchFixture {
	t.Helper()
	reg, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatal(err)
	}
	s := content.NewMemoryStore()
	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg}})
	rec := do(t, h, http.MethodPost, "/api/v1/documents", patchTenant, map[string]any{
		"type": "article", "slug": "one", "title": "One",
		"body": map[string]any{
			"headline": map[string]any{"da": "Første"}, "kind": "news", "order": 1, "tags": []string{"go", "cms"},
			"links": []map[string]any{{"_key": "k1", "label": "Home"}, {"_key": "k2", "label": "Docs"}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	var d content.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	return patchFixture{h: h, s: s, id: d.ID.String(), url: "/api/v1/documents/" + d.ID.String()}
}

type patchedDoc struct {
	Title   string         `json:"title"`
	Version int            `json:"version"`
	Body    map[string]any `json:"body"`
}

func (fx patchFixture) patch(t *testing.T, tenant string, body any) (patchedDoc, *httptest.ResponseRecorder) {
	t.Helper()
	rec := do(t, fx.h, http.MethodPatch, fx.url, tenant, body)
	var d patchedDoc
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return d, rec
}

func ops(o ...map[string]any) map[string]any { return map[string]any{"ops": o} }

func labels(t *testing.T, d patchedDoc) []string {
	t.Helper()
	var out []string
	links, _ := d.Body["links"].([]any)
	for _, l := range links {
		out = append(out, fmt.Sprint(l.(map[string]any)["label"]))
	}
	return out
}

func TestPatchOperations(t *testing.T) {
	cases := []struct {
		name  string
		ops   []map[string]any
		check func(t *testing.T, d patchedDoc)
	}{
		{"set a field", []map[string]any{{"op": "set", "path": "order", "value": 7}}, func(t *testing.T, d patchedDoc) {
			if d.Body["order"] != 7.0 || d.Body["kind"] != "news" {
				t.Errorf("body = %v", d.Body)
			}
		}},
		{"set one locale and keep the other", []map[string]any{{"op": "set", "path": "headline.en", "value": "First"}}, func(t *testing.T, d patchedDoc) {
			h := d.Body["headline"].(map[string]any)
			if h["en"] != "First" || h["da"] != "Første" {
				t.Errorf("headline = %v", h)
			}
		}},
		{"set a key inside a field the document does not have yet", []map[string]any{{"op": "set", "path": "notes.da", "value": fixture.Text("hej")}}, func(t *testing.T, d patchedDoc) {
			if n, _ := d.Body["notes"].(map[string]any); schema.PlainText(n["da"]) != "hej" {
				t.Errorf("notes = %v", d.Body["notes"])
			}
		}},
		{"unset a field", []map[string]any{{"op": "unset", "path": "order"}}, func(t *testing.T, d patchedDoc) {
			if _, has := d.Body["order"]; has {
				t.Errorf("order still there: %v", d.Body)
			}
		}},
		{"unset a field that is not there is no error", []map[string]any{{"op": "unset", "path": "day"}}, func(t *testing.T, d patchedDoc) {}},
		{"set one item's field by key", []map[string]any{{"op": "set", "path": "links[k2].label", "value": "Manual"}}, func(t *testing.T, d patchedDoc) {
			if got := labels(t, d); strings.Join(got, ",") != "Home,Manual" {
				t.Errorf("labels = %v", got)
			}
		}},
		{"replace one item, which keeps its key", []map[string]any{{"op": "set", "path": "links[k1]", "value": map[string]any{"label": "Start"}}}, func(t *testing.T, d patchedDoc) {
			first := d.Body["links"].([]any)[0].(map[string]any)
			if first["label"] != "Start" || first["_key"] != "k1" {
				t.Errorf("first = %v", first)
			}
		}},
		{"insert at the end, and the server gives it a key", []map[string]any{{"op": "insert", "path": "links", "value": map[string]any{"label": "New"}}}, func(t *testing.T, d patchedDoc) {
			links := d.Body["links"].([]any)
			last := links[len(links)-1].(map[string]any)
			if strings.Join(labels(t, d), ",") != "Home,Docs,New" || last["_key"] == nil || last["_key"] == "" {
				t.Errorf("links = %v", links)
			}
		}},
		{"insert at the start", []map[string]any{{"op": "insert", "path": "links", "position": "start", "value": map[string]any{"label": "New"}}}, func(t *testing.T, d patchedDoc) {
			if got := strings.Join(labels(t, d), ","); got != "New,Home,Docs" {
				t.Errorf("labels = %s", got)
			}
		}},
		{"insert before a key", []map[string]any{{"op": "insert", "path": "links", "before": "k2", "value": map[string]any{"label": "New"}}}, func(t *testing.T, d patchedDoc) {
			if got := strings.Join(labels(t, d), ","); got != "Home,New,Docs" {
				t.Errorf("labels = %s", got)
			}
		}},
		{"insert after a key", []map[string]any{{"op": "insert", "path": "links", "after": "k2", "value": map[string]any{"label": "New"}}}, func(t *testing.T, d patchedDoc) {
			if got := strings.Join(labels(t, d), ","); got != "Home,Docs,New" {
				t.Errorf("labels = %s", got)
			}
		}},
		{"insert into a list of strings", []map[string]any{{"op": "insert", "path": "tags", "value": "ops"}}, func(t *testing.T, d patchedDoc) {
			if got := fmt.Sprint(d.Body["tags"]); got != "[go cms ops]" {
				t.Errorf("tags = %s", got)
			}
		}},
		{"remove an item by key", []map[string]any{{"op": "remove", "path": "links[k1]"}}, func(t *testing.T, d patchedDoc) {
			if got := strings.Join(labels(t, d), ","); got != "Docs" {
				t.Errorf("labels = %s", got)
			}
		}},
		{"remove a value from a list of strings", []map[string]any{{"op": "remove", "path": "tags", "value": "go"}}, func(t *testing.T, d patchedDoc) {
			if got := fmt.Sprint(d.Body["tags"]); got != "[cms]" {
				t.Errorf("tags = %s", got)
			}
		}},
		{"several ops run in order", []map[string]any{
			{"op": "insert", "path": "links", "value": map[string]any{"_key": "k3", "label": "Three"}},
			{"op": "set", "path": "links[k3].label", "value": "Third"},
			{"op": "remove", "path": "links[k1]"},
		}, func(t *testing.T, d patchedDoc) {
			if got := strings.Join(labels(t, d), ","); got != "Docs,Third" {
				t.Errorf("labels = %s", got)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := newPatchFixture(t)
			d, rec := fx.patch(t, patchTenant, ops(c.ops...))
			if rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
			if d.Version != 2 || d.Title != "One" {
				t.Errorf("version %d title %q, want 2 and One", d.Version, d.Title)
			}
			c.check(t, d)
			// What the patch answered is what is stored.
			var stored patchedDoc
			_ = json.Unmarshal(do(t, fx.h, http.MethodGet, fx.url, patchTenant, nil).Body.Bytes(), &stored)
			a, _ := json.Marshal(d.Body)
			b, _ := json.Marshal(stored.Body)
			if string(a) != string(b) {
				t.Errorf("answered %s, stored %s", a, b)
			}
		})
	}
}

func TestPatchTitleOnly(t *testing.T) {
	fx := newPatchFixture(t)
	d, rec := fx.patch(t, patchTenant, map[string]any{"title": "Renamed"})
	if rec.Code != http.StatusOK || d.Title != "Renamed" || d.Body["kind"] != "news" {
		t.Fatalf("%d %+v", rec.Code, d)
	}
}

func TestPatchRejected(t *testing.T) {
	var many []map[string]any
	for i := 0; i <= maxPatchOps; i++ {
		many = append(many, map[string]any{"op": "set", "path": "order", "value": i})
	}
	cases := []struct {
		name string
		body any
		want string
	}{
		{"nothing to do", map[string]any{}, "needs ops, a title or tags"},
		{"too many ops", ops(many...), "at most 50"},
		{"unknown op", ops(map[string]any{"op": "replace", "path": "order", "value": 1}), "unknown op"},
		{"unknown body key", map[string]any{"opz": []any{}}, "invalid JSON body"},
		{"empty path", ops(map[string]any{"op": "unset", "path": ""}), "path is empty"},
		{"bad path", ops(map[string]any{"op": "unset", "path": "a b"}), "not a name"},
		{"path injection", ops(map[string]any{"op": "unset", "path": "links[k1'] or 1=1"}), "not a name"},
		{"too deep", ops(map[string]any{"op": "unset", "path": "a.b.c.d.e.f.g.h.i"}), "more than 8"},
		{"unknown field is refused by the schema", ops(map[string]any{"op": "set", "path": "nope", "value": 1}), "unknown field"},
		{"wrong type is refused by the schema", ops(map[string]any{"op": "set", "path": "order", "value": "seven"}), "must be a number"},
		{"enum of the wrong shape is refused by the schema", ops(map[string]any{"op": "set", "path": "kind", "value": 7}), "must be a string choice"},
		{"unknown item field", ops(map[string]any{"op": "set", "path": "links[k1].nope", "value": "x"}), "unknown field"},
		{"no such item", ops(map[string]any{"op": "set", "path": "links[zz].label", "value": "x"}), "no item with _key"},
		{"no such item to remove", ops(map[string]any{"op": "remove", "path": "links[zz]"}), "no item with _key"},
		{"no such item to insert before", ops(map[string]any{"op": "insert", "path": "links", "before": "zz", "value": map[string]any{"label": "x"}}), "no item with _key"},
		{"set without value", ops(map[string]any{"op": "set", "path": "order"}), "needs a value"},
		{"set null", ops(map[string]any{"op": "set", "path": "order", "value": nil}), "needs a value"},
		{"unset with value", ops(map[string]any{"op": "unset", "path": "order", "value": 1}), "takes no value"},
		{"unset an item", ops(map[string]any{"op": "unset", "path": "links[k1]"}), "use remove"},
		{"remove a field", ops(map[string]any{"op": "remove", "path": "tags"}), "use unset"},
		{"remove a scalar", ops(map[string]any{"op": "remove", "path": "order", "value": 1}), "not a list"},
		{"remove with key and value", ops(map[string]any{"op": "remove", "path": "links[k1]", "value": 1}), "not both"},
		{"insert into an item", ops(map[string]any{"op": "insert", "path": "links[k1]", "value": map[string]any{}}), "names the list"},
		{"insert into a scalar", ops(map[string]any{"op": "insert", "path": "order", "value": 1}), "not a list"},
		{"insert without value", ops(map[string]any{"op": "insert", "path": "tags"}), "needs a value"},
		{"insert with two positions", ops(map[string]any{"op": "insert", "path": "links", "before": "k1", "after": "k2", "value": map[string]any{"label": "x"}}), "one of position"},
		{"insert at a bad position", ops(map[string]any{"op": "insert", "path": "tags", "position": "middle", "value": "x"}), "start or end"},
		{"position on set", ops(map[string]any{"op": "set", "path": "order", "value": 1, "position": "start"}), "belong to insert"},
		{"replace an item with a scalar", ops(map[string]any{"op": "set", "path": "links[k1]", "value": "x"}), "with an object"},
		{"replace an item under another key", ops(map[string]any{"op": "set", "path": "links[k1]", "value": map[string]any{"_key": "k9", "label": "x"}}), "another _key"},
		{"duplicate key on insert", ops(map[string]any{"op": "insert", "path": "links", "value": map[string]any{"_key": "k1", "label": "x"}}), "used twice"},
		{"through a scalar", ops(map[string]any{"op": "set", "path": "order.x", "value": 1}), "not an object"},
		{"through a missing field", ops(map[string]any{"op": "unset", "path": "notes.da"}), "has no value"},
		{"key on a field that is not a list", ops(map[string]any{"op": "set", "path": "headline[k1].x", "value": 1}), "not a list"},
		{"a failing op names its index", ops(map[string]any{"op": "set", "path": "order", "value": 2}, map[string]any{"op": "bogus", "path": "order"}), "ops[1]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := newPatchFixture(t)
			_, rec := fx.patch(t, patchTenant, c.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.want) {
				t.Errorf("%d %s, want 400 containing %q", rec.Code, rec.Body.String(), c.want)
			}
			// A refused patch writes nothing, not even its earlier ops.
			var stored patchedDoc
			_ = json.Unmarshal(do(t, fx.h, http.MethodGet, fx.url, patchTenant, nil).Body.Bytes(), &stored)
			if stored.Version != 1 || stored.Body["order"] != 1.0 {
				t.Errorf("after a refused patch: version %d order %v", stored.Version, stored.Body["order"])
			}
		})
	}
}

func TestPatchNotFoundAndTenant(t *testing.T) {
	fx := newPatchFixture(t)
	body := ops(map[string]any{"op": "set", "path": "order", "value": 9})
	if _, rec := fx.patch(t, otherTenant, body); rec.Code != http.StatusNotFound {
		t.Errorf("another tenant patched the document: %d %s", rec.Code, rec.Body.String())
	}
	var stored patchedDoc
	_ = json.Unmarshal(do(t, fx.h, http.MethodGet, fx.url, patchTenant, nil).Body.Bytes(), &stored)
	if stored.Body["order"] != 1.0 || stored.Version != 1 {
		t.Errorf("the other tenant's patch reached the document: %v", stored.Body)
	}
	// Positive control: the owner's identical patch does go through.
	if d, rec := fx.patch(t, patchTenant, body); rec.Code != http.StatusOK || d.Body["order"] != 9.0 {
		t.Errorf("control: the owner's patch = %d %v", rec.Code, d.Body)
	}
	if rec := do(t, fx.h, http.MethodPatch, "/api/v1/documents/"+uuid.NewString(), patchTenant, body); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id = %d", rec.Code)
	}
	if rec := do(t, fx.h, http.MethodPatch, "/api/v1/documents/not-a-uuid", patchTenant, body); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id = %d", rec.Code)
	}
	if rec := do(t, fx.h, http.MethodDelete, fx.url, patchTenant, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	if _, rec := fx.patch(t, patchTenant, body); rec.Code != http.StatusConflict {
		t.Errorf("patch of a document in the bin = %d, want 409", rec.Code)
	}
}

func TestPatchIfVersion(t *testing.T) {
	fx := newPatchFixture(t)
	set := func(v, order int) map[string]any {
		return map[string]any{"ifVersion": v, "ops": []map[string]any{{"op": "set", "path": "order", "value": order}}}
	}
	if d, rec := fx.patch(t, patchTenant, set(1, 2)); rec.Code != http.StatusOK || d.Version != 2 {
		t.Fatalf("at the current version: %d %s", rec.Code, rec.Body.String())
	}
	_, rec := fx.patch(t, patchTenant, set(1, 3))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "changed since") {
		t.Fatalf("at a stale version: %d %s", rec.Code, rec.Body.String())
	}
	var stored patchedDoc
	_ = json.Unmarshal(do(t, fx.h, http.MethodGet, fx.url, patchTenant, nil).Body.Bytes(), &stored)
	if stored.Body["order"] != 2.0 {
		t.Errorf("the stale patch was written: order %v", stored.Body["order"])
	}
	// PUT takes the same condition.
	stale := do(t, fx.h, http.MethodPut, fx.url, patchTenant, map[string]any{"title": "x", "ifVersion": 1})
	if stale.Code != http.StatusConflict {
		t.Errorf("PUT at a stale version = %d", stale.Code)
	}
	if fresh := do(t, fx.h, http.MethodPut, fx.url, patchTenant, map[string]any{"title": "x", "ifVersion": 2}); fresh.Code != http.StatusOK {
		t.Errorf("PUT at the current version = %d %s", fresh.Code, fresh.Body.String())
	}
}

// Many patches at once, none naming a version: every one must land. Without the
// version check on the write, two that read the same body would each write it
// back with only their own item.
func TestPatchConcurrentInsertsAllLand(t *testing.T) {
	fx := newPatchFixture(t)
	const n = updateAttempts - 1 // each may lose at most this many races and still retry
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rec := fx.patch(t, patchTenant, ops(map[string]any{"op": "insert", "path": "tags", "value": fmt.Sprintf("t%d", i)}))
			codes[i] = rec.Code
		}()
	}
	wg.Wait()
	var stored patchedDoc
	_ = json.Unmarshal(do(t, fx.h, http.MethodGet, fx.url, patchTenant, nil).Body.Bytes(), &stored)
	tags, _ := stored.Body["tags"].([]any)
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("patch %d = %d", i, c)
		}
	}
	if len(tags) != 2+n {
		t.Errorf("%d tags after %d concurrent inserts, want %d: %v", len(tags), n, 2+n, tags)
	}
}

// racingStore lets another write land between a patch's read and its write, a
// fixed number of times. The other write changes the BODY (it sets lang), so a
// patch that wrote back the body it had read would drop that change.
type racingStore struct {
	*content.MemoryStore
	races int
}

func (s *racingStore) Update(ctx context.Context, tid, id uuid.UUID, in content.UpdateInput) (content.Document, error) {
	if s.races > 0 && in.Body != nil {
		s.races--
		cur, err := s.Get(ctx, tid, id)
		if err != nil {
			return content.Document{}, err
		}
		body := map[string]any{}
		_ = json.Unmarshal(cur.Body, &body)
		body["lang"] = fmt.Sprintf("raced-%d", s.races)
		raw, _ := json.Marshal(body)
		msg := json.RawMessage(raw)
		if _, err := s.MemoryStore.Update(ctx, tid, id, content.UpdateInput{Body: &msg}); err != nil {
			return content.Document{}, err
		}
	}
	return s.MemoryStore.Update(ctx, tid, id, in)
}

func TestPatchDoesNotDropAConcurrentWrite(t *testing.T) {
	fx := newPatchFixture(t)
	reg, _ := schema.Load(os.DirFS("../query/testdata/schema"))
	body := ops(map[string]any{"op": "set", "path": "order", "value": 5})

	rs := &racingStore{MemoryStore: fx.s, races: updateAttempts - 1}
	h := NewRouter(Deps{Store: rs, Schemas: schema.Static{R: reg}})
	rec := do(t, h, http.MethodPatch, fx.url, patchTenant, body)
	var d patchedDoc
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	// Both changes are in the result: the patch's order and the other
	// writer's last lang.
	if rec.Code != http.StatusOK || d.Body["order"] != 5.0 || d.Body["lang"] != "raced-0" {
		t.Fatalf("a patch that lost %d races: %d order=%v lang=%v", updateAttempts-1, rec.Code, d.Body["order"], d.Body["lang"])
	}

	rs.races = updateAttempts
	if rec := do(t, h, http.MethodPatch, fx.url, patchTenant, body); rec.Code != http.StatusConflict {
		t.Errorf("a patch that lost every attempt = %d, want 409", rec.Code)
	}
}

func TestPatchNeedsEditor(t *testing.T) {
	fx := newPatchFixture(t)
	reg, _ := schema.Load(os.DirFS("../query/testdata/schema"))
	for role, want := range map[auth.Role]int{auth.RoleViewer: http.StatusForbidden, auth.RoleEditor: http.StatusOK} {
		h := NewRouter(Deps{Store: fx.s, Schemas: schema.Static{R: reg}, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: patchTenant, Role: role}}})
		r := httptest.NewRequest(http.MethodPatch, fx.url, strings.NewReader(`{"title":"t"}`))
		r.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%v: %d %s, want %d", role, w.Code, w.Body.String(), want)
		}
	}
}
