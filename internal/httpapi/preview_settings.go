package httpapi

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/settings"
)

// previewAddress is an address the editor can show the site from, with the only
// origin Studio exchanges messages with while it does.
type previewAddress struct {
	settings.PreviewAddress
	Origin string `json:"origin"`
}

// getPreviewAddresses returns the project's preview addresses (US-R311), the
// one that is shown first at the front.
func (h *Handlers) getPreviewAddresses(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	all, err := h.settings.PreviewAddresses(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	out := make([]previewAddress, 0, len(all))
	for _, a := range all {
		out = append(out, previewAddress{PreviewAddress: a, Origin: previewOrigin(a.URL)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"addresses": out, "tokensReady": len(h.previewSecret) > 0})
}

// putPreviewAddresses replaces the list. The answer to a list that is refused
// names the first address that is wrong by its place, from 0.
func (h *Handlers) putPreviewAddresses(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var in struct {
		Addresses []settings.PreviewAddress `json:"addresses"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	all, err := settings.CheckPreviewAddresses(in.Addresses)
	var refused *settings.PreviewAddressError
	switch {
	case errors.As(err, &refused):
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": refused.Code, "error": refused.Error(), "index": refused.Index})
		return
	case err != nil:
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "too_many_addresses", "error": err.Error()})
		return
	}
	if !h.storePreviewAddresses(w, r, tid, all) {
		return
	}
	h.getPreviewAddresses(w, r)
}

func (h *Handlers) storePreviewAddresses(w http.ResponseWriter, r *http.Request, tid uuid.UUID, all []settings.PreviewAddress) bool {
	if err := h.settings.SetPreviewAddresses(r.Context(), tid, all); err != nil {
		h.writeErr(w, err)
		return false
	}
	h.auditEvent(r, "project.preview_addresses_set", tid)
	return true
}

// previewOrigin is the origin of a stored address. One that no longer validates
// (the rule was tightened later) has none, so Studio refuses to talk to it.
func previewOrigin(template string) string {
	origin, err := settings.ValidatePreviewURL(template)
	if err != nil {
		return ""
	}
	return origin
}

// getPreviewSettings is getPreviewAddresses for a client from before a project
// could have several: it knows of the first one only.
func (h *Handlers) getPreviewSettings(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	all, err := h.settings.PreviewAddresses(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	first := settings.FirstPreviewURL(all)
	origin := previewOrigin(first)
	writeJSON(w, http.StatusOK, map[string]any{
		"previewUrl":    first,
		"previewOrigin": origin,
		"previewReady":  origin != "" && len(h.previewSecret) > 0,
	})
}

// putPreviewSettings changes the first address and leaves the others; "" takes
// the first away.
func (h *Handlers) putPreviewSettings(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var in struct {
		PreviewURL string `json:"previewUrl"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.PreviewURL != "" && previewOrigin(in.PreviewURL) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("previewUrl must be an absolute https URL (http only for localhost) with a fixed host and a {token} placeholder"))
		return
	}
	all, err := h.settings.PreviewAddresses(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if !h.storePreviewAddresses(w, r, tid, settings.WithFirstPreviewURL(all, in.PreviewURL)) {
		return
	}
	h.getPreviewSettings(w, r)
}
