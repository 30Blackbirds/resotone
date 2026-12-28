package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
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
	admin  = uuid.MustParse("00000000-0000-0000-0000-0000000000dd")
)

// commentWorld is one tenant with a page, comments, and three people: an
// editor, a viewer and a disabled user who cannot be mentioned.
type commentWorld struct {
	t     *testing.T
	store *content.MemoryStore
	cs    *comments.MemoryStore
	ppl   someUsers
	doc   content.Document
	logs  bytes.Buffer
}

func newCommentWorld(t *testing.T) *commentWorld {
	store := content.NewMemoryStore()
	doc, err := store.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{Type: "page", Slug: "home", Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	return &commentWorld{t: t, store: store, cs: comments.NewMemoryStore(store.Binned), doc: doc, ppl: someUsers{list: []users.User{
		{ID: editor, DisplayName: editorPerson.Name, Status: "active", Role: "editor"},
		{ID: viewer, DisplayName: viewerPerson.Name, Status: "active", Role: "viewer"},
		{ID: admin, DisplayName: adminPerson.Name, Status: "active", Role: "admin"},
		{ID: gone, DisplayName: disabledPerson.Name, Status: "disabled", Role: "editor"},
	}}}
}

// as calls the API as a user with a role.
func (cw *commentWorld) as(user uuid.UUID, role auth.Role, method, p string, body any) *httptest.ResponseRecorder {
	cw.t.Helper()
	return cw.asActor(auth.Actor{Sub: "s", Tenant: tenantA, Role: role, UserID: user}, method, p, body)
}

func (cw *commentWorld) asActor(actor auth.Actor, method, p string, body any) *httptest.ResponseRecorder {
	cw.t.Helper()
	h := NewRouter(Deps{
		Store: cw.store, Schemas: schema.Static{R: mustRegistry(cw.t)}, Comments: cw.cs, UserAdmin: cw.ppl,
		Verifier: fixedVerifier{actor}, Logger: slog.New(slog.NewTextHandler(&cw.logs, nil)),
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
	want := []string{adminPerson.Name, editorPerson.Name, viewerPerson.Name}
	slices.SortFunc(want, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	names := []string{}
	for _, m := range got.Members {
		names = append(names, m.Name)
	}
	if !slices.Equal(names, want) {
		t.Errorf("members = %v, want %v", names, want)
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
	h = NewRouter(Deps{Store: store, Schemas: schema.Static{R: mustRegistry(t)}, Comments: comments.NewMemoryStore(store.Binned)})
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

// mentionOf is a text that mentions a member.
func mentionOf(id uuid.UUID) string { return "@[" + id.String() + "] " + testfake.Text(0) }

// comment adds a comment on the page as a Viewer, and answers with it.
func (cw *commentWorld) comment(by uuid.UUID, text string) commentView {
	cw.t.Helper()
	return cw.created(cw.as(by, auth.RoleViewer, http.MethodPost, path(cw.doc.ID, "/comments"), map[string]any{"componentKey": "hero", "text": text}))
}

func (cw *commentWorld) reply(by uuid.UUID, to commentView, text string) commentView {
	cw.t.Helper()
	return cw.created(cw.as(by, auth.RoleViewer, http.MethodPost, at(to)+"/replies", map[string]any{"text": text}))
}

func (cw *commentWorld) created(rec *httptest.ResponseRecorder) commentView {
	cw.t.Helper()
	if rec.Code != http.StatusCreated {
		cw.t.Fatalf("comment = %d %s", rec.Code, rec.Body)
	}
	return decodeAs[commentView](cw.t, rec)
}

func at(c commentView) string { return "/api/v1/comments/" + c.ID.String() }

func (cw *commentWorld) list() []commentView {
	cw.t.Helper()
	return decodeAs[commentList](cw.t, cw.as(viewer, auth.RoleViewer, http.MethodGet, path(cw.doc.ID, "/comments"), nil)).Comments
}

type mentionList struct {
	Comments []mentionView `json:"comments"`
}

func (cw *commentWorld) mentions(of uuid.UUID) []mentionView {
	cw.t.Helper()
	return decodeAs[mentionList](cw.t, cw.as(of, auth.RoleViewer, http.MethodGet, "/api/v1/comments/mentions", nil)).Comments
}

func (cw *commentWorld) waiting(of uuid.UUID) waitingComments {
	cw.t.Helper()
	return decodeAs[struct {
		Comments waitingComments `json:"comments"`
	}](cw.t, cw.as(of, auth.RoleViewer, http.MethodGet, "/api/v1/activity/waiting", nil)).Comments
}

// Only the author edits: not an Editor, not an Admin, not a key, and not a
// caller without an id.
func TestWhoEditsAComment(t *testing.T) {
	cw := newCommentWorld(t)
	c := cw.comment(viewer, "before")
	edit := map[string]any{"text": "after"}
	for name, actor := range map[string]auth.Actor{
		"another viewer": {Sub: "s", UserID: uuid.New(), Role: auth.RoleViewer},
		"an editor":      {Sub: "s", UserID: editor, Role: auth.RoleEditor},
		"an admin":       {Sub: "s", UserID: admin, Role: auth.RoleAdmin},
		"an API key":     {Sub: "apikey:" + viewer.String(), Role: auth.RolePublisher},
	} {
		actor.Tenant = tenantA
		if rec := cw.asActor(actor, http.MethodPatch, at(c), edit); rec.Code != http.StatusForbidden {
			t.Errorf("%s editing = %d %s", name, rec.Code, rec.Body)
		}
	}
	if got := cw.list()[0]; got.Text != "before" || got.EditedAt != nil {
		t.Fatalf("after the refusals = %+v", got)
	}
	rec := cw.as(viewer, auth.RoleViewer, http.MethodPatch, at(c), edit)
	if got := decodeAs[commentView](t, rec); rec.Code != http.StatusOK || got.Text != "after" || got.EditedAt == nil || got.AuthorName != viewerPerson.Name {
		t.Errorf("the author editing = %d %+v", rec.Code, got)
	}
}

// An edit keeps the member check of a new comment.
func TestEditingMentions(t *testing.T) {
	cw := newCommentWorld(t)
	c := cw.comment(viewer, mentionOf(editor))
	if c.MentionNames[editor] != editorPerson.Name {
		t.Fatalf("names = %v", c.MentionNames)
	}
	for text, want := range map[string]int{
		mentionOf(gone): http.StatusUnprocessableEntity, mentionOf(uuid.New()): http.StatusUnprocessableEntity,
		" ": http.StatusBadRequest,
	} {
		if rec := cw.as(viewer, auth.RoleViewer, http.MethodPatch, at(c), map[string]any{"text": text}); rec.Code != want {
			t.Errorf("edit to %q = %d %s", text, rec.Code, rec.Body)
		}
	}
	if rec := cw.as(viewer, auth.RoleViewer, http.MethodPatch, at(c), map[string]any{"text": mentionOf(admin)}); rec.Code != http.StatusOK {
		t.Fatalf("edit = %d %s", rec.Code, rec.Body)
	}
	if len(cw.mentions(editor)) != 0 || len(cw.mentions(admin)) != 1 {
		t.Error("the mentions did not follow the edit")
	}
}

func TestWhoDeletesAComment(t *testing.T) {
	cw := newCommentWorld(t)
	c, other := cw.comment(viewer, "one"), cw.comment(editor, "two")
	for name, actor := range map[string]auth.Actor{
		"another viewer": {Sub: "s", UserID: uuid.New(), Role: auth.RoleViewer},
		"an editor":      {Sub: "s", UserID: editor, Role: auth.RoleEditor},
		"a developer":    {Sub: "s", UserID: uuid.New(), Role: auth.RoleDeveloper},
		"an API key":     {Sub: "apikey:" + viewer.String(), Role: auth.RolePublisher},
	} {
		actor.Tenant = tenantA
		if rec := cw.asActor(actor, http.MethodDelete, at(c), nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s deleting = %d %s", name, rec.Code, rec.Body)
		}
	}
	if n := len(cw.list()); n != 2 {
		t.Fatalf("after the refusals = %d", n)
	}
	if rec := cw.as(viewer, auth.RoleViewer, http.MethodDelete, at(c), nil); rec.Code != http.StatusNoContent {
		t.Errorf("the author deleting = %d %s", rec.Code, rec.Body)
	}
	if rec := cw.as(admin, auth.RoleAdmin, http.MethodDelete, at(other), nil); rec.Code != http.StatusNoContent {
		t.Errorf("an admin deleting = %d %s", rec.Code, rec.Body)
	}
	if n := len(cw.list()); n != 0 {
		t.Errorf("left = %d", n)
	}
}

// What was deleted is in no answer, and nobody is the author of the row that is
// left, a caller without an id included.
func TestADeletedCommentWithReplies(t *testing.T) {
	cw := newCommentWorld(t)
	words := testfake.Text(2)
	root := cw.comment(viewer, "@["+editor.String()+"] "+words)
	reply := cw.reply(editor, root, "answer")
	if rec := cw.as(viewer, auth.RoleViewer, http.MethodDelete, at(root), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	got := cw.list()
	if len(got) != 2 || got[0].DeletedAt == nil || got[0].AuthorName != "" || got[0].Author != "" || got[1].ID != reply.ID {
		t.Fatalf("thread = %+v", got)
	}
	for _, p := range []string{path(cw.doc.ID, "/comments"), "/api/v1/comments/mentions", "/api/v1/activity/waiting"} {
		if rec := cw.as(editor, auth.RoleEditor, http.MethodGet, p, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), words) {
			t.Errorf("%s = %d %s", p, rec.Code, rec.Body)
		}
	}
	nobody := auth.Actor{Sub: "", Tenant: tenantA, Role: auth.RoleViewer}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if wrote(r.WithContext(auth.WithActor(r.Context(), nobody)), got[0].Comment) {
		t.Error("a caller without an id wrote a deleted comment")
	}
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		if rec := cw.as(viewer, auth.RoleViewer, method, at(root), map[string]any{"text": "x"}); rec.Code != http.StatusForbidden {
			t.Errorf("%s by who wrote it = %d", method, rec.Code)
		}
	}
	if rec := cw.as(admin, auth.RoleAdmin, http.MethodDelete, at(root), nil); rec.Code != http.StatusNotFound {
		t.Errorf("an admin deleting it again = %d", rec.Code)
	}
}

// Another project's comment is not found, whatever is asked of it, and the
// answer is the one for a comment that never was.
func TestAnotherProjectsComment(t *testing.T) {
	cw := newCommentWorld(t)
	c := cw.comment(viewer, mentionOf(editor))
	outsider := auth.Actor{Sub: "s", Tenant: tenantB, Role: auth.RoleAdmin, UserID: viewer}
	body := map[string]any{"text": "x"}
	for _, call := range []struct{ method, suffix string }{
		{http.MethodPatch, ""}, {http.MethodDelete, ""}, {http.MethodPost, "/replies"}, {http.MethodPost, "/resolve"}, {http.MethodPost, "/reopen"},
	} {
		theirs := cw.asActor(outsider, call.method, at(c)+call.suffix, body)
		none := cw.asActor(outsider, call.method, "/api/v1/comments/"+uuid.NewString()+call.suffix, body)
		if theirs.Code != http.StatusNotFound || theirs.Body.String() != none.Body.String() {
			t.Errorf("%s %s = %d %s, a comment that never was = %s", call.method, call.suffix, theirs.Code, theirs.Body, none.Body)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if rec := cw.asActor(outsider, method, path(cw.doc.ID, "/comments"), body); rec.Code != http.StatusNotFound {
			t.Errorf("%s on another project's page = %d", method, rec.Code)
		}
	}
	outsider.UserID = editor // mentioned, but in the other project
	for _, p := range []string{"/api/v1/comments/mentions", "/api/v1/activity/waiting"} {
		if rec := cw.asActor(outsider, http.MethodGet, p, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), c.ID.String()) {
			t.Errorf("%s in another project = %d %s", p, rec.Code, rec.Body)
		}
	}
}

func TestMentionsAndWaitingNameThePage(t *testing.T) {
	cw := newCommentWorld(t)
	if w := cw.waiting(editor); w.Count != 0 || w.First != nil {
		t.Fatalf("nothing waits = %+v", w)
	}
	first := cw.comment(viewer, mentionOf(editor))
	cw.comment(viewer, mentionOf(editor))
	w := cw.waiting(editor)
	if w.Count != 2 || w.First == nil || w.First.ID != first.ID || w.First.ComponentKey != "hero" ||
		w.First.Document != (pageRef{ID: cw.doc.ID, Type: "page", Title: "Home"}) {
		t.Errorf("waiting = %+v", w)
	}
	got := cw.mentions(editor)
	if len(got) != 2 || got[1].ID != first.ID || got[0].Document.Title != "Home" || got[0].AuthorName != viewerPerson.Name {
		t.Errorf("mentions = %+v", got)
	}
	if _, err := cw.store.SoftDelete(context.Background(), uuid.MustParse(tenantA), cw.doc.ID); err != nil {
		t.Fatal(err)
	}
	if n, w := len(cw.mentions(editor)), cw.waiting(editor); n != 0 || w.Count != 0 {
		t.Errorf("with the page in the bin: %d mentions, %d waiting", n, w.Count)
	}
	// A key is nobody: it is mentioned nowhere.
	key := auth.Actor{Sub: "apikey:" + editor.String(), Tenant: tenantA, Role: auth.RolePublisher}
	for _, p := range []string{"/api/v1/comments/mentions", "/api/v1/activity/waiting"} {
		if rec := cw.asActor(key, http.MethodGet, p, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "hero") {
			t.Errorf("%s with a key = %d %s", p, rec.Code, rec.Body)
		}
	}
}

// Once a member is removed or erased, no comment has their name: not as the
// author, and not where they were mentioned.
func TestARemovedMemberHasNoNameInComments(t *testing.T) {
	cw := newCommentWorld(t)
	cw.comment(editor, mentionOf(editor))
	erased := time.Now()
	for name, change := range map[string]func(*users.User){
		"removed":  func(u *users.User) { u.Role = "none" },
		"disabled": func(u *users.User) { u.Status = "disabled" },
		"erased":   func(u *users.User) { u.ErasedAt = &erased },
	} {
		before := cw.ppl.list
		cw.ppl.list = slices.Clone(before)
		change(&cw.ppl.list[0])
		rec := cw.as(viewer, auth.RoleViewer, http.MethodGet, path(cw.doc.ID, "/comments"), nil)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), editorPerson.Name) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if rec := cw.as(viewer, auth.RoleViewer, http.MethodPost, path(cw.doc.ID, "/comments"), map[string]any{"text": mentionOf(editor)}); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: mentioned again = %d", name, rec.Code)
		}
		cw.ppl.list = before
	}
	// Without a role in the project they are refused before any comment is read.
	for _, p := range []string{"/api/v1/comments/mentions", "/api/v1/activity/waiting"} {
		if rec := cw.as(editor, auth.RoleNone, http.MethodGet, p, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s without a role = %d", p, rec.Code)
		}
	}
}

func TestCommentTextIsNeverLogged(t *testing.T) {
	cw := newCommentWorld(t)
	words := testfake.Text(3)
	c := cw.comment(viewer, words)
	cw.reply(viewer, c, words)
	for _, call := range []struct {
		method, suffix string
		want           int
	}{
		{http.MethodPatch, "", http.StatusOK}, {http.MethodPost, "/resolve", http.StatusOK}, {http.MethodDelete, "", http.StatusNoContent},
	} {
		if rec := cw.as(viewer, auth.RoleViewer, call.method, at(c)+call.suffix, map[string]any{"text": words + "."}); rec.Code != call.want {
			t.Fatalf("%s %s = %d %s", call.method, call.suffix, rec.Code, rec.Body)
		}
	}
	cw.as(viewer, auth.RoleViewer, http.MethodPost, path(cw.doc.ID, "/comments"), map[string]any{"text": words + mentionOf(gone)})
	logs := cw.logs.String()
	for _, event := range []string{"comment.created", "comment.replied", "comment.edited", "comment.resolved", "comment.deleted"} {
		if !strings.Contains(logs, event) {
			t.Errorf("no %s in the log", event)
		}
	}
	if strings.Contains(logs, words) {
		t.Errorf("a comment's text is in the log: %s", logs)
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

func (brokenComments) Waiting(context.Context, uuid.UUID, uuid.UUID) (comments.Waiting, error) {
	return comments.Waiting{}, errors.New("down")
}

// A store or user directory that fails is a 500, never an empty list.
func TestCommentReadsWhenAStoreFails(t *testing.T) {
	cw := newCommentWorld(t)
	list, mentions, waiting := path(cw.doc.ID, "/comments"), "/api/v1/comments/mentions", "/api/v1/activity/waiting"
	cw.comment(viewer, mentionOf(editor))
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
	for _, p := range []string{list, mentions, waiting} {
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
