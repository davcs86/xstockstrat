package service

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	"github.com/xstockstrat/marketdata/internal/source"
	"github.com/xstockstrat/marketdata/internal/testdata"
)

const warmTTL24h = 24 * time.Hour

func ttlSvc(ttlMs int64, warm map[string]time.Time) (*MarketDataService, *fakeCfg) {
	cfg := &fakeCfg{ints: map[string]int64{warmTTLKey: ttlMs}}
	return &MarketDataService{budgetCfg: cfg, warmSymbols: warm}, cfg
}

// @AC-1: a symbol no request has marked within the TTL leaves the warm set and every warm consumer skips it.
func TestPruneWarm_AC1_StaleSymbolLeavesWarmSet(t *testing.T) {
	now := time.Now()
	svc, _ := ttlSvc(warmTTL24h.Milliseconds(), warmSetAt(now.Add(-25*time.Hour), "AAPL"))
	svc.warmSymbols["MSFT"] = now
	if !slices.Contains(svc.warmSnapshot(), "AAPL") {
		t.Fatal("precondition: AAPL must be in the warm set before the prune")
	}

	got, pruned := svc.pruneAndSnapshotWarm(now)

	if pruned != 1 || isWarm(svc, "AAPL") || slices.Contains(got, "AAPL") || !slices.Equal(got, []string{"MSFT"}) {
		t.Fatalf("prune = %v pruned %d, want [MSFT] and 1", got, pruned)
	}
}

// @AC-1: the warm poller and the bar ingester both stop working on the pruned symbol.
func TestPruneWarm_AC1_PollerAndBarIngesterSkipPrunedSymbol(t *testing.T) {
	now := time.Now()
	quoteSrc := &fakeMultiSource{quotes: warmQuotes(now, "AAPL", "MSFT")}
	reg := source.NewRegistry()
	reg.Register("alpaca", quoteSrc)
	store := &fakeQuoteStore{}
	svc := &MarketDataService{
		registry: reg, quoteStore: store, cfg: f347IntervalWatcher("stream.warm_interval_ms"),
		budgetCfg:   &fakeCfg{ints: map[string]int64{warmTTLKey: warmTTL24h.Milliseconds()}},
		warmSymbols: warmSetAt(now.Add(-25*time.Hour), "AAPL"),
	}
	svc.warmSymbols["MSFT"] = now
	if !slices.Contains(svc.warmSnapshot(), "AAPL") {
		t.Fatal("precondition: AAPL must be in the warm set before the prune")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.StartWarmQuotePoller(ctx)
	}()
	began := time.Now()
	for time.Since(began) < 5*time.Second {
		store.mu.Lock()
		n := len(store.inserts)
		store.mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done

	quoteSrc.mu.Lock()
	for _, req := range quoteSrc.requested {
		if slices.Contains(req, "AAPL") {
			t.Fatalf("poller requested the pruned symbol: %v", req)
		}
	}
	if len(quoteSrc.requested) == 0 || !slices.Contains(quoteSrc.requested[0], "MSFT") {
		t.Fatalf("poller never requested the fresh symbol: %v", quoteSrc.requested)
	}
	quoteSrc.mu.Unlock()

	bars, _, _ := newBarHoldService(bhDMs)
	barSrc := newRecordingBarsSource("MSFT")
	barReg := source.NewRegistry()
	barReg.Register("alpaca", barSrc)
	bars.registry = barReg
	bars.cfg = f347IntervalWatcher("stream.bar_ingest_interval_ms")
	bars.budgetCfg = &fakeCfg{ints: map[string]int64{warmTTLKey: warmTTL24h.Milliseconds(), barIngestBackoffKey: bhDMs}}
	bars.warmSymbols = warmSetAt(now.Add(-25*time.Hour), "AAPL")
	bars.warmSymbols["MSFT"] = now
	barSrc.beginCycle(0)

	bars.ingestRecentBars(context.Background(), context.Background())

	requireRequested(t, barSrc, "MSFT", 0, 0, true)
	requireRequested(t, barSrc, "AAPL", 0, 0, false)
}

// @AC-2 / @AC-6: a read keeps a symbol warm through either writer; an entry exactly TTL old stays.
func TestPruneWarm_AC2_AC6_ReadKeepsSymbolWarm(t *testing.T) {
	now := time.Now()
	svc, _ := ttlSvc(warmTTL24h.Milliseconds(), warmSetAt(now.Add(-30*time.Hour), "MSFT", "NVDA"))

	svc.markWarm("MSFT")
	svc.markWarmIfServable("NVDA")
	got, pruned := svc.pruneAndSnapshotWarm(time.Now())

	slices.Sort(got)
	if pruned != 0 || !slices.Equal(got, []string{"MSFT", "NVDA"}) {
		t.Fatalf("prune = %v pruned %d, want both kept and 0", got, pruned)
	}

	edge := now
	svc.warmSymbols = map[string]time.Time{"EXACT": edge.Add(-warmTTL24h), "OVER": edge.Add(-warmTTL24h - time.Millisecond)}
	got, pruned = svc.pruneAndSnapshotWarm(edge)
	if pruned != 1 || !slices.Equal(got, []string{"EXACT"}) {
		t.Fatalf("boundary prune = %v pruned %d, want only EXACT kept (strictly greater than TTL prunes)", got, pruned)
	}
}

// @AC-4: a TTL <= 0 disables pruning; an absent config uses the 24 h default and prunes a never-stamped entry.
func TestPruneWarm_AC4_DisabledAndDefault(t *testing.T) {
	now := time.Now()
	for _, ttl := range []int64{0, -5} {
		svc, _ := ttlSvc(ttl, warmSetAt(now.Add(-30*24*time.Hour), "AAPL"))
		got, pruned := svc.pruneAndSnapshotWarm(now)
		if pruned != 0 || !slices.Equal(got, []string{"AAPL"}) {
			t.Fatalf("ttl %d: prune = %v pruned %d, want AAPL kept", ttl, got, pruned)
		}
	}
}

// Guard (D-4): with no config reader the 24 h default applies, so a never-stamped entry is pruned.
func TestPruneZeroTimeEntryUnderNilCfg(t *testing.T) {
	svc := &MarketDataService{warmSymbols: map[string]time.Time{"ZERO": {}}}
	if got, pruned := svc.pruneAndSnapshotWarm(time.Now()); pruned != 1 || len(got) != 0 {
		t.Fatalf("prune = %v pruned %d, want the zero-time entry pruned", got, pruned)
	}
}

// @AC-5: the TTL is read live on each pass; a changed value applies without a restart.
func TestPruneWarm_AC5_TTLChangeAppliesLive(t *testing.T) {
	now := time.Now()
	svc, cfg := ttlSvc(0, warmSetAt(now.Add(-2*time.Hour), "AAPL"))

	if got, pruned := svc.pruneAndSnapshotWarm(now); pruned != 0 || !slices.Equal(got, []string{"AAPL"}) {
		t.Fatalf("ttl 0: prune = %v pruned %d, want AAPL kept", got, pruned)
	}
	cfg.ints[warmTTLKey] = 3600000
	if got, pruned := svc.pruneAndSnapshotWarm(now); pruned != 1 || len(got) != 0 {
		t.Fatalf("ttl 1h: prune = %v pruned %d, want AAPL pruned on the next pass", got, pruned)
	}
}

// @AC-9 (marketdata half): a pruned symbol is re-warmed by its next read and survives the next pass.
func TestPruneWarm_AC9_RewarmedSymbolReturns(t *testing.T) {
	now := time.Now()
	svc, _ := ttlSvc(1000, warmSetAt(now.Add(-time.Minute), "AAPL"))

	if _, pruned := svc.pruneAndSnapshotWarm(now); pruned != 1 || isWarm(svc, "AAPL") {
		t.Fatalf("precondition: AAPL must be pruned (pruned %d)", pruned)
	}
	svc.markWarm("AAPL")
	got, pruned := svc.pruneAndSnapshotWarm(time.Now())

	if pruned != 0 || !slices.Equal(got, []string{"AAPL"}) {
		t.Fatalf("after re-warm prune = %v pruned %d, want AAPL back in the snapshot", got, pruned)
	}
}

// @AC-7: classification refresh keeps a pruned symbol through RPC demand and drops one with none.
func TestPruneWarm_AC7_ClassificationKeepsDemandedSymbol(t *testing.T) {
	now := time.Now()
	svc, _ := ttlSvc(warmTTL24h.Milliseconds(), warmSetAt(now.Add(-25*time.Hour), "AAPL", "IDLE"))
	if got := svc.warmSnapshot(); !slices.Contains(got, "AAPL") || !slices.Contains(got, "IDLE") {
		t.Fatalf("precondition: both symbols must be warm before the prune, got %v", got)
	}
	svc.markClassDemand("AAPL")

	got := svc.classificationUniverse(context.Background())

	if !slices.Contains(got, "AAPL") || slices.Contains(got, "IDLE") {
		t.Fatalf("universe = %v, want AAPL (RPC demand) and not IDLE", got)
	}
}

// @AC-10 (291 @AC-6 amendment + @AC-12 composition): a held symbol idle past the TTL leaves the warm set and
// is re-warmed by GetBars' writer; pruning never touches the hold, and a hold survives a list holding only it.
func TestPruneWarm_AC10_HeldSymbolPrunedAndRewarmed(t *testing.T) {
	now := time.Now()
	svc, cfg, _ := newBarHoldService(3600000)
	cfg.ints[warmTTLKey] = warmTTL24h.Milliseconds()
	src := newRecordingBarsSource(bhLive...)
	svc.warmSymbols = warmSetAt(now.Add(-25*time.Hour), bhSymbols...)

	runCycles(svc, src, bhSymbols, 0, 14, nil)
	if !isHeld(svc, "DEAD") {
		t.Fatal("precondition: DEAD must be held by the no-bars back-off")
	}
	svc.warmSymbols = warmSetAt(now.Add(-25*time.Hour), bhSymbols...)
	if !slices.Contains(svc.warmSnapshot(), "DEAD") {
		t.Fatal("precondition: DEAD must be warm before the prune")
	}

	if _, pruned := svc.pruneAndSnapshotWarm(time.Now()); pruned != len(bhSymbols) || isWarm(svc, "DEAD") {
		t.Fatalf("prune removed %d, want all %d and DEAD gone", pruned, len(bhSymbols))
	}
	if !isHeld(svc, "DEAD") {
		t.Fatal("prune must never touch the hold")
	}
	svc.markWarmIfServable("DEAD")
	if !isWarm(svc, "DEAD") {
		t.Fatal("DEAD must be re-warmed by the GetBars writer")
	}

	rec := installWarmLogRecorder(t)
	runCycles(svc, src, []string{"DEAD"}, 14, 1, nil)
	if !isHeld(svc, "DEAD") {
		t.Fatal("291 @AC-12: a list holding only DEAD must keep its hold")
	}
	if n := f347CountLogs(rec, bhHoldingMsg, "", ""); n != 0 {
		t.Fatalf("a new holding WARN was recorded (%d) for an already-held symbol", n)
	}
}

// D-9: each caller logs one "warm set pruned" record only when it pruned something.
func TestPruneWarm_LogsOnlyWhenPruned(t *testing.T) {
	now := time.Now()
	rec := installWarmLogRecorder(t)
	reg := source.NewRegistry()
	reg.Register("alpaca", newRecordingBarsSource())
	svc, _ := ttlSvc(warmTTL24h.Milliseconds(), warmSetAt(now.Add(-25*time.Hour), "AAPL"))
	svc.registry = reg
	svc.cfg = f347IntervalWatcher("stream.bar_ingest_interval_ms")
	svc.barsStore = &holdRecordingBarsStore{}

	svc.ingestRecentBars(context.Background(), context.Background())
	if n := f347CountLogs(rec, "warm set pruned", "caller", "bar_ingester"); n != 1 {
		t.Fatalf("bar_ingester prune records = %d, want 1", n)
	}
	svc.warmSymbols = warmSetAt(now.Add(-25*time.Hour), "IDLE")
	svc.classificationUniverse(context.Background())
	if n := f347CountLogs(rec, "warm set pruned", "caller", "classification"); n != 1 {
		t.Fatalf("classification prune records = %d, want 1", n)
	}
	svc.warmSymbols = warmSetAt(time.Now(), "FRESH")
	svc.classificationUniverse(context.Background())
	svc.ingestRecentBars(context.Background(), context.Background())
	if n := f347CountLogs(rec, "warm set pruned", "", ""); n != 2 {
		t.Fatalf("prune records after no-op passes = %d, want still 2", n)
	}
}

func TestMarkWarmReturnsWhetherInserted(t *testing.T) {
	svc, _ := ttlSvc(warmTTL24h.Milliseconds(), map[string]time.Time{})
	if !svc.markWarm("AAPL") || svc.markWarm("AAPL") || svc.markWarm("") {
		t.Fatal("markWarm must return true on first insert, false on re-mark and on an empty symbol")
	}
	if _, inserted := svc.markWarmIfServable("MSFT", "MSFT"); !inserted {
		t.Fatal("markWarmIfServable must report a newly inserted symbol")
	}
	if _, inserted := svc.markWarmIfServable("MSFT"); inserted {
		t.Fatal("markWarmIfServable must report false when every symbol was already warm")
	}
}

func TestResolveWarmTTL(t *testing.T) {
	cases := []struct {
		name string
		cfg  intGetter
		want time.Duration
	}{
		{"absent key uses the default", &fakeCfg{}, warmTTL24h},
		{"nil reader uses the default", nil, warmTTL24h},
		{"zero disables", &fakeCfg{ints: map[string]int64{warmTTLKey: 0}}, 0},
		{"negative disables", &fakeCfg{ints: map[string]int64{warmTTLKey: -5}}, 0},
		{"seeded value", &fakeCfg{ints: map[string]int64{warmTTLKey: 86400000}}, warmTTL24h},
		{"upper bound", &fakeCfg{ints: map[string]int64{warmTTLKey: 604800000}}, 168 * time.Hour},
	}
	for _, c := range cases {
		if got := resolveWarmTTL(c.cfg); got != c.want {
			t.Errorf("%s: resolveWarmTTL = %v, want %v", c.name, got, c.want)
		}
	}
}

// Seed/reader agreement: the seeded value and the code default resolve identically (Step 7 pins the seed itself).
func TestResolveWarmTTL_SeededValue(t *testing.T) {
	if defaultWarmTTLMs != 86400000 {
		t.Fatalf("defaultWarmTTLMs = %d, want 86400000", defaultWarmTTLMs)
	}
	seeded := resolveWarmTTL(&fakeCfg{ints: map[string]int64{warmTTLKey: 86400000}})
	if seeded != resolveWarmTTL(nil) {
		t.Fatalf("seeded %v != default %v", seeded, resolveWarmTTL(nil))
	}
}

// @AC-3: a pruned symbol's next single-quote read re-warms it and is served live; the cache (nil repo) is never touched.
func TestGetLatestQuote_AC3_PrunedSymbolReadsColdAndRewarms(t *testing.T) {
	now := time.Now()
	src := &perSymbolQuoteSource{fakeMultiSource: &fakeMultiSource{}, single: warmQuotes(now, "AAPL")}
	reg := source.NewRegistry()
	reg.Register("alpaca", src)
	svc, _ := ttlSvc(warmTTL24h.Milliseconds(), warmSetAt(now.Add(-25*time.Hour), "AAPL"))
	svc.registry = reg
	if !isWarm(svc, "AAPL") {
		t.Fatal("precondition: AAPL must be warm before the prune")
	}
	if _, pruned := svc.pruneAndSnapshotWarm(now); pruned != 1 || isWarm(svc, "AAPL") {
		t.Fatalf("precondition: AAPL must be pruned (pruned %d)", pruned)
	}

	q, err := svc.GetLatestQuote(context.Background(), "AAPL")

	if err != nil || q.GetSymbol() != "AAPL" {
		t.Fatalf("GetLatestQuote = %v, %v; want the live AAPL quote", q, err)
	}
	if src.calls.Load() != 1 {
		t.Fatalf("live fetches = %d, want 1 (a re-warmed symbol is read cold)", src.calls.Load())
	}
	if got, pruned := svc.pruneAndSnapshotWarm(time.Now()); pruned != 0 || !slices.Equal(got, []string{"AAPL"}) {
		t.Fatalf("after the read prune = %v pruned %d, want AAPL back in the warm set", got, pruned)
	}
}

// @AC-11 (marketdata half of 282 @AC-17): a held offline symbol pruned past the TTL is re-warmed by the next
// GetLatestQuotes read and served a fresh quote, not the stale cached one; a second read in the window is a cache hit.
func TestGetLatestQuotes_AC11_RewarmedSymbolServedFresh(t *testing.T) {
	now := time.Now()
	svc, fake := newAssetQuoteSvc()
	mustRefresh(t, svc)
	svc.budgetCfg = &fakeCfg{ints: map[string]int64{warmTTLKey: warmTTL24h.Milliseconds()}}
	svc.quoteStore = &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{
		testdata.Forl: {Symbol: testdata.Forl, AskPrice: 1.0, BidPrice: 0.9, Time: timestamppb.New(now.Add(-2 * time.Hour))},
	}}
	svc.warmSymbols = warmSetAt(now.Add(-25*time.Hour), testdata.Forl)
	if !isWarm(svc, testdata.Forl) {
		t.Fatal("precondition: FORL must be warm before the prune")
	}
	if _, pruned := svc.pruneAndSnapshotWarm(now); pruned != 1 || isWarm(svc, testdata.Forl) {
		t.Fatalf("precondition: FORL must be pruned (pruned %d)", pruned)
	}

	out, err := svc.GetLatestQuotes(context.Background(), []string{testdata.Forl})

	if err != nil || len(out) != 1 {
		t.Fatalf("GetLatestQuotes = %v, %v; want one FORL quote", out, err)
	}
	if out[0].AskPrice != 2.2 {
		t.Fatalf("served ask = %v, want the fresh 2.2 and not the stale cached 1.0", out[0].AskPrice)
	}
	if !isWarm(svc, testdata.Forl) || len(fake.requested) != 1 || !slices.Equal(fake.requested[0], []string{testdata.Forl}) {
		t.Fatalf("warm = %v, requested = %v; want FORL re-warmed after one cold fetch", isWarm(svc, testdata.Forl), fake.requested)
	}

	if _, err := svc.GetLatestQuotes(context.Background(), []string{testdata.Forl}); err != nil || len(fake.requested) != 1 {
		t.Fatalf("second read: err %v, cold fetches %d; want a cache hit with no new fetch", err, len(fake.requested))
	}
}

// The single-quote cache read is skipped for a newly warmed symbol, and the ungated markWarm(symbol) stays.
func TestGetLatestQuote_CacheReadGuardedByNewlyWarm(t *testing.T) {
	src, err := os.ReadFile("marketdata_service.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := funcBody(t, string(src), "func (s *MarketDataService) GetLatestQuote(")
	guard := strings.Index(body, "if !newlyWarm {")
	read := strings.Index(body, "s.repo.GetLatestQuote(")
	if !strings.Contains(body, "newlyWarm := s.markWarm(symbol)") || guard < 0 || read < guard {
		t.Fatal("GetLatestQuote must read the cache only inside `if !newlyWarm` after `newlyWarm := s.markWarm(symbol)`")
	}
}
