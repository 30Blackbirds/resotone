package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/ratelimit"
)

type httpFixture struct {
	*fixture
	api *API
}

func newHTTP(t *testing.T, opts ...func(*Deps)) *httpFixture {
	f := newFixture(t, opts...)
	return &httpFixture{fixture: f, api: &API{Service: f.s, Trusted: ratelimit.DefaultTrustedProxies, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
}

type reply struct {
	code int
	body map[string]any
	hdr  http.Header
}

// call runs handler with a JSON body and, when actor is set, a signed-in actor.
func call(t *testing.T, h http.HandlerFunc, method, body string, actor *auth.Actor, header ...string) reply {
	t.Helper()
	r := httptest.NewRequest(method, "/x", strings.NewReader(body))
	r.RemoteAddr = "198.51.100.1:1234"
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	if actor != nil {
		r = r.WithContext(auth.WithActor(r.Context(), *actor))
	}
	w := httptest.NewRecorder()
	h(w, r)
	out := reply{code: w.Code, hdr: w.Header()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.body)
	return out
}

func TestHTTPSignUpToSignOut(t *testing.T) {
	f := newHTTP(t)
	a := f.api
	r := call(t, a.CreateAccount, "POST", `{"name":"`+majaPerson.Name+`","email":"`+mPerson.Email+`","password":"`+goodPassword+`"}`, nil)
	if r.code != http.StatusAccepted || r.body["status"] != "check_email" || r.hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("create = %d %v", r.code, r.body)
	}
	confirm := tokenIn(f.mail.last().Body)
	r = call(t, a.Confirm, "POST", `{"token":"`+confirm+`"}`, nil)
	if r.code != http.StatusBadRequest || r.body["field"] != "password" {
		t.Fatalf("confirm without a password = %d %v", r.code, r.body)
	}
	r = call(t, a.Confirm, "POST", `{"token":"`+confirm+`","password":"`+goodPassword+`"}`, nil)
	if r.code != http.StatusOK || r.body["purpose"] != "confirm" {
		t.Fatalf("confirm = %d %v", r.code, r.body)
	}
	r = call(t, a.ConfirmEmail, "POST", `{"token":"`+confirm+`"}`, nil)
	if r.code != http.StatusBadRequest || r.body["code"] != "link_invalid" {
		t.Errorf("a confirmation link as an address change = %d %v", r.code, r.body)
	}
	r = call(t, a.SignIn, "POST", `{"email":"`+mPerson.Email+`","password":"`+goodPassword+`"}`, nil)
	token, _ := r.body["token"].(string)
	if r.code != http.StatusOK || !strings.HasPrefix(token, SessionPrefix) {
		t.Fatalf("sign in = %d %v", r.code, r.body)
	}
	actor, err := a.VerifySession(context.Background(), token)
	if err != nil || actor.Issuer != Issuer || !actor.EmailVerified || actor.Email != mPerson.Email {
		t.Fatalf("verify = %+v, %v", actor, err)
	}
	// Without an app the second step was not used (US-R016).
	if actor.SecondStep != auth.SecondStepMissing {
		t.Errorf("second step = %v", actor.SecondStep)
	}
	actor.UserID = uuid.MustParse(actor.Sub)
	r = call(t, a.Account, "GET", "", &actor)
	if r.code != http.StatusOK || r.body["provider"] != Issuer || r.body["name"] != majaPerson.Name {
		t.Fatalf("account = %d %v", r.code, r.body)
	}
	r = call(t, a.UpdateAccount, "PATCH", `{"name":"`+newcomerPerson.Name+`"}`, &actor, "Authorization", "Bearer "+token)
	if r.code != http.StatusOK || r.body["name"] != newcomerPerson.Name {
		t.Fatalf("update = %d %v", r.code, r.body)
	}
	r = call(t, a.UpdateAccount, "PATCH", `{"name":""}`, &actor)
	if r.code != http.StatusBadRequest || r.body["field"] != "name" || r.body["code"] != "invalid" {
		t.Fatalf("bad update = %d %v", r.code, r.body)
	}
	r = call(t, a.SignOut, "POST", "", &actor, "Authorization", "bearer "+token)
	if r.code != http.StatusNoContent {
		t.Fatalf("sign out = %d", r.code)
	}
	if _, err := a.VerifySession(context.Background(), token); !errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("verify after sign out = %v", err)
	}
}

func TestHTTPLinksAndRefusals(t *testing.T) {
	f := newHTTP(t)
	a := f.api
	f.signUp(t, mPerson.Email)
	for name, h := range map[string]http.HandlerFunc{"link": a.EmailLink, "forgot": a.ForgotPassword, "resend": a.ResendConfirmation} {
		r := call(t, h, "POST", `{"email":"`+mPerson.Email+`"}`, nil)
		if r.code != http.StatusAccepted || r.body["status"] != "check_email" {
			t.Errorf("%s = %d %v", name, r.code, r.body)
		}
	}
	// The newest of each purpose works.
	resetToken := tokenIn(f.mail.sent[len(f.mail.sent)-1].Body)
	for _, m := range f.mail.sent {
		if m.Kind == "reset" {
			resetToken = tokenIn(m.Body)
		}
	}
	r := call(t, a.ResetPassword, "POST", `{"token":"`+resetToken+`","password":"a new password here"}`, nil)
	if r.code != http.StatusNoContent {
		t.Fatalf("reset = %d %v", r.code, r.body)
	}
	r = call(t, a.ResetPassword, "POST", `{"token":"`+resetToken+`","password":"a new password here"}`, nil)
	if r.code != http.StatusGone || r.body["code"] != "link_expired" {
		t.Errorf("reset twice = %d %v", r.code, r.body)
	}
	var signIn string
	for _, m := range f.mail.sent {
		if m.Kind == "sign_in" {
			signIn = tokenIn(m.Body)
		}
	}
	// The reset ended the sign-in link mailed before it.
	r = call(t, a.RedeemEmailLink, "POST", `{"token":"`+signIn+`"}`, nil)
	if r.code != http.StatusGone || r.body["code"] != "link_expired" {
		t.Errorf("redeem after a reset = %d %v", r.code, r.body)
	}
	r = call(t, a.SignIn, "POST", `{"email":"`+mPerson.Email+`","password":"nope nope nope"}`, nil)
	if r.code != http.StatusUnauthorized || r.body["code"] != "credentials" {
		t.Errorf("wrong password = %d %v", r.code, r.body)
	}
	r = call(t, a.SignIn, "POST", `{"email":1}`, nil)
	if r.code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d", r.code)
	}
	r = call(t, a.SignIn, "POST", `{"email":"`+mPerson.Email+`","password":"x","extra":1}`, nil)
	if r.code != http.StatusBadRequest {
		t.Errorf("unknown field = %d", r.code)
	}
	r = call(t, a.ResetPassword, "POST", `[]`, nil)
	if r.code != http.StatusBadRequest {
		t.Errorf("reset bad JSON = %d", r.code)
	}
	r = call(t, a.CreateAccount, "POST", `[]`, nil)
	if r.code != http.StatusBadRequest {
		t.Errorf("create bad JSON = %d", r.code)
	}
	r = call(t, a.CreateAccount, "POST", `{"name":"M","email":"`+mPerson.Email+`","password":"short"}`, nil)
	if r.code != http.StatusBadRequest || r.body["field"] != "password" {
		t.Errorf("short password = %d %v", r.code, r.body)
	}
}

func TestHTTPThrottleSaysWhen(t *testing.T) {
	f := newHTTP(t)
	for range 5 {
		call(t, f.api.ForgotPassword, "POST", `{"email":"`+xPerson.Email+`"}`, nil)
	}
	r := call(t, f.api.ForgotPassword, "POST", `{"email":"`+xPerson.Email+`"}`, nil)
	if r.code != http.StatusTooManyRequests || r.hdr.Get("Retry-After") != "3600" {
		t.Errorf("throttled = %d, Retry-After %q", r.code, r.hdr.Get("Retry-After"))
	}
}

func TestHTTPInvitationSignUp(t *testing.T) {
	f := newHTTP(t)
	token, hash := newToken()
	f.inv.hash = hash
	f.inv.inv.Email, f.inv.inv.Status = iPerson.Email, "pending"
	r := call(t, f.api.CreateAccount, "POST", `{"name":"`+ivyPerson.Name+`","password":"`+goodPassword+`","invitation":"`+token+`"}`, nil)
	if r.code != http.StatusCreated || r.body["signedIn"] == nil || r.body["acceptance"] == nil {
		t.Errorf("create from invitation = %d %v", r.code, r.body)
	}
}

// A store failure is a 500 that says nothing; a person route without a person
// is 403; an SSO person reads their provider's fields and cannot change them.
func TestHTTPEdges(t *testing.T) {
	f := newHTTP(t)
	a := f.api
	f.store.fail = errors.New("database down")
	r := call(t, a.SignIn, "POST", `{"email":"`+mPerson.Email+`","password":"x"}`, nil)
	if r.code != http.StatusInternalServerError || r.body["error"] != "internal error" {
		t.Errorf("store down = %d %v", r.code, r.body)
	}
	f.store.fail = nil
	if r := call(t, a.Account, "GET", "", nil); r.code != http.StatusForbidden {
		t.Errorf("no actor = %d", r.code)
	}
	if r := call(t, a.UpdateAccount, "PATCH", "{}", nil); r.code != http.StatusForbidden {
		t.Errorf("no actor = %d", r.code)
	}
	sso := &auth.Actor{Sub: "s1", Issuer: "https://idp.example.test", UserID: uuid.New(), DisplayName: adaPerson.Name, Email: adaPerson.Email}
	r = call(t, a.Account, "GET", "", sso)
	if r.code != http.StatusOK || r.body["provider"] != "sso" || r.body["name"] != adaPerson.Name {
		t.Errorf("sso account = %d %v", r.code, r.body)
	}
	if r := call(t, a.UpdateAccount, "PATCH", `{"name":"X"}`, sso); r.code != http.StatusConflict {
		t.Errorf("sso update = %d", r.code)
	}
	if r := call(t, a.SignOut, "POST", "", sso); r.code != http.StatusNoContent {
		t.Errorf("sso sign out = %d", r.code)
	}
	me := &auth.Actor{Issuer: Issuer, UserID: uuid.New()}
	if r := call(t, a.UpdateAccount, "PATCH", `[`, me); r.code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d", r.code)
	}
	if r := call(t, a.Account, "GET", "", me); r.code != http.StatusConflict {
		t.Errorf("account of a person without one = %d", r.code)
	}
	if r := call(t, a.UpdateAccount, "PATCH", `{}`, me); r.code != http.StatusConflict {
		t.Errorf("update of a person without one = %d", r.code)
	}
	f.store.fail = errors.New("down")
	if r := call(t, a.SignOut, "POST", "", me, "Authorization", "Bearer "+SessionPrefix+"x"); r.code != http.StatusInternalServerError {
		t.Errorf("sign out with the store down = %d", r.code)
	}
	if _, err := a.VerifySession(context.Background(), SessionPrefix+"x"); err == nil || errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("verify with the store down = %v", err)
	}
	if r := call(t, a.Config, "GET", "", nil); r.code != http.StatusOK || r.body["email"] != true || r.body["accounts"] != true {
		t.Errorf("config = %d %v", r.code, r.body)
	}
}

// US-R016 over HTTP: what each route takes and answers, and that the session
// of the request is the one it acts on.
func TestHTTPAppCodes(t *testing.T) {
	f := newHTTP(t, func(d *Deps) { d.AppCodes = testSealer(t, "k") })
	a := f.api
	in := f.signUp(t, majaPerson.Email)
	me := &auth.Actor{Issuer: Issuer, UserID: in.Person.ID}
	post := func(h http.HandlerFunc, want int, body map[string]string) map[string]any {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := call(t, h, "POST", string(b), me, "Authorization", "Bearer "+in.Token)
		if r.code != want || r.hdr.Get("Cache-Control") != "no-store" {
			t.Fatalf("answer = %d %v (Cache-Control %q), want %d", r.code, r.body, r.hdr.Get("Cache-Control"), want)
		}
		return r.body
	}
	step := func() auth.SecondStep {
		t.Helper()
		actor, err := a.VerifySession(context.Background(), in.Token)
		if err != nil {
			t.Fatal(err)
		}
		return actor.SecondStep
	}
	setup := post(a.StartAppSetup, http.StatusOK, map[string]string{"currentPassword": goodPassword})
	appSecret, _ := setup["secret"].(string)
	if qr, _ := setup["qr"].(string); appSecret == "" || !strings.HasPrefix(qr, "data:image/png;base64,") {
		t.Fatal("no secret or no picture of it")
	}
	code := func() string {
		f.clock.advance(codePeriod * time.Second)
		return codeAt(t, appSecret, f.clock.Now())
	}
	codes, _ := post(a.FinishAppSetup, http.StatusOK, map[string]string{"code": code()})["recoveryCodes"].([]any)
	if len(codes) != recoveryCodes || step() != auth.SecondStepUsed {
		t.Fatalf("%d recovery codes, step %v", len(codes), step())
	}
	if again, _ := post(a.NewRecoveryCodes, http.StatusOK, map[string]string{"currentPassword": goodPassword, "code": code()})["recoveryCodes"].([]any); len(again) != recoveryCodes {
		t.Errorf("%d new recovery codes", len(again))
	}
	r := call(t, a.SignIn, "POST", `{"email":"`+majaPerson.Email+`","password":"`+goodPassword+`"}`, nil)
	pending, _ := r.body["secondStep"].(map[string]any)
	if r.code != http.StatusOK || r.body["token"] != nil || pending["token"] == nil {
		t.Fatalf("sign in = %d, keys of a session or no token for the code", r.code)
	}
	half, _ := pending["token"].(string)
	if _, err := a.VerifySession(context.Background(), half); !errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("a half-finished sign-in as a session = %v", err)
	}
	if got := post(a.SecondStep, http.StatusOK, map[string]string{"token": half, "code": code()}); got["token"] == nil {
		t.Error("no session for the code")
	}
	post(a.ConfirmStep, http.StatusOK, map[string]string{"code": code()})
	post(a.RemoveApp, http.StatusOK, map[string]string{"currentPassword": goodPassword, "code": code()})
	if step() != auth.SecondStepMissing {
		t.Error("the step still counts without an app")
	}
	sso := &auth.Actor{Issuer: "https://idp.example.test", UserID: uuid.New()}
	if r := call(t, a.StartAppSetup, "POST", "{}", sso); r.code != http.StatusConflict {
		t.Errorf("an app for a single sign-on account = %d", r.code)
	}
}

// Without a database every route answers 501, and config says so.
func TestHTTPNotConfigured(t *testing.T) {
	var a *API
	for name, h := range map[string]http.HandlerFunc{
		"create": a.CreateAccount, "confirm": a.Confirm, "confirm email": a.ConfirmEmail, "resend": a.ResendConfirmation, "sign-in": a.SignIn,
		"link": a.EmailLink, "redeem": a.RedeemEmailLink, "forgot": a.ForgotPassword, "reset": a.ResetPassword,
		"sign-out": a.SignOut, "second step": a.SecondStep,
	} {
		if r := call(t, h, "POST", "{}", nil); r.code != http.StatusNotImplemented || r.body["code"] != "no_database" {
			t.Errorf("%s = %d %v", name, r.code, r.body)
		}
	}
	me := &auth.Actor{Issuer: Issuer, UserID: uuid.New()}
	for name, h := range map[string]http.HandlerFunc{
		"account": a.Account, "update": a.UpdateAccount, "app": a.StartAppSetup, "confirm app": a.FinishAppSetup,
		"remove app": a.RemoveApp, "recovery codes": a.NewRecoveryCodes, "confirm step": a.ConfirmStep,
	} {
		if r := call(t, h, "GET", "{}", me); r.code != http.StatusNotImplemented {
			t.Errorf("%s = %d", name, r.code)
		}
	}
	r := call(t, a.Config, "GET", "", nil)
	if r.code != http.StatusOK || r.body["accounts"] != false || r.body["email"] != false {
		t.Errorf("config = %d %v", r.code, r.body)
	}
	if _, err := a.VerifySession(context.Background(), SessionPrefix+"x"); !errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("verify = %v", err)
	}
}
