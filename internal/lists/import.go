package lists

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
)

// What a file does to a list (US-R256). The check that is shown first and the
// import that follows are the same code, and the import names the check, so the
// two cannot disagree.

// RowStatus is what an import does with a row.
type RowStatus string

const (
	RowNew       RowStatus = "new"
	RowChanged   RowStatus = "changed"
	RowUnchanged RowStatus = "unchanged"
	RowRefused   RowStatus = "refused"
)

// ImportRow is a row of a file and what an import does with it.
type ImportRow struct {
	Line   int       `json:"line"`
	Status RowStatus `json:"status"`
	Value  string    `json:"value"`
	// Names are the names in the file, by language; an empty cell is left out,
	// and keeps the name the value has.
	Names map[string]string `json:"names"`
	// Was are the names the value has in the file's languages.
	Was     map[string]string `json:"was,omitempty"`
	Problem *Problem          `json:"problem,omitempty"`
}

// ImportResult is what an import did, or would do.
type ImportResult struct {
	Added int `json:"added"`
	// Updated are the values that get another name.
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
}

// ImportCheck says what a file does to a list, row by row. Nothing is stored.
type ImportCheck struct {
	ImportResult
	Refused int `json:"refused"`
	// Languages are the file's columns.
	Languages []string    `json:"languages"`
	Rows      []ImportRow `json:"rows"`
	// Confirm stands for exactly these additions and changes; empty when a row
	// is refused. An import that names it is refused when the list changed so
	// that the file would do something else.
	Confirm string `json:"confirm"`
}

// CheckChangedError refuses an import of a file that would do something else to
// the list than the check it names.
type CheckChangedError struct{ Check ImportCheck }

func (e *CheckChangedError) Error() string {
	return "the list changed since the file was checked"
}

// check holds a file against the entries the list has.
func check(f File, have []Entry) (ImportCheck, error) {
	c := ImportCheck{Languages: f.Languages, Rows: make([]ImportRow, 0, len(f.Rows))}
	entries := make(map[string]Entry, len(have))
	for _, e := range have {
		entries[e.Value] = e
	}
	sum := sha256.New()
	for _, r := range f.Rows {
		row := ImportRow{Line: r.Line, Value: r.Value, Names: r.Names, Problem: r.Problem}
		was, known := entries[r.Value]
		switch {
		case r.Problem != nil:
			row.Status = RowRefused
			c.Refused++
		case !known:
			row.Status = RowNew
			c.Added++
		default:
			row.Was = inLanguages(was.Names, f.Languages)
			row.Status = RowUnchanged
			for loc, n := range r.Names {
				if was.Names[loc] != n {
					row.Status = RowChanged
				}
			}
			if row.Status == RowChanged {
				c.Updated++
			} else {
				c.Unchanged++
			}
		}
		c.Rows = append(c.Rows, row)
		if row.Status == RowNew || row.Status == RowChanged {
			// JSON writes a map in the order of its keys.
			said, err := json.Marshal([]any{row.Value, row.Status, row.Names, row.Was})
			if err != nil {
				return c, fmt.Errorf("lists: sign the check: %w", err)
			}
			sum.Write(said)
		}
	}
	if n := len(have) + c.Added; n > MaxEntries {
		return c, &CSVError{Msg: fmt.Sprintf("a list holds at most %d values, and this file would make it %d", MaxEntries, n)}
	}
	if c.Refused == 0 {
		c.Confirm = hex.EncodeToString(sum.Sum(nil))
	}
	return c, nil
}

func inLanguages(names map[string]string, languages []string) map[string]string {
	out := map[string]string{}
	for _, loc := range languages {
		if n := names[loc]; n != "" {
			out[loc] = n
		}
	}
	return out
}

// refusal is the error of a file with refused rows: the first of them, and all.
func (c ImportCheck) refusal() error {
	var e *CSVError
	for _, r := range c.Rows {
		if r.Problem == nil {
			continue
		}
		if e == nil {
			e = &CSVError{Line: r.Line, Msg: r.Problem.Message}
		}
		e.Rows = append(e.Rows, r)
	}
	if e == nil {
		return nil
	}
	return e
}

// puts are the entries an import stores: the new ones, and the changed ones
// with the names they keep.
func (c ImportCheck) puts(have []Entry) []Entry {
	names := make(map[string]map[string]string, len(have))
	for _, e := range have {
		names[e.Value] = e.Names
	}
	out := make([]Entry, 0, c.Added+c.Updated)
	for _, r := range c.Rows {
		if r.Status != RowNew && r.Status != RowChanged {
			continue
		}
		all := maps.Clone(names[r.Value])
		if all == nil {
			all = map[string]string{}
		}
		maps.Copy(all, r.Names)
		out = append(out, Entry{Value: r.Value, Names: all})
	}
	return out
}
