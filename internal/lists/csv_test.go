package lists

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseCSV(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     string // value:loc=name;... per entry, joined by |
	}{
		{"comma", "value,da,en\n" + vegaValue + "," + vegaName + "," + vegaName + "\n" + loppenValue + "," + loppenName + ",\n", vegaValue + ":da=" + vegaName + ",en=" + vegaName + "|" + loppenValue + ":da=" + loppenName},
		{"semicolon (Danish Excel)", "value;da\r\n" + vegaValue + ";" + vegaName + "\r\n", vegaValue + ":da=" + vegaName},
		{"byte order mark", "\xEF\xBB\xBFValue , DA\n" + vegaValue + "," + vegaName + "\n", vegaValue + ":da=" + vegaName},
		{"only values", "value\n" + vegaValue + "\n" + loppenValue + "\n", vegaValue + ":|" + loppenValue + ":"},
		{"quoted with separator", "value,da\n\"a,b\",\"Name, with comma\"\n", "a,b:da=Name, with comma"},
		{"escaped formula comes back", "value,da\n'=1+1,'@x\n", "=1+1:da=@x"},
		{"header only", "value,da\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := ParseCSV(strings.NewReader(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if s := render(got); s != tc.want {
				t.Fatalf("got %q; want %q", s, tc.want)
			}
		})
	}
}

func render(es []Entry) string {
	parts := make([]string, len(es))
	for i, e := range es {
		var names []string
		for _, loc := range languages([]Entry{e}) {
			names = append(names, loc+"="+e.Names[loc])
		}
		parts[i] = e.Value + ":" + strings.Join(names, ",")
	}
	return strings.Join(parts, "|")
}

func TestParseCSVRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		line     int
		msg      string
	}{
		{"wrong columns", "id,title\n1,x\n", 1, `the column "value" is missing`},
		{"value not first", "da,value\nx,y\n", 1, `"value" must be the first column`},
		{"not a language", "value,Danish name\nx,y\n", 1, "is not a language code"},
		{"language twice", "value,da,da\nx,y,z\n", 1, "is there twice"},
		{"duplicate value", "value\n" + vegaValue + "\n" + loppenValue + "\n" + vegaValue + "\n", 4, "also on line 2"},
		{"empty value", "value,da\n," + vegaName + "\n", 2, "the value is empty"},
		{"ragged row", "value,da\n" + vegaValue + "\n", 2, "wrong number of fields"},
		{"empty file", "", 0, "the file is empty"},
		{"not UTF-8", "value\n\xff\xfe\n", 0, "not UTF-8"},
		{"bad quote", "value\n\"" + vegaValue + "\n", 2, "quote"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ParseCSV(strings.NewReader(tc.in))
			var ce *CSVError
			if !errors.As(err, &ce) || !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v; want a CSVError", err)
			}
			if ce.Line != tc.line || !strings.Contains(ce.Error(), tc.msg) {
				t.Fatalf("got line %d %q; want line %d containing %q", ce.Line, ce.Error(), tc.line, tc.msg)
			}
		})
	}
}

func TestParseCSVSizeLimits(t *testing.T) {
	big := "value\n" + strings.Repeat("x", MaxCSVBytes)
	if _, _, err := ParseCSV(strings.NewReader(big)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the byte limit = %v", err)
	}
	var b strings.Builder
	b.WriteString("value\n")
	for i := 0; i <= MaxEntries; i++ {
		fmt.Fprintf(&b, "v%d\n", i)
	}
	if _, _, err := ParseCSV(strings.NewReader(b.String())); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the row limit = %v", err)
	}
}

func TestWriteCSVEscapesFormulasAndRoundTrips(t *testing.T) {
	in := []Entry{
		{Value: "=cmd|' /C calc'!A0", Names: map[string]string{"da": "+danger", "en": "@SUM(1)"}},
		{Value: "-1", Names: map[string]string{"da": "minus one"}},
		{Value: vegaValue, Names: map[string]string{"da": vegaName + ", København"}},
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, in, []string{"da", "en"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if lines[0] != "value,da,en" || len(lines) != 4 {
		t.Fatalf("csv = %q", buf.String())
	}
	for _, l := range lines[1:] {
		for _, cell := range strings.Split(l, ",") {
			cell = strings.Trim(cell, `"`)
			if cell != "" && strings.ContainsRune("=+-@", rune(cell[0])) {
				t.Errorf("cell %q starts with a formula character", cell)
			}
		}
	}
	back, locales, err := ParseCSV(&buf)
	if err != nil || strings.Join(locales, ",") != "da,en" {
		t.Fatalf("parse = %v, %v", locales, err)
	}
	if render(back) != render(in) {
		t.Fatalf("round trip:\n got %s\nwant %s", render(back), render(in))
	}
	// An empty list is only the header.
	buf.Reset()
	if err := WriteCSV(&buf, nil, []string{"da"}); err != nil || buf.String() != "value,da\n" {
		t.Fatalf("empty export = %q, %v", buf.String(), err)
	}
}
