package wire

import (
	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
)

var roleNames = map[identityv1.Role]string{
	identityv1.Role_ROLE_ADMIN:  "admin",
	identityv1.Role_ROLE_TRADER: "trader",
	identityv1.Role_ROLE_VIEWER: "viewer",
}

var rolesByName = func() map[string]identityv1.Role {
	byName := make(map[string]identityv1.Role, len(roleNames))
	for role, name := range roleNames {
		byName[name] = role
	}
	return byName
}()

// RolesToStrings drops every role without a stored name. It never returns nil: users.roles is NOT
// NULL and pgx binds a nil slice as NULL.
func RolesToStrings(roles []identityv1.Role) []string {
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		if name, ok := roleNames[role]; ok {
			names = append(names, name)
		}
	}
	return names
}

// StringsToRoles maps a stored name it does not know, NULL included, to ROLE_UNSPECIFIED.
func StringsToRoles(stored []*string) []identityv1.Role {
	roles := make([]identityv1.Role, len(stored))
	for i, name := range stored {
		if name != nil {
			roles[i] = rolesByName[*name]
		}
	}
	return roles
}

// NonNull drops NULL array elements. It never returns nil: a token's roles claim is always an array.
func NonNull(stored []*string) []string {
	values := make([]string, 0, len(stored))
	for _, v := range stored {
		if v != nil {
			values = append(values, *v)
		}
	}
	return values
}
