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
is (FR-12).

FR-3. Every record derived from an account carries that account's mode: orders, partial and full
fill events, broker position syncs, the offline-account position recompute, positions and P&L. A
request naming a mode that contradicts its account is rejected before it reaches a broker. No
portfolio or P&L read returns one money figure that spans both modes: a read that names neither an
account nor a mode is answered per mode or rejected (which one is a design decision).

FR-4. No code path derives paper or live from the environment: the `trading.broker.paper` config key
is retired, `APPLICATION_ENV` is not consulted for mode, and the `TRADING_MODE` environment variable
is removed from local compose and the homelab deploy pipeline.

FR-5. In the UI the mode belongs to the account, not the deployment:
  a. the registration form (broker and offline accounts) has a paper/live control with no option
     preselected;
  b. every account list, the account selector, the order ticket and the order submit confirmation
     show the mode of the account in question;
  c. orders, positions, portfolio and P&L views on `/trader` query with the selected account's
     mode. With no account selected (for example when the account list failed to load) a page shows
     its empty or error state; it never queries with an unspecified mode and totals both;
  d. no view adds paper and live quantities, equity, cash, buying power or P&L together; a view
     spanning several accounts shows paper and live as separate groups, each with its own totals.
     The views that span accounts today are the `/trader/portfolio` page ("Combined equity", "Cash",
     "Buying power", "Day P&L", "Total P&L" over every account), the `PortfolioPanel` "All accounts"
     totals, and the `/insights` home "All Accounts" totals;
  e. the three `/insights` pages that have no account selector and compute results over every
     closed position — the performance dashboard, `/insights/attribution` and
     `/insights/pnl-patterns` — each gain a Paper / Live control. It opens on Live when the user has
     at least one live account and on Paper otherwise. Every figure on the page is computed only
     from closed positions whose mode is the one chosen: on the dashboard trade count, win rate,
     realized P&L, average return, hold time, equity curve, drawdown and Sharpe; on attribution the
     per-source total P&L, trade count, win rate and average return, including the CSV copy; on
     P&L patterns the averaged factor impact.

FR-6. The agent's account tools carry the same choice: `manage_account` and
`manage_offline_account` require a mode when registering, and `list_accounts` reports each
account's mode.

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
scenarios assert it. Historical records are not rewritten: `docs/roadmap/features/`,
`docs/roadmap/ledger/` and `docs/reports/`.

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
account for it.

FR-11. **Live-trading switch (owner decision 2026-12-24).** A deployment can register or trade a
live account only when it sets a boot-time environment variable (working name
`LIVE_TRADING_ENABLED`, exact name fixed in design). When it is unset or false, live accounts are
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
Paper accounts are unaffected. Local compose and CI leave the variable unset. The homelab staging
environment — the only homelab environment that exists — sets it; any later environment chooses for
itself. Turning the switch off on a deployment that holds open live positions leaves them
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
  b. an account whose broker cannot be reached for a run of consecutive reconciliation ticks is
     halted with halt source `HALT_SOURCE_RECONCILIATION`, and its owner receives the CRITICAL halt
     alert — the same per-account halt a mismatch produces, cleared the same way (`ResumeAccount`).
     Today this case halts nothing and only feeds the platform-wide escalation, which is also its
     only alert;
  c. a single failed tick halts nothing (the run length is a design decision, no shorter than the
     mismatch grace window);
  d. no other account is halted or blocked by that failure;
  e. "cannot be reached" means the reconciliation call failed without an answer from the broker
     (network error, timeout, 5xx). An account whose credentials the broker rejects, and a call held
     back or answered by the broker's rate limit (`broker.ErrRateLimited`), are not "unreachable":
     both are skipped for that tick without counting toward the run, as rejected credentials are
     today;
  f. the `trading-reconciliation-poller` internal-caller write grant on `platform.trading_state`
     (`services/xstockstrat-config/src/grpc/authz.ts`) is removed with its only user.
The author reads the owner's sentence as (b). The alternative — a block that clears by itself when
the broker is reachable again — is put to the owner at the design gate.

FR-14. Every alert about an account, an order or a position names the account and its mode
(`paper` or `live`) in its text: the portfolio risk alerts (concentration, drawdown), the order
approval alert and the account halt alert. With both modes in one deployment the operator must be
able to tell from the alert alone whether real money is involved.

## Safety Properties of the Old Rule and What Replaces Each

| Old property | Replacement |
|---|---|
| A non-production deployment could not reach real money | FR-11: live needs a boot-time variable that local compose and CI do not set |
| Nobody could register a mode the deployment did not run | FR-11 for live; FR-1 makes the choice explicit. No new role restriction: any authenticated user may register an account, as today (accepted) |
| One unambiguous mode on screen | FR-5b: the mode is on every account, the order ticket and the submit confirmation |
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
- The strategy "taken" count on the `/insights` strategies pages (`GetStrategyAnalytics`) counts a
  strategy's orders in both modes. It is a count of orders, not money. Accepted for this feature
  and listed in the operator note (FR-10).

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-trading` — owns `broker_accounts.is_paper`, `RegisterBrokerAccount`,
  `GetTradingEnvironment`, order mode stamping, the offline recompute stamp, the reconciliation
  poller's escalation, and the `trading.broker.paper` reader.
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
  `deploy/homelab/render-assert.jq`, `scripts/homelab-release-env.sh`,
  `scripts/homelab-render.test.sh`.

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
  (register with a required mode) and `list_accounts` (report mode). Exact argument and response
  shape is a design decision.
- [ ] **None**

## Proto Contract Changes

- `trading.v1.RegisterBrokerAccountRequest`: gains a mode input whose zero value is rejected. Field
  3 `is_paper` (a proto3 bool, `[deprecated = true]`, ignored today) cannot carry it, because an
  omitted bool reads as live. Additive on the wire; behaviourally breaking for any caller that sends
  no mode.
- `trading.v1.GetTradingEnvironmentResponse.trading_mode` (field 1): no longer meaningful. Whether
  the RPC is removed or reshaped (for example to report whether live trading is enabled) is a design
  decision.
- `trading.v1.PlaceOrderRequest.trading_mode` (field 12): comment and semantics per FR-3.
- `analysis.v1.GetAttributionRequest` (fields 1–3 in use) and `analysis.v1.QueryPnLPatternsRequest`
  (fields 1–5 in use): each gains an additive `TradingMode` field. A request that leaves it
  unspecified is rejected with `InvalidArgument`; it is never answered with both modes combined.
- Comments stating the old rule: `trading.proto` (`BrokerAccount.is_paper`,
  `RegisterBrokerAccountRequest.is_paper`), `common.proto` (`TradingMode`), `config.proto` header.

## Config Key Changes

No new config keys are required by this spec (see the FR-13b note below). One key is **retired**:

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

FR-13b needs a run length. Design either reuses the existing `trading.reconciliation.grace_ticks`
(int, default `1`) or declares one new key here, with the full contract, before `/sdd-spec`.

## Database Changes

- `xstockstrat-config`: one new numbered migration (the next free number after `065`) deleting the
  `trading.broker.paper` and `trading.reconciliation.systemic_threshold_pct` rows, with a down that
  restores the feature-321 seed and the `0.5` seed. Migration 059 inserts
  only into `config.config_values`, so there is no catalog table row to delete. Run order is free:
  if the rows go before the new trading binary starts, the old binary falls back to
  `APPLICATION_ENV != "production"`, which on staging is paper — the value it reads today — and to
  the `0.5` threshold default.
- `xstockstrat-trading` / `xstockstrat-portfolio`: none expected; `broker_accounts.is_paper` and the
  `trading_mode` columns already exist. Recon must confirm.

## Testing Note

Nothing in this feature needs live market access. Live-host assertions (for example `@AC-5`) run
against a fake broker HTTP server, as the trading service's existing broker tests do.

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
- [x] **`GetTradingEnvironment`.** Deferred to design (remove or reshape); FR-5 fixes the outcome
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
