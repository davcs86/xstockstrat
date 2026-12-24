# Feature: broker-account-adoption-baseline

**Development Branch**: `feature/broker-account-adoption-baseline`
**Created**: 2026-12-24
**Last Updated**: 2026-12-24

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-24 | `idea` → `draft` | /sdd-story | Product spec generated (follow-up to feature 390, asked for by the owner at its design gates) |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec broker-account-adoption-baseline`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Lets xstockstrat take over a broker account that already has history: a stored starting point of open
orders and positions at registration, automatic resolution of order edits with an uncertain outcome,
and a bracket only for orders that were auto-sized. It closes the gaps feature 390
(`live-paper-any-environment`) left open on purpose.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-trading` owner | Order execution correctness, broker API safety, fill detection, position limit enforcement |
| `xstockstrat-portfolio` owner | P&L calculation accuracy, position snapshot consistency |
| `xstockstrat-ui` owner | Trading UI correctness |
| DBA | Migration numbering, up+down pair, run order |

## Next Action

`/sdd-review broker-account-adoption-baseline product-spec` — AI review of product spec before running /sdd-spec. Do not start before feature 390 has launched and its paper-account observations are recorded.
