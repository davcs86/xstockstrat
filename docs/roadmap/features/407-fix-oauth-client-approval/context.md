# Context Log: fix-oauth-client-approval

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-12-26 (/sdd-triage)

- Bug reported by a code review, handed over from another session; confirmed by reading
  `services/xstockstrat-agent/app/oauth_server.py` (identical on `main` and `main-dev`). Not exercised against a
  running system; no incident known.
- Severity: SEV-2 (assigned at triage; the finding carried none)
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenarios), context.md
- Affected services: xstockstrat-agent, xstockstrat-ui, xstockstrat-config
- Root cause hypothesis: known — see product-spec.md
- Recommended design depth: full → `/sdd-design fix-oauth-client-approval` (rationale: three affected services,
  two of them the named consumer surfaces; a config-key change)
- Development branch: feature/fix-oauth-client-approval

### Owner decisions (2026-12-26, in session)

- **Route**: Track C on `main-dev`, shipped to `main` by promotion. T-4 would route a production SEV-2 to Track A;
  the owner chose Track C. A `hotfix/*` branch is the fallback only if the promotion stalls.
- **Closed defaults**: taken — an empty `oauth.allowed_redirect_uris` refuses registration; config migration and
  rollout note required.
- **UI**: the approval screen is built in the SvelteKit UI (feature 391), under `src/routes/auth/`.

### Deviations

- **No defect report file.** `/sdd-triage` expects `--from-report docs/reports/<…>-defect.md`. None was written:
  the repository is public and the finding is tracked in a private security advisory. There is no `.status`
  sidecar to stamp (T-5 skipped).
- **Disclosure rule for every later artifact, commit and PR of this feature**: state what the code does after the
  fix; do not describe how the earlier behaviour could be used.

### Carry into design

- Design goal: no proto or `identity` change, so the fix runs against the Node identity on `main` and the Go
  identity on `main-dev`. Unverified: whether the agent's existing client lookup returns the application's name.
- Browser binding and expiry alone do not meet AC-1; the approval step or the closed allow-list does.
- The config migration number can collide with open PR #1726 (config service Go rewrite).
- Open PR #1748 touches the UI from the rewrite's branch; the screen may need to be built on top of it.
- Pieces to build on: `src/routes/auth/oauth-login/`, `src/lib/server/sameOrigin.ts`, `src/lib/server/oauthCallback.ts`.

## Session 2026-12-26 — sdd-design (in progress)

- Branch: `feature/fix-oauth-client-approval` created from the triage commit (the triage PR #1754 into `main-dev`
  carries the same four files).
- Phase 0 Recon: wrote recon.md (agent, ui, config; identity read-only).
- Phase 1 round 1: register in debate.md (D-1..D-11, R-1..R-6, O-1..O-14).

### Owner decisions at the round-1 gate (2026-12-26)

- **Run round 2** with the round-1 objections folded in.
- **Remove `/auth/oauth-login`** (closes O-13): a signed-out person signs in at `/auth/login` (password or SSO,
  "Remember me" included) and returns to the approval page. This departs from recon's Recommended Scope item 4 and
  from what feature 391 built for that page; reason: a public path has no session refresh and no SSO (R-1).
- **C-16 sign-off (closes O-5)**: the owner signs off changing agent `@AC-32` and `@AC-42` (feature 345,
  `services/xstockstrat-agent/acceptance/authelia-sso.feature:85,92`): each gains the precondition that
  `oauth.allowed_redirect_uris` holds the client's redirect URI and the step that the person allows the
  application; the token outcome stays.
- Phase 1 round 2: D-12..D-18, R-7; O-1..O-14 closed except none; O-15..O-20 raised (O-18, O-20 open, non-blocking).
- Round-2 gate (owner, 2026-12-26): **run round 3** so the round-2 additions (D-12, D-13, wording) are attacked too.
- Owner instruction during round 3 (2026-12-26): "Loop until the design is clean" — taken as the approval
  condition: rounds continue without a gate until the adversary returns no blocking objection, within the five-round
  cap. *(Orchestrator's reading; the owner did not word it as an approval.)*
- Phase 1 round 3: D-19, D-20, R-8; O-21..O-24 raised and closed (text and precision edits). Adversary verdict:
  clean, no Floor breach, no register violation.

## Session 2026-12-26 — sdd-design

- Phase 0 Recon: wrote recon.md (services: agent, ui, config; identity read-only; key reuse patterns: the signed
  `txn` helpers, the UI's SSO transaction cookie pattern).
- Phase 1 Grilling: 3 rounds (full). Chosen approach: a session-gated UI page `/auth/oauth-approve` and one
  same-origin `POST /oauth/approve` on the agent as the only code issuer, with a per-request binding cookie and a
  600 s signed lifetime. Rejected: keeping the public sign-in page; agent-rendered page; UI-issued code.
- Constitution rules touched: C-01, C-05, C-07, C-08, C-10, C-12..C-18, F-01, F-04, F-07, P-01, P-02, P-04, P-06.
  Floor breaches: none.
- Status: draft → design-approved.

### Open Threads (from design.md Open Risks)

- Real-browser verification on dev through the ingress (password and SSO) — final step.
- Allow-list value for Claude.ai confirmed on dev — rollout step 1.
- O-18, O-20, deactivated-user window, `aud` reliance on identity, Starlette version, local compose, migration
  number — accepted and documented; see design.md.

## Session 2026-12-26T20:14Z — sdd-spec

- Tree: `feature/fix-oauth-client-approval@e894238 ≡ origin/feature/fix-oauth-client-approval (merged origin/main-dev@8890c5a)`.
  The preflight merged `origin/main-dev` (six CI and docs files, none in the affected services) and pushed the merge.
- Generated implementation-spec.md with 19 steps. Status → implementation-ready.
- Discovery was done inline (recon.md present; no subagent digests): only what recon did not cover was read.
- Key codebase findings:
  - Agent tests run in this container (`uv sync --extra dev --frozen`; baseline `tests/test_oauth.py` +
    `tests/test_sso_routes.py` 42 passed). `A/tests/test_oauth.py:141-153` expects 201 with an empty allow-list,
    so the registration change and its test land together (Steps 3+4).
  - A signed `txn` is always `4k + 65` characters long, so the design's boundary pair 2045 / 2049 is the pair
    around the 2048 cap (Step 6).
  - Node reads the agent's `txn` as it is (padded urlsafe base64, `\uXXXX` escapes): checked with a `txn` signed
    by `_sign_txn` (Step 9).
  - Removing `/auth/oauth-login` also touches `U/src/lib/server/sessionHandle.test.ts:116`, which the design's
    change list did not name (Step 13).
  - `ssoTxn.ts` is at `U/src/lib/server/ssoTxn.ts` (recon wrote `src/lib/ssoTxn.ts`).
  - Stored wiring set: no running Docker daemon and no `migrate` here, so Step 14 uses the CI-artifact procedure
    of feature 390. Config migration `068` is free on every fetched `origin/*` ref.
  - UI: `node_modules` is absent in this checkout; no UI command was run at spec time.
- Spec-level choices S-1..S-10 are listed in implementation-spec.md (names, vector file shape, on-screen text,
  three agent units, no config test step, Step 19 by a person). Two depart from the design's wording and are
  recorded here (ledger fails 2026-08-05):
  - The design's test table is realised as three agent units and a new file `tests/test_oauth_approve.py`;
    no test it lists is dropped.
  - The vector file gains `binding_value` (its SHA-256 is every case's `bind`), so the agent suite can post a
    vector through `POST /oauth/approve`. D-17's four cases and literals are unchanged.

### Open Threads (sdd-spec)

- [ ] `acceptance.feature` has no `@FR-N` tags and `product-spec.md` has no `FR-N` list (C-15 asks for both;
  sibling bug features 404–406 carry them). Not changed here — for `/sdd-review fix-oauth-client-approval impl-spec`
  or the owner to settle.
- [ ] Step 19 needs the owner: which deployment (homelab `staging` from this branch by `deploy-homelab.yml`
  dispatch, or after the integration PR and before `/promote`) and who runs the browser checks.
- [ ] Step 14: re-derive the migration number when the step is written and before the integration merge (PR #1726).
- [ ] On-screen sentences of the approval page (S-4) are the planner's wording; the owner may reword them before
  Step 11.

## Session 2026-12-26 — sdd-review impl-spec (advisory)

- Tree: feature/fix-oauth-client-approval@12424ea0.
- Result: 8 failures, 13 warnings (advisory — did not block). All eight failures were corrected in the spec before
  execution started (the spec is immutable only once execution begins, F-09):
  - Step 7: the approval-page URL is built only after the `txn` integrity check — [x] fixed in the spec
  - Step 13: the reference grep excludes the negative test cases — [x] fixed
  - Steps 11, 12, 13: the no-JavaScript project is selected with `pnpm exec playwright test --project=no-js` — [x] fixed
  - Step 19: runs after the integration merge on homelab `staging`, so migration `068` is applied only once its
    number is final; runnable checks added — [x] fixed
  - C-15: `FR-1..FR-3` added to product-spec.md and `@FR-N` tags to acceptance.feature (no `@AC` renumbered) — [x] fixed
- Warnings folded in: explicit coverage command in Steps 4, 6, 8; Step 14 two-commit rule (F-05); Step 18 change
  comment; Step 1 config-line wording; "today" clauses removed from Steps 4 and 6.
- Warnings carried into execution:
  - Step 10 / Step 12: the UI coverage threshold (40, `vitest.config.ts`) is enforced by `pnpm run test:coverage`, not restated — [ ] unaddressed
  - Step 13 touches 10 files (mostly deletions) — [ ] unaddressed
  - Step 15 publishes two remaining limits (deactivated-person window; reliance on identity not writing `aud`) — owner's call — [ ] unaddressed
- Overlap findings: no migration, proto or config-key collision. `scripts/config-wiring-stored.json` is also
  regenerated by feature 330 (in progress): whichever merges second regenerates it.
- Departure from the triage template (fails 2026-08-05): the Track C template has no `FR-N`; added here because
  C-15 has no bug exemption.

## Session 2026-12-26 — sdd-execute (sequential)

- Standing authorization: the owner asked to "implement it until the end" (2026-12-26). Taken as the mode-entry and
  per-feature confirmation; checkpoint reports are printed without a gate unless something needs a decision.
  *(Orchestrator's reading of the instruction.)*
- Tooling setup (steps 1–18): uv ✓ 0.11.32 · agent deps ✓ (`uv sync --frozen`) · ruff/pytest ✓ (uv) · pnpm ✓ 9.15.9 ·
  node v22.24.0 (pin is 24 — see the UI steps) · Chromium ✓ pre-provisioned · database: none (migration verified offline).

### Step 1 — docs: settle the product spec [done]
- Fix Scope settled, `## Consumer Surface(s)` added, the config line reworded. TDD: N/A (docs).
- Files modified: `product-spec.md`
- Deviations: none

### Step 2 — test: shared `txn` vectors and CI path filters [done]
- Vector file written with the agent's own `_sign_txn`; both CI path filters list it. Verification: `vectors ok`, 2 filter hits. TDD: N/A (data).
- Files modified: `scripts/testdata/oauth-txn-vectors.json`, `.github/workflows/ci.yml`
- Deviations: none

### Steps 3+4 — registration refuses a redirect URI that is not on the allow-list [done]
- `register` checks every URI against the list only; an empty list refuses all. AC-7 red: `test_ac7_register_refused_while_no_redirect_uri_is_allowed` and `test_register_rejects_non_https` failed (2 failed, 9 passed) → green: 11 passed; full suite 1077 passed, coverage 90.19 % (≥ 40).
- Files modified: `services/xstockstrat-agent/app/oauth_server.py`, `services/xstockstrat-agent/tests/test_oauth.py`
- Deviations: none

### Steps 5+6 — the authorization request carries a name, a lifetime and a browser binding; the callback issues nothing [done]
- `authorize` signs `client_name`, `exp` and `bind`, caps the signed length at 2048, sets the binding cookie and redirects to the approval page; `callback` verifies the `txn` and redirects, reading no session. AC-1 red: 13 failed, 29 passed (incl. `test_ac1_callback_issues_nothing_and_leads_to_the_approval_page`) → green: 42 passed; full suite 1090 passed, coverage 91.10 % (≥ 40).
- Files modified: `services/xstockstrat-agent/app/client.py`, `app/oauth_server.py`, `app/tool_metrics.py`, `tests/conftest.py`, `tests/test_oauth.py`
- Deviations: none. Note: `conftest.py` also gained `decode_txn`, used by `start_authorization` (same step file).

### Steps 7+8 — `POST /oauth/approve`, the only place a code is issued [done]
- New route (wrapped in `_legacy_only`) applies the design's rows in order: integrity → origin → expiry → binding → decision → deny → session → code. AC-2..AC-6 red: 51 failed, 20 passed (no route) → green: 113 passed in the four OAuth files; full suite 1145 passed, coverage 91.30 % (≥ 40). Stub-call count unchanged (72).
- Files modified: `services/xstockstrat-agent/app/oauth_server.py`, `app/main.py`, `app/client.py`, `tests/conftest.py`, `tests/test_sso_routes.py`; created `tests/test_oauth_approve.py`, `tests/test_oauth_txn_vectors.py`
- Deviations: see Deviation Log D-1 (mode set on the snapshot in place, not through the `install` closure).

### Steps 9+10 — UI helpers that read a `txn` and build the approve URL [done]
- `oauthApproval.ts` (`readOauthTxn`, `agentApproveUrl`) and the `/auth/oauth-approve?` prefix in `safeRedirect`. AC-5 red: the helper test file failed to import and the new accept case failed → green: 60 passed in the three files; U-CHECK: lint clean, typecheck 0 errors, 1300 passed / 2 skipped, statements 94.4 %. The sealed SSO cookie for a 2048-character `txn` stays under 4,096 bytes.
- Files modified: `services/xstockstrat-ui/src/lib/server/oauthApproval.ts` (new), `oauthApproval.test.ts` (new), `safeRedirect.ts`, `safeRedirect.test.ts`, `ssoTxn.test.ts`
- Deviations: none. Tooling note: Node v22.24.0 here (the pin is 24); the unit suite and typecheck run on it, CI runs 24.

### Steps 11+12 — the approval page `/auth/oauth-approve` and the frame header [done]
- Session-gated page (load only) with two plain forms posting to the agent; HTML under `/auth/` carries `frame-ancestors 'none'`. AC-1/2/3/5 red: the load test could not import the route (no tests ran) → green: 10 passed; U-CHECK: lint clean, typecheck 0 errors, 1310 passed / 2 skipped, statements 94.4 %; Playwright `e2e/oauth-approve.spec.ts` 12 passed (chromium); project `no-js` 15 passed.
- Files modified: `src/routes/auth/oauth-approve/+page.server.ts`, `+page.svelte`, `page.server.test.ts` (new), `src/hooks.server.ts`, `e2e/oauth-approve.spec.ts` (new), `e2e/nojs.spec.ts`, `e2e/helpers/auth.ts`, `e2e/fixtures/INVENTORY.md`
- Deviations: see Deviation Log D-3 (Playwright command form; the tampered-request case uses another signing key).

### Step 13 — remove `/auth/oauth-login` [done]
- Route files, `oauthCallback.ts` (+test), `e2e/oauth-login.spec.ts` and the public-path entry removed; the comment and the on-screen step updated. Red: `gates the OAuth approval page and the removed authorization page` failed (1 failed, 53 passed) → green; U-CHECK: lint clean, typecheck 0 errors, 1295 passed / 2 skipped, statements 94.39 %; Playwright (approval page, `auth.spec.ts`, `e2e/accounts`) 84 passed; `no-js` 15 passed. Reference grep: none outside the two negative test files.
- Files modified: as listed in the step (6 deleted, 4 modified)
- Deviations: none (same Playwright command form as D-3).

### Step 14 — migration: description of `agent` / `oauth.allowed_redirect_uris` [first commit; step still pending]
- `068_agent_redirect_allowlist_description.{up,down}.sql` written; offline checks pass (old text matches `041` byte for byte: 1 hit; the up guards on it: 1; no value/default/INSERT/DELETE: 0; the down swaps the two texts). `config-wiring.test.mjs` passes, `--doc-check` exit 0, step-time wiring gate exit 0. `--final` reports `STALE-STORED` (expected until the stored set is regenerated by CI). TDD: N/A (SQL).
- Files modified: `services/xstockstrat-config/migrations/068_*.sql`
- Deviations: Deviation Log D-4 (the stored-set commit follows the integration PR's first CI run).

### Step 15 — docs: agent docs [done]
- `oauth.md` (intro, route table, new Approval section with the answer table, five routes), `CLAUDE.md` (one sentence, the key row verbatim from migration 068), AGENT-6 refreshed. Verification: 6 `oauth/approve` mentions, 0 stale phrases, agent suite 1145 passed. TDD: N/A (docs).
- Files modified: `services/xstockstrat-agent/docs/oauth.md`, `CLAUDE.md`, `docs/context-constitution.md`
- Deviations: none. The review's carried warning stands: the Approval section names two remaining limits (deactivated-person window; reliance on identity not writing `aud`) — owner's call.

### Step 16 — docs: runbooks, rollout and the config key table [done]
- `mcp-tools.md`: route row, flow steps 2–4, five routes, the Claude Code refusal text, the key row, and the subsection "Rollout of the approval step (feature 407)"; pointer in `authelia-sso-cutover.md`; `config-governance.md` row verbatim from migration 068. Verification: 0 stale phrases, both `auth_callback` URIs still listed, `--doc-check` exit 0, agent suite 1145 passed. TDD: N/A (docs).
- Files modified: `docs/runbooks/mcp-tools.md`, `docs/runbooks/authelia-sso-cutover.md`, `docs/patterns/config-governance.md`
- Deviations: none

### Step 17 — docs: UI docs [done]
- `services/xstockstrat-ui/CLAUDE.md` (hooks row, two new rows, `AGENT_PUBLIC_URL` line), `frontend-auth.md` (hooks row, the approval row, public list, `safeRedirect` sentence), `nextjs-frontends.md` (public list). Verification: 0 mentions of the removed page or helper; the new page and header named. TDD: N/A (docs).
- Files modified: `services/xstockstrat-ui/CLAUDE.md`, `docs/patterns/frontend-auth.md`, `docs/patterns/nextjs-frontends.md`
- Deviations: none

### Step 18 — docs: the two signed-off changes to durable agent rules (C-16) [done]
- `@AC-32` and `@AC-42` (feature 345) each gain the allow-list precondition, the allow step and the change comment; outcome lines and tags untouched. Verification: one file changed, 0 outcome or tag lines in the diff, 4 mentions of "allows the application". TDD: N/A (docs).
- Files modified: `services/xstockstrat-agent/acceptance/authelia-sso.feature`
- Deviations: none

### Integration PR opened early (2026-12-26)
- PR #1756 (`feature/fix-oauth-client-approval` → `main-dev`) opened with Steps 14 (stored-set commit) and 19
  (real-browser verification) still open: Step 14 needs this PR's CI artifact (Deviation Log D-4) and Step 19 runs
  after the merge (spec S-8). Status stays `in-progress` until both are done.
- Not yet done, pending the owner's confirmation (P-04; durable suites change only with sign-off): promotion of
  `@AC-1..@AC-7` into the durable business-rule suites (C-16).
- PR #1754 (triage docs → `main-dev`) is superseded by #1756, which carries the same files.

### Step 14 — migration: description of `agent` / `oauth.allowed_redirect_uris` [done]
- Second commit: `scripts/config-wiring-stored.json` taken byte for byte from the `config-wiring-stored` artifact of PR #1756's CI run (two description fields and `inputs_sha256` changed; the fresh dry-run file is identical, so not committed). Verification: 2 rows carry the new text; `config-wiring.test.mjs` passes; `--final` no longer reports `STALE-STORED`; `--doc-check` exit 0.
- Files modified: `scripts/config-wiring-stored.json`
- Deviations: D-4 (ordering).

## Session 2026-12-26 — scenario promotion (C-16)

- Owner asked for the promotion (2026-12-26, after PR #1756 merged). Plan by `scenario-promoter`: `@AC-2..@AC-7` →
  `services/xstockstrat-agent/acceptance/fix-oauth-client-approval.feature` (new); `@AC-1` (agent and UI in one
  `Then`) → `docs/sdd/business-rules/platform.feature`, whole. No duplicate, overlap or conflict; no UI or config
  suite file (no scenario asserts UI-only or config-only behaviour). Each keeps its `@AC`/`@FR` tags and gains
  `@feature-407`. Agent `@AC-32`/`@AC-42` (feature 345) untouched.

## Session 2026-12-26 — sdd-execute (close-out)
**Steps this session**: 1–18 done, 19 skipped
**Progress**: 18 done / 1 skipped / 19 total
**Stopped at**: all complete
- Step 19 — verification in a real browser through the ingress [skipped]: homelab `staging` runs `auth.mode` `oidc`
  (built-in OAuth routes answer 404). Owner decision 2026-12-26: accept the automated coverage and waive the step
  (Deviation Log D-5). Still unverified: the binding cookie on a real form post through the ingress, and the
  Claude.ai redirect URIs for registration in `local`/`both`.
- The staging allow-list was set by the owner (read back: both Claude.ai URIs); it is dormant while the mode is `oidc`.
- Config wiring `--final`: exit 0, no `STALE-STORED` (run after the stored-set commit).
- Integration PR #1756 merged into `main-dev` (bf6eab57) on the owner's instruction; triage PR #1754 closed as superseded.
- Review warnings: UI coverage threshold (enforced by `pnpm run test:coverage`) — [x]; Step 13 file count — [x];
  Step 15's two published limits — left as written, owner informed — [x].
- Status: in-progress → code-completed.
