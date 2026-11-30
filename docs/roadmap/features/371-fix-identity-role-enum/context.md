# Context Log: fix-identity-role-enum

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-29 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md` (Issues disabled): identity role enum vs ts-proto stringEnums.
- Found in the homelab SSO P2 staging cutover (homelab-edge P2, Task 6: Claude.ai connector in `auth.mode` `oidc`); blocks it.
- Severity: SEV-3 (owner decision 2026-11-29). The mapping also ships on `main` (`SetUserRoles` role wipe live in prod); the owner chose Track C over a hotfix. Config-only: no.
- Routed to SDD path (Track C).
- Created: feature.md, product-spec.md, acceptance.feature (AC-1..AC-6), context.md, status.md (`draft`).
- Affected services: xstockstrat-identity, xstockstrat-agent.
- Root cause: confirmed at runtime (codec probe, Python decode reproduces the staging `ValueError`); see product-spec.
- Deployed image: not inspectable from this session; `git diff 2d80213 main-dev` is empty for `services/xstockstrat-identity` and `packages/proto`.
- Recommended design depth: **full** → `/sdd-design fix-identity-role-enum` (rubric: ≥2 affected services). Owner chose full.
- Development branch: `feature/fix-identity-role-enum`.

### Decisions (owner, 2026-11-29)
- Fix both directions in identity (outbound -1 and inbound role drop) in this feature.
- Agent: an unknown role number is dropped (fail closed), one WARNING per distinct value per process.
- Staging verification (connector + `list_strategies`) is run by the owner after deploy.

## Session 2026-11-29 (/sdd-design, gate after round 2)

- Owner steer (O-11, C-14): **add explicit surface steps** for the `/config-ui` users page and the agent `manage_user`/`list_users`/`get_user` tools — no no-step sign-off. Owner chose to run round 3.
- FR-4 narrowed to a code-path guarantee (D-12); `product-spec.md` Consumer Surface path corrected to `services/xstockstrat-ui/src/app/config-ui/users/page.tsx`.

## Session 2026-11-29 (/sdd-design, gate after round 3)

- Owner C-14 decision (closes O-11): the `/config-ui` users page and the agent `manage_user`/`list_users`/`get_user` surfaces are reached by **test-kind contract-pin steps** (UI vitest, agent pytest) against the shared golden vectors; no surface code change is needed (protobuf-es and Python decode `Role` numerically). The real RED for both is the identity serializer step against the same goldens. Staging check stays owner-run.
- Orchestrator probe: protobuf-es v2 in Node decodes today's identity bytes as roles `[-1, -1]` (so `/config-ui` is broken on the wire too) and encodes `SetUserRolesRequest{u1,[TRADER,VIEWER]}` as `0a02753112020203`.
- Owner chose to run round 4.

## Session 2026-11-29 — sdd-design

- B2: status was `draft` (Track C bug; `/sdd-review product-spec` not run) — proceeded, as Track C routes triage → design.
- Phase 0 Recon: wrote recon.md (services: identity, agent; key reuse: generated ts-proto `Role` members, agent `_ROLE_ENUM_TO_STRING` + `sso_mode._log_once`, `scripts/testdata/*-vectors.json` loaders).
- Phase 1 Grilling: 4 rounds (full). Chosen approach: `Map`-keyed identity role helpers on ts-proto `Role`; independent-encoder goldens asserted through the generated service-definition codec; agent drops unknown role numbers with a once-per-value WARN; `sso_auth` `log.exception`; test-kind contract pins for the `/config-ui` and agent admin-tool surfaces. Rejected: codegen change (R-1), live socket (R-3, D-8→D-26), message sanitizing (R-4/R-6), UI service step (R-8), platform lint (R-9).
- Owner gates: run rounds 2–4; C-14 test-kind surface steps (round 3); P-1 accepted — D-8 superseded by D-26 (round 4); design approved after round 4.
- Constitution rules touched: C-01, C-08, C-10, C-12, C-13, C-14, C-15, C-16, C-18, P-06; Floor F-01/F-04/F-06/F-07/F-08 honored. Floor breaches: none.
- Status: draft → design-approved.

### Open Threads
- Golden byte brittleness on encoder upgrades → identity test step (`_comment` in the vector file).
- Green-from-start pins (AC-1 Python, AC-7, AC-8) must show executed cases → agent/UI test steps, PR body.
- D-14 accepted consequence documented → identity docs step (IDENTITY-9).
- Owner-run staging acceptance (connector `xstockstrat-staging-mcp-claude` + `list_strategies`; `/config-ui` roles) → integration PR.


## Session 2026-11-29T05:40Z — sdd-spec

- Tree: feature/fix-identity-role-enum@873ddc1 ≡ origin/feature/fix-identity-role-enum (origin/main-dev a030795 already an ancestor). The fetch refspec only tracks main-dev, so the branch was fetched into an explicit remote-tracking ref.
- Generated implementation-spec.md with 10 steps. Status → implementation-ready.
- Units (`**Lands with**`, D-20 test → service order kept): 1+2 identity (roleWire goldens + fixtures + numeric-site conversion / Map-keyed helpers), 4+5 agent resolve, 6+7 agent sso_auth. Standalone: 3 identity docs, 8 agent admin-tool pin (AC-8), 9 UI pin (AC-7), 10 agent CLAUDE.md.
- Coverage: AC-1 → Steps 1+4; AC-2/3/4 → 1; AC-5 → 4; AC-6 → 6; AC-7 → 9; AC-8 → 8. The surfaces (C-14) get test-kind pins per the owner decision (round 3).
- Key codebase findings:
  - The four goldens were re-encoded with Python `identity_pb2` this session and match D-22/D-26 byte for byte. In the same run, `roles=[-1]` serializes as `…0affffffffffffffffff01…` and `Role.Name(-1)` raises `ValueError` (the staging error).
  - The superset `USER_ROW` (`u1`/`u@example.com`, matching the get_user golden) re-points two identityServiceImpl.test.ts asserts, `:1210` (email) and `:1412` (target_user_id). Spec Step 1 lists both.
  - `routePool`/`adminCall`/`runRpc`/`makeAdminImpl` move to a new `src/__tests__/fixtures/adminRpc.ts` (call-builders, no INVENTORY row). `USER_ROW` moves to `fixtures/users.ts` with a new identity `INVENTORY.md`, and `docs/patterns/test-data-inventory.md:83` gets an identity mention in Step 3.
  - CI filters: append the vector file at `ci.yml:59,62,64`. The `scripts` filter (`:68-69`) already covers it.
  - Overlap: 370 already merged (`2d80213`). 324 (`implementation-ready`) also edits `ci.yml`, a soft rebase only.

### Open Threads
- Green-from-start pins (AC-1 Python decode, AC-7, AC-8) must show executed cases → Steps 4/8/9 Verification, PR body.
- Owner-run staging acceptance + C-16 promotion → integration PR.

## Session 2026-11-29 — sdd-review impl-spec (advisory)

- Tree: feature/fix-identity-role-enum @ e43c01e (== origin; origin/main-dev a030795 merged).
- Result: 0 failures, 6 warnings (advisory — did not block). No Floor (F-*) risk.
- Unresolved ⚠ carried into execution:
  - Step 1: 8 files (>5) — cohesive §C unit with Step 2; split only if review asks (C-18) — [x] accepted (not split)
  - Step 4: name the test-local `mock_grpc` / `mock_stub` fixtures in the commit/PR evidence — [x] addressed (Step 4 entry)
  - Step 5: cross-module use of private `sso_mode._log_once` (C-18) — recorded trade-off D-11/R-2; keep — [x] accepted (D-11)
  - Steps 4 (AC-1), 8, 9: green-from-start pins (`N/A-escape`) — verification output must show the pinned cases executed (P-06) — [x] addressed (executed; Steps 4/8/9 entries)
- Overlap findings (WARN, file-level, no FAIL): `services/xstockstrat-agent/app/client.py` + `tests/test_client.py` with 322-fix-retired-surface-proto-cleanup; `.github/workflows/ci.yml` with 324-fix-ci-enforcement-gaps and 357-fix-portfolio-internal-position (different hunks); `services/xstockstrat-agent/CLAUDE.md` with 331-fix-agent-mcp-transport-fallthrough. No migration / proto field / config key collision; no merge-order.md row required (rebase-only).

## Session 2026-11-29 — sdd-execute (sequential)

- Mode: sequential, owner-chosen "essential checkpoints only" (blockers + feature end); no re-spec (tree unchanged since spec `e43c01e`; main-dev `a030795`).
- Tooling setup (steps 1-10): node v22.23.5 (pin 24; CI runs 24) · pnpm ✓ 9.15.9 · uv ✓ · ruff ✓ 0.16.9 · pytest ✓ · UI deps ⬇ (`pnpm install --frozen-lockfile --filter xstockstrat-ui...`).

### Step 1 — test: identity role-wire goldens, fixtures, roleWire.test.ts [done] (unit 1+2)
- Vector file (encoder command re-run verbatim: all 4 hex match), `fixtures/users.ts` + `adminRpc.ts` + `INVENTORY.md`, `roleWire.test.ts` (6 cases), numeric sites → `Role.*`, CI filters (3).
- TDD red (pre-Step 2): roleWire 6/6 fail — AC-1 `…1214ffffffffffffffffff01ffffffffffffffffff011801` ≠ golden; AC-2 `…1a14ffff…` ≠ golden; FR-1 decodes `[UNRECOGNIZED, UNRECOGNIZED]`; AC-3/FR-2 store `[]`; AC-4 stores `['trader']`. Full suite 216/225 (the 3 converted assertions also red).
- Files modified: `scripts/testdata/identity-role-wire-vectors.json`, `services/xstockstrat-identity/src/__tests__/{roleWire.test.ts,identityServiceImpl.test.ts,externalIdentity.test.ts,fixtures/users.ts,fixtures/adminRpc.ts,fixtures/INVENTORY.md}`, `.github/workflows/ci.yml`
- Deviations: none (in-scope own-line cleanups: removed the orphaned `SEED_ADMIN_PASSWORD_HASH` import in `externalIdentity.test.ts`; a typed `implWith` helper instead of six `pool as any` keeps lint at the 319-warning baseline; prettier on the two new files only — `identityServiceImpl.ts` was already prettier-nonconformant at base and is left as is).

### Step 2 — service: Map-keyed role helpers on ts-proto Role [done] (unit 1+2)
- `ROLE_ENUM_TO_STRING`/`ROLE_STRING_TO_ENUM` → `Map<Role,string>`/`Map<string,Role>`; unknown → `Role.ROLE_UNSPECIFIED`; no handler/SQL edit.
- TDD green: `pnpm run test:coverage` 225/225 pass, exit=0, All files lines 85.77 % (gate 40); `roleWire.test.js` 6/6 executed; lint 0 errors (319 warnings = baseline); no `Record<number, string>` left; 2 `new Map<…>` lines.
- Files modified: `services/xstockstrat-identity/src/grpc/identityServiceImpl.ts`
- Deviations: none

### Step 3 — docs: IDENTITY-9 rewrite, IDENTITY-5/7/8 symbol anchors, inventory row [done]
- IDENTITY-9 rewritten (ts-proto string enum, Map-keyed helpers, unknown → `ROLE_UNSPECIFIED`, D-14 consequence, extends PLAT-F1); `(~Lnnn)` refs dropped from IDENTITY-5/7/8 Evidence/Example; `docs/patterns/test-data-inventory.md` Node row names identity (feature 371). TDD: N/A (docs).
- Verification: no `numeric` premise left (exit 1 = no match); `~L` count in rows 18/20-22 = 0; `stringEnums` on IDENTITY-9 (line 22); inventory row present.
- Files modified: `services/xstockstrat-identity/docs/context-constitution.md`, `docs/patterns/test-data-inventory.md`
- Deviations: wording "number-keyed" to satisfy the step's own grep (Deviation Log).

### Step 4 — test: agent resolve_external_identity golden decode + unknown role numbers [done] (unit 4+5)
- `tests/test_client.py`: module `ROLE_WIRE` loader; `_resolve_with` helper (uses the file's existing `_identity_stub_cm` → `mock_grpc` patch of `app.client.mtls` and a local `mock_stub`, plus `_channel_cm`); AC-1 golden decode; AC-5 parametrized `[-1]`→`[]`, `[1, 99]`→`["admin"]`, two calls, exactly one `app.sso_mode` WARNING per distinct value, no subject/issuer in logs.
- TDD red: both AC-5 rows FAILED with `ValueError: Enum Role has no name defined for value -1` (and 99) — the staging error. AC-1 decode PASSED from the start and executed: `N/A-escape (contract pin; RED is Step 1's serializer assertion against the same golden)`.
- Files modified: `services/xstockstrat-agent/tests/test_client.py`
- Deviations: none

### Step 5 — service: resolve_external_identity drops unknown role numbers, WARN once per value [done] (unit 4+5)
- `app/client.py`: `from app import mtls, sso_mode`; the `Role.Name` comprehension → loop over `_ROLE_ENUM_TO_STRING.get(r)`, unknown → `sso_mode._log_once("warning", f"Dropped unknown role number {r} from ResolveExternalIdentity", ("identity_role_unknown", r), {"role": r})`; 2-line divergence comment above `_project_user` (D-13).
- TDD green: the 3 resolve cases PASSED; `pytest --cov=app --cov-fail-under=40` exit=0, 1041 passed, coverage 89.70 %; `ruff check` all passed; `ruff format --check` 90 files formatted; no `Role.Name` left in `app/client.py`.
- Files modified: `services/xstockstrat-agent/app/client.py`
- Deviations: none (own-line fixes: E501 on the new comment and loader; trailing blank line formatted).
- Review warning cleared: Step 4 fixture names (`mock_grpc`/`mock_stub`) now recorded here → [x].

### Step 6 — test: SSO unexpected-error log carries the traceback, no token/claim [done] (unit 6+7)
- `tests/test_sso_auth.py`: the class-name test also asserts `exc_info is not None` and `exc_info[0] is RuntimeError` (message unchanged); the no-leak test adds a real `identity_pb2.Role.Name(-1)` raise from inside `_resolve`.
- TDD red: `test_unexpected_exception_is_internal_and_names_the_class` FAILED — `None = <LogRecord: app.sso_auth … sso_auth.py, 152 …>.exc_info`.
- Files modified: `services/xstockstrat-agent/tests/test_sso_auth.py`
- Deviations: none

### Step 7 — service: sso_auth unexpected-error path uses log.exception [done] (unit 6+7)
- `app/sso_auth.py:152` `log.error` → `log.exception`, message/args/verdict byte-identical.
- TDD green: `test_sso_auth.py` 44 passed; full `pytest --cov=app --cov-fail-under=40` exit=0, 1041 passed, 89.70 %; ruff check/format clean. Captured log of the no-leak test shows 2 tracebacks (`RuntimeError: boom`, `ValueError: Enum Role has no name defined for value -1`) and the token/email/subject assertions still pass — the guard now covers traceback text (AC-6, FR-4).
- Files modified: `services/xstockstrat-agent/app/sso_auth.py`
- Deviations: none

### Step 8 — test: agent admin tools pinned to identity's wire encoding [done]
- `tests/test_client.py`: `test_admin_tools_read_identity_wire_roles` (`get_user`/`list_users` over the `get_user_response` golden → `["trader","viewer"]`) and `test_manage_user_set_roles_encodes_identity_wire_bytes` (request bytes == `0a02753112020203`).
- TDD: `N/A-escape (contract pin; RED is Step 1's serializer assertion against the same golden)`. Both cases PASSED and executed. Supplementary mutation (not committed): the `bec844e` identity GetUser bytes (`…1a14ffff…`) project roles `[]` through `_project_user` — the silent empty-roles bug the admin tools had.
- Green: `pytest --cov=app --cov-fail-under=40` exit=0, 1043 passed, 90.04 %; ruff check/format clean (own-line E501 docstring shortened).
- Files modified: `services/xstockstrat-agent/tests/test_client.py`
- Deviations: none

### Step 9 — test: /config-ui role decode/encode pinned to identity's wire encoding [done]
- New `services/xstockstrat-ui/src/lib/roleLabels.test.ts` (C-12 header): protobuf-es `fromBinary(GetUserResponseSchema / ListUsersResponseSchema, get_user_response)` → `[Role.TRADER, Role.VIEWER]`, `rolesLabel` → `'Trader, Viewer'`; `toBinary(SetUserRolesRequestSchema, …)` == `0a02753112020203`.
- TDD: `N/A-escape (contract pin; RED is Step 1's serializer assertion against the same golden)`. `vitest run src/lib/roleLabels.test.ts` → 3 tests passed (executed). Supplementary (orchestrator probe, round 3): protobuf-es decodes the `bec844e` identity bytes as roles `[-1, -1]`.
- Green: `pnpm run typecheck` OK; `pnpm run lint` exit 0 (file: no warnings); `pnpm run test:coverage` exit 0 — 107 files / 1147 passed, All files lines 85.75 %, `roleLabels.ts` 100 % lines; `check-duplication.py services/xstockstrat-ui/src` exit 0.
- Files modified: `services/xstockstrat-ui/src/lib/roleLabels.test.ts`
- Deviations: none

### Step 10 — docs: agent CLAUDE.md § SSO WARN and § Observability load-bearing logs [done]
- § SSO: unknown Resolve role number dropped + once-per-value WARN on `app.sso_mode`; § Observability: the SSO ERROR (traceback, never token/claims) and the WARN. TDD: N/A (docs).
- Verification: "Dropped unknown role number" ×2 in CLAUDE.md, matching `app/client.py:1646`; "Unexpected error authenticating an SSO token" on the load-bearing-logs line.
- Files modified: `services/xstockstrat-agent/CLAUDE.md`
- Deviations: none

- Final config-key wiring gate: `node scripts/check-config-wiring.mjs --final` exit=0 (only pre-existing `REPORTED:` findings in analysis/trading; none for identity/agent/ui — this feature declares no key).
- Status: in-progress → code-completed (10/10 steps).
- Review warnings: Step 1 file count (cohesive §C unit, not split — accepted); Step 5 private `_log_once` (D-11 trade-off — accepted); green-from-start pins Steps 4/8/9 executed with recorded output → [x].


## Session 2026-11-29 — sdd-execute integration (sequential)

- Merge-order gate: no entry for 371 → proceed.
- C-16 promotion (owner confirmed): `services/xstockstrat-identity/acceptance/fix-identity-role-enum.feature` (AC-1..AC-4), `services/xstockstrat-agent/acceptance/fix-identity-role-enum.feature` (AC-5, AC-6, AC-8), `services/xstockstrat-ui/acceptance/fix-identity-role-enum.feature` (AC-7), each tagged `@feature-371`; `@feature-043` suites untouched (no duplicate behaviour).
- Defect report sidecar stays `triaged` (`ref: feature:371-fix-identity-role-enum`); `/sdd-archiver` derives resolution at launch.
- Integration PR: https://github.com/davcs86/xstockstrat/pull/1644 (`feature/fix-identity-role-enum` → `main-dev`); CI watch subscribed.

## Session 2026-11-29 — sdd-execute
**Steps this session**: 1–10 (units 1+2, 4+5, 6+7)
**Progress**: 10 done / 10 total
**Stopped at**: all complete — integration PR open
**Next**: CI watch on PR 1644; owner-run staging acceptance after deploy

## Session 2026-11-30 (CI: feature status automation)

- Promotion PR #1648 merged to main
- Feature promoted and committed: f2ec333aa1bb6888af655faf03c1dee359627234
- Status updated: `code-completed` → `launched`
- Launched date: 2026-11-30
