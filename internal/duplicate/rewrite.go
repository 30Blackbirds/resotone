package duplicate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

// ids says what becomes of every id of the copied project: the id in the copy,
// or uuid.Nil when the thing is not copied. An id that is not here belongs to
// neither project and stays.
type ids map[uuid.UUID]uuid.UUID

// copied gives id a new id in the copy, the same each time.
func (m ids) copied(id uuid.UUID) uuid.UUID {
	if m[id] == uuid.Nil {
		m[id] = uuid.New()
	}
	return m[id]
}

// left marks a thing that is not copied, unless it is.
func (m ids) left(id uuid.UUID) {
	if _, ok := m[id]; !ok {
		m[id] = uuid.Nil
	}
}

var uuidRe = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// text is a string of the project as the copy has it. A value that names
// something that is not copied (an id, or an address with one) is not kept. In
// a longer text the words stay and only the id goes.
func (m ids) text(s string) (out string, keep bool) {
	if len(s) < 36 || !strings.Contains(s, "-") {
		return s, true
	}
	gone := false
	out = uuidRe.ReplaceAllStringFunc(s, func(found string) string {
		id, err := uuid.Parse(found)
		if err != nil {
			return found
		}
		to, ours := m[id]
		switch {
		case !ours:
			return found
		case to == uuid.Nil:
			gone = true
			return ""
		}
		return to.String()
	})
	return out, !gone || strings.ContainsAny(s, " \t\n<")
}

// value is a decoded JSON value as the copy has it. It changes v in place. When
// the value points at something that is not copied it is not kept, and whatever
// holds it is left without it: a list without the item, an object without the
// key, a rich text without the image or the link mark. A link keeps its kind
// and loses its target, and an asset with its alt text goes as one.
func (m ids) value(v any) (out any, keep bool) {
	switch v := v.(type) {
	case string:
		return m.text(v)
	case []any:
		kept := v[:0]
		for _, el := range v {
			if el, ok := m.value(el); ok {
				kept = append(kept, el)
			}
		}
		return kept, true
	case map[string]any:
		return m.object(v)
	}
	return v, true
}

func (m ids) object(obj map[string]any) (any, bool) {
	defs, _ := obj["markDefs"].([]any)
	for _, d := range defs {
		def, _ := d.(map[string]any)
		target, _ := def["target"].(string)
		if _, ok := m.text(target); !ok {
			key, _ := def["_key"].(string)
			schema.DropMark(obj, key)
		}
	}
	_, isLink := obj["kind"].(string)
	isAsset := obj["_type"] == "image" // in a rich text; elsewhere it is {asset, alt}
	if _, alt := obj["alt"]; len(obj) == 1 || len(obj) == 2 && alt {
		isAsset = true
	}
	for k, el := range obj {
		el, ok := m.value(el)
		switch {
		case ok:
			obj[k] = el
		case k == "target" && isLink:
			obj[k] = ""
		case k == "asset" && isAsset:
			return nil, false
		default:
			delete(obj, k)
		}
	}
	return obj, true
}

// raw is value for JSON as it is stored. What is not kept is nil.
func (m ids) raw(data json.RawMessage) (json.RawMessage, error) {
	if len(data) == 0 {
		return data, nil
	}
	v, err := decode(data)
	if err != nil {
		return nil, err
	}
	out, keep := m.value(v)
	if !keep {
		return nil, nil
	}
	return json.Marshal(out)
}

// decode reads JSON with every number as it is written.
func decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("duplicate: decode: %w", err)
	}
	return v, nil
}
