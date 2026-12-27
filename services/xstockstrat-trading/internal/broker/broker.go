package broker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

func callTimeout(fn func() time.Duration) time.Duration {
	if fn != nil {
		if d := fn(); d > 0 {
			return d
		}
	}
	return defaultTimeoutMs * time.Millisecond
}

// ErrInvalidCredentials is returned on a definitive broker auth rejection (HTTP 401/403) or
// deterministically unusable credentials; may come from any broker call, not only ValidateCredentials.
var ErrInvalidCredentials = errors.New("broker rejected credentials")

// ErrOutcomeUncertain marks a write that failed after the broker may already have processed it (a dropped
// connection, a 5xx, an unreadable answer); callers must treat it like a timeout, never as a rejection.
var ErrOutcomeUncertain = errors.New("broker outcome uncertain: request may have been processed")

func uncertain(err error) error {
	return fmt.Errorf("%w: %w", err, ErrOutcomeUncertain)
}

// mutationErr classes a failed order write. A rate limit, or a connection that never opened, proves
// nothing was sent: it must stay definite, or the protective flatten stops retrying.
func mutationErr(err error) error {
	var op *net.OpError
	if errors.Is(err, ErrRateLimited) || (errors.As(err, &op) && op.Op == "dial") {
		return err
	}
	return uncertain(err)
}

// mutationStatusErr classes a non-success answer to an order write: only a 5xx leaves the outcome open.
func mutationStatusErr(status int, err error) error {
	if status >= http.StatusInternalServerError {
		return uncertain(err)
	}
	return err
}

// ErrOrderNotCancelable is returned by CancelOrder when the broker refuses because the order is
// already terminal there; the order's real outcome (possibly FILLED) must be re-read via GetOrder.
var ErrOrderNotCancelable = errors.New("broker order not cancelable: already terminal")

// ErrRateLimited is a definite outcome: the broker did not process the request. It is never wrapped
// together with a context error and is never ErrInvalidCredentials.
var ErrRateLimited = errors.New("broker rate limited: request was not processed")

// ErrOrderNotFound may wrap only a definitive single-order not-found from the broker, never a list miss.
var ErrOrderNotFound = errors.New("broker order not found")

// BrokerOrder is the normalized order representation returned by any broker.
type BrokerOrder struct {
	BrokerOrderID  string
	Status         string
	FilledQty      float64 // cumulative filled quantity; zero for unfilled orders
	FilledAvgPrice float64 // zero for unfilled orders
	// Fees is the cumulative broker fee for the order; 0 when the broker exposes none.
	Fees float64
	// StopLegOrderID / TakeProfitLegOrderID hold the broker's bracket child order IDs
	// (Alpaca only; empty otherwise).
	StopLegOrderID       string
	TakeProfitLegOrderID string
	// ParentOrderID is the bracket entry a listed leg belongs to (Alpaca's list only; empty otherwise).
	ParentOrderID string
	// ClientOrderID is the broker's echo of the client-supplied order nonce.
	// Populated for Alpaca; always empty for IBKR.
	ClientOrderID string
	// Set by Alpaca's replace, single read and list only; zero from IBKR and from SubmitOrder.
	// Side is "buy" or "sell".
	Symbol, Side string
	// ReplacedBy is the id of the order that took this one's place after an edit; Replaces is the id
	// of the order this one was meant to replace.
	CreatedAt  time.Time
	ReplacedBy string
	Replaces   string
	Qty        float64
	LimitPrice float64
	StopPrice  float64
}

// BrokerPosition is a normalized position snapshot from a broker. A zero valuation field
// (CurrentPrice/MarketValue/UnrealizedPnl/UnrealizedPnlPct) means the broker did not report it.
type BrokerPosition struct {
	Symbol           string
	Quantity         float64
	AvgCost          float64
	CurrentPrice     float64
	MarketValue      float64
	UnrealizedPnl    float64
	UnrealizedPnlPct float64
	// DayPnl / DayPnlPct are the broker's intraday (today's) P&L, distinct from UnrealizedPnl
	// (total since entry). Zero means the broker did not report it (e.g. IBKR omits it).
	DayPnl    float64
	DayPnlPct float64
}

// BrokerBalance is a normalized account-balance snapshot from a broker. LastEquity is the
// previous close equity; it equals Equity when the broker reports no previous close.
type BrokerBalance struct {
	Cash        float64
	BuyingPower float64
	Equity      float64
	LastEquity  float64
}

// Broker is the interface all broker clients must satisfy.
type Broker interface {
	SubmitOrder(ctx context.Context, req OrderRequest) (*BrokerOrder, error)
	CancelOrder(ctx context.Context, brokerOrderID string) error
	// ReplaceOrder modifies a working order; a zero Qty/LimitPrice/StopPrice or empty
	// TimeInForce means "leave unchanged". Routing to the correct broker is the caller's job.
	ReplaceOrder(ctx context.Context, brokerOrderID string, req OrderRequest) (*BrokerOrder, error)
	GetOrder(ctx context.Context, brokerOrderID string) (*BrokerOrder, error)
	// SubmitBracketLegs submits a stop-loss + optional take-profit as a linked pair for a
	// parent order. IBKR only; Alpaca returns an error here (its bracket attaches at SubmitOrder).
	SubmitBracketLegs(ctx context.Context, parentBrokerOrderID, parentClientOrderID string, legs BracketLegsRequest) (*BracketLegsResponse, error)
	// ListOrders returns every order the broker currently knows for this account (bulk, single call).
	ListOrders(ctx context.Context) ([]BrokerOrder, error)
	GetPositions(ctx context.Context) ([]BrokerPosition, error)
	// GetAccount returns a normalized account-balance snapshot (cash, buying
	// power, equity, and previous-close equity for day-P&L derivation).
	GetAccount(ctx context.Context) (*BrokerBalance, error)
	IsPaper() bool
	// ValidateCredentials returns nil when the stored API secrets authenticate,
	// ErrInvalidCredentials when the broker rejects them, a wrapped error for transient failures.
	ValidateCredentials(ctx context.Context) error
}

// ClientOrderFinder reads an order by the client order id it was submitted with. Optional: IBKR has no
// such read. ErrOrderNotFound means the broker does not have the order.
type ClientOrderFinder interface {
	GetOrderByClientOrderID(ctx context.Context, clientOrderID string) (*BrokerOrder, error)
}

// OrderRequest is the normalized order placement request.
type OrderRequest struct {
	Symbol      string
	Side        string
	OrderType   string
	Qty         float64
	LimitPrice  float64
	StopPrice   float64
	TimeInForce string
	// TrailPrice / TrailPercent carry the trailing-stop offset on submission.
	// Exactly one is non-zero for a trailing_stop order; both are zero otherwise.
	TrailPrice   float64
	TrailPercent float64
	// Trail is the new trailing-stop offset on a replace; zero means "leave unchanged".
	Trail float64
	// ClientOrderID is forwarded to the broker for idempotency so a retried
	// submission is de-duplicated instead of placing a second order.
	ClientOrderID string
	// BracketStopPrice / BracketTakeProfitPrice, when non-zero, request an Alpaca-native bracket
	// order — distinct from StopPrice, which is a STOP/STOP_LIMIT entry's real broker-trigger price.
	BracketStopPrice       float64
	BracketTakeProfitPrice float64
}

// BracketLegsRequest carries the stop-loss + optional take-profit leg parameters for
// a broker that submits bracket children as a follow-up call.
type BracketLegsRequest struct {
	Symbol          string
	Side            string // opposite of the entry side — "sell" to close a long, "buy" to close a short
	Qty             float64
	StopPrice       float64 // required
	TakeProfitPrice float64 // 0 = no take-profit leg
	TimeInForce     string
}

// BracketLegsResponse carries the broker-assigned IDs for the submitted legs.
type BracketLegsResponse struct {
	StopLegOrderID       string
	TakeProfitLegOrderID string // empty when TakeProfitPrice was 0
}
