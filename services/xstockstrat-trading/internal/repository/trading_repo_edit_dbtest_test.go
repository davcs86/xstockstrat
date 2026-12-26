//go:build dbtest

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
)

// Feature 390 @AC-144: the values of an edit survive a restart (the start-up load reads these rows).
func TestTradingRepoDB_EditedValuesAreStored_F390_AC144(t *testing.T) {
	for _, m := range execModes() {
		t.Run(m.name, func(t *testing.T) {
			pool := testPool(t, m.opt)
			ctx := context.Background()
			repo := NewTradingRepoWithDB(pool)
			order := &tradingv1.Order{
				OrderId: uuid.NewString(), AccountId: dbtestID(t, "acct"), UserId: dbtestID(t, "user"),
				BrokerOrderId: "b-1", Symbol: "AAPL", Side: tradingv1.OrderSide_ORDER_SIDE_BUY,
				OrderType: tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT, Status: tradingv1.OrderStatus_ORDER_STATUS_NEW,
				Qty: 10, LimitPrice: 100, StopPrice: 98, TimeInForce: tradingv1.TimeInForce_TIME_IN_FORCE_DAY,
				TradingMode: commonv1.TradingMode_TRADING_MODE_PAPER,
				CreatedAt:   timestamppb.New(time.Now().Truncate(time.Microsecond)),
			}
			if err := repo.UpsertOrder(ctx, order); err != nil {
				t.Fatalf("UpsertOrder (placed): %v", err)
			}
			order.BrokerOrderId, order.Qty, order.LimitPrice, order.StopPrice = "b-2", 7, 99.5, 97.5
			order.TimeInForce = tradingv1.TimeInForce_TIME_IN_FORCE_GTC
			if err := repo.UpsertOrder(ctx, order); err != nil {
				t.Fatalf("UpsertOrder (edited): %v", err)
			}

			inflight, err := repo.ListSubmittedOrders(ctx)
			if err != nil {
				t.Fatalf("ListSubmittedOrders: %v", err)
			}
			var got *tradingv1.Order
			for _, o := range inflight {
				if o.OrderId == order.OrderId {
					if got != nil {
						t.Fatalf("order %s was loaded twice", order.OrderId)
					}
					got = o
				}
			}
			if got == nil {
				t.Fatalf("order %s is not among the %d in-flight orders", order.OrderId, len(inflight))
			}
			if got.BrokerOrderId != "b-2" || got.Qty != 7 || got.LimitPrice != 99.5 || got.StopPrice != 97.5 ||
				got.TimeInForce != tradingv1.TimeInForce_TIME_IN_FORCE_GTC {
				t.Fatalf("loaded order = broker id %q, quantity %v, limit %v, stop %v, time in force %v; want b-2, 7, 99.5, 97.5, GTC",
					got.BrokerOrderId, got.Qty, got.LimitPrice, got.StopPrice, got.TimeInForce)
			}
		})
	}
}
