package auth

import (
	"log/slog"
	"net/http"
	"time"
)

// ScopeOrgHeader carries the tenant (org) id on a server-to-server call. A
// delivery key names its own project, so the header can be left out; one that
// names another project is refused. It is never trusted by itself, except in
// development (ServiceOptions.TrustHeaderWithoutToken).
const ScopeOrgHeader = "X-Scope-OrgID"

// ServiceOptions configures ServiceMiddleware.
type ServiceOptions struct {
	// Keys verifies the projects' own delivery keys. nil accepts none.
	Keys DeliveryKeyVerifier
	// WrongKeys counts a wrong key against the request's source and says how
	// long the source should wait, 0 while it is within the limit. nil counts
	// none. It is not asked about a right key: several sites can share one
	// address, and one of them must not lock out the others.
	WrongKeys func(*http.Request) time.Duration
	// TrustHeaderWithoutToken (dev/test only) takes the tenant from
	// ScopeOrgHeader when the request holds no key. app.Run sets it only from
	// DeliveryDevAuth(), which requires RESONANS_DEV_AUTH=1 and is never true
	// in production.
	TrustHeaderWithoutToken bool
	Logger                  *slog.Logger
}

// ServiceMiddleware authenticates the caller of the content delivery path and
// puts the tenant it reads on the context as the Actor.
//
//   - Authorization: Bearer <delivery key>: the tenant is the key's own
//     project (serveDeliveryKey).
//   - no key and TrustHeaderWithoutToken (dev/test only): the request passes
//     through; if a ScopeOrgHeader is present a dev Actor is set from it.
//   - anything else is refused.
//
// Which content the actor may read is the handlers' decision.
func ServiceMiddleware(opts ServiceOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if m := bearerRe.FindStringSubmatch(r.Header.Get("Authorization")); m != nil {
				serveDeliveryKey(w, r, next, opts, m[1])
				return
			}
			if !opts.TrustHeaderWithoutToken {
				opts.logRefused("missing", false)
				unauthorized(w, "missing delivery key: send it as Authorization: Bearer <key>")
				return
			}
			if org := r.Header.Get(ScopeOrgHeader); org != "" {
				serveAs(next, w, r, Actor{Sub: "service-dev", Tenant: org})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// logRefused records a refusal and its reason, never the key.
func (o ServiceOptions) logRefused(reason string, limited bool) {
	if o.Logger != nil {
		o.Logger.Warn("delivery_key_refused", "reason", reason, "limited", limited)
	}
}

// serveAs runs next with actor on the request context and the span.
func serveAs(next http.Handler, w http.ResponseWriter, r *http.Request, actor Actor) {
	ctx := WithActor(r.Context(), actor)
	setSpanActor(ctx, actor)
	next.ServeHTTP(w, r.WithContext(ctx))
}
