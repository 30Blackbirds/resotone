package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/schema"
)

// withRegistry loads the caller's project's content model once per request
// and puts it on the context (schema.FromContext). A request without a
// project gets an empty model; the handler refuses it for that anyway.
func (h *Handlers) withRegistry(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := auth.ActorFromContext(r.Context())
		if !ok || !actor.HasTenant() || h.schemas == nil {
			next(w, r)
			return
		}
		tid, err := uuid.Parse(actor.Tenant)
		if err != nil {
			next(w, r)
			return
		}
		reg, err := h.schemas.Registry(r.Context(), tid)
		if err != nil {
			if h.log != nil {
				h.log.Error("schema_load_failed", "err", err)
			}
			writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
			return
		}
		next(w, r.WithContext(schema.WithRegistry(r.Context(), reg)))
	}
}
