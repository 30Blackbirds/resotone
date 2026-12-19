package orgs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Member is one member of an organisation, as an admin sees them.
type Member struct {
	PersonID    uuid.UUID       `json:"personId"`
	DisplayName string          `json:"displayName"`
	Email       string          `json:"email,omitempty"`
	Role        string          `json:"role"`
	Status      string          `json:"status"`
	Source      string          `json:"source"`
	LastLoginAt *time.Time      `json:"lastLoginAt,omitempty"`
	Projects    []MemberProject `json:"projects"`
}

// MemberProject is one explicit project role of a member.
type MemberProject struct {
	ProjectID uuid.UUID `json:"projectId"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
}

// Contact is an owner or admin a member can turn to.
type Contact struct {
	PersonID    uuid.UUID `json:"personId"`
	DisplayName string    `json:"displayName"`
	Role        string    `json:"role"`
}

// MemberList is the answer to listing members: the whole list for an admin,
// only the count for a member.
type MemberList struct {
	MemberCount int      `json:"memberCount"`
	Members     []Member `json:"members,omitempty"`
}

// ListMembers lists an organisation's members. An admin sees every member with
// their project roles; a member sees how many there are.
func (s *Store) ListMembers(ctx context.Context, caller, org uuid.UUID) (MemberList, error) {
	var out MemberList
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgMember, false)
		if err != nil {
			return err
		}
		if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.org_members where org_id = $1`, org).Scan(&out.MemberCount); err != nil {
			return fmt.Errorf("orgs: count members: %w", err)
		}
		if m.role < OrgAdmin {
			return nil
		}
		out.Members, err = t.members(org, uuid.Nil)
		return err
	})
	return out, err
}

// member reads one member of org after a change, or is ErrNotFound.
func (t *txn) member(org, person uuid.UUID) (Member, error) {
	ms, err := t.members(org, person)
	if err != nil {
		return Member{}, err
	}
	if len(ms) != 1 {
		return Member{}, ErrNotFound
	}
	return ms[0], nil
}

// members reads an organisation's members (or one, when person is set) under
// the organisation's scope.
func (t *txn) members(org, person uuid.UUID) ([]Member, error) {
	rows, err := t.Query(t.ctx, `
		select m.person_id, p.display_name, coalesce(p.email, ''), m.role, m.status, m.source, p.last_login_at
		from resonans_app.org_members m join resonans_app.people p on p.id = m.person_id
		where m.org_id = $1 and ($2 = '00000000-0000-0000-0000-000000000000'::uuid or m.person_id = $2)
		order by p.display_name, m.person_id`, org, person)
	if err != nil {
		return nil, fmt.Errorf("orgs: list members: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Member, error) {
		m := Member{Projects: []MemberProject{}}
		return m, r.Scan(&m.PersonID, &m.DisplayName, &m.Email, &m.Role, &m.Status, &m.Source, &m.LastLoginAt)
	})
	if err != nil {
		return nil, fmt.Errorf("orgs: scan members: %w", err)
	}
	idx := map[uuid.UUID]int{}
	for i, m := range out {
		idx[m.PersonID] = i
	}
	prows, err := t.Query(t.ctx, `
		select pm.person_id, pm.project_id, p.name, pm.role, pm.status
		from resonans_app.project_members pm join resonans_app.projects p on p.id = pm.project_id
		where pm.org_id = $1 and p.deleted_at is null order by p.name`, org)
	if err != nil {
		return nil, fmt.Errorf("orgs: member projects: %w", err)
	}
	defer prows.Close()
	for prows.Next() {
		var pid uuid.UUID
		var mp MemberProject
		if err := prows.Scan(&pid, &mp.ProjectID, &mp.Name, &mp.Role, &mp.Status); err != nil {
			return nil, fmt.Errorf("orgs: scan member project: %w", err)
		}
		if i, ok := idx[pid]; ok {
			out[i].Projects = append(out[i].Projects, mp)
		}
	}
	return out, prows.Err()
}

// Contacts lists the active owners and admins of an organisation, by name: who
// a member asks for a role. Any member.
func (s *Store) Contacts(ctx context.Context, caller, org uuid.UUID) ([]Contact, error) {
	out := []Contact{}
	err := s.inTx(ctx, func(t *txn) error {
		if _, err := t.requireOrg(org, caller, OrgMember, false); err != nil {
			return err
		}
		rows, err := t.Query(t.ctx, `select m.person_id, p.display_name, m.role
			from resonans_app.org_members m join resonans_app.people p on p.id = m.person_id
			where m.org_id = $1 and m.status = 'active' and m.role in ('owner', 'admin')
			order by m.role desc, p.display_name`, org)
		if err != nil {
			return fmt.Errorf("orgs: contacts: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Contact, error) {
			var c Contact
			return c, r.Scan(&c.PersonID, &c.DisplayName, &c.Role)
		})
		return err
	})
	return out, err
}

// sharesOrg reports whether caller and person belong to one organisation: the
// only people a caller may add by id are people they already work with.
func (t *txn) sharesOrg(caller, person uuid.UUID) (bool, error) {
	if err := t.scope("app.person_id", caller.String()); err != nil {
		return false, err
	}
	rows, err := t.Query(t.ctx, `select org_id from resonans_app.org_members where person_id = $1`, caller)
	if err != nil {
		return false, fmt.Errorf("orgs: caller organisations: %w", err)
	}
	orgs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return false, err
	}
	for _, o := range orgs {
		if err := t.scope("app.org_id", o.String()); err != nil {
			return false, err
		}
		var ok bool
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_members where org_id = $1 and person_id = $2)`,
			o, person).Scan(&ok); err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// AddMember adds a person the caller already works with to an organisation.
// Adding someone who has the same role already changes nothing; a different
// role is a conflict (change the role instead).
func (s *Store) AddMember(ctx context.Context, caller, org, person uuid.UUID, role string) (Member, bool, error) {
	r, ok := ParseOrgRole(role)
	if !ok {
		return Member{}, false, invalid("role must be member, admin or owner")
	}
	var out Member
	created := false
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgAdmin, false)
		if err != nil {
			return err
		}
		if !CanSetOrgRole(m.role, OrgNone, r) {
			return forbidden("cannot give organisation role %s", r)
		}
		existing, err := t.members(org, person)
		if err != nil {
			return err
		}
		if len(existing) == 1 {
			if existing[0].Role != r.String() {
				return conflict("already a member; change the role instead")
			}
			out = existing[0]
			return nil
		}
		ok, err := t.sharesOrg(caller, person)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		if err := t.scope("app.person_id", person.String()); err != nil {
			return err
		}
		if err := t.orgCap(person); err != nil {
			return err
		}
		if err := t.scope("app.org_id", org.String(), "app.person_id", caller.String()); err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source, created_by, updated_by)
			values ($1, $2, $3, 'manual', $4, $4)`, org, person, r.String(), caller); err != nil {
			return fmt.Errorf("orgs: add member: %w", err)
		}
		created = true
		out, err = t.member(org, person)
		return err
	})
	return out, created, err
}

// target reads and locks one member of the organisation in scope.
func (t *txn) target(org, person uuid.UUID) (OrgRole, string, error) {
	var role, status string
	err := t.QueryRow(t.ctx, `select role, status from resonans_app.org_members where org_id = $1 and person_id = $2 for update`,
		org, person).Scan(&role, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrgNone, "", ErrNotFound
	}
	if err != nil {
		return OrgNone, "", fmt.Errorf("orgs: read member: %w", err)
	}
	r, _ := ParseOrgRole(role)
	return r, status, nil
}

// guardLastOwner refuses a change that would leave the organisation without an
// active owner. The owners' rows are locked first, so two owners demoting each
// other at once cannot both succeed.
func (t *txn) guardLastOwner(org, person uuid.UUID) error {
	rows, err := t.Query(t.ctx, `select person_id from resonans_app.org_members
		where org_id = $1 and role = 'owner' and status = 'active' order by person_id for update`, org)
	if err != nil {
		return fmt.Errorf("orgs: lock owners: %w", err)
	}
	owners, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, o := range owners {
		if o != person {
			return nil
		}
	}
	return conflict("last owner")
}

// SetMemberRole changes a member's organisation role. An admin moves people
// between member and admin; an owner changes any role. The same role changes
// nothing.
func (s *Store) SetMemberRole(ctx context.Context, caller, org, person uuid.UUID, role string) (Member, error) {
	r, ok := ParseOrgRole(role)
	if !ok {
		return Member{}, invalid("role must be member, admin or owner")
	}
	var out Member
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgAdmin, false)
		if err != nil {
			return err
		}
		cur, _, err := t.target(org, person)
		if err != nil {
			return err
		}
		if cur != r {
			if !CanSetOrgRole(m.role, cur, r) {
				return forbidden("cannot change organisation role %s to %s", cur, r)
			}
			if cur == OrgOwner {
				if err := t.guardLastOwner(org, person); err != nil {
					return err
				}
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.org_members set role = $3, updated_at = now(), updated_by = $4
				where org_id = $1 and person_id = $2`, org, person, r.String(), caller); err != nil {
				return fmt.Errorf("orgs: set role: %w", err)
			}
		}
		out, err = t.member(org, person)
		return err
	})
	return out, err
}

// SetMemberDisabled blocks or unblocks a member in the organisation and every
// project in it. Admins; an owner is blocked only by an owner; the last active
// owner cannot be.
func (s *Store) SetMemberDisabled(ctx context.Context, caller, org, person uuid.UUID, disabled bool) (Member, error) {
	var out Member
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgAdmin, false)
		if err != nil {
			return err
		}
		cur, status, err := t.target(org, person)
		if err != nil {
			return err
		}
		if !CanRemoveOrgMember(m.role, cur) {
			return forbidden("blocking an owner requires organisation role owner")
		}
		want := "active"
		if disabled {
			want = "disabled"
		}
		if status != want {
			if disabled && cur == OrgOwner {
				if err := t.guardLastOwner(org, person); err != nil {
					return err
				}
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.org_members set status = $3, updated_at = now(), updated_by = $4
				where org_id = $1 and person_id = $2`, org, person, want, caller); err != nil {
				return fmt.Errorf("orgs: set status: %w", err)
			}
		}
		out, err = t.member(org, person)
		return err
	})
	return out, err
}

// Removal is what removing a member did, and what it left in place.
type Removal struct {
	MembershipRemoved  bool     `json:"membershipRemoved"`
	ProjectsRemoved    int      `json:"projectsRemoved"`
	PersonalDataErased bool     `json:"personalDataErased"`
	Remains            []string `json:"remains"`
}

// RemoveMember removes a person from an organisation and from every project in
// it, in one transaction. Anyone may leave, except the last owner; admins remove
// members and admins, owners remove anyone. With erase, the person's name,
// address and identity are erased too, but only once they belong to nothing
// else anywhere.
func (s *Store) RemoveMember(ctx context.Context, caller, org, person uuid.UUID, erase bool) (Removal, error) {
	out := Removal{Remains: []string{
		"API keys the person created keep working until revoked",
		"authorship of content, versions and webhook events stays",
		"invitations the person sent stay open until revoked or expired",
	}}
	err := s.inTx(ctx, func(t *txn) error {
		min := OrgAdmin
		if caller == person {
			min = OrgMember
		}
		m, err := t.requireOrg(org, caller, min, false)
		if err != nil {
			return err
		}
		cur, _, err := t.target(org, person)
		if err != nil {
			return err
		}
		if caller != person && !CanRemoveOrgMember(m.role, cur) {
			return forbidden("removing an owner requires organisation role owner")
		}
		if cur == OrgOwner {
			if err := t.guardLastOwner(org, person); err != nil {
				return err
			}
		}
		if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.project_members where org_id = $1 and person_id = $2`,
			org, person).Scan(&out.ProjectsRemoved); err != nil {
			return fmt.Errorf("orgs: count project roles: %w", err)
		}
		// The project memberships go with the organisation membership: the
		// foreign key cascades, so no project role can outlive it.
		if _, err := t.Exec(t.ctx, `delete from resonans_app.org_members where org_id = $1 and person_id = $2`, org, person); err != nil {
			return fmt.Errorf("orgs: remove member: %w", err)
		}
		out.MembershipRemoved = true
		if erase {
			out.PersonalDataErased, err = t.eraseIfAlone(person)
		}
		return err
	})
	return out, err
}

// eraseIfAlone erases a person's personal data when they belong to no
// organisation any more. The row stays, so authorship keeps resolving; the
// identity is replaced, so it can never sign in again.
func (t *txn) eraseIfAlone(person uuid.UUID) (bool, error) {
	if err := t.scope("app.person_id", person.String()); err != nil {
		return false, err
	}
	var any bool
	if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_members where person_id = $1)`, person).Scan(&any); err != nil {
		return false, fmt.Errorf("orgs: remaining memberships: %w", err)
	}
	if any {
		return false, nil
	}
	tag, err := t.Exec(t.ctx, `update resonans_app.people set issuer = 'erased', sub = 'erased:' || id::text,
		display_name = '', email = null, status = 'erased', erased_at = now(), last_login_at = null
		where id = $1 and status <> 'erased'`, person)
	if err != nil {
		return false, fmt.Errorf("orgs: erase: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
