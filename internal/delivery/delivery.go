// Package delivery is the tenant-scoped, read-only content delivery API that a
// tenant's site calls server-side to render its content.
//
// The caller authenticates (auth.ServiceMiddleware) with one of the project's
// delivery keys, which names the project itself. RLS enforces isolation in the
// database regardless.
//
// It serves published documents. A draft is served to a preview key that asks
// for one (drafts.go) and for a signed preview token.
package delivery

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"

	"github.com/30blackbirds/resotone/internal/observability"
)

// maxList is the largest catalog page, and the page a request gets when it
// names no ?limit: the one page every catalog response was before pagination,
// so a consumer that never sends a limit sees no change.
const maxList = 200

// DefaultLocale is the locale used when a request omits ?locale and as the i18n
// fallback, unless RESONANS_DEFAULT_LOCALE sets another. Exported for the
// configuration default.
const DefaultLocale = "da"

// Deps are the collaborators the delivery API needs.
type Deps struct {
	Store content.Store
	// Schemas yields each project's content model (its components).
	Schemas schema.Source
	Assets  AssetResolver // may be nil (asset ids then pass through unresolved)
	// Keys verifies the projects' delivery keys; nil accepts none.
	Keys auth.DeliveryKeyVerifier
	// WrongKeys limits wrong keys per source address (auth.ServiceOptions).
	WrongKeys func(*http.Request) time.Duration
	// TrustHeaderWithoutToken takes the tenant from X-Scope-OrgID when there is
	// no key. Dev/test only: app.Run sets it from config.DeliveryDevAuth().
	TrustHeaderWithoutToken bool
	PreviewSecret           string // verifies preview tokens; empty disables preview
	DefaultLocale           string // "" means DefaultLocale
	// Languages are a project's languages. nil: every project has DefaultLocale
	// alone.
	Languages func(ctx context.Context, project uuid.UUID) (settings.Languages, error)
	// Projects answers whether a project was deleted; a deleted project's
	// content is 404 everywhere. nil serves every project (no database).
	Projects ProjectGate
	// Used is told of each call that was answered (US-R347), and of the bytes
	// sent for it. nil: nobody counts.
	Used   func(project uuid.UUID, sent int64)
	Logger *slog.Logger
}

// ProjectGate reports whether a project was deleted, or is still being copied
// from another one. A project without a record is not closed.
type ProjectGate interface {
	Closed(ctx context.Context, project uuid.UUID) (bool, error)
}

// gate answers 404 for a request about a closed project, before any handler.
// A preview link names its project itself, so previewDraft asks serves again.
func (h *Handlers) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if actor, ok := auth.ActorFromContext(r.Context()); ok {
			if project, err := uuid.Parse(actor.Tenant); err == nil && !h.serves(w, r, project) {
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// serves reports whether the project's content is delivered. When it is not,
// or that cannot be looked up, the refusal has been written.
func (h *Handlers) serves(w http.ResponseWriter, r *http.Request, project uuid.UUID) bool {
	if h.projects == nil {
		return true
	}
	closed, err := h.projects.Closed(r.Context(), project)
	if err != nil {
		if h.log != nil {
			h.log.Error("delivery_project_lookup_failed", "err", err)
		}
		writeJSON(w, http.StatusServiceUnavailable, errBody("project lookup unavailable"))
		return false
	}
	if closed {
		writeJSON(w, http.StatusNotFound, errBody("not found"))
	}
	return !closed
}

// Handlers holds the wired dependencies.
type Handlers struct {
	store         content.Store
	schemas       schema.Source
	assets        AssetResolver
	projects      ProjectGate
	previewSecret []byte
	languages     func(ctx context.Context, project uuid.UUID) (settings.Languages, error)
	used          func(project uuid.UUID, sent int64)
	log           *slog.Logger
}

// NewRouter builds the delivery handler: published-only read routes wrapped in
// the service-auth middleware (which resolves the tenant onto the context).
func NewRouter(d Deps) http.Handler {
	h := &Handlers{store: d.Store, schemas: d.Schemas, assets: d.Assets, projects: d.Projects, previewSecret: []byte(d.PreviewSecret), languages: d.Languages, used: d.Used, log: d.Logger}
	if h.languages == nil {
		only := settings.Only(cmp.Or(d.DefaultLocale, DefaultLocale))
		h.languages = func(context.Context, uuid.UUID) (settings.Languages, error) { return only, nil }
	}

	mux := http.NewServeMux()
	// Published block-schema + per-doc-type allowlists (consumer validation /
	// graceful-unknown / forward-compat). More specific than /{type}, so wins.
	mux.HandleFunc("GET /delivery/v1/schema", h.deliverySchema)
	// Draft preview by preview-token (editor preview-mode). More specific than
	// /{type}/{slug}, so wins.
	mux.HandleFunc("GET /delivery/v1/preview/{type}/{slug...}", h.previewDraft)
	// Catalog: published documents of a type (e.g. /delivery/v1/course).
	mux.HandleFunc("GET /delivery/v1/{type}", h.listPublished)
	// A single published document by type + slug (e.g. a lesson/page). A slug is
	// a whole address, so it may hold slashes: a page in a folder.
	mux.HandleFunc("GET /delivery/v1/{type}/{slug...}", h.getPublished)
	// The same document by type + id, for a consumer that holds a reference
	// ({type, id}) and not a slug. by-id comes first, not after {type}, where it
	// would be a part of a slug.
	mux.HandleFunc("GET /delivery/v1/by-id/{type}/{id}", h.getPublishedByID)
	// The one published document of a singleton type, without an id or slug.
	// "singleton" is a reserved doc-type name (schema.Load), so this literal
	// segment cannot hide a real type's documents.
	mux.HandleFunc("GET /delivery/v1/singleton/{type}", h.getSingleton)

	authenticate := auth.ServiceMiddleware(auth.ServiceOptions{
		Keys: d.Keys, WrongKeys: d.WrongKeys, TrustHeaderWithoutToken: d.TrustHeaderWithoutToken, Logger: d.Logger,
	})
	return counted(uncached(authenticate(h.gate(h.withRegistry(h.measured(observability.Routes(mux)))))))
}

// uncached keeps every answer, refusals included, out of caches, and says which
// request headers it depends on: the credential and the project. Only
// writeRevalidated lifts the first, for published content.
func uncached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Authorization, "+auth.ScopeOrgHeader)
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// counted counts every request to the delivery API, answered or refused.
func counted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observability.DeliveryRequest(r.Context())
		next.ServeHTTP(w, r)
	})
}

// measured tells h.used of the calls that count as use of the project: those
// that were answered with content, or with 304. What is refused or fails does
// not count, and neither does a preview, which only a preview key is given.
func (h *Handlers) measured(next http.Handler) http.Handler {
	if h.used == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, sent := observability.Sent(next, w, r)
		if (status/100 != 2 && status != http.StatusNotModified) || mayPreview(r) {
			return
		}
		if actor, ok := auth.ActorFromContext(r.Context()); ok {
			if project, err := uuid.Parse(actor.Tenant); err == nil {
				h.used(project, sent)
			}
		}
	})
}

// deliveredFields are fields as a site sees them: a choice is its value, and
// what editors call it stays in Studio (US-R231).
func deliveredFields(fields []schema.Field) []schema.Field {
	out := slices.Clone(fields)
	for i := range out {
		out[i].OptionNames, out[i].Of = nil, deliveredFields(out[i].Of)
	}
	return out
}

// deliverySchema is the project's content model for a developer or coding
// agent (US-R368): every component with its kind and fields, field types and
// the settings that matter for rendering, and a version that changes with
// any saved change. The model is the key's project's only; a project with no
// components answers an empty list. The project's languages are told beside the
// model and do not move its version. "docTypes" and "blocks" are the shape
// this route had before components moved to the database, kept for clients
// that read it.
func (h *Handlers) deliverySchema(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	languages, err := h.languages(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	reg := schema.FromContext(r.Context())
	model := reg.Model()
	type deliveredComponent struct {
		Name   string         `json:"name"`
		Kind   schema.Kind    `json:"kind"`
		Fields []schema.Field `json:"fields"`
	}
	comps := make([]deliveredComponent, 0, len(model))
	for _, c := range model {
		fields := deliveredFields(c.Fields)
		if fields == nil {
			fields = []schema.Field{}
		}
		comps = append(comps, deliveredComponent{Name: reg.DeliveredName(c.Name), Kind: c.Kind, Fields: fields})
	}
	raw, err := json.Marshal(comps)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	sum := sha256.Sum256(raw)
	docTypes := map[string]any{}
	for _, dt := range reg.DocTypes() {
		var allowed []string
		for _, f := range dt.Fields {
			if f.Type == schema.TypeBlocks {
				allowed = f.Allow
			}
		}
		entry := map[string]any{"allowedBlocks": allowed}
		if dt.Type == "quiz" {
			entry["serverSideOnly"] = true
			entry["note"] = "contains answer key (correctOptionIds, explanation) — redact server-side before the browser"
		}
		docTypes[reg.DeliveredName(dt.Type)] = entry
	}
	blocks := map[string]any{}
	for _, b := range reg.Blocks() {
		blocks[b.Name] = map[string]any{"fields": deliveredFields(b.Fields)}
	}
	h.writeRevalidated(w, r, map[string]any{
		"version":       base64.RawURLEncoding.EncodeToString(sum[:12]),
		"defaultLocale": languages.Default(),
		"languages":     languages.All,
		"components":    comps,
		"docTypes":      docTypes,
		"blocks":        blocks,
	})
}

// tenant resolves the authoritative tenant from the service-auth'd actor.
func (h *Handlers) tenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok || !actor.HasTenant() {
		writeJSON(w, http.StatusForbidden, errBody("no tenant scope"))
		return uuid.Nil, false
	}
	tid, err := uuid.Parse(actor.Tenant)
	if err != nil {
		writeJSON(w, http.StatusForbidden, errBody("invalid tenant scope"))
		return uuid.Nil, false
	}
	return tid, true
}

func (h *Handlers) listPublished(w http.ResponseWriter, r *http.Request) {
	tid, draft, ok := h.asked(w, r)
	if !ok {
		return
	}
	if draft {
		writeJSON(w, http.StatusBadRequest, errBody("a list holds published documents; read a draft on its own, by slug or id"))
		return
	}
	limit, after, msg := pageParams(r)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, errBody(msg))
		return
	}
	// Editorial order: most recently published first, so a re-published draft
	// rises to the top (publishedAt = what the reader sees). The store sorts and
	// pages, so a page is a slice of that order and not of the stored one. One
	// document more than the page tells whether another page follows.
	typ := schema.FromContext(r.Context()).AskedType(r.PathValue("type"), false)
	lq, msg := h.listParams(r, typ)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, errBody(msg))
		return
	}
	q := r.URL.Query()
	var (
		sel  *projection
		tree *expandTree
	)
	if q.Has("expand") {
		// A list item without ?fields is a summary, which holds no references
		// to expand; asking for both is how a list carries expanded documents.
		if !q.Has("fields") {
			writeJSON(w, http.StatusBadRequest, errBody("expand on a list needs fields: a summary item has no references to expand"))
			return
		}
		if tree, msg = parseExpand(schema.FromContext(r.Context()), typ, q.Get("expand")); msg != "" {
			writeJSON(w, http.StatusBadRequest, errBody(msg))
			return
		}
	}
	if q.Has("fields") {
		if sel, msg = parseFields(schema.FromContext(r.Context()), typ, q.Get("fields"), tree); msg != "" {
			writeJSON(w, http.StatusBadRequest, errBody(msg))
			return
		}
	}
	lang, err := h.language(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	f := content.ListFilter{
		Type:   typ,
		Status: content.StatusPublished,
		Order:  content.OrderPublished,
		After:  after,
		Limit:  limit + 1,
		Where:  lq.where,
		Sort:   lq.sort,
		Offset: lq.offset,
		Tags:   lq.tags,
		Locale: lang.query(),
	}
	docs, err := h.store.List(r.Context(), tid, f)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	more := len(docs) > limit
	if more {
		docs = docs[:limit]
	}
	resp := map[string]any{}
	switch {
	case more && lq.positional():
		// A sorted or offset list is paged by position: the next page starts
		// where this one ends.
		resp["nextOffset"] = lq.offset + limit
	case more:
		resp["nextCursor"] = encodeCursor(docs[len(docs)-1])
	}
	if lq.total {
		n, err := h.store.Count(r.Context(), tid, f)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		resp["total"] = n
	}
	// `truncated` predates nextCursor and says the same thing: another page
	// follows. It stays for consumers that read it.
	resp["truncated"] = more
	if q.Has("fields") {
		// With ?fields an item is the document's envelope cut to those fields,
		// so a list can carry bodies; without it, the summary it always was.
		items := make([]Envelope, 0, len(docs))
		x := h.newExpander(r.Context(), tid, lang)
		for _, env := range x.envelopes(docs, sel) {
			if env.err != nil {
				h.writeErr(w, env.err)
				return
			}
			if tree != nil {
				x.expandEnvelope(env, tree, sel)
			}
			items = append(items, env)
		}
		if h.expandFailed(w, x) {
			return
		}
		resp["items"] = items
	} else {
		items := make([]map[string]any, 0, len(docs))
		for i, env := range h.newExpander(r.Context(), tid, lang).envelopes(docs, summaryFields) {
			if env.err != nil {
				h.writeErr(w, env.err)
				return
			}
			items = append(items, summarize(docs[i], env))
		}
		resp["items"] = items
	}
	key := []string{lang.Want, lang.Of.Default(), q.Get("limit"), q.Get("cursor")}
	if q.Has("filter") || q.Has("sort") || q.Has("offset") || q.Has("total") || q.Has("fields") || q.Has("expand") {
		// Only a request that uses the newer parameters carries them in its
		// ETag, so a consumer that does not keeps the tag it always had.
		key = append(key, q.Get("filter"), q.Get("sort"), q.Get("offset"), q.Get("total"), q.Get("fields"), q.Get("expand"))
	}
	if len(lq.tags) > 0 {
		key = append(key, "tag="+strings.Join(lq.tags, ","))
	}
	h.writeRevalidated(w, r, resp, key...)
}

// writeRevalidated answers with v, or 304 when the request already holds its
// ETag. The ETag is a hash of the exact bytes sent and of the request values
// they were built for. A hash of the stored rows could not see what the body
// takes from elsewhere: an asset binned or restored changes the body while the
// document row stays the same, and a cache would be told 304 for the old body.
// The price is that a 304 builds the whole body before it answers.
func (h *Handlers) writeRevalidated(w http.ResponseWriter, r *http.Request, v any, request ...string) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		h.writeErr(w, err)
		return
	}
	if !mayPreview(r) { // an answer to a preview key is never stored
		etag := bodyETag(buf.Bytes(), request...)
		setRevalidate(w, etag)
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// bodyETag is a weak ETag over body and the request values it was built for.
// The request values keep two representations apart even when their bytes are
// equal, for example two locales of a document with no translated field.
func bodyETag(body []byte, request ...string) string {
	key := make([]byte, 0, len(body)+64)
	for _, v := range request {
		key = append(key, v...)
		key = append(key, 0)
	}
	sum := sha256.Sum256(append(key, body...))
	return `W/"` + base64.RawURLEncoding.EncodeToString(sum[:18]) + `"`
}

// setRevalidate marks a delivery response cacheable only with revalidation: a
// cache keeps it, and asks again with etag every time.
func setRevalidate(w http.ResponseWriter, etag string) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=0, must-revalidate")
}

// etagMatches is If-None-Match's weak comparison (RFC 9110 §13.1.2): any
// listed tag, or *, matches when it equals etag with any W/ prefix ignored.
func etagMatches(header, etag string) bool {
	want := strings.TrimPrefix(etag, "W/")
	for _, tag := range strings.Split(header, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == want {
			return true
		}
	}
	return false
}

// pageParams reads ?limit and ?cursor. A bad value is a message for a 400, not
// a silent default: a consumer whose cursor is ignored would read page one again
// and again.
func pageParams(r *http.Request) (limit int, after *content.ListCursor, msg string) {
	q := r.URL.Query()
	limit = maxList
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxList {
			return 0, nil, fmt.Sprintf("limit must be a whole number from 1 to %d", maxList)
		}
		limit = n
	}
	if v := q.Get("cursor"); v != "" {
		c, ok := decodeCursor(v)
		if !ok {
			return 0, nil, "cursor is not one this API returned"
		}
		after = &c
	}
	return limit, after, ""
}

// encodeCursor is the opaque position after d in the catalog order: its publish
// time and id. Consumers pass it back unchanged; its form is not part of the API.
func encodeCursor(d content.Document) string {
	at := ""
	if k := d.SortKey(content.OrderPublished); !k.IsZero() {
		at = k.UTC().Format(time.RFC3339Nano)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(at + "|" + d.ID.String()))
}

func decodeCursor(s string) (content.ListCursor, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return content.ListCursor{}, false
	}
	at, id, found := strings.Cut(string(raw), "|")
	if !found {
		return content.ListCursor{}, false
	}
	c := content.ListCursor{}
	if c.ID, err = uuid.Parse(id); err != nil {
		return content.ListCursor{}, false
	}
	if at != "" {
		if c.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return content.ListCursor{}, false
		}
	}
	return c, true
}

// asked is the project a request is for, and whether it wants the draft; false
// when it was refused, and answered.
func (h *Handlers) asked(w http.ResponseWriter, r *http.Request) (tid uuid.UUID, draft, ok bool) {
	if tid, ok = h.tenant(w, r); ok {
		draft, ok = wantsDraft(w, r)
	}
	return tid, draft, ok
}

// askedSlug is the slug of the address in the form it is stored in: a letter
// such as å can be written as one character or as two.
func askedSlug(r *http.Request) string { return norm.NFC.String(r.PathValue("slug")) }

func (h *Handlers) getPublished(w http.ResponseWriter, r *http.Request) {
	tid, draft, ok := h.asked(w, r)
	if !ok {
		return
	}
	name, slug := r.PathValue("type"), askedSlug(r)
	typ := schema.FromContext(r.Context()).AskedType(name, draft)
	if typ != name && slug == schema.SingletonSlug(name) {
		slug = schema.SingletonSlug(typ) // a renamed global component's slug follows its name
	}
	d, err := h.bySlug(r.Context(), tid, typ, slug, draft)
	if errors.Is(err, content.ErrNotFound) {
		var to string
		if to, err = h.store.MovedTo(r.Context(), tid, typ, slug); err == nil {
			h.redirect(w, r, to)
			return
		}
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	h.writeDocument(w, r, tid, d, draft)
}

// getSingleton serves a singleton type's one published document. 404 when the
// type is not a singleton or its document is not published.
func (h *Handlers) getSingleton(w http.ResponseWriter, r *http.Request) {
	tid, draft, ok := h.asked(w, r)
	if !ok {
		return
	}
	reg := schema.FromContext(r.Context())
	dt, known := reg.DocType(reg.AskedType(r.PathValue("type"), draft))
	if !known || !dt.Singleton {
		writeJSON(w, http.StatusNotFound, errBody("not found"))
		return
	}
	d, err := h.bySlug(r.Context(), tid, dt.Type, dt.Slug, draft)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	h.writeDocument(w, r, tid, d, draft)
}

// bySlug is the published document, or its draft for a caller who may and does
// ask for it (wantsDraft).
func (h *Handlers) bySlug(ctx context.Context, tid uuid.UUID, typ, slug string, draft bool) (content.Document, error) {
	if draft {
		return h.draftBySlug(ctx, tid, typ, slug)
	}
	return h.store.GetPublished(ctx, tid, typ, slug)
}

// redirect sends a request for an address a document had before to the one it
// has now. It is never permanent: the document can move back, and another can
// take the address. The body says the new address too, for a client that does
// not follow redirects.
func (h *Handlers) redirect(w http.ResponseWriter, r *http.Request, slug string) {
	// Relative to the request, so it is right behind a proxy that serves the API
	// below a path of its own. The slug is the last thing in the path, and the
	// slashes that are written in it (not %2F) are levels to climb.
	asked := strings.SplitN(r.URL.EscapedPath(), "/", 5) // "", delivery, v1, type, slug
	to := strings.Repeat("../", strings.Count(asked[len(asked)-1], "/")) + slug
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	if !mayPreview(r) {
		setRevalidate(w, bodyETag([]byte(to)))
	}
	w.Header().Set("Location", to)
	writeJSON(w, http.StatusTemporaryRedirect, map[string]any{"code": "moved", "type": r.PathValue("type"), "slug": slug})
}

func (h *Handlers) getPublishedByID(w http.ResponseWriter, r *http.Request) {
	tid, draft, ok := h.asked(w, r)
	if !ok {
		return
	}
	read := h.publishedByID
	if draft {
		read = h.draftByID
	}
	d, err := read(r.Context(), tid, r.PathValue("id"))
	if err == nil && d.Type != schema.FromContext(r.Context()).AskedType(r.PathValue("type"), draft) {
		// The id names a document of another type: not this route's document.
		err = content.ErrNotFound
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	h.writeDocument(w, r, tid, d, draft)
}

// writeDocument answers with one document, or 304 when the request
// already holds its ETag. Both single-document routes end here, so a document
// has one ETag and one body whichever key fetched it.
func (h *Handlers) writeDocument(w http.ResponseWriter, r *http.Request, tid uuid.UUID, d content.Document, draft bool) {
	lang, err := h.language(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	q := r.URL.Query()
	key := []string{lang.Want, lang.Of.Default()}
	// ?expand=modules on a course is the older course tree (module and lesson
	// metadata in one call). It keeps that meaning; any other expand names
	// reference fields to resolve.
	courseTree := d.Type == "course" && strings.Contains(q.Get("expand"), "modules")
	var (
		sel  *projection
		tree *expandTree
		msg  string
	)
	if q.Has("expand") && !courseTree {
		if tree, msg = parseExpand(schema.FromContext(r.Context()), d.Type, q.Get("expand")); msg != "" {
			writeJSON(w, http.StatusBadRequest, errBody(msg))
			return
		}
		key = append(key, "expand:"+q.Get("expand"))
	}
	if q.Has("fields") {
		if sel, msg = parseFields(schema.FromContext(r.Context()), d.Type, q.Get("fields"), tree); msg != "" {
			writeJSON(w, http.StatusBadRequest, errBody(msg))
			return
		}
		key = append(key, "fields:"+q.Get("fields"))
	}
	x := h.newExpander(r.Context(), tid, lang)
	env := x.envelopes([]content.Document{d}, sel)[0]
	if err := h.withNavigation(r.Context(), tid, env, schema.FromContext(r.Context())); err != nil {
		h.writeErr(w, err)
		return
	}
	if draft {
		env.Type, env.Slug = d.Type, d.Slug // see BuildEnvelope
	}
	if courseTree {
		h.expandCourseTree(r.Context(), tid, env, lang)
	}
	if tree != nil {
		x.expandEnvelope(env, tree, sel)
		if h.expandFailed(w, x) {
			return
		}
	}
	h.writeRevalidated(w, r, env, key...)
}

// expandFailed answers for an expansion that could not finish, and reports
// whether it did: 400 when the request asked for more documents than one
// request may expand, otherwise the store's failure.
func (h *Handlers) expandFailed(w http.ResponseWriter, x *expander) bool {
	switch {
	case x.err == nil:
		return false
	case errors.Is(x.err, errExpandBudget):
		writeJSON(w, http.StatusBadRequest, errBody(fmt.Sprintf(
			"expand: the request would expand more than %d documents; narrow the list (limit, filter) or expand less", maxExpandDocs)))
	default:
		h.writeErr(w, x.err)
	}
	return true
}

// expandCourseTree replaces course.data.modules (an array of module refs) with
// resolved nodes {id,slug,title,order,lessons:[{id,slug,title,order,durationEstimate}]}.
// Unpublished / missing refs are skipped. Mutates env.Data in place.
func (h *Handlers) expandCourseTree(ctx context.Context, tid uuid.UUID, env Envelope, lang Language) {
	rawModules, ok := env.Data["modules"].([]any)
	if !ok {
		return
	}
	modules := make([]any, 0, len(rawModules))
	for i, el := range rawModules {
		modDoc, err := h.publishedByID(ctx, tid, extractRefID(el))
		if err != nil {
			continue
		}
		modEnv := BuildEnvelope(ctx, tid, modDoc, schema.FromContext(ctx), lang, Resolver{Assets: h.assets})
		node := map[string]any{"id": modEnv.ID, "slug": modEnv.Slug, "title": modEnv.Data["title"], "order": i}

		rawLessons, _ := modEnv.Data["lessons"].([]any)
		lessons := make([]any, 0, len(rawLessons))
		for j, lel := range rawLessons {
			lesDoc, err := h.publishedByID(ctx, tid, extractRefID(lel))
			if err != nil {
				continue
			}
			lesEnv := BuildEnvelope(ctx, tid, lesDoc, schema.FromContext(ctx), lang, Resolver{Assets: h.assets})
			lesson := map[string]any{"id": lesEnv.ID, "slug": lesEnv.Slug, "title": lesEnv.Data["title"], "order": j}
			if dur, ok := lesEnv.Data["estimatedMinutes"]; ok {
				lesson["durationEstimate"] = dur
			}
			lessons = append(lessons, lesson)
		}
		node["lessons"] = lessons
		modules = append(modules, node)
	}
	env.Data["modules"] = modules
}

// publishedByID fetches a published document by id (tenant-scoped). Non-published,
// binned or malformed ids yield ErrNotFound so the tree simply omits them.
//
// It holds the same conditions as GetPublished, because store.Get does not: Get
// also returns a document in the bin, and binning keeps status "published".
func (h *Handlers) publishedByID(ctx context.Context, tid uuid.UUID, idStr string) (content.Document, error) {
	return publishedByID(ctx, h.store, tid, idStr)
}

func publishedByID(ctx context.Context, store content.Store, tid uuid.UUID, idStr string) (content.Document, error) {
	id, err := uuid.Parse(idStr)
	if err != nil {
		return content.Document{}, content.ErrNotFound
	}
	d, err := store.Get(ctx, tid, id)
	if err != nil {
		return content.Document{}, err
	}
	if d.Status != content.StatusPublished || d.IsDeleted() || d.Dataset != content.DefaultDataset {
		return content.Document{}, content.ErrNotFound
	}
	return d, nil
}

// extractRefID pulls the referenced doc id out of a resolved array element such
// as {"module": {"ref": {"type","id"}}} (the wrapper key varies: module/lesson).
func extractRefID(el any) string {
	m, ok := el.(map[string]any)
	if !ok {
		return ""
	}
	for _, v := range m {
		ref, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if r, ok := ref["ref"].(map[string]any); ok {
			if id, ok := r["id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

// summaryFields are the fields summarize reads: a summary does not look up what
// the rest of the document points to.
var summaryFields = &projection{fields: map[string]*projection{
	"title": nil, "summary": nil, "description": nil, "excerpt": nil,
	"author": nil, "category": nil, "coverImage": nil, "modules": nil,
}}

// summarize builds the catalog summary (§D courseSummary shape) from a document
// + its envelope.
func summarize(d content.Document, env Envelope) map[string]any {
	s := map[string]any{
		"id": env.ID, "slug": env.Slug, "type": env.Type,
		"title": env.Data["title"], "updatedAt": d.UpdatedAt,
	}
	if len(d.Tags) > 0 {
		s["tags"] = d.Tags
	}
	if v, ok := env.Data["summary"]; ok {
		s["summary"] = v
	} else if v, ok := env.Data["description"]; ok {
		s["summary"] = v
	} else if v, ok := env.Data["excerpt"]; ok {
		// Blog posts carry their teaser in `excerpt` — surface it as the catalog
		// summary so a blog index needs no per-post fetch (post is a real consumer).
		s["summary"] = v
	}
	// Common metadata fields a listing surface (blog index) needs — only added
	// when the doc-type has them (courses/pages won't, so they stay absent).
	for _, k := range []string{"author", "category"} {
		if v, ok := env.Data[k]; ok {
			s[k] = v
		}
	}
	if cover, ok := env.Data["coverImage"].(map[string]any); ok {
		thumb := map[string]any{"url": cover["url"]}
		for _, k := range []string{"alt", "decorative"} {
			if v, ok := cover[k]; ok {
				thumb[k] = v
			}
		}
		s["thumbnail"] = thumb
	}
	if mods, ok := env.Data["modules"].([]any); ok {
		s["moduleCount"] = len(mods)
	}
	return s
}

// previewDraft serves a DRAFT document, authorized by a preview token (which
// carries the tenant + doc scope). Unlike the published paths, the tenant comes
// from the verified token, not X-Scope-OrgID. A caller with a delivery key also
// needs a preview key, of the token's project.
func (h *Handlers) previewDraft(w http.ResponseWriter, r *http.Request) {
	if len(h.previewSecret) == 0 {
		writeJSON(w, http.StatusNotFound, errBody("preview not enabled"))
		return
	}
	claims, err := preview.Verify(h.previewSecret, r.URL.Query().Get("token"), time.Now())
	if err != nil {
		refusePreviewToken(w, http.StatusUnauthorized, "invalid or expired preview token")
		return
	}
	typ, slug := r.PathValue("type"), askedSlug(r)
	if claims.Type != typ || claims.Slug != slug {
		refusePreviewToken(w, http.StatusForbidden, "token scope mismatch")
		return
	}
	tid, err := uuid.Parse(claims.Tenant)
	if err != nil {
		refusePreviewToken(w, http.StatusForbidden, "invalid tenant in token")
		return
	}
	if actor, _ := auth.ActorFromContext(r.Context()); actor.Delivery != "" && (!mayPreview(r) || actor.Tenant != tid.String()) {
		writeJSON(w, http.StatusForbidden, errBody("the key does not read this draft"))
		return
	}
	if !h.serves(w, r, tid) {
		return
	}
	// The project comes from the token, not from a key, so its model is
	// loaded here rather than by withRegistry.
	reg, err := h.registryOf(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	d, err := h.store.GetBySlug(schema.WithRegistry(r.Context(), reg), tid, typ, slug)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	lang, err := h.language(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	env := BuildEnvelope(r.Context(), tid, d, reg, lang, NewResolver(h.store, h.assets))
	if err := h.withNavigation(r.Context(), tid, env, reg); err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, env)
}

// language is the language a request asks for, among the project's.
func (h *Handlers) language(r *http.Request, project uuid.UUID) (Language, error) {
	of, err := h.languages(r.Context(), project)
	return In(r.URL.Query().Get("locale"), of), err
}

func (h *Handlers) writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, content.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, errBody("not found"))
		return
	}
	if h.log != nil {
		h.log.Error("delivery_store_error", "err", err)
	}
	writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// refusePreviewToken says that the token, and not the site's key, is what does
// not open the draft. A site answers the first as a page that is not there.
func refusePreviewToken(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": "invalid_preview_token"})
}

func errBody(msg string) map[string]string { return map[string]string{"error": msg} }
