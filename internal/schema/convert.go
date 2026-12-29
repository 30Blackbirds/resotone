package schema

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Changing a field's type, its Translated setting or whether it takes several
// values changes the values documents hold (US-R219, US-R220, US-R228). This file
// is the one place that says what each value becomes and what of it is lost: the
// report before a change, the change itself and an old version that is restored
// all ask it.

// conversion turns one value of a field into the type of another. A nil value
// is one that does not follow. lost is what goes when a part does; a value that
// does not follow at all is lost whole and need not say so.
type conversion func(c Conversion, to Field, v any) (value any, lost []Part)

// conversions is the whole table: from a type, to a type. A pair that is not in
// it loses everything.
var conversions = map[FieldType]map[FieldType]conversion{
	TypeString: fromText,
	TypeText:   fromText,
	TypeRichText: {
		TypeString: wordsOf,
		TypeText:   wordsOf,
	},
	TypeNumber: {
		TypeString: numberAsText,
		TypeText:   numberAsText,
		TypeEnum:   numberAsChoice,
	},
	TypeDate: {
		TypeString: asItIs,
		TypeText:   asItIs,
	},
	TypeEnum: {
		TypeString: choicesAsText,
		TypeText:   choicesAsText,
		TypeNumber: textAsNumber,
	},
	TypeLink: {
		TypeString: linkAddress,
		TypeText:   linkAddress,
	},
	TypeBlocks: {
		TypeComponent: firstComponent,
	},
	TypeComponent: {
		TypeBlocks: componentInList,
	},
	TypeMediaEmbed: {
		TypeString: embedAddress,
		TypeText:   embedAddress,
		TypeLink:   embedAsLink,
	},
	TypeURL: {
		TypeString:     asItIs,
		TypeText:       asItIs,
		TypeLink:       addressAsLink,
		TypeMediaEmbed: textAsEmbed,
	},
	TypeDateTime: {
		TypeString: asItIs,
		TypeText:   asItIs,
		TypeDate:   asItIs,
	},
}

var fromText = map[FieldType]conversion{
	TypeString:     asItIs,
	TypeText:       asItIs,
	TypeRichText:   textAsParagraphs,
	TypeNumber:     textAsNumber,
	TypeDate:       textAsDay,
	TypeEnum:       textAsChoice,
	TypeLink:       textAsLink,
	TypeMediaEmbed: textAsEmbed,
}

// ConvertsTo lists the types that values of a type can follow to, in the order
// of FieldTypes, its own left out. A change to any other loses every value.
func ConvertsTo(from FieldType) []FieldType {
	out := []FieldType{}
	for _, info := range FieldTypes {
		if _, ok := conversions[from][info.Type]; ok && info.Type != from {
			out = append(out, info.Type)
		}
	}
	return out
}

// ConvertsToAll is ConvertsTo for every type.
func ConvertsToAll() map[FieldType][]FieldType {
	out := make(map[FieldType][]FieldType, len(FieldTypes))
	for _, info := range FieldTypes {
		out[info.Type] = ConvertsTo(info.Type)
	}
	return out
}

// Conversion is what a conversion needs to know about the project.
type Conversion struct {
	// Languages are the project's, the main one first.
	Languages []string
	// Zone is the clock a day gets its time on, and the one a time's day is read
	// on; nil is UTC.
	Zone *time.Location
	// ListHas reports whether the project's list has the value. nil: lists cannot
	// be read, and every value counts as a choice, which publishing checks.
	ListHas func(list, value string) bool
}

// Part is a value, or a piece of one, as a person can be shown it.
type Part struct {
	// Kind says how to read the rest: text, boolean (Text is true or false), file
	// and document (ID), component (Text is its name), items (Count) and
	// formatting, which has nothing more to show.
	Kind   string `json:"kind"`
	Locale string `json:"locale,omitempty"` // a translated value's language
	Text   string `json:"text,omitempty"`
	ID     string `json:"id,omitempty"`
	// Name is a file's or document's; the HTTP layer fills it in.
	Name  string `json:"name,omitempty"`
	Count int    `json:"count,omitempty"`
}

// The kinds of a Part.
const (
	PartText       = "text"
	PartBoolean    = "boolean"
	PartFile       = "file"
	PartDocument   = "document"
	PartComponent  = "component"
	PartItems      = "items"
	PartFormatting = "formatting"
)

// Fit is what a change of a field makes of one value.
type Fit struct {
	Value any // nil: nothing stays
	// Locale is the language that stays when a translated value becomes one.
	Locale string
	// Lost is what goes, and Kept what stays beside it.
	Lost, Kept []Part
}

// translated reports whether a field holds one value per language.
func translated(f Field) bool { return f.I18n && isI18nScalar(f.Type) }

func isText(t FieldType) bool { return t == TypeString || t == TypeText }

// Convert gives a stored value of the field from the form the field to asks for.
// It goes by the value where that is not what from says: a value from before
// an older change. An empty value becomes none, and loses nothing.
func (c Conversion) Convert(from, to Field, v any) Fit {
	if (&ruleCheck{}).empty(Field{Type: from.Type, I18n: true}, v) {
		return Fit{}
	}
	langs, perLanguage := v.(map[string]any)
	perLanguage = perLanguage && isI18nScalar(from.Type)
	var fit Fit
	one := func(v any, locale string) any {
		value, lost := c.one(from, to, v)
		for i := range lost {
			lost[i].Locale = locale
		}
		if len(lost) > 0 && value != nil {
			for _, p := range partsOf(to, value) {
				p.Locale = locale
				fit.Kept = append(fit.Kept, p)
			}
		}
		fit.Lost = append(fit.Lost, lost...)
		return value
	}
	switch {
	case perLanguage && translated(to):
		out := map[string]any{}
		for _, locale := range c.filled(from, langs) {
			if value := one(langs[locale], locale); value != nil {
				out[locale] = value
			}
		}
		if len(out) > 0 {
			fit.Value = out
		}
	case perLanguage:
		filled := c.filled(from, langs)
		fit.Locale = filled[0]
		stays := langs[fit.Locale]
		fit.Value = one(stays, fit.Locale)
		others := 0
		for _, locale := range filled[1:] {
			if reflect.DeepEqual(langs[locale], stays) {
				continue // the same words stay
			}
			others++
			for _, p := range partsOf(from, langs[locale]) {
				p.Locale = locale
				fit.Lost = append(fit.Lost, p)
			}
		}
		if others > 0 && fit.Value != nil && len(fit.Kept) == 0 {
			for _, p := range partsOf(to, fit.Value) {
				p.Locale = fit.Locale
				fit.Kept = append(fit.Kept, p)
			}
		}
	default:
		if fit.Value = one(v, ""); fit.Value != nil && translated(to) {
			fit.Value = map[string]any{c.Main(): fit.Value}
		}
	}
	return fit
}

// Main is the project's main language.
func (c Conversion) Main() string {
	if len(c.Languages) == 0 {
		return "en"
	}
	return c.Languages[0]
}

// filled lists the languages a translated value has something in: the project's
// in their order, then those it no longer has.
func (c Conversion) filled(f Field, langs map[string]any) []string {
	order := slices.Clone(c.Languages)
	for _, locale := range sortedKeys(langs) {
		if !slices.Contains(order, locale) {
			order = append(order, locale)
		}
	}
	return slices.DeleteFunc(order, func(locale string) bool {
		return (&ruleCheck{}).empty(Field{Type: f.Type}, langs[locale])
	})
}

// one converts a value of one language.
func (c Conversion) one(from, to Field, v any) (any, []Part) {
	value, lost := v, []Part(nil)
	if from.Type != to.Type {
		convert, ok := conversions[from.Type][to.Type]
		if !ok {
			return nil, partsOf(from, v)
		}
		if value, lost = convert(c, to, v); value == nil {
			return nil, partsOf(from, v)
		}
	}
	shaped, more := c.shape(from, to, value)
	return shaped, append(lost, more...)
}

// shape is the second half of the table: the settings that change how a value of
// the type is stored.
func (c Conversion) shape(from, to Field, v any) (any, []Part) {
	switch to.Type {
	case TypeAsset, TypeEnum, TypeReference:
		return several(to, v)
	case TypeDate:
		return c.withTime(to, v)
	case TypeArray:
		if from.Type == TypeArray && from.Items != to.Items {
			return nil, partsOf(from, v)
		}
	}
	return v, nil
}

// several: one value becomes a list of one; of a list the first stays.
func several(to Field, v any) (any, []Part) {
	list, isList := v.([]any)
	if isList == to.Multiple {
		return v, nil
	}
	if to.Multiple {
		return []any{v}, nil
	}
	list = slices.DeleteFunc(slices.Clone(list), func(el any) bool { return el == nil || el == "" })
	if len(list) == 0 {
		return nil, nil
	}
	var lost []Part
	for _, el := range list[1:] {
		lost = append(lost, partsOf(to, el)...)
	}
	return list[0], lost
}

// withTime: a day gets 00:00, and of a date with a time the day stays.
func (c Conversion) withTime(to Field, v any) (any, []Part) {
	zone := c.Zone
	if zone == nil {
		zone = time.UTC
	}
	s, _ := v.(string)
	if at, err := time.Parse(time.RFC3339, s); err == nil {
		if to.IncludeTime {
			return v, nil
		}
		at = at.In(zone)
		return at.Format(time.DateOnly), []Part{{Kind: PartText, Text: at.Format("15:04")}}
	}
	day, err := time.Parse(time.DateOnly, s)
	switch {
	case err != nil:
		return nil, partsOf(to, v)
	case !to.IncludeTime:
		return v, nil
	}
	return startOfDay(day, zone).UTC().Format(time.RFC3339), nil
}

// startOfDay is 00:00 of a day in a time zone, or the first time there is after
// it where the clock is put forward at midnight.
func startOfDay(day time.Time, zone *time.Location) time.Time {
	y, m, d := day.Date()
	at := time.Date(y, m, d, 0, 0, 0, 0, zone)
	if at.Day() != d {
		at = at.Add(time.Hour)
	}
	return at
}

func asItIs(_ Conversion, _ Field, v any) (any, []Part) {
	s, ok := v.(string)
	if !ok {
		return nil, nil
	}
	return s, nil
}

func textAsParagraphs(_ Conversion, _ Field, v any) (any, []Part) {
	s, ok := v.(string)
	if !ok {
		return nil, nil
	}
	return paragraphs(s), nil
}

// plainNumber is a number written so that writing it again gives the same
// text. A leading zero belongs to a phone number or a code, and would be lost.
var plainNumber = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)

func textAsNumber(_ Conversion, _ Field, v any) (any, []Part) {
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if !plainNumber.MatchString(s) {
		return nil, nil
	}
	n, err := strconv.ParseFloat(s, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if err != nil || numberText(n) != s {
		return nil, nil // more digits than a number keeps
	}
	return n, nil
}

func numberText(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func numberAsText(_ Conversion, _ Field, v any) (any, []Part) {
	n, ok := v.(float64)
	if !ok {
		return nil, nil
	}
	return numberText(n), nil
}

func numberAsChoice(c Conversion, to Field, v any) (any, []Part) {
	s, _ := numberAsText(c, to, v)
	return textAsChoice(c, to, s)
}

func textAsDay(_ Conversion, _ Field, v any) (any, []Part) {
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return nil, nil
	}
	return s, nil
}

func textAsChoice(c Conversion, to Field, v any) (any, []Part) {
	s, ok := v.(string)
	s = strings.TrimSpace(s)
	switch {
	case !ok:
		return nil, nil
	case to.List == "" && slices.Contains(to.Options, s):
	case to.List != "" && (c.ListHas == nil || c.ListHas(to.List, s)):
	default:
		return nil, nil
	}
	return s, nil
}

func choicesAsText(_ Conversion, _ Field, v any) (any, []Part) {
	list, isList := v.([]any)
	if !isList {
		return asItIs(Conversion{}, Field{}, v)
	}
	var out []string
	for _, el := range list {
		if s, ok := el.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return strings.Join(out, ", "), nil
}

func webLink(address string) map[string]any {
	return map[string]any{"kind": LinkURL, "target": address}
}

func textAsLink(_ Conversion, _ Field, v any) (any, []Part) {
	s, _ := v.(string)
	if s = strings.TrimSpace(s); !validURL(Field{}, s) {
		return nil, nil
	}
	return webLink(s), nil
}

// addressAsLink is an older web address, which may be of a mailbox.
func addressAsLink(c Conversion, to Field, v any) (any, []Part) {
	s, _ := v.(string)
	if len(s) > len("mailto:") && strings.EqualFold(s[:len("mailto:")], "mailto:") {
		if s = s[len("mailto:"):]; !validEmail(s) {
			return nil, nil
		}
		return map[string]any{"kind": LinkEmail, "target": s}, nil
	}
	return textAsLink(c, to, v)
}

func textAsEmbed(_ Conversion, _ Field, v any) (any, []Part) {
	s, _ := v.(string)
	if s = strings.TrimSpace(s); !validURL(Field{}, s) {
		return nil, nil // a snippet of HTML is no link
	}
	e, err := normalizeEmbed(s)
	if err != nil {
		return nil, nil //nolint:nilerr // it does not follow
	}
	return e, nil
}

func linkAddress(_ Conversion, _ Field, v any) (any, []Part) {
	link, _ := v.(map[string]any)
	target, _ := link["target"].(string)
	if kind := link["kind"]; kind != LinkURL && kind != LinkEmail || target == "" {
		return nil, nil
	}
	return target, nil
}

func embedAddress(_ Conversion, _ Field, v any) (any, []Part) {
	if s, ok := v.(string); ok {
		return s, nil // as it was pasted
	}
	embed, _ := v.(map[string]any)
	return asItIs(Conversion{}, Field{}, embed["url"])
}

func embedAsLink(c Conversion, to Field, v any) (any, []Part) {
	s, _ := embedAddress(c, to, v)
	return textAsLink(c, to, s)
}

func firstComponent(_ Conversion, to Field, v any) (any, []Part) {
	items, _ := v.([]any)
	var stays map[string]any
	var others []Part
	for _, el := range items {
		o, _ := el.(map[string]any)
		if stays == nil && o != nil && o["_type"] == to.Component {
			stays = o
			continue
		}
		others = append(others, partsOf(to, el)...)
	}
	if stays == nil {
		return nil, nil
	}
	delete(stays, "_key") // which tells the items of a list apart
	return stays, others
}

func componentInList(_ Conversion, to Field, v any) (any, []Part) {
	o, _ := v.(map[string]any)
	if name, _ := o["_type"].(string); !containsString(to.Allow, name) {
		return nil, nil
	}
	items := []any{o}
	keyItems(items)
	return items, nil
}

// wordsOf keeps the words of a rich text. What else it holds is lost.
func wordsOf(_ Conversion, _ Field, v any) (any, []Part) {
	blocks, ok := v.([]any)
	if !ok {
		return nil, nil
	}
	words := strings.TrimSpace(PlainText(blocks))
	if words == "" {
		return nil, nil
	}
	return words, beyondWords(blocks)
}

// beyondWords lists what a rich text holds besides plain paragraphs.
func beyondWords(blocks []any) []Part {
	var out []Part
	formatted := false
	inside := func(o map[string]any) {
		switch name, _ := o["_type"].(string); name {
		case PTImage:
			out = append(out, partsOf(Field{Type: TypeAsset}, o)...)
		default:
			out = append(out, Part{Kind: PartComponent, Text: name})
		}
	}
	for _, el := range blocks {
		b, _ := el.(map[string]any)
		if b["_type"] != PTBlock {
			inside(b)
			continue
		}
		style, _ := b["style"].(string)
		formatted = formatted || style != "" && style != styleNormal || b["listItem"] != nil
		defs, _ := b["markDefs"].([]any)
		for _, d := range defs {
			def, _ := d.(map[string]any)
			if href, ok := def["href"].(string); ok && def["kind"] == nil {
				def = webLink(href)
			}
			if link := partsOf(Field{Type: TypeLink}, def); def["_type"] == PTLink || def["kind"] != nil {
				out = append(out, link...)
			} else {
				formatted = true
			}
		}
		children, _ := b["children"].([]any)
		for _, ch := range children {
			child, _ := ch.(map[string]any)
			if child["_type"] != nil && child["_type"] != PTSpan {
				inside(child)
				continue
			}
			marks, _ := child["marks"].([]any)
			formatted = formatted || slices.ContainsFunc(marks, func(m any) bool { return !definedMark(defs, m) })
		}
	}
	if formatted {
		out = append(out, Part{Kind: PartFormatting})
	}
	return out
}

func definedMark(defs []any, mark any) bool {
	return slices.ContainsFunc(defs, func(d any) bool {
		def, _ := d.(map[string]any)
		return def["_key"] == mark
	})
}

// maxPartText bounds how much of a text is shown.
const maxPartText = 200

func textPart(s string) Part {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxPartText {
		s = string([]rune(s)[:maxPartText]) + "…"
	}
	return Part{Kind: PartText, Text: s}
}

// partsOf says what a value of a field is, as a person can be shown it.
func partsOf(f Field, v any) []Part {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		switch f.Type {
		case TypeAsset:
			return []Part{{Kind: PartFile, ID: t}}
		case TypeReference:
			return []Part{{Kind: PartDocument, ID: t}}
		}
		return []Part{textPart(t)}
	case float64:
		return []Part{{Kind: PartText, Text: numberText(t)}}
	case bool:
		return []Part{{Kind: PartBoolean, Text: strconv.FormatBool(t)}}
	case []any:
		if f.Type == TypeRichText {
			if words := PlainText(t); strings.TrimSpace(words) != "" {
				return []Part{textPart(words)}
			}
			return beyondWords(t)
		}
		if f.Type == TypeArray || f.Type == TypeNavigation {
			return []Part{{Kind: PartItems, Count: len(t)}}
		}
		var out []Part
		for _, el := range t {
			out = append(out, partsOf(f, el)...)
		}
		return out
	case map[string]any:
		return partsOfObject(t)
	}
	return []Part{{Kind: PartText, Text: fmt.Sprint(v)}}
}

func partsOfObject(o map[string]any) []Part {
	str := func(key string) string { s, _ := o[key].(string); return s }
	switch formOf(o) {
	case TypeLink:
		switch o["kind"] {
		case LinkPage:
			return []Part{{Kind: PartDocument, ID: str("target")}}
		case LinkAsset:
			return []Part{{Kind: PartFile, ID: str("target")}}
		}
		return []Part{textPart(str("target"))}
	case TypeAsset:
		return []Part{{Kind: PartFile, ID: str("asset")}}
	case TypeMediaEmbed:
		return []Part{textPart(str("url"))}
	case TypeComponent:
		return []Part{{Kind: PartComponent, Text: str("_type")}}
	}
	return []Part{{Kind: PartItems, Count: len(o)}}
}

// formOf is the type of the field an object was stored in, by what it holds;
// "" when it is a value for each language, or something unknown.
func formOf(o map[string]any) FieldType {
	has := func(key string) bool { _, ok := o[key].(string); return ok }
	switch {
	case has("_type") && o["_type"] != PTLink && o["_type"] != PTImage:
		return TypeComponent
	case has("kind") && has("target"):
		return TypeLink
	case has("asset"):
		return TypeAsset
	case has("provider") && has("url"):
		return TypeMediaEmbed
	}
	return ""
}
