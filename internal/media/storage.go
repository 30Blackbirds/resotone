package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/observability"
)

// StorageBackend stores asset bytes under a key. The metadata lives in the
// asset Store; the bytes live here (Bunny Storage in prod, in-memory in dev/test).
type StorageBackend interface {
	Put(ctx context.Context, key, mime string, data []byte) error
	// Delete removes the bytes under key. A key that holds nothing is not an
	// error, so a delete that is tried again after a failure ends in success.
	Delete(ctx context.Context, key string) error
	Name() string
}

// MemoryBackend keeps bytes in memory (dev/test). NOT persistent.
type MemoryBackend struct {
	mu      sync.RWMutex
	objects map[string][]byte
}

// NewMemoryBackend constructs an empty in-memory backend.
func NewMemoryBackend() *MemoryBackend { return &MemoryBackend{objects: map[string][]byte{}} }

// Put stores a copy of data under key.
func (b *MemoryBackend) Put(_ context.Context, key, _ string, data []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[key] = append([]byte(nil), data...)
	return nil
}

// Delete removes the bytes under key.
func (b *MemoryBackend) Delete(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objects, key)
	return nil
}

// Name identifies the backend.
func (b *MemoryBackend) Name() string { return "memory" }

// nopSeekCloser adds a no-op Close to a bytes.Reader so the in-memory backend
// satisfies ByteServer and the same asset route serves dev and disk deploys.
type nopSeekCloser struct{ *bytes.Reader }

func (nopSeekCloser) Close() error { return nil }

// Open returns the stored bytes for key, or fs.ErrNotExist.
func (b *MemoryBackend) Open(key string) (io.ReadSeekCloser, int64, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	v, ok := b.objects[key]
	if !ok {
		return nil, 0, fs.ErrNotExist
	}
	return nopSeekCloser{bytes.NewReader(v)}, int64(len(v)), nil
}

// memoryFile is a file being written; Close stores it.
type memoryFile struct {
	bytes.Buffer
	b   *MemoryBackend
	key string
}

func (f *memoryFile) Close() error { return f.b.Put(context.Background(), f.key, "", f.Bytes()) }

// Create implements PrivateStore. Like everything in this backend, the file is
// in memory.
func (b *MemoryBackend) Create(key string) (io.WriteCloser, error) {
	if _, ok := b.Get(key); ok {
		return nil, fs.ErrExist
	}
	return &memoryFile{b: b, key: key}, nil
}

// Get returns stored bytes (test introspection).
func (b *MemoryBackend) Get(key string) ([]byte, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	v, ok := b.objects[key]
	return v, ok
}

// BunnyBackend uploads to Bunny Storage via the Storage API (HTTP PUT with an
// AccessKey header). Endpoint + zone + access key come from trusted config
// ([infra]/SOPS), never from request input.
type BunnyBackend struct {
	endpoint  string // e.g. "storage.bunnycdn.com" or a regional host
	zone      string
	accessKey string
	client    *http.Client
}

// NewBunnyBackend constructs a Bunny Storage backend.
func NewBunnyBackend(endpoint, zone, accessKey string) *BunnyBackend {
	return &BunnyBackend{
		endpoint:  endpoint,
		zone:      zone,
		accessKey: accessKey,
		client:    &http.Client{Timeout: 30 * time.Second, Transport: observability.Transport(nil)},
	}
}

// Name identifies the backend.
func (b *BunnyBackend) Name() string { return "bunny" }

// Put uploads data to https://{endpoint}/{zone}/{key}.
func (b *BunnyBackend) Put(ctx context.Context, key, mime string, data []byte) error {
	_, err := b.do(ctx, http.MethodPut, key, mime, data)
	return err
}

// Delete removes https://{endpoint}/{zone}/{key}. Not found is success.
func (b *BunnyBackend) Delete(ctx context.Context, key string) error {
	status, err := b.do(ctx, http.MethodDelete, key, "", nil)
	if status == http.StatusNotFound {
		return nil
	}
	return err
}

// do sends one Storage API request. Any status from 300 up is an error; the
// status is returned with it so a caller can accept one of them.
func (b *BunnyBackend) do(ctx context.Context, method, key, mime string, data []byte) (int, error) {
	// endpoint+zone come from trusted infra config (SOPS), not user input; the
	// key is sanitized by the media service before reaching here.
	url := fmt.Sprintf("https://%s/%s/%s", b.endpoint, b.zone, key)
	op := strings.ToLower(method)
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("media: bunny %s request: %w", op, err)
	}
	req.Header.Set("AccessKey", b.accessKey)
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("media: bunny %s: %w", op, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return resp.StatusCode, fmt.Errorf("media: bunny %s status %d: %s", op, resp.StatusCode, body)
	}
	return resp.StatusCode, nil
}

// ErrBadKey names a storage key that must never reach the filesystem. The disk
// backend turns a key into a path, so a key that climbs out of the root is the
// whole hazard. The media service builds keys itself (tenant/uuid-name.ext), so
// a rejected key means a bug in this repo rather than something a client sent —
// but the check lives at the boundary that does the damage, because whoever
// copies this backend into another project will not have read the service.
var ErrBadKey = errors.New("media: unsafe storage key")

// safeKey refuses any key that is not already a clean relative slash-path.
// path.Clean would happily ABSORB a climb ("a/../../b" becomes "b"), which
// turns an attack into a silent read of a different object; comparing against
// the input rejects it instead.
func safeKey(key string) (string, error) {
	if key == "" || strings.ContainsAny(key, `\\`+"\x00") {
		return "", ErrBadKey
	}
	clean := strings.TrimPrefix(path.Clean("/"+key), "/")
	if clean == "" || clean != key {
		return "", ErrBadKey
	}
	// A segment starting with a dot is never an upload: the service names
	// objects <tenant>/<uuid>-<name>. Dot names are the backend's own (an
	// upload's temp file, the variant cache), and must not be reachable as if
	// they were one.
	for _, seg := range strings.Split(clean, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", ErrBadKey
		}
	}
	return clean, nil
}

// ByteServer is a StorageBackend that can also read its bytes back, so Resotone
// can serve /_assets itself. BunnyBackend deliberately does not implement it:
// its bytes are served by the CDN, and pulling them back through the origin
// would defeat the point of having a CDN at all.
type ByteServer interface {
	StorageBackend
	Open(key string) (io.ReadSeekCloser, int64, error)
}

// PrivateStore is a ByteServer that also keeps a file no address leads to: the
// only way out of it is Open, since the asset route serves the files of the
// library and nothing else (LiveKeys). BunnyBackend is none:
// everything in its zone is public on the CDN.
type PrivateStore interface {
	ByteServer
	// Create starts a new file that is written as it is made, so its size is
	// not bound by memory. The file is whole once Close has returned nil; the
	// caller deletes one it gives up. A key that holds a file is refused with
	// fs.ErrExist.
	Create(key string) (io.WriteCloser, error)
}

// DiskBackend stores asset bytes on the local filesystem under a root
// directory. It is what makes Resotone self-hostable without a CDN account: a
// mounted volume is the only dependency, and the bytes survive a restart —
// which the in-memory backend does not.
//
// Every path operation goes through os.Root, so the root is enforced by the
// KERNEL rather than by safeKey's string check. Both are kept: safeKey rejects
// a malformed key early and with a distinguishable error, while os.Root is what
// still holds if safeKey is ever weakened, or if a symlink inside the volume
// points somewhere else — a case no amount of key parsing can see.
type DiskBackend struct {
	root *os.Root
	dir  string
}

// NewDiskBackend constructs a disk backend rooted at dir, creating it if needed.
func NewDiskBackend(dir string) (*DiskBackend, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("media: disk root: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("media: disk root: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("media: disk root: %w", err)
	}
	return &DiskBackend{root: root, dir: abs}, nil
}

// Name identifies the backend.
func (b *DiskBackend) Name() string { return "disk" }

// Close releases the root directory handle.
func (b *DiskBackend) Close() error { return b.root.Close() }

// place is the path of a key to write to, with its directory made.
func (b *DiskBackend) place(key string) (string, error) {
	name, err := safeKey(key)
	if err != nil {
		return "", err
	}
	if dir := path.Dir(name); dir != "." {
		if err := b.root.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("media: disk put: %w", err)
		}
	}
	return name, nil
}

// Create implements PrivateStore.
func (b *DiskBackend) Create(key string) (io.WriteCloser, error) {
	name, err := b.place(key)
	if err != nil {
		return nil, err
	}
	f, err := b.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("media: disk create: %w", err)
	}
	return f, nil
}

// Put writes data under key. The write is atomic — a uniquely named temp file
// in the target directory, then a rename — so a reader never observes a
// half-written asset and a failed upload leaves no truncated file behind under
// the real name.
func (b *DiskBackend) Put(_ context.Context, key, _ string, data []byte) error {
	name, err := b.place(key)
	if err != nil {
		return err
	}
	tmp := path.Join(path.Dir(name), ".upload-"+uuid.NewString())
	// O_EXCL makes the create fail rather than clobber, so two uploads racing on
	// the same name cannot write into one file.
	f, err := b.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("media: disk put: %w", err)
	}
	defer func() { _ = b.root.Remove(tmp) }() // a no-op once the rename succeeded
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("media: disk put: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("media: disk put: %w", err)
	}
	if err := b.root.Rename(tmp, name); err != nil {
		return fmt.Errorf("media: disk put: %w", err)
	}
	return nil
}

// Delete removes the file under key. A missing file is success.
func (b *DiskBackend) Delete(_ context.Context, key string) error {
	name, err := safeKey(key)
	if err != nil {
		return err
	}
	if err := b.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("media: disk delete: %w", err)
	}
	return nil
}

// Open returns the stored bytes for key. A missing object reports fs.ErrNotExist
// so the caller can answer 404 without inspecting the message.
func (b *DiskBackend) Open(key string) (io.ReadSeekCloser, int64, error) {
	name, err := safeKey(key)
	if err != nil {
		return nil, 0, err
	}
	f, err := b.root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if st.IsDir() {
		_ = f.Close()
		return nil, 0, fs.ErrNotExist
	}
	return f, st.Size(), nil
}
