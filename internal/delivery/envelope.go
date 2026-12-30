package delivery

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// AssetResolver expands a stored asset id to the delivery asset shape
// (`{url, width?, height?, sizeBytes?, srcset?}`) so Nitro renders ready URLs.
// Wired from the media service in app.go.
type AssetResolver interface {
	ResolveAsset(ctx context.Context, tenantID uuid.UUID, assetID, locale string) (map[string]any, bool)
}

// Envelope is the delivery shape consumers depend on: metadata + resolved
// `data` (non-block fields) + `components` (the doc-type's block field). i18n
// fields are resolved to the requested locale (LocaleFallback flags any fallback
// to the default locale); asset ids are expanded to CDN URLs.
type Envelope struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Slug    string `json:"slug"`
	Locale  string `json:"locale"`
	Version int    `json:"version"`
	// Status is "published" for published content. A preview also says "draft",
	// and "changed" for a live document with a draft on top.
	Status      string     `json:"status"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	// UpdatedAt is when what is delivered was last changed: the published
	// content, or in a preview the draft. Left out when nothing is saved yet.
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	// Tags are the technical names of the document's tags (US-R263); left
	// out when it has none.
	Tags           []string         `json:"tags,omitempty"`
	Data           map[string]any   `json:"data"`
	Components     []map[string]any `json:"components,omitempty"`
	LocaleFallback bool             `json:"localeFallback,omitempty"`

	err error // see Err
}

// Err is why a document this one links to could not be looked up. The envelope
// is then not the whole document and must not be served.
func (e Envelope) Err() error { return e.err }

// BuildEnvelope turns a published Document into the delivery envelope for a
// locale. Unknown doc-types (not in the registry) yield a passthrough data map.
// It is for a preview: a renamed global component has the name it will be
// published under.
func BuildEnvelope(ctx context.Context, tenantID uuid.UUID, doc content.Document, reg *schema.Registry, locale, defaultLocale string, res Resolver) Envelope {
	env := buildEnvelopes(ctx, tenantID, []content.Document{doc}, reg, locale, defaultLocale, res, nil)[0]
	env.Type, env.Slug = doc.Type, doc.Slug
	return env
}

// buildEnvelopes builds the envelope of each document. The pages they all link
// to are read first, in one query.
func buildEnvelopes(ctx context.Context, tenantID uuid.UUID, docs []content.Document, reg *schema.Registry, locale, defaultLocale string, res Resolver, sel *projection) []Envelope {
	build := func(res Resolver) []Envelope {
		out := make([]Envelope, len(docs))
		for i, d := range docs {
			out[i] = buildEnvelope(ctx, tenantID, d, reg, locale, defaultLocale, res, sel)
		}
		return out
	}
	err := res.readAhead(ctx, tenantID, func(ask Resolver) { build(ask) })
	out := build(res)
	for i := range out {
		if err != nil {
			out[i].err = err
		}
	}
	return out
}

// buildEnvelope is BuildEnvelope limited to the fields sel selects (nil: all).
// A field that is not selected is not resolved either, so a narrow selection
// does not pay for the assets of the fields it left out.
func buildEnvelope(ctx context.Context, tenantID uuid.UUID, doc content.Document, reg *schema.Registry, locale, defaultLocale string, res Resolver, sel *projection) Envelope {
	env := Envelope{
		ID: doc.ID.String(), Type: doc.Type, Slug: doc.Slug,
		Locale: locale, Version: doc.Version, PublishedAt: doc.PublishedAt,
		Status: doc.EditorStatus(), Tags: doc.Tags, Data: map[string]any{},
	}
	if !doc.UpdatedAt.IsZero() {
		env.UpdatedAt = &doc.UpdatedAt
	}
	var body map[string]any
	if err := json.Unmarshal(doc.Body, &body); err != nil {
		return env
	}
	if reg == nil {
		env.Data = body // no schema wired (dev): passthrough
		return env
	}
	dt, ok := reg.DocType(doc.Type)
	if !ok {
		env.Data = body // best-effort passthrough for unknown types
		return env
	}
	env.Type, env.Slug = deliveredAs(reg, doc)
	rc := &resolveCtx{ctx: ctx, tenantID: tenantID, reg: reg, locale: locale, def: defaultLocale, assets: res.Assets, pages: res.Pages}
	for _, f := range dt.Fields {
		v, ok := body[f.Name]
		if !ok || v == nil || !sel.keeps(f.Name) {
			continue
		}
		if f.Type == schema.TypeBlocks {
			env.Components = rc.resolveBlocks(v)
			continue
		}
		if v, ok := rc.resolveValue(f, v); ok {
			env.Data[f.Name] = sel.child(f.Name).prune(f, v)
		}
	}
	// The document title is a metadata column (not a body field); surface it in
	// data so consumers rendering only `data` have it.
	if _, exists := env.Data["title"]; !exists && sel.keeps("title") {
		env.Data["title"] = doc.Title
	}
	// Quiz docs: derive the answer key. correctOptionIds is INCLUDED in delivery
	// (the consumer redacts server-side, §F security note); per-option `correct`
	// is folded into it.
	if doc.Type == "quiz" {
		shapeQuizData(env.Data)
	}
	env.LocaleFallback, env.err = rc.fellBack, rc.err
	return env
}

// shapeQuizData folds options[].correct into a top-level correctOptionIds array
// and strips `correct` from each option (§F quiz shape).
func shapeQuizData(data map[string]any) {
	opts, ok := data["options"].([]any)
	if !ok {
		return
	}
	correct := make([]any, 0)
	for _, o := range opts {
		om, ok := o.(map[string]any)
		if !ok {
			continue
		}
		if c, _ := om["correct"].(bool); c {
			if id, ok := om["id"]; ok {
				correct = append(correct, id)
			}
		}
		delete(om, "correct")
	}
	data["correctOptionIds"] = correct
}

// shapeImageBlock moves a resolved image block's `alt` inside its `asset` object
// to match §F (`image → {asset:{url,alt,width?,height?}, caption?}`).
func shapeImageBlock(m map[string]any) {
	asset, ok := m["asset"].(map[string]any)
	if !ok {
		return
	}
	// A block's own alt text wins over the file's, but only when it says
	// something: an empty block alt keeps the file's (US-R282).
	if alt, ok := m["alt"]; ok {
		if alt != nil && alt != "" {
			setOwnAlt(asset, alt)
		}
		delete(m, "alt")
	}
}

// setOwnAlt gives a delivered file the alt text stored beside it, which wins
// over the file's. An image that is described here is not decorative here.
func setOwnAlt(asset map[string]any, alt any) {
	asset["alt"] = alt
	if _, ok := asset["decorative"]; ok {
		asset["decorative"] = false
	}
}

type resolveCtx struct {
	ctx      context.Context
	tenantID uuid.UUID
	reg      *schema.Registry
	locale   string
	def      string
	assets   AssetResolver
	pages    PageLookup
	fellBack bool
	err      error
}

// resolveValue is a stored value as the site gets it, or false when the field
// is left out: what it points to is not published, or is gone.
func (rc *resolveCtx) resolveValue(f schema.Field, v any) (any, bool) {
	if f.I18n && isI18nScalar(f.Type) {
		v = rc.resolveI18n(v)
		if f.Type != schema.TypeRichText {
			return v, true
		}
	}
	switch f.Type {
	case schema.TypeRichText:
		return rc.resolveRichText(v), true
	case schema.TypeAsset:
		if items, ok := v.([]any); ok && f.Multiple {
			out := make([]any, len(items))
			for i, it := range items {
				out[i] = rc.resolveAsset(it)
			}
			return out, true
		}
		return rc.resolveAsset(v), true
	case schema.TypeLink:
		return rc.resolveLinkField(v)
	case schema.TypeReference:
		return rc.resolveReference(f, v)
	case schema.TypeComponent:
		// One nested component, resolved like a block. A value without a
		// _type is of the field's component.
		obj, ok := v.(map[string]any)
		if !ok {
			return v, true
		}
		typ, _ := obj["_type"].(string)
		if typ == "" {
			typ = f.Component
		}
		def, ok := rc.reg.Block(typ)
		if !ok {
			return v, true
		}
		out := rc.resolveFields(def.Fields, obj)
		out["_type"] = typ
		return out, true
	case schema.TypeArray:
		return rc.resolveArray(f, v), true
	default:
		return v, true
	}
}

// resolveAsset expands an asset field. The stored value is the asset id, or
// {asset: id, alt: text} when the field carries its own alt text. The delivered
// object is the resolved asset (url, width, height, sizeBytes) plus `id`, and
// `alt` when one is set (an i18n alt is resolved to the request's locale). An
// asset that does not resolve (unknown, or in the bin) is passed through as
// stored, as before.
func (rc *resolveCtx) resolveAsset(v any) any {
	id, isID := v.(string)
	var alt any
	if obj, ok := v.(map[string]any); ok {
		id, isID = obj["asset"].(string)
		alt = obj["alt"]
	}
	if !isID || rc.assets == nil {
		return v
	}
	a, ok := rc.assets.ResolveAsset(rc.ctx, rc.tenantID, id, rc.locale)
	if !ok {
		return v
	}
	out := make(map[string]any, len(a)+2)
	for k, val := range a {
		out[k] = val
	}
	out["id"] = id
	switch t := alt.(type) {
	case string:
		if t != "" {
			setOwnAlt(out, t)
		}
	case map[string]any:
		if s, ok := rc.resolveI18n(t).(string); ok && s != "" {
			setOwnAlt(out, s)
		}
	}
	return out
}

// resolveI18n picks the requested locale, falling back to the default (and
// flagging it) then to the alphabetically first locale the value has.
func (rc *resolveCtx) resolveI18n(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if val, ok := m[rc.locale]; ok {
		return val
	}
	if val, ok := m[rc.def]; ok {
		rc.fellBack = true
		return val
	}
	rc.fellBack = true
	// Not "any value": Go's map order is random, so that answered one request
	// in German and the next in French, under one ETag. The first locale in
	// alphabetical order is the same on every request.
	first, found := "", false
	for k := range m {
		if !found || k < first {
			first, found = k, true
		}
	}
	if !found {
		return nil
	}
	return m[first]
}

func (rc *resolveCtx) resolveArray(f schema.Field, v any) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	out := make([]any, 0, len(arr))
	for _, el := range arr {
		if obj, ok := el.(map[string]any); ok {
			out = append(out, rc.resolveFields(f.Of, obj))
		} else {
			out = append(out, el)
		}
	}
	return out
}

func (rc *resolveCtx) resolveBlocks(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, el := range arr {
		blk, ok := el.(map[string]any)
		if !ok {
			continue
		}
		bt, _ := blk["_type"].(string)
		def, ok := rc.reg.Block(bt)
		if !ok {
			out = append(out, blk) // unknown block → raw passthrough (the consumer renders a fallback)
			continue
		}
		resolved := rc.resolveFields(def.Fields, blk)
		if bt == "image" {
			shapeImageBlock(resolved)
		}
		out = append(out, resolved)
	}
	return out
}

// resolveFields resolves each declared field of an object, preserving editor
// meta keys (_type, _key).
func (rc *resolveCtx) resolveFields(fields []schema.Field, obj map[string]any) map[string]any {
	out := make(map[string]any, len(obj))
	for k, v := range obj {
		if strings.HasPrefix(k, "_") {
			out[k] = v
		}
	}
	for _, f := range fields {
		v, ok := obj[f.Name]
		if !ok || v == nil {
			continue
		}
		if f.Type == schema.TypeBlocks {
			out[f.Name] = rc.resolveBlocks(v)
			continue
		}
		if v, ok := rc.resolveValue(f, v); ok {
			out[f.Name] = v
		}
	}
	return out
}

// isI18nScalar mirrors schema.isI18nScalar (unexported there): i18n applies to
// string/text/richtext.
func isI18nScalar(t schema.FieldType) bool {
	return t == schema.TypeString || t == schema.TypeText || t == schema.TypeRichText
}
