package users

import (
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{
		adaPerson.Email: adaPerson.Email,
		"  " + strings.ToUpper(adaPerson.Email) + "  ": adaPerson.Email,
		"a+tag@b.example": "a+tag@b.example",
	} {
		if got, ok := NormalizeEmail(in); !ok || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"", "   ", "ada", adaPerson.Name + " <" + adaPerson.Email + ">", adaPerson.Email + ", " + evePerson.Email,
		"@example.org", strings.Repeat("a", 320) + "@b.example",
	} {
		if got, ok := NormalizeEmail(in); ok {
			t.Errorf("NormalizeEmail(%q) = %q, true; want refused", in, got)
		}
	}
}
