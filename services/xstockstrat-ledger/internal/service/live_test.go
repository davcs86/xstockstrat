package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/mtls"
)

// The live checks read MTLS_* from the shell: this package must not gain a TestMain that replaces them.

const (
	liveIdle         = 180 * time.Second
	liveExportBudget = time.Second
)

// liveConn dials the running ledger named by LEDGER_LIVE_ENDPOINT (host:port); unset skips the test.
func liveConn(t *testing.T, opts ...grpc.DialOption) *grpc.ClientConn {
	t.Helper()
	endpoint := os.Getenv("LEDGER_LIVE_ENDPOINT")
	if endpoint == "" {
		t.Skip("LEDGER_LIVE_ENDPOINT unset; skipping live check")
	}
	creds, err := mtls.ClientConfig("xstockstrat-ledger")
	if err != nil {
		t.Fatalf("mtls.ClientConfig: %v", err)
	}
	conn, err := grpc.NewClient(endpoint, append([]grpc.DialOption{grpc.WithTransportCredentials(creds)}, opts...)...)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestLive_KeepaliveIdlePings(t *testing.T) {
	conn := liveConn(t, grpc.WithKeepaliveParams(keepalive.ClientParameters{
		Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true,
	}))
	health := healthpb.NewHealthClient(conn)
	mustServe := func() {
		t.Helper()
		resp, err := health.Check(testContext(t), &healthpb.HealthCheckRequest{})
		if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
			t.Fatalf("Health/Check = %v, %v, want SERVING", resp.GetStatus(), err)
		}
	}

	mustServe()
	if state := conn.GetState(); state != connectivity.Ready {
		t.Fatalf("connection is %s after an answered call, want READY", state)
	}
	idle, cancel := context.WithTimeout(context.Background(), liveIdle)
	defer cancel()
	if conn.WaitForStateChange(idle, connectivity.Ready) {
		t.Fatalf("connection left READY for %s while pinging every 30 s with no stream", conn.GetState())
	}
	mustServe()
}

func TestLive_TwoDatabaseConnections(t *testing.T) {
	conn := liveConn(t)
	appName, url := os.Getenv("LEDGER_LIVE_APP_NAME"), os.Getenv("LEDGER_DB_TEST_URL")
	if appName == "" || url == "" {
		t.Fatal("LEDGER_LIVE_APP_NAME and LEDGER_DB_TEST_URL must be set with LEDGER_LIVE_ENDPOINT")
	}
	connCfg, err := dbtls.ConnConfig(url, "")
	if err != nil {
		t.Fatalf("dbtls.ConnConfig: %v", err)
	}
	db, err := pgx.ConnectConfig(testContext(t), connCfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	held := func() int {
		t.Helper()
		var n int
		err := db.QueryRow(testContext(t), `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, appName).Scan(&n)
		if err != nil {
			t.Fatalf("count connections: %v", err)
		}
		return n
	}

	if n := held(); n != 2 {
		t.Fatalf("idle service holds %d database connections, want 2 (1 pooled, 1 listener)", n)
	}

	client := ledgerv1.NewLedgerServiceClient(conn)
	ctx := testContext(t)
	streamKey := "live:" + uuid.NewString()[:13]
	stream, err := client.StreamEvents(ctx, &ledgerv1.StreamEventsRequest{StreamKey: streamKey})
	if err != nil {
		t.Fatalf("StreamEvents: %v", err)
	}
	appended, err := client.AppendEvent(ctx, appendRequest(func(r *ledgerv1.AppendEventRequest) { r.StreamKey = streamKey }))
	if err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	if got := receive(t, stream, 1)[0].GetEventId(); got != appended.GetEventId() {
		t.Fatalf("the stream delivered event %s, want the appended %s", got, appended.GetEventId())
	}

	if n := held(); n != 2 {
		t.Fatalf("service with a live stream holds %d database connections, want 2", n)
	}
}

func TestLive_ExportWindowStatus(t *testing.T) {
	client := ledgerv1.NewLedgerServiceClient(liveConn(t))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	started := time.Now()
	_, err := export(asUser(ctx, "live-"+uuid.NewString()), client, &ledgerv1.ExportEventsRequest{})
	elapsed := time.Since(started)

	assertStatus(t, err, codes.InvalidArgument, "window exceeds ledger.export.max_window_days")
	if elapsed >= liveExportBudget {
		t.Fatalf("the status arrived after %s, want under %s", elapsed, liveExportBudget)
	}
}
