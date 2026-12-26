package backfill

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func TestPlanChunksMatchesPython(t *testing.T) {
	var v struct {
		Cases []struct {
			Symbols    []string
			Start, End testdata.Micros
			WindowDays int `json:"window_days"`
			MaxBars    int `json:"max_bars"`
			Chunks     []struct {
				Symbols    []string
				Start, End testdata.Micros
			}
			Estimate int64
			Weekdays int
		}
	}
	testdata.Vectors(t, "planner", &v)
	for i, c := range v.Cases {
		got := PlanChunks(c.Symbols, *c.Start.Time, *c.End.Time, c.WindowDays, c.MaxBars)
		if len(got) != len(c.Chunks) {
			t.Errorf("case %d: %d chunks, want %d", i, len(got), len(c.Chunks))
			continue
		}
		for j, want := range c.Chunks {
			if g := got[j]; !reflect.DeepEqual(g.Symbols, want.Symbols) || !g.Start.Equal(*want.Start.Time) || !g.End.Equal(*want.End.Time) {
				t.Errorf("case %d chunk %d = %v, want %v", i, j, g, want)
			}
		}
		if e := EstimateBars(got); e != c.Estimate {
			t.Errorf("case %d: estimate %d, want %d", i, e, c.Estimate)
		}
		if n := weekdays(*c.Start.Time, *c.End.Time); n != c.Weekdays {
			t.Errorf("case %d: %d weekdays, want %d", i, n, c.Weekdays)
		}
	}
}

// @AC-9 states its values literally.
func TestPlanChunksAcceptanceExample(t *testing.T) {
	date := func(m, d int) time.Time { return time.Date(2024, time.Month(m), d, 0, 0, 0, 0, time.UTC) }
	all := []string{"AAPL", "MSFT", "NVDA"}
	var want []Chunk
	for _, w := range [][2]time.Time{{date(1, 1), date(3, 31)}, {date(3, 31), date(6, 29)}} {
		for _, s := range all {
			want = append(want, Chunk{Symbols: []string{s}, Start: w[0], End: w[1]})
		}
	}
	want = append(want, Chunk{Symbols: all, Start: date(6, 29), End: date(7, 1)})
	got := PlanChunks(all, date(1, 1), date(7, 1), 90, 100)
	if !reflect.DeepEqual(got, want) || EstimateBars(got) != 393 {
		t.Errorf("chunks = %v, estimate %d", got, EstimateBars(got))
	}
}

func TestPlanChunksClampsAHugeWindow(t *testing.T) {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := PlanChunks([]string{"A"}, start, start.AddDate(0, 0, 5), 1<<62, 10); len(got) != 1 {
		t.Errorf("chunks = %v, want one", got)
	}
}

func TestMergeResultsMatchesPython(t *testing.T) {
	var v struct {
		Cases []struct {
			Stored *string
			testdata.Outcome[json.RawMessage]
		}
	}
	testdata.Vectors(t, "symbolresults", &v)
	for _, c := range v.Cases {
		job, err := JobProto(&JobRow{SymbolResults: c.Stored})
		if (err != nil) != (c.Raise != "") {
			t.Errorf("%v: error %v, want raise %q", c.Stored, err, c.Raise)
		}
		if err != nil || c.Raise != "" {
			continue
		}
		if diff := testdata.SameProto(t, &ingestv1.BackfillJob{SymbolResults: job.SymbolResults}, wrap(t, c.OK)); diff != "" {
			t.Errorf("%s", diff)
		}
	}
}

// wrap puts recorded symbol results into an otherwise empty job.
func wrap(t *testing.T, results json.RawMessage) json.RawMessage {
	t.Helper()
	raw, err := protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}.Marshal(&ingestv1.BackfillJob{})
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["symbol_results"] = results
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRecordAttemptReplacesTheSentSymbols(t *testing.T) {
	e := newSymbolEntries()
	e.set("KEEP", outcomeEmpty, "k")
	e.recordError([]string{"A", "B"}, context.DeadlineExceeded)
	e.recordResponse([]string{"A", "B"}, &fakeAttempt{
		results: []*commonv1.BackfillSymbolResult{{Symbol: "A", Outcome: outcomeSkipped, Reason: "delisted"}},
		failed:  []string{"A", "B"},
	})
	want := []string{"KEEP", "A", "B"}
	if !reflect.DeepEqual(e.Keys(), want) {
		t.Errorf("keys = %v, want %v", e.Keys(), want)
	}
	results, err := decodeResults("")
	if err != nil {
		t.Fatal(err)
	}
	results.Set("c1", e.Object)
	merged, err := mergeResults(results)
	if err != nil {
		t.Fatal(err)
	}
	if merged[0].GetOutcome() != outcomeSkipped || merged[1].GetOutcome() != outcomeFailed || merged[1].GetReason() != "" {
		t.Errorf("merged = %v", merged)
	}
}

type fakeAttempt struct {
	results []*commonv1.BackfillSymbolResult
	failed  []string
}

func (f *fakeAttempt) GetSymbolResults() []*commonv1.BackfillSymbolResult { return f.results }
func (f *fakeAttempt) GetFailedSymbols() []string                         { return f.failed }

func TestSelfServeDenialMatchesPython(t *testing.T) {
	var v struct {
		Denial []struct {
			Request  json.RawMessage
			Metadata [][2]string
			MaxDays  int `json:"max_days"`
			Detail   *string
		}
	}
	testdata.Vectors(t, "requests", &v)
	for _, c := range v.Denial {
		req := &ingestv1.TriggerBackfillRequest{}
		if err := protojson.Unmarshal(c.Request, req); err != nil {
			t.Fatal(err)
		}
		user := ""
		for _, kv := range c.Metadata {
			user = kv[1] // the last value wins, as in dict(metadata)
		}
		want := ""
		if c.Detail != nil {
			want = *c.Detail
		}
		if got, err := SelfServeDenial(req, user, c.MaxDays); got != want || err != nil {
			t.Errorf("%s %v: %q, %v; want %q", c.Request, c.Metadata, got, err, want)
		}
	}
}

// The UI and the agent read the same fixture file.
func TestSelfServeDenialMatchesTheSharedContract(t *testing.T) {
	raw, err := os.ReadFile("../../tests/fixtures/self_serve_denial.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Prefix string
		Tokens []string
		Suffix string `json:"range_too_long_suffix"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	const daySeconds, start = 86400, 1704067200
	ok := func() *ingestv1.TriggerBackfillRequest {
		return &ingestv1.TriggerBackfillRequest{
			Symbols:  []string{"AAPL"},
			FillMode: ingestv1.FillMode_FILL_MODE_GAPS_ONLY,
			Range:    &commonv1.TimeRange{Start: timestamppb.New(time.Unix(start, 0)), End: timestamppb.New(time.Unix(start+10*daySeconds, 0))},
		}
	}
	// Each step breaks one condition and keeps the later ones broken too: the first token must win.
	steps := map[string]func(*ingestv1.TriggerBackfillRequest){
		"multi_symbol": func(r *ingestv1.TriggerBackfillRequest) { r.Symbols = nil },
		"data_kind": func(r *ingestv1.TriggerBackfillRequest) {
			r.DataKind = ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS
		},
		"fill_mode":   func(r *ingestv1.TriggerBackfillRequest) { r.FillMode = ingestv1.FillMode_FILL_MODE_FULL },
		"overwrite":   func(r *ingestv1.TriggerBackfillRequest) { r.Overwrite = true },
		"range_unset": func(r *ingestv1.TriggerBackfillRequest) { r.Range = nil },
		"range_too_long": func(r *ingestv1.TriggerBackfillRequest) {
			r.Range.End = timestamppb.New(time.Unix(start+999*daySeconds, 0))
		},
		"callback_url": func(r *ingestv1.TriggerBackfillRequest) { r.CallbackUrl = "https://h" },
		"no_user":      func(*ingestv1.TriggerBackfillRequest) {},
	}
	if len(contract.Tokens) != len(steps) {
		t.Fatalf("contract tokens = %v", contract.Tokens)
	}
	for i, token := range contract.Tokens {
		req := ok()
		for _, later := range contract.Tokens[i:] {
			if req.Range != nil {
				steps[later](req)
			}
		}
		want := contract.Prefix + token
		if token == "range_too_long" {
			want += strings.ReplaceAll(contract.Suffix, "{max_days}", "30")
		}
		if got, err := SelfServeDenial(req, "", 30); got != want || err != nil {
			t.Errorf("%q, %v; want %q", got, err, want)
		}
	}
	if got, err := SelfServeDenial(ok(), "u1", 30); got != "" || err != nil {
		t.Errorf("a request inside the envelope was refused: %q, %v", got, err)
	}
}

func TestTimeframesMatchPython(t *testing.T) {
	var v struct {
		Timeframes []struct {
			Timeframe    string
			Enum         int32 `json:"timeframe_enum"`
			Canonical    string
			RejectDetail *string `json:"reject_detail"`
			Row          string
			RowEnum      int32 `json:"row_enum"`
		}
	}
	testdata.Vectors(t, "requests", &v)
	for _, c := range v.Timeframes {
		//nolint:staticcheck // the deprecated string is the subject
		got := CanonicalTimeframe(&ingestv1.TriggerBackfillRequest{Timeframe: c.Timeframe, TimeframeEnum: commonv1.Timeframe(c.Enum)})
		if got != c.Canonical {
			t.Errorf("canonical(%q, %d) = %q, want %q", c.Timeframe, c.Enum, got, c.Canonical)
		}
		if (got == ServableTimeframe) != (c.RejectDetail == nil) || (c.RejectDetail != nil && UnservableTimeframeDetail(got) != *c.RejectDetail) {
			t.Errorf("reject detail for %q = %q, want %v", got, UnservableTimeframeDetail(got), c.RejectDetail)
		}
		if row := rowTimeframe(c.Timeframe); row != c.Row || int32(timeframeEnums[row]) != c.RowEnum {
			t.Errorf("row timeframe %q = %q (%d), want %q (%d)", c.Timeframe, row, timeframeEnums[row], c.Row, c.RowEnum)
		}
	}
}

func TestTimeMatchesPython(t *testing.T) {
	var v struct {
		TS []struct {
			Seconds string
			Nanos   int32
			testdata.Outcome[testdata.Micros]
		} `json:"ts_to_dt"`
	}
	testdata.Vectors(t, "requests", &v)
	for _, c := range v.TS {
		ts := &timestamppb.Timestamp{Nanos: c.Nanos}
		if err := json.Unmarshal([]byte(c.Seconds), &ts.Seconds); err != nil {
			t.Fatal(err)
		}
		got, err := Time(ts)
		if (err != nil) != (c.Raise != "") {
			t.Errorf("Time(%s.%d): error %v, want raise %q", c.Seconds, c.Nanos, err, c.Raise)
			continue
		}
		if (got == nil) != (c.OK.Time == nil) || (got != nil && !got.Equal(*c.OK.Time)) {
			t.Errorf("Time(%s.%d) = %v, want %v", c.Seconds, c.Nanos, got, c.OK.Time)
		}
	}
	if got, err := Time(nil); got != nil || err != nil {
		t.Errorf("Time(nil) = %v, %v", got, err)
	}
}

func TestJobProtoMatchesPython(t *testing.T) {
	var v struct {
		Jobs []struct {
			Row struct {
				JobID           string `json:"job_id"`
				Symbols         []string
				Timeframe       string
				RangeStart      testdata.Micros `json:"range_start"`
				RangeEnd        testdata.Micros `json:"range_end"`
				Status          Status
				BarsProcessed   int64    `json:"bars_processed"`
				BarsTotal       int64    `json:"bars_total"`
				FailedSymbols   []string `json:"failed_symbols"`
				Error           string
				StartedAt       testdata.Micros `json:"started_at"`
				CompletedAt     testdata.Micros `json:"completed_at"`
				ChunksTotal     int32           `json:"chunks_total"`
				ChunksCompleted int32           `json:"chunks_completed"`
				DataKind        string          `json:"data_kind"`
				SymbolResults   *string         `json:"symbol_results"`
			}
			testdata.Outcome[json.RawMessage]
		}
	}
	testdata.Vectors(t, "mapping", &v)
	for i, c := range v.Jobs {
		r := c.Row
		got, err := JobProto(&JobRow{
			JobID: r.JobID, Symbols: r.Symbols, Timeframe: r.Timeframe, RangeStart: r.RangeStart.Time, RangeEnd: r.RangeEnd.Time,
			Status: r.Status, BarsProcessed: r.BarsProcessed, BarsTotal: r.BarsTotal, FailedSymbols: r.FailedSymbols, Error: r.Error,
			StartedAt: r.StartedAt.Time, CompletedAt: r.CompletedAt.Time, ChunksTotal: r.ChunksTotal, ChunksCompleted: r.ChunksCompleted,
			DataKind: r.DataKind, SymbolResults: r.SymbolResults,
		})
		if err != nil {
			t.Errorf("job %d: %v", i, err)
			continue
		}
		if diff := testdata.SameProto(t, got, c.OK); diff != "" {
			t.Errorf("job %d:\n%s", i, diff)
		}
	}
}

func TestCancelSet(t *testing.T) {
	var c cancelSet
	if c.has("j") || c.take("j") {
		t.Error("an empty set holds nothing")
	}
	c.add("j")
	if !c.has("j") || !c.take("j") || c.has("j") {
		t.Error("take must report the job once and forget it")
	}
}

// limiterFixture queues one waiter at a time, so arrival order is certain.
type limiterFixture struct {
	*Limiter
	mu    sync.Mutex
	limit int
	order chan int
}

func newLimiterFixture(limit int) *limiterFixture {
	f := &limiterFixture{limit: limit, order: make(chan int, 16)}
	f.Limiter = NewLimiter(func() int { f.mu.Lock(); defer f.mu.Unlock(); return f.limit })
	return f
}

func (f *limiterFixture) setLimit(n int) { f.mu.Lock(); f.limit = n; f.mu.Unlock() }

func (f *limiterFixture) queued() int {
	f.Limiter.mu.Lock()
	defer f.Limiter.mu.Unlock()
	return f.waiters.Len()
}

func (f *limiterFixture) wait(t *testing.T, ctx context.Context, id int) {
	t.Helper()
	before := f.queued()
	go func() {
		if f.Acquire(ctx) == nil {
			f.order <- id
		}
	}()
	for f.queued() == before {
		time.Sleep(time.Millisecond)
	}
}

func (f *limiterFixture) next(t *testing.T) int {
	t.Helper()
	select {
	case id := <-f.order:
		return id
	case <-time.After(5 * time.Second):
		t.Fatal("no waiter was admitted")
		return 0
	}
}

func (f *limiterFixture) none(t *testing.T) {
	t.Helper()
	select {
	case id := <-f.order:
		t.Fatalf("waiter %d was admitted over the limit", id)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestLimiterAdmitsInOrderAndFollowsTheLimit(t *testing.T) {
	ctx := context.Background()
	f := newLimiterFixture(1)
	if err := f.Acquire(ctx); err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 4; id++ {
		f.wait(t, ctx, id)
	}
	f.Release()
	if id := f.next(t); id != 1 {
		t.Errorf("admitted %d first, want 1", id)
	}
	f.setLimit(3)
	f.none(t) // a raised limit admits waiters only on Wake
	f.Wake()
	if a, b := f.next(t), f.next(t); a+b != 5 {
		t.Errorf("admitted %d and %d after the raise, want 2 and 3", a, b)
	}
	f.setLimit(1)
	f.Release()
	f.Release()
	f.none(t) // three holders minus two is still the whole new limit
	f.Release()
	if id := f.next(t); id != 4 {
		t.Errorf("admitted %d, want 4", id)
	}
}

func TestLimiterForgetsACanceledWaiter(t *testing.T) {
	f := newLimiterFixture(1)
	if err := f.Acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.wait(t, ctx, 1)
	f.wait(t, context.Background(), 2)
	cancel()
	for f.queued() != 1 {
		time.Sleep(time.Millisecond)
	}
	f.Release()
	if id := f.next(t); id != 2 {
		t.Errorf("admitted %d, want 2", id)
	}
	if err := f.Acquire(ctx); err == nil {
		t.Error("Acquire with a done context must fail")
	}
}

// A slot granted to a waiter that is giving up at the same moment must not leak. On one processor the
// parked waiter runs only after both the cancellation and the grant.
func TestLimiterReturnsASlotGrantedDuringCancellation(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	f := newLimiterFixture(1)
	if err := f.Acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- f.Acquire(ctx) }()
	for f.queued() == 0 {
		runtime.Gosched()
	}
	cancel()
	f.Release()
	if err := <-done; err == nil {
		t.Fatal("the waiter was admitted; the race was not reproduced")
	}
	if f.inUse != 0 {
		t.Errorf("%d slots leaked", f.inUse)
	}
}

// A symbol of several chunks reads as its worst outcome.
func TestResultsMergeByPrecedence(t *testing.T) {
	stored := fmt.Sprintf(`{"c1": {"AAA": {"outcome": %[3]d, "reason": ""}, "BBB": {"outcome": %[2]d, "reason": "flagged"}},
		"c2": {"AAA": {"outcome": %[2]d, "reason": "flagged"}, "BBB": {"outcome": %[1]d, "reason": "boom"}},
		"c3": {"AAA": {"outcome": %[3]d, "reason": ""}, "BBB": {"outcome": %[3]d, "reason": ""}}}`, outcomeFailed, outcomeSkipped, outcomeEmpty)
	results, err := decodeResults(stored)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := mergeResults(results)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, r := range merged {
		got = append(got, fmt.Sprint(r.GetSymbol(), " ", int(r.GetOutcome()), " ", r.GetReason()))
	}
	testdata.Same(t, got, []string{fmt.Sprintf("AAA %d flagged", outcomeSkipped), fmt.Sprintf("BBB %d boom", outcomeFailed)})
}
