package main

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/app"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// The help text describes the product, not who made it (US-R384 AC-8, US-R385 AC-5).
func TestHelpTextIsNeutral(t *testing.T) {
	var out strings.Builder
	usage(&out)
	if !strings.Contains(out.String(), "resotone seed") {
		t.Fatalf("the help text lists no commands: %q", out.String())
	}
	if found := testfake.NotNeutral(out.String()); found != nil {
		t.Errorf("the help text names %q", found)
	}
}

// Every operator command and what it needs is in the help text.
func TestHelpListsEveryAdminCommand(t *testing.T) {
	var out strings.Builder
	usage(&out)
	for _, c := range app.AdminCommands {
		if !strings.Contains(out.String(), "resotone admin "+c+" ") && !strings.Contains(out.String(), "resotone admin "+c+"\n") {
			t.Errorf("the help text lacks %s", c)
		}
	}
}

// The flags of the commands that make a link reach them: without a place in
// Studio to point at, each stops there and not at a missing flag.
func TestAdminLinkFlags(t *testing.T) {
	for _, name := range []string{"RESONANS_EDITOR_URL", "PUBLIC_URL", "DATABASE_URL", "RESONANS_JWT_ISSUER", "RESONANS_JWKS_URL", "RESONANS_SMTP_HOST"} {
		t.Setenv(name, "")
	}
	t.Setenv("NODE_ENV", "development")
	who := testfake.Person(0).Email
	for want, args := range map[string][]string{
		"RESONANS_EDITOR_URL is not set": {"invite", "--org", "a", "--email", who, "--role", "owner", "--replace"},
		"--role is required":             {"invite", "--org", "a", "--email", who},
		"--email is required":            {"password-link"},
	} {
		var log strings.Builder
		before := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
		code := runAdmin(args)
		slog.SetDefault(before)
		if code != 1 || !strings.Contains(log.String(), want) || strings.Contains(log.String(), who) {
			t.Errorf("%v = %d, %s", args, code, log.String())
		}
	}
	if code := runAdmin([]string{"password-link", "--password", "x"}); code != 2 {
		t.Errorf("a password on the command line = %d, want the flag refused", code)
	}
}
