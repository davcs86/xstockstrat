package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/telemetry"
)

// TestRecordToProtoAccount_MapsHaltFields proves recordToProtoAccount (feature 030) now also
// maps the halt_source discriminator this feature (102) added.
func TestRecordToProtoAccount_MapsHaltFields(t *testing.T) {
	haltedAt := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)
	rec := &repository.BrokerAccountRecord{
		ID:         "acct-1",
		Halted:     true,
		HaltReason: "reconciliation mismatch",
		HaltSource: 2, // HALT_SOURCE_RECONCILIATION
		HaltedAt:   &haltedAt,
	}

	acct := recordToProtoAccount(rec, false)

	if !acct.Halted {
		t.Error("expected Halted = true")
	}
	if acct.HaltReason != "reconciliation mismatch" {
		t.Errorf("HaltReason = %q, want %q", acct.HaltReason, "reconciliation mismatch")
	}
	if acct.HaltSource != tradingv1.HaltSource_HALT_SOURCE_RECONCILIATION {
		t.Errorf("HaltSource = %v, want HALT_SOURCE_RECONCILIATION", acct.HaltSource)
	}
	if acct.HaltedAt == nil || !acct.HaltedAt.AsTime().Equal(haltedAt) {
		t.Errorf("HaltedAt = %v, want %v", acct.HaltedAt, haltedAt)
	}
}

// TestRecordToProtoAccount_UnhaltedLeavesHaltSourceUnspecified proves an unhalted record maps
// to the zero-value enum and a nil HaltedAt — never a fabricated zero-value Timestamp.
func TestRecordToProtoAccount_UnhaltedLeavesHaltSourceUnspecified(t *testing.T) {
	rec := &repository.BrokerAccountRecord{
		ID:         "acct-2",
		Halted:     false,
		HaltSource: 0,
	}

	acct := recordToProtoAccount(rec, false)

	if acct.Halted {
		t.Error("expected Halted = false")
	}
	if acct.HaltSource != tradingv1.HaltSource_HALT_SOURCE_UNSPECIFIED {
		t.Errorf("HaltSource = %v, want HALT_SOURCE_UNSPECIFIED", acct.HaltSource)
	}
	if acct.HaltedAt != nil {
		t.Errorf("HaltedAt = %v, want nil (nil-time must not convert to a zero-value Timestamp)", acct.HaltedAt)
	}
}

// ── Steps 17-18: reconcileTick classification / self-heal / ordinary halt ─────────────────

// fakeReconciliationBroker implements broker.Broker, overriding only ListOrders/GetPositions/
// IsPaper (the three this feature's poller calls) — every other method panics if called,
// mirroring fakeBroker's (030's) established convention in trading_bracket_test.go.
type fakeReconciliationBroker struct {
	listOrdersFn   func(ctx context.Context) ([]broker.BrokerOrder, error)
	getPositionsFn func(ctx context.Context) ([]broker.BrokerPosition, error)
	isPaper        bool
}

func (f *fakeReconciliationBroker) SubmitOrder(ctx context.Context, req broker.OrderRequest) (*broker.BrokerOrder, error) {
	panic("fakeReconciliationBroker.SubmitOrder not implemented")
}
func (f *fakeReconciliationBroker) CancelOrder(ctx context.Context, brokerOrderID string) error {
	panic("fakeReconciliationBroker.CancelOrder not implemented")
}
func (f *fakeReconciliationBroker) ReplaceOrder(ctx context.Context, brokerOrderID string, req broker.OrderRequest) (*broker.BrokerOrder, error) {
	panic("fakeReconciliationBroker.ReplaceOrder not implemented")
}
func (f *fakeReconciliationBroker) GetOrder(ctx context.Context, brokerOrderID string) (*broker.BrokerOrder, error) {
	panic("fakeReconciliationBroker.GetOrder not implemented")
}
func (f *fakeReconciliationBroker) SubmitBracketLegs(ctx context.Context, parentBrokerOrderID, parentClientOrderID string, legs broker.BracketLegsRequest) (*broker.BracketLegsResponse, error) {
	panic("fakeReconciliationBroker.SubmitBracketLegs not implemented")
}
func (f *fakeReconciliationBroker) ListOrders(ctx context.Context) ([]broker.BrokerOrder, error) {
	if f.listOrdersFn != nil {
		return f.listOrdersFn(ctx)
	}
	return nil, nil
}
func (f *fakeReconciliationBroker) GetPositions(ctx context.Context) ([]broker.BrokerPosition, error) {
	if f.getPositionsFn != nil {
		return f.getPositionsFn(ctx)
	}
	return nil, nil
}
func (f *fakeReconciliationBroker) GetAccount(ctx context.Context) (*broker.BrokerBalance, error) {
	panic("fakeReconciliationBroker.GetAccount not implemented")
}
func (f *fakeReconciliationBroker) IsPaper() bool                                 { return f.isPaper }
func (f *fakeReconciliationBroker) ValidateCredentials(ctx context.Context) error { return nil }

var _ broker.Broker = (*fakeReconciliationBroker)(nil)

// fakeReconciliationPortfolioClient implements portfoliov1.PortfolioServiceClient, overriding
// only ListPositions.
type fakeReconciliationPortfolioClient struct {
	portfoliov1.PortfolioServiceClient
	listPositionsFn func(ctx context.Context, req *portfoliov1.ListPositionsRequest, opts ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error)
}

func (f *fakeReconciliationPortfolioClient) ListPositions(ctx context.Context, req *portfoliov1.ListPositionsRequest, opts ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error) {
	if f.listPositionsFn != nil {
		return f.listPositionsFn(ctx, req, opts...)
	}
	return &portfoliov1.ListPositionsResponse{}, nil
}

// recordingLedgerClient captures every AppendEvent call — needed here (unlike 030's
// fakeLedgerClient, a pure no-op) because these tests assert on the emitted
// reconciliation.mismatch_found payload, not just that an emit occurred.
type recordingLedgerClient struct {
	ledgerv1.LedgerServiceClient
	mu            sync.Mutex
	events        []*ledgerv1.AppendEventRequest
	queryEventsFn func(ctx context.Context, req *ledgerv1.QueryEventsRequest) (*ledgerv1.QueryEventsResponse, error)
}

func (f *recordingLedgerClient) AppendEvent(_ context.Context, req *ledgerv1.AppendEventRequest, _ ...grpc.CallOption) (*ledgerv1.AppendEventResponse, error) {
	f.mu.Lock()
	f.events = append(f.events, req)
	f.mu.Unlock()
	return &ledgerv1.AppendEventResponse{}, nil
}

func (f *recordingLedgerClient) QueryEvents(ctx context.Context, req *ledgerv1.QueryEventsRequest, _ ...grpc.CallOption) (*ledgerv1.QueryEventsResponse, error) {
	if f.queryEventsFn != nil {
		return f.queryEventsFn(ctx, req)
	}
	return &ledgerv1.QueryEventsResponse{}, nil
}

func (f *recordingLedgerClient) eventTypes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	types := make([]string, len(f.events))
	for i, e := range f.events {
		types[i] = e.EventType
	}
	return types
}

func newTestReconciliationService(brokers map[string]brokerPoolEntry, portfolio portfoliov1.PortfolioServiceClient, ledger ledgerv1.LedgerServiceClient, notify notifyv1.NotifyServiceClient, accountRepo repository.AccountRepository) *TradingService {
	return newTestReconciliationServiceWithIntents(brokers, portfolio, ledger, notify, accountRepo, nil)
}

// newTestReconciliationServiceWithIntents is newTestReconciliationService plus an
// orderIntentRepo — split out rather than widening every existing call site, since only
// Step 22's FR-6 tests need an order-intent repo (resolveUnknownIntents no-ops on a nil one,
// so every other reconcileTick test is unaffected either way).
func newTestReconciliationServiceWithIntents(brokers map[string]brokerPoolEntry, portfolio portfoliov1.PortfolioServiceClient, ledger ledgerv1.LedgerServiceClient, notify notifyv1.NotifyServiceClient, accountRepo repository.AccountRepository, orderIntentRepo repository.OrderIntentRepository) *TradingService {
	return &TradingService{
		cfg:                     &config.Config{},
		cfgW:                    &config.Watcher{},
		platformCfgW:            &config.Watcher{},
		brokers:                 brokers,
		portfolio:               portfolio,
		ledger:                  ledger,
		notify:                  notify,
		accountRepo:             accountRepo,
		orderIntentRepo:         orderIntentRepo,
		reconcileOrderLookup:    &fakeBrokerOrderLookup{},
		reconcilePositionLookup: &fakePositionQtyLookup{},
		orders:                  make(map[string]*tradingv1.Order),
		credStatus:              make(map[string]int32),
		halted:                  make(map[string]bool),
		haltReasons:             make(map[string]string),
		haltedLastPolled:        make(map[string]time.Time),
		reconcileCandidates:     make(map[string]int),
	}
}

// fakeBrokerOrderLookup implements brokerOrderIDLookup for reconcileTick tests. By default it
// reports NOTHING as persisted (empty known set), which is the pre-DB-grounding behavior every
// existing unknown_broker_order test relies on (an unmatched broker order is genuinely foreign).
// Tests exercising the DB-grounding set `known` (broker order IDs the platform DOES have on record,
// e.g. a legitimate order the platform placed that has since gone terminal) or `err` (to prove the
// fail-safe skip on a lookup error).
type fakeBrokerOrderLookup struct {
	known map[string]bool
	err   error
}

func (f *fakeBrokerOrderLookup) KnownBrokerOrderIDs(ctx context.Context, accountID string, brokerOrderIDs []string) (map[string]bool, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]bool, len(brokerOrderIDs))
	for _, id := range brokerOrderIDs {
		if f.known[id] {
			out[id] = true
		}
	}
	return out, nil
}

var _ brokerOrderIDLookup = (*fakeBrokerOrderLookup)(nil)

// fakePositionQtyLookup implements positionQtyLookup for reconcileTick tests. By default it reports
// no platform fills (empty net), so a diverging broker position is treated as genuinely foreign —
// the pre-grounding behavior every existing position-side halt test relies on. Tests exercising the
// DB-grounding set `net` (the platform's own net filled qty per symbol) or `err` (fail-safe skip).
type fakePositionQtyLookup struct {
	net map[string]float64
	err error
}

func (f *fakePositionQtyLookup) NetFilledQtyBySymbol(ctx context.Context, accountID string, symbols []string) (map[string]float64, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]float64, len(symbols))
	for _, s := range symbols {
		if v, ok := f.net[s]; ok {
			out[s] = v
		}
	}
	return out, nil
}

var _ positionQtyLookup = (*fakePositionQtyLookup)(nil)

// noopAccountRepo satisfies repository.AccountRepository for tests that don't care about the
// halt write itself (only whether haltAccount was invoked, observed via notify/ledger).
type noopAccountRepo struct {
	repository.AccountRepository
}

func (noopAccountRepo) UpdateHaltStatus(ctx context.Context, id string, halted bool, reason string, haltedAt *time.Time, haltSource int32) error {
	return nil
}

// alertByCategory returns the one recorded alert of the given category; it fails the test unless exactly one exists.
func alertByCategory(t *testing.T, notify *fakeNotifyClient, category string) *notifyv1.EmitAlertRequest {
	t.Helper()
	notify.mu.Lock()
	defer notify.mu.Unlock()
	var found []*notifyv1.EmitAlertRequest
	for _, c := range notify.calls {
		if c.Category == category {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("recorded %d %q alerts, want exactly 1 (all calls: %v)", len(found), category, notify.calls)
	}
	return found[0]
}

func TestReconcileTick_UnknownBrokerOrder_DetectedRegardlessOfFillState(t *testing.T) {
	for _, status := range []string{"filled", "new"} {
		t.Run(status, func(t *testing.T) {
			fb := &fakeReconciliationBroker{
				listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
					return []broker.BrokerOrder{{BrokerOrderID: "bo-unknown", Status: status, FilledQty: 5}}, nil
				},
				isPaper: true,
			}
			ledger := &recordingLedgerClient{}
			svc := newTestReconciliationService(
				map[string]brokerPoolEntry{"acct-1": {client: fb, userID: "u-1", isPaper: true}},
				&fakeReconciliationPortfolioClient{}, ledger, &fakeNotifyClient{}, noopAccountRepo{},
			)

			// graceTicks=0 → 1+0=1 observation is enough to become a real finding immediately.
			svc.reconcileTick(context.Background(), 0, 10)

			found := false
			for _, e := range ledger.eventTypes() {
				if e == "reconciliation.mismatch_found" {
					found = true
				}
			}
			if !found {
				t.Errorf("expected a reconciliation.mismatch_found event for status %q, got %v", status, ledger.eventTypes())
			}
			notify := svc.notify.(*fakeNotifyClient)
			for _, category := range []string{"halt", "reconciliation"} {
				if got := alertByCategory(t, notify, category).TargetUserId; got != "u-1" {
					t.Errorf("%s alert TargetUserId = %q, want %q", category, got, "u-1")
				}
			}
		})
	}
}

// TestReconcileTick_TerminalPlatformOrder_AbsentFromMemory_NotFlaggedUnknown is the regression
// test for the observed production false halt: a legitimate order the platform itself placed that
// has since reached a terminal state (filled) and is no longer in the in-memory order map after a
// restart (LoadInflightOrders only hydrates NEW/PARTIALLY_FILLED). The broker still lists it
// (status=all), but trading.orders still has it — so the DB-grounded check must NOT flag it as
// unknown_broker_order and must NOT halt the account, no matter how many ticks observe it.
func TestReconcileTick_TerminalPlatformOrder_AbsentFromMemory_NotFlaggedUnknown(t *testing.T) {
	fb := &fakeReconciliationBroker{
		listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
			return []broker.BrokerOrder{{BrokerOrderID: "bo-platform-terminal", Status: "filled", FilledQty: 10}}, nil
		},
		isPaper: true,
	}
	ledger := &recordingLedgerClient{}
	notify := &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: fb, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, ledger, notify, noopAccountRepo{},
	)
	// The platform has this order on record in trading.orders — it is simply absent from the
	// in-memory map. This is exactly the distinction the DB lookup adds.
	svc.reconcileOrderLookup = &fakeBrokerOrderLookup{known: map[string]bool{"bo-platform-terminal": true}}

	// graceTicks=0 → any real finding would fire immediately; run several ticks to prove it never does.
	for i := 0; i < 3; i++ {
		svc.reconcileTick(context.Background(), 0, 10)
	}

	if svc.isAccountHalted("acct-1") {
		t.Fatal("account must NOT be halted for a platform-placed order the DB still knows about (the false-halt regression)")
	}
	for _, e := range ledger.eventTypes() {
		if e == "reconciliation.mismatch_found" {
			t.Fatalf("no reconciliation.mismatch_found expected for a DB-known order, got %v", ledger.eventTypes())
		}
	}
	notify.mu.Lock()
	alertCount := len(notify.calls)
	notify.mu.Unlock()
	if alertCount != 0 {
		t.Errorf("EmitAlert called %d times, want 0 (no false-halt/finding alert)", alertCount)
	}
}

// TestReconcileTick_UnknownOrderLookupError_SkipsClassification proves the fail-safe: a DB lookup
// error must never cause a false unknown_broker_order halt. The unknown-order classification is
// skipped for the account this tick (and re-evaluated next tick), so no finding and no halt.
func TestReconcileTick_UnknownOrderLookupError_SkipsClassification(t *testing.T) {
	fb := &fakeReconciliationBroker{
		listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
			return []broker.BrokerOrder{{BrokerOrderID: "bo-unknown", Status: "filled", FilledQty: 5}}, nil
		},
		isPaper: true,
	}
	ledger := &recordingLedgerClient{}
	notify := &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: fb, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, ledger, notify, noopAccountRepo{},
	)
	svc.reconcileOrderLookup = &fakeBrokerOrderLookup{err: errors.New("db unavailable")}

	svc.reconcileTick(context.Background(), 0, 10)

	if svc.isAccountHalted("acct-1") {
		t.Fatal("a DB lookup error must not halt the account (fail-safe skip)")
	}
	for _, e := range ledger.eventTypes() {
		if e == "reconciliation.mismatch_found" {
			t.Fatalf("no finding expected when the lookup errors, got %v", ledger.eventTypes())
		}
	}
}

// TestReconcileTick_UnknownBrokerOrder_AlreadyHaltedAccount_DoesNotRefire is a regression test
// for the observed production bug: a broker order the platform can never learn about (see
// LoadInflightOrders, which only hydrates NEW/PARTIALLY_FILLED orders) keeps showing up in every
// ListOrders call, so with no dedup, every tick re-emitted a ledger event, a CRITICAL alert, and
// an ERROR "account halted" log for an account already halted from the previous tick — forever.
// After the first tick halts the account, later ticks observing the exact same unknown order
// must be no-ops.
func TestReconcileTick_UnknownBrokerOrder_AlreadyHaltedAccount_DoesNotRefire(t *testing.T) {
	fb := &fakeReconciliationBroker{
		listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
			// Same broker order ID every tick — mirrors a pre-existing order the platform's
			// in-memory state never learns about.
			return []broker.BrokerOrder{{BrokerOrderID: "bo-perpetually-unknown", Status: "filled", FilledQty: 5}}, nil
		},
		isPaper: true,
	}
	ledger := &recordingLedgerClient{}
	notify := &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: fb, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, ledger, notify, noopAccountRepo{},
	)

	// graceTicks=0 → every tick's first observation is immediately a real finding.
	for i := 0; i < 3; i++ {
		svc.reconcileTick(context.Background(), 0, 10)
	}

	if !svc.isAccountHalted("acct-1") {
		t.Fatal("expected the account to be halted after the first tick")
	}
	mismatchCount := 0
	for _, e := range ledger.eventTypes() {
		if e == "reconciliation.mismatch_found" {
			mismatchCount++
		}
	}
	if mismatchCount != 1 {
		t.Errorf("reconciliation.mismatch_found emitted %d times across 3 ticks, want exactly 1 (no re-fire for an already-halted account)", mismatchCount)
	}
	notify.mu.Lock()
	alertCount := len(notify.calls)
	notify.mu.Unlock()
	// The first tick's halt legitimately fires two distinct alerts — haltAccount's own
	// "Account halted" CRITICAL alert, plus emitReconciliationFinding's "Broker state
	// mismatch" CRITICAL alert — but neither must repeat on the 2nd/3rd tick.
	if alertCount != 2 {
		t.Errorf("EmitAlert called %d times across 3 ticks, want exactly 2 (both from the first tick only)", alertCount)
	}
}

// TestReconcileTick_HaltedAccount_SkipsListOrdersWithinCooldown proves reconcileTick itself
// (not just the finding/alert layer) stops calling the broker for an already-halted account
// once shouldPollHaltedAccount's cooldown is active — the default
// trading.reconciliation.halted_poll_interval_ms (5 min) means the 2nd tick, run immediately
// after the 1st halts the account, must not poll again.
func TestReconcileTick_HaltedAccount_SkipsListOrdersWithinCooldown(t *testing.T) {
	var listOrdersCalls int
	fb := &fakeReconciliationBroker{
		listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
			listOrdersCalls++
			return []broker.BrokerOrder{{BrokerOrderID: "bo-unknown", Status: "filled", FilledQty: 5}}, nil
		},
		isPaper: true,
	}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: fb, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)

	svc.reconcileTick(context.Background(), 0, 10) // halts the account
	svc.reconcileTick(context.Background(), 0, 10) // run immediately after — still in cooldown

	if !svc.isAccountHalted("acct-1") {
		t.Fatal("expected the account to be halted after the first tick")
	}
	if listOrdersCalls != 1 {
		t.Errorf("ListOrders called %d times across 2 ticks, want exactly 1 (2nd tick must skip a halted account within the cooldown)", listOrdersCalls)
	}
}

// TestReconcileTick_HaltedAccount_PollsAgainAfterCooldownElapses proves the cooldown is a
// throttle, not a permanent stop — once halted_poll_interval_ms has elapsed, the poller must
// resume observing the account (e.g. to eventually notice a manual broker-dashboard order).
func TestReconcileTick_HaltedAccount_PollsAgainAfterCooldownElapses(t *testing.T) {
	var listOrdersCalls int
	fb := &fakeReconciliationBroker{
		listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
			listOrdersCalls++
			return []broker.BrokerOrder{{BrokerOrderID: "bo-unknown", Status: "filled", FilledQty: 5}}, nil
		},
		isPaper: true,
	}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: fb, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)

	svc.reconcileTick(context.Background(), 0, 10) // halts the account, 1st poll
	if listOrdersCalls != 1 {
		t.Fatalf("ListOrders called %d times after the halting tick, want 1", listOrdersCalls)
	}

	// Backdate the last-polled timestamp past the default 300000ms (5 min) cooldown —
	// simulates real time elapsing without a real sleep in the test.
	svc.haltedMu.Lock()
	svc.haltedLastPolled["acct-1"] = time.Now().Add(-6 * time.Minute)
	svc.haltedMu.Unlock()

	svc.reconcileTick(context.Background(), 0, 10)

	if listOrdersCalls != 2 {
		t.Errorf("ListOrders called %d times after the cooldown elapsed, want 2 (poller must resume)", listOrdersCalls)
	}
}

// TestShouldPollHaltedAccount_ThrottlesAndRecovers unit-tests the throttle helper directly,
// including the intervalMs<=0 "always poll" edge case (mirrors interval_ms's own convention
// elsewhere in this poller) that reconcileTick's use of the live-read default can't easily
// exercise (config.Watcher has no exported snapshot setter to inject 0 through).
func TestShouldPollHaltedAccount_ThrottlesAndRecovers(t *testing.T) {
	svc := &TradingService{halted: map[string]bool{}, haltedLastPolled: map[string]time.Time{}}

	if !svc.shouldPollHaltedAccount("acct-1", 300000) {
		t.Error("expected the first observation to poll")
	}
	if svc.shouldPollHaltedAccount("acct-1", 300000) {
		t.Error("expected an immediate re-check to be throttled")
	}

	svc.haltedMu.Lock()
	svc.haltedLastPolled["acct-1"] = time.Now().Add(-time.Hour)
	svc.haltedMu.Unlock()
	if !svc.shouldPollHaltedAccount("acct-1", 300000) {
		t.Error("expected a poll once the interval has elapsed")
	}

	if !svc.shouldPollHaltedAccount("acct-2", 0) {
		t.Error("expected intervalMs<=0 to always poll (1st call)")
	}
	if !svc.shouldPollHaltedAccount("acct-2", 0) {
		t.Error("expected intervalMs<=0 to always poll (2nd call, no throttling)")
	}
}

// TestHaltedAndAdoptionThrottles_Independent: an adoption list does not consume the halted
// reconcile slot, and a reconcile poll does not consume the adoption slot (feature 311, R-40).
func TestHaltedAndAdoptionThrottles_Independent(t *testing.T) {
	for _, order := range []string{"adoption first", "reconcile first"} {
		t.Run(order, func(t *testing.T) {
			var listOrdersCalls int
			fb := &fakeReconciliationBroker{listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				listOrdersCalls++
				return []broker.BrokerOrder{}, nil
			}, isPaper: true}
			svc := newTestReconciliationService(
				map[string]brokerPoolEntry{adoptAcct: {client: fb, brokerType: ibkrType, userID: legUser, isPaper: true}},
				&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
			)
			repo := &fakeBracketRepo{}
			seedCandidate(repo, adoptAcct, "ord-1", bracketStatusActive, "leg-s1")
			svc.bracketRepo = repo
			svc.halted[adoptAcct] = true
			clk := &adoptClock{t: time.Now()}
			svc.now = clk.now

			adopt := func() { svc.pollFills(context.Background()) }
			reconcile := func() { svc.reconcileTick(context.Background(), 0, 10) }
			first, second := adopt, reconcile
			if order == "reconcile first" {
				first, second = reconcile, adopt
			}
			first()
			second()

			if listOrdersCalls != 2 {
				t.Errorf("ListOrders = %d, want 2 (each throttle allows its own first poll)", listOrdersCalls)
			}
		})
	}
}

func TestReconcileTick_PartialFillWithinGraceWindow_NoFindingNoHalt(t *testing.T) {
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return []broker.BrokerOrder{{BrokerOrderID: "bo-1", Status: "partially_filled", FilledQty: 5}}, nil
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)
	svc.orders["order-1"] = &tradingv1.Order{
		OrderId: "order-1", AccountId: "acct-1", BrokerOrderId: "bo-1",
		Status: tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, Qty: 10, FilledQty: 3,
	}

	ledger := svc.ledger.(*recordingLedgerClient)
	notify := svc.notify.(*fakeNotifyClient)

	// graceTicks=1 → needs 2 observations; this is the first, so it must not fire yet.
	svc.reconcileTick(context.Background(), 1, 10)

	if len(ledger.eventTypes()) != 0 {
		t.Errorf("expected zero ledger emits within the grace window, got %v", ledger.eventTypes())
	}
	if len(notify.calls) != 0 {
		t.Errorf("expected zero alerts within the grace window, got %d", len(notify.calls))
	}
	if svc.isAccountHalted("acct-1") {
		t.Error("expected the account to remain unhalted within the grace window")
	}
}

func TestReconcileTick_QuantityDiscrepancy_PastGraceWindow_HaltsAndEmits(t *testing.T) {
	notify := &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return []broker.BrokerOrder{{BrokerOrderID: "bo-1", Status: "partially_filled", FilledQty: 5}}, nil
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, notify, noopAccountRepo{},
	)
	svc.orders["order-1"] = &tradingv1.Order{
		OrderId: "order-1", AccountId: "acct-1", BrokerOrderId: "bo-1",
		Status: tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, Qty: 10, FilledQty: 3,
	}

	// 1 + graceTicks(1) = 2 consecutive observations of the same disagreement.
	svc.reconcileTick(context.Background(), 1, 10)
	svc.reconcileTick(context.Background(), 1, 10)

	ledger := svc.ledger.(*recordingLedgerClient)
	foundMismatch := false
	for _, e := range ledger.events {
		if e.EventType == "reconciliation.mismatch_found" {
			foundMismatch = true
			cls := e.Payload.Fields["mismatch_class"].GetStringValue()
			if cls != mismatchClassQuantityDiscrepancy {
				t.Errorf("mismatch_class = %q, want %q", cls, mismatchClassQuantityDiscrepancy)
			}
		}
	}
	if !foundMismatch {
		t.Fatalf("expected a reconciliation.mismatch_found event, got %v", ledger.eventTypes())
	}
	if !svc.isAccountHalted("acct-1") {
		t.Error("expected the account to be halted after the grace window passed")
	}
	assertOwnerTargetedFindingAlerts(t, notify, "u-1")
}

// assertOwnerTargetedFindingAlerts pins the accepted double push: exactly the halt and the
// reconciliation alert, both CRITICAL and both targeted at owner.
func assertOwnerTargetedFindingAlerts(t *testing.T, notify *fakeNotifyClient, owner string) {
	t.Helper()
	notify.mu.Lock()
	n := len(notify.calls)
	notify.mu.Unlock()
	if n != 2 {
		t.Fatalf("EmitAlert called %d times, want 2 (halt + reconciliation)", n)
	}
	for _, category := range []string{"halt", "reconciliation"} {
		a := alertByCategory(t, notify, category)
		if a.Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL {
			t.Errorf("%s alert severity = %v, want CRITICAL", category, a.Severity)
		}
		if a.TargetUserId != owner {
			t.Errorf("%s alert TargetUserId = %q, want %q", category, a.TargetUserId, owner)
		}
	}
}

func TestReconcileTick_MissingBrokerOrder_HaltsAndEmits(t *testing.T) {
	notify := &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return nil, nil // broker reports no orders at all
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, notify, noopAccountRepo{},
	)
	svc.orders["order-1"] = &tradingv1.Order{
		OrderId: "order-1", AccountId: "acct-1", BrokerOrderId: "bo-missing",
		Status: tradingv1.OrderStatus_ORDER_STATUS_NEW, Qty: 10, FilledQty: 0,
	}

	svc.reconcileTick(context.Background(), 0, 10)

	ledger := svc.ledger.(*recordingLedgerClient)
	found := false
	for _, e := range ledger.events {
		if e.EventType == "reconciliation.mismatch_found" &&
			e.Payload.Fields["mismatch_class"].GetStringValue() == mismatchClassMissingBrokerOrder {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a missing_broker_order finding, got %v", ledger.eventTypes())
	}
	if !svc.isAccountHalted("acct-1") {
		t.Error("expected the account to be halted")
	}
	assertOwnerTargetedFindingAlerts(t, notify, "u-1")
}

// TestReconcileTick_EmptyOwner_WarnsAndAlertsUntargeted: an empty pool owner blocks nothing
// (feature-206 @AC-2) — the halt, the event and both alerts still fire, untargeted, with a WARN.
func TestReconcileTick_EmptyOwner_WarnsAndAlertsUntargeted(t *testing.T) {
	logs := captureLogs(t)
	notify := &fakeNotifyClient{}
	ledger := &recordingLedgerClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return nil, nil
			},
			isPaper: true,
		}, userID: "", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, ledger, notify, noopAccountRepo{},
	)
	svc.orders["order-1"] = &tradingv1.Order{
		OrderId: "order-1", AccountId: "acct-1", BrokerOrderId: "bo-missing",
		Status: tradingv1.OrderStatus_ORDER_STATUS_NEW, Qty: 10, FilledQty: 0,
	}

	svc.reconcileTick(context.Background(), 0, 10)

	if !svc.isAccountHalted("acct-1") {
		t.Error("expected the account to be halted despite the empty owner")
	}
	mismatches := 0
	for _, e := range ledger.eventTypes() {
		if e == "reconciliation.mismatch_found" {
			mismatches++
		}
	}
	if mismatches != 1 {
		t.Errorf("reconciliation.mismatch_found events = %d, want 1", mismatches)
	}
	for _, category := range []string{"halt", "reconciliation"} {
		if got := alertByCategory(t, notify, category).TargetUserId; got != "" {
			t.Errorf("%s alert TargetUserId = %q, want untargeted", category, got)
		}
	}
	warned := map[string]bool{}
	for _, r := range logs() {
		if r["level"] == "WARN" && r["msg"] == "alert owner unresolved" && r["account_id"] == "acct-1" {
			if kind, ok := r["alert_kind"].(string); ok {
				warned[kind] = true
			}
		}
	}
	for _, kind := range []string{"halt", "reconciliation"} {
		if !warned[kind] {
			t.Errorf("missing WARN \"alert owner unresolved\" for alert_kind %q (got %v)", kind, warned)
		}
	}
}

func TestReconcileTick_PositionQuantityDiscrepancy_CaughtViaPositionSide(t *testing.T) {
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) { return nil, nil },
			getPositionsFn: func(ctx context.Context) ([]broker.BrokerPosition, error) {
				return []broker.BrokerPosition{{Symbol: "AAPL", Quantity: 10}}, nil
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{
			listPositionsFn: func(ctx context.Context, req *portfoliov1.ListPositionsRequest, opts ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error) {
				// Platform believes the position is flat (0) — the FILLED order that opened
				// it already dropped out of the order-side loop.
				return &portfoliov1.ListPositionsResponse{Positions: []*portfoliov1.Position{}}, nil
			},
		},
		&recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)

	svc.reconcileTick(context.Background(), 0, 10)

	ledger := svc.ledger.(*recordingLedgerClient)
	found := false
	for _, e := range ledger.events {
		if e.EventType == "reconciliation.mismatch_found" &&
			e.Payload.Fields["order_id"].GetStringValue() == "AAPL" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a position-side quantity_discrepancy finding for AAPL, got %v", ledger.eventTypes())
	}
	notify := svc.notify.(*fakeNotifyClient)
	for _, category := range []string{"halt", "reconciliation"} {
		if got := alertByCategory(t, notify, category).TargetUserId; got != "u-1" {
			t.Errorf("%s alert TargetUserId = %q, want %q", category, got, "u-1")
		}
	}
}

// TestReconcileTick_PositionQuantityDiscrepancy_ExplainedByPlatformOrders_NoHalt is the regression
// test for the feature-206 false halt: the broker holds AMAT=10 from the platform's OWN filled order,
// but the portfolio projection transiently reports 0 (fill→ledger→portfolio lag, or an empty
// position-sync that deleted the row). The trading.orders net-filled-qty grounding shows the platform
// itself placed fills summing to 10, so the broker position is fully explained — no finding, no halt.
func TestReconcileTick_PositionQuantityDiscrepancy_ExplainedByPlatformOrders_NoHalt(t *testing.T) {
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) { return nil, nil },
			getPositionsFn: func(ctx context.Context) ([]broker.BrokerPosition, error) {
				return []broker.BrokerPosition{{Symbol: "AMAT", Quantity: 10}}, nil
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{
			listPositionsFn: func(ctx context.Context, req *portfoliov1.ListPositionsRequest, opts ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error) {
				// Projection lagging/zeroed — reports flat while the broker holds 10.
				return &portfoliov1.ListPositionsResponse{Positions: []*portfoliov1.Position{}}, nil
			},
		},
		&recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)
	// The platform's own filled orders for AMAT net to 10 — the broker position is fully explained.
	svc.reconcilePositionLookup = &fakePositionQtyLookup{net: map[string]float64{"AMAT": 10}}

	// graceTicks=0 → any genuine finding would fire immediately; run several ticks to prove it never does.
	for i := 0; i < 3; i++ {
		svc.reconcileTick(context.Background(), 0, 10)
	}

	if svc.isAccountHalted("acct-1") {
		t.Fatal("account must NOT be halted when the platform's own fills explain the broker position (the false-halt regression)")
	}
	ledger := svc.ledger.(*recordingLedgerClient)
	for _, e := range ledger.eventTypes() {
		if e == "reconciliation.mismatch_found" {
			t.Fatalf("no reconciliation.mismatch_found expected for a platform-explained position, got %v", ledger.eventTypes())
		}
	}
}

// TestReconcileTick_PositionNetLookupError_SkipsHalt proves the fail-safe: a net-filled-qty DB lookup
// error must never cause a false position-side halt. The position check is skipped for the account
// this tick (re-evaluated next tick), so no finding and no halt — mirroring the order-side fail-safe.
func TestReconcileTick_PositionNetLookupError_SkipsHalt(t *testing.T) {
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) { return nil, nil },
			getPositionsFn: func(ctx context.Context) ([]broker.BrokerPosition, error) {
				return []broker.BrokerPosition{{Symbol: "AMAT", Quantity: 10}}, nil
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, // portfolio reports flat (0) for AMAT
		&recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)
	svc.reconcilePositionLookup = &fakePositionQtyLookup{err: errors.New("db unavailable")}

	svc.reconcileTick(context.Background(), 0, 10)

	if svc.isAccountHalted("acct-1") {
		t.Fatal("a net-filled-qty lookup error must not halt the account (fail-safe skip)")
	}
	ledger := svc.ledger.(*recordingLedgerClient)
	for _, e := range ledger.eventTypes() {
		if e == "reconciliation.mismatch_found" {
			t.Fatalf("no finding expected when the net-qty lookup errors, got %v", ledger.eventTypes())
		}
	}
}

func TestReconcileTick_ListOrdersError_SkipsAccount(t *testing.T) {
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return nil, context.DeadlineExceeded
			},
			isPaper: true,
		}, userID: "u-1", isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{},
	)

	svc.reconcileTick(context.Background(), 0, 10)

	ledger := svc.ledger.(*recordingLedgerClient)
	if len(ledger.events) != 0 {
		t.Errorf("expected no ledger events for a ListOrders error, got %v", ledger.eventTypes())
	}
}

// ── Step 22: FR-6 — resolve 101's UNKNOWN order intents ────────────────────────────────────

// fakeReconciliationOrderIntentRepo implements repository.OrderIntentRepository, overriding only
// ListUnknownForAccount / ResolveUnknownIntent (the two Step 21 calls) — every other method
// panics if called, mirroring this file's established fake convention.
type fakeReconciliationOrderIntentRepo struct {
	listUnknownFn       func(ctx context.Context, brokerAccountID string) ([]*repository.OrderIntentRecord, error)
	resolveUnknownFn    func(ctx context.Context, intentID string, newState int16, response []byte) (bool, error)
	mu                  sync.Mutex
	resolveUnknownCalls []int16
}

func (f *fakeReconciliationOrderIntentRepo) InsertIntent(ctx context.Context, rec *repository.OrderIntentRecord) (bool, error) {
	panic("fakeReconciliationOrderIntentRepo.InsertIntent not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) GetIntentByID(ctx context.Context, intentID string) (*repository.OrderIntentRecord, error) {
	panic("fakeReconciliationOrderIntentRepo.GetIntentByID not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) ReclaimOrphanIntent(ctx context.Context, intentID string, staleBefore time.Time) (bool, *repository.OrderIntentRecord, error) {
	panic("fakeReconciliationOrderIntentRepo.ReclaimOrphanIntent not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) FinalizeIntent(ctx context.Context, intentID, orderID string, state int16, response []byte) error {
	panic("fakeReconciliationOrderIntentRepo.FinalizeIntent not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) ReopenFinishedIntent(ctx context.Context, seen *repository.OrderIntentRecord, orderID string) (bool, error) {
	panic("fakeReconciliationOrderIntentRepo.ReopenFinishedIntent not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) SweepStalePending(ctx context.Context, staleBefore time.Time, limit int) ([]*repository.OrderIntentRecord, error) {
	panic("fakeReconciliationOrderIntentRepo.SweepStalePending not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) ReleasePendingIntent(ctx context.Context, intentID string) (bool, error) {
	panic("fakeReconciliationOrderIntentRepo.ReleasePendingIntent not implemented")
}
func (f *fakeReconciliationOrderIntentRepo) ListUnknownForAccount(ctx context.Context, brokerAccountID string) ([]*repository.OrderIntentRecord, error) {
	if f.listUnknownFn != nil {
		return f.listUnknownFn(ctx, brokerAccountID)
	}
	return nil, nil
}
func (f *fakeReconciliationOrderIntentRepo) ResolveUnknownIntent(ctx context.Context, intentID string, newState int16, response []byte) (bool, error) {
	f.mu.Lock()
	f.resolveUnknownCalls = append(f.resolveUnknownCalls, newState)
	f.mu.Unlock()
	if f.resolveUnknownFn != nil {
		return f.resolveUnknownFn(ctx, intentID, newState, response)
	}
	return true, nil
}

var _ repository.OrderIntentRepository = (*fakeReconciliationOrderIntentRepo)(nil)

func TestReconcileTick_UnknownIntent_ResolvedViaLateResponseConflictEvent(t *testing.T) {
	payload, err := structpb.NewStruct(map[string]interface{}{"outcome": "completed"})
	if err != nil {
		t.Fatalf("build payload: %v", err)
	}
	ledger := &recordingLedgerClient{
		queryEventsFn: func(ctx context.Context, req *ledgerv1.QueryEventsRequest) (*ledgerv1.QueryEventsResponse, error) {
			if req.EventType == "order_intent.late_response_conflict" {
				return &ledgerv1.QueryEventsResponse{Events: []*ledgerv1.LedgerEvent{{Payload: payload}}}, nil
			}
			return &ledgerv1.QueryEventsResponse{}, nil
		},
	}
	intents := &fakeReconciliationOrderIntentRepo{
		listUnknownFn: func(ctx context.Context, brokerAccountID string) ([]*repository.OrderIntentRecord, error) {
			return []*repository.OrderIntentRecord{{IntentID: "intent-1", OrderID: "order-1"}}, nil
		},
	}
	svc := newTestReconciliationServiceWithIntents(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{isPaper: true}, userID: "u-1", brokerType: 1, isPaper: true}},
		&fakeReconciliationPortfolioClient{}, ledger, &fakeNotifyClient{}, noopAccountRepo{}, intents,
	)

	svc.reconcileTick(context.Background(), 0, 10)

	if len(intents.resolveUnknownCalls) != 1 || intents.resolveUnknownCalls[0] != repository.IntentStateCompleted {
		t.Fatalf("expected exactly 1 ResolveUnknownIntent(Completed) call, got %v", intents.resolveUnknownCalls)
	}
	found := false
	for _, e := range ledger.eventTypes() {
		if e == "order_intent.resolved_by_reconciliation" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected an order_intent.resolved_by_reconciliation event, got %v", ledger.eventTypes())
	}
}

func TestReconcileTick_UnknownIntent_ResolvedViaAlpacaListOrdersFallback(t *testing.T) {
	intentID := "intent-2"
	intents := &fakeReconciliationOrderIntentRepo{
		listUnknownFn: func(ctx context.Context, brokerAccountID string) ([]*repository.OrderIntentRecord, error) {
			return []*repository.OrderIntentRecord{{IntentID: intentID, OrderID: "order-2"}}, nil
		},
	}
	svc := newTestReconciliationServiceWithIntents(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return []broker.BrokerOrder{{
					BrokerOrderID: "bo-2", ClientOrderID: broker.DeriveBrokerClientOrderID(intentID), Status: "filled",
				}}, nil
			},
			isPaper: true,
		}, userID: "u-1", brokerType: 1, isPaper: true}}, // 1 = BROKER_TYPE_ALPACA
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{}, intents,
	)

	svc.repo = repository.NewTradingRepoWithDB(execOnlyDB{})
	svc.orders["order-2"] = &tradingv1.Order{OrderId: "order-2", AccountId: "acct-1", BrokerOrderId: "bo-2"}

	svc.reconcileTick(context.Background(), 0, 10)

	if len(intents.resolveUnknownCalls) != 1 || intents.resolveUnknownCalls[0] != repository.IntentStateCompleted {
		t.Fatalf("expected exactly 1 ResolveUnknownIntent(Completed) call via the Alpaca fallback, got %v", intents.resolveUnknownCalls)
	}
}

func TestReconcileTick_UnknownIntent_IBKR_NeverUsesFallback(t *testing.T) {
	intentID := "intent-3"
	intents := &fakeReconciliationOrderIntentRepo{
		listUnknownFn: func(ctx context.Context, brokerAccountID string) ([]*repository.OrderIntentRecord, error) {
			return []*repository.OrderIntentRecord{{IntentID: intentID, OrderID: "order-3"}}, nil
		},
	}
	svc := newTestReconciliationServiceWithIntents(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				// An IBKR ListOrders result never carries a ClientOrderID (Steps 9/11) —
				// even if one happened to match, IBKR must never resolve via this path.
				return []broker.BrokerOrder{{BrokerOrderID: "bo-3", ClientOrderID: "", Status: "filled"}}, nil
			},
			isPaper: true,
		}, userID: "u-1", brokerType: 2, isPaper: true}}, // 2 = BROKER_TYPE_IBKR
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{}, intents,
	)

	svc.reconcileTick(context.Background(), 0, 10)

	if len(intents.resolveUnknownCalls) != 0 {
		t.Errorf("expected zero ResolveUnknownIntent calls for an IBKR account, got %v", intents.resolveUnknownCalls)
	}
}

func TestReconcileTick_UnknownIntent_GenuinelyInconclusive_NoWrite(t *testing.T) {
	intents := &fakeReconciliationOrderIntentRepo{
		listUnknownFn: func(ctx context.Context, brokerAccountID string) ([]*repository.OrderIntentRecord, error) {
			return []*repository.OrderIntentRecord{{IntentID: "intent-4", OrderID: "order-4"}}, nil
		},
	}
	svc := newTestReconciliationServiceWithIntents(
		map[string]brokerPoolEntry{"acct-1": {client: &fakeReconciliationBroker{
			listOrdersFn: func(ctx context.Context) ([]broker.BrokerOrder, error) {
				return nil, nil // no ledger event, no matching ListOrders entry
			},
			isPaper: true,
		}, userID: "u-1", brokerType: 1, isPaper: true}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, &fakeNotifyClient{}, noopAccountRepo{}, intents,
	)

	svc.reconcileTick(context.Background(), 0, 10)

	if len(intents.resolveUnknownCalls) != 0 {
		t.Errorf("expected zero writes for a genuinely inconclusive intent, got %v", intents.resolveUnknownCalls)
	}
}

// ── Feature 358: drain portfolio ListPositions fail-closed ─────────────────────────────────
// Never run these in parallel: the counter-asserting tests swap the process-global MeterProvider.

const (
	reconcile358Owner      = "user-358-owner"
	reconcile358SkipMetric = "trading.reconciliation.position_check_skipped"
	reconcile358CallCap    = 100
)

// reconcile358BrokerPositions is the broker truth: SYM001..SYM501, qty 10 each.
func reconcile358BrokerPositions() []broker.BrokerPosition {
	out := make([]broker.BrokerPosition, 0, 501)
	for n := 1; n <= 501; n++ {
		out = append(out, broker.BrokerPosition{Symbol: fmt.Sprintf("SYM%03d", n), Quantity: 10})
	}
	return out
}

type reconcile358Call struct {
	token     string
	pageSize  int32
	accountID string
	mode      commonv1.TradingMode
	userID    string
	deadline  time.Time
}

// reconcile358Pager serves page 1 (SYM001..SYM500, next "p2") and page "p2" by token.
type reconcile358Pager struct {
	mu    sync.Mutex
	log   []reconcile358Call
	calls int

	page2Positions  []*portfoliov1.Position
	page2Next       string
	page2Err        error
	page1Sleep      time.Duration
	page2BlockOnCtx bool
	ignoreToken     bool
}

func newReconcile358Pager() *reconcile358Pager {
	return &reconcile358Pager{page2Positions: []*portfoliov1.Position{{Symbol: "SYM501", Qty: 10}}}
}

func (p *reconcile358Pager) listPositions(ctx context.Context, req *portfoliov1.ListPositionsRequest, _ ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error) {
	call := reconcile358Call{
		token: req.GetPage().GetPageToken(), pageSize: req.GetPage().GetPageSize(),
		accountID: req.GetAccountId(), mode: req.GetTradingMode(),
	}
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if v := md.Get("x-user-id"); len(v) > 0 {
			call.userID = v[0]
		}
	}
	call.deadline, _ = ctx.Deadline()
	p.mu.Lock()
	p.calls++
	n := p.calls
	p.log = append(p.log, call)
	p.mu.Unlock()
	if n > reconcile358CallCap {
		return nil, grpcstatus.Error(codes.ResourceExhausted, "paging fake call cap exceeded")
	}
	token := call.token
	if p.ignoreToken {
		token = ""
	}
	switch token {
	case "":
		time.Sleep(p.page1Sleep) // never observes ctx, so a page-1 overrun cannot hide page 2
		page := make([]*portfoliov1.Position, 0, 500)
		for i := 1; i <= 500; i++ {
			page = append(page, &portfoliov1.Position{Symbol: fmt.Sprintf("SYM%03d", i), Qty: 10})
		}
		return &portfoliov1.ListPositionsResponse{Positions: page, Page: &commonv1.PageResponse{NextPageToken: "p2"}}, nil
	case "p2":
		if p.page2BlockOnCtx {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		if p.page2Err != nil {
			return nil, p.page2Err
		}
		return &portfoliov1.ListPositionsResponse{Positions: p.page2Positions, Page: &commonv1.PageResponse{NextPageToken: p.page2Next}}, nil
	}
	return nil, grpcstatus.Errorf(codes.InvalidArgument, "paging fake: unknown token %q", token)
}

func (p *reconcile358Pager) takeLog() []reconcile358Call {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.log
	p.log = nil
	return out
}

func newReconcile358Service(p *reconcile358Pager) (*TradingService, *recordingLedgerClient) {
	ledger := &recordingLedgerClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acc-1": {client: &fakeReconciliationBroker{
			getPositionsFn: func(ctx context.Context) ([]broker.BrokerPosition, error) {
				return reconcile358BrokerPositions(), nil
			},
			isPaper: true,
		}, userID: reconcile358Owner, isPaper: true}},
		&fakeReconciliationPortfolioClient{listPositionsFn: p.listPositions},
		ledger, &fakeNotifyClient{}, noopAccountRepo{},
	)
	return svc, ledger
}

func reconcile358Tokens(log []reconcile358Call) []string {
	out := make([]string, len(log))
	for i, c := range log {
		out[i] = c.token
	}
	return out
}

func assert358Tokens(t *testing.T, tick int, log []reconcile358Call, want ...string) {
	t.Helper()
	got := reconcile358Tokens(log)
	if !slices.Equal(got, want) {
		t.Errorf("tick %d tokens = %q, want %q", tick, got, want)
	}
}

func assert358Identity(t *testing.T, tick int, log []reconcile358Call) {
	t.Helper()
	for i, c := range log {
		if c.userID != reconcile358Owner || c.accountID != "acc-1" || c.mode != commonv1.TradingMode_TRADING_MODE_PAPER {
			t.Errorf("tick %d call %d: x-user-id=%q account=%q mode=%v, want %q acc-1 TRADING_MODE_PAPER",
				tick, i, c.userID, c.accountID, c.mode, reconcile358Owner)
		}
	}
}

func reconcile358Findings(ledger *recordingLedgerClient) []*ledgerv1.AppendEventRequest {
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	var out []*ledgerv1.AppendEventRequest
	for _, e := range ledger.events {
		if e.EventType == "reconciliation.mismatch_found" {
			out = append(out, e)
		}
	}
	return out
}

func assert358NoFindingNoHalt(t *testing.T, tick int, svc *TradingService, ledger *recordingLedgerClient) {
	t.Helper()
	if f := reconcile358Findings(ledger); len(f) != 0 {
		t.Errorf("tick %d: %d reconciliation.mismatch_found event(s), want none", tick, len(f))
	}
	if svc.isAccountHalted("acc-1") {
		t.Errorf("tick %d: acc-1 halted, want not halted", tick)
	}
}

// assert358Skipped pins the fail-closed skip: no position candidate, no finding, no halt.
func assert358Skipped(t *testing.T, tick int, svc *TradingService, ledger *recordingLedgerClient) {
	t.Helper()
	svc.reconcileCandidatesMu.Lock()
	for k := range svc.reconcileCandidates {
		if strings.HasPrefix(k, "acc-1:pos:") {
			t.Errorf("tick %d: position candidate %q recorded, want the position check skipped", tick, k)
		}
	}
	svc.reconcileCandidatesMu.Unlock()
	assert358NoFindingNoHalt(t, tick, svc, ledger)
}

func assert358HasToken(t *testing.T, tick int, log []reconcile358Call, token string) {
	t.Helper()
	for _, c := range log {
		if c.token == token {
			return
		}
	}
	t.Errorf("tick %d tokens = %q, want a %q call", tick, reconcile358Tokens(log), token)
}

func assert358NoAccountLabels(t *testing.T, keys map[string]map[string]bool) {
	t.Helper()
	for _, k := range []string{"account_id", "user_id"} {
		if keys[reconcile358SkipMetric][k] {
			t.Errorf("%s carries a %q attribute, want none", reconcile358SkipMetric, k)
		}
	}
}

func TestReconcileTick_358_AC1_DrainsAllPages_NoFindingNoHalt(t *testing.T) {
	reader := installMetricReader(t)
	p := newReconcile358Pager()
	svc, ledger := newReconcile358Service(p)
	svc.reconcileCandidates["acc-1:pos:SYM501"] = 1

	for tick := 1; tick <= 2; tick++ {
		svc.reconcileTick(context.Background(), 1, 10)
		log := p.takeLog()
		assert358Tokens(t, tick, log, "", "p2")
		assert358Identity(t, tick, log)
		assert358NoFindingNoHalt(t, tick, svc, ledger)
		if tick == 1 {
			svc.reconcileCandidatesMu.Lock()
			_, ok := svc.reconcileCandidates["acc-1:pos:SYM501"]
			svc.reconcileCandidatesMu.Unlock()
			if ok {
				t.Error("tick 1: seeded acc-1:pos:SYM501 candidate still present, want cleared by a matching page-2 position")
			}
		}
	}
	if got := counterValue(t, reader, reconcile358SkipMetric); got != 0 {
		t.Errorf("skip counter total = %d, want 0", got)
	}
}

func TestReconcileTick_358_PositiveControl_Page2MismatchHalts(t *testing.T) {
	reader := installMetricReader(t)
	p := newReconcile358Pager()
	p.page2Positions = []*portfoliov1.Position{{Symbol: "SYM501", Qty: 5}}
	svc, ledger := newReconcile358Service(p)

	for tick := 1; tick <= 2; tick++ {
		svc.reconcileTick(context.Background(), 1, 10)
		log := p.takeLog()
		assert358Tokens(t, tick, log, "", "p2")
		assert358Identity(t, tick, log)
	}
	findings := reconcile358Findings(ledger)
	if len(findings) != 1 {
		t.Fatalf("%d reconciliation.mismatch_found events, want exactly 1 (%v)", len(findings), ledger.eventTypes())
	}
	f := findings[0].Payload.Fields
	sym, exp, rep := f["order_id"].GetStringValue(), f["expected"].GetNumberValue(), f["broker_reported"].GetNumberValue()
	if sym != "SYM501" || exp != 5 || rep != 10 {
		t.Errorf("payload order_id=%q expected=%v broker_reported=%v, want SYM501 5 10", sym, exp, rep)
	}
	if !svc.isAccountHalted("acc-1") {
		t.Error("acc-1 not halted, want halted on a genuine page-2 mismatch")
	}
	if got := counterValue(t, reader, reconcile358SkipMetric); got != 0 {
		t.Errorf("skip counter total = %d, want 0", got)
	}
}

func TestReconcileTick_358_AC2_Page2RPCError_SkipsAccountForTick(t *testing.T) {
	reader := installMetricReader(t)
	p := newReconcile358Pager()
	p.page2Err = grpcstatus.Error(codes.Unavailable, "portfolio down")
	svc, ledger := newReconcile358Service(p)

	for tick := 1; tick <= 2; tick++ {
		svc.reconcileTick(context.Background(), 1, 10)
		assert358HasToken(t, tick, p.takeLog(), "p2")
		assert358Skipped(t, tick, svc, ledger)
	}
	if got := counterValue(t, reader, reconcile358SkipMetric, outcome("rpc_error")); got != 2 {
		t.Errorf("rpc_error skips = %d, want 2", got)
	}
	assert358NoAccountLabels(t, keysByInstrument(t, reader))
}

func TestReconcileTick_358_AC2_Page2Deadline_SkipsAccountForTick(t *testing.T) {
	reader := installMetricReader(t)
	p := newReconcile358Pager()
	p.page1Sleep = 5 * time.Millisecond
	p.page2BlockOnCtx = true
	svc, ledger := newReconcile358Service(p)
	svc.cfgW = snapshotInts(map[string]int64{"broker.timeout_ms": 50})

	for tick := 1; tick <= 2; tick++ {
		svc.reconcileTick(context.Background(), 1, 10)
		log := p.takeLog()
		assert358HasToken(t, tick, log, "p2")
		assert358Skipped(t, tick, svc, ledger)
		if len(log) == 2 && !log[1].deadline.After(log[0].deadline) {
			t.Errorf("tick %d: page-2 deadline %v not after page-1 deadline %v, want a per-page timeout", tick, log[1].deadline, log[0].deadline)
		}
	}
	if got := counterValue(t, reader, reconcile358SkipMetric, outcome("deadline")); got != 2 {
		t.Errorf("deadline skips = %d, want 2", got)
	}
	assert358NoAccountLabels(t, keysByInstrument(t, reader))
}

func TestReconcileTick_358_AC3_IgnoredToken_SkipsAccountForTick(t *testing.T) {
	reader := installMetricReader(t)
	p := newReconcile358Pager()
	p.ignoreToken = true
	svc, ledger := newReconcile358Service(p)

	for tick := 1; tick <= 2; tick++ {
		svc.reconcileTick(context.Background(), 1, 10)
		assert358Tokens(t, tick, p.takeLog(), "", "p2")
		assert358Skipped(t, tick, svc, ledger)
	}
	if got := counterValue(t, reader, reconcile358SkipMetric, outcome("cursor_invalid")); got != 2 {
		t.Errorf("cursor_invalid skips = %d, want 2", got)
	}
	assert358NoAccountLabels(t, keysByInstrument(t, reader))
}

// Each guard row asserts its exact text, so deleting any single guard turns a row red.
func TestListAccountPlatformPositions_358_Guards(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(p *reconcile358Pager)
		wantErr    string
		wantPrefix string
		wantCode   codes.Code
		wantCause  telemetry.ReconcileSkipOutcome
	}{
		{name: "happy two-page drain", setup: func(p *reconcile358Pager) {}},
		{
			name:      "repeated token",
			setup:     func(p *reconcile358Pager) { p.ignoreToken = true },
			wantErr:   `page 2: repeated next_page_token "p2"`,
			wantCause: telemetry.ReconcileSkipCursorInvalid,
		},
		{
			name: "empty page with token",
			setup: func(p *reconcile358Pager) {
				p.page2Positions, p.page2Next = nil, "p3"
			},
			wantErr:   `page 2: empty page with next_page_token "p3"`,
			wantCause: telemetry.ReconcileSkipCursorInvalid,
		},
		{
			name: "duplicate symbol",
			setup: func(p *reconcile358Pager) {
				p.page2Positions = []*portfoliov1.Position{{Symbol: "SYM500", Qty: 10}}
			},
			wantErr:   `page 2: duplicate symbol "SYM500"`,
			wantCause: telemetry.ReconcileSkipCursorInvalid,
		},
		{
			name:       "rpc error",
			setup:      func(p *reconcile358Pager) { p.page2Err = grpcstatus.Error(codes.Unavailable, "portfolio down") },
			wantPrefix: "page 2: list positions:",
			wantCode:   codes.Unavailable,
			wantCause:  telemetry.ReconcileSkipRPCError,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newReconcile358Pager()
			tc.setup(p)
			svc, _ := newReconcile358Service(p)

			got, err := svc.listAccountPlatformPositions(context.Background(), "acc-1", reconcile358Owner, commonv1.TradingMode_TRADING_MODE_PAPER, time.Second)
			log := p.takeLog()

			if tc.wantErr == "" && tc.wantPrefix == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				if len(got) != 501 || got["SYM501"] != 10 {
					t.Errorf("map has %d entries, SYM501=%v; want 501 entries, SYM501=10", len(got), got["SYM501"])
				}
				assert358Tokens(t, 1, log, "", "p2")
				for i, c := range log {
					if c.pageSize != reconcilePositionsPageSize {
						t.Errorf("call %d PageSize = %d, want %d", i, c.pageSize, reconcilePositionsPageSize)
					}
				}
				return
			}
			if got != nil {
				t.Errorf("map = %d entries, want nil on error (never a partial map)", len(got))
			}
			if err == nil {
				t.Fatal("err = nil, want an error")
			}
			if tc.wantErr != "" && err.Error() != tc.wantErr {
				t.Errorf("err = %q, want %q", err.Error(), tc.wantErr)
			}
			if tc.wantPrefix != "" {
				if !strings.HasPrefix(err.Error(), tc.wantPrefix) {
					t.Errorf("err = %q, want prefix %q", err.Error(), tc.wantPrefix)
				}
				if c := grpcstatus.Code(err); c != tc.wantCode {
					t.Errorf("status.Code(err) = %v, want %v", c, tc.wantCode)
				}
			}
			if cause := reconcilePositionSkipCause(err); cause != tc.wantCause {
				t.Errorf("reconcilePositionSkipCause = %q, want %q", cause, tc.wantCause)
			}
		})
	}
}

func TestReconcilePositionSkipCause_358(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want telemetry.ReconcileSkipOutcome
	}{
		{"plain context deadline", fmt.Errorf("page 2: list positions: %w", context.DeadlineExceeded), telemetry.ReconcileSkipDeadline},
		{"grpc DeadlineExceeded", fmt.Errorf("page 2: list positions: %w", grpcstatus.Error(codes.DeadlineExceeded, "x")), telemetry.ReconcileSkipDeadline},
		{"context canceled", fmt.Errorf("page 2: list positions: %w", context.Canceled), telemetry.ReconcileSkipRPCError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reconcilePositionSkipCause(tc.err); got != tc.want {
				t.Errorf("reconcilePositionSkipCause(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

// Feature 390 @AC-100: the halt and mismatch alerts name the account and its mode.
func TestReconciliationAlerts_NameTheAccountAndMode_AC100(t *testing.T) {
	notify := &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {
			client: &fakeReconciliationBroker{isPaper: false}, userID: "u-1", isPaper: false, displayName: "Alpaca live",
		}},
		&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, notify, noopAccountRepo{},
	)
	svc.emitReconciliationFinding(context.Background(), "acct-1", "u-1", mismatchClassQuantityDiscrepancy, "order-1", 10, 4)

	notify.mu.Lock()
	defer notify.mu.Unlock()
	if len(notify.calls) != 2 {
		t.Fatalf("EmitAlert called %d times, want 2 (halt, mismatch)", len(notify.calls))
	}
	halt, mismatch := notify.calls[0], notify.calls[1]
	reason := mismatchClassQuantityDiscrepancy + ": order-1"
	if halt.Title != "Account halted: Alpaca live (live)" || halt.Body != "Account Alpaca live (live) was automatically halted: "+reason {
		t.Errorf("halt alert = {Title:%q Body:%q}", halt.Title, halt.Body)
	}
	wantBody := "Account Alpaca live (live): " + mismatchClassQuantityDiscrepancy + " (order-1) — expected 10.0000, broker reported 4.0000"
	if mismatch.Title != "Broker state mismatch: "+mismatchClassQuantityDiscrepancy || mismatch.Body != wantBody {
		t.Errorf("mismatch alert = {Title:%q Body:%q}, want body %q", mismatch.Title, mismatch.Body, wantBody)
	}
	for _, a := range notify.calls {
		if a.Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL || a.TargetUserId != "u-1" {
			t.Errorf("alert %q = {Severity:%v TargetUserId:%q}, want CRITICAL to u-1", a.Title, a.Severity, a.TargetUserId)
		}
	}
}

// ── Feature 390 FR-18: the replaced half of an edit in the unknown-order step ────────────────

// editReconBroker lists a fixed set of broker orders and answers single reads from the same set.
type editReconBroker struct {
	*fakeReconciliationBroker
	orders    []broker.BrokerOrder
	failReads map[string]bool
}

func (b editReconBroker) GetOrder(_ context.Context, id string) (*broker.BrokerOrder, error) {
	if b.failReads[id] {
		return nil, errors.New("broker unavailable")
	}
	for i := range b.orders {
		if b.orders[i].BrokerOrderID == id {
			return &b.orders[i], nil
		}
	}
	return nil, broker.ErrOrderNotFound
}

// editReconSvc tracks "ord-1" under trackedAs on acct-1, whose broker lists listed.
func editReconSvc(trackedAs string, qty float64, listed ...broker.BrokerOrder) (*TradingService, *recordingLedgerClient, *fakeNotifyClient) {
	fb := editReconBroker{orders: listed, fakeReconciliationBroker: &fakeReconciliationBroker{
		listOrdersFn: func(context.Context) ([]broker.BrokerOrder, error) { return listed, nil }, isPaper: true,
	}}
	ledger, notify := &recordingLedgerClient{}, &fakeNotifyClient{}
	svc := newTestReconciliationService(
		map[string]brokerPoolEntry{"acct-1": {client: fb, brokerType: int32(alpacaBT), userID: "u-1", isPaper: true, displayName: "Alpaca paper"}},
		&fakeReconciliationPortfolioClient{}, ledger, notify, noopAccountRepo{},
	)
	svc.repo, svc.bracketRepo = repository.NewTradingRepoWithDB(execOnlyDB{}), &fakeBracketRepo{}
	svc.orders["ord-1"] = &tradingv1.Order{
		OrderId: "ord-1", UserId: "u-1", AccountId: "acct-1", BrokerOrderId: trackedAs, Symbol: "AAPL",
		Status: tradingv1.OrderStatus_ORDER_STATUS_NEW, OrderType: tradingv1.OrderType_ORDER_TYPE_LIMIT, Qty: qty, LimitPrice: 100,
	}
	return svc, ledger, notify
}

func mismatchOrderIDs(l *recordingLedgerClient) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var ids []string
	for _, e := range l.events {
		if e.EventType == "reconciliation.mismatch_found" {
			ids = append(ids, e.Payload.GetFields()["order_id"].GetStringValue())
		}
	}
	return ids
}

// @AC-143: the order an edit replaced does not halt the account.
func TestReconcileTick_ReplacedHalfOfAnEditIsIgnored_F390_AC143(t *testing.T) {
	for _, status := range []string{"replaced", "pending_replace"} {
		t.Run(status, func(t *testing.T) {
			svc, ledger, notify := editReconSvc("b-2", 7,
				broker.BrokerOrder{BrokerOrderID: "b-1", Status: status}, broker.BrokerOrder{BrokerOrderID: "b-2", Status: "new"})
			// "b-1" was seen unmatched on the tick before the edit's answer was stored.
			svc.reconcileCandidates["acct-1:order:b-1"] = 1

			for range 3 {
				svc.reconcileTick(context.Background(), 1, 10)
			}

			if svc.isAccountHalted("acct-1") || len(mismatchOrderIDs(ledger)) != 0 {
				t.Fatalf("halted = %v, mismatches = %v; want no halt and no reconciliation.mismatch_found", svc.isAccountHalted("acct-1"), mismatchOrderIDs(ledger))
			}
			notify.mu.Lock()
			alerts := len(notify.calls)
			notify.mu.Unlock()
			if _, counted := svc.reconcileCandidates["acct-1:order:b-1"]; counted || alerts != 0 {
				t.Fatalf("b-1 still counted = %v, alerts = %d; want its count cleared and no alert", counted, alerts)
			}
		})
	}
}

// wantHaltedForUnknown asserts the account halted on exactly one unknown broker order and paged its owner.
func wantHaltedForUnknown(t *testing.T, svc *TradingService, ledger *recordingLedgerClient, notify *fakeNotifyClient, brokerOrderID string) {
	t.Helper()
	if !svc.isAccountHalted("acct-1") || svc.haltReason("acct-1") != "unknown_broker_order: "+brokerOrderID {
		t.Fatalf("halted = %v, reason = %q; want a halt for unknown_broker_order: %s", svc.isAccountHalted("acct-1"), svc.haltReason("acct-1"), brokerOrderID)
	}
	if ids := mismatchOrderIDs(ledger); len(ids) != 1 || ids[0] != brokerOrderID {
		t.Fatalf("reconciliation.mismatch_found order ids = %v, want [%s]", ids, brokerOrderID)
	}
	alert := alertByCategory(t, notify, "halt")
	if alert.Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL || alert.TargetUserId != "u-1" {
		t.Fatalf("halt alert = %+v, want CRITICAL to u-1", alert)
	}
}

// @AC-147: an order edited at the broker's own site still halts through its unknown replacement.
func TestReconcileTick_EditAtTheBrokerStillHalts_F390_AC147(t *testing.T) {
	svc, ledger, notify := editReconSvc("b-1", 10,
		broker.BrokerOrder{BrokerOrderID: "b-1", Status: "replaced", ReplacedBy: "b-9"}, broker.BrokerOrder{BrokerOrderID: "b-9", Status: "new"})

	svc.reconcileTick(context.Background(), 1, 10)
	if svc.isAccountHalted("acct-1") {
		t.Fatal("halted after one observation, want the grace tick first")
	}
	svc.reconcileTick(context.Background(), 1, 10)

	wantHaltedForUnknown(t, svc, ledger, notify, "b-9")
}

// rejectedEdit is an edit of ord-1 (10 at 100) to 7 at 101 whose replacement "b-2" Alpaca rejected.
func rejectedEdit(original broker.BrokerOrder) (*TradingService, *recordingLedgerClient, *fakeNotifyClient) {
	original.BrokerOrderID, original.Qty, original.LimitPrice = "b-1", 10, 100
	svc, ledger, notify := editReconSvc("b-2", 7, original,
		broker.BrokerOrder{BrokerOrderID: "b-2", Status: "rejected", Replaces: "b-1", Qty: 7, LimitPrice: 101})
	svc.orders["ord-1"].LimitPrice = 101
	return svc, ledger, notify
}

func wantAccountActive(t *testing.T, svc *TradingService, ledger *recordingLedgerClient) {
	t.Helper()
	for range 3 {
		svc.reconcileTick(context.Background(), 1, 10)
	}
	if svc.isAccountHalted("acct-1") || len(mismatchOrderIDs(ledger)) != 0 {
		t.Fatalf("halted = %v (%q), mismatches = %v; want the account active", svc.isAccountHalted("acct-1"), svc.haltReason("acct-1"), mismatchOrderIDs(ledger))
	}
}

// Feature 413 @AC-1: the original's fill is recorded and the account stays active.
func TestPollFills_RejectedReplacementRecordsTheOriginalsFill_F413_AC1(t *testing.T) {
	svc, ledger, _ := rejectedEdit(broker.BrokerOrder{Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5})

	svc.pollFills(context.Background())

	got := orderSnapshot(svc, "ord-1")
	if got.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || got.BrokerOrderId != "b-1" ||
		got.Qty != 10 || got.LimitPrice != 100 || got.FilledQty != 10 || got.FilledAvgPrice != 99.5 {
		t.Fatalf("ord-1 = %+v, want FILLED 10 of 10 at 99.5 on b-1 with limit 100", got)
	}
	waitForLedgerEvents(t, ledger, 2)
	filled, undone := eventsOfType(ledger, "order.filled"), eventsOfType(ledger, "order.replace_rejected")
	if len(filled) != 1 || len(undone) != 1 || len(eventsOfType(ledger, "order.rejected")) != 0 {
		t.Fatalf("order.filled = %d, order.replace_rejected = %d, events = %v; want one of each and no order.rejected", len(filled), len(undone), ledger.eventTypes())
	}
	if f := filled[0].Payload.GetFields(); f["qty"].GetNumberValue() != 10 || f["fill_price"].GetNumberValue() != 99.5 {
		t.Fatalf("order.filled payload = %v, want 10 at 99.5", f)
	}
	for key, want := range map[string]string{"broker_order_id": "b-1", "rejected_broker_order_id": "b-2", "user_id": "u-1", "account_id": "acct-1", "symbol": "AAPL"} {
		if got := undone[0].Payload.GetFields()[key].GetStringValue(); got != want {
			t.Errorf("order.replace_rejected %s = %q, want %q", key, got, want)
		}
	}
	wantAccountActive(t, svc, ledger)
}

// Feature 413 @AC-2: an original that still works is followed again, and its later fill is recorded.
func TestPollFills_RejectedReplacementGoesBackToAWorkingOriginal_F413_AC2(t *testing.T) {
	svc, ledger, _ := rejectedEdit(broker.BrokerOrder{Status: "new"})

	svc.pollFills(context.Background())

	got := orderSnapshot(svc, "ord-1")
	if got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW || got.BrokerOrderId != "b-1" || got.Qty != 10 || got.LimitPrice != 100 {
		t.Fatalf("ord-1 = %+v, want NEW on b-1 with quantity 10 and limit 100", got)
	}
	wantAccountActive(t, svc, ledger)

	svc.brokersMu.Lock()
	entry := svc.brokers["acct-1"]
	fb := entry.client.(editReconBroker)
	fb.orders = []broker.BrokerOrder{{BrokerOrderID: "b-1", Status: "filled", Qty: 10, FilledQty: 10, FilledAvgPrice: 99.5}, fb.orders[1]}
	entry.client = fb
	svc.brokers["acct-1"] = entry
	svc.brokersMu.Unlock()
	svc.pollFills(context.Background())
	if got := orderSnapshot(svc, "ord-1"); got.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || got.FilledQty != 10 {
		t.Fatalf("ord-1 = %+v, want FILLED 10 from b-1", got)
	}
}

// Feature 413 @AC-7: the owner is told once which quantity and prices are in force.
func TestPollFills_UndoneEditAlertsTheOwner_F413_AC7(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _, notify := rejectedEdit(broker.BrokerOrder{Status: "new"})
		for range 3 {
			svc.pollFills(context.Background())
			synctest.Wait()
		}
		got := alertsTitled(notify, "Order change rejected")
		if len(got) != 1 || got[0].TargetUserId != "u-1" || got[0].Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL {
			t.Fatalf("alerts = %v, want one CRITICAL alert to u-1", got)
		}
		for _, want := range []string{"ord-1", "Alpaca paper", "quantity 10", "limit 100", "time in force"} {
			if !strings.Contains(got[0].Body, want) {
				t.Errorf("alert body %q does not contain %q", got[0].Body, want)
			}
		}
	})
}

// Feature 413 @AC-3: shares the replaced original filled first are recorded before the rejection.
func TestPollFills_SharesOfAReplacedOriginalAreRecorded_F413_AC3(t *testing.T) {
	svc, ledger, _ := rejectedEdit(broker.BrokerOrder{Status: "replaced", FilledQty: 4, FilledAvgPrice: 99.5})

	svc.pollFills(context.Background())

	got := orderSnapshot(svc, "ord-1")
	if got.Status != tradingv1.OrderStatus_ORDER_STATUS_REJECTED || got.FilledQty != 4 || got.FilledAvgPrice != 99.5 {
		t.Fatalf("ord-1 = %+v, want REJECTED with 4 shares at 99.5", got)
	}
	waitForLedgerEvents(t, ledger, 2)
	if n := len(eventsOfType(ledger, "order.partially_filled")); n != 1 {
		t.Fatalf("order.partially_filled events = %d, want 1", n)
	}
}

// Feature 413 @AC-3: when the original was replaced, the rejection is the order's end.
func TestPollFills_RejectedReplacementOfAReplacedOriginalStands_F413_AC3(t *testing.T) {
	for name, original := range map[string]broker.BrokerOrder{
		"replaced": {BrokerOrderID: "b-1", Status: "replaced"},
		"not held": {BrokerOrderID: "b-0", Status: "replaced"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, ledger, _ := editReconSvc("b-2", 7, original, broker.BrokerOrder{BrokerOrderID: "b-2", Status: "rejected", Replaces: "b-1"})

			svc.pollFills(context.Background())

			if got := orderSnapshot(svc, "ord-1"); got.Status != tradingv1.OrderStatus_ORDER_STATUS_REJECTED || got.BrokerOrderId != "b-2" || got.Qty != 7 {
				t.Fatalf("ord-1 = %+v, want REJECTED on b-2 with quantity 7", got)
			}
			wantAccountActive(t, svc, ledger)
		})
	}
}

// Feature 413 @AC-4: an original that cannot be read, or is not settled, leaves the order open, and the next poll settles it.
func TestPollFills_UnreadableOriginalIsRetried_F413_AC4(t *testing.T) {
	svc, ledger, _ := rejectedEdit(broker.BrokerOrder{Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5})
	entry := svc.brokers["acct-1"]
	full := entry.client.(editReconBroker)
	outage := full
	outage.failReads = map[string]bool{"b-1": true}
	entry.client = outage
	svc.brokers["acct-1"] = entry

	svc.pollFills(context.Background())
	if got := orderSnapshot(svc, "ord-1"); got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW || got.BrokerOrderId != "b-2" {
		t.Fatalf("ord-1 = %+v, want it unchanged while b-1 cannot be read", got)
	}

	pending := full
	pending.orders = []broker.BrokerOrder{{BrokerOrderID: "b-1", Status: "pending_replace"}, full.orders[1]}
	entry.client = pending
	svc.brokers["acct-1"] = entry
	svc.pollFills(context.Background())
	if got := orderSnapshot(svc, "ord-1"); got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW || got.BrokerOrderId != "b-2" {
		t.Fatalf("ord-1 = %+v, want it unchanged while b-1 is pending_replace", got)
	}

	entry.client = full
	svc.brokers["acct-1"] = entry
	svc.pollFills(context.Background())
	if got := orderSnapshot(svc, "ord-1"); got.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || got.FilledQty != 10 {
		t.Fatalf("ord-1 = %+v, want FILLED 10 once b-1 can be read", got)
	}
	wantAccountActive(t, svc, ledger)
}

// Feature 413 @AC-5: a rejected order that filled shares, or replaces nothing, is still an unknown order.
func TestIgnorableUnmatchedOrder_RejectedReplacement_F413_AC5(t *testing.T) {
	for _, tc := range []struct {
		name string
		bo   broker.BrokerOrder
		want bool
	}{
		{"unfilled replacement", broker.BrokerOrder{Status: "rejected", Replaces: "b-1"}, true},
		{"replacement with a fill", broker.BrokerOrder{Status: "rejected", Replaces: "b-1", FilledQty: 1}, false},
		{"not a replacement", broker.BrokerOrder{Status: "rejected"}, false},
		{"working replacement", broker.BrokerOrder{Status: "new", Replaces: "b-1"}, false},
	} {
		if got := ignorableUnmatchedOrder(tc.bo, time.Time{}); got != tc.want {
			t.Errorf("%s: ignorable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// legOf is a listed leg of the bracket entry parent.
func legOf(parent, id, status string, filled float64) broker.BrokerOrder {
	return broker.BrokerOrder{BrokerOrderID: id, ParentOrderID: parent, Status: status, Qty: 10, FilledQty: filled}
}

// Feature 414 @AC-1, @AC-2: the legs of an xstockstrat entry do not halt its account, whether the entry is
// still in memory or only stored.
func TestReconcileTick_LegsOfAKnownEntryAreKnown_F414(t *testing.T) {
	for name, tc := range map[string]struct {
		entryStatus, legStatus string
		stored                 bool
	}{
		"entry waits for its fill (AC-1)": {"new", "held", false},
		"entry is only stored (AC-2)":     {"canceled", "canceled", true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, ledger, _ := editReconSvc("b-1", 10, broker.BrokerOrder{BrokerOrderID: "b-1", Status: tc.entryStatus, Qty: 10},
				legOf("b-1", "leg-stop", tc.legStatus, 0), legOf("b-1", "leg-tp", tc.legStatus, 0))
			if tc.stored {
				delete(svc.orders, "ord-1")
				svc.reconcileOrderLookup = &fakeBrokerOrderLookup{known: map[string]bool{"b-1": true}}
			}
			wantAccountActive(t, svc, ledger)
		})
	}
}

// Feature 414 @AC-3: only the untouched legs of a known entry without a fill are known.
func TestReconcileTick_OtherLegsStillHalt_F414_AC3(t *testing.T) {
	entry := broker.BrokerOrder{BrokerOrderID: "b-1", Status: "new", Qty: 10}
	filledEntry := broker.BrokerOrder{BrokerOrderID: "b-1", Status: "filled", Qty: 10, FilledQty: 10}
	movedStop := legOf("b-1", "leg-9", "new", 0)
	movedStop.Replaces = "leg-stop"
	for name, tc := range map[string]struct {
		entry, leg broker.BrokerOrder
	}{
		"leg of a foreign entry":           {entry, legOf("b-9", "leg-9", "held", 0)},
		"filled leg":                       {entry, legOf("b-1", "leg-9", "filled", 10)},
		"leg changed at the broker's site": {entry, movedStop},
		"leg of a filled entry":            {filledEntry, legOf("b-1", "leg-9", "new", 0)},
	} {
		t.Run(name, func(t *testing.T) {
			svc, ledger, notify := editReconSvc("b-1", 10, tc.entry, tc.leg)
			svc.orders["ord-1"].FilledQty = tc.entry.FilledQty
			for range 2 {
				svc.reconcileTick(context.Background(), 1, 10)
			}
			wantHaltedForUnknown(t, svc, ledger, notify, "leg-9")
		})
	}
}

// historyHarness is acct-1, registered at a scenario time, whose broker lists `listed` and whose
// platform side knows none of those orders.
type historyHarness struct {
	svc    *TradingService
	ledger *recordingLedgerClient
	notify *fakeNotifyClient
	listed []broker.BrokerOrder
}

func scenarioTime(t *testing.T, rfc3339 string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		t.Fatalf("scenario time %q: %v", rfc3339, err)
	}
	return at
}

func historySvc(t *testing.T, bt commonv1.BrokerType, registeredAt string, listed ...broker.BrokerOrder) *historyHarness {
	t.Helper()
	h := &historyHarness{ledger: &recordingLedgerClient{}, notify: &fakeNotifyClient{}, listed: listed}
	fb := &fakeReconciliationBroker{isPaper: true, listOrdersFn: func(context.Context) ([]broker.BrokerOrder, error) { return h.listed, nil }}
	repo := haltStoringRepo{&modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{"acct-1": {
		ID: "acct-1", UserID: "u-1", BrokerType: int32(bt), IsPaper: true, IsActive: true,
	}}}}
	h.svc = newTestReconciliationService(map[string]brokerPoolEntry{"acct-1": {
		client: fb, brokerType: int32(bt), userID: "u-1", isPaper: true, displayName: "Paper", registeredAt: scenarioTime(t, registeredAt),
	}}, &fakeReconciliationPortfolioClient{}, h.ledger, h.notify, repo)
	return h
}

func (h *historyHarness) run(ticks int) {
	for range ticks {
		h.svc.reconcileTick(context.Background(), 1, 10)
	}
}

func (h *historyHarness) wantActive(t *testing.T) {
	t.Helper()
	if h.svc.isAccountHalted("acct-1") || len(eventsOfType(h.ledger, "reconciliation.mismatch_found")) != 0 {
		t.Fatalf("halted = %v (%q), want the account active with no reconciliation.mismatch_found", h.svc.isAccountHalted("acct-1"), h.svc.haltReason("acct-1"))
	}
}

// @AC-149: a finished order from before the registration is ignored.
func TestReconcileTick_FinishedOrderFromBeforeTheRegistrationIsIgnored_F390_AC149(t *testing.T) {
	for _, status := range []string{"filled", "canceled", "expired", "replaced", "rejected"} {
		t.Run(status, func(t *testing.T) {
			h := historySvc(t, alpacaBT, "2026-12-24T15:00:00Z",
				broker.BrokerOrder{BrokerOrderID: "old-1", Status: status, CreatedAt: scenarioTime(t, "2026-12-20T15:00:00Z")})

			h.run(3)

			h.wantActive(t)
		})
	}
}

// @AC-150: an order from before the registration that is not finished halts; once it is canceled at
// the broker and the account is resumed, the account stays active.
func TestReconcileTick_UnfinishedOrderFromBeforeTheRegistrationHalts_F390_AC150(t *testing.T) {
	for _, status := range []string{"new", "partially_filled", "held", "done_for_day", "suspended"} {
		t.Run(status, func(t *testing.T) {
			h := historySvc(t, alpacaBT, "2026-12-24T15:00:00Z",
				broker.BrokerOrder{BrokerOrderID: "old-2", Status: status, CreatedAt: scenarioTime(t, "2026-12-20T15:00:00Z")})

			h.run(2)
			wantHaltedForUnknown(t, h.svc, h.ledger, h.notify, "old-2")

			h.listed = []broker.BrokerOrder{{BrokerOrderID: "old-2", Status: "canceled", CreatedAt: scenarioTime(t, "2026-12-20T15:00:00Z")}}
			if _, err := h.svc.ResumeAccountSvc(adminCtx(), "acct-1", "canceled at the broker", "admin-1"); err != nil {
				t.Fatalf("ResumeAccountSvc: %v", err)
			}
			h.run(3)

			if h.svc.isAccountHalted("acct-1") {
				t.Fatalf("halted again (%q) after the order was canceled and the account resumed", h.svc.haltReason("acct-1"))
			}
		})
	}
}

// @AC-151: a finished order created at or after the registration halts — no clock margin.
func TestReconcileTick_FinishedOrderFromTheRegistrationOnHalts_F390_AC151(t *testing.T) {
	for _, created := range []string{"2026-12-24T15:00:00Z", "2026-12-24T15:00:01Z"} {
		t.Run(created, func(t *testing.T) {
			h := historySvc(t, alpacaBT, "2026-12-24T15:00:00Z",
				broker.BrokerOrder{BrokerOrderID: "new-1", Status: "filled", CreatedAt: scenarioTime(t, created)})

			h.run(2)

			wantHaltedForUnknown(t, h.svc, h.ledger, h.notify, "new-1")
		})
	}
}

// @AC-152: an order whose creation time is missing or unparsable still halts. Read through the Alpaca
// adapter; the dated row proves the same wire is ignored once the time parses.
func TestReconcileTick_OrderWithoutAUsableCreationTimeHalts_F390_AC152(t *testing.T) {
	cases := []struct {
		createdAt string
		wantHalt  bool
	}{
		{"", true},
		{"not-a-date", true},
		{"2026-12-20T15:00:00Z", false},
	}
	for _, tc := range cases {
		t.Run("created_at="+tc.createdAt, func(t *testing.T) {
			wire := &syncWire{}
			wire.on("/v2/orders", fixedAnswer(200, fmt.Sprintf(`[{"id":"old-3","status":"filled","created_at":%q}]`, tc.createdAt)))
			wire.on(alpacaPositionsPath, fixedAnswer(200, `[]`))
			swapDefaultTransport(t, wire)
			h := historySvc(t, alpacaBT, "2026-12-24T15:00:00Z")
			client, err := h.svc.instantiateBrokerLocked(&repository.BrokerAccountRecord{BrokerType: int32(alpacaBT), IsPaper: true}, []byte(alpacaCredsJSON))
			if err != nil {
				t.Fatalf("build the Alpaca client: %v", err)
			}
			entry := h.svc.brokers["acct-1"]
			entry.client = client
			h.svc.brokers["acct-1"] = entry

			h.run(2)

			if !tc.wantHalt {
				h.wantActive(t)
				return
			}
			wantHaltedForUnknown(t, h.svc, h.ledger, h.notify, "old-3")
		})
	}
}

// @AC-153: IBKR lists carry no creation time, so its unknown finished order halts as before.
func TestReconcileTick_IBKRUnknownOrderStillHalts_F390_AC153(t *testing.T) {
	h := historySvc(t, ibkrBT, "2026-12-24T15:00:00Z", broker.BrokerOrder{BrokerOrderID: "555", Status: "filled"})

	h.run(2)

	wantHaltedForUnknown(t, h.svc, h.ledger, h.notify, "555")
}

// @AC-156: acct-1 is the second registration of a broker account; the order its first registration
// placed is finished and older, so it is ignored.
func TestReconcileTick_ReRegisteredAccountIgnoresItsEarlierFinishedOrders_F390_AC156(t *testing.T) {
	h := historySvc(t, alpacaBT, "2026-12-24T15:00:00Z", broker.BrokerOrder{
		BrokerOrderID: "first-reg-1", ClientOrderID: "ord-of-the-first-registration", Status: "filled",
		Qty: 10, FilledQty: 10, CreatedAt: scenarioTime(t, "2026-12-23T15:00:00Z"),
	})

	h.run(3)

	h.wantActive(t)
}

// countingQtyLookup knows no fills and counts how often the position check asks.
type countingQtyLookup struct{ calls int }

func (c *countingQtyLookup) NetFilledQtyBySymbol(context.Context, string, []string) (map[string]float64, error) {
	c.calls++
	return map[string]float64{}, nil
}

// @AC-158: a fractional position taken over at registration matches a projection stored with 8
// decimals; a projection of 0 still halts (@AC-2 @feature-206).
func TestReconcileTick_FractionalPositionWithinTolerance_F390_AC158(t *testing.T) {
	cases := []struct {
		name      string
		projected []*portfoliov1.Position
		wantHalt  bool
	}{
		{"projection rounded to 8 decimals", []*portfoliov1.Position{{Symbol: "AAPL", Qty: 0.12345679}}, false},
		{"projection of 0", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := historySvc(t, alpacaBT, "2026-12-24T15:00:00Z")
			h.svc.brokers["acct-1"].client.(*fakeReconciliationBroker).getPositionsFn = func(context.Context) ([]broker.BrokerPosition, error) {
				return []broker.BrokerPosition{{Symbol: "AAPL", Quantity: 0.123456789}}, nil
			}
			h.svc.portfolio = &syncPortfolio{held: tc.projected}
			lookups := &countingQtyLookup{}
			h.svc.reconcilePositionLookup = lookups

			h.run(3)

			if !tc.wantHalt {
				h.wantActive(t)
				if lookups.calls != 0 {
					t.Fatalf("order lookups = %d, want none for a projection that matches", lookups.calls)
				}
				return
			}
			if want := mismatchClassQuantityDiscrepancy + ": AAPL"; h.svc.haltReason("acct-1") != want {
				t.Fatalf("halt reason = %q, want %q", h.svc.haltReason("acct-1"), want)
			}
		})
	}
}

// The history filter needs both times: without one of them a finished order still halts.
func TestIgnorableUnmatchedOrder_NeedsBothTimes_F390(t *testing.T) {
	registered := scenarioTime(t, "2026-12-24T15:00:00Z")
	cases := []struct {
		name         string
		createdAt    time.Time
		registeredAt time.Time
		want         bool
	}{
		{"both set, order older", scenarioTime(t, "2026-12-20T15:00:00Z"), registered, true},
		{"no creation time", time.Time{}, registered, false},
		{"no registration time, order dated before year 1", scenarioTime(t, "0000-06-01T00:00:00Z"), time.Time{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ignorableUnmatchedOrder(broker.BrokerOrder{Status: "filled", CreatedAt: tc.createdAt}, tc.registeredAt); got != tc.want {
				t.Fatalf("ignorable = %v, want %v", got, tc.want)
			}
		})
	}
}
