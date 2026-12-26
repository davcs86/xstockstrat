package config

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
)

func TestLoadFromEnv_Defaults(t *testing.T) {
	cfg := LoadFromEnv()

	if cfg.GRPCPort != "50057" {
		t.Errorf("GRPCPort default: got %q, want %q", cfg.GRPCPort, "50057")
	}
	if cfg.ConfigEndpoint != "xstockstrat-config:50060" {
		t.Errorf("ConfigEndpoint default: got %q", cfg.ConfigEndpoint)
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
	t.Setenv("DATABASE_URL", "postgres://db.test/ledger")
	t.Setenv("DATABASE_CA_CERT", "ca-pem")

	cfg := LoadFromEnv()

	if cfg.GRPCPort != "50099" {
		t.Errorf("GRPCPort override: got %q", cfg.GRPCPort)
	}
	if cfg.ApplicationEnv != "production" {
		t.Errorf("ApplicationEnv override: got %q", cfg.ApplicationEnv)
	}
	if cfg.DatabaseURL != "postgres://db.test/ledger" {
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
	w := newWatcher(idleClient{}, "ledger", commonv1.Environment_ENVIRONMENT_STAGING, opts...)
	w.ApplyUpdate("ledger", &configv1.ConfigSnapshot{
		Namespace:  "ledger",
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

func TestStreamResolveTimeoutMs(t *testing.T) {
	intValue := func(v int64) map[string]*configv1.ConfigValue {
		return map[string]*configv1.ConfigValue{StreamResolveTimeoutKey: {Value: &configv1.ConfigValue_IntVal{IntVal: v}}}
	}
	if StreamResolveTimeoutKey != "stream.resolve_timeout_ms" {
		t.Errorf("StreamResolveTimeoutKey = %q, want the namespace-relative stream.resolve_timeout_ms", StreamResolveTimeoutKey)
	}
	if got := newTestWatcher(nil).StreamResolveTimeoutMs(); got != 2000 {
		t.Errorf("unset: got %d, want the code default 2000", got)
	}
	for stored, want := range map[int64]int{500: 500, 1: 1, 0: 2000, -5: 2000} {
		if got := newTestWatcher(intValue(stored)).StreamResolveTimeoutMs(); got != want {
			t.Errorf("stored %d: got %d, want %d", stored, got, want)
		}
	}
	asFloat := map[string]*configv1.ConfigValue{StreamResolveTimeoutKey: {Value: &configv1.ConfigValue_FloatVal{FloatVal: 250.9}}}
	if got := newTestWatcher(asFloat).StreamResolveTimeoutMs(); got != 2000 {
		t.Errorf("stored as a float: got %d, want 2000 (not an int value)", got)
	}

	// The key is live: a changed snapshot is seen on the next call, never a cached value.
	w := newTestWatcher(intValue(500))
	if got := w.StreamResolveTimeoutMs(); got != 500 {
		t.Fatalf("stored 500: got %d", got)
	}
	w.ApplyUpdate("ledger", &configv1.ConfigSnapshot{
		Namespace:  "ledger",
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT,
		Values:     intValue(200),
	})
	if got := w.StreamResolveTimeoutMs(); got != 200 {
		t.Errorf("after the snapshot changed to 200: got %d, want 200", got)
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
			if !strings.HasPrefix(msg, "ledger: ") || !strings.Contains(msg, `"ledger.any.key"`) || !strings.Contains(msg, `"any.key"`) {
				t.Fatalf("panic = %q, want the ledger: prefix naming ledger.any.key and any.key", msg)
			}
		}()
		MustSnapshotWatcher("ledger", map[string]*configv1.ConfigValue{"ledger.any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
		t.Fatal("a prefixed key must panic")
	}()
	w := MustSnapshotWatcher("ledger", map[string]*configv1.ConfigValue{"any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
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

func TestWatcher_SubscribesToLedgerNamespaceWithGoLedgerClientID(t *testing.T) {
	client := requestClient{reqs: make(chan *configv1.WatchConfigRequest, 1)}
	newWatcher(client, "ledger", commonv1.Environment_ENVIRONMENT_STAGING)

	select {
	case req := <-client.reqs:
		if req.GetNamespace() != "ledger" {
			t.Errorf("namespace = %q, want ledger", req.GetNamespace())
		}
		if !strings.HasPrefix(req.GetClientId(), "go-ledger-") {
			t.Errorf("client_id = %q, want the go-ledger- prefix", req.GetClientId())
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

// AC-15: the config gate is 90 s, and a wait whose context ends first is an error, never a pass.
func TestWatcher_WaitForSnapshot_FailsWhenContextEndsBeforeSnapshot(t *testing.T) {
	if snapshotWaitTimeout != 90*time.Second {
		t.Errorf("snapshotWaitTimeout = %v, want 90s", snapshotWaitTimeout)
	}
	w := newWatcher(idleClient{}, "ledger", commonv1.Environment_ENVIRONMENT_STAGING)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := w.WaitForSnapshot(ctx); err == nil {
		t.Fatal("WaitForSnapshot returned nil with no snapshot delivered")
	}
}
