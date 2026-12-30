package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// homeSlug is the slug of the page a project opens on when none is chosen.
const homeSlug = "home"

// projectSettingRoutes are the settings that say what the project's site is:
// its home page, its languages, its time zone and the addresses it is shown from.
func (h *Handlers) projectSettingRoutes() []Route {
	return []Route{
		{"GET /api/v1/settings/home", auth.RoleViewer, h.getHomePage},
		{"PUT /api/v1/settings/home", auth.RoleDeveloper, h.putHomePage},
		{"GET /api/v1/settings/locales", auth.RoleViewer, h.getLocales},
		{"PUT /api/v1/settings/locales", auth.RoleDeveloper, h.putLocales},
		{"GET /api/v1/settings/time-zone", auth.RoleViewer, h.getTimeZone},
		{"PUT /api/v1/settings/time-zone", auth.RoleDeveloper, h.putTimeZone},
		{"GET /api/v1/settings/preview-addresses", auth.RoleViewer, h.getPreviewAddresses},
		{"PUT /api/v1/settings/preview-addresses", auth.RoleDeveloper, h.putPreviewAddresses},
		{"GET /api/v1/settings/preview", auth.RoleViewer, h.getPreviewSettings},
		{"PUT /api/v1/settings/preview", auth.RoleDeveloper, h.putPreviewSettings},
	}
}

// Where a project's home page comes from (HomePage.Source).
const (
	homeFromSetting = "setting" // the document the project chose
	homeFromSlug    = "slug"    // the document with the slug "home"
	homeFromNothing = "none"
)

// HomePage is the page a project opens on (US-R041). DocumentID is the
// choice in the project's settings, also while that document is in the bin or
// gone; Document is the page that is opened now, nil when there is none.
type HomePage struct {
	DocumentID *uuid.UUID    `json:"documentId"`
	Source     string        `json:"source"`
	Document   *HomeDocument `json:"document"`
}

// HomeDocument is what a client needs to open the home page.
type HomeDocument struct {
	ID    uuid.UUID `json:"id"`
	Type  string    `json:"type"`
	Title string    `json:"title"`
	Slug  string    `json:"slug"`
}

// settingsTenant is the tenant of a settings route, answering 501 without a
// settings store.
func (h *Handlers) settingsTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if h.settings == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("settings store not configured"))
		return uuid.Nil, false
	}
	return h.tenant(w, r)
}

// isPage reports whether documents of type typ can be a home page: a global
// component is settings for the whole site, not a page of it.
func isPage(ctx context.Context, typ string) bool {
	dt, ok := schema.FromContext(ctx).DocType(typ)
	return ok && !dt.Singleton
}

// chosenHome is the document with this id when it can be the home page now;
// nil when it is in the bin, gone or not a page.
func (h *Handlers) chosenHome(ctx context.Context, tid, id uuid.UUID) (*HomeDocument, error) {
	d, err := h.store.Get(ctx, tid, id)
	if errors.Is(err, content.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if d.IsDeleted() || !isPage(ctx, d.Type) {
		return nil, nil
	}
	return &HomeDocument{ID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug}, nil
}

// homePage finds the project's home page: the chosen document; without one
// that can be opened, the oldest page with the slug "home".
func (h *Handlers) homePage(ctx context.Context, tid uuid.UUID) (HomePage, error) {
	out := HomePage{Source: homeFromNothing}
	id, err := h.settings.HomePage(ctx, tid)
	if err != nil {
		return out, err
	}
	if id != uuid.Nil {
		out.DocumentID = &id
		if out.Document, err = h.chosenHome(ctx, tid, id); err != nil {
			return out, err
		}
		if out.Document != nil {
			out.Source = homeFromSetting
			return out, nil
		}
	}
	// Newest first, so the last page is the oldest.
	docs, err := h.store.List(ctx, tid, content.ListFilter{Slug: homeSlug})
	if err != nil {
		return out, err
	}
	for _, d := range docs {
		if isPage(ctx, d.Type) {
			out.Document, out.Source = &HomeDocument{ID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug}, homeFromSlug
		}
	}
	return out, nil
}

func (h *Handlers) getHomePage(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	out, err := h.homePage(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// putHomePage chooses the home page, or with null goes back to the page with
// the slug "home".
func (h *Handlers) putHomePage(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var in struct {
		DocumentID *uuid.UUID `json:"documentId"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	id := uuid.Nil
	if in.DocumentID != nil {
		id = *in.DocumentID
		d, err := h.chosenHome(r.Context(), tid, id)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		if d == nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "not_a_page", "error": "documentId must be a page of this project that is not in the bin"})
			return
		}
	}
	if err := h.settings.SetHomePage(r.Context(), tid, id); err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "project.home_page_set", id)
	h.getHomePage(w, r)
}

func (h *Handlers) getLocales(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	locales, err := h.settings.Locales(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if locales == nil {
		locales = []string{} // always an array
	}
	writeJSON(w, http.StatusOK, map[string]any{"locales": locales})
}

func (h *Handlers) putLocales(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var in struct {
		Locales []string `json:"locales"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	locales, err := settings.CheckLocales(in.Locales)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "invalid_locales", "error": err.Error()})
		return
	}
	if err := h.settings.SetLocales(r.Context(), tid, locales); err != nil {
		h.writeErr(w, err)
		return
	}
	h.getLocales(w, r)
}

type timeZoneSetting struct {
	TimeZone string `json:"timeZone"`
}

func (h *Handlers) getTimeZone(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	name, err := h.settings.TimeZone(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, timeZoneSetting{TimeZone: name})
}

// putTimeZone chooses the project's time zone, or with "" goes back to none. No
// stored time changes: pages that are planned go live at the same moment.
func (h *Handlers) putTimeZone(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var in timeZoneSetting
	if !decodeJSON(w, r, &in) {
		return
	}
	name, err := settings.CheckTimeZone(in.TimeZone)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "invalid_time_zone", "error": err.Error()})
		return
	}
	if err := h.settings.SetTimeZone(r.Context(), tid, name); err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "project.time_zone_set", tid, "timeZone", name)
	writeJSON(w, http.StatusOK, timeZoneSetting{TimeZone: name})
}
