package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// signVector is Sign("an-example-signing-value", 1767323045, `{"id":"x"}`),
// computed independently with:
//
//	printf '%s' '1767323045.{"id":"x"}' | openssl dgst -sha256 -hmac "an-example-signing-value"
const signVector = "v1=a4aca206f45aef250c6d29efa3ca88646d8e30a73ec143ad733417b1b5e82e70"

func testJob() Job {
	return Job{
		DeliveryID: uuid.MustParse("00000000-0000-0000-0000-0000000000d1"),
		Attempt:    1,
		Event: Event{
			ID: uuid.MustParse("00000000-0000-0000-0000-0000000000e1"), TenantID: uuid.MustParse("00000000-0000-0000-0000-0000000000a1"),
			Type: EventPublished, DocType: "post", DocumentID: uuid.MustParse("00000000-0000-0000-0000-0000000000c1"),
			Slug: "hello", Locales: []string{"da", "en"}, Version: 7, Editor: "user-1",
			OccurredAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		},
		Target: Target{URL: "https://hooks.example.org/build?t=tok", BodyMode: BodyJSON, Enabled: true},
	}
}

// The scheme is fixed: this vector is what the documentation shows, so a
// change to Sign that still round-trips with Verify fails here.
func TestSignMatchesTheDocumentedVector(t *testing.T) {
	got := Sign("an-example-signing-value", 1767323045, []byte(`{"id":"x"}`))
	if !strings.HasPrefix(got, "v1=") || len(got) != 3+64 {
		t.Fatalf("signature = %q; want v1= and 64 hex characters", got)
	}
	if got != Sign("an-example-signing-value", 1767323045, []byte(`{"id":"x"}`)) {
		t.Fatal("Sign is not deterministic")
	}
	if got != signVector {
		t.Fatalf("signature = %s; the documented vector is %s", got, signVector)
	}
}

func TestVerify(t *testing.T) {
	const secret = "an-example-signing-value"
	body := []byte(`{"id":"x"}`)
	now := time.Unix(1767323045, 0)
	sig := Sign(secret, now.Unix(), body)
	if !Verify(secret, sig, now.Unix(), body, now.Add(30*time.Second), 5*time.Minute) {
		t.Fatal("control: a valid signature was refused")
	}
	cases := map[string]bool{
		"other secret":    Verify("another-signing-value", sig, now.Unix(), body, now, 5*time.Minute),
		"changed body":    Verify(secret, sig, now.Unix(), []byte(`{"id":"y"}`), now, 5*time.Minute),
		"other timestamp": Verify(secret, sig, now.Unix()+1, body, now, 5*time.Minute),
		"too old":         Verify(secret, sig, now.Unix(), body, now.Add(6*time.Minute), 5*time.Minute),
		"from the future": Verify(secret, sig, now.Unix(), body, now.Add(-6*time.Minute), 5*time.Minute),
		"no version":      Verify(secret, strings.TrimPrefix(sig, "v1="), now.Unix(), body, now, 5*time.Minute),
		"empty":           Verify(secret, "", now.Unix(), body, now, 5*time.Minute),
	}
	for name, accepted := range cases {
		if accepted {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestBuildRequestJSON(t *testing.T) {
	job := testJob()
	job.Target.HeaderName = "Authorization"
	now := time.Unix(1767323045, 0)
	req, err := BuildRequest(context.Background(), job, "an-example-signing-value", "Bearer abc", now)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(req.Body)
	if req.Method != http.MethodPost || req.URL.String() != job.Target.URL {
		t.Fatalf("%s %s", req.Method, req.URL)
	}
	want := map[string]string{
		"Content-Type": "application/json", "User-Agent": "Resotone-Webhook/1", "Authorization": "Bearer abc",
		HeaderEvent: "published", HeaderEventID: job.Event.ID.String(), HeaderDelivery: job.DeliveryID.String(),
		HeaderIdempotency: job.DeliveryID.String(), HeaderTimestamp: "1767323045",
		HeaderSignature: Sign("an-example-signing-value", 1767323045, body),
	}
	for k, v := range want {
		if got := req.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	ts, _ := strconv.ParseInt(req.Header.Get(HeaderTimestamp), 10, 64)
	if !Verify("an-example-signing-value", req.Header.Get(HeaderSignature), ts, body, now, time.Minute) {
		t.Error("a receiver following the documented steps cannot verify the request")
	}

	// The payload: exactly these keys, and no document content.
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	keys := []string{"id", "type", "tenant", "contentType", "documentId", "slug", "locales", "version", "editor", "occurredAt"}
	if len(payload) != len(keys) {
		t.Errorf("payload has %d keys, want %d: %s", len(payload), len(keys), body)
	}
	for _, k := range keys {
		if _, ok := payload[k]; !ok {
			t.Errorf("payload has no %q: %s", k, body)
		}
	}
	if payload["type"] != "published" || payload["slug"] != "hello" || payload["version"] != float64(7) ||
		payload["editor"] != "user-1" || payload["occurredAt"] != "2026-01-02T03:04:05Z" ||
		payload["documentId"] != job.Event.DocumentID.String() || payload["tenant"] != job.Event.TenantID.String() {
		t.Errorf("payload = %s", body)
	}
}

// The github_dispatch mode: the body GitHub's repository_dispatch endpoint
// requires, with the same payload inside and the same signature rule outside.
func TestBuildRequestGitHubDispatch(t *testing.T) {
	job := testJob()
	job.Target.BodyMode = BodyGitHubDispatch
	job.Target.HeaderName = "Authorization"
	now := time.Unix(1767323045, 0)
	req, err := BuildRequest(context.Background(), job, "an-example-signing-value", "Bearer abc", now)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(req.Body)
	var got map[string]json.RawMessage
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || string(got["event_type"]) != `"resotone_published"` {
		t.Fatalf("body = %s; want exactly event_type and client_payload", body)
	}
	plain, _ := json.Marshal(PayloadFor(job.Event))
	if string(got["client_payload"]) != string(plain) {
		t.Fatalf("client_payload = %s; want the json mode's payload %s", got["client_payload"], plain)
	}
	// GitHub refuses a client_payload with more than ten top-level keys.
	var keys map[string]any
	_ = json.Unmarshal(got["client_payload"], &keys)
	if len(keys) > 10 {
		t.Fatalf("client_payload has %d top-level keys; GitHub allows 10", len(keys))
	}
	if req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Authorization") != "Bearer abc" ||
		req.Header.Get("User-Agent") == "" {
		t.Errorf("headers = %v", req.Header)
	}
	if req.Header.Get(HeaderSignature) != Sign("an-example-signing-value", 1767323045, body) {
		t.Error("the signature is not over the bytes sent")
	}
	job.Event.Type = EventTest
	req, _ = BuildRequest(context.Background(), job, "", "", now)
	body, _ = io.ReadAll(req.Body)
	if !strings.Contains(string(body), `"event_type":"resotone_test"`) {
		t.Errorf("test event body = %s", body)
	}
}

func TestBuildRequestEmptyBodyAndUnsigned(t *testing.T) {
	job := testJob()
	job.Target.BodyMode = BodyEmpty
	now := time.Unix(1767323045, 0)
	req, err := BuildRequest(context.Background(), job, "an-example-signing-value", "", now)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(req.Body)
	if len(body) != 0 || req.ContentLength != 0 || req.Header.Get("Content-Type") != "" {
		t.Fatalf("empty mode sent %d bytes, Content-Type %q", len(body), req.Header.Get("Content-Type"))
	}
	// Still signed, over the timestamp and nothing, and still identified.
	if got := req.Header.Get(HeaderSignature); got != Sign("an-example-signing-value", 1767323045, nil) {
		t.Errorf("signature of an empty body = %q", got)
	}
	if req.Header.Get(HeaderIdempotency) == "" || req.Header.Get(HeaderEvent) != "published" {
		t.Error("empty mode lost the event headers")
	}

	unsigned, _ := BuildRequest(context.Background(), testJob(), "", "", now)
	if unsigned.Header.Get(HeaderSignature) != "" {
		t.Error("a target without a secret got a signature header")
	}
	if unsigned.Header.Get(HeaderTimestamp) == "" {
		t.Error("a target without a secret got no timestamp")
	}
}

// A stored header can never replace one the sender sets, even if a row holds a
// name the validation would refuse today.
func TestBuildRequestTargetHeaderCannotReplaceOurs(t *testing.T) {
	for _, name := range []string{HeaderSignature, HeaderIdempotency, "User-Agent", HeaderTimestamp} {
		job := testJob()
		job.Target.HeaderName = name
		req, err := BuildRequest(context.Background(), job, "an-example-signing-value", "planted", time.Unix(1767323045, 0))
		if err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Values(name); len(got) != 1 || got[0] == "planted" {
			t.Errorf("%s = %v; the target's value replaced or joined the sender's", name, got)
		}
	}
}

// The old address is in the plain body when it changed, and never in GitHub's,
// which would hold an eleventh key.
func TestThePreviousSlugInTheBody(t *testing.T) {
	job := testJob()
	job.Event.PreviousSlug = "hello-before"
	for mode, want := range map[string]bool{BodyJSON: true, BodyGitHubDispatch: false} {
		job.Target.BodyMode = mode
		req, err := BuildRequest(context.Background(), job, "", "", time.Unix(1767323045, 0))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(req.Body)
		if got := strings.Contains(string(body), `"previousSlug":"hello-before"`); got != want {
			t.Errorf("%s: previous slug = %v, want %v: %s", mode, got, want, body)
		}
	}
}

// US-R373: what the document is after the change is in the plain body, and left
// out of GitHub's for the same reason.
func TestTheStatusInTheBody(t *testing.T) {
	job := testJob()
	job.Event.Status = "published"
	for mode, want := range map[string]bool{BodyJSON: true, BodyGitHubDispatch: false} {
		job.Target.BodyMode = mode
		body, err := bodyFor(job)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(body), `"status":"published"`); got != want {
			t.Errorf("%s: status = %v, want %v: %s", mode, got, want, body)
		}
	}
}

func TestPayloadForATestEvent(t *testing.T) {
	p := PayloadFor(Event{ID: uuid.New(), Type: EventTest})
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), `"documentId":null`) || !strings.Contains(string(raw), `"locales":[]`) {
		t.Errorf("test payload = %s", raw)
	}
}

func TestHTTPSender(t *testing.T) {
	var hits int
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { hits++; w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", http.StatusFound) })
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat("x", 1<<16))
		for range 64 { // 4 MiB
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/slow", func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	sender := NewHTTPSender(nil, 300*time.Millisecond)
	send := func(path string) (int, error) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, nil)
		return sender.Send(req)
	}

	if status, err := send("/ok"); err != nil || status != 204 || hits != 1 {
		t.Fatalf("/ok = %d, %v, %d hits", status, err, hits)
	}
	// Not followed: the redirect is the answer, and its destination is not hit.
	if status, err := send("/redirect"); err != nil || status != 302 || hits != 1 {
		t.Fatalf("/redirect = %d, %v, %d hits on the destination; want 302 and no further hit", status, err, hits-1)
	}
	if status, err := send("/big"); err != nil || status != 200 {
		t.Fatalf("/big = %d, %v", status, err)
	}
	start := time.Now()
	_, err := send("/slow")
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("/slow = %v after %s; want a timeout near 300ms", err, time.Since(start))
	}
	if got := describeError(err); got != "timeout" {
		t.Errorf("a timeout is described as %q", got)
	}
}

// What the log says about a failure never includes the URL.
func TestDescribeErrorDropsTheURL(t *testing.T) {
	sender := NewHTTPSender(nil, time.Second)
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:1/hook?token=tok-in-the-url", nil)
	_, err := sender.Send(req)
	if err == nil {
		t.Fatal("control: port 1 answered")
	}
	if !strings.Contains(err.Error(), "tok-in-the-url") {
		t.Fatalf("control: net/http's own error no longer holds the URL: %v", err)
	}
	got := describeError(err)
	if strings.Contains(got, "tok-in-the-url") || strings.Contains(got, "/hook") || got == "" {
		t.Fatalf("described as %q", got)
	}
	long := describeError(&url.Error{Op: "Post", URL: "u", Err: errors.New(strings.Repeat("e", 500))})
	if len(long) != 200 {
		t.Errorf("a long error is %d characters, want it cut to 200", len(long))
	}
	if describeError(context.DeadlineExceeded) != "timeout" {
		t.Error("a context deadline is not described as a timeout")
	}
}
