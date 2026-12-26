package media

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/30blackbirds/resotone/internal/settings"
)

// Limits on what a person types into a file's details. They are generous for
// real text and stop a script from storing a novel in an alt attribute.
const (
	MaxFilenameLen   = 200
	MaxAltLen        = 1000
	MaxCopyrightLen  = 300
	MaxTags          = 30
	MaxTagLen        = 63
	MaxFolderNameLen = 80
)

// KindFilter is a kind a person can filter the library by. It is wider than
// Asset.Kind (image or file): the filter splits files into documents, video and
// audio by their type, the same kinds an asset field can allow.
type KindFilter string

// The kinds of the library filter.
const (
	FilterImage    KindFilter = "image"
	FilterDocument KindFilter = "document"
	FilterVideo    KindFilter = "video"
	FilterAudio    KindFilter = "audio"
)

// ParseKindFilter reads one or more of the four filter kinds, separated by
// commas. "" is every kind.
func ParseKindFilter(s string) ([]KindFilter, error) {
	if s == "" {
		return nil, nil
	}
	var out []KindFilter
	for _, one := range strings.Split(s, ",") {
		switch k := KindFilter(one); k {
		case FilterImage, FilterDocument, FilterVideo, FilterAudio:
			out = append(out, k)
		default:
			return nil, fmt.Errorf("%w: kind must be image, document, video or audio", ErrInvalid)
		}
	}
	return out, nil
}

// KindOf sorts a stored MIME type into a filter kind.
func KindOf(mime string) KindFilter {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return FilterImage
	case strings.HasPrefix(mime, "video/"):
		return FilterVideo
	case strings.HasPrefix(mime, "audio/"):
		return FilterAudio
	default:
		return FilterDocument
	}
}

// folds are letters with no decomposition that a person still types without
// the mark: searching "oresund" finds "Øresund".
var folds = strings.NewReplacer("ø", "o", "æ", "ae", "ß", "ss", "đ", "d", "ł", "l", "œ", "oe", "ı", "i")

// NormalizeSearch lowercases s and removes accents, so search ignores both:
// "Café" and "cafe" match. Whitespace runs become one space.
func NormalizeSearch(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(folds.Replace(b.String())), " ")
}

// SearchText is what the store searches for an asset: its name, alt text in
// every language and tags, normalized.
func SearchText(a Asset) string {
	words := []string{a.Filename, a.Alt}
	for _, l := range slices.Sorted(maps.Keys(a.AltTexts)) {
		words = append(words, a.AltTexts[l])
	}
	return NormalizeSearch(strings.Join(append(words, a.Tags...), " "))
}

// MatchesQuery reports whether every word of the query is in the search text.
// The query must already be normalized.
func MatchesQuery(searchText, query string) bool {
	for _, w := range strings.Fields(query) {
		if !strings.Contains(searchText, w) {
			return false
		}
	}
	return true
}

// CleanName trims a file or folder name and checks it: not empty, at most max
// characters, no control characters, and (for folders) no slash.
func CleanName(s string, maxLen int, what string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", fmt.Errorf("%w: %s is empty", ErrInvalid, what)
	case utf8.RuneCountInString(s) > maxLen:
		return "", fmt.Errorf("%w: %s is longer than %d characters", ErrInvalid, what, maxLen)
	case strings.IndexFunc(s, unicode.IsControl) >= 0:
		return "", fmt.Errorf("%w: %s holds a control character", ErrInvalid, what)
	}
	return s, nil
}

// cleanText trims free text and checks its length. Empty is allowed.
func cleanText(s string, maxLen int, what string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxLen {
		return "", fmt.Errorf("%w: %s is longer than %d characters", ErrInvalid, what, maxLen)
	}
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) >= 0 {
		return "", fmt.Errorf("%w: %s holds a control character", ErrInvalid, what)
	}
	return s, nil
}

// CleanTags trims each tag, drops empty ones and duplicates that differ only
// in case, and checks the count and length. The order is kept.
func CleanTags(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		t, err := cleanText(raw, maxTagInput, "a tag")
		if err != nil {
			return nil, err
		}
		t = TagName(t)
		if len(t) > MaxTagLen {
			return nil, fmt.Errorf("%w: a tag is at most %d characters", ErrInvalid, MaxTagLen)
		}
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) > MaxTags {
		return nil, fmt.Errorf("%w: a file has at most %d tags", ErrInvalid, MaxTags)
	}
	return out, nil
}

// maxTagInput bounds the text a tag is made from, before TagName shortens it.
const maxTagInput = 200

// danishTag spells the Danish letters out as Studio's name suggestion does, so
// "Sø" is one tag, soe, whichever way it was typed. Other accents are dropped.
var danishTag = strings.NewReplacer("æ", "ae", "ø", "oe", "å", "aa")

// TagName turns typed text into the shape the project's shared tags use
// (^[a-z0-9][a-z0-9_-]{0,62}$): lower case, æ/ø/å as ae/oe/aa, other accents dropped, spaces become "-",
// anything else outside [a-z0-9_-] is dropped, as is a leading or doubled "-"
// or "_".
// "Summer 2027" is "summer-2027". Kept in step with content.ValidTagName, so
// joining files to the shared tags later maps nothing.
func TagName(s string) string {
	var b strings.Builder
	var last rune
	for _, r := range strings.Join(strings.Fields(NormalizeSearch(danishTag.Replace(strings.ToLower(s)))), "-") {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-' || r == '_':
			if b.Len() == 0 || last == '-' || last == '_' {
				continue // no leading or doubled separator
			}
		default:
			continue
		}
		b.WriteRune(r)
		last = r
	}
	return b.String()
}

// CleanPatch validates a patch for the file it changes and returns it with
// every text trimmed. A focus point is refused on anything but an image.
func CleanPatch(a Asset, p Patch) (Patch, error) {
	var err error
	if p.Filename != nil {
		var v string
		if v, err = CleanName(*p.Filename, MaxFilenameLen, "the file name"); err != nil {
			return Patch{}, err
		}
		p.Filename = &v
	}
	if p.Alt != nil {
		var v string
		if v, err = cleanText(*p.Alt, MaxAltLen, "the alt text"); err != nil {
			return Patch{}, err
		}
		p.Alt = &v
	}
	if p.AltTexts, err = cleanAltTexts(a, p.AltTexts); err != nil {
		return Patch{}, err
	}
	if p.Decorative != nil && *p.Decorative && a.Kind != KindImage {
		return Patch{}, fmt.Errorf("%w: only an image can be decorative", ErrInvalid)
	}
	if p.Copyright != nil {
		var v string
		if v, err = cleanText(*p.Copyright, MaxCopyrightLen, "the copyright"); err != nil {
			return Patch{}, err
		}
		p.Copyright = &v
	}
	if p.Tags != nil {
		var v []string
		if v, err = CleanTags(*p.Tags); err != nil {
			return Patch{}, err
		}
		p.Tags = &v
	}
	if p.FocusSet && p.Focus != nil {
		if a.Kind != KindImage {
			return Patch{}, fmt.Errorf("%w: only an image has a focus point", ErrInvalid)
		}
		if !p.Focus.Valid() {
			return Patch{}, fmt.Errorf("%w: a focus point is two numbers from 0 to 1", ErrInvalid)
		}
	}
	return p, nil
}

// cleanAltTexts checks the languages and trims the texts of a patch, and that
// the file has no more languages after it than a project can have.
func cleanAltTexts(a Asset, in map[string]string) (map[string]string, error) {
	if in == nil {
		return nil, nil
	}
	out := make(map[string]string, len(in))
	for l, text := range in {
		if !settings.ValidLocale(l) {
			return nil, fmt.Errorf("%w: altTexts is by language, like da or en-GB", ErrInvalid)
		}
		v, err := cleanText(text, MaxAltLen, "the alt text")
		if err != nil {
			return nil, err
		}
		out[l] = v
	}
	if len(mergeTexts(a.AltTexts, out)) > settings.MaxLocales {
		return nil, fmt.Errorf("%w: a file has alt text in at most %d languages", ErrInvalid, settings.MaxLocales)
	}
	return out, nil
}

// mergeTexts is have with the languages of change set, and taken away where
// the change is empty.
func mergeTexts(have, change map[string]string) map[string]string {
	out := make(map[string]string, len(have)+len(change))
	maps.Copy(out, have)
	maps.Copy(out, change)
	maps.DeleteFunc(out, func(_, text string) bool { return text == "" })
	return out
}

// apply returns a with the (clean) patch applied and its search text renewed.
// The stores share it so memory and Postgres cannot disagree on a patch.
func (p Patch) apply(a Asset) Asset {
	if p.Filename != nil {
		a.Filename = *p.Filename
	}
	if p.Alt != nil {
		a.Alt = *p.Alt
	}
	a.AltTexts = mergeTexts(a.AltTexts, p.AltTexts)
	if p.Decorative != nil {
		a.Decorative = *p.Decorative
	}
	if p.Copyright != nil {
		a.Copyright = *p.Copyright
	}
	if p.Tags != nil {
		a.Tags = slices.Clone(*p.Tags)
	}
	if p.FolderSet {
		a.FolderID = p.Folder
	}
	if p.FocusSet {
		a.Focus = p.Focus
	}
	return a
}
