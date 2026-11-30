# Feature: fix-marketdata-doc-drift

**Type**: bug
**Development Branch**: `feature/fix-marketdata-doc-drift`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`](../../../reports/2026-10-19-marketdata-claude-md-drift-defect.md)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-marketdata-doc-drift`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Three marketdata doc/comment drifts: migration 001's `ohlcv.timeframe` comment lists the deprecated `1m`/`5m` set, `MarketDataHandler`'s comment still claims a Connect-RPC surface, and the CLAUDE.md `marketdata.fmp.enabled` row cites a drifted line number for `fundamentalsEnabled`.

## Next Action

`/sdd-design fix-marketdata-doc-drift quick` — recommended design depth (quick) from triage; see context.md
