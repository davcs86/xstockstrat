package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
)

// Regression suite for docs/reports/2026-10-02-alpaca-cancel-422-defect.md (pruned 2026-10-05; git
// show 2ce8de0a:<path>): a broker "not cancelable" answer is resolved from the broker's own order
// state, never assumed CANCELED.

func notCancelableSvc(fb *fakeBroker, bracket *fakeBracketRepo) (*TradingService, *tradingv1.Order) {
	order := &tradingv1.Order{
		OrderId: "ord-1", UserId: "user-1", AccountId: "acct-1", BrokerOrderId: "brk-order-1",
		Qty: 10, Status: tradingv1.OrderStatus_ORDER_STATUS_NEW,
	}
	if bracket == nil {
		bracket = &fakeBracketRepo{}
	}
	return &TradingService{
		cfgW: &config.Watcher{}, platformCfgW: &config.Watcher{}, repo: repository.NewTradingRepoWithDB(execOnlyDB{}), orderIntentRepo: &fakeOrderIntentRepo{}, bracketRepo: bracket, ledger: &fakeLedgerClient{}, notify: &fakeNotifyClient{},
		brokers: map[string]brokerPoolEntry{"acct-1": {client: fb, brokerType: int32(commonv1.BrokerType_BROKER_TYPE_ALPACA), isPaper: true}},
		orders:  map[string]*tradingv1.Order{"ord-1": order},
	}, order
}

func notCancelable(context.Context, string) error { return broker.ErrOrderNotCancelable }

func TestCancelOrder_NotCancelable_BrokerFilled_AdoptsFillNotCanceled(t *testing.T) {
	bracket := &fakeBracketRepo{
		byID: map[string]*repository.OrderBracketRecord{
			"brk-1": {ID: "brk-1", OrderID: "ord-1", Status: bracketStatusActive, StopLegOrderID: "leg-stop", TakeProfitLegOrderID: "leg-tp"},
		},
	}
	bracket.byOrder = map[string]*repository.OrderBracketRecord{"ord-1": bracket.byID["brk-1"]}
	fb := &fakeBroker{
		cancelOrderFn: notCancelable,
		getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{BrokerOrderID: "brk-order-1", Status: "filled", FilledQty: 10, FilledAvgPrice: 101.5}, nil
		},
	}
	svc, _ := notCancelableSvc(fb, bracket)
	resp, err := svc.CancelOrder(ctxAsUser("user-1"), &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
	if err != nil || resp.Success {
		t.Fatalf("resp=%+v err=%v, want Success=false (the order filled, it was not canceled)", resp, err)
	}

	order := svc.orders["ord-1"]
	if order.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED {
		t.Fatalf("status = %v, want FILLED (pre-fix: CANCELED, fill lost)", order.Status)
	}
	if order.FilledQty != 10 || order.FilledAvgPrice != 101.5 {
		t.Fatalf("fill not adopted: qty=%v price=%v", order.FilledQty, order.FilledAvgPrice)
	}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.cancelOrderCalls) != 1 {
		t.Fatalf("protective bracket legs of a filled order must not be canceled; calls=%v", fb.cancelOrderCalls)
	}
	if rec, _ := bracket.GetBracketByOrderID(context.Background(), "ord-1"); rec.Status != bracketStatusActive {
		t.Fatalf("bracket status = %v, want ACTIVE", rec.Status)
	}
}

func TestCancelOrder_NotCancelable_BrokerCanceled_RecordsCanceled(t *testing.T) {
	fb := &fakeBroker{
		cancelOrderFn: notCancelable,
		getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{BrokerOrderID: "brk-order-1", Status: "canceled"}, nil
		},
	}
	svc, _ := notCancelableSvc(fb, nil)
	if resp, err := svc.CancelOrder(ctxAsUser("user-1"), &tradingv1.CancelOrderRequest{OrderId: "ord-1"}); err != nil || !resp.Success {
		t.Fatalf("resp=%+v err=%v, want Success=true", resp, err)
	}
	order := svc.orders["ord-1"]
	if order.Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
		t.Fatalf("status = %v, want CANCELED", order.Status)
	}
	if order.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
		t.Fatalf("intent = %v, want COMPLETED (broker-confirmed)", order.IntentState)
	}
}

func TestCancelOrder_NotCancelable_ReReadFails_LeavesOrderForPoller(t *testing.T) {
	fb := &fakeBroker{
		cancelOrderFn: notCancelable,
		getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
			return nil, errors.New("broker timeout")
		},
	}
	svc, _ := notCancelableSvc(fb, nil)
	_, err := svc.CancelOrder(ctxAsUser("user-1"), &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
	if grpcstatus.Code(err) != codes.Unavailable {
		t.Fatalf("err = %v, want Unavailable", err)
	}
	order := svc.orders["ord-1"]
	if order.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
		t.Fatalf("status = %v, want unchanged NEW so pollFills still converges it", order.Status)
	}
	if order.IntentState != tradingv1.IntentState_INTENT_STATE_UNKNOWN {
		t.Fatalf("intent = %v, want UNKNOWN", order.IntentState)
	}
}

// Feature 347 @AC-36: the not-cancelable re-read is bounded by one broker timeout (a guard until the
// trading client retries: with a single-attempt client the 429 already fails the re-read at once).
func TestCancelOrder_NotCancelableReReadIsBounded_F347_AC36(t *testing.T) {
	h := newRateLimitHarness(t, 5000, rlWorkingOrder(tradingv1.OrderStatus_ORDER_STATUS_NEW), func(_ int, w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		rlResetHeader(w, 10*time.Second)
		w.WriteHeader(http.StatusTooManyRequests)
	})
	began := time.Now()
	_, err := h.svc.CancelOrder(ctxAsUser("user-1"), &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
	if took := time.Since(began); took > time.Second {
		t.Fatalf("CancelOrder took %v, want within 1 s", took)
	}
	if grpcstatus.Code(err) != codes.Unavailable || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("error = %v, want Unavailable containing \"could not be read\"", err)
	}
	if n := len(h.seen(http.MethodGet, "/v2/orders/b-1")); n != 1 {
		t.Fatalf("GET /v2/orders/b-1 requests = %d, want exactly 1", n)
	}
	order := h.order("ord-1")
	if order.IntentState != tradingv1.IntentState_INTENT_STATE_UNKNOWN || order.Status == tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
		t.Fatalf("order = %v / %v, want intent state UNKNOWN and not CANCELED", order.Status, order.IntentState)
	}
}

// Feature 390 FR-18 (D-54.5, D-58.1): a refused cancel of an order that is still working or was
// replaced links to the replacement and stays retryable.

const cancelAgain = "order ord-1: the order is still working or was changed at the broker; cancel again"

// refuseFirstCancels refuses the first n cancels of "b-1" as not cancelable and answers reads from orders.
func refuseFirstCancels(n int, orders map[string]*broker.BrokerOrder) *fakeBroker {
	refused := 0
	return &fakeBroker{
		cancelOrderFn: func(_ context.Context, id string) error {
			if id == "b-1" && refused < n {
				refused++
				return broker.ErrOrderNotCancelable
			}
			return nil
		},
		getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
			if o, ok := orders[id]; ok {
				return o, nil
			}
			return nil, errors.New("order not found")
		},
	}
}

func brokerCalls(fb *fakeBroker) (cancels, gets []string) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return append([]string(nil), fb.cancelOrderCalls...), append([]string(nil), fb.getOrderCalls...)
}

func cancelOrd1(h *rlFakeHarness) (*tradingv1.CancelOrderResponse, error) {
	return h.svc.CancelOrder(ctxAsUser("user-1"), &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
}

func wantCanceledOnRetry(t *testing.T, h *rlFakeHarness, fb *fakeBroker, wantCancels []string) {
	t.Helper()
	resp, err := cancelOrd1(h)
	if err != nil || !resp.Success || storedOrder(h).Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
		t.Fatalf("second cancel: resp = %+v, err = %v, status = %v; want success and CANCELED", resp, err, storedOrder(h).Status)
	}
	if cancels, _ := brokerCalls(fb); strings.Join(cancels, ",") != strings.Join(wantCancels, ",") {
		t.Fatalf("cancels were sent for %v, want %v", cancels, wantCancels)
	}
	waitForLedgerEvents(t, h.ledger, 1)
}

// @AC-145: the first cancel links to the replacement of a lost edit; the second cancels it.
func TestCancelOrder_LinksToLostEditThenCancels_F390_AC145(t *testing.T) {
	fb := refuseFirstCancels(1, map[string]*broker.BrokerOrder{
		"b-1": {BrokerOrderID: "b-1", Status: "replaced", ReplacedBy: "b-2"},
		"b-2": {BrokerOrderID: "b-2", Status: "new", Qty: 7},
	})
	h := newRLFakeHarness(fb)

	_, err := cancelOrd1(h)
	rlWantUnavailable(t, err, cancelAgain)
	got := storedOrder(h)
	if got.BrokerOrderId != "b-2" || got.Qty != 7 || got.LimitPrice != 100 || got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW ||
		got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
		t.Fatalf("order after the first cancel = %+v; want broker id b-2, quantity 7, limit 100, NEW, intent state restored", got)
	}
	if cancels, gets := brokerCalls(fb); strings.Join(cancels, ",") != "b-1" || strings.Join(gets, ",") != "b-1,b-2" {
		t.Fatalf("cancels %v, reads %v; want one cancel for b-1 and reads of b-1 then b-2", cancels, gets)
	}
	if h.intentCount() != 0 || h.execCount() != 1 {
		t.Fatalf("intent rows = %d, order writes = %d; want the cancel released and the link written once", h.intentCount(), h.execCount())
	}

	wantCanceledOnRetry(t, h, fb, []string{"b-1", "b-2"})
}

// Feature 413 @AC-6: a cancel that finds the replacement rejected acts on the original.
func TestCancelOrder_RejectedReplacementUsesTheOriginal_F413_AC6(t *testing.T) {
	editedTo7 := func(original broker.BrokerOrder) (*rlFakeHarness, *fakeBroker) {
		original.BrokerOrderID, original.Qty = "b-1", 10
		fb := &fakeBroker{
			cancelOrderFn: func(_ context.Context, id string) error {
				if id == "b-2" {
					return broker.ErrOrderNotCancelable
				}
				return nil
			},
			getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
				if id == "b-2" {
					return &broker.BrokerOrder{BrokerOrderID: "b-2", Status: "rejected", Replaces: "b-1", Qty: 7}, nil
				}
				return &original, nil
			},
		}
		h := newRLFakeHarness(fb)
		h.svc.orders["ord-1"].BrokerOrderId, h.svc.orders["ord-1"].Qty = "b-2", 7
		return h, fb
	}

	t.Run("filled", func(t *testing.T) {
		h, _ := editedTo7(broker.BrokerOrder{Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5})
		resp, err := cancelOrd1(h)
		if err != nil || resp.Success || resp.Order.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || resp.Order.FilledQty != 10 {
			t.Fatalf("resp = %+v, err = %v; want Success=false and FILLED 10", resp, err)
		}
		wantEvents(t, h, map[string]int{"order.filled": 1, "order.replace_rejected": 1, "order.rejected": 0})
	})
	t.Run("still working", func(t *testing.T) {
		h, fb := editedTo7(broker.BrokerOrder{Status: "new"})
		_, err := cancelOrd1(h)
		rlWantUnavailable(t, err, cancelAgain)
		resp, err := cancelOrd1(h)
		if err != nil || !resp.Success {
			t.Fatalf("second cancel = %+v, err = %v; want success", resp, err)
		}
		if cancels, _ := brokerCalls(fb); strings.Join(cancels, ",") != "b-2,b-1" {
			t.Fatalf("cancels were sent for %v, want b-2 then b-1", cancels)
		}
	})
}

// D-58.1: which of the replacement's values the link adopts, and when it adopts nothing.
func TestCancelOrder_LinkAdoptsReplacementValues_F390_D58(t *testing.T) {
	type values struct {
		id               string
		qty, limit, stop float64
	}
	full := &broker.BrokerOrder{BrokerOrderID: "b-2", Status: "new", Qty: 7, LimitPrice: 99.5, StopPrice: 95}
	for _, tc := range []struct {
		name      string
		orderType tradingv1.OrderType
		replaced  *broker.BrokerOrder
		successor *broker.BrokerOrder
		moveID    bool
		want      values
		wantReads string
	}{
		{"limit order keeps its stop price", tradingv1.OrderType_ORDER_TYPE_LIMIT,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, full, false, values{"b-2", 7, 99.5, 90}, "b-1,b-2"},
		{"market order keeps its stop price", tradingv1.OrderType_ORDER_TYPE_MARKET,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, full, false, values{"b-2", 7, 99.5, 90}, "b-1,b-2"},
		{"stop order adopts the stop price", tradingv1.OrderType_ORDER_TYPE_STOP,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, full, false, values{"b-2", 7, 99.5, 95}, "b-1,b-2"},
		{"stop limit order adopts the stop price", tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, full, false, values{"b-2", 7, 99.5, 95}, "b-1,b-2"},
		{"zero values of the replacement are not adopted", tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, &broker.BrokerOrder{BrokerOrderID: "b-2", Status: "new"}, false,
			values{"b-2", 10, 100, 90}, "b-1,b-2"},
		{"replacement cannot be read", tradingv1.OrderType_ORDER_TYPE_LIMIT,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, nil, false, values{"b-1", 10, 100, 90}, "b-1,b-2"},
		{"no replacement named", tradingv1.OrderType_ORDER_TYPE_LIMIT,
			&broker.BrokerOrder{Status: "replaced"}, full, false, values{"b-1", 10, 100, 90}, "b-1"},
		{"broker id moved during the read", tradingv1.OrderType_ORDER_TYPE_LIMIT,
			&broker.BrokerOrder{Status: "replaced", ReplacedBy: "b-2"}, full, true, values{"b-3", 10, 100, 90}, "b-1,b-2"},
		{"a working order's own values are not a replacement", tradingv1.OrderType_ORDER_TYPE_LIMIT,
			&broker.BrokerOrder{Status: "accepted", ReplacedBy: "b-2", Qty: 7}, full, false, values{"b-1", 10, 100, 90}, "b-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orders := map[string]*broker.BrokerOrder{"b-1": tc.replaced}
			if tc.successor != nil {
				orders["b-2"] = tc.successor
			}
			fb := refuseFirstCancels(1, orders)
			h := newRLFakeHarness(fb)
			o := storedOrder(h)
			o.OrderType, o.StopPrice = tc.orderType, 90
			if tc.moveID {
				read := fb.getOrderFn
				fb.getOrderFn = func(ctx context.Context, id string) (*broker.BrokerOrder, error) {
					if id == "b-2" {
						h.svc.updateOrder(storedOrder(h), func(o *tradingv1.Order) { o.BrokerOrderId = "b-3" })
					}
					return read(ctx, id)
				}
			}

			_, err := cancelOrd1(h)
			rlWantUnavailable(t, err, cancelAgain)
			got := storedOrder(h)
			if (values{got.BrokerOrderId, got.Qty, got.LimitPrice, got.StopPrice}) != tc.want {
				t.Fatalf("broker id, quantity, limit, stop = %q, %v, %v, %v; want %+v", got.BrokerOrderId, got.Qty, got.LimitPrice, got.StopPrice, tc.want)
			}
			if _, gets := brokerCalls(fb); strings.Join(gets, ",") != tc.wantReads {
				t.Fatalf("broker reads = %v, want %s", gets, tc.wantReads)
			}
			wantWrites := 0
			if tc.want.id == "b-2" {
				wantWrites = 1
			}
			if h.intentCount() != 0 || h.execCount() != wantWrites || got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
				t.Fatalf("intent rows = %d, order writes = %d, status = %v; want 0, %d and NEW", h.intentCount(), h.execCount(), got.Status, wantWrites)
			}
		})
	}
}

// @AC-159: a cancel refused while the order is still working is released, and an identical cancel
// really retries. The rows after "replaced" pin "every other status" (D-58.1).
func TestCancelOrder_RefusedWhileWorkingCanBeRetried_F390_AC159(t *testing.T) {
	for _, status := range []string{"accepted", "pending_replace", "replaced", "pending_cancel", "done_for_day", "stopped"} {
		t.Run(status, func(t *testing.T) {
			fb := refuseFirstCancels(1, map[string]*broker.BrokerOrder{"b-1": {BrokerOrderID: "b-1", Status: status}})
			h := newRLFakeHarness(fb)

			_, err := cancelOrd1(h)
			rlWantUnavailable(t, err, cancelAgain)
			got := storedOrder(h)
			if got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW || got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
				t.Fatalf("after the refused cancel: status = %v, intent state = %v; want NEW and the earlier intent state", got.Status, got.IntentState)
			}
			if h.intentCount() != 0 || h.execCount() != 0 {
				t.Fatalf("intent rows = %d, order writes = %d; want none (nothing stored as \"not canceled\")", h.intentCount(), h.execCount())
			}

			wantCanceledOnRetry(t, h, fb, []string{"b-1", "b-1"})
		})
	}
}

// Owner decision 2026-12-24 (keeps @AC-10 @feature-251): a partial fill read on the refused cancel
// is recorded, and the cancel stays retryable.
func TestCancelOrder_RefusedPartlyFilledRecordsTheFillThenRetries_F390(t *testing.T) {
	fb := refuseFirstCancels(1, map[string]*broker.BrokerOrder{
		"b-1": {BrokerOrderID: "b-1", Status: "partially_filled", FilledQty: 4, FilledAvgPrice: 101.5},
	})
	h := newRLFakeHarness(fb)

	_, err := cancelOrd1(h)
	rlWantUnavailable(t, err, cancelAgain)
	got := storedOrder(h)
	if got.Status != tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED || got.FilledQty != 4 || got.FilledAvgPrice != 101.5 ||
		got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
		t.Fatalf("order after the refused cancel = %+v; want PARTIALLY_FILLED 4 @ 101.5 and the earlier intent state", got)
	}
	waitForLedgerEvents(t, h.ledger, 1)
	if n := len(eventsOfType(h.ledger, "order.partially_filled")); n != 1 || h.intentCount() != 0 {
		t.Fatalf("order.partially_filled events = %d, intent rows = %d; want 1 and 0", n, h.intentCount())
	}

	resp, err := cancelOrd1(h)
	cancels, _ := brokerCalls(fb)
	if err != nil || !resp.Success || len(cancels) != 2 {
		t.Fatalf("second cancel: resp = %+v, err = %v, broker cancels = %v; want a second broker cancel and success", resp, err, cancels)
	}
	waitForLedgerEvents(t, h.ledger, 2)
}

// D-58.1: when the cancel intent was reclaimed meanwhile, the answer says to verify first.
func TestCancelOrder_RefusedAndIntentAlreadyReclaimed_F390(t *testing.T) {
	var h *rlFakeHarness
	fb := &fakeBroker{
		cancelOrderFn: func(context.Context, string) error {
			h.intents.mu.Lock()
			for _, r := range h.intents.recs {
				r.State = repository.IntentStateUnknown // as the sweeper does while the cancel is at the broker
			}
			h.intents.mu.Unlock()
			return broker.ErrOrderNotCancelable
		},
		getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "accepted"}, nil
		},
	}
	h = newRLFakeHarness(fb)

	_, err := cancelOrd1(h)
	rlWantUnavailable(t, err, "cancel on order ord-1 was refused by the broker and its cancel intent could not be released; verify with the broker before retrying")
	if got := storedOrder(h); got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW || got.IntentState != tradingv1.IntentState_INTENT_STATE_UNKNOWN {
		t.Fatalf("status = %v, intent state = %v; want NEW and UNKNOWN", got.Status, got.IntentState)
	}
	if h.intentCount() != 1 {
		t.Fatalf("intent rows = %d, want the reclaimed row kept", h.intentCount())
	}
}

// D-58.1: filled, expired and rejected are the finished statuses; each is stored as "not canceled"
// and an identical cancel is answered from that stored result.
func TestCancelOrder_NotCancelable_FinishedStatusesAreStored_F390(t *testing.T) {
	for status, want := range map[string]tradingv1.OrderStatus{
		"filled":   tradingv1.OrderStatus_ORDER_STATUS_FILLED,
		"expired":  tradingv1.OrderStatus_ORDER_STATUS_EXPIRED,
		"rejected": tradingv1.OrderStatus_ORDER_STATUS_REJECTED,
	} {
		t.Run(status, func(t *testing.T) {
			wantEvents := 1 // order.filled or order.rejected; an expiry has no ledger event
			if status == "expired" {
				wantEvents = 0
			}
			fb := refuseFirstCancels(2, map[string]*broker.BrokerOrder{"b-1": {BrokerOrderID: "b-1", Status: status, FilledQty: 10}})
			h := newRLFakeHarness(fb)

			for attempt := 1; attempt <= 2; attempt++ {
				resp, err := cancelOrd1(h)
				if err != nil || resp.Success || resp.Order.Status != want {
					t.Fatalf("cancel %d: resp = %+v, err = %v; want Success=false and %v", attempt, resp, err, want)
				}
			}
			if cancels, _ := brokerCalls(fb); len(cancels) != 1 || h.intentCount() != 1 {
				t.Fatalf("broker cancels = %v, intent rows = %d; want one cancel and its stored intent", cancels, h.intentCount())
			}
			if got := storedOrder(h).IntentState; got != tradingv1.IntentState_INTENT_STATE_COMPLETED {
				t.Fatalf("intent state = %v, want COMPLETED", got)
			}
			waitForLedgerEvents(t, h.ledger, wantEvents)
		})
	}
}

// releaseErrRepo reports a release that also errored; such a release does not count.
type releaseErrRepo struct {
	repository.OrderIntentRepository
}

func (releaseErrRepo) ReleasePendingIntent(context.Context, string) (bool, error) {
	return true, errors.New("connection reset")
}

func TestCancelOrder_RefusedAndReleaseErrored_F390(t *testing.T) {
	fb := refuseFirstCancels(1, map[string]*broker.BrokerOrder{"b-1": {BrokerOrderID: "b-1", Status: "accepted"}})
	h := newRLFakeHarness(fb)
	h.svc.orderIntentRepo = releaseErrRepo{h.svc.orderIntentRepo}

	_, err := cancelOrd1(h)
	rlWantUnavailable(t, err, "cancel on order ord-1 was refused by the broker and its cancel intent could not be released; verify with the broker before retrying")
	if got := storedOrder(h).IntentState; got != tradingv1.IntentState_INTENT_STATE_UNKNOWN {
		t.Fatalf("intent state = %v, want UNKNOWN", got)
	}
}
