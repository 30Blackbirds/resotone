package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
)

// The members of a project with every role, one person each.
var roleOf = map[string]auth.Role{
	"viewer": auth.RoleViewer, "reviewer": auth.RoleReviewer, "editor": auth.RoleEditor,
	"publisher": auth.RolePublisher, "developer": auth.RoleDeveloper, "admin": auth.RoleAdmin,
}

// mayReview is who may approve and send back, written out and not read from
// the code it tests.
var mayReview = []string{"reviewer", "publisher", "developer", "admin"}

type reviewAPI struct {
	*testing.T
	h     map[string]http.Handler // by role; also "key", an API key of the publisher's
	store *content.MemoryStore
	cs    *comments.MemoryStore
	ids   map[string]uuid.UUID
	names map[string]string
	ppl   *someUsers
	logs  *bytes.Buffer
}

func newReviewAPI(t *testing.T) reviewAPI {
	t.Helper()
	store, conf := content.NewMemoryStore(), settings.NewMemoryStore()
	store.SetApprovalRequired(func(ctx context.Context, tenant uuid.UUID) bool {
		on, _ := conf.ApprovalRequired(ctx, tenant)
		return on
	})
	a := reviewAPI{
		T: t, h: map[string]http.Handler{}, store: store, cs: comments.NewMemoryStore(store.Binned),
		ids: map[string]uuid.UUID{}, names: map[string]string{}, ppl: &someUsers{}, logs: &bytes.Buffer{},
	}
	i := 0
	for role := range roleOf {
		a.ids[role], a.names[role] = uuid.New(), testfake.Person(i).Name
		a.ppl.list = append(a.ppl.list, users.User{ID: a.ids[role], DisplayName: a.names[role], Status: "active", Role: role})
		i++
	}
	title := schema.Field{Name: "heading", Type: "string"}
	comps := components.NewMemoryStore(store)
	comps.Put(uuid.MustParse(tenantA),
		schema.Component{Name: "page", Kind: schema.KindContentType, Fields: []schema.Field{title}},
		schema.Component{Name: "header", Kind: schema.KindGlobal, Fields: []schema.Field{title}})
	router := func(actor auth.Actor) http.Handler {
		actor.Tenant = tenantA
		return NewRouter(Deps{
			Store: store, Schemas: &components.Registries{Store: comps}, Components: &components.Service{Store: comps}, Comments: a.cs, UserAdmin: a.ppl, Settings: conf,
			Verifier: fixedVerifier{actor}, Logger: slog.New(slog.NewTextHandler(a.logs, nil)),
		})
	}
	for role, r := range roleOf {
		a.h[role] = router(auth.Actor{Sub: "sub-" + role, Role: r, UserID: a.ids[role]})
	}
	a.h["key"] = router(auth.Actor{Sub: "apikey:1", Role: auth.RolePublisher, KeyOwner: a.ids["publisher"]})
	return a
}

func (a reviewAPI) do(who, method, p string, body any) *httptest.ResponseRecorder {
	a.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, p, &buf)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	a.h[who].ServeHTTP(w, r)
	return w
}

// ok is do, for a call that must succeed.
func (a reviewAPI) ok(who, method, p string, body any) *httptest.ResponseRecorder {
	a.Helper()
	w := a.do(who, method, p, body)
	if w.Code/100 != 2 {
		a.Fatalf("%s: %s %s = %d %s", who, method, p, w.Code, w.Body)
	}
	return w
}

// refused checks a status and its code.
func (a reviewAPI) refused(w *httptest.ResponseRecorder, status int, code string) {
	a.Helper()
	var e struct{ Code, Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if w.Code != status || e.Code != code || e.Error == "" {
		a.Errorf("= %d %s; want %d %q", w.Code, w.Body, status, code)
	}
}

// page is a draft by the editor.
func (a reviewAPI) page(slug string) uuid.UUID {
	a.Helper()
	return decodeAs[content.Document](a.T, a.ok("editor", http.MethodPost, "/api/v1/documents", map[string]any{
		"type": "page", "slug": slug, "title": testfake.Album(0).Title, "body": map[string]any{"heading": "a"},
	})).ID
}

func (a reviewAPI) save(who string, id uuid.UUID, heading string) editorView {
	a.Helper()
	return decodeAs[editorView](a.T, a.ok(who, http.MethodPut, path(id, "/draft"), map[string]any{"body": map[string]any{"heading": heading}}))
}

func (a reviewAPI) read(id uuid.UUID) editorView {
	a.Helper()
	return decodeAs[editorView](a.T, a.ok("viewer", http.MethodGet, path(id, "/draft"), nil))
}

func (a reviewAPI) send(id uuid.UUID) editorView {
	a.Helper()
	return decodeAs[editorView](a.T, a.ok("editor", http.MethodPost, path(id, "/review"), nil))
}

func (a reviewAPI) approve(who string, id uuid.UUID) *httptest.ResponseRecorder {
	a.Helper()
	return a.do(who, http.MethodPost, path(id, "/review/approve"), map[string]any{"revision": a.read(id).Revision})
}

func (a reviewAPI) approved(id uuid.UUID) {
	a.Helper()
	a.send(id)
	if w := a.approve("reviewer", id); w.Code != http.StatusOK {
		a.Fatalf("approve = %d %s", w.Code, w.Body)
	}
}

func (a reviewAPI) require(on bool) {
	a.Helper()
	a.ok("admin", http.MethodPut, "/api/v1/settings/approval", map[string]any{"required": on})
}

// Every role and an API key against every action of a review. The page is in
// review for each answer, so a refusal is the role's.
func TestReviewByRole(t *testing.T) {
	a := newReviewAPI(t)
	sends := []string{"editor", "publisher", "developer", "admin", "key"}
	for who := range a.h {
		id := a.page("p-" + who)
		if got, want := a.do(who, http.MethodPost, path(id, "/review"), nil).Code, http.StatusForbidden; (got == want) == slices.Contains(sends, who) {
			t.Errorf("%s sends for review: %d", who, got)
		}
		for _, action := range []string{"approve", "send-back"} {
			a.send(id)
			body := map[string]any{"revision": a.read(id).Revision}
			if action == "send-back" {
				body["message"] = testfake.Text(0)
			}
			w := a.do(who, http.MethodPost, path(id, "/review/"+action), body)
			want := http.StatusForbidden
			if slices.Contains(mayReview, who) {
				want = http.StatusOK
			}
			if w.Code != want {
				t.Errorf("%s %s = %d %s, want %d", who, action, w.Code, w.Body, want)
			}
			if state := a.read(id).Review.State; (state == content.ReviewWaiting) != (want == http.StatusForbidden) {
				t.Errorf("%s %s: state %s", who, action, state)
			}
		}
		if got := a.do(who, http.MethodGet, "/api/v1/settings/approval", nil).Code; got != http.StatusOK {
			t.Errorf("%s reads the setting: %d", who, got)
		}
		if got := a.do(who, http.MethodPut, "/api/v1/settings/approval", map[string]any{"required": false}).Code; (got == http.StatusOK) != (who == "admin") {
			t.Errorf("%s changes the setting: %d", who, got)
		}
	}
}

// A Reviewer reads what a Viewer reads and comments, and changes nothing.
func TestAReviewerReadsAndNeverWrites(t *testing.T) {
	a := newReviewAPI(t)
	id := a.page("home")
	a.ok("reviewer", http.MethodPost, path(id, "/comments"), map[string]any{"text": testfake.Text(1)})
	allowed := map[string]bool{"POST /api/v1/documents/{id}/review/approve": true, "POST /api/v1/documents/{id}/review/send-back": true}
	for _, rt := range (&Handlers{}).Routes() {
		method, p, _ := strings.Cut(rt.Pattern, " ")
		p = strings.NewReplacer("{id}", id.String(), "{version}", "1", "{commentId}", uuid.NewString()).Replace(p)
		if rt.MinRole == auth.RoleViewer || allowed[rt.Pattern] {
			continue
		}
		if w := a.do("reviewer", method, p, map[string]any{}); w.Code != http.StatusForbidden {
			t.Errorf("%s = %d %s", rt.Pattern, w.Code, w.Body)
		}
	}
	if d := a.read(id); d.Status != content.StatusDraft || d.Version != 1 {
		t.Errorf("page = %s version %d", d.Status, d.Version)
	}
}

func TestSendForReviewAsksOnePersonOrEveryone(t *testing.T) {
	a := newReviewAPI(t)
	id := a.page("home")
	list := decodeAs[struct{ Members []person }](t, a.ok("editor", http.MethodGet, "/api/v1/members?review=true", nil)).Members
	var got, want []string
	for _, p := range list {
		got = append(got, p.Name)
	}
	for _, role := range mayReview {
		want = append(want, a.names[role])
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("can be asked = %v, want %v", got, want)
	}
	if own := a.ok("reviewer", http.MethodGet, "/api/v1/members?review=true", nil).Body.String(); strings.Contains(own, a.ids["reviewer"].String()) {
		t.Error("a reviewer can ask themselves")
	}
	for _, who := range []uuid.UUID{a.ids["editor"], a.ids["viewer"], uuid.New()} {
		a.refused(a.do("publisher", http.MethodPost, path(id, "/review"), map[string]any{"asked": who}), http.StatusUnprocessableEntity, "not_a_reviewer")
	}
	a.refused(a.do("publisher", http.MethodPost, path(id, "/review"), map[string]any{"asked": a.ids["publisher"]}), http.StatusUnprocessableEntity, "not_a_reviewer")
	a.refused(a.do("editor", http.MethodPost, path(id, "/review"), map[string]any{"message": strings.Repeat("a", comments.MaxLength+1)}), http.StatusBadRequest, "too_long")

	d := decodeAs[editorView](t, a.ok("editor", http.MethodPost, path(id, "/review"), map[string]any{"asked": a.ids["reviewer"], "message": " " + testfake.Text(0) + "\n"}))
	if r := d.Review; r.SentByName != a.names["editor"] || r.AskedName != a.names["reviewer"] || r.Message != testfake.Text(0) {
		t.Errorf("review = %+v", r)
	}
	// Whoever was asked is a pointer: anyone else who may review can answer.
	if w := a.approve("publisher", id); w.Code != http.StatusOK {
		t.Errorf("someone else approves: %d %s", w.Code, w.Body)
	}
}

func TestAskedPersonLosesTheRole(t *testing.T) {
	a := newReviewAPI(t)
	id := a.page("home")
	a.ok("editor", http.MethodPost, path(id, "/review"), map[string]any{"asked": a.ids["reviewer"]})
	if n := a.waiting("publisher").Reviews.Count; n != 0 {
		t.Errorf("it waits for the publisher too: %d", n)
	}
	for i := range a.ppl.list {
		if a.ppl.list[i].ID == a.ids["reviewer"] {
			a.ppl.list[i].Role = "viewer"
		}
	}
	if r := a.read(id).Review; r.Asked != nil || r.AskedName != "" {
		t.Errorf("review = %+v, want everyone asked", r)
	}
	if n := a.waiting("publisher").Reviews.Count; n != 1 {
		t.Errorf("waits for the publisher: %d, want 1", n)
	}
}

func TestSendBackLeavesAComment(t *testing.T) {
	a := newReviewAPI(t)
	id := a.page("home")
	d := a.send(id)
	back := path(id, "/review/send-back")
	a.refused(a.do("reviewer", http.MethodPost, back, map[string]any{"revision": d.Revision, "message": "  "}), http.StatusBadRequest, "empty")
	a.refused(a.do("reviewer", http.MethodPost, back, map[string]any{"revision": d.Revision, "message": strings.Repeat("a", comments.MaxLength+1)}), http.StatusBadRequest, "too_long")
	a.refused(a.do("reviewer", http.MethodPost, back, map[string]any{"revision": d.Revision, "message": "x", "mentions": []uuid.UUID{uuid.New()}}), http.StatusUnprocessableEntity, "unknown_member")
	if w := a.do("reviewer", http.MethodPost, back, map[string]any{"message": "x"}); w.Code != http.StatusBadRequest {
		t.Errorf("without a revision = %d", w.Code)
	}
	if n := len(a.comments(id)); n != 0 || a.read(id).Review.State != content.ReviewWaiting {
		t.Fatalf("a refused answer left %d comments", n)
	}
	d = decodeAs[editorView](t, a.ok("reviewer", http.MethodPost, back, map[string]any{"revision": d.Revision, "message": testfake.Text(2)}))
	if d.Review.Reason != testfake.Text(2) || d.Review.AnsweredByName != a.names["reviewer"] {
		t.Errorf("review = %+v", d.Review)
	}
	cs := a.comments(id)
	if len(cs) != 1 || cs[0].Text != testfake.Text(2) || cs[0].Author != a.ids["reviewer"].String() {
		t.Fatalf("comments = %+v", cs)
	}
	// Deleting the comment takes its text from the review too.
	a.ok("reviewer", http.MethodDelete, "/api/v1/comments/"+cs[0].ID.String(), nil)
	if r := a.read(id).Review; r.State != content.ReviewSentBack || r.Reason != "" {
		t.Errorf("review = %+v", r)
	}
	if strings.Contains(a.logs.String(), testfake.Text(2)) || !strings.Contains(a.logs.String(), "review.sent_back") {
		t.Errorf("logs = %s", a.logs)
	}
}

func (a reviewAPI) comments(id uuid.UUID) []commentView {
	a.Helper()
	return decodeAs[commentList](a.T, a.ok("viewer", http.MethodGet, path(id, "/comments"), nil)).Comments
}

func TestAnswersAreRefusedForAnotherVersionAndTwice(t *testing.T) {
	a := newReviewAPI(t)
	id := a.page("home")
	a.refused(a.approve("reviewer", id), http.StatusConflict, "not_in_review")
	d := a.send(id)
	a.save("editor", id, "b")
	a.refused(a.do("reviewer", http.MethodPost, path(id, "/review/approve"), map[string]any{"revision": d.Revision}), http.StatusConflict, "changed_since_read")
	if w := a.approve("reviewer", id); w.Code != http.StatusOK {
		t.Fatal(w.Body)
	}
	a.refused(a.approve("publisher", id), http.StatusConflict, "not_in_review")
	a.save("editor", id, "c")
	if r := a.read(id); !r.Review.Changed || r.ChangedByName != a.names["editor"] || r.Review.AnsweredByName != a.names["reviewer"] {
		t.Errorf("review = %+v by %q", r.Review, r.ChangedByName)
	}
}

func TestNothingToReview(t *testing.T) {
	a := newReviewAPI(t)
	id := a.page("home")
	a.ok("publisher", http.MethodPost, path(id, "/publish"), nil)
	a.refused(a.do("editor", http.MethodPost, path(id, "/review"), nil), http.StatusConflict, "nothing_to_review")
}

// Every way over HTTP to change what visitors see, with the rule on: a person
// and an API key, a page that never was live and one that is.
func TestEveryPublishRouteNeedsAnApproval(t *testing.T) {
	a := newReviewAPI(t)
	at := time.Now().Add(time.Hour)
	drafts := map[string]func(who string, id uuid.UUID) *httptest.ResponseRecorder{
		"publish": func(who string, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(who, http.MethodPost, path(id, "/publish"), nil)
		},
		"plan": func(who string, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(who, http.MethodPost, path(id, "/schedule"), map[string]any{"publishAt": at})
		},
	}
	direct := map[string]func(who string, id uuid.UUID) *httptest.ResponseRecorder{
		"PUT": func(who string, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(who, http.MethodPut, "/api/v1/documents/"+id.String(), map[string]any{"body": map[string]any{"heading": "live"}})
		},
		"PATCH": func(who string, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(who, http.MethodPatch, "/api/v1/documents/"+id.String(), map[string]any{"ops": []map[string]any{{"op": "set", "path": "heading", "value": "live"}}})
		},
		"PATCH title": func(who string, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(who, http.MethodPatch, "/api/v1/documents/"+id.String(), map[string]any{"title": "live"})
		},
	}
	for _, who := range []string{"publisher", "developer", "admin", "key"} {
		for name, route := range direct {
			a.require(false)
			id := a.page(content.Slugify("direct " + who + " " + name))
			a.ok("publisher", http.MethodPost, path(id, "/publish"), nil)
			a.require(true)
			w := route(who, id)
			t.Logf("%s %s", who, name)
			a.refused(w, http.StatusConflict, "approval_required")
			a.require(false)
			if w := route(who, id); w.Code != http.StatusOK {
				t.Errorf("%s %s with the rule off = %d %s", who, name, w.Code, w.Body)
			}
		}
		a.require(true)
		for name, route := range drafts {
			id := a.page(content.Slugify("draft " + who + " " + name))
			a.refused(route(who, id), http.StatusConflict, "approval_required")
			a.approved(id)
			a.save("editor", id, "later")
			a.refused(route(who, id), http.StatusConflict, "approval_required")
			a.approved(id)
			if w := route(who, id); w.Code/100 != 2 {
				t.Errorf("%s %s after an approval = %d %s", who, name, w.Code, w.Body)
			}
		}
	}
}

// Nobody approves what they wrote themselves, by hand or with a key they made.
func TestNobodyApprovesTheirOwnChange(t *testing.T) {
	a := newReviewAPI(t)
	a.require(true)
	id := a.page("home")
	for _, who := range []string{"publisher", "key"} {
		a.save(who, id, who)
		a.send(id)
		a.refused(a.approve("publisher", id), http.StatusConflict, "own_change")
		if d := a.read(id); !d.ApprovalMissing || d.ChangedByName != a.names["publisher"] {
			t.Errorf("%s: approvalMissing %v, changed by %q", who, d.ApprovalMissing, d.ChangedByName)
		}
	}
	if w := a.approve("admin", id); w.Code != http.StatusOK {
		t.Errorf("someone else = %d %s", w.Code, w.Body)
	}
	a.ok("publisher", http.MethodPost, path(id, "/publish"), nil)
}

func TestGlobalSettingsAreNotReviewed(t *testing.T) {
	a := newReviewAPI(t)
	a.require(true)
	a.ok("editor", http.MethodPut, "/api/v1/globals/header/draft", map[string]any{"body": map[string]any{"heading": "a"}})
	docs, err := a.store.List(context.Background(), uuid.MustParse(tenantA), content.ListFilter{Type: "header"})
	if err != nil || len(docs) != 1 {
		t.Fatalf("header = %v %v", docs, err)
	}
	a.refused(a.do("editor", http.MethodPost, path(docs[0].ID, "/review"), nil), http.StatusUnprocessableEntity, "not_a_page")
	a.ok("publisher", http.MethodPost, "/api/v1/globals/header/publish", nil)
}

func TestTheApprovalSettingIsLogged(t *testing.T) {
	a := newReviewAPI(t)
	if s := strings.TrimSpace(a.ok("viewer", http.MethodGet, "/api/v1/settings/approval", nil).Body.String()); s != `{"required":false}` {
		t.Errorf("from the start = %s", s)
	}
	if w := a.do("admin", http.MethodPut, "/api/v1/settings/approval", map[string]any{}); w.Code != http.StatusBadRequest {
		t.Errorf("without a value = %d", w.Code)
	}
	a.require(true)
	a.require(false)
	for _, on := range []string{"true", "false"} {
		if !slices.ContainsFunc(strings.Split(a.logs.String(), "\n"), func(l string) bool {
			return strings.Contains(l, "project.approval_required_set") && strings.Contains(l, "by="+a.ids["admin"].String()) && strings.Contains(l, "required="+on)
		}) {
			t.Errorf("no line for %s: %s", on, a.logs)
		}
	}
}

type waitingAnswer struct {
	Reviews  waitingPages
	SentBack waitingPages
}

func (a reviewAPI) waiting(who string) waitingAnswer {
	a.Helper()
	return decodeAs[waitingAnswer](a.T, a.ok(who, http.MethodGet, "/api/v1/activity/waiting", nil))
}

func TestWaitingReviews(t *testing.T) {
	a := newReviewAPI(t)
	first, second, asked := a.page("first"), a.page("second"), a.page("asked")
	a.send(first)
	a.send(second)
	a.ok("publisher", http.MethodPost, path(asked, "/review"), map[string]any{"asked": a.ids["reviewer"]})
	for who, want := range map[string]int{"reviewer": 3, "publisher": 2, "admin": 2, "editor": 0, "viewer": 0, "key": 0} {
		got := a.waiting(who)
		if got.Reviews.Count != want {
			t.Errorf("%s: %d to review, want %d", who, got.Reviews.Count, want)
		}
		if want > 0 && (got.Reviews.First.Document.ID != first || got.Reviews.First.Document.Title != testfake.Album(0).Title || got.Reviews.First.Document.Type != "page") {
			t.Errorf("%s: first = %+v", who, got.Reviews.First)
		}
	}
	a.ok("reviewer", http.MethodPost, path(first, "/review/send-back"), map[string]any{"revision": a.read(first).Revision, "message": "x"})
	if got := a.waiting("editor"); got.SentBack.Count != 1 || got.SentBack.First.Document.ID != first {
		t.Errorf("the sender: %+v", got.SentBack)
	}
	if got := a.waiting("publisher"); got.SentBack.Count != 0 || got.Reviews.Count != 1 {
		t.Errorf("someone else: %+v", got)
	}
	a.ok("editor", http.MethodDelete, "/api/v1/documents/"+first.String(), nil)
	if got := a.waiting("editor"); got.SentBack.Count != 0 {
		t.Errorf("in the bin: %+v", got.SentBack)
	}
	tree := a.ok("viewer", http.MethodGet, "/api/v1/documents/tree", nil).Body.String()
	if strings.Count(tree, `"review":"in_review"`) != 2 || strings.Count(tree, `"sentAt"`) != 2 {
		t.Errorf("tree = %s", tree)
	}
}
