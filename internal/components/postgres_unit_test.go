package components

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/schema"
)

// fakeRow is a pgx.Row holding one components row.
type fakeRow struct {
	id      uuid.UUID
	name    string
	kind    string
	fields  []byte
	cols    []byte
	version int
	err     error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*uuid.UUID) = r.id
	*dest[1].(*string) = r.name
	*dest[2].(*string) = r.kind
	*dest[3].(*[]byte) = r.fields
	*dest[4].(*[]byte) = r.cols
	*dest[5].(*int) = r.version
	return nil
}

func TestScanComponent(t *testing.T) {
	id := uuid.New()
	c, err := scanComponent(fakeRow{id: id, name: "post", kind: "content_type", fields: []byte(`[{"name":"title","type":"string"}]`), cols: []byte(`[]`), version: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := schema.Component{ID: id, Name: "post", Kind: schema.KindContentType, Fields: []schema.Field{str("title")}, Version: 3}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("scanned = %+v, want %+v (empty list columns read as none)", c, want)
	}
	c, err = scanComponent(fakeRow{id: id, name: "post", kind: "global", fields: []byte(`[]`), cols: []byte(`["title"]`), version: 1})
	if err != nil || !reflect.DeepEqual(c.ListColumns, []string{"title"}) {
		t.Errorf("list columns = %v, %v", c.ListColumns, err)
	}

	scanErr := errors.New("scan")
	if _, err := scanComponent(fakeRow{err: scanErr}); !errors.Is(err, scanErr) {
		t.Errorf("scan error: %v", err)
	}
	if _, err := scanComponent(fakeRow{name: "post", fields: []byte(`{`), cols: []byte(`[]`)}); err == nil {
		t.Error("bad fields decoded")
	}
	if _, err := scanComponent(fakeRow{name: "post", fields: []byte(`[]`), cols: []byte(`{`)}); err == nil {
		t.Error("bad list columns decoded")
	}
}

func TestEncode(t *testing.T) {
	f, l, err := encode(schema.Component{})
	if err != nil || string(f) != `[]` || string(l) != `[]` {
		t.Errorf("encode empty = %s, %s, %v; want [] for both", f, l, err)
	}
	f, l, err = encode(schema.Component{Fields: []schema.Field{str("t")}, ListColumns: []string{"t"}})
	if err != nil || string(f) != `[{"name":"t","type":"string"}]` || string(l) != `["t"]` {
		t.Errorf("encode = %s, %s, %v", f, l, err)
	}
	// A default that is not JSON cannot be encoded.
	if _, _, err := encode(schema.Component{Fields: []schema.Field{{Name: "t", Default: []byte(`{`)}}}); err == nil {
		t.Error("encoded a field with a broken default")
	}
}

func TestNameConflict(t *testing.T) {
	unique := &pgconn.PgError{Code: "23505"}
	if err := nameConflict(fmt.Errorf("insert: %w", unique)); !errors.Is(err, ErrNameTaken) {
		t.Errorf("unique violation = %v, want ErrNameTaken", err)
	}
	other := &pgconn.PgError{Code: "23503"}
	if err := nameConflict(other); !errors.Is(err, other) || errors.Is(err, ErrNameTaken) {
		t.Errorf("other pg error = %v, want it unchanged", err)
	}
	plain := errors.New("plain")
	if err := nameConflict(plain); !errors.Is(err, plain) || errors.Is(err, ErrNameTaken) {
		t.Errorf("plain error = %v", err)
	}
}

// rowFunc is a pgx.Row made of a function.
type rowFunc func(dest ...any) error

func (f rowFunc) Scan(dest ...any) error { return f(dest...) }

// fakeTx answers QueryRow and Exec from queues; any other pgx.Tx method is
// not used by the code under test.
type fakeTx struct {
	pgx.Tx
	rows  []pgx.Row
	execs []execResult
	sql   []string
}

type execResult struct {
	tag string
	err error
}

func (f *fakeTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	f.sql = append(f.sql, sql)
	r := f.rows[0]
	f.rows = f.rows[1:]
	return r
}

func (f *fakeTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.sql = append(f.sql, sql)
	e := f.execs[0]
	f.execs = f.execs[1:]
	return pgconn.NewCommandTag(e.tag), e.err
}

func exists(b bool) pgx.Row {
	return rowFunc(func(dest ...any) error { *dest[0].(*bool) = b; return nil })
}

func noRows() pgx.Row { return rowFunc(func(...any) error { return pgx.ErrNoRows }) }

func componentRow(name string, version int) pgx.Row {
	return fakeRow{id: uuid.New(), name: name, kind: "content_type", fields: []byte(`[]`), cols: []byte(`[]`), version: version}
}

func TestPgTx_Insert(t *testing.T) {
	ctx := context.Background()
	ftx := &fakeTx{rows: []pgx.Row{componentRow("post", 1)}}
	c, err := (&pgTx{ctx: ctx, tx: ftx}).Insert(schema.Component{Name: "post", Kind: schema.KindContentType})
	if err != nil || c.Name != "post" || c.Version != 1 {
		t.Errorf("Insert = %+v, %v", c, err)
	}
	ftx = &fakeTx{rows: []pgx.Row{fakeRow{err: &pgconn.PgError{Code: "23505"}}}}
	if _, err := (&pgTx{ctx: ctx, tx: ftx}).Insert(schema.Component{Name: "post"}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("Insert conflict = %v, want ErrNameTaken", err)
	}
	bad := schema.Component{Fields: []schema.Field{{Name: "t", Default: []byte(`{`)}}}
	if _, err := (&pgTx{ctx: ctx, tx: &fakeTx{}}).Insert(bad); err == nil {
		t.Error("Insert of an unencodable component succeeded")
	}
}

func TestPgTx_Update(t *testing.T) {
	ctx := context.Background()
	qerr := errors.New("query")
	for _, tc := range []struct {
		name string
		rows []pgx.Row
		want error
	}{
		{"updated", []pgx.Row{componentRow("post", 2)}, nil},
		{"stale", []pgx.Row{noRows(), exists(true)}, ErrStale},
		{"gone", []pgx.Row{noRows(), exists(false)}, ErrNotFound},
		{"exists check fails", []pgx.Row{noRows(), rowFunc(func(...any) error { return qerr })}, qerr},
		{"name taken", []pgx.Row{fakeRow{err: &pgconn.PgError{Code: "23505"}}}, ErrNameTaken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ftx := &fakeTx{rows: tc.rows}
			c, err := (&pgTx{ctx: ctx, tx: ftx}).Update(schema.Component{ID: uuid.New(), Name: "post"}, 1)
			if tc.want == nil {
				if err != nil || c.Version != 2 {
					t.Errorf("Update = %+v, %v", c, err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("Update = %v, want %v", err, tc.want)
			}
		})
	}
	bad := schema.Component{Fields: []schema.Field{{Name: "t", Default: []byte(`{`)}}}
	if _, err := (&pgTx{ctx: ctx, tx: &fakeTx{}}).Update(bad, 1); err == nil {
		t.Error("Update of an unencodable component succeeded")
	}
}

func TestPgTx_DeleteAndRenameType(t *testing.T) {
	ctx := context.Background()
	xerr := errors.New("exec")
	for _, tc := range []struct {
		tag  string
		err  error
		want error
	}{
		{"DELETE 1", nil, nil},
		{"DELETE 0", nil, ErrNotFound},
		{"", xerr, xerr},
	} {
		err := (&pgTx{ctx: ctx, tx: &fakeTx{execs: []execResult{{tc.tag, tc.err}}}}).Delete(uuid.New())
		if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("Delete(%q, %v) = %v, want %v", tc.tag, tc.err, err, tc.want)
		}
	}

	ftx := &fakeTx{execs: []execResult{{"UPDATE 2", nil}, {"UPDATE 1", nil}}}
	if err := (&pgTx{ctx: ctx, tx: ftx}).RenameType("post", "article"); err != nil || len(ftx.sql) != 2 {
		t.Errorf("RenameType = %v after %d statements, want documents and enabled types", err, len(ftx.sql))
	}
	for i := range 2 {
		execs := []execResult{{"UPDATE 0", nil}, {"UPDATE 0", nil}}
		execs[i].err = xerr
		if err := (&pgTx{ctx: ctx, tx: &fakeTx{execs: execs}}).RenameType("a", "b"); !errors.Is(err, xerr) {
			t.Errorf("RenameType failing statement %d = %v", i, err)
		}
	}
}
