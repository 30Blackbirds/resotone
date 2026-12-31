package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/users"
)

// Settings are the installation's choices about sign-in.
type Settings struct {
	// Installation is the name mails and Studio's screens use.
	Installation string
	// EditorURL is Studio's address; mailed links point there.
	EditorURL string
	// Support is an address people may write to; empty shows none.
	Support string
	// SelfRegistration lets anyone create an account. It needs mail: without
	// mail nobody could confirm one (decision on C-1 and C-13).
	SelfRegistration bool
	// SSO is whether single sign-on is configured, and SSOName its button text.
	SSO     bool
	SSOName string
	// OrganisationCreation is whether a signed-in person may create an
	// organisation, or only the operator (RESONANS_ORG_CREATION).
	OrganisationCreation bool
	Limits               Limits
}

// Invitations is what an account created from an invitation link needs of
// the organisations: the invitation, and accepting it.
type Invitations interface {
	LinkInvitation(ctx context.Context, hash []byte) (orgs.Invitation, error)
	AcceptLink(ctx context.Context, person uuid.UUID, email string, hash []byte) (orgs.Acceptance, error)
}

// Standing is what signing in asks of the organisations: whether the person is
// disabled in every one they belong to and invited to no other.
type Standing interface {
	DisabledEverywhere(ctx context.Context, person uuid.UUID, email string) (bool, error)
}

// Deps are the service's collaborators.
type Deps struct {
	Store   Store
	Limiter Limiter
	// Mail is the outbox; nil is an installation that cannot send mail.
	Mail        mail.Queue
	Clock       Clock
	Invitations Invitations
	// Standing is nil where there are no organisations: nobody is disabled.
	Standing Standing
	// AppCodes seals the secrets of people's apps; nil is an installation
	// without RESONANS_APP_CODE_KEY, where none can be set up.
	AppCodes *secret.Sealer
	Settings Settings
	Logger   *slog.Logger
	// Go runs work that must not hold back an answer (Service.later); nil is a
	// goroutine that Wait waits for. Tests run it at once.
	Go func(func())
}

// Service is the accounts use cases.
type Service struct {
	store       Store
	limiter     Limiter
	queue       mail.Queue
	clock       Clock
	invitations Invitations
	standing    Standing
	sealer      *secret.Sealer
	cfg         Settings
	log         *slog.Logger
	run         func(func())
	running     sync.WaitGroup
	slots       chan struct{}
}

// New returns the service.
func New(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = SystemClock{}
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Settings.Installation == "" {
		d.Settings.Installation = "Resotone"
	}
	if d.Settings.Limits == (Limits{}) {
		d.Settings.Limits = DefaultLimits
	}
	s := &Service{
		store: d.Store, limiter: d.Limiter, queue: d.Mail, clock: d.Clock,
		invitations: d.Invitations, standing: d.Standing, sealer: d.AppCodes, cfg: d.Settings, log: d.Logger,
		run: d.Go, slots: make(chan struct{}, laterSlots),
	}
	if s.run == nil {
		s.run = s.running.Go
	}
	return s
}

// Capabilities are what Studio's sign-in screens may offer (US-R014). They
// hold no secret.
type Capabilities struct {
	Installation     string `json:"installation"`
	Accounts         bool   `json:"accounts"`
	Email            bool   `json:"email"`
	SelfRegistration bool   `json:"selfRegistration"`
	SSO              bool   `json:"sso"`
	SSOName          string `json:"ssoName,omitempty"`
	// OrganisationCreation is false where only the operator creates
	// organisations (US-R022).
	OrganisationCreation bool   `json:"organisationCreation"`
	Support              string `json:"supportAddress,omitempty"`
	MinPasswordLen       int    `json:"minPasswordLength"`
}

// Capabilities says what this installation offers.
func (s *Service) Capabilities() Capabilities {
	return Capabilities{
		Installation:         s.cfg.Installation,
		Accounts:             s.store != nil,
		Email:                s.mailOn(),
		SelfRegistration:     s.selfRegistration(),
		SSO:                  s.cfg.SSO,
		SSOName:              s.cfg.SSOName,
		OrganisationCreation: s.cfg.OrganisationCreation,
		Support:              s.cfg.Support,
		MinPasswordLen:       MinPasswordLen,
	}
}

func (s *Service) mailOn() bool           { return s.queue != nil && s.store != nil }
func (s *Service) selfRegistration() bool { return s.cfg.SelfRegistration && s.mailOn() }

// ready refuses every use case on an installation without a database.
func (s *Service) ready() error {
	if s.store == nil {
		return ErrNoDatabase
	}
	return nil
}

// needMail refuses a use case that sends mail where none can be sent.
func (s *Service) needMail() error {
	if err := s.ready(); err != nil {
		return err
	}
	if !s.mailOn() {
		return ErrNoMail
	}
	return nil
}

// --- after the answer ---------------------------------------------------------

const (
	// laterSlots is how much work waits or runs after its answer at once; a
	// request over it waits for room, whatever address it names.
	laterSlots = 64
	// laterTime is how long one piece of it may take.
	laterTime = 30 * time.Second
)

// later does the part of a request that differs between an address with an
// account and one without, after the request is answered. So neither the
// answer, nor its status when something fails, nor the time it takes says which
// it was. What goes wrong is logged; the person can ask again.
func (s *Service) later(ctx context.Context, task string, work func(context.Context) error) {
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return // whoever asked has left
	}
	ctx = context.WithoutCancel(ctx)
	s.run(func() {
		defer func() { <-s.slots }()
		ctx, cancel := context.WithTimeout(ctx, laterTime)
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				s.log.ErrorContext(ctx, "accounts_later_failed", "task", task, "panic", p)
			}
		}()
		if err := work(ctx); err != nil {
			s.log.ErrorContext(ctx, "accounts_later_failed", "task", task, "err", err)
		}
	})
}

// Wait returns when everything later started is done.
func (s *Service) Wait() { s.running.Wait() }

// --- throttling --------------------------------------------------------------

// gate counts a request from source and refuses it over the source limit.
func (s *Service) gate(ctx context.Context, source string) error {
	return s.take(ctx, ratelimit.Key("source", source), s.cfg.Limits.Source)
}

// mailGate counts a mail asked for to email and refuses it over the limit.
func (s *Service) mailGate(ctx context.Context, email string) error {
	return s.take(ctx, ratelimit.Key("mail", email), s.cfg.Limits.Mail)
}

func (s *Service) take(ctx context.Context, key []byte, r ratelimit.Rule) error {
	after, err := s.limiter.Take(ctx, key, r, s.clock.Now())
	if err != nil {
		return err
	}
	if after > 0 {
		s.log.InfoContext(ctx, "auth.throttled")
		return throttled(after)
	}
	return nil
}

// --- input -------------------------------------------------------------------

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 || strings.ContainsAny(name, "\r\n\t") {
		return "", fieldError("name", "a name of 1-100 characters")
	}
	return name, nil
}

func cleanEmail(email string) (string, error) {
	e, ok := users.NormalizeEmail(email)
	if !ok {
		return "", fieldError("email", "one email address")
	}
	return e, nil
}

// --- mail --------------------------------------------------------------------

// send puts a mail in the queue. A failure is the request's: the person is
// told to try again (US-R001), and nothing is half sent.
func (s *Service) send(ctx context.Context, m mail.Message) error {
	if err := s.queue.Enqueue(ctx, m); err != nil {
		s.log.ErrorContext(ctx, "mail_enqueue_failed", "kind", m.Kind, "err", err)
		return refusal(http.StatusServiceUnavailable, "mail_failed", "we could not send the email, try again")
	}
	return nil
}

// issue stores a new link of purpose for person and returns its token.
func (s *Service) issue(ctx context.Context, person uuid.UUID, purpose Purpose, email string) (string, error) {
	raw, hash := newToken()
	now := s.clock.Now()
	err := s.store.IssueLink(ctx, Link{
		Person: person, Purpose: purpose, Hash: hash, Email: email,
		Expires: now.Add(purpose.Lifetime()),
	}, now)
	return raw, err
}

// --- sessions ----------------------------------------------------------------

// SignedIn is a new session: the token Studio's server keeps, and who it is.
type SignedIn struct {
	Token   string    `json:"token"`
	Expires time.Time `json:"expiresAt"`
	Person  Person    `json:"person"`
}

// Person is the account as the API shows it.
type Person struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

// admit refuses a person who is disabled in every organisation they belong to.
func (s *Service) admit(ctx context.Context, a Account, method string) error {
	if s.standing == nil {
		return nil
	}
	disabled, err := s.standing.DisabledEverywhere(ctx, a.ID, a.Email)
	if err != nil {
		return err
	}
	if disabled {
		s.log.InfoContext(ctx, "auth.signin.disabled", "method", method)
		return ErrDisabled
	}
	return nil
}

// newSession is a session for a that nobody has stored yet.
func newSession(a Account, method string, now time.Time) (Session, SignedIn) {
	raw, hash := newSessionToken()
	ss := Session{Hash: hash, Person: a.ID, Method: method, Expires: now.Add(SessionLifetime)}
	return ss, SignedIn{Token: raw, Expires: ss.Expires, Person: Person{ID: a.ID, Name: a.Name, Email: a.Email}}
}

// Verified is a live session's person, for the auth middleware.
type Verified struct {
	Person uuid.UUID
	Name   string
	Email  string
	// SecondStep is whether a code from the person's app was given in this
	// session.
	SecondStep bool
}

// ErrNoSession is a session token that does not sign anyone in.
var ErrNoSession = errNoSession

// VerifySession checks a session token.
func (s *Service) VerifySession(ctx context.Context, token string) (Verified, error) {
	if s.store == nil || !strings.HasPrefix(token, SessionPrefix) {
		return Verified{}, errNoSession
	}
	ss, a, err := s.store.SessionAccount(ctx, HashToken(token), s.clock.Now())
	if err != nil {
		return Verified{}, err
	}
	if a.Erased || a.ConfirmedAt == nil {
		return Verified{}, errNoSession
	}
	return Verified{Person: a.ID, Name: a.Name, Email: a.Email, SecondStep: ss.StepAt != nil && a.HasApp}, nil
}

// SignOut ends the session with token (US-R010): only this one.
func (s *Service) SignOut(ctx context.Context, token string) error {
	if err := s.ready(); err != nil {
		return err
	}
	if err := s.store.EndSession(ctx, HashToken(token), s.clock.Now()); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "auth.signout")
	return nil
}

// --- use cases ---------------------------------------------------------------

// NewAccount is the create-account form.
type NewAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	// Invitation is an invitation link's token: the account takes the invited
	// address, is confirmed by the link, and accepts the invitation.
	Invitation string `json:"invitation"`
}

// Created is what creating an account did: a session when it came from an
// invitation, otherwise only "check your email".
type Created struct {
	SignedIn   *SignedIn        `json:"signedIn,omitempty"`
	Acceptance *orgs.Acceptance `json:"acceptance,omitempty"`
}

// CreateAccount is US-R001 (and US-R008 for a person with no account).
func (s *Service) CreateAccount(ctx context.Context, source string, in NewAccount) (Created, error) {
	if err := s.ready(); err != nil {
		return Created{}, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Created{}, err
	}
	if err := passwordRule(in.Password); err != nil {
		return Created{}, err
	}
	if in.Invitation != "" {
		return s.createInvited(ctx, source, name, in)
	}
	if !s.selfRegistration() {
		return Created{}, ErrSignUpClosed
	}
	email, err := cleanEmail(in.Email)
	if err != nil {
		return Created{}, err
	}
	if err := s.gate(ctx, source); err != nil {
		return Created{}, err
	}
	if err := s.mailGate(ctx, email); err != nil {
		return Created{}, err
	}
	hash := HashPassword(in.Password)
	s.later(ctx, "sign_up", func(ctx context.Context) error {
		return s.signUp(ctx, Account{ID: uuid.New(), Email: email, Name: name, PasswordHash: hash})
	})
	return Created{}, nil
}

// signUp stores a new account and mails its confirmation link, or mails what
// fits the account the address already has.
func (s *Service) signUp(ctx context.Context, a Account) error {
	switch err := s.store.CreateAccount(ctx, a, s.clock.Now()); {
	case errors.Is(err, errEmailTaken):
		id, pending, err := s.signUpAgain(ctx, a)
		if err != nil || !pending {
			return err
		}
		a.ID = id
	case err != nil:
		return err
	default:
		s.log.InfoContext(ctx, "account.created")
	}
	return s.sendConfirmation(ctx, a)
}

// sendConfirmation mails a new confirmation link to a, which ends the earlier.
func (s *Service) sendConfirmation(ctx context.Context, a Account) error {
	token, err := s.issue(ctx, a.ID, PurposeConfirm, a.Email)
	if err != nil {
		return err
	}
	if err := s.send(ctx, s.confirmMail(a.Email, token)); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "account.confirm_sent")
	return nil
}

// signUpAgain answers a sign-up for an address that has an account. An
// account nobody confirmed yet is still pending: it takes the new name, and
// pending is true so a new confirmation link goes out (its password is the
// one chosen when confirming). That is also what a retry after a failed
// confirmation mail needs. A confirmed account gets a mail that says it
// exists, and nothing changes.
func (s *Service) signUpAgain(ctx context.Context, a Account) (uuid.UUID, bool, error) {
	old, err := s.store.AccountByEmail(ctx, a.Email)
	if err != nil {
		return uuid.Nil, false, err
	}
	if old.ConfirmedAt != nil || old.Erased {
		return uuid.Nil, false, s.send(ctx, s.alreadyMail(a.Email))
	}
	if err := s.store.SetName(ctx, old.ID, a.Name, s.clock.Now()); err != nil {
		return uuid.Nil, false, err
	}
	s.log.InfoContext(ctx, "account.signup_repeated")
	return old.ID, true, nil
}

// createInvited creates a confirmed account for an invitation's address,
// accepts the invitation and signs the person in.
func (s *Service) createInvited(ctx context.Context, source, name string, in NewAccount) (Created, error) {
	if s.invitations == nil {
		return Created{}, ErrLinkInvalid
	}
	if err := s.gate(ctx, source); err != nil {
		return Created{}, err
	}
	if !wellFormed(in.Invitation) {
		return Created{}, ErrLinkInvalid
	}
	hash := HashToken(in.Invitation)
	inv, err := s.invitations.LinkInvitation(ctx, hash)
	if err != nil {
		return Created{}, invitationError(err)
	}
	if inv.Status != "pending" {
		return Created{}, invitationStatus(inv.Status)
	}
	pw := HashPassword(in.Password)
	now := s.clock.Now()
	a := Account{ID: uuid.New(), Email: inv.Email, Name: name, PasswordHash: pw, ConfirmedAt: &now}
	switch err := s.store.CreateAccount(ctx, a, now); {
	case errors.Is(err, errEmailTaken):
		// Only the holder of a link mailed to this address learns this.
		return Created{}, refusal(http.StatusConflict, "account_exists", "this address has an account: sign in to accept")
	case err != nil:
		return Created{}, err
	}
	s.log.InfoContext(ctx, "account.created", "via", "invitation")
	acc, err := s.invitations.AcceptLink(ctx, a.ID, a.Email, hash)
	if err != nil {
		return Created{}, invitationError(err)
	}
	s.log.InfoContext(ctx, "invitation.accepted")
	entry, err := s.enter(ctx, a, "invitation")
	if err != nil {
		return Created{}, err
	}
	// The account was made a moment ago, so it has no app and this is a session.
	return Created{SignedIn: entry.SignedIn, Acceptance: &acc}, nil
}

// invitationError maps the organisations' refusals for a link.
func invitationError(err error) error {
	switch {
	case errors.Is(err, orgs.ErrNotFound):
		return ErrLinkInvalid
	case orgs.Status(err) != 0:
		return refusal(orgs.Status(err), "invitation", "%s", orgs.Message(err))
	}
	return err
}

// invitationStatus refuses a link whose invitation is not open.
func invitationStatus(status string) error {
	if status == "expired" {
		return refusal(http.StatusGone, "invitation_expired", "the invitation has expired")
	}
	return refusal(http.StatusConflict, "invitation_"+status, "the invitation was %s", status)
}

// ResendConfirmation is US-R002's "Send again": a new link for an unconfirmed
// account, which ends the earlier one. The answer is the same for any address.
func (s *Service) ResendConfirmation(ctx context.Context, source, email string) error {
	if err := s.needMail(); err != nil {
		return err
	}
	email, err := cleanEmail(email)
	if err != nil {
		return err
	}
	if err := s.gate(ctx, source); err != nil {
		return err
	}
	return s.confirmAgain(ctx, email)
}

// confirmAgain mails a new confirmation link to email, if an unconfirmed
// account has it and the address is under its mail limit.
func (s *Service) confirmAgain(ctx context.Context, email string) error {
	return s.mailAccount(ctx, "confirm_again", email, func(ctx context.Context, a Account) error {
		if a.ConfirmedAt != nil {
			return nil
		}
		return s.sendConfirmation(ctx, a)
	})
}

// ResendConfirmationByLink is "Send again" on the page of a confirmation link
// that expired (US-R002): the page knows only the link, and the new one goes to
// the address that link was sent to. The old link ends with the new one's
// issue, so a refusal leaves it as it was.
func (s *Service) ResendConfirmationByLink(ctx context.Context, source, token string) error {
	email, err := s.linkAddress(ctx, source, token, PurposeConfirm)
	if err != nil {
		return err
	}
	return s.confirmAgain(ctx, email)
}

// linkAddress is the address a link of purpose was sent to, for the page of a
// link that no longer works: it knows only the link.
func (s *Service) linkAddress(ctx context.Context, source, token string, purpose Purpose) (string, error) {
	if err := s.needMail(); err != nil {
		return "", err
	}
	if !wellFormed(token) {
		return "", ErrLinkInvalid
	}
	if err := s.gate(ctx, source); err != nil {
		return "", err
	}
	email, err := s.store.LinkEmail(ctx, HashToken(token), purpose)
	return email, linkError(err)
}

// use spends a link token for one of purposes.
func (s *Service) use(ctx context.Context, token string, purposes ...Purpose) (Link, error) {
	if err := s.ready(); err != nil {
		return Link{}, err
	}
	if !wellFormed(token) {
		return Link{}, ErrLinkInvalid
	}
	l, err := s.store.UseLink(ctx, HashToken(token), purposes, s.clock.Now())
	return l, linkError(err)
}

// linkError is the API's answer to the store's refusal of a link.
func linkError(err error) error {
	switch {
	case errors.Is(err, errNoLink):
		return ErrLinkInvalid
	case errors.Is(err, errLinkUsed):
		return ErrLinkExpired
	}
	return err
}

// Confirmed is what a confirmation link did.
type Confirmed struct {
	// Purpose is "confirm" for a new account, "email_change" for a new address.
	Purpose  Purpose   `json:"purpose"`
	SignedIn *SignedIn `json:"signedIn,omitempty"`
	// SecondStep takes the place of SignedIn when the sign-in needs a code.
	SecondStep *PendingSignIn `json:"secondStep,omitempty"`
}

// ConfirmAccount spends a new account's confirmation link (US-R002) with the
// password the person chooses there, which becomes the account's password:
// whoever signed up with the address cannot have chosen it, so a password
// someone else set before the owner confirmed never works. Every other link
// and session of the account ends in the same transaction. Confirming signs
// the person in: the link proves the mailbox, as a sign-in link does.
func (s *Service) ConfirmAccount(ctx context.Context, token, password string) (Confirmed, error) {
	l, err := s.setPasswordByLink(ctx, token, password, PurposeConfirm)
	if errors.Is(err, ErrLinkExpired) {
		return Confirmed{}, s.deadConfirmation(ctx, l)
	}
	if err != nil {
		return Confirmed{}, err
	}
	a, err := s.store.AccountByID(ctx, l.Person)
	if err != nil {
		return Confirmed{}, err
	}
	s.log.InfoContext(ctx, "account.confirmed")
	entry, err := s.enter(ctx, a, "confirm")
	if err != nil {
		return Confirmed{}, err
	}
	return Confirmed{Purpose: PurposeConfirm, SignedIn: entry.SignedIn, SecondStep: entry.SecondStep}, nil
}

// deadConfirmation tells the holder of a confirmation link that no longer works
// what to do next: sign in when the account is confirmed, and otherwise have a
// new link sent.
func (s *Service) deadConfirmation(ctx context.Context, l Link) error {
	a, err := s.store.AccountByID(ctx, l.Person)
	switch {
	case errors.Is(err, errNoAccount):
		return ErrLinkExpired
	case err != nil:
		return err
	case a.ConfirmedAt != nil && !a.Erased:
		return ErrLinkUsed
	}
	return ErrLinkExpired
}

// ConfirmEmail spends an address change link (US-R011): the account moves to
// the new address, and the links sent to the old one end.
func (s *Service) ConfirmEmail(ctx context.Context, token string) (Confirmed, error) {
	l, err := s.use(ctx, token, PurposeEmailChange)
	if err != nil {
		return Confirmed{}, err
	}
	switch err := s.store.SetEmail(ctx, l.Person, l.Email, s.clock.Now()); {
	case errors.Is(err, errEmailTaken):
		return Confirmed{}, ErrEmailTaken
	case err != nil:
		return Confirmed{}, err
	}
	s.log.InfoContext(ctx, "account.updated", "fields", "email")
	return Confirmed{Purpose: PurposeEmailChange}, nil
}

// SignIn is US-R003 with US-R004's limits.
func (s *Service) SignIn(ctx context.Context, source, email, password string) (Entry, error) {
	if err := s.ready(); err != nil {
		return Entry{}, err
	}
	if err := s.gate(ctx, source); err != nil {
		return Entry{}, err
	}
	email, _ = users.NormalizeEmail(email)
	a, err := s.store.AccountByEmail(ctx, email)
	if err != nil && !errors.Is(err, errNoAccount) {
		return Entry{}, err
	}
	// No password opens an account that is missing, erased or not confirmed.
	// Checking it against dummyHash keeps the answer, the count and the time
	// those of a wrong password.
	usable := err == nil && !a.Erased && a.ConfirmedAt != nil
	hash := dummyHash
	if usable {
		hash = a.PasswordHash
	}
	ok, err := s.checkPassword(ctx, email, hash, password)
	if err != nil {
		return Entry{}, err
	}
	if !ok || !usable {
		s.log.InfoContext(ctx, "auth.signin.failed")
		return Entry{}, ErrCredentials
	}
	return s.enter(ctx, a, "password")
}

// RequestSignInLink is US-R005: a link that signs in once within 15 minutes.
// An unconfirmed account gets its confirmation link again instead. The answer
// is the same for any address.
func (s *Service) RequestSignInLink(ctx context.Context, source, email string) error {
	return s.mailTo(ctx, "sign_in_link", source, email, s.sendSignInLink)
}

// SignInLinkAgain is "Send again" on the page of a sign-in link that expired
// or was used (US-R005): a new one goes to the address the link was sent to.
func (s *Service) SignInLinkAgain(ctx context.Context, source, token string) error {
	email, err := s.linkAddress(ctx, source, token, PurposeSignIn)
	if err != nil {
		return err
	}
	return s.mailAccount(ctx, "sign_in_link", email, s.sendSignInLink)
}

func (s *Service) sendSignInLink(ctx context.Context, a Account) error {
	if a.ConfirmedAt == nil {
		return s.sendConfirmation(ctx, a)
	}
	token, err := s.issue(ctx, a.ID, PurposeSignIn, a.Email)
	if err != nil {
		return err
	}
	return s.send(ctx, s.signInMail(a.Email, token))
}

// ForgotPassword is US-R007's first half: a reset link for 1 hour.
func (s *Service) ForgotPassword(ctx context.Context, source, email string) error {
	return s.mailTo(ctx, "password_reset", source, email, func(ctx context.Context, a Account) error {
		token, err := s.issue(ctx, a.ID, PurposeReset, a.Email)
		if err != nil {
			return err
		}
		return s.send(ctx, s.resetMail(a.Email, token))
	})
}

// mailTo is the shape of every "mail me a link" request that names an address.
func (s *Service) mailTo(ctx context.Context, task, source, email string, send func(context.Context, Account) error) error {
	if err := s.needMail(); err != nil {
		return err
	}
	email, err := cleanEmail(email)
	if err != nil {
		return err
	}
	if err := s.gate(ctx, source); err != nil {
		return err
	}
	return s.mailAccount(ctx, task, email, send)
}

// mailAccount sends to the account with this address, under the address's mail
// limit; nothing when there is no such account. All that depends on the
// account happens after the answer.
func (s *Service) mailAccount(ctx context.Context, task, email string, send func(context.Context, Account) error) error {
	if err := s.mailGate(ctx, email); err != nil {
		return err
	}
	s.later(ctx, task, func(ctx context.Context) error {
		a, err := s.store.AccountByEmail(ctx, email)
		if errors.Is(err, errNoAccount) || (err == nil && a.Erased) {
			return nil
		}
		if err != nil {
			return err
		}
		return send(ctx, a)
	})
	return nil
}

// RedeemSignInLink spends a sign-in link and lets the person in.
func (s *Service) RedeemSignInLink(ctx context.Context, token string) (Entry, error) {
	l, err := s.use(ctx, token, PurposeSignIn)
	if err != nil {
		return Entry{}, err
	}
	a, err := s.store.AccountByID(ctx, l.Person)
	if err != nil {
		return Entry{}, err
	}
	if a.Erased || a.ConfirmedAt == nil || a.Email != l.Email {
		return Entry{}, ErrLinkExpired
	}
	return s.enter(ctx, a, "email_link")
}

// ResetPassword is US-R007's second half: a new password, and every session
// and every other unused link ends, in one transaction. A link sent to an
// address the account no longer has does not work. It does not confirm an
// unconfirmed address.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if _, err := s.setPasswordByLink(ctx, token, password, PurposeReset); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "account.password_reset")
	return nil
}

// setPasswordByLink spends a reset or confirmation link and sets password.
func (s *Service) setPasswordByLink(ctx context.Context, token, password string, purpose Purpose) (Link, error) {
	if err := s.ready(); err != nil {
		return Link{}, err
	}
	if err := passwordRule(password); err != nil {
		return Link{}, err
	}
	if !wellFormed(token) {
		return Link{}, ErrLinkInvalid
	}
	// The hash is made only for a link that works.
	hash := func() string { return HashPassword(password) }
	l, err := s.store.SetPasswordByLink(ctx, HashToken(token), purpose, hash, s.clock.Now())
	return l, linkError(err)
}

// --- my account ----------------------------------------------------------------

// Me is the account screen's data (US-R011).
type Me struct {
	// Provider is "resotone" for an account, otherwise the person signs in
	// through single sign-on and their name and address belong to it.
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	// App is the second sign-in step of an account; absent for single sign-on,
	// whose provider asks for its own.
	App *AppState `json:"app,omitempty"`
	// PendingEmail is a new address that waits for its confirmation link to be
	// opened, and PendingEmailFailed that the mail with the link could not be
	// delivered.
	PendingEmail       string `json:"pendingEmail,omitempty"`
	PendingEmailFailed bool   `json:"pendingEmailFailed,omitempty"`
}

// account is the account of a signed-in person.
func (s *Service) account(ctx context.Context, person uuid.UUID) (Account, error) {
	if err := s.ready(); err != nil {
		return Account{}, err
	}
	a, err := s.store.AccountByID(ctx, person)
	if errors.Is(err, errNoAccount) {
		return a, ErrNotAccount
	}
	return a, err
}

func (s *Service) me(ctx context.Context, a Account) (Me, error) {
	app, err := s.appState(ctx, a)
	if err != nil {
		return Me{}, err
	}
	me := Me{Provider: Issuer, Name: a.Name, Email: a.Email, App: app}
	if me.PendingEmail, err = s.store.PendingEmail(ctx, a.ID, s.clock.Now()); err != nil {
		return Me{}, err
	}
	if me.PendingEmail != "" && s.mailOn() {
		failed, err := s.queue.Undelivered(ctx, a.ID)
		if err != nil {
			return Me{}, err
		}
		me.PendingEmailFailed = failed[a.ID]
	}
	return me, nil
}

// Account reads the account of person.
func (s *Service) Account(ctx context.Context, person uuid.UUID) (Me, error) {
	a, err := s.account(ctx, person)
	if err != nil {
		return Me{}, err
	}
	return s.me(ctx, a)
}

// Change is a PATCH of my account: only the fields that are set change.
type Change struct {
	Name            *string `json:"name"`
	Email           *string `json:"email"`
	CurrentPassword string  `json:"currentPassword"`
	NewPassword     *string `json:"newPassword"`
	// SignOutOthers ends every other session after a password change.
	SignOutOthers bool `json:"signOutOthers"`
}

// UpdateAccount is US-R011. session is the caller's session token hash, kept
// when other sessions are ended.
func (s *Service) UpdateAccount(ctx context.Context, person uuid.UUID, session []byte, c Change) (Me, error) {
	a, err := s.account(ctx, person)
	if err != nil {
		return Me{}, err
	}
	var (
		name, email string
		fields      []string
	)
	if c.Name != nil {
		if name, err = cleanName(*c.Name); err != nil {
			return Me{}, err
		}
	}
	if c.Email != nil {
		if email, err = cleanEmail(*c.Email); err != nil {
			return Me{}, err
		}
		if email == a.Email {
			email = ""
		} else if !s.mailOn() {
			return Me{}, ErrNoMail
		}
	}
	if c.NewPassword != nil {
		if err := passwordRule(*c.NewPassword); err != nil {
			return Me{}, err
		}
	}
	// The password and the address are what sign-in rests on, so changing
	// either asks for the current password: a session left open on someone
	// else's screen must not be enough to take the account over. The name
	// alone does not.
	if c.NewPassword != nil || email != "" {
		if err := s.checkCurrent(ctx, a, c.CurrentPassword); err != nil {
			return Me{}, err
		}
	}
	// The address change goes first: its limit and its mail are what can
	// still refuse, and nothing is stored before they pass.
	var link []byte
	if email != "" {
		if err := s.mailGate(ctx, email); err != nil {
			return Me{}, err
		}
		token, err := s.issue(ctx, person, PurposeEmailChange, email)
		if err != nil {
			return Me{}, err
		}
		if err := s.send(ctx, s.emailChangeMail(person, email, token)); err != nil {
			return Me{}, err
		}
		link = HashToken(token)
	}
	now := s.clock.Now()
	if name != "" && name != a.Name {
		if err := s.store.SetName(ctx, person, name, now); err != nil {
			return Me{}, err
		}
		a.Name = name
		fields = append(fields, "name")
	}
	if c.NewPassword != nil {
		change := PasswordChange{Person: person, Hash: HashPassword(*c.NewPassword), EndSessions: c.SignOutOthers, Keep: session, KeepLink: link}
		if err := s.store.SetPassword(ctx, change, now); err != nil {
			return Me{}, err
		}
		fields = append(fields, "password")
	}
	if len(fields) > 0 {
		s.log.InfoContext(ctx, "account.updated", "fields", strings.Join(fields, ","))
	}
	return s.me(ctx, a)
}

// checkCurrent checks the current password, counted like a sign-in.
func (s *Service) checkCurrent(ctx context.Context, a Account, pw string) error {
	ok, err := s.checkPassword(ctx, a.Email, a.PasswordHash, pw)
	if err != nil {
		return err
	}
	if !ok {
		return ErrCurrentPassword
	}
	return nil
}

// checkPassword checks pw against hash under the account limit for email.
// The check counts before it runs, so concurrent guesses cannot all get in
// under the limit; a right password gives its count back.
func (s *Service) checkPassword(ctx context.Context, email, hash, pw string) (bool, error) {
	key, rule := ratelimit.Key("account", email), s.cfg.Limits.Account
	if err := s.take(ctx, key, rule); err != nil {
		return false, err
	}
	ok, err := CheckPassword(hash, pw)
	if err != nil || !ok {
		return false, err
	}
	return true, s.limiter.Give(ctx, key, rule, s.clock.Now())
}

// InvitationURL is the link of the invitation with token.
func (s *Service) InvitationURL(token string) string { return s.link(pathInvite, token) }

// MailInvitation sends an invitation's link (orgs.InvitationLinks). Without
// mail, or when the address is over its limit of invitations, it sends nothing and
// returns the link for the inviter to pass on (decision on C-13).
func (s *Service) MailInvitation(ctx context.Context, in orgs.Invitation, token, inviter string) (string, bool, error) {
	link := s.InvitationURL(token)
	if !s.mailOn() {
		return link, false, nil
	}
	// Counted apart from the links people ask for themselves, so invitations
	// never use up the mail that resets a password.
	if err := s.take(ctx, ratelimit.Key("invitation", in.Email), s.cfg.Limits.Mail); err != nil {
		if _, limited := AsError(err); limited {
			return link, false, nil
		}
		return link, false, err
	}
	if err := s.queue.Enqueue(ctx, s.invitationMail(in, inviter, token)); err != nil {
		return link, false, fmt.Errorf("accounts: mail invitation: %w", err)
	}
	return link, true, nil
}

// UndeliveredInvitations is those of the invitations whose mail was given up
// (orgs.InvitationLinks).
func (s *Service) UndeliveredInvitations(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if !s.mailOn() {
		return nil, nil
	}
	return s.queue.Undelivered(ctx, ids...)
}

// OperatorLink is a link the operator passes on to a person.
type OperatorLink struct {
	Person  uuid.UUID
	URL     string
	Expires time.Time
}

// OperatorPasswordLink makes the link that "Forgot password" mails, for the
// operator to pass on, and mails nothing: `resotone admin password-link`. An
// account nobody confirmed gets none, since a new password does not let its
// owner in.
func (s *Service) OperatorPasswordLink(ctx context.Context, email string) (OperatorLink, error) {
	if err := s.ready(); err != nil {
		return OperatorLink{}, err
	}
	email, err := cleanEmail(email)
	if err != nil {
		return OperatorLink{}, err
	}
	a, err := s.store.AccountByEmail(ctx, email)
	if err == nil && a.Erased {
		err = errNoAccount
	}
	if err != nil {
		return OperatorLink{}, err
	}
	if a.ConfirmedAt == nil {
		return OperatorLink{}, ErrUnconfirmed
	}
	expires := s.clock.Now().Add(PurposeReset.Lifetime())
	token, err := s.issue(ctx, a.ID, PurposeReset, a.Email)
	if err != nil {
		return OperatorLink{}, err
	}
	return OperatorLink{Person: a.ID, URL: s.link(pathReset, token), Expires: expires}, nil
}

// OperatorCheckMail sends one test mail to an address now, past the queue, so
// that whoever set up the mail server sees what it says: `resotone admin
// mail-check`. It counts in the address's mail limit once it is sent.
func (s *Service) OperatorCheckMail(ctx context.Context, via mail.Sender, to string) error {
	to, err := cleanEmail(to)
	if err != nil {
		return err
	}
	if err := s.mailGate(ctx, to); err != nil {
		return err
	}
	if err := via.Send(ctx, s.checkMail(to)); err != nil {
		return errors.Join(err, s.limiter.Give(ctx, ratelimit.Key("mail", to), s.cfg.Limits.Mail, s.clock.Now()))
	}
	return nil
}
