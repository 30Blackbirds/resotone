package observability

import (
	"fmt"
	"net/http"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
	"go.opentelemetry.io/otel/trace"
)

// SentryOptions configures optional error capture. Sentry only receives
// errors and panics here: traces, metrics and logs stay on OpenTelemetry, so
// tracing is off in the Sentry client.
type SentryOptions struct {
	DSN         string
	Environment string
	Release     string
}

// Sentry reports whether error capture is active and flushes it on shutdown.
// The zero value is a disabled no-op.
type Sentry struct {
	enabled bool
}

// Enabled reports whether a client was initialized.
func (s Sentry) Enabled() bool { return s.enabled }

// Flush waits up to timeout for buffered events to be sent. No-op when disabled.
func (s Sentry) Flush(timeout time.Duration) {
	if s.enabled {
		sentry.Flush(timeout)
	}
}

// Middleware reports panics in h to Sentry and then re-panics, so net/http
// handles them exactly as it would without Sentry. Returns h unchanged when
// disabled.
func (s Sentry) Middleware(h http.Handler) http.Handler {
	if !s.enabled {
		return h
	}
	return sentryhttp.New(sentryhttp.Options{Repanic: true}).Handle(h)
}

// CaptureError reports err when Sentry is enabled. No-op otherwise.
func (s Sentry) CaptureError(err error) {
	if s.enabled && err != nil {
		sentry.CaptureException(err)
	}
}

// InitSentry initializes the Sentry client when a DSN is set. With an empty
// DSN it returns a disabled handle and the server runs exactly as before.
func InitSentry(opts SentryOptions) (Sentry, error) {
	if opts.DSN == "" {
		return Sentry{}, nil
	}
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:              opts.DSN,
		Environment:      opts.Environment,
		Release:          opts.Release,
		ServerName:       "resotone",
		TracesSampleRate: 0,
		BeforeSend:       scrubEvent,
	}); err != nil {
		return Sentry{}, fmt.Errorf("sentry init: %w", err)
	}
	return Sentry{enabled: true}, nil
}

// scrubEvent removes request and user data before an event leaves the
// process. What remains is the error, its stack trace, the method and the
// route's template: enough to find the bug, without paths, headers, cookies,
// tokens, query strings, bodies or client addresses. Email addresses and tokens in the
// error text are masked as on spans and logs. The active trace is added as the
// tag trace_id, so an error leads to its trace.
func scrubEvent(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
	if event == nil {
		return nil
	}
	if hint != nil && hint.Context != nil {
		tagTrace(event, trace.SpanContextFromContext(hint.Context))
	}
	event.Message = MaskString(event.Message)
	for i := range event.Exception {
		event.Exception[i].Value = MaskString(event.Exception[i].Value)
	}
	if event.Request != nil {
		route := ""
		if hint != nil && hint.Context != nil {
			if slot, ok := hint.Context.Value(routeKey{}).(*routeSlot); ok {
				route = RouteOf(slot.pattern)
			}
		}
		event.Request = &sentry.Request{URL: route, Method: event.Request.Method}
	}
	event.User = sentry.User{}
	event.ServerName = "resotone"
	return event
}

func tagTrace(event *sentry.Event, sc trace.SpanContext) {
	if !sc.IsValid() {
		return
	}
	if event.Tags == nil {
		event.Tags = map[string]string{}
	}
	event.Tags["trace_id"] = sc.TraceID().String()
	if event.Contexts == nil {
		event.Contexts = map[string]sentry.Context{}
	}
	event.Contexts["trace"] = sentry.Context{
		"trace_id": sc.TraceID().String(),
		"span_id":  sc.SpanID().String(),
	}
}
