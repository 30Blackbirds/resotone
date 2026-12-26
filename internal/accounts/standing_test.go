package accounts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type standing struct {
	disabled bool
	err      error
}

func (s *standing) DisabledEverywhere(context.Context, uuid.UUID, string) (bool, error) {
	return s.disabled, s.err
}

// US-R003 AC-5: a person disabled in every organisation is told so, and gets no
// session; only after they proved who they are.
func TestADisabledPersonIsNotSignedIn(t *testing.T) {
	ctx := context.Background()
	st := &standing{}
	f := newFixture(t, func(d *Deps) { d.Standing = st })
	f.signUp(t, majaPerson.Email)
	link := func() string {
		if err := f.s.RequestSignInLink(ctx, "s", majaPerson.Email); err != nil {
			t.Fatal(err)
		}
		return tokenIn(f.mail.last().Body)
	}
	st.disabled = true
	sessions := len(f.store.sessions)

	_, err := f.s.SignIn(ctx, "s", majaPerson.Email, goodPassword)
	wantStatus(t, err, http.StatusForbidden)
	wantCode(t, err, "account_disabled")
	_, err = f.s.RedeemSignInLink(ctx, link())
	wantCode(t, err, "account_disabled")
	_, err = f.s.SignIn(ctx, "s", majaPerson.Email, "not the password")
	wantCode(t, err, "credentials")
	if got := len(f.store.sessions); got != sessions {
		t.Errorf("%d new sessions", got-sessions)
	}

	st.disabled, st.err = false, errors.New("no database")
	if _, err := f.s.SignIn(ctx, "s", majaPerson.Email, goodPassword); !errors.Is(err, st.err) {
		t.Errorf("sign in without an answer = %v", err)
	}
	st.err = nil
	if _, err := f.s.SignIn(ctx, "s", majaPerson.Email, goodPassword); err != nil {
		t.Errorf("enabled again = %v", err)
	}
}

// US-R005 AC-3: the page of a sign-in link that expired or was used can have a
// new one sent, to the address the link went to.
func TestSendAgainFromADeadSignInLink(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.signUp(t, mPerson.Email)
	if err := f.s.RequestSignInLink(ctx, "s", mPerson.Email); err != nil {
		t.Fatal(err)
	}
	for name, die := range map[string]func(token string){
		"used": func(token string) {
			if _, err := f.s.RedeemSignInLink(ctx, token); err != nil {
				t.Fatal(err)
			}
		},
		"expired": func(string) { f.clock.advance(15 * time.Minute) },
	} {
		old := tokenIn(f.mail.last().Body)
		die(old)
		_, err := f.s.RedeemSignInLink(ctx, old)
		wantCode(t, err, "link_expired")
		n := f.mail.count()
		if err := f.s.SignInLinkAgain(ctx, "s", old); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := f.mail.last()
		if f.mail.count() != n+1 || m.Kind != "sign_in" || m.To != mPerson.Email {
			t.Fatalf("%s: %d mails, the last %+v", name, f.mail.count()-n, m)
		}
	}
	if _, err := f.s.RedeemSignInLink(ctx, tokenIn(f.mail.last().Body)); err != nil {
		t.Errorf("the new link = %v", err)
	}

	unknown, _ := newToken()
	n := f.mail.count()
	wantCode(t, f.s.SignInLinkAgain(ctx, "s", unknown), "link_invalid")
	wantCode(t, f.s.SignInLinkAgain(ctx, "s", "garbage"), "link_invalid")
	if f.mail.count() != n {
		t.Error("a link nobody was sent got a mail")
	}
}

// US-R005 AC-4: an unknown address gets the answer a known one gets, and no
// mail.
func TestASignInLinkForAnUnknownAddress(t *testing.T) {
	f := newFixture(t)
	f.signUp(t, mPerson.Email)
	a := &API{Service: f.s}
	ask := func(email string) (int, string) {
		rec := httptest.NewRecorder()
		a.EmailLink(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-link", strings.NewReader(`{"email":"`+email+`"}`)))
		return rec.Code, rec.Body.String()
	}
	code, body := ask(mPerson.Email)
	n := f.mail.count()
	if c, b := ask(nPerson.Email); c != http.StatusAccepted || c != code || b != body {
		t.Errorf("unknown = %d %s, known = %d %s", c, b, code, body)
	}
	if f.mail.count() != n {
		t.Error("an address without an account got a mail")
	}
}
