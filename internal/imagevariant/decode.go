package imagevariant

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"

	"github.com/gen2brain/avif"
	"golang.org/x/image/webp"
)

// MaxSourcePixels is the largest source, in pixels, that will be decoded.
//
// A decoded image costs memory by its pixel count, not its file size: a few
// kilobytes of PNG can declare a hundred thousand pixels a side. The header is
// read first and anything above this limit is refused before a single pixel is
// allocated. 50 million covers a 48-megapixel phone photo.
const MaxSourcePixels = 50_000_000

// ErrTooLarge marks a source whose pixel count is over MaxSourcePixels.
var ErrTooLarge = errors.New("image has too many pixels to transform")

// ErrNotImage marks bytes that are not an image this package can read.
var ErrNotImage = errors.New("not a transformable image")

// SourceFormat maps the media type of stored bytes to the format a variant of
// them keeps when the request names none. ok is false for anything that cannot
// be transformed.
//
// A GIF becomes a PNG: variants are stills (see Transform), and PNG is the
// lossless still format every client reads.
func SourceFormat(mediaType string) (f Format, ok bool) {
	switch mediaType {
	case "image/jpeg":
		return FormatJPEG, true
	case "image/png", "image/gif":
		return FormatPNG, true
	case "image/webp":
		return FormatWebP, true
	case "image/avif":
		return FormatAVIF, true
	default:
		return "", false
	}
}

// decode reads the header, enforces the pixel limit, then decodes.
func decode(data []byte, mediaType string) (image.Image, error) {
	var (
		config func() (image.Config, error)
		full   func() (image.Image, error)
	)
	r := func() *bytes.Reader { return bytes.NewReader(data) }
	switch mediaType {
	case "image/jpeg":
		config = func() (image.Config, error) { return jpeg.DecodeConfig(r()) }
		full = func() (image.Image, error) { return jpeg.Decode(r()) }
	case "image/png":
		config = func() (image.Config, error) { return png.DecodeConfig(r()) }
		full = func() (image.Image, error) { return png.Decode(r()) }
	case "image/gif":
		config = func() (image.Config, error) { return gif.DecodeConfig(r()) }
		// gif.Decode reads the first frame only, which is the documented
		// behavior for an animated source.
		full = func() (image.Image, error) { return gif.Decode(r()) }
	case "image/webp":
		config = func() (image.Config, error) { return webp.DecodeConfig(r()) }
		full = func() (image.Image, error) {
			img, err := webp.Decode(r())
			if err != nil {
				return nil, err
			}
			return webpToRGB(img), nil
		}
	case "image/avif":
		config = func() (image.Config, error) { return avif.DecodeConfig(r()) }
		// AutoRotate applies the file's own rotation and mirror (irot,
		// imir), as jpegOrientation does for a JPEG's EXIF tag.
		full = func() (image.Image, error) { return avif.Decode(r(), avif.Options{AutoRotate: true}) }
	default:
		return nil, ErrNotImage
	}

	cfg, err := config()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxSourcePixels {
		return nil, ErrTooLarge
	}
	img, err := full()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotImage, err)
	}
	return img, nil
}

// webpToRGB converts the planes of a lossy WebP to RGB with the right matrix.
//
// The decoder hands back image.YCbCr, and Go converts that type to RGB as
// full-range JPEG color. WebP stores limited-range BT.601 (luma 16..235), so
// the default conversion lifts the blacks and dulls the whites. Measured on a
// 1200x900 photo against the reference decoder: 29.6 dB with Go's conversion,
// which is a visibly washed-out picture. A lossless WebP arrives as NRGBA and
// is passed through untouched.
func webpToRGB(img image.Image) image.Image {
	switch src := img.(type) {
	case *image.YCbCr:
		dst := image.NewRGBA(src.Rect)
		limitedRangeToRGBA(dst, src, nil)
		return dst
	case *image.NYCbCrA:
		dst := image.NewNRGBA(src.Rect)
		limitedRangeToRGBA(nil, &src.YCbCr, func(x, y int, r, g, b uint8) {
			o := dst.PixOffset(x, y)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2] = r, g, b
			dst.Pix[o+3] = src.A[src.AOffset(x, y)]
		})
		return dst
	default:
		return img
	}
}

func limitedRangeToRGBA(dst *image.RGBA, src *image.YCbCr, set func(x, y int, r, g, b uint8)) {
	b := src.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			yy := 298 * (int(src.Y[src.YOffset(x, y)]) - 16)
			co := src.COffset(x, y)
			cb, cr := int(src.Cb[co])-128, int(src.Cr[co])-128
			r8 := clamp8((yy + 409*cr + 128) >> 8)
			g8 := clamp8((yy - 100*cb - 208*cr + 128) >> 8)
			b8 := clamp8((yy + 516*cb + 128) >> 8)
			if set != nil {
				set(x, y, r8, g8, b8)
				continue
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = r8, g8, b8, 0xFF
		}
	}
}

func clamp8(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// scalable returns img in a pixel layout the scaler has a fast path for. Other
// layouts (paletted, 16-bit, CMYK) are copied to RGBA once: the scaler's
// generic path calls a method per pixel per tap and is many times slower.
func scalable(img image.Image) image.Image {
	switch img.(type) {
	case *image.YCbCr, *image.RGBA, *image.NRGBA, *image.Gray:
		return img
	}
	b := img.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, img, b.Min, draw.Src)
	return dst
}
