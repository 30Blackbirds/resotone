// Package backfill rewrites rich text that was stored before 5.0, as HTML or
// plain text, as Portable Text (schema.Registry.ReadRichText): the documents,
// those in the bin too, and the drafts, which is also what a planned version
// publishes. History is left as it was: a version is converted when it is shown
// or restored.
//
// The server reads an older value the same way, so what a site gets does not
// depend on whether this has run.
//
// Dry-run is the default and writes nothing; it reports what apply WOULD do.
// Apply writes only rows that hold an older value, so it is idempotent: a second
// run reports 0 changed.
package backfill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

// ErrConcurrentChange is returned by Store.Update when the row no longer holds
// the scanned body: someone saved in between. The row is skipped, not written.
var ErrConcurrentChange = errors.New("backfill: row changed since scan")

// Tables in scan order.
const (
	TableDocuments = "documents"
	TableDrafts    = "document_drafts"
)

// Row is one stored body.
type Row struct {
	ID       uuid.UUID // the document's, also for a draft
	TenantID uuid.UUID
	Type     string // doc-type (drafts: the document's)
	Body     json.RawMessage
}

// Store is what the backfill needs from the database.
type Store interface {
	// Scan calls fn for every row of table, across all tenants.
	Scan(ctx context.Context, table string, fn func(Row) error) error
	// Update replaces one row's body, scoped to its tenant, ONLY if the row still
	// holds row.Body; otherwise it returns ErrConcurrentChange and writes nothing.
	Update(ctx context.Context, table string, row Row, body json.RawMessage) error
}

// Report counts per table. Every scanned row is in exactly one of Unchanged,
// Changed, SkippedConcurrent, UnknownType and Invalid. Unreadable is beside
// them: such a row may also hold values that were converted.
type Report struct {
	Table     string
	Scanned   int
	Unchanged int
	Changed   int // would be (dry-run) / was (apply) rewritten
	// SkippedConcurrent (apply only): changed since the scan, so not written.
	// The next run converts it if it still has to be.
	SkippedConcurrent int
	// Unreadable: rows with a rich text that is neither text, HTML nor valid
	// Portable Text. The value is left as it is; a person has to look at it.
	Unreadable  int
	UnknownType int // doc-type no longer in the project: left untouched
	Invalid     int // body is not a JSON object: left untouched
	// Findings are "<row id> <path> <what>": ids and paths only, never content.
	Findings []string
}

func (r *Report) find(id uuid.UUID, format string, args ...any) {
	r.Findings = append(r.Findings, id.String()+" "+fmt.Sprintf(format, args...))
}

// Run goes through both tables. With apply=false nothing is written. Each row is
// read against its own project's content model.
func Run(ctx context.Context, st Store, src schema.Source, apply bool) ([]Report, error) {
	var out []Report
	for _, table := range []string{TableDocuments, TableDrafts} {
		rep := Report{Table: table}
		err := st.Scan(ctx, table, func(row Row) error {
			return rep.row(ctx, st, src, row, apply)
		})
		if err != nil {
			return out, err
		}
		sort.Strings(rep.Findings)
		out = append(out, rep)
	}
	return out, nil
}

func (r *Report) row(ctx context.Context, st Store, src schema.Source, row Row, apply bool) error {
	r.Scanned++
	reg, err := src.Registry(ctx, row.TenantID)
	if err != nil {
		return fmt.Errorf("backfill: content model of %s: %w", row.TenantID, err)
	}
	if _, known := reg.DocType(row.Type); !known {
		r.UnknownType++
		r.find(row.ID, "unknown type %q", row.Type)
		return nil
	}
	res, err := reg.ReadRichText(row.Type, row.Body)
	if err != nil {
		r.Invalid++
		r.find(row.ID, "invalid body")
		return nil
	}
	if len(res.Unreadable) > 0 {
		r.Unreadable++
		for _, p := range res.Unreadable {
			r.find(row.ID, "%s unreadable", p)
		}
	}
	if !res.Changed {
		r.Unchanged++
		return nil
	}
	if apply {
		err := st.Update(ctx, r.Table, row, res.Body)
		if errors.Is(err, ErrConcurrentChange) {
			r.SkippedConcurrent++
			r.find(row.ID, "skipped: changed since scan")
			return nil
		}
		if err != nil {
			return fmt.Errorf("backfill: update %s %s: %w", r.Table, row.ID, err)
		}
	}
	r.Changed++
	for _, p := range res.Converted {
		r.find(row.ID, "%s converted", p)
	}
	return nil
}

// SlugRow is one document's slug.
type SlugRow struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Type     string
	Slug     string
}

// SlugScanner lists every document's slug across tenants.
type SlugScanner interface {
	ScanSlugs(ctx context.Context, fn func(SlugRow) error) error
}

// SlugReport counts slugs that the API now rejects at create
// (content.ValidSlug). Read-only: nothing is renamed, because a slug is part of
// a public URL and changing it is an editorial decision, not a cleanup.
type SlugReport struct {
	Scanned  int
	Invalid  int
	Findings []string // "<id> <tenant> <type> <quoted slug>"
}

// AuditSlugs reports invalid slugs.
func AuditSlugs(ctx context.Context, sc SlugScanner, valid func(string) bool) (SlugReport, error) {
	var rep SlugReport
	err := sc.ScanSlugs(ctx, func(r SlugRow) error {
		rep.Scanned++
		if !valid(r.Slug) {
			rep.Invalid++
			rep.Findings = append(rep.Findings, fmt.Sprintf("%s %s %s %q", r.ID, r.TenantID, r.Type, r.Slug))
		}
		return nil
	})
	sort.Strings(rep.Findings)
	return rep, err
}
