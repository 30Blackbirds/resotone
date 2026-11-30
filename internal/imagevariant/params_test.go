package imagevariant

import (
	"errors"
	"net/url"
	"testing"
)

func TestParseAcceptsTheDocumentedForms(t *testing.T) {
	cases := map[string]Params{
		"w=320":                         {W: 320, Fit: FitInside},
		"h=800":                         {H: 800, Fit: FitInside},
		"w=1400&h=800&fit=cover":        {W: 1400, H: 800, Fit: FitCover},
		"w=400&h=400&fit=contain":       {W: 400, H: 400, Fit: FitContain},
		"w=640&fm=auto":                 {W: 640, Fit: FitInside, Format: FormatAuto},
		"fm=webp&q=70":                  {Fit: FitInside, Format: FormatWebP, Quality: 70},
		"w=1600&up=1":                   {W: 1600, Fit: FitInside, Upscale: true},
		"w=320&cachebuster=whatever":    {W: 320, Fit: FitInside},
		"w=320&fit=inside&fm=avif&q=50": {W: 320, Fit: FitInside, Format: FormatAVIF, Quality: 50},
	}
	for raw, want := range cases {
		q, _ := url.ParseQuery(raw)
		got, ok, err := Parse(q)
		if err != nil || !ok {
			t.Errorf("%q: ok=%v err=%v", raw, ok, err)
			continue
		}
		if got != want {
			t.Errorf("%q: got %+v want %+v", raw, got, want)
		}
	}
}

func TestParseLeavesUnrelatedQueriesAlone(t *testing.T) {
	for _, raw := range []string{"", "v=3", "width=320&height=200", "download=1"} {
		q, _ := url.ParseQuery(raw)
		if _, ok, err := Parse(q); ok || err != nil {
			t.Errorf("%q: ok=%v err=%v, want the original to be served", raw, ok, err)
		}
	}
}

// Every one of these names a variant the allow-list does not contain, or is a
// second spelling of one it does. Each must be refused: a spelling that slips
// through is a way to make the server do the same work twice, or work without
// bound.
func TestParseRefusesEverythingElse(t *testing.T) {
	bad := []string{
		"w=321", "w=0", "w=-320", "w=+320", "w=0320", "w=320.0", "w=3e2", "w=", "w=abc",
		"w=99999", "h=1", "w=320&w=640", "q=80&q=80",
		"q=81", "q=100", "q=0", "w=320&q=",
		"fit=cover", "w=320&fit=cover", "h=320&fit=contain", "w=320&fit=fill", "fit=inside",
		"fm=gif", "fm=svg", "fm=", "fm=WEBP", "fm=png&q=80",
		"up=1", "w=320&up=0", "w=320&up=true", "w=320&up=",
	}
	for _, raw := range bad {
		q, _ := url.ParseQuery(raw)
		_, ok, err := Parse(q)
		if !ok || !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: ok=%v err=%v, want ErrInvalid", raw, ok, err)
		}
	}
}

func TestResolve(t *testing.T) {
	const modern = "image/avif,image/webp,image/apng,image/*,*/*;q=0.8"
	cases := []struct {
		name    string
		p       Params
		source  Format
		accept  string
		want    Format
		varies  bool
		wantErr bool
	}{
		{"no fm keeps the source format", Params{W: 320}, FormatJPEG, modern, FormatJPEG, false, false},
		{"explicit fm ignores Accept", Params{Format: FormatWebP}, FormatJPEG, "image/avif", FormatWebP, false, false},
		{"auto prefers avif", Params{Format: FormatAuto}, FormatJPEG, modern, FormatAVIF, true, false},
		{"auto falls to webp", Params{Format: FormatAuto}, FormatJPEG, "image/webp,*/*", FormatWebP, true, false},
		{"auto honors q=0", Params{Format: FormatAuto}, FormatJPEG, "image/avif;q=0, image/webp", FormatWebP, true, false},
		{"a wildcard is not support", Params{Format: FormatAuto}, FormatJPEG, "*/*", FormatJPEG, true, false},
		{"image/* is not support either", Params{Format: FormatAuto}, FormatJPEG, "image/*", FormatJPEG, true, false},
		{"auto keeps png for a png source", Params{Format: FormatAuto}, FormatPNG, "", FormatPNG, true, false},
		{"case and spaces", Params{Format: FormatAuto}, FormatJPEG, " IMAGE/WEBP ; q=0.9", FormatWebP, true, false},
		{"auto above the avif limit falls to webp", Params{W: 1920, Format: FormatAuto}, FormatJPEG, modern, FormatWebP, true, false},
		{"auto at the avif limit stays avif", Params{W: 1600, H: 1600, Format: FormatAuto}, FormatJPEG, modern, FormatAVIF, true, false},
		{"explicit avif above the limit", Params{W: 1920, Format: FormatAVIF}, FormatJPEG, "", "", false, true},
		{"explicit avif height above the limit", Params{H: 2400, Format: FormatAVIF}, FormatJPEG, "", "", false, true},
		{"source avif is not a thing, but jpeg above the limit is fine", Params{W: 2400}, FormatJPEG, "", FormatJPEG, false, false},
		{"q against a png source", Params{W: 320, Quality: 80}, FormatPNG, "", "", false, true},
		{"q with auto landing on png", Params{Format: FormatAuto, Quality: 80}, FormatPNG, "", "", true, true},
	}
	for _, c := range cases {
		got, varies, err := c.p.Resolve(c.source, c.accept)
		if (err != nil) != c.wantErr || got != c.want || varies != c.varies {
			t.Errorf("%s: got %q varies=%v err=%v", c.name, got, varies, err)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error is not ErrInvalid: %v", c.name, err)
		}
	}
}

// The canonical form is what an ETag and a cache key hang on, so a default and
// its explicit spelling must be the same variant, and any real difference must
// be a different one.
func TestCanonical(t *testing.T) {
	implicit := Params{W: 320, Fit: FitInside}.Canonical(FormatWebP)
	explicit := Params{W: 320, Fit: FitInside, Quality: DefaultQualityWebP}.Canonical(FormatWebP)
	if implicit != explicit {
		t.Errorf("default quality has two names: %q and %q", implicit, explicit)
	}
	base := Params{W: 320, H: 400, Fit: FitCover}
	seen := map[string]string{base.Canonical(FormatJPEG): "base"}
	for name, c := range map[string]string{
		"width":   Params{W: 400, H: 400, Fit: FitCover}.Canonical(FormatJPEG),
		"height":  Params{W: 320, H: 480, Fit: FitCover}.Canonical(FormatJPEG),
		"fit":     Params{W: 320, H: 400, Fit: FitContain}.Canonical(FormatJPEG),
		"format":  base.Canonical(FormatAVIF),
		"quality": Params{W: 320, H: 400, Fit: FitCover, Quality: 50}.Canonical(FormatJPEG),
		"upscale": Params{W: 320, H: 400, Fit: FitCover, Upscale: true}.Canonical(FormatJPEG),
	} {
		if other, dup := seen[c]; dup {
			t.Errorf("%s and %s share the canonical form %q", name, other, c)
		}
		seen[c] = name
	}
}

func TestContentTypes(t *testing.T) {
	for f, want := range map[Format]string{
		FormatAVIF: "image/avif", FormatWebP: "image/webp", FormatJPEG: "image/jpeg",
		FormatPNG: "image/png", FormatAuto: "", FormatSource: "",
	} {
		if got := f.ContentType(); got != want {
			t.Errorf("%q: %q", f, got)
		}
	}
}
