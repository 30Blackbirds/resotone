package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
)

// CodeStorageFull is the error code of a job for which the storage had no room.
const CodeStorageFull = "storage_full"

// bytesPerStep is how much of a file counts as one row of progress.
const bytesPerStep = 64 << 10

// StepsSQL is FileSteps of the files whose size is in the given column.
func StepsSQL(size string) string {
	return fmt.Sprintf("coalesce(sum(%s / %d + 1), 0)::bigint", size, int64(bytesPerStep))
}

// FileSteps is how much progress a file of size bytes is.
func FileSteps(size int64) int64 { return size/bytesPerStep + 1 }

// CopyFile copies r to w in small pieces until ctx is done, and calls step with
// the progress made: FileSteps(size) in all, also when r is not of that size.
func CopyFile(ctx context.Context, w io.Writer, r io.Reader, size int64, step func(int64)) (int64, error) {
	left, copied := FileSteps(size), int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return copied, err
		}
		n, err := io.CopyN(w, r, bytesPerStep)
		copied += n
		if errors.Is(err, io.EOF) {
			step(left)
			return copied, nil
		}
		if err != nil {
			return copied, err
		}
		if left > 1 {
			left--
			step(1)
		}
	}
}

// StorageErr gives a full disk its own code: that is one an operator can mend.
func StorageErr(err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return &Failure{Code: CodeStorageFull, Err: err}
	}
	return err
}
