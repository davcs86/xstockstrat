package main

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// No t.Parallel() in this package: run reads the process environment and sets slog's default.

// platform runs config, marketdata, ledger and notify on local ports over mutual TLS, each under its own
// certificate, and points this process's environment at them.
type platform struct {
	marketdatav1.UnimplementedMarketDataServiceServer
	ledgerv1.UnimplementedLedgerServiceServer
	notifyv1.UnimplementedNotifyServiceServer
	configv1.UnimplementedConfigServiceServer
	*testdata.Peers
	ca       *testdata.CA
	settings map[string]*configv1.ConfigValue
	secrets  map[string]string                                                            // "<user>/<key>"
	script   func(ctx context.Context, fullMethod string, req proto.Message) (any, error) // answers instead, when set

	mu    sync.Mutex
	calls []peerCall
}

// peerCall is a request as the peer received it.
type peerCall struct {
	method  string
	headers string // the identity headers as "<name>=<values>", sorted
}

func newPlatform(t *testing.T) *platform {
	t.Helper()
	p := &platform{Peers: &testdata.Peers{Calls: &testdata.Calls{}}, ca: testdata.NewCA(t), settings: map[string]*configv1.ConfigValue{}, secrets: map[string]string{}}
	for service, register := range map[string]func(*grpc.Server){
		"config":     func(s *grpc.Server) { configv1.RegisterConfigServiceServer(s, p) },
		"marketdata": func(s *grpc.Server) { marketdatav1.RegisterMarketDataServiceServer(s, p) },
		"ledger":     func(s *grpc.Server) { ledgerv1.RegisterLedgerServiceServer(s, p) },
		"notify":     func(s *grpc.Server) { notifyv1.RegisterNotifyServiceServer(s, p) },
	} {
		p.ca.UseLeaf(t, "xstockstrat-"+service)
		creds, err := mtls.ServerConfig()
		if err != nil {
			t.Fatal(err)
		}
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		server := grpc.NewServer(grpc.Creds(creds), grpc.UnaryInterceptor(p.record))
		register(server)
		go func() { _ = server.Serve(lis) }()
		t.Cleanup(server.Stop)
		t.Setenv(strings.ToUpper(service)+"_ENDPOINT", lis.Addr().String())
	}
	p.ca.UseLeaf(t, "xstockstrat-ingest")
	t.Setenv("GRPC_PORT", freePort(t))
	t.Setenv("OTEL_ENABLED", "")
	return p
}

func (p *platform) record(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if p.script != nil {
		return p.script(ctx, info.FullMethod, req.(proto.Message))
	}
	md, _ := metadata.FromIncomingContext(ctx)
	var headers []string
	for _, k := range []string{"x-access-scope", "x-internal-caller", "x-trace-id", "x-user-id"} {
		if v := md.Get(k); len(v) > 0 {
			headers = append(headers, k+"="+strings.Join(v, ","))
		}
	}
	p.mu.Lock()
	p.calls = append(p.calls, peerCall{info.FullMethod[strings.LastIndex(info.FullMethod, "/")+1:], strings.Join(headers, " ")})
	p.mu.Unlock()
	return handler(ctx, req)
}

// received returns the requests seen so far.
func (p *platform) received() []peerCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.calls)
}

func (p *platform) WatchConfig(_ *configv1.WatchConfigRequest, stream grpc.ServerStreamingServer[configv1.ConfigSnapshot]) error {
	err := stream.Send(&configv1.ConfigSnapshot{Namespace: "ingest", UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: p.settings})
	<-stream.Context().Done()
	return err
}

func (p *platform) GetSecret(_ context.Context, in *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error) {
	v, found := p.secrets[in.GetUserId()+"/"+in.GetKey()]
	return &configv1.GetSecretResponse{Value: v, Found: found}, nil
}

func (p *platform) BackfillBars(ctx context.Context, in *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
	return p.Peers.BackfillBars(ctx, in)
}
func (p *platform) BackfillFundamentals(ctx context.Context, in *marketdatav1.BackfillFundamentalsRequest) (*marketdatav1.BackfillFundamentalsResponse, error) {
	return p.Peers.BackfillFundamentals(ctx, in)
}
func (p *platform) GetDataCoverage(ctx context.Context, in *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
	return p.Peers.GetDataCoverage(ctx, in)
}
func (p *platform) AppendEvent(ctx context.Context, in *ledgerv1.AppendEventRequest) (*ledgerv1.AppendEventResponse, error) {
	return p.Peers.AppendEvent(ctx, in)
}
func (p *platform) EmitAlert(ctx context.Context, in *notifyv1.EmitAlertRequest) (*notifyv1.EmitAlertResponse, error) {
	return p.Peers.EmitAlert(ctx, in)
}
func (p *platform) FanoutWebhook(ctx context.Context, in *notifyv1.FanoutWebhookRequest) (*notifyv1.FanoutWebhookResponse, error) {
	return p.Peers.FanoutWebhook(ctx, in)
}

// freePort returns a local TCP port that nothing listens on.
func freePort(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lis.Close() }()
	_, port, _ := net.SplitHostPort(lis.Addr().String())
	return port
}

func bound(port string) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 100*time.Millisecond)
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}
