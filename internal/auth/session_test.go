package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

type fakeSessions struct {
	actor Actor
	err   error
}

func (f fakeSessions) VerifySession(context.Context, string) (Actor, error) { return f.actor, f.err }

func serve(h http.Handler, hdr ...string) int {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// A session token is resolved like a verified token: the person record and
// the role; an unknown session is 401 and a store failure 503.
func TestSessionBearer(t *testing.T) {
	id := uuid.New()
	users := &fakeUsers{rec: UserRecord{ID: id, Role: RoleEditor}}
	person := Actor{Issuer: "resotone", Sub: id.String(), Email: "m@example.org", EmailVerified: true}
	var seen Actor
	var ok bool
	h := NewMiddleware(nil, Options{Users: users, Sessions: fakeSessions{actor: person}})(capture(&seen, &ok))
	if code := serve(h, "Authorization", "Bearer "+SessionPrefix+"abc", ProjectHeader, tenantUUID); code != http.StatusNoContent {
		t.Fatalf("session = %d", code)
	}
	if !ok || seen.UserID != id || seen.Role != RoleEditor || seen.Issuer != "resotone" {
		t.Errorf("actor = %+v", seen)
	}
	if len(users.calls) != 1 || users.calls[0].Sub != id.String() || users.calls[0].Tenant.String() != tenantUUID {
		t.Errorf("login = %+v", users.calls)
	}

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	refused := NewMiddleware(nil, Options{Users: users, Logger: quiet, Sessions: fakeSessions{err: ErrInvalidSession}})(capture(&seen, &ok))
	if code := serve(refused, "Authorization", "Bearer "+SessionPrefix+"abc"); code != http.StatusUnauthorized {
		t.Errorf("unknown session = %d", code)
	}
	down := NewMiddleware(nil, Options{Users: users, Logger: quiet, Sessions: fakeSessions{err: errors.New("db down")}})(capture(&seen, &ok))
	if code := serve(down, "Authorization", "Bearer "+SessionPrefix+"abc"); code != http.StatusServiceUnavailable {
		t.Errorf("store down = %d", code)
	}
	disabled := NewMiddleware(nil, Options{Users: &fakeUsers{rec: UserRecord{ID: id, Disabled: true}}, Sessions: fakeSessions{actor: person}})(capture(&seen, &ok))
	if code := serve(disabled, "Authorization", "Bearer "+SessionPrefix+"abc"); code != http.StatusForbidden {
		t.Errorf("disabled person = %d", code)
	}
	noUsers := NewMiddleware(nil, Options{Sessions: fakeSessions{actor: person}})(capture(&seen, &ok))
	if code := serve(noUsers, "Authorization", "Bearer "+SessionPrefix+"abc"); code != http.StatusNoContent || seen.Sub != id.String() {
		t.Errorf("without a user store = %d %+v", code, seen)
	}
}

// With accounts as the only sign-in, a request without a credential is 401,
// and the dev header counts only when the operator opted into dev auth.
func TestSessionsWithoutVerifier(t *testing.T) {
	var seen Actor
	var ok bool
	strict := NewMiddleware(nil, Options{Sessions: fakeSessions{}})(capture(&seen, &ok))
	if code := serve(strict); code != http.StatusUnauthorized {
		t.Errorf("no credential = %d", code)
	}
	if code := serve(strict, devTenantHeader, tenantUUID); code != http.StatusUnauthorized {
		t.Errorf("dev header without the opt-in = %d", code)
	}
	if code := serve(strict, "Authorization", "Bearer not-a-session"); code != http.StatusUnauthorized {
		t.Errorf("another bearer = %d", code)
	}
	dev := NewMiddleware(nil, Options{Sessions: fakeSessions{}, DevHeader: true})(capture(&seen, &ok))
	if code := serve(dev, devTenantHeader, tenantUUID); code != http.StatusNoContent || seen.Role != RoleAdmin {
		t.Errorf("dev header with the opt-in = %d %+v", code, seen)
	}
}
