package repository

import (
	"context"
	"testing"

	"github.com/xstockstrat/identity/internal/dbtls"
)

// The budget row of root CLAUDE.md: anything but a plain positive integer falls back to 2, never 10.
func TestNewPool_MaxConns(t *testing.T) {
	for value, want := range map[string]int32{"": 2, "0": 2, "abc": 2, "-2": 2, "3abc": 2, " 3": 2, "3": 3} {
		t.Setenv("DB_POOL_MAX", value)
		cfg, err := dbtls.PoolConfig("postgres://u:p@127.0.0.1:1/x?sslmode=disable", "")
		if err != nil {
			t.Fatal(err)
		}
		pool, err := NewPool(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got := pool.Config().MaxConns; got != want {
			t.Errorf("DB_POOL_MAX=%q: MaxConns = %d, want %d", value, got, want)
		}
		pool.Close()
	}
}
