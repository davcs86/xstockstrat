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

## Session 2026-11-30 — sdd-design

- Phase 0 Recon: wrote recon.md (services: xstockstrat-trading; key reuse patterns: `AccountRepository.GetBrokerAccount` + `errors.Is(err, pgx.ErrNoRows)`, the `DeactivateBrokerAccount` SQL shape, the comment-only down precedent analysis `029`).
- Phase 1 Grilling: 2 rounds (full, run by /sdd-batch). Chosen approach: migration `013_deactivate_ownerless_broker_accounts` (deactivate `user_id = '' AND is_active`, comment-only down) + a lock-free, per-tick `GetBrokerAccount` pre-resolution of the `pollFills` sole-account fallback (only when `len(brokerMap)==1`; ErrNoRows → adopt, row → skip+WARN, other error → skip+WARN with `error`, fail closed). Rejected: R-1..R-8 (alpacaCallContext/literal bound, verdict cache, known-ids set, hydration-time exclusion, DB-error fallback, WARN throttle, lookup error as `failed`, `ANY($1)` batch query).
- Constitution rules touched: C-08, C-11, C-16, C-18, P-02, P-03. Floor breaches: none.
- Business rules: PRESERVE only (`@AC-34`, `@AC-6`, `@AC-8 @feature-157`, and the recon list); no CHANGE, so no operator decision needed under C-16.
- Approval: auto-approved under the operator standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'); rounds >= 2, no Floor breach, no blocking objection. No reopen petitions were filed.
- Status: spec-ready → design-approved.

### Decisions

- D-1..D-10 in debate.md. Spec-binding: D-4 (id capture into this file is a precondition gate before the merge that ships 013), D-6 (collect distinct unpooled ids from `candidates` only after `s.mu.Unlock()` at `trading.go:1878`; no `GetBrokerAccount` under `s.mu`/`brokersMu`), D-7 (lookup error counts toward neither polled nor failed; tick not failed; no hunk in `StartFillPoller`/`logTick`), D-8 (corrected 6-file `pollFills(` audit list), D-9 (new tests on `newLegPollSvc` + injected `accountRepo`; counting-fake zero-call case for 1-entry all-pooled, 0-entry, 2-entry pools), D-10 (`broker.timeout_ms` Config Keys row documents the DB-batch coupling).
- Open non-blocking objections O-4..O-8 must be satisfied by the impl-spec and checked in its review loop.

### Open Threads

- [ ] Coupling the DB-batch bound to `broker.timeout_ms` raises the worst-case per-tick DB stall when the key is raised — accepted; document in the trading CLAUDE.md Config Keys row (target: docs step).
- [ ] During a DB outage the tick still logs ok; the WARN `error` attribute is the only signal — accepted; asserted by the DB-error unit case (target: pre-resolution step).
- [ ] Rollback of 013 depends on the pre-apply id capture (D-4) — capture the active `user_id = ''` id list read-only per environment (dev, prod, homelab; homelab expected empty per AC-4) into this file (target: Step 0, before the merge that ships 013).
- [ ] O-1 call-site classification is manual per test body; a misclassified site surfaces as a test nil-interface panic (target: red-test + audit step).
- [ ] Follow-up (out of scope, FR-4): orphan in-flight orders on deactivated accounts log `fill poll: no broker for account` every tick indefinitely. A future feature may dedupe/rate-limit the WARN or give operators a disposition path for them (target: future feature; not allocated).
