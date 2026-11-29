package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// scalarReg builds a registry with one type exercising the three scalar kinds,
// both at top level and inside an array element.
func scalarReg(t *testing.T) *Registry {
	t.Helper()
	fsys := fstest.MapFS{
		"blocks.yaml": {Data: []byte("blocks: []\n")},
		"types/release.yaml": {Data: []byte(`type: release
fields:
  - { name: releaseDate, type: datetime }
  - { name: link, type: url }
  - { name: kind, type: enum, options: [album, single, ep], required: true }
  - name: links
    type: array
    of:
      - { name: href, type: url, required: true }
`)},
	}
	r, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return r
}

func scalarValidate(t *testing.T, body string) error {
	t.Helper()
	return ValidateDocument(scalarReg(t), "release", json.RawMessage(body))
}

func TestDatetime(t *testing.T) {
	good := []string{
		"2026-01-31T09:30:00Z", "2026-01-31T10:30:00+01:00", "2026-01-31T09:30:00.123Z",
		"2024-02-29T00:00:00Z", // leap day
	}
	bad := []any{
		"2026-01-31", "2026-01-31 09:30:00", "2026-01-31T09:30:00", // no zone
		"2026-02-30T00:00:00Z", "2026-13-01T00:00:00Z", "2025-02-29T00:00:00Z",
		"2026-01-31T25:00:00Z", "", "yesterday", 1735689600, true,
		map[string]any{},
	}
	for _, g := range good {
		b, _ := json.Marshal(map[string]any{"kind": "ep", "releaseDate": g})
		if err := scalarValidate(t, string(b)); err != nil {
			t.Errorf("datetime %q rejected: %v", g, err)
		}
	}
	for _, v := range bad {
		b, _ := json.Marshal(map[string]any{"kind": "ep", "releaseDate": v})
		if err := scalarValidate(t, string(b)); !errors.Is(err, ErrInvalid) {
			t.Errorf("datetime %v accepted, want ErrInvalid (got %v)", v, err)
		}
	}
}

func TestURL(t *testing.T) {
	good := []string{
		"https://example.com", "http://example.com/a?b=c#d", "https://example.com:8443/x",
		"https://sub.example.co.uk/path%20x", "http://127.0.0.1:3000/", "https://[::1]/x",
	}
	bad := []string{
		"", "example.com", "//example.com", "/relative", "ftp://example.com",
		"javascript:alert(1)", "data:text/html,hi", "file:///etc/passwd", "mailto:a@b.dk",
		"https://", "https:///path", "http:example.com",
		"https://user:pw@example.com", "https://user@example.com",
		"https://example.com/a b", "https://example.com/\n", " https://example.com", "https://example.com ",
		"https://exa\tmple.com", "https://example.com/\x7f",
		"https://example.com/" + strings.Repeat("a", 2048),
	}
	for _, g := range good {
		b, _ := json.Marshal(map[string]any{"kind": "ep", "link": g})
		if err := scalarValidate(t, string(b)); err != nil {
			t.Errorf("url %q rejected: %v", g, err)
		}
	}
	for _, v := range bad {
		b, _ := json.Marshal(map[string]any{"kind": "ep", "link": v})
		if err := scalarValidate(t, string(b)); !errors.Is(err, ErrInvalid) {
			t.Errorf("url %q accepted, want ErrInvalid (got %v)", v, err)
		}
	}
	// Non-string values.
	for _, v := range []string{`42`, `true`, `{}`, `["https://example.com"]`} {
		if err := scalarValidate(t, `{"kind":"ep","link":`+v+`}`); !errors.Is(err, ErrInvalid) {
			t.Errorf("url value %s accepted", v)
		}
	}
}

func TestEnum(t *testing.T) {
	for _, g := range []string{"album", "single", "ep"} {
		if err := scalarValidate(t, `{"kind":"`+g+`"}`); err != nil {
			t.Errorf("enum %q rejected: %v", g, err)
		}
	}
	for _, v := range []string{`"Album"`, `"album "`, `"lp"`, `""`, `1`, `true`, `["album"]`} {
		if err := scalarValidate(t, `{"kind":`+v+`}`); !errors.Is(err, ErrInvalid) {
			t.Errorf("enum value %s accepted", v)
		}
	}
	// Required still applies.
	if err := scalarValidate(t, `{}`); !errors.Is(err, ErrInvalid) {
		t.Errorf("missing required enum accepted")
	}
}

func TestScalarKindsInsideArrayElements(t *testing.T) {
	if err := scalarValidate(t, `{"kind":"ep","links":[{"href":"https://example.com"}]}`); err != nil {
		t.Fatalf("valid element rejected: %v", err)
	}
	err := scalarValidate(t, `{"kind":"ep","links":[{"href":"javascript:alert(1)"}]}`)
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "links[0].href") {
		t.Fatalf("bad element url: want ErrInvalid naming links[0].href, got %v", err)
	}
}

func TestEnumOptionsAreCheckedAtLoad(t *testing.T) {
	cases := map[string]string{
		"no options":    "{ name: k, type: enum }",
		"empty options": "{ name: k, type: enum, options: [] }",
		"empty value":   "{ name: k, type: enum, options: [a, ''] }",
		"duplicate":     "{ name: k, type: enum, options: [a, b, a] }",
	}
	for name, field := range cases {
		fsys := fstest.MapFS{
			"blocks.yaml":  {Data: []byte("blocks: []\n")},
			"types/t.yaml": {Data: []byte("type: t\nfields:\n  - " + field + "\n")},
		}
		if _, err := Load(fsys); err == nil {
			t.Errorf("%s: Load accepted an invalid enum", name)
		}
	}
}

// The new kinds must not change how existing types validate, and the schema
// served to the editor carries `options`.
func TestEnumOptionsAreServed(t *testing.T) {
	dt, _ := scalarReg(t).DocType("release")
	b, _ := json.Marshal(dt)
	if !strings.Contains(string(b), `"options":["album","single","ep"]`) {
		t.Fatalf("schema JSON lacks options: %s", b)
	}
}
