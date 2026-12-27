//go:build integration

package orgs_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
)

// links stands in for the accounts service: it records the token of every
// invitation and mails nothing, or fails when told to.
type links struct {
	mu     sync.Mutex
	tokens map[string]string // by address
	mail   bool
	fail   bool
}

func (l *links) UndeliveredInvitations(context.Context, []uuid.UUID) (map[uuid.UUID]bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fail {
		return nil, errors.New("queue down")
	}
	return nil, nil
}

func (l *links) MailInvitation(_ context.Context, in orgs.Invitation, token, inviter string) (string, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tokens[in.Email] = token
	if l.fail {
		return "https://studio.example.test/invite#" + token, false, errors.New("queue down")
	}
	return "https://studio.example.test/invite#" + token, l.mail, nil
}

func (l *links) token(email string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokens[email]
}

// tamper changes a token's last character to a different one. Replacing it with a fixed
// letter is not enough: in a 32-byte token the last character is one of only 16 values, so
// a fixed "A" leaves the token valid about one run in sixteen.
func tamper(token string) string {
	last := "A"
	if strings.HasSuffix(token, last) {
		last = "E"
	}
	return token[:len(token)-1] + last
}

// US-R008/R009 in the organisations package: an invitation's link shows what it
// invites to without a sign-in, is accepted only by the invited address, and is
// declined by whoever holds it.
func TestInvitationLinkRoutes(t *testing.T) {
	l := &links{tokens: map[string]string{}}
	e := newEnv(t, func(e *env) { e.links = l })
	org := e.org("ada", acme.Name)
	p := e.project("ada", org, "Site")
	path := "/api/v1/organisations/" + org.String() + "/invitations"

	var created struct {
		Mailed bool   `json:"mailed"`
		Link   string `json:"link"`
	}
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{
		"email": boPerson.Email, "grants": []map[string]string{{"projectId": p.ID.String(), "role": "editor"}},
	}).json(t, &created)
	token := l.token(boPerson.Email)
	if created.Mailed || created.Link != "https://studio.example.test/invite#"+token || token == "" {
		t.Fatalf("not mailed: %+v, token %q", created, token)
	}
	l.mail = true
	created.Mailed, created.Link = false, ""
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": cyPerson.Email}).json(t, &created)
	if !created.Mailed || created.Link != "" {
		t.Errorf("mailed: %+v; the link goes only to the invitee", created)
	}
	l.fail = true
	created.Mailed, created.Link = false, ""
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": deePerson.Email}).json(t, &created)
	if created.Mailed || created.Link == "" {
		t.Errorf("mail failed: %+v; the inviter gets the link", created)
	}

	var view orgs.Invitation
	e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+token, "", nil).json(t, &view)
	if view.OrgName != acme.Name || view.InviterName != adaPerson.Name || view.Status != "pending" || len(view.Grants) != 1 || view.Grants[0].ProjectName != "Site" {
		t.Errorf("view = %+v", view)
	}
	e.must(http.StatusNotFound, "", "GET", "/api/v1/invitation-links/garbage", "", nil)
	e.must(http.StatusNotFound, "", "GET", "/api/v1/invitation-links/"+tamper(l.token(cyPerson.Email)), "", nil)

	// Only the invited, verified address accepts.
	e.person("eve")
	e.must(http.StatusForbidden, "eve", "POST", "/api/v1/invitation-links/"+token+"/accept", "", nil)
	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	e.must(http.StatusOK, "bo", "POST", "/api/v1/invitation-links/"+token+"/accept", "", nil)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/projects/"+p.ID.String(), "", nil)
	e.must(http.StatusConflict, "bo", "POST", "/api/v1/invitation-links/"+token+"/accept", "", nil)
	e.must(http.StatusConflict, "", "POST", "/api/v1/invitation-links/"+token+"/decline", "", nil)

	cy := l.token(cyPerson.Email)
	e.must(http.StatusNoContent, "", "POST", "/api/v1/invitation-links/"+cy+"/decline", "", nil)
	e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+cy, "", nil).json(t, &view)
	if view.Status != "declined" {
		t.Errorf("after decline = %s", view.Status)
	}

	// Expired: 410 on accept and decline.
	dee := l.token(deePerson.Email)
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.org_invitations set expires_at = now() - interval '1 minute' where email = '`+deePerson.Email+`'`); err != nil {
		t.Fatal(err)
	}
	e.ver.set("dee", identity{email: deePerson.Email, verified: true})
	e.must(http.StatusGone, "dee", "POST", "/api/v1/invitation-links/"+dee+"/accept", "", nil)
	e.must(http.StatusGone, "", "POST", "/api/v1/invitation-links/"+dee+"/decline", "", nil)

	// The organisation is deleted: its open invitations read as revoked.
	l.fail = false
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": fayPerson.Email})
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, org); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+l.token(fayPerson.Email), "", nil).json(t, &view)
	if view.Status != "revoked" {
		t.Errorf("invitation of a deleted organisation = %s", view.Status)
	}
}

// Without an organisations store the link routes say so.
func TestInvitationLinkRoutesUnconfigured(t *testing.T) {
	var a *orgs.API
	for _, h := range []http.HandlerFunc{a.LinkInvitation, a.DeclineLink} {
		r := newRecorder(h, "GET", "/x")
		if r != http.StatusNotImplemented {
			t.Errorf("unconfigured = %d", r)
		}
	}
}

func newRecorder(h http.HandlerFunc, method, path string) int {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(method, path, nil))
	return rec.Code
}
