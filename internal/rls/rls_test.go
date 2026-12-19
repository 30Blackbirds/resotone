package rls

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestValues(t *testing.T) {
	got, err := Values([]string{"app.org_id", "o", "app.tenant_id", "p"})
	if err != nil || len(got) != len(Settings) {
		t.Fatalf("Values = %v, %v", got, err)
	}
	for i, name := range Settings {
		want := map[string]string{"app.org_id": "o", "app.tenant_id": "p"}[name]
		if got[i] != want {
			t.Errorf("%s = %q, want %q", name, got[i], want)
		}
	}
	if _, err := Values([]string{"app.org"}); err == nil {
		t.Error("an odd list was accepted")
	}
	if _, err := Values([]string{"app.orgid", "o"}); err == nil {
		t.Error("an unknown setting was accepted")
	}
}

type fakeTx struct {
	args []any
	err  error
}

func (f *fakeTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f.args = args
	return pgconn.CommandTag{}, f.err
}

func TestSet(t *testing.T) {
	tx := &fakeTx{}
	if err := Set(context.Background(), tx, "app.auth", "on"); err != nil {
		t.Fatal(err)
	}
	if v := tx.args[1].([]string); v[slices.Index(Settings, "app.auth")] != "on" || v[0] != "" {
		t.Errorf("values = %v", v)
	}
	if err := Set(context.Background(), tx, "app.nope", "x"); err == nil {
		t.Error("an unknown setting was set")
	}
	boom := errors.New("boom")
	if err := Set(context.Background(), &fakeTx{err: boom}, "app.auth", "on"); !errors.Is(err, boom) {
		t.Errorf("Set = %v, want the database's error", err)
	}
}
