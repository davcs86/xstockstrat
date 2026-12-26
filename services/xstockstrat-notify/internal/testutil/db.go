//go:build dbtest

package testutil

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DatabaseURL creates an empty database holding only this service's migrations and drops it when the
// test ends, so tests never share rows and never touch the database NOTIFY_DB_TEST_URL names.
func DatabaseURL(t testing.TB) string {
	t.Helper()
	admin := os.Getenv("NOTIFY_DB_TEST_URL")
	if admin == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("NOTIFY_DB_TEST_URL is unset under CI=true; the notify-db-test job must provide it")
		}
		t.Skip("NOTIFY_DB_TEST_URL unset; skipping real-PostgreSQL test")
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal("NOTIFY_DB_TEST_URL is not a URL")
	}
	name := fmt.Sprintf("notify_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	execAll(t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() { execAll(t, admin, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)") })
	u.Path = "/" + name
	execAll(t, u.String(), migrations(t)...)
	return u.String()
}

func migrations(t testing.TB) []string {
	t.Helper()
	_, self, _, _ := runtime.Caller(0)
	files, err := filepath.Glob(filepath.Join(filepath.Dir(self), "..", "..", "migrations", "*.up.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}
	slices.Sort(files)
	var sql []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sql = append(sql, string(b))
	}
	return sql
}

func execAll(t testing.TB, dsn string, scripts ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, script := range scripts {
		if _, err := conn.PgConn().Exec(ctx, script).ReadAll(); err != nil {
			t.Fatalf("%s: %v", strings.SplitN(script, "\n", 2)[0], err)
		}
	}
}

// SinglePool has one connection, like production: a method that needed a second one would hang until
// the test's timeout.
func SinglePool(t testing.TB, dsn string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// QueryStrings returns the first column of every row as text, for assertions on stored state.
func QueryStrings(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}
