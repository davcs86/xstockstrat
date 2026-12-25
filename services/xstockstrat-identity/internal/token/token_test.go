package token

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xstockstrat/identity/internal/testdata"
)

type mintVector struct {
	Name, Secret, Token string
	UserID              string `json:"user_id"`
	Email               string
	Roles               []string
	Aud                 *string
	Now, TTL            int64
}

func (v mintVector) mint() (string, int64, int64) {
	return Mint(v.Secret, MintClaims{UserID: v.UserID, Email: v.Email, Roles: v.Roles, Audience: v.Aud}, time.Unix(v.Now, 987654321), v.TTL)
}

func segment(t *testing.T, token string, i int) string {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[i])
	if err != nil {
		t.Fatalf("segment %d: %v", i, err)
	}
	return string(b)
}

// AC-1, AC-3: the minted bytes are jsonwebtoken's own, so every existing verifier accepts them.
func TestMint_ReproducesEveryRecordedToken(t *testing.T) {
	for _, v := range testdata.Load[mintVector](t, "jwt_mint") {
		t.Run(v.Name, func(t *testing.T) {
			got, issuedAt, expiresAt := v.mint()
			if got != v.Token {
				t.Errorf("payload = %s\nwant      %s", segment(t, got, 1), segment(t, v.Token, 1))
			}
			if issuedAt != v.Now || expiresAt != v.Now+v.TTL {
				t.Errorf("times = %d, %d, want %d, %d", issuedAt, expiresAt, v.Now, v.Now+v.TTL)
			}
		})
	}
}

// AC-1: the claim order is part of the contract, and a first-party token has no aud claim at all.
func TestMint_ClaimLayout(t *testing.T) {
	empty := ""
	for name, tc := range map[string]struct {
		audience *string
		want     []string
	}{
		"first party":    {nil, []string{"user_id", "email", "roles", "issued_at", "expires_at", "iat", "exp"}},
		"empty audience": {&empty, []string{"user_id", "email", "roles", "issued_at", "expires_at", "aud", "iat", "exp"}},
	} {
		t.Run(name, func(t *testing.T) {
			tok, _, _ := Mint("s", MintClaims{UserID: "u-1", Email: "e", Roles: nil, Audience: tc.audience}, time.Unix(1798000000, 0), 900)
			if h := segment(t, tok, 0); h != `{"alg":"HS256","typ":"JWT"}` {
				t.Errorf("header = %s", h)
			}
			payload := segment(t, tok, 1)
			var keys []string
			for _, m := range regexp.MustCompile(`"([a-z_]+)":`).FindAllStringSubmatch(payload, -1) {
				keys = append(keys, m[1])
			}
			if !slices.Equal(keys, tc.want) {
				t.Errorf("claims = %v, want %v", keys, tc.want)
			}
			if !strings.Contains(payload, `"roles":[]`) {
				t.Errorf("no roles must be written as an empty array: %s", payload)
			}
		})
	}
}

type verifyVector struct {
	Name, Token, Secret, Class, Claims string
	Now                                int64
	IgnoreExpiry                       bool `json:"ignore_expiry"`
	OK                                 bool
}

// asRecorded renders raw as JSON.stringify renders the claims: an infinite number is null.
func asRecorded(t *testing.T, raw Raw) any {
	t.Helper()
	var normalize func(any) any
	normalize = func(v any) any {
		switch v := v.(type) {
		case json.Number:
			f, _ := number(v)
			if f > 1e308 || f < -1e308 {
				return nil
			}
			return f
		case map[string]any:
			for k := range v {
				v[k] = normalize(v[k])
			}
		case []any:
			for i := range v {
				v[i] = normalize(v[i])
			}
		}
		return v
	}
	if raw == nil {
		return map[string]any{}
	}
	return normalize(map[string]any(raw))
}

// AC-3, AC-4, AC-5: outcome, failure class and claims of every recorded token.
func TestVerify_MatchesEveryRecordedOutcome(t *testing.T) {
	seen := map[string]int{}
	for _, v := range testdata.Load[verifyVector](t, "jwt_verify") {
		seen[v.Class]++
		t.Run(v.Name, func(t *testing.T) {
			raw, failure := Verify(v.Token, v.Secret, time.Unix(v.Now, 999_000_000), v.IgnoreExpiry)
			if (failure == nil) != v.OK {
				t.Fatalf("failure = %v, want ok = %v (class %q)", failure, v.OK, v.Class)
			}
			if failure != nil {
				if failure.Class != v.Class {
					t.Errorf("class = %s, want %s", failure.Class, v.Class)
				}
				if raw != nil {
					t.Errorf("a refused token returned claims: %v", raw)
				}
				return
			}
			var want any
			if err := json.Unmarshal([]byte(v.Claims), &want); err != nil {
				t.Fatalf("recorded claims: %v", err)
			}
			if got := asRecorded(t, raw); !reflect.DeepEqual(got, want) {
				t.Errorf("claims = %v, want %v", got, want)
			}
		})
	}
	for _, class := range []string{"", ClassExpired, ClassInvalid, ClassNotBefore, ClassSyntax, ClassType} {
		if seen[class] == 0 {
			t.Errorf("no vector covers class %q", class)
		}
	}
}

func TestReason(t *testing.T) {
	for class, want := range map[string]string{
		ClassExpired: "expired", ClassInvalid: "invalid", ClassNotBefore: "invalid", ClassSyntax: "other", ClassType: "other", "": "other",
	} {
		if got := Reason(class); got != want {
			t.Errorf("Reason(%q) = %q, want %q", class, got, want)
		}
	}
}

func TestSecret_ReadFromTheEnvironmentOnEveryCall(t *testing.T) {
	t.Setenv("JWT_SECRET", "one")
	if s, err := Secret(); s != "one" || err != nil {
		t.Fatalf("Secret = %q, %v", s, err)
	}
	t.Setenv("JWT_SECRET", "two")
	if s, err := Secret(); s != "two" || err != nil {
		t.Fatalf("Secret after a change = %q, %v", s, err)
	}
	t.Setenv("JWT_SECRET", "")
	if _, err := Secret(); err == nil || err.Error() != "JWT_SECRET environment variable is required but not set. See .env.example." {
		t.Fatalf("Secret when empty = %v", err)
	}
}
