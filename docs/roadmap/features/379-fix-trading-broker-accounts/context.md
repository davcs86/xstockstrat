# Context Log: fix-trading-broker-accounts

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`: trading.broker_accounts rows with user_id = '' need cleanup
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:379-fix-trading-broker-accounts`
- Affected services (from report): xstockstrat-trading
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: full → `/sdd-design fix-trading-broker-accounts` (rationale: escalate signal: the candidate fix is a DB data migration (`trading` `012`, deactivating active `user_id = ''` rows) touching dev and production data, with DBA + service-owner approval (root CLAUDE.md § Approval Flow); deactivate vs. re-own, and in-flight NEW/PARTIALLY_FILLED orders on those accounts, are open design questions)
- Development branch: feature/fix-trading-broker-accounts

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved (PASS WITH WARNINGS, no FAIL, no Floor breach). Status: draft → spec-ready.
- Warnings (4):
  1. Criterion 9: Fix Scope left two `- [ ]` boxes (Migration, Service change) that read like open questions. **Resolved this session:** both relabelled "Planned change (not an open question)".
  2. C-5: no scenario guarded FR-4's "fill handling unchanged on pooled accounts". **Resolved this session:** added `@AC-5 @FR-4` (Scenario Outline: PARTIALLY_FILLED 4/10 and FILLED 10/10 on pooled "acct-owned-1" applied as before).
  3. Evidence line numbers are approximate. Reviewer confirmed `trading.go:308` (owner-less WARN), `:1895` (pollFills WARN), `:1883-1897` (sole-account fallback) and the migration tip `012_bracket_legs` (so `013` is free). **Carried to design:** re-verify every cited line at recon.
  4. FR-3 leaves the check location open (pollFills fallback vs exclusion at hydration). **Carried to design:** the chosen mechanism must tell a pooled-but-skipped account (row exists, absent from pool; AC-2) apart from a no-row legacy account (FR-5, AC-3).
- Overlap findings (WARN, no FAIL):
  - Shared file `services/xstockstrat-trading/internal/service/trading.go` with `322-fix-retired-surface-proto-cleanup` (`SnapshotOfflinePositions` ~`:1174`, config readers ~`:2729`/`:3739`). Disjoint functions; textual rebase only.
  - Trading migration `013_<slug>` — no in-flight feature claims trading 013 (311's `012_bracket_legs` is on disk and launched). Not a collision.
- Recommended design depth: full (a DB data migration on dev/prod data with DBA + service-owner approval, plus a fill-polling behavior change in trading).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.
