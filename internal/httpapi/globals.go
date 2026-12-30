package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Global settings (US-R150–R156): everything for the whole site that is not a
// page. Each global component of the project is a tab in Studio, and each has
// exactly one document, at its singleton slug. A navigation is a global
// component with a navigation field (schema.NewNavigation).
//
// The routes name a global by its component name. Under them sit the same
// draft, publish, discard and history actions a document has, on the
// component's one document; the document is made by the first save, so a new
// global component needs nothing more than its tab.
func (h *Handlers) globalRoutes() []Route {
	const (
		viewer    = auth.RoleViewer
		editor    = auth.RoleEditor
		publisher = auth.RolePublisher
		developer = auth.RoleDeveloper
		admin     = auth.RoleAdmin
	)
	return []Route{
		{"GET /api/v1/globals", viewer, h.listGlobals},
		// A Developer adds a navigation for the site they build (US-R153).
		// Renaming one changes what a running site asks for by name: an
		// Admin's decision, like any component (US-R154).
		{"POST /api/v1/globals", developer, h.createNavigation},
		{"GET /api/v1/globals/{component}", viewer, h.getGlobal},
		{"PATCH /api/v1/globals/{component}", admin, h.renameGlobal},
		{"DELETE /api/v1/globals/{component}", admin, h.removeNavigation},
		{"PUT /api/v1/globals/{component}/draft", editor, h.saveGlobalDraft},
		{"POST /api/v1/globals/{component}/publish", publisher, h.publishGlobal},
		{"POST /api/v1/globals/{component}/discard", editor, h.discardGlobal},
		{"GET /api/v1/globals/{component}/versions", viewer, h.globalHistory},
		{"POST /api/v1/globals/{component}/versions/{version}/restore", editor, h.restoreGlobal},
	}
}

// Global is one global component and its document as the editor sees it.
// Document.ID is empty and Document.Version 0 until the first save.
type Global struct {
	Component  schema.Component       `json:"component"`
	Navigation bool                   `json:"navigation"`
	Document   content.EditorDocument `json:"document"`
}

// globalTenant is the tenant of a globals route, and whether the parts it
// needs are wired.
func (h *Handlers) globalTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if h.editorial == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("the editor is not available with this store"))
		return uuid.Nil, false
	}
	return h.componentTenant(w, r)
}

// globalComponents lists the project's global components, oldest first: the
// tabs keep their places when one is renamed or added.
func (h *Handlers) globalComponents(ctx context.Context, tid uuid.UUID) ([]schema.Component, error) {
	all, err := h.components.Store.List(ctx, tid)
	if err != nil {
		return nil, err
	}
	out := make([]schema.Component, 0, len(all))
	for _, c := range all {
		if c.Kind == schema.KindGlobal {
			out = append(out, c)
		}
	}
	return out, nil
}

// globalTarget finds the global component the {component} path value names,
// answering 404 when there is none.
func (h *Handlers) globalTarget(w http.ResponseWriter, r *http.Request) (uuid.UUID, schema.Component, bool) {
	tid, ok := h.globalTenant(w, r)
	if !ok {
		return uuid.Nil, schema.Component{}, false
	}
	all, err := h.globalComponents(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return uuid.Nil, schema.Component{}, false
	}
	name := r.PathValue("component")
	for _, c := range all {
		if c.Name == name {
			return tid, c, true
		}
	}
	writeJSON(w, http.StatusNotFound, errBody("the project has no global component "+strconv.Quote(name)))
	return uuid.Nil, schema.Component{}, false
}

// globalDocument is the component's one document, from the live row's id.
// found is false when it has not been saved yet; the document is then the
// empty draft the first save makes.
func (h *Handlers) globalDocument(ctx context.Context, tid uuid.UUID, c schema.Component) (content.EditorDocument, bool, error) {
	slug := schema.SingletonSlug(c.Name)
	d, err := h.store.GetBySlug(ctx, tid, c.Name, slug)
	if errors.Is(err, content.ErrNotFound) {
		return content.EditorDocument{Type: c.Name, Title: c.Name, Slug: slug, Body: json.RawMessage(`{}`), Status: content.StatusDraft}, false, nil
	}
	if err != nil {
		return content.EditorDocument{}, false, err
	}
	ed, err := h.editorial.Draft(ctx, tid, d.ID)
	return ed, err == nil, err
}

func (h *Handlers) global(ctx context.Context, tid uuid.UUID, c schema.Component) (Global, error) {
	d, _, err := h.globalDocument(ctx, tid, c)
	return Global{Component: c, Navigation: c.IsNavigation(), Document: d}, err
}

// listGlobals is every tab of Global settings, with each one's lamp (US-R156).
func (h *Handlers) listGlobals(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.globalTenant(w, r)
	if !ok {
		return
	}
	all, err := h.globalComponents(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	out := make([]Global, 0, len(all))
	for _, c := range all {
		g, err := h.global(r.Context(), tid, c)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		out = append(out, g)
	}
	writeJSON(w, http.StatusOK, map[string]any{"globals": out})
}

func (h *Handlers) getGlobal(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.globalTarget(w, r)
	if !ok {
		return
	}
	g, err := h.global(r.Context(), tid, c)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

type newNavigationBody struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// createNavigation adds a navigation component (US-R153).
func (h *Handlers) createNavigation(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.globalTenant(w, r)
	if !ok {
		return
	}
	var in newNavigationBody
	if !decodeStrict(w, r, &in) {
		return
	}
	if in.Kind != "navigation" {
		writeJSON(w, http.StatusUnprocessableEntity, errBody(`kind must be "navigation"; other global components are made in Components`))
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "name_required", "error": "enter a name"})
		return
	}
	nav := schema.NewNavigation(name)
	c, err := h.components.Create(r.Context(), tid, nav.Name, nav.Kind, nav.Fields...)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.globalEvent(r, "global.navigation_created", c)
	g, err := h.global(r.Context(), tid, c)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

type renameGlobalBody struct {
	Name string `json:"name"`
}

// renameGlobal gives a global component a new name (US-R154). Its document
// moves with it, and the site finds it by the new name from the next publish.
func (h *Handlers) renameGlobal(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.globalTarget(w, r)
	if !ok {
		return
	}
	var in renameGlobalBody
	if !decodeStrict(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "name_required", "error": "enter a name"})
		return
	}
	renamed, err := h.components.Rename(r.Context(), tid, c.ID, name, 0)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	event := "global.renamed"
	if renamed.IsNavigation() {
		event = "global.navigation_renamed"
	}
	h.globalEvent(r, event, renamed)
	g, err := h.global(r.Context(), tid, renamed)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// removeNavigation removes a navigation for good (US-R153): the component, its
// document, draft and history and what is planned for it. A site that still
// asks for it gets nothing.
func (h *Handlers) removeNavigation(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.globalTarget(w, r)
	if !ok {
		return
	}
	if err := h.components.RemoveNavigation(r.Context(), tid, c.ID); err != nil {
		h.componentError(w, r, err)
		return
	}
	h.globalEvent(r, "global.navigation_removed", c)
	w.WriteHeader(http.StatusNoContent)
}

type globalDraftBody struct {
	Body        *json.RawMessage `json:"body"`
	BaseVersion *int             `json:"baseVersion"`
}

// saveGlobalDraft stores the draft of a global component (US-R150, US-R155),
// making its document on the first save. Like a document's draft, an empty
// required field does not stop it; a value of the wrong shape does, and so
// does a navigation item with a bad address or a new link to a page that does
// not exist (US-R152).
func (h *Handlers) saveGlobalDraft(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.globalTarget(w, r)
	if !ok {
		return
	}
	var in globalDraftBody
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Body == nil {
		writeJSON(w, http.StatusBadRequest, errBody("body is required"))
		return
	}
	if err := schema.ValidateDocument(schema.FromContext(r.Context()), c.Name, *in.Body); err != nil {
		writeInvalidValue(w, err)
		return
	}
	clean, ok := h.normalizeBody(w, r, c.Name, *in.Body)
	if !ok {
		return
	}
	cur, found, err := h.globalDocument(r.Context(), tid, c)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	before := json.RawMessage(`{}`)
	if found {
		before = cur.Body
	}
	if c.IsNavigation() {
		bad, err := h.navigationProblems(r.Context(), tid, c, before, clean)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		if len(bad) > 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "invalid_value", "error": bad[0].Message, "problems": bad})
			return
		}
	}
	if h.altRefused(w, r, tid, c.Name, before, clean) {
		return
	}
	var d content.EditorDocument
	if found {
		d, err = h.editorial.SaveDraft(r.Context(), tid, cur.ID, content.DraftInput{Body: &clean, BaseVersion: in.BaseVersion})
	} else {
		d, err = h.createGlobalDocument(r.Context(), tid, c, clean, in.BaseVersion)
	}
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.globalEvent(r, "global.draft_saved", c)
	writeJSON(w, http.StatusOK, d)
}

// navigationProblems are what stops a save of a navigation's items.
func (h *Handlers) navigationProblems(ctx context.Context, tid uuid.UUID, c schema.Component, saved, next json.RawMessage) ([]schema.Problem, error) {
	problems, err := h.problems(ctx, tid, c.Name, next)
	if err != nil {
		return nil, err
	}
	pages := &lookups{h: h, ctx: ctx, tenant: tid}
	missing, err := schema.NewMissingPages(c, saved, next, func(id string) bool {
		_, ok := pages.Document(id)
		return ok
	})
	return append(schema.NavigationProblems(c, problems), missing...), err
}

// createGlobalDocument makes a global component's one document. A save that
// names a version saw a document someone else has made since, or that is
// being made at the same moment: both are a version conflict (US-R141).
func (h *Handlers) createGlobalDocument(ctx context.Context, tid uuid.UUID, c schema.Component, body json.RawMessage, baseVersion *int) (content.EditorDocument, error) {
	if baseVersion != nil && *baseVersion != 0 {
		return content.EditorDocument{}, h.globalConflict(ctx, tid, c)
	}
	created, err := h.store.Create(ctx, tid, content.CreateInput{Type: c.Name, Slug: schema.SingletonSlug(c.Name), Title: c.Name, Body: body, SavedDraft: true})
	if errors.Is(err, content.ErrSlugConflict) {
		return content.EditorDocument{}, h.globalConflict(ctx, tid, c)
	}
	if err != nil {
		return content.EditorDocument{}, err
	}
	return h.editorial.Draft(ctx, tid, created.ID)
}

// globalConflict is the version conflict of a save that did not see the
// component's current document.
func (h *Handlers) globalConflict(ctx context.Context, tid uuid.UUID, c schema.Component) error {
	d, found, err := h.globalDocument(ctx, tid, c)
	if err != nil {
		return err
	}
	if !found {
		// The version the save names is gone (the document was removed).
		return &content.VersionConflictError{}
	}
	return &content.VersionConflictError{Version: d.Version, UpdatedAt: d.UpdatedAt}
}

// existingGlobal is the target global and its saved document, answering 404
// when the document has not been saved yet.
func (h *Handlers) existingGlobal(w http.ResponseWriter, r *http.Request) (uuid.UUID, schema.Component, content.EditorDocument, bool) {
	tid, c, ok := h.globalTarget(w, r)
	if !ok {
		return uuid.Nil, c, content.EditorDocument{}, false
	}
	d, found, err := h.globalDocument(r.Context(), tid, c)
	if err != nil {
		h.writeEditorErr(w, err)
		return uuid.Nil, c, d, false
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": "not_saved", "error": "nothing has been saved in " + c.Name + " yet"})
		return uuid.Nil, c, d, false
	}
	return tid, c, d, true
}

// publishGlobal makes the draft live (US-R155): the delivery API returns it.
// Empty required fields and broken rules block it, as for a document.
func (h *Handlers) publishGlobal(w http.ResponseWriter, r *http.Request) {
	tid, c, cur, ok := h.existingGlobal(w, r)
	if !ok {
		return
	}
	var in baseVersionBody
	if !decodeOptional(w, r, &in) {
		return
	}
	if h.publishChecked(w, r, tid, cur, in.BaseVersion) {
		h.globalEvent(r, "global.published", c)
	}
}

// discardGlobal drops the unpublished changes (US-R156).
func (h *Handlers) discardGlobal(w http.ResponseWriter, r *http.Request) {
	tid, c, cur, ok := h.existingGlobal(w, r)
	if !ok {
		return
	}
	var in baseVersionBody
	if !decodeOptional(w, r, &in) {
		return
	}
	d, err := h.editorial.Discard(r.Context(), tid, cur.ID, in.BaseVersion)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.globalEvent(r, "global.changes_discarded", c)
	writeJSON(w, http.StatusOK, d)
}

// globalHistory lists what happened to the global's document (US-R156); a
// global that was never saved has none.
func (h *Handlers) globalHistory(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.globalTarget(w, r)
	if !ok {
		return
	}
	cur, found, err := h.globalDocument(r.Context(), tid, c)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, map[string]any{"versions": []content.HistoryEntry{}})
		return
	}
	p, ok := historyPage(w, r)
	if !ok {
		return
	}
	entries, err := h.editorial.History(r.Context(), tid, cur.ID, p)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": entries})
}

// restoreGlobal makes a History entry the new draft; it never publishes.
func (h *Handlers) restoreGlobal(w http.ResponseWriter, r *http.Request) {
	tid, c, cur, ok := h.existingGlobal(w, r)
	if !ok {
		return
	}
	version, ok := versionNumber(w, r)
	if !ok {
		return
	}
	var in restoreBody
	if !decodeOptional(w, r, &in) {
		return
	}
	ctx, ok := h.restoring(w, r, tid, in)
	if !ok {
		return
	}
	d, err := h.editorial.RestoreVersion(ctx, tid, cur.ID, version, in.BaseVersion)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.globalEvent(r, "global.version_restored", c)
	writeJSON(w, http.StatusOK, d)
}

// globalEvent marks an action on Global settings on the request's span and in
// the audit log. The component's name only, never a value from it.
func (h *Handlers) globalEvent(r *http.Request, event string, c schema.Component) {
	h.auditEvent(r, event, c.ID, "component", c.Name)
}
