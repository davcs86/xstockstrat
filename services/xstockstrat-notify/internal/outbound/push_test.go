package outbound

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/xstockstrat/notify/internal/testutil"
)

func newTestPush(t *testing.T, ca *testutil.CA, addr string, limit time.Duration) *Push {
	t.Helper()
	p := newPush(func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}, ca.Pool(), limit)
	t.Cleanup(p.transport.CloseIdleConnections)
	return p
}

// Feature 408 AC-2: the guard sees the address the name resolved to, whatever the URL says.
func TestPushRefusesANonPublicAddress(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("localhost")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return "HTTP/1.1 201 Created\r\nContent-Length: 0\r\n\r\n" })
	_, port, _ := net.SplitHostPort(srv.ln.Addr().String())
	_, err := NewPush(ca.Pool()).Post(t.Context(), mustParse(t, "https://localhost:"+port+"/x"), nil, []byte("cipher"))
	if got := srv.seen(); err == nil || len(got) != 0 {
		t.Fatalf("the request was sent: %v, error %v", got, err)
	}
	if got := Failure(t.Context(), err); got != "network: address not allowed" {
		t.Errorf("failure = %q", got)
	}
}

// AC-8: only the headers the service sets go out.
func TestPushSendsNoHeaderOfItsOwn(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("push.example")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return "HTTP/1.1 201 Created\r\nContent-Length: 4\r\n\r\nbody" })
	p := newTestPush(t, ca, srv.ln.Addr().String(), time.Second)
	status, err := p.Post(t.Context(), mustParse(t, "https://push.example/send/abc?x"), map[string]string{"TTL": "3600", "Urgency": "normal"}, []byte("cipher"))
	if err != nil || status != 201 {
		t.Fatalf("%d, %v", status, err)
	}
	r := srv.seen()[0]
	slices.Sort(r.names)
	if want := []string{"Content-Length", "Host", "TTL", "Urgency"}; !slices.Equal(r.names, want) {
		t.Errorf("headers = %v, want %v", r.names, want)
	}
	if r.line != "POST /send/abc?x HTTP/1.1" || r.body != "cipher" {
		t.Errorf("%q %q", r.line, r.body)
	}
}

func TestPushDoesNotFollowRedirects(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("push.example")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return answer(307, "Location: /other\r\n") })
	status, err := newTestPush(t, ca, srv.ln.Addr().String(), time.Second).Post(t.Context(), mustParse(t, "https://push.example/"), nil, []byte("x"))
	if err != nil || status != 307 || len(srv.seen()) != 1 {
		t.Errorf("%d, %v, %d requests", status, err, len(srv.seen()))
	}
}

// FR-10(v): a body cut short is a failure, not a hang.
func TestPushTruncatedAnswerFails(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("push.example")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return "HTTP/1.1 201 Created\r\nContent-Length: 100\r\n\r\npartial" })
	srv.hangUp.Store(true)
	start := time.Now()
	_, err := newTestPush(t, ca, srv.ln.Addr().String(), 5*time.Second).Post(t.Context(), mustParse(t, "https://push.example/"), nil, []byte("x"))
	if err == nil || Failure(t.Context(), err) != "network: UND_ERR_SOCKET" {
		t.Errorf("a truncated answer: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("reported only after %v", time.Since(start))
	}
}

func TestPushInactivity(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("push.example")
	const limit = 200 * time.Millisecond

	t.Run("stalled answer", func(t *testing.T) {
		block := make(chan struct{})
		defer close(block)
		srv := newRawServer(t, &cert, func(int, rawRequest) string { <-block; return "" })
		start := time.Now()
		_, err := newTestPush(t, ca, srv.ln.Addr().String(), limit).Post(t.Context(), mustParse(t, "https://push.example/"), nil, []byte("x"))
		if !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(start) < limit || Failure(t.Context(), err) != ClassTimeout {
			t.Errorf("%v after %v", err, time.Since(start))
		}
	})
	t.Run("stalled handshake", func(t *testing.T) {
		mute, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = mute.Close() }()
		_, err = newTestPush(t, ca, mute.Addr().String(), limit).Post(t.Context(), mustParse(t, "https://push.example/"), nil, []byte("x"))
		if Failure(t.Context(), err) != ClassTimeout {
			t.Errorf("%v", err)
		}
	})
	t.Run("slow answer that keeps moving", func(t *testing.T) {
		// Each write arrives within the limit; the whole answer takes several times longer.
		srv := newDripServer(t, ca, 6, limit/2)
		start := time.Now()
		status, err := newTestPush(t, ca, srv, limit).Post(t.Context(), mustParse(t, "https://push.example/"), nil, bytes.Repeat([]byte("x"), 10))
		if err != nil || status != 201 || time.Since(start) < 2*limit {
			t.Errorf("%d, %v after %v", status, err, time.Since(start))
		}
	})
}

func newDripServer(t *testing.T, ca *testutil.CA, chunks int, pause time.Duration) string {
	t.Helper()
	cert := ca.Leaf("push.example")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		drip(c, &cert, chunks, pause)
	}()
	return ln.Addr().String()
}

func drip(c net.Conn, cert *tls.Certificate, chunks int, pause time.Duration) {
	tc := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{*cert}})
	if _, err := readRequest(bufio.NewReader(tc)); err != nil {
		return
	}
	_, _ = fmt.Fprintf(tc, "HTTP/1.1 201 Created\r\nContent-Length: %d\r\n\r\n", chunks)
	for range chunks {
		time.Sleep(pause)
		_, _ = tc.Write([]byte("x"))
	}
}
