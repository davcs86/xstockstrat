package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	"github.com/xstockstrat/contracts/pnl"
	"github.com/xstockstrat/portfolio/internal/config"
	"github.com/xstockstrat/portfolio/internal/middleware"
	"github.com/xstockstrat/portfolio/internal/mtls"
	"github.com/xstockstrat/portfolio/internal/repository"
	"github.com/xstockstrat/portfolio/internal/telemetry"
)

// PortfolioService implements business logic for the portfolio service.
type PortfolioService struct {
	repo       *repository.PortfolioRepo
	cfg        *config.Watcher
	envCfg     *config.Config
	ledger     ledgerv1.LedgerServiceClient
	marketdata marketdatav1.MarketDataServiceClient
	notify     notifyv1.NotifyServiceClient

	// Watchlists — held behind interfaces so cap/ownership rules can be unit-tested with stubs.
	watchlists WatchlistStore
	wlCfg      intConfig
	// delisted is marketdata's flagged set as of the last successful delisting tick.
	delisted delistedCache
	// quoteCfg holds the live portfolio.marketdata.quote_timeout_ms read; nil (test literals) means the 4000ms default.
	quoteCfg intConfig

	mu   sync.RWMutex
	subs map[string]snapshotSubscriber

	// positionsMu serializes the ledger consumers' read-compute-write of portfolio.positions rows;
	// correct only while those consumers run single-instance (instance_count: 1).
	positionsMu sync.Mutex

	// sideCache memoises order id → side resolved from order.created/submitted; zero value is usable.
	sideCacheMu sync.Mutex
	sideCache   map[string]string

	// stops holds resting-stop prices learned from ledger order events, in-memory and rebuilt on boot
	// (HydrateStops) — deliberately no portfolio→trading edge, which would create a trading↔portfolio cycle.
	stops *stopStore

	// now is the offline valuation clock; nil means time.Now.
	now func() time.Time
	// sleep is the stream-retry wait; nil means time.Sleep.
	sleep func(time.Duration)

	// fillFloor is set by ConsumeOrderFills before its stream opens; the zero value folds every fill.
	fillFloor time.Time
}

// stopNearThresholdPct — a position whose stop sits within this fraction of current price is
// flagged POSITION_RISK_FLAG_STOP_NEAR.
const stopNearThresholdPct = 0.03

// stopKey identifies a resting stop by (user, symbol, trading mode).
type stopKey struct {
	user   string
	symbol string
	mode   commonv1.TradingMode
}

// stopStore is a concurrency-safe in-memory map of learned resting-stop prices.
type stopStore struct {
	mu    sync.RWMutex
	stops map[stopKey]float64
}

func newStopStore() *stopStore {
	return &stopStore{stops: make(map[stopKey]float64)}
}

func (st *stopStore) set(k stopKey, price float64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if price > 0 {
		st.stops[k] = price
	} else {
		delete(st.stops, k)
	}
}

func (st *stopStore) get(k stopKey) (float64, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	p, ok := st.stops[k]
	return p, ok
}

// clientKeepAlive pings idle inter-service connections so a silently-dropped link (e.g. an idle
// ledger connection the server GOAWAYs) is detected and re-established before the next call.
var clientKeepAlive = grpc.WithKeepaliveParams(keepalive.ClientParameters{
	Time:                30 * time.Second,
	Timeout:             10 * time.Second,
	PermitWithoutStream: true,
})

func NewPortfolioService(cfg *config.Config, cfgWatcher *config.Watcher) (*PortfolioService, error) {
	repo, err := repository.NewPortfolioRepo(cfg.DBConnStr)
	if err != nil {
		return nil, fmt.Errorf("portfolio repo: %w", err)
	}

	ledgerCreds, err := mtls.ClientConfig("xstockstrat-ledger")
	if err != nil {
		return nil, fmt.Errorf("mtls ledger: %w", err)
	}
	ledgerConn, err := grpc.NewClient(cfg.LedgerEndpoint, grpc.WithTransportCredentials(ledgerCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial ledger: %w", err)
	}
	mdCreds, err := mtls.ClientConfig("xstockstrat-marketdata")
	if err != nil {
		return nil, fmt.Errorf("mtls marketdata: %w", err)
	}
	mdConn, err := grpc.NewClient(cfg.MarketDataEndpoint, grpc.WithTransportCredentials(mdCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial marketdata: %w", err)
	}
	notifyCreds, err := mtls.ClientConfig("xstockstrat-notify")
	if err != nil {
		return nil, fmt.Errorf("mtls notify: %w", err)
	}
	notifyConn, err := grpc.NewClient(cfg.NotifyEndpoint, grpc.WithTransportCredentials(notifyCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial notify: %w", err)
	}

	svc := &PortfolioService{
		repo:       repo,
		cfg:        cfgWatcher,
		envCfg:     cfg,
		ledger:     ledgerv1.NewLedgerServiceClient(ledgerConn),
		marketdata: marketdatav1.NewMarketDataServiceClient(mdConn),
		notify:     notifyv1.NewNotifyServiceClient(notifyConn),
		// Watchlists reuse the single portfolio pgxpool (no second pool — budget stays 2).
		watchlists: repository.NewWatchlistRepo(repo.Pool()),
		wlCfg:      cfgWatcher,
		subs:       make(map[string]snapshotSubscriber),
		stops:      newStopStore(),
	}
	// Assigned only when non-nil: a nil pointer in an interface field defeats the nil-seam default.
	if cfgWatcher != nil {
		svc.quoteCfg = cfgWatcher
	}
	return svc, nil
}

// ConsumeOrderFills subscribes to ledger StreamEvents filtered on "order.filled"
// and updates positions accordingly.
func (s *PortfolioService) ConsumeOrderFills(ctx context.Context) {
	if !s.loadFillFloor(ctx) {
		return
	}
	s.consumeEventStream(ctx, "order fill", "order.filled", s.observed("order fill", "ok", s.processOrderFill))
}

// loadFillFloor retries until the floor loads; false means ctx ended first and no fill may be consumed.
func (s *PortfolioService) loadFillFloor(ctx context.Context) bool {
	for ctx.Err() == nil {
		floor, stampedNow, err := s.repo.EnsureFillFloor(ctx)
		if err == nil {
			s.fillFloor = floor
			slog.InfoContext(ctx, "order fill floor loaded", "floor", floor, "stamped_now", stampedNow)
			return true
		}
		slog.ErrorContext(ctx, "order fill floor load failed, retrying", "error", err)
		s.sleepFor(streamRetryDelay)
	}
	return false
}

// errFillAcked marks a fill consumed without folding; observed counts it "acked" and advances the cursor.
var errFillAcked = errors.New("fill acked")

// eventHandler returns a non-nil error only for a retryable failure: the stream then reconnects
// from the failed event instead of advancing past it.
type eventHandler func(context.Context, *ledgerv1.LedgerEvent) error

// ackAlways adapts a best-effort handler that never withholds the cursor.
func ackAlways(h func(context.Context, *ledgerv1.LedgerEvent)) eventHandler {
	return func(ctx context.Context, ev *ledgerv1.LedgerEvent) error {
		h(ctx, ev)
		return nil
	}
}

// consumerLoops is the closed consumer-name set; the consumer label and the tick loop name are equal.
var consumerLoops = map[string]telemetry.Loop{
	"order fill":             telemetry.LoopOrderFill,
	"position sync":          telemetry.LoopPositionSync,
	"account deregistration": telemetry.LoopDeregistration,
	"bracket update":         telemetry.LoopBracket,
	"balance sync":           telemetry.LoopBalance,
}

func consumerLabel(name string) string {
	if l, ok := consumerLoops[name]; ok {
		return string(l)
	}
	return "other"
}

// consumerSignal is one consumer's outcome counter and throttled tick record; single goroutine only.
type consumerSignal struct {
	label    string
	loop     telemetry.Loop
	throttle telemetry.TickThrottle
}

func newConsumerSignal(name string) *consumerSignal {
	return &consumerSignal{label: consumerLabel(name), loop: consumerLoops[name]}
}

func (c *consumerSignal) count(ctx context.Context, outcome string) {
	telemetry.RecordConsumerEvent(ctx, c.label, outcome)
}

func (c *consumerSignal) handled(ctx context.Context, outcome string, start, now time.Time) {
	c.count(ctx, outcome)
	if c.loop != "" && c.throttle.Allow(now) {
		telemetry.LogTickOK(ctx, c.loop, now.Sub(start), "")
	}
}

// observed records okOutcome, "acked", "parked" or "error" around h. The fill sentinels
// (errFillAcked, ErrFillUnattributable) return nil so the stream advances past them.
func (s *PortfolioService) observed(name, okOutcome string, h eventHandler) eventHandler {
	sig := newConsumerSignal(name)
	return func(ctx context.Context, ev *ledgerv1.LedgerEvent) error {
		start := s.clock()
		err := h(ctx, ev)
		switch {
		case err == nil:
			sig.handled(ctx, okOutcome, start, s.clock())
		case errors.Is(err, errFillAcked):
			sig.handled(ctx, "acked", start, s.clock())
		case errors.Is(err, ErrFillUnattributable):
			slog.ErrorContext(ctx, "event parked", "event_id", ev.EventId, "sequence", ev.Sequence, "stream_key", ev.StreamKey,
				"consumer", name, "attempts", 1, "error", err)
			sig.count(ctx, "parked")
		default:
			sig.count(ctx, "error")
			return err
		}
		return nil
	}
}

const (
	streamRetryDelay  = 2 * time.Second
	streamLogEvery    = 10
	streamQuietWindow = 10 * time.Minute
)

func (s *PortfolioService) sleepFor(d time.Duration) {
	if s.sleep != nil {
		s.sleep(d)
		return
	}
	time.Sleep(d)
}

// consumeEventStream dispatches a filtered ledger StreamEvents to handle, reconnecting on disconnect
// and resuming from lastSeq+1 so a recycled stream neither double-counts nor drops events.
func (s *PortfolioService) consumeEventStream(ctx context.Context, name, eventType string, handle eventHandler) {
	var lastSeq int64
	var failures, graceful int
	var lastClose time.Time
	onHealthy := func() {
		if failures >= 2 || graceful >= 2 {
			slog.InfoContext(ctx, name+" stream resumed", "consecutive_failures", failures, "consecutive_graceful", graceful)
		}
		failures, graceful = 0, 0
	}
	for {
		next, err := s.streamEventsFrom(ctx, eventType, lastSeq, handle, onHealthy)
		lastSeq = next
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			now := s.clock()
			if !lastClose.IsZero() && now.Sub(lastClose) > streamQuietWindow {
				failures, graceful = 0, 0
			}
			lastClose = now
			if isGracefulStreamClose(err) {
				graceful++
				lvl := slog.LevelDebug
				if graceful == 1 || graceful%streamLogEvery == 0 {
					lvl = slog.LevelInfo
				}
				slog.Log(ctx, lvl, name+" stream disconnected, reconnecting", "resume_from_sequence", lastSeq+1, "consecutive_graceful", graceful)
			} else {
				failures++
				lvl := slog.LevelDebug
				if failures == 1 || failures%streamLogEvery == 0 {
					lvl = slog.LevelError
				}
				slog.Log(ctx, lvl, name+" stream error, retrying", "error", err, "consecutive_failures", failures)
			}
			s.sleepFor(streamRetryDelay)
		}
	}
}

// streamEventsFrom opens one StreamEvents call and returns the highest sequence processed.
// lastSeq == 0 replays full history; lastSeq > 0 resumes from lastSeq+1. onHealthy (may be nil) runs
// once, on the first handled event or on EOF.
func (s *PortfolioService) streamEventsFrom(ctx context.Context, eventType string, lastSeq int64, handle eventHandler, onHealthy func()) (int64, error) {
	healthy := false
	markHealthy := func() {
		if !healthy && onHealthy != nil {
			healthy = true
			onHealthy()
		}
	}
	fromSeq := int64(0)
	if lastSeq > 0 {
		fromSeq = lastSeq + 1
	}
	stream, err := s.ledger.StreamEvents(ctx, &ledgerv1.StreamEventsRequest{
		EventType:    eventType,
		FromSequence: fromSeq,
	})
	if err != nil {
		return lastSeq, fmt.Errorf("StreamEvents: %w", err)
	}
	for {
		event, err := stream.Recv()
		if err == io.EOF {
			markHealthy()
			return lastSeq, nil
		}
		if err != nil {
			return lastSeq, fmt.Errorf("recv: %w", err)
		}
		if err := handle(ctx, event); err != nil {
			return lastSeq, fmt.Errorf("handle event seq %d: %w", event.Sequence, err)
		}
		markHealthy()
		if event.Sequence > lastSeq {
			lastSeq = event.Sequence
		}
	}
}

// isGracefulStreamClose reports whether a stream error is a benign disconnect (GOAWAY / transport
// recycle as codes.Unavailable) rather than a real failure worth alerting on.
func isGracefulStreamClose(err error) bool {
	if st, ok := status.FromError(err); ok {
		return st.Code() == codes.Unavailable
	}
	return false
}

// orderFillPayload is the expected shape of the order.filled / order.partially_filled event payload.
type orderFillPayload struct {
	UserID    string  `json:"user_id"`
	Symbol    string  `json:"symbol"`
	Qty       float64 `json:"qty"`        // set by order.filled (total); zero for order.partially_filled
	FilledQty float64 `json:"filled_qty"` // set by order.partially_filled (cumulative); zero for order.filled
	FillPrice float64 `json:"fill_price"`
	Mode      string  `json:"trading_mode"` // "TRADING_MODE_PAPER" | "TRADING_MODE_LIVE"
	AccountId string  `json:"account_id"`
	OrderID   string  `json:"order_id"`
	Side      string  `json:"side"` // "ORDER_SIDE_BUY" | "ORDER_SIDE_SELL"; absent on pre-feature-251 events
	// StopPrice is carried by a stop/stop-limit order event; zero on plain market/limit fills.
	// Learned into the in-memory stop store for the Exposure surface.
	StopPrice float64 `json:"stop_price"`
	// Fees is the per-fill broker fee; absent key ⇒ 0 (net == gross). Accumulated into fees_accum
	// and emitted as fees_total on the close event.
	Fees float64 `json:"fees"`
}

const ownerlessEventMsg = "ledger event has no owner, skipping event"

// processOrderFill returns a plain error only for a DB or ledger failure (retried on redelivery); a
// malformed or unusable payload is skipped, since redelivering it can never succeed.
func (s *PortfolioService) processOrderFill(ctx context.Context, event *ledgerv1.LedgerEvent) error {
	if event.Payload == nil {
		return nil
	}
	raw, err := event.Payload.MarshalJSON()
	if err != nil {
		return nil
	}
	var fill orderFillPayload
	if err := json.Unmarshal(raw, &fill); err != nil {
		slog.WarnContext(ctx, "parse order fill payload", "error", err)
		return nil
	}
	if fill.AccountId == "" {
		slog.WarnContext(ctx, ownerlessEventMsg, "order_id", fill.OrderID, "event_type", event.EventType)
		return nil
	}

	mode := commonv1.TradingMode_TRADING_MODE_PAPER
	if fill.Mode == "TRADING_MODE_LIVE" {
		mode = commonv1.TradingMode_TRADING_MODE_LIVE
	}

	if fill.StopPrice > 0 && s.stops != nil {
		s.stops.set(stopKey{user: fill.UserID, symbol: fill.Symbol, mode: mode}, fill.StopPrice)
	}

	// Checked before the applied key is taken: a partial-shaped event must not claim the order's key.
	if fill.Qty == 0 || fill.OrderID == "" || fill.UserID == "" || fill.Symbol == "" {
		slog.WarnContext(ctx, "order fill skipped: payload lacks qty, order_id, user_id or symbol",
			"event_id", event.EventId, "sequence", event.Sequence)
		return nil
	}

	if event.GetRecordedAt().AsTime().Before(s.fillFloor) {
		return errFillAcked
	}

	acctID := fill.AccountId
	key := repository.FillKey{Consumer: repository.ConsumerOrderFill, UserID: fill.UserID, AccountID: acctID, OrderID: fill.OrderID}

	prior, err := s.repo.FillApplied(ctx, key)
	if err != nil {
		return fmt.Errorf("fill pre-check: %w", err)
	}
	if prior != nil {
		return s.ackAppliedFill(ctx, key, prior)
	}

	side := fill.Side
	var sideErr error
	if side == "" {
		side, sideErr = s.orderSide(ctx, fill.OrderID)
	}
	if sideErr != nil && !errors.Is(sideErr, ErrFillUnattributable) {
		return fmt.Errorf("fill side: %w", sideErr)
	}
	signed, ok := signedQty(side, math.Abs(fill.Qty))
	if !ok {
		return s.parkFill(ctx, key, event.EventId, fmt.Sprintf("side %q unattributable", side))
	}

	posKey := repository.PositionKey{UserID: fill.UserID, Symbol: fill.Symbol, Mode: mode, AccountID: acctID}
	// positionsMu is taken before BEGIN so a same-process sync cannot wait inside the fill's transaction.
	res, err := func() (*repository.FillResult, error) {
		s.positionsMu.Lock()
		defer s.positionsMu.Unlock()
		return s.repo.ApplyFill(ctx, key, event.EventId, posKey, foldOrderFill(fill, acctID, mode, signed))
	}()
	if errors.Is(err, repository.ErrFillAlreadyApplied) {
		return errFillAcked
	}
	if err != nil {
		return fmt.Errorf("apply fill: %w", err)
	}

	streamKey := "portfolio:" + fill.UserID
	switch res.Outcome.Write {
	case repository.FoldDelete, repository.FoldFlip:
		s.emitPendingClosed(ctx, key, event.EventId, *res.Outcome.PendingClosed)
		if res.Outcome.Write == repository.FoldFlip {
			s.emitEvent(ctx, "portfolio.position.opened", streamKey, map[string]interface{}{
				"user_id": fill.UserID, "symbol": fill.Symbol, "qty": res.Outcome.Position.Qty,
			})
		}
	default:
		eventType := "portfolio.position.opened"
		if res.Prior != nil {
			eventType = "portfolio.position.updated"
		}
		s.emitEvent(ctx, eventType, streamKey, map[string]interface{}{
			"user_id": fill.UserID, "symbol": fill.Symbol, "qty": res.Outcome.Position.Qty,
		})
	}

	s.checkRiskLimits(ctx, fill.UserID, mode)
	s.broadcastSnapshot(ctx, fill.UserID, mode)
	return nil
}

// foldOrderFill returns the pure fold ApplyFill runs over the locked row. A close or flip seals the
// row's accumulators plus this fill into the position.closed outbox; a flip's fresh row starts at 0.
func foldOrderFill(fill orderFillPayload, acctID string, mode commonv1.TradingMode, signed float64) repository.FoldFn {
	return func(row *repository.LockedPosition) repository.FoldOutcome {
		baseline := map[string]pnl.Lot{}
		var realizedAccum, feesAccum float64
		var existing *portfoliov1.Position
		if row != nil {
			baseline[fill.Symbol] = pnl.Lot{Qty: row.Qty, CostBasis: row.CostBasis}
			realizedAccum, feesAccum = row.RealizedAccum, row.FeesAccum
			existing = &portfoliov1.Position{CostBasis: row.CostBasis, OpenedAt: timestamppb.New(row.OpenedAt)}
		}
		res := pnl.FoldFrom(baseline, []pnl.Fill{{Symbol: fill.Symbol, Qty: signed, Price: fill.FillPrice}})
		realized := realizedAccum + res.Realized
		fees := feesAccum + fill.Fees
		lot, open := res.Positions[fill.Symbol]

		sealed := func() *string {
			// realized_pnl stays GROSS/authoritative; net = realized_pnl - fees_total downstream.
			b, _ := json.Marshal(closedPositionPayload(fill.UserID, fill.Symbol, acctID, mode.String(), realized, fees, existing))
			out := string(b)
			return &out
		}
		if !open {
			return repository.FoldOutcome{Write: repository.FoldDelete, PendingClosed: sealed()}
		}
		values := repository.PositionValues{Qty: lot.Qty, AvgEntryPrice: lot.CostBasis / lot.Qty, CostBasis: lot.CostBasis}
		if row != nil && (lot.Qty > 0) != (row.Qty > 0) {
			return repository.FoldOutcome{Write: repository.FoldFlip, Position: values, PendingClosed: sealed()}
		}
		values.RealizedAccum, values.FeesAccum = realized, fees
		return repository.FoldOutcome{Write: repository.FoldUpsert, Position: values}
	}
}

// ackAppliedFill handles a pre-check hit: only an applied fill's uncleared position.closed is re-emitted.
func (s *PortfolioService) ackAppliedFill(ctx context.Context, key repository.FillKey, prior *repository.AppliedFill) error {
	if prior.Outcome == "parked" {
		slog.DebugContext(ctx, "order fill already parked", "order_id", key.OrderID, "event_id", prior.EventID)
		return errFillAcked
	}
	if prior.PendingClosed != nil {
		s.emitPendingClosed(ctx, key, prior.EventID, *prior.PendingClosed)
	}
	return errFillAcked
}

// emitPendingClosed keys the emit on the applied row's event id, so a redelivery never appends twice.
func (s *PortfolioService) emitPendingClosed(ctx context.Context, key repository.FillKey, appliedEventID, payloadJSON string) {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
		slog.WarnContext(ctx, "position closed outbox unreadable", "order_id", key.OrderID, "error", err)
		return
	}
	if err := s.emitEventAs(ctx, "", "portfolio.position.closed", "portfolio:"+key.UserID,
		"position.closed:"+appliedEventID, payload); err != nil {
		return
	}
	if err := s.repo.ClearPendingClosed(ctx, key); err != nil {
		slog.WarnContext(ctx, "position closed outbox clear failed", "order_id", key.OrderID, "error", err)
	}
}

// parkFill records an unattributable fill once; only the delivery that inserted the row reports it.
func (s *PortfolioService) parkFill(ctx context.Context, key repository.FillKey, eventID, reason string) error {
	inserted, err := s.repo.ParkFill(ctx, key, eventID, reason)
	if err != nil {
		return fmt.Errorf("park fill: %w", err)
	}
	if !inserted {
		return errFillAcked
	}
	return fmt.Errorf("order %s: %s: %w", key.OrderID, reason, ErrFillUnattributable)
}

// closedPositionPayload builds the portfolio.position.closed emit payload. The base keys are the
// producer contract — never dropped/renamed (C-16); cost_basis + opened_at are added only when existing != nil.
func closedPositionPayload(userID, symbol, acctID, mode string, sealed, feesSealed float64, existing *portfoliov1.Position) map[string]interface{} {
	payload := map[string]interface{}{
		"user_id": userID, "symbol": symbol, "account_id": acctID,
		"trading_mode": mode, "realized_pnl": sealed,
		"fees_total": feesSealed,
	}
	if existing != nil {
		payload["cost_basis"] = existing.CostBasis
		payload["opened_at"] = existing.OpenedAt.AsTime().Format(time.RFC3339)
	}
	return payload
}

// latestQuotesFor fetches the latest quotes in ONE batched marketdata call bounded by quoteTimeout; ok=false only
// when the call failed or timed out (every symbol then reads as missing — never a fabricated price).
func (s *PortfolioService) latestQuotesFor(ctx context.Context, symbols []string) (map[string]*marketdatav1.Quote, bool) {
	out := make(map[string]*marketdatav1.Quote, len(symbols))
	if len(symbols) == 0 {
		return out, true
	}
	qctx, cancel := context.WithTimeout(ctx, s.quoteTimeout())
	defer cancel()
	resp, err := s.marketdata.GetLatestQuotes(qctx, &marketdatav1.GetLatestQuotesRequest{Symbols: symbols})
	if err != nil {
		slog.WarnContext(ctx, "batch latest quotes unavailable", "count", len(symbols), "error", err)
		outcome := "error"
		if errors.Is(qctx.Err(), context.DeadlineExceeded) {
			outcome = "timeout"
		}
		telemetry.RecordMarketdataFetch(ctx, "quotes", outcome)
		return out, false
	}
	for _, q := range resp.Quotes {
		out[q.Symbol] = q
	}
	telemetry.RecordMarketdataFetch(ctx, "quotes", "ok")
	return out, true
}

// quoteTimeout is the deadline on the marketdata quote fetch (portfolio.marketdata.quote_timeout_ms, default 4000).
func (s *PortfolioService) quoteTimeout() time.Duration {
	const defaultMs = 4000
	if s.quoteCfg == nil {
		return defaultMs * time.Millisecond
	}
	if ms := s.quoteCfg.GetInt("marketdata.quote_timeout_ms", defaultMs); ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return defaultMs * time.Millisecond
}

const (
	defaultServabilityTimeoutMs = 2000
	minServabilityTimeoutMs     = 500
	maxServabilityTimeoutMs     = 4000
)

// servabilityTimeout is the deadline on the marketdata GetSymbolServability check
// (portfolio.marketdata.servability_timeout_ms); <=0 reads as the default, else clamped to [500,4000].
func (s *PortfolioService) servabilityTimeout() time.Duration {
	if s.quoteCfg == nil {
		return defaultServabilityTimeoutMs * time.Millisecond
	}
	ms := s.quoteCfg.GetInt("marketdata.servability_timeout_ms", defaultServabilityTimeoutMs)
	switch {
	case ms <= 0:
		ms = defaultServabilityTimeoutMs
	case ms < minServabilityTimeoutMs:
		ms = minServabilityTimeoutMs
	case ms > maxServabilityTimeoutMs:
		ms = maxServabilityTimeoutMs
	}
	return time.Duration(ms) * time.Millisecond
}

// refuseUnservable drops the bindings marketdata reports unservable. It fails open (input unchanged,
// no refusals) on a nil client, an error or timeout, or an unloaded asset set.
func (s *PortfolioService) refuseUnservable(ctx context.Context, bindings []*portfoliov1.WatchlistBinding) ([]*portfoliov1.WatchlistBinding, []*portfoliov1.RefusedSymbol) {
	if len(bindings) == 0 || s.marketdata == nil {
		return bindings, nil
	}
	qctx, cancel := context.WithTimeout(ctx, s.servabilityTimeout())
	defer cancel()
	resp, err := s.marketdata.GetSymbolServability(qctx, &marketdatav1.GetSymbolServabilityRequest{Symbols: bindingSymbols(bindings)})
	if err == nil && !resp.GetAssetSetLoaded() {
		err = errors.New("asset set not loaded")
	}
	if err != nil {
		slog.WarnContext(ctx, "symbol servability unavailable; allowing write", "count", len(bindings), "error", err)
		return bindings, nil
	}
	unservable := make(map[string]commonv1.UnservableReason, len(resp.GetSymbols()))
	for _, r := range resp.GetSymbols() {
		if !r.GetServable() {
			unservable[r.GetSymbol()] = r.GetReason()
		}
	}
	accepted := make([]*portfoliov1.WatchlistBinding, 0, len(bindings))
	var refused []*portfoliov1.RefusedSymbol
	for _, b := range bindings {
		if reason, bad := unservable[b.GetSymbol()]; bad {
			refused = append(refused, &portfoliov1.RefusedSymbol{Symbol: b.GetSymbol(), Reason: reason})
			continue
		}
		accepted = append(accepted, b)
	}
	return accepted, refused
}

// unvaluedSymbols returns the deduped symbols the broker did not value (CurrentPrice <= 0), first-seen order.
// Batching only these keeps broker-authoritative mark-to-market (@AC-12/157 short MtM, @AC-7 parity).
func unvaluedSymbols(positions []*portfoliov1.Position) []string {
	seen := make(map[string]struct{}, len(positions))
	var out []string
	for _, p := range positions {
		if p.CurrentPrice > 0 {
			continue
		}
		if _, ok := seen[p.Symbol]; ok {
			continue
		}
		seen[p.Symbol] = struct{}{}
		out = append(out, p.Symbol)
	}
	return out
}

func (s *PortfolioService) enrichPositions(ctx context.Context, positions []*portfoliov1.Position) {
	markDegradedPositions(positions, s.valueRead(ctx, positions, nil))
	s.enrichRisk(ctx, positions)
}

// markOf is the one valuation rule: marketdata's mark_price, else the two-sided mid, else unpriced. The mid fallback
// exists only for deploy skew/rollback (deploy.yml updates components together, so ordering cannot be enforced).
func markOf(q *marketdatav1.Quote) (float64, bool) {
	if q.MarkPrice != nil && *q.MarkPrice > 0 {
		return *q.MarkPrice, true
	}
	if q.AskPrice > 0 && q.BidPrice > 0 {
		return (q.AskPrice + q.BidPrice) / 2, true
	}
	return 0, false
}

// applyQuotes mark-values the positions the broker did not value; a missing or unusable quote leaves the position
// unenriched (never a fabricated price, never a one-sided average) and labelled MARK_SOURCE_NONE.
func applyQuotes(positions []*portfoliov1.Position, quotes map[string]*marketdatav1.Quote) {
	for _, p := range positions {
		if p.CurrentPrice > 0 {
			p.MarkSource = portfoliov1.MarkSource_MARK_SOURCE_BROKER
			continue
		}
		p.MarkSource = portfoliov1.MarkSource_MARK_SOURCE_NONE
		quote, ok := quotes[p.Symbol]
		if !ok {
			continue // missing quote → same skip as the old per-position error path
		}
		price, ok := markOf(quote)
		if !ok {
			continue
		}
		markAt(p, price)
		p.MarkSource = portfoliov1.MarkSource_MARK_SOURCE_QUOTE
		p.MarkAsOf = quote.Time
	}
}

// markSourceLabel is the bounded mark_source label: the enum name, lower-cased, without its prefix.
func markSourceLabel(src portfoliov1.MarkSource) string {
	return strings.ToLower(strings.TrimPrefix(src.String(), "MARK_SOURCE_"))
}

// observeQuotePass runs after applyQuotes: one mark_source sample per position and one aggregate WARN
// for positions whose quote was present but unusable.
func observeQuotePass(ctx context.Context, positions []*portfoliov1.Position, quotes map[string]*marketdatav1.Quote, path string) {
	var unusable []string
	for _, p := range positions {
		telemetry.RecordMarkSource(ctx, markSourceLabel(p.MarkSource), path)
		if p.MarkSource != portfoliov1.MarkSource_MARK_SOURCE_NONE {
			continue
		}
		if _, ok := quotes[p.Symbol]; ok {
			unusable = append(unusable, p.Symbol)
		}
	}
	if len(unusable) > 0 {
		slog.WarnContext(ctx, "latest quote has no usable price", "count", len(unusable), "sample_symbols", unusable[:min(len(unusable), 5)])
	}
}

// enrichRisk fills the factor field from the operator factor map; no DB access. The stop store stays nil:
// positions carry a mode, and passing it would turn on a stop lookup keyed without the account.
func (s *PortfolioService) enrichRisk(ctx context.Context, positions []*portfoliov1.Position) {
	userID := middleware.FromContext(ctx).UserID
	var factorMap map[string]string
	if s.cfg != nil {
		factorMap = s.cfg.FactorMap()
	}
	for _, p := range positions {
		enrichPositionRisk(p, userID, factorMap, nil)
	}
}

// enrichPositionRisk sets the factor + stop-derived risk fields on one position (pure). An empty/absent
// factor map leaves Factor "" (the UI groups those as "Unclassified").
func enrichPositionRisk(p *portfoliov1.Position, userID string, factorMap map[string]string, stops *stopStore) {
	if f, ok := factorMap[p.Symbol]; ok {
		p.Factor = f
	}
	if stops == nil {
		return
	}
	if stop, ok := stops.get(stopKey{user: userID, symbol: p.Symbol, mode: p.TradingMode}); ok {
		applyStopRisk(p, stop)
	}
}

// applyStopRisk sets stop-derived fields from a resting stop price (pure). stop_distance_pct and
// risk_at_stop both come off CurrentPrice — the broker-authoritative value.
func applyStopRisk(p *portfoliov1.Position, stop float64) {
	if stop <= 0 || p.CurrentPrice <= 0 {
		return
	}
	p.StopPrice = stop
	p.StopDistancePct = (p.CurrentPrice - stop) / p.CurrentPrice
	p.RiskAtStop = p.Qty * (p.CurrentPrice - stop)
	p.ExitRule = fmt.Sprintf("Stop @ $%.2f", stop)
	if p.StopDistancePct >= 0 && p.StopDistancePct <= stopNearThresholdPct {
		p.Flag = portfoliov1.PositionRiskFlag_POSITION_RISK_FLAG_STOP_NEAR
	}
}

// HydrateStops rebuilds the in-memory stop store at boot by replaying ledger order events —
// best-effort: a ledger failure leaves the store empty rather than blocking startup.
func (s *PortfolioService) HydrateStops(ctx context.Context) {
	if s.stops == nil {
		return
	}
	resp, err := s.ledger.QueryEvents(ctx, &ledgerv1.QueryEventsRequest{EventType: "order.filled"})
	if err != nil {
		slog.WarnContext(ctx, "HydrateStops: QueryEvents failed", "error", err)
		return
	}
	n := 0
	for _, event := range resp.Events {
		if event.Payload == nil {
			continue
		}
		raw, err := event.Payload.MarshalJSON()
		if err != nil {
			continue
		}
		var fill orderFillPayload
		if err := json.Unmarshal(raw, &fill); err != nil {
			continue
		}
		if fill.StopPrice <= 0 {
			continue
		}
		mode := commonv1.TradingMode_TRADING_MODE_PAPER
		if fill.Mode == "TRADING_MODE_LIVE" {
			mode = commonv1.TradingMode_TRADING_MODE_LIVE
		}
		s.stops.set(stopKey{user: fill.UserID, symbol: fill.Symbol, mode: mode}, fill.StopPrice)
		n++
	}
	slog.InfoContext(ctx, "HydrateStops: replayed resting stops from ledger", "count", n)
}

// markAt values p at price. The % is over |cost basis| so a short reports a correctly signed return.
func markAt(p *portfoliov1.Position, price float64) {
	p.CurrentPrice = price
	p.MarketValue = price * p.Qty
	p.UnrealizedPnl = p.MarketValue - p.CostBasis
	if p.CostBasis != 0 {
		p.UnrealizedPnlPct = p.UnrealizedPnl / math.Abs(p.CostBasis)
	}
}

// sideOf derives a PositionSide from a signed quantity (qty > 0 long, qty < 0 short).
func sideOf(qty float64) portfoliov1.PositionSide {
	switch {
	case qty > 0:
		return portfoliov1.PositionSide_POSITION_SIDE_LONG
	case qty < 0:
		return portfoliov1.PositionSide_POSITION_SIDE_SHORT
	default:
		return portfoliov1.PositionSide_POSITION_SIDE_UNSPECIFIED
	}
}

// ErrTradingModeRequired marks a read that names no mode while the rows it would sum have more than
// one; the handler maps it to InvalidArgument. Paper and live are never summed.
var ErrTradingModeRequired = errors.New("trading_mode is required")

// ErrModeContradictsAccount marks a read whose mode is not the stored mode of the account it names;
// the handler maps it to InvalidArgument.
var ErrModeContradictsAccount = errors.New("trading_mode contradicts the account's stored mode")

// modeSet is the stored modes of the rows one read sums. UNSPECIFIED (an empty stored mode) is a member
// like any other, so a row without a mode never joins a paper or a live figure.
type modeSet map[commonv1.TradingMode]struct{}

func (m modeSet) add(mode commonv1.TradingMode) { m[mode] = struct{}{} }

func (m modeSet) addPositions(positions []*portfoliov1.Position) {
	for _, p := range positions {
		m.add(p.TradingMode)
	}
}

// single is the one mode of the set; UNSPECIFIED when the set is empty or has more than one.
func (m modeSet) single() commonv1.TradingMode {
	if len(m) != 1 {
		return commonv1.TradingMode_TRADING_MODE_UNSPECIFIED
	}
	for mode := range m {
		return mode
	}
	return commonv1.TradingMode_TRADING_MODE_UNSPECIFIED
}

// requireOne fails a read that names no mode over rows of more than one.
func (m modeSet) requireOne(rpc string, requested commonv1.TradingMode) error {
	if requested == commonv1.TradingMode_TRADING_MODE_UNSPECIFIED && len(m) > 1 {
		return fmt.Errorf("%s: %w", rpc, ErrTradingModeRequired)
	}
	return nil
}

// GetPortfolio aggregates the caller's open positions with live prices and account-level P&L: one account
// when account_id is set, else every account the caller has (no PermissionDenied; unowned reads empty).
func (s *PortfolioService) GetPortfolio(ctx context.Context, req *portfoliov1.GetPortfolioRequest) (*portfoliov1.Portfolio, error) {
	// Caller identity comes from the trusted x-user-id header, never the deprecated request-body user_id.
	userID := middleware.FromContext(ctx).UserID
	mode, accountID := req.TradingMode, req.GetAccountId()
	positions, err := s.listAllPositions(ctx, userID, mode, accountID)
	if err != nil {
		return nil, err
	}
	balanceList, err := s.repo.ListAccountBalancesByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("GetPortfolio: %w", err)
	}
	offlineList, err := s.repo.ListOfflineAccountIdsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("GetPortfolio: %w", err)
	}

	modes := modeSet{}
	modes.addPositions(positions)
	// keep reports whether one of the caller's own account rows is part of this read.
	keep := func(id string, stored commonv1.TradingMode) (bool, error) {
		if accountID != "" && id != accountID {
			return false, nil
		}
		if mode != commonv1.TradingMode_TRADING_MODE_UNSPECIFIED && stored != mode {
			if accountID != "" {
				return false, fmt.Errorf("GetPortfolio: account %s: %w", accountID, ErrModeContradictsAccount)
			}
			return false, nil
		}
		modes.add(stored)
		return true, nil
	}
	balances := map[string]*repository.AccountBalance{}
	var scope []string
	for _, a := range balanceList {
		ok, err := keep(a.AccountID, a.Balance.TradingMode)
		if err != nil {
			return nil, err
		}
		if ok {
			bal := a.Balance
			balances[a.AccountID] = &bal
			scope = append(scope, a.AccountID)
		}
	}
	for _, a := range offlineList {
		ok, err := keep(a.AccountID, a.TradingMode)
		if err != nil {
			return nil, err
		}
		if ok {
			scope = append(scope, a.AccountID)
		}
	}
	if err := modes.requireOne("GetPortfolio", mode); err != nil {
		return nil, err
	}
	if accountID != "" {
		scope = []string{accountID}
	} else {
		for _, p := range positions {
			scope = append(scope, p.AccountId)
		}
		scope = dedupe(scope)
		sort.Strings(scope)
	}
	var offlineCandidates []string
	for _, id := range scope {
		if balances[id] == nil {
			offlineCandidates = append(offlineCandidates, id)
		}
	}
	val := s.valueRead(ctx, positions, offlineCandidates)
	markDegradedPositions(positions, val)
	s.enrichRisk(ctx, positions)

	portfolio := &portfoliov1.Portfolio{
		PortfolioId: userID,
		UserId:      userID,
		UpdatedAt:   timestamppb.Now(),
		Positions:   positions,
		AccountId:   accountID,
		TradingMode: modes.single(),
	}
	byAccount := map[string][]*portfoliov1.Position{}
	for _, p := range positions {
		byAccount[p.AccountId] = append(byAccount[p.AccountId], p)
	}
	if accountID != "" {
		applyAccountPnL(portfolio, positions, balances[accountID], val.state(accountID), val.accounts[accountID], val.degraded(accountID))
		return portfolio, nil
	}

	var dayPnl, prior, totalPnl, absCost, equity float64
	allOffline := len(scope) > 0
	for _, id := range scope {
		acct := &portfoliov1.Portfolio{}
		st := val.state(id)
		applyAccountPnL(acct, byAccount[id], balances[id], st, val.accounts[id], val.degraded(id))
		if val.degraded(id) {
			portfolio.OfflineStateUnavailable = true
			allOffline = false
			continue
		}
		dayPnl += acct.DayPnl
		totalPnl += acct.TotalPnl
		switch {
		case balances[id] != nil:
			prior += balances[id].LastEquity
			allOffline = false
		case st != nil:
			prior += val.accounts[id].base
			absCost += pricedAbsCost(byAccount[id])
		default:
			allOffline = false
		}
	}
	for _, p := range positions {
		equity += p.MarketValue
	}
	portfolio.Equity = equity
	portfolio.DayPnl = dayPnl
	portfolio.DayPnlPct = ratio(dayPnl, prior)
	portfolio.TotalPnl = totalPnl
	if allOffline {
		portfolio.TotalPnlPct = proto.Float64(ratio(totalPnl, absCost))
	}
	return portfolio, nil
}

// GetPosition returns a single position with live price.
func (s *PortfolioService) GetPosition(ctx context.Context, req *portfoliov1.GetPositionRequest) (*portfoliov1.Position, error) {
	userID := middleware.FromContext(ctx).UserID
	p, err := s.repo.GetPosition(ctx, userID, req.Symbol, req.TradingMode, req.GetAccountId())
	if err != nil {
		return nil, err
	}
	s.enrichPositions(ctx, []*portfoliov1.Position{p})
	return p, nil
}

// ListPositions returns paginated positions.
func (s *PortfolioService) ListPositions(ctx context.Context, req *portfoliov1.ListPositionsRequest) (*portfoliov1.ListPositionsResponse, error) {
	pageSize := 100
	pageToken := ""
	if req.Page != nil {
		if req.Page.PageSize > 0 {
			pageSize = int(req.Page.PageSize)
		}
		pageToken = req.Page.PageToken
	}
	userID := middleware.FromContext(ctx).UserID
	positions, nextToken, err := s.repo.ListPositions(ctx, userID, req.TradingMode, pageSize, pageToken, req.GetAccountId(), req.Symbol, req.Side)
	if err != nil {
		return nil, err
	}
	// Preserve the broker's valuation for positions it valued; fall back to marketdata mid-quote
	// enrichment only for positions the broker did not value (CurrentPrice <= 0).
	s.enrichPositions(ctx, positions)
	return &portfoliov1.ListPositionsResponse{
		Positions: positions,
		Page:      &commonv1.PageResponse{NextPageToken: nextToken},
	}, nil
}

// ErrQuotesUnavailable marks a read that cannot value a position without a quote; the handler maps it to
// Unavailable so callers can tell a transient dependency gap from a server bug.
var ErrQuotesUnavailable = errors.New("quotes unavailable")

// ErrOfflineStateUnavailable tags offline-state read failures in logs; no read returns it to a caller.
var ErrOfflineStateUnavailable = errors.New("offline state unavailable")

// ErrLedgerUnavailable marks a GetPnL ledger page that failed or repeated its token; the handler maps it to
// Unavailable, and GetPnL never returns a partial realized sum.
var ErrLedgerUnavailable = errors.New("ledger unavailable")

// GetPnL computes realized + unrealized P&L over a time range. Realized uses the shared pnl package
// (the ONE realized-P&L implementation) — no second formula lives here (the feature-056 dual-source fix).
func (s *PortfolioService) GetPnL(ctx context.Context, req *portfoliov1.GetPnLRequest) (*portfoliov1.PnLResponse, error) {
	userID := middleware.FromContext(ctx).UserID
	accountID := req.GetAccountId()
	positions, err := s.listAllPositions(ctx, userID, req.TradingMode, accountID)
	if err != nil {
		return nil, err
	}
	modes := modeSet{}
	modes.addPositions(positions)
	if err := modes.requireOne("GetPnL", req.TradingMode); err != nil {
		return nil, err
	}
	// Unrealized is never a silent 0: every position must carry a broker price or a usable quote.
	pnlQuotes, ok := s.latestQuotesFor(ctx, unvaluedSymbols(positions))
	if !ok {
		return nil, fmt.Errorf("GetPnL: %w", ErrQuotesUnavailable)
	}
	applyQuotes(positions, pnlQuotes)
	observeQuotePass(ctx, positions, pnlQuotes, "pnl")
	var unrealized float64
	for _, p := range positions {
		if p.CurrentPrice <= 0 {
			return nil, fmt.Errorf("GetPnL: no usable quote for %s: %w", p.Symbol, ErrQuotesUnavailable)
		}
		unrealized += (p.CurrentPrice - p.AvgEntryPrice) * p.Qty
	}

	realized, err := s.realizedPnL(ctx, userID, req.TradingMode, accountID, modes)
	if err != nil {
		return nil, err
	}

	return &portfoliov1.PnLResponse{
		RealizedPnl:   realized,
		UnrealizedPnl: unrealized,
		TotalPnl:      realized + unrealized,
		Range:         req.Range,
	}, nil
}

// ledgerPnLPageSize matches the ledger's QUERY_EVENTS_MAX_PAGE_SIZE; a larger request is clamped there.
const ledgerPnLPageSize = 1000

// tradingSourceService is the source_service the trading producer stamps on its order events.
const tradingSourceService = "xstockstrat-trading"

// ErrFillUnattributable marks a fill GetPnL cannot fold: its side or account cannot be established.
// The handler maps it to FailedPrecondition; it is permanent because the ledger is immutable.
var ErrFillUnattributable = errors.New("fill unattributable")

// sequencedFill is a kept fill with the ledger sequence that orders the fold.
type sequencedFill struct {
	orderFillPayload
	seq int64
}

// realizedPnL folds the caller's fills, ordered by ledger sequence, at (mode, account, symbol) grain. modes holds the
// same read's position modes; with no mode named, a second mode among the kept fills is ErrTradingModeRequired.
func (s *PortfolioService) realizedPnL(ctx context.Context, userID string, mode commonv1.TradingMode, accountID string, modes modeSet) (float64, error) {
	filled, err := s.collectFills(ctx, "order.filled", userID, mode, accountID)
	if err != nil {
		return 0, err
	}
	partials, err := s.collectFills(ctx, "order.partially_filled", userID, mode, accountID)
	if err != nil {
		return 0, err
	}
	filledOrderIDs := make(map[string]bool, len(filled))
	kept := make([]sequencedFill, 0, len(filled))
	for _, f := range filled {
		filledOrderIDs[pnlOrderKey(f)] = true
		f.Qty = math.Abs(f.Qty)
		kept = append(kept, f)
	}
	// One cumulative partial per order, the largest |FilledQty| (first seen wins a tie), only for orders
	// that never reached order.filled. Order-id first-seen order keeps ties on equal sequences stable.
	latest := make(map[string]sequencedFill)
	var partialOrder []string
	for _, f := range partials {
		key := pnlOrderKey(f)
		prev, ok := latest[key]
		if !ok {
			partialOrder = append(partialOrder, key)
		}
		if !ok || math.Abs(f.FilledQty) > math.Abs(prev.FilledQty) {
			latest[key] = f
		}
	}
	for _, id := range partialOrder {
		if filledOrderIDs[id] {
			continue
		}
		f := latest[id]
		f.Qty = math.Abs(f.FilledQty)
		kept = append(kept, f)
	}

	for _, f := range kept {
		modes.add(storedFillMode(f.Mode))
	}
	if err := modes.requireOne("GetPnL", mode); err != nil {
		return 0, err
	}

	// Resolve every side before the account rule so an unattributable fill fails the same way regardless of order.
	for i := range kept {
		if kept[i].Side != "" {
			continue
		}
		side, err := s.orderSide(ctx, kept[i].OrderID)
		if err != nil {
			return 0, err
		}
		kept[i].Side = side
	}
	accountsBySymbol := make(map[string]map[bool]bool)
	for _, f := range kept {
		g := normalisedMode(f.Mode) + "|" + f.Symbol
		if accountsBySymbol[g] == nil {
			accountsBySymbol[g] = map[bool]bool{}
		}
		accountsBySymbol[g][f.AccountId != ""] = true
	}
	for g, has := range accountsBySymbol {
		if has[true] && has[false] {
			return 0, fmt.Errorf("GetPnL: %s mixes fills with and without account_id: %w", g, ErrFillUnattributable)
		}
	}

	sort.SliceStable(kept, func(i, j int) bool { return kept[i].seq < kept[j].seq })
	fills := make([]pnl.Fill, 0, len(kept))
	for _, f := range kept {
		signed, ok := signedQty(f.Side, f.Qty)
		if !ok {
			return 0, fmt.Errorf("GetPnL: order %s has side %q: %w", f.OrderID, f.Side, ErrFillUnattributable)
		}
		key := normalisedMode(f.Mode) + "|" + f.AccountId + "|" + f.Symbol
		fills = append(fills, pnl.Fill{Symbol: key, Qty: signed, Price: f.FillPrice})
	}
	return pnl.Fold(fills).Realized, nil
}

// pnlOrderKey scopes GetPnL's per-order dedup by account: broker leg ids can repeat across accounts.
func pnlOrderKey(f sequencedFill) string {
	return f.AccountId + "|" + f.OrderID
}

func normalisedMode(m string) string {
	if m == "TRADING_MODE_LIVE" {
		return m
	}
	return "TRADING_MODE_PAPER"
}

// storedFillMode is a fill's mode as an enum, by the normalisedMode rule (an unstamped fill is paper).
func storedFillMode(m string) commonv1.TradingMode {
	return commonv1.TradingMode(commonv1.TradingMode_value[normalisedMode(m)])
}

// signedQty maps a trading order side to a signed fill quantity; any other side is unattributable.
func signedQty(side string, qty float64) (float64, bool) {
	switch side {
	case "ORDER_SIDE_BUY":
		return qty, true
	case "ORDER_SIDE_SELL":
		return -qty, true
	}
	return 0, false
}

// orderSide resolves an order's side from its order.created, then order.submitted, event (stream_key = order id).
// Only positive answers are cached.
func (s *PortfolioService) orderSide(ctx context.Context, orderID string) (string, error) {
	s.sideCacheMu.Lock()
	cached, ok := s.sideCache[orderID]
	s.sideCacheMu.Unlock()
	if ok {
		return cached, nil
	}
	for _, eventType := range []string{"order.created", "order.submitted"} {
		resp, err := s.ledger.QueryEvents(ctx, &ledgerv1.QueryEventsRequest{
			StreamKey:     orderID,
			EventType:     eventType,
			SourceService: tradingSourceService,
			Page:          &commonv1.PageRequest{PageSize: 1},
		})
		if err != nil {
			return "", fmt.Errorf("GetPnL: side lookup (%s): %w: %w", eventType, ErrLedgerUnavailable, err)
		}
		for _, ev := range resp.GetEvents() {
			if side := ev.GetPayload().GetFields()["side"].GetStringValue(); side != "" {
				s.sideCacheMu.Lock()
				if s.sideCache == nil {
					s.sideCache = map[string]string{}
				}
				s.sideCache[orderID] = side
				s.sideCacheMu.Unlock()
				return side, nil
			}
		}
	}
	return "", fmt.Errorf("GetPnL: no side for order %s: %w", orderID, ErrFillUnattributable)
}

// collectFills walks every ledger page of eventType and returns the caller's fills matching mode and accountID
// ("" = any) in page order. A repeated event_id, or an empty page that still carries a token, fails closed.
func (s *PortfolioService) collectFills(ctx context.Context, eventType, userID string, mode commonv1.TradingMode, accountID string) ([]sequencedFill, error) {
	var out []sequencedFill
	seen := make(map[string]bool)
	var token string
	for {
		resp, err := s.ledger.QueryEvents(ctx, &ledgerv1.QueryEventsRequest{
			EventType:     eventType,
			SourceService: tradingSourceService,
			Page:          &commonv1.PageRequest{PageSize: ledgerPnLPageSize, PageToken: token},
		})
		if err != nil {
			return nil, fmt.Errorf("GetPnL: QueryEvents (%s): %w: %w", eventType, ErrLedgerUnavailable, err)
		}
		if len(resp.GetEvents()) == 0 && resp.GetPage().GetNextPageToken() != "" {
			return nil, fmt.Errorf("GetPnL: QueryEvents (%s): empty page with a next token: %w", eventType, ErrLedgerUnavailable)
		}
		for _, ev := range resp.GetEvents() {
			if id := ev.GetEventId(); id != "" {
				if seen[id] {
					return nil, fmt.Errorf("GetPnL: QueryEvents (%s): repeated event %s: %w", eventType, id, ErrLedgerUnavailable)
				}
				seen[id] = true
			}
			if ev.Payload == nil {
				continue
			}
			raw, err := ev.Payload.MarshalJSON()
			if err != nil {
				continue
			}
			var fill orderFillPayload
			if err := json.Unmarshal(raw, &fill); err != nil {
				continue
			}
			if fill.UserID != userID {
				continue
			}
			if accountID != "" && fill.AccountId != accountID {
				continue
			}
			if mode != commonv1.TradingMode_TRADING_MODE_UNSPECIFIED && storedFillMode(fill.Mode) != mode {
				continue
			}
			out = append(out, sequencedFill{orderFillPayload: fill, seq: ev.GetSequence()})
		}
		next := resp.GetPage().GetNextPageToken()
		if next == "" {
			return out, nil
		}
		if next == token {
			return nil, fmt.Errorf("GetPnL: QueryEvents (%s): repeated page token: %w", eventType, ErrLedgerUnavailable)
		}
		token = next
	}
}

// positionDrainPageSize must stay <= the repo cap: ListPositions turns any larger page size into 100.
const positionDrainPageSize = 500

// listAllPositions follows the ListPositions cursor to the last page; a page error fails the whole read.
func (s *PortfolioService) listAllPositions(ctx context.Context, userID string, mode commonv1.TradingMode, accountID string) ([]*portfoliov1.Position, error) {
	var out []*portfoliov1.Position
	var token string
	for {
		page, next, err := s.repo.ListPositions(ctx, userID, mode, positionDrainPageSize, token, accountID, "", portfoliov1.PositionSide_POSITION_SIDE_UNSPECIFIED)
		if err != nil {
			return nil, fmt.Errorf("list positions page: %w", err)
		}
		out = append(out, page...)
		if next == "" {
			return out, nil
		}
		if next == token {
			return nil, fmt.Errorf("list positions page: repeated page token")
		}
		token = next
	}
}

// GetSnapshot retrieves a historical portfolio snapshot.
func (s *PortfolioService) GetSnapshot(ctx context.Context, req *portfoliov1.GetSnapshotRequest) (*portfoliov1.PortfolioSnapshot, error) {
	// Ownership gate: a snapshot's portfolio_id IS the owning user_id (snapshots are written as
	// InsertSnapshot(userID, userID, …)), so a caller (trusted x-user-id header) may read only their
	// own snapshot — never another user's by passing their id as portfolio_id.
	callerID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if req.PortfolioId != callerID {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("snapshot does not belong to caller"))
	}
	at := time.Now()
	if req.AtTime != nil {
		at = req.AtTime.AsTime()
	}
	return s.repo.GetSnapshot(ctx, req.PortfolioId, at)
}

type snapshotSubscriber struct {
	ch     chan *portfoliov1.PortfolioSnapshot
	userID string
}

// Subscribe registers a streaming channel that receives only userID's snapshots; an empty userID receives none.
func (s *PortfolioService) Subscribe(id, userID string) chan *portfoliov1.PortfolioSnapshot {
	ch := make(chan *portfoliov1.PortfolioSnapshot, 32)
	s.mu.Lock()
	s.subs[id] = snapshotSubscriber{ch: ch, userID: userID}
	s.mu.Unlock()
	return ch
}

// Unsubscribe removes and closes a subscriber.
func (s *PortfolioService) Unsubscribe(id string) {
	s.mu.Lock()
	if sub, ok := s.subs[id]; ok {
		delete(s.subs, id)
		close(sub.ch)
	}
	s.mu.Unlock()
}

func (s *PortfolioService) broadcastSnapshot(ctx context.Context, userID string, mode commonv1.TradingMode) {
	positions, err := s.listAllPositions(ctx, userID, mode, "")
	if err != nil {
		slog.WarnContext(ctx, "portfolio snapshot skipped: position read failed", "user_id", userID, "error", err)
		telemetry.RecordSnapshot(ctx, "skipped_read_error")
		return
	}
	quotes, ok := s.latestQuotesFor(ctx, unvaluedSymbols(positions))
	applyQuotes(positions, quotes)
	observeQuotePass(ctx, positions, quotes, "snapshot")
	// Any unpriced position would understate equity — skip rather than persist/emit a partial snapshot.
	if unpriced := unvaluedSymbols(positions); !ok || len(unpriced) > 0 {
		slog.WarnContext(ctx, "portfolio snapshot skipped: positions unpriced", "user_id", userID, "unpriced", unpriced, "quotes_ok", ok)
		telemetry.RecordSnapshot(ctx, "skipped_unpriced")
		return
	}
	var equity float64
	for _, p := range positions {
		equity += p.MarketValue
	}
	snap := &portfoliov1.PortfolioSnapshot{
		PortfolioId:   userID,
		SnapshotTime:  timestamppb.Now(),
		Equity:        equity,
		OpenPositions: int32(len(positions)),
		TradingMode:   mode,
	}
	if err := s.repo.InsertSnapshot(ctx, userID, userID, equity, 0, 0, len(positions), mode); err != nil {
		slog.ErrorContext(ctx, "portfolio snapshot insert failed", "error", err)
		telemetry.RecordSnapshot(ctx, "db_error")
	} else {
		telemetry.RecordSnapshot(ctx, "written")
	}
	s.emitEvent(ctx, "portfolio.snapshot", "portfolio:"+userID, map[string]interface{}{
		"equity": equity, "open_positions": len(positions),
	})

	s.mu.RLock()
	for _, sub := range s.subs {
		if sub.userID != userID {
			continue
		}
		select {
		case sub.ch <- snap:
		default:
		}
	}
	s.mu.RUnlock()
}

type drawdownBreach struct{ AccountID, Message string }

// modeLabel is the mode as alert texts print it.
func modeLabel(mode commonv1.TradingMode) string {
	switch mode {
	case commonv1.TradingMode_TRADING_MODE_LIVE:
		return "live"
	case commonv1.TradingMode_TRADING_MODE_PAPER:
		return "paper"
	}
	return "unspecified"
}

// evaluateDrawdowns returns a per-account breach for each account whose peak-to-current
// drawdown exceeds limit. peak_equity == 0 (no history) is skipped — no divide-by-zero.
func evaluateDrawdowns(rows []repository.AccountDrawdown, limit float64) []drawdownBreach {
	var breaches []drawdownBreach
	for _, d := range rows {
		if d.PeakEquity <= 0 {
			continue
		}
		dd := (d.PeakEquity - d.Equity) / d.PeakEquity
		if dd > limit {
			breaches = append(breaches, drawdownBreach{AccountID: d.AccountID, Message: fmt.Sprintf(
				"drawdown limit breach: account %s (%s) at %.1f%% (peak %.2f, current %.2f)",
				d.AccountID, modeLabel(d.TradingMode), dd*100, d.PeakEquity, d.Equity)})
		}
	}
	return breaches
}

func (s *PortfolioService) checkRiskLimits(ctx context.Context, userID string, mode commonv1.TradingMode) {
	maxDrawdownPct := s.cfg.GetFloat("risk.max_drawdown_pct", 0.10)
	concentrationLimitPct := s.cfg.GetFloat("risk.concentration_limit_pct", 0.20)

	// Concentration is per mode: a paper holding never dilutes or inflates a live one.
	type holdings struct {
		total    float64
		bySymbol map[string]float64
		accounts map[string][]string
	}
	byMode := map[commonv1.TradingMode]*holdings{}
	positions, err := s.listAllPositions(ctx, userID, mode, "")
	if err != nil {
		slog.WarnContext(ctx, "concentration check skipped: position read failed", "user_id", userID, "error", err)
	} else {
		quotes, ok := s.latestQuotesFor(ctx, unvaluedSymbols(positions))
		applyQuotes(positions, quotes)
		observeQuotePass(ctx, positions, quotes, "risk")
		// Any unpriced position would skew the denominator — skip concentration (drawdown below still runs).
		if unpriced := unvaluedSymbols(positions); !ok || len(unpriced) > 0 {
			slog.WarnContext(ctx, "concentration check skipped: positions unpriced", "user_id", userID, "unpriced", unpriced, "quotes_ok", ok)
		} else {
			for _, p := range positions {
				h := byMode[p.TradingMode]
				if h == nil {
					h = &holdings{bySymbol: map[string]float64{}, accounts: map[string][]string{}}
					byMode[p.TradingMode] = h
				}
				h.bySymbol[p.Symbol] += p.MarketValue
				h.total += p.MarketValue
				h.accounts[p.Symbol] = append(h.accounts[p.Symbol], p.AccountId)
			}
		}
	}

	// Check concentration limits
	for posMode, h := range byMode {
		if h.total <= 0 {
			continue
		}
		for sym, val := range h.bySymbol {
			pct := val / h.total
			if pct > concentrationLimitPct {
				ids := dedupe(h.accounts[sym])
				sort.Strings(ids)
				s.emitRiskAlert(ctx, userID, "portfolio.risk.concentration_breach", map[string]interface{}{"symbol": sym},
					fmt.Sprintf("concentration limit breach: %s at %.1f%% of %s holdings (accounts: %s)",
						sym, pct*100, modeLabel(posMode), strings.Join(ids, ", ")))
			}
		}
	}
	// Per-account drawdown: broker-authoritative equity vs persisted peak_equity HWM (feature 172).
	drawdowns, err := s.repo.GetAccountDrawdowns(ctx, userID, mode.String())
	if err == nil {
		for _, b := range evaluateDrawdowns(drawdowns, maxDrawdownPct) {
			s.emitRiskAlert(ctx, userID, "portfolio.risk.drawdown_breach", map[string]interface{}{"account_id": b.AccountID}, b.Message)
		}
	}
}

// emitRiskAlert's user_id and message override any colliding key in extra.
func (s *PortfolioService) emitRiskAlert(ctx context.Context, userID, eventType string, extra map[string]interface{}, msg string) {
	payload := make(map[string]interface{}, len(extra)+2)
	for k, v := range extra {
		payload[k] = v
	}
	payload["user_id"] = userID
	payload["message"] = msg
	_ = s.emitEventAs(ctx, userID, eventType, "portfolio:risk", "", payload)
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING,
		Category:      "risk",
		Title:         "portfolio risk limit breach",
		Body:          msg,
		SourceService: "portfolio",
		TargetUserId:  userID,
	})
	if err != nil {
		slog.WarnContext(ctx, "notify emit failed", "error", err)
	}
}

func (s *PortfolioService) emitEvent(ctx context.Context, eventType, streamKey string, payload map[string]interface{}) {
	_ = s.emitEventAs(ctx, "", eventType, streamKey, "", payload)
}

// emitEventAs sets the ledger event owner explicitly; "" leaves ledger to fall back to x-user-id metadata.
// An empty idempotencyKey gets a fresh random key per call.
func (s *PortfolioService) emitEventAs(ctx context.Context, ownerUserID, eventType, streamKey, idempotencyKey string, payload map[string]interface{}) error {
	if idempotencyKey == "" {
		idempotencyKey = uuid.NewString()
	}
	fields := make(map[string]*structpb.Value, len(payload))
	for k, v := range payload {
		val, _ := structpb.NewValue(v)
		fields[k] = val
	}
	req := &ledgerv1.AppendEventRequest{
		EventType:     eventType,
		SourceService: "portfolio",
		StreamKey:     streamKey,
		OccurredAt:    timestamppb.Now(),
		Payload:       &structpb.Struct{Fields: fields},
		// Stable per-emit dedup key, reused across the retries below so a retry after a committed-but-
		// unacked append returns the stored event instead of writing a duplicate.
		IdempotencyKey: idempotencyKey,
		UserId:         ownerUserID,
	}

	// Retry transient codes.Unavailable (a ledger GOAWAY) so a deploy-time ledger bounce doesn't drop
	// audit events; the idempotency key above makes the retry safe against duplication.
	const maxAttempts = 4
	backoff := 100 * time.Millisecond
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if _, err = s.ledger.AppendEvent(ctx, req); err == nil {
			return nil
		}
		if status.Code(err) != codes.Unavailable || attempt == maxAttempts {
			break
		}
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return ctx.Err()
		}
		backoff *= 2
	}
	slog.WarnContext(ctx, "ledger append failed", "event_type", eventType, "error", err)
	return err
}

// positionSyncPayload is the expected shape of the account.positions.synced event payload.
type positionSyncPayload struct {
	AccountID   string `json:"account_id"`
	UserID      string `json:"user_id"`
	TradingMode string `json:"trading_mode"`
	Positions   []struct {
		Symbol  string  `json:"symbol"`
		Qty     float64 `json:"qty"`
		AvgCost float64 `json:"avg_cost"`
		// Provenance: source is the PositionSource enum integer; as_of is the baseline snapshot
		// effective date (RFC3339, or empty for ORDERS-only positions).
		Source int    `json:"source"`
		AsOf   string `json:"as_of"`
		// Broker mark-to-market valuation; zero when not reported (e.g. legacy events). When present
		// these are authoritative and used verbatim so the card reconciles with broker equity.
		CurrentPrice     float64 `json:"current_price"`
		MarketValue      float64 `json:"market_value"`
		UnrealizedPnl    float64 `json:"unrealized_pl"`
		UnrealizedPnlPct float64 `json:"unrealized_plpc"`
		// Broker intraday (today's) P&L — change since the previous close. Distinct from
		// UnrealizedPnl (total since entry); zero when the broker did not report it.
		DayPnl    float64 `json:"day_pnl"`
		DayPnlPct float64 `json:"day_pnl_pct"`
	} `json:"positions"`
	// RealizedPnl is the account-grain cumulative realized P&L, set ONLY by an offline ConfirmOrder
	// recompute; a broker sync never carries it (nil) — the pointer's presence marks offline/broker.
	RealizedPnl *float64 `json:"realized_pnl"`
	// Offline-only P&L state (feature 240); absent on legacy events, which read as 0 / no fills.
	RealizedCarried   *float64                `json:"realized_carried"`
	FeesSinceSnapshot *float64                `json:"fees_since_snapshot"`
	FeesCarried       *float64                `json:"fees_carried"`
	RecentFills       []repository.RecentFill `json:"recent_fills"`
}

// offlineState is the offline P&L state an offline sync carries (absent fields → 0, fills → []).
func (p *positionSyncPayload) offlineState() repository.OfflineState {
	val := func(f *float64) float64 {
		if f == nil {
			return 0
		}
		return *f
	}
	fills := p.RecentFills
	if fills == nil {
		fills = []repository.RecentFill{}
	}
	return repository.OfflineState{
		RealizedPnl:       val(p.RealizedPnl),
		RealizedCarried:   val(p.RealizedCarried),
		FeesSinceSnapshot: val(p.FeesSinceSnapshot),
		FeesCarried:       val(p.FeesCarried),
		RecentFills:       fills,
	}
}

// ConsumePositionSyncs subscribes to ledger StreamEvents filtered on "account.positions.synced"
// and upserts positions from broker snapshots.
func (s *PortfolioService) ConsumePositionSyncs(ctx context.Context) {
	s.consumeEventStream(ctx, "position sync", "account.positions.synced", s.boundedRetry("position sync", s.processPositionSync))
}

// accountDeregisteredPayload is the shape of trading's account.deregistered event.
type accountDeregisteredPayload struct {
	AccountID string `json:"account_id"`
	UserID    string `json:"user_id"`
}

// ConsumeAccountDeregistrations purges an offline account's positions + realized P&L on
// account.deregistered — no broker sync reconciles an offline account away, so the purge is event-driven.
func (s *PortfolioService) ConsumeAccountDeregistrations(ctx context.Context) {
	s.consumeEventStream(ctx, "account deregistration", "account.deregistered", s.boundedRetry("account deregistration", s.processAccountDeregistered))
}

// Bounds for boundedRetry's park rule (operator decision, ledgerEmitTimeout precedent).
const (
	syncRetryMinAttempts     = 5
	syncRetryFallbackElapsed = 10 * time.Minute
)

type retryClass int

const (
	retryUnclassified retryClass = iota
	retryDeterministic
	retryTransient
)

// classifyConsumerErr ranks every errors.Join leaf; precedence is transient > deterministic > unclassified.
func classifyConsumerErr(err error) retryClass {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		best := retryUnclassified
		for _, leaf := range j.Unwrap() {
			best = max(best, classifyConsumerErr(leaf))
		}
		return best
	}
	class := retryUnclassified
	var netErr net.Error
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled), pgconn.Timeout(err), errors.As(err, &netErr):
		return retryTransient
	case errors.As(err, &pgErr) && len(pgErr.Code) >= 2:
		switch pgErr.Code[:2] {
		case "08", "40", "53", "57":
			return retryTransient
		case "22", "23":
			class = retryDeterministic
		}
	}
	if w := errors.Unwrap(err); w != nil {
		class = max(class, classifyConsumerErr(w))
	}
	return class
}

// watchlistNameUniqueIdx must match the index name in migration 011.
const watchlistNameUniqueIdx = "watchlists_user_name_not_system_uidx"

// classifyWatchlistWriteErr maps only a duplicate user list name to AlreadyExists; the message is fixed so no pgx
// detail reaches the caller. Every other write error stays Internal.
func classifyWatchlistWriteErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == watchlistNameUniqueIdx {
		return connect.NewError(connect.CodeAlreadyExists, errors.New("a watchlist with this name already exists"))
	}
	return connect.NewError(connect.CodeInternal, err)
}

// boundedRetry withholds the cursor on a handler error until the event parks. Its state is unlocked:
// each consumer runs on one goroutine.
func (s *PortfolioService) boundedRetry(consumer string, h eventHandler) eventHandler {
	var st struct {
		seq      int64
		attempts int
		first    time.Time
	}
	sig := newConsumerSignal(consumer)
	return func(ctx context.Context, ev *ledgerv1.LedgerEvent) error {
		start := s.clock()
		err := h(ctx, ev)
		if err == nil {
			if st.seq == ev.Sequence {
				st.attempts = 0
			}
			sig.handled(ctx, "ok", start, s.clock())
			return nil
		}
		if st.attempts == 0 || st.seq != ev.Sequence {
			st.seq, st.attempts, st.first = ev.Sequence, 0, s.clock()
		}
		st.attempts++
		park := false
		switch classifyConsumerErr(err) {
		case retryDeterministic:
			park = st.attempts >= syncRetryMinAttempts
		case retryUnclassified:
			park = st.attempts >= syncRetryMinAttempts && s.clock().Sub(st.first) >= syncRetryFallbackElapsed
		}
		if !park {
			sig.count(ctx, "error")
			return err
		}
		slog.ErrorContext(ctx, "event parked", "event_id", ev.EventId, "sequence", ev.Sequence, "stream_key", ev.StreamKey,
			"consumer", consumer, "attempts", st.attempts, "error", err)
		sig.count(ctx, "parked")
		st.attempts = 0
		return nil
	}
}

func (s *PortfolioService) processAccountDeregistered(ctx context.Context, event *ledgerv1.LedgerEvent) error {
	if event.Payload == nil {
		return nil
	}
	raw, err := event.Payload.MarshalJSON()
	if err != nil {
		return nil
	}
	var payload accountDeregisteredPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		slog.WarnContext(ctx, "parse account deregistered payload", "error", err)
		return nil
	}
	if payload.AccountID == "" {
		return nil
	}
	if payload.UserID == "" {
		slog.WarnContext(ctx, ownerlessEventMsg, "account_id", payload.AccountID, "event_type", event.EventType)
		return nil
	}
	s.positionsMu.Lock()
	defer s.positionsMu.Unlock()
	stop := func() error {
		slog.DebugContext(ctx, "account deregistration stopped: context done", "account_id", payload.AccountID)
		return ctx.Err()
	}

	// Purge all positions for the account (empty present-set deletes every row) and its realized row.
	var failures []error
	if ctx.Err() != nil {
		return stop()
	}
	if err := s.repo.DeletePositionsNotInSync(ctx, payload.AccountID, payload.UserID, []string{}); err != nil {
		if ctx.Err() != nil {
			return stop()
		}
		slog.WarnContext(ctx, "deregister: delete positions failed", "account_id", payload.AccountID, "error", err)
		failures = append(failures, fmt.Errorf("delete positions: %w", err))
	}
	if ctx.Err() != nil {
		return stop()
	}
	if err := s.repo.DeleteOfflineRealized(ctx, payload.AccountID); err != nil {
		if ctx.Err() != nil {
			return stop()
		}
		slog.WarnContext(ctx, "deregister: delete offline realized failed", "account_id", payload.AccountID, "error", err)
		failures = append(failures, fmt.Errorf("delete offline realized: %w", err))
	}
	return errors.Join(failures...)
}

// shouldReconcileSyncDeletions reports whether an account.positions.synced event should run
// DeletePositionsNotInSync. A broker sync (realizedPnl == nil) that carries no positions is a
// non-authoritative empty snapshot — a transient/empty broker read must NOT purge, else it deletes a
// just-order-filled position and the reconciliation poller flags a quantity_discrepancy and halts the
// account (feature 206 false-halt root cause). An offline recompute (realizedPnl != nil) always
// reconciles — an empty list there is a legitimate full-close that must purge — and a non-empty broker
// snapshot always reconciles removals normally.
func shouldReconcileSyncDeletions(positionCount int, realizedPnl *float64) bool {
	return positionCount > 0 || realizedPnl != nil
}

// Returns ctx.Err() as soon as ctx is done (before the next write, any sync); otherwise an offline sync
// attempts every write and joins the failures, and a broker sync stays warn-and-continue.
func (s *PortfolioService) processPositionSync(ctx context.Context, event *ledgerv1.LedgerEvent) error {
	if event.Payload == nil {
		return nil
	}
	raw, err := event.Payload.MarshalJSON()
	if err != nil {
		return nil
	}
	var sync positionSyncPayload
	if err := json.Unmarshal(raw, &sync); err != nil {
		slog.WarnContext(ctx, "parse position sync payload", "error", err)
		return nil
	}
	if sync.AccountID == "" {
		return nil
	}
	if sync.UserID == "" {
		slog.WarnContext(ctx, ownerlessEventMsg, "account_id", sync.AccountID, "event_type", event.EventType)
		return nil
	}
	var failures []error

	s.positionsMu.Lock()
	defer s.positionsMu.Unlock()

	presentSymbols := make([]string, 0, len(sync.Positions))
	stop := func(sym string) error {
		slog.DebugContext(ctx, "position sync stopped: context done", "account_id", sync.AccountID, "symbol", sym)
		return ctx.Err()
	}
	for _, p := range sync.Positions {
		if ctx.Err() != nil {
			return stop(p.Symbol)
		}
		val := repository.PositionValuation{
			CurrentPrice:     p.CurrentPrice,
			MarketValue:      p.MarketValue,
			UnrealizedPnl:    p.UnrealizedPnl,
			UnrealizedPnlPct: p.UnrealizedPnlPct,
			DayPnl:           p.DayPnl,
			DayPnlPct:        p.DayPnlPct,
			Source:           p.Source,
			AsOf:             p.AsOf,
		}
		if err := s.repo.UpsertPositionFromSync(ctx, sync.UserID, p.Symbol, sync.TradingMode, sync.AccountID, p.Qty, p.AvgCost, val); err != nil {
			if ctx.Err() != nil {
				return stop(p.Symbol)
			}
			slog.WarnContext(ctx, "upsert position from sync failed", "symbol", p.Symbol, "error", err)
			failures = append(failures, fmt.Errorf("upsert position %s: %w", p.Symbol, err))
		}
		presentSymbols = append(presentSymbols, p.Symbol)
	}
	if shouldReconcileSyncDeletions(len(sync.Positions), sync.RealizedPnl) {
		if ctx.Err() != nil {
			return stop("")
		}
		if err := s.repo.DeletePositionsNotInSync(ctx, sync.AccountID, sync.UserID, presentSymbols); err != nil {
			if ctx.Err() != nil {
				return stop("")
			}
			slog.WarnContext(ctx, "delete positions not in sync failed", "account_id", sync.AccountID, "error", err)
			failures = append(failures, fmt.Errorf("delete positions not in sync: %w", err))
		}
	} else {
		slog.DebugContext(ctx, "skipping delete on empty broker position snapshot", "account_id", sync.AccountID)
	}

	// Realized P&L upsert lands OUTSIDE the positions loop and AFTER DeletePositionsNotInSync so a
	// flat/full-close recompute (positions: []) still records; the nil pointer keeps broker syncs out.
	if sync.RealizedPnl != nil {
		if ctx.Err() != nil {
			return stop("")
		}
		if err := s.repo.UpsertOfflineRealized(ctx, sync.AccountID, sync.UserID, sync.TradingMode, sync.offlineState()); err != nil {
			if ctx.Err() != nil {
				return stop("")
			}
			slog.WarnContext(ctx, "upsert offline realized failed", "account_id", sync.AccountID, "error", err)
			failures = append(failures, fmt.Errorf("upsert offline realized: %w", err))
		}
	}
	if sync.RealizedPnl == nil {
		return nil
	}
	return errors.Join(failures...)
}

// bracketUpdatePayload is the shape of the order.bracket_updated event payload. An empty
// StopOrderID/TakeProfitOrderID means "cleared", not "leave the existing value alone".
type bracketUpdatePayload struct {
	UserID            string `json:"user_id"`
	AccountID         string `json:"account_id"`
	Symbol            string `json:"symbol"`
	TradingMode       string `json:"trading_mode"`
	StopOrderID       string `json:"stop_order_id"`
	TakeProfitOrderID string `json:"take_profit_order_id"`
}

// ConsumeBracketUpdates subscribes to ledger StreamEvents filtered on "order.bracket_updated"
// and persists the resting bracket leg order IDs onto the matching position row.
func (s *PortfolioService) ConsumeBracketUpdates(ctx context.Context) {
	s.consumeEventStream(ctx, "bracket update", "order.bracket_updated", s.observed("bracket update", "acked", ackAlways(s.processBracketUpdate)))
}

func (s *PortfolioService) processBracketUpdate(ctx context.Context, event *ledgerv1.LedgerEvent) {
	upd, err := parseBracketUpdatePayload(event.Payload)
	if err != nil {
		slog.WarnContext(ctx, "parse bracket update payload", "error", err)
		return
	}
	if upd.AccountID == "" || upd.Symbol == "" {
		return
	}
	if err := s.repo.UpdatePositionBracket(ctx, upd.UserID, upd.Symbol, upd.TradingMode, upd.AccountID, upd.StopOrderID, upd.TakeProfitOrderID); err != nil {
		if ctx.Err() != nil {
			slog.DebugContext(ctx, "bracket update stopped: context done", "symbol", upd.Symbol)
			return
		}
		slog.WarnContext(ctx, "update position bracket failed", "symbol", upd.Symbol, "error", err)
	}
}

// parseBracketUpdatePayload is the pure JSON-parse step of processBracketUpdate, split out so it can
// be unit-tested (repo is a concrete type, not a mockable interface).
func parseBracketUpdatePayload(payload *structpb.Struct) (bracketUpdatePayload, error) {
	if payload == nil {
		return bracketUpdatePayload{}, fmt.Errorf("nil payload")
	}
	raw, err := payload.MarshalJSON()
	if err != nil {
		return bracketUpdatePayload{}, err
	}
	var upd bracketUpdatePayload
	if err := json.Unmarshal(raw, &upd); err != nil {
		return bracketUpdatePayload{}, err
	}
	return upd, nil
}

// balanceSyncPayload is the expected shape of the account.balance.synced event payload.
type balanceSyncPayload struct {
	AccountID   string  `json:"account_id"`
	UserID      string  `json:"user_id"`
	TradingMode string  `json:"trading_mode"`
	Cash        float64 `json:"cash"`
	BuyingPower float64 `json:"buying_power"`
	Equity      float64 `json:"equity"`
	LastEquity  float64 `json:"last_equity"`
}

// ConsumeBalanceSyncs subscribes to ledger StreamEvents filtered on "account.balance.synced"
// and stores the latest broker balance snapshot per account.
func (s *PortfolioService) ConsumeBalanceSyncs(ctx context.Context) {
	s.consumeEventStream(ctx, "balance sync", "account.balance.synced", s.observed("balance sync", "acked", ackAlways(s.processBalanceSync)))
}

func (s *PortfolioService) processBalanceSync(ctx context.Context, event *ledgerv1.LedgerEvent) {
	if event.Payload == nil {
		return
	}
	raw, err := event.Payload.MarshalJSON()
	if err != nil {
		return
	}
	var bal balanceSyncPayload
	if err := json.Unmarshal(raw, &bal); err != nil {
		slog.WarnContext(ctx, "parse balance sync payload", "error", err)
		return
	}
	if bal.AccountID == "" {
		return
	}
	if bal.UserID == "" {
		slog.WarnContext(ctx, ownerlessEventMsg, "account_id", bal.AccountID, "event_type", event.EventType)
		return
	}
	if err := s.repo.UpsertAccountBalance(ctx, bal.AccountID, bal.UserID, bal.TradingMode, bal.Cash, bal.BuyingPower, bal.Equity, bal.LastEquity); err != nil {
		if ctx.Err() != nil {
			slog.DebugContext(ctx, "balance sync stopped: context done", "account_id", bal.AccountID)
			return
		}
		slog.WarnContext(ctx, "upsert account balance failed", "account_id", bal.AccountID, "error", err)
	}
}

// buildAccountPortfolio assembles a Portfolio for one account from already-valued positions. modes holds the
// stored modes of the caller's own rows for the account; the positions' modes are added here.
func buildAccountPortfolio(accountID string, modes modeSet, positions []*portfoliov1.Position, bal *repository.AccountBalance, st *repository.OfflineState, acct accountVal, degraded bool) *portfoliov1.Portfolio {
	modes.addPositions(positions)
	portfolio := &portfoliov1.Portfolio{
		PortfolioId: accountID,
		AccountId:   accountID,
		UpdatedAt:   timestamppb.Now(),
		Positions:   positions,
		TradingMode: modes.single(),
	}
	applyAccountPnL(portfolio, positions, bal, st, acct, degraded)
	return portfolio
}

// applyAccountPnL sets one account's equity and P&L. A broker account is authoritative for cash, buying power,
// equity and Day P&L; an offline account (st != nil) excludes unpriced positions and carries FR-1/FR-2/FR-3/FR-4.
// A degraded offline account keeps only its market-value equity: its P&L is zeroed and marked, never unrealized-only.
func applyAccountPnL(p *portfoliov1.Portfolio, positions []*portfoliov1.Position, bal *repository.AccountBalance, st *repository.OfflineState, acct accountVal, degraded bool) {
	var positionsValue, unrealizedPnl float64
	for _, pos := range positions {
		if st != nil && pos.MarkSource == portfoliov1.MarkSource_MARK_SOURCE_NONE {
			continue
		}
		positionsValue += pos.MarketValue
		unrealizedPnl += pos.UnrealizedPnl
	}
	p.Equity = positionsValue
	if degraded {
		p.OfflineStateUnavailable = true
		return
	}
	p.TotalPnl = unrealizedPnl
	if bal != nil {
		p.Cash = bal.Cash
		p.BuyingPower = bal.BuyingPower
		p.Equity = bal.Equity
		p.DayPnl = bal.Equity - bal.LastEquity
		if bal.LastEquity > 0 {
			p.DayPnlPct = p.DayPnl / bal.LastEquity
		}
		return
	}
	if st == nil {
		return
	}
	lifetime := st.RealizedCarried + st.RealizedPnl
	p.DayPnl = acct.dayPnl
	p.DayPnlPct = ratio(acct.dayPnl, acct.base)
	p.TotalPnl = lifetime + unrealizedPnl
	p.TotalPnlPct = proto.Float64(ratio(p.TotalPnl, pricedAbsCost(positions)))
	p.RealizedPnl = proto.Float64(st.RealizedPnl)
	p.RealizedPnlLifetime = proto.Float64(lifetime)
	p.FeesSinceSnapshot = proto.Float64(st.FeesSinceSnapshot)
	p.FeesLifetime = proto.Float64(st.FeesCarried + st.FeesSinceSnapshot)
}

// pricedAbsCost is Σ|cost_basis| over priced positions, the total-return denominator (never nets long/short).
func pricedAbsCost(positions []*portfoliov1.Position) float64 {
	var sum float64
	for _, p := range positions {
		if p.MarkSource != portfoliov1.MarkSource_MARK_SOURCE_NONE {
			sum += math.Abs(p.CostBasis)
		}
	}
	return sum
}

// ListPortfolios returns a Portfolio per broker account: a specific account_id returns just that one;
// without one it aggregates every account owned by the requesting user (from x-user-id).
func (s *PortfolioService) ListPortfolios(ctx context.Context, req *portfoliov1.ListPortfoliosRequest) (*portfoliov1.ListPortfoliosResponse, error) {
	userID := middleware.FromContext(ctx).UserID
	if userID == "" {
		return &portfoliov1.ListPortfoliosResponse{}, nil
	}

	accountID := req.GetAccountId()
	if accountID != "" {
		// Ownership gate: a caller may read only an account they own. The owned universe is the same
		// balance ∪ offline set the all-accounts branch below trusts — a caller passing another user's
		// account_id no longer receives that account's equity/positions.
		modes, owned, err := s.callerOwnsAccount(ctx, userID, accountID)
		if err != nil {
			return nil, err
		}
		if !owned {
			return nil, connect.NewError(connect.CodePermissionDenied, errors.New("account does not belong to caller"))
		}
		bal, err := s.repo.GetAccountBalance(ctx, accountID)
		if err != nil {
			slog.WarnContext(ctx, "ListPortfolios: GetAccountBalance failed", "account_id", accountID, "error", err)
		}
		positions, err := s.repo.ListPositionsByAccount(ctx, accountID, "")
		if err != nil {
			return nil, err
		}
		var candidates []string
		if bal == nil {
			candidates = []string{accountID}
		}
		val := s.valueRead(ctx, positions, candidates)
		markDegradedPositions(positions, val)
		s.enrichRisk(ctx, positions)
		return &portfoliov1.ListPortfoliosResponse{
			Portfolios: []*portfoliov1.Portfolio{buildAccountPortfolio(accountID, modes, positions, bal, val.state(accountID), val.accounts[accountID], val.degraded(accountID))},
		}, nil
	}

	accounts, err := s.repo.ListAccountBalancesByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	type loaded struct {
		id        string
		modes     modeSet
		bal       *repository.AccountBalance
		positions []*portfoliov1.Position
	}
	var accts []loaded
	balanceIDs := make([]string, 0, len(accounts))
	for _, acct := range accounts {
		positions, err := s.repo.ListPositionsByAccount(ctx, acct.AccountID, "")
		if err != nil {
			slog.WarnContext(ctx, "ListPortfolios: build account portfolio failed", "account_id", acct.AccountID, "error", err)
			continue
		}
		bal := acct.Balance
		accts = append(accts, loaded{id: acct.AccountID, modes: modeSet{bal.TradingMode: {}}, bal: &bal, positions: positions})
		balanceIDs = append(balanceIDs, acct.AccountID)
	}

	// Offline accounts have no account_balances row, so append them separately for combined-view parity.
	// A nil balance yields 0 cash/BP and equity = summed market value; a lookup failure is non-fatal.
	var offlineAppended []string
	if offline, err := s.repo.ListOfflineAccountIdsByUser(ctx, userID); err != nil {
		slog.WarnContext(ctx, "ListPortfolios: list offline account ids failed", "user_id", userID, "error", err)
	} else {
		offlineIDs := make([]string, 0, len(offline))
		offlineModes := make(map[string]commonv1.TradingMode, len(offline))
		for _, a := range offline {
			offlineIDs = append(offlineIDs, a.AccountID)
			offlineModes[a.AccountID] = a.TradingMode
		}
		offlineAppended = offlineIDsToAppend(balanceIDs, offlineIDs)
		for _, id := range offlineAppended {
			positions, err := s.repo.ListPositionsByAccount(ctx, id, "")
			if err != nil {
				slog.WarnContext(ctx, "ListPortfolios: build offline account portfolio failed", "account_id", id, "error", err)
				continue
			}
			accts = append(accts, loaded{id: id, modes: modeSet{offlineModes[id]: {}}, positions: positions})
		}
	}

	// One shared valuation (one quote batch, one bars batch) across every account — C-10(b) parity.
	var all []*portfoliov1.Position
	for _, a := range accts {
		all = append(all, a.positions...)
	}
	val := s.valueRead(ctx, all, offlineAppended)
	markDegradedPositions(all, val)
	portfolios := make([]*portfoliov1.Portfolio, 0, len(accts))
	for _, a := range accts {
		s.enrichRisk(ctx, a.positions)
		portfolios = append(portfolios, buildAccountPortfolio(a.id, a.modes, a.positions, a.bal, val.state(a.id), val.accounts[a.id], val.degraded(a.id)))
	}
	return &portfoliov1.ListPortfoliosResponse{Portfolios: portfolios}, nil
}

// offlineIDsToAppend returns the offline account IDs not already in the balances-sourced set,
// deduped so an account is never built twice.
func offlineIDsToAppend(balanceAccountIDs, offlineIDs []string) []string {
	seen := make(map[string]struct{}, len(balanceAccountIDs))
	for _, id := range balanceAccountIDs {
		seen[id] = struct{}{}
	}
	var out []string
	for _, id := range offlineIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// callerOwnsAccount reports whether accountID belongs to userID, using the same balance ∪ offline
// owned-account universe ListPortfolios' all-accounts branch trusts. It is the ownership gate for a
// caller-supplied account_id (an unsynced own account with no balance row and no positions is treated
// as not-yet-owned; such an account has no portfolio data to leak and its order sizing fails closed
// on unavailable equity regardless). The returned set holds the stored mode of the row that proves ownership.
func (s *PortfolioService) callerOwnsAccount(ctx context.Context, userID, accountID string) (modeSet, bool, error) {
	balances, err := s.repo.ListAccountBalancesByUser(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	for _, acct := range balances {
		if acct.AccountID == accountID {
			return modeSet{acct.Balance.TradingMode: {}}, true, nil
		}
	}
	offline, err := s.repo.ListOfflineAccountIdsByUser(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	for _, acct := range offline {
		if acct.AccountID == accountID {
			return modeSet{acct.TradingMode: {}}, true, nil
		}
	}
	return nil, false, nil
}

// ─── Watchlists (feature 058) ────────────────────────────────────────────────
// Ownership is enforced from x-user-id (load row, compare user_id, else PermissionDenied). Caps are
// read fresh from config per mutation. Ledger emission is non-fatal (logs and drops, never fails the write).

const (
	defaultMaxWatchlistsPerUser = 50
	defaultMaxSymbolsPerList    = 500
	// signalWatchlistDefaultName is the cosmetic display name for the system-managed signals watchlist —
	// NOT identity (the system_managed flag is), so it may coexist with a user's same-named manual list.
	signalWatchlistDefaultName = "Signals"
)

// WatchlistStore is the persistence surface the watchlist RPCs depend on. The
// concrete implementation is *repository.WatchlistRepo; tests inject a stub.
type WatchlistStore interface {
	Create(ctx context.Context, userID, name, description, defaultStrategyID string, bindings []*portfoliov1.WatchlistBinding) (*portfoliov1.Watchlist, error)
	GetByID(ctx context.Context, watchlistID string) (*portfoliov1.Watchlist, error)
	ListByUser(ctx context.Context, userID string, pageSize int, pageToken string) ([]*portfoliov1.Watchlist, string, error)
	Update(ctx context.Context, watchlistID, name, description string, bindings []*portfoliov1.WatchlistBinding) (*portfoliov1.Watchlist, error)
	// UpdatePartial writes only the flagged scalar columns; bindings untouched. ErrWatchlistNotFound
	// when the row is absent.
	UpdatePartial(ctx context.Context, watchlistID string, patch repository.WatchlistPatch) (*portfoliov1.Watchlist, error)
	Delete(ctx context.Context, watchlistID string) error
	AddSymbols(ctx context.Context, watchlistID string, bindings []*portfoliov1.WatchlistBinding, intent repository.ExpiryIntent) (*portfoliov1.Watchlist, error)
	RemoveSymbols(ctx context.Context, watchlistID string, symbols []string) (*portfoliov1.Watchlist, error)
	// UpdateBinding rebinds one symbol's strategy_id, returning the updated binding and the parent list's
	// bumped updated_at; ErrBindingNotFound when the (watchlist_id, symbol) row is absent.
	UpdateBinding(ctx context.Context, watchlistID, symbol, strategyID string) (*portfoliov1.WatchlistBinding, time.Time, error)
	// UpdateBindings atomically rebinds a set of symbols to one strategy_id; returns the changed bindings
	// and parent updated_at, or ErrBindingNotFound if any symbol is absent (whole batch rolled back).
	UpdateBindings(ctx context.Context, watchlistID string, symbols []string, strategyID string) ([]*portfoliov1.WatchlistBinding, time.Time, error)
	CountByUser(ctx context.Context, userID string) (int, error)
	EnsureSystemManaged(ctx context.Context, userID, defaultName string) (*portfoliov1.Watchlist, error)
	// ListAllSymbols returns the distinct union of watchlist symbols across ALL users — cross-user,
	// not scoped to a caller.
	ListAllSymbols(ctx context.Context) ([]string, error)
	// PruneExpiredSignalEntries returns already-committed removals even when err != nil; the caller
	// must still emit their events.
	PruneExpiredSignalEntries(ctx context.Context) (repository.PruneResult, error)
	// RemoveDelistedFromSystemLists returns already-committed removals even when err != nil.
	RemoveDelistedFromSystemLists(ctx context.Context, symbols []string) ([]repository.DelistedRemoval, error)
}

// intConfig is the int config slice the watchlist caps and the quote deadline read (injectable in tests).
type intConfig interface {
	GetInt(key string, defaultVal int64) int64
}

// normalizeSymbols uppercases, trims, and de-duplicates a symbol list, dropping empties and
// preserving first-seen order.
func normalizeSymbols(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		u := strings.ToUpper(strings.TrimSpace(s))
		if u == "" {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

// normalizeBindings is the binding analog of normalizeSymbols: uppercase/trim symbol, drop empties,
// dedupe by symbol (first-seen wins, keeping its strategy_id), preserving first-seen order.
func normalizeBindings(in []*portfoliov1.WatchlistBinding) []*portfoliov1.WatchlistBinding {
	seen := make(map[string]struct{}, len(in))
	out := make([]*portfoliov1.WatchlistBinding, 0, len(in))
	for _, b := range in {
		sym := strings.ToUpper(strings.TrimSpace(b.GetSymbol()))
		if sym == "" {
			continue
		}
		if _, dup := seen[sym]; dup {
			continue
		}
		seen[sym] = struct{}{}
		out = append(out, &portfoliov1.WatchlistBinding{
			Symbol:     sym,
			StrategyId: strings.TrimSpace(b.GetStrategyId()),
			Source:     b.GetSource(), // preserve provenance so SIGNAL survives to insert
		})
	}
	return out
}

// requestBindings resolves the authoritative binding set: `bindings` takes precedence; an empty
// `bindings` falls back to legacy flat `symbols` mapped to unbound bindings (strategy_id="").
func requestBindings(bindings []*portfoliov1.WatchlistBinding, symbols []string, defaultStrategyID string) []*portfoliov1.WatchlistBinding {
	var out []*portfoliov1.WatchlistBinding
	if len(bindings) > 0 {
		out = normalizeBindings(bindings)
	} else {
		tmp := make([]*portfoliov1.WatchlistBinding, 0, len(symbols))
		for _, s := range symbols {
			tmp = append(tmp, &portfoliov1.WatchlistBinding{Symbol: s})
		}
		out = normalizeBindings(tmp)
	}
	// Single fill site — wraps BOTH branches so a flat-`symbols` add inherits the default too.
	return applyDefaultStrategy(out, defaultStrategyID)
}

// expiryIntentFor: provenance needs a system-managed list, exactly one SIGNAL binding, signal_id > 0
// and a set valid_until; a provenance-less add untracks its SIGNAL symbols (version-skew safety).
func expiryIntentFor(req *portfoliov1.AddWatchlistSymbolsRequest, existing *portfoliov1.Watchlist, add []*portfoliov1.WatchlistBinding) (repository.ExpiryIntent, error) {
	var signalSymbols []string
	for _, b := range add {
		if b.GetSource() == portfoliov1.WatchlistEntrySource_WATCHLIST_ENTRY_SOURCE_SIGNAL {
			signalSymbols = append(signalSymbols, b.GetSymbol())
		}
	}
	prov := req.GetSignalProvenance()
	if prov == nil {
		return repository.ExpiryIntent{UntrackSymbols: signalSymbols}, nil
	}
	switch {
	case !existing.GetSystemManaged():
		return repository.ExpiryIntent{}, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("signal_provenance is only accepted on a system-managed watchlist"))
	case len(add) != 1 || len(signalSymbols) != 1:
		return repository.ExpiryIntent{}, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("signal_provenance requires exactly one SIGNAL binding, got %d bindings (%d SIGNAL)", len(add), len(signalSymbols)))
	case prov.GetSignalId() <= 0:
		return repository.ExpiryIntent{}, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("signal_provenance.signal_id must be > 0"))
	case prov.GetValidUntil() == nil || prov.GetValidUntil().GetSeconds() <= 0:
		return repository.ExpiryIntent{}, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("signal_provenance.valid_until must be set"))
	}
	return repository.ExpiryIntent{
		Provenance: &repository.SignalProvenance{SignalID: prov.GetSignalId(), ValidUntil: prov.GetValidUntil().AsTime()},
		Symbol:     add[0].GetSymbol(),
	}, nil
}

// applyDefaultStrategy stamps the default strategy onto add-time bindings only when the default is
// non-empty, the binding is unbound, AND its source is NOT SIGNAL. Add-time only — never retroactive.
func applyDefaultStrategy(bindings []*portfoliov1.WatchlistBinding, defaultStrategyID string) []*portfoliov1.WatchlistBinding {
	if defaultStrategyID == "" {
		return bindings
	}
	for _, b := range bindings {
		if b.GetStrategyId() == "" && b.GetSource() != portfoliov1.WatchlistEntrySource_WATCHLIST_ENTRY_SOURCE_SIGNAL {
			b.StrategyId = defaultStrategyID
		}
	}
	return bindings
}

// bindingSymbols flattens bindings to their symbols (for cap counting / union math).
func bindingSymbols(bindings []*portfoliov1.WatchlistBinding) []string {
	out := make([]string, 0, len(bindings))
	for _, b := range bindings {
		out = append(out, b.GetSymbol())
	}
	return out
}

func (s *PortfolioService) maxWatchlistsPerUser() int {
	return int(s.wlCfg.GetInt("watchlist.max_per_user", defaultMaxWatchlistsPerUser))
}

func (s *PortfolioService) maxSymbolsPerList() int {
	return int(s.wlCfg.GetInt("watchlist.max_symbols_per_list", defaultMaxSymbolsPerList))
}

// requireUserID returns the caller's propagated user id or an InvalidArgument error.
func requireUserID(ctx context.Context) (string, error) {
	userID := middleware.FromContext(ctx).UserID
	if userID == "" {
		return "", connect.NewError(connect.CodeInvalidArgument, errors.New("missing user identity"))
	}
	return userID, nil
}

// loadOwned fetches a watchlist and enforces ownership: NotFound if absent, PermissionDenied if
// owned by someone else.
func (s *PortfolioService) loadOwned(ctx context.Context, userID, watchlistID string) (*portfoliov1.Watchlist, error) {
	if watchlistID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("watchlist_id required"))
	}
	wl, err := s.watchlists.GetByID(ctx, watchlistID)
	if err != nil {
		if errors.Is(err, repository.ErrWatchlistNotFound) {
			return nil, connect.NewError(connect.CodeNotFound, errors.New("watchlist not found"))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if wl.UserId != userID {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("watchlist not owned by caller"))
	}
	return wl, nil
}

// CreateWatchlist creates a new watchlist for the calling user.
func (s *PortfolioService) CreateWatchlist(ctx context.Context, req *portfoliov1.CreateWatchlistRequest) (*portfoliov1.CreateWatchlistResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetName()) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("name required"))
	}
	// Add-time default: the create-request default binds initial bare/MANUAL symbols.
	bindings := requestBindings(req.GetBindings(), req.GetSymbols(), req.GetDefaultStrategyId())
	bindings, refused := s.refuseUnservable(ctx, bindings)
	if len(bindings) > s.maxSymbolsPerList() {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("too many symbols: %d exceeds max %d", len(bindings), s.maxSymbolsPerList()))
	}
	count, err := s.watchlists.CountByUser(ctx, userID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if count >= s.maxWatchlistsPerUser() {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("watchlist limit reached: %d", s.maxWatchlistsPerUser()))
	}
	wl, err := s.watchlists.Create(ctx, userID, req.GetName(), req.GetDescription(), strings.TrimSpace(req.GetDefaultStrategyId()), bindings)
	if err != nil {
		return nil, classifyWatchlistWriteErr(err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.created", "watchlist:"+wl.WatchlistId, map[string]interface{}{
		"user_id": userID, "watchlist_id": wl.WatchlistId, "name": wl.Name,
	})
	s.decorateWatchlists(wl)
	return &portfoliov1.CreateWatchlistResponse{Watchlist: wl, RefusedSymbols: refused}, nil
}

// EnsureSignalWatchlist find-or-creates the caller's single system-managed signals watchlist.
// Ownership from x-user-id; idempotent and race-safe.
func (s *PortfolioService) EnsureSignalWatchlist(ctx context.Context, _ *portfoliov1.EnsureSignalWatchlistRequest) (*portfoliov1.EnsureSignalWatchlistResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	wl, err := s.watchlists.EnsureSystemManaged(ctx, userID, signalWatchlistDefaultName)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.decorateWatchlists(wl)
	return &portfoliov1.EnsureSignalWatchlistResponse{Watchlist: wl}, nil
}

// ListAllWatchlistSymbols returns the cross-user distinct union of watchlist symbols. Gated by the
// x-internal-caller allow-list (NOT the admin x-access-scope bit); no grant → PermissionDenied.
func (s *PortfolioService) ListAllWatchlistSymbols(ctx context.Context, _ *portfoliov1.ListAllWatchlistSymbolsRequest) (*portfoliov1.ListAllWatchlistSymbolsResponse, error) {
	if !hasInternalCallerAuthority(ctx, "ListAllWatchlistSymbols") {
		return nil, connect.NewError(connect.CodePermissionDenied,
			errors.New("cross-user watchlist enumeration is internal-caller-gated"))
	}
	syms, err := s.watchlists.ListAllSymbols(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	// The repo union stays unfiltered: the delisting tick sends it to marketdata.
	servable := make([]string, 0, len(syms))
	for _, sym := range syms {
		if s.delisted.lookup(sym) == nil {
			servable = append(servable, sym)
		}
	}
	return &portfoliov1.ListAllWatchlistSymbolsResponse{Symbols: servable}, nil
}

// GetWatchlist returns a single watchlist owned by the caller.
func (s *PortfolioService) GetWatchlist(ctx context.Context, req *portfoliov1.GetWatchlistRequest) (*portfoliov1.GetWatchlistResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	wl, err := s.loadOwned(ctx, userID, req.GetWatchlistId())
	if err != nil {
		return nil, err
	}
	s.decorateWatchlists(wl)
	return &portfoliov1.GetWatchlistResponse{Watchlist: wl}, nil
}

// ListWatchlists returns the caller's watchlists, paginated. A first page without a system-managed
// list idempotently ensures it, so this read can write; an ensure failure never fails the read.
func (s *PortfolioService) ListWatchlists(ctx context.Context, req *portfoliov1.ListWatchlistsRequest) (*portfoliov1.ListWatchlistsResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	pageSize := 0
	pageToken := ""
	if p := req.GetPage(); p != nil {
		pageSize = int(p.GetPageSize())
		pageToken = p.GetPageToken()
	}
	wls, next, err := s.watchlists.ListByUser(ctx, userID, pageSize, pageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if pageToken == "" && !slices.ContainsFunc(wls, (*portfoliov1.Watchlist).GetSystemManaged) {
		wls, next = s.ensureSignalListOnFirstPage(ctx, userID, pageSize, wls, next)
	}
	s.decorateWatchlists(wls...)
	return &portfoliov1.ListWatchlistsResponse{
		Watchlists: wls,
		Page:       &commonv1.PageResponse{NextPageToken: next},
	}, nil
}

// ensureSignalListOnFirstPage never returns an error: any failure logs a WARN and returns the
// original page, so a degraded write path cannot break the read.
func (s *PortfolioService) ensureSignalListOnFirstPage(ctx context.Context, userID string, pageSize int, wls []*portfoliov1.Watchlist, next string) ([]*portfoliov1.Watchlist, string) {
	ensured, err := s.watchlists.EnsureSystemManaged(ctx, userID, signalWatchlistDefaultName)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "ListWatchlists: ensure system watchlist failed; returning existing lists", "error", err)
		}
		return wls, next
	}
	// Go string order equals Postgres uuid order (pgx renders canonical lowercase text); compares
	// ids, never the token, so a later token fix cannot break it.
	if next != "" && len(wls) > 0 && ensured.GetWatchlistId() > wls[len(wls)-1].GetWatchlistId() {
		return wls, next
	}
	relisted, relistNext, err := s.watchlists.ListByUser(ctx, userID, pageSize, "")
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "ListWatchlists: re-list after ensure failed; returning first page", "error", err)
		}
		return wls, next
	}
	return relisted, relistNext
}

// watchlistMaskPaths is the closed allowlist of maskable UpdateWatchlist paths (scalar only —
// bindings excluded). repository.UpdatePartial keys column identifiers off this map (injection-safe).
var watchlistMaskPaths = map[string]bool{
	"name":                true,
	"description":         true,
	"default_strategy_id": true,
}

// UpdateWatchlist selects by update_mask PRESENCE: unset → legacy replace-all of name/description/
// bindings (default_strategy_id rejected); set → partial update of masked scalar paths only.
func (s *PortfolioService) UpdateWatchlist(ctx context.Context, req *portfoliov1.UpdateWatchlistRequest) (*portfoliov1.UpdateWatchlistResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.loadOwned(ctx, userID, req.GetWatchlistId()); err != nil {
		return nil, err
	}

	if mask := req.GetUpdateMask(); mask != nil {
		// ── Partial (field-mask) path ──────────────────────────────────────────────
		paths := mask.GetPaths()
		if len(paths) == 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("update_mask present but empty"))
		}
		var patch repository.WatchlistPatch
		for _, p := range paths {
			if !watchlistMaskPaths[p] {
				return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("unknown update_mask path: %q", p))
			}
			switch p {
			case "name":
				if strings.TrimSpace(req.GetName()) == "" {
					return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("name required"))
				}
				patch.SetName, patch.Name = true, req.GetName()
			case "description":
				patch.SetDescription, patch.Description = true, req.GetDescription()
			case "default_strategy_id":
				patch.SetDefaultStrategy, patch.DefaultStrategyID = true, strings.TrimSpace(req.GetDefaultStrategyId())
			}
		}
		wl, err := s.watchlists.UpdatePartial(ctx, req.GetWatchlistId(), patch)
		if err != nil {
			if errors.Is(err, repository.ErrWatchlistNotFound) {
				return nil, connect.NewError(connect.CodeNotFound, errors.New("watchlist not found"))
			}
			return nil, classifyWatchlistWriteErr(err)
		}
		s.emitEvent(ctx, "portfolio.watchlist.updated", "watchlist:"+wl.WatchlistId, map[string]interface{}{
			"user_id": userID, "watchlist_id": wl.WatchlistId,
		})
		s.decorateWatchlists(wl)
		return &portfoliov1.UpdateWatchlistResponse{Watchlist: wl}, nil
	}

	// ── Legacy replace-all path (no mask) ────────────────────────────────────────
	// default_strategy_id is not written here — fail loud rather than silently no-op.
	if strings.TrimSpace(req.GetDefaultStrategyId()) != "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("default_strategy_id requires update_mask"))
	}
	if strings.TrimSpace(req.GetName()) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("name required"))
	}
	// Replace-all opts out of the add-time default (pass "") — setting a default never retroactively rebinds.
	bindings := requestBindings(req.GetBindings(), req.GetSymbols(), "")
	bindings, refused := s.refuseUnservable(ctx, bindings)
	if len(bindings) > s.maxSymbolsPerList() {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("too many symbols: %d exceeds max %d", len(bindings), s.maxSymbolsPerList()))
	}
	wl, err := s.watchlists.Update(ctx, req.GetWatchlistId(), req.GetName(), req.GetDescription(), bindings)
	if err != nil {
		return nil, classifyWatchlistWriteErr(err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.updated", "watchlist:"+wl.WatchlistId, map[string]interface{}{
		"user_id": userID, "watchlist_id": wl.WatchlistId,
	})
	s.decorateWatchlists(wl)
	return &portfoliov1.UpdateWatchlistResponse{Watchlist: wl, RefusedSymbols: refused}, nil
}

// UpdateWatchlistBinding rebinds one symbol's strategy without a replace-all (feature 167, FR-1).
func (s *PortfolioService) UpdateWatchlistBinding(ctx context.Context, req *portfoliov1.UpdateWatchlistBindingRequest) (*portfoliov1.UpdateWatchlistBindingResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.loadOwned(ctx, userID, req.GetWatchlistId()); err != nil {
		return nil, err
	}
	// Normalize the request symbol to match stored (uppercased/trimmed) rows.
	symbol := strings.ToUpper(strings.TrimSpace(req.GetSymbol()))
	if symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol required"))
	}
	// strategy_id == "" passes through as a valid unbind.
	binding, updatedAt, err := s.watchlists.UpdateBinding(ctx, req.GetWatchlistId(), symbol, strings.TrimSpace(req.GetStrategyId()))
	if err != nil {
		if errors.Is(err, repository.ErrBindingNotFound) {
			return nil, connect.NewError(connect.CodeNotFound, errors.New("symbol not in watchlist")) // AC-3
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.updated", "watchlist:"+req.GetWatchlistId(), map[string]interface{}{
		"user_id": userID, "watchlist_id": req.GetWatchlistId(), "symbol": symbol,
	})
	s.decorateBindings(binding)
	return &portfoliov1.UpdateWatchlistBindingResponse{
		Binding:   binding,
		UpdatedAt: timestamppb.New(updatedAt),
	}, nil
}

// UpdateWatchlistBindings atomically assigns one strategy_id across a normalized+deduped symbol set.
// Any symbol absent → whole batch rolled back → NotFound; strategy_id == "" unbinds the set.
func (s *PortfolioService) UpdateWatchlistBindings(ctx context.Context, req *portfoliov1.UpdateWatchlistBindingsRequest) (*portfoliov1.UpdateWatchlistBindingsResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.loadOwned(ctx, userID, req.GetWatchlistId()); err != nil {
		return nil, err
	}
	symbols := normalizeSymbols(req.GetSymbols())
	if len(symbols) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbols required"))
	}
	// strategy_id == "" passes through as a valid bulk unbind.
	bindings, updatedAt, err := s.watchlists.UpdateBindings(ctx, req.GetWatchlistId(), symbols, strings.TrimSpace(req.GetStrategyId()))
	if err != nil {
		if errors.Is(err, repository.ErrBindingNotFound) {
			return nil, connect.NewError(connect.CodeNotFound, errors.New("one or more symbols not in watchlist")) // AC-4
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.updated", "watchlist:"+req.GetWatchlistId(), map[string]interface{}{
		"user_id": userID, "watchlist_id": req.GetWatchlistId(),
	})
	s.decorateBindings(bindings...)
	return &portfoliov1.UpdateWatchlistBindingsResponse{
		Bindings:  bindings,
		UpdatedAt: timestamppb.New(updatedAt),
	}, nil
}

// DeleteWatchlist hard-deletes a watchlist owned by the caller.
func (s *PortfolioService) DeleteWatchlist(ctx context.Context, req *portfoliov1.DeleteWatchlistRequest) (*portfoliov1.DeleteWatchlistResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	wl, err := s.loadOwned(ctx, userID, req.GetWatchlistId())
	if err != nil {
		return nil, err
	}
	// A system-managed watchlist is delete-protected — refused on resource state (FailedPrecondition),
	// not authorization.
	if wl.GetSystemManaged() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("cannot delete a system-managed watchlist"))
	}
	if err := s.watchlists.Delete(ctx, req.GetWatchlistId()); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.deleted", "watchlist:"+req.GetWatchlistId(), map[string]interface{}{
		"user_id": userID, "watchlist_id": req.GetWatchlistId(),
	})
	return &portfoliov1.DeleteWatchlistResponse{}, nil
}

// AddWatchlistSymbols adds symbols, enforcing the per-list cap on the resulting set.
func (s *PortfolioService) AddWatchlistSymbols(ctx context.Context, req *portfoliov1.AddWatchlistSymbolsRequest) (*portfoliov1.AddWatchlistSymbolsResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	existing, err := s.loadOwned(ctx, userID, req.GetWatchlistId())
	if err != nil {
		return nil, err
	}
	// Add-time default: a bare/MANUAL add inherits the watchlist's persisted default; SIGNAL-sourced
	// adds are skipped inside applyDefaultStrategy.
	add := requestBindings(req.GetBindings(), req.GetSymbols(), existing.GetDefaultStrategyId())
	// Validated before the cap check and any write: a rejected provenance stores nothing (AC-18).
	// Must run on the unfiltered add, before refuseUnservable, so filtering cannot make it pass.
	if _, err := expiryIntentFor(req, existing, add); err != nil {
		return nil, err
	}
	add, refused := s.refuseUnservable(ctx, add)
	if len(refused) > 0 && len(add) == 0 {
		s.decorateWatchlists(existing)
		return &portfoliov1.AddWatchlistSymbolsResponse{Watchlist: existing, RefusedSymbols: refused}, nil
	}
	intent, err := expiryIntentFor(req, existing, add)
	if err != nil {
		return nil, err
	}
	// Resulting count = union of current symbols + newly-added symbols (both normalized).
	resulting := normalizeSymbols(append(append([]string{}, existing.Symbols...), bindingSymbols(add)...)) //nolint:staticcheck // SA1019: deprecated symbols mirror intentionally retained for old clients (feature 097)
	if len(resulting) > s.maxSymbolsPerList() {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("too many symbols: %d exceeds max %d", len(resulting), s.maxSymbolsPerList()))
	}
	wl, err := s.watchlists.AddSymbols(ctx, req.GetWatchlistId(), add, intent)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.updated", "watchlist:"+wl.WatchlistId, map[string]interface{}{
		"user_id": userID, "watchlist_id": wl.WatchlistId,
	})
	s.decorateWatchlists(wl)
	return &portfoliov1.AddWatchlistSymbolsResponse{Watchlist: wl, RefusedSymbols: refused}, nil
}

// RemoveWatchlistSymbols removes symbols from a watchlist owned by the caller.
func (s *PortfolioService) RemoveWatchlistSymbols(ctx context.Context, req *portfoliov1.RemoveWatchlistSymbolsRequest) (*portfoliov1.RemoveWatchlistSymbolsResponse, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.loadOwned(ctx, userID, req.GetWatchlistId()); err != nil {
		return nil, err
	}
	wl, err := s.watchlists.RemoveSymbols(ctx, req.GetWatchlistId(), normalizeSymbols(req.GetSymbols()))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.emitEvent(ctx, "portfolio.watchlist.updated", "watchlist:"+wl.WatchlistId, map[string]interface{}{
		"user_id": userID, "watchlist_id": wl.WatchlistId,
	})
	s.decorateWatchlists(wl)
	return &portfoliov1.RemoveWatchlistSymbolsResponse{Watchlist: wl}, nil
}
