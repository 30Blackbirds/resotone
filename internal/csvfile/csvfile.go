// Package csvfile is how the server writes a CSV file that people open in a
// spreadsheet: UTF-8 that Excel reads as such, and no cell that is run as a
// formula (US-R257, US-R346).
package csvfile

import (
	"encoding/csv"
	"io"
	"strings"
)

// ContentType is the media type of a file Writer wrote.
const ContentType = "text/csv; charset=utf-8"

// ByteOrderMark starts a UTF-8 file. Excel reads letters such as those of Danish wrong without it.
const ByteOrderMark = "\uFEFF"

// formulaStart are the first characters a spreadsheet reads as a formula.
const formulaStart = "=+-@\t\r"

// Writer writes one file, row by row.
type Writer struct{ csv *csv.Writer }

// NewWriter begins a file with its header.
func NewWriter(w io.Writer, header ...string) (*Writer, error) {
	if _, err := io.WriteString(w, ByteOrderMark); err != nil {
		return nil, err
	}
	out := &Writer{csv: csv.NewWriter(w)}
	return out, out.Write(header...)
}

// Write adds a row. A cell a spreadsheet would run as a formula is escaped with
// a leading apostrophe.
func (w *Writer) Write(cells ...string) error {
	row := make([]string, len(cells))
	for i, c := range cells {
		row[i] = escape(c)
	}
	return w.csv.Write(row)
}

// Flush sends on the rows written so far, and is needed after the last one.
func (w *Writer) Flush() error {
	w.csv.Flush()
	return w.csv.Error()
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

// Unescape is what a cell held before Write escaped it, without the spaces
// around it.
func Unescape(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "'") && isFormula(s) {
		return s[1:]
	}
	return s
}
