package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/caller"
	"github.com/xstockstrat/identity/internal/config"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/telemetry"
	"github.com/xstockstrat/identity/internal/wire"
)

// peerSANs names the only callers of each RPC below, by certificate. No header is an alternative.
var peerSANs = map[string][]string{
	"ListAdminUserIds":         {"xstockstrat-notify"},
	"ResolveExternalIdentity":  {"xstockstrat-ui", "xstockstrat-agent"},
	"IssueSessionForUser":      {"xstockstrat-ui"},
	"LinkExternalIdentity":     {"xstockstrat-ui"},
	"GetExternalIdentityLinks": {"xstockstrat-ui"},
}

// The refusals are all FAILED_PRECONDITION; the UI and the agent match on the texts
// (scripts/testdata/oidc-issuer-vectors.json).
const (
	refusalNotLinked          = "not linked"
	refusalAccountInactive    = "account inactive"
	refusalSSODisabled        = "sso disabled"
	refusalInvalidCredentials = "invalid credentials"
	refusalLinkDisabled       = "link disabled"
)

func refused(text string) error { return status.Error(codes.FailedPrecondition, text) }

// peerGate runs before anything else is read.
func peerGate(ctx context.Context, rpc string) error {
	if caller.HasPeerSAN(ctx, peerSANs[rpc]...) {
		return nil
	}
	return status.Error(codes.PermissionDenied, "peer not authorized for "+rpc)
}

// ssoGate: without an issuer in play there is no SSO session to resolve or issue.
func (s *Server) ssoGate(ctx context.Context) error {
	if s.cfg.AuthMode(ctx) == config.AuthModeLocal {
		return refused(refusalSSODisabled)
	}
	return nil
}

func (s *Server) ListAdminUserIds(ctx context.Context, _ *identityv1.ListAdminUserIdsRequest) (*identityv1.ListAdminUserIdsResponse, error) {
	if err := peerGate(ctx, "ListAdminUserIds"); err != nil {
		return nil, err
	}
	ids, err := s.store.AdminUserIDs(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "admin directory lookup failed")
	}
	return &identityv1.ListAdminUserIdsResponse{UserIds: ids}, nil
}

func (s *Server) ResolveExternalIdentity(ctx context.Context, req *identityv1.ResolveExternalIdentityRequest) (*identityv1.ResolveExternalIdentityResponse, error) {
	if err := peerGate(ctx, "ResolveExternalIdentity"); err != nil {
		return nil, err
	}
	if req.Issuer == "" || req.Subject == "" {
		return nil, invalidArgument("issuer and subject required")
	}
	if err := s.ssoGate(ctx); err != nil {
		return nil, err
	}
	row, err := s.store.ResolveExternalIdentity(ctx, req.Issuer, req.Subject)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return nil, refused(refusalNotLinked)
	case err != nil:
		logFailure(ctx, "resolveExternalIdentity", err)
		return nil, status.Error(codes.Internal, "resolve failed")
	case !row.IsActive:
		return nil, refused(refusalAccountInactive)
	}
	return &identityv1.ResolveExternalIdentityResponse{UserId: row.UserID, Roles: wire.StringsToRoles(row.Roles), IsActive: true}, nil
}

func (s *Server) IssueSessionForUser(ctx context.Context, req *identityv1.IssueSessionForUserRequest) (*identityv1.AuthTokenResponse, error) {
	if err := peerGate(ctx, "IssueSessionForUser"); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("userId required")
	}
	if err := s.ssoGate(ctx); err != nil {
		return nil, err
	}
	failed := func(err error) error {
		logFailure(ctx, "issueSessionForUser", err)
		return status.Error(codes.Internal, "session issue failed")
	}
	user, err := s.store.SessionUser(ctx, req.UserId)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return nil, status.Error(codes.NotFound, "user not found")
	case err != nil:
		return nil, failed(err)
	case !user.IsActive:
		return nil, refused(refusalAccountInactive)
	}
	m, err := s.mint(user.UserID, user.Email, user.Roles, nil)
	if err != nil {
		return nil, failed(err)
	}
	refreshToken, err := s.issueRefreshToken(ctx, user.UserID)
	if err != nil {
		return nil, failed(err)
	}
	return session(m, refreshToken, user.UserID, user.Email, user.Roles)
}

func (s *Server) LinkExternalIdentity(ctx context.Context, req *identityv1.LinkExternalIdentityRequest) (*identityv1.LinkExternalIdentityResponse, error) {
	if err := peerGate(ctx, "LinkExternalIdentity"); err != nil {
		return nil, err
	}
	if req.UserId == "" || req.Issuer == "" || req.Subject == "" || req.Password == "" {
		return nil, invalidArgument("userId, issuer, subject and password required")
	}
	refuse := func(reason, text string) error {
		telemetry.RecordLinkFailure(ctx, reason)
		return refused(text)
	}
	if s.cfg.AuthMode(ctx) != config.AuthModeBoth {
		return nil, refuse("link_disabled", refusalLinkDisabled)
	}
	failed := func(err error) error {
		telemetry.RecordLinkFailure(ctx, "internal")
		logFailure(ctx, "linkExternalIdentity", err)
		return status.Error(codes.Internal, "link failed")
	}
	user, err := s.store.PasswordUserByID(ctx, req.UserId)
	verdict, err := checkPassword(user, err, req.Password)
	switch {
	case err != nil:
		return nil, failed(err)
	case verdict == inactiveUser:
		return nil, refuse("inactive", refusalAccountInactive)
	case verdict != accepted:
		return nil, refuse("invalid_credentials", refusalInvalidCredentials)
	}
	refusal, err := s.store.InsertLink(ctx, req.Issuer, req.Subject, req.UserId)
	if err != nil {
		return nil, failed(err)
	}
	switch refusal {
	case "":
	case repository.RefusalAccountLinked:
		return nil, refuse("already_linked", refusal)
	default:
		return nil, refuse("already_linked_issuer", refusal)
	}
	// Unlike the admin events, a slow ledger must not hold back the user who is linking.
	go s.audit.Append(ctx, "identity.external.linked", req.UserId, headers(ctx), map[string]any{
		"user_id": req.UserId, "issuer": req.Issuer, "outcome": "linked",
	})
	return &identityv1.LinkExternalIdentityResponse{}, nil
}

func (s *Server) GetExternalIdentityLinks(ctx context.Context, req *identityv1.GetExternalIdentityLinksRequest) (*identityv1.GetExternalIdentityLinksResponse, error) {
	if err := peerGate(ctx, "GetExternalIdentityLinks"); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("userId required")
	}
	issuers, err := s.store.LinkIssuers(ctx, req.UserId)
	if err != nil {
		logFailure(ctx, "getExternalIdentityLinks", err)
		return nil, status.Error(codes.Internal, "link lookup failed")
	}
	return &identityv1.GetExternalIdentityLinksResponse{Issuers: issuers}, nil
}
