package media

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// URLOption adjusts a URLBuilder.
type URLOption func(*URLBuilder)

// WithVariantHints says the base URL reaches Resotone's own asset route
// (directly, or through a cache or rewrite that forwards the query string),
// which understands the transform parameters. Only then does SrcSet return
// anything: Bunny's optimizer speaks a different set of parameters.
func WithVariantHints() URLOption {
	return func(u *URLBuilder) { u.variants = true }
}

// srcsetWidths are the widths offered in a hint: a short ladder from the
// allowed sizes, so a page asking for the hinted widths shares cache entries
// with every other page that does.
var srcsetWidths = []int{320, 640, 960, 1280, 1920}

// SrcSet is a ready srcset value per modern format, for a <picture> element:
//
//	<picture>
//	  <source type="image/avif" srcset="{avif}">
//	  <source type="image/webp" srcset="{webp}">
//	  <img src="{url}" ...>
//	</picture>
//
// The format is in each URL rather than left to fm=auto, so the choice does not
// depend on an Accept header that a proxy in between may drop or a cache may
// ignore. A width whose result would exceed the server's longest-side cap
// (imagevariant.MaxAVIFSide for AVIF, MaxOutputSide otherwise) is left out,
// so every descriptor is the width the server really returns.
type SrcSet struct {
	AVIF string `json:"avif,omitempty"`
	WebP string `json:"webp"`
}

// SrcSet returns the hint for an asset, or false when there is none: hints
// are off, the asset is not an image Resotone can transform, its width is not
// known, it is narrower than the smallest width offered (or too tall for it),
// or it is a GIF (a variant is its first frame, which would silently stop an
// animation).
func (u *URLBuilder) SrcSet(a Asset) (SrcSet, bool) {
	if !u.variants || a.Width == nil || a.Mime == "image/gif" {
		return SrcSet{}, false
	}
	if _, ok := imagevariant.SourceFormat(a.Mime); !ok {
		return SrcSet{}, false
	}
	base := u.AssetURL(a, Transform{})
	var avif, webp []string
	for _, w := range srcsetWidths {
		if w > *a.Width {
			break // never offered larger than the source
		}
		// The server clamps the longest side, so a tall image at this width
		// would come back narrower than the descriptor says: leave it out.
		long := w
		if a.Height != nil && *a.Height > *a.Width {
			long = (w**a.Height + *a.Width - 1) / *a.Width
		}
		width := strconv.Itoa(w)
		if long <= imagevariant.MaxOutputSide {
			webp = append(webp, base+"?w="+width+"&fm=webp "+width+"w")
		}
		if long <= imagevariant.MaxAVIFSide {
			avif = append(avif, base+"?w="+width+"&fm=avif "+width+"w")
		}
	}
	if len(webp) == 0 {
		return SrcSet{}, false
	}
	return SrcSet{AVIF: strings.Join(avif, ", "), WebP: strings.Join(webp, ", ")}, true
}

// previewWidth is the width of a library tile's picture: the smallest step of
// the srcset ladder, so a tile shares its cache entry with every page that
// asks for that width.
const previewWidth = 320

// PreviewURL is a small picture of an image for a library tile: a WebP at
// previewWidth when Resotone renders variants and the image is wider, else
// the image itself. Anything but an image has none ("").
func (u *URLBuilder) PreviewURL(a Asset) string {
	if a.Kind != KindImage {
		return ""
	}
	base := u.AssetURL(a, Transform{})
	if q := previewQuery(a); u.variants && q != nil {
		// Written out, not encoded: the tile shares its URL with the srcset.
		return base + "?w=" + q.Get("w") + "&fm=" + q.Get("fm")
	}
	return base
}

// previewQuery is the variant that is the image's small picture, or nil when
// that is the image itself.
func previewQuery(a Asset) url.Values {
	if _, ok := imagevariant.SourceFormat(a.Mime); !ok || a.Mime == "image/gif" || a.Width == nil || *a.Width <= previewWidth {
		return nil
	}
	return url.Values{"w": {strconv.Itoa(previewWidth)}, "fm": {"webp"}}
}
