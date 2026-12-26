package accounts

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// commonOnes are well-known passwords that are long enough for the length rule.
var commonOnes = []string{"qwertyuiop123", "QwertyUiop123", "password1234", "123456789012"}

func TestTheCommonPasswordListIsReadyToSearch(t *testing.T) {
	list := commonPasswords()
	if len(list) < 40000 || !slices.IsSorted(list) {
		t.Fatalf("%d passwords, sorted: %t", len(list), slices.IsSorted(list))
	}
	for _, pw := range list {
		if len([]rune(pw)) < MinPasswordLen || pw != strings.ToLower(pw) || strings.Contains(pw, "@") {
			t.Fatalf("%q does not belong on the list", pw)
		}
	}
	if commonPassword(goodPassword) {
		t.Error("an uncommon password is on the list")
	}
}

// US-R001 AC-9: a well-known password is refused on every way to choose one,
// with its own code, and one chosen before the rule still signs in.
func TestCommonPasswordsAreRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	signed := f.signUp(t, majaPerson.Email)
	token, _ := newToken()

	ways := map[string]func(pw string) error{
		"sign up": func(pw string) error {
			_, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: mPerson.Name, Email: mPerson.Email, Password: pw})
			return err
		},
		"invitation": func(pw string) error {
			_, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: nPerson.Name, Password: pw, Invitation: token})
			return err
		},
		"confirmation link": func(pw string) error {
			_, err := f.s.ConfirmAccount(ctx, token, pw)
			return err
		},
		"reset link": func(pw string) error { return f.s.ResetPassword(ctx, token, pw) },
		"my account": func(pw string) error {
			_, err := f.s.UpdateAccount(ctx, signed.Person.ID, nil, Change{CurrentPassword: goodPassword, NewPassword: &pw})
			return err
		},
	}
	for name, choose := range ways {
		for _, pw := range commonOnes {
			err := choose(pw)
			if e, ok := AsError(err); !ok || e.Status != http.StatusBadRequest || e.Code != "password_common" || e.Field != "password" {
				t.Errorf("%s with %q = %v", name, pw, err)
			}
		}
	}

	old := commonOnes[0]
	if err := f.store.SetPassword(ctx, PasswordChange{Person: signed.Person.ID, Hash: HashPassword(old)}, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SignIn(ctx, "s", majaPerson.Email, old); err != nil {
		t.Errorf("a password chosen before the rule = %v", err)
	}
}
