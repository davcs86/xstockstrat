# Defect: Identity role enum mismatch with ts-proto stringEnums breaks SSO agent auth and role writes

**Recorded**: 2026-11-29
**Severity**: SEV-3
**Impact type**: wrong-auth-roles
**Environment**: dev (main-dev); the same mapping also ships on `main` (identityServiceImpl.ts:34-43 there)
**Affected service(s)**: xstockstrat-identity, xstockstrat-agent
**Config-only fix possible**: no

Found during the homelab SSO P2 staging cutover (homelab-edge P2, Task 6: Claude.ai connector in
`auth.mode` `oidc`), image from main-dev `2d80213`.

## Observed

- Every authenticated `POST /agent` with an Authelia access token answers `503`, no `WWW-Authenticate`.
  The agent logs `ERROR app.sso_auth Unexpected error authenticating an SSO token: ValueError` (type name only).
- `ResolveExternalIdentity` for the linked seed admin (`admin, trader`) puts role numbers `-1, -1` on the
  wire; the agent's `identity_pb2.Role.Name(-1)` raises `ValueError: Enum Role has no name defined for value -1`.
- Same root cause, inbound: `SetUserRoles` and `CreateUser` decode request roles as strings
  (`"ROLE_ADMIN"`) and map them through a number-keyed table, dropping every role. `SetUserRoles`
  writes `roles = '{}'` for any target that is not the last active admin; `CreateUser` always stores `['trader']`.
- `GetUser`/`ListUsers` views (`toUserView`) also emit `-1`; the agent's `list_users`/`get_user` drop them silently.

## Expected

- A linked user with stored roles `{admin,trader}` resolves to roles `[1, 2]` on the wire.
- `SetUserRoles`/`CreateUser` persist exactly the requested roles.
- The agent never raises on an unknown role number; it grants less (fail closed) and logs the value once.
- The agent's unexpected-error log keeps the traceback, never the token or claims.

## Reproduction

1. In `services/xstockstrat-identity`: `IdentityServiceService.resolveExternalIdentity.responseSerialize({ userId: 'u1', roles: [1, 2], isActive: true })`
   → `0a0275311214ffffffffffffffffff01ffffffffffffffffff011801` (two int32 `-1`).
   With `roles: ['ROLE_ADMIN','ROLE_TRADER']` → `0a027531120201021801`.
2. Decode the first with the agent's Python stubs: `ResolveExternalIdentityResponse.FromString(...)` → `roles == [-1, -1]`;
   `identity_pb2.Role.Name(-1)` → `ValueError`.
3. `IdentityServiceService.setUserRoles.requestDeserialize(requestSerialize({ userId: 'u', roles: ['ROLE_ADMIN'] })).roles`
   → `["ROLE_ADMIN"]`, which `rolesToStrings` (keyed `1|2|3`) maps to `[]`.

## Evidence

`packages/proto/buf.gen.yaml:31`
> - stringEnums=true

`packages/proto/gen/ts/identity/v1/identity.ts:76-89`
> export function roleToNumber(object: Role): number { ... default: return -1;

`services/xstockstrat-identity/src/grpc/identityServiceImpl.ts:42-52`
> const ROLE_ENUM_TO_STRING: Record<number, string> = { 1: 'admin', 2: 'trader', 3: 'viewer' };

`services/xstockstrat-agent/app/client.py:1642`
> "roles": [identity_pb2.Role.Name(r).removeprefix("ROLE_").lower() for r in resp.roles],

`services/xstockstrat-agent/app/sso_auth.py:152`
> log.error("Unexpected error authenticating an SSO token: %s", type(e).__name__)

Unit tests call the impl with numeric roles directly and never pass through the ts-proto codec, so they pass.

## Root cause hypothesis

Identity's role mapping assumes numeric enums, but its grpc-js codec is ts-proto with `stringEnums=true`:
outbound numbers hit `roleToNumber`'s default (`-1`), inbound strings miss the number-keyed table.

## Confidence

high
