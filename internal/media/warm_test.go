package media

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// warmTransform stands in for the encoder: it records each format made
// and fails the first `fail` calls with err.
type warmTransform struct {
	mu    sync.Mutex
	made  []string
	fail  int
	err   error
	calls int
}

func (c *warmTransform) fn(_ []byte, _ string, _ imagevariant.Params, out imagevariant.Format) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.calls <= c.fail {
		return nil, c.err
	}
	c.made = append(c.made, string(out))
	return []byte("variant-" + string(out)), nil
}

func warmAsset(width int) Asset {
	return Asset{ID: uuid.New(), TenantID: uuid.New(), Kind: KindImage, StorageKey: variantKey, Mime: "image/png", Width: &width}
}

func warmServer(t *testing.T, tr *warmTransform, cache *VariantCache, log *bytes.Buffer) *AssetServer {
	t.Helper()
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), variantKey, "image/png", photoPNG(t)); err != nil {
		t.Fatal(err)
	}
	return NewAssetServer(b, everyKey{}, []AssetOption{withTransform(tr.fn), WithVariantCache(cache)},
		WithWarmRetry(3, time.Millisecond), WithWarmLogger(slog.New(slog.NewTextHandler(log, nil))))
}

func TestWarmMakesWebPAndAVIFIntoTheRouteCache(t *testing.T) {
	tr := &warmTransform{}
	cache := NewMemoryVariantCache(1 << 20)
	var log bytes.Buffer
	s := warmServer(t, tr, cache, &log)
	a := warmAsset(800)

	if err := s.WarmNow(context.Background(), a); err != nil {
		t.Fatalf("WarmNow: %v", err)
	}
	if len(tr.made) != 2 || tr.made[0] != "webp" || tr.made[1] != "avif" {
		t.Fatalf("made %v, want webp and avif", tr.made)
	}
	// The route finds the warmed version in the shared cache: no new transform.
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", s)
	rec := get(mux, AssetPath+variantKey+"?w=640&fm=webp")
	if rec.Code != 200 || rec.Header().Get("X-Cache") != "HIT" || len(tr.made) != 2 {
		t.Errorf("route after warm: %d %q, %d transforms", rec.Code, rec.Header().Get("X-Cache"), len(tr.made))
	}
	// Warming again makes nothing: the versions are there.
	if err := s.WarmNow(context.Background(), a); err != nil || len(tr.made) != 2 {
		t.Errorf("second warm made %d, %v", len(tr.made), err)
	}
	if !strings.Contains(log.String(), "media.variant_made") || !strings.Contains(log.String(), a.ID.String()) {
		t.Errorf("log = %q", log.String())
	}
}

func TestWarmRetriesWhatPassesAndGivesUpOnWhatDoesNot(t *testing.T) {
	var log bytes.Buffer
	tr := &warmTransform{fail: 2, err: imagevariant.ErrBusy}
	s := warmServer(t, tr, nil, &log)
	if err := s.WarmNow(context.Background(), warmAsset(800)); err != nil {
		t.Fatalf("busy twice, then fine: %v", err)
	}
	if tr.calls != 4 {
		t.Errorf("calls = %d, want 2 failed + 2 made", tr.calls)
	}

	log.Reset()
	broken := &warmTransform{fail: 100, err: imagevariant.ErrNotImage}
	s = warmServer(t, broken, nil, &log)
	if err := s.WarmNow(context.Background(), warmAsset(800)); !errors.Is(err, imagevariant.ErrNotImage) {
		t.Fatalf("broken image: %v", err)
	}
	if broken.calls != 2 || !strings.Contains(log.String(), "media.variant_failed") {
		t.Errorf("a broken image is tried once per format: %d calls, log %q", broken.calls, log.String())
	}

	busy := &warmTransform{fail: 100, err: imagevariant.ErrBusy}
	s = warmServer(t, busy, nil, &log)
	if err := s.WarmNow(context.Background(), warmAsset(800)); !errors.Is(err, imagevariant.ErrBusy) {
		t.Fatalf("always busy: %v", err)
	}
	if busy.calls != 6 {
		t.Errorf("always busy: %d calls, want 3 attempts per format", busy.calls)
	}

	// A caller that leaves stops the retries.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s = warmServer(t, &warmTransform{fail: 100, err: imagevariant.ErrBusy}, nil, &log)
	s.backoff = time.Hour
	if err := s.WarmNow(ctx, warmAsset(800)); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestWarmSkipsWhatHasNoVersions(t *testing.T) {
	small, wide := 100, 4000
	cases := map[string]Asset{
		"pdf":       {Kind: KindFile, Mime: "application/pdf"},
		"gif":       {Kind: KindImage, Mime: "image/gif", Width: &wide},
		"svg":       {Kind: KindImage, Mime: "image/svg+xml", Width: &wide},
		"no width":  {Kind: KindImage, Mime: "image/png"},
		"below 320": {Kind: KindImage, Mime: "image/png", Width: &small},
	}
	tr := &warmTransform{}
	var log bytes.Buffer
	s := warmServer(t, tr, nil, &log)
	for name, a := range cases {
		s.Warm(a) // returns at once, starts nothing
		if err := s.WarmNow(context.Background(), a); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if tr.calls != 0 {
		t.Errorf("transforms = %d, want 0", tr.calls)
	}
	if w, ok := warmWidth(warmAsset(4000)); !ok || w != 1920 {
		t.Errorf("warmWidth(4000) = %d %v, want the largest step", w, ok)
	}
	if w, _ := warmWidth(warmAsset(1000)); w != 960 {
		t.Errorf("warmWidth(1000) = %d, want 960", w)
	}
}

func TestWarmInTheBackground(t *testing.T) {
	tr := &warmTransform{}
	cache := NewMemoryVariantCache(1 << 20)
	var log bytes.Buffer
	s := warmServer(t, tr, cache, &log)
	s.Warm(warmAsset(800))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tr.mu.Lock()
		n := len(tr.made)
		tr.mu.Unlock()
		if n == 2 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("background warm made no versions")
}

func TestWarmUnreadableSource(t *testing.T) {
	tr := &warmTransform{}
	var log bytes.Buffer
	s := warmServer(t, tr, nil, &log)
	a := warmAsset(800)
	a.StorageKey = "missing/key.png"
	if err := s.WarmNow(context.Background(), a); !errors.Is(err, errSourceUnreadable) {
		t.Errorf("missing source: %v", err)
	}
}
