//go:build integration

package orgs_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// I-1: two projects of one organisation, one owner. The owner's request for
// project A never reaches B's content, by list or by id.
func TestProjectsOfOneOrganisationDoNotShareContent(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	b := e.project("ada", org, "B")
	var doc uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'page', 'home', 'B home') returning id`, b.ID).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Documents []map[string]any `json:"documents"`
		Items     []map[string]any `json:"items"`
	}
	e.must(http.StatusOK, "ada", "GET", "/api/v1/documents", a.ID.String(), nil).json(t, &list)
	if len(list.Documents)+len(list.Items) != 0 {
		t.Errorf("project A lists B's documents: %+v", list)
	}
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/documents/"+doc.String(), a.ID.String(), nil)
	e.must(http.StatusOK, "ada", "GET", "/api/v1/documents/"+doc.String(), b.ID.String(), nil)
}

// I-13: every new table refuses a query that set no scope, rather than
// answering with all rows or none.
func TestNewTablesFailClosedWithoutAScope(t *testing.T) {
	e := newEnv(t)
	e.org("ada", "X")
	for _, table := range []string{
		"organisations", "organisation_slugs", "projects", "project_slugs", "people",
		"org_members", "project_members", "org_invitations", "org_invitation_grants", "person_legacy_users",
	} {
		_, err := e.app.Exec(context.Background(), `select count(*) from resonans_app.`+table)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s without a scope: %v, want SQLSTATE 42501", table, err)
		}
	}
	// Control: with a scope the same role reads its rows.
	tx, err := e.app.Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	if _, err := tx.Exec(e.ctx, `select set_config('app.identity_issuer', $1, true), set_config('app.identity_sub', 'ada', true)`, issuer); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(e.ctx, `select count(*) from resonans_app.people`).Scan(&n); err != nil || n != 1 {
		t.Errorf("people under an identity scope = %d, %v", n, err)
	}
}

// I-20: an id that names an organisation is never a project. A token whose
// tenant claim carries an organisation's id gets no role, and the operator
// cannot create a project under that id.
func TestAnOrganisationIDIsNoProject(t *testing.T) {
	e := newEnv(t, func(e *env) { e.claims = true })
	org := e.org("ada", "X")
	e.ver.set("cy", identity{tenant: org.String(), role: "admin"})
	e.person("cy")
	e.must(http.StatusForbidden, "cy", "GET", "/api/v1/documents", "", nil)
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/documents", org.String(), nil)
	if _, _, err := e.store.OperatorCreateProject(e.ctx, org, org, "Clash", ""); err == nil {
		t.Error("the operator created a project with an organisation's id")
	}
}

// The operator's commands, end to end on the store.
func TestOperatorCommands(t *testing.T) {
	e := newEnv(t)
	ctx := e.ctx
	owner := auth.Identity{Issuer: issuer, Sub: "ops"}
	id, created, err := e.store.OperatorCreateOrg(ctx, agency.Name, agency.Slug, &owner)
	if err != nil || !created {
		t.Fatalf("create = %v %v", created, err)
	}
	again, created, err := e.store.OperatorCreateOrg(ctx, agency.Name, agency.Slug, nil)
	if err != nil || created || again != id {
		t.Fatalf("idempotent create = %s %v %v", again, created, err)
	}
	if ref, err := e.store.OrgRef(ctx, agency.Slug); err != nil || ref != id {
		t.Errorf("OrgRef(slug) = %s %v", ref, err)
	}
	if ref, err := e.store.OrgRef(ctx, id.String()); err != nil || ref != id {
		t.Errorf("OrgRef(id) = %s %v", ref, err)
	}
	if _, err := e.store.OrgRef(ctx, "nope"); !errors.Is(err, orgs.ErrNotFound) {
		t.Errorf("OrgRef(unknown) = %v", err)
	}
	if err := e.store.OperatorRenameOrg(ctx, id, "Agency Two", "agency-two"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	legacy := uuid.New()
	pid, created, err := e.store.OperatorCreateProject(ctx, id, legacy, "Old site", "")
	if err != nil || !created || pid != legacy {
		t.Fatalf("adopt = %s %v %v", pid, created, err)
	}
	if _, created, err := e.store.OperatorCreateProject(ctx, id, legacy, "Old site", ""); err != nil || created {
		t.Errorf("adopt again = %v %v", created, err)
	}
	// The owner reaches the adopted project through the organisation.
	e.ver.set("ops", identity{email: opsPerson.Email, verified: true})
	e.must(http.StatusOK, "ops", "GET", "/api/v1/documents", legacy.String(), nil)

	// Grant: a new person, project admin and organisation member.
	res, err := e.store.OperatorGrant(ctx, legacy, auth.Identity{Issuer: issuer, Sub: "newbie"})
	if err != nil || !res.PersonCreated {
		t.Fatalf("grant = %+v %v", res, err)
	}
	e.ver.set("newbie", identity{})
	e.must(http.StatusOK, "newbie", "GET", "/api/v1/users", legacy.String(), nil)

	// Move to a second organisation, with the members brought along.
	other, _, err := e.store.OperatorCreateOrg(ctx, "Other", "", &owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.OperatorMoveProject(ctx, legacy, other, orgs.MoveOptions{}); err == nil {
		t.Error("move without --add-missing-members succeeded with a member missing")
	}
	mv, err := e.store.OperatorMoveProject(ctx, legacy, other, orgs.MoveOptions{AddMissing: true})
	if err != nil || mv.To != other {
		t.Fatalf("move = %+v %v", mv, err)
	}
	e.must(http.StatusOK, "newbie", "GET", "/api/v1/users", legacy.String(), nil)

	// Restore after delete.
	e.must(http.StatusNoContent, "ops", "DELETE", "/api/v1/projects/"+legacy.String()+"?confirm="+mv.Slug, "", nil)
	if err := e.store.OperatorRestoreProject(ctx, legacy); err != nil {
		t.Fatalf("restore project: %v", err)
	}
	if err := e.store.OperatorRestoreProject(ctx, legacy); err == nil {
		t.Error("restored a live project")
	}

	// Ownership recovery: remove the only owner, then name a new one.
	if err := e.store.OperatorRemoveMember(ctx, id, issuer, "ops", true); err != nil {
		t.Fatalf("remove owner: %v", err)
	}
	if err := e.store.OperatorSetOwner(ctx, id, auth.Identity{Issuer: issuer, Sub: "newbie"}); err != nil {
		t.Fatalf("set owner: %v", err)
	}
	var o orgs.Organisation
	e.must(http.StatusOK, "newbie", "GET", "/api/v1/organisations/"+id.String(), "", nil).json(t, &o)
	if o.Role != "owner" {
		t.Errorf("role after set-owner = %q", o.Role)
	}
	e.must(http.StatusNoContent, "newbie", "DELETE", "/api/v1/organisations/"+id.String()+"?confirm=agency-two", "", nil)
	if err := e.store.OperatorRestoreOrg(ctx, id); err != nil {
		t.Fatalf("restore org: %v", err)
	}

	// Erase everywhere.
	done, err := e.store.OperatorErasePerson(ctx, issuer, "newbie", true)
	if err != nil || !done.Found {
		t.Fatalf("erase = %+v %v", done, err)
	}
	if done, err := e.store.OperatorErasePerson(ctx, issuer, "newbie", false); err != nil || done.Found {
		t.Errorf("erase again = %+v %v", done, err)
	}
}

// Single-tenant mode: the configured project is created once, and creating
// another is refused.
func TestSingleProjectInstallation(t *testing.T) {
	e := newEnv(t)
	single := uuid.New()
	created, err := e.store.EnsureProject(e.ctx, single)
	if err != nil || !created {
		t.Fatalf("ensure = %v %v", created, err)
	}
	if created, err := e.store.EnsureProject(e.ctx, single); err != nil || created {
		t.Errorf("ensure again = %v %v", created, err)
	}
	e.store.Single = single
	org := e.org("ada", "X")
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/organisations/"+org.String()+"/projects", "", map[string]string{"name": "Second"})
	if deleted, err := e.store.Deleted(e.ctx, single); err != nil || deleted {
		t.Errorf("Deleted(live) = %v %v", deleted, err)
	}
	if deleted, err := e.store.Deleted(e.ctx, uuid.New()); err != nil || deleted {
		t.Errorf("Deleted(unknown) = %v %v", deleted, err)
	}
}
