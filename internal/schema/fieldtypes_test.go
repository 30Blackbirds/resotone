package schema

import (
	"reflect"
	"testing"
)

func TestFieldTypeOf(t *testing.T) {
	all := []FieldType{
		TypeString, TypeText, TypeRichText, TypeNumber, TypeBoolean, TypeAsset, TypeReference,
		TypeBlocks, TypeArray, TypeDate, TypeDateTime, TypeURL, TypeEnum, TypeMediaEmbed, TypeLink, TypeComponent, TypeNavigation,
	}
	if len(FieldTypes) != len(all) {
		t.Errorf("FieldTypes has %d entries, want %d", len(FieldTypes), len(all))
	}
	for _, ft := range all {
		info, ok := FieldTypeOf(ft)
		if !ok || info.Type != ft || info.Label == "" {
			t.Errorf("FieldTypeOf(%q) = %+v, %v", ft, info, ok)
		}
		// Only text types translate, and a type that translates by default
		// must be translatable.
		if info.Translatable != isI18nScalar(ft) || (info.TranslatedByDefault && !info.Translatable) {
			t.Errorf("%q: translatable=%v byDefault=%v", ft, info.Translatable, info.TranslatedByDefault)
		}
	}
	for _, older := range []FieldType{TypeDateTime, TypeURL, TypeArray} {
		if info, _ := FieldTypeOf(older); info.Offered {
			t.Errorf("%q is an older form and must not be offered", older)
		}
	}
	if info, ok := FieldTypeOf("table"); ok || info != (FieldTypeInfo{}) {
		t.Errorf("FieldTypeOf(table) = %+v, %v", info, ok)
	}
}

func TestAssetKindOf(t *testing.T) {
	tests := map[string]string{
		"image/png":       AssetImages,
		"image/svg+xml":   AssetImages,
		"video/mp4":       AssetVideos,
		"audio/mpeg":      AssetAudio,
		"application/pdf": AssetDocuments,
		"text/plain":      AssetDocuments,
		"":                AssetDocuments,
		"IMAGE/PNG":       AssetDocuments, // MIME types are stored lower-case
	}
	for mime, want := range tests {
		if got := AssetKindOf(mime); got != want {
			t.Errorf("AssetKindOf(%q) = %q, want %q", mime, got, want)
		}
	}
}

func TestNameListsAreCopies(t *testing.T) {
	kinds := AssetKindNames()
	if !reflect.DeepEqual(kinds, []string{AssetImages, AssetVideos, AssetAudio, AssetDocuments}) {
		t.Fatalf("AssetKindNames() = %v", kinds)
	}
	kinds[0] = "changed"
	if AssetKindNames()[0] != AssetImages {
		t.Error("AssetKindNames exposes the package's slice")
	}

	formats := FormatNames()
	want := []string{FormatHeadings, FormatBoldItalic, FormatLinks, FormatLists, FormatQuotes, FormatImages, FormatComponents}
	if !reflect.DeepEqual(formats, want) {
		t.Fatalf("FormatNames() = %v", formats)
	}
	formats[0] = "changed"
	if FormatNames()[0] != FormatHeadings {
		t.Error("FormatNames exposes the package's slice")
	}
	for _, f := range DefaultFormatting {
		if !containsString(want, f) {
			t.Errorf("default formatting %q is not a format", f)
		}
	}
}
