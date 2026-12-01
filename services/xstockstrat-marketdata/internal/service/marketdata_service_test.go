package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/marketdata/internal/config"
	"github.com/xstockstrat/marketdata/internal/finnhub"
	"github.com/xstockstrat/marketdata/internal/fmp"
	"github.com/xstockstrat/marketdata/internal/source"
	"github.com/xstockstrat/marketdata/internal/telemetry"
	"github.com/xstockstrat/marketdata/internal/testdata"
)

// f64p returns a pointer to v — source.Fundamentals' metric fields are *float64 so a
// present-but-genuinely-missing value is distinguishable from a real 0 (bug fix).
func f64p(v float64) *float64 { return &v }

func TestEstimateExpectedBars(t *testing.T) {
	// Mon 2024-01-01 .. Fri 2024-01-05 inclusive = 5 weekdays (no weekend).
	monStart := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	friEnd := time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC)
	// Mon 2024-01-01 .. Sun 2024-01-07 inclusive = 5 weekdays (Sat+Sun excluded).
	weekEnd := time.Date(2024, 1, 7, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		symbols   []string
		timeframe string
		start     time.Time
		end       time.Time
		want      int64
	}{
		{"1d single symbol 5 weekdays", []string{"AAPL"}, "1d", monStart, friEnd, 5},
		{"1d two symbols", []string{"AAPL", "TSLA"}, "1d", monStart, friEnd, 10},
		{"weekend excluded", []string{"AAPL"}, "1d", monStart, weekEnd, 5},
		{"1h factor 7", []string{"AAPL"}, "1h", monStart, friEnd, 35},
		{"15m factor 26", []string{"AAPL"}, "15m", monStart, friEnd, 130},
		// Removed sub-15m timeframes are unrecognized → default factor 1.
		{"5m removed defaults to 1", []string{"AAPL"}, "5m", monStart, friEnd, 5},
		{"1m removed defaults to 1", []string{"AAPL"}, "1m", monStart, friEnd, 5},
		{"1Day alias", []string{"AAPL"}, "1Day", monStart, friEnd, 5},
		{"unknown timeframe defaults to 1", []string{"AAPL"}, "monthly", monStart, friEnd, 5},
		{"no symbols", []string{}, "1d", monStart, friEnd, 0},
		{"end before start", []string{"AAPL"}, "1d", friEnd, monStart, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := estimateExpectedBars(tt.symbols, tt.timeframe, tt.start, tt.end)
			if got != tt.want {
				t.Errorf("estimateExpectedBars(%v, %q) = %d, want %d", tt.symbols, tt.timeframe, got, tt.want)
			}
		})
	}
}

// TestDefaultBarLookback verifies the implicit history window scales with timeframe and bar
// count (so a daily chart looks back ~months, not the old flat 24h that returned ~0 bars),
// and that unknown timeframes fall back to a day-sized interval.
func TestDefaultBarLookback(t *testing.T) {
	tests := []struct {
		name string
		tf   string
		bars int
		want time.Duration
	}{
		{"daily_100_bars", "1d", 100, 100 * 24 * time.Hour * 3},
		{"hourly_50_bars", "1h", 50, 50 * time.Hour * 3},
		{"fifteen_min_200_bars", "15m", 200, 200 * 15 * time.Minute * 3},
		{"unknown_tf_falls_back_to_day", "1Day", 100, 100 * 24 * time.Hour * 3},
		{"nonpositive_bars_defaults_to_100", "1d", 0, 100 * 24 * time.Hour * 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := defaultBarLookback(tt.tf, tt.bars)
			if got != tt.want {
				t.Errorf("defaultBarLookback(%q, %d) = %v, want %v", tt.tf, tt.bars, got, tt.want)
			}
			// Regression guard: a daily window must dwarf the old flat 24h default.
			if tt.tf == "1d" && got <= 24*time.Hour {
				t.Errorf("defaultBarLookback(%q, %d) = %v, want >> 24h", tt.tf, tt.bars, got)
			}
		})
	}
}

// rng builds a common.v1.TimeRange from two times (nil-safe via zero check).
func rng(start, end time.Time) *commonv1.TimeRange {
	return &commonv1.TimeRange{Start: timestamppb.New(start), End: timestamppb.New(end)}
}

// TestResolveDeletePlan exercises the FR-5 server-side guards for DeleteBackfilledData without a
// DB or config server: symbol required (unbounded reject), admin-only (0x04), the delete-window
// cap, and timeframe/range resolution.
func TestResolveDeletePlan(t *testing.T) {
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("empty symbol is rejected as InvalidArgument", func(t *testing.T) {
		_, _, _, err := resolveDeletePlan("", "4", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, nil, 0)
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("want InvalidArgument, got %v (err=%v)", connect.CodeOf(err), err)
		}
	})

	t.Run("missing admin bit is rejected as PermissionDenied", func(t *testing.T) {
		_, _, _, err := resolveDeletePlan("AAPL", "0", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, nil, 0)
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Fatalf("want PermissionDenied, got %v (err=%v)", connect.CodeOf(err), err)
		}
	})

	t.Run("empty access scope is rejected as PermissionDenied", func(t *testing.T) {
		_, _, _, err := resolveDeletePlan("AAPL", "", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, nil, 0)
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", connect.CodeOf(err))
		}
	})

	t.Run("admin whole-symbol (no range, all timeframes) is accepted", func(t *testing.T) {
		canonical, start, end, err := resolveDeletePlan("AAPL", "4", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, nil, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if canonical != "" || !start.IsZero() || !end.IsZero() {
			t.Fatalf("want empty plan, got canonical=%q start=%v end=%v", canonical, start, end)
		}
	})

	t.Run("timeframe is resolved to canonical string", func(t *testing.T) {
		canonical, _, _, err := resolveDeletePlan("AAPL", "4", commonv1.Timeframe_TIMEFRAME_1DAY, nil, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if canonical != "1d" {
			t.Fatalf("want canonical 1d, got %q", canonical)
		}
	})

	t.Run("range within max_delete_days is accepted", func(t *testing.T) {
		_, start, end, err := resolveDeletePlan("AAPL", "4", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, rng(day, day.AddDate(0, 0, 5)), 30)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if start.IsZero() || end.IsZero() {
			t.Fatalf("want parsed range, got start=%v end=%v", start, end)
		}
	})

	t.Run("range exceeding max_delete_days is rejected as InvalidArgument", func(t *testing.T) {
		_, _, _, err := resolveDeletePlan("AAPL", "4", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, rng(day, day.AddDate(0, 0, 30)), 7)
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("want InvalidArgument, got %v (err=%v)", connect.CodeOf(err), err)
		}
	})

	t.Run("max_delete_days=0 disables the window guard", func(t *testing.T) {
		_, _, _, err := resolveDeletePlan("AAPL", "4", commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, rng(day, day.AddDate(5, 0, 0)), 0)
		if err != nil {
			t.Fatalf("window guard should be off, got %v", err)
		}
	})
}

// ── Fundamentals (feature 059) ───────────────────────────────────────────────

type fakeFundRepo struct {
	rows          map[string]*source.Fundamentals
	fetchedAt     map[string]time.Time
	todayBySource map[string]int
	sinceBySource map[string]int
	countSources  []string
	upserts       int
}

func newFakeFundRepo() *fakeFundRepo {
	return &fakeFundRepo{
		rows:          map[string]*source.Fundamentals{},
		fetchedAt:     map[string]time.Time{},
		todayBySource: map[string]int{},
		sinceBySource: map[string]int{},
	}
}

func (r *fakeFundRepo) GetFundamentals(_ context.Context, symbol string) (*source.Fundamentals, time.Time, bool, error) {
	f, ok := r.rows[symbol]
	if !ok || f == nil {
		return nil, time.Time{}, false, nil
	}
	return f, r.fetchedAt[symbol], true, nil
}

// UpsertFundamentals mirrors the repo SQL (feature 255): a flagged row is stored at the epoch and a
// flagged same-source overwrite COALESCEs the enrichment columns; a done ctx fails like a real Exec.
func (r *fakeFundRepo) UpsertFundamentals(ctx context.Context, f *source.Fundamentals) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.upserts++
	stored := *f
	at := time.Now()
	if f.EnrichmentFailed {
		at = time.Unix(0, 0)
		if prior := r.rows[f.Symbol]; prior != nil && prior.Source == f.Source {
			stored.PBRatio = cmp.Or(f.PBRatio, prior.PBRatio)
			stored.DividendYield = cmp.Or(f.DividendYield, prior.DividendYield)
			stored.ROE = cmp.Or(f.ROE, prior.ROE)
			stored.DebtToEquity = cmp.Or(f.DebtToEquity, prior.DebtToEquity)
			stored.Beta = cmp.Or(f.Beta, prior.Beta)
		}
	}
	r.rows[f.Symbol] = &stored
	r.fetchedAt[f.Symbol] = at
	r.todayBySource[f.Source]++
	return nil
}

func (r *fakeFundRepo) CountFundamentalsFetchedToday(_ context.Context, src string) (int, error) {
	r.countSources = append(r.countSources, src)
	return r.todayBySource[src], nil
}

// CountFundamentalsFetchedSince is the rolling-window sibling (feature 129, Step 4).
// Tests set sinceBySource directly, mirroring how todayBySource is set directly today rather
// than derived from real timestamps — the dispatch logic under test (fundamentalsQuota)
// only cares which repo method gets called for which provider, not real time math.
func (r *fakeFundRepo) CountFundamentalsFetchedSince(_ context.Context, src string, _ time.Time) (int, error) {
	r.countSources = append(r.countSources, src)
	return r.sinceBySource[src], nil
}

type fakeFundSource struct {
	calls   int
	resp    *source.Fundamentals
	respErr error
}

func (s *fakeFundSource) GetFundamentals(_ context.Context, symbol string) (*source.Fundamentals, error) {
	s.calls++
	if s.respErr != nil {
		return nil, s.respErr
	}
	r := *s.resp
	r.Symbol = symbol
	return &r, nil
}

func (s *fakeFundSource) GetFundamentalsMulti(_ context.Context, symbols []string) ([]*source.Fundamentals, error) {
	s.calls++
	if s.respErr != nil {
		return nil, s.respErr
	}
	out := make([]*source.Fundamentals, 0, len(symbols))
	for _, sym := range symbols {
		r := *s.resp
		r.Symbol = sym
		out = append(out, &r)
	}
	return out, nil
}

// warmSetAt builds a warm set with every listed symbol last marked at now.
func warmSetAt(now time.Time, syms ...string) map[string]time.Time {
	m := make(map[string]time.Time, len(syms))
	for _, sym := range syms {
		m[sym] = now
	}
	return m
}

type fakeCfg struct {
	bools   map[string]bool
	ints    map[string]int64
	strings map[string]string
}

// rejectPrefixed fails a read spelled with the namespace prefix: stored keys are namespace-relative.
func rejectPrefixed(k string) {
	if strings.HasPrefix(k, "marketdata.") {
		panic(fmt.Sprintf("marketdata: config key %q is namespace-prefixed; use the relative key %q", k, strings.TrimPrefix(k, "marketdata.")))
	}
}

func (c *fakeCfg) GetBool(k string, d bool) bool {
	rejectPrefixed(k)
	if v, ok := c.bools[k]; ok {
		return v
	}
	return d
}
func (c *fakeCfg) GetInt(k string, d int64) int64 {
	rejectPrefixed(k)
	if v, ok := c.ints[k]; ok {
		return v
	}
	return d
}
func (c *fakeCfg) GetString(k, d string) string {
	rejectPrefixed(k)
	if v, ok := c.strings[k]; ok {
		return v
	}
	return d
}

type fakeNotify struct {
	notifyv1.NotifyServiceClient
	warnings int
}

func (n *fakeNotify) EmitAlert(_ context.Context, in *notifyv1.EmitAlertRequest, _ ...grpc.CallOption) (*notifyv1.EmitAlertResponse, error) {
	if in.Severity == notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING {
		n.warnings++
	}
	return &notifyv1.EmitAlertResponse{}, nil
}

// enabledCfg seeds the enabled/cache/quota keys for the given provider ("fmp" or
// "finnhub", feature 129) — each provider's key set and quota shape differ (FMP:
// daily_request_cap; Finnhub: symbols_per_minute + rate_window_seconds).
func enabledCfg(provider string) *fakeCfg {
	switch provider {
	case "finnhub":
		return &fakeCfg{
			bools: map[string]bool{"finnhub.enabled": true},
			ints: map[string]int64{
				"finnhub.cache_ttl_hours":     24,
				"finnhub.symbols_per_minute":  20,
				"finnhub.rate_window_seconds": 60,
			},
			strings: map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor},
		}
	default:
		return &fakeCfg{
			bools:   map[string]bool{"fmp.enabled": true},
			ints:    map[string]int64{"fmp.cache_ttl_hours": 24, "fmp.daily_request_cap": 250},
			strings: map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor},
		}
	}
}

func newFundSvc(cfg *fakeCfg, repo *fakeFundRepo, src source.FundamentalsSource, notify notifyv1.NotifyServiceClient, provider string) *MarketDataService {
	return &MarketDataService{fundamentals: src, fundProvider: staticProvider(provider), fundCfg: cfg, fundRepo: repo, notify: notify}
}

func staticProvider(p string) func() string { return func() string { return p } }

// @AC-7 (service half): a live provider switch moves the per-provider .enabled and cache_ttl_hours
// reads and the FMP-budget quota gate on the very next request.
func TestFundamentals_ProviderFollowsLiveConfig_AC7(t *testing.T) {
	ctx := context.Background()
	w := config.MustSnapshotWatcher("marketdata", map[string]*configv1.ConfigValue{
		"fundamentals.provider":        {Value: &configv1.ConfigValue_StringVal{StringVal: "finnhub"}},
		"fundamentals.snapshot_source": {Value: &configv1.ConfigValue_StringVal{StringVal: snapshotSourceVendor}},
		"finnhub.enabled":              {Value: &configv1.ConfigValue_BoolVal{BoolVal: false}},
		"fmp.enabled":                  {Value: &configv1.ConfigValue_BoolVal{BoolVal: true}},
		"fmp.cache_ttl_hours":          {Value: &configv1.ConfigValue_IntVal{IntVal: 24}},
	})
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100), Source: fmp.SourceName}
	repo.fetchedAt["AAPL"] = time.Now().Add(-time.Hour)
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200), Source: fmp.SourceName}}
	notify := &fakeNotify{}
	svc := &MarketDataService{
		fundamentals: src,
		fundProvider: func() string { return w.GetString("fundamentals.provider", "finnhub") },
		fundCfg:      w,
		fundRepo:     repo,
		notify:       notify,
		fmpBudget:    fakeBudget{used: 249, cap: 250},
	}

	_, err := svc.GetFundamentals(ctx, "AAPL")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "finnhub") {
		t.Fatalf("under finnhub (disabled): err = %v, want FailedPrecondition naming finnhub", err)
	}

	w.ApplyUpdate("marketdata", &configv1.ConfigSnapshot{
		Namespace:   "marketdata",
		Version:     "v2",
		UpdateType:  configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_DELTA,
		Values:      map[string]*configv1.ConfigValue{"fundamentals.provider": {Value: &configv1.ConfigValue_StringVal{StringVal: "fmp"}}},
		ChangedKeys: []string{"fundamentals.provider"},
	})

	f, err := svc.GetFundamentals(ctx, "AAPL")
	if err != nil {
		t.Fatalf("under fmp: GetFundamentals: %v (marketdata.fmp.enabled must gate now)", err)
	}
	if f.Price != 100 || src.calls != 0 {
		t.Fatalf("under fmp: price %v, source calls %d; want the 1h-old row served within marketdata.fmp.cache_ttl_hours", f.Price, src.calls)
	}

	repo.fetchedAt["AAPL"] = time.Now().Add(-48 * time.Hour)
	if _, err := svc.GetFundamentals(ctx, "AAPL"); err != nil {
		t.Fatalf("under fmp, stale row: GetFundamentals: %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("stale row: source calls = %d, want 1", src.calls)
	}
	if notify.warnings != 1 {
		t.Fatalf("quota warnings = %d, want 1 (FMP budget 249/250 is the gate under fmp)", notify.warnings)
	}
	if slices.Contains(repo.countSources, finnhub.SourceName) {
		t.Fatalf("finnhub rolling-window quota was consulted after the switch: %v", repo.countSources)
	}
}

// Acceptance #2: a within-TTL second call issues zero FMP calls.
func TestGetFundamentals_CacheHitNoFMP(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100)}
	repo.fetchedAt["AAPL"] = time.Now()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, &fakeNotify{}, "fmp")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Price != 100 || f.Stale {
		t.Fatalf("expected fresh cache hit, got %+v", f)
	}
	if src.calls != 0 {
		t.Fatalf("cache hit should issue zero FMP calls, got %d", src.calls)
	}
}

// TestToProtoFundamentals_MissingMetrics is the regression test for the null-as-zero bug
// fix: a nil metric pointer must surface in the wire message's missing_metrics list (and
// nowhere else does the wire carry that distinction, since the numeric field itself stays
// 0.0 either way — a consumer that skips missing_metrics silently gets the old buggy
// behavior back).
func TestToProtoFundamentals_MissingMetrics(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{
		Symbol:    "AAPL",
		Price:     f64p(100),
		MarketCap: f64p(2.5e12),
		ROE:       f64p(0), // genuine zero — must NOT appear in missing_metrics
		// PERatio, PBRatio, DividendYield, EPS, Beta, DebtToEquity, YearHigh, YearLow: nil
	}
	repo.fetchedAt["AAPL"] = time.Now()
	svc := newFundSvc(enabledCfg("fmp"), repo, &fakeFundSource{}, &fakeNotify{}, "fmp")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	want := map[string]bool{
		"pe_ratio": true, "pb_ratio": true, "dividend_yield": true, "eps": true,
		"beta": true, "debt_to_equity": true, "year_high": true, "year_low": true,
	}
	if len(f.MissingMetrics) != len(want) {
		t.Fatalf("missing_metrics: got %v, want exactly %v", f.MissingMetrics, want)
	}
	for _, m := range f.MissingMetrics {
		if !want[m] {
			t.Errorf("unexpected metric %q in missing_metrics: %v", m, f.MissingMetrics)
		}
	}
	for _, present := range []string{"market_cap", "price", "roe"} {
		for _, m := range f.MissingMetrics {
			if m == present {
				t.Errorf("%q has a real value and must not be in missing_metrics: %v", present, f.MissingMetrics)
			}
		}
	}
	if f.Roe != 0 {
		t.Fatalf("Roe: expected wire value 0 (genuine zero), got %v", f.Roe)
	}
}

// Acceptance #3a: at-cap miss with a stale cache returns stale=true.
func TestGetFundamentals_AtCapStale(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100)}
	repo.fetchedAt["AAPL"] = time.Now().Add(-48 * time.Hour)
	repo.todayBySource["fmp"] = 250
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, &fakeNotify{}, "fmp")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if !f.Stale {
		t.Fatalf("expected stale=true under quota exhaustion, got %+v", f)
	}
	if src.calls != 0 {
		t.Fatalf("at-cap must not call FMP, got %d", src.calls)
	}
}

// Acceptance #3b: at-cap miss with NO cache returns ResourceExhausted.
func TestGetFundamentals_AtCapNoCacheResourceExhausted(t *testing.T) {
	repo := newFakeFundRepo()
	repo.todayBySource["fmp"] = 250
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, &fakeNotify{}, "fmp")

	_, err := svc.GetFundamentals(context.Background(), "AAPL")
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("expected ResourceExhausted, got %v", err)
	}
}

// AC-1 (feature 255): daily_request_cap 0 is a zero budget — an uncached single read is refused, never fetched.
func TestGetFundamentals_CapZeroIsZeroBudget_AC1(t *testing.T) {
	cfg := enabledCfg("fmp")
	cfg.ints["fmp.daily_request_cap"] = 0
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	notify := &fakeNotify{}
	svc := newFundSvc(cfg, repo, src, notify, "fmp")
	svc.fmpBudget = fakeBudget{used: 0, cap: 0}

	_, err := svc.GetFundamentals(context.Background(), "AAPL")
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("expected ResourceExhausted, got %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("cap 0 must not call the vendor, got %d calls", src.calls)
	}
	if notify.warnings != 0 {
		t.Fatalf("cap 0 must not raise the quota WARN, got %d", notify.warnings)
	}
}

// AC-9 (feature 255): daily_request_cap 0 on the multi path serves stale rows and drops uncached symbols.
func TestGetFundamentalsMulti_CapZeroIsZeroBudget_AC9(t *testing.T) {
	cfg := enabledCfg("fmp")
	cfg.ints["fmp.daily_request_cap"] = 0
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100), Source: "fmp"}
	repo.fetchedAt["AAPL"] = time.Now().Add(-48 * time.Hour)
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	notify := &fakeNotify{}
	svc := newFundSvc(cfg, repo, src, notify, "fmp")
	svc.fmpBudget = fakeBudget{used: 0, cap: 0}

	out, err := svc.GetFundamentalsMulti(context.Background(), []string{"AAPL", testdata.Msft})
	if err != nil {
		t.Fatalf("GetFundamentalsMulti: %v", err)
	}
	if len(out) != 1 || out[0].Symbol != "AAPL" || !out[0].Stale {
		t.Fatalf("expected exactly one stale AAPL row, got %+v", out)
	}
	if src.calls != 0 {
		t.Fatalf("cap 0 must not call the vendor, got %d calls", src.calls)
	}
	if notify.warnings != 0 {
		t.Fatalf("cap 0 must not raise the quota WARN, got %d", notify.warnings)
	}
}

// Acceptance #4: enabled=false returns FailedPrecondition and makes zero FMP calls.
func TestGetFundamentals_DisabledFailedPrecondition(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	cfg := &fakeCfg{bools: map[string]bool{"fmp.enabled": false}, strings: map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor}}
	svc := newFundSvc(cfg, repo, src, &fakeNotify{}, "fmp")

	_, err := svc.GetFundamentals(context.Background(), "AAPL")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("expected FailedPrecondition, got %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("disabled must not call FMP, got %d", src.calls)
	}
}

// @AC-3 (feature 304): provider keys are built relative to the namespace — a 10h-old row is fresh
// under fmp's stored 12h TTL and stale under finnhub's stored 6h TTL (the code default is 24h).
func TestGetFundamentals_304_AC3_ProviderTTLKeysRelative(t *testing.T) {
	for _, tc := range []struct {
		provider  string
		wantCalls int
	}{{"fmp", 0}, {"finnhub", 1}} {
		t.Run(tc.provider, func(t *testing.T) {
			cfg := enabledCfg(tc.provider)
			cfg.ints[tc.provider+".cache_ttl_hours"] = map[string]int64{"fmp": 12, "finnhub": 6}[tc.provider]
			repo := newFakeFundRepo()
			repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100)}
			repo.fetchedAt["AAPL"] = time.Now().Add(-10 * time.Hour)
			src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
			svc := newFundSvc(cfg, repo, src, &fakeNotify{}, tc.provider)

			if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
				t.Fatalf("GetFundamentals: %v", err)
			}
			if src.calls != tc.wantCalls {
				t.Fatalf("%s: source calls = %d, want %d", tc.provider, src.calls, tc.wantCalls)
			}
		})
	}
}

// @AC-3 (feature 304): the enabled gate reads "<provider>.enabled"; a stored true must not read
// as the false default.
func TestGetFundamentals_304_StoredEnabledReadsRelativeKey(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, &fakeNotify{}, "fmp")

	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); connect.CodeOf(err) == connect.CodeFailedPrecondition {
		t.Fatalf("stored fmp.enabled=true returned FailedPrecondition: %v", err)
	}
}

// @AC-17 (feature 304): the canonical doubles reject a namespace-prefixed key and serve a relative one.
func TestMarketdataDoubles_304_AC17_RejectPrefixedKey(t *testing.T) {
	mustPanic := func(name string, read func()) {
		t.Helper()
		defer func() {
			msg, _ := recover().(string)
			if !strings.Contains(msg, "marketdata.any.key") || !strings.Contains(msg, "any.key") {
				t.Errorf("%s: panic %q must name the prefixed and relative key", name, msg)
			}
		}()
		read()
	}
	mustPanic("fakeCfg", func() { (&fakeCfg{}).GetInt("marketdata.any.key", 0) })
	mustPanic("fakeIntGetter", func() { fakeIntGetter{}.GetInt("marketdata.any.key", 0) })

	if got := (&fakeCfg{ints: map[string]int64{"any.key": 7}}).GetInt("any.key", 0); got != 7 {
		t.Errorf("fakeCfg relative read = %d, want 7", got)
	}
	if got := (fakeIntGetter{"any.key": 7}).GetInt("any.key", 0); got != 7 {
		t.Errorf("fakeIntGetter relative read = %d, want 7", got)
	}
}

// TestGetFundamentals_LiveToggle_NoRestart proves the acceptance criteria (feature 082):
// flipping marketdata.fmp.enabled live, on the SAME svc/cfg object — no restart — takes
// effect on the very next call, in both directions.
func TestGetFundamentals_LiveToggle_NoRestart(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	cfg := &fakeCfg{bools: map[string]bool{"fmp.enabled": false}, strings: map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor}}
	svc := newFundSvc(cfg, repo, src, &fakeNotify{}, "fmp")

	// starts disabled: FailedPrecondition, zero FMP calls
	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("expected FailedPrecondition while disabled, got %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("disabled must not call FMP, got %d", src.calls)
	}

	// flip live, same cfg/svc, no restart: next call attempts a fetch
	cfg.bools["fmp.enabled"] = true
	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("expected live-enabled fetch to succeed, got %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("expected exactly 1 FMP call after live-enable, got %d", src.calls)
	}

	// flip back, same cfg/svc, no restart: short-circuits again, no further call
	cfg.bools["fmp.enabled"] = false
	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("expected FailedPrecondition after live-disable, got %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("disabled again must not call FMP, got %d", src.calls)
	}
}

// Acceptance #5: miss + under cap fetches and upserts.
func TestGetFundamentals_MissFetchesAndUpserts(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, &fakeNotify{}, "fmp")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Price != 200 || f.Stale {
		t.Fatalf("expected fresh fetch, got %+v", f)
	}
	if src.calls != 1 || repo.upserts != 1 {
		t.Fatalf("expected 1 fetch + 1 upsert, got calls=%d upserts=%d", src.calls, repo.upserts)
	}
}

// FR-7: crossing 80% of the cap emits exactly one WARNING (deduped per day).
func TestGetFundamentals_QuotaWarningEmittedOnce(t *testing.T) {
	repo := newFakeFundRepo()
	repo.todayBySource["fmp"] = 199 // post-fetch 200 == 80% of 250
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	notify := &fakeNotify{}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, notify, "fmp")

	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	if _, err := svc.GetFundamentals(context.Background(), "MSFT"); err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	if notify.warnings != 1 {
		t.Fatalf("expected exactly 1 WARNING, got %d", notify.warnings)
	}
}

// FR-6 / feature-082: enabled but nil source — defensive-only guard. Since feature 082,
// fundamentalsSrc is always non-nil via newFundamentalsSource (cmd/server/main.go), so
// this path is unreachable through the current sole construction call site; kept as a
// guard against a future direct NewMarketDataService caller passing a nil source.
func TestGetFundamentals_NilSourceFailedPrecondition(t *testing.T) {
	svc := newFundSvc(enabledCfg("fmp"), newFakeFundRepo(), nil, &fakeNotify{}, "fmp")
	_, err := svc.GetFundamentals(context.Background(), "AAPL")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("expected FailedPrecondition for nil source, got %v", err)
	}
}

// ── Fundamentals, Finnhub path (feature 129) ─────────────────────────────────
// Mirrors the 8 FMP-path tests above 1:1, proving Step 5's provider-dispatch
// generalization behaves identically in shape for a second provider while exercising
// the genuinely NEW behavior: the rolling-window quota shape (vs. FMP's fixed UTC day).

// Mirrors TestGetFundamentals_CacheHitNoFMP.
func TestGetFundamentals_Finnhub_CacheHitNoFetch(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100)}
	repo.fetchedAt["AAPL"] = time.Now()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, &fakeNotify{}, "finnhub")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Price != 100 || f.Stale {
		t.Fatalf("expected fresh cache hit, got %+v", f)
	}
	if src.calls != 0 {
		t.Fatalf("cache hit should issue zero Finnhub calls, got %d", src.calls)
	}
}

// Mirrors TestGetFundamentals_AtCapStale, using the rolling-window counter
// (sinceBySource) against marketdata.finnhub.symbols_per_minute (20) instead of FMP's
// todayBySource against daily_request_cap.
func TestGetFundamentals_Finnhub_AtCapStale(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Price: f64p(100)}
	repo.fetchedAt["AAPL"] = time.Now().Add(-48 * time.Hour)
	repo.sinceBySource["finnhub"] = 20
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, &fakeNotify{}, "finnhub")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if !f.Stale {
		t.Fatalf("expected stale=true under quota exhaustion, got %+v", f)
	}
	if src.calls != 0 {
		t.Fatalf("at-cap must not call Finnhub, got %d", src.calls)
	}
}

// Mirrors TestGetFundamentals_AtCapNoCacheResourceExhausted.
func TestGetFundamentals_Finnhub_AtCapNoCacheResourceExhausted(t *testing.T) {
	repo := newFakeFundRepo()
	repo.sinceBySource["finnhub"] = 20
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, &fakeNotify{}, "finnhub")

	_, err := svc.GetFundamentals(context.Background(), "AAPL")
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("expected ResourceExhausted, got %v", err)
	}
}

// AC-2 (feature 255): edgar rows inside the window do not consume the Finnhub quota.
func TestGetFundamentals_Finnhub_EdgarRowsDoNotConsumeQuota_AC2(t *testing.T) {
	repo := newFakeFundRepo()
	repo.sinceBySource["edgar"] = 20 // == finnhub symbols_per_minute
	repo.sinceBySource[finnhub.SourceName] = 0
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	notify := &fakeNotify{}
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, notify, "finnhub")

	f, err := svc.GetFundamentals(context.Background(), testdata.Msft)
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Stale {
		t.Fatalf("expected a fresh fetch, got stale %+v", f)
	}
	if src.calls != 1 {
		t.Fatalf("expected 1 Finnhub call, got %d", src.calls)
	}
	if notify.warnings != 0 {
		t.Fatalf("expected 0 quota WARNINGs, got %d", notify.warnings)
	}
	if !slices.Contains(repo.countSources, finnhub.SourceName) {
		t.Fatalf("quota count sources = %v, want %q", repo.countSources, finnhub.SourceName)
	}
}

// The FMP repo-count fallback (no shared budget wired) counts only fmp rows, not edgar ones (feature 255).
func TestGetFundamentals_FMPRepoFallback_CountsOnlyFMPRows(t *testing.T) {
	repo := newFakeFundRepo()
	repo.todayBySource["edgar"] = 250 // == daily_request_cap
	repo.todayBySource[fmp.SourceName] = 0
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	svc := newFundSvc(enabledCfg("fmp"), repo, src, &fakeNotify{}, "fmp")

	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("expected 1 FMP call, got %d", src.calls)
	}
	if !slices.Contains(repo.countSources, fmp.SourceName) {
		t.Fatalf("quota count sources = %v, want %q", repo.countSources, fmp.SourceName)
	}
}

// vendorAxisCfg is the Finnhub vendor path with snapshot_source pinned to "vendor" (feature 255, AC-4).
func vendorAxisCfg() *fakeCfg {
	return enabledCfg(finnhub.SourceName)
}

// AC-4 (feature 255): a fresh edgar cache row is not served as vendor data on the vendor path.
func TestGetFundamentals_VendorPathRefusesEdgarRow_AC4(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Source: snapshotSourceEdgar, Price: f64p(100)}
	repo.fetchedAt["AAPL"] = time.Now().Add(-time.Minute)
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200), Source: finnhub.SourceName}}
	svc := newFundSvc(vendorAxisCfg(), repo, src, &fakeNotify{}, finnhub.SourceName)

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("expected 1 Finnhub call for an edgar cache row, got %d", src.calls)
	}
	if f.Price != 200 || f.Source != finnhub.SourceName || f.Stale {
		t.Fatalf("expected fresh finnhub data (price 200), got %+v", f)
	}
}

// AC-4 multi path: edgar and edgar+fmp rows are both on the edgar axis, so neither is a fresh vendor hit.
func TestGetFundamentalsMulti_VendorPathRefusesEdgarRow(t *testing.T) {
	for _, rowSource := range []string{snapshotSourceEdgar, "edgar+fmp"} {
		t.Run(rowSource, func(t *testing.T) {
			repo := newFakeFundRepo()
			repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Source: rowSource, Price: f64p(100)}
			repo.fetchedAt["AAPL"] = time.Now().Add(-time.Minute)
			src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200), Source: finnhub.SourceName}}
			svc := newFundSvc(vendorAxisCfg(), repo, src, &fakeNotify{}, finnhub.SourceName)

			out, err := svc.GetFundamentalsMulti(context.Background(), []string{"AAPL"})
			if err != nil {
				t.Fatalf("GetFundamentalsMulti: %v", err)
			}
			if src.calls != 1 {
				t.Fatalf("expected 1 Finnhub call for a %s cache row, got %d", rowSource, src.calls)
			}
			if len(out) != 1 || out[0].Price != 200 || out[0].Source != finnhub.SourceName || out[0].Stale {
				t.Fatalf("expected fresh finnhub data (price 200), got %+v", out)
			}
		})
	}
}

// AC-4 keeps the at-quota stale serve (@feature-215 @AC-7): a fresh edgar row is served stale, labelled edgar.
func TestGetFundamentals_VendorPathRefusesEdgarRow_AtCapServesStale(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Source: snapshotSourceEdgar, Price: f64p(100)}
	repo.fetchedAt["AAPL"] = time.Now().Add(-time.Minute)
	repo.sinceBySource[finnhub.SourceName] = 20 // == finnhub symbols_per_minute
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200), Source: finnhub.SourceName}}
	svc := newFundSvc(vendorAxisCfg(), repo, src, &fakeNotify{}, finnhub.SourceName)

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("expected a stale serve, not an error: %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("at-cap must not call Finnhub, got %d", src.calls)
	}
	if !f.Stale || f.Source != snapshotSourceEdgar || f.Price != 100 {
		t.Fatalf("expected the edgar row served stale, got %+v", f)
	}
}

// Mirrors TestGetFundamentals_DisabledFailedPrecondition, and additionally asserts the
// error text names "finnhub" — proving Step 5.6's fundamentalsEnabled() generalization
// actually dispatches on the active provider rather than hardcoding "fmp".
func TestGetFundamentals_Finnhub_DisabledFailedPrecondition(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	cfg := &fakeCfg{bools: map[string]bool{"finnhub.enabled": false}, strings: map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor}}
	svc := newFundSvc(cfg, repo, src, &fakeNotify{}, "finnhub")

	_, err := svc.GetFundamentals(context.Background(), "AAPL")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("expected FailedPrecondition, got %v", err)
	}
	if !strings.Contains(err.Error(), "finnhub fundamentals source disabled") {
		t.Fatalf("expected provider-specific error text, got %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("disabled must not call Finnhub, got %d", src.calls)
	}
}

// Mirrors TestGetFundamentals_MissFetchesAndUpserts, and additionally asserts
// toProtoFundamentals' empty-Source fallback is "finnhub" not "fmp" (Step 5.9) when the
// fake source returns an empty Source, exactly as the existing FMP test's fake does.
func TestGetFundamentals_Finnhub_MissFetchesAndUpserts(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}} // Source left empty
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, &fakeNotify{}, "finnhub")

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Price != 200 || f.Stale {
		t.Fatalf("expected fresh fetch, got %+v", f)
	}
	if src.calls != 1 || repo.upserts != 1 {
		t.Fatalf("expected 1 fetch + 1 upsert, got calls=%d upserts=%d", src.calls, repo.upserts)
	}
	if f.Source != "finnhub" {
		t.Fatalf("expected empty-Source fallback to be the active provider %q, got %q", "finnhub", f.Source)
	}
}

// TestGetFundamentals_Finnhub_QuotaWarningRefiresPerWindow proves the NEW behavior
// design.md called for: unlike FMP's UTC-day dedup (which fires once and stays silent
// for the rest of the day), Finnhub's rolling-window dedup must re-fire once the window
// bucket changes. There is no injectable clock on maybeAlertQuota, so — exactly like
// repo.sinceBySource/todayBySource are set directly elsewhere in this suite to force a quota
// precondition without issuing real requests — this test forces the bucket-changed
// precondition directly by overwriting quotaAlertBucket between calls, isolating the
// exact comparison branch under test (see the 2026-07-30 082-fix-fmp-config-boot-only
// insight on composing a proof from narrower unit facts instead of a fragile/disproportionate
// end-to-end test — here, a real 60s sleep to observe a genuine new window).
func TestGetFundamentals_Finnhub_QuotaWarningRefiresPerWindow(t *testing.T) {
	repo := newFakeFundRepo()
	repo.sinceBySource["finnhub"] = 15 // post-fetch 16 == 80% of 20
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	notify := &fakeNotify{}
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, notify, "finnhub")

	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	if notify.warnings != 1 {
		t.Fatalf("expected exactly 1 WARNING after crossing 80%%, got %d", notify.warnings)
	}
	// Same window: a second crossing must NOT re-fire (dedup still holds).
	if _, err := svc.GetFundamentals(context.Background(), "MSFT"); err != nil {
		t.Fatalf("second fetch (same window): %v", err)
	}
	if notify.warnings != 1 {
		t.Fatalf("expected dedup to hold within the same window, got %d warnings", notify.warnings)
	}

	// Simulate the rolling window having moved on to a new bucket.
	svc.quotaAlertBucket = "stale-bucket-forces-refire"
	if _, err := svc.GetFundamentals(context.Background(), "GOOG"); err != nil {
		t.Fatalf("third fetch (new window): %v", err)
	}
	if notify.warnings != 2 {
		t.Fatalf("expected a second WARNING once the window bucket changed, got %d", notify.warnings)
	}
}

// TestGetFundamentals_Finnhub_ThreeCallsPerSymbolCostsQuota is a service-level sanity
// check (not a duplicate of Step 3's client-level HTTP-call-count test): fetching N
// symbols via GetFundamentalsMulti against a Finnhub-backed service correctly advances
// the quota-crossing math by len(fetched) — the service layer only ever sees "N symbols
// fetched", never the raw per-symbol HTTP call count, which finnhub_client_test.go's
// TestGetFundamentalsMulti_ThreeCallsPerSymbol proves separately at the client level.
func TestGetFundamentals_Finnhub_ThreeCallsPerSymbolCostsQuota(t *testing.T) {
	repo := newFakeFundRepo()
	repo.sinceBySource["finnhub"] = 17 // 17 + 3 fetched == 20 == 100% of cap, crosses the 80% (16) threshold
	src := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(200)}}
	notify := &fakeNotify{}
	svc := newFundSvc(enabledCfg("finnhub"), repo, src, notify, "finnhub")

	out, err := svc.GetFundamentalsMulti(context.Background(), []string{"AAPL", "MSFT", "GOOG"})
	if err != nil {
		t.Fatalf("GetFundamentalsMulti: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 results, got %d", len(out))
	}
	if src.calls != 1 {
		t.Fatalf("expected exactly 1 GetFundamentalsMulti call to the source, got %d", src.calls)
	}
	if notify.warnings != 1 {
		t.Fatalf("expected quota WARNING once count+len(fetched) crosses 80%% of cap, got %d", notify.warnings)
	}
}

// ── BackfillBars (feature 080 AC-11) ─────────────────────────────────────────

// fakeLedger overrides only AppendEvent; emitEvent (marketdata_service.go:774) calls it
// unconditionally before BackfillBars ever resolves the source.
type fakeLedger struct {
	ledgerv1.LedgerServiceClient
}

func (*fakeLedger) AppendEvent(context.Context, *ledgerv1.AppendEventRequest, ...grpc.CallOption) (*ledgerv1.AppendEventResponse, error) {
	return &ledgerv1.AppendEventResponse{}, nil
}

// fakeBackfillSource implements source.DataSourceClient and records the timeframe string
// BackfillBars hands to GetBars. Returns zero bars so InsertBars — nil s.repo in this test —
// is never reached. The other four methods are unused by BackfillBars.
type fakeBackfillSource struct {
	gotTimeframe string
}

func (f *fakeBackfillSource) GetBars(_ context.Context, _ string, timeframe string, _ time.Time, _ time.Time) ([]*marketdatav1.Bar, error) {
	f.gotTimeframe = timeframe
	return nil, nil
}
func (*fakeBackfillSource) GetLatestQuote(context.Context, string) (*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeBackfillSource) ListAssets(context.Context, string) ([]*commonv1.Asset, error) {
	return nil, nil
}
func (*fakeBackfillSource) StreamBars(context.Context, []string, string) (<-chan *marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeBackfillSource) StreamQuotes(context.Context, []string) (<-chan *marketdatav1.Quote, error) {
	return nil, nil
}

// TestBackfillBars_EnumOnlyRequestResolves is the missing AC-11 verification: "a request
// carrying only timeframe_enum (no string) succeeds — the condition that is broken today
// and is the whole point of the migration." Red against the pre-Step-3 tree: BackfillBars
// passes req.Timeframe raw, so the fake records "".
func TestBackfillBars_EnumOnlyRequestResolves(t *testing.T) {
	reg := source.NewRegistry()
	fake := &fakeBackfillSource{}
	reg.Register("alpaca", fake)

	svc := &MarketDataService{registry: reg, ledger: &fakeLedger{}}

	req := &marketdatav1.BackfillBarsRequest{
		Symbols:       []string{"AAPL"},
		TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY,
		// Timeframe (deprecated string) deliberately left unset — this is the shape an
		// enum-only caller sends.
	}
	if _, err := svc.BackfillBars(context.Background(), req); err != nil {
		t.Fatalf("BackfillBars failed: %v", err)
	}
	if fake.gotTimeframe != "1d" {
		t.Errorf("expected GetBars to receive canonical timeframe %q, got %q", "1d", fake.gotTimeframe)
	}
}

// TestGetBars_RejectsNon1d / TestBackfillBars_RejectsNon1d — feature 143: only "1d" is
// servable going forward; GetBars/BackfillBars reject any other requested timeframe with
// InvalidArgument.
func TestGetBars_RejectsNon1d(t *testing.T) {
	svc := &MarketDataService{registry: source.NewRegistry(), ledger: &fakeLedger{}}
	req := &marketdatav1.GetBarsRequest{
		Symbol:        "AAPL",
		TimeframeEnum: commonv1.Timeframe_TIMEFRAME_15MIN, //nolint:staticcheck // SA1019: deliberately sends a now-deprecated (feature 143) timeframe to prove it is rejected
	}
	_, err := svc.GetBars(context.Background(), req)
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("want InvalidArgument, got %v (err=%v)", connect.CodeOf(err), err)
	}
}

func TestBackfillBars_RejectsNon1d(t *testing.T) {
	svc := &MarketDataService{registry: source.NewRegistry(), ledger: &fakeLedger{}}
	req := &marketdatav1.BackfillBarsRequest{
		Symbols:       []string{"AAPL"},
		TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1HOUR, //nolint:staticcheck // SA1019: deliberately sends a now-deprecated (feature 143) timeframe to prove it is rejected
	}
	_, err := svc.BackfillBars(context.Background(), req)
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("want InvalidArgument, got %v (err=%v)", connect.CodeOf(err), err)
	}
}

// TestMinIngestLookback is the regression test for the second half of the OHLCV-staleness
// bug fix: the configured marketdata.stream.bar_ingest_lookback_ms (900000ms = 15min
// default) is sized for the "15m" timeframe and is far too short to ever re-cover a "1d"
// bar (24h interval) — ingestRecentBars must widen the window per timeframe rather than
// applying that flat value to every configured timeframe.
func TestMinIngestLookback(t *testing.T) {
	cases := []struct {
		tf   string
		want time.Duration
	}{
		{"15m", 30 * time.Minute},
		{"1h", 2 * time.Hour},
		{"1d", 48 * time.Hour}, // >> the 15min-sized configured default — the actual bug fix
		{"unknown", 0},
	}
	for _, tc := range cases {
		t.Run(tc.tf, func(t *testing.T) {
			if got := minIngestLookback(tc.tf); got != tc.want {
				t.Errorf("minIngestLookback(%q) = %v, want %v", tc.tf, got, tc.want)
			}
		})
	}
	// The actual defect: the flat 15-min-sized default must not be used unmodified for "1d".
	const defaultLookback = 900000 * time.Millisecond
	if got := minIngestLookback("1d"); got <= defaultLookback {
		t.Fatalf("minIngestLookback(\"1d\") = %v, must exceed the 15m-sized default %v", got, defaultLookback)
	}
}

// countingWarnHandler counts slog.LevelWarn records. slog.SetDefault is process-global, so
// this test (and its subtests) must not call t.Parallel() — see resolveIngestTimeframes'
// doc comment and feature 080 implementation-spec.md Step 4 instruction 5.
type countingWarnHandler struct {
	count *int
}

func (h *countingWarnHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *countingWarnHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		*h.count++
	}
	return nil
}
func (h *countingWarnHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *countingWarnHandler) WithGroup(string) slog.Handler      { return h }

// TestStaleCheckDue covers feature 140 FR-3's per-(symbol,tf) cooldown: the first check for a key is
// due (and marks it), an immediate repeat within one interval is suppressed, and after one interval
// it is due again. This is the guard that stops a weekend/holiday — where the newest real bar is
// legitimately older than one interval — from refetching from Alpaca on every chart poll.
func TestStaleCheckDue(t *testing.T) {
	s := &MarketDataService{lastStaleCheck: make(map[string]time.Time)}
	interval := 24 * time.Hour
	t0 := time.Date(2026, 8, 18, 12, 0, 0, 0, time.UTC)

	if !s.staleCheckDue("AAPL", "1d", interval, t0) {
		t.Fatal("first check for AAPL|1d should be due")
	}
	if s.staleCheckDue("AAPL", "1d", interval, t0.Add(time.Hour)) {
		t.Error("repeat within one interval should be suppressed")
	}
	if s.staleCheckDue("AAPL", "1d", interval, t0.Add(interval-time.Second)) {
		t.Error("just under one interval should still be suppressed")
	}
	if !s.staleCheckDue("AAPL", "1d", interval, t0.Add(interval+time.Second)) {
		t.Error("after one interval the check should be due again")
	}
	// A different (symbol,tf) key is tracked independently.
	if !s.staleCheckDue("MSFT", "1d", interval, t0.Add(time.Hour)) {
		t.Error("first check for a different symbol should be due")
	}
	if !s.staleCheckDue("AAPL", "1h", interval, t0.Add(time.Hour)) {
		t.Error("first check for a different timeframe on the same symbol should be due")
	}
}

// TestTruncateBars covers feature 140 FR-7's cache-write-failure fallback slice: when serving
// freshly-fetched (ascending) live bars without a DB re-read, the recent path must return the NEWEST
// pageSize bars, the non-recent path the first page, and a short slice passes through untouched.
func TestTruncateBars(t *testing.T) {
	mk := func(n int) []*marketdatav1.Bar {
		out := make([]*marketdatav1.Bar, n)
		for i := range out {
			out[i] = &marketdatav1.Bar{Time: timestamppb.New(time.Unix(int64(i), 0))}
		}
		return out
	}
	live := mk(5)

	recent := truncateBars(live, 2, true)
	if len(recent) != 2 || recent[0].GetTime().AsTime().Unix() != 3 || recent[1].GetTime().AsTime().Unix() != 4 {
		t.Errorf("recent=true should return the newest 2 bars [3,4], got %v", barsSeconds(recent))
	}
	oldest := truncateBars(live, 2, false)
	if len(oldest) != 2 || oldest[0].GetTime().AsTime().Unix() != 0 || oldest[1].GetTime().AsTime().Unix() != 1 {
		t.Errorf("recent=false should return the first 2 bars [0,1], got %v", barsSeconds(oldest))
	}
	if got := truncateBars(mk(2), 5, true); len(got) != 2 {
		t.Errorf("a slice shorter than pageSize should pass through, got len %d", len(got))
	}
}

func barsSeconds(bars []*marketdatav1.Bar) []int64 {
	out := make([]int64, len(bars))
	for i, b := range bars {
		out[i] = b.GetTime().AsTime().Unix()
	}
	return out
}

// TestMarkWarmFeedsIngestSet is a feature-140 regression guard on the autonomous-freshness contract:
// the set markWarm populates is exactly the set the always-on bar ingester consumes (pruneAndSnapshotWarm).
// If these ever diverge, a symbol could be queried yet never get its bars refreshed by the ingester
// — the failure mode the user asked to be protected against.
func TestMarkWarmFeedsIngestSet(t *testing.T) {
	s := &MarketDataService{warmSymbols: warmSetAt(time.Now())}
	if got, _ := s.pruneAndSnapshotWarm(time.Now()); len(got) != 0 {
		t.Fatalf("fresh service should have no warm symbols, got %v", got)
	}
	s.markWarm("AAPL")
	s.markWarm("MSFT")
	s.markWarm("AAPL") // idempotent
	s.markWarm("")     // ignored

	got := map[string]bool{}
	symbols, _ := s.pruneAndSnapshotWarm(time.Now())
	for _, sym := range symbols {
		got[sym] = true
	}
	if len(got) != 2 || !got["AAPL"] || !got["MSFT"] {
		t.Errorf("the ingest read should be exactly {AAPL, MSFT}, got %v", got)
	}
}

// TestGetBarsMarksSymbolWarm guards the other half of the feature-140 autonomous-freshness contract:
// GetBars must warm the queried symbol, so that the analysis live loop / opportunities refresh —
// which query GetBars for every symbol they evaluate — thereby register those symbols for the
// always-on ingester WITHOUT any chart view. A structural (source) check because GetBars needs a live
// DB pool to invoke; removing the markWarm call would silently break autonomous bar freshness.
func TestGetBarsMarksSymbolWarm(t *testing.T) {
	src, err := os.ReadFile("marketdata_service.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := funcBody(t, string(src), "func (s *MarketDataService) GetBars(")
	if !strings.Contains(body, "s.markWarmIfServable(req.Symbol)") {
		t.Error("GetBars must call s.markWarmIfServable(req.Symbol) — the query path feeds the always-on " +
			"ingester's warm set (feature 140) for servable symbols only (feature 282 @AC-4/@AC-7)")
	}
	if strings.Contains(body, "s.markWarm(") {
		t.Error("GetBars must not call the ungated s.markWarm (feature 282 @AC-4)")
	}
	if !strings.Contains(body, "refetch && liveFetchAllowed(snap, req.Symbol)") {
		t.Error("GetBars' live-fetch fallback must be guarded by liveFetchAllowed(snap, req.Symbol) (feature 282 @AC-4/@AC-7)")
	}
}

// TestGetBarsStoredOnlySkipsWarmAndLiveFetch is structural for the same reason as
// TestGetBarsMarksSymbolWarm (feature 369 @AC-44): a stored-only read neither warms nor fetches.
func TestGetBarsStoredOnlySkipsWarmAndLiveFetch(t *testing.T) {
	src, err := os.ReadFile("marketdata_service.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := funcBody(t, string(src), "func (s *MarketDataService) GetBars(")
	if !strings.Contains(body, "req.GetStoredOnly()") {
		t.Fatal("GetBars must read req.GetStoredOnly() (feature 369 @AC-44)")
	}
	const warmGuard = "if !req.GetStoredOnly() {"
	i := strings.Index(body, warmGuard)
	if i < 0 {
		t.Fatalf("GetBars must open the warm call with %q (feature 369 @AC-44)", warmGuard)
	}
	block := body[i+len(warmGuard):]
	depth := 1
	for j, r := range block {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth == 0 {
			block = block[:j]
			break
		}
	}
	if !strings.Contains(block, "s.markWarmIfServable(req.Symbol)") {
		t.Errorf("the warm call must sit inside the %q block (feature 369 @AC-44); block = %q", warmGuard, block)
	}
	if !strings.Contains(body, "if pageToken == \"\" && !req.GetStoredOnly() {") {
		t.Error("the live-fetch block must be opened by `if pageToken == \"\" && !req.GetStoredOnly() {` (feature 369 @AC-44)")
	}
	for _, pin := range []string{"s.markWarmIfServable(req.Symbol)", "refetch && liveFetchAllowed(snap, req.Symbol)"} {
		if !strings.Contains(body, pin) {
			t.Errorf("GetBars lost %q, which the unset path of @AC-44 still needs", pin)
		}
	}
}

// TestGetBarsWarnsWhenMissAndLiveFetchEmpty is structural for the same reason as
// TestGetBarsMarksSymbolWarm (GetBars needs a live DB pool): the DB-miss + empty-live-fetch branch
// must stay a WARN on a live ctx, or a symbol the feed never serves is silent in the logs.
func TestGetBarsWarnsWhenMissAndLiveFetchEmpty(t *testing.T) {
	missSrc, err := os.ReadFile("bars_miss.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := funcBody(t, string(missSrc), "func (s *MarketDataService) liveRefetch(")
	if !strings.Contains(body, `warnUnlessDone(ctx, "GetBars: no bars stored and live fetch returned none"`) {
		t.Error("liveRefetch must WARN (unless ctx is done) when no bars are stored and the live fetch returns none")
	}
	src, err := os.ReadFile("marketdata_service.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if !strings.Contains(funcBody(t, string(src), "func (s *MarketDataService) GetBars("), "s.liveRefetch(") {
		t.Error("GetBars' live-fetch fallback must go through s.liveRefetch")
	}
}

// fakeEmptyMultiSource is a MultiSymbolSource whose GetBarsMulti returns `bars` (never inserted
// here: every slice is empty, so the nil repo is not reached).
type fakeEmptyMultiSource struct {
	fakeBackfillSource
	bars map[string][]*marketdatav1.Bar
}

func (f *fakeEmptyMultiSource) GetBarsMulti(context.Context, []string, string, time.Time, time.Time) (map[string][]*marketdatav1.Bar, error) {
	return f.bars, nil
}
func (*fakeEmptyMultiSource) GetLatestQuotesMulti(context.Context, []string) (map[string]*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeEmptyMultiSource) GetLatestTradesMulti(context.Context, []string) (map[string]*source.Trade, error) {
	return nil, nil
}

// TestIngestRecentBars_WarnsOncePerCycleForSymbolsWithoutBars covers both ingest paths: one
// summarized WARN naming the symbols (sorted, capped) with missing/total counts.
func TestIngestRecentBars_WarnsOncePerCycleForSymbolsWithoutBars(t *testing.T) {
	const msg = "bar ingest: symbols returned no bars"
	start, end := time.Now().Add(-48*time.Hour), time.Now()
	cases := []struct {
		name string
		src  source.DataSourceClient
	}{
		{"per-symbol fallback", &fakeBackfillSource{}},
		// An empty slice and an absent key must both count as "no bars".
		{"multi-symbol", &fakeEmptyMultiSource{bars: map[string][]*marketdatav1.Bar{"ZZZ": nil}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := installWarnRecorder(t)
			s := &MarketDataService{}
			s.ingestRecentBarsForTimeframe(context.Background(), context.Background(), tc.src, []string{"ZZZ", "AAA"}, "1d", start, end)
			w := rec.find(msg)
			if w == nil {
				t.Fatalf("expected WARN %q", msg)
			}
			if w.attrs["missing"] != "2" || w.attrs["total"] != "2" || w.attrs["timeframe"] != "1d" {
				t.Errorf("unexpected attrs: %v", w.attrs)
			}
			if w.attrs["sample"] != "[AAA ZZZ]" {
				t.Errorf("sample should be sorted, got %q", w.attrs["sample"])
			}
		})
	}

	t.Run("sample is capped", func(t *testing.T) {
		rec := installWarnRecorder(t)
		var symbols []string
		for i := 0; i < barIngestNoBarsSample+2; i++ {
			symbols = append(symbols, fmt.Sprintf("S%02d", i))
		}
		(&MarketDataService{}).ingestRecentBarsForTimeframe(context.Background(), context.Background(), &fakeBackfillSource{}, symbols, "1d", start, end)
		w := rec.find(msg)
		if w == nil {
			t.Fatalf("expected WARN %q", msg)
		}
		if w.attrs["missing"] != "12" || strings.Count(w.attrs["sample"], "S") != barIngestNoBarsSample {
			t.Errorf("want missing=12 and %d sampled symbols, got %v", barIngestNoBarsSample, w.attrs)
		}
	})
}

// TestIngestRecentBars_LogsHeartbeatEveryCycle: every cycle and timeframe logs one INFO line, with
// or without gaps, so marketdata appears in a short log window even when nothing is wrong.
func TestIngestRecentBars_LogsHeartbeatEveryCycle(t *testing.T) {
	const msg = "bar ingest: cycle complete"
	start, end := time.Now().Add(-48*time.Hour), time.Now()
	cases := []struct {
		name    string
		src     source.DataSourceClient
		noBars  string
		symbols []string
	}{
		{"all symbols missing", &fakeBackfillSource{}, "2", []string{"AAA", "ZZZ"}},
		{"no symbols missing", &fakeEmptyMultiSource{bars: map[string][]*marketdatav1.Bar{}}, "0", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := installLogRecorder(t, slog.LevelInfo)
			(&MarketDataService{}).ingestRecentBarsForTimeframe(context.Background(), context.Background(), tc.src, tc.symbols, "1d", start, end)
			if len(h.recs) != 1 || h.recs[0].msg != msg {
				t.Fatalf("want exactly one %q INFO, got %v", msg, h.recs)
			}
			if a := h.recs[0].attrs; a["timeframe"] != "1d" || a["no_bars"] != fmt.Sprint(len(tc.symbols)) || a["symbols"] != fmt.Sprint(len(tc.symbols)) {
				t.Errorf("unexpected attrs: %v", a)
			}
		})
	}
}

// funcBody returns the source text from the given func signature up to the next top-level `func (`.
func funcBody(t *testing.T, src, signature string) string {
	t.Helper()
	start := strings.Index(src, signature)
	if start < 0 {
		t.Fatalf("signature %q not found in source", signature)
	}
	rest := src[start+len(signature):]
	if end := strings.Index(rest, "\nfunc ("); end >= 0 {
		return rest[:end]
	}
	return rest
}

// TestResolveIngestTimeframes covers AC-10's three cases plus the list-parsing bug fix
// (a single configured timeframe used to leave every OTHER continuously-consumed
// timeframe — "1d" in particular — permanently stale; see defaultBarIngestTimeframe's doc
// comment), with the paired "something does change" WARN assertion (insights.md
// 2026-07-27, teeth test).
func TestResolveIngestTimeframes(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		want     []string
		wantWarn int
	}{
		{"empty falls back to default list", "", []string{"1d"}, 0}, // feature 143: default narrowed 15m,1d → 1d
		{"canonical 1d passes through", "1d", []string{"1d"}, 0},
		{"canonical 1h passes through", "1h", []string{"1h"}, 0},
		{"canonical 15m passes through", "15m", []string{"15m"}, 0},
		{"alias 1Day resolves", "1Day", []string{"1d"}, 0},
		{"alias 1Hour resolves", "1Hour", []string{"1h"}, 0},
		{"alias 15Min resolves", "15Min", []string{"15m"}, 0},
		{"comma list resolves in order", "15m,1d", []string{"15m", "1d"}, 0},
		{"comma list tolerates whitespace", "15m, 1d", []string{"15m", "1d"}, 0},
		{"duplicates deduped", "15m,15m,1d", []string{"15m", "1d"}, 0},
		{"unresolvable entry skipped, valid entries kept", "15m,10Min", []string{"15m"}, 1},
		{"wholly unresolvable falls back to default and warns twice", "10Min", []string{"1d"}, 2}, // feature 143: default narrowed 15m,1d → 1d
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warnCount := 0
			prev := slog.Default()
			slog.SetDefault(slog.New(&countingWarnHandler{count: &warnCount}))
			t.Cleanup(func() { slog.SetDefault(prev) })

			got := resolveIngestTimeframes(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("resolveIngestTimeframes(%q) = %v, want %v", tc.raw, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("resolveIngestTimeframes(%q) = %v, want %v", tc.raw, got, tc.want)
				}
			}
			if warnCount != tc.wantWarn {
				t.Errorf("resolveIngestTimeframes(%q): expected %d WARN record(s), got %d", tc.raw, tc.wantWarn, warnCount)
			}
		})
	}
}

// ── feature 178: GetLatestQuotes batch method (single-flight + null-not-zero) ─────────────────

// fakeMultiSource implements source.DataSourceClient AND source.MultiSymbolSource. It serves only
// the symbols in `quotes` (an absent symbol proves null-not-zero) and counts upstream fetches; the
// optional started/release channels let a test force overlap to prove single-flight coalescing.
type fakeMultiSource struct {
	mu        sync.Mutex
	calls     int
	quotes    map[string]*marketdatav1.Quote
	started   chan struct{}
	release   chan struct{}
	requested [][]string // feature 229: symbols per upstream fetch
	err       error      // feature 229: returned after the release/ctx wait
	honourCtx bool       // feature 229: the wait also ends on ctx.Done (nil release + honourCtx = block until ctx)
}

func (f *fakeMultiSource) GetLatestQuotesMulti(ctx context.Context, symbols []string) (map[string]*marketdatav1.Quote, error) {
	f.mu.Lock()
	f.calls++
	f.requested = append(f.requested, append([]string(nil), symbols...))
	f.mu.Unlock()
	if f.started != nil {
		close(f.started) // single-flight runs the fn once (leader), so this closes exactly once
	}
	switch {
	case f.honourCtx:
		select {
		case <-f.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case f.release != nil:
		<-f.release
	}
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]*marketdatav1.Quote{}
	for _, s := range symbols {
		if q, ok := f.quotes[s]; ok {
			out[s] = q
		}
	}
	return out, nil
}

func (*fakeMultiSource) GetLatestTradesMulti(context.Context, []string) (map[string]*source.Trade, error) {
	return nil, nil
}
func (*fakeMultiSource) GetBarsMulti(context.Context, []string, string, time.Time, time.Time) (map[string][]*marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeMultiSource) GetBars(context.Context, string, string, time.Time, time.Time) ([]*marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeMultiSource) GetLatestQuote(context.Context, string) (*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeMultiSource) ListAssets(context.Context, string) ([]*commonv1.Asset, error) {
	return nil, nil
}
func (*fakeMultiSource) StreamBars(context.Context, []string, string) (<-chan *marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeMultiSource) StreamQuotes(context.Context, []string) (<-chan *marketdatav1.Quote, error) {
	return nil, nil
}

// TestGetLatestQuotes_SingleFlightCoalescesColdFetch — @AC-3: five concurrent batch calls for the
// same cold symbol trigger exactly one upstream Alpaca fetch, and all callers receive the quote.
// Drives the no-DB path (nil repo → every symbol is cold) so no database is needed.
func TestGetLatestQuotes_SingleFlightCoalescesColdFetch(t *testing.T) {
	q := &marketdatav1.Quote{Symbol: "ZZZZ", AskPrice: 10, BidPrice: 9}
	fake := &fakeMultiSource{
		quotes:  map[string]*marketdatav1.Quote{"ZZZZ": q},
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", fake)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	const n = 5
	results := make([]*marketdatav1.Quote, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out, err := svc.GetLatestQuotes(context.Background(), []string{"ZZZZ"})
			errs[i] = err
			if len(out) == 1 {
				results[i] = out[0]
			}
		}(i)
	}
	<-fake.started                    // the leader is inside the upstream fetch
	time.Sleep(25 * time.Millisecond) // let the other four park in singleflight.Do
	close(fake.release)               // let the fetch return
	wg.Wait()

	if fake.calls != 1 {
		t.Fatalf("expected exactly 1 upstream fetch under concurrency, got %d", fake.calls)
	}
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d error: %v", i, errs[i])
		}
		if results[i] == nil || results[i].Symbol != "ZZZZ" {
			t.Fatalf("caller %d got %v, want ZZZZ quote", i, results[i])
		}
	}
}

// TestGetLatestQuotes_OmitsMissingSymbol — @AC-4: a symbol the source can't serve is absent from
// the result (null-not-zero), never a fabricated zero-price Quote.
func TestGetLatestQuotes_OmitsMissingSymbol(t *testing.T) {
	fake := &fakeMultiSource{
		quotes: map[string]*marketdatav1.Quote{
			"AAPL": {Symbol: "AAPL", AskPrice: 190, BidPrice: 189},
		}, // NOQUOTE deliberately absent
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", fake)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	out, err := svc.GetLatestQuotes(context.Background(), []string{"AAPL", "NOQUOTE"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	bySym := map[string]*marketdatav1.Quote{}
	for _, qq := range out {
		bySym[qq.Symbol] = qq
	}
	if _, ok := bySym["AAPL"]; !ok {
		t.Fatalf("AAPL missing from batch result")
	}
	if _, ok := bySym["NOQUOTE"]; ok {
		t.Fatalf("NOQUOTE must be omitted (null-not-zero), got a Quote")
	}
	if len(out) != 1 {
		t.Fatalf("want exactly 1 quote, got %d", len(out))
	}
}

// ── feature 183: BatchGetBars (opportunities-latency-fix) ─────────────────────

// TestBatchGetBars_MultipleSymbols — @AC-2: batch returns bars for each requested symbol from
// the cold path (nil repo → all cold → fakeMultiSource.GetBarsMulti).
func TestBatchGetBars_MultipleSymbols(t *testing.T) {
	mkBar := func(sym string, ts int64) *marketdatav1.Bar {
		return &marketdatav1.Bar{Symbol: sym, Time: timestamppb.New(time.Unix(ts, 0)), Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 100}
	}
	barsSrc := &fakeBatchBarsSource{
		bars: map[string][]*marketdatav1.Bar{
			"AAPL": {mkBar("AAPL", 1000), mkBar("AAPL", 2000)},
			"MSFT": {mkBar("MSFT", 1000)},
			"GOOG": {mkBar("GOOG", 1000), mkBar("GOOG", 2000), mkBar("GOOG", 3000)},
		},
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", barsSrc)
	// nil repo forces all symbols cold → hits GetBarsMulti
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetBars(context.Background(), &marketdatav1.BatchGetBarsRequest{
		Symbols:   []string{"AAPL", "MSFT", "GOOG"},
		Timeframe: "1d", //nolint:staticcheck // SA1019: request still sets the deprecated string timeframe (322 deprecation window)
		Start:     timestamppb.New(time.Unix(0, 0)),
		End:       timestamppb.New(time.Unix(10000, 0)),
	})
	if err != nil {
		t.Fatalf("BatchGetBars: %v", err)
	}
	bySym := map[string]*marketdatav1.SymbolBars{}
	for _, sb := range resp.Results {
		bySym[sb.Symbol] = sb
	}
	if len(bySym) != 3 {
		t.Fatalf("expected 3 symbols in response, got %d: %v", len(bySym), resp.Results)
	}
	if len(bySym["AAPL"].Bars) != 2 {
		t.Errorf("AAPL: expected 2 bars, got %d", len(bySym["AAPL"].Bars))
	}
	if len(bySym["MSFT"].Bars) != 1 {
		t.Errorf("MSFT: expected 1 bar, got %d", len(bySym["MSFT"].Bars))
	}
	if len(bySym["GOOG"].Bars) != 3 {
		t.Errorf("GOOG: expected 3 bars, got %d", len(bySym["GOOG"].Bars))
	}
}

// TestBatchGetBars_OmitMissingSymbols — @AC-3: a symbol the source can't serve is absent from
// the response (omit-not-fabricate), never a zero-bar entry.
func TestBatchGetBars_OmitMissingSymbols(t *testing.T) {
	barsSrc := &fakeBatchBarsSource{
		bars: map[string][]*marketdatav1.Bar{
			"AAPL": {{Symbol: "AAPL", Time: timestamppb.New(time.Unix(1000, 0)), Close: 150}},
		}, // ZZZZ deliberately absent
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", barsSrc)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetBars(context.Background(), &marketdatav1.BatchGetBarsRequest{
		Symbols:   []string{"AAPL", "ZZZZ"},
		Timeframe: "1d", //nolint:staticcheck // SA1019: request still sets the deprecated string timeframe (322 deprecation window)
		Start:     timestamppb.New(time.Unix(0, 0)),
		End:       timestamppb.New(time.Unix(10000, 0)),
	})
	if err != nil {
		t.Fatalf("BatchGetBars: %v", err)
	}
	bySym := map[string]*marketdatav1.SymbolBars{}
	for _, sb := range resp.Results {
		bySym[sb.Symbol] = sb
	}
	if _, ok := bySym["AAPL"]; !ok {
		t.Fatal("AAPL must be present in response")
	}
	if _, ok := bySym["ZZZZ"]; ok {
		t.Fatal("ZZZZ must be omitted (omit-not-fabricate), got an entry")
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected exactly 1 SymbolBars entry, got %d", len(resp.Results))
	}
}

// TestBatchGetBars_RejectsNonDailyTimeframe — non-daily timeframe must return InvalidArgument.
func TestBatchGetBars_RejectsNonDailyTimeframe(t *testing.T) {
	reg := source.NewRegistry()
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	cases := map[string]*marketdatav1.BatchGetBarsRequest{
		"string_1h": {
			Symbols:   []string{"AAPL"},
			Timeframe: "1h", //nolint:staticcheck // SA1019: deliberately sends the deprecated string to prove it is still rejected (322)
		},
		"no_enum_no_string": {Symbols: []string{"AAPL"}},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.BatchGetBars(context.Background(), req)
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Fatalf("want InvalidArgument for non-daily timeframe, got %v (err=%v)", connect.CodeOf(err), err)
			}
		})
	}
}

// TestBatchGetBars_PrefersTimeframeEnum — @AC-3: BatchGetBarsRequest accepts timeframe_enum, which
// wins over the deprecated string.
func TestBatchGetBars_PrefersTimeframeEnum(t *testing.T) {
	barsSrc := &fakeBatchBarsSource{
		bars: map[string][]*marketdatav1.Bar{
			"AAPL": {{Symbol: "AAPL", Time: timestamppb.New(time.Unix(1000, 0)), Close: 150}},
		},
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", barsSrc)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	cases := map[string]*marketdatav1.BatchGetBarsRequest{
		"enum_only": {
			Symbols:       []string{"AAPL"},
			TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY,
			Start:         timestamppb.New(time.Unix(0, 0)),
			End:           timestamppb.New(time.Unix(10000, 0)),
		},
		"enum_wins_over_1h": {
			Symbols:       []string{"AAPL"},
			TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY,
			Timeframe:     "1h", //nolint:staticcheck // SA1019: deliberately sends the deprecated string to prove the enum wins (322)
			Start:         timestamppb.New(time.Unix(0, 0)),
			End:           timestamppb.New(time.Unix(10000, 0)),
		},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			resp, err := svc.BatchGetBars(context.Background(), req)
			if err != nil {
				t.Fatalf("BatchGetBars: %v", err)
			}
			if len(resp.Results) != 1 || len(resp.Results[0].Bars) != 1 {
				t.Fatalf("expected 1 symbol with 1 bar, got %v", resp.Results)
			}
		})
	}
}

// TestBatchGetBars_ClampsMaxBarsPerSymbol — the service-level cold path truncates bars to
// maxBarsPerSymbol. The repo-level 5000 clamp is enforced by QueryBarsBatch internally;
// here we verify the service truncation at the cold-path merge (line ~642).
func TestBatchGetBars_ClampsMaxBarsPerSymbol(t *testing.T) {
	// Generate 200 bars for AAPL; request maxBarsPerSymbol=50 to verify truncation.
	bars := make([]*marketdatav1.Bar, 200)
	for i := range bars {
		bars[i] = &marketdatav1.Bar{Symbol: "AAPL", Time: timestamppb.New(time.Unix(int64(i*86400), 0)), Close: float64(i)}
	}
	barsSrc := &fakeBatchBarsSource{
		bars: map[string][]*marketdatav1.Bar{"AAPL": bars},
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", barsSrc)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetBars(context.Background(), &marketdatav1.BatchGetBarsRequest{
		Symbols:          []string{"AAPL"},
		Timeframe:        "1d", //nolint:staticcheck // SA1019: request still sets the deprecated string timeframe (322 deprecation window)
		Start:            timestamppb.New(time.Unix(0, 0)),
		End:              timestamppb.New(time.Unix(int64(300*86400), 0)),
		MaxBarsPerSymbol: 50,
	})
	if err != nil {
		t.Fatalf("BatchGetBars: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 SymbolBars entry, got %d", len(resp.Results))
	}
	if got := int32(len(resp.Results[0].Bars)); got != 50 {
		t.Fatalf("expected bars truncated to maxBarsPerSymbol=50, got %d", got)
	}
}

// TestBatchGetBars_DefaultMaxBars — maxBarsPerSymbol=0 defaults to 500.
func TestBatchGetBars_DefaultMaxBars(t *testing.T) {
	bars := make([]*marketdatav1.Bar, 600)
	for i := range bars {
		bars[i] = &marketdatav1.Bar{Symbol: "AAPL", Time: timestamppb.New(time.Unix(int64(i*86400), 0)), Close: float64(i)}
	}
	barsSrc := &fakeBatchBarsSource{
		bars: map[string][]*marketdatav1.Bar{"AAPL": bars},
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", barsSrc)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetBars(context.Background(), &marketdatav1.BatchGetBarsRequest{
		Symbols:   []string{"AAPL"},
		Timeframe: "1d", //nolint:staticcheck // SA1019: request still sets the deprecated string timeframe (322 deprecation window)
		Start:     timestamppb.New(time.Unix(0, 0)),
		End:       timestamppb.New(time.Unix(int64(700*86400), 0)),
		// MaxBarsPerSymbol deliberately unset (0 → default 500)
	})
	if err != nil {
		t.Fatalf("BatchGetBars: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 SymbolBars entry, got %d", len(resp.Results))
	}
	if got := len(resp.Results[0].Bars); got != 500 {
		t.Fatalf("expected bars truncated to default maxBarsPerSymbol=500, got %d", got)
	}
}

// fakeBatchBarsSource implements source.DataSourceClient + source.MultiSymbolSource for batch
// bars tests. Returns only bars from the pre-seeded `bars` map; absent symbols are omitted.
type fakeBatchBarsSource struct {
	bars map[string][]*marketdatav1.Bar
}

func (f *fakeBatchBarsSource) GetBarsMulti(_ context.Context, symbols []string, _ string, _ time.Time, _ time.Time) (map[string][]*marketdatav1.Bar, error) {
	out := map[string][]*marketdatav1.Bar{}
	for _, s := range symbols {
		if b, ok := f.bars[s]; ok {
			out[s] = b
		}
	}
	return out, nil
}

func (*fakeBatchBarsSource) GetLatestQuotesMulti(context.Context, []string) (map[string]*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeBatchBarsSource) GetBars(context.Context, string, string, time.Time, time.Time) ([]*marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeBatchBarsSource) GetLatestQuote(context.Context, string) (*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeBatchBarsSource) ListAssets(context.Context, string) ([]*commonv1.Asset, error) {
	return nil, nil
}
func (*fakeBatchBarsSource) StreamBars(context.Context, []string, string) (<-chan *marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeBatchBarsSource) StreamQuotes(context.Context, []string) (<-chan *marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeBatchBarsSource) GetLatestTradesMulti(context.Context, []string) (map[string]*source.Trade, error) {
	return nil, nil
}

// ── feature 183: BatchGetLatestPrice (opportunities-latency-fix) ────────────────

// fakeBatchPriceSource implements source.DataSourceClient + source.MultiSymbolSource for
// BatchGetLatestPrice tests. Returns trades from the pre-seeded map; absent symbols are omitted.
type fakeBatchPriceSource struct {
	trades     map[string]*source.Trade
	multiErr   error           // returned with a nil map instead of trades
	multiBlock bool            // multi-fetch blocks until ctx is done
	multiGate  <-chan struct{} // multi-fetch blocks until closed (or ctx is done)
	perSymbol  func(ctx context.Context, symbol string) (float64, time.Time, error)
}

func (f *fakeBatchPriceSource) GetLatestTradesMulti(ctx context.Context, symbols []string) (map[string]*source.Trade, error) {
	if f.multiGate != nil {
		select {
		case <-f.multiGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.multiBlock {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.multiErr != nil {
		return nil, f.multiErr
	}
	out := make(map[string]*source.Trade, len(symbols))
	for _, s := range symbols {
		if t, ok := f.trades[s]; ok {
			out[s] = t
		}
	}
	return out, nil
}
func (f *fakeBatchPriceSource) GetLatestTrade(ctx context.Context, symbol string) (float64, time.Time, error) {
	if f.perSymbol != nil {
		return f.perSymbol(ctx, symbol)
	}
	if err := ctx.Err(); err != nil {
		return 0, time.Time{}, err
	}
	if t, ok := f.trades[symbol]; ok {
		return t.Price, t.TradeTime, nil
	}
	return 0, time.Time{}, fmt.Errorf("no trade for %s", symbol)
}
func (f *fakeBatchPriceSource) GetBarsMulti(context.Context, []string, string, time.Time, time.Time) (map[string][]*marketdatav1.Bar, error) {
	return nil, nil
}
func (f *fakeBatchPriceSource) GetLatestQuotesMulti(context.Context, []string) (map[string]*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeBatchPriceSource) GetBars(context.Context, string, string, time.Time, time.Time) ([]*marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeBatchPriceSource) GetLatestQuote(context.Context, string) (*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeBatchPriceSource) ListAssets(context.Context, string) ([]*commonv1.Asset, error) {
	return nil, nil
}
func (*fakeBatchPriceSource) StreamBars(context.Context, []string, string) (<-chan *marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeBatchPriceSource) StreamQuotes(context.Context, []string) (<-chan *marketdatav1.Quote, error) {
	return nil, nil
}

// fakeLatestTradeOnlySource implements source.DataSourceClient + source.LatestTradeSource but
// NOT source.MultiSymbolSource — used to verify the per-symbol fallback path in BatchGetLatestPrice.
type fakeLatestTradeOnlySource struct {
	trades map[string]*source.Trade
}

func (f *fakeLatestTradeOnlySource) GetLatestTrade(_ context.Context, symbol string) (float64, time.Time, error) {
	if t, ok := f.trades[symbol]; ok {
		return t.Price, t.TradeTime, nil
	}
	return 0, time.Time{}, fmt.Errorf("no trade for %s", symbol)
}
func (*fakeLatestTradeOnlySource) GetBars(context.Context, string, string, time.Time, time.Time) ([]*marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeLatestTradeOnlySource) GetLatestQuote(context.Context, string) (*marketdatav1.Quote, error) {
	return nil, nil
}
func (*fakeLatestTradeOnlySource) ListAssets(context.Context, string) ([]*commonv1.Asset, error) {
	return nil, nil
}
func (*fakeLatestTradeOnlySource) StreamBars(context.Context, []string, string) (<-chan *marketdatav1.Bar, error) {
	return nil, nil
}
func (*fakeLatestTradeOnlySource) StreamQuotes(context.Context, []string) (<-chan *marketdatav1.Quote, error) {
	return nil, nil
}

// TestBatchGetLatestPrice_MultipleSymbols — @AC-4: batch returns latest price + prev close
// for each requested symbol from the cold path (nil repo → no prev close, trades from source).
func TestBatchGetLatestPrice_MultipleSymbols(t *testing.T) {
	ts := time.Date(2025, 1, 15, 14, 30, 0, 0, time.UTC)
	priceSrc := &fakeBatchPriceSource{
		trades: map[string]*source.Trade{
			"AAPL": {Price: 185.50, TradeTime: ts},
			"MSFT": {Price: 420.10, TradeTime: ts},
		},
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", priceSrc)
	// nil repo → no prev close data, so only trades appear
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetLatestPrice(context.Background(), &marketdatav1.BatchGetLatestPriceRequest{
		Symbols: []string{"AAPL", "MSFT"},
	})
	if err != nil {
		t.Fatalf("BatchGetLatestPrice: %v", err)
	}
	bySym := map[string]*marketdatav1.LatestPrice{}
	for _, lp := range resp.Results {
		bySym[lp.Symbol] = lp
	}
	if len(bySym) != 2 {
		t.Fatalf("expected 2 results, got %d", len(bySym))
	}
	aaplLP := bySym["AAPL"]
	if aaplLP.LastPrice == nil || *aaplLP.LastPrice != 185.50 {
		t.Errorf("AAPL: want LastPrice=185.50, got %v", aaplLP.LastPrice)
	}
	msftLP := bySym["MSFT"]
	if msftLP.LastPrice == nil || *msftLP.LastPrice != 420.10 {
		t.Errorf("MSFT: want LastPrice=420.10, got %v", msftLP.LastPrice)
	}
	if aaplLP.Source != "alpaca" {
		t.Errorf("AAPL: want Source='alpaca', got %q", aaplLP.Source)
	}
}

// TestBatchGetLatestPrice_OmitMissingSymbols — @AC-5: a symbol the source can't serve is absent
// from the response (omit-not-fabricate, AC-11 pattern).
func TestBatchGetLatestPrice_OmitMissingSymbols(t *testing.T) {
	priceSrc := &fakeBatchPriceSource{
		trades: map[string]*source.Trade{
			"AAPL": {Price: 185.50, TradeTime: time.Now()},
		}, // ZZZZ deliberately absent
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", priceSrc)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetLatestPrice(context.Background(), &marketdatav1.BatchGetLatestPriceRequest{
		Symbols: []string{"AAPL", "ZZZZ"},
	})
	if err != nil {
		t.Fatalf("BatchGetLatestPrice: %v", err)
	}
	bySym := map[string]*marketdatav1.LatestPrice{}
	for _, lp := range resp.Results {
		bySym[lp.Symbol] = lp
	}
	if _, ok := bySym["AAPL"]; !ok {
		t.Fatal("AAPL must be present in response")
	}
	if _, ok := bySym["ZZZZ"]; ok {
		t.Fatal("ZZZZ must be omitted (omit-not-fabricate), got an entry")
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected exactly 1 LatestPrice entry, got %d", len(resp.Results))
	}
}

// TestBatchGetLatestPrice_FallbackWhenNotMultiSymbolSource — source implements only
// LatestTradeSource (not MultiSymbolSource); verify fallback to per-symbol GetLatestTrade.
func TestBatchGetLatestPrice_FallbackWhenNotMultiSymbolSource(t *testing.T) {
	ts := time.Date(2025, 1, 15, 15, 0, 0, 0, time.UTC)
	tradeOnly := &fakeLatestTradeOnlySource{
		trades: map[string]*source.Trade{
			"AAPL": {Price: 186.00, TradeTime: ts},
			"GOOG": {Price: 175.25, TradeTime: ts},
		},
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", tradeOnly)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetLatestPrice(context.Background(), &marketdatav1.BatchGetLatestPriceRequest{
		Symbols: []string{"AAPL", "GOOG"},
	})
	if err != nil {
		t.Fatalf("BatchGetLatestPrice: %v", err)
	}
	bySym := map[string]*marketdatav1.LatestPrice{}
	for _, lp := range resp.Results {
		bySym[lp.Symbol] = lp
	}
	if len(bySym) != 2 {
		t.Fatalf("expected 2 results from per-symbol fallback, got %d", len(bySym))
	}
	aaplLP := bySym["AAPL"]
	if aaplLP.LastPrice == nil || *aaplLP.LastPrice != 186.00 {
		t.Errorf("AAPL: want LastPrice=186.00, got %v", aaplLP.LastPrice)
	}
	googLP := bySym["GOOG"]
	if googLP.LastPrice == nil || *googLP.LastPrice != 175.25 {
		t.Errorf("GOOG: want LastPrice=175.25, got %v", googLP.LastPrice)
	}
}

// ── feature 227: BatchGetLatestPrice detached budget + dropped-error logs ────────

// recordingLogHandler keeps records of exactly one level. slog.SetDefault is process-global, so tests
// using it must not call t.Parallel().
type recordingLogHandler struct {
	level slog.Level
	mu    sync.Mutex
	recs  []recordedLog
}

type recordedLog struct {
	msg   string
	attrs map[string]string
	level slog.Level
}

func (h *recordingLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordingLogHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level != h.level {
		return nil
	}
	rec := recordedLog{msg: r.Message, attrs: map[string]string{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = fmt.Sprint(a.Value.Resolve().Any())
		return true
	})
	h.mu.Lock()
	h.recs = append(h.recs, rec)
	h.mu.Unlock()
	return nil
}
func (h *recordingLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordingLogHandler) WithGroup(string) slog.Handler      { return h }

func (h *recordingLogHandler) find(msg string) *recordedLog {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.recs {
		if h.recs[i].msg == msg {
			r := h.recs[i]
			return &r
		}
	}
	return nil
}

func (h *recordingLogHandler) count(msg string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for i := range h.recs {
		if h.recs[i].msg == msg {
			n++
		}
	}
	return n
}

func installLogRecorder(t *testing.T, level slog.Level) *recordingLogHandler {
	t.Helper()
	h := &recordingLogHandler{level: level}
	prev := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return h
}

func installWarnRecorder(t *testing.T) *recordingLogHandler {
	t.Helper()
	return installLogRecorder(t, slog.LevelWarn)
}

type fakeIntGetter map[string]int64

func (f fakeIntGetter) GetInt(key string, defaultVal int64) int64 {
	rejectPrefixed(key)
	if v, ok := f[key]; ok {
		return v
	}
	return defaultVal
}

type fakePrevCloseReader struct {
	closes  map[string]float64
	err     error
	once    sync.Once
	entered chan struct{} // closed on first call, when non-nil
}

func (f *fakePrevCloseReader) GetPreviousDailyCloseBatch(context.Context, []string, time.Time) (map[string]float64, error) {
	if f.entered != nil {
		f.once.Do(func() { close(f.entered) })
	}
	return f.closes, f.err
}

func budgetCfgMs(ms int64) fakeIntGetter {
	return fakeIntGetter{"price.batch_timeout_ms": ms}
}

// callBatchPriceGuarded fails the test instead of hanging when BatchGetLatestPrice never returns.
func callBatchPriceGuarded(t *testing.T, svc *MarketDataService, ctx context.Context, symbols []string) (map[string]*marketdatav1.LatestPrice, time.Duration) {
	t.Helper()
	type result struct {
		resp *marketdatav1.BatchGetLatestPriceResponse
		err  error
	}
	ch := make(chan result, 1)
	start := time.Now()
	go func() {
		resp, err := svc.BatchGetLatestPrice(ctx, &marketdatav1.BatchGetLatestPriceRequest{Symbols: symbols})
		ch <- result{resp, err}
	}()
	select {
	case r := <-ch:
		elapsed := time.Since(start)
		if r.err != nil {
			t.Fatalf("BatchGetLatestPrice: %v", r.err)
		}
		bySym := map[string]*marketdatav1.LatestPrice{}
		for _, lp := range r.resp.Results {
			bySym[lp.Symbol] = lp
		}
		return bySym, elapsed
	case <-time.After(5 * time.Second):
		t.Fatal("BatchGetLatestPrice did not return within the 5s hang guard")
		return nil, 0
	}
}

func newBatchPriceSvc(src source.DataSourceClient) *MarketDataService {
	reg := source.NewRegistry()
	if src != nil {
		reg.Register("alpaca", src)
	}
	return &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}
}

// TestBatchGetLatestPrice_AC3_LogsMultiFetchErrorAndFallsBack — @AC-3: the vendor error behind the
// per-symbol fallback is logged, and the fallback result is still served.
func TestBatchGetLatestPrice_AC3_LogsMultiFetchErrorAndFallsBack(t *testing.T) {
	rec := installWarnRecorder(t)
	svc := newBatchPriceSvc(&fakeBatchPriceSource{
		trades:   map[string]*source.Trade{"AAPL": {Price: 187.25, TradeTime: time.Now()}},
		multiErr: errors.New("alpaca: 503 service unavailable"),
	})

	bySym, _ := callBatchPriceGuarded(t, svc, context.Background(), []string{"AAPL"})

	r := rec.find("BatchGetLatestPrice: multi-symbol fetch failed; falling back to per-symbol")
	if r == nil {
		t.Fatalf("expected the multi-symbol fetch failure WARN, got %+v", rec.recs)
	}
	if r.attrs["symbols"] != "1" {
		t.Errorf("symbols attr = %q, want 1", r.attrs["symbols"])
	}
	if !strings.Contains(r.attrs["error"], "503") {
		t.Errorf("error attr = %q, want the vendor error", r.attrs["error"])
	}
	if lp := bySym["AAPL"]; lp == nil || lp.LastPrice == nil || *lp.LastPrice != 187.25 {
		t.Fatalf("expected the per-symbol fallback price for AAPL, got %v", lp)
	}
}

// TestBatchGetLatestPrice_StalledMultiFetchHonoursBudget — a multi-fetch that never answers is cut
// off by the budget; the symbol is omitted and the skipped fallback is logged.
func TestBatchGetLatestPrice_StalledMultiFetchHonoursBudget(t *testing.T) {
	rec := installWarnRecorder(t)
	svc := newBatchPriceSvc(&fakeBatchPriceSource{multiBlock: true})
	svc.budgetCfg = budgetCfgMs(50)

	bySym, elapsed := callBatchPriceGuarded(t, svc, context.Background(), []string{"AAPL"})

	if elapsed >= time.Second {
		t.Fatalf("returned after %v, want < 1s under a 50ms budget", elapsed)
	}
	if _, ok := bySym["AAPL"]; ok {
		t.Fatal("AAPL must be omitted when the budget expires (omit-not-fabricate)")
	}
	r := rec.find("BatchGetLatestPrice: budget exhausted by multi-symbol fetch; per-symbol fallback skipped")
	if r == nil {
		t.Fatalf("expected the budget-exhausted WARN, got %+v", rec.recs)
	}
	if r.attrs["budget_ms"] != "50" {
		t.Errorf("budget_ms attr = %q, want 50", r.attrs["budget_ms"])
	}
}

// TestBatchGetLatestPrice_FallbackIncompleteRecord — per-symbol failures plus a mid-loop budget
// expiry produce one aggregate record with the failed/fetched/skipped counts.
func TestBatchGetLatestPrice_FallbackIncompleteRecord(t *testing.T) {
	rec := installWarnRecorder(t)
	ts := time.Now()
	svc := newBatchPriceSvc(&fakeBatchPriceSource{
		multiErr: errors.New("multi down"),
		perSymbol: func(ctx context.Context, sym string) (float64, time.Time, error) {
			switch sym {
			case "AAA":
				return 0, time.Time{}, errors.New("boom")
			case "BBB":
				return 101, ts, nil
			case "CCC":
				select {
				case <-ctx.Done():
					return 0, time.Time{}, ctx.Err()
				case <-time.After(3 * time.Second):
					return 0, time.Time{}, errors.New("stalled")
				}
			default:
				return 102, ts, nil
			}
		},
	})
	svc.budgetCfg = budgetCfgMs(100)

	bySym, _ := callBatchPriceGuarded(t, svc, context.Background(), []string{"AAA", "BBB", "CCC", "DDD"})

	if _, ok := bySym["BBB"]; !ok {
		t.Error("BBB was fetched before the budget expired and must be served")
	}
	if _, ok := bySym["DDD"]; ok {
		t.Error("DDD comes after the budget expiry and must be skipped")
	}
	r := rec.find("BatchGetLatestPrice: per-symbol fallback incomplete")
	if r == nil {
		t.Fatalf("expected the per-symbol fallback incomplete WARN, got %+v", rec.recs)
	}
	want := map[string]string{"failed": "2", "fetched": "1", "skipped": "1", "total": "4", "sample_error": "boom"}
	for k, v := range want {
		if r.attrs[k] != v {
			t.Errorf("%s attr = %q, want %q", k, r.attrs[k], v)
		}
	}
}

// TestBatchGetLatestPrice_LogsSourceLookupFailure — an unresolvable source is logged, not dropped.
func TestBatchGetLatestPrice_LogsSourceLookupFailure(t *testing.T) {
	rec := installWarnRecorder(t)
	svc := newBatchPriceSvc(nil)

	bySym, _ := callBatchPriceGuarded(t, svc, context.Background(), []string{"AAPL"})

	if len(bySym) != 0 {
		t.Fatalf("expected no results without a source, got %d", len(bySym))
	}
	r := rec.find("BatchGetLatestPrice: source lookup failed")
	if r == nil {
		t.Fatalf("expected the source lookup WARN, got %+v", rec.recs)
	}
	if r.attrs["symbols"] != "1" {
		t.Errorf("symbols attr = %q, want 1", r.attrs["symbols"])
	}
}

// TestBatchGetLatestPrice_LogsPrevCloseFailure — a failed previous-close read is logged and the
// trade is still served.
func TestBatchGetLatestPrice_LogsPrevCloseFailure(t *testing.T) {
	rec := installWarnRecorder(t)
	svc := newBatchPriceSvc(&fakeBatchPriceSource{
		trades: map[string]*source.Trade{"AAPL": {Price: 190, TradeTime: time.Now()}},
	})
	svc.prevClose = &fakePrevCloseReader{err: errors.New("db: too many connections")}

	bySym, _ := callBatchPriceGuarded(t, svc, context.Background(), []string{"AAPL"})

	if r := rec.find("BatchGetLatestPrice: previous-close lookup failed"); r == nil {
		t.Fatalf("expected the previous-close WARN, got %+v", rec.recs)
	}
	lp := bySym["AAPL"]
	if lp == nil || lp.LastPrice == nil || *lp.LastPrice != 190 {
		t.Fatalf("the trade must still be served, got %v", lp)
	}
	if lp.PrevClose != nil {
		t.Errorf("prev_close must be omitted on a failed lookup, got %v", *lp.PrevClose)
	}
}

// TestBatchGetLatestPrice_PrevCloseRunsConcurrently — G10: the trade fetch waits for the
// previous-close read to start, so a sequential implementation stalls until the budget expires.
func TestBatchGetLatestPrice_PrevCloseRunsConcurrently(t *testing.T) {
	entered := make(chan struct{})
	svc := newBatchPriceSvc(&fakeBatchPriceSource{
		trades:    map[string]*source.Trade{"AAPL": {Price: 191, TradeTime: time.Now()}},
		multiGate: entered,
	})
	svc.prevClose = &fakePrevCloseReader{closes: map[string]float64{"AAPL": 188}, entered: entered}
	svc.budgetCfg = budgetCfgMs(1000)

	bySym, _ := callBatchPriceGuarded(t, svc, context.Background(), []string{"AAPL"})

	lp := bySym["AAPL"]
	if lp == nil || lp.LastPrice == nil || *lp.LastPrice != 191 {
		t.Fatalf("last_price must be present, got %v", lp)
	}
	if lp.PrevClose == nil || *lp.PrevClose != 188 {
		t.Fatalf("prev_close must be present, got %v", lp.PrevClose)
	}
}

// TestBatchGetLatestPrice_DetachedFromCallerCancel — the shared fetch runs on a context detached
// from the first caller, so an already-cancelled caller still gets results.
func TestBatchGetLatestPrice_DetachedFromCallerCancel(t *testing.T) {
	svc := newBatchPriceSvc(&fakeBatchPriceSource{
		trades: map[string]*source.Trade{"AAPL": {Price: 192, TradeTime: time.Now()}},
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	bySym, _ := callBatchPriceGuarded(t, svc, ctx, []string{"AAPL"})

	if lp := bySym["AAPL"]; lp == nil || lp.LastPrice == nil || *lp.LastPrice != 192 {
		t.Fatalf("a cancelled caller must still receive the detached fetch's result, got %v", lp)
	}
}

func TestResolveBatchPriceBudget(t *testing.T) {
	cases := []struct {
		name string
		cfg  intGetter
		want time.Duration
	}{
		{"nil config", nil, 2500 * time.Millisecond},
		{"unset key", fakeIntGetter{}, 2500 * time.Millisecond},
		{"zero", budgetCfgMs(0), 2500 * time.Millisecond},
		{"negative", budgetCfgMs(-5), 2500 * time.Millisecond},
		{"explicit", budgetCfgMs(50), 50 * time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveBatchPriceBudget(tc.cfg); got != tc.want {
				t.Fatalf("resolveBatchPriceBudget = %v, want %v", got, tc.want)
			}
		})
	}
}

// --- feature 198: historical point-in-time fundamentals ---

type fakeHistRepo struct {
	queryRows []source.HistoricalFundamentalsPeriod
	inserted  []source.HistoricalFundamentalsPeriod
	closeAt   *float64
	nextToken string // token the stub returns (pagination pass-through assertion)
	// captured from the last QueryHistoricalFundamentals call (page-param pass-through assertion)
	gotPageSize  int
	gotPageToken string
	dividends    []source.CashDividend                // in-memory dividend store (feature 211)
	latest       *source.HistoricalFundamentalsPeriod // returned by LatestHistoricalFundamental (feature 211 snapshot dispatch)

	latestBy map[string]*source.HistoricalFundamentalsPeriod // when non-nil, overrides latest per symbol (feature 215)
}

func (r *fakeHistRepo) ListHistoricalRows(_ context.Context, _ string) ([]source.HistoricalPriceState, error) {
	return nil, nil
}

func (r *fakeHistRepo) ReplaceHistoricalFundamentals(_ context.Context, _ string, _ []source.HistoricalPriceState, inserts []source.HistoricalFundamentalsPeriod) error {
	r.inserted = append(r.inserted, inserts...)
	return nil
}

// QueryHistoricalFundamentals returns the preset rows UNFILTERED — the service's own filterAsOf is
// the no-look-ahead guard under test (AC-3), so the stub must not pre-filter. It records the page
// args so a test can assert the handler's extraction/defaulting, and echoes a preset nextToken.
func (r *fakeHistRepo) QueryHistoricalFundamentals(_ context.Context, _ string, _, _, _ time.Time, _ []string, pageSize int, pageToken string) ([]source.HistoricalFundamentalsPeriod, string, error) {
	r.gotPageSize = pageSize
	r.gotPageToken = pageToken
	return r.queryRows, r.nextToken, nil
}

func (r *fakeHistRepo) CloseAt(_ context.Context, _ string, _, _ time.Time) (*float64, error) {
	return r.closeAt, nil
}

func (r *fakeHistRepo) UpsertDividends(_ context.Context, divs []source.CashDividend) error {
	r.dividends = append(r.dividends, divs...)
	return nil
}

// SumDividendsInWindow replicates the repo SQL semantics (ex_date <= asOf AND ex_date >= windowStart)
// so the service's no-look-ahead + window logic is exercised without a DB.
func (r *fakeHistRepo) SumDividendsInWindow(_ context.Context, symbol string, asOf, windowStart time.Time) (float64, bool, error) {
	var sum float64
	var any bool
	for _, d := range r.dividends {
		if d.Symbol != symbol {
			continue
		}
		any = true
		if !d.ExDate.After(asOf) && !d.ExDate.Before(windowStart) {
			sum += d.CashAmount
		}
	}
	return sum, any, nil
}

func (r *fakeHistRepo) LatestHistoricalFundamental(_ context.Context, symbol string, _ time.Time) (*source.HistoricalFundamentalsPeriod, error) {
	if r.latestBy != nil {
		return r.latestBy[symbol], nil
	}
	return r.latest, nil
}

func (r *fakeHistRepo) UpdateHistoricalPriceJoin(_ context.Context, _, _, _ string, _, _, _, _, _ *float64) error {
	return nil
}

type fakeHistSource struct {
	periods []source.HistoricalFundamentalsPeriod
	err     error
}

func (s *fakeHistSource) FetchHistorical(_ context.Context, symbol string, _, _ time.Time, _ []string) ([]source.HistoricalFundamentalsPeriod, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make([]source.HistoricalFundamentalsPeriod, len(s.periods))
	copy(out, s.periods)
	for i := range out {
		out[i].Symbol = symbol
	}
	return out, nil
}

type fakeEnricher struct{ calls int }

func (e *fakeEnricher) Enrich(_ context.Context, p *source.HistoricalFundamentalsPeriod) error {
	e.calls++
	v := 3.5
	p.PBRatio = &v // an FMP-only ratio EDGAR cannot supply
	return nil
}

func hfDate(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// AC-3: the as-of read hides a filing until the trading day AFTER it was filed (T+1 = filed_date < as_of).
func TestGetHistoricalFundamentals_TPlus1_AC3(t *testing.T) {
	filed := hfDate(2020, 1, 29)
	row := source.HistoricalFundamentalsPeriod{
		Symbol: "AAPL", FiscalPeriod: "Q1-2020", PeriodType: "quarterly",
		PeriodEnd: hfDate(2019, 12, 28), FiledDate: filed, Source: "edgar",
	}
	svc := &MarketDataService{histRepo: &fakeHistRepo{queryRows: []source.HistoricalFundamentalsPeriod{row}}}

	call := func(asOf time.Time) int {
		resp, err := svc.GetHistoricalFundamentals(context.Background(), &marketdatav1.GetHistoricalFundamentalsRequest{
			Symbol: "AAPL", AsOfDate: timestamppb.New(asOf),
		})
		if err != nil {
			t.Fatalf("GetHistoricalFundamentals(as-of %s): %v", asOf.Format("2006-01-02"), err)
		}
		return len(resp.GetPeriods())
	}

	if n := call(hfDate(2020, 1, 15)); n != 0 {
		t.Errorf("as-of 2020-01-15: got %d periods, want 0 (before filing)", n)
	}
	if n := call(hfDate(2020, 1, 29)); n != 0 {
		t.Errorf("as-of 2020-01-29 (== filed_date): got %d periods, want 0 (T+1 is strict <)", n)
	}
	resp, err := svc.GetHistoricalFundamentals(context.Background(), &marketdatav1.GetHistoricalFundamentalsRequest{
		Symbol: "AAPL", AsOfDate: timestamppb.New(hfDate(2020, 1, 30)),
	})
	if err != nil {
		t.Fatalf("as-of 2020-01-30: %v", err)
	}
	if len(resp.GetPeriods()) != 1 {
		t.Fatalf("as-of 2020-01-30: got %d periods, want 1", len(resp.GetPeriods()))
	}
	if got := resp.GetPeriods()[0].GetFiledDate().AsTime().Format("2006-01-02"); got != "2020-01-29" {
		t.Errorf("returned filed_date = %s, want 2020-01-29", got)
	}
}

// Step 3 pass-through: the handler extracts page_size/page_token from req.Page (defaulting page_size
// to 50 when Page is nil or page_size is 0) and surfaces the repo's nextToken in Pagination. Feature 204.
func TestGetHistoricalFundamentals_PagePassThrough(t *testing.T) {
	row := source.HistoricalFundamentalsPeriod{
		Symbol: "AAPL", FiscalPeriod: "Q1-2020", PeriodType: "quarterly",
		PeriodEnd: hfDate(2019, 12, 28), FiledDate: hfDate(2020, 1, 29), Source: "edgar",
	}

	// Explicit page: args forwarded verbatim, returned token surfaced in Pagination.
	repo := &fakeHistRepo{queryRows: []source.HistoricalFundamentalsPeriod{row}, nextToken: "2019-12-28T00:00:00Z|Q1-2020"}
	svc := &MarketDataService{histRepo: repo}
	resp, err := svc.GetHistoricalFundamentals(context.Background(), &marketdatav1.GetHistoricalFundamentalsRequest{
		Symbol: "AAPL", Page: &commonv1.PageRequest{PageSize: 10, PageToken: "cursor-in"},
	})
	if err != nil {
		t.Fatalf("GetHistoricalFundamentals: %v", err)
	}
	if repo.gotPageSize != 10 || repo.gotPageToken != "cursor-in" {
		t.Errorf("repo received pageSize=%d pageToken=%q, want 10/\"cursor-in\"", repo.gotPageSize, repo.gotPageToken)
	}
	if got := resp.GetPagination().GetNextPageToken(); got != "2019-12-28T00:00:00Z|Q1-2020" {
		t.Errorf("Pagination.NextPageToken = %q, want the repo token", got)
	}

	// No Page → default page size 50, empty token.
	repo2 := &fakeHistRepo{queryRows: []source.HistoricalFundamentalsPeriod{row}}
	svc2 := &MarketDataService{histRepo: repo2}
	if _, err := svc2.GetHistoricalFundamentals(context.Background(), &marketdatav1.GetHistoricalFundamentalsRequest{Symbol: "AAPL"}); err != nil {
		t.Fatalf("GetHistoricalFundamentals (no page): %v", err)
	}
	if repo2.gotPageSize != 50 || repo2.gotPageToken != "" {
		t.Errorf("default page: repo received pageSize=%d pageToken=%q, want 50/\"\"", repo2.gotPageSize, repo2.gotPageToken)
	}
}

// fakeBudget is a fixed shared-FMP-budget snapshot (feature 217).
type fakeBudget struct{ used, cap int }

func (b fakeBudget) BudgetSnapshot() (int, int) { return b.used, b.cap }

// AC-5: at the FMP daily cap, ratio enrichment is skipped but the EDGAR statement row still persists
// (source "edgar", FMP-only ratio null) — degraded, not failed.
func TestBackfillFundamentals_CapDegrade_AC5(t *testing.T) {
	base := source.HistoricalFundamentalsPeriod{
		FiscalPeriod: "Q1-2020", PeriodType: "quarterly",
		PeriodEnd: hfDate(2019, 12, 28), FiledDate: hfDate(2020, 1, 29),
		Source: "edgar", ExtraMetrics: map[string]float64{},
	}
	// cap = 0 → enrichmentUnderCap() is always false (at cap from the first period).
	atCapCfg := &fakeCfg{
		bools: map[string]bool{
			"fundamentals.history.enabled":                  true,
			"fundamentals.history.ratio_enrichment.enabled": true,
		},
		ints: map[string]int64{"fmp.daily_request_cap": 0, "fundamentals.history.backfill.max_lookback_years": 100},
	}
	repo := &fakeHistRepo{}
	enr := &fakeEnricher{}
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{base}},
		histRepo:         repo, ratioEnricher: enr, fundCfg: atCapCfg,
		fmpBudget: fakeBudget{used: 0, cap: 0},
	}
	resp, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}})
	if err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	if resp.GetPeriodsWritten() != 1 {
		t.Fatalf("periods_written = %d, want 1 (edgar row persisted despite cap)", resp.GetPeriodsWritten())
	}
	if enr.calls != 0 {
		t.Errorf("enricher called %d times, want 0 (cap reached → enrichment skipped)", enr.calls)
	}
	if len(repo.inserted) != 1 || repo.inserted[0].Source != "edgar" {
		t.Fatalf("inserted source = %v, want one row source=edgar", repo.inserted)
	}
	if repo.inserted[0].PBRatio != nil {
		t.Errorf("pb_ratio = %v, want nil (FMP-only field, enrichment skipped)", *repo.inserted[0].PBRatio)
	}

	// Under cap → enrichment runs and tags the row edgar+fmp.
	underCapCfg := &fakeCfg{
		bools: atCapCfg.bools,
		ints:  map[string]int64{"fmp.daily_request_cap": 250, "fundamentals.history.backfill.max_lookback_years": 100},
	}
	repo2 := &fakeHistRepo{}
	enr2 := &fakeEnricher{}
	svc2 := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{base}},
		histRepo:         repo2, ratioEnricher: enr2, fundCfg: underCapCfg,
		fmpBudget: fakeBudget{used: 0, cap: 250},
	}
	if _, err := svc2.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}}); err != nil {
		t.Fatalf("BackfillFundamentals (under cap): %v", err)
	}
	if enr2.calls != 1 {
		t.Errorf("enricher called %d times, want 1 (under cap)", enr2.calls)
	}
	if len(repo2.inserted) != 1 || repo2.inserted[0].Source != "edgar+fmp" {
		t.Errorf("inserted source = %v, want edgar+fmp", repo2.inserted)
	}
}

// --- feature 211: currency-consistent PIT P/B + P/E, no look-ahead (@AC-4) ---

type fakeHistRepo211 struct {
	closeVal   *float64
	queriedFor []time.Time
	sinceFor   []time.Time
}

func (r *fakeHistRepo211) ListHistoricalRows(_ context.Context, _ string) ([]source.HistoricalPriceState, error) {
	return nil, nil
}
func (r *fakeHistRepo211) ReplaceHistoricalFundamentals(_ context.Context, _ string, _ []source.HistoricalPriceState, _ []source.HistoricalFundamentalsPeriod) error {
	return nil
}
func (r *fakeHistRepo211) QueryHistoricalFundamentals(_ context.Context, _ string, _, _, _ time.Time, _ []string, _ int, _ string) ([]source.HistoricalFundamentalsPeriod, string, error) {
	return nil, "", nil
}
func (r *fakeHistRepo211) CloseAt(_ context.Context, _ string, date, since time.Time) (*float64, error) {
	r.queriedFor = append(r.queriedFor, date)
	r.sinceFor = append(r.sinceFor, since)
	return r.closeVal, nil
}
func (r *fakeHistRepo211) UpsertDividends(_ context.Context, _ []source.CashDividend) error {
	return nil
}
func (r *fakeHistRepo211) SumDividendsInWindow(_ context.Context, _ string, _, _ time.Time) (float64, bool, error) {
	return 0, false, nil
}
func (r *fakeHistRepo211) LatestHistoricalFundamental(_ context.Context, _ string, _ time.Time) (*source.HistoricalFundamentalsPeriod, error) {
	return nil, nil
}

func (r *fakeHistRepo211) UpdateHistoricalPriceJoin(_ context.Context, _, _, _ string, _, _, _, _, _ *float64) error {
	return nil
}

type fakeDividendSrc struct {
	divs []source.CashDividend
	err  error
}

func (s *fakeDividendSrc) GetCashDividends(_ context.Context, _ string, _, _ time.Time) ([]source.CashDividend, error) {
	return s.divs, s.err
}

func TestPriceJoin_PBRatioUSDEquity_NoLookAhead_AC4_feature211(t *testing.T) {
	repo := &fakeHistRepo211{closeVal: f64p(80.0)}
	svc := &MarketDataService{histRepo: repo}
	filed := time.Date(2025, 6, 26, 0, 0, 0, 0, time.UTC)
	p := &source.HistoricalFundamentalsPeriod{
		Symbol: "BABA", PeriodType: "annual", Currency: "CNY", FiledDate: filed,
		SharesOutstanding: f64p(2_400_000_000),
		ExtraMetrics:      map[string]float64{"stockholders_equity": 1_060_886e6, "stockholders_equity_usd": 153_796e6},
	}
	var q []float64
	svc.priceJoin(context.Background(), p, &q)
	if p.PBRatio == nil {
		t.Fatalf("pb_ratio nil, want set from USD equity")
	}
	wantPB := (80.0 * 2_400_000_000) / 153_796e6 // USD market_cap / USD equity
	if got := *p.PBRatio; got < wantPB*0.999 || got > wantPB*1.001 {
		t.Errorf("pb_ratio = %v, want ~%v (single-currency USD)", got, wantPB)
	}
	if len(repo.queriedFor) != 1 || !repo.queriedFor[0].Equal(filed) {
		t.Errorf("CloseAt queried %v, want only filed_date %v (no look-ahead)", repo.queriedFor, filed)
	}
	if want := filed.Add(-recentBarsMinLookback); len(repo.sinceFor) != 1 || !repo.sinceFor[0].Equal(want) {
		t.Errorf("CloseAt lower bound %v, want filed_date-14d %v (bounded chunk scan)", repo.sinceFor, want)
	}
}

func TestPriceJoin_PBNilWhenNoUSDEquity_feature211(t *testing.T) {
	repo := &fakeHistRepo211{closeVal: f64p(80.0)}
	svc := &MarketDataService{histRepo: repo}
	p := &source.HistoricalFundamentalsPeriod{
		Symbol: "BABA", PeriodType: "annual", Currency: "CNY", FiledDate: time.Now(),
		SharesOutstanding: f64p(2_400_000_000),
		ExtraMetrics:      map[string]float64{"stockholders_equity": 1_060_886e6}, // native CNY only, no USD fact
	}
	var q []float64
	svc.priceJoin(context.Background(), p, &q)
	if p.PBRatio != nil {
		t.Errorf("pb_ratio = %v, want nil (non-USD filer, no USD equity → no FX)", *p.PBRatio)
	}
}

func TestPriceJoin_PECurrencyRule_feature211(t *testing.T) {
	// USD filer: USD close / USD native EPS → P/E set.
	repoU := &fakeHistRepo211{closeVal: f64p(100.0)}
	svcU := &MarketDataService{histRepo: repoU}
	pu := &source.HistoricalFundamentalsPeriod{Symbol: "AAPL", PeriodType: "annual", Currency: "USD", FiledDate: time.Now(), EPS: f64p(5.0), ExtraMetrics: map[string]float64{}}
	var qu []float64
	svcU.priceJoin(context.Background(), pu, &qu)
	if pu.PERatio == nil || *pu.PERatio < 19.99 || *pu.PERatio > 20.01 {
		t.Errorf("USD P/E = %v, want ~20 (100/5)", pu.PERatio)
	}
	// Non-USD filer: no USD EPS fact → P/E nil (no cross-currency divide).
	repoC := &fakeHistRepo211{closeVal: f64p(100.0)}
	svcC := &MarketDataService{histRepo: repoC}
	pc := &source.HistoricalFundamentalsPeriod{Symbol: "BABA", PeriodType: "annual", Currency: "CNY", FiledDate: time.Now(), EPS: f64p(5.0), ExtraMetrics: map[string]float64{}}
	var qc []float64
	svcC.priceJoin(context.Background(), pc, &qc)
	if pc.PERatio != nil {
		t.Errorf("non-USD P/E = %v, want nil (no USD eps)", *pc.PERatio)
	}
}

// --- feature 211: PIT T12M dividend yield (@AC-5) + 0-vs-missing + feed-fallback ---

func dividendYieldSvc(divSrc *fakeDividendSrc, dividendsEnabled bool) (*MarketDataService, *fakeHistRepo) {
	period := source.HistoricalFundamentalsPeriod{
		FiscalPeriod: "FY2024", PeriodType: "annual",
		PeriodEnd: hfDate(2025, 3, 31), FiledDate: hfDate(2025, 6, 26),
		SharesOutstanding: f64p(1_000_000), Source: "edgar", ExtraMetrics: map[string]float64{},
	}
	repo := &fakeHistRepo{closeAt: f64p(100.0)} // price-at-filing = 100
	cfg := &fakeCfg{
		bools: map[string]bool{
			"fundamentals.history.enabled": true,
			"dividends.enabled":            dividendsEnabled,
		},
		// 3yr lookback so divFetchStart (≈2023-09) precedes the T12M window start (2024-06-26)
		// — ensures the coverage guard does not fire for this test period.
		ints: map[string]int64{"dividends.backfill_lookback_years": 3, "fundamentals.history.backfill.max_lookback_years": 100},
	}
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{period}},
		histRepo:         repo, dividendSrc: divSrc, fundCfg: cfg,
	}
	return svc, repo
}

// @AC-5: T12M yield sums only dividends with ex_date in [filed-365d, filed]; a post-filing payment
// is excluded (no look-ahead, FR-7).
func TestBackfillFundamentals_DividendYieldT12M_AC5_feature211(t *testing.T) {
	div := &fakeDividendSrc{divs: []source.CashDividend{
		{Symbol: "AAPL", ExDate: hfDate(2024, 8, 1), CashAmount: 0.5, Currency: "USD"},
		{Symbol: "AAPL", ExDate: hfDate(2025, 2, 1), CashAmount: 0.5, Currency: "USD"},
		{Symbol: "AAPL", ExDate: hfDate(2025, 8, 15), CashAmount: 0.5, Currency: "USD"}, // post-filing → excluded
	}}
	svc, repo := dividendYieldSvc(div, true)
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	if len(repo.inserted) != 1 {
		t.Fatalf("inserted %d rows, want 1", len(repo.inserted))
	}
	got := repo.inserted[0].DividendYield
	if got == nil {
		t.Fatalf("dividend_yield nil, want 0.01")
	}
	if *got < 0.0099 || *got > 0.0101 {
		t.Errorf("dividend_yield = %v, want 0.01 ((0.5+0.5)/100; 2025-08-15 post-filing excluded)", *got)
	}
}

// A payer whose only dividend is out-of-window → yield 0 (feed had rows), never missing.
func TestBackfillFundamentals_DividendYieldZeroWhenNoneInWindow_feature211(t *testing.T) {
	div := &fakeDividendSrc{divs: []source.CashDividend{
		{Symbol: "AAPL", ExDate: hfDate(2025, 8, 15), CashAmount: 0.5, Currency: "USD"}, // only post-filing
	}}
	svc, repo := dividendYieldSvc(div, true)
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	got := repo.inserted[0].DividendYield
	if got == nil || *got != 0 {
		t.Errorf("dividend_yield = %v, want 0 (feed had rows, none in window)", got)
	}
}

// Feed unavailable/unentitled (error) → yield missing (nil), never a fabricated 0 (fallback + audit).
func TestBackfillFundamentals_DividendYieldMissingWhenFeedUnavailable_feature211(t *testing.T) {
	div := &fakeDividendSrc{err: fmt.Errorf("alpaca corporate-actions 403: unentitled")}
	svc, repo := dividendYieldSvc(div, true)
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	if repo.inserted[0].DividendYield != nil {
		t.Errorf("dividend_yield = %v, want nil (feed unavailable → missing, no fabricated 0)", *repo.inserted[0].DividendYield)
	}
}

// Dividends disabled → yield missing (nil), no feed call consequence.
func TestBackfillFundamentals_DividendYieldMissingWhenDisabled_feature211(t *testing.T) {
	div := &fakeDividendSrc{divs: []source.CashDividend{{Symbol: "AAPL", ExDate: hfDate(2025, 2, 1), CashAmount: 0.5}}}
	svc, repo := dividendYieldSvc(div, false) // dividends.enabled = false
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	if repo.inserted[0].DividendYield != nil {
		t.Errorf("dividend_yield = %v, want nil (disabled)", *repo.inserted[0].DividendYield)
	}
}

// ── feature 211: EDGAR-canonical snapshot dispatch + disable-safety + parity (@AC-6, @AC-7) ──────

// edgarSnapshotSvc wires a service for the snapshot_source=edgar path: a fake fundamentals cache
// (fundRepo), a fake historical store returning `latest` (histRepo), a registry serving `quote` for
// the live-price join, and the vendor source for the @AC-7 fallback. cfg is supplied per test so the
// zero-value getters exercise the real defaults (edgar.enabled true-by-default trap, FR-8).
func edgarSnapshotSvc(latest *source.HistoricalFundamentalsPeriod, quote *marketdatav1.Quote, cfg *fakeCfg, vendorSrc source.FundamentalsSource, vendorProvider string) (*MarketDataService, *fakeFundRepo) {
	fundRepo := newFakeFundRepo()
	q := map[string]*marketdatav1.Quote{}
	if quote != nil {
		q[quote.Symbol] = quote
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", &fakeMultiSource{quotes: q})
	svc := &MarketDataService{
		registry:     reg,
		warmSymbols:  warmSetAt(time.Now()),
		fundRepo:     fundRepo,
		histRepo:     &fakeHistRepo{latest: latest},
		fundCfg:      cfg,
		fundamentals: vendorSrc,
		fundProvider: staticProvider(vendorProvider),
		notify:       &fakeNotify{},
	}
	return svc, fundRepo
}

func babaEdgarPeriod() *source.HistoricalFundamentalsPeriod {
	return &source.HistoricalFundamentalsPeriod{
		Symbol: "BABA", FiscalPeriod: "FY2026", PeriodType: "annual",
		PeriodEnd: hfDate(2026, 3, 31), FiledDate: hfDate(2026, 7, 1),
		DebtToEquity: f64p(0.053), PBRatio: f64p(2.1), MarketCap: f64p(200e9),
		Price: f64p(70), Currency: "USD", Source: "edgar",
		ExtraMetrics: map[string]float64{"total_debt": 8098e6, "stockholders_equity_usd": 153796e6},
	}
}

// @AC-6 + FR-8: with snapshot_source=edgar and BOTH vendors off, the snapshot is derived from the
// latest EDGAR period (same financial-debt D/E + P/B + currency as the stored period) overlaid with a
// LIVE price, Source=="edgar", and fundamentals are STILL served (no fallthrough to disabled/empty).
// edgar.enabled is deliberately unset here to prove the explicit true default (zero-value trap).
func TestGetFundamentals_EdgarSnapshot_AC6_FR8_feature211(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		bools:   map[string]bool{"finnhub.enabled": false, "fmp.enabled": false},
		ints:    map[string]int64{"edgar.cache_ttl_hours": 24},
	}
	svc, _ := edgarSnapshotSvc(babaEdgarPeriod(), &marketdatav1.Quote{Symbol: "BABA", AskPrice: 101, BidPrice: 99}, cfg, nil, "finnhub")

	f, err := svc.GetFundamentals(context.Background(), "BABA")
	if err != nil {
		t.Fatalf("GetFundamentals(edgar): %v", err)
	}
	if f == nil {
		t.Fatal("edgar snapshot nil with both vendors off — FR-8 fallthrough regression")
	}
	if f.Source != "edgar" {
		t.Errorf("Source = %q, want \"edgar\"", f.Source)
	}
	if f.DebtToEquity < 0.0529 || f.DebtToEquity > 0.0531 {
		t.Errorf("debt_to_equity = %v, want ~0.053 (same financial-debt convention as stored period, @AC-6)", f.DebtToEquity)
	}
	if f.PbRatio < 2.099 || f.PbRatio > 2.101 {
		t.Errorf("pb_ratio = %v, want ~2.1 (stored, currency-consistent)", f.PbRatio)
	}
	if f.Currency != "USD" {
		t.Errorf("currency = %q, want USD", f.Currency)
	}
	if f.Price < 99.99 || f.Price > 100.01 {
		t.Errorf("price = %v, want ~100 (LIVE mid, not the stored 70)", f.Price)
	}
}

// C-10(b) parity: GetFundamentals and GetFundamentalsMulti return the identical snapshot for a symbol
// under snapshot_source=edgar (both dispatch the same builder).
func TestGetFundamentals_EdgarParity_C10b_feature211(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		bools:   map[string]bool{"edgar.enabled": true},
	}
	svc, _ := edgarSnapshotSvc(babaEdgarPeriod(), &marketdatav1.Quote{Symbol: "BABA", AskPrice: 101, BidPrice: 99}, cfg, nil, "finnhub")

	single, err := svc.GetFundamentals(context.Background(), "BABA")
	if err != nil {
		t.Fatalf("single: %v", err)
	}
	multi, err := svc.GetFundamentalsMulti(context.Background(), []string{"BABA"})
	if err != nil {
		t.Fatalf("multi: %v", err)
	}
	if len(multi) != 1 {
		t.Fatalf("multi returned %d, want 1", len(multi))
	}
	m := multi[0]
	if m.Source != single.Source || m.DebtToEquity != single.DebtToEquity || m.PbRatio != single.PbRatio || m.Price != single.Price || m.Currency != single.Currency {
		t.Errorf("parity break: single=%+v multi=%+v", single, m)
	}
}

// @AC-7: a symbol with ZERO stored EDGAR periods under snapshot_source=edgar, with a vendor enabled,
// falls back to the vendor and the row is marked with the VENDOR name (not "edgar").
func TestGetFundamentals_EdgarFallbackToVendor_AC7_feature211(t *testing.T) {
	cfg := enabledCfg("finnhub") // seeds finnhub.enabled + quota/cache keys
	cfg.strings = map[string]string{"fundamentals.snapshot_source": "edgar"}
	cfg.bools["edgar.enabled"] = true
	cfg.bools["fmp.enabled"] = false
	vendor := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(50)}} // Source empty → toProto uses provider name
	svc, _ := edgarSnapshotSvc(nil, nil, cfg, vendor, "finnhub")

	f, err := svc.GetFundamentals(context.Background(), "NOSEC")
	if err != nil {
		t.Fatalf("GetFundamentals(fallback): %v", err)
	}
	if f == nil || f.Source != "finnhub" {
		t.Fatalf("Source = %v, want \"finnhub\" (vendor fallback, not edgar)", f)
	}
	if vendor.calls != 1 {
		t.Errorf("vendor fetch calls = %d, want 1 (fallback took the vendor)", vendor.calls)
	}
}

// Kill switch: edgar.enabled=false under snapshot_source=edgar → FailedPrecondition (deliberate all-off).
func TestGetFundamentals_EdgarKillSwitch_feature211(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		bools:   map[string]bool{"edgar.enabled": false},
	}
	svc, _ := edgarSnapshotSvc(babaEdgarPeriod(), nil, cfg, nil, "finnhub")

	_, err := svc.GetFundamentals(context.Background(), "BABA")
	if err == nil {
		t.Fatal("edgar.enabled=false must return an error")
	}
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("code = %v, want FailedPrecondition", connect.CodeOf(err))
	}
}

// Source-aware cache self-heal: a fresh-but-VENDOR-sourced cache row is NOT served under edgar mode —
// the snapshot is re-derived from the EDGAR period (Source flips to edgar), so a cutover heals in one call.
func TestGetFundamentals_EdgarCacheSelfHeal_feature211(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		bools:   map[string]bool{"edgar.enabled": true},
		ints:    map[string]int64{"edgar.cache_ttl_hours": 24},
	}
	svc, fundRepo := edgarSnapshotSvc(babaEdgarPeriod(), &marketdatav1.Quote{Symbol: "BABA", AskPrice: 101, BidPrice: 99}, cfg, nil, "finnhub")
	// Pre-seed a FRESH vendor row — under string-inequality invalidation this would be served stale.
	fundRepo.rows["BABA"] = &source.Fundamentals{Symbol: "BABA", Source: "finnhub", DebtToEquity: f64p(9.9)}
	fundRepo.fetchedAt["BABA"] = time.Now()

	f, err := svc.GetFundamentals(context.Background(), "BABA")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Source != "edgar" || f.DebtToEquity < 0.0529 || f.DebtToEquity > 0.0531 {
		t.Errorf("got Source=%q d/e=%v, want edgar-derived ~0.053 (stale vendor row must not be served)", f.Source, f.DebtToEquity)
	}
	if got := fundRepo.rows["BABA"].Source; got != "edgar" {
		t.Errorf("cache row Source = %q after self-heal, want edgar", got)
	}
}

// ── feature 216: backfill recovery — @AC-1..@AC-5 + currency-mismatch open-risk ─────────────────

// fakeHistRepo216 is a stateful fake of the fundamentals_history table, keyed on
// "symbol|fiscal_period|period_type". ListHistoricalRows serves the store, a replace is applied as
// the SQL applies it (feature 348), and UpdateHistoricalPriceJoin records the merged values.
type fakeHistRepo216 struct {
	closeAt   *float64
	store     map[string]*source.HistoricalPriceState // keyed "sym|fp|pt"
	updates   []string                                // log of "sym|fp|pt" entries that were updated
	dividends []source.CashDividend
	// feature 348
	replaces   []replace216
	replaceErr error // when set, every replace fails and changes nothing
	// feature 223
	rederived       []source.HistoricalFundamentalsPeriod
	snapshotDeletes []string
}

func newFakeHistRepo216(closeAt *float64) *fakeHistRepo216 {
	return &fakeHistRepo216{
		closeAt: closeAt,
		store:   map[string]*source.HistoricalPriceState{},
	}
}

func stateKey(sym, fp, pt string) string { return sym + "|" + fp + "|" + pt }

type replace216 struct {
	deletes []source.HistoricalPriceState
	inserts []source.HistoricalFundamentalsPeriod
}

// seed stores state under p's identity with p's reported net_income, so the reconcile planner sees
// the row as the stored copy of p.
func (r *fakeHistRepo216) seed(sym string, p source.HistoricalFundamentalsPeriod, state source.HistoricalPriceState) {
	state.FiscalPeriod, state.PeriodType, state.PeriodEnd, state.FiledDate = p.FiscalPeriod, p.PeriodType, p.PeriodEnd, p.FiledDate
	state.ExtraMetrics = map[string]float64{"net_income": p.ExtraMetrics["net_income"]}
	r.store[stateKey(sym, p.FiscalPeriod, p.PeriodType)] = &state
}

func (r *fakeHistRepo216) ListHistoricalRows(_ context.Context, sym string) ([]source.HistoricalPriceState, error) {
	keys := []string{}
	for k := range r.store {
		if strings.HasPrefix(k, sym+"|") {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := []source.HistoricalPriceState{}
	for _, k := range keys {
		out = append(out, *r.store[k])
	}
	return out, nil
}

// ReplaceHistoricalFundamentals mirrors the SQL: a pinned delete must match exactly one stored row
// and an insert must not hit an existing key, else nothing changes.
func (r *fakeHistRepo216) ReplaceHistoricalFundamentals(_ context.Context, sym string, deletes []source.HistoricalPriceState, inserts []source.HistoricalFundamentalsPeriod) error {
	r.replaces = append(r.replaces, replace216{deletes: deletes, inserts: inserts})
	if r.replaceErr != nil {
		return r.replaceErr
	}
	gone := map[string]bool{}
	for _, d := range deletes {
		k := stateKey(sym, d.FiscalPeriod, d.PeriodType)
		st, ok := r.store[k]
		if !ok || gone[k] || !st.PeriodEnd.Equal(d.PeriodEnd) || !st.FiledDate.Equal(d.FiledDate) || st.DerivationVersion != d.DerivationVersion {
			return fmt.Errorf("delete %s removed 0 rows, want 1", k)
		}
		gone[k] = true
	}
	added := map[string]bool{}
	for _, p := range inserts {
		k := stateKey(sym, p.FiscalPeriod, p.PeriodType)
		if _, ok := r.store[k]; (ok && !gone[k]) || added[k] {
			return fmt.Errorf("insert %s: duplicate key", k)
		}
		added[k] = true
	}
	for k := range gone {
		delete(r.store, k)
	}
	for _, p := range inserts {
		r.store[stateKey(sym, p.FiscalPeriod, p.PeriodType)] = &source.HistoricalPriceState{
			FiscalPeriod: p.FiscalPeriod, PeriodType: p.PeriodType, PeriodEnd: p.PeriodEnd, FiledDate: p.FiledDate,
			Price: p.Price, MarketCap: p.MarketCap, PERatio: p.PERatio, PBRatio: p.PBRatio, DividendYield: p.DividendYield,
			Currency: p.Currency, DerivationVersion: p.DerivationVersion, ExtraMetrics: p.ExtraMetrics,
		}
	}
	return nil
}

// noReplace fails the test when the backfill replaced a row it should have updated in place.
func (r *fakeHistRepo216) noReplace(t *testing.T) {
	t.Helper()
	if len(r.replaces) != 0 {
		t.Errorf("ReplaceHistoricalFundamentals called %d times, want 0 (identical rows are updated in place): %+v", len(r.replaces), r.replaces)
	}
}
func (r *fakeHistRepo216) QueryHistoricalFundamentals(_ context.Context, _ string, _, _, _ time.Time, _ []string, _ int, _ string) ([]source.HistoricalFundamentalsPeriod, string, error) {
	return nil, "", nil
}
func (r *fakeHistRepo216) CloseAt(_ context.Context, _ string, _, _ time.Time) (*float64, error) {
	return r.closeAt, nil
}
func (r *fakeHistRepo216) UpsertDividends(_ context.Context, divs []source.CashDividend) error {
	r.dividends = append(r.dividends, divs...)
	return nil
}
func (r *fakeHistRepo216) SumDividendsInWindow(_ context.Context, symbol string, asOf, windowStart time.Time) (float64, bool, error) {
	var sum float64
	var any bool
	for _, d := range r.dividends {
		if d.Symbol != symbol {
			continue
		}
		any = true
		if !d.ExDate.After(asOf) && !d.ExDate.Before(windowStart) {
			sum += d.CashAmount
		}
	}
	return sum, any, nil
}
func (r *fakeHistRepo216) LatestHistoricalFundamental(_ context.Context, _ string, _ time.Time) (*source.HistoricalFundamentalsPeriod, error) {
	return nil, nil
}
func (r *fakeHistRepo216) UpdateHistoricalPriceJoin(_ context.Context, sym, fp, pt string, price, marketCap, peRatio, pbRatio, dividendYield *float64) error {
	k := stateKey(sym, fp, pt)
	r.updates = append(r.updates, k)
	// Like the SQL, only the five price-join columns of the stored row change.
	st, ok := r.store[k]
	if !ok {
		st = &source.HistoricalPriceState{}
		r.store[k] = st
	}
	st.Price, st.MarketCap, st.PERatio, st.PBRatio, st.DividendYield = price, marketCap, peRatio, pbRatio, dividendYield
	return nil
}

func backfill216Cfg(enabled bool) *fakeCfg {
	return &fakeCfg{
		bools: map[string]bool{"fundamentals.history.enabled": enabled},
		// 3yr lookback so the coverage guard never fires for recent test periods; 100yr history
		// lookback so no result depends on today's date.
		ints: map[string]int64{"dividends.backfill_lookback_years": 3, "fundamentals.history.backfill.max_lookback_years": 100},
	}
}

func onePeriod216(fp, periodType, currency string, filed time.Time, eps *float64) source.HistoricalFundamentalsPeriod {
	return source.HistoricalFundamentalsPeriod{
		FiscalPeriod: fp, PeriodType: periodType, Currency: currency,
		PeriodEnd: filed.AddDate(0, -3, 0), FiledDate: filed,
		EPS: eps, SharesOutstanding: f64p(1_000_000),
		Source: "edgar", ExtraMetrics: map[string]float64{"net_income": 1e9},
	}
}

// @AC-1: an existing row whose price-join columns are all NULL is recovered by default backfill.
func TestBackfillFundamentals_AC1_RecoveryFillsNilColumns_feature216(t *testing.T) {
	filed := hfDate(2024, 3, 31)
	repo := newFakeHistRepo216(f64p(150.0))
	// Pre-seed an existing row with all 5 price columns NULL.
	repo.seed("AAPL", onePeriod216("FY2023", "annual", "USD", filed, nil), source.HistoricalPriceState{
		Currency: "USD",
	})
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{onePeriod216("FY2023", "annual", "USD", filed, f64p(6.0))}},
		histRepo:         repo,
		fundCfg:          backfill216Cfg(true),
	}
	resp, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}})
	if err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	if resp.GetPeriodsWritten() != 1 {
		t.Errorf("periods_written = %d, want 1 (one existing row recovered)", resp.GetPeriodsWritten())
	}
	if len(repo.updates) != 1 {
		t.Fatalf("UpdateHistoricalPriceJoin called %d times, want 1", len(repo.updates))
	}
	updated := repo.store[stateKey("AAPL", "FY2023", "annual")]
	if updated.Price == nil || *updated.Price != 150.0 {
		t.Errorf("price = %v, want 150.0", updated.Price)
	}
	if updated.MarketCap == nil || *updated.MarketCap != 150_000_000.0 {
		t.Errorf("market_cap = %v, want 150_000_000", updated.MarketCap)
	}
	repo.noReplace(t)
}

// @AC-2: rows with all 5 price columns already set are skipped by a default (overwrite=false) run.
func TestBackfillFundamentals_AC2_DefaultSkipsFullyDerivedRow_feature216(t *testing.T) {
	filed := hfDate(2024, 3, 31)
	repo := newFakeHistRepo216(f64p(200.0)) // a different close — should NOT be used
	price := 150.0
	mc := 150_000_000.0
	pe := 25.0
	pb := 3.0
	dy := 0.01
	repo.seed("AAPL", onePeriod216("FY2023", "annual", "USD", filed, nil), source.HistoricalPriceState{
		Currency: "USD",
		Price:    &price, MarketCap: &mc, PERatio: &pe, PBRatio: &pb, DividendYield: &dy,
	})
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{onePeriod216("FY2023", "annual", "USD", filed, f64p(6.0))}},
		histRepo:         repo,
		fundCfg:          backfill216Cfg(true),
	}
	resp, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}})
	if err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	if resp.GetPeriodsWritten() != 0 {
		t.Errorf("periods_written = %d, want 0 (fully-derived row skipped)", resp.GetPeriodsWritten())
	}
	if len(repo.updates) != 0 {
		t.Errorf("UpdateHistoricalPriceJoin called %d times, want 0", len(repo.updates))
	}
	repo.noReplace(t)
}

// @AC-3: default fill-if-null path fills only nil columns, leaving non-nil columns untouched.
func TestBackfillFundamentals_AC3_DefaultFillIfNull_feature216(t *testing.T) {
	filed := hfDate(2024, 3, 31)
	repo := newFakeHistRepo216(f64p(160.0))
	existingPrice := 150.0
	// Row has price set but market_cap, pe, pb, dividend_yield all NULL.
	repo.seed("AAPL", onePeriod216("FY2023", "annual", "USD", filed, nil), source.HistoricalPriceState{
		Currency: "USD",
		Price:    &existingPrice, // already set; fill-if-null keeps it
	})
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{onePeriod216("FY2023", "annual", "USD", filed, f64p(6.0))}},
		histRepo:         repo,
		fundCfg:          backfill216Cfg(true),
	}
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AAPL"}}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	updated := repo.store[stateKey("AAPL", "FY2023", "annual")]
	// fill-if-null: stored price (150) must win over derived (160)
	if updated.Price == nil || *updated.Price != 150.0 {
		t.Errorf("price = %v, want 150.0 (stored wins in fill-if-null)", updated.Price)
	}
	// nil columns should now be populated
	if updated.MarketCap == nil {
		t.Errorf("market_cap should be populated by fill-if-null, got nil")
	}
	repo.noReplace(t)
}

// @AC-4: overwrite=true re-derives and updates existing rows; a stable re-run is idempotent.
func TestBackfillFundamentals_AC4_OverwriteRefreshAndIdempotency_feature216(t *testing.T) {
	filed := hfDate(2024, 3, 31)
	repo := newFakeHistRepo216(f64p(160.0))
	oldPrice := 150.0
	oldMC := 150_000_000.0
	repo.seed("AAPL", onePeriod216("FY2023", "annual", "USD", filed, nil), source.HistoricalPriceState{
		Currency: "USD",
		Price:    &oldPrice, MarketCap: &oldMC,
	})
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{onePeriod216("FY2023", "annual", "USD", filed, f64p(6.0))}},
		histRepo:         repo,
		fundCfg:          backfill216Cfg(true),
	}
	// First run with overwrite=true — should update.
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{
		Symbols: []string{"AAPL"}, Overwrite: true,
	}); err != nil {
		t.Fatalf("BackfillFundamentals (overwrite): %v", err)
	}
	if len(repo.updates) != 1 {
		t.Errorf("overwrite run: UpdateHistoricalPriceJoin called %d times, want 1", len(repo.updates))
	}
	updated := repo.store[stateKey("AAPL", "FY2023", "annual")]
	if updated.Price == nil || *updated.Price != 160.0 {
		t.Errorf("overwrite: price = %v, want 160.0 (derived wins)", updated.Price)
	}

	// Second run with overwrite=true on stable data — should be idempotent (no re-update needed since
	// values haven't changed).
	repo.updates = nil
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{
		Symbols: []string{"AAPL"}, Overwrite: true,
	}); err != nil {
		t.Fatalf("BackfillFundamentals (stable re-run): %v", err)
	}
	if len(repo.updates) != 0 {
		t.Errorf("stable re-run: UpdateHistoricalPriceJoin called %d times, want 0 (idempotent)", len(repo.updates))
	}
	repo.noReplace(t)
}

// @AC-5: overwrite=true never nulls a pre-existing non-nil dividend_yield when derive produces nil.
func TestBackfillFundamentals_AC5_OverwriteNeverNullsDividendYield_feature216(t *testing.T) {
	filed := hfDate(2024, 3, 31)
	repo := newFakeHistRepo216(f64p(150.0))
	existingDY := 0.015
	repo.seed("AAPL", onePeriod216("FY2023", "annual", "USD", filed, nil), source.HistoricalPriceState{
		Currency:      "USD",
		DividendYield: &existingDY,
	})
	// dividendSrc is nil → dividendsFetched=false → deriveDividendYield is a no-op → p.DividendYield=nil
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{onePeriod216("FY2023", "annual", "USD", filed, nil)}},
		histRepo:         repo,
		fundCfg:          backfill216Cfg(true),
	}
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{
		Symbols: []string{"AAPL"}, Overwrite: true,
	}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	updated := repo.store[stateKey("AAPL", "FY2023", "annual")]
	if updated == nil || updated.DividendYield == nil || *updated.DividendYield != existingDY {
		t.Errorf("overwrite: dividend_yield = %v, want %v (value→nil must be suppressed)", updated.DividendYield, existingDY)
	}
	repo.noReplace(t)
}

// Open risk (feature 216 design.md): currency mismatch between stored row (CNY) and re-fetch (CNY)
// leaves pe_ratio and pb_ratio nil — fail-closed, not fabricated.
func TestBackfillFundamentals_CurrencyMismatchPEPBFailClosed_feature216(t *testing.T) {
	filed := hfDate(2024, 3, 31)
	repo := newFakeHistRepo216(f64p(80.0))
	repo.seed("BABA", onePeriod216("FY2023", "annual", "CNY", filed, nil), source.HistoricalPriceState{
		Currency: "CNY", // non-USD stored currency
	})
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{onePeriod216("FY2023", "annual", "CNY", filed, f64p(10.0))}},
		histRepo:         repo,
		fundCfg:          backfill216Cfg(true),
	}
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{
		Symbols: []string{"BABA"}, Overwrite: true,
	}); err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	updated := repo.store[stateKey("BABA", "FY2023", "annual")]
	if updated != nil && updated.PERatio != nil {
		t.Errorf("pe_ratio = %v for non-USD row, want nil (currency-mismatch fail-closed)", *updated.PERatio)
	}
	if updated != nil && updated.PBRatio != nil {
		t.Errorf("pb_ratio = %v for non-USD row, want nil (currency-mismatch fail-closed)", *updated.PBRatio)
	}
	// Price should still be derived (currency check applies only to pe/pb).
	if updated == nil || updated.Price == nil {
		t.Errorf("price should be derived regardless of currency, got nil")
	}
	repo.noReplace(t)
}

// feature 222 @AC-2: the EDGAR snapshot projects the newest stored period's (TTM) roe verbatim.
func TestGetFundamentals_EdgarSnapshotInheritsTTMROE_AC2_feature222(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		ints:    map[string]int64{"edgar.cache_ttl_hours": 24},
	}
	q := &source.HistoricalFundamentalsPeriod{
		Symbol: "AXP", FiscalPeriod: "Q2-2026", PeriodType: "quarterly",
		PeriodEnd: hfDate(2026, 6, 30), FiledDate: hfDate(2026, 7, 24),
		ROE: f64p(10685.0 / 30264.0), Currency: "USD", Source: "edgar",
		ExtraMetrics: map[string]float64{"stockholders_equity_usd": 30264e6},
	}
	svc, _ := edgarSnapshotSvc(q, &marketdatav1.Quote{Symbol: "AXP", AskPrice: 341, BidPrice: 340}, cfg, nil, "finnhub")
	f, err := svc.GetFundamentals(context.Background(), "AXP")
	if err != nil || f == nil {
		t.Fatalf("GetFundamentals(edgar): %v", err)
	}
	if math.Abs(f.Roe-10685.0/30264.0) > 1e-9 {
		t.Fatalf("snapshot roe = %v, want the period's TTM roe ≈0.353", f.Roe)
	}
}

// feature 340 @AC-4: an absent roe is served as 0 and listed missing; a negative roe keeps its sign.
func TestGetFundamentals_EdgarSnapshotAbsentAndNegativeROE_AC4_feature340(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		ints:    map[string]int64{"edgar.cache_ttl_hours": 24},
	}
	cases := []struct {
		name        string
		roe         *float64
		want        float64
		wantMissing bool
	}{
		{"absent", nil, 0, true},
		{"negative", f64p(-0.25), -0.25, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &source.HistoricalFundamentalsPeriod{
				Symbol: "LYFT", FiscalPeriod: "FY2025", PeriodType: "annual",
				PeriodEnd: hfDate(2025, 12, 31), FiledDate: hfDate(2026, 2, 20),
				ROE: tc.roe, DebtToEquity: f64p(1.2), Currency: "USD", Source: "edgar", // D/E keeps the nil-roe period producible (hasCoreMetrics)
			}
			svc, _ := edgarSnapshotSvc(p, &marketdatav1.Quote{Symbol: "LYFT", AskPrice: 21, BidPrice: 20}, cfg, nil, "finnhub")
			f, err := svc.GetFundamentals(context.Background(), "LYFT")
			if err != nil || f == nil {
				t.Fatalf("GetFundamentals(edgar): %v", err)
			}
			if f.Roe != tc.want {
				t.Fatalf("served roe = %v, want %v", f.Roe, tc.want)
			}
			if got := slices.Contains(f.MissingMetrics, "roe"); got != tc.wantMissing {
				t.Fatalf("roe in missing_metrics = %v, want %v (missing_metrics %v)", got, tc.wantMissing, f.MissingMetrics)
			}
		})
	}
}

// ── feature 223: derivation-version re-derivation of stored EDGAR periods ───────────────────────

func (r *fakeHistRepo) RederiveHistoricalFundamentals(_ context.Context, _ source.HistoricalFundamentalsPeriod) (bool, error) {
	return false, nil
}
func (r *fakeHistRepo) DeleteEdgarSnapshot(_ context.Context, _ string) error { return nil }
func (r *fakeHistRepo211) RederiveHistoricalFundamentals(_ context.Context, _ source.HistoricalFundamentalsPeriod) (bool, error) {
	return false, nil
}
func (r *fakeHistRepo211) DeleteEdgarSnapshot(_ context.Context, _ string) error { return nil }

// fakeHistRepo216's 223 surfaces: rederive upgrades the stored version (guarded like the SQL) and
// snapshot deletions are logged.
func (r *fakeHistRepo216) RederiveHistoricalFundamentals(_ context.Context, p source.HistoricalFundamentalsPeriod) (bool, error) {
	st, ok := r.store[stateKey(p.Symbol, p.FiscalPeriod, p.PeriodType)]
	if !ok || st.DerivationVersion >= p.DerivationVersion {
		return false, nil
	}
	st.DerivationVersion = p.DerivationVersion
	r.rederived = append(r.rederived, p)
	return true, nil
}
func (r *fakeHistRepo216) DeleteEdgarSnapshot(_ context.Context, symbol string) error {
	r.snapshotDeletes = append(r.snapshotDeletes, symbol)
	return nil
}

func axpQ2Period(version int) source.HistoricalFundamentalsPeriod {
	return source.HistoricalFundamentalsPeriod{
		Symbol: "AXP", FiscalPeriod: "Q2-2026", PeriodType: "quarterly",
		PeriodEnd: hfDate(2026, 6, 30), FiledDate: hfDate(2026, 7, 24), Currency: "USD", Source: "edgar",
		DebtToEquity: f64p(52458e6 / 30264e6), ROE: f64p(10685.0 / 30264.0), DerivationVersion: version,
		ExtraMetrics: map[string]float64{"total_debt": 52458e6, "net_income": 2885e6},
	}
}

// @AC-1 + @AC-2: a stored pre-211 row (version 0, total-liabilities D/E 8.8) is re-derived on the
// next backfill to financial-debt D/E ≈1.73 (< de_bad 2.0), and the cached edgar snapshot is dropped
// so the next GetFundamentals rebuilds from the re-derived period.
func TestBackfillFundamentals_RederivesStaleStoredPeriods_AC1_AC2_feature223(t *testing.T) {
	repo := newFakeHistRepo216(f64p(340))
	repo.seed("AXP", axpQ2Period(1), source.HistoricalPriceState{
		Currency: "USD",
		Price:    f64p(340), MarketCap: f64p(1), PERatio: f64p(15), PBRatio: f64p(3), DividendYield: f64p(0.01),
	})
	svc := &MarketDataService{
		histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{axpQ2Period(1)}},
		histRepo:         repo,
		fundCfg: &fakeCfg{
			bools: map[string]bool{"fundamentals.history.enabled": true},
			ints:  map[string]int64{"fundamentals.history.backfill.max_lookback_years": 100},
		},
	}
	resp, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AXP"}})
	if err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	got := repo.rederived
	if len(got) != 1 || got[0].DebtToEquity == nil || *got[0].DebtToEquity >= 2.0 || *got[0].DebtToEquity < 1.7 {
		t.Fatalf("rederived = %+v, want one AXP row with D/E ≈1.73", got)
	}
	if resp.GetPeriodsWritten() != 1 {
		t.Errorf("periods_written = %d, want 1", resp.GetPeriodsWritten())
	}
	if d := repo.snapshotDeletes; len(d) != 1 || d[0] != "AXP" {
		t.Errorf("edgar snapshot invalidations = %v, want [AXP]", d)
	}
	if len(repo.updates) != 0 {
		t.Errorf("price-join untouched by a derivation upgrade, got updates %v", repo.updates)
	}

	// Drift guard: a second run at the same version re-derives nothing and invalidates nothing.
	repo.rederived, repo.snapshotDeletes = nil, nil
	if _, err := svc.BackfillFundamentals(context.Background(), &marketdatav1.BackfillFundamentalsRequest{Symbols: []string{"AXP"}}); err != nil {
		t.Fatal(err)
	}
	if len(repo.rederived) != 0 || len(repo.snapshotDeletes) != 0 {
		t.Fatalf("idempotent re-run re-derived %d / invalidated %v", len(repo.rederived), repo.snapshotDeletes)
	}
	repo.noReplace(t)
}

// ── feature 348: backfill reconciles stored rows with the derived periods ───────────────────────

// Oracle's two quarters that both carry fy 2026 / fp Q1 in SEC companyfacts, under their corrected
// identity, and the single stored row the pre-348 derivation collapsed them into.
func orclQ1FY26() source.HistoricalFundamentalsPeriod {
	return source.HistoricalFundamentalsPeriod{
		FiscalPeriod: "Q1-2026", PeriodType: "quarterly", PeriodEnd: hfDate(2025, 8, 31), FiledDate: hfDate(2025, 9, 10),
		Currency: "USD", Source: "edgar", SharesOutstanding: f64p(1_000_000), DerivationVersion: 3,
		ExtraMetrics: map[string]float64{"net_income": 2927e6, "stockholders_equity": 24154e6},
	}
}

func orclQ1FY27() source.HistoricalFundamentalsPeriod {
	return source.HistoricalFundamentalsPeriod{
		FiscalPeriod: "Q1-2027", PeriodType: "quarterly", PeriodEnd: hfDate(2026, 8, 31), FiledDate: hfDate(2026, 9, 11),
		Currency: "USD", Source: "edgar", SharesOutstanding: f64p(1_000_000), DerivationVersion: 3,
		ExtraMetrics: map[string]float64{"net_income": 4760e6, "stockholders_equity": 66772e6},
	}
}

func orclCollidedRow() *source.HistoricalPriceState {
	return &source.HistoricalPriceState{
		FiscalPeriod: "Q1-2026", PeriodType: "quarterly", PeriodEnd: hfDate(2026, 9, 7), FiledDate: hfDate(2025, 9, 10),
		Currency: "USD", DerivationVersion: 2,
		ExtraMetrics: map[string]float64{"net_income": 4760e6, "stockholders_equity": 66772e6},
	}
}

const orclCollidedKey = "ORCL|Q1-2026|quarterly"

// orclBackfillSvc wires a backfill over a store holding the collided row and a source deriving periods.
func orclBackfillSvc(closeAt *float64, periods ...source.HistoricalFundamentalsPeriod) (*MarketDataService, *fakeHistRepo216, *fakeHistSource) {
	repo := newFakeHistRepo216(closeAt)
	repo.store[orclCollidedKey] = orclCollidedRow()
	src := &fakeHistSource{periods: periods}
	return &MarketDataService{histFundamentals: src, histRepo: repo, fundCfg: backfill216Cfg(true)}, repo, src
}

func backfillORCL(t *testing.T, svc *MarketDataService, req *marketdatav1.BackfillFundamentalsRequest) *marketdatav1.BackfillFundamentalsResponse {
	t.Helper()
	req.Symbols = []string{"ORCL"}
	resp, err := svc.BackfillFundamentals(context.Background(), req)
	if err != nil {
		t.Fatalf("BackfillFundamentals: %v", err)
	}
	return resp
}

func f64Is(got *float64, want float64) bool {
	return got != nil && math.Abs(*got-want) <= 1e-9*math.Abs(want)
}

// @AC-5: the re-derive replaces a collided row with both periods under their own dates and values.
// @AC-6 (first half): the replace alone invalidates the cached EDGAR snapshot.
func TestBackfillFundamentals_ReplacesCollidedRow_AC5_AC6_feature348(t *testing.T) {
	svc, repo, _ := orclBackfillSvc(f64p(320), orclQ1FY26(), orclQ1FY27())
	resp := backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
	if len(resp.GetFailedSymbols()) != 0 || resp.GetPeriodsWritten() != 2 {
		t.Fatalf("failed %v periods_written %d, want none and 2", resp.GetFailedSymbols(), resp.GetPeriodsWritten())
	}
	if len(repo.store) != 2 || len(repo.replaces) != 1 {
		t.Fatalf("store has %d rows after %d replaces, want 2 rows after 1 replace", len(repo.store), len(repo.replaces))
	}
	for label, want := range map[string]source.HistoricalFundamentalsPeriod{"Q1-2026": orclQ1FY26(), "Q1-2027": orclQ1FY27()} {
		row := repo.store[stateKey("ORCL", label, "quarterly")]
		if row == nil {
			t.Fatalf("no stored row labelled %s", label)
		}
		if !row.PeriodEnd.Equal(want.PeriodEnd) || !row.FiledDate.Equal(want.FiledDate) || row.DerivationVersion != 3 ||
			row.ExtraMetrics["stockholders_equity"] != want.ExtraMetrics["stockholders_equity"] {
			t.Errorf("%s = period_end %s filed %s version %d equity %v, want %s %s 3 %v", label, row.PeriodEnd.Format(time.DateOnly), row.FiledDate.Format(time.DateOnly),
				row.DerivationVersion, row.ExtraMetrics["stockholders_equity"], want.PeriodEnd.Format(time.DateOnly), want.FiledDate.Format(time.DateOnly), want.ExtraMetrics["stockholders_equity"])
		}
		if row.PeriodEnd.After(row.FiledDate) {
			t.Errorf("%s: period_end %s after filed_date %s", label, row.PeriodEnd.Format(time.DateOnly), row.FiledDate.Format(time.DateOnly))
		}
	}
	if len(repo.rederived) != 0 || !slices.Equal(repo.snapshotDeletes, []string{"ORCL"}) {
		t.Errorf("rederived %d, snapshot invalidations %v; want no in-place re-derive and exactly [ORCL]", len(repo.rederived), repo.snapshotDeletes)
	}
}

// @AC-6 (second half): the snapshot is built from the newest corrected period.
func TestGetFundamentals_EdgarSnapshotServesCorrectedNewestPeriod_AC6_feature348(t *testing.T) {
	cfg := &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		ints:    map[string]int64{"edgar.cache_ttl_hours": 24},
	}
	newest := orclQ1FY27()
	newest.Symbol, newest.ROE = "ORCL", f64p(0.25) // one core metric keeps the period producible (hasCoreMetrics)
	svc, _ := edgarSnapshotSvc(&newest, &marketdatav1.Quote{Symbol: "ORCL", AskPrice: 321, BidPrice: 319}, cfg, nil, "finnhub")
	f, err := svc.GetFundamentals(context.Background(), "ORCL")
	if err != nil || f == nil {
		t.Fatalf("GetFundamentals(edgar): %v", err)
	}
	if got := f.GetAsOf().AsTime().Format(time.DateOnly); got != "2026-09-11" {
		t.Errorf("as_of = %s, want 2026-09-11 (the filing of the quarter ended 2026-08-31)", got)
	}
	if got := f.GetExtraMetrics()["stockholders_equity"]; got != 66772e6 {
		t.Errorf("stockholders_equity = %v, want 66772000000", got)
	}
}

// @AC-8: the repair restores both collided periods although the range ends before the later one;
// once repaired, a ranged backfill adds nothing outside its range.
func TestBackfillFundamentals_RangeLimitsOnlyRepairedSymbols_AC8_feature348(t *testing.T) {
	svc, repo, src := orclBackfillSvc(f64p(320), orclQ1FY26(), orclQ1FY27())
	backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{
		Range: &commonv1.TimeRange{Start: timestamppb.New(hfDate(2016, 1, 1)), End: timestamppb.New(hfDate(2026, 6, 30))},
	})
	early, late := repo.store[stateKey("ORCL", "Q1-2026", "quarterly")], repo.store[stateKey("ORCL", "Q1-2027", "quarterly")]
	if early == nil || !early.PeriodEnd.Equal(hfDate(2025, 8, 31)) || !early.FiledDate.Equal(hfDate(2025, 9, 10)) {
		t.Fatalf("quarter ended 2025-08-31 = %+v, want it stored with filed_date 2025-09-10", early)
	}
	if late == nil || !late.PeriodEnd.Equal(hfDate(2026, 8, 31)) || !late.FiledDate.Equal(hfDate(2026, 9, 11)) {
		t.Fatalf("quarter ended 2026-08-31 = %+v, want it stored with filed_date 2026-09-11 (outside the range, restored by the repair)", late)
	}

	// A later filing appears; the repaired symbol's ranged backfill leaves everything outside the range alone.
	later := orclQ1FY27()
	later.FiscalPeriod, later.PeriodEnd, later.FiledDate = "Q2-2027", hfDate(2026, 11, 30), hfDate(2026, 12, 10)
	src.periods = append(src.periods, later)
	repo.updates, repo.snapshotDeletes = nil, nil
	resp := backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{
		Range: &commonv1.TimeRange{Start: timestamppb.New(hfDate(2026, 1, 1)), End: timestamppb.New(hfDate(2026, 6, 30))},
	})
	if len(repo.replaces) != 1 || len(repo.updates) != 0 || len(repo.rederived) != 0 || len(repo.store) != 2 || resp.GetPeriodsWritten() != 0 || len(repo.snapshotDeletes) != 0 {
		t.Errorf("second run: replaces %d updates %d rederived %d rows %d written %d invalidations %v; want nothing added, changed or removed",
			len(repo.replaces)-1, len(repo.updates), len(repo.rederived), len(repo.store), resp.GetPeriodsWritten(), repo.snapshotDeletes)
	}
}

// @AC-9: a ticker that now resolves to another filer fails the symbol with no write.
func TestBackfillFundamentals_FilerMismatchFailsSymbol_AC9_feature348(t *testing.T) {
	reader := serviceMetricReader(t)
	other := orclQ1FY26()
	other.ExtraMetrics = map[string]float64{"net_income": 100e6, "stockholders_equity": 900e6}
	repo := newFakeHistRepo216(f64p(320))
	repo.store[orclCollidedKey] = &source.HistoricalPriceState{
		FiscalPeriod: "Q1-2026", PeriodType: "quarterly", PeriodEnd: hfDate(2025, 8, 31), FiledDate: hfDate(2025, 9, 10),
		Currency: "USD", DerivationVersion: 2, ExtraMetrics: map[string]float64{"net_income": 2927e6, "stockholders_equity": 24154e6},
	}
	before := *repo.store[orclCollidedKey]
	svc := &MarketDataService{histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{other}}, histRepo: repo, fundCfg: backfill216Cfg(true)}
	resp := backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{Overwrite: true})
	if !slices.Equal(resp.GetFailedSymbols(), []string{"ORCL"}) || resp.GetPeriodsWritten() != 0 {
		t.Fatalf("failed_symbols %v periods_written %d, want [ORCL] and 0", resp.GetFailedSymbols(), resp.GetPeriodsWritten())
	}
	if len(repo.replaces) != 0 || len(repo.updates) != 0 || len(repo.rederived) != 0 || len(repo.snapshotDeletes) != 0 {
		t.Errorf("replaces %d updates %d rederived %d invalidations %d, want no write of any kind", len(repo.replaces), len(repo.updates), len(repo.rederived), len(repo.snapshotDeletes))
	}
	if after := repo.store[orclCollidedKey]; len(repo.store) != 1 || after == nil || !reflect.DeepEqual(*after, before) {
		t.Errorf("stored row changed: %+v, want %+v", after, before)
	}
	if got := backfillSymbolCounts(t, reader); got["fundamentals/failed"] != 1 || len(got) != 1 {
		t.Errorf("marketdata.backfill.symbols = %v, want only fundamentals/failed = 1", got)
	}
}

// @AC-11: a replacement row is priced at its own filing date from its own statement.
func TestBackfillFundamentals_ReplacementPricedAtOwnFiling_AC11_feature348(t *testing.T) {
	collidedWithPrice := func(repo *fakeHistRepo216) {
		row := orclCollidedRow()
		row.Price, row.DividendYield, row.PBRatio = f64p(310.25), f64p(0.0065), f64p(13.1)
		repo.store[orclCollidedKey] = row
	}
	rows := func(repo *fakeHistRepo216) (early, late *source.HistoricalPriceState) {
		t.Helper()
		early, late = repo.store[stateKey("ORCL", "Q1-2026", "quarterly")], repo.store[stateKey("ORCL", "Q1-2027", "quarterly")]
		if early == nil || late == nil || !early.PeriodEnd.Equal(hfDate(2025, 8, 31)) || !late.PeriodEnd.Equal(hfDate(2026, 8, 31)) {
			t.Fatalf("store = %+v / %+v, want both corrected periods", early, late)
		}
		return early, late
	}

	t.Run("price and yield carried under the same filed_date, ratios from the row's own statement", func(t *testing.T) {
		svc, repo, _ := orclBackfillSvc(f64p(320), orclQ1FY26(), orclQ1FY27())
		collidedWithPrice(repo)
		backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
		early, late := rows(repo)
		if !f64Is(early.Price, 310.25) || !f64Is(early.DividendYield, 0.0065) {
			t.Errorf("row filed 2025-09-10: price %v yield %v, want the stored 310.25 and 0.0065", early.Price, early.DividendYield)
		}
		if !f64Is(early.MarketCap, 310.25*1_000_000) || !f64Is(early.PBRatio, 310.25*1_000_000/24154e6) {
			t.Errorf("row filed 2025-09-10: market_cap %v pb %v, want price × shares and that over its own equity 24154000000 (not the stored 13.1)", early.MarketCap, early.PBRatio)
		}
		if !f64Is(late.Price, 320) || late.DividendYield != nil || !f64Is(late.PBRatio, 320*1_000_000/66772e6) {
			t.Errorf("row filed 2026-09-11: price %v yield %v pb %v, want the close at its own filing (320), no carried yield, pb from its own equity", late.Price, late.DividendYield, late.PBRatio)
		}
	})

	t.Run("no daily bar leaves the price-join unset", func(t *testing.T) {
		svc, repo, _ := orclBackfillSvc(nil, orclQ1FY26(), orclQ1FY27())
		backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
		_, late := rows(repo)
		if late.Price != nil || late.MarketCap != nil || late.PERatio != nil || late.PBRatio != nil || late.DividendYield != nil {
			t.Errorf("row with no bar: price %v market_cap %v pe %v pb %v yield %v, want all unset", late.Price, late.MarketCap, late.PERatio, late.PBRatio, late.DividendYield)
		}
	})

	t.Run("dividend window against the dividend fetch range", func(t *testing.T) {
		for years, want := range map[int64]*float64{1: nil, 50: f64p(0.5 / 320)} {
			svc, repo, _ := orclBackfillSvc(f64p(320), orclQ1FY26(), orclQ1FY27())
			svc.dividendSrc = &fakeDividendSrc{divs: []source.CashDividend{{Symbol: "ORCL", ExDate: hfDate(2026, 1, 8), CashAmount: 0.5, Currency: "USD"}}}
			svc.fundCfg = &fakeCfg{
				bools: map[string]bool{"fundamentals.history.enabled": true, "dividends.enabled": true},
				ints:  map[string]int64{"dividends.backfill_lookback_years": years, "fundamentals.history.backfill.max_lookback_years": 100},
			}
			backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
			_, late := rows(repo)
			if (want == nil) != (late.DividendYield == nil) || (want != nil && !f64Is(late.DividendYield, *want)) {
				t.Errorf("dividend lookback %d years: yield %v, want %v", years, late.DividendYield, want)
			}
		}
	})

	t.Run("no share count leaves market_cap and pb unset", func(t *testing.T) {
		early, late := orclQ1FY26(), orclQ1FY27()
		early.SharesOutstanding, late.SharesOutstanding = nil, nil
		svc, repo, _ := orclBackfillSvc(f64p(320), early, late)
		backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
		_, got := rows(repo)
		if !f64Is(got.Price, 320) || got.MarketCap != nil || got.PBRatio != nil {
			t.Errorf("price %v market_cap %v pb %v, want price 320 and the other two unset", got.Price, got.MarketCap, got.PBRatio)
		}
	})

	t.Run("pe uses the replacement row's own currency", func(t *testing.T) {
		for currency, wantPE := range map[string]*float64{"USD": f64p(320.0 / 5), "CNY": nil} {
			annual := source.HistoricalFundamentalsPeriod{
				FiscalPeriod: "FY2025", PeriodType: "annual", PeriodEnd: hfDate(2025, 5, 31), FiledDate: hfDate(2025, 6, 18),
				Currency: currency, Source: "edgar", EPS: f64p(5), DerivationVersion: 3, ExtraMetrics: map[string]float64{"net_income": 12443e6},
			}
			repo := newFakeHistRepo216(f64p(320))
			repo.store[stateKey("ORCL", "FY2025", "annual")] = &source.HistoricalPriceState{
				FiscalPeriod: "FY2025", PeriodType: "annual", PeriodEnd: hfDate(2025, 6, 12), FiledDate: hfDate(2025, 6, 18),
				Currency: "USD", DerivationVersion: 2, ExtraMetrics: map[string]float64{"net_income": 12443e6},
			}
			svc := &MarketDataService{histFundamentals: &fakeHistSource{periods: []source.HistoricalFundamentalsPeriod{annual}}, histRepo: repo, fundCfg: backfill216Cfg(true)}
			backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
			got := repo.store[stateKey("ORCL", "FY2025", "annual")]
			if got == nil || !got.PeriodEnd.Equal(hfDate(2025, 5, 31)) || !f64Is(got.Price, 320) {
				t.Fatalf("%s: replaced row = %+v, want period_end 2025-05-31 priced at 320", currency, got)
			}
			if (wantPE == nil) != (got.PERatio == nil) || (wantPE != nil && !f64Is(got.PERatio, *wantPE)) {
				t.Errorf("%s: pe_ratio = %v, want %v", currency, got.PERatio, wantPE)
			}
		}
	})
}

const deletedWithoutReplacementMsg = "fundamentals backfill: stored period deleted without replacement"

// D-24: a row whose period is not stored again is logged once, after the replace committed.
// S-10: a failed replace fails the symbol before any in-place update.
func TestBackfillFundamentals_DeletedWithoutReplacementLog_feature348(t *testing.T) {
	setup := func() (*MarketDataService, *fakeHistRepo216) {
		svc, repo, _ := orclBackfillSvc(f64p(320), orclQ1FY26(), orclQ1FY27())
		// Q1-2027 is stored and identical with no price: the in-place path would fill it.
		repo.seed("ORCL", orclQ1FY27(), source.HistoricalPriceState{Currency: "USD", DerivationVersion: 3})
		// A row from a filing that no longer yields a period.
		repo.store[stateKey("ORCL", "Q2-2019", "quarterly")] = &source.HistoricalPriceState{
			FiscalPeriod: "Q2-2019", PeriodType: "quarterly", PeriodEnd: hfDate(2018, 11, 30), FiledDate: hfDate(2018, 12, 17),
			Currency: "USD", DerivationVersion: 2,
		}
		return svc, repo
	}

	logs := installWarmLogRecorder(t)
	svc, repo := setup()
	backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
	recs := logs.withMsg(deletedWithoutReplacementMsg)
	if len(recs) != 1 {
		t.Fatalf("%d records %q, want 1 (the collided row is replaced and not logged)", len(recs), deletedWithoutReplacementMsg)
	}
	want := map[string]string{"symbol": "ORCL", "fiscal_period": "Q2-2019", "period_type": "quarterly", "period_end": "2018-11-30", "filed_date": "2018-12-17", "category": "no_period_derived"}
	if recs[0].level != slog.LevelInfo || !maps.Equal(recs[0].attrs, want) {
		t.Errorf("record = %v %v, want INFO %v", recs[0].level, recs[0].attrs, want)
	}
	if len(repo.updates) != 1 {
		t.Errorf("in-place updates = %v, want the identical unpriced row filled", repo.updates)
	}

	logs = installWarmLogRecorder(t)
	svc, repo = setup()
	repo.replaceErr = errors.New("delete removed 0 rows, want 1")
	resp := backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
	if !slices.Equal(resp.GetFailedSymbols(), []string{"ORCL"}) {
		t.Errorf("failed_symbols = %v, want [ORCL]", resp.GetFailedSymbols())
	}
	if n := len(logs.withMsg(deletedWithoutReplacementMsg)); n != 0 || len(repo.updates) != 0 || len(repo.rederived) != 0 || len(repo.snapshotDeletes) != 0 {
		t.Errorf("after a failed replace: %d deletion records, updates %v, rederived %d, invalidations %v; want none", n, repo.updates, len(repo.rederived), repo.snapshotDeletes)
	}
}

// An inserted quarter's P/E uses the four quarters ending at it, including stored identical ones.
func TestBackfillFundamentals_InsertedRowUsesFullTTM_feature348(t *testing.T) {
	quarter := func(label string, end, filed time.Time, eps float64) source.HistoricalFundamentalsPeriod {
		return source.HistoricalFundamentalsPeriod{
			FiscalPeriod: label, PeriodType: "quarterly", PeriodEnd: end, FiledDate: filed, Currency: "USD", Source: "edgar",
			EPS: &eps, DerivationVersion: 3, ExtraMetrics: map[string]float64{"net_income": 1e9},
		}
	}
	periods := []source.HistoricalFundamentalsPeriod{
		quarter("Q2-2026", hfDate(2025, 11, 30), hfDate(2025, 12, 10), 1.0),
		quarter("Q3-2026", hfDate(2026, 2, 28), hfDate(2026, 3, 11), 1.5),
		quarter("Q4-2026", hfDate(2026, 5, 31), hfDate(2026, 6, 20), 2.0),
		quarter("Q1-2027", hfDate(2026, 8, 31), hfDate(2026, 9, 11), 2.5),
	}
	repo := newFakeHistRepo216(f64p(350))
	for _, p := range periods[:3] {
		repo.seed("ORCL", p, source.HistoricalPriceState{
			Currency: "USD", DerivationVersion: 3,
			Price: f64p(300), MarketCap: f64p(1), PERatio: f64p(40), PBRatio: f64p(9), DividendYield: f64p(0.01),
		})
	}
	svc := &MarketDataService{histFundamentals: &fakeHistSource{periods: periods}, histRepo: repo, fundCfg: backfill216Cfg(true)}
	resp := backfillORCL(t, svc, &marketdatav1.BackfillFundamentalsRequest{})
	got := repo.store[stateKey("ORCL", "Q1-2027", "quarterly")]
	if got == nil || !f64Is(got.PERatio, 350/(1.0+1.5+2.0+2.5)) {
		t.Fatalf("inserted Q1-2027 = %+v, want pe_ratio 50 (350 over the four quarters' EPS 7.0)", got)
	}
	if resp.GetPeriodsWritten() != 1 || len(repo.updates) != 0 {
		t.Errorf("periods_written %d, in-place updates %v; want only the one insert", resp.GetPeriodsWritten(), repo.updates)
	}
}

// @AC-4: with the two corrected periods stored, a point-in-time read returns only figures filed
// strictly before the as-of date. Characterization: the read path is unchanged by feature 348.
func TestGetHistoricalFundamentals_CorrectedPeriodsReadBoundary_AC4_feature348(t *testing.T) {
	early, late := orclQ1FY26(), orclQ1FY27()
	early.Symbol, late.Symbol = "ORCL", "ORCL"
	svc := &MarketDataService{histRepo: &fakeHistRepo{queryRows: []source.HistoricalFundamentalsPeriod{early, late}}}
	read := func(asOf time.Time) []*marketdatav1.HistoricalFundamentalsPeriod {
		t.Helper()
		resp, err := svc.GetHistoricalFundamentals(context.Background(), &marketdatav1.GetHistoricalFundamentalsRequest{Symbol: "ORCL", AsOfDate: timestamppb.New(asOf)})
		if err != nil {
			t.Fatalf("GetHistoricalFundamentals(as-of %s): %v", asOf.Format(time.DateOnly), err)
		}
		return resp.GetPeriods()
	}

	got := read(hfDate(2025, 10, 1))
	if len(got) != 1 || got[0].GetPeriodEnd().AsTime().Format(time.DateOnly) != "2025-08-31" || got[0].GetExtraMetrics()["stockholders_equity"] != 24154e6 {
		t.Fatalf("as of 2025-10-01: %v, want only the quarter ended 2025-08-31 with equity 24154000000", got)
	}
	if n := len(read(hfDate(2025, 9, 10))); n != 0 {
		t.Errorf("as of 2025-09-10 (its filed_date): %d periods, want 0", n)
	}
	if got := read(hfDate(2025, 9, 11)); len(got) != 1 || got[0].GetFiledDate().AsTime().Format(time.DateOnly) != "2025-09-10" {
		t.Errorf("as of 2025-09-11: %v, want the quarter filed 2025-09-10", got)
	}
}

// ── feature 196: deprecated Bar.timeframe string omitted on the source-bar response paths ────────

// TestBatchGetBars_ColdPathOmitsDeprecatedTimeframe — source bars (barFromAlpaca keeps the string
// because InsertBars persists it) must not carry it once returned to the caller.
func TestBatchGetBars_ColdPathOmitsDeprecatedTimeframe(t *testing.T) {
	barsSrc := &fakeBatchBarsSource{bars: map[string][]*marketdatav1.Bar{
		"AAPL": {{Symbol: "AAPL", Time: timestamppb.New(time.Unix(1000, 0)), Close: 1, Timeframe: "1d", TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY}}, //nolint:staticcheck // SA1019: source bars carry the deprecated string (feature 196 EXCLUDE edge)
	}}
	reg := source.NewRegistry()
	reg.Register("alpaca", barsSrc)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}

	resp, err := svc.BatchGetBars(context.Background(), &marketdatav1.BatchGetBarsRequest{
		Symbols: []string{"AAPL"}, Timeframe: "1d", //nolint:staticcheck // SA1019: request still sets the deprecated string timeframe (322 deprecation window)
		Start: timestamppb.New(time.Unix(0, 0)), End: timestamppb.New(time.Unix(10000, 0)),
	})
	if err != nil {
		t.Fatalf("BatchGetBars: %v", err)
	}
	if len(resp.Results) != 1 || len(resp.Results[0].Bars) != 1 {
		t.Fatalf("expected one AAPL bar, got %v", resp.Results)
	}
	bar := resp.Results[0].Bars[0]
	if bar.Timeframe != "" { //nolint:staticcheck // SA1019: asserting the deprecated string timeframe field is omitted (feature 196)
		t.Errorf("expected deprecated Timeframe string omitted, got %q", bar.Timeframe) //nolint:staticcheck // SA1019: see above
	}
	if bar.TimeframeEnum != commonv1.Timeframe_TIMEFRAME_1DAY {
		t.Errorf("expected TimeframeEnum=TIMEFRAME_1DAY, got %v", bar.TimeframeEnum)
	}
}

// TestTruncateBars_OmitsDeprecatedTimeframe — the GetBars cache-write-failure fallback returns
// source bars directly, so it is a response edge too.
func TestTruncateBars_OmitsDeprecatedTimeframe(t *testing.T) {
	live := []*marketdatav1.Bar{
		{Symbol: "AAPL", Timeframe: "1d", TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY}, //nolint:staticcheck // SA1019: source bars carry the deprecated string (feature 196 EXCLUDE edge)
		{Symbol: "AAPL", Timeframe: "1d", TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY}, //nolint:staticcheck // SA1019: see above
	}
	for _, recent := range []bool{true, false} {
		for _, b := range truncateBars(live, 1, recent) {
			if b.Timeframe != "" { //nolint:staticcheck // SA1019: asserting the deprecated string timeframe field is omitted (feature 196)
				t.Errorf("recent=%v: expected deprecated Timeframe string omitted, got %q", recent, b.Timeframe) //nolint:staticcheck // SA1019: see above
			}
			if b.TimeframeEnum != commonv1.Timeframe_TIMEFRAME_1DAY {
				t.Errorf("recent=%v: expected TimeframeEnum kept, got %v", recent, b.TimeframeEnum)
			}
		}
	}
}

// ── feature 215: fundamentals absence (NotFound/omit) vs outage vs kill switch ─────────────────

// absenceSvc wires an edgar-mode service whose historical store holds a producible BABA period and
// no SCHD history; cfg/vendor vary per case.
func absenceSvc(cfg *fakeCfg, vendor source.FundamentalsSource) (*MarketDataService, *fakeFundRepo) {
	svc, repo := edgarSnapshotSvc(nil, &marketdatav1.Quote{Symbol: "BABA", AskPrice: 101, BidPrice: 99}, cfg, vendor, "finnhub")
	svc.histRepo = &fakeHistRepo{latestBy: map[string]*source.HistoricalFundamentalsPeriod{"BABA": babaEdgarPeriod()}}
	return svc, repo
}

func edgarCfg(edgarOn, finnhubOn bool) *fakeCfg {
	cfg := enabledCfg("finnhub")
	cfg.strings = map[string]string{"fundamentals.snapshot_source": "edgar"}
	cfg.bools["edgar.enabled"] = edgarOn
	cfg.bools["finnhub.enabled"] = finnhubOn
	cfg.bools["fmp.enabled"] = false
	return cfg
}

// @AC-7: edgar on, vendors off — an un-producible symbol is omitted from Multi (not a batch failure)
// and is NotFound on the single RPC.
func TestFundamentals_EdgarNoSnapshotIsNotFound_feature215(t *testing.T) {
	svc, _ := absenceSvc(edgarCfg(true, false), nil)

	multi, err := svc.GetFundamentalsMulti(context.Background(), []string{"SCHD", "BABA"})
	if err != nil {
		t.Fatalf("Multi: %v (an absent symbol must be omitted, not fail the batch)", err)
	}
	if len(multi) != 1 || multi[0].Symbol != "BABA" {
		t.Fatalf("Multi = %+v, want only BABA", multi)
	}
	_, err = svc.GetFundamentals(context.Background(), "SCHD")
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("single SCHD code = %v (%v), want NotFound", connect.CodeOf(err), err)
	}
}

// Vendor absence (ErrNoFundamentals) → NotFound in vendor mode and via the edgar fallback; an
// unwrapped vendor error stays Unavailable (outage is not absence, FR-8).
func TestFundamentals_VendorNoFundamentalsIsNotFound_feature215(t *testing.T) {
	absent := fmt.Errorf("vendor: no fundamentals for %q: %w", "SCHD", source.ErrNoFundamentals)
	cases := []struct {
		name     string
		cfg      *fakeCfg
		respErr  error
		wantCode connect.Code
	}{
		{"vendor mode absence", enabledCfg("finnhub"), absent, connect.CodeNotFound},
		{"edgar fallback absence", edgarCfg(true, true), absent, connect.CodeNotFound},
		{"vendor mode outage", enabledCfg("finnhub"), fmt.Errorf("finnhub: /stock/metric returned HTTP 503"), connect.CodeUnavailable},
		{"edgar fallback outage", edgarCfg(true, true), fmt.Errorf("finnhub: /stock/metric returned HTTP 503"), connect.CodeUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := absenceSvc(tc.cfg, &fakeFundSource{respErr: tc.respErr})
			_, err := svc.GetFundamentals(context.Background(), "SCHD")
			if got := connect.CodeOf(err); got != tc.wantCode {
				t.Fatalf("code = %v (%v), want %v", got, err, tc.wantCode)
			}
		})
	}
	t.Run("edgar fallback absence omitted from Multi", func(t *testing.T) {
		svc, _ := absenceSvc(edgarCfg(true, true), &fakeFundSource{respErr: absent})
		multi, err := svc.GetFundamentalsMulti(context.Background(), []string{"SCHD", "BABA"})
		if err != nil || len(multi) != 1 || multi[0].Symbol != "BABA" {
			t.Fatalf("Multi = %+v, %v; want only BABA, nil", multi, err)
		}
	})
	t.Run("edgar fallback outage aborts Multi", func(t *testing.T) {
		svc, _ := absenceSvc(edgarCfg(true, true), &fakeFundSource{respErr: errors.New("transport down")})
		_, err := svc.GetFundamentalsMulti(context.Background(), []string{"SCHD", "BABA"})
		if connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("Multi code = %v (%v), want Unavailable", connect.CodeOf(err), err)
		}
	})
}

// The global kill switch stays FailedPrecondition on both RPCs (deliberate all-off, not absence).
func TestFundamentals_EdgarKillSwitchBothRPCs_feature215(t *testing.T) {
	svc, _ := absenceSvc(edgarCfg(false, true), &fakeFundSource{resp: &source.Fundamentals{}})
	if _, err := svc.GetFundamentals(context.Background(), "SCHD"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("single code = %v, want FailedPrecondition", connect.CodeOf(err))
	}
	if _, err := svc.GetFundamentalsMulti(context.Background(), []string{"SCHD", "BABA"}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("multi code = %v, want FailedPrecondition", connect.CodeOf(err))
	}
}

// A vendor at its cap with no cached row is ResourceExhausted on the single RPC and aborts Multi under
// the edgar fallback (quota is an outage, never omitted as absence).
func TestFundamentals_QuotaExhaustedNotOmitted_feature215(t *testing.T) {
	svc, repo := absenceSvc(edgarCfg(true, true), &fakeFundSource{resp: &source.Fundamentals{}})
	repo.sinceBySource["finnhub"] = 20 // == finnhub symbols_per_minute
	if _, err := svc.GetFundamentals(context.Background(), "SCHD"); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("single code = %v, want ResourceExhausted", connect.CodeOf(err))
	}
	if _, err := svc.GetFundamentalsMulti(context.Background(), []string{"SCHD", "BABA"}); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("multi code = %v, want ResourceExhausted (abort, not omit)", connect.CodeOf(err))
	}
}

func TestAtQuotaAlertThreshold_feature215(t *testing.T) {
	cases := []struct {
		count, cap int
		want       bool
	}{{0, 0, false}, {79, 100, false}, {80, 100, true}, {100, 100, true}}
	for _, tc := range cases {
		if got := atQuotaAlertThreshold(tc.count, tc.cap); got != tc.want {
			t.Errorf("atQuotaAlertThreshold(%d,%d) = %v, want %v", tc.count, tc.cap, got, tc.want)
		}
	}
}

// ── feature 229: windowed quote reads, cache-age guard, detached cold budget, partial result ──

// fakeQuoteStore mirrors the repo's `time >= since` window so service tests can prove AC-2 without a database.
type fakeQuoteStore struct {
	mu       sync.Mutex
	rows     map[string]*marketdatav1.Quote
	inserts  []*marketdatav1.Quote
	gotSince time.Time
}

func (f *fakeQuoteStore) GetLatestQuotesBatch(_ context.Context, symbols []string, since time.Time) (map[string]*marketdatav1.Quote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotSince = since
	out := map[string]*marketdatav1.Quote{}
	for _, sym := range symbols {
		if q, ok := f.rows[sym]; ok && !q.GetTime().AsTime().Before(since) {
			out[sym] = q
		}
	}
	return out, nil
}

func (f *fakeQuoteStore) InsertQuote(_ context.Context, q *marketdatav1.Quote) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserts = append(f.inserts, q)
	return nil
}

func newQuoteSvc(fake *fakeMultiSource, store *fakeQuoteStore, cfg fakeIntGetter) *MarketDataService {
	reg := source.NewRegistry()
	reg.Register("alpaca", fake)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), budgetCfg: cfg}
	if store != nil {
		svc.quoteStore = store
	}
	return svc
}

// guardedGetLatestQuotes fails the test instead of hanging when GetLatestQuotes never returns.
func guardedGetLatestQuotes(t *testing.T, svc *MarketDataService, ctx context.Context, symbols []string) (map[string]*marketdatav1.Quote, time.Duration, error) {
	t.Helper()
	type result struct {
		out []*marketdatav1.Quote
		err error
	}
	ch := make(chan result, 1)
	start := time.Now()
	go func() {
		out, err := svc.GetLatestQuotes(ctx, symbols)
		ch <- result{out, err}
	}()
	select {
	case r := <-ch:
		bySym := map[string]*marketdatav1.Quote{}
		for _, q := range r.out {
			bySym[q.Symbol] = q
		}
		return bySym, time.Since(start), r.err
	case <-time.After(5 * time.Second):
		t.Fatal("GetLatestQuotes did not return within the 5s hang guard")
		return nil, 0, nil
	}
}

func quoteAt(sym string, at time.Time) *marketdatav1.Quote {
	return &marketdatav1.Quote{Symbol: sym, AskPrice: 101, BidPrice: 100, Time: timestamppb.New(at)}
}

// @AC-2: a stored quote older than the 168h window is not served; the symbol goes to the live source.
func TestGetLatestQuotes_AC2_WindowedWarmRead(t *testing.T) {
	store := &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{
		"AAPL": quoteAt("AAPL", time.Now().Add(-2*time.Hour)),
		"MSFT": quoteAt("MSFT", time.Now().Add(-200*time.Hour)),
	}}
	fake := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{}}
	svc := newQuoteSvc(fake, store, fakeIntGetter{"quotes.latest_lookback_hours": 168})
	svc.warmSymbols = warmSetAt(time.Now(), "AAPL", "MSFT")

	got, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{"AAPL", "MSFT"})
	if err != nil {
		t.Fatalf("GetLatestQuotes: %v", err)
	}
	if got["AAPL"] == nil {
		t.Fatal("AAPL (2h old) must be served from the cache")
	}
	if len(fake.requested) != 1 || len(fake.requested[0]) != 1 || fake.requested[0][0] != "MSFT" {
		t.Fatalf("only MSFT (outside the window) should go live, got %v", fake.requested)
	}
	if d := store.gotSince.Sub(time.Now().Add(-168 * time.Hour)); d > time.Second || d < -time.Second {
		t.Fatalf("warm read since = %v, want now-168h", store.gotSince)
	}
}

// @AC-3: cancelling the first caller does not fail a second caller coalesced onto the same cold fetch.
func TestGetLatestQuotes_AC3_DetachedFromFirstCallerCancel(t *testing.T) {
	fake := &fakeMultiSource{
		quotes: map[string]*marketdatav1.Quote{
			"AAPL": quoteAt("AAPL", time.Now()), "MSFT": quoteAt("MSFT", time.Now()),
		},
		started:   make(chan struct{}),
		release:   make(chan struct{}),
		honourCtx: true,
	}
	svc := newQuoteSvc(fake, nil, nil)

	ctx1, cancel1 := context.WithCancel(context.Background())
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		_, _ = svc.GetLatestQuotes(ctx1, []string{"AAPL", "MSFT"})
	}()
	<-fake.started
	type res struct {
		got map[string]*marketdatav1.Quote
		err error
	}
	ch2 := make(chan res, 1)
	go func() {
		got, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{"AAPL", "MSFT"})
		ch2 <- res{got, err}
	}()
	time.Sleep(25 * time.Millisecond) // caller 2 parks in singleflight.Do
	cancel1()
	time.Sleep(25 * time.Millisecond)
	close(fake.release)
	r := <-ch2
	<-done1

	if r.err != nil || r.got["AAPL"] == nil || r.got["MSFT"] == nil {
		t.Fatalf("second caller must get both quotes despite the leader's cancel, got %v err=%v", r.got, r.err)
	}
	if fake.calls != 1 {
		t.Fatalf("expected 1 upstream fetch, got %d", fake.calls)
	}
}

// @AC-7: a live quote outside the window (or with a zero time) is returned but never cached.
func TestGetLatestQuotes_AC7_OldLiveQuoteNotCached(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   time.Time
	}{
		{"200h old", time.Now().Add(-200 * time.Hour)},
		{"zero time", time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{}}
			fake := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{"HALT": quoteAt("HALT", tc.at)}}
			svc := newQuoteSvc(fake, store, fakeIntGetter{"quotes.latest_lookback_hours": 168})

			got, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{"HALT"})
			if err != nil || got["HALT"] == nil {
				t.Fatalf("HALT must be returned to the caller, got %v err=%v", got, err)
			}
			if len(store.inserts) != 0 {
				t.Fatalf("an out-of-window quote must not be cached, got %d inserts", len(store.inserts))
			}
		})
	}
	t.Run("in-window control is cached", func(t *testing.T) {
		store := &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{}}
		fake := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{"AAPL": quoteAt("AAPL", time.Now().Add(-time.Minute))}}
		svc := newQuoteSvc(fake, store, nil)
		if _, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{"AAPL"}); err != nil {
			t.Fatalf("GetLatestQuotes: %v", err)
		}
		if len(store.inserts) != 1 {
			t.Fatalf("a fresh cold quote must be cached, got %d inserts", len(store.inserts))
		}
	})
}

func TestCacheQuote_Guard(t *testing.T) {
	since := time.Now().Add(-time.Hour)
	store := &fakeQuoteStore{}
	svc := &MarketDataService{quoteStore: store}
	if err := svc.cacheQuote(context.Background(), &marketdatav1.Quote{Symbol: "NILT"}, since); err != nil || len(store.inserts) != 0 {
		t.Fatalf("nil time must not be cached (err=%v inserts=%d)", err, len(store.inserts))
	}
	if err := svc.cacheQuote(context.Background(), nil, since); err != nil || len(store.inserts) != 0 {
		t.Fatalf("nil quote must not be cached")
	}
	if err := (&MarketDataService{}).cacheQuote(context.Background(), quoteAt("X", time.Now()), since); err != nil {
		t.Fatalf("nil store must be a no-op, got %v", err)
	}
}

// @AC-8: a failed or timed-out cold fetch returns the warm subset with the cold symbols omitted, never an error.
func TestGetLatestQuotes_AC8_PartialOnColdFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		fake *fakeMultiSource
	}{
		{"error", &fakeMultiSource{err: errors.New("alpaca 503")}},
		{"no answer", &fakeMultiSource{honourCtx: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := installWarnRecorder(t)
			store := &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{"AAPL": quoteAt("AAPL", time.Now().Add(-2*time.Hour))}}
			svc := newQuoteSvc(tc.fake, store, fakeIntGetter{"quotes.batch_timeout_ms": 500})
			svc.warmSymbols = warmSetAt(time.Now(), "AAPL")

			got, elapsed, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{"AAPL", "MSFT"})
			if err != nil {
				t.Fatalf("cold failure must not fail the batch: %v", err)
			}
			for _, req := range tc.fake.requested {
				if slices.Contains(req, "AAPL") {
					t.Fatalf("the warm symbol AAPL must be served from cache, not fetched: %v", tc.fake.requested)
				}
			}
			if got["AAPL"] == nil || got["MSFT"] != nil || len(got) != 1 {
				t.Fatalf("want AAPL only (MSFT omitted, never zero), got %v", got)
			}
			w := rec.find("GetLatestQuotes: cold fetch failed")
			if w == nil || w.attrs["cold"] != "1" || w.attrs["error"] == "" {
				t.Fatalf("want at least one cold-fetch WARN with cold=1 and an error, got %+v", w)
			}
			if elapsed > 1500*time.Millisecond {
				t.Fatalf("cold fetch must be bounded by the 500ms budget, took %v", elapsed)
			}
		})
	}
}

func TestResolveQuoteTunables(t *testing.T) {
	if got := resolveQuoteLookback(nil); got != 168*time.Hour {
		t.Fatalf("lookback nil = %v", got)
	}
	for v, want := range map[int64]time.Duration{0: 168 * time.Hour, -1: 168 * time.Hour, 24: 24 * time.Hour} {
		if got := resolveQuoteLookback(fakeIntGetter{"quotes.latest_lookback_hours": v}); got != want {
			t.Fatalf("lookback %d = %v, want %v", v, got, want)
		}
	}
	if got := resolveQuoteBatchBudget(nil); got != 2500*time.Millisecond {
		t.Fatalf("budget nil = %v", got)
	}
	for v, want := range map[int64]time.Duration{0: 2500 * time.Millisecond, 500: 500 * time.Millisecond} {
		if got := resolveQuoteBatchBudget(fakeIntGetter{"quotes.batch_timeout_ms": v}); got != want {
			t.Fatalf("budget %d = %v, want %v", v, got, want)
		}
	}
	if got := resolveQuoteRetentionDays(nil); got != 90 {
		t.Fatalf("retention nil = %d", got)
	}
	for v, want := range map[int64]int64{0: 90, 31: 31, 7: 7} {
		if got := resolveQuoteRetentionDays(fakeIntGetter{"retention.quotes_days": v}); got != want {
			t.Fatalf("retention %d = %d, want %d (no clamp)", v, got, want)
		}
	}
}

// fakeRetention records the cutoff and the per-run deadline the retention step passes to the repo.
// StartQuoteRetention's 1h ticker is not driven here; its ctx.Done exit mirrors the reviewed StartWarmQuotePoller shape.
type fakeRetention struct {
	calls       int
	cutoff      time.Time
	hadDeadline bool
	deadline    time.Time
	n           int64
	err         error
}

func (f *fakeRetention) DropQuoteChunksBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	f.calls++
	f.cutoff = cutoff
	f.deadline, f.hadDeadline = ctx.Deadline()
	return f.n, f.err
}

// @AC-4: the retention step drops up to now - quotes_days, never inside the read window, and never panics.
func TestRunQuoteRetentionStep(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

	t.Run("AC-4 cutoff", func(t *testing.T) {
		fr := &fakeRetention{n: 1}
		svc := &MarketDataService{retention: fr, budgetCfg: fakeIntGetter{
			"retention.quotes_days": 90, "quotes.latest_lookback_hours": 168}}
		start := time.Now()
		svc.runQuoteRetentionStep(context.Background(), now)
		if fr.calls != 1 || !fr.cutoff.Equal(now.Add(-90*24*time.Hour)) {
			t.Fatalf("want 1 call with cutoff now-90d, got calls=%d cutoff=%v", fr.calls, fr.cutoff)
		}
		if !fr.hadDeadline || fr.deadline.Sub(start) > quoteRetentionBackstop+time.Second {
			t.Fatalf("drop must run under the 30s backstop, deadline=%v had=%v", fr.deadline, fr.hadDeadline)
		}
	})

	for _, tc := range []struct {
		days, lookback int64
		wantCalls      int
	}{{7, 168, 0}, {7, 200, 0}, {8, 168, 1}} {
		t.Run(fmt.Sprintf("guard days=%d lookback=%d", tc.days, tc.lookback), func(t *testing.T) {
			rec := installWarnRecorder(t)
			fr := &fakeRetention{}
			svc := &MarketDataService{retention: fr, budgetCfg: fakeIntGetter{
				"retention.quotes_days": tc.days, "quotes.latest_lookback_hours": tc.lookback}}
			svc.runQuoteRetentionStep(context.Background(), now)
			if fr.calls != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", fr.calls, tc.wantCalls)
			}
			skipped := rec.find("quote retention skipped: retention within lookback window") != nil
			if skipped != (tc.wantCalls == 0) {
				t.Fatalf("skip WARN logged=%v, want %v", skipped, tc.wantCalls == 0)
			}
		})
	}

	t.Run("defaults", func(t *testing.T) {
		fr := &fakeRetention{}
		(&MarketDataService{retention: fr}).runQuoteRetentionStep(context.Background(), now)
		if fr.calls != 1 || !fr.cutoff.Equal(now.Add(-90*24*time.Hour)) {
			t.Fatalf("nil config must default to 90d, got calls=%d cutoff=%v", fr.calls, fr.cutoff)
		}
	})

	t.Run("error is logged, not raised", func(t *testing.T) {
		rec := installWarnRecorder(t)
		fr := &fakeRetention{err: errors.New("permission denied for hypertable")}
		(&MarketDataService{retention: fr}).runQuoteRetentionStep(context.Background(), now)
		if rec.find("quote retention failed") == nil {
			t.Fatal("a drop error must be logged as WARN")
		}
	})

	t.Run("nil seam", func(t *testing.T) {
		rec := installWarnRecorder(t)
		(&MarketDataService{}).runQuoteRetentionStep(context.Background(), now)
		if len(rec.recs) != 0 {
			t.Fatalf("nil retention seam must be a silent no-op, got %+v", rec.recs)
		}
	})
}

// ── feature 231: valuation mark ──

type closeRow struct {
	close float64
	at    time.Time
}

// fakeDailyCloseReader mirrors the repo's `time >= since` window; block/waitFor drive the AC-11/12/15 timing cases.
type fakeDailyCloseReader struct {
	mu       sync.Mutex
	rows     map[string]closeRow
	gotSince time.Time
	calls    int
	once     sync.Once
	entered  chan struct{} // closed on the first call, when non-nil
	waitFor  <-chan struct{}
	block    bool
	err      error
}

func (f *fakeDailyCloseReader) GetLatestDailyClosesBatch(ctx context.Context, symbols []string, since time.Time) (map[string]float64, error) {
	f.mu.Lock()
	f.calls++
	f.gotSince = since
	f.mu.Unlock()
	if f.entered != nil {
		f.once.Do(func() { close(f.entered) })
	}
	if f.waitFor != nil {
		select {
		case <-f.waitFor:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]float64{}
	for _, sym := range symbols {
		if r, ok := f.rows[sym]; ok && !r.at.Before(since) {
			out[sym] = r.close
		}
	}
	return out, nil
}

func liveQuote(sym string, ask, bid float64) *marketdatav1.Quote {
	return &marketdatav1.Quote{Symbol: sym, AskPrice: ask, BidPrice: bid, Time: timestamppb.Now()}
}

func newMarkSvc(multi *fakeMultiSource, store *fakeQuoteStore, cfg fakeIntGetter, closes *fakeDailyCloseReader) *MarketDataService {
	svc := newQuoteSvc(multi, store, cfg)
	if closes != nil {
		svc.dailyCloses = closes
	}
	return svc
}

func lyftCloseAgo(d time.Duration) map[string]closeRow {
	return map[string]closeRow{testdata.Lyft: {close: testdata.LyftDailyClose, at: time.Now().Add(-d)}}
}

// @AC-1: a one-sided quote (either side) is marked at the stored daily close; the raw sides are untouched.
func TestGetLatestQuotes_AC1_OneSidedMarkedAtDailyClose(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ask, bid float64
	}{
		{"bid_zero", testdata.LyftLoneSide, 0},
		{"ask_zero", 0, testdata.LyftLoneSide},
	} {
		t.Run(tc.name, func(t *testing.T) {
			multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Lyft: liveQuote(testdata.Lyft, tc.ask, tc.bid)}}
			svc := newMarkSvc(multi, nil, fakeIntGetter{}, &fakeDailyCloseReader{rows: lyftCloseAgo(24 * time.Hour)})
			got, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft})
			if err != nil {
				t.Fatalf("GetLatestQuotes: %v", err)
			}
			q := got[testdata.Lyft]
			if q == nil || q.MarkPrice == nil || *q.MarkPrice != testdata.LyftDailyClose {
				t.Fatalf("expected mark %v, got %+v", testdata.LyftDailyClose, q)
			}
			if q.AskPrice != tc.ask || q.BidPrice != tc.bid {
				t.Fatalf("raw sides changed: ask %v bid %v", q.AskPrice, q.BidPrice)
			}
		})
	}
}

// @AC-5: a two-sided quote's mark is its mid, not the stored close.
func TestGetLatestQuotes_AC5_TwoSidedMarkIsMid(t *testing.T) {
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{
		testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftTwoSidedAsk, testdata.LyftTwoSidedBid)}}
	svc := newMarkSvc(multi, nil, fakeIntGetter{}, &fakeDailyCloseReader{rows: lyftCloseAgo(24 * time.Hour)})
	got, _, _ := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft})
	want := (testdata.LyftTwoSidedAsk + testdata.LyftTwoSidedBid) / 2
	if q := got[testdata.Lyft]; q == nil || q.MarkPrice == nil || math.Abs(*q.MarkPrice-want) > 1e-9 {
		t.Fatalf("expected mid mark %v, got %+v", want, q)
	}
}

// @AC-6: a one-sided quote whose only close is older than the bound has no mark.
func TestGetLatestQuotes_AC6_StaleCloseLeavesMarkUnset(t *testing.T) {
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Elwt: liveQuote(testdata.Elwt, testdata.ElwtAsk, 0)}}
	closes := &fakeDailyCloseReader{rows: map[string]closeRow{testdata.Elwt: {close: testdata.ElwtDailyClose, at: time.Now().Add(-200 * time.Hour)}}}
	svc := newMarkSvc(multi, nil, fakeIntGetter{"quotes.mark_close_max_age_hours": testdata.MarkCloseMaxAgeHours}, closes)
	got, _, _ := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Elwt})
	if q := got[testdata.Elwt]; q == nil || q.MarkPrice != nil {
		t.Fatalf("expected ELWT returned with no mark, got %+v", q)
	}
}

// @AC-7: only a close inside the staleness bound becomes the mark; the bound is now − 168h.
func TestGetLatestQuotes_AC7_StalenessBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows map[string]closeRow
		want *float64
	}{
		{"167h", lyftCloseAgo(167 * time.Hour), f64p(testdata.LyftDailyClose)},
		{"169h", lyftCloseAgo(169 * time.Hour), nil},
		{"absent", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0)}}
			closes := &fakeDailyCloseReader{rows: tc.rows}
			svc := newMarkSvc(multi, nil, fakeIntGetter{}, closes)
			got, _, _ := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft})
			q := got[testdata.Lyft]
			if q == nil || q.AskPrice != testdata.LyftLoneSide || q.BidPrice != 0 {
				t.Fatalf("raw quote not returned intact: %+v", q)
			}
			if (tc.want == nil) != (q.MarkPrice == nil) || (tc.want != nil && *q.MarkPrice != *tc.want) {
				t.Fatalf("mark = %v, want %v", q.MarkPrice, tc.want)
			}
			wantSince := time.Now().Add(-testdata.MarkCloseMaxAgeHours * time.Hour)
			if d := closes.gotSince.Sub(wantSince); d > time.Second || d < -time.Second {
				t.Fatalf("since = %v, want ≈ %v", closes.gotSince, wantSince)
			}
		})
	}
}

// @AC-11: a failed close lookup keeps two-sided marks, leaves one-sided marks unset, and WARNs.
func TestGetLatestQuotes_AC11_LookupFailureKeepsTwoSidedMarks(t *testing.T) {
	for _, tc := range []struct {
		name   string
		closes *fakeDailyCloseReader
	}{
		{"timeout", &fakeDailyCloseReader{block: true}},
		{"error", &fakeDailyCloseReader{err: errors.New("pool exhausted")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := installWarnRecorder(t)
			now := timestamppb.Now()
			store := &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{
				testdata.Lyft: {Symbol: testdata.Lyft, AskPrice: testdata.LyftLoneSide, Time: now},
				testdata.Msft: {Symbol: testdata.Msft, AskPrice: testdata.MsftAsk, BidPrice: testdata.MsftBid, Time: now},
			}}
			svc := newMarkSvc(&fakeMultiSource{}, store, fakeIntGetter{"quotes.mark_timeout_ms": 100}, tc.closes)
			svc.warmSymbols = warmSetAt(time.Now(), testdata.Lyft, testdata.Msft)
			got, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft, testdata.Msft})
			if err != nil {
				t.Fatalf("GetLatestQuotes: %v", err)
			}
			wantMsft := (testdata.MsftAsk + testdata.MsftBid) / 2
			if q := got[testdata.Msft]; q == nil || q.MarkPrice == nil || math.Abs(*q.MarkPrice-wantMsft) > 1e-9 {
				t.Fatalf("MSFT mark: want %v, got %+v", wantMsft, q)
			}
			if q := got[testdata.Lyft]; q == nil || q.MarkPrice != nil {
				t.Fatalf("LYFT: want returned with no mark, got %+v", q)
			}
			w := rec.find("GetLatestQuotes: mark lookup failed")
			if w == nil {
				t.Fatal("expected WARN GetLatestQuotes: mark lookup failed")
			}
			if _, ok := w.attrs["error"]; !ok {
				t.Fatalf("WARN missing error attr: %v", w.attrs)
			}
		})
	}
}

// @AC-12: the close lookup runs concurrently with the cold fetch — each fake waits for the other to start, so
// cold-first serial deadlocks (the guard fails it) and close-first serial times the lookup out (mark nil).
func TestGetLatestQuotes_AC12_CloseLookupConcurrentWithColdFetch(t *testing.T) {
	closes := &fakeDailyCloseReader{rows: lyftCloseAgo(24 * time.Hour), entered: make(chan struct{})}
	multi := &fakeMultiSource{
		quotes:  map[string]*marketdatav1.Quote{testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0)},
		started: make(chan struct{}),
		release: closes.entered,
	}
	closes.waitFor = multi.started
	svc := newMarkSvc(multi, nil, fakeIntGetter{"quotes.mark_timeout_ms": 2500}, closes)
	got, _, err := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft})
	if err != nil {
		t.Fatalf("GetLatestQuotes: %v", err)
	}
	if q := got[testdata.Lyft]; q == nil || q.MarkPrice == nil || *q.MarkPrice != testdata.LyftDailyClose {
		t.Fatalf("expected LYFT mark %v, got %+v", testdata.LyftDailyClose, q)
	}
}

// @AC-15: a hanging close lookup is bounded by mark_timeout_ms.
func TestGetLatestQuotes_AC15_HangingLookupBounded(t *testing.T) {
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0)}}
	svc := newMarkSvc(multi, nil, fakeIntGetter{"quotes.mark_timeout_ms": 100}, &fakeDailyCloseReader{block: true})
	got, elapsed, _ := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft})
	if q := got[testdata.Lyft]; q == nil || q.MarkPrice != nil {
		t.Fatalf("expected LYFT with no mark, got %+v", q)
	}
	if elapsed >= time.Second {
		t.Fatalf("expected < 1s with a 100ms mark budget, took %v", elapsed)
	}
}

// Cold quotes are shared across singleflight waiters and the store returns its own pointers: never mutate them.
func TestGetLatestQuotes_MarkDoesNotMutateSharedQuotes(t *testing.T) {
	coldQ := liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0)
	warmQ := &marketdatav1.Quote{Symbol: testdata.Msft, AskPrice: testdata.MsftAsk, BidPrice: testdata.MsftBid, Time: timestamppb.Now()}
	store := &fakeQuoteStore{rows: map[string]*marketdatav1.Quote{testdata.Msft: warmQ}}
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Lyft: coldQ}}
	svc := newMarkSvc(multi, store, fakeIntGetter{}, &fakeDailyCloseReader{rows: lyftCloseAgo(24 * time.Hour)})
	svc.warmSymbols = warmSetAt(time.Now(), testdata.Msft)
	got, _, _ := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft, testdata.Msft})
	if got[testdata.Lyft].GetMarkPrice() == 0 || got[testdata.Msft].GetMarkPrice() == 0 {
		t.Fatalf("expected both returned quotes marked, got %+v", got)
	}
	if coldQ.MarkPrice != nil || warmQ.MarkPrice != nil {
		t.Fatalf("shared quote pointers mutated: cold %v warm %v", coldQ.MarkPrice, warmQ.MarkPrice)
	}
}

// Without a close reader (test literals / no repo) marks are mid-only: two-sided → mid, one-sided → unset.
func TestGetLatestQuotes_NilCloseReaderMidOnly(t *testing.T) {
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{
		testdata.Msft: liveQuote(testdata.Msft, testdata.MsftAsk, testdata.MsftBid),
		testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0),
	}}
	svc := newMarkSvc(multi, nil, fakeIntGetter{}, nil)
	got, _, _ := guardedGetLatestQuotes(t, svc, context.Background(), []string{testdata.Lyft, testdata.Msft})
	if want := (testdata.MsftAsk + testdata.MsftBid) / 2; math.Abs(got[testdata.Msft].GetMarkPrice()-want) > 1e-9 {
		t.Fatalf("MSFT mark %v, want %v", got[testdata.Msft].GetMarkPrice(), want)
	}
	if got[testdata.Lyft].MarkPrice != nil {
		t.Fatalf("LYFT one-sided must stay unmarked without a close reader, got %v", *got[testdata.Lyft].MarkPrice)
	}
}

func TestResolveMarkTunables(t *testing.T) {
	if got := resolveQuoteMarkBudget(nil); got != 500*time.Millisecond {
		t.Fatalf("mark budget nil = %v", got)
	}
	for v, want := range map[int64]time.Duration{0: 500 * time.Millisecond, -1: 500 * time.Millisecond, 100: 100 * time.Millisecond} {
		if got := resolveQuoteMarkBudget(fakeIntGetter{"quotes.mark_timeout_ms": v}); got != want {
			t.Fatalf("mark budget %d = %v, want %v", v, got, want)
		}
	}
	if got := resolveMarkCloseMaxAge(nil); got != 168*time.Hour {
		t.Fatalf("max age nil = %v", got)
	}
	for v, want := range map[int64]time.Duration{0: 168 * time.Hour, 120: 120 * time.Hour} {
		if got := resolveMarkCloseMaxAge(fakeIntGetter{"quotes.mark_close_max_age_hours": v}); got != want {
			t.Fatalf("max age %d = %v, want %v", v, got, want)
		}
	}
}

// ── feature 231: EDGAR snapshot priced from the quote mark ──

func markEdgarPeriod(sym string) *source.HistoricalFundamentalsPeriod {
	return &source.HistoricalFundamentalsPeriod{
		Symbol: sym, FiscalPeriod: "FY2026", PeriodType: "annual",
		PeriodEnd: hfDate(2026, 6, 30), FiledDate: hfDate(2026, 8, 1),
		PBRatio: f64p(2.0), MarketCap: f64p(7e9), Price: f64p(testdata.LyftFiledClose), Currency: "USD", Source: "edgar",
	}
}

func markEdgarCfg(enabled bool) *fakeCfg {
	return &fakeCfg{
		strings: map[string]string{"fundamentals.snapshot_source": "edgar"},
		bools:   map[string]bool{"edgar.enabled": enabled},
		ints:    map[string]int64{"edgar.cache_ttl_hours": 24},
	}
}

// @AC-4: the EDGAR snapshot is priced from the quote mark; a missing mark falls back to the filed close uncached.
func TestGetFundamentals_AC4_EdgarPricedFromMark(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ask, bid  float64
		closeAge  time.Duration
		wantPrice float64
		wantUps   int
	}{
		{"one_sided_close_24h", testdata.LyftLoneSide, 0, 24 * time.Hour, testdata.LyftDailyClose, 1},
		{"two_sided_mid", testdata.LyftTwoSidedAsk, testdata.LyftTwoSidedBid, 24 * time.Hour, (testdata.LyftTwoSidedAsk + testdata.LyftTwoSidedBid) / 2, 1},
		{"one_sided_close_200h", testdata.LyftLoneSide, 0, 200 * time.Hour, testdata.LyftFiledClose, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, fundRepo := edgarSnapshotSvc(markEdgarPeriod(testdata.Lyft), liveQuote(testdata.Lyft, tc.ask, tc.bid), markEdgarCfg(true), nil, "finnhub")
			svc.dailyCloses = &fakeDailyCloseReader{rows: lyftCloseAgo(tc.closeAge)}
			f, err := svc.GetFundamentals(context.Background(), testdata.Lyft)
			if err != nil {
				t.Fatalf("GetFundamentals(edgar): %v", err)
			}
			if math.Abs(f.Price-tc.wantPrice) > 1e-9 {
				t.Fatalf("price = %v, want %v", f.Price, tc.wantPrice)
			}
			if fundRepo.upserts != tc.wantUps {
				t.Fatalf("edgar cache upserts = %d, want %d (a filed-close fallback must not be cached)", fundRepo.upserts, tc.wantUps)
			}
		})
	}
}

// @AC-10: edgar GetFundamentalsMulti prices all pending symbols with exactly one GetLatestQuotes call, matching single.
func TestGetFundamentalsMulti_AC10_OnePrefetchForPending(t *testing.T) {
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{
		testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0),
		testdata.Msft: liveQuote(testdata.Msft, testdata.MsftAsk, testdata.MsftBid),
	}}
	reg := source.NewRegistry()
	reg.Register("alpaca", multi)
	svc := &MarketDataService{
		registry: reg, warmSymbols: warmSetAt(time.Now()), fundRepo: newFakeFundRepo(),
		histRepo: &fakeHistRepo{latestBy: map[string]*source.HistoricalFundamentalsPeriod{
			testdata.Lyft: markEdgarPeriod(testdata.Lyft), testdata.Msft: markEdgarPeriod(testdata.Msft)}},
		fundCfg: markEdgarCfg(true), fundProvider: staticProvider("finnhub"), notify: &fakeNotify{},
		dailyCloses: &fakeDailyCloseReader{rows: lyftCloseAgo(24 * time.Hour)},
	}
	out, err := svc.GetFundamentalsMulti(context.Background(), []string{testdata.Lyft, testdata.Msft})
	if err != nil {
		t.Fatalf("GetFundamentalsMulti(edgar): %v", err)
	}
	if multi.calls != 1 || len(multi.requested) != 1 || strings.Join(multi.requested[0], ",") != "LYFT,MSFT" {
		t.Fatalf("expected one upstream quote call for [LYFT MSFT], got calls=%d requested=%v", multi.calls, multi.requested)
	}
	if len(out) != 2 || out[0].Symbol != testdata.Lyft || out[1].Symbol != testdata.Msft {
		t.Fatalf("expected input order [LYFT MSFT], got %v", out)
	}
	if out[0].Price != testdata.LyftDailyClose {
		t.Fatalf("LYFT price = %v, want %v", out[0].Price, testdata.LyftDailyClose)
	}
	if want := (testdata.MsftAsk + testdata.MsftBid) / 2; math.Abs(out[1].Price-want) > 1e-9 {
		t.Fatalf("MSFT price = %v, want %v", out[1].Price, want)
	}
}

// All symbols fresh in the edgar cache → no quote prefetch at all.
func TestGetFundamentalsMulti_EdgarAllCacheHitsSkipPrefetch(t *testing.T) {
	multi := &fakeMultiSource{}
	reg := source.NewRegistry()
	reg.Register("alpaca", multi)
	fundRepo := newFakeFundRepo()
	for _, sym := range []string{testdata.Lyft, testdata.Msft} {
		fundRepo.rows[sym] = &source.Fundamentals{Symbol: sym, Price: f64p(testdata.LyftDailyClose), Source: "edgar"}
		fundRepo.fetchedAt[sym] = time.Now()
	}
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), fundRepo: fundRepo,
		histRepo: &fakeHistRepo{}, fundCfg: markEdgarCfg(true), fundProvider: staticProvider("finnhub"), notify: &fakeNotify{}}
	out, err := svc.GetFundamentalsMulti(context.Background(), []string{testdata.Lyft, testdata.Msft})
	if err != nil || len(out) != 2 {
		t.Fatalf("expected both cached rows, got %v, %v", out, err)
	}
	if multi.calls != 0 {
		t.Fatalf("expected no quote prefetch for all-cache-hit, got %d calls", multi.calls)
	}
}

// The kill switch still aborts the Multi batch before any quote prefetch.
func TestGetFundamentalsMulti_EdgarKillSwitchAbortsBeforePrefetch(t *testing.T) {
	multi := &fakeMultiSource{}
	reg := source.NewRegistry()
	reg.Register("alpaca", multi)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), fundRepo: newFakeFundRepo(),
		histRepo: &fakeHistRepo{latest: markEdgarPeriod(testdata.Lyft)}, fundCfg: markEdgarCfg(false), fundProvider: staticProvider("finnhub"), notify: &fakeNotify{}}
	if _, err := svc.GetFundamentalsMulti(context.Background(), []string{testdata.Lyft}); err == nil {
		t.Fatal("expected the edgar kill switch to abort the Multi call")
	}
	if multi.calls != 0 {
		t.Fatalf("expected no quote prefetch after abort, got %d calls", multi.calls)
	}
}

// livePrice returns the quote mark, or nil when the quote has none.
func TestLivePrice_ReturnsMark(t *testing.T) {
	multi := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Lyft: liveQuote(testdata.Lyft, testdata.LyftLoneSide, 0)}}
	withClose := newMarkSvc(multi, nil, fakeIntGetter{}, &fakeDailyCloseReader{rows: lyftCloseAgo(24 * time.Hour)})
	if p := withClose.livePrice(context.Background(), testdata.Lyft); p == nil || *p != testdata.LyftDailyClose {
		t.Fatalf("livePrice = %v, want %v", p, testdata.LyftDailyClose)
	}
	noClose := newMarkSvc(multi, nil, fakeIntGetter{}, &fakeDailyCloseReader{})
	if p := noClose.livePrice(context.Background(), testdata.Lyft); p != nil {
		t.Fatalf("livePrice without a mark = %v, want nil", *p)
	}
}

// ── feature 240: BatchGetBars opt-in allow_partial ──────────────────────────────

// fakeBarsStore serves AAPL's three stored daily bars as the warm subset.
type fakeBarsStore struct{}

func (fakeBarsStore) QueryBarsBatch(_ context.Context, symbols []string, _ string, _, _ time.Time, _ int32) (map[string][]*marketdatav1.Bar, error) {
	out := map[string][]*marketdatav1.Bar{}
	for _, s := range symbols {
		if s == "AAPL" {
			for _, d := range []int{14, 15, 16} {
				out[s] = append(out[s], &marketdatav1.Bar{Symbol: "AAPL", Time: timestamppb.New(time.Date(2026, 10, d, 4, 0, 0, 0, time.UTC)), Close: 150})
			}
		}
	}
	return out, nil
}

func (fakeBarsStore) InsertBars(context.Context, []*marketdatav1.Bar) error { return nil }

// scriptedBarsSource runs fn for every cold fetch and counts the calls.
type scriptedBarsSource struct {
	*fakeBatchBarsSource
	calls atomic.Int32
	fn    func(ctx context.Context) (map[string][]*marketdatav1.Bar, error)
}

func (s *scriptedBarsSource) GetBarsMulti(ctx context.Context, _ []string, _ string, _, _ time.Time) (map[string][]*marketdatav1.Bar, error) {
	s.calls.Add(1)
	return s.fn(ctx)
}

var errColdFetch = errors.New("alpaca: 503 upstream")

func partialSvc(fn func(ctx context.Context) (map[string][]*marketdatav1.Bar, error)) (*MarketDataService, *scriptedBarsSource) {
	src := &scriptedBarsSource{fakeBatchBarsSource: &fakeBatchBarsSource{}, fn: fn}
	reg := source.NewRegistry()
	reg.Register("alpaca", src)
	return &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), barsStore: fakeBarsStore{}}, src
}

func batchReq(allowPartial bool) *marketdatav1.BatchGetBarsRequest {
	return &marketdatav1.BatchGetBarsRequest{
		Symbols: []string{"AAPL", "MSFT"}, Timeframe: "1d", AllowPartial: allowPartial, //nolint:staticcheck // SA1019: request still sets the deprecated string timeframe (322 deprecation window)
		Start: timestamppb.New(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)),
		End:   timestamppb.New(time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)),
	}
}

func hangUntilDone(ctx context.Context) (map[string][]*marketdatav1.Bar, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func assertOnlyWarmAAPL(t *testing.T, resp *marketdatav1.BatchGetBarsResponse, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("BatchGetBars: %v, want the warm subset with no error", err)
	}
	if len(resp.Results) != 1 || resp.Results[0].Symbol != "AAPL" || len(resp.Results[0].Bars) != 3 {
		t.Fatalf("results = %v, want only AAPL with its 3 stored bars", resp.Results)
	}
}

func TestBatchGetBars_AC53_PartialReturnsWarmOnColdError(t *testing.T) {
	svc, _ := partialSvc(func(context.Context) (map[string][]*marketdatav1.Bar, error) { return nil, errColdFetch })
	resp, err := svc.BatchGetBars(context.Background(), batchReq(true))
	assertOnlyWarmAAPL(t, resp, err)
}

// The handler maps this plain error to codes.Internal (forwardConnectErr marketdata_handler.go:285-291,
// toGRPCError :496-516), unchanged by the flag.
func TestBatchGetBars_AC53_StrictStillErrors(t *testing.T) {
	svc, _ := partialSvc(func(context.Context) (map[string][]*marketdatav1.Bar, error) { return nil, errColdFetch })
	_, err := svc.BatchGetBars(context.Background(), batchReq(false))
	var ce *connect.Error
	if !errors.Is(err, errColdFetch) || errors.As(err, &ce) {
		t.Fatalf("strict err = %v, want the plain source error", err)
	}
}

func TestBatchGetBars_AC54_PartialBudgetFromDeadline(t *testing.T) {
	svc, _ := partialSvc(hangUntilDone)
	ctx, cancel := context.WithTimeout(context.Background(), 1000*time.Millisecond)
	defer cancel()
	resp, err := svc.BatchGetBars(ctx, batchReq(true))
	assertOnlyWarmAAPL(t, resp, err)
	if ctx.Err() != nil {
		t.Errorf("returned after the caller deadline; the cold fetch must stop barsPartialMargin early")
	}
}

func TestBatchGetBars_PartialBelowMarginSkipsSource(t *testing.T) {
	svc, src := partialSvc(hangUntilDone)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	resp, err := svc.BatchGetBars(ctx, batchReq(true))
	assertOnlyWarmAAPL(t, resp, err)
	if n := src.calls.Load(); n != 0 {
		t.Errorf("source calls = %d, want 0 when the deadline leaves no budget", n)
	}
}

func TestBatchGetBars_PartialAndStrictSeparateFlights(t *testing.T) {
	both := make(chan struct{})
	var arrived atomic.Int32
	svc, src := partialSvc(func(context.Context) (map[string][]*marketdatav1.Bar, error) {
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(2 * time.Second):
		}
		return map[string][]*marketdatav1.Bar{"MSFT": {{Symbol: "MSFT", Close: 300}}}, nil
	})
	var wg sync.WaitGroup
	for _, partial := range []bool{false, true} {
		wg.Add(1)
		go func(partial bool) {
			defer wg.Done()
			if _, err := svc.BatchGetBars(context.Background(), batchReq(partial)); err != nil {
				t.Errorf("allow_partial=%v: %v", partial, err)
			}
		}(partial)
	}
	wg.Wait()
	if n := src.calls.Load(); n != 2 {
		t.Errorf("source calls = %d, want 2 (strict and partial must not share a flight)", n)
	}
}

func TestBatchGetBars_PartialNoDeadlineUsesCallerCtx(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var seen context.Context
	svc, _ := partialSvc(func(c context.Context) (map[string][]*marketdatav1.Bar, error) {
		seen = c
		return nil, c.Err()
	})
	cancel()
	resp, err := svc.BatchGetBars(ctx, batchReq(true))
	assertOnlyWarmAAPL(t, resp, err)
	if seen != ctx {
		t.Errorf("source ctx = %v, want the caller ctx when it has no deadline", seen)
	}
}

func TestBatchGetBars_PartialWaiterSurvivesLeaderCancel(t *testing.T) {
	called, release := make(chan struct{}), make(chan struct{})
	svc, src := partialSvc(func(c context.Context) (map[string][]*marketdatav1.Bar, error) {
		close(called)
		select {
		case <-release:
			return map[string][]*marketdatav1.Bar{"MSFT": {{Symbol: "MSFT", Close: 300}}}, nil
		case <-c.Done():
			return nil, c.Err()
		}
	})
	leaderCtx, cancelLeader := context.WithTimeout(context.Background(), 5*time.Second)
	waiterCtx, cancelWaiter := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWaiter()
	go func() { _, _ = svc.BatchGetBars(leaderCtx, batchReq(true)) }()
	<-called

	done := make(chan *marketdatav1.BatchGetBarsResponse, 1)
	go func() {
		resp, err := svc.BatchGetBars(waiterCtx, batchReq(true))
		if err != nil {
			t.Errorf("waiter: %v", err)
		}
		done <- resp
	}()
	time.Sleep(100 * time.Millisecond) // let the waiter join the in-flight fetch
	cancelLeader()
	close(release)

	resp := <-done
	if len(resp.GetResults()) != 2 || src.calls.Load() != 1 {
		t.Errorf("waiter results = %v, calls = %d; want AAPL+MSFT from the leader's surviving fetch", resp.GetResults(), src.calls.Load())
	}
}

// D-39: a vendor transport failure surfaces as Unavailable on both RPCs without the FMP key (AC-5, AC-7).
func TestFundamentals_TransportErrorStatusIsKeyFree_feature254(t *testing.T) {
	client := fmp.NewClient(fmp.ClientConfig{BaseURL: "http://127.0.0.1:1", APIKey: "k-secret", Metrics: []string{"core"}})
	svc := newFundSvc(enabledCfg("fmp"), newFakeFundRepo(), client, &fakeNotify{}, "fmp")
	assertKeyFree := func(t *testing.T, err error) {
		t.Helper()
		if connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("code = %v (%v), want Unavailable", connect.CodeOf(err), err)
		}
		msg := err.Error()
		if !strings.Contains(msg, "fmp") {
			t.Fatalf("status %q does not name the provider", msg)
		}
		if strings.Contains(msg, "k-secret") || strings.Contains(msg, "apikey=") {
			t.Fatalf("status leaked api key: %q", msg)
		}
	}
	t.Run("single (AC-5)", func(t *testing.T) {
		_, err := svc.GetFundamentals(context.Background(), "AAPL")
		assertKeyFree(t, err)
	})
	t.Run("batch (AC-7)", func(t *testing.T) {
		_, err := svc.GetFundamentalsMulti(context.Background(), []string{"AAPL"})
		assertKeyFree(t, err)
	})
}

// ── Feature 255 D-53b (store half): expired storage, re-fetch and the trace-carrying write ctx ──

// containsMissing reports whether the wire message lists name in missing_metrics.
func containsMissing(f *marketdatav1.Fundamentals, name string) bool {
	return slices.Contains(f.GetMissingMetrics(), name)
}

// AC-5 (store half): a flagged fetch is served fresh-but-incomplete, stored at the epoch, and re-fetched next call.
func TestGetFundamentals_EnrichmentFailedStoredExpired_AC5(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Source: fmp.SourceName, Price: f64p(1), EnrichmentFailed: true}}
	svc := newFundSvc(enabledCfg(fmp.SourceName), repo, src, &fakeNotify{}, fmp.SourceName)
	svc.fmpBudget = fakeBudget{used: 0, cap: 250}

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("call 1: %v", err)
	}
	if f.Stale || !containsMissing(f, "beta") {
		t.Fatalf("call 1: want fresh with beta missing, got stale=%v missing=%v", f.Stale, f.GetMissingMetrics())
	}
	if !repo.fetchedAt["AAPL"].Equal(time.Unix(0, 0)) {
		t.Fatalf("stored fetched_at = %v, want the epoch", repo.fetchedAt["AAPL"])
	}
	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("call 2: %v", err)
	}
	if src.calls != 2 {
		t.Fatalf("source calls = %d, want 2 (the flagged row is not fresh within the TTL)", src.calls)
	}
}

// A real FMP client whose profile answers 503: the flag reaches the store end to end and the row is re-fetched.
func TestGetFundamentals_TransientEnrichment503StoredExpired(t *testing.T) {
	var quoteCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stable/quote":
			quoteCalls.Add(1)
			_, _ = w.Write([]byte(`[{"symbol":"AAPL","price":1}]`))
		case "/stable/ratios-ttm":
			_, _ = w.Write([]byte(`[{"priceToBookRatioTTM":3}]`))
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	client := fmp.NewClient(fmp.ClientConfig{BaseURL: srv.URL, APIKey: "k", Metrics: []string{"core", "extended"}})
	repo := newFakeFundRepo()
	svc := newFundSvc(enabledCfg(fmp.SourceName), repo, client, &fakeNotify{}, fmp.SourceName)
	svc.fmpBudget = fakeBudget{used: 0, cap: 250}

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("call 1: %v", err)
	}
	if f.Stale || !containsMissing(f, "beta") {
		t.Fatalf("call 1: want fresh with beta missing, got stale=%v missing=%v", f.Stale, f.GetMissingMetrics())
	}
	if !repo.fetchedAt["AAPL"].Equal(time.Unix(0, 0)) {
		t.Fatalf("stored fetched_at = %v, want the epoch", repo.fetchedAt["AAPL"])
	}
	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("call 2: %v", err)
	}
	if n := quoteCalls.Load(); n != 2 {
		t.Fatalf("FMP quote calls = %d, want 2 (the flagged row is not fresh within the TTL)", n)
	}
}

// AC-10: a transient failure over an edgar row stores an expired fmp row, served stale at the cap and re-fetched after.
func TestGetFundamentals_TransientOverEdgarRow_AC10(t *testing.T) {
	repo := newFakeFundRepo()
	repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Source: snapshotSourceEdgar, Beta: f64p(0.9)}
	repo.fetchedAt["AAPL"] = time.Now().Add(-time.Minute)
	src := &fakeFundSource{resp: &source.Fundamentals{Source: fmp.SourceName, PBRatio: f64p(3), EnrichmentFailed: true}}
	cfg := enabledCfg(fmp.SourceName)
	cfg.strings = map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor}
	svc := newFundSvc(cfg, repo, src, &fakeNotify{}, fmp.SourceName)
	svc.fmpBudget = fakeBudget{used: 0, cap: 250}

	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("call 1: %v", err)
	}
	if f.Stale || f.PbRatio != 3 || !containsMissing(f, "beta") {
		t.Fatalf("call 1: want fresh pb=3 with beta missing, got %+v", f)
	}
	stored := repo.rows["AAPL"]
	if stored.Source != fmp.SourceName || !repo.fetchedAt["AAPL"].Equal(time.Unix(0, 0)) {
		t.Fatalf("stored row source=%q fetched_at=%v, want fmp at the epoch", stored.Source, repo.fetchedAt["AAPL"])
	}
	if stored.Beta != nil {
		t.Fatalf("stored beta = %v, want nil (no merge across sources)", *stored.Beta)
	}

	svc.fmpBudget = fakeBudget{used: 250, cap: 250}
	f, err = svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("call 2: %v", err)
	}
	if src.calls != 1 || !f.Stale || f.Source != fmp.SourceName {
		t.Fatalf("call 2 at cap: calls=%d stale=%v source=%q, want 1/true/fmp", src.calls, f.Stale, f.Source)
	}

	svc.fmpBudget = fakeBudget{used: 0, cap: 250}
	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("call 3: %v", err)
	}
	if src.calls != 2 {
		t.Fatalf("call 3 after the quota reset: calls=%d, want 2", src.calls)
	}
}

// A flagged same-source overwrite keeps last-known-good beta in the store; the response stays honest.
func TestGetFundamentals_FlaggedSameSourceKeepsEnrichment(t *testing.T) {
	for _, tc := range []struct {
		name     string
		flagged  bool
		wantBeta *float64
	}{
		{"flagged merges", true, f64p(1.2)},
		{"unflagged overwrites", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeFundRepo()
			repo.rows["AAPL"] = &source.Fundamentals{Symbol: "AAPL", Source: fmp.SourceName, Beta: f64p(1.2)}
			repo.fetchedAt["AAPL"] = time.Now().Add(-48 * time.Hour)
			src := &fakeFundSource{resp: &source.Fundamentals{Source: fmp.SourceName, Price: f64p(1), EnrichmentFailed: tc.flagged}}
			svc := newFundSvc(enabledCfg(fmp.SourceName), repo, src, &fakeNotify{}, fmp.SourceName)
			svc.fmpBudget = fakeBudget{used: 0, cap: 250}

			f, err := svc.GetFundamentals(context.Background(), "AAPL")
			if err != nil {
				t.Fatalf("GetFundamentals: %v", err)
			}
			if !containsMissing(f, "beta") {
				t.Fatalf("response missing_metrics = %v, want beta listed", f.GetMissingMetrics())
			}
			got := repo.rows["AAPL"].Beta
			if (got == nil) != (tc.wantBeta == nil) || (got != nil && *got != *tc.wantBeta) {
				t.Fatalf("stored beta = %v, want %v", got, tc.wantBeta)
			}
		})
	}
}

// Operator r3 (2): an unflagged (deterministic 4xx) incomplete row is cached fresh and not re-fetched.
func TestGetFundamentals_Deterministic4xxRowKeptFresh(t *testing.T) {
	repo := newFakeFundRepo()
	src := &fakeFundSource{resp: &source.Fundamentals{Source: fmp.SourceName, Price: f64p(1)}}
	svc := newFundSvc(enabledCfg(fmp.SourceName), repo, src, &fakeNotify{}, fmp.SourceName)
	svc.fmpBudget = fakeBudget{used: 0, cap: 250}

	if _, err := svc.GetFundamentals(context.Background(), "AAPL"); err != nil {
		t.Fatalf("call 1: %v", err)
	}
	if repo.fetchedAt["AAPL"].Equal(time.Unix(0, 0)) {
		t.Fatal("unflagged row stored at the epoch, want a fresh fetched_at")
	}
	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("call 2: %v", err)
	}
	if src.calls != 1 || !containsMissing(f, "beta") {
		t.Fatalf("call 2: calls=%d missing=%v, want 1 call and beta missing", src.calls, f.GetMissingMetrics())
	}
}

// cancellingFundSource cancels the inbound request ctx before returning, like a client hanging up mid-fetch.
type cancellingFundSource struct {
	fakeFundSource
	cancel context.CancelFunc
}

func (s *cancellingFundSource) GetFundamentals(ctx context.Context, symbol string) (*source.Fundamentals, error) {
	s.cancel()
	return s.fakeFundSource.GetFundamentals(ctx, symbol)
}

func (s *cancellingFundSource) GetFundamentalsMulti(ctx context.Context, symbols []string) ([]*source.Fundamentals, error) {
	s.cancel()
	return s.fakeFundSource.GetFundamentalsMulti(ctx, symbols)
}

// Design 5.6: the cache write survives a cancelled request ctx (the write uses context.WithoutCancel).
func TestGetFundamentals_UpsertSurvivesRequestCancel(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(ctx context.Context, svc *MarketDataService) error
	}{
		{"single", func(ctx context.Context, svc *MarketDataService) error {
			_, err := svc.GetFundamentals(ctx, "AAPL")
			return err
		}},
		{"multi", func(ctx context.Context, svc *MarketDataService) error {
			_, err := svc.GetFundamentalsMulti(ctx, []string{"AAPL"})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			repo := newFakeFundRepo()
			src := &cancellingFundSource{fakeFundSource: fakeFundSource{resp: &source.Fundamentals{Source: fmp.SourceName, Price: f64p(1)}}, cancel: cancel}
			svc := newFundSvc(enabledCfg(fmp.SourceName), repo, src, &fakeNotify{}, fmp.SourceName)
			svc.fmpBudget = fakeBudget{used: 0, cap: 250}

			if err := tc.call(ctx, svc); err != nil {
				t.Fatalf("call: %v", err)
			}
			if repo.upserts != 1 {
				t.Fatalf("upserts = %d, want 1 (the write must not inherit the request cancel)", repo.upserts)
			}
		})
	}
}

// ── feature 282: warm-add gate (GetBars, BatchGetBars, BatchGetLatestPrice; quote/price paths ungated) ──

func loadServableAssets(svc *MarketDataService) *assetSet {
	snap := newAssetSet(testdata.ServableAssets())
	svc.assets.snap.Store(snap)
	return snap
}

func warmCount(svc *MarketDataService) int {
	svc.warmMu.Lock()
	defer svc.warmMu.Unlock()
	return len(svc.warmSymbols)
}

// @AC-4 / @AC-7 / @AC-23 (warm half): a loaded set warms only servable symbols and returns that snapshot.
func TestMarkWarmIfServable_LoadedSetWarmsOnlyServable(t *testing.T) {
	svc := &MarketDataService{warmSymbols: warmSetAt(time.Now())}
	want := loadServableAssets(svc)
	raw := " " + strings.ToLower(testdata.Bossy) + " "

	if got, _ := svc.markWarmIfServable(testdata.Bossy, testdata.Aapl, testdata.Dnb, raw); got != want {
		t.Fatalf("returned snapshot = %p, want the loaded snapshot %p", got, want)
	}
	if !isWarm(svc, testdata.Aapl) || warmCount(svc) != 1 {
		t.Fatalf("warm set = %v, want only AAPL (BOSSY OTC, DNB not tradable, %q normalizes to BOSSY)", svc.warmSnapshot(), raw)
	}
}

// @AC-9 (warm half): an unloaded set fails open and warms every symbol.
func TestMarkWarmIfServable_UnloadedWarmsAll(t *testing.T) {
	svc := &MarketDataService{warmSymbols: warmSetAt(time.Now())}
	if got, _ := svc.markWarmIfServable(testdata.Bossy, testdata.Aapl); got != nil {
		t.Fatalf("returned snapshot = %p, want nil while unloaded", got)
	}
	if !isWarm(svc, testdata.Bossy) || !isWarm(svc, testdata.Aapl) {
		t.Fatalf("warm set = %v, want BOSSY and AAPL", svc.warmSnapshot())
	}
}

// symbolRecordingBarsSource records the symbols of every cold GetBarsMulti call, then delegates to the script.
type symbolRecordingBarsSource struct {
	*scriptedBarsSource
	mu        sync.Mutex
	requested [][]string
}

func (s *symbolRecordingBarsSource) GetBarsMulti(ctx context.Context, symbols []string, tf string, start, end time.Time) (map[string][]*marketdatav1.Bar, error) {
	s.mu.Lock()
	s.requested = append(s.requested, append([]string(nil), symbols...))
	s.mu.Unlock()
	return s.scriptedBarsSource.GetBarsMulti(ctx, symbols, tf, start, end)
}

func gatedBarsSvc(fn func(ctx context.Context) (map[string][]*marketdatav1.Bar, error)) (*MarketDataService, *symbolRecordingBarsSource) {
	src := &symbolRecordingBarsSource{scriptedBarsSource: &scriptedBarsSource{fakeBatchBarsSource: &fakeBatchBarsSource{}, fn: fn}}
	reg := source.NewRegistry()
	reg.Register("alpaca", src)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), barsStore: fakeBarsStore{}}
	loadServableAssets(svc)
	return svc, src
}

func batchReqFor(allowPartial bool, symbols ...string) *marketdatav1.BatchGetBarsRequest {
	req := batchReq(allowPartial)
	req.Symbols = symbols
	return req
}

// @AC-12: strict BatchGetBars omits an unservable cold symbol without any live fetch.
func TestBatchGetBars_AC12_StrictSkipsUnservableCold(t *testing.T) {
	svc, src := gatedBarsSvc(func(context.Context) (map[string][]*marketdatav1.Bar, error) { return nil, errColdFetch })
	resp, err := svc.BatchGetBars(context.Background(), batchReqFor(false, testdata.Aapl, testdata.Bossy))
	assertOnlyWarmAAPL(t, resp, err)
	if n := src.calls.Load(); n != 0 {
		t.Errorf("live fetches = %d, want 0", n)
	}
	if isWarm(svc, testdata.Bossy) || !isWarm(svc, testdata.Aapl) {
		t.Errorf("warm set = %v, want AAPL only", svc.warmSnapshot())
	}
}

// @AC-12 pinned (keeps @AC-53 @feature-240 meaningful): a servable cold symbol still fails strict with the source error.
func TestBatchGetBars_AC12_StrictServableColdStillErrors(t *testing.T) {
	svc, src := gatedBarsSvc(func(context.Context) (map[string][]*marketdatav1.Bar, error) { return nil, errColdFetch })
	_, err := svc.BatchGetBars(context.Background(), batchReqFor(false, testdata.Aapl, testdata.Zzzz))
	var ce *connect.Error
	if !errors.Is(err, errColdFetch) || errors.As(err, &ce) {
		t.Fatalf("strict err = %v, want the plain source error", err)
	}
	if n := src.calls.Load(); n != 1 {
		t.Errorf("live fetches = %d, want 1", n)
	}
}

// @AC-14: partial BatchGetBars fetches only the servable cold symbol and returns the stored bars in time.
func TestBatchGetBars_AC14_PartialFetchesOnlyServableCold(t *testing.T) {
	rec := installWarnRecorder(t)
	svc, src := gatedBarsSvc(hangUntilDone)
	ctx, cancel := context.WithTimeout(context.Background(), 1000*time.Millisecond)
	defer cancel()

	resp, err := svc.BatchGetBars(ctx, batchReqFor(true, testdata.Aapl, testdata.Zzzz, testdata.Bossy))
	assertOnlyWarmAAPL(t, resp, err)
	if ctx.Err() != nil {
		t.Errorf("returned after the caller deadline")
	}
	src.mu.Lock()
	requested := src.requested
	src.mu.Unlock()
	if len(requested) != 1 || !slices.Equal(requested[0], []string{testdata.Zzzz}) {
		t.Fatalf("live fetch requests = %v, want [[ZZZZ]] (BOSSY never requested)", requested)
	}
	w := rec.find("BatchGetBars: cold fetch failed; returning stored bars")
	if w == nil {
		t.Fatal("missing the partialColdFetch WARN")
	}
	if !strings.Contains(w.attrs["cold"], testdata.Zzzz) || strings.Contains(w.attrs["cold"], testdata.Bossy) {
		t.Errorf("WARN cold = %q, want ZZZZ and not BOSSY", w.attrs["cold"])
	}
}

// tradeRecordingPriceSource records the symbols of every multi-symbol trade fetch.
type tradeRecordingPriceSource struct {
	*fakeBatchPriceSource
	mu        sync.Mutex
	requested [][]string
}

func (s *tradeRecordingPriceSource) GetLatestTradesMulti(ctx context.Context, symbols []string) (map[string]*source.Trade, error) {
	s.mu.Lock()
	s.requested = append(s.requested, append([]string(nil), symbols...))
	s.mu.Unlock()
	return s.fakeBatchPriceSource.GetLatestTradesMulti(ctx, symbols)
}

// symbolPrevCloseReader answers only the requested symbols and signals each call on entered.
type symbolPrevCloseReader struct {
	closes  map[string]float64
	calls   atomic.Int32
	entered chan struct{}
}

func (r *symbolPrevCloseReader) GetPreviousDailyCloseBatch(_ context.Context, symbols []string, _ time.Time) (map[string]float64, error) {
	r.calls.Add(1)
	if r.entered != nil {
		r.entered <- struct{}{}
	}
	out := map[string]float64{}
	for _, s := range symbols {
		if v, ok := r.closes[s]; ok {
			out[s] = v
		}
	}
	return out, nil
}

// @AC-13: no warm-add and no trade fetch for unservable symbols; prev_close-only when stored, else omitted.
func TestBatchGetLatestPrice_AC13_UnservableGetsPrevCloseOnly(t *testing.T) {
	src := &tradeRecordingPriceSource{fakeBatchPriceSource: &fakeBatchPriceSource{
		trades: map[string]*source.Trade{testdata.Aapl: {Price: 185.50, TradeTime: time.Now()}},
	}}
	svc := newBatchPriceSvc(src)
	svc.prevClose = &symbolPrevCloseReader{closes: map[string]float64{testdata.Bossy: 9.9}}
	loadServableAssets(svc)

	bySym, _ := callBatchPriceGuarded(t, svc, context.Background(), []string{testdata.Aapl, testdata.Bossy, testdata.Crtd})
	if lp := bySym[testdata.Aapl]; lp == nil || lp.LastPrice == nil || *lp.LastPrice != 185.50 {
		t.Errorf("AAPL = %v, want LastPrice 185.50", lp)
	}
	if lp := bySym[testdata.Bossy]; lp == nil || lp.PrevClose == nil || *lp.PrevClose != 9.9 || lp.LastPrice != nil || lp.LastTradeTime != nil {
		t.Errorf("BOSSY = %v, want prev_close 9.9 only", lp)
	}
	if _, ok := bySym[testdata.Crtd]; ok {
		t.Errorf("CRTD returned, want omitted (unservable, no stored previous close)")
	}
	if isWarm(svc, testdata.Bossy) || isWarm(svc, testdata.Crtd) || !isWarm(svc, testdata.Aapl) {
		t.Errorf("warm set = %v, want AAPL only", svc.warmSnapshot())
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if len(src.requested) != 1 || !slices.Equal(src.requested[0], []string{testdata.Aapl}) {
		t.Errorf("trade requests = %v, want [[AAPL]]", src.requested)
	}
}

// @AC-13: the flight key covers the full request, so calls differing only in an unservable member never share a previous-close map.
func TestBatchGetLatestPrice_AC13_FlightKeyCoversUnservable(t *testing.T) {
	gate := make(chan struct{})
	src := &fakeBatchPriceSource{trades: map[string]*source.Trade{testdata.Aapl: {Price: 185.50, TradeTime: time.Now()}}, multiGate: gate}
	svc := newBatchPriceSvc(src)
	pc := &symbolPrevCloseReader{closes: map[string]float64{testdata.Bossy: 9.9, testdata.Crtd: 7.7}, entered: make(chan struct{}, 2)}
	svc.prevClose = pc
	loadServableAssets(svc)

	results := make([]map[string]*marketdatav1.LatestPrice, 2)
	var wg sync.WaitGroup
	for i, syms := range [][]string{{testdata.Aapl, testdata.Bossy}, {testdata.Aapl, testdata.Crtd}} {
		wg.Add(1)
		go func(i int, syms []string) {
			defer wg.Done()
			resp, err := svc.BatchGetLatestPrice(context.Background(), &marketdatav1.BatchGetLatestPriceRequest{Symbols: syms})
			if err != nil {
				return
			}
			results[i] = map[string]*marketdatav1.LatestPrice{}
			for _, lp := range resp.Results {
				results[i][lp.Symbol] = lp
			}
		}(i, syms)
	}
	for range 2 {
		select {
		case <-pc.entered:
		case <-time.After(500 * time.Millisecond):
		}
	}
	close(gate)
	wg.Wait()

	if n := pc.calls.Load(); n != 2 {
		t.Fatalf("previous-close reads = %d, want 2 (one flight per distinct request)", n)
	}
	if lp := results[0][testdata.Bossy]; lp == nil || lp.PrevClose == nil || *lp.PrevClose != 9.9 {
		t.Errorf("call 1 BOSSY = %v, want prev_close 9.9", lp)
	}
	if lp := results[1][testdata.Crtd]; lp == nil || lp.PrevClose == nil || *lp.PrevClose != 7.7 {
		t.Errorf("call 2 CRTD = %v, want prev_close 7.7", lp)
	}
}

// @AC-16: GetLatestQuotes warms and live-fetches an unservable symbol as before.
func TestGetLatestQuotes_AC16_UnservableStaysUngated(t *testing.T) {
	fake := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Bossy: {Symbol: testdata.Bossy, AskPrice: 1.2, BidPrice: 1.1}}}
	svc := newQuoteSvc(fake, nil, nil)
	loadServableAssets(svc)

	out, err := svc.GetLatestQuotes(context.Background(), []string{testdata.Bossy})
	if err != nil {
		t.Fatalf("GetLatestQuotes: %v", err)
	}
	if len(out) != 1 || out[0].Symbol != testdata.Bossy {
		t.Fatalf("quotes = %v, want the BOSSY quote", out)
	}
	if !isWarm(svc, testdata.Bossy) {
		t.Error("BOSSY not warmed by GetLatestQuotes")
	}
	if len(fake.requested) != 1 || !slices.Equal(fake.requested[0], []string{testdata.Bossy}) {
		t.Errorf("live quote requests = %v, want [[BOSSY]]", fake.requested)
	}
}

// @AC-16: GetLatestQuote and GetLatestPrice read the concrete repo, so their ungated warm-add is pinned structurally.
func TestQuoteAndPricePaths_AC16_StayOnUngatedMarkWarm(t *testing.T) {
	src, err := os.ReadFile("marketdata_service.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	for _, sig := range []string{
		"func (s *MarketDataService) GetLatestQuote(",
		"func (s *MarketDataService) GetLatestPrice(",
	} {
		body := funcBody(t, string(src), sig)
		if !strings.Contains(body, "s.markWarm(symbol)") || strings.Contains(body, "markWarmIfServable(") {
			t.Errorf("%s must stay on the ungated s.markWarm(symbol)", sig)
		}
	}
}

// assetQuoteSource serves quotes from fakeMultiSource and a fixed asset list for refreshAssets.
type assetQuoteSource struct {
	*fakeMultiSource
	assets []*commonv1.Asset
}

func (s *assetQuoteSource) ListAssets(context.Context, string) ([]*commonv1.Asset, error) {
	return s.assets, nil
}

func newAssetQuoteSvc() (*MarketDataService, *fakeMultiSource) {
	fake := &fakeMultiSource{quotes: map[string]*marketdatav1.Quote{testdata.Forl: {Symbol: testdata.Forl, AskPrice: 2.2, BidPrice: 2.1}}}
	reg := source.NewRegistry()
	reg.Register("alpaca", &assetQuoteSource{fakeMultiSource: fake, assets: testdata.ServableAssets()})
	return &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}, fake
}

// @AC-17 (marketdata half): an OTC symbol warmed by GetLatestQuotes after the first load stays warm across later refreshes.
func TestGetLatestQuotes_AC17_OTCStaysWarmAcrossRefresh(t *testing.T) {
	svc, fake := newAssetQuoteSvc()
	mustRefresh(t, svc)

	out, err := svc.GetLatestQuotes(context.Background(), []string{testdata.Forl})
	if err != nil || len(out) != 1 || out[0].Symbol != testdata.Forl {
		t.Fatalf("GetLatestQuotes = %v, %v; want the FORL quote", out, err)
	}
	if len(fake.requested) != 1 || !slices.Equal(fake.requested[0], []string{testdata.Forl}) {
		t.Errorf("live quote requests = %v, want [[FORL]]", fake.requested)
	}
	mustRefresh(t, svc)
	if !isWarm(svc, testdata.Forl) {
		t.Error("FORL dropped from the warm set by a later refresh")
	}
}

// @AC-26: a symbol pruned by the first load is re-warmed by the next GetLatestQuotes call.
func TestGetLatestQuotes_AC26_PrunedSymbolRewarmed(t *testing.T) {
	svc, _ := newAssetQuoteSvc()
	if _, err := svc.GetLatestQuotes(context.Background(), []string{testdata.Forl}); err != nil {
		t.Fatalf("GetLatestQuotes: %v", err)
	}
	if !isWarm(svc, testdata.Forl) {
		t.Fatal("FORL not warmed while the asset set is unloaded")
	}
	mustRefresh(t, svc)
	if isWarm(svc, testdata.Forl) {
		t.Fatal("FORL still warm after the first load; want pruned")
	}
	if _, err := svc.GetLatestQuotes(context.Background(), []string{testdata.Forl}); err != nil {
		t.Fatalf("GetLatestQuotes: %v", err)
	}
	if !isWarm(svc, testdata.Forl) {
		t.Error("FORL not re-warmed by the next GetLatestQuotes call")
	}
}

// ── feature 294: warm-poller cycle characterization (warmQuotesOnce) ─────────────────────────

// warmLogRecorder keeps every record at any level, so these characterizations hold whatever level a
// line is logged at. slog.SetDefault is process-global: no t.Parallel().
type warmLogRecorder struct {
	mu   sync.Mutex
	recs []recordedLog
}

func (h *warmLogRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (h *warmLogRecorder) Handle(_ context.Context, r slog.Record) error {
	rec := recordedLog{msg: r.Message, attrs: map[string]string{}, level: r.Level}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = fmt.Sprint(a.Value.Resolve().Any())
		return true
	})
	h.mu.Lock()
	h.recs = append(h.recs, rec)
	h.mu.Unlock()
	return nil
}
func (h *warmLogRecorder) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *warmLogRecorder) WithGroup(string) slog.Handler      { return h }

func (h *warmLogRecorder) symbolsFor(msg string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, r := range h.recs {
		if r.msg == msg {
			out = append(out, r.attrs["symbol"])
		}
	}
	return out
}

func installWarmLogRecorder(t *testing.T) *warmLogRecorder {
	t.Helper()
	h := &warmLogRecorder{}
	prev := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return h
}

// failingInsertStore fails InsertQuote for the symbols in fail and records every other insert.
type failingInsertStore struct {
	*fakeQuoteStore
	fail map[string]bool
}

func (f *failingInsertStore) InsertQuote(ctx context.Context, q *marketdatav1.Quote) error {
	if f.fail[q.Symbol] {
		return errors.New("insert failed")
	}
	return f.fakeQuoteStore.InsertQuote(ctx, q)
}

func (f *failingInsertStore) insertedSymbols() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.inserts))
	for _, q := range f.inserts {
		out = append(out, q.Symbol)
	}
	slices.Sort(out)
	return out
}

// perSymbolQuoteSource serves GetLatestQuote from single; with fakeMultiSource.err set, the multi fetch
// fails and warmQuotesOnce takes the per-symbol fallback.
type perSymbolQuoteSource struct {
	*fakeMultiSource
	single map[string]*marketdatav1.Quote
	calls  atomic.Int32
}

func (p *perSymbolQuoteSource) GetLatestQuote(_ context.Context, sym string) (*marketdatav1.Quote, error) {
	p.calls.Add(1)
	if q, ok := p.single[sym]; ok {
		return q, nil
	}
	return nil, errors.New("no quote")
}

func warmQuotes(at time.Time, syms ...string) map[string]*marketdatav1.Quote {
	out := map[string]*marketdatav1.Quote{}
	for _, s := range syms {
		out[s] = quoteAt(s, at)
	}
	return out
}

func TestWarmQuotesOnce_MultiPathCacheInsertFailureContinues(t *testing.T) {
	rec := installWarmLogRecorder(t)
	store := &failingInsertStore{fakeQuoteStore: &fakeQuoteStore{}, fail: map[string]bool{"BBB": true}}
	fake := &fakeMultiSource{quotes: warmQuotes(time.Now(), "AAA", "BBB", "CCC")}
	svc := newQuoteSvc(fake, nil, nil)
	svc.quoteStore = store

	svc.warmQuotesOnce(context.Background(), context.Background(), []string{"AAA", "BBB", "CCC"})

	if got := store.insertedSymbols(); !slices.Equal(got, []string{"AAA", "CCC"}) {
		t.Errorf("inserted = %v, want [AAA CCC] (the cycle continues past the failed insert)", got)
	}
	if got := rec.symbolsFor("warm poller: cache insert failed"); !slices.Equal(got, []string{"BBB"}) {
		t.Errorf("cache-insert-failed records = %v, want one for BBB", got)
	}
	if fake.calls != 1 {
		t.Errorf("multi fetches = %d, want 1", fake.calls)
	}
}

func TestWarmQuotesOnce_PerSymbolFallbackCacheInsertFailureContinues(t *testing.T) {
	rec := installWarmLogRecorder(t)
	store := &failingInsertStore{fakeQuoteStore: &fakeQuoteStore{}, fail: map[string]bool{"BBB": true}}
	src := &perSymbolQuoteSource{
		fakeMultiSource: &fakeMultiSource{err: errors.New("multi down")},
		single:          warmQuotes(time.Now(), "AAA", "BBB", "CCC"),
	}
	reg := source.NewRegistry()
	reg.Register("alpaca", src)
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), quoteStore: store}

	svc.warmQuotesOnce(context.Background(), context.Background(), []string{"AAA", "BBB", "CCC"})

	if got := store.insertedSymbols(); !slices.Equal(got, []string{"AAA", "CCC"}) {
		t.Errorf("inserted = %v, want [AAA CCC] (the cycle continues past the failed insert)", got)
	}
	if got := rec.symbolsFor("warm poller: cache insert failed"); !slices.Equal(got, []string{"BBB"}) {
		t.Errorf("cache-insert-failed records = %v, want one for BBB", got)
	}
	if n := len(rec.symbolsFor("warm poller: multi-quote fetch failed, falling back to per-symbol")); n != 1 {
		t.Errorf("fallback records = %d, want 1", n)
	}
	if n := src.calls.Load(); n != 3 {
		t.Errorf("per-symbol fetches = %d, want 3", n)
	}
}

func TestWarmQuotesOnce_RegistryErrorEndsCycle(t *testing.T) {
	store := &failingInsertStore{fakeQuoteStore: &fakeQuoteStore{}}
	src := &perSymbolQuoteSource{
		fakeMultiSource: &fakeMultiSource{quotes: warmQuotes(time.Now(), "AAA")},
		single:          warmQuotes(time.Now(), "AAA"),
	}
	reg := source.NewRegistry()
	reg.Register("not-alpaca", src) // the default "" lookup resolves to "alpaca" and errors
	svc := &MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now()), quoteStore: store}

	svc.warmQuotesOnce(context.Background(), context.Background(), []string{"AAA"})

	if src.fakeMultiSource.calls != 0 || src.calls.Load() != 0 {
		t.Errorf("source called (multi=%d single=%d), want no call", src.fakeMultiSource.calls, src.calls.Load())
	}
	if got := store.insertedSymbols(); len(got) != 0 {
		t.Errorf("inserted = %v, want none", got)
	}
}

// ── feature 294: backfill outcomes, warm-poller aggregate WARN, loop tick records ──────────────

func (h *warmLogRecorder) withMsg(msg string) []recordedLog {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []recordedLog
	for _, r := range h.recs {
		if r.msg == msg {
			out = append(out, r)
		}
	}
	return out
}

// tickRecords returns loop's "loop tick ok" records after checking @AC-7 on every tick record: its loop
// is one of telemetry.Loops (at most 8) and it carries no symbol attribute or value.
func tickRecords(t *testing.T, rec *warmLogRecorder, loop telemetry.Loop, symbols ...string) []recordedLog {
	t.Helper()
	if len(telemetry.Loops) > 8 {
		t.Fatalf("@AC-7: %d loop names, want at most 8", len(telemetry.Loops))
	}
	var out []recordedLog
	for _, r := range rec.withMsg(telemetry.LoopTickOKMsg) {
		if !slices.Contains(telemetry.Loops, telemetry.Loop(r.attrs["loop"])) {
			t.Fatalf("@AC-7: tick record loop %q is not in telemetry.Loops", r.attrs["loop"])
		}
		if _, ok := r.attrs["symbol"]; ok {
			t.Fatalf("@AC-7: tick record carries a symbol attribute: %v", r.attrs)
		}
		for _, v := range r.attrs {
			if slices.Contains(symbols, v) {
				t.Fatalf("@AC-7: tick record carries symbol %q: %v", v, r.attrs)
			}
		}
		if r.attrs["loop"] == string(loop) {
			out = append(out, r)
		}
	}
	return out
}

// No t.Parallel() for the metric tests: they swap the process-global MeterProvider.
func serviceMetricReader(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	prev := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		otel.SetMeterProvider(prev)
		_ = mp.Shutdown(context.Background())
	})
	return reader
}

// backfillSymbolCounts returns marketdata.backfill.symbols keyed "kind/outcome".
func backfillSymbolCounts(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	out := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok || m.Name != "marketdata.backfill.symbols" {
				continue
			}
			for _, dp := range sum.DataPoints {
				kind, _ := dp.Attributes.Value(attribute.Key(telemetry.KeyKind))
				outcome, _ := dp.Attributes.Value(attribute.Key(telemetry.KeyOutcome))
				out[kind.AsString()+"/"+outcome.AsString()] += dp.Value
			}
		}
	}
	return out
}

// backfillOutcomeSource serves bars counts per symbol; a symbol in fail errors and an absent one is empty.
type backfillOutcomeSource struct {
	*fakeBackfillSource
	bars map[string]int
	fail map[string]bool
}

func (f *backfillOutcomeSource) GetBars(_ context.Context, sym, _ string, _, _ time.Time) ([]*marketdatav1.Bar, error) {
	if f.fail[sym] {
		return nil, errors.New("vendor down")
	}
	out := make([]*marketdatav1.Bar, 0, f.bars[sym])
	for i := 0; i < f.bars[sym]; i++ {
		out = append(out, &marketdatav1.Bar{Symbol: sym})
	}
	return out, nil
}

// failingBarInserter fails InsertBars for any batch whose first bar's symbol is in fail.
type failingBarInserter struct{ fail map[string]bool }

func (f failingBarInserter) InsertBars(_ context.Context, bars []*marketdatav1.Bar) error {
	if len(bars) > 0 && f.fail[bars[0].Symbol] {
		return errors.New("insert failed")
	}
	return nil
}

// @AC-14: a 1d backfill over 5 symbols (one fetch failure, one insert failure, one empty) counts
// written 2, empty 1, failed 2; the response and the nil error are unchanged.
func TestBackfillBars_SymbolOutcomeCounts_AC14(t *testing.T) {
	reader := serviceMetricReader(t)
	reg := source.NewRegistry()
	reg.Register("alpaca", &backfillOutcomeSource{
		fakeBackfillSource: &fakeBackfillSource{},
		bars:               map[string]int{"AAA": 3, "BBB": 2, "EEE": 1},
		fail:               map[string]bool{"DDD": true},
	})
	svc := &MarketDataService{registry: reg, ledger: &fakeLedger{},
		barInserter: failingBarInserter{fail: map[string]bool{"EEE": true}}}

	resp, err := svc.BackfillBars(context.Background(), &marketdatav1.BackfillBarsRequest{
		Symbols:       []string{"AAA", "BBB", "CCC", "DDD", "EEE"},
		TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY,
	})
	if err != nil {
		t.Fatalf("@AC-14: BackfillBars error = %v, want nil", err)
	}
	if got := resp.GetFailedSymbols(); !slices.Equal(got, []string{"DDD", "EEE"}) {
		t.Fatalf("@AC-14: FailedSymbols = %v, want [DDD EEE]", got)
	}
	if resp.GetBarsWritten() != 5 {
		t.Fatalf("BarsWritten = %d, want 5", resp.GetBarsWritten())
	}
	want := map[string]int64{"bars/written": 2, "bars/empty": 1, "bars/failed": 2}
	if got := backfillSymbolCounts(t, reader); !maps.Equal(got, want) {
		t.Fatalf("@AC-14: backfill.symbols = %v, want %v", got, want)
	}
}

// @AC-46: 8 of 25 cache inserts fail -> one WARN aggregate (count 8, at most 5 sample symbols), the
// per-symbol lines at DEBUG, and the cycle still caches the other 17.
func TestWarmQuotesOnce_CacheInsertFailuresAggregated_AC46(t *testing.T) {
	rec := installWarmLogRecorder(t)
	var symbols []string
	fail := map[string]bool{}
	for i := 0; i < 25; i++ {
		sym := fmt.Sprintf("S%02d", i)
		symbols = append(symbols, sym)
		if i%3 == 0 && i < 24 {
			fail[sym] = true
		}
	}
	store := &failingInsertStore{fakeQuoteStore: &fakeQuoteStore{}, fail: fail}
	svc := newQuoteSvc(&fakeMultiSource{quotes: warmQuotes(time.Now(), symbols...)}, nil, nil)
	svc.quoteStore = store

	svc.warmQuotesOnce(context.Background(), context.Background(), symbols)

	agg := rec.withMsg("warm poller: cache insert failures")
	if len(agg) != 1 || agg[0].level != slog.LevelWarn || agg[0].attrs["count"] != "8" {
		t.Fatalf("@AC-46: aggregate records = %+v, want one WARN with count=8", agg)
	}
	sample := strings.Fields(strings.Trim(agg[0].attrs["sample_symbols"], "[]"))
	if len(sample) == 0 || len(sample) > 5 {
		t.Fatalf("@AC-46: sample_symbols = %v, want 1 to 5 symbols", sample)
	}
	for _, s := range sample {
		if !fail[s] {
			t.Fatalf("@AC-46: sampled %q did not fail", s)
		}
	}
	perSymbol := rec.withMsg("warm poller: cache insert failed")
	if len(perSymbol) != 8 {
		t.Fatalf("@AC-46: per-symbol records = %d, want 8", len(perSymbol))
	}
	for _, r := range perSymbol {
		if r.level != slog.LevelDebug {
			t.Fatalf("@AC-46: per-symbol record at %v, want DEBUG", r.level)
		}
	}
	if got := len(store.insertedSymbols()); got != 17 {
		t.Fatalf("@AC-46: inserted %d quotes, want 17 (the cycle continues)", got)
	}
	if ticks := tickRecords(t, rec, telemetry.LoopWarmQuote, symbols...); len(ticks) != 1 || ticks[0].attrs["state"] != "" {
		t.Fatalf("@AC-7: warm_quote tick records = %+v, want one with no state", ticks)
	}
}

// @AC-7: a registry error and a per-symbol fallback that fetched nothing write no warm_quote tick record.
func TestWarmQuotesOnce_NoTickWithoutProgress_AC7(t *testing.T) {
	t.Run("registry error", func(t *testing.T) {
		rec := installWarmLogRecorder(t)
		reg := source.NewRegistry()
		reg.Register("not-alpaca", &fakeMultiSource{})
		(&MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}).warmQuotesOnce(context.Background(), context.Background(), []string{"AAA"})
		if ticks := tickRecords(t, rec, telemetry.LoopWarmQuote); len(ticks) != 0 {
			t.Fatalf("tick records = %+v, want none", ticks)
		}
	})
	t.Run("fallback fetched nothing", func(t *testing.T) {
		rec := installWarmLogRecorder(t)
		src := &perSymbolQuoteSource{fakeMultiSource: &fakeMultiSource{err: errors.New("multi down")}}
		reg := source.NewRegistry()
		reg.Register("alpaca", src)
		(&MarketDataService{registry: reg, warmSymbols: warmSetAt(time.Now())}).warmQuotesOnce(context.Background(), context.Background(), []string{"AAA"})
		if ticks := tickRecords(t, rec, telemetry.LoopWarmQuote); len(ticks) != 0 {
			t.Fatalf("tick records = %+v, want none", ticks)
		}
	})
}

// @AC-7: quote retention writes one tick record per run (skipped, disabled, or ok) and none on a drop error.
func TestRunQuoteRetentionStep_TickRecords_AC7(t *testing.T) {
	now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		svc       *MarketDataService
		wantTicks int
		wantState string
	}{
		{"skipped", &MarketDataService{retention: &fakeRetention{}, budgetCfg: fakeIntGetter{
			"retention.quotes_days": 7, "quotes.latest_lookback_hours": 168}}, 1, "skipped"},
		{"disabled", &MarketDataService{}, 1, "disabled"},
		{"ok", &MarketDataService{retention: &fakeRetention{n: 1}}, 1, ""},
		{"drop error", &MarketDataService{retention: &fakeRetention{err: errors.New("must be owner")}}, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := installWarmLogRecorder(t)
			tc.svc.runQuoteRetentionStep(context.Background(), now)
			ticks := tickRecords(t, rec, telemetry.LoopQuoteRetention)
			if len(ticks) != tc.wantTicks || (tc.wantTicks == 1 && ticks[0].attrs["state"] != tc.wantState) {
				t.Fatalf("quote_retention tick records = %+v, want %d with state %q", ticks, tc.wantTicks, tc.wantState)
			}
		})
	}
}

// @AC-7: bar ingest keeps its own "bar ingest: cycle complete" record and writes no loop tick record.
func TestIngestRecentBars_NoSecondTickRecord_AC7(t *testing.T) {
	rec := installWarmLogRecorder(t)
	start, end := time.Now().Add(-48*time.Hour), time.Now()
	(&MarketDataService{}).ingestRecentBarsForTimeframe(context.Background(), context.Background(), &fakeBackfillSource{}, []string{"AAA"}, "1d", start, end)
	if n := len(rec.withMsg("bar ingest: cycle complete")); n != 1 {
		t.Fatalf("cycle complete records = %d, want 1", n)
	}
	if n := len(rec.withMsg(telemetry.LoopTickOKMsg)); n != 0 {
		t.Fatalf("@AC-7: loop tick records = %d, want 0 (bar ingest keeps its own cycle record)", n)
	}
}

// ── feature 290: GetBars live-fallback cache write survives the client leaving ──

// barsCancelSource returns fresh live bars on every call and, when cancel is set, cancels the client
// ctx inside the fetch (the client leaves after the live fetch began, before the cache write).
type barsCancelSource struct {
	*fakeBackfillSource
	newBars func() []*marketdatav1.Bar
	cancel  context.CancelFunc
	err     error
	calls   int
}

func (f *barsCancelSource) GetBars(context.Context, string, string, time.Time, time.Time) ([]*marketdatav1.Bar, error) {
	f.calls++
	if f.cancel != nil {
		f.cancel()
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.newBars(), nil
}

type insertBarsCall struct {
	ctx         context.Context
	ctxErr      error
	deadline    time.Time
	hasDeadline bool
	entryTime   time.Time
	timeframes  []string
}

// recordingBarsStore records every InsertBars call at entry (Timeframe is snapshotted then, because
// truncateBars clears it in place afterwards). entered must be buffered; release blocks the write.
type recordingBarsStore struct {
	mu      sync.Mutex
	calls   []insertBarsCall
	err     error
	entered chan struct{}
	release chan struct{}
}

func (*recordingBarsStore) QueryBarsBatch(context.Context, []string, string, time.Time, time.Time, int32) (map[string][]*marketdatav1.Bar, error) {
	return nil, nil
}

func (s *recordingBarsStore) InsertBars(ctx context.Context, bars []*marketdatav1.Bar) error {
	c := insertBarsCall{ctx: ctx, ctxErr: ctx.Err(), entryTime: time.Now()}
	c.deadline, c.hasDeadline = ctx.Deadline()
	for _, b := range bars {
		c.timeframes = append(c.timeframes, b.Timeframe) //nolint:staticcheck // SA1019: snapshotting the deprecated string the cache persists (feature 196)
	}
	s.mu.Lock()
	s.calls = append(s.calls, c)
	s.mu.Unlock()
	if s.entered != nil {
		s.entered <- struct{}{}
	}
	if s.release != nil {
		<-s.release
	}
	return s.err
}

func (s *recordingBarsStore) snapshot() []insertBarsCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func aaplDailyBars() []*marketdatav1.Bar {
	return []*marketdatav1.Bar{
		{Symbol: "AAPL", Timeframe: "1d", TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY, Time: timestamppb.New(time.Date(2026, 10, 14, 4, 0, 0, 0, time.UTC)), Close: 150}, //nolint:staticcheck // SA1019: source bars carry the deprecated string (feature 196)
		{Symbol: "AAPL", Timeframe: "1d", TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY, Time: timestamppb.New(time.Date(2026, 10, 15, 4, 0, 0, 0, time.UTC)), Close: 151}, //nolint:staticcheck // SA1019: source bars carry the deprecated string (feature 196)
	}
}

// cacheBarsSvc leaves s.repo nil: any re-read (or the old s.repo.InsertBars) panics.
func cacheBarsSvc(src *barsCancelSource, store *recordingBarsStore) *MarketDataService {
	reg := source.NewRegistry()
	reg.Register("alpaca", src)
	return &MarketDataService{registry: reg, barsStore: store}
}

type cachedBarsResult struct {
	bars  []*marketdatav1.Bar
	token string
}

func fetchAAPLDaily(ctx context.Context, svc *MarketDataService) cachedBarsResult {
	f := svc.fetchAndCacheBars(ctx, "AAPL", "1d",
		time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC), 500, true)
	return cachedBarsResult{bars: f.bars, token: f.token}
}

func goFetchAAPLDaily(ctx context.Context, svc *MarketDataService) <-chan cachedBarsResult {
	out := make(chan cachedBarsResult, 1)
	go func() { out <- fetchAAPLDaily(ctx, svc) }()
	return out
}

func awaitWithin[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
	var zero T
	return zero
}

func assertLiveAAPLPage(t *testing.T, ac string, got cachedBarsResult) {
	t.Helper()
	if len(got.bars) != len(aaplDailyBars()) || got.token != "" {
		t.Fatalf("@%s: got %d bars, token %q; want the %d-bar live page and token \"\"", ac, len(got.bars), got.token, len(aaplDailyBars()))
	}
	for _, b := range got.bars {
		if b.Symbol != "AAPL" || b.TimeframeEnum != commonv1.Timeframe_TIMEFRAME_1DAY {
			t.Errorf("@%s: returned bar %s/%v, want AAPL/TIMEFRAME_1DAY", ac, b.Symbol, b.TimeframeEnum)
		}
	}
}

func assertStoredDaily(t *testing.T, ac string, c insertBarsCall) {
	t.Helper()
	if len(c.timeframes) != len(aaplDailyBars()) {
		t.Fatalf("@%s: stored %d bars, want %d", ac, len(c.timeframes), len(aaplDailyBars()))
	}
	for i, tf := range c.timeframes {
		if tf != "1d" {
			t.Errorf("@%s: stored bar %d timeframe = %q, want \"1d\"", ac, i, tf)
		}
	}
}

func TestFetchAndCacheBars_AC6_DepartedClientBarsStillPersisted(t *testing.T) {
	rec := installWarnRecorder(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &recordingBarsStore{}
	svc := cacheBarsSvc(&barsCancelSource{fakeBackfillSource: &fakeBackfillSource{}, newBars: aaplDailyBars, cancel: cancel}, store)

	got := fetchAAPLDaily(ctx, svc)

	calls := store.snapshot()
	if len(calls) != 1 {
		t.Fatalf("@AC-6: InsertBars called %d times, want 1", len(calls))
	}
	c := calls[0]
	if c.ctxErr != nil {
		t.Errorf("@AC-6: write ctx already done at InsertBars entry: %v", c.ctxErr)
	}
	if !c.hasDeadline || !c.deadline.After(c.entryTime) || c.deadline.After(c.entryTime.Add(barsCacheWriteGrace)) {
		t.Errorf("@AC-6: write deadline = %v (set=%v), want within %v of entry %v", c.deadline, c.hasDeadline, barsCacheWriteGrace, c.entryTime)
	}
	assertStoredDaily(t, "AC-6", c)
	if n := rec.count("GetBars: cache insert failed"); n != 0 {
		t.Errorf("@AC-6: %d cache-insert WARNs, want 0", n)
	}
	if n := rec.count("GetBars: re-read after cache failed"); n != 0 {
		t.Errorf("@AC-6: %d re-read WARNs, want 0", n)
	}
	assertLiveAAPLPage(t, "AC-6", got)
}

func TestFetchAndCacheBars_AC12_ClientLeavesMidWriteStillPersists(t *testing.T) {
	rec := installWarnRecorder(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &recordingBarsStore{entered: make(chan struct{}, 3), release: make(chan struct{})}
	releaseWrite := sync.OnceFunc(func() { close(store.release) })
	t.Cleanup(releaseWrite)
	svc := cacheBarsSvc(&barsCancelSource{fakeBackfillSource: &fakeBackfillSource{}, newBars: aaplDailyBars}, store)

	done := goFetchAAPLDaily(ctx, svc)
	awaitWithin(t, store.entered, "InsertBars entry")
	cancel()
	wctx := store.snapshot()[0].ctx
	select {
	case <-wctx.Done():
		t.Fatalf("@AC-12: the client leaving mid-write canceled the persist: %v", wctx.Err())
	case <-time.After(50 * time.Millisecond):
	}
	releaseWrite()
	got := awaitWithin(t, done, "fetchAndCacheBars")

	calls := store.snapshot()
	if len(calls) != 1 {
		t.Fatalf("@AC-12: InsertBars called %d times, want 1", len(calls))
	}
	assertStoredDaily(t, "AC-12", calls[0])
	if n := len(rec.recs); n != 0 {
		t.Errorf("@AC-12: %d WARNs, want 0", n)
	}
	assertLiveAAPLPage(t, "AC-12", got)
}

func TestFetchAndCacheBars_AC7_LiveClientWriteHasNoDeadline(t *testing.T) {
	store := &recordingBarsStore{err: errors.New("stop")}
	svc := cacheBarsSvc(&barsCancelSource{fakeBackfillSource: &fakeBackfillSource{}, newBars: aaplDailyBars}, store)

	fetchAAPLDaily(context.Background(), svc)

	calls := store.snapshot()
	if len(calls) != 1 {
		t.Fatalf("@AC-7: InsertBars called %d times, want 1", len(calls))
	}
	if calls[0].hasDeadline {
		t.Errorf("@AC-7: live client's write gained a deadline %v", calls[0].deadline)
	}
	if calls[0].ctxErr != nil {
		t.Errorf("@AC-7: live client's write ctx done at entry: %v", calls[0].ctxErr)
	}
}

// Characterization guard: a genuine write failure for a live client still WARNs.
func TestFetchAndCacheBars_AC8_GenuineInsertFailureStillWarns(t *testing.T) {
	rec := installWarnRecorder(t)
	store := &recordingBarsStore{err: errors.New("insert: unique violation")}
	svc := cacheBarsSvc(&barsCancelSource{fakeBackfillSource: &fakeBackfillSource{}, newBars: aaplDailyBars}, store)

	got := fetchAAPLDaily(context.Background(), svc)

	if n := rec.count("GetBars: cache insert failed"); n != 1 {
		t.Fatalf("@AC-8: %d cache-insert WARNs, want 1", n)
	}
	if sym := rec.find("GetBars: cache insert failed").attrs["symbol"]; sym != "AAPL" {
		t.Errorf("@AC-8: WARN symbol = %q, want AAPL", sym)
	}
	assertLiveAAPLPage(t, "AC-8", got)
}

// Characterization guard: the write is detached, so a failure after the client left is genuine and WARNs.
func TestFetchAndCacheBars_AC11_DepartedClientFailingWriteStillWarns(t *testing.T) {
	rec := installWarnRecorder(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &recordingBarsStore{err: errors.New("insert: connection reset")}
	svc := cacheBarsSvc(&barsCancelSource{fakeBackfillSource: &fakeBackfillSource{}, newBars: aaplDailyBars}, store)

	got := fetchAAPLDaily(ctx, svc)

	if n := len(store.snapshot()); n != 1 {
		t.Fatalf("@AC-11: InsertBars called %d times, want 1", n)
	}
	if n := rec.count("GetBars: cache insert failed"); n != 1 {
		t.Fatalf("@AC-11: %d cache-insert WARNs, want 1", n)
	}
	assertLiveAAPLPage(t, "AC-11", got)
}

func TestFetchAndCacheBars_AC9_OnlyOneDepartedWriteAtATime(t *testing.T) {
	rec := installWarnRecorder(t)
	store := &recordingBarsStore{entered: make(chan struct{}, 3), release: make(chan struct{})}
	releaseWrite := sync.OnceFunc(func() { close(store.release) })
	t.Cleanup(releaseWrite)
	svc := cacheBarsSvc(&barsCancelSource{fakeBackfillSource: &fakeBackfillSource{}, newBars: aaplDailyBars}, store)
	departed := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}

	first := goFetchAAPLDaily(departed(), svc)
	awaitWithin(t, store.entered, "first departed InsertBars entry")

	second := awaitWithin(t, goFetchAAPLDaily(departed(), svc), "second departed fetchAndCacheBars")
	assertLiveAAPLPage(t, "AC-9", second)
	if n := len(store.snapshot()); n != 1 {
		t.Fatalf("@AC-9: InsertBars called %d times while the first departed write holds the slot, want 1", n)
	}
	if n := len(rec.recs); n != 0 {
		t.Errorf("@AC-9: %d WARNs for the skipped write, want 0", n)
	}

	releaseWrite()
	assertLiveAAPLPage(t, "AC-9", awaitWithin(t, first, "first departed fetchAndCacheBars"))
	calls := store.snapshot()
	if len(calls) != 1 {
		t.Fatalf("@AC-9: InsertBars called %d times after the first write finished, want 1", len(calls))
	}
	assertStoredDaily(t, "AC-9", calls[0])

	fetchAAPLDaily(departed(), svc)
	if n := len(store.snapshot()); n != 2 {
		t.Errorf("@AC-9: InsertBars called %d times after the slot freed, want 2 (a later departed write must run)", n)
	}
}

// limit=1 on a Monday morning: the page-sized window (3 days) starts after Friday's daily bar
// (stamped ~04:00Z), so the floored start must reach back past it; a wide window is never narrowed.
func TestRecentReadStart_FloorsSmallWindowsOnly(t *testing.T) {
	monday := time.Date(2026, 11, 9, 14, 0, 0, 0, time.UTC)
	fridayBar := time.Date(2026, 11, 6, 5, 0, 0, 0, time.UTC)

	narrow := monday.Add(-defaultBarLookback("1d", 1))
	if !narrow.After(fridayBar) {
		t.Fatalf("precondition: page-sized window %v should exclude Friday's bar", narrow)
	}
	if got := recentReadStart(narrow, monday); got.After(fridayBar) {
		t.Fatalf("recentReadStart(%v) = %v, want <= Friday bar %v", narrow, got, fridayBar)
	}

	wide := monday.Add(-defaultBarLookback("1d", 500))
	if got := recentReadStart(wide, monday); !got.Equal(wide) {
		t.Fatalf("wide window narrowed: got %v, want %v", got, wide)
	}
}

// ── feature 347: loop fetch bounds ──────────────────────────────────────────

const f347LoopIntervalMs = 200

func f347IntervalWatcher(key string) *config.Watcher {
	return config.MustSnapshotWatcher("marketdata", map[string]*configv1.ConfigValue{
		key: {Value: &configv1.ConfigValue_IntVal{IntVal: f347LoopIntervalMs}},
	})
}

func f347CountLogs(h *warmLogRecorder, msg, attr, value string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, r := range h.recs {
		if r.msg == msg && (attr == "" || r.attrs[attr] == value) {
			n++
		}
	}
	return n
}

// f347LateQuoteSource answers its first multi-quote call only once that call's context is done (2 s
// safety); later calls block until their context is done. Per-symbol calls are counted per context.
type f347LateQuoteSource struct {
	*fakeBatchBarsSource
	quotes map[string]*marketdatav1.Quote

	mu          sync.Mutex
	multiCtx    []context.Context
	multiAt     []time.Time
	perSymbolBy map[context.Context]int
}

func (f *f347LateQuoteSource) GetLatestQuotesMulti(ctx context.Context, _ []string) (map[string]*marketdatav1.Quote, error) {
	f.mu.Lock()
	first := len(f.multiCtx) == 0
	f.multiCtx = append(f.multiCtx, ctx)
	f.multiAt = append(f.multiAt, time.Now())
	f.mu.Unlock()
	if !first {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}
	return f.quotes, nil
}

func (f *f347LateQuoteSource) GetLatestQuote(ctx context.Context, _ string) (*marketdatav1.Quote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.perSymbolBy[ctx]++
	return nil, errors.New("no quote")
}

// f347LiveCtxQuoteStore rejects a write whose context is already done.
type f347LiveCtxQuoteStore struct{ *fakeQuoteStore }

func (f *f347LiveCtxQuoteStore) InsertQuote(ctx context.Context, q *marketdatav1.Quote) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.fakeQuoteStore.InsertQuote(ctx, q)
}

func (f *f347LiveCtxQuoteStore) inserted() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.inserts)
}

// @AC-32: the cycle's Alpaca call carries the interval deadline; cache writes keep the loop context.
func TestStartWarmQuotePoller_FetchBoundedWritesOnLoopContext_F347_AC32(t *testing.T) {
	rec := installWarmLogRecorder(t)
	src := &f347LateQuoteSource{
		fakeBatchBarsSource: &fakeBatchBarsSource{},
		quotes:              warmQuotes(time.Now(), "AAA", "BBB", "CCC"),
		perSymbolBy:         map[context.Context]int{},
	}
	store := &f347LiveCtxQuoteStore{fakeQuoteStore: &fakeQuoteStore{}}
	reg := source.NewRegistry()
	reg.Register("alpaca", src)
	svc := &MarketDataService{
		registry: reg, quoteStore: store, cfg: f347IntervalWatcher("stream.warm_interval_ms"),
		warmSymbols: warmSetAt(time.Now(), "AAA", "BBB", "CCC"),
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	began := time.Now()
	go func() {
		defer close(done)
		svc.StartWarmQuotePoller(ctx)
	}()
	for store.inserted() < 3 && time.Since(began) < 5*time.Second {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done

	if n := store.inserted(); n != 3 {
		t.Fatalf("cached quotes = %d, want 3 (writes must run on the loop context)", n)
	}
	if n := f347CountLogs(rec, telemetry.LoopTickOKMsg, "loop", string(telemetry.LoopWarmQuote)); n != 1 {
		t.Fatalf("loop tick ok records for warm_quote = %d, want 1", n)
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if n := src.perSymbolBy[src.multiCtx[0]]; n != 0 {
		t.Fatalf("per-symbol quote requests in the cycle = %d, want 0", n)
	}
	deadline, ok := src.multiCtx[0].Deadline()
	if !ok {
		t.Fatal("the multi-symbol quote fetch carried no deadline")
	}
	want := f347LoopIntervalMs * time.Millisecond
	if got := deadline.Sub(src.multiAt[0]); got < want-50*time.Millisecond || got > want+50*time.Millisecond {
		t.Fatalf("fetch deadline = %v after the cycle began, want %v within 50 ms", got, want)
	}
}

// ── feature 368: EDGAR is the code default of snapshot_source (@AC-13, @AC-14, @AC-21) ──────────

func aaplEdgarPeriod() *source.HistoricalFundamentalsPeriod {
	p := babaEdgarPeriod()
	p.Symbol = "AAPL"
	return p
}

// @AC-13: with no snapshot_source row the snapshot comes from EDGAR.
func TestGetFundamentals_DefaultSnapshotSourceIsEdgar_AC13_feature368(t *testing.T) {
	cfg := &fakeCfg{bools: map[string]bool{"edgar.enabled": true}, ints: map[string]int64{"edgar.cache_ttl_hours": 24}}
	svc, _ := edgarSnapshotSvc(aaplEdgarPeriod(), &marketdatav1.Quote{Symbol: "AAPL", AskPrice: 101, BidPrice: 99}, cfg, nil, "finnhub")
	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Source != "edgar" {
		t.Errorf("Source = %q, want \"edgar\" (the code default)", f.Source)
	}
}

// @AC-14: edgar with no producible EDGAR snapshot falls back to the configured vendor.
func TestGetFundamentals_EdgarNonFilerFallsBackToVendor_AC14_feature368(t *testing.T) {
	cfg := enabledCfg("finnhub")
	cfg.strings = map[string]string{"fundamentals.snapshot_source": "edgar"}
	cfg.bools["edgar.enabled"] = true
	cfg.bools["fmp.enabled"] = false
	vendor := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(50)}}
	svc, _ := edgarSnapshotSvc(nil, nil, cfg, vendor, "finnhub")
	f, err := svc.GetFundamentals(context.Background(), "TSM")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Source != "finnhub" {
		t.Errorf("Source = %q, want the configured vendor \"finnhub\"", f.Source)
	}
}

// @AC-21: a stored "vendor" value keeps serving the vendor although the default changed.
func TestGetFundamentals_StoredVendorStillServesVendor_AC21_feature368(t *testing.T) {
	cfg := enabledCfg("finnhub")
	cfg.strings = map[string]string{"fundamentals.snapshot_source": snapshotSourceVendor}
	vendor := &fakeFundSource{resp: &source.Fundamentals{Price: f64p(50)}}
	svc, _ := edgarSnapshotSvc(aaplEdgarPeriod(), &marketdatav1.Quote{Symbol: "AAPL", AskPrice: 101, BidPrice: 99}, cfg, vendor, "finnhub")
	f, err := svc.GetFundamentals(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("GetFundamentals: %v", err)
	}
	if f.Source != "finnhub" {
		t.Errorf("Source = %q, want \"finnhub\" (stored vendor)", f.Source)
	}
}

func TestSnapshotSource_DefaultAndFallbackAreEdgar_feature368(t *testing.T) {
	for _, c := range []struct {
		name   string
		stored map[string]string
		want   string
	}{
		{"unset", nil, snapshotSourceEdgar},
		{"edgar", map[string]string{"fundamentals.snapshot_source": "edgar"}, snapshotSourceEdgar},
		{"vendor", map[string]string{"fundamentals.snapshot_source": "vendor"}, snapshotSourceVendor},
		{"unrecognized", map[string]string{"fundamentals.snapshot_source": "edgr"}, snapshotSourceEdgar},
	} {
		svc := &MarketDataService{fundCfg: &fakeCfg{strings: c.stored}}
		if got := svc.snapshotSource(); got != c.want {
			t.Errorf("%s: snapshotSource() = %q, want %q", c.name, got, c.want)
		}
	}
}
