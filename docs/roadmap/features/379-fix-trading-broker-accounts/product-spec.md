# Product Spec: fix-trading-broker-accounts

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Observed**

Before feature 312, a headerless `RegisterBrokerAccount` could persist an active
`trading.broker_accounts` row with `user_id = ''`. Feature 312 gates every broker-account write on a
non-empty caller and makes `LoadBrokerPool` skip such rows at startup with a WARN. Rows that already
exist stay in the table, and on every boot they:

- are not in the broker pool, so the `resolveAccount` sole-account rule no longer counts them;
- get no credential-health, reconciliation or halt hydration;
- leave their in-flight NEW/PARTIALLY_FILLED orders unreconciled: `pollFills` finds no pool entry
  for the account and logs `fill poll: no broker for account`, or, when exactly one non-offline
  broker remains in the pool, polls the order through that other account's client.

Trigger: the WARN `LoadBrokerPool: account has no owner, skipping account` (attribute `account_id`)
appearing in dev or prod trading logs.

**Expected**

No active owner-less row remains: each is deactivated (`is_active = false`) or re-owned to its real
user, after which the startup WARN no longer fires.

## Reproduction Steps

1. Run, read-only, through `docs/runbooks/operator-db-access.md`:
   `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active;`
2. Restart xstockstrat-trading.
3. Each returned id logs the `LoadBrokerPool` WARN and is absent from the broker pool.

## Root Cause Hypothesis

`RegisterBrokerAccount` had no empty-caller guard before feature 312, so headerless registrations
were stored with an empty owner. Feature 312 stops new ones but does not touch existing rows. Candidate
fix: a trading `012` migration deactivating active `user_id = ''` rows, with DBA approval.

Evidence (path:line as recorded in the report): see `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md` § Evidence.

## Affected Services

xstockstrat-trading

## Fix Scope

- [x] No proto changes anticipated
- [ ] **Migration anticipated:** `services/xstockstrat-trading/migrations/012_*` (last applied: `011_offline_fees_snapshot_headers`) — DBA + service-owner approval
- [x] No config key changes anticipated
- [ ] **Open:** deactivate vs. re-own; disposition of in-flight orders on affected accounts; size per environment (O-11, feature 312 context.md Step 20)

(Update after investigation — remove or replace each item as needed)

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
