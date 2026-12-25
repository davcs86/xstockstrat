package service

import (
	"context"
	"regexp"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
	"github.com/xstockstrat/identity/internal/token"
)

const (
	appURI    = "https://app.example/cb"
	verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

type rpc = func(context.Context, identityv1.IdentityServiceClient) (proto.Message, error)

func failedLog(rpcName, text string) []testdata.LogLine {
	return []testdata.LogLine{logLine("ERROR", rpcName+" failed", "error", text)}
}

// AC-9
func TestRegisterOAuthClient(t *testing.T) {
	call := func(name string, uris ...string) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.RegisterOAuthClient(ctx, &identityv1.RegisterOAuthClientRequest{RedirectUris: uris, ClientName: name})
		}
	}
	runCases(t, []rpcCase{
		{name: "no uri", call: call("App"), code: 3, message: "at least one redirect_uri is required"},
		{name: "http", call: call("App", appURI, "http://app.example/cb"), code: 3, message: "redirect_uris must use https"},
		{name: "scheme in upper case", call: call("App", "HTTPS://app.example/cb"), code: 3, message: "redirect_uris must use https"},
		{name: "database error", errs: map[string]error{"InsertOAuthClient": errBoom}, call: call("App", appURI), code: 13, message: "boom", calls: []string{"InsertOAuthClient([" + appURI + "], App)"}, logs: failedLog("registerOAuthClient", "boom")},
	})

	h := newHarness(t, &fakeStore{}, nil)
	got, err := h.as(peerAgent).RegisterOAuthClient(context.Background(), &identityv1.RegisterOAuthClientRequest{RedirectUris: []string{appURI}})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^oauthc_[0-9a-f]{32}$`).MatchString(got.ClientId) {
		t.Errorf("client_id = %q", got.ClientId)
	}
	createdAt := at(unixNow)
	createdAt.Nanos = 987_000_000
	wantProto(t, got, &identityv1.OAuthClient{ClientId: got.ClientId, RedirectUris: []string{appURI}, CreatedAt: createdAt})
	wantEqual(t, "logs", h.serviceLogs(), []testdata.LogLine{logLine("INFO", "OAuth client registered", "clientId", got.ClientId)})
}

func TestGetOAuthClient(t *testing.T) {
	call := func(id string) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.GetOAuthClient(ctx, &identityv1.GetOAuthClientRequest{ClientId: id})
		}
	}
	calls := []string{"OAuthClient(c1)"}
	stored := &repository.ClientRow{ClientID: "c1", RedirectURIs: append(testdata.RolePointers(appURI), nil), CreatedAt: time.Unix(5, 0)}
	runCases(t, []rpcCase{
		{name: "no id", call: call(""), code: 3, message: "client_id required"},
		{name: "unknown", call: call("c1"), code: 5, message: "client not found", calls: calls},
		{name: "database error is not logged", errs: map[string]error{"OAuthClient": errBoom}, call: call("c1"), code: 13, message: "boom", calls: calls},
		{name: "unnamed", rows: map[string]any{"OAuthClient": stored}, call: call("c1"), calls: calls, reply: &identityv1.OAuthClient{ClientId: "c1", RedirectUris: []string{appURI}, CreatedAt: at(5)}},
	})
}

func TestIssueAuthCode(t *testing.T) {
	request := func(change ...func(*identityv1.IssueAuthCodeRequest)) *identityv1.IssueAuthCodeRequest {
		r := &identityv1.IssueAuthCodeRequest{UserId: ada.ID, ClientId: "c1", RedirectUri: appURI, CodeChallenge: challenge}
		for _, f := range change {
			f(r)
		}
		return r
	}
	call := func(r *identityv1.IssueAuthCodeRequest) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.IssueAuthCode(ctx, r)
		}
	}
	const missing = "user_id, client_id, redirect_uri, code_challenge required"
	registered := map[string]any{"ClientRedirectURIs": append(testdata.RolePointers("https://b.example", appURI), nil)}
	read := []string{"ClientRedirectURIs(c1)"}
	runCases(t, []rpcCase{
		{name: "no user", call: call(request(func(r *identityv1.IssueAuthCodeRequest) { r.UserId = "" })), code: 3, message: missing},
		{name: "no client", call: call(request(func(r *identityv1.IssueAuthCodeRequest) { r.ClientId = "" })), code: 3, message: missing},
		{name: "no uri", call: call(request(func(r *identityv1.IssueAuthCodeRequest) { r.RedirectUri = "" })), code: 3, message: missing},
		{name: "no challenge", call: call(request(func(r *identityv1.IssueAuthCodeRequest) { r.CodeChallenge = "" })), code: 3, message: missing},
		{name: "unknown client", call: call(request()), code: 5, message: "client not found", calls: read},
		{name: "read fails", errs: map[string]error{"ClientRedirectURIs": errBoom}, call: call(request()), code: 13, message: "boom", calls: read, logs: failedLog("issueAuthCode", "boom")},
		{name: "unregistered uri", rows: registered, call: call(request(func(r *identityv1.IssueAuthCodeRequest) { r.RedirectUri = appURI + "/x" })), code: 3, message: "redirect_uri does not match a registered uri", calls: read},
		{
			name: "store fails", rows: registered, errs: map[string]error{"InsertAuthCode": errBoom}, call: call(request()), code: 13, message: "boom",
			calls: append(slices.Clone(read), "InsertAuthCode(<hash>, c1, "+ada.ID+", "+appURI+", "+challenge+", )"), logs: failedLog("issueAuthCode", "boom"),
		},
	})

	store := &fakeStore{rows: registered}
	h := newHarness(t, store, nil)
	got, err := h.as(peerAgent).IssueAuthCode(context.Background(), request(func(r *identityv1.IssueAuthCodeRequest) { r.Resource = "https://mcp.example" }))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(got.Code) || store.hashes[0] != credential.SHA256Hex(got.Code) {
		t.Errorf("code %q is not 64 hex characters whose SHA-256 was stored", got.Code)
	}
	wantEqual(t, "logs", h.serviceLogs(), []testdata.LogLine{logLine("INFO", "OAuth auth code issued", "clientId", "c1", "userId", ada.ID)})
}

func authCode(change ...func(*repository.AuthCodeRow)) *repository.AuthCodeRow {
	c := &repository.AuthCodeRow{
		ClientID: "c1", UserID: ada.ID, RedirectURI: appURI, CodeChallenge: challenge, ExpiresAt: time.UnixMilli(unixNow*1000 + 988),
		Email: ada.Email, Roles: testdata.RolePointers("trader"),
	}
	for _, f := range change {
		f(c)
	}
	return c
}

func exchangeRequest(change ...func(*identityv1.ExchangeAuthCodeRequest)) *identityv1.ExchangeAuthCodeRequest {
	r := &identityv1.ExchangeAuthCodeRequest{Code: "code", CodeVerifier: verifier, RedirectUri: appURI, ClientId: "c1"}
	for _, f := range change {
		f(r)
	}
	return r
}

// AC-9, AC-10, D-8
func TestExchangeAuthCode(t *testing.T) {
	call := func(change ...func(*identityv1.ExchangeAuthCodeRequest)) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.ExchangeAuthCode(ctx, exchangeRequest(change...))
		}
	}
	failure := func(reason string) map[string]int64 {
		return map[string]int64{"identity.oauth.exchange_failures{reason=" + reason + "}": 1}
	}
	stored := func(change ...func(*repository.AuthCodeRow)) map[string]any {
		return map[string]any{"AuthCode": authCode(change...)}
	}
	const refused = "invalid_grant"
	read := []string{"AuthCode(<hash>)"}
	redeem := append(slices.Clone(read), "RedeemAuthCode(<hash>, "+ada.ID+", c1)")
	runCases(t, []rpcCase{
		{name: "no code", call: call(func(r *identityv1.ExchangeAuthCodeRequest) { r.Code = "" }), code: 3, message: "code and code_verifier required", metrics: failure("missing_fields")},
		{name: "no verifier", call: call(func(r *identityv1.ExchangeAuthCodeRequest) { r.CodeVerifier = "" }), code: 3, message: "code and code_verifier required", metrics: failure("missing_fields")},
		{name: "unknown code", call: call(), code: 16, message: refused, calls: read, metrics: failure("unknown_code")},
		{name: "spent wins over expired", rows: stored(func(c *repository.AuthCodeRow) { c.ConsumedAt = ptr(time.Unix(1, 0)); c.ExpiresAt = time.Unix(1, 0) }), call: call(), code: 16, message: refused, calls: read, metrics: failure("replay")},
		{name: "expires this millisecond", rows: stored(func(c *repository.AuthCodeRow) { c.ExpiresAt = time.UnixMilli(unixNow*1000 + 987) }), call: call(), code: 16, message: refused, calls: read, metrics: failure("expired")},
		{name: "other uri", rows: stored(), call: call(func(r *identityv1.ExchangeAuthCodeRequest) { r.RedirectUri = "" }), code: 16, message: refused, calls: read, metrics: failure("client_or_redirect_mismatch")},
		{name: "other client", rows: stored(), call: call(func(r *identityv1.ExchangeAuthCodeRequest) { r.ClientId = "c2" }), code: 16, message: refused, calls: read, metrics: failure("client_or_redirect_mismatch")},
		{name: "other verifier", rows: stored(), call: call(func(r *identityv1.ExchangeAuthCodeRequest) { r.CodeVerifier = "x" }), code: 16, message: refused, calls: read, metrics: failure("pkce_mismatch")},
		{name: "lost race", rows: stored(), call: call(), code: 16, message: refused, calls: redeem, metrics: failure("redeem_race")},
		{name: "read fails", errs: map[string]error{"AuthCode": errBoom}, call: call(), code: 13, message: "boom", calls: read, metrics: failure("internal"), logs: failedLog("exchangeAuthCode", "boom")},
		{name: "redeem fails", rows: stored(), errs: map[string]error{"RedeemAuthCode": errBoom}, call: call(), code: 13, message: "boom", calls: redeem, metrics: failure("internal"), logs: failedLog("exchangeAuthCode", "boom")},
		{name: "no signing key leaves the code unspent", env: map[string]string{"JWT_SECRET": ""}, rows: stored(), call: call(), code: 13, message: secretNotice, calls: read, metrics: failure("internal"), logs: failedLog("exchangeAuthCode", secretNotice)},
	})
}

func wantOAuthTokens(t *testing.T, got *identityv1.OAuthTokenResponse, store *fakeStore, audience string) {
	t.Helper()
	wantToken, _, _ := token.Mint(jwtSecret, token.MintClaims{UserID: ada.ID, Email: ada.Email, Roles: ada.Roles, Audience: &audience}, time.Unix(unixNow, 0), 900)
	if got.AccessToken != wantToken {
		t.Errorf("access token payload = %s, want aud %q", payloadOf(t, got.AccessToken), audience)
	}
	if !uuidV4.MatchString(got.RefreshToken) || store.hashes[len(store.hashes)-1] != credential.SHA256Hex(got.RefreshToken) {
		t.Errorf("refresh token %q is not a UUIDv4 whose SHA-256 was stored", got.RefreshToken)
	}
	wantProto(t, got, &identityv1.OAuthTokenResponse{AccessToken: wantToken, TokenType: "Bearer", ExpiresIn: 900, RefreshToken: got.RefreshToken})
}

// AC-9: the requested resource wins over the one stored with the code; aud is written even when empty.
func TestExchangeAuthCode_Audience(t *testing.T) {
	for name, tc := range map[string]struct {
		requested string
		stored    *string
		want      string
	}{
		"requested": {"https://req.example", ptr("https://mcp.example"), "https://req.example"},
		"stored":    {"", ptr("https://mcp.example"), "https://mcp.example"},
		"neither":   {"", nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{rows: map[string]any{"AuthCode": authCode(func(c *repository.AuthCodeRow) { c.Resource = tc.stored }), "RedeemAuthCode": true}}
			h := newHarness(t, store, nil)
			got, err := h.as(peerAgent).ExchangeAuthCode(context.Background(), exchangeRequest(func(r *identityv1.ExchangeAuthCodeRequest) { r.Resource = tc.requested }))
			if err != nil {
				t.Fatal(err)
			}
			wantOAuthTokens(t, got, store, tc.want)
			if store.hashes[0] != credential.SHA256Hex("code") || store.hashes[1] != store.hashes[0] {
				t.Errorf("the code was looked up as %v", store.hashes[:2])
			}
			wantEqual(t, "logs", h.serviceLogs(), []testdata.LogLine{logLine("INFO", "OAuth code exchanged", "clientId", "c1", "userId", ada.ID)})
		})
	}
}

// AC-11, D-8
func TestRefreshOAuthToken(t *testing.T) {
	call := func(raw, resource string) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.RefreshOAuthToken(ctx, &identityv1.RefreshOAuthTokenRequest{RefreshToken: raw, Resource: resource})
		}
	}
	rotate := []string{"RotateRefreshToken(<hash>, true)"}
	runCases(t, []rpcCase{
		{name: "no token", call: call("", ""), code: 3, message: "refresh_token required"},
		{name: "not claimed", call: call("r", ""), code: 16, message: "invalid_grant", calls: rotate, metrics: map[string]int64{"identity.refresh.rejections{kind=oauth}": 1}},
		{name: "database error", errs: map[string]error{"RotateRefreshToken": errBoom}, call: call("r", ""), code: 13, message: "boom", calls: rotate, logs: failedLog("refreshOAuthToken", "boom")},
		{
			name: "no signing key after the rotation", env: map[string]string{"JWT_SECRET": ""}, rows: rotated(ptr("c1")), call: call("r", ""), code: 13, message: secretNotice,
			calls: append(slices.Clone(rotate), "successor(<hash>, 2592000)"), logs: failedLog("refreshOAuthToken", secretNotice),
		},
	})
	for _, resource := range []string{"", "https://mcp.example"} {
		store := &fakeStore{rows: rotated(ptr("c1"))}
		h := newHarness(t, store, nil)
		got, err := h.as(peerAgent).RefreshOAuthToken(context.Background(), &identityv1.RefreshOAuthTokenRequest{RefreshToken: "r", Resource: resource})
		if err != nil {
			t.Fatal(err)
		}
		wantOAuthTokens(t, got, store, resource)
		wantEqual(t, "logs", h.serviceLogs(), []testdata.LogLine{logLine("INFO", "OAuth token refreshed", "userId", ada.ID)})
	}
}

func TestAuthorizedApps(t *testing.T) {
	list := func(id string) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.ListAuthorizedApps(ctx, &identityv1.ListAuthorizedAppsRequest{UserId: id})
		}
	}
	revoke := func(id, client string) rpc {
		return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
			return c.RevokeAuthorizedApp(ctx, &identityv1.RevokeAuthorizedAppRequest{UserId: id, ClientId: client})
		}
	}
	apps := []repository.AppRow{
		{ClientID: "c1", ClientName: ptr("App"), RedirectURIs: testdata.RolePointers(appURI), AuthorizedAt: time.UnixMilli(5123), LastUsedAt: ptr(time.UnixMilli(6000))},
		{ClientID: "c2", AuthorizedAt: time.UnixMilli(7000)},
	}
	first := at(5)
	first.Nanos = 123_000_000
	listCall, revokeCall := []string{"AuthorizedApps(u)"}, []string{"RevokeAuthorizedApp(u, c1)"}
	runCases(t, []rpcCase{
		{name: "list without user", call: list(""), code: 3, message: "userId required"},
		{name: "list fails", errs: map[string]error{"AuthorizedApps": errBoom}, call: list("u"), code: 13, message: "boom", calls: listCall, logs: failedLog("listAuthorizedApps", "boom")},
		{name: "none", rows: map[string]any{"AuthorizedApps": []repository.AppRow{}}, call: list("u"), calls: listCall, reply: &identityv1.ListAuthorizedAppsResponse{}},
		{name: "two, one unnamed and never refreshed", rows: map[string]any{"AuthorizedApps": apps}, call: list("u"), calls: listCall, reply: &identityv1.ListAuthorizedAppsResponse{Apps: []*identityv1.AuthorizedApp{
			{ClientId: "c1", ClientName: "App", RedirectUris: []string{appURI}, AuthorizedAt: first, LastUsedAt: at(6)},
			{ClientId: "c2", ClientName: "c2", AuthorizedAt: at(7)},
		}}},
		{name: "revoke without user", call: revoke("", "c1"), code: 3, message: "userId and clientId required"},
		{name: "revoke without client", call: revoke("u", ""), code: 3, message: "userId and clientId required"},
		{name: "revoke fails", errs: map[string]error{"RevokeAuthorizedApp": errBoom}, call: revoke("u", "c1"), code: 13, message: "boom", calls: revokeCall, logs: failedLog("revokeAuthorizedApp", "boom")},
		{name: "revoked", call: revoke("u", "c1"), calls: revokeCall, reply: &identityv1.RevokeAuthorizedAppResponse{Success: true}, logs: []testdata.LogLine{logLine("INFO", "Authorized app revoked", "userId", "u", "clientId", "c1")}},
	})
}
