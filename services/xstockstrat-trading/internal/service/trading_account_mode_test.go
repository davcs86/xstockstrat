package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/testdata"
)

// Feature 390: paper or live is a property of the broker account, never of the environment.

const (
	modeLive  = commonv1.TradingMode_TRADING_MODE_LIVE
	modePaper = commonv1.TradingMode_TRADING_MODE_PAPER
	modeNone  = commonv1.TradingMode_TRADING_MODE_UNSPECIFIED

	alpacaBT  = commonv1.BrokerType_BROKER_TYPE_ALPACA
	ibkrBT    = commonv1.BrokerType_BROKER_TYPE_IBKR
	offlineBT = commonv1.BrokerType_BROKER_TYPE_OFFLINE

	alpacaLiveHost  = "https://api.alpaca.markets"
	alpacaPaperHost = "https://paper-api.alpaca.markets"
	alpacaCredsJSON = `{"api_key":"k","api_secret":"s"}`
)

// liveBroker is fakeBroker reporting a live account, so the fake agrees with a live pool entry.
type liveBroker struct{ *fakeBroker }

func (liveBroker) IsPaper() bool { return false }

// modeAccountRepo stores records by id and counts every write.
type modeAccountRepo struct {
	repository.AccountRepository
	mu           sync.Mutex
	recs         map[string]*repository.BrokerAccountRecord
	created      []*repository.BrokerAccountRecord
	credWrites   int
	deregisterOn int // GetBrokerAccount call number from which the record reads inactive (0 = never)
	gets         int
}

func (r *modeAccountRepo) CreateBrokerAccount(_ context.Context, rec *repository.BrokerAccountRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.created = append(r.created, rec)
	if r.recs == nil {
		r.recs = map[string]*repository.BrokerAccountRecord{}
	}
	r.recs[rec.ID] = rec
	return nil
}

func (r *modeAccountRepo) GetBrokerAccount(_ context.Context, id string) (*repository.BrokerAccountRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.recs[id]
	if !ok {
		return nil, fmt.Errorf("account %s: no rows", id)
	}
	r.gets++
	out := *rec
	if r.deregisterOn > 0 && r.gets >= r.deregisterOn {
		out.IsActive = false
	}
	return &out, nil
}

func (r *modeAccountRepo) UpdateCredentials(_ context.Context, id string, enc []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.credWrites++
	r.recs[id].CredentialsEnc = enc
	return nil
}

func (r *modeAccountRepo) UpdateCredentialStatus(context.Context, string, int32, time.Time) error {
	return nil
}

// countingIntentRepo counts InsertIntent calls: a refused order must leave no intent row.
type countingIntentRepo struct {
	fakeOrderIntentRepo
	mu      sync.Mutex
	inserts int
}

func (r *countingIntentRepo) InsertIntent(ctx context.Context, rec *repository.OrderIntentRecord) (bool, error) {
	r.mu.Lock()
	r.inserts++
	r.mu.Unlock()
	return r.fakeOrderIntentRepo.InsertIntent(ctx, rec)
}

func (r *countingIntentRepo) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inserts
}

// brokerHTTP answers Alpaca calls and records "METHOD scheme://host/path" for each.
type brokerHTTP struct {
	mu   sync.Mutex
	seen []string
}

func (b *brokerHTTP) RoundTrip(r *http.Request) (*http.Response, error) {
	b.mu.Lock()
	b.seen = append(b.seen, r.Method+" "+r.URL.Scheme+"://"+r.URL.Host+r.URL.Path)
	b.mu.Unlock()
	body := `{}`
	if r.Method == http.MethodPost && r.URL.Path == "/v2/orders" {
		body = `{"id":"brk-mode-1","status":"new"}`
	}
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r,
	}, nil
}

func (b *brokerHTTP) calls() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.seen...)
}

func refuseBrokerHTTP(t *testing.T) {
	t.Helper()
	swapDefaultTransport(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("broker unreachable in this test")
	}))
}

func registrationSvc(env string, repo repository.AccountRepository) *TradingService {
	return &TradingService{
		cfg: &config.Config{ApplicationEnv: env}, cfgW: &config.Watcher{}, platformCfgW: &config.Watcher{},
		encKey: testEncKeyHex, accountRepo: repo,
		brokers: map[string]brokerPoolEntry{}, credStatus: map[string]int32{},
	}
}

func ibkrBlobWithID(accountID string) string {
	return fmt.Sprintf(`{"consumer_key":"ck","access_token":"at","access_token_secret":"ats","ibkr_account_id":%q,`+
		`"signature_key":%q,"encryption_key":%q,"dh_prime":%q}`,
		accountID, testdata.IBKRSignatureKeyPEM, testdata.IBKREncryptionKeyPEM, testdata.IBKRDHParamPEM)
}

func wantStatus(t *testing.T, err error, code codes.Code, contains string) {
	t.Helper()
	if grpcstatus.Code(err) != code {
		t.Fatalf("code = %v (%v), want %v", grpcstatus.Code(err), err, code)
	}
	if contains != "" && !strings.Contains(err.Error(), contains) {
		t.Fatalf("error %q does not contain %q", err.Error(), contains)
	}
}

// orderSvc is a PlaceOrder-ready service whose only account is acct-1 with the given entry.
func orderSvc(env string, entry brokerPoolEntry) (*TradingService, *countingIntentRepo, *ctxCapturingDB) {
	db, intents := &ctxCapturingDB{}, &countingIntentRepo{}
	svc := auditSvc(db, nil, &recordingLedgerClient{}, map[string]*tradingv1.Order{})
	svc.cfg = &config.Config{ApplicationEnv: env}
	svc.orderIntentRepo = intents
	entry.userID = "u-1"
	svc.brokers = map[string]brokerPoolEntry{"acct-1": entry}
	return svc, intents, db
}

func (d *ctxCapturingDB) execCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.calls)
}

// submitCounter is a broker fake that accepts every order and counts the submissions.
func submitCounter(calls *int) *fakeBroker {
	return &fakeBroker{submitOrderFn: func(context.Context, broker.OrderRequest) (*broker.BrokerOrder, error) {
		*calls++
		return &broker.BrokerOrder{BrokerOrderID: "brk-1", Status: "new"}, nil
	}}
}

// @AC-1 @AC-2 @AC-8 @AC-18 — the request's mode is stored for every broker type, whatever APPLICATION_ENV says.
func TestRegisterBrokerAccount_ModeComesFromTheRequest_AC1_AC2_AC8_AC18(t *testing.T) {
	cases := []struct {
		name      string
		env       string
		bt        commonv1.BrokerType
		creds     string
		mode      commonv1.TradingMode
		wantPaper bool
	}{
		{"AC-1 alpaca live in staging", "staging", alpacaBT, alpacaCredsJSON, modeLive, false},
		{"AC-2 alpaca paper in production", "production", alpacaBT, alpacaCredsJSON, modePaper, true},
		{"AC-18 offline live in staging", "staging", offlineBT, "", modeLive, false},
		{"offline paper in production", "production", offlineBT, "", modePaper, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refuseBrokerHTTP(t)
			repo := &modeAccountRepo{}
			svc := registrationSvc(tc.env, repo)
			acct, err := svc.RegisterBrokerAccount(context.Background(), &tradingv1.RegisterBrokerAccountRequest{
				DisplayName: tc.name, BrokerType: tc.bt, CredentialsJson: tc.creds, TradingMode: tc.mode,
				IsPaper: !tc.wantPaper, //nolint:staticcheck // SA1019: the deprecated field must be ignored.
			}, "user-1")
			if err != nil {
				t.Fatalf("RegisterBrokerAccount: %v", err)
			}
			if acct.IsPaper != tc.wantPaper || acct.BrokerType != tc.bt {
				t.Errorf("returned is_paper=%v broker_type=%v, want %v %v", acct.IsPaper, acct.BrokerType, tc.wantPaper, tc.bt)
			}
			if len(repo.created) != 1 || repo.created[0].IsPaper != tc.wantPaper {
				t.Fatalf("stored rows = %+v, want one with is_paper %v", repo.created, tc.wantPaper)
			}
			entry, ok := svc.brokers[acct.Id]
			if !ok || entry.isPaper != tc.wantPaper || entry.displayName != tc.name {
				t.Errorf("pool entry = %+v (present %v), want isPaper %v displayName %q", entry, ok, tc.wantPaper, tc.name)
			}
			if entry.client != nil && entry.client.IsPaper() != tc.wantPaper {
				t.Errorf("broker client IsPaper = %v, want %v", entry.client.IsPaper(), tc.wantPaper)
			}
		})
	}
}

// @AC-3 — a registration without PAPER or LIVE is refused before any validation, HTTP call or write.
func TestRegisterBrokerAccount_NoModeRejected_AC3(t *testing.T) {
	creds := map[commonv1.BrokerType]string{alpacaBT: alpacaCredsJSON, ibkrBT: ibkrBlobWithID("DU1234567"), offlineBT: ""}
	for bt, blob := range creds {
		for _, mode := range []commonv1.TradingMode{modeNone, commonv1.TradingMode(99)} {
			t.Run(fmt.Sprintf("%s/%d", bt, mode), func(t *testing.T) {
				blockBrokerHTTP(t)
				repo := &modeAccountRepo{}
				svc := registrationSvc("staging", repo)
				_, err := svc.RegisterBrokerAccount(context.Background(), &tradingv1.RegisterBrokerAccountRequest{
					DisplayName: "No mode", BrokerType: bt, CredentialsJson: blob, TradingMode: mode,
					IsPaper: true, //nolint:staticcheck // SA1019: the deprecated field must not stand in for the mode.
				}, "user-1")
				wantStatus(t, err, codes.InvalidArgument, "trading_mode is required")
				if len(repo.created) != 0 || len(svc.brokers) != 0 {
					t.Errorf("rows = %d, pool = %d, want none", len(repo.created), len(svc.brokers))
				}
			})
		}
	}
}

// @AC-19 @AC-20 @AC-38 @AC-39 — an IBKR account id must agree with the declared mode (DU prefix = paper).
func TestRegisterBrokerAccount_IBKRAccountIDMatchesMode_AC19_AC20_AC38_AC39(t *testing.T) {
	cases := []struct {
		name      string
		id        string
		mode      commonv1.TradingMode
		wantOK    bool
		wantPaper bool
	}{
		{"AC-19 DU id declared paper", "DU1234567", modePaper, true, true},
		{"AC-20 DU id declared live", "DU1234567", modeLive, false, false},
		{"AC-38 U id declared live", "U7654321", modeLive, true, false},
		{"AC-39 U id declared paper", "U7654321", modePaper, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refuseBrokerHTTP(t)
			repo := &modeAccountRepo{}
			svc := registrationSvc("staging", repo)
			acct, err := svc.RegisterBrokerAccount(context.Background(), &tradingv1.RegisterBrokerAccountRequest{
				DisplayName: "IBKR", BrokerType: ibkrBT, CredentialsJson: ibkrBlobWithID(tc.id), TradingMode: tc.mode,
			}, "user-1")
			if !tc.wantOK {
				wantStatus(t, err, codes.InvalidArgument, "DU")
				if strings.Contains(err.Error(), tc.id) {
					t.Errorf("error %q echoes the submitted account id", err.Error())
				}
				if len(repo.created) != 0 {
					t.Errorf("a contradicting registration stored %d row(s)", len(repo.created))
				}
				return
			}
			if err != nil {
				t.Fatalf("RegisterBrokerAccount: %v", err)
			}
			if acct.IsPaper != tc.wantPaper || len(repo.created) != 1 || repo.created[0].IsPaper != tc.wantPaper {
				t.Errorf("returned is_paper=%v stored=%+v, want %v", acct.IsPaper, repo.created, tc.wantPaper)
			}
		})
	}
}

func storedAccount(bt commonv1.BrokerType, paper bool) *modeAccountRepo {
	return &modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{"acct-1": {
		ID: "acct-1", DisplayName: "Stored", UserID: "user-1", BrokerType: int32(bt),
		IsPaper: paper, IsActive: true, CredentialsEnc: []byte("old"),
	}}}
}

// @AC-4 — replacing credentials never changes the account's mode.
func TestUpdateBrokerAccountCredentials_KeepsTheMode_AC4(t *testing.T) {
	refuseBrokerHTTP(t)
	repo := storedAccount(alpacaBT, false)
	svc := registrationSvc("staging", repo)
	acct, err := svc.UpdateBrokerAccountCredentials(context.Background(), "acct-1", "user-1", alpacaCredsJSON)
	if err != nil {
		t.Fatalf("UpdateBrokerAccountCredentials: %v", err)
	}
	entry := svc.brokers["acct-1"]
	if acct.IsPaper || entry.isPaper || entry.client == nil || entry.client.IsPaper() || repo.recs["acct-1"].IsPaper {
		t.Errorf("after the update: returned is_paper=%v entry=%+v stored=%v, want live everywhere",
			acct.IsPaper, entry, repo.recs["acct-1"].IsPaper)
	}
	if repo.credWrites != 1 {
		t.Errorf("credential writes = %d, want 1", repo.credWrites)
	}
}

// @AC-37 — a credential update cannot re-point an IBKR paper account at a live account id.
func TestUpdateBrokerAccountCredentials_IBKRModeGuard_AC37(t *testing.T) {
	blockBrokerHTTP(t)
	repo := storedAccount(ibkrBT, true)
	svc := registrationSvc("staging", repo)
	_, err := svc.UpdateBrokerAccountCredentials(context.Background(), "acct-1", "user-1", ibkrBlobWithID("U7654321"))
	wantStatus(t, err, codes.InvalidArgument, "DU")
	if repo.credWrites != 0 || string(repo.recs["acct-1"].CredentialsEnc) != "old" {
		t.Errorf("stored credentials changed: writes=%d", repo.credWrites)
	}
	if _, pooled := svc.brokers["acct-1"]; pooled {
		t.Error("a refused update put the account in the pool")
	}
}

// @AC-112 — a deregistered account's credentials cannot be replaced, and an update that races the
// deregistration does not leave the account in the pool.
func TestUpdateBrokerAccountCredentials_DeregisteredAccount_AC112(t *testing.T) {
	t.Run("already deregistered", func(t *testing.T) {
		blockBrokerHTTP(t)
		repo := storedAccount(alpacaBT, true)
		repo.recs["acct-1"].IsActive = false
		svc := registrationSvc("staging", repo)
		_, err := svc.UpdateBrokerAccountCredentials(context.Background(), "acct-1", "user-1", alpacaCredsJSON)
		wantStatus(t, err, codes.NotFound, "")
		if repo.credWrites != 0 || len(svc.brokers) != 0 {
			t.Errorf("writes=%d pool=%d, want 0 0", repo.credWrites, len(svc.brokers))
		}
	})
	t.Run("deregistered while the update runs", func(t *testing.T) {
		blockBrokerHTTP(t)
		repo := storedAccount(alpacaBT, true)
		repo.deregisterOn = 2
		svc := registrationSvc("staging", repo)
		_, err := svc.UpdateBrokerAccountCredentials(context.Background(), "acct-1", "user-1", alpacaCredsJSON)
		wantStatus(t, err, codes.NotFound, "")
		if _, pooled := svc.brokers["acct-1"]; pooled {
			t.Error("the deregistered account is back in the pool and could receive an order")
		}
	})
}

// @AC-6 — a stated mode that contradicts the account is refused before the intent row and the broker.
func TestPlaceOrder_ContradictingModeRejected_AC6(t *testing.T) {
	cases := []struct {
		name   string
		entry  func(fb *fakeBroker) brokerPoolEntry
		stated commonv1.TradingMode
	}{
		{"paper alpaca, LIVE stated", func(fb *fakeBroker) brokerPoolEntry {
			return brokerPoolEntry{client: fb, brokerType: int32(alpacaBT), isPaper: true}
		}, modeLive},
		{"live ibkr, PAPER stated", func(fb *fakeBroker) brokerPoolEntry {
			return brokerPoolEntry{client: liveBroker{fb}, brokerType: int32(ibkrBT), isPaper: false}
		}, modePaper},
		{"paper offline, LIVE stated", func(*fakeBroker) brokerPoolEntry {
			return brokerPoolEntry{brokerType: int32(offlineBT), isPaper: true}
		}, modeLive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			submits := 0
			svc, intents, db := orderSvc("staging", tc.entry(submitCounter(&submits)))
			req := placeReq()
			req.TradingMode = tc.stated
			_, err := svc.PlaceOrder(ctxAsUser("u-1"), req)
			wantStatus(t, err, codes.InvalidArgument, "contradicts the account's mode")
			if submits != 0 || intents.count() != 0 || db.execCount() != 0 || len(svc.orders) != 0 {
				t.Errorf("submits=%d intents=%d writes=%d orders=%d, want all 0", submits, intents.count(), db.execCount(), len(svc.orders))
			}
		})
	}
}

// @AC-121 — a live broker account's order must say LIVE; nothing is written or sent otherwise.
func TestPlaceOrder_LiveWithoutModeRefused_AC121(t *testing.T) {
	for _, bt := range []commonv1.BrokerType{alpacaBT, ibkrBT} {
		t.Run(bt.String(), func(t *testing.T) {
			submits := 0
			svc, intents, db := orderSvc("staging", brokerPoolEntry{client: liveBroker{submitCounter(&submits)}, brokerType: int32(bt), isPaper: false})
			_, err := svc.PlaceOrder(ctxAsUser("u-1"), placeReq())
			wantStatus(t, err, codes.InvalidArgument, "TRADING_MODE_LIVE is required")
			if submits != 0 || intents.count() != 0 || db.execCount() != 0 || len(svc.orders) != 0 {
				t.Errorf("submits=%d intents=%d writes=%d orders=%d, want all 0", submits, intents.count(), db.execCount(), len(svc.orders))
			}
		})
	}
}

// @AC-122 — a paper or offline order may omit the mode and is stored with the account's own.
func TestPlaceOrder_PaperAndOfflineMayOmitMode_AC122(t *testing.T) {
	cases := []struct {
		name  string
		bt    commonv1.BrokerType
		paper bool
		want  commonv1.TradingMode
	}{
		{"paper alpaca", alpacaBT, true, modePaper},
		{"paper ibkr", ibkrBT, true, modePaper},
		{"paper offline", offlineBT, true, modePaper},
		{"live offline", offlineBT, false, modeLive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			submits := 0
			entry := brokerPoolEntry{brokerType: int32(tc.bt), isPaper: tc.paper}
			if tc.bt != offlineBT {
				entry.client = submitCounter(&submits)
			}
			svc, _, _ := orderSvc("production", entry)
			got, err := svc.PlaceOrder(ctxAsUser("u-1"), placeReq())
			if err != nil {
				t.Fatalf("PlaceOrder: %v", err)
			}
			if got.TradingMode != tc.want || svc.orders[got.OrderId].TradingMode != tc.want {
				t.Errorf("stored trading_mode = %v, want %v", got.TradingMode, tc.want)
			}
			if wantSubmits := map[bool]int{true: 0, false: 1}[tc.bt == offlineBT]; submits != wantSubmits {
				t.Errorf("broker submissions = %d, want %d", submits, wantSubmits)
			}
		})
	}
}

// @AC-120 @AC-8 — a registered account's orders go to the host of its own mode and are stored with it.
func TestPlaceOrder_GoesToTheAccountsHost_AC120_AC8(t *testing.T) {
	cases := []struct {
		name string
		env  string
		mode commonv1.TradingMode
		host string
	}{
		{"AC-120 live account in staging", "staging", modeLive, alpacaLiveHost},
		{"AC-8 paper account in production", "production", modePaper, alpacaPaperHost},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire := &brokerHTTP{}
			swapDefaultTransport(t, wire)
			svc, _, _ := orderSvc(tc.env, brokerPoolEntry{})
			svc.brokers = map[string]brokerPoolEntry{}
			svc.encKey, svc.accountRepo, svc.credStatus = testEncKeyHex, &modeAccountRepo{}, map[string]int32{}
			acct, err := svc.RegisterBrokerAccount(context.Background(), &tradingv1.RegisterBrokerAccountRequest{
				DisplayName: tc.name, BrokerType: alpacaBT, CredentialsJson: alpacaCredsJSON, TradingMode: tc.mode,
			}, "u-1")
			if err != nil {
				t.Fatalf("RegisterBrokerAccount: %v", err)
			}
			req := placeReq()
			req.AccountId, req.TradingMode = acct.Id, tc.mode
			got, err := svc.PlaceOrder(ctxAsUser("u-1"), req)
			if err != nil {
				t.Fatalf("PlaceOrder: %v", err)
			}
			if got.TradingMode != tc.mode || svc.orders[got.OrderId].TradingMode != tc.mode {
				t.Errorf("stored trading_mode = %v, want %v", got.TradingMode, tc.mode)
			}
			var posted []string
			for _, c := range wire.calls() {
				if !strings.HasPrefix(c, "GET "+tc.host+"/") && !strings.HasPrefix(c, "POST "+tc.host+"/") {
					t.Errorf("request to another host: %s", c)
				}
				if strings.HasPrefix(c, "POST ") {
					posted = append(posted, c)
				}
			}
			if len(posted) != 1 || posted[0] != "POST "+tc.host+"/v2/orders" {
				t.Errorf("order submissions = %v, want one POST %s/v2/orders", posted, tc.host)
			}
		})
	}
}

// @AC-113 — with no account_id a sole live account is used only by an order that says LIVE.
func TestPlaceOrder_SoleLiveAccountIsNotImplicit_AC113(t *testing.T) {
	cases := []struct {
		name    string
		paper   bool
		stated  commonv1.TradingMode
		wantErr bool
		want    commonv1.TradingMode
	}{
		{"live account, no mode", false, modeNone, true, modeNone},
		{"live account, PAPER stated", false, modePaper, true, modeNone},
		{"live account, LIVE stated", false, modeLive, false, modeLive},
		{"paper account, no mode", true, modeNone, false, modePaper},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			submits := 0
			var client broker.Broker = submitCounter(&submits)
			if !tc.paper {
				client = liveBroker{submitCounter(&submits)}
			}
			svc, intents, _ := orderSvc("staging", brokerPoolEntry{client: client, brokerType: int32(alpacaBT), isPaper: tc.paper})
			req := placeReq()
			req.AccountId, req.TradingMode = "", tc.stated
			got, err := svc.PlaceOrder(ctxAsUser("u-1"), req)
			if tc.wantErr {
				wantStatus(t, err, codes.InvalidArgument, "account_id is required")
				if submits != 0 || intents.count() != 0 {
					t.Errorf("submits=%d intents=%d, want 0 0", submits, intents.count())
				}
				return
			}
			if err != nil {
				t.Fatalf("PlaceOrder: %v", err)
			}
			if got.TradingMode != tc.want || got.AccountId != "acct-1" || submits != 1 {
				t.Errorf("order mode=%v account=%q submits=%d, want %v acct-1 1", got.TradingMode, got.AccountId, submits, tc.want)
			}
		})
	}
}

// @AC-14 @AC-30 @AC-31 — the platform halt, the account halt and the approval gate apply to a live
// order in a staging deployment exactly as they do anywhere else.
func TestPlaceOrder_LiveOrderGatesInStaging_AC14_AC30_AC31(t *testing.T) {
	liveOrder := func(qty float64) *tradingv1.PlaceOrderRequest {
		req := placeReq()
		req.Qty, req.TradingMode = qty, modeLive
		return req
	}
	liveSvc := func(submits *int) *TradingService {
		svc, _, _ := orderSvc("staging", brokerPoolEntry{client: liveBroker{submitCounter(submits)}, brokerType: int32(alpacaBT), isPaper: false})
		return svc
	}
	t.Run("AC-14 platform HALTED", func(t *testing.T) {
		submits := 0
		svc := liveSvc(&submits)
		svc.platformCfgW = config.MustSnapshotWatcher("platform", map[string]*configv1.ConfigValue{
			"trading_state": {Value: &configv1.ConfigValue_StringVal{StringVal: "HALTED"}},
		})
		_, err := svc.PlaceOrder(ctxAsUser("u-1"), liveOrder(1))
		wantStatus(t, err, codes.FailedPrecondition, "")
		if submits != 0 {
			t.Errorf("broker submissions = %d, want 0", submits)
		}
	})
	t.Run("AC-30 halted account", func(t *testing.T) {
		submits := 0
		svc := liveSvc(&submits)
		svc.halted["acct-1"], svc.haltReasons["acct-1"] = true, "manual test"
		_, err := svc.PlaceOrder(ctxAsUser("u-1"), liveOrder(1))
		wantStatus(t, err, codes.FailedPrecondition, "account is halted")
		if submits != 0 {
			t.Errorf("broker submissions = %d, want 0", submits)
		}
	})
	t.Run("AC-31 above the approval threshold", func(t *testing.T) {
		submits := 0
		svc := liveSvc(&submits)
		svc.cfgW = config.MustSnapshotWatcher("trading", map[string]*configv1.ConfigValue{
			"risk.max_position_pct":      {Value: &configv1.ConfigValue_FloatVal{FloatVal: 0}},
			"approval.require_above_qty": {Value: &configv1.ConfigValue_FloatVal{FloatVal: 500}},
		})
		got, err := svc.PlaceOrder(ctxAsUser("u-1"), liveOrder(501))
		if err != nil {
			t.Fatalf("PlaceOrder: %v", err)
		}
		if got.Status != tradingv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL || got.TradingMode != modeLive || submits != 0 {
			t.Errorf("status=%v mode=%v submits=%d, want PENDING_APPROVAL TRADING_MODE_LIVE 0", got.Status, got.TradingMode, submits)
		}
	})
}

// modePortfolio records every GetPosition request and reports 10 AAPL held.
type modePortfolio struct {
	portfoliov1.PortfolioServiceClient
	mu   sync.Mutex
	reqs []*portfoliov1.GetPositionRequest
}

func (p *modePortfolio) GetPosition(_ context.Context, req *portfoliov1.GetPositionRequest, _ ...grpc.CallOption) (*portfoliov1.Position, error) {
	p.mu.Lock()
	p.reqs = append(p.reqs, req)
	p.mu.Unlock()
	return &portfoliov1.Position{Symbol: "AAPL", Qty: 10}, nil
}

// @AC-7 — a live and a paper account hold the same symbol: each flatten reads and trades its own
// account's mode. The entry orders carry no mode, so only the account can supply it.
func TestFlattenAndHalt_UsesTheAccountsOwnMode_AC7(t *testing.T) {
	filled := func(context.Context, broker.OrderRequest) (*broker.BrokerOrder, error) {
		return &broker.BrokerOrder{BrokerOrderID: "brk-flat", Status: "filled", FilledQty: 10, FilledAvgPrice: 100}, nil
	}
	portfolio, bracket := &modePortfolio{}, &fakeBracketRepo{}
	svc := &TradingService{
		cfg: &config.Config{ApplicationEnv: "staging"}, cfgW: &config.Watcher{}, platformCfgW: &config.Watcher{},
		repo: repository.NewTradingRepoWithDB(execOnlyDB{}), orderIntentRepo: &memIntentRepo{recs: map[string]*repository.OrderIntentRecord{}},
		bracketRepo: bracket, ledger: &fakeLedgerClient{}, notify: &fakeNotifyClient{}, accountRepo: &fakeAccountRepo{},
		portfolio: portfolio,
		brokers: map[string]brokerPoolEntry{
			"acct-live":  {client: liveBroker{&fakeBroker{submitOrderFn: filled}}, brokerType: int32(alpacaBT), userID: "user-1", isPaper: false},
			"acct-paper": {client: &fakeBroker{submitOrderFn: filled}, brokerType: int32(alpacaBT), userID: "user-1", isPaper: true},
		},
		orders: map[string]*tradingv1.Order{
			"ord-live":  {OrderId: "ord-live", UserId: "user-1", AccountId: "acct-live", Symbol: "AAPL"},
			"ord-paper": {OrderId: "ord-paper", UserId: "user-1", AccountId: "acct-paper", Symbol: "AAPL"},
		},
		halted: map[string]bool{}, haltReasons: map[string]string{}, haltedLastPolled: map[string]time.Time{},
	}
	want := map[string]commonv1.TradingMode{"acct-live": modeLive, "acct-paper": modePaper}
	for acct, entryOrder := range map[string]string{"acct-live": "ord-live", "acct-paper": "ord-paper"} {
		rec := &repository.OrderBracketRecord{AccountID: acct, OrderID: entryOrder, Status: bracketStatusSubmitting}
		if err := bracket.CreateBracket(context.Background(), rec); err != nil {
			t.Fatalf("CreateBracket: %v", err)
		}
		svc.flattenAndHalt(context.Background(), rec)
	}
	if len(portfolio.reqs) != 2 {
		t.Fatalf("position lookups = %d, want 2", len(portfolio.reqs))
	}
	for _, req := range portfolio.reqs {
		if req.TradingMode != want[req.GetAccountId()] {
			t.Errorf("position lookup for %s used %v, want %v", req.GetAccountId(), req.TradingMode, want[req.GetAccountId()])
		}
	}
	flattens := 0
	svc.mu.Lock()
	defer svc.mu.Unlock()
	for id, o := range svc.orders {
		if id == "ord-live" || id == "ord-paper" {
			continue
		}
		flattens++
		if o.TradingMode != want[o.AccountId] {
			t.Errorf("flatten order on %s stored %v, want %v", o.AccountId, o.TradingMode, want[o.AccountId])
		}
	}
	if flattens != 2 {
		t.Errorf("flatten orders = %d, want 2", flattens)
	}
}

// modeSyncBroker reports one position and a mode; the balance call fails (it is best-effort).
type modeSyncBroker struct {
	broker.Broker
	paper bool
	qty   float64
}

func (b modeSyncBroker) GetPositions(context.Context) ([]broker.BrokerPosition, error) {
	return []broker.BrokerPosition{{Symbol: "AAPL", Quantity: b.qty}}, nil
}

func (b modeSyncBroker) GetAccount(context.Context) (*broker.BrokerBalance, error) {
	return nil, errors.New("no balance in this test")
}

func (b modeSyncBroker) IsPaper() bool { return b.paper }

func tradingModeOf(t *testing.T, req *ledgerv1.AppendEventRequest) string {
	t.Helper()
	mode, _ := req.GetPayload().AsMap()["trading_mode"].(string)
	return mode
}

// @AC-41 @AC-7 — the position sync stamps each account's own mode in one staging deployment.
func TestSyncAccountPositions_StampsTheAccountsMode_AC41(t *testing.T) {
	ledger := &recordingLedger{}
	svc := &TradingService{cfg: &config.Config{ApplicationEnv: "staging"}, cfgW: &config.Watcher{}, platformCfgW: &config.Watcher{}, ledger: ledger}
	if !svc.syncAccountPositions(context.Background(), "acct-live", modeSyncBroker{paper: false, qty: 10}, "user-1") ||
		!svc.syncAccountPositions(context.Background(), "acct-paper", modeSyncBroker{paper: true, qty: 5}, "user-1") {
		t.Fatal("syncAccountPositions reported no positions emitted")
	}
	got := map[string]string{}
	for _, req := range ledger.requestsByType("account.positions.synced") {
		got[req.StreamKey] = tradingModeOf(t, req)
	}
	if got["account:acct-live"] != "TRADING_MODE_LIVE" || got["account:acct-paper"] != "TRADING_MODE_PAPER" {
		t.Errorf("synced modes = %v, want acct-live TRADING_MODE_LIVE, acct-paper TRADING_MODE_PAPER", got)
	}
}

func waitForEvent(t *testing.T, ledger *recordingLedger, eventType string) *ledgerv1.AppendEventRequest {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if reqs := ledger.requestsByType(eventType); len(reqs) > 0 {
			return reqs[len(reqs)-1]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no %s event emitted", eventType)
	return nil
}

// @AC-21 @AC-40 — a partial fill and a full fill on a live order are both recorded live.
func TestApplyBrokerOrderStatus_LiveFillsRecordedLive_AC21_AC40(t *testing.T) {
	ledger := &recordingLedger{}
	entry := brokerPoolEntry{client: liveBroker{&fakeBroker{}}, brokerType: int32(alpacaBT), userID: "u-1", isPaper: false}
	svc, _, _ := orderSvc("staging", entry)
	svc.ledger = ledger
	order := &tradingv1.Order{
		OrderId: "o-live", UserId: "u-1", AccountId: "acct-1", BrokerOrderId: "brk-1", Symbol: "AAPL", Qty: 10,
		Side: tradingv1.OrderSide_ORDER_SIDE_BUY, Status: tradingv1.OrderStatus_ORDER_STATUS_NEW,
		BrokerType: alpacaBT, TradingMode: modeLive,
	}
	svc.orders["o-live"] = order

	svc.applyBrokerOrderStatus(context.Background(), order, svc.brokers["acct-1"],
		&broker.BrokerOrder{BrokerOrderID: "brk-1", Status: "partially_filled", FilledQty: 4, FilledAvgPrice: 100})
	partial := waitForEvent(t, ledger, "order.partially_filled").GetPayload().AsMap()
	if partial["trading_mode"] != "TRADING_MODE_LIVE" || partial["filled_qty"] != 4.0 {
		t.Errorf("partial fill event = %v, want trading_mode TRADING_MODE_LIVE filled_qty 4", partial)
	}

	svc.applyBrokerOrderStatus(context.Background(), orderSnapshot(svc, "o-live"), svc.brokers["acct-1"],
		&broker.BrokerOrder{BrokerOrderID: "brk-1", Status: "filled", FilledQty: 10, FilledAvgPrice: 100})
	full := waitForEvent(t, ledger, "order.filled").GetPayload().AsMap()
	if full["trading_mode"] != "TRADING_MODE_LIVE" || full["qty"] != 10.0 {
		t.Errorf("fill event = %v, want trading_mode TRADING_MODE_LIVE qty 10", full)
	}
	if o := orderSnapshot(svc, "o-live"); o.Status != tradingv1.OrderStatus_ORDER_STATUS_FILLED || o.TradingMode != modeLive || o.FilledQty != 10 {
		t.Errorf("stored order status=%v mode=%v filled=%v, want FILLED TRADING_MODE_LIVE 10", o.Status, o.TradingMode, o.FilledQty)
	}
}

// @AC-34 — an offline account's position recompute stamps that account's mode: from the pool, from
// the stored record once the account has left the pool, and nothing is published when neither knows it.
func TestRecomputeOfflinePositions_StampsTheAccountsMode_AC34(t *testing.T) {
	for _, tc := range []struct {
		paper bool
		want  string
	}{{false, "TRADING_MODE_LIVE"}, {true, "TRADING_MODE_PAPER"}} {
		t.Run(tc.want, func(t *testing.T) {
			ledger := &recordingLedger{}
			svc := &TradingService{
				cfg: &config.Config{ApplicationEnv: "staging"}, cfgW: &config.Watcher{}, platformCfgW: &config.Watcher{},
				baselineStore: &fakeBaselineStore{confirmedOrders: []*tradingv1.Order{
					confirmedOrder("MSFT", tradingv1.OrderSide_ORDER_SIDE_BUY, 10, 400, time.Now()),
				}},
				ledger: ledger, confirmLocks: make(map[string]*sync.Mutex),
				brokers: map[string]brokerPoolEntry{"acc-1": {brokerType: int32(offlineBT), userID: "user-1", isPaper: tc.paper}},
			}
			if err := svc.recomputeAndEmitOfflinePositions(context.Background(), "acc-1", "user-1"); err != nil {
				t.Fatalf("recompute: %v", err)
			}
			reqs := ledger.requestsByType("account.positions.synced")
			if len(reqs) != 1 || tradingModeOf(t, reqs[0]) != tc.want {
				t.Fatalf("synced events = %d, trading_mode = %q, want one %s", len(reqs), tradingModeOf(t, reqs[0]), tc.want)
			}
			if err := svc.recomputeAndEmitOfflinePositions(context.Background(), "acc-unknown", "user-1"); err == nil {
				t.Error("recompute for an account nobody knows succeeded")
			}
			if n := len(ledger.requestsByType("account.positions.synced")); n != 1 {
				t.Errorf("synced events after the unknown account = %d, want still 1", n)
			}
			svc.accountRepo = &modeAccountRepo{recs: map[string]*repository.BrokerAccountRecord{
				"acc-gone": {ID: "acc-gone", UserID: "user-1", BrokerType: int32(offlineBT), IsPaper: tc.paper},
			}}
			if err := svc.recomputeAndEmitOfflinePositions(context.Background(), "acc-gone", "user-1"); err != nil {
				t.Fatalf("recompute for a deregistered account: %v", err)
			}
			reqs = ledger.requestsByType("account.positions.synced")
			if len(reqs) != 2 || tradingModeOf(t, reqs[1]) != tc.want {
				t.Errorf("deregistered account: events = %d, trading_mode = %q, want %s", len(reqs), tradingModeOf(t, reqs[len(reqs)-1]), tc.want)
			}
		})
	}
}

// @AC-15 — stored accounts keep their stored mode at boot, whatever APPLICATION_ENV is.
func TestLoadBrokerPool_KeepsStoredModes_AC15(t *testing.T) {
	refuseBrokerHTTP(t)
	enc, err := repository.EncryptCredentials(testEncKeyHex, []byte(alpacaCredsJSON))
	if err != nil {
		t.Fatalf("EncryptCredentials: %v", err)
	}
	stored := []*repository.BrokerAccountRecord{
		{ID: "alp-paper", DisplayName: "Alpaca homelab", UserID: "user-1", BrokerType: int32(alpacaBT), IsPaper: true, IsActive: true, CredentialsEnc: enc},
		{ID: "alp-live", DisplayName: "Alpaca live", UserID: "user-1", BrokerType: int32(alpacaBT), IsPaper: false, IsActive: true, CredentialsEnc: enc},
		{ID: "off-paper", DisplayName: "Manual paper", UserID: "user-1", BrokerType: int32(offlineBT), IsPaper: true, IsActive: true},
		{ID: "off-live", DisplayName: "Manual live", UserID: "user-1", BrokerType: int32(offlineBT), IsPaper: false, IsActive: true},
	}
	for _, env := range []string{"staging", "production"} {
		t.Run(env, func(t *testing.T) {
			svc := registrationSvc(env, &fakeAccountRepo{listActiveFn: func(context.Context) ([]*repository.BrokerAccountRecord, error) {
				return stored, nil
			}})
			svc.halted, svc.haltReasons = map[string]bool{}, map[string]string{}
			if err := svc.LoadBrokerPool(context.Background()); err != nil {
				t.Fatalf("LoadBrokerPool: %v", err)
			}
			for _, rec := range stored {
				entry, ok := svc.brokers[rec.ID]
				if !ok || entry.isPaper != rec.IsPaper || entry.displayName != rec.DisplayName {
					t.Errorf("%s: entry = %+v (present %v), want isPaper %v", rec.ID, entry, ok, rec.IsPaper)
				}
				if entry.client != nil && entry.client.IsPaper() != rec.IsPaper {
					t.Errorf("%s: broker client IsPaper = %v, want %v", rec.ID, entry.client.IsPaper(), rec.IsPaper)
				}
				if got := recordToProtoAccount(rec).IsPaper; got != rec.IsPaper {
					t.Errorf("%s: reported is_paper = %v, want %v", rec.ID, got, rec.IsPaper)
				}
			}
		})
	}
}

// @AC-42 — an order stored as paper is still paper after boot, even when the only account is live.
func TestLoadInflightOrders_StoredOrderKeepsItsMode_AC42(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	mock.ExpectQuery(`(?s)FROM trading\.orders.*status IN \('new', 'partially_filled'\)`).WillReturnRows(
		pgxmock.NewRows(testdata.OrderRowColumns).AddRow(testdata.NewOrderRow("order-paper", time.Now().Truncate(time.Second), 2)...))
	svc, _, _ := orderSvc("production", brokerPoolEntry{client: liveBroker{&fakeBroker{}}, brokerType: int32(alpacaBT), isPaper: false})
	svc.repo = repository.NewTradingRepoWithDB(mock)

	if err := svc.LoadInflightOrders(context.Background()); err != nil {
		t.Fatalf("LoadInflightOrders: %v", err)
	}
	if o := orderSnapshot(svc, "order-paper"); o == nil || o.TradingMode != modePaper {
		t.Fatalf("loaded order = %+v, want trading_mode TRADING_MODE_PAPER", o)
	}
}

// D-14 — an order that names no pooled account is never polled, cancelled or replaced through a
// sole account of the other mode.
func TestSoleAccountFallbacksNeverCrossModes_D14(t *testing.T) {
	paperOrder := func() *tradingv1.Order {
		return &tradingv1.Order{
			OrderId: "o-1", UserId: "u-1", BrokerOrderId: "brk-1", Status: tradingv1.OrderStatus_ORDER_STATUS_NEW,
			BrokerType: alpacaBT, OrderType: tradingv1.OrderType_ORDER_TYPE_LIMIT, Qty: 10, LimitPrice: 100, TradingMode: modePaper,
		}
	}
	touched := 0
	live := func() brokerPoolEntry {
		fb := &fakeBroker{
			cancelOrderFn: func(context.Context, string) error { touched++; return nil },
			getOrderFn: func(context.Context, string) (*broker.BrokerOrder, error) {
				touched++
				return &broker.BrokerOrder{Status: "new"}, nil
			},
			replaceOrderFn: func(context.Context, string, broker.OrderRequest) (*broker.BrokerOrder, error) {
				touched++
				return &broker.BrokerOrder{BrokerOrderID: "brk-2", Status: "new"}, nil
			},
		}
		return brokerPoolEntry{client: liveBroker{fb}, brokerType: int32(alpacaBT), isPaper: false}
	}
	t.Run("cancel", func(t *testing.T) {
		svc, intents, _ := orderSvc("staging", live())
		svc.orders["o-1"] = paperOrder()
		_, err := svc.CancelOrder(ctxAsUser("u-1"), &tradingv1.CancelOrderRequest{OrderId: "o-1"})
		wantStatus(t, err, codes.FailedPrecondition, "names no account")
		if intents.count() != 0 || orderSnapshot(svc, "o-1").Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
			t.Errorf("intents=%d status=%v, want 0 and still NEW", intents.count(), orderSnapshot(svc, "o-1").Status)
		}
	})
	t.Run("replace", func(t *testing.T) {
		svc, intents, _ := orderSvc("staging", live())
		svc.orders["o-1"] = paperOrder()
		_, err := svc.ReplaceOrder(ctxAsUser("u-1"), &tradingv1.ReplaceOrderRequest{OrderId: "o-1", Qty: 5})
		wantStatus(t, err, codes.FailedPrecondition, "names no account")
		if intents.count() != 0 {
			t.Errorf("intents = %d, want 0", intents.count())
		}
	})
	t.Run("fill poll", func(t *testing.T) {
		entry := live()
		entry.userID = "u-1"
		svc := fallbackSvc(map[string]brokerPoolEntry{"acct-1": entry}, &fallbackLookupRepo{})
		order := paperOrder()
		order.AccountId = "acct-gone"
		svc.orders["o-1"] = order
		svc.pollFills(context.Background())
	})
	if touched != 0 {
		t.Errorf("the live account's broker was called %d time(s) for a paper order", touched)
	}
}

// The deployment reports its name; it no longer reports a mode.
func TestGetTradingEnvironment_ReportsNoMode(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		svc := &TradingService{cfg: &config.Config{ApplicationEnv: env}, cfgW: &config.Watcher{}}
		got := svc.GetTradingEnvironment(context.Background())
		//nolint:staticcheck // SA1019: asserting the deprecated field stays unset.
		if got.ApplicationEnv != env || got.TradingMode != modeNone {
			t.Errorf("%s: environment = %+v, want application_env %s and no trading_mode", env, got, env)
		}
	}
}
