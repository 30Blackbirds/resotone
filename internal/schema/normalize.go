package schema

import (
	"encoding/json"
	"fmt"
)

// NormalizeDocument is the body as it is stored: a media embed as the object
// its address stands for, and a key on every item and every part of a rich
// text that came without one. It runs after ValidateDocument on every write,
// so the shapes are known and keys that are repeated or malformed were refused.
func NormalizeDocument(r *Registry, docType string, body json.RawMessage) (json.RawMessage, error) {
	dt, ok := r.DocType(docType)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, docType)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, fmt.Errorf("%w: body is not a JSON object: %w", ErrInvalid, err)
	}
	// A text in a component its field does not allow is flagged and not
	// refused, so it was not looked at. No other form of text is stored there
	// either.
	err := eachRichText(dt.Fields, obj, "", richOwner{}, func(name string) ([]Field, bool) {
		b, ok := r.Block(name)
		return b.Fields, ok
	}, func(f Field, v any, path string, _ richOwner) (any, error) {
		if err := validateRichField(f, v, docType+"."+path); err != nil {
			return nil, err
		}
		if langs, ok := v.(map[string]any); ok {
			for _, text := range langs {
				keyRichText(text, randomKey)
			}
		}
		keyRichText(v, randomKey)
		return v, nil
	})
	if err != nil {
		return nil, err
	}
	normalizeEmbeds(r, dt.Fields, obj)
	assignKeys(r, dt.Fields, obj)
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("schema: encode body: %w", err)
	}
	return out, nil
}

func randomKey(string) string { return newKey() }

// normalizeEmbeds replaces what was written (a pasted URL, a snippet, or a
// stored object) with the normalised object. A stored object is rebuilt from
// its url alone, so provider, id and options can never be set by hand.
func normalizeEmbeds(r *Registry, fields []Field, obj map[string]any) {
	component := func(v any, name string) {
		blk, ok := v.(map[string]any)
		if !ok {
			return
		}
		if typ, _ := blk["_type"].(string); typ != "" {
			name = typ
		}
		if def, ok := r.Block(name); ok {
			normalizeEmbeds(r, def.Fields, blk)
		}
	}
	for _, f := range fields {
		v := obj[f.Name]
		items, _ := v.([]any)
		switch f.Type {
		case TypeMediaEmbed:
			if e, err := normalizeEmbed(v); err == nil && v != nil {
				obj[f.Name] = e
			}
		case TypeArray:
			for _, el := range items {
				if o, ok := el.(map[string]any); ok {
					normalizeEmbeds(r, f.Of, o)
				}
			}
		case TypeBlocks:
			for _, el := range items {
				component(el, "")
			}
		case TypeComponent:
			component(v, f.Component)
		}
	}
}
