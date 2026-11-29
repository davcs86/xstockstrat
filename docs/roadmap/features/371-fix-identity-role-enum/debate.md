# Debate Register: fix-identity-role-enum

**State**: approved
**Mode**: full
**Rounds run**: 4 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-29 | /sdd-design | 8 | 5 | 0 | 10 | 0 | yes |
| 2 | 2026-11-29 | /sdd-design | 6 | 1 | 10 | 3 | 0 | yes |
| 3 | 2026-11-29 | /sdd-design | 7 | 2 | 2 | 0 | 0 | yes |
| 4 | 2026-11-29 | /sdd-design | 4 | 1 | 0 | 5 | 1 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Identity re-keys `ROLE_ENUM_TO_STRING`/`ROLE_STRING_TO_ENUM` and `rolesToStrings`/`stringsToRoles` on the generated ts-proto `Role` string members; no handler or SQL edit — every role crossing goes through the two helpers | `services/xstockstrat-identity/src/grpc/identityServiceImpl.ts:41-53,106,847,935,1060`; decode `packages/proto/gen/ts/identity/v1/identity.ts:2829,2837,2971,3472,3948` (`roleFromJSON`) | settled |
| D-2 | 1 | Unknown stored DB role string → `Role.ROLE_UNSPECIFIED` (wire 0) outbound, never dropped, never a non-member (-1); inbound `ROLE_UNSPECIFIED`/`UNRECOGNIZED` are never written (CreateUser falls back to `['trader']`) | IDENTITY-9 `services/xstockstrat-identity/docs/context-constitution.md:22`; `roleToNumber` `identity.ts:76-90`; UI `roleLabels.ts:7,16-18` | settled |
| D-3 | 1 | Last-admin guard needs no change: with real strings `newRolesHaveAdmin` is correct and the atomic UPDATE refuses demoting the last admin | `identityServiceImpl.ts:936,940-951` (IDENTITY-8) | settled |
| D-4 | 1 | Agent `resolve_external_identity` maps via the existing `_ROLE_ENUM_TO_STRING`; unknown numbers (incl. 0) dropped, one WARNING per distinct value via `sso_mode._log_once`, extra carries only the integer | `services/xstockstrat-agent/app/client.py:1642,1761`; `app/sso_mode.py:17,33-41`; `tests/conftest.py:171` | settled |
| D-5 | 1 | Zero surviving roles: unchanged — cached OK, `access_scope` 0 (only narrows) | `app/sso_auth.py:124,157`; `app/scopes.py:39-54` | settled |
| D-6 | 1 | `sso_auth.py:152` becomes `log.exception` with the byte-identical message | `app/config/watch_core.py:111`; `tests/test_sso_auth.py:202-210` | settled |
| D-7 | 1 | Golden vector `scripts/testdata/identity-role-wire-vectors.json` (hex `0a027531120201021801`): TS asserts `responseSerialize` of the handler output equals it; Python decodes it through `client.resolve_external_identity` | loaders `externalIdentity.test.ts:27`, `tests/test_sso_auth.py:18-22`; template `tests/test_client_deadlines.py:170-192` | settled |
| D-8 | 1 | Identity AC-2/3/4 over a real insecure `grpc.Server` + `IdentityServiceClient` (adminGate is metadata-only); AC-1 via `callWith('xstockstrat-agent')` + `responseSerialize`; numeric fixtures converted to `Role.*` | `listKeysWire.test.ts:24-83`; `identityServiceImpl.ts:831-841,1034`; `fixtures/sanCall.ts` | superseded by D-26 (AC-2/3/4; user reopened P-1 @ round 4) |
| D-9 | 2 | Identity maps are `Map<Role,string>` / `Map<string,Role>` (not `Object.hasOwn` — tsconfig `lib: ES2020`); closes the prototype-key (`'constructor'`) path to -1 | `services/xstockstrat-identity/tsconfig.json`; `src/services/configWatcher.ts:60` | settled |
| D-10 | 2 | Test fixtures: superset `USER_ROW` (`user_id 'u1'`, `password_hash`, `created_at`) in `src/__tests__/fixtures/users.ts` + `fixtures/INVENTORY.md`; `routePool`/`adminCall` (built on `callWith`) as header-only test doubles; extraction lands in the same `test` step as `roleWire.test.ts` (C-13 "same step") | `identityServiceImpl.test.ts:1126,1144,1162`; `externalIdentity.test.ts:82`; `fixtures/sanCall.ts:1,4` | settled |
| D-11 | 2 | Agent WARN: `sso_mode._log_once("warning", f"Dropped unknown role number {r} from ResolveExternalIdentity", ("identity_role_unknown", r), {"role": r})`, logger `app.sso_mode`, documented in agent CLAUDE.md § SSO; private-helper import is a deliberate seam | `app/sso_mode.py:10,33-37`; `app/main.py:44` | settled |
| D-12 | 2 | FR-4 is a code-path guarantee: traceback keeps class/message/frames; no call in the `try` raises with a token/claim value. Tests: `exc_info` asserted on the class-name test; no-leak test adds a real `Role.Name(-1)` raise from `_resolve` | `app/sso_auth.py:91-94,114-121,139-150`; `tests/test_sso_auth.py:202-210,322-332` | settled |
| D-13 | 2 | `_project_user` (`client.py:1764`) keeps the silent drop; a comment records the deliberate divergence from Resolve's once-WARN (C-10) | `app/client.py:1764-1769` | settled |
| D-14 | 2 | Accepted PRESERVE consequence (`@AC-4 @feature-043`): a user whose only stored role is unrecognized views `[0]`; a no-op `/config-ui` save writes `'{}'`; permissions unchanged (the string granted nothing) | `services/xstockstrat-ui/src/app/config-ui/users/page.tsx:195`; `migrations/001_identity_tables.up.sql:10` | settled |
| D-15 | 3 | Vector file `scripts/testdata/identity-role-wire-vectors.json` holds 3 records: `resolve_external_identity_response` (D-7), `get_user_response` (USER_ROW roles {trader,viewer}), `set_user_roles_request` (`0a02753112020203`, verified live with protobuf-es `toBinary`). Each golden is produced by an **independent encoder** (Python `identity_pb2` / protobuf-es), command recorded in the step — never identity's own serializer | `packages/proto/identity/v1/identity.proto:191-197,207,210,218-221`; orchestrator probe 2026-11-29 | settled |
| D-16 | 3 | Identity step asserts `responseSerialize(getUser output)` == `get_user_response.hex` and `requestDeserialize(set_user_roles_request)` → `setUserRoles` stores `['trader','viewer']` (real RED on bec844e) | `identityServiceImpl.ts:935-950` | settled |
| D-17 | 3 | UI surface step (`test`): new `services/xstockstrat-ui/src/lib/roleLabels.test.ts` — `fromBinary(GetUserResponseSchema)` and `fromBinary(ListUsersResponseSchema)` of the same `get_user_response` bytes → `[Role.TRADER, Role.VIEWER]`, `rolesLabel` → `'Trader, Viewer'`; `toBinary(SetUserRolesRequestSchema, …)` == `set_user_roles_request.hex`, `userId` from the vector; C-12 one-off comment. Models the config-ui BFF decode (`src/lib/connectClients.ts:105-107`, `src/lib/configUiBff.ts:85-88`) | `services/xstockstrat-ui/src/lib/roleLabels.ts:1-19`; `src/lib/oidcIssuer.test.ts:1,15-22`; `src/lib/indicatorChart.test.ts:3-4,129` | settled |
| D-18 | 3 | Agent surface step (`test`): `tests/test_client.py` — `get_user` from `GetUserResponse.FromString(hex)` and `list_users` from `ListUsersResponse.FromString(same hex)` → `["trader","viewer"]` via `_project_user`; `set_user_roles("u1",["trader","viewer"])` request bytes == `set_user_roles_request.hex` | `tests/test_client.py:1654-1660,1806-1830`; `app/client.py:1760,1764,1786-1838` | settled |
| D-19 | 3 | CI path filters add `scripts/testdata/identity-role-wire-vectors.json` to the agent, identity and ui filters (same step that creates the file) | `.github/workflows/ci.yml:59,62,64,68` | settled |
| D-20 | 3 | Step kinds only from `spec-template.md:79`: identity `test` (fixtures + roleWire + vectors + filters) → identity `service`; agent resolve `test` → `service`; agent sso_auth `test` → `service`; UI `test`; agent admin-tools `test`; agent CLAUDE.md `docs`. Green-from-start pins (AC-1 Python decode, AC-7, AC-8) carry `**TDD**: N/A-escape (contract pin; RED for this behavior is the identity step's serializer assertion against the same golden)`; a mutation run vs bec844e bytes (roles tag `1a`) is supplementary evidence only | `.claude/skills/sdd-spec/reference/spec-template.md:59,79`; tdd-gate.md | settled |
| D-21 | 3 | Verification per step enforces coverage + lint: identity `pnpm run test:coverage`; UI `pnpm run test:coverage` + lint; agent `uv run pytest --cov=app --cov-fail-under=40` + `ruff` | `spec-template.md:145-148`; `.github/workflows/ci.yml:500-521,815-824` | settled |
| D-22 | 4 | Golden bytes (Python `identity_pb2`, command recorded in the vector file; orchestrator re-ran it): `resolve_external_identity_response` `0a027531120201021801`, `get_user_response` `0a210a027531120d75406578616d706c652e636f6d1a02020320012a060880f2d6ca06` (`{...USER_ROW, roles:['trader','viewer']}`, `created_at` 2026-01-01T00:00:00Z), `set_user_roles_request` `0a02753112020203`; no golden holds an empty role list (ts-proto writes `1a 00`, Python omits) — stated in the file's `_comment` | `packages/proto/gen/ts/identity/v1/identity.ts:2789-2793,3447-3451,5200-5204`; `gen/ts/google/protobuf/timestamp.ts:124-133` | settled |
| D-23 | 4 | Identity `docs` step after the service step: IDENTITY-9 rewritten (ts-proto string enum, Map-keyed helpers, unknown → `ROLE_UNSPECIFIED`, extends PLAT-F1); IDENTITY-5/7/8 Evidence/Example cells → symbol-only anchors (precedent IDENTITY-10..13); IDENTITY-1..4/6 stale `~L` refs deliberately out of scope (already approximate) | `services/xstockstrat-identity/docs/context-constitution.md:18,20-27` | settled |
| D-24 | 4 | Agent `CLAUDE.md` edits: § SSO (`:115-123`) WARN text + logger `app.sso_mode`; § Observability load-bearing logs (`:155`) the SSO ERROR (traceback, no token/claims) + the WARN. Other role docs (`mcp-tools.md:1867-1884`, `authelia-sso-cutover.md:145`, agent `docs/oauth.md:42-44`) stay accurate — no edit | `services/xstockstrat-agent/CLAUDE.md:115-123,155` | settled |
| D-25 | 4 | Ledger at design completion: `fails.md` (assumption) — PLAT-F1 recurred a 5th time (077, 078, PR #698, 316, 371; 075 is the sibling casing class), IDENTITY-9 itself asserted "numeric"; rule: pin every hand-written enum mapper in a Node service by real bytes through the generated service definition's codec against a golden from a different encoder. `insights.md` — Python/ts-proto byte-identical goldens need non-empty repeated fields + whole-second Timestamps. No platform lint (YAGNI: other `Record<number,` sites are correct) | `docs/context-constitution.md:18`; `CHANGELOG.md:17`; `services/xstockstrat-config/src/grpc/configServiceImpl.ts:41,82-86`; `services/xstockstrat-ui/src/lib/alertShared.ts:9,16` | settled |
| D-26 | 4 | Identity AC-2/3/4 assert through the generated service-definition codec only (`getUser.responseSerialize` of the handler's real callback output == golden; `setUserRoles`/`createUser.requestDeserialize` of independent-encoder bytes → stored roles); no live `grpc.Server` socket. Meets ledger insights 075/078 rationale (real decoder input, not hand-built objects); "over the wire" in AC-1/3/4 = this codec. AC-4 bytes: Python `identity_pb2.CreateUserRequest` hex, command recorded | `@grpc/grpc-js/src/server.ts:517-518`; `services/xstockstrat-identity/src/index.ts:44-48` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Change ts-proto codegen (`stringEnums=false`) or move identity to protobuf-es | Owner decision 2026-11-29 (context.md); platform-wide blast radius on every TS enum consumer | locked |
| R-2 | 1 | Local seen-set in `client.py` for the once-WARN | Duplicates `_log_once` state and needs a second autouse reset (`tests/conftest.py:171`) | locked |
| R-3 | 1 | AC-1 over a real mTLS socket | `responseSerialize` is the exact function grpc-js calls, so codec-only proves the bug; a socket needs `mintPki`/`mintLeaf` extracted from `mtls.test.ts:38-60` (file-local) + openssl | locked |
| R-4 | 1 | Traceback with frames + class names only (no exception messages) | Gives up the diagnosability the owner asked for with no shown leak path; every token-touching call in the try returns (`sso_auth.py:91-94,114-121`, `jwks.py:73-121,158-170`) | locked |
| R-6 | 2 | Sanitize exception messages / synthetic sentinel-in-`str(e)` test case | Same as R-4 (messages kept by owner request); the variant can only fail by construction; FR-4 narrowed instead (D-12) | locked |
| R-7 | 3 | Surface tests consuming live identity output (cross-language execution or UI importing identity src) | Couples services / needs TS execution from Python; the shared golden + identity serializer RED is the contract | locked |
| R-8 | 3 | A `service` step on the UI surface | Nothing in the UI needs to change (protobuf-es numeric `Role`); YAGNI (C-18) | locked |
| R-9 | 4 | A platform-wide lint for numeric-keyed enum maps in Node services | Other `Record<number,` hits are correct numeric maps; the blind spot is untyped `call: any` handlers no lint sees; per-service golden codec test is the guard (D-25) | locked |
| R-5 | 1 | Emit the unknown-role WARN in `sso_auth._resolve` (client returns unknown numbers) | Changes `resolve_external_identity`'s return shape and grows the diff; owner chose minimal diff | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | C-13: `roleWire.test.ts` would be the third inline `USER_ROW` (`identityServiceImpl.test.ts:1162`, `externalIdentity.test.ts:82`); move `USER_ROW` + `routePool`/`adminCall` to `src/__tests__/fixtures/` | yes | closed @ round 2 (D-10) |
| O-2 | 1 | C-14: product-spec lacks `## Consumer Surface(s)` (`/config-ui` users page, agent `manage_user`/`list_users`/`get_user` + every oidc tool call) | yes | closed @ round 2 (section added; sign-off split to O-11) |
| O-3 | 1 | C-15: no `FR-N` in product-spec, no `@FR-N` tags in acceptance.feature | yes | closed @ round 2 (FR-1..FR-4 + @FR tags) |
| O-4 | 1 | C-01: R-3's recorded reason ("adds PKI") was wrong — PKI minting exists file-local in `mtls.test.ts:38-60` | no | closed @ round 2 (R-3 reason confirmed) |
| O-5 | 1 | IDENTITY-9 accuracy: plain-object `ROLE_STRING_TO_ENUM['constructor']` returns a prototype member → -1; use `Object.hasOwn` (or null-prototype) or soften the doc | no | closed @ round 2 (D-9) |
| O-6 | 1 | C-16 `@AC-4 @feature-043`: a user whose only stored role is unknown shows `[0]`; a no-op save in `/config-ui` (`page.tsx:195`) sends `[0]` → writes `'{}'`; record as accepted PRESERVE consequence | no | closed @ round 2 (D-14) |
| O-7 | 1 | AC-6 leak pin: extend the no-leak test with an exception whose `str(e)` carries the sentinel subject, and assert `record.exc_info is not None` | no | closed @ round 2 (D-12, FR-4 tightened) |
| O-8 | 1 | C-18: WARN logs under logger `app.sso_mode`; document it (CLAUDE.md, AC-5 test) and use a prose message instead of `identity_role_unknown` | no | closed @ round 2 (D-11) |
| O-9 | 1 | C-10: `_project_user` (`client.py:1769`) still drops unknowns silently — record the divergence from Resolve as deliberate | no | closed @ round 2 (D-13, line :1764) |
| O-10 | 1 | fails 074: `roleWire.test.ts` uses static imports (no skip guard); RED proof shows new cases fail on `bec844e` | no | closed @ round 2 (static imports; RED table) |
| O-11 | 2 | C-14: `/config-ui` and agent `manage_user`/`list_users`/`get_user` surfaces get no step — needs explicit owner sign-off in context.md (server fix restores both; owner verifies on staging) | yes | closed @ round 3 (owner C-14 decision, context.md 2026-11-29) |
| O-12 | 2 | Step 1 kind "refactor" is not a valid category (`spec-template.md:79`) and a `test` step needs Covers — fold fixture extraction into the roleWire `test` step | no | closed @ round 3 (D-20) |
| O-13 | 2 | C-01: correct citations — `externalIdentity.test.ts:25-26,143`; list every numeric site `identityServiceImpl.test.ts:1212,1227,1233,1292,1298,1365,1406,1439` (a numeric request now maps to undefined and masks via the `['trader']` fallback); `_project_user` at `client.py:1764`; note `identityServiceImpl.otlp.test.ts:78` row as a C-13 one-off; P-06 record labels the AC-1 Python decode as a green-from-start contract pin | no | closed @ round 3 (citations verified; D-20) |
| O-14 | 4 | P-1 framing: `server.ts:517-518` was already R-3's premise; the reopen rests on the D-8/D-16 overlap (C-18 duplication) | no | closed @ round 4 (D-26 rests on the D-8/D-16 overlap) |
| O-15 | 4 | D-15 spirit: AC-4 bytes come from identity's own ts-proto `CreateUserRequest.encode`; use an independent-encoder hex (command recorded) or `createUser.requestSerialize` | no | closed @ round 4 (D-26 Python CreateUserRequest hex) |
| O-16 | 4 | `insights.md:1921` says decode contracts "need a live transport": design.md must state why codec-only meets its rationale (real bytes, not hand-built objects) and that "over the wire" in AC-1/3/4 means the generated service-definition codec; AC-2 must feed the handler's real callback output into `responseSerialize` | no | closed @ round 4 (D-26 + design.md) |
| O-17 | 4 | C-01: step 1 must state how AC-2 builds the `{trader,viewer}` row (`{...USER_ROW, roles:['trader','viewer']}`) | no | closed @ round 4 (D-22 row spread) |
| O-18 | 4 | C-18 nit: state IDENTITY-1..4/6 out of scope as deliberate | no | closed @ round 4 (D-23) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | user reopened | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
| P-1 | 4 | D-8 (partial: drop the live `grpc.Server` socket for AC-2/3/4; codec-only via `requestDeserialize`/`responseSerialize`) | D-16 (round 3) duplicates D-8's assertions — an overlap no round examined; `server.ts:517-518` supporting; no interceptors `index.ts:44-48` | user reopened |
