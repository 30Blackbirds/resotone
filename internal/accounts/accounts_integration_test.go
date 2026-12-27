//go:build integration

package accounts_test

// The whole editor API (httpapi.NewRouter with the real auth middleware) over
// a real Postgres, as a role without bypassrls, with Resotone's own accounts
// as the only sign-in: no OpenID Connect verifier and no dev header. Mails are
// read back from the outbox.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/accounts"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

const password = "correct horse battery"

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type env struct {
	t     *testing.T
	ctx   context.Context
	admin *pgxpool.Pool
	app   *pgxpool.Pool
	store *accounts.PostgresStore
	clock *clock
	h     http.Handler
}

// newEnv is the API with, or without, a mail server. secondStep requires the
// second sign-in step.
func newEnv(t *testing.T, mailOn bool, secondStep ...bool) *env {
	t.Helper()
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, dsn, "accounts_it_app")
	testpg.GuardLegacyTables(t, pool)
	e := &env{t: t, ctx: ctx, admin: pool, app: app, store: accounts.NewPostgresStore(app), clock: &clock{now: time.Now().UTC()}}
	orgStore := orgs.NewStore(app)
	deps := accounts.Deps{
		Store: e.store, Limiter: e.store, Clock: e.clock, Invitations: orgStore, Standing: orgStore,
		AppCodes: appCodeSealer(t),
		Go:       func(work func()) { work() },
		Settings: accounts.Settings{Installation: "IT", EditorURL: "https://studio.example.test", SelfRegistration: true},
	}
	if mailOn {
		deps.Mail = mail.NewOutbox(app, e.clock.Now)
	}
	svc := accounts.New(deps)
	log := slog.New(slog.NewTextHandler(testWriter{t}, nil))
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpapi.NewRouter(httpapi.Deps{
		Store:    content.NewPostgresStore(app),
		Schemas:  schema.Static{R: reg},
		Users:    orgStore,
		Orgs:     &orgs.API{Store: orgStore, Creation: orgs.CreationOpen, Links: svc, Logger: log},
		Accounts: &accounts.API{Service: svc, Logger: log},
		Settings: settings.NewPostgresStore(app),
		Logger:   log,

		SecondStepRequired: len(secondStep) > 0 && secondStep[0],
	})
	return e
}

type resp struct {
	code int
	body map[string]any
	raw  string
}

func (e *env) call(token, method, path string, body any, hdr ...string) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = "198.51.100.7:4000"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	out := resp{code: rec.Code, raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (e *env) must(want int, token, method, path string, body any, hdr ...string) resp {
	e.t.Helper()
	r := e.call(token, method, path, body, hdr...)
	if r.code != want {
		e.t.Fatalf("%s %s = %d %s, want %d", method, path, r.code, r.raw, want)
	}
	return r
}

// lastMail is the newest queued mail to addr: its kind and the token of its link.
func (e *env) lastMail(addr string) (string, string) {
	e.t.Helper()
	var kind, body string
	if err := e.admin.QueryRow(e.ctx, `select kind, body from resonans_app.mail_outbox where to_addr = $1
		order by created_at desc, id desc limit 1`, addr).Scan(&kind, &body); err != nil {
		e.t.Fatalf("no mail to %s: %v", addr, err)
	}
	token := ""
	if i := strings.IndexByte(body, '#'); i >= 0 {
		token = strings.Fields(body[i+1:])[0]
	}
	return kind, token
}

// account creates and confirms an account and returns its session token.
func (e *env) account(p testfake.PersonData) string {
	e.t.Helper()
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/accounts", map[string]string{"name": p.Name, "email": p.Email, "password": password})
	kind, token := e.lastMail(p.Email)
	if kind != "confirm" {
		e.t.Fatalf("mail kind = %s", kind)
	}
	r := e.must(http.StatusOK, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": token, "password": password})
	return r.body["signedIn"].(map[string]any)["token"].(string)
}

func TestAccountsThroughTheAPI(t *testing.T) {
	e := newEnv(t, true)
	cfg := e.must(http.StatusOK, "", "GET", "/api/v1/auth/config", nil)
	if cfg.body["email"] != true || cfg.body["selfRegistration"] != true || cfg.body["sso"] != false {
		t.Fatalf("config = %s", cfg.raw)
	}
	session := e.account(majaPerson)
	me := e.must(http.StatusOK, session, "GET", "/api/v1/me", nil)
	if !strings.Contains(me.raw, `"`+majaPerson.Email+`"`) {
		t.Errorf("/me = %s", me.raw)
	}
	// A session is a person: it can create an organisation.
	e.must(http.StatusCreated, session, "POST", "/api/v1/organisations", map[string]string{"name": majaPerson.Name + "'s"})
	acc := e.must(http.StatusOK, session, "GET", "/api/v1/me/account", nil)
	if acc.body["provider"] != "resotone" || acc.body["email"] != majaPerson.Email {
		t.Errorf("account = %s", acc.raw)
	}
	e.must(http.StatusOK, session, "PATCH", "/api/v1/me/account", map[string]any{"name": majaPerson.Name})
	if r := e.must(http.StatusOK, session, "GET", "/api/v1/me", nil); !strings.Contains(r.raw, majaPerson.Name) {
		t.Errorf("the new name is not the person's: %s", r.raw)
	}

	// Without OpenID Connect and the dev opt-in, nothing but a session or a key signs in.
	e.must(http.StatusUnauthorized, "", "GET", "/api/v1/me", nil, "X-Dev-Tenant", "00000000-0000-0000-0000-000000000001")
	e.must(http.StatusUnauthorized, accounts.SessionPrefix+"forged", "GET", "/api/v1/me", nil)

	other := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": strings.ToUpper(majaPerson.Email), "password": password})
	second := other.body["token"].(string)
	e.must(http.StatusNoContent, second, "POST", "/api/v1/auth/sign-out", nil)
	e.must(http.StatusUnauthorized, second, "GET", "/api/v1/me", nil)
	e.must(http.StatusOK, session, "GET", "/api/v1/me", nil)

	// Same answer for a known and an unknown address.
	known := e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/password/forgot", map[string]string{"email": majaPerson.Email})
	unknown := e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/password/forgot", map[string]string{"email": nobodyPerson.Email})
	if known.raw != unknown.raw {
		t.Errorf("forgot answers differ: %s / %s", known.raw, unknown.raw)
	}
	_, reset := e.lastMail(majaPerson.Email)
	e.must(http.StatusNoContent, "", "POST", "/api/v1/auth/password/reset", map[string]string{"token": reset, "password": "a whole new password"})
	e.must(http.StatusUnauthorized, session, "GET", "/api/v1/me", nil) // every session ended
	e.must(http.StatusUnauthorized, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": majaPerson.Email, "password": password})
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": majaPerson.Email, "password": "a whole new password"})
}

// US-R011 in Postgres: a new address is confirmed from a mail to it, and an
// address another account holds is refused at confirmation.
func TestChangeAddress(t *testing.T) {
	e := newEnv(t, true)
	s := e.account(oldPerson)
	e.account(takenPerson)
	r := e.must(http.StatusOK, s, "PATCH", "/api/v1/me/account", map[string]any{"email": newcomerPerson.Email, "currentPassword": password})
	if r.body["pendingEmail"] != newcomerPerson.Email {
		t.Fatalf("change = %s", r.raw)
	}
	kind, token := e.lastMail(newcomerPerson.Email)
	if kind != "email_change" {
		t.Fatalf("mail kind = %s", kind)
	}
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/email/confirm", map[string]string{"token": token})
	if r := e.must(http.StatusOK, s, "GET", "/api/v1/me", nil); !strings.Contains(r.raw, newcomerPerson.Email) {
		t.Errorf("the person's address did not change: %s", r.raw)
	}
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": newcomerPerson.Email, "password": password})
	e.must(http.StatusOK, s, "PATCH", "/api/v1/me/account", map[string]any{"email": takenPerson.Email, "currentPassword": password})
	_, token = e.lastMail(takenPerson.Email)
	e.must(http.StatusConflict, "", "POST", "/api/v1/auth/email/confirm", map[string]string{"token": token})
	e.must(http.StatusOK, s, "PATCH", "/api/v1/me/account", map[string]any{
		"currentPassword": password, "newPassword": "another long password", "signOutOthers": true,
	})
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": newcomerPerson.Email, "password": "another long password"})
}

// A new password and a new address end the links mailed before them, in the
// same transaction as the change; a reset link for an address the account no
// longer has does not work.
func TestChangesEndOlderLinks(t *testing.T) {
	e := newEnv(t, true)
	s := e.account(mPerson)
	forgot := func(addr string) string {
		t.Helper()
		e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/password/forgot", map[string]string{"email": addr})
		_, token := e.lastMail(addr)
		return token
	}
	reset := func(want int, token, pw string) {
		t.Helper()
		e.must(want, "", "POST", "/api/v1/auth/password/reset", map[string]string{"token": token, "password": pw})
	}

	// A reset ends the sessions and a sign-in link mailed before it.
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": mPerson.Email})
	_, link := e.lastMail(mPerson.Email)
	reset(http.StatusNoContent, forgot(mPerson.Email), "a second long password")
	e.must(http.StatusUnauthorized, s, "GET", "/api/v1/me", nil)
	e.must(http.StatusGone, "", "POST", "/api/v1/auth/email-link/redeem", map[string]string{"token": link})

	// A changed password ends a reset link; signOutOthers keeps the caller.
	s = e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": "a second long password"}).body["token"].(string)
	other := e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": "a second long password"}).body["token"].(string)
	stale := forgot(mPerson.Email)
	e.must(http.StatusOK, s, "PATCH", "/api/v1/me/account", map[string]any{
		"currentPassword": "a second long password", "newPassword": "a third long password", "signOutOthers": true,
	})
	reset(http.StatusGone, stale, "another person's password")
	e.must(http.StatusUnauthorized, other, "GET", "/api/v1/me", nil)
	e.must(http.StatusOK, s, "GET", "/api/v1/me", nil)

	// A confirmed address change ends a reset link sent to the old address.
	e.clock.advance(time.Hour)
	stale = forgot(mPerson.Email)
	e.must(http.StatusOK, s, "PATCH", "/api/v1/me/account", map[string]any{"email": newcomerPerson.Email, "currentPassword": "a third long password"})
	_, token := e.lastMail(newcomerPerson.Email)
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/email/confirm", map[string]string{"token": token})
	reset(http.StatusGone, stale, "another person's password")

	// A link that was never ended but went to the old address does not work.
	var person uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `select person_id from resonans_app.accounts where email = '`+newcomerPerson.Email+`'`).Scan(&person); err != nil {
		t.Fatal(err)
	}
	raw, hash := secret.New()
	if err := e.store.IssueLink(e.ctx, accounts.Link{Person: person, Purpose: accounts.PurposeReset, Hash: hash, Email: mPerson.Email, Expires: e.clock.Now().Add(time.Hour)}, e.clock.Now()); err != nil {
		t.Fatal(err)
	}
	reset(http.StatusGone, raw, "another person's password")
	reset(http.StatusBadRequest, "not a token", "another person's password")
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": newcomerPerson.Email, "password": "a third long password"})
}

// Someone who signs up with another person's address never gets in: the
// owner chooses the password when confirming, by whichever link, and every
// other link of the account ends in the same transaction.
func TestConfirmingChoosesThePassword(t *testing.T) {
	e := newEnv(t, true)
	signUp := func(pw string) {
		t.Helper()
		e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/accounts", map[string]string{"name": "x", "email": ownerPerson.Email, "password": pw})
	}
	signIn := func(want int, pw string) {
		t.Helper()
		e.must(want, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": ownerPerson.Email, "password": pw})
	}
	signUp("another person's password")
	signIn(http.StatusUnauthorized, "another person's password")
	// The owner signs up too, and the other person again before the owner confirms.
	signUp(password)
	_, first := e.lastMail(ownerPerson.Email)
	signUp("another person's password")
	e.must(http.StatusGone, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": first, "password": password})
	// The owner asks for a sign-in link and gets a confirmation link.
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": ownerPerson.Email})
	kind, token := e.lastMail(ownerPerson.Email)
	if kind != "confirm" {
		t.Fatalf("mail kind = %s, want confirm", kind)
	}
	e.must(http.StatusBadRequest, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": token})
	e.must(http.StatusBadRequest, "", "POST", "/api/v1/auth/email/confirm", map[string]string{"token": token})
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": token, "password": password})
	if r := e.must(http.StatusGone, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": token, "password": password}); r.body["code"] != "link_used" {
		t.Errorf("a used confirmation link = %s", r.raw)
	}
	signIn(http.StatusUnauthorized, "another person's password")
	signIn(http.StatusOK, password)
	var open int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.auth_links l join resonans_app.accounts a on a.person_id = l.person_id
		where a.email = '`+ownerPerson.Email+`' and l.used_at is null`).Scan(&open); err != nil || open != 0 {
		t.Errorf("%d links still open after confirming, %v", open, err)
	}
}

// US-R002 AC-7: an expired confirmation link says so, and is enough to have a
// new one sent to its address.
func TestAnExpiredConfirmationLinkCanBeSentAgain(t *testing.T) {
	e := newEnv(t, true)
	const password = "a password of my own"
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/accounts", map[string]string{"name": mPerson.Name, "email": mPerson.Email, "password": password})
	_, old := e.lastMail(mPerson.Email)
	e.clock.advance(25 * time.Hour)
	r := e.must(http.StatusGone, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": old, "password": password})
	if r.body["code"] != "link_expired" {
		t.Errorf("expired link = %s", r.raw)
	}
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/confirm/resend", map[string]string{"token": old})
	_, token := e.lastMail(mPerson.Email)
	if token == old {
		t.Fatal("no new link was sent")
	}
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/confirm", map[string]string{"token": token, "password": password})
	e.must(http.StatusBadRequest, "", "POST", "/api/v1/auth/confirm/resend", map[string]string{"token": "garbage"})
}

// Expiry is measured with the service's clock, in the database too.
func TestLinksExpire(t *testing.T) {
	e := newEnv(t, true)
	e.account(mPerson)
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": mPerson.Email})
	_, token := e.lastMail(mPerson.Email)
	e.clock.advance(16 * time.Minute)
	r := e.must(http.StatusGone, "", "POST", "/api/v1/auth/email-link/redeem", map[string]string{"token": token})
	if r.body["code"] != "link_expired" {
		t.Errorf("expired link = %s", r.raw)
	}
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": mPerson.Email})
	_, token = e.lastMail(mPerson.Email)
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/email-link/redeem", map[string]string{"token": token})
	e.must(http.StatusGone, "", "POST", "/api/v1/auth/email-link/redeem", map[string]string{"token": token})
	e.clock.advance(accounts.SessionLifetime)
}

func TestThrottleInPostgres(t *testing.T) {
	e := newEnv(t, true)
	e.account(mPerson)
	for range 10 {
		e.must(http.StatusUnauthorized, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": "not the password"})
	}
	r := e.call("", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": password})
	if r.code != http.StatusTooManyRequests {
		t.Fatalf("11th = %d %s", r.code, r.raw)
	}
	var n int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.auth_throttle where key = convert_to('`+mPerson.Email+`', 'utf8')`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the throttle table holds an address: %d, %v", n, err)
	}
	e.clock.advance(15 * time.Minute)
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": mPerson.Email, "password": password})
	rule := ratelimit.Rule{Limit: 1, Window: time.Minute}
	key := []byte("k")
	if err := e.store.Give(e.ctx, key, rule, e.clock.Now()); err != nil {
		t.Errorf("give on nothing = %v", err)
	}
	if d, _ := e.store.Take(e.ctx, key, rule, e.clock.Now()); d != 0 {
		t.Errorf("first take = %v", d)
	}
	if err := e.store.Give(e.ctx, key, rule, e.clock.Now()); err != nil {
		t.Errorf("give = %v", err)
	}
	_ = e.store.Give(e.ctx, key, rule, e.clock.Now())
	if d, _ := e.store.Take(e.ctx, key, rule, e.clock.Now()); d != 0 {
		t.Errorf("take after giving back = %v", d)
	}
	if d, _ := e.store.Take(e.ctx, key, rule, e.clock.Now()); d <= 0 {
		t.Errorf("take over the limit = %v", d)
	}
	// Giving back once the window ended changes nothing.
	_ = e.store.Give(e.ctx, key, rule, e.clock.Now().Add(time.Minute))
	if d, _ := e.store.Take(e.ctx, key, rule, e.clock.Now().Add(time.Minute)); d != 0 {
		t.Errorf("take in a new window = %v", d)
	}
}

// US-R008/R009: an invitation is mailed with a link; the link shows what it
// invites to without signing in; a person without an account joins from it.
func TestInvitationLinks(t *testing.T) {
	e := newEnv(t, true)
	owner := e.account(ownerPerson)
	var org struct{ ID string }
	b, _ := json.Marshal(e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations", map[string]string{"name": acme.Name}).body)
	_ = json.Unmarshal(b, &org)
	p := e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org.ID+"/projects", map[string]string{"name": "Site"})
	project := p.body["id"].(string)

	inv := e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org.ID+"/invitations",
		map[string]any{"email": ivyPerson.Email, "grants": []map[string]string{{"projectId": project, "role": "editor"}}})
	if inv.body["mailed"] != true || inv.body["link"] != nil {
		t.Fatalf("invitation = %s", inv.raw)
	}
	kind, token := e.lastMail(ivyPerson.Email)
	if kind != "invitation" {
		t.Fatalf("mail kind = %s", kind)
	}
	view := e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+token, nil)
	if view.body["orgName"] != acme.Name || view.body["inviterName"] != ownerPerson.Name || view.body["status"] != "pending" ||
		!strings.Contains(view.raw, `"projectName":"Site"`) || !strings.Contains(view.raw, `"role":"editor"`) {
		t.Errorf("link view = %s", view.raw)
	}
	e.must(http.StatusNotFound, "", "GET", "/api/v1/invitation-links/not-a-token", nil)

	// Someone else, signed in, cannot accept it.
	other := e.account(otherPerson)
	e.must(http.StatusForbidden, other, "POST", "/api/v1/invitation-links/"+token+"/accept", nil)

	created := e.must(http.StatusCreated, "", "POST", "/api/v1/auth/accounts", map[string]string{"name": ivyPerson.Name, "password": password, "invitation": token})
	ivy := created.body["signedIn"].(map[string]any)["token"].(string)
	if r := e.must(http.StatusOK, ivy, "GET", "/api/v1/projects/"+project, nil); !strings.Contains(r.raw, `"Site"`) {
		t.Errorf("project = %s", r.raw)
	}
	if v := e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+token, nil); v.body["status"] != "accepted" {
		t.Errorf("after accept = %s", v.raw)
	}
	e.must(http.StatusConflict, "", "POST", "/api/v1/invitation-links/"+token+"/decline", nil)
	e.must(http.StatusConflict, "", "POST", "/api/v1/auth/accounts", map[string]string{"name": ivyPerson.Name, "password": password, "invitation": token})

	// Declined by the link holder; the inviter sees it closed.
	e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org.ID+"/invitations", map[string]any{"email": danPerson.Email})
	_, dan := e.lastMail(danPerson.Email)
	e.must(http.StatusNoContent, "", "POST", "/api/v1/invitation-links/"+dan+"/decline", nil)
	if v := e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+dan, nil); v.body["status"] != "declined" {
		t.Errorf("after decline = %s", v.raw)
	}

	// An account holder signs in and accepts by link.
	e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org.ID+"/invitations", map[string]any{"email": otherPerson.Email})
	_, otherToken := e.lastMail(otherPerson.Email)
	e.must(http.StatusOK, other, "POST", "/api/v1/invitation-links/"+otherToken+"/accept", nil)
	e.must(http.StatusConflict, other, "POST", "/api/v1/invitation-links/"+otherToken+"/accept", nil)
}

// US-R036 AC-4: an invitation sent again counts as a mail to the address like
// any other (US-R035). Over the limit it is still made, and the inviter gets
// its link to pass on.
func TestSendingAgainIsLimitedPerAddress(t *testing.T) {
	e := newEnv(t, true)
	owner := e.account(ownerPerson)
	org := e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations", map[string]string{"name": acme.Name}).body["id"].(string)
	body := map[string]any{"email": ivyPerson.Email}
	for i := range accounts.DefaultLimits.Mail.Limit {
		in := e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org+"/invitations", body)
		if in.body["mailed"] != true || in.body["link"] != nil {
			t.Fatalf("invitation %d = %s", i+1, in.raw)
		}
		body["replaces"] = in.body["id"]
	}
	_, mailed := e.lastMail(ivyPerson.Email)
	in := e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org+"/invitations", body)
	link, _ := in.body["link"].(string)
	_, token, _ := strings.Cut(link, "#")
	if in.body["mailed"] != false || token == "" {
		t.Fatalf("over the limit = %s", in.raw)
	}
	for tok, want := range map[string]string{mailed: "revoked", token: "pending"} {
		if v := e.must(http.StatusOK, "", "GET", "/api/v1/invitation-links/"+tok, nil); v.body["status"] != want {
			t.Errorf("link = %s, want %s", v.raw, want)
		}
	}
}

// Without mail the inviter gets the link to pass on (C-13), and the routes
// that need mail say so.
func TestWithoutMail(t *testing.T) {
	e := newEnv(t, false)
	cfg := e.must(http.StatusOK, "", "GET", "/api/v1/auth/config", nil)
	if cfg.body["email"] != false || cfg.body["selfRegistration"] != false {
		t.Fatalf("config = %s", cfg.raw)
	}
	e.must(http.StatusForbidden, "", "POST", "/api/v1/auth/accounts", map[string]string{"name": "M", "email": mPerson.Email, "password": password})
	e.must(http.StatusNotImplemented, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": mPerson.Email})
}

// The accounts tables are invisible outside the accounts scope, and raise
// without any scope.
func TestAccountsTablesAreScoped(t *testing.T) {
	e := newEnv(t, true)
	// A row in each table: a policy is asked only about rows.
	session := e.account(mPerson)
	app := e.setUpApp(session)
	e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app", map[string]string{"currentPassword": password, "code": app.next()})
	e.pending(mPerson)
	for _, table := range []string{"accounts", "auth_links", "auth_sessions", "auth_throttle", "mail_outbox", "auth_challenges", "account_apps", "account_app_setups", "account_recovery_codes"} {
		err := pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
			if err := rls.Set(e.ctx, tx, "app.tenant_id", "00000000-0000-0000-0000-000000000001"); err != nil {
				return err
			}
			var n int
			if err := tx.QueryRow(e.ctx, `select count(*) from resonans_app.`+table).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("%s: %d rows visible under a project scope", table, n)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		err = pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
			_, err := tx.Exec(e.ctx, `select 1 from resonans_app.`+table)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "no row security scope") {
			t.Errorf("%s without a scope = %v", table, err)
		}
	}
	// The scope shows only Resotone's own people.
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.people (issuer, sub) values ('https://idp.test', 'x')`); err != nil {
		t.Fatal(err)
	}
	err := pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
		if err := rls.Set(e.ctx, tx, "app.auth", "on"); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(e.ctx, `select count(*) from resonans_app.people where issuer <> 'resotone'`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("%d people of another issuer visible to the accounts scope", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
		if err := rls.Set(e.ctx, tx, "app.auth", "on"); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `insert into resonans_app.people (issuer, sub) values ('https://idp.test', 'y')`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("the accounts scope created a person of another issuer: %v", err)
	}
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}

// giveUp records that no more tries are made for the mails to addr.
func (e *env) giveUp(addr string) {
	e.t.Helper()
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.mail_outbox set failed_at = now(), body = null where to_addr = $1`, addr); err != nil {
		e.t.Fatal(err)
	}
}

// US-R380 AC-6: a signed-in person is told, where they asked for the mail, that
// it could not be delivered. The same failure of a mail that nobody signed in
// asked for changes no answer.
func TestAMailThatWasGivenUpIsToldOnlyToWhoAskedSignedIn(t *testing.T) {
	e := newEnv(t, true)
	s := e.account(ownerPerson)
	account := func() map[string]any { return e.must(http.StatusOK, s, "GET", "/api/v1/me/account", nil).body }
	e.must(http.StatusOK, s, "PATCH", "/api/v1/me/account", map[string]any{"email": newcomerPerson.Email, "currentPassword": password})
	if a := account(); a["pendingEmail"] != newcomerPerson.Email || a["pendingEmailFailed"] != nil {
		t.Errorf("while the mail is on its way = %v", a)
	}
	e.giveUp(newcomerPerson.Email)
	if a := account(); a["pendingEmail"] != newcomerPerson.Email || a["pendingEmailFailed"] != true {
		t.Errorf("after the mail was given up = %v", a)
	}

	org := e.must(http.StatusCreated, s, "POST", "/api/v1/organisations", map[string]string{"name": acme.Name}).body["id"].(string)
	path := "/api/v1/organisations/" + org + "/invitations"
	for _, p := range []testfake.PersonData{ivyPerson, danPerson} {
		e.must(http.StatusCreated, s, "POST", path, map[string]any{"email": p.Email, "orgRole": "member"})
	}
	e.giveUp(ivyPerson.Email)
	failed := map[any]any{}
	for _, i := range e.must(http.StatusOK, s, "GET", path, nil).body["invitations"].([]any) {
		in := i.(map[string]any)
		failed[in["email"]] = in["mailFailed"]
	}
	if failed[ivyPerson.Email] != true || failed[danPerson.Email] != nil {
		t.Errorf("invitations whose mail failed = %v, want only %s", failed, ivyPerson.Email)
	}

	ask := func(email string) string {
		r := e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": email})
		return r.raw
	}
	first := ask(ownerPerson.Email)
	e.giveUp(ownerPerson.Email)
	if again, unknown := ask(ownerPerson.Email), ask(nobodyPerson.Email); again != first || unknown != first {
		t.Errorf("answers after a sign-in link was given up: %s, %s, first %s", again, unknown, first)
	}
}

// US-R382 AC-6: signing in through a provider with the address of an account
// makes another person. The account, its password and its memberships stay the
// account's: an address alone never links the two.
func TestAProviderSignInIsNeverLinkedToAnAccountByAddress(t *testing.T) {
	e := newEnv(t, true)
	s := e.account(ownerPerson)
	e.must(http.StatusCreated, s, "POST", "/api/v1/organisations", map[string]string{"name": acme.Name})
	own := e.must(http.StatusOK, s, "GET", "/api/v1/me", nil).body["person"].(map[string]any)["id"].(string)

	store := orgs.NewStore(e.app)
	id := auth.Identity{Issuer: "https://idp.example.test", Sub: "someone", Email: ownerPerson.Email, DisplayName: ownerPerson.Name}
	first, err := store.Login(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.Login(e.ctx, id)
	if err != nil || again.ID != first.ID {
		t.Errorf("the second sign-in = %s, %v, want %s", again.ID, err, first.ID)
	}
	if first.ID.String() == own {
		t.Fatal("the provider's person took over the account with the same address")
	}
	var members int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.org_members where person_id = $1`, first.ID).Scan(&members); err != nil || members != 0 {
		t.Errorf("the provider's person got %d memberships, %v", members, err)
	}
	e.must(http.StatusOK, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": ownerPerson.Email, "password": password})
}
