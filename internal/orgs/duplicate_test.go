package orgs

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/jobs"
)

// What a person is told of a copy is what was asked for and how far it is
// (US-R319).
func TestADuplicateIsToldFromItsJob(t *testing.T) {
	target := uuid.New()
	d, err := duplicateOf(jobs.Job{
		ID: uuid.New(), State: jobs.Failed, TargetID: &target, Done: 1, Total: 4, Missing: 2, ErrorCode: jobs.CodeStorageFull,
		Input: json.RawMessage(`{"name": "Band Staging", "slug": "band-staging", "content": true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.ProjectID != target || d.State != "failed" || d.Percent != 25 || d.MissingFiles != 2 || d.ErrorCode != "storage_full" ||
		d.Name != "Band Staging" || d.Slug != "band-staging" || !d.Content {
		t.Errorf("told %+v", d)
	}
	if _, err := duplicateOf(jobs.Job{TargetID: &target, Input: json.RawMessage(`[`)}); err == nil {
		t.Error("a job nobody can read was told")
	}
}

// It takes both: Admin of the project, and the right to create projects.
func TestDuplicatingTakesBothRoles(t *testing.T) {
	for _, c := range []struct {
		role auth.Role
		org  OrgRole
		may  bool
	}{
		{auth.RoleAdmin, OrgOwner, true},
		{auth.RoleAdmin, OrgAdmin, true},
		{auth.RoleAdmin, OrgMember, false},
		{auth.RoleDeveloper, OrgAdmin, false},
		{auth.RoleEditor, OrgOwner, false},
	} {
		if err := (projectAccess{role: c.role, orgRole: c.org}).canDuplicate(context.Background()); (err == nil) != c.may {
			t.Errorf("%v in the project and %v in the organisation: %v", c.role, c.org, err)
		}
	}
}

// What needs no database to refuse is refused before one is asked.
func TestADuplicateIsRefusedBeforeItIsStarted(t *testing.T) {
	ready := func() *Store { return &Store{Jobs: jobs.NewStore(nil)} }
	single := ready()
	single.Single = uuid.New()
	for name, c := range map[string]struct {
		store *Store
		in    jobs.CopyInput
		want  error
	}{
		"one project only":     {single, jobs.CopyInput{Name: "Band"}, errSingle},
		"nothing to run it on": {&Store{}, jobs.CopyInput{Name: "Band"}, ErrNotConfigured},
		"no name":              {ready(), jobs.CopyInput{Name: " "}, ErrInvalid},
		"a bad address":        {ready(), jobs.CopyInput{Name: "Band", Slug: "-"}, ErrInvalid},
	} {
		if _, err := c.store.DuplicateProject(context.Background(), uuid.New(), uuid.New(), c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
