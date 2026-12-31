package orgs

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
)

// What a change here writes in Activity (US-R341). An organisation's entry and
// a project's are written in two scopes, and most changes end in a third, so a
// change notes its entries and inTx writes them, last in the transaction, each
// in the scope of its own place.
//
// Closing the open invitations to somebody who was added or removed is a part
// of that change, and so is the first role of whoever creates an organisation
// or a project: neither is an entry of its own.

// note adds entries to the change that t makes.
func (t *txn) note(entries ...activity.Entry) { t.entries = append(t.entries, entries...) }

// record writes the entries noted. Nothing comes after it in the transaction:
// it leaves another scope set.
func (t *txn) record() error {
	ctx := t.ctx
	if t.by != nil {
		ctx = activity.WithActor(ctx, *t.by)
	}
	return activity.RecordScoped(ctx, t.Tx, t.entries...)
}

// Activity is a page of what happened in an organisation, for its owners and
// admins.
func (s *Store) Activity(ctx context.Context, caller, org uuid.UUID, q activity.Query) (activity.Answer, error) {
	var out activity.Answer
	err := s.inTx(ctx, func(t *txn) error {
		if _, err := t.requireOrg(org, caller, OrgAdmin, false); err != nil {
			return err
		}
		members, err := t.members(org, uuid.Nil)
		if err != nil {
			return err
		}
		names := make(map[uuid.UUID]string, len(members))
		for _, m := range members {
			names[m.PersonID] = m.DisplayName
		}
		if _, ok := names[q.Person]; q.Person != uuid.Nil && !ok {
			return activity.ErrUnknownMember
		}
		page, err := activity.Read(t.ctx, t, q)
		if err != nil {
			return err
		}
		things, err := t.things(org, page.Targets(), names)
		if err != nil {
			return err
		}
		out = page.Answer(names, things, q.Zone)
		return nil
	})
	return out, err
}

// things are the targets of org's entries that still are there: the
// organisation itself, the projects it has now, and its invitations with who
// made each.
func (t *txn) things(org uuid.UUID, targets map[string][]uuid.UUID, names map[uuid.UUID]string) (activity.Things, error) {
	projects, err := t.thingsOf(`select id, null::uuid from resonans_app.projects
		where org_id = $1 and id = any($2) and deleted_at is null`, org, targets["project"], names)
	if err != nil {
		return nil, err
	}
	invitations, err := t.thingsOf(`select id, created_by from resonans_app.org_invitations
		where org_id = $1 and id = any($2)`, org, targets["invitation"], names)
	if err != nil {
		return nil, err
	}
	return activity.Things{"organisation": {org: {}}, "project": projects, "invitation": invitations}, nil
}

// thingsOf reads those of ids that sql finds in org, each with the person who
// made it, or null.
func (t *txn) thingsOf(sql string, org uuid.UUID, ids []uuid.UUID, names map[uuid.UUID]string) (map[uuid.UUID]activity.Thing, error) {
	out := map[uuid.UUID]activity.Thing{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := t.Query(t.ctx, sql, org, ids)
	if err != nil {
		return nil, fmt.Errorf("orgs: targets in activity: %w", err)
	}
	var id uuid.UUID
	var by uuid.NullUUID
	if _, err := pgx.ForEachRow(rows, []any{&id, &by}, func() error {
		out[id] = activity.Thing{Inviter: names[by.UUID]}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("orgs: targets in activity: %w", err)
	}
	return out, nil
}

func roleNow(role string) activity.Role { return activity.Role{Role: role} }

// noteOrgRole notes that a person's role in org went from was to now.
func (t *txn) noteOrgRole(org, person uuid.UUID, was, now OrgRole) {
	switch was {
	case now:
	case OrgNone:
		t.note(activity.OrgMemberAdded.In(org, person, roleNow(now.String())))
	default:
		t.note(activity.OrgMemberRoleChanged.In(org, person, activity.Role{Role: now.String(), From: was.String()}))
	}
}

// noteProjectRole notes that a person's role in a project went from was, nil for
// none, to now.
func (t *txn) noteProjectRole(project, person uuid.UUID, was *string, now string) {
	switch {
	case was == nil:
		t.note(activity.MemberAdded.In(project, person, roleNow(now)))
	case *was != now:
		t.note(activity.MemberRoleChanged.In(project, person, roleNow(now)))
	}
}

// noteProjectLeft notes that person has no role in a project any more, by their
// own doing or not.
func (t *txn) noteProjectLeft(project, person uuid.UUID, themselves bool) {
	a := activity.MemberRemoved
	if themselves {
		a = activity.MemberLeft
	}
	t.note(a.In(project, person, activity.None{}))
}

// noteStatus notes that a person was disabled or enabled in place.
func (t *txn) noteStatus(disabled, enabled activity.Nameless[activity.None], place, person uuid.UUID, status string) {
	a := enabled
	if status == memberStatus(true) {
		a = disabled
	}
	t.note(a.In(place, person, activity.None{}))
}

// noteInvited notes a new invitation, in the organisation and in each project it
// gives a role in. One that takes the place of old is the same invitation sent
// again: the organisation hears of the role only when it is another one, and a
// project only of a role that old did not give.
func (t *txn) noteInvited(in Invitation, old *Invitation) {
	had := map[uuid.UUID]string{}
	if old == nil {
		t.note(activity.InvitationCreated.In(in.OrgID, in.ID, roleNow(in.OrgRole)))
	} else {
		var role activity.Role
		if in.OrgRole != old.OrgRole {
			role = activity.Role{Role: in.OrgRole, From: old.OrgRole}
		}
		t.note(activity.InvitationRenewed.In(in.OrgID, in.ID, role))
		for _, g := range old.Grants {
			had[g.ProjectID] = g.Role
		}
	}
	for _, g := range in.Grants {
		if had[g.ProjectID] != g.Role {
			t.note(activity.MemberInvited.In(g.ProjectID, in.ID, roleNow(g.Role)))
		}
	}
}

func (t *txn) noteProject(a activity.Named[activity.None], org, project uuid.UUID, name string) {
	t.note(a.In(org, project, name, activity.None{}))
}

func (t *txn) noteOrganisation(a activity.Named[activity.None], org uuid.UUID, name string) {
	t.note(a.In(org, org, name, activity.None{}))
}

// noteOrganisationChange notes a new name and a new address of org.
func (t *txn) noteOrganisationChange(org uuid.UUID, oldName, oldSlug, name, slug string) {
	if name != oldName {
		t.noteOrganisation(activity.OrganisationRenamed, org, name)
	}
	if slug != oldSlug {
		t.noteOrganisation(activity.OrganisationSlugChanged, org, name)
	}
}

// noteProjectChange notes what a save of the project was changed: once in the
// project, and a new name in its organisation too, where projects are listed.
func (t *txn) noteProjectChange(was projectAccess, now Project) {
	var changed []string
	if now.Name != was.name {
		changed = append(changed, "name")
		t.noteProject(activity.ProjectRenamed, was.org, now.ID, now.Name)
	}
	if now.Slug != was.slug {
		changed = append(changed, "slug")
	}
	if len(changed) > 0 {
		t.note(activity.ProjectUpdated.In(now.ID, now.ID, now.Name, activity.Changed{Fields: changed}))
	}
}
