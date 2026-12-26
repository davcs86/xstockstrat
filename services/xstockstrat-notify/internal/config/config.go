package config

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/notify/internal/mtls"
)

// Config holds all environment-sourced configuration for xstockstrat-notify.
type Config struct {
	GRPCPort       string
	ConfigEndpoint string
	// IdentityEndpoint has no default: unset disables untargeted Web Push.
	IdentityEndpoint string
	DatabaseURL      string
	DatabaseCACert   string
	ApplicationEnv   string
}

// LoadFromEnv reads configuration from environment variables with sane defaults.
func LoadFromEnv() *Config {
	return &Config{
		GRPCPort:         getEnv("GRPC_PORT", "50059"),
		ConfigEndpoint:   getEnv("CONFIG_ENDPOINT", "xstockstrat-config:50060"),
		IdentityEndpoint: getEnv("IDENTITY_ENDPOINT", ""),
		DatabaseURL:      getEnv("DATABASE_URL", ""),
		DatabaseCACert:   getEnv("DATABASE_CA_CERT", ""),
		ApplicationEnv:   getEnv("APPLICATION_ENV", "development"),
	}
}

// Watcher subscribes to xstockstrat-config via WatchConfig (watchcore.go) and serves the latest
// values; it reconnects on stream error, missed liveness or a clean EOF.
type Watcher struct {
	watchCore
	namespace   string
	client      configv1.ConfigServiceClient
	environment commonv1.Environment
	version     atomic.Pointer[string]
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
		stream, err := client.WatchConfig(ctx, &configv1.WatchConfigRequest{
			Namespace:   ns,
			ClientId:    fmt.Sprintf("go-notify-%d", os.Getpid()),
			Environment: env,
			// trading_mode is ignored by the config server (paper/live derives from environment);
			// user_id left empty — this service subscribes at global scope.
		})
		if err != nil {
			return nil, err
		}
		return &snapshotStream{ServerStreamingClient: stream, version: &w.version}, nil
	}, opts...)
	return w
}

// snapshotStream applies every message as a whole snapshot: the config server's delta always carries
// the full namespace, so a key it no longer holds must fall back to its default.
type snapshotStream struct {
	grpc.ServerStreamingClient[configv1.ConfigSnapshot]
	version *atomic.Pointer[string]
}

// Recv records the version before the core applies the update: the readiness signal fires before the
// core's own hooks run.
func (s *snapshotStream) Recv() (*configv1.ConfigSnapshot, error) {
	snap, err := s.ServerStreamingClient.Recv()
	if err != nil {
		return nil, err
	}
	v := snap.GetVersion()
	s.version.Store(&v)
	if snap.GetUpdateType() == configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_DELTA {
		snap.UpdateType = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT
	}
	return snap, nil
}

// Version is the version of the last received snapshot, "" before the first one.
func (w *Watcher) Version() string {
	if v := w.version.Load(); v != nil {
		return *v
	}
	return ""
}

// Fixed invariant (F-07): the deadline of one GetSecret call.
const secretDeadline = 2 * time.Second

// ResolveSecret fetches one decrypted secret of this environment. The config service grants the
// caller id "notify" exactly commsgun.app_key, pinned to this service's certificate.
func (w *Watcher) ResolveSecret(ctx context.Context, key string) (value string, found bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, secretDeadline)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-internal-caller", "notify"))
	resp, err := w.client.GetSecret(ctx, &configv1.GetSecretRequest{
		Namespace:   w.namespace,
		Key:         key,
		Environment: w.environment,
	})
	if err != nil {
		return "", false, err
	}
	return resp.GetValue(), resp.GetFound(), nil
}

// EnvironmentName is the deployment name a webhook receiver sees.
func EnvironmentName(applicationEnv string) string {
	if resolveEnvironment(applicationEnv) == commonv1.Environment_ENVIRONMENT_PRODUCTION {
		return "production"
	}
	return "staging"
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
			panic(fmt.Sprintf("notify: config snapshot key %q must be the relative %q", k, strings.TrimPrefix(k, ns+".")))
		}
	}
	w := &Watcher{namespace: ns}
	w.ApplyUpdate(ns, &configv1.ConfigSnapshot{Namespace: ns, UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: values})
	return w
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
