package components

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/content"
)

// bodiesTx answers each body query with one row and records the writes.
type bodiesTx struct {
	pgx.Tx
	rows   map[string][]any // a FROM table → its one row
	writes []string
	reads  []string
}

func (f *bodiesTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	f.reads = append(f.reads, sql)
	for table, row := range f.rows {
		if strings.Contains(sql, "from resonans_app."+table+" ") {
			return &bodiesRows{from: "resonans_app." + table, row: row}, nil
		}
	}
	return &bodiesRows{}, nil
}

func (f *bodiesTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.writes = append(f.writes, sql)
	return pgconn.CommandTag{}, nil
}

type bodiesRows struct {
	pgx.Rows
	from string
	row  []any
	done bool
}

func (r *bodiesRows) Next() bool {
	if r.done || r.row == nil {
		return false
	}
	r.done = true
	return true
}

func (r *bodiesRows) Scan(dest ...any) error {
	*dest[0].(*uuid.UUID) = r.row[0].(uuid.UUID)
	*dest[1].(*uuid.UUID) = r.row[1].(uuid.UUID)
	*dest[2].(*string) = r.row[2].(string)
	*dest[3].(*string) = "A title"
	*dest[4].(*string) = "an-address"
	*dest[5].(*bool) = strings.HasSuffix(r.from, ".documents")
	*dest[6].(*bool) = r.row[3].(bool)
	*dest[7].(*json.RawMessage) = r.row[4].(json.RawMessage)
	return nil
}

func (r *bodiesRows) Close()     {}
func (r *bodiesRows) Err() error { return nil }

// Each kind of body is written back to its own table: a draft to
// document_drafts by its document, so a rename reaches unpublished changes.
func TestPgBodiesWritesEachBodyToItsTable(t *testing.T) {
	doc := uuid.New()
	row := func(id uuid.UUID) []any { return []any{id, doc, "page", false, json.RawMessage(`{}`)} }
	tx := &bodiesTx{rows: map[string][]any{
		"documents":         row(doc),
		"document_versions": row(uuid.New()),
		"document_drafts":   row(doc),
	}}
	var seen []content.Body
	err := (&pgTx{ctx: context.Background(), tx: tx}).Bodies(true, func(b content.Body) (json.RawMessage, bool, error) {
		seen = append(seen, b)
		return json.RawMessage(`{"x":1}`), true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 || seen[0].History || seen[0].Draft || !seen[1].Draft || !seen[2].History || !seen[0].Published {
		t.Fatalf("seen = %+v", seen)
	}
	want := []string{"update resonans_app.documents ", "update resonans_app.document_drafts ", "update resonans_app.document_versions "}
	if len(tx.writes) != len(want) {
		t.Fatalf("writes = %q", tx.writes)
	}
	for i, w := range want {
		if !strings.HasPrefix(tx.writes[i], w) {
			t.Errorf("write %d = %q, want %q", i, tx.writes[i], w)
		}
	}
}

// What is asked while someone works on the Components screen never reads the
// history, which holds every version of every document, and counting where the
// components are used reads no body at all.
func TestPgUsageAndValuesLeaveTheHistoryAlone(t *testing.T) {
	row := []any{uuid.New(), uuid.New(), "page", false, json.RawMessage(`{"title":"x"}`)}
	tx := &bodiesTx{rows: map[string][]any{"documents": row, "document_versions": row, "document_drafts": row}}
	st := &pgTx{ctx: context.Background(), tx: tx}
	var seen []content.Body
	if err := st.Current("page", func(b content.Body) error { seen = append(seen, b); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0].Draft || !seen[1].Draft {
		t.Errorf("Current saw %+v, want the document and its draft", seen)
	}
	for _, sql := range tx.reads {
		if strings.Contains(sql, "document_versions") {
			t.Errorf("read the history: %s", sql)
		}
	}
}
