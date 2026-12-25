//go:build dbtest

package testdata

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DatabaseURL returns the migrated test database. Under CI an unset URL fails instead of skipping.
func DatabaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("INGEST_DB_TEST_URL")
	if url == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("INGEST_DB_TEST_URL is unset under CI=true; the ingest-db-test job must provide it")
		}
		t.Skip("INGEST_DB_TEST_URL unset; skipping real-Postgres test")
	}
	return url
}

// ResetDatabase returns the ingest tables to their freshly migrated state, ids included, and returns a
// connection for direct SQL. It destroys data: the URL must name a test database.
func ResetDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), DatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, sql := range []string{
		`TRUNCATE ingest.backfill_jobs CASCADE`,
		`TRUNCATE ingest.newsletter_signals RESTART IDENTITY`,
		`TRUNCATE ingest.signal_dedup_claims`,
		`TRUNCATE ingest.signal_sources`,
		// The row migration 016 inserts.
		`INSERT INTO ingest.signal_sources (user_id, slug, display_name, source_type, extractor_module, active, reliability_weight)
		 VALUES ('system', 'fundamentals', 'Fundamentals Signal Producer', 'derived', 'app.extractors.noop', TRUE, 1.0)`,
		`DELETE FROM ingest.source_templates WHERE created_by <> 'system'`,
		`UPDATE ingest.source_templates t SET created_at = o.at, updated_at = o.at, retired_at = NULL FROM (
			SELECT template_id, '2024-01-01Z'::timestamptz + row_number() OVER (ORDER BY template_id) * interval '1 minute' AS at
			FROM ingest.source_templates) o WHERE o.template_id = t.template_id`,
	} {
		if _, err := pool.Exec(context.Background(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return pool
}

// Value runs a query that returns one value.
func Value[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	rows, err := pool.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[T])
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}
