package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/telemetry"
)

const (
	fbOwnerlessAcct = "6c9252af-393a-49a5-8af3-e36845249078"
	fbOwnedAcct     = "acct-owned-1"
	fbLegacyAcct    = "alpaca-default"
	fbNoBrokerMsg   = "fill poll: no broker for account"
)

// fallbackLookupRepo serves GetBrokerAccount for the pollFills fallback: a row per id, a forced error,
// or the repo's own wrapped pgx.ErrNoRows for a miss; it records every call and whether it had a deadline.
type fallbackLookupRepo struct {
	repository.AccountRepository
	mu         sync.Mutex
	rows       map[string]*repository.BrokerAccountRecord
	err        error
	calls      []string
	noDeadline int
}

func (r *fallbackLookupRepo) GetBrokerAccount(ctx context.Context, id string) (*repository.BrokerAccountRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, id)
	if _, ok := ctx.Deadline(); !ok {
		r.noDeadline++
	}
	if r.err != nil {
		return nil, r.err
	}
	if rec, ok := r.rows[id]; ok {
		return rec, nil
	}
	return nil, fmt.Errorf("GetBrokerAccount %s: %w", id, pgx.ErrNoRows)
}

func (r *fallbackLookupRepo) lookups() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func fallbackSvc(brokers map[string]brokerPoolEntry, repo *fallbackLookupRepo) *TradingService {
	svc := newLegPollSvc(brokers, &fakeBracketRepo{}, &legLedger{})
	svc.accountRepo = repo
	return svc
}

func unexpectedGetOrderBroker() *fakeBroker {
	return &fakeBroker{getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
		return nil, errors.New("unexpected GetOrder")
	}}
}

func (f *fakeBroker) getOrders() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.getOrderCalls...)
}

func ownerlessOrder(orderID, brokerOrderID string) *tradingv1.Order {
	return &tradingv1.Order{
		OrderId: orderID, AccountId: fbOwnerlessAcct, BrokerOrderId: brokerOrderID,
		Status: tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, Qty: 10, FilledQty: 4,
	}
}

func orderSnapshot(svc *TradingService, id string) *tradingv1.Order {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	return svc.orders[id]
}

func noBrokerWarns(recs []map[string]any, orderID string) []map[string]any {
	var out []map[string]any
	for _, r := range logsWithMsg(recs, fbNoBrokerMsg) {
		if r["order_id"] == orderID {
			out = append(out, r)
		}
	}
	return out
}

// TestPollFills_KnownUnpooledAccountSkipped_AC2 — red before the fix: the sole entry polled the foreign order.
func TestPollFills_KnownUnpooledAccountSkipped_AC2(t *testing.T) {
	cases := []struct {
		name     string
		soleType int32
		row      *repository.BrokerAccountRecord
	}{
		{"alpaca", alpacaType, &repository.BrokerAccountRecord{ID: fbOwnerlessAcct, UserID: "", IsActive: false, BrokerType: alpacaType}},
		{"ibkr", ibkrType, &repository.BrokerAccountRecord{ID: fbOwnerlessAcct, UserID: "", IsActive: false, BrokerType: alpacaType}},
		{"offline row", alpacaType, &repository.BrokerAccountRecord{ID: fbOwnerlessAcct, UserID: "", IsActive: true, BrokerType: int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			fb := unexpectedGetOrderBroker()
			repo := &fallbackLookupRepo{rows: map[string]*repository.BrokerAccountRecord{fbOwnerlessAcct: tc.row}}
			svc := fallbackSvc(map[string]brokerPoolEntry{fbOwnedAcct: {client: fb, brokerType: tc.soleType, userID: "user-42", isPaper: true}}, repo)
			svc.orders["ord-901"] = ownerlessOrder("ord-901", "brk-901")

			svc.pollFills(context.Background())

			if slices.Contains(fb.getOrders(), "brk-901") {
				t.Errorf("GetOrder called for brk-901 through %s's client", fbOwnedAcct)
			}
			warns := noBrokerWarns(logs(), "ord-901")
			if len(warns) != 1 || warns[0]["account_id"] != fbOwnerlessAcct {
				t.Errorf("%q records for ord-901 = %v, want exactly one with account_id %s", fbNoBrokerMsg, warns, fbOwnerlessAcct)
			} else if _, hasErr := warns[0]["error"]; hasErr {
				t.Errorf("skip WARN for a found row carries an error attribute: %v", warns[0])
			}
			if o := orderSnapshot(svc, "ord-901"); o.Status != tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED || o.FilledQty != 4 {
				t.Errorf("ord-901 = %v/%v, want PARTIALLY_FILLED/4", o.Status, o.FilledQty)
			}
			if got := repo.lookups(); !slices.Equal(got, []string{fbOwnerlessAcct}) {
				t.Errorf("lookups = %v, want [%s]", got, fbOwnerlessAcct)
			}
		})
	}
}

// TestPollFills_LegacyAccountAdoptsSoleEntry_AC3 is a guard (passes before the fix) except for its
// one-lookup assertion: a no-row legacy account still adopts the sole entry (FR-5).
func TestPollFills_LegacyAccountAdoptsSoleEntry_AC3(t *testing.T) {
	fb := &fakeBroker{getOrderFn: func(_ context.Context, id string) (*broker.BrokerOrder, error) {
		if id != "brk-902" {
			return nil, errors.New("unexpected GetOrder")
		}
		return &broker.BrokerOrder{Status: "new"}, nil
	}}
	repo := &fallbackLookupRepo{}
	svc := fallbackSvc(map[string]brokerPoolEntry{fbOwnedAcct: {client: fb, brokerType: alpacaType, userID: "user-42", isPaper: true}}, repo)
	svc.repo = repository.NewTradingRepoWithDB(&persistedStatusDB{})
	svc.ledger = &recordingLedgerClient{}
	svc.notify = &fakeNotifyClient{}
	svc.orders["ord-902"] = &tradingv1.Order{
		OrderId: "ord-902", AccountId: fbLegacyAcct, BrokerOrderId: "brk-902", Status: tradingv1.OrderStatus_ORDER_STATUS_NEW,
		TradingMode: commonv1.TradingMode_TRADING_MODE_PAPER,
	}

	svc.pollFills(context.Background())

	if got := fb.getOrders(); !slices.Equal(got, []string{"brk-902"}) {
		t.Errorf("GetOrder calls = %v, want [brk-902]", got)
	}
	if o := orderSnapshot(svc, "ord-902"); o.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
		t.Errorf("ord-902 status = %v, want NEW (same-status no-op)", o.Status)
	}
	if got := repo.lookups(); !slices.Equal(got, []string{fbLegacyAcct}) {
		t.Errorf("lookups = %v, want [%s]", got, fbLegacyAcct)
	}
}

// TestPollFills_LookupErrorFailsClosed — red before the fix: a lookup error must skip, never adopt.
func TestPollFills_LookupErrorFailsClosed(t *testing.T) {
	logs := captureLogs(t)
	fb := unexpectedGetOrderBroker()
	repo := &fallbackLookupRepo{err: errors.New("db down")}
	svc := fallbackSvc(map[string]brokerPoolEntry{fbOwnedAcct: {client: fb, brokerType: alpacaType, userID: "user-42", isPaper: true}}, repo)
	svc.cfgW = floatCfg(map[string]float64{"broker.timeout_ms": 250})
	svc.orders["ord-901"] = ownerlessOrder("ord-901", "brk-901")

	svc.pollFills(context.Background())

	if got := fb.getOrders(); len(got) != 0 {
		t.Errorf("GetOrder calls = %v, want none on a lookup error", got)
	}
	warns := noBrokerWarns(logs(), "ord-901")
	if len(warns) != 1 {
		t.Fatalf("%q records for ord-901 = %v, want exactly one", fbNoBrokerMsg, warns)
	}
	if e, _ := warns[0]["error"].(string); !strings.Contains(e, "db down") {
		t.Errorf("WARN error attribute = %q, want it to contain %q", e, "db down")
	}
	if repo.noDeadline != 0 {
		t.Errorf("lookups without a deadline = %d, want 0 (bounded by broker.timeout_ms)", repo.noDeadline)
	}
	ticks := logsWithMsg(logs(), telemetry.LoopTickOKMsg)
	if len(ticks) != 1 || ticks[0]["state"] != "skipped" {
		t.Errorf("tick records = %v, want one with state skipped (tick not failed)", ticks)
	}
}

// TestPollFills_DistinctUnpooledIdsLookedUpOnce — red before the fix (it made no lookup at all).
func TestPollFills_DistinctUnpooledIdsLookedUpOnce(t *testing.T) {
	logs := captureLogs(t)
	fb := unexpectedGetOrderBroker()
	repo := &fallbackLookupRepo{rows: map[string]*repository.BrokerAccountRecord{
		fbOwnerlessAcct: {ID: fbOwnerlessAcct, UserID: "", IsActive: false, BrokerType: alpacaType},
	}}
	svc := fallbackSvc(map[string]brokerPoolEntry{fbOwnedAcct: {client: fb, brokerType: alpacaType, userID: "user-42", isPaper: true}}, repo)
	svc.orders["ord-a"] = ownerlessOrder("ord-a", "brk-a")
	svc.orders["ord-b"] = ownerlessOrder("ord-b", "brk-b")

	svc.pollFills(context.Background())

	if got := repo.lookups(); len(got) != 1 {
		t.Errorf("lookups = %v, want exactly one", got)
	}
	if got := fb.getOrders(); len(got) != 0 {
		t.Errorf("GetOrder calls = %v, want none", got)
	}
	if a, b := noBrokerWarns(logs(), "ord-a"), noBrokerWarns(logs(), "ord-b"); len(a) != 1 || len(b) != 1 {
		t.Errorf("%q records: ord-a %d, ord-b %d; want one each", fbNoBrokerMsg, len(a), len(b))
	}
}

// TestPollFills_PooledFillHandlingUnchanged_AC5 is a guard (passes before the fix): pooled fills apply as before.
func TestPollFills_PooledFillHandlingUnchanged_AC5(t *testing.T) {
	cases := []struct {
		name         string
		brokerStatus string
		filled       float64
		want         tradingv1.OrderStatus
	}{
		{"PARTIALLY_FILLED", "partially_filled", 4, tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED},
		{"FILLED", "filled", 10, tradingv1.OrderStatus_ORDER_STATUS_FILLED},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fb := &fakeBroker{getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
				return &broker.BrokerOrder{Status: tc.brokerStatus, FilledQty: tc.filled, FilledAvgPrice: 101.25}, nil
			}}
			repo := &fallbackLookupRepo{}
			ledger := &recordingLedgerClient{}
			svc := fallbackSvc(map[string]brokerPoolEntry{fbOwnedAcct: {client: fb, brokerType: alpacaType, userID: "user-42", isPaper: true}}, repo)
			svc.repo = repository.NewTradingRepoWithDB(&persistedStatusDB{})
			svc.ledger = ledger
			svc.notify = &fakeNotifyClient{}
			svc.orders["ord-903"] = &tradingv1.Order{
				OrderId: "ord-903", AccountId: fbOwnedAcct, BrokerOrderId: "brk-903", Status: tradingv1.OrderStatus_ORDER_STATUS_NEW, Qty: 10,
			}

			svc.pollFills(context.Background())
			waitForLedgerEvents(t, ledger, 1)

			if got := fb.getOrders(); !slices.Equal(got, []string{"brk-903"}) {
				t.Errorf("GetOrder calls = %v, want [brk-903]", got)
			}
			if o := orderSnapshot(svc, "ord-903"); o.Status != tc.want || o.FilledQty != tc.filled || o.FilledAvgPrice != 101.25 {
				t.Errorf("ord-903 = %v/%v/%v, want %v/%v/101.25", o.Status, o.FilledQty, o.FilledAvgPrice, tc.want, tc.filled)
			}
			if got := repo.lookups(); len(got) != 0 {
				t.Errorf("lookups = %v, want none for a pooled order", got)
			}
		})
	}
}

// TestPollFills_NoLookupOnCommonPath is a guard (passes before the fix): only a 1-entry pool with an
// unpooled order may reach the lookup.
func TestPollFills_NoLookupOnCommonPath(t *testing.T) {
	t.Run("one-entry pool all pooled", func(t *testing.T) {
		fb := &fakeBroker{getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
			return &broker.BrokerOrder{Status: "new"}, nil
		}}
		repo := &fallbackLookupRepo{}
		// IBKR: alpacaCallContext reads no config for it, so the nil cfgW isolates the lookup path.
		svc := fallbackSvc(map[string]brokerPoolEntry{fbOwnedAcct: {client: fb, brokerType: ibkrType, userID: "user-42", isPaper: true}}, repo)
		svc.cfgW = nil
		svc.orders["ord-903"] = &tradingv1.Order{
			OrderId: "ord-903", AccountId: fbOwnedAcct, BrokerOrderId: "brk-903", Status: tradingv1.OrderStatus_ORDER_STATUS_NEW, Qty: 10,
		}

		svc.pollFills(context.Background())

		if got := repo.lookups(); len(got) != 0 {
			t.Errorf("lookups = %v, want none", got)
		}
	})
	t.Run("zero-entry pool", func(t *testing.T) {
		logs := captureLogs(t)
		repo := &fallbackLookupRepo{}
		svc := fallbackSvc(map[string]brokerPoolEntry{}, repo)
		svc.orders["ord-901"] = ownerlessOrder("ord-901", "brk-901")

		svc.pollFills(context.Background())

		if got := repo.lookups(); len(got) != 0 {
			t.Errorf("lookups = %v, want none", got)
		}
		if w := noBrokerWarns(logs(), "ord-901"); len(w) != 1 {
			t.Errorf("%q records for ord-901 = %v, want exactly one", fbNoBrokerMsg, w)
		}
	})
	t.Run("two-entry pool", func(t *testing.T) {
		logs := captureLogs(t)
		fb1, fb2 := unexpectedGetOrderBroker(), unexpectedGetOrderBroker()
		repo := &fallbackLookupRepo{}
		svc := fallbackSvc(map[string]brokerPoolEntry{
			fbOwnedAcct:    {client: fb1, brokerType: alpacaType, userID: "user-42", isPaper: true},
			"acct-owned-2": {client: fb2, brokerType: alpacaType, userID: "user-43", isPaper: true},
		}, repo)
		svc.orders["ord-901"] = ownerlessOrder("ord-901", "brk-901")

		svc.pollFills(context.Background())

		if got := repo.lookups(); len(got) != 0 {
			t.Errorf("lookups = %v, want none", got)
		}
		if got := append(fb1.getOrders(), fb2.getOrders()...); len(got) != 0 {
			t.Errorf("GetOrder calls = %v, want none", got)
		}
		if w := noBrokerWarns(logs(), "ord-901"); len(w) != 1 {
			t.Errorf("%q records for ord-901 = %v, want exactly one", fbNoBrokerMsg, w)
		}
	})
}
