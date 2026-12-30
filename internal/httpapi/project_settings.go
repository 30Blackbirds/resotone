package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// homeSlug is the slug of the page a project opens on when none is chosen.
const homeSlug = "home"

// projectSettingRoutes are the settings that say what the project's site is:
// its home page, its languages, its time zone, the addresses it is shown from, and
// how documents and files are made.
func (h *Handlers) projectSettingRoutes() []Route {
	return []Route{
		{"GET /api/v1/settings/home", auth.RoleViewer, h.getHomePage},
		{"PUT /api/v1/settings/home", auth.RoleDeveloper, h.putHomePage},
		{"GET /api/v1/settings/locales", auth.RoleViewer, h.getLocales},
		{"PUT /api/v1/settings/locales", auth.RoleDeveloper, h.putLocales},
		{"GET /api/v1/settings/languages", auth.RoleViewer, h.getLanguages},
		{"PUT /api/v1/settings/languages", auth.RoleDeveloper, h.putLanguages},
		{"GET /api/v1/settings/documents", auth.RoleViewer, h.getDocumentSettings},
		{"PUT /api/v1/settings/documents", auth.RoleDeveloper, h.putDocumentSettings},
		{"GET /api/v1/settings/media", auth.RoleViewer, h.getMediaRules},
		{"PUT /api/v1/settings/media", auth.RoleDeveloper, h.putMediaRules},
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

// getLocales answers the languages the project chose, [] when it chose none.
func (h *Handlers) getLocales(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	c, err := h.settings.LanguageChoice(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if c.Locales == nil {
		c.Locales = []string{} // always an array
	}
	writeJSON(w, http.StatusOK, map[string]any{"locales": c.Locales})
}

// putLocales changes the languages alone, and with none goes back to not having
// chosen. A default language that is taken away is no longer the default.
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
		writeInvalidLanguages(w, http.StatusBadRequest, err)
		return
	}
	c, err := h.settings.LanguageChoice(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if c.Locales = locales; !slices.Contains(locales, c.Default) {
		c.Default = ""
	}
	if h.storeLanguages(w, r, tid, c) {
		h.getLocales(w, r)
	}
}

func (h *Handlers) storeLanguages(w http.ResponseWriter, r *http.Request, tid uuid.UUID, c settings.LanguageChoice) bool {
	if err := h.settings.SetLanguageChoice(r.Context(), tid, c); err != nil {
		h.writeErr(w, err)
		return false
	}
	h.auditEvent(r, "project.languages_changed", tid, "languages", len(c.Locales))
	return true
}

func writeInvalidLanguages(w http.ResponseWriter, status int, err error) {
	body := map[string]any{"code": "invalid_locales", "error": err.Error()}
	var unknown *settings.UnknownLocaleError
	switch {
	case errors.As(err, &unknown):
		body["code"], body["locale"] = "unknown_locale", unknown.Code
	case errors.Is(err, settings.ErrNoLocale):
		body["code"] = "no_locale"
	case errors.Is(err, settings.ErrDefaultLocale):
		body["code"] = "invalid_default_locale"
	}
	writeJSON(w, status, body)
}

// languages are a project's as getLanguages answers them.
type languages struct {
	settings.LanguageChoice
	// Chosen is false while they are only what the installation gives.
	Chosen bool `json:"chosen"`
}

// getLanguages answers the languages as everything reads them: a project that
// chose none has the installation's.
func (h *Handlers) getLanguages(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	l, err := h.projectLanguages(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, languages{settings.LanguageChoice{Locales: l.All, Default: l.Default(), Fallback: l.Fallback}, l.Chosen})
}

// putLanguages replaces them (US-R313). Text in a language that is taken away
// is kept, and neither shown nor delivered until the language is back.
func (h *Handlers) putLanguages(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	c := settings.LanguageChoice{Fallback: true}
	if !decodeJSON(w, r, &c) {
		return
	}
	c, err := c.Check()
	if err != nil {
		writeInvalidLanguages(w, http.StatusUnprocessableEntity, err)
		return
	}
	if h.storeLanguages(w, r, tid, c) {
		h.getLanguages(w, r)
	}
}

// documentSettings are how the project's documents are made. A default type
// that documents can no longer be made of counts as none.
func (h *Handlers) documentSettings(r *http.Request, tid uuid.UUID) (settings.Documents, error) {
	if h.settings == nil {
		return settings.Documents{}, nil
	}
	d, err := h.settings.Documents(r.Context(), tid)
	if err != nil || d.DefaultType == "" {
		return d, err
	}
	ok, err := h.canMake(r, tid, d.DefaultType)
	if !ok {
		d.DefaultType = ""
	}
	return d, err
}

// canMake reports whether new documents of type typ can be made.
func (h *Handlers) canMake(r *http.Request, tid uuid.UUID, typ string) (bool, error) {
	enabled, err := h.enabledTypes(r, tid)
	return isPage(r.Context(), typ) && settings.Enabled(enabled, typ), err
}

func (h *Handlers) getDocumentSettings(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	d, err := h.documentSettings(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// putDocumentSettings chooses how documents are made (US-R310). A slug that is
// there keeps its letters when they are no longer allowed.
func (h *Handlers) putDocumentSettings(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var d settings.Documents
	if !decodeJSON(w, r, &d) {
		return
	}
	if d.DefaultType != "" {
		can, err := h.canMake(r, tid, d.DefaultType)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		if !can {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "invalid_default_type", "error": "defaultType must be a content type of this project that documents can be made of"})
			return
		}
	}
	if err := h.settings.SetDocuments(r.Context(), tid, d); err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "project.updated", tid, "defaultType", d.DefaultType, "specialSlugs", d.SpecialSlugs)
	writeJSON(w, http.StatusOK, d)
}

// slugRefused answers 400 for a new slug with letters the project does not
// allow. The stores hold any slug that is safe in an address; what a project
// wants of its own is asked here. current is the slug the document has: it, and
// the folder of a whole address, are not new.
func (h *Handlers) slugRefused(w http.ResponseWriter, r *http.Request, tid uuid.UUID, slug, current string) bool {
	_, last := content.SplitSlug(slug)
	if _, now := content.SplitSlug(current); last == now || content.PlainSlug(last) || !content.ValidSlug(slug) {
		return false // an invalid one is refused by the store
	}
	d, err := h.documentSettings(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return true
	}
	if !d.SpecialSlugs {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "invalid_slug", "error": "A slug of this project can only have a-z, 0-9, underscores and hyphens"})
	}
	return !d.SpecialSlugs
}

// mediaRules are the project's rules for files, and the most the installation
// lets a project choose.
type mediaRules struct {
	media.Rules
	Limit media.Rules `json:"limit"`
}

func (h *Handlers) mediaSettingsTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if h.media == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("media not configured"))
		return uuid.Nil, false
	}
	return h.settingsTenant(w, r)
}

func (h *Handlers) getMediaRules(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.mediaSettingsTenant(w, r)
	if !ok {
		return
	}
	rules, err := h.media.Rules(r.Context(), tid)
	if err != nil {
		h.writeMediaErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mediaRules{Rules: rules, Limit: h.media.Limit()})
}

// putMediaRules replaces the project's rules for files (US-R314). Files that
// are there stay; one that breaks a rule is flagged where files are listed.
func (h *Handlers) putMediaRules(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.mediaSettingsTenant(w, r)
	if !ok {
		return
	}
	var in media.Rules
	if !decodeJSON(w, r, &in) {
		return
	}
	in, err := h.media.CheckRules(in)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "invalid_media_rules", "error": strings.TrimPrefix(err.Error(), media.ErrInvalid.Error()+": ")})
		return
	}
	if err := h.settings.SetMediaRules(r.Context(), tid, settings.MediaRules(in)); err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "project.media_rules_changed", tid, "maxBytes", in.MaxBytes, "types", len(in.AllowedTypes), "requireAlt", in.RequireAlt)
	h.getMediaRules(w, r)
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
