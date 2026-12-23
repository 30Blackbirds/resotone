package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// photoPNG is a 800x600 picture: left half red, right half blue.
func photoPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 400 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const variantKey = "tenant-a/0f8c-photo.png"

// everyKey serves every stored file, for tests of what the route answers.
type everyKey struct{}

func (everyKey) LiveKey(context.Context, string) (bool, error) { return true, nil }

func variantServer(t *testing.T, opts ...AssetOption) (http.Handler, []byte) {
	t.Helper()
	b := NewMemoryBackend()
	data := photoPNG(t)
	if err := b.Put(context.Background(), variantKey, "image/png", data); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(context.Background(), "tenant-a/1a2b-doc.pdf", "application/pdf", []byte("%PDF-1.7\n%stub\n")); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", NewAssetServer(b, everyKey{}, opts))
	return mux, data
}

func get(h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// No transform parameter, no change: the original bytes, as before this route
// learned to transform. A cache buster and Bunny-style width/height parameters
// are not transform parameters and must not change that.
func TestAssetRouteWithoutParametersServesTheOriginal(t *testing.T) {
	h, data := variantServer(t)
	for _, q := range []string{"", "?v=2", "?width=320&height=200"} {
		rec := get(h, AssetPath+variantKey+q)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), data) {
			t.Errorf("%q: status %d, %d bytes; want the %d original bytes", q, rec.Code, rec.Body.Len(), len(data))
		}
		if rec.Header().Get("Vary") != "" || rec.Header().Get("Cache-Control") != publicCache || !strings.HasPrefix(rec.Header().Get("ETag"), `"o`) {
			t.Errorf("%q: headers of an original = %v", q, rec.Header())
		}
	}
}

func TestAssetRouteServesAVariant(t *testing.T) {
	h, data := variantServer(t)
	rec := get(h, AssetPath+variantKey+"?w=320&fm=jpeg&q=80")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type %q", ct)
	}
	img, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("body is not a JPEG: %v", err)
	}
	if got := img.Bounds().Size(); got != image.Pt(320, 240) {
		t.Errorf("size %v, want 320x240", got)
	}
	if rec.Body.Len() >= len(data) {
		t.Errorf("variant %d bytes is not smaller than the %d byte original", rec.Body.Len(), len(data))
	}
	for k, want := range map[string]string{
		"Cache-Control":           publicCache,
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox",
		"Vary":                    "",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if rec.Header().Get("ETag") == "" {
		t.Error("no ETag")
	}
}

func TestAssetRouteHeadSendsNoBody(t *testing.T) {
	h, _ := variantServer(t)
	req := httptest.NewRequest(http.MethodHead, AssetPath+variantKey+"?w=320&fm=png", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") == "" {
		t.Errorf("HEAD: %d, body %d, length %q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Length"))
	}
}

// fm=auto picks by Accept, and must say so in Vary — or a shared cache hands
// an AVIF to a browser that cannot show it.
func TestAssetRouteAutoFormatVariesOnAccept(t *testing.T) {
	h, _ := variantServer(t)
	cases := map[string]string{
		"image/avif,image/webp,*/*": "image/avif",
		"image/webp,*/*":            "image/webp",
		"*/*":                       "image/png", // a PNG source stays PNG for transparency
	}
	tags := map[string]bool{}
	for accept, want := range cases {
		rec := get(h, AssetPath+variantKey+"?w=160&fm=auto", "Accept", accept)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != want {
			t.Errorf("Accept %q: %d %q, want %q", accept, rec.Code, rec.Header().Get("Content-Type"), want)
		}
		if rec.Header().Get("Vary") != "Accept" {
			t.Errorf("Accept %q: Vary %q", accept, rec.Header().Get("Vary"))
		}
		tags[rec.Header().Get("ETag")] = true
	}
	if len(tags) != len(cases) {
		t.Errorf("%d distinct ETags for %d different bodies", len(tags), len(cases))
	}
}

// A revalidation is answered from the URL alone, before the source is decoded.
// The positive control is the same request without If-None-Match, which does
// transform; the counting transform tells the two apart.
func TestAssetRouteAnswersRevalidationWithoutTransforming(t *testing.T) {
	var calls int
	var mu sync.Mutex
	counting := func(d []byte, m string, p imagevariant.Params, f imagevariant.Format) ([]byte, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return imagevariant.Transform(d, m, p, f)
	}
	h, _ := variantServer(t, withTransform(counting))
	first := get(h, AssetPath+variantKey+"?w=320")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" || calls != 1 {
		t.Fatalf("control: %d etag=%q calls=%d", first.Code, etag, calls)
	}
	for _, inm := range []string{etag, "W/" + etag, `"other", ` + etag, "*"} {
		rec := get(h, AssetPath+variantKey+"?w=320", "If-None-Match", inm)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
			t.Errorf("If-None-Match %q: %d", inm, rec.Code)
		}
	}
	if rec := get(h, AssetPath+variantKey+"?w=320", "If-None-Match", `"stale"`); rec.Code != http.StatusOK {
		t.Errorf("stale tag: %d, want a fresh 200", rec.Code)
	}
	if calls != 2 {
		t.Errorf("transform ran %d times, want 2 (control + stale tag)", calls)
	}
}

// The same variant asked for in two spellings has one ETag; a different
// variant has another. A default quality and its explicit value are the same.
func TestAssetRouteETagFollowsTheVariant(t *testing.T) {
	h, _ := variantServer(t)
	tag := func(q string) string { return get(h, AssetPath+variantKey+q).Header().Get("ETag") }
	if a, b := tag("?w=320&fm=webp"), tag("?fm=webp&q=80&w=320&fit=inside"); a != b {
		t.Errorf("same variant, two ETags: %s %s", a, b)
	}
	if a, b := tag("?w=320&fm=webp"), tag("?w=480&fm=webp"); a == b {
		t.Error("different widths share an ETag")
	}
}

func TestAssetRouteRefusals(t *testing.T) {
	h, _ := variantServer(t)
	cases := []struct {
		target string
		status int
	}{
		{AssetPath + variantKey + "?w=321", http.StatusBadRequest},
		{AssetPath + variantKey + "?w=320&w=640", http.StatusBadRequest},
		{AssetPath + variantKey + "?fm=gif", http.StatusBadRequest},
		{AssetPath + variantKey + "?w=320&q=80", http.StatusBadRequest}, // png result has no quality
		// Parameters are checked before storage: a bad request for a missing
		// asset is still a 400, so probing costs no file open.
		{AssetPath + "tenant-a/none.png?w=321", http.StatusBadRequest},
		{AssetPath + "tenant-a/none.png?w=320", http.StatusNotFound},
		{AssetPath + "tenant-a/1a2b-doc.pdf?w=320", http.StatusUnsupportedMediaType},
	}
	for _, c := range cases {
		rec := get(h, c.target)
		if rec.Code != c.status {
			t.Errorf("%s: %d, want %d (%s)", c.target, rec.Code, c.status, strings.TrimSpace(rec.Body.String()))
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: an error has Cache-Control %q, want no-store", c.target, got)
		}
	}
}

// Every failure after the success headers were set must take them back.
func TestAssetRouteErrorsAreNotCached(t *testing.T) {
	for name, c := range map[string]struct {
		err    error
		status int
	}{
		"too many pixels": {imagevariant.ErrTooLarge, http.StatusUnprocessableEntity},
		"undecodable":     {imagevariant.ErrNotImage, http.StatusUnprocessableEntity},
		"encoder failure": {errors.New("encoder broke"), http.StatusInternalServerError},
	} {
		failing := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) { return nil, c.err }
		h, _ := variantServer(t, withTransform(failing))
		rec := get(h, AssetPath+variantKey+"?w=320")
		if rec.Code != c.status {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.status)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", name, cc)
		}
		if rec.Header().Get("ETag") != "" {
			t.Errorf("%s: an error carries the variant's ETag", name)
		}
		if strings.Contains(rec.Body.String(), "encoder broke") {
			t.Errorf("%s: internal error text reached the client", name)
		}
	}
}

func TestAssetRouteSurvivesAPanickingDecoder(t *testing.T) {
	panicking := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) { panic("boom") }
	h, _ := variantServer(t, withTransform(panicking), WithVariantLimits(1, 0, time.Second, time.Second))
	if rec := get(h, AssetPath+variantKey+"?w=320"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic: %d, want 500", rec.Code)
	}
	// The worker was given back: a second request is served, not refused busy.
	if rec := get(h, AssetPath+variantKey+"?w=320"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("after a panic: %d, want the worker back", rec.Code)
	}
}

// One worker, no queue. While a slow transform holds the worker, a second
// request is refused at once with 503 and Retry-After. When the slow one
// overruns its deadline the request gets a 503 too, but the worker is held
// until the transform really ends — that is what keeps the CPU bound true.
func TestAssetRouteBoundsConcurrentTransforms(t *testing.T) {
	unblock := make(chan struct{})
	started := make(chan struct{}, 4)
	// Returns fixed bytes once unblocked: the test is about the limiter, and a
	// real encode under -race is slower than the short deadline used here.
	slow := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) {
		started <- struct{}{}
		<-unblock
		return []byte("variant"), nil
	}
	h, _ := variantServer(t, withTransform(slow), WithVariantLimits(1, 0, 50*time.Millisecond, 100*time.Millisecond))

	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- get(h, AssetPath+variantKey+"?w=320") }()
	<-started

	busy := get(h, AssetPath+variantKey+"?w=480")
	if busy.Code != http.StatusServiceUnavailable || busy.Header().Get("Retry-After") == "" {
		t.Fatalf("second request while busy: %d, Retry-After %q", busy.Code, busy.Header().Get("Retry-After"))
	}
	if cc := busy.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("busy answer Cache-Control %q", cc)
	}

	// The first request gives up at its deadline...
	if rec := <-first; rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("overrun: %d, want 503", rec.Code)
	}
	// ...but its transform still holds the worker: a third request is turned
	// away without a second transform ever starting. (Checking only for a 503
	// is not enough — a released worker would start the slow transform again,
	// which then overruns and also answers 503. Mutation showed that.)
	if rec := get(h, AssetPath+variantKey+"?w=640"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("worker was released before the transform ended: %d", rec.Code)
	}
	select {
	case <-started:
		t.Fatal("a second transform started while the first still ran")
	default:
	}
	close(unblock)
	// Once it ends, the next request is served.
	deadline := time.Now().Add(5 * time.Second)
	for {
		rec := get(h, AssetPath+variantKey+"?w=640")
		if rec.Code == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("worker never came back: %d", rec.Code)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAssetRouteClientThatLeavesIsNotAnswered(t *testing.T) {
	unblock := make(chan struct{})
	slow := func(d []byte, m string, p imagevariant.Params, f imagevariant.Format) ([]byte, error) {
		<-unblock
		return nil, nil
	}
	h, _ := variantServer(t, withTransform(slow), WithVariantLimits(1, 0, time.Second, time.Minute))
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, AssetPath+variantKey+"?w=320", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { h.ServeHTTP(rec, req); close(done) }()
	cancel()
	<-done
	close(unblock)
	if rec.Body.Len() != 0 {
		t.Errorf("answered a client that left: %d %q", rec.Code, rec.Body)
	}
}

func TestAssetRouteRefusesAnOversizedSource(t *testing.T) {
	big := append(photoPNG(t), make([]byte, MaxTransformSourceBytes)...)
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), variantKey, "image/png", big); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", NewAssetServer(b, everyKey{}, nil))
	if rec := get(mux, AssetPath+variantKey+"?w=320"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("oversized source: %d, want 422", rec.Code)
	}
}

// Two AVIF requests with two general workers free: the second waits for the
// AVIF gate, and with no queue it is refused. A WebP request at the same time
// is served by the other general worker — the gate is AVIF's alone.
func TestAssetRouteRunsOneAVIFAtATime(t *testing.T) {
	unblock := make(chan struct{})
	started := make(chan imagevariant.Format, 4)
	slow := func(_ []byte, _ string, _ imagevariant.Params, f imagevariant.Format) ([]byte, error) {
		started <- f
		if f == imagevariant.FormatAVIF {
			<-unblock
		}
		return []byte("variant"), nil
	}
	h, _ := variantServer(t, withTransform(slow), WithVariantLimits(2, 0, 50*time.Millisecond, 5*time.Second))

	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- get(h, AssetPath+variantKey+"?w=320&fm=avif") }()
	if f := <-started; f != imagevariant.FormatAVIF {
		t.Fatalf("first transform was %s", f)
	}
	if rec := get(h, AssetPath+variantKey+"?w=480&fm=avif"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("second AVIF while one runs: %d, want 503", rec.Code)
	}
	if rec := get(h, AssetPath+variantKey+"?w=480&fm=webp"); rec.Code != http.StatusOK {
		t.Errorf("WebP beside a running AVIF: %d, want 200", rec.Code)
	}
	close(unblock)
	if rec := <-first; rec.Code != http.StatusOK {
		t.Fatalf("first AVIF: %d", rec.Code)
	}
	if rec := get(h, AssetPath+variantKey+"?w=480&fm=avif"); rec.Code != http.StatusOK {
		t.Errorf("AVIF after the gate is free: %d, want 200", rec.Code)
	}
}
