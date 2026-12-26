// Package token mints and verifies the platform's HS256 access tokens. The UI (jose) and the agent
// verify them too, and sessions outlive a deployment: the bytes are a contract.
package token

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xstockstrat/identity/internal/wire"
)

var ErrSecretMissing = errors.New("JWT_SECRET environment variable is required but not set. See .env.example.") //nolint:staticcheck // ST1005: the text is a reply

// Secret is read from the environment on every use: the signing key is never a config key.
func Secret() (string, error) {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		return s, nil
	}
	return "", ErrSecretMissing
}

// MintClaims: a nil Audience writes no aud claim. The UI refuses a token that has one, even "".
type MintClaims struct {
	UserID   string
	Email    string
	Roles    []string
	Audience *string
}

const mintHeader = `{"alg":"HS256","typ":"JWT"}`

// Mint writes the payload by hand: the claim order and the string escaping are part of the contract.
func Mint(secret string, c MintClaims, now time.Time, ttlSeconds int64) (token string, issuedAt, expiresAt int64) {
	issuedAt = now.Unix()
	expiresAt = issuedAt + ttlSeconds

	p := wire.AppendString([]byte(`{"user_id":`), c.UserID)
	p = wire.AppendString(append(p, `,"email":`...), c.Email)
	p = append(p, `,"roles":[`...)
	for i, role := range c.Roles {
		if i > 0 {
			p = append(p, ',')
		}
		p = wire.AppendString(p, role)
	}
	p = strconv.AppendInt(append(p, `],"issued_at":`...), issuedAt, 10)
	p = strconv.AppendInt(append(p, `,"expires_at":`...), expiresAt, 10)
	if c.Audience != nil {
		p = wire.AppendString(append(p, `,"aud":`...), *c.Audience)
	}
	p = strconv.AppendInt(append(p, `,"iat":`...), issuedAt, 10)
	p = strconv.AppendInt(append(p, `,"exp":`...), expiresAt, 10)
	p = append(p, '}')

	signed := base64.RawURLEncoding.EncodeToString([]byte(mintHeader)) + "." + base64.RawURLEncoding.EncodeToString(p)
	return signed + "." + signature(secret, signed), issuedAt, expiresAt
}

func signature(secret, signed string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signed))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// The classes a failed verification falls into. They are logged and decide the metric reason.
const (
	ClassExpired   = "TokenExpiredError"
	ClassInvalid   = "JsonWebTokenError"
	ClassNotBefore = "NotBeforeError"
	ClassSyntax    = "SyntaxError"
	ClassType      = "TypeError"
)

type Failure struct{ Class string }

func (f *Failure) Error() string { return f.Class }

// Reason is the identity.token.validate_failures label of a class. secret_missing is the caller's.
func Reason(class string) string {
	switch class {
	case ClassExpired:
		return "expired"
	case ClassInvalid, ClassNotBefore:
		return "invalid"
	default:
		return "other"
	}
}

// Raw holds the claims of a verified token as JSON values; numbers are json.Number.
type Raw map[string]any

var compactForm = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*$`)

// Verify keeps the check order callers' metrics and logs depend on: payload syntax, then algorithm,
// then signature, then nbf, then exp. No claim is read before the signature has matched.
func Verify(token, secret string, now time.Time, ignoreExpiry bool) (Raw, *Failure) {
	if !compactForm.MatchString(token) {
		return nil, &Failure{ClassInvalid}
	}
	segments := strings.Split(token, ".")
	headerValue, err := parseJSON(decodeSegment(segments[0]))
	if err != nil {
		return nil, &Failure{ClassInvalid}
	}
	header, _ := headerValue.(map[string]any)

	payloadText := decodeSegment(segments[1])
	var payload any = string(payloadText)
	if header["typ"] == "JWT" {
		if payload, err = parseJSON(payloadText); err != nil {
			return nil, &Failure{ClassSyntax}
		}
	}

	// Exactly one algorithm is accepted, whatever the header asks for.
	if segments[2] == "" || header["alg"] != "HS256" {
		return nil, &Failure{ClassInvalid}
	}
	want := signature(secret, segments[0]+"."+segments[1])
	if !hmac.Equal([]byte(segments[2]), []byte(want)) {
		return nil, &Failure{ClassInvalid}
	}
	if payload == nil {
		return nil, &Failure{ClassType}
	}

	claims := claimsOf(payload)
	clock := float64(now.Unix())
	if nbf, present := claims["nbf"]; present {
		at, ok := number(nbf)
		if !ok {
			return nil, &Failure{ClassInvalid}
		}
		if at > clock {
			return nil, &Failure{ClassNotBefore}
		}
	}
	if exp, present := claims["exp"]; present && !ignoreExpiry {
		at, ok := number(exp)
		if !ok {
			return nil, &Failure{ClassInvalid}
		}
		if clock >= at {
			return nil, &Failure{ClassExpired}
		}
	}
	return claims, nil
}

// claimsOf looks once inside a payload that is itself text; anything but an object has no claims.
func claimsOf(payload any) Raw {
	if text, ok := payload.(string); ok {
		if inner, err := parseJSON([]byte(text)); err == nil {
			payload = inner
		}
	}
	object, _ := payload.(map[string]any)
	return object
}

// decodeSegment ignores a dangling last character, which carries less than one byte.
func decodeSegment(segment string) []byte {
	if len(segment)%4 == 1 {
		segment = segment[:len(segment)-1]
	}
	decoded, _ := base64.RawURLEncoding.DecodeString(segment)
	return decoded
}

func parseJSON(data []byte) (any, error) {
	if !json.Valid(data) {
		return nil, errors.New("not JSON")
	}
	if !utf8.Valid(data) {
		data = bytes.ToValidUTF8(data, []byte("\uFFFD"))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var v any
	err := decoder.Decode(&v)
	return v, err
}

// number reads a JSON number beyond float64 as an infinity.
func number(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(n.String(), 64)
	return f, err == nil || math.IsInf(f, 0)
}
