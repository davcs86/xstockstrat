# Feature: fix-indicators-formula-correctness

**Type**: bug
**Development Branch**: `feature/fix-indicators-formula-correctness`
**GitHub Issue**: none (Issues disabled). Defect report: `docs/reports/2026-10-21-indicators-formula-correctness-defect.md` (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-21-indicators-formula-correctness-defect.md)
**Severity**: SEV-2
**Created**: 2026-10-21
**Last Updated**: 2026-10-29
**Committed to main**: df521ff51091a86e813950b34afff09ac4e8821b
**Launched date**: 2026-10-30
**Archived**: 2026-11-04

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-10-21 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from `docs/reports/2026-10-21-indicators-formula-correctness-defect.md` (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-21-indicators-formula-correctness-defect.md) (debt-radar D-10, D-18, D-54) |
| 2026-10-21 | `draft` → `spec-ready` | /sdd-review | Product spec approved (5 warnings) |
| 2026-10-22 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + design.md written. OQ-1 = Option A; @option-B AC-8/AC-9 deleted |
| 2026-10-22 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 10 steps |
| 2026-10-28 | `implementation-ready` (no change) | /sdd-execute sequential (sdd-batch-execute) | Re-spec: steps 2, 3, 7, 10 aligned with current codebase after merging origin/main-dev (line drift only; no file or symbol missing) |
| 2026-10-28 | `implementation-ready` → `in-progress` | /sdd-execute sequential (sdd-batch-execute) | Up-front plan confirmed by operator standing authorization (session_01NpS3HShZK6pSnogA7CFo2f) |
| 2026-10-28 | `in-progress` (Step 1 done) | /sdd-execute sequential (sdd-batch-execute) | D-54 guard: pending-hidden rows → NOT_FOUND on UpdateFormula/DeleteFormula |
| 2026-10-28 | `in-progress` (Step 2 done) | /sdd-execute sequential (sdd-batch-execute) | D-54 guard-branch tests (`TestPendingHiddenMutation`, AC-6/AC-7) |
| 2026-10-28 | `in-progress` (Step 3 done) | /sdd-execute sequential (sdd-batch-execute) | D-10: a sandbox run with no parseable `__OUTPUT__:` line fails (`runtime_error`) |
| 2026-10-29 | `in-progress` (Step 4 done) | /sdd-execute sequential (sdd-batch-execute) | D-10 tests: `TestSandboxNoOutputFails` (AC-1/AC-2/AC-3) + servicer RUNTIME_ERROR mapping |
| 2026-10-29 | `in-progress` (re-spec steps 5, 6) | /sdd-execute sequential (sdd-batch-execute) | Merged `origin/main-dev` (`-X ours`); steps 5, 6 aligned with the current codebase (line drift only) |
| 2026-10-29 | `in-progress` (Step 5 done) | /sdd-execute sequential (sdd-batch-execute) | D-18 Option A: honest ATR/VWAP descriptions in `INDICATOR_REGISTRY` and docstrings; math unchanged |
| 2026-10-29 | `in-progress` (Step 6 done) | /sdd-execute sequential (sdd-batch-execute) | D-18 tests: `TestAtrVwapHonestDescriptions` (AC-4/AC-5) at engine and servicer level; values unchanged |
| 2026-10-29 | `in-progress` (Step 7 done) | /sdd-execute sequential (sdd-batch-execute) | D-18 Option A in the UI: `BUILTIN_INDICATORS` ATR/VWAP descriptions mirror the engine strings (C-10) |
| 2026-10-29 | `in-progress` (Step 8 done) | /sdd-execute sequential (sdd-batch-execute) | D-18 UI test: `strategyCatalog.test.ts` asserts no misleading ATR/VWAP names and stable `ATR`/`VWAP` keys (AC-4/AC-5) |
| 2026-10-29 | `in-progress` (Step 9 done) | /sdd-execute sequential (sdd-batch-execute) | Docs: no-output sandbox failure rule, ATR/VWAP approximation note, findings row for the two "ATR" numbers (Wilder ATR in trading) |
| 2026-10-29 | `in-progress` (Step 10 done) | /sdd-execute sequential (sdd-batch-execute) | Filed `docs/reports/2026-10-22-indicators-missing-result-silent-success-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-22-indicators-missing-result-silent-success-defect.md`) (+ `open` sidecar) for the never-assigns-`result` gap; untriaged |
| 2026-10-29 | `in-progress` → `code-completed` | /sdd-execute sequential (sdd-batch-execute) | All 10 steps done; integration PR next |

| 2026-10-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1368; committed df521ff51091a86e813950b34afff09ac4e8821b |
| 2026-11-04 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(1)/fails(1); pruned 4 specs |
---

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md` at /sdd-spec time (2026-10-22). Docs steps 9-10 have no reviewer.

| Reviewer | Focus | Steps |
|---|---|---|
| `xstockstrat-indicators` owner | Formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution | 1, 2, 3, 4, 5, 6 |
| `xstockstrat-ui` owner | Trading UI correctness, analytics display accuracy, Connect-RPC call safety | 7, 8 |

`xstockstrat-analysis` and `packages/proto` are consumers whose code does not change under Option A, so no step assigns them a reviewer.

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15); scenarios promoted at launch (see feature's acceptance.feature and service suites)
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The formula sandbox reports `success=True, output={}` when a formula exits via `SystemExit` or emits an
unparseable output line (D-10); `ATR`/`VWAP` compute close-only approximations under the real indicators'
names (D-18); and `UpdateFormula`/`DeleteFormula` act on pending-hidden saga copies (D-54).

## Next Action

`/sdd-execute fix-indicators-formula-correctness sequential` — all steps done; open the integration PR (§5.6). Then `/sdd-triage --from-report docs/reports/2026-10-22-indicators-missing-result-silent-success-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-22-indicators-missing-result-silent-success-defect.md`)
