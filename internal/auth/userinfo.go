package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/30blackbirds/resotone/internal/observability"
)

// UserInfoConfig configures NewUserInfo.
type UserInfoConfig struct {
	// Issuer is the provider's issuer. Without Endpoint, the UserInfo endpoint is
	// read from the issuer's discovery document
	// (<issuer>/.well-known/openid-configuration, OpenID Connect Discovery §4).
	Issuer string
	// Endpoint, when set, is the UserInfo endpoint, and discovery is skipped.
	Endpoint string
	// AllowHTTP accepts a plain-http endpoint. Off, only https is used: the
	// request carries the user's access token.
	AllowHTTP bool
	// Client is a test seam; nil means a client with a short timeout.
	Client *http.Client
}

// userInfoTimeout bounds one call to the provider. It runs inside a request of
// a user who is about to be refused without it, so it must not hang that request.
const userInfoTimeout = 5 * time.Second

// discoveryRetry is how long a failed discovery is remembered before it is
// tried again, so a provider without a UserInfo endpoint is not asked on every
// request.
const discoveryRetry = 5 * time.Minute

// maxUserInfoBytes bounds what is read from the provider.
const maxUserInfoBytes = 64 << 10

// UserInfo is an EmailLookup that asks the provider's UserInfo endpoint with the
// caller's own access token (OpenID Connect Core §5.3).
type UserInfo struct {
	cfg    UserInfoConfig
	client *http.Client

	mu       sync.Mutex
	endpoint string
	failedAt time.Time
	failErr  error
	now      func() time.Time
}

// NewUserInfo returns a UserInfo client. Nothing is fetched until it is used.
func NewUserInfo(cfg UserInfoConfig) *UserInfo {
	c := cfg.Client
	if c == nil {
		c = &http.Client{Timeout: userInfoTimeout, Transport: observability.Transport(nil)}
	}
	return &UserInfo{cfg: cfg, client: c, endpoint: cfg.Endpoint, now: time.Now}
}

var _ EmailLookup = (*UserInfo)(nil)

// VerifiedEmail implements EmailLookup. A UserInfo answer about another subject
// than the token's is refused (OpenID Connect Core §5.3.4): the answer is only
// believed for the user it is about.
func (u *UserInfo) VerifiedEmail(ctx context.Context, accessToken, sub string) (string, error) {
	endpoint, err := u.resolve(ctx)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("userinfo: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	var claims map[string]any
	if err := u.getJSON(req, &claims); err != nil {
		return "", fmt.Errorf("userinfo: %w", err)
	}
	if s, _ := claims["sub"].(string); s != sub {
		return "", errors.New("userinfo: answer is about another subject")
	}
	email, _ := claims["email"].(string)
	email = strings.TrimSpace(email)
	if email == "" || !isTrue(claims["email_verified"]) || len([]rune(email)) > maxProfileRunes {
		return "", nil
	}
	return email, nil
}

// resolve returns the UserInfo endpoint, discovering it on first use.
func (u *UserInfo) resolve(ctx context.Context) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.endpoint != "" {
		return u.endpoint, u.checkScheme(u.endpoint)
	}
	if u.failErr != nil && u.now().Sub(u.failedAt) < discoveryRetry {
		return "", u.failErr
	}
	endpoint, err := u.discover(ctx)
	if err != nil {
		u.failedAt, u.failErr = u.now(), err
		return "", err
	}
	u.endpoint, u.failErr = endpoint, nil
	return endpoint, nil
}

func (u *UserInfo) discover(ctx context.Context) (string, error) {
	if u.cfg.Issuer == "" {
		return "", errors.New("userinfo: no issuer to discover from")
	}
	wellKnown := strings.TrimSuffix(u.cfg.Issuer, "/") + "/.well-known/openid-configuration"
	if err := u.checkScheme(wellKnown); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return "", fmt.Errorf("userinfo: discovery request: %w", err)
	}
	var doc struct {
		Issuer           string `json:"issuer"`
		UserInfoEndpoint string `json:"userinfo_endpoint"`
	}
	if err := u.getJSON(req, &doc); err != nil {
		return "", fmt.Errorf("userinfo: discovery: %w", err)
	}
	// Discovery §4.3: the document must name the issuer it was fetched for.
	if doc.Issuer != u.cfg.Issuer {
		return "", fmt.Errorf("userinfo: discovery names issuer %q, want %q", doc.Issuer, u.cfg.Issuer)
	}
	if doc.UserInfoEndpoint == "" {
		return "", errors.New("userinfo: the provider names no userinfo_endpoint")
	}
	if err := u.checkScheme(doc.UserInfoEndpoint); err != nil {
		return "", err
	}
	return doc.UserInfoEndpoint, nil
}

func (u *UserInfo) checkScheme(raw string) error {
	p, err := url.Parse(raw)
	if err != nil || p.Host == "" {
		return fmt.Errorf("userinfo: %q is not a URL", raw)
	}
	if p.Scheme == "https" || (p.Scheme == "http" && u.cfg.AllowHTTP) {
		return nil
	}
	return fmt.Errorf("userinfo: %q is not https", raw)
}

func (u *UserInfo) getJSON(req *http.Request, into any) error {
	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUserInfoBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxUserInfoBytes {
		return errors.New("answer too large")
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("not JSON: %w", err)
	}
	return nil
}
