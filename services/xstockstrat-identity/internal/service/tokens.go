package service

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/config"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/telemetry"
	"github.com/xstockstrat/identity/internal/token"
)

type refusal int

const (
	accepted refusal = iota
	unknownUser
	inactiveUser
	blockedDefaultAdmin
	badPassword
)

// checkPassword neither logs nor counts: login and link report the same refusal differently.
func checkPassword(user *repository.PasswordUser, err error, password string) (refusal, error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return unknownUser, nil
	case err != nil:
		return unknownUser, err
	case !user.IsActive:
		return inactiveUser, nil
	case credential.BlockedDefaultAdmin(user.PasswordHash, os.Getenv("APPLICATION_ENV")):
		return blockedDefaultAdmin, nil
	case !credential.Verify(password, user.PasswordHash):
		return badPassword, nil
	default:
		return accepted, nil
	}
}

func (s *Server) AuthenticateUser(ctx context.Context, req *identityv1.AuthenticateUserRequest) (*identityv1.AuthTokenResponse, error) {
	if req.Email == "" || req.Password == "" {
		telemetry.RecordLoginFailure(ctx, "missing_fields")
		return nil, invalidArgument("email and password required")
	}
	if s.cfg.AuthMode(ctx) == config.AuthModeOIDC {
		telemetry.RecordLoginFailure(ctx, "password_login_disabled")
		return nil, status.Error(codes.PermissionDenied, "password login disabled")
	}
	failed := func(err error) error {
		telemetry.RecordLoginFailure(ctx, "internal")
		return logged(ctx, "authenticateUser", err)
	}
	user, err := s.store.PasswordUserByEmail(ctx, req.Email)
	refused, err := checkPassword(user, err, req.Password)
	if err != nil {
		return nil, failed(err)
	}
	if refused != accepted {
		reason := "unknown_or_inactive"
		switch refused {
		case badPassword:
			reason = "bad_password"
		case blockedDefaultAdmin:
			reason = "blocked_default_admin"
			// The id, never the email: this line leaves the process.
			slog.WarnContext(ctx, "Refused default seed-admin login in production; rotate its password via scripts/manage-users.py reset-password", "user_id", user.UserID)
		}
		telemetry.RecordLoginFailure(ctx, reason)
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}

	// Minting comes first: without a signing key no refresh token may be stored.
	m, err := s.mint(user.UserID, req.Email, user.Roles, nil)
	if err != nil {
		return nil, failed(err)
	}
	refreshToken, err := s.issueRefreshToken(ctx, user.UserID)
	if err != nil {
		return nil, failed(err)
	}
	slog.InfoContext(ctx, "User authenticated", "userId", user.UserID)
	return session(m, refreshToken, user.UserID, req.Email, user.Roles)
}

func (s *Server) ValidateToken(ctx context.Context, req *identityv1.ValidateTokenRequest) (*identityv1.TokenClaims, error) {
	if req.Token == "" {
		telemetry.RecordValidateFailure(ctx, "missing_token")
		return nil, invalidArgument("token required")
	}
	refuse := func(reason string) error {
		telemetry.RecordValidateFailure(ctx, reason)
		return status.Error(codes.Unauthenticated, "invalid or expired token")
	}
	secret, err := token.Secret()
	if err != nil {
		s.secretMissing.Do(func() { slog.ErrorContext(ctx, "ValidateToken: JWT secret missing") })
		return nil, refuse("secret_missing")
	}
	now := s.now()
	raw, failure := token.Verify(req.Token, secret, now, false)
	if failure != nil {
		return nil, refuse(token.Reason(failure.Class))
	}
	claims, err := token.ValidateClaims(raw, now)
	if errors.Is(err, token.ErrClaimType) {
		return nil, refuse("invalid")
	}
	if err != nil {
		return nil, internal(err)
	}
	return &identityv1.TokenClaims{
		UserId: claims.UserID, Email: claims.Email, Roles: claims.Roles,
		IssuedAt: claims.IssuedAt, ExpiresAt: claims.ExpiresAt, Aud: claims.Audience,
	}, nil
}

func (s *Server) RefreshToken(ctx context.Context, req *identityv1.RefreshTokenRequest) (*identityv1.AuthTokenResponse, error) {
	if req.RefreshToken == "" {
		return nil, invalidArgument("refreshToken required")
	}
	next, successor := s.refreshToken()
	row, err := s.store.RotateRefreshToken(ctx, credential.SHA256Hex(req.RefreshToken), false, successor)
	if errors.Is(err, repository.ErrNotFound) {
		telemetry.RecordRefreshRejection(ctx, "first_party")
		return nil, status.Error(codes.Unauthenticated, "invalid or expired refresh token")
	}
	if err != nil {
		return nil, logged(ctx, "refreshToken", err)
	}
	m, err := s.mint(row.UserID, row.Email, row.Roles, nil)
	if err != nil {
		return nil, logged(ctx, "refreshToken", err)
	}
	slog.InfoContext(ctx, "Token refreshed", "userId", row.UserID)
	return session(m, *next, row.UserID, row.Email, row.Roles)
}

// RevokeToken succeeds for a token it cannot verify, so that a sign-out never fails, but only a
// correctly signed token (expired or not) revokes anything.
func (s *Server) RevokeToken(ctx context.Context, req *identityv1.RevokeTokenRequest) (*identityv1.RevokeTokenResponse, error) {
	done := &identityv1.RevokeTokenResponse{Success: true}
	if req.Token == "" {
		return done, nil
	}
	secret, err := token.Secret()
	if err != nil {
		return nil, internal(err)
	}
	raw, failure := token.Verify(req.Token, secret, s.now(), true)
	if failure != nil {
		telemetry.RecordRevokeUnverifiable(ctx)
		slog.WarnContext(ctx, "RevokeToken: unverifiable token ignored", "errorName", failure.Class)
		return done, nil
	}
	userID, present, err := token.UserID(raw)
	if err != nil {
		return nil, internal(err)
	}
	if present {
		if err := s.store.RevokeRefreshTokens(ctx, userID); err != nil {
			return nil, internal(err)
		}
		slog.InfoContext(ctx, "Tokens revoked", "userId", userID)
	}
	return done, nil
}
