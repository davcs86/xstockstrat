package repository

import (
	"context"
	"os"
	"testing"

	"github.com/xstockstrat/ledger/internal/dbtls"
)

func TestNewPool_MaxConnsFromEnv(t *testing.T) {
	cases := []struct {
		name  string
		set   bool
		value string
		want  int32
	}{
		{name: "unset", want: 1},
		{name: "empty", set: true, value: "", want: 1},
		{name: "zero", set: true, value: "0", want: 1},
		{name: "unparsable", set: true, value: "abc", want: 1},
		{name: "negative", set: true, value: "-2", want: 1},
		{name: "three", set: true, value: "3", want: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DB_POOL_MAX", tc.value)
			if !tc.set {
				if err := os.Unsetenv("DB_POOL_MAX"); err != nil {
					t.Fatalf("unset DB_POOL_MAX: %v", err)
				}
			}
			// Port 1 is never dialed: the pool connects on first use.
			cfg, err := dbtls.PoolConfig("postgres://ledger@127.0.0.1:1/ledger?sslmode=disable", "")
			if err != nil {
				t.Fatalf("dbtls.PoolConfig: %v", err)
			}
			pool, err := NewPool(context.Background(), cfg)
			if err != nil {
				t.Fatalf("NewPool: %v", err)
			}
			t.Cleanup(pool.Close)
			if got := pool.Config().MaxConns; got != tc.want {
				t.Fatalf("MaxConns = %d, want %d", got, tc.want)
			}
		})
	}
}
