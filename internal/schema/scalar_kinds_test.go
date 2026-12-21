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
	return validateAll(scalarReg(t), "release", json.RawMessage(body))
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

func constraintReg(t *testing.T, fields string) *Registry {
	t.Helper()
	fsys := fstest.MapFS{
		"blocks.yaml":  {Data: []byte("blocks: []\n")},
		"types/t.yaml": {Data: []byte("type: t\nfields:\n" + fields)},
	}
	r, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return r
}

func checkField(t *testing.T, r *Registry, name string, v any, wantOK bool) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{name: v})
	err := validateAll(r, "t", b)
	if wantOK && err != nil {
		t.Errorf("%s=%v rejected: %v", name, v, err)
	}
	if !wantOK && !errors.Is(err, ErrInvalid) {
		t.Errorf("%s=%v accepted, want ErrInvalid (got %v)", name, v, err)
	}
}

func TestDate(t *testing.T) {
	r := constraintReg(t, "  - { name: d, type: date }\n")
	for _, g := range []string{"2026-01-31", "2024-02-29", "0001-01-01"} {
		checkField(t, r, "d", g, true)
	}
	for _, v := range []any{
		"2026-1-31", "2026-01-31T00:00:00Z", "2026-02-30", "2025-02-29", "2026-13-01", "31-01-2026",
		"2026/01/31", " 2026-01-31", "", 20260131, true,
	} {
		checkField(t, r, "d", v, false)
	}
}

func TestURLSchemesAndHosts(t *testing.T) {
	r := constraintReg(t, `  - { name: https_only, type: url, schemes: [https] }
  - { name: mail, type: url, schemes: [mailto] }
  - { name: bc, type: url, schemes: [https], hosts: ["*.bandcamp.com", bandcamp.com] }
  - { name: exact, type: url, hosts: [example.com] }
  - { name: mailhost, type: url, schemes: [mailto], hosts: [example.com] }
`)
	checkField(t, r, "https_only", "https://example.com/x", true)
	checkField(t, r, "https_only", "http://example.com/x", false)
	checkField(t, r, "mail", "mailto:a@example.com", true)
	checkField(t, r, "mail", "mailto:a@example.com?subject=hi", true)
	for _, v := range []string{"https://example.com", "mailto:", "mailto:nobody", "mailto:a@b.dk,c@d.dk", "mailto:a b@example.com", "mailto://a@example.com"} {
		checkField(t, r, "mail", v, false)
	}
	for _, g := range []string{"https://artist.bandcamp.com/album/x", "https://bandcamp.com/", "https://A.Bandcamp.COM/x", "https://a.b.bandcamp.com/"} {
		checkField(t, r, "bc", g, true)
	}
	for _, v := range []string{
		"https://evilbandcamp.com/", "https://bandcamp.com.evil.example/", "https://artist.bandcamp.com.evil.example/",
		"https://bandcamp.evil.com/", "https://notbandcamp.com", "https://.bandcamp.com/", "http://artist.bandcamp.com/",
		"https://evil.example/?x=.bandcamp.com", "https://evil.example/.bandcamp.com", "https://artist.bandcamp.com@evil.example/",
	} {
		checkField(t, r, "bc", v, false)
	}
	checkField(t, r, "exact", "https://example.com", true)
	checkField(t, r, "exact", "https://www.example.com", false)
	checkField(t, r, "mailhost", "mailto:a@example.com", true)
	checkField(t, r, "mailhost", "mailto:a@other.example", false)
}

func TestURLConstraintsAreCheckedAtLoad(t *testing.T) {
	for name, field := range map[string]string{
		"unknown scheme":  "{ name: u, type: url, schemes: [ftp] }",
		"javascript":      "{ name: u, type: url, schemes: [javascript] }",
		"upper host":      "{ name: u, type: url, hosts: [Example.com] }",
		"bare wildcard":   "{ name: u, type: url, hosts: ['*'] }",
		"wildcard no dot": "{ name: u, type: url, hosts: ['*.com'] }",
		"mid wildcard":    "{ name: u, type: url, hosts: ['a.*.com'] }",
		"host with path":  "{ name: u, type: url, hosts: ['example.com/x'] }",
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

func TestStringPatternAndEmail(t *testing.T) {
	r := constraintReg(t, `  - { name: yt, type: string, pattern: "[A-Za-z0-9_-]{11}" }
  - { name: anchored, type: string, pattern: "^ab$" }
  - { name: mail, type: string, format: email }
`)
	checkField(t, r, "yt", "dQw4w9WgXcQ", true)
	for _, v := range []any{"dQw4w9WgXc", "dQw4w9WgXcQ1", "xdQw4w9WgXcQ", "dQw4w9WgXc!", "dQw4w9WgXcQ\n", 12345678901} {
		checkField(t, r, "yt", v, false) // unanchored YAML pattern is still full-match
	}
	checkField(t, r, "anchored", "ab", true)
	checkField(t, r, "anchored", "abc", false)
	for _, g := range []string{"a@example.com", "first.last+tag@sub.example.co.uk", "A_B-c@x-y.io"} {
		checkField(t, r, "mail", g, true)
	}
	// An empty string is "not filled in": only Required refuses it.
	checkField(t, r, "yt", "", true)
	checkField(t, r, "mail", "", true)
	for _, v := range []any{
		"a", "a@", "@example.com", "a@example", "a@@example.com", "a@b@example.com", "a b@example.com",
		"a@exa mple.com", "a@-example.com", "a@example-.com", "a@example..com", "a@.example.com", ".a@example.com",
		"a.@example.com", "a..b@example.com", `"a"@example.com`, "<a@example.com>", "a@example.com\n",
		"ü@example.com", "a@exämple.com", strings.Repeat("a", 65) + "@example.com",
		"a@" + strings.Repeat("a", 64) + ".com", 5,
	} {
		checkField(t, r, "mail", v, false)
	}
}

func TestPatternAndFormatAreCheckedAtLoad(t *testing.T) {
	for name, field := range map[string]string{
		"bad regex":      "{ name: s, type: string, pattern: '[a-' }",
		"unknown format": "{ name: s, type: string, format: phone }",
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
