package lists

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxCSVBytes is the largest file Import reads (US-R256).
const MaxCSVBytes = 1 << 20

// ValueColumn is the header of the value column. Every other column is a
// language code and holds the names in that language.
const ValueColumn = "value"

// ErrTooLarge is a file over MaxCSVBytes or MaxEntries rows.
var ErrTooLarge = errors.New("lists: the file is too large")

// CSVError is a file Import refuses: the line and what is wrong with it.
// Line 0 is the file as a whole.
type CSVError struct {
	Line int
	Msg  string
	// Rows are all the refused rows, when the file could be read.
	Rows []ImportRow
}

func (e *CSVError) Error() string {
	if e.Line == 0 {
		return e.Msg
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

// Is makes errors.Is(err, ErrInvalid) hold, so a bad file is a 422.
func (e *CSVError) Is(target error) bool { return target == ErrInvalid }

// Problem is why a row of a file is refused.
type Problem struct {
	// Code is what is wrong: missing, dots, value, duplicate, cells or name.
	Code string `json:"code"`
	// Line is the row that has the same value, for a duplicate.
	Line int `json:"line,omitempty"`
	// Language is the column of a name that is refused.
	Language string `json:"language,omitempty"`
	Message  string `json:"message"`
}

// Row is one row of a file as it was read.
type Row struct {
	Line  int
	Value string
	// Names has the names that are filled in; an empty cell is left out.
	Names   map[string]string
	Problem *Problem
}

// File is an import file: its language columns and its rows.
type File struct {
	Languages []string
	Rows      []Row
}

// formulaStart are the first characters a spreadsheet reads as a formula.
const formulaStart = "=+-@\t\r"

// byteOrderMark starts a UTF-8 file. Excel reads letters such as those of Danish wrong without it.
const byteOrderMark = "\uFEFF"

// ParseCSV reads an import file: UTF-8, comma or semicolon separated (whichever
// the header uses; Danish Excel writes semicolons), a header with "value" and
// one column per language. A column is one of the known languages whatever its
// case. A file that cannot be read as a whole is an error; what is wrong with a
// row is on the row. A cell Export escaped against formulas is read back as it
// was.
func ParseCSV(r io.Reader, known []string) (File, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxCSVBytes+1))
	if err != nil {
		return File{}, err
	}
	if len(data) > MaxCSVBytes {
		return File{}, ErrTooLarge
	}
	data = bytes.TrimPrefix(data, []byte(byteOrderMark))
	if !utf8.Valid(data) {
		return File{}, &CSVError{Msg: "the file is not UTF-8; save it as CSV UTF-8"}
	}
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = delimiter(data)
	cr.FieldsPerRecord = -1 // a row of another width is refused on its line
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return File{}, &CSVError{Msg: "the file is empty"}
	}
	if err != nil {
		return File{}, csvReadError(err)
	}
	var f File
	if f.Languages, err = readHeader(header, known); err != nil {
		return File{}, err
	}
	seen := map[string]int{}
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return f, nil
		}
		if err != nil {
			return File{}, csvReadError(err)
		}
		if len(f.Rows) == MaxEntries {
			return File{}, ErrTooLarge
		}
		row := readRow(rec, f.Languages)
		row.Line, _ = cr.FieldPos(0)
		if first, dup := seen[row.Value]; !dup {
			seen[row.Value] = row.Line
		} else if row.Problem == nil {
			row.Problem = &Problem{Code: "duplicate", Line: first, Message: fmt.Sprintf("the value %q is also on line %d", row.Value, first)}
		}
		f.Rows = append(f.Rows, row)
	}
}

// readRow reads one row and says what is wrong with it by itself.
func readRow(rec, languages []string) Row {
	row := Row{Value: unescape(rec[0]), Names: map[string]string{}}
	if len(rec) != len(languages)+1 {
		row.Problem = &Problem{Code: "cells", Message: fmt.Sprintf("the row has %d cells and the header has %d", len(rec), len(languages)+1)}
		return row
	}
	switch _, err := cleanValue(row.Value); {
	case row.Value == "":
		row.Problem = &Problem{Code: "missing", Message: "the value is empty"}
	case isDots(row.Value):
		row.Problem = &Problem{Code: "dots", Message: `a value cannot be "." or ".."`}
	case err != nil:
		row.Problem = &Problem{Code: "value", Message: fmt.Sprintf("the value is over %d characters or holds control characters", maxValue)}
	}
	for i, loc := range languages {
		n := unescape(rec[i+1])
		if n == "" {
			continue
		}
		row.Names[loc] = n
		if row.Problem == nil && !ValidEntryName(n) {
			row.Problem = &Problem{Code: "name", Language: loc, Message: fmt.Sprintf("the name in %s is over %d characters or holds control characters", loc, MaxName)}
		}
	}
	return row
}

func csvReadError(err error) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return &CSVError{Line: pe.Line, Msg: pe.Err.Error()}
	}
	return &CSVError{Msg: err.Error()}
}

// delimiter is ';' when the header line has more semicolons than commas.
func delimiter(data []byte) rune {
	first, _, _ := bufio.NewReader(bytes.NewReader(data)).ReadLine()
	if bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		return ';'
	}
	return ','
}

// readHeader checks the header and returns its language columns.
func readHeader(header, known []string) ([]string, error) {
	isValue := func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), ValueColumn) }
	if !isValue(header[0]) {
		if slices.ContainsFunc(header, isValue) {
			return nil, &CSVError{Line: 1, Msg: `"value" must be the first column`}
		}
		return nil, &CSVError{Line: 1, Msg: `the column "value" is missing`}
	}
	locales := []string{}
	for _, column := range header[1:] {
		loc := language(strings.TrimSpace(column), known)
		if !ValidLocale(loc) {
			return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("the column %q is not a language code such as da or en", loc)}
		}
		if slices.Contains(locales, loc) {
			return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("the column %q is there twice", loc)}
		}
		locales = append(locales, loc)
	}
	return locales, nil
}

// language is the known language a column names, else the column with its
// language part in lower case: pt-BR keeps its region as it is written.
func language(column string, known []string) string {
	if i := slices.IndexFunc(known, func(l string) bool { return strings.EqualFold(l, column) }); i >= 0 {
		return known[i]
	}
	lang, region, _ := strings.Cut(column, "-")
	return strings.TrimSuffix(strings.ToLower(lang)+"-"+region, "-")
}

// WriteCSV writes entries with a value column and a name column per language,
// in order. A cell a spreadsheet would run as a formula is escaped with a
// leading apostrophe (US-R257).
func WriteCSV(w io.Writer, entries []Entry, locales []string) error {
	if _, err := io.WriteString(w, byteOrderMark); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(append([]string{ValueColumn}, locales...)); err != nil {
		return err
	}
	row := make([]string, len(locales)+1)
	for _, e := range entries {
		row[0] = escape(e.Value)
		for i, loc := range locales {
			row[i+1] = escape(e.Names[loc])
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// isFormula reports whether s starts as a formula does, behind the apostrophes
// it may have: those are escaped too, so that one of them can be taken away.
func isFormula(s string) bool {
	s = strings.TrimLeft(s, "'")
	return s != "" && strings.ContainsRune(formulaStart, rune(s[0]))
}

func escape(s string) string {
	if isFormula(s) {
		return "'" + s
	}
	return s
}

// unescape undoes escape, so Export then Import gives the same list.
func unescape(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "'") && isFormula(s) {
		return s[1:]
	}
	return s
}
