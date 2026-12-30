//go:build integration

package orgs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/secret"
)

type lookup struct {
	email string
	err   error
	calls int
}

func (l *lookup) VerifiedEmail(context.Context, string, string) (string, error) {
	l.calls++
	return l.email, l.err
}

// A token without a verified address: the provider's UserInfo is asked, but
// only while some invitation is open.
func TestInvitationsByTheProvidersVerifiedAddress(t *testing.T) {
	l := &lookup{email: boPerson.Email}
	e := newEnv(t, func(e *env) { e.userInfo = l })
	e.ver.set("bo", identity{email: boPerson.Email, verified: false})
	e.org("bo", boPerson.Name+"'s own") // a member of something: accepts from /me
	before := l.calls
	var me orgs.Me
	e.must(http.StatusOK, "bo", "GET", "/api/v1/me", "", nil).json(t, &me)
	if l.calls != before {
		t.Errorf("UserInfo asked with no invitation open")
	}
	org := e.org("ada", "X")
	var inv orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/organisations/"+org.String()+"/invitations", "", map[string]any{"email": boPerson.Email}).json(t, &inv)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/me", "", nil).json(t, &me)
	if len(me.Invitations) != 1 {
		t.Fatalf("invitations by UserInfo address = %+v", me.Invitations)
	}
	l.err = errors.New("provider down")
	e.must(http.StatusOK, "bo", "GET", "/api/v1/me", "", nil).json(t, &me)
	if len(me.Invitations) != 0 {
		t.Errorf("a failed UserInfo still matched %+v", me.Invitations)
	}
	e.must(http.StatusNotFound, "bo", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/accept", "", nil)
	l.err = nil
	e.must(http.StatusOK, "bo", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/accept", "", nil)
}

// With its database gone, every person route answers an error, never a
// success or a leak.
func TestPersonRoutesWithTheStoreDown(t *testing.T) {
	e := newEnv(t)
	e.person("ada")
	dead, err := pgxpool.New(e.ctx, e.app.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	dead.Close()
	store := orgs.NewStore(dead)
	store.Jobs = jobs.NewStore(dead)
	e.api.Store = store
	var logs bytes.Buffer
	e.api.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	id := uuid.NewString()
	fivehundreds := 0
	token, _ := secret.New()
	for _, rt := range (&httpapi.Handlers{}).PersonRoutes() {
		method, path, _ := strings.Cut(rt.Pattern, " ")
		if strings.Contains(path, "/me/account") || strings.HasPrefix(path, "/api/v1/auth/") {
			continue // the accounts routes do not use this store; internal/accounts has their cell
		}
		path = strings.ReplaceAll(path, "{token}", token)
		for strings.Contains(path, "{") {
			i, j := strings.Index(path, "{"), strings.Index(path, "}")
			path = path[:i] + id + path[j+1:]
		}
		var body any
		if method == "POST" || method == "PUT" || method == "PATCH" {
			body = map[string]any{}
		}
		r := e.call("ada", method, path+"?confirm=x", "", body)
		switch r.code {
		case http.StatusInternalServerError:
			fivehundreds++
		case http.StatusBadRequest, http.StatusForbidden:
		default:
			t.Errorf("%s with the store down = %d %s", rt.Pattern, r.code, r.body)
		}
	}
	if fivehundreds < 20 {
		t.Errorf("only %d routes reached the store", fivehundreds)
	}
	// The log names the route: the path of an invitation link is its secret.
	if strings.Contains(logs.String(), token) || !strings.Contains(logs.String(), "/api/v1/invitation-links/{token}") {
		t.Errorf("log of the failures:\n%s", logs.String())
	}
}

// The operator's commands refuse what does not exist or does not fit.
func TestOperatorRefusals(t *testing.T) {
	e := newEnv(t)
	ctx := e.ctx
	owner := auth.Identity{Issuer: issuer, Sub: "ops"}
	org, _, err := e.store.OperatorCreateOrg(ctx, agency.Name, agency.Slug, &owner)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := e.store.OperatorCreateOrg(ctx, "Other", "other", nil)
	if err != nil {
		t.Fatal(err)
	}
	unknown := uuid.New()
	check := func(name string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s = %v, want %v", name, err, want)
		}
	}
	rename := func(org uuid.UUID, name, slug string) error {
		_, err := e.store.OperatorRenameOrg(ctx, org, name, slug)
		return err
	}
	check("rename unknown", rename(unknown, "X", ""), orgs.ErrNotFound)
	check("rename to a taken slug", rename(org, "", "other"), orgs.ErrConflict)
	check("rename to a bad slug", rename(org, "", "-x"), orgs.ErrInvalid)
	check("rename to a bad name", rename(org, " ", ""), orgs.ErrInvalid)
	_, err = e.store.OperatorRestoreOrg(ctx, unknown)
	check("restore unknown org", err, orgs.ErrNotFound)
	_, err = e.store.OperatorRestoreProject(ctx, unknown)
	check("restore unknown project", err, orgs.ErrNotFound)
	check("owner of unknown org", e.store.OperatorSetOwner(ctx, unknown, owner), orgs.ErrNotFound)
	check("remove a non-member", e.store.OperatorRemoveMember(ctx, org, issuer, "nobody", false), orgs.ErrNotFound)
	_, _, err = e.store.OperatorCreateProject(ctx, unknown, uuid.Nil, "P", "")
	check("project in unknown org", err, orgs.ErrNotFound)
	_, _, err = e.store.OperatorCreateProject(ctx, org, uuid.Nil, "P", "-bad")
	check("project with a bad slug", err, orgs.ErrInvalid)
	_, _, err = e.store.OperatorCreateProject(ctx, org, uuid.Nil, "", "")
	check("project without a name", err, orgs.ErrInvalid)
	p, _, err := e.store.OperatorCreateProject(ctx, org, uuid.Nil, "Site", "site")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = e.store.OperatorCreateProject(ctx, other, p, "Site", "")
	check("adopt a project of another organisation", err, orgs.ErrConflict)
	_, err = e.store.OperatorMoveProject(ctx, unknown, other, orgs.MoveOptions{})
	check("move unknown project", err, orgs.ErrNotFound)
	_, err = e.store.OperatorMoveProject(ctx, p, unknown, orgs.MoveOptions{})
	check("move to unknown org", err, orgs.ErrNotFound)
	_, err = e.store.OperatorMoveProject(ctx, p, org, orgs.MoveOptions{Slug: "another"})
	check("another address by a move to its own org", err, orgs.ErrConflict)
	mv, err := e.store.OperatorMoveProject(ctx, p, other, orgs.MoveOptions{DryRun: true})
	if err != nil || !mv.DryRun || mv.To != other {
		t.Errorf("dry run = %+v %v", mv, err)
	}
	_, err = e.store.OperatorGrant(ctx, unknown, owner)
	check("grant in unknown project", err, orgs.ErrNotFound)
	if _, err := e.store.OperatorErasePerson(ctx, issuer, "", false); err == nil {
		t.Error("erased an empty subject")
	}
	if _, _, err := e.store.OperatorCreateOrg(ctx, "", "", nil); !errors.Is(err, orgs.ErrInvalid) {
		t.Errorf("org without a name = %v", err)
	}
	if _, _, err := e.store.OperatorCreateOrg(ctx, "X", "api", nil); !errors.Is(err, orgs.ErrInvalid) {
		t.Errorf("org with a reserved slug = %v", err)
	}
	// A grant to a person blocked in the organisation is recorded and reported.
	e.ver.set("ops", identity{})
	blocked := e.join("ops", org, "blocked", "member")
	e.must(http.StatusOK, "ops", "POST", "/api/v1/organisations/"+org.String()+"/members/"+blocked.String()+"/disable", "", nil)
	res, err := e.store.OperatorGrant(ctx, p, auth.Identity{Issuer: issuer, Sub: "blocked"})
	if err != nil || !res.Disabled || res.PersonCreated {
		t.Errorf("grant to a blocked person = %+v %v", res, err)
	}
}

// Invitation refusals.
func TestInvitationRefusals(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	path := "/api/v1/organisations/" + org.String() + "/invitations"
	e.org("bo", boPerson.Name+"'s") // answers invitations themselves
	var inv orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": boPerson.Email}).json(t, &inv)
	// Somebody else's invitation is not found by them.
	e.ver.set("cy", identity{email: cyPerson.Email, verified: true})
	e.org("cy", "Cy's")
	e.must(http.StatusNotFound, "cy", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/decline", "", nil)
	e.must(http.StatusNotFound, "cy", "POST", "/api/v1/me/invitations/"+uuid.NewString()+"/accept", "", nil)
	// A member cannot see or revoke invitations.
	e.join("ada", org, "di", "member")
	e.must(http.StatusForbidden, "di", "GET", path, "", nil)
	// Nor revoke one they did not send: to them it does not exist.
	e.must(http.StatusNotFound, "di", "DELETE", path+"/"+inv.ID.String(), "", nil)
	e.must(http.StatusNotFound, "ada", "DELETE", path+"/"+uuid.NewString(), "", nil)
	// An expired invitation is closed by the next one, and grants nothing.
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.org_invitations set expires_at = now() - interval '1 day' where id = $1`, inv.ID); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusConflict, "bo", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/accept", "", nil)
	var list struct{ Invitations []orgs.Invitation }
	e.must(http.StatusOK, "ada", "GET", path+"?status=expired", "", nil).json(t, &list)
	if len(list.Invitations) != 1 || list.Invitations[0].Status != "expired" {
		t.Errorf("expired invitations = %+v", list.Invitations)
	}
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": boPerson.Email})
	e.must(http.StatusBadRequest, "ada", "POST", path, "", map[string]any{"email": ePerson.Email, "orgRole": "boss"})
	e.must(http.StatusBadRequest, "ada", "POST", path, "", map[string]any{"email": ePerson.Email, "grants": []map[string]any{{"projectId": uuid.New(), "role": "owner"}}})
}

// The legacy project routes refuse like the old ones did.
func TestLegacyRefusals(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	pid := a.ID.String()
	nobody := uuid.NewString()
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/users/"+nobody, pid, nil)
	e.must(http.StatusNotFound, "ada", "POST", "/api/v1/users/"+nobody+"/disable", pid, nil)
	e.must(http.StatusNotFound, "ada", "DELETE", "/api/v1/users/"+nobody, pid, nil)
	e.must(http.StatusBadRequest, "ada", "PUT", "/api/v1/users/"+nobody+"/role", pid, map[string]string{"role": "owner"})
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", a.ID, bo, "editor")
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": boPerson.Email, "role": "viewer"})
	e.must(http.StatusBadRequest, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": "nope", "role": "viewer"})
	// An organisation admin's access cannot be removed through the project: it
	// holds no project role of its own to remove.
	cy := e.join("ada", org, "cy", "admin")
	e.must(http.StatusNotFound, "ada", "DELETE", "/api/v1/users/"+cy.String(), pid, nil)
	// The legacy routes list project roles only; the organisation's routes show
	// who has access through it.
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/users/"+cy.String(), pid, nil)
	// Leaving a project one only reaches through the organisation is refused.
	e.must(http.StatusConflict, "cy", "DELETE", "/api/v1/projects/"+pid+"/members/me", "", nil)
}

// Both invitation routes refuse an address a member already has, and the
// invitation past the organisation's cap; a refused one is not stored.
func TestInvitationLimitsOnBothRoutes(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	pid := a.ID.String()
	path := "/api/v1/organisations/" + org.String() + "/invitations"
	e.join("ada", org, "bo", "member")

	e.must(http.StatusConflict, "ada", "POST", path, "", map[string]any{"email": strings.ToUpper(boPerson.Email)})
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": boPerson.Email, "role": "viewer"})
	e.must(http.StatusBadRequest, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": zPerson.Email, "role": "viewer", "expiresInDays": orgs.MaxInvitationDays + 1})

	// Fill the organisation to its cap of open invitations as the database
	// owner; an expired one does not count.
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_invitations (org_id, email, org_role, expires_at)
		select $1, 'cap' || g || '@example.test', 'member', now() + interval '1 day' from generate_series(1, $2) g`,
		org, orgs.DefaultCaps.OpenInvitationsPerOrg-1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_invitations (org_id, email, org_role, expires_at)
		values ($1, '`+oldPerson.Email+`', 'member', now() - interval '1 day')`, org); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": lastPerson.Email})
	e.must(http.StatusConflict, "ada", "POST", path, "", map[string]any{"email": oneMorePerson.Email})
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": oneMorePerson.Email, "role": "viewer"})
	var n int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.org_invitations where email = '`+oneMorePerson.Email+`'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("refused invitations stored = %d, %v", n, err)
	}
}

// Revoking on the project route: a pending invitation is revoked once, an
// accepted one cannot be, and an invitation without a grant on the project is
// not found there.
func TestLegacyRevoke(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	b := e.project("ada", org, "B")
	var inv struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	}
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/invitations", a.ID.String(), map[string]any{"email": cyPerson.Email, "role": "editor"}).json(t, &inv)
	e.must(http.StatusNotFound, "ada", "DELETE", "/api/v1/invitations/"+inv.ID.String(), b.ID.String(), nil)
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/invitations/"+inv.ID.String(), a.ID.String(), nil).json(t, &inv)
	if inv.Status != "revoked" {
		t.Errorf("revoked = %+v", inv)
	}
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/invitations/"+inv.ID.String(), a.ID.String(), nil).json(t, &inv)
	if inv.Status != "revoked" {
		t.Errorf("revoked twice = %+v", inv)
	}

	e.org("di", "Di's")
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/invitations", a.ID.String(), map[string]any{"email": diPerson.Email, "role": "editor"}).json(t, &inv)
	e.must(http.StatusOK, "di", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/accept", "", nil)
	e.must(http.StatusConflict, "ada", "DELETE", "/api/v1/invitations/"+inv.ID.String(), a.ID.String(), nil)
	var revoked int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.org_invitations where id = $1 and revoked_at is not null`, inv.ID).Scan(&revoked); err != nil || revoked != 0 {
		t.Errorf("an accepted invitation was revoked: %d, %v", revoked, err)
	}
}

// A move says who loses implicit access, adds missing members as plain
// members by the mover's hand, and stops at the target's project cap; the
// operator's move reports the same plan and is not capped.
func TestMoveLosesAndCap(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("ada", "Y")
	a := e.project("ada", x, "A")
	bo := e.join("ada", x, "bo", "admin")
	cy := e.join("ada", x, "cy", "member")
	e.grant("ada", a.ID, cy, "editor")
	mvPath := "/api/v1/projects/" + a.ID.String() + "/move"

	var mv orgs.Move
	e.must(http.StatusOK, "ada", "POST", mvPath+"?dryRun=true", "", map[string]any{"orgId": y}).json(t, &mv)
	if len(mv.Loses) != 1 || mv.Loses[0] != bo || len(mv.Missing) != 1 || mv.Missing[0] != cy {
		t.Errorf("dry run = %+v", mv)
	}
	op, err := e.store.OperatorMoveProject(e.ctx, a.ID, y, orgs.MoveOptions{DryRun: true})
	if err != nil || fmt.Sprint(op.Loses, op.Missing) != fmt.Sprint(mv.Loses, mv.Missing) {
		t.Errorf("operator dry run = %+v, %v; want the plan %+v", op, err, mv)
	}

	// Fill y to its cap as the database owner.
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.projects (id, org_id, name, slug)
		select gen_random_uuid(), $1, 'P' || g, 'p' || g from generate_series(1, $2) g`, y, orgs.DefaultCaps.ProjectsPerOrg); err != nil {
		t.Fatal(err)
	}
	r := e.must(http.StatusConflict, "ada", "POST", mvPath, "", map[string]any{"orgId": y, "addMissingMembers": true})
	if !strings.Contains(r.errMsg(), "at most") {
		t.Errorf("cap message = %q", r.errMsg())
	}
	var members int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.org_members where org_id = $1 and person_id = $2`, y, cy).Scan(&members); err != nil || members != 0 {
		t.Errorf("a refused move added members: %d, %v", members, err)
	}

	// The operator is not capped; the members it adds say so.
	if _, err := e.store.OperatorMoveProject(e.ctx, a.ID, y, orgs.MoveOptions{AddMissing: true}); err != nil {
		t.Fatalf("operator move: %v", err)
	}
	var source string
	if err := e.admin.QueryRow(e.ctx, `select source from resonans_app.org_members where org_id = $1 and person_id = $2`, y, cy).Scan(&source); err != nil || source != "operator" {
		t.Errorf("added member source = %q, %v", source, err)
	}
}

// A person's move adds the missing members as added by them, not the operator.
func TestMoveAddsMembersByTheMover(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("ada", "Y")
	a := e.project("ada", x, "A")
	cy := e.join("ada", x, "cy", "member")
	e.grant("ada", a.ID, cy, "editor")
	e.must(http.StatusOK, "ada", "POST", "/api/v1/projects/"+a.ID.String()+"/move", "", map[string]any{"orgId": y, "addMissingMembers": true})
	var source string
	var by *uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `select source, created_by from resonans_app.org_members where org_id = $1 and person_id = $2`, y, cy).Scan(&source, &by); err != nil || source != "manual" || by == nil {
		t.Errorf("added member = %q by %v, %v", source, by, err)
	}
}
