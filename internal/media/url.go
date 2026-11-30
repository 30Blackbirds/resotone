package media

import (
	"net/url"
	"strconv"
	"strings"
)

// URLBuilder turns an asset into a public CDN URL, optionally with Bunny
// Optimizer transform parameters (resizing happens at the edge — Resotone just
// stores the original + emits transform URLs).
type URLBuilder struct {
	cdnBase  string // Bunny pull-zone base, e.g. https://cdn.example.com
	variants bool   // the base reaches Resotone's own asset route; see SrcSet
}

// NewURLBuilder constructs a URL builder for the given CDN base.
func NewURLBuilder(cdnBase string, opts ...URLOption) *URLBuilder {
	u := &URLBuilder{cdnBase: strings.TrimRight(cdnBase, "/")}
	for _, o := range opts {
		o(u)
	}
	return u
}

// Transform requests an on-the-fly rendition (Bunny Optimizer). Zero fields are
// omitted (original).
type Transform struct {
	Width  int
	Height int
}

// AssetURL builds the CDN URL for an asset, applying any transform.
func (u *URLBuilder) AssetURL(a Asset, t Transform) string {
	base := u.cdnBase + "/" + strings.TrimLeft(a.StorageKey, "/")
	q := url.Values{}
	if t.Width > 0 {
		q.Set("width", strconv.Itoa(t.Width))
	}
	if t.Height > 0 {
		q.Set("height", strconv.Itoa(t.Height))
	}
	if len(q) == 0 {
		return base
	}
	return base + "?" + q.Encode()
}
