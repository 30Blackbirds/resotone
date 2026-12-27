package schema

import (
	"fmt"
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

// richTextUses lists the formatting a rich text value uses.
func richTextUses(blocks []any) map[string]bool {
	used := map[string]bool{}
	for _, el := range blocks {
		if blk, ok := el.(map[string]any); ok {
			structuredUses(blk, used)
		}
	}
	return used
}

func structuredUses(blk map[string]any, used map[string]bool) {
	switch typ, _ := blk["_type"].(string); typ {
	case "", PTBlock:
	case PTImage:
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
	case style == styleQuote:
		used[FormatQuotes] = true
	}
	if _, ok := blk["listItem"]; ok {
		used[FormatLists] = true
	}
	if defs, ok := blk["markDefs"].([]any); ok {
		for _, d := range defs {
			if m, ok := d.(map[string]any); ok && m["_type"] == PTLink {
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
		if typ := span["_type"]; typ == PTImage {
			used[FormatImages] = true
		} else if typ != nil && typ != PTSpan {
			used[FormatComponents] = true
		}
		marks, _ := span["marks"].([]any)
		for _, m := range marks {
			if m == "strong" || m == "em" {
				used[FormatBoldItalic] = true
			}
		}
	}
}

// formatWords is a formatting setting as a sentence names it.
func formatWords(name string) string {
	switch name {
	case FormatBoldItalic:
		return "bold and italic"
	case FormatComponents:
		return "components inside text"
	}
	return name
}

// richText reports what a text breaks: formatting the field does not allow (a
// field without a Formatting setting allows everything), and links and images
// that point to nothing.
func (c *ruleCheck) richText(f Field, v any, path string) {
	blocks, _ := v.([]any)
	if f.Formatting != nil {
		allowed, used := toSet(f.Formatting), richTextUses(blocks)
		for _, ft := range richFormats {
			if used[ft] && !allowed[ft] {
				c.add(path, f.Name, "formatting", "uses %s, which is not allowed here", formatWords(ft))
			}
		}
	}
	link := Field{Name: f.Name, LinkKinds: []string{LinkPage, LinkURL, LinkEmail, LinkAsset}, NewTab: true}
	image := Field{Name: f.Name, AssetKinds: []string{AssetImages}}
	for i, el := range blocks {
		b, _ := el.(map[string]any)
		at := fmt.Sprintf("%s[%d]", path, i)
		if b["_type"] == PTImage {
			c.asset(image, b, at)
			continue
		}
		defs, _ := b["markDefs"].([]any)
		for j, d := range defs {
			// An address was checked when it was written; mailto is one here.
			if def, _ := d.(map[string]any); def["_type"] == PTLink && def["kind"] != nil && def["kind"] != LinkURL {
				c.link(link, def, fmt.Sprintf("%s.markDefs[%d]", at, j))
			}
		}
	}
}

func sortStrings(s []string) { sort.Strings(s) }

// AssetKindNames lists the asset kinds a field can be limited to.
func AssetKindNames() []string { return append([]string(nil), assetKinds...) }

// FormatNames lists the rich-text formats a field can allow.
func FormatNames() []string { return append([]string(nil), richFormats...) }
