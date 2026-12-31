package orgs

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/users"
)

// Invitation lengths, in days.
const (
	DefaultInvitationDays = 14
	MaxInvitationDays     = 90
)

// Grant is a project role an invitation gives on acceptance.
type Grant struct {
	ProjectID   uuid.UUID `json:"projectId"`
	ProjectName string    `json:"projectName,omitempty"`
	Role        string    `json:"role"`
	// Gone is set when the project was deleted or moved to another
	// organisation after the invitation was sent: accepting gives nothing there.
	Gone bool `json:"gone,omitempty"`
}

// Invitation is an invitation to an organisation, with its project grants.
type Invitation struct {
	ID         uuid.UUID  `json:"id"`
	OrgID      uuid.UUID  `json:"orgId"`
	OrgName    string     `json:"orgName,omitempty"`
	Email      string     `json:"email"`
	OrgRole    string     `json:"orgRole"`
	Status     string     `json:"status"`
	Grants     []Grant    `json:"grants"`
	CreatedAt  time.Time  `json:"createdAt"`
	CreatedBy  *uuid.UUID `json:"createdBy,omitempty"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	AcceptedAt *time.Time `json:"acceptedAt,omitempty"`
	AcceptedBy *uuid.UUID `json:"acceptedBy,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
	DeclinedAt *time.Time `json:"declinedAt,omitempty"`
	// InviterName is who sent it, shown to the invited person on the link's page.
	InviterName string `json:"inviterName,omitempty"`
	// MailFailed is that the mail with the link could not be delivered; set only
	// in the list the inviter reads.
	MailFailed bool `json:"mailFailed,omitempty"`
	// Link is the token of the invitation's link. It exists only in the answer
	// to the request that created the invitation; the database keeps its hash.
	Link string `json:"-"`
}

// NewInvitation is what an inviter chooses.
type NewInvitation struct {
	Email   string  `json:"email"`
	OrgRole string  `json:"orgRole"`
	Grants  []Grant `json:"grants"`
	Days    int     `json:"expiresInDays"`
	// Replaces is an open invitation to the same address that this one takes
	// the place of: it is withdrawn when, and only when, this one is made.
	Replaces *uuid.UUID `json:"replaces"`
}

// Acceptance is what accepting an invitation did.
type Acceptance struct {
	OrgID   uuid.UUID `json:"orgId"`
	OrgRole string    `json:"orgRole"`
	Granted []Grant   `json:"granted"`
	// Skipped are grants on projects that were deleted, or moved to another
	// organisation after the invitation was sent.
	Skipped []Grant `json:"skipped"`
}

func normalizeEmail(s string) (string, bool) { return users.NormalizeEmail(s) }

const invCols = `i.id, i.org_id, i.email, i.org_role, i.created_at, i.created_by, i.expires_at,
	i.accepted_at, i.accepted_by, i.revoked_at, i.declined_at, i.closed_at`

// openInvitation holds for an invitation nobody has answered or closed; with
// `i.expires_at > now()` it can still be accepted.
const openInvitation = `i.accepted_at is null and i.revoked_at is null and i.declined_at is null and i.closed_at is null`

// The refusals both invitation routes share; the project route maps them to
// its own errors.
var (
	errAlreadyMember   = coded("already_member", conflict("a member already has this address; change their role instead"))
	errAlreadyInvited  = coded("already_invited", conflict("already invited"))
	errAlreadyAccepted = conflict("the invitation was already accepted")
)

// codeTooManyInvitations is an invitation past the organisation's cap.
const codeTooManyInvitations = "too_many_invitations"

// invitationDays is a new invitation's lifetime in days: the default for 0.
func invitationDays(days int) (int, error) {
	if days == 0 {
		return DefaultInvitationDays, nil
	}
	if days < 1 || days > MaxInvitationDays {
		return 0, invalid("expiresInDays must be 1-%d", MaxInvitationDays)
	}
	return days, nil
}

// invitee checks who an invitation is for and as what.
func invitee(email, orgRole string) (string, OrgRole, error) {
	email, ok := normalizeEmail(email)
	if !ok {
		return "", OrgNone, coded("invalid_email", invalid("email must be one email address"))
	}
	role, ok := ParseOrgRole(orgRole)
	if !ok {
		return "", OrgNone, invalid("orgRole must be member, admin or owner")
	}
	return email, role, nil
}

// newInvitation stores an invitation to email in org with grants, under the
// scope the caller set. It refuses an address a member of org already has and
// an invitation past the organisation's cap, and closes the address's expired
// invitations first so they neither count nor block the new one. replaced is
// the invitation it takes the place of, or nil.
func (t *txn) newInvitation(org uuid.UUID, email string, role OrgRole, by *uuid.UUID, days int, grants []Grant, replaced *Invitation) (Invitation, error) {
	var member bool
	if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_members m
		join resonans_app.people p on p.id = m.person_id where m.org_id = $1 and lower(p.email) = $2)`,
		org, email).Scan(&member); err != nil {
		return Invitation{}, fmt.Errorf("orgs: member check: %w", err)
	}
	if member {
		return Invitation{}, errAlreadyMember
	}
	if _, err := t.Exec(t.ctx, `update resonans_app.org_invitations i set closed_at = now()
		where i.org_id = $1 and i.email = $2 and `+openInvitation+` and i.expires_at <= now()`, org, email); err != nil {
		return Invitation{}, fmt.Errorf("orgs: close expired: %w", err)
	}
	var open int
	if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.org_invitations i
		where i.org_id = $1 and `+openInvitation+` and i.expires_at > now()`, org).Scan(&open); err != nil {
		return Invitation{}, fmt.Errorf("orgs: count invitations: %w", err)
	}
	if open >= t.caps.OpenInvitationsPerOrg {
		return Invitation{}, coded(codeTooManyInvitations,
			conflict("an organisation can have at most %d open invitations, a limit set for this installation", t.caps.OpenInvitationsPerOrg))
	}
	link, linkHash := secret.New()
	in, err := scanInvitation(t.QueryRow(t.ctx, `insert into resonans_app.org_invitations as i
		(org_id, email, org_role, created_by, expires_at, link_hash) values ($1, $2, $3, $4, now() + make_interval(days => $5), $6)
		returning `+invCols, org, email, role.String(), by, days, linkHash), time.Now())
	if isUnique(err) {
		return Invitation{}, errAlreadyInvited
	}
	if err != nil {
		return Invitation{}, fmt.Errorf("orgs: insert invitation: %w", err)
	}
	for _, g := range grants {
		if _, err := t.Exec(t.ctx, `insert into resonans_app.org_invitation_grants (invitation_id, org_id, project_id, role)
			values ($1, $2, $3, $4)`, in.ID, org, g.ProjectID, g.Role); err != nil {
			return Invitation{}, fmt.Errorf("orgs: insert grant: %w", err)
		}
	}
	in.Link = link
	if err := t.fill(&in); err != nil {
		return Invitation{}, err
	}
	t.noteInvited(in, replaced)
	return in, nil
}

// withdraw is revoke for an invitation nothing takes the place of.
func (t *txn) withdraw(in Invitation) (Invitation, error) {
	out, err := t.revoke(in)
	if err == nil && out.Status != in.Status {
		t.note(activity.InvitationRevoked.In(in.OrgID, in.ID, activity.None{}))
	}
	return out, err
}

// lockInvitation locks the one invitation where matches, or is ErrNotFound.
func (t *txn) lockInvitation(where string, args ...any) (Invitation, error) {
	in, err := scanInvitation(t.QueryRow(t.ctx, `select `+invCols+` from resonans_app.org_invitations i
		where `+where+` for update`, args...), time.Now())
	if errors.Is(err, pgx.ErrNoRows) {
		return in, ErrNotFound
	}
	if err != nil {
		return in, fmt.Errorf("orgs: lock invitation: %w", err)
	}
	return in, nil
}

// revoke closes a locked invitation: a pending one is revoked, an accepted one
// is errAlreadyAccepted, and one already closed is returned as it is.
func (t *txn) revoke(in Invitation) (Invitation, error) {
	switch in.Status {
	case "accepted":
		return in, errAlreadyAccepted
	case "pending":
		var err error
		in, err = scanInvitation(t.QueryRow(t.ctx, `update resonans_app.org_invitations i set revoked_at = now()
			where i.id = $1 returning `+invCols, in.ID), time.Now())
		if err != nil {
			return in, fmt.Errorf("orgs: revoke: %w", err)
		}
	}
	return in, t.fill(&in)
}

// invitationOrg finds and locks the organisation of an invitation to email, and
// scopes the transaction to it, so the invitation can be locked.
func (t *txn) invitationOrg(id uuid.UUID, email string, also ...string) (uuid.UUID, error) {
	if err := t.scope("app.person_email", email); err != nil {
		return uuid.Nil, err
	}
	var org uuid.UUID
	if err := t.QueryRow(t.ctx, `select org_id from resonans_app.org_invitations where id = $1 and email = $2`,
		id, email).Scan(&org); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("orgs: find invitation: %w", err)
	}
	if err := t.lockOrgs(org); err != nil {
		return uuid.Nil, err
	}
	return org, t.scope(append([]string{"app.org_id", org.String()}, also...)...)
}

func scanInvitation(row pgx.Row, now time.Time) (Invitation, error) {
	var in Invitation
	var closed *time.Time
	err := row.Scan(&in.ID, &in.OrgID, &in.Email, &in.OrgRole, &in.CreatedAt, &in.CreatedBy, &in.ExpiresAt,
		&in.AcceptedAt, &in.AcceptedBy, &in.RevokedAt, &in.DeclinedAt, &closed)
	switch {
	case in.AcceptedAt != nil:
		in.Status = "accepted"
	case in.RevokedAt != nil:
		in.Status = "revoked"
	case in.DeclinedAt != nil:
		in.Status = "declined"
	case closed != nil || !in.ExpiresAt.After(now):
		in.Status = "expired"
	default:
		in.Status = "pending"
	}
	in.Grants = []Grant{}
	return in, err
}

// grantsOf fills the grants of the invitations, with the project names visible
// in the current scope.
func (t *txn) grantsOf(invs []Invitation) error {
	if len(invs) == 0 {
		return nil
	}
	idx := map[uuid.UUID]int{}
	ids := make([]uuid.UUID, len(invs))
	for i, in := range invs {
		idx[in.ID] = i
		ids[i] = in.ID
	}
	rows, err := t.Query(t.ctx, `
		select g.invitation_id, g.project_id, coalesce(p.name, ''), g.role,
		       p.id is null or p.deleted_at is not null or p.org_id <> g.org_id
		from resonans_app.org_invitation_grants g
		left join resonans_app.projects p on p.id = g.project_id
		where g.invitation_id = any($1)
		order by p.name, g.project_id`, ids)
	if err != nil {
		return fmt.Errorf("orgs: grants: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var inv uuid.UUID
		var g Grant
		if err := rows.Scan(&inv, &g.ProjectID, &g.ProjectName, &g.Role, &g.Gone); err != nil {
			return fmt.Errorf("orgs: scan grant: %w", err)
		}
		invs[idx[inv]].Grants = append(invs[idx[inv]].Grants, g)
	}
	return rows.Err()
}

// openInvitationsFor lists the open invitations to an address, oldest first,
// and the organisation of each.
func (t *txn) openInvitationsFor(email string) (ids, orgs []uuid.UUID, err error) {
	if err := t.scope("app.person_email", email); err != nil {
		return nil, nil, err
	}
	rows, err := t.Query(t.ctx, `
		select i.id, i.org_id from resonans_app.org_invitations i
		where i.email = $1 and `+openInvitation+` and i.expires_at > now()
		order by i.created_at, i.id`, email)
	if err != nil {
		return nil, nil, fmt.Errorf("orgs: open invitations: %w", err)
	}
	var id, org uuid.UUID
	_, err = pgx.ForEachRow(rows, []any{&id, &org}, func() error {
		ids, orgs = append(ids, id), append(orgs, org)
		return nil
	})
	return ids, orgs, err
}

const (
	orgRank  = `case %s when 'owner' then 3 when 'admin' then 2 when 'member' then 1 else 0 end`
	projRank = `case %s when 'viewer' then 1 when 'reviewer' then 2 when 'editor' then 3 when 'publisher' then 4 when 'developer' then 5 when 'admin' then 6 else 0 end`
)

// fill loads one invitation's grants.
func (t *txn) fill(in *Invitation) error {
	s := []Invitation{*in}
	err := t.grantsOf(s)
	*in = s[0]
	return err
}

// accept accepts one invitation for person, whose verified address is email:
// it locks the organisation, the person and the invitation, checks the
// invitation is still open and for that address, adds
// the organisation role and each grant whose project is still live and still
// in the organisation, and never lowers a role the person already holds.
func (t *txn) accept(id, person uuid.UUID, email string) (Acceptance, error) {
	var acc Acceptance
	org, err := t.invitationOrg(id, email, "app.person_id", person.String())
	if err != nil {
		return acc, err
	}
	var status string
	if err := t.QueryRow(t.ctx, `select status from resonans_app.people where id = $1 for update`, person).Scan(&status); err != nil {
		return acc, fmt.Errorf("orgs: lock person: %w", err)
	}
	if status != "active" {
		return acc, forbidden("account erased")
	}
	in, err := t.lockInvitation(`i.id = $1`, id)
	if err != nil {
		return acc, err
	}
	if in.Status != "pending" || in.Email != email {
		return acc, conflict("the invitation is %s", in.Status)
	}
	orgDeleted, err := t.orgDeleted(org)
	if err != nil {
		return acc, err
	}
	if orgDeleted {
		return acc, errOrgDeleted
	}
	had, mStatus, err := t.target(org, person)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return acc, err
	}
	if mStatus == "disabled" {
		return acc, forbidden("account disabled")
	}
	if had == OrgNone {
		if err := t.orgCap(person); err != nil {
			return acc, err
		}
	}
	if _, err := t.Exec(t.ctx, fmt.Sprintf(`
		insert into resonans_app.org_members (org_id, person_id, role, source, created_by, updated_by)
		values ($1, $2, $3, 'invitation', $4, $2)
		on conflict (org_id, person_id) do update set role = excluded.role, updated_at = now(), updated_by = $2
		where %s < %s`, fmt.Sprintf(orgRank, "org_members.role"), fmt.Sprintf(orgRank, "excluded.role")),
		org, person, in.OrgRole, in.CreatedBy); err != nil {
		return acc, fmt.Errorf("orgs: add member: %w", err)
	}
	acc.OrgID, acc.OrgRole, acc.Granted, acc.Skipped = org, in.OrgRole, []Grant{}, []Grant{}
	if err := t.QueryRow(t.ctx, `select role from resonans_app.org_members where org_id = $1 and person_id = $2`,
		org, person).Scan(&acc.OrgRole); err != nil {
		return acc, fmt.Errorf("orgs: read role: %w", err)
	}
	// Whoever accepts made the change, also when signing in did it for them.
	t.by = &activity.Actor{Kind: activity.ByPerson, Person: person}
	t.note(activity.InvitationAccepted.In(org, id, activity.None{}))
	has, _ := ParseOrgRole(acc.OrgRole)
	t.noteOrgRole(org, person, had, has)
	if err := t.fill(&in); err != nil {
		return acc, err
	}
	for _, g := range in.Grants {
		var live bool
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.projects where id = $1 and org_id = $2 and deleted_at is null and copying_from is null)`,
			g.ProjectID, org).Scan(&live); err != nil {
			return acc, fmt.Errorf("orgs: read project: %w", err)
		}
		if !live {
			acc.Skipped = append(acc.Skipped, g)
			continue
		}
		var was *string
		err := t.QueryRow(t.ctx, fmt.Sprintf(`
			with old as (select role from resonans_app.project_members where project_id = $1 and person_id = $3)
			insert into resonans_app.project_members (project_id, org_id, person_id, role, source, created_by, updated_by)
			values ($1, $2, $3, $4, 'invitation', $5, $3)
			on conflict (project_id, person_id) do update set role = excluded.role, updated_at = now(), updated_by = $3
			where %s < %s
			returning (select role from old)`, fmt.Sprintf(projRank, "project_members.role"), fmt.Sprintf(projRank, "excluded.role")),
			g.ProjectID, org, person, g.Role, in.CreatedBy).Scan(&was)
		switch {
		case err == nil:
			t.noteProjectRole(g.ProjectID, person, was, g.Role)
		case !errors.Is(err, pgx.ErrNoRows): // no row: they have that role or a higher one
			return acc, fmt.Errorf("orgs: add project member: %w", err)
		}
		acc.Granted = append(acc.Granted, g)
	}
	if _, err := t.Exec(t.ctx, `update resonans_app.org_invitations set accepted_at = now(), accepted_by = $2 where id = $1`,
		id, person); err != nil {
		return acc, fmt.Errorf("orgs: mark accepted: %w", err)
	}
	// The provider may tell the address only when asked (UserInfo), and never in
	// the token: this is when it is known. Like the token's, it is contact data;
	// what a person may accept is always asked of the provider.
	if _, err := t.Exec(t.ctx, `update resonans_app.people set email = $2 where id = $1 and lower(email) is distinct from $2`,
		person, email); err != nil {
		return acc, fmt.Errorf("orgs: keep address: %w", err)
	}
	return acc, nil
}

// orgCap refuses a person who already belongs to the most organisations one
// person can.
func (t *txn) orgCap(person uuid.UUID) error {
	var n int
	if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.org_members where person_id = $1`, person).Scan(&n); err != nil {
		return fmt.Errorf("orgs: count organisations: %w", err)
	}
	if n >= t.caps.OrgsPerPerson {
		return coded("too_many_organisations", conflict("a person can belong to at most %d organisations, a limit set for this installation", t.caps.OrgsPerPerson))
	}
	return nil
}

// AcceptInvitation accepts one invitation to the caller's verified address.
func (s *Store) AcceptInvitation(ctx context.Context, person uuid.UUID, email string, id uuid.UUID) (Acceptance, error) {
	email, ok := normalizeEmail(email)
	if !ok {
		return Acceptance{}, ErrNotFound
	}
	var acc Acceptance
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		acc, err = t.accept(id, person, email)
		return err
	})
	return acc, err
}

// DeclineInvitation closes one open invitation to the caller's verified address.
func (s *Store) DeclineInvitation(ctx context.Context, email string, id uuid.UUID) error {
	email, ok := normalizeEmail(email)
	if !ok {
		return ErrNotFound
	}
	return s.inTx(ctx, func(t *txn) error {
		if _, err := t.invitationOrg(id, email); err != nil {
			return err
		}
		in, err := t.lockInvitation(`i.id = $1`, id)
		if err != nil {
			return err
		}
		if in.Status != "pending" {
			return conflict("the invitation is %s", in.Status)
		}
		return t.decline(in)
	})
}

// decline closes a locked, open invitation. Activity does not tell who did it,
// also when they are signed in: the organisation sees that somebody did.
func (t *txn) decline(in Invitation) error {
	if _, err := t.Exec(t.ctx, `update resonans_app.org_invitations set declined_at = now() where id = $1`, in.ID); err != nil {
		return fmt.Errorf("orgs: decline: %w", err)
	}
	t.by = &activity.Actor{Kind: activity.ByPerson}
	t.note(activity.InvitationDeclined.In(in.OrgID, in.ID, activity.None{}))
	return nil
}

// myInvitations lists the open invitations to a verified address, with the
// organisation's name and the grants.
func (t *txn) myInvitations(email string) ([]Invitation, error) {
	if err := t.scope("app.person_email", email); err != nil {
		return nil, err
	}
	rows, err := t.Query(t.ctx, `select `+invCols+`, coalesce(o.name, '') from resonans_app.org_invitations i
		left join resonans_app.organisations o on o.id = i.org_id and o.deleted_at is null
		where i.email = $1 and `+openInvitation+` and i.expires_at > now()
		order by i.created_at`, email)
	if err != nil {
		return nil, fmt.Errorf("orgs: my invitations: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Invitation, error) {
		var in Invitation
		var closed *time.Time
		err := r.Scan(&in.ID, &in.OrgID, &in.Email, &in.OrgRole, &in.CreatedAt, &in.CreatedBy, &in.ExpiresAt,
			&in.AcceptedAt, &in.AcceptedBy, &in.RevokedAt, &in.DeclinedAt, &closed, &in.OrgName)
		in.Status, in.Grants = "pending", []Grant{}
		return in, err
	})
	if err != nil {
		return nil, fmt.Errorf("orgs: scan invitation: %w", err)
	}
	live := out[:0]
	for _, in := range out {
		if in.OrgName != "" { // a deleted organisation's invitation is not offered
			live = append(live, in)
		}
	}
	return live, t.grantsOf(live)
}

// CreateInvitation invites an address to an organisation, optionally with
// project grants.
//
// An organisation admin invites with any organisation role up to their own
// (owner only by an owner) and any grants up to their role in each project. A
// project admin who is a plain organisation member may invite only as member,
// and only with grants on projects they administer. With in.Replaces it also
// withdraws that invitation, in the same transaction.
func (s *Store) CreateInvitation(ctx context.Context, caller, org uuid.UUID, in NewInvitation) (Invitation, error) {
	if in.OrgRole == "" {
		in.OrgRole = "member"
	}
	email, orgRole, err := invitee(in.Email, in.OrgRole)
	if err != nil {
		return Invitation{}, err
	}
	days, err := invitationDays(in.Days)
	if err != nil {
		return Invitation{}, err
	}
	var out Invitation
	err = s.inTx(ctx, func(t *txn) error {
		m, err := t.changeOrg(org, caller, OrgMember, false)
		if err != nil {
			return err
		}
		switch {
		case orgRole == OrgOwner && m.role < OrgOwner:
			return forbidden("only an owner can invite an owner")
		case m.role < OrgAdmin && (orgRole != OrgMember || len(in.Grants) == 0):
			return forbidden("requires organisation role admin, or project admin with a grant on the project")
		case orgRole > m.role:
			return forbidden("cannot invite with a role above your own")
		}
		seen := map[uuid.UUID]bool{}
		for _, g := range in.Grants {
			role, ok := ParseProjectRole(g.Role)
			if !ok {
				return invalid("grant role must be viewer, reviewer, editor, publisher, developer or admin")
			}
			if seen[g.ProjectID] {
				return invalid("one grant per project")
			}
			seen[g.ProjectID] = true
			a, err := t.requireProject(g.ProjectID, caller, false)
			if err != nil && (Status(err) == 0 || Code(err) == auth.SecondStepCode) {
				return err // the database failed, or a second step is missing: not the caller's grant
			}
			if err != nil || a.org != org {
				return invalid("project %s is not a live project of this organisation", g.ProjectID)
			}
			if !CanGrantProjectRole(a.role, role) {
				return forbidden("cannot grant %s on project %s", role, g.ProjectID)
			}
		}
		if err := t.scope("app.org_id", org.String(), "app.person_id", caller.String()); err != nil {
			return err
		}
		var replaced *Invitation
		if in.Replaces != nil {
			if replaced, err = t.replace(org, caller, *in.Replaces, m.role, email); err != nil {
				return err
			}
		}
		out, err = t.newInvitation(org, email, orgRole, &caller, days, in.Grants, replaced)
		return err
	})
	return out, err
}

// replace withdraws the open invitation to email that a new one takes the
// place of, and returns it. A project admin is refused one that also reaches projects they do
// not administer: they are not shown those grants, so the new one would lack
// them without anybody being told.
func (t *txn) replace(org, caller, id uuid.UUID, role OrgRole, email string) (*Invitation, error) {
	old, projects, err := t.lockRevocable(org, caller, id, role)
	if err != nil {
		return nil, err
	}
	if old.Email != email {
		return nil, invalid("replaces must be an invitation to the same address")
	}
	if old.Status != "pending" && old.Status != "expired" {
		return nil, coded("invitation_closed", conflict("the invitation is %s", old.Status))
	}
	if old, err = t.revoke(old); err != nil {
		return nil, err
	}
	if !role.AtLeast(OrgAdmin) && slices.ContainsFunc(old.Grants, func(g Grant) bool {
		return !g.Gone && !slices.Contains(projects, g.ProjectID)
	}) {
		return nil, coded("other_projects", forbidden("the invitation also has grants on projects you do not administer"))
	}
	return &old, nil
}

// administers lists the projects of org that caller, an ordinary member of it,
// administers, and leaves the transaction scoped to org. It gives the power of
// that role, so a missing second sign-in step refuses it.
func (t *txn) administers(org, caller uuid.UUID) ([]uuid.UUID, error) {
	projects, err := t.myProjects(caller)
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, p := range projects {
		if p.OrgID == org && p.Role == auth.RoleAdmin.String() {
			if err := secondStep(t.ctx, auth.RoleAdmin); err != nil {
				return nil, err
			}
			out = append(out, p.ID)
		}
	}
	return out, t.scope("app.org_id", org.String(), "app.person_id", caller.String())
}

// grantedIn holds for an invitation i with a grant on one of the projects in
// the given parameter.
const grantedIn = `exists (select 1 from resonans_app.org_invitation_grants g where g.invitation_id = i.id and g.project_id = any(%s))`

// onlyGrantsIn leaves the grants on projects: a project admin is not told
// which other projects an invitation reaches.
func onlyGrantsIn(in *Invitation, projects []uuid.UUID) {
	in.Grants = slices.DeleteFunc(in.Grants, func(g Grant) bool { return !slices.Contains(projects, g.ProjectID) })
}

// ListInvitations lists an organisation's invitations, newest first. An admin
// gets all of them; a project admin who is an ordinary member gets those to
// the projects they administer.
func (s *Store) ListInvitations(ctx context.Context, caller, org uuid.UUID) ([]Invitation, error) {
	var out []Invitation
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgMember, false)
		if err != nil {
			return err
		}
		if m.role.AtLeast(OrgAdmin) {
			out, err = t.invitationsWhere(`i.org_id = $1`, org)
			return err
		}
		projects, err := t.administers(org, caller)
		if err != nil {
			return err
		}
		if len(projects) == 0 {
			return forbidden("requires organisation role admin, or project admin")
		}
		out, err = t.invitationsWhere(`i.org_id = $1 and `+fmt.Sprintf(grantedIn, "$2"), org, projects)
		for i := range out {
			onlyGrantsIn(&out[i], projects)
		}
		return err
	})
	return out, err
}

func (t *txn) invitationsWhere(where string, args ...any) ([]Invitation, error) {
	rows, err := t.Query(t.ctx, `select `+invCols+` from resonans_app.org_invitations i where `+where+
		` order by i.created_at desc, i.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("orgs: list invitations: %w", err)
	}
	now := time.Now()
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Invitation, error) { return scanInvitation(r, now) })
	if err != nil {
		return nil, fmt.Errorf("orgs: scan invitation: %w", err)
	}
	return out, t.grantsOf(out)
}

// lockRevocable locks an invitation that caller, with role in org, may
// withdraw: an admin any; anybody else one they sent, or one to a project they
// administer. For the latter it returns those projects.
func (t *txn) lockRevocable(org, caller, id uuid.UUID, role OrgRole) (Invitation, []uuid.UUID, error) {
	if role.AtLeast(OrgAdmin) {
		in, err := t.lockInvitation(`i.id = $1 and i.org_id = $2`, id, org)
		return in, nil, err
	}
	projects, err := t.administers(org, caller)
	if err != nil {
		return Invitation{}, nil, err
	}
	in, err := t.lockInvitation(`i.id = $1 and i.org_id = $2 and (i.created_by = $3 or `+fmt.Sprintf(grantedIn, "$4")+`)`,
		id, org, caller, projects)
	return in, projects, err
}

// RevokeInvitation closes an open invitation (see lockRevocable for whose).
// Revoking a revoked one changes nothing; an accepted one is a conflict.
func (s *Store) RevokeInvitation(ctx context.Context, caller, org, id uuid.UUID) (Invitation, error) {
	var out Invitation
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.changeOrg(org, caller, OrgMember, false)
		if err != nil {
			return err
		}
		in, projects, err := t.lockRevocable(org, caller, id, m.role)
		if err != nil {
			return err
		}
		out, err = t.withdraw(in)
		if !m.role.AtLeast(OrgAdmin) {
			onlyGrantsIn(&out, projects)
		}
		return err
	})
	return out, err
}

// linkScope scopes the transaction to the one invitation whose link has hash.
func (t *txn) linkScope(hash []byte, also ...string) error {
	return t.scope(append([]string{"app.invitation_link", hex.EncodeToString(hash)}, also...)...)
}

// byLink is the invitation whose link has hash, locked when lock is set.
func (t *txn) byLink(hash []byte, lock bool) (Invitation, error) {
	if err := t.linkScope(hash); err != nil {
		return Invitation{}, err
	}
	if lock {
		return t.lockInvitation(`i.link_hash = $1`, hash)
	}
	in, err := scanInvitation(t.QueryRow(t.ctx, `select `+invCols+` from resonans_app.org_invitations i
		where i.link_hash = $1`, hash), time.Now())
	if errors.Is(err, pgx.ErrNoRows) {
		return in, ErrNotFound
	}
	if err != nil {
		return in, fmt.Errorf("orgs: read invitation: %w", err)
	}
	return in, nil
}

// LinkInvitation is what an invitation link shows (US-R008): the
// organisation, the grants and their projects, who sent it and its state.
func (s *Store) LinkInvitation(ctx context.Context, hash []byte) (Invitation, error) {
	var in Invitation
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		if in, err = t.byLink(hash, false); err != nil {
			return err
		}
		if err := t.QueryRow(t.ctx, `select coalesce((select name from resonans_app.organisations where id = $1 and deleted_at is null), ''),
			coalesce((select display_name from resonans_app.people where id = $2), '')`,
			in.OrgID, in.CreatedBy).Scan(&in.OrgName, &in.InviterName); err != nil {
			return fmt.Errorf("orgs: read invitation names: %w", err)
		}
		if in.Status == "pending" && in.OrgName == "" {
			in.Status = "revoked" // the organisation was deleted
		}
		return t.fill(&in)
	})
	return in, err
}

// AcceptLink accepts the invitation whose link has hash for person, whose
// verified address is email. The address must be the invited one.
func (s *Store) AcceptLink(ctx context.Context, person uuid.UUID, email string, hash []byte) (Acceptance, error) {
	email, ok := normalizeEmail(email)
	if !ok {
		return Acceptance{}, forbidden("the invitation is for another address")
	}
	var acc Acceptance
	err := s.inTx(ctx, func(t *txn) error {
		in, err := t.byLink(hash, false)
		if err != nil {
			return err
		}
		if in.Email != email {
			return forbidden("the invitation is for another address")
		}
		acc, err = t.accept(in.ID, person, email)
		return err
	})
	return acc, err
}

// DeclineLink closes the invitation whose link has hash (US-R009). Holding
// the link is the right to decline it.
func (s *Store) DeclineLink(ctx context.Context, hash []byte) error {
	return s.inTx(ctx, func(t *txn) error {
		in, err := t.byLink(hash, true)
		if err != nil {
			return err
		}
		if in.Status != "pending" {
			return conflict("the invitation is %s", in.Status)
		}
		return t.decline(in)
	})
}
