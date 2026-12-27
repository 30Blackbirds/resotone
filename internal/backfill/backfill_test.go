package backfill

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/testfake"
)

type memStore struct {
	rows    map[string][]Row
	updates int
	// editBeforeUpdate simulates a save between scan and update for this row.
	editBeforeUpdate uuid.UUID
}

func (m *memStore) Scan(_ context.Context, table string, fn func(Row) error) error {
	for _, r := range m.rows[table] {
		if err := fn(r); err != nil {
			return err
		}
	}
	return nil
}

func (m *memStore) Update(_ context.Context, table string, row Row, body json.RawMessage) error {
	for i := range m.rows[table] {
		r := &m.rows[table][i]
		if r.ID != row.ID {
			continue
		}
		if r.ID == m.editBeforeUpdate {
			r.Body = json.RawMessage(`{"body":[]}`) // the editor's newer save
		}
		if string(r.Body) != string(row.Body) {
			return ErrConcurrentChange
		}
		m.updates++
		r.Body = body
	}
	return nil
}

func body(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func rows(t *testing.T) *memStore {
	tenant := uuid.New()
	html := body(t, map[string]any{"body": []any{map[string]any{
		"_type": "rich_text", "format": "html",
		"value": map[string]any{"da": "<p>" + band + "</p><img src=x onerror=alert(1)>"},
	}}})
	odd := body(t, map[string]any{"body": []any{
		map[string]any{"_type": "rich_text", "value": map[string]any{"da": map[string]any{"secret": band}, "en": "<p>ok</p>"}},
	}})
	done := body(t, map[string]any{"body": []any{map[string]any{
		"_type": "rich_text",
		"value": map[string]any{"da": []any{map[string]any{"_type": "block", "_key": "b", "children": []any{}}}},
	}}})
	return &memStore{rows: map[string][]Row{
		TableDocuments: {
			{ID: uuid.New(), TenantID: tenant, Type: "page", Body: html},
			{ID: uuid.New(), TenantID: tenant, Type: "page", Body: odd},
			{ID: uuid.New(), TenantID: tenant, Type: "page", Body: done},
			{ID: uuid.New(), TenantID: tenant, Type: "retired-type", Body: html},
		},
		TableDrafts: {
			{ID: uuid.New(), TenantID: tenant, Type: "page", Body: html},
			{ID: uuid.New(), TenantID: tenant, Type: "page", Body: []byte(`"not an object"`)},
		},
	}}
}

var band = testfake.Band(0).Name

func run(t *testing.T, st *memStore, apply bool) []Report {
	t.Helper()
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatal(err)
	}
	reps, err := Run(context.Background(), st, schema.Static{R: reg}, apply)
	if err != nil {
		t.Fatal(err)
	}
	for _, rep := range reps {
		if rep.Unchanged+rep.Changed+rep.SkippedConcurrent+rep.UnknownType+rep.Invalid != rep.Scanned {
			t.Errorf("%s: the counts do not add up: %+v", rep.Table, rep)
		}
	}
	return reps
}

func TestDryRunCountsAndWritesNothing(t *testing.T) {
	st := rows(t)
	before := string(st.rows[TableDocuments][0].Body)
	reps := run(t, st, false)
	if st.updates != 0 || string(st.rows[TableDocuments][0].Body) != before {
		t.Fatalf("dry-run wrote: %d updates", st.updates)
	}
	docs, drafts := reps[0], reps[1]
	if docs.Scanned != 4 || docs.Changed != 2 || docs.Unreadable != 1 || docs.Unchanged != 1 || docs.UnknownType != 1 {
		t.Errorf("documents report = %+v", docs)
	}
	if drafts.Scanned != 2 || drafts.Changed != 1 || drafts.Invalid != 1 {
		t.Errorf("drafts report = %+v", drafts)
	}
	// The report names rows and paths, never what they hold.
	found := strings.Join(append(docs.Findings, drafts.Findings...), "\n")
	for _, want := range []string{
		st.rows[TableDocuments][0].ID.String() + " body[0].value.da converted",
		st.rows[TableDocuments][1].ID.String() + " body[0].value.da unreadable",
		st.rows[TableDocuments][3].ID.String() + ` unknown type "retired-type"`,
		st.rows[TableDrafts][1].ID.String() + " invalid body",
	} {
		if !strings.Contains(found, want) {
			t.Errorf("findings lack %q:\n%s", want, found)
		}
	}
	if strings.Contains(found, band) || strings.Contains(found, "onerror") || strings.Contains(found, "secret") {
		t.Errorf("findings hold content:\n%s", found)
	}
}

func TestApplyConvertsAndIsIdempotent(t *testing.T) {
	st := rows(t)
	untouched := []string{string(st.rows[TableDocuments][2].Body), string(st.rows[TableDocuments][3].Body)}
	run(t, st, true)
	if st.updates != 3 {
		t.Errorf("updates = %d, want 3 (2 documents + 1 draft)", st.updates)
	}
	for _, r := range []Row{st.rows[TableDocuments][0], st.rows[TableDrafts][0]} {
		if s := string(r.Body); strings.Contains(s, "onerror") || strings.Contains(s, "<p>") || !strings.Contains(s, band) || !strings.Contains(s, "portable_text") {
			t.Errorf("after apply: %s", s)
		}
	}
	if s := string(st.rows[TableDocuments][1].Body); !strings.Contains(s, `{"secret":`) {
		t.Errorf("a value it cannot read was changed: %s", s)
	}
	if string(st.rows[TableDocuments][2].Body) != untouched[0] || string(st.rows[TableDocuments][3].Body) != untouched[1] {
		t.Error("a row with nothing to convert was rewritten")
	}
	st.updates = 0
	reps := run(t, st, true)
	if st.updates != 0 || reps[0].Changed != 0 || reps[1].Changed != 0 {
		t.Errorf("second run changed rows: updates=%d reports=%+v", st.updates, reps)
	}
}

// A save between scan and update wins: the row is skipped and counted, and the
// editor's newer body is NOT overwritten with the older one converted.
func TestApplySkipsRowChangedSinceScan(t *testing.T) {
	st := rows(t)
	edited := st.rows[TableDocuments][0].ID
	st.editBeforeUpdate = edited
	docs := run(t, st, true)[0]
	if string(st.rows[TableDocuments][0].Body) != `{"body":[]}` {
		t.Errorf("editor's save was overwritten: %s", st.rows[TableDocuments][0].Body)
	}
	if docs.SkippedConcurrent != 1 || docs.Changed != 1 {
		t.Errorf("documents report = %+v, want 1 skipped + 1 changed", docs)
	}
	if !strings.Contains(strings.Join(docs.Findings, "\n"), edited.String()+" skipped: changed since scan") {
		t.Errorf("findings = %v", docs.Findings)
	}
}

type slugStore []SlugRow

func (s slugStore) ScanSlugs(_ context.Context, fn func(SlugRow) error) error {
	for _, r := range s {
		if err := fn(r); err != nil {
			return err
		}
	}
	return nil
}

func TestAuditSlugsCountsInvalidOnly(t *testing.T) {
	valid := func(s string) bool { return s == "ok-slug" }
	rep, err := AuditSlugs(context.Background(), slugStore{
		{ID: uuid.New(), Slug: "ok-slug"}, {ID: uuid.New(), Slug: "/evil.example"}, {ID: uuid.New(), Slug: `\\evil`},
	}, valid)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scanned != 3 || rep.Invalid != 2 || len(rep.Findings) != 2 {
		t.Errorf("report = %+v", rep)
	}
	if !strings.Contains(strings.Join(rep.Findings, "\n"), `"/evil.example"`) {
		t.Errorf("findings = %v", rep.Findings)
	}
}
