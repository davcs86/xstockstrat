package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/urlrule"
)

const (
	// Fixed invariants (F-07): the limits of Node's fetch, which apply whatever the request timeout is.
	connectLimit       = 10 * time.Second
	idleLimit          = 4 * time.Second
	maxResponseHeaders = 16 * 1024
	maxRedirects       = 20
)

// Fetch POSTs the way Node's fetch did. It calls the transport directly: http.Client would add a
// Referer (the Slack URL is a secret), follow redirects by its own rules and quote URLs in errors.
type Fetch struct{ transport *http.Transport }

// NewFetch trusts roots, or the system roots when it is nil.
func NewFetch(roots *x509.CertPool) *Fetch {
	return newFetch(dialer{dial: (&net.Dialer{}).DialContext, roots: roots, limit: connectLimit, onTimeout: errConnectTimeout})
}

func newFetch(d dialer) *Fetch {
	return &Fetch{transport: &http.Transport{
		// The proxy variables are ignored, as Node's fetch does: a proxy would see allowlisted deliveries.
		Proxy:                  nil,
		DialContext:            d.plain,
		DialTLSContext:         d.tls,
		TLSNextProto:           map[string]func(string, *tls.Conn) http.RoundTripper{},
		IdleConnTimeout:        idleLimit,
		MaxResponseHeaderBytes: maxResponseHeaders,
	}}
}

// dialer opens connections within limit, which the TCP connect and the TLS handshake share.
type dialer struct {
	dial      func(ctx context.Context, network, addr string) (net.Conn, error)
	roots     *x509.CertPool
	limit     time.Duration
	onTimeout error
	// wrap, when set, sees the raw connection before the handshake.
	wrap func(net.Conn) net.Conn
}

func (d dialer) plain(ctx context.Context, network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, d.limit)
	defer cancel()
	conn, err := d.dial(ctx, network, addr)
	return conn, asTimeout(err, d.onTimeout)
}

func (d dialer) tls(ctx context.Context, network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, d.limit)
	defer cancel()
	raw, err := d.plain(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	if d.wrap != nil {
		raw = d.wrap(raw)
	}
	conn := tls.Client(raw, &tls.Config{RootCAs: d.roots, ServerName: host, NextProtos: []string{"http/1.1"}, MinVersion: tls.VersionTLS12})
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, asTimeout(err, d.onTimeout)
	}
	return conn, nil
}

// asTimeout replaces a timed-out dial or handshake error, whose text and type vary, by one sentinel. A
// DNS failure keeps its own class.
func asTimeout(err, onTimeout error) error {
	var timeout net.Error
	var dns *net.DNSError
	if err != nil && !errors.As(err, &dns) && (errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout()) {
		return onTimeout
	}
	return err
}

// Response is what a sender may look at; the body is never read.
type Response struct {
	Status int
	header http.Header
}

// NewResponse builds the answer a stub transport gives.
func NewResponse(status int, retryAfter ...string) Response {
	return Response{Status: status, header: http.Header{"Retry-After": retryAfter}}
}

// RetryAfter is the header as fetch's Headers.get returns it.
func (r Response) RetryAfter() string { return strings.Join(r.header.Values("Retry-After"), ", ") }

// Post makes exactly one round trip: a redirect is returned, never followed, because following it
// would bypass the allowlist or carry a bearer key to another host.
func (f *Fetch) Post(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (Response, error) {
	resp, err := f.roundTrip(ctx, http.MethodPost, u, header, body)
	if err != nil {
		return Response{}, err
	}
	return Response{Status: resp.StatusCode, header: resp.Header}, nil
}

// PostFollow follows redirects by the rules of the Fetch standard.
func (f *Fetch) PostFollow(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (Response, error) {
	method := http.MethodPost
	header = maps.Clone(header)
	for redirects := 0; ; redirects++ {
		resp, err := f.roundTrip(ctx, method, u, header, body)
		if err != nil {
			return Response{}, err
		}
		location := resp.Header.Get("Location")
		if !isRedirect(resp.StatusCode) || location == "" {
			return Response{Status: resp.StatusCode, header: resp.Header}, nil
		}
		next, ok := u.Resolve(location)
		if !ok || next.Credentials || redirects == maxRedirects {
			return Response{}, errRedirect
		}
		if resp.StatusCode <= http.StatusSeeOther {
			method, body = http.MethodGet, nil
			delete(header, "Content-Type")
		}
		if next.Scheme != u.Scheme || next.Authority() != u.Authority() {
			delete(header, "Authorization")
		}
		u = next
	}
}

func isRedirect(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func (f *Fetch) roundTrip(ctx context.Context, method string, u urlrule.URL, header map[string]string, body []byte) (*http.Response, error) {
	if u.Credentials {
		return nil, errRedirect
	}
	if port, err := strconv.Atoi(u.Port); err != nil || badPorts[port] {
		return nil, errBadPort
	}
	h := make(http.Header, len(header))
	for name, value := range header {
		v, err := jscompat.HTTPHeaderValue(value)
		if err != nil {
			return nil, err
		}
		h[name] = []string{v}
	}
	resp, err := f.transport.RoundTrip(newRequest(ctx, method, u, h, body))
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode < http.StatusOK {
		return nil, errNoFinalStatus
	}
	return resp, nil
}

// newRequest builds the request from the checked parts: the host that is dialed is the host that was
// compared with the allowlist, and the target is sent byte for byte.
func newRequest(ctx context.Context, method string, u urlrule.URL, header http.Header, body []byte) *http.Request {
	hostHeader := u.Host
	if (u.Scheme == "https" && u.Port != "443") || (u.Scheme == "http" && u.Port != "80") {
		hostHeader = u.Authority()
	}
	target := &url.URL{Scheme: u.Scheme, Host: u.Authority(), Opaque: u.Target}
	if strings.HasPrefix(u.Target, "//") {
		// net/http reads an opaque "//…" as an authority: send the absolute form instead.
		target.Opaque = "//" + hostHeader + u.Target
	}
	req := (&http.Request{
		Method: method, URL: target, Host: hostHeader, Header: header,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
	}).WithContext(ctx)
	if body != nil {
		req.ContentLength = int64(len(body))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(string(body))), nil }
		req.Body, _ = req.GetBody()
	}
	return req
}
