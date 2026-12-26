package service

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/repository"
)

var (
	tooBig    = &pgconn.PgError{Severity: "ERROR", Code: "23514", Message: `new row for relation "users" violates check constraint "users_metadata_size"`}
	duplicate = &pgconn.PgError{Severity: "ERROR", Code: "23505", Message: "duplicate key value violates unique constraint"}
)

func object(t *testing.T, fields map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(fields)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// AC-14
func TestSelfMetadata(t *testing.T) {
	get := func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.GetUserMetadata(ctx, &identityv1.GetUserMetadataRequest{})
	}
	update := func(r *identityv1.UpdateUserMetadataRequest) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.UpdateUserMetadata(ctx, r)
		}
	}
	const noHeader = "x-user-id header required"
	self := with("x-user-id", "u-1")
	bare := &repository.MetadataRow{UserID: "u-1", Email: ada.Email}
	full := &repository.MetadataRow{UserID: "u-1", Email: ada.Email, Phone: ptr("555"), DisplayName: ptr(""), Metadata: []byte(`{"a": 1}`), UpdatedAt: ptr(time.Unix(9, 0))}
	fullReply := &identityv1.UserMetadata{UserId: "u-1", Email: ada.Email, Phone: ptr("555"), DisplayName: ptr(""), Metadata: object(t, map[string]any{"a": 1}), MetadataUpdatedAt: at(9)}
	read := []string{"UserMetadata(u-1)"}
	runCases(t, []rpcCase{
		{name: "get without header", call: get, code: 3, message: noHeader},
		{name: "get with a padded header", ctx: with("x-user-id", "u-1 "), call: get, code: 3, message: noHeader},
		{name: "get unknown", ctx: self, call: get, code: 5, message: "user not found", calls: read},
		{name: "get fails", ctx: self, errs: map[string]error{"UserMetadata": errBoom}, call: get, code: 13, message: "boom", calls: read, logs: failedLog("getUserMetadata", "boom")},
		{name: "get: NULL columns are unset, metadata is not", ctx: self, rows: map[string]any{"UserMetadata": bare}, call: get, calls: read, reply: &identityv1.GetUserMetadataResponse{UserMetadata: &identityv1.UserMetadata{UserId: "u-1", Email: ada.Email, Metadata: &structpb.Struct{}}}},
		{name: "get: empty text is set", ctx: self, rows: map[string]any{"UserMetadata": full}, call: get, calls: read, reply: &identityv1.GetUserMetadataResponse{UserMetadata: fullReply}},

		{name: "update without header", call: update(&identityv1.UpdateUserMetadataRequest{}), code: 3, message: noHeader},
		{name: "update nothing", ctx: self, call: update(&identityv1.UpdateUserMetadataRequest{}), code: 3, message: "at least one field required"},
		{name: "update unknown", ctx: self, call: update(&identityv1.UpdateUserMetadataRequest{Phone: ptr("1")}), code: 5, message: "user not found", calls: []string{"UpdateUserMetadata(u-1, &1, nil, nil)"}},
		{
			name: "update to empty values", ctx: self, rows: map[string]any{"UpdateUserMetadata": full}, call: update(&identityv1.UpdateUserMetadataRequest{DisplayName: ptr(""), Metadata: &structpb.Struct{}}),
			calls: []string{"UpdateUserMetadata(u-1, nil, &, &{})"}, reply: &identityv1.UpdateUserMetadataResponse{UserMetadata: fullReply},
		},
		{
			name: "update too big is logged too", ctx: self, errs: map[string]error{"UpdateUserMetadata": tooBig}, call: update(&identityv1.UpdateUserMetadataRequest{Metadata: object(t, map[string]any{"b": "<", "a": 1})}),
			code: 3, message: "metadata exceeds 8KB limit", calls: []string{`UpdateUserMetadata(u-1, nil, nil, &{"a":1,"b":"<"})`}, logs: failedLog("updateUserMetadata", tooBig.Message),
		},
		{
			name: "update duplicate", ctx: self, errs: map[string]error{"UpdateUserMetadata": duplicate}, call: update(&identityv1.UpdateUserMetadataRequest{Phone: ptr("1")}),
			code: 6, message: "user already exists", calls: []string{"UpdateUserMetadata(u-1, &1, nil, nil)"}, logs: failedLog("updateUserMetadata", duplicate.Message),
		},
	})
}

func TestAdminMetadata(t *testing.T) {
	get := func(id string) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.AdminGetUserMetadata(ctx, &identityv1.AdminGetUserMetadataRequest{UserId: id})
		}
	}
	update := func(r *identityv1.AdminUpdateUserMetadataRequest) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.AdminUpdateUserMetadata(ctx, r)
		}
	}
	stored := &repository.MetadataRow{UserID: "u-1", Email: ada.Email, DisplayName: ptr("Ada")}
	reply := &identityv1.UserMetadata{UserId: "u-1", Email: ada.Email, DisplayName: ptr("Ada"), Metadata: &structpb.Struct{}}
	runCases(t, []rpcCase{
		// The target is the request's user, never the caller's own x-user-id.
		{name: "get", ctx: asAdmin(), rows: map[string]any{"UserMetadata": stored}, call: get("u-1"), calls: []string{"UserMetadata(u-1)"}, reply: &identityv1.GetUserMetadataResponse{UserMetadata: reply}},
		{name: "get without user", ctx: asAdmin(), call: get(""), code: 3, message: "user_id required"},
		{name: "get unknown", ctx: asAdmin(), call: get("u-1"), code: 5, message: "user not found", calls: []string{"UserMetadata(u-1)"}},
		{name: "get fails", ctx: asAdmin(), errs: map[string]error{"UserMetadata": errBoom}, call: get("u-1"), code: 13, message: "boom", calls: []string{"UserMetadata(u-1)"}, logs: failedLog("adminGetUserMetadata", "boom")},
		{name: "update without user", ctx: asAdmin(), call: update(&identityv1.AdminUpdateUserMetadataRequest{}), code: 3, message: "user_id required"},
		{name: "update nothing", ctx: asAdmin(), call: update(&identityv1.AdminUpdateUserMetadataRequest{UserId: "u-1"}), code: 3, message: "at least one field required"},
		{name: "update unknown", ctx: asAdmin(), call: update(&identityv1.AdminUpdateUserMetadataRequest{UserId: "u-1", Phone: ptr("1")}), code: 5, message: "user not found", calls: []string{"UpdateUserMetadata(u-1, &1, nil, nil)"}},
		{name: "update too big", ctx: asAdmin(), errs: map[string]error{"UpdateUserMetadata": tooBig}, call: update(&identityv1.AdminUpdateUserMetadataRequest{UserId: "u-1", Phone: ptr("1")}), code: 3, message: "metadata exceeds 8KB limit", calls: []string{"UpdateUserMetadata(u-1, &1, nil, nil)"}, logs: failedLog("adminUpdateUserMetadata", tooBig.Message)},
		{name: "update fails", ctx: asAdmin(), errs: map[string]error{"UpdateUserMetadata": errBoom}, call: update(&identityv1.AdminUpdateUserMetadataRequest{UserId: "u-1", Phone: ptr("1")}), code: 13, message: "boom", calls: []string{"UpdateUserMetadata(u-1, &1, nil, nil)"}, logs: failedLog("adminUpdateUserMetadata", "boom")},
		{
			name: "update", ctx: asAdmin(), rows: map[string]any{"UpdateUserMetadata": stored}, call: update(&identityv1.AdminUpdateUserMetadataRequest{UserId: "u-1", DisplayName: ptr("Ada")}),
			calls: []string{"UpdateUserMetadata(u-1, nil, &Ada, nil)"}, reply: &identityv1.UpdateUserMetadataResponse{UserMetadata: reply}, events: []string{"identity.user.metadata_updated"},
		},
	})
}
