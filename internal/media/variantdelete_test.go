package media

import (
	"context"
	"errors"
	"image/color"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// diskVariantRig is a disk backend with a disk variant cache, the asset route
// on both, and a media service that deletes a file's variants after its bytes.
type diskVariantRig struct {
	dir    string
	disk   *DiskBackend
	cache  *VariantCache
	server *AssetServer
	route  http.Handler
	svc    *Service
	store  *MemoryStore
}

func newDiskVariantRig(t *testing.T, hook func(*AssetServer) func(string) error) *diskVariantRig {
	t.Helper()
	r := &diskVariantRig{dir: t.TempDir(), store: NewMemoryStore()}
	var err error
	if r.disk, err = NewDiskBackend(r.dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.disk.Close() })
	if r.cache, err = NewDiskVariantCache(filepath.Join(r.dir, VariantCacheDir), 1<<20); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.cache.Close() })
	variant := solidPNG(t, color.RGBA{B: 255, A: 255})
	stub := func([]byte, string, imagevariant.Params, imagevariant.Format) ([]byte, error) { return variant, nil }
	r.server = NewAssetServer(r.disk, r.store, []AssetOption{withTransform(stub), WithVariantCache(r.cache)})
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", r.server)
	r.route = mux
	r.svc = NewService(r.store, r.disk, NewURLBuilder("https://cdn.test"),
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))), WithDeletedHook(hook(r.server)))
	return r
}

// render asks the asset route for one variant of a and checks it was made.
func (r *diskVariantRig) render(t *testing.T, a Asset, query string) string {
	t.Helper()
	if rec := get(r.route, AssetPath+a.StorageKey+"?"+query); rec.Code != http.StatusOK {
		t.Fatalf("variant %s of %s: %d", query, a.Filename, rec.Code)
	}
	id := variantCacheID(a.StorageKey, mustCanonical(t, query))
	return filepath.Join(r.dir, VariantCacheDir, id[:2], filepath.FromSlash(id))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Removing a file for good deletes its cached variants with its bytes, and
// only its own: another file's variants stay.
func TestPurgeDeletesTheCachedVariants(t *testing.T) {
	ctx := context.Background()
	r := newDiskVariantRig(t, func(s *AssetServer) func(string) error { return s.ForgetVariants })
	gone := mustAdd(t, r.svc, tenantA, "stage.png", photoPNG(t), nil)
	kept := mustAdd(t, r.svc, tenantA, "rider.png", photoPNG(t), nil)
	goneFiles := []string{r.render(t, gone, "w=320&fm=webp"), r.render(t, gone, "w=640&fm=avif")}
	keptFile := r.render(t, kept, "w=320&fm=webp")
	if s := r.cache.Stats(); s.Entries != 3 {
		t.Fatalf("cache entries = %d, want 3", s.Entries)
	}

	if _, err := r.svc.Delete(ctx, tenantA, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Purge(ctx, tenantA, gone.ID); err != nil {
		t.Fatalf("purge: %v", err)
	}
	for _, f := range goneFiles {
		if exists(f) {
			t.Errorf("variant %s outlived its source", f)
		}
	}
	if exists(filepath.Dir(goneFiles[0])) {
		t.Error("the source's variant directory is still there")
	}
	if !exists(keptFile) {
		t.Error("the other file's variant was deleted")
	}
	if s := r.cache.Stats(); s.Entries != 1 {
		t.Errorf("cache entries = %d, want 1", s.Entries)
	}
	if due, _ := r.store.DueDeletions(ctx, 10); len(due) != 0 {
		t.Errorf("queue after the delete = %v", due)
	}
}

// Replacing a file's bytes deletes the variants of the old bytes.
func TestReplaceDeletesTheOldVariants(t *testing.T) {
	r := newDiskVariantRig(t, func(s *AssetServer) func(string) error { return s.ForgetVariants })
	a := mustAdd(t, r.svc, tenantA, "poster.png", photoPNG(t), nil)
	old := r.render(t, a, "w=320&fm=webp")
	if _, err := r.svc.Replace(context.Background(), tenantA, a.ID, "poster.png", pngBytes(t, 8, 8)); err != nil {
		t.Fatal(err)
	}
	if exists(old) {
		t.Error("the old bytes' variant is still cached")
	}
}

// When deleting the variants fails, the file stays queued and the whole
// delete is tried again by a later sweep, like a backend failure.
func TestAFailedVariantDeleteIsRetried(t *testing.T) {
	ctx := context.Background()
	failing := true
	r := newDiskVariantRig(t, func(s *AssetServer) func(string) error {
		return func(key string) error {
			if failing {
				return errors.New("variant cache unavailable")
			}
			return s.ForgetVariants(key)
		}
	})
	a := mustAdd(t, r.svc, tenantA, "flyer.png", photoPNG(t), nil)
	variant := r.render(t, a, "w=320&fm=webp")
	if _, err := r.svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Purge(ctx, tenantA, a.ID); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if !exists(variant) {
		t.Fatal("the variant went although its delete failed")
	}
	later := time.Now().Add(retryAfter(1))
	r.store.now = func() time.Time { return later }
	r.svc.now = r.store.now
	failing = false
	if n, err := r.svc.SweepDeletions(ctx); n != 1 || err != nil {
		t.Fatalf("sweep = %d, %v", n, err)
	}
	if exists(variant) {
		t.Error("the variant outlived the retried delete")
	}
}

// A server without a variant cache has nothing to forget.
func TestForgetVariantsWithoutACache(t *testing.T) {
	s := NewAssetServer(NewMemoryBackend(), everyKey{}, nil)
	if err := s.ForgetVariants(tenantA.String() + "/a-stage.png"); err != nil {
		t.Fatal(err)
	}
}

// The memory cache forgets a source's variants too.
func TestMemoryVariantCacheRemovesASource(t *testing.T) {
	c := NewMemoryVariantCache(1 << 20)
	key, other := tenantA.String()+"/a-stage.png", tenantA.String()+"/b-rider.png"
	c.put(variantCacheID(key, "w=320"), []byte("one"))
	c.put(variantCacheID(key, "w=640"), []byte("two"))
	c.put(variantCacheID(other, "w=320"), []byte("three"))
	if err := c.RemoveSource(key); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.get(variantCacheID(key, "w=320")); ok {
		t.Error("a removed variant is still served")
	}
	if _, ok := c.get(variantCacheID(other, "w=320")); !ok {
		t.Error("the other source's variant went")
	}
	if s := c.Stats(); s.Entries != 1 || s.Bytes != 5 {
		t.Errorf("stats = %+v", s)
	}
}
