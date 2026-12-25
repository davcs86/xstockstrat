package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/config"
	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/mtls"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/repository"
	"github.com/xstockstrat/ledger/internal/service"
	"github.com/xstockstrat/ledger/internal/telemetry"
)

var (
	// The platform's clients ping every 30 s with no open stream: the default policy answers
	// that with GOAWAY too_many_pings.
	keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}
	// No idle limit: it would send idle callers a GOAWAY the Node server never sent.
	keepaliveParams = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}
)

// A forced stop leaves handlers holding connections: closing the pool must not outlast this.
const poolCloseWait = time.Second

func main() {
	// Container healthcheck (distroless has no shell): `service healthcheck` probes this process over mTLS.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		slog.ErrorContext(ctx, "Fatal error", "error", err)
		os.Exit(1)
	}
}

// run serves until ctx ends. Boot order is a contract: the database TLS rule before any
// connection, and the port bound only after the config snapshot, the database check and the listener start.
func run(ctx context.Context) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	shutdownOtel, forceFlushOtel, err := telemetry.Init(ctx)
	if err != nil {
		slog.WarnContext(ctx, "otel init failed — continuing without telemetry export", "error", err)
	} else {
		slog.SetDefault(slog.New(telemetry.WrapLogHandler(logger.Handler())))
		defer func() {
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdownOtel(flushCtx)
		}()
	}

	cfg := config.LoadFromEnv()
	poolCfg, err := dbtls.PoolConfig(cfg.DatabaseURL, cfg.DatabaseCACert)
	if err != nil {
		return err
	}
	connCfg, err := dbtls.ConnConfig(cfg.DatabaseURL, cfg.DatabaseCACert)
	if err != nil {
		return err
	}
	if dbtls.TLS(connCfg) {
		slog.InfoContext(ctx, "db-tls: verifying server cert against DATABASE_CA_CERT")
	}

	slog.InfoContext(ctx, "Connecting to config service at "+cfg.ConfigEndpoint)
	watcher, err := config.NewWatcher(cfg.ConfigEndpoint, "ledger", cfg.ApplicationEnv)
	if err != nil {
		return err
	}
	if err := watcher.WaitForSnapshot(ctx); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Config snapshot received")

	pool, err := repository.NewPool(ctx, poolCfg)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Database connected")

	events := notifier.New(repository.DialListener(connCfg, watcher.StreamResolveTimeoutMs), watcher.StreamResolveTimeoutMs)
	events.Start(ctx)
	slog.InfoContext(ctx, "Event notifier started")

	export := func(ctx context.Context, q repository.ExportQuery, emit func([]event.Row) error) error {
		return repository.Export(ctx, connCfg, q, emit)
	}
	creds, err := mtls.ServerConfig()
	if err != nil {
		return err
	}
	server, healthServer := newServer(creds, service.New(repository.NewEventRepo(pool), export, watcher, events, time.Now))
	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		return fmt.Errorf("bind gRPC server: %w", err)
	}
	slog.InfoContext(ctx, "Ledger gRPC service listening on port "+cfg.GRPCPort)

	go func() {
		<-ctx.Done()
		slog.InfoContext(ctx, "Shutting down ledger service...")
		healthServer.Shutdown()
		// Open StreamEvents streams never end by themselves: the stop is forced after the grace period.
		telemetry.StopServer(forceFlushOtel, server.GracefulStop, server.Stop, 2*time.Second, 3*time.Second)
	}()
	serveErr := server.Serve(lis)

	events.Stop()
	closed := make(chan struct{})
	go func() {
		pool.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(poolCloseWait):
	}
	return serveErr
}

// newServer adds no interceptor: the ledger makes no outbound per-request call to propagate headers to.
func newServer(creds credentials.TransportCredentials, ledger ledgerv1.LedgerServiceServer) (*grpc.Server, *health.Server) {
	server := grpc.NewServer(
		grpc.Creds(creds),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.KeepaliveEnforcementPolicy(keepaliveEnforcement),
		grpc.KeepaliveParams(keepaliveParams),
	)
	ledgerv1.RegisterLedgerServiceServer(server, ledger)
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	return server, healthServer
}

func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mtls.Probe(ctx, "127.0.0.1:"+config.LoadFromEnv().GRPCPort, "xstockstrat-ledger"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
