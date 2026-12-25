package config

import (
	"context"
	"fmt"
	"os"
	"strings"

	"google.golang.org/grpc"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/ledger/internal/mtls"
)

// Config holds all environment-sourced configuration for xstockstrat-ledger.
type Config struct {
	GRPCPort       string
	ConfigEndpoint string
	DatabaseURL    string
	DatabaseCACert string
	ApplicationEnv string
}

// LoadFromEnv reads configuration from environment variables with sane defaults.
func LoadFromEnv() *Config {
	return &Config{
		GRPCPort:       getEnv("GRPC_PORT", "50057"),
		ConfigEndpoint: getEnv("CONFIG_ENDPOINT", "xstockstrat-config:50060"),
		DatabaseURL:    getEnv("DATABASE_URL", ""),
		DatabaseCACert: getEnv("DATABASE_CA_CERT", ""),
		ApplicationEnv: getEnv("APPLICATION_ENV", "development"),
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
// scopes every WatchConfig request to this deployment's rows, not the dev/all default.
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
			ClientId:    fmt.Sprintf("go-ledger-%d", os.Getpid()),
			Environment: env,
			// trading_mode is ignored by the config server (paper/live derives from environment);
			// user_id left empty — this service subscribes at global scope.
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
			panic(fmt.Sprintf("ledger: config snapshot key %q must be the relative %q", k, strings.TrimPrefix(k, ns+".")))
		}
	}
	w := &Watcher{namespace: ns}
	w.ApplyUpdate(ns, &configv1.ConfigSnapshot{Namespace: ns, UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: values})
	return w
}

// StreamResolveTimeoutKey bounds one trimmed-row resolve on the listener connection, in milliseconds.
const StreamResolveTimeoutKey = "stream.resolve_timeout_ms"

// StreamResolveTimeoutMs must be called per use, never cached: the key is live.
func (w *Watcher) StreamResolveTimeoutMs() int {
	v := w.GetInt(StreamResolveTimeoutKey, 2000)
	if v <= 0 {
		return 2000
	}
	return int(v)
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
