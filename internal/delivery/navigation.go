package delivery

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// The site reads a navigation like any global component, by its name with
// the singleton call: GET /delivery/v1/singleton/Header (US-R369). Its items
// are stored with a page's document id, so a renamed page keeps its place;
// here each page link gets the page's current slug.
//
//	{"label": "About",     "kind": "page", "page": {"id": "…", "type": "page", "slug": "about"}}
//	{"label": "Instagram", "kind": "url",  "url": "https://…", "newTab": true}
//
// An item whose page is not published, or is gone, is left out; the rest of
// the menu is served.

// resolveNavigation replaces the items of every navigation field in env.Data.
func (h *Handlers) resolveNavigation(ctx context.Context, tid uuid.UUID, env Envelope, reg *schema.Registry, dt schema.DocType) error {
	for _, f := range dt.Fields {
		if f.Type != schema.TypeNavigation {
			continue
		}
		raw, ok := env.Data[f.Name].([]any)
		if !ok {
			continue
		}
		items := make([]any, 0, len(raw))
		for _, el := range raw {
			item, err := h.navigationItem(ctx, tid, reg, el)
			if err != nil {
				return err
			}
			if item != nil {
				items = append(items, item)
			}
		}
		env.Data[f.Name] = items
	}
	return nil
}

// navigationItem is one stored item as the site gets it, or nil when it is
// left out.
func (h *Handlers) navigationItem(ctx context.Context, tid uuid.UUID, reg *schema.Registry, el any) (map[string]any, error) {
	obj, _ := el.(map[string]any)
	link, _ := obj["link"].(map[string]any)
	kind, _ := link["kind"].(string)
	target, _ := link["target"].(string)
	out := map[string]any{"label": obj["label"], "kind": kind}
	if nt, _ := link["newTab"].(bool); nt {
		out["newTab"] = true
	}
	switch kind {
	case schema.LinkURL:
		out["url"] = target
	case schema.LinkPage:
		d, err := h.publishedByID(ctx, tid, target)
		if errors.Is(err, content.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		out["page"] = pageRef(reg, d)
	default:
		return nil, nil
	}
	return out, nil
}

// withNavigation resolves the navigation items of env, when its type has any.
// An envelope that could not be built is its error.
func (h *Handlers) withNavigation(ctx context.Context, tid uuid.UUID, env Envelope, reg *schema.Registry) error {
	if env.err != nil {
		return env.err
	}
	if reg == nil {
		return nil
	}
	dt, ok := reg.DocType(reg.AskedType(env.Type, true))
	if !ok {
		return nil
	}
	return h.resolveNavigation(ctx, tid, env, reg, dt)
}
