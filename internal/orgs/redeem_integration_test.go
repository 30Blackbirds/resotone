//go:build integration

package orgs_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
)

func invitationsPath(org uuid.UUID) string {
	return "/api/v1/organisations/" + org.String() + "/invitations"
}

// grantOf is one project role in an invitation's body.
func grantOf(p orgs.Project, role string) map[string]any {
	return map[string]any{"projectId": p.ID, "role": role}
}

// inviteTo invites email to org as sub, with an organisation role and grants.
func (e *env) inviteTo(sub string, org uuid.UUID, email, orgRole string, grants ...map[string]any) orgs.Invitation {
	e.t.Helper()
	var inv orgs.Invitation
	e.must(http.StatusCreated, sub, "POST", invitationsPath(org), "",
		map[string]any{"email": email, "orgRole": orgRole, "grants": grants}).json(e.t, &inv)
	return inv
}

// me reads GET /api/v1/me as sub.
func (e *env) me(sub string) orgs.Me {
	e.t.Helper()
	var me orgs.Me
	e.must(http.StatusOK, sub, "GET", "/api/v1/me", "", nil).json(e.t, &me)
	return me
}

// acceptPath and declinePath are a signed-in person's answers to an invitation.
func acceptPath(id uuid.UUID) string { return "/api/v1/me/invitations/" + id.String() + "/accept" }

func declinePath(id uuid.UUID) string { return "/api/v1/me/invitations/" + id.String() + "/decline" }

// US-R020 AC-4, US-R037 AC-2 and AC-10: a person who belongs to nothing gets
// every open invitation to their verified address by opening Studio, with no
// project header and no project in the token, and is told what they got.
func TestFirstSignInAcceptsEveryOpenInvitation(t *testing.T) {
	e := newEnv(t)
	first := e.org("ada", acme.Name)
	site := e.project("ada", first, "Site")
	second := e.org("zed", agency.Name)
	e.inviteTo("ada", first, boPerson.Email, "member", grantOf(site, "editor"))
	e.inviteTo("zed", second, boPerson.Email, "admin")

	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	me := e.me("bo")
	if len(me.Orgs) != 2 || len(me.Invitations) != 0 {
		t.Fatalf("after the first sign-in: orgs %+v, invitations %+v", me.Orgs, me.Invitations)
	}
	if len(me.Accepted) != 2 || me.Accepted[0].OrgID != first || me.Accepted[1].OrgID != second {
		t.Fatalf("accepted = %+v", me.Accepted)
	}
	if g := me.Accepted[0].Granted; len(g) != 1 || g[0].ProjectID != site.ID || g[0].Role != "editor" {
		t.Errorf("granted = %+v", g)
	}
	// Said once: the next page load is an ordinary one.
	if again := e.me("bo"); len(again.Accepted) != 0 || len(again.Orgs) != 2 {
		t.Errorf("second read = %+v", again)
	}
}

// US-R037 AC-2: somebody who belongs to an organisation is asked, not joined.
func TestAPersonWithAMembershipIsAsked(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	e.org("bo", agency.Name)
	inv := e.inviteTo("ada", org, boPerson.Email, "member", grantOf(site, "editor"))
	me := e.me("bo")
	if len(me.Accepted) != 0 || len(me.Orgs) != 1 || len(me.Invitations) != 1 || me.Invitations[0].ID != inv.ID {
		t.Fatalf("me = %+v", me)
	}
	// The list says what the invitation gives.
	if g := me.Invitations[0].Grants; len(g) != 1 || g[0].ProjectName != "Site" || me.Invitations[0].OrgName != acme.Name {
		t.Errorf("invitation = %+v", me.Invitations[0])
	}
	// Nobody else sees it, and it is not theirs to answer.
	e.org("cy", label.Name)
	if other := e.me("cy"); len(other.Invitations) != 0 {
		t.Errorf("another person sees %+v", other.Invitations)
	}
	e.must(http.StatusNotFound, "cy", "POST", acceptPath(inv.ID), "", nil)
	e.must(http.StatusNotFound, "cy", "POST", declinePath(inv.ID), "", nil)
}

// US-R037 AC-1: an address the provider did not verify accepts nothing by
// signing in.
func TestAnUnverifiedAddressIsNotJoined(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.inviteTo("ada", org, malPerson.Email, "member")
	e.ver.set("mal", identity{email: malPerson.Email, verified: false})
	if me := e.me("mal"); len(me.Accepted)+len(me.Orgs)+len(me.Invitations) != 0 {
		t.Errorf("an unverified address got %+v", me)
	}
}

// US-R037 AC-5: an organisation deleted before acceptance grants nothing.
func TestADeletedOrganisationsInvitationGrantsNothing(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.org("bo", agency.Name)
	inv := e.inviteTo("ada", org, boPerson.Email, "admin")
	waiting := e.inviteTo("ada", org, cyPerson.Email, "member")
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, org); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusConflict, "bo", "POST", acceptPath(inv.ID), "", nil)
	e.ver.set("cy", identity{email: cyPerson.Email, verified: true})
	if me := e.me("cy"); len(me.Orgs)+len(me.Accepted)+len(me.Invitations) != 0 {
		t.Errorf("invitation %s to a deleted organisation gave %+v", waiting.ID, me)
	}
	var n int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.org_members where org_id = $1`, org).Scan(&n); err != nil || n != 1 {
		t.Errorf("members of the deleted organisation = %d, %v; want its owner only", n, err)
	}
}

// US-R037 AC-6: accepting raises a role and never lowers one, in the
// organisation and in a project. The person joins between the invitation and
// their answer: a member's address cannot be invited.
func TestAcceptingNeverLowersARole(t *testing.T) {
	for name, c := range map[string]struct {
		org, project         string // held
		invOrg, invProject   string // invited to
		wantOrg, wantProject string
	}{
		"lower":                   {"admin", "publisher", "member", "viewer", "admin", "publisher"},
		"a reviewer to an editor": {"member", "reviewer", "member", "editor", "member", "editor"},
		"an editor to a reviewer": {"member", "editor", "member", "reviewer", "member", "editor"},
		"a viewer to a reviewer":  {"member", "viewer", "member", "reviewer", "member", "reviewer"},
		"higher":                  {"member", "viewer", "admin", "developer", "admin", "developer"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			org := e.org("ada", acme.Name)
			site := e.project("ada", org, "Site")
			e.org("bo", agency.Name)
			inv := e.inviteTo("ada", org, boPerson.Email, c.invOrg, grantOf(site, c.invProject))
			bo := e.join("ada", org, "bo", c.org)
			e.grant("ada", site.ID, bo, c.project)
			var acc orgs.Acceptance
			e.must(http.StatusOK, "bo", "POST", acceptPath(inv.ID), "", nil).json(t, &acc)
			var orgRole, projectRole string
			if err := e.admin.QueryRow(e.ctx, `select om.role, pm.role from resonans_app.org_members om
				join resonans_app.project_members pm on pm.org_id = om.org_id and pm.person_id = om.person_id
				where om.org_id = $1 and om.person_id = $2`, org, bo).Scan(&orgRole, &projectRole); err != nil {
				t.Fatal(err)
			}
			if orgRole != c.wantOrg || projectRole != c.wantProject || acc.OrgRole != c.wantOrg {
				t.Errorf("roles = %s and %s (answered %s), want %s and %s", orgRole, projectRole, acc.OrgRole, c.wantOrg, c.wantProject)
			}
		})
	}
}

// race sends both requests at the same moment and returns their statuses.
func (e *env) race(sub string, paths ...string) []int {
	codes := make([]int, len(paths))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, p := range paths {
		wg.Go(func() {
			<-start
			codes[i] = e.call(sub, "POST", p, "", nil).code
		})
	}
	close(start)
	wg.Wait()
	return codes
}

// US-R037 AC-8 and US-R009 AC-3: two answers at once, one wins, whether they
// come from Studio or from the mailed link, where declining asks for no
// sign-in. Several rounds, because one round may happen to run them one after
// the other.
func TestTwoAnswersAtOnceOneWins(t *testing.T) {
	l := &links{tokens: map[string]string{}}
	e := newEnv(t, func(e *env) { e.links = l })
	e.org("bo", agency.Name)
	byLink := func(answer string) string {
		return "/api/v1/invitation-links/" + l.token(boPerson.Email) + "/" + answer
	}
	for round := range 4 {
		org := e.org("ada", acme.Name)
		inv := e.inviteTo("ada", org, boPerson.Email, "member")
		codes := e.race("bo", acceptPath(inv.ID), acceptPath(inv.ID))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
			t.Fatalf("round %d: accept twice = %v", round, codes)
		}

		for name, answers := range map[string]func(id uuid.UUID) []string{ // accept, decline
			"in Studio":                 func(id uuid.UUID) []string { return []string{acceptPath(id), declinePath(id)} },
			"accept here, link decline": func(id uuid.UUID) []string { return []string{acceptPath(id), byLink("decline")} },
			"both by link":              func(uuid.UUID) []string { return []string{byLink("accept"), byLink("decline")} },
		} {
			org = e.org("ada", acme.Name)
			inv = e.inviteTo("ada", org, boPerson.Email, "member")
			codes = e.race("bo", answers(inv.ID)...)
			accepted, declined := codes[0] == http.StatusOK, codes[1] == http.StatusNoContent
			if accepted == declined || (!accepted && codes[0] != http.StatusConflict) || (!declined && codes[1] != http.StatusConflict) {
				t.Fatalf("round %d, %s: accept and decline = %v", round, name, codes)
			}
			var member bool
			if err := e.admin.QueryRow(e.ctx, `select exists (select 1 from resonans_app.org_members m join resonans_app.people p on p.id = m.person_id
				where m.org_id = $1 and p.email = $2)`, org, boPerson.Email).Scan(&member); err != nil || member != accepted {
				t.Fatalf("round %d, %s: member = %t after %v, %v", round, name, member, codes, err)
			}
		}
	}
}

// US-R037 AC-9: a blocked or an erased person redeems nothing.
func TestABlockedOrErasedPersonRedeemsNothing(t *testing.T) {
	t.Run("blocked in the organisation", func(t *testing.T) {
		e := newEnv(t)
		org := e.org("ada", acme.Name)
		e.person("bo")
		inv := e.inviteTo("ada", org, boPerson.Email, "admin")
		bo := e.joinQuietly(org, "bo", "member")
		e.must(http.StatusOK, "ada", "POST", "/api/v1/organisations/"+org.String()+"/members/"+bo.String()+"/disable", "", nil)
		r := e.must(http.StatusForbidden, "bo", "POST", acceptPath(inv.ID), "", nil)
		if r.errMsg() != "account disabled" {
			t.Errorf("message = %q", r.errMsg())
		}
		if me := e.me("bo"); len(me.Accepted) != 0 || me.Orgs[0].Status != "disabled" || me.Orgs[0].Role != "member" {
			t.Errorf("a blocked person got %+v", me)
		}
	})
	t.Run("erased", func(t *testing.T) {
		e := newEnv(t)
		org := e.org("ada", acme.Name)
		bo := e.person("bo")
		e.inviteTo("ada", org, boPerson.Email, "admin")
		if _, err := e.admin.Exec(e.ctx, `update resonans_app.people set status = 'erased', erased_at = now(), display_name = '', email = null where id = $1`, bo); err != nil {
			t.Fatal(err)
		}
		acc, err := e.store.AcceptOpen(e.ctx, bo, boPerson.Email)
		if orgs.Status(err) != http.StatusForbidden || len(acc) != 0 {
			t.Errorf("an erased person accepted %+v, %v", acc, err)
		}
		// Their page still answers, with nothing on it.
		if me := e.me("bo"); len(me.Accepted)+len(me.Orgs) != 0 {
			t.Errorf("an erased person got %+v", me)
		}
	})
}

// joinQuietly adds a person who already signed in to org, without the sign-in
// join does: with an open invitation that would accept it.
func (e *env) joinQuietly(org uuid.UUID, sub, role string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source)
		select $1, id, $3, 'manual' from resonans_app.people where sub = $2 returning person_id`, org, sub, role).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// US-R037 AC-11: the inviter's rights are not looked at again.
func TestAnInvitationOutlivesItsInviter(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	cy := e.join("ada", org, "cy", "admin")
	e.org("bo", agency.Name)
	inv := e.inviteTo("cy", org, boPerson.Email, "admin", grantOf(site, "admin"))
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/organisations/"+org.String()+"/members/"+cy.String(), "", nil)
	var acc orgs.Acceptance
	e.must(http.StatusOK, "bo", "POST", acceptPath(inv.ID), "", nil).json(t, &acc)
	if acc.OrgRole != "admin" || len(acc.Granted) != 1 {
		t.Errorf("acceptance after the inviter left = %+v", acc)
	}
}

// US-R009 AC-5: declining closes the invitation and changes nothing else.
func TestDecliningChangesNothingElse(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	own := e.org("bo", agency.Name)
	e.project("bo", own, "Own site")
	before := e.me("bo")
	inv := e.inviteTo("ada", org, boPerson.Email, "admin")
	e.must(http.StatusNoContent, "bo", "POST", declinePath(inv.ID), "", nil)
	after := e.me("bo")
	if after.Person != before.Person || len(after.Orgs) != 1 || after.Orgs[0].Role != "owner" ||
		len(after.Orgs[0].Projects) != 1 || len(after.Invitations) != 0 {
		t.Errorf("before %+v, after %+v", before, after)
	}
}

// US-R027 AC-2 and AC-5: the member list says status, last sign-in and where
// the membership came from, and is never stored.
func TestMemberListFields(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.inviteTo("ada", org, boPerson.Email, "member")
	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	e.me("bo")
	r := e.must(http.StatusOK, "ada", "GET", "/api/v1/organisations/"+org.String()+"/members", "", nil)
	if cc := r.hdr.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	var list struct {
		Members []struct {
			Email, Role, Status, Source, LastLoginAt string
		}
	}
	r.json(t, &list)
	source := map[string]string{}
	for _, m := range list.Members {
		if m.Status != "active" || m.LastLoginAt == "" {
			t.Errorf("member = %+v", m)
		}
		source[m.Email] = m.Source
	}
	if source[boPerson.Email] != "invitation" || source[adaPerson.Email] != "creator" {
		t.Errorf("sources = %v", source)
	}
}

// US-R035 AC-2 with US-R036: a project admin who is an ordinary member sees
// and withdraws the invitations to projects they administer, learns nothing
// about the other projects in them, and sees no others.
func TestAProjectAdminsInvitations(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	secret := e.project("ada", org, "Secret")
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", site.ID, bo, "admin")
	both := e.inviteTo("ada", org, cyPerson.Email, "member", grantOf(site, "editor"), grantOf(secret, "viewer"))
	other := e.inviteTo("ada", org, diPerson.Email, "member", grantOf(secret, "viewer"))
	plain := e.inviteTo("ada", org, deePerson.Email, "admin")

	r := e.must(http.StatusOK, "bo", "GET", invitationsPath(org), "", nil)
	if cc := r.hdr.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	var list struct{ Invitations []orgs.Invitation }
	r.json(t, &list)
	if len(list.Invitations) != 1 || list.Invitations[0].ID != both.ID {
		t.Fatalf("a project admin sees %+v", list.Invitations)
	}
	if g := list.Invitations[0].Grants; len(g) != 1 || g[0].ProjectID != site.ID {
		t.Errorf("grants shown = %+v", g)
	}
	e.must(http.StatusNotFound, "bo", "DELETE", invitationsPath(org)+"/"+other.ID.String(), "", nil)
	e.must(http.StatusNotFound, "bo", "DELETE", invitationsPath(org)+"/"+plain.ID.String(), "", nil)
	var gone orgs.Invitation
	e.must(http.StatusOK, "bo", "DELETE", invitationsPath(org)+"/"+both.ID.String(), "", nil).json(t, &gone)
	if gone.Status != "revoked" || len(gone.Grants) != 1 {
		t.Errorf("withdrawn = %+v", gone)
	}

	// An editor of the project, and an admin of another organisation's
	// project, administer nothing here.
	cy := e.join("ada", org, "eve", "member")
	e.grant("ada", site.ID, cy, "developer")
	e.must(http.StatusForbidden, "eve", "GET", invitationsPath(org), "", nil)
	away := e.org("eve", agency.Name)
	e.project("eve", away, "Away")
	e.must(http.StatusForbidden, "eve", "GET", invitationsPath(org), "", nil)
	e.org("zed", label.Name)
	e.must(http.StatusNotFound, "zed", "GET", invitationsPath(org), "", nil)
}

// US-R035 AC-6: the refusal says what to do instead.
func TestInvitingAMemberSaysToChangeTheirRole(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.join("ada", org, "bo", "member")
	r := e.must(http.StatusConflict, "ada", "POST", invitationsPath(org), "", map[string]any{"email": boPerson.Email})
	if r.errMsg() != "a member already has this address; change their role instead" {
		t.Errorf("message = %q", r.errMsg())
	}
}

// US-R037 AC-2 and AC-10: what a first sign-in accepted is reported also when
// the request is about a project: a header left over from another person, or
// the project in the token.
func TestAcceptedIsReportedWhateverProjectTheRequestNames(t *testing.T) {
	for name, tc := range map[string]struct{ header, token, single bool }{
		"project header": {header: true},
		"token tenant":   {token: true},
		"single tenant":  {token: true, header: true, single: true},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, func(e *env) { e.fixedProject = tc.single })
			org := e.org("ada", acme.Name)
			site := e.project("ada", org, "Site")
			e.inviteTo("ada", org, boPerson.Email, "member", grantOf(site, "editor"))
			id := identity{email: boPerson.Email, verified: true}
			header := ""
			if tc.token {
				id.tenant = site.ID.String()
			}
			if tc.header {
				header = site.ID.String()
			}
			e.ver.set("bo", id)
			var me orgs.Me
			e.must(http.StatusOK, "bo", "GET", "/api/v1/me", header, nil).json(t, &me)
			if len(me.Accepted) != 1 || len(me.Accepted[0].Granted) != 1 || me.Accepted[0].Granted[0].ProjectID != site.ID {
				t.Errorf("accepted = %+v", me.Accepted)
			}
		})
	}
}

// A newcomer's own answer is what counts: naming a project in the request
// accepts nothing before they declined.
func TestDecliningWithAProjectHeaderDeclines(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	inv := e.inviteTo("ada", org, boPerson.Email, "member", grantOf(site, "editor"))
	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	e.must(http.StatusNoContent, "bo", "POST", declinePath(inv.ID), site.ID.String(), nil)
	if me := e.me("bo"); len(me.Orgs) != 0 {
		t.Errorf("declined, and yet a member: %+v", me.Orgs)
	}
}

// US-R036: a grant on a project that was deleted is marked, so the invitation
// can be sent again without it.
func TestAGrantOnADeletedProjectIsMarkedGone(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	other := e.org("ada", agency.Name)
	kept, deleted, moved := e.project("ada", org, "Kept"), e.project("ada", org, "Deleted"), e.project("ada", org, "Moved")
	e.org("bo", label.Name)
	e.inviteTo("ada", org, boPerson.Email, "member", grantOf(kept, "editor"), grantOf(deleted, "editor"), grantOf(moved, "viewer"))
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`update resonans_app.projects set deleted_at = now() where id = $1`, []any{deleted.ID}},
		{`update resonans_app.projects set org_id = $2 where id = $1`, []any{moved.ID, other}},
	} {
		if _, err := e.admin.Exec(e.ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(who string, grants []orgs.Grant) {
		t.Helper()
		if len(grants) != 3 {
			t.Fatalf("%s: grants = %+v", who, grants)
		}
		for _, g := range grants {
			if g.Gone != (g.ProjectID != kept.ID) {
				t.Errorf("%s: grant %+v", who, g)
			}
		}
	}
	var list struct {
		Invitations []orgs.Invitation `json:"invitations"`
	}
	e.must(http.StatusOK, "ada", "GET", invitationsPath(org), "", nil).json(t, &list)
	check("inviter", list.Invitations[0].Grants)
	check("invited", e.me("bo").Invitations[0].Grants)
}

// Each refusal of an invitation has a code of its own to branch on.
func TestInvitationRefusalsHaveCodes(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.join("ada", org, "bo", "member")
	e.inviteTo("ada", org, cyPerson.Email, "member")
	refused := func(status int, code, sub, path string, body any) {
		t.Helper()
		var got struct{ Code, Error string }
		e.must(status, sub, "POST", path, "", body).json(t, &got)
		if got.Code != code || got.Error == "" {
			t.Errorf("refusal = %+v, want code %q", got, code)
		}
	}
	invite := func(email string) map[string]any { return map[string]any{"email": email} }
	refused(http.StatusConflict, "already_member", "ada", invitationsPath(org), invite(boPerson.Email))
	refused(http.StatusConflict, "already_invited", "ada", invitationsPath(org), invite(cyPerson.Email))
	refused(http.StatusBadRequest, "invalid_email", "ada", invitationsPath(org), invite("nobody"))
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_invitations (org_id, email, org_role, expires_at)
		select $1, 'cap' || g || '@example.test', 'member', now() + interval '1 day' from generate_series(1, $2) g`,
		org, orgs.DefaultCaps.OpenInvitationsPerOrg); err != nil {
		t.Fatal(err)
	}
	refused(http.StatusConflict, "too_many_invitations", "ada", invitationsPath(org), invite(oneMorePerson.Email))

	// A person at their own cap is told that, not that the invitation closed.
	dee := e.person("dee")
	if _, err := e.admin.Exec(e.ctx, `with o as (insert into resonans_app.organisations (name, slug)
		select 'cap ' || g, 'cap-' || g from generate_series(1, $2::int) g returning id)
		insert into resonans_app.org_members (org_id, person_id, role, source) select id, $1, 'member', 'manual' from o`,
		dee, orgs.DefaultCaps.OrgsPerPerson); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Exec(e.ctx, `delete from resonans_app.org_invitations where org_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	inv := e.inviteTo("ada", org, deePerson.Email, "member")
	refused(http.StatusConflict, "too_many_organisations", "dee", acceptPath(inv.ID), nil)
}
