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

	"github.com/xstockstrat/identity/internal/audit"
	"github.com/xstockstrat/identity/internal/config"
	"github.com/xstockstrat/identity/internal/dbtls"
	"github.com/xstockstrat/identity/internal/mtls"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/service"
	"github.com/xstockstrat/identity/internal/telemetry"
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

// run serves until ctx ends. Boot order is a contract: the database TLS rule before any connection,
// and the port bound only after the config snapshot and the database check.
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
	if dbtls.TLS(poolCfg.ConnConfig) {
		slog.InfoContext(ctx, "db-tls: verifying server cert against DATABASE_CA_CERT")
	}

	slog.InfoContext(ctx, "Connecting to config service at "+cfg.ConfigEndpoint)
	watcher, err := config.NewWatcher(cfg.ConfigEndpoint, "identity", cfg.ApplicationEnv)
	if err != nil {
		return err
	}
	if err := watcher.WaitForSnapshot(ctx); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Config snapshot received")
	watcher.WatchAuthMode(ctx)

	pool, err := repository.NewPool(ctx, poolCfg)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Database connected")

	ledger, err := audit.New(cfg.LedgerEndpoint)
	if err != nil {
		return err
	}
	creds, err := mtls.ServerConfig()
	if err != nil {
		return err
	}
	server, healthServer := service.NewGRPCServer(creds, service.New(repository.New(pool), watcher, ledger, time.Now))
	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		return fmt.Errorf("bind gRPC server: %w", err)
	}
	slog.InfoContext(ctx, "Identity gRPC service listening on port "+cfg.GRPCPort)

	go func() {
		<-ctx.Done()
		slog.InfoContext(ctx, "Shutting down identity service...")
		healthServer.Shutdown()
		telemetry.StopServer(forceFlushOtel, server.GracefulStop, server.Stop, 2*time.Second, 3*time.Second)
	}()
	serveErr := server.Serve(lis)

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

func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mtls.Probe(ctx, "127.0.0.1:"+config.LoadFromEnv().GRPCPort, "xstockstrat-identity"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
