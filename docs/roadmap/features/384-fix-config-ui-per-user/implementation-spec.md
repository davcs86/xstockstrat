# Implementation Spec: fix-config-ui-per-user

**Status**: `complete`
**Created**: 2026-12-01
**Feature**: `docs/roadmap/features/384-fix-config-ui-per-user/feature.md`
**Total Steps**: 2
**Feature Branch**: `feature/fix-config-ui-per-user`

---

## Execution Summary

One consumer surface (Config UI, per-user scope, `xstockstrat-ui`; Agent tools: none, per product-spec). Step 1 applies the single gate change (design D-1/D-6: `{user && editGate === 'edit' && isNativeEnv && (`); Step 2 extends the 325 e2e spec with four per-user cases (D-2, D-4, D-7, D-8). No proto, migration, config key, env var or port change. Frontend service: C-08 pairing is not mandated, but the test step is paired and authored to fail first against the pre-Step-1 tree (P-06; `/sdd-execute` runs Step 2's spec before Step 1 to capture RED).

Step order is service then test so each step passes its own Verification on a tree holding only earlier steps (F-05): Step 1 is lint/typecheck-verifiable alone; Step 2 is green only after Step 1. No atomic unit (§C): Step 1 changes no signature, so no call site or test breaks; no `**Lands with**`.

## Scenario Coverage (C-15)

| Scenario | Step |
|---|---|
| `@AC-1` non-admin sees only the read-only notice | Step 2 |
| `@AC-2` admin still sees the self-service paragraph | Step 2 |
| `@AC-3` hidden while `/me` is loading | Step 2 |
| `@AC-4` hidden on a non-native env, even for an admin | Step 2 |

## Step Dependencies

- Step 2 requires Step 1: the four cases assert the gated render; `@AC-1`, `@AC-3` and `@AC-4` are RED until Step 1 lands (`@AC-2` is a positive guard and stays green both before and after).
- Open Risks carried from design.md, no step coverage by design: `/me` fail-open (D-3, no test asserts either outcome); secret-row Edit in per-user scope (pre-existing); production default-landing redirect (separate defect `docs/reports/2026-12-01-config-ui-default-landing-env-hardcoded-staging-defect.md`; its regression test needs an `APPLICATION_ENV=production` harness, not this feature).
- Consumer surface: Config UI is reached by Step 1 (component) and proven by Step 2. Agent tools: none; no deferred surface.

---

### Step 1 — service: gate the per-user self-service paragraph

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx` — modify (one condition at `:368`)

**Reviewers**: `xstockstrat-ui` owner — config mutation safety, environment (`production`/`staging`) scope correctness, analytics display accuracy, Connect-RPC call safety

**Codebase Evidence** (re-verified on origin/main-dev b2e28e31):
- `grep -n "isNativeEnv\|editGate" "services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx"` → `isNativeEnv = env === nativeEnv` at `:246`; `editGate` computed at `:251-255` (`meLoading ? 'loading' : currentUserId && !isAdmin ? 'readonly' : 'edit'`); non-native banner `{!isNativeEnv && (` at `:359`; the fix site `{user && (` at `:368` wrapping the `<p>` "Editing your own per-user overrides … Per-user config is self-service" (text at `:371-376`); read-only notice `editGate === 'readonly' && <CardNotice>Admin only: read-only view</CardNotice>` at `:384`.
- `isNativeEnv` and `editGate` are both in scope at `:368` (same function component body); `nativeEnv` prop is supplied by the only caller `ConfigNamespaceView.tsx` (`getNativeConfigEnv()`, `src/lib/deploymentEnv.ts:7`). No prop/signature change, so no other call site is affected.
- Existing pattern: sibling gate `{!isNativeEnv && (` at `:359`; read-only notice gated inline on `editGate === 'readonly'` at `:384`.

**TDD**: red-green required (paired test: Step 2)

**Covers**: —

**Instructions**:
1. In `NamespaceEditor.tsx` replace the line `{user && (` at `:368` with `{user && editGate === 'edit' && isNativeEnv && (`. Change nothing else: no helper, state, prop, shared `canEdit` const, copy change, or Actions-cell change (rejected R-1, R-2, R-6, R-7; D-1, D-6).
2. Do not touch `editGate` computation (fail-open stays, D-3).
3. Comments: add none (CLAUDE.md behavior 5).

**Verification**:
```bash
cd services/xstockstrat-ui && grep -n "{user && editGate === 'edit' && isNativeEnv && (" "src/app/config-ui/[namespace]/NamespaceEditor.tsx" && pnpm run typecheck && pnpm run lint
```
Expect exactly one grep hit, and a clean typecheck and lint.

---

### Step 2 — test: per-user paragraph gating e2e cases

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/e2e/config-ui/namespace-editor-admin-gate.spec.ts` — modify (extend the 325 spec; 98 lines today)

**Reviewers**: `xstockstrat-ui` owner — config mutation safety, environment (`production`/`staging`) scope correctness, analytics display accuracy, Connect-RPC call safety

**Codebase Evidence**:
- `namespace-editor-admin-gate.spec.ts` (confirmed): imports `addAdminCookie, addAuthCookie` from `../helpers/auth` and `CONFIG_KEY_STUB_ROWS, listKeysStubBody, setConfigStubBody` from `../fixtures` (`:2-3`); `openPlatformNamespace(page)` at `:11-20` (stubs `ListKeys`, `page.goto('/config-ui/platform?env=staging')`, returns the `tradingState` row); held-`/me` pattern in the test "the Actions trigger is disabled until the admin bit settles" (`:52-71`: `page.route(AUTH_ME, async (route) => { await held; await route.continue(); })` before `addAdminCookie`); `AUTH_ME = '**/api/auth/me'`.
- `TEST_USER_ID = 'test-user-001'` in `e2e/fixtures/users.ts:9`; the JWT cookies carry `user_id: TEST_USER_ID` (`signTestJwt` default user, `e2e/helpers/auth.ts:30-35`; `addAuthCookie`/`addAdminCookie` at `:100`/`:105`). Per-user scope resolves only when `?user=` equals the JWT user id (`resolveConfigScope`, `src/app/config-ui/scope.ts:11-20`), so `user=${TEST_USER_ID}` yields the scope badge `user:${TEST_USER_ID}` (`NamespaceEditor.tsx:354`). The same text also appears in `config-ui/audit/page.tsx:83` (different route, no collision).
- `/me` is the real Next route deriving `isAdmin` from JWT roles (`src/app/api/auth/me/route.ts`, `addAuthCookie` = no roles, `addAdminCookie` = `admin`), not a mock.
- Non-native banner locator `page.getByText(/native environment is/i)` at `e2e/config-ui/env-gate.spec.ts:16`; harness native env is staging (`env-gate.spec.ts` header; `playwright.config.ts:186` `APPLICATION_ENV: process.env.E2E_APPLICATION_ENV ?? 'development'`), so `env=production` is non-native.
- Env union to reuse: return type of `getNativeConfigEnv()` `'staging' | 'production'` (`src/lib/deploymentEnv.ts:7`).
- Test-data inventory (C-12): reuses `TEST_USER_ID`, `CONFIG_KEY_STUB_ROWS`, `listKeysStubBody`, `addAuthCookie`/`addAdminCookie` (INVENTORY rows at `e2e/fixtures/INVENTORY.md:12-14,66`). No new domain object, so no fixture module and no INVENTORY edit; the `SELF_SERVICE` regex is a single-spec scenario constant (exempt). Not found: any existing assertion on the paragraph text (nothing to dedupe).

**TDD**: red-green required. Against the pre-Step-1 tree `@AC-1`, `@AC-3`, `@AC-4` fail on the paragraph `toHaveCount(0)` assertion (after their positive anchors pass, so the RED is behavioral, not vacuous); `@AC-2` is a positive guard that passes on both trees.

**Covers**: `AC-1, AC-2, AC-3, AC-4`

**Instructions**:
1. Add `TEST_USER_ID` to the existing `'../fixtures'` import at `:3` (confirmed: `e2e/fixtures/index.ts:16` is `export * from './users'`; same import form as `e2e/trader/ledger-owner-scope.spec.ts:3`).
2. Add a module-level `const SELF_SERVICE = /Per-user config is self-service/;` shared by all four cases (D-4).
3. Change the helper to `openPlatformNamespace(page: Page, { user, env = 'staging' }: { user?: string; env?: 'staging' | 'production' } = {})` (D-5, D-8): build `/config-ui/platform?env=${env}` and append `&user=${user}` when `user` is set; existing callers pass no second argument and keep their behavior.
4. Append four tests inside the existing `test.describe`, titles prefixed with their AC id (existing convention `'@AC-1 ...'`), each asserting in this order (D-4, D-7): scope badge `await expect(page.getByText(\`user:${TEST_USER_ID}\`, { exact: true })).toBeVisible()` → notice/banner → `Actions` trigger enabled/disabled (gate settled) → `await expect(page.getByText(SELF_SERVICE)).toHaveCount(0)` (or `toBeVisible()` for the admin case):
   - `@AC-1` (non-admin): `addAuthCookie`; open with `{ user: TEST_USER_ID }`; badge; `Admin only: read-only view` visible; `getByRole('button', { name: 'Actions' })` count 0; paragraph count 0.
   - `@AC-2` (admin): `addAdminCookie`; open with `{ user: TEST_USER_ID }`; badge; row Actions trigger `toBeEnabled()`; paragraph `toBeVisible()`; `Admin only` count 0.
   - `@AC-3` (loading): hold `/me` with the `held` promise pattern from `:52-71`, `addAdminCookie`; open with `{ user: TEST_USER_ID }`; badge; Actions trigger `toBeDisabled()` (proves the gate is still `loading`); paragraph count 0; then `release()` is optional (not needed for the assertion; call it so the route does not leak past the test).
   - `@AC-4` (non-native env, admin): `addAdminCookie`; open with `{ user: TEST_USER_ID, env: 'production' }`; badge; `page.getByText(/native environment is/i)` visible; Actions trigger `toBeEnabled()` (gate settled to edit, so the absence is caused by `isNativeEnv`, not by loading); paragraph count 0.
5. Do not assert Save-disabled (covered by `env-gate.spec.ts:10-21`). Do not add vitest (cannot render components, R-4). Do not change the fail-open tests (`:73-98`, R-3).
6. Keep comments minimal (at most 2 lines, constraints only).

**Verification**:
```bash
cd services/xstockstrat-ui && pnpm run typecheck && pnpm run lint && pnpm exec playwright test e2e/config-ui/namespace-editor-admin-gate.spec.ts e2e/config-ui/env-gate.spec.ts
```
Coverage threshold: none applies (Playwright e2e has no coverage gate; the 40% threshold is vitest on `src/lib/**` only, `services/xstockstrat-ui/CLAUDE.md` § Testing). Expect all tests in both specs green (the 325 cases and the 115 env-gate cases still pass; four new cases pass). `grep -n "from '../fixtures'\|helpers/auth" services/xstockstrat-ui/e2e/config-ui/namespace-editor-admin-gate.spec.ts` confirms fixture/auth imports (C-12). RED proof by `/sdd-execute`: run the same spec file on the pre-Step-1 tree and capture failures of `@AC-1`, `@AC-3`, `@AC-4`.

---

## Deviation Log

### D-1 — Playwright run with `--project=chromium --no-deps --timeout=120000`
- **Disposition**: CI-equivalent fallback. The local `setup` project (SSR pre-warm, 10 s test timeout) times out on a cold dev server, so the spec was run directly against the chromium project with a 120 s per-test timeout; assertion timeouts stay at the spec's own 5 s. Same specs, same assertions as the Verification command.
- Also: host Node is v22.23.5 (CLAUDE.md pins 24); typecheck, lint and Playwright ran unchanged.
