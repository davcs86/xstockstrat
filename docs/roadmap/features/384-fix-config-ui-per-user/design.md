# Design: fix-config-ui-per-user

**Created**: 2026-12-01
**Rounds**: 4 (quick; termination: approved)
**Approved by**: user @ 2026-12-01 (scope widening sign-off recorded in context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

One-line gate change plus e2e coverage, in `xstockstrat-ui` only (Config UI, per-user scope — the consumer surface; Agent tools: none).

- `services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx:368`: `{user && (` becomes `{user && editGate === 'edit' && isNativeEnv && (` (D-1, D-6). `editGate` is computed at `:251-255`; `isNativeEnv` at `:246` (`nativeEnv` from `getNativeConfigEnv()`, `ConfigNamespaceView.tsx:26`). No helper, state, prop or shared `canEdit` const; copy and Actions cell unchanged (R-2, R-6, R-7).
- Tests (e2e only; vitest cannot render components — R-4): extend `e2e/config-ui/namespace-editor-admin-gate.spec.ts` with four per-user cases tracing to `@AC-1..4` (D-2). Helper `openPlatformNamespace(page, { user, env = 'staging' } = {})` (D-8). Every case asserts, in order, the scope badge `user:${TEST_USER_ID}` (`NamespaceEditor.tsx:354`) → the notice/banner → `Actions` trigger enabled/disabled (gate settled) → paragraph count (D-4, D-7), using one shared `SELF_SERVICE` regex. Reuse: `addAuthCookie`/`addAdminCookie`, `TEST_USER_ID`, `CONFIG_KEY_STUB_ROWS`, held-`/me` pattern (`spec.ts:52-71`), banner locator `/native environment is/i` (`env-gate.spec.ts:16`). No new fixtures. Do not assert Save-disabled (covered by `env-gate.spec.ts:10-21`).
- Fail-open (`/me` failure -> `edit`) untouched (D-3).
- The production default-landing redirect is NOT fixed here: filed as `docs/reports/2026-12-01-config-ui-default-landing-env-hardcoded-staging-defect.md`.

## Rejected Alternatives

- `R-1` Gate on `editGate !== 'readonly'` — renders while `/me` loads (flash), violates FR-1/@AC-3.
- `R-2` Reword/branch the paragraph per gate — more copy, no user value (C-18 YAGNI).
- `R-3` Treat `/me` failure as readonly — breaks deliberate 325 test `namespace-editor-admin-gate.spec.ts:73-85`; out of scope.
- `R-4` Vitest component test — node-env, `src/lib/**` only.
- `R-5` Defer the non-native-env case — leaves a known contradiction on the default production path (round-3 evidence).
- `R-6` Fold the per-user note into the non-native banner — reword/branch copy (R-2).
- `R-7` Shared `canEdit` const — Actions cell deliberately still opens the editor off-native (only Save disabled, `:187`); would encode two meanings.

## Open Risks

- [ ] `editGate` fails open when `/me` fails: a non-admin can still see the paragraph (BFF rejects the write) — accepted (D-3); no test asserts either outcome.
- [ ] Secret rows show Edit in per-user scope and Save rejects ("global-scope only", `:277-280`) — pre-existing, out of scope.
- [ ] Production default-landing redirect (non-native by default) — tracked in the filed defect report; `isNativeEnv` gate stays valid after that fix (O-13).
- [ ] The e2e harness native env is staging; only the `env=production` case exercises non-native — regression test for the redirect fix needs an `APPLICATION_ENV=production` harness.

## Constitution Rules Touched

- `C-10` — honored: both read-only causes (admin gate, env gate) suppress the paragraph at the one condition.
- `C-11`/`P-03` — honored: the widened scope was surfaced, evidenced, and signed off; the redirect defect is owned by a filed report.
- `C-14` — honored: consumer surface (Config UI, per-user scope) named; Agent tools none.
- `C-15` — honored: `@AC-1..4` (append-only), tests trace to them, red-before-green via non-vacuous anchors (D-4/D-7).
- `C-16` — honored: no existing `@AC-*` regressed; new scenarios promote later with native-env Givens.
- `C-18` — honored: inline condition, no helper/const; helper param reuses the existing env union (`src/lib/deploymentEnv.ts:7`).
- `P-04` — honored: D-6 settled only on explicit user sign-off.
- `F-04` — honored: all cited symbols verified in round 2/4.

## Business Rules Touched (C-16)

- PRESERVE `@AC-1 @feature-325` (`services/xstockstrat-ui/acceptance/fix-ui-gating-gaps.feature`) — non-admin keeps the "Admin only" notice and gets no Edit.
- PRESERVE `@AC-14`, `@AC-2 @feature-219` (`config-ui-usability.feature`) — scope control and URL state untouched.
- PRESERVE `@AC-10/11/12 @feature-219` — edit form not remounted; admin save path unchanged.
- PRESERVE `@AC-10 @feature-296` (`docs/sdd/business-rules/platform.feature`) — FQN/relative-key behavior unchanged.
- No CHANGE.
