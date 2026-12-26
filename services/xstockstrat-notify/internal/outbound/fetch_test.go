package outbound

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

// rawRequest is one request as it arrived on the wire.
type rawRequest struct {
	line, sni string
	header    http.Header
	names     []string
	body      string
}

// rawServer reads requests off a TLS (or plain) listener by hand and answers with respond's bytes; an
// empty answer closes the connection.
type rawServer struct {
	t       *testing.T
	ln      net.Listener
	respond func(n int, r rawRequest) string
	// hangUp closes the connection right after the first answer.
	hangUp atomic.Bool

	mu       sync.Mutex
	requests []rawRequest
	conns    int
}

func newRawServer(t *testing.T, cert *tls.Certificate, respond func(n int, r rawRequest) string) *rawServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &rawServer{t: t, ln: ln, respond: respond}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns++
			s.mu.Unlock()
			go s.serve(c, cert)
		}
	}()
	return s
}

func (s *rawServer) serve(c net.Conn, cert *tls.Certificate) {
	defer func() { _ = c.Close() }()
	sni := ""
	if cert != nil {
		tc := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{*cert}})
		if tc.Handshake() != nil {
			return
		}
		sni = tc.ConnectionState().ServerName
		c = tc
	}
	br := bufio.NewReader(c)
	for {
		r, err := readRequest(br)
		if err != nil {
			return
		}
		r.sni = sni
		s.mu.Lock()
		s.requests = append(s.requests, r)
		n := len(s.requests)
		s.mu.Unlock()
		answer := s.respond(n, r)
		if answer == "" {
			return
		}
		if _, err := io.WriteString(c, answer); err != nil || s.hangUp.Load() {
			return
		}
	}
}

func readRequest(br *bufio.Reader) (rawRequest, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return rawRequest{}, err
	}
	r := rawRequest{line: strings.TrimRight(line, "\r\n"), header: http.Header{}}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return r, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, _ := strings.Cut(line, ": ")
		r.header.Add(name, value)
		r.names = append(r.names, name)
	}
	var length int
	_, _ = fmt.Sscan(r.header.Get("Content-Length"), &length)
	body := make([]byte, length)
	_, err = io.ReadFull(br, body)
	r.body = string(body)
	return r, err
}

func (s *rawServer) seen() []rawRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

const ok200 = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok"

func answer(status int, extra string) string {
	return fmt.Sprintf("HTTP/1.1 %d X\r\n%sContent-Length: 0\r\n\r\n", status, extra)
}

// harness routes every dial to local servers and records the address that was asked for.
type harness struct {
	fetch  *Fetch
	mu     sync.Mutex
	dialed []string
}

func newHarness(t *testing.T, ca *testutil.CA, route func(addr string) string, limit time.Duration) *harness {
	t.Helper()
	h := &harness{}
	h.fetch = newFetch(dialer{limit: limit, roots: ca.Pool(), onTimeout: errConnectTimeout,
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			h.mu.Lock()
			h.dialed = append(h.dialed, addr)
			h.mu.Unlock()
			return (&net.Dialer{}).DialContext(ctx, network, route(addr))
		}})
	t.Cleanup(h.fetch.transport.CloseIdleConnections)
	return h
}

// takeDialed returns the addresses dialed since the last call.
func (h *harness) takeDialed() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	dialed := h.dialed
	h.dialed = nil
	return dialed
}

func mustParse(t *testing.T, raw string) urlrule.URL {
	t.Helper()
	u, ok := urlrule.Parse(raw)
	if !ok {
		t.Fatalf("cannot parse %q", raw)
	}
	return u
}

// AC-12, AC-20, FR-10(n): the request bytes are the ones Node sent, apart from the default headers.
func TestPostSendsTheTargetHeadersAndBodyByteForByte(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("hooks.example.com")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return ok200 })
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")

	for _, c := range []struct{ raw, line, host, addr string }{
		{`https://HOOKS.example.com:443/a\b?x=1`, "POST /a/b?x=1 HTTP/1.1", "hooks.example.com", "hooks.example.com:443"},
		{"https://hooks.example.com/a%zz|x?", "POST /a%zz|x? HTTP/1.1", "hooks.example.com", "hooks.example.com:443"},
		{"https://hooks.example.com:8443/?b=c%20d#frag", "POST /?b=c%20d HTTP/1.1", "hooks.example.com:8443", "hooks.example.com:8443"},
		{"https://hooks.example.com//x|y", "POST https://hooks.example.com//x|y HTTP/1.1", "hooks.example.com", "hooks.example.com:443"},
	} {
		before := len(srv.seen())
		// A transport of its own: a connection still on its way back to the idle pool would be reused.
		h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
		resp, err := h.fetch.Post(t.Context(), mustParse(t, c.raw), map[string]string{"Content-Type": "application/json", "Idempotency-Key": " kéy "}, []byte(`{"a":"<>"}`))
		if err != nil || resp.Status != 200 {
			t.Fatalf("%s: %+v, %v", c.raw, resp, err)
		}
		r := srv.seen()[before]
		if r.line != c.line || r.header.Get("Host") != c.host || r.sni != "hooks.example.com" {
			t.Errorf("%s: line %q host %q sni %q", c.raw, r.line, r.header.Get("Host"), r.sni)
		}
		if dialed := h.takeDialed(); !slices.Equal(dialed, []string{c.addr}) {
			t.Errorf("%s: dialed %v, want %s", c.raw, dialed, c.addr)
		}
		if r.body != `{"a":"<>"}` || r.header.Get("Idempotency-Key") != "k\xe9y" || r.header.Get("Content-Type") != "application/json" {
			t.Errorf("%s: body %q, header %q", c.raw, r.body, r.header)
		}
		if ua := r.header.Get("User-Agent"); ua != "Go-http-client/1.1" {
			t.Errorf("User-Agent = %q", ua)
		}
		slices.Sort(r.names)
		if want := []string{"Accept-Encoding", "Content-Length", "Content-Type", "Host", "Idempotency-Key", "User-Agent"}; !slices.Equal(r.names, want) {
			t.Errorf("header names = %v, want %v", r.names, want)
		}
	}
}

func TestPostReturnsEveryFinalStatusUnfollowed(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("a.example")
	for _, status := range []int{200, 204, 301, 302, 307, 404, 429, 503, 600} {
		srv := newRawServer(t, &cert, func(int, rawRequest) string {
			return fmt.Sprintf("HTTP/1.1 %d X\r\nLocation: https://a.example/next\r\nRetry-After: 1\r\nRetry-After: 2\r\nConnection: close\r\n\r\n", status)
		})
		h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
		resp, err := h.fetch.Post(t.Context(), mustParse(t, "https://a.example/x"), nil, []byte("{}"))
		if err != nil || resp.Status != status || resp.RetryAfter() != "1, 2" {
			t.Errorf("status %d: got %+v, %v", status, resp, err)
		}
		if n := len(srv.seen()); n != 1 {
			t.Errorf("status %d: %d requests, want 1", status, n)
		}
	}
}

func TestErrorClassesFromRealFailures(t *testing.T) {
	ca := testutil.NewCA(t)
	good := ca.Leaf("a.example")
	expired := ca.LeafUntil(time.Now().Add(-time.Hour), "a.example")
	wrongName := ca.Leaf("b.example")
	foreign := testutil.NewCA(t).Leaf("a.example")
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	mute, err := net.Listen("tcp", "127.0.0.1:0") // accepts in the kernel, never answers the handshake
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mute.Close() }()
	reset, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reset.Close() }()
	go func() {
		for {
			c, err := reset.Accept()
			if err != nil {
				return
			}
			_, _ = c.Read(make([]byte, 1))
			_ = c.(*net.TCPConn).SetLinger(0)
			_ = c.Close()
		}
	}()
	serve := func(cert tls.Certificate, reply string) string {
		return newRawServer(t, &cert, func(int, rawRequest) string { return reply }).ln.Addr().String()
	}
	for name, c := range map[string]struct{ addr, want string }{
		"refused":                 {closed.Addr().String(), "network: ECONNREFUSED"},
		"reset":                   {reset.Addr().String(), "network: ECONNRESET"},
		"closed before an answer": {serve(good, ""), "network: UND_ERR_SOCKET"},
		"unknown host":            {"nonexistent.invalid:443", "network: ENOTFOUND"},
		"expired certificate":     {serve(expired, ok200), "network: CERT_HAS_EXPIRED"},
		"wrong name":              {serve(wrongName, ok200), "network: ERR_TLS_CERT_ALTNAME_INVALID"},
		"unknown authority":       {serve(foreign, ok200), "network: error"},
		"handshake stalls":        {mute.Addr().String(), "network: UND_ERR_CONNECT_TIMEOUT"},
		"101":                     {serve(good, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: x\r\n\r\n"), "network: UND_ERR_SOCKET"},
		"20 KiB of headers":       {serve(good, "HTTP/1.1 200 OK\r\nX: "+strings.Repeat("a", 20000)+"\r\nContent-Length: 0\r\n\r\n"), "network: error"},
		"not HTTP":                {serve(good, "NOPE\r\n\r\n"), "network: error"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, ca, func(string) string { return c.addr }, 300*time.Millisecond)
			_, err := h.fetch.Post(t.Context(), mustParse(t, "https://a.example/x"), nil, []byte("{}"))
			if err == nil {
				t.Fatal("no error")
			}
			if got := Failure(t.Context(), err); got != c.want {
				t.Errorf("class = %q, want %q (%v)", got, c.want, err)
			}
		})
	}
}

func TestErrorClassOfErrorsThatNeedNoSocket(t *testing.T) {
	for want, err := range map[string]error{
		"network: ETIMEDOUT":    &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ETIMEDOUT)},
		"network: EHOSTUNREACH": os.NewSyscallError("connect", syscall.EHOSTUNREACH),
		"network: ENETUNREACH":  os.NewSyscallError("connect", syscall.ENETUNREACH),
		"network: EPIPE":        os.NewSyscallError("write", syscall.EPIPE),
		"network: EAI_AGAIN":    &net.DNSError{Err: "server misbehaving", IsTemporary: true},
		"network: error":        syscall.EACCES,
	} {
		if got := ErrorClass(err); got != want {
			t.Errorf("ErrorClass(%v) = %q, want %q", err, got, want)
		}
	}
	// A DNS lookup that runs into the connect limit stays a DNS failure.
	if got := ErrorClass(asTimeout(&net.DNSError{IsTimeout: true}, errConnectTimeout)); got != "network: EAI_AGAIN" {
		t.Errorf("DNS timeout = %q", got)
	}
}

func TestRequestDeadlineIsATimeoutAndWinsTheTie(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("a.example")
	block := make(chan struct{})
	defer close(block)
	srv := newRawServer(t, &cert, func(int, rawRequest) string { <-block; return "" })
	h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := h.fetch.Post(ctx, mustParse(t, "https://a.example/"), nil, []byte("{}"))
	if err == nil || Failure(ctx, err) != ClassTimeout {
		t.Errorf("a silent receiver: %v, class %q", err, Failure(ctx, err))
	}

	expired, cancel2 := context.WithDeadline(t.Context(), time.Now())
	defer cancel2()
	if got := Failure(expired, errConnectTimeout); got != ClassTimeout {
		t.Errorf("connect limit and request deadline together = %q, want timeout", got)
	}
	if got := Failure(pastDeadline{t.Context()}, errConnectTimeout); got != ClassTimeout {
		t.Errorf("a deadline whose timer has not fired yet = %q, want timeout", got)
	}
	stopped, stop := context.WithTimeout(t.Context(), time.Hour)
	stop()
	if got := Failure(stopped, context.Canceled); got != "network: error" {
		t.Errorf("a cancelled request = %q", got)
	}
}

// pastDeadline is a context whose deadline has passed but whose timer goroutine has not run.
type pastDeadline struct{ context.Context }

func (pastDeadline) Deadline() (time.Time, bool) { return time.Now(), true }

func TestRefusedBeforeAnyConnection(t *testing.T) {
	h := newHarness(t, testutil.NewCA(t), func(string) string { t.Error("dialed"); return "127.0.0.1:1" }, time.Second)
	for raw, header := range map[string]string{
		"https://a.example:22/":    "k",
		"https://a.example:10080/": "k",
		"https://u:p@a.example/":   "k",
		"https://a.example/1":      "k\u0100",
		"https://a.example/2":      "a\nb",
	} {
		_, err := h.fetch.Post(t.Context(), mustParse(t, raw), map[string]string{"Idempotency-Key": header}, []byte("{}"))
		if err == nil || ErrorClass(err) != "network: error" {
			t.Errorf("%s with key %q: %v", raw, header, err)
		}
	}
	_, err := h.fetch.Post(t.Context(), mustParse(t, "https://a.example/"), map[string]string{"Idempotency-Key": "a\x01b"}, nil)
	if err == nil || ErrorClass(err) != "network: UND_ERR_INVALID_ARG" {
		t.Errorf("control character: %v", err)
	}
	if len(badPorts) != 82 {
		t.Errorf("%d blocked ports, Node blocks 82", len(badPorts))
	}
}

func TestPostFollowRedirects(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("a.example", "b.example")
	for _, c := range []struct {
		status             int
		location           string
		method, body, auth string
		fails              bool
	}{
		{301, "/next", "GET", "", "Bearer k", false},
		{302, "/next", "GET", "", "Bearer k", false},
		{303, "https://b.example/next", "GET", "", "", false},
		{307, "/next", "POST", "{}", "Bearer k", false},
		{308, "https://b.example/next", "POST", "{}", "", false},
		{307, "https://a.example:8443/next", "POST", "{}", "", false},
		{302, "https://a.example:22/next", "", "", "", true},
		{302, "https://u:p@a.example/next", "", "", "", true},
		{302, "ftp://a.example/next", "", "", "", true},
	} {
		srv := newRawServer(t, &cert, func(n int, _ rawRequest) string {
			if n == 1 {
				return answer(c.status, "Location: "+c.location+"\r\n")
			}
			return ok200
		})
		h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
		header := map[string]string{"Content-Type": "application/json", "Authorization": "Bearer k"}
		resp, err := h.fetch.PostFollow(t.Context(), mustParse(t, "https://a.example/start"), header, []byte("{}"))
		if c.fails {
			if err == nil || ErrorClass(err) != "network: error" || len(srv.seen()) != 1 {
				t.Errorf("%d to %s: %v after %d requests, want a refusal", c.status, c.location, err, len(srv.seen()))
			}
			continue
		}
		if err != nil || resp.Status != 200 || len(srv.seen()) != 2 {
			t.Fatalf("%d to %s: %+v, %v", c.status, c.location, resp, err)
		}
		r := srv.seen()[1]
		if r.line != c.method+" /next HTTP/1.1" || r.body != c.body || r.header.Get("Authorization") != c.auth {
			t.Errorf("%d to %s: %q body %q auth %q", c.status, c.location, r.line, r.body, r.header.Get("Authorization"))
		}
		if (r.header.Get("Content-Type") == "") != (c.method == "GET") || r.header.Get("Referer") != "" {
			t.Errorf("%d: header %v", c.status, r.header)
		}
		if header["Content-Type"] == "" || header["Authorization"] == "" {
			t.Error("the caller's header map was changed")
		}
	}
}

func TestPostFollowStopsAfter20Redirects(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("a.example")
	for _, c := range []struct {
		redirects int
		fails     bool
	}{{20, false}, {21, true}} {
		srv := newRawServer(t, &cert, func(n int, _ rawRequest) string {
			if n <= c.redirects {
				return answer(302, fmt.Sprintf("Location: /%d\r\n", n))
			}
			return ok200
		})
		h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
		if _, err := h.fetch.PostFollow(t.Context(), mustParse(t, "https://a.example/"), nil, []byte("{}")); (err != nil) != c.fails {
			t.Errorf("%d redirects: %v", c.redirects, err)
		}
	}
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return answer(302, "") })
	h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
	if resp, err := h.fetch.PostFollow(t.Context(), mustParse(t, "https://a.example/"), nil, []byte("{}")); err != nil || resp.Status != 302 {
		t.Errorf("a redirect without Location: %+v, %v", resp, err)
	}
}

// A plain http Slack URL is accepted, as Node's fetch accepts it.
func TestPostFollowPlainHTTP(t *testing.T) {
	srv := newRawServer(t, nil, func(int, rawRequest) string { return ok200 })
	f := NewFetch(nil)
	u := mustParse(t, "http://"+srv.ln.Addr().String()+"/hook")
	if resp, err := f.PostFollow(t.Context(), u, nil, []byte("{}")); err != nil || resp.Status != 200 {
		t.Fatalf("%+v, %v", resp, err)
	}
	if r := srv.seen()[0]; r.header.Get("Host") != srv.ln.Addr().String() {
		t.Errorf("Host = %q", r.header.Get("Host"))
	}
}

// A receiver that never sends the body it announced does not hold an answered request.
func TestTheAnswerBodyIsNotAwaited(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("a.example")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return "HTTP/1.1 200 OK\r\nContent-Length: 1000\r\n\r\n" })
	const limit = 5 * time.Second
	h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, limit)
	start := time.Now()
	resp, err := h.fetch.Post(t.Context(), mustParse(t, "https://a.example/"), nil, []byte("{}"))
	if err != nil || resp.Status != 200 || time.Since(start) > limit/2 {
		t.Errorf("%+v, %v after %v", resp, err, time.Since(start))
	}
}

func TestConnectionsAreReused(t *testing.T) {
	ca := testutil.NewCA(t)
	cert := ca.Leaf("a.example")
	srv := newRawServer(t, &cert, func(int, rawRequest) string { return answer(204, "") })
	h := newHarness(t, ca, func(string) string { return srv.ln.Addr().String() }, time.Second)
	for range 3 {
		if _, err := h.fetch.Post(t.Context(), mustParse(t, "https://a.example/"), nil, []byte("{}")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.conns != 1 {
		t.Errorf("%d connections for 3 requests, want 1", srv.conns)
	}
}

func TestBackoffMatchesNode(t *testing.T) {
	raw, err := os.ReadFile("testdata/backoff.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			N         int
			Base, Max int64
			Seconds   float64
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		if got := Backoff(c.N, c.Base, c.Max); got != c.Seconds {
			t.Errorf("Backoff(%d, %d, %d) = %v, want %v", c.N, c.Base, c.Max, got, c.Seconds)
		}
	}
}
