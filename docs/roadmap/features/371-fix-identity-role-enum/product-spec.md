# Product Spec: fix-identity-role-enum

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-29

---

## Problem Statement

Observed (homelab staging, `auth.mode` `oidc`, image from main-dev `2d80213`): every authenticated
`POST /agent` carrying an Authelia access token answers `503` with no `WWW-Authenticate`; the agent
logs `Unexpected error authenticating an SSO token: ValueError` (type name only).
`ResolveExternalIdentity` for the linked seed admin (`admin, trader`) puts role numbers `-1, -1` on
the wire, and the agent's `identity_pb2.Role.Name(-1)` raises.

The same mapping defect breaks identity's inbound roles: `SetUserRoles` persists `'{}'` for any target
that is not the last active admin, `CreateUser` always stores `['trader']`, and `GetUser`/`ListUsers`
views emit `-1` for every role. This ships on `main` too; production runs `auth.mode` `local`, so only
the user-management half is live there.

Expected: a linked user with stored roles `{admin,trader}` resolves to `[1, 2]` on the wire;
`SetUserRoles`/`CreateUser` persist exactly the requested roles; the agent never raises on an unknown
role number (it grants less and logs the value once); the agent's unexpected-error log keeps the
traceback but never the token or claims.

## Reproduction Steps

See the defect report § Reproduction (codec probe: `responseSerialize({roles:[1,2]})` →
`12 14 ffffffffffffffffff01 ffffffffffffffffff01`; Python decode → `[-1, -1]` → `ValueError`).

## Root Cause Hypothesis

Confirmed at runtime: `packages/proto/buf.gen.yaml` generates ts-proto with `stringEnums=true`, so
the codec's `roleToNumber` expects `"ROLE_ADMIN"`…; identity's `stringsToRoles`/`rolesToStrings` use
numbers. Unit tests call the impl directly and never cross the codec.

## Affected Services

xstockstrat-identity, xstockstrat-agent

## Fix Scope

- [x] No proto changes anticipated (`stringEnums` stays; identity adapts to it)
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; on homelab staging after deploy the
Claude.ai connector (client `xstockstrat-staging-mcp-claude`) connects and `list_strategies` returns
(owner-run).

## Out of Scope

- Changing ts-proto codegen options (`stringEnums`) for other services
- The `set-auth-mode` `IndeterminateDatatype` bug (separate task)
- Refactoring unrelated to the bug
