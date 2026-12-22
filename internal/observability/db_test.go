package observability

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSQLSpanName(t *testing.T) {
	for stmt, want := range map[string]string{
		"":      "SQL",
		"begin": "BEGIN",
		"select set_config('app.tenant', $1, true)":                          "SELECT",
		"select id, body\n  from resonans_app.documents where id = $1":       "SELECT documents",
		`INSERT INTO "resonans_app"."assets" (id) VALUES ($1)`:               "INSERT assets",
		"update resonans_app.documents set body = $2 from x where id = $1":   "UPDATE documents",
		"delete from resonans_app.webhook_deliveries where id = $1":          "DELETE webhook_deliveries",
		"select * from (select 1) s":                                         "SELECT",
		"with d as (select 1) select * from d join resonans_app.tags t on 1": "WITH d",
	} {
		if got := SQLSpanName(stmt); got != want {
			t.Errorf("SQLSpanName(%q) = %q; want %q", stmt, got, want)
		}
	}
}

func TestInstrumentPoolSetsATracer(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://u@localhost/db")
	if err != nil {
		t.Fatal(err)
	}
	InstrumentPool(cfg)
	if cfg.ConnConfig.Tracer == nil {
		t.Fatal("no tracer on the pool config")
	}
}
