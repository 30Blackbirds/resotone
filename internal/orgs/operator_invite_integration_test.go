//go:build integration

package orgs_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// US-R073 AC-8: the operator invites the first owner of an organisation nobody
// is in, and whoever has the invited address becomes it.
func TestTheOperatorInvitesTheFirstOwner(t *testing.T) {
	e := newEnv(t)
	f := e.feed()
	org, _, err := e.store.OperatorCreateOrg(e.ctx, acme.Name, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	f.Settle()
	in, err := e.store.OperatorInvite(e.ctx, org, "  "+strings.ToUpper(boPerson.Email), "owner", false)
	if err != nil || in.Email != boPerson.Email || in.Link == "" || in.CreatedBy != nil {
		t.Fatalf("invitation = %+v, %v", in, err)
	}
	f.Expect("invite", activity.Actor{Kind: activity.BySystem}, entries{org: {`invitation.created {"role":"owner"}`}})

	var view orgs.Invitation
	e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+in.Link, "", nil).json(t, &view)
	if view.OrgName != acme.Name || view.InviterName != "" || view.OrgRole != "owner" || view.Status != "pending" {
		t.Errorf("the link shows %+v", view)
	}
	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	e.must(http.StatusOK, "bo", "POST", "/api/v1/invitation-links/"+in.Link+"/accept", "", nil)
	e.must(http.StatusConflict, "bo", "POST", "/api/v1/invitation-links/"+in.Link+"/accept", "", nil)
	e.project("bo", org, "Site")
	var o orgs.Organisation
	e.must(http.StatusOK, "bo", "GET", orgPath(org), "", nil).json(t, &o)
	if o.Role != "owner" {
		t.Errorf("role = %q", o.Role)
	}
}

// US-R073 AC-8: the refusals of an invitation made in Studio, each of which
// changes nothing.
func TestTheOperatorsInvitationIsRefusedAsInStudio(t *testing.T) {
	e := newEnv(t)
	org, gone := e.org("ada", acme.Name), e.org("ada", agency.Name)
	e.exec(`update resonans_app.organisations set deleted_at = now() where id = $1`, gone)
	e.inviteTo("ada", org, cyPerson.Email, "member")
	before := e.everything()
	for name, c := range map[string]struct {
		org         uuid.UUID
		email, role string
		want        error
		says        string
	}{
		"unknown organisation": {uuid.New(), boPerson.Email, "owner", orgs.ErrNotFound, ""},
		"deleted organisation": {gone, boPerson.Email, "owner", orgs.ErrNotFound, ""},
		"no address":           {org, "no address", "owner", orgs.ErrInvalid, "one email address"},
		"no such role":         {org, boPerson.Email, "editor", orgs.ErrInvalid, "orgRole"},
		"a member":             {org, adaPerson.Email, "owner", orgs.ErrConflict, "already has this address"},
		"invited already":      {org, cyPerson.Email, "owner", orgs.ErrConflict, "--replace"},
	} {
		if _, err := e.store.OperatorInvite(e.ctx, c.org, c.email, c.role, false); !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s = %v", name, err)
		}
	}
	e.store.Caps.OpenInvitationsPerOrg = 1
	if _, err := e.store.OperatorInvite(e.ctx, org, boPerson.Email, "owner", false); orgs.Code(err) != "too_many_invitations" {
		t.Errorf("over the cap = %v", err)
	}
	for table, rows := range e.everything() {
		if rows != before[table] {
			t.Errorf("the refusals changed %s", table)
		}
	}
}

// US-R073 AC-8: a link that was lost is made again. The new invitation has the
// role asked for and the project roles of the earlier one, whose link ends.
func TestTheOperatorReplacesAnInvitation(t *testing.T) {
	e := newEnv(t)
	f := e.feed()
	org := e.org("ada", acme.Name)
	site, gone := e.project("ada", org, "Site"), e.project("ada", org, "Gone")
	e.inviteTo("ada", org, boPerson.Email, "member",
		map[string]any{"projectId": site.ID, "role": "editor"}, map[string]any{"projectId": gone.ID, "role": "viewer"})
	e.exec(`update resonans_app.projects set deleted_at = now() where id = $1`, gone.ID)
	e.store.Caps.OpenInvitationsPerOrg = 1 // the one it replaces makes room
	f.Settle()
	status := func(link string) string {
		var v orgs.Invitation
		e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+link, "", nil).json(t, &v)
		return v.Status
	}
	replace := func(entry string) orgs.Invitation {
		t.Helper()
		in, err := e.store.OperatorInvite(e.ctx, org, boPerson.Email, "admin", true)
		if err != nil {
			t.Fatal(err)
		}
		f.Expect("replace", activity.Actor{Kind: activity.BySystem}, entries{org: {entry}})
		has := func(g orgs.Grant) bool { return g.ProjectID == site.ID && g.Role == "editor" }
		if in.OrgRole != "admin" || len(in.Grants) != 1 || !slices.ContainsFunc(in.Grants, has) {
			t.Errorf("replaced by %+v", in)
		}
		return in
	}
	first := replace(`invitation.renewed {"from":"member","role":"admin"}`)
	second := replace("invitation.renewed") // with the same role
	if a, b := status(first.Link), status(second.Link); a != "revoked" || b != "pending" {
		t.Errorf("the links are %s and %s", a, b)
	}
	// One that ran out is renewed the same way.
	e.exec(`update resonans_app.org_invitations set expires_at = now() - interval '1 minute' where id = $1`, second.ID)
	f.Settle()
	if third := replace("invitation.renewed"); status(third.Link) != "pending" {
		t.Error("an expired invitation was not renewed")
	}
	// Nothing to replace is an invitation like any other.
	if _, err := e.store.OperatorInvite(e.ctx, e.org("ada", agency.Name), boPerson.Email, "member", true); err != nil {
		t.Errorf("nothing to replace = %v", err)
	}
}
