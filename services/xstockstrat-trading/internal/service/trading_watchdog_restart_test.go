package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"

	"github.com/google/uuid"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
)

const (
	bracketSourceHalt  = int32(tradingv1.HaltSource_HALT_SOURCE_BRACKET_PROTECTION)
	mismatchSourceHalt = int32(tradingv1.HaltSource_HALT_SOURCE_RECONCILIATION)
)

// restartedWatchdog is the trading service after a restart: its accounts come from the stored rows,
// each with a real Alpaca client over a wire that answers nothing, and the orders are stored but not in memory.
type restartedWatchdog struct {
	svc      *TradingService
	wire     *syncWire
	table    *orderTable
	intents  uuidIntentRepo
	brackets *fakeBracketRepo
	notify   *fakeNotifyClient
	accounts haltStoringRepo
}

// uuidIntentRepo refuses what the UUID column order_intents.intent_id refuses.
type uuidIntentRepo struct{ *memIntentRepo }

func (r uuidIntentRepo) InsertIntent(ctx context.Context, rec *repository.OrderIntentRecord) (bool, error) {
	if _, err := uuid.Parse(rec.IntentID); err != nil {
		return false, err
	}
	return r.memIntentRepo.InsertIntent(ctx, rec)
}

func storedAlpaca(t *testing.T, id, name string, paper bool) *repository.BrokerAccountRecord {
	t.Helper()
	enc, err := repository.EncryptCredentials(testEncKeyHex, []byte(alpacaCredsJSON))
	if err != nil {
		t.Fatalf("EncryptCredentials: %v", err)
	}
	return &repository.BrokerAccountRecord{
		ID: id, DisplayName: name, UserID: "u-1", BrokerType: int32(alpacaBT), IsPaper: paper, IsActive: true, CredentialsEnc: enc,
	}
}

// restart boots a service over the harness's stored accounts, brackets and alerts.
func (h *restartedWatchdog) restart(t *testing.T, liveTrading bool) {
	t.Helper()
	h.svc = newTestReconciliationService(map[string]brokerPoolEntry{}, flattenPortfolio{}, &recordingLedgerClient{}, h.notify, h.accounts)
	h.svc.cfg, h.svc.encKey = &config.Config{ApplicationEnv: "staging", LiveTradingEnabled: liveTrading}, testEncKeyHex
	h.svc.bracketRepo, h.svc.flattenInFlight = h.brackets, map[string]bool{}
	// With these a flatten sent by mistake reaches the wire and is counted, instead of stopping early.
	h.svc.repo, h.svc.orderIntentRepo = repository.NewTradingRepoWithDB(h.table), h.intents
	if err := h.svc.LoadBrokerPool(context.Background()); err != nil {
		t.Fatalf("LoadBrokerPool: %v", err)
	}
}

// afterRestart is a restarted service with a paper and a live Alpaca account, live trading on.
func afterRestart(t *testing.T, change ...func(*restartedWatchdog)) *restartedWatchdog {
	t.Helper()
	h := &restartedWatchdog{wire: &syncWire{}, table: &orderTable{}, intents: uuidIntentRepo{&memIntentRepo{recs: map[string]*repository.OrderIntentRecord{}}}, brackets: &fakeBracketRepo{}, notify: &fakeNotifyClient{}}
	h.accounts = haltStoringRepo{&modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{
		"paper-1": storedAlpaca(t, "paper-1", "Alpaca paper", true),
		"live-1":  storedAlpaca(t, "live-1", "Alpaca live", false),
	}}}
	for _, fn := range change {
		fn(h)
	}
	swapDefaultTransport(t, h.wire)
	h.restart(t, true)
	return h
}

// expire stores an expired bracket and its entry order, filled at the broker and not in memory.
func (h *restartedWatchdog) expire(t *testing.T, accountID, orderID string) {
	t.Helper()
	if err := h.brackets.CreateBracket(context.Background(), &repository.OrderBracketRecord{
		AccountID: accountID, OrderID: orderID, BrokerType: int32(alpacaBT), Status: bracketStatusCanceling,
		StopLegOrderID: "stop-" + orderID, TakeProfitLegOrderID: "tp-" + orderID, ProtectionDeadline: time.Now().Add(-time.Minute),
	}); err != nil {
		t.Fatalf("CreateBracket: %v", err)
	}
	h.table.put(orderID, map[string]any{
		"broker_order_id": "b-" + strings.TrimPrefix(orderID, "ord-"), "status": "filled", "filled_qty": 10.0,
		"account_id": accountID, "broker_type": int32(alpacaBT), "user_id": "u-1",
	})
}

// tick runs the watchdog n times, each run finished before the next starts.
func (h *restartedWatchdog) tick(n int) {
	for range n {
		h.svc.checkBracketProtection(context.Background())
		time.Sleep(time.Minute) // past every retry delay
		synctest.Wait()
	}
}

func (h *restartedWatchdog) alerts(category string) []*notifyv1.EmitAlertRequest {
	h.notify.mu.Lock()
	defer h.notify.mu.Unlock()
	var out []*notifyv1.EmitAlertRequest
	for _, a := range h.notify.calls {
		if a.Severity == notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL && (category == "" || a.Category == category) {
			out = append(out, a)
		}
	}
	return out
}

func (h *restartedWatchdog) bracket(t *testing.T, orderID string) *repository.OrderBracketRecord {
	t.Helper()
	rec, err := h.brackets.GetBracketByOrderID(context.Background(), orderID)
	if err != nil || rec == nil {
		t.Fatalf("bracket of %s: %v, %v", orderID, rec, err)
	}
	return rec
}

func (h *restartedWatchdog) stored(id string) repository.BrokerAccountRecord {
	h.accounts.mu.Lock()
	defer h.accounts.mu.Unlock()
	return *h.accounts.recs[id]
}

func (h *restartedWatchdog) wantNoOrderSent(t *testing.T) {
	t.Helper()
	for _, call := range h.wire.calls() {
		if !strings.HasPrefix(call, "GET ") {
			t.Fatalf("broker requests = %v, want reads only", h.wire.calls())
		}
	}
}

func wantAlertNaming(t *testing.T, a *notifyv1.EmitAlertRequest, title string, fragments ...string) {
	t.Helper()
	if a.Title != title || a.TargetUserId != "u-1" {
		t.Fatalf("alert %q to %q, want %q to u-1", a.Title, a.TargetUserId, title)
	}
	for _, f := range fragments {
		if !strings.Contains(a.Body, f) {
			t.Fatalf("alert body %q does not contain %q", a.Body, f)
		}
	}
}

// @AC-128
func TestBracketWatchdog_AfterARestartHaltsAndSendsNoOrder_F390_AC128(t *testing.T) {
	for _, tc := range []struct{ id, label, other string }{
		{"paper-1", "Alpaca paper (paper)", "live-1"},
		{"live-1", "Alpaca live (live)", "paper-1"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := afterRestart(t)
				h.expire(t, tc.id, "ord-1")

				h.tick(1)

				h.wantNoOrderSent(t)
				if got := h.stored(tc.id); !h.svc.isAccountHalted(tc.id) || !got.Halted || got.HaltSource != bracketSourceHalt {
					t.Fatalf("halted = %v, stored halted = %v with source %d; want halted with source %d",
						h.svc.isAccountHalted(tc.id), got.Halted, got.HaltSource, bracketSourceHalt)
				}
				sent := h.alerts("")
				if len(sent) != 1 {
					t.Fatalf("CRITICAL alerts = %d, want exactly 1", len(sent))
				}
				wantAlertNaming(t, sent[0], "Account halted: "+tc.label,
					"ord-1", "No order was sent", "may be unprotected", "resume the account", "cancel it there")
				if h.svc.isAccountHalted(tc.other) || h.stored(tc.other).Halted {
					t.Fatalf("%s was halted too", tc.other)
				}
			})
		})
	}
}

// @AC-129
func TestBracketWatchdog_HaltsOnceAndAResumeLasts_F390_AC129(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := afterRestart(t)
		h.expire(t, "paper-1", "ord-1")
		h.tick(1)
		if !h.svc.isAccountHalted("paper-1") {
			t.Fatal("the expired bracket did not halt the account")
		}

		h.tick(5)
		if _, err := h.svc.ResumeAccountSvc(adminCtx(), "paper-1", "checked at the broker", "admin-1"); err != nil {
			t.Fatalf("ResumeAccountSvc: %v", err)
		}
		h.tick(5)

		if h.svc.isAccountHalted("paper-1") || h.stored("paper-1").Halted || len(h.alerts("")) != 1 {
			t.Fatalf("halted = %v, stored halted = %v, CRITICAL alerts = %d; want not halted and exactly 1",
				h.svc.isAccountHalted("paper-1"), h.stored("paper-1").Halted, len(h.alerts("")))
		}
		got := h.bracket(t, "ord-1")
		if got.Status != bracketStatusFailed || !strings.Contains(got.FailReason, "ord-1") ||
			got.StopLegOrderID != "stop-ord-1" || got.TakeProfitLegOrderID != "tp-ord-1" {
			t.Fatalf("bracket = status %d, reason %q, legs %q/%q; want FAILED naming ord-1 with legs stop-ord-1/tp-ord-1",
				got.Status, got.FailReason, got.StopLegOrderID, got.TakeProfitLegOrderID)
		}
		h.wantNoOrderSent(t)
	})
}

// haltedForAMismatch stores the halt a reconciliation mismatch left before the restart.
func haltedForAMismatch(h *restartedWatchdog) {
	rec := h.accounts.recs["paper-1"]
	rec.Halted, rec.HaltReason, rec.HaltSource = true, "unknown_broker_order: brk-9", mismatchSourceHalt
}

// @AC-130
func TestBracketWatchdog_AlreadyHaltedAccountStillReportsTheBracket_F390_AC130(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := afterRestart(t, haltedForAMismatch)
		h.expire(t, "paper-1", "ord-1")

		h.tick(5)

		sent := h.alerts("")
		if len(sent) != 1 || sent[0].Category != "bracket" {
			t.Fatalf("CRITICAL alerts = %v, want exactly 1 of category bracket", sent)
		}
		wantAlertNaming(t, sent[0], "Bracket protection expired: Alpaca paper (paper)", "ord-1", "No order was sent")
		got := h.stored("paper-1")
		if !got.Halted || got.HaltReason != "unknown_broker_order: brk-9" || got.HaltSource != mismatchSourceHalt ||
			h.svc.haltReason("paper-1") != "unknown_broker_order: brk-9" {
			t.Fatalf("halt = %v, %q, source %d (in memory %q); want the mismatch's reason and source unchanged",
				got.Halted, got.HaltReason, got.HaltSource, h.svc.haltReason("paper-1"))
		}
		if b := h.bracket(t, "ord-1"); b.Status != bracketStatusFailed {
			t.Fatalf("bracket status = %d, want FAILED", b.Status)
		}
		h.wantNoOrderSent(t)
	})
}

// @AC-131
func TestBracketWatchdog_TwoExpiredBracketsAreBothReported_F390_AC131(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := afterRestart(t)
		h.expire(t, "paper-1", "ord-1")
		h.expire(t, "paper-1", "ord-2")

		h.tick(5)

		if !h.svc.isAccountHalted("paper-1") || len(h.alerts("halt")) != 1 || len(h.alerts("bracket")) != 1 || len(h.alerts("")) != 2 {
			t.Fatalf("halted = %v, halt alerts = %d, bracket alerts = %d, CRITICAL alerts = %d; want halted with 1, 1 and 2",
				h.svc.isAccountHalted("paper-1"), len(h.alerts("halt")), len(h.alerts("bracket")), len(h.alerts("")))
		}
		for _, id := range []string{"ord-1", "ord-2"} {
			named := 0
			for _, a := range h.alerts("") {
				if strings.Contains(a.Body, id) {
					named++
				}
			}
			if named != 1 {
				t.Fatalf("%s is named by %d alerts, want exactly 1", id, named)
			}
		}
		h.wantNoOrderSent(t)
	})
}

// @AC-132
func TestBracketWatchdog_FailedBracketWriteIsRetriedWithoutAnAlertStorm_F390_AC132(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := afterRestart(t)
		h.expire(t, "paper-1", "ord-1")
		h.brackets.rejectStatusWrites = 5

		h.tick(1)
		if !h.svc.isAccountHalted("paper-1") {
			t.Fatal("not halted at tick 1")
		}
		h.tick(4)
		if len(h.alerts("halt")) != 1 || len(h.alerts("")) != 1 || h.bracket(t, "ord-1").Status == bracketStatusFailed {
			t.Fatalf("by tick 5: halt alerts = %d, CRITICAL alerts = %d, bracket status = %d; want 1, 1 and not yet FAILED",
				len(h.alerts("halt")), len(h.alerts("")), h.bracket(t, "ord-1").Status)
		}
		h.tick(5)

		if len(h.alerts("halt")) != 1 || len(h.alerts("bracket")) != 1 || len(h.alerts("")) != 2 {
			t.Fatalf("by tick 10: halt alerts = %d, bracket alerts = %d, CRITICAL alerts = %d; want 1, 1 and 2",
				len(h.alerts("halt")), len(h.alerts("bracket")), len(h.alerts("")))
		}
		if b := h.bracket(t, "ord-1"); b.Status != bracketStatusFailed {
			t.Fatalf("bracket status = %d, want FAILED", b.Status)
		}
		h.wantNoOrderSent(t)
	})
}

// @AC-133
func TestBracketWatchdog_TurningLiveBackOnHaltsTheAccount_F390_AC133(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := afterRestart(t)
		h.restart(t, false)
		h.expire(t, "live-1", "ord-1")

		h.tick(5)
		if h.svc.isAccountHalted("live-1") || len(h.alerts("")) != 0 || h.bracket(t, "ord-1").Status != bracketStatusCanceling {
			t.Fatalf("live trading off: halted = %v, CRITICAL alerts = %d, bracket status = %d; want none and the bracket untouched",
				h.svc.isAccountHalted("live-1"), len(h.alerts("")), h.bracket(t, "ord-1").Status)
		}

		h.restart(t, true)
		h.tick(1)

		h.wantNoOrderSent(t)
		sent := h.alerts("")
		if !h.svc.isAccountHalted("live-1") || len(sent) != 1 {
			t.Fatalf("live trading on: halted = %v, CRITICAL alerts = %d; want halted and exactly 1", h.svc.isAccountHalted("live-1"), len(sent))
		}
		wantAlertNaming(t, sent[0], "Account halted: Alpaca live (live)", "ord-1")
	})
}

// refusedNotify refuses every alert and counts the attempts.
type refusedNotify struct {
	notifyv1.NotifyServiceClient
	mu       sync.Mutex
	attempts int
}

func (n *refusedNotify) EmitAlert(context.Context, *notifyv1.EmitAlertRequest, ...grpc.CallOption) (*notifyv1.EmitAlertResponse, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.attempts++
	return nil, errors.New("notify unavailable")
}

// A bracket alert that cannot be sent is logged at ERROR with the account and the order, and not retried.
func TestBracketWatchdog_UnsentBracketAlertIsLoggedNotRetried_F390(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := captureLogs(t)
		h := afterRestart(t, haltedForAMismatch)
		refused := &refusedNotify{}
		h.svc.notify = refused
		h.expire(t, "paper-1", "ord-1")

		h.tick(5)

		if refused.attempts != 1 || h.bracket(t, "ord-1").Status != bracketStatusFailed {
			t.Fatalf("alert attempts = %d, bracket status = %d; want 1 attempt and FAILED", refused.attempts, h.bracket(t, "ord-1").Status)
		}
		logged := 0
		for _, rec := range logs() {
			if rec["level"] == "ERROR" && rec["account_id"] == "paper-1" && rec["order_id"] == "ord-1" {
				logged++
			}
		}
		if logged != 1 {
			t.Fatalf("ERROR records naming the account and the order = %d, want exactly 1", logged)
		}
	})
}
