// Package service implements IdentityService. The order of the checks, every status text, log line
// and metric reason in it is matched on by callers, tests or dashboards.
package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	_ "google.golang.org/grpc/encoding/gzip" // callers may compress their requests
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/audit"
	"github.com/xstockstrat/identity/internal/caller"
	"github.com/xstockstrat/identity/internal/config"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/token"
	"github.com/xstockstrat/identity/internal/wire"
)

// Store is the part of *repository.Repo the handlers use.
type Store interface {
	PasswordUserByEmail(ctx context.Context, email string) (*repository.PasswordUser, error)
	PasswordUserByID(ctx context.Context, userID string) (*repository.PasswordUser, error)
	InsertRefreshToken(ctx context.Context, userID, tokenHash string, ttlSeconds int64, clientID *string) error
	RevokeRefreshTokens(ctx context.Context, userID string) error
	RotateRefreshToken(ctx context.Context, tokenHash string, touchLastUsed bool, successor repository.Successor) (*repository.RotatedRow, error)
	RedeemAuthCode(ctx context.Context, codeHash, userID, clientID string, successor repository.Successor) error

	InsertOAuthClient(ctx context.Context, clientID string, redirectURIs []string, clientName string) error
	OAuthClient(ctx context.Context, clientID string) (*repository.ClientRow, error)
	ClientRedirectURIs(ctx context.Context, clientID string) ([]*string, error)
	InsertAuthCode(ctx context.Context, c repository.NewAuthCode) error
	AuthCode(ctx context.Context, codeHash string) (*repository.AuthCodeRow, error)
	AuthorizedApps(ctx context.Context, userID string) ([]repository.AppRow, error)
	RevokeAuthorizedApp(ctx context.Context, userID, clientID string) error

	UserMetadata(ctx context.Context, userID string) (*repository.MetadataRow, error)
	UpdateUserMetadata(ctx context.Context, userID string, phone, displayName, metadataJSON *string) (*repository.MetadataRow, error)

	InsertUser(ctx context.Context, email, passwordHash string, roles []string) (*repository.UserRow, error)
	ListUsers(ctx context.Context) ([]repository.UserRow, error)
	User(ctx context.Context, userID string) (*repository.UserRow, error)
	UpdatePasswordHash(ctx context.Context, userID, passwordHash string) (string, error)
	SetUserRoles(ctx context.Context, userID string, roles []string, hasAdmin bool) (*repository.UserRow, error)
	SetUserActive(ctx context.Context, userID string, active bool) (*repository.UserRow, error)
	UserExists(ctx context.Context, userID string) (bool, error)
	AdminUserIDs(ctx context.Context) ([]string, error)

	ResolveExternalIdentity(ctx context.Context, issuer, subject string) (*repository.ExternalIdentityRow, error)
	SessionUser(ctx context.Context, userID string) (*repository.SessionUserRow, error)
	InsertLink(ctx context.Context, issuer, subject, userID string) (string, error)
	LinkIssuers(ctx context.Context, userID string) ([]string, error)
}

type Server struct {
	identityv1.UnimplementedIdentityServiceServer
	store Store
	cfg   *config.Watcher
	audit audit.Appender
	now   func() time.Time

	secretMissing sync.Once
}

func New(store Store, cfg *config.Watcher, appender audit.Appender, now func() time.Time) *Server {
	return &Server{store: store, cfg: cfg, audit: appender, now: now}
}

var (
	// The platform's clients ping every 30 s with no open call: the default policy answers that with
	// GOAWAY too_many_pings.
	keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}
	// No idle limit: the callers hold their channels open and expect no GOAWAY.
	keepaliveParams = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}
)

func NewGRPCServer(creds credentials.TransportCredentials, identity identityv1.IdentityServiceServer) (*grpc.Server, *health.Server) {
	server := grpc.NewServer(
		grpc.Creds(creds),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.UnaryInterceptor(Detach),
		grpc.KeepaliveEnforcementPolicy(keepaliveEnforcement),
		grpc.KeepaliveParams(keepaliveParams),
	)
	identityv1.RegisterIdentityServiceServer(server, identity)
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	return server, healthServer
}

// Detach lets a handler finish when its caller hangs up or its deadline passes: a password reset
// must not stop between the new hash, the session revocation and the audit event.
func Detach(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	return handler(context.WithoutCancel(ctx), req)
}

func headers(ctx context.Context) metadata.MD {
	md, _ := metadata.FromIncomingContext(ctx)
	return md
}

// adminGate runs before any validation, reads included: a caller without the scope learns nothing.
func adminGate(ctx context.Context) error {
	if !caller.HasAdminScope(headers(ctx)) {
		return status.Error(codes.PermissionDenied, "admin scope required")
	}
	return nil
}

func invalidArgument(message string) error { return status.Error(codes.InvalidArgument, message) }

func internal(err error) error { return status.Error(codes.Internal, repository.ErrorText(err)) }

// logged reports err under the RPC's name and answers INTERNAL with its text.
func logged(ctx context.Context, rpc string, err error) error {
	logFailure(ctx, rpc, err)
	return internal(err)
}

func logFailure(ctx context.Context, rpc string, err error) {
	slog.ErrorContext(ctx, rpc+" failed", "error", repository.ErrorText(err))
}

// mapDBError is for CreateUser and the metadata RPCs only: elsewhere a constraint violation is INTERNAL.
func mapDBError(err error) error {
	switch {
	case repository.IsUniqueViolation(err):
		return status.Error(codes.AlreadyExists, "user already exists")
	case repository.IsCheckViolation(err):
		return invalidArgument("metadata exceeds 8KB limit")
	default:
		return internal(err)
	}
}

type minted struct {
	accessToken string
	expiresIn   int64
	issuedAt    int64
	expiresAt   int64
}

// mint passes a nil audience for first-party sessions only.
func (s *Server) mint(userID, email string, roles []*string, audience *string) (minted, error) {
	secret, err := token.Secret()
	if err != nil {
		return minted{}, err
	}
	m := minted{expiresIn: s.cfg.AccessTTLSeconds()}
	m.accessToken, m.issuedAt, m.expiresAt = token.Mint(secret, token.MintClaims{
		UserID: userID, Email: email, Roles: wire.NonNull(roles), Audience: audience,
	}, s.now(), m.expiresIn)
	return m, nil
}

// refreshToken is a new raw token with the Successor that stores its hash.
func (s *Server) refreshToken() (raw *string, successor repository.Successor) {
	raw = new(string)
	return raw, func() (string, int64) {
		*raw = credential.NewRefreshToken()
		return credential.SHA256Hex(*raw), s.cfg.RefreshTTLSeconds()
	}
}

// issueRefreshToken stores a first-party refresh token.
func (s *Server) issueRefreshToken(ctx context.Context, userID string) (string, error) {
	raw, successor := s.refreshToken()
	hash, ttl := successor()
	return *raw, s.store.InsertRefreshToken(ctx, userID, hash, ttl, nil)
}

func session(m minted, refreshToken, userID, email string, roles []*string) (*identityv1.AuthTokenResponse, error) {
	issuedAt, err := wire.SecondsToTimestamp(float64(m.issuedAt))
	if err != nil {
		return nil, internal(err)
	}
	expiresAt, err := wire.SecondsToTimestamp(float64(m.expiresAt))
	if err != nil {
		return nil, internal(err)
	}
	return &identityv1.AuthTokenResponse{
		AccessToken:  m.accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
		Claims: &identityv1.TokenClaims{
			UserId: userID, Email: email, Roles: wire.NonNull(roles), IssuedAt: issuedAt, ExpiresAt: expiresAt,
		},
	}, nil
}

func oauthTokens(m minted, refreshToken string) *identityv1.OAuthTokenResponse {
	return &identityv1.OAuthTokenResponse{AccessToken: m.accessToken, TokenType: "Bearer", ExpiresIn: m.expiresIn, RefreshToken: refreshToken}
}
