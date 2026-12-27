package orgs

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
)

// Comparing who could do what before the upgrade to organisations with who can
// now (US-R071). The per-project user tables of earlier releases are kept as
// they were at the upgrade, so both sides are in the same database.

// AccessChange is one person whose own role in a project is not what it was
// before the upgrade. Before and After are a role, "none", or a role that is
// disabled ("editor (disabled)").
type AccessChange struct {
	Project, Person uuid.UUID
	Name            string // the person's
	Before, After   string
}

// ImplicitAccess is one person who administers a project through their role in
// its organisation, which did not exist before the upgrade.
type ImplicitAccess struct {
	Project, Person uuid.UUID
	Name            string
	OrgRole         string // "owner" or "admin"
	Before          string // their own role before the upgrade, as in AccessChange
}

// AccessComparison is what OperatorCompareAccess found.
type AccessComparison struct {
	Projects int
	// Changes are the differences nothing in the upgrade explains; Implicit is
	// the access that follows from organisation roles.
	Changes  []AccessChange
	Implicit []ImplicitAccess
}

// held is somebody's own role in one project.
type held struct {
	person   uuid.UUID
	name     string
	role     string
	disabled bool
}

func (h held) String() string {
	switch {
	case h.role == "":
		return auth.RoleNone.String()
	case h.disabled:
		return h.role + " (disabled)"
	}
	return h.role
}

// OperatorCompareAccess compares every (person, project, role) from before the
// upgrade with today's, over every project, and lists access through the
// organisation by itself. It reads only. A database with members and no user
// from before the upgrade is a conflict: there is nothing to compare with.
func (s *Store) OperatorCompareAccess(ctx context.Context) (AccessComparison, error) {
	var out AccessComparison
	err := s.inTx(ctx, func(t *txn) error {
		// One moment in time, and a promise the database keeps.
		if _, err := t.Exec(t.ctx, `set transaction isolation level repeatable read, read only`); err != nil {
			return fmt.Errorf("orgs: read only: %w", err)
		}
		projects, err := t.operatorIDs(`select id from resonans_app.projects order by id`)
		if err != nil {
			return err
		}
		out.Projects = len(projects)
		upgraded, members := false, false
		for _, p := range projects {
			row, err := t.readProject(p, false)
			if err != nil {
				return err
			}
			before, legacy, err := t.accessBefore(p)
			if err != nil {
				return err
			}
			now, err := t.accessNow(p)
			if err != nil {
				return err
			}
			admins, err := t.held(`select m.person_id, p.display_name, m.role, false
				from resonans_app.org_members m join resonans_app.people p on p.id = m.person_id
				where m.org_id = $1 and m.role in ('owner', 'admin') and m.status = 'active'`, row.org)
			if err != nil {
				return err
			}
			upgraded, members = upgraded || legacy, members || len(now) > 0
			out.compare(p, before, now, admins)
		}
		if members && !upgraded {
			return conflict("this database holds no users from before organisations; there is nothing to compare with")
		}
		return nil
	})
	return out, err
}

// accessBefore reads the roles a project's users held before the upgrade, by
// the person each user became, and whether it had any user at all.
func (t *txn) accessBefore(project uuid.UUID) ([]held, bool, error) {
	users, err := t.held(`select coalesce(l.person_id, u.id), u.display_name, coalesce(r.role, ''), u.status <> 'active'
		from resonans_app.users u
		left join resonans_app.user_roles r on r.tenant_id = u.tenant_id and r.user_id = u.id
		left join resonans_app.person_legacy_users l on l.legacy_user_id = u.id
		where u.tenant_id = $1`, project)
	any := len(users) > 0
	return slices.DeleteFunc(users, func(h held) bool { return h.role == "" }), any, err
}

// accessNow reads the roles people hold in a project themselves. Somebody
// disabled in the organisation is disabled in each of its projects.
func (t *txn) accessNow(project uuid.UUID) ([]held, error) {
	return t.held(`select m.person_id, p.display_name, m.role, m.status <> 'active' or om.status <> 'active'
		from resonans_app.project_members m
		join resonans_app.people p on p.id = m.person_id
		join resonans_app.org_members om on om.org_id = m.org_id and om.person_id = m.person_id
		where m.project_id = $1`, project)
}

func (t *txn) held(q string, id uuid.UUID) ([]held, error) {
	rows, err := t.Query(t.ctx, q, id)
	if err != nil {
		return nil, fmt.Errorf("orgs: read access: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (held, error) {
		var h held
		return h, r.Scan(&h.person, &h.name, &h.role, &h.disabled)
	})
	if err != nil {
		return nil, fmt.Errorf("orgs: read access: %w", err)
	}
	return out, nil
}

// compare adds one project: what each person held before and holds now, and
// who administers it through the organisation.
func (c *AccessComparison) compare(project uuid.UUID, before, now, admins []held) {
	was, is := byPerson(before), byPerson(now)
	people := append(slices.Clone(before), now...)
	slices.SortFunc(people, func(a, b held) int { return cmp.Compare(a.person.String(), b.person.String()) })
	for i, h := range people {
		if i > 0 && people[i-1].person == h.person {
			continue
		}
		if b, a := was[h.person].String(), is[h.person].String(); a != b {
			c.Changes = append(c.Changes, AccessChange{
				Project: project, Person: h.person, Name: cmp.Or(is[h.person].name, h.name), Before: b, After: a,
			})
		}
	}
	for _, h := range admins {
		if is[h.person].disabled {
			continue // blocked in this project, whatever the organisation says
		}
		c.Implicit = append(c.Implicit, ImplicitAccess{
			Project: project, Person: h.person, Name: h.name, OrgRole: h.role, Before: was[h.person].String(),
		})
	}
}

func byPerson(hs []held) map[uuid.UUID]held {
	out := make(map[uuid.UUID]held, len(hs))
	for _, h := range hs {
		out[h.person] = h
	}
	return out
}
