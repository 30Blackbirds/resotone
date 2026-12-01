package imagevariant

import (
	"bytes"
	"image"
)

// DisplaySize returns an image's width and height as it is shown, from its
// header alone. For a JPEG whose EXIF orientation turns it a quarter turn,
// that is the stored size with the axes swapped: a portrait phone photo is
// often stored landscape. Transform returns variants in display orientation,
// so a size recorded any other way would make the srcset hint offer widths
// the server does not return, and a page reserve the wrong box for the image.
//
// The rotation property of an AVIF (irot) is not read here: the decoder does
// not expose it and it is rare outside converted HEIC photos, so a rotated
// AVIF is recorded at its stored size, while its variants are turned.
func DisplaySize(data []byte, mediaType string) (w, h int, ok bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, false
	}
	w, h = cfg.Width, cfg.Height
	if mediaType == "image/jpeg" && swapsAxes(jpegOrientation(data)) {
		w, h = h, w
	}
	return w, h, true
}
