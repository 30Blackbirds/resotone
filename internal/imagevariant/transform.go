package imagevariant

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
)

// avifSpeed trades encode time for file size, 0 (slowest) to 10. Measured at 8
// on a 1200x900 photo: about 3 s of CPU and an 18 KB file at 45 dB. Lower
// speeds cost several times the CPU for a few percent of bytes, on a route
// anyone can call.
const avifSpeed = 8

// webpMethod is libwebp's effort setting, 0 to 6; 4 is its own default.
const webpMethod = 4

// Transform makes one variant of an image.
//
// mediaType is the type of data as sniffed from its bytes by the caller, and
// out is a concrete encoding from Params.Resolve.
//
// What it guarantees about the result:
//   - no metadata. The picture is decoded to pixels and encoded from pixels, so
//     EXIF (including GPS position and camera serial), ICC profiles and comments
//     are gone. The EXIF orientation of a JPEG is applied to the pixels first.
//   - a still. An animated GIF yields its first frame; the untransformed URL is
//     the way to serve the animation.
//   - never larger than the source unless p.Upscale.
func Transform(data []byte, mediaType string, p Params, out Format) ([]byte, error) {
	src, err := decode(data, mediaType)
	if err != nil {
		return nil, err
	}
	orientation := 1
	if mediaType == "image/jpeg" {
		orientation = jpegOrientation(data)
	}

	// Plan in display orientation, then carry the plan back to the stored
	// orientation so that the full-size source is scaled exactly once and only
	// the small result is turned. A centered crop stays centered under every one
	// of the eight orientations, so carrying it back is a swap of the axes.
	sb := src.Bounds()
	dispW, dispH := sb.Dx(), sb.Dy()
	if swapsAxes(orientation) {
		dispW, dispH = dispH, dispW
	}
	limit := MaxOutputSide
	if out == FormatAVIF {
		limit = MaxAVIFSide
	}
	pl := layout(dispW, dispH, p, limit)
	crop, drawSize := pl.crop, pl.draw
	if swapsAxes(orientation) {
		crop = image.Rect(crop.Min.Y, crop.Min.X, crop.Max.Y, crop.Max.X)
		drawSize = image.Pt(drawSize.Y, drawSize.X)
	}
	crop = crop.Add(sb.Min)

	scaled := image.NewRGBA(image.Rect(0, 0, drawSize.X, drawSize.Y))
	if crop.Size() == drawSize {
		draw.Draw(scaled, scaled.Bounds(), src, crop.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), scalable(src), crop, xdraw.Src, nil)
	}
	scaled = orient(scaled, orientation)

	result := scaled
	if pl.canvas != pl.draw {
		// contain: center the picture on a transparent canvas of the box size.
		result = image.NewRGBA(image.Rect(0, 0, pl.canvas.X, pl.canvas.Y))
		at := image.Pt((pl.canvas.X-pl.draw.X)/2, (pl.canvas.Y-pl.draw.Y)/2)
		draw.Draw(result, scaled.Bounds().Add(at), scaled, image.Point{}, draw.Src)
	}
	return encode(result, out, p.Quality)
}

func encode(img *image.RGBA, out Format, quality int) ([]byte, error) {
	if quality == 0 {
		quality = defaultQuality(out)
	}
	var buf bytes.Buffer
	var err error
	switch out {
	case FormatJPEG:
		err = jpeg.Encode(&buf, onWhite(img), &jpeg.Options{Quality: quality})
	case FormatPNG:
		err = png.Encode(&buf, img)
	case FormatWebP:
		err = webp.Encode(&buf, img, webp.Options{Quality: quality, Method: webpMethod})
	case FormatAVIF:
		err = avif.Encode(&buf, img, avif.Options{Quality: quality, QualityAlpha: quality, Speed: avifSpeed})
	default:
		return nil, fmt.Errorf("imagevariant: no encoder for format %q", out)
	}
	if err != nil {
		return nil, fmt.Errorf("imagevariant: encode %s: %w", out, err)
	}
	return buf.Bytes(), nil
}

// onWhite flattens transparency onto white. JPEG has no alpha channel, and the
// encoder would otherwise write the color under a transparent pixel — usually
// black — where a page shows its own background.
func onWhite(img *image.RGBA) *image.RGBA {
	if img.Opaque() {
		return img
	}
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)
	return dst
}
