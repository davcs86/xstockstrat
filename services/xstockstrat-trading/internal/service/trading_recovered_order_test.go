package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/repository"
)

// Feature 404: an order whose broker answer was lost is linked to the broker's order.

// finderBroker is an Alpaca-like broker that also answers a read by client order id and a position read.
type finderBroker struct {
	*fakeBroker
	findFn    func(clientOrderID string) (*broker.BrokerOrder, error)
	positions []broker.BrokerPosition
	found     []string
}

func (f *finderBroker) GetOrderByClientOrderID(_ context.Context, id string) (*broker.BrokerOrder, error) {
	f.found = append(f.found, id)
	return f.findFn(id)
}

func (f *finderBroker) GetPositions(context.Context) ([]broker.BrokerPosition, error) {
	return f.positions, nil
}

// savingDB keeps the broker order id and status of the last saved order.
type savingDB struct {
	execOnlyDB
	mu     sync.Mutex
	fail   error
	id     string
	status string
}

func (d *savingDB) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fail != nil {
		return pgconn.CommandTag{}, d.fail
	}
	d.id, d.status = args[2].(string), args[6].(string)
	return pgconn.CommandTag{}, nil
}

func (d *savingDB) saved() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.id + " " + d.status
}

type unknownIntentRepo struct{ *memIntentRepo }

func (r unknownIntentRepo) ListUnknownForAccount(context.Context, string) ([]*repository.OrderIntentRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*repository.OrderIntentRecord
	for _, rec := range r.recs {
		if rec.State == repository.IntentStateUnknown {
			cp := *rec
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r unknownIntentRepo) ResolveUnknownIntent(_ context.Context, id string, state int16, _ []byte) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.recs[id].State != repository.IntentStateUnknown {
		return false, nil
	}
	r.recs[id].State = state
	return true, nil
}

type lostOrderHarness struct {
	*rlFakeHarness
	fb   *finderBroker
	db   *savingDB
	legs *fakeBrokerOrderLookup
	net  *fakePositionQtyLookup
}

func listedB1(status string, filled float64) broker.BrokerOrder {
	return broker.BrokerOrder{BrokerOrderID: "b-1", ClientOrderID: "xss-c-1", Status: status, FilledQty: filled, FilledAvgPrice: 99.5 * min(filled, 1)}
}

// newLostOrderHarness holds "ord-1" with no broker order id and its placement "c-1" in the given state.
func newLostOrderHarness(state int16, listed ...broker.BrokerOrder) *lostOrderHarness {
	fb := &finderBroker{fakeBroker: &fakeBroker{
		listOrdersFn: func(context.Context) ([]broker.BrokerOrder, error) { return listed, nil },
	}}
	h := &lostOrderHarness{rlFakeHarness: newRLFakeHarness(fb), fb: fb, db: &savingDB{},
		legs: &fakeBrokerOrderLookup{known: map[string]bool{}}, net: &fakePositionQtyLookup{net: map[string]float64{}}}
	h.svc.repo = repository.NewTradingRepoWithDB(h.db)
	h.svc.portfolio, h.svc.accountRepo = &fakeReconciliationPortfolioClient{}, noopAccountRepo{}
	h.svc.reconcileOrderLookup, h.svc.reconcilePositionLookup = h.legs, h.net
	h.svc.reconcileCandidates, h.svc.brokerUnreachable = map[string]int{}, map[string]time.Time{}
	h.svc.orderIntentRepo = unknownIntentRepo{h.intents}
	order := storedOrder(h.rlFakeHarness)
	order.ClientOrderId, order.BrokerOrderId, order.Symbol = "c-1", "", "AAPL"
	order.IntentState = tradingv1.IntentState_INTENT_STATE_PENDING
	h.setPlacement(state)
	return h
}

func (h *lostOrderHarness) setPlacement(state int16) {
	h.intents.mu.Lock()
	defer h.intents.mu.Unlock()
	h.intents.recs["c-1"] = &repository.OrderIntentRecord{IntentID: "c-1", OrderID: "ord-1", BrokerAccountID: "acct-1", State: state}
}

func (h *lostOrderHarness) placement(t *testing.T) int16 {
	t.Helper()
	rec, err := h.intents.GetIntentByID(context.Background(), "c-1")
	if err != nil {
		t.Fatal(err)
	}
	return rec.State
}

func (h *lostOrderHarness) reconcile() { h.svc.reconcileTick(context.Background(), 1, 10) }

func (h *lostOrderHarness) cancel() (*tradingv1.CancelOrderResponse, error) {
	return h.svc.CancelOrder(ctxAsUser("user-1"), &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
}

func (h *lostOrderHarness) want(t *testing.T, id string, status tradingv1.OrderStatus) {
	t.Helper()
	if got := storedOrder(h.rlFakeHarness); got.BrokerOrderId != id || got.Status != status {
		t.Fatalf("ord-1 = broker id %q, %v; want %q, %v", got.BrokerOrderId, got.Status, id, status)
	}
}

func TestReconcile_LinksFoundOrderAndTracksItsFill_F404_AC1(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStateUnknown, listedB1("done_for_day", 0))
	h.reconcile()
	if h.db.saved() != "b-1 new" || h.placement(t) != repository.IntentStateUnknown {
		t.Fatalf("undecided status: saved %q, placement state %d; want the link saved and the outcome unknown", h.db.saved(), h.placement(t))
	}

	h = newLostOrderHarness(repository.IntentStateUnknown, listedB1("filled", 10))
	h.reconcile()
	h.want(t, "b-1", tradingv1.OrderStatus_ORDER_STATUS_NEW)
	if h.db.saved() != "b-1 new" || h.placement(t) != repository.IntentStateCompleted {
		t.Fatalf("saved %q, placement state %d; want the link saved and COMPLETED", h.db.saved(), h.placement(t))
	}
	h.fb.getOrderFn = func(context.Context, string) (*broker.BrokerOrder, error) {
		bo := listedB1("filled", 10)
		return &bo, nil
	}
	h.svc.pollFills(context.Background())
	h.want(t, "b-1", tradingv1.OrderStatus_ORDER_STATUS_FILLED)
	if got := storedOrder(h.rlFakeHarness); got.FilledQty != 10 || got.FilledAvgPrice != 99.5 {
		t.Fatalf("fill = %v at %v, want 10 at 99.5", got.FilledQty, got.FilledAvgPrice)
	}
}

func TestReconcile_FoundOrderDoesNotHalt_F404_AC2(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStatePending, listedB1("new", 0))
	h.reconcile()
	h.setPlacement(repository.IntentStateUnknown)
	h.reconcile()
	h.want(t, "b-1", tradingv1.OrderStatus_ORDER_STATUS_NEW)
	if h.svc.isAccountHalted("acct-1") {
		t.Fatal("the account halted over its own order")
	}
}

func TestReconcile_FoundFilledOrderDoesNotHalt_F404_AC8(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStatePending, listedB1("filled", 10),
		broker.BrokerOrder{BrokerOrderID: "leg-s", Status: "new"}, broker.BrokerOrder{BrokerOrderID: "leg-t", Status: "new"})
	h.fb.positions = []broker.BrokerPosition{{Symbol: "AAPL", Quantity: 10}}
	h.reconcile()
	h.setPlacement(repository.IntentStateUnknown)
	h.reconcile()
	h.want(t, "b-1", tradingv1.OrderStatus_ORDER_STATUS_NEW)
	if h.svc.isAccountHalted("acct-1") || len(h.svc.reconcileCandidates) != 0 {
		t.Fatalf("halted = %v, open mismatches = %v; want none after the link", h.svc.isAccountHalted("acct-1"), h.svc.reconcileCandidates)
	}

	h.fb.getOrderFn = func(context.Context, string) (*broker.BrokerOrder, error) {
		bo := listedB1("filled", 10)
		return &bo, nil
	}
	h.svc.pollFills(context.Background())
	h.legs.known["leg-s"], h.legs.known["leg-t"], h.net.net["AAPL"] = true, true, 10
	h.reconcile()
	if h.svc.isAccountHalted("acct-1") || len(h.svc.reconcileCandidates) != 0 {
		t.Fatalf("halted = %v, open mismatches = %v; want none after the fill check", h.svc.isAccountHalted("acct-1"), h.svc.reconcileCandidates)
	}
}

func TestReconcile_LinkIsSavedBeforeTheOutcome_F404_AC3(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStateUnknown, listedB1("new", 0))
	h.db.fail = errors.New("db unavailable")
	h.reconcile()
	if h.placement(t) != repository.IntentStateUnknown {
		t.Fatalf("placement state = %d, want UNKNOWN while the link is not saved", h.placement(t))
	}
	h.db.fail = nil
	h.reconcile()
	if h.db.saved() != "b-1 new" || h.placement(t) != repository.IntentStateCompleted {
		t.Fatalf("saved %q, placement state %d; want the link saved and COMPLETED", h.db.saved(), h.placement(t))
	}
}

func TestReconcile_LinksOnlyAnOpenUnlinkedOrder_F404_AC4(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		status   tradingv1.OrderStatus
	}{
		{"edited to b-2", "b-2", tradingv1.OrderStatus_ORDER_STATUS_NEW},
		{"canceled here", "", tradingv1.OrderStatus_ORDER_STATUS_CANCELED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newLostOrderHarness(repository.IntentStateUnknown, listedB1("new", 0))
			h.svc.updateOrder(storedOrder(h.rlFakeHarness), func(o *tradingv1.Order) { o.BrokerOrderId, o.Status = tc.id, tc.status })
			h.reconcile()
			h.want(t, tc.id, tc.status)
		})
	}
}

func TestCancelOrder_UnlinkedOrderReachesBroker_F404_AC5(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStatePending)
	h.fb.findFn = func(string) (*broker.BrokerOrder, error) { bo := listedB1("new", 0); return &bo, nil }
	resp, err := h.cancel()
	if err != nil || !resp.Success {
		t.Fatalf("cancel = %+v, err = %v", resp, err)
	}
	if fmt.Sprint(h.fb.found, h.fb.cancelOrderCalls) != "[xss-c-1] [b-1]" {
		t.Fatalf("lookups %v, cancels %v; want xss-c-1 and b-1", h.fb.found, h.fb.cancelOrderCalls)
	}
	h.want(t, "b-1", tradingv1.OrderStatus_ORDER_STATUS_CANCELED)
}

func TestCancelOrder_UndecidedIsRefusedAndRepeatable_F404_AC6(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state int16
		err   error
		code  codes.Code
		want  string
	}{
		{"placement under way", repository.IntentStatePending, broker.ErrOrderNotFound, codes.FailedPrecondition, "still being sent"},
		{"broker cannot be read", repository.IntentStateUnknown, errors.New("status 503"), codes.Unavailable, "could not be read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newLostOrderHarness(tc.state)
			h.fb.findFn = func(string) (*broker.BrokerOrder, error) { return nil, tc.err }
			for range 2 {
				_, err := h.cancel()
				wantCodeContaining(t, err, tc.code, tc.want)
			}
			h.want(t, "", tradingv1.OrderStatus_ORDER_STATUS_NEW)
			if len(h.fb.found) != 2 || h.intentCount() != 1 {
				t.Fatalf("lookups = %d, intents = %d; want 2 and only the placement", len(h.fb.found), h.intentCount())
			}
		})
	}
}

func TestCancelOrder_AbsentAtBrokerIsCanceledHere_F404_AC7(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStateUnknown)
	h.fb.findFn = func(string) (*broker.BrokerOrder, error) { return nil, broker.ErrOrderNotFound }
	if resp, err := h.cancel(); err != nil || !resp.Success || len(h.fb.found) != 1 || len(h.fb.cancelOrderCalls) != 0 {
		t.Fatalf("cancel = %+v, err = %v, lookups %v, broker cancels %v", resp, err, h.fb.found, h.fb.cancelOrderCalls)
	}
	h.want(t, "", tradingv1.OrderStatus_ORDER_STATUS_CANCELED)
}

// placeLost places a fresh order through the real path; the broker answers with submit.
func placeLost(h *lostOrderHarness, submit func(orderID string) (*broker.BrokerOrder, error)) (string, error) {
	h.svc.orders, h.intents.recs = map[string]*tradingv1.Order{}, map[string]*repository.OrderIntentRecord{}
	var id string
	h.fb.submitOrderFn = func(context.Context, broker.OrderRequest) (*broker.BrokerOrder, error) {
		h.svc.mu.Lock()
		for id = range h.svc.orders {
		}
		h.svc.mu.Unlock()
		return submit(id)
	}
	accounts := h.svc.accountRepo
	h.svc.accountRepo = nil // noopAccountRepo has no account read; without a store the pool entry decides
	_, err := h.svc.PlaceOrder(ctxAsUser("u-1"), placeReq())
	h.svc.accountRepo = accounts
	return id, err
}

func TestPlaceOrder_LateAnswerKeepsTheLink_F404_AC9(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer func() (*broker.BrokerOrder, error)
	}{
		{"accepted, nothing filled", func() (*broker.BrokerOrder, error) { bo := listedB1("new", 0); return &bo, nil }},
		{"a timeout", func() (*broker.BrokerOrder, error) { return nil, context.DeadlineExceeded }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newLostOrderHarness(repository.IntentStatePending)
			filled := func() (*broker.BrokerOrder, error) { bo := listedB1("filled", 10); return &bo, nil }
			h.fb.findFn = func(string) (*broker.BrokerOrder, error) { return filled() }
			h.fb.getOrderFn = func(context.Context, string) (*broker.BrokerOrder, error) { return filled() }
			h.fb.cancelOrderFn = func(context.Context, string) error { return broker.ErrOrderNotCancelable }
			id, _ := placeLost(h, func(orderID string) (*broker.BrokerOrder, error) {
				if resp, err := h.svc.CancelOrder(ctxAsUser("u-1"), &tradingv1.CancelOrderRequest{OrderId: orderID}); err != nil || resp.Success {
					t.Errorf("cancel of a filled order = %+v, err = %v", resp, err)
				}
				return tc.answer()
			})
			h.svc.pollFills(context.Background())
			got := h.svc.orders[id]
			if got.BrokerOrderId != "b-1" || got.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || got.FilledQty != 10 || got.FilledAvgPrice != 99.5 {
				t.Fatalf("order = %+v, want FILLED 10 at 99.5 on b-1", got)
			}
			if h.db.saved() != "b-1 filled" {
				t.Fatalf("saved %q, want the filled order", h.db.saved())
			}
			waitForLedgerEvents(t, h.ledger, 4)
			if n := len(eventsOfType(h.ledger, "order.filled")); n != 1 {
				t.Fatalf("order.filled events = %d, want 1", n)
			}
		})
	}
}

func TestPlaceOrder_UnsavedAcceptedOrderIsRecovered_F404_AC10(t *testing.T) {
	h := newLostOrderHarness(repository.IntentStatePending, listedB1("new", 0))
	h.db.fail = errors.New("db unavailable")
	if _, err := placeLost(h, func(string) (*broker.BrokerOrder, error) { bo := listedB1("new", 0); return &bo, nil }); err != nil {
		t.Fatalf("place: %v", err)
	}
	if h.placement(t) != repository.IntentStatePending {
		t.Fatalf("placement state = %d, want PENDING while the order is not saved", h.placement(t))
	}
	h.db.fail = nil
	h.intents.recs["c-1"].State = repository.IntentStateUnknown
	h.reconcile()
	if h.db.saved() != "b-1 new" || h.placement(t) != repository.IntentStateCompleted {
		t.Fatalf("saved %q, placement state %d; want the order saved and COMPLETED", h.db.saved(), h.placement(t))
	}
}
