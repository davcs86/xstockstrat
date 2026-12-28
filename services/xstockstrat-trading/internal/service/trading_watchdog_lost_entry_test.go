package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"

	"google.golang.org/protobuf/proto"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/testdata"
)

// orderTable is trading.orders as rows by order id: it keeps what the service writes and serves reads by id.
type orderTable struct {
	mu   sync.Mutex
	down bool // every statement fails
	rows map[string][]any
}

func orderColumn(name string) int { return slices.Index(testdata.OrderRowColumns, name) }

func (d *orderTable) put(orderID string, columns map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rows == nil {
		d.rows = map[string][]any{}
	}
	row := testdata.NewOrderRow(orderID, time.Now(), 2)
	for name, v := range columns {
		row[orderColumn(name)] = v
	}
	d.rows[orderID] = row
}

func (d *orderTable) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if d.failing() {
		return pgconn.CommandTag{}, errors.New("database down")
	}
	if strings.Contains(sql, "INSERT INTO trading.orders") {
		d.put(args[0].(string), map[string]any{
			"broker_order_id": args[2], "symbol": args[3], "side": args[4], "order_type": args[5], "status": args[6],
			"qty": args[7], "filled_qty": args[8], "account_id": args[19], "broker_type": args[20],
		})
	}
	return pgconn.CommandTag{}, nil
}

func (d *orderTable) failing() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.down
}

func (d *orderTable) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := pgxmock.NewRows(testdata.OrderRowColumns)
	if row, ok := d.rows[args[0].(string)]; ok && !d.down {
		out.AddRow(slices.Clone(row)...)
	}
	return firstRow{out.Kind()}
}

func (d *orderTable) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("the watchdog reads one order by id")
}

type firstRow struct{ rows pgx.Rows }

func (r firstRow) Scan(dest ...any) error {
	if !r.rows.Next() {
		return pgx.ErrNoRows
	}
	return r.rows.Scan(dest...)
}

// lostEntryHarness is a restarted service on "paper-1" over a small Alpaca: ord-1 bought 10 AAPL as "b-1", its
// bracket expired and its legs are canceled. submit answers an order request; nil accepts it.
type lostEntryHarness struct {
	*restartedWatchdog
	t         *testing.T
	mu        sync.Mutex
	orders    []*alpacaRow // newest first, as Alpaca lists them
	held      map[string]float64
	submit    func(clientID string) (status int, body string)
	attempts  int
	hideOrder bool // the list does not show the closing orders
}

type alpacaRow struct {
	ID            string       `json:"id"`
	ClientOrderID string       `json:"client_order_id"`
	Symbol        string       `json:"symbol"`
	Side          string       `json:"side"`
	Type          string       `json:"type"`
	Status        string       `json:"status"`
	Qty           string       `json:"qty"`
	FilledQty     string       `json:"filled_qty"`
	CreatedAt     string       `json:"created_at"`
	Legs          []*alpacaRow `json:"legs"`
}

func shares(n float64) string { return strconv.FormatFloat(n, 'g', -1, 64) }

func row(id, side, status string, filled float64, age time.Duration) *alpacaRow {
	return &alpacaRow{ID: id, Symbol: "AAPL", Side: side, Type: "market", Status: status, Qty: "10", FilledQty: shares(filled),
		CreatedAt: time.Now().Add(-age).Format(time.RFC3339Nano)}
}

// entryRow is a filled entry of qty with canceled legs.
func entryRow(n string, qty float64) *alpacaRow {
	e := row("b-"+n, "buy", "filled", qty, time.Hour)
	stop, tp := row("stop-ord-"+n, "sell", "canceled", 0, time.Hour), row("tp-ord-"+n, "sell", "canceled", 0, time.Hour)
	stop.Type, tp.Type = "stop", "limit"
	e.Legs = []*alpacaRow{stop, tp}
	return e
}

func newLostEntry(t *testing.T) *lostEntryHarness {
	t.Helper()
	h := &lostEntryHarness{t: t, restartedWatchdog: afterRestart(t), held: map[string]float64{"AAPL": 10}, orders: []*alpacaRow{entryRow("1", 10)}}
	h.expire(t, "paper-1", "ord-1")
	h.wire.on("/v2/orders", h.serveOrders)
	h.wire.on("/v2/positions", func(*http.Request) (int, string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		list := []map[string]string{}
		for symbol, qty := range h.held {
			list = append(list, map[string]string{"symbol": symbol, "qty": shares(qty)})
		}
		return http.StatusOK, h.json(list)
	})
	return h
}

func (h *lostEntryHarness) json(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		h.t.Errorf("marshal: %v", err)
	}
	return string(b)
}

func (h *lostEntryHarness) serveOrders(r *http.Request) (int, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r.Method == http.MethodGet {
		return http.StatusOK, h.json(slices.DeleteFunc(slices.Clone(h.orders), func(o *alpacaRow) bool { return h.hideOrder && o.ClientOrderID != "" }))
	}
	var req struct {
		Symbol, Side, Type, Qty string
		ClientOrderID           string `json:"client_order_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.t.Errorf("order body: %v", err)
	}
	h.attempts++
	if h.submit != nil {
		if status, body := h.submit(req.ClientOrderID); status != http.StatusOK || body != "" {
			return status, body
		}
	}
	for _, o := range h.orders {
		if o.ClientOrderID == req.ClientOrderID {
			return http.StatusUnprocessableEntity, `{"message":"client_order_id must be unique"}`
		}
	}
	return http.StatusOK, h.json(h.accept(req.Symbol, req.Side, req.Type, req.Qty, req.ClientOrderID))
}

func (h *lostEntryHarness) accept(symbol, side, typ, qty, clientID string) *alpacaRow {
	o := row(fmt.Sprintf("close-%d", len(h.orders)), side, "accepted", 0, 0)
	o.Symbol, o.Type, o.Qty, o.ClientOrderID = symbol, typ, qty, clientID
	h.orders = append([]*alpacaRow{o}, h.orders...)
	return o
}

// finish ends every working closing order at the broker and in the order table, as the fill poller does.
func (h *lostEntryHarness) finish(status string, part float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, o := range h.orders {
		if o.ClientOrderID == "" || o.Status != "accepted" {
			continue
		}
		n, _ := strconv.ParseFloat(o.Qty, 64)
		if o.Side == "sell" {
			h.held[o.Symbol] -= n * part
		} else {
			h.held[o.Symbol] += n * part
		}
		o.Status, o.FilledQty = status, shares(n*part)
		h.svc.mu.Lock()
		for id, local := range h.svc.orders {
			if local.BrokerOrderId == o.ID {
				next := proto.Clone(local).(*tradingv1.Order)
				next.Status = alpacaStatusToProto(status)
				h.svc.orders[id] = next
			}
		}
		h.svc.mu.Unlock()
	}
}

func (h *lostEntryHarness) entry() *alpacaRow { return h.orders[len(h.orders)-1] }

// legs sets the state and the filled shares of the stop and the take-profit.
func (h *lostEntryHarness) legs(stop string, stopFilled float64, tp string, tpFilled float64) {
	l := h.entry().Legs
	l[0].Status, l[0].FilledQty, l[1].Status, l[1].FilledQty = stop, shares(stopFilled), tp, shares(tpFilled)
}

// wantClosing checks every closing order the broker took, oldest first, as "side qty".
func (h *lostEntryHarness) wantClosing(t *testing.T, want ...string) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []string
	for _, o := range slices.Backward(h.orders) {
		if o.ClientOrderID != "" {
			got = append(got, o.Side+" "+o.Qty)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("closing orders = %q, want %q", got, want)
	}
}

// wantBracket checks ord-1's bracket, the halt and its alert.
func (h *lostEntryHarness) wantBracket(t *testing.T, status int32, halted bool, halts int) {
	t.Helper()
	if got := h.bracket(t, "ord-1"); got.Status != status || h.svc.isAccountHalted("paper-1") != halted || len(h.alerts("halt")) != halts || len(h.alerts("bracket")) != 0 {
		t.Fatalf("bracket status = %d (%q), halted = %v, halt alerts = %d; want %d, %v and %d",
			got.Status, got.FailReason, h.svc.isAccountHalted("paper-1"), len(h.alerts("halt")), status, halted, halts)
	}
}

func lostEntryTest(t *testing.T, name string, fn func(t *testing.T, h *lostEntryHarness)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) { fn(t, newLostEntry(t)) })
	})
}

// Feature 415 @AC-1, @AC-2: closed once, for what the entry bought and the broker still holds; done when it filled.
func TestBracketWatchdog_ClosesTheEntrysSharesAfterARestart_F415_AC1(t *testing.T) {
	for held, want := range map[float64]string{10: "sell 10", 25: "sell 10", 4: "sell 4"} {
		lostEntryTest(t, fmt.Sprintf("%g held", held), func(t *testing.T, h *lostEntryHarness) {
			h.held["AAPL"] = held
			h.tick(1)
			h.tick(1)
			reads := len(h.wire.calls())
			for range 5 {
				h.svc.checkBracketProtection(context.Background())
				time.Sleep(5 * time.Second)
			}
			synctest.Wait()
			if n := len(h.wire.calls()) - reads; n != 1 {
				t.Fatalf("broker requests in 5 ticks while the closing order works = %d, want 1", n)
			}
			h.wantClosing(t, want)
			h.wantBracket(t, bracketStatusCanceling, false, 0)
			h.finish("filled", 1)
			h.tick(3)
			h.wantClosing(t, want)
			h.wantBracket(t, bracketStatusCanceled, false, 0)
			if a := h.alerts("order"); len(a) != 1 || a[0].TargetUserId != "u-1" || !strings.Contains(a[0].Title, "Closing unprotected position") || !strings.Contains(a[0].Body, "ord-1") {
				t.Fatalf("closing alerts = %v, want one to the owner naming ord-1", a)
			}
		})
	}
	lostEntryTest(t, "short entry", func(t *testing.T, h *lostEntryHarness) {
		h.table.put("ord-1", map[string]any{"broker_order_id": "b-1", "side": "sell", "status": "filled", "account_id": "paper-1", "broker_type": int32(alpacaBT)})
		h.entry().Side, h.entry().Legs[0].Side, h.entry().Legs[1].Side = "sell", "buy", "buy"
		h.held["AAPL"] = -10
		h.tick(1)
		h.wantClosing(t, "buy 10")
	})
	lostEntryTest(t, "live account", func(t *testing.T, h *lostEntryHarness) {
		h.table.put("ord-1", map[string]any{"account_id": "gone"})
		h.expire(t, "live-1", "ord-9")
		h.table.put("ord-9", map[string]any{"broker_order_id": "b-1", "status": "filled", "account_id": "live-1", "broker_type": int32(alpacaBT), "trading_mode": "live"})
		h.tick(1)
		if !slices.Contains(h.wire.calls(), "POST https://api.alpaca.markets/v2/orders") {
			t.Fatalf("broker requests = %v, want an order at the live site", h.wire.calls())
		}
	})
}

// Feature 415 @AC-3: the shares are gone and an order explains it, so nothing is sent and nothing halts.
func TestBracketWatchdog_SoldPositionResolvesTheBracket_F415_AC3(t *testing.T) {
	for name, held := range map[string]float64{"flat": 0, "short": -3} {
		lostEntryTest(t, name, func(t *testing.T, h *lostEntryHarness) {
			h.held["AAPL"] = held
			h.orders = append([]*alpacaRow{row("sold", "sell", "filled", 10, time.Minute)}, h.orders...)
			h.tick(3)
			h.wantClosing(t)
			h.wantBracket(t, bracketStatusCanceled, false, 0)
		})
	}
}

// Feature 415 @AC-4: a working stop, or an exit that already filled, is tracked again.
func TestBracketWatchdog_ProtectedEntryIsTrackedAgain_F415_AC4(t *testing.T) {
	for name, set := range map[string]func(h *lostEntryHarness){
		"stop held":          func(h *lostEntryHarness) { h.legs("held", 0, "new", 0) },
		"stop working":       func(h *lostEntryHarness) { h.legs("new", 0, "canceled", 0) },
		"stop filled":        func(h *lostEntryHarness) { h.legs("filled", 10, "canceled", 0) },
		"take-profit filled": func(h *lostEntryHarness) { h.legs("canceled", 0, "filled", 10) },
	} {
		lostEntryTest(t, name, func(t *testing.T, h *lostEntryHarness) {
			set(h)
			h.tick(3)
			h.wantClosing(t)
			h.wantBracket(t, bracketStatusActive, false, 0)
			legs, err := h.brackets.ListTrackedLegs(context.Background())
			if err != nil || len(legs) != 2 {
				t.Fatalf("tracked legs = %v, err %v; want both", legs, err)
			}
		})
	}
}

// Feature 415 @AC-5: a state that proves nothing halts the account once and sends nothing.
func TestBracketWatchdog_UnprovenStateHalts_F415_AC5(t *testing.T) {
	with := func(o *alpacaRow) func(h *lostEntryHarness) {
		return func(h *lostEntryHarness) { h.orders = append([]*alpacaRow{o}, h.orders...) }
	}
	for name, set := range map[string]func(h *lostEntryHarness){
		"order not stored":         func(h *lostEntryHarness) { h.table.rows = nil },
		"orders unreadable":        func(h *lostEntryHarness) { h.wire.on("/v2/orders", fixedAnswer(http.StatusInternalServerError, "")) },
		"entry not listed":         func(h *lostEntryHarness) { h.orders = []*alpacaRow{row("b-0", "buy", "filled", 10, time.Hour)} },
		"entry still working":      func(h *lostEntryHarness) { h.entry().Status, h.entry().FilledQty = "partially_filled", "4" },
		"entry without a fill":     func(h *lostEntryHarness) { h.entry().Status, h.entry().FilledQty = "canceled", "0" },
		"stop changed at the site": func(h *lostEntryHarness) { h.legs("replaced", 0, "canceled", 0) },
		"take-profit works alone":  func(h *lostEntryHarness) { h.legs("canceled", 0, "new", 0) },
		"exit partly filled":       func(h *lostEntryHarness) { h.legs("canceled", 0, "canceled", 4) },
		"stop held, entry partial": func(h *lostEntryHarness) {
			h.legs("held", 0, "held", 0)
			h.entry().Status, h.entry().FilledQty = "canceled", "4"
		},
		"positions unreadable":  func(h *lostEntryHarness) { h.wire.on("/v2/positions", fixedAnswer(http.StatusInternalServerError, "")) },
		"position not listed":   func(h *lostEntryHarness) { delete(h.held, "AAPL") },
		"other name for symbol": func(h *lostEntryHarness) { h.held = map[string]float64{"AAPL.X": 10} },
		"another stop works":    with(row("own-stop", "sell", "new", 0, time.Minute)),
		"sold among others": func(h *lostEntryHarness) {
			h.held["AAPL"] = 100
			with(row("sold", "sell", "filled", 10, time.Minute))(h)
		},
	} {
		lostEntryTest(t, name, func(t *testing.T, h *lostEntryHarness) {
			set(h)
			h.tick(5)
			h.wantNoOrderSent(t)
			h.wantBracket(t, bracketStatusFailed, true, 1)
			wantAlertNaming(t, h.alerts("halt")[0], "Account halted: Alpaca paper (paper)", "ord-1", "No order was sent")
		})
	}
	lostEntryTest(t, "an older sale does not count", func(t *testing.T, h *lostEntryHarness) {
		with(row("old", "sell", "filled", 5, 2*time.Hour))(h)
		h.tick(1)
		h.wantClosing(t, "sell 10")
	})
}

// Feature 415 @AC-6: a failed read is repeated before the account halts.
func TestBracketWatchdog_ShortOutageDoesNotHalt_F415_AC6(t *testing.T) {
	lostEntryTest(t, "two failed reads", func(t *testing.T, h *lostEntryHarness) {
		reads := 0
		h.wire.on("/v2/orders", func(r *http.Request) (int, string) {
			if reads++; reads < 3 {
				return http.StatusInternalServerError, ""
			}
			return h.serveOrders(r)
		})
		h.tick(1)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceling, false, 0)
	})
}

// Feature 415 @AC-7: a second bracket waits while a closing order for the symbol works, then closes its own shares.
func TestBracketWatchdog_OneClosingOrderAtATime_F415_AC7(t *testing.T) {
	lostEntryTest(t, "two brackets", func(t *testing.T, h *lostEntryHarness) {
		h.expire(t, "paper-1", "ord-2")
		h.orders, h.held["AAPL"] = append([]*alpacaRow{entryRow("2", 5)}, h.orders...), 15
		h.tick(5)
		if n := h.attempts; n != 1 {
			t.Fatalf("closing orders while the first works = %d, want 1", n)
		}
		h.finish("filled", 1)
		h.tick(5)
		h.finish("filled", 1)
		h.tick(1)
		if h.attempts != 2 || h.held["AAPL"] != 0 {
			t.Fatalf("closing orders = %d, still held %g; want 2 and none", h.attempts, h.held["AAPL"])
		}
		h.wantBracket(t, bracketStatusCanceled, false, 0)
		if got := h.bracket(t, "ord-2").Status; got != bracketStatusCanceled {
			t.Fatalf("second bracket status = %d", got)
		}
	})
}

// Feature 415 @AC-7: after a second restart, the other bracket's working closing order is still known as ours.
func TestBracketWatchdog_KnowsTheOtherClosingOrderAfterARestart_F415_AC7(t *testing.T) {
	lostEntryTest(t, "two brackets", func(t *testing.T, h *lostEntryHarness) {
		h.expire(t, "paper-1", "ord-2")
		h.orders, h.held["AAPL"] = append([]*alpacaRow{entryRow("2", 5)}, h.orders...), 15
		h.accept("AAPL", "sell", "market", "5", broker.DeriveBrokerClientOrderID(expiredEntryCloseID(h.bracket(t, "ord-2").ID)))
		h.tick(3)
		h.wantClosing(t, "sell 5")
		h.wantBracket(t, h.bracket(t, "ord-2").Status, false, 0)
	})
}

// Feature 415 @AC-12: another bracket that works, or waits for its entry, keeps its shares and does not halt the account.
func TestBracketWatchdog_LeavesOtherBracketsAlone_F415_AC12(t *testing.T) {
	other := func(entryStatus string, filled float64, stop, tp string, exited float64) *alpacaRow {
		e := entryRow("2", filled)
		e.Status, e.Legs[0].Status, e.Legs[1].Status, e.Legs[1].FilledQty = entryStatus, stop, tp, shares(exited)
		return e
	}
	for name, tc := range map[string]struct {
		other *alpacaRow
		held  float64
		want  []string
	}{
		"works":                         {other("filled", 5, "held", "new", 0), 15, []string{"sell 10"}},
		"works, part of ours sold":      {other("filled", 5, "held", "new", 0), 12, []string{"sell 7"}},
		"take-profit partly filled":     {other("filled", 5, "held", "partially_filled", 2), 13, []string{"sell 10"}},
		"its entry waits":               {other("new", 0, "held", "held", 0), 10, []string{"sell 10"}},
		"only the other's shares":       {other("filled", 5, "held", "new", 0), 5, nil},
		"closed by its own take-profit": {other("filled", 5, "canceled", "filled", 5), 10, []string{"sell 10"}},
	} {
		lostEntryTest(t, name, func(t *testing.T, h *lostEntryHarness) {
			h.orders, h.held["AAPL"] = append([]*alpacaRow{tc.other}, h.orders...), tc.held
			h.tick(1)
			h.wantClosing(t, tc.want...)
			if halted := h.svc.isAccountHalted("paper-1"); halted != (tc.want == nil) {
				t.Fatalf("halted = %v", halted)
			}
		})
	}
}

// Feature 415 @AC-8: a second closing order never works, whatever was lost before the restart.
func TestBracketWatchdog_NeverClosesTwice_F415_AC8(t *testing.T) {
	again := func(t *testing.T, h *lostEntryHarness) {
		h.restart(t, true)
		h.tick(3)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceling, false, 0)
		h.finish("filled", 1)
		h.tick(1)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceled, false, 0)
	}
	lostEntryTest(t, "restart while it works", func(t *testing.T, h *lostEntryHarness) {
		h.held["AAPL"] = 25
		h.tick(1)
		again(t, h)
	})
	lostEntryTest(t, "the order was never stored", func(t *testing.T, h *lostEntryHarness) {
		h.held["AAPL"] = 25
		h.submit = func(string) (int, string) {
			h.table.mu.Lock()
			defer h.table.mu.Unlock()
			h.table.down = true
			return http.StatusOK, ""
		}
		h.tick(1)
		h.table.down = false
		again(t, h)
	})
	lostEntryTest(t, "the bracket write failed", func(t *testing.T, h *lostEntryHarness) {
		h.held["AAPL"] = 25
		h.tick(1)
		h.finish("filled", 1)
		h.brackets.rejectStatusWrites = 2
		h.tick(3)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusCanceled, false, 0)
	})
	lostEntryTest(t, "the answer was lost", func(t *testing.T, h *lostEntryHarness) {
		h.held["AAPL"] = 25
		h.submit = func(clientID string) (int, string) {
			h.accept("AAPL", "sell", "market", "10", clientID)
			return http.StatusBadGateway, ""
		}
		h.tick(1)
		if h.attempts != 1 {
			t.Fatalf("closing requests = %d, want 1", h.attempts)
		}
		again(t, h)
	})
	lostEntryTest(t, "the answer was lost and the list is late", func(t *testing.T, h *lostEntryHarness) {
		h.hideOrder = true
		h.submit = func(clientID string) (int, string) {
			h.accept("AAPL", "sell", "market", "10", clientID)
			return http.StatusBadGateway, ""
		}
		h.tick(3)
		if h.attempts != 1 {
			t.Fatalf("closing requests = %d, want 1", h.attempts)
		}
		h.wantBracket(t, bracketStatusFailed, true, 1)
	})
	for name, request := range map[string]func(h *lostEntryHarness, ctx context.Context) error{
		"cancel": func(h *lostEntryHarness, ctx context.Context) error {
			_, err := h.svc.CancelOrder(ctx, &tradingv1.CancelOrderRequest{OrderId: "ord-1"})
			return err
		},
		"edit": func(h *lostEntryHarness, ctx context.Context) error {
			_, err := h.svc.ReplaceOrder(ctx, &tradingv1.ReplaceOrderRequest{OrderId: "ord-1", Qty: 5})
			return err
		},
	} {
		for _, ticks := range []int{0, 1} {
			lostEntryTest(t, fmt.Sprintf("%s request after %d ticks", name, ticks), func(t *testing.T, h *lostEntryHarness) {
				h.held["AAPL"] = 25
				h.wire.on("/v2/orders/b-1", fixedAnswer(http.StatusUnprocessableEntity, `{"message":"order is already filled"}`))
				h.tick(ticks)
				if err := request(h, callerCtx(t, false)); err == nil {
					t.Fatal("the filled entry order was changed")
				}
				h.svc.mu.Lock()
				_, loaded := h.svc.orders["ord-1"]
				h.svc.mu.Unlock()
				if !loaded {
					t.Fatal("the request did not load the entry: this test proves nothing")
				}
				h.tick(3)
				h.wantClosing(t, "sell 10")
			})
		}
	}
}

// Feature 415 @AC-9: a refused closing order is checked and repeated, then the account halts once.
func TestBracketWatchdog_RefusedClosingOrderHalts_F415_AC9(t *testing.T) {
	lostEntryTest(t, "always refused", func(t *testing.T, h *lostEntryHarness) {
		h.submit = func(string) (int, string) {
			return http.StatusUnprocessableEntity, `{"message":"insufficient qty available"}`
		}
		h.tick(5)
		if h.attempts != 4 {
			t.Fatalf("closing requests = %d, want 4", h.attempts)
		}
		h.wantBracket(t, bracketStatusFailed, true, 1)
		wantAlertNaming(t, h.alerts("halt")[0], "Account halted: Alpaca paper (paper)", "ord-1", "refused or not confirmed", "insufficient qty")
	})
	lostEntryTest(t, "the shares were sold meanwhile", func(t *testing.T, h *lostEntryHarness) {
		h.submit = func(string) (int, string) {
			h.orders = append([]*alpacaRow{row("sold", "sell", "filled", 10, 0)}, h.orders...)
			h.held["AAPL"] = 0
			return http.StatusUnprocessableEntity, `{"message":"insufficient qty available"}`
		}
		h.tick(3)
		h.wantClosing(t)
		h.wantBracket(t, bracketStatusCanceled, false, 0)
	})
}

// Feature 415 @AC-10: a closing order that ends without closing the position halts the account.
func TestBracketWatchdog_UnfilledClosingOrderHalts_F415_AC10(t *testing.T) {
	for status, part := range map[string]float64{"expired": 0.4, "canceled": 0, "rejected": 0} {
		lostEntryTest(t, status, func(t *testing.T, h *lostEntryHarness) {
			h.tick(1)
			h.finish(status, part)
			h.tick(3)
			h.wantClosing(t, "sell 10")
			h.wantBracket(t, bracketStatusFailed, true, 1)
			wantAlertNaming(t, h.alerts("halt")[0], "Account halted: Alpaca paper (paper)", "ord-1", "did not close the position", status)
		})
	}
}

// Feature 415 @AC-10: the same when Alpaca's answer to the request already says rejected.
func TestBracketWatchdog_RejectedInTheAnswerHalts_F415_AC10(t *testing.T) {
	lostEntryTest(t, "rejected answer", func(t *testing.T, h *lostEntryHarness) {
		h.submit = func(clientID string) (int, string) {
			o := h.accept("AAPL", "sell", "market", "10", clientID)
			o.Status = "rejected"
			return http.StatusOK, h.json(o)
		}
		h.tick(3)
		h.wantClosing(t, "sell 10")
		h.wantBracket(t, bracketStatusFailed, true, 1)
		if a := h.alerts("order"); len(a) != 0 {
			t.Fatalf("alerts for an order that closes nothing = %v", a)
		}
	})
}

// Feature 415 @AC-11: IBKR's order list proves no absence, so the account halts without an order.
func TestBracketWatchdog_IBKRStillHalts_F415_AC11(t *testing.T) {
	lostEntryTest(t, "ibkr", func(t *testing.T, h *lostEntryHarness) {
		h.svc.brokersMu.Lock()
		entry := h.svc.brokers["paper-1"]
		entry.brokerType = int32(ibkrBT)
		h.svc.brokers["paper-1"] = entry
		h.svc.brokersMu.Unlock()
		h.tick(3)
		if calls := h.wire.calls(); len(calls) != 0 {
			t.Fatalf("broker requests = %v, want none", calls)
		}
		h.wantBracket(t, bracketStatusFailed, true, 1)
	})
}
