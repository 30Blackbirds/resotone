package accounts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// change runs one statement in tx and returns none when it touched no row.
func change(ctx context.Context, tx pgx.Tx, none error, what, sql string, args ...any) error {
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("accounts: %s: %w", what, err)
	}
	if tag.RowsAffected() == 0 {
		return none
	}
	return nil
}

// begin locks the person's account row for the rest of tx, so two requests that
// change one person's second step happen one after the other, and spends p when
// there is one.
func begin(ctx context.Context, tx pgx.Tx, person uuid.UUID, p *Proof, now time.Time) error {
	lock := `select 1 from resonans_app.accounts where person_id = $1 for update`
	if p != nil {
		lock = `update resonans_app.accounts set recovered_at = null where person_id = $1`
	}
	if err := change(ctx, tx, errNoAccount, "lock account", lock, person); err != nil || p == nil {
		return err
	}
	return spend(ctx, tx, *p, now)
}

// spend uses up a proof in tx. The conditions are on the row it updates, so of
// two requests with one code the second waits for the first and finds it used.
func spend(ctx context.Context, tx pgx.Tx, p Proof, now time.Time) error {
	if p.Recovery != nil {
		return change(ctx, tx, errCodeSpent, "use recovery code", `update resonans_app.account_recovery_codes set used_at = $3
			where person_id = $1 and code_hash = $2 and used_at is null`, p.Person, p.Recovery, now)
	}
	return change(ctx, tx, errCodeSpent, "use code", `update resonans_app.account_apps set last_step = $3
		where person_id = $1 and secret = $2 and last_step < $3`, p.Person, p.Secret, p.Step)
}

func endChallenges(ctx context.Context, tx pgx.Tx, person uuid.UUID) error {
	return change(ctx, tx, nil, "end half-finished sign-ins", `delete from resonans_app.auth_challenges where person_id = $1`, person)
}

func setRecoveryCodes(ctx context.Context, tx pgx.Tx, person uuid.UUID, codes [][]byte) error {
	if err := change(ctx, tx, nil, "drop recovery codes", `delete from resonans_app.account_recovery_codes where person_id = $1`, person); err != nil {
		return err
	}
	return change(ctx, tx, nil, "store recovery codes", `insert into resonans_app.account_recovery_codes (person_id, code_hash)
		select $1, unnest($2::bytea[])`, person, codes)
}

// App finds the person's app.
func (s *PostgresStore) App(ctx context.Context, person uuid.UUID) (App, error) {
	var a App
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select secret, created_at,
			(select count(*) from resonans_app.account_recovery_codes c where c.person_id = a.person_id and c.used_at is null)
			from resonans_app.account_apps a where person_id = $1`, person).Scan(&a.Secret, &a.Since, &a.CodesLeft)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errNoApp
	}
	if err != nil {
		return a, fmt.Errorf("accounts: read app: %w", err)
	}
	return a, nil
}

// OldestApp finds the app that was set up first.
func (s *PostgresStore) OldestApp(ctx context.Context) (uuid.UUID, App, error) {
	var (
		person uuid.UUID
		a      App
	)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select person_id, secret, created_at from resonans_app.account_apps
			order by created_at, person_id limit 1`).Scan(&person, &a.Secret, &a.Since)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return person, a, errNoApp
	}
	if err != nil {
		return person, a, fmt.Errorf("accounts: read apps: %w", err)
	}
	return person, a, nil
}

// StartAppSetup stores an app being set up.
func (s *PostgresStore) StartAppSetup(ctx context.Context, set AppSetup, p *Proof, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, set.Person, p, now); err != nil {
			return err
		}
		return change(ctx, tx, errHasApp, "start app setup", `insert into resonans_app.account_app_setups (person_id, session_hash, secret, expires_at)
			select $1, $2, $3, $4 where $5 or not exists (select 1 from resonans_app.account_apps where person_id = $1)
			on conflict (person_id) do update set session_hash = excluded.session_hash, secret = excluded.secret, expires_at = excluded.expires_at`,
			set.Person, set.Session, set.Secret, set.Expires, p != nil)
	})
}

// AppSetup finds what a session began.
func (s *PostgresStore) AppSetup(ctx context.Context, person uuid.UUID, session []byte, now time.Time) (AppSetup, error) {
	set := AppSetup{Person: person, Session: session}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select secret, expires_at from resonans_app.account_app_setups
			where person_id = $1 and session_hash = $2 and expires_at > $3`, person, session, now).Scan(&set.Secret, &set.Expires)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return set, errNoSetup
	}
	if err != nil {
		return set, fmt.Errorf("accounts: read app setup: %w", err)
	}
	return set, nil
}

// FinishAppSetup makes the app the person's.
func (s *PostgresStore) FinishAppSetup(ctx context.Context, set AppSetup, step int64, codes [][]byte, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, set.Person, nil, now); err != nil {
			return err
		}
		if err := change(ctx, tx, errNoSetup, "finish app setup", `delete from resonans_app.account_app_setups
			where person_id = $1 and session_hash = $2 and secret = $3`, set.Person, set.Session, set.Secret); err != nil {
			return err
		}
		if err := change(ctx, tx, nil, "store app", `insert into resonans_app.account_apps (person_id, secret, last_step, created_at)
			values ($1, $2, $3, $4)
			on conflict (person_id) do update set secret = excluded.secret, last_step = excluded.last_step, created_at = excluded.created_at`,
			set.Person, set.Secret, step, now); err != nil {
			return err
		}
		if err := setRecoveryCodes(ctx, tx, set.Person, codes); err != nil {
			return err
		}
		if err := endOthers(ctx, tx, set.Person, set.Session, now); err != nil {
			return err
		}
		return markStep(ctx, tx, set.Session, now)
	})
}

// endOthers ends every session but keep, and every half-finished sign-in.
func endOthers(ctx context.Context, tx pgx.Tx, person uuid.UUID, keep []byte, now time.Time) error {
	if err := endSessions(ctx, tx, person, keep, now); err != nil {
		return err
	}
	return endChallenges(ctx, tx, person)
}

func markStep(ctx context.Context, tx pgx.Tx, session []byte, now time.Time) error {
	return change(ctx, tx, errNoSession, "mark session", `update resonans_app.auth_sessions set second_step_at = $2
		where token_hash = $1 and ended_at is null and expires_at > $2`, session, now)
}

// RemoveApp removes the app and its recovery codes.
func (s *PostgresStore) RemoveApp(ctx context.Context, person uuid.UUID, p *Proof, keep []byte, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, person, p, now); err != nil {
			return err
		}
		if err := change(ctx, tx, errNoApp, "remove app", `delete from resonans_app.account_apps where person_id = $1`, person); err != nil {
			return err
		}
		if err := change(ctx, tx, nil, "drop app setup", `delete from resonans_app.account_app_setups where person_id = $1`, person); err != nil {
			return err
		}
		if err := setRecoveryCodes(ctx, tx, person, nil); err != nil {
			return err
		}
		return endOthers(ctx, tx, person, keep, now)
	})
}

// SetRecoveryCodes replaces the recovery codes.
func (s *PostgresStore) SetRecoveryCodes(ctx context.Context, p Proof, codes [][]byte, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, p.Person, &p, now); err != nil {
			return err
		}
		return setRecoveryCodes(ctx, tx, p.Person, codes)
	})
}

// ConfirmStep marks a session.
func (s *PostgresStore) ConfirmStep(ctx context.Context, session []byte, p Proof, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, p.Person, &p, now); err != nil {
			return err
		}
		return markStep(ctx, tx, session, now)
	})
}

// StartChallenge stores a half-finished sign-in.
func (s *PostgresStore) StartChallenge(ctx context.Context, c Challenge, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := change(ctx, tx, nil, "drop expired sign-ins", `delete from resonans_app.auth_challenges
			where person_id = $1 and expires_at <= $2`, c.Person, now); err != nil {
			return err
		}
		return change(ctx, tx, nil, "start half-finished sign-in", `insert into resonans_app.auth_challenges (token_hash, person_id, method, expires_at)
			values ($1, $2, $3, $4)`, c.Hash, c.Person, c.Method, c.Expires)
	})
}

// ChallengeAccount finds an open half-finished sign-in and its account.
func (s *PostgresStore) ChallengeAccount(ctx context.Context, hash []byte, now time.Time) (Challenge, Account, error) {
	c := Challenge{Hash: hash}
	var a Account
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select person_id, method, expires_at from resonans_app.auth_challenges
			where token_hash = $1 and expires_at > $2`, hash, now).Scan(&c.Person, &c.Method, &c.Expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoChallenge
		}
		if err != nil {
			return fmt.Errorf("accounts: read half-finished sign-in: %w", err)
		}
		a, err = scanAccount(tx.QueryRow(ctx, `select `+accountCols+accountFrom+` where a.person_id = $1`, c.Person))
		return err
	})
	return c, a, err
}

// FinishChallenge turns a half-finished sign-in into a session.
func (s *PostgresStore) FinishChallenge(ctx context.Context, hash []byte, p Proof, ss Session, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, p.Person, &p, now); err != nil {
			return err
		}
		if err := change(ctx, tx, errNoChallenge, "finish sign-in", `delete from resonans_app.auth_challenges
			where token_hash = $1 and person_id = $2 and expires_at > $3`, hash, p.Person, now); err != nil {
			return err
		}
		return startSession(ctx, tx, ss, now)
	})
}
