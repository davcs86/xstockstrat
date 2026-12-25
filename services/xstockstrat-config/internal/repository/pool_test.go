package repository

import (
	"context"
	"testing"
	"time"

	"github.com/xstockstrat/config/internal/dbtls"
)

func TestNewPoolSettings(t *testing.T) {
	for env, want := range map[string]int32{
		"": 2, "0": 2, "-1": 2, "abc": 2, "3abc": 2, "3.9": 2, " 3": 2, "99999999999": 2, "1": 1, "2": 2, "5": 5,
	} {
		cfg, err := dbtls.PoolConfig("postgres://u:p@127.0.0.1:1/db?sslmode=disable", "")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("DB_POOL_MAX", env)
		pool, err := NewPool(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		got := pool.Config()
		pool.Close()
		if got.MaxConns != want {
			t.Errorf("DB_POOL_MAX=%q: MaxConns = %d, want %d", env, got.MaxConns, want)
		}
		if got.MaxConnIdleTime != 10*time.Second || got.HealthCheckPeriod != 10*time.Second || got.PingTimeout != 15*time.Second ||
			got.ConnConfig.ConnectTimeout != 2*time.Minute || got.ConnConfig.RuntimeParams["statement_timeout"] != "15000" {
			t.Errorf("idle %v, health check %v, ping %v, connect %v, statement_timeout %q", got.MaxConnIdleTime, got.HealthCheckPeriod,
				got.PingTimeout, got.ConnConfig.ConnectTimeout, got.ConnConfig.RuntimeParams["statement_timeout"])
		}
	}
}
