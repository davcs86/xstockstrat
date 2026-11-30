# Feature: fix-trading-broker-accounts

**Type**: bug
**Development Branch**: `feature/fix-trading-broker-accounts`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`](../../../reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (4 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — grounded codebase dossier (Phase 0)
- [Debate Register](debate.md) — settled decisions, locked rejected alternatives, objections
- [Design](design.md) — approved design (2 rounds, full)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-trading-broker-accounts`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Pre-feature-312 headerless `RegisterBrokerAccount` calls left active `trading.broker_accounts` rows with `user_id = ''`; `LoadBrokerPool` now skips them with a WARN on every boot, so they get no credential-health/reconciliation/halt hydration and their in-flight orders go unreconciled or are polled through another account's client.

## Next Action

`/sdd-spec fix-trading-broker-accounts` — generate implementation spec from the approved design
