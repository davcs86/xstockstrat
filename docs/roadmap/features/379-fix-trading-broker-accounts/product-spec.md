# Product Spec: fix-trading-broker-accounts

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Who is affected**

- **The platform operator** running xstockstrat-trading. Every boot logs a WARN for a row nobody
  can own or manage, and that row's in-flight orders are never reconciled.
- **A trader whose own broker account is the only non-offline account left in the pool.** The
  fill poller can query an owner-less account's in-flight order through *that trader's* broker
  client. This sends a foreign `broker_order_id` to the trader's broker and can apply the result
  to an order the trader does not own.

**Observed**

Before feature 312, a headerless `RegisterBrokerAccount` could persist an active
`trading.broker_accounts` row with `user_id = ''`. Feature 312 gates every broker-account write on a
non-empty caller and makes `LoadBrokerPool` skip such rows at startup with a WARN. Rows that already
exist stay in the table, and on every boot they:

- are not in the broker pool, so the `resolveAccount` sole-account rule no longer counts them;
- get no credential-health, reconciliation or halt hydration;
- leave their in-flight NEW/PARTIALLY_FILLED orders unreconciled. `LoadInflightOrders` still
  hydrates those orders, because `ListSubmittedOrders` does not filter by account. `pollFills`
  then finds no pool entry for the account and logs `fill poll: no broker for account`. When
  exactly one non-offline broker remains in the pool, it instead polls the order through that
  other account's client (the sole-account fallback in `pollFills`).

Trigger: the WARN `LoadBrokerPool: account has no owner, skipping account` (attribute `account_id`)
appearing in dev or prod trading logs.

**Size (O-11, recorded in `docs/roadmap/features/312-fix-read-path-owner-trust/context.md`, Step 20,
2026-11-27):**

| Environment | Active `user_id = ''` rows | Detail |
|---|---|---|
| DO staging (paper) | 1 | `6c9252af-393a-49a5-8af3-e36845249078`, "Alpaca 1", `broker_type` 1 (ALPACA), `is_paper` true, created 2026-05-31 |
| homelab staging (paper) | 0 | — |
| production (live) | not taken | waived by standing operator ruling (production out of scope, never launched) |

**Expected**

No active owner-less row remains, after which the startup WARN no longer fires. No in-flight order
whose `account_id` names a deactivated owner-less row is polled through another account's broker
client.

## Reproduction Steps

1. Run, read-only, through `docs/runbooks/operator-db-access.md`:
   `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active;`
2. Restart xstockstrat-trading.
3. Each returned id logs the `LoadBrokerPool` WARN and is absent from the broker pool.

## Root Cause Hypothesis

`RegisterBrokerAccount` had no empty-caller guard before feature 312, so headerless registrations
were stored with an empty owner. Feature 312 stops new ones but does not touch existing rows. The
`pollFills` sole-account fallback treats an order whose account is merely absent from the pool as an
order that has no account, so the order goes to whichever broker is alone in the pool.

Evidence (re-grepped on `main-dev` @ `c1d66ca3b`, 2026-11-30; the report's line numbers have
drifted and will be re-verified at design):

- `services/xstockstrat-trading/internal/service/trading.go:308`: the `LoadBrokerPool` owner-less WARN (`LoadBrokerPool` at `:297`)
- `services/xstockstrat-trading/internal/service/trading.go:345`: `LoadInflightOrders` (via `ListSubmittedOrders`, `internal/repository/trading_repo.go:316`, with no account filter)
- `services/xstockstrat-trading/internal/service/trading.go:364`: `resolveAccount` (sole-account count follows)
- `services/xstockstrat-trading/internal/service/trading.go:1850`: `pollFills` (sole-account fallback `:1883-1897`, WARN `:1895`)
- `services/xstockstrat-trading/migrations/012_bracket_legs.up.sql`: the current trading migration tip

## Functional Requirements

- **FR-1 — Deactivate, do not re-own.** A new trading migration sets `is_active = false` (and
  `updated_at = NOW()`) on every row matching `user_id = '' AND is_active`, whatever its
  `broker_type`. It modifies no other column and no other row. Owned rows and already-inactive rows
  are untouched. *Decision basis:* a headerless registration recorded no caller, so the real owner
  cannot be recovered. Assigning one would be a guess, and would break the owner-trust model of
  feature 312. The only known row is a paper account on DO staging.
- **FR-2 — Clean boot.** After FR-1 is applied, an xstockstrat-trading restart logs no
  `LoadBrokerPool: account has no owner, skipping account` WARN. The migration is idempotent: a
  re-run, or a run against an environment with 0 matching rows (homelab staging), changes nothing
  and succeeds.
- **FR-3 — No cross-account polling for a known account.** The `pollFills` sole-account fallback
  applies only to orders whose `account_id` is *not* a row in `trading.broker_accounts`. An in-flight
  (NEW or PARTIALLY_FILLED) order whose `account_id` names a broker-account row that is absent from
  the pool must not reach another account's client: no `GetOrder` call, and no status or fill
  applied. For example, such a row is inactive, or skipped at load. The order is skipped with the
  existing `fill poll: no broker for account` WARN (`order_id`, `account_id`). *Where* the check
  lives is a design decision: the `pollFills` fallback, or excluding the order from fill polling
  at hydration. The observable behavior above is fixed.
- **FR-4 — In-flight order disposition: left as-is.** The fix rewrites no `trading.orders` row. An
  in-flight order on a deactivated account keeps its `status` (NEW or PARTIALLY_FILLED),
  `filled_qty` and `filled_avg_price`. No synthetic fill, cancel or expiry is written, because the
  broker-side truth for an unreachable account is unknown. Fill handling (PARTIALLY_FILLED vs FILLED
  transitions in `applyBrokerOrderStatus`) is unchanged for every order on a pooled account.
- **FR-5 — Legacy fallback preserved.** An in-flight order whose `account_id` matches no
  `trading.broker_accounts` row is still polled through the sole non-offline pool account, exactly
  as today. An example is the migration-003 default `alpaca-default`.

## Consumer Surface(s)

None — internal/platform-only. An owner-less row is invisible to every user-facing read: owner-scoped
since feature 312, it never appears in `/trader` account lists or in the agent's `list_accounts`.
The fix changes no RPC, proto, UI route or MCP tool. The effects it has are observable only in
trading logs and in broker calls: the startup WARN disappears, and no cross-account `GetOrder` is
made. No consumer-surface implementation step is required.

## Broker / Environment Coverage

- **Broker types:** FR-1 matches on `user_id` and `is_active` only, so ALPACA, IBKR and OFFLINE
  owner-less rows are all deactivated. The only known row is ALPACA (`broker_type` 1). FR-3 and
  FR-5 concern non-offline pool entries only: OFFLINE entries are already excluded from
  `pollFills`. No broker client code changes.
- **Paper vs live:** the migration runs in every environment through the normal trading migration
  run: staging (paper) and production (live). It is a no-op where no rows match. No order-execution
  path, `TRADING_MODE` handling, env var or config key changes.

## Fix Scope

- [x] No proto changes anticipated
- [x] No config key changes anticipated
- [x] No env var, port or service changes
- [x] Planned change (not an open question) — **Migration:** `services/xstockstrat-trading/migrations/013_<slug>.up.sql` + `.down.sql`
  (the next free number: `012_bracket_legs` is the current tip; re-check the tip at spec time).
  It runs after `012` in the normal per-service NNN order (`scripts/db-migrate.sh`). It touches only
  the `trading` schema and depends on no other schema. The **down migration is a deliberate
  no-op**: a predicate-based reactivation (`user_id = '' AND NOT is_active`) cannot tell the rows
  this migration deactivated from rows that were already inactive, and reactivating them would
  restore the defect. Rollback, if ever needed, is an operator `UPDATE` by id, using the
  pre-migration read-only id list recorded in `context.md`. Approval: DBA + service owner.
- [x] Planned change (not an open question) — **Service change:** `services/xstockstrat-trading/internal/service/trading.go` fill-polling
  path for FR-3 (mechanism chosen at design).
- [x] Resolved (2026-11-30, this spec): deactivate, not re-own (FR-1). In-flight orders keep their
  rows and are not cross-polled (FR-3, FR-4). Size per environment is the table above.

## Acceptance Criteria

See `acceptance.feature`: the regression scenarios that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Every FR-N is covered by at least one `@FR-N`-tagged scenario.
Plus: existing tests pass; affected service(s) smoke-tested on dev.

## Out of Scope

- The feature-312 write gate on `RegisterBrokerAccount` / broker-account writes: unchanged.
- The `resolveAccount` sole-account rule: unchanged. Deactivated rows are already absent from the
  pool it counts.
- `LoadBrokerPool`'s owner-less skip-and-WARN branch: kept as the guard for any future owner-less row.
- Re-owning rows, or a UI/agent surface for operators to manage owner-less accounts.
- Rewriting, cancelling or reconciling the orders of deactivated accounts with the broker (FR-4).
- A production row count: waived by the standing operator ruling (production out of scope, never launched).
