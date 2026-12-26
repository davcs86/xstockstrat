package main

import (
	"context"
	"crypto/tls"
	"encoding/binary"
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

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/dbtls"
	"github.com/xstockstrat/identity/internal/mtls"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/service"
	"github.com/xstockstrat/identity/internal/telemetry"
	"github.com/xstockstrat/identity/internal/testdata"
)

// No t.Parallel() in this package: run reads the process environment and sets slog's default.

// listen accepts connections on a free local port until the test ends.
func listen(t *testing.T, serve func(net.Conn)) (port string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				serve(conn)
			}()
		}
	}()
	_, port, _ = net.SplitHostPort(lis.Addr().String())
	return port
}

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

// watch polls until the returned function is called, which reports whether sample ever held.
func watch(sample func() bool) (ever func() bool) {
	var held atomic.Bool
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			if sample() {
				held.Store(true)
			}
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	return func() bool {
		close(stop)
		<-done
		return held.Load() || sample()
	}
}

type boot struct {
	grpcPort      string
	dbConnections atomic.Int32
}

func (b *boot) bound() bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+b.grpcPort, 100*time.Millisecond)
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}

// bootEnv is a complete environment whose database only counts connections and whose config service
// is a closed port. JWT_SECRET is missing throughout: that must never stop a boot.
func bootEnv(t *testing.T, sslmode string) *boot {
	t.Helper()
	b := &boot{grpcPort: freePort(t)}
	testdata.NewCA().UseAs(t, "xstockstrat-identity")
	for name, value := range map[string]string{
		"DATABASE_URL":     "postgres://u:p@127.0.0.1:" + listen(t, func(net.Conn) { b.dbConnections.Add(1) }) + "/x" + sslmode,
		"DATABASE_CA_CERT": "", "CONFIG_ENDPOINT": "127.0.0.1:" + freePort(t), "GRPC_PORT": b.grpcPort,
		"APPLICATION_ENV": "staging", "OTEL_ENABLED": "", "JWT_SECRET": "",
	} {
		t.Setenv(name, value)
	}
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	return b
}

func TestRun_TLSDatabaseWithoutACAFailsBeforeAnythingConnects(t *testing.T) {
	for name, sslmode := range map[string]string{"sslmode=require": "?sslmode=require", "no sslmode": ""} {
		t.Run(name, func(t *testing.T) {
			b := bootEnv(t, sslmode)
			// With the mTLS material missing too, the database rule must still be the one that fails.
			t.Setenv("MTLS_CERT", "")
			everBound := watch(b.bound)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := run(ctx); err == nil || !strings.HasPrefix(err.Error(), "db-tls:") || !strings.Contains(err.Error(), "DATABASE_CA_CERT") {
				t.Errorf("run = %v, want the db-tls DATABASE_CA_CERT error", err)
			}
			if n := b.dbConnections.Load(); n != 0 || everBound() {
				t.Errorf("%d database connections, want 0 and GRPC_PORT never bound", n)
			}
		})
	}
}

func TestRun_StopsBeforeBindingAndConnecting(t *testing.T) {
	for name, tc := range map[string]struct {
		mtlsCert *string
		want     string
	}{
		"no mTLS material":   {new(string), "mtls: MTLS_CERT, MTLS_KEY and MTLS_CA_CERT must all be set"},
		"no config snapshot": {nil, "config snapshot timeout"},
	} {
		t.Run(name, func(t *testing.T) {
			b := bootEnv(t, "?sslmode=disable")
			everHealthy := watch(func() bool { return b.bound() || healthcheck() == 0 })
			if tc.mtlsCert != nil {
				t.Setenv("MTLS_CERT", *tc.mtlsCert)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := run(ctx); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("run = %v, want %q", err, tc.want)
			}
			if n := b.dbConnections.Load(); n != 0 || everHealthy() {
				t.Errorf("%d database connections, want 0 and the service never bound or healthy", n)
			}
		})
	}
}

// @AC-42 @294: an OTel init error is logged and boot carries on to its next gate.
func TestRun_FailedTelemetryInitDoesNotStopBoot(t *testing.T) {
	bootEnv(t, "?sslmode=disable")
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, []byte(testdata.NewCA().PEM), 0o600); err != nil {
		t.Fatal(err)
	}
	// A TLS client setting on a plain-http endpoint makes the trace exporter's construction fail.
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:"+freePort(t))
	t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caFile)

	sentinel := noop.NewMeterProvider()
	previousProvider, previousStdout := otel.GetMeterProvider(), os.Stdout
	otel.SetMeterProvider(sentinel)
	stdout, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = stdout
	t.Cleanup(func() {
		os.Stdout = previousStdout
		_ = stdout.Close()
		otel.SetMeterProvider(previousProvider)
	})

	// Nothing answers at CONFIG_ENDPOINT: an ended context makes the config gate fail at once.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = run(ctx)
	os.Stdout = previousStdout
	if err == nil || !strings.Contains(err.Error(), "config snapshot timeout") {
		t.Fatalf("run = %v, want boot to go on to the config gate and fail there", err)
	}
	logged, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	warned := strings.Index(string(logged), "otel init failed")
	if warned < 0 || strings.Index(string(logged), "Connecting to config service") < warned {
		t.Fatalf("want the init warning, then the next boot step:\n%s", logged)
	}
	if otel.GetMeterProvider() != sentinel {
		t.Error("a failed init installed a MeterProvider")
	}
	if _, plain := slog.Default().Handler().(*slog.JSONHandler); !plain {
		t.Errorf("the log handler after a failed init is %T, want the bare JSON handler", slog.Default().Handler())
	}
	telemetry.RecordLoginFailure(ctx, "bad_password")
}

func TestServer_ServesHealthOverMTLSAndOnlyTheIdentityService(t *testing.T) {
	testdata.NewCA().UseAs(t, "xstockstrat-identity")
	creds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	server, health := service.NewGRPCServer(creds, identityv1.UnimplementedIdentityServiceServer{})
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(lis.Addr().String())
	t.Setenv("GRPC_PORT", port)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	services := slices.Sorted(maps.Keys(server.GetServiceInfo()))
	if want := []string{"grpc.health.v1.Health", "xstockstrat.identity.v1.IdentityService"}; !slices.Equal(services, want) {
		t.Fatalf("registered services = %v, want only %v", services, want)
	}
	if code := healthcheck(); code != 0 {
		t.Fatalf("healthcheck against the serving server = %d, want 0", code)
	}
	health.Shutdown()
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck after the health service shut down = %d, want 1", code)
	}
	server.Stop()
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck against the stopped server = %d, want 1", code)
	}
}

// The PostgreSQL SSLRequest: length 8, then this code. The server answers 'S' and TLS begins.
const sslRequestCode = 80877103

func TestDatabasePool_ServerCertMustChainToDatabaseCACert(t *testing.T) {
	configured, other := testdata.NewCA(), testdata.NewCA()
	leaf, err := tls.X509KeyPair(func() (cert, key []byte) {
		c, k := other.Leaf("localhost")
		return []byte(c), []byte(k)
	}())
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		ca       string
		verified bool
	}{
		"a server cert from another CA is rejected":                    {configured.PEM, false},
		"a server cert from the configured CA completes the handshake": {other.PEM, true},
	} {
		t.Run(name, func(t *testing.T) {
			var handshakes atomic.Int32
			port := listen(t, func(conn net.Conn) {
				request := make([]byte, 8)
				if _, err := io.ReadFull(conn, request); err != nil || binary.BigEndian.Uint32(request[4:]) != sslRequestCode {
					return
				}
				if _, err := conn.Write([]byte{'S'}); err == nil && tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{leaf}, MinVersion: tls.VersionTLS12}).Handshake() == nil {
					handshakes.Add(1)
				}
			})
			cfg, err := dbtls.PoolConfig("postgres://u:p@localhost:"+port+"/x?sslmode=require", tc.ca)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			pool, err := repository.NewPool(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			// The stub is no database: the boot check fails either way, and how it fails is the point.
			_, err = pool.Exec(ctx, "SELECT 1")
			if err == nil || strings.Contains(err.Error(), "certificate signed by unknown authority") == tc.verified {
				t.Errorf("SELECT 1 = %v, want a verification error: %t", err, !tc.verified)
			}
			if (handshakes.Load() > 0) != tc.verified {
				t.Errorf("%d finished handshakes, want any: %t", handshakes.Load(), tc.verified)
			}
		})
	}
}
