package delivery

import (
	"github.com/30blackbirds/resotone/internal/query"
	"github.com/30blackbirds/resotone/internal/settings"
)

// Language is how one request reads translated text: the language it asks for,
// among the project's.
type Language struct {
	Want string
	Of   settings.Languages
}

// In is a request for locale in a project written in of; "" asks for its
// default language.
func In(locale string, of settings.Languages) Language {
	if locale == "" && len(of.All) > 0 {
		locale = of.Default()
	}
	return Language{Want: locale, Of: of}
}

// pick is the text of a translated value, and whether it is in another language
// than the one asked for. Text in a language the project does not have is not
// there. Without the default language's text, the alphabetically first one the
// value has is used: the same on every request.
func (l Language) pick(texts map[string]any) (value any, fellBack bool) {
	if v, ok := texts[l.Want]; ok && l.Of.Has(l.Want) {
		return v, false
	}
	if !l.Of.Fallback {
		return nil, false
	}
	if v, ok := texts[l.Of.Default()]; ok {
		return v, true
	}
	first := ""
	for k := range texts {
		if l.Of.Has(k) && (first == "" || k < first) {
			first = k
		}
	}
	return texts[first], true
}

// file is the language a file's own texts are read in.
func (l Language) file() string {
	if l.Of.Has(l.Want) {
		return l.Want
	}
	return l.Of.Default()
}

// query is l for a filter and a sort, which read what a site is given: no
// language, "", where the text asked for is not delivered.
func (l Language) query() query.Locale {
	want, def := l.Want, l.Of.Default()
	if !l.Of.Has(want) {
		want = ""
	}
	if !l.Of.Fallback {
		def = want
	}
	return query.Locale{Want: want, Default: def}
}
