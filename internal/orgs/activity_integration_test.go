//go:build integration

package orgs_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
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
		e.record(org, p.ID,
			activity.TagCreated.In(p.ID, uuid.New(), "tag", activity.None{}),
			activity.ProjectCreated.In(org, p.ID, p.Name, activity.None{}))
	}
	e.record(other, kept.ID, activity.OrganisationCreated.In(other, other, festival.Name, activity.None{}))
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
	e.record(org, gone.ID, activity.ProjectDeleted.In(org, gone.ID, gone.Name, activity.None{}))
	if _, err := e.store.OperatorPurgeProject(e.ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	expect("the purged project", gone.ID)
	expect("the other project", kept.ID, "tag.created tag")
	expect("the organisation", org, "project.created Gone", "project.created Kept", "project.deleted Gone")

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
