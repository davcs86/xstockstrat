# Product Spec: live-paper-any-environment

**Created**: 2026-12-24

---

## Problem Statement

Paper or live trading is fixed by the deployment environment (feature 147, hardened by feature 321):
staging can only hold paper accounts and production only live ones. The homelab is now the only host
and runs a single environment, so the operator cannot trade a live account without standing up a
second environment, and cannot paper-test beside it. The operator wants an environment to be nothing
more than a name and a set of environment variables.

## User Story

As the platform operator, I want to register and trade both paper and live broker accounts in any
environment, so that which environment a deployment is called no longer decides whether real money
is at stake.

## Functional Requirements

FR-1. Registering a broker account of any broker type (`BROKER_TYPE_ALPACA`, `BROKER_TYPE_IBKR`,
`BROKER_TYPE_OFFLINE`) takes an explicit paper-or-live choice, and that choice is stored on the
account in any environment. A registration that states no mode is rejected; it never falls back to
live.

FR-2. An account's mode cannot change after registration. Replacing an account's credentials never
changes its mode, and the replacement is checked against the stored mode exactly as a registration
is (FR-12). A credential update on a deregistered account is refused.

FR-3. Every record derived from an account carries that account's mode: orders, partial and full
fill events, broker position syncs, the offline-account position recompute, positions and P&L. A
request naming a mode that contradicts its account is rejected before it reaches a broker. An order
on a live broker account must state live; one that states no mode is rejected before it reaches a
broker (paper and offline orders may omit it). No portfolio or P&L read returns one money figure that
spans both modes: a read that names no mode is answered when every row it would sum has one mode, and
rejected with `InvalidArgument` `trading_mode is required` when they have more than one; an account
the caller does not own still returns an empty result.

FR-4. No code path derives paper or live from the environment: the `trading.broker.paper` config key
is retired, `APPLICATION_ENV` is not consulted for mode, and the `TRADING_MODE` environment variable
is removed from local compose and the homelab deploy pipeline.

FR-5. In the UI the mode belongs to the account, not the deployment:
  a. the registration form (broker and offline accounts) has a paper/live control with no option
     preselected. With live trading off or unknown, or for a user without the trading permission
     (FR-15), Live is visible but disabled with a reason;
  b. every account list, the account selector and the order ticket show the mode of the account in
     question, and a live broker order opens a confirm dialog before it is sent; paper orders and
     offline records are sent at once. The edit sheet of every order shows its account and mode, and
     a live broker edit opens the same confirm dialog. Account lists also show that an account is
     blocked (FR-13g);
  c. orders, positions, portfolio and P&L views on `/trader` query with the selected account's
     mode. With no account selected (for example when the account list failed to load) a page shows
     its empty or error state; it never queries with an unspecified mode and totals both;
  d. no view adds paper and live quantities, equity, cash, buying power or P&L together; a view
     spanning several accounts shows paper and live as separate groups, each with its own totals.
     The views that span accounts today are the `/trader/portfolio` page ("Combined equity", "Cash",
     "Buying power", "Day P&L", "Total P&L" over every account), the `PortfolioPanel` "All accounts"
     totals, and the `/insights` home "All Accounts" totals. A portfolio whose mode the server
     cannot state is shown in its own "Mode unknown" group;
  e. the three `/insights` pages that have no account selector and compute results over every
     closed position — the performance dashboard, `/insights/attribution` and
     `/insights/pnl-patterns` — each gain a Paper / Live control. It opens on Live when the user has
     at least one active live account and on Paper otherwise; while the accounts list is loading or
     has failed nothing is preselected and nothing is queried, but the control works by hand. Every figure on the page is computed only
     from closed positions whose mode is the one chosen: on the dashboard trade count, win rate,
     realized P&L, average return, hold time, equity curve, drawdown and Sharpe; on attribution the
     per-source total P&L, trade count, win rate and average return, including the CSV copy; on
     P&L patterns the averaged factor impact.

FR-6. The agent's account tools carry the same choice: `manage_account` and
`manage_offline_account` require a mode when registering, and `list_accounts` reports each
account's mode and whether it is blocked. `manage_offline_account` refuses to record an order on an
account that is not offline.

FR-7. A live order placed in any environment passes the same operator-controlled gates it passes
today: `platform.trading_state`, `platform.maintenance_mode`, the per-account halt and the approval
thresholds. None is weakened by this change.

FR-8. Existing data keeps its meaning: every existing account keeps its stored mode, and existing
orders and positions keep their stored mode.

FR-9. Every durable statement of the old rule is corrected in the same change: root `CLAUDE.md`,
`docs/patterns/config-governance.md`, `docs/runbooks/feature-workflow.md`, the
trading/portfolio/config/ui/agent service docs, the reviewer registry's "paper-only dev invariant",
the proto comments that state it (`common.proto`, `config.proto`, `trading.proto`),
`scripts/config-heal/catalog.tsv`, the MCP tools runbook, and the durable acceptance suites whose
scenarios assert it. Also corrected (found in design): `services/xstockstrat-trading/docs/reconciliation.md`,
the PROTO-3 and TRADING-10 rows and `docs/context-constitution.md:32`, `docs/setup/alpaca.md`,
`services/xstockstrat-agent/app/scopes.py:26-27`, the four `.claude/skills` criteria files that state
the rule, trading findings rows 19 and 41, and the trading watchdog text. Historical records are not
rewritten: `docs/roadmap/features/`, `docs/roadmap/ledger/` and `docs/reports/`.

Durable scenarios this feature deliberately changes (Constitution **C-16**; owner mandate recorded in
`context.md`). Design records each as CHANGE and names its replacement:
- environment-fixed mode: `docs/sdd/business-rules/platform.feature` (the environment-owned
  registration rule and the scenarios asserting a rendered `TRADING_MODE`),
  `services/xstockstrat-ui/acceptance/strategy-performance-dashboard.feature`,
  `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature`,
  `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature`,
  `services/xstockstrat-portfolio/acceptance/offline-account-portfolios.feature`;
- results over every closed position (FR-5e):
  `services/xstockstrat-analysis/acceptance/signal-performance-attribution.feature`, its
  `services/xstockstrat-ui/acceptance/` counterpart, and the `order-snapshots-pnl-patterns.feature`
  suites;
- systemic escalation (FR-13): `services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature`
  (the `trading.escalation.systemic` counter), `fix-alert-event-targeting.feature` (the systemic
  alert), `fix-ibkr-request-signing.feature` (the systemic count; its credential-skip rule is
  preserved by FR-13e);
- the poller's config write grant (FR-13f): `services/xstockstrat-config/acceptance/`
  `fix-config-audit-author-spoof.feature`, `fix-config-keys-contract.feature`,
  `fix-config-keys-drift.feature`, `signal-map-instrumentation.feature` and
  `fix-auth-trust-hardening.feature` (each to be re-read in recon; those that only use the poller
  as an example caller are EXTEND or PRESERVE, not CHANGE). The poller's grant is the only entry in
  `INTERNAL_CALLER_ALLOWLIST`; whether the then-empty internal-caller channel stays is a design
  decision.

FR-10. One operator-facing note lists every breaking part of the change with the action to take:
the retired config key, the removed `TRADING_MODE` variable, the new live-trading variable, the
changed `RegisterBrokerAccount` behaviour, the changed reconciliation behaviour, the staging
approval thresholds a live account inherits, the `platform.trading_state` row the poller left at
`REDUCE_ONLY`, the accepted cross-mode behaviours (opportunity ranking weight and held state, the
screener "Held" badge, strategy "taken" count), and the existing offline account, which is stored as
paper and stays paper (FR-2, FR-8): if it holds real money the operator registers a new live offline
account for it. The note also carries every item of `@AC-109` (turning live on and off, roles,
accounts with history, order edits, expired brackets, rollback).

FR-11. **Live-trading switch (owner decision 2026-12-24).** A deployment can register or trade a
live account only when it sets the boot-time environment variable `LIVE_TRADING_ENABLED` to `true`. When it is unset or false, live accounts are
read-only and the deployment makes no call to a live broker:
  a. registering a live account of any broker type is rejected;
  b. place, replace, cancel and confirm on a live account are rejected with `FailedPrecondition`
     before any broker call — this includes cancel, which is otherwise never gated;
  c. no broker client exists for a live account, so no background work reaches a live broker
     either: not the boot-time account load, the fill poller, position sync, reconciliation, the
     bracket watchdog, the credential-health poller, a bracket leg or an emergency flatten;
  d. a live offline account accepts no new or confirmed order and no position snapshot (it never
     reaches a broker, but one rule covers every live account);
  e. replacing a live account's credentials and resuming a halted live account are rejected with
     `FailedPrecondition` (a credential update validates against the broker);
  f. deregistering a live account is allowed — it is how such an account is removed from a
     deployment that should not hold it;
  g. reads (list accounts, orders, positions, P&L) still work.
  h. the deploy workflow refuses an image commit whose trading service has no live-trading switch,
     whatever the variable says, and refuses a variable set at repository level instead of on the
     GitHub environment.
Paper accounts are unaffected. Local compose and CI leave the variable unset. The first release
ships with it off. The operator turns it on for the homelab staging environment — the only homelab
environment that exists — by setting the GitHub environment variable and re-running the deploy; any
later environment chooses for itself. Turning the switch off on a deployment that holds open live positions leaves them
unmanaged by the platform; the operator note (FR-10) says to flatten or cancel first.

FR-12. **IBKR mode (owner decision 2026-12-24: declare and check).** The operator declares an IBKR
account's mode. Every path that sets an IBKR account ID — registration and credential update —
rejects an ID that contradicts the account's mode under IBKR's account-ID convention (paper account
IDs begin `DU`): a paper account needs a `DU` ID, a live account must not have one. The form and
the docs say the mode is not otherwise verified, because IBKR serves both modes from one API host.

FR-13. **Reconciliation isolation (owner decision 2026-12-24).** A reconciliation failure on one
account blocks only that account, and the reconciliation poller never changes
`platform.trading_state`:
  a. a confirmed mismatch halts the account, as today;
  b. an account whose broker reads fail on `trading.reconciliation.unreachable_ticks` consecutive
     ticks (default 10, never fewer than the mismatch grace window plus one) is **blocked**: new
     orders and order changes are refused, cancel and the emergency flatten still work. The owner
     receives one CRITICAL alert when the block starts and one WARNING when it lifts. It lifts by
     itself on the first tick in which the broker answers and the check finds nothing wrong (owner
     decision at the design gate: a self-clearing block, not a halt);
  c. a single failed tick halts or blocks nothing; the run restarts whenever the broker answers both
     reads;
  d. no other account is halted or blocked by that failure;
  e. any failed broker read counts, except rejected credentials and a rate-limit refusal
     (`broker.ErrRateLimited`), which skip the tick without counting toward the run. An IBKR
     emergency flatten refused by a rate-limited handshake halts the account first and keeps
     retrying, as Alpaca's does;
  f. the `trading-reconciliation-poller` internal-caller write grant on `platform.trading_state`
     (`services/xstockstrat-config/src/grpc/authz.ts`) is removed with its only user;
  g. account lists, in the UI and the agent, show that an account is blocked. The state is not
     stored: a trading restart clears it until the run builds again.

FR-14. Every alert about an account, an order or a position names the account and its mode
(`paper` or `live`) in its text. Trading alerts name the account's display name and mode. Portfolio
alerts name account IDs and the mode, because portfolio holds no display names: the drawdown alert
names one account; the concentration alert names every account of that mode holding the symbol. With both modes in one deployment the operator must be
able to tell from the alert alone whether real money is involved.

FR-15. **Trading permission for live actions (owner decision at the design gate).** Registering a
live account, replacing its credentials, and placing or changing an order on it require the trading
permission (access scope `0x08`, held by the trader and admin roles). Cancel and deregister do not.
Offline accounts registered as live follow the same rule.

FR-16. **Expired bracket after a restart (owner decision: stopgap, with a defect report for the
long-term fix).** When a bracket's protection window has expired and its entry order is not in memory
(usually after a restart), the platform sends no order. It halts that one account and sends the owner
one CRITICAL alert naming the account, its mode and the entry order. After an admin resumes the
account, the watchdog does not halt it again for the same bracket. When the entry order is in memory,
the emergency flatten is unchanged.

FR-17. **Live registration record (owner decision).** Registering a live account writes one ledger
event and sends the owner one alert. Offline accounts registered as live follow the same rule.

FR-18. **An edited order stays linked (owner decision: fix inside this feature).** An order edited in
xstockstrat stays linked to its broker order: the new broker id is adopted, the replaced order is not
treated as unknown, the edited values survive a restart, cancel links to and then reaches the order
that is working, and an edit xstockstrat cannot follow safely is refused (on an Alpaca account: a
partly filled order, and a market or limit order that carries a stop price). A filled standalone stop
order opens no bracket.

FR-19. **Accounts with history (owner decision: time filter here, the rest in a follow-up feature).**
An Alpaca account with earlier history can be registered: finished orders created before the
registration are ignored; orders still working, created later, or without a creation time still halt
the account; positions are synced once at registration and fractional positions are compared within
the existing tolerance. IBKR is unchanged.

## Safety Properties of the Old Rule and What Replaces Each

| Old property | Replacement |
|---|---|
| A non-production deployment could not reach real money | FR-11: live needs a boot-time variable that local compose and CI do not set |
| Nobody could register a mode the deployment did not run | FR-11 for live; FR-1 makes the choice explicit; FR-15: a live account can be registered, re-keyed or traded only by a user with the trading permission; FR-17 records each live registration |
| One unambiguous mode on screen | FR-5b: the mode is on every account and the order ticket, and a live broker order or edit asks for confirmation |
| Paper and live figures never shared a view | FR-5c, FR-5d |
| Production approval thresholds bounded live orders | Not replaced. A live account inherits the thresholds of the environment it is registered in (staging: 500 shares / $50,000). Owner decision 2026-12-24: leave and document (FR-10) |
| A halt in one environment could not touch the other mode | FR-13 for automatic halts. The manual `platform.trading_state` and `platform.maintenance_mode` switches stay shared by both modes (accepted; a per-mode manual switch is out of scope) |

## Out of Scope

- Standing up a homelab production environment (VM, database schemas, deploy switch).
- Removing or renaming the config `environment` scope axis (`staging`/`production`).
- Other code that branches on the environment name for reasons other than paper/live: identity
  `isBlockedDefaultAdmin`, notify `commsgunSecret.ts` / `webhookWorker.ts`, UI `deploymentEnv.ts`
  and the staging theme.
- DigitalOcean: `.do/app.yaml` and `.do/app.dev.yaml` keep their `TRADING_MODE` entries untouched;
  DO is decommissioned and its removal is separate cleanup (open PR 1691).
- A per-mode manual halt switch.
- Order types, time-in-force, position sizing and fill detection: unchanged.
- Converting an existing account from paper to live (FR-2 forbids it; the operator registers a new
  account).
- Changing any operator-set config value, including resetting `platform.trading_state`.
- `xstockstrat-analysis` opportunity ranking. `_drain_held_symbols`
  (`app/handlers/servicer.py`) weighs a symbol by its held market value summed across all of the
  user's accounts and modes, by design (feature 131: "across all accounts/modes"). With both modes
  in one deployment a paper position weighs like a live one. The same result marks a symbol as
  held: the screener's "Held" badge and the opportunity queue's held rows and exit-rule actions
  treat a paper holding like a live one. Accepted for this feature and listed in the operator note
  (FR-10). No money figure is combined.
- `entry_backfill` in `xstockstrat-analysis` nets paper and live fills of a symbol when it derives
  exit-cooldown entry times (`app/pipeline/entry_backfill.py`). Accepted and listed in the operator
  note.
- The existing stop-lookup defect in portfolio (accepted as SEV-3 in design; see `design.md`).
- Defects in existing trading code that design found and did not fix here; each gets a defect report
  under `docs/reports/` (list in `design.md` § Open Risks).
- Taking over an account's pre-existing state completely — a stored baseline of open orders and
  positions, IBKR accounts with outside history, pre-registration orders still working, automatic
  resolution of uncertain or rejected edits, lifting the two refused edits: follow-up feature
  `broker-account-adoption-baseline`.
- The strategy "taken" count on the `/insights` strategies pages (`GetStrategyAnalytics`) counts a
  strategy's orders in both modes. It is a count of orders, not money. Accepted for this feature
  and listed in the operator note (FR-10).

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-trading` — owns `broker_accounts.is_paper`, `RegisterBrokerAccount`,
  `GetTradingEnvironment`, order mode stamping, the offline recompute stamp, the reconciliation
  poller's escalation, and the `trading.broker.paper` reader. Design adds: the live switch, the
  trading-permission gate, the per-account block, the bracket-watchdog stopgap, the order-edit link
  (`ReplaceOrder`, `reconcileNotCancelable`, `UpsertOrder`), the reconciliation history filter, the
  registration position sync and the stop-order bracket guard.
- `xstockstrat-portfolio` — tracks positions and P&L per `TradingMode`; must follow the account.
  `GetPortfolio` filters positions by mode but takes Day and Total P&L from every balance account
  (FR-3); its risk alerts name no mode (FR-14).
- `xstockstrat-analysis` — `GetAttribution` and `QueryPnLPatterns` read every closed position of the
  user regardless of mode (`app/repositories/pnl_positions.py:list_closed_for_attribution`,
  `app/repositories/pnl_pattern_samples.py:query`); both gain a mode filter.
  `analysis.pnl_positions.trading_mode` already exists.
- `xstockstrat-config` — retires `trading.broker.paper` and
  `trading.reconciliation.systemic_threshold_pct` (config migration, wiring baselines) and drops the
  poller's write grant on `platform.trading_state`.
- `xstockstrat-ui` — `/trader` account registration, mode display and query mode; `/insights`
  performance dashboard.
- `xstockstrat-agent` — `manage_account`, `manage_offline_account`, `list_accounts`.
- `packages/proto` — `trading/v1/trading.proto`; comments in `common/v1` and `config/v1`.
- Deploy tooling — `docker-compose.yml`, `deploy/homelab/compose.yml`,
  `deploy/homelab/render-assert.jq`, `.github/workflows/deploy-homelab.yml` (the guard of FR-11h),
  and `scripts/homelab-release-env.sh` with `scripts/homelab-render.test.sh`. The release script is
  first ported to tested Python in its own pull request to `main-dev` (repository rule: a changed
  script is a Python script; `docs/patterns/script-tooling.md`), then changed by this feature.

## Consumer Surface(s)

_Constitution **C-14**._

- [x] **UI** — `xstockstrat-ui` segment `/trader`: registration forms (broker and offline) gain a
  paper/live control; account lists, the account selector, the order ticket and the submit
  confirmation show a per-account mode; orders, positions, portfolio and P&L views query with the
  selected account's mode; the deployment-wide mode badge fed by `GetTradingEnvironment` goes away;
  the `/trader/portfolio` page's combined tiles and account cards, and the `PortfolioPanel` "All
  accounts" totals, split into a paper group and a live group, each with its own totals.
  Segment `/insights`: the performance dashboard gains a Paper / Live control and computes every
  figure from that mode's closed positions only (FR-5e), and the
  home page's "All Accounts" totals (`AccountPortfolioSelector`) split into a paper group and a live
  group; `/insights/attribution` and `/insights/pnl-patterns` gain the same Paper / Live control
  (FR-5e).
- [x] **Agent** — `xstockstrat-agent` MCP tools `manage_account` and `manage_offline_account`
  (register with a required mode) and `list_accounts` (report mode and blocked state). Argument
  and response shape are fixed in `design.md`.
- [ ] **None**

## Proto Contract Changes

- Field numbers fixed in design: `trading.v1.RegisterBrokerAccountRequest.trading_mode = 5`,
  `trading.v1.GetTradingEnvironmentResponse.live_trading_enabled = 3`,
  `trading.v1.BrokerAccount.broker_unreachable = 13`, `portfolio.v1.Portfolio.trading_mode = 18`,
  `analysis.v1.GetAttributionRequest.trading_mode = 4`,
  `analysis.v1.QueryPnLPatternsRequest.trading_mode = 6`. All additive; FR-18 and FR-19 need no
  proto change.
- `trading.v1.RegisterBrokerAccountRequest`: gains a mode input whose zero value is rejected. Field
  3 `is_paper` (a proto3 bool, `[deprecated = true]`, ignored today) cannot carry it, because an
  omitted bool reads as live. Additive on the wire; behaviourally breaking for any caller that sends
  no mode.
- `trading.v1.GetTradingEnvironmentResponse.trading_mode` (field 1): no longer meaningful. The RPC
  is kept and reshaped: it reports whether live trading is enabled (field 3).
- `trading.v1.PlaceOrderRequest.trading_mode` (field 12): comment and semantics per FR-3.
- `analysis.v1.GetAttributionRequest` (fields 1–3 in use) and `analysis.v1.QueryPnLPatternsRequest`
  (fields 1–5 in use): each gains an additive `TradingMode` field. A request that leaves it
  unspecified is rejected with `InvalidArgument`; it is never answered with both modes combined.
- Comments stating the old rule: `trading.proto` (`BrokerAccount.is_paper`,
  `RegisterBrokerAccountRequest.is_paper`), `common.proto` (`TradingMode`), `config.proto` header.

## Config Key Changes

One key is **new** (FR-13b):

- `trading.reconciliation.unreachable_ticks` — namespace `trading`, stored key
  `reconciliation.unreachable_ticks`, `value_type` `int`, code default `10` (never used below the
  mismatch grace window plus one); reader
  `services/xstockstrat-trading/internal/service/trading.go:StartReconciliationPoller`; seeded for
  both environments by this feature's config migration; read live through the `WatchConfig` watcher.

One key is **retired**:

- `trading.broker.paper` — namespace `trading`, stored key `broker.paper`, `value_type` `bool`;
  code default `APPLICATION_ENV != "production"`; sole reader
  `services/xstockstrat-trading/internal/service/trading.go:environmentIsPaper` (called from the
  offline recompute, both `RegisterBrokerAccount` branches, `GetTradingEnvironment` and
  `resolveTradingMode`); seeded per environment by config migration
  `059_trading_broker_paper_per_environment`; read live through the `WatchConfig` watcher. Removed
  with its reader, its seed rows, its `scripts/config-wiring*.json` entries and its
  `scripts/config-heal/catalog.tsv` row.

A second key is **retired** because FR-13 removes its only use:

- `trading.reconciliation.systemic_threshold_pct` — namespace `trading`, stored key
  `reconciliation.systemic_threshold_pct`, `value_type` `float`, code default `0.5`; sole reader
  `services/xstockstrat-trading/internal/service/trading.go:StartReconciliationPoller`; seeded by
  config migration `041_heal_config_keys_to_reader_catalog`; read live through the `WatchConfig`
  watcher. Removed with its reader, rows, wiring entries and catalog row.

FR-18 and FR-19 need no config key.

## Database Changes

- `xstockstrat-config`: two new numbered migrations (the next free numbers after `065`; owner
  decision 2026-12-24, debate.md D-60a). The first deletes the `trading.broker.paper` row, with a down
  that restores the feature-321 seed. The second deletes the
  `trading.reconciliation.systemic_threshold_pct` row and seeds
  `trading.reconciliation.unreachable_ticks`, with a down that restores the `0.5` seed and removes the
  new row. Neither is applied anywhere before the integration merge. Migration 059 inserts
  only into `config.config_values`, so there is no catalog table row to delete. Run order is free:
  if the rows go before the new trading binary starts, the old binary falls back to
  `APPLICATION_ENV != "production"`, which on staging is paper — the value it reads today — and to
  the `0.5` threshold default.
- `xstockstrat-trading` / `xstockstrat-portfolio`: none expected; `broker_accounts.is_paper` and the
  `trading_mode` columns already exist. Recon must confirm.

## Testing Note

Nothing in this feature's automated tests needs live market access. Live-host assertions (for example
`@AC-120`) run against a fake broker HTTP server, as the trading service's existing broker tests do.
What a fake cannot prove — how Alpaca really answers an order edit and a cancel of a replaced order —
is checked once on the paper account after the deploy and before live is turned on (the hard gate in
`design.md`).

## Feature Workflow Notes

Branch to create: `feature/live-paper-any-environment` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change) — trading, analysis, config
- [ ] 2 service owners + platform lead (breaking proto change) — applies if the design removes or
  retypes a field
- [x] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] **Mode input shape (FR-1).** Resolved: a new input whose zero value is rejected; the bool
  cannot be reused. Exact field and number are deferred to design.
- [x] **Order mode source (FR-3).** Resolved: the account is the only source; a contradicting
  request field is rejected.
- [x] **Offline accounts.** Resolved: they take an explicit mode like every other broker type
  (FR-1). They hold real bookkeeping and are stamped paper on staging today.
- [x] **One halt switch for both modes.** Resolved by the owner 2026-12-24: reconciliation failures
  block only the affected account (FR-13). The manual switches stay shared.
- [x] **Looser staging thresholds apply to live.** Resolved by the owner 2026-12-24: leave and
  document (FR-10).
- [x] **Other environment-name branches.** Resolved: out of scope (see Out of Scope).
- [x] **Design decisions.** All points this spec left to design are decided in `design.md`
  (approved 2026-12-24 after 9 debate rounds; register in `debate.md`).
- [x] **`GetTradingEnvironment`.** Resolved in design: kept and reshaped; FR-5 fixes the outcome
  either way.
- [x] **Live guard.** Resolved by the owner 2026-12-24: boot-time environment variable (FR-11).
  How the homelab environment sets it (SOPS `homelab` block, a GitHub environment variable, or the
  release script) is deferred to design.
- [x] **IBKR mode.** Resolved by the owner 2026-12-24: declare and check the account-ID prefix
  (FR-12). **Known risk carried to design**: the `DU` prefix is IBKR's documented convention as the
  author recalls it; it has not been verified against IBKR documentation or a live endpoint this
  session. Design must cite a source or return to the owner (ledger `fails.md`, 2026-08-05: a
  guessed broker field shipped behind a mock that encoded the same guess).
- [x] **What a blocked account means (FR-13).** Resolved in FR-13a–d: a mismatch and a sustained
  unreachable broker both halt the account through the existing per-account halt, with the owner
  alerted. Only the run length is deferred to design. The self-clearing alternative goes to the
  owner at the design gate.
- [x] **Credential update (FR-2, FR-12).** Resolved: a credential update is checked against the
  stored mode; found by review attempt 2 (an IBKR paper account could otherwise be re-pointed at a
  live account ID).
- [x] **What the live switch blocks (FR-11).** Resolved in FR-11a–g: with the switch off a live
  account is read-only and no live broker is contacted, cancel included; only deregistration is
  allowed. Gating cancel reverses the documented "CancelOrder is never gated" rule
  (`services/xstockstrat-trading/CLAUDE.md`) for this one case; it is the author's decision and goes
  to the owner at the design gate.
- [x] **Known trap (ledger `fails.md`, "sweep producers and readers")**: carried to design —
  retiring `trading.broker.paper` must be proven by grepping every reader and producer, including
  test fixtures and e2e mocks.
- [x] **Known trap (ledger `fails.md` 2026-08-05 broker-accounts-ui)**: carried to design — verify
  each portfolio request shape before specifying FR-3 plumbing.
- [x] **Overlap**: feature 357 (`fix-portfolio-internal-position`, in-progress, no open PR to
  `main-dev`) edits portfolio position listing. Re-check when the implementation spec names files.
