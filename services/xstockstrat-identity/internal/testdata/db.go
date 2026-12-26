//go:build dbtest

package testdata

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/identity/internal/dbtls"
)

const dbURLEnv = "IDENTITY_DB_TEST_URL"

// NewDatabase creates a database for one test, applies this service's migrations and drops it at
// cleanup. The last-admin guard and the user lists read whole tables: no two tests can share one.
// The admin row migration 002 seeds is removed unless keepSeedAdmin.
func NewDatabase(t *testing.T, keepSeedAdmin bool) (databaseURL string) {
	t.Helper()
	serverURL := os.Getenv(dbURLEnv)
	if serverURL == "" {
		if os.Getenv("CI") == "true" {
			t.Fatalf("%s must be set in CI", dbURLEnv)
		}
		t.Skipf("%s is not set", dbURLEnv)
	}
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "identity_test_" + hex.EncodeToString(random)

	server := connect(t, serverURL)
	run(t, server, "CREATE DATABASE "+name)
	t.Cleanup(func() {
		run(t, server, "DROP DATABASE "+name+" WITH (FORCE)")
		_ = server.Close(context.Background())
	})

	u, err := url.Parse(serverURL)
	if err != nil {
		t.Fatalf("parse %s: %v", dbURLEnv, err)
	}
	u.Path = "/" + name
	databaseURL = u.String()
	conn := connect(t, databaseURL)
	defer func() { _ = conn.Close(context.Background()) }()
	migrations, err := filepath.Glob(Path("..", "..", "migrations", "*.up.sql"))
	if err != nil || len(migrations) == 0 {
		t.Fatalf("found no migration (%v)", err)
	}
	for _, file := range migrations {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		run(t, conn, string(sql))
	}
	if !keepSeedAdmin {
		run(t, conn, "DELETE FROM identity.users")
	}
	return databaseURL
}

func connect(t *testing.T, databaseURL string) *pgx.Conn {
	t.Helper()
	cfg, err := dbtls.ConnConfig(databaseURL, "")
	if err != nil {
		t.Fatalf("test database config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	return conn
}

func run(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("test database: %v\n%.200s", err, sql)
	}
}
