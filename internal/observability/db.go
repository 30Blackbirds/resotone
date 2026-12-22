package observability

import (
	"strings"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
)

// InstrumentPool gives a pool config database client spans: named after the
// SQL operation and table ("SELECT documents"), with the statement text but
// never its parameters.
func InstrumentPool(cfg *pgxpool.Config) {
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithSpanNameFunc(SQLSpanName))
}

// RecordPoolStats reports the pool's db.client.connection.* metrics. A failure
// to register them goes to the OpenTelemetry error handler: the pool works
// without its metrics.
func RecordPoolStats(pool *pgxpool.Pool) {
	if err := otelpgx.RecordStats(pool); err != nil {
		otel.Handle(err)
	}
}

// SQLSpanName is the low-cardinality name of a statement: its operation and
// the first table it names, without schema ("SELECT documents"), or the
// operation alone.
func SQLSpanName(stmt string) string {
	fields := strings.Fields(stmt)
	if len(fields) == 0 {
		return "SQL"
	}
	op := strings.ToUpper(fields[0])
	if op == "UPDATE" && len(fields) > 1 {
		if t := tableName(fields[1]); t != "" {
			return op + " " + t
		}
	}
	for i := 1; i < len(fields)-1; i++ {
		switch strings.ToUpper(fields[i]) {
		case "FROM", "INTO", "UPDATE", "JOIN":
			if t := tableName(fields[i+1]); t != "" {
				return op + " " + t
			}
		}
	}
	return op
}

func tableName(f string) string {
	if strings.HasPrefix(f, "(") { // a subquery, not a table
		return ""
	}
	f = strings.Trim(f, `"),;`)
	if i := strings.LastIndexByte(f, '.'); i >= 0 {
		f = f[i+1:]
	}
	f = strings.Trim(f, `"`)
	for _, r := range f {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return ""
		}
	}
	return f
}
