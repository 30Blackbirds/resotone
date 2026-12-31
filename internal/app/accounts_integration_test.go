//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/accounts"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/e2efake"
	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// A database and no OpenID Connect: Resotone's own accounts are the sign-in.
// With a mail server set, the worker runs and stops with Run; without dev
// auth, nothing but a session or a key gets in.
func TestRunWithAccountsOnly(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	pool, scopedDSN := testpg.PoolDSN(t)
	t.Setenv("DATABASE_URL", scopedDSN)
	t.Setenv("RESONANS_DEV_AUTH", "")
	t.Setenv("PUBLIC_URL", base)
	// Nobody listens on port 1: every send fails and is retried later.
	t.Setenv("RESONANS_SMTP_HOST", "127.0.0.1")
	t.Setenv("RESONANS_SMTP_PORT", "1")
	t.Setenv("RESONANS_SMTP_SECURITY", "none")
	t.Setenv("RESONANS_MAIL_FROM", studioPerson.Email)
	stop := start(t, ctx, base)

	code, body := fetch(t, http.MethodGet, base+"/api/v1/auth/config", nil)
	if code != http.StatusOK || !strings.Contains(body, `"email":true`) || !strings.Contains(body, `"selfRegistration":true`) || !strings.Contains(body, `"organisationCreation":true`) {
		t.Fatalf("config = %d %s", code, body)
	}
	if code, _ := fetch(t, http.MethodGet, base+"/api/v1/me", map[string]string{"X-Dev-Tenant": "00000000-0000-0000-0000-000000000001"}); code != http.StatusUnauthorized {
		t.Errorf("dev header without dev auth = %d, want 401", code)
	}
	resp, err := http.Post(base+"/api/v1/auth/accounts", "application/json",
		bytes.NewBufferString(`{"name":"`+majaPerson.Name+`","email":"`+majaPerson.Email+`","password":"correct horse battery"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("sign up = %d", resp.StatusCode)
	}
	// The worker picks the mail up and records the failed try.
	deadline := time.Now().Add(15 * time.Second)
	for {
		var attempts int
		_ = pool.QueryRow(ctx, `select attempts from resonans_app.mail_outbox where to_addr = '`+majaPerson.Email+`'`).Scan(&attempts)
		if attempts > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the mail worker never tried the queued mail")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := stop(); err != nil {
		t.Errorf("Run = %v", err)
	}
}

// Without a mail server the accounts still work for invitations by link, and
// the config says mail is off, and that only the operator makes organisations.
// An account signs in with its password as ever (US-R381 AC-1).
func TestRunWithAccountsWithoutMail(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	pool, scopedDSN := testpg.PoolDSN(t)
	t.Setenv("DATABASE_URL", scopedDSN)
	t.Setenv("RESONANS_DEV_AUTH", "")
	t.Setenv("RESONANS_SMTP_HOST", "")
	t.Setenv("PUBLIC_URL", base)
	t.Setenv("RESONANS_ORG_CREATION", "operator")
	stop := start(t, ctx, base)
	defer func() { _ = stop() }()
	code, body := fetch(t, http.MethodGet, base+"/api/v1/auth/config", nil)
	if code != http.StatusOK || !strings.Contains(body, `"email":false`) || !strings.Contains(body, `"accounts":true`) ||
		!strings.Contains(body, `"organisationCreation":false`) {
		t.Errorf("config = %d %s", code, body)
	}

	const password = "correct horse battery"
	now := time.Now()
	if err := accounts.NewPostgresStore(pool).CreateAccount(ctx, accounts.Account{
		ID: uuid.New(), Name: majaPerson.Name, Email: majaPerson.Email, PasswordHash: accounts.HashPassword(password), ConfirmedAt: &now,
	}, now); err != nil {
		t.Fatal(err)
	}
	signIn := func(password string) (int, string) {
		t.Helper()
		payload, err := json.Marshal(map[string]string{"email": majaPerson.Email, "password": password})
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.Post(base+"/api/v1/auth/sign-in", "application/json", bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out struct{ Token string }
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out.Token
	}
	if code, token := signIn("another long password"); code != http.StatusUnauthorized || token != "" {
		t.Errorf("a wrong password = %d", code)
	}
	code, token := signIn(password)
	if code != http.StatusOK || token == "" {
		t.Fatalf("sign in = %d", code)
	}
	if code, body := fetch(t, http.MethodGet, base+"/api/v1/me", map[string]string{"Authorization": "Bearer " + token}); code != http.StatusOK || !strings.Contains(body, majaPerson.Name) {
		t.Errorf("signed in, me = %d %s", code, body)
	}
}

// adminOutput runs an operator command and returns the link it printed, or "",
// and its log, which is on the same stdout, one JSON object a line.
func adminOutput(t *testing.T, cmd string, o AdminOptions) (link, log string, err error) {
	t.Helper()
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatal(perr)
	}
	stdout := os.Stdout
	os.Stdout = w
	err = Admin(t.Context(), cmd, o)
	os.Stdout = stdout
	_ = w.Close()
	out, perr := io.ReadAll(r)
	if perr != nil {
		t.Fatal(perr)
	}
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "{"):
			log += line + "\n"
		case strings.HasPrefix(line, "https://"):
			link = line
		}
	}
	return link, log, err
}

// US-R014 AC-3 and AC-6, US-R073 AC-8 to AC-10, US-R381 AC-3 and AC-4: on an
// installation with neither mail nor single sign-on the operator makes the
// first owner, and helps somebody back in who forgot their password, with
// links from the command line.
func TestTheOperatorsLinksWithoutMail(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	pool, scopedDSN := testpg.PoolDSN(t)
	for k, v := range map[string]string{
		"DATABASE_URL": scopedDSN, "RESONANS_DEV_AUTH": "", "RESONANS_SMTP_HOST": "", "PUBLIC_URL": base, "LOG_LEVEL": "info",
		"RESONANS_EDITOR_URL": "https://studio.example.test", "RESONANS_ORG_CREATION": "operator",
	} {
		t.Setenv(k, v)
	}
	stop := start(t, ctx, base)
	defer func() { _ = stop() }()

	post := func(path string, body map[string]string, token string) (int, string) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	signIn := func(password string) (int, string) {
		t.Helper()
		code, body := post("/api/v1/auth/sign-in", map[string]string{"email": majaPerson.Email, "password": password}, "")
		var out struct{ Token string }
		_ = json.Unmarshal([]byte(body), &out)
		return code, out.Token
	}
	me := func(token string) (int, string) {
		t.Helper()
		return fetch(t, http.MethodGet, base+"/api/v1/me", map[string]string{"Authorization": "Bearer " + token})
	}
	// rows is what the database holds of the two kinds of link, as text.
	rows := func() string {
		t.Helper()
		var all string
		if err := pool.QueryRow(ctx, `select coalesce((select string_agg(i::text, ' ') from resonans_app.org_invitations i), '') ||
			coalesce((select string_agg(l::text, ' ') from resonans_app.auth_links l), '')`).Scan(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	// secretOf is the token of a link that was printed, after checking that it
	// is in no log line and not in the database.
	secretOf := func(link, page, log string) string {
		t.Helper()
		token, ok := strings.CutPrefix(link, "https://studio.example.test/"+page+"#")
		if !ok || token == "" {
			t.Fatalf("no link to /%s was printed", page)
		}
		if strings.Contains(log, token) || strings.Contains(log, majaPerson.Email) || !strings.Contains(log, "created_by_operator") {
			t.Error("the log has the link or the address, or lacks the action")
		}
		if strings.Contains(rows(), token) {
			t.Error("the database holds the link itself")
		}
		return token
	}
	invite := AdminOptions{Org: agency.Slug, Email: majaPerson.Email, Role: "owner"}

	// Nothing is made for an organisation or an account that is not there.
	for cmd, o := range map[string]AdminOptions{"invite": invite, "password-link": {Email: majaPerson.Email}} {
		if link, _, err := adminOutput(t, cmd, o); err == nil || link != "" || rows() != "" {
			t.Errorf("%s with nothing there = %v", cmd, err)
		}
	}

	// The first owner.
	if _, _, err := adminOutput(t, "org-create", AdminOptions{Name: agency.Name, Slug: agency.Slug}); err != nil {
		t.Fatal(err)
	}
	link, log, err := adminOutput(t, "invite", invite)
	if err != nil {
		t.Fatal(err)
	}
	invitation := secretOf(link, "invite", log)
	const first, second = "correct horse battery", "a brand new password"
	account := map[string]string{"name": majaPerson.Name, "password": first, "invitation": invitation}
	code, body := post("/api/v1/auth/accounts", account, "")
	var created struct {
		SignedIn   struct{ Token string }
		Acceptance struct{ OrgID, OrgRole string }
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || code != http.StatusCreated || created.Acceptance.OrgRole != "owner" || created.SignedIn.Token == "" {
		t.Fatalf("an account by the link = %d, %v, role %q", code, err, created.Acceptance.OrgRole)
	}
	if code, _ := post("/api/v1/auth/accounts", account, ""); code != http.StatusConflict {
		t.Errorf("the link a second time = %d, want 409", code)
	}
	if code, body := post("/api/v1/organisations/"+created.Acceptance.OrgID+"/projects", map[string]string{"name": "Site"}, created.SignedIn.Token); code != http.StatusCreated {
		t.Errorf("the first owner makes a project = %d %s", code, body)
	}
	if code, _ := signIn(first); code != http.StatusOK {
		t.Errorf("the first owner signs in = %d", code)
	}

	// The forgotten password.
	if link, log, err = adminOutput(t, "password-link", AdminOptions{Email: majaPerson.Email}); err != nil {
		t.Fatal(err)
	}
	reset := map[string]string{"token": secretOf(link, "reset-password", log), "password": second}
	if code, body := post("/api/v1/auth/password/reset", reset, ""); code >= 300 {
		t.Fatalf("reset = %d %s", code, body)
	}
	if code, _ := post("/api/v1/auth/password/reset", reset, ""); code != http.StatusGone {
		t.Errorf("the link a second time = %d, want 410", code)
	}
	if code, _ := me(created.SignedIn.Token); code != http.StatusUnauthorized {
		t.Errorf("the session from before = %d, want 401", code)
	}
	if code, _ := signIn(first); code != http.StatusUnauthorized {
		t.Errorf("the old password = %d, want 401", code)
	}
	code, session := signIn(second)
	if code != http.StatusOK {
		t.Fatalf("the new password = %d", code)
	}
	if code, body := me(session); code != http.StatusOK || !strings.Contains(body, agency.Name) {
		t.Errorf("back in = %d %s", code, body)
	}

	// With a mail server the commands work the same and send nothing. A link
	// does not let in somebody who is disabled, as a mailed one does not.
	t.Setenv("RESONANS_SMTP_HOST", "127.0.0.1")
	t.Setenv("RESONANS_MAIL_FROM", studioPerson.Email)
	if _, _, err := adminOutput(t, "invite", AdminOptions{Org: agency.Slug, Email: studioPerson.Email, Role: "admin"}); err != nil {
		t.Errorf("invite with mail = %v", err)
	}
	if _, err := pool.Exec(ctx, `update resonans_app.org_members set status = 'disabled'`); err != nil {
		t.Fatal(err)
	}
	if link, log, err = adminOutput(t, "password-link", AdminOptions{Email: majaPerson.Email}); err != nil {
		t.Fatalf("password-link with mail = %v", err)
	}
	reset["token"] = secretOf(link, "reset-password", log)
	if code, body := post("/api/v1/auth/password/reset", reset, ""); code >= 300 {
		t.Errorf("reset while disabled = %d %s", code, body)
	}
	if code, _ := signIn(second); code != http.StatusForbidden {
		t.Errorf("disabled, signing in = %d, want 403", code)
	}
	var queued int
	if err := pool.QueryRow(ctx, `select count(*) from resonans_app.mail_outbox`).Scan(&queued); err != nil || queued != 0 {
		t.Errorf("%d mails queued, %v", queued, err)
	}
}

// US-R380 AC-3 and US-R381 AC-6: the start says whether mail can be sent and
// through which server, and never the user or the password.
func TestTheStartSaysWhetherMailIsOn(t *testing.T) {
	ctx := context.Background()
	pool, _ := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	start := func(a config.Accounts) string {
		t.Helper()
		var log bytes.Buffer
		_, stop, err := newAccounts(ctx, &config.Config{Accounts: a}, pool, nil, false, slog.New(slog.NewTextHandler(&log, nil)))
		if err != nil {
			t.Fatal(err)
		}
		stop()
		return log.String()
	}
	const user, secret = "mail-user", "a-test-mail-password"
	on := start(config.Accounts{SMTP: mail.SMTPConfig{
		Host: "127.0.0.1", Port: 2525, Security: mail.StartTLS, User: user, Password: secret, From: studioPerson.Email,
	}})
	for _, want := range []string{"level=INFO msg=email_sending_on", "host=127.0.0.1", "port=2525", "security=starttls"} {
		if !strings.Contains(on, want) {
			t.Errorf("with a mail server the start does not say %q:\n%s", want, on)
		}
	}
	if strings.Contains(on, user) || strings.Contains(on, secret) || strings.Contains(on, "email_sending_off") {
		t.Errorf("with a mail server the start says too much:\n%s", on)
	}
	off := start(config.Accounts{})
	if !strings.Contains(off, "level=WARN msg=email_sending_off") || !strings.Contains(off, "RESONANS_SMTP_HOST") || strings.Contains(off, "email_sending_on") {
		t.Errorf("without a mail server the start says:\n%s", off)
	}
}

// US-R380 AC-4: `resotone admin mail-check` sends one mail through the
// configured server at once, and names the server and the step when it cannot.
func TestAdminMailCheck(t *testing.T) {
	ctx := t.Context()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	devEnv(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	box := e2efake.NewMailbox()
	go func() { _ = (&e2efake.SMTPSink{Box: box, Logger: slog.New(slog.DiscardHandler)}).Serve(ctx, l) }()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	for k, v := range map[string]string{
		"DATABASE_URL": dsn, "RESONANS_SMTP_HOST": "127.0.0.1", "RESONANS_SMTP_PORT": port, "RESONANS_SMTP_SECURITY": "none",
		"RESONANS_MAIL_FROM": studioPerson.Email, "RESONANS_LIMIT_MAIL": "1/1h",
	} {
		t.Setenv(k, v)
	}
	check := func() error { return Admin(ctx, "mail-check", AdminOptions{To: majaPerson.Email}) }

	t.Setenv("RESONANS_SMTP_PORT", "1")
	if err := check(); err == nil || !strings.Contains(err.Error(), "127.0.0.1:1 (none)") || !strings.Contains(err.Error(), "connect") {
		t.Errorf("with nobody listening = %v", err)
	}
	t.Setenv("RESONANS_SMTP_PORT", port)
	if err := check(); err != nil {
		t.Fatal(err)
	}
	if got := box.For(majaPerson.Email); len(got) != 1 || !strings.HasPrefix(got[0].Subject, "Test mail") {
		t.Errorf("received %+v", got)
	}
	if err := check(); err == nil || len(box.For(majaPerson.Email)) != 1 {
		t.Errorf("over the address's mail limit = %v", err)
	}
	var queued int
	if err := pool.QueryRow(ctx, `select count(*) from resonans_app.mail_outbox`).Scan(&queued); err != nil || queued != 0 {
		t.Errorf("%d mails queued, %v", queued, err)
	}
}
