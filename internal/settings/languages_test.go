package settings

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestCheckLocales(t *testing.T) {
	for _, c := range []struct {
		in, want []string
		ok       bool
	}{
		{nil, []string{}, true},
		{[]string{" da ", "en-GB", "da"}, []string{"da", "en-GB"}, true},
		{[]string{"pt-BR", "zh-Hant", "sr-Latn-RS"}, []string{"pt-BR", "zh-Hant", "sr-Latn-RS"}, true},
		{[]string{"da", ""}, nil, false},
		{[]string{"Danish"}, nil, false},
	} {
		got, err := CheckLocales(c.in)
		if (err == nil) != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("CheckLocales(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	var many []string
	for a := 'A'; len(many) <= MaxLocales; a++ {
		for _, region := range []string{"DK", "NO", "SE", "FI"} {
			many = append(many, []string{"da", "en", "de", "fr", "es", "it", "nl", "pl", "pt", "sv", "nb", "fi", "is"}[a-'A']+"-"+region)
		}
	}
	if _, err := CheckLocales(many[:MaxLocales+1]); !errors.Is(err, ErrInvalidLocales) {
		t.Errorf("%d languages = %v, want refused", MaxLocales+1, err)
	}
	if got, err := CheckLocales(many[:MaxLocales]); err != nil || len(got) != MaxLocales {
		t.Errorf("%d languages = %d, %v", MaxLocales, len(got), err)
	}
}

// US-R313: a code that no language has is named in the answer.
func TestAnUnknownLanguageIsNamed(t *testing.T) {
	_, err := CheckLocales([]string{"da", "xx-nope"})
	var unknown *UnknownLocaleError
	if !errors.As(err, &unknown) || unknown.Code != "xx-nope" || err.Error() != "Unknown language code: xx-nope" {
		t.Errorf("err = %v", err)
	}
}

func TestCheckALanguageChoice(t *testing.T) {
	got, err := LanguageChoice{Locales: []string{"en", "da", "en"}, Default: "da"}.Check()
	if want := (LanguageChoice{Locales: []string{"en", "da"}, Default: "da"}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Check = %+v, %v; want %+v", got, err, want)
	}
	for _, c := range []struct {
		in   LanguageChoice
		want error
	}{
		{LanguageChoice{}, ErrNoLocale},
		{LanguageChoice{Locales: []string{"da"}}, ErrDefaultLocale},
		{LanguageChoice{Locales: []string{"da"}, Default: "en"}, ErrDefaultLocale},
		{LanguageChoice{Locales: []string{"Danish"}, Default: "Danish"}, ErrInvalidLocales},
	} {
		if _, err := c.in.Check(); !errors.Is(err, c.want) {
			t.Errorf("Check(%+v) = %v, want %v", c.in, err, c.want)
		}
	}
}

// The default language is the project's own choice; before there was one it was
// the installation's, or the first of the project's when it did not have that.
func TestTheLanguagesOfAProject(t *testing.T) {
	ctx, project := t.Context(), uuid.New()
	s := NewMemoryStore()
	for _, tc := range []struct {
		own  []string
		main string
		want []string
	}{
		{nil, "", []string{"da"}},
		{[]string{"da", "en"}, "", []string{"da", "en"}},
		{[]string{"en", "da", "de"}, "", []string{"da", "en", "de"}},
		{[]string{"en", "de"}, "", []string{"en", "de"}},
		{[]string{"da", "en"}, "en", []string{"en", "da"}},
		{[]string{"en", "de"}, "de", []string{"de", "en"}},
		{[]string{"en", "da"}, "sv", []string{"da", "en"}},
	} {
		own := slices.Clone(tc.own)
		if err := s.SetLanguageChoice(ctx, project, LanguageChoice{Locales: own, Default: tc.main, Fallback: len(own)%2 == 0}); err != nil {
			t.Fatal(err)
		}
		got, err := ProjectLanguages(ctx, s, project, "da")
		if err != nil || !slices.Equal(got.All, tc.want) || got.Default() != tc.want[0] || got.Fallback != (len(own)%2 == 0) {
			t.Errorf("languages of %v, %q = %+v, %v; want %v", tc.own, tc.main, got, err, tc.want)
		}
		// A project that named no language has text in any.
		if got.Has("sv") != (tc.own == nil) || !got.Has(tc.want[0]) {
			t.Errorf("languages of %v: has sv = %v, has %s = %v", tc.own, got.Has("sv"), tc.want[0], got.Has(tc.want[0]))
		}
	}
	down := errors.New("down")
	if _, err := ProjectLanguages(ctx, unreadable{s, down}, project, "da"); !errors.Is(err, down) {
		t.Errorf("languages: %v", err)
	}
}
