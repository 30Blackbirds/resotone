package schema

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
)

// Items of an array-of-objects field carry a `_key`: a stable identity that
// survives reordering, so a later change can target one item instead of a
// position. The server generates it on write when it is absent and keeps the
// one the client sends back. Keys are unique within their own array only.
//
// Scalar arrays (`items: string`) have no keys, and neither do blocks (their
// `_key` stays an optional editor-supplied value).

// keyPattern is what a client-supplied `_key` must look like: short, and safe
// to put in a URL path segment.
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// newKey returns 12 random hex characters (48 bits). A variable so a test can
// force a collision and exercise the retry.
var newKey = func() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("schema: crypto/rand failed: %v", err)) // never happens on a healthy OS
	}
	return hex.EncodeToString(b[:])
}

// validateItemKeys checks the `_key`s already present in one array's items:
// strings matching keyPattern, no repeats. Items without a key are fine here
// (documents stored before keys existed); they get one on the next write.
func validateItemKeys(arr []any, path string) error {
	seen := make(map[string]bool, len(arr))
	for i, el := range arr {
		obj, ok := el.(map[string]any)
		if !ok {
			continue
		}
		raw, present := obj["_key"]
		if !present {
			continue
		}
		k, ok := raw.(string)
		if !ok || !keyPattern.MatchString(k) {
			return fmt.Errorf("%w: %s[%d]._key must be 1-64 characters of A-Z a-z 0-9 _ -", ErrInvalid, path, i)
		}
		if seen[k] {
			return fmt.Errorf("%w: %s[%d]._key %q is used twice in this array", ErrInvalid, path, i, k)
		}
		seen[k] = true
	}
	return nil
}

// assignKeys walks a validated body and gives every object item of every
// object-array a `_key` it lacks, descending into nested arrays and block
// fields. Existing keys are never changed.
func assignKeys(r *Registry, fields []Field, obj map[string]any) {
	for _, f := range fields {
		v, ok := obj[f.Name]
		if !ok || v == nil {
			continue
		}
		arr, ok := v.([]any)
		if !ok {
			continue
		}
		switch {
		case f.Type == TypeArray && f.Items == "":
			keyItems(arr)
			for _, el := range arr {
				if o, ok := el.(map[string]any); ok {
					assignKeys(r, f.Of, o)
				}
			}
		case f.Type == TypeBlocks:
			for _, el := range arr {
				blk, ok := el.(map[string]any)
				if !ok {
					continue
				}
				bt, _ := blk["_type"].(string)
				if def, ok := r.Block(bt); ok {
					assignKeys(r, def.Fields, blk)
				}
			}
		}
	}
}

// keyItems sets a fresh `_key` on each object item that has none, retrying on
// the (astronomically unlikely) collision with a key already in the array.
func keyItems(arr []any) {
	used := make(map[string]bool, len(arr))
	for _, el := range arr {
		if o, ok := el.(map[string]any); ok {
			if k, ok := o["_key"].(string); ok {
				used[k] = true
			}
		}
	}
	for _, el := range arr {
		o, ok := el.(map[string]any)
		if !ok {
			continue
		}
		if _, has := o["_key"]; has {
			continue
		}
		k := newKey()
		for used[k] {
			k = newKey()
		}
		used[k] = true
		o["_key"] = k
	}
}
