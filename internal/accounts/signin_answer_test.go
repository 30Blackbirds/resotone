package accounts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/ratelimit"
)

// steps records the store and limiter calls of a request, in order.
type steps struct{ calls []string }

type recordingStore struct {
	*memStore
	*steps
}

func (r recordingStore) AccountByEmail(ctx context.Context, email string) (Account, error) {
	r.calls = append(r.calls, "account by email")
	return r.memStore.AccountByEmail(ctx, email)
}

func (r recordingStore) AccountByID(ctx context.Context, id uuid.UUID) (Account, error) {
	r.calls = append(r.calls, "account by id")
	return r.memStore.AccountByID(ctx, id)
}

type recordingLimiter struct {
	Limiter
	*steps
}

func (r recordingLimiter) Take(ctx context.Context, key []byte, rule ratelimit.Rule, now time.Time) (time.Duration, error) {
	r.calls = append(r.calls, "take")
	return r.Limiter.Take(ctx, key, rule, now)
}

func (r recordingLimiter) Give(ctx context.Context, key []byte, rule ratelimit.Rule, now time.Time) error {
	r.calls = append(r.calls, "give")
	return r.Limiter.Give(ctx, key, rule, now)
}

// signInAnswer is what a caller sees of one sign-in, and the work behind it.
type signInAnswer struct {
	status  int
	body    string
	headers string
	steps   string
	hashes  int
}

// US-R001 AC-4: after a sign-up, signing in with the same pair answers the
// same whether the address was free or already had an account, and does the
// same work, so neither the answer nor its time says which it was.
func TestSignInAfterSignUpAnswersTheSameForAFreeAndARegisteredAddress(t *testing.T) {
	limits := DefaultLimits
	limits.Account.Limit = 2
	attempts := limits.Account.Limit + 1
	states := map[string]func(*fixture){
		"free": func(*fixture) {},
		"registered": func(f *fixture) {
			f.signUp(t, ownerPerson.Email)
			f.reset(t, ownerPerson.Email, "the owner's own password")
		},
		"waiting for confirmation": func(f *fixture) {
			if _, err := f.s.CreateAccount(context.Background(), "s", NewAccount{Name: ownerPerson.Name, Email: ownerPerson.Email, Password: "the owner's own password"}); err != nil {
				t.Fatal(err)
			}
		},
	}
	answers := func(state, password string) []signInAnswer {
		seen := &steps{}
		f := newHTTP(t, func(d *Deps) {
			d.Store, d.Limiter = recordingStore{d.Store.(*memStore), seen}, recordingLimiter{d.Limiter, seen}
			d.Settings.Limits = limits
		})
		states[state](f.fixture)
		sent := post(f.api.CreateAccount, `{"name":"M","email":"`+ownerPerson.Email+`","password":"`+goodPassword+`"}`)
		if sent.Code != http.StatusAccepted {
			t.Fatalf("%s: sign-up = %d %s", state, sent.Code, sent.Body)
		}
		var out []signInAnswer
		for range attempts {
			seen.calls = nil
			before := allocated()
			w := post(f.api.SignIn, `{"email":"`+ownerPerson.Email+`","password":"`+password+`"}`)
			out = append(out, signInAnswer{
				status: w.Code, body: w.Body.String(), headers: headerText(w.Header()), steps: strings.Join(seen.calls, ", "),
				// A password check allocates its whole memory cost; nothing else here comes near it.
				hashes: int((allocated() - before) / (uint64(defaultParams.memory) << 10)),
			})
		}
		return out
	}

	want := answers("registered", goodPassword)
	if first, last := want[0], want[attempts-1]; first.status != http.StatusUnauthorized || first.hashes != 1 || last.status != http.StatusTooManyRequests {
		t.Fatalf("control: a registered address answers %+v, then %+v", first, last)
	}
	for state := range states {
		for name, password := range map[string]string{"the pair just signed up": goodPassword, "another password": "another password entirely"} {
			for i, got := range answers(state, password) {
				if got != want[i] {
					t.Errorf("%s address, %s, attempt %d:\n got %+v\nwant %+v", state, name, i+1, got, want[i])
					break
				}
			}
		}
	}
}

// The stand-in hash only costs time: even its own password signs nobody in.
func TestThePasswordOfTheStandInHashSignsNobodyIn(t *testing.T) {
	old := dummyHash
	t.Cleanup(func() { dummyHash = old })
	dummyHash = HashPassword(goodPassword)

	f := newFixture(t)
	ctx := context.Background()
	erased := f.signUp(t, erasedPerson.Email).Person.ID
	if err := f.store.update(erased, func(a *Account) error { a.Erased = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateAccount(ctx, "s", NewAccount{Name: newcomerPerson.Name, Email: newcomerPerson.Email, Password: "a password of their own"}); err != nil {
		t.Fatal(err)
	}
	for name, email := range map[string]string{"unknown": nobodyPerson.Email, "erased": erasedPerson.Email, "not confirmed": newcomerPerson.Email} {
		if _, err := f.s.SignIn(ctx, "s", email, goodPassword); !errors.Is(err, ErrCredentials) {
			t.Errorf("%s address = %v, want ErrCredentials", name, err)
		}
	}
}

func post(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
	r.RemoteAddr = "198.51.100.1:1234"
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func headerText(h http.Header) string {
	var b strings.Builder
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		b.WriteString(k + ": " + strings.Join(h[k], ", ") + "\n")
	}
	return b.String()
}

func allocated() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.TotalAlloc
}

// reset sets the account's password through a mailed link.
func (f *fixture) reset(t *testing.T, email, password string) {
	t.Helper()
	ctx := context.Background()
	if err := f.s.ForgotPassword(ctx, "s", email); err != nil {
		t.Fatal(err)
	}
	if err := f.s.ResetPassword(ctx, tokenIn(f.mail.last().Body), password); err != nil {
		t.Fatal(err)
	}
}
