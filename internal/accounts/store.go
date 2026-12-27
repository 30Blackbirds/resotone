package accounts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Issuer is the identity issuer of every account.
const Issuer = "resotone"

// Purpose is what a mailed link does.
type Purpose string

const (
	PurposeConfirm     Purpose = "confirm"
	PurposeSignIn      Purpose = "sign_in"
	PurposeReset       Purpose = "reset"
	PurposeEmailChange Purpose = "email_change"
)

// Lifetime is how long a link of each purpose works (US-R002, US-R005, C-9).
func (p Purpose) Lifetime() time.Duration {
	switch p {
	case PurposeSignIn:
		return 15 * time.Minute
	case PurposeReset:
		return time.Hour
	default:
		return 24 * time.Hour
	}
}

// SessionLifetime is how long a session lasts; Studio's cookie lasts as long.
const SessionLifetime = 8 * time.Hour

// Account is one account and its person.
type Account struct {
	ID           uuid.UUID
	Email        string
	Name         string
	PasswordHash string
	ConfirmedAt  *time.Time
	// Erased is a person whose data was erased: they never sign in again.
	Erased bool
	// Language is the interface language the person chose, or "".
	Language string
	// HasApp is whether an app gives this person codes (US-R016): every sign-in
	// then needs one.
	HasApp bool
	// RecoveredAt is when the password was last reset by mail, or the address
	// changed, with no code given since; nil when neither has happened.
	RecoveredAt *time.Time
}

// Link is one mailed link, by its hash.
type Link struct {
	Person  uuid.UUID
	Purpose Purpose
	Hash    []byte
	// Email is where it was sent; for an address change, the new address.
	Email   string
	Expires time.Time
}

// PasswordChange is a new password hash for a person.
type PasswordChange struct {
	Person uuid.UUID
	Hash   string
	// EndSessions ends every session of the person but Keep.
	EndSessions bool
	Keep        []byte
	// KeepLink is the hash of the one unused link that goes on working: an
	// address change asked for together with the password.
	KeepLink []byte
}

// Session is one signed-in session, by its hash.
type Session struct {
	Hash    []byte
	Person  uuid.UUID
	Method  string
	Expires time.Time
	// StepAt is when a code was given in this session; nil when none was.
	StepAt *time.Time
}

// The store's refusals; the service turns them into the API's.
var (
	errNoAccount  = errors.New("accounts: no such account")
	errEmailTaken = errors.New("accounts: address has an account")
	errNoLink     = errors.New("accounts: no such link")
	errLinkUsed   = errors.New("accounts: link expired or used")
	errNoSession  = errors.New("accounts: no such session")
)

// Store keeps accounts, links and sessions. Each method is one transaction.
type Store interface {
	AccountByEmail(ctx context.Context, email string) (Account, error)
	AccountByID(ctx context.Context, id uuid.UUID) (Account, error)
	// CreateAccount stores a new account and its person. errEmailTaken when
	// the address has one.
	CreateAccount(ctx context.Context, a Account, now time.Time) error
	// IssueLink stores l and ends every earlier unused link of the same
	// person and purpose, so only the newest one works.
	IssueLink(ctx context.Context, l Link, now time.Time) error
	// UseLink marks the link with hash used and returns it, if its purpose is
	// one of purposes: errNoLink when there is none, errLinkUsed when it was
	// used or expired.
	UseLink(ctx context.Context, hash []byte, purposes []Purpose, now time.Time) (Link, error)
	// LinkEmail is the address the link with hash was sent to, used, expired
	// or neither, and leaves the link as it is: errNoLink when there is none.
	LinkEmail(ctx context.Context, hash []byte, purpose Purpose) (string, error)
	// PendingEmail is the address the person's open address change goes to, or
	// "" when none is open.
	PendingEmail(ctx context.Context, person uuid.UUID, now time.Time) (string, error)
	// SetPasswordByLink spends a reset or confirmation link of purpose and,
	// in the same transaction, sets the password to what password returns,
	// ends every session and every other unused link of the person, for a
	// confirmation link confirms the address, and for a reset link notes the
	// time in RecoveredAt. errNoLink when there is no
	// such link; errLinkUsed when it was used or expired, or was sent to an
	// address the account no longer has, or the person was erased. password
	// runs only for a link that works.
	SetPasswordByLink(ctx context.Context, hash []byte, purpose Purpose, password func() string, now time.Time) (Link, error)
	// SetPassword replaces the password and ends every unused link of the
	// person but change.KeepLink, so none mailed before the change still works,
	// and every half-finished sign-in. With change.EndSessions it also ends
	// every session but change.Keep.
	SetPassword(ctx context.Context, change PasswordChange, now time.Time) error
	SetName(ctx context.Context, person uuid.UUID, name string, now time.Time) error
	// SetEmail changes the address, which is confirmed by the link that
	// asked for it, ends the person's unused links and half-finished sign-ins,
	// which came from the old address, and notes the time in RecoveredAt.
	// errEmailTaken when another account has it.
	SetEmail(ctx context.Context, person uuid.UUID, email string, now time.Time) error
	// StartSession stores a session of a person without an app. errHasApp when
	// they have one: only FinishChallenge starts theirs.
	StartSession(ctx context.Context, s Session, now time.Time) error
	// SessionAccount is the live session with hash and its account; errNoSession
	// when it is unknown, ended or expired.
	SessionAccount(ctx context.Context, hash []byte, now time.Time) (Session, Account, error)
	EndSession(ctx context.Context, hash []byte, now time.Time) error

	stepStore
}
