package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/xstockstrat/trading/internal/alpacapace"
)

// ClientConfig holds Alpaca broker API credentials and routing config.
type ClientConfig struct {
	APIKey    string
	APISecret string
	PaperURL  string // e.g. https://paper-api.alpaca.markets
	LiveURL   string // e.g. https://api.alpaca.markets
	Paper     bool   // when true, routes to PaperURL; when false, routes to LiveURL
	// Timeout is read before every request; nil or a non-positive result falls back to defaultTimeoutMs.
	Timeout func() time.Duration
	// RateLimitBudget is read before every request; nil or a non-positive result means the adaptive
	// rate limit is off and do makes exactly one unpaced attempt (trading.broker.adaptive_rate_limit_enabled).
	RateLimitBudget func() time.Duration
}

// defaultTimeoutMs matches the documented trading.broker.timeout_ms default.
const defaultTimeoutMs = 5000

// Client submits and manages orders via Alpaca's broker REST API.
type Client struct {
	cfg        ClientConfig
	httpClient *http.Client

	pacer *alpacapace.Pacer
	// Test seams. Deadlines are derived from durations measured on now, never from a now timestamp.
	now    func() time.Time
	sleep  func(ctx context.Context, d time.Duration) error
	jitter func() time.Duration
}

func NewClient(cfg ClientConfig) *Client {
	if cfg.PaperURL == "" {
		cfg.PaperURL = "https://paper-api.alpaca.markets"
	}
	if cfg.LiveURL == "" {
		cfg.LiveURL = "https://api.alpaca.markets"
	}
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{},
		pacer:      alpacapace.NewPacer(),
		now:        time.Now,
		sleep:      sleepContext,
		jitter:     func() time.Duration { return rand.N(alpacapace.MaxJitter) },
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// readStatusErr types the two refusals of a reconciliation read that are not an outage: rejected
// credentials and a rate limit. Every other status stays an untyped error.
func readStatusErr(status int, msg string) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%s: %w", msg, ErrInvalidCredentials)
	case http.StatusTooManyRequests:
		return fmt.Errorf("%s: %w", msg, ErrRateLimited)
	}
	return errors.New(msg)
}

func (c *Client) timeout() time.Duration {
	return callTimeout(c.cfg.Timeout)
}

// do sends req under a deadline of c.timeout(); the deadline is released when the caller closes resp.Body.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	if c.cfg.RateLimitBudget != nil {
		if budget := c.cfg.RateLimitBudget(); budget > 0 {
			return c.doPaced(req, budget)
		}
	}
	ctx, cancel := context.WithTimeout(req.Context(), c.timeout())
	resp, err := c.httpClient.Do(req.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

// doPaced paces from Alpaca's rate-limit headers and retries a 429 only, inside budget. Trading fails fast:
// a non-zero wait starts only if the wait plus one full timeout still ends by the call's end (inclusive).
func (c *Client) doPaced(req *http.Request, budget time.Duration) (*http.Response, error) {
	timeout, start := c.timeout(), c.now()
	end := start.Add(budget)
	if deadline, ok := req.Context().Deadline(); ok {
		if callerEnd := start.Add(time.Until(deadline)); callerEnd.Before(end) {
			end = callerEnd
		}
	}
	// A mutation, once it may have been sent, must run to an answer or a timeout: caller cancellation
	// mid-retry would turn a broker-accepted order into a local REJECTED.
	loopCtx, release := req.Context(), context.CancelFunc(func() {})
	if req.Method != http.MethodGet {
		loopCtx, release = context.WithTimeout(context.WithoutCancel(req.Context()), max(end.Sub(start), 0))
	}
	host := req.URL.Host
	key := c.pacer.Key(host, c.cfg.APIKey)
	for attempt := 1; ; attempt++ {
		jitter := c.jitter()
		if r := c.pacer.Reserve(key, c.now(), end.Add(-timeout-jitter), jitter); r.Wait > 0 {
			if err := c.pause(loopCtx, host, key, r.Wait, r.Fits, r.Hold); err != nil {
				release()
				return nil, err
			}
		}
		attemptCtx, cancel := context.WithTimeout(loopCtx, min(timeout, max(end.Sub(c.now()), 0)))
		send := req.Clone(attemptCtx)
		if attempt > 1 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				cancel()
				release()
				return nil, fmt.Errorf("replay request body: %w", err)
			}
			send.Body = body
		}
		resp, err := c.httpClient.Do(send)
		if err != nil {
			cancel()
			release()
			return nil, err
		}
		if headers, ok := alpacapace.ParseHeaders(resp.Header); ok {
			c.pacer.Observe(key, headers, c.now())
		}
		if resp.StatusCode != http.StatusTooManyRequests {
			resp.Body = &cancelOnClose{ReadCloser: resp.Body, cancel: func() { cancel(); release() }}
			return resp, nil
		}
		reset, _ := alpacapace.ParseReset(resp.Header)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		cancel()
		now := c.now()
		wait := alpacapace.RetryWait(attempt, now, reset, c.jitter())
		if err := c.pause(loopCtx, host, key, wait, !now.Add(wait+timeout).After(end), true); err != nil {
			release()
			return nil, err
		}
	}
}

// pause sleeps one adaptive wait or refuses it. The error wraps only ErrRateLimited, so the outcome stays
// definite even when a context ended the wait. throttled is a hold or a 429 wait; a spread slot is not logged.
func (c *Client) pause(ctx context.Context, host string, key alpacapace.Key, wait time.Duration, fits, throttled bool) error {
	now := c.now()
	if throttled && c.pacer.WarnOnce(key, now, now.Add(wait)) {
		slog.WarnContext(ctx, "alpaca broker rate limit: throttled", "host", host, "wait_ms", wait.Milliseconds())
	}
	if !fits || c.sleep(ctx, wait) != nil {
		return fmt.Errorf("alpaca broker rate limited by %s: %w", host, ErrRateLimited)
	}
	return nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func (c *Client) baseURL() string {
	if c.cfg.Paper {
		return c.cfg.PaperURL
	}
	return c.cfg.LiveURL
}

// IsPaper reports whether this client is configured for paper trading.
func (c *Client) IsPaper() bool {
	return c.cfg.Paper
}

// HTTPTimeout returns the deadline the next request will use.
func (c *Client) HTTPTimeout() time.Duration {
	return c.timeout()
}

// AlpacaOrder mirrors the Alpaca v2 order response object.
type AlpacaOrder struct {
	ID             string `json:"id"`
	ClientOrderID  string `json:"client_order_id"`
	Status         string `json:"status"`
	Symbol         string `json:"symbol"`
	Qty            string `json:"qty"`
	FilledQty      string `json:"filled_qty"`
	FilledAvgPrice string `json:"filled_avg_price"`
	Side           string `json:"side"`
	Type           string `json:"type"`
	TimeInForce    string `json:"time_in_force"`
	LimitPrice     string `json:"limit_price"`
	StopPrice      string `json:"stop_price"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	ReplacedBy     string `json:"replaced_by"`
	Replaces       string `json:"replaces"`
	// Legs are a bracket entry's children, one level deep; the reads carry them only with nested=true.
	Legs []AlpacaOrder `json:"legs"`
}

// SubmitOrder places an order via POST /v2/orders.
// Returns the normalized broker order including the broker-assigned order ID.
func (c *Client) SubmitOrder(ctx context.Context, req OrderRequest) (*BrokerOrder, error) {
	type stopLossLeg struct {
		StopPrice string `json:"stop_price"`
	}
	type takeProfitLeg struct {
		LimitPrice string `json:"limit_price"`
	}
	alpacaReq := struct {
		Symbol        string `json:"symbol"`
		Qty           string `json:"qty"`
		Side          string `json:"side"`          // "buy" or "sell"
		Type          string `json:"type"`          // "market", "limit", "stop", "stop_limit", "trailing_stop"
		TimeInForce   string `json:"time_in_force"` // "day", "gtc", "opg", "cls", "ioc", "fok"
		LimitPrice    string `json:"limit_price,omitempty"`
		StopPrice     string `json:"stop_price,omitempty"`
		TrailPrice    string `json:"trail_price,omitempty"`
		TrailPercent  string `json:"trail_percent,omitempty"`
		ClientOrderID string `json:"client_order_id,omitempty"`
		// OrderClass/StopLoss/TakeProfit request an Alpaca-native bracket order — distinct from
		// the top-level StopPrice above (a STOP/STOP_LIMIT entry's real broker-trigger price).
		OrderClass string         `json:"order_class,omitempty"`
		StopLoss   *stopLossLeg   `json:"stop_loss,omitempty"`
		TakeProfit *takeProfitLeg `json:"take_profit,omitempty"`
	}{
		Symbol:        req.Symbol,
		Qty:           strconv.FormatFloat(req.Qty, 'f', -1, 64),
		Side:          req.Side,
		Type:          req.OrderType,
		TimeInForce:   req.TimeInForce,
		ClientOrderID: req.ClientOrderID,
	}
	if req.LimitPrice != 0 {
		alpacaReq.LimitPrice = strconv.FormatFloat(req.LimitPrice, 'f', -1, 64)
	}
	if req.StopPrice != 0 {
		alpacaReq.StopPrice = strconv.FormatFloat(req.StopPrice, 'f', -1, 64)
	}
	// Trailing-stop offset: Alpaca accepts exactly one of trail_price / trail_percent.
	if req.TrailPrice != 0 {
		alpacaReq.TrailPrice = strconv.FormatFloat(req.TrailPrice, 'f', -1, 64)
	}
	if req.TrailPercent != 0 {
		alpacaReq.TrailPercent = strconv.FormatFloat(req.TrailPercent, 'f', -1, 64)
	}
	if req.BracketStopPrice != 0 {
		alpacaReq.OrderClass = "bracket"
		alpacaReq.StopLoss = &stopLossLeg{StopPrice: strconv.FormatFloat(req.BracketStopPrice, 'f', -1, 64)}
		if req.BracketTakeProfitPrice != 0 {
			alpacaReq.TakeProfit = &takeProfitLeg{LimitPrice: strconv.FormatFloat(req.BracketTakeProfitPrice, 'f', -1, 64)}
		}
	}

	body, err := json.Marshal(alpacaReq)
	if err != nil {
		return nil, fmt.Errorf("marshal order request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v2/orders", c.baseURL()),
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.setAuthHeaders(httpReq)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.do(httpReq)
	if err != nil {
		return nil, mutationErr(fmt.Errorf("submit order: %w", err))
	}
	defer resp.Body.Close() //nolint:errcheck

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, uncertain(fmt.Errorf("read response: %w", err))
	}

	if resp.StatusCode != http.StatusOK {
		return nil, mutationStatusErr(resp.StatusCode, fmt.Errorf("alpaca broker error (status %d): %s", resp.StatusCode, string(respBody)))
	}

	var alpacaResp AlpacaOrder
	if err := json.Unmarshal(respBody, &alpacaResp); err != nil {
		return nil, uncertain(fmt.Errorf("decode order response: %w", err))
	}
	// A market order may already carry filled_qty/filled_avg_price on the submit response;
	// parse them so an order filled on submit isn't left at 0 (the fill poller skips FILLED orders).
	var filledAvgPrice float64
	if alpacaResp.FilledAvgPrice != "" {
		filledAvgPrice, _ = strconv.ParseFloat(alpacaResp.FilledAvgPrice, 64)
	}
	var filledQty float64
	if alpacaResp.FilledQty != "" {
		filledQty, _ = strconv.ParseFloat(alpacaResp.FilledQty, 64)
	}
	out := &BrokerOrder{BrokerOrderID: alpacaResp.ID, Status: alpacaResp.Status, FilledQty: filledQty, FilledAvgPrice: filledAvgPrice}
	// A bracket order nests its child (stop-loss/take-profit) leg IDs under "legs".
	for _, leg := range alpacaResp.Legs {
		switch leg.Type {
		case "stop":
			out.StopLegOrderID = leg.ID
		case "limit":
			out.TakeProfitLegOrderID = leg.ID
		}
	}
	return out, nil
}

// CancelOrder cancels a broker order via DELETE /v2/orders/{order_id}.
func (c *Client) CancelOrder(ctx context.Context, brokerOrderID string) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		fmt.Sprintf("%s/v2/orders/%s", c.baseURL(), brokerOrderID),
		nil,
	)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	c.setAuthHeaders(httpReq)

	resp, err := c.do(httpReq)
	if err != nil {
		return fmt.Errorf("cancel order: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode == http.StatusUnprocessableEntity {
		return ErrOrderNotCancelable
	}
	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("alpaca cancel error (status %d): %s", resp.StatusCode, string(body))
	}
	return nil
}

// normalized is the BrokerOrder of a replace, a single read and a list row. The leg ids are needed
// by the fill poller for a bracket entry that fills after its submit; a bad created_at stays zero.
func (o AlpacaOrder) normalized() BrokerOrder {
	num := func(s string) float64 {
		v, _ := strconv.ParseFloat(s, 64)
		return v
	}
	out := BrokerOrder{
		BrokerOrderID: o.ID, ClientOrderID: o.ClientOrderID, Symbol: o.Symbol, Side: o.Side, Status: o.Status, ReplacedBy: o.ReplacedBy, Replaces: o.Replaces,
		FilledQty: num(o.FilledQty), FilledAvgPrice: num(o.FilledAvgPrice),
		Qty: num(o.Qty), LimitPrice: num(o.LimitPrice), StopPrice: num(o.StopPrice),
	}
	out.CreatedAt, _ = time.Parse(time.RFC3339, o.CreatedAt)
	for _, leg := range o.Legs {
		switch leg.Type {
		case "stop":
			out.StopLegOrderID = leg.ID
		case "limit":
			out.TakeProfitLegOrderID = leg.ID
		}
	}
	return out
}

// ReplaceOrder modifies a working order via PATCH /v2/orders/{order_id}. Only changed fields
// are sent; a zero Qty/LimitPrice/StopPrice or empty TimeInForce is omitted (left unchanged).
func (c *Client) ReplaceOrder(ctx context.Context, brokerOrderID string, req OrderRequest) (*BrokerOrder, error) {
	alpacaReq := struct {
		Qty         string `json:"qty,omitempty"`
		LimitPrice  string `json:"limit_price,omitempty"`
		StopPrice   string `json:"stop_price,omitempty"`
		Trail       string `json:"trail,omitempty"`
		TimeInForce string `json:"time_in_force,omitempty"`
	}{}
	if req.Qty != 0 {
		alpacaReq.Qty = strconv.FormatFloat(req.Qty, 'f', -1, 64)
	}
	if req.LimitPrice != 0 {
		alpacaReq.LimitPrice = strconv.FormatFloat(req.LimitPrice, 'f', -1, 64)
	}
	if req.StopPrice != 0 {
		alpacaReq.StopPrice = strconv.FormatFloat(req.StopPrice, 'f', -1, 64)
	}
	if req.Trail != 0 {
		alpacaReq.Trail = strconv.FormatFloat(req.Trail, 'f', -1, 64)
	}
	if req.TimeInForce != "" {
		alpacaReq.TimeInForce = req.TimeInForce
	}

	body, err := json.Marshal(alpacaReq)
	if err != nil {
		return nil, fmt.Errorf("marshal replace request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPatch,
		fmt.Sprintf("%s/v2/orders/%s", c.baseURL(), brokerOrderID),
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.setAuthHeaders(httpReq)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.do(httpReq)
	if err != nil {
		return nil, mutationErr(fmt.Errorf("replace order: %w", err))
	}
	defer resp.Body.Close() //nolint:errcheck

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, uncertain(fmt.Errorf("read response: %w", err))
	}

	if resp.StatusCode != http.StatusOK {
		return nil, mutationStatusErr(resp.StatusCode, fmt.Errorf("alpaca replace error (status %d): %s", resp.StatusCode, string(respBody)))
	}

	var alpacaResp AlpacaOrder
	if err := json.Unmarshal(respBody, &alpacaResp); err != nil {
		return nil, uncertain(fmt.Errorf("decode replace response: %w", err))
	}
	out := alpacaResp.normalized()
	return &out, nil
}

// GetOrder fetches a broker order's current state via GET /v2/orders/{order_id}.
func (c *Client) GetOrder(ctx context.Context, brokerOrderID string) (*BrokerOrder, error) {
	return c.readOrder(ctx, "/v2/orders/"+brokerOrderID+"?nested=true")
}

var _ ClientOrderFinder = (*Client)(nil)

// GetOrderByClientOrderID fetches an order via GET /v2/orders:by_client_order_id.
func (c *Client) GetOrderByClientOrderID(ctx context.Context, clientOrderID string) (*BrokerOrder, error) {
	return c.readOrder(ctx, "/v2/orders:by_client_order_id?client_order_id="+url.QueryEscape(clientOrderID))
}

func (c *Client) readOrder(ctx context.Context, path string) (*BrokerOrder, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+path, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.setAuthHeaders(httpReq)

	resp, err := c.do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("get order: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("alpaca get order error (status %d): %s: %w", resp.StatusCode, string(respBody), ErrOrderNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("alpaca get order error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var alpacaResp AlpacaOrder
	if err := json.Unmarshal(respBody, &alpacaResp); err != nil {
		return nil, fmt.Errorf("decode order response: %w", err)
	}
	out := alpacaResp.normalized()
	return &out, nil
}

// ListOrdersLimit is the Alpaca bulk-list ceiling; a list holding this many rows may be
// truncated. Legs count as rows: whether the limit counts them is not documented.
const ListOrdersLimit = 500

// ListOrders fetches every order Alpaca knows for this account via GET /v2/orders.
// status=all keeps just-filled/canceled orders visible; limit=500 is the bulk-list ceiling; nested=true
// tells which entry a leg belongs to, and each leg is returned as its own row.
func (c *Client) ListOrders(ctx context.Context) ([]BrokerOrder, error) {
	endpoint := fmt.Sprintf("%s/v2/orders?status=all&nested=true&limit=%d", c.baseURL(), ListOrdersLimit)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.setAuthHeaders(httpReq)

	resp, err := c.do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, readStatusErr(resp.StatusCode, fmt.Sprintf("alpaca list orders error (status %d): %s", resp.StatusCode, string(respBody)))
	}

	var alpacaOrders []AlpacaOrder
	if err := json.Unmarshal(respBody, &alpacaOrders); err != nil {
		return nil, fmt.Errorf("decode list orders response: %w", err)
	}
	orders := make([]BrokerOrder, 0, len(alpacaOrders))
	for _, o := range alpacaOrders {
		orders = append(orders, o.normalized())
		for _, leg := range o.Legs {
			row := leg.normalized()
			row.ParentOrderID = o.ID
			orders = append(orders, row)
		}
	}
	return orders, nil
}

// GetPositions fetches all open positions via GET /v2/positions.
func (c *Client) GetPositions(ctx context.Context) ([]BrokerPosition, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"/v2/positions", nil)
	if err != nil {
		return nil, fmt.Errorf("alpaca GetPositions: build request: %w", err)
	}
	c.setAuthHeaders(req)
	resp, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("alpaca GetPositions: http: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, readStatusErr(resp.StatusCode, fmt.Sprintf("alpaca GetPositions: status %d: %s", resp.StatusCode, body))
	}
	// Alpaca returns these monetary fields as decimal strings (parsed below). current_price/
	// market_value/unrealized_pl(pc) are mark-to-market; intraday_pl(pc) is today's P&L.
	var raw []struct {
		Symbol         string `json:"symbol"`
		Qty            string `json:"qty"`
		AvgCost        string `json:"avg_entry_price"`
		CurrentPrice   string `json:"current_price"`
		MarketValue    string `json:"market_value"`
		UnrealizedPL   string `json:"unrealized_pl"`
		UnrealizedPLPC string `json:"unrealized_plpc"`
		IntradayPL     string `json:"unrealized_intraday_pl"`
		IntradayPLPC   string `json:"unrealized_intraday_plpc"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("alpaca GetPositions: unmarshal: %w", err)
	}
	positions := make([]BrokerPosition, 0, len(raw))
	for _, r := range raw {
		qty, _ := strconv.ParseFloat(r.Qty, 64)
		avg, _ := strconv.ParseFloat(r.AvgCost, 64)
		currentPrice, _ := strconv.ParseFloat(r.CurrentPrice, 64)
		marketValue, _ := strconv.ParseFloat(r.MarketValue, 64)
		unrealizedPL, _ := strconv.ParseFloat(r.UnrealizedPL, 64)
		unrealizedPLPC, _ := strconv.ParseFloat(r.UnrealizedPLPC, 64)
		intradayPL, _ := strconv.ParseFloat(r.IntradayPL, 64)
		intradayPLPC, _ := strconv.ParseFloat(r.IntradayPLPC, 64)
		positions = append(positions, BrokerPosition{
			Symbol:           r.Symbol,
			Quantity:         qty,
			AvgCost:          avg,
			CurrentPrice:     currentPrice,
			MarketValue:      marketValue,
			UnrealizedPnl:    unrealizedPL,
			UnrealizedPnlPct: unrealizedPLPC,
			DayPnl:           intradayPL,
			DayPnlPct:        intradayPLPC,
		})
	}
	return positions, nil
}

// GetAccount fetches the account balance via GET /v2/account. Alpaca returns monetary fields
// as decimal strings; last_equity is the previous close, used to derive day P&L.
func (c *Client) GetAccount(ctx context.Context) (*BrokerBalance, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"/v2/account", nil)
	if err != nil {
		return nil, fmt.Errorf("alpaca GetAccount: build request: %w", err)
	}
	c.setAuthHeaders(req)
	resp, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("alpaca GetAccount: http: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("alpaca GetAccount: status %d: %s", resp.StatusCode, body)
	}
	var raw struct {
		Cash        string `json:"cash"`
		BuyingPower string `json:"buying_power"`
		Equity      string `json:"equity"`
		LastEquity  string `json:"last_equity"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("alpaca GetAccount: unmarshal: %w", err)
	}
	cash, _ := strconv.ParseFloat(raw.Cash, 64)
	buyingPower, _ := strconv.ParseFloat(raw.BuyingPower, 64)
	equity, _ := strconv.ParseFloat(raw.Equity, 64)
	lastEquity, _ := strconv.ParseFloat(raw.LastEquity, 64)
	if lastEquity == 0 {
		lastEquity = equity
	}
	return &BrokerBalance{
		Cash:        cash,
		BuyingPower: buyingPower,
		Equity:      equity,
		LastEquity:  lastEquity,
	}, nil
}

// ValidateCredentials confirms the API key/secret via GET /v2/account: 401/403 maps to
// ErrInvalidCredentials; other non-200s and transport errors return as wrapped (transient) errors.
func (c *Client) ValidateCredentials(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"/v2/account", nil)
	if err != nil {
		return fmt.Errorf("alpaca ValidateCredentials: build request: %w", err)
	}
	c.setAuthHeaders(req)
	resp, err := c.do(req)
	if err != nil {
		return fmt.Errorf("alpaca ValidateCredentials: http: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrInvalidCredentials
	default:
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("alpaca ValidateCredentials: status %d: %s", resp.StatusCode, body)
	}
}

func (c *Client) setAuthHeaders(req *http.Request) {
	req.Header.Set("APCA-API-KEY-ID", c.cfg.APIKey)
	req.Header.Set("APCA-API-SECRET-KEY", c.cfg.APISecret)
}

// SubmitBracketLegs is unsupported for Alpaca — its bracket attaches atomically at entry
// submission (SubmitOrder's order_class/stop_loss/take_profit fields), not as a follow-up call.
func (c *Client) SubmitBracketLegs(ctx context.Context, parentBrokerOrderID, parentClientOrderID string, legs BracketLegsRequest) (*BracketLegsResponse, error) {
	return nil, fmt.Errorf("alpaca: bracket legs attach atomically at order submission; SubmitBracketLegs is not supported")
}

var _ Broker = (*Client)(nil)
