# Feature: fix-watchdog-whole-position

**Type**: bug
**Development Branch**: `claude/friendly-newton-lgk1l3` (assigned by the harness; no `feature/` branch is pushed)
**GitHub Issue**: none (Issues disabled); defect report `docs/reports/2026-12-27-trading-watchdog-sells-whole-position-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-28
**Last Updated**: 2026-12-28

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-28 | `bug-reported` → `draft` | /sdd-triage | Track C, from the defect report |
| 2026-12-28 | `draft` → `spec-ready` | /sdd-review | Checked by the session under the owner's autonomy grant |
| 2026-12-28 | `spec-ready` → `design-approved` | /sdd-design quick | Recon and one adversarial round; same grant |
| 2026-12-28 | `design-approved` → `implementation-ready` | /sdd-spec | |
| 2026-12-28 | `implementation-ready` → `code-completed` | /sdd-execute | One pull request; see context.md |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenarios (`@AC-*`, C-15)
- [Recon](recon.md), [Debate register](debate.md), [Design](design.md)
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

When a bracket expires without protection, the watchdog closes only what the entry bought. On Alpaca it always checks at the broker first that no stop works. On IBKR, where it cannot check that, it sends at most one closing order and halts for anything it cannot know.

## Next Action

Promote with the next `main-dev` → `main` promotion.
