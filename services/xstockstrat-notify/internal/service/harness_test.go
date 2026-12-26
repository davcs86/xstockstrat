package service

import (
	"context"
	"crypto/tls"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

// fakeStore records the statements the service asked for.
type fakeStore struct {
	err   error
	found bool // the answer of every statement that reports one
	row   *repository.Alert
	rows  []repository.Alert

	mu       sync.Mutex
	calls    []string // method names
	alerts   []repository.NewAlert
	hooks    []repository.NewDelivery
	owners   []string
	limits   []int64
	unread   []bool
	devices  []repository.Subscription
	agents   []string
	insertFn func()
}

func (f *fakeStore) call(method, owner string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if owner != "" {
		f.owners = append(f.owners, owner)
	}
	return f.err
}

func (f *fakeStore) InsertAlert(_ context.Context, a repository.NewAlert) error {
	if f.insertFn != nil {
		f.insertFn()
	}
	err := f.call("InsertAlert", "")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = append(f.alerts, a)
	return err
}

func (f *fakeStore) AcknowledgeAlert(_ context.Context, userID, _ string) (bool, error) {
	return f.found, f.call("AcknowledgeAlert", userID)
}

func (f *fakeStore) MarkRead(_ context.Context, userID string, _ []string) error {
	return f.call("MarkRead", userID)
}

func (f *fakeStore) ListAlerts(_ context.Context, userID string, limit int64, unreadOnly bool) ([]repository.Alert, int64, error) {
	err := f.call("ListAlerts", userID)
	f.limits, f.unread = append(f.limits, limit), append(f.unread, unreadOnly)
	return f.rows, 7, err
}

func (f *fakeStore) GetAlert(_ context.Context, userID, _ string) (*repository.Alert, error) {
	return f.row, f.call("GetAlert", userID)
}

func (f *fakeStore) UpsertSubscription(_ context.Context, userID string, s repository.Subscription, userAgent string) (string, error) {
	f.devices, f.agents = append(f.devices, s), append(f.agents, userAgent)
	return "sub-1", f.call("UpsertSubscription", userID)
}

func (f *fakeStore) DeleteSubscription(_ context.Context, endpoint string) (bool, error) {
	f.devices = append(f.devices, repository.Subscription{Endpoint: endpoint})
	return f.found, f.call("DeleteSubscription", "")
}

func (f *fakeStore) EnqueueWebhook(_ context.Context, d repository.NewDelivery) error {
	f.hooks = append(f.hooks, d)
	return f.call("EnqueueWebhook", "")
}

// sideChannels stands in for the fanout and the push dispatcher. With block set, neither ever ends.
type sideChannels struct {
	refuse bool // Admit gates the alert
	block  chan struct{}
	sent   chan sideCall
	pushed chan sideCall
}

type sideCall struct {
	ctx   context.Context
	alert *notifyv1.Alert
}

func newSideChannels() *sideChannels {
	return &sideChannels{sent: make(chan sideCall, 8), pushed: make(chan sideCall, 8)}
}

func (s *sideChannels) Admit(_ context.Context, a *notifyv1.Alert) func(context.Context) {
	if s.refuse {
		return nil
	}
	return func(ctx context.Context) {
		s.sent <- sideCall{ctx, a}
		if s.block != nil {
			<-s.block
		}
	}
}

func (s *sideChannels) Dispatch(ctx context.Context, a *notifyv1.Alert) {
	s.pushed <- sideCall{ctx, a}
	if s.block != nil {
		<-s.block
	}
}

const allowlist = "hooks.example.com"

type rig struct {
	*Notify
	t       *testing.T
	ca      *testutil.CA
	lis     *bufconn.Listener
	side    *sideChannels
	logs    *testutil.Logs
	metrics *testutil.Metrics
	client  notifyv1.NotifyServiceClient // calls as xstockstrat-ui
}

// newRig serves store over mTLS on an in-memory listener.
func newRig(t *testing.T, store Store) *rig {
	t.Helper()
	side := newSideChannels()
	r := &rig{t: t, ca: testutil.NewCA(t), lis: bufconn.Listen(1 << 20), side: side,
		logs: testutil.CaptureLogs(t), metrics: testutil.CaptureMetrics(t)}
	r.Notify = New(store, testutil.Config(map[string]any{"webhook.allowed_origins": allowlist}), &urlrule.Checker{}, side, side)
	server := grpc.NewServer(grpc.UnaryInterceptor(Recover), grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{r.ca.Leaf("xstockstrat-notify")}, ClientCAs: r.ca.Pool(), ClientAuth: tls.RequireAndVerifyClientCert,
	})))
	notifyv1.RegisterNotifyServiceServer(server, r.Notify)
	go func() { _ = server.Serve(r.lis) }()
	t.Cleanup(server.Stop)
	r.client = r.as("xstockstrat-ui")
	return r
}

// as is a client whose certificate carries names.
func (r *rig) as(names ...string) notifyv1.NotifyServiceClient {
	r.t.Helper()
	conn, err := grpc.NewClient("passthrough:///notify",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return r.lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			Certificates: []tls.Certificate{r.ca.Leaf(names...)}, RootCAs: r.ca.Pool(), ServerName: "xstockstrat-notify",
		})))
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = conn.Close() })
	return notifyv1.NewNotifyServiceClient(conn)
}

func user(ctx context.Context, id string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "x-user-id", id)
}

func wantStatus(t *testing.T, what string, err error, code codes.Code, message string) {
	t.Helper()
	if s := status.Convert(err); s.Code() != code || s.Message() != message {
		t.Errorf("%s: %v %q, want %v %q", what, s.Code(), s.Message(), code, message)
	}
}

func receive[T any](t *testing.T, what string, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("no %s within 10 s", what)
		panic("unreachable")
	}
}

// subscribe opens a stream and returns once the server has registered it.
func (r *rig) subscribe(ctx context.Context, req *notifyv1.StreamAlertsRequest) grpc.ServerStreamingClient[notifyv1.Alert] {
	r.t.Helper()
	before := r.hub.Len()
	stream, err := r.client.StreamAlerts(ctx, req)
	if err != nil {
		r.t.Fatal(err)
	}
	r.waitForStreams(before + 1)
	return stream
}

func (r *rig) waitForStreams(n int) {
	r.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); r.hub.Len() != n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			r.t.Fatalf("%d open streams, want %d", r.hub.Len(), n)
		}
	}
}

func emitRequest(change ...func(*notifyv1.EmitAlertRequest)) *notifyv1.EmitAlertRequest {
	req := &notifyv1.EmitAlertRequest{Severity: notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING, Category: "trade",
		Title: "T", Body: "B", SourceService: "xstockstrat-trading", TargetUserId: "u-7"}
	for _, f := range change {
		f(req)
	}
	return req
}
