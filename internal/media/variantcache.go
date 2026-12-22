package media

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// VariantCacheDir is the directory, inside the disk backend's root, that holds
// cached variants when no other directory is configured. It starts with a dot,
// and safeKey refuses every key with a dot-led segment, so nothing in it can be
// served through /_assets as if it were an upload.
const VariantCacheDir = ".variants"

// VariantCache keeps computed image variants so a repeated request is answered
// without decoding. It holds at most a fixed number of bytes and evicts the
// least recently used variant first.
//
// A cache entry is named by the storage key of its source and the canonical
// parameters of the rendering. The storage key starts with the tenant id, so a
// variant of one tenant's asset can never be found under another tenant's key.
// The handler looks in the cache only after the source has been opened, so a
// variant is never served for a source that is gone.
type VariantCache struct {
	store cacheStore
	max   int64

	mu      sync.Mutex
	size    int64
	lru     *list.List // front: most recently used; values are *cacheEntry
	entries map[string]*list.Element
	stats   VariantCacheStats
}

// VariantCacheStats counts what the cache did since it was created.
type VariantCacheStats struct {
	Hits, Misses, Stores, Evictions int64
	Entries                         int
	Bytes                           int64
}

type cacheEntry struct {
	id   string
	size int64
}

// cacheStore is where the variant bytes live. The LRU bookkeeping is the same
// for memory and disk; only the bytes move.
type cacheStore interface {
	read(id string) ([]byte, error)
	write(id string, data []byte) error
	remove(id string) error
}

// variantCacheID names one rendering of one stored object. Both halves are
// hashes so the id is a fixed-length, path-safe name whatever the key holds.
// The source half comes first, so every variant of one source shares a
// directory and can be found again by the key alone.
func variantCacheID(key, canonical string) string {
	v := sha256.Sum256([]byte(variantVersion + "\x00" + canonical))
	return variantSourcePrefix(key) + hex.EncodeToString(v[:16])
}

// variantSourcePrefix is what every variant id of the stored object key
// starts with.
func variantSourcePrefix(key string) string {
	src := sha256.Sum256([]byte(key))
	return hex.EncodeToString(src[:16]) + "/"
}

// RemoveSource deletes every cached variant of the stored object key. It is
// called once the object's own bytes are deleted, so no variant outlives its
// source. A source with no variants is not an error.
func (c *VariantCache) RemoveSource(key string) error {
	prefix := variantSourcePrefix(key)
	c.mu.Lock()
	var ids []string
	for id, el := range c.entries {
		if strings.HasPrefix(id, prefix) {
			ids = append(ids, id)
			c.drop(el)
		}
	}
	c.mu.Unlock()
	var errs []error
	for _, id := range ids {
		if err := c.store.remove(id); err != nil {
			errs = append(errs, fmt.Errorf("media: remove variant: %w", err))
		}
	}
	return errors.Join(errs...)
}

// NewMemoryVariantCache returns a cache that keeps up to maxBytes of variants
// in memory. It goes with the in-memory storage backend.
func NewMemoryVariantCache(maxBytes int64) *VariantCache {
	return newVariantCache(&memoryCacheStore{m: map[string][]byte{}}, maxBytes)
}

// NewDiskVariantCache returns a cache that keeps up to maxBytes of variants in
// dir, creating it if needed. Variants already in dir from an earlier run are
// kept, oldest first in line for eviction; leftovers of an interrupted write
// are removed.
func NewDiskVariantCache(dir string, maxBytes int64) (*VariantCache, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("media: variant cache: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("media: variant cache: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("media: variant cache: %w", err)
	}
	store := &diskCacheStore{root: root}
	c := newVariantCache(store, maxBytes)
	if err := c.load(store); err != nil {
		_ = root.Close()
		return nil, err
	}
	return c, nil
}

func newVariantCache(store cacheStore, maxBytes int64) *VariantCache {
	return &VariantCache{store: store, max: maxBytes, lru: list.New(), entries: map[string]*list.Element{}}
}

// Stats reports the counters and the current size.
func (c *VariantCache) Stats() VariantCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.stats
	s.Entries, s.Bytes = len(c.entries), c.size
	return s
}

// Close releases the directory handle of a disk cache.
func (c *VariantCache) Close() error {
	if d, ok := c.store.(*diskCacheStore); ok {
		return d.root.Close()
	}
	return nil
}

// get returns the bytes cached under id.
func (c *VariantCache) get(id string) ([]byte, bool) {
	c.mu.Lock()
	el, ok := c.entries[id]
	if !ok {
		c.stats.Misses++
		c.mu.Unlock()
		return nil, false
	}
	c.lru.MoveToFront(el)
	c.mu.Unlock()

	data, err := c.store.read(id)
	if err != nil {
		// Evicted between the lookup and the read, or removed by hand: a
		// miss, and the index forgets it.
		c.mu.Lock()
		if cur, ok := c.entries[id]; ok && cur == el {
			c.drop(el)
		}
		c.stats.Misses++
		c.mu.Unlock()
		return nil, false
	}
	c.mu.Lock()
	c.stats.Hits++
	c.mu.Unlock()
	return data, true
}

// put stores data under id, then evicts the least recently used variants
// until the cache is within its cap again. A variant larger than an eighth of
// the cap is not kept: one such entry would push out many ordinary ones.
func (c *VariantCache) put(id string, data []byte) {
	size := int64(len(data))
	if size == 0 || size > c.max/8 {
		return
	}
	if err := c.store.write(id, data); err != nil {
		return // a cache that cannot write is a cache that misses
	}
	c.mu.Lock()
	if el, ok := c.entries[id]; ok {
		c.lru.MoveToFront(el)
		c.mu.Unlock()
		return
	}
	c.entries[id] = c.lru.PushFront(&cacheEntry{id: id, size: size})
	c.size += size
	c.stats.Stores++
	victims := c.evictLocked()
	c.mu.Unlock()
	c.removeAll(victims)
}

// evictLocked unlinks entries from the back until the cache fits and returns
// their ids; the caller removes the bytes after letting go of the lock.
func (c *VariantCache) evictLocked() []string {
	var victims []string
	for c.size > c.max {
		el := c.lru.Back()
		if el == nil {
			break
		}
		victims = append(victims, el.Value.(*cacheEntry).id)
		c.drop(el)
		c.stats.Evictions++
	}
	return victims
}

func (c *VariantCache) drop(el *list.Element) {
	e := el.Value.(*cacheEntry)
	c.lru.Remove(el)
	delete(c.entries, e.id)
	c.size -= e.size
}

func (c *VariantCache) removeAll(ids []string) {
	for _, id := range ids {
		_ = c.store.remove(id)
	}
}

// load indexes the variants a disk cache already holds, oldest first, so they
// are evicted before anything this run computes.
func (c *VariantCache) load(d *diskCacheStore) error {
	type found struct {
		id   string
		size int64
		mod  time.Time
	}
	var all []found
	err := fs.WalkDir(d.root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		if strings.HasPrefix(path.Base(p), ".") {
			_ = d.root.Remove(p) // an interrupted write
			return nil
		}
		id, ok := d.idFor(p)
		if !ok {
			return nil // not ours; leave it alone
		}
		info, err := e.Info()
		if err != nil {
			return nil //nolint:nilerr // vanished while walking: nothing to index
		}
		all = append(all, found{id, info.Size(), info.ModTime()})
		return nil
	})
	if err != nil {
		return fmt.Errorf("media: variant cache: %w", err)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].mod.Before(all[j].mod) })
	for _, f := range all {
		c.entries[f.id] = c.lru.PushFront(&cacheEntry{id: f.id, size: f.size})
		c.size += f.size
	}
	c.removeAll(c.evictLocked())
	c.stats.Evictions = 0 // trimming to a lowered cap at boot is not traffic
	return nil
}

type memoryCacheStore struct {
	mu sync.RWMutex
	m  map[string][]byte
}

func (s *memoryCacheStore) read(id string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return v, nil
}

func (s *memoryCacheStore) write(id string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[id] = data
	return nil
}

func (s *memoryCacheStore) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
	return nil
}

// diskCacheStore keeps each variant in its own file, <src[:2]>/<src>/<variant>,
// below a root the kernel enforces (os.Root), like DiskBackend.
type diskCacheStore struct {
	root *os.Root
}

func (s *diskCacheStore) file(id string) string {
	return id[:2] + "/" + id
}

// idFor turns a path found on disk back into an id, refusing anything that
// is not a name this store would have written.
func (s *diskCacheStore) idFor(p string) (string, bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 3 || len(parts[1]) != 32 || len(parts[2]) != 32 || parts[0] != parts[1][:2] {
		return "", false
	}
	for _, h := range parts[1:] {
		if _, err := hex.DecodeString(h); err != nil {
			return "", false
		}
	}
	return parts[1] + "/" + parts[2], true
}

func (s *diskCacheStore) read(id string) ([]byte, error) {
	data, err := s.root.ReadFile(s.file(id))
	if err != nil {
		return nil, err
	}
	// Recency survives a restart: load orders by modification time.
	now := time.Now()
	_ = s.root.Chtimes(s.file(id), now, now)
	return data, nil
}

// write is atomic, like DiskBackend.Put: a temp file in the target directory,
// then a rename, so a reader never sees half a variant.
func (s *diskCacheStore) write(id string, data []byte) error {
	name := s.file(id)
	dir := path.Dir(name)
	if err := s.root.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := path.Join(dir, ".tmp-"+uuid.NewString())
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = s.root.Remove(tmp) }()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return s.root.Rename(tmp, name)
}

func (s *diskCacheStore) remove(id string) error {
	name := s.file(id)
	err := s.root.Remove(name)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	// The source's directory goes once its last variant does; while other
	// variants are in it the remove fails, which is the point.
	_ = s.root.Remove(path.Dir(name))
	return err
}
