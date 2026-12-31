package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// textEnv is a project with a text outside components and one inside.
func textEnv(t *testing.T, opts ...media.ServiceOption) compEnv {
	e := newCompEnv(t, opts...)
	e.createComp(t, "quote", schema.KindNestable, map[string]any{"name": "words", "type": "richtext"})
	e.createComp(t, "album", schema.KindContentType,
		map[string]any{"name": "intro", "type": "richtext"},
		map[string]any{"name": "body", "type": "blocks", "allow": []string{"quote"}})
	return e
}

// site asks the delivery API as the site of a project does.
func (e compEnv) site(t *testing.T, tenant, url string) *httptest.ResponseRecorder {
	t.Helper()
	h := delivery.NewRouter(delivery.Deps{Store: e.docs, Schemas: e.regs, Assets: assetsOf{e.media}, PreviewSecret: previewSecret, TrustHeaderWithoutToken: true})
	req := httptest.NewRequest(http.MethodGet, "/delivery/v1"+url, nil)
	if tenant != "" {
		req.Header.Set("X-Scope-OrgID", tenant)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type assetsOf struct{ media *media.Service }

func (a assetsOf) ResolveAsset(ctx context.Context, tenant uuid.UUID, id, _ string) (map[string]any, bool) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	f, err := a.media.Get(ctx, tenant, uid)
	if err != nil {
		return nil, false
	}
	return map[string]any{"url": a.media.URL(f, media.Transform{}), "alt": f.Alt}, true
}

// Every way to write a document refuses a text that is not Portable Text with
// 422, says what it expects, and stores nothing.
func TestRichTextWritesRefuseAnythingElse(t *testing.T) {
	e := textEnv(t)
	e.createComp(t, "General", schema.KindGlobal, map[string]any{"name": "about", "type": "richtext"})
	d := e.createDoc(t, "album", "a", map[string]any{"intro": fixture.Text("kept")})
	for name, w := range map[string]struct {
		method, path string
		body         func(v any) map[string]any
	}{
		"create": {http.MethodPost, "/api/v1/documents", func(v any) map[string]any {
			return map[string]any{"type": "album", "slug": "b", "title": "B", "body": map[string]any{"intro": v}}
		}},
		"in a component": {http.MethodPost, "/api/v1/documents", func(v any) map[string]any {
			return map[string]any{"type": "album", "slug": "b", "title": "B", "body": map[string]any{"body": []any{map[string]any{"_type": "quote", "words": v}}}}
		}},
		"put": {http.MethodPut, path(d.ID, ""), func(v any) map[string]any { return map[string]any{"body": map[string]any{"intro": v}} }},
		"patch": {http.MethodPatch, path(d.ID, ""), func(v any) map[string]any {
			return map[string]any{"ops": []any{map[string]any{"op": "set", "path": "intro", "value": v}}}
		}},
		"draft":  {http.MethodPut, path(d.ID, "/draft"), func(v any) map[string]any { return map[string]any{"body": map[string]any{"intro": v}} }},
		"global": {http.MethodPut, "/api/v1/globals/General/draft", func(v any) map[string]any { return map[string]any{"body": map[string]any{"about": v}} }},
		"preview": {http.MethodPost, "/api/v1/preview/envelope", func(v any) map[string]any {
			return map[string]any{"type": "album", "body": map[string]any{"intro": v}}
		}},
	} {
		for _, bad := range []any{"<p>x</p>", "x", 5, map[string]any{"html": "<p>x</p>"}, []any{"<p>x</p>"}} {
			rec := do(t, e.h, w.method, w.path, tenantA, w.body(bad))
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "invalid_value") {
				t.Errorf("%s %v = %d %s, want 422 invalid_value", name, bad, rec.Code, rec.Body)
			}
		}
		if rec := do(t, e.h, w.method, w.path, tenantA, w.body("x")); !strings.Contains(rec.Body.String(), "must be Portable Text, an array of blocks") {
			t.Errorf("%s does not say what is expected: %s", name, rec.Body)
		}
	}
	docs, err := e.docs.List(context.Background(), uuid.MustParse(tenantA), content.ListFilter{})
	if err != nil || len(docs) != 1 || !strings.Contains(string(docs[0].Body), "kept") {
		t.Errorf("a refused write was stored: %d documents (%v)", len(docs), err)
	}
}

// oldText is what the editor stored before 5.0, and what it says.
var oldText, oldWords = "<h2>" + testfake.Band(0).Name + "</h2><p>R&amp;D <strong>x</strong></p>", testfake.Band(0).Name + "\nR&D x"

func textOf(t *testing.T, raw []byte, at ...any) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	for _, k := range at {
		switch k := k.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				t.Fatalf("no item %d in %s", k, raw)
			}
			v = l[k]
		}
	}
	if _, ok := v.([]any); !ok {
		t.Fatalf("%v is no Portable Text in %s", at, raw)
	}
	return schema.PlainText(v)
}

// A document stored before 5.0 is right everywhere before the command has run.
func TestOlderRichTextReadsRightEverywhere(t *testing.T) {
	e := textEnv(t)
	ctx, tid := context.Background(), uuid.MustParse(tenantA)
	body := func(s string) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"intro": s, "body": []any{map[string]any{"_type": "quote", "_key": "q", "words": s}}})
		return b
	}
	// The store is written to directly, as a server from before 5.0 left it.
	d, err := e.docs.Create(ctx, tid, content.CreateInput{Type: "album", Slug: "older", Title: "Older", Body: body(oldText)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.docs.Publish(ctx, tid, d.ID); err != nil {
		t.Fatal(err)
	}
	draft := body("<p>draft</p>")
	if _, err := e.docs.SaveDraft(ctx, tid, d.ID, content.DraftInput{Body: &draft}); err != nil {
		t.Fatal(err)
	}

	get := func(url string) []byte {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, url, tenantA, nil)
		wantStatus(t, rec, http.StatusOK, url)
		return rec.Body.Bytes()
	}
	served := func(url string) []byte {
		t.Helper()
		rec := e.site(t, tenantA, url)
		wantStatus(t, rec, http.StatusOK, url)
		return rec.Body.Bytes()
	}
	reg, err := e.regs.Registry(ctx, tid)
	if err != nil {
		t.Fatal(err)
	}
	old, err := e.docs.VersionBody(schema.WithRegistry(ctx, reg), tid, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	token := preview.Sign([]byte(previewSecret), preview.Claims{Tenant: tenantA, Type: "album", Slug: "older", Exp: time.Now().Add(time.Hour).Unix()})
	for _, c := range []struct {
		where string
		raw   []byte
		want  string
		at    []any
	}{
		{"the document", get(path(d.ID, "")), oldWords, []any{"body", "intro"}},
		{"the list", get("/api/v1/documents?type=album"), oldWords, []any{"documents", 0, "body", "intro"}},
		{"the draft", get(path(d.ID, "/draft")), "draft", []any{"body", "body", 0, "words"}},
		{"history", old.Body, oldWords, []any{"intro"}},
		{"the JSON view", get(path(d.ID, "/json?state=draft")), "draft", []any{"data", "intro"}},
		{"delivery", served("/album/older"), oldWords, []any{"data", "intro"}},
		{"delivery, in a component", served("/album/older"), oldWords, []any{"components", 0, "words"}},
		{"a delivery list", served("/album?fields=intro"), oldWords, []any{"items", 0, "data", "intro"}},
		{"the preview of a draft", served("/preview/album/older?token=" + token), "draft", []any{"data", "intro"}},
	} {
		if s := textOf(t, c.raw, c.at...); s != c.want {
			t.Errorf("%s = %q, want %q", c.where, s, c.want)
		}
	}

	// A save that touches one text keeps the other, and stores both converted.
	rec := do(t, e.h, http.MethodPost, path(d.ID, "/versions/1/restore"), tenantA, map[string]any{})
	wantStatus(t, rec, http.StatusOK, "restore")
	if s := textOf(t, rec.Body.Bytes(), "body", "body", 0, "words"); s != oldWords {
		t.Errorf("restored = %q", s)
	}
	wantStatus(t, do(t, e.h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil), http.StatusOK, "publish")
	if raw := e.stored(t, d.ID); bytes.Contains(raw, []byte("<h2>")) {
		t.Errorf("published an older text again: %s", raw)
	}
}

// stored is a document's body as it is in the store.
func (e compEnv) stored(t *testing.T, id uuid.UUID) []byte {
	t.Helper()
	d, err := e.docs.Get(context.Background(), uuid.MustParse(tenantA), id)
	if err != nil {
		t.Fatal(err)
	}
	return d.Body
}

// A version planned before 5.0 is checked and published as any other.
func TestOlderPlannedVersionIsPublished(t *testing.T) {
	e := textEnv(t)
	ctx, tid := context.Background(), uuid.MustParse(tenantA)
	plan := func(slug, text string) uuid.UUID {
		b, _ := json.Marshal(map[string]any{"intro": text})
		d, err := e.docs.Create(ctx, tid, content.CreateInput{Type: "album", Slug: slug, Title: slug, Body: b})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.docs.SetSchedule(ctx, tid, d.ID, time.Now().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	plan("planned", oldText)
	run, err := e.docs.RunDueSchedules(ServerContext(ctx, e.regs, ""), time.Now().Add(time.Hour), ScheduleCheck(Deps{Store: e.docs, Schemas: e.regs, Media: e.media}))
	if err != nil || run.Published != 1 {
		t.Fatalf("run = %+v, %v", run, err)
	}
	rec := e.site(t, tenantA, "/album/planned")
	if s := textOf(t, rec.Body.Bytes(), "data", "intro"); s != oldWords {
		t.Errorf("served = %q", s)
	}
}

func linkTo(kind, target string) []any {
	text := fixture.Text("words")
	b := text[0].(map[string]any)
	b["markDefs"] = []any{map[string]any{"_type": "link", "_key": "l", "kind": kind, "target": target, "newTab": true}}
	b["children"].([]any)[0].(map[string]any)["marks"] = []any{"strong", "l"}
	return text
}

// A link to a page is stored by the page's id and served with where the page
// is now. A page that is not published, is gone or is another project's leaves
// the words and nothing about itself.
func TestRichTextLinksAreServed(t *testing.T) {
	e := textEnv(t)
	target := e.createDoc(t, "album", "target", map[string]any{})
	d := e.createDoc(t, "album", "a", map[string]any{
		"intro": linkTo("page", target.ID.String()),
		"body":  []any{map[string]any{"_type": "quote", "words": linkTo("url", "mailto:mail@example.com")}},
	})
	publish := func(id uuid.UUID) {
		wantStatus(t, do(t, e.h, http.MethodPost, path(id, "/publish"), tenantA, nil), http.StatusOK, "publish")
	}
	publish(d.ID)
	type served struct {
		Data struct {
			Intro []struct {
				MarkDefs []map[string]any
				Children []struct {
					Text  string
					Marks []string
				}
			}
		}
		Components []struct {
			Words []struct{ MarkDefs []map[string]any }
		}
	}
	read := func() served { return decodeInto[served](t, e.site(t, tenantA, "/album/a")) }

	if got := read().Data.Intro[0]; len(got.MarkDefs) != 0 || fmt.Sprint(got.Children[0]) != "{words [strong]}" {
		t.Errorf("a link to a draft = %+v; want its words only", got)
	}
	publish(target.ID)
	got := read()
	def := got.Data.Intro[0].MarkDefs[0]
	if want := map[string]any{"id": target.ID.String(), "type": "album", "slug": "target"}; fmt.Sprint(def["page"]) != fmt.Sprint(want) || def["kind"] != "page" || def["newTab"] != true {
		t.Errorf("a link to a page = %v", def)
	}
	if def := got.Components[0].Words[0].MarkDefs[0]; def["href"] != "mailto:mail@example.com" {
		t.Errorf("a link to an address = %v", def)
	}
	wantStatus(t, do(t, e.h, http.MethodPut, path(target.ID, "/draft"), tenantA, map[string]any{"slug": "moved"}), http.StatusOK, "move")
	publish(target.ID)
	if def := read().Data.Intro[0].MarkDefs[0]; def["page"].(map[string]any)["slug"] != "moved" {
		t.Errorf("after the page moved = %v", def)
	}
	wantStatus(t, do(t, e.h, http.MethodDelete, path(target.ID, ""), tenantA, nil), http.StatusOK, "delete")
	if got := read().Data.Intro[0]; len(got.MarkDefs) != 0 || got.Children[0].Text != "words" {
		t.Errorf("a link to a deleted page = %+v", got)
	}
}

func pngFile(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func imageText(id, alt string) []any {
	img := map[string]any{"_type": "image", "_key": "i", "asset": id}
	if alt != "" {
		img["alt"] = alt
	}
	return append(fixture.Text("words"), img)
}

// An image in a text is stored by the file's id, served like an asset field,
// counted where the file is used, and follows the alt text rule.
func TestRichTextImages(t *testing.T) {
	rule := &projectAlt{}
	e := textEnv(t, media.WithRules(rule))
	a, err := e.media.Upload(context.Background(), uuid.MustParse(tenantA), "cover.png", "", pngFile(t))
	if err != nil {
		t.Fatal(err)
	}
	id := a.ID.String()
	d := e.createDoc(t, "album", "a", map[string]any{"intro": imageText(id, "")})
	wantStatus(t, do(t, e.h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil), http.StatusOK, "publish")

	rule.on = true
	save := func(text []any) int {
		return do(t, e.h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"body": map[string]any{"intro": text}}).Code
	}
	if code := save(append([]any{map[string]any{"_type": "block", "_key": "new", "children": []any{}}}, imageText(id, "")...)); code != http.StatusOK {
		t.Errorf("a paragraph before an image that was there = %d, want 200", code)
	}
	b, err := e.media.Upload(context.Background(), uuid.MustParse(tenantA), "other.png", "", append(pngFile(t), 0))
	if err != nil {
		t.Fatal(err)
	}
	if code := save(imageText(b.ID.String(), "")); code != http.StatusUnprocessableEntity {
		t.Errorf("a new image without alt text = %d, want 422", code)
	}
	if code := save(imageText(b.ID.String(), "a stage")); code != http.StatusOK {
		t.Errorf("a new image with alt text = %d, want 200", code)
	}
	wantStatus(t, do(t, e.h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil), http.StatusOK, "publish again")
	got := decodeInto[struct {
		Data struct{ Intro []map[string]any }
	}](t, e.site(t, tenantA, "/album/a")).Data.Intro[1]
	asset, _ := got["asset"].(map[string]any)
	if asset["id"] != b.ID.String() || asset["alt"] != "a stage" || !strings.HasPrefix(fmt.Sprint(asset["url"]), "https://cdn.test/") {
		t.Errorf("served image = %v", got)
	}
	if paths := media.FieldPaths(e.stored(t, d.ID), b.ID.String()); len(paths) == 0 {
		t.Error("the image is not counted where the file is used")
	}
}

// An id of another project does not resolve and says nothing about what it is.
func TestRichTextStaysInItsProject(t *testing.T) {
	e := textEnv(t)
	other := uuid.MustParse(tenantB)
	ctx := context.Background()
	secret, err := e.media.Upload(ctx, other, "secret-plan.png", "", pngFile(t))
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := e.docs.Create(ctx, other, content.CreateInput{Type: "album", Slug: "secret-page", Title: "Secret", Body: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.docs.Publish(ctx, other, hidden.ID); err != nil {
		t.Fatal(err)
	}
	text := append(imageText(secret.ID.String(), ""), linkTo("page", hidden.ID.String())...)
	text = append(text, linkTo("asset", secret.ID.String())...)
	for i, b := range text {
		b.(map[string]any)["_key"] = fmt.Sprint("k", i)
	}
	d := e.createDoc(t, "album", "a", map[string]any{"intro": text})
	for i, p := range e.problems(t, d.ID) {
		if strings.Contains(strings.ToLower(p.Message), "secret") {
			t.Errorf("problem %d tells about the other project: %s", i, p.Message)
		}
	}
	// Published by going past the rules, to see what delivery does on its own.
	if _, err := e.docs.Publish(ctx, uuid.MustParse(tenantA), d.ID); err != nil {
		t.Fatal(err)
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"delivery": e.site(t, tenantA, "/album/a"),
		"preview": do(t, e.h, http.MethodPost, "/api/v1/preview/envelope", tenantA, map[string]any{
			"type": "album", "body": map[string]any{"intro": text},
		}),
	} {
		wantStatus(t, rec, http.StatusOK, name)
		if s := rec.Body.String(); strings.Contains(s, "secret") || strings.Contains(s, "cdn.test") || strings.Contains(s, "markDefs\":[{") {
			t.Errorf("%s resolved something of another project: %s", name, s)
		}
	}
	if ps := e.problems(t, d.ID); len(ps) != 3 {
		t.Errorf("problems = %+v, want one for each of the three", ps)
	}
}

// A text that is too large or nests too deep is refused in words, and nothing
// of it is stored.
func TestRichTextHasLimits(t *testing.T) {
	e := textEnv(t)
	large := fixture.Text(strings.Repeat("la ", 1<<19))
	var deep any = "la"
	for range 60 {
		deep = []any{deep}
	}
	for name, c := range map[string]struct {
		text   any
		status int
		says   string
	}{
		"large": {large, http.StatusRequestEntityTooLarge, "larger than 1 MiB"},
		"deep":  {[]any{map[string]any{"_type": "chart", "data": deep}}, http.StatusUnprocessableEntity, "nests deeper than"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "album", "slug": name, "title": testfake.Band(0).Name, "body": map[string]any{"intro": c.text}})
			if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.says) {
				t.Fatalf("got %d %.200s, want %d with %q", rec.Code, rec.Body.String(), c.status, c.says)
			}
		})
	}
}
