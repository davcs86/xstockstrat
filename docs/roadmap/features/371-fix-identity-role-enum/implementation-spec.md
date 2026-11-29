# Implementation Spec: fix-identity-role-enum

**Status**: `in-progress`
**Created**: 2026-11-29
**Feature**: `docs/roadmap/features/371-fix-identity-role-enum/feature.md`
**Total Steps**: 10
**Feature Branch**: `feature/fix-identity-role-enum`

---

## Execution Summary

The spec follows design.md's Chosen Approach. **Identity first (Steps 1–3).** One atomic unit adds the
independent-encoder goldens, the shared fixtures and `roleWire.test.ts`, converts the numeric test sites
(Step 1), and re-keys the two role maps on the generated ts-proto `Role` members (Step 2). A docs step
then rewrites IDENTITY-9 (Step 3). **Agent second (Steps 4–8).** `resolve_external_identity` drops an
unknown role number and warns once per value (Steps 4–5). The SSO unexpected-error log keeps the
traceback (Steps 6–7). A contract pin covers the admin tools (Step 8). **Then the UI contract pin
(Step 9) and the agent CLAUDE.md update (Step 10).** Each Python/Node change has its test land first in
the same commit, which keeps D-20's `test → service` order. That makes three two-step `**Lands with**`
units (1+2, 4+5, 6+7).

There are no proto, migration, config-key, env-var, port or deployment-file changes (product-spec Fix
Scope; recon.md Dependencies). `stringEnums=true` stays (`packages/proto/buf.gen.yaml:31`; R-1).

**Golden re-verification (this session).** The four goldens in design.md D-22/D-26 were re-encoded with
Python `identity_pb2` (`packages/proto/gen/python`, run from the agent's `uv` env). The bytes matched
exactly:
`resolve 0a027531120201021801`,
`getuser 0a210a027531120d75406578616d706c652e636f6d1a02020320012a060880f2d6ca06`,
`setroles 0a02753112020203`,
`create 0a0f6e6577406578616d706c652e636f6d120970772d3132333435361a0103`.
In the same run:
- `ResolveExternalIdentityResponse(roles=[-1])` serializes as `…120affffffffffffffffff01…`.
- `roles=[1, 99]` round-trips.
- `Role.Name(-1)` raises `ValueError: Enum Role has no name defined for value -1`, which reproduces the
  staging error.

**Consumer surfaces (C-14).**
- **Agent SSO tool calls** (`auth.mode` `oidc`/`both`) are reached by the identity fix (Steps 1–2) plus
  the agent fixes (Steps 4–7).
- **Agent `manage_user` / `list_users` / `get_user`** (`app/tools.py:2262,2290,2302`) need no tool code
  change. They get the test-kind contract pin in Step 8.
- **`/config-ui` users page** (`services/xstockstrat-ui/src/app/config-ui/users/page.tsx:27` imports
  `rolesLabel`) needs no UI code change. It gets the test-kind contract pin in Step 9.

The owner approved test-kind steps for these surfaces (context.md, gate after round 3, closes O-11).
The pins' RED is Step 1's serializer assertion against the same goldens.

**Scenario coverage (C-15).**

| Scenario | Covered by | How |
|---|---|---|
| `@AC-1` linked user's roles cross the wire as `[1, 2]` | Step 1 (TS encode), Step 4 (Python decode) | Step 1: `IdentityServiceService.resolveExternalIdentity.responseSerialize` of the handler's real callback output (peer `DNS:xstockstrat-agent`) == `resolve_external_identity_response.hex`. Step 4: `client.resolve_external_identity` over the golden bytes → `["admin", "trader"]` (green-from-start contract pin) |
| `@AC-2` user view reports stored roles, never -1 | Step 1 | `getUser.responseSerialize` of the handler output for `{...USER_ROW, roles: ['trader','viewer']}` == `get_user_response.hex` |
| `@AC-3` SetUserRoles persists the requested roles | Step 1 | `setUserRoles.requestDeserialize(set_user_roles_request bytes)` → handler → UPDATE param `['trader','viewer']` |
| `@AC-4` CreateUser persists the requested roles | Step 1 | `createUser.requestDeserialize(create_user_request bytes)` → handler → INSERT param `['viewer']` |
| `@AC-5` agent fails closed on an unknown role number (both Examples rows) | Step 4 | `[-1]` → `[]`, `[1, 99]` → `["admin"]`; no raise; one WARNING per distinct value (repeat call adds none); no issuer/subject in the log |
| `@AC-6` unexpected SSO error is diagnosable | Step 6 | the ERROR record carries `exc_info`, the message is unchanged, and the no-leak test adds a real `Role.Name(-1)` raise |
| `@AC-7` `/config-ui` decodes and encodes in identity's wire encoding | Step 9 | protobuf-es `fromBinary(GetUserResponseSchema / ListUsersResponseSchema, get_user_response)` → `rolesLabel` `'Trader, Viewer'`; `toBinary(SetUserRolesRequestSchema, …)` == `set_user_roles_request.hex` |
| `@AC-8` agent admin tools read and set in identity's wire encoding | Step 8 | `get_user` / `list_users` over `get_user_response` bytes → `["trader","viewer"]`; `set_user_roles` request bytes == `set_user_roles_request.hex` |

FR → scenario: FR-1 → AC-1/2/7/8, FR-2 → AC-3/4/7/8, FR-3 → AC-5, FR-4 → AC-6. Each FR is covered.

**Open Risks (design.md) → where each is handled.**
- Golden brittleness → the `_comment` field in Step 1's vector file.
- Green-from-start pins → the `N/A-escape` TDD lines in Steps 4 (AC-1 only), 8 and 9. Each Verification
  must show the pinned cases ran.
- D-14 consequence → recorded in Step 3's IDENTITY-9 text.
- Owner-run staging → `## Step Dependencies` (integration PR).

## Step Dependencies

- **Steps 1+2 land together.** Two §C triggers apply:
  - Step 1 adds tests that assert the post-fix behavior. They are RED until Step 2.
  - Step 2 turns the existing numeric assertions at `identityServiceImpl.test.ts:1212,1298` red: a
    string `Role` member is no longer `2` or `[1, 2]`. Its handlers then ignore the numeric request
    values at `:1227,1292,1365,1406,1439`, which Step 1 converts.

  One surface (backend, `xstockstrat-identity`), two adjacent steps, one red→green cycle.
- Step 3 requires Step 2, because it documents the new maps. It stands alone (docs).
- **Steps 4+5 land together.** Trigger: Step 4's AC-5 tests are RED until Step 5 (today
  `Role.Name(-1)` raises). Step 4 also reads `scripts/testdata/identity-role-wire-vectors.json`, so it
  requires Step 1. One surface (agent).
- **Steps 6+7 land together.** Trigger: Step 6's `exc_info` assertion is RED until Step 7 switches to
  `log.exception`. One surface (agent).
- Step 8 requires Step 1 (vector file) and Step 4, because it reuses Step 4's module-level vector loader
  in `tests/test_client.py`. It stands alone.
- Step 9 requires Step 1 (vector file). It stands alone (UI surface).
- Step 10 requires Steps 5 and 7, because it documents their logs. It stands alone (docs).
- **Integration PR (`/sdd-execute`, not a step):**
  - Promote AC-1..AC-8 into the durable suites per design.md § Business Rules Touched (C-16): identity
    `acceptance/user-management-ui.feature` EXTEND `@AC-2`/`@AC-4 @feature-043`, and a new
    `fix-identity-role-enum.feature` in identity and agent `acceptance/`.
  - Leave the defect-report sidecar `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.status`
    to the post-launch close-out.
  - Track in the PR body the owner-run staging acceptance: the Claude.ai connector
    `xstockstrat-staging-mcp-claude` connects and `list_strategies` returns; `/config-ui` shows the
    correct roles.
- **Cross-feature (soft, rebase-only):**
  - `370-fix-sso-review-hardening` already merged to `main-dev` (`2d80213`, #1641; it edits
    `linkExternalIdentity` in `identityServiceImpl.ts`). The tree includes it, so there is no conflict.
  - `324-fix-ci-enforcement-gaps` (`implementation-ready`) edits `.github/workflows/ci.yml` and identity
    `package.json`/`docs/context-constitution-findings.md`. Step 1 touches only the `dorny` filter lines
    `:59,62,64`, and this spec touches neither of the other two files. Whichever merges second rebases.
    `/sdd-review impl-spec` runs the formal overlap scan.

---

### Step 1 — test: identity role-wire goldens, shared fixtures, `roleWire.test.ts`, numeric test sites → `Role.*`

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `scripts/testdata/identity-role-wire-vectors.json` — create
- `services/xstockstrat-identity/src/__tests__/roleWire.test.ts` — create
- `services/xstockstrat-identity/src/__tests__/fixtures/users.ts` — create
- `services/xstockstrat-identity/src/__tests__/fixtures/adminRpc.ts` — create
- `services/xstockstrat-identity/src/__tests__/fixtures/INVENTORY.md` — create
- `services/xstockstrat-identity/src/__tests__/identityServiceImpl.test.ts` — modify
- `services/xstockstrat-identity/src/__tests__/externalIdentity.test.ts` — modify
- `.github/workflows/ci.yml` — modify

**Reviewers**: xstockstrat-identity owner — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- Generated codec (the exact pair grpc-js registers, `@grpc/grpc-js/src/server.ts:517-518`; no
  interceptors, `src/index.ts:44-48`): `packages/proto/gen/ts/identity/v1/identity.ts:4375`
  `export const IdentityServiceService`. Its `createUser` is at `:4546`, `listUsers` `:4555`, `getUser`
  `:4564`, `setUserRoles` `:4584` and `resolveExternalIdentity` `:4623`, each with
  `requestDeserialize`/`responseSerialize`. `enum Role` is the string enum at `:31-37`, and
  `roleToNumber` `default: return -1` is at `:76-90`.
- Handlers: `resolveExternalIdentity` passes `peerGate` then `ssoDisabled` (`readAuthMode(this.config)
  !== 'local'`). It SELECTs `FROM identity.external_identities e JOIN identity.users u` and calls back
  `{ userId, roles: stringsToRoles(row.roles), isActive: true }` (`identityServiceImpl.ts:1060`). `getUser`
  SELECTs `… FROM identity.users WHERE user_id = $1` → `toUserView` (`:884-895`). `setUserRoles` UPDATE
  params are `[userId, roleStrings, newRolesHaveAdmin]` (`:935-950`). `createUser` INSERT params are
  `[email, hash, roleStrings]` with the `['trader']` fallback (`:843-863`).
- Existing helpers to move, in `identityServiceImpl.test.ts`: `routePool` `:1126-1137`, `makeAdminImpl`
  `:1139-1142`, `adminCall` `:1144-1151` (metadata `get` stub: `x-user-id`, `x-access-scope: '4'`),
  `USER_ROW` `:1162-1168` (`user_id 'u-1'`, `email 'alice@example.com'`, `roles ['trader']`, `is_active`,
  `created_at 2026-01-01T00:00:00Z`) and `runRpc` `:1170-1174`. The second `USER_ROW` is
  `externalIdentity.test.ts:82-88` (`user_id 'u1'`, `email 'u@example.com'`,
  `password_hash: SEED_ADMIN_PASSWORD_HASH`, `roles ['trader']`, `is_active`). With `roleWire.test.ts` it
  would have a third consumer, so it is centralized (C-13; O-1 → D-10).
- `callWith(san?, md = {}, noAuthContext = false)` builds a real `grpc.Metadata`
  (`fixtures/sanCall.ts:4-9`). `hasAdminAccessScope` reads `md.get(key)[0]` (`grpc/authz.ts:15-18,29-33`),
  so a `callWith`-based `adminCall` gates the same way.
- Numeric sites that encode the bug (recon.md; re-grepped):
  - `identityServiceImpl.test.ts:1212` `[2]`, `:1227` `roles: [2]`, `:1292` `[2, 1]`, `:1298` `[1, 2]`,
    `:1365` `[2]`, `:1406` `[2]`, `:1439` `[2]`.
  - `externalIdentity.test.ts:25-26` `ROLE_ADMIN = 1` / `ROLE_TRADER = 2`, and `:143`.
- Assertions coupled to the old `USER_ROW` that the superset changes: `identityServiceImpl.test.ts:1210`
  (`u.email`, `'alice@example.com'`) and `:1412` (`payload.target_user_id`, `'u-1'`).
- Vector loader convention: `externalIdentity.test.ts:27`
  `path.resolve(__dirname, '../../../../scripts/testdata/oidc-issuer-vectors.json')`. Static imports, no
  skip guard (header at `:1`; fails 074).
- Fixture-module and catalog precedent:
  - `fixtures/sanCall.ts:1` ("A call-builder helper …, not domain data, so no INVENTORY.md row").
  - `fixtures/fakeConfig.ts` (`fakeConfig({ strings: { 'auth.mode': 'both' } })`).
  - `services/xstockstrat-ledger/src/__tests__/fixtures/INVENTORY.md`: table columns `Domain entity |
    Fixture symbol(s) | Module | Shape source | Consumers`.
- CI `dorny/paths-filter` lines: `.github/workflows/ci.yml:59` (agent), `:62` (identity) and `:64` (ui).
  Each already lists `'scripts/testdata/oidc-issuer-vectors.json'`. The `scripts` filter
  `'scripts/**'` (`:68-69`) already covers the new file.
- `identityServiceImpl.otlp.test.ts:78` inline row: a scenario one-off with a single consumer. Unchanged
  (O-13).

**Lands with**: `Step 2`

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4`

**Instructions**:
1. Create `scripts/testdata/identity-role-wire-vectors.json` (D-15/D-22/D-26) with exactly these keys:
   - `_comment`: say that the goldens come from an **independent encoder** (Python `identity_pb2`, never
     identity's ts-proto serializer). Say that no record holds an empty repeated field (ts-proto writes
     `1a 00`, Python omits it), that Timestamps are whole seconds, and that a byte diff after a
     ts-proto/protobuf upgrade must be re-derived with `encoder` before any code change.
   - `encoder`: the command, verbatim: from `services/xstockstrat-agent`, `uv run python -I -c` with the
     `gen` namespace set to `packages/proto/gen/python` (as `tests/conftest.py:98-112` does), then
     `<Message>(...).SerializeToString().hex()` for each record below.
   - `resolve_external_identity_response`: `{ "message": "xstockstrat.identity.v1.ResolveExternalIdentityResponse",
     "hex": "0a027531120201021801", "user_id": "u1", "roles": [1, 2], "is_active": true }`
   - `get_user_response`: `{ "message": "xstockstrat.identity.v1.GetUserResponse",
     "hex": "0a210a027531120d75406578616d706c652e636f6d1a02020320012a060880f2d6ca06", "user_id": "u1",
     "email": "u@example.com", "roles": [2, 3], "is_active": true, "created_at": "2026-01-01T00:00:00Z" }`
   - `set_user_roles_request`: `{ "message": "xstockstrat.identity.v1.SetUserRolesRequest",
     "hex": "0a02753112020203", "user_id": "u1", "roles": [2, 3] }`
   - `create_user_request`: `{ "message": "xstockstrat.identity.v1.CreateUserRequest",
     "hex": "0a0f6e6577406578616d706c652e636f6d120970772d3132333435361a0103", "email": "new@example.com",
     "password": "pw-123456", "roles": [3] }` (a dummy test credential, like the existing `'plaintext-pw'`).
2. Create `src/__tests__/fixtures/users.ts`. Export the superset `USER_ROW` (D-10):
   `{ user_id: 'u1', email: 'u@example.com', password_hash: SEED_ADMIN_PASSWORD_HASH, roles: ['trader'],
   is_active: true, created_at: new Date('2026-01-01T00:00:00Z') }`. Import `SEED_ADMIN_PASSWORD_HASH`
   statically from `'../../grpc/identityServiceImpl'`. Its shape source is the `identity.users` row
   (`migrations/001_identity_tables.up.sql`).
3. Create `src/__tests__/fixtures/adminRpc.ts`. The first line follows the `sanCall.ts:1` convention
   (a call-builder, not domain data, so no INVENTORY row). Move these helpers here verbatim from
   `identityServiceImpl.test.ts`: `routePool`, `runRpc` and `makeAdminImpl` (built on `fakeConfig`).
   Rebuild `adminCall(req, userId = 'admin-1')` as
   `({ ...callWith(undefined, { 'x-user-id': userId, 'x-access-scope': '4' }, true), request: req })`.
4. Create `src/__tests__/fixtures/INVENTORY.md`. Copy the ledger catalog's header and table shape, with
   one row: `identity.users` row | `USER_ROW` | `src/__tests__/fixtures/users.ts` |
   `migrations/001_identity_tables.up.sql` | `identityServiceImpl.test.ts`, `externalIdentity.test.ts`,
   `roleWire.test.ts`.
5. Create `src/__tests__/roleWire.test.ts`. Use static imports only, no try/catch and no early return.
   Import `IdentityServiceImpl` from `'../grpc/identityServiceImpl'`, and `IdentityServiceService` plus
   `Role` from `'@xstockstrat/proto/identity/v1/identity'`. Load the vector file through the
   `externalIdentity.test.ts:27` path convention. Write these cases:
   - `@AC-1`: impl = `new IdentityServiceImpl(routePool([{ re: /FROM identity\.external_identities/,
     resp: { rows: [{ user_id: 'u1', roles: ['admin', 'trader'], is_active: true }] } }]),
     fakeConfig({ strings: { 'auth.mode': 'both' } }))`. Call
     `runRpc(impl, 'resolveExternalIdentity', { ...callWith('DNS:xstockstrat-agent'), request: { issuer, subject } })`.
     Assert `err === null` and
     `IdentityServiceService.resolveExternalIdentity.responseSerialize(resp).toString('hex') === V.resolve_external_identity_response.hex`.
   - `@AC-2`: `getUser` via `adminCall({ userId: 'u1' })` with routePool
     `/FROM identity\.users WHERE user_id/ → { rows: [{ ...USER_ROW, roles: ['trader', 'viewer'] }] }`.
     Assert `getUser.responseSerialize(resp).toString('hex') === V.get_user_response.hex`.
   - FR-1 unknown string (D-2, D-9): the same `getUser` with `roles: ['trader', 'constructor']`. Assert
     `getUser.responseDeserialize(getUser.responseSerialize(resp)).user.roles` deep-equals
     `[Role.ROLE_TRADER, Role.ROLE_UNSPECIFIED]`, and that the serialized hex contains `1a020200` and no
     `ffffffff`.
   - `@AC-3`: `req = IdentityServiceService.setUserRoles.requestDeserialize(Buffer.from(V.set_user_roles_request.hex, 'hex'))`.
     `runRpc(impl, 'setUserRoles', adminCall(req))` with routePool
     `/UPDATE identity\.users SET roles/ → { rows: [{ ...USER_ROW, roles: ['trader', 'viewer'] }], rowCount: 1 }`.
     Assert the UPDATE call's `params[1]` deep-equals `['trader', 'viewer']` and `params[2] === false`.
   - FR-2 never-written sentinels: `setUserRoles` with
     `adminCall({ userId: 'u1', roles: [Role.ROLE_UNSPECIFIED, Role.ROLE_TRADER, Role.UNRECOGNIZED] })`.
     Assert the UPDATE `params[1]` deep-equals `['trader']`.
   - `@AC-4`: `req = createUser.requestDeserialize(Buffer.from(V.create_user_request.hex, 'hex'))`.
     `runRpc(impl, 'createUser', adminCall(req))` with routePool
     `/INSERT INTO identity\.users/ → { rows: [{ ...USER_ROW, roles: ['viewer'] }], rowCount: 1 }`.
     Assert the INSERT `params[2]` deep-equals `['viewer']`.
6. In `identityServiceImpl.test.ts`:
   - Delete the local `routePool`, `makeAdminImpl`, `adminCall`, `USER_ROW` and `runRpc` (`:1126-1174`;
     `nonAdminCall` stays, single consumer). Import them from `./fixtures/adminRpc` and
     `./fixtures/users`, and add `import { Role } from '@xstockstrat/proto/identity/v1/identity'`.
   - Convert `:1212` → `[Role.ROLE_TRADER]`; `:1227`, `:1365`, `:1406`, `:1439` → `roles: [Role.ROLE_TRADER]`;
     `:1292` → `[Role.ROLE_TRADER, Role.ROLE_ADMIN]`; `:1298` →
     `assert.deepEqual(resp.user.roles.sort(), [Role.ROLE_ADMIN, Role.ROLE_TRADER])`.
   - Update the `:1233` trailing comment to `// Role.ROLE_TRADER → 'trader'`.
   - Re-point the two superset-coupled assertions: `:1210` → `'u@example.com'` and `:1412` → `'u1'`.
7. In `externalIdentity.test.ts`:
   - Delete the local `USER_ROW` (`:82-88`) and import it from `./fixtures/users`.
   - Delete `ROLE_ADMIN`/`ROLE_TRADER` (`:25-26`) and import `Role`. `:143` becomes
     `roles: [Role.ROLE_ADMIN, Role.ROLE_TRADER]`.
8. In `.github/workflows/ci.yml`, append `'scripts/testdata/identity-role-wire-vectors.json'` to the
   `xstockstrat-agent` (`:59`), `xstockstrat-identity` (`:62`) and `xstockstrat-ui` (`:64`) filter lists
   (D-19).

C-13 verdict: `USER_ROW` has three consumers, so it is centralized and catalogued. `routePool`/`adminCall`
/`runRpc` have two consumers, so they are centralized as call-builders with no catalog row. The vector
records are shared cross-language wire data, not service fixtures.

**Verification**:
```bash
cd services/xstockstrat-identity
# RED (before Step 2, same commit cycle): the new cases fail for the right reason (-1 bytes / [] / ['trader'])
pnpm run test 2>&1 | grep -E "AC-[1-4]|not ok|ℹ (tests|pass|fail)"
# GREEN (after Step 2): every suite passes, roleWire cases executed (non-zero pass count, fails 074)
pnpm run test:coverage && pnpm exec c8 check-coverage --lines 40
node --test dist/__tests__/roleWire.test.js 2>&1 | grep -E "ℹ (tests|pass|fail)"   # tests ≥ 6, fail 0
pnpm run lint
grep -n "__tests__/fixtures\|from './fixtures" src/__tests__/roleWire.test.ts src/__tests__/identityServiceImpl.test.ts src/__tests__/externalIdentity.test.ts
grep -rn "const USER_ROW\|function routePool\|function adminCall" src/__tests__/*.ts   # expect no output
grep -c "identity-role-wire-vectors.json" ../../.github/workflows/ci.yml          # expect 3
```

---

### Step 2 — service: re-key identity role maps on the generated ts-proto `Role` members

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/src/grpc/identityServiceImpl.ts` — modify

**Reviewers**: xstockstrat-identity owner — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- `identityServiceImpl.ts:41-53`: the comment "Role enum (numeric, packages/proto identity Role)",
  then `ROLE_ENUM_TO_STRING: Record<number, string> = { 1: 'admin', 2: 'trader', 3: 'viewer' }`,
  `ROLE_STRING_TO_ENUM: Record<string, number>`, `rolesToStrings(roles: number[] | undefined)` and
  `stringsToRoles(...): number[]` (`?? 0`).
- Every role crossing goes through the two helpers: `toUserView` `:106`, `createUser` `:847`,
  `setUserRoles` `:935`, `resolveExternalIdentity` `:1060` (D-1). The last-admin guard
  (`newRolesHaveAdmin = roleStrings.includes('admin')` `:936`, atomic UPDATE `:940-951`) needs no edit
  (D-3).
- Import precedent for generated string-enum members: `src/services/configWatcher.ts:8`
  `import { Environment, TradingMode } from '@xstockstrat/proto/common/v1/common'`, used as
  `Environment.ENVIRONMENT_PRODUCTION` at `:82`. Generated `Role`:
  `packages/proto/gen/ts/identity/v1/identity.ts:31-37`.
- `tsconfig.json` `lib: ["ES2020"]`, so `Map` is used, not `Object.hasOwn` (D-9).

**Lands with**: `Step 1`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `import { Role } from '@xstockstrat/proto/identity/v1/identity';` beside the other imports.
2. Replace `:41-53` with:
   - a ≤2-line constraint comment, e.g. `// ts-proto stringEnums: Role is the string member; roleToNumber
     encodes a non-member as -1. Unknown stored string → ROLE_UNSPECIFIED; UNSPECIFIED/UNRECOGNIZED never written.`
   - `const ROLE_ENUM_TO_STRING = new Map<Role, string>([[Role.ROLE_ADMIN, 'admin'], [Role.ROLE_TRADER, 'trader'], [Role.ROLE_VIEWER, 'viewer']]);`
   - `const ROLE_STRING_TO_ENUM = new Map<string, Role>([...ROLE_ENUM_TO_STRING].map(([r, s]) => [s, r]));`
   - `function rolesToStrings(roles: Role[] | undefined): string[]`, which keeps only mapped members
     (`.map((r) => ROLE_ENUM_TO_STRING.get(r)).filter((s): s is string => s !== undefined)`).
   - `function stringsToRoles(roles: string[] | undefined): Role[]`, which maps an unmapped string to
     `Role.ROLE_UNSPECIFIED` (`ROLE_STRING_TO_ENUM.get(s) ?? Role.ROLE_UNSPECIFIED`).
3. Make no handler, SQL or guard edit: `createUser`'s `['trader']` fallback, the `setUserRoles` UPDATE and
   `resolveExternalIdentity` stay as they are (D-1, D-3).

**Verification**:
```bash
cd services/xstockstrat-identity
pnpm run test:coverage && pnpm exec c8 check-coverage --lines 40   # Step 1's RED cases now pass
pnpm run lint
grep -n "Record<number, string>\|Record<string, number>" src/grpc/identityServiceImpl.ts   # expect no output
grep -n "new Map<Role, string>\|new Map<string, Role>" src/grpc/identityServiceImpl.ts      # expect 2 lines
```

---

### Step 3 — docs: rewrite IDENTITY-9; move IDENTITY-5/7/8 to symbol anchors; inventory-pattern row

**Status**: `done`
**Service**: `xstockstrat-identity` (docs)
**Files**:
- `services/xstockstrat-identity/docs/context-constitution.md` — modify
- `docs/patterns/test-data-inventory.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-identity/docs/context-constitution.md:22`: IDENTITY-9 asserts "the proto `Role`
  enum is numeric" and cites `~L33-34/36/40/64/807/895`. These are stale: the helpers are at
  `identityServiceImpl.ts:41-53`, and the callers are at `:106/847/935/1060`.
- `:18` (IDENTITY-5), `:20` (IDENTITY-7) and `:21` (IDENTITY-8) carry `(~Lnnn)` refs that no longer match.
  IDENTITY-10..13 (`:23-26`) are the symbol-only precedent (D-23).
- Root PLAT-F1: `docs/context-constitution.md:18`.
- `docs/patterns/test-data-inventory.md:83`: the Node row reads "Materialized in ledger (feature 248):
  `src/__tests__/fixtures/` + `INVENTORY.md`; other Node services on second consumer only". Step 1
  materializes identity's catalog.

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. Rewrite the IDENTITY-9 row (D-23):
   - **Rule**: `identity.users.roles` is a `TEXT[]`. On the wire `Role` is the ts-proto string enum
     (`packages/proto/buf.gen.yaml` `stringEnums=true`). Convert ONLY through the `Map`-keyed
     `ROLE_ENUM_TO_STRING`/`ROLE_STRING_TO_ENUM`, keyed on the generated `Role` members.
     `ROLE_UNSPECIFIED`/`UNRECOGNIZED` are never written. An unknown stored string maps to
     `Role.ROLE_UNSPECIFIED` (wire 0), never dropped and never a non-member.
   - **Why**: a numeric map encodes every role as `-1` (the `roleToNumber` default) and drops every
     inbound role (feature 371: agent SSO 503, `SetUserRoles` wrote `'{}'`). A plain-object map leaks
     prototype keys such as `'constructor'`. Accepted consequence (D-14): a user whose only stored role
     is unrecognized views `[0]`, and a no-op `/config-ui` save writes `'{}'` (permissions unchanged).
     Extends root PLAT-F1.
   - **Evidence**: `#ROLE_ENUM_TO_STRING`, `#ROLE_STRING_TO_ENUM`, `#rolesToStrings`, `#stringsToRoles`;
     used by `#toUserView`, `#createUser`, `#setUserRoles` and `#resolveExternalIdentity`; pinned by
     `src/__tests__/roleWire.test.ts` against `scripts/testdata/identity-role-wire-vectors.json`.
   - **Example**: `src/grpc/identityServiceImpl.ts#ROLE_ENUM_TO_STRING`.
2. In IDENTITY-5, IDENTITY-7 and IDENTITY-8, drop every `(~Lnnn)` / `~Lnnn` from the Evidence and Example
   cells and keep the `#symbol` anchors. Leave the rule text alone. IDENTITY-1..4/6 are deliberately out
   of scope (D-23).
3. In `docs/patterns/test-data-inventory.md:83`, extend the Node row: "Materialized in ledger (feature
   248) and identity (feature 371): …".

**Verification**:
```bash
grep -n "numeric" services/xstockstrat-identity/docs/context-constitution.md | grep -v "raw numeric gRPC"   # expect no output
sed -n '18p;20,22p' services/xstockstrat-identity/docs/context-constitution.md | grep -c "~L"             # expect 0
grep -n "stringEnums" services/xstockstrat-identity/docs/context-constitution.md                          # IDENTITY-9 row
grep -n "identity (feature 371)" docs/patterns/test-data-inventory.md
```

---

### Step 4 — test: agent `resolve_external_identity` decodes the golden and fails closed on unknown role numbers

**Status**: `pending`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_client.py` — modify

**Reviewers**: xstockstrat-agent owner — OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); MCP tool contract stability (name, parameters, return shape)

**Codebase Evidence**:
- `app/client.py:1625-1645` `resolve_external_identity`: `identity_pb2.Role.Name(r).removeprefix("ROLE_").lower()`
  at `:1642`. Verified this session: `Role.Name(-1)` raises `ValueError`.
- The patch helpers already in `tests/test_client.py`: `_identity_stub_cm(mock_stub)` `:1654-1660`
  (patches `app.client.mtls` + `IdentityServiceStub`) and `_channel_cm()` `:74-78`. Usage pattern:
  `test_list_users_projects_password_free_views` `:1806-1830`.
- Resolve reply-shape template: `tests/test_client_deadlines.py:170-193`.
- Logger / once-set: `app/sso_mode.py:10` (`log = logging.getLogger(__name__)` → `app.sso_mode`),
  `:33-37` `_log_once`. The autouse reset is `tests/conftest.py:166-171` (`sso_mode_log_once`).
- Vector loader convention: `tests/test_sso_auth.py:18-22`
  (`Path(__file__).resolve().parents[3] / "scripts" / "testdata" / …`).
- No existing `resolve_external_identity` test in `tests/test_client.py` (grep: no match).

**Lands with**: `Step 5`

**TDD**: `red-green required` (AC-5 cases). The AC-1 decode case is `N/A-escape (contract pin; RED for
this behavior is Step 1's serializer assertion against the same golden)`.

**Covers**: `AC-1, AC-5`

**Instructions**:
1. Add a module-level loader near the imports: `ROLE_WIRE = json.loads((Path(__file__).resolve().parents[3]
   / "scripts" / "testdata" / "identity-role-wire-vectors.json").read_text(encoding="utf-8"))`. This is
   the `tests/test_sso_auth.py:20` form. Add the `json`, `logging` and `pathlib.Path` imports. Step 8
   reuses `ROLE_WIRE`.
2. Add an `async def _resolve_with(reply)` helper:
   - set `mock_stub.ResolveExternalIdentity = AsyncMock(return_value=reply)`;
   - enter `_identity_stub_cm(mock_stub)`, with `mock_grpc.secure_channel.return_value = _channel_cm()`;
   - await `client.resolve_external_identity("https://auth.example.test", "sso-subject-1",
     trace_id="t", timeout_s=1.0)`.
3. `test_resolve_external_identity_decodes_the_wire_golden` (`@AC-1`, contract pin): `reply = identity_pb2.ResolveExternalIdentityResponse.FromString(bytes.fromhex(ROLE_WIRE["resolve_external_identity_response"]["hex"]))`.
   Assert the result `== {"user_id": "u1", "roles": ["admin", "trader"], "is_active": True}`.
4. `test_resolve_external_identity_drops_unknown_role_numbers` (`@AC-5`): parametrize over the two Examples rows, `([-1], [])` and `([1, 99], ["admin"])`.
   - Build `ResolveExternalIdentityResponse(user_id="u1", roles=wire, is_active=True)`.
   - Under `caplog.at_level(logging.WARNING, logger="app.sso_mode")`, call `_resolve_with` **twice**.
   - Assert that neither call raises and that `roles` equals the row's expectation.
   - Assert that the WARNING records number exactly one per distinct unknown value: `-1`, or `99` only.
     Each message is `f"Dropped unknown role number {r} from ResolveExternalIdentity"` and
     `record.role == r`.
   - Assert that `"sso-subject-1"` and `"https://auth.example.test"` are not in `caplog.text`.
5. C-13: the reply messages are scenario one-offs, and the golden comes from the shared vector file. No
   new conftest fixture is needed (single consumer).

**Verification**:
```bash
cd services/xstockstrat-agent
# RED (before Step 5): AC-5 rows fail with ValueError from Role.Name(-1)/Role.Name(99); AC-1 passes (pin)
uv run pytest tests/test_client.py -k "resolve_external_identity" -v
# GREEN (after Step 5): all listed cases PASSED (AC-1 + 2 AC-5 rows shown executed)
uv run pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "conftest\|ROLE_WIRE" tests/test_client.py
```

---

### Step 5 — service: agent `resolve_external_identity` drops unknown role numbers with a once-per-value WARN

**Status**: `pending`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/client.py` — modify

**Reviewers**: xstockstrat-agent owner — OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); MCP tool contract stability (name, parameters, return shape)

**Codebase Evidence**:
- `app/client.py:1642`: `"roles": [identity_pb2.Role.Name(r).removeprefix("ROLE_").lower() for r in resp.roles]`.
- The canonical map is reused as-is: `app/client.py:1760-1761` `ROLE_STRING_TO_ENUM` / `_ROLE_ENUM_TO_STRING`
  (module level, resolved at call time). `_project_user` `:1764-1772` silently drops unknowns (`:1769`).
- `app/sso_mode.py:33-37`: `_log_once(level, message, key, extra)` (D-11; R-2 rejects a local seen-set).
- Import line: `app/client.py:20` `from app import mtls`. No circular import: `app/sso_mode.py` imports
  only `app.config.watcher`, and grep finds no `app.client` import under `app/config/`.
- Fail-closed downstream (D-5, unchanged): `app/sso_auth.py:124` caches the roles, and
  `app/scopes.py:39-54` maps unknown → nothing and empty → 0.
- Header propagation: no new outbound call (C-03 unaffected). The existing pre-auth call sends only
  `x-trace-id` (`:1637`).

**Lands with**: `Step 4`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Change `:20` to `from app import mtls, sso_mode`.
2. In `resolve_external_identity`, replace the `:1642` comprehension with a loop over `resp.roles`:
   - `name = _ROLE_ENUM_TO_STRING.get(r)`;
   - when `name` is `None`, call `sso_mode._log_once("warning", f"Dropped unknown role number {r} from ResolveExternalIdentity", ("identity_role_unknown", r), {"role": r})`;
   - otherwise append `name`.

   Return `"roles": roles`. No other key or return shape changes (R-5).
3. Above `_project_user` (`:1764`), add a ≤2-line comment recording the deliberate divergence (D-13):
   `# Drops unknown role numbers silently (admin views); resolve_external_identity also WARNs once per value.`

**Verification**:
```bash
cd services/xstockstrat-agent
uv run pytest tests/test_client.py tests/test_client_deadlines.py tests/test_sso_auth.py -v -k "resolve or sso or role"
uv run pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "Role.Name" app/client.py                          # expect no output
grep -n "identity_role_unknown" app/client.py              # the _log_once call
```

---

### Step 6 — test: SSO unexpected-error log carries the traceback and no token or claim

**Status**: `pending`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_sso_auth.py` — modify

**Reviewers**: xstockstrat-agent owner — OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); no secret values in tool output or the internal tool catalog

**Codebase Evidence**:
- `tests/test_sso_auth.py:202-210` `test_unexpected_exception_is_internal_and_names_the_class`: it sets
  `resolve.side_effect = RuntimeError("boom")`, collects the ERROR records from `app.sso_auth`, and
  asserts `len(errors) == 1 and "RuntimeError" in errors[0]`.
- `:322-332` `test_logs_never_carry_the_token_or_a_claim`: two auths, one with `RuntimeError("boom")`
  after `sso_auth._reset_for_tests()`, then asserts the token, `SENTINEL_EMAIL` and `"sso-subject-1"`
  are absent from `caplog.text` (tracebacks included).
- The `resolve` fixture is `AsyncMock` on `client.resolve_external_identity` (`:42-46`).
  `identity_pb2.Role.Name(-1)` raises `ValueError` (verified this session).
- The site under test: `app/sso_auth.py:151-153` `except Exception as e: log.error("Unexpected error
  authenticating an SSO token: %s", type(e).__name__)`.

**Lands with**: `Step 7`

**TDD**: `red-green required`

**Covers**: `AC-6`

**Instructions**:
1. In `test_unexpected_exception_is_internal_and_names_the_class`, keep the existing asserts (message
   byte-identical, D-6). Add that the single ERROR record has `record.exc_info is not None` and
   `record.exc_info[0] is RuntimeError`, and that the outcome stays `Outcome.INTERNAL`. This is the RED.
2. In `test_logs_never_carry_the_token_or_a_claim`, add one more pass before the asserts (D-12):
   - `sso_auth._reset_for_tests()`;
   - `from gen.identity.v1 import identity_pb2`;
   - `resolve.side_effect = lambda *a, **k: identity_pb2.Role.Name(-1)`, which raises a real
     `ValueError` from inside `_resolve`;
   - `await _auth(oidc_mode, token)`.

   Keep the three existing `not in caplog.text` assertions. They now cover the traceback text.

**Verification**:
```bash
cd services/xstockstrat-agent
# RED (before Step 7): exc_info is None
uv run pytest tests/test_sso_auth.py -k "unexpected_exception or never_carry" -v
# GREEN (after Step 7)
uv run pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
```

---

### Step 7 — service: `sso_auth` unexpected-error path logs with `log.exception`

**Status**: `pending`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/sso_auth.py` — modify

**Reviewers**: xstockstrat-agent owner — OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); no secret values in tool output or the internal tool catalog

**Codebase Evidence**:
- `app/sso_auth.py:152`: `log.error("Unexpected error authenticating an SSO token: %s", type(e).__name__)`.
- Precedent: `app/config/watch_core.py:111` (`log.exception`).
- The FR-4 code-path guarantee (D-12): token-touching calls in the `try` return a verdict instead of
  raising. `_verify` catches `jwt.InvalidAudienceError` and `(jwt.InvalidTokenError, ValueError,
  TypeError)` (`:91-94`). `_resolve` returns verdicts on `AioRpcError` (`:114-121`).
- OTel export: `app/telemetry.py:200-208` `LoggingHandler` exports `exc_info` as `exception.stacktrace`.
- Module contract `:3`: "Never log the token or any claim value."

**Lands with**: `Step 6`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Change `:152` to `log.exception("Unexpected error authenticating an SSO token: %s", type(e).__name__)`.
   The message and args stay byte-identical, and so does the verdict `_reject("internal_error",
   Outcome.INTERNAL)`.
2. Leave the legacy JWT path `app/auth.py:101` alone (out of scope, recon.md Risks).

**Verification**:
```bash
cd services/xstockstrat-agent
uv run pytest tests/test_sso_auth.py -v
uv run pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "log.exception(\"Unexpected error authenticating an SSO token" app/sso_auth.py
```

---

### Step 8 — test: agent admin tools pinned to identity's wire encoding (`get_user` / `list_users` / `set_user_roles`)

**Status**: `pending`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_client.py` — modify

**Reviewers**: xstockstrat-agent owner — MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity; admin `x-access-scope` forwarded only by the management tools

**Codebase Evidence**:
- Client helpers behind the tools: `app/client.py:1802` `list_users`, `:1814` `get_user`,
  `:1828` `set_user_roles` (`roles=[ROLE_STRING_TO_ENUM[r] for r in roles]`), all projected through
  `_project_user` `:1764`.
- Tool call sites: `app/tools.py:2262` (`manage_user` set_roles → `client.set_user_roles`), `:2290`
  (`list_users`), `:2302` (`get_user`).
- Test helpers: `tests/test_client.py:1654-1660` `_identity_stub_cm`, `:74-78` `_channel_cm`, plus Step 4's
  `ROLE_WIRE` loader. The pattern is `test_list_users_projects_password_free_views` `:1806-1830`.
- Goldens: `get_user_response` (`u1`, `u@example.com`, roles `[2, 3]`, `created_at` 2026-01-01T00:00:00Z)
  and `set_user_roles_request` `0a02753112020203` (D-18).

**TDD**: `N/A-escape (contract pin; RED for this behavior is Step 1's serializer assertion against the same golden)`

**Covers**: `AC-8`

**Instructions**:
1. Add `test_admin_tools_read_identity_wire_roles` (@AC-8). Set
   `raw = bytes.fromhex(ROLE_WIRE["get_user_response"]["hex"])`, then:
   - `mock_stub.GetUser = AsyncMock(return_value=identity_pb2.GetUserResponse.FromString(raw))`;
   - `mock_stub.ListUsers = AsyncMock(return_value=identity_pb2.ListUsersResponse.FromString(raw))`
     (field 1 is `User` in one and `repeated User` in the other, so the same bytes decode to one user);
   - assert `(await client.get_user("u1"))["roles"] == ["trader", "viewer"]` and
     `(await client.list_users())[0]["roles"] == ["trader", "viewer"]`.
2. Add `test_manage_user_set_roles_encodes_identity_wire_bytes` (@AC-8):
   - `mock_stub.SetUserRoles = AsyncMock(return_value=identity_pb2.SetUserRolesResponse())`;
   - `await client.set_user_roles(ROLE_WIRE["set_user_roles_request"]["user_id"], ["trader", "viewer"])`;
   - assert `mock_stub.SetUserRoles.call_args.args[0].SerializeToString().hex() == ROLE_WIRE["set_user_roles_request"]["hex"]`.
3. C-13: the bytes come from the shared vector file and `ROLE_WIRE` is reused from Step 4. Nothing is
   declared inline.

**Verification**:
```bash
cd services/xstockstrat-agent
uv run pytest tests/test_client.py -k "identity_wire" -v     # both cases listed PASSED (pin executed)
uv run pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
```

---

### Step 9 — test: `/config-ui` role decode/encode pinned to identity's wire encoding

**Status**: `pending`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/lib/roleLabels.test.ts` — create

**Reviewers**: xstockstrat-ui owner — Connect-RPC call safety, config mutation safety, no secret values rendered in UI

**Codebase Evidence**:
- `services/xstockstrat-ui/src/lib/roleLabels.ts:1-19`: protobuf-es `Role` from
  `'@xstockstrat/proto/identity/v1/identity_pb'`, `ROLE_LABELS` (`TRADER → 'Trader'`, `VIEWER → 'Viewer'`),
  and `rolesLabel(roles)`. Its consumer is `src/app/config-ui/users/page.tsx:27`.
- BFF decode path: `src/lib/connectClients.ts:105-108` `identityClient = createClient(IdentityService, …)`.
  `src/lib/configUiBff.ts:85-89` forwards `listUsers`/`getUser`/`setUserRoles`.
- Schemas: `packages/proto/gen/ts/identity/v1/identity_pb.ts:799` `ListUsersResponseSchema`, `:833`
  `GetUserResponseSchema`, `:892` `SetUserRolesRequestSchema`.
- Vector loader + C-12 header precedent: `src/lib/oidcIssuer.test.ts:1,15-22`
  (`readFileSync(fileURLToPath(new URL('../../../../scripts/testdata/…', import.meta.url)))`).
  `create` from `@bufbuild/protobuf`: `src/lib/indicatorChart.test.ts:3`.
- Coverage: `vitest.config.ts` includes `src/lib/**`; thresholds are lines/functions/statements 40.
- Orchestrator probe (context.md round 3): protobuf-es v2 encodes `SetUserRolesRequest{u1,[TRADER,VIEWER]}`
  as `0a02753112020203`, and decodes today's identity bytes as `[-1, -1]`.

**TDD**: `N/A-escape (contract pin; RED for this behavior is Step 1's serializer assertion against the same golden)`

**Covers**: `AC-7`

**Instructions**:
1. Create `src/lib/roleLabels.test.ts`. Line 1 is a C-12 header:
   `// C-12: user/role values are scenario one-offs from the shared wire-vector file; no domain fixture.`
2. Load `scripts/testdata/identity-role-wire-vectors.json` with the `oidcIssuer.test.ts:15-22` pattern.
   Turn the hex into bytes with `Uint8Array.from(Buffer.from(hex, 'hex'))`.
3. `@AC-7` decode: `fromBinary(GetUserResponseSchema, bytes).user?.roles` and
   `fromBinary(ListUsersResponseSchema, bytes).users[0].roles` each `toEqual([Role.TRADER, Role.VIEWER])`.
   `rolesLabel(...)` of each `toBe('Trader, Viewer')`.
4. `@AC-7` encode: `toBinary(SetUserRolesRequestSchema, create(SetUserRolesRequestSchema, { userId: V.set_user_roles_request.user_id, roles: [Role.TRADER, Role.VIEWER] }))`,
   hex-encoded, `toBe(V.set_user_roles_request.hex)`.

**Verification**:
```bash
cd services/xstockstrat-ui
pnpm exec vitest run src/lib/roleLabels.test.ts      # ≥3 tests listed, all passed (pin executed)
pnpm run typecheck
pnpm run lint
pnpm run test:coverage                                 # vitest thresholds (40) enforced by vitest.config.ts
grep -n "C-12" src/lib/roleLabels.test.ts
```

---

### Step 10 — docs: agent CLAUDE.md § SSO WARN and § Observability load-bearing logs

**Status**: `pending`
**Service**: `xstockstrat-agent` (docs)
**Files**:
- `services/xstockstrat-agent/CLAUDE.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-agent/CLAUDE.md:115-123` `### SSO (feature 345)`: "resolves `(iss, sub)` … with
  identity `ResolveExternalIdentity` (cached 60 s), stamps that `user_id` and
  `roles_to_access_scope(roles) & scopes_to_mask(granted)`".
- `:155`: "Load-bearing logs: INFO `first successful tool call` …; ERROR `Unexpected error validating JWT
  claims: <ExceptionClass>: ...` …; the OAuth grant-failure WARN …".
- Other role docs need no edit and stay accurate (D-24). No hit for `Role.Name`, `_ROLE_ENUM_TO_STRING`
  or `Unexpected error authenticating` in agent `docs/*.md`, `docs/runbooks/mcp-tools.md` or
  `docs/runbooks/authelia-sso-cutover.md`.

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. In § SSO, after the `ResolveExternalIdentity` sentence, add one sentence. An unknown role number in
   the response is dropped (scope only narrows) and logged as one WARNING per distinct value per
   process, `Dropped unknown role number <n> from ResolveExternalIdentity`, on logger `app.sso_mode`.
2. In § Observability `:155`, append to the load-bearing logs two items:
   - ERROR `Unexpected error authenticating an SSO token: <ExceptionClass>` (logger `app.sso_auth`).
     It carries the traceback and never the token or a claim value.
   - The WARN from item 1.

**Verification**:
```bash
grep -n "Dropped unknown role number" services/xstockstrat-agent/CLAUDE.md                 # 2 lines (§ SSO, § Observability)
grep -n "Unexpected error authenticating an SSO token" services/xstockstrat-agent/CLAUDE.md # § Observability
grep -rn "Dropped unknown role number" services/xstockstrat-agent/app/client.py            # matches the doc text
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### Step 3 — IDENTITY-9 wording vs its Verification grep
- **Spec said**: Why text "a numeric map encodes every role as `-1`"; Verification `grep -n "numeric" … | grep -v "raw numeric gRPC"` expects no output.
- **Actual**: the two conflict; the Why text uses "A number-keyed map" (same meaning), so the grep passes.
- **Disposition**: in-step wording fix; no behavior impact.
