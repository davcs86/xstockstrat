# xstockstrat-trading — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (the Connect+gRPC adapter twin, enum→string/0→NULL persistence, broker credential sentinel) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects/doc-drift (phantom cached offline order, fictional indicators dependency) in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Go gRPC service responsible for order execution and trade lifecycle management. Submits orders to Alpaca's broker REST API (paper or live). Writes all order events to xstockstrat-ledger.

**Alpaca API ownership**: `xstockstrat-trading` is the sole integration point for Alpaca's **broker/order APIs** (`/v2/orders`, `/v2/account`). `xstockstrat-marketdata` owns Alpaca's **market data APIs** — these are separate API surfaces and separate responsibilities.

**Paper vs live**: the mode is a property of the broker account (`trading.broker_accounts.is_paper`), chosen at registration and never changed. `APPLICATION_ENV` does not decide it, and no config key or env var selects it (there is **no** `ALPACA_PAPER` env var). An order's mode is its account's: `PlaceOrder` rejects a stated `trading_mode` that contradicts the account with `InvalidArgument`, a live non-offline account requires `TRADING_MODE_LIVE`, and paper and offline orders may omit it. An empty `account_id` selects a sole live broker account only for an order that states `TRADING_MODE_LIVE`. A deployment trades live accounts only when `LIVE_TRADING_ENABLED` is exactly `true` (**Live-trading switch** below). Paper routes to `https://paper-api.alpaca.markets`; live routes to `https://api.alpaca.markets`.

**Order types & trailing stops**: `PlaceOrder` supports `market`/`limit`/`stop`/`stop_limit`/`trailing_stop`. A `trailing_stop` order requires **exactly one** of `PlaceOrderRequest.trail_price` / `trail_percent` (sent to Alpaca as `trail_price`/`trail_percent`); any other order type must leave both zero — both rules are validated up front with `InvalidArgument` so a bad request never reaches the broker as a 422. `ReplaceOrder.trail` updates a working trailing stop (Alpaca's PATCH body uses a single `trail`).

**Idempotency**: `PlaceOrder` forwards the internally-minted order ID as Alpaca's `client_order_id`, so a retried submission (a caller retry, or the emergency-flatten loop's `trading.order.max_retries`) is de-duplicated by the broker instead of placing a second order.

**Automatic position sizing**: `ComputePositionSize` triggers whenever `PlaceOrder` receives `qty <= 0` (FR-5) — an explicit `qty` bypasses it entirely (override mode). It sizes from account equity (`ListPortfolios`, not `GetPortfolio` — see the Config Keys table's `risk.max_concentration_pct` row), a Wilder ATR(14)-derived stop distance (`xstockstrat-marketdata` `GetBars`), the request's `confidence` (0.0–1.0, defaults to 1.0 when unset), and a portfolio concentration cap. **Fail-closed**, unlike the pre-existing warn-only `checkPortfolioRisk` below: missing/insufficient equity, bar history, or quote data aborts the order rather than sizing to a fallback value. `trading.risk.sizing_enabled=false` rejects any order submitted without an explicit `qty` instead of silently bypassing sizing.

**Broker account registration states the mode**: `RegisterBrokerAccount` requires `trading_mode` (`TRADING_MODE_PAPER` or `TRADING_MODE_LIVE`; UNSPECIFIED is `InvalidArgument`) and ignores the deprecated `is_paper` request field. An IBKR `ibkr_account_id` must match the mode by its `DU` prefix (a paper id starts with `DU`) at registration and at credential update — a mislabel guard, not proof of the account type. A live account, an offline one included, needs the trading scope (`middleware.RequireTradingScope`, bit `0x08`; `PermissionDenied` "trading scope required for a live account") on `RegisterBrokerAccount`, `UpdateBrokerAccountCredentials`, `PlaceOrder` and `ReplaceOrder`; cancel, confirm, deregister, reads, resume and the internal flatten do not check it. A live registration writes `account.live_registered` and sends the owner one WARNING `account` alert, both best-effort. `GetTradingEnvironment` reports `application_env` and `live_trading_enabled`; its `trading_mode` field is deprecated and always UNSPECIFIED.

**Live-trading switch** (`LIVE_TRADING_ENABLED`, read once at boot): while it is off a live broker account stays pooled with no client and its credentials are never decrypted, so the fill poller, reconciliation, position sync, credential health and the bracket watchdog skip it (`brokerPoolEntry.routable()`). `RegisterBrokerAccount`, `UpdateBrokerAccountCredentials`, `PlaceOrder`, `ReplaceOrder`, `CancelOrder`, `ConfirmOrder`, `SnapshotOfflinePositions` and `ResumeAccount` return `FailedPrecondition` "live trading is not enabled on this deployment" for a live account or order; `DeregisterBrokerAccount` and reads are not gated.

**Gate order** (the first refusal wins). `PlaceOrder`: `platform.maintenance_mode` → request validation (trail fields, `client_order_id`) → resolve account → ownership → trading scope → live switch → offline branch (records the order after its own mode assertion; none of the later gates apply) → mode assertion → account halt → broker-unreachable block → `platform.trading_state` → time-in-force. `ReplaceOrder`: order found → ownership → trading scope → live switch → status → account halt → broker-unreachable block → `platform.trading_state` → broker order id present → resolve account → time-in-force → refused edits (§ Order Replace) → intent claim.

**Credential health and offline accounts** (feature 157/159/240): credential validation and its poller, the `BROKER_TYPE_OFFLINE` record-not-route path (incl. the `CancelOrder` offline guard) and the `ConfirmOrder` offline fields live in this service's `docs/` folder (**`offline-accounts.md`**).

**Automatic stop-loss/take-profit brackets** (feature 030): whenever an auto-sized (`ComputePositionSize`) `MARKET`/`LIMIT` entry fills, `maybeSubmitBracket` opens a persisted bracket (`trading.order_brackets`) protecting it — Alpaca attaches the stop/take-profit atomically at entry `SubmitOrder` and activates them only at the complete fill, so the row is recorded then, and an entry that ends partly filled raises one CRITICAL "Check the stop" alert instead; IBKR submits them as a follow-up linked pair (`SubmitBracketLegs`, `isSingleGroup`+`parentId`) after the fill is confirmed, since IBKR's Client Portal Web API has no client-settable OCA group field. A per-account **protection-window watchdog** (`StartBracketProtectionWatchdog`, piggybacking on the fill-poller tick) closes the entry's shares if no bracket confirms in time (`trading.risk.max_unprotected_seconds`) and halts the account when that fails; a broker-**rejected** flatten counts as a failure (a fresh client order id is minted only after a definitive rejection, never after a timeout/unknown outcome), and an exhausted retry budget always halts; after a rate limit the row also stays expired and later ticks try again. For every expired Alpaca bracket `protectExpiredEntry` asks the broker: the order list (which must contain the entry) and the positions are the only proof. A working stop or a filled exit makes the bracket `ACTIVE` again; no stop and shares still held sends one market order for at most the entry's filled quantity, with one fixed client order id per bracket (`expiredEntryCloseID`), and the row stays expired until that order fills. IBKR cannot prove what works: it sends one closing order for the smaller of the entry's fill and the portfolio's position, ends the bracket when IBKR takes it (the alert asks the owner to check the fill), and halts for an entry from before a restart, for no shares on record, and for a second bracket of the symbol. Whatever is not proven, and a closing order that fails, halts that one account and moves the row to `FAILED` keeping its leg ids; the owner gets the CRITICAL `halt` alert, or one CRITICAL `bracket` alert when the account was already halted. Expired brackets of one account are handled one at a time. A filled `STOP`/`STOP_LIMIT`/`TRAILING_STOP` order whose broker order carries no leg id opens no bracket row. The halt is **persisted** on `trading.broker_accounts` (`halted`/`halted_at`/`halt_reason`, boot-hydrated) and blocks `PlaceOrder`/`ReplaceOrder` — never `CancelOrder`, the operator's sole remaining manual de-risk tool.

**Caller identity is the `x-user-id` header (root PLAT-11)** on `PlaceOrder`, `CancelOrder`,
`ReplaceOrder` and `ConfirmOrder`; their body `user_id` is deprecated and ignored. For `PlaceOrder` the order **owner** is the server-resolved account owner
(`accountEntry.userID` / the `recordOfflineOrder` `userID` param), not a client-claimed body field —
so it is correct for the internal bracket-flatten path too. **Ownership is enforced fail-closed on
the execution/mutation RPCs** (2026-09-16 security audit, C-1/C-2/H-2): `PlaceOrder` requires the
caller to own the resolved account (`accountEntry.userID`); `CancelOrder`/`ReplaceOrder`/`ConfirmOrder`
require the caller to own the order (`order.UserId`); `SnapshotOfflinePositions` requires the caller
to own the account (`rec.UserID`). Each returns `PermissionDenied` on a mismatch or a missing caller,
so a caller cannot place, cancel, replace, confirm, or snapshot on another user's account/order. The
internal bracket-flatten path is unaffected (it calls `submitOrder` directly, not `PlaceOrder`). The
warn-only `checkPortfolioRisk` gate also reads the header. When trading calls **`xstockstrat-portfolio`** (`ListPositions`/`GetPosition`) from a
background context with no inbound header (reconciliation, flatten), it injects `x-user-id` explicitly
via `metadata.AppendToOutgoingContext`. **Order reads are scoped to the header:** `GetOrder`,
`ListOrders` and `StreamOrderUpdates` resolve the owner from `x-user-id` (`ResolveOrderOwner`); their
body `user_id` is deprecated and ignored for every scope, ADMIN included. A headerless call returns
`PermissionDenied`; `GetOrder` for another user's order returns `NotFound`, identical to an absent
order; no RPC returns cross-user orders. `StreamOrderUpdates`' live broadcast (`broadcastOrder`)
delivers each order update **only** to the subscriber whose resolved owner matches the order's owner
(`orderSubscriber.userID`), and the initial snapshot applies the same filter.
**Broker-account owner gate:** `RegisterBrokerAccount`, `UpdateBrokerAccountCredentials`,
`ListBrokerAccounts` and `DeregisterBrokerAccount` return `PermissionDenied` for a missing caller before
any read or write. `LoadBrokerPool` skips an owner-less (`user_id = ''`) account with a WARN, so it never
enters the broker pool.
Trading migration `013` (feature 379) deactivated the pre-feature-312 active owner-less rows and never
re-owns them; the `LoadBrokerPool` skip stays as the guard for any future owner-less row.

## Docker Build Pattern

Go pattern — see `docs/patterns/docker-build.md` for multi-stage builder, static binary compilation (`CGO_ENABLED=0`), and distroless final images.

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| xstockstrat-config | gRPC WatchConfig stream | Live config at startup |
| xstockstrat-ledger | gRPC write | Emit order lifecycle events |
| xstockstrat-portfolio | gRPC read | Check position/buying power before order |
| xstockstrat-indicators | gRPC read | Validate signal before execution |
| xstockstrat-marketdata | gRPC read | ATR bars + current price for ComputePositionSize |
| xstockstrat-notify | gRPC write | Emit order fill/rejection alerts |
| TimescaleDB | DB (schema: `trading`) | Persist orders hypertable |

## Config Keys Consumed

Namespace `trading` (own keys, read through the `trading` watcher) and namespace `platform` (`trading_state`,
`maintenance_mode`, read through a **separate, required** single-namespace `platform` watcher: `NewTradingService`
errors on a nil one and boot exits if either snapshot misses the shared 90 s budget). Keys are listed and read as
namespace-relative; logs and errors may print the FQN (`platform.trading_state`).

| Key | Type | Default | Description |
|---|---|---|---|
| `approval.require_above_qty` | float | `500` | Orders above this qty require manual approval |
| `approval.require_above_notional` | float | `50000` | Orders above this USD notional require approval |
| `order.max_retries` | int | `3` | Max broker submission retries for the emergency-flatten order only (`flattenAndHalt`); `PlaceOrder` submits once |
| `order.retry_delay_ms` | int | `500` | Delay between `flattenAndHalt` retries |
| `risk.max_position_pct` | float | `0.05` | Max 5% of portfolio in single position — warn-only, covers only override-mode (explicit-qty) orders; auto-sized orders are covered by the new enforcing `risk.max_concentration_pct` below |
| `risk.max_risk_per_trade_pct` | float | `0.02` | Fraction of equity to risk per trade for auto-sized orders |
| `risk.atr_multiplier` | float | `1.5` | Stop distance as a multiple of ATR(14) |
| `risk.max_concentration_pct` | float | `0.10` | Max fraction of equity in any single auto-sized position — enforcing, unlike the warn-only `max_position_pct` above |
| `risk.sizing_enabled` | bool | `true` | Master gate for `ComputePositionSize`; `false` rejects any order submitted without an explicit `qty` |
| `broker.timeout_ms` | int | `5000` | Timeout of each Alpaca request and each signed IBKR request. Read live before every request (`brokerCallTimeout`) and applied as the deadline of each attempt. Also bounds the batch of `GetBrokerAccount` lookups the fill poller makes for its sole-account fallback (one deadline per tick), so raising it also raises the worst-case DB wait per tick while the DB is degraded. |
| `broker.adaptive_rate_limit_enabled` | bool | `true` | Feature 347 — kill switch for adaptive Alpaca broker pacing (Alpaca only; IBKR is not affected). **Explicit `true` default** (a missing key must not read as disabled). `true`: the Alpaca client paces from `X-RateLimit-Limit`/`Remaining`/`Reset` and retries an HTTP 429 inside a budget (§ Adaptive rate limit); `false`: every broker call is one unpaced attempt, as before. Read live on every Alpaca request (`alpacaRateLimitBudget`). Seeded by the `alpaca_adaptive_rate_limit_keys` config migration. |
| `ibkr.lst_refresh_margin_ms` | int | `60000` | Refresh an IBKR account's cached live session token (LST) this long before its `live_session_token_expiration`. Read live per handshake; `<= 0` reads as the default. |
| `ibkr.handshake_timeout_ms` | int | `10000` | Detached bound on one IBKR LST + `ssodh/init` handshake. Read live per handshake; `<= 0` reads as the default. Independent of `broker.timeout_ms` (the handshake keeps its own bound). |
| `ibkr.reauth_min_interval_ms` | int | `30000` | IBKR negative-cache and 401-invalidation throttle: at most one LST request per interval per account with bad credentials. Read live per handshake; `<= 0` reads as the default. |
| `credential_health.interval_ms` | int | `300000` | Interval for the background poller that re-validates each broker account's API secrets. Read live on every cycle; set to `0` (or negative) to disable/pause the poller without a restart. |
| `fill_poller.interval_ms` | float | `5000` | Interval for the order-fill reconciliation poller (`pollFills`). Read live on every cycle. |
| `position_sync.interval_ms` | float | `300000` | Interval for the broker position/balance sync poller (`syncPositions`). Read live on every cycle. |
| `order_intent.stale_multiplier` | float | `3.0` | Multiplier applied to `max(live trading.broker.timeout_ms, 10 s)` (the floor is `broker.IBKRDefaultHandshakeTimeout`) to derive the PENDING-intent staleness threshold; read live, floor-clamped in code to ≥1.5 so a misconfigured multiplier can never push the threshold below the live broker timeout. |
| `order_intent.sweep_interval_ms` | int | `5000` | Interval for `StartOrderIntentSweeper`, the proactive reclaim loop that transitions orphaned `PENDING` intents to `UNKNOWN` after an unattended crash (no retry needed). Matches `fill_poller.interval_ms`'s existing default. |
| `risk.bracket_orders_enabled` | bool | `true` (all environments) | Master gate for automatic stop-loss/take-profit bracket orders on auto-sized entries. Production was seeded `false` (pending feature 103) by feature 030, but the pre-189 config bug meant the getter always returned its code default `true`, so production actually ran with brackets ON; feature 189 (migration 029) bumped the production seed to `true` to preserve that behavior once config resolution was fixed (operator sign-off, feature 189 context.md). |
| `risk.take_profit_rr_multiple` | float | `2.0` | Reward-to-risk multiple for the take-profit leg; `0` disables the take-profit leg (stop-loss only) |
| `risk.max_unprotected_seconds` | int | `30` | Provisional default — max seconds an auto-sized position may go without a confirmed bracket before an automatic flatten+halt |
| `reconciliation.interval_ms` | float | `60000` | Interval for the broker-state-reconciliation poller (`reconcileTick`). Read live on every cycle. Feature 311: bracket-leg adoption reuses it as the `ListOrders` cooldown for an account with adoption candidates but no tracked legs (a value `<= 0` reads as `60000` for adoption), and `halted_poll_interval_ms` for a halted account. |
| `reconciliation.grace_ticks` | int | `1` | Consecutive ticks a mismatch must persist before it's a real finding (not a benign propagation delay). |
| `reconciliation.unreachable_ticks` | int | `10` | Consecutive reconciliation ticks with a failed broker read (`ListOrders`/`GetPositions`) before new and replaced orders on that account are refused (§ Broker State Reconciliation). A rejected credential or a rate-limit refusal is not counted. Effective value `max(value, 1 + reconciliation.grace_ticks)`. Read live on every tick. |
| `reconciliation.halted_poll_interval_ms` | float | `300000` (5 min) | Cooldown between `reconcileTick` broker polls (`ListOrders`/`GetPositions`) for an **already-halted** account — slower than the ordinary `interval_ms` cadence, since a halted account can't place new orders regardless (`isAccountHalted` gates `PlaceOrder`/`ReplaceOrder`) and only needs occasional re-observation to notice broker-side drift (e.g. a manual dashboard order). Read live on every cycle; `<= 0` disables the throttle (polls every tick, matching `interval_ms`'s own convention). |
| **Namespace `platform`** (separate watcher) | | | |
| `maintenance_mode` | bool | `false` | Platform-wide halt (the real halt key; there is no `trading.maintenance_mode`) |
| `trading_state` | string | `ACTIVE` | Richer halt state (`ACTIVE`/`REDUCE_ONLY`/`HALTED`), independent of `maintenance_mode`. `HALTED` blocks `PlaceOrder`/`ReplaceOrder`; `REDUCE_ONLY` blocks only exposure-increasing orders (verified via an account-scoped `PortfolioService.GetPosition` for `PlaceOrder`, a local qty comparison for `ReplaceOrder`). `CancelOrder` is deliberately ungated. Unrecognized/unset values fail closed to `HALTED`. Seeded by `config` migration 011 (feature 100); the former per-`trading_mode` seeding was collapsed to one row per environment by feature 147 (`config` migration 017 dropped the `trading_mode` column). |

`broker.timeout_ms` also bounds each broker REST call made by `syncPositions` (an explicit
per-call `context` deadline, matching the credential-health poller), so a black-holed connection can
never wedge the sync loop. Likewise every ledger `AppendEvent` is bounded (`ledgerEmitTimeout`, 10s).

## Database

- Schema: `trading`
- Hypertable: `trading.orders` (partition: `created_at`, chunk: 1 day)
- `trading.order_brackets` — the per-order bracket (stop-loss/take-profit) state machine (feature 030): `NONE→SUBMITTING→PENDING_VERIFY→ACTIVE→CANCELING→CANCELED`, with a `FAILED` terminal on any submission error. Plain indexed `order_id` column (no FK — `trading.orders`' composite hypertable PK has no single-column FK target, matching this service's existing avoidance of cross-hypertable FKs).
- `trading.bracket_legs` — one row per tracked bracket leg (feature 311, migration `012`), PK `(account_id, leg_order_id)`, carrying the parent's order, user, mode, symbol and the closing side. Written by `ActivateBracket` at each ACTIVE transition and by adoption of pre-existing open legs; `filled_qty` is the emit cursor and `observed_filled_qty` feeds reconciliation. A resize blanks the `order_brackets` leg ids but never these rows. Cutover and tombstone undo → [`docs/runbooks/position-fold-cutover.md`](../../docs/runbooks/position-fold-cutover.md).
- `trading.offline_snapshot_headers` — one header per offline snapshot (feature 240). The carry is computed atomically with the snapshot write and frozen: a re-submit with the same id and `as_of` keeps it, an `as_of` change on a non-latest snapshot is `FAILED_PRECONDITION`, and an all-rejected re-submit commits nothing. Migration `011` also adds `trading.orders.fees` (`NUMERIC`, NULL for broker orders).
- `trading.offline_position_baselines` — effective-dated brokerage-statement baseline rows per offline account (feature 163). The effective baseline for an account is the rows of its latest snapshot header (greatest `as_of`, then `created_at`; a header with no rows is a full flatten); a re-submitted snapshot replaces its own rows atomically (DELETE + INSERT in the same tx as its header). Only offline accounts may have baselines.

## Approval Flow

Orders requiring approval (above configured thresholds) are placed in `ORDER_STATUS_PENDING_APPROVAL` state and emit an alert via xstockstrat-notify. They never reach the broker: no Approve RPC or approval path exists yet, so `PENDING_APPROVAL` is currently terminal. An approval-required order is persisted with `requires_approval = true`; `approved_by` / `approved_at` are not written.

## Ledger Events Emitted

| Event Type | Stream Key | Trigger |
|---|---|---|
| `order.created` | `{order_id}` | New order placed |
| `order.submitted` | `{order_id}` | Order sent to broker |
| `order.filled` | `{order_id}` | Order fully filled; also emitted for a tracked bracket leg, with the broker leg id as `order_id` and stream key (feature 311) |
| `order.partially_filled` | `{order_id}` | Partial fill received; also emitted for a tracked bracket leg, with the broker leg id as `order_id` and stream key (feature 311) |
| `order.canceled` | `{order_id}` | Order canceled |
| `order.replaced` | `{order_id}` | Working order modified via `ReplaceOrder` (qty/price/TIF); carries `broker_order_id` (the id after the edit) and `previous_broker_order_id` |
| `order.replace_rejected` | `{order_id}` | Alpaca rejected the replacement of an order, which follows its original again (feature 413); carries `broker_order_id` (the original), `rejected_broker_order_id`, owner, account, symbol and mode |
| `order.rejected` | `{order_id}` | Broker rejected order |
| `order.approval_requested` | `{order_id}` | Approval required |
| `order.approved` | `approval:{order_id}` | **Documented, not yet implemented** — intended manual-approval grant event; no emit site / Approve RPC exists yet |
| `order.broker_submitted` | `{order_id}` | Order accepted by Alpaca broker |
| `order.broker_rejected` | `{order_id}` | Alpaca broker rejected the order |
| `account.positions.synced` | `account:{account_id}` | Periodic broker position snapshot (poller), or an offline recompute — which alone also carries `realized_pnl`, `fees_since_snapshot`, `realized_carried`, `fees_carried` and `recent_fills` (fills of the last 10 calendar days, a fixed window covering the longest NYSE gap; feature 240); carries `user_id` + `account_id`, each position's broker mark-to-market valuation (`current_price`/`market_value`/`unrealized_pl`/`unrealized_plpc`), and its intraday/today's P&L (`day_pnl`/`day_pnl_pct`, from Alpaca `unrealized_intraday_pl`/`unrealized_intraday_plpc`) |
| `account.balance.synced` | `account:{account_id}` | Periodic broker balance snapshot (poller): cash, buying power, equity, last_equity |
| `order.bracket_updated` | `{order_id}` | Bracket leg order IDs assigned/cleared (feature 030) — consumed by `xstockstrat-portfolio` to populate `Position.stop_order_id`/`take_profit_order_id` |
| `reconciliation.mismatch_found` | `account:{account_id}` | Non-propagation-delay mismatch found by the reconciliation poller (feature 102) |
| `order_intent.resolved_by_reconciliation` | `order:{order_id}` | A `101` `UNKNOWN` order intent resolved against broker truth by the reconciliation poller (feature 102), after the order was linked to its broker order (feature 404) |
| `order_intent.reclaimed_unknown` | `order:{order_id}` | A stale PENDING order intent reclaimed to UNKNOWN. `trigger`: `sweep` (sweeper, `user_id` `""`), `reactive_place` (PlaceOrder retry, including the internal flatten retry, which carries no trace id and may carry `user_id` `""`), `reactive_cancel`, `reactive_replace` (owner `user_id`). Payload: `trigger`, `order_id`, `intent_id`, `was_pending_since` (RFC3339Nano string, the pre-reclaim pending time) |
| `account.halt.resumed` | `account:{account_id}` | Halt cleared by the admin-gated `ResumeAccount` RPC (`ResumeAccountSvc`): `reason`, `operator`, `prior_halt_reason`, `prior_halt_source` |
| `order_intent.late_response_conflict` | `order:{order_id}` | **Read, not emitted** — `resolveUnknownIntents` queries it before broker reconciliation; no emit site exists yet |
| `account.positions.baseline_set` | `account:{account_id}` | Offline position baseline recorded (feature 163) — emitted after a `SnapshotOfflinePositions` call replaces the prior baseline and re-folds the account's positions |
| `account.live_registered` | `account:{account_id}` | A live account registered (broker or offline; never for a paper account): `account_id`, `user_id`, `display_name`, `broker_type`, `trading_mode`; no credential |

## Order Replace (`ReplaceOrder`)

`ReplaceOrder` (feature `055-orders-management-ui`) modifies a working order's quantity,
limit price, stop price, and/or time-in-force. It is **broker-agnostic at the proto surface**:
the service routes by the persisted order's `broker_type` via `resolveAccount`, so the same RPC
covers both Alpaca and IBKR with no broker-specific branch in the caller. A zero/empty field in
`ReplaceOrderRequest` means "leave unchanged".

Replace is allowed **only** while the order is `ORDER_STATUS_NEW` or
`ORDER_STATUS_PARTIALLY_FILLED` — terminal states (`FILLED`/`CANCELED`/`EXPIRED`/`REJECTED`) and
an order with no `broker_order_id` yet are rejected with `FailedPrecondition`. For a
`PARTIALLY_FILLED` order (IBKR only, see the refused edits below) the new `qty` is passed straight
through; the adapter interprets it as the new total. A successful replace persists the order, emits the
`order.replaced` ledger event, and broadcasts to `StreamOrderUpdates` subscribers.

A `time_in_force` the order's broker does not allow is rejected with `InvalidArgument` and has no
side effect, so the caller can correct it and resend (TRADING-7).

**Refused edits** — on every account that is not IBKR, paper and live, `FailedPrecondition`
"… cancel it and place a new order", with no intent row and no broker call: any `PARTIALLY_FILLED`
order, and any `MARKET` or `LIMIT` order that carries a stop price.

**An Alpaca edit returns a new broker order id.** `ReplaceOrder` adopts a non-empty id from the
broker's answer as the order's `broker_order_id` — the fill poller and a later cancel must use it. The
persisted order, the stored replay response and `order.replaced` carry it.

**A rejected replacement never took effect** (feature 413). `readBrokerOrder` is the one read of an order's state (fill
poll, failed cancel, followed cancel). When the broker reports the order `rejected` with a `replaces` id, it reads that
original: `replaced` or not found → the rejection stands (with the shares the original filled); unreadable or
`pending_replace` → nothing changes and the next poll tries again; anything else → the order goes back to the original,
with its quantity and prices, `order.replace_rejected`, and a CRITICAL "Order change rejected" alert to the owner. A changed
time in force is not reverted here, because `BrokerOrder` carries none. An original that filled before the edit's answer is
stored stays FILLED on its own broker id, and the end of an original the order no longer follows is not adopted.

**A failed cancel re-reads the order** (feature 405). An order becomes `CANCELED` only when the broker
confirmed the cancel, reports it canceled or does not have it, or its account was removed here. After any
failed cancel except a rate limit, `reconcileFailedCancel` re-reads the order and sends no second broker
mutation: `canceled` or not found → the normal cancel path; `replaced` → the order adopts its successor's broker order id (plus a non-zero
quantity and limit, and the stop price only for `STOP`/`STOP_LIMIT`), then the cancel intent is
released and the answer is `Unavailable` "… cancel again"; `filled`/`expired`/`rejected` → the broker
status is stored, `success=false`; any other status → the same release and `Unavailable` (a
`partially_filled` re-read records the fill first); a failed read → the same release, or after "not
cancelable" the intent becomes `UNKNOWN`. An `UNKNOWN` cancel can be sent again, unlike a placement or an
edit. On a registered account without a pool entry the cancel is refused before any intent row.

**A canceled order is read until the broker reports its end** (feature 406). After a confirmed cancel, and at
start-up for orders canceled in the last 4 days, `pollFollowedCancels` records shares filled before the cancel
took effect. The order keeps `CANCELED` unless it filled completely. These orders are in `followed`, never
loaded into `s.orders`. Late shares of
an auto-sized entry, and an order still working after a minute, raise a CRITICAL alert.

### Per-broker replaceable-field matrix

| Field (proto) | Alpaca — `PATCH /v2/orders/{id}` | IBKR — modify `POST /iserver/account/{acct}/order/{id}` |
|---|---|---|
| `qty` | `qty` | `quantity` |
| `limit_price` | `limit_price` | `price` |
| `stop_price` | `stop_price` | `auxPrice` |
| `trail` | `trail` | *(not mapped — IBKR ignores)* |
| `time_in_force` | `time_in_force` | `tif` |

The IBKR **netting-mode** assumption documented in *Known Limitations* applies to replace as
well: a replaced quantity is the new total order quantity (no hedged-mode lot semantics).

## Adaptive rate limit (Alpaca, feature 347)

The Alpaca client (`internal/broker/alpaca.go#do`) paces from the rate-limit response headers and retries
only an HTTP 429, inside a per-call budget `B = max(T, S − 2T)` (T = `broker.timeout_ms`, S = the
order-intent staleness threshold; `rateLimitBudget` in `internal/service/order_intent.go`):

| `broker.timeout_ms` | `order_intent.stale_multiplier` | S | B |
|---|---|---|---|
| 5 s | 3.0 | 30 s | 20 s |
| 5 s | 1.5 | 15 s | 5 s (single attempt) |
| 10 s | 1.5 | 15 s | 10 s (single attempt) |
| 10 s | 3.0 | 30 s | 10 s (single attempt) |
| 10 s | 4.0 | 40 s | 20 s |
| 1 s | 3.0 | 30 s | 28 s |

- **Trading fails fast.** A non-zero wait starts only if the wait plus one full `T` still ends by the call's
  end (the earlier of the caller's deadline and `start + B`); otherwise the call returns
  `broker.ErrRateLimited` at once. A zero wait is always sent, so every call bounded by one `T` (fill
  poller, reconciler, position sync, the re-read and leg cancels below) makes exactly one attempt and is
  never spread.
- **Mutations run detached from caller cancellation** (`POST`/`PATCH`/`DELETE`): once a submit, replace or
  cancel may have been sent it runs to an answer or a timeout. `ErrRateLimited` is a *definite* outcome
  (the broker did not process the request); an attempt that times out, loses its connection, or gets a
  5xx or an unreadable answer stays *uncertain* (`ErrOutcomeUncertain`), never `REJECTED`.
- Outcomes:
  - (a) A rate-limited **submit** is `REJECTED` with `order.broker_rejected` and an error carrying "rate
    limited"; the same `client_order_id` sent again reaches Alpaca again (feature 403).
  - (b) A caller whose own deadline is shorter than a retry wait plus one attempt gets that `REJECTED`.
  - (c) A rate-limited **cancel or replace** returns `Unavailable`, leaves the order unchanged and releases
    its intent row (`ReleasePendingIntent`, TRADING-8), so an identical retry really retries. If the row
    was already reclaimed the order's intent state becomes `UNKNOWN` and the reply says to verify first.
  - (d) The **emergency flatten** halts the account on the first rate-limited submit and keeps retrying;
    the bracket stays expired, so later watchdog ticks try again. On Alpaca each try reads the broker first.
    IBKR takes (c) and (d) too, without pacing: a 429 at its session handshake is
    `broker.ErrRateLimited` with nothing sent, so an IBKR flatten refused there halts first and keeps
    retrying. A 429 on an IBKR order or contract-search response stays an ordinary error.
  - (e) `CancelOrder` writes `CANCELED` and finalizes the cancel intent **before** the bracket-leg cancels.
    The fill poller's `GetOrder`, the not-cancelable re-read and each leg cancel are bounded by one
    `broker.timeout_ms` on every non-IBKR account (`alpacaCallContext`), independent of the kill switch.
  - (f) Worst case at defaults: `CancelOrder` ≤ 35 s (parent ≤ 20 s, re-read ≤ 5 s, two legs ≤ 10 s); the
    cancel intent lives ≤ 25 s, under the 30 s threshold.
  - (g) Clamp row: at `broker.timeout_ms` 10 s with the multiplier at its 1.5 floor, the mutation budget
    plus the re-read is 20 s against a 15 s threshold; at 1 s × 3.0 the margin is 1 s.

## Order Status Reconciliation

`pollFills` status mapping (unrecognized statuses → `UNSPECIFIED`, skipped; `done_for_day` is non-terminal) → this service's `docs/` folder (**`reconciliation.md`**).

## Broker State Reconciliation

`reconcileTick` (feature 102/206): DB-grounded mismatch classification, per-account halt, the unknown-order skip rules and the block's counting rules → this service's `docs/` folder (**`reconciliation.md`**). A finding or a failed read affects only its own account; the poller writes no config.

**Cancel of an order with no broker order id** (feature 404): on Alpaca, `CancelOrder` first reads the order by
client order id. Found: linked, then canceled there. Still being sent, or the read failed: refused, and the
same cancel can be repeated. Not found after that: canceled here only. IBKR has no such read.

**Broker-unreachable block**: after `max(reconciliation.unreachable_ticks, 1 + reconciliation.grace_ticks)` consecutive ticks with a failed broker read, that account alone is blocked, in memory only. `PlaceOrder` and `ReplaceOrder` return `FailedPrecondition` "broker unreachable for account …"; `CancelOrder` and the emergency flatten still work; `BrokerAccount.broker_unreachable` is true in every account response. The first clean tick lifts it. Alerts go to the owner, category `broker_connectivity`: CRITICAL "Broker unreachable: <display name> (<mode>)" when it starts, WARNING "Broker reachable again: …" when it lifts.

## Position & Balance Sync Observability

Position-sync heartbeat/watchdog, `loop tick ok` loops, instruments (incl. the feature-358 `trading.reconciliation.position_check_skipped` skip counter) and load-bearing logs (feature 294) → this service's `docs/` folder (**`reconciliation.md`**).

## Environment Variables

> mTLS: requires `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` (fail-closed) — see root CLAUDE.md § Environment Variable Naming Convention.

```text
# GRPC_PORT and the *_ENDPOINT vars: see docker-compose.yml / internal/config/config.go
BROKER_ACCOUNTS_ENCRYPTION_KEY=<hex>  # hex-encoded 32-byte AES-256 key; required when broker_accounts table is in use. Generate: openssl rand -hex 32
LIVE_TRADING_ENABLED=false            # read once at boot; only the exact value `true` lets live accounts trade, unset or anything else is off (§ Role, Live-trading switch)
```

## Known Limitations

**IBKR Hedged Mode is not supported** — the integration assumes netting mode. The P&L cost-basis caveat for interleaved fills and the steps to add support are in this service's `docs/` folder (**`ibkr.md`**).
