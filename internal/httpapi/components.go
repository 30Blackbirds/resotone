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
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// componentTenant resolves the tenant from the verified actor and refuses when
// components are not wired. It writes the refusal itself.
func (h *Handlers) componentTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tenant, ok := h.tenant(w, r)
	if !ok {
		return uuid.Nil, false
	}
	if h.components == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("components not configured"))
		return uuid.Nil, false
	}
	return tenant, true
}

func (h *Handlers) componentTarget(w http.ResponseWriter, r *http.Request) (tenant, id uuid.UUID, ok bool) {
	tenant, ok = h.componentTenant(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid component id"))
		return uuid.Nil, uuid.Nil, false
	}
	return tenant, id, true
}

// componentError maps the service's answers. A refusal says what to do next;
// anything unexpected is a 500 that says nothing.
func (h *Handlers) componentError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		invalid *schema.SettingsError
		inUse   *components.InUseError
		cond    *components.ConditionError
		confirm *components.ConfirmError
		removed *components.RemovedError
		filled  *components.FilledError
	)
	switch {
	case errors.As(err, &invalid):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": invalid.Error(), "problems": invalid.Problems})
	case errors.As(err, &inUse):
		writeJSON(w, http.StatusConflict, map[string]any{"error": inUse.Error(), "usage": inUse.Usage})
	case errors.As(err, &confirm):
		h.nameDropped(r, confirm.Preview.Dropped)
		writeJSON(w, http.StatusConflict, map[string]any{
			"code": "confirm_dropped", "error": confirm.Error(), "field": confirm.Field,
			"dropped": confirm.Preview.Dropped, "preview": confirm.Preview,
		})
	case errors.As(err, &filled):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "confirm_filled", "error": filled.Error(), "filled": filled.Fields})
	case errors.As(err, &removed):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "confirm_removed", "error": removed.Error(), "removed": removed.Fields})
	case errors.As(err, &cond):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "field_is_condition", "error": cond.Error(), "fields": cond.Fields})
	case errors.Is(err, components.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("no such component"))
	case errors.Is(err, components.ErrFieldNotFound):
		writeJSON(w, http.StatusNotFound, errBody("no such field"))
	case errors.Is(err, components.ErrNameTaken):
		writeJSON(w, http.StatusConflict, errBody("a component of that name already exists in this project"))
	case errors.Is(err, components.ErrFieldTaken):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "field_taken", "error": "the component already has a field of that name; restore it if it was removed"})
	case errors.Is(err, components.ErrStale):
		writeJSON(w, http.StatusConflict, errBody("the component changed since you read it; reload it and make your change again"))
	case errors.Is(err, components.ErrKindChange):
		writeJSON(w, http.StatusUnprocessableEntity, errBody("a component's kind cannot be changed after it is created"))
	case errors.Is(err, components.ErrNotNavigation):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "not_a_navigation", "error": "only a navigation can be removed here; another global component is deleted in Components"})
	case errors.Is(err, components.ErrFieldDropped):
		writeJSON(w, http.StatusUnprocessableEntity, errBody(err.Error()))
	default:
		if h.log != nil {
			h.log.Error("components_api_failed", "path", r.URL.Path, "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// nameDropped fills in the names of the files and documents in a report. One
// that is gone keeps its id only.
func (h *Handlers) nameDropped(r *http.Request, d *components.Dropped) {
	actor, _ := auth.ActorFromContext(r.Context())
	tenant, err := uuid.Parse(actor.Tenant)
	if err != nil || d == nil {
		return
	}
	nameOf := func(p schema.Part) string {
		id, err := uuid.Parse(p.ID)
		switch {
		case err != nil:
		case p.Kind == schema.PartFile && h.media != nil:
			if a, err := h.media.Get(r.Context(), tenant, id); err == nil {
				return a.Filename
			}
		case p.Kind == schema.PartDocument && h.store != nil:
			if doc, err := h.store.Get(r.Context(), tenant, id); err == nil {
				return doc.Title
			}
		}
		return ""
	}
	names := map[string]string{}
	fill := func(parts []schema.Part) {
		for i, p := range parts {
			if p.ID == "" {
				continue
			}
			key := p.Kind + p.ID
			if _, known := names[key]; !known {
				names[key] = nameOf(p)
			}
			parts[i].Name = names[key]
		}
	}
	for _, from := range d.First {
		fill(from.Kept)
		fill(from.Lost)
	}
}

// auditComponent records who changed which component. Telemetry only: the
// activity log is a later milestone.
func (h *Handlers) auditComponent(r *http.Request, event string, id uuid.UUID, attrs ...any) {
	if h.log == nil {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	h.log.Info(event, append([]any{"tenant", actor.Tenant, "by", actor.UserID.String(), "component", id.String()}, attrs...)...)
}

// decodeStrict reads a JSON body and refuses unknown members, so a typo in a
// setting is an error rather than a setting silently not saved.
func decodeStrict(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid JSON: "+err.Error()))
		return false
	}
	return true
}

func (h *Handlers) listComponents(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.componentTenant(w, r)
	if !ok {
		return
	}
	switch r.URL.Query().Get("include") {
	case "":
	case "usage":
		h.listComponentsWithUsage(w, r, tenant)
		return
	default:
		writeJSON(w, http.StatusBadRequest, errBody("include can only be usage"))
		return
	}
	cs, err := h.components.List(r.Context(), tenant)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	if cs == nil {
		cs = []schema.Component{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"components": cs})
}

// listComponentsWithUsage is the list with where each component is used, so
// the unused ones can be marked and filtered (US-R207).
func (h *Handlers) listComponentsWithUsage(w http.ResponseWriter, r *http.Request, tenant uuid.UUID) {
	cs, err := h.components.ListWithUsage(r.Context(), tenant)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"components": cs})
}

func (h *Handlers) getComponent(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	c, err := h.components.Get(r.Context(), tenant, id)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type createComponentRequest struct {
	Name string      `json:"name"`
	Kind schema.Kind `json:"kind"`
}

func (h *Handlers) createComponent(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.componentTenant(w, r)
	if !ok {
		return
	}
	var in createComponentRequest
	if !decodeStrict(w, r, &in) {
		return
	}
	if !in.Kind.Valid() {
		writeJSON(w, http.StatusUnprocessableEntity, errBody("kind must be content_type, global, nestable or universal"))
		return
	}
	c, err := h.components.Create(r.Context(), tenant, in.Name, in.Kind)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.created", c.ID, "name", c.Name, "kind", string(c.Kind))
	writeJSON(w, http.StatusCreated, c)
}

// saveComponent writes every field of a component in one step (US-R208). The
// body names the version it was read at; a later save by someone else is 409.
func (h *Handlers) saveComponent(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	var in components.SaveInput
	if !decodeStrict(w, r, &in) {
		return
	}
	c, err := h.components.Save(r.Context(), tenant, id, in)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.saved", c.ID, "version", c.Version)
	writeJSON(w, http.StatusOK, c)
}

type patchComponentRequest struct {
	Name    *string      `json:"name"`
	Kind    *schema.Kind `json:"kind"`
	Version int          `json:"version"`
}

// patchComponent renames a component. A kind is shown but fixed (US-R205):
// asking to change it is 422.
func (h *Handlers) patchComponent(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	var in patchComponentRequest
	if !decodeStrict(w, r, &in) {
		return
	}
	if in.Kind != nil {
		h.componentError(w, r, h.components.SetKind(r.Context(), tenant, id, *in.Kind))
		return
	}
	if in.Name == nil {
		writeJSON(w, http.StatusBadRequest, errBody("nothing to change: give a name"))
		return
	}
	c, err := h.components.Rename(r.Context(), tenant, id, *in.Name, in.Version)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.renamed", c.ID, "name", c.Name)
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) deleteComponent(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	if err := h.components.Delete(r.Context(), tenant, id); err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.deleted", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) componentUsage(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	u, err := h.components.Usage(r.Context(), tenant, id)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handlers) addComponentField(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	var f components.FieldInput
	if !decodeStrict(w, r, &f) {
		return
	}
	c, err := h.components.AddField(r.Context(), tenant, id, f)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.field_added", c.ID, "field", f.Name)
	writeJSON(w, http.StatusCreated, c)
}

// readVersion is the component version a change was made from, 0 when the
// request does not say. ok is false after it answered 400.
func readVersion(w http.ResponseWriter, r *http.Request) (version int, ok bool) {
	v := r.URL.Query().Get("version")
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		writeJSON(w, http.StatusBadRequest, errBody("version must be a positive whole number"))
		return 0, false
	}
	return n, true
}

// removeComponentField takes a field off the form. Its values stay in the
// documents and the field can be restored (US-R213); the answer says how many
// documents hold a value.
func (h *Handlers) removeComponentField(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	version, ok := readVersion(w, r)
	if !ok {
		return
	}
	field := r.PathValue("field")
	c, held, err := h.components.RemoveField(r.Context(), tenant, id, field, version)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.field_removed", c.ID, "field", field)
	writeJSON(w, http.StatusOK, map[string]any{"component": c, "documentsWithValues": held})
}

func (h *Handlers) restoreComponentField(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	version, ok := readVersion(w, r)
	if !ok {
		return
	}
	field := r.PathValue("field")
	c, err := h.components.RestoreField(r.Context(), tenant, id, field, version)
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.auditComponent(r, "component.field_restored", c.ID, "field", field)
	writeJSON(w, http.StatusOK, c)
}

// previewTypeRequest is a field as it would be saved, how many of the values
// that lose something to leave out, and the time zone of whoever asks.
type previewTypeRequest struct {
	schema.Field
	Offset   int    `json:"offset"`
	TimeZone string `json:"timeZone"`
}

// previewFieldType says, before a save, what another type, Translated setting
// or shape does to the stored values, and names those that lose something
// (US-R219, US-R220, US-R228).
func (h *Handlers) previewFieldType(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	var in previewTypeRequest
	if !decodeStrict(w, r, &in) {
		return
	}
	p, err := h.components.PreviewType(r.Context(), tenant, id, r.PathValue("field"),
		components.PreviewInput{To: in.Field, From: in.Offset, TimeZone: in.TimeZone})
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	h.nameDropped(r, p.Dropped)
	writeJSON(w, http.StatusOK, p)
}

// fieldChoices says which choices of an option field documents use, and how
// many: a value that is used cannot be changed (US-R231).
func (h *Handlers) fieldChoices(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.componentTarget(w, r)
	if !ok {
		return
	}
	used, err := h.components.ChoicesInUse(r.Context(), tenant, id, r.PathValue("field"))
	if err != nil {
		h.componentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"choices": used})
}

// fieldTypes is the catalog the field picker offers (US-R212).
func (h *Handlers) fieldTypes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"fieldTypes": schema.FieldTypes,
		"convertsTo": schema.ConvertsToAll(),
		"assetKinds": schema.AssetKindNames(),
		"formatting": schema.FormatNames(),
	})
}

// documentProblems lists what keeps a document from being published: the
// rules of its component that the draft breaks (US-R209, US-R244).
func (h *Handlers) documentProblems(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return
	}
	// The editor's draft when the store keeps one apart from what is live
	// (US-R130): that is what Publish would put live.
	typ, body, err := h.publishCandidate(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	problems, err := h.problems(r.Context(), tid, typ, body)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"problems": problems})
}

// bodyProblems lists the rules a body that is not saved yet breaks, so the
// editor says so under each field while it is typed (US-R113). They are the
// rules Publish checks, except "fill this in": a page being written is not
// scolded for what is still empty.
func (h *Handlers) bodyProblems(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	var in struct {
		Type string          `json:"type"`
		Body json.RawMessage `json:"body"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if _, ok := schema.FromContext(r.Context()).DocType(in.Type); !ok {
		writeJSON(w, http.StatusBadRequest, errBody("unknown doc-type: "+in.Type))
		return
	}
	// As a save would store it, so the rules see what they will see then.
	body, ok := h.normalizeBody(w, r, in.Type, in.Body)
	if !ok {
		return
	}
	problems, err := h.check(r.Context(), tid, in.Type, body, schema.RuleOptions{SkipRequired: true})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"problems": problems})
}

// problems checks a document against its component's rules. A document of a
// type the project no longer has is one problem, not an error: it stays
// readable and savable, and cannot be published.
func (h *Handlers) problems(ctx context.Context, tenant uuid.UUID, docType string, body json.RawMessage) ([]schema.Problem, error) {
	return h.check(ctx, tenant, docType, body, schema.RuleOptions{})
}

// check is problems with options of its own; the project's are filled in.
func (h *Handlers) check(ctx context.Context, tenant uuid.UUID, docType string, body json.RawMessage, opt schema.RuleOptions) ([]schema.Problem, error) {
	reg := schema.FromContext(ctx)
	if _, ok := reg.DocType(docType); !ok {
		return []schema.Problem{{Rule: "unknownComponent", Message: "the project has no component " + docType}}, nil
	}
	if err := h.projectRules(ctx, tenant, &opt); err != nil {
		return nil, err
	}
	problems, err := schema.CheckRules(reg, docType, body, opt)
	if err != nil {
		return nil, err
	}
	if problems == nil {
		problems = []schema.Problem{}
	}
	return problems, nil
}

// projectRules fills in what the project itself decides about the rules, and
// where they look things up.
func (h *Handlers) projectRules(ctx context.Context, tenant uuid.UUID, opt *schema.RuleOptions) error {
	locale, err := h.mainLocale(ctx, tenant)
	if err != nil {
		return err
	}
	opt.DefaultLocale, opt.Lookups = locale, &lookups{h: h, ctx: ctx, tenant: tenant}
	if h.settings != nil {
		if opt.Zone, err = settings.Zone(ctx, h.settings, tenant); err != nil {
			return err
		}
	}
	if h.media == nil {
		return nil
	}
	rules, err := h.media.Rules(ctx, tenant)
	opt.ProjectRequiresAlt = rules.RequireAlt
	return err
}

// mainLocale is the language a translated required field must be filled in in:
// the installation's default, or the project's first language when the project
// has languages of its own without it. The editor shows only the project's
// languages, so nobody could fill in another.
func (h *Handlers) mainLocale(ctx context.Context, tenant uuid.UUID) (string, error) {
	langs, err := h.projectLanguages(ctx, tenant)
	if err != nil {
		return h.defaultLocale, err
	}
	return langs[0], nil
}

// flagBroken counts, for every item, the rules that keep it from being
// published (US-R209). Counted when the list is read, so a changed component
// shows at once; what one item looks up is kept for the rest.
func (h *Handlers) flagBroken(ctx context.Context, tenant uuid.UUID, items []content.TreeItem) error {
	reg := schema.FromContext(ctx)
	var opt schema.RuleOptions
	if err := h.projectRules(ctx, tenant, &opt); err != nil {
		return err
	}
	for i, it := range items {
		if _, ok := reg.DocType(it.Type); !ok {
			items[i].Problems = 1
			continue
		}
		problems, err := schema.CheckRules(reg, it.Type, it.Body, opt)
		if err != nil {
			return err
		}
		items[i].Problems = len(schema.Blocking(problems))
	}
	return nil
}

// publishCandidate is the type and body Publish would put live: the editor's
// draft when the store keeps drafts, else the stored document.
func (h *Handlers) publishCandidate(ctx context.Context, tenant, id uuid.UUID) (string, json.RawMessage, error) {
	if h.editorial != nil {
		d, err := h.editorial.Draft(ctx, tenant, id)
		return d.Type, d.Body, err
	}
	d, err := h.store.Get(ctx, tenant, id)
	return d.Type, d.Body, err
}

// lookups answers the rules' questions about other records of the project,
// once per id within one request.
type lookups struct {
	h      *Handlers
	ctx    context.Context
	tenant uuid.UUID
	docs   map[string]string
	assets map[string]assetFacts
	// lists holds each list's values, read once per request; nil for a list
	// the project does not have.
	lists map[string]map[string]bool
}

// assetFacts is what the rules need to know about a file; kind "" is a file
// that is missing or in the bin.
type assetFacts struct {
	kind   string
	hasAlt bool
}

func (l *lookups) Document(id string) (string, bool) {
	if t, ok := l.docs[id]; ok {
		return t, t != ""
	}
	if l.docs == nil {
		l.docs = map[string]string{}
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		l.docs[id] = ""
		return "", false
	}
	d, err := l.h.store.Get(l.ctx, l.tenant, uid)
	if err != nil || d.IsDeleted() {
		l.docs[id] = ""
		return "", false
	}
	l.docs[id] = d.Type
	return d.Type, true
}

// ListHas reports whether the project's list has the value. Without a lists
// service every value counts as there, so no rule fires on it; a list the
// project does not have has no values.
func (l *lookups) ListHas(list, value string) bool {
	if l.h.lists == nil {
		return true
	}
	values, ok := l.lists[list]
	if !ok {
		if l.lists == nil {
			l.lists = map[string]map[string]bool{}
		}
		entries, err := l.h.lists.Export(l.ctx, l.tenant, list)
		if err == nil {
			values = make(map[string]bool, len(entries))
			for _, e := range entries {
				values[e.Value] = true
			}
		}
		l.lists[list] = values
	}
	return values[value]
}

// Asset reports a file's kind and whether the file has alt text of its own or
// is marked as needing none, which satisfies an alt rule as alt text on the
// field's value does. Without a media service every file counts as present and
// of no known kind, so no rule fires on it.
func (l *lookups) Asset(id string) (string, bool, bool) {
	if l.h.media == nil {
		return "", true, true
	}
	if f, ok := l.assets[id]; ok {
		return f.kind, f.hasAlt, f.kind != ""
	}
	if l.assets == nil {
		l.assets = map[string]assetFacts{}
	}
	var f assetFacts
	if uid, err := uuid.Parse(strings.TrimSpace(id)); err == nil {
		if a, err := l.h.media.Get(l.ctx, l.tenant, uid); err == nil && !a.IsDeleted() {
			f = assetFacts{kind: schema.AssetKindOf(a.Mime), hasAlt: a.Described()}
		}
	}
	l.assets[id] = f
	return f.kind, f.hasAlt, f.kind != ""
}
