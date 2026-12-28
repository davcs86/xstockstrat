# xstockstrat-trading — order/broker reconciliation and sync observability

## Order Status Reconciliation

The fill poller (`pollFills`) calls `GetOrder` for every non-terminal order and maps the broker
status via `alpacaStatusToProto`. Terminal statuses (`FILLED`/`CANCELED`/`EXPIRED`/`REJECTED`)
stop reconciliation for that order. **Transient or unrecognized broker statuses map to
`ORDER_STATUS_UNSPECIFIED` and are skipped** — they never overwrite the order's current status,
so reconciliation continues until a real terminal status arrives. In particular, Alpaca's
**`done_for_day`** is non-terminal: it is reported for a `day` order at market close before the
order settles to its true terminal state (`expired` or `filled`). It must **not** map to
`CANCELED` — doing so previously froze the order in a wrong terminal state, after which the poller
stopped and never captured the eventual `expired` (UI showed CANCELED while the broker showed
expired).

Feature 347: on every non-IBKR account each `GetOrder` poll runs under a deadline of one
`trading.broker.timeout_ms`, so the Alpaca client makes exactly one attempt per order. A throttled
`GetOrder` (HTTP 429, or a refusal while the account's rate-limit window is exhausted) is a failed
poll for that order, logged as `fill poll: broker GetOrder failed`; a tick whose every poll failed
writes no `loop tick ok` record, and the order is polled again on the next tick.

Feature 379 (FR-3/FR-4): the sole-account fallback applies only when the pool holds exactly one
non-OFFLINE account, and only to an order whose `account_id` has **no** `trading.broker_accounts`
row, such as the legacy `alpaca-default` (migration `003`). An order whose account has a row but is
not pooled (inactive, OFFLINE, or skipped at load) is skipped with the WARN
`fill poll: no broker for account`. A lookup error also skips the order, with the same WARN plus
`error`, and fails closed; such skips count as neither polled nor failed, so the tick is not failed.
Orders on deactivated accounts keep their status, are never cross-polled, and log the WARN on every
tick.

## Broker State Reconciliation

`StartReconciliationPoller`/`reconcileTick` (feature 102) periodically compares open orders and
positions against broker truth via `Broker.ListOrders()`/`GetPositions()`, independent of the
fill poller — it is the only path that detects an order placed directly through the broker's own
dashboard, regardless of fill state. A candidate mismatch (unknown broker order, quantity
discrepancy, or missing broker order) must persist across `1 + trading.reconciliation.grace_ticks`
consecutive ticks before it becomes a real finding — a routine partial fill or propagation delay
resolves on its own with no ledger event and no halt (self-heal). A real finding emits
`reconciliation.mismatch_found`, a CRITICAL alert, and routes to the **ordinary, per-account**
halt (`HaltSource_HALT_SOURCE_RECONCILIATION`, reusing feature 030's `broker_accounts.halted`
mechanism). Only routable accounts are compared (`brokerPoolEntry.routable()`): an offline account,
and a live account pooled without a client while `LIVE_TRADING_ENABLED` is off, are skipped.

The `halt` and `reconciliation` CRITICAL alerts are targeted at the account owner (`TargetUserId` = the pool entry's
owner) and name the account as `<display name> (<mode>)` (`accountLabel`; the bare id for an account outside the pool);
an empty owner logs WARN `alert owner unresolved` and sends the alert untargeted (feature 315). The owner
cannot resume, and admins get no in-product signal or account id: they use the Grafana rule `xstk-trading-account-halt`
and the Loki ERROR line `account halted` until the follow-on `admin-halted-accounts-read` ships. The
`reconciliation.mismatch_found` ledger owner stays NULL.

The `unknown_broker_order` classification is **DB-grounded, not memory-only**. A broker order the
in-memory map (`s.orders`) doesn't recognize is not immediately foreign: `s.orders` holds only this
process's own orders plus `LoadInflightOrders`' NEW/PARTIALLY_FILLED hydrate (recently canceled orders are
only followed for late fills, outside `s.orders`), so a legitimate order
the platform placed that has since reached a terminal state (FILLED/CANCELED/EXPIRED/REJECTED) is
absent from memory yet still persisted in `trading.orders`. Three kinds of unmatched broker order are
dropped first, with their candidate cleared (`ignorableUnmatchedOrder`): one whose raw status is
`replaced` or `pending_replace` — the replaced half of an edit; a foreign edit still halts through its
unknown successor — one that is `rejected` without a fill and has a `replaces` id (a rejected replacement, feature
413), and one that finished before the account was registered: the order's creation
time and the pool entry's `registeredAt` (the account row's `created_at`) are both set, the order was
created strictly before the registration, and its raw status is `filled`, `canceled`, `expired` or
`rejected`. There is no clock margin — an equal or missing time halts — and IBKR's order list carries
no creation time, so the registration-time filter never applies to an IBKR account. Before flagging
any remaining unmatched broker order, `reconcileTick` calls `reconcileOrderLookup.KnownBrokerOrderIDs` (one DB round-trip per tick,
scoped to the account's unmatched IDs, matching `trading.orders` **and** the bracket leg ids in
`trading.order_brackets`) — only an order the platform
has **no persisted record of at all** is a genuine `unknown_broker_order`. The leg ids are recorded at the entry's
complete fill (feature 417). Before that, an Alpaca leg counts as known when its entry is known, the leg has no fill and no
`replaces` id; `ListOrders` asks for nested legs and returns each as its own row with `ParentOrderID` (feature 414).
A leg changed at the broker's own site still halts. Comparing against memory alone previously misclassified
every historical terminal order the platform itself placed as foreign, halting the account on a
routine restart; that was an observed production false halt. A transient DB lookup error is
**fail-safe**: the account's unknown-order check is skipped for that tick (re-evaluated next tick),
never a false halt. `emitReconciliationFinding`/`haltAccount` still no-op once the account is
already halted (any source) — defense-in-depth so any residual re-observation of the same order
can't re-fire the ledger event, CRITICAL alert, and ERROR log every tick; nothing in this service
clears a halt except the admin-gated `ResumeAccount` RPC (`ResumeAccountSvc`), so a later finding against an already-halted
account changes no trading behavior.
`reconcileTick` itself also throttles the broker calls (`ListOrders`/`GetPositions`) for an
already-halted account to `trading.reconciliation.halted_poll_interval_ms` (default 5 min) instead
of the ordinary `interval_ms` cadence (`shouldPollHaltedAccount`) — still eventually observing the
account (e.g. a manual broker-dashboard order), just not at full rate for one that already can't
trade. The **position-side** quantity check is **DB-grounded** the same way (feature 206). A broker position
that disagrees with `xstockstrat-portfolio`'s `ListPositions` projection is not immediately a foreign
position: the projection can legitimately lag (fill→`order.filled`→portfolio fold) or be transiently
zeroed by an empty `account.positions.synced`. The `ListPositions` projection is read page by page
(500 per page, each page under its own `broker.timeout_ms` deadline); any page error, deadline, empty
page with a token, repeated `next_page_token` or duplicate symbol skips that account's position-side
check for the tick (no candidate, no halt, not a failed broker read, no lift of a block), and the account is re-checked next tick
(feature 358). Before halting, `reconcileTick` calls
`reconcilePositionLookup.NetFilledQtyBySymbol` (one grouped DB round-trip per tick, scoped to the
diverging symbols) — the platform's own net filled qty per symbol from `trading.orders`, **deduped
`DISTINCT ON (order_id)`** so a multi-row order isn't double-counted. If the platform's own fills
already sum to the broker qty (`qtyApproxEqual`, abs ε 1e-6), the broker position is fully explained
and the candidate clears — **no halt**; only a broker qty the platform's orders can't account for (a
genuine dashboard order) halts. A lookup error is **fail-safe** (position check skipped for the tick,
never a false halt), mirroring the order side. Residuals (not closed; full list in feature 206
`context.md` § Archive Synthesis): a stalled `pollFills` leaving `trading.orders.filled_qty` stale;
corporate actions (splits) that change broker qty with no order; bracket-leg fills outside tracking
(feature 311: a tracked leg's fills count through `trading.bracket_legs.observed_filled_qty`, which
`NetFilledQtyBySymbol` adds under the same sign rule, but legs that closed before the cutover
(forward-only, D-42), a `BASELINE_RETIRED` leg's post-adoption remainder and tombstoned legs still do
not count); and the net being an unbounded
lifetime sum, so any untracked position-reducing fill skews it for that symbol from then on — each can
still trip the position-side halt. A net-zero foreign position is masked by design.

**A failed broker read affects only its own account.** `reconcileTick` writes no config and never
changes `platform.trading_state`. An account whose broker reads keep failing is **blocked**
(`brokerUnreachable`, in memory only — a restart forgets the block and the run):

- **Counts as a failed tick**: a `ListOrders` or `GetPositions` error on a polled, non-halted account
  that is neither `broker.ErrInvalidCredentials` nor `broker.ErrRateLimited`. The run is the counter
  `<account_id>:unreachable` in `reconcileCandidates`.
- **Skipped (the run is neither advanced nor reset)**: a read the broker refused for rejected
  credentials (401/403) or for a rate limit; an account whose credentials are already known invalid
  and a halted account inside its `halted_poll_interval_ms` cooldown (neither is polled); a tick whose
  context was cancelled, which returns at once.
- **Resets the run**: a tick in which both broker reads answered, even if the portfolio read or a DB
  lookup then fails. A halt, `ResumeAccount` and deregistration drop the run and the block.
- **Blocks** on the Nth failed tick in a row, N = `max(trading.reconciliation.unreachable_ticks,
  1 + trading.reconciliation.grace_ticks)` (default 10; both keys are read live each tick), so N is
  never inside the mismatch grace window. A halted account is never blocked:
  `BrokerAccount.broker_unreachable` is never true together with `halted`.
- **While blocked**: `PlaceOrder` and `ReplaceOrder` return `FailedPrecondition` "broker unreachable
  for account <label>: …" (checked after the halt, before `platform.trading_state`; a known-invalid
  credential adds "replace them first"). `CancelOrder` and the emergency flatten are not gated. Every
  account response reports `broker_unreachable` through `protoAccount`, the only production caller of
  `recordToProtoAccount`.
- **Lifts** on the first clean tick: both broker reads, the portfolio `ListPositions` read and both DB
  lookups succeeded and no mismatch was seen, one still inside its grace window included.
- **Alerts** (category `broker_connectivity`, targeted at the account owner, label
  `<display name> (<mode>)`): one CRITICAL "Broker unreachable: <label>" when the block starts, one
  WARNING "Broker reachable again: <label>" when it lifts.

The same tick first — before any comparison — resolves feature 101's `UNKNOWN`
order intents against broker truth (FR-6) — a ledger `order_intent.late_response_conflict` event
first (not yet emitted by 101 today, see the code comment on `resolveUnknownIntents`), falling
back to a broker-side scan by the derived client-order-id nonce for **Alpaca accounts only** (IBKR
never sends a customer-order tag on submission, so its `ListOrders` results never carry one to
match against) — a genuinely inconclusive intent is retried next tick, never guessed. A match gives the
platform order its broker order id when it has none and is still NEW (feature 404); the order is saved
before the intent is resolved. A tick that newly linked an order compares nothing else for that account and
drops its order and position candidates: the fill poller must first record the order's fill and legs.

## Position & Balance Sync Observability

The position-sync poller (`syncPositions`) emits no events on a quiet cycle, which previously made a
silent stall (every account skipped for invalid credentials, or a wedged broker/ledger call)
indistinguishable from a healthy idle service — zero log output for days. The poller now:

- Logs a per-cycle **heartbeat** at INFO: `position sync cycle complete accounts_synced=N accounts_skipped=M accounts_failed=K`.
- Runs a **watchdog**: WARNs `position sync stalled` when accounts are registered but none have synced for >3 intervals.
- WARNs (throttled to once per 15 min/account) when an account is **skipped for invalid credentials**, instead of a DEBUG line invisible at INFO.
- Logs broker **credential status transitions** (OK→INVALID at WARN; recoveries/first-observations at INFO) from the credential-health poller, so a credential that stops working is visible in logs, not only in the UI.

**Feature 294-signal-map-instrumentation** (the 60 s disabled recheck is a code constant; the other cadences are the `*.interval_ms` config defaults above):

- INFO `loop tick ok` carries `loop`, `duration_ms` and optional `state` (no `state` = work was done); a tick writes no record when every item that reached its fallible call failed. Written by `fill_poller` (5 s), `reconciliation` (60 s), `credential_health` (300 s; `disabled` every 60 s while off), `bracket_watchdog` (5 s) and `order_intent_sweeper` (5 s); states `idle`, `skipped`, `disabled`. `position_sync` keeps the heartbeat above and writes no `loop tick ok`, so a `|= "loop tick ok"` filter misses it; portfolio also has a `position_sync` loop, so filter on `service_name` too.
- Instruments: `trading.flatten.outcome{outcome}`, `trading.bracket.outcome{outcome}`, `trading.order_submit{broker_type, outcome accepted|rejected|uncertain|invalid_credentials}`, `trading.ledger_emit{event_type, outcome ok|retried_ok|failed}` (unknown event types map to `other`), `trading.alert_emit{alert_kind, outcome ok|failed}` (typed constants, no `other`), `trading.reconciliation.position_check_skipped{outcome rpc_error|deadline|cursor_invalid}` (feature 358). One skip increment means one account's position check was skipped for one tick, and a sustained non-zero rate means that account is going unreconciled; a deploy/shutdown produces a burst of `rpc_error` (cancelled tick ctx), so any alert needs a rate or for-duration window and must bring its `packages/otel/produced-signals.tsv` row.
- Load-bearing log: ERROR `flattenAndHalt: position lookup failed` (a non-NotFound lookup error; no flatten). `flattenAndHalt: no open position to flatten` is INFO.
