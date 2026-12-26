package poller

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// rawServer speaks just enough Streamable HTTP to answer one tool call with result, verbatim.
type rawServer struct {
	*httptest.Server
	result string
	before func(w http.ResponseWriter, r *http.Request, method string) (handled bool)

	mu    sync.Mutex
	calls []string
	auth  [][]string
	args  string
}

func newRawServer(t *testing.T, result string) *rawServer {
	t.Helper()
	s := &rawServer{result: result}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *rawServer) serve(w http.ResponseWriter, r *http.Request) {
	var msg struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			ProtocolVersion string          `json:"protocolVersion"`
			Arguments       json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	body, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(body, &msg)
	method := r.Method
	if msg.Method != "" {
		method = msg.Method
	}
	s.mu.Lock()
	s.calls = append(s.calls, method)
	s.auth = append(s.auth, r.Header.Values("Authorization"))
	if method == "tools/call" {
		s.args = string(msg.Params.Arguments)
	}
	s.mu.Unlock()
	if s.before != nil && s.before(w, r, method) {
		return
	}
	reply := func(result string) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, msg.ID, result)
	}
	switch method {
	case "initialize":
		w.Header().Set("Mcp-Session-Id", "s1")
		reply(`{"protocolVersion":"` + msg.Params.ProtocolVersion + `","capabilities":{"tools":{}},"serverInfo":{"name":"raw","version":"0"}}`)
	case "tools/call":
		reply(s.result)
	case http.MethodDelete:
	default:
		w.WriteHeader(http.StatusAccepted) // also for a request it does not know
	}
}

func call(endpoint string) (Result, error) {
	args := pycompat.NewObject()
	args.Set("limit", "10")
	return MCPClient{}.Fetch(context.Background(), endpoint, "scan", args, "s3cret", 5*time.Second)
}

func TestFetchAgainstAnSDKServer(t *testing.T) {
	var auth [][]string
	var mu sync.Mutex
	server := mcp.NewServer(&mcp.Implementation{Name: "peer", Version: "1"}, nil)
	type in struct {
		Limit string `json:"limit"`
	}
	type out struct {
		Signals []map[string]any `json:"signals"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "scan"}, func(_ context.Context, _ *mcp.CallToolRequest, args in) (*mcp.CallToolResult, out, error) {
		return nil, out{Signals: []map[string]any{{"symbol": "AAPL", "direction": "buy", "conviction": 0.25, "limit": args.Limit}}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auth = append(auth, r.Header.Values("Authorization"))
		mu.Unlock()
		handler.ServeHTTP(w, r)
	}))
	defer ts.Close()
	res, err := call(ts.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	items, err := res.items()
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %v, %v", items, err)
	}
	if o := items[0].(*pycompat.Object); o.Get("symbol") != "AAPL" || o.Get("limit") != "10" || pycompat.ReprValue(o.Get("conviction")) != "0.25" {
		t.Errorf("item = %s", pycompat.ReprValue(o))
	}
	for _, values := range auth {
		if !slices.Equal(values, []string{"Bearer s3cret"}) {
			t.Errorf("Authorization = %q", values)
		}
	}
}

func TestFetchUsesOneSessionPerCall(t *testing.T) {
	s := newRawServer(t, `{"content":[{"type":"text","text":"[1]"}]}`)
	res, err := call(s.URL + "/mcp")
	if err != nil || res.Text != "[1]" || res.Structured != nil {
		t.Fatalf("Fetch = %+v, %v", res, err)
	}
	testdata.Same(t, s.calls, []string{"initialize", "notifications/initialized", "tools/call", "DELETE"})
	if s.args != `{"limit":"10"}` && s.args != `{"limit": "10"}` {
		t.Errorf("arguments = %s", s.args)
	}
	for i, values := range s.auth {
		if !slices.Equal(values, []string{"Bearer s3cret"}) {
			t.Errorf("%s: Authorization = %q", s.calls[i], values)
		}
	}
}

func TestStructuredContent(t *testing.T) {
	const text = `"content":[{"type":"text","text":"t"}]`
	for sc, want := range map[string]string{
		`null`:                        "t",
		`{"a":1,"b":1.0}`:             "{'a': 1, 'b': 1.0}",
		`{"n":123456789012345678901}`: "{'n': 123456789012345678901}",
		`[1]`:                         "error",
		`"x"`:                         "error",
		`5`:                           "error",
		`{"a":NaN}`:                   "error",
	} {
		s := newRawServer(t, `{`+text+`,"structuredContent":`+sc+`}`)
		res, err := call(s.URL)
		got := res.Text
		switch {
		case err != nil:
			got = "error"
		case res.Structured != nil:
			got = pycompat.ReprValue(res.Structured)
		}
		if got != want {
			t.Errorf("%s: %s, want %s (%v)", sc, got, want, err)
		}
	}
	s := newRawServer(t, `{"content":[{"type":"image","data":"","mimeType":"image/png"},{"type":"text","text":"t"}]}`)
	if res, err := call(s.URL); err != nil || res.Text != "" {
		t.Errorf("only the first block counts: %+v, %v", res, err)
	}
	big := strings.Repeat("x", 17<<20)
	s = newRawServer(t, "")
	s.before = func(w http.ResponseWriter, _ *http.Request, method string) bool {
		if method == "tools/call" {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"%s\"}]}}\n\n", 2, big)
		}
		return method == "tools/call"
	}
	if res, err := call(s.URL); err != nil || len(res.Text) != len(big) {
		t.Errorf("a 17 MiB event: %d bytes, %v", len(res.Text), err)
	}
}

// The endpoint can carry a token in its path or query, and errors are stored and shown.
func TestErrorsDoNotNameTheEndpoint(t *testing.T) {
	refuse := func(at string, status int) func(http.ResponseWriter, *http.Request, string) bool {
		return func(w http.ResponseWriter, _ *http.Request, method string) bool {
			if method == at {
				w.WriteHeader(status)
			}
			return method == at
		}
	}
	for name, before := range map[string]func(http.ResponseWriter, *http.Request, string) bool{
		"401":             refuse("initialize", http.StatusUnauthorized),
		"403 on the call": refuse("tools/call", http.StatusForbidden),
		"redirect with URL": func(w http.ResponseWriter, r *http.Request, _ string) bool {
			http.Redirect(w, r, "http://elsewhere.invalid/token-abc", http.StatusTemporaryRedirect)
			return true
		},
	} {
		s := newRawServer(t, `{}`)
		s.before = before
		_, err := call(s.URL + "/token-abc?key=token-abc")
		if err == nil || strings.Contains(err.Error(), "token-abc") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: %v", name, err)
		}
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for _, endpoint := range []string{closed.URL + "/token-abc", "ht tp://token-abc", "token-abc", ""} {
		if _, err := call(endpoint); err == nil || strings.Contains(err.Error(), "token-abc") {
			t.Errorf("%q: %v", endpoint, err)
		}
	}
}

func TestTheBearerStaysOnItsOrigin(t *testing.T) {
	var leaked []string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		leaked = append(leaked, r.Header.Get("Authorization"))
	}))
	defer other.Close()
	s := newRawServer(t, `{}`)
	s.before = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		return true
	}
	if _, err := call(s.URL); err == nil || len(leaked) != 0 {
		t.Errorf("Fetch = %v; the other origin saw %q", err, leaked)
	}

	// The SDK refuses that redirect; the transport must withhold the token even if it did not.
	origin, _ := url.Parse(s.URL)
	resp, err := (&http.Client{Transport: bearerTransport{origin, "Bearer s3cret"}}).Get(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	testdata.Same(t, leaked, []string{""})

	s = newRawServer(t, `{"content":[{"type":"text","text":"moved"}]}`)
	s.before = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		if r.URL.Path != "/new" {
			http.Redirect(w, r, "/new", http.StatusTemporaryRedirect)
			return true
		}
		return false
	}
	if res, err := call(s.URL + "/old"); err != nil || res.Text != "moved" {
		t.Errorf("a redirect inside the origin: %+v, %v", res, err)
	}
}

func TestAuthorizationFollowsPythonsOriginRule(t *testing.T) {
	const token = "Bearer s3cret"
	for _, c := range []struct{ endpoint, target, want string }{
		{"http://h.test/m", "http://h.test/new", token},
		{"http://h.test/m", "http://h.test:80/new", token},
		{"http://h.test/m", "http://H.test/new", token},
		{"http://h.test/m", "https://h.test/new", token},
		{"http://h.test:80/m", "https://h.test:443/new", token},
		{"http://h.test/m", "https://h.test:8443/new", ""},
		{"http://h.test:8080/m", "https://h.test:8080/new", ""},
		{"https://h.test/m", "http://h.test/new", ""},
		{"http://h.test/m", "http://h.test:81/new", ""},
		{"http://h.test/m", "http://x.h.test/new", ""},
		{"http://u:p%40@h.test/m", "http://h.test/new", "Basic dTpwQA=="},
		{"http://u@h.test/m", "http://h.test/m", "Basic dTo="},
		{"http://@h.test/m", "http://h.test/m", token},
	} {
		origin, err := url.Parse(c.endpoint)
		if err != nil {
			t.Fatal(err)
		}
		target, err := url.Parse(c.target)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if withinOrigin(origin, target) {
			got = authorization(origin, "s3cret")
		}
		if got != c.want {
			t.Errorf("%s -> %s: %q, want %q", c.endpoint, c.target, got, c.want)
		}
	}

	// End to end: URL credentials reach the server as Basic, not as the bearer.
	var seen []string
	s := newRawServer(t, `{"content":[]}`)
	s.before = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		seen = append(seen, r.Header.Get("Authorization"))
		return false
	}
	if _, err := call(strings.Replace(s.URL, "://", "://u:p@", 1)); err != nil {
		t.Fatal(err)
	}
	if got := slices.Compact(seen); !slices.Equal(got, []string{"Basic dTpw"}) {
		t.Errorf("the server saw %q", got)
	}
}

func TestEachPhaseHasItsOwnTimeout(t *testing.T) {
	s := newRawServer(t, `{"content":[]}`)
	s.before = func(_ http.ResponseWriter, _ *http.Request, method string) bool {
		if method == "initialize" || method == "tools/call" {
			time.Sleep(300 * time.Millisecond)
		}
		return false
	}
	fetch := func(timeout time.Duration) (time.Duration, error) {
		began := time.Now()
		_, err := MCPClient{}.Fetch(context.Background(), s.URL, "scan", pycompat.NewObject(), "b", timeout)
		return time.Since(began), err
	}
	if _, err := fetch(500 * time.Millisecond); err != nil {
		t.Errorf("two phases of 300 ms under a 500 ms timeout: %v", err)
	}
	if took, err := fetch(50 * time.Millisecond); err == nil || took > 2*time.Second {
		t.Errorf("a hung server: %v after %v", err, took)
	}
}
