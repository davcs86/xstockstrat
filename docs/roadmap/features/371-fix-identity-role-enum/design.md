# Design: fix-identity-role-enum

**Created**: 2026-11-29
**Rounds**: 4 (full; termination: approved)
**Approved by**: user @ 2026-11-29 (gate after round 4)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

**Root cause.** `packages/proto/buf.gen.yaml:31` generates ts-proto with `stringEnums=true`, so identity's
codec carries `Role` as `"ROLE_ADMIN"`… and `roleToNumber` encodes any non-member as `-1`
(`packages/proto/gen/ts/identity/v1/identity.ts:76-90`). Identity's helpers
(`services/xstockstrat-identity/src/grpc/identityServiceImpl.ts:41-53`) are numeric: every outbound role
encodes `-1`, every inbound role is dropped. Codegen stays (R-1).

**Identity (FR-1, FR-2) — one seam (D-1, D-2, D-3, D-9).** `ROLE_ENUM_TO_STRING` / `ROLE_STRING_TO_ENUM`
become `Map<Role, string>` / `Map<string, Role>` keyed on the generated `Role` members (imported from
`@xstockstrat/proto/identity/v1/identity`, as `src/services/configWatcher.ts:82,89` do). `rolesToStrings`
keeps only mapped members (`ROLE_UNSPECIFIED`/`UNRECOGNIZED` never written; `createUser` still falls back
to `['trader']`); `stringsToRoles` maps an unknown stored string to `Role.ROLE_UNSPECIFIED` (wire 0 — never
dropped, never `-1`; `Map` also closes the `'constructor'` prototype path). No handler or SQL edit: every
crossing (`toUserView`, `createUser`, `setUserRoles`, `resolveExternalIdentity`) goes through the helpers,
and the last-admin guard becomes correct once strings are real (`identityServiceImpl.ts:936,940-951`).

**Wire proof (D-15, D-16, D-22, D-26).** New `scripts/testdata/identity-role-wire-vectors.json` holds
goldens produced by an **independent encoder** (Python `identity_pb2`, command recorded in the file), never
identity's own serializer:
- `resolve_external_identity_response` `0a027531120201021801` (`u1`, `[1,2]`, active)
- `get_user_response` `0a210a027531120d75406578616d706c652e636f6d1a02020320012a060880f2d6ca06`
  (`{...USER_ROW, roles:['trader','viewer']}`, `created_at` 2026-01-01T00:00:00Z)
- `set_user_roles_request` `0a02753112020203` (`u1`, `[2,3]`; also protobuf-es `toBinary` output)
- `create_user_request` `0a0f6e6577406578616d706c652e636f6d120970772d3132333435361a0103` (`[VIEWER]`)

No golden holds an empty role list (ts-proto writes `1a 00`, Python omits). Identity's new
`src/__tests__/roleWire.test.ts` (static imports, no skip guard — fails 074) asserts through the generated
service-definition codec — the exact pair grpc-js registers (`@grpc/grpc-js/src/server.ts:517-518`; no
interceptors at `src/index.ts:44-48`): AC-1 `resolveExternalIdentity.responseSerialize` of the handler's
real callback output (via `callWith('DNS:xstockstrat-agent')`) == golden; AC-2 the same for `getUser`;
AC-3/AC-4 `setUserRoles`/`createUser.requestDeserialize(golden)` → stored roles `['trader','viewer']` /
`['viewer']`. This meets ledger insights 075/078's rationale (real decoder input, not hand-built objects);
"over the wire" in AC-1/3/4 means this codec. Fixtures (D-10): superset `USER_ROW` in
`src/__tests__/fixtures/users.ts` (+ `INVENTORY.md`), `routePool`/`adminCall` header-only test doubles;
numeric test sites convert to `Role.*`. CI filters add the vector file to the agent, identity and ui jobs
(D-19). IDENTITY-9 is rewritten and IDENTITY-5/7/8 move to symbol anchors (D-23).

**Agent (FR-3, FR-4) (D-4, D-5, D-6, D-11, D-12, D-13).** `client.resolve_external_identity`
(`services/xstockstrat-agent/app/client.py:1642`) maps via the existing `_ROLE_ENUM_TO_STRING` (`:1761`);
each unknown number is dropped and logged once per distinct value via
`sso_mode._log_once("warning", f"Dropped unknown role number {r} from ResolveExternalIdentity", ("identity_role_unknown", r), {"role": r})`
(logger `app.sso_mode`). Zero surviving roles stay a cached OK with scope 0 (only narrows,
`app/scopes.py:39-54`). `sso_auth.py:152` becomes `log.exception` with the byte-identical message; FR-4 is a
code-path guarantee — every token-touching call in the `try` returns rather than raises
(`sso_auth.py:91-94,114-121`). `_project_user` (`client.py:1764`) keeps its silent drop, with a comment
recording the deliberate divergence.

**Consumer surfaces (C-14; owner decision, context.md 2026-11-29).** Agent SSO tool calls are restored by
identity + the agent resolve fix. The `/config-ui` users page (decoded by the config-ui BFF,
`services/xstockstrat-ui/src/lib/connectClients.ts:105-107`, `configUiBff.ts:85-88`) and the agent
`manage_user`/`list_users`/`get_user` tools need no code change (both decode `Role` numerically); each gets
a test-kind contract-pin step against the same goldens (D-17 UI vitest `src/lib/roleLabels.test.ts`;
D-18 agent `tests/test_client.py`). Their RED is identity's serializer assertion against those goldens.

## Rejected Alternatives

- `R-1` Change ts-proto codegen (`stringEnums=false`) or move identity to protobuf-es — owner decision; platform-wide blast radius.
- `R-2` Local seen-set in `client.py` for the once-WARN — duplicates `_log_once` state and its reset hook.
- `R-3` AC-1 over a real mTLS socket — codec-only proves it; a socket needs file-local `mintPki`/`mintLeaf` extracted + openssl.
- `R-4` Traceback with frames + class names only — gives up requested diagnosability with no shown leak path.
- `R-5` Emit the unknown-role WARN in `sso_auth._resolve` — changes `resolve_external_identity`'s return shape; bigger diff.
- `R-6` Sanitize exception messages / a synthetic sentinel-in-`str(e)` test — same as R-4; FR-4 narrowed instead.
- `R-7` Surface tests consuming live identity output — couples services or needs TS execution from Python.
- `R-8` A `service` step on the UI surface — nothing in the UI changes (YAGNI).
- `R-9` A platform-wide lint for numeric-keyed enum maps — other `Record<number,` sites are correct; the per-service golden codec test is the guard.

## Open Risks

- [ ] Byte-exact goldens are brittle to non-semantic encoder changes (a ts-proto/protobuf upgrade); a change fails loudly as a byte diff — to be addressed at the identity test step (`_comment` in the vector file names the known divergences).
- [ ] The green-from-start contract pins (AC-1 Python decode, AC-7, AC-8) carry `**TDD**: N/A-escape` and must show their cases executed in the PR — to be addressed at the agent/UI test steps.
- [ ] A user whose only stored role is unrecognized views `[0]`; a no-op `/config-ui` save writes `'{}'` (D-14, permissions unchanged) — accepted, documented in IDENTITY-9's step.
- [ ] Staging acceptance (Claude.ai connector `xstockstrat-staging-mcp-claude` connects, `list_strategies` returns; `/config-ui` roles correct) is owner-run after deploy — tracked in the integration PR.

## Constitution Rules Touched

- `C-01` — honored by: every claim cites `path:line` / `#symbol`; IDENTITY-5/7/8 move to symbol anchors.
- `C-08` — honored by: each `service` step has a paired `test` step (identity, agent resolve, agent sso_auth) meeting the 40 % coverage gates.
- `C-10` — honored by: sibling sweep done (`Role` is identity's only enum; `_project_user` divergence recorded, D-13).
- `C-12` / `C-13` — honored by: shared identity fixtures + `INVENTORY.md`; UI vector data marked as C-12 one-offs from the shared file.
- `C-14` — honored by: both surfaces named, each with its own step (owner decision for test-kind steps).
- `C-15` — honored by: FR-1..FR-4, AC-1..AC-8 each `@FR`-tagged and covered by a test step.
- `C-16` — honored by: business rules below; scenarios promoted at launch.
- `C-18` — honored by: one seam in identity, reuse of `_ROLE_ENUM_TO_STRING`/`_log_once`, no new abstractions; socket and lint rejected as duplicate/YAGNI.
- `P-06` — honored by: identity and agent test steps RED on `bec844e`; pins labelled `N/A-escape`.
- `F-01`/`F-06`/`F-07` — honored: no migration, no pool change, no config value.
- `F-04` — honored: all paths and symbols verified by discovery and the adversary.
- `F-08` — honored: out-of-service files (`scripts/testdata/…`, `.github/workflows/ci.yml`) listed in the identity test step's Files.

## Business Rules Touched (C-16)

- PRESERVE `@AC-1 @feature-043` "Admin lists all users" (`services/xstockstrat-identity/acceptance/user-management-ui.feature`) — restored (roles no longer `-1`).
- EXTEND `@AC-2 @feature-043` "Admin creates a new user who can then sign in" (same) — new case: requested non-default role over the codec (AC-4).
- EXTEND `@AC-4 @feature-043` "Admin assigns and removes roles" (same) — new case: SetUserRoles persistence + GetUser encoding (AC-2/AC-3); accepted consequence D-14.
- PRESERVE `@AC-7`, `@AC-8`, `@AC-10`, `@AC-11 @feature-043` (same) — gating, audit, no password, last-admin guard unchanged (D-3).
- PRESERVE `@AC-27 @feature-345` (`services/xstockstrat-identity/acceptance/authelia-sso.feature`) — peer allow-list untouched.
- PRESERVE `@AC-4 @feature-265`, `@AC-13 @feature-274`, `@AC-10 @feature-183` (identity suites) — token roles stay strings; no credential in logs; scope gating unchanged.
- PRESERVE `@AC-12`, `@AC-13`, `@AC-14`, `@AC-15`, `@AC-21`, `@AC-22`, `@AC-30 @feature-345` (`services/xstockstrat-agent/acceptance/authelia-sso.feature`) — dropping roles only narrows; `@AC-22` restored.
- PRESERVE `@AC-19`, `@AC-20 @feature-294` (`services/xstockstrat-agent/acceptance/signal-map-instrumentation.feature`) — legacy JWT path untouched; no token in auth logs.
- PRESERVE `@AC-1/2/3/5/6/9 @feature-183` (`services/xstockstrat-agent/acceptance/mcp-user-profile-roles.feature`) — admin tools' roles restored; pinned by AC-8.
- PRESERVE `@AC-5`, `@AC-3 @feature-196` (`docs/sdd/business-rules/platform.feature`) — no proto change.

## Rounds

4 rounds (full mode). Termination: approved by the user after round 4 (petition P-1 accepted: D-8 → D-26).
