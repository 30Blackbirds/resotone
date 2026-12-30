package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// modelEnv is a delivery router over components kept per project, changed
// through the same Service the editor API uses.
type modelEnv struct {
	h    http.Handler
	docs *content.MemoryStore
	svc  *components.Service
}

const modelSecret = "model-preview-secret"

func newModelEnv(t *testing.T) modelEnv {
	t.Helper()
	docs := content.NewMemoryStore()
	store := components.NewMemoryStore(docs)
	regs := &components.Registries{Store: store}
	svc := &components.Service{Store: store, Changed: regs.Invalidate}
	h := NewRouter(Deps{Store: docs, Schemas: regs, TrustHeaderWithoutToken: true, PreviewSecret: modelSecret})
	return modelEnv{h: h, docs: docs, svc: svc}
}

func (e modelEnv) component(t *testing.T, project uuid.UUID, name string, kind schema.Kind, fields ...schema.Field) schema.Component {
	t.Helper()
	ctx := context.Background()
	c, err := e.svc.Create(ctx, project, name, kind)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	for _, f := range fields {
		if c, err = e.svc.AddField(ctx, project, c.ID, components.FieldInput{Field: f}); err != nil {
			t.Fatalf("add %s.%s: %v", name, f.Name, err)
		}
	}
	return c
}

type deliveredModel struct {
	Version       string   `json:"version"`
	DefaultLocale string   `json:"defaultLocale"`
	Languages     []string `json:"languages"`
	Components    []struct {
		Name   string         `json:"name"`
		Kind   schema.Kind    `json:"kind"`
		Fields []schema.Field `json:"fields"`
	} `json:"components"`
	DocTypes map[string]any `json:"docTypes"`
	Blocks   map[string]any `json:"blocks"`
}

func schemaOf(t *testing.T, h http.Handler, project uuid.UUID) (deliveredModel, string) {
	t.Helper()
	rec := get(h, "/delivery/v1/schema", "", project.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("schema = %d %s", rec.Code, rec.Body.String())
	}
	var m deliveredModel
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	return m, rec.Header().Get("ETag")
}

func TestDeliverySchemaOfAnEmptyProject(t *testing.T) {
	e := newModelEnv(t)
	rec := get(e.h, "/delivery/v1/schema", "", tenantA.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("schema = %d", rec.Code)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if got := string(raw["components"]); got != "[]" {
		t.Fatalf("components = %s, want [] (not null)", got)
	}
	m, _ := schemaOf(t, e.h, tenantA)
	if m.Version == "" || m.DefaultLocale != DefaultLocale || !slices.Equal(m.Languages, []string{DefaultLocale}) || len(m.DocTypes) != 0 || len(m.Blocks) != 0 {
		t.Fatalf("empty model = %+v", m)
	}
}

func TestDeliverySchemaServesTheProjectModel(t *testing.T) {
	e := newModelEnv(t)
	ctx := context.Background()
	art := e.component(t, tenantA, "article", schema.KindContentType,
		schema.Field{Name: "headline", Type: schema.TypeString},
		schema.Field{Name: "secret", Type: schema.TypeString})
	e.component(t, tenantA, "banner", schema.KindNestable, schema.Field{Name: "text", Type: schema.TypeString})
	e.component(t, tenantA, "empty", schema.KindGlobal)
	if _, _, err := e.svc.RemoveField(ctx, tenantA, art.ID, "secret", 0); err != nil {
		t.Fatal(err)
	}
	e.component(t, tenantB, "otherProjectType", schema.KindContentType, schema.Field{Name: "x", Type: schema.TypeString})

	m, etag := schemaOf(t, e.h, tenantA)
	names := []string{}
	for _, c := range m.Components {
		names = append(names, c.Name)
		if c.Fields == nil {
			t.Errorf("%s has fields null, want []", c.Name)
		}
		if c.Name == "article" {
			if len(c.Fields) != 1 || c.Fields[0].Name != "headline" {
				t.Errorf("article fields = %+v, want only headline (secret is removed)", c.Fields)
			}
		}
		if c.Name == "otherProjectType" {
			t.Errorf("another project's component is in the model")
		}
	}
	if want := []string{"article", "banner", "empty"}; len(names) != len(want) || names[0] != want[0] || names[1] != want[1] || names[2] != want[2] {
		t.Fatalf("components = %v, want %v", names, want)
	}
	if _, ok := m.DocTypes["article"]; !ok {
		t.Errorf("docTypes has no article: %v", m.DocTypes)
	}
	if _, ok := m.Blocks["banner"]; !ok {
		t.Errorf("blocks has no banner: %v", m.Blocks)
	}

	// The other project sees its own model, never project A's.
	other, otherTag := schemaOf(t, e.h, tenantB)
	if len(other.Components) != 1 || other.Components[0].Name != "otherProjectType" {
		t.Fatalf("project B model = %+v", other.Components)
	}
	if otherTag == etag || other.Version == m.Version {
		t.Errorf("two different models share a version or ETag")
	}

	// Revalidation: the same ETag answers 304 with no body.
	if etag == "" {
		t.Fatal("no ETag")
	}
	rec := getWith(e.h, "/delivery/v1/schema", map[string]string{"If-None-Match": etag})
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("If-None-Match = %d with %d bytes, want 304 and no body", rec.Code, rec.Body.Len())
	}

	// A saved change moves the version and the ETag; the old tag is stale.
	if _, err := e.svc.AddField(ctx, tenantA, art.ID, components.FieldInput{Field: schema.Field{Name: "intro", Type: schema.TypeText}}); err != nil {
		t.Fatal(err)
	}
	after, afterTag := schemaOf(t, e.h, tenantA)
	if after.Version == m.Version || afterTag == etag {
		t.Fatalf("version %q / ETag %q did not change after a field was added", after.Version, afterTag)
	}
	if rec := getWith(e.h, "/delivery/v1/schema", map[string]string{"If-None-Match": etag}); rec.Code != http.StatusOK {
		t.Fatalf("a stale ETag = %d, want 200", rec.Code)
	}
	// A rename, which keeps the fields, is a change too.
	if _, err := e.svc.Rename(ctx, tenantA, art.ID, "story", 0); err != nil {
		t.Fatal(err)
	}
	if renamed, _ := schemaOf(t, e.h, tenantA); renamed.Version == after.Version {
		t.Fatalf("version did not change after a rename")
	}
}

// previewDraft names its project in the token, not in a key: the model it
// renders with is the token's project's.
func TestPreviewDraftUsesTheTokenProjectModel(t *testing.T) {
	e := newModelEnv(t)
	ctx := context.Background()
	// Project A has no "page" type; project B has one whose "related" field
	// is a reference to pages.
	e.component(t, tenantB, "page", schema.KindContentType,
		schema.Field{Name: "related", Type: schema.TypeReference, Refs: []string{"page"}})
	page, err := e.docs.Create(ctx, tenantB, content.CreateInput{Type: "page", Slug: "t", Title: "T"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.docs.Publish(ctx, tenantB, page.ID); err != nil {
		t.Fatal(err)
	}
	target := page.ID.String()
	if _, err := e.docs.Create(ctx, tenantB, content.CreateInput{Type: "page", Slug: "d", Title: "D", Body: json.RawMessage(`{"related":"` + target + `"}`)}); err != nil {
		t.Fatal(err)
	}
	tok := preview.Sign([]byte(modelSecret), preview.Claims{Tenant: tenantB.String(), Type: "page", Slug: "d", Exp: time.Now().Add(time.Minute).Unix()})
	// The key names project A; the token names B. B's model is used.
	rec := get(e.h, "/delivery/v1/preview/page/d?token="+tok, "", tenantA.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body.String())
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	ref, _ := env.Data["related"].(map[string]any)["ref"].(map[string]any)
	if ref["type"] != "page" || ref["id"] != target {
		t.Fatalf("related = %v, want a resolved reference to a page (project B's model)", env.Data["related"])
	}
}

type failingSource struct{}

var errModelDown = errors.New("model store down at 10.0.0.9")

func (failingSource) Registry(context.Context, uuid.UUID) (*schema.Registry, error) {
	return nil, errModelDown
}

// A model that cannot be loaded is a 500 that says nothing, for a key's
// project and for a preview token's.
func TestModelLoadFailureIs500(t *testing.T) {
	var logs bytes.Buffer
	docs := content.NewMemoryStore()
	if _, err := docs.Create(context.Background(), tenantB, content.CreateInput{Type: "page", Slug: "d", Title: "D"}); err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: docs, Schemas: failingSource{}, TrustHeaderWithoutToken: true, PreviewSecret: modelSecret, Logger: slog.New(slog.NewTextHandler(&logs, nil))})

	rec := get(h, "/delivery/v1/schema", "", tenantA.String())
	if rec.Code != http.StatusInternalServerError || bytes.Contains(rec.Body.Bytes(), []byte("10.0.0.9")) {
		t.Fatalf("schema with a failing model = %d %s, want 500 without detail", rec.Code, rec.Body.String())
	}
	tok := preview.Sign([]byte(modelSecret), preview.Claims{Tenant: tenantB.String(), Type: "page", Slug: "d", Exp: time.Now().Add(time.Minute).Unix()})
	rec = get(h, "/delivery/v1/preview/page/d?token="+tok, "", "")
	if rec.Code != http.StatusInternalServerError || bytes.Contains(rec.Body.Bytes(), []byte("10.0.0.9")) {
		t.Fatalf("preview with a failing model = %d %s, want 500 without detail", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(logs.Bytes(), []byte("10.0.0.9")) {
		t.Errorf("the cause was not logged: %s", logs.String())
	}
}

// Without a model source the preview renders with the request's (empty)
// model: the stored body passes through.
func TestPreviewDraftWithoutSchemas(t *testing.T) {
	docs := content.NewMemoryStore()
	if _, err := docs.Create(context.Background(), tenantA, content.CreateInput{Type: "page", Slug: "d", Title: "D", Body: json.RawMessage(`{"x":1}`)}); err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: docs, TrustHeaderWithoutToken: true, PreviewSecret: modelSecret})
	tok := preview.Sign([]byte(modelSecret), preview.Claims{Tenant: tenantA.String(), Type: "page", Slug: "d", Exp: time.Now().Add(time.Minute).Unix()})
	rec := get(h, "/delivery/v1/preview/page/d?token="+tok, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body.String())
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data["x"] != float64(1) {
		t.Fatalf("data = %v, want the body passed through", env.Data)
	}
}

// The envelope resolves one nested component like a block, and lists of
// files and references item by item.
func TestEnvelopeResolvesComponentsAndLists(t *testing.T) {
	reg := schema.Build([]schema.Component{
		{Name: "article", Kind: schema.KindContentType, Fields: []schema.Field{
			{Name: "hero", Type: schema.TypeComponent, Component: "banner"},
			{Name: "typedHero", Type: schema.TypeComponent, Component: "banner"},
			{Name: "oddHero", Type: schema.TypeComponent, Component: "banner"},
			{Name: "unknownHero", Type: schema.TypeComponent, Component: "banner"},
			{Name: "gallery", Type: schema.TypeAsset, Multiple: true},
			{Name: "related", Type: schema.TypeReference, Multiple: true, Refs: []string{"article"}},
			{Name: "anyRef", Type: schema.TypeReference, Refs: []string{"article", "page"}},
			{Name: "oneRef", Type: schema.TypeReference, Ref: "page"},
			{Name: "badRef", Type: schema.TypeReference, Refs: []string{"page"}},
			{Name: "notAList", Type: schema.TypeAsset, Multiple: true},
		}},
		{Name: "banner", Kind: schema.KindNestable, Fields: []schema.Field{
			{Name: "heading", Type: schema.TypeString, I18n: true},
			{Name: "image", Type: schema.TypeAsset},
		}},
	})
	body := `{
		"hero": {"heading": {"da": "Hej", "en": "Hi"}, "image": "asset-1"},
		"typedHero": {"_type": "banner", "_key": "k1", "heading": {"da": "Hej"}},
		"oddHero": "not an object",
		"unknownHero": {"_type": "gone", "heading": "raw"},
		"gallery": ["asset-1", "missing", {"asset": "asset-1", "alt": "A"}],
		"related": ["id-1", "id-2"],
		"anyRef": "id-3",
		"oneRef": "id-4",
		"badRef": 7,
		"notAList": "asset-1"
	}`
	doc := content.Document{ID: uuid.New(), Type: "article", Slug: "a", Body: json.RawMessage(body)}
	env := BuildEnvelope(context.Background(), tenantA, doc, reg, In("en", settings.Only("da")), Resolver{Assets: fakeAssets{}})
	enc, err := json.Marshal(env.Data)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(enc, &data); err != nil {
		t.Fatal(err)
	}

	hero := data["hero"].(map[string]any)
	if hero["_type"] != "banner" || hero["heading"] != "Hi" {
		t.Errorf("hero = %v, want _type banner and heading resolved to en", hero)
	}
	if img, ok := hero["image"].(map[string]any); !ok || img["url"] != "https://cdn.test/x.jpg" || img["id"] != "asset-1" {
		t.Errorf("hero.image = %v, want the resolved asset", hero["image"])
	}
	typed := data["typedHero"].(map[string]any)
	if typed["_type"] != "banner" || typed["_key"] != "k1" || typed["heading"] != "Hej" || !env.LocaleFallback {
		t.Errorf("typedHero = %v (fallback %v), want banner, key kept, da fallback", typed, env.LocaleFallback)
	}
	if data["oddHero"] != "not an object" {
		t.Errorf("oddHero = %v, want passed through", data["oddHero"])
	}
	if u := data["unknownHero"].(map[string]any); u["_type"] != "gone" || u["heading"] != "raw" {
		t.Errorf("unknownHero = %v, want passed through", u)
	}

	gallery := data["gallery"].([]any)
	if len(gallery) != 3 {
		t.Fatalf("gallery = %v", gallery)
	}
	if g0, ok := gallery[0].(map[string]any); !ok || g0["url"] != "https://cdn.test/x.jpg" {
		t.Errorf("gallery[0] = %v, want resolved", gallery[0])
	}
	if gallery[1] != "missing" {
		t.Errorf("gallery[1] = %v, want the unresolved id as stored", gallery[1])
	}
	if g2, ok := gallery[2].(map[string]any); !ok || g2["alt"] != "A" || g2["url"] == nil {
		t.Errorf("gallery[2] = %v, want resolved with alt", gallery[2])
	}

	related := data["related"].([]any)
	for i, want := range []string{"id-1", "id-2"} {
		ref := related[i].(map[string]any)["ref"].(map[string]any)
		if ref["type"] != "article" || ref["id"] != want {
			t.Errorf("related[%d] = %v, want article %s", i, ref, want)
		}
	}
	if ref := data["anyRef"].(map[string]any)["ref"].(map[string]any); ref["type"] != "" || ref["id"] != "id-3" {
		t.Errorf("anyRef = %v, want no single type for two allowed types", ref)
	}
	if ref := data["oneRef"].(map[string]any)["ref"].(map[string]any); ref["type"] != "page" {
		t.Errorf("oneRef = %v, want the older Ref setting's type", ref)
	}
	if data["badRef"] != float64(7) {
		t.Errorf("badRef = %v, want passed through", data["badRef"])
	}
	if nl, ok := data["notAList"].(map[string]any); !ok || nl["url"] == nil {
		t.Errorf("notAList = %v, want a single value resolved as one file", data["notAList"])
	}
}

// What editors call a choice is not a site's business: the schema, its version
// and its ETag are as they were (US-R231).
func TestDeliverySchemaDoesNotNameChoices(t *testing.T) {
	e := newModelEnv(t)
	format := schema.Field{Name: "format", Type: schema.TypeEnum, Options: []string{"lp", "cd"}}
	c := e.component(t, tenantA, "album", schema.KindNestable, format)
	before, etag := schemaOf(t, e.h, tenantA)

	format.OptionNames = map[string]map[string]string{"lp": {"da": "Vinyl-LP", "en": "Vinyl LP"}}
	if _, err := e.svc.Save(context.Background(), tenantA, c.ID, components.SaveInput{Version: c.Version, Fields: []components.FieldInput{{Field: format}}}); err != nil {
		t.Fatal(err)
	}
	body := get(e.h, "/delivery/v1/schema", "", tenantA.String()).Body
	if bytes.Contains(body.Bytes(), []byte("optionNames")) || bytes.Contains(body.Bytes(), []byte("Vinyl")) {
		t.Errorf("the schema names a choice: %s", body)
	}
	if after, now := schemaOf(t, e.h, tenantA); after.Version != before.Version || now != etag {
		t.Errorf("version %s and ETag %s became %s and %s", before.Version, etag, after.Version, now)
	}
	if model, _ := e.svc.Get(context.Background(), tenantA, c.ID); model.Fields[0].OptionNames["lp"]["en"] != "Vinyl LP" {
		t.Error("answering a site took the names from the stored component")
	}
}

// The languages are the project's own, and changing them moves the ETag but not
// the version of the model.
func TestDeliverySchemaTellsTheLanguages(t *testing.T) {
	languages := map[uuid.UUID][]string{tenantA: {"en"}, tenantB: {"en", "fr"}}
	var failed error
	h := NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true, DefaultLocale: "en",
		Languages: func(_ context.Context, project uuid.UUID) (settings.Languages, error) {
			return settings.Languages{All: languages[project], Fallback: true, Chosen: true}, failed
		},
	})
	before, etag := schemaOf(t, h, tenantA)
	languages[tenantA] = []string{"en", "da"}
	after, moved := schemaOf(t, h, tenantA)
	if !slices.Equal(before.Languages, []string{"en"}) || !slices.Equal(after.Languages, []string{"en", "da"}) || after.DefaultLocale != "en" {
		t.Errorf("languages = %v, then %v, default %s", before.Languages, after.Languages, after.DefaultLocale)
	}
	if after.Version != before.Version || moved == etag {
		t.Errorf("version %s then %s, ETag %s then %s; want the same version and another ETag", before.Version, after.Version, etag, moved)
	}
	if other, _ := schemaOf(t, h, tenantB); !slices.Equal(other.Languages, []string{"en", "fr"}) {
		t.Errorf("the other project's languages = %v", other.Languages)
	}
	failed = errors.New("dial 10.0.0.9")
	if rec := get(h, "/delivery/v1/schema", "", tenantA.String()); rec.Code != http.StatusInternalServerError || bytes.Contains(rec.Body.Bytes(), []byte("10.0.0.9")) {
		t.Errorf("languages that cannot be read = %d %s", rec.Code, rec.Body)
	}
}
