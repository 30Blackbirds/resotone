package jobs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"
)

func TestExpired(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Second), now.Add(time.Second)
	for name, c := range map[string]struct {
		job  Job
		want bool
	}{
		"kept":            {Job{State: Done, StorageKey: "k", ExpiresAt: &future}, false},
		"its time is up":  {Job{State: Done, StorageKey: "k", ExpiresAt: &past}, true},
		"file is deleted": {Job{State: Done, ExpiresAt: &future}, true},
		"still running":   {Job{State: Running, StorageKey: "k"}, false},
		"failed":          {Job{State: Failed}, false},
	} {
		if got := c.job.Expired(now); got != c.want {
			t.Errorf("%s: Expired = %v", name, got)
		}
	}
}

func TestAPanicIsAFailure(t *testing.T) {
	if _, err := safely(func() (int64, error) { panic("boom") }); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("a panic = %v", err)
	}
}

func TestSizeBucket(t *testing.T) {
	const mb = 1 << 20
	for n, want := range map[int64]string{
		0: "<1MB", mb: "1-10MB", 10 * mb: "10-100MB", 100 * mb: "100MB-1GB", 1024 * mb: "1-10GB", 10240 * mb: ">10GB",
	} {
		if got := SizeBucket(n); got != want {
			t.Errorf("SizeBucket(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestFailureKeepsItsReason(t *testing.T) {
	reason := errors.New("no room")
	err := &Failure{Code: "storage_full", Err: reason}
	if !errors.Is(err, reason) || err.Error() != "storage_full: no room" {
		t.Errorf("failure = %q", err)
	}
}

func TestPercentIsWholeOnlyWhenDone(t *testing.T) {
	for want, j := range map[int]Job{
		0:   {State: Queued},
		50:  {State: Running, Done: 1, Total: 2},
		99:  {State: Running, Done: 7, Total: 7},
		100: {State: Done},
	} {
		if got := j.Percent(); got != want {
			t.Errorf("%+v is at %d %%, want %d", j, got, want)
		}
	}
}

// The progress of a file adds up to what was counted for it, also when it is
// not of the size the database has.
func TestAFileIsCopiedInSteps(t *testing.T) {
	const size = 3*bytesPerStep + 7
	for name, stored := range map[string]int64{"as counted": size, "shorter": 5, "longer": 9 * bytesPerStep, "empty": 0} {
		data := bytes.Repeat([]byte("x"), int(stored))
		var out bytes.Buffer
		var steps int64
		n, err := CopyFile(context.Background(), &out, bytes.NewReader(data), size, func(s int64) { steps += s })
		if err != nil || n != stored || !bytes.Equal(out.Bytes(), data) || steps != FileSteps(size) {
			t.Errorf("%s: %d bytes, %d steps of %d, %v", name, n, steps, FileSteps(size), err)
		}
	}
}

func TestACopyStopsWithItsJobAndOnAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	data := bytes.NewReader(make([]byte, 4*bytesPerStep))
	n, err := CopyFile(ctx, io.Discard, data, data.Size(), func(int64) { cancel() })
	if !errors.Is(err, context.Canceled) || n != bytesPerStep {
		t.Errorf("a stopped job copied %d bytes, %v", n, err)
	}
	broken := iotest.ErrReader(syscall.ENOSPC)
	_, err = CopyFile(context.Background(), io.Discard, broken, 1, func(int64) {})
	var f *Failure
	if !errors.As(StorageErr(err), &f) || f.Code != CodeStorageFull {
		t.Errorf("a full storage = %v", err)
	}
	if other := errors.New("other"); !errors.Is(StorageErr(other), other) || errors.As(StorageErr(other), &f) {
		t.Error("another error was changed")
	}
}
