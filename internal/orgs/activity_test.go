package orgs

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
)

// What a change notes for the organisation and for its project. That it is
// written, with the change and in the right scope, is tested on Postgres.
func TestWhatAChangeNotes(t *testing.T) {
	org, project, other, person := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	viewer, was := "viewer", projectAccess{org: org, name: "Site", slug: "site"}
	invitation := Invitation{ID: uuid.New(), OrgID: org, OrgRole: "member", Grants: []Grant{{ProjectID: project, Role: "viewer"}}}
	higher := invitation
	higher.OrgRole = "owner"
	wider := invitation
	wider.Grants = []Grant{{ProjectID: project, Role: "viewer"}, {ProjectID: other, Role: "editor"}}
	for name, c := range map[string]struct {
		note                      func(t *txn)
		inOrg, inProject, inOther []string
	}{
		"a new member":    {func(t *txn) { t.noteOrgRole(org, person, OrgNone, OrgMember) }, []string{`organisation.member_added {"role":"member"}`}, nil, nil},
		"another role":    {func(t *txn) { t.noteOrgRole(org, person, OrgMember, OrgOwner) }, []string{`organisation.member_role_changed {"from":"member","role":"owner"}`}, nil, nil},
		"the same role":   {func(t *txn) { t.noteOrgRole(org, person, OrgAdmin, OrgAdmin) }, nil, nil, nil},
		"a new role":      {func(t *txn) { t.noteProjectRole(project, person, nil, "editor") }, nil, []string{`member.added {"role":"editor"}`}, nil},
		"a changed role":  {func(t *txn) { t.noteProjectRole(project, person, &viewer, "editor") }, nil, []string{`member.role_changed {"role":"editor"}`}, nil},
		"an equal role":   {func(t *txn) { t.noteProjectRole(project, person, &viewer, "viewer") }, nil, nil, nil},
		"somebody leaves": {func(t *txn) { t.noteProjectLeft(project, person, true) }, nil, []string{"member.left"}, nil},
		"is removed":      {func(t *txn) { t.noteProjectLeft(project, person, false) }, nil, []string{"member.removed"}, nil},
		"is disabled": {func(t *txn) {
			t.noteStatus(activity.MemberDisabled, activity.MemberEnabled, project, person, memberStatus(true))
		}, nil, []string{"member.disabled"}, nil},
		"is enabled": {func(t *txn) {
			t.noteStatus(activity.MemberDisabled, activity.MemberEnabled, project, person, memberStatus(false))
		}, nil, []string{"member.enabled"}, nil},
		"an invitation":  {func(t *txn) { t.noteInvited(invitation, nil) }, []string{`invitation.created {"role":"member"}`}, []string{`member.invited {"role":"viewer"}`}, nil},
		"the same again": {func(t *txn) { t.noteInvited(invitation, &invitation) }, []string{"invitation.renewed"}, nil, nil},
		"a higher role":  {func(t *txn) { t.noteInvited(higher, &invitation) }, []string{`invitation.renewed {"from":"member","role":"owner"}`}, nil, nil},
		"a wider one":    {func(t *txn) { t.noteInvited(wider, &invitation) }, []string{"invitation.renewed"}, nil, []string{`member.invited {"role":"editor"}`}},
		"a new name and address": {
			func(t *txn) { t.noteProjectChange(was, Project{ID: project, Name: "New", Slug: "new"}) },
			[]string{"project.renamed New"},
			[]string{`project.updated New {"fields":["name","slug"]}`},
			nil,
		},
		"a project as it was":       {func(t *txn) { t.noteProjectChange(was, Project{ID: project, Name: "Site", Slug: "site"}) }, nil, nil, nil},
		"an organisation's address": {func(t *txn) { t.noteOrganisationChange(org, "A", "a", "A", "b") }, []string{"organisation.slug_changed A"}, nil, nil},
		"an organisation's name":    {func(t *txn) { t.noteOrganisationChange(org, "A", "a", "B", "a") }, []string{"organisation.renamed B"}, nil, nil},
	} {
		change, log := &txn{}, activity.NewMemoryStore()
		c.note(change)
		log.Record(context.Background(), change.entries...)
		for place, want := range map[uuid.UUID][]string{org: c.inOrg, project: c.inProject, other: c.inOther} {
			var got []string
			for _, r := range log.Rows(place) {
				got = append(got, activitytest.Line(r))
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: entries = %q, want %q", name, got, want)
			}
		}
	}
}
