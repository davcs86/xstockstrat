//go:build dbtest

package repository

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/event"
)

// exportConfig tags the export connection with a per-run application_name so a test can see
// whether its own backend is still open.
func exportConfig(t *testing.T) (cfg *pgx.ConnConfig, appName string) {
	t.Helper()
	cfg, err := dbtls.ConnConfig(testURL(t), "")
	if err != nil {
		t.Fatalf("dbtls.ConnConfig: %v", err)
	}
	appName = "ledger-export-test-" + runID()
	cfg.RuntimeParams["application_name"] = appName
	return cfg, appName
}

func openBackends(t *testing.T, pool *pgxpool.Pool, appName string) int {
	t.Helper()
	return count(t, pool, `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, appName)
}

func assertBackendClosed(t *testing.T, pool *pgxpool.Pool, appName string) {
	t.Helper()
	deadline := time.Now().Add(guard)
	for openBackends(t, pool, appName) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the export connection %s is still open", appName)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func window() (start, end time.Time) {
	now := time.Now()
	return now.Add(-time.Hour), now.Add(time.Hour)
}

func TestExport_StreamsOnlyTheCallersRowsInPagesOffThePool(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	run := runID()
	streamKey, caller := "export:"+run, "export-owner-"+run
	const owned = event.ExportBatchSize + 1
	seedBulk(t, pool, streamKey, caller, owned)
	seedBulk(t, pool, streamKey, "export-other-"+run, 2)
	seedBulk(t, pool, streamKey, "", 1)
	typed := newRow(streamKey, ownedBy(caller), func(r *event.Row) { r.EventType = otherEventType })
	mustAppend(t, repo, appendInput(typed))

	cfg, appName := exportConfig(t)
	start, end := window()
	collect := func(q ExportQuery) (pages []int, rows []event.Row) {
		t.Helper()
		held, err := pool.Acquire(context.Background())
		if err != nil {
			t.Fatalf("hold the only pooled connection: %v", err)
		}
		defer held.Release()
		done := make(chan error, 1)
		go func() {
			done <- Export(context.Background(), cfg, q, func(page []event.Row) error {
				pages = append(pages, len(page))
				rows = append(rows, page...)
				return nil
			})
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Export: %v", err)
			}
		case <-time.After(guard):
			t.Fatal("Export blocked while the pool's only connection was held: it is reading through the pool")
		}
		return pages, rows
	}

	pages, rows := collect(ExportQuery{UserID: caller, Start: start, End: end})
	if !slices.Equal(pages, []int{event.ExportBatchSize, 2}) {
		t.Fatalf("page sizes = %v, want [%d 2]", pages, event.ExportBatchSize)
	}
	for _, r := range rows {
		if r.UserID == nil || *r.UserID != caller {
			t.Fatalf("export returned a row owned by %v", r.UserID)
		}
	}
	assertAscending(t, rows)
	if last := rows[len(rows)-1]; last.EventID != typed.EventID {
		t.Fatalf("last exported event = %s, want the last appended %s", last.EventID, typed.EventID)
	}
	assertBackendClosed(t, pool, appName)

	_, subset := collect(ExportQuery{UserID: caller, Start: start, End: end, EventTypes: []string{otherEventType, "no.such.type"}})
	if got := rowIDs(subset); !slices.Equal(got, []string{typed.EventID}) {
		t.Fatalf("event_type subset = %v, want [%s]", got, typed.EventID)
	}

	_, nobody := collect(ExportQuery{UserID: "", Start: start, End: end})
	if len(nobody) != 0 {
		t.Fatalf("an empty caller exported %d rows, want 0", len(nobody))
	}
	assertBackendClosed(t, pool, appName)
}

func TestExport_EmitErrorStopsTheReadAndClosesTheConnection(t *testing.T) {
	pool := testPool(t)
	run := runID()
	streamKey, caller := "export-stop:"+run, "export-stop-owner-"+run
	seedBulk(t, pool, streamKey, caller, 2*event.ExportBatchSize+1)

	cfg, appName := exportConfig(t)
	start, end := window()
	errStop := errors.New("client went away")
	calls := 0
	err := Export(context.Background(), cfg, ExportQuery{UserID: caller, Start: start, End: end}, func([]event.Row) error {
		calls++
		if n := openBackends(t, pool, appName); n != 1 {
			t.Errorf("export backends open during emit = %d, want 1", n)
		}
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Fatalf("Export error = %v, want the emit error", err)
	}
	if calls != 1 {
		t.Fatalf("emit ran %d times, want 1", calls)
	}
	assertBackendClosed(t, pool, appName)
}

func TestExport_StopsWhenTheContextEnds(t *testing.T) {
	pool := testPool(t)
	run := runID()
	streamKey, caller := "export-cancel:"+run, "export-cancel-owner-"+run
	seedBulk(t, pool, streamKey, caller, 2*event.ExportBatchSize+1)

	cfg, appName := exportConfig(t)
	start, end := window()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	err := Export(ctx, cfg, ExportQuery{UserID: caller, Start: start, End: end}, func([]event.Row) error {
		calls++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Export error = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("emit ran %d times after the context ended, want 1", calls)
	}
	assertBackendClosed(t, pool, appName)
}

func TestExport_ConnectFailureIsReturned(t *testing.T) {
	cfg, _ := exportConfig(t)
	cfg.Port = 1
	start, end := window()
	err := Export(context.Background(), cfg, ExportQuery{UserID: "nobody", Start: start, End: end}, func([]event.Row) error {
		t.Error("emit ran without a connection")
		return nil
	})
	if err == nil {
		t.Fatal("Export on an unreachable database returned nil")
	}
}

func TestBounds_OccurredAtIsInclusiveAtTheMillisecond(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	run := runID()
	streamKey, caller := "bounds:"+run, "bounds-owner-"+run
	at := time.Date(2026, 10, 21, 12, 0, 0, 123_000_000, time.UTC)
	row := newRow(streamKey, ownedBy(caller), func(r *event.Row) { r.OccurredAt = at })
	mustAppend(t, repo, appendInput(row))
	cfg, _ := exportConfig(t)

	next, prev := at.Add(time.Millisecond), at.Add(-time.Millisecond)
	cases := []struct {
		name       string
		start, end time.Time
		want       int
	}{
		{name: "start = end = T", start: at, end: at, want: 1},
		{name: "start = T + 1 ms", start: next, end: next.Add(time.Hour), want: 0},
		{name: "end = T - 1 ms", start: prev.Add(-time.Hour), end: prev, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exported := 0
			err := Export(context.Background(), cfg, ExportQuery{UserID: caller, Start: tc.start, End: tc.end}, func(page []event.Row) error {
				exported += len(page)
				return nil
			})
			if err != nil {
				t.Fatalf("Export: %v", err)
			}
			if exported != tc.want {
				t.Fatalf("Export returned %d rows, want %d", exported, tc.want)
			}
			queried, err := repo.Query(context.Background(), QueryFilter{StreamKey: streamKey, OccurredFrom: &tc.start, OccurredTo: &tc.end, Limit: 10})
			if err != nil {
				t.Fatalf("Query: %v", err)
			}
			if len(queried) != tc.want {
				t.Fatalf("Query returned %d rows, want %d", len(queried), tc.want)
			}
		})
	}
}
