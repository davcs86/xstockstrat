# Feature: metrics-host-provider-label

**Development Branch**: `feature/metrics-host-provider-label`
**Created**: 2026-11-12
**Last Updated**: 2026-11-30
**Committed to main**: 095a942406b4f1011fb4f490b34be692cb669c7b
**Launched date**: 2026-12-01
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-12 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-11-12 | `draft` → `spec-ready` | /sdd-review | Product spec approved (1 warning fixed, 6 overlap warnings) |
| 2026-11-12 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-12 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 15 steps |
| 2026-11-12 | `implementation-ready` → `in-progress` | /sdd-execute | Step 1 done: gating smoke test GREEN (`@AC-17`, `@AC-22`) |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute (orchestrator) | Steps 14-15 done: post-deploy verification on staging (operator-accepted staging-only evidence; production not running), measured cost recorded |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(0); pruned 5 spec(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Debate Register — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Make `host_provider` (`homelab` | `digitalocean` | `unknown`) a first-class label on every OTel metric series, so provider-scoped queries need no `target_info` join. Metrics only; the logs filter and the 332 resource attribute are unchanged.

## Reviewers

| Role | Review Focus |
|---|---|
| Platform Lead | Cross-runtime consistency of one mechanism; series-budget impact; follow-up scoping |
| Service owners: `xstockstrat-trading`, `-portfolio`, `-marketdata` (Go) | Metric views/exporter wiring; `serverMetricViews` allowlist stays intact |
| Service owners: `xstockstrat-indicators`, `-ingest`, `-analysis`, `-agent` (Python) | Pinned-SDK behavior verified from installed source; metric allowlist tests |
| Service owners: `xstockstrat-config`, `-identity`, `-ledger`, `-notify` (Node) | Pinned `sdk-node`/`sdk-metrics` behavior; startup never blocked |
| Service owner: `xstockstrat-ui` | `src/telemetry.ts` and `bffAllowlist.test.ts` label-allowlist parity |

## Next Action

`/sdd-review metrics-host-provider-label impl-spec` — validate implementation spec, then `/sdd-execute metrics-host-provider-label`
