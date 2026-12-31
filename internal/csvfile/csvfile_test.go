package csvfile

import (
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// US-R257, US-R346: no cell starts as a formula does, and what was escaped can
// be read back.
func TestWriterEscapesFormulas(t *testing.T) {
	band := testfake.Band(0).Name
	for in, want := range map[string]string{
		"=1+1": "'=1+1", "+1": "'+1", "-1": "'-1", "@SUM(1)": "'@SUM(1)", "\tx": "'\tx", "\rx": "'\rx",
		"'=1": "''=1", "''@x": "'''@x",
		"'n Roll": "'n Roll", "'": "'", "": "", band: band, "a=1": "a=1", "a,\"b\"\nc": "a,\"b\"\nc",
	} {
		var b strings.Builder
		w, err := NewWriter(&b, "cell", "next")
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(w.Write(in, band), w.Flush()); err != nil {
			t.Fatal(err)
		}
		body, marked := strings.CutPrefix(b.String(), ByteOrderMark)
		rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
		if err != nil || !marked || len(rows) != 2 || rows[0][0] != "cell" || rows[1][0] != want || rows[1][1] != band {
			t.Errorf("%q is written %q, %v; want the cell %q", in, b.String(), err, want)
			continue
		}
		if back := Unescape(rows[1][0]); back != in {
			t.Errorf("%q is read back as %q", in, back)
		}
	}
}

type fullDisk struct{ room int }

var errFull = errors.New("full")

func (d *fullDisk) Write(p []byte) (int, error) {
	if d.room -= len(p); d.room < 0 {
		return 0, errFull
	}
	return len(p), nil
}

func TestWriterReportsAFailure(t *testing.T) {
	if _, err := NewWriter(&fullDisk{}, "cell"); !errors.Is(err, errFull) {
		t.Errorf("the mark = %v", err)
	}
	w, err := NewWriter(&fullDisk{room: len(ByteOrderMark)}, "cell")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); !errors.Is(err, errFull) {
		t.Errorf("the rows = %v", err)
	}
}
