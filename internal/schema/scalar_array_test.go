package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func arrayReg(t *testing.T) *Registry {
	t.Helper()
	fsys := fstest.MapFS{
		"blocks.yaml": {Data: []byte("blocks: []\n")},
		"types/project.yaml": {Data: []byte(`type: project
fields:
  - { name: tags, type: array, items: string }
  - { name: formats, type: array, items: string, options: [kassette, vinyl, cd, digital] }
  - name: timeline
    type: array
    of:
      - { name: year, type: number }
      - { name: value, type: number }
      - { name: tech, type: array, items: string }
      - { name: image, type: asset }
      - { name: alt, type: string }
  - name: gallery
    type: array
    of:
      - { name: asset, type: asset, required: true }
      - { name: alt, type: string, required: true }
  - name: legacy
    type: array
    of:
      - { name: label, type: string }
`)},
	}
	r, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return r
}

func arrValidate(t *testing.T, body string) error {
	t.Helper()
	return ValidateDocument(arrayReg(t), "project", json.RawMessage(body))
}

func TestStringArray(t *testing.T) {
	for _, g := range []string{`{"tags":[]}`, `{"tags":["a","b","a"]}`, `{"tags":["","x"]}`, `{}`, `{"tags":null}`} {
		if err := arrValidate(t, g); err != nil {
			t.Errorf("%s rejected: %v", g, err)
		}
	}
	for _, v := range []string{`"a"`, `{}`, `["a",1]`, `["a",null]`, `[["a"]]`, `[{"x":"y"}]`, `[true]`, `42`} {
		if err := arrValidate(t, `{"tags":`+v+`}`); !errors.Is(err, ErrInvalid) {
			t.Errorf("tags=%s accepted (%v)", v, err)
		}
	}
	err := arrValidate(t, `{"tags":["a",2]}`)
	if err == nil || !strings.Contains(err.Error(), "tags[1]") {
		t.Fatalf("error should name tags[1], got %v", err)
	}
}

func TestStringArrayWithOptions(t *testing.T) {
	for _, g := range []string{`[]`, `["vinyl"]`, `["cd","digital","kassette"]`} {
		if err := arrValidate(t, `{"formats":`+g+`}`); err != nil {
			t.Errorf("formats=%s rejected: %v", g, err)
		}
	}
	for _, v := range []string{`["Vinyl"]`, `["vinyl ","cd"]`, `["lp"]`, `[""]`, `["cd","cd"]`, `["cd",1]`} {
		if err := arrValidate(t, `{"formats":`+v+`}`); !errors.Is(err, ErrInvalid) {
			t.Errorf("formats=%s accepted (%v)", v, err)
		}
	}
	err := arrValidate(t, `{"formats":["cd","lp"]}`)
	if err == nil || !strings.Contains(err.Error(), "formats[1]") {
		t.Fatalf("error should name formats[1], got %v", err)
	}
}

// A string array nested in an array-of-objects item, and an image (asset) field
// inside array items with its own alt.
func TestNestedStringArrayAndImageInArray(t *testing.T) {
	good := `{"timeline":[{"year":2020,"tech":["go","vue"],"image":"a1","alt":"x"},{"year":2021}],
	          "gallery":[{"asset":"a1","alt":"Front"}]}`
	if err := arrValidate(t, good); err != nil {
		t.Fatalf("valid nested doc rejected: %v", err)
	}
	cases := map[string]string{
		`{"timeline":[{"tech":["go",5]}]}`:                 "timeline[0].tech[1]",
		`{"timeline":[{},{"tech":"go"}]}`:                  "timeline[1].tech",
		`{"timeline":[{"image":7}]}`:                       "timeline[0].image",
		`{"gallery":[{"asset":"a1"}]}`:                     "alt",
		`{"gallery":[{"alt":"x"}]}`:                        "asset",
		`{"gallery":[{"asset":"a1","alt":"x","extra":1}]}`: "extra",
		`{"gallery":["a1"]}`:                               "gallery[0]",
	}
	for body, want := range cases {
		err := arrValidate(t, body)
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want ErrInvalid naming %q, got %v", body, want, err)
		}
	}
}

func TestObjectArraysUnchanged(t *testing.T) {
	if err := arrValidate(t, `{"legacy":[{"label":"a"},{}]}`); err != nil {
		t.Fatalf("object array rejected: %v", err)
	}
	if err := arrValidate(t, `{"legacy":["a"]}`); !errors.Is(err, ErrInvalid) {
		t.Fatalf("string element in object array accepted: %v", err)
	}
}

func TestArrayShapeIsCheckedAtLoad(t *testing.T) {
	for name, field := range map[string]string{
		"items number":          "{ name: a, type: array, items: number }",
		"items and of":          "{ name: a, type: array, items: string, of: [{ name: x, type: string }] }",
		"options without items": "{ name: a, type: array, options: [x] }",
		"duplicate options":     "{ name: a, type: array, items: string, options: [x, x] }",
		"empty option":          "{ name: a, type: array, items: string, options: [''] }",
		"i18n":                  "{ name: a, type: array, items: string, i18n: true }",
	} {
		fsys := fstest.MapFS{
			"blocks.yaml":  {Data: []byte("blocks: []\n")},
			"types/t.yaml": {Data: []byte("type: t\nfields:\n  - " + field + "\n")},
		}
		if _, err := Load(fsys); err == nil {
			t.Errorf("%s: Load accepted it", name)
		}
	}
}

// number already covers integers and decimals, also inside array items
// (e.g. stats[].value), and rejects numeric strings.
func TestNumberInArrayItems(t *testing.T) {
	if err := arrValidate(t, `{"timeline":[{"value":3},{"value":-0.5},{"value":1e3},{"value":12.75}]}`); err != nil {
		t.Fatalf("numbers rejected: %v", err)
	}
	for _, v := range []string{`"3"`, `true`, `[1]`} {
		if err := arrValidate(t, `{"timeline":[{"value":`+v+`}]}`); !errors.Is(err, ErrInvalid) {
			t.Errorf("value=%s accepted", v)
		}
	}
}
