// Package service serves ConfigService. It only orchestrates reads and writes: every rule lives in a
// package that is tested without a server.
package service

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/authz"
	"github.com/xstockstrat/config/internal/feed"
	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/secret"
	"github.com/xstockstrat/config/internal/value"
)

// Feed is the snapshot side of the service.
type Feed interface {
	Watch(ctx context.Context, req feed.Request, send feed.Send) error
	Resolve(ctx context.Context, namespace, environment, userID string) (*value.Namespace, error)
}

// Repo is the row side of the service; userID "" is the global scope.
type Repo interface {
	Siblings(ctx context.Context, environment string, fqns []string) ([]rules.SiblingRow, error)
	SecretFlag(ctx context.Context, namespace, key, environment, userID string) (*bool, error)
	SecretBlob(ctx context.Context, namespace, key, environment, userID string) ([]byte, error)
	Upsert(ctx context.Context, d *rules.Decision, blob []byte) error
	Announce(ctx context.Context, payload string) error
	Keys(ctx context.Context, namespace, environment, userID string) ([]rules.KeyRow, error)
}

type Server struct {
	configv1.UnimplementedConfigServiceServer

	feed Feed
	repo Repo
	now  func() time.Time
}

func New(feed Feed, repo Repo, now func() time.Time) *Server {
	return &Server{feed: feed, repo: repo, now: now}
}

// WatchConfig does not bind user_id to the caller: services subscribe without an identity.
func (s *Server) WatchConfig(req *configv1.WatchConfigRequest, stream grpc.ServerStreamingServer[configv1.ConfigSnapshot]) error {
	ctx := stream.Context()
	watch := feed.Request{
		Namespace:   req.GetNamespace(),
		Environment: value.Environment(req.GetEnvironment()),
		UserID:      req.GetUserId(),
		ClientID:    req.GetClientId(),
		TraceID:     authz.FromContext(ctx).TraceID,
	}
	slog.InfoContext(ctx, "New WatchConfig subscriber",
		"namespace", watch.Namespace, "clientId", watch.ClientID, "env", watch.Environment, "userId", watch.UserID)
	return streamStatus(s.feed.Watch(ctx, watch, stream.Send))
}

func (s *Server) GetConfig(ctx context.Context, req *configv1.GetConfigRequest) (*configv1.ConfigSnapshot, error) {
	namespace, environment := req.GetNamespace(), value.Environment(req.GetEnvironment())
	userID := authz.FromContext(ctx).BoundReadUserID(req.GetUserId())
	ns, err := s.feed.Resolve(ctx, namespace, environment, userID)
	if err != nil {
		slog.ErrorContext(ctx, "getConfig failed", "namespace", namespace, "env", environment, "userId", userID, "error", err.Error())
		return nil, internal(err)
	}
	current, err := ns.Current()
	if err != nil {
		return nil, internal(err)
	}
	return current, nil
}

func (s *Server) ListKeys(ctx context.Context, req *configv1.ListKeysRequest) (*configv1.ListKeysResponse, error) {
	userID := authz.FromContext(ctx).BoundReadUserID(req.GetUserId())
	rows, err := s.repo.Keys(ctx, req.GetNamespace(), value.Environment(req.GetEnvironment()), userID)
	if err != nil {
		return nil, internal(err)
	}
	keys := make([]*configv1.ConfigKeyMeta, len(rows))
	for i, row := range rows {
		keys[i] = rules.KeyMeta(req.GetNamespace(), row)
	}
	return &configv1.ListKeysResponse{Keys: keys}, nil
}

// GetSecret is the only way plaintext leaves the service. An unset secret is not an error; one that
// cannot be decrypted is, so that it is never mistaken for unset.
func (s *Server) GetSecret(ctx context.Context, req *configv1.GetSecretRequest) (*configv1.GetSecretResponse, error) {
	caller := authz.FromContext(ctx)
	if refusal := rules.AdmitSecret(req, caller); refusal != nil {
		return nil, refuse(ctx, refusal)
	}
	namespace, key, environment := req.GetNamespace(), req.GetKey(), value.Environment(req.GetEnvironment())
	about := []any{"callerId", rules.LogID(caller.Internal), "namespace", namespace, "key", key}

	blob, err := s.repo.SecretBlob(ctx, namespace, key, environment, req.GetUserId())
	if err != nil {
		slog.ErrorContext(ctx, "GetSecret DB error", append(about, "error", err.Error())...)
		return nil, internal(err)
	}
	if len(blob) == 0 {
		slog.InfoContext(ctx, "GetSecret served", append(about, "found", false)...)
		return &configv1.GetSecretResponse{}, nil
	}
	plaintext, err := decrypt(blob)
	if err != nil {
		slog.ErrorContext(ctx, "GetSecret decrypt failed", "namespace", namespace, "key", key, "env", environment, "userId", rules.OrNull(req.GetUserId()))
		return nil, status.Error(codes.Internal, "secret decrypt failed")
	}
	slog.InfoContext(ctx, "GetSecret served", append(about, "found", true)...)
	return &configv1.GetSecretResponse{Value: plaintext, Found: true}, nil
}

func decrypt(blob []byte) (string, error) {
	key, err := secret.LoadKey()
	if err != nil {
		return "", err
	}
	return secret.Decrypt(key, blob)
}
