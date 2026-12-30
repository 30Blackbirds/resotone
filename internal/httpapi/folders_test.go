package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Folders and addresses (US-R110, US-R123, US-R126). Names are rockfaker's,
// seed 42.
var (
	folderName, otherFolder = testfake.Album(0).Title, testfake.Album(1).Title
	folderPath, otherPath   = content.Slugify(folderName), content.Slugify(otherFolder)
	folderPage              = testfake.Album(3).Title
	pageSlug                = content.Slugify(folderPage)
)

const foldersURL = "/api/v1/document-folders"

func makeFolder(t *testing.T, h http.Handler, tenant, name string, parent *uuid.UUID) content.Folder {
	t.Helper()
	rec := do(t, h, http.MethodPost, foldersURL, tenant, map[string]any{"name": name, "parentId": parent})
	wantStatus(t, rec, http.StatusCreated, "make a folder")
	return decodeAs[content.Folder](t, rec)
}

func pageInFolder(t *testing.T, h http.Handler, f *uuid.UUID, title string) content.Document {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "page", "title": title, "folderId": f})
	wantStatus(t, rec, http.StatusCreated, "make a page")
	return decodeAs[content.Document](t, rec)
}

func TestFolderRoutes(t *testing.T) {
	h := testRouter(t)
	a := makeFolder(t, h, tenantA, folderName, nil)
	b := makeFolder(t, h, tenantA, otherFolder, &a.ID)
	if a.Path != folderPath || b.Path != folderPath+"/"+otherPath {
		t.Errorf("paths = %q, %q", a.Path, b.Path)
	}
	one := pageInFolder(t, h, &a.ID, folderPage)
	two := pageInFolder(t, h, &a.ID, folderPage)
	if one.Slug != folderPath+"/"+pageSlug || two.Slug != one.Slug+"-2" {
		t.Errorf("slugs = %q, %q", one.Slug, two.Slug)
	}
	wantStatus(t, do(t, h, http.MethodPost, path(one.ID, "/publish"), tenantA, nil), http.StatusOK, "publish")

	list := decodeAs[struct{ Folders []content.Folder }](t, do(t, h, http.MethodGet, foldersURL, tenantA, nil))
	if len(list.Folders) != 2 {
		t.Fatalf("folders = %+v", list)
	}
	for _, f := range list.Folders {
		if f.ID == a.ID && (f.Pages != 2 || f.Published != 1) {
			t.Errorf("counts = %+v", f)
		}
	}
	// The tree says where each page is.
	tree := decodeAs[struct{ Documents []content.TreeItem }](t, do(t, h, http.MethodGet, "/api/v1/documents/tree?q="+pageSlug+"-2", tenantA, nil))
	if len(tree.Documents) != 1 || tree.Documents[0].FolderID == nil || *tree.Documents[0].FolderID != a.ID {
		t.Errorf("tree = %+v", tree)
	}

	rec := do(t, h, http.MethodDelete, foldersURL+"/"+a.ID.String(), tenantA, nil)
	wantStatus(t, rec, http.StatusConflict, "delete a full folder")
	if got := decodeAs[map[string]any](t, rec); got["code"] != "folder_not_empty" || got["pages"] != 2.0 || got["folders"] != 1.0 {
		t.Errorf("refusal = %v", got)
	}
	wantStatus(t, do(t, h, http.MethodDelete, foldersURL+"/"+b.ID.String(), tenantA, nil), http.StatusNoContent, "delete an empty folder")

	rec = do(t, h, http.MethodPatch, foldersURL+"/"+a.ID.String(), tenantA, map[string]any{"name": otherFolder})
	wantStatus(t, rec, http.StatusOK, "rename")
	if f := decodeAs[content.Folder](t, rec); f.Path != otherPath || f.Published != 1 {
		t.Errorf("renamed = %+v", f)
	}
	ed := decodeAs[content.EditorDocument](t, do(t, h, http.MethodGet, path(one.ID, "/draft"), tenantA, nil))
	if ed.Slug != otherPath+"/"+pageSlug || ed.LiveSlug != folderPath+"/"+pageSlug || ed.Status != content.StatusChanged {
		t.Errorf("page after the rename = %+v", ed)
	}
	// Plain and encoded, the live address answers here too.
	for _, slug := range []string{ed.LiveSlug, strings.ReplaceAll(ed.LiveSlug, "/", "%2F")} {
		wantStatus(t, do(t, h, http.MethodGet, "/api/v1/content/page/"+slug, tenantA, nil), http.StatusOK, "read "+slug)
	}
}

func TestFolderRefusals(t *testing.T) {
	h := testRouter(t)
	a := makeFolder(t, h, tenantA, folderName, nil)
	b := makeFolder(t, h, tenantA, otherFolder, &a.ID)
	c := makeFolder(t, h, tenantA, otherFolder, &b.ID)
	long := makeFolder(t, h, tenantA, "a", nil)
	wantStatus(t, do(t, h, http.MethodPost, "/api/v1/documents", tenantA,
		map[string]any{"type": "page", "title": folderPage, "slug": strings.Repeat("x", 198), "folderId": long.ID}), http.StatusCreated, "a long slug")
	none := uuid.NewString()
	page := pageInFolder(t, h, nil, folderPage)
	cases := map[string]struct {
		method, url string
		body        map[string]any
		status      int
		code        string
	}{
		"no name":            {http.MethodPost, foldersURL, map[string]any{"name": " "}, http.StatusBadRequest, "invalid_folder_name"},
		"a fourth level":     {http.MethodPost, foldersURL, map[string]any{"name": folderName, "parentId": c.ID}, http.StatusUnprocessableEntity, "folder_depth"},
		"no such parent":     {http.MethodPost, foldersURL, map[string]any{"name": folderName, "parentId": none}, http.StatusNotFound, "folder_not_found"},
		"the address again":  {http.MethodPost, foldersURL, map[string]any{"name": folderName}, http.StatusConflict, "folder_taken"},
		"rename to it":       {http.MethodPatch, foldersURL + "/" + long.ID.String(), map[string]any{"name": folderName}, http.StatusConflict, "folder_taken"},
		"rename, too long":   {http.MethodPatch, foldersURL + "/" + long.ID.String(), map[string]any{"name": "ab"}, http.StatusUnprocessableEntity, "address_too_long"},
		"rename no folder":   {http.MethodPatch, foldersURL + "/" + none, map[string]any{"name": folderName}, http.StatusNotFound, "folder_not_found"},
		"delete no folder":   {http.MethodDelete, foldersURL + "/" + none, nil, http.StatusNotFound, "folder_not_found"},
		"page in no folder":  {http.MethodPost, "/api/v1/documents", map[string]any{"type": "page", "title": folderPage, "folderId": none}, http.StatusNotFound, "folder_not_found"},
		"slug in no folder":  {http.MethodPost, "/api/v1/documents", map[string]any{"type": "page", "title": folderPage, "slug": "nowhere/" + pageSlug}, http.StatusUnprocessableEntity, "no_folder"},
		"draft in no folder": {http.MethodPut, path(page.ID, "/draft"), map[string]any{"slug": "nowhere/" + pageSlug}, http.StatusUnprocessableEntity, "no_folder"},
		"move to no folder":  {http.MethodPut, path(page.ID, "/draft"), map[string]any{"folderId": none}, http.StatusNotFound, "folder_not_found"},
	}
	for name, tc := range cases {
		rec := do(t, h, tc.method, tc.url, tenantA, tc.body)
		if got := decodeAs[map[string]any](t, rec); rec.Code != tc.status || got["code"] != tc.code {
			t.Errorf("%s = %d %v, want %d %s", name, rec.Code, got, tc.status, tc.code)
		}
	}
	for _, m := range []string{http.MethodPatch, http.MethodDelete} {
		wantStatus(t, do(t, h, m, foldersURL+"/x", tenantA, map[string]any{"name": folderName}), http.StatusBadRequest, m+" a folder that is not an id")
	}
	wantStatus(t, do(t, h, http.MethodPut, path(page.ID, "/draft"), tenantA, map[string]any{"folderId": 7}), http.StatusBadRequest, "a folder that is a number")
}

// folderId in a draft: an id moves the page, null takes it to the top, and
// leaving it out leaves it where it is (US-R123 AC-5).
func TestMovingAPage(t *testing.T) {
	h := testRouter(t)
	a := makeFolder(t, h, tenantA, folderName, nil)
	page := pageInFolder(t, h, nil, folderPage)
	for _, step := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"folderId": a.ID}, folderPath + "/" + pageSlug},
		{map[string]any{"title": testfake.Album(4).Title}, folderPath + "/" + pageSlug},
		{map[string]any{"folderId": a.ID, "slug": "new"}, folderPath + "/new"},
		{map[string]any{"folderId": nil}, "new"},
		{map[string]any{"slug": folderPath + "/" + pageSlug}, folderPath + "/" + pageSlug},
	} {
		rec := do(t, h, http.MethodPut, path(page.ID, "/draft"), tenantA, step.body)
		wantStatus(t, rec, http.StatusOK, fmt.Sprint(step.body))
		if got := decodeAs[content.EditorDocument](t, rec); got.Slug != step.want || (got.FolderID != nil) != strings.Contains(step.want, "/") {
			t.Errorf("%v: %q in %v, want %q", step.body, got.Slug, got.FolderID, step.want)
		}
	}
	// A copy is made in the same folder.
	rec := do(t, h, http.MethodPost, path(page.ID, "/duplicate"), tenantA, nil)
	if got := decodeAs[content.Document](t, rec); got.Slug != folderPath+"/"+pageSlug+"-copy" || got.FolderID == nil || *got.FolderID != a.ID {
		t.Errorf("copy = %q in %v", got.Slug, got.FolderID)
	}
}

func TestASingletonIsNeverInAFolder(t *testing.T) {
	h := singletonRouter(t)
	f := makeFolder(t, h, tenantA, folderName, nil)
	in := map[string]any{"type": "siteSettings", "folderId": f.ID}
	wantStatus(t, do(t, h, http.MethodPost, "/api/v1/documents", tenantA, in), http.StatusBadRequest, "create in a folder")
	delete(in, "folderId")
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, in)
	wantStatus(t, rec, http.StatusCreated, "create")
	d := decodeAs[content.Document](t, rec)
	for _, body := range []map[string]any{{"folderId": f.ID}, {"slug": folderPath + "/x"}, {"slug": "x"}} {
		wantStatus(t, do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, body), http.StatusBadRequest, fmt.Sprint(body))
	}
	wantStatus(t, do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"slug": d.Slug}), http.StatusOK, "its own slug")
}

// Another project's folder and page are not there: 404, and nothing of them in
// the answer.
func TestAnotherProjectsFolder(t *testing.T) {
	h := testRouter(t)
	theirs := makeFolder(t, h, tenantA, folderName, nil)
	page := pageInFolder(t, h, &theirs.ID, folderPage)
	mine := makeFolder(t, h, tenantB, otherFolder, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantB, map[string]any{"type": "page", "title": otherFolder})
	own := decodeAs[content.Document](t, rec)
	for name, tc := range map[string]struct {
		method, url string
		body        map[string]any
	}{
		"rename":        {http.MethodPatch, foldersURL + "/" + theirs.ID.String(), map[string]any{"name": otherFolder}},
		"delete":        {http.MethodDelete, foldersURL + "/" + theirs.ID.String(), nil},
		"make in it":    {http.MethodPost, foldersURL, map[string]any{"name": otherFolder, "parentId": theirs.ID}},
		"page in it":    {http.MethodPost, "/api/v1/documents", map[string]any{"type": "page", "title": otherFolder, "folderId": theirs.ID}},
		"move there":    {http.MethodPut, path(own.ID, "/draft"), map[string]any{"folderId": theirs.ID}},
		"move theirs":   {http.MethodPut, path(page.ID, "/draft"), map[string]any{"folderId": mine.ID}},
		"copy theirs":   {http.MethodPost, path(page.ID, "/duplicate"), nil},
		"restore there": {http.MethodPost, path(page.ID, "/restore"), map[string]any{"slug": otherPath + "/x"}},
	} {
		rec := do(t, h, tc.method, tc.url, tenantB, tc.body)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), folderName) || strings.Contains(rec.Body.String(), folderPath) ||
			strings.Contains(rec.Body.String(), folderPage) {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	if list := do(t, h, http.MethodGet, foldersURL, tenantB, nil).Body.String(); strings.Contains(list, folderPath) {
		t.Errorf("listed: %s", list)
	}
}

// An Editor moves a published page and renames its folder. What visitors get,
// and where an old address leads, changes only with a Publisher's publish.
func TestAnEditorChangesNoLiveAddress(t *testing.T) {
	fx := newPatchFixture(t)
	tid, id := uuid.MustParse(patchTenant), uuid.MustParse(fx.id)
	live, err := fx.s.Publish(t.Context(), tid, id)
	if err != nil {
		t.Fatal(err)
	}
	as := func(role auth.Role, method, url, body string, want int) string {
		t.Helper()
		rec := asRole(t, fx.s, role, method, url, body)
		wantStatus(t, rec, want, method+" "+url)
		return rec.Body.String()
	}
	as(auth.RoleViewer, http.MethodPost, foldersURL, `{"name":"x"}`, http.StatusForbidden)
	as(auth.RoleEditor, http.MethodPost, foldersURL, `{"name":`+quoted(folderName)+`}`, http.StatusCreated)
	fs, _ := fx.s.Folders(t.Context(), tid)
	as(auth.RoleViewer, http.MethodPut, fx.url+"/draft", `{"folderId":"`+fs[0].ID.String()+`"}`, http.StatusForbidden)
	as(auth.RoleEditor, http.MethodPut, fx.url+"/draft", `{"folderId":"`+fs[0].ID.String()+`"}`, http.StatusOK)
	as(auth.RoleEditor, http.MethodPatch, foldersURL+"/"+fs[0].ID.String(), `{"name":`+quoted(otherFolder)+`}`, http.StatusOK)
	as(auth.RoleEditor, http.MethodPost, fx.url+"/publish", "", http.StatusForbidden)
	if d, err := fx.s.GetPublished(t.Context(), tid, live.Type, live.Slug); err != nil || d.Title != live.Title || !d.UpdatedAt.Equal(live.UpdatedAt) {
		t.Errorf("the live page changed: %+v, %v", d, err)
	}
	if to, err := fx.s.MovedTo(t.Context(), tid, live.Type, live.Slug); err == nil {
		t.Errorf("an editor made the old address lead to %q", to)
	}
	as(auth.RolePublisher, http.MethodPost, fx.url+"/publish", "", http.StatusOK)
	if to, err := fx.s.MovedTo(t.Context(), tid, live.Type, live.Slug); err != nil || to != otherPath+"/"+live.Slug {
		t.Errorf("after the publish it leads to %q, %v", to, err)
	}
}

// The event says both addresses, so a site refreshes both.
func TestAnEventNamesThePreviousAddress(t *testing.T) {
	rig := newEventRig(t, auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleAdmin})
	createWebhookVia(t, rig, webhookBody)
	d := decodeAs[content.Document](t, rig.call(t, http.MethodPost, "/api/v1/documents", postBody))
	f := decodeAs[content.Folder](t, rig.call(t, http.MethodPost, foldersURL, `{"name":`+quoted(folderName)+`}`))
	move := `{"folderId":"` + f.ID.String() + `"}`
	for _, step := range []struct{ method, url, body string }{
		{http.MethodPost, path(d.ID, "/publish"), ""},
		{http.MethodPut, path(d.ID, "/draft"), move},
		{http.MethodPost, path(d.ID, "/publish"), ""},
		{http.MethodPut, path(d.ID, "/draft"), `{"folderId":null}`},
		{http.MethodPost, path(d.ID, "/unpublish"), ""},
	} {
		wantStatus(t, rig.call(t, step.method, step.url, step.body), http.StatusOK, step.method+" "+step.url)
	}
	var got [][2]string
	moved := folderPath + "/hello"
	for _, e := range rig.events {
		// A move saves a draft: visitors have no other address yet.
		if e.Type == content.EventDraftSaved {
			if e.PreviousSlug != "" {
				t.Errorf("a saved draft names a previous address: %+v", e)
			}
			continue
		}
		got = append(got, [2]string{e.Slug, e.PreviousSlug})
	}
	if want := [][2]string{{"hello", ""}, {moved, "hello"}, {"hello", moved}}; !slices.Equal(got, want) {
		t.Errorf("slug and previous slug = %v, want %v", got, want)
	}
}
