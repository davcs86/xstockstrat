package credential

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"github.com/xstockstrat/identity/internal/testdata"
)

type hashVector struct {
	Name     string
	Password string `json:"password_b64"`
	Hash     string
	Expect   bool
}

// AC-6: hashes of the Node.js service and of scripts/manage-users.py (Python) keep their verdicts.
func TestVerify_MatchesEveryRecordedVerdict(t *testing.T) {
	for _, v := range testdata.Load[hashVector](t, "bcrypt") {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()
			password, err := base64.StdEncoding.DecodeString(v.Password)
			if err != nil {
				t.Fatal(err)
			}
			if got := Verify(string(password), v.Hash); got != v.Expect {
				t.Errorf("Verify = %v, want %v", got, v.Expect)
			}
		})
	}
}

func TestHash_FormatAndTruncation(t *testing.T) {
	long := strings.Repeat("a", 80)
	for name, password := range map[string]string{"non-ASCII": "pässword", "empty": "", "80 bytes": long, "NUL": "ab\x00cd"} {
		hash, err := Hash(password)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(hash) != 60 || !strings.HasPrefix(hash, "$2b$10$") {
			t.Errorf("%s: hash %q, want 60 characters starting $2b$10$", name, hash)
		}
		if !Verify(password, hash) || Verify(password+"x", hash) != (len(password) >= 72) {
			t.Errorf("%s: the hash does not verify exactly its own password", name)
		}
	}
	hash, _ := Hash(long)
	if !Verify(long[:72], hash) || Verify(long[:71], hash) {
		t.Error("only the first 72 bytes of a password count")
	}
}

// AC-7
func TestBlockedDefaultAdmin(t *testing.T) {
	if !Verify("admin", SeedAdminHash) {
		t.Fatal("SeedAdminHash is not the seeded password's hash")
	}
	migration, err := os.ReadFile("../../migrations/002_seed_admin.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(migration), "'"+SeedAdminHash+"'") {
		t.Error("SeedAdminHash differs from migration 002")
	}
	other, _ := Hash("admin")
	for _, tc := range []struct {
		hash, env string
		want      bool
	}{
		{SeedAdminHash, "production", true},
		{SeedAdminHash, "staging", false},
		{SeedAdminHash, "development", false},
		{SeedAdminHash, "", false},
		{SeedAdminHash, "Production", false},
		{other, "production", false},
		{"", "production", false},
	} {
		if got := BlockedDefaultAdmin(tc.hash, tc.env); got != tc.want {
			t.Errorf("BlockedDefaultAdmin(%.12s…, %q) = %v, want %v", tc.hash, tc.env, got, tc.want)
		}
	}
}
