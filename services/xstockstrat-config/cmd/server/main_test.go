package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	"google.golang.org/grpc/keepalive"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/dbtls"
	"github.com/xstockstrat/config/internal/mtls"
	"github.com/xstockstrat/config/internal/repository"
	"github.com/xstockstrat/config/internal/telemetry"
	"github.com/xstockstrat/config/internal/testdata"
)

// No t.Parallel() in this package: run reads the process environment and sets slog's default.

const bootLimit = 5 * time.Second

// freePort returns a local TCP port that nothing listens on.
func freePort(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lis.Close() }()
	_, port, _ := net.SplitHostPort(lis.Addr().String())
	return port
}

func reachable(port string) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 100*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// firstPacketStub stands where the database would be: it counts connections and keeps the code of
// each one's first packet.
func firstPacketStub(t *testing.T) (port string, connections *atomic.Int32, firstCode chan uint32) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	connections, firstCode = &atomic.Int32{}, make(chan uint32, 10)
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			header := make([]byte, 8)
			if _, err := io.ReadFull(conn, header); err == nil {
				select {
				case firstCode <- binary.BigEndian.Uint32(header[4:]):
				default:
				}
			}
			_ = conn.Close()
		}
	}()
	_, port, _ = net.SplitHostPort(lis.Addr().String())
	return port, connections, firstCode
}

// bootEnv is a complete environment, with the test's own socket as the database.
func bootEnv(t *testing.T, databaseURL string) (grpcPort string) {
	t.Helper()
	ca := testdata.NewCA(t)
	certPEM, keyPEM := ca.LeafPEM(t, "xstockstrat-config")
	grpcPort = freePort(t)
	for name, v := range map[string]string{
		"DATABASE_URL": databaseURL, "DATABASE_CA_CERT": "", "GRPC_PORT": grpcPort, "OTEL_ENABLED": "", "DB_POOL_MAX": "",
		"MTLS_CERT": string(certPEM), "MTLS_KEY": string(keyPEM), "MTLS_CA_CERT": string(ca.PEM),
		"CONFIG_SECRETS_ENCRYPTION_KEY": testdata.MasterKey,
	} {
		t.Setenv(name, v)
	}
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	return grpcPort
}

func TestRun_RefusesToBootBeforeAnyConnection(t *testing.T) { // AC-20
	for _, tc := range []struct {
		name, sslmode, key, want string
	}{
		{"TLS without a CA", "?sslmode=require", testdata.MasterKey, "DATABASE_CA_CERT is required"},
		{"no sslmode and no CA", "", testdata.MasterKey, "DATABASE_CA_CERT is required"},
		{"the database rule comes before the key", "", "", "DATABASE_CA_CERT is required"},
		{"no master key", "?sslmode=disable", "", "CONFIG_SECRETS_ENCRYPTION_KEY is required"},
		{"a short master key", "?sslmode=disable", testdata.MasterKey[:62], "CONFIG_SECRETS_ENCRYPTION_KEY must decode to 32 bytes (got 31)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dbPort, connections, _ := firstPacketStub(t)
			grpcPort := bootEnv(t, "postgres://u:p@127.0.0.1:"+dbPort+"/x"+tc.sslmode)
			t.Setenv("CONFIG_SECRETS_ENCRYPTION_KEY", tc.key)
			ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
			defer cancel()
			if err := run(ctx); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("run = %v, want %q", err, tc.want)
			}
			if n := connections.Load(); n != 0 || reachable(grpcPort) {
				t.Errorf("%d database connections, port bound: %v", n, reachable(grpcPort))
			}
		})
	}
}

func TestRun_ADatabaseThatDoesNotAnswerIsFatal(t *testing.T) {
	const startupV3 = 196608
	dbPort, _, firstCode := firstPacketStub(t)
	grpcPort := bootEnv(t, "postgres://u:p@127.0.0.1:"+dbPort+"/x?sslmode=disable")
	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()
	if err := run(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("run = %v", err)
	}
	if code := <-firstCode; code != startupV3 {
		t.Errorf("the first packet is %d, want a StartupMessage: sslmode=disable must not ask for TLS", code)
	}
	if reachable(grpcPort) {
		t.Error("the port was bound")
	}
}

// @AC-42 @294: an OTel init error is logged and boot carries on.
func TestRun_FailedTelemetryInitDoesNotStopBoot(t *testing.T) {
	dbPort, connections, _ := firstPacketStub(t)
	bootEnv(t, "postgres://u:p@127.0.0.1:"+dbPort+"/x?sslmode=disable")
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, testdata.NewCA(t).PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	// A TLS client setting on a plain-http endpoint makes the exporter's construction fail.
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:"+freePort(t))
	t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caFile)

	sentinel, provider, stdout := noop.NewMeterProvider(), otel.GetMeterProvider(), os.Stdout
	otel.SetMeterProvider(sentinel)
	captured, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = captured
	t.Cleanup(func() {
		os.Stdout = stdout
		_ = captured.Close()
		otel.SetMeterProvider(provider)
	})
	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()
	err = run(ctx)
	os.Stdout = stdout
	if err == nil || connections.Load() == 0 {
		t.Errorf("run = %v after %d database connections: boot did not go on", err, connections.Load())
	}
	logged, err := os.ReadFile(captured.Name())
	if err != nil {
		t.Fatal(err)
	}
	if warned := bytes.Index(logged, []byte("otel init failed")); warned < 0 || bytes.Index(logged, []byte("CONFIG_SECRETS_ENCRYPTION_KEY validated")) < warned {
		t.Errorf("stdout:\n%s", logged)
	}
	if otel.GetMeterProvider() != sentinel {
		t.Error("a failed init installed a MeterProvider")
	}
	telemetry.SetListenerUp(true)
}

func TestKeepalive_AcceptsIdlePingsAndSetsNoIdleLimit(t *testing.T) { // AC-22
	if want := (keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}); keepaliveEnforcement != want {
		t.Errorf("keepaliveEnforcement = %+v, want %+v", keepaliveEnforcement, want)
	}
	// Equality on the whole struct pins the idle and age limits at zero.
	if want := (keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}); keepaliveParams != want {
		t.Errorf("keepaliveParams = %+v, want %+v", keepaliveParams, want)
	}
}

func TestServer_ServesHealthAndOnlyTheConfigService(t *testing.T) { // AC-22
	port := bootEnv(t, "")
	creds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	srv, health := newServer(creds, configv1.UnimplementedConfigServiceServer{})
	lis, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	services := slices.Sorted(maps.Keys(srv.GetServiceInfo()))
	if want := []string{"grpc.health.v1.Health", "xstockstrat.config.v1.ConfigService"}; !slices.Equal(services, want) {
		t.Errorf("registered services %v, want only %v", services, want)
	}
	if code := healthcheck(); code != 0 {
		t.Errorf("healthcheck while serving = %d", code)
	}
	health.Shutdown()
	if code := healthcheck(); code != 1 {
		t.Errorf("healthcheck after the health service shut down = %d", code)
	}
	srv.Stop()
	if code := healthcheck(); code != 1 {
		t.Errorf("healthcheck after the stop = %d", code)
	}
}

func TestGRPCPortDefault(t *testing.T) {
	t.Setenv("GRPC_PORT", "")
	if got := grpcPort(); got != "50060" {
		t.Errorf("port %q", got)
	}
}

// tlsDatabaseStub accepts the SSLRequest, serves TLS with the given leaf and counts finished handshakes.
func tlsDatabaseStub(t *testing.T, certPEM, keyPEM []byte) (port string, handshakes *atomic.Int32) {
	t.Helper()
	const sslRequest = 80877103
	leaf, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	handshakes = &atomic.Int32{}
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				request := make([]byte, 8)
				if _, err := io.ReadFull(conn, request); err != nil || binary.BigEndian.Uint32(request[4:]) != sslRequest {
					return
				}
				if _, err := conn.Write([]byte{'S'}); err != nil {
					return
				}
				if tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{leaf}}).Handshake() == nil {
					handshakes.Add(1)
				}
			}()
		}
	}()
	_, port, _ = net.SplitHostPort(lis.Addr().String())
	return port, handshakes
}

func TestDatabaseServerCertMustChainToDatabaseCACert(t *testing.T) {
	configured, other := testdata.NewCA(t), testdata.NewCA(t)
	certPEM, keyPEM := other.LeafPEM(t, "localhost")
	for name, tc := range map[string]struct {
		ca       []byte
		verified bool
	}{
		"another CA is rejected":                    {configured.PEM, false},
		"the configured CA completes the handshake": {other.PEM, true},
	} {
		t.Run(name, func(t *testing.T) {
			port, handshakes := tlsDatabaseStub(t, certPEM, keyPEM)
			cfg, err := dbtls.PoolConfig("postgres://u:p@localhost:"+port+"/x?sslmode=require", string(tc.ca))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
			defer cancel()
			pool, err := repository.NewPool(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			// The stub is no database: the boot check fails either way, and how it fails is the point.
			_, err = pool.Exec(ctx, "SELECT 1")
			var unknownCA x509.UnknownAuthorityError
			if rejected := errors.As(err, &unknownCA); rejected == tc.verified || (handshakes.Load() > 0) != tc.verified {
				t.Errorf("SELECT 1 = %v with %d handshakes", err, handshakes.Load())
			}
		})
	}
}
