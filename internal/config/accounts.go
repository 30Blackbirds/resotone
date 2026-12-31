package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/accounts"
	resmail "github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/ratelimit"
)

// Accounts are the settings of Resotone's own sign-in and mail (US-R380,
// US-R381, US-R387). Every one is documented in .env.example.
type Accounts struct {
	// Installation is the name in mails and on the sign-in screens
	// (RESONANS_INSTALLATION_NAME, default "Resotone").
	Installation string
	// EditorURL is Studio's address, where mailed links point
	// (RESONANS_EDITOR_URL, default PUBLIC_URL).
	EditorURL string
	// EditorURLDefaulted is that neither is set, so EditorURL is only right for
	// a server and a Studio on this machine.
	EditorURLDefaulted bool
	// SupportAddress is shown to people who need help (RESONANS_SUPPORT_EMAIL).
	SupportAddress string
	// SelfRegistration lets anyone create an account
	// (RESONANS_SELF_REGISTRATION=open, the default, or off). It needs mail.
	SelfRegistration bool
	// SSOName is the provider's name on the single sign-on button, after
	// "Continue with" (RESONANS_SSO_NAME).
	SSOName string
	// Limits are the sign-in rate limits (RESONANS_LIMIT_SIGNIN_ACCOUNT,
	// RESONANS_LIMIT_SIGNIN_SOURCE, RESONANS_LIMIT_MAIL), like 10/15m.
	Limits accounts.Limits
	// TrustedProxies are the networks whose X-Forwarded-For names a request's
	// source (RESONANS_TRUSTED_PROXIES, CIDRs, or "none"; default the
	// loopback and private ranges).
	TrustedProxies []netip.Prefix
	// SMTP is the mail server; Host empty means the installation sends no mail.
	SMTP resmail.SMTPConfig
	// MailPoll (RESONANS_MAIL_POLL) is how often the mail worker looks at the
	// outbox; 0 keeps the worker's default of 10 seconds.
	MailPoll time.Duration
}

// MailEnabled reports whether a mail server is configured.
func (a Accounts) MailEnabled() bool { return a.SMTP.Host != "" }

// problems collects what is wrong with the settings: errors refuse the start,
// warnings are logged and the default is used. Each is one line that names the
// setting and never its value when the value is a secret.
type problems struct {
	errs     []error
	warnings []string
}

func (p *problems) fail(name, format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, args...)))
}

func (p *problems) warn(name, format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf("%s: %s", name, fmt.Sprintf(format, args...)))
}

// secretSetting is Secret for a setting that Load reads.
func secretSetting(p *problems, name string) string {
	v, err := Secret(name)
	if err != nil {
		p.errs = append(p.errs, err)
	}
	return v
}

// Secret reads a secret setting: NAME, or the content of the file NAME_FILE
// names, without its last line break. Both set is an error, and so is a file
// that cannot be read or is empty: either would leave the secret unset without
// a word. Every secret setting is read here, so every one can be a file.
func Secret(name string) (string, error) {
	v, file := getenvOptional(name), getenvOptional(name+"_FILE")
	if file == "" {
		return v, nil
	}
	if v != "" {
		return "", fmt.Errorf("%s: set either %s or %s_FILE, not both", name, name, name)
	}
	b, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return "", fmt.Errorf("%s_FILE: cannot read the file: %w", name, errors.Unwrap(err))
	}
	if v = strings.TrimRight(string(b), "\r\n"); v == "" {
		return "", fmt.Errorf("%s_FILE: the file is empty", name)
	}
	return v, nil
}

func plainAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && a.Name == ""
}

// loadAccounts reads the accounts settings into c.Accounts and returns what
// is wrong with them.
func (c *Config) loadAccounts() problems {
	var p problems
	a := Accounts{
		Installation: getenv("RESONANS_INSTALLATION_NAME", "Resotone"),
		EditorURL:    getenv("RESONANS_EDITOR_URL", c.PublicURL),
		SSOName:      getenv("RESONANS_SSO_NAME", "single sign-on"),
		Limits:       accounts.DefaultLimits,

		EditorURLDefaulted: getenvOptional("RESONANS_EDITOR_URL") == "" && getenvOptional("PUBLIC_URL") == "",
	}
	if strings.ContainsAny(a.Installation, "\r\n") || len(a.Installation) > 100 {
		p.warn("RESONANS_INSTALLATION_NAME", "must be one line of at most 100 characters; using Resotone")
		a.Installation = "Resotone"
	}
	if v := getenvOptional("RESONANS_SUPPORT_EMAIL"); v != "" {
		if plainAddress(v) {
			a.SupportAddress = v
		} else {
			p.warn("RESONANS_SUPPORT_EMAIL", "is not one email address; no support address is shown")
		}
	}
	switch v := getenv("RESONANS_SELF_REGISTRATION", "open"); v {
	case "open":
		a.SelfRegistration = true
	case "off":
	default:
		p.fail("RESONANS_SELF_REGISTRATION", "must be open or off, got %q", v)
	}
	for _, l := range []struct {
		name string
		rule *ratelimit.Rule
	}{
		{"RESONANS_LIMIT_SIGNIN_ACCOUNT", &a.Limits.Account},
		{"RESONANS_LIMIT_SIGNIN_SOURCE", &a.Limits.Source},
		{"RESONANS_LIMIT_MAIL", &a.Limits.Mail},
		{"RESONANS_LIMIT_DELIVERY_SOURCE", &c.DeliveryLimit},
	} {
		if v := getenvOptional(l.name); v != "" {
			r, err := ratelimit.ParseRule(v)
			if err != nil {
				p.warn(l.name, "%v; using %s", err, l.rule)
				continue
			}
			*l.rule = r
		}
	}
	a.TrustedProxies = ratelimit.DefaultTrustedProxies
	if v := getenvOptional("RESONANS_TRUSTED_PROXIES"); v == "none" {
		a.TrustedProxies = nil
	} else if v != "" {
		a.TrustedProxies = nil
		for _, s := range splitList(v) {
			pfx, err := netip.ParsePrefix(s)
			if err != nil {
				p.fail("RESONANS_TRUSTED_PROXIES", "%q is not a network like 10.0.0.0/8", s)
				continue
			}
			a.TrustedProxies = append(a.TrustedProxies, pfx.Masked())
		}
	}
	c.loadSMTP(&p, &a)
	// Mailed links sign people in, so with mail on they must be https in
	// production. Without mail a link is only shown to an inviter.
	if u, err := url.Parse(a.EditorURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		p.fail("RESONANS_EDITOR_URL", "must be Studio's absolute http(s) address")
	} else if c.IsProduction() && u.Scheme != "https" {
		if a.MailEnabled() {
			p.fail("RESONANS_EDITOR_URL", "must be https in production: mailed links sign people in")
		} else {
			p.warn("RESONANS_EDITOR_URL", "is not https; invitation links shown to inviters use it")
		}
	}
	c.Accounts = a
	return p
}

// loadSMTP reads the mail server. Once a host is set, mail is a feature the
// operator turned on, so every mail setting is required to be right.
func (c *Config) loadSMTP(p *problems, a *Accounts) {
	s := resmail.SMTPConfig{
		Host:     getenvOptional("RESONANS_SMTP_HOST"),
		User:     getenvOptional("RESONANS_SMTP_USER"),
		Password: secretSetting(p, "RESONANS_SMTP_PASSWORD"),
		From:     getenvOptional("RESONANS_MAIL_FROM"),
		FromName: getenv("RESONANS_MAIL_FROM_NAME", a.Installation),
	}
	if s.Host == "" {
		for _, name := range []string{"RESONANS_SMTP_PORT", "RESONANS_SMTP_SECURITY", "RESONANS_SMTP_USER", "RESONANS_MAIL_FROM"} {
			if getenvOptional(name) != "" {
				p.warn(name, "is set but RESONANS_SMTP_HOST is not, so no mail is sent")
			}
		}
		return
	}
	sec, ok := resmail.ParseSecurity(getenvOptional("RESONANS_SMTP_SECURITY"))
	if !ok {
		p.fail("RESONANS_SMTP_SECURITY", "must be starttls, tls or none")
	}
	s.Security = sec
	s.Port = map[resmail.Security]int{resmail.StartTLS: 587, resmail.TLS: 465, resmail.None: 25}[sec]
	if v := getenvOptional("RESONANS_SMTP_PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			p.fail("RESONANS_SMTP_PORT", "must be a port number, got %q", v)
		}
		s.Port = n
	}
	if s.From == "" || !plainAddress(s.From) {
		p.fail("RESONANS_MAIL_FROM", "must be the sender's email address when RESONANS_SMTP_HOST is set")
	}
	if strings.ContainsAny(s.FromName, "\r\n") {
		p.fail("RESONANS_MAIL_FROM_NAME", "must be one line")
	}
	if sec == resmail.None && s.User != "" {
		p.fail("RESONANS_SMTP_SECURITY", "is none, which would send RESONANS_SMTP_USER's password in plain text")
	}
	if (s.User == "") != (s.Password == "") {
		p.fail("RESONANS_SMTP_USER", "and RESONANS_SMTP_PASSWORD must be set together")
	}
	if v := getenvOptional("RESONANS_MAIL_POLL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 100*time.Millisecond || d > 10*time.Minute {
			p.warn("RESONANS_MAIL_POLL", "must be a duration from 100ms to 10m, got %q; using 10s", v)
		} else {
			a.MailPoll = d
		}
	}
	if sec == resmail.None && c.IsProduction() {
		p.warn("RESONANS_SMTP_SECURITY", "is none: mail leaves this server unencrypted")
	}
	a.SMTP = s
}
