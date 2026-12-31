//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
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
