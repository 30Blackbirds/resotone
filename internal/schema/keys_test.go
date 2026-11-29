package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func keyReg(t *testing.T) *Registry {
	t.Helper()
	fsys := fstest.MapFS{
		"blocks.yaml": {Data: []byte(`blocks:
  - name: feature_grid
    fields:
      - name: features
        type: array
        of:
          - { name: title, type: string }
`)},
		"types/product.yaml": {Data: []byte("type: product\nfields:\n  - { name: name, type: string }\n")},
		"types/project.yaml": {Data: []byte(`type: project
fields:
  - { name: tags, type: array, items: string }
  - name: body
    type: blocks
    allow: [feature_grid]
  - name: links
    type: array
    of:
      - { name: label, type: string }
      - { name: url, type: url }
  - name: timeline
    type: array
    of:
      - { name: year, type: number }
      - { name: tech, type: array, items: string }
      - name: steps
        type: array
        of:
          - { name: text, type: string }
  - name: productBoxes
    type: array
    of:
      - { name: product, type: reference, ref: product, required: true }
      - { name: placement, type: enum, options: [top, side] }
      - { name: note, type: string }
`)},
	}
	r, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return r
}

// write mimics the API write path: validate, then sanitize (which assigns keys).
func write(t *testing.T, r *Registry, body string) (map[string]any, error) {
	t.Helper()
	if err := ValidateDocument(r, "project", json.RawMessage(body)); err != nil {
		return nil, err
	}
	out, err := SanitizeDocument(r, "project", json.RawMessage(body))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	return m, nil
}

func items(t *testing.T, v any) []map[string]any {
	t.Helper()
	arr, ok := v.([]any)
	if !ok {
		t.Fatalf("not an array: %v", v)
	}
	out := make([]map[string]any, len(arr))
	for i, e := range arr {
		out[i] = e.(map[string]any)
	}
	return out
}

func keyOf(t *testing.T, m map[string]any) string {
	t.Helper()
	k, ok := m["_key"].(string)
	if !ok || !keyPattern.MatchString(k) {
		t.Fatalf("item has no valid _key: %v", m)
	}
	return k
}

func TestKeysAreGeneratedAtEveryDepth(t *testing.T) {
	r := keyReg(t)
	m, err := write(t, r, `{
		"tags": ["a","b"],
		"links": [{"label":"x"},{"label":"y"}],
		"timeline": [{"year":1,"tech":["go"],"steps":[{"text":"s1"},{"text":"s2"}]},{"year":2}],
		"body": [{"_type":"feature_grid","features":[{"title":"f1"},{"title":"f2"}]}]
	}`)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	check := func(arr []map[string]any) {
		local := map[string]bool{}
		for _, it := range arr {
			k := keyOf(t, it)
			if local[k] {
				t.Fatalf("duplicate key %q within one array", k)
			}
			local[k] = true
			seen[k] = true
		}
	}
	check(items(t, m["links"]))
	tl := items(t, m["timeline"])
	check(tl)
	check(items(t, tl[0]["steps"]))
	blk := items(t, m["body"])
	check(items(t, blk[0]["features"]))
	if len(seen) < 6 {
		t.Errorf("expected >=6 distinct keys, got %d", len(seen))
	}
	// Scalars are not wrapped or keyed.
	if tags := m["tags"].([]any); tags[0] != "a" || tags[1] != "b" {
		t.Errorf("tags changed: %v", tags)
	}
	if _, has := tl[0]["tech"].([]any)[0].(map[string]any); has {
		t.Error("scalar array items must stay strings")
	}
	// The block itself gets no key from this feature.
	if _, has := blk[0]["_key"]; has {
		t.Error("blocks must not be keyed by this feature")
	}
}

func TestKeysArePreservedOnUpdateAndReorder(t *testing.T) {
	r := keyReg(t)
	first, err := write(t, r, `{"links":[{"label":"a"},{"label":"b"},{"label":"c"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	l := items(t, first["links"])
	ka, kb, kc := keyOf(t, l[0]), keyOf(t, l[1]), keyOf(t, l[2])

	// Client sends the stored items back: reordered, one edited, one removed, one new.
	body, _ := json.Marshal(map[string]any{"links": []any{
		map[string]any{"_key": kc, "label": "c"},
		map[string]any{"_key": ka, "label": "a EDITED"},
		map[string]any{"label": "new"},
	}})
	second, err := write(t, r, string(body))
	if err != nil {
		t.Fatal(err)
	}
	l2 := items(t, second["links"])
	if keyOf(t, l2[0]) != kc || keyOf(t, l2[1]) != ka {
		t.Fatalf("keys not preserved across reorder/edit: %v", l2)
	}
	kn := keyOf(t, l2[2])
	if kn == ka || kn == kb || kn == kc {
		t.Fatalf("new item reused a key: %q", kn)
	}
	// Writing the same body again changes nothing (idempotent).
	again, _ := json.Marshal(second)
	third, err := write(t, r, string(again))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(second)
	b, _ := json.Marshal(third)
	if string(a) != string(b) {
		t.Fatalf("second write changed the document:\n%s\n%s", a, b)
	}
}

func TestDocumentsWithoutKeysStillValidateAndGetKeysOnNextWrite(t *testing.T) {
	r := keyReg(t)
	legacy := `{"links":[{"label":"old1"},{"label":"old2"}],"timeline":[{"year":1,"steps":[{"text":"x"}]}]}`
	if err := ValidateDocument(r, "project", json.RawMessage(legacy)); err != nil {
		t.Fatalf("legacy doc without keys rejected: %v", err)
	}
	m, err := write(t, r, legacy)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items(t, m["links"]) {
		keyOf(t, it)
	}
	keyOf(t, items(t, items(t, m["timeline"])[0]["steps"])[0])
}

func TestBadKeysAreRejected(t *testing.T) {
	r := keyReg(t)
	cases := map[string]string{
		"duplicate":        `{"links":[{"_key":"a","label":"x"},{"_key":"a","label":"y"}]}`,
		"duplicate nested": `{"timeline":[{"steps":[{"_key":"s","text":"1"},{"_key":"s","text":"2"}]}]}`,
		"number":           `{"links":[{"_key":5}]}`,
		"null":             `{"links":[{"_key":null}]}`,
		"empty":            `{"links":[{"_key":""}]}`,
		"space":            `{"links":[{"_key":"a b"}]}`,
		"slash":            `{"links":[{"_key":"a/b"}]}`,
		"too long":         `{"links":[{"_key":"` + strings.Repeat("a", 65) + `"}]}`,
		"object":           `{"links":[{"_key":{"x":1}}]}`,
	}
	for name, body := range cases {
		err := ValidateDocument(r, "project", json.RawMessage(body))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	// The same key in DIFFERENT arrays is fine: uniqueness is per array.
	ok := `{"links":[{"_key":"k","label":"a"}],"timeline":[{"_key":"k"}]}`
	if err := ValidateDocument(r, "project", json.RawMessage(ok)); err != nil {
		t.Errorf("same key in two arrays rejected: %v", err)
	}
	// A key sent by a client survives untouched when valid.
	m, err := write(t, r, `{"links":[{"_key":"Fixed_1-x","label":"a"}]}`)
	if err != nil || keyOf(t, items(t, m["links"])[0]) != "Fixed_1-x" {
		t.Errorf("client key not kept: %v %v", m, err)
	}
}

// reference inside array items: validated on write (string id), delivered by
// the delivery tests as {ref:{id,type}}; the load step rejects unknown targets.
func TestReferenceInsideArrayItems(t *testing.T) {
	r := keyReg(t)
	id := "11111111-1111-1111-1111-111111111111"
	m, err := write(t, r, `{"productBoxes":[{"product":"`+id+`","placement":"top","note":"n"}]}`)
	if err != nil {
		t.Fatalf("valid reference item rejected: %v", err)
	}
	it := items(t, m["productBoxes"])[0]
	keyOf(t, it)
	if it["product"] != id {
		t.Errorf("reference value changed: %v", it["product"])
	}
	for name, body := range map[string]string{
		"missing required reference": `{"productBoxes":[{"placement":"top"}]}`,
		"non-string reference":       `{"productBoxes":[{"product":7}]}`,
		"object reference":           `{"productBoxes":[{"product":{"id":"x"}}]}`,
		"bad enum next to it":        `{"productBoxes":[{"product":"` + id + `","placement":"middle"}]}`,
	} {
		if err := ValidateDocument(r, "project", json.RawMessage(body)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	bad := fstest.MapFS{
		"blocks.yaml": {Data: []byte("blocks: []\n")},
		"types/t.yaml": {Data: []byte(`type: t
fields:
  - name: boxes
    type: array
    of:
      - { name: product, type: reference, ref: nonexistent }
`)},
	}
	if _, err := Load(bad); err == nil {
		t.Error("reference to an unknown type inside an array item was accepted at load")
	}
}

// A generated key that collides with one already in the array is retried.
func TestKeyCollisionIsRetried(t *testing.T) {
	orig := newKey
	t.Cleanup(func() { newKey = orig })
	seq := []string{"taken", "taken", "fresh"}
	newKey = func() string {
		k := seq[0]
		if len(seq) > 1 {
			seq = seq[1:]
		}
		return k
	}
	arr := []any{map[string]any{"_key": "taken"}, map[string]any{}}
	keyItems(arr)
	if got := arr[1].(map[string]any)["_key"]; got != "fresh" {
		t.Fatalf("collision not retried: got %v", got)
	}
}
