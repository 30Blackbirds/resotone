package orgs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// One lock order, for every write in this package:
//
//  1. the organisations it is about, by id
//  2. the project
//  3. the person
//  4. invitations
//
// The organisation's row is the gate: whoever holds it is alone in changing the
// organisation, its members, its invitations and which projects it holds. So a
// check made under the lock (it is live, somebody else is an owner, the address
// is free) still holds at the commit, and two writes cannot wait for each other.

var errOrgDeleted = coded("organisation_deleted", conflict("the organisation is deleted"))

// lockOrgs locks organisations until the transaction ends. An organisation
// that was deleted while this waited is errOrgDeleted, one that does not exist
// is ErrNotFound; every row is locked either way. It leaves another scope set.
func (t *txn) lockOrgs(orgs ...uuid.UUID) error {
	orgs = slices.Clone(orgs)
	slices.SortFunc(orgs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	var refused error
	for _, org := range slices.Compact(orgs) {
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		before, err := t.orgDeleted(org)
		if errors.Is(err, ErrNotFound) {
			refused = err
			continue
		}
		if err != nil {
			return err
		}
		var after bool
		err = t.QueryRow(t.ctx, `select deleted_at is not null from resonans_app.organisations where id = $1 for update`, org).Scan(&after)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			refused = ErrNotFound
		case err != nil:
			return fmt.Errorf("orgs: lock organisation: %w", err)
		case after && !before:
			refused = errOrgDeleted
		}
	}
	return refused
}

// lockProject locks a project that was read in org, after its organisation and
// the ones in also. It leaves another scope set.
func (t *txn) lockProject(project, org uuid.UUID, also ...uuid.UUID) error {
	if err := t.lockOrgs(append(also, org)...); err != nil {
		return err
	}
	if err := t.scope("app.tenant_id", project.String()); err != nil {
		return err
	}
	var now uuid.UUID
	err := t.QueryRow(t.ctx, `select org_id from resonans_app.projects where id = $1 for update`, project).Scan(&now)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("orgs: lock project: %w", err)
	}
	if now != org {
		return coded("project_moved", conflict("the project was moved to another organisation; reload and try again"))
	}
	return nil
}

// changeOrg is requireOrg for a write: the caller's right is checked, the
// organisation locked, and the right checked again as it is under the lock.
func (t *txn) changeOrg(org, person uuid.UUID, min OrgRole, allowDeleted bool) (orgMembership, error) {
	if m, err := t.requireOrg(org, person, min, allowDeleted); err != nil {
		return m, err
	}
	if err := t.lockOrgs(org); err != nil {
		return orgMembership{}, err
	}
	return t.requireOrg(org, person, min, allowDeleted)
}

// changeProject is requireProject for a write; see changeOrg.
func (t *txn) changeProject(project, person uuid.UUID, allowDeleted bool) (projectAccess, error) {
	a, err := t.requireProject(project, person, allowDeleted)
	if err != nil {
		return a, err
	}
	if err := t.lockProject(project, a.org); err != nil {
		return projectAccess{}, err
	}
	return t.requireProject(project, person, allowDeleted)
}
