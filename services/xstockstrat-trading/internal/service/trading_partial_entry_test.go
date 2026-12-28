package service

import (
	"context"
	"strings"
	"testing"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
)

// Feature 417: Alpaca activates the legs of an entry only once the entry has filled completely.

const checkTheStop = "Check the stop"

// partialEntry is ord-1, an auto-sized entry for 10 at Alpaca with a stop at 95, whose reads come one by one.
func partialEntry(t *testing.T, reads ...broker.BrokerOrder) *rlFakeHarness {
	t.Helper()
	n := 0
	h := newRLFakeHarness(&fakeBroker{
		cancelOrderFn: func(context.Context, string) error { return nil },
		listOrdersFn: func(context.Context) ([]broker.BrokerOrder, error) {
			return []broker.BrokerOrder{legOf("b-1", "leg-stop", "held", 0), legOf("b-1", "leg-tp", "held", 0)}, nil
		},
		getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
			r := reads[min(n, len(reads)-1)]
			n++
			r.BrokerOrderID, r.StopLegOrderID, r.TakeProfitLegOrderID, r.FilledAvgPrice = id, "leg-stop", "leg-tp", 100
			return &r, nil
		},
	})
	h.svc.bracketRepo = &fakeBracketRepo{}
	storedOrder(h).StopPrice = 95
	return h
}

func partly(status string, filled float64) broker.BrokerOrder {
	return broker.BrokerOrder{Status: status, FilledQty: filled}
}

// wantBracketRow checks ord-1's bracket row: none, or ACTIVE with both legs.
func wantBracketRow(t *testing.T, h *rlFakeHarness, active bool) {
	t.Helper()
	rec, _ := h.svc.bracketRepo.GetBracketByOrderID(context.Background(), "ord-1")
	if !active && rec != nil {
		t.Fatalf("bracket row = %+v, want none: its stop does not work", rec)
	}
	if active && (rec == nil || rec.Status != bracketStatusActive || rec.StopLegOrderID != "leg-stop" || rec.TakeProfitLegOrderID != "leg-tp") {
		t.Fatalf("bracket row = %+v, want ACTIVE with both legs", rec)
	}
}

func TestPartialEntry_BracketIsRecordedAtTheCompleteFill_F417_AC1(t *testing.T) {
	h := partialEntry(t, partly("partially_filled", 4), partly("partially_filled", 7), partly("filled", 10))
	for _, active := range []bool{false, false, true} {
		pollTimes(h, 1)
		wantBracketRow(t, h, active)
	}
	wantEvents(t, h, map[string]int{"order.partially_filled": 2, "order.filled": 1, "order.bracket_updated": 1})
	waitAlerts(t, h, checkTheStop, 0)
}

// Feature 417 @AC-1: the answer to the order request may already carry a part of the fill.
func TestPartialEntry_PartFillInTheFirstAnswer_F417_AC1(t *testing.T) {
	for status, active := range map[string]bool{"partially_filled": false, "filled": true} {
		h := partialEntry(t, partly("new", 0))
		h.svc.brokers["acct-1"].client.(*fakeBroker).submitOrderFn = func(context.Context, broker.OrderRequest) (*broker.BrokerOrder, error) {
			o := partly(status, map[bool]float64{true: 10, false: 4}[active])
			o.BrokerOrderID, o.StopLegOrderID, o.TakeProfitLegOrderID = "b-1", "leg-stop", "leg-tp"
			return &o, nil
		}
		delete(h.svc.orders, "ord-1")
		req := &tradingv1.PlaceOrderRequest{
			Symbol: "AAPL", Side: tradingv1.OrderSide_ORDER_SIDE_BUY, OrderType: tradingv1.OrderType_ORDER_TYPE_MARKET,
			Qty: 10, AccountId: "acct-1", ClientOrderId: "client-1",
		}
		if _, err := h.svc.submitOrder(context.Background(), req, h.svc.brokers["acct-1"], commonv1.TradingMode_TRADING_MODE_PAPER,
			"acct-1", "ord-1", false, "hash", true, 95, 100); err != nil {
			t.Fatalf("submitOrder: %v", err)
		}
		wantBracketRow(t, h, active)
	}
}

func TestPartialEntry_LegsDoNotHalt_F417_AC2(t *testing.T) {
	for entry, leg := range map[string]string{"partially_filled": "held", "canceled": "canceled", "expired": "expired"} {
		t.Run(entry, func(t *testing.T) {
			svc, ledger, _ := editReconSvc("b-1", 10, broker.BrokerOrder{BrokerOrderID: "b-1", Status: entry, Qty: 10, FilledQty: 4},
				legOf("b-1", "leg-stop", leg, 0), legOf("b-1", "leg-tp", leg, 0))
			svc.orders["ord-1"].FilledQty = 4
			wantAccountActive(t, svc, ledger)
		})
	}
}

func TestPartialEntry_EndIsReported_F417_AC3(t *testing.T) {
	for _, end := range []string{"canceled", "expired", "rejected"} {
		t.Run(end, func(t *testing.T) {
			h := partialEntry(t, partly("partially_filled", 4), partly(end, 4))
			pollTimes(h, 1)
			waitAlerts(t, h, checkTheStop, 0)
			pollTimes(h, 2)
			if body := waitAlerts(t, h, checkTheStop, 1)[0].Body; !strings.Contains(body, "4 of 10 shares") || !strings.Contains(body, "may have no working stop") {
				t.Fatalf("alert = %q, want the filled shares and no claim beyond them", body)
			}
			wantBracketRow(t, h, false)
		})
	}
	t.Run("the first read shows the end", func(t *testing.T) {
		h := partialEntry(t, partly("canceled", 4))
		pollTimes(h, 2)
		waitAlerts(t, h, checkTheStop, 1)
		wantBracketRow(t, h, false)
	})
}

func TestPartialEntry_OwnCancelIsReported_F417_AC4(t *testing.T) {
	h := partialEntry(t, partly("partially_filled", 4), partly("canceled", 4))
	pollTimes(h, 1)
	if resp, err := cancelOrd1(h); err != nil || !resp.Success {
		t.Fatalf("cancel = %+v, %v", resp, err)
	}
	pollTimes(h, 2)
	waitAlerts(t, h, checkTheStop, 1)
	wantBracketRow(t, h, false)
}

// Feature 417 @AC-4: the fill check reads the fill after the cancel was saved, before it follows the cancel.
func TestPartialEntry_FillReadDuringOwnCancel_F417_AC4(t *testing.T) {
	h := partialEntry(t, partly("canceled", 4))
	fb := h.svc.brokers["acct-1"].client.(*fakeBroker)
	read, canceled := fb.getOrderFn, false
	fb.getOrderFn = func(ctx context.Context, id string) (*broker.BrokerOrder, error) {
		if !canceled {
			canceled = true
			if resp, err := cancelOrd1(h); err != nil || !resp.Success {
				t.Errorf("cancel = %+v, %v", resp, err)
			}
		}
		return read(ctx, id)
	}
	pollTimes(h, 3)
	wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_CANCELED, 4, 100)
	waitAlerts(t, h, checkTheStop, 1)
}

// Feature 417 @AC-7: "calculated" is stored as REJECTED, also when every share has filled.
func TestPartialEntry_CompleteFillUnderAnotherStatus_F417_AC7(t *testing.T) {
	h := partialEntry(t, partly("calculated", 10))
	pollTimes(h, 2)
	wantBracketRow(t, h, true)
	waitAlerts(t, h, checkTheStop, 0)
}

func TestPartialEntry_NothingToReport_F417_AC5(t *testing.T) {
	for name, prepare := range map[string]func(h *rlFakeHarness, o *tradingv1.Order){
		"no automatic stop": func(_ *rlFakeHarness, o *tradingv1.Order) { o.StopPrice = 0 },
		"a stop order":      func(_ *rlFakeHarness, o *tradingv1.Order) { o.OrderType = tradingv1.OrderType_ORDER_TYPE_STOP },
		"brackets are off": func(h *rlFakeHarness, _ *tradingv1.Order) {
			h.svc.cfgW = config.MustSnapshotWatcher("trading", map[string]*configv1.ConfigValue{
				"risk.bracket_orders_enabled": {Value: &configv1.ConfigValue_BoolVal{BoolVal: false}},
			})
		},
		"nothing filled": nil,
	} {
		t.Run(name, func(t *testing.T) {
			end := partly("canceled", 4)
			if prepare == nil {
				end.FilledQty = 0
			}
			h := partialEntry(t, end)
			if prepare != nil {
				prepare(h, storedOrder(h))
			}
			pollTimes(h, 2)
			waitAlerts(t, h, checkTheStop, 0)
		})
	}
}

// Feature 417 @AC-6: IBKR legs are sent for the filled shares, so they work from the first fill on.
func TestPartialEntry_IBKRKeepsItsBracket_F417_AC6(t *testing.T) {
	h := partialEntry(t, partly("partially_filled", 4), partly("canceled", 4))
	ibkr := h.svc.brokers["acct-1"]
	ibkr.brokerType = int32(commonv1.BrokerType_BROKER_TYPE_IBKR)
	h.svc.brokers["acct-1"] = ibkr
	ibkr.client.(*fakeBroker).submitBracketLegsFn = func(context.Context, string, string, broker.BracketLegsRequest) (*broker.BracketLegsResponse, error) {
		return &broker.BracketLegsResponse{StopLegOrderID: "leg-stop", TakeProfitLegOrderID: "leg-tp"}, nil
	}
	pollTimes(h, 3)
	wantBracketRow(t, h, true)
	waitAlerts(t, h, checkTheStop, 0)
}
