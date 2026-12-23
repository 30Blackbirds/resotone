package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// US-R289 AC-3: a file in the bin is not served at its public address, in any
// form a client may ask for it, and a restore serves it again.
func TestAFileInTheBinIsNotServedAtItsPublicAddress(t *testing.T) {
	ctx := context.Background()
	r := newDiskVariantRig(t, func(s *AssetServer) func(string) error { return s.ForgetVariants })
	a := mustAdd(t, r.svc, tenantA, testfake.Band(0).Name+".png", photoPNG(t), nil)
	other := mustAdd(t, r.svc, tenantA, testfake.Band(1).Name+".png", photoPNG(t), nil)
	url := AssetPath + a.StorageKey
	const cached = "?w=320&fm=webp"
	r.render(t, a, cached[1:])
	etag := get(r.route, url+cached).Header().Get("ETag")
	originalTag := get(r.route, url).Header().Get("ETag")

	requests := map[string]struct {
		method, target string
		header         []string
		live           int
	}{
		"the original":                        {http.MethodGet, url, nil, http.StatusOK},
		"the original, headers only":          {http.MethodHead, url, nil, http.StatusOK},
		"a part of the original":              {http.MethodGet, url, []string{"Range", "bytes=0-9"}, http.StatusPartialContent},
		"the original, already held":          {http.MethodGet, url, []string{"If-None-Match", originalTag}, http.StatusNotModified},
		"an image version in the cache":       {http.MethodGet, url + cached, nil, http.StatusOK},
		"an image version, headers only":      {http.MethodHead, url + cached, nil, http.StatusOK},
		"a part of an image version":          {http.MethodGet, url + cached, []string{"Range", "bytes=0-9"}, http.StatusPartialContent},
		"an image version, already held":      {http.MethodGet, url + cached, []string{"If-None-Match", etag}, http.StatusNotModified},
		"an image version not made before":    {http.MethodGet, url + "?w=640&fm=avif", nil, http.StatusOK},
		"any image version, whatever is held": {http.MethodGet, url + cached, []string{"If-None-Match", "*"}, http.StatusNotModified},
	}
	check := func(when string, inBin bool) {
		t.Helper()
		for name, q := range requests {
			req := httptest.NewRequest(q.method, q.target, nil)
			for i := 0; i+1 < len(q.header); i += 2 {
				req.Header.Set(q.header[i], q.header[i+1])
			}
			rec := httptest.NewRecorder()
			r.route.ServeHTTP(rec, req)
			want := q.live
			if inBin {
				want = http.StatusNotFound
			}
			if rec.Code != want {
				t.Errorf("%s, %s: %d, want %d", when, name, rec.Code, want)
			}
			if cc := rec.Header().Get("Cache-Control"); inBin && cc != "no-store" {
				t.Errorf("%s, %s: Cache-Control %q; a kept answer would outlive a restore", when, name, cc)
			}
			if !inBin && strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
				t.Errorf("%s, %s: the answer tells caches never to ask again", when, name)
			}
		}
		if rec := get(r.route, AssetPath+other.StorageKey); rec.Code != http.StatusOK {
			t.Errorf("%s: another file = %d", when, rec.Code)
		}
	}

	check("before", false)
	if _, err := r.svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	check("in the bin", true)
	if _, err := r.svc.Restore(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	check("restored", false)
}

// contractLiveKey is what both stores answer about a storage key.
func contractLiveKey(t *testing.T, store Store) {
	t.Helper()
	ctx := context.Background()
	svc := NewService(store, NewMemoryBackend(), NewURLBuilder("https://cdn.test"))
	want := func(when, key string, want bool) {
		t.Helper()
		if live, err := store.LiveKey(ctx, key); err != nil || live != want {
			t.Errorf("%s: LiveKey = %v, %v; want %v", when, live, err, want)
		}
	}
	name := testfake.Band(0).Name + ".png"
	a := mustAdd(t, svc, tenantA, name, pngBytes(t, 4, 4), nil)
	want("live", a.StorageKey, true)
	if _, err := svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	want("in the bin", a.StorageKey, false)
	if got, err := store.GetAny(ctx, tenantA, a.ID); err != nil || got.StorageKey != a.StorageKey || !got.IsDeleted() {
		t.Errorf("GetAny in the bin = %+v, %v", got, err)
	}
	if _, err := store.GetAny(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetAny from another project = %v, want ErrNotFound", err)
	}
	if _, err := svc.Restore(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	want("restored", a.StorageKey, true)

	b, err := svc.Replace(ctx, tenantA, a.ID, name, pngBytes(t, 5, 5))
	if err != nil {
		t.Fatal(err)
	}
	want("replaced", a.StorageKey, false)
	want("the replacement", b.StorageKey, true)
	want("another project's prefix", tenantB.String()+strings.TrimPrefix(b.StorageKey, tenantA.String()), false)
	want("no project in the key", "t/x.png", false)
	want("an empty key", "", false)

	if _, err := svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Purge(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	want("deleted for good", b.StorageKey, false)
}

func TestMemoryLiveKey(t *testing.T) { contractLiveKey(t, NewMemoryStore()) }

// Not knowing whether a file may be served is not a yes, and no cache keeps
// that answer.
func TestTheAssetRouteServesNothingItCannotLookUp(t *testing.T) {
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), variantKey, "image/png", photoPNG(t)); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	mux := http.NewServeMux()
	mux.Handle("GET "+AssetPath+"{key...}", NewAssetServer(b, liveKeyFunc(func(context.Context, string) (bool, error) { return true, errors.New("store down") }), nil, WithWarmLogger(slog.New(slog.NewTextHandler(&log, nil)))))
	for _, q := range []string{"", "?w=320"} {
		rec := get(mux, AssetPath+variantKey+q)
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Retry-After") == "" {
			t.Errorf("%q = %d %v", q, rec.Code, rec.Header())
		}
	}
	if !strings.Contains(log.String(), "store down") {
		t.Error("the cause is not logged")
	}
}

// ServePreview is how the people who may restore a file see it: the small
// picture, in the bin too, kept by no cache.
func TestServePreviewAnswersAFileInTheBin(t *testing.T) {
	ctx := context.Background()
	store, backend := NewMemoryStore(), NewMemoryBackend()
	files := NewAssetServer(backend, store, nil)
	svc := NewService(store, backend, NewURLBuilder("https://cdn.test"), WithPreview(files.ServePreview))
	small := pngBytes(t, 4, 4)
	wide := mustAdd(t, svc, tenantA, testfake.Band(0).Name+".png", photoPNG(t), nil)
	narrow := mustAdd(t, svc, tenantA, testfake.Band(1).Name+".png", small, nil)
	pdf := mustAdd(t, svc, tenantA, testfake.Band(2).Name+".pdf", pdfBytes, nil)
	for _, a := range []Asset{wide, narrow, pdf} {
		if _, err := svc.Delete(ctx, tenantA, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	preview := func(s *Service, tenant, id uuid.UUID) (*httptest.ResponseRecorder, error) {
		rec := httptest.NewRecorder()
		_, err := s.ServePreview(rec, httptest.NewRequest(http.MethodGet, "/", nil), tenant, id)
		return rec, err
	}
	for _, c := range []struct {
		name string
		id   uuid.UUID
		mime string
	}{{"a wide image", wide.ID, "image/webp"}, {"a narrow image", narrow.ID, "image/png"}} {
		rec, err := preview(svc, tenantA, c.id)
		if err != nil || rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != c.mime || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s = %d %v, %v", c.name, rec.Code, rec.Header(), err)
		}
		if c.id == narrow.ID && !bytes.Equal(rec.Body.Bytes(), small) {
			t.Errorf("%s is not served as it is", c.name)
		}
	}
	for name, c := range map[string]struct {
		svc        *Service
		tenant, id uuid.UUID
		want       error
	}{
		"a file with no picture":       {svc, tenantA, pdf.ID, ErrNotFound},
		"another project's file":       {svc, tenantB, wide.ID, ErrNotFound},
		"storage that serves no bytes": {NewService(store, backend, NewURLBuilder("https://cdn.test")), tenantA, wide.ID, ErrNotServable},
	} {
		if rec, err := preview(c.svc, c.tenant, c.id); !errors.Is(err, c.want) || rec.Body.Len() != 0 {
			t.Errorf("%s: %v with %d bytes, want %v", name, err, rec.Body.Len(), c.want)
		}
	}
}

// Anyone may ask for any key: one that no file can have is answered without
// the database (this store has none, so a query would panic).
func TestPostgresLiveKeyAsksNothingForAKeyNoFileHas(t *testing.T) {
	own := tenantA.String()
	for _, key := range []string{"", "t/x.png", "../" + own, own[1:] + "/x.png", own + "/\x00.png", own + "/\xff.png"} {
		if live, err := (&PostgresStore{}).LiveKey(context.Background(), key); live || err != nil {
			t.Errorf("LiveKey(%q) = %v, %v; want false", key, live, err)
		}
	}
}

// A visitor who leaves during the lookup is no fault to log, and there is
// nobody to answer; a lookup that fails for a visitor who is there is.
func TestALookupTheVisitorLeftIsNotLogged(t *testing.T) {
	var log bytes.Buffer
	left := liveKeyFunc(func(ctx context.Context, _ string) (bool, error) {
		return false, fmt.Errorf("begin: %w", context.Cause(ctx))
	})
	h := NewAssetServer(NewMemoryBackend(), left, nil, WithWarmLogger(slog.New(slog.NewTextHandler(&log, nil))))
	ctx, leave := context.WithCancel(context.Background())
	leave()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, AssetPath+variantKey, nil).WithContext(ctx))
	if log.Len() != 0 {
		t.Errorf("logged %s", log.String())
	}
}

type liveKeyFunc func(context.Context, string) (bool, error)

func (f liveKeyFunc) LiveKey(ctx context.Context, key string) (bool, error) { return f(ctx, key) }
