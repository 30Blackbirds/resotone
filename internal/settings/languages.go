package settings

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/text/language"
)

// languageTag is the form of a language tag (BCP 47), like "da" or "pt-BR".
var languageTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)

// ValidLocale reports whether s has the form of a language tag.
func ValidLocale(s string) bool { return languageTag.MatchString(s) }

// MaxLocales is more languages than a site is written in.
const MaxLocales = 50

var (
	// ErrInvalidLocales is returned by CheckLocales.
	ErrInvalidLocales = fmt.Errorf("locales must be at most %d language tags like da or en-GB", MaxLocales)
	// ErrNoLocale is a project left without a language.
	ErrNoLocale = errors.New("choose at least one language")
	// ErrDefaultLocale is a default language the project does not have.
	ErrDefaultLocale = errors.New("the default language must be one of the project's languages")
)

// UnknownLocaleError is a code that is a language tag in form only.
type UnknownLocaleError struct{ Code string }

func (e *UnknownLocaleError) Error() string { return "Unknown language code: " + e.Code }

// CheckLocales trims a project's languages and leaves out repeats.
func CheckLocales(in []string) ([]string, error) {
	out := []string{}
	for _, l := range in {
		l = strings.TrimSpace(l)
		if !ValidLocale(l) {
			return nil, ErrInvalidLocales
		}
		if _, err := language.Parse(l); err != nil {
			return nil, &UnknownLocaleError{Code: l}
		}
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	if len(out) > MaxLocales {
		return nil, ErrInvalidLocales
	}
	return out, nil
}

// LanguageChoice is what a project itself says about its languages (US-R313).
type LanguageChoice struct {
	Locales []string `json:"locales"`
	// Default is the language the others fall back to, "" when not chosen.
	Default string `json:"defaultLocale"`
	// Fallback gives the default language where a translation is missing.
	Fallback bool `json:"fallback"`
}

// Check returns c as it is stored: at least one known language, the default
// one of them.
func (c LanguageChoice) Check() (LanguageChoice, error) {
	var err error
	if c.Locales, err = CheckLocales(c.Locales); err != nil {
		return c, err
	}
	if len(c.Locales) == 0 {
		return c, ErrNoLocale
	}
	if !slices.Contains(c.Locales, c.Default) {
		return c, ErrDefaultLocale
	}
	return c, nil
}

// Languages are a project's languages as everything reads them.
type Languages struct {
	// All is never empty; the default language is the first.
	All []string
	// Fallback gives the default language where a translation is missing.
	Fallback bool
	// Chosen says that the project named its languages. Text in any other is
	// kept, and neither shown nor delivered. A project that named none has text
	// in whatever language it was written in.
	Chosen bool
}

// Default is the language the others fall back to.
func (l Languages) Default() string { return l.All[0] }

// Has reports whether text in locale may be shown and delivered.
func (l Languages) Has(locale string) bool { return !l.Chosen || slices.Contains(l.All, locale) }

// Only is a project written in one language that has not said so.
func Only(locale string) Languages { return Languages{All: []string{locale}, Fallback: true} }

// ProjectLanguages are a project's languages. The default is the one it chose;
// without a choice the installation's, unless the project has languages of its
// own without it, and then the first of them.
func ProjectLanguages(ctx context.Context, s Store, project uuid.UUID, installation string) (Languages, error) {
	own, err := s.LanguageChoice(ctx, project)
	if err != nil {
		return Languages{}, err
	}
	if len(own.Locales) == 0 {
		out := Only(installation)
		out.Fallback = own.Fallback
		return out, nil
	}
	main := own.Default
	if !slices.Contains(own.Locales, main) {
		main = installation
	}
	all := slices.Clone(own.Locales)
	if i := slices.Index(all, main); i > 0 {
		all = slices.Insert(slices.Delete(all, i, i+1), 0, main)
	}
	return Languages{All: all, Fallback: own.Fallback, Chosen: true}, nil
}
