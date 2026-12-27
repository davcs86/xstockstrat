package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/xstockstrat/notify/internal/urlrule"
)

// Fixed invariant (F-07): a push service that sends or accepts nothing for this long has failed. It is
// not the message TTL.
const pushInactivityLimit = 10 * time.Second

// Push POSTs Web Push messages the way the web-push library did.
type Push struct{ transport *http.Transport }

// NewPush trusts roots, or the system roots when it is nil. It connects to public addresses only: the
// endpoint is whatever a browser registered.
func NewPush(roots *x509.CertPool) *Push {
	return NewPushVia((&net.Dialer{Control: refuseNonPublic}).DialContext, roots)
}

// NewPushVia is for tests: a dial of their own reaches a local receiver, which NewPush refuses.
func NewPushVia(dial func(context.Context, string, string) (net.Conn, error), roots *x509.CertPool) *Push {
	return newPush(dial, roots, pushInactivityLimit)
}

func newPush(dial func(context.Context, string, string) (net.Conn, error), roots *x509.CertPool, limit time.Duration) *Push {
	d := dialer{dial: dial, roots: roots, limit: limit, onTimeout: os.ErrDeadlineExceeded,
		wrap: func(c net.Conn) net.Conn { return &activeConn{Conn: c, limit: limit} }}
	return &Push{transport: &http.Transport{
		Proxy:              nil,
		DialTLSContext:     d.tls,
		TLSNextProto:       map[string]func(string, *tls.Conn) http.RoundTripper{},
		DisableCompression: true,
	}}
}

// activeConn fails once limit passes without progress in either direction. Both deadlines move on every
// call: the transport keeps a read parked while it writes.
type activeConn struct {
	net.Conn
	limit time.Duration
}

func (c *activeConn) Read(p []byte) (int, error) {
	if err := c.SetDeadline(time.Now().Add(c.limit)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func (c *activeConn) Write(p []byte) (int, error) {
	if err := c.SetDeadline(time.Now().Add(c.limit)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

// Post sends one message and reads the whole answer before judging it. Redirects are not followed.
func (p *Push) Post(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (status int, err error) {
	// A nil entry stops net/http from adding its own User-Agent.
	h := http.Header{"User-Agent": nil}
	for name, value := range header {
		h[name] = []string{value}
	}
	resp, err := p.transport.RoundTrip(newRequest(ctx, http.MethodPost, u, h, body))
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}
