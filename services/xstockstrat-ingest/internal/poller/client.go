package poller

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// protocolVersion pins the initialize handshake: a newer version makes the SDK probe with
// server/discover first, which existing servers may leave unanswered.
const protocolVersion = "2025-11-25"

// MCPClient calls a tool over MCP Streamable HTTP, one session per call.
type MCPClient struct{}

// Fetch calls tool once and returns its result. timeout applies to the handshake and to the call,
// separately. No error names the endpoint: its URL can carry a token.
func (MCPClient) Fetch(ctx context.Context, endpoint, tool string, arguments *pycompat.Object, bearer string, timeout time.Duration) (Result, error) {
	res, err := fetch(ctx, endpoint, tool, arguments, bearer, timeout)
	if err != nil {
		return Result{}, errors.New(anyURL.ReplaceAllLiteralString(err.Error(), "<mcp_endpoint>"))
	}
	return newResult(res)
}

var anyURL = regexp.MustCompile(`https?://[^\s"]+`)

func fetch(ctx context.Context, endpoint, tool string, arguments *pycompat.Object, bearer string, timeout time.Duration) (*mcp.CallToolResult, error) {
	origin, err := url.Parse(endpoint)
	if err != nil || origin.Scheme != "http" && origin.Scheme != "https" || origin.Host == "" {
		return nil, errors.New("mcp_endpoint is not an http(s) URL")
	}
	client := mcp.NewClient(&mcp.Implementation{Name: config.ServiceName, Version: "1.0.0"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}})
	transport := &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           &http.Client{Transport: bearerTransport{origin, authorization(origin, bearer)}},
		DisableStandaloneSSE: true,
		MaxEventSize:         -1,
	}
	connectCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	session, err := client.Connect(connectCtx, transport, &mcp.ClientSessionOptions{ProtocolVersion: protocolVersion})
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	callCtx, cancelCall := context.WithTimeout(ctx, timeout)
	defer cancelCall()
	return session.CallTool(callCtx, &mcp.CallToolParams{Name: tool, Arguments: json.RawMessage(pycompat.EncodeJSON(arguments))})
}

func newResult(res *mcp.CallToolResult) (Result, error) {
	var out Result
	if len(res.Content) > 0 {
		if block, ok := res.Content[0].(*mcp.TextContent); ok {
			out.Text = block.Text
		}
	}
	switch sc := res.StructuredContent.(type) {
	case nil, json.RawMessage: // absent, or a JSON null
		return out, nil
	case map[string]any:
		v, err := pycompat.FromDecoded(sc)
		if err != nil {
			return Result{}, err
		}
		out.Structured = v.(*pycompat.Object)
		return out, nil
	}
	return Result{}, errors.New("structuredContent is not an object")
}

// authorization is the bearer, unless the endpoint carries credentials of its own: those replace it.
func authorization(endpoint *url.URL, bearer string) string {
	password, _ := endpoint.User.Password()
	if name := endpoint.User.Username(); name != "" || password != "" {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(name+":"+password))
	}
	return "Bearer " + bearer
}

// withinOrigin has the rule the SDK follows redirects by; a stricter one here drops the token on a
// redirect the SDK does follow.
func withinOrigin(origin, target *url.URL) bool {
	if !strings.EqualFold(origin.Hostname(), target.Hostname()) {
		return false
	}
	from, to := portOf(origin), portOf(target)
	return origin.Scheme == target.Scheme && from == to ||
		origin.Scheme == "http" && from == "80" && target.Scheme == "https" && to == "443"
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// bearerTransport authorizes the requests that go to the configured origin, or to its https upgrade.
type bearerTransport struct {
	origin *url.URL
	value  string
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if withinOrigin(t.origin, req.URL) {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", t.value)
	}
	return http.DefaultTransport.RoundTrip(req)
}
