package schema

import (
	"regexp"
	"sort"
	"strings"
)

// FieldTypeInfo describes one field type for Studio and the API, so the type
// list in Add field and in field settings come from one place (US-R213).
type FieldTypeInfo struct {
	Type  FieldType `json:"type"`
	Label string    `json:"label"`
	// Translatable: the field can hold a value per language.
	Translatable bool `json:"translatable"`
	// TranslatedByDefault is the Translated box's starting state in Add field.
	TranslatedByDefault bool `json:"translatedByDefault"`
	// Offered: shown in Add field. Older types stay valid on fields that have
	// them but are not offered for new fields.
	Offered bool `json:"offered"`
}

// FieldTypes is the one list of field types. Table is not a type (US-R214):
// a Components field of rows covers it.
var FieldTypes = []FieldTypeInfo{
	{TypeString, "Text", true, true, true},
	{TypeText, "Textarea", true, true, true},
	{TypeRichText, "Rich text", true, true, true},
	{TypeNumber, "Number", false, false, true},
	{TypeBoolean, "Yes or no", false, false, true},
	{TypeDate, "Date", false, false, true},
	{TypeAsset, "Asset", false, false, true},
	{TypeEnum, "Option", false, false, true},
	{TypeLink, "Link", false, false, true},
	{TypeReference, "Reference to a document", false, false, true},
	{TypeBlocks, "Components", false, false, true},
	{TypeComponent, "Component", false, false, true},
	{TypeMediaEmbed, "Media embed", false, false, true},
	{TypeDateTime, "Date and time (older form of Date)", false, false, false},
	{TypeURL, "Web address (older form of Link)", false, false, false},
	{TypeArray, "List of objects (older form of Components)", false, false, false},
	// A navigation's items. Not offered in Add field: "Add navigation" makes
	// the component that holds it (US-R153).
	{TypeNavigation, "Navigation items", false, false, false},
}

// FieldTypeOf looks a type up in FieldTypes.
func FieldTypeOf(t FieldType) (FieldTypeInfo, bool) {
	for _, info := range FieldTypes {
		if info.Type == t {
			return info, true
		}
	}
	return FieldTypeInfo{}, false
}

// Asset kinds (US-R228).
const (
	AssetImages    = "images"
	AssetVideos    = "videos"
	AssetAudio     = "audio"
	AssetDocuments = "documents"
)

var assetKinds = []string{AssetImages, AssetVideos, AssetAudio, AssetDocuments}

// AssetKindOf maps a MIME type to an asset kind.
func AssetKindOf(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return AssetImages
	case strings.HasPrefix(mime, "video/"):
		return AssetVideos
	case strings.HasPrefix(mime, "audio/"):
		return AssetAudio
	}
	return AssetDocuments
}

// Rich text formatting (US-R224).
const (
	FormatHeadings   = "headings"
	FormatBoldItalic = "boldItalic"
	FormatLinks      = "links"
	FormatLists      = "lists"
	FormatQuotes     = "quotes"
	FormatImages     = "images"
	FormatComponents = "components"
)

var richFormats = []string{FormatHeadings, FormatBoldItalic, FormatLinks, FormatLists, FormatQuotes, FormatImages, FormatComponents}

// DefaultFormatting is what a new rich text field allows.
var DefaultFormatting = []string{FormatHeadings, FormatBoldItalic, FormatLinks, FormatLists}

var htmlFormatTags = []struct {
	re     *regexp.Regexp
	format string
}{
	{regexp.MustCompile(`(?i)<h[1-6][\s>/]`), FormatHeadings},
	{regexp.MustCompile(`(?i)<(strong|b|em|i)[\s>/]`), FormatBoldItalic},
	{regexp.MustCompile(`(?i)<a[\s>/]`), FormatLinks},
	{regexp.MustCompile(`(?i)<(ul|ol|li)[\s>/]`), FormatLists},
	{regexp.MustCompile(`(?i)<blockquote[\s>/]`), FormatQuotes},
	{regexp.MustCompile(`(?i)<img[\s>/]`), FormatImages},
}

// richTextUses lists the formatting a rich text value uses: tags of an HTML
// string, or styles, marks and objects of structured (portable-text-like)
// rich text.
func richTextUses(v any) map[string]bool {
	used := map[string]bool{}
	switch t := v.(type) {
	case string:
		for _, ft := range htmlFormatTags {
			if ft.re.MatchString(t) {
				used[ft.format] = true
			}
		}
	case []any:
		for _, el := range t {
			blk, ok := el.(map[string]any)
			if !ok {
				continue
			}
			structuredUses(blk, used)
		}
	}
	return used
}

func structuredUses(blk map[string]any, used map[string]bool) {
	switch typ, _ := blk["_type"].(string); typ {
	case "", "block":
	case "image":
		used[FormatImages] = true
		return
	default:
		used[FormatComponents] = true
		return
	}
	style, _ := blk["style"].(string)
	switch {
	case len(style) == 2 && style[0] == 'h':
		used[FormatHeadings] = true
	case style == "blockquote":
		used[FormatQuotes] = true
	}
	if _, ok := blk["listItem"]; ok {
		used[FormatLists] = true
	}
	if defs, ok := blk["markDefs"].([]any); ok {
		for _, d := range defs {
			if m, ok := d.(map[string]any); ok && m["_type"] == "link" {
				used[FormatLinks] = true
			}
		}
	}
	children, _ := blk["children"].([]any)
	for _, ch := range children {
		span, ok := ch.(map[string]any)
		if !ok {
			continue
		}
		marks, _ := span["marks"].([]any)
		for _, m := range marks {
			if m == "strong" || m == "em" {
				used[FormatBoldItalic] = true
			}
		}
	}
}

// formatting reports formatting the field does not allow. A field without a
// Formatting setting allows everything the sanitizer keeps.
func (c *ruleCheck) formatting(f Field, v any, path string) {
	if f.Formatting == nil {
		return
	}
	allowed := toSet(f.Formatting)
	used := richTextUses(v)
	for _, ft := range richFormats {
		if used[ft] && !allowed[ft] {
			c.add(path, f.Name, "formatting", "uses %s, which is not allowed here", ft)
		}
	}
}

func sortStrings(s []string) { sort.Strings(s) }

// AssetKindNames lists the asset kinds a field can be limited to.
func AssetKindNames() []string { return append([]string(nil), assetKinds...) }

// FormatNames lists the rich-text formats a field can allow.
func FormatNames() []string { return append([]string(nil), richFormats...) }
