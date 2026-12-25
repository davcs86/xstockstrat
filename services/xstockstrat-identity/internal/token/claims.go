package token

import (
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/xstockstrat/identity/internal/wire"
)

var (
	// ErrClaimType: the token is correctly signed but holds a claim no minter here writes.
	ErrClaimType   = errors.New("claim of an unexpected type")
	ErrUserIDClaim = errors.New("invalid user_id claim")
)

type Claims struct {
	UserID    string
	Email     string
	Roles     []string
	IssuedAt  *timestamppb.Timestamp
	ExpiresAt *timestamppb.Timestamp
	Audience  string
}

// ValidateClaims reads a verified token's claims. A missing or null claim has a default; expires_at
// falls back to exp.
func ValidateClaims(raw Raw, now time.Time) (Claims, error) {
	var c Claims
	for name, into := range map[string]*string{"user_id": &c.UserID, "email": &c.Email, "aud": &c.Audience} {
		if raw[name] == nil {
			continue
		}
		s, ok := raw[name].(string)
		if !ok {
			return Claims{}, ErrClaimType
		}
		*into = s
	}
	if raw["roles"] != nil {
		list, ok := raw["roles"].([]any)
		if !ok {
			return Claims{}, ErrClaimType
		}
		for _, element := range list {
			role, ok := element.(string)
			if !ok {
				return Claims{}, ErrClaimType
			}
			c.Roles = append(c.Roles, role)
		}
	}

	issuedAt, ok := firstNumber(float64(now.Unix()), raw["issued_at"])
	expiresAt, okExpires := firstNumber(0, raw["expires_at"], raw["exp"])
	if !ok || !okExpires {
		return Claims{}, ErrClaimType
	}
	var err error
	if c.IssuedAt, err = wire.SecondsToTimestamp(issuedAt); err != nil {
		return Claims{}, err
	}
	if c.ExpiresAt, err = wire.SecondsToTimestamp(expiresAt); err != nil {
		return Claims{}, err
	}
	return c, nil
}

func firstNumber(def float64, candidates ...any) (float64, bool) {
	for _, v := range candidates {
		if v != nil {
			return number(v)
		}
	}
	return def, true
}

// UserID reads only the user_id claim: an odd value elsewhere must not stop a revocation.
func UserID(raw Raw) (id string, present bool, err error) {
	switch v := raw["user_id"].(type) {
	case nil:
		return "", false, nil
	case string:
		return v, v != "", nil
	case bool:
		if !v {
			return "", false, nil
		}
	default:
		if n, ok := number(v); ok && n == 0 {
			return "", false, nil
		}
	}
	return "", false, ErrUserIDClaim
}
