//go:build dbtest

package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

// A blocked call fails its test after this long instead of hanging the run.
const guard = 5 * time.Second

func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("LEDGER_DB_TEST_URL")
	if url == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("LEDGER_DB_TEST_URL is unset under CI=true; the ledger-db-test job must provide it")
		}
		t.Skip("LEDGER_DB_TEST_URL unset; skipping real-Postgres test")
	}
	return url
}

// testPool is the production pool at its production size of one connection. ledger.events is
// append-only, so nothing is cleaned up: every test scopes its rows by runID.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := dbtls.PoolConfig(testURL(t), "")
	if err != nil {
		t.Fatalf("dbtls.PoolConfig: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "500ms"
	t.Setenv("DB_POOL_MAX", "1")
	pool, err := NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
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
	return pool
}

// runID stays short: a stream_key over 49 characters fails the insert, because the NOTIFY
// trigger's channel name ("ledger_stream_" + key) is capped at 63.
func runID() string { return uuid.NewString()[:13] }

// newRow is a canonical row with a fresh UUID, the given stream key and the current millisecond.
func newRow(streamKey string, overrides ...func(*event.Row)) event.Row {
	now := event.Millis(time.Now())
	return testdata.MakeEventRow(append([]func(*event.Row){func(r *event.Row) {
		r.EventID = uuid.NewString()
		r.StreamKey = streamKey
		r.OccurredAt = now
		r.RecordedAt = now
	}}, overrides...)...)
}

func ownedBy(userID string) func(*event.Row) {
	return func(r *event.Row) { r.UserID = &userID }
}

func mustAppend(t *testing.T, repo *EventRepo, in AppendInput) (eventID string, sequence int64) {
	t.Helper()
	eventID, sequence, _, err := repo.Append(context.Background(), in)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	return eventID, sequence
}

// seedBulk inserts n canonical rows in one statement; an empty userID stores NULL.
func seedBulk(t *testing.T, pool *pgxpool.Pool, streamKey, userID string, n int) {
	t.Helper()
	row := testdata.MakeEventRow()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO ledger.events
		   (event_id, event_type, source_service, stream_key, payload, metadata, occurred_at, recorded_at, user_id)
		 SELECT gen_random_uuid(), $1, $2, $3, '{}'::jsonb, '{}'::jsonb, now(), now(), NULLIF($4, '')
		   FROM generate_series(1, $5::int)`,
		row.EventType, row.SourceService, streamKey, userID, n)
	if err != nil {
		t.Fatalf("seed %d rows: %v", n, err)
	}
}

func storedIDs(t *testing.T, pool *pgxpool.Pool, streamKey string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT event_id::text FROM ledger.events WHERE stream_key = $1 ORDER BY sequence ASC`, streamKey)
	if err != nil {
		t.Fatalf("read stored ids: %v", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan stored id: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read stored ids: %v", err)
	}
	return ids
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func rowIDs(rows []event.Row) []string {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.EventID
	}
	return ids
}

func assertAscending(t *testing.T, rows []event.Row) {
	t.Helper()
	for i := 1; i < len(rows); i++ {
		if rows[i].Sequence <= rows[i-1].Sequence {
			t.Fatalf("sequence not strictly ascending at %d: %d after %d", i, rows[i].Sequence, rows[i-1].Sequence)
		}
	}
}
