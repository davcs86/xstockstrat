package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/telemetry"
	"github.com/xstockstrat/identity/internal/wire"
)

func (s *Server) RegisterOAuthClient(ctx context.Context, req *identityv1.RegisterOAuthClientRequest) (*identityv1.OAuthClient, error) {
	if len(req.RedirectUris) == 0 {
		return nil, invalidArgument("at least one redirect_uri is required")
	}
	for _, uri := range req.RedirectUris {
		if !strings.HasPrefix(uri, "https://") {
			return nil, invalidArgument("redirect_uris must use https")
		}
	}
	clientID := credential.NewClientID()
	if err := s.store.InsertOAuthClient(ctx, clientID, req.RedirectUris, req.ClientName); err != nil {
		return nil, logged(ctx, "registerOAuthClient", err)
	}
	slog.InfoContext(ctx, "OAuth client registered", "clientId", clientID)
	return &identityv1.OAuthClient{
		ClientId: clientID, RedirectUris: req.RedirectUris, ClientName: req.ClientName, CreatedAt: wire.Timestamp(s.now()),
	}, nil
}

func (s *Server) GetOAuthClient(ctx context.Context, req *identityv1.GetOAuthClientRequest) (*identityv1.OAuthClient, error) {
	if req.ClientId == "" {
		return nil, invalidArgument("client_id required")
	}
	c, err := s.store.OAuthClient(ctx, req.ClientId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "client not found")
	}
	if err != nil {
		return nil, internal(err)
	}
	return &identityv1.OAuthClient{
		ClientId: c.ClientID, RedirectUris: wire.NonNull(c.RedirectURIs), ClientName: textOr(c.ClientName, ""), CreatedAt: wire.Timestamp(c.CreatedAt),
	}, nil
}

func textOr(s *string, def string) string {
	if s == nil {
		return def
	}
	return *s
}

func (s *Server) IssueAuthCode(ctx context.Context, req *identityv1.IssueAuthCodeRequest) (*identityv1.IssueAuthCodeResponse, error) {
	if req.UserId == "" || req.ClientId == "" || req.RedirectUri == "" || req.CodeChallenge == "" {
		return nil, invalidArgument("user_id, client_id, redirect_uri, code_challenge required")
	}
	registered, err := s.store.ClientRedirectURIs(ctx, req.ClientId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "client not found")
	}
	if err != nil {
		return nil, logged(ctx, "issueAuthCode", err)
	}
	if !slices.Contains(wire.NonNull(registered), req.RedirectUri) {
		return nil, invalidArgument("redirect_uri does not match a registered uri")
	}
	code := credential.NewAuthCode()
	if err := s.store.InsertAuthCode(ctx, repository.NewAuthCode{
		CodeHash: credential.SHA256Hex(code), ClientID: req.ClientId, UserID: req.UserId,
		RedirectURI: req.RedirectUri, CodeChallenge: req.CodeChallenge, Resource: req.Resource,
	}); err != nil {
		return nil, logged(ctx, "issueAuthCode", err)
	}
	slog.InfoContext(ctx, "OAuth auth code issued", "clientId", req.ClientId, "userId", req.UserId)
	return &identityv1.IssueAuthCodeResponse{Code: code}, nil
}

// ExchangeAuthCode answers one text for every refused code: the reason is only in the metric.
func (s *Server) ExchangeAuthCode(ctx context.Context, req *identityv1.ExchangeAuthCodeRequest) (*identityv1.OAuthTokenResponse, error) {
	if req.Code == "" || req.CodeVerifier == "" {
		telemetry.RecordExchangeFailure(ctx, "missing_fields")
		return nil, invalidArgument("code and code_verifier required")
	}
	refuse := func(reason string) error {
		telemetry.RecordExchangeFailure(ctx, reason)
		return status.Error(codes.Unauthenticated, "invalid_grant")
	}
	failed := func(err error) error {
		telemetry.RecordExchangeFailure(ctx, "internal")
		return logged(ctx, "exchangeAuthCode", err)
	}
	codeHash := credential.SHA256Hex(req.Code)
	row, err := s.store.AuthCode(ctx, codeHash)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return nil, refuse("unknown_code")
	case err != nil:
		return nil, failed(err)
	case row.ConsumedAt != nil:
		return nil, refuse("replay")
	case row.ExpiresAt.UnixMilli() <= s.now().UnixMilli():
		return nil, refuse("expired")
	case row.RedirectURI != req.RedirectUri || row.ClientID != req.ClientId:
		return nil, refuse("client_or_redirect_mismatch")
	case credential.PKCEChallenge(req.CodeVerifier) != row.CodeChallenge:
		return nil, refuse("pkce_mismatch")
	}

	audience := req.Resource
	if audience == "" {
		audience = textOr(row.Resource, "")
	}
	// Minting comes first: without a signing key the code must stay unspent.
	m, err := s.mint(row.UserID, row.Email, row.Roles, &audience)
	if err != nil {
		return nil, failed(err)
	}
	refreshToken, successor := s.refreshToken()
	err = s.store.RedeemAuthCode(ctx, codeHash, row.UserID, req.ClientId, successor)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, refuse("redeem_race")
	}
	if err != nil {
		return nil, failed(err)
	}
	slog.InfoContext(ctx, "OAuth code exchanged", "clientId", req.ClientId, "userId", row.UserID)
	return oauthTokens(m, *refreshToken), nil
}

// RefreshOAuthToken writes the requested resource as aud even when it is empty (open finding).
func (s *Server) RefreshOAuthToken(ctx context.Context, req *identityv1.RefreshOAuthTokenRequest) (*identityv1.OAuthTokenResponse, error) {
	if req.RefreshToken == "" {
		return nil, invalidArgument("refresh_token required")
	}
	next, successor := s.refreshToken()
	row, err := s.store.RotateRefreshToken(ctx, credential.SHA256Hex(req.RefreshToken), true, successor)
	if errors.Is(err, repository.ErrNotFound) {
		telemetry.RecordRefreshRejection(ctx, "oauth")
		return nil, status.Error(codes.Unauthenticated, "invalid_grant")
	}
	if err != nil {
		return nil, logged(ctx, "refreshOAuthToken", err)
	}
	m, err := s.mint(row.UserID, row.Email, row.Roles, &req.Resource)
	if err != nil {
		return nil, logged(ctx, "refreshOAuthToken", err)
	}
	slog.InfoContext(ctx, "OAuth token refreshed", "userId", row.UserID)
	return oauthTokens(m, *next), nil
}

// ListAuthorizedApps and RevokeAuthorizedApp take the user from the request body, which the UI's
// server fills from its verified session.
func (s *Server) ListAuthorizedApps(ctx context.Context, req *identityv1.ListAuthorizedAppsRequest) (*identityv1.ListAuthorizedAppsResponse, error) {
	if req.UserId == "" {
		return nil, invalidArgument("userId required")
	}
	rows, err := s.store.AuthorizedApps(ctx, req.UserId)
	if err != nil {
		return nil, logged(ctx, "listAuthorizedApps", err)
	}
	resp := &identityv1.ListAuthorizedAppsResponse{}
	for _, row := range rows {
		app := &identityv1.AuthorizedApp{
			ClientId: row.ClientID, ClientName: textOr(row.ClientName, row.ClientID),
			AuthorizedAt: wire.Timestamp(row.AuthorizedAt), RedirectUris: wire.NonNull(row.RedirectURIs),
		}
		if row.LastUsedAt != nil {
			app.LastUsedAt = wire.Timestamp(*row.LastUsedAt)
		}
		resp.Apps = append(resp.Apps, app)
	}
	return resp, nil
}

func (s *Server) RevokeAuthorizedApp(ctx context.Context, req *identityv1.RevokeAuthorizedAppRequest) (*identityv1.RevokeAuthorizedAppResponse, error) {
	if req.UserId == "" || req.ClientId == "" {
		return nil, invalidArgument("userId and clientId required")
	}
	if err := s.store.RevokeAuthorizedApp(ctx, req.UserId, req.ClientId); err != nil {
		return nil, logged(ctx, "revokeAuthorizedApp", err)
	}
	slog.InfoContext(ctx, "Authorized app revoked", "userId", req.UserId, "clientId", req.ClientId)
	return &identityv1.RevokeAuthorizedAppResponse{Success: true}, nil
}
