package accounts

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/secret"
)

// This file is the second sign-in step of Resotone's own accounts (US-R016): a
// code from an app, or a recovery code, on top of whatever proved who the
// person is.

const (
	// ChallengePrefix starts the token of a half-finished sign-in. The auth
	// middleware knows a session by its own prefix, so this is never one.
	ChallengePrefix = "rsc_"
	// ChallengeLifetime is how long a person has to give the code.
	ChallengeLifetime = 10 * time.Minute
	// AppSetupLifetime is how long a person has to set the app up.
	AppSetupLifetime = 30 * time.Minute
	// RecoveryWait is how long after a password reset by mail, or a change of
	// address, an app can only be set up with a code: whoever took the mailbox
	// must not get the step at once, and the owner has time to notice.
	RecoveryWait = 24 * time.Hour
)

// AppCodeKeyPurpose binds the sealed app secrets to what they are.
const AppCodeKeyPurpose = "resotone app code secrets v1"

// The refusals about the second step. All of them come after the password, the
// mailed link or a session, so none tells a stranger about an account.
var (
	// ErrNoAppCodes is an installation without RESONANS_APP_CODE_KEY.
	ErrNoAppCodes = refusal(http.StatusNotImplemented, "no_app_codes", "this installation has not turned on codes from an app")
	// ErrCode is a code that is wrong, too old or used.
	ErrCode = refusal(http.StatusForbidden, "code", "that code did not work")
	// ErrCodeUnreadable is an app whose stored secret does not open any more.
	ErrCodeUnreadable = refusal(http.StatusServiceUnavailable, "code_unreadable", "codes from your app cannot be checked; use a recovery code")
	// ErrChallengeExpired is a half-finished sign-in that is over.
	ErrChallengeExpired = refusal(http.StatusGone, "sign_in_expired", "this sign-in took too long; sign in again")
	// ErrSetupExpired is an app set-up that is over, or another session's.
	ErrSetupExpired = refusal(http.StatusGone, "app_setup_expired", "setting up the app took too long; start again")
	// ErrNoApp is a route about the person's app when they have none.
	ErrNoApp = refusal(http.StatusConflict, "no_app", "no app is set up")
)

// Entry is what a sign-in gives: a session, or what is needed to get one.
type Entry struct {
	*SignedIn
	SecondStep *PendingSignIn `json:"secondStep,omitempty"`
}

// PendingSignIn is a sign-in that needs a code. Its token opens nothing but
// the route that takes the code.
type PendingSignIn struct {
	Token   string    `json:"token"`
	Expires time.Time `json:"expiresAt"`
}

// enter lets a in, whichever way they proved who they are: with a session, or,
// when they have an app, with a sign-in that needs its code. Every way in goes
// through here. That proof comes first, so only the person learns that they
// are disabled, or have an app.
func (s *Service) enter(ctx context.Context, a Account, method string) (Entry, error) {
	if err := s.admit(ctx, a, method); err != nil {
		return Entry{}, err
	}
	now := s.clock.Now()
	ss, signed := newSession(a, method, now)
	err := s.store.StartSession(ctx, ss, now)
	if err == nil {
		s.log.InfoContext(ctx, "auth.signin.ok", "method", method)
		return Entry{SignedIn: &signed}, nil
	}
	if !errors.Is(err, errHasApp) {
		return Entry{}, err
	}
	raw, _ := secret.New()
	raw = ChallengePrefix + raw
	c := Challenge{Hash: HashToken(raw), Person: a.ID, Method: method, Expires: now.Add(ChallengeLifetime)}
	if err := s.store.StartChallenge(ctx, c, now); err != nil {
		return Entry{}, err
	}
	s.log.InfoContext(ctx, "auth.signin.code_needed", "method", method)
	return Entry{SecondStep: &PendingSignIn{Token: raw, Expires: c.Expires}}, nil
}

// FinishSignIn gives the session of a half-finished sign-in for its code.
func (s *Service) FinishSignIn(ctx context.Context, source, token, code string) (SignedIn, error) {
	if err := s.ready(); err != nil {
		return SignedIn{}, err
	}
	if err := s.gate(ctx, source); err != nil {
		return SignedIn{}, err
	}
	raw, ok := strings.CutPrefix(token, ChallengePrefix)
	if !ok || !wellFormed(raw) {
		return SignedIn{}, ErrChallengeExpired
	}
	hash := HashToken(token)
	c, a, err := s.store.ChallengeAccount(ctx, hash, s.clock.Now())
	if errors.Is(err, errNoChallenge) || (err == nil && (a.Erased || a.ConfirmedAt == nil)) {
		return SignedIn{}, ErrChallengeExpired
	}
	if err != nil {
		return SignedIn{}, err
	}
	if err := s.admit(ctx, a, c.Method); err != nil {
		return SignedIn{}, err
	}
	var signed SignedIn
	err = s.prove(ctx, a, code, func(p Proof, now time.Time) error {
		var ss Session
		ss, signed = newSession(a, c.Method, now)
		ss.StepAt = &now
		return s.store.FinishChallenge(ctx, hash, p, ss, now)
	})
	if errors.Is(err, errNoChallenge) {
		return SignedIn{}, ErrChallengeExpired
	}
	if err != nil {
		return SignedIn{}, err
	}
	s.log.InfoContext(ctx, "auth.signin.ok", "method", c.Method, "secondStep", true)
	return signed, nil
}

// prove checks code for a and lets use spend it, together with what it is for.
// The check counts before it runs, per person, and only a code that worked
// gives its count back: neither a new sign-in nor the password resets it.
func (s *Service) prove(ctx context.Context, a Account, code string, use func(Proof, time.Time) error) error {
	key, rule := ratelimit.Key("code", a.ID.String()), s.cfg.Limits.Account
	if err := s.take(ctx, key, rule); err != nil {
		return err
	}
	now := s.clock.Now()
	p, err := s.check(ctx, a, code, now)
	if err == nil {
		err = use(p, now)
	}
	if errors.Is(err, errCodeSpent) {
		s.log.InfoContext(ctx, "auth.code.failed", "person", a.ID)
		return ErrCode
	}
	if err != nil {
		return err
	}
	if p.Recovery != nil {
		s.log.InfoContext(ctx, "auth.recovery_code.used", "person", a.ID)
		s.tell(ctx, a, mailRecoveryUsed)
	}
	return s.limiter.Give(ctx, key, rule, now)
}

// check is the proof in code: errCodeSpent when it is wrong or too old. Whether
// it was used before, only the store can say, as it spends it.
func (s *Service) check(ctx context.Context, a Account, code string, now time.Time) (Proof, error) {
	p := Proof{Person: a.ID}
	digits, isApp := appCode(code)
	if !isApp {
		var ok bool
		if p.Recovery, ok = recoveryHash(a.ID, code); !ok {
			return p, errCodeSpent
		}
		return p, nil
	}
	app, err := s.store.App(ctx, a.ID)
	if errors.Is(err, errNoApp) {
		return p, errCodeSpent
	}
	if err != nil {
		return p, err
	}
	plain, err := s.unseal(ctx, a.ID, app.Secret)
	if err != nil {
		return p, err
	}
	step, ok, err := codeStep(plain, digits, now)
	if err != nil {
		return p, err
	}
	if !ok {
		return p, errCodeSpent
	}
	p.Secret, p.Step = app.Secret, step
	return p, nil
}

// unseal opens an app's secret. One that does not open was sealed with another
// key: the operator is told in the log, the person to use a recovery code.
func (s *Service) unseal(ctx context.Context, person uuid.UUID, sealed []byte) (string, error) {
	if s.sealer == nil {
		return "", ErrCodeUnreadable
	}
	plain, err := s.sealer.Open(person.String(), sealed)
	if err != nil {
		s.log.ErrorContext(ctx, "app_code_unreadable", "person", person,
			"detail", "RESONANS_APP_CODE_KEY is not the key this app was set up with")
		return "", ErrCodeUnreadable
	}
	return plain, nil
}

// --- my account ----------------------------------------------------------------

// AppState is what "My account" says about the person's app.
type AppState struct {
	// Available is whether this installation has codes from an app.
	Available bool       `json:"available"`
	SetUp     bool       `json:"setUp"`
	Since     *time.Time `json:"since,omitempty"`
	// RecoveryCodesLeft is how many recovery codes are unused.
	RecoveryCodesLeft int `json:"recoveryCodesLeft"`
	// WaitUntil is from when an app can be set up, after a password reset by
	// mail or a change of address; absent when there is nothing to wait for.
	WaitUntil *time.Time `json:"waitUntil,omitempty"`
}

func (s *Service) appState(ctx context.Context, a Account) (*AppState, error) {
	st := &AppState{Available: s.sealer != nil}
	if !a.HasApp {
		st.WaitUntil = s.waitUntil(a)
		return st, nil
	}
	app, err := s.store.App(ctx, a.ID)
	if errors.Is(err, errNoApp) { // removed since a was read
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	st.SetUp, st.Since, st.RecoveryCodesLeft = true, &app.Since, app.CodesLeft
	return st, nil
}

// waitUntil is when a person without an app may set one up, or nil for now. A
// person who has one gives a code for every change, which is what the wait
// stands in for.
func (s *Service) waitUntil(a Account) *time.Time {
	if a.HasApp || a.RecoveredAt == nil {
		return nil
	}
	if until := a.RecoveredAt.Add(RecoveryWait); s.clock.Now().Before(until) {
		return &until
	}
	return nil
}

// Reauth is what every change of the second step asks for again: the password,
// and a code when the person has an app.
type Reauth struct {
	CurrentPassword string `json:"currentPassword"`
	Code            string `json:"code"`
}

// reauthenticate checks the password of person before a change of the step.
func (s *Service) reauthenticate(ctx context.Context, source string, person uuid.UUID, password string) (Account, error) {
	a, err := s.account(ctx, person)
	if err != nil {
		return a, err
	}
	if err := s.gate(ctx, source); err != nil {
		return a, err
	}
	return a, s.checkCurrent(ctx, a, password)
}

// AppEnrolment is an app about to be set up. It is the only answer that ever
// holds the secret.
type AppEnrolment struct {
	// Secret is the key to type where the QR code cannot be read.
	Secret string `json:"secret"`
	URI    string `json:"uri"`
	// QR is a picture of URI, as a data: address.
	QR      string    `json:"qr"`
	Expires time.Time `json:"expiresAt"`
}

// StartAppSetup begins setting up an app, or replacing the one there is, which
// works until the new one is confirmed.
func (s *Service) StartAppSetup(ctx context.Context, source string, person uuid.UUID, session []byte, in Reauth) (AppEnrolment, error) {
	if s.sealer == nil {
		return AppEnrolment{}, ErrNoAppCodes
	}
	a, err := s.reauthenticate(ctx, source, person, in.CurrentPassword)
	if err != nil {
		return AppEnrolment{}, err
	}
	now := s.clock.Now()
	if until := s.waitUntil(a); until != nil {
		e := refusal(http.StatusConflict, "app_wait", "an app can be set up from %s, because the password was reset or the address changed", until.UTC().Format(time.RFC3339))
		e.RetryAfter = until.Sub(now)
		return AppEnrolment{}, e
	}
	plain := newAppSecret()
	uri, qr, err := enrolment(plain, s.cfg.Installation, a.Email)
	if err != nil {
		return AppEnrolment{}, err
	}
	set := AppSetup{Person: person, Session: session, Secret: s.sealer.Seal(person.String(), plain), Expires: now.Add(AppSetupLifetime)}
	if a.HasApp {
		err = s.prove(ctx, a, in.Code, func(p Proof, now time.Time) error { return s.store.StartAppSetup(ctx, set, &p, now) })
	} else if err = s.store.StartAppSetup(ctx, set, nil, now); errors.Is(err, errHasApp) {
		err = ErrCode // set up elsewhere since a was read
	}
	if err != nil {
		return AppEnrolment{}, err
	}
	return AppEnrolment{Secret: plain, URI: uri, QR: qr, Expires: set.Expires}, nil
}

// RecoveryCodes are new recovery codes, shown this once.
type RecoveryCodes struct {
	Codes []string `json:"recoveryCodes"`
}

// FinishAppSetup makes the app that session began count, for a code from it.
// Every other session ends, and this one counts as signed in with the step.
func (s *Service) FinishAppSetup(ctx context.Context, source string, person uuid.UUID, session []byte, code string) (RecoveryCodes, error) {
	a, err := s.account(ctx, person)
	if err != nil {
		return RecoveryCodes{}, err
	}
	if err := s.gate(ctx, source); err != nil {
		return RecoveryCodes{}, err
	}
	now := s.clock.Now()
	set, err := s.store.AppSetup(ctx, person, session, now)
	if errors.Is(err, errNoSetup) {
		return RecoveryCodes{}, ErrSetupExpired
	}
	if err != nil {
		return RecoveryCodes{}, err
	}
	plain, err := s.unseal(ctx, person, set.Secret)
	if err != nil {
		return RecoveryCodes{}, err
	}
	// Not counted against the person: they were just shown the secret, so
	// there is nothing to guess.
	digits, _ := appCode(code)
	step, ok, err := codeStep(plain, digits, now)
	if err != nil {
		return RecoveryCodes{}, err
	}
	if !ok {
		return RecoveryCodes{}, ErrCode
	}
	codes, hashes := newRecoveryCodes(person)
	switch err := s.store.FinishAppSetup(ctx, set, step, hashes, now); {
	case errors.Is(err, errNoSetup):
		return RecoveryCodes{}, ErrSetupExpired
	case err != nil:
		return RecoveryCodes{}, err
	}
	kind := mailAppSetUp
	if a.HasApp {
		kind = mailAppReplaced
	}
	s.log.InfoContext(ctx, "account."+string(kind), "person", person)
	s.tell(ctx, a, kind)
	return RecoveryCodes{Codes: codes}, nil
}

// withCode is a change of an app that is set up: password, then code.
func (s *Service) withCode(ctx context.Context, source string, person uuid.UUID, in Reauth, kind mailKind, use func(Proof, time.Time) error) error {
	a, err := s.reauthenticate(ctx, source, person, in.CurrentPassword)
	if err != nil {
		return err
	}
	if !a.HasApp {
		return ErrNoApp
	}
	if err := s.prove(ctx, a, in.Code, use); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "account."+string(kind), "person", person)
	s.tell(ctx, a, kind)
	return nil
}

// RemoveApp removes the app and the recovery codes, and ends every session but
// session.
func (s *Service) RemoveApp(ctx context.Context, source string, person uuid.UUID, session []byte, in Reauth) error {
	return s.withCode(ctx, source, person, in, mailAppRemoved, func(p Proof, now time.Time) error {
		return s.store.RemoveApp(ctx, person, &p, session, now)
	})
}

// NewRecoveryCodes replaces the recovery codes: the old ones stop working.
func (s *Service) NewRecoveryCodes(ctx context.Context, source string, person uuid.UUID, in Reauth) (RecoveryCodes, error) {
	codes, hashes := newRecoveryCodes(person)
	err := s.withCode(ctx, source, person, in, mailRecoveryNew, func(p Proof, now time.Time) error {
		return s.store.SetRecoveryCodes(ctx, p, hashes, now)
	})
	if err != nil {
		return RecoveryCodes{}, err
	}
	return RecoveryCodes{Codes: codes}, nil
}

// ConfirmStep makes session one that used the second step, for a code: a
// session from before the app was set up.
func (s *Service) ConfirmStep(ctx context.Context, source string, person uuid.UUID, session []byte, code string) error {
	a, err := s.account(ctx, person)
	if err != nil {
		return err
	}
	if err := s.gate(ctx, source); err != nil {
		return err
	}
	if !a.HasApp {
		return ErrNoApp
	}
	return s.prove(ctx, a, code, func(p Proof, now time.Time) error { return s.store.ConfirmStep(ctx, session, p, now) })
}

// OperatorRemoveApp removes the app and recovery codes of the account with this
// address, whose owner lost both, and ends every session: `resotone admin
// person-remove-app`. It returns whose they were.
func (s *Service) OperatorRemoveApp(ctx context.Context, email string) (uuid.UUID, error) {
	if err := s.ready(); err != nil {
		return uuid.Nil, err
	}
	email, err := cleanEmail(email)
	if err != nil {
		return uuid.Nil, err
	}
	a, err := s.store.AccountByEmail(ctx, email)
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.store.RemoveApp(ctx, a.ID, nil, nil, s.clock.Now()); err != nil {
		return uuid.Nil, err
	}
	s.tell(ctx, a, mailAppRemoved)
	return a.ID, nil
}

// CheckAppCodeKey looks at the start whether the apps people have set up can
// still be read. Without a key it is an error: those people could not sign in
// with their app. With another key than theirs it is a line in the log, since
// an operator who lost the key has to be able to start with a new one.
func (s *Service) CheckAppCodeKey(ctx context.Context) error {
	person, app, err := s.store.OldestApp(ctx)
	if errors.Is(err, errNoApp) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.sealer == nil {
		return errors.New("RESONANS_APP_CODE_KEY is not set, but people have set up an app for sign-in codes: set the key it was before")
	}
	_, _ = s.unseal(ctx, person, app.Secret) // logs when it does not open
	return nil
}
