package delivery

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/schema"
)

// withRegistry loads the key's project's content model once per request and
// puts it on the context (schema.FromContext).
func (h *Handlers) withRegistry(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := auth.ActorFromContext(r.Context())
		if !ok || !actor.HasTenant() || h.schemas == nil {
			next.ServeHTTP(w, r)
			return
		}
		tid, err := uuid.Parse(actor.Tenant)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		reg, err := h.schemas.Registry(r.Context(), tid)
		if err != nil {
			if h.log != nil {
				h.log.Error("delivery_schema_load_failed", "err", err)
			}
			writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
			return
		}
		next.ServeHTTP(w, r.WithContext(schema.WithRegistry(r.Context(), reg)))
	})
}

// registryOf loads a project's model for a request whose project is not the
// actor's (a preview token names its own).
func (h *Handlers) registryOf(r *http.Request, project uuid.UUID) (*schema.Registry, error) {
	if h.schemas == nil {
		return schema.FromContext(r.Context()), nil
	}
	return h.schemas.Registry(r.Context(), project)
}
