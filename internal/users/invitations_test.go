package users

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/auth"
)

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{
		"ada@example.org":     "ada@example.org",
		"  Ada@Example.ORG  ": "ada@example.org",
		"a+tag@b.example":     "a+tag@b.example",
	} {
		if got, ok := NormalizeEmail(in); !ok || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"", "   ", "ada", "Ada <ada@example.org>", "ada@example.org, eve@example.org",
		"@example.org", strings.Repeat("a", 320) + "@b.example",
	} {
		if got, ok := NormalizeEmail(in); ok {
			t.Errorf("NormalizeEmail(%q) = %q, true; want refused", in, got)
		}
	}
}

func TestNewInvitationIsChecked(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	email, exp, err := NewInvitation{Email: "Ada@Example.org", Role: auth.RoleEditor}.normalize(now)
	if err != nil || email != "ada@example.org" || !exp.Equal(now.Add(DefaultInvitationDays*24*time.Hour)) {
		t.Fatalf("default: %q %v %v", email, exp, err)
	}
	if _, exp, err := (NewInvitation{Email: "a@b.example", Role: auth.RoleAdmin, Days: MaxInvitationDays}).normalize(now); err != nil || !exp.Equal(now.Add(MaxInvitationDays*24*time.Hour)) {
		t.Fatalf("max days: %v %v", exp, err)
	}
	for name, in := range map[string]NewInvitation{
		"bad email":     {Email: "nope", Role: auth.RoleEditor},
		"no role":       {Email: "a@b.example", Role: auth.RoleNone},
		"odd role":      {Email: "a@b.example", Role: auth.RoleAdmin + 1},
		"negative days": {Email: "a@b.example", Role: auth.RoleEditor, Days: -1},
		"too long":      {Email: "a@b.example", Role: auth.RoleEditor, Days: MaxInvitationDays + 1},
	} {
		if _, _, err := in.normalize(now); !errors.Is(err, ErrInvitationInvalid) {
			t.Errorf("%s: err = %v, want ErrInvitationInvalid", name, err)
		}
	}
}

func TestInvitationStatus(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for want, in := range map[string]Invitation{
		InvitationPending:  {ExpiresAt: future},
		InvitationExpired:  {ExpiresAt: past},
		InvitationRevoked:  {ExpiresAt: future, RevokedAt: &past},
		InvitationAccepted: {ExpiresAt: past, AcceptedAt: &past},
	} {
		in.setStatus(now)
		if in.Status != want {
			t.Errorf("status %q, want %q", in.Status, want)
		}
	}
}
