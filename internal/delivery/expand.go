package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Limits on ?expand. Every expanded reference is a document read and an
// envelope built, so the caps bound what one request can make the server do.
const (
	maxExpandBytes = 512
	maxExpandPaths = 20
	// maxExpandDepth is the number of references one path may follow: a
	// document's reference, that document's reference, and so on.
	maxExpandDepth = 4
	// maxExpandDocs is the number of distinct documents one request may expand,
	// over every item of a list. A request that needs more is refused whole: a
	// response expanded in some places and not in others would look complete.
	maxExpandDocs = 500
)

// errExpandBudget is the request asking for more documents than maxExpandDocs.
var errExpandBudget = errors.New("delivery: expand budget exceeded")

// expandTree is the reference fields a request asked to expand, as a tree of
// field names. A node with here set is a reference to replace; its children
// are fields of the document it names (or of an array's items).
type expandTree struct {
	here     bool
	children map[string]*expandTree
}

func (t *expandTree) child(name string) *expandTree {
	if t == nil {
		return nil
	}
	return t.children[name]
}

// parseExpand reads ?expand for content type typ: comma-separated paths, each
// ending at a reference field. A path may pass through arrays of objects and
// through references, which are then expanded too. Every name is looked up in
// the schema, so an unknown one is a message for a 400.
func parseExpand(reg *schema.Registry, typ, raw string) (*expandTree, string) {
	if len(raw) > maxExpandBytes {
		return nil, fmt.Sprintf("expand: longer than %d bytes", maxExpandBytes)
	}
	if reg == nil {
		return nil, "expand: no schema is loaded, so field names cannot be checked"
	}
	dt, ok := reg.DocType(typ)
	if !ok {
		return nil, fmt.Sprintf("expand: %q is not a content type", typ)
	}
	paths := strings.Split(raw, ",")
	if len(paths) > maxExpandPaths {
		return nil, fmt.Sprintf("expand: at most %d paths", maxExpandPaths)
	}
	root := &expandTree{children: map[string]*expandTree{}}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if msg := root.add(reg, dt.Fields, strings.Split(path, "."), path, typ); msg != "" {
			return nil, msg
		}
	}
	return root, ""
}

func (t *expandTree) add(reg *schema.Registry, fields []schema.Field, segs []string, path, owner string) string {
	node, depth := t, 0
	for i, name := range segs {
		if name == "" {
			return "expand: an empty name (check for a stray comma or dot)"
		}
		f, ok := findField(fields, name)
		if !ok {
			return fmt.Sprintf("expand: unknown field %q on %s", name, owner)
		}
		next := node.children[name]
		if next == nil {
			next = &expandTree{children: map[string]*expandTree{}}
			node.children[name] = next
		}
		node = next
		switch {
		case f.Type == schema.TypeReference:
			depth++
			if depth > maxExpandDepth {
				return fmt.Sprintf("expand: %s follows more than %d references", path, maxExpandDepth)
			}
			target, ok := reg.DocType(f.Ref)
			if !ok {
				return fmt.Sprintf("expand: %s references %q, which is not a content type", name, f.Ref)
			}
			node.here = true
			fields, owner = target.Fields, fmt.Sprintf("type %q (the target of %s)", f.Ref, name)
		case f.Type == schema.TypeArray && len(f.Of) > 0:
			if i == len(segs)-1 {
				return fmt.Sprintf("expand: %s is a list; name the reference inside it (for example %s.<field>)", path, path)
			}
			fields, owner = f.Of, "the items of "+name
		default:
			return fmt.Sprintf("expand: %s is a %s field, not a reference", name, f.Type)
		}
	}
	return ""
}

// expander resolves the references of one request. Documents are read once and
// counted once, however many places refer to them.
type expander struct {
	h      *Handlers
	ctx    context.Context
	tid    uuid.UUID
	locale string
	docs   map[string]*content.Document // id -> document, nil when it is not deliverable
	err    error
	res    Resolver
}

func (h *Handlers) newExpander(ctx context.Context, tid uuid.UUID, locale string) *expander {
	return &expander{h: h, ctx: ctx, tid: tid, locale: locale, docs: map[string]*content.Document{}, res: NewResolver(h.store, h.assets)}
}

// load returns the published document id of type typ, or nil. Only a
// published, not-deleted document of the declared type in the caller's tenant
// is ever returned: the same rule the single-document routes hold.
func (x *expander) load(typ, id string) *content.Document {
	if d, seen := x.docs[id]; seen {
		if d != nil && d.Type != typ {
			return nil
		}
		return d
	}
	if len(x.docs) >= maxExpandDocs {
		x.err = errExpandBudget
		return nil
	}
	d, err := x.h.publishedByID(x.ctx, x.tid, id)
	switch {
	case err == nil:
		x.docs[id] = &d
	case errors.Is(err, content.ErrNotFound):
		x.docs[id] = nil
		return nil
	default:
		x.err = err
		return nil
	}
	if d.Type != typ {
		return nil
	}
	return &d
}

// expand resolves, inside obj, the references tree names. fields is the schema
// of obj, sel the field selection that applies to it, and chain the ids of the
// documents being expanded above it: a document already on the chain is not
// expanded again, so a cycle ends at its first repeat.
func (x *expander) expand(fields []schema.Field, obj map[string]any, tree *expandTree, sel *projection, chain []string) {
	for name, sub := range tree.children {
		v, present := obj[name]
		f, ok := findField(fields, name)
		if !present || !ok || x.err != nil {
			continue
		}
		switch f.Type {
		case schema.TypeReference:
			if sub.here {
				x.expandRef(f, v, sub, sel.child(name), chain)
			}
		case schema.TypeArray:
			items, _ := v.([]any)
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					x.expand(f.Of, m, sub, sel.child(name), chain)
				}
			}
		}
	}
}

// expandRef adds the referenced document to a resolved reference value
// ({"ref": {"type", "id"}}) under "document". A reference whose target is not
// deliverable keeps only its ref.
func (x *expander) expandRef(f schema.Field, v any, sub *expandTree, sel *projection, chain []string) {
	holder, _ := v.(map[string]any)
	ref, _ := holder["ref"].(map[string]any)
	id, _ := ref["id"].(string)
	if id == "" {
		return
	}
	for _, seen := range chain {
		if seen == id {
			return
		}
	}
	d := x.load(f.Ref, id)
	if d == nil {
		return
	}
	env := buildEnvelope(x.ctx, x.tid, *d, schema.FromContext(x.ctx), x.locale, x.h.defaultLocale, x.res, sel)
	if env.err != nil {
		x.err = env.err
		return
	}
	if target, ok := schema.FromContext(x.ctx).DocType(d.Type); ok {
		x.expand(target.Fields, env.Data, sub, sel, append(chain, id))
	}
	holder["document"] = env
}

// expandEnvelope expands the references of a top-level document's envelope.
func (x *expander) expandEnvelope(env Envelope, tree *expandTree, sel *projection) {
	if dt, ok := schema.FromContext(x.ctx).DocType(env.Type); ok {
		x.expand(dt.Fields, env.Data, tree, sel, []string{env.ID})
	}
}
