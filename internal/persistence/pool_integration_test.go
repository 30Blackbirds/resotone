//go:build integration

package persistence

import (
	"context"
	"testing"

	"github.com/30blackbirds/resotone/internal/testpg"
)

// NewPool is the pool the server runs on: it connects, carries the database
// tracer, and refuses a DSN it cannot parse or reach.
func TestNewPool(t *testing.T) {
	ctx := context.Background()
	_, dsn := testpg.PoolDSN(t)

	pool, err := NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()
	if pool.Config().MaxConns != 10 {
		t.Errorf("MaxConns = %d; want 10", pool.Config().MaxConns)
	}
	if pool.Config().ConnConfig.Tracer == nil {
		t.Error("the pool has no database tracer")
	}

	if _, err := NewPool(ctx, "postgres://%zz"); err == nil {
		t.Error("NewPool accepted a DSN it cannot parse")
	}
	if _, err := NewPool(ctx, "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=1"); err == nil {
		t.Error("NewPool accepted a database nothing listens on")
	}
}
