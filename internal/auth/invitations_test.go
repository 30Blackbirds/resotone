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

	"github.com/google/uuid"
)

// fakeInvitations records what the middleware asked and answers with fixed values.
type fakeInvitations struct {
	open      bool
	openErr   error
	role      Role
	redeemErr error
	redeemed  []string // the addresses Redeem was asked about
	openCalls int
}

func (f *fakeInvitations) Redeem(_ context.Context, _, _ uuid.UUID, email string) (Role, error) {
	f.redeemed = append(f.redeemed, email)
	return f.role, f.redeemErr
}

func (f *fakeInvitations) HasOpen(context.Context, uuid.UUID) (bool, error) {
	f.openCalls++
	return f.open, f.openErr
}

type fakeLookup struct {
	email  string
	err    error
	tokens []string
	subs   []string
}

func (f *fakeLookup) VerifiedEmail(_ context.Context, token, sub string) (string, error) {
	f.tokens = append(f.tokens, token)
	f.subs = append(f.subs, sub)
	return f.email, f.err
}

type inviteRun struct {
	code  int
	actor Actor
	token string
	logs  string
}

// runInvite sends one request whose token has the given email claims through the
// middleware with a user store, invitations and (optionally) a UserInfo lookup.
func runInvite(t *testing.T, users UserStore, inv Invitations, lookup EmailLookup, emailClaims map[string]any) inviteRun {
	t.Helper()
	priv, set := testKeys(t)
	v := verifierWith(t, set, VerifierConfig{})
	claims := map[string]any{DefaultTenantClaim: tenantUUID, "sub": "ada"}
	for k, val := range emailClaims {
		claims[k] = val
	}
	token := mint(t, priv, claims)
	var logs bytes.Buffer
	var seen Actor
	var ok bool
	h := NewMiddleware(v, Options{
		Users: users, Invitations: inv, UserInfo: lookup,
		Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})(capture(&seen, &ok))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return inviteRun{code: rec.Code, actor: seen, token: token, logs: logs.String()}
}

var verified = map[string]any{"email": strings.ToUpper(adaPerson.Email), "email_verified": true}

func TestInvitationGivesANewUserTheRoleFromTheVerifiedTokenEmail(t *testing.T) {
	inv := &fakeInvitations{role: RoleEditor}
	lookup := &fakeLookup{}
	got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New()}}, inv, lookup, verified)
	if got.actor.Role != RoleEditor {
		t.Fatalf("role = %v, want editor from the invitation", got.actor.Role)
	}
	if len(inv.redeemed) != 1 || inv.redeemed[0] != strings.ToUpper(adaPerson.Email) {
		t.Fatalf("redeemed %v, want the token's address once", inv.redeemed)
	}
	if len(lookup.tokens) != 0 || inv.openCalls != 0 {
		t.Fatalf("UserInfo asked %d times, HasOpen %d times; the token's verified address is enough", len(lookup.tokens), inv.openCalls)
	}
	if !strings.Contains(got.logs, "invitation_redeemed") || strings.Contains(got.logs, "Example.org") {
		t.Fatalf("log should record the redemption without the address:\n%s", got.logs)
	}
}

func TestInvitationIsNotConsultedForAUserWhoHasARole(t *testing.T) {
	inv := &fakeInvitations{role: RoleAdmin}
	got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New(), Role: RoleViewer}}, inv, &fakeLookup{}, verified)
	if got.actor.Role != RoleViewer || len(inv.redeemed) != 0 {
		t.Fatalf("role %v after %d redeems; an assigned role must not be touched", got.actor.Role, len(inv.redeemed))
	}
}

func TestInvitationIsNeverMatchedOnAnUnverifiedAddress(t *testing.T) {
	inv := &fakeInvitations{role: RoleAdmin, open: true}
	lookup := &fakeLookup{} // the provider vouches for nothing
	// The operator keeps unverified addresses as labels; they still may not
	// redeem an invitation.
	priv, set := testKeys(t)
	v := verifierWith(t, set, VerifierConfig{AllowUnverifiedEmail: true})
	var seen Actor
	var ok bool
	h := NewMiddleware(v, Options{Users: &fakeUsers{rec: UserRecord{ID: uuid.New()}}, Invitations: inv, UserInfo: lookup})(capture(&seen, &ok))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+mint(t, priv, map[string]any{
		DefaultTenantClaim: tenantUUID, "email": adaPerson.Email, "email_verified": false,
	}))
	h.ServeHTTP(httptest.NewRecorder(), req)
	if seen.Email != adaPerson.Email || seen.EmailVerified {
		t.Fatalf("actor email %q verified=%v; want the label kept and marked unverified", seen.Email, seen.EmailVerified)
	}
	if seen.Role != RoleNone || len(inv.redeemed) != 0 {
		t.Fatalf("role %v after redeeming %v; an unverified address must not redeem", seen.Role, inv.redeemed)
	}
	if len(lookup.tokens) != 1 {
		t.Fatalf("UserInfo asked %d times; with no verified address in the token it is the one to ask", len(lookup.tokens))
	}
}

func TestInvitationFallsBackToUserInfoWhileAnInvitationIsOpen(t *testing.T) {
	inv := &fakeInvitations{role: RolePublisher, open: true}
	lookup := &fakeLookup{email: adaPerson.Email}
	got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New()}}, inv, lookup, nil)
	if got.actor.Role != RolePublisher {
		t.Fatalf("role = %v, want publisher via UserInfo", got.actor.Role)
	}
	if len(lookup.tokens) != 1 || lookup.tokens[0] != got.token || lookup.subs[0] != "ada" {
		t.Fatalf("UserInfo asked with %v for %v; want the caller's own token and sub", lookup.tokens, lookup.subs)
	}
	if len(inv.redeemed) != 1 || inv.redeemed[0] != adaPerson.Email {
		t.Fatalf("redeemed %v", inv.redeemed)
	}
}

func TestInvitationDoesNotAskUserInfoWhenNothingIsOpen(t *testing.T) {
	inv := &fakeInvitations{role: RoleEditor, open: false}
	lookup := &fakeLookup{email: adaPerson.Email}
	got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New()}}, inv, lookup, nil)
	if got.actor.Role != RoleNone || len(lookup.tokens) != 0 || len(inv.redeemed) != 0 {
		t.Fatalf("role %v, %d UserInfo calls, %d redeems; want none of them", got.actor.Role, len(lookup.tokens), len(inv.redeemed))
	}
}

func TestInvitationWithoutUserInfoNeedsTheTokenAddress(t *testing.T) {
	inv := &fakeInvitations{role: RoleEditor, open: true}
	got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New()}}, inv, nil, nil)
	if got.actor.Role != RoleNone || inv.openCalls != 0 {
		t.Fatalf("role %v after %d HasOpen calls; without UserInfo there is nothing to ask", got.actor.Role, inv.openCalls)
	}
}

func TestInvitationUserInfoWithoutAVerifiedAddressRedeemsNothing(t *testing.T) {
	inv := &fakeInvitations{role: RoleEditor, open: true}
	got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New()}}, inv, &fakeLookup{}, nil)
	if got.actor.Role != RoleNone || len(inv.redeemed) != 0 {
		t.Fatalf("role %v, redeemed %v", got.actor.Role, inv.redeemed)
	}
}

func TestInvitationFailuresLeaveTheUserWithoutARole(t *testing.T) {
	boom := errors.New("boom")
	for name, c := range map[string]struct {
		inv    *fakeInvitations
		lookup *fakeLookup
		claims map[string]any
		event  string
	}{
		"has-open fails": {&fakeInvitations{openErr: boom}, &fakeLookup{}, nil, "invitation_lookup_failed"},
		"userinfo fails": {&fakeInvitations{open: true, role: RoleEditor}, &fakeLookup{err: boom}, nil, "userinfo_failed"},
		"redeem fails":   {&fakeInvitations{redeemErr: boom}, &fakeLookup{}, verified, "invitation_redeem_failed"},
	} {
		got := runInvite(t, &fakeUsers{rec: UserRecord{ID: uuid.New()}}, c.inv, c.lookup, c.claims)
		if got.code != http.StatusNoContent || got.actor.Role != RoleNone {
			t.Errorf("%s: status %d role %v; want the request through with no role (the handler refuses it)", name, got.code, got.actor.Role)
		}
		if !strings.Contains(got.logs, c.event) {
			t.Errorf("%s: log lacks %s:\n%s", name, c.event, got.logs)
		}
	}
}

func TestInvitationFailureWithoutLoggerIsQuiet(t *testing.T) {
	priv, set := testKeys(t)
	v := verifierWith(t, set, VerifierConfig{})
	var seen Actor
	var ok bool
	inv := &fakeInvitations{redeemErr: errors.New("boom"), role: RoleEditor}
	h := NewMiddleware(v, Options{Users: &fakeUsers{rec: UserRecord{ID: uuid.New()}}, Invitations: inv})(capture(&seen, &ok))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+mint(t, priv, map[string]any{DefaultTenantClaim: tenantUUID, "email": aPerson.Email, "email_verified": true}))
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !ok || seen.Role != RoleNone {
		t.Fatalf("ok=%v role=%v", ok, seen.Role)
	}
	inv.redeemErr = nil
	h.ServeHTTP(httptest.NewRecorder(), req)
	if seen.Role != RoleEditor {
		t.Fatalf("role = %v after a successful redeem without a logger", seen.Role)
	}
}

func TestEmailVerifiedIsReportedOnTheActor(t *testing.T) {
	priv, set := testKeys(t)
	v := verifierWith(t, set, VerifierConfig{})
	for name, c := range map[string]struct {
		claims map[string]any
		want   bool
	}{
		"verified":     {map[string]any{"email": aPerson.Email, "email_verified": true}, true},
		"not verified": {map[string]any{"email": aPerson.Email, "email_verified": false}, false},
		"no address":   {map[string]any{"email_verified": true}, false},
		"too long":     {map[string]any{"email": strings.Repeat("a", maxProfileRunes) + "@b.example", "email_verified": true}, false},
	} {
		a, err := v.Verify(context.Background(), mint(t, priv, c.claims))
		if err != nil {
			t.Fatal(err)
		}
		if a.EmailVerified != c.want {
			t.Errorf("%s: EmailVerified = %v, want %v", name, a.EmailVerified, c.want)
		}
	}
}
