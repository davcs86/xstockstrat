# Debate Register: fix-config-ui-per-user

**State**: approved
**Mode**: quick
**Rounds run**: 4 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-01 | /sdd-design | 5 | 4 | 6 | 8 | 0 | yes |
| 2 | 2026-12-01 | /sdd-design | 3 | 3 | 0 | 4 | 0 | yes |
| 3 | 2026-12-01 | /sdd-design | 0 | 0 | 0 | 0 | 0 | no (user-requested; proposer-only, no adversary pass; new reachability evidence recorded under O-10) |
| 4 | 2026-12-01 | /sdd-design | 0 | 0 | 1 | 4 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Gate the paragraph inline on `editGate === 'edit'` (`{user && editGate === 'edit' && (`); no helper, state or prop; copy unchanged | `NamespaceEditor.tsx:251-255,368` | settled |
| D-2 | 1 | Test at e2e only, extending the 325 spec `namespace-editor-admin-gate.spec.ts` (vitest cannot render components); no new fixtures | `services/xstockstrat-ui/CLAUDE.md` § Testing; `e2e/fixtures/INVENTORY.md:12-14,66` | settled |
| D-3 | 1 | `editGate` fail-open (`/me` failure → `'edit'`) stays untouched; recorded as Open Risk | `NamespaceEditor.tsx:249-255`; product-spec Out of Scope | settled |
| D-4 | 1 | Every per-user test asserts a positive scope anchor (badge `user:${TEST_USER_ID}` `NamespaceEditor.tsx:354` or "my overrides" `aria-pressed`) before any count-0 assertion; one shared `SELF_SERVICE` regex constant used by all three cases; @AC-1 order: scope anchor → notice visible → paragraph count 0; @AC-3 anchors on the disabled Actions trigger while `/me` is held | adversary O-1/O-4/O-5 | settled |
| D-5 | 1 | `openPlatformNamespace(page, { user }: { user?: string } = {})` builds the query (env literal stays in one place); acceptance.feature Given text reconciled to the test fixtures (`/config-ui/platform`, `TEST_USER_ID`); `/me` mechanism recorded as the real Next route deriving `isAdmin` from JWT roles (`src/app/api/auth/me/route.ts:6-15`, `auth.ts:106`) | adversary O-3/O-6/O-7 | settled |
| D-6 | 2 | Resolve O-2 inside this fix: gate becomes `{user && editGate === 'edit' && isNativeEnv && (` (`isNativeEnv` `NamespaceEditor.tsx:246`, `nativeEnv` `ConfigNamespaceView.tsx:26`); FR-1, Problem Statement, Expected and Consumer Surface amended together; append `@AC-4 @FR-1 @regression` with Given "the deployment's native environment is staging". **Pending user scope sign-off (O-10).** | `NamespaceEditor.tsx:187,246,359-366`; `env-gate.spec.ts:10-21` | settled (user sign-off 2026-12-01, context.md) |
| D-7 | 2 | Amends D-4: every case also asserts `Actions` trigger `toBeEnabled()` (gate settled to 'edit') before the count-0 assertion on edit-gated cases; order = scope badge → banner/notice → Actions enabled → count 0 | `NamespaceEditor.tsx:162,164`; adversary O-9 | settled |
| D-8 | 2 | Amends D-5: `openPlatformNamespace(page, { user, env = 'staging' }: { user?: string; env?: 'staging'\|'production' } = {})`; reuse the existing env union (`src/lib/deploymentEnv.ts:7`) | adversary O-12 | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Gate on `editGate !== 'readonly'` | Renders while `/me` loads → flash then disappear for non-admins; violates FR-1/@AC-3 | locked |
| R-2 | 1 | Reword/branch the paragraph per gate | More copy and branching, no user value (read-only notice already says it); YAGNI (C-18) | locked |
| R-3 | 1 | Treat `/me` failure as readonly (fix fail-open) | Breaks deliberate 325 test `namespace-editor-admin-gate.spec.ts:73-85`; out of scope | locked |
| R-4 | 1 | Vitest component test | Vitest is node-env, scoped to `src/lib/**`; cannot render components | locked |
| R-5 | 2 | Defer the non-native-env case (narrow FR-1, file follow-up defect) | Leaves a known contradiction on the same line for a second triage cycle; fix is one `&&` term (C-10) | locked |
| R-6 | 2 | Fold the per-user note into the non-native banner | Reword/branch copy — R-2 | locked |
| R-7 | 2 | Shared `canEdit = editGate==='edit' && isNativeEnv` const for Actions cell and paragraph | Actions cell deliberately still opens the editor on non-native env (only Save disabled, `:187`); one const would encode two meanings (C-18 false DRY) | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Absence tests could pass vacuously if `user` resolved to '' (P-06/C-15) | yes | closed @ round 1 (D-4) |
| O-2 | 1 | Non-native env (`!isNativeEnv`, `:359-366`) still shows "Editing your own…" under "edits are rejected" — even for admins (P-03/C-11; fails.md:316 pattern) | yes | open — resolved by D-6 pending user sign-off (O-10) |
| O-3 | 1 | acceptance.feature Givens (alice/root, `/config-ui/ui`) don't match test fixtures (C-15) | no | closed @ round 1 (D-5) |
| O-4 | 1 | Text-count-0 assertions go silent if copy changes | no | closed @ round 1 (D-4) |
| O-5 | 1 | Assertion ordering in @AC-1/@AC-3 | no | closed @ round 1 (D-4) |
| O-6 | 1 | Mis-stated `/me` mock assumption | no | closed @ round 1 (D-5) |
| O-7 | 1 | Raw query-string helper param duplicates the env literal (C-18) | no | closed @ round 1 (D-5) |
| O-8 | 1 | Fail-open residual + "self-service" wording vs admin-only BFF | no | closed @ round 1 (D-3; Open Risk) |
| O-9 | 2 | @AC-4 test could pass vacuously during `/me` loading (P-06/C-15) | yes | closed @ round 2 (D-7) |
| O-10 | 2 | Scope growth beyond triaged report: spec amendments + user sign-off recorded in context.md (P-03/P-04). Round 3 evidence: on a production deployment `/config-ui` redirects to `env=staging` (`config-ui/page.tsx:9`), non-native (`deploymentEnv.ts:8`), so the contradiction is on the default prod path, not deep-link only | no | closed @ round 4 (user signed off widened scope; context.md) |
| O-11 | 2 | @AC-4 Given embeds harness fact "e2e env = staging"; must be a business-rule Given, tagged @regression | no | closed @ round 2 (D-6) |
| O-12 | 2 | Helper signature change must be a new D-n, not a silent edit | no | closed @ round 2 (D-8) |
| O-13 | 4 | Is `&& isNativeEnv` a symptom-fix that a later redirect fix makes dead (C-18)? No — non-native view stays reachable via deep link/bookmark, `NamespaceSelect`, and the e2e harness (`env-gate.spec.ts:6-7,14`); banner `:359` exists for that state | no | closed @ round 4 (adversary verified; do not re-raise) |
| O-14 | 4 | @AC-1..3 Givens must name "the deployment's native environment"; alice/root + `/config-ui/ui` still to reconcile (C-15/C-16 promotion trap) | no | closed @ round 4 (applied to product-spec.md / acceptance.feature) |
| O-15 | 4 | FR-1 wording: state `editGate === 'edit'` AND native env literally (not "can edit"; R-7) | no | closed @ round 4 (applied to product-spec.md / acceptance.feature) |
| O-16 | 4 | Prod default-landing redirect defect (`config-ui/page.tsx:9`, `ConfigNamespaceView.tsx:23` also `[namespace]/page.tsx`, `navGroups.tsx:95`, `PlatformHeader.tsx:90`, `audit/page.tsx:101`) needs an owned defect report in `docs/reports/` (P-03), regression test needs a harness with `APPLICATION_ENV=production` | no | closed @ round 4 (filed docs/reports/2026-12-01-config-ui-default-landing-env-hardcoded-staging-defect.md) |

## Reopen Petitions

| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
