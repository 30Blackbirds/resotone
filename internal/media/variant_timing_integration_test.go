//go:build integration

package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestVariantTimingOnThisMachine logs what the transform route costs on the
// machine running it. It rides along in the `Tenant isolation` job, which runs
// this package with -v on a native linux/amd64 GitHub runner, so every pull
// request records amd64 numbers without a CI job of its own. They describe a
// shared runner, not a production host; the assertions are only that each
// variant succeeds and that the AVIF warm path stays under a generous ceiling.
func TestVariantTimingOnThisMachine(t *testing.T) {
	src := grainyJPEG(t, 4000, 3000)
	b := NewMemoryBackend()
	const key = "tenant-a/0001-grainy.jpg"
	if err := b.Put(context.Background(), key, "image/jpeg", src); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", NewAssetServer(b, everyKey{}, nil))
	call := func(q string) (int, int) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, AssetPath+key+q, nil))
		return rec.Code, rec.Body.Len()
	}

	t.Logf("machine: %s/%s, %d CPUs, source %d bytes 4000x3000 JPEG", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), len(src))
	c0, w0 := cpuTime(), time.Now()
	if code, _ := call("?w=480&fm=avif"); code != http.StatusOK {
		t.Fatalf("cold AVIF: %d", code)
	}
	t.Logf("TIMING cold avif w=480: wall=%v cpu=%v", time.Since(w0).Round(time.Millisecond), (cpuTime() - c0).Round(time.Millisecond))

	for _, fm := range []string{"jpeg", "webp", "avif"} {
		for _, op := range []string{"w=480", "w=1200", "w=520&h=520&fit=cover", "w=1400&h=800&fit=cover"} {
			q := "?" + op + "&fm=" + fm
			c0, w0 := cpuTime(), time.Now()
			code, n := call(q)
			wall, cpu := time.Since(w0), cpuTime()-c0
			if code != http.StatusOK {
				t.Fatalf("%s: %d", q, code)
			}
			t.Logf("TIMING %-36s bytes=%7d wall=%6v cpu=%6v", q, n, wall.Round(time.Millisecond), cpu.Round(time.Millisecond))
			if fm == "avif" && wall > 20*time.Second {
				t.Errorf("%s took %v: far outside what the bounds were set for", q, wall)
			}
		}
	}

	// 20 different variants at once, default limits.
	statuses := map[int]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sizes := []string{"160", "240", "320", "400", "480", "520", "560", "640", "720", "800"}
	w0, c0 = time.Now(), cpuTime()
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			fm := []string{"avif", "webp"}[i%2]
			code, _ := call("?w=" + sizes[i/2] + "&fm=" + fm)
			mu.Lock()
			statuses[code]++
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	t.Logf("TIMING burst of 20 (avif/webp): statuses=%v wall=%v cpu=%v process-maxrss=%dMiB",
		statuses, time.Since(w0).Round(time.Millisecond), (cpuTime() - c0).Round(time.Millisecond), maxRSSMiB())
	if statuses[http.StatusOK] == 0 {
		t.Error("the burst served nothing")
	}
}

// grainyJPEG is a smooth gradient with noise on top, so the encoders have
// detail to spend bytes on, as a camera photo does.
func grainyJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := int(rng.NormFloat64() * 6)
			c := func(v int) uint8 { return uint8(max(0, min(255, v+n))) }
			img.SetRGBA(x, y, color.RGBA{R: c(x * 255 / w), G: c(y * 255 / h), B: c(128 + (x-y)%64), A: 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func cpuTime() time.Duration {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// maxRSSMiB is the peak RSS of the whole test process so far: an upper bound
// for the burst, not a measurement of it alone.
func maxRSSMiB() int64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	if runtime.GOOS == "darwin" {
		return ru.Maxrss >> 20 // bytes
	}
	return ru.Maxrss >> 10 // KiB on Linux
}
