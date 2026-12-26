package config

import (
	"context"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// testLiveKey is the clamped key the watcher-core suite reads through BackfillChunkMaxBars.
const testLiveKey = "backfill.chunk_max_bars"

func TestLoadFromEnv_Defaults(t *testing.T) {
	for _, k := range []string{"GRPC_PORT", "CONFIG_ENDPOINT", "MARKETDATA_ENDPOINT", "LEDGER_ENDPOINT", "NOTIFY_ENDPOINT", "DATABASE_URL", "APPLICATION_ENV"} {
		t.Setenv(k, "")
	}
	want := Config{
		GRPCPort:           "50055",
		ConfigEndpoint:     "xstockstrat-config:50060",
		MarketdataEndpoint: "xstockstrat-marketdata:50053",
		LedgerEndpoint:     "xstockstrat-ledger:50057",
		NotifyEndpoint:     "xstockstrat-notify:50059",
		ApplicationEnv:     "development",
	}
	if got := *LoadFromEnv(); got != want {
		t.Errorf("LoadFromEnv() = %+v, want %+v", got, want)
	}
}

func TestLoadFromEnv_Overrides(t *testing.T) {
	want := Config{"1", "c:2", "m:3", "l:4", "n:5", "postgres://db.test/x", "production"}
	for k, v := range map[string]string{
		"GRPC_PORT": want.GRPCPort, "CONFIG_ENDPOINT": want.ConfigEndpoint, "MARKETDATA_ENDPOINT": want.MarketdataEndpoint,
		"LEDGER_ENDPOINT": want.LedgerEndpoint, "NOTIFY_ENDPOINT": want.NotifyEndpoint, "DATABASE_URL": want.DatabaseURL,
		"APPLICATION_ENV": want.ApplicationEnv,
	} {
		t.Setenv(k, v)
	}
	if got := *LoadFromEnv(); got != want {
		t.Errorf("LoadFromEnv() = %+v, want %+v", got, want)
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
	w := newWatcher(idleClient{}, "ingest", commonv1.Environment_ENVIRONMENT_STAGING, opts...)
	w.ApplyUpdate("ingest", &configv1.ConfigSnapshot{
		Namespace:  "ingest",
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

func intConfig(key string, v int64) map[string]*configv1.ConfigValue {
	return map[string]*configv1.ConfigValue{key: {Value: &configv1.ConfigValue_IntVal{IntVal: v}}}
}

// Every int key is in exactly one class: clamped (a stored value <= 0 reads as the default) or
// honoured (a stored 0 is a real setting). A new key must be added here on purpose.
func TestIntKeysZeroHandling(t *testing.T) {
	clamped := map[string]struct {
		read func(*Watcher) int64
		def  int64
	}{
		"backfill.max_concurrent_jobs":            {func(w *Watcher) int64 { return int64(w.BackfillMaxConcurrentJobs()) }, 3},
		"backfill.chunk_max_bars":                 {func(w *Watcher) int64 { return int64(w.BackfillChunkMaxBars()) }, 200000},
		"backfill.chunk_window_days":              {func(w *Watcher) int64 { return int64(w.BackfillChunkWindowDays()) }, 90},
		"backfill.max_concurrent_chunks":          {func(w *Watcher) int64 { return int64(w.BackfillMaxConcurrentChunks()) }, 3},
		"backfill.webhook_sweep_interval_seconds": {func(w *Watcher) int64 { return int64(w.WebhookSweepInterval() / time.Second) }, 60},
		"backfill.self_serve_max_range_days":      {func(w *Watcher) int64 { return int64(w.SelfServeMaxRangeDays()) }, 730},
		"mcp_client.poll_interval_seconds":        {func(w *Watcher) int64 { return int64(w.MCPPollInterval() / time.Second) }, 300},
		"mcp_client.request_timeout_seconds":      {func(w *Watcher) int64 { return int64(w.MCPRequestTimeout() / time.Second) }, 30},
	}
	honoured := map[string]struct {
		read func(*Watcher) int64
		def  int64
	}{
		"backfill.max_retry_attempts": {func(w *Watcher) int64 { return int64(w.BackfillMaxRetryAttempts()) }, 3},
		"signals.dedup_window_hours":  {(*Watcher).DedupWindowHours, 24},
	}
	for key, c := range clamped {
		if got := c.read(newTestWatcher(nil)); got != c.def {
			t.Errorf("%s unset = %d, want %d", key, got, c.def)
		}
		for stored, want := range map[int64]int64{7: 7, 1: 1, 0: c.def, -5: c.def} {
			if got := c.read(newTestWatcher(intConfig(key, stored))); got != want {
				t.Errorf("%s stored %d = %d, want %d", key, stored, got, want)
			}
		}
	}
	for key, c := range honoured {
		if got := c.read(newTestWatcher(nil)); got != c.def {
			t.Errorf("%s unset = %d, want %d", key, got, c.def)
		}
		if got := c.read(newTestWatcher(intConfig(key, 0))); got != 0 {
			t.Errorf("%s stored 0 = %d, want the stored 0", key, got)
		}
	}

	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	inSource := func(pattern string) map[string]bool {
		keys := map[string]bool{}
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(string(src), -1) {
			keys[m[1]] = true
		}
		return keys
	}
	if got := inSource(`intPositive\(w, "([^"]+)"`); len(got) != len(clamped) || !hasAll(got, clamped) {
		t.Errorf("clamped keys read in config.go = %v, classified = %v", got, slices.Sorted(maps.Keys(clamped)))
	}
	if got := inSource(`w\.GetInt\("([^"]+)"`); len(got) != len(honoured) || !hasAll(got, honoured) {
		t.Errorf("honoured keys read in config.go = %v, classified = %v", got, slices.Sorted(maps.Keys(honoured)))
	}
}

func hasAll[V any](got map[string]bool, want map[string]V) bool {
	for k := range want {
		if !got[k] {
			return false
		}
	}
	return true
}

// Every key is read in config.go, by one accessor with a literal key: the classification above sees no other read.
func TestConfigIsReadOnlyThroughTheAccessors(t *testing.T) {
	read := regexp.MustCompile(`(?:\.Get(?:Int|Float|String|Bool)|\bintPositive)\(([^)]*)\)`)
	literal := regexp.MustCompile(`^(?:w, )?"([^"]+)", [^,]+$`)
	seen := map[string]int{}
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for line := range strings.Lines(string(src)) {
			line = strings.TrimSpace(line)
			// intPositive's own declaration and body hold the only computed key.
			if strings.HasPrefix(line, "func ") || line == "v := w.GetInt(key, def)" {
				continue
			}
			for _, m := range read.FindAllStringSubmatch(line, -1) {
				key := literal.FindStringSubmatch(m[1])
				if key == nil || filepath.Base(path) != "config.go" {
					t.Errorf("%s: %s reads config outside the accessors", path, line)
					continue
				}
				seen[key[1]]++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 11 {
		t.Errorf("%d keys are read, want 11: %v", len(seen), seen)
	}
	for key, n := range seen {
		if n != 1 {
			t.Errorf("%s is read in %d places, so its default can differ", key, n)
		}
	}
}

func TestGettersHonourAStoredZero(t *testing.T) {
	w := newTestWatcher(map[string]*configv1.ConfigValue{
		"i": {Value: &configv1.ConfigValue_IntVal{IntVal: 0}},
		"f": {Value: &configv1.ConfigValue_FloatVal{FloatVal: 0}},
		"s": {Value: &configv1.ConfigValue_StringVal{StringVal: ""}},
		"b": {Value: &configv1.ConfigValue_BoolVal{BoolVal: false}},
	})
	if w.GetInt("i", 5) != 0 || w.GetFloat("f", 5) != 0 || w.GetString("s", "x") != "" || w.GetBool("b", true) {
		t.Error("a stored zero read as the default")
	}
}

func TestAbsentOrMismatchedKeyWarnsWithItsFullName(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	w := newTestWatcher(map[string]*configv1.ConfigValue{"x.wrong": {Value: &configv1.ConfigValue_FloatVal{FloatVal: 2.5}}}, WithLogger(slog.Default()))
	if got := w.GetInt("x.wrong", 7) + w.GetInt("x.absent", 7); got != 14 {
		t.Errorf("sum of defaults = %d, want 14: a float is not an int", got)
	}
	named := map[string]int{}
	for _, r := range logs.Records() {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "fqn" && r.Level == slog.LevelWarn {
				named[a.Value.String()]++
			}
			return true
		})
	}
	if !maps.Equal(named, map[string]int{"ingest.x.wrong": 1, "ingest.x.absent": 1}) {
		t.Errorf("WARNs name %v", named)
	}
}

func TestRetryOnFailureDefaultsTrue(t *testing.T) {
	if !newTestWatcher(nil).BackfillRetryOnFailure() {
		t.Error("unset backfill.retry_on_failure = false, want true")
	}
	off := map[string]*configv1.ConfigValue{"backfill.retry_on_failure": {Value: &configv1.ConfigValue_BoolVal{BoolVal: false}}}
	if newTestWatcher(off).BackfillRetryOnFailure() {
		t.Error("stored false = true, want false")
	}
}

func TestSecondsSaturate(t *testing.T) {
	if got := newTestWatcher(intConfig("mcp_client.poll_interval_seconds", 1<<62)).MCPPollInterval(); got <= 0 {
		t.Errorf("a huge interval overflowed to %v", got)
	}
}

func TestSplitCredentialsRef(t *testing.T) {
	for ref, want := range map[string][2]string{
		"ingest.mcp_credential.abc": {"ingest", "mcp_credential.abc"},
		"ingest":                    {"ingest", ""},
		"":                          {"", ""},
		".x":                        {"", "x"},
		"a.b.c.d":                   {"a", "b.c.d"},
	} {
		if ns, key := SplitCredentialsRef(ref); ns != want[0] || key != want[1] {
			t.Errorf("SplitCredentialsRef(%q) = %q, %q, want %v", ref, ns, key, want)
		}
	}
}

type secretClient struct {
	configv1.ConfigServiceClient
	get func(ctx context.Context, req *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error)
}

func (c secretClient) GetSecret(ctx context.Context, req *configv1.GetSecretRequest, _ ...grpc.CallOption) (*configv1.GetSecretResponse, error) {
	return c.get(ctx, req)
}

func TestResolveSecret(t *testing.T) {
	watcher := func(get func(context.Context, *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error)) *Watcher {
		return &Watcher{namespace: "ingest", environment: commonv1.Environment_ENVIRONMENT_STAGING, client: secretClient{get: get}}
	}
	inbound := metadata.AppendToOutgoingContext(context.Background(), "x-trace-id", "t1")

	w := watcher(func(ctx context.Context, req *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error) {
		md, _ := metadata.FromOutgoingContext(ctx)
		if len(md) != 1 || !slices.Equal(md.Get("x-internal-caller"), []string{"ingest"}) {
			t.Errorf("outgoing metadata = %v, want only x-internal-caller: ingest", md)
		}
		if req.GetNamespace() != "ingest" || req.GetKey() != "mcp_credential.k1" || req.GetUserId() != "u-7" || req.GetEnvironment() != commonv1.Environment_ENVIRONMENT_STAGING {
			t.Errorf("request = %v", req)
		}
		return &configv1.GetSecretResponse{Value: "tok", Found: true}, nil
	})
	if v, found, err := w.ResolveSecret(inbound, "mcp_credential.k1", "u-7", time.Second); v != "tok" || !found || err != nil {
		t.Errorf("ResolveSecret = %q, %v, %v", v, found, err)
	}

	w = watcher(func(ctx context.Context, _ *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error) {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	})
	if _, _, err := w.ResolveSecret(inbound, "mcp_credential.k1", "u-7", time.Millisecond); err == nil || err.Error() != "GetSecret deadline exceeded after 0.0s" {
		t.Errorf("deadline error = %v", err)
	}

	denied := status.Error(codes.PermissionDenied, "nope")
	w = watcher(func(context.Context, *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error) {
		return nil, denied
	})
	if _, _, err := w.ResolveSecret(inbound, "k", "", time.Second); err != denied {
		t.Errorf("error = %v, want the peer's status unchanged", err)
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
			if !strings.HasPrefix(msg, "ingest: ") || !strings.Contains(msg, `"ingest.any.key"`) || !strings.Contains(msg, `"any.key"`) {
				t.Fatalf("panic = %q, want the ingest: prefix naming ingest.any.key and any.key", msg)
			}
		}()
		MustSnapshotWatcher("ingest", map[string]*configv1.ConfigValue{"ingest.any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
		t.Fatal("a prefixed key must panic")
	}()
	w := MustSnapshotWatcher("ingest", map[string]*configv1.ConfigValue{"any.key": {Value: &configv1.ConfigValue_IntVal{IntVal: 7}}})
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

func TestWatcher_SubscribesToIngestNamespaceWithIngestClientID(t *testing.T) {
	client := requestClient{reqs: make(chan *configv1.WatchConfigRequest, 1)}
	newWatcher(client, "ingest", commonv1.Environment_ENVIRONMENT_STAGING)

	select {
	case req := <-client.reqs:
		if req.GetNamespace() != "ingest" {
			t.Errorf("namespace = %q, want ingest", req.GetNamespace())
		}
		if !strings.HasPrefix(req.GetClientId(), "ingest-") {
			t.Errorf("client_id = %q, want the ingest- prefix", req.GetClientId())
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
	w := newWatcher(idleClient{}, "ingest", commonv1.Environment_ENVIRONMENT_STAGING)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := w.WaitForSnapshot(ctx); err == nil {
		t.Fatal("WaitForSnapshot returned nil with no snapshot delivered")
	}
}
