package httpapi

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

	"github.com/30blackbirds/resotone/internal/schema"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/users"
)

// fakeInvites is an in-memory users.InvitationAdmin. err, when set, is what
// every admin method answers, so the handlers' error mapping can be driven.
type fakeInvites struct {
	byTenant map[uuid.UUID][]users.Invitation
	created  []users.NewInvitation
	err      error
}

func (f *fakeInvites) Redeem(context.Context, uuid.UUID, uuid.UUID, string) (auth.Role, error) {
	return auth.RoleNone, nil
}

func (f *fakeInvites) HasOpen(context.Context, uuid.UUID) (bool, error) { return false, nil }

func (f *fakeInvites) CreateInvitation(_ context.Context, tenant uuid.UUID, in users.NewInvitation) (users.Invitation, error) {
	if f.err != nil {
		return users.Invitation{}, f.err
	}
	f.created = append(f.created, in)
	inv := users.Invitation{
		ID: uuid.New(), Email: strings.ToLower(in.Email), Role: in.Role.String(), Status: users.InvitationPending,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(14 * 24 * time.Hour),
	}
	f.byTenant[tenant] = append(f.byTenant[tenant], inv)
	return inv, nil
}

func (f *fakeInvites) ListInvitations(_ context.Context, tenant uuid.UUID) ([]users.Invitation, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]users.Invitation{}, f.byTenant[tenant]...), nil
}

func (f *fakeInvites) RevokeInvitation(_ context.Context, tenant, id uuid.UUID) (users.Invitation, error) {
	if f.err != nil {
		return users.Invitation{}, f.err
	}
	for i, inv := range f.byTenant[tenant] {
		if inv.ID == id {
			now := time.Now()
			inv.RevokedAt, inv.Status = &now, users.InvitationRevoked
			f.byTenant[tenant][i] = inv
			return inv, nil
		}
	}
	return users.Invitation{}, users.ErrInvitationNotFound
}

type inviteFixture struct {
	h     http.Handler
	store *fakeInvites
	logs  *bytes.Buffer
	admin uuid.UUID
}

func newInviteFixture(t *testing.T, withStore bool) inviteFixture {
	t.Helper()
	var logs bytes.Buffer
	admin := uuid.New()
	v := tokenVerifier{actors: map[string]auth.Actor{
		adminToken:      {Sub: "ada", Tenant: tenantA, Role: auth.RoleAdmin, UserID: admin},
		"person-editor": {Sub: "eve", Tenant: tenantA, Role: auth.RoleEditor},
		"other-admin":   {Sub: "bob", Tenant: tenantB, Role: auth.RoleAdmin},
	}}
	store := &fakeInvites{byTenant: map[uuid.UUID][]users.Invitation{}}
	deps := Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)},
		Verifier: v, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	}
	if withStore {
		deps.Invitations = store
	}
	return inviteFixture{h: NewRouter(deps), store: store, logs: &logs, admin: admin}
}

func (fx inviteFixture) call(method, path, bearer, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+bearer)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	fx.h.ServeHTTP(w, r)
	return w
}

func TestInvitationLifecycle(t *testing.T) {
	fx := newInviteFixture(t, true)

	w := fx.call("POST", "/api/v1/invitations", adminToken, `{"email":"`+strings.ToUpper(evePerson.Email)+`","role":"editor","expiresInDays":7}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Error("create answer may be cached")
	}
	var inv users.Invitation
	if err := json.Unmarshal(w.Body.Bytes(), &inv); err != nil {
		t.Fatal(err)
	}
	got := fx.store.created[0]
	if got.Email != strings.ToUpper(evePerson.Email) || got.Role != auth.RoleEditor || got.Days != 7 || got.CreatedBy != fx.admin {
		t.Fatalf("store asked for %+v; want the body's address, role and days, created by the caller", got)
	}

	w = fx.call("GET", "/api/v1/invitations", adminToken, "")
	var list struct {
		Invitations []users.Invitation `json:"invitations"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Invitations) != 1 {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}

	// The other tenant's admin sees none of it and cannot revoke it.
	w = fx.call("GET", "/api/v1/invitations", "other-admin", "")
	if !strings.Contains(w.Body.String(), `"invitations":[]`) {
		t.Fatalf("other tenant list: %s", w.Body)
	}
	if w = fx.call("DELETE", "/api/v1/invitations/"+inv.ID.String(), "other-admin", ""); w.Code != http.StatusNotFound {
		t.Fatalf("other tenant revoke: %d", w.Code)
	}

	w = fx.call("DELETE", "/api/v1/invitations/"+inv.ID.String(), adminToken, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"revoked"`) {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}

	logs := fx.logs.String()
	for _, event := range []string{"invitation_created", "invitation_revoked"} {
		if !strings.Contains(logs, event) {
			t.Errorf("audit log lacks %s", event)
		}
	}
	if strings.Contains(strings.ToLower(logs), evePerson.Email) {
		t.Errorf("audit log carries the address:\n%s", logs)
	}
}

func TestInvitationRequestsAreChecked(t *testing.T) {
	fx := newInviteFixture(t, true)
	for name, c := range map[string]struct {
		method, path, body string
		want               int
	}{
		"unknown role":   {"POST", "/api/v1/invitations", `{"email":"` + aPerson.Email + `","role":"owner"}`, http.StatusBadRequest},
		"not json":       {"POST", "/api/v1/invitations", `{`, http.StatusBadRequest},
		"bad id":         {"DELETE", "/api/v1/invitations/nope", "", http.StatusBadRequest},
		"no such invite": {"DELETE", "/api/v1/invitations/" + uuid.NewString(), "", http.StatusNotFound},
	} {
		if w := fx.call(c.method, c.path, adminToken, c.body); w.Code != c.want {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, c.want)
		}
	}
}

func TestInvitationStoreErrorsAreMapped(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
		text string
	}{
		{fmt.Errorf("%w: email must be one email address", users.ErrInvitationInvalid), http.StatusBadRequest, `"email must be one email address"`},
		{users.ErrInvitationExists, http.StatusConflict, "open invitation"},
		{users.ErrAlreadyMember, http.StatusConflict, "change their role"},
		{users.ErrInvitationClosed, http.StatusConflict, "already accepted"},
		{users.ErrTooManyInvitations, http.StatusConflict, "revoke one first"},
		{users.ErrInvitationNotFound, http.StatusNotFound, "no such invitation"},
		{errors.New("db down"), http.StatusInternalServerError, "internal error"},
	} {
		fx := newInviteFixture(t, true)
		fx.store.err = c.err
		for _, req := range []struct{ method, path, body string }{
			{"POST", "/api/v1/invitations", `{"email":"` + aPerson.Email + `","role":"viewer"}`},
			{"GET", "/api/v1/invitations", ""},
			{"DELETE", "/api/v1/invitations/" + uuid.NewString(), ""},
		} {
			w := fx.call(req.method, req.path, adminToken, req.body)
			if w.Code != c.want || !strings.Contains(w.Body.String(), c.text) {
				t.Errorf("%v on %s %s: %d %s; want %d with %q", c.err, req.method, req.path, w.Code, w.Body, c.want, c.text)
			}
		}
		if c.want == http.StatusInternalServerError && (strings.Contains(fx.call("GET", "/api/v1/invitations", adminToken, "").Body.String(), "db down") || !strings.Contains(fx.logs.String(), "invitations_failed")) {
			t.Error("a store failure must be logged and not shown")
		}
	}
}

func TestInvitationsAreForAdminsAndNeedAStore(t *testing.T) {
	fx := newInviteFixture(t, true)
	for _, req := range []struct{ method, path, body string }{
		{"GET", "/api/v1/invitations", ""},
		{"POST", "/api/v1/invitations", `{"email":"` + aPerson.Email + `","role":"viewer"}`},
		{"DELETE", "/api/v1/invitations/" + uuid.NewString(), ""},
	} {
		if w := fx.call(req.method, req.path, "person-editor", req.body); w.Code != http.StatusForbidden {
			t.Errorf("editor %s %s: %d, want 403", req.method, req.path, w.Code)
		}
	}
	bare := newInviteFixture(t, false)
	for _, req := range []struct{ method, path, body string }{
		{"GET", "/api/v1/invitations", ""},
		{"POST", "/api/v1/invitations", `{"email":"` + aPerson.Email + `","role":"viewer"}`},
		{"DELETE", "/api/v1/invitations/" + uuid.NewString(), ""},
	} {
		if w := bare.call(req.method, req.path, adminToken, req.body); w.Code != http.StatusNotImplemented {
			t.Errorf("no store %s %s: %d, want 501", req.method, req.path, w.Code)
		}
	}
}
