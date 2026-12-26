package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jws"
	"github.com/lestrrat-go/jwx/v2/jwt"

	"github.com/30blackbirds/resotone/internal/observability"
)

// Default claim names (ADR 0001 §2). `org` carries the tenant, as an
// organization id; both are overridable so any provider's tokens can be read
// without changing it.
// jwksFetchTimeout bounds one fetch of the provider's signing keys.
const jwksFetchTimeout = 10 * time.Second

const (
	DefaultTenantClaim = "org"
	DefaultRoleClaim   = "resonans_role"
)

// allowedAlgs are the signature algorithms a token may use. Asymmetric only:
// `none` carries no signature, and an HMAC algorithm would let anyone holding
// the PUBLIC key (it is in the JWKS) mint tokens if a key were ever accepted
// for the wrong algorithm. Checked on the header before any key is tried.
var allowedAlgs = map[jwa.SignatureAlgorithm]bool{
	jwa.RS256: true,
	jwa.ES256: true,
	jwa.EdDSA: true,
}

// Verifier verifies a bearer token and returns the derived Actor.
type Verifier interface {
	Verify(ctx context.Context, token string) (Actor, error)
}

// VerifierConfig configures a JWKS-backed verifier.
type VerifierConfig struct {
	Issuer  string
	JWKSURL string
	// Audience is asserted when set. Config refuses to start an authenticated
	// editor API without one (RESONANS_JWT_AUDIENCE); empty is a test seam.
	Audience string
	// TenantClaim and RoleClaim name the claims to read; empty means the
	// defaults above.
	TenantClaim string
	RoleClaim   string
	// RoleMap maps provider values (groups, organization roles) to roles. A
	// value not in the map is tried as a role name itself.
	RoleMap map[string]Role
	// FixedTenant, when set, is single-tenant mode: every actor gets this
	// tenant and the tenant claim is not read at all.
	FixedTenant string
	// AllowUnverifiedEmail keeps the email claim when the token does not say it is
	// verified. The default (false) keeps an email only when the token carries
	// email_verified = true, so an address the provider never checked is not
	// stored. RESONANS_REQUIRE_EMAIL_VERIFIED=0 sets this.
	AllowUnverifiedEmail bool
	// SecondStep names the claims that say a second sign-in step was used.
	SecondStep SecondStepClaims
	// KeySet is a test seam. When set, the verifier uses it directly instead of
	// fetching/caching the remote JWKS.
	KeySet jwk.Set
}

// jwksVerifier verifies tokens against a (possibly cached) JWKS.
type jwksVerifier struct {
	issuer               string
	audience             string
	jwksURL              string
	tenantClaim          string
	roleClaim            string
	roleMap              map[string]Role
	fixedTenant          string
	allowUnverifiedEmail bool
	secondStep           SecondStepClaims
	// cache is the jwx auto-refreshing JWKS cache; nil when a static KeySet is
	// supplied (test seam). Keys are served from local memory and refreshed in
	// the background, so a transient auth/JWKS outage does NOT take the service
	// down (degrade, do not fail).
	cache  *jwk.Cache
	keySet jwk.Set
}

// NewVerifier builds a verifier. In production it registers the JWKS URL with a
// background-refreshing cache and primes it once (a priming failure is fatal at
// boot; later refresh failures keep serving cached keys).
func NewVerifier(ctx context.Context, cfg VerifierConfig) (Verifier, error) {
	v := &jwksVerifier{
		issuer:               cfg.Issuer,
		audience:             cfg.Audience,
		jwksURL:              cfg.JWKSURL,
		tenantClaim:          cfg.TenantClaim,
		roleClaim:            cfg.RoleClaim,
		roleMap:              cfg.RoleMap,
		fixedTenant:          cfg.FixedTenant,
		allowUnverifiedEmail: cfg.AllowUnverifiedEmail,
		secondStep:           cfg.SecondStep,
	}
	if v.tenantClaim == "" {
		v.tenantClaim = DefaultTenantClaim
	}
	if v.roleClaim == "" {
		v.roleClaim = DefaultRoleClaim
	}

	if cfg.KeySet != nil {
		v.keySet = cfg.KeySet
		return v, nil
	}

	if cfg.Issuer == "" || cfg.JWKSURL == "" {
		return nil, errors.New("auth: issuer and jwksUrl are required")
	}

	cache := jwk.NewCache(ctx)
	jwksClient := &http.Client{Timeout: jwksFetchTimeout, Transport: observability.Transport(nil)}
	if err := cache.Register(cfg.JWKSURL, jwk.WithHTTPClient(jwksClient)); err != nil {
		return nil, fmt.Errorf("auth: register jwks url: %w", err)
	}
	// Degrade, do not fail: priming is best-effort. If auth/JWKS is
	// unreachable at boot we STILL return a working verifier — the public
	// /delivery path uses no JWT, and the editor JWT path recovers as soon as
	// the keys are fetched (on demand in keys() + background refresh). This
	// stops a public prod surface from crash-looping when auth is briefly down.
	_, _ = cache.Refresh(ctx, cfg.JWKSURL)
	v.cache = cache
	return v, nil
}

func (v *jwksVerifier) keys(ctx context.Context) (jwk.Set, error) {
	if v.keySet != nil {
		return v.keySet, nil
	}
	set, err := v.cache.Get(ctx, v.jwksURL)
	if err != nil {
		// Boot priming may have failed (degrade-not-fail); fetch on demand so the
		// verifier recovers once auth is reachable — no server restart needed.
		if _, rerr := v.cache.Refresh(ctx, v.jwksURL); rerr != nil {
			return nil, rerr
		}
		return v.cache.Get(ctx, v.jwksURL)
	}
	return set, nil
}

// Verify parses and validates the token (algorithm, signature, issuer,
// audience, exp/nbf), then extracts sub (required, non-empty), the tenant and
// the role CLAIM. The claim is only an input: the login middleware decides the
// effective role from Resotone's own assignment (users.go). A missing tenant or role is NOT an error here: the token is
// genuine, and the handlers answer 403 for what it may not do.
func (v *jwksVerifier) Verify(ctx context.Context, token string) (Actor, error) {
	if err := checkAlg(token); err != nil {
		return Actor{}, err
	}
	set, err := v.keys(ctx)
	if err != nil {
		return Actor{}, fmt.Errorf("auth: jwks unavailable: %w", err)
	}

	opts := []jwt.ParseOption{
		jwt.WithKeySet(set),
		jwt.WithValidate(true),
		jwt.WithIssuer(v.issuer),
	}
	if v.audience != "" {
		opts = append(opts, jwt.WithAudience(v.audience))
	}

	tok, err := jwt.Parse([]byte(token), opts...)
	if err != nil {
		return Actor{}, fmt.Errorf("auth: token verification failed: %w", err)
	}

	sub := tok.Subject()
	if sub == "" {
		return Actor{}, errors.New("jwt missing sub-claim")
	}

	tenant := v.fixedTenant
	if tenant == "" {
		tenant = stringClaim(tok, v.tenantClaim)
	}
	name := stringClaim(tok, "name")
	if name == "" {
		name = stringClaim(tok, "preferred_username")
	}
	email, verified := v.email(tok)
	return Actor{
		Sub:           sub,
		Tenant:        tenant,
		Role:          v.role(tok),
		Issuer:        v.issuer,
		DisplayName:   truncate(name, maxProfileRunes),
		Email:         truncate(email, maxProfileRunes),
		EmailVerified: verified && len([]rune(email)) <= maxProfileRunes,
		SecondStep:    v.secondStep.read(tok),
	}, nil
}

// email returns the email claim only when it may be kept: verified by the
// provider, unless the operator turned the requirement off. The second result
// says whether the provider verified it.
func (v *jwksVerifier) email(tok jwt.Token) (string, bool) {
	addr := stringClaim(tok, "email")
	if addr == "" {
		return "", false
	}
	verified := claimTrue(tok, "email_verified")
	if verified || v.allowUnverifiedEmail {
		return addr, verified
	}
	return "", false
}

// claimTrue reports whether a claim is true, as a boolean or the string "true".
// A missing claim is false.
func claimTrue(tok jwt.Token, name string) bool {
	raw, _ := tok.Get(name)
	return isTrue(raw)
}

func isTrue(raw any) bool {
	switch t := raw.(type) {
	case bool:
		return t
	case string:
		return t == "true"
	}
	return false
}

// maxProfileRunes bounds the profile claims that are stored, so a provider (or a
// hostile token from one) cannot make Resotone keep an unbounded string.
const maxProfileRunes = 320

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// checkAlg refuses a token whose header names an algorithm outside allowedAlgs,
// or which carries anything but exactly one signature.
func checkAlg(token string) error {
	msg, err := jws.Parse([]byte(token))
	if err != nil {
		return fmt.Errorf("auth: malformed token: %w", err)
	}
	sigs := msg.Signatures()
	if len(sigs) != 1 {
		return fmt.Errorf("auth: token has %d signatures, want exactly 1", len(sigs))
	}
	alg := sigs[0].ProtectedHeaders().Algorithm()
	if !allowedAlgs[alg] {
		return fmt.Errorf("auth: signature algorithm %q is not allowed", alg)
	}
	return nil
}

// stringClaim returns a claim as a non-empty string, or "" when it is absent,
// empty, or not a string.
func stringClaim(tok jwt.Token, name string) string {
	raw, ok := tok.Get(name)
	if !ok {
		return ""
	}
	s, ok := raw.(string)
	if !ok || s == "" {
		return ""
	}
	return s
}

// stringsClaim returns the values of a claim that is a string or an array of
// strings, and nothing for any other.
func stringsClaim(tok jwt.Token, name string) []string {
	raw, _ := tok.Get(name)
	switch t := raw.(type) {
	case string:
		return []string{t}
	case []string:
		return t
	case []any:
		var values []string
		for _, e := range t {
			if s, ok := e.(string); ok {
				values = append(values, s)
			}
		}
		return values
	}
	return nil
}

// role reads the role claim — a string or an array of strings, since providers
// emit groups as arrays — and returns the HIGHEST role any value maps to. A
// value is looked up in the role map first, then as a role name. Values that
// map to nothing are ignored; if none map, the result is RoleNone.
func (v *jwksVerifier) role(tok jwt.Token) Role {
	best := RoleNone
	for _, val := range stringsClaim(tok, v.roleClaim) {
		r, mapped := v.roleMap[val]
		if !mapped {
			r, _ = ParseRole(val)
		}
		if r > best {
			best = r
		}
	}
	return best
}
