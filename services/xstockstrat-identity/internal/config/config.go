package config

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"google.golang.org/grpc"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/identity/internal/mtls"
)

// Config holds the environment-sourced configuration. JWT_SECRET is not here: it is read per use.
type Config struct {
	GRPCPort       string
	ConfigEndpoint string
	LedgerEndpoint string
	DatabaseURL    string
	DatabaseCACert string
	ApplicationEnv string
}

func LoadFromEnv() *Config {
	return &Config{
		GRPCPort:       getEnv("GRPC_PORT", "50058"),
		ConfigEndpoint: getEnv("CONFIG_ENDPOINT", "xstockstrat-config:50060"),
		LedgerEndpoint: getEnv("LEDGER_ENDPOINT", "xstockstrat-ledger:50057"),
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

	invalidModes sync.Map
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
			ClientId:    fmt.Sprintf("go-identity-%d", os.Getpid()),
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
			panic(fmt.Sprintf("identity: config snapshot key %q must be the relative %q", k, strings.TrimPrefix(k, ns+".")))
		}
	}
	w := &Watcher{namespace: ns}
	w.ApplyUpdate(ns, &configv1.ConfigSnapshot{Namespace: ns, UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: values})
	return w
}

// The three readers below must be called per use, never cached: the keys are live.

func (w *Watcher) AccessTTLSeconds() int64 {
	return w.GetInt("jwt.access_ttl_seconds", 900)
}

func (w *Watcher) RefreshTTLSeconds() int64 {
	return w.GetInt("jwt.refresh_ttl_seconds", 2592000)
}

const (
	AuthModeLocal = "local"
	AuthModeBoth  = "both"
	AuthModeOIDC  = "oidc"
)

// AuthMode is the deployment's login mode; an unknown stored value reads as local and is logged once.
func (w *Watcher) AuthMode(ctx context.Context) string {
	switch v := w.GetString("auth.mode", "local"); v {
	case AuthModeLocal, AuthModeBoth, AuthModeOIDC:
		return v
	default:
		if _, logged := w.invalidModes.LoadOrStore(v, true); !logged {
			slog.WarnContext(ctx, "auth_mode_invalid", "value", v)
		}
		return AuthModeLocal
	}
}

// WatchAuthMode reports an invalid auth.mode when it arrives, not at the next login.
func (w *Watcher) WatchAuthMode(ctx context.Context) {
	w.AuthMode(ctx)
	w.OnChange(func(string, string) { w.AuthMode(ctx) })
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
