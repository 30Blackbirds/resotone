package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// DeliveryAccess is what a read-only delivery key may read.
type DeliveryAccess string

const (
	// DeliveryPublished reads published content.
	DeliveryPublished DeliveryAccess = "published"
	// DeliveryPreview reads drafts and published content.
	DeliveryPreview DeliveryAccess = "preview"
)

var deliveryPrefixes = map[DeliveryAccess]string{
	DeliveryPublished: "rk_pub_",
	DeliveryPreview:   "rk_prv_",
}

// Valid reports whether a is an access a key can have.
func (a DeliveryAccess) Valid() bool { return deliveryPrefixes[a] != "" }

// KeyPrefix starts every key of this access; the zero value is a key for
// scripts and agents.
func (a DeliveryAccess) KeyPrefix() string {
	if p := deliveryPrefixes[a]; p != "" {
		return p
	}
	return APIKeyPrefix
}

// DeliveryKeyVerifier checks a delivery key and returns the actor it stands
// for: the key's project and access, no role and no user. Its errors are
// KeyVerifier's.
type DeliveryKeyVerifier interface {
	VerifyDeliveryKey(ctx context.Context, key string) (Actor, error)
}

// deliveryKeyIn returns the delivery key a request presents, if it presents one.
func deliveryKeyIn(r *http.Request) (string, bool) {
	m := bearerRe.FindStringSubmatch(r.Header.Get("Authorization"))
	if m == nil {
		return "", false
	}
	for _, p := range deliveryPrefixes {
		if strings.HasPrefix(m[1], p) {
			return m[1], true
		}
	}
	return "", false
}

// serveDeliveryKey authenticates a delivery request that presented a delivery
// key. The key names the project; a scope header may repeat it, and one that
// says anything else is refused.
func serveDeliveryKey(w http.ResponseWriter, r *http.Request, next http.Handler, opts ServiceOptions, key string) {
	if opts.Keys == nil {
		refuseService(w, opts)
		return
	}
	actor, err := opts.Keys.VerifyDeliveryKey(r.Context(), key)
	switch {
	case errors.Is(err, ErrInvalidKey):
		if opts.Logger != nil {
			opts.Logger.Warn("delivery_key_refused") // never the key, nor why
		}
		unauthorized(w, "invalid delivery key")
		return
	case err != nil:
		if opts.Logger != nil {
			opts.Logger.Error("delivery_key_store_failed", "err", err)
		}
		writeJSONError(w, http.StatusServiceUnavailable, "key store unavailable")
		return
	}
	for _, scope := range r.Header.Values(ScopeOrgHeader) {
		if id, err := uuid.Parse(scope); err != nil || id.String() != actor.Tenant {
			writeJSONError(w, http.StatusForbidden, ScopeOrgHeader+" does not name the key's project")
			return
		}
	}
	serveAs(next, w, r, actor)
}
