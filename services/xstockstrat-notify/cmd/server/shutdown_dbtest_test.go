//go:build dbtest

package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/testutil"
)

// These tests share nothing but the PostgreSQL server: each has its own database, ports and process.

type deployment struct {
	t      *testing.T
	ca     *testutil.CA
	config *fakeConfig
	env    map[string]string
	pool   *pgxpool.Pool
}

func deploy(t *testing.T, values map[string]any, key string) *deployment {
	t.Helper()
	t.Parallel()
	ca := testutil.NewCA(t)
	d := &deployment{t: t, ca: ca, config: &fakeConfig{values: values, key: key}, env: baseEnv(ca)}
	d.env["DATABASE_URL"] = testutil.DatabaseURL(t)
	d.env["GRPC_PORT"] = freePort(t)
	d.env["CONFIG_ENDPOINT"] = d.config.serve(t, ca)
	// The service trusts the system roots for outbound requests: the test's authority takes their place.
	d.env["SSL_CERT_FILE"] = t.TempDir() + "/roots.pem"
	if err := os.WriteFile(d.env["SSL_CERT_FILE"], []byte(ca.PEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	d.pool = testutil.SinglePool(t, d.env["DATABASE_URL"])
	return d
}

func (d *deployment) exec(sql string, args ...any) {
	d.t.Helper()
	if _, err := d.pool.Exec(context.Background(), sql, args...); err != nil {
		d.t.Fatal(err)
	}
}

func (d *deployment) queueWebhook(url string) {
	d.exec(`INSERT INTO notify.webhook_deliveries (idempotency_key, callback_url, event_name, payload, source_service)
		VALUES ('k', $1, 'e', '{}', 'xstockstrat-ingest')`, url)
}

func (d *deployment) queueEmail() {
	d.exec(`INSERT INTO notify.email_outbox (alert_id, recipient, subject, text_body) VALUES (gen_random_uuid(), 'r@example.com', 's', 't')`)
}

func (d *deployment) connect(service string, opts ...grpc.DialOption) *grpc.ClientConn {
	d.t.Helper()
	conn, err := grpc.NewClient("127.0.0.1:"+d.env["GRPC_PORT"], append(opts, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{d.ca.Leaf(service)}, RootCAs: d.ca.Pool(), ServerName: "xstockstrat-notify",
	})))...)
	if err != nil {
		d.t.Fatal(err)
	}
	d.t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// receiver is an HTTPS endpoint; handle gets each request after its body was read.
func (d *deployment) receiver(handle http.HandlerFunc) (origin string) {
	d.t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		handle(w, r)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{d.ca.Leaf("localhost")}}
	server.StartTLS()
	d.t.Cleanup(server.Close)
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	return "https://localhost:" + port
}

// AC-16.
func TestBoot_ServesWithTelemetryUnreachable(t *testing.T) {
	arrived := make(chan time.Time, 16)
	values := map[string]any{}
	d := deploy(t, values, "")
	origin := d.receiver(func(http.ResponseWriter, *http.Request) { arrived <- time.Now() })
	values["webhook.allowed_origins"] = origin
	d.queueWebhook(origin + "/hook")
	d.env["OTEL_ENABLED"], d.env["OTEL_EXPORTER_OTLP_ENDPOINT"] = "true", "http://127.0.0.1:1"
	d.env["SLACK_WEBHOOK_URL"] = "https://hooks.slack.invalid/s3cret"
	p := start(t, d.env)
	bound := p.waitListening()

	line := p.find("delivery channels")
	if line == nil || line["enabled"] != "slack" || line["disabled"] != "sendgrid,commsgun,push" {
		t.Errorf("%v", line)
	}
	if calls := []string{<-d.config.calls, <-d.config.calls}; !slices.Equal(calls, []string{"WatchConfig notify", "GetSecret notify/commsgun.app_key"}) {
		t.Errorf("config calls %v", calls)
	}
	select {
	case at := <-arrived:
		if at.Sub(bound) < 4500*time.Millisecond {
			t.Errorf("the first delivery came %v after the bind", at.Sub(bound))
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no delivery")
	}
	eventually(t, "row delivered", 5*time.Second, func() bool {
		return slices.Equal(testutil.QueryStrings(t, d.pool, "SELECT state FROM notify.webhook_deliveries"), []string{"delivered"})
	})
	others := testutil.QueryStrings(t, d.pool,
		"SELECT count(*)::text FROM pg_stat_activity WHERE backend_type = 'client backend' AND datname = current_database() AND pid <> pg_backend_pid()")
	if !slices.Equal(others, []string{"1"}) {
		t.Errorf("database connections: %v, want 1", others)
	}

	probe := exec.Command(os.Args[0], "healthcheck")
	for name, value := range d.env {
		probe.Env = append(probe.Env, name+"="+value)
	}
	if out, err := probe.CombinedOutput(); err != nil {
		t.Errorf("healthcheck: %v, %s", err, out)
	}
	p.terminate()
	p.waitExit(3*time.Second, 0) // no open stream: nothing to wait for
	if strings.Contains(p.output(), "s3cret") {
		t.Error("a secret URL was logged")
	}
}

func TestBoot_MalformedVAPIDKeyExitsBeforeTheBind(t *testing.T) {
	d := deploy(t, nil, "")
	d.env["VAPID_SUBJECT"], d.env["VAPID_PUBLIC_KEY"], d.env["VAPID_PRIVATE_KEY"] = "mailto:a@example.com", "short", "s3cret-key"
	p := start(t, d.env)
	p.waitExit(20*time.Second, 1)
	if line := p.find("Fatal:"); line == nil || !strings.HasPrefix(fmt.Sprint(line["error"]), "vapid: VAPID_PUBLIC_KEY") {
		t.Errorf("%v", line)
	}
	if out := p.output(); strings.Contains(out, "listening") || strings.Contains(out, "s3cret") {
		t.Error("it bound its port or logged the key")
	}
}

func TestBoot_PortTaken(t *testing.T) {
	d := deploy(t, nil, "")
	lis, err := net.Listen("tcp", "0.0.0.0:"+d.env["GRPC_PORT"])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lis.Close() }()
	p := start(t, d.env)
	p.waitExit(20*time.Second, 1)
	if line := p.find("Bind failed"); line == nil || line["level"] != "ERROR" || !strings.Contains(fmt.Sprint(line["error"]), "address already in use") {
		t.Errorf("%v", line)
	}
}

// grpc-go's own default would end this connection with GOAWAY too_many_pings on the third early ping.
func TestKeepalive_IdleClientMayPing(t *testing.T) {
	d := deploy(t, nil, "")
	start(t, d.env).waitListening()
	conn := d.connect("xstockstrat-ui", grpc.WithKeepaliveParams(keepalive.ClientParameters{
		Time: 12 * time.Second, Timeout: 5 * time.Second, PermitWithoutStream: true}))
	conn.Connect()
	eventually(t, "ready", 10*time.Second, func() bool { return conn.GetState() == connectivity.Ready })
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	if conn.WaitForStateChange(ctx, connectivity.Ready) {
		t.Errorf("the connection became %v", conn.GetState())
	}
}

// AC-21.
func TestShutdown_LeavesQueuedWorkIntact(t *testing.T) {
	arrived, aborted := make(chan string, 16), make(chan string, 16)
	values := map[string]any{"fanout.email_provider": "commsgun", "commsgun.app_id": "x", "commsgun.to_email": "r@example.com"}
	d := deploy(t, values, "app-key")
	origin := d.receiver(func(_ http.ResponseWriter, r *http.Request) {
		arrived <- r.URL.Path
		<-r.Context().Done()
		aborted <- r.URL.Path
	})
	values["webhook.allowed_origins"], values["commsgun.enqueue_url"] = origin, origin+"/enqueue"
	d.queueWebhook(origin + "/hook")
	d.queueEmail()
	p := start(t, d.env)
	p.waitListening()
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "u-7")
	stream, err := notifyv1.NewNotifyServiceClient(d.connect("xstockstrat-ui")).StreamAlerts(ctx, &notifyv1.StreamAlertsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	both := func(what string, paths <-chan string) {
		t.Helper()
		got := []string{}
		for range 2 {
			select {
			case path := <-paths:
				got = append(got, path)
			case <-time.After(20 * time.Second):
				t.Fatalf("%s: only %v", what, got)
			}
		}
		if slices.Sort(got); !slices.Equal(got, []string{"/enqueue", "/hook"}) {
			t.Errorf("%s: %v", what, got)
		}
	}
	both("requests", arrived)
	state := func() []string {
		return append(testutil.QueryStrings(t, d.pool, "SELECT concat_ws(',', state, attempts, next_attempt_at, last_error) FROM notify.webhook_deliveries"),
			testutil.QueryStrings(t, d.pool, "SELECT concat_ws(',', state, attempts, next_attempt_at, last_error) FROM notify.email_outbox")...)
	}
	before := state()
	begin := time.Now()
	p.terminate()
	both("aborts", aborted)
	if took := time.Since(begin); took > 2*time.Second {
		t.Errorf("the requests were aborted only after %v", took)
	}
	p.waitExit(6*time.Second-time.Since(begin), 0)
	if _, err := stream.Recv(); err == nil {
		t.Error("the stream is still open")
	}
	if after := state(); !slices.Equal(before, after) || !strings.HasPrefix(before[0], "pending,0,") || !strings.HasPrefix(before[1], "pending,0,") {
		t.Errorf("rows before %v, after %v", before, after)
	}
	if len(arrived) != 0 {
		t.Error("another tick ran")
	}
}

// AC-21: the pool closes only after the alert of a row that was just given up.
func TestShutdown_FinishesATerminalRow(t *testing.T) {
	values := map[string]any{"fanout.email_provider": "commsgun", "commsgun.app_id": "x", "commsgun.to_email": "r@example.com", "commsgun.max_attempts": 1}
	d := deploy(t, values, "app-key")
	values["commsgun.enqueue_url"] = d.receiver(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }) + "/enqueue"
	d.queueEmail()
	blocker, err := d.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Reads stay possible; the insert of the alert has to wait.
	if _, err := blocker.Exec(t.Context(), "LOCK TABLE notify.alerts IN EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	p := start(t, d.env)
	eventually(t, "row given up", 20*time.Second, func() bool {
		var n int
		if err := blocker.QueryRow(t.Context(), "SELECT count(*) FROM notify.email_outbox WHERE state = 'undelivered'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	})
	p.terminate()
	time.Sleep(time.Second)
	if err := blocker.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.waitExit(6*time.Second, 0)
	if got := testutil.QueryStrings(t, d.pool, "SELECT category FROM notify.alerts"); !slices.Equal(got, []string{"commsgun"}) {
		t.Errorf("alerts %v", got)
	}
	if got := testutil.QueryStrings(t, d.pool, "SELECT (escalated_at IS NOT NULL)::text FROM notify.email_outbox"); !slices.Equal(got, []string{"true"}) {
		t.Errorf("escalated %v", got)
	}
}
