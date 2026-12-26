// Package credential holds the formats of every secret the service stores: rows written by the
// earlier Node.js service and by scripts/manage-users.py stay valid.
package credential

import (
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	passwordCost = 10
	hashLength   = 60
	// bcrypt reads no further; the library refuses a longer password instead of truncating it.
	maxPasswordBytes = 72
)

// SeedAdminHash must equal the hash in migrations/002_seed_admin.up.sql (the password is "admin").
const SeedAdminHash = "$2b$10$qLw/k7U.sIgBzT67i/VsJOi.TZqxmIgJWAAV3YW4aR4DAm.IExWWm"

// BlockedDefaultAdmin: the committed seed credential must not open a production deployment.
func BlockedDefaultAdmin(hash, appEnv string) bool {
	return appEnv == "production" && hash == SeedAdminHash
}

// Hash writes the $2b$ prefix the other writers use; the library writes $2a$ for the same digest.
func Hash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(truncate(password), passwordCost)
	if err != nil {
		return "", err
	}
	return "$2b$" + strings.TrimPrefix(string(hash), "$2a$"), nil
}

// Verify is false for every malformed hash. The library alone would accept any minor version.
func Verify(password, hash string) bool {
	if len(hash) != hashLength || (!strings.HasPrefix(hash, "$2a$") && !strings.HasPrefix(hash, "$2b$")) {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), truncate(password)) == nil
}

func truncate(password string) []byte {
	b := []byte(password)
	return b[:min(len(b), maxPasswordBytes)]
}
