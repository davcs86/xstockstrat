package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
	"github.com/xstockstrat/identity/internal/token"
)

const (
	password     = "correct horse"
	secretNotice = "JWT_SECRET environment variable is required but not set. See .env.example."
	seedNotice   = "Refused default seed-admin login in production; rotate its password via scripts/manage-users.py reset-password"
)

var (
	ada     = testdata.UserRow()
	errBoom = errors.New("boom")
	// The lowest cost: these tests are not about bcrypt.
	adaHash = func() string {
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		if err != nil {
			panic(err)
		}
		return string(h)
	}()
)

func passwordUser(change ...func(*repository.PasswordUser)) *repository.PasswordUser {
	u := &repository.PasswordUser{UserID: ada.ID, Email: ada.Email, PasswordHash: adaHash, Roles: testdata.RolePointers("trader"), IsActive: true}
	for _, f := range change {
		f(u)
	}
	return u
}

func inactive(u *repository.PasswordUser) { u.IsActive = false }

func seeded(u *repository.PasswordUser) { u.PasswordHash = credential.SeedAdminHash }

func login(email, pw string) func(context.Context, identityv1.IdentityServiceClient) (proto.Message, error) {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.AuthenticateUser(ctx, &identityv1.AuthenticateUserRequest{Email: email, Password: pw})
	}
}

func byEmail(u *repository.PasswordUser) map[string]any {
	return map[string]any{"PasswordUserByEmail": u}
}

var (
	lookup       = []string{"PasswordUserByEmail(ada@example.com)"}
	storeSession = "InsertRefreshToken(" + ada.ID + ", <hash>, 2592000, nil)"
)

func loginFailure(reason string) map[string]int64 {
	return map[string]int64{"identity.login.failures{reason=" + reason + "}": 1}
}

// AC-2, AC-7, D-8
func TestAuthenticateUser(t *testing.T) {
	const badLogin = "invalid credentials"
	production := map[string]string{"APPLICATION_ENV": "production"}
	runCases(t, []rpcCase{
		{name: "no email", call: login("", password), code: 3, message: "email and password required", metrics: loginFailure("missing_fields")},
		{name: "no password", call: login(ada.Email, ""), code: 3, message: "email and password required", metrics: loginFailure("missing_fields")},
		{name: "no email in oidc mode", settings: map[string]any{"auth.mode": "oidc"}, call: login("", password), code: 3, message: "email and password required", metrics: loginFailure("missing_fields")},
		{name: "oidc mode", settings: map[string]any{"auth.mode": "oidc"}, rows: byEmail(passwordUser()), call: login(ada.Email, password), code: 7, message: "password login disabled", metrics: loginFailure("password_login_disabled")},
		{name: "unknown user", call: login(ada.Email, password), code: 16, message: badLogin, calls: lookup, metrics: loginFailure("unknown_or_inactive")},
		{name: "inactive user", rows: byEmail(passwordUser(inactive)), call: login(ada.Email, password), code: 16, message: badLogin, calls: lookup, metrics: loginFailure("unknown_or_inactive")},
		{name: "wrong password", rows: byEmail(passwordUser()), call: login(ada.Email, "wrong"), code: 16, message: badLogin, calls: lookup, metrics: loginFailure("bad_password")},
		{
			name: "blocked seed admin", env: production, rows: byEmail(passwordUser(seeded)), call: login(ada.Email, "admin"), code: 16, message: badLogin, calls: lookup,
			metrics: loginFailure("blocked_default_admin"), logs: []testdata.LogLine{logLine("WARN", seedNotice, "user_id", ada.ID)},
		},
		{name: "inactive wins over the seed block", env: production, rows: byEmail(passwordUser(seeded, inactive)), call: login(ada.Email, "admin"), code: 16, message: badLogin, calls: lookup, metrics: loginFailure("unknown_or_inactive")},
		{
			name: "database error", errs: map[string]error{"PasswordUserByEmail": errBoom}, call: login(ada.Email, password), code: 13, message: "boom", calls: lookup,
			metrics: loginFailure("internal"), logs: []testdata.LogLine{logLine("ERROR", "authenticateUser failed", "error", "boom")},
		},
		{
			name: "no signing key stores no session", env: map[string]string{"JWT_SECRET": ""}, rows: byEmail(passwordUser()), call: login(ada.Email, password), code: 13, message: secretNotice, calls: lookup,
			metrics: loginFailure("internal"), logs: []testdata.LogLine{logLine("ERROR", "authenticateUser failed", "error", secretNotice)},
		},
		{
			name: "session not stored", rows: byEmail(passwordUser()), errs: map[string]error{"InsertRefreshToken": errBoom}, call: login(ada.Email, password), code: 13, message: "boom",
			calls: append(slices.Clone(lookup), storeSession), metrics: loginFailure("internal"), logs: []testdata.LogLine{logLine("ERROR", "authenticateUser failed", "error", "boom")},
		},
		{name: "seed admin outside production", rows: byEmail(passwordUser(seeded)), call: login(ada.Email, "admin"), calls: append(slices.Clone(lookup), storeSession), logs: []testdata.LogLine{logLine("INFO", "User authenticated", "userId", ada.ID)}},
		{name: "both mode", settings: map[string]any{"auth.mode": "both"}, rows: byEmail(passwordUser()), call: login(ada.Email, password), calls: append(slices.Clone(lookup), storeSession), logs: []testdata.LogLine{logLine("INFO", "User authenticated", "userId", ada.ID)}},
	})
}

func payloadOf(t *testing.T, accessToken string) string {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(accessToken, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func at(seconds int64) *timestamppb.Timestamp { return &timestamppb.Timestamp{Seconds: seconds} }

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// wantSession checks a first-party session: the reply, the token's bytes and the stored hash.
func wantSession(t *testing.T, got *identityv1.AuthTokenResponse, store *fakeStore, ttl int64) {
	t.Helper()
	wantToken, _, _ := token.Mint(jwtSecret, token.MintClaims{UserID: ada.ID, Email: ada.Email, Roles: ada.Roles}, time.Unix(unixNow, 0), ttl)
	if got.AccessToken != wantToken {
		t.Errorf("access token payload = %s", payloadOf(t, got.AccessToken))
	}
	if !uuidV4.MatchString(got.RefreshToken) || store.hashes[len(store.hashes)-1] != credential.SHA256Hex(got.RefreshToken) {
		t.Errorf("refresh token %q is not a UUIDv4 whose SHA-256 was stored (%v)", got.RefreshToken, store.hashes)
	}
	wantProto(t, got, &identityv1.AuthTokenResponse{
		AccessToken: wantToken, RefreshToken: got.RefreshToken, ExpiresAt: at(unixNow + ttl),
		Claims: &identityv1.TokenClaims{UserId: ada.ID, Email: ada.Email, Roles: ada.Roles, IssuedAt: at(unixNow), ExpiresAt: at(unixNow + ttl)},
	})
}

// AC-1
func TestAuthenticateUser_Session(t *testing.T) {
	store := &fakeStore{rows: byEmail(passwordUser())}
	h := newHarness(t, store, nil)
	got, err := h.as(peerUI).AuthenticateUser(context.Background(), &identityv1.AuthenticateUserRequest{Email: ada.Email, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	wantSession(t, got, store, 900)
	want := `{"user_id":"` + ada.ID + `","email":"ada@example.com","roles":["trader"],"issued_at":1798000000,"expires_at":1798000900,"iat":1798000000,"exp":1798000900}`
	if payload := payloadOf(t, got.AccessToken); payload != want {
		t.Errorf("payload = %s\nwant      %s", payload, want)
	}
}

// @AC-20 @274
func TestAuthenticateUser_BlockedSeedAdmin(t *testing.T) {
	h := newHarness(t, &fakeStore{rows: byEmail(passwordUser(seeded))}, nil)
	t.Setenv("APPLICATION_ENV", "production")
	_, err := h.as(peerUI).AuthenticateUser(context.Background(), &identityv1.AuthenticateUserRequest{Email: ada.Email, Password: "admin"})
	wantStatus(t, err, 16, "invalid credentials")
	lines := h.serviceLogs()
	if len(lines) != 1 || lines[0].Fields["user_id"] != ada.ID || len(lines[0].Fields) != 1 {
		t.Errorf("logs = %v, want one line naming only the user id", lines)
	}
}

// @AC-13 @274
func TestAuthenticateUser_LogsNoSecret(t *testing.T) {
	h := newHarness(t, &fakeStore{rows: byEmail(passwordUser())}, nil)
	c := h.as(peerUI)
	got, err := c.AuthenticateUser(context.Background(), &identityv1.AuthenticateUserRequest{Email: ada.Email, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.AuthenticateUser(context.Background(), &identityv1.AuthenticateUserRequest{Email: ada.Email, Password: "not-the-password"})
	for _, line := range h.logs.Lines() {
		for name, value := range line.Fields {
			for _, secret := range []string{password, "not-the-password", ada.Email, adaHash, got.AccessToken, got.RefreshToken} {
				if text, ok := value.(string); ok && strings.Contains(text, secret) {
					t.Errorf("%q carries a secret or the email in %s", line.Msg, name)
				}
			}
		}
	}
}

// AC-18: the lifetimes and the login mode follow the live config between two calls.
func TestLiveConfig(t *testing.T) {
	store := &fakeStore{rows: byEmail(passwordUser())}
	h := newHarness(t, store, nil)
	c := h.as(peerUI)
	call := func() (*identityv1.AuthTokenResponse, error) {
		return c.AuthenticateUser(context.Background(), &identityv1.AuthenticateUserRequest{Email: ada.Email, Password: password})
	}
	first, err := call()
	if err != nil {
		t.Fatal(err)
	}
	wantSession(t, first, store, 900)

	h.configure(map[string]any{"jwt.access_ttl_seconds": 60, "jwt.refresh_ttl_seconds": 120, "auth.mode": "sso-only"})
	second, err := call()
	if err != nil {
		t.Fatal(err)
	}
	wantSession(t, second, store, 60)
	if last := store.calls[len(store.calls)-1]; !strings.Contains(last, ", 120, nil)") {
		t.Errorf("refresh token stored by %s, want the new 120 s lifetime", last)
	}
	if _, err := call(); err != nil {
		t.Errorf("an unknown mode must keep password login open: %v", err)
	}
	warnings := slices.DeleteFunc(h.serviceLogs(), func(l testdata.LogLine) bool { return l.Msg != "auth_mode_invalid" })
	wantEqual(t, "warnings", warnings, []testdata.LogLine{logLine("WARN", "auth_mode_invalid", "value", "sso-only")})

	h.configure(map[string]any{"auth.mode": "oidc"})
	_, err = call()
	wantStatus(t, err, 7, "password login disabled")
}

func signed(claims token.MintClaims, secret string, issued, ttl int64) string {
	tok, _, _ := token.Mint(secret, claims, time.Unix(issued, 0), ttl)
	return tok
}

func validate(tok string) func(context.Context, identityv1.IdentityServiceClient) (proto.Message, error) {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.ValidateToken(ctx, &identityv1.ValidateTokenRequest{Token: tok})
	}
}

// signRaw signs arbitrary claims with the service's key.
func signRaw(t *testing.T, payload string) string {
	t.Helper()
	unsigned := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, []byte(jwtSecret))
	mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// AC-4, AC-23
func TestValidateToken(t *testing.T) {
	failure := func(reason string) map[string]int64 {
		return map[string]int64{"identity.token.validate_failures{reason=" + reason + "}": 1}
	}
	claims := token.MintClaims{UserID: ada.ID, Email: ada.Email, Roles: ada.Roles}
	audience := "https://mcp.example"
	withAudience := claims
	withAudience.Audience = &audience
	valid := signed(claims, jwtSecret, unixNow, 900)
	const refused = "invalid or expired token"
	runCases(t, []rpcCase{
		{name: "no token", call: validate(""), code: 3, message: "token required", metrics: failure("missing_token")},
		{name: "valid", call: validate(valid), reply: &identityv1.TokenClaims{UserId: ada.ID, Email: ada.Email, Roles: ada.Roles, IssuedAt: at(unixNow), ExpiresAt: at(unixNow + 900)}},
		{name: "audience", call: validate(signed(withAudience, jwtSecret, unixNow, 900)), reply: &identityv1.TokenClaims{UserId: ada.ID, Email: ada.Email, Roles: ada.Roles, IssuedAt: at(unixNow), ExpiresAt: at(unixNow + 900), Aud: audience}},
		{name: "expires this second", call: validate(signed(claims, jwtSecret, unixNow-900, 900)), code: 16, message: refused, metrics: failure("expired")},
		{name: "expires next second", call: validate(signed(claims, jwtSecret, unixNow-899, 900)), reply: &identityv1.TokenClaims{UserId: ada.ID, Email: ada.Email, Roles: ada.Roles, IssuedAt: at(unixNow - 899), ExpiresAt: at(unixNow + 1)}},
		{name: "another key", call: validate(signed(claims, "other", unixNow, 900)), code: 16, message: refused, metrics: failure("invalid")},
		{name: "not a token", call: validate("abc"), code: 16, message: refused, metrics: failure("invalid")},
		{name: "alg none", call: validate("eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." + strings.Split(valid, ".")[1] + "."), code: 16, message: refused, metrics: failure("invalid")},
		{name: "alg HS384", call: validate("eyJhbGciOiJIUzM4NCIsInR5cCI6IkpXVCJ9." + strings.Join(strings.Split(valid, ".")[1:], ".")), code: 16, message: refused, metrics: failure("invalid")},
		{name: "payload is not JSON", call: validate("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.aGVsbG8.x"), code: 16, message: refused, metrics: failure("other")},
		{name: "claim of another type", call: validate(signRaw(t, `{"user_id":5}`)), code: 16, message: refused, metrics: failure("invalid")},
		{name: "time out of range", call: validate(signRaw(t, `{"issued_at":9e15}`)), code: 13, message: "Error serializing response"},
		{name: "no claims", call: validate(signRaw(t, `{}`)), reply: &identityv1.TokenClaims{IssuedAt: at(unixNow), ExpiresAt: at(0)}},
	})
}

// AC-23
func TestValidateToken_MissingSecretIsLoggedOnce(t *testing.T) {
	h := newHarness(t, &fakeStore{}, nil)
	t.Setenv("JWT_SECRET", "")
	for range 2 {
		_, err := h.as(peerUI).ValidateToken(context.Background(), &identityv1.ValidateTokenRequest{Token: "abc"})
		wantStatus(t, err, 16, "invalid or expired token")
	}
	wantEqual(t, "logs", h.serviceLogs(), []testdata.LogLine{logLine("ERROR", "ValidateToken: JWT secret missing")})
	wantEqual(t, "metrics", h.totals(), map[string]int64{"identity.token.validate_failures{reason=secret_missing}": 2})
}

func rotated(clientID *string) map[string]any {
	return map[string]any{"RotateRefreshToken": &repository.RotatedRow{UserID: ada.ID, ClientID: clientID, Email: ada.Email, Roles: testdata.RolePointers("trader")}}
}

func TestRefreshToken(t *testing.T) {
	call := func(raw string) func(context.Context, identityv1.IdentityServiceClient) (proto.Message, error) {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.RefreshToken(ctx, &identityv1.RefreshTokenRequest{RefreshToken: raw})
		}
	}
	rotate := []string{"RotateRefreshToken(<hash>, false)"}
	runCases(t, []rpcCase{
		{name: "no token", call: call(""), code: 3, message: "refreshToken required"},
		{name: "not claimed", call: call("r"), code: 16, message: "invalid or expired refresh token", calls: rotate, metrics: map[string]int64{"identity.refresh.rejections{kind=first_party}": 1}},
		{name: "database error", errs: map[string]error{"RotateRefreshToken": errBoom}, call: call("r"), code: 13, message: "boom", calls: rotate, logs: []testdata.LogLine{logLine("ERROR", "refreshToken failed", "error", "boom")}},
		{
			name: "no signing key after the rotation", env: map[string]string{"JWT_SECRET": ""}, rows: rotated(nil), call: call("r"), code: 13, message: secretNotice,
			calls: append(slices.Clone(rotate), "successor(<hash>, 2592000)"), logs: []testdata.LogLine{logLine("ERROR", "refreshToken failed", "error", secretNotice)},
		},
	})

	store := &fakeStore{rows: rotated(nil)}
	h := newHarness(t, store, nil)
	got, err := h.as(peerUI).RefreshToken(context.Background(), &identityv1.RefreshTokenRequest{RefreshToken: "presented"})
	if err != nil {
		t.Fatal(err)
	}
	wantSession(t, got, store, 900)
	if store.hashes[0] != credential.SHA256Hex("presented") {
		t.Errorf("looked up %s, want the SHA-256 of the presented token", store.hashes[0])
	}
	wantEqual(t, "logs", h.serviceLogs(), []testdata.LogLine{logLine("INFO", "Token refreshed", "userId", ada.ID)})
}

// AC-5, D-7, D-8
func TestRevokeToken(t *testing.T) {
	call := func(tok string) func(context.Context, identityv1.IdentityServiceClient) (proto.Message, error) {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.RevokeToken(ctx, &identityv1.RevokeTokenRequest{Token: tok})
		}
	}
	claims := token.MintClaims{UserID: ada.ID, Email: ada.Email}
	valid := signed(claims, jwtSecret, unixNow, 900)
	done := &identityv1.RevokeTokenResponse{Success: true}
	revoke := []string{"RevokeRefreshTokens(" + ada.ID + ")"}
	revoked := []testdata.LogLine{logLine("INFO", "Tokens revoked", "userId", ada.ID)}
	unverifiable := map[string]int64{"identity.revoke.unverifiable": 1}
	ignored := func(class string) []testdata.LogLine {
		return []testdata.LogLine{logLine("WARN", "RevokeToken: unverifiable token ignored", "errorName", class)}
	}
	noSecret := map[string]string{"JWT_SECRET": ""}
	runCases(t, []rpcCase{
		{name: "no token", call: call(""), reply: done},
		{name: "no token, no signing key", env: noSecret, call: call(""), reply: done},
		{name: "valid", call: call(valid), reply: done, calls: revoke, logs: revoked},
		{name: "expired", call: call(signed(claims, jwtSecret, unixNow-5000, 900)), reply: done, calls: revoke, logs: revoked},
		{name: "odd claims elsewhere", call: call(signRaw(t, `{"user_id":"`+ada.ID+`","roles":7,"issued_at":"x"}`)), reply: done, calls: revoke, logs: revoked},
		{name: "another key", call: call(signed(claims, "other", unixNow, 900)), reply: done, metrics: unverifiable, logs: ignored("JsonWebTokenError")},
		{name: "not a token", call: call("abc"), reply: done, metrics: unverifiable, logs: ignored("JsonWebTokenError")},
		{name: "alg HS384", call: call("eyJhbGciOiJIUzM4NCIsInR5cCI6IkpXVCJ9." + strings.Join(strings.Split(valid, ".")[1:], ".")), reply: done, metrics: unverifiable, logs: ignored("JsonWebTokenError")},
		{name: "alg none", call: call("eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." + strings.Split(valid, ".")[1] + "."), reply: done, metrics: unverifiable, logs: ignored("JsonWebTokenError")},
		{name: "not active yet", call: call(signRaw(t, `{"user_id":"x","nbf":1798000100}`)), reply: done, metrics: unverifiable, logs: ignored("NotBeforeError")},
		{name: "payload is not JSON", call: call("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.aGVsbG8.x"), reply: done, metrics: unverifiable, logs: ignored("SyntaxError")},
		{name: "empty user id", call: call(signRaw(t, `{"user_id":""}`)), reply: done},
		{name: "user id of another type", call: call(signRaw(t, `{"user_id":5}`)), code: 13, message: "invalid user_id claim"},
		{name: "no signing key", env: noSecret, call: call(valid), code: 13, message: secretNotice},
		{name: "database error is not logged", errs: map[string]error{"RevokeRefreshTokens": errBoom}, call: call(valid), code: 13, message: "boom", calls: revoke},
	})
}
