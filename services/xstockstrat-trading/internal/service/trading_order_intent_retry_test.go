package service

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/repository"
)

// Feature 403: order outcomes are saved, and a refused or outdated request reaches the broker again.

var errBrokerRefused = errors.New("alpaca replace error (status 422): cannot replace order in accepted status")

// scriptedEdits answers the n-th broker edit with errs[n] (nil or past the end = accepted).
func scriptedEdits(errs ...error) (*fakeBroker, *int) {
	n := 0
	return &fakeBroker{replaceOrderFn: func(context.Context, string, broker.OrderRequest) (*broker.BrokerOrder, error) {
		n++
		if n <= len(errs) && errs[n-1] != nil {
			return nil, errs[n-1]
		}
		return &broker.BrokerOrder{BrokerOrderID: "b-1"}, nil
	}}, &n
}

func editQty(qty float64) *tradingv1.ReplaceOrderRequest {
	return &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: qty}
}

func mustEdit(t *testing.T, h *rlFakeHarness, ctx context.Context, qty float64) {
	t.Helper()
	order, err := h.svc.ReplaceOrder(ctx, editQty(qty))
	if err != nil || order.Qty != qty || storedOrder(h).Qty != qty {
		t.Fatalf("edit to %v: order = %+v, err = %v", qty, order, err)
	}
}

// hookedIntentRepo runs a hook once, at the point where another request can overtake this one.
type hookedIntentRepo struct {
	*memIntentRepo
	beforeInsert, afterGet func()
}

func (r *hookedIntentRepo) InsertIntent(ctx context.Context, rec *repository.OrderIntentRecord) (bool, error) {
	if hook := r.beforeInsert; hook != nil {
		r.beforeInsert = nil
		hook()
	}
	return r.memIntentRepo.InsertIntent(ctx, rec)
}

func (r *hookedIntentRepo) GetIntentByID(ctx context.Context, id string) (*repository.OrderIntentRecord, error) {
	rec, err := r.memIntentRepo.GetIntentByID(ctx, id)
	if hook := r.afterGet; hook != nil {
		r.afterGet = nil
		hook()
	}
	return rec, err
}

func TestReplaceOrder_RefusedEditIsSentAgain_F403_AC2(t *testing.T) {
	fb, sent := scriptedEdits(errBrokerRefused)
	h, ctx := editHarness(t, fb, false)

	if _, err := h.svc.ReplaceOrder(ctx, editQty(7)); err == nil {
		t.Fatal("a refused edit returned no error")
	}
	if got := storedOrder(h).IntentState; got != tradingv1.IntentState_INTENT_STATE_REJECTED {
		t.Fatalf("intent state after the refusal = %v, want REJECTED", got)
	}
	mustEdit(t, h, ctx, 7)
	if *sent != 2 {
		t.Fatalf("broker edits = %d, want 2", *sent)
	}
}

func TestReplaceOrder_EditBackToEarlierValuesIsSent_F403_AC3(t *testing.T) {
	fb, sent := scriptedEdits()
	h, ctx := editHarness(t, fb, false)
	mustEdit(t, h, ctx, 7)
	mustEdit(t, h, ctx, 10)
	mustEdit(t, h, ctx, 7)
	if *sent != 3 {
		t.Fatalf("broker edits = %d, want 3", *sent)
	}
}

func placeHarness(brokerType commonv1.BrokerType, errs ...error) (*rlFakeHarness, *[]string) {
	var ids []string
	h := newRLFakeHarness(&fakeBroker{submitOrderFn: func(_ context.Context, req broker.OrderRequest) (*broker.BrokerOrder, error) {
		ids = append(ids, req.ClientOrderID)
		if n := len(ids); n <= len(errs) && errs[n-1] != nil {
			return nil, errs[n-1]
		}
		return &broker.BrokerOrder{BrokerOrderID: "b-9", Status: "new"}, nil
	}})
	entry := h.svc.brokers["acct-1"]
	entry.brokerType = int32(brokerType)
	h.svc.brokers["acct-1"] = entry
	return h, &ids
}

func TestPlaceOrder_RefusedAlpacaOrderIsSentAgain_F403_AC4(t *testing.T) {
	h, ids := placeHarness(alpacaBT, errors.New("alpaca broker error (status 403): insufficient buying power"))
	ctx := ctxAsUser("u-1")

	if _, err := h.svc.PlaceOrder(ctx, placeReq()); err == nil {
		t.Fatal("a refused order returned no error")
	}
	order, err := h.svc.PlaceOrder(ctx, placeReq())
	if err != nil || order.BrokerOrderId != "b-9" || order.Status == tradingv1.OrderStatus_ORDER_STATUS_REJECTED {
		t.Fatalf("second submission: order = %+v, err = %v; want the accepted order b-9", order, err)
	}
	if len(*ids) != 2 || (*ids)[0] != (*ids)[1] {
		t.Fatalf("broker client order ids = %v, want the same id twice", *ids)
	}
	replay, err := h.svc.PlaceOrder(ctx, placeReq())
	if err != nil || replay.OrderId != order.OrderId || len(*ids) != 2 {
		t.Fatalf("replay of the accepted order: %+v, err = %v, submissions = %d; want the saved order and still 2", replay, err, len(*ids))
	}
}

func TestPlaceOrder_RefusedIBKROrderIsNotSentAgain_F403_AC5(t *testing.T) {
	h, ids := placeHarness(commonv1.BrokerType_BROKER_TYPE_IBKR, errors.New("ibkr SubmitOrder: status 400"))
	ctx := ctxAsUser("u-1")

	if _, err := h.svc.PlaceOrder(ctx, placeReq()); err == nil {
		t.Fatal("a refused order returned no error")
	}
	_, err := h.svc.PlaceOrder(ctx, placeReq())
	wantCodeContaining(t, err, codes.FailedPrecondition, "the broker refused order")
	if len(*ids) != 1 {
		t.Fatalf("submissions = %d, want 1", len(*ids))
	}
}

func TestPlaceOrder_CompletedWithoutSavedResponse_F403_AC6(t *testing.T) {
	h, ids := placeHarness(alpacaBT)
	ctx := ctxAsUser("u-1")
	hash, err := placeOrderRequestHash(placeReq())
	if err != nil {
		t.Fatal(err)
	}
	h.intents.recs["c-1"] = &repository.OrderIntentRecord{
		IntentID: "c-1", OrderID: "ord-1", RequestHash: hex.EncodeToString(hash), State: repository.IntentStateCompleted,
	}
	order, err := h.svc.PlaceOrder(ctx, placeReq())
	if err != nil || order != storedOrder(h) || len(*ids) != 0 {
		t.Fatalf("order = %+v, err = %v, submissions = %d; want the current ord-1 and none", order, err, len(*ids))
	}
}

func TestReplaceOrder_ConcurrentRetriesSendOne_F403_AC7(t *testing.T) {
	fb, sent := scriptedEdits(errBrokerRefused)
	h, ctx := editHarness(t, fb, false)
	if _, err := h.svc.ReplaceOrder(ctx, editQty(7)); err == nil {
		t.Fatal("a refused edit returned no error")
	}
	h.svc.orderIntentRepo = &hookedIntentRepo{memIntentRepo: h.intents, afterGet: func() { mustEdit(t, h, ctx, 7) }}

	_, err := h.svc.ReplaceOrder(ctx, editQty(7))
	wantCodeContaining(t, err, codes.FailedPrecondition, "still pending")
	if *sent != 2 {
		t.Fatalf("broker edits = %d, want the refused one and one retry", *sent)
	}
}

func TestReplaceOrder_DoubleClickSendsOne_F403_AC8(t *testing.T) {
	fb, sent := scriptedEdits()
	h, ctx := editHarness(t, fb, false)
	h.svc.orderIntentRepo = &hookedIntentRepo{memIntentRepo: h.intents, beforeInsert: func() { mustEdit(t, h, ctx, 7) }}

	order, err := h.svc.ReplaceOrder(ctx, editQty(7))
	if err != nil || order.Qty != 7 || *sent != 1 {
		t.Fatalf("second click: order = %+v, err = %v, broker edits = %d; want quantity 7 and 1", order, err, *sent)
	}
}

func TestReplaceOrder_SentAgainAfterALostLaterEdit_F403_AC9(t *testing.T) {
	fb, sent := scriptedEdits(nil, context.DeadlineExceeded)
	h, ctx := editHarness(t, fb, false)
	mustEdit(t, h, ctx, 7)
	if _, err := h.svc.ReplaceOrder(ctx, editQty(10)); err == nil {
		t.Fatal("a timed-out edit returned no error")
	}
	mustEdit(t, h, ctx, 7)
	if *sent != 3 {
		t.Fatalf("broker edits = %d, want 3", *sent)
	}
}

func wantCodeContaining(t *testing.T, err error, code codes.Code, want string) {
	t.Helper()
	if grpcstatus.Code(err) != code || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %v containing %q", err, code, want)
	}
}
