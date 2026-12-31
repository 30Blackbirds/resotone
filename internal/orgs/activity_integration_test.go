//go:build integration

package orgs_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/export"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/rls"
)

// record writes entries as the app role, in the scope of an organisation and a
// project, as a change to a project in its organisation is made.
func (e *env) record(org, project uuid.UUID, entries ...activity.Entry) {
	e.t.Helper()
	if err := pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
		if err := rls.Set(e.ctx, tx, "app.org_id", org.String(), "app.tenant_id", project.String()); err != nil {
			return err
		}
		for _, entry := range entries {
			if err := activity.Record(e.ctx, tx, entry); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
}

// Purging a project takes its own entries with it. What its organisation has
// about it stays, with the project's name, and goes with the organisation.
func TestPurgeAndTheEntriesOfActivity(t *testing.T) {
	e := newEnv(t)
	org, other := e.org("ada", label.Name), e.org("ada", festival.Name)
	gone, kept := e.project("ada", org, "Gone"), e.project("ada", org, "Kept")
	for _, p := range []orgs.Project{gone, kept} {
		e.record(org, p.ID, activity.TagCreated.In(p.ID, uuid.New(), "tag", activity.None{}))
	}
	expect := func(when string, place uuid.UUID, want ...string) {
		t.Helper()
		rows := activitytest.Rows(t, e.admin, place)
		var got []string
		for _, r := range rows {
			got = append(got, r.Action+" "+r.Title)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: entries = %q, want %q", when, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: entries = %q, want %q", when, got, want)
			}
		}
	}

	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+gone.ID.String()+"?confirm="+gone.Slug, "", nil)
	if _, err := e.store.OperatorPurgeProject(e.ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	expect("the purged project", gone.ID)
	expect("the other project", kept.ID, "tag.created tag")
	expect("the organisation", org, "organisation.created "+label.Name, "project.created Gone", "project.created Kept", "project.deleted Gone", "project.purged Gone")

	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+kept.ID.String()+"?confirm="+kept.Slug, "", nil)
	// The API deletes no organisation with a project in its bin; an edit by hand can.
	e.exec(`update resonans_app.organisations set deleted_at = now() where id = $1`, org)
	if _, err := e.store.OperatorPurgeOrganisation(e.ctx, org); err != nil {
		t.Fatal(err)
	}
	expect("the purged organisation", org)
	expect("its project", kept.ID)
	expect("another organisation", other, "organisation.created "+festival.Name)
}

// The operator's commands write what they change, as the system. The retention
// of the bin purges with the same ones.
func TestOperatorCommandsAndActivity(t *testing.T) {
	e := newEnv(t)
	f := e.feed()
	id := func(sub string) *auth.Identity {
		return &auth.Identity{Issuer: issuer, Sub: sub, DisplayName: handles[sub].Name}
	}
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site := e.project("ada", x, "Site").ID
	bo, cy := e.join("ada", x, "bo", "member"), e.join("ada", x, "cy", "admin")
	e.grant("ada", site, bo, "viewer")
	e.must(http.StatusOK, "ada", "POST", memberPath(x, cy)+"/disable", "", nil)
	const owner = `organisation.member_added {"role":"owner"}`
	var made, project uuid.UUID
	var err error
	for _, c := range []struct {
		name string
		run  func() error
		want func() entries
	}{
		{"create an organisation", func() error {
			made, _, err = e.store.OperatorCreateOrg(e.ctx, "Made", "made", id("ada"))
			return err
		}, func() entries { return entries{made: {"organisation.created Made", owner}} }},
		{"create it again", func() error {
			_, _, err := e.store.OperatorCreateOrg(e.ctx, "Made", "made", id("ada"))
			return err
		}, nil},
		{
			"rename it", func() error { _, err := e.store.OperatorRenameOrg(e.ctx, made, "New", "renamed"); return err },
			func() entries { return entries{made: {"organisation.renamed New", "organisation.slug_changed New"}} },
		},
		{"rename it again", func() error { _, err := e.store.OperatorRenameOrg(e.ctx, made, "New", ""); return err }, nil},
		{
			"make a disabled admin the owner", func() error { return e.store.OperatorSetOwner(e.ctx, x, *id("cy")) },
			func() entries {
				return entries{x: {`organisation.member_role_changed {"from":"admin","role":"owner"}`, "organisation.member_enabled"}}
			},
		},
		{"create a project", func() error {
			project, _, err = e.store.OperatorCreateProject(e.ctx, x, uuid.Nil, "Project", "")
			return err
		}, func() entries { return entries{x: {"project.created Project"}} }},
		{
			"grant somebody new", func() error { _, err := e.store.OperatorGrant(e.ctx, site, *id("dee")); return err },
			func() entries {
				return entries{x: {`organisation.member_added {"role":"member"}`}, site: {`member.added {"role":"admin"}`}}
			},
		},
		{"grant again", func() error { _, err := e.store.OperatorGrant(e.ctx, site, *id("dee")); return err }, nil},
		{
			"grant a viewer", func() error { _, err := e.store.OperatorGrant(e.ctx, site, *id("bo")); return err },
			func() entries { return entries{site: {`member.role_changed {"role":"admin"}`}} },
		},
		{"move with a member who is missing there", func() error {
			_, err := e.store.OperatorMoveProject(e.ctx, project, y, orgs.MoveOptions{AddMissing: true})
			return err
		}, func() entries {
			return entries{x: {`project.moved Project {"direction":"out"}`}, y: {`project.moved Project {"direction":"in"}`}}
		}},
		{"a move that is only described", func() error {
			_, err := e.store.OperatorMoveProject(e.ctx, project, x, orgs.MoveOptions{DryRun: true})
			return err
		}, nil},
		{
			"remove a member", func() error { return e.store.OperatorRemoveMember(e.ctx, x, issuer, "dee", false) },
			func() entries { return entries{x: {"organisation.member_removed"}, site: {"member.removed"}} },
		},
		{
			"erase a person", func() error { _, err := e.store.OperatorErasePerson(e.ctx, issuer, "bo", false); return err },
			func() entries { return entries{x: {"organisation.member_removed"}, site: {"member.removed"}} },
		},
		{"restore a project", func() error {
			e.exec(`update resonans_app.projects set deleted_at = now() where id = $1`, project)
			_, err := e.store.OperatorRestoreProject(e.ctx, project)
			return err
		}, func() entries { return entries{y: {"project.restored Project"}} }},
		{"restore an organisation", func() error {
			e.exec(`update resonans_app.organisations set deleted_at = now() where id = $1`, made)
			_, err := e.store.OperatorRestoreOrg(e.ctx, made)
			return err
		}, func() entries { return entries{made: {"organisation.restored New"}} }},
		{"purge a project", func() error {
			e.exec(`update resonans_app.projects set deleted_at = now() where id = $1`, project)
			_, err := e.store.OperatorPurgeProject(e.ctx, project)
			return err
		}, func() entries { return entries{y: {"project.purged Project"}} }},
	} {
		f.Settle()
		if err := c.run(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var want entries
		if c.want != nil {
			want = c.want()
		}
		f.Expect(c.name, activity.Actor{Kind: activity.BySystem}, want)
	}
}

// Signing in to a project accepts what waits, as the one who signs in; a copy
// and an export are told of in the transaction that completes them.
func TestWhatIsWrittenOutsideTheRoutes(t *testing.T) {
	e := newEnv(t)
	f := e.feed()
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	copied, _ := e.duplicate(http.StatusAccepted, "ada", site, map[string]any{"name": "Copy"})
	bo, ada := e.person("bo"), e.idOf("ada")
	e.inviteTo("ada", org, boPerson.Email, "member", map[string]any{"projectId": site.ID, "role": "viewer"})
	f.Settle()
	job := jobs.Job{ID: uuid.New(), TenantID: site.ID, TargetID: &copied.ID, RequestedBy: ada}
	inTx := func(finish func(context.Context, pgx.Tx, jobs.Job) error) func() error {
		return func() error {
			return pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
				if err := rls.Set(e.ctx, tx, "app.tenant_id", site.ID.String()); err != nil {
					return err
				}
				return finish(e.ctx, tx, job)
			})
		}
	}
	changes := map[string]func() error{
		"sign in": func() error { _, err := e.store.Redeem(e.ctx, site.ID, bo, boPerson.Email); return err },
		"copy":    inTx(e.store.FinishCopy),
		"export":  inTx((&export.Exporter{}).Handler().Finish),
	}
	activitytest.OneTransaction(t, e.admin, []string{"projects", "org_members", "project_members", "org_invitations"}, changes)
	for _, c := range []struct {
		name string
		by   uuid.UUID
		want entries
	}{
		{"sign in", bo, entries{org: {"invitation.accepted", `organisation.member_added {"role":"member"}`}, site.ID: {`member.added {"role":"viewer"}`}}},
		{"export", ada, entries{site.ID: {"project.exported Site"}}},
		{"copy", ada, entries{org: {"project.created Copy"}, site.ID: {"project.duplicated Site"}}},
	} {
		if err := changes[c.name](); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		f.Expect(c.name, activity.Actor{Kind: activity.ByPerson, Person: c.by}, c.want)
	}
}
