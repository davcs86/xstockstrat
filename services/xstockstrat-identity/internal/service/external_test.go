package service

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
)

const issuer = "https://auth.example"

func auditRequest(event, target, trace string) *ledgerv1.AppendEventRequest {
	r := &ledgerv1.AppendEventRequest{EventType: event, SourceService: "xstockstrat-identity", StreamKey: "user:" + target, CorrelationId: trace}
	if trace != "" {
		r.IdempotencyKey = event + ":" + target + ":" + trace
	}
	return r
}

func listAdmins(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
	return c.ListAdminUserIds(ctx, &identityv1.ListAdminUserIdsRequest{})
}

func resolve(iss, subject string) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.ResolveExternalIdentity(ctx, &identityv1.ResolveExternalIdentityRequest{Issuer: iss, Subject: subject})
	}
}

func issueSession(id string) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.IssueSessionForUser(ctx, &identityv1.IssueSessionForUserRequest{UserId: id})
	}
}

func link(id, iss, subject, pw string) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.LinkExternalIdentity(ctx, &identityv1.LinkExternalIdentityRequest{UserId: id, Issuer: iss, Subject: subject, Password: pw})
	}
}

func getLinks(id string) rpc {
	return func(ctx context.Context, c identityv1.IdentityServiceClient) (proto.Message, error) {
		return c.GetExternalIdentityLinks(ctx, &identityv1.GetExternalIdentityLinksRequest{UserId: id})
	}
}

// AC-15: no header is an alternative to the certificate, and a refused peer reaches nothing.
func TestSANGates_RefuseEveryOtherPeer(t *testing.T) {
	calls := map[string]rpc{
		"ListAdminUserIds": listAdmins, "ResolveExternalIdentity": resolve(issuer, "sub"), "IssueSessionForUser": issueSession(ada.ID),
		"LinkExternalIdentity": link(ada.ID, issuer, "sub", password), "GetExternalIdentityLinks": getLinks(ada.ID),
	}
	allowed := map[string][]string{
		"ListAdminUserIds": {peerNotify}, "ResolveExternalIdentity": {peerUI, peerAgent}, "IssueSessionForUser": {peerUI},
		"LinkExternalIdentity": {peerUI}, "GetExternalIdentityLinks": {peerUI},
	}
	peers := []string{
		peerUI, peerAgent, peerNotify, "xstockstrat-trading",
		"xstockstrat-notify-evil", "xstockstrat-uix", "evil.xstockstrat-notify", "XSTOCKSTRAT-UI", "*.xstockstrat-ui",
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{}
			h := newHarness(t, store, map[string]any{"auth.mode": "both"})
			for _, peer := range peers {
				store.calls = nil
				_, err := call(asAdmin(), h.as(peer))
				if slices.Contains(allowed[name], peer) {
					if status.Code(err) == codes.PermissionDenied || len(store.calls) == 0 {
						t.Errorf("%s: %v with calls %v, want the gate passed", peer, err, store.calls)
					}
					continue
				}
				wantStatus(t, err, 7, "peer not authorized for "+name)
				wantEqual(t, "store calls for "+peer, store.calls, []string(nil))
			}
		})
	}
}

// A refusal must come before the config read, or a stranger learns the login mode from it.
func TestSANGates_PrecedeValidationAndMode(t *testing.T) {
	for name, call := range map[string]rpc{
		"ResolveExternalIdentity": resolve("", ""), "IssueSessionForUser": issueSession(""), "LinkExternalIdentity": link("", "", "", ""), "GetExternalIdentityLinks": getLinks(""),
	} {
		h := newHarness(t, &fakeStore{}, nil)
		_, err := call(asAdmin(), h.as(peerNotify))
		wantStatus(t, err, 7, "peer not authorized for "+name)
	}
}

func TestListAdminUserIds_NotifyPeerNeedsNoHeader(t *testing.T) {
	ids := map[string]any{"AdminUserIDs": []string{"a-1", "a-2"}}
	calls, reply := []string{"AdminUserIDs()"}, &identityv1.ListAdminUserIdsResponse{UserIds: []string{"a-1", "a-2"}}
	runCases(t, []rpcCase{
		{name: "no header", peer: peerNotify, rows: ids, call: listAdmins, calls: calls, reply: reply},
		{name: "same with headers", peer: peerNotify, ctx: asAdmin(), rows: ids, call: listAdmins, calls: calls, reply: reply},
		{name: "a failure shows no database text", peer: peerNotify, errs: map[string]error{"AdminUserIDs": errBoom}, call: listAdmins, code: 13, message: "admin directory lookup failed", calls: calls},
	})
}

// AC-16
func TestResolveExternalIdentity(t *testing.T) {
	linked := func(active bool) map[string]any {
		return map[string]any{"ResolveExternalIdentity": &repository.ExternalIdentityRow{UserID: ada.ID, Roles: testdata.RolePointers("trader", "auditor"), IsActive: active}}
	}
	reply := &identityv1.ResolveExternalIdentityResponse{UserId: ada.ID, Roles: []identityv1.Role{identityv1.Role_ROLE_TRADER, identityv1.Role_ROLE_UNSPECIFIED}, IsActive: true}
	oidc, both := map[string]any{"auth.mode": "oidc"}, map[string]any{"auth.mode": "both"}
	calls := []string{"ResolveExternalIdentity(" + issuer + ", sub)"}
	runCases(t, []rpcCase{
		{name: "no issuer", settings: both, call: resolve("", "sub"), code: 3, message: "issuer and subject required"},
		{name: "no subject, in local mode", call: resolve(issuer, ""), code: 3, message: "issuer and subject required"},
		{name: "mode absent", rows: linked(true), call: resolve(issuer, "sub"), code: 9, message: "sso disabled"},
		{name: "mode local", settings: map[string]any{"auth.mode": "local"}, rows: linked(true), call: resolve(issuer, "sub"), code: 9, message: "sso disabled"},
		{name: "mode both", settings: both, rows: linked(true), call: resolve(issuer, "sub"), calls: calls, reply: reply},
		{name: "mode oidc, for the agent", peer: peerAgent, settings: oidc, rows: linked(true), call: resolve(issuer, "sub"), calls: calls, reply: reply},
		{name: "not linked", settings: oidc, call: resolve(issuer, "sub"), code: 9, message: "not linked", calls: calls},
		{name: "not linked in production", env: map[string]string{"APPLICATION_ENV": "production"}, settings: oidc, call: resolve(issuer, "sub"), code: 9, message: "not linked", calls: calls},
		{name: "inactive", settings: oidc, rows: linked(false), call: resolve(issuer, "sub"), code: 9, message: "account inactive", calls: calls},
		{name: "failure", settings: oidc, errs: map[string]error{"ResolveExternalIdentity": errBoom}, call: resolve(issuer, "sub"), code: 13, message: "resolve failed", calls: calls, logs: failedLog("resolveExternalIdentity", "boom")},
	})
}

func TestIssueSessionForUser(t *testing.T) {
	user := func(active bool) map[string]any {
		return map[string]any{"SessionUser": &repository.SessionUserRow{UserID: ada.ID, Email: ada.Email, Roles: testdata.RolePointers("trader"), IsActive: active}}
	}
	oidc := map[string]any{"auth.mode": "oidc"}
	read := []string{"SessionUser(" + ada.ID + ")"}
	runCases(t, []rpcCase{
		{name: "no user", call: issueSession(""), code: 3, message: "userId required"},
		{name: "mode absent", rows: user(true), call: issueSession(ada.ID), code: 9, message: "sso disabled"},
		{name: "mode local", settings: map[string]any{"auth.mode": "local"}, rows: user(true), call: issueSession(ada.ID), code: 9, message: "sso disabled"},
		{name: "unknown", settings: oidc, call: issueSession(ada.ID), code: 5, message: "user not found", calls: read},
		{name: "inactive", settings: oidc, rows: user(false), call: issueSession(ada.ID), code: 9, message: "account inactive", calls: read},
		{name: "read fails", settings: oidc, errs: map[string]error{"SessionUser": errBoom}, call: issueSession(ada.ID), code: 13, message: "session issue failed", calls: read, logs: failedLog("issueSessionForUser", "boom")},
		{name: "store fails", settings: oidc, rows: user(true), errs: map[string]error{"InsertRefreshToken": errBoom}, call: issueSession(ada.ID), code: 13, message: "session issue failed", calls: append(slices.Clone(read), storeSession), logs: failedLog("issueSessionForUser", "boom")},
		{name: "no signing key", env: map[string]string{"JWT_SECRET": ""}, settings: oidc, rows: user(true), call: issueSession(ada.ID), code: 13, message: "session issue failed", calls: read, logs: failedLog("issueSessionForUser", secretNotice)},
	})
	for _, mode := range []string{"both", "oidc"} {
		store := &fakeStore{rows: user(true)}
		h := newHarness(t, store, map[string]any{"auth.mode": mode})
		got, err := h.as(peerUI).IssueSessionForUser(context.Background(), &identityv1.IssueSessionForUserRequest{UserId: ada.ID})
		if err != nil {
			t.Fatal(err)
		}
		wantSession(t, got, store, 900)
	}
}

func TestLinkExternalIdentity(t *testing.T) {
	both := map[string]any{"auth.mode": "both"}
	stored := func(u *repository.PasswordUser, more ...any) map[string]any {
		rows := map[string]any{"PasswordUserByID": u}
		if len(more) > 0 {
			rows["InsertLink"] = more[0]
		}
		return rows
	}
	failure := func(reason string) map[string]int64 {
		return map[string]int64{"identity.link.failures{reason=" + reason + "}": 1}
	}
	call := link(ada.ID, issuer, "sub", password)
	read := []string{"PasswordUserByID(" + ada.ID + ")"}
	insert := append(slices.Clone(read), "InsertLink("+issuer+", sub, "+ada.ID+")")
	const missing = "userId, issuer, subject and password required"
	cases := []rpcCase{
		{name: "no user", call: link("", issuer, "sub", password), code: 3, message: missing},
		{name: "no issuer", call: link(ada.ID, "", "sub", password), code: 3, message: missing},
		{name: "no subject", call: link(ada.ID, issuer, "", password), code: 3, message: missing},
		{name: "no password", call: link(ada.ID, issuer, "sub", ""), code: 3, message: missing},
		{name: "unknown user", settings: both, call: call, code: 9, message: "invalid credentials", calls: read, metrics: failure("invalid_credentials")},
		{name: "wrong password", settings: both, rows: stored(passwordUser()), call: link(ada.ID, issuer, "sub", "wrong"), code: 9, message: "invalid credentials", calls: read, metrics: failure("invalid_credentials")},
		{name: "blocked seed admin", env: map[string]string{"APPLICATION_ENV": "production"}, settings: both, rows: stored(passwordUser(seeded)), call: link(ada.ID, issuer, "sub", "admin"), code: 9, message: "invalid credentials", calls: read, metrics: failure("invalid_credentials")},
		{name: "inactive", settings: both, rows: stored(passwordUser(inactive)), call: call, code: 9, message: "account inactive", calls: read, metrics: failure("inactive")},
		{name: "read fails", settings: both, errs: map[string]error{"PasswordUserByID": errBoom}, call: call, code: 13, message: "link failed", calls: read, metrics: failure("internal"), logs: failedLog("linkExternalIdentity", "boom")},
		{name: "subject of another account", settings: both, rows: stored(passwordUser(), "account already linked"), call: call, code: 9, message: "account already linked", calls: insert, metrics: failure("already_linked")},
		{name: "second link to the issuer", settings: both, rows: stored(passwordUser(), "already linked to this issuer"), call: call, code: 9, message: "already linked to this issuer", calls: insert, metrics: failure("already_linked_issuer")},
		{name: "insert fails", settings: both, rows: stored(passwordUser()), errs: map[string]error{"InsertLink": errBoom}, call: call, code: 13, message: "link failed", calls: insert, metrics: failure("internal"), logs: failedLog("linkExternalIdentity", "boom")},
		{name: "a duplicate the retry could not explain", settings: both, rows: stored(passwordUser()), errs: map[string]error{"InsertLink": duplicate}, call: call, code: 13, message: "link failed", calls: insert, metrics: failure("internal"), logs: failedLog("linkExternalIdentity", duplicate.Message)},
		{name: "linked", settings: both, rows: stored(passwordUser()), call: call, calls: insert, reply: &identityv1.LinkExternalIdentityResponse{}, events: []string{"identity.external.linked"}},
	}
	for name, settings := range map[string]map[string]any{"absent": nil, "local": {"auth.mode": "local"}, "oidc": {"auth.mode": "oidc"}} {
		cases = append(cases, rpcCase{name: "mode " + name, settings: settings, rows: stored(passwordUser()), call: call, code: 9, message: "link disabled", metrics: failure("link_disabled")})
	}
	runCases(t, cases)
}

// AC-17: this event carries no subject, and the user does not wait for it.
func TestLinkExternalIdentity_AuditFollowsTheReply(t *testing.T) {
	h := newHarness(t, &fakeStore{rows: map[string]any{"PasswordUserByID": passwordUser()}}, map[string]any{"auth.mode": "both"})
	release := make(chan struct{})
	h.ledger.Answer(func(context.Context) error { <-release; return status.Error(codes.Unavailable, "down") })
	if _, err := link(ada.ID, issuer, "sub", password)(with("x-user-id", ada.ID), h.as(peerUI)); err != nil {
		t.Fatalf("the audit held the reply back or failed it: %v", err)
	}
	got := h.waitForAppends(1)[0]
	close(release)
	wantEqual(t, "payload", got.Request.Payload.AsMap(), map[string]any{"user_id": ada.ID, "issuer": issuer, "outcome": "linked"})
	got.Request.Payload = nil
	wantProto(t, got.Request, auditRequest("identity.external.linked", ada.ID, ""))
	wantEqual(t, "x-user-id", got.Headers.Get("x-user-id"), []string{ada.ID})

	want := map[string]int64{"identity.audit.failures{event_type=identity.external.linked}": 1}
	eventually(t, func() bool { return len(h.totals()) > 0 })
	wantEqual(t, "metrics", h.totals(), want)
}

func TestGetExternalIdentityLinks(t *testing.T) {
	calls := []string{"LinkIssuers(" + ada.ID + ")"}
	runCases(t, []rpcCase{
		{name: "no user", call: getLinks(""), code: 3, message: "userId required"},
		{name: "none", rows: map[string]any{"LinkIssuers": []string{}}, call: getLinks(ada.ID), calls: calls, reply: &identityv1.GetExternalIdentityLinksResponse{}},
		{name: "in local mode too", rows: map[string]any{"LinkIssuers": []string{"https://a", "https://b"}}, call: getLinks(ada.ID), calls: calls, reply: &identityv1.GetExternalIdentityLinksResponse{Issuers: []string{"https://a", "https://b"}}},
		{name: "failure", errs: map[string]error{"LinkIssuers": errBoom}, call: getLinks(ada.ID), code: 13, message: "link lookup failed", calls: calls, logs: failedLog("getExternalIdentityLinks", "boom")},
	})
}

// The UI and the agent read the same file: a changed text here breaks their matching.
func TestRefusals_EqualTheSharedVectors(t *testing.T) {
	var vectors struct{ Refusals map[string][]string }
	testdata.Shared(t, "oidc-issuer-vectors.json", &vectors)
	wantEqual(t, "refusals", vectors.Refusals, map[string][]string{
		"resolve": {refusalNotLinked, refusalAccountInactive, refusalSSODisabled},
		"link":    {refusalInvalidCredentials, refusalAccountInactive, repository.RefusalAccountLinked, repository.RefusalIssuerLinked, refusalLinkDisabled},
		"session": {refusalAccountInactive, refusalSSODisabled},
	})
}
