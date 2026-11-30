package imagevariant

import (
	"image"
	"math"
)

// MaxOutputSide is the longest side, in pixels, any variant can have. It is the
// largest entry of AllowedSizes: a size nobody may ask for by name should not
// be reachable by leaving a parameter out either.
const MaxOutputSide = 2400

// plan is what a request means for one particular source: which part of the
// source to read, how large to draw it, and how large the finished canvas is.
// All of it is in DISPLAY orientation — the picture as a viewer sees it after
// the EXIF orientation is applied.
type plan struct {
	crop   image.Rectangle // part of the source that is used
	draw   image.Point     // size the crop is scaled to
	canvas image.Point     // size of the result; larger than draw only for contain
}

// layout computes the plan for a source of sw×sh display pixels, with no side
// of the result longer than limit.
//
// Nothing is ever enlarged unless the request says so. A box larger than the
// source therefore shrinks to what the source can fill: an upscaled image is
// more bytes for no more detail, and a small upload should not be turned into
// a large blurry one by a typo in a width.
func layout(sw, sh int, p Params, limit int) plan {
	full := image.Rect(0, 0, sw, sh)

	if p.Fit == FitCover {
		bw, bh := float64(p.W), float64(p.H)
		if !p.Upscale {
			// Shrink the box, keeping its shape, until the source can fill it.
			f := math.Min(1, math.Min(float64(sw)/bw, float64(sh)/bh))
			bw, bh = bw*f, bh*f
		}
		out := image.Pt(atLeast1(bw), atLeast1(bh))
		// The largest centered part of the source with the box's shape.
		scale := math.Min(float64(sw)/bw, float64(sh)/bh)
		cw, ch := min(sw, atLeast1(bw*scale)), min(sh, atLeast1(bh*scale))
		x0, y0 := (sw-cw)/2, (sh-ch)/2
		return plan{crop: image.Rect(x0, y0, x0+cw, y0+ch), draw: out, canvas: out}
	}

	// With no size at all (a format conversion) the picture keeps its size,
	// which is the same as asking for a scale of one.
	scale := 1.0
	if p.W > 0 || p.H > 0 {
		scale = math.Inf(1)
	}
	if p.W > 0 {
		scale = math.Min(scale, float64(p.W)/float64(sw))
	}
	if p.H > 0 {
		scale = math.Min(scale, float64(p.H)/float64(sh))
	}
	if !p.Upscale {
		scale = math.Min(scale, 1)
	}
	// Whatever was asked, the result fits inside limit on both axes.
	// Naming one axis leaves the other to the source's shape, and a format
	// conversion names neither: without this line a 7x5000 strip asked for
	// w=160 with up=1 would come out 114286 pixels tall, and fm=avif alone
	// would encode a 50-megapixel upload at full size.
	scale = math.Min(scale, math.Min(float64(limit)/float64(sw), float64(limit)/float64(sh)))
	out := image.Pt(atLeast1(float64(sw)*scale), atLeast1(float64(sh)*scale))
	if p.Fit == FitContain {
		// The image itself obeys the no-upscale rule; the canvas is the box
		// that was asked for, because a caller who says contain wants that
		// exact shape to lay out against.
		return plan{crop: full, draw: out, canvas: image.Pt(max(p.W, out.X), max(p.H, out.Y))}
	}
	return plan{crop: full, draw: out, canvas: out}
}

func atLeast1(v float64) int {
	return max(1, int(math.Round(v)))
}
