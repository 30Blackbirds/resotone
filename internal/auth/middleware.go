package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const (
	tenantOTelAttr  = "tenant.id"
	subjectOTelAttr = "enduser.id"
	// devTenantHeader lets local dev pass a tenant without a real JWT. It is
	// ONLY honored when no verifier is configured (dev/test) — app.Run makes
	// production boot-fail unless a verifier is wired, so this header is never
	// trusted in production (anti-spoof).
	devTenantHeader = "X-Dev-Tenant"
	// ProjectHeader names the project a signed-in person's request is about.
	// It replaces the token's tenant claim for that request; the person's role
	// there decides. An API key ignores it: a key belongs to one project.
	ProjectHeader = "X-Resotone-Project"
)

// bearerRe matches "Bearer <token>" case-insensitively with surrounding space.
var bearerRe = regexp.MustCompile(`(?i)^bearer\s+(\S+)\s*$`)

// Middleware returns an HTTP middleware that authenticates the request and puts
// the verified Actor on the context.
//
//   - verifier != nil: an Authorization: Bearer <jwt> is required; the token is
//     verified against the JWKS and the Actor (sub + org-claim tenant) is set.
//     Missing/invalid tokens → 401.
//   - verifier == nil (dev/test only): the request passes through; if an
//     X-Dev-Tenant header is present, a dev Actor is set from it so local work
//     can exercise tenant scoping without minting JWTs.
//
// OTel spans get enduser.id + tenant.id attributes (per-span, never on the
// resource), so traces cannot leak a tenant list.
func Middleware(verifier Verifier, logger *slog.Logger) func(http.Handler) http.Handler {
	return NewMiddleware(verifier, Options{Logger: logger})
}

// Options configures NewMiddleware.
type Options struct {
	Logger *slog.Logger
	// Users is Resotone's own user store. With a verifier AND a store, every
	// request resolves the user (created at first login), refuses a disabled one
	// and takes the role from the local assignment (see ResolveRole). Without a
	// store the actor keeps the role the token claim gave it — that is for tests
	// of the verifier only; app.Run always passes a store.
	Users UserStore
	// Keys verifies API keys. With it, a bearer token that has the API key
	// prefix is an API key and nothing else: it is never handed to the JWT
	// verifier, and a key that does not verify is a 401.
	Keys KeyVerifier
	// Invitations, when set, lets a user who holds no role redeem an open
	// invitation for their verified email address (ADR 0002).
	Invitations Invitations
	// AnswersInvitations, when set, says which requests accept or decline
	// invitations in their own handler. None is redeemed ahead of those: the
	// handler reports what was accepted, and a person may be declining.
	AnswersInvitations func(*http.Request) bool
	// UserInfo, when set with Invitations, is asked for the verified email of a
	// user who holds no role, whose token carries none, while the tenant has an
	// open invitation.
	UserInfo EmailLookup
	// FixedProject is single-tenant mode: every request is about the one
	// project, and the project header is ignored.
	FixedProject bool
	// ClaimGrants lets a role claim that is higher than the local assignment, or
	// that has no local assignment at all, raise the role. Off by default.
	ClaimGrants bool
	// Sessions verifies Resotone's own session tokens. With it, a bearer token
	// that has the SessionPrefix is a session and nothing else, as with keys.
	Sessions SessionVerifier
	// DevHeader is the dev opt-in (RESONANS_DEV_AUTH=1): without a verifier,
	// X-Dev-Tenant names the tenant. With Sessions set and DevHeader off, a
	// request with neither a session nor a key is refused, because then
	// "no verifier" means "only Resotone's own accounts", not "dev".
	DevHeader bool
	// DevProject, when set, makes a tenant that is no project one, in
	// development only: the one a dev request names (with DevHeader, US-R056)
	// or the one a verified token claims (US-R067). It is never asked about the
	// project header. Never set in production.
	DevProject func(ctx context.Context, tenant uuid.UUID) error
	// SecondStepRequired refuses a person the powerful roles until this sign-in
	// used a second step (Role.NeedsSecondStep). API keys are not people.
	SecondStepRequired bool
}

// SessionPrefix starts every session token of Resotone's own accounts.
const SessionPrefix = "rss_"

// ErrInvalidSession is a session token that signs nobody in: malformed,
// unknown, ended or expired. Another error means the check could not be made.
var ErrInvalidSession = errors.New("auth: invalid session")

// SessionVerifier checks a session token and returns its person as an actor
// (issuer, sub, name and a verified address); the role is resolved after.
type SessionVerifier interface {
	VerifySession(ctx context.Context, token string) (Actor, error)
}

// NewMiddleware is Middleware with the user store and the claim policy.
func NewMiddleware(verifier Verifier, opts Options) func(http.Handler) http.Handler {
	logger := opts.Logger
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := deliveryKeyIn(r); ok {
				// A delivery key reads the delivery API and nothing here.
				if logger != nil {
					logger.Warn("api_key_refused")
				}
				unauthorized(w, "invalid token")
				return
			}
			bearer := bearerRe.FindStringSubmatch(r.Header.Get("Authorization"))
			if opts.Keys != nil && bearer != nil && strings.HasPrefix(bearer[1], APIKeyPrefix) {
				serveAPIKey(w, r, next, opts, bearer[1])
				return
			}
			if opts.Sessions != nil && bearer != nil && strings.HasPrefix(bearer[1], SessionPrefix) {
				serveSession(w, r, next, opts, bearer[1])
				return
			}
			if verifier == nil && opts.Sessions != nil && !opts.DevHeader {
				unauthorized(w, "missing bearer token")
				return
			}
			if verifier == nil {
				// Dev/test: optional X-Dev-Tenant header.
				// The dev actor is admin: dev auth is already the explicit,
				// never-in-production opt-in to "no checks", and a dev
				// environment that could not reach settings would only teach
				// people to work around the role table.
				if tenant := r.Header.Get(devTenantHeader); tenant != "" {
					if err := devProject(r.Context(), opts, tenant); err != nil {
						if logger != nil {
							logger.Error("dev_project_failed", "tenant", tenant, "err", err)
						}
						writeJSONError(w, http.StatusServiceUnavailable, "the development project could not be made")
						return
					}
					dev := Actor{Sub: "dev-user", Tenant: tenant, Role: RoleAdmin}
					ctx := WithActor(r.Context(), dev)
					setSpanActor(ctx, dev)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			if bearer == nil {
				unauthorized(w, "missing bearer token")
				return
			}
			actor, err := verifier.Verify(r.Context(), bearer[1])
			if err != nil {
				if logger != nil {
					logger.Warn("jwt_verify_failed", "err", err)
				}
				unauthorized(w, "invalid token")
				return
			}
			if opts.Users != nil {
				var ok bool
				if actor, ok = resolveUser(w, r, opts, actor, bearer[1]); !ok {
					return
				}
			}
			servePerson(w, r, next, opts, actor)
		})
	}
}

// servePerson serves a request as a signed-in person.
func servePerson(w http.ResponseWriter, r *http.Request, next http.Handler, opts Options, actor Actor) {
	ctx := withRefusalLogger(WithActor(r.Context(), actor), opts.Logger)
	setSpanActor(ctx, actor)
	next.ServeHTTP(w, r.WithContext(ctx))
}

// devProject tells opts.DevProject about the tenant of a dev request. A tenant
// that is not a uuid is the handlers' to refuse.
func devProject(ctx context.Context, opts Options, tenant string) error {
	id, err := uuid.Parse(tenant)
	if err != nil || opts.DevProject == nil || !opts.DevHeader {
		return nil
	}
	return opts.DevProject(ctx, id)
}

// APIKeyPrefix starts every API key. It is what tells a key from a JWT, which
// begins with base64 of a JSON object and cannot contain an underscore there.
const APIKeyPrefix = "rsk_"

// ErrInvalidKey is an API key that does not authenticate: malformed, unknown,
// of another tenant, revoked or expired. The editor API says none of which.
var ErrInvalidKey = errors.New("auth: invalid API key")

// The reasons a key is an ErrInvalidKey, where the store knows one. The
// delivery API tells the site's developer. Revoked and expired are said only
// of a key whose secret was right, so an answer confirms nothing to a caller
// who guessed.
var (
	ErrKeyMalformed = fmt.Errorf("%w: malformed", ErrInvalidKey)
	ErrKeyRevoked   = fmt.Errorf("%w: revoked", ErrInvalidKey)
	ErrKeyExpired   = fmt.Errorf("%w: expired", ErrInvalidKey)
)

// KeyVerifier checks an API key and returns the actor it stands for: the key's
// tenant and role, and no user. Any reason a key does not authenticate is
// ErrInvalidKey; another error means the check itself could not be made.
type KeyVerifier interface {
	VerifyKey(ctx context.Context, key string) (Actor, error)
}

// serveAPIKey authenticates a request that presented an API key.
func serveAPIKey(w http.ResponseWriter, r *http.Request, next http.Handler, opts Options, key string) {
	actor, err := opts.Keys.VerifyKey(r.Context(), key)
	switch {
	case errors.Is(err, ErrInvalidKey):
		if opts.Logger != nil {
			// Never the key, and not the reason: a log line is not a place to
			// keep a credential, and "revoked" is information about a key.
			opts.Logger.Warn("api_key_refused")
		}
		unauthorized(w, "invalid token")
		return
	case err != nil:
		if opts.Logger != nil {
			opts.Logger.Error("api_key_store_failed", "err", err)
		}
		writeJSONError(w, http.StatusServiceUnavailable, "key store unavailable")
		return
	}
	// A key is never an administrator, whatever its verifier returned: the
	// routes that manage users and keys are for people.
	if actor.Role.AtLeast(RoleAdmin) {
		actor.Role = RolePublisher
	}
	ctx := WithActor(r.Context(), actor)
	setSpanActor(ctx, actor)
	next.ServeHTTP(w, r.WithContext(ctx))
}

// serveSession authenticates a request that presented a session token. The
// session's person goes through the same resolution as a verified token: the
// person record, the project header and the role.
func serveSession(w http.ResponseWriter, r *http.Request, next http.Handler, opts Options, token string) {
	actor, err := opts.Sessions.VerifySession(r.Context(), token)
	switch {
	case errors.Is(err, ErrInvalidSession):
		if opts.Logger != nil {
			opts.Logger.Warn("session_refused") // never the token
		}
		unauthorized(w, "invalid token")
		return
	case err != nil:
		if opts.Logger != nil {
			opts.Logger.Error("session_store_failed", "err", err)
		}
		writeJSONError(w, http.StatusServiceUnavailable, "session store unavailable")
		return
	}
	if opts.Users != nil {
		var ok bool
		if actor, ok = resolveUser(w, r, opts, actor, token); !ok {
			return
		}
	}
	servePerson(w, r, next, opts, actor)
}

// resolveUser finds or creates the user record, refuses a disabled user and
// sets the effective role. It writes the response and returns false on refusal.
//
// Identity comes from ONE place: the Actor the verifier built from the verified
// ACCESS token (issuer, sub, and the optional name and email claims). Nothing the
// caller adds to the request, and nothing the editor's server forwards from an ID
// token, is read here: a header, query parameter or body naming another subject
// changes nothing, because the store is only ever asked about this Actor.
func resolveUser(w http.ResponseWriter, r *http.Request, opts Options, actor Actor, token string) (Actor, bool) {
	claim := actor.Role
	actor.Role = RoleNone // nothing is granted until the rules below say so
	actor.SecondStepRequired = opts.SecondStepRequired
	fromHeader := false
	if h := r.Header.Get(ProjectHeader); h != "" && !opts.FixedProject {
		pid, err := uuid.Parse(h)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid "+ProjectHeader)
			return actor, false
		}
		actor.Tenant, fromHeader = pid.String(), true
	}
	// No usable tenant still finds the person: the routes about the person
	// themself need no project. The project routes answer 403 for it.
	tenant, err := uuid.Parse(actor.Tenant)
	if err != nil {
		tenant = uuid.Nil
	}
	id := Identity{
		Tenant: tenant, Issuer: actor.Issuer, Sub: actor.Sub,
		DisplayName: actor.DisplayName, Email: actor.Email,
	}
	rec, err := opts.Users.Login(r.Context(), id)
	if err == nil && rec.NoProject && opts.DevProject != nil && !fromHeader && tenant != uuid.Nil {
		if made := opts.DevProject(r.Context(), tenant); made == nil {
			rec, err = opts.Users.Login(r.Context(), id)
		} else if opts.Logger != nil {
			// The request is refused as it would be without this.
			opts.Logger.Warn("dev_project_failed", "tenant", actor.Tenant, "err", made)
		}
	}
	if err != nil {
		if opts.Logger != nil {
			opts.Logger.Error("user_store_failed", "err", err)
		}
		writeJSONError(w, http.StatusServiceUnavailable, "user store unavailable")
		return actor, false
	}
	if rec.Disabled {
		if opts.Logger != nil {
			opts.Logger.Warn("login_refused_disabled", "tenant", actor.Tenant, "user", rec.ID.String())
		}
		writeJSONError(w, http.StatusForbidden, "account disabled")
		return actor, false
	}
	actor.UserID = rec.ID
	if tenant == uuid.Nil {
		return actor, true
	}
	if rec.Role == RoleNone && !rec.Copying && opts.Invitations != nil && (opts.AnswersInvitations == nil || !opts.AnswersInvitations(r)) {
		rec.Role = redeemInvitation(r.Context(), opts, actor, tenant, rec.ID, token)
	}
	switch {
	case rec.Copying:
		actor.ProjectCopying = true
		return actor, true
	case rec.NoProject:
		// A claim grants nothing in a project that does not exist.
		actor.Role = rec.Role
	case fromHeader:
		// A claim speaks for the token's own project only, never for one the
		// request picked.
		actor.Role = rec.Role
	default:
		actor.Role = ResolveRole(rec.Role, claim, opts.ClaimGrants)
	}
	if fromHeader && actor.Role == RoleNone {
		actor.ProjectUnknown = true
	}
	return actor, true
}

// redeemInvitation gives a user who holds no role the role of an open
// invitation for their verified email address, and returns that role. Any
// failure only leaves the user without a role, as they would be without
// invitations: it is logged, and the request goes on to be refused 403.
//
// The address must be one the provider verified: from the access token when it
// says email_verified, otherwise from UserInfo, which is asked only while the
// tenant has an open invitation, so a user without a role does not cost a call
// to the provider on every request of a tenant that invited nobody.
func redeemInvitation(ctx context.Context, opts Options, actor Actor, tenant, user uuid.UUID, token string) Role {
	logErr := func(event string, err error) {
		if opts.Logger != nil {
			opts.Logger.Warn(event, "tenant", actor.Tenant, "user", user.String(), "err", err)
		}
	}
	email := ""
	if actor.EmailVerified {
		email = actor.Email
	}
	if email == "" {
		if opts.UserInfo == nil {
			return RoleNone
		}
		open, err := opts.Invitations.HasOpen(ctx, tenant)
		if err != nil {
			logErr("invitation_lookup_failed", err)
			return RoleNone
		}
		if !open {
			return RoleNone
		}
		if email, err = opts.UserInfo.VerifiedEmail(ctx, token, actor.Sub); err != nil {
			logErr("userinfo_failed", err)
			return RoleNone
		}
		if email == "" {
			return RoleNone
		}
	}
	role, err := opts.Invitations.Redeem(ctx, tenant, user, email)
	if err != nil {
		logErr("invitation_redeem_failed", err)
		return RoleNone
	}
	if role != RoleNone && opts.Logger != nil {
		// Ids and the role only: the log carries no address.
		opts.Logger.Info("invitation_redeemed", "tenant", actor.Tenant, "user", user.String(), "role", role.String())
	}
	return role
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}

// writeJSONRefusal is writeJSONError with a code a client can act on.
func writeJSONRefusal(w http.ResponseWriter, status int, msg, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + msg + `","code":"` + code + `"}`))
}

func setSpanActor(ctx context.Context, actor Actor) {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return
	}
	span.SetAttributes(attribute.String(subjectOTelAttr, actor.Sub))
	if actor.HasTenant() {
		span.SetAttributes(attribute.String(tenantOTelAttr, actor.Tenant))
	}
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}
