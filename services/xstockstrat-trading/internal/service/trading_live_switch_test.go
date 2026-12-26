package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
	"google.golang.org/grpc/codes"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/testdata"
)

const liveOffMsg = "live trading is not enabled"

// switchOff gives svc a config whose live-trading switch is off, as a deployment that never set it.
func switchOff(svc *TradingService) *TradingService {
	svc.cfg = &config.Config{ApplicationEnv: "staging"}
	return svc
}

// offEntry is a live account as LoadBrokerPool pools it with live trading off: no client.
func offEntry(bt commonv1.BrokerType) brokerPoolEntry {
	return brokerPoolEntry{brokerType: int32(bt), isPaper: false, displayName: "Alpaca live"}
}

// tallyBroker counts every broker call it answers; any other call panics on the nil embedded Broker.
type tallyBroker struct {
	broker.Broker
	mu    sync.Mutex
	calls map[string]int
}

func (b *tallyBroker) hit(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.calls == nil {
		b.calls = map[string]int{}
	}
	b.calls[name]++
}

func (b *tallyBroker) count(name string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.calls[name]
}

func (b *tallyBroker) GetOrder(_ context.Context, id string) (*broker.BrokerOrder, error) {
	b.hit("GetOrder")
	return &broker.BrokerOrder{BrokerOrderID: id, Status: "new"}, nil
}

func (b *tallyBroker) ListOrders(context.Context) ([]broker.BrokerOrder, error) {
	b.hit("ListOrders")
	return []broker.BrokerOrder{{BrokerOrderID: "brk-paper", Status: "new"}}, nil
}

func (b *tallyBroker) GetPositions(context.Context) ([]broker.BrokerPosition, error) {
	b.hit("GetPositions")
	return nil, nil
}

func (b *tallyBroker) GetAccount(context.Context) (*broker.BrokerBalance, error) {
	b.hit("GetAccount")
	return nil, errors.New("no balance in this test")
}

func (b *tallyBroker) ValidateCredentials(context.Context) error {
	b.hit("ValidateCredentials")
	return nil
}

func (b *tallyBroker) IsPaper() bool { return true }

func (r *modeAccountRepo) UpdateHaltStatus(context.Context, string, bool, string, *time.Time, int32) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.haltWrites++
	return nil
}

func (r *modeAccountRepo) lookups() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gets
}

func workingOrderOn(id, accountID string, mode commonv1.TradingMode) *tradingv1.Order {
	return &tradingv1.Order{
		OrderId: id, UserId: "u-1", AccountId: accountID, BrokerOrderId: "brk-" + id, Symbol: "AAPL",
		Status: tradingv1.OrderStatus_ORDER_STATUS_NEW, BrokerType: alpacaBT, TradingMode: mode,
		OrderType: tradingv1.OrderType_ORDER_TYPE_LIMIT, Qty: 10, LimitPrice: 100,
	}
}

// namingRecords counts log records in which any value names one of ids.
func namingRecords(recs []map[string]any, ids ...string) (n int, warns []string) {
	for _, r := range recs {
		text := fmt.Sprint(r)
		for _, id := range ids {
			if strings.Contains(text, id) {
				n++
				if r["level"] == "WARN" || r["level"] == "ERROR" {
					warns = append(warns, text)
				}
				break
			}
		}
	}
	return n, warns
}

// @AC-52 @AC-107 @AC-108 — with live trading off no loop touches a live account: its client is nil,
// so a missing skip panics here. The paper account beside it is polled, synced, reconciled and checked.
// Red when its guard is removed: any routable() skip (nil dereference in that loop), the watchdog
// skip (a WARN on every tick), the fill poller's order skip (account lookups and a WARN per order).
func TestLiveTradingOff_BackgroundWorkSkipsLiveAccounts_AC52_AC107_AC108(t *testing.T) {
	logs := captureLogs(t)
	paper := &tallyBroker{}
	live := []string{"live-alpaca", "live-ibkr", "live-offline"}
	brokers := map[string]brokerPoolEntry{
		"live-alpaca":  {brokerType: int32(alpacaBT), userID: "u-1", displayName: "Alpaca live"},
		"live-ibkr":    {brokerType: int32(ibkrBT), userID: "u-1", displayName: "IBKR live"},
		"live-offline": {brokerType: int32(offlineBT), userID: "u-1", displayName: "Schwab manual"},
		"paper":        {client: paper, brokerType: int32(alpacaBT), userID: "u-1", isPaper: true, displayName: "Alpaca paper"},
	}
	repo := &modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{}}
	for id, e := range brokers {
		repo.recs[id] = &repository.BrokerAccountRecord{ID: id, UserID: "u-1", BrokerType: e.brokerType, IsPaper: e.isPaper, IsActive: true}
	}
	brackets, notify := &fakeBracketRepo{}, &fakeNotifyClient{}
	svc := switchOff(newTestReconciliationService(brokers, &fakeReconciliationPortfolioClient{}, &recordingLedger{}, notify, repo))
	svc.reconcileOrderLookup = &fakeBrokerOrderLookup{known: map[string]bool{"brk-paper": true}}
	svc.bracketRepo, svc.flattenInFlight, svc.credSkipLoggedAt = brackets, map[string]bool{}, map[string]time.Time{}
	liveOrders := []string{"live-1", "live-2", "live-3"}
	for _, id := range liveOrders {
		svc.orders[id] = workingOrderOn(id, "live-alpaca", modeLive)
	}
	svc.orders["paper"] = workingOrderOn("paper", "paper", modePaper)
	expired := &repository.OrderBracketRecord{
		AccountID: "live-alpaca", OrderID: "live-1", BrokerType: int32(alpacaBT),
		Status: bracketStatusSubmitting, ProtectionDeadline: time.Now().Add(-time.Minute),
	}
	if err := brackets.CreateBracket(context.Background(), expired); err != nil {
		t.Fatal(err)
	}
	trackLeg(brackets, "live-alpaca", "leg-live", false)

	for tick := 0; tick < 5; tick++ {
		svc.pollFills(context.Background())
		svc.reconcileTick(context.Background(), 1, 10)
		svc.syncPositions(context.Background())
		svc.checkCredentialHealth(context.Background())
		svc.checkBracketProtection(context.Background())
	}
	time.Sleep(50 * time.Millisecond) // a wrongly spawned flatten goroutine would log by now
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	svc.repo = repository.NewTradingRepoWithDB(mock)
	mock.ExpectQuery(`(?s)FROM trading\.orders.*status IN \('new', 'partially_filled'\)`).WithArgs(pgxmock.AnyArg()).WillReturnRows(
		pgxmock.NewRows(testdata.OrderRowColumns).AddRow(testdata.NewOrderRow("order-stored", time.Now().Truncate(time.Second), 2)...))
	if err := svc.LoadInflightOrders(context.Background()); err != nil {
		t.Fatalf("LoadInflightOrders: %v", err)
	}

	for _, call := range []string{"GetOrder", "ListOrders", "GetPositions", "ValidateCredentials"} {
		if paper.count(call) == 0 {
			t.Errorf("the paper account's broker never saw %s: paper work must go on", call)
		}
	}
	if n := repo.lookups(); n != 0 {
		t.Errorf("account lookups = %d, want 0 (AC-107: none for a switched-off account's orders)", n)
	}
	n, warns := namingRecords(logs(), append(append([]string{}, live...), liveOrders...)...)
	if n > 1 || len(warns) != 0 {
		t.Errorf("%d log record(s) name a live account or its orders, %d of them WARN or ERROR: %v", n, len(warns), warns)
	}
	if alerts := len(alertsTitled(notify, "")); inFlightCount(svc) != 0 || svc.isAccountHalted("live-alpaca") || repo.haltWrites != 0 || alerts != 0 {
		t.Errorf("in-flight flattens = %d, halted = %v, halt writes = %d, alerts = %d, want none (AC-108)",
			inFlightCount(svc), svc.isAccountHalted("live-alpaca"), repo.haltWrites, alerts)
	}
	if got, _ := brackets.GetBracketByOrderID(context.Background(), "live-1"); got.Status != bracketStatusSubmitting {
		t.Errorf("bracket status = %d, want it untouched (%d)", got.Status, bracketStatusSubmitting)
	}
	for _, id := range liveOrders {
		if o := orderSnapshot(svc, id); o.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
			t.Errorf("%s status = %v, want it untouched", id, o.Status)
		}
	}
	if len(svc.orders) != 5 {
		t.Errorf("orders in memory = %d, want 5 (4 seeded + 1 loaded; no flatten order)", len(svc.orders))
	}

	// The gated calls on the same pool are refused before any client is used.
	for _, id := range live {
		req := placeReq()
		req.AccountId, req.TradingMode = id, modeLive
		_, err := svc.PlaceOrder(callerCtx(t, true), req)
		wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
	}
	_, err = svc.CancelOrder(callerCtx(t, false), &tradingv1.CancelOrderRequest{OrderId: "live-1"})
	wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
	_, err = svc.ReplaceOrder(callerCtx(t, true), &tradingv1.ReplaceOrderRequest{OrderId: "live-2", LimitPrice: 101})
	wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
}

// @AC-24 — a live registration is refused for every broker type, and nothing is stored.
func TestLiveTradingOff_RegisterRefused_AC24(t *testing.T) {
	creds := map[commonv1.BrokerType]string{alpacaBT: alpacaCredsJSON, ibkrBT: ibkrBlobWithID("U7654321"), offlineBT: ""}
	for bt, blob := range creds {
		t.Run(bt.String(), func(t *testing.T) {
			blockBrokerHTTP(t)
			repo := &modeAccountRepo{}
			svc := switchOff(registrationSvc("staging", repo))
			_, err := svc.RegisterBrokerAccount(callerCtx(t, true), &tradingv1.RegisterBrokerAccountRequest{
				DisplayName: "Alpaca live", BrokerType: bt, CredentialsJson: blob, TradingMode: modeLive,
			}, "u-1")
			wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
			if len(repo.created) != 0 || len(svc.brokers) != 0 {
				t.Errorf("rows = %d, pool = %d, want none", len(repo.created), len(svc.brokers))
			}
		})
	}
}

// @AC-25 @AC-45 — no order on a live account, broker or offline: no row, no intent, no broker call.
func TestLiveTradingOff_PlaceRefused_AC25_AC45(t *testing.T) {
	for _, bt := range []commonv1.BrokerType{alpacaBT, ibkrBT, offlineBT} {
		t.Run(bt.String(), func(t *testing.T) {
			svc, intents, db := orderSvc("staging", offEntry(bt))
			switchOff(svc)
			req := placeReq()
			req.TradingMode = modeLive
			_, err := svc.PlaceOrder(callerCtx(t, true), req)
			wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
			if intents.count() != 0 || db.execCount() != 0 || len(svc.orders) != 0 {
				t.Errorf("intents=%d writes=%d orders=%d, want all 0", intents.count(), db.execCount(), len(svc.orders))
			}
		})
	}
}

// @AC-26 — a paper account trades with live trading off.
func TestLiveTradingOff_PaperStillTrades_AC26(t *testing.T) {
	submits := 0
	svc, _, _ := orderSvc("staging", brokerPoolEntry{client: submitCounter(&submits), brokerType: int32(alpacaBT), isPaper: true})
	switchOff(svc)
	got, err := svc.PlaceOrder(callerCtx(t, false), placeReq())
	if err != nil || submits != 1 || got.TradingMode != modePaper {
		t.Fatalf("paper order = %+v, %v, submits = %d, want one submitted TRADING_MODE_PAPER order", got, err, submits)
	}
}

// @AC-43 — a cancel on a live account is refused before the intent row and before any CANCELED write.
func TestLiveTradingOff_CancelRefused_AC43(t *testing.T) {
	// Either fact alone gates the order: its stored LIVE mode, or a pooled live account.
	cases := []struct {
		name, accountID string
		mode            commonv1.TradingMode
	}{
		{"stored live on a pooled live account", "acct-1", modeLive},
		{"stored live, account no longer pooled", "acct-gone", modeLive},
		{"no stored mode on a pooled live account", "acct-1", modeNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, intents, db := orderSvc("staging", offEntry(alpacaBT))
			switchOff(svc)
			svc.orders["o-1"] = workingOrderOn("o-1", tc.accountID, tc.mode)
			_, err := svc.CancelOrder(callerCtx(t, false), &tradingv1.CancelOrderRequest{OrderId: "o-1"})
			wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
			if intents.count() != 0 || db.execCount() != 0 || orderSnapshot(svc, "o-1").Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
				t.Errorf("intents=%d writes=%d status=%v, want 0, 0 and still NEW", intents.count(), db.execCount(), orderSnapshot(svc, "o-1").Status)
			}
		})
	}
}

// @AC-44 @AC-49 — a live account and its orders stay readable, and the account can be deregistered.
func TestLiveTradingOff_ReadsAndDeregisterWork_AC44_AC49(t *testing.T) {
	repo := storedAccount(alpacaBT, false)
	svc := switchOff(registrationSvc("staging", repo))
	svc.brokers["acct-1"] = offEntry(alpacaBT)
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	svc.repo = repository.NewTradingRepoWithDB(mock) // no query expected: ListOrders falls back to memory
	svc.orders = map[string]*tradingv1.Order{}
	for _, id := range []string{"o-1", "o-2"} {
		o := workingOrderOn(id, "acct-1", modeLive)
		o.UserId = "user-1"
		svc.orders[id] = o
	}

	listed, err := svc.ListBrokerAccountsSvc(context.Background(), "user-1")
	if err != nil || len(listed) != 1 || listed[0].IsPaper {
		t.Fatalf("accounts = %v, %v, want the live account with is_paper false", listed, err)
	}
	orders, err := svc.ListOrders(headerCtx(t, "user-1", "0"), &tradingv1.ListOrdersRequest{})
	if err != nil || len(orders.Orders) != 2 {
		t.Fatalf("orders = %v, %v, want the account's 2 orders", orders.GetOrders(), err)
	}
	if env := svc.GetTradingEnvironment(context.Background()); env.LiveTradingEnabled {
		t.Error("GetTradingEnvironment reports live trading enabled, want false")
	}
	if err := svc.DeregisterBrokerAccountSvc(headerCtx(t, "user-1", "0"), "acct-1", "user-1"); err != nil {
		t.Fatalf("DeregisterBrokerAccountSvc: %v", err)
	}
	listed, err = svc.ListBrokerAccountsSvc(context.Background(), "user-1")
	if _, pooled := svc.brokers["acct-1"]; err != nil || len(listed) != 0 || pooled {
		t.Errorf("after deregistration: accounts = %v, %v, pooled = %v, want none", listed, err, pooled)
	}
}

// @AC-48 — a live account's credentials cannot be replaced: no write, no broker request.
func TestLiveTradingOff_CredentialUpdateRefused_AC48(t *testing.T) {
	blockBrokerHTTP(t)
	repo := storedAccount(alpacaBT, false)
	svc := switchOff(registrationSvc("staging", repo))
	_, err := svc.UpdateBrokerAccountCredentials(headerCtx(t, "user-1", "8"), "acct-1", "user-1", alpacaCredsJSON)
	wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
	if repo.credWrites != 0 || len(svc.brokers) != 0 {
		t.Errorf("credential writes = %d, pool = %d, want none", repo.credWrites, len(svc.brokers))
	}
}

// @AC-53 — replace on a live account and confirm on a live offline order are refused; neither order changes.
func TestLiveTradingOff_ReplaceAndConfirmRefused_AC53(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		svc, intents, db := orderSvc("staging", offEntry(alpacaBT))
		switchOff(svc)
		svc.orders["o-1"] = workingOrderOn("o-1", "acct-1", modeLive)
		_, err := svc.ReplaceOrder(callerCtx(t, true), &tradingv1.ReplaceOrderRequest{OrderId: "o-1", LimitPrice: 101})
		wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
		if o := orderSnapshot(svc, "o-1"); intents.count() != 0 || db.execCount() != 0 || o.LimitPrice != 100 {
			t.Errorf("intents=%d writes=%d limit=%v, want 0, 0 and 100", intents.count(), db.execCount(), o.LimitPrice)
		}
	})
	t.Run("confirm", func(t *testing.T) {
		h := newConfirmHarness(t)
		order := newOfflineOrder("ord-1", 100)
		order.TradingMode = modeLive
		h.seed(order)
		err := h.confirmErr(&tradingv1.ConfirmOrderRequest{OrderId: "ord-1", FilledQty: 100, FilledAvgPrice: 150})
		wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
		if h.mock.ExpectationsWereMet() == nil || len(h.ledger.requestsByType("account.positions.synced")) != 0 {
			t.Error("the refused confirm wrote the order or published positions")
		}
	})
}

// @AC-54 — snapshot on a live offline account and resume of a halted live account are refused; it stays halted.
func TestLiveTradingOff_SnapshotAndResumeRefused_AC54(t *testing.T) {
	t.Run("snapshot", func(t *testing.T) {
		baseline, ledger := &fakeBaselineStore{}, &recordingLedger{}
		svc := newSnapshotTestService(baseline, ledger)
		svc.accountRepo.(*offlineAccountRepo).getRec.IsPaper = false
		_, err := svc.SnapshotOfflinePositions(context.Background(), snapshotReq(
			"acc-1", "user-1", "snap-1", time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), posBaseline("AAPL", 100, 150)))
		wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
		if len(baseline.upsertCalls) != 0 || len(ledger.requestsByType("account.positions.baseline_set")) != 0 {
			t.Errorf("baseline writes = %d, want none and no baseline_set event", len(baseline.upsertCalls))
		}
	})
	t.Run("resume", func(t *testing.T) {
		repo := newMockResumeAccountRepo()
		repo.accounts["acct-1"] = haltedRecord("acct-1")
		repo.accounts["acct-1"].IsPaper = false
		ledger := &recordingLedgerClient{}
		svc := newTestResumeService(repo, ledger, &fakeNotifyClient{})
		svc.halted["acct-1"] = true
		_, err := svc.ResumeAccountSvc(adminCtx(), "acct-1", "false alarm", "admin-1")
		wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
		if repo.updateHaltCalls != 0 || !svc.halted["acct-1"] || len(ledger.eventTypes()) != 0 {
			t.Errorf("halt writes = %d, still halted = %v, events = %v, want 0, true and none", repo.updateHaltCalls, svc.halted["acct-1"], ledger.eventTypes())
		}
	})
}

// @AC-117 — the role is checked before the switch: a caller without the trading scope learns nothing
// about the deployment.
func TestLiveTradingOff_RoleCheckedFirst_AC117(t *testing.T) {
	denied := func(t *testing.T, err error) {
		t.Helper()
		wantStatus(t, err, codes.PermissionDenied, tradingScopeMsg)
		if strings.Contains(err.Error(), "deployment") {
			t.Errorf("the refusal mentions the deployment: %v", err)
		}
	}
	t.Run("register", func(t *testing.T) {
		svc := switchOff(registrationSvc("staging", &modeAccountRepo{}))
		_, err := svc.RegisterBrokerAccount(headerCtx(t, "u-1", "1"), &tradingv1.RegisterBrokerAccountRequest{
			DisplayName: "Alpaca live", BrokerType: offlineBT, TradingMode: modeLive,
		}, "u-1")
		denied(t, err)
	})
	t.Run("place", func(t *testing.T) {
		svc, _, _ := orderSvc("staging", offEntry(alpacaBT))
		switchOff(svc)
		req := placeReq()
		req.TradingMode = modeLive
		_, err := svc.PlaceOrder(headerCtx(t, "u-1", "1"), req)
		denied(t, err)
	})
	t.Run("replace", func(t *testing.T) {
		svc, _, _ := orderSvc("staging", offEntry(alpacaBT))
		switchOff(svc)
		svc.orders["o-1"] = workingOrderOn("o-1", "acct-1", modeLive)
		_, err := svc.ReplaceOrder(headerCtx(t, "u-1", "1"), &tradingv1.ReplaceOrderRequest{OrderId: "o-1", LimitPrice: 101})
		denied(t, err)
	})
	t.Run("credential update", func(t *testing.T) {
		svc := switchOff(registrationSvc("staging", storedAccount(alpacaBT, false)))
		_, err := svc.UpdateBrokerAccountCredentials(headerCtx(t, "user-1", "1"), "acct-1", "user-1", alpacaCredsJSON)
		denied(t, err)
	})
}

// @AC-138 — with live trading off a stored live account is pooled without its keys being decrypted:
// an undecryptable blob does not fail the boot, the account is listed, and an order on it is refused.
func TestLoadBrokerPool_LiveKeysNotDecryptedWhileOff_AC138(t *testing.T) {
	blockBrokerHTTP(t)
	logs := captureLogs(t)
	enc, err := repository.EncryptCredentials(testEncKeyHex, []byte(alpacaCredsJSON))
	if err != nil {
		t.Fatalf("EncryptCredentials: %v", err)
	}
	stored := map[string]*repository.BrokerAccountRecord{
		"alp-live": {
			ID: "alp-live", DisplayName: "Alpaca live", UserID: "u-1", BrokerType: int32(alpacaBT), IsActive: true,
			CredentialsEnc: []byte("not a ciphertext"), Halted: true, HaltReason: "prior failure", CredentialStatus: 2,
		},
		"ibkr-live":  {ID: "ibkr-live", DisplayName: "IBKR live", UserID: "u-1", BrokerType: int32(ibkrBT), IsActive: true, CredentialsEnc: []byte("x")},
		"alp-paper":  {ID: "alp-paper", DisplayName: "Alpaca paper", UserID: "u-1", BrokerType: int32(alpacaBT), IsPaper: true, IsActive: true, CredentialsEnc: enc},
		"bad-paper":  {ID: "bad-paper", DisplayName: "Broken paper", UserID: "u-1", BrokerType: int32(alpacaBT), IsPaper: true, IsActive: true, CredentialsEnc: []byte("x")},
		"off-live":   {ID: "off-live", DisplayName: "Schwab manual", UserID: "u-1", BrokerType: int32(offlineBT), IsActive: true},
		"owner-less": {ID: "owner-less", BrokerType: int32(alpacaBT), IsActive: true},
	}
	repo := &modeAccountRepo{recs: stored}
	svc := switchOff(registrationSvc("staging", repo))
	svc.halted, svc.haltReasons = map[string]bool{}, map[string]string{}
	if err := svc.LoadBrokerPool(context.Background()); err != nil {
		t.Fatalf("LoadBrokerPool: %v", err)
	}

	for _, id := range []string{"alp-live", "ibkr-live"} {
		e, pooled := svc.brokers[id]
		if !pooled || e.client != nil || e.routable() || e.isPaper || e.brokerType != stored[id].BrokerType || e.displayName != stored[id].DisplayName || e.userID != "u-1" {
			t.Errorf("%s: entry = %+v (pooled %v), want its real broker type, live, no client", id, e, pooled)
		}
		if n, _ := namingRecords(logs(), id); n != 1 {
			t.Errorf("%s: %d log records name it, want exactly 1", id, n)
		}
	}
	if !svc.isAccountHalted("alp-live") || svc.haltReasons["alp-live"] != "prior failure" || svc.credStatus["alp-live"] != 2 {
		t.Errorf("alp-live: halted = %v, reason = %q, credential status = %d, want the stored state hydrated",
			svc.isAccountHalted("alp-live"), svc.haltReasons["alp-live"], svc.credStatus["alp-live"])
	}
	if e := svc.brokers["alp-paper"]; !e.routable() || !e.isPaper {
		t.Errorf("alp-paper: entry = %+v, want a routable paper account", e)
	}
	if _, pooled := svc.brokers["bad-paper"]; pooled {
		t.Error("a paper account whose credentials cannot be decrypted was pooled")
	}
	if _, pooled := svc.brokers["owner-less"]; pooled {
		t.Error("an owner-less account was pooled")
	}

	listed, err := svc.ListBrokerAccountsSvc(context.Background(), "u-1")
	if err != nil || len(listed) != 5 {
		t.Fatalf("listed = %d accounts, %v, want all 5 owned ones", len(listed), err)
	}
	orders, intents, _ := orderSvc("staging", svc.brokers["ibkr-live"])
	switchOff(orders)
	req := placeReq()
	req.TradingMode = modeLive
	_, err = orders.PlaceOrder(callerCtx(t, true), req)
	wantStatus(t, err, codes.FailedPrecondition, liveOffMsg)
	if intents.count() != 0 {
		t.Errorf("intents = %d, want 0", intents.count())
	}
}

// The deployment reports its switch, and with it on a stored live account gets its broker client.
func TestLiveTradingOn_ReportedAndPooledWithAClient(t *testing.T) {
	refuseBrokerHTTP(t)
	enc, err := repository.EncryptCredentials(testEncKeyHex, []byte(alpacaCredsJSON))
	if err != nil {
		t.Fatalf("EncryptCredentials: %v", err)
	}
	repo := &modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{
		"alp-live": {ID: "alp-live", UserID: "u-1", BrokerType: int32(alpacaBT), IsActive: true, CredentialsEnc: enc},
	}}
	svc := registrationSvc("staging", repo)
	svc.halted, svc.haltReasons = map[string]bool{}, map[string]string{}
	if err := svc.LoadBrokerPool(context.Background()); err != nil {
		t.Fatalf("LoadBrokerPool: %v", err)
	}
	if e := svc.brokers["alp-live"]; !e.routable() || e.isPaper || e.client.IsPaper() {
		t.Errorf("entry = %+v, want a routable live account", e)
	}
	if env := svc.GetTradingEnvironment(context.Background()); !env.LiveTradingEnabled || env.ApplicationEnv != "staging" {
		t.Errorf("environment = %+v, want live_trading_enabled true in staging", env)
	}
}

// The flatten itself refuses an account without a client, whoever calls it: no order, no halt.
func TestFlattenAndHalt_LiveAccountWithoutAClient(t *testing.T) {
	logs := captureLogs(t)
	svc, intents, db := orderSvc("staging", offEntry(alpacaBT))
	switchOff(svc)
	svc.orders["o-1"] = workingOrderOn("o-1", "acct-1", modeLive)
	svc.flattenAndHalt(context.Background(), &repository.OrderBracketRecord{
		ID: "brk-1", AccountID: "acct-1", OrderID: "o-1", BrokerType: int32(alpacaBT),
	})
	if !hasMsg(logs(), "flattenAndHalt: account has no broker client to flatten") {
		t.Error("the flatten did not stop at the missing broker client")
	}
	if intents.count() != 0 || db.execCount() != 0 || len(svc.orders) != 1 || svc.isAccountHalted("acct-1") {
		t.Errorf("intents=%d writes=%d orders=%d halted=%v, want 0, 0, 1 and not halted",
			intents.count(), db.execCount(), len(svc.orders), svc.isAccountHalted("acct-1"))
	}
}
