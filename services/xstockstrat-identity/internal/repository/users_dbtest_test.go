//go:build dbtest

package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/xstockstrat/identity/internal/testdata"
	"github.com/xstockstrat/identity/internal/wire"
)

func asAdmin(u *testdata.User) { u.Roles = []string{"admin", "trader"} }

func TestUserRows(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	created, err := db.InsertUser(ctx, "new@example.com", "h", []string{"trader"})
	if err != nil || !created.IsActive || created.CreatedAt.Nanosecond()%1e6 != 0 {
		t.Fatalf("insert = %+v, %v", created, err)
	}
	if _, err := db.InsertUser(ctx, "new@example.com", "h", []string{"trader"}); !IsUniqueViolation(err) {
		t.Errorf("second insert of one email = %v, want a unique violation", err)
	}
	if email, err := db.UpdatePasswordHash(ctx, created.UserID, "h2"); err != nil || email != "new@example.com" {
		t.Errorf("update password = %q, %v", email, err)
	}
	if u, err := db.PasswordUserByEmail(ctx, "new@example.com"); err != nil || u.PasswordHash != "h2" || u.UserID != created.UserID {
		t.Errorf("password user = %+v, %v", u, err)
	}

	odd := db.addUser(func(u *testdata.User) { u.Roles = []string{"admin", "auditor"}; u.Active = false })
	db.exec(`UPDATE identity.users SET roles = array_append(roles, NULL) WHERE user_id = $1`, odd.ID)
	u, err := db.User(ctx, odd.ID)
	if err != nil || len(u.Roles) != 3 || *u.Roles[0] != "admin" || *u.Roles[1] != "auditor" || u.Roles[2] != nil || !u.CreatedAt.Equal(odd.CreatedAt) {
		t.Errorf("stored roles read back as %+v, %v", u, err)
	}
	if users, err := db.ListUsers(ctx); err != nil || len(users) != 2 || users[0].UserID != odd.ID {
		t.Errorf("users by created_at = %+v, %v", users, err)
	}

	bob := db.addUser(secondUser, asAdmin)
	if ids, err := db.AdminUserIDs(ctx); err != nil || !slices.Equal(ids, []string{bob.ID}) {
		t.Errorf("admin ids = %v, %v, want only the active admin", ids, err)
	}
}

// AC-13
func TestLastAdminGuard(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada := db.addUser(asAdmin)
	trader := db.addUser(secondUser)

	if _, err := db.SetUserRoles(ctx, ada.ID, []string{"trader"}, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("demoting the last admin = %v, want ErrNotFound", err)
	}
	if _, err := db.SetUserActive(ctx, ada.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("deactivating the last admin = %v, want ErrNotFound", err)
	}
	if exists, err := db.UserExists(ctx, ada.ID); !exists || err != nil {
		t.Errorf("UserExists = %v, %v", exists, err)
	}
	if u, err := db.User(ctx, ada.ID); err != nil || !u.IsActive || *u.Roles[0] != "admin" {
		t.Errorf("the refused updates changed the row: %+v, %v", u, err)
	}

	if u, err := db.SetUserRoles(ctx, trader.ID, []string{}, false); err != nil || len(u.Roles) != 0 {
		t.Errorf("an empty role list = %+v, %v, want it stored", u, err)
	}
	if u, err := db.SetUserRoles(ctx, ada.ID, []string{"admin"}, true); err != nil || len(u.Roles) != 1 {
		t.Errorf("keeping admin = %+v, %v", u, err)
	}
	if u, err := db.SetUserActive(ctx, trader.ID, false); err != nil || u.IsActive {
		t.Errorf("deactivating a non-admin = %+v, %v", u, err)
	}
	if exists, err := db.UserExists(ctx, "00000000-0000-4000-8000-000000000000"); exists || err != nil {
		t.Errorf("an unknown user exists: %v, %v", exists, err)
	}
	// An inactive second admin does not count.
	if _, err := db.SetUserRoles(ctx, trader.ID, []string{"admin"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetUserActive(ctx, ada.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("deactivating the only active admin = %v, want ErrNotFound", err)
	}
}

// AC-14
func TestUserMetadataRows(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada := db.addUser()
	if m, err := db.UserMetadata(ctx, ada.ID); err != nil || m.Phone != nil || m.UpdatedAt != nil || string(m.Metadata) != "{}" {
		t.Fatalf("fresh user = %+v, %v", m, err)
	}
	if _, err := db.UpdateUserMetadata(ctx, ada.ID, ptr("555"), ptr("Ada"), nil); err != nil {
		t.Fatal(err)
	}
	object, err := structpb.NewStruct(map[string]any{"a": 1.5, "b": []any{"é", nil, true}, "c": map[string]any{"<": "\u2028"}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := db.UpdateUserMetadata(ctx, ada.ID, nil, ptr(""), ptr(wire.StructJSON(object)))
	if err != nil || *m.Phone != "555" || *m.DisplayName != "" || m.UpdatedAt == nil {
		t.Fatalf("partial update = %+v, %v", m, err)
	}
	if got := wire.StructJSON(wire.MetadataStruct(m.Metadata)); got != wire.StructJSON(object) {
		t.Errorf("metadata round trip = %s, want %s", got, wire.StructJSON(object))
	}
	big := `{"k":"` + strings.Repeat("x", 9000) + `"}`
	if _, err := db.UpdateUserMetadata(ctx, ada.ID, nil, nil, &big); !IsCheckViolation(err) {
		t.Errorf("9000 bytes = %v, want a check violation", err)
	}
	if _, err := db.UpdateUserMetadata(ctx, "00000000-0000-4000-8000-000000000000", ptr("1"), nil, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown user = %v", err)
	}
}
