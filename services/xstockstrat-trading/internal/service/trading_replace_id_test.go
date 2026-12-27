package service

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
)

// Feature 390 FR-18: an order edited in xstockstrat stays linked to its broker order.

// editHarness is newRLFakeHarness over the Alpaca account; live makes the account and "ord-1" live.
func editHarness(t *testing.T, fb *fakeBroker, live bool) (*rlFakeHarness, context.Context) {
	t.Helper()
	h := newRLFakeHarness(fb)
	if !live {
		return h, ctxAsUser("user-1")
	}
	h.svc.cfg = &config.Config{LiveTradingEnabled: true}
	h.svc.brokers["acct-1"] = brokerPoolEntry{client: fb, brokerType: int32(alpacaBT), userID: "u-1"}
	storedOrder(h).TradingMode = modeLive
	return h, headerCtx(t, "user-1", "8")
}

// answeringReplace answers every broker edit with the given order and records the id it was sent for.
func answeringReplace(answer *broker.BrokerOrder, sentFor *[]string) *fakeBroker {
	return &fakeBroker{replaceOrderFn: func(_ context.Context, id string, _ broker.OrderRequest) (*broker.BrokerOrder, error) {
		*sentFor = append(*sentFor, id)
		return answer, nil
	}}
}

func eventsOfType(l *recordingLedgerClient, eventType string) []*ledgerv1.AppendEventRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []*ledgerv1.AppendEventRequest
	for _, e := range l.events {
		if e.EventType == eventType {
			out = append(out, e)
		}
	}
	return out
}

func wantReplacedIDs(t *testing.T, l *recordingLedgerClient, current, previous string) {
	t.Helper()
	evs := eventsOfType(l, "order.replaced")
	if len(evs) != 1 {
		t.Fatalf("order.replaced events = %d, want 1", len(evs))
	}
	f := evs[0].Payload.GetFields()
	if got, prev := f["broker_order_id"].GetStringValue(), f["previous_broker_order_id"].GetStringValue(); got != current || prev != previous {
		t.Fatalf("order.replaced broker_order_id = %q, previous_broker_order_id = %q; want %q and %q", got, prev, current, previous)
	}
}

// @AC-142: the new broker id is adopted, stored, published, polled and cancelled.
func TestReplaceOrder_AdoptsNewBrokerID_F390_AC142(t *testing.T) {
	var sentFor []string
	fb := answeringReplace(&broker.BrokerOrder{BrokerOrderID: "b-2", Status: "accepted"}, &sentFor)
	fb.getOrderFn = func(_ context.Context, id string) (*broker.BrokerOrder, error) {
		return &broker.BrokerOrder{BrokerOrderID: id, Status: "new"}, nil
	}
	h, ctx := editHarness(t, fb, false)
	req := &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 7}

	order, err := h.svc.ReplaceOrder(ctx, req)
	if err != nil || order.BrokerOrderId != "b-2" || order.Qty != 7 {
		t.Fatalf("replace: order = %+v, err = %v; want broker order id b-2 and quantity 7", order, err)
	}
	if got := storedOrder(h); got.BrokerOrderId != "b-2" || got.Qty != 7 {
		t.Fatalf("tracked order = %+v, want broker order id b-2 and quantity 7", got)
	}
	if !reflect.DeepEqual(sentFor, []string{"b-1"}) {
		t.Fatalf("broker edits were sent for %v, want [b-1]", sentFor)
	}
	waitForLedgerEvents(t, h.ledger, 1)
	wantReplacedIDs(t, h.ledger, "b-2", "b-1")

	intentID, _, err := deriveReplaceCancelIntentID(req)
	if err != nil {
		t.Fatalf("derive intent id: %v", err)
	}
	rec, _ := h.intents.GetIntentByID(context.Background(), intentID)
	var stored tradingv1.Order
	if err := protojson.Unmarshal(rec.LatestResponse, &stored); err != nil || stored.BrokerOrderId != "b-2" {
		t.Fatalf("stored result of the edit: broker order id = %q, err = %v; want b-2", stored.BrokerOrderId, err)
	}
	if replay, err := h.svc.ReplaceOrder(ctx, req); err != nil || replay.BrokerOrderId != "b-2" || len(sentFor) != 1 {
		t.Fatalf("identical replay: order = %+v, err = %v, broker edits = %d; want the stored b-2 and still 1", replay, err, len(sentFor))
	}

	h.svc.pollFills(context.Background())
	if _, gets := fb.calls(); !reflect.DeepEqual(gets, []string{"b-2"}) {
		t.Fatalf("fill poll read %v, want [b-2]", gets)
	}
	resp, err := h.svc.CancelOrder(ctx, &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
	if err != nil || !resp.Success {
		t.Fatalf("cancel: resp = %+v, err = %v", resp, err)
	}
	fb.mu.Lock()
	cancels := append([]string(nil), fb.cancelOrderCalls...)
	fb.mu.Unlock()
	if !reflect.DeepEqual(cancels, []string{"b-2"}) {
		t.Fatalf("cancels were sent for %v, want [b-2]", cancels)
	}
	waitForLedgerEvents(t, h.ledger, 2)
}

// @AC-148: an edit answered with the same id, no id or no order keeps the current broker id.
func TestReplaceOrder_SameOrEmptyIDKeepsCurrent_F390_AC148(t *testing.T) {
	for name, answer := range map[string]*broker.BrokerOrder{
		"same id":  {BrokerOrderID: "777"},
		"empty id": {},
		"no order": nil,
	} {
		t.Run(name, func(t *testing.T) {
			var sentFor []string
			h := replaceTIFHarness(answeringReplace(answer, &sentFor), ibkrBT)
			storedOrder(h).BrokerOrderId = "777"

			order, err := h.svc.ReplaceOrder(ctxAsUser("user-1"), &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 7})
			if err != nil || order.BrokerOrderId != "777" || order.Qty != 7 {
				t.Fatalf("replace: order = %+v, err = %v; want broker order id 777 and quantity 7", order, err)
			}
			if !reflect.DeepEqual(sentFor, []string{"777"}) {
				t.Fatalf("broker edits were sent for %v, want [777]", sentFor)
			}
			waitForLedgerEvents(t, h.ledger, 1)
			wantReplacedIDs(t, h.ledger, "777", "777")
		})
	}
}

const (
	refusedPartlyFilled = "order ord-1 is partly filled and cannot be edited at Alpaca; cancel it and place a new order"
	refusedStopPrice    = "order ord-1 carries a stop price and cannot be edited at Alpaca; cancel it and place a new order"
)

// @AC-146: an edit xstockstrat cannot follow safely is refused before anything is recorded or sent.
func TestReplaceOrder_RefusedEdits_F390_AC146(t *testing.T) {
	for _, tc := range []struct {
		name      string
		orderType tradingv1.OrderType
		status    tradingv1.OrderStatus
		live      bool
		stopPrice float64
		want      string
	}{
		{"limit partly filled, paper", tradingv1.OrderType_ORDER_TYPE_LIMIT, tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, false, 0, refusedPartlyFilled},
		{"limit partly filled, live", tradingv1.OrderType_ORDER_TYPE_LIMIT, tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, true, 0, refusedPartlyFilled},
		{"market with stop price, paper", tradingv1.OrderType_ORDER_TYPE_MARKET, tradingv1.OrderStatus_ORDER_STATUS_NEW, false, 95, refusedStopPrice},
		{"limit with stop price, live", tradingv1.OrderType_ORDER_TYPE_LIMIT, tradingv1.OrderStatus_ORDER_STATUS_NEW, true, 95, refusedStopPrice},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No replace hook: a broker edit would panic.
			h, ctx := editHarness(t, &fakeBroker{}, tc.live)
			o := storedOrder(h)
			o.OrderType, o.Status, o.StopPrice = tc.orderType, tc.status, tc.stopPrice

			_, err := h.svc.ReplaceOrder(ctx, &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 7})
			if grpcstatus.Code(err) != codes.FailedPrecondition || grpcstatus.Convert(err).Message() != tc.want {
				t.Fatalf("error = %v, want FailedPrecondition %q", err, tc.want)
			}
			if h.intentCount() != 0 || h.execCount() != 0 {
				t.Fatalf("intent rows = %d, order writes = %d; want none", h.intentCount(), h.execCount())
			}
			if got := storedOrder(h); got.Qty != 10 || got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
				t.Fatalf("order after the refusal = %+v, want quantity 10 and intent state COMPLETED", got)
			}
		})
	}
}

// D-57b / D-58.2 boundaries: stop-type orders, orders without a stop price and IBKR orders stay editable.
func TestReplaceOrder_EditsStillAllowed_F390(t *testing.T) {
	for _, tc := range []struct {
		name       string
		brokerType commonv1.BrokerType
		orderType  tradingv1.OrderType
		status     tradingv1.OrderStatus
		stopPrice  float64
	}{
		{"alpaca stop", alpacaBT, tradingv1.OrderType_ORDER_TYPE_STOP, tradingv1.OrderStatus_ORDER_STATUS_NEW, 95},
		{"alpaca stop limit", alpacaBT, tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT, tradingv1.OrderStatus_ORDER_STATUS_NEW, 95},
		{"alpaca trailing stop", alpacaBT, tradingv1.OrderType_ORDER_TYPE_TRAILING_STOP, tradingv1.OrderStatus_ORDER_STATUS_NEW, 95},
		{"alpaca limit without a stop price", alpacaBT, tradingv1.OrderType_ORDER_TYPE_LIMIT, tradingv1.OrderStatus_ORDER_STATUS_NEW, 0},
		{"alpaca market without a stop price", alpacaBT, tradingv1.OrderType_ORDER_TYPE_MARKET, tradingv1.OrderStatus_ORDER_STATUS_NEW, 0},
		{"ibkr limit partly filled", ibkrBT, tradingv1.OrderType_ORDER_TYPE_LIMIT, tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, 0},
		{"ibkr market with stop price", ibkrBT, tradingv1.OrderType_ORDER_TYPE_MARKET, tradingv1.OrderStatus_ORDER_STATUS_NEW, 95},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fb, reqs := replaceRecorder()
			h := replaceTIFHarness(fb, tc.brokerType)
			o := storedOrder(h)
			o.OrderType, o.Status, o.StopPrice = tc.orderType, tc.status, tc.stopPrice

			order, err := h.svc.ReplaceOrder(ctxAsUser("user-1"), &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 7})
			if err != nil || order.Qty != 7 || len(*reqs) != 1 {
				t.Fatalf("replace: order = %+v, err = %v, broker edits = %d; want quantity 7 and one broker edit", order, err, len(*reqs))
			}
			waitForLedgerEvents(t, h.ledger, 1)
		})
	}
}

// upsertArgsDB keeps the bind arguments of every trading.orders upsert.
type upsertArgsDB struct {
	execOnlyDB
	mu      sync.Mutex
	upserts [][]any
}

func (d *upsertArgsDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO trading.orders") {
		d.mu.Lock()
		d.upserts = append(d.upserts, args)
		d.mu.Unlock()
	}
	return pgconn.CommandTag{}, nil
}

// @AC-144 (service half; the reload is trading_repo_edit_dbtest_test.go): the edit's write carries
// the new broker id, quantity, limit price and time in force.
func TestReplaceOrder_EditedValuesAreWritten_F390_AC144(t *testing.T) {
	var sentFor []string
	h, ctx := editHarness(t, answeringReplace(&broker.BrokerOrder{BrokerOrderID: "b-2"}, &sentFor), false)
	db := &upsertArgsDB{}
	h.svc.repo = repository.NewTradingRepoWithDB(db)
	gtc := tradingv1.TimeInForce_TIME_IN_FORCE_GTC

	if _, err := h.svc.ReplaceOrder(ctx, &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 7, LimitPrice: 99.5, TimeInForce: &gtc}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	waitForLedgerEvents(t, h.ledger, 1)
	db.mu.Lock()
	defer db.mu.Unlock()
	if len(db.upserts) != 1 {
		t.Fatalf("order writes = %d, want 1", len(db.upserts))
	}
	// UpsertOrder binds: $3 broker_order_id, $8 qty, $10 limit_price, $13 time_in_force.
	args := db.upserts[0]
	if got, want := []any{args[2], args[7], args[9], args[12]}, []any{"b-2", 7.0, 99.5, "gtc"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("written broker id, quantity, limit price, time in force = %v, want %v", got, want)
	}
}

// Feature 413 @AC-8: a fill of the original that is read while the edit is on its way counts once, for the
// whole order, whichever of the two is stored first.
func TestReplaceOrder_FillReadDuringTheEdit_F413_AC8(t *testing.T) {
	fill := &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "filled", Qty: 10, FilledQty: 10, FilledAvgPrice: 99.5}
	reads := func(_ context.Context, id string) (*broker.BrokerOrder, error) {
		if id == "b-2" {
			return &broker.BrokerOrder{BrokerOrderID: "b-2", Status: "rejected", Replaces: "b-1", Qty: 7}, nil
		}
		return fill, nil
	}
	edit := func(h *rlFakeHarness) {
		if _, err := h.svc.ReplaceOrder(ctxAsUser("user-1"), &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 7}); err != nil {
			t.Fatalf("ReplaceOrder: %v", err)
		}
	}
	accepted := &broker.BrokerOrder{BrokerOrderID: "b-2", Status: "pending_new"}
	want := func(t *testing.T, h *rlFakeHarness, replaced int) {
		t.Helper()
		pollTimes(h, 2)
		if got := storedOrder(h); got.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || got.BrokerOrderId != "b-1" || got.Qty != 10 || got.FilledQty != 10 {
			t.Fatalf("ord-1 = %+v, want FILLED 10 of 10 on b-1", got)
		}
		wantEvents(t, h, map[string]int{"order.filled": 1, "order.replaced": replaced, "order.replace_rejected": replaced, "order.rejected": 0})
		if qty := eventsOfType(h.ledger, "order.filled")[0].Payload.GetFields()["qty"].GetNumberValue(); qty != 10 {
			t.Fatalf("order.filled qty = %v, want 10", qty)
		}
	}
	t.Run("fill stored first", func(t *testing.T) {
		var h *rlFakeHarness
		fb := &fakeBroker{getOrderFn: reads}
		h = newRLFakeHarness(fb)
		storedOrder(h).Qty = 10
		fb.replaceOrderFn = func(context.Context, string, broker.OrderRequest) (*broker.BrokerOrder, error) {
			pollTimes(h, 1)
			return accepted, nil
		}
		edit(h)
		want(t, h, 0)
	})
	t.Run("edit stored first", func(t *testing.T) {
		var h *rlFakeHarness
		edited := false
		fb := &fakeBroker{
			replaceOrderFn: func(context.Context, string, broker.OrderRequest) (*broker.BrokerOrder, error) { return accepted, nil },
			getOrderFn: func(ctx context.Context, id string) (*broker.BrokerOrder, error) {
				if !edited {
					edited = true
					edit(h)
				}
				return reads(ctx, id)
			},
		}
		h = newRLFakeHarness(fb)
		storedOrder(h).Qty = 10
		pollTimes(h, 1)
		want(t, h, 1)
	})
}
