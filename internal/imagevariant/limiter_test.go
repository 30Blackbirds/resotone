package imagevariant

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := NewLimiter(1, 1)
	ctx := context.Background()

	release1, err := l.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// The second caller is admitted to the queue and waits.
	got := make(chan func(), 1)
	go func() {
		r, err := l.Acquire(ctx)
		if err != nil {
			t.Error(err)
		}
		got <- r
	}()
	// Wait until it is actually queued, without sleeping on a guess.
	deadline := time.Now().Add(5 * time.Second)
	for len(l.admit) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("second caller never queued")
		}
		time.Sleep(time.Millisecond)
	}

	// The third finds worker and queue full and is turned away at once.
	if _, err := l.Acquire(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("third caller: err = %v, want ErrBusy", err)
	}

	select {
	case <-got:
		t.Fatal("second caller ran while the worker was held")
	default:
	}
	release1()
	release2 := <-got
	release2()

	// Everything is free again: the limiter did not leak a slot.
	if len(l.workers) != 0 || len(l.admit) != 0 {
		t.Fatalf("slots leaked: workers=%d admit=%d", len(l.workers), len(l.admit))
	}
}

func TestLimiterWaiterGivesUp(t *testing.T) {
	l := NewLimiter(1, 4)
	release, err := l.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	// The caller that gave up must have left the queue.
	if len(l.admit) != 1 {
		t.Fatalf("queue holds %d, want only the running one", len(l.admit))
	}
	release()
}

func TestLimiterClampsNonsense(t *testing.T) {
	l := NewLimiter(0, -3)
	release, err := l.Acquire(context.Background())
	if err != nil {
		t.Fatalf("a limiter with no workers would block every request: %v", err)
	}
	if _, err := l.Acquire(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	release()
}
