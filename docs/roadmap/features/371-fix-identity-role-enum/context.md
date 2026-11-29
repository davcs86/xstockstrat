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

