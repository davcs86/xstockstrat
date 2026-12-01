# Recon: fix-trading-broker-accounts

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: feature/fix-trading-broker-accounts@8afe4eaac (contains origin/main-dev@c1d66ca3b)
**Affected services**: xstockstrat-trading

---

## Objective

Some `trading.broker_accounts` rows still have `user_id = ''` from before feature 312 added the owner gate. A new trading migration `013` deactivates them, which is FR-1/FR-2: deactivate, do not re-own; idempotent; the down is a deliberate no-op. `pollFills` must also stop routing an in-flight order through the sole remaining pool account when that order's `account_id` names a `broker_accounts` row that is not in the pool (FR-3). Orders whose `account_id` has no row keep the legacy fallback (FR-5). Order rows are never rewritten (FR-4).

## Codebase Map

- **`xstockstrat-trading`** (Go)
  - Entry point, startup order: `cmd/server/main.go:117` `svc.LoadBrokerPool(ctx)` → `:124` `svc.LoadInflightOrders(ctx)` → `:129` `go svc.StartFillPoller(ctx)`.
  - Owner-less skip (kept, Out of Scope): `internal/service/trading.go:297` `LoadBrokerPool`. The rows come from `s.accountRepo.ListActiveBrokerAccounts(ctx)` (`:298`). Lines `:307-310` hold `if rec.UserID == "" { slog.WarnContext(ctx, "LoadBrokerPool: account has no owner, skipping account", "account_id", rec.ID); continue }`.
  - Hydration: `internal/service/trading.go:345` `LoadInflightOrders`. It calls `s.repo.ListSubmittedOrders(ctx)` (`:346`) and copies every order into `s.orders` with no account filter (`:351-355`). The repo implementation is `internal/repository/trading_repo.go:316` (NEW/PARTIALLY_FILLED with `broker_order_id` set, no account predicate).
  - `resolveAccount` (unchanged, Out of Scope): `internal/service/trading.go:364`.
  - Fix site: `internal/service/trading.go:1850` `pollFills`.
    - `:1854-1862`: snapshot of the pool under `brokersMu.RLock` into a local `brokerMap`, skipping OFFLINE.
    - `:1864-1877`: candidates are orders with a non-empty `BrokerOrderId` that are not FILLED/CANCELED/REJECTED/EXPIRED.
    - `:1881-1893`: the sole-account fallback: `entry, ok := brokerMap[order.AccountId]`, then `if !ok { if len(brokerMap) == 1 { … ok = true } }`.
    - `:1894-1897`: the WARN `fill poll: no broker for account` (`order_id`, `account_id`), then `continue`.
    - `:1899-1909`: `polled++`, `entry.client.GetOrder(...)` (`:1901`), the WARN `fill poll: broker GetOrder failed` (`:1904`), then `s.applyBrokerOrderStatus(...)` (`:1909`).
    - `:1911`: `s.logTick(...)`. `:1912`: `s.pollBracketLegFills(ctx, brokerMap)`.
  - Bracket-leg poll: `internal/service/trading.go:1938` and `:1950` key `brokerMap[accountID]` and `continue` when it is absent. There is **no** sole-account fallback there, so FR-3 does not apply to it.
  - `StartFillPoller`: `internal/service/trading.go:1827`. It calls `s.pollFills(ctx)` on each tick (`:1837`). The diff must have no hunk here (feature-294 `@AC-6`).
  - Runtime deregistration: `internal/service/trading.go:3595` `DeregisterBrokerAccountSvc`. It calls `s.accountRepo.DeactivateBrokerAccount` (`:3606`) and then `delete(s.brokers, accountID)` (`:3610`). It does **not** remove that account's in-flight orders from `s.orders`. See Risks.
  - Account repository: `internal/repository/account_repo.go:42` `AccountRepository`.
    - `GetBrokerAccount` is declared at `:45`; the implementation is at `:100`. It runs `SELECT … FROM trading.broker_accounts WHERE id = $1` with **no `is_active` filter**, so it returns inactive rows too. On error it returns `fmt.Errorf("GetBrokerAccount %s: %w", id, err)` from `scanBrokerAccount` (`:177`), which returns the raw `row.Scan` error. A missing row therefore surfaces as a wrapped `pgx.ErrNoRows`, and `errors.Is` can tell it apart from other DB errors.
    - `DeactivateBrokerAccount` (`:114`) runs `SET is_active = FALSE, updated_at = NOW() WHERE id = $1`. This is the same SQL shape FR-1 needs.
    - `ListActiveBrokerAccounts` (`:47`, implementation `:124`) filters `WHERE is_active = TRUE`.
  - The only current caller of `GetBrokerAccount` that handles "not found" is `DeregisterBrokerAccountSvc`. It maps **any** error to `codes.NotFound` (`trading.go:3601`), so no caller today separates no-row from DB error.
  - Last migration: `012_bracket_legs.up.sql` (`services/xstockstrat-trading/migrations/`). Its `.down.sql` is the single line `DROP TABLE IF EXISTS trading.bracket_legs;`.
    - Table DDL is in `002_broker_accounts.up.sql`: `user_id TEXT NOT NULL` (`:7`), `is_active BOOLEAN NOT NULL DEFAULT TRUE` (`:6`), `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()` (`:10`), partial index `broker_accounts_active_idx … WHERE is_active = TRUE` (`:14`).
    - The legacy default account id comes from `003_orders_account_id.up.sql:2` (`account_id TEXT NOT NULL DEFAULT 'alpaca-default'`). This is the FR-5 / AC-3 case.
  - Config-read pattern: none is needed. For reference, `fill_poller.interval_ms` is read via `s.cfgW.GetFloat` at `trading.go:1838`, and no new key is introduced.
  - Service docs: `services/xstockstrat-trading/docs/reconciliation.md:5` documents `pollFills`, and `:48` documents the `LoadBrokerPool` owner-less skip. Neither documents the sole-account fallback, so the fix may need to add a line here.

## Patterns to REUSE

- **"Does a `broker_accounts` row exist for this id (active or not)?"** → reuse `AccountRepository.GetBrokerAccount` (`account_repo.go:45/100`). It has no `is_active` filter. Tell no-row apart from DB error with `errors.Is(err, pgx.ErrNoRows)`, which is the repo's own idiom (`internal/repository/bracket_repo.go:164`, `offline_baseline_repo.go:212`, `order_intent_repo.go:80`). Do not add a new repo method unless design rejects the per-order lookup (see Risks: the lookup cost, and what to do on a DB error).
- **FR-1 SQL** → mirror `DeactivateBrokerAccount`'s `SET is_active = FALSE, updated_at = NOW()` (`account_repo.go:114`), with the predicate `WHERE user_id = '' AND is_active`. This predicate is idempotent by itself: a re-run matches nothing, which satisfies AC-4.
- **No-op down migration** → precedent `services/xstockstrat-analysis/migrations/029_seed_fundamentals_blend_strategy.down.sql`, which is comment-only. Its stated reason is "a down may delete only rows it can prove it wrote". Comment-only downs also exist in `config/029_…` and `031_…`.
- **WARN-capture test for the owner-less skip** → `internal/service/trading_broker_owner_gate_test.go`. The pieces are `ownerGateAccountRepo` (`:21`), `ownerGateService(repo)` (`:37`), `blockBrokerHTTP` (`:44`, which fails on any broker HTTP call), and the WARN assertion (`:158`). The base fake is `offlineAccountRepo` (`trading_offline_test.go:32`; its `GetBrokerAccount` is at `:44`).
- **`pollFills` unit harness** → `newLegPollSvc(map[string]brokerPoolEntry{…}, repo, ledger)` (`trading_bracket_leg_poll_test.go:63`, used at `:310`). The fake broker is `fakeBroker` (`trading_bracket_test.go:28`, `GetOrder` at `:66`). Another `pollFills` caller is `trading_bracket_adoption_test.go:92`. Seven test files call `pollFills(` in total.
- **Account-repo fakes for a "row exists but inactive" or "no row" stub** → `mockResumeAccountRepo` (`trading_resume_account_test.go:25`, `GetBrokerAccount` `:44`) and `fixedAccountRepo` (`trading_owner_scope_test.go:301`, `GetBrokerAccount` `:315`).
- **Enumerate every pool-keyed site** → ledger `insights.md:2451-2453` (feature 157): when a pool-membership rule changes, list every site that ranges over or is keyed by `s.brokers`. Here only `pollFills` has a sole-account fallback over unpooled orders. `pollBracketLegFills` skips absent accounts (`:1938`, `:1950`), and `resolveAccount` is out of scope.

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-8 @FR-7 @feature-157` "Broker pollers skip offline accounts" (`services/xstockstrat-trading/acceptance/offline-account-portfolios.feature`). The fill, position-sync and credential-health pollers skip OFFLINE accounts. The new FR-3 skip must not change this, and OFFLINE entries stay out of `brokerMap` (`trading.go:1857-1859`).
- **PRESERVE** `@AC-34 @FR-11 @feature-347` "The fill poller does not stall on a throttled Alpaca account" (`services/xstockstrat-trading/acceptance/alpaca-adaptive-rate-limit.feature`). On a throttled tick, `pollFills` sends no `GET /v2/orders/{id}`, the tick finishes in under 100 ms, and no `loop tick ok` is written. A new skip branch must leave all three unchanged. A per-order DB lookup could add latency to the tick; see Risks.
- **PRESERVE** `@AC-6 @FR-2 @feature-294` "A loop writes one record per successful tick and none for a failed tick" (`services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature:46-47`). `loop tick ok` is written only on success, a failure logs the WARN `fill poll: broker GetOrder failed`, there is no sleep, and the trading.go diff has no hunk inside `StartFillPoller` (`:1827`). The FR-3 check must not change when `loop tick ok` is written.
- **PRESERVE** `@AC-45 @FR-1 @feature-294` "Repeated systemic escalation is countable and the broker label covers IBKR" (`services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature:55-56`). Its last `Then` (`:62`) says "fill handling for a PARTIALLY_FILLED then FILLED order is unchanged". This is the same guarantee as FR-4 and this feature's AC-5. The scenario-recon digest left this @AC unresolved; this recon re-grepped and resolved it.
- **PRESERVE** `@AC-2 @regression @feature-312` "Broker-account identity is never filed under a placeholder owner" (`docs/sdd/business-rules/platform.feature`, around line 2833). The feature-312 write gate stays, and rows are deactivated, not re-owned.
- **PRESERVE** `@AC-1 @regression @feature-315` "an automatic account halt alert targets the account owner" (`services/xstockstrat-trading/acceptance/fix-alert-event-targeting.feature`). Alert targeting reads `broker_accounts.user_id`, so the migration must not modify `user_id`.
- **PRESERVE** `@AC-1 @FR-1 @FR-2 @feature-169` "ResumeAccount clears persistent and in-memory halt state" (`services/xstockstrat-trading/acceptance/resume-halted-account.feature`). The migration leaves the halt columns on `broker_accounts` untouched.
- **PRESERVE** `@AC-1 @regression @feature-206` (and `@AC-2`, `@AC-3`) (`services/xstockstrat-trading/acceptance/fix-reconciliation-false-halt.feature`). `reconcileTick` takes its truth from the DB, from `trading.orders`, and FR-4 rewrites no order row.
- **PRESERVE** `@AC-1`..`@AC-4 @regression @feature-358` (`services/xstockstrat-trading/acceptance/fix-trading-reconcile-reads.feature`). These cover reconcile page reads and the position-check-skipped counter, on pooled accounts only. Low relevance.
- **PRESERVE** `@AC-15 @FR-1 @feature-157` and `@AC-18 @FR-8 @feature-163` "Deregistering an offline account purges …" (`docs/sdd/business-rules/platform.feature`). Deregistration semantics do not change. The migration only deactivates rows, OFFLINE owner-less rows included, so no purge side effect is introduced.
- **EXTEND / CHANGE**: none found. No existing @AC states the `pollFills` sole-account fallback, the `LoadBrokerPool` owner-less WARN, or `resolveAccount`'s sole-account rule. They appear only in `services/xstockstrat-trading/CLAUDE.md` and `docs/reconciliation.md:48`. FR-3 deliberately **narrows** a de facto behaviour that no promoted rule covers: a known-but-unpooled account now skips. FR-5 keeps the unknown-account case unchanged. This feature's AC-2 and AC-3 are the first scenarios to state either rule. The design adversary should confirm that the narrowing touches no guarantee.
- Only xstockstrat-trading is affected, and its suite directory `services/xstockstrat-trading/acceptance/` exists.

## Dependencies

- Proto/RPC: none.
- Migration: next number `013` for `services/xstockstrat-trading/migrations/` (tip `012_bracket_legs`). It touches only the `trading` schema, and the down is a deliberate no-op (product-spec Fix Scope). Approval: DBA + service owner (root CLAUDE.md § Approval Flow).
- Config keys: none.
- Inter-service edges: none new.
- New env vars / ports: none.

## Risks / Not-found

- **The check location decides coverage of a runtime path.** `DeregisterBrokerAccountSvc` (`trading.go:3595-3610`) deactivates the row and deletes the pool entry, but it leaves that account's NEW/PARTIALLY_FILLED orders in `s.orders`. On later ticks those orders reach the `pollFills` fallback (`:1883-1893`). If exactly one other non-offline account is pooled, the order is cross-polled through that account's client: the same FR-3 defect, reached without a restart.
  - Filtering only at hydration in `LoadInflightOrders` (`:345`) would **not** cover this path.
  - A check inside the `pollFills` fallback would cover it.
  - Design must choose a mechanism knowing this, or record the runtime path as out of scope with its reason. AC-2 as written covers only the restart path.
- **Cost and failure mode of a `pollFills`-side lookup.** Today `pollFills` makes no DB call for the account-to-broker decision. A `GetBrokerAccount` call per unpooled order would add one query per tick for each such order. Under the default `fill_poller.interval_ms` 5000 (`trading.go:1828`), this happens every 5 s. Design needs to settle two things.
  - Whether to cache the verdict per account id. A row cannot be "un-created", so "row exists" is stable once observed.
  - What a DB error (not `ErrNoRows`) means. Fail closed (skip and WARN) or fall back? The safe reading of FR-3 is fail closed.
  - Whatever is chosen must keep the throttled-tick bound of feature-347 `@AC-34` (under 100 ms) and the `loop tick ok` semantics of feature-294 `@AC-6`.
  - Also decide whether a skipped order counts toward `polled`, `failed` or neither in `logTick` (`:1911`). Today the existing `continue` at `:1896` counts it in neither.
- **Lookups only pay when the fallback would fire.** The lookup only matters when `len(brokerMap) == 1` and the account is absent. When the pool has 0 or 2+ non-offline accounts, today's code already skips with the WARN. A design that gates the lookup on that condition avoids a DB call on the common path.
- **Migration-rerun assertions (ledger `fails.md:4124`).** A data migration must update every earlier assertion that pins the old table contents. `scripts/migration-assertions/` has no `trading-*` file, and none of its files mention `broker_accounts` (grep: none). `scripts/migration-rerun.py` lists `trading` among its schemas (`:31`), but its replay passes target the 224/225 contract files and the config/analysis/ingest/indicators R-files. Check at spec whether trading `013` needs a rerun assertion or whether a plain `scripts/db-migrate.sh` up/up/down/up run is enough to show AC-4 idempotency.
- **Data-migration trap (ledger `fails.md:2257`, feature 192).** Changing stored rows can break readers still keyed on the old state. Here the only readers of `is_active` are `ListActiveBrokerAccounts` (the pool) and owner-scoped list reads, which already hide owner-less rows (feature 312). No reader depends on an owner-less row being active. The adversary should re-verify this.
- **Concurrent writer (insights `insights.md:1220`).** There is no concurrent writer of `user_id = ''` rows: feature 312 gates every write on a non-empty caller. The predicate `WHERE user_id = '' AND is_active` already re-checks itself, so no pre-flight quiesce is needed.
- **Not found:** an existing test of the `pollFills` sole-account fallback with an unpooled `account_id`. The only sole-fallback test, `TestResolveAccount_SkipsOfflineInSoleFallback` (`trading_offline_test.go:377`), covers `resolveAccount`, not `pollFills`. A grep across the 7 `pollFills(` test files for `len(brokerMap) == 1` or a sole-fallback name found no `pollFills` case. AC-2 and AC-3 need new tests (C-08/C-15).
- **Not found:** a repo helper that returns "missing" versus "inactive" as a typed result. `GetBrokerAccount` plus `errors.Is(err, pgx.ErrNoRows)` is the closest existing shape.
- **Not opened:** the body of `applyBrokerOrderStatus` and the defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`. product-spec.md already carries the report's facts, and FR-4 leaves `applyBrokerOrderStatus` unchanged. Pre-migration id list: product-spec records one DO-staging row (`6c9252af-…`). Fix Scope says the rollback id list is recorded in `context.md`; it is not there yet, so it must be captured before `013` is applied.
- **Path note:** the orchestrator's task text named the feature dir as `docs/roadmap/features/docs/roadmap/features/379-fix-trading-broker-accounts/`, with the path prefix doubled. This recon is written to the real directory, `docs/roadmap/features/379-fix-trading-broker-accounts/`.

## Recommended Scope

Advisory, not binding:

1. **Migration `013_<slug>`.**
   - Up: `UPDATE trading.broker_accounts SET is_active = FALSE, updated_at = NOW() WHERE user_id = '' AND is_active;`, plus the migration header comment.
   - Down: comment-only no-op, citing why a predicate reactivation is unsafe.
   - Verify: apply twice (AC-1, AC-4), then down and up.
2. **`pollFills` FR-3 guard.** Change only the fallback branch (`trading.go:1883-1893`): before adopting the sole entry, confirm the order's `account_id` has no `broker_accounts` row. Mechanism, caching and DB-error policy are for design. No hunk in `StartFillPoller`.
   - Red-first tests:
     - AC-2: a known-inactive row with one pooled account gives no `GetOrder`, the WARN, and an unchanged order.
     - AC-3: no row gives `GetOrder` and the status applied.
     - AC-5: pooled PARTIALLY_FILLED and FILLED handling is unchanged.
     - A DB-error case.
3. **Docs.** Add a line to `services/xstockstrat-trading/docs/reconciliation.md` (near `:48`) and to `services/xstockstrat-trading/CLAUDE.md` describing the narrowed fallback. Capture the pre-migration id list in `context.md` before rollout.
