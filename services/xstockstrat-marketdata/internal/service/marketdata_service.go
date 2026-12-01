package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/marketdata/internal/config"
	"github.com/xstockstrat/marketdata/internal/finnhub"
	"github.com/xstockstrat/marketdata/internal/fmp"
	"github.com/xstockstrat/marketdata/internal/middleware"
	"github.com/xstockstrat/marketdata/internal/mtls"
	"github.com/xstockstrat/marketdata/internal/reconcile"
	"github.com/xstockstrat/marketdata/internal/repository"
	"github.com/xstockstrat/marketdata/internal/source"
	"github.com/xstockstrat/marketdata/internal/telemetry"
	"github.com/xstockstrat/marketdata/internal/timeframe"
)

// MarketDataService implements business logic for the marketdata service.
type MarketDataService struct {
	registry *source.Registry
	repo     *repository.MarketDataRepo
	cfg      *config.Watcher
	ledger   ledgerv1.LedgerServiceClient
	notify   notifyv1.NotifyServiceClient

	// subscribers maps subscriber ID → channel for streaming bars
	mu        sync.RWMutex
	barSubs   map[string]chan *marketdatav1.Bar
	quoteSubs map[string]chan *marketdatav1.Quote

	// warmSymbols is the demand-driven set GetLatestQuote/GetBars mark; the warm poller and bar
	// ingester keep their data fresh so later reads hit the cache, not a live Alpaca call.
	warmMu      sync.Mutex
	warmSymbols map[string]time.Time
	barHold     map[string]map[string]*barHoldEntry // symbol → tf; guarded by warmMu, never held across a vendor call

	// lastStaleCheck rate-limits the stale-bar refetch to one live fetch per (symbol|timeframe)
	// per interval, so a weekend (newest bar legitimately old) doesn't refetch on every poll.
	staleMu        sync.Mutex
	lastStaleCheck map[string]time.Time
	// lastEmptyFetch holds the time of the last confirmed-empty implicit miss per (symbol|timeframe);
	// only noteMissResult writes it.
	missMu         sync.Mutex
	lastEmptyFetch map[string]time.Time
	// departedBarsWrite admits at most one departed-client GetBars cache write at a time;
	// the zero value is usable, so test literals need no setup.
	departedBarsWrite atomic.Bool

	// quoteSingleflight coalesces concurrent batch-quote cold fetches keyed on the sorted cold set,
	// so N overlapping GetLatestQuotes calls for the same misses trigger one upstream Alpaca fetch
	// (feature 178, @AC-3). Distinct code path from staleMu — no shared lock, no deadlock.
	quoteSingleflight singleflight.Group

	// barsSingleflight coalesces concurrent batch-bars cold fetches keyed on sorted symbols + range
	// (feature 183). Same pattern as quoteSingleflight.
	barsSingleflight singleflight.Group

	// priceSingleflight coalesces concurrent batch-price fetches (feature 183).
	priceSingleflight singleflight.Group

	// fundamentals is the active fundamentals source, held separately from the OHLCV registry
	// (FR-2). Always non-nil (feature 082); marketdata.<fundProvider>.enabled gates use, not construction.
	fundamentals source.FundamentalsSource
	// fundProvider returns the live marketdata.fundamentals.provider; each request reads it ONCE
	// into a local so a mid-request flip cannot mix providers.
	fundProvider func() string
	// fundCfg / fundRepo are the config + repo surfaces the fundamentals RPCs use,
	// behind interfaces so the cache/quota/gate logic is unit-testable with stubs.
	fundCfg  fundamentalsConfig
	fundRepo fundamentalsRepo
	// historical point-in-time fundamentals (feature 198) — a separate lane from the snapshot
	// source above; EDGAR is held here and is never in the provider selector (FR-2 / T-3).
	histFundamentals source.HistoricalFundamentalsSource
	histRepo         histFundamentalsRepo
	// dividendSrc is the optional cash-dividend corporate-actions feed (feature 211, FR-4); nil-safe
	// (nil / disabled / an unentitled feed all leave dividend_yield missing, never a fabricated 0).
	dividendSrc source.DividendSource
	// ratioEnricher is the optional FMP ratio-fill pass; nil in v1 (no point-in-time FMP ratio
	// source exists — ratios-ttm is a current snapshot, look-ahead), the cap seam still guards it.
	ratioEnricher ratioEnricher
	// fmpBudget is the shared FMP UTC-day budget owned by the single *fmp.Client (feature 217);
	// nil = no FMP client wired (FMP paths treated as at-cap).
	fmpBudget fmpBudget
	// class is the sector-classification wiring (feature 217); zero value = disabled.
	class classificationState
	// etf is the cache-only ETF-label state (feature 215); zero value = no source wired.
	etf etfFlagState
	// assets is the Alpaca us_equity asset-set snapshot (feature 282); zero value = not loaded (every symbol servable).
	assets assetServabilityState

	// delisting is the delisted-symbol state (feature 352); zero value = no store wired (hook is a no-op).
	delisting delistingState

	// quotaAlert dedupes the 80%-quota WARNING to one emit per active window (UTC day for FMP,
	// rolling window for Finnhub — see maybeAlertQuota/fundamentalsQuota).
	quotaAlertMu     sync.Mutex
	quotaAlertBucket string
	// budgetCfg is the live int-config seam (price/quote budgets, quote lookback, retention days); prevClose is
	// BatchGetLatestPrice's previous-close seam. nil means code defaults / no lookup (test literals leave both unset).
	budgetCfg intGetter
	prevClose prevCloseReader
	// dailyCloses is GetLatestQuotes' stored-1d-close seam for one-sided marks; nil means mid-only marks.
	dailyCloses dailyCloseReader
	// dailyCoverage is GetDataCoverage's 1d session-time seam; nil falls back to the aggregate s.repo path.
	dailyCoverage dailyCoverageReader
	// quoteStore is the quote cache read/write seam; nil (test literals) treats every symbol as cold and caches nothing.
	quoteStore quoteStore
	// barsStore is the bar cache seam of BatchGetBars (nil treats every symbol as cold), of
	// fetchAndCacheBars and of the bar ingester, which require it non-nil: a nil store must panic,
	// never silently drop bars.
	barsStore barsBatchStore
	// retention drops expired quote chunks; nil (test literals) makes StartQuoteRetention a no-op.
	retention quoteRetention
	// barInserter is BackfillBars' bar write seam; a test literal whose source returns bars must set it.
	barInserter barInserter
}

// barInserter is the repo surface BackfillBars persists fetched bars through.
type barInserter interface {
	InsertBars(ctx context.Context, bars []*marketdatav1.Bar) error
}

// intGetter is the slice of *config.Watcher the per-call tunables (budgets, lookback, retention) are read from.
type intGetter interface {
	GetInt(key string, defaultVal int64) int64
}

// quoteStore is the repo surface GetLatestQuotes reads warm quotes from and caches quotes into.
type quoteStore interface {
	GetLatestQuotesBatch(ctx context.Context, symbols []string, since time.Time) (map[string]*marketdatav1.Quote, error)
	InsertQuote(ctx context.Context, q *marketdatav1.Quote) error
}

// barsBatchStore is the repo surface BatchGetBars reads warm bars from and caches cold bars into.
type barsBatchStore interface {
	QueryBarsBatch(ctx context.Context, symbols []string, tf string, start, end time.Time, max int32) (map[string][]*marketdatav1.Bar, error)
	InsertBars(ctx context.Context, bars []*marketdatav1.Bar) error
}

// quoteRetention is the repo surface the quote retention loop drops expired chunks through.
type quoteRetention interface {
	DropQuoteChunksBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// prevCloseReader is the repo surface BatchGetLatestPrice reads previous daily closes from.
type prevCloseReader interface {
	GetPreviousDailyCloseBatch(ctx context.Context, symbols []string, since time.Time) (map[string]float64, error)
}

// dailyCloseReader is the repo surface GetLatestQuotes reads the newest in-bound 1d close from (feature 231).
type dailyCloseReader interface {
	GetLatestDailyClosesBatch(ctx context.Context, symbols []string, since time.Time) (map[string]float64, error)
}

// dailyCoverageReader is the repo surface GetDataCoverage reads 1d coverage and stored session times from.
type dailyCoverageReader interface {
	GetDailyCoverage(ctx context.Context, symbol string, start, end time.Time) (earliest, latest time.Time, barCount int64, times []time.Time, err error)
}

// fundamentalsConfig is the slice of *config.Watcher the fundamentals RPCs read.
type fundamentalsConfig interface {
	GetBool(key string, defaultVal bool) bool
	GetInt(key string, defaultVal int64) int64
	GetString(key, defaultVal string) string
}

// fundamentalsRepo is the persistence surface for the fundamentals cache/quota.
type fundamentalsRepo interface {
	GetFundamentals(ctx context.Context, symbol string) (*source.Fundamentals, time.Time, bool, error)
	UpsertFundamentals(ctx context.Context, f *source.Fundamentals) error
	CountFundamentalsFetchedToday(ctx context.Context, src string) (int, error)
	CountFundamentalsFetchedSince(ctx context.Context, src string, since time.Time) (int, error)
}

// histFundamentalsRepo is the persistence surface for the point-in-time fundamentals store
// (feature 198), behind an interface so the RPC logic is unit-testable with stubs.
type histFundamentalsRepo interface {
	QueryHistoricalFundamentals(ctx context.Context, symbol string, asOf, rangeStart, rangeEnd time.Time, periodTypes []string, pageSize int, pageToken string) ([]source.HistoricalFundamentalsPeriod, string, error)
	LatestHistoricalFundamental(ctx context.Context, symbol string, asOf time.Time) (*source.HistoricalFundamentalsPeriod, error)
	CloseAt(ctx context.Context, symbol string, date, since time.Time) (*float64, error)
	UpsertDividends(ctx context.Context, divs []source.CashDividend) error
	SumDividendsInWindow(ctx context.Context, symbol string, asOf, windowStart time.Time) (float64, bool, error)
	// feature 348: the backfill reads every stored row of a symbol and replaces the ones the
	// derivation no longer reproduces in one transaction.
	ListHistoricalRows(ctx context.Context, symbol string) ([]source.HistoricalPriceState, error)
	ReplaceHistoricalFundamentals(ctx context.Context, symbol string, deletes []source.HistoricalPriceState, inserts []source.HistoricalFundamentalsPeriod) error
	// feature 216: price-join recovery of an existing row.
	UpdateHistoricalPriceJoin(ctx context.Context, symbol, fiscalPeriod, periodType string, price, marketCap, peRatio, pbRatio, dividendYield *float64) error
	// feature 223: derivation-version upgrade of stored rows + edgar snapshot-cache invalidation.
	RederiveHistoricalFundamentals(ctx context.Context, p source.HistoricalFundamentalsPeriod) (bool, error)
	DeleteEdgarSnapshot(ctx context.Context, symbol string) error
}

// ratioEnricher optionally fills a ratio EDGAR + the price-join cannot supply. v1 wires nil.
type ratioEnricher interface {
	Enrich(ctx context.Context, p *source.HistoricalFundamentalsPeriod) error
}

// NewMarketDataService creates the service and dials ledger + notify. fundamentals is the
// active source (always non-nil); provider names it and is read live, once per request.
func NewMarketDataService(
	registry *source.Registry,
	repo *repository.MarketDataRepo,
	cfgWatcher *config.Watcher,
	ledgerEndpoint string,
	notifyEndpoint string,
	fundamentals source.FundamentalsSource,
	provider func() string,
	histFundamentals source.HistoricalFundamentalsSource,
	dividendSrc source.DividendSource,
) (*MarketDataService, error) {
	ledgerCreds, err := mtls.ClientConfig("xstockstrat-ledger")
	if err != nil {
		return nil, fmt.Errorf("mtls ledger: %w", err)
	}
	ledgerConn, err := grpc.NewClient(ledgerEndpoint, grpc.WithTransportCredentials(ledgerCreds), grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial ledger: %w", err)
	}
	notifyCreds, err := mtls.ClientConfig("xstockstrat-notify")
	if err != nil {
		return nil, fmt.Errorf("mtls notify: %w", err)
	}
	notifyConn, err := grpc.NewClient(notifyEndpoint, grpc.WithTransportCredentials(notifyCreds), grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial notify: %w", err)
	}
	svc := &MarketDataService{
		registry:         registry,
		repo:             repo,
		cfg:              cfgWatcher,
		ledger:           ledgerv1.NewLedgerServiceClient(ledgerConn),
		notify:           notifyv1.NewNotifyServiceClient(notifyConn),
		barSubs:          make(map[string]chan *marketdatav1.Bar),
		quoteSubs:        make(map[string]chan *marketdatav1.Quote),
		warmSymbols:      make(map[string]time.Time),
		lastStaleCheck:   make(map[string]time.Time),
		lastEmptyFetch:   make(map[string]time.Time),
		fundamentals:     fundamentals,
		fundProvider:     provider,
		fundCfg:          cfgWatcher,
		fundRepo:         repo,
		histFundamentals: histFundamentals,
		histRepo:         repo,
		dividendSrc:      dividendSrc,
	}
	// Assigned only when non-nil: a nil pointer in an interface field defeats the nil-seam default.
	if cfgWatcher != nil {
		svc.budgetCfg = cfgWatcher
	}
	if repo != nil {
		svc.prevClose = repo
		svc.barInserter = repo
		svc.dailyCloses = repo
		svc.dailyCoverage = repo
		svc.quoteStore = repo
		svc.barsStore = repo
		svc.retention = repo
	}
	return svc, nil
}

// GetBars retrieves historical OHLCV bars, querying from TimescaleDB.
func (s *MarketDataService) GetBars(ctx context.Context, req *marketdatav1.GetBarsRequest) (*marketdatav1.GetBarsResponse, error) {
	// Normalize the requested interval to the canonical DB spelling (ingester/backfill store
	// canonical); without it QueryBars never matches. Prefer the enum, fall back to the string.
	legacyTf := req.Timeframe //nolint:staticcheck // SA1019: string timeframe read during one-release deprecation window (053)
	canonicalTf := legacyTf
	if c, rErr := timeframe.Resolve(req.GetTimeframeEnum(), legacyTf); rErr == nil {
		canonicalTf = c
	}

	// Only "1d" is servable — reject before markWarm/DB/live so a rejected request never warms a
	// symbol or spends an Alpaca call. Coverage/Delete stay permissive (see their docs).
	if canonicalTf != "1d" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("timeframe %q not supported; only \"1d\" is servable", canonicalTf))
	}

	// A charted symbol becomes "warm" so the always-on bar ingester keeps it fresh.
	// A stored-only read never warms, fetches or records demand.
	var snap *assetSet
	if !req.GetStoredOnly() {
		snap, _ = s.markWarmIfServable(req.Symbol)
	}

	pageSize := 500
	pageToken := ""
	if req.Page != nil {
		if req.Page.PageSize > 0 {
			pageSize = int(req.Page.PageSize)
		}
		pageToken = req.Page.PageToken
	}

	var start, end time.Time
	if req.Range != nil {
		if req.Range.Start != nil {
			start = req.Range.Start.AsTime()
		}
		if req.Range.End != nil {
			end = req.Range.End.AsTime()
		}
	}
	// No explicit range START = "latest bars" read (charts/screener) → newest page; WITH a start =
	// paginated backtest → oldest-page-forward. startImplicit also gates the staleness refetch below.
	startImplicit := req.Range == nil || req.Range.Start == nil
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		// Size the implicit window to the requested page for this timeframe (not a flat 24h, which
		// yields ~0 bars for a daily chart on a weekend); 3× slack absorbs market-closed gaps.
		start = end.Add(-defaultBarLookback(canonicalTf, pageSize))
	}

	// The newest-page read gets a floored lower bound; the token walk (QueryBars) keeps `start`.
	readStart := start
	if startImplicit {
		readStart = recentReadStart(start, end)
	}

	var (
		bars      []*marketdatav1.Bar
		nextToken string
		err       error
	)
	if startImplicit && pageToken == "" {
		// Newest page (ascending): charts/screener fetch only page one, so QueryBars' oldest-page-forward
		// read would render months-old bars for any symbol with more than pageSize stored.
		bars, err = s.repo.QueryRecentBars(ctx, req.Symbol, canonicalTf, readStart, end, pageSize)
	} else {
		bars, nextToken, err = s.repo.QueryBars(ctx, req.Symbol, canonicalTf, start, end, pageSize, pageToken)
	}
	if err != nil {
		return nil, fmt.Errorf("query bars: %w", err)
	}

	// Live-fetch fallback (first page only), via fetchAndCacheBars: (1) DB miss — no stored bars;
	// (2) staleness — implicit-window read whose newest bar is older than one interval (rate-limited).
	if pageToken == "" && !req.GetStoredOnly() {
		refetch := len(bars) == 0
		if !refetch && startImplicit && len(bars) > 0 {
			if interval := timeframe.Interval(canonicalTf); interval > 0 {
				newest := bars[len(bars)-1].GetTime().AsTime()
				if time.Since(newest) > interval && s.staleCheckDue(req.Symbol, canonicalTf, interval, time.Now()) {
					refetch = true
				}
			}
		}
		if refetch && liveFetchAllowed(snap, req.Symbol) {
			bars, nextToken = s.liveRefetch(ctx, req.Symbol, canonicalTf, start, readStart, end, pageSize, startImplicit, bars, nextToken, time.Now())
		}
	}

	return &marketdatav1.GetBarsResponse{
		Bars: bars,
		Page: &commonv1.PageResponse{NextPageToken: nextToken},
	}, nil
}

// staleCheckDue reports whether a stale-bar refetch may run now for this (symbol,timeframe) and
// atomically marks it done — so at most one live Alpaca fetch runs per interval.
func (s *MarketDataService) staleCheckDue(symbol, tf string, interval time.Duration, now time.Time) bool {
	key := symbol + "|" + tf
	s.staleMu.Lock()
	defer s.staleMu.Unlock()
	if last, ok := s.lastStaleCheck[key]; ok && now.Sub(last) < interval {
		return false
	}
	s.lastStaleCheck[key] = now
	return true
}

// barsCacheWriteGrace bounds a GetBars cache write only after its client has left; never lengthen it
// without re-checking how long a departed write may hold a pooled connection.
const barsCacheWriteGrace = 5 * time.Second

// cacheLiveBars persists live bars on a context detached from the client's cancel. skipped reports a
// departed-client write dropped because another departed write holds the slot.
func (s *MarketDataService) cacheLiveBars(ctx context.Context, live []*marketdatav1.Bar) (skipped bool, err error) {
	if ctx.Err() != nil {
		if !s.departedBarsWrite.CompareAndSwap(false, true) {
			return true, nil
		}
		defer s.departedBarsWrite.Store(false)
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), barsCacheWriteGrace)
		defer cancel()
		return false, s.barsStore.InsertBars(wctx, live)
	}
	wctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(barsCacheWriteGrace, cancel) })
	defer stop()
	return false, s.barsStore.InsertBars(wctx, live)
}

// warnUnlessDone logs WARN on a live ctx and Debug with ctx_done=true on a done one. It keys on ctx
// state, never on the error text: a context.Canceled from a live ctx is a genuine failure.
func warnUnlessDone(ctx context.Context, msg string, args ...any) {
	if ctx.Err() != nil {
		slog.DebugContext(ctx, msg, append(args, "ctx_done", true)...)
		return
	}
	slog.WarnContext(ctx, msg, args...)
}

// fetchAndCacheBars persists the fetched bars even if the client leaves (bounded by barsCacheWriteGrace
// after departure); on write/re-read failure it logs and returns the live page, never an error (MARKETDATA-3).
func (s *MarketDataService) fetchAndCacheBars(ctx context.Context, symbol, tf string, start, end time.Time, pageSize int, recent bool) barsFetch {
	src, err := s.registry.Get("")
	if err != nil {
		slog.WarnContext(ctx, "GetBars: resolve source failed", "symbol", symbol, "error", err)
		return barsFetch{}
	}
	live, err := src.GetBars(ctx, symbol, tf, start, end)
	if err != nil {
		warnUnlessDone(ctx, "GetBars: live fetch failed", "symbol", symbol, "timeframe", tf, "error", err)
		return barsFetch{}
	}
	if len(live) == 0 {
		return barsFetch{confirmedEmpty: ctx.Err() == nil}
	}
	skipped, err := s.cacheLiveBars(ctx, live)
	if skipped {
		return barsFetch{bars: truncateBars(live, pageSize, recent)}
	}
	if err != nil {
		slog.WarnContext(ctx, "GetBars: cache insert failed", "symbol", symbol, "error", err)
		return barsFetch{bars: truncateBars(live, pageSize, recent)}
	}
	if ctx.Err() != nil {
		return barsFetch{bars: truncateBars(live, pageSize, recent)}
	}
	if recent {
		bars, err := s.repo.QueryRecentBars(ctx, symbol, tf, start, end, pageSize)
		if err != nil {
			warnUnlessDone(ctx, "GetBars: re-read after cache failed", "symbol", symbol, "error", err)
			return barsFetch{bars: truncateBars(live, pageSize, recent)}
		}
		return barsFetch{bars: bars}
	}
	bars, nextToken, err := s.repo.QueryBars(ctx, symbol, tf, start, end, pageSize, "")
	if err != nil {
		warnUnlessDone(ctx, "GetBars: re-read after cache failed", "symbol", symbol, "error", err)
		return barsFetch{bars: truncateBars(live, pageSize, recent)}
	}
	return barsFetch{bars: bars, token: nextToken}
}

// truncateBars returns at most pageSize bars from a freshly-fetched (ascending) live slice — the
// NEWEST page when recent, else the first page — used only on the cache-write-failure fallback.
func truncateBars(live []*marketdatav1.Bar, pageSize int, recent bool) []*marketdatav1.Bar {
	if len(live) <= pageSize {
		return omitDeprecatedTimeframe(live)
	}
	if recent {
		return omitDeprecatedTimeframe(live[len(live)-pageSize:])
	}
	return omitDeprecatedTimeframe(live[:pageSize])
}

// omitDeprecatedTimeframe clears the deprecated string timeframe on source bars returned to a caller
// (feature 196). Call only after InsertBars, which persists that field, and before bars are shared.
func omitDeprecatedTimeframe(bars []*marketdatav1.Bar) []*marketdatav1.Bar {
	for _, b := range bars {
		b.Timeframe = "" //nolint:staticcheck // SA1019: clearing the deprecated field (feature 196)
	}
	return bars
}

// defaultBarLookback sizes the implicit window to cover at least `bars` bars of the timeframe,
// times a slack multiplier for market-closed gaps. Unknown timeframes fall back to a day.
func defaultBarLookback(canonicalTf string, bars int) time.Duration {
	interval := timeframe.Interval(canonicalTf)
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	if bars <= 0 {
		bars = 100
	}
	const slack = 3
	return time.Duration(bars) * interval * slack
}

// recentBarsMinLookback bounds every "newest daily bars" read (newest page, previous close, PIT CloseAt): long
// enough to span holiday weekends, short enough that TimescaleDB skips old ohlcv chunks.
const recentBarsMinLookback = 14 * 24 * time.Hour

// recentReadStart widens start to at least recentBarsMinLookback before end, never narrows it.
func recentReadStart(start, end time.Time) time.Time {
	if floor := end.Add(-recentBarsMinLookback); floor.Before(start) {
		return floor
	}
	return start
}

// GetDataCoverage reports stored OHLCV coverage for a symbol+timeframe. Deliberately permissive
// on 15m/1h (unlike GetBars) so historical rows stay inspectable — do not "fix" this asymmetry.
func (s *MarketDataService) GetDataCoverage(ctx context.Context, req *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
	if req.Symbol == "" {
		return nil, fmt.Errorf("symbol required")
	}
	canonical, err := timeframe.Resolve(req.GetTimeframe(), "")
	if err != nil {
		return nil, fmt.Errorf("resolve timeframe: %w", err)
	}

	var start, end time.Time
	if req.Range != nil {
		if req.Range.Start != nil {
			start = req.Range.Start.AsTime()
		}
		if req.Range.End != nil {
			end = req.Range.End.AsTime()
		}
	}
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		// "full history" floor when no range is supplied.
		start = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	}

	daily := canonical == "1d" && s.dailyCoverage != nil
	var (
		earliest, latest time.Time
		count            int64
		times            []time.Time
	)
	if daily {
		earliest, latest, count, times, err = s.dailyCoverage.GetDailyCoverage(ctx, req.Symbol, start, end)
	} else {
		earliest, latest, count, err = s.repo.GetCoverage(ctx, req.Symbol, canonical, start, end)
	}
	if err != nil {
		return nil, fmt.Errorf("get coverage: %w", err)
	}

	resp := &marketdatav1.GetDataCoverageResponse{
		Symbol:    req.Symbol,
		Timeframe: req.GetTimeframe(),
		BarsTotal: count,
	}
	if count > 0 {
		resp.Earliest = timestamppb.New(earliest)
		resp.Latest = timestamppb.New(latest)
		resp.CoveredRanges = []*marketdatav1.CoverageRange{{
			Start:    timestamppb.New(earliest),
			End:      timestamppb.New(latest),
			BarCount: count,
		}}
	}
	var gaps []timeframe.Gap
	if daily {
		gaps = timeframe.ComputeSessionGaps(start, end, times, time.Now())
	} else {
		gaps = timeframe.ComputeGaps(start, end, earliest, latest, count)
	}
	for _, g := range gaps {
		resp.Gaps = append(resp.Gaps, &commonv1.TimeRange{
			Start: timestamppb.New(g.Start),
			End:   timestamppb.New(g.End),
		})
	}
	return resp, nil
}

// resolveDeletePlan validates a delete and computes the scoped (timeframe,start,end). Pure/testable;
// enforces symbol-required + admin-only (scope&0x04) + optional window cap. Permissive on 15m/1h — don't "fix".
func resolveDeletePlan(symbol, accessScope string, tf commonv1.Timeframe, rng *commonv1.TimeRange, maxDays int64) (canonical string, start, end time.Time, err error) {
	if symbol == "" {
		return "", time.Time{}, time.Time{}, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("symbol required; refusing unbounded delete"))
	}
	// Admin gate (0x04): destructive op, admin/operator only (FR-7).
	scope, _ := strconv.Atoi(accessScope)
	if scope&0x04 == 0 {
		return "", time.Time{}, time.Time{}, connect.NewError(connect.CodePermissionDenied, fmt.Errorf("admin scope required"))
	}
	// Resolve timeframe: UNSPECIFIED → "" = delete across all timeframes for the symbol/range.
	if tf != commonv1.Timeframe_TIMEFRAME_UNSPECIFIED {
		canonical, err = timeframe.Resolve(tf, "")
		if err != nil {
			return "", time.Time{}, time.Time{}, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("resolve timeframe: %w", err))
		}
	}
	if rng != nil {
		if rng.Start != nil {
			start = rng.Start.AsTime()
		}
		if rng.End != nil {
			end = rng.End.AsTime()
		}
	}
	// Delete-window guard: when maxDays > 0 and a bounded range exceeds it, reject. A whole-symbol
	// delete (no range) is exempt.
	if maxDays > 0 && !start.IsZero() && !end.IsZero() && end.Sub(start) > time.Duration(maxDays)*24*time.Hour {
		return "", time.Time{}, time.Time{}, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("delete range %d days exceeds marketdata.backfill.max_delete_days=%d",
				int(end.Sub(start).Hours()/24), maxDays))
	}
	return canonical, start, end, nil
}

// DeleteBackfilledData performs a scoped, admin-only delete of backfilled OHLCV bars (FR-5).
// Symbol required (guards against unbounded delete); range/timeframe optional. Emits an audit event.
func (s *MarketDataService) DeleteBackfilledData(ctx context.Context, req *marketdatav1.DeleteBackfilledDataRequest) (*marketdatav1.DeleteBackfilledDataResponse, error) {
	canonical, start, end, err := resolveDeletePlan(
		req.Symbol,
		middleware.FromContext(ctx).AccessScope,
		req.Timeframe,
		req.Range,
		s.cfg.GetInt("backfill.max_delete_days", 0),
	)
	if err != nil {
		return nil, err
	}

	n, err := s.repo.DeleteBars(ctx, req.Symbol, canonical, start, end)
	if err != nil {
		return nil, fmt.Errorf("delete bars: %w", err)
	}
	s.emitEvent(ctx, "marketdata.backfill.data_deleted", "backfill:delete:"+req.Symbol, map[string]interface{}{
		"symbol":       req.Symbol,
		"timeframe":    canonical,
		"rows_deleted": n,
	})
	return &marketdatav1.DeleteBackfilledDataResponse{RowsDeleted: n}, nil
}

// GetLatestQuote returns the most recent quote for a symbol from the DB.
func (s *MarketDataService) GetLatestQuote(ctx context.Context, symbol string) (*marketdatav1.Quote, error) {
	// Track the symbol so the warm poller keeps its quote fresh in the DB.
	newlyWarm := s.markWarm(symbol)

	since := s.quoteSince()
	// A symbol inserted just now was unpolled, so its cached quote may be arbitrarily old: read it cold.
	if !newlyWarm {
		if q, err := s.repo.GetLatestQuote(ctx, symbol, since); err == nil {
			return q, nil
		}
	}
	// DB miss — fall back to the live source and cache the result so the next
	// read (and the warm poller) can serve it from the DB.
	src, srcErr := s.registry.Get("")
	if srcErr != nil {
		return nil, srcErr
	}
	live, liveErr := src.GetLatestQuote(ctx, symbol)
	if liveErr != nil {
		return nil, liveErr
	}
	if err := s.cacheQuote(ctx, live, since); err != nil {
		warnUnlessDone(ctx, "GetLatestQuote: cache insert failed", "symbol", symbol, "error", err)
	}
	return live, nil
}

// GetLatestQuotes returns the latest quote per symbol (warm cache read + one coalesced, budgeted cold fetch; a symbol
// neither yields is omitted, never zero-filled). Each returned quote is a clone carrying mark_price per the proto rule.
func (s *MarketDataService) GetLatestQuotes(ctx context.Context, symbols []string) ([]*marketdatav1.Quote, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	fresh := map[string]bool{}
	for _, sym := range symbols {
		if s.markWarm(sym) {
			fresh[sym] = true
		}
	}
	// Warm (cached) hits in one query. s.repo is nil only on the no-DB unit-test path (feature 178
	// @AC-3 single-flight coverage) — there every symbol is treated as cold.
	since := s.quoteSince()
	warm := map[string]*marketdatav1.Quote{}
	if s.quoteStore != nil {
		var err error
		warm, err = s.quoteStore.GetLatestQuotesBatch(ctx, symbols, since)
		if err != nil {
			return nil, err
		}
		for sym := range fresh {
			delete(warm, sym)
		}
	}
	var cold, needClose []string
	for _, sym := range symbols {
		q, ok := warm[sym]
		if !ok {
			cold = append(cold, sym)
		}
		if !ok || q.AskPrice <= 0 || q.BidPrice <= 0 {
			needClose = append(needClose, sym)
		}
	}
	closesCh := s.lookupMarkCloses(ctx, needClose)
	if len(cold) > 0 {
		sortedCold := append([]string(nil), cold...)
		sort.Strings(sortedCold)
		key := strings.Join(sortedCold, ",")
		v, fetchErr, _ := s.quoteSingleflight.Do(key, func() (interface{}, error) {
			// Detached: coalesced waiters must not die with the first caller's cancel or deadline.
			fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resolveQuoteBatchBudget(s.budgetCfg))
			defer cancel()
			src, e := s.registry.Get("")
			if e != nil {
				return nil, e
			}
			ms, ok := src.(source.MultiSymbolSource)
			if !ok {
				return map[string]*marketdatav1.Quote{}, nil
			}
			coldMap, e := ms.GetLatestQuotesMulti(fctx, sortedCold)
			if e != nil {
				return nil, e
			}
			// Cache each cold quote independently (ON CONFLICT upsert, not one wrapping txn) —
			// matches the singular path (:424) and the warm poller (:520). s.repo is nil only on
			// the no-DB unit-test path.
			for _, q := range coldMap {
				if q == nil {
					continue
				}
				if insErr := s.cacheQuote(fctx, q, since); insErr != nil {
					slog.WarnContext(ctx, "GetLatestQuotes: cache insert failed", "symbol", q.Symbol, "error", insErr)
				}
			}
			return coldMap, nil
		})
		if fetchErr != nil {
			slog.WarnContext(ctx, "GetLatestQuotes: cold fetch failed", "cold", len(cold), "error", fetchErr)
		} else if coldMap, ok := v.(map[string]*marketdatav1.Quote); ok {
			for _, q := range coldMap {
				if q != nil {
					warm[q.Symbol] = q
				}
			}
		}
	}
	closes := <-closesCh
	out := make([]*marketdatav1.Quote, 0, len(warm))
	for _, q := range warm {
		out = append(out, withMark(q, closes))
	}
	return out, nil
}

// lookupMarkCloses starts the stored-1d-close read concurrently with the cold fetch (bound W + max(B, C)); the caller
// must always receive exactly once. Per-caller, not detached: the caller's deadline also ends it.
func (s *MarketDataService) lookupMarkCloses(ctx context.Context, symbols []string) <-chan map[string]float64 {
	ch := make(chan map[string]float64, 1)
	if s.dailyCloses == nil || len(symbols) == 0 {
		ch <- nil
		return ch
	}
	go func() {
		cctx, cancel := context.WithTimeout(ctx, resolveQuoteMarkBudget(s.budgetCfg))
		defer cancel()
		closes, err := s.dailyCloses.GetLatestDailyClosesBatch(cctx, symbols, time.Now().Add(-resolveMarkCloseMaxAge(s.budgetCfg)))
		if err != nil {
			slog.WarnContext(ctx, "GetLatestQuotes: mark lookup failed", "symbols", len(symbols), "error", err, "ctx_done", ctx.Err() != nil)
			closes = nil
		}
		ch <- closes
	}()
	return ch
}

// withMark returns a clone of q (cold quotes are shared across singleflight waiters) with mark_price set to the
// two-sided mid, else the stored close; a one-sided quote is never averaged and the raw sides are never touched.
func withMark(q *marketdatav1.Quote, closes map[string]float64) *marketdatav1.Quote {
	m := proto.Clone(q).(*marketdatav1.Quote)
	switch {
	case m.AskPrice > 0 && m.BidPrice > 0:
		m.MarkPrice = proto.Float64((m.AskPrice + m.BidPrice) / 2)
	case closes[m.Symbol] > 0:
		m.MarkPrice = proto.Float64(closes[m.Symbol])
	}
	return m
}

// GetLatestPrice returns the latest trade price + prior-session daily close. Either value is left
// UNSET (never 0) when unavailable so callers can tell "no data" from a real zero (AC-11).
func (s *MarketDataService) GetLatestPrice(ctx context.Context, symbol string) (*marketdatav1.LatestPrice, error) {
	// Track the symbol so the warm poller / bar ingester keep its data fresh.
	s.markWarm(symbol)

	out := &marketdatav1.LatestPrice{Symbol: symbol, Source: "alpaca"}

	if src, err := s.registry.Get(""); err == nil {
		if lt, ok := src.(source.LatestTradeSource); ok {
			if price, ts, tErr := lt.GetLatestTrade(ctx, symbol); tErr == nil {
				out.LastPrice = &price
				out.LastTradeTime = timestamppb.New(ts)
			} else {
				slog.WarnContext(ctx, "GetLatestPrice: latest-trade fetch failed", "symbol", symbol, "error", tErr)
			}
		}
	}

	if prev, ok, err := s.repo.GetPreviousDailyClose(ctx, symbol, time.Now().Add(-recentBarsMinLookback)); err != nil {
		slog.WarnContext(ctx, "GetLatestPrice: prev daily close read failed", "symbol", symbol, "error", err)
	} else if ok {
		out.PrevClose = &prev
	}

	return out, nil
}

// BatchGetBars returns historical bars for multiple symbols in a single round-trip (feature 183).
// Warm (cached) bars are read from DB via LATERAL JOIN; cold (uncached) symbols are fetched from
// the live source in one multi-symbol call, coalesced under singleflight, then cached.
func (s *MarketDataService) BatchGetBars(ctx context.Context, req *marketdatav1.BatchGetBarsRequest) (*marketdatav1.BatchGetBarsResponse, error) {
	if len(req.Symbols) == 0 {
		return &marketdatav1.BatchGetBarsResponse{}, nil
	}
	// Normalize timeframe; reject non-daily (design decision: combinatorial lock-budget risk).
	legacyTf := req.Timeframe //nolint:staticcheck // SA1019: string timeframe read during one-release deprecation window (322)
	canonicalTf := legacyTf
	if resolved, rErr := timeframe.Resolve(req.GetTimeframeEnum(), legacyTf); rErr == nil {
		canonicalTf = resolved
	}
	if canonicalTf != "1d" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("timeframe %q not supported; only \"1d\" is servable for batch", canonicalTf))
	}

	var start, end time.Time
	if req.Start != nil {
		start = req.Start.AsTime()
	}
	if req.End != nil {
		end = req.End.AsTime()
	}
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		start = end.Add(-defaultBarLookback(canonicalTf, int(req.MaxBarsPerSymbol)))
	}

	maxBars := req.MaxBarsPerSymbol
	if maxBars <= 0 {
		maxBars = 500
	}

	snap, _ := s.markWarmIfServable(req.Symbols...)

	// Warm path: batch LATERAL JOIN from DB.
	warm := map[string][]*marketdatav1.Bar{}
	if s.barsStore != nil {
		var err error
		warm, err = s.barsStore.QueryBarsBatch(ctx, req.Symbols, canonicalTf, start, end, maxBars)
		if err != nil {
			return nil, fmt.Errorf("batch get bars warm: %w", err)
		}
	}

	// Cold path: symbols with no DB bars.
	var cold []string
	for _, sym := range req.Symbols {
		if _, ok := warm[sym]; !ok && snap.servable(sym) {
			cold = append(cold, sym)
		}
	}
	if len(cold) > 0 {
		sortedCold := append([]string(nil), cold...)
		sort.Strings(sortedCold)
		key := fmt.Sprintf("batch:%s:%s:%d:%d:%t", strings.Join(sortedCold, ","), canonicalTf, start.Unix(), end.Unix(), req.AllowPartial)
		fetch := func(fctx context.Context) (interface{}, error) {
			src, e := s.registry.Get("")
			if e != nil {
				return nil, e
			}
			ms, ok := src.(source.MultiSymbolSource)
			if !ok {
				return map[string][]*marketdatav1.Bar{}, nil
			}
			coldMap, e := ms.GetBarsMulti(fctx, sortedCold, canonicalTf, start, end)
			if e != nil {
				return nil, e
			}
			// Cache each cold symbol's bars (upsert) — matches the singular GetBars cache path.
			if s.barsStore != nil {
				for _, bars := range coldMap {
					if len(bars) > 0 {
						if insErr := s.barsStore.InsertBars(fctx, bars); insErr != nil {
							slog.WarnContext(ctx, "BatchGetBars: cache insert failed", "error", insErr)
						}
					}
				}
			}
			for _, bars := range coldMap {
				omitDeprecatedTimeframe(bars)
			}
			return coldMap, nil
		}
		var v interface{}
		var fetchErr error
		if !req.AllowPartial {
			v, fetchErr, _ = s.barsSingleflight.Do(key, func() (interface{}, error) { return fetch(ctx) })
			if fetchErr != nil {
				return nil, fetchErr
			}
		} else {
			v, fetchErr = s.partialColdFetch(ctx, key, cold, fetch)
			if fetchErr != nil {
				v = nil
			}
		}
		if coldMap, ok := v.(map[string][]*marketdatav1.Bar); ok {
			for sym, bars := range coldMap {
				if len(bars) > 0 {
					if int32(len(bars)) > maxBars {
						bars = bars[:maxBars]
					}
					warm[sym] = bars
				}
			}
		}
	}

	results := make([]*marketdatav1.SymbolBars, 0, len(warm))
	for sym, bars := range warm {
		results = append(results, &marketdatav1.SymbolBars{
			Symbol: sym,
			Bars:   bars,
		})
	}
	return &marketdatav1.BatchGetBarsResponse{Results: results}, nil
}

// barsPartialMargin is reply headroom inside the caller's deadline for an allow_partial cold fetch (design §10).
const barsPartialMargin = 250 * time.Millisecond

// partialColdFetch runs an allow_partial cold fetch on a budget detached from the caller's cancel, so a
// leader's cancel never fails its singleflight waiters; any failure falls back to the stored bars.
func (s *MarketDataService) partialColdFetch(ctx context.Context, key string, cold []string, fetch func(context.Context) (interface{}, error)) (interface{}, error) {
	fctx := ctx
	var budget time.Duration
	if dl, ok := ctx.Deadline(); ok {
		if budget = time.Until(dl) - barsPartialMargin; budget <= 0 {
			slog.WarnContext(ctx, "BatchGetBars: no deadline budget for cold fetch; returning stored bars", "cold", cold)
			return nil, context.DeadlineExceeded
		}
		var cancel context.CancelFunc
		fctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), budget)
		defer cancel()
	}
	v, err, _ := s.barsSingleflight.Do(key, func() (interface{}, error) { return fetch(fctx) })
	if err != nil {
		slog.WarnContext(ctx, "BatchGetBars: cold fetch failed; returning stored bars",
			"cold", cold, "budget_ms", budget.Milliseconds(), "error", err)
	}
	return v, err
}

// BatchGetLatestPrice returns live price + previous daily close for multiple symbols in one
// round-trip (feature 183). Symbols missing from Alpaca or DB are omitted (AC-11).
func (s *MarketDataService) BatchGetLatestPrice(ctx context.Context, req *marketdatav1.BatchGetLatestPriceRequest) (*marketdatav1.BatchGetLatestPriceResponse, error) {
	if len(req.Symbols) == 0 {
		return &marketdatav1.BatchGetLatestPriceResponse{}, nil
	}
	snap, _ := s.markWarmIfServable(req.Symbols...)

	// Singleflight keyed on sorted symbols.
	sorted := append([]string(nil), req.Symbols...)
	sort.Strings(sorted)
	key := "batch-price:" + strings.Join(sorted, ",")

	type batchResult struct {
		trades    map[string]*source.Trade
		prevClose map[string]float64
	}
	v, err, _ := s.priceSingleflight.Do(key, func() (interface{}, error) {
		// Detached: coalesced waiters must not die with the first caller's cancel or deadline.
		budget := resolveBatchPriceBudget(s.budgetCfg)
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
		defer cancel()
		n := len(req.Symbols)

		var prevClose map[string]float64
		var done chan struct{}
		if s.prevClose != nil {
			done = make(chan struct{})
			go func() {
				defer close(done)
				pc, pErr := s.prevClose.GetPreviousDailyCloseBatch(fctx, req.Symbols, time.Now().Add(-recentBarsMinLookback))
				if pErr != nil {
					slog.WarnContext(ctx, "BatchGetLatestPrice: previous-close lookup failed", "symbols", n, "error", pErr)
					return
				}
				prevClose = pc
			}()
		}

		tradeSyms := make([]string, 0, n)
		for _, sym := range req.Symbols {
			if snap.servable(sym) {
				tradeSyms = append(tradeSyms, sym)
			}
		}

		var trades map[string]*source.Trade
		if len(tradeSyms) > 0 {
			src, sErr := s.registry.Get("")
			if sErr != nil {
				slog.WarnContext(ctx, "BatchGetLatestPrice: source lookup failed", "symbols", n, "error", sErr)
			} else {
				// Prefer multi-symbol trade fetch if the source supports it.
				if ms, ok := src.(source.MultiSymbolSource); ok {
					var mErr error
					trades, mErr = ms.GetLatestTradesMulti(fctx, tradeSyms)
					if mErr != nil {
						slog.WarnContext(ctx, "BatchGetLatestPrice: multi-symbol fetch failed; falling back to per-symbol", "symbols", n, "error", mErr)
					}
				}
				// Fall back to per-symbol if multi is nil or the source doesn't support it.
				if trades == nil {
					trades = make(map[string]*source.Trade, n)
					if fctx.Err() != nil {
						slog.WarnContext(ctx, "BatchGetLatestPrice: budget exhausted by multi-symbol fetch; per-symbol fallback skipped",
							"symbols", n, "budget_ms", budget.Milliseconds())
					} else if lt, ok := src.(source.LatestTradeSource); ok {
						failed, fetched, skipped := 0, 0, 0
						var firstErr error
						for i, sym := range tradeSyms {
							if fctx.Err() != nil {
								skipped = len(tradeSyms) - i
								break
							}
							price, ts, tErr := lt.GetLatestTrade(fctx, sym)
							if tErr != nil {
								failed++
								if firstErr == nil {
									firstErr = tErr
								}
								continue
							}
							fetched++
							trades[sym] = &source.Trade{Price: price, TradeTime: ts}
						}
						if failed+skipped > 0 {
							slog.WarnContext(ctx, "BatchGetLatestPrice: per-symbol fallback incomplete",
								"failed", failed, "fetched", fetched, "skipped", skipped, "total", n, "sample_error", firstErr)
						}
					}
				}
			}
		}
		if trades == nil {
			trades = map[string]*source.Trade{}
		}

		if done != nil {
			<-done
		}
		if prevClose == nil {
			prevClose = map[string]float64{}
		}
		return &batchResult{trades: trades, prevClose: prevClose}, nil
	})
	if err != nil {
		return nil, err
	}
	br := v.(*batchResult)

	// Build response — only include symbols that have at least a trade or a prev close.
	results := make([]*marketdatav1.LatestPrice, 0, len(req.Symbols))
	for _, sym := range req.Symbols {
		trade, hasTrade := br.trades[sym]
		prev, hasPrev := br.prevClose[sym]
		if !hasTrade && !hasPrev {
			continue
		}
		lp := &marketdatav1.LatestPrice{Symbol: sym, Source: "alpaca"}
		if hasTrade {
			lp.LastPrice = &trade.Price
			lp.LastTradeTime = timestamppb.New(trade.TradeTime)
		}
		if hasPrev {
			lp.PrevClose = &prev
		}
		results = append(results, lp)
	}
	return &marketdatav1.BatchGetLatestPriceResponse{Results: results}, nil
}

// resolvePositiveInt reads key live from cfg; nil cfg or a value <= 0 yields def.
func resolvePositiveInt(cfg intGetter, key string, def int64) int64 {
	if cfg == nil {
		return def
	}
	if v := cfg.GetInt(key, def); v > 0 {
		return v
	}
	return def
}

// resolveBatchPriceBudget returns the detached BatchGetLatestPrice fetch budget.
func resolveBatchPriceBudget(cfg intGetter) time.Duration {
	return time.Duration(resolvePositiveInt(cfg, "price.batch_timeout_ms", 2500)) * time.Millisecond
}

// resolveQuoteLookback is the recency window of the cached quote reads (feature 229).
func resolveQuoteLookback(cfg intGetter) time.Duration {
	return time.Duration(resolvePositiveInt(cfg, "quotes.latest_lookback_hours", 168)) * time.Hour
}

// resolveQuoteBatchBudget is the detached GetLatestQuotes cold-fetch budget (feature 229).
func resolveQuoteBatchBudget(cfg intGetter) time.Duration {
	return time.Duration(resolvePositiveInt(cfg, "quotes.batch_timeout_ms", 2500)) * time.Millisecond
}

// resolveQuoteMarkBudget is the per-caller budget of GetLatestQuotes' close lookup (feature 231).
func resolveQuoteMarkBudget(cfg intGetter) time.Duration {
	return time.Duration(resolvePositiveInt(cfg, "quotes.mark_timeout_ms", 500)) * time.Millisecond
}

// resolveMarkCloseMaxAge bounds how old a stored 1d close may be and still serve as a mark (feature 231).
func resolveMarkCloseMaxAge(cfg intGetter) time.Duration {
	return time.Duration(resolvePositiveInt(cfg, "quotes.mark_close_max_age_hours", 168)) * time.Hour
}

// resolveQuoteRetentionDays is the quote retention period in days (feature 229); never clamped here.
func resolveQuoteRetentionDays(cfg intGetter) int64 {
	return resolvePositiveInt(cfg, "retention.quotes_days", 90)
}

// Fixed retention invariants (feature 229, operator-approved): hourly runs match the 1h chunk width; the backstop
// bounds how long one run can hold a pooled connection.
const (
	quoteRetentionInterval = time.Hour
	quoteRetentionBackstop = 30 * time.Second
)

// StartQuoteRetention prunes marketdata.quotes chunks older than marketdata.retention.quotes_days, one bounded step
// per hourly tick. The first pass waits a full interval so a rolling deploy's old pod has drained.
func (s *MarketDataService) StartQuoteRetention(ctx context.Context) {
	ticker := time.NewTicker(quoteRetentionInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runQuoteRetentionStep(ctx, time.Now())
		}
	}
}

// runQuoteRetentionStep drops one bounded step of quote chunks older than now - quotes_days. A failure is a WARN only.
func (s *MarketDataService) runQuoteRetentionStep(ctx context.Context, now time.Time) {
	start := time.Now()
	days := resolveQuoteRetentionDays(s.budgetCfg)
	lookbackH := int64(resolveQuoteLookback(s.budgetCfg) / time.Hour)
	// Direct DB writes bypass the SetConfig bounds: never drop rows the windowed reads may still serve.
	if days*24 <= lookbackH {
		slog.WarnContext(ctx, "quote retention skipped: retention within lookback window",
			"retention_days", days, "lookback_hours", lookbackH)
		telemetry.LogTickOK(ctx, telemetry.LoopQuoteRetention, time.Since(start), "skipped")
		return
	}
	if s.retention == nil {
		telemetry.LogTickOK(ctx, telemetry.LoopQuoteRetention, time.Since(start), "disabled")
		return
	}
	dctx, cancel := context.WithTimeout(ctx, quoteRetentionBackstop)
	defer cancel()
	n, err := s.retention.DropQuoteChunksBefore(dctx, now.Add(-time.Duration(days)*24*time.Hour))
	if err != nil {
		slog.WarnContext(ctx, "quote retention failed", "retention_days", days, "error", err)
		return
	}
	if n > 0 {
		slog.InfoContext(ctx, "quote retention dropped chunks", "chunks", n, "retention_days", days)
	}
	telemetry.LogTickOK(ctx, telemetry.LoopQuoteRetention, time.Since(start), "")
}

// quoteSince is the oldest quote time the cached reads may serve.
func (s *MarketDataService) quoteSince() time.Time {
	return time.Now().Add(-resolveQuoteLookback(s.budgetCfg))
}

// cacheQuote upserts q unless it is older than since (or has no/zero time): such a row can never be served by the
// windowed reads and would only recreate chunks retention already dropped. The caller still returns q.
func (s *MarketDataService) cacheQuote(ctx context.Context, q *marketdatav1.Quote, since time.Time) error {
	if s.quoteStore == nil || q == nil || q.Time == nil || q.Time.AsTime().Before(since) {
		return nil
	}
	return s.quoteStore.InsertQuote(ctx, q)
}

// markWarm stamps a symbol in the warm set polled by StartWarmQuotePoller; it reports whether the symbol was newly inserted.
func (s *MarketDataService) markWarm(symbol string) bool {
	if symbol == "" {
		return false
	}
	s.warmMu.Lock()
	defer s.warmMu.Unlock()
	_, had := s.warmSymbols[symbol]
	s.warmSymbols[symbol] = time.Now()
	return !had
}

// warmSnapshot returns the warm-symbol set (marked by GetBars/GetLatestQuote) that the bar
// ingester consumes — the autonomous-freshness contract: querying a symbol keeps its bars fresh.
func (s *MarketDataService) warmSnapshot() []string {
	s.warmMu.Lock()
	defer s.warmMu.Unlock()
	symbols := make([]string, 0, len(s.warmSymbols))
	for sym := range s.warmSymbols {
		symbols = append(symbols, sym)
	}
	return symbols
}

// pruneAndSnapshotWarm drops symbols not marked within the live TTL (<= 0 keeps all) and returns the survivors and the dropped count.
func (s *MarketDataService) pruneAndSnapshotWarm(now time.Time) ([]string, int) {
	ttl := resolveWarmTTL(s.budgetCfg)
	s.warmMu.Lock()
	defer s.warmMu.Unlock()
	symbols := make([]string, 0, len(s.warmSymbols))
	pruned := 0
	for sym, at := range s.warmSymbols {
		if ttl > 0 && now.Sub(at) > ttl {
			delete(s.warmSymbols, sym)
			pruned++
			continue
		}
		symbols = append(symbols, sym)
	}
	return symbols, pruned
}

// StartWarmQuotePoller periodically refreshes every queried symbol's latest quote into the DB
// so reads serve from cache. Interval via marketdata.stream.warm_interval_ms (default 30s; 0 pauses).
func (s *MarketDataService) StartWarmQuotePoller(ctx context.Context) {
	const defaultIntervalMs = 30000
	interval := time.Duration(s.cfg.GetInt("stream.warm_interval_ms", defaultIntervalMs)) * time.Millisecond
	if interval <= 0 {
		interval = defaultIntervalMs * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tickStart := time.Now()
			ms := s.cfg.GetInt("stream.warm_interval_ms", defaultIntervalMs)
			if ms <= 0 {
				telemetry.LogTickOK(ctx, telemetry.LoopWarmQuote, time.Since(tickStart), "paused")
				continue // paused via config
			}
			if newInterval := time.Duration(ms) * time.Millisecond; newInterval != interval {
				interval = newInterval
				ticker.Reset(interval)
			}
			symbols, pruned := s.pruneAndSnapshotWarm(time.Now())
			if pruned > 0 {
				slog.InfoContext(ctx, "warm set pruned", "caller", "warm_poller", "pruned", pruned)
			}
			if len(symbols) == 0 {
				telemetry.LogTickOK(ctx, telemetry.LoopWarmQuote, time.Since(tickStart), "idle")
				continue
			}
			fetchCtx, cancel := context.WithTimeout(ctx, interval)
			s.warmQuotesOnce(ctx, fetchCtx, symbols)
			cancel()
		}
	}
}

// warmQuotesOnce runs one warm-poller cycle over symbols. Only the vendor fetches use fetchCtx (the cycle's
// interval deadline); cache writes and the tick record must stay on ctx, or a late fetch drops its own writes.
func (s *MarketDataService) warmQuotesOnce(ctx, fetchCtx context.Context, symbols []string) {
	start := time.Now()
	var insertFailed []string
	since := s.quoteSince()
	src, err := s.registry.Get("")
	if err != nil {
		return
	}
	// Prefer one multi-symbol request per cycle; fall back to per-symbol.
	if ms, ok := src.(source.MultiSymbolSource); ok {
		if quotes, err := ms.GetLatestQuotesMulti(fetchCtx, symbols); err == nil {
			for _, q := range quotes {
				if err := s.cacheQuote(ctx, q, since); err != nil {
					slog.DebugContext(ctx, "warm poller: cache insert failed", "symbol", q.Symbol, "error", err)
					insertFailed = append(insertFailed, q.Symbol)
				}
			}
			logWarmInsertFailures(ctx, insertFailed)
			telemetry.LogTickOK(ctx, telemetry.LoopWarmQuote, time.Since(start), "")
			return
		} else {
			slog.WarnContext(ctx, "warm poller: multi-quote fetch failed, falling back to per-symbol", "error", err)
		}
	}
	var fetched, failed int
	var firstErr error
	for _, sym := range symbols {
		err := fetchCtx.Err()
		var q *marketdatav1.Quote
		if err == nil {
			q, err = src.GetLatestQuote(fetchCtx, sym)
		}
		if err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		fetched++
		if err := s.cacheQuote(ctx, q, since); err != nil {
			slog.DebugContext(ctx, "warm poller: cache insert failed", "symbol", sym, "error", err)
			insertFailed = append(insertFailed, sym)
		}
	}
	logWarmInsertFailures(ctx, insertFailed)
	// Surface per-symbol fetch failures once per cycle (a high failed count with fetched==0
	// is the signature of a credential/feed problem) instead of dropping them silently.
	if failed > 0 {
		slog.WarnContext(ctx, "warm poller: per-symbol quote fetch failures",
			"failed", failed, "fetched", fetched, "total", len(symbols), "sample_error", firstErr)
	}
	if fetched > 0 {
		telemetry.LogTickOK(ctx, telemetry.LoopWarmQuote, time.Since(start), "")
	}
}

// warmInsertFailureSample caps the symbols named in one warm-poller cache-insert aggregate (design.md 1.13).
const warmInsertFailureSample = 5

func logWarmInsertFailures(ctx context.Context, symbols []string) {
	if len(symbols) == 0 {
		return
	}
	slog.WarnContext(ctx, "warm poller: cache insert failures",
		"count", len(symbols), "sample_symbols", symbols[:min(len(symbols), warmInsertFailureSample)])
}

// StartBarIngestPoller continuously ingests recent bars for every warm symbol into marketdata.ohlcv —
// an always-on feed. Interval via marketdata.stream.bar_ingest_interval_ms (default 5m; 0 pauses).
func (s *MarketDataService) StartBarIngestPoller(ctx context.Context) {
	const defaultIntervalMs = 300000
	interval := time.Duration(s.cfg.GetInt("stream.bar_ingest_interval_ms", defaultIntervalMs)) * time.Millisecond
	if interval <= 0 {
		interval = defaultIntervalMs * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ms := s.cfg.GetInt("stream.bar_ingest_interval_ms", defaultIntervalMs)
			if ms <= 0 {
				continue // paused via config
			}
			if newInterval := time.Duration(ms) * time.Millisecond; newInterval != interval {
				interval = newInterval
				ticker.Reset(interval)
			}
			fetchCtx, cancel := context.WithTimeout(ctx, interval)
			s.ingestRecentBars(ctx, fetchCtx)
			cancel()
		}
	}
}

// defaultBarIngestTimeframe defaults marketdata.stream.bar_ingest_timeframe to "1d" — the only
// requestable interval (feature 143). Stays a comma-separated LIST, parsed by resolveIngestTimeframes.
const defaultBarIngestTimeframe = "1d"

// resolveIngestTimeframes parses+canonicalizes the ingest-timeframe list. Fetched bars are
// PERSISTED, so an out-of-vocab entry is skipped with a WARN (MARKETDATA-1); pause via interval<=0.
func resolveIngestTimeframes(raw string) []string {
	if raw == "" {
		raw = defaultBarIngestTimeframe
	}
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		c, err := timeframe.Resolve(commonv1.Timeframe_TIMEFRAME_UNSPECIFIED, part)
		if err != nil {
			slog.Warn("bar ingest: unresolvable entry in bar_ingest_timeframe, skipping",
				"configured", part)
			continue
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		slog.Warn("bar ingest: no resolvable timeframe in bar_ingest_timeframe, using default",
			"configured", raw, "default", defaultBarIngestTimeframe)
		return resolveIngestTimeframes(defaultBarIngestTimeframe)
	}
	return out
}

// minIngestLookback floors a timeframe's lookback at 2× its interval: the configured
// bar_ingest_lookback_ms is sized for 15m and too short to ever re-cover a 1d bar.
func minIngestLookback(canonicalTf string) time.Duration {
	interval := timeframe.Interval(canonicalTf)
	if interval <= 0 {
		return 0
	}
	return 2 * interval
}

// ingestRecentBars upserts the recent bar window for every warm symbol × configured timeframe.
// Overlap is harmless (InsertBars upserts); each window is at least minIngestLookback(tf).
func (s *MarketDataService) ingestRecentBars(ctx, fetchCtx context.Context) {
	symbols, pruned := s.pruneAndSnapshotWarm(time.Now())
	if pruned > 0 {
		slog.InfoContext(ctx, "warm set pruned", "caller", "bar_ingester", "pruned", pruned)
	}
	if len(symbols) == 0 {
		return
	}
	src, err := s.registry.Get("")
	if err != nil {
		return
	}
	tfs := resolveIngestTimeframes(s.cfg.GetString("stream.bar_ingest_timeframe", defaultBarIngestTimeframe))
	lookbackMs := s.cfg.GetInt("stream.bar_ingest_lookback_ms", 900000)
	if lookbackMs <= 0 {
		lookbackMs = 900000
	}
	configuredLookback := time.Duration(lookbackMs) * time.Millisecond
	end := time.Now().UTC()
	for _, tf := range tfs {
		lookback := configuredLookback
		if floor := minIngestLookback(tf); floor > lookback {
			lookback = floor
		}
		s.ingestRecentBarsForTimeframe(ctx, fetchCtx, src, symbols, tf, end.Add(-lookback), end)
	}
}

// ingestRecentBarsForTimeframe is ingestRecentBars' per-timeframe body, split out so the
// caller can size each timeframe's window independently (see minIngestLookback). Only the vendor fetches use
// fetchCtx; a symbol not fetched before it expired is an error for the cycle, never "no bars" (291 @AC-5).
func (s *MarketDataService) ingestRecentBarsForTimeframe(ctx, fetchCtx context.Context, src source.DataSourceClient, symbols []string, tf string, start, end time.Time) {
	if ctx.Err() != nil {
		return
	}
	began := time.Now()
	d := resolveBarIngestBackoff(s.budgetCfg)
	plan := s.planBarRequest(symbols, tf, end, d)
	out := barOutcome{got: map[string]bool{}, errored: map[string]bool{}}
	// Prefer one multi-symbol request per cycle; fall back to per-symbol.
	fetched := len(plan.requested) == 0
	if !fetched && fetchCtx.Err() != nil {
		fetched = true
		for _, sym := range plan.requested {
			out.errored[sym] = true
		}
		slog.WarnContext(ctx, "bar ingest: cycle deadline passed, timeframe not fetched", "timeframe", tf, "symbols", len(plan.requested))
	}
	if ms, ok := src.(source.MultiSymbolSource); ok && !fetched {
		if barsBySym, err := ms.GetBarsMulti(fetchCtx, plan.requested, tf, start, end); err == nil {
			fetched = true
			for sym, bars := range barsBySym {
				if len(bars) == 0 {
					continue
				}
				out.got[sym] = true
				if err := s.barsStore.InsertBars(ctx, bars); err != nil {
					warnUnlessDone(ctx, "bar ingest: insert failed", "symbol", sym, "timeframe", tf, "error", err)
				}
			}
		} else {
			warnUnlessDone(ctx, "bar ingest: multi-bar fetch failed, falling back to per-symbol", "timeframe", tf, "error", err)
		}
	}
	if !fetched {
		for _, sym := range plan.requested {
			err := fetchCtx.Err()
			var bars []*marketdatav1.Bar
			if err == nil {
				bars, err = src.GetBars(fetchCtx, sym, tf, start, end)
			}
			if err != nil {
				out.errored[sym] = true
				warnUnlessDone(ctx, "bar ingest: live fetch failed", "symbol", sym, "timeframe", tf, "error", err)
				continue
			}
			if len(bars) == 0 {
				continue
			}
			out.got[sym] = true
			if err := s.barsStore.InsertBars(ctx, bars); err != nil {
				warnUnlessDone(ctx, "bar ingest: insert failed", "symbol", sym, "timeframe", tf, "error", err)
			}
		}
	}
	if ctx.Err() != nil {
		return
	}
	res := s.applyBarCycle(tf, symbols, plan, out, start, end, d)
	reportIngestCycle(ctx, tf, res, len(symbols), d, start, end, began)
}

// barIngestNoBarsSample caps the symbols named in one bar-ingest no-bars WARN.
const barIngestNoBarsSample = 10

// reportIngestCycle logs a per-cycle INFO heartbeat (keeps a quiet marketdata visible in short log
// windows), one WARN naming the non-held symbols without bars, and one line per hold transition.
func reportIngestCycle(ctx context.Context, tf string, res barCycleResult, symbolsTotal int, probeEvery time.Duration, start, end, began time.Time) {
	slog.InfoContext(ctx, "bar ingest: cycle complete",
		"timeframe", tf, "symbols", symbolsTotal, "no_bars", len(res.missing), "held", res.held,
		"elapsed_ms", time.Since(began).Milliseconds())
	if len(res.missing) > 0 {
		slog.WarnContext(ctx, "bar ingest: symbols returned no bars",
			"timeframe", tf, "missing", len(res.missing), "total", res.active, "sample", barSample(res.missing),
			"window_start", start, "window_end", end)
	}
	if len(res.newlyHeld) > 0 {
		slog.WarnContext(ctx, "bar ingest: holding symbols that returned no bars",
			"timeframe", tf, "newly_held", len(res.newlyHeld), "sample", barSample(res.newlyHeld),
			"probe_every_ms", probeEvery.Milliseconds())
	}
	if len(res.recovered) > 0 {
		slog.InfoContext(ctx, "bar ingest: held symbols returned bars",
			"timeframe", tf, "recovered", len(res.recovered), "sample", barSample(res.recovered))
	}
}

// ListAssets delegates to the default data source.
func (s *MarketDataService) ListAssets(ctx context.Context, req *marketdatav1.ListAssetsRequest) (*marketdatav1.ListAssetsResponse, error) {
	src, err := s.registry.Get("")
	if err != nil {
		return nil, err
	}
	assets, err := src.ListAssets(ctx, req.AssetClass)
	if err != nil {
		return nil, err
	}
	return &marketdatav1.ListAssetsResponse{Assets: assets}, nil
}

// BackfillBars fetches historical bars from Alpaca and persists them.
// Runs synchronously; callers should invoke in a goroutine for async use.
func (s *MarketDataService) BackfillBars(ctx context.Context, req *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
	var start, end time.Time
	if req.Range != nil {
		if req.Range.Start != nil {
			start = req.Range.Start.AsTime()
		}
		if req.Range.End != nil {
			end = req.Range.End.AsTime()
		}
	}
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		start = end.Add(-365 * 24 * time.Hour)
	}

	// Batch size and rate limit are applied inside the Alpaca client; pagination is transparent,
	// so no batching is needed here.

	// Resolve once (same raw-fallback shape as GetBars): an enum-only caller would otherwise reach
	// Alpaca with "" and persist rows GetBars could never find again.
	legacyTf := req.Timeframe //nolint:staticcheck // SA1019: string timeframe read during one-release deprecation window (053)
	canonicalTf := legacyTf
	if c, rErr := timeframe.Resolve(req.GetTimeframeEnum(), legacyTf); rErr == nil {
		canonicalTf = c
	}

	// Reject anything but "1d" (mirrors GetBars). Before emitEvent, so a rejected request emits no
	// started/failed ledger pair.
	if canonicalTf != "1d" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("timeframe %q not supported; only \"1d\" is servable", canonicalTf))
	}

	quiet := hasInternalCallerAuthority(ctx, rpcBackfillBarsLedgerQuiet)
	if !quiet {
		s.emitEvent(ctx, "marketdata.backfill.started", "marketdata:backfill", map[string]interface{}{
			"symbols":   req.Symbols,
			"timeframe": canonicalTf,
		})
	}

	var totalWritten int64
	var failedSymbols []string
	var results []*commonv1.BackfillSymbolResult
	var written []*marketdatav1.Bar

	src, err := s.registry.Get("")
	if err != nil {
		return nil, fmt.Errorf("resolve source: %w", err)
	}

	for _, sym := range req.Symbols {
		bars, err := src.GetBars(ctx, sym, canonicalTf, start, end)
		if err != nil {
			result, failed := s.backfillErrorResult(sym, err, true)
			results = append(results, result)
			if failed {
				slog.ErrorContext(ctx, "backfill failed", "symbol", sym, "error", err)
				failedSymbols = append(failedSymbols, sym)
				telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillBars, telemetry.BackfillFailed)
			} else {
				slog.InfoContext(ctx, backfillSkippedMsg, "symbol", sym, "error", err)
				telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillBars, telemetry.BackfillSkipped)
			}
			continue
		}
		if len(bars) == 0 {
			results = append(results, backfillEmptyResult(sym))
			telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillBars, telemetry.BackfillEmpty)
			continue
		}
		if err := s.barInserter.InsertBars(ctx, bars); err != nil {
			slog.ErrorContext(ctx, "insert bars failed", "symbol", sym, "error", err)
			result, _ := s.backfillErrorResult(sym, err, false)
			results = append(results, result)
			failedSymbols = append(failedSymbols, sym)
			telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillBars, telemetry.BackfillFailed)
			continue
		}
		telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillBars, telemetry.BackfillWritten)
		totalWritten += int64(len(bars))
		if req.GetReturnBars() {
			written = append(written, bars...)
		}
		slog.InfoContext(ctx, "backfill progress", "symbol", sym, "bars", len(bars))
	}

	switch {
	case quiet:
	case len(failedSymbols) > 0:
		s.emitEvent(ctx, "marketdata.backfill.failed", "marketdata:backfill", map[string]interface{}{
			"failed_symbols": failedSymbols,
		})
	default:
		s.emitEvent(ctx, "marketdata.backfill.completed", "marketdata:backfill", map[string]interface{}{
			"bars_written": totalWritten,
		})
	}

	return &marketdatav1.BackfillBarsResponse{
		BarsWritten:   totalWritten,
		FailedSymbols: failedSymbols,
		ExpectedBars:  estimateExpectedBars(req.Symbols, canonicalTf, start, end),
		SymbolResults: results,
		Bars:          written,
	}, nil
}

const backfillSkippedMsg = "backfill: flagged-delisted symbol skipped"

// sourceError marks an error returned by the data source itself, as opposed to our own database.
type sourceError struct{ error }

func (e sourceError) Unwrap() error { return e.error }

// backfillErrorResult classifies a per-symbol backfill error: only a source error on a
// flagged-delisted symbol is SKIPPED; everything else is FAILED and counts as failed.
func (s *MarketDataService) backfillErrorResult(sym string, err error, fromSource bool) (*commonv1.BackfillSymbolResult, bool) {
	result := &commonv1.BackfillSymbolResult{Symbol: sym, Reason: err.Error()}
	if fromSource && s.isFlaggedDelisted(sym) {
		result.Outcome = commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_SKIPPED
		return result, false
	}
	result.Outcome = commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_FAILED
	return result, true
}

func backfillEmptyResult(sym string) *commonv1.BackfillSymbolResult {
	return &commonv1.BackfillSymbolResult{Symbol: sym, Outcome: commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_EMPTY}
}

// estimateExpectedBars approximates total bars across symbols/range (weekdays × per-day factor ×
// symbols) as a progress denominator for xstockstrat-ingest. No US-holiday calendar (FR-6).
func estimateExpectedBars(symbols []string, timeframe string, start, end time.Time) int64 {
	if len(symbols) == 0 || !end.After(start) {
		return 0
	}

	// Count weekdays in [start, end] (inclusive of both endpoint dates).
	var tradingDays int64
	for d := start.Truncate(24 * time.Hour); !d.After(end); d = d.Add(24 * time.Hour) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			tradingDays++
		}
	}

	var perDay int64
	switch timeframe {
	case "1d", "1Day":
		perDay = 1
	case "1h", "1Hour":
		perDay = 7 // ~6.5 RTH hours, rounded up
	case "15m", "15Min":
		perDay = 26 // ~6.5 RTH hours × 4 fifteen-min bars
	default:
		perDay = 1
	}

	return tradingDays * perDay * int64(len(symbols))
}

// SubscribeBars registers a subscriber channel for live bars and returns its ID.
// The caller must call UnsubscribeBars(id) when done.
func (s *MarketDataService) SubscribeBars(id string) chan *marketdatav1.Bar {
	ch := make(chan *marketdatav1.Bar, 64)
	s.mu.Lock()
	s.barSubs[id] = ch
	s.mu.Unlock()
	return ch
}

// UnsubscribeBars removes and closes a bar subscriber channel.
func (s *MarketDataService) UnsubscribeBars(id string) {
	s.mu.Lock()
	if ch, ok := s.barSubs[id]; ok {
		delete(s.barSubs, id)
		close(ch)
	}
	s.mu.Unlock()
}

// SubscribeQuotes registers a subscriber channel for live quotes.
func (s *MarketDataService) SubscribeQuotes(id string) chan *marketdatav1.Quote {
	ch := make(chan *marketdatav1.Quote, 64)
	s.mu.Lock()
	s.quoteSubs[id] = ch
	s.mu.Unlock()
	return ch
}

// UnsubscribeQuotes removes a quote subscriber.
func (s *MarketDataService) UnsubscribeQuotes(id string) {
	s.mu.Lock()
	if ch, ok := s.quoteSubs[id]; ok {
		delete(s.quoteSubs, id)
		close(ch)
	}
	s.mu.Unlock()
}

// StartBarStream begins the bar feed for given symbols/timeframe
// and fans out to all registered subscribers.
func (s *MarketDataService) StartBarStream(ctx context.Context, symbols []string, timeframe string) {
	src, err := s.registry.Get("")
	if err != nil {
		slog.ErrorContext(ctx, "source registry error", "error", err)
		return
	}
	feed, err := src.StreamBars(ctx, symbols, timeframe)
	if err != nil {
		slog.ErrorContext(ctx, "stream bars failed", "error", err)
		s.emitAlert(ctx, "marketdata feed stream error: "+err.Error())
		return
	}
	s.emitEvent(ctx, "marketdata.feed.connected", "marketdata:feed", map[string]interface{}{
		"symbols": symbols, "timeframe": timeframe,
	})
	go func() {
		// Streamed bars are Alpaca's 1-minute bars — forwarded to live subscribers only, never
		// persisted here; continuous ingestion is owned by StartBarIngestPoller.
		for bar := range feed {
			s.mu.RLock()
			for _, ch := range s.barSubs {
				select {
				case ch <- bar:
				default:
				}
			}
			s.mu.RUnlock()
		}
		s.emitEvent(ctx, "marketdata.feed.disconnected", "marketdata:feed", map[string]interface{}{
			"symbols": symbols,
		})
	}()
}

// StartQuoteStream begins the quote feed and fans out to subscribers.
func (s *MarketDataService) StartQuoteStream(ctx context.Context, symbols []string) {
	src, err := s.registry.Get("")
	if err != nil {
		slog.ErrorContext(ctx, "source registry error", "error", err)
		return
	}
	feed, err := src.StreamQuotes(ctx, symbols)
	if err != nil {
		slog.ErrorContext(ctx, "stream quotes failed", "error", err)
		return
	}
	go func() {
		for q := range feed {
			_ = s.cacheQuote(ctx, q, s.quoteSince())
			s.mu.RLock()
			for _, ch := range s.quoteSubs {
				select {
				case ch <- q:
				default:
				}
			}
			s.mu.RUnlock()
		}
	}()
}

func (s *MarketDataService) emitEvent(ctx context.Context, eventType, streamKey string, payload map[string]interface{}) {
	fields := make(map[string]*structpb.Value, len(payload))
	for k, v := range payload {
		val, _ := structpb.NewValue(v)
		fields[k] = val
	}
	_, err := s.ledger.AppendEvent(ctx, &ledgerv1.AppendEventRequest{
		EventType:     eventType,
		SourceService: "marketdata",
		StreamKey:     streamKey,
		OccurredAt:    timestamppb.Now(),
		Payload:       &structpb.Struct{Fields: fields},
	})
	if err != nil {
		slog.WarnContext(ctx, "ledger append failed", "event_type", eventType, "error", err)
	}
}

func (s *MarketDataService) emitAlert(ctx context.Context, msg string) {
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_ERROR,
		Category:      "system",
		Title:         "marketdata feed error",
		Body:          msg,
		SourceService: "marketdata",
	})
	if err != nil {
		slog.WarnContext(ctx, "notify emit failed", "error", err)
	}
}

// ── Fundamentals (feature 059; switchable provider 129) ─────
// Read-through cache → quota guard → fetch → 80% WARNING; the active provider is the single
// fundamentals chokepoint, gated by marketdata.<fundProvider>.enabled.

// GetFundamentals returns cached-or-fetched fundamentals for one symbol. The serving source is the
// live-read marketdata.fundamentals.snapshot_source axis (feature 211): "edgar" derives the snapshot
// from the latest as-reported filing + a live price; "vendor" is the unchanged FMP/Finnhub path.
func (s *MarketDataService) GetFundamentals(ctx context.Context, symbol string) (*marketdatav1.Fundamentals, error) {
	if symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("symbol required"))
	}
	if s.snapshotSource() == snapshotSourceEdgar {
		return s.getEdgarSnapshot(ctx, symbol)
	}
	provider := s.fundProvider()
	if err := s.fundamentalsEnabled(provider); err != nil {
		return nil, err
	}
	f, err := s.resolveFundamentals(ctx, provider, symbol)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// GetFundamentalsMulti returns fundamentals for several symbols, batching the
// needs-fetch set through one provider quote call where the provider supports it (FR-5).
func (s *MarketDataService) GetFundamentalsMulti(ctx context.Context, symbols []string) ([]*marketdatav1.Fundamentals, error) {
	// EDGAR-canonical dispatch: the same resolve/finish builder as GetFundamentals (C-10(b) parity), with one
	// GetLatestQuotes prefetch for the symbols that still need a price. A global gate aborts like the single RPC.
	if s.snapshotSource() == snapshotSourceEdgar {
		type edgarSlot struct {
			sym    string
			done   *marketdatav1.Fundamentals
			period *source.HistoricalFundamentalsPeriod
		}
		slots := make([]edgarSlot, 0, len(symbols))
		var pending []string
		for _, sym := range symbols {
			if sym == "" {
				continue
			}
			f, period, err := s.edgarResolve(ctx, sym)
			if connect.CodeOf(err) == connect.CodeNotFound {
				continue // absence is omitted; kill switch / quota / outage still abort the batch (FR-7)
			}
			if err != nil {
				return nil, err
			}
			if period != nil {
				pending = append(pending, sym)
			}
			slots = append(slots, edgarSlot{sym: sym, done: f, period: period})
		}
		marks := map[string]float64{}
		if len(pending) > 0 {
			if quotes, err := s.GetLatestQuotes(ctx, pending); err == nil {
				for _, q := range quotes {
					if q.MarkPrice != nil && *q.MarkPrice > 0 {
						marks[q.Symbol] = *q.MarkPrice
					}
				}
			}
		}
		out := make([]*marketdatav1.Fundamentals, 0, len(slots))
		for _, sl := range slots {
			f := sl.done
			if sl.period != nil {
				var live *float64
				if m, ok := marks[sl.sym]; ok {
					v := m
					live = &v
				}
				f = s.edgarFinish(ctx, sl.period, live)
			}
			if f != nil {
				out = append(out, f)
			}
		}
		return out, nil
	}
	provider := s.fundProvider()
	if err := s.fundamentalsEnabled(provider); err != nil {
		return nil, err
	}
	ttl := time.Duration(s.fundCfg.GetInt(provider+".cache_ttl_hours", 24)) * time.Hour

	out := make([]*marketdatav1.Fundamentals, 0, len(symbols))
	var needFetch []string
	cached := map[string]*marketdatav1.Fundamentals{}

	for _, sym := range symbols {
		if sym == "" {
			continue
		}
		f, fetchedAt, found, err := s.fundRepo.GetFundamentals(ctx, sym)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		// An edgar-axis row is never a fresh vendor hit; at quota it may still be served stale below.
		if found && time.Since(fetchedAt) <= ttl && cacheAxis(f.Source) == snapshotSourceVendor {
			cached[strings.ToUpper(sym)] = s.toProtoFundamentals(f, false, provider)
			continue
		}
		needFetch = append(needFetch, sym)
	}

	if len(needFetch) > 0 {
		count, cap, windowSeconds, err := s.fundamentalsQuota(ctx, provider)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		if count >= cap {
			// Quota exhausted: serve stale rows where we have them, skip the rest.
			for _, sym := range needFetch {
				if f, _, found, _ := s.fundRepo.GetFundamentals(ctx, sym); found {
					cached[strings.ToUpper(sym)] = s.toProtoFundamentals(f, true, provider)
				}
			}
		} else {
			fetched, err := s.fundamentals.GetFundamentalsMulti(ctx, needFetch)
			if errors.Is(err, fmp.ErrFMPDailyCapExceeded) {
				for _, sym := range needFetch {
					if f, _, found, _ := s.fundRepo.GetFundamentals(ctx, sym); found {
						cached[strings.ToUpper(sym)] = s.toProtoFundamentals(f, true, provider)
					}
				}
			} else if err != nil {
				return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("%s fetch: %w", provider, err))
			}
			wctx := context.WithoutCancel(ctx)
			for _, f := range fetched {
				if upErr := s.fundRepo.UpsertFundamentals(wctx, f); upErr != nil {
					slog.WarnContext(wctx, "GetFundamentalsMulti: cache upsert failed", "symbol", f.Symbol, "error", upErr)
				}
				s.seedFromProfile(wctx, f.Symbol, f.Sector)
				cached[strings.ToUpper(f.Symbol)] = s.toProtoFundamentals(f, false, provider)
			}
			s.maybeAlertQuota(wctx, provider, s.quotaCountAfterFetch(wctx, provider, count+len(fetched)), cap, windowSeconds)
		}
	}

	// Preserve requested order; drop symbols neither cached nor fetched.
	for _, sym := range symbols {
		if f, ok := cached[strings.ToUpper(sym)]; ok {
			out = append(out, f)
		}
	}
	return out, nil
}

// resolveFundamentals implements the single-symbol read-through: cache hit within TTL,
// else quota-guarded provider fetch, else stale/ResourceExhausted.
func (s *MarketDataService) resolveFundamentals(ctx context.Context, provider, symbol string) (*marketdatav1.Fundamentals, error) {
	ttl := time.Duration(s.fundCfg.GetInt(provider+".cache_ttl_hours", 24)) * time.Hour
	cached, fetchedAt, found, err := s.fundRepo.GetFundamentals(ctx, symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if found && time.Since(fetchedAt) <= ttl && cacheAxis(cached.Source) == snapshotSourceVendor {
		return s.toProtoFundamentals(cached, false, provider), nil
	}

	count, cap, windowSeconds, err := s.fundamentalsQuota(ctx, provider)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if count >= cap {
		if found {
			return s.toProtoFundamentals(cached, true, provider), nil // stale under quota exhaustion (FR-4)
		}
		return nil, connect.NewError(connect.CodeResourceExhausted, fmt.Errorf("%s request cap %d reached", provider, cap))
	}

	fresh, err := s.fundamentals.GetFundamentals(ctx, symbol)
	if errors.Is(err, fmp.ErrFMPDailyCapExceeded) {
		if found {
			return s.toProtoFundamentals(cached, true, provider), nil
		}
		return nil, connect.NewError(connect.CodeResourceExhausted, err)
	}
	if errors.Is(err, source.ErrNoFundamentals) {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("%s fetch: %w", provider, err))
	}
	wctx := context.WithoutCancel(ctx)
	if upErr := s.fundRepo.UpsertFundamentals(wctx, fresh); upErr != nil {
		slog.WarnContext(wctx, "GetFundamentals: cache upsert failed", "symbol", symbol, "error", upErr)
	}
	s.seedFromProfile(wctx, fresh.Symbol, fresh.Sector)
	s.maybeAlertQuota(wctx, provider, s.quotaCountAfterFetch(wctx, provider, count+1), cap, windowSeconds)
	return s.toProtoFundamentals(fresh, false, provider), nil
}

// fundamentalsEnabled returns FailedPrecondition (no external call) when the active provider is
// disabled. The "s.fundamentals == nil" half is defensive-only — always non-nil via boot (feature 082).
func (s *MarketDataService) fundamentalsEnabled(provider string) error {
	if !s.fundCfg.GetBool(provider+".enabled", false) || s.fundamentals == nil {
		return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("%s fundamentals source disabled", provider))
	}
	return nil
}

// snapshot_source axis values (feature 211). "edgar" is the default (feature 368); only an exact
// "vendor" selects the FMP/Finnhub path, and the vendor stays the fallback for a non-filer.
const (
	snapshotSourceEdgar  = "edgar"
	snapshotSourceVendor = "vendor"
)

// snapshotSource resolves the live-read marketdata.fundamentals.snapshot_source axis; any value but
// "edgar"/"vendor" logs a WARN (F-07) and fails safe to "edgar" rather than failing the RPC.
func (s *MarketDataService) snapshotSource() string {
	v := s.fundCfg.GetString("fundamentals.snapshot_source", snapshotSourceEdgar)
	switch v {
	case snapshotSourceEdgar:
		return snapshotSourceEdgar
	case snapshotSourceVendor:
		return snapshotSourceVendor
	default:
		slog.Warn("unrecognized marketdata.fundamentals.snapshot_source — falling back to edgar", "value", v)
		return snapshotSourceEdgar
	}
}

// cacheAxis maps a stored fundamentals row's Source to its serving axis so a snapshot_source cutover
// self-heals a stale cache row in one read (source-aware invalidation, NOT string inequality):
// edgar / edgar+fmp ⇒ "edgar"; every vendor value ⇒ "vendor" (feature 211, design point 5).
func cacheAxis(src string) string {
	switch src {
	case "edgar", "edgar+fmp":
		return snapshotSourceEdgar
	default:
		return snapshotSourceVendor
	}
}

// hasCoreMetrics reports whether an as-reported period carries at least one balance-sheet/valuation
// metric — the producibility test for an EDGAR snapshot. A period with none (a CIK match that yielded
// no usable facts) routes to the vendor fallback (@AC-7).
func hasCoreMetrics(p *source.HistoricalFundamentalsPeriod) bool {
	return p.MarketCap != nil || p.PERatio != nil || p.PBRatio != nil ||
		p.EPS != nil || p.ROE != nil || p.DebtToEquity != nil
}

// errNoEdgarSnapshot marks a symbol with no producible EDGAR period while vendor fallback is off (NotFound).
var errNoEdgarSnapshot = errors.New("no edgar snapshot and vendor fallback disabled")

// getEdgarSnapshot serves the EDGAR-canonical latest-filing snapshot for one symbol: the newest
// as-of period (one indexed read) with the same financial-debt D/E + currency-consistent P/B
// convention as the historical lane (@AC-6), overlaid with a live price. Write-through cached under
// marketdata.edgar.cache_ttl_hours; a symbol with no producible EDGAR period falls back to the
// enabled vendor (@AC-7). The kill switch is marketdata.edgar.enabled (explicit true default — the
// feature-100 GetBool zero-value trap: a missing key must not read as "disabled").
func (s *MarketDataService) getEdgarSnapshot(ctx context.Context, symbol string) (*marketdatav1.Fundamentals, error) {
	f, period, err := s.edgarResolve(ctx, symbol)
	if err != nil || period == nil {
		return f, err
	}
	return s.edgarFinish(ctx, period, s.livePrice(ctx, symbol)), nil
}

// edgarResolve is getEdgarSnapshot up to the price-join: a finished snapshot (cache hit or vendor fallback), or the
// producible period still needing a price (nil Fundamentals), or the gate/lookup error.
func (s *MarketDataService) edgarResolve(ctx context.Context, symbol string) (*marketdatav1.Fundamentals, *source.HistoricalFundamentalsPeriod, error) {
	if !s.fundCfg.GetBool("edgar.enabled", true) {
		slog.WarnContext(ctx, "edgar fundamentals source disabled (marketdata.edgar.enabled=false) — refusing snapshot", "symbol", symbol)
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("edgar fundamentals source disabled"))
	}
	// Source-aware cache hit: serve a fresh cached row only when it was itself edgar-derived, so a
	// post-cutover vendor row is re-derived (self-heals) rather than served under the edgar axis.
	ttl := time.Duration(s.fundCfg.GetInt("edgar.cache_ttl_hours", 24)) * time.Hour
	if cached, fetchedAt, found, err := s.fundRepo.GetFundamentals(ctx, symbol); err == nil &&
		found && time.Since(fetchedAt) <= ttl && cacheAxis(cached.Source) == snapshotSourceEdgar {
		return s.toProtoFundamentals(cached, false, s.fundProvider()), nil, nil
	}
	latest, err := s.histRepo.LatestHistoricalFundamental(ctx, symbol, time.Now())
	if err != nil {
		return nil, nil, connect.NewError(connect.CodeInternal, err)
	}
	if latest == nil || !hasCoreMetrics(latest) {
		// Non-SEC-filer / backfill-gap fallback (@AC-7): WARN before delegating so a missing backfill is
		// never silently masked as a non-filer, then route to the vendor only while it is enabled.
		reason := "no_core_metrics"
		if latest == nil {
			reason = "zero_history"
		}
		slog.WarnContext(ctx, "edgar snapshot not producible — falling back to vendor", "symbol", symbol, "reason", reason)
		provider := s.fundProvider()
		if err := s.fundamentalsEnabled(provider); err != nil {
			return nil, nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("%s: %w", symbol, errNoEdgarSnapshot))
		}
		f, err := s.resolveFundamentals(ctx, provider, symbol)
		return f, nil, err
	}
	return nil, latest, nil
}

// edgarFinish price-joins a producible period. It caches only a live-priced snapshot: a transient mark miss serves
// the filed-date close uncached, never pinning it for edgar.cache_ttl_hours (fails.md: memoize only successes).
func (s *MarketDataService) edgarFinish(ctx context.Context, period *source.HistoricalFundamentalsPeriod, live *float64) *marketdatav1.Fundamentals {
	snap := edgarSnapshotFromPeriod(period, live)
	if live != nil {
		if upErr := s.fundRepo.UpsertFundamentals(ctx, snap); upErr != nil {
			slog.WarnContext(ctx, "edgar snapshot cache upsert failed", "symbol", period.Symbol, "error", upErr)
		}
	}
	return s.toProtoFundamentals(snap, false, s.fundProvider())
}

// livePrice returns the symbol's valuation mark via GetLatestQuotes (two-sided mid, else stored close), or nil when
// there is none — the caller then falls back to the filed-date close; a one-sided quote is never averaged.
func (s *MarketDataService) livePrice(ctx context.Context, symbol string) *float64 {
	quotes, err := s.GetLatestQuotes(ctx, []string{symbol})
	if err != nil || len(quotes) == 0 || quotes[0].MarkPrice == nil || *quotes[0].MarkPrice <= 0 {
		return nil
	}
	v := *quotes[0].MarkPrice
	return &v
}

// edgarSnapshotFromPeriod projects the latest as-reported period into a snapshot Fundamentals: the
// balance-sheet ratios (D/E, P/B) and currency are the stored period's — computed with the feature-211
// financial-debt + currency-consistent conventions, so PIT and snapshot agree for the same filing
// (@AC-6/@AC-9) — while Price is the live quote when available (else the filed-date close). Source is
// set to "edgar" explicitly so the repo's empty-source →"fmp" default never fires.
func edgarSnapshotFromPeriod(p *source.HistoricalFundamentalsPeriod, live *float64) *source.Fundamentals {
	price := p.Price
	if live != nil {
		price = live
	}
	return &source.Fundamentals{
		Symbol:        p.Symbol,
		MarketCap:     p.MarketCap,
		PERatio:       p.PERatio,
		PBRatio:       p.PBRatio,
		DividendYield: p.DividendYield,
		EPS:           p.EPS,
		Beta:          p.Beta,
		ROE:           p.ROE,
		DebtToEquity:  p.DebtToEquity,
		Price:         price,
		YearHigh:      p.YearHigh,
		YearLow:       p.YearLow,
		ExtraMetrics:  p.ExtraMetrics,
		AsOf:          p.FiledDate,
		Currency:      p.Currency,
		Source:        snapshotSourceEdgar,
	}
}

// fundamentalsQuota returns the active provider's current count, cap, and window (seconds) for the
// 80%-WARNING/at-cap logic: FMP uses a fixed daily cap, Finnhub a rolling window (feature 129).
func (s *MarketDataService) fundamentalsQuota(ctx context.Context, provider string) (count, cap int, windowSeconds int64, err error) {
	switch provider {
	case "finnhub":
		windowSeconds = s.fundCfg.GetInt("finnhub.rate_window_seconds", 60)
		cap = int(s.fundCfg.GetInt("finnhub.symbols_per_minute", 20))
		since := time.Now().Add(-time.Duration(windowSeconds) * time.Second)
		count, err = s.fundRepo.CountFundamentalsFetchedSince(ctx, finnhub.SourceName, since)
	default: // "fmp" and any unrecognized value fall back to the existing, well-tested daily-cap shape
		windowSeconds = 86400
		if s.fmpBudget != nil {
			count, cap = s.fmpBudget.BudgetSnapshot()
			return count, cap, windowSeconds, nil
		}
		cap = int(s.fundCfg.GetInt("fmp.daily_request_cap", 250))
		count, err = s.fundRepo.CountFundamentalsFetchedToday(ctx, fmp.SourceName)
	}
	return count, cap, windowSeconds, err
}

// quotaCountAfterFetch re-reads the FMP budget post-fetch (one fetch can spend several calls), so the
// 80% WARNING sees real usage; other providers keep the pre-fetch count + fetched estimate.
func (s *MarketDataService) quotaCountAfterFetch(_ context.Context, provider string, estimate int) int {
	if provider != "finnhub" && s.fmpBudget != nil {
		used, _ := s.fmpBudget.BudgetSnapshot()
		return used
	}
	return estimate
}

// atQuotaAlertThreshold is the single home of the 80%-of-cap threshold; cap <= 0 is a zero budget (FMP disabled), never "at threshold" — no 80% alert.
func atQuotaAlertThreshold(count, cap int) bool { return cap > 0 && count >= (cap*8)/10 }

// maybeAlertQuota emits one WARNING per active window once the count crosses 80% of cap. The dedup
// bucket is a window-floor, so a short window (Finnhub) re-fires per window instead of once per UTC day.
func (s *MarketDataService) maybeAlertQuota(ctx context.Context, provider string, count, cap int, windowSeconds int64) {
	if !atQuotaAlertThreshold(count, cap) {
		return
	}
	bucket := fmt.Sprintf("%d", time.Now().Unix()/windowSeconds)
	s.quotaAlertMu.Lock()
	if s.quotaAlertBucket == bucket {
		s.quotaAlertMu.Unlock()
		return
	}
	s.quotaAlertBucket = bucket
	s.quotaAlertMu.Unlock()
	s.emitWarning(ctx, provider, fmt.Sprintf("%s request usage at %d/%d (>=80%% of cap) in the last %ds",
		strings.ToUpper(provider), count, cap, windowSeconds))
}

// emitWarning emits an ALERT_SEVERITY_WARNING notify alert. Distinct from emitAlert,
// which hardcodes ALERT_SEVERITY_ERROR — FR-7 needs a WARNING.
func (s *MarketDataService) emitWarning(ctx context.Context, provider, msg string) {
	title := fmt.Sprintf("marketdata %s quota warning", strings.ToUpper(provider))
	if err := s.emitNotice(ctx, title, "system", msg); err != nil {
		slog.WarnContext(ctx, "notify emit (warning) failed", "error", err)
	}
}

// fundamentalMetricPtr pairs a nullable metric with its wire name (matching marketdata.proto's
// field names verbatim, which match analysis' screener metric_name set).
type fundamentalMetricPtr struct {
	name string
	val  *float64
}

// derefOrZero reads a nullable metric as 0.0 when nil. Presence is signaled by missing_metrics
// (set separately), so callers must not infer "present" from a non-zero reading alone.
func derefOrZero(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// toProtoFundamentals maps source.Fundamentals to the wire message. A method (not a free
// function) so its empty-Source fallback names the active provider (feature 129), not "fmp".
func (s *MarketDataService) toProtoFundamentals(f *source.Fundamentals, stale bool, provider string) *marketdatav1.Fundamentals {
	if f == nil {
		return nil
	}
	src := f.Source
	if src == "" {
		src = provider
	}
	metrics := []fundamentalMetricPtr{
		{"market_cap", f.MarketCap},
		{"pe_ratio", f.PERatio},
		{"pb_ratio", f.PBRatio},
		{"dividend_yield", f.DividendYield},
		{"eps", f.EPS},
		{"beta", f.Beta},
		{"roe", f.ROE},
		{"debt_to_equity", f.DebtToEquity},
		{"price", f.Price},
		{"year_high", f.YearHigh},
		{"year_low", f.YearLow},
	}
	var missing []string
	for _, m := range metrics {
		if m.val == nil {
			missing = append(missing, m.name)
		}
	}
	pb := &marketdatav1.Fundamentals{
		Symbol:         f.Symbol,
		MarketCap:      derefOrZero(f.MarketCap),
		PeRatio:        derefOrZero(f.PERatio),
		PbRatio:        derefOrZero(f.PBRatio),
		DividendYield:  derefOrZero(f.DividendYield),
		Eps:            derefOrZero(f.EPS),
		Beta:           derefOrZero(f.Beta),
		Roe:            derefOrZero(f.ROE),
		DebtToEquity:   derefOrZero(f.DebtToEquity),
		Price:          derefOrZero(f.Price),
		YearHigh:       derefOrZero(f.YearHigh),
		YearLow:        derefOrZero(f.YearLow),
		ExtraMetrics:   f.ExtraMetrics,
		Currency:       f.Currency,
		Source:         src,
		Stale:          stale,
		MissingMetrics: missing,
	}
	if !f.AsOf.IsZero() {
		pb.AsOf = timestamppb.New(f.AsOf)
	}
	return pb
}

// --- Historical point-in-time fundamentals (feature 198) ---

// GetHistoricalFundamentals serves point-in-time periods (filed_date < as_of, T+1) for a symbol.
// The read is always served from stored rows (no gate) — a stored filing is already public data.
func (s *MarketDataService) GetHistoricalFundamentals(ctx context.Context, req *marketdatav1.GetHistoricalFundamentalsRequest) (*marketdatav1.GetHistoricalFundamentalsResponse, error) {
	if req.GetSymbol() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("symbol is required"))
	}
	var asOf, rangeStart, rangeEnd time.Time
	if req.GetAsOfDate() != nil {
		asOf = req.GetAsOfDate().AsTime()
	}
	if req.GetRangeStart() != nil {
		rangeStart = req.GetRangeStart().AsTime()
	}
	if req.GetRangeEnd() != nil {
		rangeEnd = req.GetRangeEnd().AsTime()
	}
	// Default page size 50 (design.md); the repo pushes filed_date < as_of into SQL BEFORE the LIMIT
	// so filterAsOf below never truncates a full page down to a short one.
	pageSize := 50
	pageToken := ""
	if req.Page != nil {
		if req.Page.PageSize > 0 {
			pageSize = int(req.Page.PageSize)
		}
		pageToken = req.Page.PageToken
	}
	periods, nextToken, err := s.histRepo.QueryHistoricalFundamentals(ctx, req.GetSymbol(), asOf, rangeStart, rangeEnd, req.GetPeriodTypes(), pageSize, pageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	// Authoritative T+1 no-look-ahead guard (T-1): a filing is visible only STRICTLY after its
	// filed_date. The repo SQL also pushes this down, but the service is the enforcement point so a
	// stub/misconfigured read can never leak a not-yet-public filing into a backtest.
	periods = filterAsOf(periods, asOf)
	out := make([]*marketdatav1.HistoricalFundamentalsPeriod, 0, len(periods))
	for i := range periods {
		out = append(out, toProtoHistoricalPeriod(&periods[i]))
	}
	return &marketdatav1.GetHistoricalFundamentalsResponse{
		Periods:    out,
		Pagination: &commonv1.PageResponse{NextPageToken: nextToken},
	}, nil
}

// BackfillFundamentals is the worker driven by ingest.TriggerBackfill(data_kind=FUNDAMENTALS): per
// symbol it fetches as-reported EDGAR periods, computes the PIT price-join, optionally enriches
// ratios (cap-guarded), and persists. Fail-closed per symbol (one symbol's error never aborts the run).
func (s *MarketDataService) BackfillFundamentals(ctx context.Context, req *marketdatav1.BackfillFundamentalsRequest) (*marketdatav1.BackfillFundamentalsResponse, error) {
	if !s.fundCfg.GetBool("fundamentals.history.enabled", false) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("marketdata.fundamentals.history.enabled is false"))
	}
	if s.histFundamentals == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("no historical fundamentals source configured"))
	}
	var from, to time.Time
	if req.GetRange() != nil {
		if req.GetRange().GetStart() != nil {
			from = req.GetRange().GetStart().AsTime()
		}
		if req.GetRange().GetEnd() != nil {
			to = req.GetRange().GetEnd().AsTime()
		}
	}
	if from.IsZero() {
		years := int(s.fundCfg.GetInt("fundamentals.history.backfill.max_lookback_years", 10))
		from = time.Now().UTC().AddDate(-years, 0, 0)
	}
	periodTypes := req.GetPeriodTypes()
	if len(periodTypes) == 0 {
		if pt := s.fundCfg.GetString("fundamentals.history.backfill.period_types", "both"); pt != "" && pt != "both" {
			periodTypes = strings.Split(pt, ",")
		}
	}
	enrichEnabled := s.fundCfg.GetBool("fundamentals.history.ratio_enrichment.enabled", false)

	overwrite := req.GetOverwrite()
	var written int64
	var failed []string
	var results []*commonv1.BackfillSymbolResult
	for _, sym := range req.GetSymbols() {
		n, err := s.backfillOneSymbol(ctx, sym, from, to, periodTypes, enrichEnabled, overwrite)
		if err != nil {
			var srcErr sourceError
			result, isFailed := s.backfillErrorResult(sym, err, errors.As(err, &srcErr))
			results = append(results, result)
			if isFailed {
				slog.WarnContext(ctx, "fundamentals backfill: symbol failed (skipped)", "symbol", sym, "error", err)
				failed = append(failed, sym)
				telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillFundamentals, telemetry.BackfillFailed)
			} else {
				slog.InfoContext(ctx, backfillSkippedMsg, "symbol", sym, "error", err)
				telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillFundamentals, telemetry.BackfillSkipped)
			}
			continue
		}
		if n > 0 {
			telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillFundamentals, telemetry.BackfillWritten)
		} else {
			results = append(results, backfillEmptyResult(sym))
			telemetry.RecordBackfillSymbol(ctx, telemetry.BackfillFundamentals, telemetry.BackfillEmpty)
		}
		written += n
	}
	return &marketdatav1.BackfillFundamentalsResponse{PeriodsWritten: written, FailedSymbols: failed, SymbolResults: results}, nil
}

// backfillOneSymbol derives one symbol's full period set, reconciles it with the stored rows and
// persists the difference. overwrite=true forces re-derivation of the 5 price-join columns on existing
// rows (feature 216 C-16 CHANGE, user-signed-off); overwrite=false fills only nil columns.
func (s *MarketDataService) backfillOneSymbol(ctx context.Context, symbol string, from, to time.Time, periodTypes []string, enrichEnabled, overwrite bool) (int64, error) {
	// The full history is fetched whatever the request asks for: the plan can only tell a stored row
	// from a replaced or a vanished one against every derived period.
	periods, err := s.histFundamentals.FetchHistorical(ctx, symbol, time.Time{}, time.Time{}, nil)
	if err != nil {
		return 0, sourceError{err}
	}
	// Sort chronologically so the TTM-EPS rolling sum sees prior quarters first.
	sort.Slice(periods, func(i, j int) bool { return periods[i].PeriodEnd.Before(periods[j].PeriodEnd) })
	stored, err := s.histRepo.ListHistoricalRows(ctx, symbol)
	if err != nil {
		return 0, err
	}
	plan, err := reconcile.Build(stored, periods, reconcile.Request{PeriodTypes: periodTypes, From: from, To: to})
	if err != nil {
		return 0, err
	}
	// Fetch this symbol's cash dividends once (feature 211, FR-4). A nil/disabled source or an
	// unavailable/unentitled feed leaves dividend_yield missing (never a fabricated 0) and is logged
	// for audit — the per-period yield below runs only when this fetch succeeded.
	dividendsFetched := false
	var divFetchStart time.Time
	if s.dividendSrc != nil && s.fundCfg.GetBool("dividends.enabled", false) {
		lookbackYears := int(s.fundCfg.GetInt("dividends.backfill_lookback_years", 2))
		if lookbackYears <= 0 {
			lookbackYears = 2
		}
		divFetchStart = time.Now().AddDate(-lookbackYears, 0, 0)
		divs, derr := s.dividendSrc.GetCashDividends(ctx, symbol, divFetchStart, time.Now())
		if derr != nil {
			slog.WarnContext(ctx, "dividend feed unavailable — dividend_yield left missing (audit)", "symbol", symbol, "error", derr)
		} else if uerr := s.histRepo.UpsertDividends(ctx, divs); uerr != nil {
			slog.WarnContext(ctx, "dividend upsert failed — dividend_yield left missing (audit)", "symbol", symbol, "error", uerr)
		} else {
			dividendsFetched = true
			if len(divs) == 0 {
				slog.InfoContext(ctx, "dividend feed returned no payments (non-payer or none in range)", "symbol", symbol)
			}
		}
	}
	type periodID struct{ label, periodType string }
	ttmEPS := make(map[periodID]*float64, len(periods))
	var quarterlyEPS []float64 // trailing quarterly EPS for the TTM rollup
	for i := range periods {
		ttmEPS[periodID{periods[i].FiscalPeriod, periods[i].PeriodType}] = s.accumulateTTM(&periods[i], &quarterlyEPS)
	}

	var written int64
	rederived := 0
	replaced := false
	defer func() {
		if rederived > 0 {
			slog.InfoContext(ctx, "fundamentals backfill: re-derived stale stored periods", "symbol", symbol, "periods", rederived)
		}
		if rederived == 0 && !replaced {
			return
		}
		if err := s.histRepo.DeleteEdgarSnapshot(ctx, symbol); err != nil {
			slog.WarnContext(ctx, "fundamentals backfill: edgar snapshot invalidation failed (served until TTL)", "symbol", symbol, "error", err)
		}
	}()

	// Every insert is priced before the replace transaction opens.
	inserts := make([]source.HistoricalFundamentalsPeriod, len(plan.Inserts))
	for i := range plan.Inserts {
		p := plan.Inserts[i]
		p.Price = s.closeAtFiling(ctx, &p)
		s.deriveDividendYield(ctx, symbol, &p, dividendsFetched, divFetchStart)
		// Price and yield depend only on the symbol and the filing date, so a stored row filed the
		// same day may supply them; every ratio is recomputed from this row's own statement.
		if carry := storedAtFiling(stored, &p); carry != nil {
			merged := mergePrice(carry, &p, overwrite)
			p.Price, p.DividendYield = merged.price, merged.dividendYield
		}
		if p.Price != nil {
			applyPriceRatios(&p, *p.Price, ttmEPS[periodID{p.FiscalPeriod, p.PeriodType}], p.Currency)
		}
		if enrichEnabled && s.ratioEnricher != nil && s.enrichmentUnderCap() {
			if err := s.ratioEnricher.Enrich(ctx, &p); err != nil {
				slog.WarnContext(ctx, "fundamentals ratio enrichment failed (edgar row kept)", "symbol", symbol, "period", p.FiscalPeriod, "error", err)
			} else {
				p.Source = "edgar+fmp"
			}
		}
		inserts[i] = p
	}
	if len(plan.Deletes) > 0 || len(inserts) > 0 {
		// A failed replace leaves the symbol unwritten: no in-place update follows it.
		if err := s.histRepo.ReplaceHistoricalFundamentals(ctx, symbol, plan.Deletes, inserts); err != nil {
			return 0, err
		}
		replaced = true
		written += int64(len(inserts))
		for _, u := range plan.Unreplaced {
			slog.InfoContext(ctx, "fundamentals backfill: stored period deleted without replacement", "symbol", symbol,
				"fiscal_period", u.Row.FiscalPeriod, "period_type", u.Row.PeriodType, "period_end", u.Row.PeriodEnd.Format(time.DateOnly),
				"filed_date", u.Row.FiledDate.Format(time.DateOnly), "category", u.Category)
		}
	}

	for i := range plan.Identical {
		state, p := &plan.Identical[i].Stored, &plan.Identical[i].Fresh
		// Recovery path keyed on the STORED filed_date (feature 216 §4d): CloseAt and the T12M
		// dividend window stay anchored to the original filing — the structural guard against look-ahead.
		p.FiledDate = state.FiledDate

		// Derivation drift (feature 223): a row written by an older period builder is upgraded in
		// place (statement-derived columns only), independent of the price-join gate below.
		if state.DerivationVersion < p.DerivationVersion {
			changed, rerr := s.histRepo.RederiveHistoricalFundamentals(ctx, *p)
			if rerr != nil {
				return written, rerr
			}
			if changed {
				rederived++
				written++
			}
		}

		// Gate: default processes only needsFill rows; overwrite=true processes every existing row.
		needsFill := state.Price == nil || state.MarketCap == nil || state.PERatio == nil || state.PBRatio == nil || state.DividendYield == nil
		if !overwrite && !needsFill {
			continue
		}

		s.derivePriceMetrics(ctx, p, ttmEPS[periodID{p.FiscalPeriod, p.PeriodType}], state.Currency)
		s.deriveDividendYield(ctx, symbol, p, dividendsFetched, divFetchStart)

		// Unified per-column merge (monotonic: nil→value or value→value′, NEVER value→nil).
		merged := mergePrice(state, p, overwrite)

		// Write-only-if-changed — idempotent stable re-run (@AC-4).
		if priceMergedChanged(state, merged) {
			if err := s.histRepo.UpdateHistoricalPriceJoin(ctx, symbol, p.FiscalPeriod, p.PeriodType,
				merged.price, merged.marketCap, merged.peRatio, merged.pbRatio, merged.dividendYield); err != nil {
				return written, err
			}
			written++
		}
	}
	return written, nil
}

// storedAtFiling returns the stored row of p's period type filed on p's filing date, the earliest
// period_end first; nil when there is none.
func storedAtFiling(stored []source.HistoricalPriceState, p *source.HistoricalFundamentalsPeriod) *source.HistoricalPriceState {
	var found *source.HistoricalPriceState
	filed := p.FiledDate.Format(time.DateOnly)
	for i := range stored {
		row := &stored[i]
		if row.PeriodType != p.PeriodType || row.FiledDate.Format(time.DateOnly) != filed {
			continue
		}
		if found == nil || row.PeriodEnd.Before(found.PeriodEnd) {
			found = row
		}
	}
	return found
}

// mergedPriceState holds the result of one per-column merge pass.
type mergedPriceState struct {
	price, marketCap, peRatio, pbRatio, dividendYield *float64
}

// coalesceF64 returns left when non-nil, else right.
func coalesceF64(left, right *float64) *float64 {
	if left != nil {
		return left
	}
	return right
}

// mergePrice applies the unified per-column merge over all 5 price-join columns.
// default: existing ?? derived (fill nil columns only).
// overwrite: derived ?? existing (take a non-nil fresh value; never value→nil).
func mergePrice(state *source.HistoricalPriceState, p *source.HistoricalFundamentalsPeriod, overwrite bool) mergedPriceState {
	if overwrite {
		return mergedPriceState{
			price:         coalesceF64(p.Price, state.Price),
			marketCap:     coalesceF64(p.MarketCap, state.MarketCap),
			peRatio:       coalesceF64(p.PERatio, state.PERatio),
			pbRatio:       coalesceF64(p.PBRatio, state.PBRatio),
			dividendYield: coalesceF64(p.DividendYield, state.DividendYield),
		}
	}
	return mergedPriceState{
		price:         coalesceF64(state.Price, p.Price),
		marketCap:     coalesceF64(state.MarketCap, p.MarketCap),
		peRatio:       coalesceF64(state.PERatio, p.PERatio),
		pbRatio:       coalesceF64(state.PBRatio, p.PBRatio),
		dividendYield: coalesceF64(state.DividendYield, p.DividendYield),
	}
}

// priceMergedChanged reports whether any merged column differs from the stored value.
func priceMergedChanged(state *source.HistoricalPriceState, m mergedPriceState) bool {
	f64changed := func(stored, merged *float64) bool {
		if stored == nil && merged == nil {
			return false
		}
		if stored == nil || merged == nil {
			return true
		}
		return *stored != *merged
	}
	return f64changed(state.Price, m.price) ||
		f64changed(state.MarketCap, m.marketCap) ||
		f64changed(state.PERatio, m.peRatio) ||
		f64changed(state.PBRatio, m.pbRatio) ||
		f64changed(state.DividendYield, m.dividendYield)
}

// deriveDividendYield computes the PIT T12M dividend yield for p and sets p.DividendYield.
// Coverage guard: when the T12M window predates divFetchStart, leaves yield nil (never fabricated 0).
// The SumDividendsInWindow middle bool is "has any row" (no date filter) — not a coverage signal;
// it is discarded; the explicit windowStart.Before(divFetchStart) check governs coverage.
func (s *MarketDataService) deriveDividendYield(ctx context.Context, symbol string, p *source.HistoricalFundamentalsPeriod, dividendsFetched bool, divFetchStart time.Time) {
	if !dividendsFetched || p.Price == nil || *p.Price <= 0 {
		return
	}
	windowStart := p.FiledDate.AddDate(-1, 0, 0)
	if windowStart.Before(divFetchStart) {
		// T12M window predates the fetch range — yield left nil (fail-closed, @AC-5 guard).
		return
	}
	sum, _, serr := s.histRepo.SumDividendsInWindow(ctx, symbol, p.FiledDate, windowStart)
	if serr != nil {
		slog.WarnContext(ctx, "dividend window sum failed — yield left missing (audit)", "symbol", symbol, "period", p.FiscalPeriod, "error", serr)
		return
	}
	y := sum / *p.Price
	p.DividendYield = &y
}

// accumulateTTM updates the rolling quarterly EPS window and returns the current TTM EPS when 4
// quarters are available; returns nil otherwise. Always called (both new-row and existing-row
// paths) so the rolling window stays aligned across the full chronological pass (feature 216).
func (s *MarketDataService) accumulateTTM(p *source.HistoricalFundamentalsPeriod, quarterlyEPS *[]float64) *float64 {
	switch p.PeriodType {
	case "annual":
		return p.EPS
	case "quarterly":
		if p.EPS != nil {
			*quarterlyEPS = append(*quarterlyEPS, *p.EPS)
			if len(*quarterlyEPS) > 4 {
				*quarterlyEPS = (*quarterlyEPS)[len(*quarterlyEPS)-4:]
			}
			if len(*quarterlyEPS) == 4 {
				sum := 0.0
				for _, e := range *quarterlyEPS {
					sum += e
				}
				return &sum
			}
		}
	}
	return nil
}

// derivePriceMetrics sets p.Price, p.MarketCap, p.PERatio, and p.PBRatio from the adjusted close
// at p.FiledDate. No OHLCV bar within recentBarsMinLookback before filed_date leaves all four
// metrics nil (fail-closed, never 0).
func (s *MarketDataService) derivePriceMetrics(ctx context.Context, p *source.HistoricalFundamentalsPeriod, ttmEPS *float64, storedCurrency string) {
	if close := s.closeAtFiling(ctx, p); close != nil {
		applyPriceRatios(p, *close, ttmEPS, storedCurrency)
	}
}

// closeAtFiling returns the adjusted close at p.FiledDate; nil when no OHLCV bar lies within
// recentBarsMinLookback before it or the lookup fails.
func (s *MarketDataService) closeAtFiling(ctx context.Context, p *source.HistoricalFundamentalsPeriod) *float64 {
	close, err := s.histRepo.CloseAt(ctx, p.Symbol, p.FiledDate, p.FiledDate.Add(-recentBarsMinLookback))
	if err != nil {
		slog.WarnContext(ctx, "fundamentals price-join: close lookup failed", "symbol", p.Symbol, "period", p.FiscalPeriod, "error", err)
		return nil
	}
	return close
}

// applyPriceRatios sets p.Price, p.MarketCap, p.PERatio and p.PBRatio from price and p's own
// statement. storedCurrency gates the native P/E and P/B so a currency mismatch between the stored
// row and the re-fetched period never produces a cross-currency ratio.
func applyPriceRatios(p *source.HistoricalFundamentalsPeriod, price float64, ttmEPS *float64, storedCurrency string) {
	p.Price = &price
	if p.SharesOutstanding != nil {
		mc := price * (*p.SharesOutstanding)
		p.MarketCap = &mc
	}
	// P/E currency rule: close is USD; native EPS is USD only for storedCurrency=="USD".
	// Use storedCurrency (the row's as-reported currency) not p.Currency (the re-fetch's value)
	// so a currency mismatch between stored and re-fetched rows never fabricates a cross-currency ratio.
	if ttmEPS != nil && *ttmEPS > 0 && storedCurrency == "USD" {
		pe := price / *ttmEPS
		p.PERatio = &pe
	}
	// P/B currency-consistent: USD market_cap / USD equity (feature 211, FR-3/@AC-4).
	if p.MarketCap != nil {
		if eqUSD, ok := p.ExtraMetrics["stockholders_equity_usd"]; ok && eqUSD > 0 {
			pb := *p.MarketCap / eqUSD
			p.PBRatio = &pb
		} else if storedCurrency == "USD" {
			if eq, ok := p.ExtraMetrics["stockholders_equity"]; ok && eq > 0 {
				pb := *p.MarketCap / eq
				p.PBRatio = &pb
			}
		}
	}
}

// priceJoin is the thin wrapper used by the existing forward path (new-row insert). It accumulates
// the TTM EPS window and derives price metrics in one call, preserving TestPriceJoin_* test coverage.
func (s *MarketDataService) priceJoin(ctx context.Context, p *source.HistoricalFundamentalsPeriod, quarterlyEPS *[]float64) {
	ttmEPS := s.accumulateTTM(p, quarterlyEPS)
	s.derivePriceMetrics(ctx, p, ttmEPS, p.Currency)
}

// enrichmentUnderCap gates the FMP ratio-enrichment pass on the shared FMP day budget (feature 217) —
// independent of the active snapshot provider. The enricher's own FMP calls reserve their slots.
func (s *MarketDataService) enrichmentUnderCap() bool {
	if s.fmpBudget == nil {
		return false
	}
	used, dailyCap := s.fmpBudget.BudgetSnapshot()
	return used < dailyCap
}

func toProtoHistoricalPeriod(p *source.HistoricalFundamentalsPeriod) *marketdatav1.HistoricalFundamentalsPeriod {
	var missing []string
	add := func(name string, v *float64) float64 {
		if v == nil {
			missing = append(missing, name)
			return 0
		}
		return *v
	}
	pb := &marketdatav1.HistoricalFundamentalsPeriod{
		Symbol:        p.Symbol,
		FiscalPeriod:  p.FiscalPeriod,
		PeriodType:    p.PeriodType,
		MarketCap:     add("market_cap", p.MarketCap),
		PeRatio:       add("pe_ratio", p.PERatio),
		PbRatio:       add("pb_ratio", p.PBRatio),
		DividendYield: add("dividend_yield", p.DividendYield),
		Eps:           add("eps", p.EPS),
		Beta:          add("beta", p.Beta),
		Roe:           add("roe", p.ROE),
		DebtToEquity:  add("debt_to_equity", p.DebtToEquity),
		Price:         add("price", p.Price),
		YearHigh:      add("year_high", p.YearHigh),
		YearLow:       add("year_low", p.YearLow),
		ExtraMetrics:  p.ExtraMetrics,
		Currency:      p.Currency,
		Source:        p.Source,
	}
	if !p.PeriodEnd.IsZero() {
		pb.PeriodEnd = timestamppb.New(p.PeriodEnd)
	}
	if !p.FiledDate.IsZero() {
		pb.FiledDate = timestamppb.New(p.FiledDate)
	}
	if p.AcceptedDate != nil {
		pb.AcceptedDate = timestamppb.New(*p.AcceptedDate)
	}
	pb.MissingMetrics = missing
	return pb
}

// filterAsOf keeps only periods whose filed_date is STRICTLY before asOf (T+1 availability). A zero
// asOf means "no as-of constraint" (return all). This is the pure, unit-tested no-look-ahead guard.
func filterAsOf(periods []source.HistoricalFundamentalsPeriod, asOf time.Time) []source.HistoricalFundamentalsPeriod {
	if asOf.IsZero() {
		return periods
	}
	out := make([]source.HistoricalFundamentalsPeriod, 0, len(periods))
	for _, p := range periods {
		if p.FiledDate.Before(asOf) {
			out = append(out, p)
		}
	}
	return out
}
