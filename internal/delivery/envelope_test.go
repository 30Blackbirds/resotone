package delivery

import (
	"context"
	"encoding/json"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/settings"
)

type fakeAssets struct{}

func (fakeAssets) ResolveAsset(_ context.Context, _ uuid.UUID, id, _ string) (map[string]any, bool) {
	if id == "asset-1" {
		return map[string]any{"url": "https://cdn.test/x.jpg", "width": 800, "height": 600}, true
	}
	return nil, false
}

func lessonDoc(t *testing.T) content.Document {
	t.Helper()
	body := `{
		"summary": {"da": "Om kemi", "en": "About chemistry"},
		"estimatedMinutes": 20,
		"body": [
			{"_type": "rich_text", "_key": "a", "value": {"da": "Hej", "en": "Hi"}},
			{"_type": "image", "asset": "asset-1", "alt": {"da": "Diagram"}}
		]
	}`
	return content.Document{
		ID: uuid.New(), Type: "lesson", Slug: "alkaner", Title: "Alkaner",
		Version: 3, Body: json.RawMessage(body),
	}
}

func TestBuildEnvelopeLocaleAndAssets(t *testing.T) {
	env := BuildEnvelope(context.Background(), uuid.New(), lessonDoc(t), fixture.WithImageAlt(), In("da", settings.Only("da")), Resolver{Assets: fakeAssets{}})

	if env.Type != "lesson" || env.Slug != "alkaner" || env.Version != 3 {
		t.Fatalf("envelope meta = %+v", env)
	}
	// data: metadata title + resolved i18n summary + passthrough number.
	if env.Data["title"] != "Alkaner" {
		t.Errorf("data.title = %v", env.Data["title"])
	}
	if env.Data["summary"] != "Om kemi" {
		t.Errorf("data.summary = %v (want da resolution)", env.Data["summary"])
	}
	if env.LocaleFallback {
		t.Error("no fallback expected when da present everywhere")
	}
	// components: rich_text i18n resolved + image asset expanded.
	if len(env.Components) != 2 {
		t.Fatalf("components = %d, want 2", len(env.Components))
	}
	if env.Components[0]["_type"] != "rich_text" || env.Components[0]["value"] != "Hej" {
		t.Errorf("rich_text = %+v", env.Components[0])
	}
	asset, ok := env.Components[1]["asset"].(map[string]any)
	if !ok || asset["url"] != "https://cdn.test/x.jpg" {
		t.Errorf("image asset not expanded: %+v", env.Components[1])
	}
	// §F: image alt is moved INTO the asset object.
	if asset["alt"] != "Diagram" {
		t.Errorf("image asset.alt = %v (want da resolution)", asset["alt"])
	}
}

func TestBuildEnvelopeFallbackFlag(t *testing.T) {
	// Request "en": image.alt only has "da" → fallback flagged.
	env := BuildEnvelope(context.Background(), uuid.New(), lessonDoc(t), fixture.WithImageAlt(), In("en", settings.Only("da")), Resolver{Assets: fakeAssets{}})

	if env.Data["summary"] != "About chemistry" {
		t.Errorf("summary = %v (want en)", env.Data["summary"])
	}
	if env.Components[0]["value"] != "Hi" {
		t.Errorf("rich_text = %v (want en)", env.Components[0]["value"])
	}
	asset, _ := env.Components[1]["asset"].(map[string]any)
	if asset["alt"] != "Diagram" {
		t.Errorf("asset.alt = %v (want da fallback)", asset["alt"])
	}
	if !env.LocaleFallback {
		t.Error("expected LocaleFallback=true (alt fell back to da)")
	}
}

func TestBuildEnvelopeQuizAnswerKey(t *testing.T) {
	doc := content.Document{
		ID: uuid.New(), Type: "quiz", Slug: "q1", Title: "Q1", Version: 1,
		Body: json.RawMessage(`{
			"question": {"da": "Hvor mange?"},
			"type": "single",
			"options": [{"id":"a","label":{"da":"4"},"correct":true},
			            {"id":"b","label":{"da":"2"},"correct":false}],
			"explanation": {"da": "Fire."}
		}`),
	}
	env := BuildEnvelope(context.Background(), uuid.New(), doc, reg(t), In("da", settings.Only("da")), Resolver{Assets: fakeAssets{}})

	// correctOptionIds is derived + INCLUDED (the consumer redacts server-side, §F).
	cids, _ := env.Data["correctOptionIds"].([]any)
	if len(cids) != 1 || cids[0] != "a" {
		t.Fatalf("correctOptionIds = %v, want [a]", env.Data["correctOptionIds"])
	}
	// per-option `correct` is folded away.
	opts, _ := env.Data["options"].([]any)
	first, _ := opts[0].(map[string]any)
	if _, has := first["correct"]; has {
		t.Error("option.correct should be stripped into correctOptionIds")
	}
	if first["label"] != "4" {
		t.Errorf("option label not i18n-resolved: %v", first)
	}
	if env.Data["explanation"] != "Fire." {
		t.Errorf("explanation = %v", env.Data["explanation"])
	}
}

func TestBuildEnvelopeUnknownBlockPassthrough(t *testing.T) {
	doc := content.Document{
		ID: uuid.New(), Type: "lesson", Slug: "x", Title: "X", Version: 1,
		Body: json.RawMessage(`{"body":[{"_type":"future_block","x":1}]}`),
	}
	env := BuildEnvelope(context.Background(), uuid.New(), doc, reg(t), In("da", settings.Only("da")), Resolver{Assets: fakeAssets{}})
	if len(env.Components) != 1 || env.Components[0]["_type"] != "future_block" {
		t.Fatalf("unknown block should pass through raw: %+v", env.Components)
	}
}

// Array items carry their `_key` in delivery, and a reference or an image inside
// an item is shaped exactly like a top-level one ({ref:{id,type}} / resolved asset).
func TestBuildEnvelopeArrayItemKeysReferencesAndImages(t *testing.T) {
	fsys := fstest.MapFS{
		"blocks.yaml":        {Data: []byte("blocks: []\n")},
		"types/product.yaml": {Data: []byte("type: product\nfields:\n  - { name: name, type: string }\n")},
		"types/project.yaml": {Data: []byte(`type: project
fields:
  - name: productBoxes
    type: array
    of:
      - { name: product, type: reference, ref: product }
      - { name: note, type: string }
  - name: gallery
    type: array
    of:
      - { name: asset, type: asset }
      - { name: alt, type: string }
`)},
	}
	r, err := schema.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	doc := content.Document{
		ID: uuid.New(), Type: "project", Slug: "p", Title: "P", Version: 1,
		Body: json.RawMessage(`{
			"productBoxes":[{"_key":"k1","product":"prod-1","note":"n"}],
			"gallery":[{"_key":"g1","asset":"asset-1","alt":"Front"}]
		}`),
	}
	env := BuildEnvelope(context.Background(), uuid.New(), doc, r, In("da", settings.Only("da")), Resolver{Assets: fakeAssets{}})

	box := env.Data["productBoxes"].([]any)[0].(map[string]any)
	if box["_key"] != "k1" {
		t.Errorf("_key not delivered: %v", box)
	}
	ref := box["product"].(map[string]any)["ref"].(map[string]any)
	if ref["id"] != "prod-1" || ref["type"] != "product" {
		t.Errorf("reference in array item = %v, want {ref:{id,type}}", box["product"])
	}
	g := env.Data["gallery"].([]any)[0].(map[string]any)
	if g["_key"] != "g1" || g["alt"] != "Front" {
		t.Errorf("gallery item = %v", g)
	}
	if a, _ := g["asset"].(map[string]any); a["url"] != "https://cdn.test/x.jpg" {
		t.Errorf("asset in array item not resolved: %v", g["asset"])
	}
}

// A doc-level image field delivers the asset id, and the alt set on the field,
// next to url/width/height/sizeBytes. A bare id still works and only gains `id`.
func TestBuildEnvelopeImageFieldAltAndID(t *testing.T) {
	build := func(cover string, locale string) (map[string]any, Envelope) {
		doc := content.Document{
			ID: uuid.New(), Type: "post", Slug: "p", Title: "P", Version: 1,
			Body: json.RawMessage(`{"coverImage":` + cover + `}`),
		}
		env := BuildEnvelope(context.Background(), uuid.New(), doc, reg(t), In(locale, settings.Only("da")), Resolver{Assets: fakeAssets{}})
		m, _ := env.Data["coverImage"].(map[string]any)
		return m, env
	}
	// Bare id: everything delivered before is still there, plus id; no alt key.
	m, _ := build(`"asset-1"`, "da")
	if m["url"] != "https://cdn.test/x.jpg" || m["width"] != 800 || m["height"] != 600 || m["id"] != "asset-1" {
		t.Fatalf("bare id = %v", m)
	}
	if _, has := m["alt"]; has || len(m) != 4 {
		t.Fatalf("bare id gained unexpected keys: %v", m)
	}
	// {asset, alt}.
	m, _ = build(`{"asset":"asset-1","alt":"A red door"}`, "da")
	if m["alt"] != "A red door" || m["id"] != "asset-1" || m["url"] != "https://cdn.test/x.jpg" {
		t.Fatalf("with alt = %v", m)
	}
	if _, leaked := m["asset"]; leaked {
		t.Fatalf("the stored wrapper leaked into delivery: %v", m)
	}
	// i18n alt: requested locale, then the default with the fallback flag.
	m, env := build(`{"asset":"asset-1","alt":{"da":"Rod dor","en":"Red door"}}`, "en")
	if m["alt"] != "Red door" || env.LocaleFallback {
		t.Fatalf("i18n alt en = %v fallback=%v", m, env.LocaleFallback)
	}
	m, env = build(`{"asset":"asset-1","alt":{"da":"Rod dor"}}`, "en")
	if m["alt"] != "Rod dor" || !env.LocaleFallback {
		t.Fatalf("i18n alt fallback = %v fallback=%v", m, env.LocaleFallback)
	}
	// Empty alt: no key.
	m, _ = build(`{"asset":"asset-1","alt":""}`, "da")
	if _, has := m["alt"]; has {
		t.Fatalf("empty alt delivered: %v", m)
	}
	// An asset that does not resolve is passed through as stored, as before.
	doc := content.Document{ID: uuid.New(), Type: "post", Slug: "p", Title: "P", Body: json.RawMessage(`{"coverImage":"gone"}`)}
	env = BuildEnvelope(context.Background(), uuid.New(), doc, reg(t), In("da", settings.Only("da")), Resolver{Assets: fakeAssets{}})
	if env.Data["coverImage"] != "gone" {
		t.Fatalf("unresolved asset = %v, want the stored id", env.Data["coverImage"])
	}
	// The resolver's own map is not mutated (it may be shared or cached).
	shared := map[string]any{"url": "u"}
	rc := &resolveCtx{ctx: context.Background(), assets: sharedAssets{shared}}
	rc.resolveAsset("x")
	if len(shared) != 1 {
		t.Fatalf("resolver map was mutated: %v", shared)
	}
}

type sharedAssets struct{ m map[string]any }

func (s sharedAssets) ResolveAsset(context.Context, uuid.UUID, string, string) (map[string]any, bool) {
	return s.m, true
}
