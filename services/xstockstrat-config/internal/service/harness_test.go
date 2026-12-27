package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/feed"
	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

// No t.Parallel() in this package: the tests swap slog's default logger and the master key.

// A wait that is still blocked after this long fails its test instead of hanging the run.
const guard = 5 * time.Second

const (
	acme       = testdata.Namespace
	staging    = commonv1.Environment_ENVIRONMENT_STAGING
	production = commonv1.Environment_ENVIRONMENT_PRODUCTION
	serverName = "xstockstrat-config"
)

var errBoom = errors.New("boom")

// fixedNow carries sub-millisecond digits so that a missing floor shows.
var fixedNow = time.Date(2026, 10, 21, 12, 0, 0, 123456789, time.UTC)

type memRow struct {
	value.Row
	userID      string
	description string
	defaultText string
	consumer    string
	blob        []byte
	author      string
	reason      string
	identity    string
}

// memDB is the database and its change feed in memory: the reads and writes of repository, in the
// order they were made.
type memDB struct {
	mu    sync.Mutex
	rows  []memRow
	calls []string
	fail  map[string]error
	notes chan *feed.Notification
}

func (m *memDB) enter(call string) error {
	m.calls = append(m.calls, call)
	return m.fail[call]
}

func (m *memDB) failing(call string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail[call] = err
}

// took returns the calls made since the last take.
func (m *memDB) took() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	calls := m.calls
	m.calls = nil
	return calls
}

func (m *memDB) find(namespace, key, environment, userID string) *memRow {
	for i := range m.rows {
		if r := &m.rows[i]; r.Namespace == namespace && r.Key == key && r.Environment == environment && r.userID == userID {
			return r
		}
	}
	return nil
}

func (m *memDB) row(t *testing.T, namespace, key, userID string) memRow {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.find(namespace, key, value.Staging, userID)
	if r == nil {
		t.Fatalf("no row %s/%s for %q", namespace, key, userID)
	}
	return *r
}

func (m *memDB) snapshot(match func(memRow) bool) []value.Row {
	var out []value.Row
	for _, r := range m.rows {
		if match(r) {
			out = append(out, r.Row)
		}
	}
	return out
}

func (m *memDB) Globals(context.Context) ([]value.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshot(func(r memRow) bool { return r.userID == "" }), nil
}

func (m *memDB) Namespace(_ context.Context, namespace, environment string) ([]value.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshot(func(r memRow) bool { return r.Namespace == namespace && r.Environment == environment && r.userID == "" }), nil
}

func (m *memDB) User(_ context.Context, namespace, environment, userID string) ([]value.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("user " + userID); err != nil {
		return nil, err
	}
	return m.snapshot(func(r memRow) bool {
		return r.Namespace == namespace && r.Environment == environment && r.userID == userID
	}), nil
}

func (m *memDB) Siblings(_ context.Context, environment string, fqns []string) ([]rules.SiblingRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("siblings"); err != nil {
		return nil, err
	}
	var out []rules.SiblingRow
	for _, r := range m.rows {
		if r.Environment == environment && r.userID == "" && slices.Contains(fqns, r.Namespace+"."+r.Key) {
			out = append(out, rules.SiblingRow{Namespace: r.Namespace, Key: r.Key, Data: r.Data})
		}
	}
	return out, nil
}

func (m *memDB) StoredKey(_ context.Context, namespace, key, environment, userID string) (*rules.StoredKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	call := "exact"
	if userID == "" && slices.Contains(m.calls, "exact") {
		call = "global"
	}
	if err := m.enter(call); err != nil {
		return nil, err
	}
	if r := m.find(namespace, key, environment, userID); r != nil {
		return &rules.StoredKey{Secret: r.Secret, ValueType: r.ValueType}, nil
	}
	return nil, nil
}

func (m *memDB) SecretBlob(_ context.Context, namespace, key, environment, userID string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("blob"); err != nil {
		return nil, err
	}
	if r := m.find(namespace, key, environment, userID); r != nil {
		return r.blob, nil
	}
	return nil, nil
}

func (m *memDB) Upsert(_ context.Context, d *rules.Decision, blob []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("upsert"); err != nil {
		return err
	}
	r := m.find(d.Namespace, d.Key, d.Environment, d.UserID)
	if r == nil {
		m.rows = append(m.rows, memRow{
			Row: value.Row{Namespace: d.Namespace, Key: d.Key, ValueType: d.ValueType, Environment: d.Environment}, userID: d.UserID,
		})
		r = &m.rows[len(m.rows)-1]
	}
	r.Data, r.blob, r.Secret, r.UpdatedAt = d.Text, blob, d.Secret, fixedNow
	if d.Secret {
		r.Data = value.Redacted
	}
	r.author, r.reason, r.identity = d.Author, d.Reason, d.CallerIdentity
	return nil
}

func (m *memDB) Announce(_ context.Context, payload string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("notify"); err != nil {
		return err
	}
	m.notes <- &feed.Notification{Channel: "config_changed", Payload: payload}
	return nil
}

func (m *memDB) Keys(_ context.Context, namespace, environment, userID string) ([]rules.KeyRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("keys"); err != nil {
		return nil, err
	}
	byKey := map[string]memRow{}
	for _, r := range m.rows {
		if r.Namespace != namespace || r.Environment != environment || r.userID != "" && r.userID != userID {
			continue
		}
		if _, taken := byKey[r.Key]; !taken || r.userID != "" {
			byKey[r.Key] = r
		}
	}
	var out []rules.KeyRow
	for _, r := range byKey {
		out = append(out, rules.KeyRow{
			Key: r.Key, Description: r.description, DefaultValue: r.defaultText, Data: r.Data, Secret: r.Secret,
			ConsumingService: r.consumer, Environment: r.Environment, UpdatedAt: r.UpdatedAt,
		})
	}
	slices.SortFunc(out, func(a, b rules.KeyRow) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}

// memConn listens to memDB's announcements.
type memConn struct{ notes chan *feed.Notification }

func (c memConn) Listen(context.Context, string) error         { return nil }
func (c memConn) Notify(context.Context, string, string) error { return nil }
func (c memConn) Broken() bool                                 { return false }
func (c memConn) Close()                                       {}
func (c memConn) Wait(ctx context.Context, until time.Time) (*feed.Notification, bool, error) {
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case n := <-c.notes:
		return n, false, nil
	case <-timer.C:
		return nil, true, nil
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
}

func global(key, valueType, data string, change ...func(*memRow)) memRow {
	r := memRow{Row: testdata.Row(key, valueType, data)}
	for _, fn := range change {
		fn(&r)
	}
	return r
}

func in(namespace string) func(*memRow) { return func(r *memRow) { r.Namespace = namespace } }
func env(environment string) func(*memRow) {
	return func(r *memRow) { r.Environment = environment }
}
func owned(userID string) func(*memRow) { return func(r *memRow) { r.userID = userID } }

// secretRow stores Data as leaked text, to prove that no edge serves it, beside its ciphertext.
func secretRow(blob []byte) func(*memRow) {
	return func(r *memRow) { r.Secret, r.blob = true, blob }
}

// rig is the service over memDB and a real feed, reached through mTLS.
type rig struct {
	t    *testing.T
	db   *memDB
	logs *logBuffer
	ca   *testdata.CA
	lis  *bufconn.Listener
}

func newRig(t *testing.T, rows ...memRow) *rig {
	t.Helper()
	t.Setenv("CONFIG_SECRETS_ENCRYPTION_KEY", testdata.MasterKey)
	r := &rig{
		t: t, logs: captureLogs(t), ca: testdata.NewCA(t),
		db: &memDB{rows: rows, fail: map[string]error{}, notes: make(chan *feed.Notification, 100)},
	}
	changes := feed.New(r.db, func(context.Context) (feed.Conn, error) { return memConn{r.db.notes}, nil }, feed.Options{DisableTick: true})
	if err := changes.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(changes.Stop)
	r.lis = serve(t, r.ca, New(changes, r.db, func() time.Time { return fixedNow }))
	return r
}

func captureLogs(t *testing.T) *logBuffer {
	logs := &logBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func serve(t *testing.T, ca *testdata.CA, srv configv1.ConfigServiceServer) *bufconn.Listener {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	gs := grpc.NewServer(grpc.Creds(credentials.NewTLS(ca.ServerTLS(t, serverName))))
	configv1.RegisterConfigServiceServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	return lis
}

// as is a client whose certificate carries the given DNS SANs.
func (r *rig) as(sans ...string) configv1.ConfigServiceClient {
	r.t.Helper()
	return dial(r.t, r.lis, r.ca, sans...)
}

func dial(t *testing.T, lis *bufconn.Listener, ca *testdata.CA, sans ...string) configv1.ConfigServiceClient {
	t.Helper()
	return configv1.NewConfigServiceClient(connect(t, lis, ca, sans...))
}

func connect(t *testing.T, lis *bufconn.Listener, ca *testdata.CA, sans ...string) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///config",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(credentials.NewTLS(ca.ClientTLS(t, serverName, sans...))))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// with sends headers the only way a client can: as outgoing metadata.
func with(t *testing.T, headers ...string) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(context.Background(), headers...), guard)
	t.Cleanup(cancel)
	return ctx
}

func asAdmin(t *testing.T) context.Context {
	return with(t, "x-access-scope", "4", "x-user-id", "u-1")
}

func wantStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()
	if st, ok := status.FromError(err); !ok || st.Code() != code || st.Message() != message {
		t.Fatalf("error = %v, want %s %q", err, code, message)
	}
}

func text(s string) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{StringVal: s}}
}

func number(f float64) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_FloatVal{FloatVal: f}}
}

func integer(i int64) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: i}}
}

// stream reads a WatchConfig call.
type stream struct {
	t    *testing.T
	recv grpc.ServerStreamingClient[configv1.ConfigSnapshot]
}

func watch(t *testing.T, client configv1.ConfigServiceClient, req *configv1.WatchConfigRequest) *stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	recv, err := client.WatchConfig(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return &stream{t, recv}
}

func (s *stream) next() (*configv1.ConfigSnapshot, error) {
	s.t.Helper()
	type result struct {
		msg *configv1.ConfigSnapshot
		err error
	}
	got := make(chan result, 1)
	go func() {
		msg, err := s.recv.Recv()
		got <- result{msg, err}
	}()
	select {
	case r := <-got:
		return r.msg, r.err
	case <-time.After(guard):
		s.t.Fatalf("nothing arrived within %s", guard)
		return nil, nil
	}
}

func (s *stream) want(updateType configv1.ConfigUpdateType) *configv1.ConfigSnapshot {
	s.t.Helper()
	msg, err := s.next()
	if err != nil {
		s.t.Fatal(err)
	}
	if msg.GetUpdateType() != updateType {
		s.t.Fatalf("got %v, want %v: %v", msg.GetUpdateType(), updateType, msg)
	}
	return msg
}

const (
	snapshot = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT
	delta    = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_DELTA
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) all() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// want returns the only record with message msg.
func (b *logBuffer) want(t *testing.T, msg string) map[string]any {
	t.Helper()
	records := b.records(t, msg)
	if len(records) != 1 {
		t.Fatalf("%q was logged %d times, want once:\n%s", msg, len(records), b.all())
	}
	return records[0]
}

func (b *logBuffer) records(t *testing.T, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(b.all()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record["msg"] == msg {
			out = append(out, record)
		}
	}
	return out
}
