package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"maps"
	"math/big"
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

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/mtls"
	"github.com/xstockstrat/ledger/internal/repository"
	"github.com/xstockstrat/ledger/internal/telemetry"
)

// No t.Parallel() in this package: run reads the process environment and sets slog's default.

type authority struct {
	pem  string
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func mintCA() authority {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "xstockstrat-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	cert, _ := x509.ParseCertificate(der)
	return authority{pem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), cert: cert, key: key}
}

// leaf issues a certificate for one DNS name, usable as a server and as a client.
func (a authority) leaf(name string) (certPEM, keyPEM string) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{name},
	}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, a.cert, &key.PublicKey, a.key)
	keyDER, _ := x509.MarshalECPrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
}

// TestMain mints a throwaway CA and a leaf for SAN xstockstrat-ledger into MTLS_*.
func TestMain(m *testing.M) {
	ca := mintCA()
	certPEM, keyPEM := ca.leaf("xstockstrat-ledger")
	_ = os.Setenv("MTLS_CERT", certPEM)
	_ = os.Setenv("MTLS_KEY", keyPEM)
	_ = os.Setenv("MTLS_CA_CERT", ca.pem)
	os.Exit(m.Run())
}

// freePort returns a local TCP port that nothing listens on.
func freePort(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a port: %v", err)
	}
	defer func() { _ = lis.Close() }()
	_, port, _ := net.SplitHostPort(lis.Addr().String())
	return port
}

// countingListener stands where the database would be and counts the connections it is offered.
func countingListener(t *testing.T) (port string, accepted *atomic.Int32) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	accepted = &atomic.Int32{}
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			_ = conn.Close()
		}
	}()
	_, port, _ = net.SplitHostPort(lis.Addr().String())
	return port, accepted
}

// watchPort reports, when called, whether anything accepted a connection on port since it began.
func watchPort(t *testing.T, port string) (everBound func() bool) {
	t.Helper()
	var bound atomic.Bool
	stop, done := make(chan struct{}), make(chan struct{})
	probe := func() {
		if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 100*time.Millisecond); err == nil {
			bound.Store(true)
			_ = conn.Close()
		}
	}
	go func() {
		defer close(done)
		for {
			probe()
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
		probe()
		return bound.Load()
	}
}

// bootEnv points run at a database and a config service that are both the test's own sockets.
func bootEnv(t *testing.T, sslmode string) (grpcPort string, dbConnections *atomic.Int32) {
	t.Helper()
	dbPort, dbConnections := countingListener(t)
	grpcPort = freePort(t)
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1:"+dbPort+"/x"+sslmode)
	t.Setenv("DATABASE_CA_CERT", "")
	t.Setenv("CONFIG_ENDPOINT", "127.0.0.1:"+freePort(t))
	t.Setenv("GRPC_PORT", grpcPort)
	t.Setenv("APPLICATION_ENV", "staging")
	t.Setenv("OTEL_ENABLED", "")
	return grpcPort, dbConnections
}

func TestRun_TLSDatabaseWithoutACAFailsBeforeAnythingConnects(t *testing.T) {
	for name, sslmode := range map[string]string{"sslmode=require": "?sslmode=require", "no sslmode": ""} {
		t.Run(name, func(t *testing.T) {
			grpcPort, dbConnections := bootEnv(t, sslmode)
			// With the mTLS material missing too, the database rule must still be the one that fails.
			t.Setenv("MTLS_CERT", "")
			everBound := watchPort(t, grpcPort)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := run(ctx)
			if err == nil || !strings.HasPrefix(err.Error(), "db-tls:") || !strings.Contains(err.Error(), "DATABASE_CA_CERT") {
				t.Fatalf("run = %v, want the db-tls DATABASE_CA_CERT error", err)
			}
			if strings.Contains(err.Error(), "mtls") {
				t.Fatalf("run = %v: the mTLS material was read before the database rule", err)
			}
			if n := dbConnections.Load(); n != 0 {
				t.Fatalf("the database address was offered %d connections, want 0", n)
			}
			if everBound() {
				t.Fatal("GRPC_PORT was bound")
			}
		})
	}
}

func TestRun_MissingMTLSMaterialFailsBeforeBinding(t *testing.T) {
	grpcPort, dbConnections := bootEnv(t, "?sslmode=disable")
	t.Setenv("MTLS_CERT", "")
	everBound := watchPort(t, grpcPort)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := run(ctx)
	if err == nil || !strings.Contains(err.Error(), "mtls: MTLS_CERT, MTLS_KEY and MTLS_CA_CERT must all be set") {
		t.Fatalf("run = %v, want the fail-closed mTLS error", err)
	}
	if n := dbConnections.Load(); n != 0 {
		t.Fatalf("the database address was offered %d connections, want 0", n)
	}
	if everBound() {
		t.Fatal("GRPC_PORT was bound")
	}
}

func TestRun_NoConfigSnapshotNeverBindsOrConnects(t *testing.T) {
	grpcPort, dbConnections := bootEnv(t, "?sslmode=disable")
	everBound := watchPort(t, grpcPort)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := run(ctx)
	if err == nil || !strings.Contains(err.Error(), "config snapshot timeout") {
		t.Fatalf("run = %v, want the config snapshot error", err)
	}
	if n := dbConnections.Load(); n != 0 {
		t.Fatalf("the database address was offered %d connections before the snapshot, want 0", n)
	}
	if everBound() {
		t.Fatal("GRPC_PORT was bound without a config snapshot")
	}
}

// @AC-42 @294: an OTel init error is logged and boot carries on to its next gate.
func TestRun_FailedTelemetryInitDoesNotStopBoot(t *testing.T) {
	bootEnv(t, "?sslmode=disable")
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, []byte(mintCA().pem), 0o600); err != nil {
		t.Fatalf("write the CA file: %v", err)
	}
	// A TLS client setting on a plain-http endpoint makes the trace exporter's construction fail.
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:"+freePort(t))
	t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caFile)

	sentinel := noop.NewMeterProvider()
	prevProvider, prevLogger, prevStdout := otel.GetMeterProvider(), slog.Default(), os.Stdout
	otel.SetMeterProvider(sentinel)
	stdout, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatalf("create the stdout file: %v", err)
	}
	os.Stdout = stdout
	t.Cleanup(func() {
		os.Stdout = prevStdout
		_ = stdout.Close()
		slog.SetDefault(prevLogger)
		otel.SetMeterProvider(prevProvider)
	})

	// Nothing answers at CONFIG_ENDPOINT: an ended context makes the config gate fail at once.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = run(ctx)
	os.Stdout = prevStdout

	if err == nil || !strings.Contains(err.Error(), "config snapshot timeout") {
		t.Fatalf("run = %v, want boot to go on to the config gate and fail there", err)
	}
	logged, readErr := os.ReadFile(stdout.Name())
	if readErr != nil {
		t.Fatalf("read the captured stdout: %v", readErr)
	}
	warned := strings.Index(string(logged), "otel init failed")
	if warned < 0 || !strings.Contains(string(logged), "insecure HTTP endpoint cannot use TLS client configuration") {
		t.Fatalf("stdout carries no warning naming the exporter's init error:\n%s", logged)
	}
	if next := strings.Index(string(logged), "Connecting to config service"); next < warned {
		t.Fatalf("no boot step is logged after the init warning:\n%s", logged)
	}
	if otel.GetMeterProvider() != sentinel {
		t.Error("a failed init installed a MeterProvider")
	}
	if _, plain := slog.Default().Handler().(*slog.JSONHandler); !plain {
		t.Errorf("the default log handler after a failed init is %T, want the bare JSON handler", slog.Default().Handler())
	}
	telemetry.SetNotifyListenerUp(true)
	telemetry.RecordNotifyListenerReconnect(ctx)
}

func TestKeepalive_AcceptsIdlePingsAndSetsNoIdleLimit(t *testing.T) {
	if want := (keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}); keepaliveEnforcement != want {
		t.Errorf("keepaliveEnforcement = %+v, want %+v", keepaliveEnforcement, want)
	}
	// Equality on the whole struct pins the idle and age limits at zero.
	if want := (keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}); keepaliveParams != want {
		t.Errorf("keepaliveParams = %+v, want %+v", keepaliveParams, want)
	}
}

func TestServer_ServesHealthOverMTLSAndOnlyTheLedgerService(t *testing.T) {
	port := freePort(t)
	t.Setenv("GRPC_PORT", port)
	creds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatalf("mtls.ServerConfig: %v", err)
	}
	srv, health := newServer(creds, ledgerv1.UnimplementedLedgerServiceServer{})
	lis, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	services := slices.Sorted(maps.Keys(srv.GetServiceInfo()))
	if want := []string{"grpc.health.v1.Health", "xstockstrat.ledger.v1.LedgerService"}; !slices.Equal(services, want) {
		t.Fatalf("registered services = %v, want only %v", services, want)
	}
	if code := healthcheck(); code != 0 {
		t.Fatalf("healthcheck against the serving server = %d, want 0", code)
	}
	health.Shutdown()
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck after the health service shut down = %d, want 1", code)
	}
	srv.Stop()
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck against the stopped server = %d, want 1", code)
	}
}

// The PostgreSQL SSLRequest: length 8, then this code. The server answers 'S' and TLS begins.
const sslRequestCode = 80877103

// tlsDatabaseStub accepts the SSLRequest, serves TLS with the given leaf and counts finished handshakes.
func tlsDatabaseStub(t *testing.T, certPEM, keyPEM string) (port string, handshakes *atomic.Int32) {
	t.Helper()
	leaf, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		t.Fatalf("stub leaf: %v", err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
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
				if _, err := io.ReadFull(conn, request); err != nil || binary.BigEndian.Uint32(request[4:]) != sslRequestCode {
					return
				}
				if _, err := conn.Write([]byte{'S'}); err != nil {
					return
				}
				secured := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{leaf}})
				if secured.Handshake() == nil {
					handshakes.Add(1)
				}
			}()
		}
	}()
	_, port, _ = net.SplitHostPort(lis.Addr().String())
	return port, handshakes
}

func TestDatabasePool_ServerCertMustChainToDatabaseCACert(t *testing.T) {
	configured, other := mintCA(), mintCA()
	certPEM, keyPEM := other.leaf("localhost")
	for _, tc := range []struct {
		name     string
		ca       string
		verified bool
	}{
		{name: "a server cert from another CA is rejected", ca: configured.pem},
		{name: "a server cert from the configured CA completes the handshake", ca: other.pem, verified: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port, handshakes := tlsDatabaseStub(t, certPEM, keyPEM)
			poolCfg, err := dbtls.PoolConfig("postgres://u:p@localhost:"+port+"/x?sslmode=require", tc.ca)
			if err != nil {
				t.Fatalf("dbtls.PoolConfig: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			pool, err := repository.NewPool(ctx, poolCfg)
			if err != nil {
				t.Fatalf("NewPool: %v", err)
			}
			defer pool.Close()

			// The stub is no database: the boot check fails either way, and how it fails is the point.
			_, err = pool.Exec(ctx, "SELECT 1")
			var unknownCA x509.UnknownAuthorityError
			rejected := errors.As(err, &unknownCA)
			if tc.verified {
				if rejected || handshakes.Load() == 0 {
					t.Fatalf("SELECT 1 = %v with %d handshakes, want a finished handshake and no verification error", err, handshakes.Load())
				}
				return
			}
			if !rejected || handshakes.Load() != 0 {
				t.Fatalf("SELECT 1 = %v with %d handshakes, want an unknown-authority error and no handshake", err, handshakes.Load())
			}
		})
	}
}
