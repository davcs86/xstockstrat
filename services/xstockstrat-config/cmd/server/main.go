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

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/dbtls"
	"github.com/xstockstrat/config/internal/feed"
	"github.com/xstockstrat/config/internal/mtls"
	"github.com/xstockstrat/config/internal/repository"
	"github.com/xstockstrat/config/internal/secret"
	"github.com/xstockstrat/config/internal/service"
	"github.com/xstockstrat/config/internal/telemetry"
)

var (
	// Every service holds a stream here and pings every 30 s, also without one: the default policy
	// answers that with GOAWAY too_many_pings.
	keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}
	// No idle limit: it would send idle callers a GOAWAY the Node server never sent.
	keepaliveParams = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}
)

// A forced stop leaves reads running: closing the feed and the pool must not outlast this.
const closeWait = time.Second

func grpcPort() string {
	if port := os.Getenv("GRPC_PORT"); port != "" {
		return port
	}
	return "50060"
}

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

// run serves until ctx ends. Boot order is a contract: the database TLS rule and the master key before
// any connection, and the port bound only once every value is loaded, because clients take the first
// snapshot they are given.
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

	poolCfg, err := dbtls.PoolConfig(os.Getenv("DATABASE_URL"), os.Getenv("DATABASE_CA_CERT"))
	if err != nil {
		return err
	}
	if dbtls.TLS(poolCfg.ConnConfig) {
		slog.InfoContext(ctx, "db-tls: verifying server cert against DATABASE_CA_CERT")
	}
	if _, err := secret.LoadKey(); err != nil {
		return err
	}
	slog.InfoContext(ctx, "CONFIG_SECRETS_ENCRYPTION_KEY validated")
	slog.InfoContext(ctx, "xstockstrat-config is the config source — no self-subscription")

	pool, err := repository.NewPool(ctx, poolCfg)
	if err != nil {
		return err
	}
	defer within(closeWait, pool.Close)
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Database connected")

	repo := repository.New(pool)
	changes := feed.New(repo, repository.AcquireListener(pool), feed.Options{})
	defer within(closeWait, changes.Stop)
	if err := changes.Start(ctx); err != nil {
		return err
	}

	creds, err := mtls.ServerConfig()
	if err != nil {
		return err
	}
	server, healthServer := newServer(creds, service.New(changes, repo, time.Now))
	port := grpcPort()
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("bind gRPC server: %w", err)
	}
	slog.InfoContext(ctx, "Config gRPC service listening on port "+port)

	go func() {
		<-ctx.Done()
		slog.InfoContext(ctx, "Shutting down config service...")
		healthServer.Shutdown()
		// Open WatchConfig streams never end by themselves: the stop is forced after the grace period.
		telemetry.StopServer(forceFlushOtel, server.GracefulStop, server.Stop, 2*time.Second, 3*time.Second)
	}()
	return server.Serve(lis)
}

// newServer adds no interceptor: this service makes no outbound per-request call to propagate headers to.
func newServer(creds credentials.TransportCredentials, config configv1.ConfigServiceServer) (*grpc.Server, *health.Server) {
	server := grpc.NewServer(
		grpc.Creds(creds),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.KeepaliveEnforcementPolicy(keepaliveEnforcement),
		grpc.KeepaliveParams(keepaliveParams),
	)
	configv1.RegisterConfigServiceServer(server, config)
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	return server, healthServer
}

func within(limit time.Duration, stop func()) {
	done := make(chan struct{})
	go func() {
		stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
}

func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mtls.Probe(ctx, "127.0.0.1:"+grpcPort(), "xstockstrat-config"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
