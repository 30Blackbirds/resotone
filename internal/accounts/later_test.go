package accounts

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"
)

// askedAnswer is what a caller sees of a request that mails a link, and the
// work done before they saw it.
type askedAnswer struct {
	status int
	body   string
	steps  string
}

// US-R001 AC-4, US-R005 AC-4, US-R007 AC-1: every request that mails a link to
// an address answers the same, after the same work, whether the address has a
// confirmed account, an unconfirmed one or none, and also when the mail queue or
// the store fails. What differs happens after the answer.
func TestAskingForAMailSaysNothingAboutTheAddress(t *testing.T) {
	asks := map[string]struct {
		handler func(*API) http.HandlerFunc
		body    string
		// kinds is the mail each state gets in the end.
		kinds map[string]string
	}{
		"sign-up": {
			func(a *API) http.HandlerFunc { return a.CreateAccount },
			`{"name":"M","email":"` + ownerPerson.Email + `","password":"` + goodPassword + `"}`,
			map[string]string{"free": "confirm", "registered": "already_registered", "unconfirmed": "confirm"},
		},
		"send the confirmation again": {
			func(a *API) http.HandlerFunc { return a.ResendConfirmation }, `{"email":"` + ownerPerson.Email + `"}`,
			map[string]string{"unconfirmed": "confirm"},
		},
		"sign-in link": {
			func(a *API) http.HandlerFunc { return a.EmailLink }, `{"email":"` + ownerPerson.Email + `"}`,
			map[string]string{"registered": "sign_in", "unconfirmed": "confirm"},
		},
		"password reset": {
			func(a *API) http.HandlerFunc { return a.ForgotPassword }, `{"email":"` + ownerPerson.Email + `"}`,
			map[string]string{"registered": "reset", "unconfirmed": "reset"},
		},
	}
	states := map[string]func(*fixture){
		"free":       func(*fixture) {},
		"registered": func(f *fixture) { f.signUp(t, ownerPerson.Email) },
		"unconfirmed": func(f *fixture) {
			if _, err := f.s.CreateAccount(context.Background(), "s", NewAccount{Name: ownerPerson.Name, Email: ownerPerson.Email, Password: goodPassword}); err != nil {
				t.Fatal(err)
			}
		},
	}
	broken := map[string]func(*fixture){
		"nothing":   func(*fixture) {},
		"the queue": func(f *fixture) { f.mail.fail = errors.New("queue down") },
		"the store": func(f *fixture) { f.store.fail = errors.New("database down") },
	}
	for ask, a := range asks {
		t.Run(ask, func(t *testing.T) {
			var want *askedAnswer
			for down, breakIt := range broken {
				for state, prepare := range states {
					seen, logged := &steps{}, &bytes.Buffer{}
					var later []func()
					held := false
					f := newHTTP(t, func(d *Deps) {
						d.Store, d.Limiter = recordingStore{d.Store.(*memStore), seen}, recordingLimiter{d.Limiter, seen}
						d.Logger = slog.New(slog.NewTextHandler(logged, nil))
						d.Go = func(work func()) {
							if held {
								later = append(later, work)
							} else {
								work()
							}
						}
					})
					prepare(f.fixture)
					breakIt(f.fixture)
					held, seen.calls = true, nil
					before := f.mail.count()
					w := post(a.handler(f.api), a.body)
					got := askedAnswer{w.Code, w.Body.String(), strings.Join(seen.calls, ", ")}
					if want == nil {
						want = &got
					}
					if got != *want || got.status != http.StatusAccepted || got.steps != "take, take" {
						t.Errorf("%s address, %s down = %+v, want %+v after its two limits only", state, down, got, *want)
					}
					for _, work := range later {
						work()
					}
					kind := ""
					if f.mail.count() > before {
						kind = f.mail.last().Kind
					}
					if down == "nothing" && kind != a.kinds[state] {
						t.Errorf("%s address got the mail %q, want %q", state, kind, a.kinds[state])
					}
					if down == "the store" && !strings.Contains(logged.String(), "accounts_later_failed") {
						t.Errorf("%s address: a store that fails after the answer is not logged", state)
					}
					if strings.Contains(logged.String(), ownerPerson.Email) {
						t.Errorf("%s address, %s down: the log names the address: %s", state, down, logged)
					}
				}
			}
		})
	}
}

// Work after an answer outlives the request, is waited for, is bounded in
// number, and takes no server down with it.
func TestLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logged := &bytes.Buffer{}
		s := New(Deps{Logger: slog.New(slog.NewTextHandler(logged, nil))})
		ctx, cancel := context.WithCancel(context.Background())
		var done atomic.Int32
		hold := make(chan struct{})
		for range laterSlots {
			s.later(ctx, "held", func(ctx context.Context) error {
				<-hold
				done.Add(1)
				return ctx.Err()
			})
		}
		extra := make(chan struct{})
		go func() {
			defer close(extra)
			s.later(context.Background(), "over the limit", func(context.Context) error { done.Add(1); return nil })
		}()
		synctest.Wait()
		select {
		case <-extra:
			t.Error("work over the limit did not wait for room")
		default:
		}
		cancel()
		s.later(ctx, "from someone who left", func(context.Context) error { done.Add(1); return nil })
		close(hold)
		<-extra
		s.Wait()
		if n := done.Load(); n != laterSlots+1 {
			t.Errorf("%d pieces of work ran, want %d", n, laterSlots+1)
		}
		if logged.Len() != 0 {
			t.Errorf("a request that ended ended its later work: %s", logged)
		}
		s.later(context.Background(), "panics", func(context.Context) error { panic("boom") })
		s.Wait()
		if !strings.Contains(logged.String(), "task=panics") {
			t.Errorf("a panic was not logged: %s", logged)
		}
		s.later(context.Background(), "hangs", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
		s.Wait()
		if !strings.Contains(logged.String(), "task=hangs") {
			t.Errorf("work that hangs was not ended: %s", logged)
		}
	})
}

// US-R380 AC-6: the invitation list learns which mails were given up.
func TestUndeliveredInvitations(t *testing.T) {
	f := newFixture(t)
	gone, sent := uuid.New(), uuid.New()
	f.mail.givenUp = map[uuid.UUID]bool{gone: true}
	got, err := f.s.UndeliveredInvitations(context.Background(), []uuid.UUID{gone, sent})
	if err != nil || !got[gone] || got[sent] {
		t.Errorf("undelivered = %v, %v", got, err)
	}
	none := newFixture(t, func(d *Deps) { d.Mail = nil })
	if got, err := none.s.UndeliveredInvitations(context.Background(), []uuid.UUID{gone}); err != nil || got[gone] {
		t.Errorf("without mail = %v, %v", got, err)
	}
}
