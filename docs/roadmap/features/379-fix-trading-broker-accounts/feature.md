# Feature: fix-trading-broker-accounts

**Type**: bug
**Development Branch**: `feature/fix-trading-broker-accounts`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`)](../../../reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`))
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30
**Committed to main**: 095a942406b4f1011fb4f490b34be692cb669c7b
**Launched date**: 2026-12-01
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (4 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 6 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup) |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 6 steps done (sequential); `check-config-wiring.mjs --final` exit 0 |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(3); pruned 5 spec(s); pruned 1 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Debate Register — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md` by /sdd-spec (2026-11-30); stable unless /sdd-spec re-runs.

| Reviewer | Focus | Steps |
|---|---|---|
| xstockstrat-trading owner | Order execution correctness, broker API safety, fill detection, paper-only dev invariant | 2, 3, 4, 5 |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance with `scripts/db-migrate.sh` | 4, 5 |

---

## Summary

Pre-feature-312 headerless `RegisterBrokerAccount` calls left active `trading.broker_accounts` rows with `user_id = ''`; `LoadBrokerPool` now skips them with a WARN on every boot, so they get no credential-health/reconciliation/halt hydration and their in-flight orders go unreconciled or are polled through another account's client.

## Next Action

`/sdd-review fix-trading-broker-accounts impl-spec` — validate implementation spec, then `/sdd-execute fix-trading-broker-accounts`
