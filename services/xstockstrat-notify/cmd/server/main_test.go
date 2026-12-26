package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/mtls"
	"github.com/xstockstrat/notify/internal/testutil"
)

// asService makes the test binary run main() instead of the tests.
const asService = "NOTIFY_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(asService) != "" {
		main()
		return // main returning is exit status 0
	}
	os.Exit(m.Run())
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

func reachable(port string) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second)
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}

// silentDatabase counts the connections it is offered and closes them.
func silentDatabase(t *testing.T) (url string, offered *atomic.Int32) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	offered = &atomic.Int32{}
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			offered.Add(1)
			_ = conn.Close()
		}
	}()
	return "postgres://u:hunter2@" + lis.Addr().String() + "/x", offered
}

// fakeConfig serves one snapshot and the app key.
type fakeConfig struct {
	configv1.UnimplementedConfigServiceServer
	values map[string]any
	key    string
	calls  chan string
}

func (f *fakeConfig) WatchConfig(req *configv1.WatchConfigRequest, stream grpc.ServerStreamingServer[configv1.ConfigSnapshot]) error {
	f.calls <- "WatchConfig " + req.GetNamespace()
	err := stream.Send(&configv1.ConfigSnapshot{Namespace: req.GetNamespace(), Version: "1",
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: testutil.ConfigValues(f.values)})
	if err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

func (f *fakeConfig) GetSecret(_ context.Context, req *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error) {
	f.calls <- "GetSecret " + req.GetNamespace() + "/" + req.GetKey()
	return &configv1.GetSecretResponse{Value: f.key, Found: f.key != ""}, nil
}

func (f *fakeConfig) serve(t *testing.T, ca *testutil.CA) (endpoint string) {
	t.Helper()
	f.calls = make(chan string, 64)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{ca.Leaf("xstockstrat-config")}, ClientCAs: ca.Pool(), ClientAuth: tls.RequireAndVerifyClientCert,
	})))
	configv1.RegisterConfigServiceServer(server, f)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	return lis.Addr().String()
}

// process is one run of the service as its own process.
type process struct {
	t    *testing.T
	cmd  *exec.Cmd
	port string
	done chan struct{}

	mu    sync.Mutex
	lines []map[string]any
	raw   strings.Builder
}

func baseEnv(ca *testutil.CA) map[string]string {
	cert, key := ca.LeafPEM(time.Now().Add(time.Hour), "xstockstrat-notify")
	return map[string]string{asService: "1", "MTLS_CERT": cert, "MTLS_KEY": key, "MTLS_CA_CERT": ca.PEM(), "APPLICATION_ENV": "staging"}
}

// start runs the service with exactly env, and nothing of the test's own environment.
func start(t *testing.T, env map[string]string, args ...string) *process {
	t.Helper()
	p := &process{t: t, cmd: exec.Command(os.Args[0], args...), port: env["GRPC_PORT"], done: make(chan struct{})}
	// The race detector would hold every exit for a second.
	p.cmd.Env = []string{"GORACE=atexit_sleep_ms=0"}
	for name, value := range env {
		p.cmd.Env = append(p.cmd.Env, name+"="+value)
	}
	out, err := p.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.cmd.Stderr = p.cmd.Stdout
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(p.done)
		for scanner := bufio.NewScanner(out); scanner.Scan(); {
			var line map[string]any
			_ = json.Unmarshal(scanner.Bytes(), &line)
			p.mu.Lock()
			p.raw.WriteString(scanner.Text() + "\n")
			p.lines = append(p.lines, line)
			p.mu.Unlock()
		}
		_ = p.cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.done
		if t.Failed() {
			t.Logf("service output:\n%s", p.output())
		}
	})
	return p
}

func (p *process) output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.raw.String()
}

// find returns the first log line with the message, or nil.
func (p *process) find(message string) map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.lines, func(line map[string]any) bool { return line["msg"] == message })
	if i < 0 {
		return nil
	}
	return p.lines[i]
}

func eventually(t *testing.T, what string, limit time.Duration, holds func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !holds(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s: not within %v", what, limit)
		}
	}
}

// waitListening returns the time of the log line that follows the bind.
func (p *process) waitListening() time.Time {
	p.t.Helper()
	message := "Notify gRPC service listening on port " + p.port
	eventually(p.t, message, 20*time.Second, func() bool { return p.find(message) != nil })
	at, err := time.Parse(time.RFC3339Nano, fmt.Sprint(p.find(message)["time"]))
	if err != nil {
		p.t.Fatal(err)
	}
	return at
}

func (p *process) waitExit(limit time.Duration, code int) {
	p.t.Helper()
	select {
	case <-p.done:
	case <-time.After(limit):
		p.t.Fatalf("still running after %v", limit)
	}
	if got := p.cmd.ProcessState.ExitCode(); got != code {
		p.t.Errorf("exit status %d, want %d", got, code)
	}
}

func (p *process) terminate() {
	p.t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		p.t.Fatal(err)
	}
}

func TestBoot_DatabaseTLSRuleComesFirst(t *testing.T) {
	for _, suffix := range []string{"", "?sslmode=require"} {
		database, offered := silentDatabase(t)
		p := start(t, map[string]string{asService: "1", "DATABASE_URL": database + suffix, "GRPC_PORT": freePort(t)})
		p.waitExit(10*time.Second, 1)
		line := p.find("Fatal:")
		if line == nil || line["level"] != "ERROR" || !strings.Contains(fmt.Sprint(line["error"]), "DATABASE_CA_CERT") {
			t.Errorf("%q: %v", suffix, line)
		}
		if out := p.output(); strings.Contains(out, "mtls") || strings.Contains(out, "hunter2") || offered.Load() != 0 {
			t.Errorf("%q: %d connections, output %s", suffix, offered.Load(), out)
		}
	}
}

func TestBoot_MissingMTLSMaterial(t *testing.T) {
	database, offered := silentDatabase(t)
	p := start(t, map[string]string{asService: "1", "DATABASE_URL": database + "?sslmode=disable", "GRPC_PORT": freePort(t)})
	p.waitExit(10*time.Second, 1)
	if line := p.find("Fatal:"); !strings.Contains(fmt.Sprint(line["error"]), "MTLS_CERT, MTLS_KEY and MTLS_CA_CERT must all be set") || offered.Load() != 0 {
		t.Errorf("%v, %d connections", line, offered.Load())
	}
}

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for name, value := range env {
		t.Setenv(name, value)
	}
}

func TestBoot_NoSnapshotNeitherConnectsNorBinds(t *testing.T) {
	testutil.CaptureLogs(t) // restores slog's default, which run replaces
	database, offered := silentDatabase(t)
	port := freePort(t)
	setEnv(t, baseEnv(testutil.NewCA(t)))
	setEnv(t, map[string]string{"DATABASE_URL": database + "?sslmode=disable", "CONFIG_ENDPOINT": "127.0.0.1:" + freePort(t), "GRPC_PORT": port})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err := run(ctx)
	if err == nil || !strings.Contains(err.Error(), "config snapshot timeout") || offered.Load() != 0 || reachable(port) {
		t.Errorf("%v, %d connections, bound %v", err, offered.Load(), reachable(port))
	}
}

func TestBoot_UnreachableDatabaseIsNotQuoted(t *testing.T) {
	ca := testutil.NewCA(t)
	database, offered := silentDatabase(t)
	env := baseEnv(ca)
	env["DATABASE_URL"], env["GRPC_PORT"] = database+"?sslmode=disable", freePort(t)
	env["CONFIG_ENDPOINT"] = (&fakeConfig{}).serve(t, ca)
	p := start(t, env)
	p.waitExit(20*time.Second, 1)
	if line := p.find("Fatal:"); line["error"] != "database unavailable" || offered.Load() == 0 || strings.Contains(p.output(), "hunter2") {
		t.Errorf("%v, %d connections", line, offered.Load())
	}
}

// An operator with the wrong CA must see why the connection was refused.
func TestBoot_UntrustedDatabaseCertificateIsNamed(t *testing.T) {
	ca, other := testutil.NewCA(t), testutil.NewCA(t)
	address, completed := testutil.TLSDatabase(t, other)
	env := baseEnv(ca)
	env["DATABASE_URL"], env["DATABASE_CA_CERT"] = "postgres://notify_user:hunter2@"+address+"/x?sslmode=require", ca.PEM()
	env["GRPC_PORT"], env["CONFIG_ENDPOINT"] = freePort(t), (&fakeConfig{}).serve(t, ca)
	p := start(t, env)
	p.waitExit(20*time.Second, 1)
	line, _ := p.find("Fatal:")["error"].(string)
	if !strings.Contains(line, "failed to verify certificate") || <-completed {
		t.Errorf("logged %q", line)
	}
	if strings.Contains(p.output(), "hunter2") || strings.Contains(p.output(), "notify_user") {
		t.Error("the log names the database user or password")
	}
}

func TestBoot_FailedTelemetryInitGoesOn(t *testing.T) {
	testutil.CaptureLogs(t)
	caFile := t.TempDir() + "/ca.pem"
	ca := testutil.NewCA(t)
	if err := os.WriteFile(caFile, []byte(ca.PEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	database, _ := silentDatabase(t)
	setEnv(t, baseEnv(ca))
	// A TLS setting on a plain http endpoint makes the exporter's construction fail.
	setEnv(t, map[string]string{"DATABASE_URL": database + "?sslmode=disable", "CONFIG_ENDPOINT": "127.0.0.1:1", "OTEL_ENABLED": "true",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:1", "OTEL_EXPORTER_OTLP_CERTIFICATE": caFile})
	before := otel.GetMeterProvider()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx); err == nil || !strings.Contains(err.Error(), "config snapshot timeout") {
		t.Errorf("%v", err)
	}
	if otel.GetMeterProvider() != before {
		t.Error("a failed init installed a provider")
	}
	if _, plain := slog.Default().Handler().(*slog.JSONHandler); !plain {
		t.Errorf("handler %T", slog.Default().Handler())
	}
}

func TestKeepaliveSettings(t *testing.T) {
	if want := (keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}); keepaliveEnforcement != want {
		t.Errorf("%+v", keepaliveEnforcement)
	}
	// Equality on the whole struct pins the idle and age limits at zero.
	if want := (keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}); keepaliveParams != want {
		t.Errorf("%+v", keepaliveParams)
	}
}

func TestServerSurfaceAndHealthcheck(t *testing.T) {
	port := freePort(t)
	setEnv(t, baseEnv(testutil.NewCA(t)))
	t.Setenv("GRPC_PORT", port)
	creds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	server, health := newServer(creds, notifyv1.UnimplementedNotifyServiceServer{})
	want := []string{"grpc.health.v1.Health", "xstockstrat.notify.v1.NotifyService"}
	if got := slices.Sorted(maps.Keys(server.GetServiceInfo())); !slices.Equal(got, want) {
		t.Errorf("services %v", got)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	if code := healthcheck(); code != 0 {
		t.Errorf("serving: %d", code)
	}
	health.Shutdown()
	if code := healthcheck(); code != 1 {
		t.Errorf("not serving: %d", code)
	}
	server.Stop()
	if code := healthcheck(); code != 1 {
		t.Errorf("stopped: %d", code)
	}
}

func TestCloseAllIsBounded(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	closed := make(chan struct{})
	begin := time.Now()
	closeAll([]func(context.Context){func(context.Context) { <-hang }, func(context.Context) { close(closed) }})
	if took := time.Since(begin); took < closeGrace || took > closeGrace+2*time.Second {
		t.Errorf("took %v", took)
	}
	select {
	case <-closed:
	default:
		t.Error("the second closer did not run")
	}
}
