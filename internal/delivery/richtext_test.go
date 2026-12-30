package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
)

var errPages = errors.New("the pages cannot be read")

// textCtx is the context of one text: page-1 and asset-1 are there, page-x
// cannot be read and everything else is gone.
func textCtx(withPages, withAssets bool) *resolveCtx {
	rc := &resolveCtx{ctx: context.Background(), tenantID: uuid.New(), lang: In("en", settings.Only("en"))}
	if withAssets {
		rc.assets = fakeAssets{}
	}
	if withPages {
		rc.pages = func(_ context.Context, _ uuid.UUID, id string) (content.Document, error) {
			switch id {
			case "page-1":
				return content.Document{ID: uuid.Nil, Type: "album", Slug: "a"}, nil
			case "page-x":
				return content.Document{}, errPages
			}
			return content.Document{}, content.ErrNotFound
		}
	}
	return rc
}

// linked is a paragraph whose one word has the link given.
func linked(kind, target string) []any {
	return []any{map[string]any{
		"_type": schema.PTBlock, "_key": "b",
		"markDefs": []any{map[string]any{"_type": schema.PTLink, "_key": "l", "kind": kind, "target": target}},
		"children": []any{map[string]any{"_type": "span", "_key": "s", "text": testfake.Band(0).Name, "marks": []any{"strong", "l"}}},
	}}
}

// A link gets where it leads. One that leads nowhere is taken off its words,
// which stay with their other marks, and what is stored is not touched.
func TestTextLinks(t *testing.T) {
	for name, c := range map[string]struct {
		kind, target  string
		pages, assets bool
		adds          map[string]any // nil: the link is gone
		err           error
	}{
		"address":            {schema.LinkURL, "https://example.com", true, true, map[string]any{"href": "https://example.com"}, nil},
		"email":              {schema.LinkEmail, "a@example.com", true, true, map[string]any{"href": "mailto:a@example.com"}, nil},
		"file":               {schema.LinkAsset, "asset-1", true, true, map[string]any{"href": "https://cdn.test/x.jpg"}, nil},
		"file that is gone":  {schema.LinkAsset, "asset-2", true, true, nil, nil},
		"file, no files":     {schema.LinkAsset, "asset-1", true, false, map[string]any{}, nil},
		"page":               {schema.LinkPage, "page-1", true, true, map[string]any{"page": map[string]any{"id": uuid.Nil.String(), "type": "album", "slug": "a"}}, nil},
		"page that is gone":  {schema.LinkPage, "page-2", true, true, nil, nil},
		"page, no pages":     {schema.LinkPage, "page-1", false, true, map[string]any{}, nil},
		"page, store failed": {schema.LinkPage, "page-x", true, true, nil, errPages},
	} {
		t.Run(name, func(t *testing.T) {
			rc, in := textCtx(c.pages, c.assets), linked(c.kind, c.target)
			block := rc.resolveRichText(in).([]any)[0].(map[string]any)
			want, marks := []any{}, []any{"strong"}
			if c.adds != nil {
				link := map[string]any{"_type": schema.PTLink, "_key": "l", "kind": c.kind, "target": c.target}
				for k, v := range c.adds {
					link[k] = v
				}
				want, marks = []any{link}, []any{"strong", "l"}
			}
			if !reflect.DeepEqual(block["markDefs"], want) {
				t.Errorf("markDefs = %v, want %v", block["markDefs"], want)
			}
			span := block["children"].([]any)[0].(map[string]any)
			if span["text"] != testfake.Band(0).Name || !reflect.DeepEqual(span["marks"], marks) {
				t.Errorf("span = %v, want its words with marks %v", span, marks)
			}
			if !errors.Is(rc.err, c.err) {
				t.Errorf("err = %v, want %v", rc.err, c.err)
			}
			if !reflect.DeepEqual(in, linked(c.kind, c.target)) {
				t.Errorf("the stored text was changed: %v", in)
			}
		})
	}
}

// An image gets its file, also inside a paragraph. What is not known, and an
// image whose file is gone, is as it is stored.
func TestTextImagesAndUnknownParts(t *testing.T) {
	const stored = `[
		{"_type":"image","_key":"i","asset":"asset-1","alt":"stage"},
		{"_type":"image","_key":"g","asset":"asset-2"},
		{"_type":"chart","_key":"c","data":[1]},
		"junk",
		{"_type":"block","_key":"p","markDefs":[{"_type":"note","_key":"n"}],"children":["junk",{"_type":"image","_key":"j","asset":"asset-1"}]}
	]`
	var in any
	if err := json.Unmarshal([]byte(stored), &in); err != nil {
		t.Fatal(err)
	}
	out := textCtx(true, true).resolveRichText(in).([]any)
	file := func(v any) any {
		a, _ := v.(map[string]any)["asset"].(map[string]any)
		return a["url"]
	}
	first := out[0].(map[string]any)
	if file(first) != "https://cdn.test/x.jpg" || first["asset"].(map[string]any)["alt"] != "stage" || first["alt"] != nil {
		t.Errorf("image = %v, want its file with the alt text in it", first)
	}
	if !reflect.DeepEqual(out[1:4], in.([]any)[1:4]) {
		t.Errorf("got %v, want it as it is stored", out[1:4])
	}
	p := out[4].(map[string]any)
	if kids := p["children"].([]any); kids[0] != "junk" || file(kids[1]) != "https://cdn.test/x.jpg" {
		t.Errorf("children = %v", kids)
	}
	if !reflect.DeepEqual(p["markDefs"], in.([]any)[4].(map[string]any)["markDefs"]) {
		t.Errorf("markDefs = %v", p["markDefs"])
	}
	if got := textCtx(true, true).resolveRichText("x"); got != "x" {
		t.Errorf("a value that is no list = %v", got)
	}
}

// A request reads a page once, however often it is linked to.
func TestResolverReadsAPageOnce(t *testing.T) {
	store := &countingPages{MemoryStore: content.NewMemoryStore()}
	res, tenant, id := NewResolver(store, nil), uuid.New(), uuid.NewString()
	for range 3 {
		if _, err := res.Pages(context.Background(), tenant, id); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("err = %v, want not found", err)
		}
	}
	if store.gets != 1 {
		t.Errorf("read %d times, want once", store.gets)
	}
}

type countingPages struct {
	*content.MemoryStore
	gets int
}

func (c *countingPages) Get(ctx context.Context, tenant, id uuid.UUID) (content.Document, error) {
	c.gets++
	return c.MemoryStore.Get(ctx, tenant, id)
}

// When the page a text links to cannot be read, the request fails, on a page
// and in a list: a site must not take the answer as a text without the link.
func TestALinkThatCannotBeReadFailsTheRequest(t *testing.T) {
	store := &unreadablePages{MemoryStore: content.NewMemoryStore()}
	body, err := json.Marshal(map[string]any{"intro": linked(schema.LinkPage, uuid.NewString())})
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.Create(t.Context(), tenantA, content.CreateInput{Type: "release", Slug: "one", Title: testfake.Album(0).Title, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Publish(t.Context(), tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	reg := schema.Build([]schema.Component{{Name: "release", Kind: schema.KindContentType, Fields: []schema.Field{{Name: "intro", Type: schema.TypeRichText}}}})
	h := NewRouter(Deps{Store: store, Schemas: schema.Static{R: reg}, TrustHeaderWithoutToken: true})
	for _, url := range []string{"/delivery/v1/release/one", "/delivery/v1/release?fields=intro"} {
		if rec := get(h, url, "", tenantA.String()); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s = %d %s, want 500", url, rec.Code, rec.Body)
		}
	}
}

type unreadablePages struct{ *content.MemoryStore }

func (unreadablePages) Get(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errPages
}

// List fails when it is asked for the pages that are linked to.
func (u unreadablePages) List(ctx context.Context, tenant uuid.UUID, f content.ListFilter) ([]content.Document, error) {
	if len(f.IDs) > 0 {
		return nil, errPages
	}
	return u.MemoryStore.List(ctx, tenant, f)
}
