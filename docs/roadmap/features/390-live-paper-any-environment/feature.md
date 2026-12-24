# Feature: live-paper-any-environment

**Development Branch**: `feature/live-paper-any-environment`
**Created**: 2026-12-24
**Last Updated**: 2026-12-24

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-24 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-24 | `draft` → `spec-ready` | /sdd-review | Product spec approved on attempt 6 (6 warnings, all folded into the spec) |
| 2026-12-24 | `spec-ready` → `design-approved` | /sdd-design | Design debated (9 rounds, full; cap overridden by the owner) and approved; recon.md + debate.md + design.md written; product-spec.md and acceptance.feature reconciled (FR-1..FR-19, AC-1..AC-160) |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, locked rejections, objections
- [Design](design.md) — approved architecture, rejected alternatives, open risks
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec live-paper-any-environment`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Reverses the feature-147/321 rule that paper/live is derived from the deployment environment. Paper
or live becomes a property of each broker account, chosen at registration, in any environment; an
environment is only a name plus a set of environment variables.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-trading` owner | Order execution correctness, broker API safety, paper-only dev invariant (this feature retires it — must be replaced, not silently dropped) |
| `xstockstrat-portfolio` owner | P&L calculation accuracy, position snapshot consistency across modes |
| `xstockstrat-analysis` owner | Attribution and P&L-pattern results restricted to one mode; no look-ahead change |
| `xstockstrat-config` owner | Config key naming, environment scoping, key retirement |
| `xstockstrat-ui` owner | Trading UI correctness, environment scope correctness |
| `xstockstrat-agent` owner | MCP tool contract stability and `docs/runbooks/mcp-tools.md` parity |
| Proto Reviewer | Field number uniqueness, no breaking change without deprecation, `buf breaking` |
| DBA | Migration numbering, up+down pair, run order |
| Platform Lead | Cross-service contract, deploy pipeline (`scripts/homelab-release-env.sh`) |

## Next Action

`/sdd-spec live-paper-any-environment` — generate implementation spec from the approved design
