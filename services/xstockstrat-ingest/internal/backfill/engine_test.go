package backfill

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/testdata"
)

type memStore struct {
	*testdata.Calls
	jobs   map[string]*JobRow
	chunks []Chunk // incomplete ones, in plan order
}

func (s *memStore) UpdateJob(ctx context.Context, id string, u JobUpdate) error {
	call := "update " + id
	add := func(name string, set bool, value func() any) {
		if set {
			call += fmt.Sprintf(" %s=%v", name, value())
		}
	}
	add("status", u.Status != nil, func() any { return ingestv1.BackfillStatus(*u.Status).String()[len("BACKFILL_STATUS_"):] })
	add("bars", u.BarsProcessed != nil, func() any { return *u.BarsProcessed })
	add("bars_total", u.BarsTotal != nil, func() any { return *u.BarsTotal })
	add("chunks_total", u.ChunksTotal != nil, func() any { return *u.ChunksTotal })
	add("chunks", u.ChunksCompleted != nil, func() any { return *u.ChunksCompleted })
	add("failed", u.FailedSymbols != nil, func() any { return *u.FailedSymbols })
	add("error", u.Error != nil, func() any { return *u.Error })
	add("started", u.StartedAt != nil, func() any { return "now" })
	add("completed", u.CompletedAt != nil, func() any { return "now" })
	add("results", u.SymbolResults != nil, func() any { return *u.SymbolResults })
	return s.Do(ctx, "%s", call)
}
func (s *memStore) Job(ctx context.Context, id string) (*JobRow, error) {
	return s.jobs[id], s.Do(ctx, "job %s", id)
}
func (s *memStore) InsertChunks(ctx context.Context, id string, chunks []Chunk) error {
	for i, c := range chunks {
		c.ID = fmt.Sprintf("c%d", i+1)
		s.chunks = append(s.chunks, c)
	}
	return s.Do(ctx, "chunks %s %d", id, len(chunks))
}
func (s *memStore) IncompleteChunks(ctx context.Context, id string) ([]Chunk, error) {
	return s.chunks, s.Do(ctx, "incomplete %s", id)
}
func (s *memStore) MarkChunkRunning(ctx context.Context, id string) error {
	return s.Do(ctx, "running %s", id)
}
func (s *memStore) MarkChunkCompleted(ctx context.Context, id string, bars int64) error {
	return s.Do(ctx, "done %s %d", id, bars)
}
func (s *memStore) MarkChunkFailed(ctx context.Context, id, reason string) error {
	return s.Do(ctx, "failed %s %s", id, reason)
}
func (s *memStore) JobsWithIncompleteChunks(ctx context.Context) ([]string, error) {
	return slices.Sorted(func(yield func(string) bool) {
		for id := range s.jobs {
			if !yield(id) {
				return
			}
		}
	}), s.Do(ctx, "resumable")
}
func (s *memStore) JobSymbols(ctx context.Context, id string) ([]string, error) {
	return []string{"MSFT", "AAPL"}, s.Do(ctx, "symbols %s", id) // the database's collation decides the order
}

type limits struct {
	jobs, attempts, maxBars, window, chunks int
	noRetry                                 bool
	changed                                 func(string, string)
}

func (l *limits) BackfillMaxConcurrentJobs() int   { return l.jobs }
func (l *limits) BackfillRetryOnFailure() bool     { return !l.noRetry }
func (l *limits) BackfillMaxRetryAttempts() int    { return l.attempts }
func (l *limits) BackfillChunkMaxBars() int        { return l.maxBars }
func (l *limits) BackfillChunkWindowDays() int     { return l.window }
func (l *limits) BackfillMaxConcurrentChunks() int { return l.chunks }
func (l *limits) OnChange(fn func(string, string)) { l.changed = fn }

type rig struct {
	*Engine
	store  *memStore
	peers  *testdata.Peers
	limits *limits
	stop   context.CancelFunc
	logs   *testdata.Logs
	wakes  atomic.Int32
}

func newRig(t *testing.T) *rig {
	t.Helper()
	calls := &testdata.Calls{}
	r := &rig{
		store:  &memStore{Calls: calls, jobs: map[string]*JobRow{}},
		peers:  &testdata.Peers{Calls: calls},
		limits: &limits{jobs: 3, attempts: 3, maxBars: 200000, window: 90, chunks: 1},
		logs:   testdata.CaptureLogs(t),
	}
	life, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	r.stop = stop
	r.Engine = NewEngine(life, r.store, r.peers, r.peers, r.peers, r.limits, func() {
		r.wakes.Add(1)
		_ = calls.Do(context.Background(), "wake")
	})
	return r
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func window(start, end time.Time) *commonv1.TimeRange {
	return &commonv1.TimeRange{Start: timestamppb.New(start), End: timestamppb.New(end)}
}

// request covers 180 days: two chunks of at most 90 days.
func request(symbols ...string) *ingestv1.TriggerBackfillRequest {
	return &ingestv1.TriggerBackfillRequest{Symbols: symbols, TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY, Range: window(date(2024, 1, 1), date(2024, 6, 29))}
}

func gapsOnly(req *ingestv1.TriggerBackfillRequest) *ingestv1.TriggerBackfillRequest {
	req.FillMode = ingestv1.FillMode_FILL_MODE_GAPS_ONLY
	return req
}

func (r *rig) start(t *testing.T, id string, req *ingestv1.TriggerBackfillRequest) {
	t.Helper()
	kind := KindBars
	if req.GetDataKind() == ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS {
		kind = KindFundamentals
	}
	if err := r.Start(context.Background(), NewJob{JobID: id, Symbols: req.GetSymbols(), Timeframe: "1d", DataKind: kind}, req); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) runJob(t *testing.T, req *ingestv1.TriggerBackfillRequest) {
	t.Helper()
	r.start(t, "j", req)
	r.Wait()
}

func (r *rig) logged(t *testing.T, level slog.Level, msg string) {
	t.Helper()
	if r.logs.Count(level, msg) != 1 {
		var got []string
		for _, rec := range r.logs.Records() {
			got = append(got, rec.Level.String()+" "+rec.Message)
		}
		t.Errorf("no %s record %q in:\n  %s", level, msg, strings.Join(got, "\n  "))
	}
}

func wrote(bars int64) func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
	return func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		return &marketdatav1.BackfillBarsResponse{BarsWritten: bars}, nil
	}
}

var unavailable = status.Error(codes.Unavailable, "vendor down")

func TestJobRunsItsChunksInOrder(t *testing.T) {
	r := newRig(t)
	r.peers.Bars = wrote(10)
	req := request("AAPL", "MSFT")
	req.Overwrite = true
	var sent *marketdatav1.BackfillBarsRequest
	r.peers.Bars = func(_ int, in *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		sent = in
		return &marketdatav1.BackfillBarsResponse{BarsWritten: 10}, nil
	}
	r.runJob(t, req)
	testdata.Same(t, r.store.All(), []string{
		`event ingest.backfill.queued {"data_kind":"BARS","job_id":"j","symbols":["AAPL","MSFT"],"timeframe":"1d"}`,
		"update j status=RUNNING started=now",
		`event ingest.backfill.running {"job_id":"j","symbols":["AAPL","MSFT"]}`,
		"chunks j 2",
		"update j bars_total=260 chunks_total=2",
		"incomplete j",
		"running c1", "bars [AAPL MSFT] 2024-01-01..2024-03-31", "done c1 10",
		`update j bars=10 chunks=1 results={"c1": {}}`,
		"running c2", "bars [AAPL MSFT] 2024-03-31..2024-06-29", "done c2 10",
		`update j bars=20 chunks=2 results={"c1": {}, "c2": {}}`,
		"update j status=COMPLETED bars=20 chunks=2 failed=[] completed=now",
		"wake",
		`event ingest.backfill.completed {"bars_written":20,"failed_symbols":[],"incomplete_symbols":[],"job_id":"j"}`,
	})
	if sent.GetTimeframe() != "1d" || sent.GetTimeframeEnum() != commonv1.Timeframe_TIMEFRAME_1DAY || !sent.GetOverwriteExisting() { //nolint:staticcheck // still sent
		t.Errorf("request = %v", sent)
	}
	event := r.peers.Events()[0]
	if event.GetStreamKey() != "backfill:j" || event.GetSourceService() != "xstockstrat-ingest" || event.GetUserId() != "" {
		t.Errorf("event = %v", event)
	}
	r.logged(t, slog.LevelInfo, "backfill job j running symbols=['AAPL', 'MSFT']")
	r.logged(t, slog.LevelInfo, "backfill job j planned 2 chunk(s)")
	r.logged(t, slog.LevelInfo, "backfill job j completed bars=20 chunks=2/2")
}

func result(symbol string, outcome commonv1.BackfillSymbolOutcome, reason string) *commonv1.BackfillSymbolResult {
	return &commonv1.BackfillSymbolResult{Symbol: symbol, Outcome: outcome, Reason: reason}
}

func TestFailedSymbolsAreRetriedThenReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		began := time.Now()
		var waits []time.Duration
		r.peers.Bars = func(n int, in *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
			waits = append(waits, time.Since(began))
			resp := &marketdatav1.BackfillBarsResponse{BarsWritten: 1, FailedSymbols: []string{"BAD"}, SymbolResults: []*commonv1.BackfillSymbolResult{result("BAD", outcomeFailed, fmt.Sprintf("try %d", n))}}
			if n == 0 {
				resp.FailedSymbols = append(resp.FailedSymbols, "LATE")
				resp.SymbolResults = append(resp.SymbolResults, result("SKIP", outcomeSkipped, "no plan"))
			}
			return resp, nil
		}
		req := request("AAPL", "BAD", "LATE", "SKIP")
		req.Range = window(date(2024, 1, 1), date(2024, 1, 10))
		r.runJob(t, req)
		if want := []time.Duration{0, 2 * time.Second, 6 * time.Second, 14 * time.Second}; !slices.Equal(waits, want) {
			t.Errorf("attempts at %v, want %v", waits, want)
		}
		testdata.Same(t, r.store.Matching("bars"), []string{
			"bars [AAPL BAD LATE SKIP] 2024-01-01..2024-01-10", "bars [BAD LATE] 2024-01-01..2024-01-10", "bars [BAD] 2024-01-01..2024-01-10", "bars [BAD] 2024-01-01..2024-01-10",
		})
		const results = `{"c1": {"SKIP": {"outcome": 2, "reason": "no plan"}, "BAD": {"outcome": 1, "reason": "try 3"}}}`
		all := r.store.All()
		testdata.Same(t, all[len(all)-6:], []string{
			"done c1 4", "update j bars=4 chunks=1 results=" + strings.NewReplacer(`"outcome": 2`, fmt.Sprintf(`"outcome": %d`, outcomeSkipped), `"outcome": 1`, fmt.Sprintf(`"outcome": %d`, outcomeFailed)).Replace(results),
			"update j status=PARTIAL bars=4 chunks=1 failed=[BAD] completed=now", "wake",
			`event ingest.backfill.completed {"bars_written":4,"failed_symbols":["BAD"],"incomplete_symbols":[],"job_id":"j"}`,
			"alert Backfill job j partial: some chunks/symbols failed to backfill",
		})
		alert := r.peers.Alerts()[0]
		if alert.GetSeverity().String() != "ALERT_SEVERITY_WARNING" || alert.GetTitle() != "Backfill j partial" || alert.GetCategory() != "backfill" ||
			alert.GetTags()[0] != "job_id:j" || testdata.JSON(alert.GetContext()) != `{"error":"some chunks/symbols failed to backfill","failed_symbols":["BAD"],"job_id":"j"}` {
			t.Errorf("alert = %v", alert)
		}
		r.logged(t, slog.LevelInfo, "backfill job j partial bars=4 chunks=1/1")
	})
}

func TestAllChunksFailing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.limits.attempts = 1
		r.peers.Fail("bars", unavailable)
		r.runJob(t, request("AAPL"))
		if n := len(r.store.Matching("bars")); n != 4 {
			t.Errorf("%d fetches, want two per chunk", n)
		}
		text := unavailable.Error()
		entry := fmt.Sprintf(`{"AAPL": {"outcome": %d, "reason": "%s"}}`, outcomeFailed, text)
		all := r.store.All()
		testdata.Same(t, all[len(all)-6:], []string{
			"failed c2 " + text, `update j bars=0 chunks=0 results={"c1": ` + entry + `, "c2": ` + entry + `}`,
			"update j status=FAILED bars=0 chunks=0 failed=[AAPL] completed=now", "wake",
			`event ingest.backfill.failed {"error":"all chunks failed","failed_symbols":["AAPL"],"job_id":"j"}`,
			"alert Backfill job j failed: all backfill chunks failed",
		})
		if s := r.peers.Alerts()[0].GetSeverity().String(); s != "ALERT_SEVERITY_ERROR" {
			t.Errorf("severity = %s", s)
		}
		r.logged(t, slog.LevelError, "backfill job j failed: all chunk(s) errored")
		r.logged(t, slog.LevelWarn, "backfill job j chunk c1 failed: "+text)
	})
}

func TestRetryLimits(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*limits)
		err    error
		want   int
	}{
		"transient":       {func(l *limits) { l.attempts = 2 }, unavailable, 3},
		"stored zero":     {func(l *limits) { l.attempts = 0 }, unavailable, 1},
		"disabled":        {func(l *limits) { l.noRetry = true }, unavailable, 1},
		"invalid request": {func(*limits) {}, status.Error(codes.InvalidArgument, "1d only"), 1},
	} {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t)
			c.change(r.limits)
			r.peers.Fail("bars", c.err)
			req := request("AAPL")
			req.Range = window(date(2024, 1, 1), date(2024, 1, 10))
			r.runJob(t, req)
			if n := len(r.store.Matching("bars")); n != c.want {
				t.Errorf("%s: %d fetches, want %d", name, n, c.want)
			}
		})
	}
}

// A chunk whose last attempt raised but which wrote bars before is completed, its rest failed.
func TestAChunkWithBarsIsNotFailedByALaterError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.limits.attempts = 1
		r.peers.Bars = func(n int, _ *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
			if n == 0 {
				return &marketdatav1.BackfillBarsResponse{BarsWritten: 5, FailedSymbols: []string{"MSFT"}}, nil
			}
			return nil, unavailable
		}
		req := request("AAPL", "MSFT")
		req.Range = window(date(2024, 1, 1), date(2024, 1, 10))
		r.runJob(t, req)
		testdata.Same(t, r.store.Matching("done"), []string{"done c1 5"})
		if got := r.store.Matching("update j status=PARTIAL"); len(got) != 1 || !strings.Contains(got[0], "failed=[MSFT]") {
			t.Errorf("final update = %v", got)
		}
	})
}

func TestChunksRunInParallelUpToTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.limits.chunks, r.limits.window = 2, 30
		var now, peak atomic.Int32
		r.peers.Bars = func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
			peak.Store(max(peak.Load(), now.Add(1)))
			time.Sleep(time.Second)
			now.Add(-1)
			return &marketdatav1.BackfillBarsResponse{BarsWritten: 1}, nil
		}
		began := time.Now()
		r.runJob(t, request("AAPL"))
		if peak.Load() != 2 || time.Since(began) != 3*time.Second {
			t.Errorf("six chunks: peak %d, took %v", peak.Load(), time.Since(began))
		}
		if got := r.store.Matching("update j status=COMPLETED"); len(got) != 1 || !strings.Contains(got[0], "bars=6 chunks=6") {
			t.Errorf("final update = %v", got)
		}
	})
}

func TestJobsWaitForASlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.limits.jobs = 1
		release := make(chan struct{})
		r.peers.Bars = func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
			<-release
			return &marketdatav1.BackfillBarsResponse{}, nil
		}
		req := request("AAPL")
		req.Range = window(date(2024, 1, 1), date(2024, 1, 10))
		r.start(t, "j1", req)
		synctest.Wait()
		r.start(t, "j2", req)
		synctest.Wait()
		r.start(t, "j3", req)
		synctest.Wait()
		testdata.Same(t, append(r.store.Matching("update j1 status=R"), r.store.Matching("update j2")...), []string{"update j1 status=RUNNING started=now"})
		r.limits.jobs = 2
		r.limits.changed("ingest", "2")
		synctest.Wait()
		if len(r.store.Matching("update j2 status=RUNNING")) != 1 || len(r.store.Matching("update j3")) != 0 {
			t.Errorf("after the limit rose: %v", r.store.Matching("update"))
		}
		close(release)
		r.Wait()
		if len(r.store.Matching("update j3 status=COMPLETED")) != 1 {
			t.Error("the last job never ran")
		}
	})
}

func gaps(ranges ...*commonv1.TimeRange) *marketdatav1.GetDataCoverageResponse {
	return &marketdatav1.GetDataCoverageResponse{Gaps: ranges}
}

func TestGapsOnlyPlansTheMissingRanges(t *testing.T) {
	r := newRig(t)
	r.limits.window = 30
	r.peers.Bars = wrote(1)
	r.peers.Coverage = func(n int, in *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
		switch n {
		case 0:
			return gaps(
				window(date(2024, 1, 2), date(2024, 1, 3)), window(date(2024, 1, 20), date(2024, 2, 1)), // within 30 days: one unit
				window(date(2024, 3, 1), date(2024, 3, 5)),
				&commonv1.TimeRange{Start: timestamppb.New(date(2024, 6, 20))}, // open end: the range's end
			), nil
		case 1:
			return gaps(window(date(2024, 2, 1), date(2024, 2, 2))), nil
		}
		return gaps(), nil
	}
	r.runJob(t, gapsOnly(request("AAPL", "MSFT", "FULL")))
	testdata.Same(t, r.store.Matching("bars"), []string{
		"bars [AAPL] 2024-01-02..2024-02-01", "bars [AAPL] 2024-03-01..2024-03-05", "bars [AAPL] 2024-06-20..2024-06-29", "bars [MSFT] 2024-02-01..2024-02-02",
	})
	testdata.Same(t, r.store.Matching("coverage"), []string{
		"coverage AAPL 2024-01-01..2024-06-29", "coverage MSFT 2024-01-01..2024-06-29", "coverage FULL 2024-01-01..2024-06-29",
		"coverage AAPL 2024-01-01..2024-06-29", "coverage MSFT 2024-01-01..2024-06-29",
	})
	testdata.Same(t, r.store.Matching("update j bars_total"), []string{`update j bars_total=32 chunks_total=4 results={"gaps_only": {}}`})
	if got := r.store.Matching("update j status=COMPLETED"); len(got) != 1 {
		t.Errorf("final update = %v", r.store.Matching("update"))
	}
}

func TestALongGapStaysOneUnit(t *testing.T) {
	r := newRig(t)
	r.limits.window = 30
	r.peers.Coverage = func(n int, _ *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
		if n == 0 {
			return gaps(window(date(2024, 1, 1), date(2024, 2, 15)), window(date(2024, 2, 16), date(2024, 2, 17))), nil
		}
		return gaps(), nil
	}
	r.runJob(t, gapsOnly(request("AAPL")))
	testdata.Same(t, r.store.Matching("bars"), []string{
		"bars [AAPL] 2024-01-01..2024-01-31", "bars [AAPL] 2024-01-31..2024-02-15", "bars [AAPL] 2024-02-16..2024-02-17",
	})
}

func TestNothingToFetchCompletes(t *testing.T) {
	r := newRig(t)
	r.runJob(t, gapsOnly(request("AAPL")))
	all := r.store.All()
	testdata.Same(t, all[3:], []string{
		"coverage AAPL 2024-01-01..2024-06-29", "update j status=COMPLETED chunks_total=0 chunks=0 completed=now", "wake",
		`event ingest.backfill.completed {"bars_written":0,"chunks_total":0,"failed_symbols":[],"job_id":"j"}`,
	})
	r.logged(t, slog.LevelInfo, "backfill job j completed with no chunks (nothing to fetch)")
}

func TestAnUnsetRangeIsTheLastYear(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(date(2001, 1, 1)))
		r := newRig(t)
		r.limits.window = 1000
		req := request("AAPL")
		req.Range = nil
		r.runJob(t, req)
		testdata.Same(t, r.store.Matching("bars"), []string{"bars [AAPL] 2000-01-02..2001-01-01"})
	})
}

func TestVerifyNamesTheSessionsStillMissing(t *testing.T) {
	head, inner := window(date(2024, 1, 1), date(2024, 1, 5)), window(date(2024, 3, 1), date(2024, 3, 4))
	for name, c := range map[string]struct {
		before int64
		after  *marketdatav1.GetDataCoverageResponse
		reason string
	}{
		"filled":                          {after: gaps()},
		"head before the listing":         {after: gaps(head)},
		"head after older bars":           {before: 1, after: gaps(head), reason: "missing sessions 2024-01-01..2024-01-05"},
		"interior behind a carved head":   {after: gaps(head, inner), reason: "missing sessions 2024-03-01..2024-03-04"},
		"interior behind a missing head":  {before: 1, after: gaps(head, inner), reason: "missing sessions 2024-01-01..2024-01-05; 2024-03-01..2024-03-04"},
		"interior gap first in the reply": {before: 9, after: gaps(inner), reason: "missing sessions 2024-03-01..2024-03-04"},
	} {
		r := newRig(t)
		r.peers.Bars = wrote(3)
		r.peers.Coverage = func(n int, in *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
			switch n {
			case 0:
				return gaps(inner), nil
			case 1:
				return c.after, nil
			}
			return &marketdatav1.GetDataCoverageResponse{BarsTotal: c.before}, nil
		}
		r.runJob(t, gapsOnly(request("AAPL")))
		if len(c.after.GetGaps()) > 0 {
			start := c.after.GetGaps()[0].GetStart().AsTime()
			want := "coverage AAPL " + start.AddDate(0, 0, -730).Format(time.DateOnly) + ".." + start.Format(time.DateOnly)
			if got := r.store.Matching("coverage"); len(got) != 3 || got[2] != want {
				t.Errorf("%s: probe = %v, want %s", name, got, want)
			}
		}
		entry, final, list := "{}", "COMPLETED", "[]"
		if c.reason != "" {
			entry = fmt.Sprintf(`{"AAPL": {"outcome": %d, "reason": "%s"}}`, outcomeIncomplete, c.reason)
			final, list = "PARTIAL", `["AAPL"]`
			r.logged(t, slog.LevelWarn, "backfill job j incomplete: {'AAPL': '"+c.reason+"'}")
		}
		all := r.store.All()
		testdata.Same(t, all[len(all)-4:], []string{
			`update j results={"gaps_only": ` + entry + `, "c1": {}}`,
			"update j status=" + final + " bars=3 chunks=1 failed=[] completed=now", "wake",
			`event ingest.backfill.completed {"bars_written":3,"failed_symbols":[],"incomplete_symbols":` + list + `,"job_id":"j"}`,
		})
	}
}

func TestVerifyFailureIsAFailedSymbol(t *testing.T) {
	for name, answer := range map[string]func() (*marketdatav1.GetDataCoverageResponse, error){
		unavailable.Error():                  func() (*marketdatav1.GetDataCoverageResponse, error) { return nil, unavailable },
		"a coverage gap has no start or end": func() (*marketdatav1.GetDataCoverageResponse, error) { return gaps(&commonv1.TimeRange{}), nil },
	} {
		r := newRig(t)
		r.peers.Bars = wrote(3)
		r.peers.Coverage = func(n int, _ *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
			if n == 0 {
				return gaps(window(date(2024, 3, 1), date(2024, 3, 4))), nil
			}
			return answer()
		}
		r.runJob(t, gapsOnly(request("AAPL")))
		want := fmt.Sprintf(`update j results={"gaps_only": {"AAPL": {"outcome": %d, "reason": "coverage verify failed: %s"}}, "c1": {}}`, outcomeFailed, name)
		testdata.Same(t, r.store.Matching("update j results"), []string{want})
		if got := r.store.Matching("update j status=PARTIAL"); len(got) != 1 || !strings.Contains(got[0], "failed=[AAPL]") || len(r.peers.Alerts()) != 1 {
			t.Errorf("%s: final update %v, %d alerts", name, got, len(r.peers.Alerts()))
		}
	}
}

func TestSkippedSymbolsAreNotVerified(t *testing.T) {
	r := newRig(t)
	r.peers.Coverage = func(int, *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
		return gaps(window(date(2024, 3, 1), date(2024, 3, 4))), nil
	}
	r.peers.Bars = func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		return &marketdatav1.BackfillBarsResponse{SymbolResults: []*commonv1.BackfillSymbolResult{result("AAPL", outcomeSkipped, "429")}}, nil
	}
	r.runJob(t, gapsOnly(request("AAPL")))
	if n := len(r.store.Matching("coverage")); n != 1 || len(r.store.Matching("update j status=COMPLETED")) != 1 {
		t.Errorf("%d coverage calls, updates %v", n, r.store.Matching("update"))
	}
}

func TestFundamentals(t *testing.T) {
	for name, c := range map[string]struct {
		resp     *marketdatav1.BackfillFundamentalsResponse
		final    string
		failed   string
		failures string
		results  string
	}{
		"clean":   {&marketdatav1.BackfillFundamentalsResponse{PeriodsWritten: 8}, "COMPLETED", "[]", "[]", "{}"},
		"skipped": {&marketdatav1.BackfillFundamentalsResponse{SymbolResults: []*commonv1.BackfillSymbolResult{result("X", outcomeSkipped, "etf")}}, "COMPLETED", "[]", "[]", fmt.Sprintf(`{"X": {"outcome": %d, "reason": "etf"}}`, outcomeSkipped)},
		"failed":  {&marketdatav1.BackfillFundamentalsResponse{PeriodsWritten: 4, FailedSymbols: []string{"X"}}, "PARTIAL", "[X]", `["X"]`, fmt.Sprintf(`{"X": {"outcome": %d, "reason": ""}}`, outcomeFailed)},
	} {
		r := newRig(t)
		var sent *marketdatav1.BackfillFundamentalsRequest
		r.peers.Fundamentals = func(in *marketdatav1.BackfillFundamentalsRequest) (*marketdatav1.BackfillFundamentalsResponse, error) {
			sent = in
			return c.resp, nil
		}
		r.runJob(t, &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, DataKind: ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS, Overwrite: true})
		n := c.resp.GetPeriodsWritten()
		testdata.Same(t, r.store.All()[3:], []string{
			"fundamentals [X] -..-",
			fmt.Sprintf(`update j status=%s bars=%d failed=%s completed=now results={"fundamentals": %s}`, c.final, n, c.failed, c.results),
			"wake",
			fmt.Sprintf(`event ingest.backfill.completed {"data_kind":"FUNDAMENTALS","failed_symbols":%s,"job_id":"j","periods_written":%d}`, c.failures, n),
		})
		if !sent.GetOverwrite() || sent.GetRange() == nil {
			t.Errorf("%s: request = %v", name, sent)
		}
		r.logged(t, slog.LevelInfo, fmt.Sprintf("fundamentals backfill job j completed: %d periods, %d failed symbols", n, len(c.resp.GetFailedSymbols())))
	}
}

func TestAJobErrorMarksItFailed(t *testing.T) {
	for name, c := range map[string]struct {
		err    error
		detail string
	}{
		"peer status":         {status.Error(codes.Unavailable, "vendor down"), "UNAVAILABLE — vendor down"},
		"status without text": {status.Error(codes.DeadlineExceeded, ""), "DEADLINE_EXCEEDED"},
		"other":               {errors.New("dial 10.0.0.1"), "unexpected error — see the alert details"},
	} {
		r := newRig(t)
		r.limits.jobs = 1
		r.peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, "fundamentals") {
				return c.err
			}
			if strings.Contains(call, "status=FAILED") && r.slots.inUse != 0 {
				t.Errorf("%s: the FAILED write holds the job slot", name)
			}
			return nil
		})
		r.runJob(t, &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, DataKind: ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS})
		testdata.Same(t, r.store.All()[4:], []string{
			"update j status=FAILED error=" + c.err.Error() + " completed=now", "wake",
			`event ingest.backfill.failed {"error":"` + c.err.Error() + `","job_id":"j"}`,
			"alert Backfill job j failed: " + c.detail,
		})
		if got := testdata.JSON(r.peers.Alerts()[0].GetContext()); got != `{"error":"`+c.err.Error()+`","failed_symbols":["X"],"job_id":"j"}` {
			t.Errorf("%s: alert context %s", name, got)
		}
		r.logged(t, slog.LevelError, "backfill job j failed: "+c.err.Error())
	}
}

func TestAFailedWriteOfTheFailureIsLogged(t *testing.T) {
	r := newRig(t)
	r.peers.Fail("update", errors.New("db down"))
	r.runJob(t, request("AAPL"))
	if len(r.peers.Alerts()) != 0 || r.wakes.Load() != 0 {
		t.Errorf("calls = %v", r.store.All())
	}
	r.logged(t, slog.LevelError, "backfill job j could not be marked failed: db down")
}

// The runner stops at the first chunk whose bookkeeping fails; the chunks beside it go on.
func TestFirstChunkErrorEndsTheRunnerWhileOthersFinish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.limits.chunks = 2
		r.peers.Bars = func(_ int, in *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
			if in.GetRange().GetStart().AsTime().Equal(date(2024, 3, 31)) {
				time.Sleep(time.Minute)
			}
			return &marketdatav1.BackfillBarsResponse{BarsWritten: 1}, nil
		}
		r.peers.Fail("done c1", errors.New("db down"))
		began := time.Now()
		r.start(t, "j", request("AAPL"))
		synctest.Wait()
		if len(r.store.Matching("update j status=FAILED")) != 1 || time.Since(began) != 0 {
			t.Errorf("the job did not fail at once: %v", r.store.Matching("update"))
		}
		r.Wait()
		if time.Since(began) != time.Minute || len(r.store.Matching("done c2")) != 1 {
			t.Errorf("Wait returned after %v; calls %v", time.Since(began), r.store.All())
		}
	})
}

func TestCancellation(t *testing.T) {
	t.Run("while queued", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t)
			r.limits.jobs = 0
			r.start(t, "j", request("AAPL"))
			synctest.Wait()
			if err := r.Cancel(context.Background(), "j"); err != nil {
				t.Fatal(err)
			}
			r.limits.jobs = 1
			r.limits.changed("", "")
			r.Wait()
			testdata.Same(t, r.store.All()[1:], []string{"update j status=CANCELED completed=now", "wake", `event ingest.backfill.canceled {"canceled":true,"job_id":"j"}`})
			r.logged(t, slog.LevelInfo, "backfill job j canceled while queued; not starting")
			if r.canceled.has("j") {
				t.Error("the cancellation was not forgotten")
			}
		})
	})
	cancelAt := func(t *testing.T, r *rig, prefix string) {
		r.peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, prefix) {
				r.canceled.add("j")
			}
			return nil
		})
	}
	noFinalWrite := func(t *testing.T, r *rig) {
		t.Helper()
		if r.wakes.Load() != 0 || len(r.peers.Alerts()) != 0 || len(r.store.Matching("event ingest.backfill.completed")) != 0 {
			t.Errorf("calls after the cancellation: %v", r.store.All())
		}
		if r.canceled.has("j") {
			t.Error("the cancellation was not forgotten")
		}
	}
	t.Run("before the chunks", func(t *testing.T) {
		r := newRig(t)
		cancelAt(t, r, "incomplete")
		r.runJob(t, request("AAPL"))
		noFinalWrite(t, r)
		if len(r.store.Matching("bars")) != 0 {
			t.Error("a chunk was fetched")
		}
	})
	t.Run("during the chunks", func(t *testing.T) {
		r := newRig(t)
		cancelAt(t, r, "bars")
		r.runJob(t, request("AAPL"))
		noFinalWrite(t, r)
		// Python checks every chunk before the first fetch, so a later cancellation stops none.
		if n := len(r.store.Matching("bars")); n != 2 {
			t.Errorf("%d chunks fetched, want both", n)
		}
	})
	t.Run("during verify", func(t *testing.T) {
		r := newRig(t)
		r.peers.Coverage = func(n int, _ *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
			if n == 2 {
				r.canceled.add("j")
			}
			return gaps(window(date(2024, 3, 1), date(2024, 3, 4))), nil
		}
		r.runJob(t, gapsOnly(request("AAPL", "MSFT")))
		noFinalWrite(t, r)
		if n := len(r.store.Matching("coverage")); n != 4 { // two plans, one check, its probe
			t.Errorf("%d coverage calls", n)
		}
	})
	t.Run("fundamentals mid-run", func(t *testing.T) {
		r := newRig(t)
		cancelAt(t, r, "fundamentals")
		r.runJob(t, &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, DataKind: ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS})
		noFinalWrite(t, r)
		r.logged(t, slog.LevelInfo, "fundamentals backfill job j canceled mid-run; not finalizing")
	})
	t.Run("then an error", func(t *testing.T) {
		r := newRig(t)
		r.peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, "chunks") {
				r.canceled.add("j")
				return errors.New("boom")
			}
			return nil
		})
		r.runJob(t, request("AAPL"))
		noFinalWrite(t, r)
		r.logged(t, slog.LevelInfo, "backfill job j canceled; not marking failed: boom")
	})
	t.Run("registered before the write", func(t *testing.T) {
		r := newRig(t)
		r.peers.OnCall(func(call string) error {
			if strings.Contains(call, "CANCELED") && !r.canceled.has("j") {
				t.Error("the CANCELED row was written before the runner could know")
			}
			return errors.New("db down")
		})
		if err := r.Cancel(context.Background(), "j"); err == nil || r.wakes.Load() != 0 {
			t.Errorf("Cancel = %v with %d wakes", err, r.wakes.Load())
		}
	})
}

func TestResume(t *testing.T) {
	r := newRig(t)
	r.limits.jobs = 0 // a resumed job takes no slot
	stored := `{"old": {"MSFT": {"outcome": 1, "reason": "x"}}, "c1": {"AAPL": {"outcome": 1, "reason": "stale"}}}`
	r.store.jobs["j"] = &JobRow{JobID: "j", Status: StatusFailed, Timeframe: "1Day", SymbolResults: &stored}
	r.store.chunks = []Chunk{{ID: "c1", Symbols: []string{"AAPL"}, Start: date(2024, 1, 1), End: date(2024, 1, 5)}}
	r.peers.Bars = func(_ int, in *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		if in.GetTimeframeEnum() != commonv1.Timeframe_TIMEFRAME_1DAY || in.GetOverwriteExisting() {
			t.Errorf("request = %v", in)
		}
		return &marketdatav1.BackfillBarsResponse{BarsWritten: 4}, nil
	}
	if n, err := r.Resume(context.Background()); n != 1 || err != nil {
		t.Fatalf("Resume = %d, %v", n, err)
	}
	r.Wait()
	testdata.Same(t, r.store.All(), []string{
		"resumable", "job j", "update j status=RUNNING", "incomplete j", "running c1", "bars [AAPL] 2024-01-01..2024-01-05", "done c1 4",
		`update j bars=4 chunks=1 results={"old": {"MSFT": {"outcome": 1, "reason": "x"}}, "c1": {}}`,
		"update j status=COMPLETED bars=4 chunks=1 failed=[] completed=now", "wake",
		`event ingest.backfill.completed {"bars_written":4,"failed_symbols":[],"incomplete_symbols":[],"job_id":"j"}`,
	})
	traces := map[string]bool{}
	for _, c := range r.peers.Contexts() {
		md := testdata.Outgoing(c)
		if len(md) != 1 || len(md.Get("x-trace-id")) != 1 {
			t.Errorf("metadata = %v, want one trace id and no identity", md)
		}
		traces[strings.Join(md.Get("x-trace-id"), "")] = true
	}
	if len(traces) != 1 {
		t.Errorf("%d trace ids for one resumed job", len(traces))
	}
	r.logged(t, slog.LevelInfo, "resuming backfill job j with 1 incomplete chunk(s)")
}

func TestResumeVerifiesAGapsOnlyJob(t *testing.T) {
	r := newRig(t)
	r.store.jobs["j"] = &JobRow{JobID: "j", Status: StatusFailed, SymbolResults: new(`{"gaps_only": {}}`), RangeEnd: new(date(2024, 6, 1))}
	r.runResume(t)
	testdata.Same(t, r.store.Matching("coverage"), []string{"coverage AAPL -..2024-06-01", "coverage MSFT -..2024-06-01"})
	if len(r.store.Matching("symbols j")) != 1 {
		t.Error("the job's symbols were not read")
	}

	r = newRig(t)
	r.store.jobs["j"] = &JobRow{JobID: "j", Status: StatusFailed}
	r.runResume(t)
	if len(r.store.Matching("coverage")) != 0 {
		t.Error("a job without the marker was verified")
	}
}

func (r *rig) runResume(t *testing.T) {
	t.Helper()
	if _, err := r.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.Wait()
}

func TestResumeSkipsCanceledAndMissingJobs(t *testing.T) {
	r := newRig(t)
	r.store.jobs = map[string]*JobRow{"gone": nil, "j": {JobID: "j", Status: StatusCanceled}}
	r.runResume(t)
	if got := r.store.Matching("update"); len(got) != 0 {
		t.Errorf("updates = %v", got)
	}
	r.logged(t, slog.LevelInfo, "skipping resume of canceled job j")

	r.peers.Fail("resumable", errors.New("db down"))
	if _, err := r.Resume(context.Background()); err == nil {
		t.Error("a failed listing must be returned")
	}
}

// @AC-30 @feature-294
func TestResumeFailureIsLoggedCountedAndReturned(t *testing.T) {
	for name, fail := range map[string]error{"error": errors.New("db down"), "panic": nil} {
		r := newRig(t)
		reader := testdata.MeterReader(t)
		r.store.jobs["j"] = &JobRow{JobID: "j", Status: StatusFailed}
		r.peers.OnCall(func(call string) error {
			if call == "incomplete j" {
				if fail == nil {
					panic("db down")
				}
				return fail
			}
			return nil
		})
		if err := r.resumeJob("j"); err == nil || err.Error() != "db down" {
			t.Errorf("%s: resumeJob = %v", name, err)
		}
		r.logged(t, slog.LevelError, "_resume_job failed job=j")
		if n := testdata.CounterValue(t, reader, "ingest.backfill.jobs", "outcome", "failed"); n != 1 {
			t.Errorf("%s: counted %d", name, n)
		}
	}
}

// A panic takes the path an error takes at each level, and releases what it held.
func TestPanicsTakeTheErrorPath(t *testing.T) {
	for name, at := range map[string]string{"job": "chunks", "chunk": "done c1", "coverage": "coverage"} {
		r := newRig(t)
		r.limits.jobs = 1
		r.peers.Coverage = func(int, *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
			return gaps(window(date(2024, 3, 1), date(2024, 3, 4))), nil
		}
		r.peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, at) {
				panic("aargh")
			}
			return nil
		})
		r.runJob(t, gapsOnly(request("AAPL")))
		if got := r.store.Matching("update j status=FAILED"); len(got) != 1 || !strings.Contains(got[0], "error=aargh") {
			t.Errorf("%s: updates %v", name, r.store.Matching("update"))
		}
		if r.slots.inUse != 0 {
			t.Errorf("%s: the slot is still held", name)
		}
	}
}

// @AC-21: a stopped process leaves its jobs RUNNING for the next boot to reconcile.
func TestShutdownWritesNothingMore(t *testing.T) {
	for _, during := range []string{"update j status=RUNNING", "event ingest.backfill.running", "chunks j", "running c1", "bars", "done c1", "coverage", "update j status=PARTIAL", "event ingest.backfill.completed"} {
		r := newRig(t)
		r.peers.Coverage = func(int, *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
			return gaps(window(date(2024, 3, 1), date(2024, 3, 4)), window(date(2024, 3, 6), date(2024, 3, 7))), nil
		}
		r.peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, during) {
				r.stop()
				return context.Canceled
			}
			return nil
		})
		r.runJob(t, gapsOnly(request("AAPL")))
		all := r.store.All()
		if !strings.HasPrefix(all[len(all)-1], during) {
			t.Errorf("stopped during %q, then: %v", during, all)
		}
		for _, rec := range r.logs.Records() {
			if rec.Level > slog.LevelWarn || strings.Contains(rec.Message, "failed") {
				t.Errorf("stopped during %q, logged %q", during, rec.Message)
			}
		}
	}
	t.Run("in the retry wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t)
			r.peers.Fail("bars", unavailable)
			r.start(t, "j", request("AAPL"))
			time.Sleep(time.Second)
			r.stop()
			r.Wait()
			if all := r.store.All(); !strings.HasPrefix(all[len(all)-1], "bars") || len(r.store.Matching("bars")) != 1 {
				t.Errorf("calls = %v", all)
			}
		})
	})
	t.Run("while queued", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t)
			r.limits.jobs = 0
			r.start(t, "j", request("AAPL"))
			synctest.Wait()
			r.stop()
			r.Wait()
			if all := r.store.All(); len(all) != 1 {
				t.Errorf("calls = %v", all)
			}
		})
	})
}

// @AC-22
func TestARequestEndingDuringTheAnnouncementStartsNothing(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.peers.OnCall(func(string) error { cancel(); return ctx.Err() })
	if err := r.Start(ctx, NewJob{JobID: "j"}, request("AAPL")); !errors.Is(err, lifecycle.ErrStopped) {
		t.Errorf("Start = %v", err)
	}
	r.Wait()
	if len(r.store.All()) != 1 {
		t.Errorf("calls = %v", r.store.All())
	}
}

func TestAnAcceptedJobOutlivesItsRequest(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.peers.OnCall(func(call string) error {
		if strings.HasPrefix(call, "update j status=RUNNING") {
			cancel()
		}
		return nil
	})
	if err := r.Start(ctx, NewJob{JobID: "j"}, request("AAPL")); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if len(r.store.Matching("update j status=COMPLETED")) != 1 {
		t.Errorf("updates = %v", r.store.Matching("update"))
	}
}

func TestLedgerAndNotifyFailuresDoNotFailAJob(t *testing.T) {
	r := newRig(t)
	r.limits.attempts = 0
	r.peers.OnCall(func(call string) error {
		if strings.HasPrefix(call, "event") || strings.HasPrefix(call, "alert") || strings.HasPrefix(call, "bars") {
			return unavailable
		}
		return nil
	})
	r.runJob(t, request("AAPL"))
	if len(r.store.Matching("update j status=FAILED")) != 1 || len(r.peers.Alerts()) != 1 {
		t.Errorf("calls = %v", r.store.All())
	}
	r.logged(t, slog.LevelWarn, "failed to emit ingest.backfill.queued for job j: "+unavailable.Error())
	r.logged(t, slog.LevelWarn, "failed to emit alert for job j: "+unavailable.Error())
}

// A chunk that never wrote a bar fails as a whole, also when an earlier attempt named fewer symbols.
func TestAChunkWithoutBarsFailsAllItsSymbols(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.limits.attempts = 1
		r.peers.Bars = func(n int, _ *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
			switch n {
			case 0:
				return &marketdatav1.BackfillBarsResponse{FailedSymbols: []string{"MSFT"}}, nil
			case 1:
				return nil, unavailable
			}
			return &marketdatav1.BackfillBarsResponse{BarsWritten: 3}, nil
		}
		r.runJob(t, request("AAPL", "MSFT"))
		if len(r.store.Matching("failed c1")) != 1 || !strings.Contains(r.store.Matching("update j bars=0")[0], `"AAPL": {`) {
			t.Errorf("calls = %v", r.store.All())
		}
		testdata.Same(t, r.store.Matching("update j status=PARTIAL"), []string{"update j status=PARTIAL bars=3 chunks=1 failed=[AAPL MSFT] completed=now"})
	})
}

func TestACanceledJobIsNotVerifiedEvenWithNothingToCheck(t *testing.T) {
	r := newRig(t)
	r.peers.Coverage = func(int, *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
		return gaps(window(date(2024, 3, 1), date(2024, 3, 4))), nil
	}
	r.peers.Bars = func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		r.canceled.add("j")
		return &marketdatav1.BackfillBarsResponse{SymbolResults: []*commonv1.BackfillSymbolResult{result("AAPL", outcomeSkipped, "429")}}, nil
	}
	r.runJob(t, gapsOnly(request("AAPL")))
	if all := r.store.All(); !strings.HasPrefix(all[len(all)-1], "update j bars=0 chunks=1") {
		t.Errorf("last call = %s", all[len(all)-1])
	}
}
