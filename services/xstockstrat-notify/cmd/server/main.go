package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/config"
	"github.com/xstockstrat/notify/internal/dbtls"
	"github.com/xstockstrat/notify/internal/delivery"
	"github.com/xstockstrat/notify/internal/mtls"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/push"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/service"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
)

var (
	// The platform's clients ping every 30 s with no open stream: the default policy answers
	// that with GOAWAY too_many_pings.
	keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}
	// No idle limit: it would send idle callers a GOAWAY the Node server never sent.
	keepaliveParams = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}

	errBind = errors.New("bind")
)

const (
	// Open streams are cut, and the workers no longer waited for, this long after the signal.
	stopGrace = 5 * time.Second
	// The pool and the exporters must not hold the process any longer than this after that.
	closeGrace = 500 * time.Millisecond
)

func main() {
	// Container healthcheck (distroless has no shell): `service healthcheck` probes this process over mTLS.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx)
	stop()
	switch {
	case errors.Is(err, errBind):
		slog.ErrorContext(ctx, "Bind failed", "error", err.Error())
		os.Exit(1)
	case err != nil:
		slog.ErrorContext(ctx, "Fatal:", "error", err.Error())
		os.Exit(1)
	}
}

// run serves until ctx ends. Boot order is a contract: the database TLS rule before any connection, the
// port bound only after the config snapshot, the database check and the first app key resolve, and the
// workers started only once it is bound.
func run(ctx context.Context) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	shutdownOtel, flushOtel, err := telemetry.Init(ctx)
	if err != nil {
		slog.WarnContext(ctx, "otel init failed — continuing without telemetry export", "error", err)
		shutdownOtel = func(context.Context) error { return nil }
		flushOtel = shutdownOtel
	} else {
		slog.SetDefault(slog.New(telemetry.WrapLogHandler(logger.Handler())))
	}
	var closers []func(context.Context)
	defer func() { closeAll(append(closers, func(ctx context.Context) { _ = shutdownOtel(ctx) })) }()

	cfg := config.LoadFromEnv()
	poolCfg, err := dbtls.PoolConfig(cfg.DatabaseURL, cfg.DatabaseCACert)
	if err != nil {
		return err
	}
	if dbtls.TLS(poolCfg.ConnConfig) {
		slog.InfoContext(ctx, "db-tls: verifying server cert against DATABASE_CA_CERT")
	}

	watcher, err := config.NewWatcher(cfg.ConfigEndpoint, "notify", cfg.ApplicationEnv)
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
	closers = append(closers, func(context.Context) { pool.Close() })
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		// The driver's own text names the user and the host; an untrusted certificate must still be named.
		var untrusted *tls.CertificateVerificationError
		if errors.As(err, &untrusted) {
			return fmt.Errorf("%s: %w", repository.Message(err), untrusted)
		}
		return errors.New(repository.Message(err))
	}
	slog.InfoContext(ctx, "Database connected")

	// Work under way must outlive the signal: each part is stopped on its own.
	background := context.WithoutCancel(ctx)
	store, fetch, urls := repository.New(pool), outbound.NewFetch(nil), &urlrule.Checker{}
	sendgrid := delivery.NewSendGrid(watcher, os.Getenv("SENDGRID_API_KEY"), fetch)
	secret := delivery.NewSecret(watcher)
	secret.Start(background)

	var notify *service.Notify // the workers raise alerts through it
	raise := func(ctx context.Context, req *notifyv1.EmitAlertRequest) error { return notify.EmitInternal(ctx, req) }
	emails := delivery.NewCommsgunWorker(watcher, store, secret, delivery.NewCommsgun(watcher, fetch), sendgrid, raise)
	webhooks := delivery.NewWebhookWorker(watcher, store, fetch, urls, raise, config.EnvironmentName(cfg.ApplicationEnv))
	fanout := delivery.NewFanout(watcher, delivery.NewSlack(os.Getenv("SLACK_WEBHOOK_URL"), fetch), sendgrid, emails)
	admins, err := push.NewAdmins(cfg.IdentityEndpoint)
	if err != nil {
		return err
	}
	pusher, err := push.NewDispatcher(watcher, store, admins, outbound.NewPush(nil), push.Keys{
		Subject: os.Getenv("VAPID_SUBJECT"), Public: os.Getenv("VAPID_PUBLIC_KEY"), Private: os.Getenv("VAPID_PRIVATE_KEY"),
	})
	if err != nil {
		return err
	}
	notify = service.New(store, watcher, urls, fanout, pusher)
	enabled, disabled := delivery.DescribeChannels(fanout, pusher.Enabled())
	slog.InfoContext(ctx, "delivery channels", "enabled", enabled, "disabled", disabled)

	creds, err := mtls.ServerConfig()
	if err != nil {
		return err
	}
	server, healthServer := newServer(creds, notify)
	lis, err := net.Listen("tcp", "0.0.0.0:"+cfg.GRPCPort)
	if err != nil {
		return fmt.Errorf("%w: %w", errBind, err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Notify gRPC service listening on port %d", lis.Addr().(*net.TCPAddr).Port))
	webhooks.Start(background)
	emails.Start(background)

	served := make(chan error, 1)
	go func() { served <- server.Serve(lis) }()
	select {
	case err = <-served:
	case <-ctx.Done():
	}

	grace, cancel := context.WithTimeout(background, stopGrace)
	defer cancel()
	healthServer.Shutdown()
	// Both stop before either is waited for.
	stopping := []<-chan struct{}{webhooks.Stop(), emails.Stop()}
	secret.Stop()
	// Open streams hold the graceful stop, so the flush runs beside it.
	go func() { _ = flushOtel(grace) }()
	telemetry.StopServer(nil, server.GracefulStop, server.Stop, 0, stopGrace)
	for _, stopped := range stopping {
		select {
		case <-stopped:
		case <-grace.Done():
		}
	}
	return err
}

// closeAll gives every closer the same short time.
func closeAll(closers []func(context.Context)) {
	ctx, cancel := context.WithTimeout(context.Background(), closeGrace)
	defer cancel()
	var wg sync.WaitGroup
	for _, c := range closers {
		wg.Go(func() { c(ctx) })
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func newServer(creds credentials.TransportCredentials, notify notifyv1.NotifyServiceServer) (*grpc.Server, *health.Server) {
	server := grpc.NewServer(
		grpc.Creds(creds),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.KeepaliveEnforcementPolicy(keepaliveEnforcement),
		grpc.KeepaliveParams(keepaliveParams),
		grpc.UnaryInterceptor(service.Recover),
	)
	notifyv1.RegisterNotifyServiceServer(server, notify)
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	return server, healthServer
}

func healthcheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mtls.Probe(ctx, "127.0.0.1:"+config.LoadFromEnv().GRPCPort, "xstockstrat-notify"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
