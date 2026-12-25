package service

import (
	"context"
	"errors"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/audit"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/wire"
)

func userView(row *repository.UserRow) *identityv1.User {
	return &identityv1.User{
		UserId: row.UserID, Email: row.Email, Roles: wire.StringsToRoles(row.Roles), IsActive: row.IsActive, CreatedAt: wire.Timestamp(row.CreatedAt),
	}
}

func (s *Server) CreateUser(ctx context.Context, req *identityv1.CreateUserRequest) (*identityv1.CreateUserResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.Email == "" || req.Password == "" {
		return nil, invalidArgument("email and password required")
	}
	roles := wire.RolesToStrings(req.Roles)
	if len(roles) == 0 {
		roles = []string{"trader"}
	}
	hash, err := credential.Hash(req.Password)
	if err != nil {
		return nil, logged(ctx, "createUser", err)
	}
	row, err := s.store.InsertUser(ctx, req.Email, hash, roles)
	if err != nil {
		mapped := mapDBError(err)
		if status.Code(mapped) == codes.Internal {
			logFailure(ctx, "createUser", err)
		}
		return nil, mapped
	}
	audit.Append(ctx, "identity.user.created")
	return &identityv1.CreateUserResponse{User: userView(row)}, nil
}

func (s *Server) ListUsers(ctx context.Context, _ *identityv1.ListUsersRequest) (*identityv1.ListUsersResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	rows, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, logged(ctx, "listUsers", err)
	}
	resp := &identityv1.ListUsersResponse{Users: make([]*identityv1.User, len(rows))}
	for i := range rows {
		resp.Users[i] = userView(&rows[i])
	}
	return resp, nil
}

func (s *Server) GetUser(ctx context.Context, req *identityv1.GetUserRequest) (*identityv1.GetUserResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("user_id required")
	}
	row, err := s.store.User(ctx, req.UserId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	if err != nil {
		return nil, logged(ctx, "getUser", err)
	}
	return &identityv1.GetUserResponse{User: userView(row)}, nil
}

func (s *Server) UpdatePassword(ctx context.Context, req *identityv1.UpdatePasswordRequest) (*identityv1.UpdatePasswordResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.UserId == "" || req.NewPassword == "" {
		return nil, invalidArgument("user_id and new_password required")
	}
	hash, err := credential.Hash(req.NewPassword)
	if err != nil {
		return nil, logged(ctx, "updatePassword", err)
	}
	_, err = s.store.UpdatePasswordHash(ctx, req.UserId, hash)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	if err != nil {
		return nil, logged(ctx, "updatePassword", err)
	}
	// A separate statement: when it fails the new password stays and nothing is audited (open finding).
	if err := s.store.RevokeRefreshTokens(ctx, req.UserId); err != nil {
		return nil, logged(ctx, "updatePassword", err)
	}
	audit.Append(ctx, "identity.user.password_updated")
	return &identityv1.UpdatePasswordResponse{}, nil
}

// guarded explains why a guarded update matched no row.
func (s *Server) guarded(ctx context.Context, rpc, userID string, err error) error {
	if !errors.Is(err, repository.ErrNotFound) {
		return logged(ctx, rpc, err)
	}
	exists, err := s.store.UserExists(ctx, userID)
	switch {
	case err != nil:
		return logged(ctx, rpc, err)
	case !exists:
		return status.Error(codes.NotFound, "user not found")
	default:
		return status.Error(codes.FailedPrecondition, "cannot remove last admin")
	}
}

// SetUserRoles stores an empty list when no requested role is known; only CreateUser falls back to trader.
func (s *Server) SetUserRoles(ctx context.Context, req *identityv1.SetUserRolesRequest) (*identityv1.SetUserRolesResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("user_id required")
	}
	roles := wire.RolesToStrings(req.Roles)
	row, err := s.store.SetUserRoles(ctx, req.UserId, roles, slices.Contains(roles, "admin"))
	if err != nil {
		return nil, s.guarded(ctx, "setUserRoles", req.UserId, err)
	}
	audit.Append(ctx, "identity.user.roles_updated")
	return &identityv1.SetUserRolesResponse{User: userView(row)}, nil
}

func (s *Server) SetUserActive(ctx context.Context, req *identityv1.SetUserActiveRequest) (*identityv1.SetUserActiveResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("user_id required")
	}
	row, err := s.store.SetUserActive(ctx, req.UserId, req.Active)
	if err != nil {
		return nil, s.guarded(ctx, "setUserActive", req.UserId, err)
	}
	eventType := "identity.user.activated"
	if !req.Active {
		eventType = "identity.user.deactivated"
		if err := s.store.RevokeRefreshTokens(ctx, req.UserId); err != nil {
			return nil, logged(ctx, "setUserActive", err)
		}
	}
	audit.Append(ctx, eventType)
	return &identityv1.SetUserActiveResponse{User: userView(row)}, nil
}
