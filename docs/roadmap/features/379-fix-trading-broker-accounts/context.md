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
