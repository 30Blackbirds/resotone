package lists

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/csvfile"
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
			got, err := ParseCSV(strings.NewReader(tc.in), nil)
			if err != nil {
				t.Fatal(err)
			}
			if s := render(got.entries(t)); s != tc.want {
				t.Fatalf("got %q; want %q", s, tc.want)
			}
		})
	}
}

// entries are the file's rows, none of which may be refused.
func (f File) entries(t *testing.T) []Entry {
	t.Helper()
	out := []Entry{}
	for _, r := range f.Rows {
		if r.Problem != nil {
			t.Errorf("line %d is refused: %+v", r.Line, r.Problem)
		}
		out = append(out, Entry{Value: r.Value, Names: r.Names})
	}
	return out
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
		{"empty file", "", 0, "the file is empty"},
		{"not UTF-8", "value\n\xff\xfe\n", 0, "not UTF-8"},
		{"bad quote", "value\n\"" + vegaValue + "\n", 2, "quote"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseCSV(strings.NewReader(tc.in), nil)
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
	if _, err := ParseCSV(strings.NewReader(big), nil); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the byte limit = %v", err)
	}
	var b strings.Builder
	b.WriteString("value\n")
	for i := 0; i <= MaxEntries; i++ {
		fmt.Fprintf(&b, "v%d\n", i)
	}
	if _, err := ParseCSV(strings.NewReader(b.String()), nil); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the row limit = %v", err)
	}
}

func TestWriteCSVEscapesFormulasAndRoundTrips(t *testing.T) {
	in := []Entry{
		{Value: "=cmd|' /C calc'!A0", Names: map[string]string{"da": "+danger", "en": "@SUM(1)"}},
		{Value: "-1", Names: map[string]string{"da": "minus one"}},
		{Value: "'=1", Names: map[string]string{"da": "''@x", "en": "'n Roll"}},
		{Value: vegaValue, Names: map[string]string{"da": vegaName + ", København"}},
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, in, []string{"da", "en"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if lines[0] != csvfile.ByteOrderMark+"value,da,en" || len(lines) != 5 {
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
	back, err := ParseCSV(&buf, nil)
	if err != nil || strings.Join(back.Languages, ",") != "da,en" {
		t.Fatalf("parse = %v, %v", back.Languages, err)
	}
	if got := render(back.entries(t)); got != render(in) {
		t.Fatalf("round trip:\n got %s\nwant %s", got, render(in))
	}
	// An empty list is only the header.
	buf.Reset()
	if err := WriteCSV(&buf, nil, []string{"da"}); err != nil || buf.String() != csvfile.ByteOrderMark+"value,da\n" {
		t.Fatalf("empty export = %q, %v", buf.String(), err)
	}
}

// US-R256: every row that is wrong is named, with its line in the file and what
// is wrong, and the others are read.
func TestParseCSVNamesEveryRefusedRow(t *testing.T) {
	long := strings.Repeat("x", maxValue+1)
	f, err := ParseCSV(strings.NewReader("value,da\n"+
		vegaValue+",\"over\ntwo lines\"\n"+
		","+vegaName+"\n"+
		".,x\n"+
		"..,x\n"+
		loppenValue+"\n"+
		vegaValue+",again\n"+
		long+",x\n"+
		"ok,"+long+"\n"+
		rustValue+","+rustName+"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	type refused struct {
		line     int
		code     string
		first    int
		language string
	}
	var got []refused
	for _, r := range f.Rows {
		if r.Problem != nil {
			got = append(got, refused{r.Line, r.Problem.Code, r.Problem.Line, r.Problem.Language})
			if r.Problem.Message == "" {
				t.Errorf("line %d says nothing", r.Line)
			}
		}
	}
	want := []refused{{2, "name", 0, "da"}, {4, "missing", 0, ""}, {5, "dots", 0, ""}, {6, "dots", 0, ""}, {7, "cells", 0, ""}, {8, "duplicate", 2, ""}, {9, "value", 0, ""}, {10, "name", 0, "da"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("refused = %v\n   want = %v", got, want)
	}
	if len(f.Rows) != 9 || f.Rows[8].Names["da"] != rustName {
		t.Errorf("rows = %+v", f.Rows)
	}
}

// A column is the project's language whatever its case, and one the project
// does not have keeps its region as it is written.
func TestParseCSVKeepsRegionLanguages(t *testing.T) {
	for in, want := range map[string]string{
		"pt-BR": "pt-BR", "PT-br": "pt-BR", "Da": "da", "EN-GB": "en-GB", "zh-Hant-TW": "zh-Hant-TW",
	} {
		f, err := ParseCSV(strings.NewReader("value,"+in+"\nx,y\n"), []string{"da", "pt-BR"})
		if err != nil || f.Languages[0] != want {
			t.Errorf("%s = %v, %v; want %s", in, f.Languages, err, want)
		}
	}
	if _, err := ParseCSV(strings.NewReader("value,pt-br,pt-BR\nx,y,z\n"), []string{"pt-BR"}); err == nil {
		t.Error("one language in two columns was read")
	}
}
