package imagevariant

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
)

// quadrants paints four flat colors, one per corner, so a test can tell which
// way up a result is and which part of the source survived a crop:
//
//	red   | green
//	------+------
//	blue  | white
func quadrants(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{A: 255}
			switch {
			case x < w/2 && y < h/2:
				c.R = 255
			case x >= w/2 && y < h/2:
				c.G = 255
			case x < w/2:
				c.B = 255
			default:
				c.R, c.G, c.B = 255, 255, 255
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withOrientation splices an EXIF APP1 segment carrying one orientation tag
// into a JPEG, directly after the SOI marker.
func withOrientation(jpg []byte, orientation uint16) []byte {
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1}
	entry := make([]byte, 12)
	binary.BigEndian.PutUint16(entry[0:], 0x0112)
	binary.BigEndian.PutUint16(entry[2:], 3)
	binary.BigEndian.PutUint32(entry[4:], 1)
	binary.BigEndian.PutUint16(entry[8:], orientation)
	tiff = append(tiff, entry...)
	tiff = append(tiff, 0, 0, 0, 0)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	// The segment length counts its own two bytes. The payload is 32 bytes, so
	// the length fits in the low byte.
	seg := []byte{0xFF, 0xE1, 0, 0}
	seg[3] = byte((len(payload) + 2) & 0xFF)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, jpg[2:]...)
}

// decodeAny decodes a variant by its format, with the reference decoder for
// that format rather than this package's own, so a color bug here cannot hide
// behind the same bug in the check.
func decodeAny(t *testing.T, data []byte, f Format) image.Image {
	t.Helper()
	var (
		img image.Image
		err error
	)
	switch f {
	case FormatJPEG:
		img, err = jpeg.Decode(bytes.NewReader(data))
	case FormatPNG:
		img, err = png.Decode(bytes.NewReader(data))
	case FormatWebP:
		img, err = webp.Decode(bytes.NewReader(data))
		if err == nil {
			img = limitedRangeReference(img)
		}
	case FormatAVIF:
		img, err = avif.Decode(bytes.NewReader(data))
	default:
		t.Fatalf("no decoder for %q", f)
	}
	if err != nil {
		t.Fatalf("decode %s: %v", f, err)
	}
	return img
}

// near reports whether the pixel at (x,y) is within tol of want per channel.
func near(img image.Image, x, y int, want color.RGBA, tol int) bool {
	r, g, b, a := img.At(x, y).RGBA()
	if a == 0 {
		return want.A == 0
	}
	// un-premultiply
	r, g, b = r*0xFFFF/a, g*0xFFFF/a, b*0xFFFF/a
	d := func(got uint32, w uint8) bool {
		diff := int(got>>8) - int(w)
		return diff >= -tol && diff <= tol
	}
	return d(r, want.R) && d(g, want.G) && d(b, want.B) && d(a, want.A)
}

var (
	red   = color.RGBA{R: 255, A: 255}
	green = color.RGBA{G: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
	white = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black = color.RGBA{A: 255}
)

func animatedGIF(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	frame := func(idx uint8) *image.Paletted {
		p := image.NewPaletted(image.Rect(0, 0, 40, 30), pal)
		for i := range p.Pix {
			p.Pix[i] = idx
		}
		return p
	}
	var b bytes.Buffer
	err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{frame(0), frame(1)}, Delay: []int{10, 10}})
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// limitedRangeReference converts a lossy WebP decode to RGB with the BT.601
// limited-range matrix, written here in floating point on purpose: it is an
// independent second implementation of what webpToRGB does in integers, so a
// mistake in that function is not repeated by the check. Both Go WebP decoders
// hand back limited-range planes in Go's full-range YCbCr types (measured: a
// white pixel reads as 235,235,235), so a test that trusted their At() would
// fail on correct output, as the native dwebp decoder confirmed.
func limitedRangeReference(img image.Image) image.Image {
	var (
		ycc   *image.YCbCr
		alpha func(x, y int) uint8
	)
	switch v := img.(type) {
	case *image.YCbCr:
		ycc = v
		alpha = func(int, int) uint8 { return 255 }
	case *image.NYCbCrA:
		ycc = &v.YCbCr
		alpha = func(x, y int) uint8 { return v.A[v.AOffset(x, y)] }
	default:
		return img
	}
	out := image.NewNRGBA(ycc.Rect)
	c := func(f float64) uint8 {
		if f < 0 {
			return 0
		}
		if f > 255 {
			return 255
		}
		return uint8(f + 0.5)
	}
	for y := ycc.Rect.Min.Y; y < ycc.Rect.Max.Y; y++ {
		for x := ycc.Rect.Min.X; x < ycc.Rect.Max.X; x++ {
			yy := (float64(ycc.Y[ycc.YOffset(x, y)]) - 16) * 255 / 219
			o := ycc.COffset(x, y)
			cb := (float64(ycc.Cb[o]) - 128) * 255 / 224
			cr := (float64(ycc.Cr[o]) - 128) * 255 / 224
			out.SetNRGBA(x, y, color.NRGBA{
				R: c(yy + 1.402*cr),
				G: c(yy - 0.344136*cb - 0.714136*cr),
				B: c(yy + 1.772*cb),
				A: alpha(x, y),
			})
		}
	}
	return out
}
