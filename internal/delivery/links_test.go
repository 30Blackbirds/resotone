package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// A link field gets what a link in a text gets, beside what is stored. One
// that leads nowhere is left out.
func TestLinkField(t *testing.T) {
	page := map[string]any{"id": uuid.Nil.String(), "type": "album", "slug": "a"}
	for name, c := range map[string]struct {
		kind, target string
		adds         map[string]any // nil: the field is left out
		err          error
	}{
		"address":            {schema.LinkURL, "https://example.com", map[string]any{"href": "https://example.com"}, nil},
		"unsafe address":     {schema.LinkURL, "javascript:alert(1)", map[string]any{}, nil},
		"no address":         {schema.LinkURL, "", nil, nil},
		"email":              {schema.LinkEmail, "a@example.com", map[string]any{"href": "mailto:a@example.com"}, nil},
		"no email":           {schema.LinkEmail, "", nil, nil},
		"file":               {schema.LinkAsset, "asset-1", map[string]any{"href": "https://cdn.test/x.jpg"}, nil},
		"file that is gone":  {schema.LinkAsset, "asset-2", nil, nil},
		"page":               {schema.LinkPage, "page-1", map[string]any{"page": page}, nil},
		"page that is gone":  {schema.LinkPage, "page-2", nil, nil},
		"no page":            {schema.LinkPage, "", nil, nil},
		"page, store failed": {schema.LinkPage, "page-x", nil, errPages},
	} {
		t.Run(name, func(t *testing.T) {
			rc := textCtx(true, true)
			in := map[string]any{"kind": c.kind, "target": c.target, "newTab": true}
			got, ok := rc.resolveValue(schema.Field{Name: "more", Type: schema.TypeLink}, in)
			if ok != (c.adds != nil) || !errors.Is(rc.err, c.err) {
				t.Fatalf("delivered = %v, err = %v; want %v, %v", ok, rc.err, c.adds != nil, c.err)
			}
			if !ok {
				return
			}
			want := map[string]any{"kind": c.kind, "target": c.target, "newTab": true}
			for k, v := range c.adds {
				want[k] = v
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
			if len(in) != 3 {
				t.Errorf("the stored value was changed: %v", in)
			}
		})
	}
	if got, ok := textCtx(true, true).resolveValue(schema.Field{Type: schema.TypeLink}, "x"); !ok || got != "x" {
		t.Errorf("a value that is no link = %v, %v; want it as it is", got, ok)
	}
}

// pointing is a project with a content type "story" that points to documents
// from every place a field can be in, and what it can point to.
type pointing struct {
	modelEnv
	t *testing.T
}

func newPointing(t *testing.T) pointing {
	e := pointing{newModelEnv(t), t}
	link := schema.Field{Name: "more", Type: schema.TypeLink}
	for _, p := range []uuid.UUID{tenantA, tenantB} {
		e.component(t, p, "band", schema.KindContentType, schema.Field{Name: "about", Type: schema.TypeString})
		e.component(t, p, "album", schema.KindContentType,
			schema.Field{Name: "label", Type: schema.TypeString},
			schema.Field{Name: "band", Type: schema.TypeReference, Refs: []string{"band"}})
		e.component(t, p, "button", schema.KindNestable, link)
		e.component(t, p, "hero", schema.KindNestable, link, schema.Field{Name: "button", Type: schema.TypeComponent, Component: "button"})
		e.component(t, p, "story", schema.KindContentType, link,
			schema.Field{Name: "hero", Type: schema.TypeComponent, Component: "hero"},
			schema.Field{Name: "rows", Type: schema.TypeArray, Of: []schema.Field{link, {Name: "to", Type: schema.TypeReference, Refs: []string{"band"}}}},
			schema.Field{Name: "body", Type: schema.TypeBlocks, Allow: []string{"hero"}},
			schema.Field{Name: "author", Type: schema.TypeReference, Refs: []string{"band"}},
			schema.Field{Name: "related", Type: schema.TypeReference, Refs: []string{"band", "album"}, Multiple: true},
			schema.Field{Name: "either", Type: schema.TypeReference, Refs: []string{"band", "album"}})
	}
	return e
}

func (e pointing) make(project uuid.UUID, typ, slug string, body map[string]any, publish bool) string {
	e.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	d, err := e.docs.Create(e.t.Context(), project, content.CreateInput{Type: typ, Slug: slug, Title: testfake.Band(0).Name, Body: raw})
	if err != nil {
		e.t.Fatal(err)
	}
	if publish {
		e.publish(project, d.ID.String())
	}
	return d.ID.String()
}

func (e pointing) publish(project uuid.UUID, id string) {
	e.t.Helper()
	if _, err := e.docs.PublishDraft(e.t.Context(), project, uuid.MustParse(id), nil, content.ActionPublished); err != nil {
		e.t.Fatal(err)
	}
}

func (e pointing) read(path string) (map[string]any, string) {
	e.t.Helper()
	rec := get(e.h, "/delivery/v1/"+path, "", tenantA.String())
	if rec.Code != http.StatusOK {
		e.t.Fatalf("%s = %d %s", path, rec.Code, rec.Body)
	}
	return decodeMap(e.t, rec), rec.Header().Get("ETag")
}

func linkValue(id string) map[string]any { return map[string]any{"kind": "page", "target": id} }

// everywhere is a story that points to id from every place.
func everywhere(id string) map[string]any {
	hero := func() map[string]any {
		return map[string]any{"_type": "hero", "more": linkValue(id), "button": map[string]any{"_type": "button", "more": linkValue(id)}}
	}
	return map[string]any{
		"more": linkValue(id), "hero": hero(), "body": []any{hero()},
		"rows":   []any{map[string]any{"_key": "r", "more": linkValue(id), "to": id}},
		"author": id, "either": id, "related": []any{id},
	}
}

// Only a published document of the same project is named, at every depth and on
// every route; the rest of the story is there.
func TestOnlyPublishedDocumentsOfTheProjectAreNamed(t *testing.T) {
	e := newPointing(t)
	binned := e.make(tenantA, "band", "binned", nil, true)
	if _, err := e.docs.SoftDelete(t.Context(), tenantA, uuid.MustParse(binned)); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		id    string
		named bool
	}{
		"published":       {e.make(tenantA, "band", "live", nil, true), true},
		"draft":           {e.make(tenantA, "band", "secret-draft", nil, false), false},
		"in the bin":      {binned, false},
		"another project": {e.make(tenantB, "band", "foreign", nil, true), false},
		"never there":     {uuid.NewString(), false},
	} {
		t.Run(name, func(t *testing.T) {
			slug := "s-" + strings.ReplaceAll(name, " ", "-")
			story := e.make(tenantA, "story", slug, everywhere(c.id), true)
			token := preview.Sign([]byte(modelSecret), preview.Claims{Tenant: tenantA.String(), Type: "story", Slug: slug, Exp: time.Now().Add(time.Minute).Unix()})
			// Six links, each with its target and its page, and four references.
			for _, path := range []string{"story/" + slug, "by-id/story/" + story, "story/" + slug + "?fields=*", "preview/story/" + slug + "?token=" + token} {
				want := 6*2 + 4
				rec := get(e.h, "/delivery/v1/"+path, "", tenantA.String())
				if !c.named {
					want = 0
				}
				if n := strings.Count(rec.Body.String(), c.id); rec.Code != http.StatusOK || n != want {
					t.Errorf("%s = %d and names it %d times, want %d: %s", path, rec.Code, n, want, rec.Body)
				}
			}
			body, _ := e.read("story/" + slug)
			data := body["data"].(map[string]any)
			if rows := data["rows"].([]any); len(rows) != 1 || dig(t, rows, 0, "_key") != "r" {
				t.Errorf("rows = %v, want the row kept", rows)
			}
			if related := data["related"].([]any); (len(related) == 1) != c.named {
				t.Errorf("related = %v", related)
			}
		})
	}
	// A list, as summaries and with fields.
	for _, path := range []string{"story", "story?fields=*"} {
		rec := get(e.h, "/delivery/v1/"+path, "", tenantA.String()).Body.String()
		for _, hidden := range []string{"secret-draft", "binned", "foreign", binned} {
			if strings.Contains(rec, `"slug":"`+hidden+`"`) || strings.Contains(rec, `"id":"`+hidden+`"`) {
				t.Errorf("%s names %s: %s", path, hidden, rec)
			}
		}
		if !strings.Contains(rec, `"slug":"live"`) {
			t.Errorf("%s does not name the live band: %s", path, rec)
		}
	}
}

// What is delivered follows the page that is pointed to, and so does the ETag,
// although the story itself never changes.
func TestTheAnswerFollowsThePagePointedTo(t *testing.T) {
	e := newPointing(t)
	ctx, band := t.Context(), e.make(tenantA, "band", "first", nil, false)
	e.make(tenantA, "story", "s", map[string]any{"more": linkValue(band), "author": band}, true)
	last := map[string]string{}
	step := func(when, slug string) {
		t.Helper()
		for _, path := range []string{"story/s", "story?fields=more,author", "story"} {
			body, etag := e.read(path)
			if etag == last[path] {
				t.Errorf("%s: %s kept its ETag", when, path)
			}
			last[path] = etag
			if got := strings.Contains(fmt.Sprint(body), "slug:"+slug+" type:band"); got != (slug != "") {
				t.Errorf("%s: %s = %v, want slug %q", when, path, body, slug)
			}
		}
	}
	step("a draft", "")
	e.publish(tenantA, band)
	step("published", "first")
	moved := "second"
	if _, err := e.docs.SaveDraft(ctx, tenantA, uuid.MustParse(band), content.DraftInput{Slug: &moved}); err != nil {
		t.Fatal(err)
	}
	if _, etag := e.read("story/s"); etag != last["story/s"] {
		t.Error("an unpublished move changed the answer")
	}
	e.publish(tenantA, band)
	step("moved", "second")
	if _, err := e.docs.Unpublish(ctx, tenantA, uuid.MustParse(band)); err != nil {
		t.Fatal(err)
	}
	step("unpublished", "")
}

// A reference says what the document is, also when the field takes several
// types, and a list of them keeps its order.
func TestReferencesSayWhatTheyName(t *testing.T) {
	e := newPointing(t)
	band, album := e.make(tenantA, "band", "b", nil, true), e.make(tenantA, "album", "a", nil, true)
	e.make(tenantA, "story", "s", map[string]any{"either": album, "related": []any{album, uuid.NewString(), band}}, true)
	body, _ := e.read("story/s")
	ref := func(id, typ, slug string) map[string]any {
		return map[string]any{"ref": map[string]any{"id": id, "type": typ, "slug": slug}}
	}
	if got := dig(t, body, "data", "either"); !reflect.DeepEqual(got, ref(album, "album", "a")) {
		t.Errorf("either = %v", got)
	}
	if got := dig(t, body, "data", "related"); !reflect.DeepEqual(got, []any{ref(album, "album", "a"), ref(band, "band", "b")}) {
		t.Errorf("related = %v", got)
	}
}

// expand and fields work through a field that takes several types and several
// values; a name is right when one of the types has it.
func TestExpandSeveralTypesAndValues(t *testing.T) {
	e := newPointing(t)
	band := e.make(tenantA, "band", "b", map[string]any{"about": "loud"}, true)
	album := e.make(tenantA, "album", "a", map[string]any{"label": "live", "band": band}, true)
	e.make(tenantA, "story", "s", map[string]any{"either": album, "related": []any{band, album}}, true)

	body, _ := e.read("story/s?expand=either,related.band")
	if dig(t, body, "data", "either", "document", "data", "label") != "live" {
		t.Errorf("either = %v", dig(t, body, "data", "either"))
	}
	related := dig(t, body, "data", "related")
	if dig(t, related, 0, "document", "data", "about") != "loud" || dig(t, related, 1, "document", "data", "band", "document", "slug") != "b" {
		t.Errorf("related = %v", related)
	}

	body, _ = e.read("story/s?expand=related&fields=related.label,related.about")
	related = dig(t, body, "data", "related")
	if got := dig(t, related, 0, "document", "data"); !reflect.DeepEqual(got, map[string]any{"about": "loud"}) {
		t.Errorf("the band's fields = %v", got)
	}
	if got := dig(t, related, 1, "document", "data"); !reflect.DeepEqual(got, map[string]any{"label": "live"}) {
		t.Errorf("the album's fields = %v", got)
	}
	if dig(t, related, 0, "ref", "slug") != "b" {
		t.Errorf("fields cut the ref: %v", dig(t, related, 0))
	}
	for query, want := range map[string]string{
		"expand=related.nope":                "unknown field",
		"expand=related.label":               "not a reference",
		"expand=related&fields=related.nope": "unknown field",
		"fields=related.label":               "add it to expand",
	} {
		if rec := get(e.h, "/delivery/v1/story/s?"+query, "", tenantA.String()); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s = %d %s, want 400 with %q", query, rec.Code, rec.Body, want)
		}
	}
}

// countingReads counts what a request reads.
type countingReads struct {
	*content.MemoryStore
	reads int
}

func (c *countingReads) Get(ctx context.Context, tenant, id uuid.UUID) (content.Document, error) {
	c.reads++
	return c.MemoryStore.Get(ctx, tenant, id)
}

func (c *countingReads) List(ctx context.Context, tenant uuid.UUID, f content.ListFilter) ([]content.Document, error) {
	c.reads++
	return c.MemoryStore.List(ctx, tenant, f)
}

type countingAssets struct{ reads int }

func (c *countingAssets) ResolveAsset(ctx context.Context, tenant uuid.UUID, id, locale string) (map[string]any, bool) {
	c.reads++
	return fakeAssets{}.ResolveAsset(ctx, tenant, id, locale)
}

// The pages a list points to are read in one query, however many there are,
// and a file once.
func TestAListReadsWhatItPointsToOnce(t *testing.T) {
	e := newPointing(t)
	for i := range 20 {
		id := e.make(tenantA, "band", fmt.Sprintf("b%d", i), nil, true)
		b := everywhere(id)
		b["more"] = map[string]any{"kind": "asset", "target": []string{"asset-1", "asset-2"}[i%2]}
		e.make(tenantA, "story", fmt.Sprintf("s%d", i), b, true)
	}
	reg, err := (&components.Registries{Store: e.svc.Store}).Registry(t.Context(), tenantA)
	if err != nil {
		t.Fatal(err)
	}
	store, files := &countingReads{MemoryStore: e.docs}, &countingAssets{}
	h := NewRouter(Deps{Store: store, Schemas: schema.Static{R: reg}, Assets: files, TrustHeaderWithoutToken: true})
	for _, path := range []string{"story?fields=*", "story", "story/s3"} {
		store.reads, files.reads = 0, 0
		rec := get(h, "/delivery/v1/"+path, "", tenantA.String())
		most := 2 // the list, and what it points to
		if path == "story/s3" {
			most = 1 // the document itself is read by its address
		}
		if rec.Code != http.StatusOK || store.reads != most || files.reads > 2 {
			t.Errorf("%s = %d with %d reads of documents (want %d) and %d of files (want at most 2)", path, rec.Code, store.reads, most, files.reads)
		}
	}
}
