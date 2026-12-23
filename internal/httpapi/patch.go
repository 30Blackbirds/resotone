package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// Limits on a PATCH. The body is already capped at 1 MiB by decodeJSON; these
// keep one request from carrying an unbounded list of small operations.
const (
	maxPatchOps      = 50
	maxPatchPathSegs = 8
	// patchAttempts is how often a PATCH that named no version is re-applied
	// when another write lands between its read and its write.
	patchAttempts = 4
)

// patchRequest is the body of PATCH /api/v1/documents/{id}.
type patchRequest struct {
	// IfVersion refuses the patch (409) unless the document is at this version.
	IfVersion *int `json:"ifVersion"`
	// Title replaces the document title (a column, not a body field).
	Title *string `json:"title"`
	// Tags replaces the document's tags (US-R127).
	Tags *[]string `json:"tags"`
	Ops  []patchOp `json:"ops"`
}

// patchOp is one change to the document body.
//
//	set     path value      set a field, a key inside it, or replace one array item
//	unset   path            remove a field or a key inside it
//	insert  path value      add an item to an array (position, before or after)
//	remove  path[key]       remove one array item by its _key
//	remove  path value      remove every element equal to value (lists of strings)
type patchOp struct {
	Op       string          `json:"op"`
	Path     string          `json:"path"`
	Value    json.RawMessage `json:"value"`
	Position string          `json:"position"` // insert: "start" or "end" (default)
	Before   string          `json:"before"`   // insert: the _key of the item to go before
	After    string          `json:"after"`    // insert: the _key of the item to go after
}

// errPatch is a patch the caller got wrong: answered with 400 and its text.
type errPatch struct{ msg string }

func (e *errPatch) Error() string { return e.msg }

func patchErrf(format string, a ...any) error { return &errPatch{fmt.Sprintf(format, a...)} }

// pathSeg is one step of a patch path: a name, optionally with the _key of an
// item of the array that name holds (`links[k3f9]`).
type pathSeg struct {
	name   string
	key    string
	hasKey bool
}

var segPattern = regexp.MustCompile(`^([A-Za-z0-9_-]{1,64})(?:\[([A-Za-z0-9_-]{1,64})\])?$`)

func parsePatchPath(path string) ([]pathSeg, error) {
	if path == "" {
		return nil, patchErrf("path is empty")
	}
	parts := strings.Split(path, ".")
	if len(parts) > maxPatchPathSegs {
		return nil, patchErrf("path %q has more than %d parts", path, maxPatchPathSegs)
	}
	segs := make([]pathSeg, 0, len(parts))
	for _, p := range parts {
		m := segPattern.FindStringSubmatch(p)
		if m == nil {
			return nil, patchErrf("path %q: %q is not a name or name[key]", path, p)
		}
		segs = append(segs, pathSeg{name: m[1], key: m[2], hasKey: strings.Contains(p, "[")})
	}
	return segs, nil
}

// findItem is the index of the object with _key key in arr, or -1.
func findItem(arr []any, key string) int {
	for i, el := range arr {
		if m, ok := el.(map[string]any); ok && m["_key"] == key {
			return i
		}
	}
	return -1
}

// descend walks segs from root and returns the object the last step would be
// applied to. With create, a missing object on the way is made (a set of
// `headline.en` on a document with no headline yet); an array item is never
// made, since its _key names something that must exist.
func descend(root map[string]any, segs []pathSeg, path string, create bool) (map[string]any, error) {
	cur := root
	for _, s := range segs {
		v, present := cur[s.name]
		if s.hasKey {
			arr, ok := v.([]any)
			if !ok {
				return nil, patchErrf("path %q: %s is not a list", path, s.name)
			}
			i := findItem(arr, s.key)
			if i < 0 {
				return nil, patchErrf("path %q: %s has no item with _key %q", path, s.name, s.key)
			}
			cur = arr[i].(map[string]any)
			continue
		}
		next, ok := v.(map[string]any)
		switch {
		case ok:
		case (!present || v == nil) && create:
			next = map[string]any{}
			cur[s.name] = next
		case !present || v == nil:
			return nil, patchErrf("path %q: %s has no value", path, s.name)
		default:
			return nil, patchErrf("path %q: %s is not an object", path, s.name)
		}
		cur = next
	}
	return cur, nil
}

// applyPatch applies ops to body in order. It checks only what the operations
// themselves need (the path exists, the item is there); whether the result is a
// valid document is the schema's question, asked afterwards as for a PUT.
func applyPatch(body map[string]any, ops []patchOp) error {
	for i, op := range ops {
		if err := applyOp(body, op); err != nil {
			var pe *errPatch
			if errors.As(err, &pe) {
				return patchErrf("ops[%d]: %s", i, pe.msg)
			}
			return err
		}
	}
	return nil
}

func applyOp(body map[string]any, op patchOp) error {
	segs, err := parsePatchPath(op.Path)
	if err != nil {
		return err
	}
	last := segs[len(segs)-1]
	var value any
	hasValue := len(op.Value) > 0
	if hasValue {
		if err := json.Unmarshal(op.Value, &value); err != nil {
			return patchErrf("value is not valid JSON")
		}
	}
	if op.Op != "insert" && (op.Position != "" || op.Before != "" || op.After != "") {
		return patchErrf("position, before and after belong to insert, not %s", op.Op)
	}
	parent, err := descend(body, segs[:len(segs)-1], op.Path, op.Op == "set" || op.Op == "insert")
	if err != nil {
		return err
	}
	switch op.Op {
	case "set":
		return opSet(parent, last, op.Path, value, hasValue)
	case "unset":
		if last.hasKey {
			return patchErrf("unset removes a field; use remove for the item %s", op.Path)
		}
		if hasValue {
			return patchErrf("unset takes no value")
		}
		delete(parent, last.name)
		return nil
	case "insert":
		return opInsert(parent, last, op, value, hasValue)
	case "remove":
		return opRemove(parent, last, op.Path, value, hasValue)
	}
	return patchErrf("unknown op %q (set, unset, insert, remove)", op.Op)
}

func opSet(parent map[string]any, last pathSeg, path string, value any, hasValue bool) error {
	if !hasValue || value == nil {
		return patchErrf("set needs a value that is not null (use unset to remove a field)")
	}
	if !last.hasKey {
		parent[last.name] = value
		return nil
	}
	arr, ok := parent[last.name].([]any)
	if !ok {
		return patchErrf("path %q: %s is not a list", path, last.name)
	}
	i := findItem(arr, last.key)
	if i < 0 {
		return patchErrf("path %q: %s has no item with _key %q", path, last.name, last.key)
	}
	item, ok := value.(map[string]any)
	if !ok {
		return patchErrf("path %q: an item is replaced with an object", path)
	}
	// The item keeps its identity: the key in the path is the key it has after.
	if k, present := item["_key"]; present && k != last.key {
		return patchErrf("path %q: the value carries another _key (%v)", path, k)
	}
	item["_key"] = last.key
	arr[i] = item
	return nil
}

func opInsert(parent map[string]any, last pathSeg, op patchOp, value any, hasValue bool) error {
	if last.hasKey {
		return patchErrf("insert names the list (%s), not an item; use before or after to place it", last.name)
	}
	if !hasValue || value == nil {
		return patchErrf("insert needs a value")
	}
	var arr []any
	switch v := parent[last.name].(type) {
	case nil:
	case []any:
		arr = v
	default:
		return patchErrf("path %q: %s is not a list", op.Path, last.name)
	}
	set := 0
	for _, s := range []string{op.Position, op.Before, op.After} {
		if s != "" {
			set++
		}
	}
	if set > 1 {
		return patchErrf("give one of position, before and after")
	}
	at := len(arr)
	switch {
	case op.Before != "" || op.After != "":
		key := op.Before + op.After
		i := findItem(arr, key)
		if i < 0 {
			return patchErrf("path %q: %s has no item with _key %q", op.Path, last.name, key)
		}
		at = i
		if op.After != "" {
			at = i + 1
		}
	case op.Position == "start":
		at = 0
	case op.Position == "" || op.Position == "end":
	default:
		return patchErrf("position is start or end, not %q", op.Position)
	}
	out := make([]any, 0, len(arr)+1)
	out = append(out, arr[:at]...)
	out = append(out, value)
	parent[last.name] = append(out, arr[at:]...)
	return nil
}

func opRemove(parent map[string]any, last pathSeg, path string, value any, hasValue bool) error {
	arr, ok := parent[last.name].([]any)
	if !ok {
		return patchErrf("path %q: %s is not a list (use unset to remove a field)", path, last.name)
	}
	switch {
	case last.hasKey && hasValue:
		return patchErrf("remove takes an item key or a value, not both")
	case last.hasKey:
		i := findItem(arr, last.key)
		if i < 0 {
			return patchErrf("path %q: %s has no item with _key %q", path, last.name, last.key)
		}
		parent[last.name] = append(append([]any{}, arr[:i]...), arr[i+1:]...)
	case hasValue:
		kept := make([]any, 0, len(arr))
		for _, el := range arr {
			if !reflect.DeepEqual(el, value) {
				kept = append(kept, el)
			}
		}
		parent[last.name] = kept
	default:
		return patchErrf("remove needs an item (%s[key]) or a value; use unset to remove the field", path)
	}
	return nil
}

// patchDocument applies a list of operations to a document's body. The result
// goes through the same validation and sanitizing as a PUT, and is written only
// if the document is still at the version the patch was applied to: with
// ifVersion a change in between is a 409, without it the patch is applied again
// to the newer document.
func (h *Handlers) patchDocument(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return
	}
	var req patchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Ops) == 0 && req.Title == nil && req.Tags == nil {
		writeJSON(w, http.StatusBadRequest, errBody("a patch needs ops, a title or tags"))
		return
	}
	if req.Tags != nil {
		tags, err := content.NormalizeTags(*req.Tags)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		req.Tags = &tags
		if !h.checkDocumentTags(w, r, tid, req.Tags) {
			return
		}
	}
	if len(req.Ops) > maxPatchOps {
		writeJSON(w, http.StatusBadRequest, errBody(fmt.Sprintf("a patch holds at most %d ops", maxPatchOps)))
		return
	}
	for attempt := 1; ; attempt++ {
		existing, err := h.store.Get(r.Context(), tid, id)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		if req.IfVersion != nil && existing.Version != *req.IfVersion {
			h.writeErr(w, content.ErrVersionConflict)
			return
		}
		in := content.UpdateInput{Title: req.Title, Tags: req.Tags, IfVersion: &existing.Version}
		if len(req.Ops) > 0 {
			body := map[string]any{}
			if err := json.Unmarshal(existing.Body, &body); err != nil {
				h.writeErr(w, fmt.Errorf("stored body of %s is not a JSON object: %w", id, err))
				return
			}
			if err := applyPatch(body, req.Ops); err != nil {
				var pe *errPatch
				if errors.As(err, &pe) {
					writeJSON(w, http.StatusBadRequest, errBody(pe.msg))
					return
				}
				h.writeErr(w, err)
				return
			}
			raw, err := json.Marshal(body)
			if err != nil {
				h.writeErr(w, err)
				return
			}
			if !h.validateBody(w, r, existing.Type, raw) {
				return
			}
			clean, ok := h.sanitizeBody(w, r, existing.Type, raw)
			if !ok || h.altRefused(w, r, tid, existing.Type, existing.Body, clean) {
				return
			}
			in.Body = &clean
		}
		d, err := h.store.Update(r.Context(), tid, id, in)
		if errors.Is(err, content.ErrVersionConflict) && req.IfVersion == nil && attempt < patchAttempts {
			continue // another write landed in between: apply the patch to it
		}
		if err != nil {
			h.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, d)
		return
	}
}
