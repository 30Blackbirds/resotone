package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"

	"github.com/30blackbirds/resotone/internal/observability"
)

// The editor's routes (M6): the page tree, drafts that do not go live, and
// publishing them. A route that changes a draft takes the version the editor
// opened (baseVersion), so two people cannot overwrite each other (US-R141).

// editorRoutes are the editor's entries of the route table.
func (h *Handlers) editorRoutes() []Route {
	const (
		viewer    = auth.RoleViewer
		editor    = auth.RoleEditor
		publisher = auth.RolePublisher
	)
	return []Route{
		{"GET /api/v1/documents/tree", viewer, h.documentTree},
		{"GET /api/v1/document-folders", viewer, h.listFolders},
		{"POST /api/v1/document-folders", editor, h.createFolder},
		{"PATCH /api/v1/document-folders/{id}", editor, h.renameFolder},
		{"DELETE /api/v1/document-folders/{id}", editor, h.deleteFolder},
		{"GET /api/v1/documents/{id}/draft", viewer, h.getDraft},
		{"PUT /api/v1/documents/{id}/draft", editor, h.saveDraft},
		{"POST /api/v1/documents/{id}/publish", publisher, h.publishDraft},
		{"POST /api/v1/documents/{id}/unpublish", publisher, h.unpublishDraft},
		{"POST /api/v1/documents/{id}/discard", editor, h.discardDraft},
		{"POST /api/v1/documents/{id}/duplicate", editor, h.duplicateDocument},
		{"POST /api/v1/documents/{id}/rename", editor, h.renameDocument},
		{"GET /api/v1/documents/{id}/versions", viewer, h.documentHistory},
		{"GET /api/v1/documents/{id}/versions/{version}", viewer, h.documentVersion},
		{"POST /api/v1/documents/{id}/versions/{version}/restore", editor, h.restoreVersion},
		{"GET /api/v1/documents/{id}/json", viewer, h.documentJSON},
		{"GET /api/v1/documents/{id}/schedule", viewer, h.getSchedule},
		{"POST /api/v1/documents/{id}/schedule", publisher, h.setSchedule},
		{"DELETE /api/v1/documents/{id}/schedule", publisher, h.cancelSchedule},
	}
}

// docID reads the {id} path value, answering 400 when it is not a UUID.
func docID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return uuid.Nil, false
	}
	return id, true
}

// editorTarget is the tenant and document id of an editor route, and whether
// the editor store is wired.
func (h *Handlers) editorTarget(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	if h.editorial == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("the editor is not available with this store"))
		return uuid.Nil, uuid.Nil, false
	}
	tid, ok := h.tenant(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok := docID(w, r)
	return tid, id, ok
}

// writeEditorErr adds the editor's own refusals to writeErr: each one says
// what happened in a code the Studio can act on, and in words it can show.
func (h *Handlers) writeEditorErr(w http.ResponseWriter, err error) {
	var vc *content.VersionConflictError
	var st *content.SlugTakenError
	if writeFolderErr(w, err) {
		return
	}
	switch {
	case errors.As(err, &vc):
		writeJSON(w, http.StatusConflict, map[string]any{
			"code": "version_conflict", "error": "someone saved a newer version",
			"version": vc.Version, "editor": vc.Editor, "updatedAt": vc.UpdatedAt,
		})
	case errors.As(err, &st):
		taken := map[string]any{
			"code": "slug_taken", "error": "That slug is used by " + st.HolderTitle(), "title": st.HolderTitle(),
		}
		if st.Free != "" {
			taken["free"] = st.Free
		}
		writeJSON(w, http.StatusConflict, taken)
	case errors.Is(err, content.ErrNothingToDiscard):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "nothing_to_discard", "error": "there are no unpublished changes"})
	case errors.Is(err, content.ErrNotPublished):
		writeJSON(w, http.StatusConflict, map[string]any{"code": "not_published", "error": "the document is not published"})
	case errors.Is(err, content.ErrNoSchedule):
		writeJSON(w, http.StatusNotFound, map[string]any{"code": "no_schedule", "error": "the document has no schedule"})
	case errors.Is(err, content.ErrPastTime):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "past_time", "error": "Pick a time in the future"})
	default:
		h.writeErr(w, err)
	}
}

// baseVersion is the optional {"baseVersion": n} of a publishing action.
type baseVersionBody struct {
	BaseVersion *int `json:"baseVersion"`
}

// restoreBody is what a restore may say: the version it was made from, and the
// time zone of whoever restores, which says when a day begins where the project
// has none and a date has a time since.
type restoreBody struct {
	baseVersionBody
	TimeZone string `json:"timeZone"`
}

// restoring puts what an old version is converted with on the context.
func (h *Handlers) restoring(w http.ResponseWriter, r *http.Request, tid uuid.UUID, in restoreBody) (context.Context, bool) {
	person, err := settings.CheckTimeZone(in.TimeZone)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return nil, false
	}
	languages, err := h.projectLanguages(r.Context(), tid)
	conv := schema.Conversion{Languages: languages.All}
	if err == nil && h.settings != nil {
		conv.Zone, err = settings.OwnZone(r.Context(), h.settings, tid)
	}
	if err == nil && conv.Zone == nil {
		conv.Zone, err = time.LoadLocation(person) // "" is UTC
	}
	if err != nil {
		h.writeErr(w, err)
		return nil, false
	}
	return schema.WithConversion(r.Context(), conv), true
}

// decodeOptional decodes a body that may be empty.
func decodeOptional(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.ContentLength == 0 {
		return true
	}
	return decodeJSON(w, r, dst)
}

// titledTree is the documents a filter keeps, each called what the editor
// calls it: the title field names the document (US-R240), and while it is empty
// the document's own title does.
func (h *Handlers) titledTree(ctx context.Context, tid uuid.UUID, f content.TreeFilter) ([]content.TreeItem, error) {
	titles := map[string]schema.Field{}
	f.TitleFields = map[string]string{}
	for _, dt := range schema.FromContext(ctx).DocTypes() {
		if t, ok := schema.MarkedTitle(dt.Fields); ok {
			titles[dt.Type], f.TitleFields[dt.Type] = t, t.Name
		}
	}
	locale, err := h.mainLocale(ctx, tid)
	if err != nil {
		return nil, err
	}
	items, err := h.editorial.Tree(ctx, tid, f)
	for i, it := range items {
		if t := schema.TitleText(titles[it.Type], it.TitleValue, locale); t != "" {
			items[i].Title = t
		}
	}
	return items, err
}

const (
	maxTreePage = 200
	// maxTreeNamed is how many types, and how many ids, one call can name: an
	// address that long still passes the proxies in front of the API.
	maxTreeNamed = 100
)

// treeFilter reads what a call to the page tree asks for; limit is 0 when it
// asks for everything.
func treeFilter(q url.Values) (f content.TreeFilter, limit int, err error) {
	f = content.TreeFilter{Q: q.Get("q"), Tags: q["tag"], Body: q.Get("problems") == "true", Status: q.Get("status")}
	if f.Status != "" && f.Status != content.StatusChanged && f.Status != content.StatusScheduled {
		return f, 0, fmt.Errorf("status must be %s or %s", content.StatusChanged, content.StatusScheduled)
	}
	for _, typ := range q["type"] {
		if typ != "" {
			f.Types = append(f.Types, typ)
		}
	}
	if len(f.Types) > maxTreeNamed {
		return f, 0, fmt.Errorf("type can be given at most %d times", maxTreeNamed)
	}
	if len(q["id"]) > maxTreeNamed {
		return f, 0, fmt.Errorf("id can be given at most %d times", maxTreeNamed)
	}
	for _, v := range q["id"] {
		id, err := uuid.Parse(v)
		if err != nil {
			return f, 0, errors.New("id must be the id of a document")
		}
		f.IDs = append(f.IDs, id)
	}
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxTreePage {
			return f, 0, fmt.Errorf("limit must be 1 to %d", maxTreePage)
		}
	}
	return f, limit, nil
}

// pageTree is the titled tree as the page tree shows it. Global settings never
// show in it (US-R110): a singleton type's document is edited in Global
// settings. A reference can point to one, so whoever asks for the globals gets
// them, without the address no site uses.
func (h *Handlers) pageTree(ctx context.Context, tid uuid.UUID, f content.TreeFilter, globals bool) ([]content.TreeItem, error) {
	items, err := h.titledTree(ctx, tid, f)
	single := globalTypes(ctx)
	out := items[:0]
	for _, it := range items {
		if slices.Contains(single, it.Type) {
			if !globals {
				continue
			}
			it.Slug = ""
		}
		out = append(out, it)
	}
	return out, err
}

func (h *Handlers) documentTree(w http.ResponseWriter, r *http.Request) {
	if h.editorial == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("the editor is not available with this store"))
		return
	}
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f, limit, err := treeFilter(q)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	out, err := h.pageTree(r.Context(), tid, f, q.Get("globals") == "true")
	if err != nil {
		h.writeErr(w, err)
		return
	}
	answer := map[string]any{}
	if limit > 0 {
		answer["total"] = len(out)
		out = out[:min(limit, len(out))]
	}
	if f.Body {
		if err := h.flagBroken(r.Context(), tid, out); err != nil {
			h.writeErr(w, err)
			return
		}
	}
	answer["documents"] = out
	writeJSON(w, http.StatusOK, answer)
}

func (h *Handlers) getDraft(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	d, err := h.editorial.Draft(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.writeEditorDocument(w, r, tid, d)
}

type draftBody struct {
	Title *string `json:"title"`
	// Slug is the whole address, or only its last part next to folderId.
	Slug        *string          `json:"slug"`
	FolderID    folderChoice     `json:"folderId"`
	Body        *json.RawMessage `json:"body"`
	BaseVersion *int             `json:"baseVersion"`
	// rename says that only the title is new (renameDocument).
	rename bool
}

// saveDraft stores the editor's draft (US-R130). Empty required fields and
// broken component rules do not stop a draft (C9, US-R244): they block
// publishing only. A value of the wrong shape does (422).
func (h *Handlers) saveDraft(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in draftBody
	if !decodeJSON(w, r, &in) {
		return
	}
	h.storeDraft(w, r, tid, id, in)
}

// storeDraft checks a draft and stores it, and answers with the document.
func (h *Handlers) storeDraft(w http.ResponseWriter, r *http.Request, tid, id uuid.UUID, in draftBody) {
	var cur content.EditorDocument
	if in.Body != nil || in.Slug != nil || in.FolderID.to != nil {
		var err error
		if cur, err = h.editorial.Draft(r.Context(), tid, id); err != nil {
			h.writeEditorErr(w, err)
			return
		}
	}
	if dt, _ := schema.FromContext(r.Context()).DocType(cur.Type); dt.Singleton && (in.FolderID.to != nil || (in.Slug != nil && *in.Slug != cur.Slug)) {
		writeNotInFolder(w)
		return
	}
	if in.Slug != nil && h.slugRefused(w, r, tid, *in.Slug, cur.Slug) {
		return
	}
	if in.Body != nil {
		if err := schema.ValidateDocument(schema.FromContext(r.Context()), cur.Type, *in.Body); err != nil {
			writeInvalidValue(w, err)
			return
		}
		clean, ok := h.normalizeBody(w, r, cur.Type, *in.Body)
		if !ok {
			return
		}
		if h.altRefused(w, r, tid, cur.Type, cur.Body, clean) {
			return
		}
		in.Body = &clean
	}
	d, err := h.editorial.SaveDraft(r.Context(), tid, id, content.DraftInput{
		Title: in.Title, Slug: in.Slug, Folder: in.FolderID.to, Body: in.Body, BaseVersion: in.BaseVersion, Rename: in.rename,
	})
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.writeEditorDocument(w, r, tid, d)
}

var positions = regexp.MustCompile(`\[\d+\]`)

// placeOf is the field and the file of a problem, without positions: a file
// further down the same list or text, because something was put before it, was
// there already.
func placeOf(p schema.Problem) [2]string {
	return [2]string{positions.ReplaceAllString(p.Field, ""), p.Asset}
}

// altRefused answers 422 alt_required when a save puts an image without alt
// text in a field that requires it, by its own setting or the project's rule
// (US-R229). An image the document already had, shown or hidden by a condition,
// is no reason to refuse: it was there before the rule was.
func (h *Handlers) altRefused(w http.ResponseWriter, r *http.Request, tenant uuid.UUID, docType string, before, after json.RawMessage) bool {
	next, err := h.problems(r.Context(), tenant, docType, after)
	if err != nil {
		h.writeErr(w, err)
		return true
	}
	missing := altProblems(next)
	if len(missing) == 0 {
		return false
	}
	prev, err := h.check(r.Context(), tenant, docType, before, schema.RuleOptions{IncludeHidden: true})
	if err != nil {
		h.writeErr(w, err)
		return true
	}
	had := map[[2]string]bool{}
	for _, p := range altProblems(prev) {
		had[placeOf(p)] = true
	}
	missing = slices.DeleteFunc(missing, func(p schema.Problem) bool { return had[placeOf(p)] })
	if len(missing) == 0 {
		return false
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"code": "alt_required", "error": "the image needs alt text before it can be used here", "problems": missing,
	})
	return true
}

func altProblems(problems []schema.Problem) []schema.Problem {
	var out []schema.Problem
	for _, p := range problems {
		if p.Rule == "alt" {
			out = append(out, p)
		}
	}
	return out
}

// ruleBroken is the 422 a publish or schedule answers while the draft breaks
// a rule of its component (US-R132, US-R209). The draft is kept.
func ruleBroken(problems []schema.Problem) map[string]any {
	return map[string]any{
		"code":     "rule_broken",
		"error":    problemsMessage(len(schema.Blocking(problems))),
		"problems": problems,
	}
}

func problemsMessage(n int) string {
	return fmt.Sprintf("%d problem(s) need fixing before publishing", n)
}

// publishDraft makes the draft live (US-R131), unless it breaks a rule of
// its component (US-R132, US-R209) or nothing changed ("Already published").
func (h *Handlers) publishDraft(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in baseVersionBody
	if !decodeOptional(w, r, &in) {
		return
	}
	cur, err := h.editorial.Draft(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.publishChecked(w, r, tid, cur, in.BaseVersion)
}

// publishChecked publishes cur and answers the request; it reports whether the
// document went live now. The version whose rules were checked is the one that
// goes live: the store compares it under the document's lock. A change to the
// component in between writes no new version, so it is not seen here. A save in between is a 409
// when the caller named a version; otherwise the newer draft is checked and
// published instead.
func (h *Handlers) publishChecked(w http.ResponseWriter, r *http.Request, tid uuid.UUID, cur content.EditorDocument, baseVersion *int) bool {
	for attempt := 1; ; attempt++ {
		problems, err := h.problems(r.Context(), tid, cur.Type, cur.Body)
		if err != nil {
			h.writeErr(w, err)
			return false
		}
		if schema.Blocks(problems) {
			writeJSON(w, http.StatusUnprocessableEntity, ruleBroken(problems))
			return false
		}
		if baseVersion != nil && *baseVersion > cur.Version {
			// Not the version that was checked, so it is not published either.
			h.writeEditorErr(w, &content.VersionConflictError{Version: cur.Version, UpdatedAt: cur.UpdatedAt})
			return false
		}
		base := cur.Version
		if baseVersion != nil {
			base = *baseVersion
		}
		d, err := h.editorial.PublishDraft(r.Context(), tid, cur.ID, &base, content.ActionPublished)
		if errors.Is(err, content.ErrVersionConflict) && baseVersion == nil && attempt < updateAttempts {
			if cur, err = h.editorial.Draft(r.Context(), tid, cur.ID); err == nil {
				continue
			}
		}
		if errors.Is(err, content.ErrAlreadyPublished) {
			h.writePublished(w, r, tid, cur, true)
			return false
		}
		if err != nil {
			h.writeEditorErr(w, err)
			return false
		}
		observability.DocumentsPublished(r.Context(), "editor", 1)
		if reg := schema.FromContext(r.Context()); h.components != nil && reg.DeliveredName(cur.Type) != cur.Type {
			// The site finds it by its new name now; the cached model still says the old one.
			h.components.Touched(tid)
		}
		h.writePublished(w, r, tid, d, false)
		return true
	}
}

func (h *Handlers) writePublished(w http.ResponseWriter, r *http.Request, tid uuid.UUID, d content.EditorDocument, already bool) {
	v, err := h.editorView(r, tid, d)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": v, "alreadyPublished": already})
}

func (h *Handlers) unpublishDraft(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in baseVersionBody
	if !decodeOptional(w, r, &in) {
		return
	}
	d, err := h.editorial.UnpublishDraft(r.Context(), tid, id, in.BaseVersion)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.writeEditorDocument(w, r, tid, d)
}

func (h *Handlers) discardDraft(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in baseVersionBody
	if !decodeOptional(w, r, &in) {
		return
	}
	d, err := h.editorial.Discard(r.Context(), tid, id, in.BaseVersion)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.writeEditorDocument(w, r, tid, d)
}

func (h *Handlers) documentHistory(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	p, ok := historyPage(w, r)
	if !ok {
		return
	}
	entries, err := h.editorial.History(r.Context(), tid, id, p)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": entries})
}

// historyPage reads ?before and ?limit, answering 400 when either is not a
// whole number.
func historyPage(w http.ResponseWriter, r *http.Request) (content.HistoryPage, bool) {
	var p content.HistoryPage
	for name, dst := range map[string]*int{"before": &p.Before, "limit": &p.Limit} {
		if v := r.URL.Query().Get(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				writeJSON(w, http.StatusBadRequest, errBody("invalid "+name))
				return p, false
			}
			*dst = n
		}
	}
	return p, true
}

// documentVersion is one History entry with its content (US-R168). The answer
// for a version that does not exist and for one of another project is the same.
func (h *Handlers) documentVersion(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	version, ok := versionNumber(w, r)
	if !ok {
		return
	}
	v, err := h.editorial.VersionBody(r.Context(), tid, id, version)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// versionNumber is the {version} of the path, answering 400 when it is not a
// whole number.
func versionNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid version"))
		return 0, false
	}
	return version, true
}

func (h *Handlers) restoreVersion(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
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
	d, err := h.editorial.RestoreVersion(ctx, tid, id, version, in.BaseVersion)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.writeEditorDocument(w, r, tid, d)
}

// documentJSON is the document as the delivery API returns it (US-R138):
// state=draft (default) or published, in ?locale.
func (h *Handlers) documentJSON(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	languages, err := h.projectLanguages(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	var doc content.Document
	switch r.URL.Query().Get("state") {
	case "", "draft":
		d, err := h.editorial.Draft(r.Context(), tid, id)
		if err != nil {
			h.writeEditorErr(w, err)
			return
		}
		doc = content.Document{
			ID: d.ID, TenantID: tid, Dataset: content.DefaultDataset, Type: d.Type, Slug: d.Slug, Title: d.Title,
			Body: d.Body, Tags: d.Tags, Status: d.Status, Version: d.Version, PublishedAt: d.PublishedAt,
			CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		}
	case "published":
		d, err := h.store.Get(r.Context(), tid, id)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		if d.Status != content.StatusPublished || d.IsDeleted() {
			writeJSON(w, http.StatusNotFound, map[string]any{"code": "not_published", "error": "Not published yet"})
			return
		}
		doc = d
	default:
		writeJSON(w, http.StatusBadRequest, errBody("state must be draft or published"))
		return
	}
	env := delivery.BuildEnvelope(r.Context(), tid, doc, schema.FromContext(r.Context()), delivery.In(r.URL.Query().Get("locale"), languages), delivery.NewResolver(h.store, h.assets))
	if err := env.Err(); err != nil {
		h.writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, env)
}

func (h *Handlers) getSchedule(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	sc, err := h.editorial.GetSchedule(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sc)
}

// setSchedule schedules a publish (US-R133). The draft must be publishable
// now; the runner checks it again when the time comes (C44).
func (h *Handlers) setSchedule(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		PublishAt time.Time `json:"publishAt"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	cur, err := h.editorial.Draft(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	if problems, err := h.problems(r.Context(), tid, cur.Type, cur.Body); err == nil && schema.Blocks(problems) {
		writeJSON(w, http.StatusUnprocessableEntity, ruleBroken(problems))
		return
	}
	sc, err := h.editorial.SetSchedule(r.Context(), tid, id, in.PublishAt)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sc)
}

func (h *Handlers) cancelSchedule(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	if err := h.editorial.CancelSchedule(r.Context(), tid, id); err != nil {
		h.writeEditorErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ScheduleCheck is the check the schedule runner makes before a scheduled
// publish: the same component rules a publish by hand keeps (US-R139). It
// loads the project's content model itself, as there is no request.
func ScheduleCheck(d Deps) content.ScheduleCheck {
	h := &Handlers{store: d.Store, media: d.Media, lists: d.Lists, settings: d.Settings, defaultLocale: d.DefaultLocale}
	if h.defaultLocale == "" {
		h.defaultLocale = delivery.DefaultLocale
	}
	return func(ctx context.Context, tenant uuid.UUID, doc content.EditorDocument) error {
		reg, err := d.Schemas.Registry(ctx, tenant)
		if err != nil {
			return fmt.Errorf("load the content model: %w", err)
		}
		// The runner's store has no model to read an older body with.
		read, err := reg.ReadRichText(doc.Type, doc.Body)
		if err != nil {
			return err
		}
		problems, err := h.problems(schema.WithRegistry(ctx, reg), tenant, doc.Type, read.Body)
		if err != nil {
			return err
		}
		if n := len(schema.Blocking(problems)); n > 0 {
			return errors.New(problemsMessage(n))
		}
		return nil
	}
}

// ServerContext is the context the server changes documents with when no request
// asked for it: it reads a document's languages for the webhook event, and its
// title for Activity, the same way a request does.
func ServerContext(ctx context.Context, src schema.Source, defaultLocale string) context.Context {
	return content.WithChange(ctx, changeUnder(func(project uuid.UUID) *schema.Registry {
		reg, err := src.Registry(ctx, project)
		if err != nil {
			return nil
		}
		return reg
	}, cmp.Or(defaultLocale, delivery.DefaultLocale)))
}

// titleField is the content field that names documents of a type, and the
// language a translated one is read in (US-R240).
func (h *Handlers) titleField(r *http.Request, tid uuid.UUID, docType string) (f schema.Field, locale string, marked bool, err error) {
	dt, _ := schema.FromContext(r.Context()).DocType(docType)
	if f, marked = schema.MarkedTitle(dt.Fields); marked {
		locale, err = h.mainLocale(r.Context(), tid)
	}
	return f, locale, marked, err
}

// decodeTitle reads a request that names a document. The title is one line.
func decodeTitle(w http.ResponseWriter, r *http.Request, dst any, title *string) bool {
	if !decodeOptional(w, r, dst) {
		return false
	}
	*title = strings.Join(strings.Fields(*title), " ")
	return true
}

// renameDocument changes a document's title and not its slug (US-R126). Where
// a content field is the title, it is that field. It is a draft like any other
// change: a published document shows its old title until it is published.
func (h *Handlers) renameDocument(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Title       string `json:"title"`
		BaseVersion *int   `json:"baseVersion"`
	}
	if !decodeTitle(w, r, &in, &in.Title) {
		return
	}
	if in.Title == "" {
		writeJSON(w, http.StatusBadRequest, errBody("a document needs a title"))
		return
	}
	cur, err := h.editorial.Draft(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	// The other fields are the ones just read, so nobody's save is undone.
	draft := draftBody{Title: &in.Title, BaseVersion: &cur.Version, rename: true}
	if in.BaseVersion != nil {
		draft.BaseVersion = in.BaseVersion
	}
	f, locale, marked, err := h.titleField(r, tid, cur.Type)
	if err == nil && marked {
		var body json.RawMessage
		if body, ok, err = schema.SetTitle(f, cur.Body, in.Title, locale); err == nil && !ok {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": "title_field", "error": "the title is the field " + f.Name + "; change it there", "field": f.Name,
			})
			return
		}
		draft.Title, draft.Body = nil, &body
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	h.storeDraft(w, r, tid, id, draft)
}

// duplicateDocument copies a document's draft as a new draft with a free slug
// and the same tags (US-R126). The title is the one asked for, else
// "<title> copy".
func (h *Handlers) duplicateDocument(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.editorTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Title string `json:"title"`
	}
	if !decodeTitle(w, r, &in, &in.Title) {
		return
	}
	src, err := h.editorial.Draft(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	if dt, ok := schema.FromContext(r.Context()).DocType(src.Type); ok && dt.Singleton {
		writeJSON(w, http.StatusConflict, errBody("a singleton type has one document"))
		return
	}
	f, locale, marked, err := h.titleField(r, tid, src.Type)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if in.Title == "" {
		in.Title = src.Title
		if shown := titleOf(f, src.Body, locale); shown != "" {
			in.Title = shown
		}
		in.Title += " copy"
	}
	body := src.Body
	if marked {
		// A title field without free text keeps its value in the copy.
		if body, _, err = schema.SetTitle(f, src.Body, in.Title, locale); err != nil {
			h.writeErr(w, err)
			return
		}
	}
	// The slug is the whole address, so the copy is in the same folder.
	d, err := h.createUnique(r, tid, content.CreateInput{Type: src.Type, Title: in.Title, Body: body, Tags: src.Tags, Copy: true}, src.Slug+"-copy")
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// titleOf is what the title field f says in body, "" when it is empty.
func titleOf(f schema.Field, body json.RawMessage, locale string) string {
	fields := map[string]json.RawMessage{}
	_ = json.Unmarshal(body, &fields)
	return schema.TitleText(f, fields[f.Name], locale)
}

// createUnique creates in with base as its slug, or base-2, base-3 ... when
// that is taken (US-R111). With a folder in in, base is only the last part.
func (h *Handlers) createUnique(r *http.Request, tid uuid.UUID, in content.CreateInput, base string) (content.Document, error) {
	if base == "" {
		base = "untitled"
	}
	if in.FolderID != nil {
		path, err := h.folderPath(r.Context(), tid, *in.FolderID)
		if err != nil {
			return content.Document{}, err
		}
		base, in.FolderID = path+"/"+base, nil
	}
	for _, in.Slug = range content.SlugCandidates(base) {
		d, err := h.store.Create(r.Context(), tid, in)
		if !errors.Is(err, content.ErrSlugConflict) {
			return d, err
		}
	}
	return content.Document{}, content.ErrSlugConflict
}
