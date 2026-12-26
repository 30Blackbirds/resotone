package auth

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
)

// ScopeOrgHeader carries the tenant (org) id on a trusted service-to-service
// call. It is set server-side by the calling service (for example a site's
// server, which resolved the tenant from the request's host or the end user's
// org claim) and is ONLY honored on a call that is itself authenticated as a
// trusted service — it is never trusted from an end-user / browser request:
// X-Scope-OrgID is server-set, never client-controllable.
const ScopeOrgHeader = "X-Scope-OrgID"

// ServiceOptions configures ServiceMiddleware.
type ServiceOptions struct {
	// Token is the installation-wide service token. Empty accepts none.
	Token string
	// TrustHeaderWithoutToken (dev/test only) takes the tenant from the header
	// alone while Token is empty. app.Run sets it only from DeliveryDevAuth(),
	// which requires RESONANS_DEV_AUTH=1 and is never true in production.
	TrustHeaderWithoutToken bool
	// Keys verifies the projects' own delivery keys. nil accepts none.
	Keys   DeliveryKeyVerifier
	Logger *slog.Logger
}

// ServiceMiddleware authenticates the caller of the content delivery path and
// puts the tenant it reads on the context as the Actor.
//
//   - Authorization: Bearer <Token> (constant-time compared): the tenant is
//     taken from X-Scope-OrgID.
//   - Authorization: Bearer <delivery key>: the tenant is the key's own
//     project (serveDeliveryKey).
//   - no Token configured and TrustHeaderWithoutToken (dev/test only): the
//     request passes through; if an X-Scope-OrgID header is present a dev
//     service Actor is set from it.
//   - anything else is 401. The middleware does not rely on the configuration
//     to stay closed: with an empty Token and no flag, only a key gets in.
//
// Which content the actor may read is the handlers' decision.
func ServiceMiddleware(opts ServiceOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if validServiceToken(r.Header.Get("Authorization"), opts.Token) {
				serveAs(next, w, r, Actor{Sub: "service", Tenant: r.Header.Get(ScopeOrgHeader)})
				return
			}
			if key, ok := deliveryKeyIn(r); ok {
				serveDeliveryKey(w, r, next, opts, key)
				return
			}
			if opts.Token == "" && opts.TrustHeaderWithoutToken {
				if org := r.Header.Get(ScopeOrgHeader); org != "" {
					serveAs(next, w, r, Actor{Sub: "service-dev", Tenant: org})
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			refuseService(w, opts)
		})
	}
}

// refuseService answers a request without a credential the path accepts.
func refuseService(w http.ResponseWriter, opts ServiceOptions) {
	if opts.Logger != nil {
		opts.Logger.Warn("delivery_service_auth_failed")
	}
	unauthorized(w, "invalid service credential")
}

// validServiceToken reports whether authorization is "Bearer <want>". An empty
// want is never valid, whatever the header holds, so an unset token cannot be
// matched by an empty bearer.
func validServiceToken(authorization, want string) bool {
	if want == "" {
		return false
	}
	m := bearerRe.FindStringSubmatch(authorization)
	return m != nil && subtle.ConstantTimeCompare([]byte(m[1]), []byte(want)) == 1
}

// serveAs runs next with actor on the request context and the span.
func serveAs(next http.Handler, w http.ResponseWriter, r *http.Request, actor Actor) {
	ctx := WithActor(r.Context(), actor)
	setSpanActor(ctx, actor)
	next.ServeHTTP(w, r.WithContext(ctx))
}
