package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/testdata"
)

const (
	alpacaPositionsPath = "/v2/positions"
	alpacaAccountPath   = "/v2/account"
	firstSyncFailedLog  = "syncPositions: GetPositions failed"
	heldPositionsJSON   = `[{"symbol":"AAPL","qty":"25","avg_entry_price":"150.00"}]`
	heldBalanceJSON     = `{"cash":"4000.00","buying_power":"8000.00","equity":"7750.00","last_equity":"7700.00"}`
)

// syncWire is the Alpaca wire of the registration-sync tests: it records each request as
// "METHOD scheme://host/path" and answers by URL path. A path with no answer fails like an outage.
type syncWire struct {
	mu       sync.Mutex
	seen     []string
	answered map[string]int
	answers  map[string]func(*http.Request) (int, string)
	header   http.Header // added to every answer
}

func (w *syncWire) on(path string, answer func(*http.Request) (int, string)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.answers == nil {
		w.answers = map[string]func(*http.Request) (int, string){}
	}
	w.answers[path] = answer
}

func fixedAnswer(status int, body string) func(*http.Request) (int, string) {
	return func(*http.Request) (int, string) { return status, body }
}

func (w *syncWire) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	w.mu.Lock()
	w.seen = append(w.seen, r.Method+" "+r.URL.Scheme+"://"+r.URL.Host+r.URL.Path)
	answer := w.answers[r.URL.Path]
	w.mu.Unlock()
	if answer == nil {
		return nil, errors.New("broker unreachable in this test")
	}
	status, body := answer(r)
	w.mu.Lock()
	if w.answered == nil {
		w.answered = map[string]int{}
	}
	w.answered[r.URL.Path]++
	header := http.Header{"Content-Type": {"application/json"}}
	maps.Copy(header, w.header)
	w.mu.Unlock()
	return &http.Response{
		StatusCode: status, Header: header,
		Body: io.NopCloser(strings.NewReader(body)), Request: r,
	}, nil
}

func (w *syncWire) calls() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.seen...)
}

// requested counts the requests sent to path; answeredCount counts those that got their answer.
func (w *syncWire) requested(path string) int {
	return len(slices.DeleteFunc(w.calls(), func(c string) bool { return !strings.HasSuffix(c, path) }))
}

func (w *syncWire) answeredCount(path string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.answered[path]
}

// awaitFirstSync holds a test open until an Alpaca registration's detached sync has sent its positions
// read: a test that ends earlier races the sync against the http.DefaultTransport restore.
func awaitFirstSync(t *testing.T, bt commonv1.BrokerType, calls func() []string) {
	t.Helper()
	if bt != alpacaBT {
		return
	}
	waitUntil(t, "the registration sync's positions read", func() bool {
		return slices.ContainsFunc(calls(), func(c string) bool { return strings.HasSuffix(c, alpacaPositionsPath) })
	})
}

type syncPortfolio struct {
	portfoliov1.PortfolioServiceClient
	held []*portfoliov1.Position
}

func (p *syncPortfolio) ListPositions(context.Context, *portfoliov1.ListPositionsRequest, ...grpc.CallOption) (*portfoliov1.ListPositionsResponse, error) {
	return &portfoliov1.ListPositionsResponse{Positions: p.held}, nil
}

func registerSyncSvc(repo repository.AccountRepository) (*TradingService, *recordingLedgerClient, *syncPortfolio) {
	ledger, portfolio := &recordingLedgerClient{}, &syncPortfolio{}
	svc := newTestReconciliationService(map[string]brokerPoolEntry{}, portfolio, ledger, &fakeNotifyClient{}, repo)
	svc.cfg, svc.encKey = &config.Config{ApplicationEnv: "staging", LiveTradingEnabled: true}, testEncKeyHex
	return svc, ledger, portfolio
}

func registerAlpacaPaper(ctx context.Context, svc *TradingService) (*tradingv1.BrokerAccount, error) {
	return svc.RegisterBrokerAccount(ctx, &tradingv1.RegisterBrokerAccountRequest{
		DisplayName: "Alpaca paper", BrokerType: alpacaBT, CredentialsJson: alpacaCredsJSON, TradingMode: modePaper,
	}, "u-1")
}

func firstSyncFailures(logs []map[string]any, accountID string) int {
	n := 0
	for _, rec := range logs {
		if rec["msg"] == firstSyncFailedLog && (accountID == "" || rec["account_id"] == accountID) {
			n++
		}
	}
	return n
}

// @AC-154: positions held at registration are synced once, without the periodic sync, and reconcile clean.
func TestRegisterBrokerAccount_SyncsHeldPositionsOnce_F390_AC154(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wire := &syncWire{}
		wire.on(alpacaAccountPath, fixedAnswer(http.StatusOK, heldBalanceJSON))
		wire.on(alpacaPositionsPath, fixedAnswer(http.StatusOK, heldPositionsJSON))
		wire.on("/v2/orders", fixedAnswer(http.StatusOK, `[]`))
		swapDefaultTransport(t, wire)
		svc, ledger, portfolio := registerSyncSvc(haltStoringRepo{&modeAccountRepo{}})

		acct, err := registerAlpacaPaper(callerCtx(t, false), svc)
		if err != nil {
			t.Fatalf("RegisterBrokerAccount: %v", err)
		}
		synctest.Wait()

		positions, balances := eventsOfType(ledger, "account.positions.synced"), eventsOfType(ledger, "account.balance.synced")
		if len(positions) != 1 || len(balances) != 1 || wire.requested(alpacaPositionsPath) != 1 {
			t.Fatalf("positions events = %d, balance events = %d, positions reads = %d; want one of each",
				len(positions), len(balances), wire.requested(alpacaPositionsPath))
		}
		payload := positions[0].Payload.GetFields()
		held := payload["positions"].GetListValue().GetValues()
		if positions[0].StreamKey != "account:"+acct.Id || payload["user_id"].GetStringValue() != "u-1" || len(held) != 1 {
			t.Fatalf("positions event = %v on %q, want one position of u-1 on account:%s", payload, positions[0].StreamKey, acct.Id)
		}
		if p := held[0].GetStructValue().GetFields(); p["symbol"].GetStringValue() != "AAPL" || p["qty"].GetNumberValue() != 25 {
			t.Fatalf("synced position = %v, want 25 AAPL", p)
		}
		if cash := balances[0].Payload.GetFields()["cash"].GetNumberValue(); cash != 4000 {
			t.Fatalf("synced cash = %v, want 4000", cash)
		}

		portfolio.held = []*portfoliov1.Position{{Symbol: "AAPL", Qty: 25, AccountId: acct.Id}}
		for range 3 {
			svc.reconcileTick(context.Background(), 1, 10)
		}
		if svc.isAccountHalted(acct.Id) || len(eventsOfType(ledger, "reconciliation.mismatch_found")) != 0 {
			t.Fatalf("halted = %v (%q) after 3 runs, want the account active", svc.isAccountHalted(acct.Id), svc.haltReason(acct.Id))
		}
	})
}

// @AC-155: a failing first sync neither fails nor delays the registration, is logged, and the next
// periodic sync emits the positions.
func TestRegisterBrokerAccount_FailedFirstSyncDoesNotFailOrDelay_F390_AC155(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		wire := &syncWire{}
		wire.on(alpacaAccountPath, fixedAnswer(http.StatusOK, heldBalanceJSON))
		wire.on(alpacaPositionsPath, func(r *http.Request) (int, string) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return http.StatusInternalServerError, `{"message":"positions unavailable"}`
		})
		swapDefaultTransport(t, wire)
		logs := captureLogs(t)
		repo := &modeAccountRepo{}
		svc, ledger, _ := registerSyncSvc(repo)

		// A gRPC request context ends when the RPC returns; the first sync must outlive it.
		ctx, endRequest := context.WithCancel(callerCtx(t, false))
		acct, err := registerAlpacaPaper(ctx, svc)
		endRequest()
		if err != nil || len(repo.created) != 1 {
			t.Fatalf("RegisterBrokerAccount: err = %v, stored accounts = %d; want it stored without an error", err, len(repo.created))
		}
		synctest.Wait()
		if wire.requested(alpacaPositionsPath) != 1 || wire.answeredCount(alpacaPositionsPath) != 0 {
			t.Fatalf("positions reads = %d, answered = %d; want the first sync still waiting after the registration returned",
				wire.requested(alpacaPositionsPath), wire.answeredCount(alpacaPositionsPath))
		}

		close(release)
		synctest.Wait()
		if firstSyncFailures(logs(), acct.Id) != 1 || len(eventsOfType(ledger, "account.positions.synced")) != 0 {
			t.Fatalf("failure log lines = %d, positions events = %d; want the failure logged once and no event",
				firstSyncFailures(logs(), acct.Id), len(eventsOfType(ledger, "account.positions.synced")))
		}

		wire.on(alpacaPositionsPath, fixedAnswer(http.StatusOK, heldPositionsJSON))
		if synced, skipped, failed := svc.syncPositions(context.Background()); synced != 1 || skipped != 0 || failed != 0 {
			t.Fatalf("periodic sync = %d synced, %d skipped, %d failed; want 1, 0, 0", synced, skipped, failed)
		}
		if n := len(eventsOfType(ledger, "account.positions.synced")); n != 1 {
			t.Fatalf("positions events after the periodic sync = %d, want 1", n)
		}
	})
}

// ibkrVectorBlob is an IBKR credential blob whose secrets decode, so a refused handshake reads as an
// outage (status unknown), not as invalid credentials.
func ibkrVectorBlob(t *testing.T) string {
	t.Helper()
	v := testdata.MustIBKRVectors()
	blob, err := json.Marshal(map[string]string{
		"consumer_key": v.Inputs.ConsumerKey, "access_token": v.Inputs.AccessToken, "access_token_secret": v.Inputs.AccessTokenSecret,
		"ibkr_account_id": "DU1234567", "signature_key": testdata.IBKRSignatureKeyPEM,
		"encryption_key": testdata.IBKREncryptionKeyPEM, "dh_prime": testdata.IBKRDHParamPEM,
	})
	if err != nil {
		t.Fatalf("marshal the IBKR blob: %v", err)
	}
	return string(blob)
}

// No first sync for an IBKR registration, for credentials the broker refused, or after a credential update.
func TestRegistrationSync_NotStartedOutsideAHealthyAlpacaRegistration_F390(t *testing.T) {
	cases := []struct {
		name        string
		account     int // status of Alpaca's /v2/account; 0 refuses every request
		wantInvalid bool
		repo        *modeAccountRepo
		call        func(*testing.T, *TradingService) error
	}{
		{"ibkr registration", 0, false, &modeAccountRepo{}, func(t *testing.T, svc *TradingService) error {
			_, err := svc.RegisterBrokerAccount(callerCtx(t, false), &tradingv1.RegisterBrokerAccountRequest{
				DisplayName: "IBKR paper", BrokerType: ibkrBT, CredentialsJson: ibkrVectorBlob(t), TradingMode: modePaper,
			}, "u-1")
			return err
		}},
		{"credentials known invalid", http.StatusUnauthorized, true, &modeAccountRepo{}, func(t *testing.T, svc *TradingService) error {
			_, err := registerAlpacaPaper(callerCtx(t, false), svc)
			return err
		}},
		{"credential update", http.StatusOK, false, storedAccount(alpacaBT, true), func(t *testing.T, svc *TradingService) error {
			_, err := svc.UpdateBrokerAccountCredentials(callerCtx(t, false), "acct-1", "user-1", alpacaCredsJSON)
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				wire := &syncWire{}
				if tc.account != 0 {
					wire.on(alpacaAccountPath, fixedAnswer(tc.account, heldBalanceJSON))
					wire.on(alpacaPositionsPath, fixedAnswer(http.StatusOK, heldPositionsJSON))
				}
				swapDefaultTransport(t, wire)
				logs := captureLogs(t)
				svc, ledger, _ := registerSyncSvc(tc.repo)

				if err := tc.call(t, svc); err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				synctest.Wait()

				if len(svc.brokers) != 1 {
					t.Fatalf("pool = %d entries, want the account's broker client in it", len(svc.brokers))
				}
				for id := range svc.brokers {
					if got := credentialsKnownInvalid(svc.credStatus[id]); got != tc.wantInvalid {
						t.Fatalf("credentials known invalid = %v, want %v", got, tc.wantInvalid)
					}
				}
				if n, events := firstSyncFailures(logs(), ""), len(eventsOfType(ledger, "account.positions.synced")); n != 0 || events != 0 || wire.requested(alpacaPositionsPath) != 0 {
					t.Fatalf("sync failures logged = %d, positions events = %d, positions reads = %d; want no sync at all",
						n, events, wire.requested(alpacaPositionsPath))
				}
			})
		})
	}
}

// stampingRepo sets created_at on insert, as the database repository does.
type stampingRepo struct {
	*modeAccountRepo
	at time.Time
}

func (r stampingRepo) CreateBrokerAccount(ctx context.Context, rec *repository.BrokerAccountRecord) error {
	rec.CreatedAt = r.at
	return r.modeAccountRepo.CreateBrokerAccount(ctx, rec)
}

// Every pool build site carries the account row's creation time; a credential update keeps it.
func TestBrokerPool_CarriesTheRegistrationTime_F390(t *testing.T) {
	registered := scenarioTime(t, "2026-12-24T15:00:00Z")
	enc, err := repository.EncryptCredentials(testEncKeyHex, []byte(alpacaCredsJSON))
	if err != nil {
		t.Fatalf("EncryptCredentials: %v", err)
	}
	stored := func(paper bool) *modeAccountRepo {
		return &modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{"acct-1": {
			ID: "acct-1", UserID: "user-1", BrokerType: int32(alpacaBT), IsPaper: paper, IsActive: true, CredentialsEnc: enc, CreatedAt: registered,
		}}}
	}
	boot := func(t *testing.T, svc *TradingService) string {
		if err := svc.LoadBrokerPool(context.Background()); err != nil {
			t.Fatalf("LoadBrokerPool: %v", err)
		}
		return "acct-1"
	}
	cases := []struct {
		name       string
		repo       repository.AccountRepository
		liveOff    bool
		wantClient bool
		build      func(*testing.T, *TradingService) string
	}{
		{"boot", stored(true), false, true, boot},
		{"boot, live account with live trading off", stored(false), true, false, boot},
		{"registration", stampingRepo{&modeAccountRepo{}, registered}, false, true, func(t *testing.T, svc *TradingService) string {
			acct, err := registerAlpacaPaper(callerCtx(t, false), svc)
			if err != nil {
				t.Fatalf("RegisterBrokerAccount: %v", err)
			}
			return acct.Id
		}},
		{"credential update", stored(true), false, true, func(t *testing.T, svc *TradingService) string {
			if _, err := svc.UpdateBrokerAccountCredentials(callerCtx(t, false), "acct-1", "user-1", alpacaCredsJSON); err != nil {
				t.Fatalf("UpdateBrokerAccountCredentials: %v", err)
			}
			return "acct-1"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				swapDefaultTransport(t, &syncWire{})
				svc, _, _ := registerSyncSvc(tc.repo)
				svc.cfg.LiveTradingEnabled = !tc.liveOff

				id := tc.build(t, svc)
				synctest.Wait()

				entry, pooled := svc.brokers[id]
				if !pooled || !entry.registeredAt.Equal(registered) || (entry.client != nil) != tc.wantClient {
					t.Fatalf("pooled = %v, registeredAt = %v, has a client = %v; want registeredAt %v and a client = %v",
						pooled, entry.registeredAt, entry.client != nil, registered, tc.wantClient)
				}
			})
		})
	}
}
