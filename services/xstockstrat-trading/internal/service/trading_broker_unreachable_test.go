package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/testdata"
)

const (
	unreachableMsg = "when the broker answers and the reconciliation check passes"
	haltReconcile  = int32(tradingv1.HaltSource_HALT_SOURCE_RECONCILIATION)
)

var errBroker503 = errors.New("alpaca list orders error (status 503): service unavailable")

// outageBroker answers both reconciliation reads with down while it is set; any call it does not
// define panics on the nil embedded Broker.
type outageBroker struct {
	broker.Broker
	live bool

	mu                              sync.Mutex
	down                            error
	orders                          []broker.BrokerOrder
	positions                       []broker.BrokerPosition
	lists, submits, cancels, edited int
}

func (b *outageBroker) set(down error, positions ...broker.BrokerPosition) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down, b.positions = down, positions
}

func (b *outageBroker) count() (lists, submits, cancels, edited int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lists, b.submits, b.cancels, b.edited
}

func (b *outageBroker) ListOrders(context.Context) ([]broker.BrokerOrder, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lists++
	if b.down != nil {
		return nil, b.down
	}
	return append([]broker.BrokerOrder(nil), b.orders...), nil
}

func (b *outageBroker) GetPositions(context.Context) ([]broker.BrokerPosition, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.down != nil {
		return nil, b.down
	}
	return b.positions, nil
}

func (b *outageBroker) SubmitOrder(_ context.Context, req broker.OrderRequest) (*broker.BrokerOrder, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.submits++
	o := broker.BrokerOrder{BrokerOrderID: fmt.Sprintf("brk-%d", b.submits), ClientOrderID: req.ClientOrderID, Status: "new"}
	b.orders = append(b.orders, o)
	return &o, nil
}

func (b *outageBroker) CancelOrder(context.Context, string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cancels++
	return nil
}

func (b *outageBroker) ReplaceOrder(_ context.Context, id string, _ broker.OrderRequest) (*broker.BrokerOrder, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.edited++
	return &broker.BrokerOrder{BrokerOrderID: id, Status: "new"}, nil
}

func (b *outageBroker) IsPaper() bool { return !b.live }

// haltStoringRepo keeps a halt on the stored record, as the database does, so list reads it back.
type haltStoringRepo struct{ *modeAccountRepo }

func (r haltStoringRepo) UpdateHaltStatus(_ context.Context, id string, halted bool, reason string, at *time.Time, source int32) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.haltWrites++
	if rec := r.recs[id]; rec != nil {
		rec.Halted, rec.HaltReason, rec.HaltedAt, rec.HaltSource = halted, reason, at, source
	}
	return nil
}

type blockIntents struct{ *memIntentRepo }

func (blockIntents) ListUnknownForAccount(context.Context, string) ([]*repository.OrderIntentRecord, error) {
	return nil, nil
}

func (b blockIntents) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.recs)
}

// blockPortfolio answers the reconciler's position read (failing while listErr is set) and the flatten's.
type blockPortfolio struct {
	portfoliov1.PortfolioServiceClient
	mu      sync.Mutex
	listErr error
}

func (p *blockPortfolio) fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listErr = err
}

func (p *blockPortfolio) ListPositions(context.Context, *portfoliov1.ListPositionsRequest, ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.listErr != nil {
		return nil, p.listErr
	}
	return &portfoliov1.ListPositionsResponse{}, nil
}

func (*blockPortfolio) GetPosition(context.Context, *portfoliov1.GetPositionRequest, ...grpc.CallOption) (*portfoliov1.Position, error) {
	return &portfoliov1.Position{Symbol: "AAPL", Qty: 10}, nil
}

// blockHarness is one owner (u-1) with two paper Alpaca accounts, a live one and an offline one.
type blockHarness struct {
	svc                 *TradingService
	notify              *fakeNotifyClient
	repo                haltStoringRepo
	intents             blockIntents
	portfolio           *blockPortfolio
	paper, paper2, live *outageBroker
	placed              int
}

func newBlockHarness() *blockHarness {
	h := &blockHarness{
		notify: &fakeNotifyClient{}, portfolio: &blockPortfolio{},
		repo:    haltStoringRepo{&modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{}}},
		intents: blockIntents{&memIntentRepo{recs: map[string]*repository.OrderIntentRecord{}}},
		paper:   &outageBroker{}, paper2: &outageBroker{}, live: &outageBroker{live: true},
	}
	svc := auditSvc(&ctxCapturingDB{}, nil, &recordingLedgerClient{}, map[string]*tradingv1.Order{})
	svc.cfg = &config.Config{LiveTradingEnabled: true}
	svc.notify, svc.portfolio, svc.accountRepo, svc.orderIntentRepo = h.notify, h.portfolio, h.repo, h.intents
	svc.reconcileOrderLookup, svc.reconcilePositionLookup = &fakeBrokerOrderLookup{}, &fakePositionQtyLookup{}
	svc.credStatus, svc.reconcileCandidates, svc.encKey = map[string]int32{}, map[string]int{}, testEncKeyHex
	svc.brokers = map[string]brokerPoolEntry{
		"paper":   {client: h.paper, brokerType: int32(alpacaBT), userID: "u-1", isPaper: true, displayName: "Alpaca paper"},
		"paper-2": {client: h.paper2, brokerType: int32(alpacaBT), userID: "u-1", isPaper: true, displayName: "Alpaca second"},
		"live":    {client: h.live, brokerType: int32(alpacaBT), userID: "u-1", displayName: "Alpaca live"},
		"offline": {brokerType: int32(offlineBT), userID: "u-1", isPaper: true, displayName: "Schwab manual"},
	}
	for id, e := range svc.brokers {
		h.repo.recs[id] = &repository.BrokerAccountRecord{
			ID: id, DisplayName: e.displayName, UserID: "u-1", BrokerType: e.brokerType, IsPaper: e.isPaper,
			IsActive: true, CredentialsEnc: []byte("old"),
		}
	}
	h.svc = svc
	return h
}

func (h *blockHarness) ticks(n, graceTicks, unreachableTicks int) {
	for range n {
		h.svc.reconcileTick(context.Background(), graceTicks, unreachableTicks)
	}
}

// blockPaper takes "paper" down and blocks it on the first failed tick.
func (h *blockHarness) blockPaper(t *testing.T) {
	t.Helper()
	h.paper.set(errBroker503)
	h.ticks(1, 0, 1)
	if !h.svc.isBrokerUnreachable("paper") {
		t.Fatal("setup: paper is not blocked after one failed tick at unreachable_ticks 1")
	}
}

// place sends an order for 1 AAPL of the given type on accountID, each with its own client order id.
func (h *blockHarness) place(t *testing.T, accountID string, typ tradingv1.OrderType) error {
	t.Helper()
	h.placed++
	req := &tradingv1.PlaceOrderRequest{
		Symbol: "AAPL", Side: tradingv1.OrderSide_ORDER_SIDE_BUY, Qty: 1, OrderType: typ,
		TimeInForce: tradingv1.TimeInForce_TIME_IN_FORCE_DAY, ClientOrderId: fmt.Sprintf("c-%d", h.placed), AccountId: accountID,
	}
	switch typ {
	case tradingv1.OrderType_ORDER_TYPE_LIMIT:
		req.LimitPrice = 100
	case tradingv1.OrderType_ORDER_TYPE_STOP:
		req.StopPrice = 90
	case tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT:
		req.LimitPrice, req.StopPrice = 100, 90
	case tradingv1.OrderType_ORDER_TYPE_TRAILING_STOP:
		req.TrailPercent = 1
	}
	live := accountID == "live"
	if live {
		req.TradingMode = modeLive
	}
	_, err := h.svc.PlaceOrder(callerCtx(t, live), req)
	return err
}

func (h *blockHarness) market(t *testing.T, accountID string) error {
	t.Helper()
	return h.place(t, accountID, tradingv1.OrderType_ORDER_TYPE_MARKET)
}

func (h *blockHarness) accepted(t *testing.T, accountID, when string) {
	t.Helper()
	if err := h.market(t, accountID); err != nil {
		t.Fatalf("%s: order on %s refused: %v", when, accountID, err)
	}
}

func (h *blockHarness) listed(t *testing.T, accountID string) *tradingv1.BrokerAccount {
	t.Helper()
	accts, err := h.svc.ListBrokerAccountsSvc(context.Background(), "u-1")
	if err != nil {
		t.Fatalf("ListBrokerAccountsSvc: %v", err)
	}
	for _, a := range accts {
		if a.Id == accountID {
			return a
		}
	}
	t.Fatalf("account %s is not listed", accountID)
	return nil
}

func connectivityAlerts(n *fakeNotifyClient) []*notifyv1.EmitAlertRequest {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []*notifyv1.EmitAlertRequest
	for _, c := range n.calls {
		if c.Category == "broker_connectivity" {
			out = append(out, c)
		}
	}
	return out
}

var allOrderTypes = []tradingv1.OrderType{
	tradingv1.OrderType_ORDER_TYPE_MARKET, tradingv1.OrderType_ORDER_TYPE_LIMIT, tradingv1.OrderType_ORDER_TYPE_STOP,
	tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT, tradingv1.OrderType_ORDER_TYPE_TRAILING_STOP,
}

// @AC-74 — ten failed ticks in a row block the account alone; every order type is refused alike.
// Red when removed: the block refusal in PlaceOrder, the run counter, the alert-once guard.
func TestBrokerUnreachable_BlocksTheAccountAlone_AC74(t *testing.T) {
	h := newBlockHarness()
	h.paper.set(errBroker503)

	h.ticks(9, 1, 10)
	for _, typ := range allOrderTypes {
		if err := h.place(t, "paper", typ); err != nil {
			t.Fatalf("after tick 9 a %v order was refused: %v", typ, err)
		}
	}
	if n := len(connectivityAlerts(h.notify)); n != 0 {
		t.Fatalf("connectivity alerts after tick 9 = %d, want 0", n)
	}

	h.ticks(1, 1, 10)
	_, submits, _, _ := h.paper.count()
	intents := h.intents.count()
	for _, typ := range allOrderTypes {
		err := h.place(t, "paper", typ)
		wantStatus(t, err, codes.FailedPrecondition, "Alpaca paper (paper)")
		wantStatus(t, err, codes.FailedPrecondition, unreachableMsg)
	}
	if _, after, _, _ := h.paper.count(); after != submits || h.intents.count() != intents {
		t.Errorf("refused orders reached the broker (%d submits) or claimed an intent (%d rows)", after-submits, h.intents.count()-intents)
	}

	h.ticks(10, 1, 10)
	alerts := connectivityAlerts(h.notify)
	if len(alerts) != 1 {
		t.Fatalf("connectivity alerts by tick 20 = %d, want exactly 1", len(alerts))
	}
	if a := alerts[0]; a.Title != "Broker unreachable: Alpaca paper (paper)" || a.Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL || a.TargetUserId != "u-1" {
		t.Errorf("alert = %q / %v / to %q, want the CRITICAL block alert to the owner", a.Title, a.Severity, a.TargetUserId)
	}
	if h.svc.isAccountHalted("paper") || h.repo.haltWrites != 0 {
		t.Errorf("paper halted = %v, halt writes = %d, want a block and no halt", h.svc.isAccountHalted("paper"), h.repo.haltWrites)
	}
	for _, other := range []string{"paper-2", "live", "offline"} {
		if h.svc.isBrokerUnreachable(other) {
			t.Errorf("%s is blocked by another account's outage", other)
		}
	}
	h.accepted(t, "live", "with paper blocked")
	if got := h.svc.platformCfgW.GetString("trading_state", ""); got != "ACTIVE" {
		t.Errorf("platform.trading_state = %q, want ACTIVE", got)
	}
}

// D-25 — the block never fires inside the mismatch grace window: value 1 with grace 1 acts on tick 2.
func TestBrokerUnreachable_NeverInsideTheGraceWindow_D25(t *testing.T) {
	h := newBlockHarness()
	h.paper.set(errBroker503)
	h.ticks(1, 1, 1)
	h.accepted(t, "paper", "after tick 1 at unreachable_ticks 1, grace 1")
	h.ticks(1, 1, 1)
	wantStatus(t, h.market(t, "paper"), codes.FailedPrecondition, unreachableMsg)
}

// @AC-28 — a mismatch halts only its own account.
func TestReconciliationMismatch_HaltsOnlyThatAccount_AC28(t *testing.T) {
	h := newBlockHarness()
	h.paper.set(nil, broker.BrokerPosition{Symbol: "TSLA", Quantity: 5})
	h.ticks(1, 0, 10)
	if rec := h.repo.recs["paper"]; !h.svc.isAccountHalted("paper") || !rec.Halted || rec.HaltSource != haltReconcile {
		t.Fatalf("paper halted = %v, stored halted = %v source = %d, want halted by reconciliation", h.svc.isAccountHalted("paper"), rec.Halted, rec.HaltSource)
	}
	if h.svc.isAccountHalted("live") || h.svc.isAccountHalted("paper-2") {
		t.Error("another account was halted by paper's mismatch")
	}
	h.accepted(t, "live", "with paper halted")
}

// @AC-75 — failed ticks that are not consecutive never block.
func TestBrokerUnreachable_NonConsecutiveFailuresDoNotBlock_AC75(t *testing.T) {
	h := newBlockHarness()
	h.paper.set(errBroker503)
	h.ticks(9, 1, 10)
	h.paper.set(nil)
	h.ticks(1, 1, 10)
	h.paper.set(errBroker503)
	h.ticks(9, 1, 10)
	h.accepted(t, "paper", "after 9 failures, one answer and 9 failures")
	if n := len(connectivityAlerts(h.notify)); n != 0 {
		t.Errorf("connectivity alerts = %d, want 0", n)
	}
}

// @AC-76 — the first clean tick lifts the block, with one WARNING and no resume.
func TestBrokerUnreachable_LiftsOnTheFirstCleanTick_AC76(t *testing.T) {
	h := newBlockHarness()
	h.blockPaper(t)
	h.paper.set(nil)
	h.ticks(3, 1, 10)

	alerts := connectivityAlerts(h.notify)
	if len(alerts) != 2 {
		t.Fatalf("connectivity alerts = %d, want the block and exactly one lift", len(alerts))
	}
	if a := alerts[1]; a.Title != "Broker reachable again: Alpaca paper (paper)" || a.Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING || a.TargetUserId != "u-1" {
		t.Errorf("lift alert = %q / %v / to %q, want the WARNING to the owner", a.Title, a.Severity, a.TargetUserId)
	}
	h.accepted(t, "paper", "after the clean tick")
	if h.repo.haltWrites != 0 {
		t.Errorf("halt writes = %d, want 0: the block lifts without ResumeAccount", h.repo.haltWrites)
	}
}

// @AC-77 — on a blocked account a replace is refused, a cancel (NEW or PARTIALLY_FILLED) reaches the
// broker and the emergency flatten is submitted. Red when removed: the block refusal in ReplaceOrder.
func TestBrokerUnreachable_AccountCanStillBeDeRisked_AC77(t *testing.T) {
	for _, status := range []tradingv1.OrderStatus{tradingv1.OrderStatus_ORDER_STATUS_NEW, tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED} {
		t.Run(status.String(), func(t *testing.T) {
			h := newBlockHarness()
			order := workingOrderOn("o-1", "paper", modePaper)
			order.Status = status
			h.svc.orders["o-1"] = order
			h.blockPaper(t)
			intents := h.intents.count()

			_, err := h.svc.ReplaceOrder(callerCtx(t, false), &tradingv1.ReplaceOrderRequest{OrderId: "o-1", Qty: 12})
			wantStatus(t, err, codes.FailedPrecondition, unreachableMsg)
			if _, _, _, edited := h.paper.count(); edited != 0 || orderSnapshot(h.svc, "o-1").Qty != 10 || h.intents.count() != intents {
				t.Fatalf("refused replace: broker replaces = %d, stored qty = %v, new intents = %d; want 0, 10, 0",
					edited, orderSnapshot(h.svc, "o-1").Qty, h.intents.count()-intents)
			}

			if _, err := h.svc.CancelOrder(callerCtx(t, false), &tradingv1.CancelOrderRequest{OrderId: "o-1"}); err != nil {
				t.Fatalf("CancelOrder on a blocked account: %v", err)
			}
			if _, _, cancels, _ := h.paper.count(); cancels != 1 || orderSnapshot(h.svc, "o-1").Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
				t.Fatalf("broker cancels = %d, status = %v; want 1 and CANCELED", cancels, orderSnapshot(h.svc, "o-1").Status)
			}

			h.paper.set(nil, broker.BrokerPosition{Symbol: "AAPL", Quantity: 4})
			h.paper.orders = []broker.BrokerOrder{{BrokerOrderID: "brk-o-1", Symbol: "AAPL", Side: "buy", Status: "canceled", Qty: 10, FilledQty: 4}}
			bracket := &repository.OrderBracketRecord{AccountID: "paper", OrderID: "o-1", Status: bracketStatusSubmitting}
			_ = h.svc.bracketRepo.CreateBracket(context.Background(), bracket)
			h.svc.flattenAndHalt(context.Background(), bracket)
			if _, submits, _, _ := h.paper.count(); submits != 1 {
				t.Fatalf("flatten submits on the blocked account = %d, want 1", submits)
			}
		})
	}
}

// @AC-78 — a mismatch found when the broker answers again keeps the account closed until the halt.
// Red when removed: the "no mismatch, in grace or not" condition of the lift.
func TestBrokerUnreachable_MismatchOnRecoveryKeepsItClosed_AC78(t *testing.T) {
	h := newBlockHarness()
	h.blockPaper(t)
	h.paper.set(nil, broker.BrokerPosition{Symbol: "TSLA", Quantity: 5})

	h.ticks(1, 1, 10)
	wantStatus(t, h.market(t, "paper"), codes.FailedPrecondition, "broker unreachable")
	if h.svc.isAccountHalted("paper") {
		t.Fatal("halted inside the grace window")
	}

	h.ticks(1, 1, 10)
	if rec := h.repo.recs["paper"]; !h.svc.isAccountHalted("paper") || rec.HaltSource != haltReconcile {
		t.Fatalf("halted = %v, halt source = %d, want halted by reconciliation", h.svc.isAccountHalted("paper"), rec.HaltSource)
	}
	if a := h.listed(t, "paper"); !a.Halted || a.BrokerUnreachable {
		t.Errorf("listed halted = %v, broker_unreachable = %v, want true and false", a.Halted, a.BrokerUnreachable)
	}
	for _, a := range connectivityAlerts(h.notify) {
		if strings.HasPrefix(a.Title, "Broker reachable again") {
			t.Errorf("a %q alert was sent for an account that went from blocked to halted", a.Title)
		}
	}
}

// @AC-79 — a failed platform read restarts the run (the broker answered) and never lifts a block.
func TestBrokerUnreachable_PlatformReadFailureNeitherBlocksNorUnblocks_AC79(t *testing.T) {
	h := newBlockHarness()
	h.paper2.set(errBroker503)
	h.ticks(1, 1, 10)
	h.paper.set(errBroker503)
	h.ticks(9, 1, 10)
	if !h.svc.isBrokerUnreachable("paper-2") || h.svc.isBrokerUnreachable("paper") {
		t.Fatalf("setup: paper-2 blocked = %v, paper blocked = %v; want true (10 failures) and false (9)", h.svc.isBrokerUnreachable("paper-2"), h.svc.isBrokerUnreachable("paper"))
	}

	h.paper.set(nil)
	h.paper2.set(nil)
	h.portfolio.fail(errors.New("portfolio unavailable"))
	h.ticks(1, 1, 10)
	if !h.svc.isBrokerUnreachable("paper-2") || len(connectivityAlerts(h.notify)) != 1 {
		t.Fatalf("paper-2 blocked = %v, connectivity alerts = %d; want still blocked and only its block alert",
			h.svc.isBrokerUnreachable("paper-2"), len(connectivityAlerts(h.notify)))
	}

	h.paper.set(errBroker503)
	h.ticks(9, 1, 10)
	if h.svc.isBrokerUnreachable("paper") {
		t.Error("paper blocked: its run did not restart on the tick where the broker answered both reads")
	}
	h.accepted(t, "paper", "after 9 further failures")
}

func alpacaAnswering(orders, positions int) func(*testing.T) (broker.Broker, commonv1.BrokerType) {
	return func(t *testing.T) (broker.Broker, commonv1.BrokerType) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			status := orders
			if strings.HasSuffix(r.URL.Path, "/positions") {
				status = positions
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`[]`))
		}))
		t.Cleanup(srv.Close)
		return broker.NewClient(broker.ClientConfig{APIKey: "k", APISecret: "s", PaperURL: srv.URL, LiveURL: "http://should-not-be-called", Paper: true}), alpacaBT
	}
}

// ibkrAnswering is a real IBKR client whose handshake answers lst (0 = success) and whose reads answer orders and positions.
func ibkrAnswering(lst, orders, positions int) func(*testing.T) (broker.Broker, commonv1.BrokerType) {
	return func(t *testing.T) (broker.Broker, commonv1.BrokerType) {
		h := &testdata.IBKRAuthHandler{Next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/positions/") {
				w.WriteHeader(positions)
				_, _ = w.Write([]byte(`[]`))
				return
			}
			w.WriteHeader(orders)
			_, _ = w.Write([]byte(`{"orders":[]}`))
		})}
		if lst != 0 {
			h.SetOverride(testdata.IBKRLSTPath, testdata.IBKRAuthOverride{Status: lst})
		}
		_, _, c, _ := ibkrAuthService(t, h, &config.Watcher{}, nil)
		return c, ibkrBT
	}
}

// A tick whose own lookups failed has checked nothing, so it never lifts a block (design D-18).
func TestBrokerUnreachable_FailedLookupDoesNotLift(t *testing.T) {
	cases := map[string]func(h *blockHarness){
		"order lookup": func(h *blockHarness) {
			h.paper.orders = []broker.BrokerOrder{{BrokerOrderID: "foreign-1", Status: "new"}}
			h.svc.reconcileOrderLookup = &fakeBrokerOrderLookup{err: errors.New("db unavailable")}
		},
		"position lookup": func(h *blockHarness) {
			h.paper.set(nil, broker.BrokerPosition{Symbol: "TSLA", Quantity: 5})
			h.svc.reconcilePositionLookup = &fakePositionQtyLookup{err: errors.New("db unavailable")}
		},
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			h := newBlockHarness()
			h.blockPaper(t)
			h.paper.set(nil)
			fail(h)
			h.ticks(3, 0, 10)
			if !h.svc.isBrokerUnreachable("paper") || h.svc.isAccountHalted("paper") || len(connectivityAlerts(h.notify)) != 1 {
				t.Fatalf("blocked = %v, halted = %v, connectivity alerts = %d; want still blocked, not halted, only the block alert",
					h.svc.isBrokerUnreachable("paper"), h.svc.isAccountHalted("paper"), len(connectivityAlerts(h.notify)))
			}
		})
	}
}

// @AC-80 @AC-81 — through the real adapters: rejected credentials and rate-limit refusals hold the
// run for ten ticks, while a 503 on the same path counts and blocks on the tenth.
// Red when removed: either sentinel case of brokerReadFailed, the adapters' typing of 401/403/429.
func TestBrokerUnreachable_CredentialAndRateLimitRefusalsDoNotCount_AC80_AC81(t *testing.T) {
	const ok = http.StatusOK
	cases := []struct {
		name        string
		client      func(*testing.T) (broker.Broker, commonv1.BrokerType)
		wantBlocked bool
	}{
		{"alpaca 401", alpacaAnswering(401, 401), false},
		{"alpaca 403", alpacaAnswering(403, 403), false},
		{"ibkr 401", ibkrAnswering(0, 401, 401), false},
		{"alpaca ListOrders 429", alpacaAnswering(429, ok), false},
		{"alpaca GetPositions 429", alpacaAnswering(ok, 429), false},
		{"ibkr handshake 429", ibkrAnswering(429, ok, ok), false},
		{"ibkr ListOrders 429", ibkrAnswering(0, 429, ok), false},
		{"ibkr GetPositions 429", ibkrAnswering(0, ok, 429), false},
		{"alpaca 503 is an outage", alpacaAnswering(503, 503), true},
		{"alpaca GetPositions 503 is an outage", alpacaAnswering(ok, 503), true},
		{"ibkr 503 is an outage", ibkrAnswering(0, 503, 503), true},
		{"ibkr handshake 503 is an outage", ibkrAnswering(503, ok, ok), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, bt := tc.client(t)
			notify := &fakeNotifyClient{}
			svc := newTestReconciliationService(
				map[string]brokerPoolEntry{"acct-1": {client: client, brokerType: int32(bt), userID: "u-1", isPaper: true, displayName: "Paper"}},
				&fakeReconciliationPortfolioClient{}, &recordingLedgerClient{}, notify, noopAccountRepo{},
			)
			for range 10 {
				svc.reconcileTick(context.Background(), 1, 10)
			}
			wantAlerts := map[bool]int{true: 1, false: 0}[tc.wantBlocked]
			if svc.isAccountHalted("acct-1") || svc.isBrokerUnreachable("acct-1") != tc.wantBlocked || len(connectivityAlerts(notify)) != wantAlerts {
				t.Errorf("after 10 ticks: halted = %v, blocked = %v, connectivity alerts = %d; want false, %v, %d",
					svc.isAccountHalted("acct-1"), svc.isBrokerUnreachable("acct-1"), len(connectivityAlerts(notify)), tc.wantBlocked, wantAlerts)
			}
		})
	}
}

// A blocked account whose credentials are known invalid is told to replace them.
func TestBrokerUnreachable_RefusalPointsAtInvalidCredentials(t *testing.T) {
	h := newBlockHarness()
	h.blockPaper(t)
	h.svc.credStatus["paper"] = credInvalid
	wantStatus(t, h.market(t, "paper"), codes.FailedPrecondition, "credentials")
	wantStatus(t, h.market(t, "paper"), codes.FailedPrecondition, unreachableMsg)
}

// @AC-82 — list, credential update and resume all report the block, and none of them lifts it.
func TestBrokerUnreachable_EveryAccountResponseReportsIt_AC82(t *testing.T) {
	refuseBrokerHTTP(t)
	h := newBlockHarness()
	h.blockPaper(t)

	updated, err := h.svc.UpdateBrokerAccountCredentials(callerCtx(t, false), "paper", "u-1", alpacaCredsJSON)
	if err != nil {
		t.Fatalf("UpdateBrokerAccountCredentials: %v", err)
	}
	resumed, err := h.svc.ResumeAccountSvc(adminCtx(), "paper", "checking", "admin-1")
	if err != nil {
		t.Fatalf("ResumeAccountSvc: %v", err)
	}
	for name, a := range map[string]*tradingv1.BrokerAccount{"list": h.listed(t, "paper"), "credential update": updated, "resume": resumed} {
		if !a.BrokerUnreachable || a.Halted {
			t.Errorf("%s: broker_unreachable = %v, halted = %v; want true and false", name, a.BrokerUnreachable, a.Halted)
		}
	}
	if a := h.listed(t, "live"); a.BrokerUnreachable {
		t.Error("list reports the live account as blocked")
	}
	wantStatus(t, h.market(t, "paper"), codes.FailedPrecondition, unreachableMsg)
}

// @AC-83 — a halt replaces the block: the two are never reported together and the halt error wins.
// Red when removed: the block delete in haltAccount.
func TestBrokerUnreachable_HaltClearsTheFlag_AC83(t *testing.T) {
	h := newBlockHarness()
	h.blockPaper(t)
	h.ticks(1, 1, 10)
	if len(h.svc.reconcileCandidates) != 1 {
		t.Fatalf("setup: runs = %v, want the blocked account's run", h.svc.reconcileCandidates)
	}
	h.svc.haltAccount(context.Background(), "paper", "u-1", "quantity_discrepancy: TSLA", haltReconcile)

	if a := h.listed(t, "paper"); !a.Halted || a.BrokerUnreachable {
		t.Errorf("listed halted = %v, broker_unreachable = %v; want true and false", a.Halted, a.BrokerUnreachable)
	}
	if len(h.svc.reconcileCandidates) != 0 {
		t.Errorf("runs after the halt = %v, want none", h.svc.reconcileCandidates)
	}
	err := h.market(t, "paper")
	wantStatus(t, err, codes.FailedPrecondition, "account is halted")
	if strings.Contains(err.Error(), "broker unreachable") {
		t.Errorf("error %q names the block on a halted account", err)
	}
}

// Resuming a halted account drops any run and block left for it.
func TestBrokerUnreachable_ResumeDropsTheRunAndTheBlock(t *testing.T) {
	h := newBlockHarness()
	h.blockPaper(t)
	h.ticks(1, 1, 10)
	h.repo.recs["paper"].Halted = true
	h.svc.halted["paper"] = true

	resumed, err := h.svc.ResumeAccountSvc(adminCtx(), "paper", "checked at the broker", "admin-1")
	if err != nil {
		t.Fatalf("ResumeAccountSvc: %v", err)
	}
	if resumed.Halted || resumed.BrokerUnreachable || len(h.svc.reconcileCandidates) != 0 {
		t.Errorf("after resume: halted = %v, broker_unreachable = %v, runs = %v; want false, false, none",
			resumed.Halted, resumed.BrokerUnreachable, h.svc.reconcileCandidates)
	}
}

// Deregistering drops the block and the run, so a re-used id starts clean.
func TestBrokerUnreachable_DeregisterDropsTheBlock(t *testing.T) {
	h := newBlockHarness()
	h.blockPaper(t)
	h.paper2.set(errBroker503)
	h.ticks(3, 1, 10)
	if len(h.svc.reconcileCandidates) != 2 {
		t.Fatalf("setup: runs = %v, want one per failing account", h.svc.reconcileCandidates)
	}
	for _, id := range []string{"paper", "paper-2"} {
		if err := h.svc.DeregisterBrokerAccountSvc(context.Background(), id, "u-1"); err != nil {
			t.Fatalf("DeregisterBrokerAccountSvc(%s): %v", id, err)
		}
	}
	if h.svc.isBrokerUnreachable("paper") || len(h.svc.reconcileCandidates) != 0 {
		t.Errorf("after deregister: blocked = %v, runs = %v; want neither", h.svc.isBrokerUnreachable("paper"), h.svc.reconcileCandidates)
	}
}

// @AC-84 — the block lives in memory only: a restarted service builds the run again.
func TestBrokerUnreachable_RestartClearsTheBlock_AC84(t *testing.T) {
	before := newBlockHarness()
	before.blockPaper(t)

	h := newBlockHarness()
	h.repo, h.svc.accountRepo = before.repo, before.repo
	h.paper.set(errBroker503)
	h.ticks(9, 1, 10)
	if h.listed(t, "paper").BrokerUnreachable {
		t.Fatal("broker_unreachable after tick 9 of the restarted service, want false")
	}
	h.ticks(1, 1, 10)
	if !h.listed(t, "paper").BrokerUnreachable {
		t.Fatal("broker_unreachable false after tick 10 of the restarted service, want true")
	}
}

func readKeys(recs []map[string]any, ns string) map[string]bool {
	out := map[string]bool{}
	for _, r := range recs {
		if r["msg"] == "config.read_key" && r["ns"] == ns {
			out[fmt.Sprint(r["key"])] = true
		}
	}
	return out
}

// @AC-51 (trading half) — with every broker failing, the poller blocks accounts and never reads
// platform.trading_state; no seam for writing it exists (Step 14's grep). The watcher logs each key's first read.
func TestReconcileTick_NeverTouchesThePlatformTradingState_AC51(t *testing.T) {
	logs := captureLogs(t)
	h := newBlockHarness()
	for _, b := range []*outageBroker{h.paper, h.paper2, h.live} {
		b.set(errBroker503)
	}
	h.ticks(12, 0, 2)
	for _, id := range []string{"paper", "paper-2", "live"} {
		if !h.svc.isBrokerUnreachable(id) {
			t.Errorf("%s is not blocked after 12 failed ticks", id)
		}
	}
	if got := readKeys(logs(), "platform"); len(got) != 0 {
		t.Errorf("the reconciliation ticks read platform keys %v, want none", got)
	}
	wantStatus(t, h.market(t, "paper"), codes.FailedPrecondition, unreachableMsg)
	h.paper.set(nil)
	h.ticks(1, 0, 2)
	h.accepted(t, "paper", "control")
	if !readKeys(logs(), "platform")["trading_state"] {
		t.Fatal("control: an accepted order did not log a read of platform.trading_state, so the probe proves nothing")
	}
}

// C-05 — the poller's own read uses the seeded key reconciliation.unreachable_ticks, default 10.
func TestReconcileOnce_ReadsUnreachableTicks(t *testing.T) {
	intRow := func(n int64) *configv1.ConfigValue {
		return &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: n}}
	}
	cases := []struct {
		name    string
		rows    map[string]*configv1.ConfigValue
		blockOn int
	}{
		{"seeded 3", map[string]*configv1.ConfigValue{"reconciliation.unreachable_ticks": intRow(3)}, 3},
		{"no row reads the default 10", map[string]*configv1.ConfigValue{}, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			h := newBlockHarness()
			h.svc.cfgW = config.MustSnapshotWatcher("trading", tc.rows)
			h.paper.set(errBroker503)
			for tick := 1; tick <= tc.blockOn; tick++ {
				h.svc.reconcileOnce(context.Background())
				if got, want := h.svc.isBrokerUnreachable("paper"), tick == tc.blockOn; got != want {
					t.Fatalf("after tick %d: blocked = %v, want %v", tick, got, want)
				}
			}
			if keys := readKeys(logs(), "trading"); !keys["reconciliation.unreachable_ticks"] || !keys["reconciliation.grace_ticks"] {
				t.Errorf("keys read through the trading watcher = %v, want both tick counts", keys)
			}
		})
	}
}

// D-19 — a cancelled parent context ends the tick at once: nothing is counted and no further account is read.
func TestReconcileTick_CancelledContextCountsNothing(t *testing.T) {
	h := newBlockHarness()
	brokers := []*outageBroker{h.paper, h.paper2, h.live}
	for _, b := range brokers {
		b.set(context.Canceled)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 3 {
		h.svc.reconcileTick(ctx, 0, 1)
	}
	lists := 0
	for _, b := range brokers {
		n, _, _, _ := b.count()
		lists += n
	}
	if lists != 3 {
		t.Errorf("broker reads over 3 cancelled ticks = %d, want 3 (each tick returns at its first read)", lists)
	}
	for _, id := range []string{"paper", "paper-2", "live"} {
		if h.svc.isBrokerUnreachable(id) {
			t.Errorf("%s was blocked by a cancelled tick", id)
		}
	}
	if n := len(connectivityAlerts(h.notify)); n != 0 {
		t.Errorf("connectivity alerts = %d, want 0", n)
	}
}

// A halted account's failed reads are never counted, so it is never also blocked.
func TestBrokerUnreachable_HaltedAccountIsNeverBlocked(t *testing.T) {
	h := newBlockHarness()
	h.svc.halted["paper"] = true
	h.paper.set(errBroker503)
	h.ticks(1, 1, 10)
	if lists, _, _, _ := h.paper.count(); lists != 1 {
		t.Fatalf("setup: broker reads = %d, want the halted account polled once", lists)
	}
	if h.svc.isBrokerUnreachable("paper") || len(h.svc.reconcileCandidates) != 0 || len(connectivityAlerts(h.notify)) != 0 {
		t.Errorf("halted account: blocked = %v, runs = %v, connectivity alerts = %d; want none",
			h.svc.isBrokerUnreachable("paper"), h.svc.reconcileCandidates, len(connectivityAlerts(h.notify)))
	}
}

// D-30 — every BrokerAccount field is set by the mapper or exempted here by name: a new proto field fails this test.
func TestRecordToProtoAccount_SetsEveryField_D30(t *testing.T) {
	exempt := map[string]bool{}
	now := time.Now()
	got := recordToProtoAccount(&repository.BrokerAccountRecord{
		ID: "acct-1", DisplayName: "Alpaca paper", UserID: "u-1", BrokerType: int32(alpacaBT), IsPaper: true, IsActive: true,
		CredentialStatus: credOK, CredentialCheckedAt: &now,
		Halted: true, HaltReason: "r", HaltedAt: &now, HaltSource: haltReconcile,
	}, true).ProtoReflect()
	fields := got.Descriptor().Fields()
	for i := range fields.Len() {
		if f := fields.Get(i); !got.Has(f) && !exempt[string(f.Name())] {
			t.Errorf("BrokerAccount.%s is not set by recordToProtoAccount and not exempted", f.Name())
		}
	}
}
