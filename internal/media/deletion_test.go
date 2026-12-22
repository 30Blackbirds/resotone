package media

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Every backend deletes what it stored, and deleting what is not there is
// success, so a retried delete ends.
func TestEveryBackendDeletesAndToleratesAMissingKey(t *testing.T) {
	ctx := context.Background()
	disk, err := NewDiskBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = disk.Close() }()
	for _, b := range []ByteServer{NewMemoryBackend(), disk} {
		t.Run(b.Name(), func(t *testing.T) {
			key := tenantA.String() + "/a-stage.png"
			if err := b.Put(ctx, key, "image/png", []byte("bytes")); err != nil {
				t.Fatal(err)
			}
			if err := b.Delete(ctx, key); err != nil {
				t.Fatalf("delete: %v", err)
			}
			if _, _, err := b.Open(key); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("open after delete: %v", err)
			}
			if err := b.Delete(ctx, key); err != nil {
				t.Errorf("deleting a missing key: %v", err)
			}
		})
	}
}

// The disk backend refuses a key that climbs out of its root, as Put does.
func TestDiskDeleteRefusesAnUnsafeKey(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(filepath.Dir(dir), "outside-"+filepath.Base(dir))
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(outside) }()
	disk, err := NewDiskBackend(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = disk.Close() }()
	if err := disk.Delete(context.Background(), "../"+filepath.Base(outside)); !errors.Is(err, ErrBadKey) {
		t.Errorf("delete outside the root = %v, want ErrBadKey", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("the file outside the root is gone: %v", err)
	}
}

// Bunny deletes with an HTTP DELETE carrying the access key; not found is
// success, any other failure an error.
func TestBunnyDelete(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+" "+r.Header.Get("AccessKey"))
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/gone.png"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/broken.png"):
			http.Error(w, "storage down", http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()
	b := NewBunnyBackend(srv.Listener.Addr().String(), "zone", "secret-key")
	b.client = srv.Client()
	ctx := context.Background()
	if err := b.Delete(ctx, "t/a.png"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if err := b.Delete(ctx, "t/gone.png"); err != nil {
		t.Errorf("delete of a missing file: %v", err)
	}
	if err := b.Delete(ctx, "t/broken.png"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("delete while storage fails = %v", err)
	}
	if err := b.Put(ctx, "t/new.png", "image/png", []byte("x")); err != nil {
		t.Errorf("put: %v", err)
	}
	want := []string{
		"DELETE /zone/t/a.png secret-key", "DELETE /zone/t/gone.png secret-key",
		"DELETE /zone/t/broken.png secret-key", "PUT /zone/t/new.png secret-key",
	}
	if strings.Join(seen, "|") != strings.Join(want, "|") {
		t.Errorf("requests = %v, want %v", seen, want)
	}
}

// flakyBackend fails every delete while down is set.
type flakyBackend struct {
	*MemoryBackend
	mu      sync.Mutex
	down    bool
	deletes int
}

func (b *flakyBackend) Delete(ctx context.Context, key string) error {
	b.mu.Lock()
	b.deletes++
	down := b.down
	b.mu.Unlock()
	if down {
		return errors.New("storage down")
	}
	return b.MemoryBackend.Delete(ctx, key)
}

func (b *flakyBackend) setDown(v bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = v
}

// clockAt is a settable clock shared by the store and the service.
type clockAt struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clockAt) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clockAt) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newDeletionService(t *testing.T) (*Service, *MemoryStore, *flakyBackend, *clockAt) {
	t.Helper()
	clock := &clockAt{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	store := NewMemoryStore()
	store.now = clock.Now
	backend := &flakyBackend{MemoryBackend: NewMemoryBackend()}
	svc := NewService(store, backend, NewURLBuilder("https://cdn.test"), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	svc.now = clock.Now
	return svc, store, backend, clock
}

// Removing a file for good removes its record and its bytes. A file that is
// not in the bin is refused, and so is another project's file.
func TestPurgeRemovesTheRecordAndTheBytes(t *testing.T) {
	ctx := context.Background()
	svc, store, backend, _ := newDeletionService(t)
	a := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 4, 4), nil)
	if _, err := svc.Purge(ctx, tenantA, a.ID); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("purging a live file = %v, want ErrNotDeleted", err)
	}
	if _, err := svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Purge(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another project purging the file = %v, want ErrNotFound", err)
	}
	if _, err := svc.Purge(ctx, tenantA, a.ID); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if _, ok := backend.Get(a.StorageKey); ok {
		t.Error("the bytes are still stored")
	}
	if _, err := svc.Restore(ctx, tenantA, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("restore after purge = %v, want ErrNotFound", err)
	}
	if due, _ := store.DueDeletions(ctx, 10); len(due) != 0 {
		t.Errorf("queue after a delete that worked = %v", due)
	}
}

// When the backend fails, the record is still removed, so nothing points at
// the file; the bytes stay queued and a later sweep deletes them once the
// backend works and the retry is due.
func TestAFailedDeleteIsRetriedBySweep(t *testing.T) {
	ctx := context.Background()
	svc, store, backend, clock := newDeletionService(t)
	a := mustAdd(t, svc, tenantA, "rider.png", pngBytes(t, 4, 4), nil)
	if _, err := svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	backend.setDown(true)
	if _, err := svc.Purge(ctx, tenantA, a.ID); err != nil {
		t.Fatalf("purge while storage is down: %v", err)
	}
	if _, err := store.Get(ctx, tenantA, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the record survived: %v", err)
	}
	if _, ok := backend.Get(a.StorageKey); !ok {
		t.Fatal("the bytes went although the backend failed")
	}
	if n, err := svc.SweepDeletions(ctx); n != 0 || err != nil {
		t.Errorf("sweep before the retry is due = %d, %v", n, err)
	}
	clock.add(retryAfter(1))
	if n, err := svc.SweepDeletions(ctx); n != 0 || err == nil {
		t.Errorf("sweep while storage is still down = %d, %v", n, err)
	}
	clock.add(retryAfter(2))
	due, _ := store.DueDeletions(ctx, 10)
	if len(due) != 1 || due[0].Attempts != 2 || due[0].Key != a.StorageKey {
		t.Fatalf("queue after two failures = %+v", due)
	}
	backend.setDown(false)
	if n, err := svc.SweepDeletions(ctx); n != 1 || err != nil {
		t.Fatalf("sweep once storage works = %d, %v", n, err)
	}
	if _, ok := backend.Get(a.StorageKey); ok {
		t.Error("the bytes are still stored after the sweep")
	}
	if due, _ := store.DueDeletions(ctx, 10); len(due) != 0 {
		t.Errorf("queue after the sweep = %v", due)
	}
}

// Replacing a file's bytes deletes the old bytes, and a failure there leaves
// the replace done and the old bytes queued.
func TestReplaceQueuesTheOldBytes(t *testing.T) {
	ctx := context.Background()
	svc, store, backend, _ := newDeletionService(t)
	a := mustAdd(t, svc, tenantA, "poster.png", pngBytes(t, 4, 4), nil)
	backend.setDown(true)
	got, err := svc.Replace(ctx, tenantA, a.ID, "poster.png", pngBytes(t, 8, 8))
	if err != nil {
		t.Fatalf("replace while storage is down: %v", err)
	}
	if _, ok := backend.Get(got.StorageKey); !ok {
		t.Error("the new bytes are not stored")
	}
	if due := queuedKeys(store); len(due) != 1 || due[0] != a.StorageKey {
		t.Errorf("queued = %v, want the old key", due)
	}
}

func TestRetryAfterDoublesUpToSixHours(t *testing.T) {
	for attempts, want := range map[int]time.Duration{
		1: time.Minute, 2: 2 * time.Minute, 3: 4 * time.Minute, 9: 256 * time.Minute, 10: 6 * time.Hour, 50: 6 * time.Hour,
	} {
		if got := retryAfter(attempts); got != want {
			t.Errorf("retryAfter(%d) = %s, want %s", attempts, got, want)
		}
	}
}

// The server's loop sweeps on every tick and stops with its context.
func TestRunDeletionsSweepsUntilStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	svc, store, backend, _ := newDeletionService(t)
	a := mustAdd(t, svc, tenantA, "flyer.png", pngBytes(t, 4, 4), nil)
	if _, err := svc.Delete(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	backend.setDown(true)
	if _, err := svc.Purge(ctx, tenantA, a.ID); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	q := store.deletions[a.StorageKey]
	q.next = time.Time{}
	store.deletions[a.StorageKey] = q
	store.mu.Unlock()
	backend.setDown(false)
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.RunDeletions(ctx, time.Millisecond)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := backend.Get(a.StorageKey); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the loop never deleted the queued file")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
}

// queuedKeys are the keys in the memory store's deletion queue, due or not.
func queuedKeys(s *MemoryStore) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []string{}
	for k := range s.deletions {
		out = append(out, k)
	}
	return out
}
