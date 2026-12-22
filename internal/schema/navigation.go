package schema

import (
	"fmt"
	"strings"
)

// A navigation (US-R152, US-R153) is a global component that holds a menu:
// one field of type navigation, whose value is an ordered list of items.
//
//	[{"_key": "k1", "label": "About", "link": {"kind": "page", "target": "<document id>"}},
//	 {"_key": "k2", "label": "Instagram", "link": {"kind": "url", "target": "https://…"}}]
//
// A page is linked by its document id, so a renamed page keeps its place;
// the delivery API puts in the page's current slug. Items do not nest in this
// version (C58).

// NavigationField is the field "Add navigation" gives a new navigation.
const NavigationField = "items"

// NavigationLinkKinds is what a navigation item may link to.
var NavigationLinkKinds = []string{LinkPage, LinkURL}

// NewNavigation is the component "Add navigation" creates: a global component
// with one navigation field.
func NewNavigation(name string) Component {
	return Component{Name: name, Kind: KindGlobal, Fields: []Field{{Name: NavigationField, Type: TypeNavigation, Label: "Items"}}}
}

// IsNavigation reports whether c is a navigation: a global component with a
// navigation field.
func (c Component) IsNavigation() bool {
	if c.Kind != KindGlobal {
		return false
	}
	for _, f := range c.ActiveFields() {
		if f.Type == TypeNavigation {
			return true
		}
	}
	return false
}

// navigationItemKeys are the keys an item may have.
var navigationItemKeys = map[string]bool{"_key": true, "label": true, "link": true}

// validateNavigationShape checks that v is a list of items of the right shape.
// An empty label or a link to the wrong place is a rule (it blocks publishing);
// a value of the wrong shape is refused.
func validateNavigationShape(v any, path string) error {
	items, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be a list of navigation items", ErrInvalid, path)
	}
	keys := map[string]bool{}
	for i, el := range items {
		at := fmt.Sprintf("%s[%d]", path, i)
		obj, ok := el.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: %s must be an item {_key, label, link}", ErrInvalid, at)
		}
		for k := range obj {
			if !navigationItemKeys[k] {
				return fmt.Errorf("%w: %s: unknown item key %q", ErrInvalid, at, k)
			}
		}
		key, _ := obj["_key"].(string)
		if key == "" {
			return fmt.Errorf("%w: %s missing _key", ErrInvalid, at)
		}
		if keys[key] {
			return fmt.Errorf("%w: %s: _key %q is used twice", ErrInvalid, at, key)
		}
		keys[key] = true
		if _, ok := obj["label"].(string); !ok {
			return fmt.Errorf("%w: %s: label must be a string", ErrInvalid, at)
		}
		if err := validateLinkShape(obj["link"], at+".link"); err != nil {
			return err
		}
	}
	return nil
}

// navigation checks each item: a label, and a link to a page that exists or
// to a web address (US-R152).
func (c *ruleCheck) navigation(f Field, v any, path string) {
	items, ok := v.([]any)
	if !ok {
		return
	}
	link := Field{Name: f.Name, Type: TypeLink, LinkKinds: NavigationLinkKinds, Required: true}
	for i, el := range items {
		obj, ok := el.(map[string]any)
		if !ok {
			continue
		}
		at := fmt.Sprintf("%s[%d]", path, i)
		if label, _ := obj["label"].(string); strings.TrimSpace(label) == "" {
			c.add(at+".label", f.Name, "required", "needs a label on item %d", i+1)
		}
		c.link(link, obj["link"], at+".link")
	}
}

// NavigationProblems keeps the problems a draft of a navigation may not be
// saved with (US-R152): a bad address or a link to a page that does not
// exist. An empty label only blocks publishing, like any required field.
func NavigationProblems(c Component, problems []Problem) []Problem {
	nav := map[string]bool{}
	for _, f := range c.ActiveFields() {
		if f.Type == TypeNavigation {
			nav[f.Name] = true
		}
	}
	var out []Problem
	for _, p := range problems {
		if nav[p.Field] && (p.Rule == "linkTarget" || p.Rule == "linkKind") {
			out = append(out, p)
		}
	}
	return out
}
