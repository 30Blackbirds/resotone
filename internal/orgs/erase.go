package orgs

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Erasing a person, table by table. The people row stays, so authorship
// (content, versions, comments, webhook events, API keys and invitations hold
// the person's id, never a name or an address) keeps resolving to "an erased
// person". Everything that holds the person's name, address or identity is
// deleted or rewritten:
//
//	people               name, address and last sign-in cleared; identity replaced
//	accounts             deleted (address and password hash)
//	auth_links           deleted (the addresses links were sent to)
//	auth_sessions        deleted
//	auth_challenges      deleted (sign-ins that wait for a code)
//	account_apps         deleted (the secret of the app that gives codes)
//	account_app_setups   deleted
//	account_recovery_codes  deleted
//	mail_outbox          mails to any of the person's addresses, and about them, deleted
//	org_invitations      address replaced, open ones revoked
//	users (per project)  name, address and identity replaced, roles deleted
//	invitations (same)   address replaced, open ones revoked
//	getting_started_dismissed  deleted (which guides the person put away)
//
// org_members and project_members rows are already gone when this runs.

// erasedAddressSQL is what an invitation's address becomes: unique per row,
// lower case, and in a domain that can never receive mail.
const erasedAddressSQL = `'erased-' || id::text || '@erased.invalid'`

// eraseIfAlone erases a person's personal data when they belong to no
// organisation any more. found is false when there was nothing to erase.
func (t *txn) eraseIfAlone(person uuid.UUID) (bool, error) {
	if err := t.scope("app.person_id", person.String()); err != nil {
		return false, err
	}
	// The person is locked before their memberships are counted, so an
	// invitation accepted at this moment is either counted or refused.
	var issuer, sub, status string
	var email *string
	err := t.QueryRow(t.ctx, `select issuer, sub, email, status from resonans_app.people where id = $1 for update`, person).
		Scan(&issuer, &sub, &email, &status)
	if errors.Is(err, pgx.ErrNoRows) || status == "erased" {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("orgs: read person: %w", err)
	}
	var any bool
	if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_members where person_id = $1)`, person).Scan(&any); err != nil {
		return false, fmt.Errorf("orgs: remaining memberships: %w", err)
	}
	if any {
		return false, nil
	}
	addrs, err := t.eraseAccount(person)
	if err != nil {
		return false, err
	}
	if email != nil && *email != "" {
		addrs = append(addrs, strings.ToLower(*email))
	}
	slices.Sort(addrs)
	addrs = slices.Compact(addrs)
	if err := t.eraseMail(person, addrs); err != nil {
		return false, err
	}
	if err := t.eraseOrgInvitations(person, addrs); err != nil {
		return false, err
	}
	if err := t.eraseInProjects(person, issuer, sub, addrs); err != nil {
		return false, err
	}
	if err := t.scope("app.person_id", person.String()); err != nil {
		return false, err
	}
	tag, err := t.Exec(t.ctx, `update resonans_app.people set issuer = 'erased', sub = 'erased:' || id::text,
		display_name = '', email = null, language = null, status = 'erased', erased_at = now(), last_login_at = null
		where id = $1 and status <> 'erased'`, person)
	if err != nil {
		return false, fmt.Errorf("orgs: erase: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// eraseAccount deletes the person's own account, the links mailed to them, their
// sessions and their second sign-in step, and returns every address those rows held.
func (t *txn) eraseAccount(person uuid.UUID) ([]string, error) {
	if err := t.scope("app.auth", "on"); err != nil {
		return nil, err
	}
	addrs, err := t.texts(`select lower(email) from resonans_app.accounts where person_id = $1
		union select lower(email) from resonans_app.auth_links where person_id = $1`, person)
	if err != nil {
		return nil, fmt.Errorf("orgs: account addresses: %w", err)
	}
	for _, table := range []string{
		"auth_links", "auth_sessions", "auth_challenges", "account_apps", "account_app_setups", "account_recovery_codes", "accounts",
	} {
		if _, err := t.Exec(t.ctx, `delete from resonans_app.`+table+` where person_id = $1`, person); err != nil {
			return nil, fmt.Errorf("orgs: erase %s: %w", table, err)
		}
	}
	return addrs, nil
}

// eraseMail deletes every queued or sent mail to one of addrs or about the
// person: the outbox holds the address, the subject and, until it is sent, the
// body.
func (t *txn) eraseMail(person uuid.UUID, addrs []string) error {
	if err := t.scope("app.auth", "on"); err != nil {
		return err
	}
	if _, err := t.Exec(t.ctx, `delete from resonans_app.mail_outbox where lower(to_addr) = any($1) or about = $2`, addrs, person); err != nil {
		return fmt.Errorf("orgs: erase mail: %w", err)
	}
	return nil
}

// eraseOrgInvitations rewrites the address of every organisation invitation
// sent to one of addrs or accepted by the person, and revokes the open ones.
// Every organisation is visited, deleted ones included: an invitation the
// person accepted may be in one they have long left.
func (t *txn) eraseOrgInvitations(person uuid.UUID, addrs []string) error {
	orgs, err := t.operatorIDs(`select id from resonans_app.organisations order by id`)
	if err != nil {
		return err
	}
	for _, o := range orgs {
		if err := t.scope("app.org_id", o.String()); err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.org_invitations set email = `+erasedAddressSQL+`,
			revoked_at = case when accepted_at is null and revoked_at is null and declined_at is null and closed_at is null
			                  then now() else revoked_at end
			where org_id = $1 and (email = any($2) or accepted_by = $3)`, o, addrs, person); err != nil {
			return fmt.Errorf("orgs: erase invitations: %w", err)
		}
	}
	return nil
}

// eraseInProjects erases the person from the per-project user and invitation
// tables of earlier releases, which are kept read-only: the user rows that
// became this person, or carry their identity or an address of theirs, and the
// invitations sent to their addresses or accepted by them. What a project keeps
// about their own menu bar goes too.
func (t *txn) eraseInProjects(person uuid.UUID, issuer, sub string, addrs []string) error {
	projects, err := t.operatorIDs(`select id from resonans_app.projects order by id`)
	if err != nil {
		return err
	}
	for _, p := range projects {
		if err := t.scope("app.tenant_id", p.String()); err != nil {
			return err
		}
		ids, err := t.idsWhere(`update resonans_app.users u
			set issuer = 'erased', sub = 'erased:' || u.id::text, display_name = '', email = null,
			    status = 'disabled', last_login_at = null, deleted_at = coalesce(u.deleted_at, now())
			where u.tenant_id = $1 and (
			      u.id in (select l.legacy_user_id from resonans_app.person_legacy_users l where l.tenant_id = $1 and l.person_id = $2)
			   or (u.issuer = $3 and u.sub = $4)
			   or lower(u.email) = any($5))
			returning u.id`, p, person, issuer, sub, addrs)
		if err != nil {
			return fmt.Errorf("orgs: erase project users: %w", err)
		}
		if _, err := t.Exec(t.ctx, `delete from resonans_app.user_roles where tenant_id = $1 and user_id = any($2)`, p, ids); err != nil {
			return fmt.Errorf("orgs: erase project roles: %w", err)
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.invitations set email = `+erasedAddressSQL+`,
			revoked_at = case when accepted_at is null and revoked_at is null then now() else revoked_at end
			where tenant_id = $1 and (email = any($2) or accepted_by = $3 or accepted_by = any($4))`,
			p, addrs, person, ids); err != nil {
			return fmt.Errorf("orgs: erase project invitations: %w", err)
		}
		if _, err := t.Exec(t.ctx, `delete from resonans_app.getting_started_dismissed where tenant_id = $1 and person_id = $2`, p, person); err != nil {
			return fmt.Errorf("orgs: erase put away guides: %w", err)
		}
	}
	return nil
}

// operatorIDs reads ids under the operator scope, which may list every
// organisation and project by id.
func (t *txn) operatorIDs(q string) ([]uuid.UUID, error) {
	if err := t.scope("app.operator", "on"); err != nil {
		return nil, err
	}
	return t.idsWhere(q)
}

// texts reads one text column.
func (t *txn) texts(q string, args ...any) ([]string, error) {
	rows, err := t.Query(t.ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
