package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/accounts"
	resmail "github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/ratelimit"
)

// accountsEnv clears every accounts setting, so a test sets only its own.
func accountsEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"NODE_ENV", "PUBLIC_URL", "RESONANS_INSTALLATION_NAME", "RESONANS_EDITOR_URL", "RESONANS_SUPPORT_EMAIL",
		"RESONANS_SELF_REGISTRATION", "RESONANS_SSO_NAME", "RESONANS_LIMIT_SIGNIN_ACCOUNT", "RESONANS_LIMIT_SIGNIN_SOURCE",
		"RESONANS_LIMIT_MAIL", "RESONANS_TRUSTED_PROXIES", "RESONANS_SMTP_HOST", "RESONANS_SMTP_PORT",
		"RESONANS_SMTP_SECURITY", "RESONANS_SMTP_USER", "RESONANS_SMTP_PASSWORD", "RESONANS_SMTP_PASSWORD_FILE",
		"RESONANS_MAIL_FROM", "RESONANS_MAIL_FROM_NAME", "RESONANS_MAIL_POLL", "RESONANS_DOCS_URL", "RESONANS_CHANGELOG_URL", "RESONANS_ISSUES_URL",
		"RESONANS_THEME_INK", "RESONANS_THEME_SELECTION", "RESONANS_THEME_SELECTION_SOFT", "RESONANS_THEME_ACCENT", "RESONANS_THEME_SUCCESS",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("PUBLIC_URL", "http://localhost:3000")
}

func TestAccountsDefaults(t *testing.T) {
	accountsEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Accounts
	if a.Installation != "Resotone" || a.EditorURL != "http://localhost:3000" || !a.SelfRegistration ||
		a.Limits != accounts.DefaultLimits || len(a.TrustedProxies) == 0 || a.MailEnabled() || a.SSOName != "single sign-on" {
		t.Errorf("defaults = %+v", a)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings = %v", cfg.Warnings)
	}
}

// The operator's links are only made when somebody said where Studio is.
func TestStudiosAddressIsKnownFromEitherSetting(t *testing.T) {
	for _, c := range []struct {
		editor, public string
		defaulted      bool
	}{
		{"", "", true},
		{"", "https://cms.example.test", false},
		{"https://studio.example.test", "", false},
	} {
		accountsEnv(t)
		t.Setenv("RESONANS_EDITOR_URL", c.editor)
		t.Setenv("PUBLIC_URL", c.public)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Accounts.EditorURLDefaulted != c.defaulted {
			t.Errorf("editor %q, public %q: defaulted = %t", c.editor, c.public, cfg.Accounts.EditorURLDefaulted)
		}
	}
}

func TestAccountsSettings(t *testing.T) {
	accountsEnv(t)
	dir := t.TempDir()
	pw := filepath.Join(dir, "pw")
	if err := os.WriteFile(pw, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"NODE_ENV": "production", "RESONANS_INSTALLATION_NAME": "Acme CMS", "RESONANS_EDITOR_URL": "https://studio.example.test",
		"RESONANS_SUPPORT_EMAIL": helpPerson.Email, "RESONANS_SELF_REGISTRATION": "off", "RESONANS_SSO_NAME": "Acme login",
		"RESONANS_LIMIT_SIGNIN_ACCOUNT": "5/10m", "RESONANS_LIMIT_SIGNIN_SOURCE": "50/1h", "RESONANS_LIMIT_MAIL": "3/1h", "RESONANS_LIMIT_DELIVERY_SOURCE": "7/2m",
		"RESONANS_TRUSTED_PROXIES": "10.1.0.0/16, 192.0.2.7/32", "RESONANS_SMTP_HOST": "smtp.example.test",
		"RESONANS_SMTP_SECURITY": "tls", "RESONANS_SMTP_USER": "studio", "RESONANS_SMTP_PASSWORD_FILE": pw,
		"RESONANS_MAIL_FROM": studioPerson.Email, "RESONANS_MAIL_POLL": "250ms",
	} {
		t.Setenv(k, v)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Accounts
	if a.Installation != "Acme CMS" || a.SelfRegistration || a.SupportAddress != helpPerson.Email || a.SSOName != "Acme login" {
		t.Errorf("accounts = %+v", a)
	}
	if a.Limits.Account != (ratelimit.Rule{Limit: 5, Window: 10 * time.Minute}) || a.Limits.Mail.Limit != 3 || a.Limits.Source.Window != time.Hour {
		t.Errorf("limits = %+v", a.Limits)
	}
	if cfg.DeliveryLimit != (ratelimit.Rule{Limit: 7, Window: 2 * time.Minute}) {
		t.Errorf("delivery limit = %v", cfg.DeliveryLimit)
	}
	if len(a.TrustedProxies) != 2 || a.TrustedProxies[1].String() != "192.0.2.7/32" {
		t.Errorf("proxies = %v", a.TrustedProxies)
	}
	s := a.SMTP
	if a.MailPoll != 250*time.Millisecond {
		t.Errorf("mail poll = %v", a.MailPoll)
	}
	if s.Host != "smtp.example.test" || s.Port != 465 || s.Security != resmail.TLS || s.Password != "s3cret" || s.FromName != "Acme CMS" || !a.MailEnabled() {
		t.Errorf("smtp = %+v", s)
	}
	t.Setenv("RESONANS_TRUSTED_PROXIES", "none")
	t.Setenv("RESONANS_SMTP_PORT", "2525")
	if cfg, err = Load(); err != nil || cfg.Accounts.TrustedProxies != nil || cfg.Accounts.SMTP.Port != 2525 {
		t.Errorf("none / port = %v, %+v", err, cfg)
	}
}

// Optional settings that are wrong are warnings with the default used; a
// setting that turns a feature on wrongly refuses the start.
func TestAccountsProblems(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		fail string // a part of the error, or "" for none
		warn string // a part of a warning
	}{
		{"long name", map[string]string{"RESONANS_INSTALLATION_NAME": strings.Repeat("x", 101)}, "", "RESONANS_INSTALLATION_NAME"},
		{"support", map[string]string{"RESONANS_SUPPORT_EMAIL": "Help <" + helpPerson.Email + ">"}, "", "RESONANS_SUPPORT_EMAIL"},
		{"limit", map[string]string{"RESONANS_LIMIT_MAIL": "lots"}, "", "RESONANS_LIMIT_MAIL"},
		{"mail poll", map[string]string{"RESONANS_SMTP_HOST": "h", "RESONANS_MAIL_FROM": aPerson.Email, "RESONANS_MAIL_POLL": "1ms"}, "", "RESONANS_MAIL_POLL"},
		{"orphan port", map[string]string{"RESONANS_SMTP_PORT": "25"}, "", "RESONANS_SMTP_PORT"},
		{"plain smtp in production", map[string]string{"NODE_ENV": "production", "PUBLIC_URL": "https://cms.example.test", "RESONANS_SMTP_HOST": "h", "RESONANS_SMTP_SECURITY": "none", "RESONANS_MAIL_FROM": aPerson.Email}, "", "unencrypted"},
		{"http editor without mail", map[string]string{"NODE_ENV": "production"}, "", "RESONANS_EDITOR_URL"},
		{"registration", map[string]string{"RESONANS_SELF_REGISTRATION": "maybe"}, "RESONANS_SELF_REGISTRATION", ""},
		{"proxies", map[string]string{"RESONANS_TRUSTED_PROXIES": "10.0.0.1"}, "RESONANS_TRUSTED_PROXIES", ""},
		{"editor url", map[string]string{"RESONANS_EDITOR_URL": "studio"}, "RESONANS_EDITOR_URL", ""},
		{"http editor with mail", map[string]string{"NODE_ENV": "production", "RESONANS_SMTP_HOST": "h", "RESONANS_MAIL_FROM": aPerson.Email}, "must be https", ""},
		{"security", map[string]string{"RESONANS_SMTP_HOST": "h", "RESONANS_SMTP_SECURITY": "ssl", "RESONANS_MAIL_FROM": aPerson.Email}, "RESONANS_SMTP_SECURITY", ""},
		{"port", map[string]string{"RESONANS_SMTP_HOST": "h", "RESONANS_SMTP_PORT": "70000", "RESONANS_MAIL_FROM": aPerson.Email}, "RESONANS_SMTP_PORT", ""},
		{"from", map[string]string{"RESONANS_SMTP_HOST": "h"}, "RESONANS_MAIL_FROM", ""},
		{"from name", map[string]string{"RESONANS_SMTP_HOST": "h", "RESONANS_MAIL_FROM": aPerson.Email, "RESONANS_MAIL_FROM_NAME": "a\nBcc: x"}, "RESONANS_MAIL_FROM_NAME", ""},
		{"password in plain", map[string]string{"RESONANS_SMTP_HOST": "h", "RESONANS_SMTP_SECURITY": "none", "RESONANS_SMTP_USER": "u", "RESONANS_SMTP_PASSWORD": "p", "RESONANS_MAIL_FROM": aPerson.Email}, "plain text", ""},
		{"user alone", map[string]string{"RESONANS_SMTP_HOST": "h", "RESONANS_SMTP_USER": "u", "RESONANS_MAIL_FROM": aPerson.Email}, "set together", ""},
		{"both password forms", map[string]string{"RESONANS_SMTP_PASSWORD": "p", "RESONANS_SMTP_PASSWORD_FILE": "/x"}, "not both", ""},
		{"missing password file", map[string]string{"RESONANS_SMTP_PASSWORD_FILE": "/does/not/exist"}, "RESONANS_SMTP_PASSWORD_FILE", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accountsEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if tc.fail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("err = %v, want one about %s", err, tc.fail)
				}
				if strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "=p") {
					t.Errorf("an error shows a secret: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(cfg.Warnings, "\n"), tc.warn) {
				t.Errorf("warnings = %v, want one about %s", cfg.Warnings, tc.warn)
			}
		})
	}
}

// The installation settings Studio is told about: name and support address
// from the accounts settings, Help links from the source address, and the theme.
func TestInstallationSettings(t *testing.T) {
	accountsEnv(t)
	t.Setenv("RESONANS_SOURCE_URL", "https://github.com/example/resotone")
	t.Setenv("RESONANS_SUPPORT_EMAIL", "help@example.test")
	t.Setenv("RESONANS_DOCS_URL", "ftp://docs")
	t.Setenv("RESONANS_THEME_SELECTION", "#4fd1c5")
	t.Setenv("RESONANS_THEME_ACCENT", "coral")
	t.Setenv("RESONANS_BIN_RETENTION_DAYS", "14")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	in := cfg.Installation
	if in.Name != "Resotone" || in.SupportAddress != "help@example.test" || in.BinRetentionDays != 14 || in.PublicURL != "http://localhost:3000" {
		t.Errorf("installation = %+v", in)
	}
	if in.Links.Documentation != "" || in.Links.ReportProblem != "https://github.com/example/resotone/issues/new" {
		t.Errorf("links = %+v", in.Links)
	}
	if in.Theme.Selection != "#4fd1c5" || in.Theme.Accent != "#e94560" {
		t.Errorf("theme = %+v", in.Theme)
	}
	if len(cfg.Warnings) != 2 {
		t.Errorf("warnings = %v, want the docs address and the accent", cfg.Warnings)
	}
}
