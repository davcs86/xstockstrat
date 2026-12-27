package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/testdata"
)

// Feature 406: a canceled order is read at the broker until the broker reports how it ended.

type brokerRead struct {
	order broker.BrokerOrder
	err   error
}

// afterConfirmedCancel cancels ord-1 with the broker's confirmation; the reads then come one by one,
// the last one repeating. prepare changes the harness before the cancel.
func afterConfirmedCancel(t *testing.T, prepare func(h *rlFakeHarness), reads ...brokerRead) (*rlFakeHarness, *fakeBroker) {
	t.Helper()
	n := 0
	fb := &fakeBroker{
		cancelOrderFn: func(context.Context, string) error { return nil },
		getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
			r := reads[min(n, len(reads)-1)]
			n++
			if r.err != nil {
				return nil, r.err
			}
			r.order.BrokerOrderID = id
			return &r.order, nil
		},
	}
	h := newRLFakeHarness(fb)
	if prepare != nil {
		prepare(h)
	}
	if resp, err := cancelOrd1(h); err != nil || !resp.Success || resp.Order.Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
		t.Fatalf("cancel = %+v, err = %v; want CANCELED at once", resp, err)
	}
	waitForLedgerEvents(t, h.ledger, 1)
	return h, fb
}

func pollTimes(h *rlFakeHarness, n int) {
	for range n {
		h.svc.pollFills(context.Background())
	}
}

func wantOrd1(t *testing.T, h *rlFakeHarness, status tradingv1.OrderStatus, filled, avg float64) {
	t.Helper()
	if got := storedOrder(h); got.Status != status || got.FilledQty != filled || got.FilledAvgPrice != avg {
		t.Fatalf("ord-1 = %v with %v at %v, want %v with %v at %v", got.Status, got.FilledQty, got.FilledAvgPrice, status, filled, avg)
	}
}

// wantEvents checks the count per event type, after a pause in which a surplus event would arrive.
func wantEvents(t *testing.T, h *rlFakeHarness, want map[string]int) {
	t.Helper()
	total := 0
	for _, n := range want {
		total += n
	}
	waitForLedgerEvents(t, h.ledger, total)
	time.Sleep(50 * time.Millisecond)
	for typ, n := range want {
		if got := len(eventsOfType(h.ledger, typ)); got != n {
			t.Fatalf("%s events = %d, want %d (all: %v)", typ, got, n, h.ledger.eventTypes())
		}
	}
}

func TestFillDuringCancel_PartialIsRecorded_F406_AC1(t *testing.T) {
	h, fb := afterConfirmedCancel(t, nil,
		brokerRead{order: broker.BrokerOrder{Status: "partially_filled", FilledQty: 2, FilledAvgPrice: 99}},
		brokerRead{order: broker.BrokerOrder{Status: "pending_cancel", FilledQty: 3, FilledAvgPrice: 99.25}},
		brokerRead{order: broker.BrokerOrder{Status: "canceled", FilledQty: 4, FilledAvgPrice: 99.5}})
	for _, want := range []struct{ filled, avg float64 }{{2, 99}, {3, 99.25}, {4, 99.5}, {4, 99.5}} {
		pollTimes(h, 1)
		wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_CANCELED, want.filled, want.avg)
	}
	if _, gets := brokerCalls(fb); len(gets) != 3 {
		t.Fatalf("broker reads = %d, want 3: none after the final state", len(gets))
	}
	wantEvents(t, h, map[string]int{"order.partially_filled": 3, "order.canceled": 1})
}

func TestFillDuringCancel_FullFillReadsFilled_F406_AC2(t *testing.T) {
	h, _ := afterConfirmedCancel(t, nil, brokerRead{order: broker.BrokerOrder{Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5}})
	pollTimes(h, 2)
	wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_FILLED, 10, 99.5)
	wantEvents(t, h, map[string]int{"order.filled": 1})
}

func TestFillDuringCancel_ExpectedEndIsReadOnce_F406_AC3(t *testing.T) {
	for name, read := range map[string]brokerRead{
		"canceled, nothing filled": {order: broker.BrokerOrder{Status: "canceled"}},
		"not found":                {err: broker.ErrOrderNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			h, fb := afterConfirmedCancel(t, nil, read)
			pollTimes(h, 2)
			wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_CANCELED, 0, 0)
			if _, gets := brokerCalls(fb); len(gets) != 1 {
				t.Fatalf("broker reads = %d, want 1", len(gets))
			}
			wantEvents(t, h, map[string]int{"order.canceled": 1})
		})
	}
}

func TestFillDuringCancel_FailedReadIsRepeated_F406_AC4(t *testing.T) {
	h, fb := afterConfirmedCancel(t, nil,
		brokerRead{err: errors.New("status 503")},
		brokerRead{order: broker.BrokerOrder{Status: "canceled"}})
	pollTimes(h, 3)
	if _, gets := brokerCalls(fb); len(gets) != 2 {
		t.Fatalf("broker reads = %d, want 2", len(gets))
	}
}

func TestFillDuringCancel_SurvivesARestart_F406_AC5(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	row := testdata.NewOrderRow("ord-1", time.Now().Truncate(time.Second), 2)
	for i, c := range testdata.OrderRowColumns {
		switch c {
		case "status":
			row[i] = "canceled"
		case "account_id":
			row[i] = "acct-1"
		}
	}
	mock.ExpectQuery(`(?s)FROM trading\.orders.*'canceled'`).WithArgs(pgxmock.AnyArg()).WillReturnRows(pgxmock.NewRows(testdata.OrderRowColumns).AddRow(row...))

	fb := &fakeBroker{getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
		return &broker.BrokerOrder{BrokerOrderID: id, Status: "canceled", FilledQty: 4, FilledAvgPrice: 99.5}, nil
	}}
	h := newRLFakeHarness(fb)
	h.svc.orders = map[string]*tradingv1.Order{}
	stored := h.svc.repo
	h.svc.repo = repository.NewTradingRepoWithDB(mock)
	if err := h.svc.LoadInflightOrders(context.Background()); err != nil {
		t.Fatalf("LoadInflightOrders: %v", err)
	}
	h.svc.repo = stored
	pollTimes(h, 2)
	// The bracket watchdog flattens a whole position for an order it finds in memory.
	if storedOrder(h) != nil {
		t.Fatal("a canceled order loaded at start-up is among the open orders")
	}
	if len(h.db.calls) != 1 {
		t.Fatalf("order writes = %d, want 1", len(h.db.calls))
	}
	if _, gets := brokerCalls(fb); len(gets) != 1 {
		t.Fatalf("broker reads = %d, want 1", len(gets))
	}
	wantEvents(t, h, map[string]int{"order.partially_filled": 1, "order.canceled": 0})
}

func TestFillDuringCancel_FillReadWhileTheCancelIsSaved_F406_AC6(t *testing.T) {
	var h *rlFakeHarness
	h = newRLFakeHarness(&fakeBroker{
		cancelOrderFn: func(_ context.Context, id string) error {
			if id == "b-1" {
				h.svc.pollFills(context.Background()) // the fill poller reads the fill before CANCELED is written
			}
			return nil
		},
		getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{BrokerOrderID: id, Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5}, nil
		},
	})
	rec := &repository.OrderBracketRecord{OrderID: "ord-1", AccountID: "acct-1", Status: bracketStatusActive, StopLegOrderID: "stop-1"}
	if err := h.svc.bracketRepo.CreateBracket(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	resp, err := cancelOrd1(h)
	if err != nil || resp.Success {
		t.Fatalf("cancel = %+v, err = %v; want not canceled", resp, err)
	}
	pollTimes(h, 2)
	wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_FILLED, 10, 99.5)
	if cancels, _ := brokerCalls(h.svc.brokers["acct-1"].client.(*fakeBroker)); len(cancels) != 1 {
		t.Fatalf("broker cancels = %v, want only b-1: the stop protects the filled shares", cancels)
	}
	wantEvents(t, h, map[string]int{"order.filled": 1, "order.canceled": 0})
}

// waitAlerts returns the alerts with the title prefix once there are n, after a pause for a surplus one.
func waitAlerts(t *testing.T, h *rlFakeHarness, prefix string, n int) []*notifyv1.EmitAlertRequest {
	t.Helper()
	fn := h.svc.notify.(*fakeNotifyClient)
	for deadline := time.Now().Add(2 * time.Second); len(alertsTitled(fn, prefix)) < n && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	got := alertsTitled(fn, prefix)
	if len(got) != n {
		t.Fatalf("alerts %q = %d, want %d", prefix, len(got), n)
	}
	for _, a := range got {
		if a.Severity != notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL || a.TargetUserId != "user-1" {
			t.Fatalf("alert = %v to %q, want CRITICAL to user-1", a.Severity, a.TargetUserId)
		}
	}
	return got
}

func TestFillDuringCancel_FillOfAnEntryWithAStopAlerts_F406_AC7(t *testing.T) {
	for stop, want := range map[float64]int{95: 1, 0: 0} {
		h, _ := afterConfirmedCancel(t, func(h *rlFakeHarness) { storedOrder(h).StopPrice = stop },
			brokerRead{order: broker.BrokerOrder{Status: "partially_filled", FilledQty: 2, FilledAvgPrice: 99}},
			brokerRead{order: broker.BrokerOrder{Status: "canceled", FilledQty: 4, FilledAvgPrice: 99.5}})
		pollTimes(h, 3)
		waitAlerts(t, h, "Check the stop", want)
	}
}

func TestFillDuringCancel_StillWorkingAlertsOnce_F406_AC8(t *testing.T) {
	now := time.Now()
	h, fb := afterConfirmedCancel(t, func(h *rlFakeHarness) { h.svc.now = func() time.Time { return now } },
		brokerRead{order: broker.BrokerOrder{Status: "accepted"}})
	pollTimes(h, 1)
	waitAlerts(t, h, "Canceled order still works", 0)
	now = now.Add(2 * time.Minute)
	pollTimes(h, 2)
	waitAlerts(t, h, "Canceled order still works", 1)
	wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_CANCELED, 0, 0)
	now = now.Add(5 * 24 * time.Hour)
	pollTimes(h, 2)
	if _, gets := brokerCalls(fb); len(gets) != 3 {
		t.Fatalf("broker reads = %d, want 3: none after 4 days", len(gets))
	}
}

func TestFillDuringCancel_IBKR_F406_AC9(t *testing.T) {
	asIBKR := func(now *time.Time) func(h *rlFakeHarness) {
		return func(h *rlFakeHarness) {
			entry := h.svc.brokers["acct-1"]
			entry.brokerType = int32(ibkrBT)
			h.svc.brokers["acct-1"] = entry
			h.svc.now = func() time.Time { return *now }
		}
	}
	now := time.Now()
	h, fb := afterConfirmedCancel(t, asIBKR(&now), brokerRead{order: broker.BrokerOrder{Status: "Cancelled", FilledQty: 4, FilledAvgPrice: 99.5}})
	pollTimes(h, 2)
	wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_CANCELED, 4, 99.5)
	if _, gets := brokerCalls(fb); len(gets) != 1 {
		t.Fatalf("broker reads = %d, want 1", len(gets))
	}

	h, fb = afterConfirmedCancel(t, asIBKR(&now), brokerRead{err: errors.New("ibkr GetOrder: order b-1 not in response")})
	pollTimes(h, 1)
	now = now.Add(11 * time.Minute)
	pollTimes(h, 2)
	if _, gets := brokerCalls(fb); len(gets) != 1 {
		t.Fatalf("broker reads = %d, want 1: an IBKR order that is no longer listed is not read forever", len(gets))
	}
}

func TestFillDuringCancel_ReadsAreBounded_F406_AC10(t *testing.T) {
	h, fb := afterConfirmedCancel(t, nil, brokerRead{order: broker.BrokerOrder{Status: "pending_cancel"}})
	for i := range 11 {
		id := fmt.Sprintf("old-%d", i)
		h.svc.followCancel(&tradingv1.Order{OrderId: id, BrokerOrderId: id, AccountId: "acct-1", Status: tradingv1.OrderStatus_ORDER_STATUS_CANCELED}, time.Now())
	}
	h.svc.orders["open"] = &tradingv1.Order{OrderId: "open", BrokerOrderId: "b-open", AccountId: "acct-1", Status: tradingv1.OrderStatus_ORDER_STATUS_NEW}
	pollTimes(h, 1)
	_, gets := brokerCalls(fb)
	if len(gets) != 6 || gets[0] != "b-open" {
		t.Fatalf("broker reads = %v, want the open order first and 5 canceled ones", gets)
	}

	delete(h.svc.brokers, "acct-1") // a removed account: no read and no log line per tick
	delete(h.svc.orders, "open")
	logs := captureLogs(t)
	pollTimes(h, 2)
	for _, l := range logs() {
		if l["level"] == "WARN" {
			t.Fatalf("log for a canceled order of a removed account: %v", l)
		}
	}
}

func TestFillDuringCancel_NotReadUntilTheLegsAreCanceled_F406_AC7(t *testing.T) {
	var h *rlFakeHarness
	fb := &fakeBroker{
		cancelOrderFn: func(_ context.Context, id string) error {
			if id == "stop-1" {
				h.svc.pollFills(context.Background())
			}
			return nil
		},
		getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{BrokerOrderID: id, Status: "canceled"}, nil
		},
	}
	h = newRLFakeHarness(fb)
	rec := &repository.OrderBracketRecord{OrderID: "ord-1", AccountID: "acct-1", Status: bracketStatusActive, StopLegOrderID: "stop-1"}
	if err := h.svc.bracketRepo.CreateBracket(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	if _, err := cancelOrd1(h); err != nil {
		t.Fatal(err)
	}
	cancels, gets := brokerCalls(fb)
	if len(cancels) != 2 || len(gets) != 0 {
		t.Fatalf("cancels = %v, reads = %v; want the order and its stop canceled and no read yet", cancels, gets)
	}
	pollTimes(h, 1)
	if _, gets := brokerCalls(fb); len(gets) != 1 {
		t.Fatalf("reads = %v, want one after the cancel", gets)
	}
}

// Feature 413 @AC-9: a canceled order whose replacement was rejected records the original's fill.
func TestFillDuringCancel_RejectedReplacement_F413_AC9(t *testing.T) {
	h, fb := afterConfirmedCancel(t, func(h *rlFakeHarness) { storedOrder(h).BrokerOrderId = "b-2" }, brokerRead{})
	fb.getOrderFn = func(_ context.Context, id string) (*broker.BrokerOrder, error) {
		if id == "b-2" {
			return &broker.BrokerOrder{BrokerOrderID: "b-2", Status: "rejected", Replaces: "b-1"}, nil
		}
		return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5}, nil
	}
	pollTimes(h, 2)
	wantOrd1(t, h, tradingv1.OrderStatus_ORDER_STATUS_FILLED, 10, 99.5)
	wantEvents(t, h, map[string]int{"order.filled": 1, "order.replace_rejected": 1, "order.rejected": 0})
}
