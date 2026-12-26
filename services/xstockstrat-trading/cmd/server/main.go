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

	"encoding/hex"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/handler"
	"github.com/xstockstrat/trading/internal/middleware"
	"github.com/xstockstrat/trading/internal/mtls"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/service"
	"github.com/xstockstrat/trading/internal/telemetry"
)

func main() {
	// Container healthcheck (distroless has no shell): `service healthcheck` probes this process over mTLS.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	shutdownOtel, forceFlushOtel, err := telemetry.Init(ctx)
	if err != nil {
		slog.Warn("otel init failed — continuing without telemetry export", "error", err)
	} else {
		slog.SetDefault(slog.New(telemetry.WrapLogHandler(logger.Handler())))
		defer func() {
			ctx2, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_ = shutdownOtel(ctx2)
		}()
	}

	cfg := config.LoadFromEnv()
	slog.Info("live trading switch resolved", "live_trading_enabled", cfg.LiveTradingEnabled)

	if cfg.BrokerAccountsEncryptionKey == "" {
		slog.Error("BROKER_ACCOUNTS_ENCRYPTION_KEY is required")
		os.Exit(1)
	}
	keyBytes, err := hex.DecodeString(cfg.BrokerAccountsEncryptionKey)
	if err != nil || len(keyBytes) != 32 {
		slog.Error("BROKER_ACCOUNTS_ENCRYPTION_KEY must be a 64-char hex string (32 bytes)")
		os.Exit(1)
	}

	// Block until config snapshot received — required before accepting traffic.
	slog.Info("connecting to config service", "endpoint", cfg.ConfigEndpoint)
	tradingCfgW, err := config.NewWatcher(cfg.ConfigEndpoint, cfg.ApplicationEnv, "trading")
	if err != nil {
		slog.Error("config watcher init failed", "namespace", "trading", "error", err)
		os.Exit(1)
	}
	platformCfgW, err := config.NewWatcher(cfg.ConfigEndpoint, cfg.ApplicationEnv, "platform")
	if err != nil {
		slog.Error("config watcher init failed", "namespace", "platform", "error", err)
		os.Exit(1)
	}

	// One 90 s budget shared by both snapshots (docs/patterns/config-startup.md).
	waitCtx, waitCancel := context.WithTimeout(ctx, 90*time.Second)
	defer waitCancel()
	if err := tradingCfgW.WaitForSnapshot(waitCtx); err != nil {
		slog.Error("config snapshot timeout", "namespace", "trading", "error", err)
		os.Exit(1)
	}
	if err := platformCfgW.WaitForSnapshot(waitCtx); err != nil {
		slog.Error("config snapshot timeout", "namespace", "platform", "error", err)
		os.Exit(1)
	}
	slog.Info("config snapshot received, starting trading service")

	repo, err := repository.NewTradingRepo(cfg.DBConnStr)
	if err != nil {
		slog.Error("db repo init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("db repository initialized")

	// Account repository shares the TradingRepo pool — no second pool (DB connection budget).
	accountRepo := repository.NewAccountRepo(repo.Pool())
	slog.Info("account repository initialized")

	// Order-intent repository shares the TradingRepo pool — no second connection.
	orderIntentRepo := repository.NewOrderIntentRepo(repo.Pool())

	// Bracket repository shares the TradingRepo pool — no second connection.
	bracketRepo := repository.NewBracketRepo(repo.Pool())

	svc, err := service.NewTradingService(cfg, tradingCfgW, platformCfgW, accountRepo, repo, orderIntentRepo, bracketRepo, cfg.BrokerAccountsEncryptionKey)
	if err != nil {
		slog.Error("service init failed", "error", err)
		os.Exit(1)
	}

	if err := svc.LoadBrokerPool(ctx); err != nil {
		slog.Error("broker pool load failed", "error", err)
		os.Exit(1)
	}

	// Reload still-open orders so the fill poller resumes tracking orders placed before this
	// restart (otherwise they would never get their fills detected). Best-effort, non-fatal.
	if err := svc.LoadInflightOrders(ctx); err != nil {
		slog.Warn("in-flight order reload failed; fill poller starts without pre-restart orders", "error", err)
	}

	// Start fill poller — detects broker fills and emits order.filled events.
	go svc.StartFillPoller(ctx)
	// Start position sync poller — reconciles broker positions every N ms.
	go svc.StartPositionSyncPoller(ctx)
	// Start credential health poller — flags accounts whose API secrets stopped working.
	go svc.StartCredentialHealthPoller(ctx)
	// Start order-intent sweeper — proactively reclaims orphaned PENDING intents.
	go svc.StartOrderIntentSweeper(ctx)
	// Start bracket protection watchdog — flattens+halts on a bracket unconfirmed past its window.
	go svc.StartBracketProtectionWatchdog(ctx)
	// Start broker-state reconciliation poller — compares against broker truth, halts on real mismatch.
	go svc.StartReconciliationPoller(ctx)

	grpcHdl := handler.NewTradingHandler(svc)
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCPort))
	if err != nil {
		slog.Error("listen failed", "error", err)
		os.Exit(1)
	}

	serverCreds, err := mtls.ServerConfig()
	if err != nil {
		slog.Error("mtls server credentials", "error", err)
		os.Exit(1)
	}
	grpcServer := grpc.NewServer(
		grpc.Creds(serverCreds),
		grpc.ChainUnaryInterceptor(middleware.UnaryServerInterceptor),
		grpc.ChainStreamInterceptor(middleware.StreamServerInterceptor),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionIdle: 60 * time.Second,
			Time:              30 * time.Second,
			Timeout:           10 * time.Second,
		}),
	)
	tradingv1.RegisterTradingServiceServer(grpcServer, grpcHdl.GRPCHandler())
	hs := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, hs)
	reflection.Register(grpcServer)

	slog.Info("trading service starting", "grpc_port", cfg.GRPCPort)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-quit
		slog.Info("shutting down trading service")
		hs.Shutdown()
		telemetry.StopServer(forceFlushOtel, grpcServer.GracefulStop, grpcServer.Stop, 2*time.Second, 3*time.Second)
		cancel()
	}()

	if err := grpcServer.Serve(lis); err != nil {
		slog.Error("grpc server error", "error", err)
		os.Exit(1)
	}
}

func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mtls.Probe(ctx, "127.0.0.1:"+config.LoadFromEnv().GRPCPort, "xstockstrat-trading"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
