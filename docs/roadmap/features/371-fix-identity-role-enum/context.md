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
  - Step 1: 8 files (>5) — cohesive §C unit with Step 2; split only if review asks (C-18) — [ ] unaddressed
  - Step 4: name the test-local `mock_grpc` / `mock_stub` fixtures in the commit/PR evidence — [ ] unaddressed
  - Step 5: cross-module use of private `sso_mode._log_once` (C-18) — recorded trade-off D-11/R-2; keep — [ ] unaddressed
  - Steps 4 (AC-1), 8, 9: green-from-start pins (`N/A-escape`) — verification output must show the pinned cases executed (P-06) — [ ] unaddressed
- Overlap findings (WARN, file-level, no FAIL): `services/xstockstrat-agent/app/client.py` + `tests/test_client.py` with 322-fix-retired-surface-proto-cleanup; `.github/workflows/ci.yml` with 324-fix-ci-enforcement-gaps and 357-fix-portfolio-internal-position (different hunks); `services/xstockstrat-agent/CLAUDE.md` with 331-fix-agent-mcp-transport-fallthrough. No migration / proto field / config key collision; no merge-order.md row required (rebase-only).
