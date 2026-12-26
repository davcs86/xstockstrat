//go:build dbtest

package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/config/internal/dbtls"
)

// A blocked call fails its test after this long instead of hanging the run.
const guard = 5 * time.Second

func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("CONFIG_DB_TEST_URL")
	if url == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("CONFIG_DB_TEST_URL is unset under CI=true; the config-db-test job must provide it")
		}
		t.Skip("CONFIG_DB_TEST_URL unset; skipping real-Postgres test")
	}
	return url
}

func random() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// testPool is the production pool under an application_name of its own.
func testPool(t *testing.T, change ...func(*pgxpool.Config)) (pool *pgxpool.Pool, application string) {
	t.Helper()
	cfg, err := dbtls.PoolConfig(testURL(t), "")
	if err != nil {
		t.Fatal(err)
	}
	application = "config-test-" + random()
	cfg.ConnConfig.RuntimeParams["application_name"] = application
	for _, fn := range change {
		fn(cfg)
	}
	if pool, err = NewPool(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() {
			pool.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(guard):
			t.Error("pool.Close blocked: a connection was never released")
		}
	})
	return pool, application
}

// admin is a pool outside the service's settings, for looking at and acting on the database.
func admin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func scan[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) (v T) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// scratch is a namespace only this test writes to; its rows are removed at the end.
func scratch(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	namespace := "t" + random()
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM config.config_values WHERE namespace = $1`, namespace)
	})
	return namespace
}
