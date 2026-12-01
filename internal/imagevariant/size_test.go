package imagevariant

import (
	"bytes"
	"errors"
	"image/color"
	"testing"

	"github.com/gen2brain/avif"
)

// The size recorded at upload is the size Transform treats as the source: a
// quarter-turn EXIF orientation swaps the axes, the other orientations and
// every other format keep the stored size, and bytes that are not an image
// have none.
func TestDisplaySizeFollowsTheOrientation(t *testing.T) {
	jpg := jpegBytes(t, quadrants(40, 20))
	var a bytes.Buffer
	if err := avif.Encode(&a, quadrants(40, 20), avif.Options{Quality: 60, Speed: 10}); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data   []byte
		mime   string
		w, h   int
		wantOK bool
	}{
		"JPEG, no tag":      {jpg, "image/jpeg", 40, 20, true},
		"JPEG, upside down": {withOrientation(jpg, 3), "image/jpeg", 40, 20, true},
		"JPEG, turned (6)":  {withOrientation(jpg, 6), "image/jpeg", 20, 40, true},
		"JPEG, turned (8)":  {withOrientation(jpg, 8), "image/jpeg", 20, 40, true},
		"PNG":               {pngBytes(t, quadrants(40, 20)), "image/png", 40, 20, true},
		"AVIF":              {a.Bytes(), "image/avif", 40, 20, true},
		"not an image":      {[]byte("%PDF-1.4"), "application/pdf", 0, 0, false},
		"tagged, but a PNG": {pngBytes(t, quadrants(40, 20)), "image/jpeg", 40, 20, true},
	} {
		w, h, ok := DisplaySize(c.data, c.mime)
		if w != c.w || h != c.h || ok != c.wantOK {
			t.Errorf("%s: %d x %d, %v; want %d x %d, %v", name, w, h, ok, c.w, c.h, c.wantOK)
		}
	}

	// And it is the size of the variant Transform makes at full width.
	turned := withOrientation(jpg, 6)
	w, h, _ := DisplaySize(turned, "image/jpeg")
	out, err := Transform(turned, "image/jpeg", Params{W: w}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeAny(t, out, FormatPNG).Bounds().Size(); got.X != w || got.Y != h {
		t.Errorf("variant at the recorded width is %v, recorded %d x %d", got, w, h)
	}
}

// An AVIF source is decoded the right way up, colors intact, and its header
// is checked against the pixel limit before any pixel is decoded.
func TestTransformReadsAnAVIFSource(t *testing.T) {
	var a bytes.Buffer
	if err := avif.Encode(&a, quadrants(320, 240), avif.Options{Quality: 90, Speed: 10}); err != nil {
		t.Fatal(err)
	}
	out, err := Transform(a.Bytes(), "image/avif", Params{W: 160}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeAny(t, out, FormatPNG)
	if got := img.Bounds().Size(); got.X != 160 || got.Y != 120 {
		t.Fatalf("size %v, want 160 x 120", got)
	}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{{20, 20, red}, {140, 20, green}, {20, 100, blue}, {140, 100, white}} {
		if !near(img, c.x, c.y, c.want, 24) {
			t.Errorf("(%d,%d) = %v, want %v", c.x, c.y, img.At(c.x, c.y), c.want)
		}
	}
	if _, err := Transform([]byte("\x00\x00\x00\x18ftypavif"), "image/avif", Params{W: 160}, FormatPNG); !errors.Is(err, ErrNotImage) {
		t.Errorf("a broken AVIF: %v, want ErrNotImage", err)
	}
}
