# Recon: fix-identity-role-enum

**Created**: 2026-11-29
**From**: product-spec.md
**Tree**: feature/fix-identity-role-enum @ bec844e (== origin; origin/main-dev a030795 merged)
**Affected services**: xstockstrat-identity, xstockstrat-agent

---

## Objective

Identity maps the proto `Role` enum as numbers, but its grpc-js codec is ts-proto with
`stringEnums=true`, so every outbound role encodes as `-1` and every inbound role is dropped. Fix
identity's mapping in both directions, make the agent fail closed (drop + warn once) on an unknown
role number, and keep the SSO unexpected-error traceback without leaking token or claims.

## Codebase Map

- **`xstockstrat-identity`** (Node/TS)
  - Entry point: `services/xstockstrat-identity/src/index.ts:45` (`grpcServer.addService(IdentityServiceService, …)` — ts-proto codec)
  - Codec: `packages/proto/buf.gen.yaml:31` (`stringEnums=true`); `packages/proto/gen/ts/identity/v1/identity.ts:31` (`enum Role` string), `:39-50` `roleFromJSON`, `:76-90` `roleToNumber` (`default: return -1`), encode `:2792`
  - Role helpers: `src/grpc/identityServiceImpl.ts:41-53` (`ROLE_ENUM_TO_STRING`, `ROLE_STRING_TO_ENUM`, `rolesToStrings`, `stringsToRoles`)
  - Outbound `Role` sites: `toUserView` `:102-110` (callers createUser `:863`, listUsers `:877`, getUser `:894`, setUserRoles `:967`, setUserActive `:1021`); `resolveExternalIdentity` `:1060`
  - Inbound `Role` sites: `createUser` `:847-848` (default `['trader']`); `setUserRoles` `:935-936` → UPDATE params `:950`, `newRolesHaveAdmin` `:936`, audit payload `:965`
  - Not affected: `TokenClaims.roles` is `repeated string` (`identity.proto:80`) — `sessionResponse` `:83-99`, `validateToken` `:265`, JWT/OAuth mints pass DB strings; `configWatcher.ts:82,89` already use string enum members
  - Last migration / config reads: not touched by this fix
- **`xstockstrat-agent`** (Python)
  - Bug site: `app/client.py:1642` (`identity_pb2.Role.Name(r)…` in `resolve_external_identity` `:1625`)
  - Canonical mapping: `app/client.py:1760-1761` (`ROLE_STRING_TO_ENUM`, `_ROLE_ENUM_TO_STRING`), filtering use `_project_user` `:1769` (silent drop)
  - SSO: `app/sso_auth.py:104-125` `_resolve` (cache `_ROLE_CACHE` `:31`, TTL 60 s `:25`, write `:124`), generic except `:151-153`, scope `:157`
  - Fail-closed scope: `app/scopes.py:39-54` `roles_to_access_scope` (unknown → nothing, empty → 0)
  - Logging: `app/main.py:44` basicConfig; OTel `LoggingHandler` `app/telemetry.py:200-208` exports `exc_info` as `exception.stacktrace`

## Patterns to REUSE

- Identity wire assertion → reuse the real-gRPC-connection test shape of `services/xstockstrat-config/src/__tests__/listKeysWire.test.ts` (ledger insights 2026-08-19, 077/078) and identity's own real `grpc.Server` + `IdentityServiceClient` harness `services/xstockstrat-identity/src/__tests__/mtls.test.ts:167-183`; `TokenClaims.encode(...).finish()` byte pattern `identityServiceImpl.test.ts:300-330`
- Identity role mapping → the generated `Role` string enum members (`Role.ROLE_ADMIN`…) from `@xstockstrat/proto/identity/v1/identity`, the same way `configWatcher.ts:82,89` uses `Environment`/`TradingMode` (ledger fails 2026-08-19 rule: decode enums by string constant)
- Agent number→role → reuse `_ROLE_ENUM_TO_STRING` `app/client.py:1761` (already drops unknowns in `_project_user` `:1769`); no second mapping
- Agent once-per-value warning → reuse the `sso_mode._log_once` shape `app/sso_mode.py:17,33-41` (seen-set + reset hook, reset in `tests/conftest.py:171`)
- Agent real-proto Resolve test → template `tests/test_client_deadlines.py:170-192` (builds `identity_pb2.ResolveExternalIdentityResponse`, patches `mtls.secure_channel`)
- Traceback log → precedent `app/config/watch_core.py:111` (`log.exception`)
- Cross-language bytes → `scripts/testdata/*-vectors.json` loader convention (TS `path.resolve(__dirname,'../../../../scripts/testdata/…')` `externalIdentity.test.ts:27`; Python `Path(__file__).resolve().parents[3]/"scripts"/"testdata"` `tests/test_sso_auth.py:20`)

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-1 @feature-043` "Admin lists all users" (`services/xstockstrat-identity/acceptance/user-management-ui.feature`) — real roles in ListUsers; restored by the fix
- **EXTEND** `@AC-2 @feature-043` "Admin creates a new user who can then sign in" (same) — adds the over-the-wire non-default role case
- **EXTEND** `@AC-4 @feature-043` "Admin assigns and removes roles" (same) — adds wire-level SetUserRoles persistence + GetUser encoding
- **PRESERVE** `@AC-7 @feature-043` "A non-admin caller is denied every user-management RPC" (same)
- **PRESERVE** `@AC-8 @feature-043` "Every user-management action writes a ledger audit event" (same) — audit `roles` payload now carries the real roles
- **PRESERVE** `@AC-10 @feature-043` "Passwords are never returned or displayed" (same)
- **PRESERVE** `@AC-11 @feature-043` "The last active admin cannot be deactivated or demoted" (same) — must still refuse once roles decode correctly
- **PRESERVE** `@AC-27 @feature-345` "Only the UI and the agent may call ResolveExternalIdentity" (`services/xstockstrat-identity/acceptance/authelia-sso.feature`)
- **PRESERVE** `@AC-4 @feature-265` "…issue tokens with the same claim shape…" (`services/xstockstrat-identity/acceptance/fix-identity-auth-code-race.feature`) — token roles stay strings
- **PRESERVE** `@AC-13 @feature-274` "Identity authentication logs export no credential plaintext" (`services/xstockstrat-identity/acceptance/otel-metrics-logs-export.feature`)
- **PRESERVE** `@AC-10 @feature-183` "Admin profile RPCs enforce admin gating at the identity service" (`services/xstockstrat-identity/acceptance/mcp-user-profile-roles.feature`)
- **PRESERVE** `@AC-12` / `@AC-13 @feature-345` "A read-only connector cannot trade…" / "A token cannot widen a user's roles" (`services/xstockstrat-agent/acceptance/authelia-sso.feature`) — dropping roles only narrows
- **PRESERVE** `@AC-14` / `@AC-15` / `@AC-21` / `@AC-30 @feature-345` (same) — 60 s role propagation, outage 503 after cache expiry, inactive 403, unlinked 403
- **PRESERVE** `@AC-22 @feature-345` "A valid token runs the tool as the resolved xstockstrat user" (same) — broken live; restored
- **PRESERVE** `@AC-19` / `@AC-20 @feature-294` (`services/xstockstrat-agent/acceptance/signal-map-instrumentation.feature`) — auth-path ERROR names the exception class, never the token; legacy JWT path stays 401
- **PRESERVE** `@AC-1/2/3/5/6/9 @feature-183` (`services/xstockstrat-agent/acceptance/mcp-user-profile-roles.feature`) — manage_user / list_users / get_user roles round-trip (broken on the wire today)
- **PRESERVE** `@AC-5` / `@AC-3 @feature-196` (`docs/sdd/business-rules/platform.feature`) — no proto field/enum value removed; buf breaking clean

## Dependencies

- Proto/RPC: `Role` enum `identity.proto:183-188`; `repeated Role` at `User.roles` `:194`, `CreateUserRequest.roles` `:202`, `SetUserRolesRequest.roles` `:220`, `ResolveExternalIdentityResponse.roles` `:239`. No proto change.
- Migration: none
- Config keys: none
- Inter-service edges: agent → identity `ResolveExternalIdentity`, `GetUser`/`ListUsers`/`CreateUser`/`SetUserRoles`; UI → identity (protobuf-es numeric `Role`, `services/xstockstrat-ui/src/lib/roleLabels.ts:1-17`)
- New env vars / ports: none

## Risks / Not-found

- No shared TS mapper for the ts-proto string `Role` exists (`packages/`, UI) — identity keeps its own, re-keyed.
- No TS-encode / Python-decode proto harness exists; only shared-data JSON vectors.
- No identity test sends `Role` through the real serializer; numeric-role unit assertions (`identityServiceImpl.test.ts:1212,1227,1233,1292,1298,1365,1406,1439`; `externalIdentity.test.ts:25-26,143`) encode the bug and must change.
- `services/xstockstrat-identity/docs/context-constitution.md:22` IDENTITY-9 states the false "numeric" premise; IDENTITY-5/7/8 cite stale lines.
- Agent `tests/test_sso_auth.py:202-210` asserts the class name in the ERROR message; `:320-331` no-leak test reads `caplog.text` (includes tracebacks) — a traceback must not carry token/claim values (chained JWT-decode exceptions included).
- An empty filtered role list is cached as success for 60 s (`sso_auth.py:124`) and yields scope 0 (`OK`, not 403) — fail-closed but undecided UX.
- Ledger traps: fails 2026-08-19 (075/077/078) — ts-proto stringEnums decode by string constant; fix-listkeys sibling-sweep (sweep every handler of the class); 2026-07-29 (074) — confirm a suite actually executes.
- Agent `app/auth.py:101` legacy JWT log is a sibling (type + message) — out of scope unless the design touches it.

## Recommended Scope

1. Identity: re-key role helpers on ts-proto `Role` string members (both directions) + real-gRPC wire tests (AC-1..AC-4), fix numeric test fixtures, correct IDENTITY-9.
2. Agent: `resolve_external_identity` uses `_ROLE_ENUM_TO_STRING`, drops unknowns with once-per-value WARN (AC-5).
3. Agent: `sso_auth` unexpected-error log keeps the traceback, no token/claims (AC-6).
4. Optional: cross-language golden vector (TS-encoded bytes decoded by Python stubs).
