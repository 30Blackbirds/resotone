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
	Line int    `json:"line"`
	Msg  string `json:"message"`
}

func (e *CSVError) Error() string {
	if e.Line == 0 {
		return e.Msg
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

// Is makes errors.Is(err, ErrInvalid) hold, so a bad file is a 422.
func (e *CSVError) Is(target error) bool { return target == ErrInvalid }

// formulaStart are the first characters a spreadsheet reads as a formula.
const formulaStart = "=+-@\t\r"

// ParseCSV reads an import file and returns its entries and its language
// columns: UTF-8 (a byte order mark is skipped), comma
// or semicolon separated (whichever the header uses; Danish Excel writes
// semicolons), a header with "value" and one column per language. A cell
// Export escaped against formulas is read back as it was.
func ParseCSV(r io.Reader) ([]Entry, []string, error) {
	entries, locales, err := parseCSV(r)
	if err != nil {
		return nil, nil, err
	}
	return entries, locales, nil
}

func parseCSV(r io.Reader) (out []Entry, locales []string, err error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxCSVBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > MaxCSVBytes {
		return nil, nil, ErrTooLarge
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}) // a UTF-8 byte order mark
	if !utf8.Valid(data) {
		return nil, nil, &CSVError{Msg: "the file is not UTF-8; save it as CSV UTF-8"}
	}
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = delimiter(data)
	cr.FieldsPerRecord = 0 // every row as wide as the header
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil, &CSVError{Msg: "the file is empty"}
	}
	if err != nil {
		return nil, nil, csvReadError(err)
	}
	locales, err = readHeader(header)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]int{}
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, csvReadError(err)
		}
		line, _ := cr.FieldPos(0)
		if len(out) == MaxEntries {
			return nil, nil, ErrTooLarge
		}
		e := Entry{Value: unescape(rec[0]), Names: map[string]string{}}
		for i, loc := range locales {
			if n := unescape(rec[i+1]); n != "" {
				e.Names[loc] = n
			}
		}
		if _, err := cleanValue(e.Value); err != nil {
			return nil, nil, &CSVError{Line: line, Msg: "the value is empty, too long or holds control characters"}
		}
		if first, dup := seen[e.Value]; dup {
			return nil, nil, &CSVError{Line: line, Msg: fmt.Sprintf("the value %q is also on line %d", e.Value, first)}
		}
		seen[e.Value] = line
		out = append(out, e)
	}
	return out, locales, nil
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
func readHeader(header []string) ([]string, error) {
	for i := range header {
		header[i] = strings.ToLower(strings.TrimSpace(header[i]))
	}
	if header[0] != ValueColumn {
		if slices.Contains(header, ValueColumn) {
			return nil, &CSVError{Line: 1, Msg: `"value" must be the first column`}
		}
		return nil, &CSVError{Line: 1, Msg: `the column "value" is missing`}
	}
	locales := header[1:]
	for i, loc := range locales {
		if !ValidLocale(loc) {
			return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("the column %q is not a language code such as da or en", loc)}
		}
		if slices.Contains(locales[:i], loc) {
			return nil, &CSVError{Line: 1, Msg: fmt.Sprintf("the column %q is there twice", loc)}
		}
	}
	return locales, nil
}

// WriteCSV writes entries with a value column and a name column per language,
// in order. A cell a spreadsheet would run as a formula is escaped with a
// leading apostrophe (US-R257).
func WriteCSV(w io.Writer, entries []Entry, locales []string) error {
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

func escape(s string) string {
	if s != "" && strings.ContainsRune(formulaStart, rune(s[0])) {
		return "'" + s
	}
	return s
}

// unescape undoes escape, so Export then Import gives the same list. A value
// that really starts with an apostrophe and a formula character is read
// without its apostrophe: the price of a safe export.
func unescape(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && s[0] == '\'' && strings.ContainsRune(formulaStart, rune(s[1])) {
		return s[1:]
	}
	return s
}
