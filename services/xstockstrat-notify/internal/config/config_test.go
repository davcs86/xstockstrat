package config

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
)

func TestLoadFromEnv_Defaults(t *testing.T) {
	cfg := LoadFromEnv()

	if cfg.GRPCPort != "50059" {
		t.Errorf("GRPCPort default: got %q, want %q", cfg.GRPCPort, "50059")
	}
	if cfg.ConfigEndpoint != "xstockstrat-config:50060" {
		t.Errorf("ConfigEndpoint default: got %q", cfg.ConfigEndpoint)
	}
	if cfg.IdentityEndpoint != "" {
		t.Errorf("IdentityEndpoint default: got %q, want empty (untargeted push disabled)", cfg.IdentityEndpoint)
	}
	if cfg.DatabaseURL != "" {
		t.Errorf("DatabaseURL default: got %q, want empty", cfg.DatabaseURL)
	}
	if cfg.DatabaseCACert != "" {
		t.Errorf("DatabaseCACert default: got %q, want empty", cfg.DatabaseCACert)
	}
	if cfg.ApplicationEnv != "development" {
		t.Errorf("ApplicationEnv default: got %q, want development", cfg.ApplicationEnv)
	}
}

func TestLoadFromEnv_Overrides(t *testing.T) {
	t.Setenv("GRPC_PORT", "50099")
	t.Setenv("APPLICATION_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://db.test/notify")
	t.Setenv("DATABASE_CA_CERT", "ca-pem")
	t.Setenv("IDENTITY_ENDPOINT", "identity.test:50058")

	cfg := LoadFromEnv()

	if cfg.GRPCPort != "50099" {
		t.Errorf("GRPCPort override: got %q", cfg.GRPCPort)
	}
	if cfg.IdentityEndpoint != "identity.test:50058" {
		t.Errorf("IdentityEndpoint override: got %q", cfg.IdentityEndpoint)
	}
	if cfg.ApplicationEnv != "production" {
		t.Errorf("ApplicationEnv override: got %q", cfg.ApplicationEnv)
	}
	if cfg.DatabaseURL != "postgres://db.test/notify" {
		t.Errorf("DatabaseURL override: got %q", cfg.DatabaseURL)
	}
	if cfg.DatabaseCACert != "ca-pem" {
		t.Errorf("DatabaseCACert override: got %q", cfg.DatabaseCACert)
	}
}

// idleClient opens WatchConfig streams that never deliver; tests feed values through ApplyUpdate.
type idleClient struct{ configv1.ConfigServiceClient }

type idleStream struct {
	grpc.ClientStream
	ctx context.Context
}

func (idleClient) WatchConfig(ctx context.Context, _ *configv1.WatchConfigRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[configv1.ConfigSnapshot], error) {
	return &idleStream{ctx: ctx}, nil
}

func (s *idleStream) Recv() (*configv1.ConfigSnapshot, error) {
	<-s.ctx.Done()
	return nil, s.ctx.Err()
}

// newTestWatcher builds a Watcher through the core (no dial) and applies snap as its SNAPSHOT.
func newTestWatcher(snap map[string]*configv1.ConfigValue, opts ...Option) *Watcher {
	w := newWatcher(idleClient{}, "notify", commonv1.Environment_ENVIRONMENT_STAGING, opts...)
	w.ApplyUpdate("notify", &configv1.ConfigSnapshot{
		Namespace:  "notify",
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT,
		Values:     snap,
	})
	return w
}

// warnCounter counts the WARN records the watcher core emits through WithLogger.
type warnCounter struct {
	mu sync.Mutex
	n  int
}

func (c *warnCounter) Enabled(context.Context, slog.Level) bool { return true }
func (c *warnCounter) WithAttrs([]slog.Attr) slog.Handler       { return c }
func (c *warnCounter) WithGroup(string) slog.Handler            { return c }
func (c *warnCounter) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		c.mu.Lock()
		c.n++
		c.mu.Unlock()
	}
	return nil
}

// An int-stored float key widens losslessly, with no WARN.
func TestWatcher_IntWidensToFloatWithoutWarn(t *testing.T) {
	warns := &warnCounter{}
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"f": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}},
	}, WithLogger(slog.New(warns)))

	if got := w.GetFloat("f", 1.5); got != 7.0 {
		t.Errorf("GetFloat(f) = %v, want 7.0 (int 7 widened)", got)
	}
	warns.mu.Lock()
	defer warns.mu.Unlock()
	if warns.n != 0 {
		t.Errorf("%d WARN(s) logged, want none", warns.n)
	}
}

// A key that cannot be served is reported by its full name, once within the rate limit.
func TestWatcher_WarnsOnceForAnUnusableKey(t *testing.T) {
	var out bytes.Buffer
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"fanout.floor": {Value: &configv1.ConfigValue_StringVal{StringVal: "high"}},
	}, WithLogger(slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelWarn}))))
	for _, key := range []string{"fanout.floor", "fanout.absent"} {
		out.Reset()
		for range 2 {
			if got := w.GetFloat(key, 1.5); got != 1.5 {
				t.Errorf("%s = %v, want the default", key, got)
			}
		}
		if n := strings.Count(out.String(), `"fqn":"notify.`+key+`"`); n != 1 || strings.Count(out.String(), "\n") != 1 {
			t.Errorf("%s: log %q, want one WARN naming the key", key, out.String())
		}
	}
}

func TestWatcherGetString(t *testing.T) {
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"s": {Value: &configv1.ConfigValue_StringVal{StringVal: "hello"}},
		"i": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}},
	})

	if got := w.GetString("s", "def"); got != "hello" {
		t.Errorf("GetString hit: got %q, want %q", got, "hello")
	}
	if got := w.GetString("missing", "def"); got != "def" {
		t.Errorf("GetString miss: got %q, want %q", got, "def")
	}
	// key exists but wrong type — should return default
	if got := w.GetString("i", "def"); got != "def" {
		t.Errorf("GetString type-mismatch: got %q, want %q", got, "def")
	}
}

func TestWatcherGetInt(t *testing.T) {
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"i": {Value: &configv1.ConfigValue_IntVal{IntVal: 42}},
		"s": {Value: &configv1.ConfigValue_StringVal{StringVal: "x"}},
	})

	if got := w.GetInt("i", 0); got != 42 {
		t.Errorf("GetInt hit: got %d, want 42", got)
	}
	if got := w.GetInt("missing", 99); got != 99 {
		t.Errorf("GetInt miss: got %d, want 99", got)
	}
	if got := w.GetInt("s", 99); got != 99 {
		t.Errorf("GetInt type-mismatch: got %d, want 99", got)
	}
}

func TestWatcherGetFloat(t *testing.T) {
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"f": {Value: &configv1.ConfigValue_FloatVal{FloatVal: 3.14}},
		"s": {Value: &configv1.ConfigValue_StringVal{StringVal: "x"}},
	})

	if got := w.GetFloat("f", 0); got != 3.14 {
		t.Errorf("GetFloat hit: got %f, want 3.14", got)
	}
	if got := w.GetFloat("missing", 1.1); got != 1.1 {
		t.Errorf("GetFloat miss: got %f, want 1.1", got)
	}
	if got := w.GetFloat("s", 1.1); got != 1.1 {
		t.Errorf("GetFloat type-mismatch: got %f, want 1.1", got)
	}
}

func TestWatcherGetBool(t *testing.T) {
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"b": {Value: &configv1.ConfigValue_BoolVal{BoolVal: true}},
		"s": {Value: &configv1.ConfigValue_StringVal{StringVal: "x"}},
	})

	if got := w.GetBool("b", false); !got {
		t.Errorf("GetBool hit: got false, want true")
	}
	if got := w.GetBool("missing", true); !got {
		t.Errorf("GetBool miss: got false, want true")
	}
	if got := w.GetBool("s", true); !got {
		t.Errorf("GetBool type-mismatch: got false, want true")
	}
}

// TestResolveEnvironment guards the WatchConfig scope-omission fix: NewWatcher must resolve this
// deployment's own APPLICATION_ENV into its subscribe scope, not the zero-value (dev/unspecified).
func TestResolveEnvironment(t *testing.T) {
	tests := []struct {
		in   string
		want commonv1.Environment
	}{
		{"production", commonv1.Environment_ENVIRONMENT_PRODUCTION},
		{"development", commonv1.Environment_ENVIRONMENT_STAGING},
		{"", commonv1.Environment_ENVIRONMENT_STAGING},
		{"staging", commonv1.Environment_ENVIRONMENT_STAGING},
	}
	for _, tt := range tests {
		if got := resolveEnvironment(tt.in); got != tt.want {
			t.Errorf("resolveEnvironment(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

// The canonical double rejects a key spelled with its own namespace, and serves a relative one.
func TestMustSnapshotWatcher_RejectsNamespacePrefixedKey(t *testing.T) {
	func() {
		defer func() {
			msg, _ := recover().(string)
			if !strings.HasPrefix(msg, "notify: ") || !strings.Contains(msg, `"notify.any.key"`) || !strings.Contains(msg, `"any.key"`) {
				t.Fatalf("panic = %q, want the notify: prefix naming notify.any.key and any.key", msg)
			}
		}()
		MustSnapshotWatcher("notify", map[string]*configv1.ConfigValue{"notify.any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
		t.Fatal("a prefixed key must panic")
	}()
	w := MustSnapshotWatcher("notify", map[string]*configv1.ConfigValue{"any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
	if got := w.GetInt("any.key", 0); got != 7 {
		t.Fatalf("GetInt(any.key) = %d, want 7", got)
	}
}

// requestClient hands each WatchConfig request to reqs and opens a stream that never delivers.
type requestClient struct {
	configv1.ConfigServiceClient
	reqs chan *configv1.WatchConfigRequest
}

func (c requestClient) WatchConfig(ctx context.Context, req *configv1.WatchConfigRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[configv1.ConfigSnapshot], error) {
	select {
	case c.reqs <- req:
	default:
	}
	return &idleStream{ctx: ctx}, nil
}

func TestWatcher_SubscribesToNotifyNamespaceWithGoNotifyClientID(t *testing.T) {
	client := requestClient{reqs: make(chan *configv1.WatchConfigRequest, 1)}
	newWatcher(client, "notify", commonv1.Environment_ENVIRONMENT_STAGING)

	select {
	case req := <-client.reqs:
		if req.GetNamespace() != "notify" {
			t.Errorf("namespace = %q, want notify", req.GetNamespace())
		}
		if !strings.HasPrefix(req.GetClientId(), "go-notify-") {
			t.Errorf("client_id = %q, want the go-notify- prefix", req.GetClientId())
		}
		if req.GetEnvironment() != commonv1.Environment_ENVIRONMENT_STAGING {
			t.Errorf("environment = %v, want staging", req.GetEnvironment())
		}
		tradingMode := req.ProtoReflect().Descriptor().Fields().ByName("trading_mode")
		if tradingMode == nil {
			t.Fatal("WatchConfigRequest has no trading_mode field")
		}
		if req.ProtoReflect().Has(tradingMode) {
			t.Errorf("trading_mode = %v, want it left UNSPECIFIED", req.ProtoReflect().Get(tradingMode).Enum())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no WatchConfig request within 5s")
	}
}

// AC-16: with no config service the wait ends with an error after exactly 90 s.
func TestWatcher_WaitForSnapshot_GivesUpAfter90Seconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The zero core never becomes ready and starts no loop that would outlive the bubble.
		w := &Watcher{}
		w.ready = make(chan struct{})
		start := time.Now()
		err := w.WaitForSnapshot(t.Context())
		if err == nil {
			t.Fatal("WaitForSnapshot returned nil with no snapshot delivered")
		}
		if waited := time.Since(start); waited != 90*time.Second {
			t.Errorf("gave up after %v, want 90s", waited)
		}
	})
}

// scriptedClient opens one stream that delivers msgs and then blocks.
type scriptedClient struct {
	configv1.ConfigServiceClient
	msgs chan *configv1.ConfigSnapshot
}

type scriptedStream struct {
	grpc.ClientStream
	ctx  context.Context
	msgs chan *configv1.ConfigSnapshot
}

func (c scriptedClient) WatchConfig(ctx context.Context, _ *configv1.WatchConfigRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[configv1.ConfigSnapshot], error) {
	return &scriptedStream{ctx: ctx, msgs: c.msgs}, nil
}

func (s *scriptedStream) Recv() (*configv1.ConfigSnapshot, error) {
	select {
	case m := <-s.msgs:
		return m, nil
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

func intValues(kv map[string]int64) map[string]*configv1.ConfigValue {
	out := map[string]*configv1.ConfigValue{}
	for k, v := range kv {
		out[k] = &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: v}}
	}
	return out
}

// A delta replaces the whole namespace: a key removed server-side falls back to its default.
func TestWatcher_DeltaReplacesTheWholeSnapshot(t *testing.T) {
	client := scriptedClient{msgs: make(chan *configv1.ConfigSnapshot)}
	w := newWatcher(client, "notify", commonv1.Environment_ENVIRONMENT_STAGING)
	seen := make(chan string)
	w.OnChange(func(_, _ string) { seen <- w.Version() })

	client.msgs <- &configv1.ConfigSnapshot{Version: "1", UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: intValues(map[string]int64{"a": 1, "b": 2})}
	if v := <-seen; v != "1" {
		t.Errorf("Version() inside the hook = %q, want 1", v)
	}
	client.msgs <- &configv1.ConfigSnapshot{Version: "2", UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_DELTA, ChangedKeys: []string{"b"}, Values: intValues(map[string]int64{"a": 5})}
	if v := <-seen; v != "2" {
		t.Errorf("Version() inside the hook = %q, want 2", v)
	}
	if a, b := w.GetInt("a", 0), w.GetInt("b", 9); a != 5 || b != 9 {
		t.Errorf("a = %d, b = %d; want 5 and the default 9", a, b)
	}
}

// The readiness signal fires before the core's hooks, so a caller released by it must already see the version.
func TestWatcher_VersionIsKnownWhenTheSnapshotWaitReturns(t *testing.T) {
	for range 200 {
		client := scriptedClient{msgs: make(chan *configv1.ConfigSnapshot, 1)}
		client.msgs <- &configv1.ConfigSnapshot{Version: "7", UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT}
		w := newWatcher(client, "notify", commonv1.Environment_ENVIRONMENT_STAGING)
		if err := w.WaitForSnapshot(t.Context()); err != nil {
			t.Fatal(err)
		}
		if v := w.Version(); v != "7" {
			t.Fatalf("Version() = %q after WaitForSnapshot, want 7", v)
		}
	}
}

type secretClient struct {
	configv1.ConfigServiceClient
	t    *testing.T
	resp *configv1.GetSecretResponse
	err  error
}

func (c secretClient) GetSecret(ctx context.Context, req *configv1.GetSecretRequest, _ ...grpc.CallOption) (*configv1.GetSecretResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	if len(md) != 1 || !slices.Equal(md.Get("x-internal-caller"), []string{"notify"}) {
		c.t.Errorf("metadata = %v, want only x-internal-caller: notify", md)
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 2*time.Second || time.Until(deadline) < time.Second {
		c.t.Errorf("deadline = %v, want 2s from now", deadline)
	}
	if req.GetNamespace() != "notify" || req.GetKey() != "commsgun.app_key" || req.GetEnvironment() != commonv1.Environment_ENVIRONMENT_PRODUCTION || req.GetUserId() != "" {
		c.t.Errorf("request = %v", req)
	}
	return c.resp, c.err
}

func TestResolveSecret(t *testing.T) {
	unavailable := status.Error(codes.Unavailable, "down")
	for _, tc := range []struct {
		name  string
		resp  *configv1.GetSecretResponse
		err   error
		value string
		found bool
	}{
		{"found", &configv1.GetSecretResponse{Found: true, Value: "k"}, nil, "k", true},
		{"unset", &configv1.GetSecretResponse{}, nil, "", false},
		{"failure keeps its status", nil, unavailable, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &Watcher{namespace: "notify", client: secretClient{t: t, resp: tc.resp, err: tc.err}, environment: resolveEnvironment("production")}
			value, found, err := w.ResolveSecret(t.Context(), "commsgun.app_key")
			if value != tc.value || found != tc.found || status.Code(err) != status.Code(tc.err) {
				t.Errorf("got (%q, %v, %v), want (%q, %v, %v)", value, found, err, tc.value, tc.found, tc.err)
			}
		})
	}
}

func TestEnvironmentName(t *testing.T) {
	for in, want := range map[string]string{"production": "production", "staging": "staging", "development": "staging", "": "staging", "Production": "staging"} {
		if got := EnvironmentName(in); got != want {
			t.Errorf("EnvironmentName(%q) = %q, want %q", in, got, want)
		}
	}
}
