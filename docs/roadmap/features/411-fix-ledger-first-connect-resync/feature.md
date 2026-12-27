# Feature: fix-ledger-first-connect-resync

**Type**: bug
**Development Branch**: `claude/friendly-newton-lgk1l3` (assigned by the harness; no `feature/` branch is pushed)
**GitHub Issue**: none (Issues disabled); defect report `docs/reports/2026-12-25-ledger-listener-first-connect-no-resync-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-27
**Last Updated**: 2026-12-27

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-27 | `bug-reported` → `draft` | /sdd-triage | Track C, from the defect report |
| 2026-12-27 | `draft` → `spec-ready` | /sdd-review | Checked by the session under the owner's autonomy grant |
| 2026-12-27 | `spec-ready` → `design-approved` | /sdd-design quick | Recon and one adversarial round; same grant |
| 2026-12-27 | `design-approved` → `implementation-ready` | /sdd-spec | |
| 2026-12-27 | `implementation-ready` → `code-completed` | /sdd-execute | One pull request; see context.md |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenarios (`@AC-*`, C-15)
- [Recon](recon.md), [Debate register](debate.md), [Design](design.md)
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

A stream opened before the ledger's listener had ever connected missed the events appended until then and was never told. Every
successful connect, the first included, now ends the open streams with OK so that their clients replay.

## Next Action

Promote with the next `main-dev` → `main` promotion.
