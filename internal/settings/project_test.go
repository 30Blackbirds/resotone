package settings

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

var host = testfake.Organisation(0).Hostname

func TestCheckLocales(t *testing.T) {
	for _, c := range []struct {
		in, want []string
		ok       bool
	}{
		{nil, []string{}, true},
		{[]string{" da ", "en-GB", "da"}, []string{"da", "en-GB"}, true},
		{[]string{"da", ""}, nil, false},
		{[]string{"Danish"}, nil, false},
	} {
		got, err := CheckLocales(c.in)
		if (err == nil) != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("CheckLocales(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	many := make([]string, MaxLocales+1)
	for i := range many {
		many[i] = fmt.Sprintf("en-%02d", i)
	}
	if _, err := CheckLocales(many); !errors.Is(err, ErrInvalidLocales) {
		t.Errorf("%d languages = %v, want refused", len(many), err)
	}
	if got, err := CheckLocales(many[1:]); err != nil || len(got) != MaxLocales {
		t.Errorf("%d languages = %d, %v", MaxLocales, len(got), err)
	}
}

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
		got, err := s.Locales(ctx, tenant)
		if err != nil || strings.Join(got, ",") != strings.Join(locales, ",") {
			t.Errorf("%s: locales = %q, %v; want %q", when, got, err, locales)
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
	must(s.SetLocales(ctx, a, in))
	in[0] = "de"
	want("both set", a, page, "da", "en")
	want("another project", b, uuid.Nil)
	must(s.SetLocales(ctx, b, []string{"sv"}))
	want("after the other wrote", a, page, "da", "en")
	must(s.SetHomePage(ctx, a, uuid.Nil))
	must(s.SetLocales(ctx, a, nil))
	want("cleared", a, uuid.Nil)
	want("the other", b, uuid.Nil, "sv")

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
