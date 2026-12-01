# Debate Register: fix-config-ui-per-user

**State**: in-debate
**Mode**: quick
**Rounds run**: 1 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-01 | /sdd-design | 5 | 4 | 6 | 8 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Gate the paragraph inline on `editGate === 'edit'` (`{user && editGate === 'edit' && (`); no helper, state or prop; copy unchanged | `NamespaceEditor.tsx:251-255,368` | settled |
| D-2 | 1 | Test at e2e only, extending the 325 spec `namespace-editor-admin-gate.spec.ts` (vitest cannot render components); no new fixtures | `services/xstockstrat-ui/CLAUDE.md` § Testing; `e2e/fixtures/INVENTORY.md:12-14,66` | settled |
| D-3 | 1 | `editGate` fail-open (`/me` failure → `'edit'`) stays untouched; recorded as Open Risk | `NamespaceEditor.tsx:249-255`; product-spec Out of Scope | settled |
| D-4 | 1 | Every per-user test asserts a positive scope anchor (badge `user:${TEST_USER_ID}` `NamespaceEditor.tsx:354` or "my overrides" `aria-pressed`) before any count-0 assertion; one shared `SELF_SERVICE` regex constant used by all three cases; @AC-1 order: scope anchor → notice visible → paragraph count 0; @AC-3 anchors on the disabled Actions trigger while `/me` is held | adversary O-1/O-4/O-5 | settled |
| D-5 | 1 | `openPlatformNamespace(page, { user }: { user?: string } = {})` builds the query (env literal stays in one place); acceptance.feature Given text reconciled to the test fixtures (`/config-ui/platform`, `TEST_USER_ID`); `/me` mechanism recorded as the real Next route deriving `isAdmin` from JWT roles (`src/app/api/auth/me/route.ts:6-15`, `auth.ts:106`) | adversary O-3/O-6/O-7 | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Gate on `editGate !== 'readonly'` | Renders while `/me` loads → flash then disappear for non-admins; violates FR-1/@AC-3 | locked |
| R-2 | 1 | Reword/branch the paragraph per gate | More copy and branching, no user value (read-only notice already says it); YAGNI (C-18) | locked |
| R-3 | 1 | Treat `/me` failure as readonly (fix fail-open) | Breaks deliberate 325 test `namespace-editor-admin-gate.spec.ts:73-85`; out of scope | locked |
| R-4 | 1 | Vitest component test | Vitest is node-env, scoped to `src/lib/**`; cannot render components | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Absence tests could pass vacuously if `user` resolved to '' (P-06/C-15) | yes | closed @ round 1 (D-4) |
| O-2 | 1 | Non-native env (`!isNativeEnv`, `:359-366`) still shows "Editing your own…" under "edits are rejected" — even for admins (P-03/C-11; fails.md:316 pattern) | yes | open — user scope decision at gate |
| O-3 | 1 | acceptance.feature Givens (alice/root, `/config-ui/ui`) don't match test fixtures (C-15) | no | closed @ round 1 (D-5) |
| O-4 | 1 | Text-count-0 assertions go silent if copy changes | no | closed @ round 1 (D-4) |
| O-5 | 1 | Assertion ordering in @AC-1/@AC-3 | no | closed @ round 1 (D-4) |
| O-6 | 1 | Mis-stated `/me` mock assumption | no | closed @ round 1 (D-5) |
| O-7 | 1 | Raw query-string helper param duplicates the env literal (C-18) | no | closed @ round 1 (D-5) |
| O-8 | 1 | Fail-open residual + "self-service" wording vs admin-only BFF | no | closed @ round 1 (D-3; Open Risk) |

## Reopen Petitions

| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
