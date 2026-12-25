package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
)

func adminRow(roles ...string) *repository.UserRow {
	return &repository.UserRow{UserID: ada.ID, Email: ada.Email, Roles: testdata.RolePointers(roles...), IsActive: true, CreatedAt: ada.CreatedAt}
}

func view(roles ...identityv1.Role) *identityv1.User {
	return &identityv1.User{UserId: ada.ID, Email: ada.Email, Roles: roles, IsActive: true, CreatedAt: at(ada.CreatedAt.Unix())}
}

func createUser(email, pw string, roles ...identityv1.Role) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.CreateUser(ctx, &identityv1.CreateUserRequest{Email: email, Password: pw, Roles: roles})
	}
}

func getUser(id string) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.GetUser(ctx, &identityv1.GetUserRequest{UserId: id})
	}
}

func updatePassword(id, pw string) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.UpdatePassword(ctx, &identityv1.UpdatePasswordRequest{UserId: id, NewPassword: pw})
	}
}

func setRoles(id string, roles ...identityv1.Role) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.SetUserRoles(ctx, &identityv1.SetUserRolesRequest{UserId: id, Roles: roles})
	}
}

func setActive(id string, active bool) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.SetUserActive(ctx, &identityv1.SetUserActiveRequest{UserId: id, Active: active})
	}
}

func listUsers(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
	return c.ListUsers(ctx, &identityv1.ListUsersRequest{})
}

// adminRPCs send no field: with the scope each but ListUsers answers 3.
var adminRPCs = map[string]rpc{
	"CreateUser":     createUser("", ""),
	"ListUsers":      listUsers,
	"GetUser":        getUser(""),
	"UpdatePassword": updatePassword("", ""),
	"SetUserRoles":   setRoles(""),
	"SetUserActive":  setActive("", false),
	"AdminGetUserMetadata": func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.AdminGetUserMetadata(ctx, &identityv1.AdminGetUserMetadataRequest{})
	},
	"AdminUpdateUserMetadata": func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.AdminUpdateUserMetadata(ctx, &identityv1.AdminUpdateUserMetadataRequest{})
	},
}

// AC-12
func TestAdminGate_PrecedesValidation(t *testing.T) {
	for name, call := range adminRPCs {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{rows: map[string]any{"ListUsers": []repository.UserRow{}}}
			h := newHarness(t, store, nil)
			for _, ctx := range []context.Context{with("x-user-id", "u-1"), with("x-access-scope", "3"), with("x-access-scope", "abc"), with("x-access-scope", "")} {
				_, err := call(ctx, h.as(peerUI))
				wantStatus(t, err, 7, "admin scope required")
			}
			wantEqual(t, "store calls", store.calls, []string(nil))
			for _, scope := range []string{"4", "7abc"} {
				want := codes.InvalidArgument
				if name == "ListUsers" {
					want = codes.OK
				}
				if _, err := call(with("x-access-scope", scope), h.as(peerUI)); status.Code(err) != want {
					t.Errorf("scope %q: %v, want %v", scope, err, want)
				}
			}
			h.waitForAppends(0)
		})
	}
}

// AC-13
func TestAdminUsers(t *testing.T) {
	admin, trader, unknown := identityv1.Role_ROLE_ADMIN, identityv1.Role_ROLE_TRADER, identityv1.Role_ROLE_UNSPECIFIED
	const lastAdmin, notFound = "cannot remove last admin", "user not found"
	insert := func(roles string) string { return "InsertUser(" + ada.Email + ", <hash>, " + roles + ")" }
	revoke, exists := "RevokeRefreshTokens("+ada.ID+")", "UserExists("+ada.ID+")"
	hashUpdate, deactivate := "UpdatePasswordHash("+ada.ID+", <hash>)", "SetUserActive("+ada.ID+", false)"
	noAdmin := "SetUserRoles(" + ada.ID + ", [], false)"
	cases := []rpcCase{
		{name: "create without email", call: createUser("", "p"), code: 3, message: "email and password required"},
		{name: "create without password", call: createUser(ada.Email, ""), code: 3, message: "email and password required"},
		{name: "create with no known role", rows: map[string]any{"InsertUser": adminRow("trader")}, call: createUser(ada.Email, "p", unknown), calls: []string{insert("[trader]")}, reply: &identityv1.CreateUserResponse{User: view(trader)}, events: []string{"identity.user.created"}},
		{name: "create keeps the known roles in order", rows: map[string]any{"InsertUser": adminRow("trader", "admin")}, call: createUser(ada.Email, "p", trader, unknown, admin), calls: []string{insert("[trader admin]")}, reply: &identityv1.CreateUserResponse{User: view(trader, admin)}, events: []string{"identity.user.created"}},
		{name: "create a duplicate is not logged", errs: map[string]error{"InsertUser": duplicate}, call: createUser(ada.Email, "p"), code: 6, message: "user already exists", calls: []string{insert("[trader]")}},
		{name: "create fails", errs: map[string]error{"InsertUser": errBoom}, call: createUser(ada.Email, "p"), code: 13, message: "boom", calls: []string{insert("[trader]")}, logs: failedLog("createUser", "boom")},

		{name: "list", rows: map[string]any{"ListUsers": []repository.UserRow{*adminRow("admin", "auditor"), *adminRow()}}, call: listUsers, calls: []string{"ListUsers()"}, reply: &identityv1.ListUsersResponse{Users: []*identityv1.User{view(admin, unknown), view()}}},
		{name: "list fails", errs: map[string]error{"ListUsers": errBoom}, call: listUsers, code: 13, message: "boom", calls: []string{"ListUsers()"}, logs: failedLog("listUsers", "boom")},

		{name: "get", rows: map[string]any{"User": adminRow("admin")}, call: getUser(ada.ID), calls: []string{"User(" + ada.ID + ")"}, reply: &identityv1.GetUserResponse{User: view(admin)}},
		{name: "get without id", call: getUser(""), code: 3, message: "user_id required"},
		{name: "get unknown", call: getUser(ada.ID), code: 5, message: notFound, calls: []string{"User(" + ada.ID + ")"}},
		{name: "get fails", errs: map[string]error{"User": errBoom}, call: getUser(ada.ID), code: 13, message: "boom", calls: []string{"User(" + ada.ID + ")"}, logs: failedLog("getUser", "boom")},

		{name: "password without id", call: updatePassword("", "p"), code: 3, message: "user_id and new_password required"},
		{name: "password without password", call: updatePassword(ada.ID, ""), code: 3, message: "user_id and new_password required"},
		{name: "password of nobody", call: updatePassword(ada.ID, "p"), code: 5, message: notFound, calls: []string{hashUpdate}},
		{name: "password fails", errs: map[string]error{"UpdatePasswordHash": errBoom}, call: updatePassword(ada.ID, "p"), code: 13, message: "boom", calls: []string{hashUpdate}, logs: failedLog("updatePassword", "boom")},
		{name: "password changed", rows: map[string]any{"UpdatePasswordHash": ada.Email}, call: updatePassword(ada.ID, "p"), calls: []string{hashUpdate, revoke}, reply: &identityv1.UpdatePasswordResponse{}, events: []string{"identity.user.password_updated"}},
		{name: "password changed but sessions not revoked: no audit", rows: map[string]any{"UpdatePasswordHash": ada.Email}, errs: map[string]error{"RevokeRefreshTokens": errBoom}, call: updatePassword(ada.ID, "p"), code: 13, message: "boom", calls: []string{hashUpdate, revoke}, logs: failedLog("updatePassword", "boom")},

		{name: "roles without id", call: setRoles("", admin), code: 3, message: "user_id required"},
		{name: "roles: none known stores an empty list", rows: map[string]any{"SetUserRoles": adminRow()}, call: setRoles(ada.ID, unknown), calls: []string{noAdmin}, reply: &identityv1.SetUserRolesResponse{User: view()}, events: []string{"identity.user.roles_updated"}},
		{name: "roles with admin skips the guard", rows: map[string]any{"SetUserRoles": adminRow("admin")}, call: setRoles(ada.ID, admin), calls: []string{"SetUserRoles(" + ada.ID + ", [admin], true)"}, reply: &identityv1.SetUserRolesResponse{User: view(admin)}, events: []string{"identity.user.roles_updated"}},
		{name: "roles of the last admin", rows: map[string]any{"UserExists": true}, call: setRoles(ada.ID), code: 9, message: lastAdmin, calls: []string{noAdmin, exists}},
		{name: "roles of nobody", call: setRoles(ada.ID), code: 5, message: notFound, calls: []string{noAdmin, exists}},
		{name: "roles fail", errs: map[string]error{"SetUserRoles": errBoom}, call: setRoles(ada.ID), code: 13, message: "boom", calls: []string{noAdmin}, logs: failedLog("setUserRoles", "boom")},
		{name: "roles: the lookup fails", errs: map[string]error{"UserExists": errBoom}, call: setRoles(ada.ID), code: 13, message: "boom", calls: []string{noAdmin, exists}, logs: failedLog("setUserRoles", "boom")},

		{name: "active without id", call: setActive("", true), code: 3, message: "user_id required"},
		{name: "activate keeps the sessions", rows: map[string]any{"SetUserActive": adminRow("trader")}, call: setActive(ada.ID, true), calls: []string{"SetUserActive(" + ada.ID + ", true)"}, reply: &identityv1.SetUserActiveResponse{User: view(trader)}, events: []string{"identity.user.activated"}},
		{name: "deactivate revokes them", rows: map[string]any{"SetUserActive": adminRow("trader")}, call: setActive(ada.ID, false), calls: []string{deactivate, revoke}, reply: &identityv1.SetUserActiveResponse{User: view(trader)}, events: []string{"identity.user.deactivated"}},
		{name: "deactivate the last admin", rows: map[string]any{"UserExists": true}, call: setActive(ada.ID, false), code: 9, message: lastAdmin, calls: []string{deactivate, exists}},
		{name: "deactivate nobody", call: setActive(ada.ID, false), code: 5, message: notFound, calls: []string{deactivate, exists}},
		{name: "deactivate fails", errs: map[string]error{"SetUserActive": errBoom}, call: setActive(ada.ID, false), code: 13, message: "boom", calls: []string{deactivate}, logs: failedLog("setUserActive", "boom")},
		{name: "deactivated but sessions not revoked: no audit", rows: map[string]any{"SetUserActive": adminRow()}, errs: map[string]error{"RevokeRefreshTokens": errBoom}, call: setActive(ada.ID, false), code: 13, message: "boom", calls: []string{deactivate, revoke}, logs: failedLog("setUserActive", "boom")},
	}
	for i := range cases {
		cases[i].ctx = asAdmin()
	}
	runCases(t, cases)
}

func TestPasswords_AreStoredAsBcryptOnly(t *testing.T) {
	const pw = "s3cret-horse"
	store := &fakeStore{rows: map[string]any{"InsertUser": adminRow("trader"), "UpdatePasswordHash": ada.Email}}
	h := newHarness(t, store, nil)
	created, err := createUser(ada.Email, pw)(asAdmin(), h.as(peerUI))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := updatePassword(ada.ID, pw)(asAdmin(), h.as(peerUI)); err != nil {
		t.Fatal(err)
	}
	for _, hash := range store.hashes {
		if ok := credential.Verify(pw, hash); !ok || !strings.HasPrefix(hash, "$2b$") {
			t.Errorf("stored %q: verifies=%t", hash, ok)
		}
	}
	if len(store.hashes) != 2 || strings.Contains(created.(*identityv1.CreateUserResponse).String(), "$2b$") {
		t.Errorf("hashes = %v, reply = %v", store.hashes, created)
	}
}

// AC-17: the request each event sends, and that it is sent before the admin gets the reply.
func TestAudit_AdminEvents(t *testing.T) {
	rows := map[string]any{
		"InsertUser": adminRow("trader"), "UpdatePasswordHash": ada.Email, "SetUserRoles": adminRow(), "SetUserActive": adminRow("trader"),
		"UpdateUserMetadata": &repository.MetadataRow{UserID: ada.ID, Email: ada.Email},
	}
	target := map[string]any{"acting_admin_user_id": "a-1", "target_user_id": ada.ID, "target_email": ada.Email}
	plus := func(key string, value any) map[string]any {
		return map[string]any{"acting_admin_user_id": "a-1", "target_user_id": ada.ID, "target_email": ada.Email, key: value}
	}
	for _, tc := range []struct {
		event   string
		call    rpc
		payload map[string]any
	}{
		{"identity.user.created", createUser(ada.Email, "p"), target},
		{"identity.user.password_updated", updatePassword(ada.ID, "p"), target},
		{"identity.user.roles_updated", setRoles(ada.ID, identityv1.Role_ROLE_TRADER, identityv1.Role_ROLE_UNSPECIFIED), plus("roles", []any{"trader"})},
		{"identity.user.activated", setActive(ada.ID, true), plus("active", true)},
		{"identity.user.deactivated", setActive(ada.ID, false), plus("active", false)},
		{"identity.user.metadata_updated", func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.AdminUpdateUserMetadata(ctx, &identityv1.AdminUpdateUserMetadataRequest{UserId: ada.ID, Metadata: object(t, map[string]any{"k": "private"}), Phone: ptr("555")})
		}, map[string]any{"acting_admin_user_id": "a-1", "target_user_id": ada.ID, "updated_fields": []any{"phone", "metadata"}}},
	} {
		t.Run(tc.event, func(t *testing.T) {
			h := newHarness(t, &fakeStore{rows: rows}, nil)
			var answered atomic.Bool
			h.ledger.Answer(func(context.Context) error {
				time.Sleep(30 * time.Millisecond)
				answered.Store(true)
				return nil
			})
			if _, err := tc.call(asAdmin(), h.as(peerUI)); err != nil {
				t.Fatal(err)
			}
			if !answered.Load() {
				t.Error("the reply did not wait for the ledger")
			}
			got := h.waitForAppends(1)[0]
			wantEqual(t, "payload", got.Request.Payload.AsMap(), tc.payload)
			got.Request.Payload = nil
			wantProto(t, got.Request, auditRequest(tc.event, ada.ID, "t-9"))
			for header, want := range map[string]string{"x-user-id": "a-1", "x-access-scope": "4", "x-trace-id": "t-9"} {
				wantEqual(t, header, got.Headers.Get(header), []string{want})
			}
		})
	}
}

func TestAudit_FailureChangesOnlyTheCounter(t *testing.T) {
	h := newHarness(t, &fakeStore{rows: map[string]any{"SetUserActive": adminRow("trader")}}, nil)
	h.ledger.Stop()
	if _, err := setActive(ada.ID, true)(asAdmin(), h.as(peerUI)); err != nil {
		t.Fatalf("an unreachable ledger failed the RPC: %v", err)
	}
	wantEqual(t, "metrics", h.totals(), map[string]int64{"identity.audit.failures{event_type=identity.user.activated}": 1})
}

// D-15: the hash, the revocation and the audit event all happen although the caller is gone.
func TestDetach_ACancelledCallerDoesNotStopTheHandler(t *testing.T) {
	ctx, cancel := context.WithCancel(asAdmin())
	defer cancel()
	refused := make(chan struct{})
	store := &ctxStore{fakeStore: fakeStore{rows: map[string]any{"UpdatePasswordHash": ada.Email}}, refused: refused, cancel: cancel}
	h := newHarness(t, store, nil)
	_, err := updatePassword(ada.ID, "p")(ctx, h.as(peerUI))
	wantStatus(t, err, int(codes.Canceled), "context canceled")
	close(refused)
	h.waitForAppends(1)
	if !slices.Contains(store.calls, "RevokeRefreshTokens("+ada.ID+")") || store.ended != nil {
		t.Errorf("calls = %v, the statement context ended: %v", store.calls, store.ended)
	}
}

// ctxStore cancels the caller during the first statement and goes on once the caller has its answer.
type ctxStore struct {
	fakeStore
	refused chan struct{}
	cancel  context.CancelFunc
	ended   error
}

func (s *ctxStore) UpdatePasswordHash(ctx context.Context, id, hash string) (string, error) {
	s.cancel()
	<-s.refused
	time.Sleep(20 * time.Millisecond) // the reset frame reaches the server
	return s.fakeStore.UpdatePasswordHash(ctx, id, hash)
}

func (s *ctxStore) RevokeRefreshTokens(ctx context.Context, id string) error {
	s.ended = errors.Join(ctx.Err(), context.Cause(ctx))
	return errors.Join(s.fakeStore.RevokeRefreshTokens(ctx, id), ctx.Err())
}
