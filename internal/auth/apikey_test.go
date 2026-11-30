package auth

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeKeys answers VerifyKey from a table and records what it was asked.
type fakeKeys struct {
	actors map[string]Actor
	err    error
	asked  []string
}

func (f *fakeKeys) VerifyKey(_ context.Context, key string) (Actor, error) {
	f.asked = append(f.asked, key)
	if f.err != nil {
		return Actor{}, f.err
	}
	a, ok := f.actors[key]
	if !ok {
		return Actor{}, ErrInvalidKey
	}
	return a, nil
}

// neverVerifier fails the test if a JWT verification is attempted.
type neverVerifier struct{ t *testing.T }

func (v neverVerifier) Verify(context.Context, string) (Actor, error) {
	v.t.Error("an API key was handed to the JWT verifier")
	return Actor{}, errors.New("unreachable")
}

func TestAPIKeyAuthenticates(t *testing.T) {
	keys := &fakeKeys{actors: map[string]Actor{
		"rsk_good":  {Sub: "apikey:1", Tenant: "t-1", Role: RoleEditor},
		"rsk_admin": {Sub: "apikey:2", Tenant: "t-1", Role: RoleAdmin},
	}}
	var seen Actor
	var ok bool
	var logs bytes.Buffer
	opts := Options{Keys: keys, Logger: slog.New(slog.NewTextHandler(&logs, nil)), Users: &fakeUsers{}}
	h := NewMiddleware(neverVerifier{t}, opts)(capture(&seen, &ok))
	send := func(authz string) *httptest.ResponseRecorder {
		seen, ok = Actor{}, false
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("Authorization", authz)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := send("Bearer rsk_good"); rec.Code != http.StatusNoContent || !ok ||
		seen.Tenant != "t-1" || seen.Role != RoleEditor || seen.Sub != "apikey:1" {
		t.Fatalf("a valid key: %d actor %+v", rec.Code, seen)
	}
	// The user store is for people: a key creates no user record.
	if n := len(opts.Users.(*fakeUsers).calls); n != 0 {
		t.Errorf("a key reached the user store %d times", n)
	}

	t.Run("a key is never an administrator", func(t *testing.T) {
		if rec := send("bearer rsk_admin"); rec.Code != http.StatusNoContent || seen.Role != RolePublisher {
			t.Fatalf("%d role %v, want publisher", rec.Code, seen.Role)
		}
	})
	t.Run("a key that does not verify is a 401 that says nothing", func(t *testing.T) {
		logs.Reset()
		rec := send("Bearer rsk_wrong-secret-value")
		if rec.Code != http.StatusUnauthorized || ok || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid token"}` {
			t.Fatalf("%d %s reached=%v", rec.Code, rec.Body.String(), ok)
		}
		if rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Error("no WWW-Authenticate on the 401")
		}
		if strings.Contains(logs.String(), "wrong-secret-value") || !strings.Contains(logs.String(), "api_key_refused") {
			t.Errorf("log = %q: it must record the refusal and never the key", logs.String())
		}
	})
	t.Run("a store that cannot answer fails closed", func(t *testing.T) {
		keys.err = errors.New("pq: connection to 10.0.0.7 refused")
		defer func() { keys.err = nil }()
		rec := send("Bearer rsk_good")
		if rec.Code != http.StatusServiceUnavailable || ok || strings.Contains(rec.Body.String(), "10.0.0.7") {
			t.Fatalf("%d %s reached=%v", rec.Code, rec.Body.String(), ok)
		}
	})
}

func TestAPIKeyPrefixDecidesThePath(t *testing.T) {
	priv, set := testKeys(t)
	v := newTestVerifier(t, set)
	keys := &fakeKeys{actors: map[string]Actor{}}
	var seen Actor
	var ok bool
	h := NewMiddleware(v, Options{Keys: keys})(capture(&seen, &ok))
	send := func(authz string) int {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// A JWT still goes to the JWT verifier, and the key store never sees it.
	token := signToken(t, priv, testIssuer, "user-1", "org-9")
	if code := send("Bearer " + token); code != http.StatusNoContent || seen.Sub != "user-1" {
		t.Fatalf("a JWT with keys enabled: %d %+v", code, seen)
	}
	if code := send(""); code != http.StatusUnauthorized {
		t.Fatalf("no credentials: %d", code)
	}
	if len(keys.asked) != 0 {
		t.Fatalf("the key store was asked about %v", keys.asked)
	}

	// Without a key store a key-shaped token is just a bad JWT.
	plain := NewMiddleware(v, Options{})(capture(&seen, &ok))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer rsk_anything")
	rec := httptest.NewRecorder()
	plain.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a key with no key store: %d", rec.Code)
	}

	// In dev (no verifier) a key is still checked, not waved through.
	dev := NewMiddleware(nil, Options{Keys: keys})(capture(&seen, &ok))
	ok = false
	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer rsk_unknown")
	req.Header.Set("X-Dev-Tenant", "t-1")
	rec = httptest.NewRecorder()
	dev.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || ok {
		t.Fatalf("an unknown key in dev mode: %d reached=%v", rec.Code, ok)
	}
}
