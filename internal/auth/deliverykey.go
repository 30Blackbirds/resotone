package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/ratelimit"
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

// serveDeliveryKey authenticates a delivery request that presented a key. The
// key names the project; a scope header may repeat it, and one that says
// anything else is refused.
func serveDeliveryKey(w http.ResponseWriter, r *http.Request, next http.Handler, opts ServiceOptions, key string) {
	actor, err := Actor{}, ErrInvalidKey
	if opts.Keys != nil {
		actor, err = opts.Keys.VerifyDeliveryKey(r.Context(), key)
	}
	switch {
	case errors.Is(err, ErrInvalidKey):
		refuseDeliveryKey(w, r, opts, err)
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

// refuseDeliveryKey counts a wrong key and answers it: 401 with what is wrong
// with the key, or 429 when its source has sent too many.
func refuseDeliveryKey(w http.ResponseWriter, r *http.Request, opts ServiceOptions, err error) {
	reason, msg := "unknown", "unknown delivery key"
	switch {
	case errors.Is(err, ErrKeyMalformed):
		reason, msg = "malformed", "malformed delivery key: a whole key starts with rk_pub_ or rk_prv_"
	case errors.Is(err, ErrKeyRevoked):
		reason, msg = "revoked", "revoked delivery key"
	case errors.Is(err, ErrKeyExpired):
		reason, msg = "expired", "expired delivery key"
	}
	var wait time.Duration
	if opts.WrongKeys != nil {
		wait = opts.WrongKeys(r)
	}
	opts.logRefused(reason, wait > 0)
	if wait > 0 {
		w.Header().Set("Retry-After", ratelimit.RetryAfter(wait))
		writeJSONError(w, http.StatusTooManyRequests, "too many wrong delivery keys from this address, try again later")
		return
	}
	unauthorized(w, msg)
}
