package accounts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// App is the app that gives a person codes.
type App struct {
	// Secret is sealed; only the service opens it.
	Secret []byte
	Since  time.Time
	// CodesLeft is how many of the recovery codes are unused.
	CodesLeft int
}

// AppSetup is an app being set up, or about to replace another. Only the
// session that began it can finish it.
type AppSetup struct {
	Person  uuid.UUID
	Session []byte
	Secret  []byte
	Expires time.Time
}

// Challenge is a sign-in that still needs its code, by the hash of its token.
type Challenge struct {
	Hash    []byte
	Person  uuid.UUID
	Method  string
	Expires time.Time
}

// Proof is a code that was right when it was checked. The store spends it in
// the transaction of what it is for, so one code never does two things: either
// Recovery is the hash of a recovery code, or Step is the step of a code from
// the app with Secret.
type Proof struct {
	Person   uuid.UUID
	Recovery []byte
	Secret   []byte
	Step     int64
}

// The store's refusals about the second step.
var (
	errNoApp       = errors.New("accounts: no app")
	errHasApp      = errors.New("accounts: has an app")
	errNoSetup     = errors.New("accounts: no app being set up")
	errNoChallenge = errors.New("accounts: no such sign-in")
	errCodeSpent   = errors.New("accounts: code already used")
)

// stepStore keeps the second sign-in step: the app, its recovery codes and the
// sign-ins that wait for a code. Each method is one transaction, and each that
// takes a Proof spends it there: errCodeSpent, and nothing changed, when that
// code was used meanwhile. A spent proof clears the account's RecoveredAt.
type stepStore interface {
	// App is the person's app; errNoApp when there is none.
	App(ctx context.Context, person uuid.UUID) (App, error)
	// OldestApp is the app set up first, and whose; errNoApp when nobody has one.
	OldestApp(ctx context.Context) (uuid.UUID, App, error)
	// StartAppSetup stores s in place of an earlier one. Without a proof it is
	// errHasApp when the person has an app.
	StartAppSetup(ctx context.Context, s AppSetup, p *Proof, now time.Time) error
	// AppSetup is what session began; errNoSetup when there is none or it expired.
	AppSetup(ctx context.Context, person uuid.UUID, session []byte, now time.Time) (AppSetup, error)
	// FinishAppSetup makes s the person's app, with step as its last used one
	// and codes as the only recovery codes. It ends every other session and
	// half-finished sign-in, and marks the session of s as one with the step.
	// errNoSetup when s is no longer there.
	FinishAppSetup(ctx context.Context, s AppSetup, step int64, codes [][]byte, now time.Time) error
	// RemoveApp removes the app and the recovery codes, and ends every session
	// but keep and every half-finished sign-in. Without a proof, the
	// operator's way, it says with errNoApp that there was none.
	RemoveApp(ctx context.Context, person uuid.UUID, p *Proof, keep []byte, now time.Time) error
	// SetRecoveryCodes replaces every recovery code with codes.
	SetRecoveryCodes(ctx context.Context, p Proof, codes [][]byte, now time.Time) error
	// ConfirmStep marks a live session as one with the step; errNoSession when
	// there is none.
	ConfirmStep(ctx context.Context, session []byte, p Proof, now time.Time) error
	// StartChallenge stores a half-finished sign-in and drops the person's
	// expired ones.
	StartChallenge(ctx context.Context, c Challenge, now time.Time) error
	// ChallengeAccount is the open half-finished sign-in with hash and its
	// account; errNoChallenge when it is unknown, finished or expired.
	ChallengeAccount(ctx context.Context, hash []byte, now time.Time) (Challenge, Account, error)
	// FinishChallenge ends the half-finished sign-in with hash and starts ss.
	// errNoChallenge when it was finished or ended meanwhile.
	FinishChallenge(ctx context.Context, hash []byte, p Proof, ss Session, now time.Time) error
}
