package imagevariant

import (
	"image"
	"testing"
)

func TestLayout(t *testing.T) {
	cases := []struct {
		name   string
		sw, sh int
		p      Params
		crop   image.Rectangle
		draw   image.Point
		canvas image.Point
	}{
		{
			"no size keeps the source", 2000, 1500,
			Params{},
			image.Rect(0, 0, 2000, 1500), image.Pt(2000, 1500), image.Pt(2000, 1500),
		},
		{
			"width only", 4000, 3000,
			Params{W: 1200, Fit: FitInside},
			image.Rect(0, 0, 4000, 3000), image.Pt(1200, 900), image.Pt(1200, 900),
		},
		{
			"height only", 4000, 3000,
			Params{H: 900, Fit: FitInside},
			image.Rect(0, 0, 4000, 3000), image.Pt(1200, 900), image.Pt(1200, 900),
		},
		{
			"inside a box takes the tighter axis", 4000, 3000,
			Params{W: 1200, H: 400, Fit: FitInside},
			image.Rect(0, 0, 4000, 3000), image.Pt(533, 400), image.Pt(533, 400),
		},
		{
			"inside never enlarges", 300, 200,
			Params{W: 1200, Fit: FitInside},
			image.Rect(0, 0, 300, 200), image.Pt(300, 200), image.Pt(300, 200),
		},
		{
			"inside enlarges when asked", 300, 200,
			Params{W: 1200, Fit: FitInside, Upscale: true},
			image.Rect(0, 0, 300, 200), image.Pt(1200, 800), image.Pt(1200, 800),
		},
		{
			"square cover crops the sides of a landscape", 4000, 3000,
			Params{W: 400, H: 400, Fit: FitCover},
			image.Rect(500, 0, 3500, 3000), image.Pt(400, 400), image.Pt(400, 400),
		},
		{
			"hero cover crops top and bottom", 4000, 3000,
			Params{W: 1400, H: 800, Fit: FitCover},
			image.Rect(0, 357, 4000, 2643), image.Pt(1400, 800), image.Pt(1400, 800),
		},
		{
			"cover of a small source keeps the shape, not the size", 300, 200,
			Params{W: 400, H: 400, Fit: FitCover},
			image.Rect(50, 0, 250, 200), image.Pt(200, 200), image.Pt(200, 200),
		},
		{
			"cover enlarges when asked", 300, 200,
			Params{W: 400, H: 400, Fit: FitCover, Upscale: true},
			image.Rect(50, 0, 250, 200), image.Pt(400, 400), image.Pt(400, 400),
		},
		{
			"contain pads to the box", 4000, 3000,
			Params{W: 400, H: 400, Fit: FitContain},
			image.Rect(0, 0, 4000, 3000), image.Pt(400, 300), image.Pt(400, 400),
		},
		{
			"contain pads a small source without enlarging it", 300, 200,
			Params{W: 400, H: 400, Fit: FitContain},
			image.Rect(0, 0, 300, 200), image.Pt(300, 200), image.Pt(400, 400),
		},
		{
			"a format conversion of a large source is brought inside the limit", 4000, 3000,
			Params{},
			image.Rect(0, 0, 4000, 3000), image.Pt(2400, 1800), image.Pt(2400, 1800),
		},
		{
			"one named axis cannot push the other past the limit", 7, 5000,
			Params{W: 160, Fit: FitInside, Upscale: true},
			image.Rect(0, 0, 7, 5000), image.Pt(3, 2400), image.Pt(3, 2400),
		},
		{
			"a sliver never rounds to zero", 4000, 2,
			Params{W: 160, Fit: FitInside},
			image.Rect(0, 0, 4000, 2), image.Pt(160, 1), image.Pt(160, 1),
		},
	}
	for _, c := range cases {
		got := layout(c.sw, c.sh, c.p, MaxOutputSide)
		if got.crop != c.crop || got.draw != c.draw || got.canvas != c.canvas {
			t.Errorf("%s:\n got crop=%v draw=%v canvas=%v\nwant crop=%v draw=%v canvas=%v",
				c.name, got.crop, got.draw, got.canvas, c.crop, c.draw, c.canvas)
		}
	}
}

// Whatever is asked, the plan must stay inside the source and inside the
// largest allowed size. This is the property the output-size bound rests on.
func TestLayoutIsBounded(t *testing.T) {
	if got := AllowedSizes[len(AllowedSizes)-1]; got != MaxOutputSide {
		t.Fatalf("MaxOutputSide is %d but the largest allowed size is %d", MaxOutputSide, got)
	}
	sources := []image.Point{{1, 1}, {7, 5000}, {5000, 7}, {300, 200}, {4000, 3000}, {7071, 7071}}
	for _, s := range sources {
		for _, w := range append([]int{0}, AllowedSizes...) {
			for _, h := range append([]int{0}, AllowedSizes...) {
				for _, fit := range []Fit{FitInside, FitCover, FitContain} {
					if c := layout(s.X, s.Y, Params{W: w, H: h, Fit: FitInside, Upscale: true}, MaxAVIFSide).canvas; c.X > MaxAVIFSide || c.Y > MaxAVIFSide {
						t.Fatalf("%v w=%d h=%d: avif limit not applied", s, w, h)
					}
					for _, up := range []bool{false, true} {
						if (fit != FitInside) && (w == 0 || h == 0) {
							continue
						}
						p := Params{W: w, H: h, Fit: fit, Upscale: up}
						pl := layout(s.X, s.Y, p, MaxOutputSide)
						if !pl.crop.In(image.Rect(0, 0, s.X, s.Y)) || pl.crop.Empty() {
							t.Fatalf("%v %+v: crop %v leaves the source", s, p, pl.crop)
						}
						if pl.draw.X < 1 || pl.draw.Y < 1 {
							t.Fatalf("%v %+v: empty result %v", s, p, pl.draw)
						}
						if pl.canvas.X > MaxOutputSide || pl.canvas.Y > MaxOutputSide {
							t.Fatalf("%v %+v: canvas %v over the limit", s, p, pl.canvas)
						}
						if pl.draw.X > pl.canvas.X || pl.draw.Y > pl.canvas.Y {
							t.Fatalf("%v %+v: picture %v larger than its canvas %v", s, p, pl.draw, pl.canvas)
						}
						if !up && (pl.draw.X > s.X || pl.draw.Y > s.Y) {
							t.Fatalf("%v %+v: enlarged to %v without up", s, p, pl.draw)
						}
					}
				}
			}
		}
	}
}
