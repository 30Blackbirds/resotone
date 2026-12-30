package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"syscall"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
)

// brokenStore is a storage that cannot make, or cannot finish, a file.
type brokenStore struct {
	media.PrivateStore
	create, write error
}

func (b brokenStore) Create(string) (io.WriteCloser, error) { return b, b.create }
func (b brokenStore) Write([]byte) (int, error)             { return 0, b.write }
func (b brokenStore) Close() error                          { return nil }

func TestAFullStorageHasItsOwnCode(t *testing.T) {
	e := &Exporter{Files: brokenStore{create: &errWrap{syscall.ENOSPC}}}
	_, err := e.run(context.Background(), jobs.Job{}, func(int64, int64) {})
	var f *jobs.Failure
	if !errors.As(err, &f) || f.Code != jobs.CodeStorageFull {
		t.Errorf("a full disk = %v", err)
	}
	e.Files = brokenStore{create: errors.New("no such mount")}
	if _, err := e.run(context.Background(), jobs.Job{}, func(int64, int64) {}); err == nil || errors.As(err, &f) && f.Code != jobs.CodeStorageFull {
		t.Errorf("another failure = %v", err)
	}
}

type errWrap struct{ error }

func (e *errWrap) Unwrap() error { return e.error }

func TestEveryArchiveHasItsOwnFile(t *testing.T) {
	key := (&Exporter{}).Handler().Key
	j := jobs.Job{ID: uuid.New(), TenantID: uuid.New()}
	a, b := key(j), key(j)
	if a == b || !strings.HasPrefix(a, "exports/"+j.TenantID.String()+"/") {
		t.Errorf("keys = %s, %s", a, b)
	}
}

// A file goes into the archive, one the storage lacks is written down, and the
// progress is what was counted for both.
func TestTheManifestSaysWhichFilesWereMissing(t *testing.T) {
	files := media.NewMemoryBackend()
	if err := files.Put(context.Background(), "k", "image/png", []byte("bytes")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	a := &archive{zip: zip.NewWriter(&out), progress: func(int64, int64) {}}
	e := &Exporter{Files: files}
	kept, lost := listed{ID: uuid.New(), Path: "media/a.png", Key: "k", Size: 5}, listed{ID: uuid.New(), Path: "media/b.png", Key: "gone", Size: 200 << 10}
	for _, l := range []listed{kept, lost} {
		if err := e.copyFile(context.Background(), a, l); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(a.writeManifest(), a.zip.Close()); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.NewDecoder(f).Decode(&m); err != nil {
		t.Fatal(err)
	}
	if m.Media.Count != 1 || len(m.Media.Missing) != 1 || m.Media.Missing[0].ID != lost.ID || a.done != jobs.FileSteps(kept.Size)+jobs.FileSteps(lost.Size) {
		t.Errorf("media = %+v, %d steps", m.Media, a.done)
	}
}
