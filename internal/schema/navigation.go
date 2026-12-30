package schema

import (
	"encoding/json"
	"errors"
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

// navigationItemName is what a problem calls the item at i: its place and its
// label, so a person finds it in the table.
func navigationItemName(i int, label string) string {
	if label = strings.TrimSpace(label); label == "" {
		return fmt.Sprintf("Item %d", i+1)
	}
	return fmt.Sprintf("Item %d (%s)", i+1, label)
}

// navigation checks each item: a label, and a link to a page or to a web
// address (US-R152). A page that is gone is no problem here: the item stays,
// Studio flags it and the site leaves it out.
func (c *ruleCheck) navigation(f Field, v any, path string) {
	items, ok := v.([]any)
	if !ok {
		return
	}
	defer func() { c.item = "" }()
	link := Field{Name: f.Name, Type: TypeLink, LinkKinds: NavigationLinkKinds, Required: true, NewTab: true}
	for i, el := range items {
		obj, ok := el.(map[string]any)
		if !ok {
			continue
		}
		at := fmt.Sprintf("%s[%d]", path, i)
		label, _ := obj["label"].(string)
		c.item = navigationItemName(i, label)
		if strings.TrimSpace(label) == "" {
			c.add(at+".label", f.Name, "required", "needs a label")
		}
		c.link(link, obj["link"], at+".link")
	}
}

// navigationFields are the names of c's navigation fields.
func navigationFields(c Component) map[string]bool {
	nav := map[string]bool{}
	for _, f := range c.ActiveFields() {
		if f.Type == TypeNavigation {
			nav[f.Name] = true
		}
	}
	return nav
}

// NavigationProblems keeps the problems a draft of a navigation may not be
// saved with (US-R152): a bad address, or a link to something an item cannot
// link to. An empty label only blocks publishing, like any required field.
func NavigationProblems(c Component, problems []Problem) []Problem {
	nav := navigationFields(c)
	var out []Problem
	for _, p := range problems {
		if nav[p.Field] && (p.Rule == "linkTarget" || p.Rule == "linkKind") {
			out = append(out, p)
		}
	}
	return out
}

// navigationValue is a stored navigation as NewMissingPages reads it.
type navigationValue []struct {
	Key   string `json:"_key"`
	Label string `json:"label"`
	Link  struct {
		Kind   string `json:"kind"`
		Target string `json:"target"`
	} `json:"link"`
}

// NewMissingPages are the items of next that link to a page that does not
// exist and did not link to it in saved (US-R152). A link that was there when
// its page went to the bin stays; a new one is a mistake. Both bodies have the
// right shape (ValidateDocument).
func NewMissingPages(c Component, saved, next json.RawMessage, exists func(id string) bool) ([]Problem, error) {
	var was, is map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(saved, &was), json.Unmarshal(next, &is)); err != nil {
		return nil, fmt.Errorf("schema: decode navigation: %w", err)
	}
	var out []Problem
	for name := range navigationFields(c) {
		var before, now navigationValue
		if err := errors.Join(decodeItems(was[name], &before), decodeItems(is[name], &now)); err != nil {
			return nil, err
		}
		had := make(map[[2]string]bool, len(before))
		for _, it := range before {
			if it.Link.Kind == LinkPage {
				had[[2]string{it.Key, it.Link.Target}] = true
			}
		}
		for i, it := range now {
			if it.Link.Kind != LinkPage || it.Link.Target == "" || had[[2]string{it.Key, it.Link.Target}] || exists(it.Link.Target) {
				continue
			}
			out = append(out, Problem{
				Path: fmt.Sprintf("%s[%d].link", name, i), Field: name, Rule: "linkTarget",
				Message: navigationItemName(i, it.Label) + " links to a page that no longer exists",
			})
		}
	}
	return out, nil
}

func decodeItems(raw json.RawMessage, into *navigationValue) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("schema: decode navigation: %w", err)
	}
	return nil
}
