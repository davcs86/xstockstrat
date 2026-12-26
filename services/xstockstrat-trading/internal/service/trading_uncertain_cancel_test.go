package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/repository"
)

// Feature 405: a cancel the broker did not confirm leaves the order as it is and can be sent again.

// failFirstCancel answers the first cancel with err, later ones with success, and reads with read.
func failFirstCancel(err error, read func() (*broker.BrokerOrder, error)) *fakeBroker {
	calls := 0
	return &fakeBroker{
		cancelOrderFn: func(context.Context, string) error {
			if calls++; calls == 1 {
				return err
			}
			return nil
		},
		getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) { return read() },
	}
}

func wantUnchanged(t *testing.T, h *rlFakeHarness) {
	t.Helper()
	if got := storedOrder(h); got.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW || got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
		t.Fatalf("ord-1 = %v / %v, want still NEW and COMPLETED", got.Status, got.IntentState)
	}
	if len(h.db.calls) != 0 || h.intentCount() != 0 || len(eventsOfType(h.ledger, "order.canceled")) != 0 {
		t.Fatalf("writes = %d, intents = %d; want nothing recorded", len(h.db.calls), h.intentCount())
	}
}

func wantCanceled(t *testing.T, h *rlFakeHarness, brokerCancels int) {
	t.Helper()
	resp, err := cancelOrd1(h)
	fb := h.svc.brokers["acct-1"].client.(*fakeBroker)
	cancels, _ := brokerCalls(fb)
	if err != nil || !resp.Success || len(cancels) != brokerCancels {
		t.Fatalf("cancel = %+v, err = %v, broker cancels = %v; want success and %d broker cancels", resp, err, cancels, brokerCancels)
	}
	if got := storedOrder(h); got.Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED || got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
		t.Fatalf("ord-1 = %v / %v, want CANCELED and COMPLETED", got.Status, got.IntentState)
	}
	waitForLedgerEvents(t, h.ledger, 1)
}

func TestCancelOrder_UnconfirmedKeepsAWorkingOrder_F405_AC1(t *testing.T) {
	for name, answer := range map[string]error{
		"status 503": errors.New("alpaca cancel error (status 503)"),
		"a timeout":  fmt.Errorf("cancel order: %w", context.DeadlineExceeded),
		"status 403": errors.New("alpaca cancel error (status 403)"),
	} {
		t.Run(name, func(t *testing.T) {
			h := newRLFakeHarness(failFirstCancel(answer, func() (*broker.BrokerOrder, error) {
				return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "accepted"}, nil
			}))
			_, err := cancelOrd1(h)
			wantCodeContaining(t, err, codes.Unavailable, "cancel again")
			wantUnchanged(t, h)
			wantCanceled(t, h, 2)
		})
	}
}

func TestCancelOrder_UnconfirmedAndUnreadable_F405_AC2(t *testing.T) {
	h := newRLFakeHarness(failFirstCancel(errors.New("status 503"), func() (*broker.BrokerOrder, error) {
		return nil, errors.New("alpaca GetOrder error (status 503)")
	}))
	_, err := cancelOrd1(h)
	wantCodeContaining(t, err, codes.Unavailable, "could not be read")
	wantCodeContaining(t, err, codes.Unavailable, "cancel again")
	wantUnchanged(t, h)

	h.svc.pollFills(context.Background())
	if _, reads := brokerCalls(h.svc.brokers["acct-1"].client.(*fakeBroker)); len(reads) != 2 {
		t.Fatalf("reads of b-1 = %v, want the fill check to still follow the order", reads)
	}
	wantCanceled(t, h, 2)
}

func TestCancelOrder_UnconfirmedTakesTheRealStatus_F405_AC3(t *testing.T) {
	for _, tc := range []struct {
		broker  string
		success bool
		status  tradingv1.OrderStatus
		event   string
	}{
		{"canceled", true, tradingv1.OrderStatus_ORDER_STATUS_CANCELED, "order.canceled"},
		{"filled", false, tradingv1.OrderStatus_ORDER_STATUS_FILLED, "order.filled"},
	} {
		t.Run(tc.broker, func(t *testing.T) {
			h := newRLFakeHarness(failFirstCancel(errors.New("status 503"), func() (*broker.BrokerOrder, error) {
				bo := &broker.BrokerOrder{BrokerOrderID: "b-1", Status: tc.broker}
				if tc.broker == "filled" {
					bo.FilledQty, bo.FilledAvgPrice = 10, 99.5
				}
				return bo, nil
			}))
			resp, err := cancelOrd1(h)
			got := storedOrder(h)
			if err != nil || resp.Success != tc.success || got.Status != tc.status || got.IntentState != tradingv1.IntentState_INTENT_STATE_COMPLETED {
				t.Fatalf("cancel = %+v, err = %v, ord-1 = %v / %v; want success %v and %v", resp, err, got.Status, got.IntentState, tc.success, tc.status)
			}
			waitForLedgerEvents(t, h.ledger, 1)
			if len(eventsOfType(h.ledger, tc.event)) != 1 {
				t.Fatalf("want one %s event", tc.event)
			}
		})
	}
}

func TestCancelOrder_AbsentAtBroker_F405_AC4(t *testing.T) {
	h := newRLFakeHarness(failFirstCancel(errors.New("status 404"), func() (*broker.BrokerOrder, error) {
		return nil, fmt.Errorf("get order: %w", broker.ErrOrderNotFound)
	}))
	wantCanceled(t, h, 1)
}

func TestCancelOrder_UnknownOutcomeIsSentAgain_F405_AC5(t *testing.T) {
	h := newRLFakeHarness(&fakeBroker{})
	unknownCancel(t, h)
	wantCanceled(t, h, 1)
	for _, rec := range h.intents.recs {
		if rec.State != repository.IntentStateCompleted {
			t.Fatalf("cancel intent state = %d, want COMPLETED", rec.State)
		}
	}
}

func TestCancelOrder_AccountWithoutConnection_F405_AC6(t *testing.T) {
	// An order still waiting for approval was never sent: it needs no connection.
	waiting := newRLFakeHarness(&fakeBroker{})
	delete(waiting.svc.brokers, "acct-1")
	waiting.svc.accountRepo = &fallbackLookupRepo{rows: map[string]*repository.BrokerAccountRecord{"acct-1": {ID: "acct-1", IsActive: true}}}
	storedOrder(waiting).BrokerOrderId = ""
	storedOrder(waiting).Status = tradingv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL
	if resp, err := cancelOrd1(waiting); err != nil || !resp.Success {
		t.Fatalf("cancel of an order waiting for approval = %+v, err = %v", resp, err)
	}
	waitForLedgerEvents(t, waiting.ledger, 1)

	for _, tc := range []struct {
		name string
		repo *fallbackLookupRepo
		code codes.Code // OK: canceled here
	}{
		{"registered", &fallbackLookupRepo{rows: map[string]*repository.BrokerAccountRecord{"acct-1": {ID: "acct-1", IsActive: true}}}, codes.FailedPrecondition},
		{"not readable", &fallbackLookupRepo{err: errors.New("db unavailable")}, codes.Unavailable},
		{"removed", &fallbackLookupRepo{rows: map[string]*repository.BrokerAccountRecord{"acct-1": {ID: "acct-1"}}}, codes.OK},
		{"no record", &fallbackLookupRepo{}, codes.OK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRLFakeHarness(&fakeBroker{})
			delete(h.svc.brokers, "acct-1")
			h.svc.accountRepo = tc.repo
			resp, err := cancelOrd1(h)
			if tc.code == codes.OK {
				if err != nil || !resp.Success || storedOrder(h).Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
					t.Fatalf("cancel = %+v, err = %v; want CANCELED here", resp, err)
				}
				waitForLedgerEvents(t, h.ledger, 1)
				return
			}
			wantCodeContaining(t, err, tc.code, "was not canceled")
			wantUnchanged(t, h)
		})
	}
}

// unknownCancel records an earlier cancel of ord-1 whose outcome is unknown.
func unknownCancel(t *testing.T, h *rlFakeHarness) {
	t.Helper()
	id, hash, err := deriveReplaceCancelIntentID(&tradingv1.CancelOrderRequest{OrderId: "ord-1"})
	if err != nil {
		t.Fatal(err)
	}
	h.intents.recs[id] = &repository.OrderIntentRecord{IntentID: id, OrderID: "ord-1", RequestHash: hash, State: repository.IntentStateUnknown}
	storedOrder(h).IntentState = tradingv1.IntentState_INTENT_STATE_UNKNOWN
}

func TestCancelOrder_RepeatedUnknownThenUnconfirmed_F405_AC5(t *testing.T) {
	h := newRLFakeHarness(failFirstCancel(errors.New("status 503"), func() (*broker.BrokerOrder, error) {
		return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "accepted"}, nil
	}))
	unknownCancel(t, h)
	_, err := cancelOrd1(h)
	wantCodeContaining(t, err, codes.Unavailable, "cancel again")
	wantUnchanged(t, h)
}

func TestFill_RecordedOnceWhileACancelIsUnderWay_F405_AC7(t *testing.T) {
	var h *rlFakeHarness
	filled := func(context.Context, string) (*broker.BrokerOrder, error) {
		return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "filled", FilledQty: 10, FilledAvgPrice: 99.5}, nil
	}
	h = newRLFakeHarness(&fakeBroker{getOrderFn: filled, cancelOrderFn: func(ctx context.Context, _ string) error {
		h.svc.pollFills(ctx)
		return errors.New("status 503")
	}})
	resp, err := cancelOrd1(h)
	if err != nil || resp.Success || storedOrder(h).Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED {
		t.Fatalf("cancel = %+v, err = %v, ord-1 = %v; want not canceled and FILLED", resp, err, storedOrder(h).Status)
	}
	h.svc.pollFills(context.Background())
	waitForLedgerEvents(t, h.ledger, 1)
	time.Sleep(50 * time.Millisecond) // a second event would come from its own goroutine
	if n := len(eventsOfType(h.ledger, "order.filled")); n != 1 {
		t.Fatalf("order.filled events = %d, want 1", n)
	}
}

func TestFill_LateReadDoesNotReviveAFinishedOrder_F405_AC7(t *testing.T) {
	var h *rlFakeHarness
	h = newRLFakeHarness(&fakeBroker{getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
		if _, err := cancelOrd1(h); err != nil { // the cancel succeeds after the broker built this answer
			t.Errorf("cancel: %v", err)
		}
		return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "new"}, nil
	}})
	h.svc.pollFills(context.Background())
	if got := storedOrder(h).Status; got != tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
		t.Fatalf("ord-1 = %v, want still CANCELED", got)
	}
	waitForLedgerEvents(t, h.ledger, 1)
}

func TestCanceledWithAPartialFill_KeepsTheFill_F405_AC8(t *testing.T) {
	read := func() (*broker.BrokerOrder, error) {
		return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "canceled", FilledQty: 4, FilledAvgPrice: 99.5}, nil
	}
	for name, run := range map[string]func(h *rlFakeHarness) error{
		"read after the cancel":  func(h *rlFakeHarness) error { _, err := cancelOrd1(h); return err },
		"read by the fill check": func(h *rlFakeHarness) error { h.svc.pollFills(context.Background()); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			h := newRLFakeHarness(failFirstCancel(errors.New("status 503"), read))
			if err := run(h); err != nil {
				t.Fatal(err)
			}
			got := storedOrder(h)
			if got.Status != tradingv1.OrderStatus_ORDER_STATUS_CANCELED || got.FilledQty != 4 || got.FilledAvgPrice != 99.5 {
				t.Fatalf("ord-1 = %v with %v at %v, want CANCELED with 4 at 99.5", got.Status, got.FilledQty, got.FilledAvgPrice)
			}
			waitForLedgerEvents(t, h.ledger, 2)
			if p, c := len(eventsOfType(h.ledger, "order.partially_filled")), len(eventsOfType(h.ledger, "order.canceled")); p != 1 || c != 1 {
				t.Fatalf("partial fill events = %d, cancel events = %d; want one each", p, c)
			}
		})
	}
}

func TestCancelOrder_AlreadyCanceledTellsItOnce_F405_AC9(t *testing.T) {
	h := newRLFakeHarness(&fakeBroker{
		cancelOrderFn: notCancelable,
		getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{BrokerOrderID: "b-1", Status: "canceled"}, nil
		},
	})
	h.svc.pollFills(context.Background())
	if resp, err := cancelOrd1(h); err != nil || !resp.Success {
		t.Fatalf("cancel = %+v, err = %v", resp, err)
	}
	waitForLedgerEvents(t, h.ledger, 1)
	time.Sleep(50 * time.Millisecond) // a second event would come from its own goroutine
	if n := len(eventsOfType(h.ledger, "order.canceled")); n != 1 {
		t.Fatalf("order.canceled events = %d, want 1", n)
	}
}

func TestCancelOrder_IBKRStatusWords_F405_AC10(t *testing.T) {
	for word, want := range map[string]tradingv1.OrderStatus{
		"Cancelled": tradingv1.OrderStatus_ORDER_STATUS_CANCELED,
		"Filled":    tradingv1.OrderStatus_ORDER_STATUS_FILLED,
	} {
		h := newRLFakeHarness(failFirstCancel(errors.New("ibkr CancelOrder: status 500"), func() (*broker.BrokerOrder, error) {
			bo := &broker.BrokerOrder{BrokerOrderID: "b-1", Status: word}
			if word == "Filled" {
				bo.FilledQty = 10
			}
			return bo, nil
		}))
		entry := h.svc.brokers["acct-1"]
		entry.brokerType = int32(ibkrBT)
		h.svc.brokers["acct-1"] = entry
		if _, err := cancelOrd1(h); err != nil || storedOrder(h).Status != want {
			t.Fatalf("%s: ord-1 = %v, err = %v; want %v", word, storedOrder(h).Status, err, want)
		}
		waitForLedgerEvents(t, h.ledger, 1)
	}
}
