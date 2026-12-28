package service

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pashagolub/pgxmock/v4"
	"google.golang.org/grpc"

	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/testdata"
)

func filledEntry(orderID, accountID string, qty float64) *tradingv1.Order {
	return &tradingv1.Order{
		OrderId: orderID, BrokerOrderId: "b-" + orderID[len("ord-"):], UserId: "u-1", AccountId: accountID, Symbol: "AAPL",
		Side: tradingv1.OrderSide_ORDER_SIDE_BUY, Status: tradingv1.OrderStatus_ORDER_STATUS_FILLED, Qty: qty, FilledQty: qty,
		TradingMode: modePaper,
	}
}

// inMemory puts ord-1 back in memory and makes its stored row unreadable: only the copy in memory can answer.
func (h *lostEntryHarness) inMemory() {
	h.svc.orders["ord-1"] = filledEntry("ord-1", "paper-1", 10)
	h.table.put("ord-1", map[string]any{"broker_order_id": "b-stale", "status": "filled", "account_id": "paper-1", "broker_type": int32(alpacaBT)})
}

// Feature 416 @AC-1, @AC-2: an entry in memory is treated like one that is not.
func TestBracketWatchdog_InMemoryEntryIsCheckedAtAlpaca_F416_AC1(t *testing.T) {
	lostEntryTest(t, "sells the entry's shares only", func(t *testing.T, h *lostEntryHarness) {
		h.inMemory()
		h.held["AAPL"] = 110
		h.tick(3)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceling, false, 0)
		h.finish("filled", 1)
		h.tick(1)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceled, false, 0)
	})
	lostEntryTest(t, "leaves a protected position alone", func(t *testing.T, h *lostEntryHarness) {
		h.inMemory()
		h.legs("held", 0, "new", 0)
		h.tick(3)
		h.wantNoOrderSent(t)
		h.wantBracket(t, bracketStatusActive, false, 0)
	})
	lostEntryTest(t, "two brackets never sell a share twice", func(t *testing.T, h *lostEntryHarness) {
		h.inMemory()
		h.expire(t, "paper-1", "ord-2")
		h.svc.orders["ord-2"] = filledEntry("ord-2", "paper-1", 5)
		h.orders, h.held["AAPL"] = append([]*alpacaRow{entryRow("2", 5)}, h.orders...), 15
		h.tick(3)
		if h.attempts != 1 {
			t.Fatalf("closing orders while the first works = %d, want 1", h.attempts)
		}
		h.finish("filled", 1)
		h.tick(3)
		h.finish("filled", 1)
		h.tick(1)
		if h.attempts != 2 || h.held["AAPL"] != 0 {
			t.Fatalf("closing orders = %d, still held %g; want 2 and none", h.attempts, h.held["AAPL"])
		}
	})
}

// Feature 415 @AC-13 (added by feature 416): a rate-limited read halts, and the check goes on.
func TestBracketWatchdog_RateLimitedReadIsRepeated_F415_AC13(t *testing.T) {
	lostEntryTest(t, "one minute", func(t *testing.T, h *lostEntryHarness) {
		end := time.Now().Add(time.Minute)
		h.wire.on("/v2/orders", func(r *http.Request) (int, string) {
			if time.Now().Before(end) {
				return http.StatusTooManyRequests, `{"message":"too many requests"}`
			}
			return h.serveOrders(r)
		})
		h.tick(5)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceling, true, 1)
		if body := h.alerts("halt")[0].Body; !strings.Contains(body, "xstockstrat keeps trying") {
			t.Fatalf("alert = %q, want that it keeps trying", body)
		}
	})
}

// positionBook is a portfolio that holds AAPL; it does not notice the closing orders of the test.
type positionBook struct {
	portfoliov1.PortfolioServiceClient
	qty float64
}

func (p *positionBook) GetPosition(context.Context, *portfoliov1.GetPositionRequest, ...grpc.CallOption) (*portfoliov1.Position, error) {
	return &portfoliov1.Position{Symbol: "AAPL", Qty: p.qty}, nil
}

// ibkrWatchdog is a service that was not restarted: IBKR account "ib-1" with the filled entries it was given.
type ibkrWatchdog struct {
	*restartedWatchdog
	book *positionBook
	mu   sync.Mutex
	sent []broker.OrderRequest
}

func ibkrWatchdogTest(t *testing.T, name string, held float64, entries []*tradingv1.Order, submit func(n int) (*broker.BrokerOrder, error), fn func(t *testing.T, h *ibkrWatchdog)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := &ibkrWatchdog{restartedWatchdog: afterRestart(t), book: &positionBook{qty: held}}
			h.svc.portfolio = h.book
			h.svc.brokers["ib-1"] = brokerPoolEntry{brokerType: int32(ibkrBT), userID: "u-1", isPaper: true, client: &fakeBroker{
				submitOrderFn: func(_ context.Context, req broker.OrderRequest) (*broker.BrokerOrder, error) {
					h.mu.Lock()
					h.sent = append(h.sent, req)
					n := len(h.sent)
					h.mu.Unlock()
					if submit != nil {
						return submit(n)
					}
					return &broker.BrokerOrder{BrokerOrderID: "close-" + shares(float64(n)), Status: "accepted"}, nil
				},
			}}
			for _, e := range entries {
				h.svc.orders[e.OrderId] = e
				if err := h.brackets.CreateBracket(context.Background(), &repository.OrderBracketRecord{
					AccountID: "ib-1", OrderID: e.OrderId, BrokerType: int32(ibkrBT), Status: bracketStatusSubmitting, ProtectionDeadline: time.Now().Add(-time.Minute),
				}); err != nil {
					t.Fatal(err)
				}
			}
			fn(t, h)
		})
	})
}

func (h *ibkrWatchdog) wantSent(t *testing.T, want ...string) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []string
	for _, r := range h.sent {
		got = append(got, r.Side+" "+shares(r.Qty))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("closing orders = %q, want %q", got, want)
	}
}

func (h *ibkrWatchdog) wantState(t *testing.T, orderID string, status int32, halted bool) {
	t.Helper()
	if got := h.bracket(t, orderID); got.Status != status || h.svc.isAccountHalted("ib-1") != halted {
		t.Fatalf("%s: bracket status = %d (%q), halted = %v; want %d, %v", orderID, got.Status, got.FailReason, h.svc.isAccountHalted("ib-1"), status, halted)
	}
}

// wantHalt checks the one alert of a bracket that was not closed.
func (h *ibkrWatchdog) wantHalt(t *testing.T, orderID, why string) {
	t.Helper()
	h.wantState(t, orderID, bracketStatusFailed, true)
	n := 0
	for _, a := range append(h.alerts("halt"), h.alerts("bracket")...) {
		if strings.Contains(a.Body, "entry order "+orderID+".") && strings.Contains(a.Body, why) && a.TargetUserId == "u-1" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("alerts for %s with %q = %d, want 1", orderID, why, n)
	}
}

func oneEntry() []*tradingv1.Order { return []*tradingv1.Order{filledEntry("ord-1", "ib-1", 10)} }

// Feature 416 @AC-4: on IBKR one closing order for at most the entry's shares; the bracket ends with it.
func TestBracketWatchdog_IBKRSellsTheEntrysSharesOnly_F416_AC4(t *testing.T) {
	short := filledEntry("ord-1", "ib-1", 10)
	short.Side = tradingv1.OrderSide_ORDER_SIDE_SELL
	for name, tc := range map[string]struct {
		entry *tradingv1.Order
		held  float64
		want  string
	}{
		"more held than bought": {filledEntry("ord-1", "ib-1", 10), 110, "sell 10"},
		"fewer held":            {filledEntry("ord-1", "ib-1", 10), 4, "sell 4"},
		"short entry":           {short, -110, "buy 10"},
	} {
		ibkrWatchdogTest(t, name, tc.held, []*tradingv1.Order{tc.entry}, nil, func(t *testing.T, h *ibkrWatchdog) {
			h.tick(3)
			h.wantSent(t, tc.want)
			h.wantState(t, "ord-1", bracketStatusCanceled, false)
			if a := h.alerts("order"); len(a) != 1 || !strings.Contains(a[0].Body, "check at the broker that it filled") {
				t.Fatalf("closing alerts = %v, want 1 that asks to check the fill", a)
			}
		})
	}
	ibkrWatchdogTest(t, "canceled write fails", 10, oneEntry(), nil, func(t *testing.T, h *ibkrWatchdog) {
		h.svc.bracketRepo = &failingStatusWrites{fakeBracketRepo: h.brackets, left: 1}
		h.tick(3)
		h.wantSent(t, "sell 10")
		h.wantState(t, "ord-1", bracketStatusCanceled, false)
	})
}

type failingStatusWrites struct {
	*fakeBracketRepo
	left int
}

func (r *failingStatusWrites) UpdateBracketStatus(ctx context.Context, id string, status int32, stop, tp, reason string) error {
	if r.left > 0 {
		r.left--
		return errors.New("database unavailable")
	}
	return r.fakeBracketRepo.UpdateBracketStatus(ctx, id, status, stop, tp, reason)
}

// Feature 416 @AC-5: without shares of the entry on record nothing is sent, now or when the user buys again.
func TestBracketWatchdog_IBKRNoSharesHalts_F416_AC5(t *testing.T) {
	for _, held := range []float64{0, -5} {
		ibkrWatchdogTest(t, shares(held), held, oneEntry(), nil, func(t *testing.T, h *ibkrWatchdog) {
			h.tick(1)
			h.book.qty = 10
			h.tick(3)
			h.wantSent(t)
			h.wantHalt(t, "ord-1", "No order was sent")
		})
	}
}

// Feature 416 @AC-6: a closing order that was refused or got no answer is not sent again by a later tick.
func TestBracketWatchdog_IBKRUnclearAnswer_F416_AC6(t *testing.T) {
	ibkrWatchdogTest(t, "timeout", 10, oneEntry(),
		func(int) (*broker.BrokerOrder, error) { return nil, context.DeadlineExceeded },
		func(t *testing.T, h *ibkrWatchdog) {
			h.tick(3)
			h.wantSent(t, "sell 10")
			h.wantHalt(t, "ord-1", "refused or not confirmed")
		})
	ibkrWatchdogTest(t, "timeout, and the result is not saved", 10, oneEntry(),
		func(int) (*broker.BrokerOrder, error) { return nil, context.DeadlineExceeded },
		func(t *testing.T, h *ibkrWatchdog) {
			h.svc.bracketRepo = &failingStatusWrites{fakeBracketRepo: h.brackets, left: 1}
			h.tick(3)
			h.wantSent(t, "sell 10")
			h.wantState(t, "ord-1", bracketStatusFailed, true)
		})
	ibkrWatchdogTest(t, "always refused", 10, oneEntry(),
		func(int) (*broker.BrokerOrder, error) { return nil, errors.New("order refused") },
		func(t *testing.T, h *ibkrWatchdog) {
			h.tick(3)
			h.wantSent(t, "sell 10", "sell 10", "sell 10", "sell 10")
			h.wantHalt(t, "ord-1", "refused or not confirmed")
		})
	ibkrWatchdogTest(t, "rate limited 6 times", 10, oneEntry(),
		func(n int) (*broker.BrokerOrder, error) {
			if n <= 6 {
				return nil, broker.ErrRateLimited
			}
			return &broker.BrokerOrder{BrokerOrderID: "close", Status: "accepted"}, nil
		},
		func(t *testing.T, h *ibkrWatchdog) {
			h.tick(3)
			if a := h.alerts("halt"); len(h.sent) != 7 || len(a) != 1 || !strings.Contains(a[0].Body, "xstockstrat keeps trying") {
				t.Fatalf("submits = %d, halt alerts = %v; want 7 and 1", len(h.sent), a)
			}
			h.wantState(t, "ord-1", bracketStatusCanceled, true)
		})
}

// Feature 416 @AC-7: the position on record may still show what the first order sold, so the second bracket halts.
func TestBracketWatchdog_IBKRSecondBracketOfTheSymbol_F416_AC7(t *testing.T) {
	entries := []*tradingv1.Order{filledEntry("ord-1", "ib-1", 10), filledEntry("ord-2", "ib-1", 10)}
	ibkrWatchdogTest(t, "two brackets", 15, entries, nil, func(t *testing.T, h *ibkrWatchdog) {
		h.tick(3)
		h.wantSent(t, "sell 10")
		second := "ord-2"
		if h.bracket(t, "ord-1").Status == bracketStatusFailed {
			second = "ord-1"
		}
		h.wantHalt(t, second, "a closing order for another AAPL bracket was sent")
	})
}

// Feature 416 @AC-8: the stop was placed, only its row could not be saved.
func TestBracketWatchdog_IBKRPlacedStopIsKept_F416_AC8(t *testing.T) {
	ibkrWatchdogTest(t, "activation failed", 10, nil, nil, func(t *testing.T, h *ibkrWatchdog) {
		entry := filledEntry("ord-1", "ib-1", 10)
		h.svc.orders["ord-1"] = entry
		pooled := h.svc.brokers["ib-1"]
		pooled.client.(*fakeBroker).submitBracketLegsFn = func(context.Context, string, string, broker.BracketLegsRequest) (*broker.BracketLegsResponse, error) {
			return &broker.BracketLegsResponse{StopLegOrderID: "stop-9", TakeProfitLegOrderID: "tp-9"}, nil
		}
		repo := &failingActivation{fakeBracketRepo: h.brackets, left: 2}
		h.svc.bracketRepo = repo
		h.svc.createBracket(context.Background(), entry, pooled, &broker.BrokerOrder{}, 95, 110, time.Now().Add(-time.Minute))
		h.tick(3)
		h.wantSent(t)
		h.wantState(t, "ord-1", bracketStatusActive, false)
		if got := h.bracket(t, "ord-1").StopLegOrderID; got != "stop-9" {
			t.Fatalf("stop leg = %q, want stop-9", got)
		}
	})
}

type failingActivation struct {
	*fakeBracketRepo
	left int
}

func (r *failingActivation) ActivateBracket(ctx context.Context, id, stop, tp string, parent repository.BracketLegParent) error {
	if r.left > 0 {
		r.left--
		return errors.New("database unavailable")
	}
	return r.fakeBracketRepo.ActivateBracket(ctx, id, stop, tp, parent)
}

// Feature 416 @AC-9: an IBKR entry that boot loaded halts, as any entry from before a restart.
func TestBracketWatchdog_IBKREntryLoadedAtBoot_F416_AC9(t *testing.T) {
	ibkrWatchdogTest(t, "boot", 10, oneEntry(), nil, func(t *testing.T, h *ibkrWatchdog) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()
		row := testdata.NewOrderRow("ord-1", time.Now(), 4)
		for i, c := range testdata.OrderRowColumns {
			switch c {
			case "status":
				row[i] = "partially_filled"
			case "account_id":
				row[i] = "ib-1"
			case "symbol":
				row[i] = "AAPL"
			case "side":
				row[i] = "buy"
			case "filled_qty":
				row[i] = 4.0
			}
		}
		mock.ExpectQuery(`FROM trading\.orders`).WithArgs(pgxmock.AnyArg()).WillReturnRows(pgxmock.NewRows(testdata.OrderRowColumns).AddRow(row...))
		delete(h.svc.orders, "ord-1")
		stored := h.svc.repo
		h.svc.repo = repository.NewTradingRepoWithDB(mock)
		if err := h.svc.LoadInflightOrders(context.Background()); err != nil {
			t.Fatal(err)
		}
		h.svc.repo = stored
		if o := h.svc.orders["ord-1"]; o == nil || o.FilledQty != 4 || o.Symbol != "AAPL" {
			t.Fatalf("order loaded at boot = %v, want 4 AAPL filled", o)
		}
		h.tick(3)
		h.wantSent(t)
		h.wantHalt(t, "ord-1", "cannot prove that no stop works")
	})
}
