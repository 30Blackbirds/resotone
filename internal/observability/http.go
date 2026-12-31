package observability

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/felixge/httpsnoop"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

// The route a request matched is known only after the innermost ServeMux
// has routed it, several middlewares below the server span. Server puts a
// slot in the context; Routes fills it from the mux that matched; Server then
// names the span after the route template.

type routeKey struct{}

type routeSlot struct{ pattern string }

// Server instruments h: a server span per request named "METHOD /route/{template}",
// the http.server.request.duration histogram labeled by route, and one
// "http_request" log line carrying the span's trace_id. Probes log at debug.
func Server(h http.Handler, logger *slog.Logger) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slot := &routeSlot{}
		ctx := context.WithValue(r.Context(), routeKey{}, slot)
		span := trace.SpanFromContext(ctx)
		// A path can hold a secret, so the span has the template in its place;
		// deferred, so a panic does not leave the path behind.
		defer func() { span.SetAttributes(semconv.URLPath(RouteOf(slot.pattern))) }()
		m := httpsnoop.CaptureMetrics(h, w, r.WithContext(ctx))

		route := RouteOf(slot.pattern)
		if route != "" {
			span.SetName(r.Method + " " + route)
			span.SetAttributes(semconv.HTTPRoute(route))
			if l, ok := otelhttp.LabelerFromContext(ctx); ok {
				l.Add(semconv.HTTPRoute(route))
			}
		}
		level := slog.LevelInfo
		if route == "/healthz" || route == "/readyz" {
			level = slog.LevelDebug
		}
		logger.Log(ctx, level, "http_request", "method", r.Method, "route", route,
			"status", m.Code, "duration_ms", m.Duration.Milliseconds())
	})
	return otelhttp.NewHandler(inner, "http.server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method }))
}

// Sent answers r with h and says how: the status, and the bytes of the body
// that were sent. A HEAD request has no body, whatever its handler writes.
func Sent(h http.Handler, w http.ResponseWriter, r *http.Request) (status int, bytes int64) {
	m := httpsnoop.CaptureMetrics(h, w, r)
	if r.Method == http.MethodHead {
		return m.Code, 0
	}
	return m.Code, m.Written
}

// Routes records the pattern mux matched for Server, also when the handler
// panics. Wrap every ServeMux the request passes through: the innermost match
// wins.
func Routes(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if slot, ok := r.Context().Value(routeKey{}).(*routeSlot); ok && slot.pattern == "" {
				slot.pattern = r.Pattern
			}
		}()
		mux.ServeHTTP(w, r)
	})
}

// RouteOf turns a ServeMux pattern ("GET example.com/v1/{id}") into the
// route template ("/v1/{id}"). A slug that takes several parts ("{slug...}") is
// still {slug}, so traces and metrics keep the name of the route.
func RouteOf(pattern string) string {
	if i := strings.IndexByte(pattern, ' '); i >= 0 {
		pattern = strings.TrimSpace(pattern[i+1:])
	}
	if i := strings.IndexByte(pattern, '/'); i > 0 {
		pattern = pattern[i:]
	}
	return strings.Replace(pattern, "{slug...}", "{slug}", 1)
}

// Transport instruments an outgoing round tripper: a client span per call and
// the W3C traceparent header on the request. nil means http.DefaultTransport.
func Transport(base http.RoundTripper) http.RoundTripper {
	return otelhttp.NewTransport(base)
}
