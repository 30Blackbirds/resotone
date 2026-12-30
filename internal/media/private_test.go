package media

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"testing"
)

// Both backends that can keep a file private write it as it is made, and never
// over another. Bunny's files are all public, so it is no such store.
func TestPrivateStore(t *testing.T) {
	disk, err := NewDiskBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = disk.Close() })
	for _, b := range []PrivateStore{NewMemoryBackend(), disk} {
		const key = "exports/p/a.zip"
		f, err := b.Create(key)
		if err != nil {
			t.Fatalf("%s: %v", b.Name(), err)
		}
		for _, part := range []string{"one ", "two"} {
			if _, err := io.WriteString(f, part); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		r, size, err := b.Open(key)
		if err != nil || size != 7 {
			t.Fatalf("%s: open = %d bytes, %v", b.Name(), size, err)
		}
		if got, _ := io.ReadAll(r); string(got) != "one two" {
			t.Errorf("%s: %q", b.Name(), got)
		}
		_ = r.Close()
		if _, err := b.Create(key); !errors.Is(err, fs.ErrExist) {
			t.Errorf("%s: a second file under the key: %v", b.Name(), err)
		}
		if err := b.Delete(context.Background(), key); err != nil {
			t.Error(err)
		}
	}
	if _, err := disk.Create("../a"); !errors.Is(err, ErrBadKey) {
		t.Errorf("a key that climbs: %v", err)
	}
	if _, ok := StorageBackend(NewBunnyBackend("", "", "")).(PrivateStore); ok {
		t.Error("bunny is taken for a storage that keeps a file private")
	}
}
