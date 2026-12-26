package orgs

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/settings"
)

// SetLanguage stores the interface language the person chose; "" clears it.
// Which languages there are is Studio's to say: it holds their texts, and it
// falls back to the installation's for one it does not have.
func (s *Store) SetLanguage(ctx context.Context, person uuid.UUID, language string) error {
	if language != "" && !settings.ValidLocale(language) {
		return invalid("language must be a language tag like da or en")
	}
	return s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.person_id", person.String()); err != nil {
			return err
		}
		tag, err := t.Exec(t.ctx, `update resonans_app.people set language = nullif($2, '') where id = $1 and status = 'active'`,
			person, language)
		if err != nil {
			return fmt.Errorf("orgs: set language: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// DisabledEverywhere reports whether the person is a member of at least one
// organisation and disabled in every one of them, deleted organisations aside.
// Somebody who belongs to nothing yet is not disabled, nor is somebody with an
// open invitation to email, their verified address: one organisation does not
// keep a person out of another that asked for them.
func (s *Store) DisabledEverywhere(ctx context.Context, person uuid.UUID, email string) (bool, error) {
	var disabled bool
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.person_id", person.String()); err != nil {
			return err
		}
		if err := t.QueryRow(t.ctx, `select coalesce(bool_and(m.status = 'disabled'), false)
			from resonans_app.org_members m join resonans_app.organisations o on o.id = m.org_id
			where m.person_id = $1 and o.deleted_at is null`, person).Scan(&disabled); err != nil {
			return fmt.Errorf("orgs: read standing: %w", err)
		}
		if !disabled {
			return nil
		}
		invited, _, err := t.openInvitationsFor(email)
		disabled = len(invited) == 0
		return err
	})
	return disabled, err
}
