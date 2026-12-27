package delivery

import (
	"context"
	"errors"
	"maps"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Rich text is delivered as the Portable Text it is stored as, with what it
// points to filled in: an image gets its file like an asset field, and a link
// gets an address, or the page it leads to as a navigation item does.
//
//	{"_type": "link", "_key": "…", "kind": "url",  "target": "https://…", "href": "https://…"}
//	{"_type": "link", "_key": "…", "kind": "page", "target": "…", "page": {"id": "…", "type": "page", "slug": "about"}}
//
// A link whose page is not published, or is gone, is taken off its words.

// PageLookup finds a published document of a project by its id, or answers
// content.ErrNotFound.
type PageLookup func(ctx context.Context, tenant uuid.UUID, id string) (content.Document, error)

// Resolver looks up what a document points to. Its zero value leaves asset ids
// and page links as they are stored.
type Resolver struct {
	Assets AssetResolver
	Pages  PageLookup
}

// NewResolver is the resolver of one request: it reads each page once, however
// often the documents of the request link to it.
func NewResolver(store content.Store, assets AssetResolver) Resolver {
	type found struct {
		doc content.Document
		err error
	}
	seen := map[string]found{}
	return Resolver{Assets: assets, Pages: func(ctx context.Context, tenant uuid.UUID, id string) (content.Document, error) {
		key := tenant.String() + "/" + id
		f, ok := seen[key]
		if !ok {
			f.doc, f.err = publishedByID(ctx, store, tenant, id)
			seen[key] = f
		}
		return f.doc, f.err
	}}
}

// pageRef is how the site gets a page it links to.
func pageRef(d content.Document) map[string]any {
	return map[string]any{"id": d.ID.String(), "type": d.Type, "slug": d.Slug}
}

func (rc *resolveCtx) resolveRichText(v any) any {
	blocks, ok := v.([]any)
	if !ok {
		return v
	}
	out := make([]any, len(blocks))
	for i, el := range blocks {
		out[i] = el
		b, ok := el.(map[string]any)
		if !ok {
			continue
		}
		if b["_type"] == schema.PTImage {
			out[i] = rc.resolveTextImage(b)
			continue
		}
		if b["_type"] == schema.PTBlock {
			out[i] = rc.resolveTextBlock(b)
		}
	}
	return out
}

func (rc *resolveCtx) resolveTextImage(img map[string]any) map[string]any {
	out := maps.Clone(img)
	if asset, ok := rc.resolveAsset(map[string]any{"asset": img["asset"], "alt": img["alt"]}).(map[string]any); ok && asset["id"] != nil {
		out["asset"] = asset
		delete(out, "alt")
	}
	return out
}

func (rc *resolveCtx) resolveTextBlock(b map[string]any) map[string]any {
	out := maps.Clone(b)
	if children, ok := b["children"].([]any); ok {
		next := make([]any, len(children))
		for i, c := range children {
			next[i] = c
			if child, ok := c.(map[string]any); ok {
				if child["_type"] == schema.PTImage {
					next[i] = rc.resolveTextImage(child)
				} else {
					next[i] = maps.Clone(child) // DropMark below changes its marks
				}
			}
		}
		out["children"] = next
	}
	defs, _ := b["markDefs"].([]any)
	if len(defs) == 0 {
		return out
	}
	next := make([]any, len(defs))
	var gone []string
	for i, d := range defs {
		next[i] = d
		def, _ := d.(map[string]any)
		if def["_type"] != schema.PTLink {
			continue
		}
		link := maps.Clone(def)
		if !rc.resolveTextLink(link) {
			key, _ := def["_key"].(string)
			gone = append(gone, key)
		}
		next[i] = link
	}
	out["markDefs"] = next
	for _, key := range gone {
		schema.DropMark(out, key)
	}
	return out
}

// resolveTextLink fills in where a link leads, and reports whether it leads
// anywhere.
func (rc *resolveCtx) resolveTextLink(link map[string]any) bool {
	target, _ := link["target"].(string)
	switch link["kind"] {
	case schema.LinkURL:
		link["href"] = target
	case schema.LinkEmail:
		link["href"] = "mailto:" + target
	case schema.LinkAsset:
		if rc.assets == nil {
			return true
		}
		a, ok := rc.assets.ResolveAsset(rc.ctx, rc.tenantID, target, rc.locale)
		if !ok {
			return false
		}
		link["href"] = a["url"]
	case schema.LinkPage:
		if rc.pages == nil {
			return true
		}
		d, err := rc.pages(rc.ctx, rc.tenantID, target)
		if err != nil {
			if !errors.Is(err, content.ErrNotFound) && rc.err == nil {
				rc.err = err
			}
			return false
		}
		link["page"] = pageRef(d)
	}
	return true
}
