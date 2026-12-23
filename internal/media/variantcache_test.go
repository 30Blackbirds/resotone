package media

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// countingTransform returns a transform stub that counts its calls and
// answers bytes naming the format and width, so different variants differ.
func countingTransform(n *atomic.Int64) func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) {
	return func(_ []byte, _ string, p imagevariant.Params, f imagevariant.Format) ([]byte, error) {
		n.Add(1)
		return []byte(fmt.Sprintf("variant %s w=%d", f, p.W)), nil
	}
}

// handlerWith builds the asset route over b with the config exposed, so a
// test can see the flights.
func handlerWith(b ByteServer, opts ...AssetOption) (http.Handler, *variantConfig) {
	s := NewAssetServer(b, everyKey{}, opts)
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", s)
	return mux, s.variants
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func (c *variantConfig) waitersFor(id string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.flights[id]; f != nil {
		return f.waiters
	}
	return 0
}

func (c *variantConfig) flightCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.flights)
}

func TestVariantCacheServesARepeatWithoutTransforming(t *testing.T) {
	var n atomic.Int64
	cache := NewMemoryVariantCache(1 << 20)
	h, _ := variantServer(t, withTransform(countingTransform(&n)), WithVariantCache(cache))

	first := get(h, AssetPath+variantKey+"?w=320&fm=webp")
	second := get(h, AssetPath+variantKey+"?w=320&fm=webp")
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("status %d then %d", first.Code, second.Code)
	}
	if n.Load() != 1 {
		t.Errorf("%d transforms for one variant asked twice, want 1", n.Load())
	}
	if got := first.Header().Get("X-Cache") + "," + second.Header().Get("X-Cache"); got != "MISS,HIT" {
		t.Errorf("X-Cache %s, want MISS,HIT", got)
	}
	if !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		t.Errorf("hit body %q differs from miss body %q", second.Body, first.Body)
	}
	for _, k := range []string{"Content-Type", "Content-Length", "ETag", "Cache-Control", "Content-Security-Policy", "X-Content-Type-Options"} {
		if first.Header().Get(k) != second.Header().Get(k) {
			t.Errorf("%s: miss %q, hit %q", k, first.Header().Get(k), second.Header().Get(k))
		}
	}
	// A different rendering of the same source is its own entry.
	if rec := get(h, AssetPath+variantKey+"?w=480&fm=webp"); rec.Header().Get("X-Cache") != "MISS" || n.Load() != 2 {
		t.Errorf("another width: X-Cache %q after %d transforms", rec.Header().Get("X-Cache"), n.Load())
	}
	// fm=auto resolves before the lookup: an AVIF answer is not reused for a
	// client that only takes WebP.
	get(h, AssetPath+variantKey+"?w=320&fm=auto", "Accept", "image/avif")
	rec := get(h, AssetPath+variantKey+"?w=320&fm=auto", "Accept", "image/webp")
	if rec.Header().Get("Content-Type") != "image/webp" || rec.Header().Get("X-Cache") != "HIT" {
		t.Errorf("auto for a WebP client: %q %q, want the cached WebP", rec.Header().Get("Content-Type"), rec.Header().Get("X-Cache"))
	}
	if s := cache.Stats(); s.Hits != 2 || s.Stores != 3 {
		t.Errorf("stats %+v, want 2 hits and 3 stores", s)
	}
	// HEAD on a hit sends the headers and no body.
	req := httptest.NewRequest(http.MethodHead, AssetPath+variantKey+"?w=320&fm=webp", nil)
	head := httptest.NewRecorder()
	h.ServeHTTP(head, req)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != first.Header().Get("Content-Length") {
		t.Errorf("HEAD hit: %d, %d body bytes, length %q", head.Code, head.Body.Len(), head.Header().Get("Content-Length"))
	}
}

func TestVariantCacheDoesNotKeepErrors(t *testing.T) {
	var calls atomic.Int64
	flaky := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) {
		if calls.Add(1) == 1 {
			// Bytes AND an error, as an encoder that failed half way could
			// return: the error decides, the bytes are not kept.
			return []byte("partial"), imagevariant.ErrNotImage
		}
		return []byte("variant"), nil
	}
	h, _ := variantServer(t, withTransform(flaky), WithVariantCache(NewMemoryVariantCache(1<<20)))
	if rec := get(h, AssetPath+variantKey+"?w=320"); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("first: %d", rec.Code)
	}
	if rec := get(h, AssetPath+variantKey+"?w=320"); rec.Code != http.StatusOK || calls.Load() != 2 {
		t.Errorf("after an error: %d after %d transforms, want a fresh transform", rec.Code, calls.Load())
	}
}

func TestVariantCacheEvictsTheLeastRecentlyUsed(t *testing.T) {
	c := NewMemoryVariantCache(8 * 100) // entries of up to 100 bytes
	entry := bytes.Repeat([]byte{1}, 100)
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		c.put(id, entry)
	}
	if _, ok := c.get("a"); !ok { // a is now the most recent
		t.Fatal("a missing before the cache was full")
	}
	c.put("i", entry) // over the cap: b, the least recent, goes
	if _, ok := c.get("b"); ok {
		t.Error("b survived; the least recently used entry should go first")
	}
	for _, id := range []string{"a", "c", "i"} {
		if _, ok := c.get(id); !ok {
			t.Errorf("%s was evicted", id)
		}
	}
	s := c.Stats()
	if s.Bytes > 800 || s.Entries != 8 || s.Evictions != 1 {
		t.Errorf("stats %+v, want 8 entries in 800 bytes after 1 eviction", s)
	}

	// One entry may not take more than an eighth of the cap.
	c.put("big", bytes.Repeat([]byte{1}, 101))
	if _, ok := c.get("big"); ok {
		t.Error("an entry over an eighth of the cap was kept")
	}
	c.put("empty", nil)
	if _, ok := c.get("empty"); ok {
		t.Error("an empty entry was kept")
	}
}

func TestDiskVariantCacheSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	c, err := NewDiskVariantCache(dir, 8*100)
	if err != nil {
		t.Fatal(err)
	}
	oldID := variantCacheID("tenant-a/old.png", "w=1")
	newID := variantCacheID("tenant-a/new.png", "w=1")
	c.put(oldID, []byte("old"))
	c.put(newID, []byte("new"))
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	// Make the order on disk unambiguous whatever the file system's clock
	// resolution, plus a leftover of an interrupted write and a foreign file.
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, oldID[:2], oldID), past, past); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, newID[:2], newID[:32], ".tmp-interrupted")
	if err := os.WriteFile(tmp, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(dir, "README")
	if err := os.WriteFile(foreign, []byte("not a variant"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Reopened with room for one entry: the older one is trimmed.
	c, err = NewDiskVariantCache(dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if got, ok := c.get(newID); !ok || string(got) != "new" {
		t.Errorf("the newer variant did not survive the restart: %q %v", got, ok)
	}
	if _, ok := c.get(oldID); ok {
		t.Error("the older variant survived a cap that holds one")
	}
	if _, err := os.Stat(filepath.Join(dir, oldID[:2], oldID)); !os.IsNotExist(err) {
		t.Errorf("the trimmed variant is still on disk: %v", err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("an interrupted write was left behind: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Errorf("a file the cache did not write was touched: %v", err)
	}
	if s := c.Stats(); s.Entries != 1 || s.Evictions != 0 {
		t.Errorf("stats after load %+v", s)
	}
}

func TestDiskVariantCacheRefusesAnUnusableDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plain-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDiskVariantCache(file, 1<<20); err == nil {
		t.Error("a cache rooted at a plain file was accepted")
	}
}

// solidPNG is a small picture of one color.
func solidPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Two tenants with an object of the same name: the second tenant's first
// request is a miss and gets its own picture, never the first tenant's
// cached variant. Real transforms, so the colors prove whose bytes were used.
func TestVariantCacheKeepsTenantsApart(t *testing.T) {
	name := "/5d1c0e8a-photo.png"
	keyA, keyB := uuid.NewString()+name, uuid.NewString()+name
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), keyA, "image/png", solidPNG(t, color.RGBA{R: 255, A: 255})); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(context.Background(), keyB, "image/png", solidPNG(t, color.RGBA{B: 255, A: 255})); err != nil {
		t.Fatal(err)
	}
	cache := NewMemoryVariantCache(1 << 20)
	h, _ := handlerWith(b, WithVariantCache(cache))

	a := get(h, AssetPath+keyA+"?w=160&up=1&fm=png")
	if a.Code != http.StatusOK {
		t.Fatalf("tenant A: %d", a.Code)
	}
	bRec := get(h, AssetPath+keyB+"?w=160&up=1&fm=png")
	if bRec.Code != http.StatusOK || bRec.Header().Get("X-Cache") != "MISS" {
		t.Fatalf("tenant B: %d %q, want a miss", bRec.Code, bRec.Header().Get("X-Cache"))
	}
	if a.Header().Get("ETag") == bRec.Header().Get("ETag") {
		t.Error("two tenants' variants share an ETag")
	}
	for _, c := range []struct {
		rec  *httptest.ResponseRecorder
		want color.RGBA
	}{{a, color.RGBA{R: 255, A: 255}}, {bRec, color.RGBA{B: 255, A: 255}}, {get(h, AssetPath+keyB+"?w=160&up=1&fm=png"), color.RGBA{B: 255, A: 255}}} {
		img, err := png.Decode(c.rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got := color.RGBAModel.Convert(img.At(10, 10)).(color.RGBA); got != c.want {
			t.Errorf("X-Cache %s: color %v, want %v", c.rec.Header().Get("X-Cache"), got, c.want)
		}
	}
	if s := cache.Stats(); s.Entries != 2 || s.Hits != 1 {
		t.Errorf("stats %+v, want one entry per tenant and B's repeat a hit", s)
	}
}

// The source is opened before the cache is consulted, so a variant does not
// outlive the object it was made from — and the cache directory, inside the
// volume, cannot be read through the asset route.
func TestDiskVariantCacheFollowsItsSource(t *testing.T) {
	dir := t.TempDir()
	disk, err := NewDiskBackend(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = disk.Close() }()
	cache, err := NewDiskVariantCache(filepath.Join(dir, VariantCacheDir), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Close() }()
	key := uuid.NewString() + "/" + uuid.NewString() + "-photo.png"
	if err := disk.Put(context.Background(), key, "image/png", photoPNG(t)); err != nil {
		t.Fatal(err)
	}
	// The variant is a real PNG, so the only thing between the cache file and
	// a 200 on the asset route is the refusal of dot-led keys: the type sniff
	// would let it through.
	variant := solidPNG(t, color.RGBA{G: 255, A: 255})
	stub := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) { return variant, nil }
	h, _ := handlerWith(disk, withTransform(stub), WithVariantCache(cache))

	target := AssetPath + key + "?w=320&fm=webp"
	if rec := get(h, target); rec.Code != http.StatusOK {
		t.Fatalf("first: %d", rec.Code)
	}
	if rec := get(h, target); rec.Header().Get("X-Cache") != "HIT" {
		t.Fatalf("second: X-Cache %q", rec.Header().Get("X-Cache"))
	}

	id := variantCacheID(key, mustCanonical(t, "w=320&fm=webp"))
	inVolume := VariantCacheDir + "/" + id[:2] + "/" + id
	if _, err := os.Stat(filepath.Join(dir, inVolume)); err != nil {
		t.Fatalf("variant not where expected: %v", err)
	}
	for _, p := range []string{inVolume, VariantCacheDir + "/" + id[:2], VariantCacheDir} {
		if rec := get(h, AssetPath+p); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", p, rec.Code)
		}
	}

	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(key))); err != nil {
		t.Fatal(err)
	}
	if rec := get(h, target); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "variant") {
		t.Errorf("after the source went: %d %q, want 404", rec.Code, rec.Body)
	}
}

func mustCanonical(t *testing.T, query string) string {
	t.Helper()
	q, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := imagevariant.Parse(q)
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := p.Resolve(imagevariant.FormatPNG, "")
	if err != nil {
		t.Fatal(err)
	}
	return p.Canonical(out)
}

// One worker and no queue: every request beyond the first would be refused
// busy if it started its own transform. Five identical requests all get the
// variant from one transform.
func TestAssetRouteSharesOneTransformBetweenIdenticalRequests(t *testing.T) {
	unblock := make(chan struct{})
	var n atomic.Int64
	slow := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) {
		n.Add(1)
		<-unblock
		return []byte("variant"), nil
	}
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), variantKey, "image/png", photoPNG(t)); err != nil {
		t.Fatal(err)
	}
	h, c := handlerWith(b, withTransform(slow), WithVariantLimits(1, 0, time.Second, 5*time.Second))
	id := variantCacheID(variantKey, mustCanonical(t, "w=320"))

	var wg sync.WaitGroup
	codes := make(chan int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- get(h, AssetPath+variantKey+"?w=320").Code
		}()
	}
	waitFor(t, "five waiters on one flight", func() bool { return c.waitersFor(id) == 5 })
	close(unblock)
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusOK {
			t.Errorf("a request got %d", code)
		}
	}
	if n.Load() != 1 {
		t.Errorf("%d transforms for five identical requests, want 1", n.Load())
	}
	if c.flightCount() != 0 {
		t.Errorf("%d flights left behind", c.flightCount())
	}
}

// The request that started a transform leaving does not cost the others
// their answer, and with a cache the result is kept for the next visitor.
func TestAssetRouteFinishesATransformItsStarterLeft(t *testing.T) {
	unblock := make(chan struct{})
	var n atomic.Int64
	slow := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) {
		n.Add(1)
		<-unblock
		return []byte("variant"), nil
	}
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), variantKey, "image/png", photoPNG(t)); err != nil {
		t.Fatal(err)
	}
	cache := NewMemoryVariantCache(1 << 20)
	h, c := handlerWith(b, withTransform(slow), WithVariantLimits(1, 0, time.Second, 5*time.Second), WithVariantCache(cache))
	id := variantCacheID(variantKey, mustCanonical(t, "w=320"))
	target := AssetPath + variantKey + "?w=320"

	ctx, cancel := context.WithCancel(context.Background())
	starter := httptest.NewRecorder()
	starterDone := make(chan struct{})
	go func() {
		h.ServeHTTP(starter, httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx))
		close(starterDone)
	}()
	waitFor(t, "the transform to start", func() bool { return n.Load() == 1 })
	follower := make(chan *httptest.ResponseRecorder, 1)
	go func() { follower <- get(h, target) }()
	waitFor(t, "a second waiter", func() bool { return c.waitersFor(id) == 2 })

	cancel()
	<-starterDone
	if starter.Body.Len() != 0 {
		t.Errorf("answered the client that left: %d", starter.Code)
	}
	close(unblock)
	if rec := <-follower; rec.Code != http.StatusOK {
		t.Errorf("follower: %d, want the variant", rec.Code)
	}
	if rec := get(h, target); rec.Header().Get("X-Cache") != "HIT" || n.Load() != 1 {
		t.Errorf("next visitor: X-Cache %q after %d transforms", rec.Header().Get("X-Cache"), n.Load())
	}
}

// A request that leaves while its transform still waits for a worker gives
// its queue place back, as it did before requests shared transforms. Without
// that, abandoned requests would keep the queue full.
func TestAssetRouteWaiterThatLeavesFreesItsQueuePlace(t *testing.T) {
	unblock := make(chan struct{})
	holding := make(chan struct{})
	slow := func(_ []byte, _ string, p imagevariant.Params, _ imagevariant.Format) ([]byte, error) {
		if p.W == 320 {
			close(holding)
			<-unblock
		}
		return []byte("variant"), nil
	}
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), variantKey, "image/png", photoPNG(t)); err != nil {
		t.Fatal(err)
	}
	h, c := handlerWith(b, withTransform(slow), WithVariantLimits(1, 1, 30*time.Second, 30*time.Second))

	busy := make(chan *httptest.ResponseRecorder, 1)
	go func() { busy <- get(h, AssetPath+variantKey+"?w=320") }()
	<-holding

	ctx, cancel := context.WithCancel(context.Background())
	leaver := make(chan struct{})
	go func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, AssetPath+variantKey+"?w=480", nil).WithContext(ctx))
		close(leaver)
	}()
	waitFor(t, "a queued flight", func() bool { return c.flightCount() == 2 })
	c.mu.Lock()
	queued := c.flights[variantCacheID(variantKey, mustCanonical(t, "w=480"))]
	c.mu.Unlock()
	cancel()
	<-leaver
	// Its flight ends once its wait for a worker is called off, which is
	// when the queue place is back.
	select {
	case <-queued.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the abandoned flight still waits for a worker")
	}
	if queued.err == nil {
		t.Fatal("the abandoned flight ran")
	}

	// The queue holds one: if the leaver still held it, this would be 503.
	third := make(chan *httptest.ResponseRecorder, 1)
	go func() { third <- get(h, AssetPath+variantKey+"?w=640") }()
	waitFor(t, "the third request to queue", func() bool { return c.flightCount() == 2 })
	close(unblock)
	if rec := <-third; rec.Code != http.StatusOK {
		t.Errorf("third request: %d, want it queued and served", rec.Code)
	}
	if rec := <-busy; rec.Code != http.StatusOK {
		t.Errorf("first request: %d", rec.Code)
	}
}

// The disk is not the cache's alone: an operator may delete files or leave
// others there. The cache treats what it cannot read as a miss, writes
// nothing it cannot place, and ignores names it would not have written.
func TestDiskVariantCacheCopesWithHandEdits(t *testing.T) {
	dir := t.TempDir()
	c, err := NewDiskVariantCache(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	gone := variantCacheID("tenant-a/gone.png", "w=1")
	c.put(gone, []byte("variant"))
	c.put(gone, []byte("variant")) // a second store of one id is one entry
	if s := c.Stats(); s.Entries != 1 || s.Stores != 1 {
		t.Errorf("stats after a repeated put %+v", s)
	}
	if err := os.Remove(filepath.Join(dir, gone[:2], gone)); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.get(gone); ok {
		t.Error("a deleted file was a hit")
	}
	if s := c.Stats(); s.Entries != 0 || s.Bytes != 0 || s.Misses != 1 {
		t.Errorf("the index kept a deleted file: %+v", s)
	}

	// A plain file where the source's directory would go: the write fails
	// and nothing is indexed.
	blocked := variantCacheID("tenant-a/blocked.png", "w=1")
	if err := os.MkdirAll(filepath.Join(dir, blocked[:2]), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, blocked[:2], blocked[:32]), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.put(blocked, []byte("variant"))
	if _, ok := c.get(blocked); ok {
		t.Error("a variant that could not be written was a hit")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	// Names of the right depth but not the cache's own are left alone.
	for _, p := range []string{
		"zz/" + strings.Repeat("z", 32) + "/" + strings.Repeat("0", 32), // not hex
		"ab/" + strings.Repeat("0", 32) + "/" + strings.Repeat("0", 32), // prefix does not match
		"00/" + strings.Repeat("0", 32) + "/short",
	} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err = NewDiskVariantCache(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if s := c.Stats(); s.Entries != 0 {
		t.Errorf("indexed %d files the cache did not write", s.Entries)
	}
	if err := NewMemoryVariantCache(1).Close(); err != nil {
		t.Errorf("closing a memory cache: %v", err)
	}
}
