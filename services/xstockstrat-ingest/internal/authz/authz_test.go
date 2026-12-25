package authz

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func inbound(kv ...string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(kv...))
}

func withPeer(ctx context.Context, verified bool, sans ...string) context.Context {
	state := tls.ConnectionState{}
	if verified {
		state.VerifiedChains = [][]*x509.Certificate{{{DNSNames: sans}}}
	}
	return peer.NewContext(ctx, &peer.Peer{AuthInfo: credentials.TLSInfo{State: state}})
}

// gate runs the interceptor and returns the owner the handler saw; reached is false when it never ran.
func gate(ctx context.Context, method string) (owner string, reached bool, err error) {
	_, err = Gate(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, func(ctx context.Context, _ any) (any, error) {
		reached = true
		owner, _ = ctx.Value(ownerKey{}).(string)
		return nil, nil
	})
	return owner, reached, err
}

func refusal(t *testing.T, err error) (codes.Code, string) {
	t.Helper()
	var e *middleware.Error
	if !errors.As(err, &e) {
		t.Fatalf("error = %v, want a refusal", err)
	}
	return e.Code, e.Message
}

// A new RPC must be given a policy here on purpose; until then it is refused.
func TestEveryMethodHasAPolicy(t *testing.T) {
	methods := ingestv1.File_ingest_v1_ingest_proto.Services().ByName("IngestService").Methods()
	var openMethods []string
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		switch policies[name] {
		case open:
			openMethods = append(openMethods, name)
		case ownerScoped:
		default:
			t.Errorf("%s has no policy", name)
		}
	}
	if len(policies) != methods.Len() {
		t.Errorf("%d policies for %d methods", len(policies), methods.Len())
	}
	want := []string{"TriggerBackfill", "GetBackfillStatus", "ListBackfillJobs", "CancelBackfill", "NormalizeRawData"}
	slices.Sort(want)
	slices.Sort(openMethods)
	if !slices.Equal(openMethods, want) {
		t.Errorf("open methods = %v, want %v", openMethods, want)
	}
	if _, reached, err := gate(inbound("x-user-id", "u1"), middleware.ServicePrefix+"NewMethod"); reached || err == nil {
		t.Error("a method without a policy must be refused")
	}
	if _, reached, err := gate(context.Background(), "/grpc.health.v1.Health/Check"); !reached || err != nil {
		t.Errorf("another service was gated: %v", err)
	}
}

func TestOwnerScopedMethodsAreGatedBeforeTheBody(t *testing.T) {
	for method, p := range policies {
		full := middleware.ServicePrefix + method
		if p == open {
			if _, reached, err := gate(context.Background(), full); !reached || err != nil {
				t.Errorf("%s: an open method was refused: %v", method, err)
			}
			continue
		}
		for _, ctx := range []context.Context{context.Background(), inbound("x-user-id", "")} {
			_, reached, err := gate(ctx, full)
			if code, msg := refusal(t, err); reached || code != codes.Unauthenticated || msg != "x-user-id required" {
				t.Errorf("%s without a user: %v %q", method, code, msg)
			}
		}
		_, reached, err := gate(withPeer(inbound("x-user-id", "system"), true, systemGrantSAN), full)
		if code, msg := refusal(t, err); reached || code != codes.PermissionDenied || msg != "x-user-id 'system' is not granted "+method {
			t.Errorf("%s as system without a grant: %v %q", method, code, msg)
		}
		if owner, _, err := gate(inbound("x-user-id", "u1", "x-internal-caller", "anything"), full); owner != "u1" || err != nil {
			t.Errorf("%s as u1: owner %q, %v", method, owner, err)
		}
	}
}

func TestSystemGrants(t *testing.T) {
	const signal, query = "IngestSignal", "QuerySignals"
	as := func(caller string) context.Context {
		return inbound("x-user-id", "system", "x-internal-caller", caller)
	}
	for name, c := range map[string]struct {
		ctx     context.Context
		method  string
		granted bool
	}{
		"writer writes":              {withPeer(as("analysis-fundsignal"), true, systemGrantSAN), signal, true},
		"writer manages":             {withPeer(as("analysis-fundsignal"), true, systemGrantSAN), "ManageSignalSource", true},
		"reader reads":               {withPeer(as("analysis-system-read"), true, systemGrantSAN), query, true},
		"reader lists":               {withPeer(as("analysis-system-read"), true, systemGrantSAN), "ListSignalSources", true},
		"the name among several":     {withPeer(as("analysis-system-read"), true, "localhost", systemGrantSAN), query, true},
		"reader cannot write":        {withPeer(as("analysis-system-read"), true, systemGrantSAN), signal, false},
		"writer cannot read":         {withPeer(as("analysis-fundsignal"), true, systemGrantSAN), query, false},
		"unknown caller":             {withPeer(as("analysis"), true, systemGrantSAN), query, false},
		"another service":            {withPeer(as("analysis-system-read"), true, "xstockstrat-agent"), query, false},
		"name with a suffix":         {withPeer(as("analysis-system-read"), true, systemGrantSAN+"-evil"), query, false},
		"unverified certificate":     {withPeer(as("analysis-system-read"), false, systemGrantSAN), query, false},
		"no peer":                    {as("analysis-system-read"), query, false},
		"peer without TLS":           {peer.NewContext(as("analysis-system-read"), &peer.Peer{}), query, false},
		"templates are never system": {withPeer(as("analysis-fundsignal"), true, systemGrantSAN), "ManageTemplate", false},
	} {
		owner, reached, err := gate(c.ctx, middleware.ServicePrefix+c.method)
		if reached != c.granted || (err == nil) != c.granted || (c.granted && owner != "system") {
			t.Errorf("%s: owner %q reached %v err %v", name, owner, reached, err)
		}
	}
}

// The SAN comes from the real handshake, not from a hand-built peer.
func TestSystemGrantOverMutualTLS(t *testing.T) {
	ca := testdata.NewCA(t)
	ca.UseLeaf(t, "xstockstrat-ingest")
	serverCreds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	lis := bufconn.Listen(1 << 16)
	srv := grpc.NewServer(grpc.Creds(serverCreds), grpc.ChainUnaryInterceptor(middleware.MapErrors, Gate))
	ingestv1.RegisterIngestServiceServer(srv, ingestv1.UnimplementedIngestServiceServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	for san, want := range map[string]codes.Code{"xstockstrat-analysis": codes.Unknown, "xstockstrat-agent": codes.PermissionDenied} {
		ca.UseLeaf(t, san)
		creds, err := mtls.ClientConfig("xstockstrat-ingest")
		if err != nil {
			t.Fatal(err)
		}
		conn, err := grpc.NewClient("passthrough:///ingest", grpc.WithTransportCredentials(creds),
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }))
		if err != nil {
			t.Fatal(err)
		}
		ctx := metadata.AppendToOutgoingContext(context.Background(), "x-user-id", "system", "x-internal-caller", "analysis-system-read")
		// Unknown is the stub handler's own status leaving through MapErrors: the gate let the call in.
		if _, err = ingestv1.NewIngestServiceClient(conn).QuerySignals(ctx, &ingestv1.QuerySignalsRequest{}); status.Code(err) != want {
			t.Errorf("peer %s: %v, want %v", san, err, want)
		}
		_ = conn.Close()
	}
}

func TestIsAdminMatchesPython(t *testing.T) {
	var v struct {
		Scopes []struct {
			Scope *string
			Admin bool
		} `json:"admin_scope"`
	}
	testdata.Vectors(t, "requests", &v)
	for _, c := range v.Scopes {
		ctx := context.Background()
		scope := "(absent)"
		if c.Scope != nil {
			scope = *c.Scope
			ctx = inbound("x-access-scope", scope)
		}
		// FR-10(r): a non-ASCII digit is not a digit.
		if want := c.Admin && scope != "٤"; IsAdmin(ctx) != want {
			t.Errorf("IsAdmin(%q) = %v", scope, !want)
		}
	}
}

func TestForeignOwnerIsForAdminsOnly(t *testing.T) {
	admin, user := inbound("x-access-scope", "4"), inbound("x-access-scope", "3")
	for _, c := range []struct {
		ctx              context.Context
		owner, requested string
		want             string
	}{{admin, "a", "b", "b"}, {admin, "a", "a", ""}, {admin, "a", "", ""}, {user, "a", "b", ""}} {
		if got := ForeignOwner(c.ctx, c.owner, c.requested); got != c.want {
			t.Errorf("ForeignOwner(%q, %q) = %q, want %q", c.owner, c.requested, got, c.want)
		}
	}
}
