package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/audit"
	"github.com/xstockstrat/identity/internal/caller"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/wire"
)

func userMetadata(row *repository.MetadataRow) *identityv1.UserMetadata {
	m := &identityv1.UserMetadata{
		UserId: row.UserID, Email: row.Email, Phone: row.Phone, DisplayName: row.DisplayName, Metadata: wire.MetadataStruct(row.Metadata),
	}
	if row.UpdatedAt != nil {
		m.MetadataUpdatedAt = wire.Timestamp(*row.UpdatedAt)
	}
	return m
}

func metadataError(ctx context.Context, rpc string, err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return status.Error(codes.NotFound, "user not found")
	}
	logFailure(ctx, rpc, err)
	return mapDBError(err)
}

func (s *Server) readMetadata(ctx context.Context, rpc, userID string) (*identityv1.GetUserMetadataResponse, error) {
	row, err := s.store.UserMetadata(ctx, userID)
	if err != nil {
		return nil, metadataError(ctx, rpc, err)
	}
	return &identityv1.GetUserMetadataResponse{UserMetadata: userMetadata(row)}, nil
}

// metadataUpdate holds a request's optional fields; a field that is present but empty is written.
type metadataUpdate struct {
	phone, displayName *string
	metadata           *structpb.Struct
}

func (s *Server) writeMetadata(ctx context.Context, rpc, userID string, update metadataUpdate) (*identityv1.UpdateUserMetadataResponse, error) {
	if update == (metadataUpdate{}) {
		return nil, invalidArgument("at least one field required")
	}
	var metadataJSON *string
	if update.metadata != nil {
		text := wire.StructJSON(update.metadata)
		metadataJSON = &text
	}
	row, err := s.store.UpdateUserMetadata(ctx, userID, update.phone, update.displayName, metadataJSON)
	if err != nil {
		return nil, metadataError(ctx, rpc, err)
	}
	return &identityv1.UpdateUserMetadataResponse{UserMetadata: userMetadata(row)}, nil
}

func (s *Server) GetUserMetadata(ctx context.Context, _ *identityv1.GetUserMetadataRequest) (*identityv1.GetUserMetadataResponse, error) {
	userID := caller.UserID(headers(ctx))
	if userID == "" {
		return nil, invalidArgument("x-user-id header required")
	}
	return s.readMetadata(ctx, "getUserMetadata", userID)
}

func (s *Server) UpdateUserMetadata(ctx context.Context, req *identityv1.UpdateUserMetadataRequest) (*identityv1.UpdateUserMetadataResponse, error) {
	userID := caller.UserID(headers(ctx))
	if userID == "" {
		return nil, invalidArgument("x-user-id header required")
	}
	return s.writeMetadata(ctx, "updateUserMetadata", userID, metadataUpdate{phone: req.Phone, displayName: req.DisplayName, metadata: req.Metadata})
}

func (s *Server) AdminGetUserMetadata(ctx context.Context, req *identityv1.AdminGetUserMetadataRequest) (*identityv1.GetUserMetadataResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("user_id required")
	}
	return s.readMetadata(ctx, "adminGetUserMetadata", req.UserId)
}

func (s *Server) AdminUpdateUserMetadata(ctx context.Context, req *identityv1.AdminUpdateUserMetadataRequest) (*identityv1.UpdateUserMetadataResponse, error) {
	if err := adminGate(ctx); err != nil {
		return nil, err
	}
	if req.UserId == "" {
		return nil, invalidArgument("user_id required")
	}
	update := metadataUpdate{phone: req.Phone, displayName: req.DisplayName, metadata: req.Metadata}
	resp, err := s.writeMetadata(ctx, "adminUpdateUserMetadata", req.UserId, update)
	if err != nil {
		return nil, err
	}
	// The names of the changed fields, never their values.
	audit.Append(ctx, "identity.user.metadata_updated")
	return resp, nil
}
