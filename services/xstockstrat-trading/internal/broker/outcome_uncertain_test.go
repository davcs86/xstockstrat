package broker_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xstockstrat/trading/internal/broker"
)

func dropConnection(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

// @AC-10 @feature-403
func TestAlpaca_RefusedOrUncertain_F403_AC10(t *testing.T) {
	status := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, code, body) }
	}
	for _, tc := range []struct {
		name      string
		answer    http.HandlerFunc
		closed    bool
		uncertain bool
	}{
		{name: "502", answer: status(http.StatusBadGateway, `{}`), uncertain: true},
		{name: "dropped connection", answer: func(w http.ResponseWriter, _ *http.Request) { dropConnection(w) }, uncertain: true},
		{name: "unreadable 200", answer: status(http.StatusOK, `<html>`), uncertain: true},
		{name: "422", answer: status(http.StatusUnprocessableEntity, `{"code":42210000}`)},
		{name: "429", answer: status(http.StatusTooManyRequests, `{}`)},
		{name: "connection never opened", answer: status(http.StatusOK, `{}`), closed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.answer)
			defer srv.Close()
			if tc.closed {
				srv.Close()
			}
			c := broker.NewClient(broker.ClientConfig{APIKey: "k", APISecret: "s", PaperURL: srv.URL, Paper: true})
			_, submitErr := c.SubmitOrder(context.Background(), broker.OrderRequest{Symbol: "AAPL", Side: "buy", OrderType: "market", Qty: 1, TimeInForce: "day"})
			_, replaceErr := c.ReplaceOrder(context.Background(), "b-1", broker.OrderRequest{Qty: 2})
			for op, err := range map[string]error{"submit": submitErr, "replace": replaceErr} {
				if err == nil {
					t.Fatalf("%s returned no error", op)
				}
				if got := errors.Is(err, broker.ErrOutcomeUncertain); got != tc.uncertain {
					t.Errorf("%s: uncertain = %v, want %v (err: %v)", op, got, tc.uncertain, err)
				}
			}
		})
	}
}

// @AC-11 @feature-403
func TestIBKR_RefusedOrUncertain_F403_AC11(t *testing.T) {
	const prompt = `[{"id":"p-1","message":["Order size exceeds the precautionary limit"]}]`
	for _, tc := range []struct {
		name           string
		order, confirm http.HandlerFunc
		uncertain      bool
	}{
		{name: "503", order: ibkrAnswer(503, `{}`), uncertain: true},
		{name: "dropped connection", order: func(w http.ResponseWriter, _ *http.Request) { dropConnection(w) }, uncertain: true},
		{name: "not a reply", order: ibkrAnswer(200, `<html>`), uncertain: true},
		{name: "a reply without an order id", order: ibkrAnswer(200, `[{"order_status":"Submitted"}]`), uncertain: true},
		{name: "confirmation 502", order: ibkrAnswer(200, prompt), confirm: ibkrAnswer(502, `{}`), uncertain: true},
		{name: "error text", order: ibkrAnswer(200, `{"error":"Insufficient funds"}`)},
		{name: "error text in a list", order: ibkrAnswer(200, `[{"error":"Insufficient funds"}]`)},
		{name: "confirmation error text", order: ibkrAnswer(200, prompt), confirm: ibkrAnswer(200, `{"error":"Insufficient funds"}`)},
		{name: "400", order: ibkrAnswer(400, `{"error":"bad"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := lenientIBKRClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/iserver/secdef/search":
					writeJSON(w, http.StatusOK, ibkrConidReply)
				case "/iserver/reply/p-1":
					tc.confirm(w, r)
				default:
					tc.order(w, r)
				}
			}), nil)
			_, submitErr := c.SubmitOrder(context.Background(), broker.OrderRequest{Symbol: "AAPL", Side: "buy", OrderType: "market", Qty: 1, TimeInForce: "day"})
			_, replaceErr := c.ReplaceOrder(context.Background(), "b-1", broker.OrderRequest{Qty: 2})
			for op, err := range map[string]error{"submit": submitErr, "replace": replaceErr} {
				if err == nil {
					t.Fatalf("%s returned no error", op)
				}
				if got := errors.Is(err, broker.ErrOutcomeUncertain); got != tc.uncertain {
					t.Errorf("%s: uncertain = %v, want %v (err: %v)", op, got, tc.uncertain, err)
				}
			}
		})
	}
}

func ibkrAnswer(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, code, body) }
}
