# Design: fix-trading-broker-accounts

**Created**: 2026-11-30
**Rounds**: 2 (full; termination: approved)
**Approved by**: operator standing authorization @ 2026-11-30 (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'; rounds >= 2, no Floor breach, no blocking objection, no @AC CHANGE)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Two independent changes, both internal to xstockstrat-trading. Neither has a consumer surface: no RPC, UI segment or agent tool changes. The observable effects are trading boot logs (AC-1) and fill-poller behavior (AC-2/AC-3/AC-5).

### (1) Migration `013_deactivate_ownerless_broker_accounts` (D-4, D-5)

Files: `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.{up,down}.sql`. The next free number after the `012_bracket_legs` tip is 013 (recon.md:36, recon.md:70).

- **Up:** `UPDATE trading.broker_accounts SET is_active = FALSE, updated_at = NOW() WHERE user_id = '' AND is_active;`
  - It mirrors the `DeactivateBrokerAccount` SQL shape (recon.md:33, recon.md:45).
  - A header comment explains why it deactivates rather than re-owns (FR-1). `user_id` is never modified, which protects feature-312 `@AC-2` and feature-315 `@AC-1` (recon.md:58-59).
  - The predicate excludes rows it has already changed, so a re-run is a no-op (FR-2/AC-4; recon.md:45, recon.md:89).
- **Down:** a comment-only no-op. Precedent: `services/xstockstrat-analysis/migrations/029_seed_fundamentals_blend_strategy.down.sql` (recon.md:46). A predicate-driven reactivation cannot tell the rows 013 deactivated from rows that were already inactive. Rollback is therefore an operator `UPDATE` by captured id.
- **Precondition gate (D-4):** before the merge that ships 013, capture the active `user_id = ''` id list read-only into `context.md`, via `operator-db-access.md`, for each environment (dev, prod, homelab). The migration reaches every environment through the deploy migration run, so this is not a trailing doc step (recon.md:92).
- **Approval:** DBA plus service owner (recon.md:70).
- **Verification:** run up/up/down/up via `scripts/db-migrate.sh`. Spec decides whether a trading rerun assertion is also needed (recon.md:87).

### (2) Per-tick pre-resolution of the sole-account fallback in `pollFills` (D-1, D-2, D-3, D-6, D-7)

The fix site is `pollFills` at `trading.go:1850`. Its sole-account fallback is at `:1881-1893`, and the WARN/`continue` is at `:1894-1897` (recon.md:21-25). Putting the guard here covers both the restart path and the runtime `DeregisterBrokerAccountSvc` path, which leaves orders in `s.orders` (recon.md:30, recon.md:77-80).

**Gate.** The pre-resolution runs only when `len(brokerMap) == 1`. Pools with 0 or 2+ entries, and orders whose `account_id` is in the pool, make no DB call (recon.md:86).

**Binding placement (D-6).**
- `brokersMu` is released at `:1862`, and `s.mu` at `:1878` (recon.md:22-23).
- Collect the distinct unpooled `order.AccountId` values from the local `candidates` slice only after `s.mu.Unlock()`.
- No `GetBrokerAccount` call may run while either lock is held.

**Lookup (D-1).**
- Call the existing `s.accountRepo.GetBrokerAccount` once per distinct id. It has no `is_active` filter, so inactive rows are found too (recon.md:32, recon.md:44).
- All calls share one `context.WithTimeout(ctx, brokerCallTimeout(s.cfgW))`. This calls `brokerCallTimeout` directly, not through `alpacaCallContext`, which is unbounded for IBKR (R-1).
- Each verdict goes into a map local to the tick. There is no cache across ticks (D-2, R-2).

**Verdicts.**
- `errors.Is(err, pgx.ErrNoRows)`: adopt the sole entry. This keeps the legacy `alpaca-default` fallback (FR-5/AC-3; recon.md:38, recon.md:44).
- A row is found, whether inactive, OFFLINE or active but not in the pool: skip with the existing WARN `fill poll: no broker for account` (FR-3/AC-2; D-3, consistent with `@AC-8 @feature-157`, recon.md:54).
- Any other error, including the batch deadline: skip with the same WARN plus an `error` attribute. This fails closed (R-5).

**Tick semantics (D-7).**
- A skipped order counts toward neither `polled` nor `failed`. This includes an order skipped because of a lookup DB error.
- So a lookup error never marks the tick failed. A `GetOrder` failure stays the only trigger for a failed tick, which preserves `@AC-6 @feature-294` (recon.md:56, recon.md:85).
- During a DB outage, the WARN's `error` attribute is the only signal (R-7).

**What does not change.**
- No hunk in `StartFillPoller`, `logTick`, `pollBracketLegFills` or `resolveAccount` (recon.md:20, recon.md:28-29).
- `pollBracketLegFills` has no sole-account fallback, so FR-3 does not apply to it (recon.md:50).
- `applyBrokerOrderStatus` is untouched, and no order row is rewritten (FR-4).
- No new repo method (R-3, R-8), no new mutex, no cache and no new config key.
- No nil-guard in production code: `main.go` always wires `accountRepo` (recon.md:17).

### Tests (C-08)

**Audit of existing call sites (D-8).** The test files call `pollFills(` in these places:

| File | Call sites | Notes |
|---|---|---|
| `trading_bracket_adoption_test.go` | 1 (`:92`) | |
| `trading_bracket_leg_poll_test.go` | 21, all through `newLegPollSvc` | `newLegPollSvc` (`:63-67`) sets `cfgW` and leaves `accountRepo` nil |
| `trading_order_race_test.go` | 1 (`:30`) | |
| `trading_rate_limit_test.go` | 1 (`:385`) | |
| `trading_reconciliation_test.go` | 1 (`:560`) | |
| `trading_telemetry_test.go` | 6 | `:744-749` use an empty pool and `:606/:682` use pooled ids, so none reach the path |

`trading_bracket_test.go` has no call site.

- The spec classifies every site as "reaches" or "does not reach" by opening its test body.
- Each reaching site gets an `accountRepo` fake that defaults to `pgx.ErrNoRows`. Reuse `offlineAccountRepo` (`trading_offline_test.go:32`) or `fixedAccountRepo` (`trading_owner_scope_test.go:301`) (recon.md:47, recon.md:49).
- Existing assertions are not edited.

**New red-first tests (D-9).**
- Harness:
  - `newLegPollSvc`, which has a non-nil `cfgW`, with an injected `accountRepo`.
  - `fakeBroker` (`trading_bracket_test.go:28`) with an "unexpected GetOrder" `getOrderFn`, following the precedent at `trading_bracket_adoption_test.go:74-77`.
  - WARN capture as in `trading_broker_owner_gate_test.go:158` (recon.md:47-48).
- Cases:
  - **AC-2:** a row exists, so the order is skipped. No `GetOrder` is sent and the WARN fires.
  - **AC-3:** `ErrNoRows`, so the sole account is adopted.
  - **DB error:** the order is skipped, the WARN carries `error`, and the tick is not failed.
  - **AC-5:** pooled PARTIALLY_FILLED and FILLED handling is unchanged.
  - **OFFLINE:** an account that has a row but is OFFLINE is skipped.
  - **Distinct ids:** two orders that share an orphan id cause one query.
  - **Counting fake:** zero `GetBrokerAccount` calls for a 1-entry pool where every order is pooled, a 0-entry pool, and a 2-entry pool. This guards `@AC-34` and `@AC-8`.

### Docs

- `services/xstockstrat-trading/docs/reconciliation.md` near `:48` (recon.md:40).
- The owner-gate paragraph in the trading `CLAUDE.md`.
- The trading `CLAUDE.md` Config Keys row for `broker.timeout_ms`. It must now also say that it bounds the batch of account lookups made by the fill-poller fallback (D-10).
- A `context.md` Open Thread for the O-2 follow-up.

### Build order

0. Id-capture gate.
1. Red tests and the call-site audit table.
2. Pre-resolution and the verdict branch.
3. Migration 013 plus its up/up/down/up verification.
4. Docs.

## Rejected Alternatives

- `R-1` Bounding the fallback DB lookup with `alpacaCallContext` or a hardcoded timeout literal. Rejected because `alpacaCallContext` is unbounded when the sole entry is IBKR, and a literal breaks the no-hardcoded-values config rule.
- `R-2` A positive or negative verdict cache on `TradingService` that lives for the whole process. Rejected because pre-resolving per tick already bounds the cost, without an extra mutex or invalidation state (C-18).
- `R-3` An in-memory set of known account ids, maintained at `LoadBrokerPool`/`Register` (alternative A). Rejected because it needs a new repo method and write-path hooks, loses the reuse of `GetBrokerAccount`, and goes stale when rows are created out of process.
- `R-4` Excluding orders at hydration time in `LoadInflightOrders`. Rejected because it misses the runtime `DeregisterBrokerAccountSvc` path, which leaves orders in `s.orders` (`trading.go:3606-3611`).
- `R-5` Falling back to the sole account when the lookup returns a DB error. Rejected because it brings back the cross-account `GetOrder` that FR-3 forbids.
- `R-6` Throttling the orphan-order WARN to once per order id per process. Rejected because it adds per-order state (C-18) and changes what AC-2 observes on later ticks.
- `R-7` Counting a fallback lookup DB error as a failed poll in the tick. Rejected because `failed` could then exceed `polled`, which changes what the `@AC-6` counters mean. The WARN's `error` attribute carries the outage signal instead.
- `R-8` A single `WHERE id = ANY($1)` batch query for the fallback ids. Rejected because it needs a new repo method and loses the reuse of `GetBrokerAccount`, for an N that is almost always 0 or 1 (C-18, same reasoning as R-3).

## Open Risks

- [ ] **Timeout coupling.** The DB-batch bound is tied to `broker.timeout_ms`. Raising that key for slow broker HTTP also raises the worst-case DB stall per tick. Accepted, and documented in the Config Keys row. To be addressed at: the docs step.
- [ ] **DB outage.** While the DB is down, a 1-account pool with unpooled orders waits up to one `broker.timeout_ms` per tick and skips those orders. The tick still logs ok, so the WARN's `error` attribute is the only signal. To be addressed at: the pre-resolution step, where the DB-error unit case asserts this.
- [ ] **Rollback.** Rolling back 013 depends on the id capture made before it is applied (the D-4 gate). Without that capture there is no precise restore. To be addressed at: Step 0, the precondition gate.
- [ ] **Capture in every environment.** The pre-migration capture must run read-only in dev, prod and homelab. AC-4 expects zero matches on homelab. To be addressed at: Step 0.
- [ ] **Manual call-site classification.** The audit classifies each test body by hand. A misclassified site shows up as a nil-interface panic in tests: it blocks the step but is not a behavior bug. To be addressed at: the red-test and audit step.
- [ ] **Orphan-order WARN.** In-flight orders left on deactivated accounts log the WARN on every tick, indefinitely. Accepted. A follow-up (WARN dedupe, or a disposition path for operators) is tracked as a context.md Open Thread. To be addressed at: a future feature; out of scope here (FR-4).

## Constitution Rules Touched

- `C-08` — honored by: red-first unit tests for AC-2, AC-3, AC-5, the DB error, OFFLINE, distinct ids and the counting fake; plus the call-site audit, so that no existing test panics.
- `C-11` — honored by: assumptions surfaced and debated over 2 rounds. The binding placement outside the locks (D-6) and the tick semantics (D-7) are recorded as constraints for the spec (O-4, O-5).
- `C-16` — honored by: every existing `@AC` this touches is PRESERVE, and none is CHANGE (see below).
- `C-18` — honored by: no cache, no new repo method, no new mutex, no WARN throttle and no new config key (R-2, R-3, R-6, R-8).
- `P-02` — honored by: the orchestrator mediated proposer and adversary in both rounds; neither saw the other's raw output.
- `P-03` — honored by: every claim cites recon.md or file:line evidence checked this session. Where a site could not be classified, the decision was deferred to the spec, which must open each test body, instead of being guessed.
- Floor (`F-*`): no breach in either round.

## Business Rules Touched (C-16)

- PRESERVE `@AC-34 @FR-11 @feature-347` "The fill poller does not stall on a throttled Alpaca account" (`services/xstockstrat-trading/acceptance/alpaca-adaptive-rate-limit.feature`). Not regressed: the lookup runs only for a 1-entry pool that has unpooled orders, and the counting-fake test asserts zero DB calls on the common path.
- PRESERVE `@AC-6 @FR-2 @feature-294` "A loop writes one record per successful tick and none for a failed tick" (`services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature`). Not regressed: there is no hunk in `StartFillPoller` or `logTick`, a lookup error counts as neither polled nor failed, and a `GetOrder` failure stays the only trigger for a failed tick (D-7).
- PRESERVE `@AC-8 @FR-7 @feature-157` "Broker pollers skip offline accounts" (`services/xstockstrat-trading/acceptance/offline-account-portfolios.feature`). Not regressed: OFFLINE entries stay out of `brokerMap`. Their unpooled orders are now skipped instead of being cross-polled (D-3), and a unit case covers this.
- PRESERVE `@AC-45 @FR-1 @feature-294`, feature-312 `@AC-2`, feature-315 `@AC-1`, feature-169 `@AC-1`, feature-206 `@AC-1..3`, feature-358 `@AC-1..4`, feature-157 `@AC-15` and feature-163 `@AC-18` (recon.md:57-63). Not regressed: `user_id`, the halt columns and order rows are never modified, and fill handling on pooled accounts is unchanged (AC-5).
- No EXTEND and no CHANGE. FR-3 narrows a de facto fallback that no promoted rule covers (recon.md:64). So no operator decision is needed under C-16.

## Rounds

- **Round 1 (/sdd-batch, 2026-11-30).**
  - Settled D-1..D-5: the per-tick pre-resolution guard, no persistent cache, OFFLINE and unpooled accounts skipped, the id-capture precondition gate, and the deactivating migration with a no-op down.
  - Locked R-1..R-5.
  - Opened O-1..O-3, none blocking.
- **Round 2 (/sdd-batch, 2026-11-30).**
  - Settled D-6..D-10: the binding placement outside the locks, the lookup-error tick semantics, the corrected call-site audit list, the test harness plus the counting-fake guard, and acceptance of O-2 and O-3 with the `broker.timeout_ms` doc update.
  - Locked R-6..R-8.
  - Closed O-1..O-3.
  - Opened O-4..O-8, none blocking. They are constraints for the impl-spec, to be checked in its review loop.
- **Termination: approved.** The adversary verdict was SOUND. There was no Floor breach, no blocking objection, no `@AC` CHANGE and no reopen petition. The design was auto-approved under the operator's standing authorization once rounds >= 2.
