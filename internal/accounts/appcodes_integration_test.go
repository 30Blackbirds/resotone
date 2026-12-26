//go:build integration

package accounts_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/30blackbirds/resotone/internal/accounts"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func appCodeSealer(t *testing.T) *secret.Sealer {
	t.Helper()
	s, err := secret.NewSealer(strings.Repeat("k", secret.MinKeyLen), accounts.AppCodeKeyPurpose)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// phone is a person's app and recovery codes.
type phone struct {
	e        *env
	secret   string
	recovery []string
}

// next is the app's code half a minute on, so not one that was used.
func (p phone) next() string {
	p.e.t.Helper()
	p.e.clock.advance(30 * time.Second)
	code, err := totp.GenerateCode(p.secret, p.e.clock.Now())
	if err != nil {
		p.e.t.Fatal(err)
	}
	return code
}

func (e *env) setUpApp(session string) phone {
	e.t.Helper()
	r := e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app", map[string]string{"currentPassword": password})
	p := phone{e: e, secret: r.body["secret"].(string)}
	r = e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app/confirm", map[string]string{"code": p.next()})
	for _, c := range r.body["recoveryCodes"].([]any) {
		p.recovery = append(p.recovery, c.(string))
	}
	return p
}

// pending signs in with the password and returns the half-finished sign-in.
func (e *env) pending(who testfake.PersonData) string {
	e.t.Helper()
	r := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": who.Email, "password": password})
	step, ok := r.body["secondStep"].(map[string]any)
	if !ok || r.body["token"] != nil || r.body["person"] != nil {
		e.t.Fatalf("sign in = %v, want only a sign-in that needs a code", keys(r.body))
	}
	return step["token"].(string)
}

func keys(m map[string]any) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (e *env) finish(pending, code string) resp {
	e.t.Helper()
	return e.call("", "POST", "/api/v1/auth/second-step", map[string]string{"token": pending, "code": code})
}

// US-R016 over the API: a person in a powerful role is refused until they set
// an app up, and is let in with it at once and at the next sign-in; the
// half-finished sign-in opens nothing.
func TestAppCodesThroughTheAPI(t *testing.T) {
	e := newEnv(t, true, true)
	session := e.account(mPerson)
	org := map[string]string{"name": acme.Name}
	if r := e.must(http.StatusForbidden, session, "POST", "/api/v1/organisations", org); r.body["code"] != "second_step_required" {
		t.Fatalf("without an app = %s", r.raw)
	}
	app := e.setUpApp(session)
	id := e.must(http.StatusCreated, session, "POST", "/api/v1/organisations", org).body["id"].(string)

	pending := e.pending(mPerson)
	for _, path := range []string{"/api/v1/me", "/api/v1/me/account", "/api/v1/organisations/" + id} {
		e.must(http.StatusUnauthorized, pending, "GET", path, nil)
	}
	for _, path := range []string{"/api/v1/me/account/app", "/api/v1/me/account/app/remove", "/api/v1/me/account/second-step", "/api/v1/auth/sign-out"} {
		e.must(http.StatusUnauthorized, pending, "POST", path, map[string]string{"code": app.recovery[9]})
	}
	if r := e.finish(pending, "000000"); r.code != http.StatusForbidden || r.body["code"] != "code" {
		t.Fatalf("a wrong code = %d %s", r.code, r.raw)
	}
	r := e.finish(pending, app.next())
	if r.code != http.StatusOK {
		t.Fatalf("the code = %d", r.code)
	}
	second := r.body["token"].(string)
	e.must(http.StatusOK, second, "GET", "/api/v1/organisations/"+id, nil)
	if me := e.must(http.StatusOK, second, "GET", "/api/v1/me", nil); me.body["secondStep"] != "used" {
		t.Errorf("me = %s", me.raw)
	}
	if r := e.finish(pending, app.next()); r.code != http.StatusGone || r.body["code"] != "sign_in_expired" {
		t.Errorf("the same sign-in again = %d %s", r.code, r.raw)
	}

	// AC-5: nothing the API answers afterwards holds the secret or a code.
	account := e.must(http.StatusOK, second, "GET", "/api/v1/me/account", nil)
	if st := account.body["app"].(map[string]any); st["setUp"] != true || st["recoveryCodesLeft"] != 10.0 {
		t.Errorf("my account = %s", account.raw)
	}
	needles := append([]string{app.secret}, app.recovery...)
	for _, n := range needles {
		if strings.Contains(account.raw, n) {
			t.Error("my account answers with the secret or a recovery code")
		}
	}
	// Nor does any table, in the clear.
	if found := e.find(needles); len(found) > 0 {
		t.Errorf("%d secrets are stored as they are", len(found))
	}
	if n := e.count(`select count(*) from resonans_app.account_apps where position(convert_to($1, 'UTF8') in secret) > 0`, app.secret); n != 0 {
		t.Error("the app's secret is stored as it is")
	}

	// A session from before the step (AC-7).
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.auth_sessions set second_step_at = null`); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusForbidden, second, "GET", "/api/v1/organisations/"+id, nil)
	e.must(http.StatusOK, second, "POST", "/api/v1/me/account/second-step", map[string]string{"code": app.next()})
	e.must(http.StatusOK, second, "GET", "/api/v1/organisations/"+id, nil)
	e.must(http.StatusForbidden, session, "GET", "/api/v1/organisations/"+id, nil)

	// AC-10: new codes, then no app, which ends the other session.
	again := map[string]string{"currentPassword": password, "code": app.next()}
	fresh := e.must(http.StatusOK, second, "POST", "/api/v1/me/account/recovery-codes", again)
	if r := e.finish(e.pending(mPerson), app.recovery[1]); r.code != http.StatusForbidden {
		t.Errorf("an old recovery code = %d", r.code)
	}
	again["code"] = fresh.body["recoveryCodes"].([]any)[0].(string)
	e.must(http.StatusOK, second, "POST", "/api/v1/me/account/app/remove", again)
	e.must(http.StatusUnauthorized, session, "GET", "/api/v1/me", nil)
	e.must(http.StatusForbidden, second, "GET", "/api/v1/organisations/"+id, nil)
	if kind, _ := e.lastMail(mPerson.Email); kind != "app_removed" {
		t.Errorf("the last mail is %s", kind)
	}
	if n := e.count(`select count(*) from resonans_app.account_recovery_codes`) + e.count(`select count(*) from resonans_app.auth_challenges`); n != 0 {
		t.Errorf("%d rows left of the removed app", n)
	}
}

// US-R016 in Postgres: setting an app up ends the other sessions, and a
// half-finished sign-in ends by itself.
func TestSettingUpEndsTheRestInPostgres(t *testing.T) {
	e := newEnv(t, true)
	session := e.account(mPerson)
	other := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": password}).body["token"].(string)
	// Another session cannot finish what this one began, even with the right code.
	begun := phone{e: e, secret: e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app", map[string]string{"currentPassword": password}).body["secret"].(string)}
	e.must(http.StatusGone, other, "POST", "/api/v1/me/account/app/confirm", map[string]string{"code": begun.next()})
	app := e.setUpApp(session)
	e.must(http.StatusUnauthorized, other, "GET", "/api/v1/me", nil)
	e.must(http.StatusOK, session, "GET", "/api/v1/me", nil)

	pending := e.pending(mPerson)
	e.clock.advance(accounts.ChallengeLifetime)
	if r := e.finish(pending, app.next()); r.code != http.StatusGone {
		t.Errorf("a sign-in of ten minutes ago = %d", r.code)
	}
}

// US-R016 AC-4 in Postgres: one code, or one half-finished sign-in, lets one
// request in, however many arrive together.
func TestACodeWorksOnceInPostgres(t *testing.T) {
	e := newEnv(t, true)
	app := e.setUpApp(e.account(mPerson))
	const tries = 6 // under the limit of ten
	race := func(name string, token func(i int) string, code func(i int) string) {
		t.Helper()
		var tokens, codes [tries]string
		for i := range tries {
			tokens[i], codes[i] = token(i), code(i)
		}
		var (
			wg    sync.WaitGroup
			start = make(chan struct{})
			got   [tries]int
		)
		for i := range tries {
			wg.Go(func() {
				<-start
				got[i] = e.finish(tokens[i], codes[i]).code
			})
		}
		close(start)
		wg.Wait()
		in := 0
		for _, code := range got {
			if code == http.StatusOK {
				in++
			} else if code != http.StatusForbidden && code != http.StatusGone {
				t.Errorf("%s: %d", name, code)
			}
		}
		if in != 1 {
			t.Errorf("%s let %d in: %v", name, in, got)
		}
		e.clock.advance(time.Hour)
	}
	each := func(int) string { return e.pending(mPerson) }
	code := app.next()
	race("one app code", each, func(int) string { return code })
	race("one recovery code", each, func(int) string { return app.recovery[0] })
	one := e.pending(mPerson)
	race("one sign-in, many codes", func(int) string { return one }, func(i int) string { return app.recovery[i+1] })
	// The codes that came too late for that sign-in were not used up.
	left := e.count(`select count(*) from resonans_app.account_recovery_codes where used_at is null`)
	if left != 8 {
		t.Errorf("%d recovery codes left, want 8", left)
	}
}

// US-R016 AC-10: a sign-in that runs while the app is set up gives no session
// that outlives it without the step.
func TestSettingUpAnAppWhileSigningIn(t *testing.T) {
	e := newEnv(t, true)
	session := e.account(mPerson)
	r := e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app", map[string]string{"currentPassword": password})
	app := phone{e: e, secret: r.body["secret"].(string)}
	code := app.next()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			e.call("", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": password})
		})
	}
	wg.Go(func() {
		if r := e.call(session, "POST", "/api/v1/me/account/app/confirm", map[string]string{"code": code}); r.code != http.StatusOK {
			t.Errorf("confirm = %d", r.code)
		}
	})
	wg.Wait()
	if n := e.count(`select count(*) from resonans_app.auth_sessions where ended_at is null and second_step_at is null`); n != 0 {
		t.Errorf("%d sessions without the step are live", n)
	}
}

// US-R016 AC-6 over the API: after a reset by mail an app cannot be set up for
// a day; the app of a person who has one survives it.
func TestAResetIsNoWayToTheStep(t *testing.T) {
	e := newEnv(t, true, true)
	const fresh = "a whole new password"
	reset := func(who testfake.PersonData) {
		e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/password/forgot", map[string]string{"email": who.Email})
		_, link := e.lastMail(who.Email)
		e.must(http.StatusNoContent, "", "POST", "/api/v1/auth/password/reset", map[string]string{"token": link, "password": fresh})
	}
	e.account(mPerson)
	reset(mPerson)
	signIn := map[string]string{"email": mPerson.Email, "password": fresh}
	session := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", signIn).body["token"].(string)
	start := map[string]string{"currentPassword": fresh}
	if r := e.must(http.StatusConflict, session, "POST", "/api/v1/me/account/app", start); r.body["code"] != "app_wait" {
		t.Errorf("after the reset = %s", r.raw)
	}
	if r := e.must(http.StatusOK, session, "GET", "/api/v1/me/account", nil); r.body["app"].(map[string]any)["waitUntil"] == nil {
		t.Errorf("my account = %s", r.raw)
	}
	e.clock.advance(accounts.RecoveryWait)
	session = e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", signIn).body["token"].(string)
	e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app", start)

	owner := e.setUpApp(e.account(ownerPerson))
	reset(ownerPerson)
	signIn["email"] = ownerPerson.Email
	r := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", signIn)
	if r.body["token"] != nil {
		t.Fatal("a reset removed the app")
	}
	if r := e.finish(r.body["secondStep"].(map[string]any)["token"].(string), owner.recovery[0]); r.code != http.StatusOK {
		t.Errorf("with a recovery code = %d", r.code)
	}
	if n := e.count(`select count(*) from resonans_app.accounts where recovered_at is not null and email = lower($1)`, ownerPerson.Email); n != 0 {
		t.Error("a code did not end the wait")
	}
	// A changed address waits too.
	third := e.account(newcomerPerson)
	e.must(http.StatusOK, third, "PATCH", "/api/v1/me/account", map[string]string{"email": erasedPerson.Email, "currentPassword": password})
	_, link := e.lastMail(erasedPerson.Email)
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/email/confirm", map[string]string{"token": link})
	e.must(http.StatusConflict, third, "POST", "/api/v1/me/account/app", map[string]string{"currentPassword": password})
}

// US-R016 AC-11 and the start check, on the database.
func TestTheOperatorAndTheKeyInPostgres(t *testing.T) {
	e := newEnv(t, true)
	deps := accounts.Deps{Store: e.store, Limiter: e.store, Clock: e.clock}
	none := accounts.New(deps)
	if err := none.CheckAppCodeKey(e.ctx); err != nil {
		t.Errorf("no key, no apps = %v", err)
	}
	session := e.account(mPerson)
	e.setUpApp(session)
	if err := none.CheckAppCodeKey(e.ctx); err == nil || !strings.Contains(err.Error(), "RESONANS_APP_CODE_KEY") {
		t.Errorf("no key, one app = %v", err)
	}
	deps.AppCodes = appCodeSealer(t)
	if err := accounts.New(deps).CheckAppCodeKey(e.ctx); err != nil {
		t.Errorf("the key = %v", err)
	}
	pending := e.pending(mPerson)
	if _, err := none.OperatorRemoveApp(e.ctx, mPerson.Email); err != nil {
		t.Fatal(err)
	}
	e.must(http.StatusUnauthorized, session, "GET", "/api/v1/me", nil)
	if r := e.finish(pending, "000000"); r.code != http.StatusGone {
		t.Errorf("a sign-in from before = %d", r.code)
	}
	if r := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": password}); r.body["token"] == nil {
		t.Error("signing in still asks for a code")
	}
}
