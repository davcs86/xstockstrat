package testdata

import "time"

// User is one identity.users row. It has plain fields so that every package's tests can map it to
// their own row type.
type User struct {
	ID        string
	Email     string
	Roles     []string
	Active    bool
	CreatedAt time.Time
}

// UserRow is an active trader; each override changes one field.
func UserRow(overrides ...func(*User)) User {
	u := User{
		ID:        "0b0e7e8a-6d1f-4c39-9d3e-0d6f0f5f3a11",
		Email:     "ada@example.com",
		Roles:     []string{"trader"},
		Active:    true,
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	for _, override := range overrides {
		override(&u)
	}
	return u
}

// RolePointers is the scanned form of a text[] column, whose elements may be NULL.
func RolePointers(roles ...string) []*string {
	out := make([]*string, len(roles))
	for i := range roles {
		out[i] = &roles[i]
	}
	return out
}
