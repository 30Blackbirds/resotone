package installation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/testfake"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadThemeDefaults(t *testing.T) {
	got, warnings := LoadTheme(env(nil))
	if got != DefaultTheme {
		t.Fatalf("theme = %+v, want the default", got)
	}
	if len(warnings) != 0 {
		t.Fatalf("the default theme must pass its own contrast check, got %v", warnings)
	}
}

func TestLoadThemeReplacesAToken(t *testing.T) {
	// US-R384 "Replace gold": the selection changes, the accent keeps its meaning.
	got, warnings := LoadTheme(env(map[string]string{"RESONANS_THEME_SELECTION": " #4FD1C5 "}))
	if got.Selection != "#4fd1c5" {
		t.Fatalf("selection = %q, want the operator's teal, lower case", got.Selection)
	}
	if got.Accent != DefaultTheme.Accent {
		t.Fatalf("accent = %q, a token that is not set must keep its default", got.Accent)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestLoadThemeInvalidTokenFallsBack(t *testing.T) {
	got, warnings := LoadTheme(env(map[string]string{"RESONANS_THEME_ACCENT": "red", "RESONANS_THEME_INK": "#12"}))
	if got.Accent != DefaultTheme.Accent || got.Ink != DefaultTheme.Ink {
		t.Fatalf("theme = %+v, an invalid color must fall back to the default", got)
	}
	if len(warnings) != 2 || !strings.Contains(warnings[0]+warnings[1], "RESONANS_THEME_ACCENT") {
		t.Fatalf("warnings = %v, want one per invalid setting, naming it", warnings)
	}
}

func TestLoadThemeShortHexIsAColor(t *testing.T) {
	got, _ := LoadTheme(env(map[string]string{"RESONANS_THEME_SUCCESS": "#0A0"}))
	if got.Success != "#0a0" {
		t.Fatalf("success = %q", got.Success)
	}
}

func TestLoadThemeWarnsAboutContrast(t *testing.T) {
	// A pale ink is kept (the operator chose it) but reported.
	got, warnings := LoadTheme(env(map[string]string{"RESONANS_THEME_INK": "#dddddd"}))
	if got.Ink != "#dddddd" {
		t.Fatalf("ink = %q, a valid color is kept even when it reads badly", got.Ink)
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "ink text on white") || !strings.Contains(joined, "below 4.5:1") {
		t.Fatalf("warnings = %v, want the failing pair named", warnings)
	}
}

func TestContrastRatio(t *testing.T) {
	cases := []struct {
		a, b string
		want float64
	}{
		{"#000000", "#ffffff", 21},
		{"#fff", "#fff", 1},
		{"#ffffff", "#000", 21},
		{"nonsense", "#ffffff", 21}, // not a color counts as black
		{"#zzzzzz", "#ffffff", 21},
	}
	for _, c := range cases {
		if got := ContrastRatio(c.a, c.b); got < c.want-0.01 || got > c.want+0.01 {
			t.Errorf("ContrastRatio(%s, %s) = %.2f, want %.2f", c.a, c.b, got, c.want)
		}
	}
}

func TestLoadLinksFromAGitHubSource(t *testing.T) {
	got, warnings := LoadLinks(env(nil), "https://github.com/example/resotone/")
	want := Links{
		Documentation: "https://github.com/example/resotone#readme",
		Changelog:     "https://github.com/example/resotone/blob/main/CHANGELOG.md",
		ReportProblem: "https://github.com/example/resotone/issues/new",
		SourceCode:    "https://github.com/example/resotone",
	}
	if got != want || len(warnings) != 0 {
		t.Fatalf("links = %+v, %v; want %+v", got, warnings, want)
	}
}

func TestLoadLinksElsewhereHasNoDefault(t *testing.T) {
	got, _ := LoadLinks(env(nil), "https://git.example.org/team/resotone")
	if got != (Links{SourceCode: "https://git.example.org/team/resotone"}) {
		t.Fatalf("links = %+v, a source outside GitHub must not guess an address", got)
	}
}

func TestLoadLinksSetOffAndInvalid(t *testing.T) {
	got, warnings := LoadLinks(env(map[string]string{
		"RESONANS_DOCS_URL":      "https://docs.example.org/resotone",
		"RESONANS_CHANGELOG_URL": "off",
		"RESONANS_ISSUES_URL":    "javascript:alert(1)",
	}), "https://github.com/example/resotone")
	if got.Documentation != "https://docs.example.org/resotone" {
		t.Fatalf("documentation = %q", got.Documentation)
	}
	if got.Changelog != "" {
		t.Fatalf("changelog = %q, off must hide it", got.Changelog)
	}
	if got.ReportProblem != "" || len(warnings) != 1 || !strings.Contains(warnings[0], "RESONANS_ISSUES_URL") {
		t.Fatalf("report = %q, warnings = %v; a non-http address must be hidden and reported", got.ReportProblem, warnings)
	}
}

func get(t *testing.T, h http.HandlerFunc, v any) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestInfoServesTheSettingsAndTheServerVersion(t *testing.T) {
	a := &API{Version: "3.10.0", Settings: Settings{
		Name: "Acme CMS", PublicURL: "https://cms.example.test", DefaultLocale: "en",
		SupportAddress: helpPerson.Email, BinRetentionDays: 14, Links: Links{Documentation: "https://docs.example.test"},
		Theme: Theme{Ink: "#000000", Selection: "#4fd1c5", SelectionSoft: "#e6fffa", Accent: "#e94560", Success: "#2f9e44"},
	}}
	var got Info
	rec := get(t, a.Info, &got)
	if got.Version != "3.10.0" || got.Name != "Acme CMS" || got.SupportAddress != helpPerson.Email ||
		got.PublicURL != "https://cms.example.test" || got.DefaultLocale != "en" || got.BinRetentionDays != 14 || got.Theme.Selection != "#4fd1c5" ||
		got.Links.Documentation != "https://docs.example.test" {
		t.Fatalf("info = %+v", got)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.HasPrefix(cc, "private") {
		t.Fatalf("Cache-Control = %q, the signed-in answer must not sit in a shared cache", cc)
	}
}

func TestInfoWithoutSupportAddressOmitsIt(t *testing.T) {
	rec := httptest.NewRecorder()
	(&API{}).Info(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(rec.Body.String(), `"supportAddress":"`) {
		t.Fatalf("body = %s, no address means no key, so Studio hides Contact support", rec.Body)
	}
}

func TestPublicThemeHasDefaultsAndNoMore(t *testing.T) {
	var nilAPI *API
	var got map[string]any
	get(t, nilAPI.PublicTheme, &got)
	if len(got) != 2 || got["name"] != "Resotone" {
		t.Fatalf("public info = %v, want only the name and the theme", got)
	}
	theme, _ := got["theme"].(map[string]any)
	if theme["accent"] != DefaultTheme.Accent {
		t.Fatalf("theme = %v, want the default", theme)
	}
}

// The support mailbox is a fake person from rockfaker (seed 42).
var helpPerson = testfake.Person(1)
