package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	_ "google.golang.org/grpc/encoding/gzip" // clients may compress their requests
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/handoff"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/poller"
	"github.com/xstockstrat/ingest/internal/repository"
	"github.com/xstockstrat/ingest/internal/service"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

var (
	// The platform's Go and Node clients ping every 30 s with no open call: the default policy answers
	// that with GOAWAY too_many_pings.
	keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}
	keepaliveParams      = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}
)

// Shutdown budget, within the 10 s a container gets before it is killed: flush, graceful stop,
// background work, pool; telemetry gets what is left of shutdownBudget.
const (
	shutdownBudget  = 9 * time.Second
	flushWait       = 2 * time.Second
	gracefulWait    = 3 * time.Second
	backgroundWait  = 2 * time.Second
	poolCloseWait   = time.Second
	databasePingMax = 60 * time.Second
)

// app is the wired service, between the config snapshot and the listener.
type app struct {
	life     context.Context // ends all background work; done only once the server has stopped
	stopLife context.CancelFunc
	pool     *pgxpool.Pool
	peers    []*grpc.ClientConn
	engine   *backfill.Engine
	poll     *poller.Loop
	webhooks *handoff.Loop
	loops    sync.WaitGroup
	server   *grpc.Server
	health   *health.Server
}

// openDatabase returns a pool that answers, after failing the jobs a previous process left unfinished.
func openDatabase(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := repository.NewPool(ctx, url)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, databasePingMax)
	defer cancel()
	if err = pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	slog.InfoContext(ctx, "database pool established")
	reconciled, err := repository.NewStore(pool).ReconcileInterrupted(ctx)
	if err != nil {
		pool.Close()
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("reconciled %d interrupted backfill job(s)", reconciled))
	return pool, nil
}

// newApp dials the peers and builds the server; it owns pool from here on. Nothing runs until start.
func newApp(cfg *config.Config, watcher *config.Watcher, pool *pgxpool.Pool) (*app, error) {
	a := &app{pool: pool}
	a.life, a.stopLife = context.WithCancel(context.Background())
	marketdata, err := a.dial(cfg.MarketdataEndpoint, "xstockstrat-marketdata")
	if err != nil {
		return nil, err
	}
	ledgerConn, err := a.dial(cfg.LedgerEndpoint, "xstockstrat-ledger")
	if err != nil {
		return nil, err
	}
	notifyConn, err := a.dial(cfg.NotifyEndpoint, "xstockstrat-notify")
	if err != nil {
		return nil, err
	}
	creds, err := mtls.ServerConfig()
	if err != nil {
		return nil, err
	}

	store := repository.NewStore(pool)
	ledger, notify := ledgerv1.NewLedgerServiceClient(ledgerConn), notifyv1.NewNotifyServiceClient(notifyConn)
	ingester := &signals.Ingester{Store: store, Ledger: ledger, WindowHours: watcher.DedupWindowHours}
	a.webhooks = handoff.NewLoop(store, notify, watcher.WebhookSweepInterval)
	a.engine = backfill.NewEngine(a.life, store, marketdatav1.NewMarketDataServiceClient(marketdata), ledger, notify, watcher, a.webhooks.Wake)
	a.poll = &poller.Loop{Store: store, Settings: watcher, Fetcher: poller.MCPClient{}, Ingester: ingester}

	a.server = grpc.NewServer(
		grpc.Creds(creds),
		service.Interceptors,
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.KeepaliveEnforcementPolicy(keepaliveEnforcement),
		grpc.KeepaliveParams(keepaliveParams),
		grpc.WaitForHandlers(true),
	)
	ingestv1.RegisterIngestServiceServer(a.server, &service.Service{
		Store:        store,
		Engine:       a.engine,
		Ingester:     ingester,
		Ledger:       ledger,
		Notify:       notify,
		MaxRangeDays: watcher.SelfServeMaxRangeDays,
	})
	a.health = health.NewServer()
	healthpb.RegisterHealthServer(a.server, a.health)
	reflection.Register(a.server)
	return a, nil
}

// dial connects lazily. It sets no client keepalive: marketdata answers idle pings with GOAWAY.
func (a *app) dial(endpoint, peer string) (*grpc.ClientConn, error) {
	creds, err := mtls.ClientConfig(peer)
	if err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient(endpoint,
		grpc.WithTransportCredentials(creds),
		grpc.WithChainUnaryInterceptor(middleware.UnaryClientInterceptor),
		telemetry.ClientStatsHandler(),
	)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", peer, err)
	}
	a.peers = append(a.peers, conn)
	return conn, nil
}

// start resumes unfinished jobs, then starts the loops: a resumed job must be RUNNING again before the
// first hand-off cycle can select it.
func (a *app) start() error {
	resumed, err := a.engine.Resume(a.life)
	if err != nil {
		return err
	}
	slog.InfoContext(a.life, fmt.Sprintf("resumed %d backfill job(s) with incomplete chunks", resumed))
	a.loops.Go(func() { a.poll.Run(a.life) })
	slog.InfoContext(a.life, "started mcp_client query loop")
	a.loops.Go(func() { a.webhooks.Run(a.life) })
	slog.InfoContext(a.life, "started webhook hand-off loop")
	return nil
}

// stop ends requests first and background work second, so a request accepted late still finds a live
// engine. Unfinished jobs keep their RUNNING rows: the next boot resumes them.
func (a *app) stop(forceFlush func(context.Context) error) {
	a.health.Shutdown()
	telemetry.StopServer(forceFlush, a.server.GracefulStop, a.server.Stop, flushWait, gracefulWait)
	a.stopLife()
	waitAtMost(backgroundWait, func() {
		a.engine.Wait()
		a.loops.Wait()
	})
	for _, conn := range a.peers {
		_ = conn.Close()
	}
	waitAtMost(poolCloseWait, a.pool.Close)
}

func waitAtMost(d time.Duration, fn func()) {
	done := make(chan struct{})
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}
