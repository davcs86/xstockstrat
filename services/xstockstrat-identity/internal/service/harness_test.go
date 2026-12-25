package service

import (
	"context"
	"fmt"
	"maps"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/config"
	"github.com/xstockstrat/identity/internal/mtls"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
)

// No test here runs in parallel: MTLS_*, JWT_SECRET, slog's default and the meter provider are
// process-global. The package has no TestMain on purpose: the live tests read MTLS_* from the shell.

const (
	peerUI     = "xstockstrat-ui"
	peerAgent  = "xstockstrat-agent"
	peerNotify = "xstockstrat-notify"
	jwtSecret  = "test-signing-key"
	unixNow    = 1798000000
)

var testCA = testdata.NewCA()

// harness runs the production gRPC server over mutual TLS on an in-memory connection.
type harness struct {
	t       *testing.T
	lis     *bufconn.Listener
	server  *Server
	cfg     *config.Watcher
	logs    *testdata.Logs
	metrics testdata.Metrics
	now     time.Time
	conns   map[string]*grpc.ClientConn
}

func newHarness(t *testing.T, store Store, settings map[string]any) *harness {
	t.Helper()
	testCA.UseAs(t, "xstockstrat-identity")
	t.Setenv("JWT_SECRET", jwtSecret)
	t.Setenv("APPLICATION_ENV", "staging")
	creds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t: t, lis: bufconn.Listen(1 << 20), cfg: config.MustSnapshotWatcher("identity", configValues(settings)),
		now: time.Unix(unixNow, 987654321), conns: map[string]*grpc.ClientConn{},
	}
	h.server = New(store, h.cfg, func() time.Time { return h.now })
	grpcServer, _ := NewGRPCServer(creds, h.server)
	go func() { _ = grpcServer.Serve(h.lis) }()
	t.Cleanup(grpcServer.Stop)
	h.metrics, h.logs = testdata.CaptureMetrics(t), testdata.CaptureLogs(t)
	return h
}

func configValues(settings map[string]any) map[string]*configv1.ConfigValue {
	values := map[string]*configv1.ConfigValue{}
	for key, v := range settings {
		switch v := v.(type) {
		case int:
			values[key] = &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: int64(v)}}
		case string:
			values[key] = &configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{StringVal: v}}
		default:
			panic(fmt.Sprintf("config %s: no value for a %T", key, v))
		}
	}
	return values
}

// configure replaces the live config, as an update from the config service does.
func (h *harness) configure(settings map[string]any) {
	h.cfg.ApplyUpdate("identity", &configv1.ConfigSnapshot{
		Namespace: "identity", UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: configValues(settings),
	})
}

func (h *harness) dial(ctx context.Context, _ string) (net.Conn, error) {
	return h.lis.DialContext(ctx)
}

// conn belongs to a peer whose certificate names dnsName.
func (h *harness) conn(dnsName string) *grpc.ClientConn {
	h.t.Helper()
	if c, ok := h.conns[dnsName]; ok {
		return c
	}
	conn, err := grpc.NewClient("passthrough:///identity", grpc.WithContextDialer(h.dial), grpc.WithTransportCredentials(testCA.ClientOf(dnsName)))
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = conn.Close() })
	h.conns[dnsName] = conn
	return conn
}

func (h *harness) as(dnsName string) identityv1.IdentityServiceClient {
	h.t.Helper()
	return identityv1.NewIdentityServiceClient(h.conn(dnsName))
}

func with(headers ...string) context.Context {
	return metadata.NewOutgoingContext(context.Background(), metadata.Pairs(headers...))
}

func asAdmin() context.Context {
	return with("x-user-id", "a-1", "x-access-scope", "4", "x-trace-id", "t-9")
}

// serviceLogs are the lines this service wrote, without the config watcher's own.
func (h *harness) serviceLogs() []testdata.LogLine {
	var lines []testdata.LogLine
	for _, l := range h.logs.Lines() {
		if !strings.HasPrefix(l.Msg, "config") {
			lines = append(lines, l)
		}
	}
	return lines
}

// totals are the recorded instruments, without grpc's own and the audit duration.
func (h *harness) totals() map[string]int64 {
	totals := h.metrics.Totals()
	maps.DeleteFunc(totals, func(name string, _ int64) bool {
		return !strings.HasPrefix(name, "identity.") || name == "identity.audit.append.duration"
	})
	return totals
}

func eventually(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not reached within 5 s")
		}
	}
}

// auditFailed is the line and the counter of one audit event: none has ever reached the ledger.
func auditFailed(event string) ([]testdata.LogLine, map[string]int64) {
	const refused = "13 INTERNAL: Request message serialization failure: Cannot convert undefined or null to object"
	return []testdata.LogLine{logLine("ERROR", "ledger audit append failed (best-effort)", "eventType", event, "error", refused)},
		map[string]int64{"identity.audit.failures{event_type=" + event + "}": 1}
}

func (h *harness) waitForAudit(event string) {
	h.t.Helper()
	_, counted := auditFailed(event)
	eventually(h.t, func() bool { return reflect.DeepEqual(h.totals(), counted) })
}

func wantStatus(t *testing.T, err error, code int, message string) {
	t.Helper()
	s := status.Convert(err)
	if int(s.Code()) != code || s.Message() != message {
		t.Errorf("status = %d %q, want %d %q", s.Code(), s.Message(), code, message)
	}
}

func wantProto(t *testing.T, got, want proto.Message) {
	t.Helper()
	if !proto.Equal(got, want) {
		t.Errorf("reply = %v\nwant    %v", got, want)
	}
}

func wantEqual(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v\nwant %v", what, got, want)
	}
}

func ptr[T any](v T) *T { return &v }

// fakeStore answers each method from rows (absent: no row) or errs, and records the calls. A
// token or password hash is recorded as <hash> and kept in hashes.
type fakeStore struct {
	rows   map[string]any
	errs   map[string]error
	calls  []string
	hashes []string
	hook   func(method string)
}

func (f *fakeStore) call(method string, args ...any) error {
	texts := make([]string, len(args))
	for i, arg := range args {
		if p, ok := arg.(*string); ok {
			arg = "nil"
			if p != nil {
				arg = "&" + *p
			}
		}
		texts[i] = fmt.Sprint(arg)
	}
	f.calls = append(f.calls, method+"("+strings.Join(texts, ", ")+")")
	if f.hook != nil {
		f.hook(method)
	}
	return f.errs[method]
}

func (f *fakeStore) hash(h string) string {
	f.hashes = append(f.hashes, h)
	return "<hash>"
}

func row[T any](f *fakeStore, method string, args ...any) (T, error) {
	var zero T
	if err := f.call(method, args...); err != nil {
		return zero, err
	}
	if v, ok := f.rows[method]; ok {
		return v.(T), nil
	}
	return zero, repository.ErrNotFound
}

func (f *fakeStore) PasswordUserByEmail(_ context.Context, email string) (*repository.PasswordUser, error) {
	return row[*repository.PasswordUser](f, "PasswordUserByEmail", email)
}

func (f *fakeStore) PasswordUserByID(_ context.Context, id string) (*repository.PasswordUser, error) {
	return row[*repository.PasswordUser](f, "PasswordUserByID", id)
}

func (f *fakeStore) InsertRefreshToken(_ context.Context, id, hash string, ttl int64, clientID *string) error {
	return f.call("InsertRefreshToken", id, f.hash(hash), ttl, clientID)
}

func (f *fakeStore) RevokeRefreshTokens(_ context.Context, id string) error {
	return f.call("RevokeRefreshTokens", id)
}

func (f *fakeStore) RotateRefreshToken(_ context.Context, hash string, touch bool, successor repository.Successor) (*repository.RotatedRow, error) {
	r, err := row[*repository.RotatedRow](f, "RotateRefreshToken", f.hash(hash), touch)
	if err == nil {
		next, ttl := successor()
		_ = f.call("successor", f.hash(next), ttl)
	}
	return r, err
}

func (f *fakeStore) RedeemAuthCode(_ context.Context, codeHash, id, clientID string, successor repository.Successor) error {
	_, err := row[bool](f, "RedeemAuthCode", f.hash(codeHash), id, clientID)
	if err == nil {
		next, ttl := successor()
		_ = f.call("successor", f.hash(next), ttl)
	}
	return err
}

func (f *fakeStore) InsertOAuthClient(_ context.Context, _ string, uris []string, name string) error {
	return f.call("InsertOAuthClient", uris, name)
}

func (f *fakeStore) OAuthClient(_ context.Context, id string) (*repository.ClientRow, error) {
	return row[*repository.ClientRow](f, "OAuthClient", id)
}

func (f *fakeStore) ClientRedirectURIs(_ context.Context, id string) ([]*string, error) {
	return row[[]*string](f, "ClientRedirectURIs", id)
}

func (f *fakeStore) InsertAuthCode(_ context.Context, c repository.NewAuthCode) error {
	return f.call("InsertAuthCode", f.hash(c.CodeHash), c.ClientID, c.UserID, c.RedirectURI, c.CodeChallenge, c.Resource)
}

func (f *fakeStore) AuthCode(_ context.Context, codeHash string) (*repository.AuthCodeRow, error) {
	return row[*repository.AuthCodeRow](f, "AuthCode", f.hash(codeHash))
}

func (f *fakeStore) AuthorizedApps(_ context.Context, id string) ([]repository.AppRow, error) {
	return row[[]repository.AppRow](f, "AuthorizedApps", id)
}

func (f *fakeStore) RevokeAuthorizedApp(_ context.Context, id, clientID string) error {
	return f.call("RevokeAuthorizedApp", id, clientID)
}

func (f *fakeStore) UserMetadata(_ context.Context, id string) (*repository.MetadataRow, error) {
	return row[*repository.MetadataRow](f, "UserMetadata", id)
}

func (f *fakeStore) UpdateUserMetadata(_ context.Context, id string, phone, displayName, metadata *string) (*repository.MetadataRow, error) {
	return row[*repository.MetadataRow](f, "UpdateUserMetadata", id, phone, displayName, metadata)
}

func (f *fakeStore) InsertUser(_ context.Context, email, hash string, roles []string) (*repository.UserRow, error) {
	return row[*repository.UserRow](f, "InsertUser", email, f.hash(hash), roles)
}

func (f *fakeStore) ListUsers(context.Context) ([]repository.UserRow, error) {
	return row[[]repository.UserRow](f, "ListUsers")
}

func (f *fakeStore) User(_ context.Context, id string) (*repository.UserRow, error) {
	return row[*repository.UserRow](f, "User", id)
}

func (f *fakeStore) UpdatePasswordHash(_ context.Context, id, hash string) (string, error) {
	return row[string](f, "UpdatePasswordHash", id, f.hash(hash))
}

func (f *fakeStore) SetUserRoles(_ context.Context, id string, roles []string, hasAdmin bool) (*repository.UserRow, error) {
	if roles == nil {
		return nil, fmt.Errorf("SetUserRoles: nil roles would be stored as NULL")
	}
	return row[*repository.UserRow](f, "SetUserRoles", id, roles, hasAdmin)
}

func (f *fakeStore) SetUserActive(_ context.Context, id string, active bool) (*repository.UserRow, error) {
	return row[*repository.UserRow](f, "SetUserActive", id, active)
}

func (f *fakeStore) UserExists(_ context.Context, id string) (bool, error) {
	err := f.call("UserExists", id)
	return f.rows["UserExists"] == true, err
}

func (f *fakeStore) AdminUserIDs(context.Context) ([]string, error) {
	return row[[]string](f, "AdminUserIDs")
}

func (f *fakeStore) ResolveExternalIdentity(_ context.Context, issuer, subject string) (*repository.ExternalIdentityRow, error) {
	return row[*repository.ExternalIdentityRow](f, "ResolveExternalIdentity", issuer, subject)
}

func (f *fakeStore) SessionUser(_ context.Context, id string) (*repository.SessionUserRow, error) {
	return row[*repository.SessionUserRow](f, "SessionUser", id)
}

func (f *fakeStore) InsertLink(_ context.Context, issuer, subject, id string) (string, error) {
	refusal, _ := f.rows["InsertLink"].(string)
	return refusal, f.call("InsertLink", issuer, subject, id)
}

func (f *fakeStore) LinkIssuers(_ context.Context, id string) ([]string, error) {
	return row[[]string](f, "LinkIssuers", id)
}

// rpcCase is one call of an RPC with everything observable about it.
type rpcCase struct {
	name     string
	peer     string // default: the UI
	ctx      context.Context
	settings map[string]any
	env      map[string]string
	rows     map[string]any
	errs     map[string]error
	call     func(context.Context, identityv1.IdentityServiceClient) (proto.Message, error)
	code     int
	message  string
	calls    []string
	metrics  map[string]int64
	logs     []testdata.LogLine
	audited  string // the event type; its log line and counter are added to logs and metrics
	reply    proto.Message
}

func runCases(t *testing.T, cases []rpcCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{rows: tc.rows, errs: tc.errs}
			h := newHarness(t, store, tc.settings)
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			if tc.peer == "" {
				tc.peer = peerUI
			}
			if tc.ctx == nil {
				tc.ctx = context.Background()
			}
			got, err := tc.call(tc.ctx, h.as(tc.peer))
			wantStatus(t, err, tc.code, tc.message)
			if tc.reply != nil {
				wantProto(t, got, tc.reply)
			}
			wantEqual(t, "store calls", store.calls, tc.calls)
			if tc.audited != "" {
				tc.logs, tc.metrics = auditFailed(tc.audited)
			}
			if tc.metrics == nil {
				tc.metrics = map[string]int64{}
			}
			wantEqual(t, "metrics", h.totals(), tc.metrics)
			wantEqual(t, "logs", h.serviceLogs(), tc.logs)
		})
	}
}

func logLine(level, msg string, fields ...string) testdata.LogLine {
	l := testdata.LogLine{Level: level, Msg: msg, Fields: map[string]any{}}
	for i := 0; i < len(fields); i += 2 {
		l.Fields[fields[i]] = fields[i+1]
	}
	return l
}
