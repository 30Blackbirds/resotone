package observability

import (
	"fmt"
	"net/http"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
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
// URL path: enough to find the bug, without headers, cookies, tokens, query
// strings, bodies or client addresses.
func scrubEvent(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	if event == nil {
		return nil
	}
	if event.Request != nil {
		event.Request = &sentry.Request{
			URL:    event.Request.URL,
			Method: event.Request.Method,
		}
	}
	event.User = sentry.User{}
	event.ServerName = "resotone"
	return event
}
