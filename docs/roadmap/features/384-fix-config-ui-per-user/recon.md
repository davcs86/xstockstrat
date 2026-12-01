# Recon: fix-config-ui-per-user

**Created**: 2026-12-01
**From**: product-spec.md
**Tree**: main-dev@a90e611 ≡ origin/main-dev
**Affected services**: xstockstrat-ui

---

## Objective

The per-user "self-service" paragraph in the config-ui namespace editor renders for any viewer with `user` set, including non-admins (who also see "Admin only: read-only view") and while the `/me` lookup is loading. It must render only when `editGate === 'edit'`.

## Codebase Map

- **`xstockstrat-ui`** (Next.js)
  - Fix site: `services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx:368-376` — `{user && (<p>…Per-user config is self-service…` gated on `user` only.
  - Gate computation: `NamespaceEditor.tsx:247-255` — `editGate = meLoading ? 'loading' : currentUserId && !isAdmin ? 'readonly' : 'edit'`; `EditGate` type is local/unexported at `:40`; fail-open when `/me` fails (`useLiveStrategies.ts:48-50`).
  - Read-only notice: `NamespaceEditor.tsx:384` (`editGate === 'readonly'`). Actions menu hidden at `:162`, trigger disabled while loading at `:164`.
  - Hooks: `useIsAdmin` `src/hooks/useLiveStrategies.ts:61`, `useCurrentUserId` `:67`.
  - Only caller: `src/app/config-ui/ConfigNamespaceView.tsx:38-44`. Per-user scope resolved by `src/app/config-ui/scope.ts:11-19` (`user` non-empty only if `?user=` equals the JWT user id).
  - `loading` at `:264` is ListKeys loading, NOT `/me` loading (`meLoading`).

## Patterns to REUSE

- Gate the paragraph → reuse the existing `editGate` (`NamespaceEditor.tsx:251`); no new state/hook/prop.
- e2e → extend `e2e/config-ui/namespace-editor-admin-gate.spec.ts` (325, 98 lines): reuse `addAuthCookie`/`addAdminCookie` (`e2e/helpers/auth.ts:100,105`), `CONFIG_KEY_STUB_ROWS`/`listKeysStubBody` (`e2e/fixtures/configKeys.ts:180,196`), `TEST_USER_ID` (`e2e/fixtures/users.ts`), `openPlatformNamespace` helper (`:11-20`) and the held-`/me` pattern (`:52-71`) for the loading case. Per-user URL: `/config-ui/platform?env=staging&user=${TEST_USER_ID}`.
- Test-data inventory (C-12): no new fixtures needed; INVENTORY rows at `e2e/fixtures/INVENTORY.md:12-14,66`.
- Vitest cannot render components (node env, `src/lib/**`) → e2e is the only applicable layer (`services/xstockstrat-ui/CLAUDE.md` § Testing).

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-1 @regression @feature-325` (`services/xstockstrat-ui/acceptance/fix-ui-gating-gaps.feature`) — non-admin gets no Edit affordance / keeps the "Admin only" notice.
- **PRESERVE** `@AC-14 @FR-2 @feature-219` (`config-ui-usability.feature`) — scope control stays visible for all viewers; only the paragraph is gated.
- **PRESERVE** `@AC-2 @FR-2 @feature-219` — `env`/`user` URL state untouched.
- **PRESERVE** `@AC-12 @FR-7`, `@AC-10/@AC-11 @FR-6 @feature-219` — admin edit/save path and input focus stability (do not remount the edit form).
- **PRESERVE** `@AC-10 @FR-6 @regression @feature-296` (`docs/sdd/business-rules/platform.feature`) — FQN display / relative-key save.
- No CHANGE: no existing scenario asserts the paragraph is shown to non-admins. Gap: no durable guard for the paragraph's gating → new `@regression` scenarios (384 `@AC-1..3`) promote later (C-16).

## Dependencies

- Proto/RPC: none | Migration: none | Config keys: none | Inter-service edges: none | New env vars/ports: none

## Risks / Not-found

- Not found: any test combining `user=` with `editGate` states; any e2e assertion on the paragraph text; any vitest over NamespaceEditor.
- `editGate` fails open (`/me` failure → `'edit'`): paragraph still renders for a user the BFF rejects on write. Out of scope per product-spec.
- Line anchors drift (325 landed): report cites `:368`; the `{user && (` is at `:368`, paragraph text at `:371`.
- `fails.md` traps: `fix-config-ui-env` (assumption entries, 115) — verify env/scope assumptions with the code, not the report.

## Recommended Scope

One step in one service: (1) change `NamespaceEditor.tsx:368` to `{user && editGate === 'edit' && (`; (2) extend `namespace-editor-admin-gate.spec.ts` with three per-user cases (non-admin hidden; admin shown; loading hidden) tracing to `@AC-1..3`.
