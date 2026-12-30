package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/observability"
)

// Request headers. A receiver can rely on these names.
const (
	HeaderEvent     = "X-Resotone-Event"
	HeaderEventID   = "X-Resotone-Event-Id"
	HeaderDelivery  = "X-Resotone-Delivery"
	HeaderTimestamp = "X-Resotone-Timestamp"
	HeaderSignature = "X-Resotone-Signature"
	// HeaderIdempotency carries the delivery id: the same for every attempt of
	// one event to one target, and different for everything else.
	HeaderIdempotency = "Idempotency-Key"

	// SignatureVersion prefixes the signature, so the scheme can change.
	SignatureVersion = "v1"
	userAgent        = "Resotone-Webhook/1"
)

// Sending limits.
const (
	DefaultTimeout = 10 * time.Second
	// maxResponse is how much of a response body is read before the
	// connection is given up. The body is discarded either way.
	maxResponse = 64 << 10
)

// Payload is the JSON body of a webhook request. It says what changed and
// holds none of the content: the receiver reads the document through the API.
type Payload struct {
	ID          uuid.UUID  `json:"id"`
	Type        string     `json:"type"`
	Tenant      uuid.UUID  `json:"tenant"`
	ContentType string     `json:"contentType"`
	DocumentID  *uuid.UUID `json:"documentId"`
	Slug        string     `json:"slug"`
	Locales     []string   `json:"locales"`
	Version     int        `json:"version"`
	Editor      string     `json:"editor"`
	OccurredAt  time.Time  `json:"occurredAt"`
	// PreviousSlug is there only when the change gave the document another
	// address: a site refreshes the page at both.
	PreviousSlug string `json:"previousSlug,omitempty"`
	// Status is what the document is after the change: published, draft,
	// changed (published, with a newer draft) or deleted.
	Status string `json:"status,omitempty"`
}

// PayloadFor is the body for ev.
func PayloadFor(ev Event) Payload {
	p := Payload{
		ID: ev.ID, Type: ev.Type, Tenant: ev.TenantID, ContentType: ev.DocType, Slug: ev.Slug,
		Locales: ev.Locales, Version: ev.Version, Editor: ev.Editor, OccurredAt: ev.OccurredAt.UTC(),
		PreviousSlug: ev.PreviousSlug, Status: ev.Status,
	}
	if p.Locales == nil {
		p.Locales = []string{}
	}
	if ev.DocumentID != uuid.Nil {
		id := ev.DocumentID
		p.DocumentID = &id
	}
	return p
}

// GitHubDispatch is the body for GitHub's repository_dispatch endpoint. The
// event type is prefixed, so a workflow can listen for Resotone's events only;
// the payload has ten keys, which is the most client_payload may hold at its
// top level. That leaves no room for previousSlug and status: a workflow builds
// the site again, and does not refresh one address.
type GitHubDispatch struct {
	EventType     string  `json:"event_type"`
	ClientPayload Payload `json:"client_payload"`
}

// GitHubEventPrefix starts every event_type sent in the github_dispatch mode.
const GitHubEventPrefix = "resotone_"

// bodyFor is the exact bytes sent for job, and signed.
func bodyFor(job Job) ([]byte, error) {
	var v any
	switch job.Target.BodyMode {
	case BodyEmpty:
		return nil, nil
	case BodyGitHubDispatch:
		p := PayloadFor(job.Event)
		p.PreviousSlug, p.Status = "", ""
		v = GitHubDispatch{EventType: GitHubEventPrefix + job.Event.Type, ClientPayload: p}
	default:
		v = PayloadFor(job.Event)
	}
	body, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("webhooks: payload: %w", err)
	}
	return body, nil
}

// Sign is the signature of a request: HMAC-SHA256, keyed with the target's
// secret, over the timestamp header's value, a dot, and the exact body bytes
// (nothing after the dot for an empty body), hex encoded and prefixed "v1=".
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return SignatureVersion + "=" + hex.EncodeToString(mac.Sum(nil))
}

// Verify reports whether signature is the one Sign gives, in constant time,
// and the timestamp is within tolerance of now. It is what a receiver does.
func Verify(secret, signature string, timestamp int64, body []byte, now time.Time, tolerance time.Duration) bool {
	age := now.Sub(time.Unix(timestamp, 0))
	if age < -tolerance || age > tolerance {
		return false
	}
	return hmac.Equal([]byte(signature), []byte(Sign(secret, timestamp, body)))
}

// BuildRequest is the request for one attempt of job. secret and headerValue
// are the target's opened values, "" for none.
func BuildRequest(ctx context.Context, job Job, secret, headerValue string, now time.Time) (*http.Request, error) {
	body, err := bodyFor(job)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, job.Target.URL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("webhooks: the target's url is not a valid request url")
	}
	// The target's own header first, so it can never replace one of ours.
	if job.Target.HeaderName != "" && headerValue != "" {
		req.Header.Set(job.Target.HeaderName, headerValue)
	}
	ts := now.Unix()
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set(HeaderEvent, job.Event.Type)
	req.Header.Set(HeaderEventID, job.Event.ID.String())
	req.Header.Set(HeaderDelivery, job.DeliveryID.String())
	req.Header.Set(HeaderIdempotency, job.DeliveryID.String())
	req.Header.Set(HeaderTimestamp, strconv.FormatInt(ts, 10))
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if secret != "" {
		req.Header.Set(HeaderSignature, Sign(secret, ts, body))
	}
	return req, nil
}

// Sender sends a request and reports what came back.
type Sender interface {
	// Send returns the response status, or an error when no response arrived.
	Send(req *http.Request) (status int, err error)
}

// HTTPSender is the Sender over an http.Client.
type HTTPSender struct{ client *http.Client }

// NewHTTPSender builds a sender on transport (nil = http.DefaultTransport)
// with a timeout for the whole exchange. It follows no redirect: a 3xx is the
// answer, and it is not a success.
func NewHTTPSender(transport http.RoundTripper, timeout time.Duration) *HTTPSender {
	return &HTTPSender{client: &http.Client{
		Transport:     observability.Transport(transport),
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Send implements Sender. The response body is read up to a limit and thrown
// away; nothing a target answers is stored.
func (s *HTTPSender) Send(req *http.Request) (int, error) {
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponse))
	return resp.StatusCode, nil
}

// describeError is what the delivery log says about a failed attempt. It never
// holds the target's URL, which net/http puts in its errors and which can
// carry a token.
func describeError(err error) string {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if uerr.Timeout() {
			return "timeout"
		}
		err = uerr.Err
	}
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return "timeout"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}
