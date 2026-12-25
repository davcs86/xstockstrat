package service

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/caller"
	"github.com/xstockstrat/identity/internal/dbtls"
	"github.com/xstockstrat/identity/internal/mtls"
)

// The live checks read MTLS_* from the shell: this package must not gain a TestMain that replaces them.

const (
	liveIdle    = 180 * time.Second
	liveLoad    = 5 * time.Second
	liveCallers = 16
)

// liveConn dials the running identity named by IDENTITY_LIVE_ENDPOINT (host:port); unset skips the test.
func liveConn(t *testing.T, opts ...grpc.DialOption) *grpc.ClientConn {
	t.Helper()
	endpoint := os.Getenv("IDENTITY_LIVE_ENDPOINT")
	if endpoint == "" {
		t.Skip("IDENTITY_LIVE_ENDPOINT unset; skipping live check")
	}
	creds, err := mtls.ClientConfig("xstockstrat-identity")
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

func liveContext(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func TestLive_KeepaliveIdlePings(t *testing.T) {
	conn := liveConn(t, grpc.WithKeepaliveParams(keepalive.ClientParameters{
		Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true,
	}))
	client := healthpb.NewHealthClient(conn)
	mustServe := func() {
		t.Helper()
		resp, err := client.Check(liveContext(t, 10*time.Second), &healthpb.HealthCheckRequest{})
		if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
			t.Fatalf("Health/Check = %v, %v, want SERVING", resp.GetStatus(), err)
		}
	}

	mustServe()
	if state := conn.GetState(); state != connectivity.Ready {
		t.Fatalf("connection is %s after an answered call, want READY", state)
	}
	if conn.WaitForStateChange(liveContext(t, liveIdle), connectivity.Ready) {
		t.Fatalf("connection left READY for %s while pinging every 30 s with no stream", conn.GetState())
	}
	mustServe()
}

func TestLive_AtMostTwoDatabaseConnections(t *testing.T) {
	conn := liveConn(t)
	appName, url := os.Getenv("IDENTITY_LIVE_APP_NAME"), os.Getenv("IDENTITY_DB_TEST_URL")
	if appName == "" || url == "" {
		t.Fatal("IDENTITY_LIVE_APP_NAME and IDENTITY_DB_TEST_URL must be set with IDENTITY_LIVE_ENDPOINT")
	}
	connCfg, err := dbtls.ConnConfig(url, "")
	if err != nil {
		t.Fatalf("dbtls.ConnConfig: %v", err)
	}
	ctx := liveContext(t, 30*time.Second)
	db, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })

	client := identityv1.NewIdentityServiceClient(conn)
	admin := metadata.AppendToOutgoingContext(ctx, caller.HeaderUserID, "live-check", caller.HeaderAccessScope, "4")
	stop := time.Now().Add(liveLoad)
	var callers sync.WaitGroup
	for range liveCallers {
		callers.Go(func() {
			for time.Now().Before(stop) {
				if _, err := client.ListUsers(admin, &identityv1.ListUsersRequest{}); err != nil {
					t.Errorf("ListUsers: %v", err)
					return
				}
			}
		})
	}
	most := 0
	for time.Now().Before(stop) {
		var held int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, appName).Scan(&held); err != nil {
			t.Errorf("count connections: %v", err)
			break
		}
		most = max(most, held)
		time.Sleep(20 * time.Millisecond)
	}
	callers.Wait()
	// 0 would mean the application name does not match the service under test.
	if most < 1 || most > 2 {
		t.Fatalf("the service held up to %d database connections under load, want 1 or 2", most)
	}
}

func TestLive_ValidateTokenStatuses(t *testing.T) {
	client := identityv1.NewIdentityServiceClient(liveConn(t))
	for token, want := range map[string]struct {
		code    codes.Code
		message string
	}{
		"":            {codes.InvalidArgument, "token required"},
		"not-a-token": {codes.Unauthenticated, "invalid or expired token"},
	} {
		_, err := client.ValidateToken(liveContext(t, 10*time.Second), &identityv1.ValidateTokenRequest{Token: token})
		wantStatus(t, err, int(want.code), want.message)
	}
}
