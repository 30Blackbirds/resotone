package imagevariant

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Fit says how the image is placed in the requested box.
type Fit string

// The three placements.
const (
	// FitInside scales the image down until it fits inside the box and keeps
	// its aspect ratio. The result may be smaller than the box on one axis.
	FitInside Fit = "inside"
	// FitCover fills the box and crops what overflows, around the center.
	FitCover Fit = "cover"
	// FitContain fits the image inside the box like FitInside and then pads
	// it to exactly the box.
	FitContain Fit = "contain"
)

// Format names an output encoding.
type Format string

// The output encodings. FormatAuto and FormatSource are requests, not
// encodings: Resolve turns them into one of the other four.
const (
	FormatSource Format = ""
	FormatAuto   Format = "auto"
	FormatAVIF   Format = "avif"
	FormatWebP   Format = "webp"
	FormatJPEG   Format = "jpeg"
	FormatPNG    Format = "png"
)

// ContentType is the media type a format is served with.
func (f Format) ContentType() string {
	switch f {
	case FormatAVIF:
		return "image/avif"
	case FormatWebP:
		return "image/webp"
	case FormatJPEG:
		return "image/jpeg"
	case FormatPNG:
		return "image/png"
	default:
		return ""
	}
}

// AllowedSizes is every value `w` and `h` may take, in pixels.
//
// It is a list and not a range on purpose. Each distinct size is a distinct
// variant that costs CPU to make and space to keep, and the route is public, so
// a range would let anyone ask for thousands of near-identical images of one
// upload. The list bounds the number of variants an asset can have.
var AllowedSizes = []int{
	160, 240, 320, 400, 480, 520, 560, 640, 720, 800,
	900, 960, 1080, 1200, 1280, 1400, 1600, 1920, 2400,
}

// AllowedQualities is every value `q` may take, for the same reason.
var AllowedQualities = []int{30, 40, 50, 60, 70, 75, 80, 85, 90}

// MaxAVIFSide is the longest side an AVIF variant can have.
//
// AVIF is the expensive format by a wide margin, and its cost grows with the
// picture. Measured peak RSS of one request on a 4000x3000 JPEG (arm64,
// warm-up included): 431 MiB at 1200 wide, 504 MiB at 1600, 712 MiB at 1920
// and 902 MiB at 2400, against 271 MiB for a 2400 wide JPEG. 1600 covers the
// widest size the sites in view use. fm=auto above it answers WebP instead;
// an explicit fm=avif above it is refused rather than quietly shrunk.
const MaxAVIFSide = 1600

// Default qualities per lossy format. AVIF reaches the same visual quality at a
// lower number than JPEG and WebP, so one shared default would be wrong for it.
const (
	DefaultQualityJPEG = 80
	DefaultQualityWebP = 80
	DefaultQualityAVIF = 60
)

// Params is a validated transform request.
type Params struct {
	W, H    int
	Fit     Fit
	Format  Format
	Quality int // 0 means the format's default
	Upscale bool
}

// ErrInvalid marks a request the caller got wrong. Its message is safe to show.
var ErrInvalid = errors.New("invalid image parameters")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// keys are the query parameters that make a request a transform request.
var keys = []string{"w", "h", "fit", "fm", "q", "up"}

// Parse reads a transform request from a query string.
//
// ok is false when none of the transform parameters is present; the caller then
// serves the original bytes, and any other parameter — a cache buster, say — is
// ignored as it always was. As soon as one transform parameter is present the
// whole set is validated strictly: one spelling per variant, so that two URLs
// never name the same bytes and fill a cache twice.
func Parse(q url.Values) (p Params, ok bool, err error) {
	for _, k := range keys {
		if _, present := q[k]; present {
			ok = true
			if len(q[k]) != 1 {
				return Params{}, true, invalid("%s is given more than once", k)
			}
		}
	}
	if !ok {
		return Params{}, false, nil
	}

	if p.W, err = listed(q, "w", AllowedSizes); err != nil {
		return Params{}, true, err
	}
	if p.H, err = listed(q, "h", AllowedSizes); err != nil {
		return Params{}, true, err
	}
	if p.Quality, err = listed(q, "q", AllowedQualities); err != nil {
		return Params{}, true, err
	}

	p.Fit = FitInside
	if q.Has("fit") {
		p.Fit = Fit(q.Get("fit"))
		switch p.Fit {
		case FitInside:
		case FitCover, FitContain:
			if p.W == 0 || p.H == 0 {
				return Params{}, true, invalid("fit=%s needs both w and h", p.Fit)
			}
		default:
			return Params{}, true, invalid("fit must be one of inside, cover, contain")
		}
		if p.W == 0 && p.H == 0 {
			return Params{}, true, invalid("fit needs w or h")
		}
	}

	if q.Has("fm") {
		p.Format = Format(q.Get("fm"))
		switch p.Format {
		case FormatAuto, FormatAVIF, FormatWebP, FormatJPEG, FormatPNG:
		default:
			return Params{}, true, invalid("fm must be one of auto, avif, webp, jpeg, png")
		}
	}
	if p.Format == FormatPNG && p.Quality != 0 {
		return Params{}, true, invalid("q does not apply to fm=png")
	}

	if q.Has("up") {
		if q.Get("up") != "1" {
			return Params{}, true, invalid("up must be 1 when given")
		}
		if p.W == 0 && p.H == 0 {
			return Params{}, true, invalid("up needs w or h")
		}
		p.Upscale = true
	}
	return p, true, nil
}

// listed reads an integer parameter that must be one of allowed. An absent
// parameter is 0. Only the canonical decimal spelling is accepted: "0320" and
// "+320" would otherwise be second names for the 320 variant.
func listed(q url.Values, key string, allowed []int) (int, error) {
	if !q.Has(key) {
		return 0, nil
	}
	raw := q.Get(key)
	n, err := strconv.Atoi(raw)
	if err != nil || strconv.Itoa(n) != raw || !slices.Contains(allowed, n) {
		return 0, invalid("%s must be one of %s", key, joinInts(allowed))
	}
	return n, nil
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ", ")
}

// Resolve picks the output encoding for a request against a source of the given
// kind, using the client's Accept header when the request says fm=auto. It
// reports whether the answer depended on Accept, so the caller can say so in
// Vary.
//
// It needs only the source's type, not its pixels, so the caller can answer a
// conditional request before paying for a decode.
func (p Params) Resolve(source Format, accept string) (out Format, variesOnAccept bool, err error) {
	switch p.Format {
	case FormatSource:
		out = source
	case FormatAuto:
		variesOnAccept = true
		switch {
		case accepts(accept, "image/avif") && p.W <= MaxAVIFSide && p.H <= MaxAVIFSide:
			out = FormatAVIF
		case accepts(accept, "image/webp"):
			out = FormatWebP
		case source == FormatPNG:
			// A PNG source may carry transparency, which JPEG cannot hold.
			out = FormatPNG
		default:
			out = FormatJPEG
		}
	default:
		out = p.Format
	}
	if out == FormatAVIF && (p.W > MaxAVIFSide || p.H > MaxAVIFSide) {
		return "", variesOnAccept, invalid("fm=avif allows w and h up to %d", MaxAVIFSide)
	}
	if out == FormatPNG && p.Quality != 0 {
		return "", variesOnAccept, invalid("q does not apply to a png result")
	}
	return out, variesOnAccept, nil
}

// accepts reports whether an Accept header names mediaType with a non-zero
// weight. Wildcards are deliberately NOT a yes: every browser sends */*, also
// the ones that cannot show AVIF, so a wildcard says nothing about support.
func accepts(header, mediaType string) bool {
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		if !strings.EqualFold(strings.TrimSpace(fields[0]), mediaType) {
			continue
		}
		for _, f := range fields[1:] {
			k, v, _ := strings.Cut(strings.TrimSpace(f), "=")
			if strings.EqualFold(k, "q") {
				w, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
				if err == nil && w <= 0 {
					return false
				}
			}
		}
		return true
	}
	return false
}

// Canonical is the one spelling of a resolved request. Two requests that
// produce the same bytes from the same source have the same Canonical, and it
// is what an ETag or a cache key is derived from.
func (p Params) Canonical(out Format) string {
	q := p.Quality
	if q == 0 {
		q = defaultQuality(out)
	}
	up := 0
	if p.Upscale {
		up = 1
	}
	return fmt.Sprintf("w=%d,h=%d,fit=%s,fm=%s,q=%d,up=%d", p.W, p.H, p.Fit, out, q, up)
}

func defaultQuality(f Format) int {
	switch f {
	case FormatAVIF:
		return DefaultQualityAVIF
	case FormatWebP:
		return DefaultQualityWebP
	case FormatJPEG:
		return DefaultQualityJPEG
	default:
		return 0
	}
}
