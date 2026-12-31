package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// compEnv is a router whose content model lives in a components store beside
// the documents, wired as app.Run wires it: a component change drops the
// project's cached registry, so the next document request sees it.
type compEnv struct {
	h     http.Handler
	docs  *content.MemoryStore
	media *media.Service
	svc   *components.Service
	regs  *components.Registries
	logs  *bytes.Buffer
	conf  settings.Store
}

func newCompEnv(t *testing.T, opts ...media.ServiceOption) compEnv {
	t.Helper()
	docs := content.NewMemoryStore()
	store := components.NewMemoryStore(docs)
	regs := &components.Registries{Store: store}
	svc := &components.Service{Store: store, Changed: regs.Invalidate}
	mediaSvc := media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"), opts...)
	var logs bytes.Buffer
	conf := settings.NewMemoryStore()
	h := NewRouter(Deps{
		Store:      docs,
		Schemas:    regs,
		Components: svc,
		Media:      mediaSvc,
		Assets:     assetsOf{mediaSvc},
		Settings:   conf,
		Logger:     slog.New(slog.NewTextHandler(&logs, nil)),
	})
	return compEnv{h: h, docs: docs, media: mediaSvc, svc: svc, regs: regs, logs: &logs, conf: conf}
}

// doRaw sends body as it is, so a test can send JSON a map cannot express.
func doRaw(t *testing.T, h http.Handler, method, path, tenant, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if tenant != "" {
		req.Header.Set("X-Dev-Tenant", tenant)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeInto[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s = %d %s, want %d", what, rec.Code, strings.TrimSpace(rec.Body.String()), want)
	}
}

// createComp makes a component through the API and adds the fields given.
func (e compEnv) createComp(t *testing.T, name string, kind schema.Kind, fields ...map[string]any) schema.Component {
	t.Helper()
	rec := do(t, e.h, http.MethodPost, "/api/v1/components", tenantA, map[string]any{"name": name, "kind": kind})
	wantStatus(t, rec, http.StatusCreated, "create "+name)
	c := decodeInto[schema.Component](t, rec)
	for _, f := range fields {
		rec = do(t, e.h, http.MethodPost, "/api/v1/components/"+c.ID.String()+"/fields", tenantA, f)
		wantStatus(t, rec, http.StatusCreated, "add field to "+name)
		c = decodeInto[schema.Component](t, rec)
	}
	return c
}

func (e compEnv) createDoc(t *testing.T, typ, slug string, body map[string]any) content.Document {
	t.Helper()
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": typ, "slug": slug, "title": slug, "body": body})
	wantStatus(t, rec, http.StatusCreated, "create document "+slug)
	return decodeInto[content.Document](t, rec)
}

func (e compEnv) problems(t *testing.T, id uuid.UUID) []schema.Problem {
	t.Helper()
	rec := do(t, e.h, http.MethodGet, "/api/v1/documents/"+id.String()+"/problems", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "problems")
	return decodeInto[struct {
		Problems []schema.Problem `json:"problems"`
	}](t, rec).Problems
}

func hasRule(ps []schema.Problem, field, rule string) bool {
	for _, p := range ps {
		if p.Field == field && p.Rule == rule {
			return true
		}
	}
	return false
}

func errorOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return decodeInto[map[string]any](t, rec)["error"].(string)
}

func TestComponentCreateListGet(t *testing.T) {
	e := newCompEnv(t)

	rec := do(t, e.h, http.MethodGet, "/api/v1/components", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "empty list")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"components":[]}` {
		t.Fatalf("empty list body = %s, want {\"components\":[]}", got)
	}

	rec = do(t, e.h, http.MethodPost, "/api/v1/components", tenantA, map[string]any{"name": "article", "kind": "content_type"})
	wantStatus(t, rec, http.StatusCreated, "create")
	c := decodeInto[schema.Component](t, rec)
	if c.ID == uuid.Nil || c.Name != "article" || c.Kind != schema.KindContentType || c.Version != 1 || c.Fields == nil || len(c.Fields) != 0 {
		t.Fatalf("created = %+v, want article content_type v1 with no fields", c)
	}
	if !strings.Contains(e.logs.String(), "component.created") {
		t.Errorf("create was not audited: %s", e.logs.String())
	}
	e.createComp(t, "banner", schema.KindNestable)

	rec = do(t, e.h, http.MethodGet, "/api/v1/components", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "list")
	list := decodeInto[struct {
		Components []schema.Component `json:"components"`
	}](t, rec).Components
	if len(list) != 2 || list[0].Name != "article" || list[1].Name != "banner" {
		t.Fatalf("list = %+v, want article, banner (by name)", list)
	}
	// Another project sees none of them.
	rec = do(t, e.h, http.MethodGet, "/api/v1/components", tenantB, nil)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != `{"components":[]}` {
		t.Fatalf("tenant B list = %d %s, want 200 and no components", rec.Code, got)
	}

	rec = do(t, e.h, http.MethodGet, "/api/v1/components/"+c.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "get")
	if got := decodeInto[schema.Component](t, rec); got.ID != c.ID || got.Name != "article" {
		t.Fatalf("get = %+v", got)
	}
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/"+c.ID.String(), tenantB, nil)
	wantStatus(t, rec, http.StatusNotFound, "get from another project")
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/"+uuid.NewString(), tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "get unknown")
	if msg := errorOf(t, rec); msg != "no such component" {
		t.Errorf("unknown component error = %q", msg)
	}
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/not-a-uuid", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "get invalid id")
	if msg := errorOf(t, rec); msg != "invalid component id" {
		t.Errorf("invalid id error = %q", msg)
	}
}

func TestComponentCreateRefusals(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "article", schema.KindContentType)

	cases := []struct {
		name, body string
		status     int
		problems   bool
	}{
		{"name taken, case ignored", `{"name":"Article","kind":"nestable"}`, http.StatusConflict, false},
		{"invalid kind", `{"name":"x","kind":"widget"}`, http.StatusUnprocessableEntity, false},
		{"missing kind", `{"name":"x"}`, http.StatusUnprocessableEntity, false},
		{"invalid name", `{"name":"1bad","kind":"nestable"}`, http.StatusUnprocessableEntity, true},
		{"empty name", `{"name":"","kind":"nestable"}`, http.StatusUnprocessableEntity, true},
		{"reserved name", `{"name":"schema","kind":"content_type"}`, http.StatusUnprocessableEntity, true},
		{"unknown member", `{"name":"x","kind":"nestable","bogusMember":"red"}`, http.StatusBadRequest, false},
		{"not JSON", `{"name":`, http.StatusBadRequest, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRaw(t, e.h, http.MethodPost, "/api/v1/components", tenantA, tc.body)
			wantStatus(t, rec, tc.status, tc.name)
			body := decodeInto[map[string]any](t, rec)
			if _, ok := body["error"].(string); !ok {
				t.Fatalf("body %v has no error", body)
			}
			ps, ok := body["problems"].([]any)
			if tc.problems != (ok && len(ps) > 0) {
				t.Fatalf("problems = %v, want problems: %v", body["problems"], tc.problems)
			}
		})
	}
	rec := doRaw(t, e.h, http.MethodPost, "/api/v1/components", tenantA, `{"name":"x","kind":"nestable","bogusMember":"red"}`)
	if msg := errorOf(t, rec); !strings.Contains(msg, "bogusMember") {
		t.Errorf("unknown member error %q does not name the member", msg)
	}
}

func TestComponentFieldsAndSave(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "headline", "type": "string"})
	base := "/api/v1/components/" + c.ID.String()
	if c.Version != 2 || len(c.Fields) != 1 || c.Fields[0].Name != "headline" {
		t.Fatalf("after add field: %+v", c)
	}

	// Adding a field whose name the component already has.
	rec := do(t, e.h, http.MethodPost, base+"/fields", tenantA, map[string]any{"name": "headline", "type": "text"})
	wantStatus(t, rec, http.StatusConflict, "add duplicate field")
	// A field whose settings contradict each other.
	rec = doRaw(t, e.h, http.MethodPost, base+"/fields", tenantA, `{"name":"rating","type":"number","min":5,"max":1}`)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "add field with bad settings")
	body := decodeInto[struct {
		Error    string                  `json:"error"`
		Problems []schema.SettingProblem `json:"problems"`
	}](t, rec)
	if len(body.Problems) != 1 || body.Problems[0].Field != "rating" || body.Problems[0].Setting != "min" {
		t.Fatalf("settings problems = %+v, want one on rating.min", body.Problems)
	}
	rec = doRaw(t, e.h, http.MethodPost, base+"/fields", tenantA, `{"name":"x","type":"string","bogusMember":"red"}`)
	wantStatus(t, rec, http.StatusBadRequest, "add field with unknown member")
	rec = do(t, e.h, http.MethodPost, "/api/v1/components/"+uuid.NewString()+"/fields", tenantA, map[string]any{"name": "x", "type": "string"})
	wantStatus(t, rec, http.StatusNotFound, "add field to unknown component")
	rec = do(t, e.h, http.MethodPost, "/api/v1/components/nope/fields", tenantA, map[string]any{"name": "x", "type": "string"})
	wantStatus(t, rec, http.StatusBadRequest, "add field to invalid id")

	// Save: stale version, a dropped field, a rename from a field that is not
	// there, an unknown member, then a good save.
	rec = do(t, e.h, http.MethodPut, base, tenantA, map[string]any{"version": 1, "fields": []any{map[string]any{"name": "headline", "type": "string"}}})
	wantStatus(t, rec, http.StatusConflict, "stale save")
	if msg := errorOf(t, rec); !strings.Contains(msg, "reload") {
		t.Errorf("stale error = %q", msg)
	}
	rec = do(t, e.h, http.MethodPut, base, tenantA, map[string]any{"version": c.Version, "fields": []any{}})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "save leaving out a field")
	rec = do(t, e.h, http.MethodPut, base, tenantA, map[string]any{"version": c.Version, "fields": []any{
		map[string]any{"name": "headline", "type": "string"},
		map[string]any{"name": "teaser", "type": "string", "renamedFrom": "ghost"},
	}})
	wantStatus(t, rec, http.StatusNotFound, "rename from an unknown field")
	if msg := errorOf(t, rec); msg != "no such field" {
		t.Errorf("unknown field error = %q", msg)
	}
	rec = doRaw(t, e.h, http.MethodPut, base, tenantA, `{"version":2,"fields":[],"extra":true}`)
	wantStatus(t, rec, http.StatusBadRequest, "save with unknown member")
	rec = do(t, e.h, http.MethodPut, "/api/v1/components/bad", tenantA, map[string]any{"version": 1})
	wantStatus(t, rec, http.StatusBadRequest, "save invalid id")

	rec = do(t, e.h, http.MethodPut, base, tenantA, map[string]any{"version": c.Version, "fields": []any{
		map[string]any{"name": "headline", "type": "string", "required": true},
		map[string]any{"name": "intro", "type": "text"},
	}, "listColumns": []string{"headline"}})
	wantStatus(t, rec, http.StatusOK, "save")
	c = decodeInto[schema.Component](t, rec)
	if c.Version != 3 || len(c.Fields) != 2 || !c.Fields[0].Required || c.Fields[1].Name != "intro" || len(c.ListColumns) != 1 {
		t.Fatalf("saved = %+v", c)
	}
	if !strings.Contains(e.logs.String(), "component.saved") {
		t.Errorf("save was not audited")
	}

	// The document routes see the saved model at once.
	rec = do(t, e.h, http.MethodGet, "/api/v1/schema/article", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "schema of the new type")
	if !strings.Contains(rec.Body.String(), `"intro"`) {
		t.Fatalf("schema does not show the saved field: %s", rec.Body.String())
	}

	// field-types is the picker's catalog.
	rec = do(t, e.h, http.MethodGet, "/api/v1/field-types", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "field types")
	ft := decodeInto[struct {
		FieldTypes []schema.FieldTypeInfo `json:"fieldTypes"`
		AssetKinds []string               `json:"assetKinds"`
		Formatting []string               `json:"formatting"`
	}](t, rec)
	if len(ft.FieldTypes) != len(schema.FieldTypes) || len(ft.AssetKinds) == 0 || len(ft.Formatting) == 0 {
		t.Fatalf("field types = %+v", ft)
	}
}

func TestComponentRenameAndKind(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "article", schema.KindContentType, map[string]any{"name": "headline", "type": "string"})
	e.createComp(t, "page", schema.KindContentType)
	base := "/api/v1/components/" + c.ID.String()
	d := e.createDoc(t, "article", "a", map[string]any{"headline": "Hi"})

	rec := do(t, e.h, http.MethodPatch, base, tenantA, map[string]any{"kind": "nestable"})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "kind change")
	if msg := errorOf(t, rec); !strings.Contains(msg, "kind") {
		t.Errorf("kind error = %q", msg)
	}
	rec = do(t, e.h, http.MethodPatch, base, tenantA, map[string]any{})
	wantStatus(t, rec, http.StatusBadRequest, "nothing to change")
	rec = doRaw(t, e.h, http.MethodPatch, base, tenantA, `{"name":"x","version":2,"bogusMember":1}`)
	wantStatus(t, rec, http.StatusBadRequest, "unknown member")
	rec = do(t, e.h, http.MethodPatch, base, tenantA, map[string]any{"name": "Page", "version": c.Version})
	wantStatus(t, rec, http.StatusConflict, "rename to a taken name")
	rec = do(t, e.h, http.MethodPatch, base, tenantA, map[string]any{"name": "1bad", "version": c.Version})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "rename to an invalid name")
	if ps := decodeInto[map[string]any](t, rec)["problems"]; ps == nil {
		t.Errorf("invalid name answer has no problems")
	}
	rec = do(t, e.h, http.MethodPatch, base, tenantA, map[string]any{"name": "story", "version": c.Version + 5})
	wantStatus(t, rec, http.StatusConflict, "stale rename")
	rec = do(t, e.h, http.MethodPatch, "/api/v1/components/"+uuid.NewString(), tenantA, map[string]any{"name": "story"})
	wantStatus(t, rec, http.StatusNotFound, "rename unknown")
	rec = do(t, e.h, http.MethodPatch, "/api/v1/components/x", tenantA, map[string]any{"name": "story"})
	wantStatus(t, rec, http.StatusBadRequest, "rename invalid id")

	rec = do(t, e.h, http.MethodPatch, base, tenantA, map[string]any{"name": "story", "version": c.Version})
	wantStatus(t, rec, http.StatusOK, "rename")
	if got := decodeInto[schema.Component](t, rec); got.Name != "story" || got.Version != c.Version+1 {
		t.Fatalf("renamed = %+v", got)
	}
	// The document followed its type.
	rec = do(t, e.h, http.MethodGet, "/api/v1/documents/"+d.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "get document")
	if got := decodeInto[content.Document](t, rec); got.Type != "story" {
		t.Fatalf("document type after rename = %q, want story", got.Type)
	}
	if !strings.Contains(e.logs.String(), "component.renamed") {
		t.Errorf("rename was not audited")
	}
}

func TestComponentUsageAndDelete(t *testing.T) {
	e := newCompEnv(t)
	art := e.createComp(t, "article", schema.KindContentType, map[string]any{"name": "headline", "type": "string"})
	unused := e.createComp(t, "draftType", schema.KindContentType)
	e.createDoc(t, "article", "a", map[string]any{"headline": "Hi"})

	rec := do(t, e.h, http.MethodGet, "/api/v1/components/"+unused.ID.String()+"/usage", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "usage of an unused component")
	if u := decodeInto[components.Usage](t, rec); !u.Unused || u.Documents != 0 || len(u.Fields) != 0 {
		t.Fatalf("usage = %+v, want unused", u)
	}
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/"+art.ID.String()+"/usage", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "usage")
	if u := decodeInto[components.Usage](t, rec); u.Unused || u.Documents != 1 {
		t.Fatalf("usage = %+v, want one document", u)
	}
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/"+uuid.NewString()+"/usage", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "usage of unknown")
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/x/usage", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "usage invalid id")

	rec = do(t, e.h, http.MethodDelete, "/api/v1/components/"+art.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusConflict, "delete a used component")
	inUse := decodeInto[struct {
		Error string           `json:"error"`
		Usage components.Usage `json:"usage"`
	}](t, rec)
	if inUse.Usage.Documents != 1 || inUse.Error == "" {
		t.Fatalf("in-use answer = %+v", inUse)
	}

	rec = do(t, e.h, http.MethodDelete, "/api/v1/components/"+unused.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusNoContent, "delete unused")
	rec = do(t, e.h, http.MethodGet, "/api/v1/components/"+unused.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "get deleted")
	rec = do(t, e.h, http.MethodDelete, "/api/v1/components/"+unused.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "delete twice")
	rec = do(t, e.h, http.MethodDelete, "/api/v1/components/x", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "delete invalid id")
	if !strings.Contains(e.logs.String(), "component.deleted") {
		t.Errorf("delete was not audited")
	}
}

func TestComponentTypePreviewAndLoss(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "headline", "type": "string"},
		map[string]any{"name": "mood", "type": "string"})
	e.createDoc(t, "article", "a", map[string]any{"headline": "Hi", "mood": "happy"})
	e.createDoc(t, "article", "b", map[string]any{"headline": "Ho", "mood": "sad"})
	base := "/api/v1/components/" + c.ID.String()

	preview := func(field string, to map[string]any) components.TypePreview {
		t.Helper()
		rec := do(t, e.h, http.MethodPost, base+"/fields/"+field+"/type-preview", tenantA, to)
		wantStatus(t, rec, http.StatusOK, "type preview")
		return decodeInto[components.TypePreview](t, rec)
	}
	if p := preview("headline", map[string]any{"name": "headline", "type": "text"}); p.Values != 2 || p.Convert != 2 || p.Dropped != nil {
		t.Fatalf("text -> textarea = %+v, want 2 values, all kept", p)
	}
	if p := preview("headline", map[string]any{"name": "headline", "type": "number"}); p.Values != 2 || p.Lost != 2 || p.Live != 0 {
		t.Fatalf("text -> number = %+v, want 2 values, all lost", p)
	}
	if p := preview("mood", map[string]any{"name": "mood", "type": "enum", "options": []string{"happy", "calm"}}); p.Values != 2 || p.Convert != 1 || p.Lost != 1 || p.Dropped.First[0].Lost[0].Text != "sad" {
		t.Fatalf("text -> option = %+v, want 1 kept, 1 lost", p)
	}

	rec := do(t, e.h, http.MethodPost, base+"/fields/ghost/type-preview", tenantA, map[string]any{"name": "ghost", "type": "text"})
	wantStatus(t, rec, http.StatusNotFound, "preview an unknown field")
	if msg := errorOf(t, rec); msg != "no such field" {
		t.Errorf("unknown field error = %q", msg)
	}
	rec = doRaw(t, e.h, http.MethodPost, base+"/fields/headline/type-preview", tenantA, `{"name":"headline","type":"text","bogus":1}`)
	wantStatus(t, rec, http.StatusBadRequest, "preview with unknown member")
	rec = do(t, e.h, http.MethodPost, "/api/v1/components/"+uuid.NewString()+"/fields/headline/type-preview", tenantA, map[string]any{"name": "headline", "type": "text"})
	wantStatus(t, rec, http.StatusNotFound, "preview on unknown component")
	rec = do(t, e.h, http.MethodPost, "/api/v1/components/x/fields/headline/type-preview", tenantA, map[string]any{"name": "headline", "type": "text"})
	wantStatus(t, rec, http.StatusBadRequest, "preview invalid id")

	if rest := preview("headline", map[string]any{"name": "headline", "type": "number", "offset": 1}); len(rest.Dropped.First) != 1 || rest.Lost != 2 {
		t.Errorf("from the second value on = %+v", rest)
	}
	rec = do(t, e.h, http.MethodPost, base+"/fields/headline/type-preview", tenantA, map[string]any{"name": "headline", "type": "text", "timeZone": "Local"})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "a time zone that is none")

	// A save that would lose values is refused with the same report.
	rec = do(t, e.h, http.MethodPut, base, tenantA, map[string]any{"version": c.Version, "fields": []any{
		map[string]any{"name": "headline", "type": "number"},
		map[string]any{"name": "mood", "type": "string"},
	}})
	wantStatus(t, rec, http.StatusConflict, "lossy type change")
	loss := decodeInto[struct {
		Code    string                 `json:"code"`
		Error   string                 `json:"error"`
		Field   string                 `json:"field"`
		Preview components.TypePreview `json:"preview"`
		Dropped components.Dropped     `json:"dropped"`
	}](t, rec)
	if loss.Code != "confirm_dropped" || loss.Field != "headline" || loss.Preview.Lost != 2 || loss.Error == "" || loss.Dropped.Confirm == "" {
		t.Fatalf("loss answer = %+v", loss)
	}
	// A change that keeps every value goes through.
	rec = do(t, e.h, http.MethodPut, base, tenantA, map[string]any{"version": c.Version, "fields": []any{
		map[string]any{"name": "headline", "type": "text"},
		map[string]any{"name": "mood", "type": "string"},
	}})
	wantStatus(t, rec, http.StatusOK, "lossless type change")
}

func TestComponentRemoveRestoreField(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "headline", "type": "string"},
		map[string]any{"name": "subtitle", "type": "string"})
	d := e.createDoc(t, "article", "a", map[string]any{"headline": "H", "subtitle": "S"})
	base := "/api/v1/components/" + c.ID.String()

	rec := do(t, e.h, http.MethodDelete, base+"/fields/ghost", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "remove unknown field")
	rec = do(t, e.h, http.MethodDelete, "/api/v1/components/"+uuid.NewString()+"/fields/subtitle", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "remove from unknown component")
	rec = do(t, e.h, http.MethodDelete, "/api/v1/components/x/fields/subtitle", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "remove invalid id")
	rec = do(t, e.h, http.MethodPost, base+"/fields/subtitle/restore", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "restore a field that is not removed")

	// Made from another version than the stored one: refused, both ways.
	for _, v := range []struct {
		version string
		want    int
	}{{"7", http.StatusConflict}, {"x", http.StatusBadRequest}, {"0", http.StatusBadRequest}} {
		rec = do(t, e.h, http.MethodDelete, base+"/fields/subtitle?version="+v.version, tenantA, nil)
		wantStatus(t, rec, v.want, "remove at version "+v.version)
		rec = do(t, e.h, http.MethodPost, base+"/fields/subtitle/restore?version="+v.version, tenantA, nil)
		wantStatus(t, rec, v.want, "restore at version "+v.version)
	}

	rec = do(t, e.h, http.MethodDelete, base+"/fields/subtitle?version="+strconv.Itoa(c.Version), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "remove field")
	removed := decodeInto[struct {
		Component           schema.Component `json:"component"`
		DocumentsWithValues int              `json:"documentsWithValues"`
	}](t, rec)
	if removed.DocumentsWithValues != 1 || len(removed.Component.ActiveFields()) != 1 {
		t.Fatalf("remove answer = %+v, want 1 document with values, 1 active field", removed)
	}
	if !strings.Contains(e.logs.String(), "component.field_removed") {
		t.Errorf("remove was not audited")
	}
	rec = do(t, e.h, http.MethodDelete, base+"/fields/subtitle", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "remove twice")

	// A whole-body save that leaves the removed field out keeps its value.
	rec = do(t, e.h, http.MethodPut, "/api/v1/documents/"+d.ID.String(), tenantA, map[string]any{"body": map[string]any{"headline": "H2"}})
	wantStatus(t, rec, http.StatusOK, "save without the removed field")
	stored := decodeInto[content.Document](t, rec)
	var body map[string]any
	if err := json.Unmarshal(stored.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["headline"] != "H2" || body["subtitle"] != "S" {
		t.Fatalf("stored body = %v, want headline H2 and the kept subtitle S", body)
	}

	rec = do(t, e.h, http.MethodPost, base+"/fields/subtitle/restore", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "restore field")
	if got := decodeInto[schema.Component](t, rec); len(got.ActiveFields()) != 2 || got.ActiveFields()[1].Name != "subtitle" {
		t.Fatalf("restored = %+v, want subtitle active again, last", got)
	}
	if !strings.Contains(e.logs.String(), "component.field_restored") {
		t.Errorf("restore was not audited")
	}
	rec = do(t, e.h, http.MethodGet, "/api/v1/documents/"+d.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "get document")
	if err := json.Unmarshal(decodeInto[content.Document](t, rec).Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["subtitle"] != "S" {
		t.Fatalf("after restore body = %v, want subtitle S", body)
	}
	rec = do(t, e.h, http.MethodPost, "/api/v1/components/x/fields/subtitle/restore", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "restore invalid id")
}

// A new document gets a field's default value when the body leaves the field
// out; a value the body gives is kept.
func TestCreateDocumentAppliesDefaults(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "headline", "type": "string"},
		map[string]any{"name": "byline", "type": "string", "default": "The editors"})

	bodyOf := func(d content.Document) map[string]any {
		var m map[string]any
		if err := json.Unmarshal(d.Body, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if got := bodyOf(e.createDoc(t, "article", "a", map[string]any{"headline": "H"}))["byline"]; got != "The editors" {
		t.Fatalf("byline = %v, want the default", got)
	}
	if got := bodyOf(e.createDoc(t, "article", "b", map[string]any{"byline": "Ann"}))["byline"]; got != "Ann" {
		t.Fatalf("byline = %v, want the given Ann", got)
	}
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "article", "slug": "c", "title": "c"})
	wantStatus(t, rec, http.StatusCreated, "create without a body")
	if got := bodyOf(decodeInto[content.Document](t, rec))["byline"]; got != "The editors" {
		t.Fatalf("byline without a body = %v, want the default", got)
	}
}

// A new document's components get their defaults too, at every depth. A later
// save fills in nothing: a component in it without a value may be one an editor
// has emptied.
func TestCreateDocumentAppliesDefaultsInComponents(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "ticket", schema.KindNestable,
		map[string]any{"name": "price", "type": "number", "default": 250},
		map[string]any{"name": "note", "type": "string", "default": testfake.Tag(6)})
	section := e.createComp(t, "section", schema.KindNestable, map[string]any{"name": "ticket", "type": "component", "component": "ticket"})
	rec := do(t, e.h, http.MethodPost, "/api/v1/components/"+section.ID.String()+"/fields", tenantA,
		map[string]any{"name": "items", "type": "blocks", "allow": []string{"section"}})
	wantStatus(t, rec, http.StatusCreated, "a section holds sections")
	e.createComp(t, "concert", schema.KindContentType, map[string]any{"name": "body", "type": "blocks", "allow": []string{"section"}})

	ticket := func(raw json.RawMessage) map[string]any {
		var b struct {
			Body []struct {
				Items []struct{ Ticket map[string]any }
			}
		}
		if err := json.Unmarshal(raw, &b); err != nil || len(b.Body) != 1 || len(b.Body[0].Items) != 1 {
			t.Fatalf("body = %s, %v", raw, err)
		}
		return b.Body[0].Items[0].Ticket
	}
	body := func(ticket map[string]any) map[string]any {
		return map[string]any{"body": []any{map[string]any{"_type": "section", "_key": "a", "items": []any{map[string]any{"_type": "section", "_key": "b", "ticket": ticket}}}}}
	}
	d := e.createDoc(t, "concert", "c", body(map[string]any{"_type": "ticket", "note": ""}))
	if got := ticket(d.Body); got["price"] != 250.0 || got["note"] != "" {
		t.Fatalf("ticket = %v, want the default price and the empty note that was sent", got)
	}

	rec = do(t, e.h, http.MethodPut, "/api/v1/documents/"+d.ID.String()+"/draft", tenantA, map[string]any{"body": body(map[string]any{"_type": "ticket"}), "baseVersion": d.Version})
	wantStatus(t, rec, http.StatusOK, "save an emptied ticket")
	rec = do(t, e.h, http.MethodGet, "/api/v1/documents/"+d.ID.String()+"/draft", tenantA, nil)
	if got := ticket(decodeInto[content.Document](t, rec).Body); len(got) != 1 {
		t.Fatalf("ticket after a save = %v, want it as it was saved", got)
	}
}

// A component from before two settings were checked: it is read, its documents
// are published and served, and it can be changed as long as those settings are
// left alone.
func TestAStoredComponentWithASettingThatIsNowRefused(t *testing.T) {
	e := newCompEnv(t)
	ctx, project := context.Background(), uuid.MustParse(tenantA)
	store := lists.NewMemoryStore()
	e.svc.Store.(*components.MemoryStore).SetLists(store)
	genre, other := testfake.Tag(4), testfake.Tag(6)
	if _, err := store.Create(ctx, project, lists.NewList{Name: "genres", Label: "Genres"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddEntries(ctx, project, "genres", []lists.Entry{{Value: genre}}); err != nil {
		t.Fatal(err)
	}
	fields := func(def string, sites ...string) []any {
		return []any{
			map[string]any{"name": "genre", "type": "enum", "list": "genres", "default": def},
			map[string]any{"name": "video", "type": "mediaEmbed", "sites": sites},
		}
	}
	old := schema.Component{ID: uuid.New(), Name: "release", Kind: schema.KindContentType, Version: 1, Fields: []schema.Field{
		{Name: "genre", Type: schema.TypeEnum, List: "genres", Default: json.RawMessage(`"` + other + `"`)},
		{Name: "video", Type: schema.TypeMediaEmbed, Sites: []string{"spotify.com"}},
	}}
	e.svc.Store.(*components.MemoryStore).Put(project, old)
	path := "/api/v1/components/" + old.ID.String()

	rec := do(t, e.h, http.MethodGet, path, tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "read it")
	d := e.createDoc(t, "release", "r", map[string]any{"genre": genre})
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil), http.StatusOK, "publish")
	wantStatus(t, do(t, e.h, http.MethodGet, "/api/v1/content/release/r", tenantA, nil), http.StatusOK, "serve")

	same := fields(other, "spotify.com")
	same[0].(map[string]any)["help"] = testfake.Text(0)
	rec = do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"version": 1, "fields": same})
	wantStatus(t, rec, http.StatusOK, "change another setting")
	rec = do(t, e.h, http.MethodPost, path+"/fields", tenantA, map[string]any{"name": "note", "type": "string"})
	wantStatus(t, rec, http.StatusCreated, "add a field")
	// Deleting a field and taking it back is no change of its settings.
	wantStatus(t, do(t, e.h, http.MethodDelete, path+"/fields/genre", tenantA, nil), http.StatusOK, "delete the field")
	rec = do(t, e.h, http.MethodPost, path+"/fields/genre/restore", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "restore the field")
	c := decodeInto[schema.Component](t, rec)

	changed := append(fields(testfake.Tag(7), "spotify.com", "vimeo.com"), map[string]any{"name": "note", "type": "string"})
	rec = do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"version": c.Version, "fields": changed})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "change both to what is refused")
	var said []string
	for _, p := range decodeInto[struct{ Problems []schema.SettingProblem }](t, rec).Problems {
		said = append(said, p.Field+" "+p.Setting)
	}
	if !slices.Equal(said, []string{"genre default", "video sites"}) {
		t.Fatalf("problems = %v", said)
	}
	right := append(fields(genre, "vimeo.com"), map[string]any{"name": "note", "type": "string"})
	rec = do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"version": c.Version, "fields": right})
	wantStatus(t, rec, http.StatusOK, "put both right")
}

// The rules of a component block publishing, never saving: the draft is kept,
// the problems are listed, and publish succeeds once they are fixed.
func TestPublishBlockedByRuleProblems(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "headline", "type": "string", "required": true},
		map[string]any{"name": "intro", "type": "string", "maxLength": 5})
	d := e.createDoc(t, "article", "a", map[string]any{"intro": "far too long"})

	ps := e.problems(t, d.ID)
	if len(ps) != 2 || !hasRule(ps, "headline", "required") || !hasRule(ps, "intro", "maxLength") {
		t.Fatalf("problems = %+v, want headline required and intro maxLength", ps)
	}
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish with problems")
	refusal := decodeInto[struct {
		Code     string           `json:"code"`
		Error    string           `json:"error"`
		Problems []schema.Problem `json:"problems"`
	}](t, rec)
	if refusal.Code != "rule_broken" || refusal.Error != "2 problem(s) need fixing before publishing" || len(refusal.Problems) != 2 {
		t.Fatalf("publish refusal = %+v", refusal)
	}
	if rec := do(t, e.h, http.MethodGet, "/api/v1/content/article/a", tenantA, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("a refused publish published anyway: %d", rec.Code)
	}

	rec = do(t, e.h, http.MethodPut, "/api/v1/documents/"+d.ID.String(), tenantA, map[string]any{"body": map[string]any{"headline": "Hi", "intro": "ok"}})
	wantStatus(t, rec, http.StatusOK, "fix the draft")
	if ps := e.problems(t, d.ID); len(ps) != 0 {
		t.Fatalf("problems after fix = %+v, want none", ps)
	}
	if got := strings.TrimSpace(do(t, e.h, http.MethodGet, "/api/v1/documents/"+d.ID.String()+"/problems", tenantA, nil).Body.String()); got != `{"problems":[]}` {
		t.Errorf("no problems is %s, want an empty list", got)
	}
	rec = do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "publish after fix")

	rec = do(t, e.h, http.MethodGet, "/api/v1/documents/not-a-uuid/problems", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "problems invalid id")
	rec = do(t, e.h, http.MethodGet, "/api/v1/documents/"+uuid.NewString()+"/problems", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "problems of unknown document")
	rec = do(t, e.h, http.MethodPost, "/api/v1/documents/"+uuid.NewString()+"/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "publish unknown document")
}

// A document whose type the project no longer has stays readable; it has one
// problem and cannot be published.
func TestDocumentOfUnknownComponent(t *testing.T) {
	e := newCompEnv(t)
	d, err := e.docs.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{Type: "ghost", Slug: "g", Title: "g", Body: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	ps := e.problems(t, d.ID)
	if len(ps) != 1 || ps[0].Rule != "unknownComponent" || !strings.Contains(ps[0].Message, "ghost") {
		t.Fatalf("problems = %+v, want one unknownComponent naming ghost", ps)
	}
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish of an unknown type")
}

// References are checked against the project's live documents, once per id.
func TestReferenceProblems(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "page", schema.KindContentType)
	e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "related", "type": "reference", "refs": []string{"article"}},
		map[string]any{"name": "alsoRelated", "type": "reference", "refs": []string{"article"}},
		map[string]any{"name": "bogus", "type": "reference", "refs": []string{"article"}},
		map[string]any{"name": "wrongType", "type": "reference", "refs": []string{"article"}},
		map[string]any{"name": "gone", "type": "reference", "refs": []string{"article"}})
	target := e.createDoc(t, "article", "target", map[string]any{})
	page := e.createDoc(t, "page", "p", map[string]any{})
	binned := e.createDoc(t, "article", "binned", map[string]any{})
	if rec := do(t, e.h, http.MethodDelete, "/api/v1/documents/"+binned.ID.String(), tenantA, nil); rec.Code >= 300 {
		t.Fatalf("delete = %d", rec.Code)
	}
	missing := uuid.NewString()

	d := e.createDoc(t, "article", "a", map[string]any{
		"related":     missing,
		"alsoRelated": missing, // the same id again: answered from the request's cache
		"bogus":       "not-a-uuid",
		"wrongType":   page.ID.String(),
		"gone":        binned.ID.String(),
	})
	ps := e.problems(t, d.ID)
	for _, f := range []string{"related", "alsoRelated", "bogus", "wrongType", "gone"} {
		if !hasRule(ps, f, "reference") {
			t.Errorf("no reference problem on %s: %+v", f, ps)
		}
	}
	ok := e.createDoc(t, "article", "ok", map[string]any{"related": target.ID.String(), "alsoRelated": target.ID.String()})
	if ps := e.problems(t, ok.ID); len(ps) != 0 {
		t.Fatalf("a reference to a live article has problems: %+v", ps)
	}
}

// An asset field that takes only some kinds of file: a file of another kind is
// a problem, as is a file that is gone.
func TestAssetKindProblems(t *testing.T) {
	e := newCompEnv(t)
	ctx := context.Background()
	tid := uuid.MustParse(tenantA)
	pdf, err := e.media.Upload(ctx, tid, "doc.pdf", "", []byte("%PDF-1.4 hello"))
	if err != nil {
		t.Fatal(err)
	}
	png, err := e.media.Upload(ctx, tid, "a.png", "", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	binned, err := e.media.Upload(ctx, tid, "b.png", "", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.media.Delete(ctx, tid, binned.ID); err != nil {
		t.Fatal(err)
	}
	images := []string{schema.AssetImages}
	e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "cover", "type": "asset", "assetKinds": images},
		map[string]any{"name": "thumb", "type": "asset", "assetKinds": images},
		map[string]any{"name": "hero", "type": "asset", "assetKinds": images},
		map[string]any{"name": "bogus", "type": "asset", "assetKinds": images},
		map[string]any{"name": "gone", "type": "asset", "assetKinds": images},
		map[string]any{"name": "gallery", "type": "asset", "assetKinds": images, "multiple": true})

	d := e.createDoc(t, "article", "a", map[string]any{
		"cover":   pdf.ID.String(),
		"thumb":   map[string]any{"asset": pdf.ID.String(), "alt": "x"}, // same file: from the cache
		"hero":    png.ID.String(),
		"bogus":   "not-a-uuid",
		"gone":    binned.ID.String(),
		"gallery": []any{png.ID.String(), pdf.ID.String()},
	})
	ps := e.problems(t, d.ID)
	for _, want := range []struct{ field, rule string }{
		{"cover", "assetKind"}, {"thumb", "assetKind"}, {"bogus", "reference"}, {"gone", "reference"}, {"gallery", "assetKind"},
	} {
		if !hasRule(ps, want.field, want.rule) {
			t.Errorf("no %s problem on %s: %+v", want.rule, want.field, ps)
		}
	}
	if hasRule(ps, "hero", "assetKind") || hasRule(ps, "hero", "reference") {
		t.Errorf("an image in an images-only field is a problem: %+v", ps)
	}
	var gallery int
	for _, p := range ps {
		if p.Field == "gallery" {
			gallery++
			if p.Path != "gallery[1]" {
				t.Errorf("gallery problem at %q, want gallery[1]", p.Path)
			}
		}
	}
	if gallery != 1 {
		t.Errorf("gallery has %d problems, want 1 (the PDF)", gallery)
	}
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish with a wrong kind of file")

	// Alt text on the file itself satisfies an alt rule, as alt on the value does.
	e.createComp(t, "photo", schema.KindContentType,
		map[string]any{"name": "image", "type": "asset", "requireAlt": true})
	alt := "A red door"
	described, err := e.media.Upload(ctx, tid, "c.png", "", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.media.Update(ctx, tid, described.ID, media.Patch{Alt: &alt}); err != nil {
		t.Fatal(err)
	}
	withAlt := e.createDoc(t, "photo", "with-alt", map[string]any{"image": described.ID.String()})
	if ps := e.problems(t, withAlt.ID); hasRule(ps, "image", "alt") {
		t.Errorf("a file with its own alt text breaks the alt rule: %+v", ps)
	}
	// The API refuses such an image now; this document is from before the rule.
	without, err := e.docs.Create(ctx, tid, content.CreateInput{Type: "photo", Slug: "without-alt", Title: "without-alt", Body: json.RawMessage(`{"image":"` + png.ID.String() + `"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if ps := e.problems(t, without.ID); !hasRule(ps, "image", "alt") {
		t.Errorf("a file without alt text passes the alt rule: %+v", ps)
	}
}

// Without a media service no file can be looked up: every file counts as
// present, so a file is never "gone". (A field with assetKinds still reports
// assetKind, since the unknown kind "" is not an allowed one; that is left to
// the schema package and not asserted here.)
func TestAssetRulesWithoutMedia(t *testing.T) {
	docs := content.NewMemoryStore()
	store := components.NewMemoryStore(docs)
	regs := &components.Registries{Store: store, TTL: -1}
	h := NewRouter(Deps{Store: docs, Schemas: regs, Components: &components.Service{Store: store}})
	e := compEnv{h: h, docs: docs}
	e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "cover", "type": "asset", "requireAlt": true})
	d := e.createDoc(t, "article", "a", map[string]any{"cover": uuid.NewString()})
	if ps := e.problems(t, d.ID); len(ps) != 0 {
		t.Fatalf("problems without media = %+v, want none", ps)
	}
}

func TestComponentsNotConfigured(t *testing.T) {
	h := NewRouter(Deps{Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}})
	for _, rt := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/components"},
		{http.MethodPost, "/api/v1/components"},
		{http.MethodGet, "/api/v1/components/" + uuid.NewString()},
		{http.MethodDelete, "/api/v1/components/" + uuid.NewString() + "/fields/x"},
	} {
		rec := doRaw(t, h, rt.method, rt.path, tenantA, `{}`)
		if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "components not configured") {
			t.Errorf("%s %s = %d %s, want 501", rt.method, rt.path, rec.Code, rec.Body.String())
		}
	}
	// The catalog needs no components store.
	if rec := do(t, h, http.MethodGet, "/api/v1/field-types", tenantA, nil); rec.Code != http.StatusOK {
		t.Errorf("field-types without components = %d, want 200", rec.Code)
	}
}

// Everyone in a project reads its components; only an admin changes them.
func TestComponentRoutesRoles(t *testing.T) {
	docs := content.NewMemoryStore()
	store := components.NewMemoryStore(docs)
	regs := &components.Registries{Store: store}
	svc := &components.Service{Store: store, Changed: regs.Invalidate}
	router := func(role auth.Role) http.Handler {
		return NewRouter(Deps{Store: docs, Schemas: regs, Components: svc, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: role}}})
	}
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	admin := router(auth.RoleAdmin)
	rec := call(admin, http.MethodPost, "/api/v1/components", `{"name":"article","kind":"content_type"}`)
	wantStatus(t, rec, http.StatusCreated, "admin create")
	id := decodeInto[schema.Component](t, rec).ID.String()
	rec = call(admin, http.MethodPost, "/api/v1/components/"+id+"/fields", `{"name":"headline","type":"string"}`)
	wantStatus(t, rec, http.StatusCreated, "admin add field")

	for _, role := range []auth.Role{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher, auth.RoleDeveloper} {
		h := router(role)
		for _, path := range []string{"/api/v1/components", "/api/v1/components/" + id, "/api/v1/components/" + id + "/usage", "/api/v1/field-types"} {
			if rec := call(h, http.MethodGet, path, ""); rec.Code != http.StatusOK {
				t.Errorf("%v GET %s = %d, want 200", role, path, rec.Code)
			}
		}
		for _, w := range []struct{ method, path, body string }{
			{http.MethodPost, "/api/v1/components", `{"name":"page","kind":"content_type"}`},
			{http.MethodPut, "/api/v1/components/" + id, `{"version":2,"fields":[{"name":"headline","type":"string"}]}`},
			{http.MethodPatch, "/api/v1/components/" + id, `{"name":"story","version":2}`},
			{http.MethodDelete, "/api/v1/components/" + id, ``},
			{http.MethodPost, "/api/v1/components/" + id + "/fields", `{"name":"x","type":"string"}`},
			{http.MethodDelete, "/api/v1/components/" + id + "/fields/headline", ``},
			{http.MethodPost, "/api/v1/components/" + id + "/fields/headline/restore", ``},
			{http.MethodPost, "/api/v1/components/" + id + "/fields/headline/type-preview", `{"name":"headline","type":"text"}`},
		} {
			rec := call(h, w.method, w.path, w.body)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "requires role") {
				t.Errorf("%v %s %s = %d %s, want 403 by the role gate", role, w.method, w.path, rec.Code, rec.Body.String())
			}
		}
	}
	// Nothing a refused write asked for happened.
	rec = call(admin, http.MethodGet, "/api/v1/components/"+id, "")
	if c := decodeInto[schema.Component](t, rec); c.Name != "article" || c.Version != 2 || len(c.ActiveFields()) != 1 {
		t.Fatalf("after refused writes: %+v, want article v2 with headline", c)
	}
	rec = call(admin, http.MethodPatch, "/api/v1/components/"+id, `{"name":"story","version":2}`)
	wantStatus(t, rec, http.StatusOK, "admin rename")
}

// A model that cannot be loaded is a 500 that says nothing, before any
// handler runs.
func TestRegistryLoadFailureIs500(t *testing.T) {
	var logs bytes.Buffer
	h := NewRouter(Deps{
		Store:   content.NewMemoryStore(),
		Schemas: &components.Registries{Store: failingComponents{}},
		Logger:  slog.New(slog.NewTextHandler(&logs, nil)),
	})
	rec := do(t, h, http.MethodGet, "/api/v1/documents", tenantA, nil)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusInternalServerError || got != `{"error":"internal error"}` {
		t.Fatalf("= %d %s, want 500 internal error", rec.Code, got)
	}
	if !strings.Contains(logs.String(), "schema_load_failed") {
		t.Errorf("the cause was not logged: %s", logs.String())
	}
	// Without a logger it still answers 500.
	h = NewRouter(Deps{Store: content.NewMemoryStore(), Schemas: &components.Registries{Store: failingComponents{}}})
	if rec := do(t, h, http.MethodGet, "/api/v1/documents", tenantA, nil); rec.Code != http.StatusInternalServerError {
		t.Fatalf("without a logger = %d, want 500", rec.Code)
	}
}

// US-R228 AC-7: an API caller that has not confirmed is told which files go,
// by name, and the save that sends the confirmation back is stored. The site
// then gets one file with another ETag.
func TestComponentSwitchToOneFile(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "album", schema.KindContentType, map[string]any{"name": "covers", "type": "asset", "multiple": true})
	tenant := uuid.MustParse(tenantA)
	files := make([]string, 3)
	for i := range files {
		a, err := e.media.Upload(context.Background(), tenant, testfake.Album(i).Title+".png", "", []byte("\x89PNG\r\n\x1a\n"+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		files[i] = a.ID.String()
	}
	d := e.createDoc(t, "album", "a", map[string]any{"covers": files})
	path := "/api/v1/components/" + c.ID.String()
	field := map[string]any{"name": "covers", "type": "asset"}
	save := func() *httptest.ResponseRecorder {
		return do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"version": c.Version, "fields": []any{field}})
	}

	rec := save()
	wantStatus(t, rec, http.StatusConflict, "unconfirmed switch")
	told := decodeInto[struct {
		Code, Error, Field string
		Dropped            components.Dropped
	}](t, rec)
	if told.Code != "confirm_dropped" || told.Field != "covers" || told.Error == "" || told.Dropped.Files != 2 {
		t.Fatalf("answer = %+v", told)
	}
	place := told.Dropped.First[0]
	if place.DocumentID.String() != d.ID.String() || place.Kept[0].Name != testfake.Album(0).Title+".png" || place.Lost[1].Name != testfake.Album(2).Title+".png" {
		t.Errorf("place = %+v, want the files by name", place)
	}
	rec = do(t, e.h, http.MethodPost, path+"/fields/covers/type-preview", tenantA, field)
	wantStatus(t, rec, http.StatusOK, "preview")
	if p := decodeInto[components.TypePreview](t, rec); p.Dropped == nil || p.Dropped.Confirm != told.Dropped.Confirm || p.Dropped.First[0].Kept[0].Name == "" {
		t.Errorf("preview = %+v, want the same report", p)
	}

	field["confirmDropped"] = told.Dropped.Confirm
	wantStatus(t, save(), http.StatusOK, "confirmed switch")
	got, err := e.docs.Get(context.Background(), tenant, d.ID)
	if err != nil || !strings.Contains(string(got.Body), `"covers":"`+files[0]+`"`) {
		t.Errorf("body = %s, %v; want the first file", got.Body, err)
	}
	for _, id := range files {
		if _, err := e.media.Get(context.Background(), tenant, uuid.MustParse(id)); err != nil {
			t.Errorf("a file left Media: %v", err)
		}
	}
	if !strings.Contains(e.logs.String(), "component.saved") {
		t.Error("the change is not in the audit log")
	}
}

// US-R233: an API caller is told which documents would get the component, adds
// the field with the confirmation, and a new document has it from the start.
func TestComponentFieldOnDocumentsThatExist(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "seo", schema.KindNestable, map[string]any{"name": "index", "type": "boolean", "default": true}, map[string]any{"name": "text", "type": "string", "required": true})
	c := e.createComp(t, "article", schema.KindContentType, map[string]any{"name": "headline", "type": "string"})
	d := e.createDoc(t, "article", "a", map[string]any{"headline": "x"})
	field := map[string]any{"name": "seo", "type": "component", "component": "seo"}
	add := func() *httptest.ResponseRecorder {
		return do(t, e.h, http.MethodPost, "/api/v1/components/"+c.ID.String()+"/fields", tenantA, field)
	}
	rec := add()
	wantStatus(t, rec, http.StatusConflict, "unconfirmed field")
	told := decodeInto[struct {
		Code, Error string
		Filled      []components.Filled
	}](t, rec)
	if told.Code != "confirm_filled" || told.Error == "" || told.Filled[0].Documents != 1 || told.Filled[0].Missing[0].Field != "text" {
		t.Fatalf("answer = %+v", told)
	}
	field["confirmFilled"] = told.Filled[0].Confirm
	wantStatus(t, add(), http.StatusCreated, "confirmed field")
	tenant := uuid.MustParse(tenantA)
	for name, id := range map[string]uuid.UUID{"there before": d.ID, "new": e.createDoc(t, "article", "b", map[string]any{"headline": "y"}).ID} {
		got, err := e.docs.Get(context.Background(), tenant, id)
		if err != nil || !strings.Contains(string(got.Body), `"index":true`) {
			t.Errorf("%s = %s, %v", name, got.Body, err)
		}
	}
}

// The names of documents and files a value points to are told; one that is
// gone has its id.
func TestTypePreviewNamesWhatValuesPointTo(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "article", schema.KindContentType, map[string]any{"name": "to", "type": "link"})
	target := e.createDoc(t, "article", "target", map[string]any{})
	gone := uuid.NewString()
	for slug, id := range map[string]string{"a": target.ID.String(), "b": gone} {
		e.createDoc(t, "article", slug, map[string]any{"to": map[string]any{"kind": "page", "target": id}})
	}
	rec := do(t, e.h, http.MethodPost, "/api/v1/components/"+c.ID.String()+"/fields/to/type-preview", tenantA, map[string]any{"name": "to", "type": "string"})
	wantStatus(t, rec, http.StatusOK, "preview")
	first := decodeInto[components.TypePreview](t, rec).Dropped.First
	if len(first) != 2 || first[0].Lost[0].Name != target.Title || first[1].Lost[0].Name != "" || first[1].Lost[0].ID != gone {
		t.Errorf("rows = %+v", first)
	}
}

// A write that was checked against fields that changed since is a conflict the
// caller can act on.
func TestModelChangedIsAConflict(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Handlers{}).writeEditorErr(rec, content.ErrModelChanged)
	if got := decodeInto[map[string]string](t, rec); rec.Code != http.StatusConflict || got["code"] != "model_changed" || got["error"] == "" {
		t.Errorf("answer = %d %v", rec.Code, got)
	}
}

// US-R228: a page with too few or too many files is saved as a draft, and is
// not published, planned or changed live until the number fits.
func TestFewestAndMostFiles(t *testing.T) {
	e := newCompEnv(t)
	ctx, tenant := context.Background(), uuid.MustParse(tenantA)
	files := make([]string, 4)
	for i := range files {
		a, err := e.media.Upload(ctx, tenant, testfake.Album(i).Title+".png", "", []byte("\x89PNG\r\n\x1a\n"+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		files[i] = a.ID.String()
	}
	e.createComp(t, "album", schema.KindContentType, map[string]any{"name": "covers", "type": "asset", "multiple": true, "minItems": 2, "maxItems": 3})
	d := e.createDoc(t, "album", "a", map[string]any{"covers": files[:1]})
	path := "/api/v1/documents/" + d.ID.String()
	send := func(method, to string, body any) *httptest.ResponseRecorder {
		return do(t, e.h, method, path+to, tenantA, body)
	}
	refused := func(rec *httptest.ResponseRecorder, what, message string) {
		t.Helper()
		wantStatus(t, rec, http.StatusUnprocessableEntity, what)
		if ps := decodeInto[struct{ Problems []schema.Problem }](t, rec).Problems; len(ps) != 1 || ps[0].Message != message {
			t.Errorf("%s: problems = %+v, want %q", what, ps, message)
		}
	}
	covers := func(n int) map[string]any { return map[string]any{"body": map[string]any{"covers": files[:n]}} }
	at := map[string]any{"publishAt": time.Now().Add(time.Hour)}
	const few, many = "covers needs more files: 1 missing (at least 2)", "covers has too many files: 1 over (at most 3)"

	refused(send(http.MethodPost, "/publish", nil), "publish with too few", few)
	refused(send(http.MethodPost, "/schedule", at), "plan with too few", few)
	wantStatus(t, send(http.MethodPut, "/draft", covers(4)), http.StatusOK, "save a draft with too many")
	refused(send(http.MethodPost, "/publish", nil), "publish with too many", many)
	wantStatus(t, send(http.MethodPut, "/draft", covers(2)), http.StatusOK, "save a draft that fits")
	wantStatus(t, send(http.MethodPost, "/schedule", at), http.StatusCreated, "plan what fits")

	// The number is checked again when the time comes.
	wantStatus(t, send(http.MethodPut, "/draft", covers(1)), http.StatusOK, "take a file away")
	run, err := e.docs.RunDueSchedules(ServerContext(ctx, e.regs, ""), time.Now().Add(2*time.Hour), ScheduleCheck(Deps{Store: e.docs, Schemas: e.regs, Media: e.media}))
	if err != nil || run.Published != 0 {
		t.Fatalf("run = %+v, %v; want nothing published", run, err)
	}
	wantStatus(t, send(http.MethodPut, "/draft", covers(3)), http.StatusOK, "add files")
	wantStatus(t, send(http.MethodPost, "/publish", nil), http.StatusOK, "publish what fits")
	refused(send(http.MethodPut, "", covers(4)), "change the live page", many)
	wantStatus(t, do(t, e.h, http.MethodGet, "/api/v1/content/album/a", tenantA, nil), http.StatusOK, "it is still live")
}

// Numbers of files that were stored before they were a rule: the component can
// still be changed, and its page is still served.
func TestStoredFileCountsDoNotBlockOtherChanges(t *testing.T) {
	e := newCompEnv(t)
	number := func(n int) *int { return &n }
	old := schema.Component{ID: uuid.New(), Name: "album", Kind: schema.KindContentType, Version: 1, Fields: []schema.Field{
		{Name: "cover", Type: schema.TypeAsset, MinItems: number(2)},
		{Name: "covers", Type: schema.TypeAsset, Multiple: true, MinItems: number(5), MaxItems: number(1)},
	}}
	e.svc.Store.(*components.MemoryStore).Put(uuid.MustParse(tenantA), old)
	d := e.createDoc(t, "album", "a", map[string]any{})
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil), http.StatusOK, "publish")
	path := "/api/v1/components/" + old.ID.String()
	fields := func(help string, most int) map[string]any {
		return map[string]any{"version": 1, "fields": []any{
			map[string]any{"name": "cover", "type": "asset", "minItems": 2, "help": help},
			map[string]any{"name": "covers", "type": "asset", "multiple": true, "minItems": 5, "maxItems": most},
		}}
	}
	wantStatus(t, do(t, e.h, http.MethodPut, path, tenantA, fields("", 2)), http.StatusUnprocessableEntity, "change a number to one that does not fit")
	wantStatus(t, do(t, e.h, http.MethodPut, path, tenantA, fields(testfake.Text(0), 1)), http.StatusOK, "change the help text")
	wantStatus(t, do(t, e.h, http.MethodGet, "/api/v1/content/album/a", tenantA, nil), http.StatusOK, "the page is live")
}
