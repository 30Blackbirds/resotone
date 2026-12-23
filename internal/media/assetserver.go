package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// AssetPath is the route prefix under which Resotone serves its own asset bytes.
const AssetPath = "/_assets/"

// publicCache is how long browsers and CDNs may keep a file without asking
// again. A key names the same bytes forever, but a file can go to the bin, so
// an hour later they ask; the ETag makes that answer a 304 without a body.
const publicCache = "public, max-age=3600"

// LiveKeys tells the public asset route which stored files it may serve.
type LiveKeys interface {
	// LiveKey reports whether a file outside the bin has this storage key.
	LiveKey(ctx context.Context, key string) (bool, error)
}

// ServeHTTP serves stored asset bytes at /_assets/<key>. It exists so a
// self-hosted Resotone has a working public asset URL with nothing but a
// volume: before it, an install without Bunny stored uploads in memory and
// pointed every asset URL at a route that did not exist.
//
// With Bunny configured this route is not mounted — the CDN serves the bytes —
// so it only ever fronts a backend that can read them back.
//
// Only a file outside the bin is served, and that is asked before anything
// else can answer: the variant cache and a revalidation included.
//
// A request with transform parameters (w, h, fit, fm, q, up; see
// internal/imagevariant) gets a resized or re-encoded variant instead of the
// original. A request without them gets the original, byte for byte, whatever
// else its query string holds.
func (s *AssetServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Validate the parameters before touching storage: a malformed request
	// costs a parse, not a lookup.
	params, transform, err := imagevariant.Parse(r.URL.Query())
	if err != nil {
		refuse(w, err.Error(), http.StatusBadRequest)
		return
	}
	key := r.PathValue("key")
	live, err := s.live.LiveKey(r.Context(), key)
	switch {
	case err != nil && r.Context().Err() != nil:
		// The visitor left; nobody to answer.
	case err != nil:
		if s.log != nil {
			s.log.ErrorContext(r.Context(), "media.live_lookup_failed", "err", err)
		}
		w.Header().Set("Retry-After", "5")
		refuse(w, "asset unavailable", http.StatusServiceUnavailable)
	case !live:
		refuse(w, notFound, http.StatusNotFound)
	default:
		s.serve(w, r, key, params, transform, publicCache)
	}
}

// ServePreview answers the small picture of an image, in the bin or not, for
// someone the caller has let in: no cache keeps it.
func (s *AssetServer) ServePreview(w http.ResponseWriter, r *http.Request, a Asset) {
	params, transform, err := imagevariant.Parse(previewQuery(a))
	if err != nil {
		refuse(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.serve(w, r, a.StorageKey, params, transform, "private, no-store")
}

// notFound is the one answer for a key that is malformed, unknown or in the
// bin: telling them apart is itself an answer.
const notFound = "404 page not found"

// serve answers the stored object key, or a variant of it, with cache as its
// Cache-Control.
func (s *AssetServer) serve(w http.ResponseWriter, r *http.Request, key string, params imagevariant.Params, transform bool, cache string) {
	f, _, err := s.bytes.Open(key)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrBadKey) {
			refuse(w, notFound, http.StatusNotFound)
			return
		}
		refuse(w, "asset unavailable", http.StatusInternalServerError)
		return
	}
	defer func() { _ = f.Close() }()

	// Re-derive the type from the BYTES, with the same policy the upload
	// used (http.DetectContentType reads at most 512 bytes, so this sniff
	// is the identical judgement). Serving the stored metadata instead
	// would trust a row to describe a file; this way a byte sequence the
	// policy forbids cannot be served even if it reached the disk by some
	// other path than an upload.
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		refuse(w, "asset unavailable", http.StatusInternalServerError)
		return
	}
	mime, _, err := DetectType(head[:n])
	if err != nil {
		refuse(w, notFound, http.StatusNotFound)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		refuse(w, "asset unavailable", http.StatusInternalServerError)
		return
	}
	if transform {
		s.variants.serveVariant(w, r, key, f, mime, params, cache)
		return
	}

	w.Header().Set("Content-Type", mime)
	// These bytes are visitor-supplied and served from the same origin as
	// the editor API. The type allowlist already excludes every text/* and
	// SVG type, so nothing script-carrying gets this far; nosniff plus a
	// sandbox keeps a future addition to that list from silently becoming
	// an execution surface here.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", cache)
	// Keys carry a UUID, so a key names one byte sequence forever.
	w.Header().Set("ETag", etagOf("o", key))

	// ServeContent gives range requests and conditional handling; it leaves
	// the Content-Type we set alone. The zero modtime omits Last-Modified,
	// which the ETag makes unnecessary.
	http.ServeContent(w, r, "", time.Time{}, f)
}

// etagOf is a strong tag for what the parts name together. kind keeps the tags
// of originals and variants apart.
func etagOf(kind string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return `"` + kind + hex.EncodeToString(sum[:16]) + `"`
}

// refuse answers an error. An error must not inherit the success headers
// already set: a cache entry for a 503 would pin a passing overload on every
// cache between here and the visitor, and one for a 404 would outlive a
// restore from the bin.
func refuse(w http.ResponseWriter, msg string, status int) {
	h := w.Header()
	h.Del("ETag")
	h.Set("Cache-Control", "no-store")
	http.Error(w, msg, status)
}
