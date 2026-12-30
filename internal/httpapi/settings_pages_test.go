package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
)

const (
	languagesPath = "/api/v1/settings/languages"
	documentsPath = "/api/v1/settings/documents"
	mediaPath     = "/api/v1/settings/media"
)

// put saves settings and checks the answer's status and code.
func (e compEnv) put(t *testing.T, path string, body map[string]any, status int, code string) {
	t.Helper()
	rec := do(t, e.h, http.MethodPut, path, tenantA, body)
	wantStatus(t, rec, status, path)
	if code != "" && decodeMap(t, rec)["code"] != code {
		t.Errorf("%s %v = %s, want code %s", path, body, rec.Body, code)
	}
}

func settingsOf[T any](t *testing.T, e compEnv, path, tenant string) T {
	t.Helper()
	rec := do(t, e.h, http.MethodGet, path, tenant, nil)
	wantStatus(t, rec, http.StatusOK, path)
	return decodeInto[T](t, rec)
}

// US-R313: the languages with their default, one per project, and in the audit
// log.
func TestTheProjectsLanguages(t *testing.T) {
	e := newCompEnv(t)
	read := func(when, tenant string, want settings.LanguageChoice) {
		t.Helper()
		if got := settingsOf[settings.LanguageChoice](t, e, languagesPath, tenant); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
	chosen := func(want bool) {
		t.Helper()
		if got := decodeMap(t, do(t, e.h, http.MethodGet, languagesPath, tenantA, nil))["chosen"]; got != want {
			t.Errorf("chosen = %v, want %v", got, want)
		}
	}
	chosen(false)
	read("never chosen", tenantA, settings.LanguageChoice{Locales: []string{"da"}, Default: "da", Fallback: true})
	e.put(t, languagesPath, map[string]any{"locales": []string{"en", "de", "da"}, "defaultLocale": "de", "fallback": false}, http.StatusOK, "")
	chosen(true)
	read("chosen, the default first", tenantA, settings.LanguageChoice{Locales: []string{"de", "en", "da"}, Default: "de"})
	read("another project", tenantB, settings.LanguageChoice{Locales: []string{"da"}, Default: "da", Fallback: true})
	if !strings.Contains(e.logs.String(), "project.languages_changed") {
		t.Error("the change is not in the audit log")
	}

	e.put(t, languagesPath, map[string]any{"locales": []string{}, "defaultLocale": ""}, http.StatusUnprocessableEntity, "no_locale")
	e.put(t, languagesPath, map[string]any{"locales": []string{"da"}, "defaultLocale": "en"}, http.StatusUnprocessableEntity, "invalid_default_locale")
	e.put(t, languagesPath, map[string]any{"locales": []string{"Danish"}, "defaultLocale": "Danish"}, http.StatusUnprocessableEntity, "invalid_locales")
	rec := do(t, e.h, http.MethodPut, languagesPath, tenantA, map[string]any{"locales": []string{"da", "xx-nope"}, "defaultLocale": "da"})
	if got := decodeMap(t, rec); got["code"] != "unknown_locale" || got["locale"] != "xx-nope" || got["error"] != "Unknown language code: xx-nope" {
		t.Errorf("an unknown code = %d %v", rec.Code, got)
	}
	read("after what was refused", tenantA, settings.LanguageChoice{Locales: []string{"de", "en", "da"}, Default: "de"})

	// The list alone keeps the rest, and a default that is still in it.
	const listPath = "/api/v1/settings/locales"
	e.put(t, listPath, map[string]any{"locales": []string{"en", "de"}}, http.StatusOK, "")
	read("the list alone", tenantA, settings.LanguageChoice{Locales: []string{"de", "en"}, Default: "de"})
	e.put(t, listPath, map[string]any{"locales": []string{"en", "sv"}}, http.StatusOK, "")
	read("without the default", tenantA, settings.LanguageChoice{Locales: []string{"en", "sv"}, Default: "en"})
	e.put(t, listPath, map[string]any{"locales": []string{"xx-nope"}}, http.StatusBadRequest, "unknown_locale")
}

// US-R313: a translated field that must be filled in must be so in the default
// language the project chose.
func TestARequiredTranslationIsInTheDefaultLanguage(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType, map[string]any{"name": "heading", "type": "string", "i18n": true, "required": true})
	d := e.createDoc(t, "Gig", "sv-only", map[string]any{"heading": map[string]any{"sv": testfake.Tour(0).Name}})
	for main, fine := range map[string]bool{"da": false, "sv": true} {
		e.put(t, languagesPath, map[string]any{"locales": []string{"da", "sv"}, "defaultLocale": main}, http.StatusOK, "")
		if got := len(e.problems(t, d.ID)) == 0; got != fine {
			t.Errorf("default %s: a heading in sv only is fine = %v", main, got)
		}
	}
}

// US-R310: the type a new document gets when none is named.
func TestTheDefaultContentType(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType)
	e.createComp(t, "Quote", schema.KindNestable)
	create := func(when, want string) {
		t.Helper()
		rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"title": testfake.Album(0).Title})
		if want == "" {
			if rec.Code < 400 {
				t.Errorf("%s: a document without a type = %d", when, rec.Code)
			}
			return
		}
		wantStatus(t, rec, http.StatusCreated, when)
		if got := decodeInto[content.Document](t, rec).Type; got != want {
			t.Errorf("%s: type = %q, want %q", when, got, want)
		}
	}
	create("none chosen", "")
	e.put(t, documentsPath, map[string]any{"defaultType": "Gig"}, http.StatusOK, "")
	create("chosen", "Gig")
	if !strings.Contains(e.logs.String(), "project.updated") {
		t.Error("the change is not in the audit log")
	}
	for _, bad := range []string{"Quote", "Nothing"} {
		e.put(t, documentsPath, map[string]any{"defaultType": bad}, http.StatusUnprocessableEntity, "invalid_default_type")
	}
	if got := settingsOf[settings.Documents](t, e, documentsPath, tenantB); got != (settings.Documents{}) {
		t.Errorf("another project = %+v", got)
	}

	// One that documents can no longer be made of counts as none.
	e.createComp(t, "Release", schema.KindContentType)
	e.put(t, "/api/v1/settings", map[string]any{"enabledTypes": []string{"Release"}}, http.StatusOK, "")
	if got := settingsOf[settings.Documents](t, e, documentsPath, tenantA); got.DefaultType != "" {
		t.Errorf("a type that is off = %+v", got)
	}
	create("off", "")
	e.put(t, "/api/v1/settings", map[string]any{"enabledTypes": []string{}}, http.StatusOK, "")
}

// US-R310: letters such as æ are for the projects that asked for them. A slug
// that has them keeps them when they are no longer allowed.
func TestSpecialCharactersInSlugs(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType)
	create := func(slug string, want int) content.Document {
		t.Helper()
		rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "Gig", "title": slug, "slug": slug})
		wantStatus(t, rec, want, "create "+slug)
		return decodeInto[content.Document](t, rec)
	}
	draft := func(d content.Document, slug string, want int) {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPut, "/api/v1/documents/"+d.ID.String()+"/draft", tenantA, map[string]any{"slug": slug}), want, "draft "+slug)
	}
	create("smørrebrød", http.StatusBadRequest)
	plain := create("snake_case-1", http.StatusCreated)
	draft(plain, "smørrebrød", http.StatusBadRequest)

	e.put(t, documentsPath, map[string]any{"specialSlugs": true}, http.StatusOK, "")
	special := create("smørrebrød", http.StatusCreated)
	draft(plain, "crème-brûlée", http.StatusOK)
	for _, never := range []string{"to ord", "a.b", "a?b", "a%b", "STORT", `a\b`} {
		create(never, http.StatusBadRequest)
	}

	e.put(t, documentsPath, map[string]any{"specialSlugs": false}, http.StatusOK, "")
	draft(special, "smørrebrød", http.StatusOK)
	draft(special, "rugbrød", http.StatusBadRequest)
	id := "/api/v1/documents/" + special.ID.String()
	wantStatus(t, do(t, e.h, http.MethodDelete, id, tenantA, nil), http.StatusOK, "bin")
	wantStatus(t, do(t, e.h, http.MethodPost, id+"/restore", tenantA, map[string]any{"slug": "rugbrød"}), http.StatusBadRequest, "restore with another special slug")
	wantStatus(t, do(t, e.h, http.MethodPost, id+"/restore", tenantA, nil), http.StatusOK, "restore with its own")
}

// US-R314: the rules for files are the project's own, within what the
// installation allows, and hold for the next upload.
func TestTheProjectsMediaRules(t *testing.T) {
	conf := settings.NewMemoryStore()
	e := newCompEnv(t, media.WithRules(media.ChosenRules{Store: conf}), media.WithMaxBytes(30<<20))
	e.conf = conf
	h := NewRouter(Deps{Store: e.docs, Schemas: e.regs, Media: e.media, Settings: conf, Logger: nil})
	e.h = h
	all := media.AllowedTypes()
	limit := media.Rules{MaxBytes: 30 << 20, AllowedTypes: all}
	read := func(when, tenant string, want media.Rules) {
		t.Helper()
		if got := settingsOf[mediaRules](t, e, mediaPath, tenant); !reflect.DeepEqual(got, mediaRules{Rules: want, Limit: limit}) {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
	read("never chosen", tenantA, media.Rules{MaxBytes: media.MaxBytesUnchosen, AllowedTypes: all})
	e.put(t, mediaPath, map[string]any{"maxBytes": 100, "allowedTypes": []string{"image/png", "application/pdf"}, "requireAlt": true}, http.StatusOK, "")
	read("chosen", tenantA, media.Rules{MaxBytes: 100, AllowedTypes: []string{"application/pdf", "image/png"}, RequireAlt: true})
	read("another project", tenantB, media.Rules{MaxBytes: media.MaxBytesUnchosen, AllowedTypes: all})
	for _, bad := range []map[string]any{
		{"maxBytes": 30<<20 + 1, "allowedTypes": []string{"image/png"}},
		{"maxBytes": 0, "allowedTypes": []string{"image/png"}},
		{"maxBytes": 1, "allowedTypes": []string{}},
		{"maxBytes": 1, "allowedTypes": []string{"image/svg+xml"}},
	} {
		e.put(t, mediaPath, bad, http.StatusUnprocessableEntity, "invalid_media_rules")
	}

	pdf := func(n int) []byte { return append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{' '}, n-9)...) }
	if rec := uploadAsset(t, h, tenantA, "rider.pdf", "application/pdf", pdf(100)); rec.Code != http.StatusCreated {
		t.Errorf("a file of the largest size = %d %s", rec.Code, rec.Body)
	}
	if rec := uploadAsset(t, h, tenantA, "rider.pdf", "application/pdf", pdf(101)); rec.Code != http.StatusRequestEntityTooLarge || decodeMap(t, rec)["maxBytes"] != float64(100) {
		t.Errorf("a larger file = %d %s", rec.Code, rec.Body)
	}
	if rec := uploadAsset(t, h, tenantB, "rider.pdf", "application/pdf", pdf(101)); rec.Code != http.StatusCreated {
		t.Errorf("the same file in another project = %d %s", rec.Code, rec.Body)
	}
}

// US-R321: everybody in the project reads the pages Project, Preview, Languages
// and Media, and only a Developer or an Admin changes them. What is read holds
// no key.
func TestWhoReadsAndChangesTheSettings(t *testing.T) {
	e := newCompEnv(t)
	const secret = "canary-preview-secret-0123456789"
	call := func(role auth.Role, method, path, body string) *httptest.ResponseRecorder {
		h := NewRouter(Deps{
			Store: e.docs, Schemas: e.regs, Media: e.media, Settings: e.conf, PreviewSecret: secret,
			Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: role, UserID: uuid.New()}},
		})
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call(auth.RoleDeveloper, "PUT", "/api/v1/settings/preview-addresses", `{"addresses":[{"name":"Site","url":"https://site.example/preview?token={token}"}]}`); w.Code != http.StatusOK {
		t.Fatalf("set-up = %d %s", w.Code, w.Body)
	}
	writes := map[string]string{
		"/api/v1/settings":                   `{"enabledTypes":[]}`,
		documentsPath:                        `{"specialSlugs":true}`,
		languagesPath:                        `{"locales":["da"],"defaultLocale":"da"}`,
		mediaPath:                            `{"maxBytes":100,"allowedTypes":["image/png"]}`,
		"/api/v1/settings/home":              `{"documentId":null}`,
		"/api/v1/settings/time-zone":         `{"timeZone":"Europe/Copenhagen"}`,
		"/api/v1/settings/preview-addresses": `{"addresses":[]}`,
		"/api/v1/settings/approval":          `{"required":true}`,
	}
	for _, role := range []auth.Role{auth.RoleViewer, auth.RoleReviewer, auth.RoleEditor, auth.RolePublisher} {
		for path, body := range writes {
			if w := call(role, "GET", path, ""); w.Code != http.StatusOK || strings.Contains(w.Body.String(), secret) {
				t.Errorf("%v reads %s = %d %s", role, path, w.Code, w.Body)
			}
			if w := call(role, "PUT", path, body); w.Code != http.StatusForbidden {
				t.Errorf("%v changes %s = %d", role, path, w.Code)
			}
		}
		// The list of pages and types that Project shows beside them.
		for _, path := range []string{"/api/v1/schema", "/api/v1/documents/tree"} {
			if w := call(role, "GET", path, ""); w.Code != http.StatusOK {
				t.Errorf("%v reads %s = %d %s", role, path, w.Code, w.Body)
			}
		}
		for _, path := range []string{"/api/v1/webhooks", "/api/v1/api-keys", "/api/v1/users", "/api/v1/invitations", "/api/v1/exports"} {
			if w := call(role, "GET", path, ""); w.Code != http.StatusForbidden {
				t.Errorf("%v reads %s = %d", role, path, w.Code)
			}
		}
	}
	for path, body := range writes {
		want := http.StatusOK
		if path == "/api/v1/settings/approval" {
			want = http.StatusForbidden // an Admin's
		}
		if w := call(auth.RoleDeveloper, "PUT", path, body); w.Code != want {
			t.Errorf("a Developer changes %s = %d %s, want %d", path, w.Code, w.Body, want)
		}
	}
}
