package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// mediaRouter is a router whose media service knows where files are used,
// from the same in-memory content store the documents routes write.
func mediaRouter(t *testing.T, opts ...media.ServiceOption) (http.Handler, *content.MemoryStore, *bytes.Buffer) {
	t.Helper()
	docs := content.NewMemoryStore()
	store := media.NewMemoryStore()
	usage := media.DocumentUsage{Docs: media.DocumentLister(func(ctx context.Context, tid uuid.UUID) ([]media.DocumentRef, error) {
		list, err := docs.List(ctx, tid, content.ListFilter{Deleted: content.DeletedInclude})
		pending := docs.PendingBodies(tid)
		out := make([]media.DocumentRef, len(list))
		for i, d := range list {
			out[i] = media.DocumentRef{ID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug, Status: d.Status, Bodies: []json.RawMessage{d.Body, pending[d.ID]}}
		}
		return out, err
	})}
	store.SetUsage(usage)
	svc := media.NewService(store, media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"),
		append([]media.ServiceOption{media.WithUsage(usage)}, opts...)...)
	var logs bytes.Buffer
	h := NewRouter(Deps{
		Store: docs, Schemas: schema.Static{R: mustRegistry(t)}, Media: svc, Video: media.NewVimeoProvider(),
		Settings: settings.NewMemoryStore(), Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	return h, docs, &logs
}

func pngFixture(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// multipartReq sends one file, and any extra form fields, to path.
func multipartReq(t *testing.T, h http.Handler, method, path, tenant, filename string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Dev-Tenant", tenant)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

type listBody struct {
	Assets     []assetResponse `json:"assets"`
	Total      int             `json:"total"`
	NextCursor *string         `json:"nextCursor"`
	Rules      media.Rules     `json:"rules"`
}

func createFolder(t *testing.T, h http.Handler, name string) media.Folder {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/asset-folders", tenantA, map[string]string{"name": name})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder = %d %s", rec.Code, rec.Body)
	}
	return decode[media.Folder](t, rec)
}

func upload(t *testing.T, h http.Handler, name string, data []byte, folder string) assetResponse {
	t.Helper()
	fields := map[string]string{}
	if folder != "" {
		fields["folder"] = folder
	}
	rec := multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenantA, name, data, fields)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload %s = %d %s", name, rec.Code, rec.Body)
	}
	return decode[assetResponse](t, rec)
}

func TestMediaLibraryBrowseSearchFilter(t *testing.T) {
	h, _, logs := mediaRouter(t)
	press := createFolder(t, h, "Press")
	stage := upload(t, h, "stage.png", pngFixture(t, 4, 4), press.ID.String())
	upload(t, h, "cover.png", pngFixture(t, 4, 4), "")
	upload(t, h, "rider.pdf", pdfFixture(), press.ID.String())
	if stage.FolderID == nil || *stage.FolderID != press.ID || stage.PreviewURL == "" || stage.Tags == nil {
		t.Fatalf("upload into Press = %+v", stage)
	}
	if rec := do(t, h, http.MethodPatch, "/api/v1/assets/"+stage.ID.String(), tenantA, map[string]any{"alt": subjectPerson.Name + " on stage"}); rec.Code != http.StatusOK {
		t.Fatalf("patch alt = %d %s", rec.Code, rec.Body)
	}

	for query, want := range map[string]int{
		"":                                     3,
		"?kind=image":                          2,
		"?kind=document":                       1,
		"?folder=" + press.ID.String():         2,
		"?q=STAGE":                             1,
		"?q=zzzz":                              0,
		"?q=cover&folder=" + press.ID.String(): 0,
		"?unused=true":                         3,
	} {
		rec := do(t, h, http.MethodGet, "/api/v1/assets"+query, tenantA, nil)
		body := decode[listBody](t, rec)
		if rec.Code != http.StatusOK || body.Total != want || len(body.Assets) != want {
			t.Errorf("GET %s = %d, total %d; want %d", query, rec.Code, body.Total, want)
		}
		if body.Rules.MaxBytes == 0 || len(body.Rules.AllowedTypes) == 0 {
			t.Errorf("GET %s carries no rules", query)
		}
	}
	for _, bad := range []string{"?kind=photos", "?folder=x", "?unused=maybe", "?limit=0", "?limit=201", "?cursor=!!"} {
		if rec := do(t, h, http.MethodGet, "/api/v1/assets"+bad, tenantA, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400 (a filter is never ignored)", bad, rec.Code)
		}
	}
	if body := decode[listBody](t, do(t, h, http.MethodGet, "/api/v1/assets", tenantB, nil)); body.Total != 0 {
		t.Errorf("another project sees %d files", body.Total)
	}
	if !strings.Contains(logs.String(), "media.uploaded") || strings.Contains(logs.String(), "stage.png") {
		t.Errorf("the upload event is missing, or carries a file name: %s", logs)
	}
}

func TestMediaLibraryPages(t *testing.T) {
	h, _, _ := mediaRouter(t)
	for range 5 {
		upload(t, h, "a.png", pngFixture(t, 2, 2), "")
		time.Sleep(time.Millisecond) // distinct creation times keep the order total
	}
	seen := map[string]bool{}
	next := ""
	for page := 0; page < 5; page++ {
		path := "/api/v1/assets?limit=2"
		if next != "" {
			path += "&cursor=" + url.QueryEscape(next)
		}
		body := decode[listBody](t, do(t, h, http.MethodGet, path, tenantA, nil))
		if body.Total != 5 {
			t.Fatalf("total = %d", body.Total)
		}
		for _, a := range body.Assets {
			seen[a.ID.String()] = true
		}
		if body.NextCursor == nil {
			break
		}
		next = *body.NextCursor
	}
	if len(seen) != 5 {
		t.Fatalf("paged through %d distinct files, want 5", len(seen))
	}
}

func TestMediaUploadRefusedByRules(t *testing.T) {
	h, _, logs := mediaRouter(t, media.WithRules(media.StaticRules{MaxBytes: 200, AllowedTypes: []string{"image/png"}}))
	rec := multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenantA, "big.png", pngFixture(t, 100, 100), nil)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), `"code":"too_large"`) ||
		!strings.Contains(rec.Body.String(), `"maxBytes":200`) {
		t.Errorf("too large = %d %s", rec.Code, rec.Body)
	}
	rec = multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenantA, "rider.png", pdfFixture(), nil)
	if rec.Code != http.StatusUnsupportedMediaType || !strings.Contains(rec.Body.String(), `"allowed":["image/png"]`) {
		t.Errorf("a PDF named .png = %d %s, want 415 naming the project's types", rec.Code, rec.Body)
	}
	if rec := multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenantA, "ok.png", pngFixture(t, 2, 2), nil); rec.Code != http.StatusCreated {
		t.Errorf("a small PNG in the same project = %d", rec.Code)
	}
	if !strings.Contains(logs.String(), "reason=too_large") || !strings.Contains(logs.String(), "reason=type_not_allowed") {
		t.Errorf("media.upload_refused events: %s", logs)
	}
	rec = multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenantA, "a.png", pngFixture(t, 2, 2), map[string]string{"folder": "x"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid folder = %d", rec.Code)
	}
	rec = multipartReq(t, h, http.MethodPost, "/api/v1/assets", tenantA, "a.png", pngFixture(t, 2, 2), map[string]string{"folder": uuid.NewString()})
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "folder_not_found") {
		t.Errorf("unknown folder = %d %s", rec.Code, rec.Body)
	}
}

func TestMediaPatchDetails(t *testing.T) {
	h, _, logs := mediaRouter(t)
	a := upload(t, h, "stage.png", pngFixture(t, 8, 8), "")
	press := createFolder(t, h, "Press")
	path := "/api/v1/assets/" + a.ID.String()

	rec := do(t, h, http.MethodPatch, path, tenantA, map[string]any{
		"filename": "Stage", "alt": subjectPerson.Name, "copyright": "Photo: " + photographerPerson.Name, "tags": []string{genreTag},
		"focus": map[string]float64{"x": 0.3, "y": 0.6}, "folderId": press.ID,
	})
	got := decode[assetResponse](t, rec)
	if rec.Code != http.StatusOK || got.Filename != "Stage" || got.Focus == nil || got.FolderID == nil || got.URL != a.URL {
		t.Fatalf("patch = %d %+v (the URL must not change)", rec.Code, got)
	}
	rec = do(t, h, http.MethodPatch, path, tenantA, map[string]any{"folderId": nil})
	if got = decode[assetResponse](t, rec); got.FolderID != nil {
		t.Errorf("null moves to the top level: %+v", got)
	}
	rec = do(t, h, http.MethodPatch, path, tenantA, map[string]any{"focus": nil})
	got = decode[assetResponse](t, rec)
	if got.Focus != nil || got.FolderID != nil || got.Alt != subjectPerson.Name {
		t.Errorf("null clears focus and folder, keeps the rest: %+v", got)
	}
	if !strings.Contains(logs.String(), "media.moved") || !strings.Contains(logs.String(), "media.updated") {
		t.Errorf("events: %s", logs)
	}
	for name, c := range map[string]struct {
		body any
		code int
	}{
		"focus out of range": {map[string]any{"focus": map[string]float64{"x": 2, "y": 0}}, http.StatusUnprocessableEntity},
		"focus not a point":  {map[string]any{"focus": "middle"}, http.StatusBadRequest},
		"folder not an id":   {map[string]any{"folderId": 7}, http.StatusBadRequest},
		"unknown folder":     {map[string]any{"folderId": uuid.NewString()}, http.StatusNotFound},
		"empty name":         {map[string]any{"filename": " "}, http.StatusUnprocessableEntity},
		"unknown key":        {map[string]any{"hotspot": 1}, http.StatusBadRequest},
	} {
		if rec := do(t, h, http.MethodPatch, path, tenantA, c.body); rec.Code != c.code {
			t.Errorf("%s = %d %s, want %d", name, rec.Code, rec.Body, c.code)
		}
	}
	if rec := do(t, h, http.MethodPatch, path, tenantB, map[string]any{"alt": "x"}); rec.Code != http.StatusNotFound {
		t.Errorf("patch across projects = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPatch, "/api/v1/assets/nope", tenantA, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("patch bad id = %d", rec.Code)
	}
}

func TestMediaReplace(t *testing.T) {
	h, _, _ := mediaRouter(t)
	a := upload(t, h, "stage.png", pngFixture(t, 4, 4), "")
	do(t, h, http.MethodPatch, "/api/v1/assets/"+a.ID.String(), tenantA, map[string]any{"alt": subjectPerson.Name})
	path := "/api/v1/assets/" + a.ID.String() + "/content"
	rec := multipartReq(t, h, http.MethodPut, path, tenantA, "stage-v2.png", pngFixture(t, 9, 5), nil)
	got := decode[assetResponse](t, rec)
	if rec.Code != http.StatusOK || got.ID != a.ID || got.Alt != subjectPerson.Name || *got.Width != 9 || got.URL == a.URL {
		t.Fatalf("replace = %d %+v", rec.Code, got)
	}
	if rec := multipartReq(t, h, http.MethodPut, path, tenantA, "r.pdf", pdfFixture(), nil); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "kind_mismatch") {
		t.Errorf("PDF over an image = %d %s", rec.Code, rec.Body)
	}
	if rec := multipartReq(t, h, http.MethodPut, path, tenantB, "x.png", pngFixture(t, 2, 2), nil); rec.Code != http.StatusNotFound {
		t.Errorf("replace across projects = %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader("x"))
	req.Header.Set("X-Dev-Tenant", tenantA)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("replace without a file = %d", w.Code)
	}
}

func TestMediaUsageAndDeleteOfAUsedFile(t *testing.T) {
	h, docs, logs := mediaRouter(t)
	used := upload(t, h, "stage.png", pngFixture(t, 4, 4), "")
	free := upload(t, h, "old.png", pngFixture(t, 4, 4), "")
	tid := uuid.MustParse(tenantA)
	if _, err := docs.Create(context.Background(), tid, content.CreateInput{
		Type: "page", Slug: "home", Title: "Home", Body: json.RawMessage(`{"hero":{"image":"` + used.ID.String() + `"}}`),
	}); err != nil {
		t.Fatal(err)
	}

	type usage struct {
		Uses []media.Use `json:"uses"`
	}
	u := decode[usage](t, do(t, h, http.MethodGet, "/api/v1/assets/"+used.ID.String()+"/usage", tenantA, nil))
	if len(u.Uses) != 1 || u.Uses[0].Title != "Home" || u.Uses[0].Fields[0] != "hero.image" {
		t.Fatalf("usage = %+v", u)
	}
	if u := decode[usage](t, do(t, h, http.MethodGet, "/api/v1/assets/"+free.ID.String()+"/usage", tenantA, nil)); len(u.Uses) != 0 || u.Uses == nil {
		t.Errorf("unused file's uses = %#v, want []", u.Uses)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/assets/"+used.ID.String()+"/usage", tenantB, nil); rec.Code != http.StatusNotFound {
		t.Errorf("usage across projects = %d", rec.Code)
	}
	if body := decode[listBody](t, do(t, h, http.MethodGet, "/api/v1/assets?unused=true", tenantA, nil)); body.Total != 1 || body.Assets[0].ID != free.ID {
		t.Errorf("unused = %+v", body)
	}

	rec := do(t, h, http.MethodDelete, "/api/v1/assets/"+used.ID.String(), tenantA, nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"asset_in_use"`) || !strings.Contains(rec.Body.String(), "Home") {
		t.Fatalf("delete a used file = %d %s, want 409 naming Home", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/assets/"+used.ID.String(), tenantA, nil); rec.Code != http.StatusOK {
		t.Error("the refused file is gone")
	}
	// A file that only unpublished changes hold is in use as well.
	drafted := upload(t, h, "poster.png", pngFixture(t, 4, 4), "")
	if _, err := docs.Publish(context.Background(), tid, u.Uses[0].DocumentID); err != nil {
		t.Fatal(err)
	}
	pending := json.RawMessage(`{"poster":"` + drafted.ID.String() + `"}`)
	if _, err := docs.SaveDraft(context.Background(), tid, u.Uses[0].DocumentID, content.DraftInput{Body: &pending}); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/assets/"+drafted.ID.String(), tenantA, nil); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"poster"`) {
		t.Errorf("delete a file used in unpublished changes = %d %s, want 409 naming the field", rec.Code, rec.Body)
	}
	if body := decode[listBody](t, do(t, h, http.MethodGet, "/api/v1/assets?unused=true", tenantA, nil)); body.Total != 1 || body.Assets[0].ID != free.ID {
		t.Errorf("unused with unpublished changes = %+v", body)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/assets/"+free.ID.String(), tenantA, nil); rec.Code != http.StatusOK {
		t.Errorf("delete an unused file = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/assets/"+free.ID.String()+"/restore", tenantA, nil); rec.Code != http.StatusOK {
		t.Errorf("restore = %d", rec.Code)
	}
	for _, e := range []string{"media.delete_refused", "media.deleted", "media.restored"} {
		if !strings.Contains(logs.String(), e) {
			t.Errorf("no %s event", e)
		}
	}
}

func TestMediaDownloadOriginal(t *testing.T) {
	h, _, _ := mediaRouter(t)
	data := pngFixture(t, 3, 3)
	a := upload(t, h, "Stage photo.png", data, "")
	rec := do(t, h, http.MethodGet, "/api/v1/assets/"+a.ID.String()+"/original", tenantA, nil)
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("download = %d, %d bytes", rec.Code, len(body))
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="Stage photo.png"` {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers = %v", rec.Header())
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/assets/"+a.ID.String()+"/original", tenantB, nil); rec.Code != http.StatusNotFound {
		t.Errorf("download across projects = %d", rec.Code)
	}
}

// putOnly is a backend that cannot read bytes back, like Bunny.
type putOnly struct{}

func (putOnly) Put(context.Context, string, string, []byte) error { return nil }
func (putOnly) Delete(context.Context, string) error              { return nil }
func (putOnly) Name() string                                      { return "put-only" }

func TestMediaDownloadRedirectsWhenStorageCannotServe(t *testing.T) {
	svc := media.NewService(media.NewMemoryStore(), putOnly{}, media.NewURLBuilder("https://cdn.test"))
	h := NewRouter(Deps{Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Media: svc, Settings: settings.NewMemoryStore()})
	a := upload(t, h, "a.png", pngFixture(t, 2, 2), "")
	rec := do(t, h, http.MethodGet, "/api/v1/assets/"+a.ID.String()+"/original", tenantA, nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != a.URL {
		t.Errorf("download = %d to %q, want 302 to %q", rec.Code, rec.Header().Get("Location"), a.URL)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/assets/"+a.ID.String()+"/preview", tenantA, nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != a.PreviewURL {
		t.Errorf("preview = %d to %q, want 302 to %q", rec.Code, rec.Header().Get("Location"), a.PreviewURL)
	}
}

// A file in the bin has no public address, so the people who may restore it
// see its picture here (US-R289).
func TestMediaPreviewShowsAFileInTheBin(t *testing.T) {
	store, backend := media.NewMemoryStore(), media.NewMemoryBackend()
	files := media.NewAssetServer(backend, store, nil)
	svc := media.NewService(store, backend, media.NewURLBuilder("https://cdn.test"), media.WithPreview(files.ServePreview))
	h := NewRouter(Deps{Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Media: svc, Settings: settings.NewMemoryStore()})
	small, wide := pngFixture(t, 3, 3), upload(t, h, "wide.png", pngFixture(t, 800, 4), "")
	a := upload(t, h, "small.png", small, "")
	preview := func(id uuid.UUID, tenant string) *httptest.ResponseRecorder {
		return do(t, h, http.MethodGet, "/api/v1/assets/"+id.String()+"/preview", tenant, nil)
	}
	for _, when := range []string{"live", "in the bin"} {
		rec := preview(a.ID, tenantA)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), small) || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s: a small image = %d %v", when, rec.Code, rec.Header())
		}
		if rec := preview(wide.ID, tenantA); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/webp" || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s: a wide image = %d %v", when, rec.Code, rec.Header())
		}
		if rec := preview(a.ID, tenantB); rec.Code != http.StatusNotFound {
			t.Errorf("%s: across projects = %d", when, rec.Code)
		}
		if when == "live" {
			for _, id := range []uuid.UUID{a.ID, wide.ID} {
				wantStatus(t, do(t, h, http.MethodDelete, "/api/v1/assets/"+id.String(), tenantA, nil), http.StatusOK, "delete")
			}
		}
	}
	doc := upload(t, h, "rider.pdf", []byte("%PDF-1.4\n%fake but sniffable\n"), "")
	if rec := preview(doc.ID, tenantA); rec.Code != http.StatusNotFound {
		t.Errorf("a file with no picture = %d, want 404", rec.Code)
	}
}

func TestMediaFolders(t *testing.T) {
	h, _, logs := mediaRouter(t)
	press := createFolder(t, h, "Press")
	if rec := do(t, h, http.MethodPost, "/api/v1/asset-folders", tenantA, map[string]string{"name": "press"}); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "folder_name_taken") {
		t.Errorf("duplicate name = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/asset-folders", tenantA, map[string]string{"name": ""}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("empty name = %d", rec.Code)
	}
	upload(t, h, "a.png", pngFixture(t, 2, 2), press.ID.String())
	upload(t, h, "b.png", pngFixture(t, 2, 2), press.ID.String())

	type folders struct {
		Folders []media.Folder `json:"folders"`
	}
	fs := decode[folders](t, do(t, h, http.MethodGet, "/api/v1/asset-folders", tenantA, nil))
	if len(fs.Folders) != 1 || fs.Folders[0].Count != 2 {
		t.Fatalf("folders = %+v", fs)
	}
	if fs := decode[folders](t, do(t, h, http.MethodGet, "/api/v1/asset-folders", tenantB, nil)); len(fs.Folders) != 0 {
		t.Error("another project sees the folder")
	}
	path := "/api/v1/asset-folders/" + press.ID.String()
	rec := do(t, h, http.MethodPatch, path, tenantA, map[string]string{"name": "Presse"})
	if rec.Code != http.StatusOK || decode[media.Folder](t, rec).Name != "Presse" {
		t.Errorf("rename = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, path, tenantB, map[string]string{"name": "Mine"}); rec.Code != http.StatusNotFound {
		t.Errorf("rename across projects = %d", rec.Code)
	}
	rec = do(t, h, http.MethodDelete, path, tenantA, nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"count":2`) || !strings.Contains(rec.Body.String(), "holds 2 files") {
		t.Errorf("delete non-empty = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/asset-folders/nope", tenantA, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("delete bad id = %d", rec.Code)
	}
	empty := createFolder(t, h, "Empty")
	if rec := do(t, h, http.MethodDelete, "/api/v1/asset-folders/"+empty.ID.String(), tenantA, nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete empty = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/asset-folders/"+empty.ID.String(), tenantA, nil); rec.Code != http.StatusNotFound {
		t.Errorf("delete twice = %d", rec.Code)
	}
	for _, e := range []string{"media.folder_created", "media.folder_renamed", "media.folder_deleted"} {
		if !strings.Contains(logs.String(), e) {
			t.Errorf("no %s event", e)
		}
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/asset-folders", tenantA, "not an object"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad body = %d", rec.Code)
	}
}

func TestCursorRoundTrip(t *testing.T) {
	c := media.Cursor{CreatedAt: time.Date(2026, 12, 20, 9, 30, 0, 123456789, time.UTC), ID: uuid.New()}
	got, err := decodeCursor(encodeCursor(c))
	if err != nil || !got.CreatedAt.Equal(c.CreatedAt) || got.ID != c.ID {
		t.Fatalf("round trip = %+v %v", got, err)
	}
	for _, bad := range []string{"!!", "bm9kb3Q", "eC55", "MTIzLm5vdC1hLXV1aWQ"} {
		if _, err := decodeCursor(bad); err == nil {
			t.Errorf("decodeCursor(%q) accepted", bad)
		}
	}
}

func TestMediaHelpers(t *testing.T) {
	if humanBytes(25<<20) != "25 MiB" || humanBytes(1500) != "1500 bytes" {
		t.Error("humanBytes")
	}
	for v, want := range map[any]string{"a": "a", true: "true", 3.5: "3.5"} {
		if got := toString(v); got != want {
			t.Errorf("toString(%v) = %q", v, got)
		}
	}
	if toString([]string{"a", "b"}) != "a,b" {
		t.Error("toString slice")
	}
	if got := (assetPatch{Alt: new(string), Focus: json.RawMessage(`null`)}).changed(); strings.Join(got, ",") != "alt,focus" {
		t.Errorf("changed = %v", got)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	h := &Handlers{media: media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("x"))}
	if got := h.allowedTypes(r); len(got) != len(media.AllowedTypes()) {
		t.Errorf("allowedTypes without a tenant = %v", got)
	}
	h.auditEvent(r, "media.test", uuid.Nil, "n", 1, "m", int64(2), "s", "x")
}

// A file in the bin is removed for good with 204; a live file is a conflict,
// and the file is gone afterwards, from the bin too.
func TestMediaPurge(t *testing.T) {
	h, _, logs := mediaRouter(t)
	a := upload(t, h, "rider.png", pngFixture(t, 4, 4), "")
	path := "/api/v1/assets/" + a.ID.String()
	if rec := do(t, h, http.MethodDelete, path+"/permanent", tenantA, nil); rec.Code != http.StatusConflict {
		t.Fatalf("purge a live file = %d %s, want 409", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, path, tenantA, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, path+"/permanent", tenantB, nil); rec.Code != http.StatusNotFound {
		t.Errorf("purge from another project = %d, want 404", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, path+"/permanent", tenantA, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("purge = %d %s, want 204", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, path+"/restore", tenantA, nil); rec.Code != http.StatusNotFound {
		t.Errorf("restore after purge = %d, want 404", rec.Code)
	}
	if !strings.Contains(logs.String(), "media.purged") {
		t.Error("no media.purged event")
	}
}
