// Package auth verifies JWTs from any OpenID Connect provider locally against
// a cached JWKS and derives the request Actor (subject, tenant, role).
// Tokens are verified locally against a cached JWKS, so a briefly unreachable
// provider does not take the API down; the tenant is a token claim; claim names
// and roles are provider-neutral (ADR 0001). The effective role then comes from
// Resotone's own user records (users.go, middleware.go).
package auth

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

// Actor is the verified sender of a request.
//
// Derived from the JWT: Sub = the provider's user id, Tenant = the tenant claim
// (or the fixed tenant in single-tenant mode), Role = the role claim mapped to
// one of the built-in roles. Handlers use Tenant to scope every content
// query — a consumer cannot spoof another tenant by setting a tenant in the
// request body/header, because it is only ever taken from the verified token or
// the server's own configuration. Tenant is "" when the claim is missing/empty;
// Role is RoleNone when the role claim is missing or unrecognized.
type Actor struct {
	Sub    string
	Tenant string
	Role   Role
	// Delivery is what a delivery key may read; empty for every other sender.
	Delivery DeliveryAccess
	// Issuer is the provider the token came from (the verifier's configured
	// issuer, which the token was validated against). With Sub it identifies the
	// user. Empty for dev and service actors.
	Issuer string
	// DisplayName and Email are the optional profile claims (name or
	// preferred_username, and email). Informational, with one exception: a
	// verified Email can redeem an invitation (EmailVerified below).
	DisplayName string
	Email       string
	// EmailVerified is true when the provider said it verified Email
	// (email_verified). It is the one profile fact that is used for a decision:
	// an invitation is matched only on a verified address (ADR 0002).
	EmailVerified bool
	// UserID is Resotone's own record of this user, set once the login resolver
	// has found or created it. The zero value means no record (dev, service).
	UserID uuid.UUID
	// KeyOwner is the person who made the API key this request came with. The
	// zero value means no key, or one whose maker is not known.
	KeyOwner uuid.UUID
	// ProjectUnknown is set when the request named its project in the
	// X-Resotone-Project header and that project does not exist, was deleted,
	// or the person holds no role in it. Every project route answers 404
	// "unknown project", the same for each reason, so the header cannot be used
	// to learn which projects exist.
	ProjectUnknown bool
	// ProjectCopying is set while the request's project is being copied from
	// another one. Every project route answers 409 then.
	ProjectCopying bool
	// SecondStep is whether this sign-in used a second step, and
	// SecondStepRequired that the installation requires one of a person with a
	// powerful role (secondstep.go). The middleware sets the second for people
	// only.
	SecondStep         SecondStep
	SecondStepRequired bool
}

// HasTenant reports whether a non-empty tenant was present on the JWT.
func (a Actor) HasTenant() bool { return a.Tenant != "" }

// apiKeySub starts the Sub of an actor that is an API key; the key's id follows.
const apiKeySub = "apikey:"

// APIKeySub is the Sub of the API key with the given id.
func APIKeySub(id uuid.UUID) string { return apiKeySub + id.String() }

// IsAPIKey reports whether the request came with an API key.
func (a Actor) IsAPIKey() bool { return strings.HasPrefix(a.Sub, apiKeySub) }

type actorContextKey struct{}

// WithActor returns a context carrying the verified Actor. Set by the JWT
// middleware, read by the HTTP handlers.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, a)
}

// ActorFromContext returns the Actor and whether one was present. When no
// middleware ran (dev without JWT configured), ok is false.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorContextKey{}).(Actor)
	return a, ok
}
