package media

import (
	"errors"
	"net/http"
	"sort"
	"strings"
)

// ErrUnsupportedType is returned when an upload's CONTENT is not an allowed
// type. What the client claims (Content-Type, file extension) is never trusted:
// an SVG or HTML file with a script, stored with its claimed type, would run on
// the media origin (riff KH-1011).
var ErrUnsupportedType = errors.New("media: unsupported file type")

// allowedTypes maps a sniffed MIME type to the extension the storage key gets.
//
// Measured with http.DetectContentType on go1.25.13 before choosing:
//   - an SVG with <script> sniffs as "text/plain", with an <?xml?> head as
//     "text/xml"; HTML with a UTF-8 BOM, or with text before its first tag, also
//     sniffs as "text/plain". So no text/* type is allowed: each of them would
//     let script-carrying markup in under an innocent name.
//   - MP4 and AVIF are not recognized at all. MP4 is not listed rather than
//     accepted as application/octet-stream: video goes through the video
//     plugin (Vimeo), not asset upload. AVIF is recognized by isStillAVIF.
//
// SVG stays refused, whatever it contains. docs/images.md says why and what a
// sanitizing path would need.
var allowedTypes = map[string]string{
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/gif":       ".gif",
	"image/webp":      ".webp",
	"image/avif":      ".avif",
	"application/pdf": ".pdf",
	"application/zip": ".zip",
	"audio/mpeg":      ".mp3",
}

// DetectType returns the MIME type of data, judged from its bytes, and the
// canonical extension for it — or ErrUnsupportedType.
func DetectType(data []byte) (mime, ext string, err error) {
	if isStillAVIF(data) {
		return "image/avif", allowedTypes["image/avif"], nil
	}
	sniffed := http.DetectContentType(data)
	if i := strings.IndexByte(sniffed, ';'); i >= 0 {
		sniffed = sniffed[:i]
	}
	ext, ok := allowedTypes[sniffed]
	if !ok {
		return "", "", ErrUnsupportedType
	}
	return sniffed, ext, nil
}

// isStillAVIF reports whether data starts like a still AVIF image: an ISO
// BMFF file whose first box is `ftyp` with major brand `avif`. An image
// sequence (major brand `avis`) is not accepted: a variant of it would be its
// first frame, silently stopping the animation, and the delivered original
// would play in some browsers and not others. The size field of the box is
// not checked. The decoder reads the rest, and a file that only looks like
// AVIF fails there, as a variant error, never as script: no browser runs a
// file served as image/avif.
func isStillAVIF(data []byte) bool {
	return len(data) >= 12 && string(data[4:8]) == "ftyp" && string(data[8:12]) == "avif"
}

// AllowedTypes lists the accepted MIME types, sorted, for error messages.
func AllowedTypes() []string {
	out := make([]string, 0, len(allowedTypes))
	for t := range allowedTypes {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}
