//go:build dbtest

package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func databaseURL(t *testing.T) string {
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

func TestDB_MissingMTLSMaterialFailsBeforeBinding(t *testing.T) { // AC-20
	port := bootEnv(t, databaseURL(t))
	t.Setenv("MTLS_CERT", "")
	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()
	if err := run(ctx); err == nil || !strings.Contains(err.Error(), "MTLS_CERT, MTLS_KEY and MTLS_CA_CERT must all be set") {
		t.Errorf("run = %v", err)
	}
	if reachable(port) {
		t.Error("the port was bound")
	}
}

// Clients take the first snapshot they get, so nothing may answer before the boot load has finished.
func TestDB_NothingAnswersUntilTheValuesAreLoaded(t *testing.T) {
	port := bootEnv(t, databaseURL(t))
	admin, err := pgxpool.New(context.Background(), databaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	lock, err := admin.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(context.Background(), `LOCK TABLE config.config_values IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	time.Sleep(time.Second)
	if reachable(port) || healthcheck() != 1 {
		t.Error("the service answers although its values are not loaded")
	}
	if err := lock.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(bootLimit); healthcheck() != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the service did not become healthy")
		}
	}
	stopped := time.Now()
	stop()
	select {
	case err := <-done:
		if err != nil || time.Since(stopped) > bootLimit+2*time.Second {
			t.Errorf("run = %v after %v", err, time.Since(stopped))
		}
	case <-time.After(2 * bootLimit):
		t.Fatal("run did not return")
	}
}
