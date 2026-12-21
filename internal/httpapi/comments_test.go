package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/users"
)

// someUsers is a user store that lists a fixed set of people.
type someUsers struct {
	failingUsers
	list []users.User
}

func (s someUsers) List(context.Context, uuid.UUID) ([]users.User, error) { return s.list, nil }

var (
	editor = uuid.MustParse("00000000-0000-0000-0000-0000000000aa")
	viewer = uuid.MustParse("00000000-0000-0000-0000-0000000000bb")
	gone   = uuid.MustParse("00000000-0000-0000-0000-0000000000cc")
)

// commentWorld is one tenant with a page, comments, and three people: an
// editor, a viewer and a disabled user who cannot be mentioned.
type commentWorld struct {
	t     *testing.T
	store *content.MemoryStore
	cs    *comments.MemoryStore
	ppl   someUsers
	doc   content.Document
}

func newCommentWorld(t *testing.T) *commentWorld {
	store := content.NewMemoryStore()
	doc, err := store.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{Type: "page", Slug: "home", Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	return &commentWorld{t: t, store: store, cs: comments.NewMemoryStore(), doc: doc, ppl: someUsers{list: []users.User{
		{ID: editor, DisplayName: editorPerson.Name, Status: "active", Role: "editor"},
		{ID: viewer, DisplayName: viewerPerson.Name, Status: "active", Role: "viewer"},
		{ID: gone, DisplayName: disabledPerson.Name, Status: "disabled", Role: "editor"},
	}}}
}

// as calls the API as a user with a role.
func (cw *commentWorld) as(user uuid.UUID, role auth.Role, method, p string, body any) *httptest.ResponseRecorder {
	cw.t.Helper()
	h := NewRouter(Deps{
		Store: cw.store, Schemas: schema.Static{R: mustRegistry(cw.t)}, Comments: cw.cs, UserAdmin: cw.ppl,
		Verifier: fixedVerifier{auth.Actor{Sub: "s", Tenant: tenantA, Role: role, UserID: user}},
	})
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, p, &buf)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

type commentList struct {
	Comments []commentView `json:"comments"`
}

func TestAViewerCommentsOnAComponent(t *testing.T) {
	cw := newCommentWorld(t)
	rec := cw.as(viewer, auth.RoleViewer, http.MethodPost, path(cw.doc.ID, "/comments"), map[string]any{
		"componentKey": "hero", "text": "Is this the right photo? <b>x</b>",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("comment = %d %s", rec.Code, rec.Body)
	}
	c := decodeAs[commentView](t, rec)
	if c.AuthorName != viewerPerson.Name || c.ComponentKey != "hero" || c.Text != "Is this the right photo? <b>x</b>" || c.Author != viewer.String() {
		t.Errorf("comment = %+v", c)
	}
	list := decodeAs[commentList](t, cw.as(editor, auth.RoleEditor, http.MethodGet, path(cw.doc.ID, "/comments"), nil))
	if len(list.Comments) != 1 || list.Comments[0].AuthorName != viewerPerson.Name {
		t.Errorf("list = %+v", list)
	}
}

func TestCommentRefusals(t *testing.T) {
	cw := newCommentWorld(t)
	cases := []struct {
		name string
		path string
		body map[string]any
		want int
	}{
		{"empty text", path(cw.doc.ID, "/comments"), map[string]any{"text": "  "}, http.StatusBadRequest},
		{"too long", path(cw.doc.ID, "/comments"), map[string]any{"text": string(bytes.Repeat([]byte("a"), comments.MaxLength+1))}, http.StatusBadRequest},
		{"no such document", path(uuid.New(), "/comments"), map[string]any{"text": "a"}, http.StatusNotFound},
		{"a stranger mentioned", path(cw.doc.ID, "/comments"), map[string]any{"text": "a", "mentions": []uuid.UUID{uuid.New()}}, http.StatusUnprocessableEntity},
		{"a disabled user mentioned", path(cw.doc.ID, "/comments"), map[string]any{"text": "a", "mentions": []uuid.UUID{gone}}, http.StatusUnprocessableEntity},
		{"reply to nothing", "/api/v1/comments/" + uuid.NewString() + "/replies", map[string]any{"text": "a"}, http.StatusNotFound},
		{"bad comment id", "/api/v1/comments/nope/resolve", nil, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := cw.as(editor, auth.RoleEditor, http.MethodPost, tc.path, tc.body); rec.Code != tc.want {
				t.Errorf("= %d %s, want %d", rec.Code, rec.Body, tc.want)
			}
		})
	}
	if rec := cw.as(editor, auth.RoleEditor, http.MethodGet, path(uuid.New(), "/comments"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("list on no document = %d", rec.Code)
	}
}

func TestMentionReplyAndResolve(t *testing.T) {
	cw := newCommentWorld(t)
	rec := cw.as(viewer, auth.RoleViewer, http.MethodPost, path(cw.doc.ID, "/comments"), map[string]any{
		"componentKey": "hero", "text": "@" + editorPerson.Name + " can you check this?", "mentions": []uuid.UUID{editor},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("comment = %d %s", rec.Code, rec.Body)
	}
	root := decodeAs[commentView](t, rec)

	mine := decodeAs[commentList](t, cw.as(editor, auth.RoleEditor, http.MethodGet, "/api/v1/comments/mentions", nil))
	if len(mine.Comments) != 1 || mine.Comments[0].ID != root.ID {
		t.Fatalf("the editor's mentions = %+v", mine)
	}
	if none := decodeAs[commentList](t, cw.as(uuid.Nil, auth.RoleEditor, http.MethodGet, "/api/v1/comments/mentions", nil)); len(none.Comments) != 0 {
		t.Errorf("no user record has mentions: %+v", none)
	}

	rec = cw.as(editor, auth.RoleEditor, http.MethodPost, "/api/v1/comments/"+root.ID.String()+"/replies", map[string]any{"text": "Yes"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("reply = %d %s", rec.Code, rec.Body)
	}
	if reply := decodeAs[commentView](t, rec); reply.ParentID == nil || *reply.ParentID != root.ID || reply.ComponentKey != "hero" {
		t.Errorf("reply = %+v", reply)
	}

	resolve := "/api/v1/comments/" + root.ID.String() + "/resolve"
	// Another viewer who did not write it may not resolve it.
	if rec := cw.as(uuid.New(), auth.RoleViewer, http.MethodPost, resolve, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a stranger resolving = %d", rec.Code)
	}
	// The author may, even as a viewer; an editor may reopen.
	if rec := cw.as(viewer, auth.RoleViewer, http.MethodPost, resolve, nil); rec.Code != http.StatusOK || decodeAs[commentView](t, rec).ResolvedAt == nil {
		t.Errorf("author resolving = %d %s", rec.Code, rec.Body)
	}
	if rec := cw.as(editor, auth.RoleEditor, http.MethodPost, "/api/v1/comments/"+root.ID.String()+"/reopen", nil); rec.Code != http.StatusOK || decodeAs[commentView](t, rec).ResolvedAt != nil {
		t.Errorf("editor reopening = %d %s", rec.Code, rec.Body)
	}
}

func TestMembersListsWhoCanBeMentioned(t *testing.T) {
	cw := newCommentWorld(t)
	got := decodeAs[struct {
		Members []person `json:"members"`
	}](t, cw.as(viewer, auth.RoleViewer, http.MethodGet, "/api/v1/members", nil))
	if len(got.Members) != 2 || got.Members[0].Name != editorPerson.Name || got.Members[1].Name != viewerPerson.Name {
		t.Errorf("members = %+v", got.Members)
	}
}

func TestCommentsWithoutAStoreOrUsers(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, "Home")
	if rec := do(t, h, http.MethodGet, path(d.ID, "/comments"), tenantA, nil); rec.Code != http.StatusNotImplemented {
		t.Errorf("no comment store = %d", rec.Code)
	}
	// With comments but no user store, nobody can be mentioned.
	store := content.NewMemoryStore()
	doc, _ := store.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{Type: "page", Slug: "x", Title: "X"})
	h = NewRouter(Deps{Store: store, Schemas: schema.Static{R: mustRegistry(t)}, Comments: comments.NewMemoryStore()})
	if rec := do(t, h, http.MethodPost, path(doc.ID, "/comments"), tenantA, map[string]any{"text": "a", "mentions": []uuid.UUID{editor}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("mention without users = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, path(doc.ID, "/comments"), tenantA, map[string]any{"text": "a"}); rec.Code != http.StatusCreated {
		t.Errorf("plain comment = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/members", tenantA, nil); rec.Code != http.StatusOK {
		t.Errorf("members without users = %d", rec.Code)
	}
}

// brokenComments is a comment store whose reads fail.
type brokenComments struct{ *comments.MemoryStore }

func (brokenComments) List(context.Context, uuid.UUID, uuid.UUID) ([]comments.Comment, error) {
	return nil, errors.New("down")
}

func (brokenComments) Mentioning(context.Context, uuid.UUID, uuid.UUID, int) ([]comments.Comment, error) {
	return nil, errors.New("down")
}

// A store or user directory that fails is a 500, never an empty list.
func TestCommentReadsWhenAStoreFails(t *testing.T) {
	cw := newCommentWorld(t)
	list, mentions := path(cw.doc.ID, "/comments"), "/api/v1/comments/mentions"
	call := func(cs comments.Store, ppl users.Admin, p string) int {
		h := NewRouter(Deps{
			Store: cw.store, Schemas: schema.Static{R: mustRegistry(t)}, Comments: cs, UserAdmin: ppl,
			Verifier: fixedVerifier{auth.Actor{Sub: "s", Tenant: tenantA, Role: auth.RoleEditor, UserID: editor}},
		})
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("Authorization", "Bearer x")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, p := range []string{list, mentions} {
		if code := call(brokenComments{cw.cs}, cw.ppl, p); code != http.StatusInternalServerError {
			t.Errorf("%s with a failing comment store = %d", p, code)
		}
		if code := call(cw.cs, failingUsers{}, p); code != http.StatusInternalServerError {
			t.Errorf("%s with a failing user directory = %d", p, code)
		}
	}
}

// Two members with the same name keep one order: by id.
func TestMembersWithTheSameName(t *testing.T) {
	a, b := person{ID: viewer, Name: editorPerson.Name}, person{ID: editor, Name: editorPerson.Name}
	ps := []person{a, b}
	sortPeople(ps)
	if ps[0].ID != editor {
		t.Errorf("order = %+v", ps)
	}
}
