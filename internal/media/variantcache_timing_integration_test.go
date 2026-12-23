//go:build integration

package media

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// TestVariantCacheTimingOnThisMachine logs what the variant cache saves on the
// machine running it, with real transforms, a disk cache and the lookup in
// Postgres that every request makes, alongside
// TestVariantTimingOnThisMachine in the `Tenant isolation` job. Lines start
// with CACHE.
func TestVariantCacheTimingOnThisMachine(t *testing.T) {
	src := grainyJPEG(t, 4000, 3000)
	b := NewMemoryBackend()
	store, _ := assetStores(t)
	key := pgAsset(t, store, tenantA, "0002-grainy.jpg").StorageKey
	if err := b.Put(context.Background(), key, "image/jpeg", src); err != nil {
		t.Fatal(err)
	}
	cache, err := NewDiskVariantCache(t.TempDir(), 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Close() }()
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", NewAssetServer(b, store, []AssetOption{WithVariantCache(cache)}))
	call := func(q string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, AssetPath+key+q, nil))
		return rec
	}
	t.Logf("machine: %s/%s, %d CPUs", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())

	for _, q := range []string{"?w=480&fm=webp", "?w=1200&fm=avif", "?w=1400&h=800&fit=cover&fm=jpeg"} {
		c0, w0 := cpuTime(), time.Now()
		if rec := call(q); rec.Code != http.StatusOK || rec.Header().Get("X-Cache") != "MISS" {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Header().Get("X-Cache"))
		}
		missWall, missCPU := time.Since(w0), cpuTime()-c0

		const n = 200
		walls := make([]time.Duration, n)
		c0 = cpuTime()
		for i := range walls {
			w0 := time.Now()
			if rec := call(q); rec.Header().Get("X-Cache") != "HIT" {
				t.Fatalf("%s repeat: %s", q, rec.Header().Get("X-Cache"))
			}
			walls[i] = time.Since(w0)
		}
		hitCPU := (cpuTime() - c0) / n
		slices.Sort(walls)
		t.Logf("CACHE %-34s miss wall=%6v cpu=%6v | hit p50=%v p99=%v cpu/hit=%v",
			q, missWall.Round(time.Millisecond), missCPU.Round(time.Millisecond),
			walls[n/2].Round(time.Microsecond), walls[n*99/100].Round(time.Microsecond), hitCPU.Round(time.Microsecond))
	}

	// 20 requests for one variant nobody has asked for yet, at once.
	before := cache.Stats().Stores
	statuses := map[int]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	w0, c0 := time.Now(), cpuTime()
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := call("?w=800&fm=webp")
			mu.Lock()
			statuses[rec.Code]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	t.Logf("CACHE burst of 20 identical new: statuses=%v transforms=%d wall=%v cpu=%v",
		statuses, cache.Stats().Stores-before, time.Since(w0).Round(time.Millisecond), (cpuTime() - c0).Round(time.Millisecond))

	// 20 at once, all hits.
	w0, c0 = time.Now(), cpuTime()
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); call("?w=1200&fm=avif") }()
	}
	wg.Wait()
	t.Logf("CACHE burst of 20 hits: wall=%v cpu=%v process-maxrss=%dMiB",
		time.Since(w0).Round(time.Microsecond), (cpuTime() - c0).Round(time.Microsecond), maxRSSMiB())
}

// TestVariantCacheHitRateOnASimulatedSite replays a made-up but plausible
// request mix through the cache with a stub transform, so the hit rate can be
// read for different caps. It is a model, not traffic: 300 images with
// Zipf-like popularity, three srcset widths, and an Accept mix of AVIF, WebP
// and neither. Each variant's size is set from its width (about 30 bytes per
// pixel of width), roughly what the real encoders produced for a photo.
func TestVariantCacheHitRateOnASimulatedSite(t *testing.T) {
	const images, requests = 300, 20000
	b := NewMemoryBackend()
	png := photoPNG(t)
	keys := make([]string, images)
	for i := range keys {
		keys[i] = fmt.Sprintf("tenant-a/%04d-photo.png", i)
		if err := b.Put(context.Background(), keys[i], "image/png", png); err != nil {
			t.Fatal(err)
		}
	}
	stub := func(_ []byte, _ string, p imagevariant.Params, _ imagevariant.Format) ([]byte, error) {
		return make([]byte, p.W*30), nil
	}
	zipf := rand.NewZipf(rand.New(rand.NewPCG(3, 4)), 1.1, 1, images-1)
	rng := rand.New(rand.NewPCG(5, 6))
	type req struct{ key, q, accept string }
	trace := make([]req, requests)
	for i := range trace {
		w := []string{"480", "800", "1200"}[pick(rng, 0.5, 0.3)]
		accept := []string{"image/avif,image/webp,*/*", "image/webp,*/*", "*/*"}[pick(rng, 0.7, 0.25)]
		trace[i] = req{keys[zipf.Uint64()], "?w=" + w + "&fm=auto", accept}
	}

	for _, capMB := range []int64{1024, 64, 8, 2} {
		cache := NewMemoryVariantCache(capMB << 20)
		mux := http.NewServeMux()
		mux.Handle("GET "+AssetPath+"{key...}", NewAssetServer(b, everyKey{}, []AssetOption{withTransform(stub), WithVariantCache(cache)}))
		for _, r := range trace {
			req := httptest.NewRequest(http.MethodGet, AssetPath+r.key+r.q, nil)
			req.Header.Set("Accept", r.accept)
			mux.ServeHTTP(httptest.NewRecorder(), req)
		}
		s := cache.Stats()
		t.Logf("CACHE simulated cap=%4dMiB requests=%d hit-rate=%.1f%% stores=%d evictions=%d resident=%d entries %.1fMiB",
			capMB, requests, 100*float64(s.Hits)/float64(s.Hits+s.Misses), s.Stores, s.Evictions, s.Entries, float64(s.Bytes)/(1<<20))
	}
}

// pick returns 0 with probability a, 1 with probability b, else 2.
func pick(rng *rand.Rand, a, b float64) int {
	switch x := rng.Float64(); {
	case x < a:
		return 0
	case x < a+b:
		return 1
	default:
		return 2
	}
}
