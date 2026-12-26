package authz

import (
	"context"
	"net"
	"reflect"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	"github.com/xstockstrat/config/internal/testdata"
)

func callerFrom(pairs ...string) Caller {
	return FromContext(metadata.NewIncomingContext(context.Background(), metadata.Pairs(pairs...)))
}

func TestHeaderRule(t *testing.T) { // measured on Node, recon fact 11
	for _, tc := range []struct {
		values []string
		want   string
	}{
		{nil, ""}, {[]string{""}, ""}, {[]string{"4"}, "4"},
		{[]string{" 4"}, ""}, {[]string{"4 "}, ""}, {[]string{"\t4"}, ""},
		{[]string{"a  b"}, "a  b"},
		{[]string{"0", "4"}, "0, 4"}, {[]string{"4", "0"}, "4, 0"},
		{[]string{" 4", "4"}, "4"}, {[]string{"4", "4 "}, "4"},
		{[]string{"", "4"}, ", 4"}, {[]string{"", "u-2"}, ", u-2"},
	} {
		md := metadata.MD{headerUserID: tc.values}
		if got := FromContext(metadata.NewIncomingContext(context.Background(), md)).UserID; got != tc.want {
			t.Errorf("%q reads as %q, want %q", tc.values, got, tc.want)
		}
	}
	got := callerFrom("X-Access-Scope", "4", "X-User-Id", "u", "X-Internal-Caller", "ui", "X-Trace-Id", "t")
	if want := (Caller{Scope: "4", UserID: "u", Internal: "ui", TraceID: "t"}); !reflect.DeepEqual(got, want) {
		t.Errorf("caller = %+v, want %+v", got, want)
	}
	if empty := FromContext(context.Background()); !reflect.DeepEqual(empty, Caller{}) {
		t.Errorf("a context without metadata reads as %+v", empty)
	}
}

func TestAdmin(t *testing.T) { // measured on Node, recon fact 6
	for scope, want := range map[string]bool{
		"4": true, "4abc": true, "4.9": true, "+4": true, "-4": true, "12": true, "4e0": true, "4294967300": true, "4, 0": true, "7": true,
		"": false, "0": false, "8": false, "3": false, "0x4": false, "1e1": false, "abc": false, "9999999999999999999999": false, "0, 4": false, ", 4": false,
	} {
		if got := (Caller{Scope: scope}).Admin(); got != want {
			t.Errorf("scope %q: admin %v, want %v", scope, got, want)
		}
	}
}

func TestBoundReadUserID(t *testing.T) { // AC-15
	for _, tc := range []struct {
		name         string
		caller, body string
		scope, want  string
	}{
		{"foreign id is bound", "u-7", "u-8", "", "u-7"},
		{"own id", "u-7", "u-7", "", "u-7"},
		{"empty body stays global", "u-7", "", "", ""},
		{"admin keeps the body id", "u-7", "u-8", "4", "u-8"},
		{"no identity keeps the body id", "", "u-8", "", "u-8"},
		{"unparseable scope is not admin", "u-7", "u-8", "abc", "u-7"},
		{"nothing", "", "", "", ""},
	} {
		if got := (Caller{Scope: tc.scope, UserID: tc.caller}).BoundReadUserID(tc.body); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The two grant tables are pinned literally: a new grant must be a reviewed test change too.
func TestGrantTablesArePinned(t *testing.T) {
	if len(internalWriteGrants) != 0 {
		t.Errorf("internal write grants = %+v, want none", internalWriteGrants)
	}
	if want := []secretGrant{
		{"marketdata", "marketdata", []string{"alpaca.api_key", "alpaca.api_secret", "fmp.api_key", "finnhub.api_key"}, nil, "xstockstrat-marketdata"},
		{"ingest", "ingest", nil, []string{"mcp_credential."}, "xstockstrat-ingest"},
		{"notify", "notify", []string{"commsgun.app_key"}, nil, "xstockstrat-notify"},
		{"ui", "ui", []string{"oidc.client_secret"}, nil, "xstockstrat-ui"},
	}; !reflect.DeepEqual(secretGrants, want) {
		t.Errorf("secret grants = %+v", secretGrants)
	}
}

// Feature 390: the former poller identity holds no grant, from the trading peer included.
func TestNoInternalCallerMayWrite(t *testing.T) {
	poller := Caller{Internal: "trading-reconciliation-poller", SANs: []string{"localhost", "xstockstrat-trading"}}
	for _, target := range []string{"REDUCE_ONLY", "HALTED", "ACTIVE"} {
		if poller.InternalWriteGranted("platform", "trading_state", target) {
			t.Errorf("%s was granted", target)
		}
	}
}

// The matching rule a later grant would rely on, on a grant that exists only in this test.
func TestInternalWriteGranted(t *testing.T) {
	saved := internalWriteGrants
	t.Cleanup(func() { internalWriteGrants = saved })
	internalWriteGrants = []writeGrant{{"trading-reconciliation-poller", "platform", "trading_state", []string{"REDUCE_ONLY", "HALTED"}, "xstockstrat-trading"}}
	poller := Caller{Internal: "trading-reconciliation-poller", SANs: []string{"localhost", "xstockstrat-trading"}}
	if !poller.InternalWriteGranted("platform", "trading_state", "HALTED") || !poller.InternalWriteGranted("platform", "trading_state", "REDUCE_ONLY") {
		t.Error("the poller may escalate")
	}
	with := func(change func(*Caller)) Caller {
		c := poller
		change(&c)
		return c
	}
	for name, denied := range map[string]bool{
		"release":            poller.InternalWriteGranted("platform", "trading_state", "ACTIVE"),
		"empty target":       poller.InternalWriteGranted("platform", "trading_state", ""),
		"lower-case target":  poller.InternalWriteGranted("platform", "trading_state", "halted"),
		"other key":          poller.InternalWriteGranted("platform", "maintenance_mode", "HALTED"),
		"prefixed key":       poller.InternalWriteGranted("platform", "platform.trading_state", "HALTED"),
		"other namespace":    poller.InternalWriteGranted("trading", "trading_state", "HALTED"),
		"other peer":         with(func(c *Caller) { c.SANs = []string{"xstockstrat-notify"} }).InternalWriteGranted("platform", "trading_state", "HALTED"),
		"look-alike peer":    with(func(c *Caller) { c.SANs = []string{"xstockstrat-trading.evil"} }).InternalWriteGranted("platform", "trading_state", "HALTED"),
		"no peer":            with(func(c *Caller) { c.SANs = nil }).InternalWriteGranted("platform", "trading_state", "HALTED"),
		"no header":          with(func(c *Caller) { c.Internal = "" }).InternalWriteGranted("platform", "trading_state", "HALTED"),
		"unknown caller":     with(func(c *Caller) { c.Internal = "poller" }).InternalWriteGranted("platform", "trading_state", "HALTED"),
		"secret-only caller": Caller{Internal: "ui", SANs: []string{"xstockstrat-ui"}}.InternalWriteGranted("platform", "trading_state", "HALTED"),
	} {
		if denied {
			t.Errorf("%s was granted", name)
		}
	}
}

func TestSecretDenialReason(t *testing.T) { // AC-18
	for _, tc := range []struct {
		internal, san, namespace, key, want string
	}{
		{"marketdata", "xstockstrat-marketdata", "marketdata", "alpaca.api_key", ""},
		{"marketdata", "xstockstrat-marketdata", "marketdata", "finnhub.api_key", ""},
		{"ingest", "xstockstrat-ingest", "ingest", "mcp_credential.unusual_whales", ""},
		{"notify", "xstockstrat-notify", "notify", "commsgun.app_key", ""},
		{"ui", "xstockstrat-ui", "ui", "oidc.client_secret", ""},
		{"", "xstockstrat-marketdata", "marketdata", "alpaca.api_key", ReasonNoCallerHeader},
		{"agent", "xstockstrat-agent", "marketdata", "alpaca.api_key", ReasonUnknownCaller},
		{"trading-reconciliation-poller", "xstockstrat-trading", "marketdata", "alpaca.api_key", ReasonUnknownCaller},
		{"marketdata", "xstockstrat-marketdata", "marketdata", "alpaca.base_url", ReasonKeyNotGranted},
		{"marketdata", "xstockstrat-marketdata", "marketdata", "marketdata.alpaca.api_key", ReasonKeyNotGranted},
		{"marketdata", "xstockstrat-marketdata", "ui", "oidc.client_secret", ReasonKeyNotGranted},
		{"ingest", "xstockstrat-ingest", "ingest", "mcp_credential", ReasonKeyNotGranted},
		{"marketdata", "xstockstrat-ingest", "marketdata", "alpaca.api_key", ReasonPeerSANMismatch},
		{"marketdata", "", "marketdata", "alpaca.api_key", ReasonPeerSANMismatch},
		{"marketdata", "DNS:xstockstrat-marketdata", "marketdata", "alpaca.api_key", ReasonPeerSANMismatch},
	} {
		c := Caller{Internal: tc.internal}
		if tc.san != "" {
			c.SANs = []string{tc.san}
		}
		if got := c.SecretDenialReason(tc.namespace, tc.key); got != tc.want {
			t.Errorf("%s from %q for %s/%s: %q, want %q", tc.internal, tc.san, tc.namespace, tc.key, got, tc.want)
		}
	}
}

func TestRelative(t *testing.T) {
	for _, tc := range [][3]string{
		{"analysis", "analysis.engine.x", "engine.x"}, {"analysis", "engine.x", "engine.x"},
		{"analysis", "analysisx.engine", "analysisx.engine"}, {"analysis", "analysis", "analysis"},
	} {
		if got := Relative(tc[0], tc[1]); got != tc[2] {
			t.Errorf("Relative(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

// recorder answers the health RPC and keeps the caller it saw: any unary RPC would do.
type recorder struct {
	healthpb.UnimplementedHealthServer
	seen chan Caller
}

func (r recorder) Check(ctx context.Context, _ *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	r.seen <- FromContext(ctx)
	return &healthpb.HealthCheckResponse{}, nil
}

func seenOver(t *testing.T, server, client credentials.TransportCredentials) Caller {
	t.Helper()
	lis := bufconn.Listen(1 << 16)
	srv := grpc.NewServer(grpc.Creds(server))
	seen := make(chan Caller, 1)
	healthpb.RegisterHealthServer(srv, recorder{seen: seen})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufconn", grpc.WithTransportCredentials(client),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := metadata.AppendToOutgoingContext(t.Context(), headerInternalCaller, "marketdata")
	if _, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatal(err)
	}
	return <-seen
}

func TestSANsComeFromTheVerifiedPeerLeaf(t *testing.T) {
	ca := testdata.NewCA(t)
	names := []string{"xstockstrat-marketdata", "localhost"}
	got := seenOver(t, credentials.NewTLS(ca.ServerTLS(t, "xstockstrat-config")), credentials.NewTLS(ca.ClientTLS(t, "xstockstrat-config", names...)))
	if !slices.Equal(got.SANs, names) {
		t.Errorf("SANs = %q, want %q", got.SANs, names)
	}
	if reason := got.SecretDenialReason("marketdata", "alpaca.api_key"); reason != "" {
		t.Errorf("denied: %s", reason)
	}
	if plain := seenOver(t, insecure.NewCredentials(), insecure.NewCredentials()); plain.SANs != nil {
		t.Errorf("a peer without TLS has SANs %q", plain.SANs)
	}
}
