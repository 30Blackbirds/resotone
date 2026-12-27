package accounts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/rls"
)

// PostgresStore is the Store and the Limiter on the accounts tables, under
// the app.auth row security scope.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore returns the store on pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

func (s *PostgresStore) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.auth", "on"); err != nil {
			return err
		}
		return fn(tx)
	})
}

const accountCols = `a.person_id, a.email, p.display_name, a.password_hash, a.confirmed_at, p.status = 'erased',
	coalesce(p.language, ''), a.recovered_at, exists (select 1 from resonans_app.account_apps x where x.person_id = a.person_id)`

const accountFrom = ` from resonans_app.accounts a join resonans_app.people p on p.id = a.person_id`

func scanAccount(row pgx.Row) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.Email, &a.Name, &a.PasswordHash, &a.ConfirmedAt, &a.Erased,
		&a.Language, &a.RecoveredAt, &a.HasApp)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errNoAccount
	}
	if err != nil {
		return a, fmt.Errorf("accounts: read account: %w", err)
	}
	return a, nil
}

func (s *PostgresStore) account(ctx context.Context, where string, arg any) (Account, error) {
	var a Account
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		a, err = scanAccount(tx.QueryRow(ctx, `select `+accountCols+accountFrom+` where `+where, arg))
		return err
	})
	return a, err
}

// AccountByEmail finds the account with this (lower case) address.
func (s *PostgresStore) AccountByEmail(ctx context.Context, email string) (Account, error) {
	return s.account(ctx, `a.email = $1`, email)
}

// AccountByID finds the account of a person.
func (s *PostgresStore) AccountByID(ctx context.Context, id uuid.UUID) (Account, error) {
	return s.account(ctx, `a.person_id = $1`, id)
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// CreateAccount stores the person and the account.
func (s *PostgresStore) CreateAccount(ctx context.Context, a Account, now time.Time) error {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into resonans_app.people (id, issuer, sub, display_name, email, created_at)
			values ($1, $2, $3, $4, $5, $6)`, a.ID, Issuer, a.ID.String(), a.Name, a.Email, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into resonans_app.accounts (person_id, email, password_hash, confirmed_at, created_at, updated_at)
			values ($1, $2, $3, $4, $5, $5)`, a.ID, a.Email, a.PasswordHash, a.ConfirmedAt, now)
		return err
	})
	if isUnique(err) {
		return errEmailTaken
	}
	if err != nil {
		return fmt.Errorf("accounts: create: %w", err)
	}
	return nil
}

// IssueLink stores a link and ends the person's earlier ones of its purpose.
func (s *PostgresStore) IssueLink(ctx context.Context, l Link, now time.Time) error {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update resonans_app.auth_links set used_at = $3
			where person_id = $1 and purpose = $2 and used_at is null`, l.Person, string(l.Purpose), now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into resonans_app.auth_links (person_id, purpose, token_hash, email, created_at, expires_at)
			values ($1, $2, $3, $4, $5, $6)`, l.Person, string(l.Purpose), l.Hash, l.Email, now, l.Expires)
		return err
	})
	if err != nil {
		return fmt.Errorf("accounts: issue link: %w", err)
	}
	return nil
}

// UseLink spends a link.
func (s *PostgresStore) UseLink(ctx context.Context, hash []byte, purposes []Purpose, now time.Time) (Link, error) {
	var l Link
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		l, err = useLink(ctx, tx, hash, purposes, now)
		return err
	})
	return l, err
}

// LinkEmail reads where a link was sent, without spending it.
func (s *PostgresStore) LinkEmail(ctx context.Context, hash []byte, purpose Purpose) (string, error) {
	var email string
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select email from resonans_app.auth_links where token_hash = $1 and purpose = $2`,
			hash, string(purpose)).Scan(&email)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNoLink
	}
	if err != nil {
		return "", fmt.Errorf("accounts: read link: %w", err)
	}
	return email, nil
}

// PendingEmail reads the address of the person's open address change.
func (s *PostgresStore) PendingEmail(ctx context.Context, person uuid.UUID, now time.Time) (string, error) {
	var email string
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select email from resonans_app.auth_links
			where person_id = $1 and purpose = $2 and used_at is null and expires_at > $3
			order by created_at desc limit 1`, person, string(PurposeEmailChange), now).Scan(&email)
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("accounts: pending address: %w", err)
	}
	return email, nil
}

// useLink spends a link in tx.
func useLink(ctx context.Context, tx pgx.Tx, hash []byte, purposes []Purpose, now time.Time) (Link, error) {
	l := Link{Hash: hash}
	var (
		purpose string
		used    *time.Time
	)
	err := tx.QueryRow(ctx, `select person_id, purpose, email, expires_at, used_at from resonans_app.auth_links
		where token_hash = $1 and purpose = any($2) for update`, hash, purposeNames(purposes)).
		Scan(&l.Person, &purpose, &l.Email, &l.Expires, &used)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, errNoLink
	}
	if err != nil {
		return l, fmt.Errorf("accounts: read link: %w", err)
	}
	l.Purpose = Purpose(purpose)
	if used != nil || !now.Before(l.Expires) {
		return l, errLinkUsed
	}
	if _, err := tx.Exec(ctx, `update resonans_app.auth_links set used_at = $2 where token_hash = $1`, hash, now); err != nil {
		return l, fmt.Errorf("accounts: use link: %w", err)
	}
	return l, nil
}

func purposeNames(purposes []Purpose) []string {
	ps := make([]string, len(purposes))
	for i, p := range purposes {
		ps[i] = string(p)
	}
	return ps
}

// endLinks ends every half-finished sign-in of a person and every unused link
// but the one with hash keep: a new password or address makes each one from
// before it useless.
func endLinks(ctx context.Context, tx pgx.Tx, person uuid.UUID, keep []byte, now time.Time) error {
	if keep == nil {
		keep = []byte{}
	}
	_, err := tx.Exec(ctx, `update resonans_app.auth_links set used_at = $2
		where person_id = $1 and token_hash <> $3 and used_at is null`, person, now, keep)
	if err != nil {
		return fmt.Errorf("accounts: end links: %w", err)
	}
	return endChallenges(ctx, tx, person)
}

// endSessions ends every session of a person but the one with hash keep.
func endSessions(ctx context.Context, tx pgx.Tx, person uuid.UUID, keep []byte, now time.Time) error {
	if keep == nil {
		keep = []byte{}
	}
	if _, err := tx.Exec(ctx, `update resonans_app.auth_sessions set ended_at = $3
		where person_id = $1 and token_hash <> $2 and ended_at is null`, person, keep, now); err != nil {
		return fmt.Errorf("accounts: end sessions: %w", err)
	}
	return nil
}

// setPassword replaces the password in tx and ends what a new password ends.
func setPassword(ctx context.Context, tx pgx.Tx, c PasswordChange, now time.Time) error {
	if _, err := tx.Exec(ctx, `update resonans_app.accounts set password_hash = $2, updated_at = $3
		where person_id = $1`, c.Person, c.Hash, now); err != nil {
		return fmt.Errorf("accounts: set password: %w", err)
	}
	if err := endLinks(ctx, tx, c.Person, c.KeepLink, now); err != nil {
		return err
	}
	if !c.EndSessions {
		return nil
	}
	return endSessions(ctx, tx, c.Person, c.Keep, now)
}

// SetPasswordByLink spends a reset or confirmation link and sets the
// password, in one transaction.
func (s *PostgresStore) SetPasswordByLink(ctx context.Context, hash []byte, purpose Purpose, password func() string, now time.Time) (Link, error) {
	var l Link
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		if l, err = useLink(ctx, tx, hash, []Purpose{purpose}, now); err != nil {
			return err
		}
		a, err := scanAccount(tx.QueryRow(ctx, `select `+accountCols+accountFrom+` where a.person_id = $1`, l.Person))
		if errors.Is(err, errNoAccount) || (err == nil && (a.Erased || a.Email != l.Email)) {
			return errLinkUsed
		}
		if err != nil {
			return err
		}
		if err := setPassword(ctx, tx, PasswordChange{Person: l.Person, Hash: password(), EndSessions: true}, now); err != nil {
			return err
		}
		set := `recovered_at = $2`
		if purpose == PurposeConfirm {
			set = `confirmed_at = coalesce(confirmed_at, $2), updated_at = $2`
		}
		if _, err := tx.Exec(ctx, `update resonans_app.accounts set `+set+` where person_id = $1`, l.Person, now); err != nil {
			return fmt.Errorf("accounts: %s: %w", purpose, err)
		}
		return nil
	})
	return l, err
}

func (s *PostgresStore) exec(ctx context.Context, what, sql string, args ...any) error {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
	if err != nil {
		return fmt.Errorf("accounts: %s: %w", what, err)
	}
	return nil
}

// SetPassword replaces the password and ends what a new password ends.
func (s *PostgresStore) SetPassword(ctx context.Context, c PasswordChange, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error { return setPassword(ctx, tx, c, now) })
}

// SetName changes the person's name.
func (s *PostgresStore) SetName(ctx context.Context, person uuid.UUID, name string, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update resonans_app.people set display_name = $2 where id = $1`, person, name); err != nil {
			return fmt.Errorf("accounts: set name: %w", err)
		}
		if _, err := tx.Exec(ctx, `update resonans_app.accounts set updated_at = $2 where person_id = $1`, person, now); err != nil {
			return fmt.Errorf("accounts: set name: %w", err)
		}
		return nil
	})
}

// SetEmail changes the account's and the person's address.
func (s *PostgresStore) SetEmail(ctx context.Context, person uuid.UUID, email string, now time.Time) error {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update resonans_app.accounts set email = $2, confirmed_at = coalesce(confirmed_at, $3),
			recovered_at = $3, updated_at = $3 where person_id = $1`, person, email, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update resonans_app.people set email = $2 where id = $1`, person, email); err != nil {
			return err
		}
		return endLinks(ctx, tx, person, nil, now)
	})
	if isUnique(err) {
		return errEmailTaken
	}
	if err != nil {
		return fmt.Errorf("accounts: set email: %w", err)
	}
	return nil
}

// StartSession stores a session of a person without an app. The account row is
// locked first, so an app set up meanwhile is seen, or sees this session.
func (s *PostgresStore) StartSession(ctx context.Context, ss Session, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := begin(ctx, tx, ss.Person, nil, now); err != nil {
			return err
		}
		var has bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from resonans_app.account_apps where person_id = $1)`, ss.Person).Scan(&has); err != nil {
			return fmt.Errorf("accounts: read app: %w", err)
		}
		if has {
			return errHasApp
		}
		return startSession(ctx, tx, ss, now)
	})
}

func startSession(ctx context.Context, tx pgx.Tx, ss Session, now time.Time) error {
	if _, err := tx.Exec(ctx, `insert into resonans_app.auth_sessions (person_id, token_hash, method, created_at, expires_at, second_step_at)
		values ($1, $2, $3, $4, $5, $6)`, ss.Person, ss.Hash, ss.Method, now, ss.Expires, ss.StepAt); err != nil {
		return fmt.Errorf("accounts: start session: %w", err)
	}
	return nil
}

// SessionAccount finds a live session and its account.
func (s *PostgresStore) SessionAccount(ctx context.Context, hash []byte, now time.Time) (Session, Account, error) {
	ss := Session{Hash: hash}
	var a Account
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select s.person_id, s.method, s.expires_at, s.second_step_at from resonans_app.auth_sessions s
			where s.token_hash = $1 and s.ended_at is null and s.expires_at > $2`, hash, now).
			Scan(&ss.Person, &ss.Method, &ss.Expires, &ss.StepAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSession
		}
		if err != nil {
			return fmt.Errorf("accounts: read session: %w", err)
		}
		a, err = scanAccount(tx.QueryRow(ctx, `select `+accountCols+accountFrom+` where a.person_id = $1`, ss.Person))
		if errors.Is(err, errNoAccount) {
			return errNoSession
		}
		return err
	})
	return ss, a, err
}

// EndSession ends one session.
func (s *PostgresStore) EndSession(ctx context.Context, hash []byte, now time.Time) error {
	return s.exec(ctx, "end session", `update resonans_app.auth_sessions set ended_at = $2
		where token_hash = $1 and ended_at is null`, hash, now)
}

// Take counts one event against key.
func (s *PostgresStore) Take(ctx context.Context, key []byte, r ratelimit.Rule, now time.Time) (time.Duration, error) {
	var (
		count int
		start time.Time
	)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `insert into resonans_app.auth_throttle as t (key, window_start, count) values ($1, $2, 1)
			on conflict (key) do update set
			  window_start = case when t.window_start + $3 <= $2 then $2 else t.window_start end,
			  count        = case when t.window_start + $3 <= $2 then 1 else t.count + 1 end
			returning count, window_start`, key, now, r.Window).Scan(&count, &start)
	})
	if err != nil {
		return 0, fmt.Errorf("accounts: throttle: %w", err)
	}
	return r.Wait(count, start.Add(r.Window), now), nil
}

// Give takes one event back from key's current window.
func (s *PostgresStore) Give(ctx context.Context, key []byte, r ratelimit.Rule, now time.Time) error {
	return s.exec(ctx, "throttle", `update resonans_app.auth_throttle set count = count - 1
		where key = $1 and count > 0 and window_start + $3 > $2`, key, now, r.Window)
}
