package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/gettingstarted"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/tags"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// errStoreDown stands for a store failure the API cannot classify. Its text
// must reach the log and never the caller.
var errStoreDown = errors.New("pq: connection to 10.0.0.7 refused")

type failingContent struct{}

type failingGuide struct{}

func (failingGuide) Get(context.Context, uuid.UUID, uuid.UUID) (gettingstarted.State, error) {
	return gettingstarted.State{}, errStoreDown
}

func (failingGuide) Update(context.Context, uuid.UUID, gettingstarted.Change) error {
	return errStoreDown
}

func (failingGuide) SetDismissed(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return errStoreDown
}

func (failingContent) List(context.Context, uuid.UUID, content.ListFilter) ([]content.Document, error) {
	return nil, errStoreDown
}

func (failingContent) Count(context.Context, uuid.UUID, content.ListFilter) (int, error) {
	return 0, errStoreDown
}

func (failingContent) Get(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) GetPublished(context.Context, uuid.UUID, string, string) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) MovedTo(context.Context, uuid.UUID, string, string) (string, error) {
	return "", errStoreDown
}

func (failingContent) GetBySlug(context.Context, uuid.UUID, string, string) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) GetDraft(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Create(context.Context, uuid.UUID, content.CreateInput) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Update(context.Context, uuid.UUID, uuid.UUID, content.UpdateInput) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Publish(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Unpublish(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Draft(context.Context, uuid.UUID, uuid.UUID) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) SaveDraft(context.Context, uuid.UUID, uuid.UUID, content.DraftInput) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) PublishDraft(context.Context, uuid.UUID, uuid.UUID, *int, string) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) UnpublishDraft(context.Context, uuid.UUID, uuid.UUID, *int) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) Discard(context.Context, uuid.UUID, uuid.UUID, *int) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) RestoreVersion(context.Context, uuid.UUID, uuid.UUID, int, *int) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) History(context.Context, uuid.UUID, uuid.UUID, content.HistoryPage) ([]content.HistoryEntry, error) {
	return nil, errStoreDown
}

func (failingContent) VersionBody(context.Context, uuid.UUID, uuid.UUID, int) (content.Version, error) {
	return content.Version{}, errStoreDown
}

func (failingContent) Tree(context.Context, uuid.UUID, content.TreeFilter) ([]content.TreeItem, error) {
	return nil, errStoreDown
}

func (failingContent) SetSchedule(context.Context, uuid.UUID, uuid.UUID, time.Time) (content.Schedule, error) {
	return content.Schedule{}, errStoreDown
}

func (failingContent) GetSchedule(context.Context, uuid.UUID, uuid.UUID) (content.Schedule, error) {
	return content.Schedule{}, errStoreDown
}

func (failingContent) CancelSchedule(context.Context, uuid.UUID, uuid.UUID) error {
	return errStoreDown
}

func (failingContent) SendForReview(context.Context, uuid.UUID, uuid.UUID, content.ReviewRequest) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) AnswerReview(context.Context, uuid.UUID, uuid.UUID, content.ReviewAnswer) (content.EditorDocument, error) {
	return content.EditorDocument{}, errStoreDown
}

func (failingContent) OpenReviews(context.Context, uuid.UUID) ([]content.ReviewItem, error) {
	return nil, errStoreDown
}

func (failingContent) RunDueSchedules(context.Context, time.Time, content.ScheduleCheck) (content.ScheduleRun, error) {
	return content.ScheduleRun{}, errStoreDown
}

func (failingContent) SoftDelete(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) SoftDeleteDraft(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Purge(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

func (failingContent) Restore(context.Context, uuid.UUID, uuid.UUID, string) (content.Document, error) {
	return content.Document{}, errStoreDown
}

func (failingContent) Folders(context.Context, uuid.UUID) ([]content.Folder, error) {
	return nil, errStoreDown
}

func (failingContent) CreateFolder(context.Context, uuid.UUID, string, *uuid.UUID) (content.Folder, error) {
	return content.Folder{}, errStoreDown
}

func (failingContent) RenameFolder(context.Context, uuid.UUID, uuid.UUID, string) (content.Folder, error) {
	return content.Folder{}, errStoreDown
}

func (failingContent) DeleteFolder(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

type failingMedia struct{}

func (failingMedia) Create(context.Context, uuid.UUID, media.Asset) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) Get(context.Context, uuid.UUID, uuid.UUID) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) GetAny(context.Context, uuid.UUID, uuid.UUID) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) LiveKey(context.Context, string) (bool, error) { return false, errStoreDown }

func (failingMedia) List(context.Context, uuid.UUID, media.ListFilter) (media.Page, error) {
	return media.Page{}, errStoreDown
}

func (failingMedia) Stored(context.Context, uuid.UUID) (int, int64, error) {
	return 0, 0, errStoreDown
}

func (failingMedia) Update(context.Context, uuid.UUID, uuid.UUID, media.Patch) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) SetContent(context.Context, uuid.UUID, uuid.UUID, media.Content) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) SameContent(context.Context, uuid.UUID, string, int64, int) ([]media.Asset, error) {
	return nil, errStoreDown
}

func (failingMedia) SetFacts(context.Context, media.Asset, media.Facts) error { return errStoreDown }

func (failingMedia) ListFolders(context.Context, uuid.UUID) ([]media.Folder, error) {
	return nil, errStoreDown
}

func (failingMedia) CreateFolder(context.Context, uuid.UUID, string) (media.Folder, error) {
	return media.Folder{}, errStoreDown
}

func (failingMedia) RenameFolder(context.Context, uuid.UUID, uuid.UUID, string) (media.Folder, error) {
	return media.Folder{}, errStoreDown
}

func (failingMedia) DeleteFolder(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

func (failingMedia) SoftDelete(context.Context, uuid.UUID, uuid.UUID) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) Restore(context.Context, uuid.UUID, uuid.UUID) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

func (failingMedia) Purge(context.Context, uuid.UUID, uuid.UUID) (media.Asset, error) {
	return media.Asset{}, errStoreDown
}

type failingSettings struct{}

func (failingSettings) EnabledTypes(context.Context, uuid.UUID) ([]string, error) {
	return nil, errStoreDown
}

func (failingSettings) SetEnabledTypes(context.Context, uuid.UUID, []string) error {
	return errStoreDown
}

func (failingSettings) PreviewAddresses(context.Context, uuid.UUID) ([]settings.PreviewAddress, error) {
	return nil, errStoreDown
}

func (failingSettings) SetPreviewAddresses(context.Context, uuid.UUID, []settings.PreviewAddress) error {
	return errStoreDown
}

func (failingSettings) LanguageChoice(context.Context, uuid.UUID) (settings.LanguageChoice, error) {
	return settings.LanguageChoice{}, errStoreDown
}

func (failingSettings) SetLanguageChoice(context.Context, uuid.UUID, settings.LanguageChoice) error {
	return errStoreDown
}

func (failingSettings) Documents(context.Context, uuid.UUID) (settings.Documents, error) {
	return settings.Documents{}, errStoreDown
}

func (failingSettings) SetDocuments(context.Context, uuid.UUID, settings.Documents) error {
	return errStoreDown
}

func (failingSettings) MediaRules(context.Context, uuid.UUID) (settings.MediaRules, error) {
	return settings.MediaRules{}, errStoreDown
}

func (failingSettings) SetMediaRules(context.Context, uuid.UUID, settings.MediaRules) error {
	return errStoreDown
}

func (failingSettings) HomePage(context.Context, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, errStoreDown
}

func (failingSettings) SetHomePage(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

func (failingSettings) ApprovalRequired(context.Context, uuid.UUID) (bool, error) {
	return false, errStoreDown
}

func (failingSettings) TimeZone(context.Context, uuid.UUID) (string, error) { return "", errStoreDown }

func (failingSettings) SetTimeZone(context.Context, uuid.UUID, string) error { return errStoreDown }

func (failingSettings) SetApprovalRequired(context.Context, uuid.UUID, bool) error {
	return errStoreDown
}

type failingUsers struct{}

func (failingUsers) List(context.Context, uuid.UUID) ([]users.User, error) {
	return nil, errStoreDown
}

func (failingUsers) Get(context.Context, uuid.UUID, uuid.UUID) (users.User, error) {
	return users.User{}, errStoreDown
}

func (failingUsers) SetRole(context.Context, uuid.UUID, uuid.UUID, auth.Role) error {
	return errStoreDown
}

func (failingUsers) SetDisabled(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return errStoreDown
}
func (failingUsers) Erase(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

type failingComments struct{}

func (failingComments) List(context.Context, uuid.UUID, uuid.UUID) ([]comments.Comment, error) {
	return nil, errStoreDown
}

func (failingComments) Get(context.Context, uuid.UUID, uuid.UUID) (comments.Comment, error) {
	return comments.Comment{}, errStoreDown
}

func (failingComments) Add(context.Context, uuid.UUID, comments.New) (comments.Comment, error) {
	return comments.Comment{}, errStoreDown
}

func (failingComments) AddTx(context.Context, pgx.Tx, uuid.UUID, comments.New) (comments.Comment, error) {
	return comments.Comment{}, errStoreDown
}

func (failingComments) SetResolved(context.Context, uuid.UUID, uuid.UUID, bool, string) (comments.Comment, error) {
	return comments.Comment{}, errStoreDown
}

func (failingComments) Mentioning(context.Context, uuid.UUID, uuid.UUID, int) ([]comments.Comment, error) {
	return nil, errStoreDown
}

func (failingComments) Edit(context.Context, uuid.UUID, uuid.UUID, comments.Edit) (comments.Comment, error) {
	return comments.Comment{}, errStoreDown
}

func (failingComments) Delete(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

func (failingComments) Waiting(context.Context, uuid.UUID, uuid.UUID) (comments.Waiting, error) {
	return comments.Waiting{}, errStoreDown
}

type failingKeys struct{}

func (failingKeys) VerifyKey(context.Context, string) (auth.Actor, error) {
	return auth.Actor{}, errStoreDown
}

func (failingKeys) VerifyDeliveryKey(context.Context, string) (auth.Actor, error) {
	return auth.Actor{}, errStoreDown
}

func (failingKeys) CreateKey(context.Context, uuid.UUID, users.NewAPIKey) (users.APIKey, string, error) {
	return users.APIKey{}, "", errStoreDown
}

func (failingKeys) ListKeys(context.Context, uuid.UUID) ([]users.APIKey, error) {
	return nil, errStoreDown
}

func (failingKeys) RevokeKey(context.Context, uuid.UUID, uuid.UUID) (users.APIKey, error) {
	return users.APIKey{}, errStoreDown
}

type failingInvitations struct{}

func (failingInvitations) Redeem(context.Context, uuid.UUID, uuid.UUID, string) (auth.Role, error) {
	return auth.RoleNone, errStoreDown
}

func (failingInvitations) HasOpen(context.Context, uuid.UUID) (bool, error) {
	return false, errStoreDown
}

func (failingInvitations) CreateInvitation(context.Context, uuid.UUID, users.NewInvitation) (users.Invitation, error) {
	return users.Invitation{}, errStoreDown
}

func (failingInvitations) ListInvitations(context.Context, uuid.UUID) ([]users.Invitation, error) {
	return nil, errStoreDown
}

func (failingInvitations) RevokeInvitation(context.Context, uuid.UUID, uuid.UUID) (users.Invitation, error) {
	return users.Invitation{}, errStoreDown
}

type failingWebhooks struct{}

func (failingWebhooks) List(context.Context, uuid.UUID) ([]webhooks.Target, error) {
	return nil, errStoreDown
}

func (failingWebhooks) Get(context.Context, uuid.UUID, uuid.UUID) (webhooks.Target, error) {
	return webhooks.Target{}, errStoreDown
}

func (failingWebhooks) Insert(context.Context, webhooks.Target) (webhooks.Target, error) {
	return webhooks.Target{}, errStoreDown
}

func (failingWebhooks) Replace(context.Context, webhooks.Target) (webhooks.Target, error) {
	return webhooks.Target{}, errStoreDown
}
func (failingWebhooks) Delete(context.Context, uuid.UUID, uuid.UUID) error { return errStoreDown }

type failingComponents struct{}

func (failingComponents) List(context.Context, uuid.UUID) ([]schema.Component, error) {
	return nil, errStoreDown
}

func (failingComponents) Change(context.Context, uuid.UUID, func(components.Tx) error) error {
	return errStoreDown
}

// Every route that reads or writes a store, with every store failing: each one
// answers 500 «internal error», the cause is in the log, and the body never
// carries it. Not 200 with an empty list, which an editor would read as "you
// have no documents". The routes that touch no store are named, with why, so
// a new route has to be placed on one side or the other.
func TestEveryStoreFailureIsA500WithoutDetail(t *testing.T) {
	storeFree := map[string]string{
		"GET /api/v1/schema/{type}":  "the code-defined registry, no tenant data",
		"GET /api/v1/video/embed":    "a provider URL, no store",
		"GET /api/v1/video/resolve":  "a provider call, no store",
		"POST /api/v1/preview-token": "signs a token, reads nothing",
		"GET /api/v1/field-types":    "the field-type catalog, no tenant data",
		// NOT store-free in general: with the shipped registry no type is a
		// singleton, so this route answers 404 before it reaches the store. Its
		// store failure is measured with a singleton type in
		// TestSingletonStoreFailureIsA500WithoutDetail.
		"GET /api/v1/singleton/{type}": "no shipped singleton type; covered by its own cell",
	}
	var logBuf bytes.Buffer
	h := NewRouter(Deps{
		Store:          failingContent{},
		Schemas:        schema.Static{R: mustRegistry(t)},
		Media:          media.NewService(failingMedia{}, media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"), media.WithRules(media.ChosenRules{Store: failingSettings{}})),
		Video:          fakeVideo{},
		Settings:       failingSettings{},
		UserAdmin:      failingUsers{},
		Comments:       failingComments{},
		Activity:       failingActivity{},
		Usage:          failingUsage{},
		GettingStarted: failingGuide{},
		Keys:           failingKeys{},
		Invitations:    failingInvitations{},
		Webhooks:       webhooks.NewService(failingWebhooks{}, nil),
		Exports:        &Exports{Jobs: failingExports{}, Files: media.NewMemoryBackend()},
		Lists:          &lists.Service{Store: failingLists{}},
		Tags:           &tags.Service{Store: failingTags{}},
		Components:     &components.Service{Store: failingComponents{}},
		PreviewSecret:  previewSecret,
		Logger:         slog.New(slog.NewTextHandler(&logBuf, nil)),
		Verifier:       fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleAdmin, UserID: admin}},
	})
	// The smallest body each write needs to get past validation to its store.
	bodies := map[string]string{
		"PUT /api/v1/settings":                           `{"enabledTypes":[]}`,
		"PUT /api/v1/users/{id}/role":                    `{"role":"editor"}`,
		"PUT /api/v1/settings/preview":                   `{"previewUrl":""}`,
		"PUT /api/v1/settings/preview-addresses":         `{"addresses":[]}`,
		"PUT /api/v1/settings/home":                      `{"documentId":null}`,
		"PUT /api/v1/settings/locales":                   `{"locales":["en"]}`,
		"PUT /api/v1/settings/languages":                 `{"locales":["en"],"defaultLocale":"en"}`,
		"PUT /api/v1/settings/media":                     `{"maxBytes":1,"allowedTypes":["image/png"]}`,
		"PUT /api/v1/settings/time-zone":                 `{"timeZone":"Europe/Copenhagen"}`,
		"PATCH /api/v1/getting-started":                  `{"source":"new"}`,
		"PUT /api/v1/settings/approval":                  `{"required":true}`,
		"POST /api/v1/documents":                         `{"type":"post","slug":"x","title":"x","body":{}}`,
		"PUT /api/v1/documents/{id}":                     `{"title":"x"}`,
		"PATCH /api/v1/documents/{id}":                   `{"title":"x"}`,
		"POST /api/v1/api-keys":                          `{"name":"x","role":"viewer"}`,
		"POST /api/v1/invitations":                       `{"email":"` + aPerson.Email + `","role":"viewer"}`,
		"POST /api/v1/preview/envelope":                  `{"type":"post","body":{}}`,
		"POST /api/v1/problems":                          `{"type":"post","body":{}}`,
		"POST /api/v1/webhooks":                          `{"name":"x","url":"https://hooks.example.org/x","events":["published"],"bodyMode":"empty"}`,
		"POST /api/v1/lists":                             `{"name":"genres"}`,
		"PATCH /api/v1/lists/{list}":                     `{"label":"Genres"}`,
		"POST /api/v1/lists/{list}/entries":              `{"entries":[{"value":"` + rockValue + `"}]}`,
		"PATCH /api/v1/lists/{list}/entries/{value}":     `{"names":{"da":"` + rockName + `"}}`,
		"POST /api/v1/lists/{list}/entries/{value}/move": `{"position":0}`,
		"POST /api/v1/lists/{list}/import":               "value,da\n" + rockValue + "," + rockName + "\n",
		"POST /api/v1/tags":                              `{"name":"` + pressTag + `"}`,
		"PATCH /api/v1/tags/{tag}":                       `{"label":"` + pressLabel + `"}`,
		"POST /api/v1/asset-folders":                     `{"name":"x"}`,
		"PATCH /api/v1/asset-folders/{id}":               `{"name":"x"}`,
		"POST /api/v1/document-folders":                  `{"name":"x"}`,
		"PATCH /api/v1/document-folders/{id}":            `{"name":"x"}`,
		"PUT /api/v1/documents/{id}/draft":               `{"title":"x"}`,
		"POST /api/v1/documents/{id}/rename":             `{"title":"x"}`,
		"POST /api/v1/documents/{id}/schedule":           `{"publishAt":"2099-01-01T00:00:00Z"}`,

		"POST /api/v1/globals":                                     `{"name":"x","kind":"navigation"}`,
		"PATCH /api/v1/globals/{component}":                        `{"name":"y"}`,
		"PUT /api/v1/globals/{component}/draft":                    `{"body":{}}`,
		"POST /api/v1/components":                                  `{"name":"x","kind":"nestable"}`,
		"PUT /api/v1/components/{id}":                              `{"version":1,"fields":[]}`,
		"PATCH /api/v1/components/{id}":                            `{"name":"y","version":1}`,
		"POST /api/v1/components/{id}/fields":                      `{"name":"x","type":"string"}`,
		"POST /api/v1/components/{id}/fields/{field}/type-preview": `{"name":"x","type":"text"}`,
	}
	checked := 0
	for _, rt := range (&Handlers{}).Routes() {
		if _, free := storeFree[rt.Pattern]; free {
			continue
		}
		method, path, _ := strings.Cut(rt.Pattern, " ")
		path = strings.NewReplacer("{id}", "00000000-0000-0000-0000-000000000001", "{type}", "post",
			"{slug...}", "hello", "{version}", "1", "{commentId}", "00000000-0000-0000-0000-000000000002", "{list}", "genres", "{value}", rockValue, "{tag}", pressTag, "{field}", "x").Replace(path)
		loggedBefore := strings.Count(logBuf.String(), "10.0.0.7")
		var w *httptest.ResponseRecorder
		if isUpload(rt.Pattern) {
			// Upload and replace are multipart; the store fails.
			w = uploadAssetAs(t, h, method, path, "doc.pdf", []byte("%PDF-1.4 hello"))
		} else {
			body := bodies[rt.Pattern]
			if body == "" {
				body = "{}"
			}
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer x")
			if strings.HasSuffix(rt.Pattern, "/import") {
				r.Header.Set("Content-Type", "text/csv")
			}
			w = httptest.NewRecorder()
			h.ServeHTTP(w, r)
		}
		checked++
		want := `{"error":"internal error"}`
		if isUpload(rt.Pattern) {
			want = `{"error":"upload failed"}`
		}
		if got := strings.TrimSpace(w.Body.String()); w.Code != 500 || got != want {
			t.Errorf("%s = %d %s; want 500 %s", rt.Pattern, w.Code, got, want)
		}
		// Per request, not in total: one route logging twice must not hide
		// another that logs nothing.
		if strings.Count(logBuf.String(), "10.0.0.7") == loggedBefore {
			t.Errorf("%s answered 500 without logging the cause", rt.Pattern)
		}
	}
	if checked != 157 {
		t.Fatalf("checked %d store routes, want 157 (163 routes, 6 not walked here)", checked)
	}
}

func isUpload(pattern string) bool {
	return pattern == "POST /api/v1/assets" || pattern == "PUT /api/v1/assets/{id}/content"
}

func uploadAssetAs(t *testing.T, h interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}, method, path, filename string, data []byte,
) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	r := httptest.NewRequest(method, path, &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
