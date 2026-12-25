//go:build integration

package orgs_test

// Removing, leaving, deleting and moving: what goes, what stays, and that two
// requests at the same moment leave nothing in between.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func orgPath(org uuid.UUID) string { return "/api/v1/organisations/" + org.String() }

func memberPath(org, person uuid.UUID) string { return orgPath(org) + "/members/" + person.String() }

func projectPath(p orgs.Project) string { return "/api/v1/projects/" + p.ID.String() }

// waiting blocks until n statements in this database wait for a lock.
func (e *env) waiting(n int) {
	e.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var got int
		if err := e.admin.QueryRow(e.ctx, `select count(*) from pg_stat_activity
			where datname = current_database() and wait_event_type = 'Lock'`).Scan(&got); err != nil {
			e.t.Fatal(err)
		}
		if got >= n {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("%d statement(s) wait for a lock, want %d", got, n)
		}
	}
}

// during runs request while the transaction of change is open, and commits the
// change once the request waits for it.
func (e *env) during(change func(tx pgx.Tx) error, request func() resp) resp {
	e.t.Helper()
	tx, err := e.admin.Begin(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	if err := change(tx); err != nil {
		e.t.Fatal(err)
	}
	done := make(chan resp, 1)
	go func() { done <- request() }()
	e.waiting(1)
	if err := tx.Commit(e.ctx); err != nil {
		e.t.Fatal(err)
	}
	return <-done
}

// atOnce starts every request at the same moment and returns the answers.
func atOnce(requests ...func() resp) []resp {
	out := make([]resp, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, r := range requests {
		wg.Go(func() {
			<-start
			out[i] = r()
		})
	}
	close(start)
	wg.Wait()
	return out
}

// codes are the statuses of answers, sorted.
func codes(answers []resp) []int {
	out := make([]int, len(answers))
	for i, a := range answers {
		out[i] = a.code
	}
	slices.Sort(out)
	return out
}

func (r resp) refusal() string {
	i := strings.Index(string(r.body), `"code":"`)
	if i < 0 {
		return ""
	}
	rest := string(r.body)[i+len(`"code":"`):]
	return rest[:strings.Index(rest, `"`)]
}

// US-R026 AC-4: the organisation's row decides. A project created in, moved to
// or adopted by an organisation that is being deleted at that moment is refused.
func TestAnOrganisationBeingDeletedTakesNoProject(t *testing.T) {
	e := newEnv(t)
	from := e.org("ada", acme.Name)
	site := e.project("ada", from, testfake.Band(0).Name)
	for _, c := range []struct {
		name string
		act  func(org uuid.UUID) resp
	}{
		{"created", func(org uuid.UUID) resp {
			return e.call("ada", "POST", orgPath(org)+"/projects", "", map[string]string{"name": testfake.Band(1).Name})
		}},
		{"moved in", func(org uuid.UUID) resp {
			return e.call("ada", "POST", projectPath(site)+"/move", "", map[string]any{"orgId": org})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			org := e.org("ada", agency.Name)
			r := e.during(func(tx pgx.Tx) error {
				_, err := tx.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, org)
				return err
			}, func() resp { return c.act(org) })
			if r.code != http.StatusConflict || r.errMsg() != "the organisation is deleted" || r.refusal() != "organisation_deleted" {
				t.Errorf("answer = %d %s, want 409 the organisation is deleted", r.code, r.body)
			}
			if n := e.count(`projects where org_id = $1`, org); n != 0 {
				t.Errorf("%d project(s) in a deleted organisation", n)
			}
			// Once deleted it is not there at all.
			if r := c.act(org); r.code != http.StatusNotFound {
				t.Errorf("afterwards = %d %s, want 404", r.code, r.body)
			}
		})
	}
	t.Run("by the operator", func(t *testing.T) {
		org := e.org("ada", agency.Name)
		for name, act := range map[string]func() error{
			"created": func() error {
				_, _, err := e.store.OperatorCreateProject(e.ctx, org, uuid.Nil, testfake.Band(2).Name, "")
				return err
			},
			"moved in": func() error {
				_, err := e.store.OperatorMoveProject(e.ctx, site.ID, org, orgs.MoveOptions{AddMissing: true})
				return err
			},
		} {
			if _, err := e.admin.Exec(e.ctx, `update resonans_app.organisations set deleted_at = null where id = $1`, org); err != nil {
				t.Fatal(err)
			}
			var got error
			e.during(func(tx pgx.Tx) error {
				_, err := tx.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, org)
				return err
			}, func() resp { got = act(); return resp{} })
			if orgs.Code(got) != "organisation_deleted" {
				t.Errorf("%s = %v, want organisation_deleted", name, got)
			}
		}
		if n := e.count(`projects where org_id = $1`, org); n != 0 {
			t.Errorf("%d project(s) in a deleted organisation", n)
		}
	})
}

// US-R026 AC-4, both sides through the API: whichever comes first, no live
// project ends in a deleted organisation, and nothing deadlocks.
func TestDeletingAnOrganisationWhileAProjectArrives(t *testing.T) {
	e := newEnv(t)
	home := e.org("ada", acme.Name)
	for round := range 6 {
		org := e.org("ada", agency.Name)
		slug := e.slugOf(org)
		site := e.project("ada", home, testfake.Band(round).Name)
		got := atOnce(
			func() resp { return e.call("ada", "DELETE", orgPath(org)+"?confirm="+slug, "", nil) },
			func() resp {
				return e.call("ada", "POST", orgPath(org)+"/projects", "", map[string]string{"name": testfake.Band(0).Name})
			},
			func() resp { return e.call("ada", "POST", projectPath(site)+"/move", "", map[string]any{"orgId": org}) },
		)
		deleted := e.count(`organisations where id = $1 and deleted_at is not null`, org) == 1
		projects := e.count(`projects where org_id = $1`, org)
		if deleted != (got[0].code == http.StatusNoContent) || (deleted && projects > 0) || (!deleted && projects == 0) {
			t.Fatalf("round %d: %v, deleted %t with %d project(s)", round, codes(got), deleted, projects)
		}
		for i, r := range got {
			if r.code >= 500 {
				t.Fatalf("round %d: request %d = %d %s", round, i, r.code, r.body)
			}
		}
	}
}

// US-R046 AC-2 and US-R026 AC-4: nothing is restored into an organisation that
// is deleted, or being deleted, by an owner or by the operator.
func TestADeletedOrganisationGetsNoProjectBack(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(site)+"?confirm="+site.Slug, "", nil)
	restore := func() resp { return e.call("ada", "POST", projectPath(site)+"/restore", "", nil) }
	remove := func(tx pgx.Tx) error {
		_, err := tx.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, org)
		return err
	}
	if r := e.during(remove, restore); r.code != http.StatusConflict || r.refusal() != "organisation_deleted" {
		t.Errorf("restored during the delete = %d %s", r.code, r.body)
	}
	if r := restore(); r.code != http.StatusConflict || !strings.Contains(r.errMsg(), "restore it first") {
		t.Errorf("restored after the delete = %d %s", r.code, r.body)
	}
	if err := e.store.OperatorRestoreProject(e.ctx, site.ID); !errors.Is(err, orgs.ErrConflict) {
		t.Errorf("restored by the operator = %v, want a conflict", err)
	}
	if n := e.count(`projects where id = $1 and deleted_at is null`, site.ID); n != 0 {
		t.Error("the project is live in a deleted organisation")
	}
}

func (e *env) slugOf(org uuid.UUID) string {
	e.t.Helper()
	var slug string
	if err := e.admin.QueryRow(e.ctx, `select slug from resonans_app.organisations where id = $1`, org).Scan(&slug); err != nil {
		e.t.Fatal(err)
	}
	return slug
}

// Two projects crossing between the same two organisations lock them in the
// same order.
func TestMovesInOppositeDirectionsDoNotDeadlock(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	a, b := e.project("ada", x, testfake.Band(0).Name), e.project("ada", y, testfake.Band(1).Name)
	for round := range 8 {
		got := atOnce(
			func() resp { return e.call("ada", "POST", projectPath(a)+"/move", "", map[string]any{"orgId": y}) },
			func() resp { return e.call("ada", "POST", projectPath(b)+"/move", "", map[string]any{"orgId": x}) },
		)
		if want := []int{http.StatusOK, http.StatusOK}; !slices.Equal(codes(got), want) {
			t.Fatalf("round %d: %v (%s | %s)", round, codes(got), got[0].body, got[1].body)
		}
		x, y = y, x
	}
}

// US-R033 AC-3 and US-R030: two owners who act on each other at once. One
// succeeds; an active owner is always left, and nothing deadlocks.
func TestTwoOwnersAtOnceLeaveOne(t *testing.T) {
	demote := func(e *env, org uuid.UUID) func(sub string, target uuid.UUID) resp {
		return func(sub string, target uuid.UUID) resp {
			return e.call(sub, "PUT", memberPath(org, target), "", map[string]string{"role": "member"})
		}
	}
	for _, c := range []struct {
		name  string
		self  bool // each acts on themself, not on the other
		act   func(e *env, org uuid.UUID) func(sub string, target uuid.UUID) resp
		codes []int
	}{
		{"demote each other", false, demote, []int{200, 403}},
		{"step down", true, demote, []int{200, 409}},
		{"leave", true, func(e *env, org uuid.UUID) func(string, uuid.UUID) resp {
			return func(sub string, target uuid.UUID) resp {
				return e.call(sub, "DELETE", memberPath(org, target), "", nil)
			}
		}, []int{200, 409}},
		{"block each other", false, func(e *env, org uuid.UUID) func(string, uuid.UUID) resp {
			return func(sub string, target uuid.UUID) resp {
				return e.call(sub, "POST", memberPath(org, target)+"/disable", "", nil)
			}
		}, []int{200, 403}},
		{"remove each other", false, func(e *env, org uuid.UUID) func(string, uuid.UUID) resp {
			return func(sub string, target uuid.UUID) resp {
				return e.call(sub, "DELETE", memberPath(org, target), "", nil)
			}
		}, []int{200, 404}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			for round := range 5 {
				org := e.org("ada", acme.Name)
				ada, bo := e.person("ada"), e.join("ada", org, "bo", "owner")
				act := c.act(e, org)
				adas, bos := bo, ada
				if c.self {
					adas, bos = ada, bo
				}
				got := atOnce(func() resp { return act("ada", adas) }, func() resp { return act("bo", bos) })
				if !slices.Equal(codes(got), c.codes) {
					t.Fatalf("round %d: %v (%s | %s), want %v", round, codes(got), got[0].body, got[1].body, c.codes)
				}
				if n := e.count(`org_members where org_id = $1 and role = 'owner' and status = 'active'`, org); n != 1 {
					t.Fatalf("round %d: %d active owners", round, n)
				}
			}
		})
	}
}

// US-R031 AC-2: anyone may leave, and is gone at the next request.
func TestAnyoneMayLeave(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	for sub, role := range map[string]string{"bo": "member", "cy": "admin", "dee": "owner"} {
		id := e.join("ada", org, sub, role)
		e.grant("ada", site.ID, id, "viewer")
		e.must(http.StatusOK, sub, "GET", projectPath(site), "", nil)
		e.must(http.StatusOK, sub, "DELETE", memberPath(org, id), "", nil)
		e.must(http.StatusNotFound, sub, "GET", orgPath(org), "", nil)
		e.must(http.StatusNotFound, sub, "GET", "/api/v1/documents", site.ID.String(), nil)
		if me := e.me(sub); len(me.Orgs) != 0 {
			t.Errorf("a %s who left still has %+v", role, me.Orgs)
		}
	}
}

// openTo counts the open invitations of an organisation to an address.
func (e *env) openTo(org uuid.UUID, email string) int {
	return e.count(`org_invitations where org_id = $1 and email = $2 and accepted_at is null and revoked_at is null
		and declined_at is null and closed_at is null`, org, email)
}

// US-R031 AC-6: an open invitation to the person's address goes with the
// membership, however it ends, so it cannot let them back in. Other
// organisations' invitations stay.
func TestRemovalWithdrawsTheInvitationsToThePerson(t *testing.T) {
	for _, c := range []struct {
		name   string
		remove func(e *env, org, bo uuid.UUID) int
	}{
		{"removed", func(e *env, org, bo uuid.UUID) int {
			var rm orgs.Removal
			e.must(http.StatusOK, "ada", "DELETE", memberPath(org, bo), "", nil).json(e.t, &rm)
			return rm.InvitationsWithdrawn
		}},
		{"left", func(e *env, org, bo uuid.UUID) int {
			var rm orgs.Removal
			e.must(http.StatusOK, "bo", "DELETE", memberPath(org, bo), "", nil).json(e.t, &rm)
			return rm.InvitationsWithdrawn
		}},
		{"removed by the operator", func(e *env, org, _ uuid.UUID) int {
			if err := e.store.OperatorRemoveMember(e.ctx, org, issuer, "bo", false); err != nil {
				e.t.Fatal(err)
			}
			return 2
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			org, other := e.org("ada", acme.Name), e.org("cy", agency.Name)
			// Bo joined with one address and has another by now; both hold an invitation.
			e.person("bo")
			e.org("bo", label.Name) // so nothing is accepted by itself
			former := oldPerson.Email
			inv := e.inviteTo("ada", org, former, "member")
			bo := e.join("ada", org, "bo", "member")
			if _, err := e.admin.Exec(e.ctx, `update resonans_app.org_invitations set accepted_at = now(), accepted_by = $2 where id = $1`, inv.ID, bo); err != nil {
				t.Fatal(err)
			}
			e.invite(org, former)
			e.invite(org, boPerson.Email)
			e.invite(org, cyPerson.Email)
			e.invite(other, boPerson.Email)
			if n := c.remove(e, org, bo); n != 2 {
				t.Errorf("invitations withdrawn = %d, want 2", n)
			}
			for email, want := range map[string]int{boPerson.Email: 0, former: 0, cyPerson.Email: 1} {
				if n := e.openTo(org, email); n != want {
					t.Errorf("open invitations to %s = %d, want %d", email, n, want)
				}
			}
			if n := e.openTo(other, boPerson.Email); n != 1 {
				t.Errorf("the other organisation's invitation: %d open, want 1", n)
			}
		})
	}
}

// The person who belongs to nothing else would have accepted a left-over
// invitation by opening Studio.
func TestARemovedPersonDoesNotComeBackByThemselves(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	bo := e.join("ada", org, "bo", "member")
	e.invite(org, boPerson.Email)
	e.must(http.StatusOK, "ada", "DELETE", memberPath(org, bo), "", nil)
	if me := e.me("bo"); len(me.Orgs) != 0 || len(me.Invitations) != 0 {
		t.Errorf("after removal: %+v", me)
	}
	// An invitation sent afterwards is a new decision.
	e.inviteTo("ada", org, boPerson.Email, "member")
	if me := e.me("bo"); len(me.Orgs) != 1 {
		t.Errorf("after a new invitation: %+v", me)
	}
}

// Accepting while being removed ends outside, whichever comes first.
func TestAcceptingWhileBeingRemoved(t *testing.T) {
	e := newEnv(t)
	e.org("bo", label.Name)
	for round := range 6 {
		org := e.org("ada", acme.Name)
		bo := e.join("ada", org, "bo", "member")
		e.invite(org, boPerson.Email)
		var inv uuid.UUID
		if err := e.admin.QueryRow(e.ctx, `select id from resonans_app.org_invitations where org_id = $1`, org).Scan(&inv); err != nil {
			t.Fatal(err)
		}
		got := atOnce(
			func() resp { return e.call("ada", "DELETE", memberPath(org, bo), "", nil) },
			func() resp { return e.call("bo", "POST", acceptPath(inv), "", nil) },
		)
		if got[0].code != http.StatusOK || (got[1].code != http.StatusOK && got[1].code != http.StatusConflict) {
			t.Fatalf("round %d: %d %s | %d %s", round, got[0].code, got[0].body, got[1].code, got[1].body)
		}
		if n := e.count(`org_members where org_id = $1 and person_id = $2`, org, bo); n != 0 {
			t.Fatalf("round %d: still a member after the removal", round)
		}
	}
}

// Somebody added directly has no use for an invitation that waits.
func TestAddingAMemberWithdrawsTheirInvitations(t *testing.T) {
	e := newEnv(t)
	shared, org := e.org("ada", acme.Name), e.org("ada", agency.Name)
	bo := e.join("ada", shared, "bo", "member")
	e.inviteTo("ada", org, boPerson.Email, "admin")
	e.invite(org, cyPerson.Email)
	e.must(http.StatusCreated, "ada", "POST", orgPath(org)+"/members", "", map[string]any{"personId": bo, "role": "member"})
	if n := e.openTo(org, boPerson.Email); n != 0 {
		t.Errorf("%d open invitation(s) to a member", n)
	}
	if n := e.openTo(org, cyPerson.Email); n != 1 {
		t.Errorf("somebody else's invitation: %d open, want 1", n)
	}
}

// US-R031 AC-4: the answer names everything that stays.
func TestRemovalSaysWhatStays(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	bo := e.join("ada", org, "bo", "member")
	var rm orgs.Removal
	e.must(http.StatusOK, "ada", "DELETE", memberPath(org, bo), "", nil).json(t, &rm)
	all := strings.Join(rm.Remains, "\n")
	for _, want := range []string{"API keys", "webhooks", "authorship", "invitations the person sent"} {
		if !strings.Contains(all, want) {
			t.Errorf("remains = %q, without %q", all, want)
		}
	}
}

type listedKey struct {
	ID, Name, CreatorName string
	CreatorFormerMember   bool
}

func (e *env) keysOf(sub string, project uuid.UUID) map[string]listedKey {
	e.t.Helper()
	var list struct{ APIKeys []listedKey }
	e.must(http.StatusOK, sub, "GET", "/api/v1/api-keys", project.String(), nil).json(e.t, &list)
	out := map[string]listedKey{}
	for _, k := range list.APIKeys {
		out[k.Name] = k
	}
	return out
}

// US-R031 AC-4 and US-R047 AC-6: a key says who made it, or that they are a
// former member, once they left or the project moved away from them. The key
// itself keeps working.
func TestAKeySaysWhoMadeIt(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site := e.project("ada", x, testfake.Band(0).Name)
	pid := site.ID.String()
	keys := map[string]string{}
	bo, cy := e.join("ada", x, "bo", "admin"), e.join("ada", x, "cy", "admin")
	for _, sub := range []string{"ada", "bo", "cy"} {
		var k struct{ Key string }
		e.must(http.StatusCreated, sub, "POST", "/api/v1/api-keys", pid, map[string]string{"name": sub, "role": "viewer"}).json(t, &k)
		keys[sub] = k.Key
	}
	if k := e.keysOf("ada", site.ID)["bo"]; k.CreatorName != boPerson.Name || k.CreatorFormerMember {
		t.Errorf("a member's key = %+v", k)
	}
	e.must(http.StatusOK, "ada", "DELETE", memberPath(x, bo), "", nil)
	if k := e.keysOf("ada", site.ID)["bo"]; k.CreatorName != "" || !k.CreatorFormerMember {
		t.Errorf("a removed member's key = %+v", k)
	}
	if k := e.keysOf("ada", site.ID)["cy"]; k.CreatorFormerMember {
		t.Errorf("a remaining member's key = %+v", k)
	}
	e.must(http.StatusOK, "ada", "POST", projectPath(site)+"/move", "", map[string]any{"orgId": y})
	got := e.keysOf("ada", site.ID)
	if !got["cy"].CreatorFormerMember || got["cy"].CreatorName != "" {
		t.Errorf("after the move, a key of somebody outside = %+v", got["cy"])
	}
	if got["ada"].CreatorName != adaPerson.Name || got["ada"].CreatorFormerMember {
		t.Errorf("after the move, the owner's key = %+v", got["ada"])
	}
	for sub := range keys {
		e.must(http.StatusOK, keys[sub], "GET", "/api/v1/documents", "", nil)
	}
	_ = cy
}

// A change made from an old version deletes, moves and renames nothing.
func TestAStaleVersionChangesNothing(t *testing.T) {
	e := newEnv(t)
	org, to := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	e.must(http.StatusOK, "ada", "PATCH", projectPath(site), "", map[string]string{"name": testfake.Band(1).Name})
	empty := e.org("ada", label.Name)
	e.must(http.StatusOK, "ada", "PATCH", orgPath(empty), "", map[string]string{"name": acme.Name})
	del := orgPath(empty) + "?confirm=" + e.slugOf(empty)
	delSite := projectPath(site) + "?confirm=" + site.Slug
	stale, fresh := []string{"If-Match", `"1"`}, []string{"If-Match", `"2"`}
	e.must(http.StatusPreconditionFailed, "ada", "DELETE", del, "", nil, stale...)
	e.must(http.StatusPreconditionFailed, "ada", "DELETE", delSite, "", nil, stale...)
	e.must(http.StatusPreconditionFailed, "ada", "DELETE", delSite, "", nil, "If-Match", "garbage")
	e.must(http.StatusPreconditionFailed, "ada", "POST", projectPath(site)+"/move", "", map[string]any{"orgId": to}, stale...)
	e.must(http.StatusOK, "ada", "GET", orgPath(empty), "", nil)
	e.must(http.StatusOK, "ada", "GET", projectPath(site), "", nil)
	e.must(http.StatusOK, "ada", "POST", projectPath(site)+"/move", "", map[string]any{"orgId": to}, fresh...)
	e.must(http.StatusNoContent, "ada", "DELETE", delSite, "", nil, "If-Match", `"3"`)
	e.must(http.StatusNoContent, "ada", "DELETE", del, "", nil, fresh...)
}

// US-R025 AC-4: two edits of the same version at once: one is saved.
func TestTwoEditsOfOneVersion(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	for _, path := range []string{orgPath(org), projectPath(site)} {
		for round := range 5 {
			tag := e.must(http.StatusOK, "ada", "GET", path, "", nil).hdr.Get("ETag")
			edit := func(i int) func() resp {
				return func() resp {
					return e.call("ada", "PATCH", path, "", map[string]string{"name": testfake.Band(i).Name}, "If-Match", tag)
				}
			}
			if got := codes(atOnce(edit(1), edit(2))); !slices.Equal(got, []int{200, 412}) {
				t.Fatalf("%s round %d: %v", path, round, got)
			}
		}
	}
}

// US-R021 AC-8 and AC-9, US-R026 AC-6: one address, one organisation, also
// when two ask at once and after its organisation was deleted; and a new
// organisation holds no project.
func TestAnAddressIsGivenOnce(t *testing.T) {
	e := newEnv(t)
	e.person("ada")
	e.person("bo")
	for i := range 6 {
		body := map[string]string{"name": acme.Name, "slug": orgs.SlugFromName(testfake.Band(i).Name)}
		create := func(sub string) func() resp {
			return func() resp { return e.call(sub, "POST", "/api/v1/organisations", "", body) }
		}
		got := atOnce(create("ada"), create("bo"))
		if !slices.Equal(codes(got), []int{201, 409}) {
			t.Fatalf("round %d: %v", i, codes(got))
		}
		for _, r := range got {
			if r.code == http.StatusConflict && r.refusal() != "address_taken" {
				t.Errorf("refusal = %s, want the code address_taken", r.body)
			}
		}
	}
	org := e.org("cy", agency.Name)
	var list struct{ Projects []orgs.Project }
	e.must(http.StatusOK, "cy", "GET", orgPath(org)+"/projects", "", nil).json(t, &list)
	if len(list.Projects) != 0 {
		t.Errorf("a new organisation holds %+v", list.Projects)
	}
	slug := e.slugOf(org)
	e.deleteOrg("cy", org)
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": agency.Name, "slug": slug})
}

// snapshot is every row a project owns, as text, by table, without the
// project row and the webhook deliveries, which a delete changes.
func (e *env) snapshot(project uuid.UUID) map[string]string {
	e.t.Helper()
	out := map[string]string{}
	for table, n := range e.rowsOf(project) {
		if n == 0 || table == "projects" || table == "webhook_deliveries" {
			continue
		}
		col := "tenant_id"
		if table == "project_members" || table == "project_slugs" {
			col = "project_id"
		}
		var rows string
		if err := e.admin.QueryRow(e.ctx, `select string_agg(t::text, E'\n' order by t::text) from resonans_app.`+
			pgx.Identifier{table}.Sanitize()+` t where `+col+` = $1`, project).Scan(&rows); err != nil {
			e.t.Fatalf("%s: %v", table, err)
		}
		out[table] = rows
	}
	return out
}

// webhook adds a target with one delivery that waits, and returns the delivery.
func (e *env) webhook(project uuid.UUID) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `with t as (insert into resonans_app.webhook_targets (id, tenant_id, name, url, events)
			values (gen_random_uuid(), $1, 'build', 'https://example.test/hook', '{published}') returning id),
		ev as (insert into resonans_app.webhook_events (id, tenant_id, event_type, content_type, slug)
			values (gen_random_uuid(), $1, 'published', 'page', 'home') returning id)
		insert into resonans_app.webhook_deliveries (tenant_id, event_id, target_id) select $1, ev.id, t.id from ev, t returning id`,
		project).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) delivery(id uuid.UUID) (state, reason string) {
	e.t.Helper()
	if err := e.admin.QueryRow(e.ctx, `select state, last_error from resonans_app.webhook_deliveries where id = $1`, id).Scan(&state, &reason); err != nil {
		e.t.Fatal(err)
	}
	return state, reason
}

// US-R045 AC-4, AC-5 and AC-7: deleting fails the deliveries that wait and
// touches nothing else, a second delete finds nothing, and a restore brings
// back exactly what was there and sends nothing old.
func TestDeletingAProjectKeepsItsData(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	e.grant("ada", site.ID, e.join("ada", org, "bo", "member"), "editor")
	svc, _ := e.mediaRig()
	e.upload(svc, site.ID, "stage.png")
	e.binDocument(site.ID, "tour", 1)
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/api-keys", site.ID.String(), map[string]string{"name": "ci", "role": "viewer"})
	waiting := e.webhook(site.ID)
	before := e.snapshot(site.ID)
	for _, table := range []string{"documents", "document_versions", "assets", "api_keys", "webhook_targets", "project_members"} {
		if before[table] == "" {
			t.Fatalf("the project has no %s to keep", table)
		}
	}

	del := projectPath(site) + "?confirm=" + site.Slug
	e.must(http.StatusNoContent, "ada", "DELETE", del, "", nil)
	if state, reason := e.delivery(waiting); state != "failed" || reason != "project deleted" {
		t.Errorf("the waiting delivery is %s (%q)", state, reason)
	}
	e.must(http.StatusNotFound, "ada", "DELETE", del, "", nil)

	// A delivery that was on its way fails after the delete and is put back in
	// the queue; the restore does not send it.
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.webhook_deliveries set state = 'pending', last_error = '', completed_at = null where id = $1`, waiting); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusOK, "ada", "POST", projectPath(site)+"/restore", "", nil)
	if state, _ := e.delivery(waiting); state != "failed" {
		t.Errorf("after the restore an old delivery is %s", state)
	}
	after := e.snapshot(site.ID)
	if len(after) != len(before) {
		t.Errorf("tables with rows: %d before, %d after", len(before), len(after))
	}
	for table, rows := range before {
		if after[table] != rows {
			t.Errorf("%s changed:\n%s\n%s", table, rows, after[table])
		}
	}
}

// US-R045 AC-6: a request that was let in before the delete finishes; the next
// one finds no project.
func TestARequestInFlightFinishesWhenTheProjectIsDeleted(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	pid := site.ID.String()
	doc := map[string]any{"type": "post", "slug": "home", "title": testfake.Album(0).Title, "body": map[string]any{}}
	// The write waits on the table, after it was let in.
	tx, err := e.admin.Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	if _, err := tx.Exec(e.ctx, `lock table resonans_app.documents in share row exclusive mode`); err != nil {
		t.Fatal(err)
	}
	done := make(chan resp, 1)
	go func() { done <- e.call("ada", "POST", "/api/v1/documents", pid, doc) }()
	e.waiting(1)
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(site)+"?confirm="+site.Slug, "", nil)
	if err := tx.Commit(e.ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.code != http.StatusCreated {
		t.Errorf("the request in flight = %d %s, want 201", r.code, r.body)
	}
	doc["slug"] = "next"
	e.must(http.StatusNotFound, "ada", "POST", "/api/v1/documents", pid, doc)
}

// US-R047 AC-7: an address taken in the target stops the move, unless another
// one is asked for; the dry run says so. A deleted target is not found.
func TestMovingToATakenAddress(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site := e.project("ada", x, testfake.Band(0).Name)
	e.project("ada", y, testfake.Band(0).Name) // the same address there
	mvPath := projectPath(site) + "/move"
	var mv orgs.Move
	e.must(http.StatusOK, "ada", "POST", mvPath+"?dryRun=true", "", map[string]any{"orgId": y}).json(t, &mv)
	if !mv.SlugTaken || mv.Slug != site.Slug {
		t.Errorf("dry run = %+v, want the address marked taken", mv)
	}
	r := e.must(http.StatusConflict, "ada", "POST", mvPath, "", map[string]any{"orgId": y})
	if r.refusal() != "address_taken" {
		t.Errorf("refusal = %s", r.body)
	}
	if n := e.count(`project_slugs where org_id = $1`, y); n != 1 {
		t.Errorf("%d addresses in the target after a refusal and a dry run, want 1", n)
	}
	e.must(http.StatusBadRequest, "ada", "POST", mvPath, "", map[string]any{"orgId": y, "slug": "-bad"})
	other := orgs.SlugFromName(testfake.Band(1).Name)
	e.must(http.StatusOK, "ada", "POST", mvPath+"?dryRun=true", "", map[string]any{"orgId": y, "slug": other}).json(t, &mv)
	if mv.SlugTaken || mv.Slug != other {
		t.Errorf("dry run with an address = %+v", mv)
	}
	e.must(http.StatusOK, "ada", "POST", mvPath, "", map[string]any{"orgId": y, "slug": other}).json(t, &mv)
	if mv.Slug != other {
		t.Errorf("move = %+v", mv)
	}
	// Back again: its old address there is still its own.
	e.must(http.StatusOK, "ada", "POST", mvPath, "", map[string]any{"orgId": x, "slug": site.Slug})
	gone := e.org("ada", label.Name)
	e.deleteOrg("ada", gone)
	e.must(http.StatusNotFound, "ada", "POST", mvPath, "", map[string]any{"orgId": gone})
}

// US-R047 AC-3: the dry run names the people it is about, to an owner of both.
func TestTheDryRunNamesPeople(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site := e.project("ada", x, testfake.Band(0).Name)
	bo, cy := e.join("ada", x, "bo", "admin"), e.join("ada", x, "cy", "member")
	e.grant("ada", site.ID, cy, "editor")
	dee := e.join("ada", y, "dee", "admin")
	e.join("ada", y, "eve", "member")
	var mv orgs.Move
	e.must(http.StatusOK, "ada", "POST", projectPath(site)+"/move?dryRun=true", "", map[string]any{"orgId": y}).json(t, &mv)
	got := map[uuid.UUID]string{}
	for _, p := range mv.People {
		got[p.PersonID] = p.DisplayName
	}
	want := map[uuid.UUID]string{bo: boPerson.Name, cy: cyPerson.Name, dee: deePerson.Name}
	if len(got) != len(want) {
		t.Errorf("people = %+v, want exactly those the move is about", mv.People)
	}
	for id, name := range want {
		if got[id] != name {
			t.Errorf("person %s = %q, want %q", id, got[id], name)
		}
	}
}

// US-R047 AC-7: a single-tenant installation has one project in one place.
func TestSingleTenantModeMovesNothing(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site := e.project("ada", x, testfake.Band(0).Name)
	e.store.Single = site.ID
	r := e.must(http.StatusConflict, "ada", "POST", projectPath(site)+"/move", "", map[string]any{"orgId": y})
	if !strings.Contains(r.errMsg(), "single-tenant") {
		t.Errorf("message = %q", r.errMsg())
	}
}

// US-R050 AC-4: access through the organisation ends with the role.
func TestImplicitAccessEndsWithTheRole(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	for name, end := range map[string]func(person uuid.UUID){
		"lowered": func(p uuid.UUID) {
			e.must(http.StatusOK, "ada", "PUT", memberPath(org, p), "", map[string]string{"role": "member"})
		},
		"removed": func(p uuid.UUID) { e.must(http.StatusOK, "ada", "DELETE", memberPath(org, p), "", nil) },
	} {
		bo := e.join("ada", org, "bo", "admin")
		e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", site.ID.String(), nil)
		end(bo)
		if r := e.call("bo", "GET", "/api/v1/documents", site.ID.String(), nil); r.code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, r.code, r.body)
		}
	}
}

// US-R033 AC-4: the operator removes the last owner only when told to.
func TestTheOperatorRemovesTheLastOwnerOnlyWhenToldTo(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	if err := e.store.OperatorRemoveMember(e.ctx, org, issuer, "ada", false); !errors.Is(err, orgs.ErrConflict) || orgs.Code(err) != "last_owner" {
		t.Errorf("without the flag = %v, want a last owner conflict", err)
	}
	if n := e.count(`org_members where org_id = $1`, org); n != 1 {
		t.Fatalf("%d members after a refusal", n)
	}
	if err := e.store.OperatorRemoveMember(e.ctx, org, issuer, "ada", true); err != nil {
		t.Errorf("with the flag = %v", err)
	}
	// Anyone else needs no flag.
	org = e.org("ada", agency.Name)
	e.join("ada", org, "bo", "owner")
	if err := e.store.OperatorRemoveMember(e.ctx, org, issuer, "bo", false); err != nil {
		t.Errorf("one of two owners = %v", err)
	}
}

// A restore and a purge of the same project: one of them, never a live
// project that is gone.
func TestAPurgeWaitsForARestore(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(site)+"?confirm="+site.Slug, "", nil)
	restoring := func(table string, id uuid.UUID) func(pgx.Tx) error {
		return func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `update resonans_app.`+table+` set deleted_at = null where id = $1`, id)
			return err
		}
	}
	var got error
	e.during(restoring("projects", site.ID), func() resp { _, got = e.store.OperatorPurgeProject(e.ctx, site.ID); return resp{} })
	if !errors.Is(got, orgs.ErrConflict) || e.count(`projects where id = $1`, site.ID) != 1 {
		t.Errorf("purging a project restored at that moment = %v", got)
	}
	empty := e.org("ada", agency.Name)
	e.deleteOrg("ada", empty)
	e.during(restoring("organisations", empty), func() resp { _, got = e.store.OperatorPurgeOrganisation(e.ctx, empty); return resp{} })
	if !errors.Is(got, orgs.ErrConflict) || e.count(`organisations where id = $1`, empty) != 1 {
		t.Errorf("purging an organisation restored at that moment = %v", got)
	}
}

// The lock order: the operator waits for the organisation without holding the
// person, whom somebody accepting an invitation takes after the organisation.
func TestTheOperatorTakesTheOrganisationBeforeThePerson(t *testing.T) {
	e := newEnv(t)
	bo := e.person("bo")
	org := e.org("ada", acme.Name)
	tx, err := e.admin.Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	if _, err := tx.Exec(e.ctx, `select 1 from resonans_app.organisations where id = $1 for update`, org); err != nil {
		t.Fatal(err)
	}
	named := make(chan error, 1)
	go func() {
		named <- e.store.OperatorSetOwner(e.ctx, org, auth.Identity{Issuer: issuer, Sub: "bo"})
	}()
	e.waiting(1)
	if _, err := e.admin.Exec(e.ctx, `select 1 from resonans_app.people where id = $1 for update nowait`, bo); err != nil {
		t.Errorf("the person's row while the operator waits: %v", err)
	}
	if err := tx.Commit(e.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-named; err != nil {
		t.Errorf("set owner: %v", err)
	}
}
