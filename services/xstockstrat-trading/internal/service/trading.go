package service

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/contracts/pnl"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/middleware"
	"github.com/xstockstrat/trading/internal/mtls"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/telemetry"
)

// offlineBaselineStore is the seam for offline-baseline persistence, extracted for testability.
// *repository.TradingRepo satisfies it in production; tests inject a fake.
type offlineBaselineStore interface {
	UpsertBaselineSnapshot(ctx context.Context, accountID, clientSnapshotID string, asOf time.Time, rows []repository.BaselineRow, carry repository.CarryFunc) error
	EffectiveBaselineByAccount(ctx context.Context, accountID string) (hdr repository.SnapshotHeader, ok bool, err error)
	DeleteBaselinesByAccount(ctx context.Context, accountID string) error
	HasUnconfirmedOfflineOrders(ctx context.Context, accountID string) (bool, error)
	ListConfirmedOfflineOrdersByAccount(ctx context.Context, accountID string) ([]*tradingv1.Order, error)
}

// brokerOrderIDLookup is the seam reconcileTick uses to DB-ground its unknown_broker_order check
// against trading.orders. *repository.TradingRepo satisfies it in production; tests inject a fake.
type brokerOrderIDLookup interface {
	KnownBrokerOrderIDs(ctx context.Context, accountID string, brokerOrderIDs []string) (map[string]bool, error)
}

// positionQtyLookup is the seam reconcileTick uses to DB-ground its position-side quantity check
// against trading.orders — the platform's own net filled qty per symbol. *repository.TradingRepo
// satisfies it in production; tests inject a fake. Kept separate from brokerOrderIDLookup (ISP): the
// order-side existence check and the position-side net-qty check are distinct concerns.
type positionQtyLookup interface {
	NetFilledQtyBySymbol(ctx context.Context, accountID string, symbols []string) (map[string]float64, error)
}

// brokerPoolEntry holds a broker client and its type tag for a registered account.
type brokerPoolEntry struct {
	client     broker.Broker
	brokerType int32
	// userID is the owner of the account; propagated into account.positions.synced
	// events so xstockstrat-portfolio stores synced positions under the right user.
	userID string
	// isPaper is the account row's is_paper: the only source of paper/live for this account.
	isPaper     bool
	displayName string
	// registeredAt is the account row's created_at; zero turns the history filter off (every unknown order halts).
	registeredAt time.Time
}

func (e brokerPoolEntry) mode() commonv1.TradingMode {
	if e.isPaper {
		return commonv1.TradingMode_TRADING_MODE_PAPER
	}
	return commonv1.TradingMode_TRADING_MODE_LIVE
}

// routable reports whether broker calls may be made for this account: offline accounts and live
// accounts pooled while live trading is off have no client.
func (e brokerPoolEntry) routable() bool {
	return e.brokerType != int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) && e.client != nil
}

const liveTradingOffMsg = "live trading is not enabled on this deployment"

// liveTradingEnabled is the boot-time live switch; a service without a config has it off.
func (s *TradingService) liveTradingEnabled() bool {
	return s.cfg != nil && s.cfg.LiveTradingEnabled
}

// requireLiveTrading refuses an action on a live account or order while live trading is off.
func (s *TradingService) requireLiveTrading(live bool) error {
	if live && !s.liveTradingEnabled() {
		return grpcstatus.Error(codes.FailedPrecondition, liveTradingOffMsg)
	}
	return nil
}

// orderIsLive: an order is live when its stored mode is LIVE or its pooled account is live.
func (s *TradingService) orderIsLive(o *tradingv1.Order) bool {
	return o.TradingMode == commonv1.TradingMode_TRADING_MODE_LIVE || s.isPooledLive(o.AccountId)
}

func (s *TradingService) isPooledLive(accountID string) bool {
	s.brokersMu.RLock()
	e, pooled := s.brokers[accountID]
	s.brokersMu.RUnlock()
	return pooled && !e.isPaper
}

// accountLabelFor names an account in alert text as "<display name> (<mode>)"; the id stands in for a missing name.
func accountLabelFor(displayName, accountID string, isPaper bool) string {
	if displayName == "" {
		displayName = accountID
	}
	mode := "live"
	if isPaper {
		mode = "paper"
	}
	return fmt.Sprintf("%s (%s)", displayName, mode)
}

// accountLabel labels a pooled account; an account outside the pool has no known mode and keeps its bare id.
func (s *TradingService) accountLabel(accountID string) string {
	s.brokersMu.RLock()
	e, pooled := s.brokers[accountID]
	s.brokersMu.RUnlock()
	if !pooled {
		return accountID
	}
	return accountLabelFor(e.displayName, accountID, e.isPaper)
}

// orderMode returns the account's mode for a new order, or InvalidArgument when the stated mode
// contradicts the account or a live broker account's order states none.
func orderMode(stated commonv1.TradingMode, e brokerPoolEntry) (commonv1.TradingMode, error) {
	acct := e.mode()
	if stated == commonv1.TradingMode_TRADING_MODE_UNSPECIFIED {
		if !e.isPaper && e.brokerType != int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) {
			return acct, grpcstatus.Errorf(codes.InvalidArgument, "trading_mode TRADING_MODE_LIVE is required for a live account")
		}
		return acct, nil
	}
	if stated != acct {
		return acct, grpcstatus.Errorf(codes.InvalidArgument, "trading_mode %s contradicts the account's mode %s", stated, acct)
	}
	return acct, nil
}

// alpacaCreds is the JSON shape for Alpaca broker account credentials.
type alpacaCreds struct {
	APIKey    string `json:"api_key"`
	APISecret string `json:"api_secret"`
}

// ibkrCreds is the JSON shape for IBKR broker account credentials.
type ibkrCreds struct {
	ConsumerKey       string `json:"consumer_key"`
	AccessToken       string `json:"access_token"`
	AccessTokenSecret string `json:"access_token_secret"`
	IBKRAccountID     string `json:"ibkr_account_id"`
	SignatureKey      string `json:"signature_key"`
	EncryptionKey     string `json:"encryption_key"`
	DHPrime           string `json:"dh_prime"`
}

// validateIBKRCreds rejects an IBKR blob missing any field the LST handshake needs, or whose
// ibkr_account_id contradicts the account's mode; it never echoes a submitted value.
func validateIBKRCreds(raw string, isPaper bool) error {
	var c ibkrCreds
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return grpcstatus.Errorf(codes.InvalidArgument, "IBKR credentials_json must be a JSON object of string fields")
	}
	var missing []string
	for _, f := range []struct{ name, val string }{
		{"consumer_key", c.ConsumerKey},
		{"access_token", c.AccessToken},
		{"access_token_secret", c.AccessTokenSecret},
		{"ibkr_account_id", c.IBKRAccountID},
		{"signature_key", c.SignatureKey},
		{"encryption_key", c.EncryptionKey},
		{"dh_prime", c.DHPrime},
	} {
		if f.val == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		return grpcstatus.Errorf(codes.InvalidArgument, "IBKR credentials_json missing required field(s): %s", strings.Join(missing, ", "))
	}
	// A mislabel guard only: the DU prefix is IBKR's paper-account naming, not proof of the account type.
	if strings.HasPrefix(c.IBKRAccountID, "DU") != isPaper {
		return grpcstatus.Errorf(codes.InvalidArgument,
			"ibkr_account_id does not match the account's mode: a paper account id starts with DU, a live one does not")
	}
	return nil
}

// TradingService implements business logic for order placement, cancellation,
// and lifecycle management. Writes all events to xstockstrat-ledger.
type TradingService struct {
	cfg  *config.Config
	cfgW *config.Watcher
	// platformCfgW is a separate single-namespace `platform` watcher (maintenance_mode, trading_state).
	platformCfgW *config.Watcher
	// Multi-broker pool: key is account_id.
	brokers     map[string]brokerPoolEntry
	brokersMu   sync.RWMutex
	accountRepo repository.AccountRepository
	encKey      string // hex-encoded AES-256-GCM key
	ledger      ledgerv1.LedgerServiceClient
	notify      notifyv1.NotifyServiceClient
	// portfolio is used for pre-trade risk checks (non-blocking on failure).
	portfolio portfoliov1.PortfolioServiceClient
	// marketdata is used by ComputePositionSize for ATR bars and current price.
	marketdata marketdatav1.MarketDataServiceClient
	// repo persists orders to trading.orders hypertable.
	repo *repository.TradingRepo
	// baselineStore is the narrow seam for offline-baseline persistence.
	// *repository.TradingRepo satisfies it in production; tests inject a fake.
	baselineStore offlineBaselineStore
	// reconcileOrderLookup is the narrow seam reconcileTick uses to DB-ground its
	// unknown_broker_order classification against trading.orders. Tests inject a fake.
	reconcileOrderLookup brokerOrderIDLookup
	// reconcilePositionLookup is the narrow seam reconcileTick uses to DB-ground its position-side
	// quantity_discrepancy check against trading.orders. Tests inject a fake.
	reconcilePositionLookup positionQtyLookup
	// orderIntentRepo is the insert-or-return-existing order-intent dedup store.
	orderIntentRepo repository.OrderIntentRepository
	// bracketRepo persists the per-order bracket (stop-loss/take-profit) state machine.
	bracketRepo repository.BracketRepository
	// In-memory order store for active fan-out and fill polling.
	// Orders are also written to DB on every state change.
	orders map[string]*tradingv1.Order
	// followed (guarded by mu) holds canceled orders whose end the broker has not reported yet, by order id.
	followed map[string]*followedCancel
	// Fan-out channels for StreamOrderUpdates
	mu   sync.Mutex
	subs map[string]orderSubscriber
	// credStatus tracks the last-persisted CredentialStatus per account so the health poller
	// skips DB writes when unchanged. Seeded from the DB in LoadBrokerPool.
	credStatus   map[string]int32
	credStatusMu sync.Mutex
	// credSkipLoggedAt throttles the invalid-credentials skip warning per account. Accessed only
	// from the single position-sync poller goroutine, so it needs no lock.
	credSkipLoggedAt map[string]time.Time
	// halted / haltReasons track each account's persisted automated halt.
	// Seeded from the DB in LoadBrokerPool.
	halted      map[string]bool
	haltReasons map[string]string
	// haltedLastPolled throttles reconcileTick's broker polls for an already-halted account to
	// trading.reconciliation.halted_poll_interval_ms. Set on halt so the cooldown starts at once.
	haltedLastPolled map[string]time.Time
	haltedMu         sync.Mutex
	// brokerUnreachable (guarded by haltedMu) holds the accounts blocked for failed broker reads; memory
	// only. An account is never both halted and blocked: a halt deletes its entry under the same lock.
	brokerUnreachable map[string]time.Time
	// adoptionLastListed / adoptionLastCandidates (guarded by haltedMu) throttle adoption-only leg lists.
	// Never route adoption through haltedLastPolled: haltAccount pre-stamps it (R-40).
	adoptionLastListed     map[string]time.Time
	adoptionLastCandidates map[string]map[string]struct{}
	// reloaded holds the ids of orders that boot or a request read from the database into orders.
	reloaded sync.Map
	// closings holds the last closingOrder of each IBKR account and symbol (closingKey); unsavedLegs holds the
	// placed IBKR legs of a bracket whose row could not be made ACTIVE.
	closings, unsavedLegs sync.Map
	// expiredBrackets maps each expired bracket to its next check at Alpaca.
	expiredBrackets sync.Map
	// flattenInFlight dedups the protection-window watchdog's per-account flatten
	// goroutines — a slow flatten must not be re-triggered by the next tick.
	flattenInFlight   map[string]bool
	flattenInFlightMu sync.Mutex
	// reconcileCandidates counts consecutive ticks a candidate mismatch has been observed, keyed
	// "accountID:order:orderID" or "accountID:pos:symbol"; cleared on resolve or when it becomes a
	// finding. Guarded by its own mutex defensively (reconcileTick is single-goroutine today).
	reconcileCandidates   map[string]int
	reconcileCandidatesMu sync.Mutex
	// confirmLocks serializes ConfirmOrder's persist→recompute→emit per offline account (keyed by
	// account_id) — concurrent edits would otherwise lost-update the recomputed position snapshot.
	confirmLocks   map[string]*sync.Mutex
	confirmLocksMu sync.Mutex
	// now is the loop-tick clock; nil means time.Now.
	now func() time.Time
}

func (s *TradingService) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// clientKeepAlive prevents silent connection drops on idle inter-service links.
var clientKeepAlive = grpc.WithKeepaliveParams(keepalive.ClientParameters{
	Time:                30 * time.Second,
	Timeout:             10 * time.Second,
	PermitWithoutStream: true,
})

func NewTradingService(
	cfg *config.Config,
	cfgW *config.Watcher,
	platformCfgW *config.Watcher,
	accountRepo repository.AccountRepository,
	repo *repository.TradingRepo,
	orderIntentRepo repository.OrderIntentRepository,
	bracketRepo repository.BracketRepository,
	encKey string,
) (*TradingService, error) {
	if platformCfgW == nil {
		return nil, fmt.Errorf("platform config watcher is required: trading_state and maintenance_mode live in namespace platform")
	}
	ledgerCreds, err := mtls.ClientConfig("xstockstrat-ledger")
	if err != nil {
		return nil, fmt.Errorf("mtls ledger: %w", err)
	}
	ledgerConn, err := grpc.NewClient(cfg.LedgerEndpoint, grpc.WithTransportCredentials(ledgerCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial ledger: %w", err)
	}
	notifyCreds, err := mtls.ClientConfig("xstockstrat-notify")
	if err != nil {
		return nil, fmt.Errorf("mtls notify: %w", err)
	}
	notifyConn, err := grpc.NewClient(cfg.NotifyEndpoint, grpc.WithTransportCredentials(notifyCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial notify: %w", err)
	}
	portfolioCreds, err := mtls.ClientConfig("xstockstrat-portfolio")
	if err != nil {
		return nil, fmt.Errorf("mtls portfolio: %w", err)
	}
	portfolioConn, err := grpc.NewClient(cfg.PortfolioEndpoint, grpc.WithTransportCredentials(portfolioCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial portfolio: %w", err)
	}
	marketdataCreds, err := mtls.ClientConfig("xstockstrat-marketdata")
	if err != nil {
		return nil, fmt.Errorf("mtls marketdata: %w", err)
	}
	marketdataConn, err := grpc.NewClient(cfg.MarketDataEndpoint, grpc.WithTransportCredentials(marketdataCreds), clientKeepAlive, grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial marketdata: %w", err)
	}
	return &TradingService{
		cfg:                     cfg,
		cfgW:                    cfgW,
		platformCfgW:            platformCfgW,
		brokers:                 make(map[string]brokerPoolEntry),
		accountRepo:             accountRepo,
		encKey:                  encKey,
		ledger:                  ledgerv1.NewLedgerServiceClient(ledgerConn),
		notify:                  notifyv1.NewNotifyServiceClient(notifyConn),
		portfolio:               portfoliov1.NewPortfolioServiceClient(portfolioConn),
		marketdata:              marketdatav1.NewMarketDataServiceClient(marketdataConn),
		repo:                    repo,
		baselineStore:           repo,
		reconcileOrderLookup:    repo,
		reconcilePositionLookup: repo,
		orderIntentRepo:         orderIntentRepo,
		bracketRepo:             bracketRepo,
		orders:                  make(map[string]*tradingv1.Order),
		subs:                    make(map[string]orderSubscriber),
		credStatus:              make(map[string]int32),
		credSkipLoggedAt:        make(map[string]time.Time),
		halted:                  make(map[string]bool),
		haltReasons:             make(map[string]string),
		haltedLastPolled:        make(map[string]time.Time),
		brokerUnreachable:       make(map[string]time.Time),
		flattenInFlight:         make(map[string]bool),
		reconcileCandidates:     make(map[string]int),
		confirmLocks:            make(map[string]*sync.Mutex),
	}, nil
}

// LoadBrokerPool reads all active broker accounts from DB, decrypts credentials,
// instantiates the appropriate broker client, and populates s.brokers.
func (s *TradingService) LoadBrokerPool(ctx context.Context) error {
	accounts, err := s.accountRepo.ListActiveBrokerAccounts(ctx)
	if err != nil {
		return fmt.Errorf("LoadBrokerPool: list accounts: %w", err)
	}

	s.brokersMu.Lock()
	defer s.brokersMu.Unlock()

	for _, rec := range accounts {
		if rec.UserID == "" {
			slog.WarnContext(ctx, "LoadBrokerPool: account has no owner, skipping account", "account_id", rec.ID)
			continue
		}
		// Offline accounts have no credentials and no broker client — loaded with a nil client
		// (tagged OFFLINE) so they resolve after a restart; every broker poller skips OFFLINE entries.
		if rec.BrokerType == int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) {
			s.brokers[rec.ID] = brokerPoolEntry{client: nil, brokerType: rec.BrokerType, userID: rec.UserID, isPaper: rec.IsPaper, displayName: rec.DisplayName}
			slog.InfoContext(ctx, "LoadBrokerPool: loaded offline account", "account_id", rec.ID, "user_id", rec.UserID)
			continue
		}
		// Must stay above the decrypt: with live trading off a live account's keys are never decrypted.
		var b broker.Broker
		loaded := "LoadBrokerPool: loaded account"
		if rec.IsPaper || s.liveTradingEnabled() {
			plaintext, err := repository.DecryptCredentials(s.encKey, rec.CredentialsEnc)
			if err != nil {
				slog.WarnContext(ctx, "LoadBrokerPool: decrypt failed, skipping account", "account_id", rec.ID, "error", err)
				continue
			}
			b, err = s.instantiateBrokerLocked(rec, plaintext)
			if err != nil {
				slog.WarnContext(ctx, "LoadBrokerPool: instantiate broker failed, skipping account", "account_id", rec.ID, "error", err)
				continue
			}
		} else {
			loaded = "LoadBrokerPool: live trading is not enabled, loaded live account without a broker client"
		}
		s.brokers[rec.ID] = brokerPoolEntry{client: b, brokerType: rec.BrokerType, userID: rec.UserID, isPaper: rec.IsPaper, displayName: rec.DisplayName, registeredAt: rec.CreatedAt}
		s.credStatusMu.Lock()
		s.credStatus[rec.ID] = rec.CredentialStatus
		s.credStatusMu.Unlock()
		// Hydrate the persisted automated halt — a redeploy must never silently un-halt an
		// account whose failure condition might still be present.
		s.haltedMu.Lock()
		s.halted[rec.ID] = rec.Halted
		s.haltReasons[rec.ID] = rec.HaltReason
		s.haltedMu.Unlock()
		slog.InfoContext(ctx, loaded, "account_id", rec.ID, "broker_type", rec.BrokerType, "is_paper", rec.IsPaper)
	}
	return nil
}

// LoadInflightOrders repopulates s.orders with NEW/PARTIALLY_FILLED orders still in-flight at the
// broker so the fill poller resumes tracking after a restart. Best-effort (a DB read failure is logged).
// Recently canceled orders are only followed.
func (s *TradingService) LoadInflightOrders(ctx context.Context) error {
	orders, err := s.repo.ListSubmittedOrders(ctx)
	if err != nil {
		return fmt.Errorf("LoadInflightOrders: list submitted orders: %w", err)
	}
	canceled := 0
	for _, o := range orders {
		if o.Status == tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
			s.followCancel(o, o.UpdatedAt.AsTime())
			canceled++
			continue
		}
		s.mu.Lock()
		if _, exists := s.orders[o.OrderId]; !exists {
			s.orders[o.OrderId] = o
			s.reloaded.Store(o.OrderId, true)
		}
		s.mu.Unlock()
	}
	slog.InfoContext(ctx, "loaded in-flight orders for fill polling", "count", len(orders)-canceled, "canceled", canceled)
	return nil
}

// resolveAccount returns the resolved account ID and broker pool entry. An empty accountID with
// exactly one registered BROKER account auto-selects it; the resolved ID is returned explicitly.
func (s *TradingService) resolveAccount(accountID string) (resolvedID string, entry brokerPoolEntry, err error) {
	s.brokersMu.RLock()
	defer s.brokersMu.RUnlock()

	if accountID != "" {
		e, ok := s.brokers[accountID]
		if !ok {
			return "", brokerPoolEntry{}, grpcstatus.Errorf(codes.NotFound, "broker account %q not found in pool", accountID)
		}
		return accountID, e, nil
	}

	// Sole-account fallback: auto-select only when exactly one BROKER account is registered.
	// Offline accounts are never the implicit account for a broker-routed order.
	var soleID string
	var soleEntry brokerPoolEntry
	brokerCount := 0
	for id, e := range s.brokers {
		if e.brokerType == int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) {
			continue
		}
		brokerCount++
		soleID, soleEntry = id, e
	}
	if brokerCount == 1 {
		return soleID, soleEntry, nil
	}
	if brokerCount == 0 {
		return "", brokerPoolEntry{}, grpcstatus.Errorf(codes.FailedPrecondition, "no broker accounts registered; call RegisterBrokerAccount first")
	}
	return "", brokerPoolEntry{}, grpcstatus.Errorf(codes.InvalidArgument, "multiple broker accounts registered; account_id is required")
}

// resolveOrderAccount is resolveAccount for an existing order: an order without an account id adopts
// the sole broker account only when that account's mode equals the order's stored mode.
func (s *TradingService) resolveOrderAccount(order *tradingv1.Order) (brokerPoolEntry, error) {
	_, entry, err := s.resolveAccount(order.AccountId)
	if err != nil {
		return brokerPoolEntry{}, err
	}
	if order.AccountId == "" && entry.mode() != order.TradingMode {
		return brokerPoolEntry{}, orderModeMismatch(order, entry)
	}
	return entry, nil
}

func orderModeMismatch(order *tradingv1.Order, sole brokerPoolEntry) error {
	return grpcstatus.Errorf(codes.FailedPrecondition,
		"order %s names no account and the only registered account trades %s, not %s", order.OrderId, sole.mode(), order.TradingMode)
}

// orderSubscriber is a StreamOrderUpdates subscriber channel plus its owner filter: it receives
// only orders whose UserId equals userID, and an empty userID receives nothing.
type orderSubscriber struct {
	ch     chan *tradingv1.Order
	userID string
}

// SubscribeOrderUpdates registers a subscriber channel for userID's own order updates; callers
// pass the header-resolved owner, never a body field.
func (s *TradingService) SubscribeOrderUpdates(id, userID string) <-chan *tradingv1.Order {
	ch := make(chan *tradingv1.Order, 64)
	s.mu.Lock()
	s.subs[id] = orderSubscriber{ch: ch, userID: userID}
	s.mu.Unlock()
	return ch
}

// UnsubscribeOrderUpdates removes a subscriber channel.
func (s *TradingService) UnsubscribeOrderUpdates(id string) {
	s.mu.Lock()
	if sub, ok := s.subs[id]; ok {
		close(sub.ch)
		delete(s.subs, id)
	}
	s.mu.Unlock()
}

// updateOrder publishes mutate applied to a clone of order's latest s.orders snapshot and returns
// it. Values in s.orders are immutable once stored — never write through a pointer read from it.
// An order that is only followed stays out of s.orders (see LoadInflightOrders).
func (s *TradingService) updateOrder(order *tradingv1.Order, mutate func(o *tradingv1.Order)) *tradingv1.Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	base, ok := s.orders[order.OrderId]
	f := s.followed[order.OrderId]
	if !ok {
		base = order
		if f != nil {
			base = f.order
		}
	}
	next := proto.Clone(base).(*tradingv1.Order)
	mutate(next)
	if !ok && f != nil {
		f.order = next
	} else {
		s.orders[next.OrderId] = next
	}
	return next
}

const (
	// followedPollCap bounds the reads of canceled orders per account per tick.
	followedPollCap = 5
	// cancelTakesEffectWithin is how long a canceled order may still read as working without an alert.
	cancelTakesEffectWithin = time.Minute
	// ibkrFollowLimit is short because IBKR stops listing a canceled order without telling how it ended.
	ibkrFollowLimit = 10 * time.Minute
)

// followedCancel is a canceled order the fill poller still reads: a confirmed cancel means only that
// the broker received it, so shares can fill until the broker reports the order's end.
type followedCancel struct {
	order                     *tradingv1.Order
	since                     time.Time
	fillAlerted, workingAlert bool
}

func (s *TradingService) followCancel(order *tradingv1.Order, since time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.followed == nil {
		s.followed = map[string]*followedCancel{}
	}
	s.followed[order.OrderId] = &followedCancel{order: order, since: since}
}

func (s *TradingService) unfollowCancel(orderID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.followed, orderID)
}

// broadcastOrder fans out an order update only to subscribers whose owner filter equals the
// order's owner; there is no all-users selector.
func (s *TradingService) broadcastOrder(order *tradingv1.Order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sub := range s.subs {
		if order.UserId != sub.userID {
			continue
		}
		select {
		case sub.ch <- order:
		default:
		}
	}
}

func (s *TradingService) PlaceOrder(ctx context.Context, req *tradingv1.PlaceOrderRequest) (*tradingv1.Order, error) {
	if s.platformCfgW.GetBool("maintenance_mode", false) {
		return nil, fmt.Errorf("platform is in maintenance mode — trading halted")
	}

	// A trailing_stop order requires exactly one of trail_price/trail_percent; any other type
	// must leave both zero. Caught here so a bad request returns InvalidArgument, not a broker 422.
	if req.OrderType == tradingv1.OrderType_ORDER_TYPE_TRAILING_STOP {
		if (req.TrailPrice > 0) == (req.TrailPercent > 0) {
			return nil, grpcstatus.Errorf(codes.InvalidArgument,
				"trailing_stop order requires exactly one of trail_price or trail_percent")
		}
	} else if req.TrailPrice != 0 || req.TrailPercent != 0 {
		return nil, grpcstatus.Errorf(codes.InvalidArgument,
			"trail_price/trail_percent are only valid for trailing_stop orders")
	}

	// client_order_id is mandatory: a stable client nonce reused across retries of the same
	// logical place-order action, and this order's intent ID for dedup.
	if req.ClientOrderId == "" {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "client_order_id is required")
	}

	resolvedAccountID, accountEntry, err := s.resolveAccount(req.AccountId)
	if err != nil {
		return nil, err
	}

	// Ownership gate: the caller — the trusted x-user-id header, never a request-body field — may
	// place orders only on their own account. resolveAccount returns the account's owner; a mismatch
	// (or a missing caller) is cross-account access and is refused before any order is recorded or
	// routed to a broker. The internal bracket-flatten path calls submitOrder directly, not PlaceOrder,
	// so it is unaffected.
	if callerID := middleware.FromContext(ctx).UserID; callerID == "" || accountEntry.userID != callerID {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, "account %q does not belong to caller", req.AccountId)
	}
	if !accountEntry.isPaper {
		if err := middleware.RequireTradingScope(ctx); err != nil {
			return nil, err
		}
	}
	if err := s.requireLiveTrading(!accountEntry.isPaper); err != nil {
		return nil, err
	}
	// A sole live account is the implicit account only for an order that asserts LIVE.
	if req.AccountId == "" && !accountEntry.isPaper && req.TradingMode != commonv1.TradingMode_TRADING_MODE_LIVE {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "account_id is required")
	}

	// Route on the authoritative persisted broker_type as well as the pool tag, so a stale pool
	// entry can't send an offline account down a broker path. A DB read error falls back to the tag.
	persistedOffline := false
	if s.accountRepo != nil {
		if rec, gErr := s.accountRepo.GetBrokerAccount(ctx, resolvedAccountID); gErr != nil {
			slog.WarnContext(ctx, "placeorder: could not read authoritative broker_type; falling back to pool tag",
				"account_id", resolvedAccountID, "error", gErr)
		} else if rec != nil {
			persistedOffline = rec.BrokerType == int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE)
		}
	}

	// Offline account: record as manual bookkeeping. Precedes every broker path and skips broker
	// submit, sizing, bracket, and halt/trading-state gates; a NEW offline order is real only after ConfirmOrder.
	if accountEntry.brokerType == int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) || persistedOffline {
		return s.recordOfflineOrder(ctx, req, resolvedAccountID, accountEntry)
	}

	// The order's mode is the account's. Must stay above sizing, the intent insert and any broker call.
	mode, err := orderMode(req.TradingMode, accountEntry)
	if err != nil {
		return nil, err
	}

	// Persisted per-account automated halt gate. ReplaceOrder gets the identical gate;
	// CancelOrder is deliberately never gated (the operator's manual de-risk tool).
	if s.isAccountHalted(resolvedAccountID) {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition, "account is halted: %s", s.haltReason(resolvedAccountID))
	}
	if err := s.brokerUnreachableErr(resolvedAccountID); err != nil {
		return nil, err
	}

	// platform.trading_state gate: HALTED blocks outright; REDUCE_ONLY blocks only
	// exposure-increasing orders. Independent of platform.maintenance_mode.
	if err := s.checkTradingStateForPlaceOrder(ctx, accountEntry.userID, resolvedAccountID, req.Symbol, mode, req.Side); err != nil {
		return nil, err
	}

	// Reject an unspecified or per-broker-unsupported time-in-force before it reaches a broker.
	// Runs after the halt/trading-state gates (offline accounts already returned above).
	if err := validateTIF(req.TimeInForce, commonv1.BrokerType(accountEntry.brokerType)); err != nil {
		return nil, err
	}

	// Compute the request-content hash BEFORE position sizing mutates req.Qty below: the hash must
	// reflect the caller's original request so a genuine retry always matches, even if sizing moved.
	hashDigest, err := placeOrderRequestHash(req)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "compute request hash: %v", err)
	}
	requestHashHex := hex.EncodeToString(hashDigest)

	// Position sizing: qty <= 0 means "auto-size" — the sizing_enabled master gate rejects
	// that up front if sizing is disabled.
	sizingEnabled := s.cfgW.GetBool("risk.sizing_enabled", true)
	needSizing := req.Qty <= 0
	if needSizing && !sizingEnabled {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition, "position sizing is disabled; an explicit qty is required")
	}

	// Sizing and the warn-only risk check share one equity lookup instead of fetching it twice.
	// Caller identity from the trusted x-user-id header (request-body user_id ignored).
	needRiskCheck := middleware.FromContext(ctx).UserID != "" && s.cfgW.GetFloat("risk.max_position_pct", 0.05) > 0
	var equity float64
	var equityErr error
	if needSizing || needRiskCheck {
		equity, equityErr = s.resolveAccountEquity(ctx, resolvedAccountID)
	}

	// sizedStopPrice is ComputePositionSize's informational stop (auto-sized MARKET/LIMIT only, never
	// a broker trigger); entryPriceProxy is the bracket take-profit formula's entry estimate.
	var sizedStopPrice, entryPriceProxy float64
	if needSizing {
		// Fail-closed — unlike checkPortfolioRisk below, missing/zero equity aborts the order.
		if equityErr != nil || equity <= 0 {
			return nil, grpcstatus.Errorf(codes.FailedPrecondition, "cannot auto-size order: equity unavailable: %v", equityErr)
		}
		confidence := 1.0
		if req.Confidence != nil {
			confidence = *req.Confidence
		}
		if confidence < 0.0 || confidence > 1.0 {
			return nil, grpcstatus.Errorf(codes.InvalidArgument, "confidence must be in [0.0, 1.0], got %v", confidence)
		}
		sizedQty, _, computedStopPrice, computedCurrentPrice, sizeErr := s.ComputePositionSize(ctx, req, equity, confidence)
		if sizeErr != nil {
			return nil, sizeErr
		}
		// Mutate req.Qty in place — load-bearing: buildBrokerRequest(req) and the approval
		// threshold check below both read req.Qty after this point.
		req.Qty = sizedQty
		sizedStopPrice = computedStopPrice
		// Prefer the LIMIT order's own limit price as the entry-price proxy (closer to fill).
		entryPriceProxy = computedCurrentPrice
		if req.OrderType == tradingv1.OrderType_ORDER_TYPE_LIMIT {
			entryPriceProxy = req.LimitPrice
		}
	}

	// Non-blocking portfolio risk check (warn-only). Runs after sizing so it evaluates the real
	// (possibly auto-sized) req.Qty.
	if needRiskCheck {
		s.checkPortfolioRisk(ctx, req, mode, equity, equityErr)
	}

	approvalQtyThreshold := s.cfgW.GetFloat("approval.require_above_qty", 500)
	approvalNotionalThreshold := s.cfgW.GetFloat("approval.require_above_notional", 50000)
	requiresApproval := req.Qty > approvalQtyThreshold ||
		(req.LimitPrice > 0 && req.Qty*req.LimitPrice > approvalNotionalThreshold)

	orderID := uuid.New().String()

	return s.submitOrder(ctx, req, accountEntry, mode, resolvedAccountID, orderID, requiresApproval,
		requestHashHex, needSizing, sizedStopPrice, entryPriceProxy)
}

// submitOrder is PlaceOrder's broker-submission seam, shared with flattenAndHalt for the same
// safety machinery. requestHashHex MUST be the caller's pre-sizing hash, never recomputed here.
func (s *TradingService) submitOrder(
	ctx context.Context,
	req *tradingv1.PlaceOrderRequest,
	accountEntry brokerPoolEntry,
	mode commonv1.TradingMode,
	resolvedAccountID string,
	orderID string,
	requiresApproval bool,
	requestHashHex string,
	needSizing bool,
	sizedStopPrice, entryPriceProxy float64,
) (*tradingv1.Order, error) {
	intentID := req.ClientOrderId

	orderStatus := tradingv1.OrderStatus_ORDER_STATUS_NEW
	if requiresApproval {
		orderStatus = tradingv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL
	}

	// Dedup insert, gated on !requiresApproval: an approval-required order has no broker call yet,
	// so it deliberately touches no order_intents row.
	ownsIntent := true
	var intentState tradingv1.IntentState
	if !requiresApproval {
		ok, err := s.orderIntentRepo.InsertIntent(ctx, &repository.OrderIntentRecord{
			IntentID: intentID, OrderID: orderID, RequestHash: requestHashHex,
			BrokerAccountID: resolvedAccountID,
		})
		if err != nil {
			return nil, grpcstatus.Errorf(codes.Internal, "insert order intent: %v", err)
		}
		if !ok {
			existing, getErr := s.orderIntentRepo.GetIntentByID(ctx, intentID)
			if getErr != nil || existing == nil {
				return nil, grpcstatus.Errorf(codes.Internal, "load existing order intent: %v", getErr)
			}
			action, isStale := classifyIntentLookup(existing, requestHashHex, time.Now(), staleThreshold(s.cfgW))
			switch action {
			case intentActionRejectHashMismatch:
				return nil, grpcstatus.Errorf(codes.FailedPrecondition,
					"client_order_id %q was already used with different order content", intentID)
			case intentActionReturnStored:
				return s.storedOrder(ctx, existing)
			case intentActionRetryRejected:
				// IBKR never returns the client order id, so a resend of a wrongly classed refusal could
				// not be told from a second order.
				if commonv1.BrokerType(accountEntry.brokerType) == commonv1.BrokerType_BROKER_TYPE_IBKR {
					return nil, grpcstatus.Errorf(codes.FailedPrecondition,
						"the broker refused order %q; check the account at the broker, then place it as a new order", intentID)
				}
				if err := s.reopenIntent(ctx, existing, orderID); err != nil {
					return nil, err
				}
			case intentActionRejectUnknown:
				return nil, grpcstatus.Errorf(codes.FailedPrecondition,
					"order intent %q outcome is unknown; verify with the broker before retrying", intentID)
			default: // intentActionRejectPending
				if isStale {
					// Best-effort — the caller need not distinguish "not yet stale" from "just reclaimed".
					s.reclaimStaleIntent(ctx, intentID, existing.UpdatedAt, existing.UpdatedAt.Add(staleThreshold(s.cfgW)), "reactive_place", accountEntry.userID)
				}
				return nil, grpcstatus.Errorf(codes.FailedPrecondition,
					"order intent %q is still pending", intentID)
			}
		}
		intentState = tradingv1.IntentState_INTENT_STATE_PENDING
	} else {
		ownsIntent = false
	}

	order := &tradingv1.Order{
		OrderId:       orderID,
		ClientOrderId: req.ClientOrderId,
		Symbol:        req.Symbol,
		Side:          req.Side,
		OrderType:     req.OrderType,
		Status:        orderStatus,
		Qty:           req.Qty,
		FilledQty:     0,
		LimitPrice:    req.LimitPrice,
		StopPrice:     req.StopPrice,
		TimeInForce:   req.TimeInForce,
		StrategyId:    req.StrategyId,
		UserId:        accountEntry.userID,
		TradingMode:   mode,
		AccountId:     resolvedAccountID,
		BrokerType:    commonv1.BrokerType(accountEntry.brokerType),
		CreatedAt:     timestamppb.New(time.Now()),
		UpdatedAt:     timestamppb.New(time.Now()),
		IntentState:   intentState,
	}
	// Informational stop for auto-sized MARKET/LIMIT orders only — never submitted as a real broker
	// STOP/STOP_LIMIT/TRAILING_STOP trigger; every other order keeps req.StopPrice untouched.
	if needSizing && (req.OrderType == tradingv1.OrderType_ORDER_TYPE_MARKET || req.OrderType == tradingv1.OrderType_ORDER_TYPE_LIMIT) {
		order.StopPrice = sizedStopPrice
	}

	s.mu.Lock()
	s.orders[orderID] = order
	s.mu.Unlock()

	if err := s.repo.UpsertOrder(ctx, order); err != nil {
		slog.WarnContext(ctx, "db upsert order failed", "order_id", orderID, "error", err)
	}

	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.created", orderID, order.UserId, map[string]interface{}{
		"symbol": order.Symbol, "side": order.Side.String(), "qty": order.Qty,
		"status": orderStatus.String(), "trading_mode": mode.String(),
	})

	if requiresApproval {
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.approval_requested", orderID, order.UserId, map[string]interface{}{
			"order_id": orderID, "symbol": order.Symbol, "qty": order.Qty,
			"limit_price": order.LimitPrice, "user_id": order.UserId,
		})
		go s.emitApprovalAlert(context.WithoutCancel(ctx), order)
		slog.InfoContext(ctx, "order pending approval", "order_id", orderID, "symbol", req.Symbol)
		return order, nil
	}

	// Emit order.submitted before calling the broker.
	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.submitted", orderID, order.UserId, map[string]interface{}{
		"order_id": orderID, "symbol": order.Symbol, "side": order.Side.String(),
		"qty": order.Qty, "trading_mode": mode.String(),
	})

	brokerReq := s.buildBrokerRequest(req)
	// Forward the derived broker client-order-id so a retried submission is de-duplicated by the
	// broker too — IBKR's only dedup mechanism (no server-side idempotency of its own).
	brokerReq.ClientOrderID = broker.DeriveBrokerClientOrderID(intentID)
	// Alpaca-native bracket attach — no fill→stop gap. IBKR does not accept these fields on
	// SubmitOrder; its legs go through maybeSubmitBracket's SubmitBracketLegs after the fill.
	bracketOrdersEnabled := needSizing && sizedStopPrice > 0 && s.cfgW.GetBool("risk.bracket_orders_enabled", true)
	if bracketOrdersEnabled && commonv1.BrokerType(accountEntry.brokerType) == commonv1.BrokerType_BROKER_TYPE_ALPACA {
		brokerReq.BracketStopPrice = sizedStopPrice
		brokerReq.BracketTakeProfitPrice = s.computeTakeProfitPrice(order.Side, sizedStopPrice, entryPriceProxy)
	}
	brokerOrder, err := accountEntry.client.SubmitOrder(ctx, brokerReq)
	if err != nil {
		telemetry.RecordOrderSubmit(ctx, brokerTypeLabel(accountEntry.brokerType), submitOutcome(err, tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED))
		if isUncertainBrokerOutcome(err) {
			// Uncertain outcome: leave order.Status pre-call and the intent PENDING for reclaim —
			// don't mark REJECTED, which conflates "definitely rejected" with "unknown".
			// The current order, not the copy from before the call: a cancel may have linked it meanwhile.
			order = s.updateOrder(order, func(*tradingv1.Order) {})
			s.persistOrderBestEffort(ctx, order, "broker_timeout")
			go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.broker_call_uncertain", orderID, order.UserId, map[string]interface{}{
				"order_id": orderID, "intent_id": intentID, "error": err.Error(),
			})
			slog.WarnContext(ctx, "broker call uncertain (timeout)", "order_id", orderID, "intent_id", intentID, "error", err)
			return order, fmt.Errorf("broker submission failed: %w", err)
		}
		// Definite, synchronous rejection.
		order = s.updateOrder(order, func(o *tradingv1.Order) {
			o.Status = tradingv1.OrderStatus_ORDER_STATUS_REJECTED
			o.UpdatedAt = timestamppb.New(time.Now())
		})
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.broker_rejected", orderID, order.UserId, map[string]interface{}{
			"order_id": orderID, "error": err.Error(), "trading_mode": mode.String(),
		})
		s.persistOrderBestEffort(ctx, order, "broker_reject")
		if ownsIntent {
			if marshaled, mErr := protojson.Marshal(order); mErr == nil {
				if fErr := s.orderIntentRepo.FinalizeIntent(context.WithoutCancel(ctx), intentID, orderID, repository.IntentStateRejected, marshaled); fErr != nil {
					slog.WarnContext(ctx, "finalize order intent (rejected) failed", "intent_id", intentID, "error", fErr)
				}
			}
		}
		slog.ErrorContext(ctx, "broker rejected order", "order_id", orderID, "error", err)
		return nil, &brokerRejectedError{err: err}
	}
	telemetry.RecordOrderSubmit(ctx, brokerTypeLabel(accountEntry.brokerType), submitOutcome(nil, alpacaStatusToProto(brokerOrder.Status)))

	order = s.updateOrder(order, func(o *tradingv1.Order) {
		// Already linked by a cancel, which read newer broker state than this answer.
		if o.BrokerOrderId != "" {
			return
		}
		o.BrokerOrderId = brokerOrder.BrokerOrderID
		// Keep NEW if the broker's submit status is transient/unrecognized (UNSPECIFIED) rather than
		// clobbering it; the fill poller reconciles to the real status.
		if st := alpacaStatusToProto(brokerOrder.Status); st != tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED {
			o.Status = st
		}
		o.UpdatedAt = timestamppb.New(time.Now())
		// Carry any fill the broker reported on submit — the fill poller skips FILLED orders, so
		// without this a fill-on-submit would leave FILLED orders at qty 0.
		o.FilledQty = brokerOrder.FilledQty
		o.FilledAvgPrice = brokerOrder.FilledAvgPrice
		if o.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED && o.FilledQty == 0 {
			o.FilledQty = o.Qty
		}
		o.IntentState = tradingv1.IntentState_INTENT_STATE_COMPLETED
	})

	// Bracket submission only once a fill is confirmed (a resting LIMIT has nothing to protect yet;
	// the fill poller handles that later). entryProxy prefers the real average fill price when known.
	if order.FilledQty > 0 {
		entryProxy := entryPriceProxy
		if order.FilledAvgPrice > 0 {
			entryProxy = order.FilledAvgPrice
		}
		s.maybeSubmitBracket(context.WithoutCancel(ctx), order, accountEntry, brokerOrder, order.StopPrice, entryProxy,
			s.cfgW.GetBool("risk.bracket_orders_enabled", true))
	}

	if err := s.repo.UpsertOrder(context.WithoutCancel(ctx), order); err != nil {
		// The intent stays open: only an unknown outcome makes reconciliation save the broker order id again.
		slog.WarnContext(ctx, "db upsert after broker submit failed", "order_id", orderID, "error", err)
	} else if ownsIntent {
		if marshaled, mErr := protojson.Marshal(order); mErr == nil {
			if fErr := s.orderIntentRepo.FinalizeIntent(context.WithoutCancel(ctx), intentID, orderID, repository.IntentStateCompleted, marshaled); fErr != nil {
				slog.WarnContext(ctx, "finalize order intent (completed) failed", "intent_id", intentID, "error", fErr)
			}
		}
	}

	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.broker_submitted", orderID, order.UserId, map[string]interface{}{
		"order_id": orderID, "broker_order_id": brokerOrder.BrokerOrderID,
		"broker_status": brokerOrder.Status, "trading_mode": mode.String(),
	})

	slog.InfoContext(ctx, "order submitted to broker", "order_id", orderID, "broker_order_id", brokerOrder.BrokerOrderID,
		"trading_mode", mode.String(), "broker_status", brokerOrder.Status)
	return order, nil
}

// recordOfflineOrder persists a manually-entered offline order (never contacts a broker), reusing
// client_order_id dedup but finalizing synchronously. Lands NEW (filled_qty 0) until ConfirmOrder.
func (s *TradingService) recordOfflineOrder(ctx context.Context, req *tradingv1.PlaceOrderRequest, accountID string, entry brokerPoolEntry) (*tradingv1.Order, error) {
	userID := entry.userID
	mode, err := orderMode(req.TradingMode, entry)
	if err != nil {
		return nil, err
	}

	hashDigest, err := placeOrderRequestHash(req)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "compute request hash: %v", err)
	}
	requestHashHex := hex.EncodeToString(hashDigest)
	orderID := uuid.New().String()
	intentID := req.ClientOrderId

	ok, err := s.orderIntentRepo.InsertIntent(ctx, &repository.OrderIntentRecord{
		IntentID: intentID, OrderID: orderID, RequestHash: requestHashHex, BrokerAccountID: accountID,
	})
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "insert order intent: %v", err)
	}
	if !ok {
		existing, getErr := s.orderIntentRepo.GetIntentByID(ctx, intentID)
		if getErr != nil || existing == nil {
			return nil, grpcstatus.Errorf(codes.Internal, "load existing order intent: %v", getErr)
		}
		action, _ := classifyIntentLookup(existing, requestHashHex, time.Now(), staleThreshold(s.cfgW))
		switch action {
		case intentActionRejectHashMismatch:
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"client_order_id %q was already used with different order content", intentID)
		case intentActionReturnStored:
			return s.storedOrder(ctx, existing)
		default:
			// An offline record finalizes its intent synchronously below, so a PENDING/UNKNOWN
			// here means a concurrent in-flight record of the same nonce — reject as duplicate.
			return nil, grpcstatus.Errorf(codes.FailedPrecondition, "order intent %q is already in progress", intentID)
		}
	}

	order := &tradingv1.Order{
		OrderId:       orderID,
		ClientOrderId: req.ClientOrderId,
		Symbol:        req.Symbol,
		Side:          req.Side,
		OrderType:     req.OrderType,
		Status:        tradingv1.OrderStatus_ORDER_STATUS_NEW,
		Qty:           req.Qty,
		FilledQty:     0,
		LimitPrice:    req.LimitPrice,
		StopPrice:     req.StopPrice,
		TimeInForce:   req.TimeInForce,
		StrategyId:    req.StrategyId,
		UserId:        userID,
		TradingMode:   mode,
		AccountId:     accountID,
		BrokerType:    commonv1.BrokerType_BROKER_TYPE_OFFLINE,
		CreatedAt:     timestamppb.New(time.Now()),
		UpdatedAt:     timestamppb.New(time.Now()),
		// no broker_order_id and no filled_at — an offline order is unconfirmed until ConfirmOrder.
	}

	s.mu.Lock()
	s.orders[orderID] = order
	s.mu.Unlock()

	if err := s.repo.UpsertOrder(ctx, order); err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "persist offline order: %v", err)
	}
	if marshaled, mErr := protojson.Marshal(order); mErr == nil {
		if fErr := s.orderIntentRepo.FinalizeIntent(ctx, intentID, orderID, repository.IntentStateCompleted, marshaled); fErr != nil {
			slog.WarnContext(ctx, "finalize offline order intent failed", "intent_id", intentID, "error", fErr)
		}
	}

	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.created", orderID, order.UserId, map[string]interface{}{
		"symbol": order.Symbol, "side": order.Side.String(), "qty": order.Qty,
		"status": order.Status.String(), "trading_mode": mode.String(), "account_id": accountID,
	})
	return order, nil
}

// confirmLock returns the per-account mutex serializing ConfirmOrder's persist→recompute→emit.
func (s *TradingService) confirmLock(accountID string) *sync.Mutex {
	s.confirmLocksMu.Lock()
	defer s.confirmLocksMu.Unlock()
	lk, ok := s.confirmLocks[accountID]
	if !ok {
		lk = &sync.Mutex{}
		s.confirmLocks[accountID] = lk
	}
	return lk
}

func isFinite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// deriveOfflineStatus maps a confirmed fill quantity to an order status server-side (never
// client-supplied): 0 → NEW, 0 < filled < qty → PARTIALLY_FILLED, filled >= qty → FILLED.
func deriveOfflineStatus(filledQty, qty float64) tradingv1.OrderStatus {
	switch {
	case filledQty <= 0:
		return tradingv1.OrderStatus_ORDER_STATUS_NEW
	case filledQty < qty:
		return tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED
	default:
		return tradingv1.OrderStatus_ORDER_STATUS_FILLED
	}
}

// offlineFillsFromOrders maps an offline account's confirmed orders to the signed fills the pnl fold
// consumes: a BUY contributes +filled_qty, a SELL −filled_qty, at each order's filled_avg_price.
func offlineFillsFromOrders(orders []*tradingv1.Order) []pnl.Fill {
	fills := make([]pnl.Fill, 0, len(orders))
	for _, o := range orders {
		signed := o.FilledQty
		if o.Side == tradingv1.OrderSide_ORDER_SIDE_SELL {
			signed = -signed
		}
		fills = append(fills, pnl.Fill{Symbol: o.Symbol, Qty: signed, Price: o.FilledAvgPrice})
	}
	return fills
}

// ConfirmOrder writes a fill onto an OFFLINE order, then recomputes net positions and emits
// account.positions.synced — never order.filled (which would double-count in portfolio's fold).
func (s *TradingService) ConfirmOrder(ctx context.Context, req *tradingv1.ConfirmOrderRequest) (*tradingv1.Order, error) {
	if req.OrderId == "" {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "order_id is required")
	}
	if !isFinite(req.FilledQty) || req.FilledQty < 0 {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "filled_qty must be a finite number >= 0")
	}
	if req.FilledQty > 0 && (!isFinite(req.FilledAvgPrice) || req.FilledAvgPrice < 0) {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "filled_avg_price must be a finite number >= 0 when filling")
	}
	if req.Fees != nil && (*req.Fees < 0 || !isFinite(*req.Fees)) {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "fees must be >= 0")
	}

	order, err := s.repo.GetOrder(ctx, req.OrderId)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "load order: %v", err)
	}
	if order == nil {
		return nil, grpcstatus.Errorf(codes.NotFound, "order %q not found", req.OrderId)
	}
	// Order-sourced guard — GetOrder already selects broker_type + user_id (no broker call needed).
	if order.BrokerType != commonv1.BrokerType_BROKER_TYPE_OFFLINE {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition, "ConfirmOrder applies only to offline accounts")
	}
	// Fail-closed ownership gate: an empty caller owns nothing.
	if callerID := middleware.FromContext(ctx).UserID; callerID == "" || order.UserId != callerID {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, "order %q does not belong to caller", req.OrderId)
	}
	if err := s.requireLiveTrading(s.orderIsLive(order)); err != nil {
		return nil, err
	}

	// Serialize persist→recompute→emit per account (idempotency depends on a consistent recompute).
	lock := s.confirmLock(order.AccountId)
	lock.Lock()
	defer lock.Unlock()

	// Server-derived status from filled_qty vs qty (never client-supplied).
	order.FilledQty = req.FilledQty
	order.FilledAvgPrice = req.FilledAvgPrice
	order.Status = deriveOfflineStatus(req.FilledQty, order.Qty)
	// Fees are cumulative per order: a re-confirm replaces them, omitting them keeps the stored value.
	if req.Fees != nil {
		order.Fees = proto.Float64(*req.Fees)
	} else if order.Fees == nil {
		order.Fees = proto.Float64(0)
	}
	// filled_at survives un-confirm and bare re-confirm, so an edit never moves a fill across a snapshot.
	isNew := order.Status == tradingv1.OrderStatus_ORDER_STATUS_NEW
	switch {
	case req.FilledAt != nil && !isNew:
		order.FilledAt = req.FilledAt
	case order.FilledAt != nil:
	case !isNew:
		order.FilledAt = timestamppb.Now()
	}
	order.UpdatedAt = timestamppb.New(time.Now())

	if err := s.repo.UpsertOrder(ctx, order); err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "persist confirmed order: %v", err)
	}
	s.mu.Lock()
	s.orders[order.OrderId] = order
	s.mu.Unlock()

	recomputeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), offlineRecomputeTimeout)
	defer cancel()
	if err := s.recomputeAndEmitOfflinePositions(recomputeCtx, order.AccountId, order.UserId); err != nil {
		slog.WarnContext(ctx, "ConfirmOrder: positions.synced not published", "account_id", order.AccountId, "error", err)
		return nil, grpcstatus.Errorf(codes.Unavailable, "positions not published; re-confirm to retry")
	}
	resp := proto.Clone(order).(*tradingv1.Order)
	hideUnconfirmedFill(resp)
	return resp, nil
}

// recomputeAndEmitOfflinePositions recomputes an offline account's net positions and emits
// account.positions.synced. Fail-closed: a query or ledger-append error is returned and nothing is emitted.
// Caller must hold confirmLock(accountID).
// storedAccountMode reads the pool entry, else the record: a deregistered account has left the pool.
func (s *TradingService) storedAccountMode(ctx context.Context, accountID string) (commonv1.TradingMode, error) {
	s.brokersMu.RLock()
	acct, pooled := s.brokers[accountID]
	s.brokersMu.RUnlock()
	if pooled {
		return acct.mode(), nil
	}
	if s.accountRepo == nil {
		return commonv1.TradingMode_TRADING_MODE_UNSPECIFIED, fmt.Errorf("account %s: mode unknown", accountID)
	}
	rec, err := s.accountRepo.GetBrokerAccount(ctx, accountID)
	if err != nil {
		return commonv1.TradingMode_TRADING_MODE_UNSPECIFIED, fmt.Errorf("account %s: mode unknown: %w", accountID, err)
	}
	return brokerPoolEntry{isPaper: rec.IsPaper}.mode(), nil
}

func (s *TradingService) recomputeAndEmitOfflinePositions(ctx context.Context, accountID, userID string) error {
	// --- Load baseline (fail-closed: error → skip emit) ---
	hdr, hasBaseline, err := s.baselineStore.EffectiveBaselineByAccount(ctx, accountID)
	if err != nil {
		slog.WarnContext(ctx, "recomputeAndEmitOfflinePositions: baseline query failed; skipping positions.synced emit",
			"account_id", accountID, "error", err)
		return err
	}
	asOf, seedLots := hdr.AsOf, hdr.Lots

	// --- Load confirmed orders (fail-closed: error → skip emit) ---
	confirmed, err := s.baselineStore.ListConfirmedOfflineOrdersByAccount(ctx, accountID)
	if err != nil {
		slog.WarnContext(ctx, "recomputeAndEmitOfflinePositions: recompute query failed; skipping positions.synced emit",
			"account_id", accountID, "error", err)
		return err
	}

	// --- Fold: three-branch baseline build ---
	var result pnl.FoldResult
	// postT0Symbols tracks which symbols had a post-T0 fill (for provenance computation).
	postT0Symbols := make(map[string]bool)
	window := confirmed
	if hasBaseline {
		// Baseline branch: filter confirmed orders to only those with filled_at > asOf.
		var postT0Orders []*tradingv1.Order
		for _, o := range confirmed {
			if o.FilledAt != nil && o.FilledAt.AsTime().After(asOf) {
				postT0Orders = append(postT0Orders, o)
				postT0Symbols[o.Symbol] = true
			}
		}
		window = postT0Orders
		result = pnl.FoldFrom(seedLots, offlineFillsFromOrders(postT0Orders))
	} else {
		// No-baseline branch: fold ALL confirmed orders.
		result = pnl.Fold(offlineFillsFromOrders(confirmed))
	}

	feesSince := 0.0
	recentFills := make([]interface{}, 0)
	recentCutoff := time.Now().Add(-offlineRecentFillsWindow)
	for i, f := range offlineFillsFromOrders(window) {
		o := window[i]
		feesSince += o.GetFees()
		if o.FilledAt != nil && !o.FilledAt.AsTime().Before(recentCutoff) {
			recentFills = append(recentFills, map[string]interface{}{
				"symbol":    f.Symbol,
				"qty":       f.Qty,
				"price":     f.Price,
				"filled_at": o.FilledAt.AsTime().Format(time.RFC3339Nano),
			})
		}
	}

	// --- Build position entries with symbol-level provenance ---
	baselineSymbols := make(map[string]bool, len(seedLots))
	for sym := range seedLots {
		baselineSymbols[sym] = true
	}

	mode, err := s.storedAccountMode(ctx, accountID)
	if err != nil {
		return err
	}
	tradingMode := mode.String()
	posEntries := make([]interface{}, 0, len(result.Positions))
	for sym, lot := range result.Positions {
		avgCost := 0.0
		if lot.Qty != 0 {
			avgCost = lot.CostBasis / lot.Qty
		}
		entry := map[string]interface{}{
			"symbol":   sym,
			"qty":      lot.Qty,
			"avg_cost": avgCost,
			// Offline positions carry no broker mark-to-market — portfolio enriches from mid-quotes.
			"current_price":   0.0,
			"market_value":    0.0,
			"unrealized_pl":   0.0,
			"unrealized_plpc": 0.0,
			"day_pnl":         0.0,
			"day_pnl_pct":     0.0,
		}
		// Symbol-level provenance: in baseline + post-T0 fill → MIXED; in baseline only → BASELINE;
		// post-T0 fills only (or no baseline) → ORDERS.
		if hasBaseline {
			inBaseline := baselineSymbols[sym]
			hasPostT0 := postT0Symbols[sym]
			switch {
			case inBaseline && hasPostT0:
				entry["source"] = int32(portfoliov1.PositionSource_POSITION_SOURCE_MIXED)
				entry["as_of"] = asOf.Format(time.RFC3339Nano)
			case inBaseline:
				entry["source"] = int32(portfoliov1.PositionSource_POSITION_SOURCE_BASELINE)
				entry["as_of"] = asOf.Format(time.RFC3339Nano)
			default:
				entry["source"] = int32(portfoliov1.PositionSource_POSITION_SOURCE_ORDERS)
			}
		} else {
			entry["source"] = int32(portfoliov1.PositionSource_POSITION_SOURCE_ORDERS)
		}
		posEntries = append(posEntries, entry)
	}
	// Emit account.positions.synced ONLY (never order.filled) — the disjointness invariant that keeps
	// portfolio from double-folding. Run on the inbound request ctx for header propagation.
	if err := s.appendLedgerEvent(ctx, "account.positions.synced", fmt.Sprintf("account:%s", accountID), userID, "", map[string]interface{}{
		"account_id":          accountID,
		"user_id":             userID,
		"trading_mode":        tradingMode,
		"positions":           posEntries,
		"realized_pnl":        result.Realized,
		"fees_since_snapshot": feesSince,
		"realized_carried":    hdr.RealizedCarried,
		"fees_carried":        hdr.FeesCarried,
		"recent_fills":        recentFills,
	}); err != nil {
		return fmt.Errorf("emit account.positions.synced: %w", err)
	}
	return nil
}

// offlineRecentFillsWindow bounds the payload's recent_fills; it must cover the longest NYSE closure
// gap so portfolio can always find the fills of the previous session (design §10).
const offlineRecentFillsWindow = 10 * 24 * time.Hour

// offlineSnapshotCarry folds the confirmed fills in (pred.AsOf, asOf] onto pred's lots and carry; with
// no pred it folds every fill up to asOf (an unknown filled_at counts as before).
func (s *TradingService) offlineSnapshotCarry(ctx context.Context, accountID string) repository.CarryFunc {
	return func(pred *repository.SnapshotHeader, asOf time.Time) (float64, float64, error) {
		confirmed, err := s.baselineStore.ListConfirmedOfflineOrdersByAccount(ctx, accountID)
		if err != nil {
			return 0, 0, fmt.Errorf("load confirmed orders: %w", err)
		}
		var window []*tradingv1.Order
		fees := 0.0
		for _, o := range confirmed {
			if o.FilledAt == nil {
				if pred != nil {
					continue
				}
			} else if t := o.FilledAt.AsTime(); t.After(asOf) || (pred != nil && !t.After(pred.AsOf)) {
				continue
			}
			window = append(window, o)
			fees += o.GetFees()
		}
		if pred == nil {
			return pnl.Fold(offlineFillsFromOrders(window)).Realized, fees, nil
		}
		return pred.RealizedCarried + pnl.FoldFrom(pred.Lots, offlineFillsFromOrders(window)).Realized, pred.FeesCarried + fees, nil
	}
}

// SnapshotOfflinePositions records brokerage-statement holdings as an effective-dated opening baseline
// for an OFFLINE account (broker accounts are rejected). Per-row validation is fault-tolerant: invalid
// rows are rejected individually, valid rows commit, and the response lists both.
func (s *TradingService) SnapshotOfflinePositions(ctx context.Context, req *tradingv1.SnapshotOfflinePositionsRequest) (*tradingv1.SnapshotOfflinePositionsResponse, error) {
	userID := req.UserId //nolint:staticcheck // SA1019: handler-injected from x-user-id; body value overwritten
	if req.AccountId == "" {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "account_id is required")
	}
	if userID == "" {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "user_id is required")
	}
	if req.ClientSnapshotId == "" {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "client_snapshot_id is required")
	}
	if req.AsOf == nil {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "as_of is required")
	}

	// Offline-only gate.
	rec, err := s.accountRepo.GetBrokerAccount(ctx, req.AccountId)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.NotFound, "account %q not found: %v", req.AccountId, err)
	}
	// Ownership gate: userID is the handler-injected caller (trusted x-user-id header, which overwrites
	// any client-supplied body value), so only the account's owner may snapshot it.
	// Checked before the offline-type gate so a non-owner cannot probe account existence or type.
	if rec.UserID != userID {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, "account %q does not belong to caller", req.AccountId)
	}
	if err := s.requireLiveTrading(!rec.IsPaper); err != nil {
		return nil, err
	}
	if rec.BrokerType != int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition, "snapshots apply to OFFLINE accounts only")
	}

	// Per-row validation (fault-tolerant).
	var (
		validRows []repository.BaselineRow
		rejected  []*tradingv1.RejectedBaselineRow
	)
	for i, pos := range req.Positions {
		switch {
		case pos.Symbol == "":
			rejected = append(rejected, &tradingv1.RejectedBaselineRow{
				RowIndex: int32(i), Reason: "empty symbol",
			})
		case !isFinite(pos.Qty):
			rejected = append(rejected, &tradingv1.RejectedBaselineRow{
				RowIndex: int32(i), Reason: fmt.Sprintf("non-finite qty for %s", pos.Symbol),
			})
		case !isFinite(pos.AvgCostPerShare):
			rejected = append(rejected, &tradingv1.RejectedBaselineRow{
				RowIndex: int32(i), Reason: fmt.Sprintf("non-finite avg_cost_per_share for %s", pos.Symbol),
			})
		case pos.AvgCostPerShare < 0:
			rejected = append(rejected, &tradingv1.RejectedBaselineRow{
				RowIndex: int32(i), Reason: fmt.Sprintf("negative avg_cost_per_share for %s", pos.Symbol),
			})
		default:
			// qty == 0 is valid (flatten — commits, dropped later by EffectiveBaselineByAccount).
			validRows = append(validRows, repository.BaselineRow{
				Symbol:          pos.Symbol,
				Qty:             pos.Qty,
				AvgCostPerShare: pos.AvgCostPerShare,
			})
		}
	}

	asOf := req.AsOf.AsTime()

	// A non-empty list whose rows were all rejected changes nothing (an empty list is a full flatten).
	if len(req.Positions) > 0 && len(validRows) == 0 {
		return &tradingv1.SnapshotOfflinePositionsResponse{AccountId: req.AccountId, Rejected: rejected}, nil
	}

	// Warn if there are unconfirmed NEW offline orders (their fills are excluded until confirmed).
	var warnings []string
	hasNew, warnErr := s.baselineStore.HasUnconfirmedOfflineOrders(ctx, req.AccountId)
	if warnErr != nil {
		slog.WarnContext(ctx, "SnapshotOfflinePositions: failed to check for unconfirmed orders",
			"account_id", req.AccountId, "error", warnErr)
	} else if hasNew {
		warnings = append(warnings, "account has unconfirmed NEW offline orders; their fills are excluded from the position fold until confirmed")
	}

	// Serialize persist→audit→recompute→emit under the per-account lock.
	lock := s.confirmLock(req.AccountId)
	lock.Lock()
	defer lock.Unlock()

	if err := s.baselineStore.UpsertBaselineSnapshot(ctx, req.AccountId, req.ClientSnapshotId, asOf, validRows, s.offlineSnapshotCarry(ctx, req.AccountId)); err != nil {
		if errors.Is(err, repository.ErrSnapshotAsOfConflict) {
			return nil, grpcstatus.Errorf(codes.FailedPrecondition, "cannot change as_of of a snapshot that is not the latest")
		}
		return nil, grpcstatus.Errorf(codes.Internal, "persist baseline: %v", err)
	}

	// Audit event: account.positions.baseline_set.
	baselinePayload := make([]interface{}, 0, len(validRows))
	for _, r := range validRows {
		baselinePayload = append(baselinePayload, map[string]interface{}{
			"symbol":             r.Symbol,
			"qty":                r.Qty,
			"avg_cost_per_share": r.AvgCostPerShare,
		})
	}
	s.emitLedgerEvent(ctx, "account.positions.baseline_set", fmt.Sprintf("account:%s", req.AccountId), userID, map[string]interface{}{
		"account_id":         req.AccountId,
		"user_id":            userID,
		"client_snapshot_id": req.ClientSnapshotId,
		"as_of":              asOf.Format(time.RFC3339Nano),
		"positions":          baselinePayload,
	})

	recomputeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), offlineRecomputeTimeout)
	defer cancel()
	if err := s.recomputeAndEmitOfflinePositions(recomputeCtx, req.AccountId, userID); err != nil {
		slog.WarnContext(ctx, "SnapshotOfflinePositions: recompute failed after baseline persist",
			"account_id", req.AccountId, "error", err)
		warnings = append(warnings, "positions not published; re-snapshot to retry")
	}

	return &tradingv1.SnapshotOfflinePositionsResponse{
		AccountId:      req.AccountId,
		CommittedCount: int32(len(validRows)),
		Rejected:       rejected,
		Warnings:       warnings,
	}, nil
}

// CancelOrder is deliberately NOT gated by platform.trading_state or the per-account halt —
// cancellation is the operator's manual de-risk tool and must work even when trading is halted.
func (s *TradingService) CancelOrder(ctx context.Context, req *tradingv1.CancelOrderRequest) (*tradingv1.CancelOrderResponse, error) {
	s.mu.Lock()
	order, ok := s.orders[req.OrderId]
	s.mu.Unlock()
	if !ok {
		var err error
		order, err = s.repo.GetOrder(ctx, req.OrderId)
		if err != nil || order == nil {
			return nil, fmt.Errorf("order %s not found", req.OrderId)
		}
		s.reloaded.Store(order.OrderId, true)
		s.mu.Lock()
		s.orders[order.OrderId] = order
		s.mu.Unlock()
	}

	// Ownership gate: only the order's owner (trusted x-user-id header) may cancel it. Fail-closed —
	// an empty caller owns nothing. Checked before the offline-type gate so a non-owner cannot probe.
	if callerID := middleware.FromContext(ctx).UserID; callerID == "" || order.UserId != callerID {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, "order %q does not belong to caller", req.OrderId)
	}

	// An offline order never reaches a broker, so CancelOrder must reject it (it's un-placed via
	// ConfirmOrder, not a broker cancel). Keyed on the persisted order.BrokerType, not an empty
	// broker_order_id — a broker order awaiting its broker_order_id also has an empty one and stays cancelable.
	if order.BrokerType == commonv1.BrokerType_BROKER_TYPE_OFFLINE {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition,
			"offline order %s is managed via ConfirmOrder, not broker cancel", req.OrderId)
	}
	// Must stay above the intent insert and every CANCELED write, the fail-open one included.
	if err := s.requireLiveTrading(s.orderIsLive(order)); err != nil {
		return nil, err
	}

	// Must stay above the intent insert: a cancel refused for a mode mismatch leaves no intent row.
	if order.BrokerOrderId != "" && order.AccountId == "" {
		if _, sole, rErr := s.resolveAccount(""); rErr == nil && sole.mode() != order.TradingMode {
			return nil, orderModeMismatch(order, sole)
		}
	}

	// Both must stay above the intent insert: a cancel refused here can be sent again.
	if err := s.requireConnection(ctx, order); err != nil {
		return nil, err
	}
	order, err := s.linkBeforeCancel(ctx, order)
	if err != nil {
		return nil, err
	}

	// Dedup insert: server-derived intent ID (a content-identical cancel on the same order collapses).
	intentID, requestHashHex, err := deriveReplaceCancelIntentID(req)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "derive order intent: %v", err)
	}
	prevIntent := order.IntentState
	ok2, err := s.orderIntentRepo.InsertIntent(ctx, &repository.OrderIntentRecord{
		IntentID: intentID, OrderID: req.OrderId, RequestHash: requestHashHex,
		BrokerAccountID: order.AccountId,
	})
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "insert order intent: %v", err)
	}
	if !ok2 {
		existing, getErr := s.orderIntentRepo.GetIntentByID(ctx, intentID)
		if getErr != nil || existing == nil {
			return nil, grpcstatus.Errorf(codes.Internal, "load existing order intent: %v", getErr)
		}
		action, isStale := classifyIntentLookup(existing, requestHashHex, time.Now(), staleThreshold(s.cfgW))
		switch action {
		case intentActionRejectHashMismatch:
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"cancel on order %s was already attempted with different content", req.OrderId)
		case intentActionReturnStored:
			stored, err := s.storedOrder(ctx, existing)
			if err != nil {
				return nil, err
			}
			return &tradingv1.CancelOrderResponse{Success: stored.Status == tradingv1.OrderStatus_ORDER_STATUS_CANCELED, Order: stored}, nil
		case intentActionRejectUnknown:
			// Only a cancel may repeat an unknown outcome: it names one broker order and can only end it.
			if err := s.reopenIntent(ctx, existing, req.OrderId); err != nil {
				return nil, err
			}
			prevIntent = tradingv1.IntentState_INTENT_STATE_COMPLETED
		default: // intentActionRejectPending
			if isStale {
				s.reclaimStaleIntent(ctx, intentID, existing.UpdatedAt, existing.UpdatedAt.Add(staleThreshold(s.cfgW)), "reactive_cancel", order.UserId)
			}
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"cancel on order %s is still pending", req.OrderId)
		}
	}
	order = s.updateOrder(order, func(o *tradingv1.Order) { o.IntentState = tradingv1.IntentState_INTENT_STATE_PENDING })

	// Only a cancel the broker confirmed, an order it reports canceled or does not have, or an account
	// that is gone may reach the CANCELED write below: only a confirmed cancel is followed to its end.
	finalIntentState := repository.IntentStateCompleted
	var resolvedEntry brokerPoolEntry
	var haveEntry, confirmed bool
	if order.BrokerOrderId != "" {
		entry, resolveErr := s.resolveOrderAccount(order)
		if resolveErr != nil {
			slog.WarnContext(ctx, "cancel: could not resolve broker account", "order_id", req.OrderId, "account_id", order.AccountId, "error", resolveErr)
			// A broker-call failure can't assert CONFIRMED — the cancel intent goes to UNKNOWN.
			finalIntentState = repository.IntentStateUnknown
		} else {
			resolvedEntry, haveEntry = entry, true
			if err := entry.client.CancelOrder(ctx, order.BrokerOrderId); errors.Is(err, broker.ErrRateLimited) {
				return nil, s.refuseRateLimitedMutation(ctx, "cancel", order, intentID, prevIntent, err)
			} else if err != nil {
				if resp, done, rErr := s.reconcileFailedCancel(ctx, order, entry, intentID, prevIntent, err); done {
					return resp, rErr
				}
			} else {
				confirmed = true
			}
		}
	}

	// The CANCELED write and the intent finalize come before the leg cancels, so one intent covers
	// exactly one broker mutation and never ages past the staleness threshold behind a slow leg.
	alreadyCanceled, alreadyFilled := false, false
	order = s.updateOrder(order, func(o *tradingv1.Order) {
		alreadyCanceled = o.Status == tradingv1.OrderStatus_ORDER_STATUS_CANCELED
		// The fill poller may have recorded the complete fill while the cancel was on its way.
		if alreadyFilled = o.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED; !alreadyFilled {
			o.Status = tradingv1.OrderStatus_ORDER_STATUS_CANCELED
		}
		o.UpdatedAt = timestamppb.New(time.Now())
		if finalIntentState == repository.IntentStateUnknown {
			o.IntentState = tradingv1.IntentState_INTENT_STATE_UNKNOWN
		} else {
			o.IntentState = tradingv1.IntentState_INTENT_STATE_COMPLETED
		}
	})

	s.persistOrderBestEffort(ctx, order, "cancel_final")
	s.finalizeCancelIntent(ctx, intentID, order, finalIntentState)
	if alreadyFilled {
		s.broadcastOrder(order)
		return &tradingv1.CancelOrderResponse{Success: false, Order: order}, nil // its legs protect the position
	}

	// Bracket-leg cancellation on close: best-effort — log failures, never block the close.
	// Cancelling an already-filled leg is a broker no-op.
	if haveEntry {
		if bracket, bErr := s.bracketRepo.GetBracketByOrderID(ctx, req.OrderId); bErr != nil {
			slog.WarnContext(ctx, "cancel: bracket lookup failed", "order_id", req.OrderId, "error", bErr)
		} else if bracket != nil && bracket.Status == bracketStatusActive {
			if bracket.StopLegOrderID != "" {
				legCtx, cancelLeg := s.alpacaCallContext(ctx, resolvedEntry)
				err := resolvedEntry.client.CancelOrder(legCtx, bracket.StopLegOrderID)
				cancelLeg()
				if err != nil {
					slog.WarnContext(ctx, "cancel: bracket stop leg cancel failed", "order_id", req.OrderId, "leg_id", bracket.StopLegOrderID, "error", err)
				}
			}
			if bracket.TakeProfitLegOrderID != "" {
				legCtx, cancelLeg := s.alpacaCallContext(ctx, resolvedEntry)
				err := resolvedEntry.client.CancelOrder(legCtx, bracket.TakeProfitLegOrderID)
				cancelLeg()
				if err != nil {
					slog.WarnContext(ctx, "cancel: bracket take-profit leg cancel failed", "order_id", req.OrderId, "leg_id", bracket.TakeProfitLegOrderID, "error", err)
				}
			}
			if uErr := s.bracketRepo.UpdateBracketStatus(ctx, bracket.ID, bracketStatusCanceled, bracket.StopLegOrderID, bracket.TakeProfitLegOrderID, ""); uErr != nil {
				slog.WarnContext(ctx, "cancel: update bracket status failed", "order_id", req.OrderId, "error", uErr)
			}
			go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.bracket_updated", req.OrderId, order.UserId, bracketUpdatedPayload(order, "", ""))
		}
	}

	// Must come after the leg cancels: a bracket opened for a late fill must not be canceled above.
	if confirmed {
		s.followCancel(order, s.clock())
	}
	if !alreadyCanceled {
		if haveEntry {
			s.alertPartFillWithoutStop(ctx, order, resolvedEntry)
		}
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.canceled", req.OrderId, order.UserId, map[string]interface{}{
			"order_id": req.OrderId, "user_id": middleware.FromContext(ctx).UserID,
		})
	}
	s.broadcastOrder(order)

	return &tradingv1.CancelOrderResponse{Success: true, Order: order}, nil
}

// requireConnection refuses the cancel of an order whose account is still registered but not in the pool,
// e.g. when its keys failed to load: the order may work at the broker. A removed account passes, and so
// does an order waiting for approval, which was never sent.
func (s *TradingService) requireConnection(ctx context.Context, order *tradingv1.Order) error {
	if order.AccountId == "" || order.Status == tradingv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL || s.accountRepo == nil {
		return nil
	}
	if _, _, err := s.resolveAccount(order.AccountId); err == nil {
		return nil
	}
	rec, err := s.accountRepo.GetBrokerAccount(ctx, order.AccountId)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return grpcstatus.Errorf(codes.Unavailable, "order %s was not canceled: its account could not be read (%v); cancel again", order.OrderId, err)
	case rec.IsActive:
		return grpcstatus.Errorf(codes.FailedPrecondition,
			"order %s was not canceled: its account is not connected; update the account's credentials, or cancel the order at the broker", order.OrderId)
	}
	return nil
}

// linkBrokerOrder gives a working order whose broker answer was lost its broker order id. Status and fills
// are left to the fill poller, or a fill would be recorded twice.
func (s *TradingService) linkBrokerOrder(ctx context.Context, order *tradingv1.Order, brokerOrderID string) (_ *tradingv1.Order, linked bool) {
	order = s.updateOrder(order, func(o *tradingv1.Order) {
		if o.BrokerOrderId != "" || o.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
			return
		}
		linked = true
		o.BrokerOrderId = brokerOrderID
		o.IntentState = tradingv1.IntentState_INTENT_STATE_COMPLETED
		o.UpdatedAt = timestamppb.New(time.Now())
	})
	if linked {
		slog.InfoContext(ctx, "order linked to its broker order", "order_id", order.OrderId, "broker_order_id", brokerOrderID)
		s.broadcastOrder(order)
	}
	return order, linked
}

// linkBeforeCancel asks the broker for an order whose placement answer was lost, so that the cancel reaches
// it. An error means the order may be at the broker: it must not be marked canceled here.
func (s *TradingService) linkBeforeCancel(ctx context.Context, order *tradingv1.Order) (*tradingv1.Order, error) {
	if order.BrokerOrderId != "" || order.ClientOrderId == "" || order.Status != tradingv1.OrderStatus_ORDER_STATUS_NEW {
		return order, nil
	}
	entry, err := s.resolveOrderAccount(order)
	if err != nil {
		return order, nil // the account is gone: only the local cancel is left
	}
	finder, ok := entry.client.(broker.ClientOrderFinder)
	if !ok {
		return order, nil
	}
	// Must be read before the broker: "not found" proves nothing about a placement still under way then.
	placement, err := s.orderIntentRepo.GetIntentByID(ctx, order.ClientOrderId)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "load placement intent of order %s: %v", order.OrderId, err)
	}
	readCtx, cancelRead := s.alpacaCallContext(ctx, entry)
	defer cancelRead()
	brokerOrder, err := finder.GetOrderByClientOrderID(readCtx, broker.DeriveBrokerClientOrderID(order.ClientOrderId))
	switch {
	case err == nil:
		order, _ = s.linkBrokerOrder(ctx, order, brokerOrder.BrokerOrderID)
		return order, nil
	case !errors.Is(err, broker.ErrOrderNotFound):
		slog.WarnContext(ctx, "cancel: unlinked order could not be read at the broker", "order_id", order.OrderId, "error", err)
		return nil, grpcstatus.Errorf(codes.Unavailable,
			"order %s was not canceled: the broker's answer to it was lost and it could not be read there (%v); cancel again", order.OrderId, err)
	case placement != nil && placement.State == repository.IntentStatePending:
		return nil, grpcstatus.Errorf(codes.FailedPrecondition,
			"order %s was not canceled: it is still being sent to the broker; cancel again in a minute", order.OrderId)
	}
	return order, nil
}

// reconcileFailedCancel resolves a cancel the broker did not confirm from the broker's own order state.
// done=false means the order is canceled there, or the broker does not have it: the CANCELED path proceeds.
func (s *TradingService) reconcileFailedCancel(ctx context.Context, order *tradingv1.Order, entry brokerPoolEntry, intentID string, prevIntent tradingv1.IntentState, cause error) (*tradingv1.CancelOrderResponse, bool, error) {
	// Bounded on every broker, IBKR included: a cancel that outlives its intent row races its own repeat.
	readCtx, cancelRead := context.WithTimeout(ctx, brokerCallTimeout(s.cfgW))
	defer cancelRead()
	order, brokerOrder, err := s.readBrokerOrder(readCtx, order, entry)
	if errors.Is(err, broker.ErrOrderNotFound) {
		slog.WarnContext(ctx, "cancel: the broker does not have the order", "order_id", order.OrderId, "broker_order_id", order.BrokerOrderId, "error", cause)
		return nil, false, nil
	}
	if err != nil {
		slog.WarnContext(ctx, "cancel: not confirmed and broker re-read failed", "order_id", order.OrderId, "broker_order_id", order.BrokerOrderId, "error", errors.Join(cause, err))
		if errors.Is(cause, broker.ErrOrderNotCancelable) {
			order = s.updateOrder(order, func(o *tradingv1.Order) { o.IntentState = tradingv1.IntentState_INTENT_STATE_UNKNOWN })
			s.finalizeCancelIntent(ctx, intentID, order, repository.IntentStateUnknown)
			return nil, true, grpcstatus.Errorf(codes.Unavailable,
				"order %s is already terminal at the broker and its status could not be read; the fill poller will reconcile it", order.OrderId)
		}
		if released, relErr := s.releaseMutationIntent(ctx, order, intentID, prevIntent); !released {
			slog.WarnContext(ctx, "cancel: intent not released", "order_id", order.OrderId, "intent_id", intentID, "error", relErr)
		}
		return nil, true, grpcstatus.Errorf(codes.Unavailable,
			"order %s: the broker did not confirm the cancel (%v) and the order could not be read; it may still work, cancel again", order.OrderId, cause)
	}
	brokerOrder.Status = brokerStatusWord(brokerOrder.Status)
	if alpacaStatusToProto(brokerOrder.Status) == tradingv1.OrderStatus_ORDER_STATUS_CANCELED {
		s.recordFillBeforeEnd(ctx, order, entry, brokerOrder) // the caller writes CANCELED
		return nil, false, nil
	}
	// Must stay above the finished-status branch: a replaced order is never stored as "not canceled".
	if brokerOrder.Status == "replaced" {
		order = s.linkReplacedOrder(readCtx, order, entry, brokerOrder.ReplacedBy)
	}
	if brokerOrder.Status == "replaced" || !finishedBrokerStatus(brokerOrder.Status) {
		// A partial fill read here is recorded; the order still works, so the cancel stays retryable.
		if brokerOrder.Status == "partially_filled" {
			order = s.applyBrokerOrderStatus(ctx, order, entry, brokerOrder)
		}
		slog.WarnContext(ctx, "cancel: broker did not cancel a working or replaced order", "order_id", order.OrderId,
			"broker_order_id", order.BrokerOrderId, "broker_status", brokerOrder.Status, "error", cause)
		if released, relErr := s.releaseMutationIntent(ctx, order, intentID, prevIntent); !released {
			slog.WarnContext(ctx, "cancel: intent not released", "order_id", order.OrderId, "intent_id", intentID, "error", relErr)
			return nil, true, grpcstatus.Errorf(codes.Unavailable,
				"cancel on order %s was refused by the broker and its cancel intent could not be released; verify with the broker before retrying", order.OrderId)
		}
		return nil, true, grpcstatus.Errorf(codes.Unavailable,
			"order %s: the order is still working or was changed at the broker; cancel again", order.OrderId)
	}
	slog.WarnContext(ctx, "cancel: order already terminal at broker, adopting broker status", "order_id", order.OrderId, "broker_status", brokerOrder.Status)
	order = s.applyBrokerOrderStatus(ctx, order, entry, brokerOrder)
	order = s.updateOrder(order, func(o *tradingv1.Order) { o.IntentState = tradingv1.IntentState_INTENT_STATE_COMPLETED })
	s.finalizeCancelIntent(ctx, intentID, order, repository.IntentStateCompleted)
	return &tradingv1.CancelOrderResponse{Success: false, Order: order}, true, nil
}

// linkReplacedOrder points the order at the broker order that replaced it (an edit made at the
// broker, or one whose answer was lost). A failed read, or an id that moved meanwhile, adopts nothing.
func (s *TradingService) linkReplacedOrder(ctx context.Context, order *tradingv1.Order, entry brokerPoolEntry, successorID string) *tradingv1.Order {
	if successorID == "" {
		return order
	}
	successor, err := entry.client.GetOrder(ctx, successorID)
	if err != nil {
		slog.WarnContext(ctx, "cancel: replaced order's successor could not be read", "order_id", order.OrderId, "successor_id", successorID, "error", err)
		return order
	}
	order, _ = s.followBrokerOrder(ctx, order, successor, "cancel_link")
	return order
}

// followBrokerOrder makes to the broker order that order follows, with its quantity and prices. It reports
// false and changes nothing when the order was linked to another broker order meanwhile.
func (s *TradingService) followBrokerOrder(ctx context.Context, order *tradingv1.Order, to *broker.BrokerOrder, path string) (*tradingv1.Order, bool) {
	readID, linked := order.BrokerOrderId, false
	order = s.updateOrder(order, func(o *tradingv1.Order) {
		if o.BrokerOrderId != readID {
			return
		}
		linked = true
		o.BrokerOrderId = to.BrokerOrderID
		if to.Qty != 0 {
			o.Qty = to.Qty
		}
		if to.LimitPrice != 0 {
			o.LimitPrice = to.LimitPrice
		}
		stopType := o.OrderType == tradingv1.OrderType_ORDER_TYPE_STOP || o.OrderType == tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT
		if stopType && to.StopPrice != 0 {
			o.StopPrice = to.StopPrice
		}
		o.UpdatedAt = timestamppb.New(time.Now())
	})
	if linked {
		s.persistOrderBestEffort(ctx, order, path)
		s.broadcastOrder(order)
	}
	return order, linked
}

// readBrokerOrder reads an order's state at the broker. A rejected replacement never took effect, so the
// order goes back to its original and the original's state is returned, unless the original is gone too.
func (s *TradingService) readBrokerOrder(ctx context.Context, order *tradingv1.Order, entry brokerPoolEntry) (*tradingv1.Order, *broker.BrokerOrder, error) {
	read, err := entry.client.GetOrder(ctx, order.BrokerOrderId)
	if err != nil || read.Status != "rejected" || read.Replaces == "" {
		return order, read, err
	}
	original, err := entry.client.GetOrder(ctx, read.Replaces)
	if errors.Is(err, broker.ErrOrderNotFound) {
		return order, read, nil
	}
	if err == nil && original.Status == "replaced" {
		if original.FilledQty > read.FilledQty {
			read.FilledQty, read.FilledAvgPrice = original.FilledQty, original.FilledAvgPrice
		}
		return order, read, nil
	}
	if err != nil {
		return order, nil, fmt.Errorf("read %s, which the rejected order %s was to replace: %w", read.Replaces, order.BrokerOrderId, err)
	}
	if original.Status == "pending_replace" {
		return order, nil, fmt.Errorf("order %s is still pending_replace after its replacement %s was rejected", read.Replaces, order.BrokerOrderId)
	}
	rejectedID := order.BrokerOrderId
	order, linked := s.followBrokerOrder(ctx, order, original, "replace_rejected")
	if !linked {
		return order, nil, fmt.Errorf("order moved from %s to %s while it was read", rejectedID, order.BrokerOrderId)
	}
	slog.WarnContext(ctx, "broker rejected the replacement of an order; following the original again", "order_id", order.OrderId,
		"broker_order_id", order.BrokerOrderId, "rejected_broker_order_id", rejectedID, "broker_status", original.Status)
	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.replace_rejected", order.OrderId, order.UserId, map[string]interface{}{
		"order_id": order.OrderId, "broker_order_id": order.BrokerOrderId, "rejected_broker_order_id": rejectedID,
		"user_id": order.UserId, "account_id": order.AccountId, "symbol": order.Symbol, "trading_mode": order.TradingMode.String(),
	})
	inForce := fmt.Sprintf("quantity %g", order.Qty)
	if order.LimitPrice != 0 {
		inForce += fmt.Sprintf(", limit %g", order.LimitPrice)
	}
	if order.StopPrice != 0 {
		inForce += fmt.Sprintf(", stop %g", order.StopPrice)
	}
	go s.emitOrderAlert(context.WithoutCancel(ctx), alertKindReplace, order, "Order change rejected",
		"The broker rejected the change of this order. In force: "+inForce+". A changed time in force did not take effect either.")
	return order, original, nil
}

// alpacaCallContext bounds one broker call by broker.timeout_ms on every non-IBKR account. The test is
// != IBKR, mirroring the client dispatch, so an UNSPECIFIED-type account's Alpaca client is bounded too.
func (s *TradingService) alpacaCallContext(ctx context.Context, entry brokerPoolEntry) (context.Context, context.CancelFunc) {
	if commonv1.BrokerType(entry.brokerType) == commonv1.BrokerType_BROKER_TYPE_IBKR {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, brokerCallTimeout(s.cfgW))
}

// refuseRateLimitedMutation undoes a cancel/replace the broker definitely did not process: it must run
// before any local order-state write, and it releases the dedup row so an identical retry really retries.
func (s *TradingService) refuseRateLimitedMutation(ctx context.Context, op string, order *tradingv1.Order, intentID string, prevIntent tradingv1.IntentState, cause error) error {
	released, relErr := s.releaseMutationIntent(ctx, order, intentID, prevIntent)
	slog.WarnContext(ctx, "broker rate limit refused order mutation", "op", op, "order_id", order.OrderId,
		"broker_order_id", order.BrokerOrderId, "intent_id", intentID, "released", released, "error", errors.Join(cause, relErr))
	if released {
		return grpcstatus.Errorf(codes.Unavailable,
			"%s on order %s was refused by the broker rate limit; the order is unchanged", op, order.OrderId)
	}
	return grpcstatus.Errorf(codes.Unavailable,
		"%s on order %s was refused by the broker rate limit and its %s intent could not be released; verify with the broker before retrying", op, order.OrderId, op)
}

// releaseMutationIntent deletes the dedup row of a mutation the broker did not process and restores
// the order's intent state; released=false (row already reclaimed, or an error) leaves it UNKNOWN.
func (s *TradingService) releaseMutationIntent(ctx context.Context, order *tradingv1.Order, intentID string, prevIntent tradingv1.IntentState) (bool, error) {
	released, err := s.orderIntentRepo.ReleasePendingIntent(context.WithoutCancel(ctx), intentID)
	released = released && err == nil
	state := tradingv1.IntentState_INTENT_STATE_UNKNOWN
	if released {
		state = prevIntent
	}
	s.updateOrder(order, func(o *tradingv1.Order) { o.IntentState = state })
	return released, err
}

func (s *TradingService) finalizeCancelIntent(ctx context.Context, intentID string, order *tradingv1.Order, state int16) {
	marshaled, err := protojson.Marshal(order)
	if err != nil {
		return
	}
	if fErr := s.orderIntentRepo.FinalizeIntent(context.WithoutCancel(ctx), intentID, order.OrderId, state, marshaled); fErr != nil {
		slog.WarnContext(ctx, "finalize cancel intent failed", "intent_id", intentID, "error", fErr)
	}
}

// ReplaceOrder modifies a working order's qty/price/TIF. Broker-agnostic: resolveAccount routes
// by the order's broker_type. Only NEW / PARTIALLY_FILLED orders may be replaced.
func (s *TradingService) ReplaceOrder(ctx context.Context, req *tradingv1.ReplaceOrderRequest) (*tradingv1.Order, error) {
	s.mu.Lock()
	order, ok := s.orders[req.OrderId]
	s.mu.Unlock()
	if !ok {
		var err error
		order, err = s.repo.GetOrder(ctx, req.OrderId)
		if err != nil || order == nil {
			return nil, grpcstatus.Errorf(codes.NotFound, "order %s not found", req.OrderId)
		}
		s.reloaded.Store(order.OrderId, true)
		s.mu.Lock()
		s.orders[order.OrderId] = order
		s.mu.Unlock()
	}

	// Ownership gate: only the order's owner (trusted x-user-id header) may replace it. Fail-closed —
	// an empty caller owns nothing.
	if callerID := middleware.FromContext(ctx).UserID; callerID == "" || order.UserId != callerID {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, "order %q does not belong to caller", req.OrderId)
	}
	if live := s.orderIsLive(order); live {
		if err := middleware.RequireTradingScope(ctx); err != nil {
			return nil, err
		}
		if err := s.requireLiveTrading(live); err != nil {
			return nil, err
		}
	}

	// Fill-state gate: only NEW / PARTIALLY_FILLED may be replaced. req.Qty is passed straight
	// through; each broker interprets it as the new total per its adapter.
	switch order.Status {
	case tradingv1.OrderStatus_ORDER_STATUS_NEW, tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED:
		// replaceable
	default:
		return nil, grpcstatus.Errorf(codes.FailedPrecondition,
			"order %s is not replaceable in status %s", req.OrderId, order.Status)
	}

	// Persisted per-account automated halt gate — identical to PlaceOrder's, no reduce-only
	// carve-out. Placed ahead of the trading_state gate (order.AccountId is already known).
	if s.isAccountHalted(order.AccountId) {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition, "account is halted: %s", s.haltReason(order.AccountId))
	}
	if err := s.brokerUnreachableErr(order.AccountId); err != nil {
		return nil, err
	}

	// platform.trading_state gate: HALTED blocks outright; REDUCE_ONLY blocks only size-increasing replaces.
	if err := s.checkTradingStateForReplace(order, req); err != nil {
		return nil, err
	}

	if order.BrokerOrderId == "" {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition,
			"order %s has no broker order id yet; cannot replace", req.OrderId)
	}

	entry, err := s.resolveOrderAccount(order)
	if err != nil {
		return nil, err
	}

	// Must stay above the intent claim: a refused time-in-force must leave no intent row (TRADING-7).
	// Only the changed fields are sent to the broker (zero/empty/nil = leave unchanged).
	brokerReq := broker.OrderRequest{
		Qty:        req.Qty,
		LimitPrice: req.LimitPrice,
		StopPrice:  req.StopPrice,
		Trail:      req.Trail,
	}
	if req.TimeInForce != nil {
		if err := validateTIF(*req.TimeInForce, commonv1.BrokerType(entry.brokerType)); err != nil {
			return nil, err
		}
		brokerReq.TimeInForce = tifToWireString(*req.TimeInForce)
	}

	// Must stay above the intent claim. An edit of these orders gets a new broker order that Alpaca
	// can reject after the original is gone, so they are refused on every non-IBKR account.
	if commonv1.BrokerType(entry.brokerType) != commonv1.BrokerType_BROKER_TYPE_IBKR {
		entryType := order.OrderType == tradingv1.OrderType_ORDER_TYPE_MARKET || order.OrderType == tradingv1.OrderType_ORDER_TYPE_LIMIT
		switch {
		case order.Status == tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED:
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"order %s is partly filled and cannot be edited at Alpaca; cancel it and place a new order", req.OrderId)
		case entryType && order.StopPrice > 0:
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"order %s carries a stop price and cannot be edited at Alpaca; cancel it and place a new order", req.OrderId)
		}
	}

	// Dedup insert: server-derived intent ID (a content-identical replace on the same order collapses).
	intentID, requestHashHex, err := deriveReplaceCancelIntentID(req)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "derive order intent: %v", err)
	}
	ownsIntent := true
	ok2, err := s.orderIntentRepo.InsertIntent(ctx, &repository.OrderIntentRecord{
		IntentID: intentID, OrderID: req.OrderId, RequestHash: requestHashHex,
		BrokerAccountID: order.AccountId,
	})
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "insert order intent: %v", err)
	}
	if !ok2 {
		existing, getErr := s.orderIntentRepo.GetIntentByID(ctx, intentID)
		if getErr != nil || existing == nil {
			return nil, grpcstatus.Errorf(codes.Internal, "load existing order intent: %v", getErr)
		}
		action, isStale := classifyIntentLookup(existing, requestHashHex, time.Now(), staleThreshold(s.cfgW))
		switch action {
		case intentActionRejectHashMismatch:
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"replace on order %s was already attempted with different content", req.OrderId)
		case intentActionReturnStored, intentActionRetryRejected:
			// Must be read after the intent row: an identical edit that just finished has updated the order.
			if order, err = s.trackedOrder(ctx, req.OrderId); err != nil {
				return nil, err
			}
			if action == intentActionReturnStored && len(existing.LatestResponse) > 0 {
				stored, err := s.storedOrder(ctx, existing)
				if err != nil {
					return nil, err
				}
				if editStillStands(stored, order) {
					return stored, nil
				}
			}
			if err := s.reopenIntent(ctx, existing, req.OrderId); err != nil {
				return nil, err
			}
		case intentActionRejectUnknown:
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"replace intent for order %s outcome is unknown; verify with the broker before retrying", req.OrderId)
		default: // intentActionRejectPending
			if isStale {
				s.reclaimStaleIntent(ctx, intentID, existing.UpdatedAt, existing.UpdatedAt.Add(staleThreshold(s.cfgW)), "reactive_replace", order.UserId)
			}
			return nil, grpcstatus.Errorf(codes.FailedPrecondition,
				"replace on order %s is still pending", req.OrderId)
		}
	}
	prevIntent := order.IntentState
	order = s.updateOrder(order, func(o *tradingv1.Order) { o.IntentState = tradingv1.IntentState_INTENT_STATE_PENDING })

	replaced, replaceErr := entry.client.ReplaceOrder(ctx, order.BrokerOrderId, brokerReq)
	if replaceErr != nil {
		if errors.Is(replaceErr, broker.ErrRateLimited) {
			return nil, s.refuseRateLimitedMutation(ctx, "replace", order, intentID, prevIntent, replaceErr)
		}
		if !isUncertainBrokerOutcome(replaceErr) && ownsIntent {
			order = s.updateOrder(order, func(o *tradingv1.Order) { o.IntentState = tradingv1.IntentState_INTENT_STATE_REJECTED })
			if marshaled, mErr := protojson.Marshal(order); mErr == nil {
				if fErr := s.orderIntentRepo.FinalizeIntent(context.WithoutCancel(ctx), intentID, req.OrderId, repository.IntentStateRejected, marshaled); fErr != nil {
					slog.WarnContext(ctx, "finalize replace intent (rejected) failed", "intent_id", intentID, "error", fErr)
				}
			}
		}
		// Timeout leaves the intent PENDING for reclaim; the codes.Internal error is returned either way.
		return nil, grpcstatus.Errorf(codes.Internal, "broker replace failed: %v", replaceErr)
	}

	previousBrokerID, filledFirst := order.BrokerOrderId, false
	order = s.updateOrder(order, func(o *tradingv1.Order) {
		o.UpdatedAt = timestamppb.New(time.Now())
		o.IntentState = tradingv1.IntentState_INTENT_STATE_COMPLETED
		// The fill poller may have recorded the original's full fill meanwhile; that order cannot be changed.
		filledFirst = o.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED &&
			replaced != nil && replaced.BrokerOrderID != "" && replaced.BrokerOrderID != o.BrokerOrderId
		if filledFirst {
			return
		}
		// Alpaca answers an edit with a new order id; the fill poller and a later cancel must use it.
		if replaced != nil && replaced.BrokerOrderID != "" {
			o.BrokerOrderId = replaced.BrokerOrderID
		}
		if req.Qty != 0 {
			o.Qty = req.Qty
		}
		if req.LimitPrice != 0 {
			o.LimitPrice = req.LimitPrice
		}
		if req.StopPrice != 0 {
			o.StopPrice = req.StopPrice
		}
		if req.TimeInForce != nil {
			o.TimeInForce = *req.TimeInForce
		}
	})

	s.persistOrderBestEffort(ctx, order, "replace_final")
	if ownsIntent {
		if marshaled, mErr := protojson.Marshal(order); mErr == nil {
			if fErr := s.orderIntentRepo.FinalizeIntent(context.WithoutCancel(ctx), intentID, req.OrderId, repository.IntentStateCompleted, marshaled); fErr != nil {
				slog.WarnContext(ctx, "finalize replace intent (completed) failed", "intent_id", intentID, "error", fErr)
			}
		}
	}

	if filledFirst {
		return order, nil
	}
	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.replaced", req.OrderId, order.UserId, map[string]interface{}{
		"order_id": req.OrderId, "user_id": middleware.FromContext(ctx).UserID,
		"broker_order_id": order.BrokerOrderId, "previous_broker_order_id": previousBrokerID,
	})
	s.broadcastOrder(order)

	return order, nil
}

const missingCallerMsg = "x-user-id is required"

// ResolveOrderOwner returns the x-user-id owner for an order read, or PermissionDenied when it is
// absent. It never reads a request body and has no admin branch (D-7).
func (s *TradingService) ResolveOrderOwner(ctx context.Context) (string, error) {
	owner := middleware.FromContext(ctx).UserID
	if owner == "" {
		return "", grpcstatus.Errorf(codes.PermissionDenied, missingCallerMsg)
	}
	return owner, nil
}

func (s *TradingService) GetOrder(ctx context.Context, req *tradingv1.GetOrderRequest) (*tradingv1.Order, error) {
	owner, err := s.ResolveOrderOwner(ctx)
	if err != nil {
		return nil, err
	}
	notFound := grpcstatus.Errorf(codes.NotFound, "order %s not found", req.OrderId)
	s.mu.Lock()
	order, ok := s.orders[req.OrderId]
	s.mu.Unlock()
	if ok {
		if order.UserId != owner {
			return nil, notFound
		}
		order = proto.Clone(order).(*tradingv1.Order)
		normalizeFilledQty(order)
		hideUnconfirmedFill(order)
		return order, nil
	}
	order, err = s.repo.GetOrder(ctx, req.OrderId)
	if err != nil || order == nil || order.UserId != owner {
		return nil, notFound
	}
	normalizeFilledQty(order)
	hideUnconfirmedFill(order)
	return order, nil
}

func (s *TradingService) ListOrders(ctx context.Context, req *tradingv1.ListOrdersRequest) (*tradingv1.ListOrdersResponse, error) {
	owner, err := s.ResolveOrderOwner(ctx)
	if err != nil {
		return nil, err
	}
	orders, err := s.repo.ListOrders(ctx, owner, req.Status, req.TradingMode, req.StrategyId, req.Symbol, req.Side, req.OrderType, req.AccountId, req.Range)
	if err != nil {
		slog.WarnContext(ctx, "db list orders failed, falling back to in-memory", "error", err)
		var mem []*tradingv1.Order
		s.mu.Lock()
		for _, o := range s.orders {
			if o.UserId != owner {
				continue
			}
			if req.Status != tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED && o.Status != req.Status {
				continue
			}
			if req.TradingMode != commonv1.TradingMode_TRADING_MODE_UNSPECIFIED && o.TradingMode != req.TradingMode {
				continue
			}
			if req.Symbol != "" && o.Symbol != req.Symbol {
				continue
			}
			if req.Side != tradingv1.OrderSide_ORDER_SIDE_UNSPECIFIED && o.Side != req.Side {
				continue
			}
			if req.OrderType != tradingv1.OrderType_ORDER_TYPE_UNSPECIFIED && o.OrderType != req.OrderType {
				continue
			}
			if req.AccountId != "" && o.AccountId != req.AccountId {
				continue
			}
			if req.Range != nil && o.CreatedAt != nil {
				ct := o.CreatedAt.AsTime()
				if req.Range.Start != nil && ct.Before(req.Range.Start.AsTime()) {
					continue
				}
				if req.Range.End != nil && ct.After(req.Range.End.AsTime()) {
					continue
				}
			}
			mem = append(mem, proto.Clone(o).(*tradingv1.Order))
		}
		s.mu.Unlock()
		for _, o := range mem {
			normalizeFilledQty(o)
			hideUnconfirmedFill(o)
		}
		page, pageResp := paginateOrders(mem, req.Page)
		return &tradingv1.ListOrdersResponse{Orders: page, Page: pageResp}, nil
	}
	for _, o := range orders {
		normalizeFilledQty(o)
		hideUnconfirmedFill(o)
	}
	page, pageResp := paginateOrders(orders, req.Page)
	return &tradingv1.ListOrdersResponse{Orders: page, Page: pageResp}, nil
}

// paginateOrders applies PageRequest windowing. PageToken is an opaque numeric offset (empty =
// first page); a zero/absent PageSize disables windowing and returns the full slice.
func paginateOrders(all []*tradingv1.Order, page *commonv1.PageRequest) ([]*tradingv1.Order, *commonv1.PageResponse) {
	total := int32(len(all))
	if page == nil || page.PageSize <= 0 {
		return all, &commonv1.PageResponse{TotalCount: total}
	}
	offset := 0
	if page.PageToken != "" {
		if n, convErr := strconv.Atoi(page.PageToken); convErr == nil && n > 0 {
			offset = n
		}
	}
	if offset >= len(all) {
		return []*tradingv1.Order{}, &commonv1.PageResponse{TotalCount: total}
	}
	end := offset + int(page.PageSize)
	nextToken := ""
	if end < len(all) {
		nextToken = strconv.Itoa(end)
	} else {
		end = len(all)
	}
	return all[offset:end], &commonv1.PageResponse{TotalCount: total, NextPageToken: nextToken}
}

func (s *TradingService) StreamOrderUpdates(req *tradingv1.StreamOrderUpdatesRequest, stream tradingv1.TradingService_StreamOrderUpdatesServer) error {
	owner, err := s.ResolveOrderOwner(stream.Context())
	if err != nil {
		return err
	}
	s.mu.Lock()
	snapshot := make([]*tradingv1.Order, 0)
	for _, order := range s.orders {
		if order.UserId != owner {
			continue
		}
		snapshot = append(snapshot, order)
	}
	s.mu.Unlock()

	for _, order := range snapshot {
		if err := stream.Send(order); err != nil {
			return err
		}
	}

	<-stream.Context().Done()
	return nil
}

// StartFillPoller polls submitted broker orders to detect fills. Interval is live-reloaded from
// trading.fill_poller.interval_ms (default 5000 ms).
func (s *TradingService) StartFillPoller(ctx context.Context) {
	const defaultIntervalMs = 5000.0
	currentInterval := time.Duration(defaultIntervalMs) * time.Millisecond
	ticker := time.NewTicker(currentInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollFills(ctx)
			intervalMs := s.cfgW.GetFloat("fill_poller.interval_ms", defaultIntervalMs)
			if intervalMs > 0 {
				newInterval := time.Duration(intervalMs) * time.Millisecond
				if newInterval != currentInterval {
					currentInterval = newInterval
					ticker.Reset(currentInterval)
				}
			}
		}
	}
}

func (s *TradingService) pollFills(ctx context.Context) {
	start := s.clock()
	// Snapshot the broker pool under read lock. Accounts without a client never reach a broker;
	// their orders are skipped before the fallback lookups, with no log line per order.
	s.brokersMu.RLock()
	brokerMap := make(map[string]brokerPoolEntry, len(s.brokers))
	unroutable := make(map[string]bool)
	for id, e := range s.brokers {
		if !e.routable() {
			unroutable[id] = true
			continue
		}
		brokerMap[id] = e
	}
	s.brokersMu.RUnlock()

	s.mu.Lock()
	candidates := make([]*tradingv1.Order, 0)
	for _, o := range s.orders {
		if o.BrokerOrderId == "" || unroutable[o.AccountId] {
			continue
		}
		if o.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED ||
			o.Status == tradingv1.OrderStatus_ORDER_STATUS_CANCELED ||
			o.Status == tradingv1.OrderStatus_ORDER_STATUS_REJECTED ||
			o.Status == tradingv1.OrderStatus_ORDER_STATUS_EXPIRED {
			continue
		}
		candidates = append(candidates, o)
	}
	s.mu.Unlock()
	lookups := s.fallbackLookups(ctx, brokerMap, candidates)

	polled, failed := 0, 0
	for _, order := range candidates {
		// Resolve the broker for this order's account.
		entry, ok := brokerMap[order.AccountId]
		if !ok {
			if err, looked := lookups[order.AccountId]; looked {
				if errors.Is(err, pgx.ErrNoRows) {
					for _, e := range brokerMap {
						// The sole account adopts an unowned order only of its own mode.
						if e.mode() == order.TradingMode {
							entry = e
							ok = true
						}
						break
					}
				} else if err != nil {
					slog.WarnContext(ctx, "fill poll: no broker for account", "order_id", order.OrderId, "account_id", order.AccountId, "error", err)
					continue
				}
			}
		}
		if !ok {
			slog.WarnContext(ctx, "fill poll: no broker for account", "order_id", order.OrderId, "account_id", order.AccountId)
			continue
		}

		polled++
		pollCtx, cancelPoll := s.alpacaCallContext(ctx, entry)
		order, brokerOrder, err := s.readBrokerOrder(pollCtx, order, entry)
		cancelPoll()
		if err != nil {
			slog.WarnContext(ctx, "fill poll: broker GetOrder failed", "order_id", order.OrderId, "error", err)
			failed++
			continue
		}

		s.applyBrokerOrderStatus(ctx, order, entry, brokerOrder)
	}
	s.logTick(ctx, telemetry.LoopFillPoller, start, len(candidates), polled, failed)
	s.pollFollowedCancels(ctx, brokerMap)
	s.pollBracketLegFills(ctx, brokerMap)
}

// pollFollowedCancels reads the followed orders after the open ones. An order whose account is not in
// brokerMap is skipped without a log line and stays followed.
func (s *TradingService) pollFollowedCancels(ctx context.Context, brokerMap map[string]brokerPoolEntry) {
	now := s.clock()
	perAccount := map[string]int{}
	var due []*followedCancel
	s.mu.Lock()
	for id, f := range s.followed {
		entry, ok := brokerMap[f.order.AccountId]
		if !ok {
			continue
		}
		limit := repository.CanceledOrderWindow
		if commonv1.BrokerType(entry.brokerType) == commonv1.BrokerType_BROKER_TYPE_IBKR {
			limit = ibkrFollowLimit
		}
		if now.Sub(f.since) > limit {
			delete(s.followed, id)
			slog.WarnContext(ctx, "fill poll: the broker never reported how a canceled order ended", "order_id", id, "account_id", f.order.AccountId)
			continue
		}
		if perAccount[f.order.AccountId] < followedPollCap {
			perAccount[f.order.AccountId]++
			due = append(due, f)
		}
	}
	s.mu.Unlock()
	for _, f := range due {
		s.pollFollowedCancel(ctx, f, brokerMap)
	}
}

func (s *TradingService) pollFollowedCancel(ctx context.Context, f *followedCancel, brokerMap map[string]brokerPoolEntry) {
	s.mu.Lock()
	order := f.order
	// The fill at the time of the cancel: the open-order poll may have recorded later shares without an alert.
	filledBefore := order.FilledQty
	if cur, ok := s.orders[order.OrderId]; ok {
		order = cur
	}
	s.mu.Unlock()
	entry := brokerMap[order.AccountId]
	pollCtx, cancelPoll := context.WithTimeout(ctx, brokerCallTimeout(s.cfgW))
	order, brokerOrder, err := s.readBrokerOrder(pollCtx, order, entry)
	cancelPoll()
	if errors.Is(err, broker.ErrOrderNotFound) {
		s.unfollowCancel(order.OrderId)
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "fill poll: broker GetOrder failed for a canceled order", "order_id", order.OrderId, "error", err)
		return
	}
	brokerOrder.Status = brokerStatusWord(brokerOrder.Status)
	if brokerOrder.Status == "canceled" || finishedBrokerStatus(brokerOrder.Status) {
		order = s.applyBrokerOrderStatus(ctx, order, entry, brokerOrder)
		s.unfollowCancel(order.OrderId)
	} else {
		order = s.recordFillBeforeEnd(ctx, order, entry, brokerOrder)
		s.alertStillWorking(ctx, f, order, brokerOrder.Status)
	}
	// Nothing else reports shares that filled after the cancel.
	if order.FilledQty > filledBefore && autoSizedEntry(order) && !f.fillAlerted {
		f.fillAlerted = true
		go s.emitOrderAlert(context.WithoutCancel(ctx), alertKindCancel, order, "Check the stop",
			fmt.Sprintf("%g shares filled while the order was being canceled. They may have no stop order at the broker (intended stop %.4f).", order.FilledQty, order.StopPrice))
	}
}

// filledCompletely must not rely on the status alone: Alpaca's "calculated" is stored as REJECTED.
func filledCompletely(order *tradingv1.Order) bool {
	return order.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED || order.FilledQty >= order.Qty
}

func autoSizedEntry(order *tradingv1.Order) bool {
	return order.StopPrice > 0 &&
		(order.OrderType == tradingv1.OrderType_ORDER_TYPE_MARKET || order.OrderType == tradingv1.OrderType_ORDER_TYPE_LIMIT)
}

// alertPartFillWithoutStop must be called once, when the order has ended without filling completely. IBKR is
// left out: its legs are sent for the shares filled so far and stay when the entry ends.
func (s *TradingService) alertPartFillWithoutStop(ctx context.Context, order *tradingv1.Order, entry brokerPoolEntry) {
	if order.FilledQty <= 0 || filledCompletely(order) || !autoSizedEntry(order) || !s.cfgW.GetBool("risk.bracket_orders_enabled", true) ||
		commonv1.BrokerType(entry.brokerType) != commonv1.BrokerType_BROKER_TYPE_ALPACA {
		return
	}
	go s.emitOrderAlert(context.WithoutCancel(ctx), alertKindBracket, order, "Check the stop",
		fmt.Sprintf("%g of %g shares had filled when the order was canceled or ended. Alpaca activates the stop only after a complete fill, "+
			"so these shares may have no working stop (intended stop %.4f). Check the open orders at Alpaca before you sell or place a stop.",
			order.FilledQty, order.Qty, order.StopPrice))
}

func (s *TradingService) alertStillWorking(ctx context.Context, f *followedCancel, order *tradingv1.Order, brokerStatus string) {
	working := alpacaStatusToProto(brokerStatus) == tradingv1.OrderStatus_ORDER_STATUS_NEW || brokerStatus == "partially_filled"
	if !working || f.workingAlert || s.clock().Sub(f.since) <= cancelTakesEffectWithin {
		return
	}
	f.workingAlert = true
	go s.emitOrderAlert(context.WithoutCancel(ctx), alertKindCancel, order, "Canceled order still works",
		fmt.Sprintf("The broker confirmed the cancel but still reports the order as %q. Cancel it at the broker's own site.", brokerStatus))
}

// fallbackLookups resolves, outside every lock, whether each unpooled account of a 1-entry pool has a
// broker_accounts row; only an ErrNoRows verdict may adopt the sole entry (FR-3/FR-5).
func (s *TradingService) fallbackLookups(ctx context.Context, brokerMap map[string]brokerPoolEntry, candidates []*tradingv1.Order) map[string]error {
	if len(brokerMap) != 1 {
		return nil
	}
	var lookups map[string]error
	var lookupCtx context.Context
	for _, o := range candidates {
		if _, pooled := brokerMap[o.AccountId]; pooled {
			continue
		}
		if _, seen := lookups[o.AccountId]; seen {
			continue
		}
		if lookupCtx == nil {
			var cancel context.CancelFunc
			lookupCtx, cancel = context.WithTimeout(ctx, s.brokerTimeout())
			defer cancel()
			lookups = map[string]error{}
		}
		_, err := s.accountRepo.GetBrokerAccount(lookupCtx, o.AccountId)
		lookups[o.AccountId] = err
	}
	return lookups
}

const (
	// legGetOrderFallbackCap bounds GetOrder calls per account per tick for legs absent from a list.
	legGetOrderFallbackCap = 5
	// legNotFoundRetireTicks consecutive definitive not-founds retire a leg UNKNOWN.
	legNotFoundRetireTicks = 3
)

// pollBracketLegFills emits the fills of tracked bracket legs. It must never touch s.orders,
// trading.orders, applyBrokerOrderStatus or maybeSubmitBracket: a leg is not a trading order.
func (s *TradingService) pollBracketLegFills(ctx context.Context, brokerMap map[string]brokerPoolEntry) {
	candidates, err := s.bracketRepo.ListAdoptionCandidates(ctx, []int32{bracketStatusActive, bracketStatusCanceling})
	if err != nil {
		slog.WarnContext(ctx, "bracket leg poll: list adoption candidates failed", "error", err)
	}
	legs, err := s.bracketRepo.ListTrackedLegs(ctx)
	if err != nil {
		slog.WarnContext(ctx, "bracket leg poll: list tracked legs failed", "error", err)
		return
	}
	accounts, byAccount := groupLegsByAccount(legs)
	candAccounts, candByAccount := groupLegsByAccount(candidates)
	emitBlocked, insertWarned := false, false
	for _, accountID := range accounts {
		entry, ok := brokerMap[accountID]
		if !ok {
			continue
		}
		listed, ok := s.listLegOrders(ctx, accountID, entry)
		if !ok {
			continue
		}
		s.pollAccountLegs(ctx, accountID, entry, byAccount[accountID], listed, &emitBlocked)
		s.adoptLegs(ctx, entry, candByAccount[accountID], listed, &insertWarned)
	}
	for _, accountID := range candAccounts {
		entry, ok := brokerMap[accountID]
		if _, tracked := byAccount[accountID]; tracked || !ok || !s.adoptionListAllowed(accountID, candByAccount[accountID]) {
			continue
		}
		if listed, ok := s.listLegOrders(ctx, accountID, entry); ok {
			s.adoptLegs(ctx, entry, candByAccount[accountID], listed, &insertWarned)
		}
	}
}

func groupLegsByAccount(legs []*repository.BracketLegRecord) ([]string, map[string][]*repository.BracketLegRecord) {
	var accounts []string
	byAccount := make(map[string][]*repository.BracketLegRecord)
	for _, leg := range legs {
		if _, seen := byAccount[leg.AccountID]; !seen {
			accounts = append(accounts, leg.AccountID)
		}
		byAccount[leg.AccountID] = append(byAccount[leg.AccountID], leg)
	}
	return accounts, byAccount
}

// listLegOrders is the account's one ListOrders of the tick, shared by observation and adoption.
func (s *TradingService) listLegOrders(ctx context.Context, accountID string, entry brokerPoolEntry) ([]broker.BrokerOrder, bool) {
	listCtx, cancelList := s.alpacaCallContext(ctx, entry)
	listed, err := entry.client.ListOrders(listCtx)
	cancelList()
	if err != nil {
		if errors.Is(err, broker.ErrInvalidCredentials) {
			slog.WarnContext(ctx, "bracket leg poll: broker rejected credentials, skipping account", "account_id", accountID, "error", err)
		} else {
			slog.WarnContext(ctx, "bracket leg poll: broker ListOrders failed", "account_id", accountID, "error", err)
		}
		return nil, false
	}
	return listed, true
}

// adoptionListAllowed gates an adoption-only account's list: known-invalid credentials never list; a
// candidate id unseen at the last allowed list bypasses the cooldown. Stamped before the call (D-50).
func (s *TradingService) adoptionListAllowed(accountID string, candidates []*repository.BracketLegRecord) bool {
	s.credStatusMu.Lock()
	invalid := credentialsKnownInvalid(s.credStatus[accountID])
	s.credStatusMu.Unlock()
	if invalid {
		return false
	}
	var intervalMs float64
	if s.isAccountHalted(accountID) {
		intervalMs = s.haltedPollInterval()
	} else if intervalMs = s.cfgW.GetFloat("reconciliation.interval_ms", reconcileDefaultIntervalMs); intervalMs <= 0 {
		intervalMs = reconcileDefaultIntervalMs
	}
	ids := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		ids[c.LegOrderID] = struct{}{}
	}
	now := s.clock()
	s.haltedMu.Lock()
	defer s.haltedMu.Unlock()
	for id := range ids {
		if _, seen := s.adoptionLastCandidates[accountID][id]; !seen {
			intervalMs = 0
			break
		}
	}
	if !pollAllowedLocked(&s.adoptionLastListed, accountID, intervalMs, now) {
		return false
	}
	if s.adoptionLastCandidates == nil {
		s.adoptionLastCandidates = make(map[string]map[string]struct{})
	}
	s.adoptionLastCandidates[accountID] = ids
	return true
}

// adoptLegs classifies candidates against the account's successful list only, with no GetOrder call
// and no emit (D-40, D-42). Absence tombstones only on a complete list (D-49).
func (s *TradingService) adoptLegs(ctx context.Context, entry brokerPoolEntry, candidates []*repository.BracketLegRecord, listed []broker.BrokerOrder, insertWarned *bool) {
	if len(candidates) == 0 {
		return
	}
	byID := ordersByID(listed)
	complete := len(listed) > 0 &&
		(commonv1.BrokerType(entry.brokerType) == commonv1.BrokerType_BROKER_TYPE_IBKR || len(listed) < broker.ListOrdersLimit)
	for _, c := range candidates {
		rec := *c
		rec.FilledQty, rec.ObservedFilledQty = 0, 0
		reason := ""
		o, isListed := byID[c.LegOrderID]
		switch {
		case isListed && legIsTerminal(legOrderStatus(o.Status)):
			rec.Status, reason = repository.LegStatusNotOpenAtAdoption, "listed_terminal"
		case isListed && o.FilledQty > 0:
			rec.Status, rec.ObservedFilledQty = repository.LegStatusBaselineRetired, o.FilledQty
		case isListed:
			rec.Status = repository.LegStatusOpen
		case complete:
			rec.Status, reason = repository.LegStatusNotOpenAtAdoption, "absent"
		default:
			continue
		}
		inserted, err := s.bracketRepo.InsertAdoptedLeg(ctx, &rec)
		if err != nil {
			if !*insertWarned {
				*insertWarned = true
				slog.WarnContext(ctx, "bracket leg poll: insert adopted leg failed", "account_id", rec.AccountID, "leg_order_id", rec.LegOrderID, "error", err)
			}
			continue
		}
		if inserted && reason != "" {
			slog.InfoContext(ctx, "bracket leg poll: adoption tombstone",
				"reason", reason, "account_id", rec.AccountID, "leg_order_id", rec.LegOrderID, "order_id", rec.OrderID)
		}
	}
}

func ordersByID(listed []broker.BrokerOrder) map[string]*broker.BrokerOrder {
	byID := make(map[string]*broker.BrokerOrder, len(listed))
	for i := range listed {
		byID[listed[i].BrokerOrderID] = &listed[i]
	}
	return byID
}

func (s *TradingService) pollAccountLegs(ctx context.Context, accountID string, entry brokerPoolEntry, legs []*repository.BracketLegRecord, listed []broker.BrokerOrder, emitBlocked *bool) {
	byID := ordersByID(listed)
	fallbacks := 0
	for _, leg := range legs {
		if o, ok := byID[leg.LegOrderID]; ok {
			s.observeLeg(ctx, leg, o, emitBlocked)
			continue
		}
		if fallbacks >= legGetOrderFallbackCap {
			continue
		}
		fallbacks++
		getCtx, cancelGet := s.alpacaCallContext(ctx, entry)
		o, err := entry.client.GetOrder(getCtx, leg.LegOrderID)
		cancelGet()
		switch {
		case errors.Is(err, broker.ErrOrderNotFound):
			s.recordLegNotFound(ctx, leg)
		case err != nil:
			slog.WarnContext(ctx, "bracket leg poll: broker GetOrder failed", "account_id", accountID, "leg_order_id", leg.LegOrderID, "error", err)
		default:
			s.observeLeg(ctx, leg, o, emitBlocked)
		}
	}
}

func (s *TradingService) recordLegNotFound(ctx context.Context, leg *repository.BracketLegRecord) {
	ticks := leg.NotFoundTicks + 1
	if ticks < legNotFoundRetireTicks {
		if err := s.bracketRepo.RecordLegObservation(ctx, leg.AccountID, leg.LegOrderID, leg.ObservedFilledQty, ticks); err != nil {
			slog.WarnContext(ctx, "bracket leg poll: record leg observation failed", "account_id", leg.AccountID, "leg_order_id", leg.LegOrderID, "error", err)
		}
		return
	}
	slog.WarnContext(ctx, "bracket leg poll: leg retired UNKNOWN after repeated not-found",
		"account_id", leg.AccountID, "leg_order_id", leg.LegOrderID, "order_id", leg.OrderID, "not_found_ticks", ticks)
	if err := s.bracketRepo.AdvanceLegEmit(ctx, leg.AccountID, leg.LegOrderID, leg.FilledQty, repository.LegStatusUnknown); err != nil {
		slog.WarnContext(ctx, "bracket leg poll: retire leg failed", "account_id", leg.AccountID, "leg_order_id", leg.LegOrderID, "error", err)
	}
}

// legOrderStatus lower-cases first because IBKR passes its capitalised statuses through raw.
func legOrderStatus(brokerStatus string) tradingv1.OrderStatus {
	return alpacaStatusToProto(strings.ToLower(brokerStatus))
}

var legRetireStatus = map[tradingv1.OrderStatus]string{
	tradingv1.OrderStatus_ORDER_STATUS_CANCELED: repository.LegStatusCanceled,
	tradingv1.OrderStatus_ORDER_STATUS_EXPIRED:  repository.LegStatusExpired,
	tradingv1.OrderStatus_ORDER_STATUS_REJECTED: repository.LegStatusRejected,
}

// legIsTerminal: held and unrecognised statuses (UNSPECIFIED, NEW) stay open (D-19).
func legIsTerminal(status tradingv1.OrderStatus) bool {
	return status == tradingv1.OrderStatus_ORDER_STATUS_FILLED || legRetireStatus[status] != ""
}

func (s *TradingService) observeLeg(ctx context.Context, leg *repository.BracketLegRecord, o *broker.BrokerOrder, emitBlocked *bool) {
	if err := s.bracketRepo.RecordLegObservation(ctx, leg.AccountID, leg.LegOrderID, o.FilledQty, 0); err != nil {
		slog.WarnContext(ctx, "bracket leg poll: record leg observation failed", "account_id", leg.AccountID, "leg_order_id", leg.LegOrderID, "error", err)
	}
	status := legOrderStatus(o.Status)
	switch status {
	case tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED:
		if o.FilledQty > leg.FilledQty && s.emitLegFill(ctx, leg, o, "order.partially_filled", emitBlocked) {
			s.advanceLeg(ctx, leg, o.FilledQty, repository.LegStatusOpen)
		}
	case tradingv1.OrderStatus_ORDER_STATUS_FILLED:
		if s.emitLegFill(ctx, leg, o, "order.filled", emitBlocked) {
			s.advanceLeg(ctx, leg, o.FilledQty, repository.LegStatusFilled)
		}
	case tradingv1.OrderStatus_ORDER_STATUS_CANCELED, tradingv1.OrderStatus_ORDER_STATUS_EXPIRED, tradingv1.OrderStatus_ORDER_STATUS_REJECTED:
		cursor := leg.FilledQty
		if o.FilledQty > cursor {
			if !s.emitLegFill(ctx, leg, o, "order.partially_filled", emitBlocked) {
				return
			}
			cursor = o.FilledQty
		}
		s.advanceLeg(ctx, leg, cursor, legRetireStatus[status])
	}
}

func (s *TradingService) advanceLeg(ctx context.Context, leg *repository.BracketLegRecord, filledQty float64, status string) {
	if err := s.bracketRepo.AdvanceLegEmit(ctx, leg.AccountID, leg.LegOrderID, filledQty, status); err != nil {
		slog.WarnContext(ctx, "bracket leg poll: advance leg emit failed", "account_id", leg.AccountID, "leg_order_id", leg.LegOrderID, "error", err)
	}
}

// emitLegFill appends synchronously under the leg's deterministic key; after one failure every later
// leg emit in the tick is skipped. It reports whether the event was appended.
func (s *TradingService) emitLegFill(ctx context.Context, leg *repository.BracketLegRecord, o *broker.BrokerOrder, eventType string, emitBlocked *bool) bool {
	if *emitBlocked {
		return false
	}
	payload := map[string]interface{}{
		"order_id": leg.LegOrderID, "symbol": leg.Symbol, "fill_price": o.FilledAvgPrice,
		"user_id": leg.UserID, "trading_mode": leg.TradingMode, "account_id": leg.AccountID,
		"fees": o.Fees, "side": leg.Side.String(),
	}
	kind := strings.TrimPrefix(eventType, "order.")
	if eventType == "order.filled" {
		payload["qty"] = o.FilledQty
	} else {
		payload["filled_qty"] = o.FilledQty
	}
	key := fmt.Sprintf("bracket-leg:%s:%s:%s:%s", leg.AccountID, leg.LegOrderID, kind, strconv.FormatFloat(o.FilledQty, 'f', -1, 64))
	if err := s.appendLedgerEvent(ctx, eventType, leg.LegOrderID, leg.UserID, key, payload); err != nil {
		*emitBlocked = true
		slog.WarnContext(ctx, "bracket leg poll: leg fill emit failed; skipping further leg emits this tick",
			"account_id", leg.AccountID, "leg_order_id", leg.LegOrderID, "event_type", eventType, "error", err)
		return false
	}
	return true
}

// logTick writes the loop's tick record unless every item that reached the fallible call failed.
// total is the item count before any pre-call skip; reached counts items that made the call.
func (s *TradingService) logTick(ctx context.Context, loop telemetry.Loop, start time.Time, total, reached, failed int) {
	if reached > 0 && failed == reached {
		return
	}
	state := ""
	switch {
	case total == 0:
		state = tickStateIdle
	case reached == 0:
		state = tickStateSkipped
	}
	telemetry.LogTickOK(ctx, loop, s.clock().Sub(start), state)
}

// applyBrokerOrderStatus adopts a broker-reported order state and emits its lifecycle events.
// The single fill-emission path: pollFills and CancelOrder's not-cancelable reconcile both use it.
func (s *TradingService) applyBrokerOrderStatus(ctx context.Context, order *tradingv1.Order, entry brokerPoolEntry, brokerOrder *broker.BrokerOrder) *tradingv1.Order {
	newStatus := alpacaStatusToProto(brokerOrder.Status)
	// A transient/unrecognized broker status maps to UNSPECIFIED; don't overwrite the order's
	// real status with it — keep polling so the order converges to its true terminal state.
	if newStatus == tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED {
		return order
	}
	if unfilledEnd(newStatus) {
		order = s.recordFillBeforeEnd(ctx, order, entry, brokerOrder)
	}

	changed := false
	order = s.updateOrder(order, func(o *tradingv1.Order) {
		// An edit may be stored while the original is read: the original's end is not the order's, and the
		// next poll reads the broker order that counts.
		if brokerOrder.BrokerOrderID != "" && brokerOrder.BrokerOrderID != o.BrokerOrderId && isTerminalOrderStatus(newStatus) {
			return
		}
		// Must be judged on the current order, not the caller's copy: a cancel and the fill poller may read
		// the same fill, and an older answer must not revive a finished order. A larger fill always counts.
		ended := unfilledEnd(o.Status) && newStatus != tradingv1.OrderStatus_ORDER_STATUS_FILLED
		older := !unfilledEnd(newStatus) && newStatus != tradingv1.OrderStatus_ORDER_STATUS_FILLED &&
			(o.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED || brokerOrder.FilledQty < o.FilledQty)
		if brokerOrder.FilledQty <= o.FilledQty && (newStatus == o.Status || ended || older) {
			return
		}
		changed = true
		if !ended {
			o.Status = newStatus
		}
		o.UpdatedAt = timestamppb.New(time.Now())
		o.FilledAvgPrice = brokerOrder.FilledAvgPrice
		o.FilledQty = brokerOrder.FilledQty
		// A fully-filled order always has filled qty == order qty, even if the
		// broker omitted the figure from its response.
		if newStatus == tradingv1.OrderStatus_ORDER_STATUS_FILLED && o.FilledQty == 0 {
			o.FilledQty = o.Qty
		}
	})
	if !changed {
		return order
	}

	if err := s.repo.UpsertOrder(ctx, order); err != nil {
		slog.WarnContext(ctx, "fill poll: db upsert failed", "order_id", order.OrderId, "error", err)
	}

	s.broadcastOrder(order)
	if unfilledEnd(newStatus) {
		s.alertPartFillWithoutStop(ctx, order, entry)
	}

	switch newStatus {
	case tradingv1.OrderStatus_ORDER_STATUS_FILLED:
		filledPayload := map[string]interface{}{
			"order_id": order.OrderId, "symbol": order.Symbol,
			"qty": order.Qty, "fill_price": order.FilledAvgPrice,
			"user_id": order.UserId, "trading_mode": order.TradingMode.String(),
			"account_id": order.AccountId,
			// Per-fill fee (0 when the broker exposes none).
			"fees": brokerOrder.Fees,
		}
		if order.Side != tradingv1.OrderSide_ORDER_SIDE_UNSPECIFIED {
			filledPayload["side"] = order.Side.String()
		}
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.filled", order.OrderId, order.UserId, filledPayload)
		go s.emitFillAlert(context.WithoutCancel(ctx), order)
		slog.InfoContext(ctx, "order filled", "order_id", order.OrderId, "symbol", order.Symbol,
			"qty", order.Qty, "fill_price", order.FilledAvgPrice)
		// Fill detected asynchronously — order.StopPrice is nonzero only for an auto-sized
		// MARKET/LIMIT entry; a no-op for every other order (see maybeSubmitBracket's guard).
		s.maybeSubmitBracket(context.WithoutCancel(ctx), order, entry, brokerOrder, order.StopPrice, order.FilledAvgPrice,
			s.cfgW.GetBool("risk.bracket_orders_enabled", true))

	case tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED:
		partialPayload := map[string]interface{}{
			"order_id": order.OrderId, "symbol": order.Symbol,
			"filled_qty": order.FilledQty, "fill_price": order.FilledAvgPrice,
			"user_id": order.UserId, "trading_mode": order.TradingMode.String(),
			"account_id": order.AccountId,
			// Per-fill fee (0 when the broker exposes none).
			"fees": brokerOrder.Fees,
		}
		if order.Side != tradingv1.OrderSide_ORDER_SIDE_UNSPECIFIED {
			partialPayload["side"] = order.Side.String()
		}
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.partially_filled", order.OrderId, order.UserId, partialPayload)
		// IBKR only: the first partial fill creates the bracket, a later one resizes it.
		s.maybeSubmitBracket(context.WithoutCancel(ctx), order, entry, brokerOrder, order.StopPrice, order.FilledAvgPrice,
			s.cfgW.GetBool("risk.bracket_orders_enabled", true))

	case tradingv1.OrderStatus_ORDER_STATUS_CANCELED:
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.canceled", order.OrderId, order.UserId, map[string]interface{}{
			"order_id": order.OrderId, "symbol": order.Symbol,
		})

	case tradingv1.OrderStatus_ORDER_STATUS_REJECTED:
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.rejected", order.OrderId, order.UserId, map[string]interface{}{
			"order_id": order.OrderId, "symbol": order.Symbol,
		})
	}
	return order
}

// Mismatch classes emitted on reconciliation.mismatch_found — internal ledger-payload string tags,
// not a wire/proto type.
const (
	mismatchClassUnknownBrokerOrder  = "unknown_broker_order"
	mismatchClassQuantityDiscrepancy = "quantity_discrepancy"
	mismatchClassMissingBrokerOrder  = "missing_broker_order"
)

// qtyApproxEqual reports whether two share quantities are equal within a small absolute epsilon.
// Whole and typical fractional share counts are exact in float64; the epsilon only absorbs summation
// drift (~1e-9) from NetFilledQtyBySymbol and the projection's 8-decimal rounding.
func qtyApproxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

// isTerminalOrderStatus mirrors pollFills' terminal-status set.
func isTerminalOrderStatus(status tradingv1.OrderStatus) bool {
	switch status {
	case tradingv1.OrderStatus_ORDER_STATUS_FILLED,
		tradingv1.OrderStatus_ORDER_STATUS_CANCELED,
		tradingv1.OrderStatus_ORDER_STATUS_REJECTED,
		tradingv1.OrderStatus_ORDER_STATUS_EXPIRED:
		return true
	}
	return false
}

// finishedBrokerStatus reports a raw Alpaca status that ended the order without a cancel.
// recordFillBeforeEnd records the shares an order filled before it was canceled, expired or rejected. It
// must run before that status is written: nothing reads a finished order again.
func (s *TradingService) recordFillBeforeEnd(ctx context.Context, order *tradingv1.Order, entry brokerPoolEntry, brokerOrder *broker.BrokerOrder) *tradingv1.Order {
	if brokerOrder.FilledQty <= 0 {
		return order
	}
	partial := *brokerOrder
	partial.Status = "partially_filled"
	return s.applyBrokerOrderStatus(ctx, order, entry, &partial)
}

func unfilledEnd(st tradingv1.OrderStatus) bool {
	return st == tradingv1.OrderStatus_ORDER_STATUS_CANCELED || st == tradingv1.OrderStatus_ORDER_STATUS_EXPIRED ||
		st == tradingv1.OrderStatus_ORDER_STATUS_REJECTED
}

// brokerStatusWord maps IBKR's words to Alpaca's: they are capitalised, and "Cancelled" has a double l.
func brokerStatusWord(raw string) string {
	if raw = strings.ToLower(raw); raw == "cancelled" {
		return "canceled"
	}
	return raw
}

func finishedBrokerStatus(raw string) bool {
	return raw == "filled" || raw == "expired" || raw == "rejected"
}

// ignorableUnmatchedOrder reports a listed broker order that is the replaced half of an edit, a replacement
// rejected without a fill, or one that finished before the registration (an equal or missing time halts).
func ignorableUnmatchedOrder(bo broker.BrokerOrder, registeredAt time.Time) bool {
	if bo.Status == "replaced" || bo.Status == "pending_replace" {
		return true
	}
	if bo.Status == "rejected" && bo.Replaces != "" && bo.FilledQty == 0 {
		return true
	}
	if bo.CreatedAt.IsZero() || registeredAt.IsZero() || !bo.CreatedAt.Before(registeredAt) {
		return false
	}
	return bo.Status == "canceled" || finishedBrokerStatus(bo.Status)
}

// reconcileDefaultIntervalMs is reconciliation.interval_ms's code default.
const reconcileDefaultIntervalMs = 60000.0

// StartReconciliationPoller periodically compares open orders/positions against broker truth.
// Interval is live-reloaded from trading.reconciliation.interval_ms.
func (s *TradingService) StartReconciliationPoller(ctx context.Context) {
	const defaultIntervalMs = reconcileDefaultIntervalMs
	currentInterval := time.Duration(defaultIntervalMs) * time.Millisecond
	ticker := time.NewTicker(currentInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.reconcileOnce(ctx)
			intervalMs := s.cfgW.GetFloat("reconciliation.interval_ms", defaultIntervalMs)
			if intervalMs > 0 {
				newInterval := time.Duration(intervalMs) * time.Millisecond
				if newInterval != currentInterval {
					currentInterval = newInterval
					ticker.Reset(currentInterval)
				}
			}
		}
	}
}

// recordReconciliationCandidate increments a candidate mismatch's consecutive-tick counter and
// reports whether it crossed the grace window (1+graceTicks) into a real finding. A finding clears
// the counter, so a persisting mismatch re-fires as a fresh episode, not every tick.
// reconcileOnce is one poller tick; both tick counts are read live.
func (s *TradingService) reconcileOnce(ctx context.Context) {
	s.reconcileTick(ctx, int(s.cfgW.GetInt("reconciliation.grace_ticks", 1)),
		int(s.cfgW.GetInt("reconciliation.unreachable_ticks", 10)))
}

func (s *TradingService) recordReconciliationCandidate(key string, graceTicks int) bool {
	s.reconcileCandidatesMu.Lock()
	defer s.reconcileCandidatesMu.Unlock()
	s.reconcileCandidates[key]++
	if s.reconcileCandidates[key] >= 1+graceTicks {
		delete(s.reconcileCandidates, key)
		return true
	}
	return false
}

// clearMismatchCandidates drops an account's order and position candidates, not its unreachable run.
func (s *TradingService) clearMismatchCandidates(accountID string) {
	s.reconcileCandidatesMu.Lock()
	defer s.reconcileCandidatesMu.Unlock()
	for key := range s.reconcileCandidates {
		if strings.HasPrefix(key, accountID+":order:") || strings.HasPrefix(key, accountID+":pos:") {
			delete(s.reconcileCandidates, key)
		}
	}
}

// clearReconciliationCandidate drops a candidate no longer observed this tick — the mismatch
// resolved on its own (self-heal: no ledger event, no halt).
func (s *TradingService) clearReconciliationCandidate(key string) {
	s.reconcileCandidatesMu.Lock()
	delete(s.reconcileCandidates, key)
	s.reconcileCandidatesMu.Unlock()
}

// emitReconciliationFinding records a real (past-grace-window) mismatch: a ledger event, a
// CRITICAL alert, and the ordinary per-account halt. No-ops once the account is already halted
// (any source), so re-observing the same mismatch can't re-fire the event/alert/log.
func (s *TradingService) emitReconciliationFinding(ctx context.Context, accountID, ownerUserID, mismatchClass, orderID string, expected, brokerReported float64) {
	if s.isAccountHalted(accountID) {
		return
	}
	s.emitLedgerEvent(ctx, "reconciliation.mismatch_found", fmt.Sprintf("account:%s", accountID), "", map[string]interface{}{
		"mismatch_class":  mismatchClass,
		"order_id":        orderID,
		"expected":        expected,
		"broker_reported": brokerReported,
		"tick_at":         time.Now().UnixMilli(),
	})
	s.haltAccount(ctx, accountID, ownerUserID, fmt.Sprintf("%s: %s", mismatchClass, orderID), int32(tradingv1.HaltSource_HALT_SOURCE_RECONCILIATION))
	if ownerUserID == "" {
		slog.WarnContext(ctx, "alert owner unresolved", "account_id", accountID, "alert_kind", string(alertKindReconciliation))
	}
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL,
		Category:      "reconciliation",
		Title:         fmt.Sprintf("Broker state mismatch: %s", mismatchClass),
		Body:          fmt.Sprintf("Account %s: %s (%s) — expected %.4f, broker reported %.4f", s.accountLabel(accountID), mismatchClass, orderID, expected, brokerReported),
		SourceService: "xstockstrat-trading",
		TargetUserId:  ownerUserID,
	})
	s.recordAlertEmit(ctx, alertKindReconciliation, err)
	if err != nil {
		slog.WarnContext(ctx, "reconciliation: emit alert failed", "account_id", accountID, "mismatch_class", mismatchClass, "error", err)
	}
}

const reconcilePositionsPageSize = 500

var errEmptyPageWithToken = errors.New("empty page with next_page_token")

var errRepeatedPageToken = errors.New("repeated next_page_token")

var errDuplicateSymbol = errors.New("duplicate symbol")

// listAccountPlatformPositions drains portfolio ListPositions for one account and returns the
// complete symbol→qty map, or nil and a page-indexed error — never a partial map.
func (s *TradingService) listAccountPlatformPositions(ctx context.Context, accountID, userID string, mode commonv1.TradingMode, timeout time.Duration) (map[string]float64, error) {
	out := map[string]float64{}
	seen := map[string]bool{}
	token := ""
	for i := 1; ; i++ {
		pctx, cancel := context.WithTimeout(ctx, timeout)
		// Identity travels in the x-user-id header (portfolio resolves the caller from it); this
		// background poller has no inbound header, so inject the account owner explicitly.
		pctx = metadata.AppendToOutgoingContext(pctx, "x-user-id", userID)
		resp, err := s.portfolio.ListPositions(pctx, &portfoliov1.ListPositionsRequest{
			AccountId: &accountID, TradingMode: mode,
			Page: &commonv1.PageRequest{PageSize: reconcilePositionsPageSize, PageToken: token},
		})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("page %d: list positions: %w", i, err)
		}
		next := resp.GetPage().GetNextPageToken()
		if len(resp.GetPositions()) == 0 && next != "" {
			return nil, fmt.Errorf("page %d: %w %q", i, errEmptyPageWithToken, next)
		}
		// Defense-in-depth against the keyset cursor: every token already sent is in seen.
		if next != "" && seen[next] {
			return nil, fmt.Errorf("page %d: %w %q", i, errRepeatedPageToken, next)
		}
		for _, p := range resp.GetPositions() {
			if _, dup := out[p.GetSymbol()]; dup {
				return nil, fmt.Errorf("page %d: %w %q", i, errDuplicateSymbol, p.GetSymbol())
			}
			out[p.GetSymbol()] = p.GetQty()
		}
		if next == "" {
			return out, nil
		}
		seen[next] = true
		token = next
	}
}

// unreachableRunKey suffixes an account id into its run of failed broker reads in reconcileCandidates.
const unreachableRunKey = ":unreachable"

// brokerReadFailed classifies one failed reconciliation read and reports whether the poll failed.
// Rejected credentials and a rate-limit refusal hold the run; a halted account is never counted.
func (s *TradingService) brokerReadFailed(ctx context.Context, accountID string, entry brokerPoolEntry, call string, err error, runTicks int) bool {
	switch {
	case errors.Is(err, broker.ErrInvalidCredentials):
		slog.WarnContext(ctx, "reconcileTick: broker rejected credentials; skipping account this tick", "account_id", accountID, "call", call)
		return false
	case errors.Is(err, broker.ErrRateLimited):
		slog.WarnContext(ctx, "reconcileTick: broker rate limited; skipping account this tick", "account_id", accountID, "call", call)
		return false
	}
	slog.WarnContext(ctx, "reconcileTick: "+call+" failed", "account_id", accountID, "error", err)
	if !s.isAccountHalted(accountID) && s.recordReconciliationCandidate(accountID+unreachableRunKey, runTicks) {
		s.blockUnreachable(ctx, accountID, entry)
	}
	return true
}

// blockUnreachable refuses new and replaced orders on accountID until a clean reconciliation tick.
// Lock order is brokersMu then haltedMu (as LoadBrokerPool); never take brokersMu under haltedMu.
func (s *TradingService) blockUnreachable(ctx context.Context, accountID string, entry brokerPoolEntry) {
	s.brokersMu.RLock()
	_, pooled := s.brokers[accountID]
	s.haltedMu.Lock()
	_, blocked := s.brokerUnreachable[accountID]
	set := pooled && !blocked && !s.halted[accountID]
	if set {
		if s.brokerUnreachable == nil {
			s.brokerUnreachable = make(map[string]time.Time)
		}
		s.brokerUnreachable[accountID] = time.Now().UTC()
	}
	s.haltedMu.Unlock()
	s.brokersMu.RUnlock()
	if !set {
		return
	}
	label := accountLabelFor(entry.displayName, accountID, entry.isPaper)
	s.emitConnectivityAlert(ctx, accountID, entry.userID, notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL, "Broker unreachable: "+label,
		fmt.Sprintf("Reconciliation could not read broker account %s. New and replaced orders on it are refused until the broker answers and the reconciliation check passes; cancel still works.", label))
	slog.ErrorContext(ctx, "account blocked: broker unreachable", "account_id", accountID)
}

// liftUnreachable ends the block after a clean tick; only the blocked to unblocked transition alerts.
func (s *TradingService) liftUnreachable(ctx context.Context, accountID string, entry brokerPoolEntry) {
	s.haltedMu.Lock()
	_, blocked := s.brokerUnreachable[accountID]
	delete(s.brokerUnreachable, accountID)
	s.haltedMu.Unlock()
	if !blocked {
		return
	}
	label := accountLabelFor(entry.displayName, accountID, entry.isPaper)
	s.emitConnectivityAlert(ctx, accountID, entry.userID, notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING, "Broker reachable again: "+label,
		fmt.Sprintf("Broker account %s answered and its reconciliation check passed. Orders on it are accepted again.", label))
	slog.InfoContext(ctx, "account unblocked: broker reachable again", "account_id", accountID)
}

func (s *TradingService) emitConnectivityAlert(ctx context.Context, accountID, ownerUserID string, severity notifyv1.AlertSeverity, title, body string) {
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      severity,
		Category:      "broker_connectivity",
		Title:         title,
		Body:          body,
		SourceService: "xstockstrat-trading",
		TargetUserId:  ownerUserID,
	})
	s.recordAlertEmit(ctx, alertKindConnectivity, err)
	if err != nil {
		slog.WarnContext(ctx, "broker connectivity alert failed", "account_id", accountID, "error", err)
	}
}

// clearUnreachable drops an account's run of failed reads and its block (resume, deregister).
func (s *TradingService) clearUnreachable(accountID string) {
	s.haltedMu.Lock()
	delete(s.brokerUnreachable, accountID)
	s.haltedMu.Unlock()
	s.clearReconciliationCandidate(accountID + unreachableRunKey)
}

func (s *TradingService) isBrokerUnreachable(accountID string) bool {
	s.haltedMu.Lock()
	defer s.haltedMu.Unlock()
	_, blocked := s.brokerUnreachable[accountID]
	return blocked
}

// brokerUnreachableErr refuses a new or replaced order on a blocked account. Callers check the halt
// first, so a halt error wins.
func (s *TradingService) brokerUnreachableErr(accountID string) error {
	if !s.isBrokerUnreachable(accountID) {
		return nil
	}
	hint := ""
	s.credStatusMu.Lock()
	if credentialsKnownInvalid(s.credStatus[accountID]) {
		hint = "; the broker rejected this account's credentials, replace them first"
	}
	s.credStatusMu.Unlock()
	return grpcstatus.Errorf(codes.FailedPrecondition,
		"broker unreachable for account %s: new and replaced orders are accepted again when the broker answers and the reconciliation check passes%s",
		s.accountLabel(accountID), hint)
}

func reconcilePositionSkipCause(err error) telemetry.ReconcileSkipOutcome {
	switch {
	case errors.Is(err, context.DeadlineExceeded) || grpcstatus.Code(err) == codes.DeadlineExceeded:
		return telemetry.ReconcileSkipDeadline
	case errors.Is(err, errEmptyPageWithToken), errors.Is(err, errRepeatedPageToken), errors.Is(err, errDuplicateSymbol):
		return telemetry.ReconcileSkipCursorInvalid
	default:
		return telemetry.ReconcileSkipRPCError
	}
}

// reconcileTick compares each routable account's open orders and positions against broker truth. A
// confirmed mismatch halts that account; unreachableTicks failed ticks in a row block it alone.
func (s *TradingService) reconcileTick(ctx context.Context, graceTicks, unreachableTicks int) {
	start := s.clock()
	s.brokersMu.RLock()
	brokerMap := make(map[string]brokerPoolEntry, len(s.brokers))
	for id, e := range s.brokers {
		// Accounts without a client have no broker to reconcile against — skip them.
		if !e.routable() {
			continue
		}
		brokerMap[id] = e
	}
	s.brokersMu.RUnlock()

	s.credStatusMu.Lock()
	credStatus := make(map[string]int32, len(s.credStatus))
	for id, st := range s.credStatus {
		credStatus[id] = st
	}
	s.credStatusMu.Unlock()

	timeout := brokerCallTimeout(s.cfgW)
	// The block fires on the nth failed tick in a row; n is never inside the mismatch grace window.
	runTicks := max(unreachableTicks, 1+max(graceTicks, 0)) - 1

	polled, failed := 0, 0
	for accountID, entry := range brokerMap {
		if credentialsKnownInvalid(credStatus[accountID]) {
			continue
		}
		// An already-halted account can't place new orders regardless of what this tick
		// finds (isAccountHalted gates PlaceOrder/ReplaceOrder), so poll it at a slower,
		// configurable cadence instead of the ordinary tick rate — cuts needless broker API
		// load while still eventually noticing broker-side drift on it.
		if s.isAccountHalted(accountID) && !s.shouldPollHaltedAccount(accountID, s.haltedPollInterval()) {
			continue
		}

		listCtx, cancel := context.WithTimeout(ctx, timeout)
		polled++
		brokerOrders, err := entry.client.ListOrders(listCtx)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if s.brokerReadFailed(ctx, accountID, entry, "ListOrders", err, runTicks) {
				failed++
			}
			continue
		}
		// Must run before the comparison, or the account halts over its own order. A newly linked order's
		// fill, position and bracket legs are known only after the next fill poll, so nothing is compared.
		if s.resolveUnknownIntents(ctx, accountID, entry, brokerOrders) {
			s.clearMismatchCandidates(accountID)
			continue
		}
		// clean stays true only while every read and lookup of this tick succeeded and no mismatch
		// was seen, one still inside its grace window included; only a clean tick lifts a block.
		clean := true
		mismatch := func(key string) bool {
			clean = false
			return s.recordReconciliationCandidate(key, graceTicks)
		}
		brokerByID := make(map[string]broker.BrokerOrder, len(brokerOrders))
		for _, bo := range brokerOrders {
			brokerByID[bo.BrokerOrderID] = bo
		}

		s.mu.Lock()
		var acctOrders []*tradingv1.Order
		for _, o := range s.orders {
			if o.AccountId == accountID && o.BrokerOrderId != "" {
				acctOrders = append(acctOrders, o)
			}
		}
		s.mu.Unlock()

		knownBrokerIDs := make(map[string]bool, len(acctOrders))
		for _, o := range acctOrders {
			knownBrokerIDs[o.BrokerOrderId] = true
			bo, found := brokerByID[o.BrokerOrderId]
			if !found {
				if isTerminalOrderStatus(o.Status) {
					continue // already reconciled to a terminal state; not a live mismatch
				}
				key := accountID + ":order:" + o.OrderId
				if mismatch(key) {
					s.emitReconciliationFinding(ctx, accountID, entry.userID, mismatchClassMissingBrokerOrder, o.OrderId, o.Qty-o.FilledQty, 0)
				}
				continue
			}
			// A quantity discrepancy is a genuine post-grace-window disagreement, never a
			// bare PARTIALLY_FILLED status alone (FR-2) — the grace window below is exactly
			// that carve-out: a fresh disagreement must persist across ticks before it counts.
			key := accountID + ":order:" + o.OrderId
			if bo.FilledQty != o.FilledQty {
				if mismatch(key) {
					s.emitReconciliationFinding(ctx, accountID, entry.userID, mismatchClassQuantityDiscrepancy, o.OrderId, o.FilledQty, bo.FilledQty)
				}
			} else {
				s.clearReconciliationCandidate(key)
			}
		}
		// s.orders is not the platform's full record (terminal orders are evicted from memory yet
		// stay in trading.orders), so before flagging an unmatched broker order as unknown_broker_order,
		// DB-ground it via KnownBrokerOrderIDs — memory alone misclassifies historical orders as foreign.
		var unmatchedBrokerIDs, lookupIDs []string
		legEntry := map[string]string{}
		for boID, bo := range brokerByID {
			if knownBrokerIDs[boID] {
				continue
			}
			if ignorableUnmatchedOrder(bo, entry.registeredAt) {
				s.clearReconciliationCandidate(accountID + ":order:" + boID)
				continue
			}
			unmatchedBrokerIDs = append(unmatchedBrokerIDs, boID)
			// An entry's legs are recorded at its complete fill; after that, or once a leg is changed at the
			// broker's own site, a leg without a record must halt.
			if bo.ParentOrderID != "" && bo.FilledQty == 0 && bo.Replaces == "" && brokerByID[bo.ParentOrderID].Status != "filled" {
				legEntry[boID] = bo.ParentOrderID
				lookupIDs = append(lookupIDs, bo.ParentOrderID)
			}
		}
		if len(unmatchedBrokerIDs) > 0 {
			dbKnown, lookupErr := s.reconcileOrderLookup.KnownBrokerOrderIDs(ctx, accountID, append(lookupIDs, unmatchedBrokerIDs...))
			if lookupErr != nil {
				// Fail-safe: a transient DB error skips this account's unknown-order check for the
				// tick (counters untouched) — never a false halt; a real foreign order re-evaluates next tick.
				slog.WarnContext(ctx, "reconcileTick: broker-order-id DB lookup failed; skipping unknown-order check this tick",
					"account_id", accountID, "error", lookupErr)
				clean = false
			} else {
				for _, boID := range unmatchedBrokerIDs {
					key := accountID + ":order:" + boID
					if entryID := legEntry[boID]; dbKnown[boID] || (entryID != "" && (knownBrokerIDs[entryID] || dbKnown[entryID])) {
						// Platform-placed, now terminal and evicted from memory — not a mismatch.
						// Clear any in-flight candidate so a prior tick's observation doesn't linger.
						s.clearReconciliationCandidate(key)
						continue
					}
					// An order the broker knows about that the platform has no record of at all —
					// detected regardless of fill state (AC-1), the primary reason ListOrders exists.
					if mismatch(key) {
						s.emitReconciliationFinding(ctx, accountID, entry.userID, mismatchClassUnknownBrokerOrder, boID, 0, brokerByID[boID].FilledQty)
					}
				}
			}
		}

		// Position-side comparison: catches a fully FILLED order's resulting position
		// disagreeing with the broker's own position — FILLED orders already dropped out of
		// the order-side loop above (the same terminal-status convention pollFills uses).
		posCtx, posCancel := context.WithTimeout(ctx, timeout)
		brokerPositions, posErr := entry.client.GetPositions(posCtx)
		posCancel()
		if posErr != nil {
			if ctx.Err() != nil {
				return
			}
			if s.brokerReadFailed(ctx, accountID, entry, "GetPositions", posErr, runTicks) {
				failed++
			}
			continue
		}
		// The broker answered both reads: the run restarts here, even if a platform read fails below.
		s.clearReconciliationCandidate(accountID + unreachableRunKey)
		tradingMode := commonv1.TradingMode_TRADING_MODE_PAPER
		if !entry.client.IsPaper() {
			tradingMode = commonv1.TradingMode_TRADING_MODE_LIVE
		}
		platformBySymbol, ppErr := s.listAccountPlatformPositions(ctx, accountID, entry.userID, tradingMode, timeout)
		if ppErr != nil {
			telemetry.RecordReconcilePositionSkip(ctx, reconcilePositionSkipCause(ppErr))
			slog.WarnContext(ctx, "reconcileTick: portfolio ListPositions failed", "account_id", accountID, "error", ppErr)
			continue // the broker side of this account is fine: not a failed poll, and no lift
		}
		// DB-ground the position side against trading.orders before halting (mirrors the order side's
		// KnownBrokerOrderIDs grounding). A broker position that disagrees with portfolio's projection
		// is not a foreign position if the platform's OWN net filled orders for that symbol already sum
		// to the broker qty — the projection is merely lagging (fill→ledger→portfolio) or was
		// transiently zeroed by an empty position-sync. Only a broker qty the platform's orders can't
		// account for is a genuine foreign position and halts. Lookup is scoped to the diverging symbols.
		var divergingSymbols []string
		for _, bp := range brokerPositions {
			if !qtyApproxEqual(platformBySymbol[bp.Symbol], bp.Quantity) {
				divergingSymbols = append(divergingSymbols, bp.Symbol)
			}
		}
		platformNetBySymbol := make(map[string]float64, len(divergingSymbols))
		skipPositionCheck := false
		if len(divergingSymbols) > 0 {
			netQty, netErr := s.reconcilePositionLookup.NetFilledQtyBySymbol(ctx, accountID, divergingSymbols)
			if netErr != nil {
				// Fail-safe: a DB lookup error skips this account's position-side check for the tick
				// (candidates untouched) — never a false halt; re-evaluated next tick. Mirrors the
				// order-side lookup-error path above. Intent resolution below still runs.
				slog.WarnContext(ctx, "reconcileTick: net-filled-qty DB lookup failed; skipping position check this tick",
					"account_id", accountID, "error", netErr)
				skipPositionCheck = true
				clean = false
			} else {
				platformNetBySymbol = netQty
			}
		}
		if !skipPositionCheck {
			for _, bp := range brokerPositions {
				key := accountID + ":pos:" + bp.Symbol
				platformQty := platformBySymbol[bp.Symbol]
				// Matches portfolio's projection, or is fully explained by the platform's own fills.
				if qtyApproxEqual(platformQty, bp.Quantity) || qtyApproxEqual(platformNetBySymbol[bp.Symbol], bp.Quantity) {
					s.clearReconciliationCandidate(key)
					continue
				}
				if mismatch(key) {
					s.emitReconciliationFinding(ctx, accountID, entry.userID, mismatchClassQuantityDiscrepancy, bp.Symbol, platformQty, bp.Quantity)
				}
			}
		}

		if clean {
			s.liftUnreachable(ctx, accountID, entry)
		}
	}

	s.logTick(ctx, telemetry.LoopReconciliation, start, polled, polled, failed)
}

// resolveUnknownIntents resolves each UNKNOWN-state order intent on this account against broker
// truth: first a ledger order_intent.late_response_conflict event (no emit site exists yet, so it
// never matches today); else an Alpaca-only ListOrders scan by the derived client-order-id nonce
// (IBKR never carries that tag); else no write — a genuinely inconclusive intent is never guessed.
// linked reports whether an order newly got its broker order id.
func (s *TradingService) resolveUnknownIntents(ctx context.Context, accountID string, entry brokerPoolEntry, brokerOrders []broker.BrokerOrder) (linked bool) {
	if s.orderIntentRepo == nil {
		return
	}
	unknownIntents, err := s.orderIntentRepo.ListUnknownForAccount(ctx, accountID)
	if err != nil {
		slog.WarnContext(ctx, "resolveUnknownIntents: ListUnknownForAccount failed", "account_id", accountID, "error", err)
		return
	}
	if len(unknownIntents) == 0 {
		return
	}
	// One bound for all ledger reads: a stuck ledger must not hold up the comparison that follows.
	ledgerCtx, cancelLedger := context.WithTimeout(ctx, ledgerEmitTimeout)
	defer cancelLedger()

	byClientOrderID := make(map[string]broker.BrokerOrder, len(brokerOrders))
	for _, bo := range brokerOrders {
		if bo.ClientOrderID != "" {
			byClientOrderID[bo.ClientOrderID] = bo
		}
	}
	isAlpaca := commonv1.BrokerType(entry.brokerType) == commonv1.BrokerType_BROKER_TYPE_ALPACA

	for _, intent := range unknownIntents {
		// 2a. First check: a late-broker-response conflict event, if 101 ever emits one.
		events, qerr := s.ledger.QueryEvents(ledgerCtx, &ledgerv1.QueryEventsRequest{
			StreamKey: fmt.Sprintf("order:%s", intent.OrderID),
			EventType: "order_intent.late_response_conflict",
		})
		if qerr != nil {
			slog.WarnContext(ctx, "resolveUnknownIntents: QueryEvents failed", "intent_id", intent.IntentID, "error", qerr)
		} else if len(events.Events) > 0 {
			payload := events.Events[0].Payload.AsMap()
			outcome, _ := payload["outcome"].(string)
			var newState int16
			switch outcome {
			case "rejected":
				newState = repository.IntentStateRejected
			case "completed":
				newState = repository.IntentStateCompleted
			default:
				continue // an unrecognized outcome literal is not a basis for a guess
			}
			resolved, rerr := s.orderIntentRepo.ResolveUnknownIntent(ctx, intent.IntentID, newState, nil)
			if rerr != nil {
				slog.WarnContext(ctx, "resolveUnknownIntents: ResolveUnknownIntent failed", "intent_id", intent.IntentID, "error", rerr)
				continue
			}
			if resolved {
				s.emitLedgerEvent(ctx, "order_intent.resolved_by_reconciliation", fmt.Sprintf("order:%s", intent.OrderID), "", map[string]interface{}{
					"intent_id": intent.IntentID, "order_id": intent.OrderID, "resolved_via": "late_response_conflict",
				})
			}
			continue
		}

		// 2b. Fallback: Alpaca-only broker-side scan by the derived client-order-id nonce.
		if !isAlpaca {
			continue // IBKR never carries a client-order-id to match against (2c: no write)
		}
		bo, found := byClientOrderID[broker.DeriveBrokerClientOrderID(intent.IntentID)]
		if !found {
			continue // 2c: genuinely inconclusive this tick — retried next tick, no guess
		}
		// The link is saved before the intent leaves UNKNOWN: nothing looks for the order after that.
		order, oerr := s.trackedOrder(ctx, intent.OrderID)
		if oerr != nil {
			slog.WarnContext(ctx, "resolveUnknownIntents: load order failed", "order_id", intent.OrderID, "error", oerr)
			continue
		}
		order, newLink := s.linkBrokerOrder(ctx, order, bo.BrokerOrderID)
		linked = linked || newLink
		if order.BrokerOrderId == bo.BrokerOrderID {
			if uerr := s.repo.UpsertOrder(ctx, order); uerr != nil {
				slog.WarnContext(ctx, "resolveUnknownIntents: save order failed", "order_id", order.OrderId, "error", uerr)
				continue
			}
		}
		status := alpacaStatusToProto(bo.Status)
		var newState int16
		switch status {
		case tradingv1.OrderStatus_ORDER_STATUS_REJECTED:
			newState = repository.IntentStateRejected
		case tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED:
			continue // an unrecognized/transient broker status is not a basis for a guess
		default:
			newState = repository.IntentStateCompleted
		}
		resolved, rerr := s.orderIntentRepo.ResolveUnknownIntent(ctx, intent.IntentID, newState, nil)
		if rerr != nil {
			slog.WarnContext(ctx, "resolveUnknownIntents: ResolveUnknownIntent failed", "intent_id", intent.IntentID, "error", rerr)
			continue
		}
		if resolved {
			s.emitLedgerEvent(ctx, "order_intent.resolved_by_reconciliation", fmt.Sprintf("order:%s", intent.OrderID), "", map[string]interface{}{
				"intent_id": intent.IntentID, "order_id": intent.OrderID, "resolved_via": "alpaca_list_orders_fallback",
			})
		}
	}
	return linked
}

// StartPositionSyncPoller polls all registered broker accounts for positions and emits ledger
// events. Interval is live-reloaded from trading.position_sync.interval_ms (default 300000 ms).
func (s *TradingService) StartPositionSyncPoller(ctx context.Context) {
	const defaultIntervalMs = 300000.0
	currentInterval := time.Duration(defaultIntervalMs) * time.Millisecond
	ticker := time.NewTicker(currentInterval)
	defer ticker.Stop()
	// lastOK is the time of the most recent cycle that emitted at least one
	// account.positions.synced event; the watchdog uses it to detect a silent stall.
	var lastOK time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			synced, skipped, failed := s.syncPositions(ctx)
			if synced > 0 {
				lastOK = time.Now()
			}
			// Heartbeat: make a healthy sync loop observable and a stalled one diagnosable
			// from logs alone (a silent stall otherwise looks identical to a healthy idle service).
			slog.InfoContext(ctx, "position sync cycle complete",
				"accounts_synced", synced, "accounts_skipped", skipped, "accounts_failed", failed)
			// Watchdog: accounts registered but none synced for several intervals. lastOK stays
			// zero until the first successful sync, guarding against a false positive before then.
			if synced == 0 && (skipped > 0 || failed > 0) && !lastOK.IsZero() {
				if stale := time.Since(lastOK); stale > 3*currentInterval {
					slog.WarnContext(ctx, "position sync stalled: no account has synced recently",
						"stale_for", stale.Round(time.Second).String(),
						"accounts_skipped", skipped, "accounts_failed", failed)
				}
			}
			intervalMs := s.cfgW.GetFloat("position_sync.interval_ms", defaultIntervalMs)
			if intervalMs > 0 {
				newInterval := time.Duration(intervalMs) * time.Millisecond
				if newInterval != currentInterval {
					currentInterval = newInterval
					ticker.Reset(currentInterval)
				}
			}
		}
	}
}

// syncPositions polls every registered broker account for positions and balance, emits the
// ledger snapshots, and returns per-cycle counts (synced/skipped/failed) for the heartbeat.
func (s *TradingService) syncPositions(ctx context.Context) (synced, skipped, failed int) {
	type syncAccount struct {
		client broker.Broker
		userID string
	}
	s.brokersMu.RLock()
	accounts := make(map[string]syncAccount, len(s.brokers))
	for id, e := range s.brokers {
		// Offline accounts have a nil client — their positions self-heal from ConfirmOrder's
		// account.positions.synced emit; a live account pooled with live trading off has none either.
		if !e.routable() {
			continue
		}
		accounts[id] = syncAccount{client: e.client, userID: e.userID}
	}
	s.brokersMu.RUnlock()

	// Snapshot credential health so known-INVALID accounts are skipped — GetPositions on them
	// just 401s every cycle. The credential-health poller flips them back to OK once fixed.
	s.credStatusMu.Lock()
	credStatus := make(map[string]int32, len(s.credStatus))
	for id, st := range s.credStatus {
		credStatus[id] = st
	}
	s.credStatusMu.Unlock()

	for accountID, acct := range accounts {
		if credentialsKnownInvalid(credStatus[accountID]) {
			s.warnCredSkip(accountID)
			skipped++
			continue
		}
		if s.syncAccountPositions(ctx, accountID, acct.client, acct.userID) {
			synced++
		} else {
			failed++
		}
	}
	return synced, skipped, failed
}

// syncAccountPositions fetches one account's positions and balance and emits the
// account.positions.synced / account.balance.synced snapshots. Every broker call is under an
// explicit per-call deadline so a black-holed connection can't wedge the poller. Returns true
// once positions are emitted; balance is best-effort and its failure does not flip the result.
func (s *TradingService) syncAccountPositions(ctx context.Context, accountID string, client broker.Broker, userID string) bool {
	timeout := brokerCallTimeout(s.cfgW)

	posCtx, cancel := context.WithTimeout(ctx, timeout)
	positions, err := client.GetPositions(posCtx)
	cancel()
	if err != nil {
		slog.WarnContext(ctx, "syncPositions: GetPositions failed", "account_id", accountID, "error", err)
		return false
	}

	tradingMode := "TRADING_MODE_LIVE"
	if client.IsPaper() {
		tradingMode = "TRADING_MODE_PAPER"
	}
	// structpb.NewStruct only accepts []interface{}, not typed slices.
	posEntries := make([]interface{}, len(positions))
	for i, p := range positions {
		posEntries[i] = map[string]interface{}{
			"symbol":   p.Symbol,
			"qty":      p.Quantity,
			"avg_cost": p.AvgCost,
			// Broker mark-to-market valuation — portfolio reconciles against the broker's
			// authoritative equity instead of marketdata mid-quotes (a basis that never ties out).
			"current_price":   p.CurrentPrice,
			"market_value":    p.MarketValue,
			"unrealized_pl":   p.UnrealizedPnl,
			"unrealized_plpc": p.UnrealizedPnlPct,
			// Today's (intraday) P&L — change since the previous close. Carried so the
			// positions table can show "Today's P/L" distinct from total unrealized P&L.
			"day_pnl":     p.DayPnl,
			"day_pnl_pct": p.DayPnlPct,
		}
	}
	s.emitLedgerEvent(ctx, "account.positions.synced", fmt.Sprintf("account:%s", accountID), userID, map[string]interface{}{
		"account_id":   accountID,
		"user_id":      userID,
		"trading_mode": tradingMode,
		"positions":    posEntries,
	})

	// Sync the account balance snapshot (cash, buying power, equity) alongside
	// positions. Best-effort: a balance fetch failure must not block position sync.
	balCtx, cancelBal := context.WithTimeout(ctx, timeout)
	bal, err := client.GetAccount(balCtx)
	cancelBal()
	if err != nil {
		slog.WarnContext(ctx, "syncPositions: GetAccount failed", "account_id", accountID, "error", err)
		return true
	}
	s.emitLedgerEvent(ctx, "account.balance.synced", fmt.Sprintf("account:%s", accountID), userID, map[string]interface{}{
		"account_id":   accountID,
		"user_id":      userID,
		"trading_mode": tradingMode,
		"cash":         bal.Cash,
		"buying_power": bal.BuyingPower,
		"equity":       bal.Equity,
		"last_equity":  bal.LastEquity,
	})
	return true
}

// brokerCallTimeout is the sole reader of trading.broker.timeout_ms (default 5000 ms, ≤0 → default).
func brokerCallTimeout(cfgW *config.Watcher) time.Duration {
	ms := cfgW.GetFloat("broker.timeout_ms", 5000)
	if ms <= 0 {
		ms = 5000
	}
	return time.Duration(ms) * time.Millisecond
}

func (s *TradingService) brokerTimeout() time.Duration {
	return brokerCallTimeout(s.cfgW)
}

// alpacaRateLimitBudget is the sole reader of trading.broker.adaptive_rate_limit_enabled (explicit true
// default); the Alpaca client calls it before every request, so the kill switch is live.
func (s *TradingService) alpacaRateLimitBudget() time.Duration {
	return rateLimitBudget(s.cfgW.GetBool("broker.adaptive_rate_limit_enabled", true), brokerCallTimeout(s.cfgW), staleThreshold(s.cfgW))
}

// ibkrTiming is the IBKR LST session lifecycle from the ibkr.* keys, read live on every use (≤0 → default).
func (s *TradingService) ibkrTiming() broker.IBKRTiming {
	ms := func(key string, def int64) time.Duration {
		v := s.cfgW.GetInt(key, def)
		if v <= 0 {
			v = def
		}
		return time.Duration(v) * time.Millisecond
	}
	return broker.IBKRTiming{
		LSTRefreshMargin:  ms("ibkr.lst_refresh_margin_ms", 60000),
		HandshakeTimeout:  ms("ibkr.handshake_timeout_ms", 10000),
		ReauthMinInterval: ms("ibkr.reauth_min_interval_ms", 30000),
	}
}

// isUncertainBrokerOutcome reports a broker call that may have been processed (timeout or a failed
// resend), so the order must stay PENDING for reclaim instead of being marked REJECTED.
func isUncertainBrokerOutcome(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) ||
		errors.Is(err, broker.ErrOutcomeUncertain)
}

// haltedPollInterval is how often reconcileTick re-polls an already-halted account's broker
// state (trading.reconciliation.halted_poll_interval_ms, default 300000 ms / 5 min), read live.
func (s *TradingService) haltedPollInterval() float64 {
	return s.cfgW.GetFloat("reconciliation.halted_poll_interval_ms", 300000)
}

// credSkipLogInterval throttles the per-account "skipping invalid credentials"
// warning so a persistently invalid account is visible without logging every cycle.
const credSkipLogInterval = 15 * time.Minute

// warnCredSkip logs a skipped-for-invalid-credentials account, throttled per credSkipLogInterval.
// Called only from the single-goroutine position-sync poller, so credSkipLoggedAt needs no lock.
func (s *TradingService) warnCredSkip(accountID string) {
	now := time.Now()
	if last, ok := s.credSkipLoggedAt[accountID]; ok && now.Sub(last) < credSkipLogInterval {
		return
	}
	s.credSkipLoggedAt[accountID] = now
	slog.Warn("position sync skipping account: broker credentials marked invalid; re-enter credentials to resume position/balance sync",
		"account_id", accountID)
}

// RegisterBrokerAccount registers a new broker account, encrypts credentials, and adds it to the pool.
// The mode comes from req.TradingMode and never changes afterwards (req.IsPaper is ignored).
func (s *TradingService) RegisterBrokerAccount(ctx context.Context, req *tradingv1.RegisterBrokerAccountRequest, userID string) (*tradingv1.BrokerAccount, error) {
	if userID == "" {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, missingCallerMsg)
	}
	// Must stay above every validation call, encryption and write.
	if req.TradingMode != commonv1.TradingMode_TRADING_MODE_PAPER && req.TradingMode != commonv1.TradingMode_TRADING_MODE_LIVE {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "trading_mode is required: TRADING_MODE_PAPER or TRADING_MODE_LIVE")
	}
	isPaper := req.TradingMode == commonv1.TradingMode_TRADING_MODE_PAPER
	if !isPaper {
		if err := middleware.RequireTradingScope(ctx); err != nil {
			return nil, err
		}
		if err := s.requireLiveTrading(true); err != nil {
			return nil, err
		}
	}
	// Offline account: no credentials, no broker client. Skip the encrypt/instantiate/validate
	// path and persist with credentials_enc = NULL (migration 008 made the column nullable).
	if req.BrokerType == commonv1.BrokerType_BROKER_TYPE_OFFLINE {
		accountID := uuid.NewString()
		rec := &repository.BrokerAccountRecord{
			ID:          accountID,
			DisplayName: req.DisplayName,
			BrokerType:  int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE),
			IsPaper:     isPaper,
			IsActive:    true,
			UserID:      userID,
			// CredentialsEnc left nil → SQL NULL; CredentialStatus stays UNSPECIFIED.
		}
		if err := s.accountRepo.CreateBrokerAccount(ctx, rec); err != nil {
			return nil, grpcstatus.Errorf(codes.Internal, "create offline account: %v", err)
		}
		// Pool entry with a nil client tags this account OFFLINE so every broker poller skips it.
		s.brokersMu.Lock()
		s.brokers[accountID] = brokerPoolEntry{client: nil, brokerType: int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE), userID: userID, isPaper: rec.IsPaper, displayName: rec.DisplayName}
		s.brokersMu.Unlock()
		s.recordLiveRegistration(ctx, rec)
		return s.protoAccount(rec), nil
	}

	if !json.Valid([]byte(req.CredentialsJson)) {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "credentials_json is not valid JSON")
	}
	if req.BrokerType == commonv1.BrokerType_BROKER_TYPE_IBKR {
		if err := validateIBKRCreds(req.CredentialsJson, isPaper); err != nil {
			return nil, err
		}
	}

	encCreds, err := repository.EncryptCredentials(s.encKey, []byte(req.CredentialsJson))
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "encrypt credentials: %v", err)
	}

	accountID := uuid.NewString()
	rec := &repository.BrokerAccountRecord{
		ID:             accountID,
		DisplayName:    req.DisplayName,
		BrokerType:     int32(req.BrokerType),
		IsPaper:        isPaper,
		IsActive:       true,
		UserID:         userID,
		CredentialsEnc: encCreds,
	}
	if err := s.accountRepo.CreateBrokerAccount(ctx, rec); err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "create broker account: %v", err)
	}
	s.recordLiveRegistration(ctx, rec)

	b, err := s.instantiateBrokerLocked(rec, []byte(req.CredentialsJson))
	if err != nil {
		slog.WarnContext(ctx, "RegisterBrokerAccount: broker instantiation failed", "account_id", accountID, "error", err)
	} else {
		s.brokersMu.Lock()
		s.brokers[accountID] = brokerPoolEntry{client: b, brokerType: int32(req.BrokerType), userID: userID, isPaper: rec.IsPaper, displayName: rec.DisplayName, registeredAt: rec.CreatedAt}
		s.brokersMu.Unlock()
		// Validate immediately so the UI gets an accurate status without waiting
		// for the next health poll. Best-effort: failures only affect status.
		rec.CredentialStatus, rec.CredentialCheckedAt = s.validateAndRecordCredential(ctx, accountID, b)
		// Positions held at registration must reach portfolio before reconciliation compares them.
		if req.BrokerType != commonv1.BrokerType_BROKER_TYPE_IBKR && !credentialsKnownInvalid(rec.CredentialStatus) {
			go s.syncAccountPositions(context.WithoutCancel(ctx), accountID, b, userID)
		}
	}

	return s.protoAccount(rec), nil
}

// recordLiveRegistration writes account.live_registered and alerts the owner for a live account only.
// Detached and best-effort: it never fails or delays the registration, and carries no credential.
func (s *TradingService) recordLiveRegistration(ctx context.Context, rec *repository.BrokerAccountRecord) {
	if rec.IsPaper {
		return
	}
	go func(ctx context.Context) {
		label := accountLabelFor(rec.DisplayName, rec.ID, false)
		s.emitLedgerEvent(ctx, "account.live_registered", fmt.Sprintf("account:%s", rec.ID), rec.UserID, map[string]interface{}{
			"account_id":   rec.ID,
			"user_id":      rec.UserID,
			"display_name": rec.DisplayName,
			"broker_type":  commonv1.BrokerType(rec.BrokerType).String(),
			"trading_mode": commonv1.TradingMode_TRADING_MODE_LIVE.String(),
		})
		alertCtx, cancel := context.WithTimeout(ctx, ledgerEmitTimeout)
		_, err := s.notify.EmitAlert(alertCtx, &notifyv1.EmitAlertRequest{
			Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING,
			Category:      "account",
			Title:         fmt.Sprintf("Live account registered: %s", label),
			Body:          fmt.Sprintf("%s account %s was registered as live: its orders trade real money.", brokerTypeLabel(rec.BrokerType), label),
			SourceService: "xstockstrat-trading",
			TargetUserId:  rec.UserID,
		})
		cancel()
		s.recordAlertEmit(ctx, alertKindAccount, err)
		if err != nil {
			slog.WarnContext(ctx, "live registration: emit alert failed", "account_id", rec.ID, "error", err)
		}
	}(context.WithoutCancel(ctx))
}

// UpdateBrokerAccountCredentials replaces the stored API secrets for an existing
// account, re-instantiates its broker client, and re-validates the credentials.
func (s *TradingService) UpdateBrokerAccountCredentials(ctx context.Context, accountID, callerUserID, credentialsJSON string) (*tradingv1.BrokerAccount, error) {
	if callerUserID == "" {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, missingCallerMsg)
	}
	if !json.Valid([]byte(credentialsJSON)) {
		return nil, grpcstatus.Errorf(codes.InvalidArgument, "credentials_json is not valid JSON")
	}
	rec, err := s.accountRepo.GetBrokerAccount(ctx, accountID)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.NotFound, "account %s not found: %v", accountID, err)
	}
	if rec.UserID != callerUserID {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, "account %s does not belong to caller", accountID)
	}
	if !rec.IsActive {
		return nil, grpcstatus.Errorf(codes.NotFound, "account %s not found", accountID)
	}
	if !rec.IsPaper {
		if err := middleware.RequireTradingScope(ctx); err != nil {
			return nil, err
		}
		if err := s.requireLiveTrading(true); err != nil {
			return nil, err
		}
	}
	// Offline accounts (feature 157) have no credentials to update.
	if rec.BrokerType == int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) {
		return nil, grpcstatus.Errorf(codes.FailedPrecondition, "offline accounts have no broker credentials to update")
	}
	if rec.BrokerType == int32(commonv1.BrokerType_BROKER_TYPE_IBKR) {
		if err := validateIBKRCreds(credentialsJSON, rec.IsPaper); err != nil {
			return nil, err
		}
	}

	encCreds, err := repository.EncryptCredentials(s.encKey, []byte(credentialsJSON))
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "encrypt credentials: %v", err)
	}
	if err := s.accountRepo.UpdateCredentials(ctx, accountID, encCreds); err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "update credentials: %v", err)
	}
	rec.CredentialsEnc = encCreds
	rec.CredentialStatus = 0
	rec.CredentialCheckedAt = nil
	// Mirror UpdateCredentials' status reset in the cache so the re-validation below always
	// writes the fresh status, even when it matches the pre-update value.
	s.credStatusMu.Lock()
	s.credStatus[accountID] = 0
	s.credStatusMu.Unlock()

	b, err := s.instantiateBrokerLocked(rec, []byte(credentialsJSON))
	if err != nil {
		slog.WarnContext(ctx, "UpdateBrokerAccountCredentials: broker instantiation failed", "account_id", accountID, "error", err)
	} else {
		s.brokersMu.Lock()
		s.brokers[accountID] = brokerPoolEntry{client: b, brokerType: rec.BrokerType, userID: rec.UserID, isPaper: rec.IsPaper, displayName: rec.DisplayName, registeredAt: rec.CreatedAt}
		s.brokersMu.Unlock()
		// Deregistration writes the row before it leaves the pool: an update that raced it must not revive the entry.
		if cur, gErr := s.accountRepo.GetBrokerAccount(ctx, accountID); gErr == nil && cur != nil && !cur.IsActive {
			s.brokersMu.Lock()
			delete(s.brokers, accountID)
			s.brokersMu.Unlock()
			return nil, grpcstatus.Errorf(codes.NotFound, "account %s not found", accountID)
		}
		rec.CredentialStatus, rec.CredentialCheckedAt = s.validateAndRecordCredential(ctx, accountID, b)
	}

	return s.protoAccount(rec), nil
}

// GetTradingEnvironment reports the deployment's name; paper or live belongs to each account.
func (s *TradingService) GetTradingEnvironment(_ context.Context) *tradingv1.GetTradingEnvironmentResponse {
	return &tradingv1.GetTradingEnvironmentResponse{ApplicationEnv: s.cfg.ApplicationEnv, LiveTradingEnabled: s.liveTradingEnabled()}
}

// validateAndRecordCredential validates credentials and persists the resulting status (best-effort).
// The DB write is skipped when the status is unchanged (s.credStatus), so steady-state polling is DB-free.
func (s *TradingService) validateAndRecordCredential(ctx context.Context, accountID string, b broker.Broker) (int32, *time.Time) {
	valCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	status := credentialStatusFromError(b.ValidateCredentials(valCtx))
	checkedAt := time.Now().UTC()

	s.credStatusMu.Lock()
	prev, seen := s.credStatus[accountID]
	changed := !seen || prev != status
	s.credStatus[accountID] = status
	s.credStatusMu.Unlock()

	if changed {
		logCredentialStatusTransition(accountID, seen, prev, status)
		if err := s.accountRepo.UpdateCredentialStatus(context.WithoutCancel(ctx), accountID, status, checkedAt); err != nil {
			slog.WarnContext(ctx, "validateAndRecordCredential: persist status failed", "account_id", accountID, "error", err)
			// Roll back the cached value so the next check retries the write.
			s.credStatusMu.Lock()
			if seen {
				s.credStatus[accountID] = prev
			} else {
				delete(s.credStatus, accountID)
			}
			s.credStatusMu.Unlock()
		}
	}
	return status, &checkedAt
}

// credentialHealthDefaultIntervalMs is the fallback poll interval when the config
// key trading.credential_health.interval_ms is unset.
const credentialHealthDefaultIntervalMs = 300000.0

// credentialHealthDisabledRecheck is how often the poller re-reads config while
// disabled (interval_ms <= 0), so it can resume without a restart.
const credentialHealthDisabledRecheck = 60 * time.Second

// maxConcurrentCredentialChecks bounds how many broker validations run in
// parallel per poll cycle, so a large pool cannot exhaust connections.
const maxConcurrentCredentialChecks = 8

// StartCredentialHealthPoller periodically re-validates every registered account's credentials.
// Interval is trading.credential_health.interval_ms (default 300000 ms), read live; <= 0 pauses
// the poller while it keeps re-reading config so it can be re-enabled without a restart.
func (s *TradingService) StartCredentialHealthPoller(ctx context.Context) {
	for {
		intervalMs := s.cfgW.GetFloat("credential_health.interval_ms", credentialHealthDefaultIntervalMs)

		wait := credentialHealthDisabledRecheck
		if intervalMs > 0 {
			wait = time.Duration(intervalMs) * time.Millisecond
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
			if intervalMs > 0 {
				s.checkCredentialHealth(ctx)
			} else {
				telemetry.LogTickOK(ctx, telemetry.LoopCredentialHealth, 0, tickStateDisabled)
			}
		}
	}
}

// checkCredentialHealth validates every pooled account's credentials concurrently
// (bounded by maxConcurrentCredentialChecks) and records any status changes.
func (s *TradingService) checkCredentialHealth(ctx context.Context) {
	start := s.clock()
	s.brokersMu.RLock()
	brokerMap := make(map[string]broker.Broker, len(s.brokers))
	for id, e := range s.brokers {
		// Accounts without a client are skipped so the health poller never dereferences nil or
		// reports a spurious credential status.
		if !e.routable() {
			continue
		}
		brokerMap[id] = e.client
	}
	s.brokersMu.RUnlock()

	sem := make(chan struct{}, maxConcurrentCredentialChecks)
	var wg sync.WaitGroup
	var unknown atomic.Int64
	for accountID, b := range brokerMap {
		wg.Add(1)
		sem <- struct{}{}
		go func(accountID string, b broker.Broker) {
			defer wg.Done()
			defer func() { <-sem }()
			if st, _ := s.validateAndRecordCredential(ctx, accountID, b); st == int32(tradingv1.CredentialStatus_CREDENTIAL_STATUS_UNKNOWN) {
				unknown.Add(1)
			}
		}(accountID, b)
	}
	wg.Wait()
	n := len(brokerMap)
	s.logTick(ctx, telemetry.LoopCredentialHealth, start, n, n, int(unknown.Load()))
}

// ── Per-account automated halt (feature 030) ────────────────────────────────────

// isAccountHalted reports whether the given account has an active automated halt.
func (s *TradingService) isAccountHalted(accountID string) bool {
	s.haltedMu.Lock()
	defer s.haltedMu.Unlock()
	return s.halted[accountID]
}

// shouldPollHaltedAccount throttles reconcileTick's broker poll of an already-halted account to
// intervalMs, recording now as last-polled whenever it returns true. intervalMs <= 0 always polls.
func (s *TradingService) shouldPollHaltedAccount(accountID string, intervalMs float64) bool {
	now := time.Now()
	s.haltedMu.Lock()
	defer s.haltedMu.Unlock()
	return pollAllowedLocked(&s.haltedLastPolled, accountID, intervalMs, now)
}

// pollAllowedLocked throttles one account's polls over last to intervalMs, stamping now whenever it
// returns true; intervalMs <= 0 always polls. The caller holds haltedMu.
func pollAllowedLocked(last *map[string]time.Time, accountID string, intervalMs float64, now time.Time) bool {
	if intervalMs > 0 {
		if t, seen := (*last)[accountID]; seen && now.Sub(t) < time.Duration(intervalMs)*time.Millisecond {
			return false
		}
	}
	if *last == nil {
		*last = make(map[string]time.Time)
	}
	(*last)[accountID] = now
	return true
}

// haltReason returns the last-recorded reason for an account's halt (empty if none).
func (s *TradingService) haltReason(accountID string) string {
	s.haltedMu.Lock()
	defer s.haltedMu.Unlock()
	return s.haltReasons[accountID]
}

// haltAccount sets the in-memory halt flag first (mutex not held across the DB round-trip), then
// the bounded DB write — the flag is never rolled back on a write failure (fail-safe: a halt must
// never be undone by a persistence hiccup). An already-halted account short-circuits before the
// write/alert/log so a repeated finding can't re-fire them.
func (s *TradingService) haltAccount(ctx context.Context, accountID, ownerUserID, reason string, haltSource int32) (haltedNow bool) {
	now := time.Now().UTC()
	s.haltedMu.Lock()
	if s.halted[accountID] {
		s.haltedMu.Unlock()
		return false
	}
	s.halted[accountID] = true
	s.haltReasons[accountID] = reason
	delete(s.brokerUnreachable, accountID)
	// Start the halted-account poll cooldown now, else reconcileTick polls at full rate for one
	// more tick before shouldPollHaltedAccount's first observation kicks in.
	s.haltedLastPolled[accountID] = now
	s.haltedMu.Unlock()
	s.clearReconciliationCandidate(accountID + unreachableRunKey)

	dbCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.accountRepo.UpdateHaltStatus(dbCtx, accountID, true, reason, &now, haltSource); err != nil {
		slog.WarnContext(ctx, "haltAccount: persist halt failed", "account_id", accountID, "error", err)
	}

	if ownerUserID == "" {
		slog.WarnContext(ctx, "alert owner unresolved", "account_id", accountID, "alert_kind", string(alertKindHalt))
	}
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL,
		Category:      "halt",
		Title:         fmt.Sprintf("Account halted: %s", s.accountLabel(accountID)),
		Body:          fmt.Sprintf("Account %s was automatically halted: %s", s.accountLabel(accountID), reason),
		SourceService: "xstockstrat-trading",
		TargetUserId:  ownerUserID,
	})
	s.recordAlertEmit(ctx, alertKindHalt, err)
	if err != nil {
		slog.WarnContext(ctx, "haltAccount: emit alert failed", "account_id", accountID, "error", err)
	}
	slog.ErrorContext(ctx, "account halted", "account_id", accountID, "reason", reason)
	return true
}

// What an expired bracket's halt says about its closing order.
const (
	noOrderSent         = "No order was sent"
	closingNotConfirmed = "The closing order was refused or not confirmed"
	closingDidNotClose  = "The closing order did not close the position"
)

// expiredBracketReason is the halt reason, the bracket's fail reason and the bracket alert text for an
// expired bracket: the entry order id, whether an order was sent, and the cause.
const expiredBracketReason = "bracket protection expired for entry order %s. " +
	"%s (%v). The position may be unprotected. Check it at the broker. " +
	"Then ask an admin to resume the account and close or protect the position through xstockstrat. " +
	"A stop or take-profit still working at the broker can block the closing order or fire after it: " +
	"cancel it there just before you close the position. " +
	"In an emergency act at the broker directly, but an order placed there is unknown to xstockstrat and will halt the account again."

// expiredEntryState is what the broker proves about the entry of an expired bracket.
type expiredEntryState int

const (
	expiredEntryUnproven expiredEntryState = iota
	expiredEntryProtected
	expiredEntryFlat
	expiredEntryClosing // a closing order works at the broker
	expiredEntryUnprotected
)

// expiredEntryRecheck is how long a working closing order is left alone before the broker is asked again.
const expiredEntryRecheck = time.Minute

// expiredEntryCloseID must not change between releases: it is how a bracket's closing order is found after a
// restart, and how the intent table (a UUID column) and the broker refuse a second one.
func expiredEntryCloseID(bracketID string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("bracket-close:"+bracketID)).String()
}

// protectExpiredEntry closes what the entry of an expired Alpaca bracket bought when the broker proves that no
// stop works for it. It halts the account when that cannot be proved or the closing order fails.
func (s *TradingService) protectExpiredEntry(ctx context.Context, bracket *repository.OrderBracketRecord, accountEntry brokerPoolEntry) {
	if next, seen := s.expiredBrackets.Load(bracket.ID); seen && time.Now().Before(next.(time.Time)) {
		return
	}
	s.expiredBrackets.Store(bracket.ID, time.Time{})
	sent, outcome := noOrderSent, "unproven"
	var err error
	for attempt := 0; attempt <= int(s.cfgW.GetFloat("order.max_retries", 3)); attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(s.cfgW.GetFloat("order.retry_delay_ms", 500)) * time.Millisecond)
		}
		var found expiredEntry
		found, err = s.checkExpiredEntry(ctx, bracket, accountEntry)
		if found.closed {
			sent, outcome = closingDidNotClose, "halted"
		}
		if err == nil && found.state != expiredEntryUnprotected {
			s.settleExpiredEntry(ctx, bracket, found)
			return
		}
		if err == nil {
			sent, outcome = closingNotConfirmed, "halted"
			err = s.closeExpiredEntry(ctx, bracket, accountEntry, found)
			s.haltRateLimitedFlatten(ctx, bracket, accountEntry.userID, err)
			if err == nil {
				// The bracket stays expired until the order fills.
				s.expiredBrackets.Store(bracket.ID, time.Now().Add(expiredEntryRecheck))
				slog.WarnContext(ctx, "flattenAndHalt: closing order sent", "account_id", bracket.AccountID, "order_id", bracket.OrderID, "symbol", found.symbol, "qty", found.qty)
				return
			}
		}
		slog.WarnContext(ctx, "flattenAndHalt: attempt failed", "account_id", bracket.AccountID, "order_id", bracket.OrderID, "attempt", attempt, "error", err)
		// IBKR lists the orders of its session only, so a stop that is not listed may still work.
		if commonv1.BrokerType(accountEntry.brokerType) != commonv1.BrokerType_BROKER_TYPE_ALPACA {
			break
		}
	}
	telemetry.RecordFlattenOutcome(ctx, outcome)
	if s.haltRateLimitedFlatten(ctx, bracket, accountEntry.userID, err) {
		return
	}
	s.haltForExpiredBracket(ctx, bracket, accountEntry.userID, sent, err)
}

// expiredEntry is the answer of checkExpiredEntry. symbol, side and qty describe the closing order to send.
type expiredEntry struct {
	state                expiredEntryState
	order                *tradingv1.Order
	stopID, takeProfitID string
	closed               bool // an earlier closing order reached the broker
	symbol               string
	side                 tradingv1.OrderSide
	qty                  float64
}

// checkExpiredEntry must return an error for everything it cannot prove: any other answer ends in an order at
// market or in a bracket nobody looks at again. The broker's own list and positions are the only proof.
func (s *TradingService) checkExpiredEntry(ctx context.Context, bracket *repository.OrderBracketRecord, accountEntry brokerPoolEntry) (expiredEntry, error) {
	var found expiredEntry
	if commonv1.BrokerType(accountEntry.brokerType) != commonv1.BrokerType_BROKER_TYPE_ALPACA {
		return found, errors.New("this broker cannot prove that no stop works")
	}
	s.mu.Lock()
	order := s.orders[bracket.OrderID]
	s.mu.Unlock()
	if order == nil {
		dbCtx, cancelDB := context.WithTimeout(ctx, 5*time.Second)
		defer cancelDB()
		var err error
		if order, err = s.repo.GetOrder(dbCtx, bracket.OrderID); err != nil {
			return found, fmt.Errorf("the stored entry order could not be read: %w", err)
		}
	}
	found.order = order
	listCtx, cancelList := s.alpacaCallContext(ctx, accountEntry)
	defer cancelList()
	listed, err := accountEntry.client.ListOrders(listCtx)
	if err != nil {
		return found, fmt.Errorf("the orders could not be read at the broker: %w", err)
	}
	byID := ordersByID(listed)
	// The list is newest first and may be cut off: holding the entry, it holds every order sent after it.
	entry, ok := byID[order.BrokerOrderId]
	if !ok || entry.Symbol == "" || entry.Side == "" {
		return found, errors.New("the broker does not list the entry order")
	}
	ended := func(status string) bool { return status == "canceled" || finishedBrokerStatus(status) }
	open := func(status string) bool { return !ended(status) && status != "replaced" }

	closeClientID := broker.DeriveBrokerClientOrderID(expiredEntryCloseID(bracket.ID))
	closings := map[string]bool{}
	s.expiredBrackets.Range(func(id, _ any) bool {
		closings[broker.DeriveBrokerClientOrderID(expiredEntryCloseID(id.(string)))] = true
		return true
	})
	works, otherWorks, soldElsewhere := false, "", false
	exits, protecting := map[string]float64{}, map[string]bool{} // by the entry of another bracket
	for _, o := range listed {
		if o.Symbol != entry.Symbol || o.Side == entry.Side || o.ParentOrderID == entry.BrokerOrderID {
			continue
		}
		ours := closings[o.ClientOrderID]
		if byID[o.ParentOrderID] != nil {
			exits[o.ParentOrderID] += o.FilledQty
			protecting[o.ParentOrderID] = protecting[o.ParentOrderID] || open(o.Status)
			continue
		}
		switch {
		case o.ClientOrderID == closeClientID && o.Status == "filled":
			found.closed, found.state = true, expiredEntryFlat
			return found, nil
		case o.ClientOrderID == closeClientID && !open(o.Status):
			found.closed = true
			return found, fmt.Errorf("it ended as %q with %g of %g shares filled", o.Status, o.FilledQty, o.Qty)
		case open(o.Status) && ours:
			works = true
		case open(o.Status):
			otherWorks = o.BrokerOrderID
		case o.FilledQty > 0 && !ours && !o.CreatedAt.Before(entry.CreatedAt):
			soldElsewhere = true
		}
	}

	if !ended(entry.Status) || entry.FilledQty <= 0 {
		return found, fmt.Errorf("the broker reports the entry as %q with %g shares filled", entry.Status, entry.FilledQty)
	}
	leg := func(id string) broker.BrokerOrder {
		if id == "" {
			return broker.BrokerOrder{Status: "canceled"} // no such leg
		}
		if o := byID[id]; o != nil {
			return *o
		}
		return broker.BrokerOrder{Status: "not listed"}
	}
	found.stopID, found.takeProfitID = entry.StopLegOrderID, entry.TakeProfitLegOrderID
	stop, takeProfit := leg(found.stopID), leg(found.takeProfitID)
	exited := stop.FilledQty + takeProfit.FilledQty
	// Alpaca activates the legs only once the entry filled completely; from then on "held" is a waiting stop.
	stopWorks := entry.Status == "filled" && slices.Contains([]string{"new", "accepted", "held", "partially_filled"}, stop.Status)
	switch {
	case stopWorks || exited >= entry.FilledQty:
		found.state = expiredEntryProtected
		return found, nil
	case !ended(stop.Status) || !ended(takeProfit.Status) || exited > 0:
		return found, fmt.Errorf("the broker reports the stop as %q and the take-profit as %q, with %g of %g shares closed",
			stop.Status, takeProfit.Status, exited, entry.FilledQty)
	case otherWorks != "":
		return found, fmt.Errorf("another order to close %s works at the broker: %s", entry.Symbol, otherWorks)
	case works:
		found.state = expiredEntryClosing
		return found, nil
	}

	posCtx, cancelPos := s.alpacaCallContext(ctx, accountEntry)
	defer cancelPos()
	positions, err := accountEntry.client.GetPositions(posCtx)
	if err != nil {
		return found, fmt.Errorf("the positions could not be read at the broker: %w", err)
	}
	held := 0.0
	for _, p := range positions {
		if p.Symbol == entry.Symbol {
			held = p.Quantity
		}
	}
	found.side = tradingv1.OrderSide_ORDER_SIDE_SELL
	if entry.Side == "sell" {
		held, found.side = -held, tradingv1.OrderSide_ORDER_SIDE_BUY
	}
	// Shares that another bracket still protects are not this entry's to close.
	for id, active := range protecting {
		if active {
			held -= byID[id].FilledQty - exits[id]
		}
	}
	switch {
	case held <= 0 && soldElsewhere:
		found.state = expiredEntryFlat
	case held <= 0:
		return found, fmt.Errorf("the broker lists no %s shares left for this entry and no order that closed them", entry.Symbol)
	case soldElsewhere:
		return found, fmt.Errorf("another order closed %s shares after the entry, so the shares still held may be others", entry.Symbol)
	default:
		found.state, found.symbol, found.qty = expiredEntryUnprotected, entry.Symbol, min(entry.FilledQty, held)
	}
	return found, nil
}

// settleExpiredEntry records an outcome that needs no order. A failed write is repeated on the next tick.
func (s *TradingService) settleExpiredEntry(ctx context.Context, bracket *repository.OrderBracketRecord, found expiredEntry) {
	outcome := "flat"
	var err error
	switch found.state {
	case expiredEntryClosing:
		s.expiredBrackets.Store(bracket.ID, time.Now().Add(expiredEntryRecheck))
		return
	case expiredEntryProtected:
		outcome = "protected"
		if err = s.bracketRepo.ActivateBracket(ctx, bracket.ID, found.stopID, found.takeProfitID, bracketLegParent(found.order)); err == nil {
			go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.bracket_updated", found.order.OrderId, found.order.UserId,
				bracketUpdatedPayload(found.order, found.stopID, found.takeProfitID))
		}
	case expiredEntryFlat:
		if found.closed {
			outcome = "flattened"
		}
		err = s.bracketRepo.UpdateBracketStatus(ctx, bracket.ID, bracketStatusCanceled, bracket.StopLegOrderID, bracket.TakeProfitLegOrderID, "")
	}
	if err != nil {
		slog.WarnContext(ctx, "flattenAndHalt: update bracket status failed", "order_id", bracket.OrderID, "error", err)
		return
	}
	telemetry.RecordFlattenOutcome(ctx, outcome)
	slog.InfoContext(ctx, "flattenAndHalt: expired bracket settled", "account_id", bracket.AccountID, "order_id", bracket.OrderID, "outcome", outcome)
}

// closeExpiredEntry sends the closing order once and tells the owner. A repeat has the same intent id, so
// neither the intent table nor the broker accepts a second order for the bracket.
func (s *TradingService) closeExpiredEntry(ctx context.Context, bracket *repository.OrderBracketRecord, accountEntry brokerPoolEntry, found expiredEntry) error {
	req := &tradingv1.PlaceOrderRequest{
		Symbol: found.symbol, Side: found.side, OrderType: tradingv1.OrderType_ORDER_TYPE_MARKET,
		Qty: found.qty, TimeInForce: tradingv1.TimeInForce_TIME_IN_FORCE_DAY, AccountId: bracket.AccountID, ClientOrderId: expiredEntryCloseID(bracket.ID),
		TradingMode: accountEntry.mode(),
	}
	digest, err := placeOrderRequestHash(req)
	if err != nil {
		return fmt.Errorf("compute request hash: %w", err)
	}
	placed, err := s.submitOrder(ctx, req, accountEntry, accountEntry.mode(), bracket.AccountID, uuid.New().String(), false,
		hex.EncodeToString(digest), false, 0, 0)
	if err != nil {
		return err
	}
	if placed.Status == tradingv1.OrderStatus_ORDER_STATUS_REJECTED {
		return fmt.Errorf("order %s was rejected", placed.OrderId)
	}
	go s.emitClosingAlert(context.WithoutCancel(ctx), placed, bracket.OrderID, "")
	return nil
}

func (s *TradingService) emitClosingAlert(ctx context.Context, closing *tradingv1.Order, entryOrderID, note string) {
	s.emitOrderAlert(ctx, alertKindBracket, closing, "Closing unprotected position",
		fmt.Sprintf("the stop of entry order %s was not confirmed in time, so this market order closes its shares. They stay unprotected until it fills.%s", entryOrderID, note))
}

// haltForExpiredBracket must send no order and make no broker or portfolio call. The bracket alert goes
// out only after the FAILED write, which takes the row out of the expired scan: one alert, never one per tick.
func (s *TradingService) haltForExpiredBracket(ctx context.Context, bracket *repository.OrderBracketRecord, ownerUserID, sent string, cause error) {
	reason := fmt.Sprintf(expiredBracketReason, bracket.OrderID, sent, cause)
	haltedNow := s.haltAccount(ctx, bracket.AccountID, ownerUserID, reason, int32(tradingv1.HaltSource_HALT_SOURCE_BRACKET_PROTECTION))

	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := s.bracketRepo.UpdateBracketStatus(writeCtx, bracket.ID, bracketStatusFailed, bracket.StopLegOrderID, bracket.TakeProfitLegOrderID, reason)
	cancel()
	if err != nil {
		slog.ErrorContext(ctx, "flattenAndHalt: bracket not marked failed, retried on the next tick",
			"account_id", bracket.AccountID, "order_id", bracket.OrderID, "error", err)
		return
	}
	if haltedNow {
		return
	}
	label := s.accountLabel(bracket.AccountID)
	_, err = s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL,
		Category:      "bracket",
		Title:         fmt.Sprintf("Bracket protection expired: %s", label),
		Body:          fmt.Sprintf("%s: %s", label, reason),
		SourceService: "xstockstrat-trading",
		TargetUserId:  ownerUserID,
	})
	s.recordAlertEmit(ctx, alertKindBracket, err)
	if err != nil {
		slog.ErrorContext(ctx, "flattenAndHalt: bracket expiry alert not sent",
			"account_id", bracket.AccountID, "order_id", bracket.OrderID, "error", err)
	}
}

// haltRateLimitedFlatten halts the account when err is a rate limit and reports whether it is one. The broker did
// not process the request, so the bracket stays expired and a later attempt or tick may still close the position.
func (s *TradingService) haltRateLimitedFlatten(ctx context.Context, bracket *repository.OrderBracketRecord, ownerUserID string, err error) bool {
	if !errors.Is(err, broker.ErrRateLimited) {
		return false
	}
	s.haltAccount(ctx, bracket.AccountID, ownerUserID,
		fmt.Sprintf("flatten rate limited by the broker after protection window expiry: order %s: %v. "+
			"The position may be unprotected. xstockstrat keeps trying to close it: do not close it yourself at the same time.", bracket.OrderID, err),
		int32(tradingv1.HaltSource_HALT_SOURCE_BRACKET_PROTECTION))
	return true
}

// closingOrder is the closing order of an expired IBKR bracket. err is set when it was refused or not confirmed.
type closingOrder struct {
	bracketID string
	err       error
}

// settleKnownIBKRBracket reports whether what this process already did for the symbol decides the bracket, so
// that no closing order may be sent.
func (s *TradingService) settleKnownIBKRBracket(ctx context.Context, bracket *repository.OrderBracketRecord, order *tradingv1.Order, ownerUserID string) bool {
	if v, ok := s.unsavedLegs.Load(bracket.ID); ok {
		legs := v.(*broker.BracketLegsResponse)
		s.settleExpiredEntry(ctx, bracket, expiredEntry{state: expiredEntryProtected, order: order,
			stopID: legs.StopLegOrderID, takeProfitID: legs.TakeProfitLegOrderID})
		return true
	}
	v, ok := s.closings.Load(closingKey(bracket.AccountID, order.Symbol))
	if !ok {
		return false
	}
	switch sent := v.(closingOrder); {
	case sent.bracketID != bracket.ID:
		s.haltForExpiredBracket(ctx, bracket, ownerUserID, noOrderSent,
			fmt.Errorf("a closing order for another %s bracket was sent, so the shares left are not known", order.Symbol))
	case sent.err != nil:
		s.haltForExpiredBracket(ctx, bracket, ownerUserID, closingNotConfirmed, sent.err)
	default:
		s.settleExpiredEntry(ctx, bracket, expiredEntry{state: expiredEntryFlat, closed: true})
	}
	return true
}

func closingKey(accountID, symbol string) string { return accountID + "|" + symbol }

// flattenAndHalt closes at market the shares of an expired bracket's entry, and halts the account when that
// fails after retries. Reuses submitOrder's broker-safety path.
func (s *TradingService) flattenAndHalt(ctx context.Context, bracket *repository.OrderBracketRecord) {
	s.brokersMu.RLock()
	accountEntry, ok := s.brokers[bracket.AccountID]
	s.brokersMu.RUnlock()
	if !ok {
		slog.WarnContext(ctx, "flattenAndHalt: no broker for account", "account_id", bracket.AccountID, "order_id", bracket.OrderID)
		telemetry.RecordFlattenOutcome(ctx, "no_broker")
		return
	}
	// Must stay above every client use: an account without a client cannot be flattened.
	if !accountEntry.routable() {
		slog.WarnContext(ctx, "flattenAndHalt: account has no broker client to flatten", "account_id", bracket.AccountID, "order_id", bracket.OrderID)
		telemetry.RecordFlattenOutcome(ctx, "offline")
		return
	}

	s.mu.Lock()
	order, orderOK := s.orders[bracket.OrderID]
	s.mu.Unlock()
	// IBKR cannot prove what works for an entry from before a restart, also when a request loaded it again.
	_, reloaded := s.reloaded.Load(bracket.OrderID)
	if reloaded || !orderOK || commonv1.BrokerType(accountEntry.brokerType) == commonv1.BrokerType_BROKER_TYPE_ALPACA {
		s.protectExpiredEntry(ctx, bracket, accountEntry)
		return
	}
	if s.settleKnownIBKRBracket(ctx, bracket, order, accountEntry.userID) {
		return
	}

	posCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	// x-user-id header carries the caller identity to portfolio; this background flatten path has
	// no inbound header, so inject the order owner explicitly.
	posCtx = metadata.AppendToOutgoingContext(posCtx, "x-user-id", order.UserId)
	position, err := s.portfolio.GetPosition(posCtx, &portfoliov1.GetPositionRequest{
		Symbol: order.Symbol, TradingMode: accountEntry.mode(), AccountId: &bracket.AccountID,
	})
	cancel()
	if err != nil && grpcstatus.Code(err) != codes.NotFound {
		slog.ErrorContext(ctx, "flattenAndHalt: position lookup failed", "account_id", bracket.AccountID, "symbol", order.Symbol, "error", err)
		telemetry.RecordFlattenOutcome(ctx, "lookup_error")
		return
	}
	side, held := closingSide(order.Side), position.GetQty()
	if side == tradingv1.OrderSide_ORDER_SIDE_BUY {
		held = -held
	}
	qty := min(order.FilledQty, held) // the rest of the position is not this entry's
	if err != nil || qty <= 0 {
		slog.InfoContext(ctx, "flattenAndHalt: no open position to flatten", "account_id", bracket.AccountID, "symbol", order.Symbol, "error", err)
		telemetry.RecordFlattenOutcome(ctx, "flat")
		// A row left expired would sell shares the user buys later.
		s.haltForExpiredBracket(ctx, bracket, accountEntry.userID, noOrderSent, fmt.Errorf("no %s shares of this entry are on record", order.Symbol))
		return
	}

	// Reused across retries after a transient/unknown failure (broker-side dedup contract); re-minted
	// only after a definitive broker REJECTED, whose stored intent would otherwise replay as success.
	flattenOrderID := uuid.New().String()
	flattenReq := &tradingv1.PlaceOrderRequest{
		Symbol: order.Symbol, Side: side, OrderType: tradingv1.OrderType_ORDER_TYPE_MARKET,
		Qty: qty, TimeInForce: tradingv1.TimeInForce_TIME_IN_FORCE_DAY, AccountId: bracket.AccountID, ClientOrderId: uuid.New().String(),
		TradingMode: accountEntry.mode(),
	}
	mode := accountEntry.mode()

	// A flatten order carries an explicit qty (never auto-sized), so needSizing/sizedStopPrice are
	// zero — maybeSubmitBracket's stopPrice<=0 guard means no bracket is opened on the flatten.
	hashDigest, hashErr := placeOrderRequestHash(flattenReq)
	if hashErr != nil {
		slog.WarnContext(ctx, "flattenAndHalt: compute request hash failed", "order_id", bracket.OrderID, "error", hashErr)
		telemetry.RecordFlattenOutcome(ctx, "hash_error")
		return
	}
	requestHashHex := hex.EncodeToString(hashDigest)

	maxRetries := int(s.cfgW.GetFloat("order.max_retries", 3))
	retryDelay := time.Duration(s.cfgW.GetFloat("order.retry_delay_ms", 500)) * time.Millisecond

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(retryDelay)
		}
		placed, err := s.submitOrder(ctx, flattenReq, accountEntry, mode, bracket.AccountID, flattenOrderID, false,
			requestHashHex, false, 0, 0)
		lastErr = err
		s.haltRateLimitedFlatten(ctx, bracket, accountEntry.userID, err)
		var rejected *brokerRejectedError
		if errors.As(err, &rejected) || (err == nil && placed != nil && placed.Status == tradingv1.OrderStatus_ORDER_STATUS_REJECTED) {
			if lastErr == nil {
				lastErr = fmt.Errorf("flatten order %s rejected by broker", placed.OrderId)
			}
			flattenReq.ClientOrderId = uuid.New().String()
			flattenOrderID = uuid.New().String()
		}
		if lastErr == nil {
			s.closings.Store(closingKey(bracket.AccountID, order.Symbol), closingOrder{bracketID: bracket.ID})
			slog.WarnContext(ctx, "flattenAndHalt: closing order sent", "account_id", bracket.AccountID, "order_id", bracket.OrderID, "symbol", order.Symbol, "qty", qty)
			go s.emitClosingAlert(context.WithoutCancel(ctx), placed, bracket.OrderID, " xstockstrat does not follow it: check at the broker that it filled.")
			s.settleExpiredEntry(ctx, bracket, expiredEntry{state: expiredEntryFlat, closed: true})
			return
		}
		slog.WarnContext(ctx, "flattenAndHalt: flatten attempt failed", "account_id", bracket.AccountID, "symbol", order.Symbol, "attempt", attempt, "error", lastErr)
	}

	telemetry.RecordFlattenOutcome(ctx, "halted")
	if errors.Is(lastErr, broker.ErrRateLimited) {
		return
	}
	// An unconfirmed order may work at the broker: no later tick may send another one.
	s.closings.Store(closingKey(bracket.AccountID, order.Symbol), closingOrder{bracketID: bracket.ID, err: lastErr})
	s.haltForExpiredBracket(ctx, bracket, accountEntry.userID, closingNotConfirmed, lastErr)
}

// StartBracketProtectionWatchdog scans for brackets past their protection_deadline (non-ACTIVE,
// non-terminal) and flattens the position. Piggybacks on the fill-poller tick (trading.fill_poller.interval_ms).
func (s *TradingService) StartBracketProtectionWatchdog(ctx context.Context) {
	for {
		intervalMs := s.cfgW.GetFloat("fill_poller.interval_ms", 5000)
		wait := time.Duration(intervalMs) * time.Millisecond
		if wait <= 0 {
			wait = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
			s.checkBracketProtection(ctx)
		}
	}
}

// checkBracketProtection scans for expired brackets and flattens each account's in a detached goroutine, so
// a slow flatten on one account never blocks the next tick or another account's flatten. One bracket at a
// time per account: two at once could each miss the other's closing order and sell the same shares.
func (s *TradingService) checkBracketProtection(ctx context.Context) {
	start := s.clock()
	scanCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	expired, err := s.bracketRepo.ListExpiredProtection(scanCtx, time.Now())
	cancel()
	if err != nil {
		slog.WarnContext(ctx, "checkBracketProtection: scan failed", "error", err)
		return
	}
	byAccount := map[string][]*repository.OrderBracketRecord{}
	for _, bracket := range expired {
		byAccount[bracket.AccountID] = append(byAccount[bracket.AccountID], bracket)
	}
	for accountID, brackets := range byAccount {
		// A pooled account without a client cannot be flattened: no goroutine, no log, every tick.
		s.brokersMu.RLock()
		entry, pooled := s.brokers[accountID]
		s.brokersMu.RUnlock()
		if pooled && !entry.routable() {
			continue
		}
		s.flattenInFlightMu.Lock()
		if s.flattenInFlight[accountID] {
			s.flattenInFlightMu.Unlock()
			continue
		}
		s.flattenInFlight[accountID] = true
		s.flattenInFlightMu.Unlock()

		go func() {
			defer func() {
				s.flattenInFlightMu.Lock()
				delete(s.flattenInFlight, accountID)
				s.flattenInFlightMu.Unlock()
			}()
			// All first: checkExpiredEntry knows the other brackets' closing orders by these ids.
			for _, b := range brackets {
				s.expiredBrackets.LoadOrStore(b.ID, time.Time{})
			}
			for _, b := range brackets {
				s.flattenAndHalt(context.Background(), b)
			}
		}()
	}
	s.logTick(ctx, telemetry.LoopBracketWatchdog, start, len(expired), len(expired), 0)
}

// ListBrokerAccountsSvc returns all broker accounts for the given user.
func (s *TradingService) ListBrokerAccountsSvc(ctx context.Context, userID string) ([]*tradingv1.BrokerAccount, error) {
	if userID == "" {
		return nil, grpcstatus.Errorf(codes.PermissionDenied, missingCallerMsg)
	}
	recs, err := s.accountRepo.ListBrokerAccounts(ctx, userID)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "list broker accounts: %v", err)
	}
	accounts := make([]*tradingv1.BrokerAccount, 0, len(recs))
	for _, r := range recs {
		accounts = append(accounts, s.protoAccount(r))
	}
	return accounts, nil
}

// protoAccount must stay the only production caller of recordToProtoAccount: every account response
// then reports the block alike, and a response site that skips it does not compile.
func (s *TradingService) protoAccount(r *repository.BrokerAccountRecord) *tradingv1.BrokerAccount {
	return recordToProtoAccount(r, s.isBrokerUnreachable(r.ID))
}

// recordToProtoAccount maps a stored account record to its proto representation.
// Credentials are never included.
func recordToProtoAccount(r *repository.BrokerAccountRecord, brokerUnreachable bool) *tradingv1.BrokerAccount {
	acct := &tradingv1.BrokerAccount{
		Id:               r.ID,
		DisplayName:      r.DisplayName,
		BrokerType:       commonv1.BrokerType(r.BrokerType),
		IsPaper:          r.IsPaper,
		UserId:           r.UserID,
		IsActive:         r.IsActive,
		CredentialStatus: tradingv1.CredentialStatus(r.CredentialStatus),
	}
	if r.CredentialCheckedAt != nil {
		acct.CredentialCheckedAt = timestamppb.New(*r.CredentialCheckedAt)
	}
	acct.BrokerUnreachable = brokerUnreachable
	acct.Halted = r.Halted
	acct.HaltReason = r.HaltReason
	acct.HaltSource = tradingv1.HaltSource(r.HaltSource)
	if r.HaltedAt != nil {
		acct.HaltedAt = timestamppb.New(*r.HaltedAt)
	}
	return acct
}

// credentialStatusFromError maps a ValidateCredentials result to a proto
// CredentialStatus enum value (returned as int32 for repository persistence).
func credentialStatusFromError(err error) int32 {
	switch {
	case err == nil:
		return int32(tradingv1.CredentialStatus_CREDENTIAL_STATUS_OK)
	case errors.Is(err, broker.ErrInvalidCredentials):
		return int32(tradingv1.CredentialStatus_CREDENTIAL_STATUS_INVALID)
	default:
		return int32(tradingv1.CredentialStatus_CREDENTIAL_STATUS_UNKNOWN)
	}
}

// credentialsKnownInvalid reports whether an account's last-validated status is INVALID (the
// syncPositions skip set). UNKNOWN/UNSPECIFIED/OK are not skipped — only a confirmed failure.
func credentialsKnownInvalid(status int32) bool {
	return status == int32(tradingv1.CredentialStatus_CREDENTIAL_STATUS_INVALID)
}

// logCredentialStatusTransition logs a broker credential health change. OK→INVALID is WARN
// (position/balance sync silently stops for the account); first observations and recoveries are INFO.
func logCredentialStatusTransition(accountID string, seen bool, prev, status int32) {
	if seen && prev == status {
		return
	}
	statusName := tradingv1.CredentialStatus(status).String()
	switch {
	case credentialsKnownInvalid(status):
		slog.Warn("broker credential status degraded; position/balance sync will skip this account",
			"account_id", accountID, "previous", tradingv1.CredentialStatus(prev).String(), "status", statusName)
	case !seen:
		slog.Info("broker credential status", "account_id", accountID, "status", statusName)
	default:
		slog.Info("broker credential status changed",
			"account_id", accountID, "previous", tradingv1.CredentialStatus(prev).String(), "status", statusName)
	}
}

// DeregisterBrokerAccountSvc deactivates a broker account and removes it from the pool.
func (s *TradingService) DeregisterBrokerAccountSvc(ctx context.Context, accountID, callerUserID string) error {
	if callerUserID == "" {
		return grpcstatus.Errorf(codes.PermissionDenied, missingCallerMsg)
	}
	rec, err := s.accountRepo.GetBrokerAccount(ctx, accountID)
	if err != nil {
		return grpcstatus.Errorf(codes.NotFound, "account %s not found: %v", accountID, err)
	}
	if rec.UserID != callerUserID {
		return grpcstatus.Errorf(codes.PermissionDenied, "account %s does not belong to caller", accountID)
	}
	if err := s.accountRepo.DeactivateBrokerAccount(ctx, accountID); err != nil {
		return grpcstatus.Errorf(codes.Internal, "deactivate account: %v", err)
	}
	s.brokersMu.Lock()
	delete(s.brokers, accountID)
	s.brokersMu.Unlock()
	s.credStatusMu.Lock()
	delete(s.credStatus, accountID)
	s.credStatusMu.Unlock()
	s.clearUnreachable(accountID)

	// Offline accounts: purge the baseline table BEFORE the deregistered emit so consumers never
	// see a stale baseline. Fail the RPC on error (retry-safe: both ops are idempotent).
	if rec.BrokerType == int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE) {
		if err := s.baselineStore.DeleteBaselinesByAccount(ctx, accountID); err != nil {
			return grpcstatus.Errorf(codes.Internal, "purge baselines for account %s: %v", accountID, err)
		}
		// Emit account.deregistered so xstockstrat-portfolio purges the account's positions and its
		// account-grain realized P&L (no broker sync ever will).
		s.emitLedgerEvent(ctx, "account.deregistered", fmt.Sprintf("account:%s", accountID), rec.UserID, map[string]interface{}{
			"account_id": accountID,
			"user_id":    rec.UserID,
		})
	}
	return nil
}

// ResumeAccountSvc clears the persistent and in-memory halt on a broker account. Admin-scope only,
// idempotent. DB-first ordering (inverting haltAccount): a crash between the two leaves it halted (fail-safe).
func (s *TradingService) ResumeAccountSvc(ctx context.Context, accountID, reason, callerUserID string) (*tradingv1.BrokerAccount, error) {
	if err := middleware.RequireAdminScope(ctx); err != nil {
		return nil, err
	}

	record, err := s.accountRepo.GetBrokerAccount(ctx, accountID)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.NotFound, "account %s not found: %v", accountID, err)
	}

	// Idempotent: a non-halted account returns success immediately.
	if !record.Halted {
		return s.protoAccount(record), nil
	}
	if err := s.requireLiveTrading(!record.IsPaper); err != nil {
		return nil, err
	}

	priorHaltReason := record.HaltReason
	priorHaltSource := record.HaltSource

	// DB clear FIRST — on failure both DB and memory stay halted (fail-safe).
	if err := s.accountRepo.UpdateHaltStatus(ctx, accountID, false, "", nil, 0); err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "clear halt in DB: %v", err)
	}

	// In-memory clear SECOND — only after DB success.
	s.haltedMu.Lock()
	delete(s.halted, accountID)
	delete(s.haltReasons, accountID)
	delete(s.haltedLastPolled, accountID)
	s.haltedMu.Unlock()
	s.clearUnreachable(accountID)

	// Ledger event — best-effort.
	s.emitLedgerEvent(ctx, "account.halt.resumed", fmt.Sprintf("account:%s", accountID), callerUserID, map[string]interface{}{
		"account_id":        accountID,
		"reason":            reason,
		"operator":          callerUserID,
		"prior_halt_reason": priorHaltReason,
		"prior_halt_source": priorHaltSource,
	})

	_, err = s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_INFO,
		Category:      "account",
		Title:         fmt.Sprintf("Broker account %s resumed", s.accountLabel(accountID)),
		Body:          fmt.Sprintf("Broker account %s resumed by %s: %s", s.accountLabel(accountID), callerUserID, reason),
		SourceService: "xstockstrat-trading",
	})
	s.recordAlertEmit(ctx, alertKindAccount, err)
	if err != nil {
		slog.WarnContext(ctx, "resume account: emit alert failed", "account_id", accountID, "error", err)
	}

	refreshed, err := s.accountRepo.GetBrokerAccount(ctx, accountID)
	if err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "re-fetch account after resume: %v", err)
	}
	slog.InfoContext(ctx, "account resumed", "account_id", accountID, "operator", callerUserID, "reason", reason)
	return s.protoAccount(refreshed), nil
}

func (s *TradingService) ibkrClientConfig(rec *repository.BrokerAccountRecord, creds ibkrCreds) broker.IBKRConfig {
	return broker.IBKRConfig{
		ConsumerKey:       creds.ConsumerKey,
		AccessToken:       creds.AccessToken,
		AccessTokenSecret: creds.AccessTokenSecret,
		IBKRAccountID:     creds.IBKRAccountID,
		IsPaper:           rec.IsPaper,
		SignatureKey:      creds.SignatureKey,
		EncryptionKey:     creds.EncryptionKey,
		DHPrime:           creds.DHPrime,
		Timing:            s.ibkrTiming,
		Timeout:           s.brokerTimeout,
	}
}

// instantiateBrokerLocked creates a broker.Broker from plaintext credentials JSON.
// Caller must not hold brokersMu (it acquires no lock itself).
func (s *TradingService) instantiateBrokerLocked(rec *repository.BrokerAccountRecord, plaintext []byte) (broker.Broker, error) {
	switch rec.BrokerType {
	case int32(commonv1.BrokerType_BROKER_TYPE_IBKR):
		var creds ibkrCreds
		if err := json.Unmarshal(plaintext, &creds); err != nil {
			return nil, fmt.Errorf("unmarshal IBKR creds: %w", err)
		}
		return broker.NewIBKRClient(s.ibkrClientConfig(rec, creds)), nil
	default:
		var creds alpacaCreds
		if err := json.Unmarshal(plaintext, &creds); err != nil {
			return nil, fmt.Errorf("unmarshal Alpaca creds: %w", err)
		}
		return broker.NewClient(broker.ClientConfig{
			APIKey:    creds.APIKey,
			APISecret: creds.APISecret,
			PaperURL:  "https://paper-api.alpaca.markets",
			LiveURL:   "https://api.alpaca.markets",
			Paper:     rec.IsPaper,
			Timeout:   s.brokerTimeout,
			// A method value, so service tests build their client from the same budget code.
			RateLimitBudget: s.alpacaRateLimitBudget,
		}), nil
	}
}

// checkPortfolioRisk warns (never rejects) when an order's notional exceeds
// trading.risk.max_position_pct — fail-open: portfolio unavailability must not halt trading.
// equity/equityErr are passed in so this and ComputePositionSize share one ListPortfolios call.
func (s *TradingService) checkPortfolioRisk(ctx context.Context, req *tradingv1.PlaceOrderRequest, mode commonv1.TradingMode, equity float64, equityErr error) {
	callerID := middleware.FromContext(ctx).UserID
	if callerID == "" {
		return
	}
	maxPositionPct := s.cfgW.GetFloat("risk.max_position_pct", 0.05)
	if maxPositionPct <= 0 {
		return
	}

	if equityErr != nil {
		slog.WarnContext(ctx, "portfolio risk check skipped", "user_id", callerID, "error", equityErr)
		return
	}

	if equity <= 0 {
		return
	}

	orderNotional := req.Qty * req.LimitPrice
	if orderNotional > 0 {
		pct := orderNotional / equity
		if pct > maxPositionPct {
			slog.WarnContext(ctx, "order exceeds max_position_pct threshold",
				"order_id_pending", req.Symbol,
				"order_notional", orderNotional,
				"portfolio_equity", equity,
				"pct", pct,
				"max_pct", maxPositionPct,
				"trading_mode", mode.String(),
			)
		}
	}
}

// resolveAccountEquity fetches the account's real equity via ListPortfolios (not GetPortfolio),
// shared by checkPortfolioRisk and ComputePositionSize so both agree on one number per PlaceOrder.
func (s *TradingService) resolveAccountEquity(ctx context.Context, accountID string) (float64, error) {
	eqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	resp, err := s.portfolio.ListPortfolios(eqCtx, &portfoliov1.ListPortfoliosRequest{AccountId: &accountID})
	if err != nil {
		return 0, fmt.Errorf("list portfolios: %w", err)
	}
	if len(resp.Portfolios) == 0 {
		return 0, fmt.Errorf("no portfolio found for account %q", accountID)
	}
	return resp.Portfolios[0].Equity, nil
}

// wilderATR computes Wilder's ATR over the given period from oldest-first bars.
// Requires len(bars) >= period+1 (the first true range needs a previous close).
func wilderATR(bars []*marketdatav1.Bar, period int) (float64, error) {
	if len(bars) < period+1 {
		return 0, fmt.Errorf("wilderATR: need at least %d bars, got %d", period+1, len(bars))
	}

	trueRange := func(high, low, prevClose float64) float64 {
		tr := high - low
		if v := math.Abs(high - prevClose); v > tr {
			tr = v
		}
		if v := math.Abs(low - prevClose); v > tr {
			tr = v
		}
		return tr
	}

	// First ATR = simple mean of the first `period` true ranges.
	sum := 0.0
	for i := 1; i <= period; i++ {
		sum += trueRange(bars[i].High, bars[i].Low, bars[i-1].Close)
	}
	atr := sum / float64(period)

	// Subsequent bars use Wilder's smoothing: ATR_i = ((prevATR * (period-1)) + TR_i) / period.
	for i := period + 1; i < len(bars); i++ {
		tr := trueRange(bars[i].High, bars[i].Low, bars[i-1].Close)
		atr = ((atr * float64(period-1)) + tr) / float64(period)
	}
	return atr, nil
}

// ComputePositionSize computes an auto-sized order's quantity, dollar risk, and informational stop
// price from equity, an ATR(14) stop distance, confidence, and a concentration cap. Fail-closed:
// any error or insufficient-data condition returns a non-nil error and no quantity.
func (s *TradingService) ComputePositionSize(ctx context.Context, req *tradingv1.PlaceOrderRequest, equity, confidence float64) (qty float64, dollarRisk float64, stopPrice float64, currentPrice float64, err error) {
	// A public method other callers can invoke directly, so it must fail-close on non-positive
	// equity here too rather than silently sizing to zero quantity.
	if equity <= 0 {
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition, "cannot size position: equity must be positive, got %v", equity)
	}

	mdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	now := time.Now()
	barsResp, err := s.marketdata.GetBars(mdCtx, &marketdatav1.GetBarsRequest{
		Symbol: req.Symbol,
		Range: &commonv1.TimeRange{
			Start: timestamppb.New(now.Add(-45 * 24 * time.Hour)),
			End:   timestamppb.New(now),
		},
		Page:          &commonv1.PageRequest{PageSize: 40},
		TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY,
	})
	if err != nil {
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition, "fetch bars for %s: %v", req.Symbol, err)
	}
	if len(barsResp.Bars) < 15 {
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition,
			"insufficient bar history for %s: got %d bars, need at least 15", req.Symbol, len(barsResp.Bars))
	}
	// Bars are returned chronological ascending (oldest first); take the most recent 15.
	recentBars := barsResp.Bars[len(barsResp.Bars)-15:]
	atr, err := wilderATR(recentBars, 14)
	if err != nil {
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition, "compute ATR for %s: %v", req.Symbol, err)
	}

	quote, err := s.marketdata.GetLatestQuote(mdCtx, &marketdatav1.GetLatestQuoteRequest{Symbol: req.Symbol})
	if err != nil {
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition, "fetch quote for %s: %v", req.Symbol, err)
	}
	switch {
	case quote.AskPrice > 0 && quote.BidPrice > 0:
		currentPrice = (quote.AskPrice + quote.BidPrice) / 2
	case quote.AskPrice > 0:
		currentPrice = quote.AskPrice
	case quote.BidPrice > 0:
		currentPrice = quote.BidPrice
	default:
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition, "no usable quote price for %s", req.Symbol)
	}

	maxRiskPct := s.cfgW.GetFloat("risk.max_risk_per_trade_pct", 0.02)
	atrMultiplier := s.cfgW.GetFloat("risk.atr_multiplier", 1.5)
	maxConcentrationPct := s.cfgW.GetFloat("risk.max_concentration_pct", 0.10)

	dollarRiskBudget := equity * maxRiskPct * confidence
	stopDistance := atrMultiplier * atr
	if stopDistance <= 0 {
		return 0, 0, 0, 0, grpcstatus.Errorf(codes.FailedPrecondition, "computed stop distance for %s is non-positive", req.Symbol)
	}
	rawQty := math.Floor(dollarRiskBudget / stopDistance)

	finalQty := rawQty
	if finalQty*currentPrice > equity*maxConcentrationPct {
		finalQty = math.Floor(equity * maxConcentrationPct / currentPrice)
	}

	// Direction-aware stop: BUY (long) stops below current price, SELL (short) stops above.
	if req.Side == tradingv1.OrderSide_ORDER_SIDE_SELL {
		stopPrice = currentPrice + stopDistance
	} else {
		stopPrice = currentPrice - stopDistance
	}
	dollarRisk = finalQty * stopDistance

	slog.InfoContext(ctx, "computed position size",
		"symbol", req.Symbol, "sized_qty", finalQty, "stop_price", stopPrice, "dollar_risk", dollarRisk,
		"equity", equity, "confidence", confidence,
		"max_risk_per_trade_pct", maxRiskPct, "atr_multiplier", atrMultiplier, "max_concentration_pct", maxConcentrationPct,
	)

	return finalQty, dollarRisk, stopPrice, currentPrice, nil
}

// ── Bracket state machine (feature 030) ─────────────────────────────────────────

// bracketStatus values match trading.order_brackets' status SMALLINT encoding:
// NONE→SUBMITTING→PENDING_VERIFY→ACTIVE→CANCELING→CANCELED, plus a FAILED terminal.
const (
	bracketStatusNone int32 = iota
	bracketStatusSubmitting
	bracketStatusPendingVerify //nolint:unused // reserved for a future broker-readback verification step; not written by this feature's first cut
	bracketStatusActive
	bracketStatusCanceling
	bracketStatusCanceled
	bracketStatusFailed
)

// oppositeSide returns the broker side string that closes (never extends) a position
// opened with the given entry side — "sell" to close a long, "buy" to close a short.
func oppositeSide(s tradingv1.OrderSide) string {
	if s == tradingv1.OrderSide_ORDER_SIDE_SELL {
		return "buy"
	}
	return "sell"
}

// closingSide is oppositeSide as an OrderSide: the side of a bracket leg protecting an entry.
func closingSide(s tradingv1.OrderSide) tradingv1.OrderSide {
	if s == tradingv1.OrderSide_ORDER_SIDE_SELL {
		return tradingv1.OrderSide_ORDER_SIDE_BUY
	}
	return tradingv1.OrderSide_ORDER_SIDE_SELL
}

func bracketLegParent(order *tradingv1.Order) repository.BracketLegParent {
	return repository.BracketLegParent{
		AccountID: order.AccountId, OrderID: order.OrderId, UserID: order.UserId,
		TradingMode: order.TradingMode.String(), Symbol: order.Symbol, Side: closingSide(order.Side),
	}
}

func bracketActivationFailure(err error) string {
	return fmt.Sprintf("bracket activation not recorded, legs untracked: %v", err)
}

// computeTakeProfitPriceFromRR is the pure take-profit formula. Direction-aware: BUY (long)
// profits above entry, SELL (short) below. rr<=0 disables the leg (returns 0).
func computeTakeProfitPriceFromRR(side tradingv1.OrderSide, stopPrice, entryPriceProxy, rr float64) float64 {
	if rr <= 0 {
		return 0
	}
	if side == tradingv1.OrderSide_ORDER_SIDE_SELL {
		return entryPriceProxy - (stopPrice-entryPriceProxy)*rr
	}
	return entryPriceProxy + (entryPriceProxy-stopPrice)*rr
}

// computeTakeProfitPrice reads live trading.risk.take_profit_rr_multiple and delegates to
// computeTakeProfitPriceFromRR. Deterministic given fixed inputs, so it is safe to call twice.
func (s *TradingService) computeTakeProfitPrice(side tradingv1.OrderSide, stopPrice, entryPriceProxy float64) float64 {
	rr := s.cfgW.GetFloat("risk.take_profit_rr_multiple", 2.0)
	return computeTakeProfitPriceFromRR(side, stopPrice, entryPriceProxy, rr)
}

// bracketUpdatedPayload builds the order.bracket_updated ledger payload. An empty
// stopLegID/takeProfitLegID means "cleared" — portfolio's consumer null-outs, not "leave unchanged".
func bracketUpdatedPayload(order *tradingv1.Order, stopLegID, takeProfitLegID string) map[string]interface{} {
	return map[string]interface{}{
		"user_id": order.UserId, "account_id": order.AccountId, "symbol": order.Symbol,
		"trading_mode":  order.TradingMode.String(),
		"stop_order_id": stopLegID, "take_profit_order_id": takeProfitLegID,
	}
}

func (s *TradingService) emitOrderAlert(ctx context.Context, kind alertKind, order *tradingv1.Order, title, body string) {
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL,
		Category:      "order",
		Title:         fmt.Sprintf("%s: %s %s x%g", title, order.Side.String(), order.Symbol, order.Qty),
		Body:          fmt.Sprintf("Order %s on %s: %s", order.OrderId, s.accountLabel(order.AccountId), body),
		SourceService: "xstockstrat-trading",
		TargetUserId:  order.UserId,
	})
	s.recordAlertEmit(ctx, kind, err)
	if err != nil {
		slog.WarnContext(ctx, "emit order alert failed", "alert_kind", string(kind), "order_id", order.OrderId, "error", err)
	}
}

// emitBracketFailureAlert pages the operator on any bracket-submission failure — the position
// filled but is unprotected. Body always includes the order ID (notify rejects an empty body).
func (s *TradingService) emitBracketFailureAlert(ctx context.Context, order *tradingv1.Order, reason string) {
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity: notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL,
		Category: "bracket",
		Title:    fmt.Sprintf("Bracket order failed: %s %s x%.2f", order.Side.String(), order.Symbol, order.Qty),
		Body: fmt.Sprintf("Order %s on %s (%s %s qty %.2f, intended stop %.4f): %s",
			order.OrderId, s.accountLabel(order.AccountId), order.Side.String(), order.Symbol, order.Qty, order.StopPrice, reason),
		SourceService: "xstockstrat-trading",
		TargetUserId:  order.UserId,
	})
	s.recordAlertEmit(ctx, alertKindBracket, err)
	if err != nil {
		slog.WarnContext(ctx, "emit bracket failure alert failed", "order_id", order.OrderId, "error", err)
	}
}

// maybeSubmitBracket creates (or, for an incrementally-filling IBKR position, resizes) a
// stop-loss/take-profit bracket for an auto-sized MARKET/LIMIT entry once a fill is confirmed.
// No-op when stopPrice<=0 or bracket orders are disabled. bracketOrdersEnabled is caller-resolved
// (trading.risk.bracket_orders_enabled) so the disabled branch stays testable.
func (s *TradingService) maybeSubmitBracket(ctx context.Context, order *tradingv1.Order, accountEntry brokerPoolEntry, brokerOrder *broker.BrokerOrder, stopPrice, entryPriceProxy float64, bracketOrdersEnabled bool) {
	if stopPrice <= 0 || !bracketOrdersEnabled {
		return
	}
	// A standalone stop-type order is not an entry to protect; only one the broker gave legs keeps a row.
	switch order.OrderType {
	case tradingv1.OrderType_ORDER_TYPE_STOP, tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT, tradingv1.OrderType_ORDER_TYPE_TRAILING_STOP:
		if brokerOrder.StopLegOrderID == "" && brokerOrder.TakeProfitLegOrderID == "" {
			return
		}
	}

	// Alpaca activates the legs only once the entry has filled completely: an ACTIVE row before that shows a stop
	// that does not work.
	if commonv1.BrokerType(accountEntry.brokerType) == commonv1.BrokerType_BROKER_TYPE_ALPACA && !filledCompletely(order) {
		return
	}

	existing, err := s.bracketRepo.GetBracketByOrderID(ctx, order.OrderId)
	if err != nil {
		slog.WarnContext(ctx, "bracket lookup failed", "order_id", order.OrderId, "error", err)
		telemetry.RecordBracketOutcome(ctx, "lookup_failed")
		return
	}

	takeProfitPrice := s.computeTakeProfitPrice(order.Side, stopPrice, entryPriceProxy)
	deadline := time.Now().Add(time.Duration(s.cfgW.GetInt("risk.max_unprotected_seconds", 30)) * time.Second)

	switch {
	case existing == nil:
		s.createBracket(ctx, order, accountEntry, brokerOrder, stopPrice, takeProfitPrice, deadline)
	case existing.Status == bracketStatusActive &&
		commonv1.BrokerType(accountEntry.brokerType) == commonv1.BrokerType_BROKER_TYPE_IBKR:
		// Partial-fill resize — IBKR only; Alpaca's native bracket resizes itself and is
		// only read back via GetOrder, never re-submitted.
		s.resizeBracket(ctx, order, accountEntry, existing, stopPrice, takeProfitPrice, deadline)
		telemetry.RecordBracketOutcome(ctx, "resized")
	default:
		// Already SUBMITTING/PENDING_VERIFY/CANCELING/FAILED/CANCELED, or an Alpaca
		// ACTIVE bracket — nothing further to do at this hook.
	}
}

// createBracket persists the row (SUBMITTING) first, then dispatches by broker. A row-creation
// failure is itself a bracket-submission failure and must page the operator.
func (s *TradingService) createBracket(ctx context.Context, order *tradingv1.Order, accountEntry brokerPoolEntry, brokerOrder *broker.BrokerOrder, stopPrice, takeProfitPrice float64, deadline time.Time) {
	rec := &repository.OrderBracketRecord{
		OrderID: order.OrderId, AccountID: order.AccountId, BrokerType: int32(order.BrokerType),
		Status: bracketStatusSubmitting, BracketStopPrice: stopPrice,
		BracketTakeProfitPrice: &takeProfitPrice, ProtectionDeadline: deadline,
	}
	if err := s.bracketRepo.CreateBracket(ctx, rec); err != nil {
		slog.WarnContext(ctx, "create bracket failed", "order_id", order.OrderId, "error", err)
		go s.emitBracketFailureAlert(context.WithoutCancel(ctx), order, fmt.Sprintf("bracket row creation failed: %v", err))
		telemetry.RecordBracketOutcome(ctx, "create_failed")
		return
	}
	telemetry.RecordBracketOutcome(ctx, "created")

	switch commonv1.BrokerType(accountEntry.brokerType) {
	case commonv1.BrokerType_BROKER_TYPE_ALPACA:
		// Bracket already attached atomically at entry SubmitOrder (PlaceOrder's own
		// broker-submission statement) — just record the leg IDs the broker returned.
		if err := s.bracketRepo.ActivateBracket(ctx, rec.ID, brokerOrder.StopLegOrderID, brokerOrder.TakeProfitLegOrderID, bracketLegParent(order)); err != nil {
			slog.WarnContext(ctx, "update bracket status failed", "order_id", order.OrderId, "error", err)
			go s.emitBracketFailureAlert(context.WithoutCancel(ctx), order, bracketActivationFailure(err))
		}
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.bracket_updated", order.OrderId, order.UserId,
			bracketUpdatedPayload(order, brokerOrder.StopLegOrderID, brokerOrder.TakeProfitLegOrderID))
	case commonv1.BrokerType_BROKER_TYPE_IBKR:
		resp, err := accountEntry.client.SubmitBracketLegs(ctx, order.BrokerOrderId, order.ClientOrderId, broker.BracketLegsRequest{
			Symbol: order.Symbol, Side: oppositeSide(order.Side), Qty: order.FilledQty,
			StopPrice: stopPrice, TakeProfitPrice: takeProfitPrice, TimeInForce: tifToWireString(tradingv1.TimeInForce_TIME_IN_FORCE_DAY),
		})
		if err != nil {
			if uerr := s.bracketRepo.UpdateBracketStatus(ctx, rec.ID, bracketStatusFailed, "", "", err.Error()); uerr != nil {
				slog.WarnContext(ctx, "update bracket status (failed) failed", "order_id", order.OrderId, "error", uerr)
			}
			go s.emitBracketFailureAlert(context.WithoutCancel(ctx), order, fmt.Sprintf("bracket leg submission failed: %v", err))
			return
		}
		if err := s.bracketRepo.ActivateBracket(ctx, rec.ID, resp.StopLegOrderID, resp.TakeProfitLegOrderID, bracketLegParent(order)); err != nil {
			s.unsavedLegs.Store(rec.ID, resp)
			slog.WarnContext(ctx, "update bracket status failed", "order_id", order.OrderId, "error", err)
			go s.emitBracketFailureAlert(context.WithoutCancel(ctx), order, bracketActivationFailure(err))
		}
		go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.bracket_updated", order.OrderId, order.UserId,
			bracketUpdatedPayload(order, resp.StopLegOrderID, resp.TakeProfitLegOrderID))
	}
}

// resizeBracket is maybeSubmitBracket's IBKR partial-fill-resize path: cancel both legs
// (best-effort), resubmit at the new cumulative filled qty, and re-arm protection_deadline.
func (s *TradingService) resizeBracket(ctx context.Context, order *tradingv1.Order, accountEntry brokerPoolEntry, existing *repository.OrderBracketRecord, stopPrice, takeProfitPrice float64, deadline time.Time) {
	s.unsavedLegs.Delete(existing.ID)
	if err := s.bracketRepo.UpdateBracketStatus(ctx, existing.ID, bracketStatusCanceling, existing.StopLegOrderID, existing.TakeProfitLegOrderID, ""); err != nil {
		slog.WarnContext(ctx, "update bracket status (canceling) failed", "order_id", order.OrderId, "error", err)
	}
	if existing.StopLegOrderID != "" {
		if err := accountEntry.client.CancelOrder(ctx, existing.StopLegOrderID); err != nil {
			slog.WarnContext(ctx, "cancel stop leg failed during resize", "order_id", order.OrderId, "leg_id", existing.StopLegOrderID, "error", err)
		}
	}
	if existing.TakeProfitLegOrderID != "" {
		if err := accountEntry.client.CancelOrder(ctx, existing.TakeProfitLegOrderID); err != nil {
			slog.WarnContext(ctx, "cancel take-profit leg failed during resize", "order_id", order.OrderId, "leg_id", existing.TakeProfitLegOrderID, "error", err)
		}
	}
	if err := s.bracketRepo.UpdateBracketStatus(ctx, existing.ID, bracketStatusSubmitting, "", "", ""); err != nil {
		slog.WarnContext(ctx, "update bracket status (submitting, resize) failed", "order_id", order.OrderId, "error", err)
	}
	if err := s.bracketRepo.ReArmProtection(ctx, existing.ID, deadline); err != nil {
		slog.WarnContext(ctx, "rearm protection failed during resize", "order_id", order.OrderId, "error", err)
	}

	resp, err := accountEntry.client.SubmitBracketLegs(ctx, order.BrokerOrderId, order.ClientOrderId, broker.BracketLegsRequest{
		Symbol: order.Symbol, Side: oppositeSide(order.Side), Qty: order.FilledQty,
		StopPrice: stopPrice, TakeProfitPrice: takeProfitPrice, TimeInForce: tifToWireString(tradingv1.TimeInForce_TIME_IN_FORCE_DAY),
	})
	if err != nil {
		if uerr := s.bracketRepo.UpdateBracketStatus(ctx, existing.ID, bracketStatusFailed, "", "", err.Error()); uerr != nil {
			slog.WarnContext(ctx, "update bracket status (failed, resize) failed", "order_id", order.OrderId, "error", uerr)
		}
		go s.emitBracketFailureAlert(context.WithoutCancel(ctx), order, fmt.Sprintf("bracket resize failed: %v", err))
		return
	}
	if err := s.bracketRepo.ActivateBracket(ctx, existing.ID, resp.StopLegOrderID, resp.TakeProfitLegOrderID, bracketLegParent(order)); err != nil {
		s.unsavedLegs.Store(existing.ID, resp)
		slog.WarnContext(ctx, "update bracket status (active, resize) failed", "order_id", order.OrderId, "error", err)
		go s.emitBracketFailureAlert(context.WithoutCancel(ctx), order, bracketActivationFailure(err))
	}
	go s.emitLedgerEvent(context.WithoutCancel(ctx), "order.bracket_updated", order.OrderId, order.UserId,
		bracketUpdatedPayload(order, resp.StopLegOrderID, resp.TakeProfitLegOrderID))
}

// tradingState is the richer platform.trading_state enum, independent of and parallel to
// platform.maintenance_mode.
type tradingState int

const (
	tradingStateActive tradingState = iota
	tradingStateReduceOnly
	tradingStateHalted
)

// parseTradingState maps the raw config string to a tradingState. Unrecognized or empty
// values fail closed to HALTED (the maximally conservative state).
func parseTradingState(raw string) tradingState {
	switch raw {
	case "ACTIVE":
		return tradingStateActive
	case "REDUCE_ONLY":
		return tradingStateReduceOnly
	default: // "HALTED", "", or any unrecognized literal
		return tradingStateHalted
	}
}

// currentTradingState reads platform.trading_state live, defaulting to "HALTED" so an
// unseeded/unreachable key fails closed.
func (s *TradingService) currentTradingState() tradingState {
	return parseTradingState(s.platformCfgW.GetString("trading_state", "HALTED"))
}

// isExposureIncreasing reports whether an order side increases net exposure given the existing
// position qty (0 = flat): flat increases either way, long only on BUY, short only on SELL.
func isExposureIncreasing(side tradingv1.OrderSide, existingQty float64) bool {
	switch {
	case existingQty == 0:
		return true
	case existingQty > 0:
		return side == tradingv1.OrderSide_ORDER_SIDE_BUY
	default:
		return side == tradingv1.OrderSide_ORDER_SIDE_SELL
	}
}

// isReplaceRiskReducing reports whether a ReplaceOrder is safe under REDUCE_ONLY: requestedQty == 0
// means "leave qty unchanged" (never increasing); otherwise safe only when new qty <= current qty.
func isReplaceRiskReducing(currentQty, requestedQty float64) bool {
	if requestedQty == 0 {
		return true
	}
	return requestedQty <= currentQty
}

// checkTradingStateForPlaceOrder blocks PlaceOrder when trading_state is HALTED, or REDUCE_ONLY
// and the order increases exposure. REDUCE_ONLY fails closed on any GetPosition error — this is
// the enforcement point, not a warning.
func (s *TradingService) checkTradingStateForPlaceOrder(ctx context.Context, userID, accountID, symbol string, mode commonv1.TradingMode, side tradingv1.OrderSide) error {
	switch s.currentTradingState() {
	case tradingStateActive:
		return nil
	case tradingStateHalted:
		return grpcstatus.Errorf(codes.FailedPrecondition, "trading halted: platform.trading_state=HALTED")
	default: // REDUCE_ONLY
		posCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		posCtx = metadata.AppendToOutgoingContext(posCtx, "x-user-id", userID)
		pos, err := s.portfolio.GetPosition(posCtx, &portfoliov1.GetPositionRequest{
			Symbol: symbol, TradingMode: mode, AccountId: &accountID,
		})
		if err != nil {
			if grpcstatus.Code(err) == codes.NotFound {
				return grpcstatus.Errorf(codes.FailedPrecondition,
					"trading reduce-only: no existing position in %s; order would increase exposure", symbol)
			}
			return grpcstatus.Errorf(codes.Unavailable,
				"trading reduce-only: unable to verify risk-reducing status for %s: %v", symbol, err)
		}
		if isExposureIncreasing(side, pos.Qty) {
			return grpcstatus.Errorf(codes.FailedPrecondition,
				"trading reduce-only: order for %s would increase exposure", symbol)
		}
		return nil
	}
}

// checkTradingStateForReplace mirrors checkTradingStateForPlaceOrder for ReplaceOrder, using a
// local qty comparison instead of a GetPosition call (the order's current qty is already loaded).
func (s *TradingService) checkTradingStateForReplace(order *tradingv1.Order, req *tradingv1.ReplaceOrderRequest) error {
	switch s.currentTradingState() {
	case tradingStateActive:
		return nil
	case tradingStateHalted:
		return grpcstatus.Errorf(codes.FailedPrecondition, "trading halted: platform.trading_state=HALTED")
	default: // REDUCE_ONLY
		if !isReplaceRiskReducing(order.Qty, req.Qty) {
			return grpcstatus.Errorf(codes.FailedPrecondition,
				"trading reduce-only: replace on order %s would increase size", req.OrderId)
		}
		return nil
	}
}

// buildBrokerRequest translates a PlaceOrderRequest into the normalized broker.OrderRequest.
func (s *TradingService) buildBrokerRequest(req *tradingv1.PlaceOrderRequest) broker.OrderRequest {
	sideMap := map[tradingv1.OrderSide]string{
		tradingv1.OrderSide_ORDER_SIDE_BUY:  "buy",
		tradingv1.OrderSide_ORDER_SIDE_SELL: "sell",
	}
	typeMap := map[tradingv1.OrderType]string{
		tradingv1.OrderType_ORDER_TYPE_MARKET:        "market",
		tradingv1.OrderType_ORDER_TYPE_LIMIT:         "limit",
		tradingv1.OrderType_ORDER_TYPE_STOP:          "stop",
		tradingv1.OrderType_ORDER_TYPE_STOP_LIMIT:    "stop_limit",
		tradingv1.OrderType_ORDER_TYPE_TRAILING_STOP: "trailing_stop",
	}

	return broker.OrderRequest{
		Symbol:       req.Symbol,
		Qty:          req.Qty,
		Side:         sideMap[req.Side],
		OrderType:    typeMap[req.OrderType],
		TimeInForce:  tifToWireString(req.TimeInForce),
		LimitPrice:   req.LimitPrice,
		StopPrice:    req.StopPrice,
		TrailPrice:   req.TrailPrice,
		TrailPercent: req.TrailPercent,
	}
}

// hideUnconfirmedFill clears fees/filled_at on a NEW offline order; call only on a response-owned copy.
func hideUnconfirmedFill(o *tradingv1.Order) {
	if o != nil && o.BrokerType == commonv1.BrokerType_BROKER_TYPE_OFFLINE &&
		o.Status == tradingv1.OrderStatus_ORDER_STATUS_NEW {
		o.Fees, o.FilledAt = nil, nil
	}
}

// normalizeFilledQty coerces a FILLED order's filled_qty to qty on read (a full fill must report
// its full quantity; some historical/poller-missed rows persisted 0). Other states are untouched.
func normalizeFilledQty(o *tradingv1.Order) {
	if o == nil {
		return
	}
	if o.Status == tradingv1.OrderStatus_ORDER_STATUS_FILLED && o.FilledQty == 0 && o.Qty > 0 {
		o.FilledQty = o.Qty
	}
}

// alpacaStatusToProto maps broker status strings to proto OrderStatus. A transient or unrecognized
// status maps to UNSPECIFIED, which callers must treat as "keep reconciling", never an overwrite.
func alpacaStatusToProto(s string) tradingv1.OrderStatus {
	switch s {
	case "new", "accepted", "pending_new":
		return tradingv1.OrderStatus_ORDER_STATUS_NEW
	case "partially_filled":
		return tradingv1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED
	case "filled":
		return tradingv1.OrderStatus_ORDER_STATUS_FILLED
	case "canceled":
		return tradingv1.OrderStatus_ORDER_STATUS_CANCELED
	case "expired":
		return tradingv1.OrderStatus_ORDER_STATUS_EXPIRED
	case "rejected", "stopped", "suspended", "calculated":
		return tradingv1.OrderStatus_ORDER_STATUS_REJECTED
	// "done_for_day" is NOT terminal and NOT a cancellation — Alpaca reports it at market close
	// before a `day` order settles to "expired"/"filled". Map to UNSPECIFIED so reconciliation continues.
	case "done_for_day":
		return tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED
	default:
		return tradingv1.OrderStatus_ORDER_STATUS_UNSPECIFIED
	}
}

// ledgerEmitTimeout bounds a single AppendEvent so a half-open connection or a server stalled
// mid-RPC surfaces as a logged error instead of silently wedging the calling goroutine.
const ledgerEmitTimeout = 10 * time.Second

const (
	appendMaxAttempts           = 2
	appendRetryBackoff          = 100 * time.Millisecond
	offlineRecomputeQueryBudget = 5 * time.Second
	// Must exceed appendMaxAttempts*ledgerEmitTimeout + appendRetryBackoff + offlineRecomputeQueryBudget,
	// or a slow ledger is cut off before its retry (asserted by TestOfflineRecomputeTimeout_CoversRetryBudget).
	offlineRecomputeTimeout = 30 * time.Second
)

// appendLedgerEvent appends an event, retrying only codes.Unavailable under one idempotency key (empty: a
// fresh uuid), and returns the last error. It never takes confirmLock: callers may hold it (non-reentrant).
func (s *TradingService) appendLedgerEvent(ctx context.Context, eventType, streamKey, userID, idempotencyKey string, payload map[string]interface{}) error {
	p, err := structpb.NewStruct(payload)
	if err != nil {
		telemetry.RecordLedgerEmit(ctx, eventType, outcomeFailed)
		return fmt.Errorf("build %s payload: %w", eventType, err)
	}
	if idempotencyKey == "" {
		idempotencyKey = uuid.NewString()
	}
	req := &ledgerv1.AppendEventRequest{
		EventType:      eventType,
		SourceService:  "xstockstrat-trading",
		StreamKey:      streamKey,
		UserId:         userID,
		Payload:        p,
		IdempotencyKey: idempotencyKey,
	}
	for attempt := 1; ; attempt++ {
		emitCtx, cancel := context.WithTimeout(ctx, ledgerEmitTimeout)
		_, err = s.ledger.AppendEvent(emitCtx, req)
		cancel()
		if err == nil || grpcstatus.Code(err) != codes.Unavailable || attempt >= appendMaxAttempts {
			telemetry.RecordLedgerEmit(ctx, eventType, ledgerEmitOutcome(err, attempt))
			return err
		}
		select {
		case <-ctx.Done():
			telemetry.RecordLedgerEmit(ctx, eventType, outcomeFailed)
			return err
		case <-time.After(appendRetryBackoff):
		}
	}
}

// persistOrderBestEffort writes order state after a broker side effect; log-only, never surfaced.
func (s *TradingService) persistOrderBestEffort(ctx context.Context, order *tradingv1.Order, path string) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ledgerEmitTimeout)
	defer cancel()
	if err := s.repo.UpsertOrder(wctx, order); err != nil {
		slog.ErrorContext(ctx, "order state write failed", "order_id", order.OrderId, "user_id", order.UserId,
			"status", order.Status.String(), "path", path, "error", err)
	}
}

// emitLedgerEvent is the fail-soft wrapper of appendLedgerEvent. Pass the order/account owner as userID for
// user-owned events (background pollers have no inbound x-user-id); pass "" for platform-scoped events.
func (s *TradingService) emitLedgerEvent(ctx context.Context, eventType, streamKey, userID string, payload map[string]interface{}) {
	if err := s.appendLedgerEvent(ctx, eventType, streamKey, userID, "", payload); err != nil {
		slog.WarnContext(ctx, "ledger emit failed", "event_type", eventType, "stream_key", streamKey, "error", err)
	}
}

const (
	outcomeOK         = "ok"
	outcomeFailed     = "failed"
	tickStateIdle     = "idle"
	tickStateSkipped  = "skipped"
	tickStateDisabled = "disabled"
)

func ledgerEmitOutcome(err error, attempt int) string {
	switch {
	case err != nil:
		return outcomeFailed
	case attempt > 1:
		return "retried_ok"
	default:
		return outcomeOK
	}
}

// alertKind is the closed trading.alert_emit label; every EmitAlert site passes one of these.
type alertKind string

const (
	alertKindReconciliation alertKind = "reconciliation"
	alertKindHalt           alertKind = "halt"
	alertKindAccount        alertKind = "account"
	alertKindBracket        alertKind = "bracket"
	alertKindCancel         alertKind = "cancel"
	alertKindReplace        alertKind = "replace"
	alertKindApproval       alertKind = "approval"
	alertKindTrade          alertKind = "trade"
	alertKindConnectivity   alertKind = "connectivity"
)

func (s *TradingService) recordAlertEmit(ctx context.Context, kind alertKind, err error) {
	outcome := outcomeOK
	if err != nil {
		outcome = outcomeFailed
	}
	telemetry.RecordAlertEmit(ctx, string(kind), outcome)
}

func submitOutcome(err error, brokerStatus tradingv1.OrderStatus) string {
	switch {
	case err != nil && isUncertainBrokerOutcome(err):
		return "uncertain"
	case errors.Is(err, broker.ErrInvalidCredentials):
		return "invalid_credentials"
	case err != nil || brokerStatus == tradingv1.OrderStatus_ORDER_STATUS_REJECTED:
		return "rejected"
	default:
		return "accepted"
	}
}

func brokerTypeLabel(brokerType int32) string {
	return strings.TrimPrefix(commonv1.BrokerType(brokerType).String(), "BROKER_TYPE_")
}

func (s *TradingService) emitApprovalAlert(ctx context.Context, order *tradingv1.Order) {
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING,
		Category:      "approval",
		Title:         fmt.Sprintf("Order requires approval: %s %s %.2f", order.Symbol, order.Side.String(), order.Qty),
		Body:          fmt.Sprintf("Order %s on %s exceeds approval threshold. Please review and approve.", order.OrderId, s.accountLabel(order.AccountId)),
		SourceService: "xstockstrat-trading",
		TargetUserId:  order.UserId,
	})
	s.recordAlertEmit(ctx, alertKindApproval, err)
	if err != nil {
		slog.WarnContext(ctx, "notify emit failed", "order_id", order.OrderId, "error", err)
	}
}

func (s *TradingService) emitFillAlert(ctx context.Context, order *tradingv1.Order) {
	_, err := s.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
		Severity: notifyv1.AlertSeverity_ALERT_SEVERITY_INFO,
		Category: "trade",
		Title: fmt.Sprintf("Order filled: %s %s %.2f @ %.4f",
			order.Symbol, order.Side.String(), order.Qty, order.FilledAvgPrice),
		Body: fmt.Sprintf("Order %s filled on %s. Symbol: %s, Qty: %.2f, Avg Price: %.4f, Mode: %s",
			order.OrderId, s.accountLabel(order.AccountId), order.Symbol, order.Qty, order.FilledAvgPrice, order.TradingMode.String()),
		SourceService: "xstockstrat-trading",
		TargetUserId:  order.UserId,
	})
	s.recordAlertEmit(ctx, alertKindTrade, err)
	if err != nil {
		slog.WarnContext(ctx, "notify fill alert failed", "order_id", order.OrderId, "error", err)
	}
}
