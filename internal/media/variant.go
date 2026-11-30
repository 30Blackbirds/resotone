package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// MaxTransformSourceBytes is the largest stored file the transform path reads
// into memory. Uploads are capped below this, so the limit only bites on bytes
// that reached the volume by another route.
const MaxTransformSourceBytes = 32 << 20

// variantVersion is mixed into every variant ETag. Raise it when a change to
// the pipeline changes the bytes a given URL produces (a new encoder setting, a
// different scaler), so that clients holding the old ETag fetch the new bytes.
const variantVersion = "1"

// Defaults for the transform path. Measured on one 4000x3000 photo (spike
// notes in the PR): an AVIF variant takes about 3 s of CPU and up to ~340 MB of
// RSS, WebP about 1 s, JPEG about 0.5 s. Two workers bound the worst case to
// two of those at once, on a route that needs no login.
const (
	defaultVariantWorkers = 2
	defaultVariantQueue   = 8
	// How long a request may wait for a free worker before it is told to come
	// back later.
	defaultVariantWait = 10 * time.Second
	// How long a request waits for its transform. See AssetOption docs.
	defaultVariantDeadline = 30 * time.Second
)

// AssetOption adjusts the asset handler. The defaults are what production uses.
type AssetOption func(*variantConfig)

type variantConfig struct {
	limiter *imagevariant.Limiter
	// avif admits one AVIF encode at a time, inside the general limit. One
	// AVIF variant peaks at 0.4-0.9 GB of RSS (see imagevariant.MaxAVIFSide);
	// two at once under the general limit would be most of a small server.
	avif     *imagevariant.Limiter
	wait     time.Duration
	deadline time.Duration
	// transform is imagevariant.Transform, replaceable so a test can make a
	// transform slow without a slow image.
	transform func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error)
}

// WithVariantLimits sets the number of concurrent transforms, how many may
// wait for one, and how long they wait.
//
// The deadline is a cap on how long a REQUEST waits for its transform, not a
// cap on the transform's CPU: Go cannot stop an encoder mid-loop. A transform
// that overruns keeps its worker until it finishes, so the worker count stays
// the true bound on CPU and memory, and the request gets a 503 instead of a
// hung connection.
func WithVariantLimits(workers, queue int, wait, deadline time.Duration) AssetOption {
	return func(c *variantConfig) {
		c.limiter = imagevariant.NewLimiter(workers, queue)
		c.avif = imagevariant.NewLimiter(1, queue)
		c.wait, c.deadline = wait, deadline
	}
}

func withTransform(f func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error)) AssetOption {
	return func(c *variantConfig) { c.transform = f }
}

func newVariantConfig(opts []AssetOption) *variantConfig {
	c := &variantConfig{
		limiter:   imagevariant.NewLimiter(defaultVariantWorkers, defaultVariantQueue),
		avif:      imagevariant.NewLimiter(1, defaultVariantQueue),
		wait:      defaultVariantWait,
		deadline:  defaultVariantDeadline,
		transform: imagevariant.Transform,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// serveVariant answers a transform request for the asset at key, whose bytes
// are open in f and were sniffed as mime.
func (c *variantConfig) serveVariant(w http.ResponseWriter, r *http.Request, key string, f io.Reader, mime string, p imagevariant.Params) {
	source, ok := imagevariant.SourceFormat(mime)
	if !ok {
		http.Error(w, "this asset is not an image that can be transformed", http.StatusUnsupportedMediaType)
		return
	}
	out, variesOnAccept, err := p.Resolve(source, r.Header.Get("Accept"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// The key names one immutable upload, and the canonical parameters name
	// one rendering of it, so the pair names the bytes. That lets a
	// revalidation be answered before any pixel is decoded.
	sum := sha256.Sum256([]byte(variantVersion + "\x00" + key + "\x00" + p.Canonical(out)))
	etag := `"v` + hex.EncodeToString(sum[:16]) + `"`

	h := w.Header()
	if variesOnAccept {
		h.Set("Vary", "Accept")
	}
	h.Set("ETag", etag)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	data, err := io.ReadAll(io.LimitReader(f, MaxTransformSourceBytes+1))
	if err != nil {
		c.fail(w, "asset unavailable", http.StatusInternalServerError)
		return
	}
	if len(data) > MaxTransformSourceBytes {
		c.fail(w, "this asset is too large to transform", http.StatusUnprocessableEntity)
		return
	}

	body, err := c.run(r.Context(), data, mime, p, out)
	switch {
	case err == nil:
	case errors.Is(err, imagevariant.ErrBusy), errors.Is(err, errDeadline):
		w.Header().Set("Retry-After", "5")
		c.fail(w, "image transforms are busy, try again shortly", http.StatusServiceUnavailable)
		return
	case errors.Is(err, context.Canceled):
		return // the client left; nobody to answer
	case errors.Is(err, imagevariant.ErrTooLarge):
		c.fail(w, "this image has too many pixels to transform", http.StatusUnprocessableEntity)
		return
	case errors.Is(err, imagevariant.ErrNotImage):
		c.fail(w, "this image could not be decoded", http.StatusUnprocessableEntity)
		return
	default:
		c.fail(w, "image transform failed", http.StatusInternalServerError)
		return
	}

	h.Set("Content-Type", out.ContentType())
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// fail answers an error. An error must not inherit the success headers already
// set: an immutable, year-long cache entry for a 503 would pin a passing
// overload on every cache between here and the visitor.
func (c *variantConfig) fail(w http.ResponseWriter, msg string, status int) {
	h := w.Header()
	h.Del("ETag")
	h.Set("Cache-Control", "no-store")
	http.Error(w, msg, status)
}

var errDeadline = errors.New("image transform did not finish in time")

// run takes a worker, transforms, and gives the worker back when the transform
// has finished — which can be after this request has stopped waiting for it.
func (c *variantConfig) run(ctx context.Context, data []byte, mime string, p imagevariant.Params, out imagevariant.Format) ([]byte, error) {
	// Always the AVIF gate first, then a general worker: one fixed order, so
	// two requests can never each hold the slot the other waits for.
	waitCtx, cancelWait := context.WithTimeout(ctx, c.wait)
	defer cancelWait()
	gates := []*imagevariant.Limiter{c.limiter}
	if out == imagevariant.FormatAVIF {
		gates = []*imagevariant.Limiter{c.avif, c.limiter}
	}
	var held []func()
	release := func() {
		for i := len(held) - 1; i >= 0; i-- {
			held[i]()
		}
	}
	for _, g := range gates {
		r, err := g.Acquire(waitCtx)
		if err != nil {
			release()
			if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
				return nil, imagevariant.ErrBusy
			}
			return nil, err
		}
		held = append(held, r)
	}

	type result struct {
		body []byte
		err  error
	}
	done := make(chan result, 1) // buffered: the worker never blocks on a gone reader
	go func() {
		defer release()
		defer func() {
			// A panic inside a decoder fed with hostile bytes must cost one
			// request, not the process.
			if v := recover(); v != nil {
				done <- result{err: fmt.Errorf("image transform panicked: %v", v)}
			}
		}()
		body, err := c.transform(data, mime, p, out)
		done <- result{body, err}
	}()

	timer := time.NewTimer(c.deadline)
	defer timer.Stop()
	select {
	case res := <-done:
		return res.body, res.err
	case <-timer.C:
		return nil, errDeadline
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// etagMatches implements the weak comparison If-None-Match uses: any listed
// tag, with or without a W/ prefix, or "*".
func etagMatches(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == etag || t == "*" {
			return true
		}
	}
	return false
}
