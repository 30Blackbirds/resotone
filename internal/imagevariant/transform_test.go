package imagevariant

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/gen2brain/webp"
)

func TestTransformEveryOutputFormat(t *testing.T) {
	src := pngBytes(t, quadrants(320, 240))
	for _, f := range []Format{FormatJPEG, FormatPNG, FormatWebP, FormatAVIF} {
		out, err := Transform(src, "image/png", Params{W: 160, Fit: FitInside}, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		img := decodeAny(t, out, f)
		if got := img.Bounds().Size(); got != image.Pt(160, 120) {
			t.Errorf("%s: size %v, want 160x120", f, got)
		}
		// One probe per quadrant, well away from the edges where lossy
		// encoders ring.
		for _, pr := range []struct {
			x, y int
			c    color.RGBA
		}{{40, 30, red}, {120, 30, green}, {40, 90, blue}, {120, 90, white}} {
			if !near(img, pr.x, pr.y, pr.c, 12) {
				t.Errorf("%s: pixel (%d,%d) = %v, want about %v", f, pr.x, pr.y, img.At(pr.x, pr.y), pr.c)
			}
		}
	}
}

func TestTransformEverySourceFormat(t *testing.T) {
	q := quadrants(200, 100)
	var wb bytes.Buffer
	if err := webp.Encode(&wb, q, webp.Options{Lossless: true}); err != nil {
		t.Fatal(err)
	}
	sources := map[string][]byte{
		"image/png":  pngBytes(t, q),
		"image/jpeg": jpegBytes(t, q),
		"image/webp": wb.Bytes(),
		"image/gif":  animatedGIF(t),
	}
	for mediaType, data := range sources {
		out, err := Transform(data, mediaType, Params{W: 160, H: 160, Fit: FitCover}, FormatPNG)
		if err != nil {
			t.Errorf("%s: %v", mediaType, err)
			continue
		}
		img := decodeAny(t, out, FormatPNG)
		want := image.Pt(100, 100) // the box shrinks to what a 200x100 source can fill
		if mediaType == "image/gif" {
			want = image.Pt(30, 30)
		}
		if got := img.Bounds().Size(); got != want {
			t.Errorf("%s: size %v, want %v", mediaType, got, want)
		}
	}
}

// An animated GIF yields a still of its FIRST frame. The fixture's first frame
// is red and its second blue, so a result that picked another frame, or blended
// them, is not red.
func TestTransformAnimatedGIFIsTheFirstFrame(t *testing.T) {
	out, err := Transform(animatedGIF(t), "image/gif", Params{Format: FormatPNG}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeAny(t, out, FormatPNG)
	if !near(img, 20, 15, red, 0) {
		t.Errorf("pixel = %v, want the red first frame", img.At(20, 15))
	}
}

// A lossy WebP source must come out with the colors it went in with. The
// decoder returns limited-range planes that Go would convert as full-range,
// which turns black into dark grey (16,16,16) and white into (235,235,235).
// Verified by mutation: with webpToRGB replaced by the identity this test fails
// on the black patch.
func TestTransformLossyWebPKeepsItsColours(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := black
			if x >= 32 {
				c = white
			}
			src.SetRGBA(x, y, c)
		}
	}
	var wb bytes.Buffer
	if err := webp.Encode(&wb, src, webp.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	out, err := Transform(wb.Bytes(), "image/webp", Params{Format: FormatPNG}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeAny(t, out, FormatPNG)
	if !near(img, 8, 32, black, 4) {
		t.Errorf("black patch = %v", img.At(8, 32))
	}
	if !near(img, 56, 32, white, 4) {
		t.Errorf("white patch = %v", img.At(56, 32))
	}
}

func TestTransformLossyWebPWithAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			}
		}
	}
	var wb bytes.Buffer
	if err := webp.Encode(&wb, src, webp.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	out, err := Transform(wb.Bytes(), "image/webp", Params{Format: FormatPNG}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeAny(t, out, FormatPNG)
	if !near(img, 8, 32, red, 6) {
		t.Errorf("opaque half = %v", img.At(8, 32))
	}
	if _, _, _, a := img.At(56, 32).RGBA(); a != 0 {
		t.Errorf("transparent half has alpha %d", a)
	}
}

// The fixture is stored as the sensor saw it and tagged with how to turn it.
// For each tag the test states where the stored RED corner must end up on
// screen. A variant that ignores the tag leaves red top-left in every case.
func TestTransformAppliesEXIFOrientation(t *testing.T) {
	stored := jpegBytes(t, quadrants(200, 100))
	type corner struct{ right, bottom bool }
	cases := map[uint16]struct {
		size image.Point
		red  corner
	}{
		1: {image.Pt(200, 100), corner{false, false}},
		2: {image.Pt(200, 100), corner{true, false}},
		3: {image.Pt(200, 100), corner{true, true}},
		4: {image.Pt(200, 100), corner{false, true}},
		5: {image.Pt(100, 200), corner{false, false}},
		6: {image.Pt(100, 200), corner{true, false}},
		7: {image.Pt(100, 200), corner{true, true}},
		8: {image.Pt(100, 200), corner{false, true}},
	}
	for o, want := range cases {
		out, err := Transform(withOrientation(stored, o), "image/jpeg", Params{Format: FormatPNG}, FormatPNG)
		if err != nil {
			t.Fatalf("orientation %d: %v", o, err)
		}
		img := decodeAny(t, out, FormatPNG)
		if img.Bounds().Size() != want.size {
			t.Errorf("orientation %d: size %v, want %v", o, img.Bounds().Size(), want.size)
			continue
		}
		x, y := want.size.X/4, want.size.Y/4
		if want.red.right {
			x = want.size.X * 3 / 4
		}
		if want.red.bottom {
			y = want.size.Y * 3 / 4
		}
		if !near(img, x, y, red, 12) {
			t.Errorf("orientation %d: (%d,%d) = %v, want red", o, x, y, img.At(x, y))
		}
	}
}

// Orientation 6 and 5 are told apart by where GREEN lands, which the red-only
// table above cannot see: a transposition and a rotation both keep red in a
// corner of the same column.
func TestTransformTellsRotationFromTransposition(t *testing.T) {
	stored := jpegBytes(t, quadrants(200, 100))
	probe := func(o uint16) image.Image {
		out, err := Transform(withOrientation(stored, o), "image/jpeg", Params{Format: FormatPNG}, FormatPNG)
		if err != nil {
			t.Fatal(err)
		}
		return decodeAny(t, out, FormatPNG)
	}
	// 6 = quarter turn clockwise: stored top-right (green) goes bottom-right.
	if img := probe(6); !near(img, 75, 150, green, 12) {
		t.Errorf("orientation 6: bottom-right = %v, want green", img.At(75, 150))
	}
	// 5 = transpose: stored top-right (green) goes bottom-left.
	if img := probe(5); !near(img, 25, 150, green, 12) {
		t.Errorf("orientation 5: bottom-left = %v, want green", img.At(25, 150))
	}
}

// A crop of a rotated photo must be planned on the picture as displayed. The
// fixture displays as 100 wide by 200 tall; a cover crop to a landscape box has
// to cut top and bottom of THAT, and still show red on the right half.
func TestTransformCropsInDisplayOrientation(t *testing.T) {
	src := withOrientation(jpegBytes(t, quadrants(200, 100)), 6)
	out, err := Transform(src, "image/jpeg", Params{W: 160, H: 160, Fit: FitCover}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeAny(t, out, FormatPNG)
	if got := img.Bounds().Size(); got != image.Pt(100, 100) {
		t.Fatalf("size %v, want 100x100", got)
	}
	// Displayed: blue|red on top, white|green below. The center square keeps
	// the lower half of the top row and the upper half of the bottom row.
	for _, pr := range []struct {
		x, y int
		c    color.RGBA
	}{{25, 20, blue}, {75, 20, red}, {25, 80, white}, {75, 80, green}} {
		if !near(img, pr.x, pr.y, pr.c, 12) {
			t.Errorf("(%d,%d) = %v, want %v", pr.x, pr.y, img.At(pr.x, pr.y), pr.c)
		}
	}
}

// The uploaded file carries an EXIF block; no variant may. The orientation tag
// is the smallest piece of EXIF there is, so its absence stands for the rest.
func TestTransformStripsMetadata(t *testing.T) {
	src := withOrientation(jpegBytes(t, quadrants(200, 100)), 6)
	if !bytes.Contains(src, []byte("Exif\x00\x00")) {
		t.Fatal("fixture has no EXIF block: the test would pass for the wrong reason")
	}
	for _, f := range []Format{FormatJPEG, FormatPNG, FormatWebP, FormatAVIF} {
		out, err := Transform(src, "image/jpeg", Params{W: 160, Fit: FitInside}, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("EXIF")) {
			t.Errorf("%s: variant still carries an EXIF block", f)
		}
	}
}

// A format conversion with no size names neither axis; the result still obeys
// the per-format limit. The same source as PNG gets the general limit.
func TestTransformCapsTheLongestSidePerFormat(t *testing.T) {
	src := pngBytes(t, quadrants(3000, 1000))
	for f, want := range map[Format]image.Point{
		FormatAVIF: image.Pt(MaxAVIFSide, MaxAVIFSide/3),
		FormatPNG:  image.Pt(MaxOutputSide, MaxOutputSide/3),
	} {
		out, err := Transform(src, "image/png", Params{Format: f}, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if got := decodeAny(t, out, f).Bounds().Size(); got != want {
			t.Errorf("%s: %v, want %v", f, got, want)
		}
	}
}

func TestTransformFlattensTransparencyForJPEG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64)) // fully transparent
	out, err := Transform(pngBytes(t, src), "image/png", Params{Format: FormatJPEG}, FormatJPEG)
	if err != nil {
		t.Fatal(err)
	}
	if img := decodeAny(t, out, FormatJPEG); !near(img, 32, 32, white, 4) {
		t.Errorf("transparent pixel became %v in a JPEG, want white", img.At(32, 32))
	}
}

func TestTransformContainPadsWithTransparency(t *testing.T) {
	out, err := Transform(pngBytes(t, quadrants(400, 200)), "image/png",
		Params{W: 160, H: 160, Fit: FitContain}, FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeAny(t, out, FormatPNG)
	if got := img.Bounds().Size(); got != image.Pt(160, 160) {
		t.Fatalf("size %v", got)
	}
	if _, _, _, a := img.At(80, 10).RGBA(); a != 0 {
		t.Errorf("padding above the picture has alpha %d, want 0", a)
	}
	if !near(img, 40, 60, red, 12) {
		t.Errorf("picture area = %v, want red", img.At(40, 60))
	}
}

func TestTransformQualityChangesTheBytes(t *testing.T) {
	// A gradient with noise-like structure, so quality has something to drop.
	src := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8((x * y) % 251), A: 255}) //nolint:gosec // test pattern, wraps on purpose
		}
	}
	data := pngBytes(t, src)
	for _, f := range []Format{FormatJPEG, FormatWebP, FormatAVIF} {
		low, err := Transform(data, "image/png", Params{Quality: 30}, f)
		if err != nil {
			t.Fatal(err)
		}
		high, err := Transform(data, "image/png", Params{Quality: 90}, f)
		if err != nil {
			t.Fatal(err)
		}
		if len(low) >= len(high) {
			t.Errorf("%s: q=30 is %d bytes, q=90 is %d: quality is not reaching the encoder", f, len(low), len(high))
		}
	}
}

// hugePNG is a valid PNG header that DECLARES w×h pixels and carries none. It
// is 33 bytes long whatever it claims.
func hugePNG(w, h uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6 // 8-bit RGBA
	chunk := append([]byte("IHDR"), ihdr...)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, 13)
	out = append(out, chunk...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
}

// The pixel limit is checked on the declared size, before anything is decoded.
// The positive control is the same header one pixel-row under the limit: it
// must get PAST the guard (and then fail as a truncated file), which shows the
// refusal above comes from the limit and not from the fixture being broken.
func TestTransformRefusesADecompressionBomb(t *testing.T) {
	_, err := Transform(hugePNG(60000, 60000), "image/png", Params{W: 160, Fit: FitInside}, FormatPNG)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("3.6 gigapixel header: err = %v, want ErrTooLarge", err)
	}
	_, err = Transform(hugePNG(7072, 7072), "image/png", Params{W: 160, Fit: FitInside}, FormatPNG)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("just over the limit: err = %v, want ErrTooLarge", err)
	}
	_, err = Transform(hugePNG(100, 100), "image/png", Params{W: 160, Fit: FitInside}, FormatPNG)
	if errors.Is(err, ErrTooLarge) || !errors.Is(err, ErrNotImage) {
		t.Fatalf("control under the limit: err = %v, want ErrNotImage from the decoder", err)
	}
}

func TestTransformRefusesWhatIsNotAnImage(t *testing.T) {
	for name, c := range map[string]struct {
		data      []byte
		mediaType string
	}{
		"a pdf":            {[]byte("%PDF-1.7"), "application/pdf"},
		"garbage as jpeg":  {[]byte("not a jpeg at all"), "image/jpeg"},
		"truncated png":    {pngBytes(t, quadrants(64, 64))[:40], "image/png"},
		"empty":            {nil, "image/png"},
		"png named a jpeg": {pngBytes(t, quadrants(64, 64)), "image/jpeg"},
	} {
		if _, err := Transform(c.data, c.mediaType, Params{W: 160, Fit: FitInside}, FormatPNG); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s: err = %v, want ErrNotImage", name, err)
		}
	}
	if _, err := Transform(pngBytes(t, quadrants(8, 8)), "image/png", Params{}, FormatAuto); err == nil {
		t.Error("an unresolved format was encoded")
	}
}

func TestSourceFormat(t *testing.T) {
	for mediaType, want := range map[string]Format{
		"image/jpeg": FormatJPEG, "image/png": FormatPNG, "image/gif": FormatPNG, "image/webp": FormatWebP,
	} {
		if got, ok := SourceFormat(mediaType); !ok || got != want {
			t.Errorf("%s: %q %v", mediaType, got, ok)
		}
	}
	for _, mediaType := range []string{"application/pdf", "application/zip", "audio/mpeg", "image/svg+xml", ""} {
		if _, ok := SourceFormat(mediaType); ok {
			t.Errorf("%q is reported as transformable", mediaType)
		}
	}
}

func TestJPEGOrientationSurvivesHostileInput(t *testing.T) {
	good := withOrientation(jpegBytes(t, quadrants(16, 16)), 6)
	if got := jpegOrientation(good); got != 6 {
		t.Fatalf("control: orientation %d, want 6", got)
	}
	// Every prefix of a valid file, and the file with each of its first bytes
	// flipped: none may panic, and none may report a value outside 1..8.
	for i := 0; i < len(good) && i < 80; i++ {
		for _, data := range [][]byte{good[:i], flip(good, i)} {
			if got := jpegOrientation(data); got < 1 || got > 8 {
				t.Fatalf("byte %d: orientation %d", i, got)
			}
		}
	}
	little := append([]byte{}, good...)
	// Rewrite the TIFF block as little-endian: header at offset 12.
	copy(little[12:], []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 0x01, 3, 0, 1, 0, 0, 0, 6, 0})
	if got := jpegOrientation(little); got != 6 {
		t.Errorf("little-endian EXIF: orientation %d, want 6", got)
	}
}

func flip(b []byte, i int) []byte {
	out := append([]byte{}, b...)
	out[i] ^= 0xFF
	return out
}

// The Linux build of the published image must carry the nodynamic tag; see the
// package comment for what happens without it.
func TestDockerfileBuildsWithoutDynamicLoading(t *testing.T) {
	raw, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	builds := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "go build") && strings.Contains(line, "RUN") {
			builds++
			if !strings.Contains(line, "-tags nodynamic") {
				t.Errorf("Dockerfile builds without -tags nodynamic: %s", strings.TrimSpace(line))
			}
		}
	}
	if builds == 0 {
		t.Fatal("found no `go build` line in the Dockerfile: this test is reading the wrong thing")
	}
}
