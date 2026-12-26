package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (f *fakeKeys) VerifyDeliveryKey(ctx context.Context, key string) (Actor, error) {
	return f.VerifyKey(ctx, key)
}

// US-R336 AC-4: the prefix says what a key is for, and only two accesses exist.
func TestDeliveryAccessPrefixes(t *testing.T) {
	for access, want := range map[DeliveryAccess]struct {
		prefix string
		valid  bool
	}{
		DeliveryPublished: {"rk_pub_", true},
		DeliveryPreview:   {"rk_prv_", true},
		"":                {APIKeyPrefix, false},
		"admin":           {APIKeyPrefix, false},
	} {
		if access.KeyPrefix() != want.prefix || access.Valid() != want.valid {
			t.Errorf("%q: prefix %q, valid %t; want %q, %t", access, access.KeyPrefix(), access.Valid(), want.prefix, want.valid)
		}
	}
}

// A delivery key stands for its own project on the delivery API, whatever else
// the request says.
func TestDeliveryKeyAuthenticatesItsOwnProject(t *testing.T) {
	project, other := uuid.NewString(), uuid.NewString()
	keys := &fakeKeys{actors: map[string]Actor{"rk_pub_good": {Sub: "apikey:1", Tenant: project, Delivery: DeliveryPublished}}}
	for _, c := range []struct {
		name  string
		opts  ServiceOptions
		authz string
		scope []string
		want  int
	}{
		{"key alone", ServiceOptions{Keys: keys}, "Bearer rk_pub_good", nil, 204},
		{"its own project in the header", ServiceOptions{Keys: keys}, "Bearer rk_pub_good", []string{strings.ToUpper(project)}, 204},
		{"another project in the header", ServiceOptions{Keys: keys}, "Bearer rk_pub_good", []string{other}, 403},
		{"another project in a second header", ServiceOptions{Keys: keys}, "Bearer rk_pub_good", []string{project, other}, 403},
		{"no project in the header", ServiceOptions{Keys: keys}, "Bearer rk_pub_good", []string{"nonsense"}, 403},
		{"unknown key", ServiceOptions{Keys: keys}, "Bearer rk_pub_unknown", nil, 401},
		{"unknown key where the header is trusted", ServiceOptions{TrustHeaderWithoutToken: true, Keys: keys}, "Bearer rk_prv_unknown", []string{project}, 401},
		{"another credential where the header is trusted", ServiceOptions{TrustHeaderWithoutToken: true, Keys: keys}, "Bearer something-else", []string{project}, 401},
		{"no key store", ServiceOptions{}, "Bearer rk_pub_good", nil, 401},
		{"script key", ServiceOptions{Keys: keys}, "Bearer rsk_any", []string{project}, 401},
	} {
		t.Run(c.name, func(t *testing.T) {
			var seen Actor
			var ok bool
			r := httptest.NewRequest(http.MethodGet, "/delivery/v1/page", nil)
			r.Header.Set("Authorization", c.authz)
			for _, s := range c.scope {
				r.Header.Add(ScopeOrgHeader, s)
			}
			w := httptest.NewRecorder()
			ServiceMiddleware(c.opts)(capture(&seen, &ok)).ServeHTTP(w, r)
			if w.Code != c.want || ok != (c.want == 204) {
				t.Fatalf("%d, reached %t; want %d", w.Code, ok, c.want)
			}
			if ok && (seen.Tenant != project || seen.Delivery != DeliveryPublished) {
				t.Errorf("actor = %+v", seen)
			}
		})
	}
}

// US-R336 AC-10, US-R366: a refusal names no key, in the answer or the log.
func TestRefusedDeliveryKeyIsNeverWrittenDown(t *testing.T) {
	const key = "rk_prv_not-a-real-key-value"
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	for name, c := range map[string]struct {
		err  error
		want int
	}{
		"refused":           {ErrInvalidKey, http.StatusUnauthorized},
		"store unavailable": {errors.New("connection to 10.0.0.7 refused"), http.StatusServiceUnavailable},
	} {
		logs.Reset()
		var seen Actor
		var ok bool
		r := httptest.NewRequest(http.MethodGet, "/delivery/v1/page", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		ServiceMiddleware(ServiceOptions{Keys: &fakeKeys{err: c.err}, Logger: logger})(capture(&seen, &ok)).ServeHTTP(w, r)
		if w.Code != c.want || ok {
			t.Errorf("%s: %d reached=%t, want %d", name, w.Code, ok, c.want)
		}
		if out := logs.String() + w.Body.String(); logs.Len() == 0 || strings.Contains(out, "not-a-real-key") || strings.Contains(w.Body.String(), "10.0.0.7") {
			t.Errorf("%s: written: %s", name, out)
		}
	}
}

// US-R366 AC-2: a refusal says what is wrong, and a cause the store does not
// name is an unknown key. AC-7: every one of them counts, a missing key does
// not, and over the limit the answer is 429 with the time to wait.
func TestRefusedDeliveryKeySaysWhy(t *testing.T) {
	for name, c := range map[string]struct {
		authz, reason, body string
		err                 error
		counted             int
	}{
		"missing":      {"", "missing", "missing delivery key: send it as Authorization: Bearer <key>", nil, 0},
		"blank":        {"Bearer  ", "missing", "missing delivery key: send it as Authorization: Bearer <key>", nil, 0},
		"other scheme": {"Basic abc", "missing", "missing delivery key: send it as Authorization: Bearer <key>", nil, 0},
		"malformed":    {"Bearer x", "malformed", "malformed delivery key: a whole key starts with rk_pub_ or rk_prv_", ErrKeyMalformed, 1},
		"unknown":      {"Bearer x", "unknown", "unknown delivery key", ErrInvalidKey, 1},
		"revoked":      {"Bearer x", "revoked", "revoked delivery key", ErrKeyRevoked, 1},
		"expired":      {"Bearer x", "expired", "expired delivery key", ErrKeyExpired, 1},
	} {
		for _, wait := range []time.Duration{0, 1500 * time.Millisecond} {
			var logs bytes.Buffer
			var seen Actor
			var reached bool
			counted := 0
			opts := ServiceOptions{
				Keys: &fakeKeys{err: c.err}, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
				WrongKeys: func(*http.Request) time.Duration { counted++; return wait },
			}
			r := httptest.NewRequest(http.MethodGet, "/delivery/v1/page", nil)
			r.Header.Set("Authorization", c.authz)
			w := httptest.NewRecorder()
			ServiceMiddleware(opts)(capture(&seen, &reached)).ServeHTTP(w, r)

			want, body, retry := http.StatusUnauthorized, c.body, ""
			if wait > 0 && c.counted > 0 {
				want, body, retry = http.StatusTooManyRequests, "too many wrong delivery keys from this address, try again later", "2"
			}
			var got struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("%s: %s: %v", name, w.Body, err)
			}
			if w.Code != want || got.Error != body || w.Header().Get("Retry-After") != retry || counted != c.counted || reached {
				t.Errorf("%s, wait %s: %d %q, Retry-After %q, counted %d, reached %t", name, wait, w.Code, got.Error, w.Header().Get("Retry-After"), counted, reached)
			}
			if !strings.Contains(logs.String(), "delivery_key_refused reason="+c.reason) || !strings.Contains(logs.String(), fmt.Sprintf("limited=%t", retry != "")) {
				t.Errorf("%s, wait %s: log %q", name, wait, logs.String())
			}
		}
	}
}

// US-R366 AC-7: a right key is not counted, nor is a key nobody could check or
// one that names another project in the header.
func TestOnlyWrongDeliveryKeysCount(t *testing.T) {
	project := uuid.NewString()
	good := map[string]Actor{"rk_pub_good": {Tenant: project, Delivery: DeliveryPublished}}
	for name, c := range map[string]struct {
		keys  *fakeKeys
		scope string
		want  int
	}{
		"right key":         {&fakeKeys{actors: good}, "", 204},
		"another project":   {&fakeKeys{actors: good}, uuid.NewString(), 403},
		"store unavailable": {&fakeKeys{err: errors.New("down")}, "", 503},
	} {
		var seen Actor
		var reached bool
		r := httptest.NewRequest(http.MethodGet, "/delivery/v1/page", nil)
		r.Header.Set("Authorization", "Bearer rk_pub_good")
		if c.scope != "" {
			r.Header.Set(ScopeOrgHeader, c.scope)
		}
		w := httptest.NewRecorder()
		ServiceMiddleware(ServiceOptions{Keys: c.keys, WrongKeys: func(*http.Request) time.Duration {
			t.Errorf("%s was counted", name)
			return time.Hour
		}})(capture(&seen, &reached)).ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s = %d, want %d", name, w.Code, c.want)
		}
	}
}

// US-R336 AC-7: the editor API refuses a delivery key before anything else
// looks at it, also in development and without a key store.
func TestEditorAPIRefusesDeliveryKeys(t *testing.T) {
	keys := &fakeKeys{actors: map[string]Actor{"rk_pub_good": {Tenant: "t-1", Role: RoleAdmin}}}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	for name, h := range map[string]func(http.Handler) http.Handler{
		"with keys":      NewMiddleware(neverVerifier{t}, Options{Keys: keys, Logger: logger}),
		"without keys":   NewMiddleware(neverVerifier{t}, Options{}),
		"in development": NewMiddleware(nil, Options{Keys: keys, DevHeader: true}),
	} {
		var seen Actor
		var ok bool
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		r.Header.Set("Authorization", "Bearer rk_pub_good")
		r.Header.Set(devTenantHeader, "t-1")
		w := httptest.NewRecorder()
		h(capture(&seen, &ok)).ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized || ok {
			t.Errorf("%s: %d reached=%t", name, w.Code, ok)
		}
	}
	if len(keys.asked) != 0 {
		t.Errorf("the key store was asked %d times", len(keys.asked))
	}
	if out := logs.String(); !strings.Contains(out, "api_key_refused") || strings.Contains(out, "rk_pub_") {
		t.Errorf("log = %q, want the refusal without the key", out)
	}
}
