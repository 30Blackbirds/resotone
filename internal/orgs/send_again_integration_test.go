//go:build integration

package orgs_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/orgs"
)

// again is the body that sends an invitation to email once more, in place of old.
func again(old orgs.Invitation, email, orgRole string, grants ...map[string]any) map[string]any {
	return map[string]any{"email": email, "orgRole": orgRole, "grants": grants, "replaces": old.ID}
}

// linkStatus is what the link with token says about its invitation.
func (e *env) linkStatus(token string) string {
	e.t.Helper()
	var view orgs.Invitation
	e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+token, "", nil).json(e.t, &view)
	return view.Status
}

// US-R036 AC-4: sending again makes a new invitation with a link of its own,
// and the earlier link stops working. At the organisation's cap too: one takes
// the place of the other.
func TestSendAgainReplacesTheInvitation(t *testing.T) {
	l := &links{tokens: map[string]string{}}
	e := newEnv(t, func(e *env) { e.links = l })
	org := e.org("ada", acme.Name)
	p := e.project("ada", org, "Site")
	old := e.inviteTo("ada", org, boPerson.Email, "member", grantOf(p, "editor"))
	oldLink := l.token(boPerson.Email)
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_invitations (org_id, email, org_role, expires_at)
		select $1, 'cap' || g || '@example.test', 'member', now() + interval '1 day' from generate_series(1, $2) g`,
		org, orgs.DefaultCaps.OpenInvitationsPerOrg-1); err != nil {
		t.Fatal(err)
	}

	var sent orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", invitationsPath(org), "", again(old, boPerson.Email, "member", grantOf(p, "editor"))).json(t, &sent)
	if sent.ID == old.ID || sent.Status != "pending" || len(sent.Grants) != 1 || sent.Grants[0].Role != "editor" {
		t.Errorf("sent again = %+v", sent)
	}
	if n := e.openTo(org, boPerson.Email); n != 1 {
		t.Errorf("%d open invitations, want 1", n)
	}
	if s := e.linkStatus(oldLink); s != "revoked" {
		t.Errorf("the earlier link = %s", s)
	}
	e.person("bo") // belongs to nothing: joins from the new one
	e.must(http.StatusOK, "bo", "GET", projectPath(p), "", nil)
	if s := e.linkStatus(l.token(boPerson.Email)); s != "accepted" {
		t.Errorf("the new link = %s", s)
	}
}

// US-R036 AC-9: whatever stops the new invitation leaves the old one open and
// its link working.
func TestARefusedSendAgainChangesNothing(t *testing.T) {
	l := &links{tokens: map[string]string{}}
	e := newEnv(t, func(e *env) { e.links = l })
	org := e.org("ada", acme.Name)
	e.join("ada", org, "di", "admin")
	gone := e.project("ada", org, "Gone")
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(gone)+"?confirm="+gone.Slug, "", nil)

	refuse := func(name, sub string, want int, code string, body map[string]any) {
		t.Helper()
		r := e.call(sub, "POST", invitationsPath(org), "", body)
		if r.code != want || r.refusal() != code {
			t.Errorf("%s = %d %s, want %d %q", name, r.code, r.body, want, code)
		}
	}
	owner := e.inviteTo("ada", org, cyPerson.Email, "owner")
	refuse("an owner's invitation by an admin", "di", http.StatusForbidden, "", again(owner, cyPerson.Email, "owner"))
	refuse("another address", "ada", http.StatusBadRequest, "", again(owner, fayPerson.Email, "member"))
	refuse("a deleted project", "ada", http.StatusBadRequest, "", again(owner, cyPerson.Email, "member", grantOf(gone, "viewer")))
	refuse("an unknown invitation", "ada", http.StatusNotFound, "", again(orgs.Invitation{ID: uuid.New()}, cyPerson.Email, "owner"))
	refuse("an invitation of another organisation", "ada", http.StatusNotFound, "",
		again(e.inviteTo("ada", e.org("ada", label.Name), cyPerson.Email, "member"), cyPerson.Email, "member"))
	// Refused last of all, after the old one was withdrawn in the transaction.
	e.person("eve")
	member := e.inviteTo("ada", org, evePerson.Email, "member")
	e.joinQuietly(org, "eve", "member")
	refuse("a member's address", "ada", http.StatusConflict, "already_member", again(member, evePerson.Email, "member"))
	if s := e.linkStatus(l.token(evePerson.Email)); s != "pending" || e.openTo(org, evePerson.Email) != 1 {
		t.Errorf("after the refusal the link = %s", s)
	}
}

// US-R036 AC-9: only an invitation that waits can be sent again. One that was
// answered or withdrawn stays as it is.
func TestAClosedInvitationIsNotSentAgain(t *testing.T) {
	e := newEnv(t)
	e.org("bo", agency.Name) // answers invitations themselves
	for name, closeIt := range map[string]func(org uuid.UUID, in orgs.Invitation){
		"accepted": func(_ uuid.UUID, in orgs.Invitation) {
			e.must(http.StatusOK, "bo", "POST", acceptPath(in.ID), "", nil)
		},
		"declined": func(_ uuid.UUID, in orgs.Invitation) {
			e.must(http.StatusNoContent, "bo", "POST", declinePath(in.ID), "", nil)
		},
		"withdrawn": func(org uuid.UUID, in orgs.Invitation) {
			e.must(http.StatusOK, "ada", "DELETE", invitationsPath(org)+"/"+in.ID.String(), "", nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			org := e.org("ada", acme.Name)
			in := e.inviteTo("ada", org, boPerson.Email, "member")
			closeIt(org, in)
			r := e.must(http.StatusConflict, "ada", "POST", invitationsPath(org), "", again(in, boPerson.Email, "member"))
			if r.refusal() != "invitation_closed" || e.openTo(org, boPerson.Email) != 0 {
				t.Errorf("refusal = %s, open = %d", r.body, e.openTo(org, boPerson.Email))
			}
		})
	}
	// One that expired since the page was read is sent again like any other.
	org := e.org("ada", acme.Name)
	in := e.inviteTo("ada", org, boPerson.Email, "member")
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.org_invitations set expires_at = now() - interval '1 minute' where id = $1`, in.ID); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusCreated, "ada", "POST", invitationsPath(org), "", again(in, boPerson.Email, "member"))
}

// US-R036 AC-9: two people who send it again at once leave one open invitation,
// and one that is accepted at the same moment is either accepted or replaced.
func TestSendAgainAtTheSameMoment(t *testing.T) {
	e := newEnv(t)
	e.org("bo", agency.Name)
	for round := range 6 {
		org := e.org("ada", acme.Name)
		e.join("ada", org, "di", "admin")
		in := e.inviteTo("ada", org, boPerson.Email, "member")
		send := func(sub string) func() resp {
			return func() resp {
				return e.call(sub, "POST", invitationsPath(org), "", again(in, boPerson.Email, "member"))
			}
		}
		if got := codes(atOnce(send("ada"), send("di"))); !slices.Equal(got, []int{http.StatusCreated, http.StatusConflict}) || e.openTo(org, boPerson.Email) != 1 {
			t.Fatalf("round %d: twice = %v, %d open", round, got, e.openTo(org, boPerson.Email))
		}

		org = e.org("ada", acme.Name)
		in = e.inviteTo("ada", org, boPerson.Email, "member")
		got := atOnce(send("ada"), func() resp { return e.call("bo", "POST", acceptPath(in.ID), "", nil) })
		joined := e.count(`org_members m join resonans_app.people p on p.id = m.person_id where m.org_id = $1 and p.email = $2`, org, boPerson.Email) == 1
		accepted, sent := got[1].code == http.StatusOK, got[0].code == http.StatusCreated
		if accepted == sent || joined != accepted || (e.openTo(org, boPerson.Email) == 1) != sent {
			t.Fatalf("round %d: sent %s, accepted %s, joined %v, %d open", round, got[0].body, got[1].body, joined, e.openTo(org, boPerson.Email))
		}
	}
}

// US-R036 AC-9: somebody whose first sign-in waits while their invitation is
// sent again joins from the new one.
func TestFirstSignInWhileTheInvitationIsSentAgain(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	in := e.inviteTo("ada", org, boPerson.Email, "member")
	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	var me orgs.Me
	e.during(func(tx pgx.Tx) error {
		if _, err := tx.Exec(e.ctx, `select 1 from resonans_app.organisations where id = $1 for update`, org); err != nil {
			return err
		}
		if _, err := tx.Exec(e.ctx, `update resonans_app.org_invitations set revoked_at = now() where id = $1`, in.ID); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `insert into resonans_app.org_invitations (org_id, email, org_role, expires_at)
			values ($1, $2, 'member', now() + interval '1 day')`, org, boPerson.Email)
		return err
	}, func() resp { return e.call("bo", "GET", "/api/v1/me", "", nil) }).json(t, &me)
	if len(me.Accepted) != 1 || me.Accepted[0].OrgID != org || len(me.Orgs) != 1 {
		t.Errorf("accepted = %+v, organisations = %+v", me.Accepted, me.Orgs)
	}
}

// US-R036 AC-10: a project admin who is an ordinary member sends again what
// they could have sent themselves, and not an invitation that also reaches a
// project they do not administer.
func TestAProjectAdminSendsTheirOwnInvitationsAgain(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	mine, other := e.project("ada", org, "Mine"), e.project("ada", org, "Other")
	e.grant("ada", mine.ID, e.join("ada", org, "di", "member"), "admin")
	send := func(want int, in orgs.Invitation, email string) resp {
		t.Helper()
		return e.must(want, "di", "POST", invitationsPath(org), "", again(in, email, "member", grantOf(mine, "editor")))
	}

	send(http.StatusCreated, e.inviteTo("ada", org, boPerson.Email, "member", grantOf(mine, "editor")), boPerson.Email)
	send(http.StatusNotFound, e.inviteTo("ada", org, cyPerson.Email, "member", grantOf(other, "editor")), cyPerson.Email)

	both := e.inviteTo("ada", org, deePerson.Email, "member", grantOf(mine, "editor"), grantOf(other, "viewer"))
	if r := send(http.StatusForbidden, both, deePerson.Email); r.refusal() != "other_projects" {
		t.Errorf("refusal = %s", r.body)
	}
	var list struct{ Invitations []orgs.Invitation }
	e.must(http.StatusOK, "ada", "GET", invitationsPath(org), "", nil).json(t, &list)
	i := slices.IndexFunc(list.Invitations, func(in orgs.Invitation) bool { return in.ID == both.ID })
	if i < 0 || list.Invitations[i].Status != "pending" || len(list.Invitations[i].Grants) != 2 {
		t.Errorf("after the refusal = %+v", list.Invitations)
	}
	// The other project is gone: nothing is lost by leaving it out.
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(other)+"?confirm="+other.Slug, "", nil)
	send(http.StatusCreated, both, deePerson.Email)
}
