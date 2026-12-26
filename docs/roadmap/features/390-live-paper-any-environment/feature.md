# Feature: live-paper-any-environment

**Development Branch**: `feature/live-paper-any-environment`
**Created**: 2026-12-24
**Last Updated**: 2026-12-25
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-24 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-24 | `draft` → `spec-ready` | /sdd-review | Product spec approved on attempt 6 (6 warnings, all folded into the spec) |
| 2026-12-24 | `spec-ready` → `design-approved` | /sdd-design | Design debated (9 rounds, full; cap overridden by the owner) and approved; recon.md + debate.md + design.md written; product-spec.md and acceptance.feature reconciled (FR-1..FR-19, AC-1..AC-160) |
| 2026-12-24 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 43 steps |
| 2026-12-24 | `implementation-ready` → `in-progress` | /sdd-execute | Steps 1–3 done (proto contract, generated stubs, agent projection); owner approved the 43-step plan once, unit PRs into the feature branch |
| 2026-12-24 | `in-progress` → `code-completed` | /sdd-execute | All 43 steps done in 20 unit PRs; `check-config-wiring.mjs --final` exit 0 |
| 2026-12-24 | `code-completed` → `in-progress` | /sdd-execute | Feature 391 rewrote the UI on `main-dev`; owner chose to port Steps 34–37 to the SvelteKit UI inside this feature (recon + one design round first) |
| 2026-12-24 | `in-progress` (unchanged) | /sdd-design | UI port designed in rounds 10–11 (quick; second round at the owner's request) and approved; recon.md, debate.md (D-61…D-75) and design.md addendum written |
| 2026-12-24 | `in-progress` (unchanged) | /sdd-spec, /sdd-review | Steps 44–48 (UI port) written and reviewed (advisory); every finding resolved in the step text |
| 2026-12-25 | `in-progress` → `code-completed` | /sdd-execute | Steps 44–48 done (UI port in 3 unit PRs); `check-config-wiring.mjs --final` exit 0 |

| 2026-12-26 | `code-completed` → `launched` | CI workflow | Promoted via PR #1749; committed f2021d3f2f2c17f9f60966067d5adf9bc11ff652 |
---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, locked rejections, objections
- [Design](design.md) — approved architecture, rejected alternatives, open risks
- [Implementation Spec](implementation-spec.md) — numbered implementation steps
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
| `xstockstrat-trading` owner | Order execution correctness, broker API safety, fill detection, position limit enforcement; the paper-only dev invariant this feature replaces (account mode + live switch — replaced, not silently dropped) |
| `xstockstrat-portfolio` owner | P&L calculation accuracy, position snapshot consistency, concurrent write safety |
| `xstockstrat-analysis` owner | Strategy scoring determinism, no look-ahead bias; attribution and P&L patterns restricted to one mode |
| `xstockstrat-config` owner | Config key naming, environment and global/per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| `xstockstrat-ui` owner | Trading UI correctness, analytics display accuracy, Connect-RPC call safety, environment scope correctness, no secret values rendered in UI |
| `xstockstrat-agent` owner | MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity; tool-count statements kept in sync across all six inventory surfaces |
| Proto Reviewer | Field number uniqueness per message, no breaking change without a deprecation comment, `buf lint` and `buf breaking` pass |
| DBA | Migration numbering, up+down pair, run order |
| Platform Lead | Cross-service architecture, deploy pipeline (`scripts/homelab-release-env.py`, deploy workflow, CI path filters) |

## Next Action

Integration PR into `main-dev` (after `main-dev` is merged into the feature branch), then the rollout of design.md §11
