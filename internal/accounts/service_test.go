package accounts

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/ratelimit"
)

const goodPassword = "correct horse battery"

type fixture struct {
	s     *Service
	store *memStore
	mail  *outbox
	clock *clock
	inv   *invitations
}

func newFixture(t *testing.T, opts ...func(*Deps)) *fixture {
	t.Helper()
	f := &fixture{store: newMemStore(), mail: &outbox{}, clock: &clock{now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}, inv: &invitations{}}
	d := Deps{
		Store: f.store, Limiter: ratelimit.NewMemory(1000), Mail: f.mail, Clock: f.clock, Invitations: f.inv, Go: func(work func()) { work() },
		Settings: Settings{Installation: "Test Studio", EditorURL: "https://studio.example.test/", SelfRegistration: true},
	}
	for _, o := range opts {
		o(&d)
	}
	f.s = New(d)
	return f
}

// status is the HTTP status of a refusal, or 0.
func status(err error) int {
	if e, ok := AsError(err); ok {
		return e.Status
	}
	return 0
}

func wantStatus(t *testing.T, err error, want int) {
	t.Helper()
	if got := status(err); got != want {
		t.Fatalf("err = %v (status %d), want status %d", err, got, want)
	}
}

// signUp creates and confirms an account and returns its session.
func (f *fixture) signUp(t *testing.T, email string) SignedIn {
	t.Helper()
	ctx := context.Background()
	if _, err := f.s.CreateAccount(ctx, "198.51.100.1", NewAccount{Name: majaPerson.Name, Email: email, Password: goodPassword}); err != nil {
		t.Fatalf("create: %v", err)
	}
	m := f.mail.last()
	if m.Kind != "confirm" || m.To != email {
		t.Fatalf("mail = %+v, want a confirmation to %s", m, email)
	}
	c, err := f.s.ConfirmAccount(ctx, tokenIn(m.Body), goodPassword)
	if err != nil || c.SignedIn == nil {
		t.Fatalf("confirm = %+v, %v", c, err)
	}
	return *c.SignedIn
}

func TestCreateConfirmAndSignIn(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	signed := f.signUp(t, majaPerson.Email)
	if !strings.HasPrefix(signed.Token, SessionPrefix) || signed.Person.Email != majaPerson.Email {
		t.Fatalf("signed = %+v", signed)
	}
	if !signed.Expires.Equal(f.clock.Now().Add(SessionLifetime)) {
		t.Errorf("expires %v", signed.Expires)
	}
	v, err := f.s.VerifySession(ctx, signed.Token)
	if err != nil || v.Email != majaPerson.Email || v.Name != majaPerson.Name {
		t.Fatalf("verify = %+v, %v", v, err)
	}
	in, err := f.s.SignIn(ctx, "198.51.100.1", " "+strings.ToUpper(majaPerson.Email)+" ", goodPassword)
	if err != nil || in.Person.ID != signed.Person.ID {
		t.Fatalf("sign in = %+v, %v", in, err)
	}
	if err := f.s.SignOut(ctx, in.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.VerifySession(ctx, in.Token); !errors.Is(err, ErrNoSession) {
		t.Errorf("a signed-out session still verifies: %v", err)
	}
	if _, err := f.s.VerifySession(ctx, signed.Token); err != nil {
		t.Errorf("signing out ended another session: %v", err)
	}
	f.clock.advance(SessionLifetime)
	if _, err := f.s.VerifySession(ctx, signed.Token); !errors.Is(err, ErrNoSession) {
		t.Errorf("an expired session still verifies: %v", err)
	}
	if _, err := f.s.VerifySession(ctx, "not-a-session"); !errors.Is(err, ErrNoSession) {
		t.Errorf("a token without the prefix verifies: %v", err)
	}
	// The mail names the installation and points at Studio with the token in the fragment.
	m := f.mail.sent[0]
	if !strings.Contains(m.Subject, "Test Studio") || !strings.Contains(m.Body, "https://studio.example.test/confirm#") {
		t.Errorf("confirmation mail = %q / %q", m.Subject, m.Body)
	}
}

func TestCreateAccountRefusals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		in    NewAccount
		field string
	}{
		{NewAccount{Name: "", Email: aPerson.Email, Password: goodPassword}, "name"},
		{NewAccount{Name: "A\nB", Email: aPerson.Email, Password: goodPassword}, "name"},
		{NewAccount{Name: majaPerson.Name, Email: aPerson.Email, Password: "elevenchars"}, "password"},
		{NewAccount{Name: majaPerson.Name, Email: aPerson.Email, Password: strings.Repeat("x", MaxPasswordLen+1)}, "password"},
		{NewAccount{Name: majaPerson.Name, Email: "not an address", Password: goodPassword}, "email"},
	} {
		_, err := f.s.CreateAccount(ctx, "198.51.100.1", tc.in)
		e, ok := AsError(err)
		if !ok || e.Status != http.StatusBadRequest || e.Field != tc.field {
			t.Errorf("%+v: err = %v, want a 400 on %s", tc.in, err, tc.field)
		}
	}
	if f.mail.count() != 0 {
		t.Errorf("refused sign-ups sent %d mails", f.mail.count())
	}
}

// An address that has an account gets the same answer and a mail that says so.
func TestCreateAccountForAKnownAddress(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.signUp(t, majaPerson.Email)
	out, err := f.s.CreateAccount(ctx, "198.51.100.1", NewAccount{Name: otherPerson.Name, Email: majaPerson.Email, Password: goodPassword})
	if err != nil || out.SignedIn != nil {
		t.Fatalf("second sign-up = %+v, %v", out, err)
	}
	if m := f.mail.last(); m.Kind != "already_registered" || tokenIn(m.Body) != "" {
		t.Errorf("mail = %+v, want an already-registered mail without a link token", m)
	}
}

func TestSelfRegistrationNeedsMail(t *testing.T) {
	ctx := context.Background()
	off := newFixture(t, func(d *Deps) { d.Settings.SelfRegistration = false })
	_, err := off.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: mPerson.Email, Password: goodPassword})
	wantStatus(t, err, http.StatusForbidden)

	noMail := newFixture(t, func(d *Deps) { d.Mail = nil })
	_, err = noMail.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: mPerson.Email, Password: goodPassword})
	wantStatus(t, err, http.StatusForbidden)
	c := noMail.s.Capabilities()
	if c.Email || c.SelfRegistration || !c.Accounts || c.MinPasswordLen != MinPasswordLen {
		t.Errorf("capabilities without mail = %+v", c)
	}
	for name, err := range map[string]error{
		"resend": noMail.s.ResendConfirmation(ctx, "s", mPerson.Email),
		"link":   noMail.s.RequestSignInLink(ctx, "s", mPerson.Email),
		"forgot": noMail.s.ForgotPassword(ctx, "s", mPerson.Email),
	} {
		if !errors.Is(err, ErrNoMail) {
			t.Errorf("%s without mail = %v", name, err)
		}
	}
}

func TestNoDatabase(t *testing.T) {
	f := newFixture(t, func(d *Deps) { d.Store = nil })
	ctx := context.Background()
	if c := f.s.Capabilities(); c.Accounts || c.Email {
		t.Errorf("capabilities = %+v", c)
	}
	_, err := f.s.CreateAccount(ctx, "s", NewAccount{})
	wantStatus(t, err, http.StatusNotImplemented)
	_, err = f.s.SignIn(ctx, "s", aPerson.Email, goodPassword)
	wantStatus(t, err, http.StatusNotImplemented)
	_, err = f.s.ConfirmAccount(ctx, "x", goodPassword)
	wantStatus(t, err, http.StatusNotImplemented)
	_, err = f.s.ConfirmEmail(ctx, "x")
	wantStatus(t, err, http.StatusNotImplemented)
	wantStatus(t, f.s.SignOut(ctx, "x"), http.StatusNotImplemented)
	_, err = f.s.Account(ctx, uuid.New())
	wantStatus(t, err, http.StatusNotImplemented)
	_, err = f.s.UpdateAccount(ctx, uuid.New(), nil, Change{})
	wantStatus(t, err, http.StatusNotImplemented)
	if _, err := f.s.VerifySession(ctx, SessionPrefix+"x"); !errors.Is(err, ErrNoSession) {
		t.Errorf("verify = %v", err)
	}
}

func TestSignInRefusals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: newcomerPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	// Not confirmed: the right password answers as a wrong one does.
	_, err := f.s.SignIn(ctx, "s", newcomerPerson.Email, goodPassword)
	if !errors.Is(err, ErrCredentials) {
		t.Errorf("unconfirmed sign-in = %v", err)
	}
	_, err = f.s.SignIn(ctx, "s", newcomerPerson.Email, "wrong password!")
	if !errors.Is(err, ErrCredentials) {
		t.Errorf("wrong password = %v", err)
	}
	_, err = f.s.SignIn(ctx, "s", nobodyPerson.Email, goodPassword)
	if !errors.Is(err, ErrCredentials) {
		t.Errorf("unknown address = %v", err)
	}
	// An erased person never signs in.
	signed := f.signUp(t, erasedPerson.Email)
	_ = f.store.update(signed.Person.ID, func(a *Account) error { a.Erased = true; return nil })
	_, err = f.s.SignIn(ctx, "s", erasedPerson.Email, goodPassword)
	if !errors.Is(err, ErrCredentials) {
		t.Errorf("erased sign-in = %v", err)
	}
	if _, err := f.s.VerifySession(ctx, signed.Token); !errors.Is(err, ErrNoSession) {
		t.Errorf("an erased person's session verifies: %v", err)
	}
}

// US-R004: ten wrong passwords for an address, then 429 until the window ends,
// even with the right password; another address is not affected.
func TestSignInThrottle(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.signUp(t, majaPerson.Email)
	for i := range 10 {
		if _, err := f.s.SignIn(ctx, "198.51.100.1", majaPerson.Email, "wrong password!"); !errors.Is(err, ErrCredentials) {
			t.Fatalf("attempt %d = %v", i+1, err)
		}
	}
	_, err := f.s.SignIn(ctx, "198.51.100.1", majaPerson.Email, goodPassword)
	e, ok := AsError(err)
	if !ok || e.Status != http.StatusTooManyRequests || e.RetryAfter <= 0 || e.RetryAfter > 15*time.Minute {
		t.Fatalf("11th attempt = %v", err)
	}
	f.clock.advance(15 * time.Minute)
	if _, err := f.s.SignIn(ctx, "198.51.100.1", majaPerson.Email, goodPassword); err != nil {
		t.Fatalf("after the window = %v", err)
	}
}

func TestSourceThrottle(t *testing.T) {
	f := newFixture(t, func(d *Deps) {
		d.Settings.Limits = Limits{Account: DefaultLimits.Account, Source: ratelimit.Rule{Limit: 2, Window: time.Minute}, Mail: DefaultLimits.Mail}
	})
	ctx := context.Background()
	for range 2 {
		_, _ = f.s.SignIn(ctx, "203.0.113.9", xPerson.Email, "whatever password")
	}
	_, err := f.s.SignIn(ctx, "203.0.113.9", xPerson.Email, "whatever password")
	wantStatus(t, err, http.StatusTooManyRequests)
	_, err = f.s.SignIn(ctx, "203.0.113.10", xPerson.Email, "whatever password")
	wantStatus(t, err, http.StatusUnauthorized)
}

func TestMailThrottle(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for i := range 5 {
		if err := f.s.ForgotPassword(ctx, "s", nobodyPerson.Email); err != nil {
			t.Fatalf("request %d = %v", i+1, err)
		}
	}
	wantStatus(t, f.s.ForgotPassword(ctx, "s", nobodyPerson.Email), http.StatusTooManyRequests)
	if f.mail.count() != 0 {
		t.Errorf("an unknown address got %d mails", f.mail.count())
	}
}

// US-R002: "Send again" ends the earlier link; a used or expired link is 410;
// garbage is 400.
func TestConfirmationLinks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: mPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	first := tokenIn(f.mail.last().Body)
	if err := f.s.ResendConfirmation(ctx, "s", mPerson.Email); err != nil {
		t.Fatal(err)
	}
	second := tokenIn(f.mail.last().Body)
	_, err := f.s.ConfirmAccount(ctx, first, goodPassword)
	wantStatus(t, err, http.StatusGone)
	_, err = f.s.ConfirmAccount(ctx, "garbage", goodPassword)
	wantStatus(t, err, http.StatusBadRequest)
	unknown, _ := newToken()
	_, err = f.s.ConfirmAccount(ctx, unknown, goodPassword)
	wantStatus(t, err, http.StatusBadRequest)
	f.clock.advance(24 * time.Hour)
	_, err = f.s.ConfirmAccount(ctx, second, goodPassword)
	wantStatus(t, err, http.StatusGone)
	// Resend for an address with no account, or a confirmed one, sends nothing.
	n := f.mail.count()
	if err := f.s.ResendConfirmation(ctx, "s", nobodyPerson.Email); err != nil || f.mail.count() != n {
		t.Errorf("resend to an unknown address = %v, %d mails", err, f.mail.count()-n)
	}
	f.signUp(t, donePerson.Email)
	n = f.mail.count()
	if err := f.s.ResendConfirmation(ctx, "s", donePerson.Email); err != nil || f.mail.count() != n {
		t.Errorf("resend to a confirmed account = %v, %d mails", err, f.mail.count()-n)
	}
	wantStatus(t, f.s.ResendConfirmation(ctx, "s", "not an address"), http.StatusBadRequest)
}

// US-R002 AC-7 and AC-8: a confirmation link that no longer works says whether
// it was used (sign in) or expired (send again), and an expired one is enough
// to ask for a new one, which goes to the address the link was sent to.
func TestAConfirmationLinkThatNoLongerWorks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: mPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	first := tokenIn(f.mail.last().Body)
	f.clock.advance(25 * time.Hour)
	_, err := f.s.ConfirmAccount(ctx, first, goodPassword)
	wantCode(t, err, "link_expired")

	n := f.mail.count()
	if err := f.s.ResendConfirmationByLink(ctx, "s", first); err != nil {
		t.Fatal(err)
	}
	if f.mail.count() != n+1 || f.mail.last().To != mPerson.Email || f.mail.last().Kind != "confirm" {
		t.Fatalf("send again = %d mails, last %+v", f.mail.count()-n, f.mail.last())
	}
	second := tokenIn(f.mail.last().Body)
	if _, err := f.s.ConfirmAccount(ctx, second, goodPassword); err != nil {
		t.Fatal(err)
	}
	for _, used := range []string{second, first} { // the account is confirmed: both lead to signing in
		_, err = f.s.ConfirmAccount(ctx, used, goodPassword)
		wantStatus(t, err, http.StatusGone)
		wantCode(t, err, "link_used")
	}

	// A used link sends nothing, and an unknown or malformed one is refused.
	n = f.mail.count()
	if err := f.s.ResendConfirmationByLink(ctx, "s", second); err != nil || f.mail.count() != n {
		t.Errorf("send again for a confirmed account = %v, %d mails", err, f.mail.count()-n)
	}
	unknown, _ := newToken()
	wantCode(t, f.s.ResendConfirmationByLink(ctx, "s", unknown), "link_invalid")
	wantCode(t, f.s.ResendConfirmationByLink(ctx, "s", "garbage"), "link_invalid")
}

// "Send again" over a limit leaves the link it came from working.
func TestSendAgainOverALimitKeepsTheLink(t *testing.T) {
	for name, exhaust := range map[string]func(*fixture) string{
		"mails to the address": func(f *fixture) string {
			for range 4 { // the sign-up mail was the first of five
				_ = f.s.ForgotPassword(context.Background(), "other", mPerson.Email)
			}
			return "s"
		},
		"requests from the source": func(f *fixture) string {
			for range 100 {
				_ = f.s.gate(context.Background(), "busy")
			}
			return "busy"
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: mPerson.Email, Password: goodPassword}); err != nil {
				t.Fatal(err)
			}
			link := tokenIn(f.mail.last().Body)
			wantStatus(t, f.s.ResendConfirmationByLink(ctx, exhaust(f), link), http.StatusTooManyRequests)
			if _, err := f.s.ConfirmAccount(ctx, link, goodPassword); err != nil {
				t.Errorf("the link no longer works: %v", err)
			}
		})
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if e, ok := AsError(err); !ok || e.Code != code {
		t.Errorf("error = %v, want code %s", err, code)
	}
}

// US-R020 AC-3 and AC-5, US-R022: sign-in says whether people may create
// organisations here.
func TestCapabilitiesSayWhoCreatesOrganisations(t *testing.T) {
	for _, open := range []bool{true, false} {
		if c := New(Deps{Settings: Settings{OrganisationCreation: open}}).Capabilities(); c.OrganisationCreation != open {
			t.Errorf("organisationCreation = %t, want %t", c.OrganisationCreation, open)
		}
	}
}

// US-R005: a sign-in link works once within 15 minutes.
func TestSignInLink(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.signUp(t, mPerson.Email)
	if err := f.s.RequestSignInLink(ctx, "s", mPerson.Email); err != nil {
		t.Fatal(err)
	}
	m := f.mail.last()
	if m.Kind != "sign_in" || !strings.Contains(m.Body, "/login/link#") {
		t.Fatalf("mail = %+v", m)
	}
	token := tokenIn(m.Body)
	in, err := f.s.RedeemSignInLink(ctx, token)
	if err != nil || in.Person.Email != mPerson.Email {
		t.Fatalf("redeem = %+v, %v", in, err)
	}
	_, err = f.s.RedeemSignInLink(ctx, token)
	wantStatus(t, err, http.StatusGone)
	if err := f.s.RequestSignInLink(ctx, "s", mPerson.Email); err != nil {
		t.Fatal(err)
	}
	f.clock.advance(15 * time.Minute)
	_, err = f.s.RedeemSignInLink(ctx, tokenIn(f.mail.last().Body))
	wantStatus(t, err, http.StatusGone)
	// A confirmation link is not a sign-in link.
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "N", Email: nPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	_, err = f.s.RedeemSignInLink(ctx, tokenIn(f.mail.last().Body))
	wantStatus(t, err, http.StatusBadRequest)
	// An unconfirmed account asking for a sign-in link gets its confirmation again.
	if err := f.s.RequestSignInLink(ctx, "s", nPerson.Email); err != nil || f.mail.last().Kind != "confirm" {
		t.Errorf("link for an unconfirmed account = %v, %s", err, f.mail.last().Kind)
	}
}

// US-R007: the reset link sets a new password, ends every session, and does
// not confirm an unconfirmed address.
func TestResetPassword(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	signed := f.signUp(t, mPerson.Email)
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword); err != nil {
		t.Fatal(err)
	}
	if err := f.s.ForgotPassword(ctx, "s", mPerson.Email); err != nil {
		t.Fatal(err)
	}
	token := tokenIn(f.mail.last().Body)
	wantStatus(t, f.s.ResetPassword(ctx, token, "short"), http.StatusBadRequest)
	if err := f.s.ResetPassword(ctx, token, "a brand new password"); err != nil {
		t.Fatal(err)
	}
	if n := f.store.live(signed.Person.ID); n != 0 {
		t.Errorf("%d sessions survived the reset", n)
	}
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword); !errors.Is(err, ErrCredentials) {
		t.Errorf("the old password still works: %v", err)
	}
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, "a brand new password"); err != nil {
		t.Errorf("the new password does not work: %v", err)
	}
	wantStatus(t, f.s.ResetPassword(ctx, token, "another new password"), http.StatusGone)

	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "U", Email: uPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.ForgotPassword(ctx, "s", uPerson.Email); err != nil {
		t.Fatal(err)
	}
	if err := f.s.ResetPassword(ctx, tokenIn(f.mail.last().Body), "a brand new password"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SignIn(ctx, "s", uPerson.Email, "a brand new password"); !errors.Is(err, ErrCredentials) {
		t.Errorf("a reset confirmed the address: %v", err)
	}
}

// US-R011: name, address (confirmed at the new address) and password.
func TestUpdateAccount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	signed := f.signUp(t, mPerson.Email)
	other, err := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	id, keep := signed.Person.ID, HashToken(signed.Token)
	str := func(s string) *string { return &s }

	out, err := f.s.UpdateAccount(ctx, id, keep, Change{Name: str("  " + newcomerPerson.Name + "  ")})
	if err != nil || out.Name != newcomerPerson.Name || out.Provider != Issuer {
		t.Fatalf("rename = %+v, %v", out, err)
	}
	_, err = f.s.UpdateAccount(ctx, id, keep, Change{Name: str("")})
	wantStatus(t, err, http.StatusBadRequest)

	// A new address, like a new password, needs the current password.
	_, err = f.s.UpdateAccount(ctx, id, keep, Change{Email: str(newcomerPerson.Email)})
	wantStatus(t, err, http.StatusForbidden)
	_, err = f.s.UpdateAccount(ctx, id, keep, Change{Email: str(newcomerPerson.Email), CurrentPassword: "wrong one!"})
	wantStatus(t, err, http.StatusForbidden)
	out, err = f.s.UpdateAccount(ctx, id, keep, Change{Email: str(strings.ToUpper(newcomerPerson.Email)), CurrentPassword: goodPassword})
	if err != nil || out.PendingEmail != newcomerPerson.Email || out.Email != mPerson.Email {
		t.Fatalf("change address = %+v, %v", out, err)
	}
	if m := f.mail.last(); m.Kind != "email_change" || m.To != newcomerPerson.Email {
		t.Fatalf("mail = %+v", m)
	}
	c, err := f.s.ConfirmEmail(ctx, tokenIn(f.mail.last().Body))
	if err != nil || c.Purpose != PurposeEmailChange || c.SignedIn != nil {
		t.Fatalf("confirm change = %+v, %v", c, err)
	}
	me, _ := f.s.Account(ctx, id)
	if me.Email != newcomerPerson.Email {
		t.Errorf("address after confirm = %s", me.Email)
	}
	// The same address again changes nothing and sends nothing.
	n := f.mail.count()
	if _, err := f.s.UpdateAccount(ctx, id, keep, Change{Email: str(newcomerPerson.Email), CurrentPassword: goodPassword}); err != nil || f.mail.count() != n {
		t.Errorf("same address = %v, %d mails", err, f.mail.count()-n)
	}
	// An address another account took meanwhile is refused at confirmation.
	f.signUp(t, takenPerson.Email)
	if _, err := f.s.UpdateAccount(ctx, id, keep, Change{Email: str(takenPerson.Email), CurrentPassword: goodPassword}); err != nil {
		t.Fatal(err)
	}
	_, err = f.s.ConfirmEmail(ctx, tokenIn(f.mail.last().Body))
	wantStatus(t, err, http.StatusConflict)

	_, err = f.s.UpdateAccount(ctx, id, keep, Change{NewPassword: str("a fresh password"), CurrentPassword: "wrong one!"})
	wantStatus(t, err, http.StatusForbidden)
	_, err = f.s.UpdateAccount(ctx, id, keep, Change{NewPassword: str("short"), CurrentPassword: goodPassword})
	wantStatus(t, err, http.StatusBadRequest)
	if _, err := f.s.UpdateAccount(ctx, id, keep, Change{NewPassword: str("a fresh password"), CurrentPassword: goodPassword, SignOutOthers: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.VerifySession(ctx, other.Token); !errors.Is(err, ErrNoSession) {
		t.Errorf("another session survived signOutOthers: %v", err)
	}
	if _, err := f.s.VerifySession(ctx, signed.Token); err != nil {
		t.Errorf("the caller's own session ended: %v", err)
	}
	_, err = f.s.Account(ctx, uuid.New())
	wantStatus(t, err, http.StatusConflict)
	_, err = f.s.UpdateAccount(ctx, uuid.New(), nil, Change{})
	wantStatus(t, err, http.StatusConflict)
}

func TestAddressChangeNeedsMail(t *testing.T) {
	f := newFixture(t)
	signed := f.signUp(t, mPerson.Email)
	f.s.queue = nil
	e := nPerson.Email
	_, err := f.s.UpdateAccount(context.Background(), signed.Person.ID, nil, Change{Email: &e})
	if !errors.Is(err, ErrNoMail) {
		t.Errorf("address change without mail = %v", err)
	}
}

// US-R008: a person with no account joins from the link: the invited address,
// confirmed, the invitation accepted, signed in.
func TestCreateFromInvitation(t *testing.T) {
	f := newFixture(t, func(d *Deps) { d.Settings.SelfRegistration = false; d.Mail = nil })
	ctx := context.Background()
	token, hash := newToken()
	f.inv.hash = hash
	f.inv.inv = orgs.Invitation{ID: uuid.New(), OrgID: uuid.New(), Email: invitedPerson.Email, OrgRole: "member", Status: "pending"}
	out, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Email: ignoredPerson.Email, Password: goodPassword, Invitation: token})
	if err != nil || out.SignedIn == nil || out.Acceptance == nil {
		t.Fatalf("create from invitation = %+v, %v", out, err)
	}
	if out.SignedIn.Person.Email != invitedPerson.Email || f.inv.acceptBy != out.SignedIn.Person.ID {
		t.Errorf("signed in as %+v, accepted by %s", out.SignedIn.Person, f.inv.acceptBy)
	}
	// The address now has an account: the link holder is told to sign in.
	_, err = f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: token})
	wantStatus(t, err, http.StatusConflict)

	other, _ := newToken()
	_, err = f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: other})
	wantStatus(t, err, http.StatusBadRequest)
	_, err = f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: "garbage"})
	wantStatus(t, err, http.StatusBadRequest)
	for status, want := range map[string]int{"expired": http.StatusGone, "revoked": http.StatusConflict, "accepted": http.StatusConflict} {
		f.inv.inv.Status = status
		_, err = f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: token})
		wantStatus(t, err, want)
	}
	f.inv.err = errors.New("database down")
	if _, err = f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: token}); status(err) != 0 || err == nil {
		t.Errorf("a store failure = %v", err)
	}
	f.inv.err = orgs.ErrConflict
	_, err = f.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: token})
	wantStatus(t, err, http.StatusConflict)
	noInv := newFixture(t, func(d *Deps) { d.Invitations = nil })
	_, err = noInv.s.CreateAccount(ctx, "s", NewAccount{Name: ivyPerson.Name, Password: goodPassword, Invitation: token})
	wantStatus(t, err, http.StatusBadRequest)
}

func TestMailInvitation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	in := orgs.Invitation{Email: xPerson.Email, OrgName: acme.Name, ExpiresAt: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	link, mailed, err := f.s.MailInvitation(ctx, in, "tok", adaPerson.Name)
	if err != nil || !mailed || link != "https://studio.example.test/invite#tok" {
		t.Fatalf("mail invitation = %q, %v, %v", link, mailed, err)
	}
	m := f.mail.last()
	if m.Kind != "invitation" || !strings.Contains(m.Body, adaPerson.Name+" invited you to join "+acme.Name+".") || !strings.Contains(m.Body, "15 December 2026") {
		t.Errorf("mail = %+v", m)
	}
	in.OrgName = ""
	if _, _, err := f.s.MailInvitation(ctx, in, "tok", ""); err != nil || !strings.Contains(f.mail.last().Body, "You are invited to join an organisation.") {
		t.Errorf("anonymous invitation mail = %v, %q", err, f.mail.last().Body)
	}
	f.mail.fail = errors.New("queue down")
	if _, mailed, err := f.s.MailInvitation(ctx, in, "tok", ""); err == nil || mailed {
		t.Errorf("a failed queue = %v, %v", mailed, err)
	}
	f.s.queue = nil
	if link, mailed, err := f.s.MailInvitation(ctx, in, "tok", ""); err != nil || mailed || link == "" {
		t.Errorf("without mail = %q, %v, %v", link, mailed, err)
	}
}

// Invitations count as mails to the address: over the limit none is sent, and
// the inviter gets the link as on an installation without mail (US-R035).
func TestInvitationMailIsLimitedPerAddress(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	in := orgs.Invitation{Email: xPerson.Email, OrgName: acme.Name}
	for i := range DefaultLimits.Mail.Limit {
		if _, mailed, err := f.s.MailInvitation(ctx, in, "tok", ""); err != nil || !mailed {
			t.Fatalf("invitation %d = %v, %v", i+1, mailed, err)
		}
	}
	n := f.mail.count()
	link, mailed, err := f.s.MailInvitation(ctx, in, "tok", "")
	if err != nil || mailed || link != "https://studio.example.test/invite#tok" || f.mail.count() != n {
		t.Errorf("over the limit = %q, %v, %v, %d more mails", link, mailed, err, f.mail.count()-n)
	}
	if err := f.s.mailGate(ctx, in.Email); err != nil {
		t.Errorf("the address's own mail = %v", err)
	}
	in.Email = adaPerson.Email
	if _, mailed, err := f.s.MailInvitation(ctx, in, "tok", ""); err != nil || !mailed {
		t.Errorf("another address = %v, %v", mailed, err)
	}
}

// brokenLimiter cannot say whether a limit is reached.
type brokenLimiter struct{ Limiter }

func (brokenLimiter) Take(context.Context, []byte, ratelimit.Rule, time.Time) (time.Duration, error) {
	return 0, errors.New("limiter down")
}

// A limiter that fails is an error, not a limit that was reached: nothing is
// sent on a guess, and the caller is not told to wait.
func TestALimiterThatFailsIsAnError(t *testing.T) {
	f := newFixture(t, func(d *Deps) { d.Limiter = brokenLimiter{} })
	ctx := context.Background()
	token := strings.Repeat("a", 43)
	link, mailed, invite := f.s.MailInvitation(ctx, orgs.Invitation{Email: xPerson.Email}, "tok", "")
	if mailed || link == "" {
		t.Errorf("invitation = %q, %v", link, mailed)
	}
	_, signIn := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword)
	for name, err := range map[string]error{
		"invite":         invite,
		"sign in":        signIn,
		"resend":         f.s.ResendConfirmation(ctx, "s", mPerson.Email),
		"resend by link": f.s.ResendConfirmationByLink(ctx, "s", token),
		"forgot":         f.s.ForgotPassword(ctx, "s", mPerson.Email),
	} {
		if _, shown := AsError(err); err == nil || shown {
			t.Errorf("%s = %v", name, err)
		}
	}
	if f.mail.count() != 0 {
		t.Errorf("%d mails sent", f.mail.count())
	}
}

func TestStoreFailures(t *testing.T) {
	f := newFixture(t)
	signed := f.signUp(t, mPerson.Email)
	ctx := context.Background()
	boom := errors.New("database down")
	f.store.fail = boom
	str := "x"
	checks := map[string]error{
		"sign in":       func() error { _, err := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword); return err }(),
		"verify":        func() error { _, err := f.s.VerifySession(ctx, signed.Token); return err }(),
		"account":       func() error { _, err := f.s.Account(ctx, signed.Person.ID); return err }(),
		"update":        func() error { _, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{Name: &str}); return err }(),
		"signout":       f.s.SignOut(ctx, signed.Token),
		"confirm":       func() error { tok, _ := newToken(); _, err := f.s.ConfirmAccount(ctx, tok, goodPassword); return err }(),
		"confirm email": func() error { tok, _ := newToken(); _, err := f.s.ConfirmEmail(ctx, tok); return err }(),
	}
	for name, err := range checks {
		if !errors.Is(err, boom) {
			t.Errorf("%s with the store down = %v", name, err)
		}
	}
}

func TestDefaults(t *testing.T) {
	s := New(Deps{})
	if s.cfg.Installation != "Resotone" || s.cfg.Limits != DefaultLimits || s.clock == nil || s.log == nil {
		t.Errorf("defaults = %+v", s.cfg)
	}
}

// A sign-up whose confirmation mail failed can be tried again: the account is
// still pending, takes the new name, and gets a link. The password is the one
// chosen when confirming.
func TestSignUpAgainWhilePending(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.mail.fail = errors.New("queue down")
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "M", Email: mPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	f.mail.fail = nil
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: majaPerson.Name, Email: mPerson.Email, Password: "the second password"}); err != nil {
		t.Fatal(err)
	}
	m := f.mail.last()
	if m.Kind != "confirm" {
		t.Fatalf("mail = %+v, want a confirmation", m)
	}
	c, err := f.s.ConfirmAccount(ctx, tokenIn(m.Body), "the second password")
	if err != nil || c.SignedIn == nil || c.SignedIn.Person.Name != majaPerson.Name {
		t.Fatalf("confirm = %+v, %v", c, err)
	}
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword); !errors.Is(err, ErrCredentials) {
		t.Errorf("the first password still works: %v", err)
	}
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, "the second password"); err != nil {
		t.Errorf("the second password does not work: %v", err)
	}
	// Once confirmed, a sign-up changes nothing.
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: "X", Email: mPerson.Email, Password: "a third password!"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, "the second password"); err != nil {
		t.Errorf("a sign-up for a confirmed account changed its password: %v", err)
	}
}

// A new password, by reset or by change, and a confirmed new address end every
// link mailed before them.
func TestNewPasswordEndsLinks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	signed := f.signUp(t, mPerson.Email)
	str := func(s string) *string { return &s }
	linkFor := func(ask func() error) string {
		t.Helper()
		if err := ask(); err != nil {
			t.Fatal(err)
		}
		return tokenIn(f.mail.last().Body)
	}
	signIn := func() error { return f.s.RequestSignInLink(ctx, "s", mPerson.Email) }
	forgot := func() error { return f.s.ForgotPassword(ctx, "s", mPerson.Email) }

	// A reset ends a sign-in link.
	link, reset := linkFor(signIn), linkFor(forgot)
	if err := f.s.ResetPassword(ctx, reset, "a brand new password"); err != nil {
		t.Fatal(err)
	}
	_, err := f.s.RedeemSignInLink(ctx, link)
	wantStatus(t, err, http.StatusGone)

	// A changed password ends a reset link and a sign-in link. (An hour on,
	// so the mail limit of 5 an hour per address does not refuse.)
	f.clock.advance(time.Hour)
	link, reset = linkFor(signIn), linkFor(forgot)
	move := linkFor(func() error {
		_, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{Email: str(pendingPerson.Email), CurrentPassword: "a brand new password"})
		return err
	})
	if _, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{NewPassword: str("a changed password"), CurrentPassword: "a brand new password"}); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.s.ResetPassword(ctx, reset, "another person's password"), http.StatusGone)
	_, err = f.s.RedeemSignInLink(ctx, link)
	wantStatus(t, err, http.StatusGone)
	_, err = f.s.ConfirmEmail(ctx, move)
	wantStatus(t, err, http.StatusGone)

	// A confirmed address change ends a reset link sent to the old address.
	f.clock.advance(time.Hour)
	reset = linkFor(forgot)
	if _, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{Email: str(newcomerPerson.Email), CurrentPassword: "a changed password"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmEmail(ctx, tokenIn(f.mail.last().Body)); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.s.ResetPassword(ctx, reset, "another person's password"), http.StatusGone)

	// A reset link sent to an address the account no longer has does not
	// work, even if it was never ended.
	stale, _ := newToken()
	if err := f.store.IssueLink(ctx, Link{Person: signed.Person.ID, Purpose: PurposeReset, Hash: HashToken(stale), Email: mPerson.Email, Expires: f.clock.Now().Add(time.Hour)}, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.s.ResetPassword(ctx, stale, "another person's password"), http.StatusGone)
	if _, err := f.s.SignIn(ctx, "s", newcomerPerson.Email, "a changed password"); err != nil {
		t.Errorf("the password changed: %v", err)
	}
	wantStatus(t, f.s.ResetPassword(ctx, "not a token", "a brand new password"), http.StatusBadRequest)
}

// An address change that cannot be mailed stores nothing else either, so the
// same request can be sent again.
func TestUpdateAccountMailsBeforeItStores(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	signed := f.signUp(t, mPerson.Email)
	str := func(s string) *string { return &s }
	change := Change{Name: str(newcomerPerson.Name), Email: str(newcomerPerson.Email), NewPassword: str("a fresh password"), CurrentPassword: goodPassword}
	f.mail.fail = errors.New("queue down")
	_, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, change)
	wantStatus(t, err, http.StatusServiceUnavailable)
	f.mail.fail = nil
	me, _ := f.s.Account(ctx, signed.Person.ID)
	if me.Name != majaPerson.Name {
		t.Errorf("the name changed although the mail failed: %q", me.Name)
	}
	out, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, change)
	if err != nil || out.Name != newcomerPerson.Name || out.PendingEmail != newcomerPerson.Email {
		t.Fatalf("retry = %+v, %v", out, err)
	}
	if _, err := f.s.SignIn(ctx, "s", mPerson.Email, "a fresh password"); err != nil {
		t.Errorf("the new password does not work: %v", err)
	}
	// The new password ended every link but the one of this very change.
	if _, err := f.s.ConfirmEmail(ctx, tokenIn(f.mail.last().Body)); err != nil {
		t.Errorf("the address change asked for with the password = %v", err)
	}
}

// US-R380 AC-6: "My account" says that the mail to the new address could not
// be delivered, for as long as that change waits, and nothing of another's.
func TestMyAccountSaysTheAddressChangeMailFailed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	signed := f.signUp(t, mPerson.Email)
	me := func() Me {
		t.Helper()
		me, err := f.s.Account(ctx, signed.Person.ID)
		if err != nil {
			t.Fatal(err)
		}
		return me
	}
	f.mail.givenUp = map[uuid.UUID]bool{signed.Person.ID: true}
	if got := me(); got.PendingEmail != "" || got.PendingEmailFailed {
		t.Errorf("with no change open = %+v", got)
	}
	f.mail.givenUp = nil
	if _, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{Email: &newcomerPerson.Email, CurrentPassword: goodPassword}); err != nil {
		t.Fatal(err)
	}
	if got := f.mail.last().About; got != signed.Person.ID {
		t.Errorf("the mail is about %s, want the person", got)
	}
	if got := me(); got.PendingEmail != newcomerPerson.Email || got.PendingEmailFailed {
		t.Errorf("while the mail is on its way = %+v", got)
	}
	f.mail.givenUp = map[uuid.UUID]bool{signed.Person.ID: true}
	if got := me(); got.PendingEmail != newcomerPerson.Email || !got.PendingEmailFailed {
		t.Errorf("after the mail was given up = %+v", got)
	}
	f.clock.advance(24 * time.Hour)
	if got := me(); got.PendingEmail != "" || got.PendingEmailFailed {
		t.Errorf("after the link expired = %+v", got)
	}

	for name, broken := range map[string]func(){
		"links": func() { f.store.failOn = map[string]error{"PendingEmail": errors.New("database down")} },
		"queue": func() { f.store.failOn, f.mail.fail = nil, errors.New("database down") },
	} {
		f.clock.advance(-time.Hour)
		broken()
		if _, err := f.s.Account(ctx, signed.Person.ID); err == nil {
			t.Errorf("%s down: my account read as if nothing was wrong", name)
		}
		f.store.failOn, f.mail.fail = nil, nil
	}
}

// Password checks count before they run, so concurrent guesses cannot all get
// in under the limit; a right password gives its count back.
func TestSignInLimitHoldsUnderConcurrency(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.signUp(t, mPerson.Email)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		guesses int
	)
	for range 30 {
		wg.Go(func() {
			_, err := f.s.SignIn(ctx, "s", mPerson.Email, "wrong password!")
			if errors.Is(err, ErrCredentials) {
				mu.Lock()
				guesses++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if guesses != 10 {
		t.Errorf("%d wrong passwords were checked, want the limit of 10", guesses)
	}

	g := newFixture(t)
	g.signUp(t, mPerson.Email)
	for range 9 {
		_, _ = g.s.SignIn(ctx, "s", mPerson.Email, "wrong password!")
	}
	for i := range 5 {
		if _, err := g.s.SignIn(ctx, "s", mPerson.Email, goodPassword); err != nil {
			t.Fatalf("right password %d after 9 wrong ones = %v", i+1, err)
		}
	}
	if _, err := g.s.SignIn(ctx, "s", mPerson.Email, "wrong password!"); !errors.Is(err, ErrCredentials) {
		t.Errorf("the 10th wrong password = %v, want it checked", err)
	}
	_, err := g.s.SignIn(ctx, "s", mPerson.Email, goodPassword)
	wantStatus(t, err, http.StatusTooManyRequests)
}

// A store or limiter that fails part way through a request fails the request.
func TestFailuresPartWay(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("database down")
	str := func(s string) *string { return &s }

	f := newFixture(t)
	signed := f.signUp(t, mPerson.Email)
	if err := f.s.ForgotPassword(ctx, "s", mPerson.Email); err != nil {
		t.Fatal(err)
	}
	token := tokenIn(f.mail.last().Body)
	f.store.failOn = map[string]error{"SetPasswordByLink": boom, "SetPassword": boom}
	if err := f.s.ResetPassword(ctx, token, "a brand new password"); !errors.Is(err, boom) {
		t.Errorf("reset with the store down = %v", err)
	}
	if _, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{NewPassword: str("a fresh password"), CurrentPassword: goodPassword}); !errors.Is(err, boom) {
		t.Errorf("password change with the store down = %v", err)
	}

	// The account read after a confirmation or a sign-in link.
	h := newFixture(t)
	if _, err := h.s.CreateAccount(ctx, "s", NewAccount{Name: "C", Email: cPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	confirm := tokenIn(h.mail.last().Body)
	h.signUp(t, lPerson.Email)
	if err := h.s.RequestSignInLink(ctx, "s", lPerson.Email); err != nil {
		t.Fatal(err)
	}
	link := tokenIn(h.mail.last().Body)
	h.store.failOn = map[string]error{"AccountByID": boom}
	if _, err := h.s.ConfirmAccount(ctx, confirm, goodPassword); !errors.Is(err, boom) {
		t.Errorf("confirm with the store down part way = %v", err)
	}
	if _, err := h.s.RedeemSignInLink(ctx, link); !errors.Is(err, boom) {
		t.Errorf("sign-in link with the store down part way = %v", err)
	}

	g := newFixture(t, func(d *Deps) { d.Limiter = givelessLimiter{ratelimit.NewMemory(1000)} })
	g.signUp(t, mPerson.Email)
	if _, err := g.s.SignIn(ctx, "s", mPerson.Email, goodPassword); err == nil {
		t.Error("a sign-in whose count could not be given back succeeded")
	}
	if err := New(Deps{}).ResetPassword(ctx, "x", "a brand new password"); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("reset without a database = %v", err)
	}
}

// Pre-account hijacking: someone signs up with another person's address and a
// password they know. Whichever way the owner reaches a confirmation link, the
// password chosen there is the account's, and the other one never works.
func TestConfirmingChoosesThePassword(t *testing.T) {
	ctx := context.Background()
	const theirs, mine = "another person's password", "the owner's own password"
	otherSignsUp := func(f *fixture) {
		t.Helper()
		if _, err := f.s.CreateAccount(ctx, "203.0.113.9", NewAccount{Name: otherPerson.Name, Email: ownerPerson.Email, Password: theirs}); err != nil {
			t.Fatal(err)
		}
	}
	confirm := func(f *fixture, token string) SignedIn {
		t.Helper()
		c, err := f.s.ConfirmAccount(ctx, token, mine)
		if err != nil || c.SignedIn == nil {
			t.Fatalf("confirm = %+v, %v", c, err)
		}
		return *c.SignedIn
	}
	owns := func(f *fixture) {
		t.Helper()
		if _, err := f.s.SignIn(ctx, "s", ownerPerson.Email, theirs); !errors.Is(err, ErrCredentials) {
			t.Errorf("another person's password works after the owner confirmed: %v", err)
		}
		if _, err := f.s.SignIn(ctx, "s", ownerPerson.Email, mine); err != nil {
			t.Errorf("the owner's password does not work: %v", err)
		}
	}

	t.Run("another person signs up first, then the owner confirms", func(t *testing.T) {
		f := newFixture(t)
		otherSignsUp(f)
		// The stored password is never usable before confirmation.
		if _, err := f.s.SignIn(ctx, "s", ownerPerson.Email, theirs); !errors.Is(err, ErrCredentials) {
			t.Fatalf("sign-in before confirmation = %v", err)
		}
		confirm(f, tokenIn(f.mail.last().Body))
		owns(f)
	})

	t.Run("another person signs up again between the owner's sign-up and confirmation", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: ownerPerson.Name, Email: ownerPerson.Email, Password: mine}); err != nil {
			t.Fatal(err)
		}
		first := tokenIn(f.mail.last().Body)
		otherSignsUp(f)
		_, err := f.s.ConfirmAccount(ctx, first, mine)
		wantStatus(t, err, http.StatusGone)
		confirm(f, tokenIn(f.mail.last().Body))
		owns(f)
	})

	t.Run("the owner asks for a sign-in link for an unconfirmed address", func(t *testing.T) {
		f := newFixture(t)
		otherSignsUp(f)
		if err := f.s.RequestSignInLink(ctx, "s", ownerPerson.Email); err != nil {
			t.Fatal(err)
		}
		if m := f.mail.last(); m.Kind != "confirm" {
			t.Fatalf("mail = %+v, want a confirmation", m)
		}
		confirm(f, tokenIn(f.mail.last().Body))
		owns(f)
	})

	t.Run("confirming ends every other link and session, and needs a good password", func(t *testing.T) {
		f := newFixture(t)
		otherSignsUp(f)
		token := tokenIn(f.mail.last().Body)
		if err := f.s.ForgotPassword(ctx, "s", ownerPerson.Email); err != nil {
			t.Fatal(err)
		}
		reset := tokenIn(f.mail.last().Body)
		_, err := f.s.ConfirmAccount(ctx, token, "short")
		wantStatus(t, err, http.StatusBadRequest)
		signed := confirm(f, token)
		wantStatus(t, f.s.ResetPassword(ctx, reset, theirs), http.StatusGone)
		if n := f.store.live(signed.Person.ID); n != 1 {
			t.Errorf("%d sessions after confirming, want the new one", n)
		}
		// An address change link is not a confirmation link, and the other
		// way round.
		_, err = f.s.ConfirmEmail(ctx, token)
		wantStatus(t, err, http.StatusBadRequest)
		owns(f)
	})
}

// senderFunc is a mail server as a function.
type senderFunc func(mail.Message) error

func (f senderFunc) Send(_ context.Context, m mail.Message) error { return f(m) }

// US-R380 AC-4: the operator's test mail goes out now, not through the queue,
// under the address's own mail limit; one that failed does not use the limit up.
func TestOperatorCheckMail(t *testing.T) {
	limits := DefaultLimits
	limits.Mail.Limit = 2
	f := newFixture(t, func(d *Deps) { d.Settings.Limits = limits })
	ctx := context.Background()
	var got []mail.Message
	works := senderFunc(func(m mail.Message) error { got = append(got, m); return nil })
	refused := errors.New("mail: auth: 535")
	fails := senderFunc(func(mail.Message) error { return refused })

	for range 3 {
		if err := f.s.OperatorCheckMail(ctx, fails, mPerson.Email); !errors.Is(err, refused) {
			t.Fatalf("a server that refuses = %v", err)
		}
	}
	for range 2 {
		if err := f.s.OperatorCheckMail(ctx, works, strings.ToUpper(mPerson.Email)); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || got[0].To != mPerson.Email || got[0].Valid() != nil || strings.Contains(got[0].Body, "#") {
		t.Errorf("sent %+v", got)
	}
	wantStatus(t, f.s.OperatorCheckMail(ctx, works, mPerson.Email), http.StatusTooManyRequests)
	wantStatus(t, f.s.OperatorCheckMail(ctx, works, "not an address"), http.StatusBadRequest)
	if len(got) != 2 || f.mail.count() != 0 {
		t.Errorf("%d sent, %d queued", len(got), f.mail.count())
	}
}

// US-R073 AC-9: the operator's link is the one "Forgot password" mails, and no
// mail is sent, with a mail server or without. A person with an app still gives
// a code.
func TestOperatorPasswordLink(t *testing.T) {
	ctx := context.Background()
	const fresh = "a brand new password"
	for name, opt := range map[string]func(*Deps){
		"with mail":    func(*Deps) {},
		"without mail": func(d *Deps) { d.Mail = nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, opt)
			now := f.clock.Now()
			id := uuid.New()
			if err := f.store.CreateAccount(ctx, Account{ID: id, Name: mPerson.Name, Email: mPerson.Email, PasswordHash: HashPassword(goodPassword), ConfirmedAt: &now}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.SignIn(ctx, "s", mPerson.Email, goodPassword); err != nil {
				t.Fatal(err)
			}
			link := func() string {
				t.Helper()
				l, err := f.s.OperatorPasswordLink(ctx, strings.ToUpper(mPerson.Email))
				token, ok := strings.CutPrefix(l.URL, "https://studio.example.test/reset-password#")
				if err != nil || !ok || l.Person != id || !l.Expires.Equal(f.clock.Now().Add(time.Hour)) {
					t.Fatalf("link = %+v, %v", l, err)
				}
				return token
			}
			first, second := link(), link()
			wantStatus(t, f.s.ResetPassword(ctx, first, fresh), http.StatusGone)
			if f.store.live(id) != 1 {
				t.Error("making a link ended the session")
			}
			if err := f.s.ResetPassword(ctx, second, fresh); err != nil {
				t.Fatal(err)
			}
			wantStatus(t, f.s.ResetPassword(ctx, second, fresh), http.StatusGone)
			if a, _ := f.store.AccountByID(ctx, id); f.store.live(id) != 0 || a.RecoveredAt == nil {
				t.Errorf("after the reset: %d live sessions, recovered at %v", f.store.live(id), a.RecoveredAt)
			}
			if _, err := f.s.SignIn(ctx, "s", mPerson.Email, fresh); err != nil {
				t.Errorf("the new password = %v", err)
			}
			late := link()
			f.clock.advance(time.Hour)
			wantStatus(t, f.s.ResetPassword(ctx, late, goodPassword), http.StatusGone)
			if f.mail.count() != 0 {
				t.Errorf("%d mails queued", f.mail.count())
			}
		})
	}

	f := newAppFixture(t)
	l, err := f.s.OperatorPasswordLink(ctx, majaPerson.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.ResetPassword(ctx, l.URL[strings.Index(l.URL, "#")+1:], fresh); err != nil {
		t.Fatal(err)
	}
	if e, err := f.s.SignIn(ctx, "s", majaPerson.Email, fresh); err != nil || e.SignedIn != nil || e.SecondStep == nil {
		t.Errorf("signing in with an app after the reset = %+v, %v", e, err)
	}
}

// US-R073 AC-9: nobody who could not sign in afterwards gets a link.
func TestOperatorPasswordLinkRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	link := func(email string) error { _, err := f.s.OperatorPasswordLink(ctx, email); return err }
	wantStatus(t, link("no address"), http.StatusBadRequest)
	if err := link(nobodyPerson.Email); !errors.Is(err, errNoAccount) {
		t.Errorf("nobody = %v", err)
	}
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: uPerson.Name, Email: uPerson.Email, Password: goodPassword}); err != nil {
		t.Fatal(err)
	}
	if err := link(uPerson.Email); !errors.Is(err, ErrUnconfirmed) {
		t.Errorf("unconfirmed = %v", err)
	}
	signed := f.signUp(t, erasedPerson.Email)
	_ = f.store.update(signed.Person.ID, func(a *Account) error { a.Erased = true; return nil })
	if err := link(erasedPerson.Email); !errors.Is(err, errNoAccount) {
		t.Errorf("erased = %v", err)
	}
	f.signUp(t, mPerson.Email)
	boom := errors.New("database down")
	for _, op := range []string{"AccountByEmail", "IssueLink"} {
		f.store.failOn = map[string]error{op: boom}
		if err := link(mPerson.Email); !errors.Is(err, boom) {
			t.Errorf("%s down = %v", op, err)
		}
	}
	if _, err := New(Deps{}).OperatorPasswordLink(ctx, mPerson.Email); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("without a database = %v", err)
	}
}
