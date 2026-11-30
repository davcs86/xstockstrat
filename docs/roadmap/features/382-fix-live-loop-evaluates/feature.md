# Feature: fix-live-loop-evaluates

**Type**: bug
**Development Branch**: `feature/fix-live-loop-evaluates`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`
**Severity**: SEV-2
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved after one in-place fix round (persona, FR-1..FR-3, consumer surface, `@FR` tags); 1 overlap warning |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Operator "APPROVE WITH FIXES + A" after the third independent adversary pass (approve-with-changes, no Floor breach); fixes D-23..D-31, once per closed session |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-live-loop-evaluates`_
- [Recon](recon.md) — codebase dossier
- [Design](design.md) — approved approach; [Debate](debate.md) — register
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The analysis live loop reads `analysis.strategies` with a raw `fetch`, so `definition_json` arrives
as a JSONB string; `_row_to_strategy_definition` silently parses it into an empty definition. Every
live strategy has been evaluated with no components and empty rules, so no live alert has fired on
staging for at least 90 days.

## Next Action

`/sdd-spec fix-live-loop-evaluates`
