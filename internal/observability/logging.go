package observability

import (
	"context"
	"io"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// traceHandler adds the active span's trace_id and span_id (hex, as in the
// W3C traceparent header) to every record written inside a span, so a stdout
// line leads to its trace.
type traceHandler struct{ next slog.Handler }

func (h traceHandler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r = r.Clone()
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.next.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceHandler{next: h.next.WithAttrs(attrs)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{next: h.next.WithGroup(name)}
}

// NewStdoutHandler is the JSON handler every process logs through: scrubbed of
// personal data, and with trace_id/span_id on each line written inside a span.
func NewStdoutHandler(w io.Writer, level slog.Leveler) slog.Handler {
	return ScrubLogs(traceHandler{next: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})})
}
