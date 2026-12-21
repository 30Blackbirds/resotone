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
}

func (f *bodiesTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	for table, row := range f.rows {
		if strings.Contains(sql, "from resonans_app."+table+" ") {
			return &bodiesRows{row: row}, nil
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
	*dest[3].(*bool) = r.row[3].(bool)
	*dest[4].(*json.RawMessage) = r.row[4].(json.RawMessage)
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
	err := (&pgTx{ctx: context.Background(), tx: tx}).Bodies(func(b content.Body) (json.RawMessage, bool, error) {
		seen = append(seen, b)
		return json.RawMessage(`{"x":1}`), true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 || seen[0].History || seen[0].Draft || !seen[1].History || !seen[2].Draft {
		t.Fatalf("seen = %+v", seen)
	}
	want := []string{"update resonans_app.documents ", "update resonans_app.document_versions ", "update resonans_app.document_drafts set body = $2 where document_id = $1"}
	if len(tx.writes) != len(want) {
		t.Fatalf("writes = %q", tx.writes)
	}
	for i, w := range want {
		if !strings.HasPrefix(tx.writes[i], w) {
			t.Errorf("write %d = %q, want %q", i, tx.writes[i], w)
		}
	}
}
