package observability

import (
	"context"
	"log/slog"
	"net/url"
	"regexp"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// Personal data and secrets never leave the process on a span or a log line:
// no email address, token, password, cookie, Authorization header, client
// address or query string. Opaque ids (a tenant or user UUID) are allowed.

const redacted = "[redacted]"

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)
	// A token in a URL or a message ("?token=...", "access_token=...").
	tokenParam = regexp.MustCompile(`(?i)\b([a-z_]*token|code|key|secret|password)=[^&\s"']+`)
	// A bearer credential written out in a message.
	bearerPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9\-._~+/]+=*`)
	// An API key or a webhook secret of Resotone's own, whole or cut short,
	// wherever it stands.
	apiKeyPattern = regexp.MustCompile(`(rsk|rk_pub|rk_prv|rws)_[A-Za-z0-9_\-]{8,}`)
)

// sensitiveKeys are attribute and log keys whose last segment names a secret or
// personal data, whatever their prefix: "email", "user.email",
// "app.person_email", "http.request.header.authorization" and so on.
var sensitiveKeys = map[string]bool{
	"email": true, "token": true, "password": true, "secret": true,
	"authorization": true, "cookie": true, "set-cookie": true,
}

// droppedKeys are span attributes the HTTP and database instrumentation may
// set that carry personal data or secrets as a whole.
var droppedKeys = map[string]bool{
	"client.address":       true,
	"network.peer.address": true,
	"url.query":            true,
	"user.email":           true,
	"user.name":            true,
	"user.full_name":       true,
}

// SensitiveKey reports whether a span attribute or log key holds personal data
// or a secret by its name alone.
func SensitiveKey(key string) bool {
	k := strings.ToLower(key)
	if droppedKeys[k] || strings.HasPrefix(k, "db.query.parameter.") {
		return true
	}
	if strings.HasPrefix(k, "user.") && k != "user.id" {
		return true
	}
	last := k
	if i := strings.LastIndexAny(k, "._"); i >= 0 {
		last = k[i+1:]
	}
	return sensitiveKeys[last]
}

// MaskString replaces email addresses, bearer credentials, API keys and token
// query parameters inside free text.
func MaskString(s string) string {
	if s == "" {
		return s
	}
	if strings.Contains(s, "@") {
		s = emailPattern.ReplaceAllString(s, "[email]")
	}
	if strings.Contains(s, "=") {
		s = tokenParam.ReplaceAllString(s, "$1="+redacted)
	}
	if strings.Contains(strings.ToLower(s), "bearer") {
		s = bearerPattern.ReplaceAllString(s, "Bearer "+redacted)
	}
	if strings.Contains(s, "rsk_") || strings.Contains(s, "rk_p") || strings.Contains(s, "rws_") {
		s = apiKeyPattern.ReplaceAllString(s, redacted)
	}
	return s
}

// stripURL drops the query, fragment and credentials of a URL attribute
// (url.full on a client span): the path is enough to find a call.
func stripURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return redacted
	}
	u.RawQuery, u.Fragment, u.User = "", "", nil
	return MaskString(u.String())
}

// scrubAttributes returns attrs without personal data, and whether anything
// changed.
func scrubAttributes(attrs []attribute.KeyValue) ([]attribute.KeyValue, bool) {
	changed := false
	out := make([]attribute.KeyValue, 0, len(attrs))
	for _, kv := range attrs {
		key := string(kv.Key)
		if SensitiveKey(key) {
			changed = true
			continue
		}
		switch kv.Value.Type() {
		case attribute.STRING:
			v := kv.Value.AsString()
			masked := MaskString(v)
			if key == "url.full" {
				masked = stripURL(v)
			}
			if masked != v {
				changed = true
				kv = attribute.String(key, masked)
			}
		case attribute.STRINGSLICE:
			vs := kv.Value.AsStringSlice()
			ms := make([]string, len(vs))
			for i, v := range vs {
				ms[i] = MaskString(v)
				changed = changed || ms[i] != v
			}
			kv = attribute.StringSlice(key, ms)
		}
		out = append(out, kv)
	}
	return out, changed
}

// scrubProcessor removes personal data from every span before the next
// processor (the exporter's batcher) sees it.
type scrubProcessor struct{ next sdktrace.SpanProcessor }

// ScrubSpans wraps next so that it only ever receives scrubbed spans.
func ScrubSpans(next sdktrace.SpanProcessor) sdktrace.SpanProcessor {
	return scrubProcessor{next: next}
}

func (p scrubProcessor) OnStart(ctx context.Context, s sdktrace.ReadWriteSpan) {
	p.next.OnStart(ctx, s)
}

func (p scrubProcessor) OnEnd(s sdktrace.ReadOnlySpan) { p.next.OnEnd(scrubSpan(s)) }

func (p scrubProcessor) Shutdown(ctx context.Context) error { return p.next.Shutdown(ctx) }

func (p scrubProcessor) ForceFlush(ctx context.Context) error { return p.next.ForceFlush(ctx) }

func scrubSpan(s sdktrace.ReadOnlySpan) sdktrace.ReadOnlySpan {
	stub := tracetest.SpanStubFromReadOnlySpan(s)
	changed := false
	if n := MaskString(stub.Name); n != stub.Name {
		stub.Name, changed = n, true
	}
	if d := MaskString(stub.Status.Description); d != stub.Status.Description {
		stub.Status.Description, changed = d, true
	}
	var c bool
	stub.Attributes, c = scrubAttributes(stub.Attributes)
	changed = changed || c
	for i := range stub.Events {
		stub.Events[i].Attributes, c = scrubAttributes(stub.Events[i].Attributes)
		changed = changed || c
	}
	for i := range stub.Links {
		stub.Links[i].Attributes, c = scrubAttributes(stub.Links[i].Attributes)
		changed = changed || c
	}
	if !changed {
		return s
	}
	return stub.Snapshot()
}

// scrubHandler redacts sensitive keys and masks personal data in every log
// record before next writes it.
type scrubHandler struct{ next slog.Handler }

// ScrubLogs wraps next so that it never writes personal data or secrets.
func ScrubLogs(next slog.Handler) slog.Handler { return scrubHandler{next: next} }

func (h scrubHandler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h scrubHandler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, MaskString(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(scrubAttr(a))
		return true
	})
	return h.next.Handle(ctx, out)
}

func (h scrubHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	scrubbed := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		scrubbed[i] = scrubAttr(a)
	}
	return scrubHandler{next: h.next.WithAttrs(scrubbed)}
}

func (h scrubHandler) WithGroup(name string) slog.Handler {
	return scrubHandler{next: h.next.WithGroup(name)}
}

func scrubAttr(a slog.Attr) slog.Attr {
	a.Value = a.Value.Resolve()
	if SensitiveKey(a.Key) {
		return slog.String(a.Key, redacted)
	}
	switch a.Value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, MaskString(a.Value.String()))
	case slog.KindGroup:
		group := a.Value.Group()
		scrubbed := make([]any, len(group))
		for i, g := range group {
			scrubbed[i] = scrubAttr(g)
		}
		return slog.Group(a.Key, scrubbed...)
	case slog.KindAny:
		if err, ok := a.Value.Any().(error); ok && err != nil {
			return slog.String(a.Key, MaskString(err.Error()))
		}
	}
	return a
}
