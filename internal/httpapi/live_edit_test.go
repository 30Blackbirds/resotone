package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Who may change what is live, and what such a change must pass (US-R131,
// US-R244).

// publishBeforeUpdate publishes the document right before each of the next
// races updates, so the status a handler read is old when it writes.
type publishBeforeUpdate struct {
	*content.MemoryStore
	races int
}

func (s *publishBeforeUpdate) Update(ctx context.Context, tid, id uuid.UUID, in content.UpdateInput) (content.Document, error) {
	if s.races > 0 {
		s.races--
		if _, err := s.Publish(ctx, tid, id); err != nil {
			return content.Document{}, err
		}
	}
	return s.MemoryStore.Update(ctx, tid, id, in)
}

// asRole sends one request to a router over store as a person with role.
func asRole(t *testing.T, store content.Store, role auth.Role, method, url, body string) *httptest.ResponseRecorder {
	t.Helper()
	reg, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: store, Schemas: schema.Static{R: reg}, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: patchTenant, Role: role}}})
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func wantLiveRefusal(t *testing.T, rec *httptest.ResponseRecorder, what string) {
	t.Helper()
	wantStatus(t, rec, http.StatusForbidden, what)
	if msg := errorOf(t, rec); !strings.Contains(msg, "publisher") || !strings.Contains(msg, "/draft") {
		t.Errorf("%s: message %q does not name the role and the draft route", what, msg)
	}
}

func TestOnlyAPublisherEditsAPublishedDocument(t *testing.T) {
	fx := newPatchFixture(t)
	band := testfake.Band(0).Name
	title := `{"title":` + quoted(band) + `}`
	edits := map[string]struct{ method, body string }{
		"put a title":    {http.MethodPut, title},
		"put a body":     {http.MethodPut, `{"body":{"kind":"news"}}`},
		"put tags":       {http.MethodPut, `{"tags":[]}`},
		"put a bad body": {http.MethodPut, `{"body":{"order":"not a number"}}`},
		"patch a title":  {http.MethodPatch, title},
		"patch a field":  {http.MethodPatch, `{"ops":[{"op":"set","path":"order","value":3}]}`},
		"patch tags":     {http.MethodPatch, `{"tags":[]}`},
	}
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		wantStatus(t, asRole(t, fx.s, auth.RoleEditor, method, fx.url, title), http.StatusOK, method+" of a draft by an editor")
	}
	tid, id := uuid.MustParse(patchTenant), uuid.MustParse(fx.id)
	live, err := fx.s.Publish(context.Background(), tid, id)
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range edits {
		wantLiveRefusal(t, asRole(t, fx.s, auth.RoleEditor, e.method, fx.url, e.body), name)
	}
	if now, _ := fx.s.Get(context.Background(), tid, id); now.Version != live.Version {
		t.Errorf("a refused edit wrote version %d", now.Version)
	}

	// The route the message names is open to the same person.
	wantStatus(t, asRole(t, fx.s, auth.RoleEditor, http.MethodPut, fx.url+"/draft", title), http.StatusOK, "save a draft as an editor")
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		wantStatus(t, asRole(t, fx.s, auth.RolePublisher, method, fx.url, title), http.StatusOK, method+" by a publisher")
	}

	// In the bin it is not live, and the answer is about the bin.
	if _, err := fx.s.SoftDelete(context.Background(), tid, id); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, asRole(t, fx.s, auth.RoleEditor, http.MethodPut, fx.url, title), http.StatusConflict, "edit in the bin")
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestAnEditorsWriteLosesToAPublishInBetween(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		fx := newPatchFixture(t)
		store := &publishBeforeUpdate{MemoryStore: fx.s, races: 1}
		wantLiveRefusal(t, asRole(t, store, auth.RoleEditor, method, fx.url, `{"title":`+quoted(testfake.Album(0).Title)+`}`), method)
		if got, _ := fx.s.Get(context.Background(), uuid.MustParse(patchTenant), uuid.MustParse(fx.id)); got.Title != "One" {
			t.Errorf("%s: the published title is %q", method, got.Title)
		}
	}
}

// ruledArticle is a published article whose headline is required.
func ruledArticle(t *testing.T) (compEnv, string, content.Document) {
	t.Helper()
	e := newCompEnv(t)
	e.createComp(t, "article", schema.KindContentType,
		map[string]any{"name": "headline", "type": "string", "required": true},
		map[string]any{"name": "intro", "type": "string", "maxLength": 5})
	d := e.createDoc(t, "article", "a", map[string]any{"headline": testfake.Album(0).Title})
	return e, "/api/v1/documents/" + d.ID.String(), d
}

func wantRuleBroken(t *testing.T, rec *httptest.ResponseRecorder, what, field, rule string) {
	t.Helper()
	wantStatus(t, rec, http.StatusUnprocessableEntity, what)
	got := decodeInto[struct {
		Code     string           `json:"code"`
		Error    string           `json:"error"`
		Problems []schema.Problem `json:"problems"`
	}](t, rec)
	if got.Code != "rule_broken" || got.Error != "1 problem(s) need fixing before publishing" || !hasRule(got.Problems, field, rule) {
		t.Errorf("%s = %+v, want the answer Publish gives", what, got)
	}
}

func TestAnEditOfAPublishedDocumentPassesThePublishRules(t *testing.T) {
	e, url, d := ruledArticle(t)
	broken := map[string]any{"body": map[string]any{"intro": "ok"}}
	unset := map[string]any{"ops": []any{map[string]any{"op": "unset", "path": "headline"}}}
	wantStatus(t, do(t, e.h, http.MethodPatch, url, tenantA, unset), http.StatusOK, "control: a draft may break a rule")
	wantStatus(t, do(t, e.h, http.MethodPut, url, tenantA, map[string]any{"body": map[string]any{"headline": testfake.Album(1).Title}}), http.StatusOK, "fix the draft")
	wantStatus(t, do(t, e.h, http.MethodPost, url+"/publish", tenantA, nil), http.StatusOK, "publish")

	wantRuleBroken(t, do(t, e.h, http.MethodPut, url, tenantA, broken), "PUT", "headline", "required")
	wantRuleBroken(t, do(t, e.h, http.MethodPatch, url, tenantA, unset), "PATCH", "headline", "required")

	tid := uuid.MustParse(tenantA)
	live, err := e.docs.Get(context.Background(), tid, d.ID)
	if err != nil || !strings.Contains(string(live.Body), quoted(testfake.Album(1).Title)) {
		t.Fatalf("live after refusals = %s, %v", live.Body, err)
	}
	rec := do(t, e.h, http.MethodPut, url, tenantA, map[string]any{"body": map[string]any{"headline": testfake.Album(2).Title}})
	wantStatus(t, rec, http.StatusOK, "a valid edit")
	h, err := e.docs.History(context.Background(), tid, d.ID, content.HistoryPage{Limit: 1})
	if err != nil || len(h) != 1 || h[0].Action != content.ActionPublished || h[0].Version != live.Version+1 {
		t.Errorf("newest history entry = %+v, %v; want the edit as a publication", h, err)
	}
}

// A publish that lands after the handler read a draft turns the write into an
// edit of a live document, so the rules apply after all.
func TestARuleBreakingDraftEditLosesToAPublishInBetween(t *testing.T) {
	for method, body := range map[string]any{
		http.MethodPut:   map[string]any{"body": map[string]any{"intro": "ok"}},
		http.MethodPatch: map[string]any{"ops": []any{map[string]any{"op": "unset", "path": "headline"}}},
	} {
		e, url, _ := ruledArticle(t)
		h := NewRouter(Deps{Store: &publishBeforeUpdate{MemoryStore: e.docs, races: 1}, Schemas: e.regs, Components: e.svc})
		wantRuleBroken(t, do(t, h, method, url, tenantA, body), method, "headline", "required")
	}
}

func TestAPutIsAppliedAgainToANewerDocument(t *testing.T) {
	fx := newPatchFixture(t)
	reg, _ := schema.Load(os.DirFS("../query/testdata/schema"))
	rs := &racingStore{MemoryStore: fx.s, races: updateAttempts - 1}
	h := NewRouter(Deps{Store: rs, Schemas: schema.Static{R: reg}})
	put := map[string]any{"body": map[string]any{"kind": "news"}}
	wantStatus(t, do(t, h, http.MethodPut, fx.url, patchTenant, put), http.StatusOK, "a PUT that lost some races")
	rs.races = updateAttempts
	wantStatus(t, do(t, h, http.MethodPut, fx.url, patchTenant, put), http.StatusConflict, "a PUT that lost every attempt")
	rs.races = 0
	put["ifVersion"] = 1
	wantStatus(t, do(t, h, http.MethodPut, fx.url, patchTenant, put), http.StatusConflict, "a PUT on an old version")
}
