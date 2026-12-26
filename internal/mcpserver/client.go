package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/observability"
)

// Config says where Resotone is and who the server acts as. Nothing here is
// ever written to a log or an error: APIKey and DeliveryToken are redacted from
// every message the client builds.
type Config struct {
	// BaseURL is the Resotone origin, e.g. https://cms.example.com. https is
	// required unless the host is loopback, so a key is never sent in clear.
	BaseURL string
	// APIKey is a Resotone API key (rsk_...). Its role limits every write and
	// its tenant is the tenant every call acts in.
	APIKey string
	// Tenant is the tenant id sent as X-Scope-OrgID on published reads. It is
	// only used with DeliveryToken.
	Tenant string
	// DeliveryToken is a delivery key of the same project (rk_pub_...). Optional: without it
	// the published query/count tools say what is missing instead of failing.
	DeliveryToken string
	// UploadDir is the one directory upload_asset may read from. Empty turns
	// the tool off.
	UploadDir string
	// HTTP is the client to use; nil means a client with a 30 s timeout.
	HTTP *http.Client
	// Version is reported to the MCP client as the server version.
	Version string
}

// Client talks to the Resotone HTTP API.
type Client struct {
	cfg  Config
	base *url.URL
	hc   *http.Client
}

// NewClient validates cfg and returns a Client.
func NewClient(cfg Config) (*Client, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("RESOTONE_API_KEY is not set")
	}
	u, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("RESOTONE_URL must be an http(s) URL such as https://cms.example.com")
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return nil, errors.New("RESOTONE_URL must use https (plain http is only accepted for localhost)")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("RESOTONE_URL must be an origin without credentials, query or fragment")
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second, Transport: observability.Transport(nil)}
	}
	return &Client{cfg: cfg, base: u, hc: hc}, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// APIError is a non-2xx answer from Resotone.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message) }

// maxResponse caps what one call reads: a runaway response must not exhaust
// memory or the agent's context.
const maxResponse = 8 << 20

type credential int

const (
	asKey      credential = iota // the API key: editor API
	asDelivery                   // the delivery token + tenant: published reads
)

// do sends one request and returns the response body of a 2xx answer. A 429 is
// retried once after the server's Retry-After (at most 10 s).
func (c *Client) do(ctx context.Context, cred credential, method, path string, q url.Values, body []byte, contentType string) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		u := *c.base
		u.Path = strings.TrimRight(c.base.Path, "/") + path
		u.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
		if err != nil {
			return nil, c.redact(err)
		}
		switch cred {
		case asKey:
			req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		case asDelivery:
			req.Header.Set("Authorization", "Bearer "+c.cfg.DeliveryToken)
			req.Header.Set("X-Scope-OrgID", c.cfg.Tenant)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "resotone-mcp")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		resp, err := c.hc.Do(req)
		if err != nil {
			return nil, c.redact(err)
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
		_ = resp.Body.Close()
		if rerr != nil {
			return nil, c.redact(rerr)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			if wait, ok := retryAfter(resp.Header.Get("Retry-After")); ok {
				select {
				case <-time.After(wait):
					continue
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		if len(data) > maxResponse {
			return nil, errors.New("the response is larger than 8 MiB; narrow the request (fields, filter, limit)")
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return nil, &APIError{Status: resp.StatusCode, Message: c.errorText(data)}
		}
		return data, nil
	}
}

func retryAfter(h string) (time.Duration, bool) {
	secs, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || secs < 0 {
		return 0, false
	}
	if secs > 10 {
		secs = 10
	}
	return time.Duration(secs) * time.Second, true
}

// errorText is the server's {"error": "..."} text, or a cut of the body.
func (c *Client) errorText(data []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error != "" {
		return c.redactString(e.Error)
	}
	s := strings.TrimSpace(string(data))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return c.redactString(s)
}

func (c *Client) redact(err error) error {
	return errors.New(c.redactString(err.Error()))
}

func (c *Client) redactString(s string) string {
	for _, secret := range []string{c.cfg.APIKey, c.cfg.DeliveryToken} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "[redacted]")
		}
	}
	return s
}

func (c *Client) getJSON(ctx context.Context, cred credential, path string, q url.Values) ([]byte, error) {
	return c.do(ctx, cred, http.MethodGet, path, q, nil, "")
}

func (c *Client) sendJSON(ctx context.Context, method, path string, v any) ([]byte, error) {
	var b []byte
	if v != nil {
		var err error
		if b, err = json.Marshal(v); err != nil {
			return nil, err
		}
	}
	return c.do(ctx, asKey, method, path, nil, b, "application/json")
}
