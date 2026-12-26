package accounts

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"

	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/secret"
)

// codeAt is what an app with this secret shows at a time.
func codeAt(t *testing.T, appSecret string, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCode(appSecret, at)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func testSealer(t *testing.T, key string) *secret.Sealer {
	t.Helper()
	s, err := secret.NewSealer(strings.Repeat(key, secret.MinKeyLen), AppCodeKeyPurpose)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const here = "198.51.100.1"

// appFixture is a person with an app.
type appFixture struct {
	*fixture
	t        *testing.T
	logs     *bytes.Buffer
	me       SignedIn
	secret   string
	recovery []string
}

func newAppFixture(t *testing.T, opts ...func(*Deps)) *appFixture {
	t.Helper()
	f := &appFixture{t: t, logs: &bytes.Buffer{}}
	f.fixture = newFixture(t, append([]func(*Deps){func(d *Deps) {
		d.AppCodes = testSealer(t, "k")
		d.Logger = slog.New(slog.NewTextHandler(f.logs, nil))
	}}, opts...)...)
	f.me = f.signUp(t, majaPerson.Email)
	f.setUp("")
	return f
}

// setUp sets up an app in the session f.me, giving code for the one before it.
func (f *appFixture) setUp(code string) {
	f.t.Helper()
	ctx := context.Background()
	e, err := f.s.StartAppSetup(ctx, here, f.me.Person.ID, HashToken(f.me.Token), Reauth{CurrentPassword: goodPassword, Code: code})
	if err != nil {
		f.t.Fatalf("start: %v", err)
	}
	r, err := f.s.FinishAppSetup(ctx, here, f.me.Person.ID, HashToken(f.me.Token), codeAt(f.t, e.Secret, f.clock.Now()))
	if err != nil {
		f.t.Fatalf("finish: %v", err)
	}
	f.secret, f.recovery = e.Secret, r.Codes
}

// next is the app's code half a minute on, so not one that was used.
func (f *appFixture) next() string {
	f.clock.advance(codePeriod * time.Second)
	return codeAt(f.t, f.secret, f.clock.Now())
}

// wrong is six digits that are no code of now.
func (f *appFixture) wrong() string {
	for _, c := range []string{"000000", "111111", "222222", "333333"} {
		if _, ok, _ := codeStep(f.secret, c, f.clock.Now()); !ok {
			return c
		}
	}
	f.t.Fatal("no wrong code")
	return ""
}

func (f *appFixture) signInPending() PendingSignIn {
	f.t.Helper()
	e, err := f.s.SignIn(context.Background(), here, majaPerson.Email, goodPassword)
	if err != nil || e.SecondStep == nil || e.SignedIn != nil {
		f.t.Fatalf("sign in = %+v, %v; want a sign-in that needs a code", e, err)
	}
	return *e.SecondStep
}

func (f *appFixture) used(token string) bool {
	f.t.Helper()
	v, err := f.s.VerifySession(context.Background(), token)
	if err != nil {
		f.t.Fatalf("verify: %v", err)
	}
	return v.SecondStep
}

// US-R016 AC-1: an app counts only after a code from it.
func TestSettingUpAnApp(t *testing.T) {
	f := newFixture(t, func(d *Deps) { d.AppCodes = testSealer(t, "k") })
	ctx := context.Background()
	me := f.signUp(t, majaPerson.Email)
	session, id := HashToken(me.Token), me.Person.ID
	other, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartAppSetup(ctx, here, id, session, Reauth{CurrentPassword: "not the password"}); !errors.Is(err, ErrCurrentPassword) {
		t.Fatalf("with a wrong password = %v", err)
	}
	e, err := f.s.StartAppSetup(ctx, here, id, session, Reauth{CurrentPassword: goodPassword})
	if err != nil || !strings.Contains(e.URI, "issuer=Test%20Studio") {
		t.Fatalf("start = %v, %v", e.URI, err)
	}
	if bytes.Contains(f.store.steps.setups[id].Secret, []byte(e.Secret)) {
		t.Error("the secret is stored as it is")
	}
	// Nothing counts yet.
	if a, _ := f.s.Account(ctx, id); a.App.SetUp || !a.App.Available {
		t.Errorf("before the code: %+v", a.App)
	}
	if in, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword); err != nil || in.SignedIn == nil {
		t.Errorf("before the code a sign-in = %+v, %v", in, err)
	}
	good := codeAt(t, e.Secret, f.clock.Now())
	for name, code := range map[string]string{"empty": "", "wrong": codeAt(t, newAppSecret(), f.clock.Now()), "not digits": "abcdef"} {
		if _, err := f.s.FinishAppSetup(ctx, here, id, session, code); !errors.Is(err, ErrCode) {
			t.Errorf("%s code = %v", name, err)
		}
	}
	if _, err := f.s.FinishAppSetup(ctx, here, id, HashToken(other.Token), good); !errors.Is(err, ErrSetupExpired) {
		t.Errorf("from another session = %v", err)
	}
	r, err := f.s.FinishAppSetup(ctx, here, id, session, good)
	if err != nil || len(r.Codes) != 10 {
		t.Fatalf("finish = %d codes, %v", len(r.Codes), err)
	}
	a, err := f.s.Account(ctx, id)
	if err != nil || !a.App.SetUp || a.App.RecoveryCodesLeft != 10 || a.App.Since == nil {
		t.Errorf("after the code: %+v, %v", a.App, err)
	}
	// AC-10: every other session ended; this one has the step.
	if f.store.live(id) != 1 {
		t.Errorf("%d live sessions, want this one only", f.store.live(id))
	}
	if v, err := f.s.VerifySession(ctx, me.Token); err != nil || !v.SecondStep {
		t.Errorf("this session = %+v, %v", v, err)
	}
	if _, err := f.s.FinishAppSetup(ctx, here, id, session, good); !errors.Is(err, ErrSetupExpired) {
		t.Errorf("finishing twice = %v", err)
	}
	// The code that confirmed the app is a used one.
	pending, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.FinishSignIn(ctx, here, pending.SecondStep.Token, good); !errors.Is(err, ErrCode) {
		t.Errorf("signing in with the code that confirmed the app = %v", err)
	}
}

func TestAnAppSetupExpires(t *testing.T) {
	f := newFixture(t, func(d *Deps) { d.AppCodes = testSealer(t, "k") })
	me := f.signUp(t, majaPerson.Email)
	e, err := f.s.StartAppSetup(context.Background(), here, me.Person.ID, HashToken(me.Token), Reauth{CurrentPassword: goodPassword})
	if err != nil {
		t.Fatal(err)
	}
	f.clock.advance(AppSetupLifetime)
	if _, err := f.s.FinishAppSetup(context.Background(), here, me.Person.ID, HashToken(me.Token), codeAt(t, e.Secret, f.clock.Now())); !errors.Is(err, ErrSetupExpired) {
		t.Errorf("after %s = %v", AppSetupLifetime, err)
	}
}

// US-R016 AC-3: each way an account gets a session gives a half-finished
// sign-in instead, once there is an app. These are all of them: a password
// reset and a confirmed address change start no session.
func TestEveryWayInNeedsTheCode(t *testing.T) {
	ctx := context.Background()
	for name, enter := range map[string]func(f *appFixture) (*SignedIn, *PendingSignIn, error){
		"password": func(f *appFixture) (*SignedIn, *PendingSignIn, error) {
			e, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword)
			return e.SignedIn, e.SecondStep, err
		},
		"mailed link": func(f *appFixture) (*SignedIn, *PendingSignIn, error) {
			if err := f.s.RequestSignInLink(ctx, here, majaPerson.Email); err != nil {
				return nil, nil, err
			}
			e, err := f.s.RedeemSignInLink(ctx, tokenIn(f.mail.last().Body))
			return e.SignedIn, e.SecondStep, err
		},
		"password after a reset": func(f *appFixture) (*SignedIn, *PendingSignIn, error) {
			f.reset(f.t, majaPerson.Email, "a whole new password")
			e, err := f.s.SignIn(ctx, here, majaPerson.Email, "a whole new password")
			return e.SignedIn, e.SecondStep, err
		},
		// No account with an app is unconfirmed today. If one ever is, its
		// confirmation link is no way around the code either.
		"confirming the address": func(f *appFixture) (*SignedIn, *PendingSignIn, error) {
			if err := f.store.update(f.me.Person.ID, func(a *Account) error { a.ConfirmedAt = nil; return nil }); err != nil {
				return nil, nil, err
			}
			if err := f.s.ResendConfirmation(ctx, here, majaPerson.Email); err != nil {
				return nil, nil, err
			}
			c, err := f.s.ConfirmAccount(ctx, tokenIn(f.mail.last().Body), goodPassword)
			return c.SignedIn, c.SecondStep, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAppFixture(t)
			before := len(f.store.sessions)
			session, pending, err := enter(f)
			if err != nil || session != nil || pending == nil || len(f.store.sessions) != before {
				t.Fatalf("session %v, pending %v, %v; %d sessions made", session, pending, err, len(f.store.sessions)-before)
			}
			if _, err := f.s.VerifySession(ctx, pending.Token); !errors.Is(err, ErrNoSession) {
				t.Errorf("the half-finished sign-in is a session: %v", err)
			}
			if !pending.Expires.Equal(f.clock.Now().Add(ChallengeLifetime)) {
				t.Errorf("expires %v", pending.Expires)
			}
			signed, err := f.s.FinishSignIn(ctx, here, pending.Token, f.next())
			if err != nil || signed.Person.ID != f.me.Person.ID || !f.used(signed.Token) {
				t.Errorf("with the code = %+v, %v", signed, err)
			}
			if _, err := f.s.FinishSignIn(ctx, here, pending.Token, f.next()); !errors.Is(err, ErrChallengeExpired) {
				t.Errorf("finishing twice = %v", err)
			}
		})
	}
}

func TestHalfFinishedSignInsEnd(t *testing.T) {
	ctx := context.Background()
	for name, end := range map[string]func(f *appFixture) error{
		"time": func(f *appFixture) error { f.clock.advance(ChallengeLifetime); return nil },
		"a new password": func(f *appFixture) error {
			pw := "a whole new password"
			_, err := f.s.UpdateAccount(ctx, f.me.Person.ID, HashToken(f.me.Token), Change{NewPassword: &pw, CurrentPassword: goodPassword})
			return err
		},
		"a reset":       func(f *appFixture) error { f.reset(f.t, majaPerson.Email, "a whole new password"); return nil },
		"a new address": func(f *appFixture) error { return f.store.SetEmail(ctx, f.me.Person.ID, aPerson.Email, f.clock.Now()) },
		"another app":   func(f *appFixture) error { f.setUp(f.next()); return nil },
		"no app":        func(f *appFixture) error { _, err := f.s.OperatorRemoveApp(ctx, majaPerson.Email); return err },
		"erasing": func(f *appFixture) error {
			return f.store.update(f.me.Person.ID, func(a *Account) error { a.Erased = true; return nil })
		},
		"not confirmed": func(f *appFixture) error {
			return f.store.update(f.me.Person.ID, func(a *Account) error { a.ConfirmedAt = nil; return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAppFixture(t)
			pending := f.signInPending()
			if err := end(f); err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.FinishSignIn(ctx, here, pending.Token, f.next()); !errors.Is(err, ErrChallengeExpired) {
				t.Errorf("finishing = %v", err)
			}
		})
	}
	f := newAppFixture(t)
	for _, bad := range []string{"", "x", ChallengePrefix, f.me.Token, ChallengePrefix + strings.TrimPrefix(f.me.Token, SessionPrefix)} {
		if _, err := f.s.FinishSignIn(ctx, here, bad, f.next()); !errors.Is(err, ErrChallengeExpired) {
			t.Errorf("token %q = %v", bad, err)
		}
	}
}

// US-R016 AC-4: a code works once, also when it arrives twice at the same time.
func TestACodeWorksOnce(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	for name, code := range map[string]string{"app": f.next(), "recovery": f.recovery[0]} {
		const tries = 5
		tokens := make([]string, tries)
		for i := range tokens {
			tokens[i] = f.signInPending().Token
		}
		var (
			wg sync.WaitGroup
			mu sync.Mutex
			in int
		)
		for _, token := range tokens {
			wg.Go(func() {
				if _, err := f.s.FinishSignIn(ctx, here, token, code); err == nil {
					mu.Lock()
					in++
					mu.Unlock()
				} else if !errors.Is(err, ErrCode) {
					t.Errorf("%s: %v", name, err)
				}
			})
		}
		wg.Wait()
		if in != 1 {
			t.Errorf("%s: one code let %d in", name, in)
		}
	}
	// A code from before the newest used one does not work either.
	early := codeAt(t, f.secret, f.clock.Now().Add(-codePeriod*time.Second))
	if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, early); !errors.Is(err, ErrCode) {
		t.Errorf("an earlier code = %v", err)
	}
	if a, _ := f.s.Account(ctx, f.me.Person.ID); a.App.RecoveryCodesLeft != 9 {
		t.Errorf("%d recovery codes left, want 9", a.App.RecoveryCodesLeft)
	}
}

// US-R016 AC-4: wrong codes are counted per person. Starting over, and the
// right password in between, change nothing; time does.
func TestWrongCodesAreLimited(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t, func(d *Deps) {
		d.Settings.Limits = DefaultLimits
		d.Settings.Limits.Account.Limit = 3
	})
	for i := range 3 {
		if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.wrong()); !errors.Is(err, ErrCode) {
			t.Fatalf("wrong code %d = %v", i+1, err)
		}
	}
	pending := f.signInPending()
	for name, code := range map[string]string{"right": codeAt(t, f.secret, f.clock.Now().Add(codePeriod*time.Second)), "recovery": f.recovery[0]} {
		_, err := f.s.FinishSignIn(ctx, "203.0.113.9", pending.Token, code)
		if e, ok := AsError(err); !ok || e.Status != http.StatusTooManyRequests || e.RetryAfter <= 0 {
			t.Errorf("%s code over the limit = %v", name, err)
		}
	}
	id, session := f.me.Person.ID, HashToken(f.me.Token)
	wantStatus(t, f.s.ConfirmStep(ctx, here, id, session, f.recovery[0]), http.StatusTooManyRequests)
	wantStatus(t, f.s.RemoveApp(ctx, here, id, session, Reauth{CurrentPassword: goodPassword, Code: f.recovery[0]}), http.StatusTooManyRequests)
	f.clock.advance(DefaultLimits.Account.Window)
	for range 5 { // right codes give their count back
		if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.next()); err != nil {
			t.Fatalf("a right code after the window = %v", err)
		}
	}
}

func TestCodesAreLimitedPerSourceAddress(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t, func(d *Deps) {
		d.Settings.Limits = DefaultLimits
		d.Settings.Limits.Source.Limit = 5
	})
	id, session := f.me.Person.ID, HashToken(f.me.Token)
	re := Reauth{CurrentPassword: goodPassword, Code: "000000"}
	const flood = "203.0.113.50"
	for range 5 {
		_, _ = f.s.FinishSignIn(ctx, flood, "x", "")
	}
	for name, try := range map[string]func() error{
		"finish":   func() error { _, err := f.s.FinishSignIn(ctx, flood, "x", ""); return err },
		"start":    func() error { _, err := f.s.StartAppSetup(ctx, flood, id, session, re); return err },
		"confirm":  func() error { _, err := f.s.FinishAppSetup(ctx, flood, id, session, ""); return err },
		"remove":   func() error { return f.s.RemoveApp(ctx, flood, id, session, re) },
		"recovery": func() error { _, err := f.s.NewRecoveryCodes(ctx, flood, id, re); return err },
		"step":     func() error { return f.s.ConfirmStep(ctx, flood, id, session, "") },
	} {
		if err := try(); status(err) != http.StatusTooManyRequests {
			t.Errorf("%s = %v", name, err)
		}
	}
}

// US-R016 AC-4: nobody learns of the app before the password is right.
func TestAWrongPasswordSaysNothingOfTheApp(t *testing.T) {
	answer := func(email string) (int, string) {
		f := newAppFixture(t)
		api := &API{Service: f.s}
		w := post(api.SignIn, `{"email":"`+email+`","password":"not the password"}`)
		return w.Code, headerText(w.Header()) + w.Body.String()
	}
	with, withBody := answer(majaPerson.Email)
	without, withoutBody := answer(nobodyPerson.Email)
	if with != http.StatusUnauthorized || with != without || withBody != withoutBody {
		t.Errorf("with an app %d %s, no account %d %s", with, withBody, without, withoutBody)
	}
}

// US-R016 AC-1: replacing asks for a code of the old app, which works until
// the new one is confirmed.
func TestReplacingAnApp(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	id, session := f.me.Person.ID, HashToken(f.me.Token)
	oldSecret, oldRecovery := f.secret, f.recovery
	for name, code := range map[string]string{"no": "", "a wrong": f.wrong(), "another person's kind of": "0000-0000-0000-0000"} {
		if _, err := f.s.StartAppSetup(ctx, here, id, session, Reauth{CurrentPassword: goodPassword, Code: code}); !errors.Is(err, ErrCode) {
			t.Errorf("with %s code = %v", name, err)
		}
	}
	if _, err := f.s.StartAppSetup(ctx, here, id, session, Reauth{CurrentPassword: goodPassword, Code: f.next()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.next()); err != nil {
		t.Errorf("the old app before the new one is confirmed = %v", err)
	}
	f.setUp(oldRecovery[0]) // a recovery code will do
	if f.mail.last().Kind != string(mailAppReplaced) {
		t.Errorf("mail = %q", f.mail.last().Kind)
	}
	if f.store.live(id) != 1 {
		t.Errorf("%d live sessions", f.store.live(id))
	}
	token := f.signInPending().Token
	f.clock.advance(codePeriod * time.Second)
	for name, code := range map[string]string{"app": codeAt(t, oldSecret, f.clock.Now()), "recovery code": oldRecovery[1]} {
		if _, err := f.s.FinishSignIn(ctx, here, token, code); !errors.Is(err, ErrCode) {
			t.Errorf("the old %s = %v", name, err)
		}
	}
	if _, err := f.s.FinishSignIn(ctx, here, token, f.next()); err != nil {
		t.Errorf("the new app = %v", err)
	}
}

func TestRemovingAnApp(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	id, session := f.me.Person.ID, HashToken(f.me.Token)
	if err := f.s.RemoveApp(ctx, here, id, session, Reauth{CurrentPassword: "wrong", Code: f.next()}); !errors.Is(err, ErrCurrentPassword) {
		t.Errorf("wrong password = %v", err)
	}
	if err := f.s.RemoveApp(ctx, here, id, session, Reauth{CurrentPassword: goodPassword, Code: f.wrong()}); !errors.Is(err, ErrCode) {
		t.Errorf("wrong code = %v", err)
	}
	if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.next()); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RemoveApp(ctx, here, id, session, Reauth{CurrentPassword: goodPassword, Code: f.next()}); err != nil {
		t.Fatal(err)
	}
	if f.used(f.me.Token) || f.store.live(id) != 1 {
		t.Errorf("this session has the step %v, %d live", f.used(f.me.Token), f.store.live(id))
	}
	if e, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword); err != nil || e.SignedIn == nil {
		t.Errorf("sign in without an app = %+v, %v", e, err)
	}
	if err := f.s.RemoveApp(ctx, here, id, session, Reauth{CurrentPassword: goodPassword, Code: f.recovery[0]}); !errors.Is(err, ErrNoApp) {
		t.Errorf("removing twice = %v", err)
	}
	if err := f.s.ConfirmStep(ctx, here, id, session, f.recovery[0]); !errors.Is(err, ErrNoApp) {
		t.Errorf("a code without an app = %v", err)
	}
}

// US-R016 AC-2: new codes end the old ones, and leave sessions alone.
func TestNewRecoveryCodes(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	r, err := f.s.NewRecoveryCodes(ctx, here, f.me.Person.ID, Reauth{CurrentPassword: goodPassword, Code: f.next()})
	if err != nil || len(r.Codes) != 10 || f.mail.last().Kind != string(mailRecoveryNew) {
		t.Fatalf("new codes = %d, %v, mail %q", len(r.Codes), err, f.mail.last().Kind)
	}
	if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.recovery[0]); !errors.Is(err, ErrCode) {
		t.Errorf("an old code = %v", err)
	}
	if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, r.Codes[3]); err != nil || f.mail.last().Kind != string(mailRecoveryUsed) {
		t.Errorf("a new code = %v, mail %q", err, f.mail.last().Kind)
	}
	if _, err := f.s.NewRecoveryCodes(ctx, here, f.me.Person.ID, Reauth{CurrentPassword: goodPassword}); !errors.Is(err, ErrCode) {
		t.Errorf("without a code = %v", err)
	}
}

// US-R016 AC-7: a session from before the step counts after a code in it.
func TestConfirmingTheStepInASession(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	signed, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.next())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range f.store.sessions { // as if it began before the app
		s.StepAt = nil
	}
	if f.used(signed.Token) {
		t.Fatal("control: the step counts already")
	}
	id, session := signed.Person.ID, HashToken(signed.Token)
	if err := f.s.ConfirmStep(ctx, here, id, session, f.wrong()); !errors.Is(err, ErrCode) || f.used(signed.Token) {
		t.Errorf("a wrong code = %v", err)
	}
	if err := f.s.ConfirmStep(ctx, here, id, session, f.next()); err != nil || !f.used(signed.Token) || f.used(f.me.Token) {
		t.Errorf("the code = %v; here %v, in the other session %v", err, f.used(signed.Token), f.used(f.me.Token))
	}
}

// US-R016 AC-6: the mailbox alone does not give the step at once, and neither
// does a new address. A code ends the wait.
func TestTheWaitAfterARecovery(t *testing.T) {
	ctx := context.Background()
	const fresh = "a whole new password"
	for name, recover := range map[string]func(f *fixture, id uuid.UUID) string{
		"reset": func(f *fixture, _ uuid.UUID) string { f.reset(t, majaPerson.Email, fresh); return fresh },
		"address": func(f *fixture, id uuid.UUID) string {
			to := aPerson.Email
			if _, err := f.s.UpdateAccount(ctx, id, nil, Change{Email: &to, CurrentPassword: goodPassword}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.ConfirmEmail(ctx, tokenIn(f.mail.last().Body)); err != nil {
				t.Fatal(err)
			}
			return goodPassword
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, func(d *Deps) { d.AppCodes = testSealer(t, "k") })
			id := f.signUp(t, majaPerson.Email).Person.ID
			pw := recover(f, id)
			from := f.clock.Now().Add(RecoveryWait)
			me, err := f.s.Account(ctx, id)
			if err != nil || me.App.WaitUntil == nil || !me.App.WaitUntil.Equal(from) {
				t.Fatalf("my account says %+v, %v; want until %v", me.App, err, from)
			}
			start := func() error {
				_, err := f.s.StartAppSetup(ctx, here, id, []byte("s"), Reauth{CurrentPassword: pw})
				return err
			}
			f.clock.advance(RecoveryWait - time.Second)
			e, ok := AsError(start())
			if !ok || e.Code != "app_wait" || e.RetryAfter != time.Second {
				t.Errorf("a second before = %v", e)
			}
			f.clock.advance(time.Second)
			if err := start(); err != nil {
				t.Errorf("after the wait = %v", err)
			}
		})
	}
	t.Run("with an app", func(t *testing.T) {
		f := newAppFixture(t)
		f.reset(t, majaPerson.Email, goodPassword+"!")
		if a, _ := f.s.Account(ctx, f.me.Person.ID); !a.App.SetUp || a.App.WaitUntil != nil {
			t.Errorf("a reset left %+v", a.App)
		}
		e, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword+"!")
		if err != nil {
			t.Fatal(err)
		}
		signed, err := f.s.FinishSignIn(ctx, here, e.SecondStep.Token, f.recovery[0])
		if err != nil {
			t.Fatal(err)
		}
		in := Reauth{CurrentPassword: goodPassword + "!"}
		if err := f.s.RemoveApp(ctx, here, signed.Person.ID, HashToken(signed.Token), in); !errors.Is(err, ErrCode) {
			t.Errorf("removing without a code = %v", err)
		}
		in.Code = f.next()
		if err := f.s.RemoveApp(ctx, here, signed.Person.ID, HashToken(signed.Token), in); err != nil {
			t.Fatal(err)
		}
		// They proved it was them, so they need not wait.
		if _, err := f.s.StartAppSetup(ctx, here, signed.Person.ID, HashToken(signed.Token), Reauth{CurrentPassword: in.CurrentPassword}); err != nil {
			t.Errorf("setting up again = %v", err)
		}
	})
}

// US-R016 AC-5: nothing about the step reaches the log or a mail.
func TestNoSecretOrCodeIsLoggedOrMailed(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	bad, good := f.wrong(), f.next()
	pending := f.signInPending()
	_, _ = f.s.FinishSignIn(ctx, here, pending.Token, bad)
	if _, err := f.s.FinishSignIn(ctx, here, pending.Token, good); err != nil {
		t.Fatal(err)
	}
	again := f.signInPending()
	if _, err := f.s.FinishSignIn(ctx, here, again.Token, f.recovery[0]); err != nil {
		t.Fatal(err)
	}
	seen := f.logs.String()
	for _, m := range f.mail.sent {
		seen += m.Subject + m.Body
	}
	for _, want := range []string{"auth.signin.code_needed", "auth.code.failed", "auth.recovery_code.used", "account.app_set_up"} {
		if !strings.Contains(seen, want) {
			t.Errorf("the log lacks %s", want)
		}
	}
	for _, never := range append([]string{f.secret, bad, good, pending.Token, again.Token, majaPerson.Email + " "}, f.recovery...) {
		if strings.Contains(seen, never) {
			t.Errorf("the log or a mail holds %q", never)
		}
	}
}

// US-R016 AC-5: the key was changed or lost. Codes from the app cannot be
// checked and say so; a recovery code still lets the person in to set up again.
func TestAnotherKey(t *testing.T) {
	ctx := context.Background()
	for name, sealer := range map[string]*secret.Sealer{"another": testSealer(t, "z"), "none": nil} {
		f := newAppFixture(t)
		f.s.sealer = sealer
		if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.next()); !errors.Is(err, ErrCodeUnreadable) {
			t.Errorf("%s key, app = %v", name, err)
		}
		if _, err := f.s.FinishSignIn(ctx, here, f.signInPending().Token, f.recovery[0]); err != nil {
			t.Errorf("%s key, recovery code = %v", name, err)
		}
		f.logs.Reset()
		err := f.s.CheckAppCodeKey(ctx)
		if refused, logged := err != nil, strings.Contains(f.logs.String(), "app_code_unreadable"); refused != (sealer == nil) || logged != (sealer != nil) {
			t.Errorf("%s key at the start = %v, logged %v", name, err, logged)
		}
	}
	// A secret does not open for another person.
	f := newAppFixture(t)
	if _, err := f.s.unseal(ctx, uuid.New(), f.store.steps.apps[f.me.Person.ID].Secret); !errors.Is(err, ErrCodeUnreadable) {
		t.Errorf("another person's row = %v", err)
	}
	if err := f.s.CheckAppCodeKey(ctx); err != nil {
		t.Errorf("the right key at the start = %v", err)
	}
	none := newFixture(t)
	id := none.signUp(t, majaPerson.Email).Person.ID
	if err := none.s.CheckAppCodeKey(ctx); err != nil {
		t.Errorf("no key and no apps at the start = %v", err)
	}
	if _, err := none.s.StartAppSetup(ctx, here, id, nil, Reauth{CurrentPassword: goodPassword}); !errors.Is(err, ErrNoAppCodes) {
		t.Errorf("setting up without a key = %v", err)
	}
	if me, err := none.s.Account(ctx, id); err != nil || me.App.Available {
		t.Errorf("my account without a key = %+v, %v", me.App, err)
	}
}

// US-R016 AC-10: a mail for each change, in the person's language; one that
// cannot be sent undoes nothing.
func TestNoticesAboutTheApp(t *testing.T) {
	f := newAppFixture(t)
	m := f.mail.last()
	if m.Kind != string(mailAppSetUp) || m.To != majaPerson.Email || !strings.Contains(m.Subject, "Test Studio") || !strings.Contains(m.Body, "https://studio.example.test/account") {
		t.Errorf("set up: %+v", m)
	}
	kinds := []mailKind{mailAppSetUp, mailAppReplaced, mailAppRemoved, mailRecoveryNew, mailRecoveryUsed}
	for _, kind := range kinds {
		en, da := f.s.noticeMail(Account{Email: majaPerson.Email}, kind), f.s.noticeMail(Account{Email: majaPerson.Email, Language: "da"}, kind)
		if err := errors.Join(en.Valid(), da.Valid()); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
		if !strings.HasPrefix(en.Body, "Hello,") || !strings.HasPrefix(da.Body, "Hej,") || en.Subject == da.Subject || strings.Contains(en.Body, "\n\n\n") || strings.Contains(da.Body, "\n\n\n") {
			t.Errorf("%s:\n%s\n%s", kind, en.Body, da.Body)
		}
	}
	if len(noticesEnglish) != len(kinds) || len(noticesDanish) != len(kinds) {
		t.Error("a notice is missing in one language")
	}
	f.mail.fail = errors.New("outbox down")
	if _, err := f.s.OperatorRemoveApp(context.Background(), majaPerson.Email); err != nil {
		t.Errorf("without the mail = %v", err)
	}
	g := newAppFixture(t)
	g.s.queue = nil
	if _, err := g.s.OperatorRemoveApp(context.Background(), majaPerson.Email); err != nil {
		t.Errorf("without a mail server = %v", err)
	}
}

// US-R016 AC-11.
func TestTheOperatorRemovesAnApp(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	if _, err := f.s.OperatorRemoveApp(ctx, "no address"); status(err) != http.StatusBadRequest {
		t.Errorf("no address = %v", err)
	}
	if _, err := f.s.OperatorRemoveApp(ctx, nobodyPerson.Email); !errors.Is(err, errNoAccount) {
		t.Errorf("nobody = %v", err)
	}
	id, err := f.s.OperatorRemoveApp(ctx, strings.ToUpper(majaPerson.Email))
	if err != nil || id != f.me.Person.ID || f.store.live(id) != 0 || f.mail.last().Kind != string(mailAppRemoved) {
		t.Fatalf("removed %v, %v; %d live sessions, mail %q", id, err, f.store.live(id), f.mail.last().Kind)
	}
	if _, err := f.s.OperatorRemoveApp(ctx, majaPerson.Email); !errors.Is(err, errNoApp) {
		t.Errorf("twice = %v", err)
	}
}

// A store that fails is an error of the request, and never a way in.
func TestStoreFailuresInTheStep(t *testing.T) {
	ctx := context.Background()
	down := errors.New("store down")
	re := func(f *appFixture) Reauth { return Reauth{CurrentPassword: goodPassword, Code: f.next()} }
	signIn := func(f *appFixture, _ string) error {
		_, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword)
		return err
	}
	finish := func(f *appFixture, token string) error {
		_, err := f.s.FinishSignIn(ctx, here, token, f.next())
		return err
	}
	remove := func(f *appFixture, _ string) error {
		return f.s.RemoveApp(ctx, here, f.me.Person.ID, HashToken(f.me.Token), re(f))
	}
	start := func(f *appFixture, _ string) error {
		_, err := f.s.StartAppSetup(ctx, here, f.me.Person.ID, HashToken(f.me.Token), re(f))
		return err
	}
	confirm := func(f *appFixture, _ string) error {
		if err := start(f, ""); err != nil {
			return err
		}
		plain, err := f.s.unseal(ctx, f.me.Person.ID, f.store.steps.setups[f.me.Person.ID].Secret)
		if err != nil {
			return err
		}
		_, err = f.s.FinishAppSetup(ctx, here, f.me.Person.ID, HashToken(f.me.Token), codeAt(t, plain, f.clock.Now()))
		return err
	}
	step := func(f *appFixture, _ string) error {
		return f.s.ConfirmStep(ctx, here, f.me.Person.ID, HashToken(f.me.Token), f.next())
	}
	for _, tc := range []struct {
		op  string
		run func(*appFixture, string) error
	}{
		{"StartChallenge", signIn},
		{"ChallengeAccount", finish},
		{"FinishChallenge", finish},
		{"App", finish},
		{"RemoveApp", remove},
		{"AccountByID", remove},
		{"AccountByID", step},
		{"AccountByID", confirm},
		{"StartAppSetup", start},
		{"AppSetup", confirm},
		{"FinishAppSetup", confirm},
		{"ConfirmStep", step},
		{"App", func(f *appFixture, _ string) error { _, err := f.s.Account(ctx, f.me.Person.ID); return err }},
		{"OldestApp", func(f *appFixture, _ string) error { return f.s.CheckAppCodeKey(ctx) }},
		{"SetRecoveryCodes", func(f *appFixture, _ string) error {
			_, err := f.s.NewRecoveryCodes(ctx, here, f.me.Person.ID, re(f))
			return err
		}},
	} {
		f := newAppFixture(t)
		token := f.signInPending().Token
		if err := tc.run(f, token); tc.op != "AccountByID" && err != nil {
			t.Fatalf("control %s: %v", tc.op, err)
		}
		f = newAppFixture(t)
		token = f.signInPending().Token
		f.store.failOn = map[string]error{tc.op: down}
		if err := tc.run(f, token); !errors.Is(err, down) {
			t.Errorf("%s = %v, want the store's error", tc.op, err)
		}
	}
	// A limiter that cannot count refuses.
	f := newAppFixture(t)
	token := f.signInPending().Token
	f.s.limiter = givelessLimiter{ratelimit.NewMemory(1000)}
	if _, err := f.s.FinishSignIn(ctx, here, token, f.next()); err == nil {
		t.Error("a limiter that fails let a code in")
	}
	if _, err := (&Service{}).OperatorRemoveApp(ctx, majaPerson.Email); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("without a database = %v", err)
	}
	if _, err := (&Service{}).FinishSignIn(ctx, here, "", ""); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("without a database = %v", err)
	}
}

// What changed between the reads of one request is refused, not trusted.
func TestAnAppThatChangesUnderARequest(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	id, session := f.me.Person.ID, HashToken(f.me.Token)
	f.store.hasApp(id, false) // the account was read before the app was set up
	if _, err := f.s.StartAppSetup(ctx, here, id, session, Reauth{CurrentPassword: goodPassword}); !errors.Is(err, ErrCode) {
		t.Errorf("starting without a code = %v", err)
	}
	if e, err := f.s.SignIn(ctx, here, majaPerson.Email, goodPassword); err != nil || e.SignedIn != nil || e.SecondStep == nil {
		t.Errorf("signing in while the app was set up = %+v, %v", e, err)
	}
	f.store.hasApp(id, true)
	pending := f.signInPending()
	delete(f.store.steps.apps, id) // removed after it was read
	if _, err := f.s.FinishSignIn(ctx, here, pending.Token, f.next()); !errors.Is(err, ErrCode) {
		t.Errorf("a code of a removed app = %v", err)
	}
	if a, err := f.s.Account(ctx, id); err != nil || a.App.SetUp {
		t.Errorf("my account = %+v, %v", a.App, err)
	}
}
