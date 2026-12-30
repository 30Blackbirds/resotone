package settings

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

var host = testfake.Organisation(0).Hostname

// US-R043: the site URL a person types becomes the preview URL, and the card
// shows its host (US-R040).
func TestPreviewURLForSite(t *testing.T) {
	full := "https://" + host + sitePreviewPath
	own := "https://" + host + "/draft?t={token}"
	for in, want := range map[string]string{
		"":                              "",
		"  ":                            "",
		host:                            full,
		"https://" + host + "/":         full,
		" https://" + host + " ":        full,
		"https://" + host + "/en/":      "https://" + host + "/en" + sitePreviewPath,
		"http://localhost:4321":         "http://localhost:4321" + sitePreviewPath,
		own:                             own,
		"http://" + host:                "!",
		"https://" + host + "/?a=1":     "!",
		"https://" + host + "/{slug}":   "!",
		"javascript://x":                "!",
		"https://user:pw@" + host + "/": "!",
	} {
		got, err := PreviewURLForSite(in)
		if want == "!" {
			if !errors.Is(err, ErrInvalidPreviewURL) {
				t.Errorf("PreviewURLForSite(%q) = %q, %v; want refused", in, got, err)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("PreviewURLForSite(%q) = %q, %v; want %q", in, got, err, want)
		}
		if d := Domain(got); (d == "") != (want == "") || !strings.Contains(want, d) {
			t.Errorf("Domain(%q) = %q", got, d)
		}
	}
	if d := Domain("not a url"); d != "" {
		t.Errorf("Domain of no url = %q", d)
	}
}

func TestMemoryStoreProjectSettings(t *testing.T) {
	checkProjectSettings(t, NewMemoryStore())
}

// checkProjectSettings is what both stores do.
func checkProjectSettings(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	a, b, page := uuid.New(), uuid.New(), uuid.New()
	want := func(when string, tenant, home uuid.UUID, locales ...string) {
		t.Helper()
		if got, err := s.HomePage(ctx, tenant); err != nil || got != home {
			t.Errorf("%s: home page = %s, %v; want %s", when, got, err, home)
		}
		got, err := s.LanguageChoice(ctx, tenant)
		if err != nil || strings.Join(got.Locales, ",") != strings.Join(locales, ",") || got.Default != "" || !got.Fallback {
			t.Errorf("%s: locales = %+v, %v; want %q", when, got, err, locales)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	want("no row", a, uuid.Nil)
	must(s.SetHomePage(ctx, a, page))
	want("home set", a, page)
	in := []string{"da", "en"}
	must(s.SetLanguageChoice(ctx, a, LanguageChoice{Locales: in, Fallback: true}))
	in[0] = "de"
	want("both set", a, page, "da", "en")
	want("another project", b, uuid.Nil)
	must(s.SetLanguageChoice(ctx, b, LanguageChoice{Locales: []string{"sv"}, Fallback: true}))
	want("after the other wrote", a, page, "da", "en")
	must(s.SetHomePage(ctx, a, uuid.Nil))
	must(s.SetLanguageChoice(ctx, a, LanguageChoice{Locales: nil, Fallback: true}))
	want("cleared", a, uuid.Nil)
	want("the other", b, uuid.Nil, "sv")

	choice := LanguageChoice{Locales: []string{"da", "en"}, Default: "en"}
	must(s.SetLanguageChoice(ctx, a, choice))
	if got, err := s.LanguageChoice(ctx, a); err != nil || !reflect.DeepEqual(got, choice) {
		t.Errorf("languages = %+v, %v; want %+v", got, err, choice)
	}
	must(s.SetLanguageChoice(ctx, a, LanguageChoice{Fallback: true}))

	made := Documents{DefaultType: "page", SpecialSlugs: true}
	must(s.SetDocuments(ctx, a, made))
	files := MediaRules{MaxBytes: 7 << 20, AllowedTypes: []string{"image/png", "image/webp"}, RequireAlt: true}
	must(s.SetMediaRules(ctx, a, files))
	for tenant, want := range map[uuid.UUID]struct {
		Documents
		MediaRules
	}{a: {made, files}, b: {}, uuid.New(): {}} {
		d, err := s.Documents(ctx, tenant)
		if err != nil || d != want.Documents {
			t.Errorf("documents = %+v, %v; want %+v", d, err, want.Documents)
		}
		m, err := s.MediaRules(ctx, tenant)
		if len(m.AllowedTypes) == 0 {
			m.AllowedTypes = nil
		}
		if err != nil || !reflect.DeepEqual(m, want.MediaRules) {
			t.Errorf("media rules = %+v, %v; want %+v", m, err, want.MediaRules)
		}
	}
	want("documents and files change nothing else", b, uuid.Nil, "sv")

	zone := func(when string, tenant uuid.UUID, want string) {
		t.Helper()
		if got, err := s.TimeZone(ctx, tenant); err != nil || got != want {
			t.Errorf("%s: time zone = %q, %v; want %q", when, got, err, want)
		}
	}
	zone("no row", uuid.New(), "")
	zone("never said", a, "")
	must(s.SetTimeZone(ctx, a, "Europe/Copenhagen"))
	zone("set", a, "Europe/Copenhagen")
	zone("another project", b, "")
	want("the time zone changes nothing else", b, uuid.Nil, "sv")
	if loc, err := Zone(ctx, s, a); err != nil || loc.String() != "Europe/Copenhagen" {
		t.Errorf("Zone = %v, %v", loc, err)
	}
	must(s.SetTimeZone(ctx, a, ""))
	if loc, err := Zone(ctx, s, a); err != nil || loc != time.UTC {
		t.Errorf("Zone without one = %v, %v; want UTC", loc, err)
	}

	approval := func(when string, tenant uuid.UUID, want bool) {
		t.Helper()
		if on, err := s.ApprovalRequired(ctx, tenant); err != nil || on != want {
			t.Errorf("%s: approval required = %v, %v; want %v", when, on, err, want)
		}
	}
	approval("no row", uuid.New(), false)
	approval("never said", a, false)
	must(s.SetApprovalRequired(ctx, a, true))
	approval("on", a, true)
	approval("another project", b, false)
	want("approval changes nothing else", b, uuid.Nil, "sv")
	must(s.SetApprovalRequired(ctx, a, false))
	approval("off", a, false)
}
