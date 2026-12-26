package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// maxBody bounds every request body these routes read.
const maxBody = 64 << 10

// API is the accounts routes. A nil *API, or one without a service, answers
// 501 like an installation without a database.
type API struct {
	Service *Service
	// Trusted are the proxies whose X-Forwarded-For names the source.
	Trusted []netip.Prefix
	Logger  *slog.Logger
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// fail answers err: a refusal with its status and code, anything else 500.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	e, ok := AsError(err)
	if !ok {
		if a.Logger != nil {
			a.Logger.ErrorContext(r.Context(), "accounts_failed", "path", r.URL.Path, "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if e.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(e.RetryAfter.Seconds()))))
	}
	body := map[string]string{"error": e.Message, "code": e.Code}
	if e.Field != "" {
		body["field"] = e.Field
	}
	writeJSON(w, e.Status, body)
}

// service is the service, or a 501 answer.
func (a *API) service(w http.ResponseWriter) (*Service, bool) {
	if a == nil || a.Service == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": ErrNoDatabase.Message, "code": ErrNoDatabase.Code})
		return nil, false
	}
	return a.Service, true
}

// read decodes the body into v; it answers 400 itself.
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body", "code": "invalid"})
		return false
	}
	return true
}

// handle is the shape of every public route: decode, run, answer.
func handle[In any](a *API, w http.ResponseWriter, r *http.Request, status int, run func(context.Context, *Service, string, In) (any, error)) {
	s, ok := a.service(w)
	if !ok {
		return
	}
	var in In
	if !read(w, r, &in) {
		return
	}
	out, err := run(r.Context(), s, Source(r, a.Trusted), in)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, status, out)
}

type emailBody struct {
	Email string `json:"email"`
}

// linkBody asks for a new link: by address, or by the old link on the page
// that says it no longer works.
type linkBody struct {
	Email string `json:"email"`
	Token string `json:"token"`
}

type tokenBody struct {
	Token string `json:"token"`
}

type signInBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// passwordLinkBody is a reset or confirmation link and the password chosen
// with it.
type passwordLinkBody struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// checkEmail is the one answer to every "mail me" request.
var checkEmail = map[string]string{"status": "check_email"}

// Config answers GET /api/v1/auth/config: what sign-in offers here (US-R014).
func (a *API) Config(w http.ResponseWriter, _ *http.Request) {
	if a == nil || a.Service == nil {
		writeJSON(w, http.StatusOK, Capabilities{Installation: "Resotone", MinPasswordLen: MinPasswordLen})
		return
	}
	writeJSON(w, http.StatusOK, a.Service.Capabilities())
}

// CreateAccount answers POST /api/v1/auth/accounts (US-R001, US-R008).
func (a *API) CreateAccount(w http.ResponseWriter, r *http.Request) {
	s, ok := a.service(w)
	if !ok {
		return
	}
	var in NewAccount
	if !read(w, r, &in) {
		return
	}
	out, err := s.CreateAccount(r.Context(), Source(r, a.Trusted), in)
	switch {
	case err != nil:
		a.fail(w, r, err)
	case out.SignedIn != nil:
		writeJSON(w, http.StatusCreated, out)
	default:
		writeJSON(w, http.StatusAccepted, checkEmail)
	}
}

// Confirm answers POST /api/v1/auth/confirm (US-R002): the link and the
// password the person chooses.
func (a *API) Confirm(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusOK, func(ctx context.Context, s *Service, _ string, in passwordLinkBody) (any, error) {
		return s.ConfirmAccount(ctx, in.Token, in.Password)
	})
}

// ConfirmEmail answers POST /api/v1/auth/email/confirm (US-R011).
func (a *API) ConfirmEmail(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusOK, func(ctx context.Context, s *Service, _ string, in tokenBody) (any, error) {
		return s.ConfirmEmail(ctx, in.Token)
	})
}

// ResendConfirmation answers POST /api/v1/auth/confirm/resend (US-R002).
func (a *API) ResendConfirmation(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusAccepted, func(ctx context.Context, s *Service, src string, in linkBody) (any, error) {
		if in.Token != "" {
			return checkEmail, s.ResendConfirmationByLink(ctx, src, in.Token)
		}
		return checkEmail, s.ResendConfirmation(ctx, src, in.Email)
	})
}

// SignIn answers POST /api/v1/auth/sign-in (US-R003, US-R004).
func (a *API) SignIn(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusOK, func(ctx context.Context, s *Service, src string, in signInBody) (any, error) {
		return s.SignIn(ctx, src, in.Email, in.Password)
	})
}

// EmailLink answers POST /api/v1/auth/email-link (US-R005).
func (a *API) EmailLink(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusAccepted, func(ctx context.Context, s *Service, src string, in linkBody) (any, error) {
		if in.Token != "" {
			return checkEmail, s.SignInLinkAgain(ctx, src, in.Token)
		}
		return checkEmail, s.RequestSignInLink(ctx, src, in.Email)
	})
}

// RedeemEmailLink answers POST /api/v1/auth/email-link/redeem (US-R005).
func (a *API) RedeemEmailLink(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusOK, func(ctx context.Context, s *Service, _ string, in tokenBody) (any, error) {
		return s.RedeemSignInLink(ctx, in.Token)
	})
}

// ForgotPassword answers POST /api/v1/auth/password/forgot (US-R007).
func (a *API) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	handle(a, w, r, http.StatusAccepted, func(ctx context.Context, s *Service, src string, in emailBody) (any, error) {
		return checkEmail, s.ForgotPassword(ctx, src, in.Email)
	})
}

// ResetPassword answers POST /api/v1/auth/password/reset (US-R007).
func (a *API) ResetPassword(w http.ResponseWriter, r *http.Request) {
	s, ok := a.service(w)
	if !ok {
		return
	}
	var in passwordLinkBody
	if !read(w, r, &in) {
		return
	}
	if err := s.ResetPassword(r.Context(), in.Token, in.Password); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sessionToken is the session token the request signed in with, or "" for a
// person signed in some other way.
func sessionToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		if t := strings.TrimSpace(h[7:]); strings.HasPrefix(t, SessionPrefix) {
			return t
		}
	}
	return ""
}

// SignOut answers POST /api/v1/auth/sign-out (US-R010): this session only. A
// person signed in through single sign-on has no session here; Studio ends
// theirs at the provider.
func (a *API) SignOut(w http.ResponseWriter, r *http.Request) {
	s, ok := a.service(w)
	if !ok {
		return
	}
	if t := sessionToken(r); t != "" {
		if err := s.SignOut(r.Context(), t); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// person is the signed-in actor of a person route.
func person(w http.ResponseWriter, r *http.Request) (auth.Actor, bool) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok || actor.UserID == uuid.Nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "requires a signed-in person"})
		return actor, false
	}
	return actor, true
}

// Account answers GET /api/v1/me/account (US-R011).
func (a *API) Account(w http.ResponseWriter, r *http.Request) {
	actor, ok := person(w, r)
	if !ok {
		return
	}
	if actor.Issuer != Issuer {
		writeJSON(w, http.StatusOK, Me{Provider: "sso", Name: actor.DisplayName, Email: actor.Email})
		return
	}
	s, ok := a.service(w)
	if !ok {
		return
	}
	me, err := s.Account(r.Context(), actor.UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, me)
}

// UpdateAccount answers PATCH /api/v1/me/account (US-R011).
func (a *API) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := person(w, r)
	if !ok {
		return
	}
	if actor.Issuer != Issuer {
		a.fail(w, r, ErrNotAccount)
		return
	}
	s, ok := a.service(w)
	if !ok {
		return
	}
	var c Change
	if !read(w, r, &c) {
		return
	}
	var keep []byte
	if t := sessionToken(r); t != "" {
		keep = HashToken(t)
	}
	out, err := s.UpdateAccount(r.Context(), actor.UserID, keep, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// VerifySession is the auth middleware's check of a session token: the
// account as an actor whose address the account confirmed.
func (a *API) VerifySession(ctx context.Context, token string) (auth.Actor, error) {
	if a == nil || a.Service == nil {
		return auth.Actor{}, auth.ErrInvalidSession
	}
	v, err := a.Service.VerifySession(ctx, token)
	if errors.Is(err, errNoSession) {
		return auth.Actor{}, auth.ErrInvalidSession
	}
	if err != nil {
		return auth.Actor{}, err
	}
	return auth.Actor{
		Sub: v.Person.String(), Issuer: Issuer, DisplayName: v.Name, Email: v.Email, EmailVerified: true,
		// An account has no second step to use yet. The one that adds it (US-R016)
		// says here whether this session used it.
		SecondStep: auth.SecondStepUnavailable,
	}, nil
}
