package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/query"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// US-R313: which text a site gets. The project had "sv" once.
func TestPickALanguage(t *testing.T) {
	of := func(fallback bool) settings.Languages {
		return settings.Languages{All: []string{"en", "da"}, Fallback: fallback, Chosen: true}
	}
	all := map[string]any{"da": "Hav", "en": "Sea", "sv": "Hav (sv)"}
	for name, tt := range map[string]struct {
		want     string
		of       settings.Languages
		texts    map[string]any
		value    any
		fellBack bool
	}{
		"asked for":                        {"da", of(true), all, "Hav", false},
		"none asked for":                   {"", of(true), all, "Sea", false},
		"missing":                          {"da", of(true), map[string]any{"en": "Sea"}, "Sea", true},
		"missing, no fallback":             {"da", of(false), map[string]any{"en": "Sea"}, nil, false},
		"a removed language":               {"sv", of(true), all, "Sea", true},
		"a removed language, no fallback":  {"sv", of(false), all, nil, false},
		"only in a removed language":       {"da", of(true), map[string]any{"sv": "Hav (sv)"}, nil, true},
		"neither asked for nor default":    {"en", of(true), map[string]any{"da": "Hav", "sv": "x"}, "Hav", true},
		"a project that named no language": {"en", settings.Only("da"), map[string]any{"sv": "x", "de": "Meer"}, "Meer", true},
	} {
		if v, fell := In(tt.want, tt.of).pick(tt.texts); v != tt.value || fell != tt.fellBack {
			t.Errorf("%s: %v, %v; want %v, %v", name, v, fell, tt.value, tt.fellBack)
		}
	}
}

// A filter and a sort read the text a site is given.
func TestALanguageInAQuery(t *testing.T) {
	of := settings.Languages{All: []string{"en", "da"}, Fallback: true, Chosen: true}
	strict := of
	strict.Fallback = false
	for want, l := range map[query.Locale]Language{
		{Want: "da", Default: "en"}: In("da", of),
		{Want: "", Default: "en"}:   In("sv", of),
		{Want: "da", Default: "da"}: In("da", strict),
		{Want: "", Default: ""}:     In("sv", strict),
	} {
		if got := l.query(); got != want {
			t.Errorf("query = %+v, want %+v", got, want)
		}
	}
}

// US-R313: taking a language away hides its text on the site; the text is kept
// and is there again when the language is.
func TestARemovedLanguageIsNotDelivered(t *testing.T) {
	ctx, project := context.Background(), uuid.New()
	docs := content.NewMemoryStore()
	of := settings.Languages{All: []string{"da", "en"}, Fallback: true, Chosen: true}
	h := NewRouter(Deps{
		Store: docs, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true,
		Languages: func(context.Context, uuid.UUID) (settings.Languages, error) { return of, nil },
	})
	d, err := docs.Create(ctx, project, content.CreateInput{Type: "lesson", Slug: "sea", Title: "Sea", Body: json.RawMessage(`{"summary":{"da":"Hav","en":"Sea"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Publish(ctx, project, d.ID); err != nil {
		t.Fatal(err)
	}
	summary := func(when string, want any) {
		t.Helper()
		rec := get(h, "/delivery/v1/lesson/sea?locale=en", "", project.String())
		var env Envelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || rec.Code != http.StatusOK || env.Data["summary"] != want {
			t.Errorf("%s: %d %s, want %v", when, rec.Code, rec.Body, want)
		}
	}
	summary("both", "Sea")
	of.All = []string{"da"}
	summary("en taken away", "Hav")
	of.Fallback = false
	summary("and no fallback", nil)
	of.All = []string{"da", "en"}
	summary("en again", "Sea")
}

// Without the project's languages nothing is delivered: the answer could hold
// text in a language that was taken away.
func TestNothingIsDeliveredWithoutTheLanguages(t *testing.T) {
	const secret = "preview-secret"
	ctx, project := context.Background(), uuid.New()
	docs := content.NewMemoryStore()
	d, err := docs.Create(ctx, project, content.CreateInput{Type: "lesson", Slug: "sea", Title: "Sea", Body: json.RawMessage(`{"summary":{"sv":"Hav"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Publish(ctx, project, d.ID); err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{
		Store: docs, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true, PreviewSecret: secret,
		Languages: func(context.Context, uuid.UUID) (settings.Languages, error) { return settings.Languages{}, errDB },
	})
	token := preview.Sign([]byte(secret), preview.Claims{Tenant: project.String(), Type: "lesson", Slug: "sea", Exp: time.Now().Add(time.Minute).Unix()})
	for _, path := range []string{"/delivery/v1/schema", "/delivery/v1/lesson", "/delivery/v1/lesson/sea", "/delivery/v1/preview/lesson/sea?token=" + token} {
		rec := get(h, path, "", project.String())
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "Hav") {
			t.Errorf("%s: %d %s, want 500 without the text", path, rec.Code, rec.Body)
		}
	}
}

// A file's own text is read in the default language when the one asked for was
// taken away.
func TestTheLanguageOfAFile(t *testing.T) {
	of := settings.Languages{All: []string{"en", "da"}, Fallback: true, Chosen: true}
	for want, l := range map[string]Language{"da": In("da", of), "en": In("sv", of)} {
		if got := l.file(); got != want {
			t.Errorf("%+v: %q, want %q", l, got, want)
		}
	}
}
