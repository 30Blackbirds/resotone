package delivery

import (
	"maps"

	"github.com/30blackbirds/resotone/internal/schema"
)

// Rich text is delivered as the Portable Text it is stored as, with what it
// points to filled in: an image gets its file like an asset field, and a link
// what a link field gets (links.go).
//
//	{"_type": "link", "_key": "…", "kind": "url",  "target": "https://…", "href": "https://…"}
//	{"_type": "link", "_key": "…", "kind": "page", "target": "…", "page": {"id": "…", "type": "page", "slug": "about"}}
//
// A link whose page is not published, or is gone, is taken off its words.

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
		if !rc.resolveLink(link) {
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
