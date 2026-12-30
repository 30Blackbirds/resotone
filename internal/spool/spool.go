// Package spool keeps a list on disk while it is made and then read once, for
// work whose size a project decides and memory should not.
package spool

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// List is a list of T in a temporary file.
type List[T any] struct {
	f   *os.File
	buf *bufio.Writer
	enc *json.Encoder
}

// New starts an empty list. The caller closes it.
func New[T any]() (*List[T], error) {
	f, err := os.CreateTemp("", "resotone-")
	if err != nil {
		return nil, fmt.Errorf("spool: %w", err)
	}
	buf := bufio.NewWriter(f)
	return &List[T]{f: f, buf: buf, enc: json.NewEncoder(buf)}, nil
}

// Add puts v last.
func (l *List[T]) Add(v T) error {
	if err := l.enc.Encode(v); err != nil {
		return fmt.Errorf("spool: %w", err)
	}
	return nil
}

// Each reads the list from the start until fn returns an error, which it
// returns as it is. Nothing is added after it.
func (l *List[T]) Each(fn func(T) error) error {
	err := l.buf.Flush()
	if err == nil {
		_, err = l.f.Seek(0, io.SeekStart)
	}
	if err != nil {
		return fmt.Errorf("spool: %w", err)
	}
	dec := json.NewDecoder(bufio.NewReader(l.f))
	for {
		var v T
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("spool: %w", err)
		}
		if err := fn(v); err != nil {
			return err
		}
	}
}

// Close deletes the list.
func (l *List[T]) Close() {
	_ = l.f.Close()
	_ = os.Remove(l.f.Name())
}
