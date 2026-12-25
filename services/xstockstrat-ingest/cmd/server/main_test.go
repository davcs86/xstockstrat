package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"golang.org/x/net/http2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/encoding/gzip"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	reflectionv1 "google.golang.org/grpc/reflection/grpc_reflection_v1"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/repository"
)

// database stands where PostgreSQL would be, refuses every session and counts them.
func database(t *testing.T) (connections *atomic.Int32) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	connections = &atomic.Int32{}
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			// Watchers of earlier tests redial their old ports, one of which may be this one: those speak
			// TLS, while a PostgreSQL startup packet begins with the zero byte of its length.
			first := make([]byte, 1)
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			if _, err := io.ReadFull(conn, first); err == nil && first[0] == 0 {
				connections.Add(1)
			}
			_ = conn.Close()
		}
	}()
	t.Setenv("DATABASE_URL", "postgres://u:p@"+lis.Addr().String()+"/x?sslmode=disable")
	return connections
}

// neverBound runs fn and fails the test when port accepts a connection meanwhile.
func neverBound(t *testing.T, port string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	for {
		if bound(port) {
			t.Errorf("GRPC_PORT was bound")
		}
		select {
		case <-done:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// AC-15: each boot gate ends the process before the port is bound, and before any later gate is tried.
func TestRunStopsAtEachBootGate(t *testing.T) {
	for name, tc := range map[string]struct {
		breakIt func(t *testing.T)
		want    string
		queried bool
	}{
		"no DATABASE_URL":    {func(t *testing.T) { t.Setenv("DATABASE_URL", "") }, "DATABASE_URL environment variable is required but not set", false},
		"no mTLS material":   {func(t *testing.T) { t.Setenv("MTLS_CERT", "") }, "MTLS_CERT, MTLS_KEY and MTLS_CA_CERT must all be set", false},
		"no config snapshot": {func(t *testing.T) { t.Setenv("CONFIG_ENDPOINT", "127.0.0.1:"+freePort(t)) }, "config snapshot timeout", false},
		"no database":        {func(*testing.T) {}, "failed to connect", true},
	} {
		t.Run(name, func(t *testing.T) {
			newPlatform(t)
			connections := database(t)
			tc.breakIt(t)
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			neverBound(t, os.Getenv("GRPC_PORT"), func() {
				if err := run(ctx); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("run = %v, want %q", err, tc.want)
				}
			})
			if queried := connections.Load() > 0; queried != tc.queried {
				t.Errorf("the database was reached: %t, want %t", queried, tc.queried)
			}
		})
	}
}

func TestRunGoesOnWithoutTelemetryWhenItsInitFails(t *testing.T) {
	newPlatform(t)
	database(t)
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, []byte(os.Getenv("MTLS_CA_CERT")), 0o600); err != nil {
		t.Fatal(err)
	}
	// A TLS client setting on a plain-http endpoint makes the trace exporter's construction fail.
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caFile)
	provider := otel.GetMeterProvider()
	lines := captureStdout(t, func() {
		if err := run(t.Context()); err == nil || !strings.Contains(err.Error(), "failed to connect") {
			t.Errorf("run = %v, want boot to reach the database", err)
		}
	})
	if !strings.Contains(lines, "OTel init failed — continuing without tracing: ") || !strings.Contains(lines, "config snapshot received") {
		t.Errorf("stdout = %s, want the warning and then the next boot step", lines)
	}
	if otel.GetMeterProvider() != provider {
		t.Error("a failed init installed a MeterProvider")
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	stdout, logger := os.Stdout, slog.Default()
	os.Stdout = file
	defer func() {
		os.Stdout = stdout
		slog.SetDefault(logger)
	}()
	fn()
	out, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// serveApp serves a wired app whose database is never asked for anything.
func serveApp(t *testing.T) (*app, *grpc.ClientConn) {
	t.Helper()
	newPlatform(t)
	pool, err := repository.NewPool(t.Context(), "postgres://u:p@127.0.0.1:1/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(config.LoadFromEnv(), config.MustSnapshotWatcher("ingest", nil), pool)
	if err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("GRPC_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = a.server.Serve(lis) }()
	t.Cleanup(func() { a.stop(nil) })
	creds, err := mtls.ClientConfig("xstockstrat-ingest")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(creds))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return a, conn
}

func TestHealthFollowsTheServer(t *testing.T) {
	a, conn := serveApp(t)
	if code := healthcheck(); code != 0 {
		t.Errorf("healthcheck of a serving process = %d, want 0", code)
	}
	a.health.Shutdown()
	resp, err := healthpb.NewHealthClient(conn).Check(t.Context(), &healthpb.HealthCheckRequest{})
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_NOT_SERVING {
		t.Errorf("health during shutdown = %v, %v", resp, err)
	}
	if code := healthcheck(); code != 1 {
		t.Errorf("healthcheck during shutdown = %d, want 1", code)
	}
	a.server.Stop()
	if code := healthcheck(); code != 1 {
		t.Errorf("healthcheck of a stopped server = %d, want 1", code)
	}
}

func TestStopReportsNotServing(t *testing.T) {
	a, _ := serveApp(t)
	a.stop(nil)
	resp, err := a.health.Check(t.Context(), &healthpb.HealthCheckRequest{})
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_NOT_SERVING {
		t.Errorf("health after stop = %v, %v, want NOT_SERVING", resp, err)
	}
}

func TestReflectionListsTheService(t *testing.T) {
	_, conn := serveApp(t)
	stream, err := reflectionv1.NewServerReflectionClient(conn).ServerReflectionInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&reflectionv1.ServerReflectionRequest{MessageRequest: &reflectionv1.ServerReflectionRequest_ListServices{}}); err != nil {
		t.Fatal(err)
	}
	resp, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range resp.GetListServicesResponse().GetService() {
		names = append(names, s.GetName())
	}
	slices.Sort(names)
	want := []string{"grpc.health.v1.Health", "grpc.reflection.v1.ServerReflection", "grpc.reflection.v1alpha.ServerReflection", "xstockstrat.ingest.v1.IngestService"}
	if !slices.Equal(names, want) {
		t.Errorf("services = %v, want %v", names, want)
	}
}

func TestCompressedRequestsAreAccepted(t *testing.T) {
	_, conn := serveApp(t)
	resp, err := ingestv1.NewIngestServiceClient(conn).NormalizeRawData(t.Context(),
		&ingestv1.NormalizeRawDataRequest{Format: "csv", RawData: bytes.Repeat([]byte("a,b\n"), 1000)}, grpc.UseCompressor(gzip.Name))
	if err != nil || resp.GetRowsNormalized() != 999 {
		t.Errorf("response = %v, %v, want 999 rows", resp, err)
	}
}

func TestKeepaliveValues(t *testing.T) {
	if want := (keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}); keepaliveEnforcement != want {
		t.Errorf("keepaliveEnforcement = %+v, want %+v", keepaliveEnforcement, want)
	}
	// Equality on the whole struct pins the idle and age limits at zero.
	if want := (keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}); keepaliveParams != want {
		t.Errorf("keepaliveParams = %+v, want %+v", keepaliveParams, want)
	}
}

// AC-15, with the interval shortened: pings on a connection without a call are answered, not counted as
// abuse. A grpc client cannot ping this fast, so the test speaks HTTP/2 itself.
func TestIdlePingsAreNotAnsweredWithGoAway(t *testing.T) {
	previous := keepaliveEnforcement
	keepaliveEnforcement.MinTime = 5 * time.Millisecond
	t.Cleanup(func() { keepaliveEnforcement = previous })
	serveApp(t)
	leaf, err := tls.X509KeyPair([]byte(os.Getenv("MTLS_CERT")), []byte(os.Getenv("MTLS_KEY")))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(os.Getenv("MTLS_CA_CERT")))
	conn, err := tls.Dial("tcp", "127.0.0.1:"+os.Getenv("GRPC_PORT"), &tls.Config{
		Certificates: []tls.Certificate{leaf}, RootCAs: roots, ServerName: "xstockstrat-ingest", NextProtos: []string{"h2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, http2.ClientPreface); err != nil {
		t.Fatal(err)
	}
	framer := http2.NewFramer(conn, conn)
	if err := framer.WriteSettings(); err != nil {
		t.Fatal(err)
	}
	const pings = 6 // grpc-go closes the connection at the third offence
	go func() {
		for i := range byte(pings) {
			time.Sleep(20 * time.Millisecond)
			_ = framer.WritePing(false, [8]byte{i})
		}
	}()
	for answered := 0; answered < pings; {
		frame, err := framer.ReadFrame()
		if err != nil {
			t.Fatalf("after %d answers: %v", answered, err)
		}
		switch f := frame.(type) {
		case *http2.GoAwayFrame:
			t.Fatalf("after %d answers: GOAWAY %s %q", answered, f.ErrCode, f.DebugData())
		case *http2.PingFrame:
			if f.IsAck() {
				answered++
			}
		}
	}
}
