package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/gettingstarted"
	"github.com/30blackbirds/resotone/internal/settings"
)

// gettingStartedRoutes are the guide that connects a site to the project
// (US-R300 to US-R306) and the page its examples fetch.
func (h *Handlers) gettingStartedRoutes() []Route {
	return []Route{
		{"GET /api/v1/getting-started", auth.RoleViewer, h.getGettingStarted},
		// The marks and choices are the project's: a Viewer and a Reviewer read
		// them.
		{"PATCH /api/v1/getting-started", auth.RoleEditor, h.patchGettingStarted},
		// What is in a person's own menu bar is theirs, whatever their role.
		{"PUT /api/v1/getting-started/dismissed", auth.RoleViewer, h.putGettingStartedDismissed},
		{"GET /api/v1/example-page", auth.RoleViewer, h.getExamplePage},
	}
}

// guide is the project and the person of a Getting started route, answering 501
// without a store. The person is all zeros for a caller that is no person: in
// development, and for an API key.
func (h *Handlers) guide(w http.ResponseWriter, r *http.Request) (tid, person uuid.UUID, ok bool) {
	if h.gettingStarted == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("getting started is not available with this store"))
		return uuid.Nil, uuid.Nil, false
	}
	tid, ok = h.tenant(w, r)
	actor, _ := auth.ActorFromContext(r.Context())
	return tid, actor.UserID, ok
}

func (h *Handlers) getGettingStarted(w http.ResponseWriter, r *http.Request) {
	if tid, person, ok := h.guide(w, r); ok {
		h.writeGettingStarted(w, r, tid, person)
	}
}

func (h *Handlers) writeGettingStarted(w http.ResponseWriter, r *http.Request, tid, person uuid.UUID) {
	st, err := h.gettingStarted.Get(r.Context(), tid, person)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handlers) patchGettingStarted(w http.ResponseWriter, r *http.Request) {
	tid, person, ok := h.guide(w, r)
	if !ok {
		return
	}
	var in gettingstarted.Change
	if !decodeJSON(w, r, &in) {
		return
	}
	err := h.gettingStarted.Update(r.Context(), tid, in)
	if errors.Is(err, gettingstarted.ErrInvalid) {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	h.writeGettingStarted(w, r, tid, person)
}

func (h *Handlers) putGettingStartedDismissed(w http.ResponseWriter, r *http.Request) {
	tid, person, ok := h.guide(w, r)
	if !ok {
		return
	}
	var in struct {
		Dismissed bool `json:"dismissed"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.gettingStarted.SetDismissed(r.Context(), tid, person, in.Dismissed); err != nil {
		h.writeErr(w, err)
		return
	}
	h.writeGettingStarted(w, r, tid, person)
}

// ExamplePage is what an example call to the delivery API asks for: a page
// that is published, nil when none is, in the project's default language.
type ExamplePage struct {
	Page   *HomeDocument `json:"page"`
	Locale string        `json:"locale"`
}

// examplePage is the home page while it is published; without that, the page
// that was published first.
func (h *Handlers) examplePage(ctx context.Context, tid uuid.UUID) (*HomeDocument, error) {
	home, err := h.homePage(ctx, tid)
	if err != nil {
		return nil, err
	}
	// The most recently published first, so the last page is the first one.
	docs, err := h.store.List(ctx, tid, content.ListFilter{Status: content.StatusPublished, NoBody: true, Order: content.OrderPublished})
	if err != nil {
		return nil, err
	}
	var first *HomeDocument
	for _, d := range docs {
		if !isPage(ctx, d.Type) {
			continue
		}
		first = &HomeDocument{ID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug}
		if home.Document != nil && d.ID == home.Document.ID {
			break
		}
	}
	return first, nil
}

func (h *Handlers) getExamplePage(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	langs, err := settings.ProjectLanguages(r.Context(), h.settings, tid, h.defaultLocale)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	page, err := h.examplePage(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ExamplePage{Page: page, Locale: langs.Default()})
}
