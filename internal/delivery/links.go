package delivery

import (
	"context"
	"errors"
	"maps"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// A link, in a field or in a text, is delivered as it is stored with where it
// leads filled in; a reference says which document it names and where that is.
//
//	{"kind": "url",   "target": "https://…", "newTab": true, "href": "https://…"}
//	{"kind": "asset", "target": "…", "href": "https://…/file.pdf"}
//	{"kind": "page",  "target": "…", "page": {"id": "…", "type": "page", "slug": "about"}}
//	{"ref": {"id": "…", "type": "band", "slug": "midnat-havn"}}
//
// One that leads nowhere is left out: its page is not published or is gone, or
// its file is gone. A preview follows the same rule.

// PageLookup finds a published document of a project by its id, or answers
// content.ErrNotFound. Only what the document is and where it is can be relied
// on: its body may be left out.
type PageLookup func(ctx context.Context, tenant uuid.UUID, id string) (content.Document, error)

// Resolver looks up what a document points to. Its zero value leaves asset ids,
// links and references as they are stored.
type Resolver struct {
	Assets AssetResolver
	Pages  PageLookup

	// ahead reads pages in one query, for Pages to answer with.
	ahead func(ctx context.Context, tenant uuid.UUID, ids []string) error
}

// NewResolver is the resolver of one request: it reads each page and each file
// once, however often the documents of the request point to it.
func NewResolver(store content.Store, assets AssetResolver) Resolver {
	type found struct {
		doc content.Document
		err error
	}
	seen := map[string]found{}
	key := func(tenant uuid.UUID, id string) string { return tenant.String() + "/" + id }
	res := Resolver{
		Pages: func(ctx context.Context, tenant uuid.UUID, id string) (content.Document, error) {
			f, ok := seen[key(tenant, id)]
			if !ok {
				f.doc, f.err = publishedByID(ctx, store, tenant, id)
				seen[key(tenant, id)] = f
			}
			return f.doc, f.err
		},
		ahead: func(ctx context.Context, tenant uuid.UUID, ids []string) error {
			var want []uuid.UUID
			written := map[uuid.UUID][]string{} // an id can be written in more than one way
			for _, id := range ids {
				if _, ok := seen[key(tenant, id)]; ok {
					continue
				}
				seen[key(tenant, id)] = found{err: content.ErrNotFound}
				if u, err := uuid.Parse(id); err == nil {
					if written[u] == nil {
						want = append(want, u)
					}
					written[u] = append(written[u], id)
				}
			}
			if len(want) == 0 {
				return nil
			}
			docs, err := store.List(ctx, tenant, content.ListFilter{IDs: want, Status: content.StatusPublished, NoBody: true})
			if err != nil {
				return err
			}
			for _, d := range docs {
				for _, id := range written[d.ID] {
					seen[key(tenant, id)] = found{doc: d}
				}
			}
			return nil
		},
	}
	if assets != nil {
		res.Assets = onceAssets{assets, map[[3]string]map[string]any{}}
	}
	return res
}

// readAhead reads, in one query, the pages that build looks up. It runs build
// once with a resolver that only notes them.
func (r Resolver) readAhead(ctx context.Context, tenant uuid.UUID, build func(Resolver)) error {
	if r.ahead == nil {
		return nil
	}
	var ids []string
	build(Resolver{Pages: func(_ context.Context, _ uuid.UUID, id string) (content.Document, error) {
		ids = append(ids, id)
		return content.Document{}, content.ErrNotFound
	}})
	return r.ahead(ctx, tenant, ids)
}

// onceAssets reads each file once. A file that is not there is nil.
type onceAssets struct {
	AssetResolver
	seen map[[3]string]map[string]any
}

func (o onceAssets) ResolveAsset(ctx context.Context, tenant uuid.UUID, id, locale string) (map[string]any, bool) {
	key := [3]string{tenant.String(), id, locale}
	a, ok := o.seen[key]
	if !ok {
		if a, ok = o.AssetResolver.ResolveAsset(ctx, tenant, id, locale); !ok {
			a = nil
		}
		o.seen[key] = a
	}
	return a, a != nil
}

// deliveredAs is the type and slug the site knows a published document by: a
// renamed global component has its old name until it is published again.
func deliveredAs(reg *schema.Registry, d content.Document) (typ, slug string) {
	if name := reg.DeliveredName(d.Type); name != d.Type {
		return name, schema.SingletonSlug(name)
	}
	return d.Type, d.Slug
}

// pageRef is how the site gets a document that is pointed to.
func pageRef(reg *schema.Registry, d content.Document) map[string]any {
	typ, slug := deliveredAs(reg, d)
	return map[string]any{"id": d.ID.String(), "type": typ, "slug": slug}
}

// page is the published document id names, as the site gets it. A document
// that cannot be read fails the envelope: a site must not take the answer for
// one that points nowhere.
func (rc *resolveCtx) page(id string) (map[string]any, bool) {
	d, err := rc.pages(rc.ctx, rc.tenantID, id)
	if err != nil {
		if !errors.Is(err, content.ErrNotFound) && rc.err == nil {
			rc.err = err
		}
		return nil, false
	}
	return pageRef(rc.reg, d), true
}

// resolveLink fills in where a link leads, and reports whether it leads
// anywhere. An address that a link must not have, as an unfinished one in a
// draft, gets no href.
func (rc *resolveCtx) resolveLink(link map[string]any) bool {
	target, _ := link["target"].(string)
	switch link["kind"] {
	case schema.LinkURL:
		if schema.SafeAddress(target) {
			link["href"] = target
		}
		return target != ""
	case schema.LinkEmail:
		if target == "" {
			return false
		}
		link["href"] = "mailto:" + target
	case schema.LinkAsset:
		if rc.assets == nil {
			return true
		}
		a, ok := rc.assets.ResolveAsset(rc.ctx, rc.tenantID, target, rc.lang.file())
		if !ok {
			return false
		}
		link["href"] = a["url"]
	case schema.LinkPage:
		if rc.pages == nil {
			return true
		}
		page, ok := rc.page(target)
		if !ok {
			return false
		}
		link["page"] = page
	}
	return true
}

func (rc *resolveCtx) resolveLinkField(v any) (any, bool) {
	stored, ok := v.(map[string]any)
	if !ok {
		return v, true
	}
	link := maps.Clone(stored)
	return link, rc.resolveLink(link)
}

// resolveReference is {"ref": {id, type, slug}} for the document a reference
// names, or a list of them without the ones that are not there.
func (rc *resolveCtx) resolveReference(f schema.Field, v any) (any, bool) {
	switch v := v.(type) {
	case []any:
		out := make([]any, 0, len(v))
		for _, el := range v {
			if ref, ok := rc.resolveReference(f, el); ok {
				out = append(out, ref)
			}
		}
		return out, true
	case string:
		if rc.pages == nil {
			typ := ""
			if refs := schema.RefsOf(f); len(refs) == 1 {
				typ = refs[0]
			}
			return map[string]any{"ref": map[string]any{"type": rc.reg.DeliveredName(typ), "id": v}}, true
		}
		page, ok := rc.page(v)
		return map[string]any{"ref": page}, ok
	}
	return v, true
}
