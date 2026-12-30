package spool

import (
	"errors"
	"os"
	"slices"
	"testing"
)

func TestAListIsReadInOrderAndLeavesNothing(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	l, err := New[int]()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := l.Add(i); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		var got []int
		if err := l.Each(func(i int) error { got = append(got, i); return nil }); err != nil || !slices.Equal(got, []int{0, 1, 2}) {
			t.Errorf("read %v, %v", got, err)
		}
	}
	stop := errors.New("stop")
	if err := l.Each(func(int) error { return stop }); !errors.Is(err, stop) {
		t.Errorf("a reader that stops: %v", err)
	}
	l.Close()
	if left, _ := os.ReadDir(os.TempDir()); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if err := l.Each(func(int) error { return nil }); err == nil {
		t.Error("a closed list was read")
	}
}

func TestAListThatCannotBeKept(t *testing.T) {
	l, err := New[chan int]()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.Add(nil); err == nil {
		t.Error("a value that is no JSON was added")
	}
	if _, err := l.f.WriteString("{"); err != nil {
		t.Fatal(err)
	}
	if err := l.Each(func(chan int) error { return nil }); err == nil {
		t.Error("a broken list was read")
	}
	t.Setenv("TMPDIR", "/nowhere")
	if _, err := New[int](); err == nil {
		t.Error("a list was made without a disk")
	}
}
