// Command server is xstockstrat-ingest: historical backfills, signal ingestion and raw-data counting.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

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

// run serves until ctx ends. Boot order is a contract: the port is bound only after the config snapshot
// and the reconcile pass, and jobs are resumed only after the port is served.
func run(ctx context.Context) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := config.LoadFromEnv()
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL environment variable is required but not set. See .env.example")
	}

	var deadline time.Time // of the whole shutdown, set when it starts
	shutdownOtel, forceFlushOtel, err := telemetry.Init(ctx)
	if err != nil {
		slog.WarnContext(ctx, fmt.Sprintf("OTel init failed — continuing without tracing: %s", err))
	} else {
		slog.SetDefault(slog.New(telemetry.InfoFloor(telemetry.WrapLogHandler(logger.Handler()))))
		telemetry.LogInitialised(ctx)
		defer func() {
			if deadline.IsZero() {
				deadline = time.Now().Add(shutdownBudget)
			}
			flushCtx, cancel := context.WithDeadline(context.Background(), deadline)
			defer cancel()
			_ = shutdownOtel(flushCtx)
		}()
	}

	watcher, err := config.NewWatcher(cfg.ConfigEndpoint, "ingest", cfg.ApplicationEnv)
	if err != nil {
		return err
	}
	if err := watcher.WaitForSnapshot(ctx); err != nil {
		return err
	}
	slog.InfoContext(ctx, "config snapshot received")

	pool, err := openDatabase(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	a, err := newApp(cfg, watcher, pool)
	if err != nil {
		return err
	}
	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		return fmt.Errorf("bind gRPC server: %w", err)
	}
	slog.InfoContext(ctx, "ingest gRPC service starting on port "+cfg.GRPCPort)
	served := make(chan error, 1)
	go func() { served <- a.server.Serve(lis) }()

	if err = a.start(); err == nil {
		select {
		case err = <-served:
		case <-ctx.Done():
		}
	}
	deadline = time.Now().Add(shutdownBudget)
	a.stop(forceFlushOtel)
	return err
}

func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mtls.Probe(ctx, "127.0.0.1:"+config.LoadFromEnv().GRPCPort, config.ServiceName); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
