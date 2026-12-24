//go:build integration

package app

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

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
	t.Setenv("RESONANS_DELIVERY_TOKEN", "test-delivery-token-0123456789abcdef")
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
func TestRunWithAccountsWithoutMail(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	_, scopedDSN := testpg.PoolDSN(t)
	t.Setenv("DATABASE_URL", scopedDSN)
	t.Setenv("PUBLIC_URL", base)
	t.Setenv("RESONANS_ORG_CREATION", "operator")
	stop := start(t, ctx, base)
	defer func() { _ = stop() }()
	code, body := fetch(t, http.MethodGet, base+"/api/v1/auth/config", nil)
	if code != http.StatusOK || !strings.Contains(body, `"email":false`) || !strings.Contains(body, `"accounts":true`) ||
		!strings.Contains(body, `"organisationCreation":false`) {
		t.Errorf("config = %d %s", code, body)
	}
}
