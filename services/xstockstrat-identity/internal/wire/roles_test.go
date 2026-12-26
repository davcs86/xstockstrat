package wire

import (
	"encoding/hex"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/testdata"
)

const (
	unspecified = identityv1.Role_ROLE_UNSPECIFIED
	admin       = identityv1.Role_ROLE_ADMIN
	trader      = identityv1.Role_ROLE_TRADER
	viewer      = identityv1.Role_ROLE_VIEWER
)

func stored(names ...string) []*string {
	out := make([]*string, len(names))
	for i := range names {
		out[i] = &names[i]
	}
	return out
}

// AC-13
func TestRoles(t *testing.T) {
	if got := RolesToStrings([]identityv1.Role{viewer, unspecified, admin, 99, trader, admin}); !slices.Equal(got, []string{"viewer", "admin", "trader", "admin"}) {
		t.Errorf("RolesToStrings = %v", got)
	}
	for _, roles := range [][]identityv1.Role{nil, {}, {unspecified}, {99}} {
		if got := RolesToStrings(roles); got == nil || len(got) != 0 {
			t.Errorf("RolesToStrings(%v) = %#v, want an empty non-nil slice", roles, got)
		}
	}
	withNull := append(stored("admin", "auditor", "trader", "viewer", ""), nil)
	if got := StringsToRoles(withNull); !slices.Equal(got, []identityv1.Role{admin, unspecified, trader, viewer, unspecified, unspecified}) {
		t.Errorf("StringsToRoles = %v", got)
	}
	if got := NonNull(withNull); !slices.Equal(got, []string{"admin", "auditor", "trader", "viewer", ""}) {
		t.Errorf("NonNull = %v", got)
	}
	if got := NonNull(nil); got == nil {
		t.Error("NonNull(nil) is nil: a token's roles claim would be null")
	}
}

type roleVectors struct {
	Resolve roleVector `json:"resolve_external_identity_response"`
	GetUser roleVector `json:"get_user_response"`
	Set     roleVector `json:"set_user_roles_request"`
	Create  roleVector `json:"create_user_request"`
}

type roleVector struct {
	Hex   string
	Roles []identityv1.Role
}

// PLAT-23: the agent and the UI pin the same bytes.
func TestRoleWire_SharedVectors(t *testing.T) {
	var v roleVectors
	testdata.Shared(t, "identity-role-wire-vectors.json", &v)

	resolve, getUser := &identityv1.ResolveExternalIdentityResponse{}, &identityv1.GetUserResponse{}
	setRoles, create := &identityv1.SetUserRolesRequest{}, &identityv1.CreateUserRequest{}
	for name, tc := range map[string]struct {
		vector roleVector
		msg    proto.Message
		roles  func() []identityv1.Role
	}{
		"resolve":  {v.Resolve, resolve, resolve.GetRoles},
		"get user": {v.GetUser, getUser, func() []identityv1.Role { return getUser.GetUser().GetRoles() }},
		"set":      {v.Set, setRoles, setRoles.GetRoles},
		"create":   {v.Create, create, create.GetRoles},
	} {
		raw, err := hex.DecodeString(tc.vector.Hex)
		if err != nil || len(raw) == 0 {
			t.Fatalf("%s: vector hex %q: %v", name, tc.vector.Hex, err)
		}
		if err := proto.Unmarshal(raw, tc.msg); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(tc.vector.Roles) == 0 || !slices.Equal(tc.roles(), tc.vector.Roles) {
			t.Errorf("%s: roles = %v, want %v", name, tc.roles(), tc.vector.Roles)
		}
		if back := StringsToRoles(stored(RolesToStrings(tc.roles())...)); !slices.Equal(back, tc.roles()) {
			t.Errorf("%s: roles %v map back to %v", name, tc.roles(), back)
		}
		again, err := proto.MarshalOptions{Deterministic: true}.Marshal(tc.msg)
		if err != nil || hex.EncodeToString(again) != tc.vector.Hex {
			t.Errorf("%s: re-encoded to %x (%v), want %s", name, again, err, tc.vector.Hex)
		}
	}
}
