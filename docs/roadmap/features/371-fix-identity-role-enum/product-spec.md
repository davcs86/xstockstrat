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

## Functional Requirements

- **FR-1** — Identity encodes every stored role (`admin`/`trader`/`viewer`) as its `Role` enum number on the wire (`ResolveExternalIdentity`, `GetUser`/`ListUsers`/`CreateUser`/`SetUserRoles`/`SetUserActive` user views); an unknown stored string encodes as `ROLE_UNSPECIFIED` (0), never `-1`.
- **FR-2** — Identity persists exactly the roles requested by `CreateUser` and `SetUserRoles` (`ROLE_UNSPECIFIED`/unrecognized are never written; the last-admin guard still refuses demoting the last active admin).
- **FR-3** — The agent never raises on an unknown role number from `ResolveExternalIdentity`: it drops it (fail closed, scope only narrows) and logs one WARNING per distinct value per process.
- **FR-4** — The agent's unexpected SSO-authentication error log carries the traceback (class, message, frames) and adds no token or claim value; no code path inside the authentication `try` raises with one. The verdict stays internal error.

## Consumer Surface(s)

- **Agent MCP tools** (`xstockstrat-agent`): every tool call under `auth.mode` `oidc`/`both` with an SSO bearer (via `ResolveExternalIdentity`), plus `manage_user` (create, set_roles), `list_users`, `get_user`. Reached by FR-1..FR-4; agent steps carry FR-3/FR-4; the admin tools get a test-kind contract-pin step (AC-8, owner C-14 decision in context.md).
- **`/config-ui` users page** (`xstockstrat-ui`, `services/xstockstrat-ui/src/app/config-ui/users/page.tsx`): shows and edits roles through the same RPCs. No UI code change: the config-ui BFF decodes with protobuf-es numeric `Role`, so the server-side fix (FR-1/FR-2) restores it. Reached by a test-kind contract-pin step (AC-7, owner C-14 decision in context.md); verified on staging by the owner.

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
