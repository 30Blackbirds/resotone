package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Field settings per type (US-R207, US-R211, US-R215 to US-R217, US-R229,
// US-R238 to US-R242), through the API.

const componentsPath = "/api/v1/components"

func (e compEnv) saveComp(t *testing.T, c schema.Component, fields ...map[string]any) schema.Component {
	t.Helper()
	rec := do(t, e.h, http.MethodPut, componentsPath+"/"+c.ID.String(), tenantA, map[string]any{"version": c.Version, "fields": fields})
	wantStatus(t, rec, http.StatusOK, "save "+c.Name)
	return decodeInto[schema.Component](t, rec)
}

// deliveredFields are a component's fields in the delivery schema.
func (e compEnv) deliveredFields(t *testing.T, name string) []schema.Field {
	t.Helper()
	h := delivery.NewRouter(delivery.Deps{Store: e.docs, Schemas: e.regs, TrustHeaderWithoutToken: true})
	req := httptest.NewRequest(http.MethodGet, "/delivery/v1/schema", nil)
	req.Header.Set("X-Scope-OrgID", tenantA)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusOK, "delivery schema")
	for _, c := range decodeInto[struct{ Components []schema.Component }](t, rec).Components {
		if c.Name == name {
			return c.Fields
		}
	}
	t.Fatalf("no %s in the delivery schema: %s", name, rec.Body)
	return nil
}

func TestListComponentsWithUsage(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "quote", schema.KindNestable)
	e.createComp(t, "page", schema.KindContentType)
	e.createDoc(t, "page", "home", map[string]any{})

	rec := do(t, e.h, http.MethodGet, componentsPath+"?include=usage", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "list with usage")
	unused := map[string]bool{}
	for _, c := range decodeInto[struct {
		Components []struct {
			Name  string
			Usage *struct{ Unused bool }
		}
	}](t, rec).Components {
		if c.Usage == nil {
			t.Fatalf("%s has no usage: %s", c.Name, rec.Body)
		}
		unused[c.Name] = c.Usage.Unused
	}
	if want := map[string]bool{"quote": true, "page": false}; !reflect.DeepEqual(unused, want) {
		t.Errorf("unused = %v, want %v", unused, want)
	}
	if rec := do(t, e.h, http.MethodGet, componentsPath, tenantA, nil); strings.Contains(rec.Body.String(), `"usage"`) {
		t.Errorf("the plain list carries usage: %s", rec.Body)
	}
	if rec := do(t, e.h, http.MethodGet, componentsPath+"?include=usage", tenantB, nil); strings.TrimSpace(rec.Body.String()) != `{"components":[]}` {
		t.Errorf("another project = %s", rec.Body)
	}
	rec = do(t, e.h, http.MethodGet, componentsPath+"?include=nope", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "unknown include")
}

// US-R211, closed by US-R232: a Components field that allows "card" holds
// several cards directly. No wrapper component is made or needed.
func TestAListOfCardsWithoutAWrapper(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "card", schema.KindNestable, map[string]any{"name": "title", "type": "string"})
	e.createComp(t, "page", schema.KindContentType, map[string]any{"name": "cards", "type": "blocks", "allow": []string{"card"}})
	cards := []any{}
	for i := range 3 {
		cards = append(cards, map[string]any{"_type": "card", "_key": itoa(i), "title": testfake.Album(i).Title})
	}
	d := e.createDoc(t, "page", "home", map[string]any{"cards": cards})
	rec := do(t, e.h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "publish a page with three cards")
	rec = do(t, e.h, http.MethodGet, componentsPath, tenantA, nil)
	if cs := decodeInto[struct{ Components []schema.Component }](t, rec).Components; len(cs) != 2 {
		t.Errorf("components = %d, want only card and page", len(cs))
	}
}

// US-R215 and US-R217: the delivery schema has the saved order, the labels
// and the help texts.
func TestDeliverySchemaFollowsTheSavedFields(t *testing.T) {
	e := newCompEnv(t)
	title := map[string]any{"name": "title", "type": "string"}
	cover := map[string]any{"name": "cover", "type": "asset"}
	genre := map[string]any{"name": "genre", "type": "string"}
	c := e.createComp(t, "release", schema.KindContentType, title, cover, genre)
	genre["label"], genre["help"] = "Main genre", "One word"
	e.saveComp(t, c, title, genre, cover)

	fields := e.deliveredFields(t, "release")
	names := []string{}
	for _, f := range fields {
		names = append(names, f.Name)
	}
	if want := []string{"title", "genre", "cover"}; !reflect.DeepEqual(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}
	if fields[1].Label != "Main genre" || fields[1].Help != "One word" {
		t.Errorf("genre = %+v", fields[1])
	}
}

// What a save refuses, and with which status: 422 for a setting that does not
// hold, 409 for a name that is taken and a field another one waits for.
func TestFieldSettingRefusals(t *testing.T) {
	e := newCompEnv(t)
	plain := func(name string, more ...any) map[string]any {
		f := map[string]any{"name": name, "type": "string"}
		for i := 0; i < len(more); i += 2 {
			f[more[i].(string)] = more[i+1]
		}
		return f
	}
	c := e.createComp(t, "release", schema.KindContentType, plain("a"), plain("b"))
	for _, tt := range []struct {
		name   string
		fields []map[string]any
		status int
		say    string
	}{
		{"two title fields", []map[string]any{plain("a", "useAsTitle", true), plain("b", "useAsTitle", true)}, 422, `"useAsTitle"`},
		{"a condition on itself", []map[string]any{plain("a", "showWhen", "a"), plain("b")}, 422, `"showWhen"`},
		{"a condition cycle", []map[string]any{plain("a", "showWhen", "b"), plain("b", "showWhen", "a")}, 422, `"showWhen"`},
		{"an unknown width", []map[string]any{plain("a", "width", "third"), plain("b")}, 422, `"width"`},
		{"a copy named as another field", []map[string]any{plain("a"), plain("b"), plain("b")}, 409, `"field_taken"`},
	} {
		rec := do(t, e.h, http.MethodPut, componentsPath+"/"+c.ID.String(), tenantA, map[string]any{"version": c.Version, "fields": tt.fields})
		wantStatus(t, rec, tt.status, tt.name)
		if !strings.Contains(rec.Body.String(), tt.say) {
			t.Errorf("%s: %s does not say %s", tt.name, rec.Body, tt.say)
		}
	}

	c = e.saveComp(t, c, plain("a"), plain("b", "showWhen", "a", "group", "SEO", "width", "half", "useAsTitle", true))
	if b := c.Fields[1]; b.ShowWhen != "a" || b.Group != "SEO" || b.Width != schema.WidthHalf || !b.UseAsTitle {
		t.Errorf("saved settings = %+v", b)
	}
	rec := do(t, e.h, http.MethodDelete, componentsPath+"/"+c.ID.String()+"/fields/a", tenantA, nil)
	wantStatus(t, rec, http.StatusConflict, "delete a field another one waits for")
	if !strings.Contains(rec.Body.String(), `"field_is_condition"`) || !strings.Contains(rec.Body.String(), `"fields":["b"]`) {
		t.Errorf("refusal = %s", rec.Body)
	}
}

// US-R241: a hidden required field does not block publishing, and what it
// holds is kept.
func TestHiddenRequiredFieldPublishes(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "release", schema.KindContentType,
		map[string]any{"name": "video", "type": "string"},
		map[string]any{"name": "caption", "type": "string", "required": true, "maxLength": 3, "showWhen": "video"})
	empty := e.createDoc(t, "release", "empty", map[string]any{})
	rec := do(t, e.h, http.MethodPost, path(empty.ID, "/publish"), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "publish with the required field hidden")

	kept := e.createDoc(t, "release", "kept", map[string]any{"caption": "too long"})
	rec = do(t, e.h, http.MethodPost, path(kept.ID, "/publish"), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "publish with a value in the hidden field")
	if d := decodeInto[struct{ Document content.EditorDocument }](t, rec).Document; !strings.Contains(string(d.Body), "too long") {
		t.Errorf("the hidden value is gone: %s", d.Body)
	}

	shown := e.createDoc(t, "release", "shown", map[string]any{"video": "x"})
	rec = do(t, e.h, http.MethodPost, path(shown.ID, "/publish"), tenantA, nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish with the required field shown and empty")
}

// US-R240: the page tree names a document by its type's title field, and by
// the document's own title while that field is empty or none is chosen.
func TestTreeUsesTheTitleField(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "release", schema.KindContentType,
		map[string]any{"name": "heading", "type": "string", "useAsTitle": true})
	e.createComp(t, "page", schema.KindContentType, map[string]any{"name": "heading", "type": "string"})
	album := testfake.Album(0).Title
	e.createDoc(t, "release", "a", map[string]any{"heading": album})
	e.createDoc(t, "release", "b", map[string]any{})
	e.createDoc(t, "page", "c", map[string]any{"heading": album})

	titles := func(query string) []string {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, "/api/v1/documents/tree"+query, tenantA, nil)
		wantStatus(t, rec, http.StatusOK, "tree")
		out := []string{}
		for _, it := range decodeInto[struct{ Documents []content.TreeItem }](t, rec).Documents {
			out = append(out, it.Title)
		}
		return out
	}
	if want := []string{album, "b", "c"}; !reflect.DeepEqual(titles(""), want) {
		t.Errorf("titles = %v, want %v", titles(""), want)
	}
	if got := titles("?q=" + strings.ToLower(strings.Fields(album)[0])); !reflect.DeepEqual(got, []string{album}) {
		t.Errorf("search by the title field = %v", got)
	}
}

// projectAlt is a project rule a test can switch on.
type projectAlt struct {
	on  bool
	err error
}

func (p *projectAlt) Rules(context.Context, uuid.UUID) (media.Rules, error) {
	return media.Rules{MaxBytes: 1 << 20, AllowedTypes: media.AllowedTypes(), RequireAlt: p.on}, p.err
}

type altRefusal struct {
	Code     string
	Problems []schema.Problem
}

// US-R229: a file without alt text cannot be put in a field that requires it.
// When the project's rule is switched on later, images already in use are
// flagged and still publish.
func TestAltTextIsRequiredBeforeUse(t *testing.T) {
	rule := &projectAlt{}
	e := newCompEnv(t, media.WithRules(rule))
	ctx, tid := context.Background(), uuid.MustParse(tenantA)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	upload := func(name string) string {
		t.Helper()
		a, err := e.media.Upload(ctx, tid, name, "", png)
		if err != nil {
			t.Fatal(err)
		}
		return a.ID.String()
	}
	old, plain, described := upload("old.png"), upload("plain.png"), upload("described.png")
	alt := testfake.Text(0)
	if _, err := e.media.Update(ctx, tid, uuid.MustParse(described), media.Patch{Alt: &alt}); err != nil {
		t.Fatal(err)
	}
	e.createComp(t, "hero", schema.KindContentType,
		map[string]any{"name": "image", "type": "asset"},
		map[string]any{"name": "strict", "type": "asset", "requireAlt": true})
	d := e.createDoc(t, "hero", "a", map[string]any{})
	save := func(body map[string]any, want int, what string) altRefusal {
		t.Helper()
		rec := do(t, e.h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"body": body})
		wantStatus(t, rec, want, what)
		return decodeInto[altRefusal](t, rec)
	}

	// The field's own rule, with the project's off.
	save(map[string]any{"image": old}, http.StatusOK, "no rule on image")
	got := save(map[string]any{"image": old, "strict": plain}, http.StatusUnprocessableEntity, "the field's rule")
	if got.Code != "alt_required" || len(got.Problems) != 1 || got.Problems[0].Field != "strict" || got.Problems[0].Asset != plain {
		t.Errorf("refusal = %+v", got)
	}
	save(map[string]any{"image": old, "strict": described}, http.StatusOK, "a file with alt text")

	// The project's rule is switched on: the image in use stays, is flagged
	// and publishes; a new one without alt text is refused.
	rule.on = true
	save(map[string]any{"image": old, "strict": described}, http.StatusOK, "the image already in use")
	ps := e.problems(t, d.ID)
	if len(ps) != 1 || ps[0].Rule != "alt" || !ps[0].Advice {
		t.Errorf("flagged = %+v, want one piece of advice", ps)
	}
	save(map[string]any{"image": plain, "strict": described}, http.StatusUnprocessableEntity, "a new image under the project's rule")
	rec := do(t, e.h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "publish with an old image without alt text")
	check := ScheduleCheck(Deps{Store: e.docs, Schemas: e.regs, Media: e.media})
	if err := check(ctx, tid, content.EditorDocument{Type: "hero", Body: json.RawMessage(`{"image":"` + old + `"}`)}); err != nil {
		t.Errorf("a scheduled publish with an old image = %v", err)
	}

	// The rules cannot be read: nothing is waved through.
	rule.err = errors.New("down")
	rec = do(t, e.h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"body": map[string]any{"image": plain}})
	wantStatus(t, rec, http.StatusInternalServerError, "rules unavailable")
}

func TestAltTextIsRequiredInGlobalSettings(t *testing.T) {
	e := newCompEnv(t, media.WithRules(&projectAlt{on: true}))
	a, err := e.media.Upload(context.Background(), uuid.MustParse(tenantA), "logo.png", "", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	e.createComp(t, "General", schema.KindGlobal, map[string]any{"name": "logo", "type": "asset"})
	rec := do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{"logo": a.ID.String()}})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "a logo without alt text")
	if got := decodeInto[altRefusal](t, rec); got.Code != "alt_required" {
		t.Errorf("refusal = %+v", got)
	}
}

// US-R229, US-R241: an image the draft already holds is not newly placed when
// the condition that hid it is met.
func TestRevealingAnImageIsNotPlacingIt(t *testing.T) {
	rule := &projectAlt{}
	e := newCompEnv(t, media.WithRules(rule))
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	a, err := e.media.Upload(context.Background(), uuid.MustParse(tenantA), "old.png", "", png)
	if err != nil {
		t.Fatal(err)
	}
	e.createComp(t, "hero", schema.KindContentType,
		map[string]any{"name": "video", "type": "string"},
		map[string]any{"name": "poster", "type": "asset", "showWhen": "video"})
	d := e.createDoc(t, "hero", "a", map[string]any{"poster": a.ID.String()})
	rule.on = true
	save := func(body map[string]any, want int, what string) {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"body": body}), want, what)
	}
	save(map[string]any{"poster": a.ID.String(), "video": testfake.Text(0)}, http.StatusOK, "revealing the image the draft had")
	b, err := e.media.Upload(context.Background(), uuid.MustParse(tenantA), "new.png", "", append(png, 1))
	if err != nil {
		t.Fatal(err)
	}
	save(map[string]any{"poster": b.ID.String(), "video": testfake.Text(0)}, http.StatusUnprocessableEntity, "a new image")
}

// US-R229: the rule holds for every way a document is written, not only the
// editor's draft.
func TestAltTextIsRequiredInDirectWrites(t *testing.T) {
	e := newCompEnv(t, media.WithRules(&projectAlt{}))
	a, err := e.media.Upload(context.Background(), uuid.MustParse(tenantA), "plain.png", "", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	e.createComp(t, "hero", schema.KindContentType,
		map[string]any{"name": "heading", "type": "string"},
		map[string]any{"name": "image", "type": "asset", "requireAlt": true})
	d := e.createDoc(t, "hero", "a", map[string]any{})
	image := a.ID.String()
	set := func(v any) map[string]any {
		return map[string]any{"ops": []map[string]any{{"op": "set", "path": "image", "value": v}}}
	}
	for _, tc := range []struct {
		name, method, path string
		body               map[string]any
		ok                 int
	}{
		{"create", http.MethodPost, "/api/v1/documents", map[string]any{"type": "hero", "slug": "b", "title": "b", "body": map[string]any{"image": image}}, http.StatusCreated},
		{"put", http.MethodPut, path(d.ID, ""), map[string]any{"body": map[string]any{"image": image}}, http.StatusOK},
		{"patch", http.MethodPatch, path(d.ID, ""), set(image), http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, e.h, tc.method, tc.path, tenantA, tc.body)
			wantStatus(t, rec, http.StatusUnprocessableEntity, tc.name)
			if got := decodeInto[altRefusal](t, rec); got.Code != "alt_required" || len(got.Problems) != 1 || got.Problems[0].Asset != image {
				t.Errorf("refusal = %+v", got)
			}
		})
	}
	// Alt text on the value itself meets the rule.
	withAlt := map[string]any{"asset": image, "alt": testfake.Text(0)}
	wantStatus(t, do(t, e.h, http.MethodPatch, path(d.ID, ""), tenantA, set(withAlt)), http.StatusOK, "patch with alt text")
}
