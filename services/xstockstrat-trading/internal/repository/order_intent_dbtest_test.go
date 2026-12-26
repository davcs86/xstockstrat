//go:build dbtest

package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
)

// @AC-1 @feature-403: PostgreSQL accepts the outcome in both driver modes, and it reads back as the order.
func TestOrderIntent_OutcomeIsSaved_F403_AC1(t *testing.T) {
	for _, mode := range execModes() {
		t.Run(mode.name, func(t *testing.T) {
			ctx, pool := context.Background(), testPool(t, mode.opt)
			repo := NewOrderIntentRepo(pool)
			account := uuid.NewString()
			t.Cleanup(func() {
				if _, err := pool.Exec(context.Background(), `DELETE FROM trading.order_intents WHERE broker_account_id = $1`, account); err != nil {
					t.Errorf("cleanup order_intents: %v", err)
				}
			})
			order := &tradingv1.Order{OrderId: uuid.NewString(), Symbol: "AAPL", Qty: 10, LimitPrice: 100, BrokerOrderId: "b-1"}
			response, err := protojson.Marshal(order)
			if err != nil {
				t.Fatal(err)
			}
			intent := &OrderIntentRecord{IntentID: uuid.NewString(), OrderID: order.OrderId, RequestHash: "h", BrokerAccountID: account}
			if ok, err := repo.InsertIntent(ctx, intent); err != nil || !ok {
				t.Fatalf("insert: ok = %v, err = %v", ok, err)
			}
			if err := repo.FinalizeIntent(ctx, intent.IntentID, order.OrderId, IntentStateCompleted, response); err != nil {
				t.Fatalf("finalize: %v", err)
			}
			seen, err := repo.GetIntentByID(ctx, intent.IntentID)
			if err != nil || seen.State != IntentStateCompleted {
				t.Fatalf("read back: %+v, err = %v; want COMPLETED", seen, err)
			}
			var stored tradingv1.Order
			if err := protojson.Unmarshal(seen.LatestResponse, &stored); err != nil || !proto.Equal(&stored, order) {
				t.Fatalf("saved response = %s, err = %v; want the order", seen.LatestResponse, err)
			}

			// @AC-7: of two callers that saw the same finished row, one reopens it.
			for i, want := range []bool{true, false} {
				if got, err := repo.ReopenFinishedIntent(ctx, seen, order.OrderId); err != nil || got != want {
					t.Fatalf("reopen %d = %v, err = %v; want %v", i+1, got, err, want)
				}
			}
			if rec, err := repo.GetIntentByID(ctx, intent.IntentID); err != nil || rec.State != IntentStatePending {
				t.Fatalf("after the reopen: %+v, err = %v; want PENDING", rec, err)
			}
			if err := repo.FinalizeIntent(ctx, intent.IntentID, order.OrderId, IntentStateUnknown, nil); err != nil {
				t.Fatalf("finalize without a response: %v", err)
			}
			// @AC-5 @feature-405: an unknown outcome can be reopened, by the caller that saw it.
			unknown, err := repo.GetIntentByID(ctx, intent.IntentID)
			if err != nil {
				t.Fatalf("read back: %v", err)
			}
			for i, want := range []bool{true, false} {
				if got, err := repo.ReopenFinishedIntent(ctx, unknown, order.OrderId); err != nil || got != want {
					t.Fatalf("reopen unknown %d = %v, err = %v; want %v", i+1, got, err, want)
				}
			}
			if err := repo.FinalizeIntent(ctx, intent.IntentID, order.OrderId, IntentStateUnknown, nil); err != nil {
				t.Fatalf("finalize again: %v", err)
			}
			if ok, err := repo.ResolveUnknownIntent(ctx, intent.IntentID, IntentStateCompleted, response); err != nil || !ok {
				t.Fatalf("resolve: ok = %v, err = %v", ok, err)
			}
		})
	}
}
