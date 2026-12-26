package token

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/xstockstrat/identity/internal/wire"
)

func claims(t *testing.T, payload string) Raw {
	t.Helper()
	v, err := parseJSON([]byte(payload))
	if err != nil {
		t.Fatalf("payload %s: %v", payload, err)
	}
	return Raw(v.(map[string]any))
}

func TestValidateClaims_DefaultsAndPrecision(t *testing.T) {
	now := time.Unix(1798000000, 999_000_000)
	for name, tc := range map[string]struct {
		payload                 string
		issued, expires         int64
		issuedNanos, expirNanos int32
		roles                   []string
		aud                     string
	}{
		"nothing":                   {payload: `{}`, issued: 1798000000},
		"all null":                  {payload: `{"user_id":null,"email":null,"roles":null,"issued_at":null,"expires_at":null,"aud":null}`, issued: 1798000000},
		"exp stands in":             {payload: `{"exp":1798000900}`, issued: 1798000000, expires: 1798000900},
		"expires_at wins over exp":  {payload: `{"issued_at":5,"expires_at":6,"exp":7}`, issued: 5, expires: 6},
		"zero is a value":           {payload: `{"issued_at":0,"expires_at":0,"exp":7,"aud":""}`},
		"truncated to milliseconds": {payload: `{"issued_at":1.9995,"expires_at":-1.5}`, issued: 1, issuedNanos: 999_000_000, expires: -1, expirNanos: -500_000_000},
		"roles and audience":        {payload: `{"issued_at":1,"expires_at":2,"roles":["a",""],"aud":"x"}`, issued: 1, expires: 2, roles: []string{"a", ""}, aud: "x"},
	} {
		t.Run(name, func(t *testing.T) {
			c, err := ValidateClaims(claims(t, tc.payload), now)
			if err != nil {
				t.Fatal(err)
			}
			if c.UserID != "" || c.Email != "" || c.Audience != tc.aud || !slices.Equal(c.Roles, tc.roles) {
				t.Errorf("claims = %+v", c)
			}
			if c.IssuedAt.Seconds != tc.issued || c.IssuedAt.Nanos != tc.issuedNanos || c.ExpiresAt.Seconds != tc.expires || c.ExpiresAt.Nanos != tc.expirNanos {
				t.Errorf("issued %v, expires %v", c.IssuedAt, c.ExpiresAt)
			}
		})
	}
}

func TestValidateClaims_Refusals(t *testing.T) {
	for payload, want := range map[string]error{
		`{"user_id":5}`:       ErrClaimType,
		`{"user_id":{"a":1}}`: ErrClaimType,
		`{"email":true}`:      ErrClaimType,
		`{"aud":["a"]}`:       ErrClaimType,
		`{"roles":"admin"}`:   ErrClaimType,
		`{"roles":{"a":1}}`:   ErrClaimType,
		`{"roles":["a",1]}`:   ErrClaimType,
		`{"roles":[null]}`:    ErrClaimType,
		`{"issued_at":"17"}`:  ErrClaimType,
		`{"expires_at":true}`: ErrClaimType,
		`{"issued_at":9e15}`:  wire.ErrSerialize,
		`{"exp":1e999}`:       wire.ErrSerialize,
	} {
		c, err := ValidateClaims(claims(t, payload), time.Unix(1, 0))
		if !errors.Is(err, want) || !reflect.DeepEqual(c, Claims{}) {
			t.Errorf("%s: %+v, %v, want %v", payload, c, err, want)
		}
	}
}

// AC-5: only user_id decides a revocation; an odd claim elsewhere must not skip it.
func TestUserID(t *testing.T) {
	for payload, want := range map[string]struct {
		id      string
		present bool
		err     error
	}{
		`{"user_id":"u-1","roles":7,"issued_at":"x"}`: {id: "u-1", present: true},
		`{}`:                  {},
		`{"user_id":null}`:    {},
		`{"user_id":""}`:      {},
		`{"user_id":0}`:       {},
		`{"user_id":-0.0}`:    {},
		`{"user_id":false}`:   {},
		`{"user_id":true}`:    {err: ErrUserIDClaim},
		`{"user_id":5}`:       {err: ErrUserIDClaim},
		`{"user_id":[]}`:      {err: ErrUserIDClaim},
		`{"user_id":{"a":1}}`: {err: ErrUserIDClaim},
	} {
		id, present, err := UserID(claims(t, payload))
		if id != want.id || present != want.present || !errors.Is(err, want.err) {
			t.Errorf("%s: %q, %v, %v, want %+v", payload, id, present, err, want)
		}
	}
	if _, present, err := UserID(nil); present || err != nil {
		t.Errorf("no claims: %v, %v", present, err)
	}
}
