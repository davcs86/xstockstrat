package service

import (
	"context"
	"errors"
	"maps"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/caller"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/wire"
)

func userView(row *repository.UserRow) *identityv1.User {
	return &identityv1.User{
		UserId: row.UserID, Email: row.Email, Roles: wire.StringsToRoles(row.Roles), IsActive: row.IsActive, CreatedAt: wire.Timestamp(row.CreatedAt),
	}
}

// auditAdmin waits for the ledger: an admin's reply arrives after the change has been reported.
func (s *Server) auditAdmin(ctx context.Context, eventType, targetUserID string, details map[string]any) {
	md := headers(ctx)
	payload := map[string]any{"acting_admin_user_id": caller.UserID(md), "target_user_id": targetUserID}
	maps.Copy(payload, details)
	s.audit.Append(ctx, eventType, targetUserID, md, payload)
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
	s.auditAdmin(ctx, "identity.user.created", row.UserID, map[string]any{"target_email": row.Email})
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
	email, err := s.store.UpdatePasswordHash(ctx, req.UserId, hash)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	if err != nil {
		return nil, logged(ctx, "updatePassword", err)
	}
	// A separate statement: when it fails the new password stays and no audit event is sent (open finding).
	if err := s.store.RevokeRefreshTokens(ctx, req.UserId); err != nil {
		return nil, logged(ctx, "updatePassword", err)
	}
	s.auditAdmin(ctx, "identity.user.password_updated", req.UserId, map[string]any{"target_email": email})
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
	written := make([]any, len(roles))
	for i, role := range roles {
		written[i] = role
	}
	s.auditAdmin(ctx, "identity.user.roles_updated", req.UserId, map[string]any{"target_email": row.Email, "roles": written})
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
	s.auditAdmin(ctx, eventType, req.UserId, map[string]any{"target_email": row.Email, "active": req.Active})
	return &identityv1.SetUserActiveResponse{User: userView(row)}, nil
}
