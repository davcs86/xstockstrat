package config

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"slices"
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

	if cfg.GRPCPort != "50058" {
		t.Errorf("GRPCPort default: got %q, want %q", cfg.GRPCPort, "50058")
	}
	if cfg.ConfigEndpoint != "xstockstrat-config:50060" {
		t.Errorf("ConfigEndpoint default: got %q", cfg.ConfigEndpoint)
	}
	if cfg.LedgerEndpoint != "xstockstrat-ledger:50057" {
		t.Errorf("LedgerEndpoint default: got %q", cfg.LedgerEndpoint)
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
	t.Setenv("DATABASE_URL", "postgres://db.test/identity")
	t.Setenv("DATABASE_CA_CERT", "ca-pem")
	t.Setenv("CONFIG_ENDPOINT", "config.test:1")
	t.Setenv("LEDGER_ENDPOINT", "ledger.test:2")

	cfg := LoadFromEnv()

	if cfg.GRPCPort != "50099" {
		t.Errorf("GRPCPort override: got %q", cfg.GRPCPort)
	}
	if cfg.ApplicationEnv != "production" {
		t.Errorf("ApplicationEnv override: got %q", cfg.ApplicationEnv)
	}
	if cfg.DatabaseURL != "postgres://db.test/identity" {
		t.Errorf("DatabaseURL override: got %q", cfg.DatabaseURL)
	}
	if cfg.ConfigEndpoint != "config.test:1" || cfg.LedgerEndpoint != "ledger.test:2" {
		t.Errorf("endpoint overrides: got %q and %q", cfg.ConfigEndpoint, cfg.LedgerEndpoint)
	}
	if cfg.DatabaseCACert != "ca-pem" {
		t.Errorf("DatabaseCACert override: got %q", cfg.DatabaseCACert)
	}
}

// warnedKeys counts the "using the code default" WARN lines by the fqn they name.
func warnedKeys(t *testing.T, buf *bytes.Buffer) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for line := range strings.Lines(buf.String()) {
		var entry struct{ Level, Msg, FQN string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry.Level == "WARN" && strings.Contains(entry.Msg, "using the code default") {
			counts[entry.FQN]++
		}
	}
	return counts
}

func TestWatcherGetters_WarnNamingTheKeyThatFellBack(t *testing.T) {
	var buf bytes.Buffer
	logger := WithLogger(slog.New(slog.NewJSONHandler(&buf, nil)))

	before := newWatcher(idleClient{}, "identity", commonv1.Environment_ENVIRONMENT_STAGING, logger)
	if got := before.GetInt("jwt.access_ttl_seconds", 900); got != 900 {
		t.Errorf("before any snapshot: got %d, want the default 900", got)
	}
	if got := warnedKeys(t, &buf); len(got) != 0 {
		t.Errorf("before any snapshot the read warned: %v", got)
	}

	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"ok.int":    {Value: &configv1.ConfigValue_IntVal{IntVal: 600}},
		"as.string": {Value: &configv1.ConfigValue_StringVal{StringVal: "600"}},
		"as.int":    {Value: &configv1.ConfigValue_IntVal{IntVal: 1}},
		"as.bool":   {Value: &configv1.ConfigValue_BoolVal{BoolVal: true}},
	}, logger)
	if w.GetInt("ok.int", 900) != 600 || w.GetInt("as.string", 900) != 900 || w.GetBool("as.int", false) ||
		w.GetString("as.bool", "xs") != "xs" || w.GetInt("absent.key", 5) != 5 || w.GetInt("bare", 7) != 7 {
		t.Error("a getter did not return the stored value on a match and the default otherwise")
	}
	want := map[string]int{"identity.as.string": 1, "identity.as.int": 1, "identity.as.bool": 1, "identity.absent.key": 1, "identity.bare": 1}
	if got := warnedKeys(t, &buf); !maps.Equal(got, want) {
		t.Errorf("fallback warnings by key = %v, want %v", got, want)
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
	w := newWatcher(idleClient{}, "identity", commonv1.Environment_ENVIRONMENT_STAGING, opts...)
	w.ApplyUpdate("identity", &configv1.ConfigSnapshot{
		Namespace:  "identity",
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

func intValue(v int64) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: v}}
}

func stringValue(v string) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{StringVal: v}}
}

func applySnapshot(w *Watcher, values map[string]*configv1.ConfigValue) {
	w.ApplyUpdate("identity", &configv1.ConfigSnapshot{
		Namespace:  "identity",
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT,
		Values:     values,
	})
}

// AC-18: the token lifetimes are read per call, unclamped, and default only when absent or mistyped.
func TestTokenTTLs(t *testing.T) {
	for _, tc := range []struct {
		key  string
		read func(*Watcher) int64
		def  int64
	}{
		{"jwt.access_ttl_seconds", (*Watcher).AccessTTLSeconds, 900},
		{"jwt.refresh_ttl_seconds", (*Watcher).RefreshTTLSeconds, 2592000},
	} {
		t.Run(tc.key, func(t *testing.T) {
			w := newTestWatcher(nil)
			if got := tc.read(w); got != tc.def {
				t.Errorf("unset: got %d, want the default %d", got, tc.def)
			}
			for _, stored := range []int64{60, 0, -5} {
				applySnapshot(w, map[string]*configv1.ConfigValue{tc.key: intValue(stored)})
				if got := tc.read(w); got != stored {
					t.Errorf("stored %d: got %d", stored, got)
				}
			}
			applySnapshot(w, map[string]*configv1.ConfigValue{tc.key: stringValue("60")})
			if got := tc.read(w); got != tc.def {
				t.Errorf("stored as a string: got %d, want the default %d", got, tc.def)
			}
		})
	}
}

// captureModeWarnings returns the values of the auth_mode_invalid lines logged so far.
func captureModeWarnings(t *testing.T) func() []string {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() []string {
		values := []string{}
		for line := range strings.Lines(buf.String()) {
			var entry struct{ Level, Msg, Value string }
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("log line %q: %v", line, err)
			}
			if entry.Msg != "auth_mode_invalid" {
				continue
			}
			if entry.Level != "WARN" {
				t.Errorf("auth_mode_invalid logged at %s, want WARN", entry.Level)
			}
			values = append(values, entry.Value)
		}
		return values
	}
}

// PLAT-23: the UI and the agent read the same vector file.
func TestAuthMode_SharedVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../../scripts/testdata/oidc-issuer-vectors.json")
	if err != nil {
		t.Fatalf("read the shared vectors: %v", err)
	}
	var vectors struct {
		Mode []struct {
			Name     string
			Value    *string
			Expected string
			Logs     bool
		}
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("parse the shared vectors: %v", err)
	}
	if len(vectors.Mode) == 0 {
		t.Fatal("the shared file holds no mode vectors")
	}
	for _, v := range vectors.Mode {
		t.Run(v.Name, func(t *testing.T) {
			warnings := captureModeWarnings(t)
			values := map[string]*configv1.ConfigValue{}
			if v.Value != nil {
				values["auth.mode"] = stringValue(*v.Value)
			}
			if got := newTestWatcher(values).AuthMode(context.Background()); got != v.Expected {
				t.Errorf("AuthMode = %q, want %q", got, v.Expected)
			}
			if logged := len(warnings()) == 1; logged != v.Logs {
				t.Errorf("auth_mode_invalid logged = %v, want %v", logged, v.Logs)
			}
		})
	}
}

// AC-18: an invalid value reads as local and is reported once, however often it is read.
func TestAuthMode_InvalidValueWarnsOncePerValue(t *testing.T) {
	warnings := captureModeWarnings(t)
	w := newTestWatcher(map[string]*configv1.ConfigValue{"auth.mode": stringValue("sso-only")})
	for range 3 {
		if got := w.AuthMode(context.Background()); got != AuthModeLocal {
			t.Fatalf("AuthMode = %q, want local", got)
		}
	}
	for _, v := range []string{"OIDC", "oidc", "sso-only", "OIDC"} {
		applySnapshot(w, map[string]*configv1.ConfigValue{"auth.mode": stringValue(v)})
		w.AuthMode(context.Background())
	}
	if got, want := warnings(), []string{"sso-only", "OIDC"}; !slices.Equal(got, want) {
		t.Errorf("auth_mode_invalid values = %v, want %v", got, want)
	}
}

func TestWatchAuthMode_ReadsNowAndOnEveryUpdate(t *testing.T) {
	warnings := captureModeWarnings(t)
	w := newTestWatcher(map[string]*configv1.ConfigValue{"auth.mode": stringValue("one")})
	w.WatchAuthMode(context.Background())
	if got, want := warnings(), []string{"one"}; !slices.Equal(got, want) {
		t.Fatalf("after WatchAuthMode: %v, want %v", got, want)
	}
	applySnapshot(w, map[string]*configv1.ConfigValue{"auth.mode": stringValue("two")})
	if got, want := warnings(), []string{"one", "two"}; !slices.Equal(got, want) {
		t.Errorf("after an update: %v, want %v", got, want)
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
			if !strings.HasPrefix(msg, "identity: ") || !strings.Contains(msg, `"identity.any.key"`) || !strings.Contains(msg, `"any.key"`) {
				t.Fatalf("panic = %q, want the identity: prefix naming identity.any.key and any.key", msg)
			}
		}()
		MustSnapshotWatcher("identity", map[string]*configv1.ConfigValue{"identity.any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
		t.Fatal("a prefixed key must panic")
	}()
	w := MustSnapshotWatcher("identity", map[string]*configv1.ConfigValue{"any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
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

func TestWatcher_SubscribesToIdentityNamespaceWithGoIdentityClientID(t *testing.T) {
	client := requestClient{reqs: make(chan *configv1.WatchConfigRequest, 1)}
	newWatcher(client, "identity", commonv1.Environment_ENVIRONMENT_STAGING)

	select {
	case req := <-client.reqs:
		if req.GetNamespace() != "identity" {
			t.Errorf("namespace = %q, want identity", req.GetNamespace())
		}
		if !strings.HasPrefix(req.GetClientId(), "go-identity-") {
			t.Errorf("client_id = %q, want the go-identity- prefix", req.GetClientId())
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
	w := newWatcher(idleClient{}, "identity", commonv1.Environment_ENVIRONMENT_STAGING)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := w.WaitForSnapshot(ctx); err == nil {
		t.Fatal("WaitForSnapshot returned nil with no snapshot delivered")
	}
}
