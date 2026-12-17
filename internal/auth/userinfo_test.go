package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// provider is a test OpenID provider with a discovery document and a UserInfo
// endpoint that answers with claims, for the token "good" only.
type provider struct {
	srv        *httptest.Server
	claims     map[string]any
	issuer     string // what discovery says; "" = the server's own URL
	endpoint   string // userinfo_endpoint in discovery; "" = the server's own
	discovered atomic.Int32
	asked      atomic.Int32
	status     int
	raw        string
}

func newProvider(t *testing.T) *provider {
	t.Helper()
	p := &provider{claims: map[string]any{"sub": "ada", "email": "ada@example.org", "email_verified": true}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		p.discovered.Add(1)
		iss, ep := p.issuer, p.endpoint
		if iss == "" {
			iss = p.srv.URL
		}
		switch ep {
		case "":
			ep = p.srv.URL + "/userinfo"
		case "none":
			ep = ""
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": iss, "userinfo_endpoint": ep})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		p.asked.Add(1)
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if p.status != 0 {
			w.WriteHeader(p.status)
			return
		}
		if p.raw != "" {
			_, _ = w.Write([]byte(p.raw))
			return
		}
		_ = json.NewEncoder(w).Encode(p.claims)
	})
	p.srv = httptest.NewTLSServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *provider) client(cfg UserInfoConfig) *UserInfo {
	if cfg.Issuer == "" && cfg.Endpoint == "" {
		cfg.Issuer = p.srv.URL
	}
	cfg.Client = p.srv.Client()
	return NewUserInfo(cfg)
}

func TestUserInfoDiscoversTheEndpointOnceAndReturnsTheVerifiedEmail(t *testing.T) {
	p := newProvider(t)
	u := p.client(UserInfoConfig{})
	for range 2 {
		email, err := u.VerifiedEmail(context.Background(), "good", "ada")
		if err != nil || email != "ada@example.org" {
			t.Fatalf("VerifiedEmail = %q, %v", email, err)
		}
	}
	if p.discovered.Load() != 1 || p.asked.Load() != 2 {
		t.Fatalf("discovery %d times, userinfo %d times; want 1 and 2", p.discovered.Load(), p.asked.Load())
	}
}

func TestUserInfoTrailingSlashIssuerIsCompared(t *testing.T) {
	p := newProvider(t)
	p.issuer = p.srv.URL + "/"
	u := p.client(UserInfoConfig{Issuer: p.srv.URL + "/"})
	if email, err := u.VerifiedEmail(context.Background(), "good", "ada"); err != nil || email != "ada@example.org" {
		t.Fatalf("VerifiedEmail = %q, %v", email, err)
	}
}

func TestUserInfoUsesAConfiguredEndpointWithoutDiscovery(t *testing.T) {
	p := newProvider(t)
	u := p.client(UserInfoConfig{Endpoint: p.srv.URL + "/userinfo"})
	if email, err := u.VerifiedEmail(context.Background(), "good", "ada"); err != nil || email != "ada@example.org" {
		t.Fatalf("VerifiedEmail = %q, %v", email, err)
	}
	if p.discovered.Load() != 0 {
		t.Fatal("discovery was fetched although the endpoint was configured")
	}
}

func TestUserInfoRefusesAnAnswerAboutAnotherSubject(t *testing.T) {
	p := newProvider(t)
	if _, err := p.client(UserInfoConfig{}).VerifiedEmail(context.Background(), "good", "eve"); err == nil || !strings.Contains(err.Error(), "another subject") {
		t.Fatalf("err = %v, want a refusal for a sub mismatch", err)
	}
}

func TestUserInfoKeepsOnlyAVerifiedAddress(t *testing.T) {
	for name, c := range map[string]struct {
		claims map[string]any
		want   string
	}{
		"verified string": {map[string]any{"sub": "ada", "email": " ada@example.org ", "email_verified": "true"}, "ada@example.org"},
		"not verified":    {map[string]any{"sub": "ada", "email": "ada@example.org", "email_verified": false}, ""},
		"no verified":     {map[string]any{"sub": "ada", "email": "ada@example.org"}, ""},
		"no email":        {map[string]any{"sub": "ada", "email_verified": true}, ""},
		"too long":        {map[string]any{"sub": "ada", "email": strings.Repeat("a", 400) + "@x.example", "email_verified": true}, ""},
	} {
		p := newProvider(t)
		p.claims = c.claims
		got, err := p.client(UserInfoConfig{}).VerifiedEmail(context.Background(), "good", "ada")
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}

func TestUserInfoErrors(t *testing.T) {
	ctx := context.Background()
	for name, setup := range map[string]func(p *provider) (*UserInfo, string){
		"token refused": func(p *provider) (*UserInfo, string) { return p.client(UserInfoConfig{}), "bad" },
		"status 500":    func(p *provider) (*UserInfo, string) { p.status = 500; return p.client(UserInfoConfig{}), "good" },
		"not json":      func(p *provider) (*UserInfo, string) { p.raw = "<html>"; return p.client(UserInfoConfig{}), "good" },
		"too large": func(p *provider) (*UserInfo, string) {
			p.raw = strings.Repeat(" ", maxUserInfoBytes+1)
			return p.client(UserInfoConfig{}), "good"
		},
		"issuer differs": func(p *provider) (*UserInfo, string) {
			p.issuer = "https://elsewhere.example"
			return p.client(UserInfoConfig{}), "good"
		},
		"no endpoint": func(p *provider) (*UserInfo, string) {
			p.endpoint = "none"
			return p.client(UserInfoConfig{}), "good"
		},
		"http endpoint": func(p *provider) (*UserInfo, string) {
			p.endpoint = "http://idp.example/userinfo"
			return p.client(UserInfoConfig{}), "good"
		},
		"http configured endpoint": func(p *provider) (*UserInfo, string) {
			return p.client(UserInfoConfig{Endpoint: "http://idp.example/userinfo"}), "good"
		},
		"not a url": func(p *provider) (*UserInfo, string) {
			return p.client(UserInfoConfig{Endpoint: "::"}), "good"
		},
		"http issuer": func(p *provider) (*UserInfo, string) {
			return p.client(UserInfoConfig{Issuer: "http://idp.example"}), "good"
		},
		"no issuer": func(p *provider) (*UserInfo, string) {
			u := NewUserInfo(UserInfoConfig{})
			return u, "good"
		},
		"unreachable": func(p *provider) (*UserInfo, string) {
			return p.client(UserInfoConfig{Endpoint: "https://127.0.0.1:1/userinfo"}), "good"
		},
	} {
		p := newProvider(t)
		u, token := setup(p)
		if got, err := u.VerifiedEmail(ctx, token, "ada"); err == nil {
			t.Errorf("%s: %q, nil; want an error", name, got)
		}
	}
}

func TestUserInfoAllowsHTTPWhenTold(t *testing.T) {
	p := newProvider(t)
	plain := httptest.NewServer(p.srv.Config.Handler)
	t.Cleanup(plain.Close)
	p.issuer = plain.URL
	p.endpoint = plain.URL + "/userinfo"
	u := NewUserInfo(UserInfoConfig{Issuer: plain.URL, AllowHTTP: true})
	if email, err := u.VerifiedEmail(context.Background(), "good", "ada"); err != nil || email != "ada@example.org" {
		t.Fatalf("VerifiedEmail = %q, %v", email, err)
	}
}

func TestUserInfoRemembersAFailedDiscoveryForAWhile(t *testing.T) {
	p := newProvider(t)
	p.issuer = "https://elsewhere.example"
	u := p.client(UserInfoConfig{})
	now := time.Unix(1_000_000, 0)
	u.now = func() time.Time { return now }
	for range 3 {
		if _, err := u.VerifiedEmail(context.Background(), "good", "ada"); err == nil {
			t.Fatal("want the discovery error")
		}
	}
	if p.discovered.Load() != 1 {
		t.Fatalf("discovery fetched %d times within the retry window, want 1", p.discovered.Load())
	}
	p.issuer = ""
	now = now.Add(discoveryRetry + time.Second)
	if email, err := u.VerifiedEmail(context.Background(), "good", "ada"); err != nil || email != "ada@example.org" {
		t.Fatalf("after the window: %q, %v", email, err)
	}
	if p.discovered.Load() != 2 {
		t.Fatalf("discovery fetched %d times, want a retry after the window", p.discovered.Load())
	}
}
