//go:build dbtest

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/testdata"
)

const (
	job1 = "00000000-0000-4000-8000-000000000001"
	job2 = "00000000-0000-4000-8000-000000000002"
	job3 = "00000000-0000-4000-8000-000000000003"
)

var ctx = context.Background()

// forEachExecMode runs fn on freshly reset tables with the direct route and with the one ingest is
// deployed with (PgBouncer): pgx infers parameter types only in the first.
func forEachExecMode(t *testing.T, fn func(t *testing.T, s *Store, db *pgxpool.Pool)) {
	for name, flag := range map[string]string{"direct": "", "pgbouncer": "true"} {
		t.Run(name, func(t *testing.T) {
			db := testdata.ResetDatabase(t)
			t.Setenv("DB_PGBOUNCER", flag)
			pool, err := NewPool(ctx, testdata.DatabaseURL(t))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			fn(t, NewStore(pool), db)
		})
	}
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func at(minute int) time.Time { return time.Date(2024, 1, 2, 3, minute, 5, 123456000, time.UTC) }

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func TestJobLifecycle(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		ok(t, s.InsertJob(ctx, backfill.NewJob{JobID: job1, Symbols: []string{"AAPL", "it's"}, Timeframe: "1d", RangeStart: ptr(at(0)), DataKind: backfill.KindBars, CallbackURL: ptr("https://h")}))
		got := must(s.Job(ctx, job1))(t)
		want := &backfill.JobRow{
			JobID: job1, Symbols: []string{"AAPL", "it's"}, Timeframe: "1d", RangeStart: ptr(at(0)), Status: backfill.StatusQueued,
			FailedSymbols: []string{}, DataKind: "BARS", CallbackURL: ptr("https://h"),
		}
		got.RangeStart = ptr(got.RangeStart.UTC())
		if !reflect.DeepEqual(got, want) {
			t.Errorf("inserted job = %+v, want %+v", got, want)
		}

		const results = `{"c1": {"AAPL": {"reason": "it's \"é\"", "outcome": 3}}}`
		ok(t, s.UpdateJob(ctx, job1, backfill.JobUpdate{
			Status: ptr(backfill.StatusPartial), BarsProcessed: ptr(int64(1) << 40), BarsTotal: ptr(int64(7)), ChunksTotal: ptr(3), ChunksCompleted: ptr(2),
			FailedSymbols: &[]string{"MSFT"}, Error: ptr("e"), StartedAt: ptr(at(1)), CompletedAt: ptr(at(2)), SymbolResults: ptr(results),
		}))
		got = must(s.Job(ctx, job1))(t)
		if got.Status != backfill.StatusPartial || got.BarsProcessed != 1<<40 || got.BarsTotal != 7 || got.ChunksTotal != 3 || got.ChunksCompleted != 2 ||
			!slices.Equal(got.FailedSymbols, []string{"MSFT"}) || got.Error != "e" || !got.StartedAt.Equal(at(1)) || !got.CompletedAt.Equal(at(2)) || *got.SymbolResults != results {
			t.Errorf("updated job = %+v (%s)", got, *got.SymbolResults)
		}
		if missing := must(s.Job(ctx, job2))(t); missing != nil {
			t.Errorf("a missing job = %+v, want nil", missing)
		}
	})
}

// @AC-1: a nil slice is what protobuf returns for an empty list, and the array columns are NOT NULL.
func TestEmptyArraysAreStoredEmpty(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		ok(t, s.InsertJob(ctx, backfill.NewJob{JobID: job1, DataKind: backfill.KindBars}))
		ok(t, s.UpdateJob(ctx, job1, backfill.JobUpdate{FailedSymbols: new([]string)}))
		if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.backfill_jobs WHERE symbols = '{}' AND failed_symbols = '{}'`); n != 1 {
			t.Errorf("%d rows with empty arrays, want 1", n)
		}
		must2(s.InsertSignal(ctx, signals.Row{Owner: "u", Source: "s", Symbol: "A", Direction: "buy", ValidFrom: at(0)}, 24))(t)
		if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.newsletter_signals WHERE tags = '{}' AND headline IS NULL AND raw_url IS NULL AND conviction IS NULL AND valid_until IS NULL`); n != 1 {
			t.Errorf("%d bare signals, want 1", n)
		}
	})
}

func must2[A, B any](a A, b B, err error) func(*testing.T) (A, B) {
	return func(t *testing.T) (A, B) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a, b
	}
}

func seedJobs(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	if _, err := db.Exec(ctx, `INSERT INTO ingest.backfill_jobs (job_id, symbols, timeframe, status, created_at, completed_at, callback_url) VALUES
		($1, '{AAPL}', '1d', 3, '2024-01-01', '2024-02-03', 'https://a'), ($2, '{AAPL,MSFT}', '1Day', 2, '2024-01-02', NULL, 'https://b'),
		($3, '{MSFT}', '', 6, '2024-01-03', '2024-02-01', 'https://c')`, job1, job2, job3); err != nil {
		t.Fatal(err)
	}
}

func jobIDs(rows []backfill.JobRow) []string {
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r.JobID)
	}
	return ids
}

func TestListJobs(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		seedJobs(t, db)
		for name, c := range map[string]struct {
			status backfill.Status
			symbol string
			limit  int32
			offset string
			want   []string
		}{
			"newest first":      {limit: 100, offset: "0", want: []string{job3, job2, job1}},
			"limit":             {limit: 2, offset: "0", want: []string{job3, job2}},
			"offset":            {limit: 2, offset: "2", want: []string{job1}},
			"past the end":      {limit: 2, offset: "50", want: []string{}},
			"status":            {status: backfill.StatusRunning, limit: 9, offset: "0", want: []string{job2}},
			"symbol":            {symbol: "AAPL", limit: 9, offset: "0", want: []string{job2, job1}},
			"status and symbol": {status: backfill.StatusCanceled, symbol: "AAPL", limit: 9, offset: "0", want: []string{}},
		} {
			if got := jobIDs(must(s.ListJobs(ctx, c.status, c.symbol, c.limit, c.offset))(t)); !slices.Equal(got, c.want) {
				t.Errorf("%s: %v, want %v", name, got, c.want)
			}
		}
		for _, status := range []backfill.Status{65536 + backfill.StatusRunning, 65536, 32768, -32769} {
			if rows, err := s.ListJobs(ctx, status, "", 9, "0"); err == nil {
				t.Errorf("status %d beyond the column's range: %d jobs, no error", status, len(rows))
			}
		}
		if _, err := s.ListJobs(ctx, 0, "", 1, "-1"); sqlState(err) != "2201X" {
			t.Errorf("a negative offset: %v", err)
		}
		if _, err := s.ListJobs(ctx, 0, "", 1, "99999999999999999999999"); sqlState(err) != "22003" {
			t.Errorf("an offset beyond int64: %v", err)
		}
	})
}

func TestReconcileAndWebhookHandoff(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		seedJobs(t, db)
		for _, unfinished := range []int{1, 2} {
			if _, err := db.Exec(ctx, `UPDATE ingest.backfill_jobs SET status = $2 WHERE job_id = $1`, job2, unfinished); err != nil {
				t.Fatal(err)
			}
			if got := jobIDs(must(s.WebhookCandidates(ctx, 50))(t)); !slices.Equal(got, []string{job3, job1}) {
				t.Errorf("candidates = %v, want the finished ones, oldest completion first", got)
			}
		}
		if got := jobIDs(must(s.WebhookCandidates(ctx, 1))(t)); !slices.Equal(got, []string{job3}) {
			t.Errorf("one candidate = %v", got)
		}
		if n := must(s.ReconcileInterrupted(ctx))(t); n != 1 {
			t.Errorf("%d jobs reconciled, want the running one", n)
		}
		job := must(s.Job(ctx, job2))(t)
		if job.Status != backfill.StatusFailed || job.Error != "interrupted by restart" || job.CompletedAt == nil {
			t.Errorf("reconciled job = %+v", job)
		}
		if marked := must(s.MarkWebhookEnqueued(ctx, job3))(t); !marked {
			t.Error("the first marker must be set")
		}
		if must(s.MarkWebhookRejected(ctx, job3))(t) || must(s.MarkWebhookEnqueued(ctx, job3))(t) {
			t.Error("a second marker must be refused")
		}
		if marked := must(s.MarkWebhookRejected(ctx, job1))(t); !marked {
			t.Error("a rejection must be recorded")
		}
		if must(s.MarkWebhookEnqueued(ctx, job1))(t) {
			t.Error("a rejected job must not be marked enqueued")
		}
		if got := jobIDs(must(s.WebhookCandidates(ctx, 50))(t)); !slices.Equal(got, []string{job2}) {
			t.Errorf("candidates after marking = %v, want only the reconciled job", got)
		}
	})
}

// @AC-3
func TestSelfServeInsertIsOncePerActiveSymbol(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		inserted := 0
		for i := range 8 {
			wg.Go(func() {
				id := "00000000-0000-4000-8000-0000000001" + strconv.Itoa(10+i)
				won, err := s.InsertSelfServeJob(ctx, "AAPL", backfill.NewJob{JobID: id, Symbols: []string{"AAPL"}, Timeframe: "1d", DataKind: "BARS"})
				if err != nil {
					t.Error(err)
				}
				if won {
					mu.Lock()
					inserted++
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.backfill_jobs`); inserted != 1 || n != 1 {
			t.Errorf("%d callers won and %d rows exist, want 1 and 1", inserted, n)
		}
		if won := must(s.InsertSelfServeJob(ctx, "MSFT", backfill.NewJob{JobID: job2, Symbols: []string{"MSFT"}, DataKind: "BARS"}))(t); !won {
			t.Error("another symbol must be accepted")
		}
		setStatus := func(status int) {
			t.Helper()
			if _, err := db.Exec(ctx, `UPDATE ingest.backfill_jobs SET status = $1`, status); err != nil {
				t.Fatal(err)
			}
		}
		setStatus(2)
		if must(s.InsertSelfServeJob(ctx, "AAPL", backfill.NewJob{JobID: job3, Symbols: []string{"AAPL"}, DataKind: "BARS"}))(t) {
			t.Error("a running job must block a new one")
		}
		setStatus(3)
		if won := must(s.InsertSelfServeJob(ctx, "AAPL", backfill.NewJob{JobID: job3, Symbols: []string{"AAPL"}, DataKind: "BARS"}))(t); !won {
			t.Error("a finished job must not block a new one")
		}
	})
}

func TestChunkLifecycle(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		ok(t, s.InsertJob(ctx, backfill.NewJob{JobID: job1, DataKind: "BARS"}))
		ok(t, s.InsertJob(ctx, backfill.NewJob{JobID: job2, DataKind: "BARS"}))
		ok(t, s.InsertChunks(ctx, job1, []backfill.Chunk{
			{Symbols: []string{"MSFT", "AAPL"}, Start: at(5), End: at(6)}, {Symbols: []string{"MSFT"}, Start: at(1), End: at(5)}, {Symbols: []string{"TSLA"}, Start: at(3), End: at(4)},
		}))
		chunks := must(s.IncompleteChunks(ctx, job1))(t)
		if len(chunks) != 3 || !chunks[0].Start.Equal(at(1)) || !chunks[2].End.Equal(at(6)) || !slices.Equal(chunks[2].Symbols, []string{"MSFT", "AAPL"}) {
			t.Fatalf("chunks = %+v, want them by range start", chunks)
		}
		ok(t, s.MarkChunkRunning(ctx, chunks[0].ID))
		ok(t, s.MarkChunkCompleted(ctx, chunks[0].ID, 42))
		ok(t, s.MarkChunkRunning(ctx, chunks[1].ID))
		if got := must(s.IncompleteChunks(ctx, job1))(t); len(got) != 2 || got[0].ID != chunks[1].ID {
			t.Errorf("incomplete chunks = %+v, want the running and the pending one", got)
		}
		ok(t, s.MarkChunkFailed(ctx, chunks[1].ID, "why"))
		if got := testdata.Value[string](t, db, `SELECT string_agg(format('%s/%s/%s/%s', status, bars_written, attempt_count, coalesce(error, '-')), ' ' ORDER BY range_start) FROM ingest.backfill_chunks`); got != "3/42/1/- 4/0/1/why 1/0/0/-" {
			t.Errorf("chunk rows = %s", got)
		}
		if got := must(s.IncompleteChunks(ctx, job1))(t); len(got) != 2 || got[0].ID != chunks[1].ID {
			t.Errorf("incomplete chunks = %+v, want the failed and the pending one", got)
		}
		if got := must(s.JobsWithIncompleteChunks(ctx))(t); !slices.Equal(got, []string{job1}) {
			t.Errorf("jobs to resume = %v", got)
		}
		ok(t, s.MarkChunkCompleted(ctx, chunks[1].ID, 1))
		ok(t, s.MarkChunkRunning(ctx, chunks[2].ID))
		if got := must(s.JobsWithIncompleteChunks(ctx))(t); !slices.Equal(got, []string{job1}) {
			t.Errorf("jobs to resume = %v, want the one whose only unfinished chunk is running", got)
		}
		if got := must(s.JobSymbols(ctx, job1))(t); !slices.Equal(got, []string{"AAPL", "MSFT", "TSLA"}) {
			t.Errorf("job symbols = %v", got)
		}
	})
}

// @AC-5 and @AC-6: the claim decides, per owner, whether a signal is new.
func TestSignalDeduplication(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		base := signals.Row{Owner: "u1", Source: "s", Symbol: "AAPL", Direction: "buy", Conviction: ptr(0.8), ValidFrom: at(0), ValidUntil: ptr(at(9)), Headline: "h", RawURL: "r", Tags: []string{"a", "b"}}
		insert := func(window int64, change func(*signals.Row)) (int64, bool) {
			t.Helper()
			r := base
			if change != nil {
				change(&r)
			}
			return must2(s.InsertSignal(ctx, r, window))(t)
		}
		first, fresh := insert(24, nil)
		if !fresh || first != 1 {
			t.Fatalf("first insert = %d, %v", first, fresh)
		}
		if id, fresh := insert(24, func(r *signals.Row) { r.ValidFrom = at(7); r.Headline = "other" }); fresh || id != 0 {
			t.Errorf("a repeat = %d, %v, want a duplicate", id, fresh)
		}
		if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.newsletter_signals`); n != 1 {
			t.Errorf("%d rows after a duplicate, want 1", n)
		}
		other := base
		other.Direction = "sell"
		if got := must(s.ClaimedSignal(ctx, other))(t); got != nil {
			t.Errorf("claim of another direction = %d, want none", *got)
		}
		if got := must(s.ClaimedSignal(ctx, base))(t); got == nil || *got != first {
			t.Errorf("claimed id = %v, want %d", got, first)
		}
		for name, change := range map[string]func(*signals.Row){
			"other owner":           func(r *signals.Row) { r.Owner = "u2" },
			"other direction":       func(r *signals.Row) { r.Direction = "sell" },
			"changed conviction":    func(r *signals.Row) { r.Conviction = ptr(0.9) },
			"conviction not given":  func(r *signals.Row) { r.Conviction = nil },
			"explicit zero":         func(r *signals.Row) { r.Conviction = ptr(0.0) },
			"no expiry, other name": func(r *signals.Row) { r.Symbol = "MSFT"; r.ValidUntil = nil },
		} {
			if _, fresh := insert(24, change); !fresh {
				t.Errorf("%s: reported as a duplicate", name)
			}
		}
		insert(24, func(r *signals.Row) { r.Symbol = "X" })
		if _, fresh := insert(24, func(r *signals.Row) { r.Symbol = "X"; r.ValidUntil = ptr(at(10)) }); !fresh {
			t.Error("a changed expiry must be a new signal")
		}
		// 0.8004 and 0.8 are one NUMERIC(4,3) value.
		insert(24, func(r *signals.Row) { r.Symbol = "Y" })
		if _, fresh := insert(24, func(r *signals.Row) { r.Symbol = "Y"; r.Conviction = ptr(0.8004) }); fresh {
			t.Error("a conviction equal after rounding must be a duplicate")
		}
		if _, err := db.Exec(ctx, `UPDATE ingest.signal_dedup_claims SET claimed_at = NOW() - interval '25 hours' WHERE symbol = 'Y'`); err != nil {
			t.Fatal(err)
		}
		if _, fresh := insert(26, func(r *signals.Row) { r.Symbol = "Y" }); fresh {
			t.Error("a claim inside the window must hold")
		}
		if _, fresh := insert(24, func(r *signals.Row) { r.Symbol = "Y" }); !fresh {
			t.Error("a claim older than the window must be free")
		}
		if _, fresh := insert(0, func(r *signals.Row) { r.Symbol = "Y" }); !fresh {
			t.Error("a window of 0 must disable deduplication")
		}
		if got := must(s.ClaimedSignal(ctx, signals.Row{Owner: "nobody"}))(t); got != nil {
			t.Errorf("no claim = %v, want nil", got)
		}
		if _, _, err := s.InsertSignal(ctx, base, 1<<40); err == nil {
			t.Error("a window beyond int32 must fail")
		}
	})
}

func TestConcurrentDuplicatesStoreOneSignal(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		var wg sync.WaitGroup
		for range 12 {
			wg.Go(func() {
				if _, _, err := s.InsertSignal(ctx, signals.Row{Owner: "u", Source: "s", Symbol: "A", Direction: "buy", Conviction: ptr(0.5), ValidFrom: at(0)}, 24); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.newsletter_signals`); n != 1 {
			t.Errorf("%d rows, want 1", n)
		}
	})
}

// The stored and re-read convictions are the ones asyncpg produced for the same floats.
func TestConvictionRoundsLikeAsyncpg(t *testing.T) {
	var v struct {
		Numeric []struct{ Bits, Stored, Read string }
	}
	testdata.Vectors(t, "database", &v)
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		for _, c := range v.Numeric {
			bits, err := strconv.ParseUint(c.Bits, 10, 64)
			ok(t, err)
			f := math.Float64frombits(bits)
			id, _ := must2(s.InsertSignal(ctx, signals.Row{Owner: "u", Source: "s", Symbol: "A", Direction: "buy", Conviction: &f, ValidFrom: at(0)}, 0))(t)
			if got := testdata.Value[string](t, db, `SELECT conviction::text FROM ingest.newsletter_signals WHERE id = $1`, id); got != c.Stored {
				t.Errorf("%v stored as %s, want %s", f, got, c.Stored)
			}
			want, err := strconv.ParseFloat(c.Read, 64)
			ok(t, err)
			if got := must(s.Signals(ctx, signals.Query{Owner: "u", Limit: 1, Offset: "0"}))(t); *got[0].Conviction != want {
				t.Errorf("%v read as %v, want %v", f, *got[0].Conviction, want)
			}
		}
	})
}

func TestSignalsFilters(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		if _, err := db.Exec(ctx, `INSERT INTO ingest.newsletter_signals (user_id, source, symbol, direction, conviction, valid_from, valid_until, headline, raw_url, tags, ingested_at) VALUES
			('u1', 'a', 'AAPL', 'buy', 0.5, '2024-01-10', '2024-01-20', 'h', 'r', '{t}', '2024-01-01'),
			('u1', 'b', 'MSFT', 'sell', NULL, '2024-01-15', NULL, NULL, NULL, '{}', '2024-01-02'),
			('system', 'fundamentals', 'AAPL', 'hold', 0, '2024-01-01', '2024-01-05', NULL, NULL, '{}', '2024-01-03'),
			('u2', 'a', 'AAPL', 'buy', 1, '2024-01-10', NULL, NULL, NULL, '{}', '2024-01-04')`); err != nil {
			t.Fatal(err)
		}
		day := func(d int) *time.Time { return ptr(time.Date(2024, 1, d, 0, 0, 0, 0, time.UTC)) }
		for name, c := range map[string]struct {
			q    signals.Query
			want []int64
		}{
			"own and system":   {signals.Query{}, []int64{3, 2, 1}},
			"own":              {signals.Query{Scope: signals.ScopeOwn}, []int64{2, 1}},
			"system":           {signals.Query{Scope: signals.ScopeSystem}, []int64{3}},
			"system by symbol": {signals.Query{Scope: signals.ScopeSystem, Symbol: "AAPL"}, []int64{3}},
			"unknown scope":    {signals.Query{Scope: 9}, []int64{3, 2, 1}},
			"source":           {signals.Query{Source: "a"}, []int64{1}},
			"symbol":           {signals.Query{Symbol: "AAPL"}, []int64{3, 1}},
			"direction":        {signals.Query{Direction: "sell"}, []int64{2}},
			"window":           {signals.Query{ActiveSince: day(12), ActiveBy: day(14)}, []int64{1}},
			"window, open end": {signals.Query{ActiveSince: day(16), ActiveBy: day(16)}, []int64{2, 1}},
			"combined":         {signals.Query{Source: "a", Symbol: "AAPL", Direction: "buy", ActiveSince: day(12), ActiveBy: day(12)}, []int64{1}},
			"page":             {signals.Query{Limit: 1, Offset: "1"}, []int64{2}},
		} {
			c.q.Owner = "u1"
			if c.q.Limit == 0 {
				c.q.Limit, c.q.Offset = 100, "0"
			}
			ids := []int64{}
			for _, r := range must(s.Signals(ctx, c.q))(t) {
				ids = append(ids, r.ID)
			}
			if !slices.Equal(ids, c.want) {
				t.Errorf("%s: %v, want %v", name, ids, c.want)
			}
		}
		rows := must(s.Signals(ctx, signals.Query{Owner: "u1", Scope: signals.ScopeOwn, Limit: 100, Offset: "0"}))(t)
		bare, full := rows[0], rows[1]
		if bare.Conviction != nil || bare.ValidUntil != nil || bare.Headline != "" || len(bare.Tags) != 0 {
			t.Errorf("bare row = %+v", bare)
		}
		if *full.Conviction != 0.5 || full.Headline != "h" || full.RawURL != "r" || !slices.Equal(full.Tags, []string{"t"}) || !full.ValidUntil.Equal(*day(20)) || !full.IngestedAt.Equal(*day(1)) || full.Owner != "u1" {
			t.Errorf("full row = %+v", full)
		}
	})
}

func accept([]string) error { return nil }

func TestSourceLifecycle(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		w := sources.Write{Slug: "s", DisplayName: "S", SourceType: "mcp_client", ExtractorModule: "x", CredentialsRef: ptr("ingest.k"),
			ConfigJSON: ptr(`{"mcp_endpoint": "https://m", "n": 1.0}`), ReliabilityWeight: 0.25, ExtractionInstructions: ""}
		got := must(s.RegisterSource(ctx, "u1", w, nil, accept))(t)
		want := &sources.Row{UserID: "u1", Slug: "s", DisplayName: "S", SourceType: "mcp_client", ExtractorModule: "x", CredentialsRef: ptr("ingest.k"),
			Active: true, ConfigJSON: ptr(`{"n": 1.0, "mcp_endpoint": "https://m"}`), ReliabilityWeight: 0.25}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("registered = %+v (%s)", got, *got.ConfigJSON)
		}
		if read := must(s.Source(ctx, "u1", "s"))(t); !reflect.DeepEqual(read, want) {
			t.Errorf("read back = %+v", read)
		}
		if missing := must(s.Source(ctx, "u2", "s"))(t); missing != nil {
			t.Errorf("another owner sees %+v", missing)
		}
		inst := must(s.RegisterSource(ctx, "u2", sources.Write{Slug: "s", SourceType: "derived"}, &sources.Origin{TemplateID: "tpl", Version: 3}, accept))(t)
		if *inst.OriginTemplateID != "tpl" || *inst.OriginTemplateVersion != 3 || inst.ConfigJSON != nil || inst.CredentialsRef != nil {
			t.Errorf("instance = %+v", inst)
		}
		if holders := must(s.SlugHolders(ctx, "s"))(t); !slices.Equal(holders, []string{"u1", "u2"}) {
			t.Errorf("holders = %v", holders)
		}

		w.DisplayName, w.ConfigJSON, w.CredentialsRef, w.SourceType, w.ExtractionInstructions = "T", nil, nil, "mediated_simple_email", "do"
		got = must(s.UpdateSource(ctx, "u1", w))(t)
		if got.DisplayName != "T" || got.ConfigJSON != nil || got.CredentialsRef != nil || got.SourceType != "mediated_simple_email" || got.ExtractionInstructions != "do" || !got.Active {
			t.Errorf("updated = %+v", got)
		}
		if gone := must(s.UpdateSource(ctx, "nobody", w))(t); gone != nil {
			t.Errorf("update of a missing row = %+v", gone)
		}

		if off := must(s.SetSourceActive(ctx, "u1", "s", false))(t); off.Active {
			t.Error("the source is still active")
		}
		if must(s.SourceIsActive(ctx, "u1", "s"))(t) || !must(s.SourceIsActive(ctx, "u2", "s"))(t) || must(s.SourceIsActive(ctx, "u3", "s"))(t) {
			t.Error("SourceIsActive is wrong")
		}
		if gone := must(s.SetSourceActive(ctx, "nobody", "s", true))(t); gone != nil {
			t.Errorf("activating a missing row = %+v", gone)
		}

		slugs := func(rows []sources.Row) (out []string) {
			for _, r := range rows {
				out = append(out, r.UserID+"/"+r.Slug)
			}
			return out
		}
		for name, c := range map[string]struct {
			rows []sources.Row
			want []string
		}{
			"own and system":     {must(s.Sources(ctx, "u1", signals.ScopeOwnAndSystem, true))(t), []string{"system/fundamentals", "u1/s"}},
			"active only":        {must(s.Sources(ctx, "u1", signals.ScopeOwnAndSystem, false))(t), []string{"system/fundamentals"}},
			"own":                {must(s.Sources(ctx, "u1", signals.ScopeOwn, true))(t), []string{"u1/s"}},
			"system":             {must(s.Sources(ctx, "u1", signals.ScopeSystem, false))(t), []string{"system/fundamentals"}},
			"every owner active": {must(s.ActiveSources(ctx))(t), []string{"system/fundamentals", "u2/s"}},
		} {
			if got := slugs(c.rows); !slices.Equal(got, c.want) {
				t.Errorf("%s: %v, want %v", name, got, c.want)
			}
		}

		ok(t, s.MarkSourceError(ctx, "u2", "s", "it's down"))
		if r := must(s.Source(ctx, "u2", "s"))(t); *r.LastError != "it's down" || r.LastSeenAt != nil {
			t.Errorf("after an error: %+v", r)
		}
		ok(t, s.TouchSource(ctx, "u2", "s"))
		if r := must(s.Source(ctx, "u2", "s"))(t); r.LastError == nil || r.LastSeenAt == nil || r.SignalsFed != 0 {
			t.Errorf("after a touch: %+v", r)
		}
		ok(t, s.MarkSourceFed(ctx, "u2", "s"))
		if r := must(s.Source(ctx, "u2", "s"))(t); r.LastError != nil || r.LastSeenAt == nil || r.SignalsFed != 1 {
			t.Errorf("after a feed: %+v", r)
		}
		ok(t, s.MarkSourceError(ctx, "u2", "s", "down again"))
		if r := must(s.Source(ctx, "u1", "s"))(t); r.LastError != nil || r.LastSeenAt != nil || r.SignalsFed != 0 {
			t.Errorf("another owner's source of the same slug changed: %+v", r)
		}
	})
}

// @AC-7: two owners racing for one slug must not both see it free.
func TestConcurrentRegistersOfOneSlugAreSerialized(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		taken := errors.New("taken")
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() {
				_, err := s.RegisterSource(ctx, "u"+strconv.Itoa(i), sources.Write{Slug: "s", SourceType: "derived"}, nil, func(holders []string) error {
					if len(holders) > 0 {
						return taken
					}
					return nil
				})
				if err != nil && !errors.Is(err, taken) {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if holders := must(s.SlugHolders(ctx, "s"))(t); len(holders) != 1 {
			t.Errorf("holders = %v, want one", holders)
		}
	})
}

// @AC-8
func sameJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	ok(t, errors.Join(json.Unmarshal([]byte(a), &x), json.Unmarshal([]byte(b), &y)))
	return reflect.DeepEqual(x, y)
}

func TestTemplateLifecycle(t *testing.T) {
	forEachExecMode(t, func(t *testing.T, s *Store, db *pgxpool.Pool) {
		seeded := must(s.ActiveTemplates(ctx))(t)
		var ids []string
		for _, r := range seeded {
			ids = append(ids, r.TemplateID)
			if r.CreatedBy != sources.SystemOwner || r.Version != 1 {
				t.Errorf("seeded template = %+v", r)
			}
			// Migrations 016 and 017 write the payloads as SQL, past ManageTemplate's validation.
			template := must(sources.TemplateProto(&r))(t)
			payload, invalid, err := sources.TemplatePayload(template.GetPayload())
			if err != nil || invalid != "" || !sameJSON(t, payload, r.Payload) {
				t.Errorf("seeded template %s is not valid as authored: %q, %v\nstored %s\nauthored %s", r.TemplateID, invalid, err, r.Payload, payload)
			}
			if p := template.GetPayload(); p.GetDisplayName() != r.Name || p.GetExtractorModule() != "" {
				t.Errorf("seeded template %s = %v", r.TemplateID, p)
			}
		}
		slices.Sort(ids)
		if want := []string{"tpl-prnewswire_releases", "tpl-robinhood_snacks", "tpl-sec_edgar_8k", "tpl-sec_edgar_form4"}; !slices.Equal(ids, want) {
			t.Errorf("seeded templates = %v, want %v", ids, want)
		}
		created := must(s.CreateTemplate(ctx, "t1", "N", "", `{"slug": "s", "reliability_weight": 1.0}`, "admin"))(t)
		if created.Version != 1 || created.RetiredAt != nil || created.CreatedBy != "admin" || created.Payload != `{"slug": "s", "reliability_weight": 1.0}` {
			t.Errorf("created = %+v", created)
		}
		if again := must(s.CreateTemplate(ctx, "t1", "N", "", `{}`, "admin"))(t); again != nil {
			t.Errorf("a taken id returned %+v", again)
		}
		updated := must(s.UpdateTemplate(ctx, "t1", "N2", "D", `{}`))(t)
		if updated.Version != 2 || updated.Name != "N2" || updated.Payload != "{}" || !updated.UpdatedAt.After(created.UpdatedAt) {
			t.Errorf("updated = %+v", updated)
		}
		if got := must(s.LatestTemplateVersions(ctx, []string{"t1", "missing"}))(t); len(got) != 1 || got["t1"] != 2 {
			t.Errorf("versions = %v", got)
		}
		retired := must(s.RetireTemplate(ctx, "t1"))(t)
		again := must(s.RetireTemplate(ctx, "t1"))(t)
		if retired.RetiredAt == nil || !again.RetiredAt.Equal(*retired.RetiredAt) || !again.UpdatedAt.After(*retired.RetiredAt) {
			t.Errorf("retired = %+v, again %+v", retired, again)
		}
		if row := must(s.UpdateTemplate(ctx, "t1", "x", "", `{}`))(t); row != nil {
			t.Errorf("a retired template was updated: %+v", row)
		}
		if got := must(s.LatestTemplateVersions(ctx, []string{"t1"}))(t); len(got) != 0 {
			t.Errorf("a retired template has version %v", got)
		}
		if row := must(s.Template(ctx, "t1"))(t); row == nil || row.RetiredAt == nil {
			t.Errorf("a retired template must stay readable: %+v", row)
		}
		if row := must(s.Template(ctx, "missing"))(t); row != nil {
			t.Errorf("a missing template = %+v", row)
		}
		if len(must(s.ActiveTemplates(ctx))(t)) != len(seeded) {
			t.Error("a retired template is still listed")
		}
	})
}
