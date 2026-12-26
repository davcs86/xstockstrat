package config

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/ingest/internal/mtls"
)

// ServiceName is ingest's name in ledger events and alerts.
const ServiceName = "xstockstrat-ingest"

// InternalCallerID must match config's GetSecret allow-list grant for the mcp_credential. key prefix.
const InternalCallerID = "ingest"

// Config holds all environment-sourced configuration for xstockstrat-ingest.
type Config struct {
	GRPCPort           string
	ConfigEndpoint     string
	MarketdataEndpoint string
	LedgerEndpoint     string
	NotifyEndpoint     string
	DatabaseURL        string
	ApplicationEnv     string
}

// LoadFromEnv reads configuration from environment variables with sane defaults.
func LoadFromEnv() *Config {
	return &Config{
		GRPCPort:           getEnv("GRPC_PORT", "50055"),
		ConfigEndpoint:     getEnv("CONFIG_ENDPOINT", "xstockstrat-config:50060"),
		MarketdataEndpoint: getEnv("MARKETDATA_ENDPOINT", "xstockstrat-marketdata:50053"),
		LedgerEndpoint:     getEnv("LEDGER_ENDPOINT", "xstockstrat-ledger:50057"),
		NotifyEndpoint:     getEnv("NOTIFY_ENDPOINT", "xstockstrat-notify:50059"),
		DatabaseURL:        getEnv("DATABASE_URL", ""),
		ApplicationEnv:     getEnv("APPLICATION_ENV", "development"),
	}
}

// Watcher subscribes to xstockstrat-config via WatchConfig (watchcore.go) and serves the latest
// values; it reconnects on stream error, missed liveness or a clean EOF.
type Watcher struct {
	watchCore
	namespace   string
	client      configv1.ConfigServiceClient
	environment commonv1.Environment
}

// NewWatcher dials the config service and starts the background watch loop. applicationEnv
// scopes every request to this deployment's rows, not the dev/all default.
func NewWatcher(endpoint, namespace, applicationEnv string) (*Watcher, error) {
	creds, err := mtls.ClientConfig("xstockstrat-config")
	if err != nil {
		return nil, fmt.Errorf("mtls config: %w", err)
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(creds), watchKeepalive)
	if err != nil {
		return nil, fmt.Errorf("dial config service %s: %w", endpoint, err)
	}
	return newWatcher(configv1.NewConfigServiceClient(conn), namespace, resolveEnvironment(applicationEnv)), nil
}

// newWatcher starts the watch loop on an already-built client (no dial).
func newWatcher(client configv1.ConfigServiceClient, namespace string, env commonv1.Environment, opts ...Option) *Watcher {
	w := &Watcher{namespace: namespace, client: client, environment: env}
	w.start([]string{namespace}, func(ctx context.Context, ns string) (grpc.ServerStreamingClient[configv1.ConfigSnapshot], error) {
		return client.WatchConfig(ctx, &configv1.WatchConfigRequest{
			Namespace:   ns,
			ClientId:    fmt.Sprintf("ingest-%d", os.Getpid()),
			Environment: env,
		})
	}, opts...)
	return w
}

// resolveEnvironment maps ApplicationEnv to the proto Environment enum; non-"production" → staging.
func resolveEnvironment(applicationEnv string) commonv1.Environment {
	if applicationEnv == "production" {
		return commonv1.Environment_ENVIRONMENT_PRODUCTION
	}
	return commonv1.Environment_ENVIRONMENT_STAGING
}

// MustSnapshotWatcher serves a fixed, already-delivered snapshot with no network I/O, for tests in
// other packages. A key spelled with its own "<ns>." panics: a stale fixture would match the default.
func MustSnapshotWatcher(ns string, values map[string]*configv1.ConfigValue) *Watcher {
	for k := range values {
		if strings.HasPrefix(k, ns+".") {
			panic(fmt.Sprintf("ingest: config snapshot key %q must be the relative %q", k, strings.TrimPrefix(k, ns+".")))
		}
	}
	w := &Watcher{namespace: ns}
	w.ApplyUpdate(ns, &configv1.ConfigSnapshot{Namespace: ns, UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: values})
	return w
}

// SplitCredentialsRef splits on the FIRST dot: the key itself contains dots.
func SplitCredentialsRef(ref string) (namespace, key string) {
	namespace, key, _ = strings.Cut(ref, ".")
	return namespace, key
}

// ResolveSecret reads one encrypted secret. userID is an exact scope: "" reads only the global row.
// found=false means the key is unset. No error names the key.
func (w *Watcher) ResolveSecret(ctx context.Context, key, userID string, timeout time.Duration) (value string, found bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-internal-caller", InternalCallerID))
	resp, err := w.client.GetSecret(ctx, &configv1.GetSecretRequest{
		Namespace:   w.namespace,
		Key:         key,
		Environment: w.environment,
		UserId:      userID,
	})
	if status.Code(err) == codes.DeadlineExceeded {
		return "", false, fmt.Errorf("GetSecret deadline exceeded after %.1fs", timeout.Seconds())
	}
	if err != nil {
		return "", false, err
	}
	return resp.GetValue(), resp.GetFound(), nil
}

// The getters below are read per use, never cached: every key is live.

func (w *Watcher) BackfillMaxConcurrentJobs() int {
	return intPositive(w, "backfill.max_concurrent_jobs", 3)
}

func (w *Watcher) BackfillRetryOnFailure() bool {
	return w.GetBool("backfill.retry_on_failure", true)
}

// BackfillMaxRetryAttempts honours a stored 0 (no retries).
func (w *Watcher) BackfillMaxRetryAttempts() int {
	return int(w.GetInt("backfill.max_retry_attempts", 3))
}

func (w *Watcher) BackfillChunkMaxBars() int {
	return intPositive(w, "backfill.chunk_max_bars", 200000)
}

func (w *Watcher) BackfillChunkWindowDays() int {
	return intPositive(w, "backfill.chunk_window_days", 90)
}

func (w *Watcher) BackfillMaxConcurrentChunks() int {
	return intPositive(w, "backfill.max_concurrent_chunks", 3)
}

func (w *Watcher) WebhookSweepInterval() time.Duration {
	return seconds(intPositive(w, "backfill.webhook_sweep_interval_seconds", 60))
}

func (w *Watcher) SelfServeMaxRangeDays() int {
	return intPositive(w, "backfill.self_serve_max_range_days", 730)
}

// DedupWindowHours honours a stored 0 (dedup window disabled).
func (w *Watcher) DedupWindowHours() int64 {
	return w.GetInt("signals.dedup_window_hours", 24)
}

func (w *Watcher) MCPPollInterval() time.Duration {
	return seconds(intPositive(w, "mcp_client.poll_interval_seconds", 300))
}

func (w *Watcher) MCPRequestTimeout() time.Duration {
	return seconds(intPositive(w, "mcp_client.request_timeout_seconds", 30))
}

// intPositive reads a stored value <= 0 as the default: a zero limit deadlocks and a zero wait busy-loops.
func intPositive(w *Watcher, key string, def int64) int {
	v := w.GetInt(key, def)
	if v <= 0 {
		v = def
	}
	return int(v)
}

// seconds saturates instead of overflowing into a negative wait.
func seconds(n int) time.Duration {
	const maxSeconds = int(1<<63-1) / int(time.Second)
	return time.Duration(min(n, maxSeconds)) * time.Second
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
