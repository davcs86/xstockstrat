package service

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/dbtls"
	"github.com/xstockstrat/config/internal/mtls"
	"github.com/xstockstrat/config/internal/value"
)

const (
	liveIdle  = 180 * time.Second
	liveWatch = 30 * time.Second
)

// liveConn dials the running service named by CONFIG_LIVE_ENDPOINT (host:port); unset skips the test.
func liveConn(t *testing.T, opts ...grpc.DialOption) *grpc.ClientConn {
	t.Helper()
	endpoint := os.Getenv("CONFIG_LIVE_ENDPOINT")
	if endpoint == "" {
		t.Skip("CONFIG_LIVE_ENDPOINT unset; skipping live check")
	}
	creds, err := mtls.ClientConfig(serverName)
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

func liveVar(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Fatalf("%s must be set with CONFIG_LIVE_ENDPOINT", name)
	}
	return v
}

func TestLive_KeepaliveIdlePings(t *testing.T) { // AC-22
	conn := liveConn(t, grpc.WithKeepaliveParams(keepalive.ClientParameters{
		Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true,
	}))
	mustServe := func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), guard)
		defer cancel()
		resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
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

func TestLive_TwoDatabaseConnections(t *testing.T) { // AC-21
	client := configv1.NewConfigServiceClient(liveConn(t))
	appName := liveVar(t, "CONFIG_LIVE_APP_NAME")
	connCfg, err := dbtls.ConnConfig(liveVar(t, "CONFIG_DB_TEST_URL"), "")
	if err != nil {
		t.Fatalf("dbtls.ConnConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveWatch+2*guard)
	defer cancel()
	db, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })

	for _, userID := range []string{"", "live-a", "live-b"} {
		stream, err := client.WatchConfig(ctx, &configv1.WatchConfigRequest{Namespace: "platform", Environment: staging, UserId: userID})
		if err != nil {
			t.Fatalf("WatchConfig: %v", err)
		}
		if _, err := stream.Recv(); err != nil {
			t.Fatalf("first message for user %q: %v", userID, err)
		}
	}
	for end := time.Now().Add(liveWatch); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, appName).Scan(&n); err != nil {
			t.Fatalf("count connections: %v", err)
		}
		if n < 1 || n > 2 {
			t.Fatalf("the service holds %d database connections, want the listener and at most one more", n)
		}
	}
}

// TestLive_VersionsMatch compares against versions another process served from the same database:
// CONFIG_LIVE_VERSIONS names a JSON object of "namespace/environment" to version.
func TestLive_VersionsMatch(t *testing.T) { // AC-25
	client := configv1.NewConfigServiceClient(liveConn(t))
	raw, err := os.ReadFile(liveVar(t, "CONFIG_LIVE_VERSIONS"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		t.Fatal("no versions to compare")
	}
	for scope, version := range want {
		namespace, environment, _ := strings.Cut(scope, "/")
		ctx, cancel := context.WithTimeout(context.Background(), guard)
		got, err := client.GetConfig(ctx, &configv1.GetConfigRequest{Namespace: namespace, Environment: value.EnvironmentEnum(environment)})
		cancel()
		if err != nil {
			t.Errorf("GetConfig %s: %v", scope, err)
		} else if got.GetVersion() != version {
			t.Errorf("%s has version %s, want %s", scope, got.GetVersion(), version)
		}
	}
	t.Logf("%d scopes compared", len(want))
}
