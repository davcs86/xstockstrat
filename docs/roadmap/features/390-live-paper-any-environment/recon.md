# Recon: live-paper-any-environment

**Created**: 2026-12-24
**From**: product-spec.md
**Tree**: claude/live-paper-env-flexibility-393494@aac01d5 ≡ origin/feature/live-paper-any-environment
**Affected services**: xstockstrat-trading, xstockstrat-portfolio, xstockstrat-analysis, xstockstrat-config, xstockstrat-ui, xstockstrat-agent, packages/proto, deploy tooling

Path aliases used below: `T` = `services/xstockstrat-trading`, `S` = `T/internal/service/trading.go`,
`P` = `services/xstockstrat-portfolio`, `A` = `services/xstockstrat-analysis`,
`C` = `services/xstockstrat-config`, `UI` = `services/xstockstrat-ui`, `G` = `services/xstockstrat-agent`.

---

## Objective

Make paper/live a property of the broker account instead of the deployment environment: the mode is
chosen at registration, stored on the account, immutable, and is the only source of mode for every
order, fill, position and P&L figure. A boot-time variable gates live trading, a reconciliation
failure blocks only the affected account, and no view or alert leaves the operator unsure whether
real money is involved.

## Codebase Map

- **`xstockstrat-trading`** (Go)
  - Entry point: `T/cmd/server/main.go:117` (`LoadBrokerPool`, fatal on error), loops started `:129-139`
  - Handler: `T/internal/handler/trading.go:278` (`RegisterBrokerAccount`), `:328-333` (`GetTradingEnvironment`)
  - Last migration: `013` (`T/migrations/`); `002_broker_accounts.up.sql:5` `is_paper BOOLEAN NOT NULL DEFAULT TRUE`; `001_orders_hypertable.up.sql:20` `trading_mode TEXT NOT NULL DEFAULT 'paper'`
  - Config-read pattern: `T/internal/config/config.go:19-47` (`Config`, `LoadFromEnv`, `getEnv`); watcher getters `T/internal/config/watchcore.go:380-422` (`GetString/GetInt/GetFloat/GetBool(key, default)`). No bool env var in `Config` today; bool idioms `T/internal/repository/pool.go:31` (`DB_PGBOUNCER` `"true"`/`"1"`), `T/internal/telemetry/otel.go:39`
  - Mode derivation: `environmentIsPaper` `S:3192-3194`; callers `S:1087`, `S:3064`, `S:3098`, `S:3181`, `S:4260`. `resolveTradingMode` `S:4256-4264` (request field wins, account never consulted); callers `S:512`, `S:824`, `S:3446`
  - Stamping sites: order row and events `S:684,707,723,756,813` (request/config), offline order `S:877,900`, offline recompute `S:1086-1089,1133` (config/env), fills `S:2279,2300` (stored order), bracket-leg fills `S:2206`, broker sync `S:2934-2937,2960,2976` (`client.IsPaper()`), reconcile query `S:2639-2642`
  - DB mode mapping: `T/internal/repository/trading_repo.go:491-496` `modeStr` (non-LIVE, incl. UNSPECIFIED → `"paper"`), `:555-560` `parseMode` (default PAPER); `ListOrders` filters by request mode `S:1722,1734`
  - Account lifecycle: `RegisterBrokerAccount` `S:3052-3120` (offline branch `:3058-3076`, broker branch `:3079-3119`, `req.IsPaper` ignored); `UpdateBrokerAccountCredentials` `S:3124-3175` (no `is_active` check); `DeregisterBrokerAccountSvc` `S:3629-3664`; `ResumeAccountSvc` `S:3668-3725` (admin only, no ownership check — `T/internal/middleware/authz.go:17`); `LoadBrokerPool` `S:298-342`; `instantiateBrokerLocked` `S:3744-3768`; `ibkrClientConfig` `S:3727-3740`; `ibkrCreds` `S:91-99`; `validateIBKRCreds` `S:103-126` (presence only); `recordToProtoAccount` `S:3568-3588`
  - Repository: `T/internal/repository/account_repo.go:18-39` (`BrokerAccountRecord`), `:66-82` (`CreateBrokerAccount` inserts `is_paper`), `:142-149` (`UpdateCredentials` never touches it). No method changes `is_paper` after insert
  - Broker pool: `brokerPoolEntry{client, brokerType, userID}` `S:75-82` — carries **no mode**; lookup `resolveAccount` `S:365-396`; every loop filters only on `brokerType == OFFLINE`
  - Background loops: fill poller `S:1829/1852` (+ legs `S:1958`, `S:2007`), position sync `S:2834/2878`, credential health `S:3243/3267`, order-intent sweeper `T/internal/service/order_intent.go:121` (DB only), bracket watchdog `S:3502/3520`, reconciliation `S:2359`, emergency flatten `flattenAndHalt` `S:3384`
  - Reconciliation: `reconcileTick(ctx, graceTicks, systemicThresholdPct) (systemicCount, totalAccounts)` `S:2501-2706`; grace state `reconcileCandidates map[string]int` `S:196` keyed per mismatch; `recordReconciliationCandidate` `S:2386-2395`; `emitReconciliationFinding` `S:2408-2435`; `escalateSystemic` `S:2711-2740`; `configSetConfigForwarder` `S:45-49`, wired `S:269`, real impl `T/internal/config/config.go:124-131`; `haltAccount` `S:3344-3380`; errors `T/internal/broker/broker.go:20` (`ErrInvalidCredentials`), `:32` (`ErrRateLimited`)
  - Order gates: `PlaceOrder` `S:456-602` (offline branch returns at `:507`, skipping halt, trading_state and approval); `ReplaceOrder` `S:1519`; `CancelOrder` `S:1308`; `ConfirmOrder` `S:948`
  - Alerts: approval `S:4460-4468`; halt `S:3367-3374`; mismatch `S:2423-2430`; resume `S:3707-3713`; bracket failure `S:4016-4024`; fill `S:4476-4485`
- **`xstockstrat-portfolio`** (Go)
  - Service: `P/internal/service/portfolio_service.go` — `GetPortfolio` `:882-978`, `GetPosition` `:981`, `ListPositions` `:992`, `GetPnL` `:1028-1060`, `ListPortfolios` `:2014-2104`, `checkRiskLimits` `:1410-1451`, `emitRiskAlert` `:1454-1473`
  - Handler: `P/internal/handler/portfolio_handler.go:91` (wraps every `GetPortfolio` error as `CodeInternal`), `:415-449` (classifiers default to Internal), `:158` (`ListPortfolios` passes codes through)
  - Repository: `P/internal/repository/portfolio_repo.go:254-274` (position scan reads `modeStr`, never sets `TradingMode`), `:364-369` (`AccountBalance` lacks mode), `:395-398` (`GetAccountDrawdowns` filters on mode), `:333-350` (`DeletePositionsNotInSync` not mode-scoped)
  - Last migration: `019_fill_applied_events`; `positions.trading_mode` (`002_add_trading_mode.up.sql:5-6`), `account_balances.trading_mode` (`004_account_balances.up.sql:5-8`), `offline_account_realized.trading_mode` (`012_offline_account_realized.up.sql:8-11`)
  - Mode source: event payload strings only (`processOrderFill` `:412`, default PAPER at `:430-433`); portfolio dials ledger, marketdata, notify — no trading client (`:135-158`)
- **`xstockstrat-analysis`** (Python)
  - Servicer: `A/app/handlers/servicer.py` — `QueryPnLPatterns` `:4627-4666`, `GetAttribution` `:4682-4768`, `_drain_held_symbols` `:6911-6927`, `GetStrategyAnalytics` `:6930`
  - Repositories: `A/app/repositories/pnl_positions.py:86-106`, `A/app/repositories/pnl_pattern_samples.py:36-61`
  - Last migration: `034`; `pnl_positions.trading_mode TEXT NOT NULL` (`A/migrations/016_order_snapshots_pnl_patterns.up.sql:42`), stored as the enum **name** (`TRADING_MODE_PAPER` / `TRADING_MODE_LIVE`)
- **`xstockstrat-config`** (Node)
  - Grant: `C/src/grpc/authz.ts:86-97` (single allowlist entry), `:110-126` (`hasInternalCallerAuthority`); consumer `C/src/grpc/configServiceImpl.ts:753-812`
  - Last migration: `065_indicators_sandbox_warm_pool_key` (no `064_*`); seed `059_trading_broker_paper_per_environment`; `041_heal_config_keys_to_reader_catalog.up.sql:224,349-364`
- **`xstockstrat-ui`** (Next.js)
  - Mode source: `UI/src/context/AccountContext.tsx:58-59` (`getTradingEnvironment`), type `:11`, providers `UI/src/app/trader/providers.tsx:14` and `UI/src/components/insights/PerformanceDashboard.tsx:295`
  - Registration: `UI/src/components/trader/accountShared.tsx:409` (`AddAccountForm`), `:187-258` (`EditCredentialsForm`), `:264-392` (`AccountRow`)
  - Ticket: `UI/src/components/trader/OrderForm.tsx:114-153`
  - BFF: `UI/src/lib/traderBff.ts:34-75`, `UI/src/lib/insightsBff.ts:33-169`, key shape `UI/src/lib/bffShared.ts:137`
- **`xstockstrat-agent`** (Python)
  - Tools: `G/app/tools.py:2554-2573` (`manage_offline_account`), `:2669-2678` (`manage_account`), `:2759-2775` (`list_accounts`)
  - Client: `G/app/client.py:2685-2713` (register), `:2468-2487` (offline register), `:2454-2465` (`_account_to_dict`, pins `is_paper`)
- **`packages/proto`**
  - `packages/proto/trading/v1/trading.proto`: `BrokerAccount` `:238-258` (next free 13), `RegisterBrokerAccountRequest` `:260-273` (next free 5), `UpdateBrokerAccountCredentialsRequest` `:279-284`, `GetTradingEnvironmentResponse` `:292-297` (next free 3), `PlaceOrderRequest` `:112-140` (`trading_mode=12`, next free 17), `HaltSource` `:231-235`
  - `packages/proto/common/v1/common.proto:49-55` (`TradingMode`), `:57-61` (old-rule comment on `Environment`)
  - `packages/proto/portfolio/v1/portfolio.proto`: `Portfolio` `:47-71` (no mode, next free 18), `Position.trading_mode=10` `:83`, request next-free numbers `GetPortfolio` 4, `GetPosition` 5, `ListPositions` 7, `GetPnL` 5, `ListPortfolios` 2
  - `packages/proto/analysis/v1/analysis.proto`: `QueryPnLPatternsRequest` `:902-908` (next free 6), `GetAttributionRequest` `:915-919` (next free 4); `common.proto` already imported `:10`
- **Deploy tooling**
  - `docker-compose.yml:15-17` (`x-common-env`, `TRADING_MODE: paper`, merged into 12 services); trading block `:448-487`
  - `deploy/homelab/compose.yml:4-6` (`${TRADING_MODE:?…}`), trading `:228-255`
  - `deploy/homelab/render-assert.jq:3-4,23,27,39-40`
  - `scripts/homelab-release-env.sh:16-23,39,43`; `scripts/homelab-render-check.sh:21`; `scripts/homelab-render.test.sh:59-64,108-133,194`
  - `.github/workflows/deploy-homelab.yml:60-64,98-120,158-161`; `scripts/sops_secrets.py:22-43,160-236`

## Patterns to REUSE

- Mode enum on new request fields → `xstockstrat.common.v1.TradingMode` (`packages/proto/common/v1/common.proto:49-55`), already imported by trading and analysis protos; UNSPECIFIED is the rejectable zero value
- Boot-time bool env var in trading → `getEnv` in `T/internal/config/config.go:49` with the `== "true"` idiom at `T/internal/repository/pool.go:31`
- Per-account halt for an unreachable broker → `haltAccount(..., HALT_SOURCE_RECONCILIATION)` `S:3344-3380`, the path `emitReconciliationFinding` `S:2408-2435` already uses; cleared by `ResumeAccountSvc` `S:3668-3725`
- Consecutive-tick counting → the `reconcileCandidates` map and `recordReconciliationCandidate` `S:196,2386-2395` (fires at `>= 1+graceTicks`); a per-account key is a new key shape in the same map, not a new mechanism
- Error classification in reconcile → the `ErrInvalidCredentials` skip at `S:2542-2544`, extended to `ErrRateLimited` (`T/internal/broker/broker.go:32`)
- Paper-vs-live host tests → `T/internal/broker/alpaca_test.go:51-52,89-90` (`httptest` URL as one host, `"http://should-not-be-called"` as the other); service level `swapDefaultTransport` `T/internal/service/trading_ibkr_auth_test.go:58-63`
- Trading test fakes → `fakeBroker` `T/internal/service/trading_bracket_test.go:28`, `fakeReconciliationBroker` `trading_reconciliation_test.go:87` (has `isPaper`), `fakeAccountRepo` `trading_bracket_test.go:642`, `offlineAccountRepo` `trading_offline_test.go:32`, `fakeNotifyClient` `trading_bracket_test.go:346`
- Config key retirement migration → `C/migrations/034_retire_portfolio_snapshot_interval.up.sql:6-8` (plain DELETE) and its `.down.sql:8-13` (re-insert, `ON CONFLICT DO NOTHING`); seed literals to restore are in `059…up.sql` and `041…up.sql:224,349-364` (restore the namespace-relative key — 044 made keys relative)
- Analysis mode filter → `pnl_positions.trading_mode` column; attribution clause at `A/app/repositories/pnl_positions.py:93`, patterns subquery at `A/app/repositories/pnl_pattern_samples.py:52-55`
- UI Paper/Live control → `UI/src/components/ui/toggle-group.tsx` (`type="single"`, used at `OrderForm.tsx:192-205`, `app/insights/screener/page.tsx:429-441`); no new primitive (`docs/patterns/ui-ux-governance.md:75-81`)
- UI mode badge → `UI/src/components/shared/TradingModeBadge.tsx:12-23` with badge variants `paper`/`live` (`UI/src/components/ui/badge.tsx:23-24`); only its title text states the old rule
- UI per-account mode → `BrokerAccount.isPaper` is already on the generated client type (proto `:243`); no UI code reads it yet
- UI form validation → react-hook-form + zod in `accountShared.tsx:400-407` (`addAccountSchema`), `:80-119` (`credentialSchema`)
- UI confirm dialog → `RowActionsMenu` `confirm:{title,description}` (`UI/src/components/trader/OrdersTable.tsx:155-160`)
- UI cross-account totals → `sumPortfolioTotals` `UI/src/lib/portfolioTotals.ts:35-69` called once per mode group
- BFF: new request fields on existing RPCs need no BFF line (`forward` passes `req` through); a new RPC needs a `router.service` entry (`UI/src/lib/traderBff.ts`, `insightsBff.ts`)
- Agent tool parameter schema comes from the signature and docstring (`G/tests/conftest.py:36-63`); a parameter change keeps the tool count at 45
- Fixtures: UI `UI/e2e/fixtures/accounts.ts:15-89`, `portfolios.ts`, `positions.ts`, `orders.ts` (`LINEAGE_ORDERS` has a live order `:93`), `ledgerEvents.ts:94-200`, catalog `UI/e2e/fixtures/INVENTORY.md`; portfolio `P/internal/testdata/ledger.go`; analysis `A/tests/conftest.py:142,271`

## Existing Business Rules (preserve / extend)

From the `scenario-recon` digest (1,791 scenario headings in scope: `platform.feature` read in full,
the six service suites screened by targeted reads and keyword search). All six affected services
have an acceptance suite. **34 CHANGE** rows; every one needs owner sign-off recorded in
`context.md`. Rows marked **(not in FR-9)** are CHANGEs the product spec's FR-9 list does not name.

CHANGE — environment-owned mode, `TRADING_MODE`, `trading.broker.paper`, `GetTradingEnvironment`:
- **CHANGE** `@AC-9 @feature-196` "request-only dead fields stay server-ignored" (`docs/sdd/business-rules/platform.feature:344`) — `is_paper` may stay ignored, but "behavior resolved from headers and environment as today" no longer holds for mode
- **CHANGE** `@AC-4 @feature-321` "trading.broker.paper is seeded per environment and falls back to the application environment" (`platform.feature:2818`) — retired whole, with the key
- **CHANGE** `@AC-22 @feature-279` "APP_ENV cannot change the mode, environment or database names" (`platform.feature:1208`) — asserts rendered `TRADING_MODE`
- **CHANGE** `@AC-29 @feature-279` "The render check names each broken render and never passes an empty one" (`platform.feature:1258`) — the `trading-mode:xstockstrat-trading` broken-render case disappears
- **CHANGE** `@AC-18 @feature-332` "Homelab staging reports the staging environment" (`platform.feature:2369`) — asserts `TRADING_MODE "paper"` on all 12 services
- **CHANGE** `@AC-7 @feature-157` "A confirmed offline fill updates positions via the shared absolute-sync path" (`services/xstockstrat-portfolio/acceptance/offline-account-portfolios.feature:14`) — the event carries the account's mode, not "the environment trading_mode"
- **CHANGE** `@AC-3 @feature-270` "An order placed while the environment is unknown is not tagged PAPER" (`services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature:23`) — source becomes the selected account's mode
- **CHANGE** `@AC-12 @feature-270` "No trader page labels the account as Paper while the environment is unknown" (`fix-ui-trader-feedback.feature:84`) — the "never label an unknown mode Paper" intent needs an account-based replacement
- **CHANGE** `@AC-10 @feature-095` "The order ticket's execution path is unchanged" (`services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature:66`) — "environment-fixed LIVE mode" becomes the account's mode
- **CHANGE** `@AC-9 @feature-031` and `@AC-10 @feature-031` "Paper Trading" label visible/absent by environment-derived mode (`services/xstockstrat-ui/acceptance/strategy-performance-dashboard.feature:87,93`) — replaced by the Paper/Live control

CHANGE — registration without a mode is rejected (FR-1/FR-6):
- **CHANGE** `@AC-1 @feature-157` "Create an offline account with no broker credentials" (`services/xstockstrat-trading/acceptance/offline-account-portfolios.feature:13`) **(not in FR-9)** — needs a required mode input
- **CHANGE** `@AC-2 @feature-157` "Registering an offline account does not require credentials" (`offline-account-portfolios.feature:21`) **(not in FR-9)** — same; the no-credentials rule is preserved
- **CHANGE** `@AC-1 @feature-164` "Register an Alpaca broker account" (`services/xstockstrat-agent/acceptance/agent-broker-account-tools.feature:8`) **(not in FR-9)** — register without a mode is refused

CHANGE — results over every closed position, cross-account totals (FR-5d/e):
- **CHANGE** `@AC-1`, `@AC-7`, `@AC-9` `@feature-029` (`services/xstockstrat-analysis/acceptance/signal-performance-attribution.feature:14,60,67`) — the request needs a mode; no mode is `InvalidArgument`
- **CHANGE** `@AC-3 @feature-042 @feature-225` "QueryPnLPatterns returns the caller's ranked positive and negative factors" (`services/xstockstrat-analysis/acceptance/order-snapshots-pnl-patterns.feature:25`) — mode required
- **CHANGE** `@AC-14 @feature-225` "QueryPnLPatterns returns only the caller's own pattern samples" (`services/xstockstrat-analysis/acceptance/private-by-default-enforce-contract.feature:22`) **(not in FR-9)** — call shape gains a mode; owner isolation preserved
- **CHANGE** `@AC-2`, `@AC-8` `@feature-029` (`services/xstockstrat-ui/acceptance/signal-performance-attribution.feature:14,21`) — table and CSV scoped by the control
- **CHANGE** `@AC-4 @feature-042` "The Insights P&L Patterns view renders ranked factor cards" (`services/xstockstrat-ui/acceptance/order-snapshots-pnl-patterns.feature:10`) — scoped by the control
- **CHANGE** `@AC-1 @feature-031` "Equity curve renders cumulative P&L from closed trades…" (`strategy-performance-dashboard.feature:8`) — chosen mode's closed positions only
- **CHANGE** `@AC-30 @feature-240` "The combined PortfolioPanel sums each account's own figures" (`services/xstockstrat-ui/acceptance/offline-account-full-pnl.feature:32`) **(not in FR-9)** — one combined total becomes per-mode group totals

CHANGE — systemic escalation and the poller's config grant (FR-13):
- **CHANGE** `@AC-45 @feature-294` "Repeated systemic escalation is countable and the broker label covers IBKR" (`services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature:55`) — the systemic half goes; the IBKR broker-label half stays
- **CHANGE** `@AC-1 @feature-315` "an automatic account halt alert targets the account owner" (`services/xstockstrat-trading/acceptance/fix-alert-event-targeting.feature:9`) — only the line-16 systemic-alert clause goes
- **CHANGE** `@AC-9 @feature-249` "A credential-rejected IBKR broker call is not counted as systemic" (`services/xstockstrat-trading/acceptance/fix-ibkr-request-signing.feature:103`) — restated as "does not count toward the unreachable run and halts nothing"
- **CHANGE** `@AC-3 @feature-306` "The poller exception is gone" (`services/xstockstrat-config/acceptance/config-keys-alias-removal.feature:27`) **(not in FR-9)** — asserts the poller's `REDUCE_ONLY` write succeeds
- **CHANGE** `@AC-2 @feature-241 @feature-319` "An automated internal-caller write is attributed to its x-internal-caller identity" (`services/xstockstrat-config/acceptance/fix-config-audit-author-spoof.feature:25`) — with the only grant gone the successful write cannot happen
- **CHANGE** `@AC-25 @feature-295 @feature-319` "Internal-caller grants and write bounds match on the canonical key" (`services/xstockstrat-config/acceptance/fix-config-keys-drift.feature:88`) — the grant half goes; the bound half stays
- **CHANGE** `@AC-1 @feature-319` "an internal-caller SetConfig from a peer without the trading SAN is denied" (`services/xstockstrat-config/acceptance/fix-auth-trust-hardening.feature:10`) — line 16 "the same call from a trading-SAN peer is authorized" becomes false; the denial clauses stay

CHANGE — exact alert text must name account and mode (FR-14), all **(not in FR-9)**:
- **CHANGE** `@AC-6 @feature-242` "A portfolio drawdown breach alert is targeted at the account owner" (`services/xstockstrat-portfolio/acceptance/fix-push-untargeted-broadcast.feature:13`) — pins the exact drawdown body
- **CHANGE** `@AC-3 @feature-231` "Concentration sums a symbol across accounts and alerts on the true weights" (`services/xstockstrat-portfolio/acceptance/fix-after-hours-positions-priced.feature:35`) — pins exact concentration messages; the cross-account sum stays within one mode
- **CHANGE** `@AC-9 @feature-231` "Any unpriced position skips concentration but drawdown still alerts" (`fix-after-hours-positions-priced.feature:64`) — pins the exact drawdown message

EXTEND:
- **EXTEND** `@AC-1`, `@AC-3` `@feature-169` ResumeAccount clears halt / emits an INFO alert (`services/xstockstrat-trading/acceptance/resume-halted-account.feature:6,20`) — adds `FailedPrecondition` for a live account with the switch off; the message names the mode
- **EXTEND** `@AC-4`, `@AC-5` `@feature-157` offline record / confirm (`services/xstockstrat-trading/acceptance/offline-account-portfolios.feature:28,36`) — refused for a live offline account with the switch off (FR-11d)
- **EXTEND** `@AC-7 @feature-249` "An incomplete IBKR credential blob is rejected at registration" (`fix-ibkr-request-signing.feature:83`) — adds the `DU`-prefix rejection (FR-12)
- **EXTEND** `@AC-1 @feature-172` drawdown alert (`services/xstockstrat-portfolio/acceptance/drawdown-enforcement.feature:12`) — the alert also names the mode
- **EXTEND** `@AC-6 @feature-164` "List all of the caller's accounts…" (`agent-broker-account-tools.feature:45`) — each account reports its mode
- **EXTEND** `@AC-3 @feature-157` account selector (`services/xstockstrat-ui/acceptance/offline-account-portfolios.feature:12`) — each option gains a mode badge
- **EXTEND** `@AC-5`, `@AC-8`, `@AC-11..13` `@feature-031` dashboard statistics (`strategy-performance-dashboard.feature:40,47,53,60,81`) — computed within the chosen mode

PRESERVE — halts, reconciliation, resume:
- **PRESERVE** `@AC-1/2/3 @feature-206` mismatch-halt rules incl. no false halt on a lookup error (`services/xstockstrat-trading/acceptance/fix-reconciliation-false-halt.feature:11,20,29`)
- **PRESERVE** `@AC-2 @feature-358` "A page error while reading platform positions skips the account for the tick" (`fix-trading-reconcile-reads.feature:20`) — a platform-side read failure must not count as "broker unreachable"
- **PRESERVE** `@AC-4 @feature-169` ResumeAccount is operator-only; `@AC-7 @feature-169` "Reconciliation poller resumes ticking after ResumeAccount" (`resume-halted-account.feature:26,41`) — the unreachable run must not instantly re-halt a resumed account
- **PRESERVE** `@AC-23`, `@AC-28` `@feature-347` rate-limit refusal is not "unreachable"; emergency flatten halts first (`alpaca-adaptive-rate-limit.feature:62,97`)
- **PRESERVE** `@AC-4 @feature-249` failed Live Session Token handshake classified per TRADING-3 (`fix-ibkr-request-signing.feature:37`) — the unreachable-vs-rejected split reuses this classification
- **PRESERVE** `@AC-1..6 @feature-179` UI resume control (`services/xstockstrat-ui/acceptance/ui-resume-halted-account.feature:9-45`); `@AC-5 @feature-169` agent resume (`services/xstockstrat-agent/acceptance/resume-halted-account.feature:6`)

PRESERVE — platform gates, approval, dedup, cancel:
- **PRESERVE** `@AC-1 @feature-304` trading_state gate (`config-keys-relative-consumers.feature:7`); `@AC-1/2 @feature-192` (`fix-trading-config-key-mismatch.feature:15,24`)
- **PRESERVE** `@AC-3 @feature-321` approval threshold persists `requires_approval` (`fix-trading-config-plumbing.feature:36`)
- **PRESERVE** `@AC-12`, `@AC-29` `@feature-347` submit dedup and rate-limited cancel (`alpaca-adaptive-rate-limit.feature:16,108`); `@AC-1..4 @feature-349` replace rules (`fix-replace-tif-before-intent.feature:8-32`); `@AC-3..9 @feature-267` cancel/replace audit (`fix-trading-order-state-audit.feature:25-70`)

PRESERVE — broker pool, credentials, offline record-not-route:
- **PRESERVE** `@AC-3 @feature-249` Live Session Token before first request (`fix-ibkr-request-signing.feature:29`) — applies only where a client exists
- **PRESERVE** `@AC-2`, `@AC-3` `@feature-379` no borrowed broker client; sole-account fallback (`fix-trading-broker-accounts.feature:22,32`) — the fallback must not cross modes
- **PRESERVE** `@AC-8`, `@AC-9` `@feature-157` pollers skip offline; confirm is offline-only (`offline-account-portfolios.feature:43,50`); `@AC-9 @feature-163` snapshot is offline-only (`snapshot-offline-positions.feature:31`)
- **PRESERVE** `@AC-1`, `@AC-3`, `@AC-4` `@feature-159` offline ticket and no offline blending in combined views (`services/xstockstrat-ui/acceptance/fix-offline-account-ui-gaps.feature:9,24,31`) — offline exclusion must survive per-mode grouping; `@AC-1 @feature-162` (`fix-insights-offline-ticket.feature:8`)
- **PRESERVE** `@AC-2`, `@AC-3` agent register error texts for missing/offline broker type (`agent-broker-account-tools.feature:16,23`) — must win over a new missing-mode error; `@AC-6 @feature-157` agent confirm (`services/xstockstrat-agent/acceptance/offline-account-portfolios.feature:11`)

PRESERVE — deregistration and mode separation on records:
- **PRESERVE** `@AC-15 @feature-157`, `@AC-18 @feature-163` deregistering an offline account purges its rows (`platform.feature:54,62`) — stays allowed with the switch off (FR-11f)
- **PRESERVE** `@AC-4 @feature-311` bracket leg fill reaches ledger and realized P&L (`platform.feature:2845`); `@AC-10 @feature-251` fill payload contract (`services/xstockstrat-trading/acceptance/fix-getpnl-source-service.feature:4`)
- **PRESERVE** `@AC-18 @feature-251` "A LIVE fill is excluded from paper GetPnL and from the paper fill lineage" (`services/xstockstrat-portfolio/acceptance/fix-getpnl-source-service.feature:111`); `@AC-1..17 @feature-251` (`:4-104`) call `GetPnL` without a mode in places — **rejecting mode-less `GetPnL` would turn them into CHANGE**
- **PRESERVE** `@AC-39`, `@AC-29` `@feature-240` `GetPortfolio` aggregates broker and offline P&L (`offline-account-full-pnl.feature:203,155`) — aggregation stays within one mode
- **PRESERVE** `@AC-2 @feature-231` persisted equity snapshot (`fix-after-hours-positions-priced.feature:26`); `@AC-14 @feature-157` account isolation (`offline-account-portfolios.feature:44`); `@AC-1/2/3 @feature-311` exactly-once fold (`fix-position-fold-correctness.feature:12,20,28`); `@AC-4 @feature-206` empty broker snapshot does not delete fill-derived positions (`services/xstockstrat-portfolio/acceptance/fix-reconciliation-false-halt.feature:11`)
- **PRESERVE** `@AC-6`, `@AC-1` `@feature-357` risk checks run per trading mode (`fix-portfolio-internal-position.feature:51,5`); `@AC-2/3 @feature-315` risk event types and owner (`services/xstockstrat-portfolio/acceptance/fix-alert-event-targeting.feature:9,18`)

PRESERVE — owner scoping:
- **PRESERVE** `@AC-1/4/5/6 @feature-312` order owner scope (`fix-read-path-owner-trust.feature:9-47`); `@AC-52 @feature-240` (`offline-account-full-pnl.feature:256`); `@AC-1/2/3/6 @feature-264` (`fix-portfolio-snapshot-surface.feature:10-32`); `@AC-1/2/3/7 @feature-263` BFF owner scope (`fix-edge-owner-scope.feature:14-40`); `@AC-7 @feature-164` (`agent-broker-account-tools.feature:52`); `@AC-2 @feature-312` (`platform.feature:2833`)
- **PRESERVE** `@AC-15 @feature-225` "A headerless QueryPnLPatterns is rejected" (`private-by-default-enforce-contract.feature:30`) — `UNAUTHENTICATED` is checked before the new missing-mode `InvalidArgument`

PRESERVE — config, deploy, telemetry:
- **PRESERVE** `@AC-54 @feature-294` config denial of a global `SetConfig` write is attributed (`services/xstockstrat-config/acceptance/signal-map-instrumentation.feature:30`) — holds while the internal-caller channel and its denial log stay; deleting the channel would make it CHANGE
- **PRESERVE** `@AC-3 @feature-241` free-text author without identity is rejected (`fix-config-audit-author-spoof.feature:34`); `@AC-10 @feature-147` config messages carry no `trading_mode` (`config-secrets-and-scoping.feature:72`)
- **PRESERVE** `@AC-19 @feature-295` config-wiring gate (`platform.feature:1433`); `@AC-1 @feature-322` no service sends the retired trading_mode axis (`platform.feature:2985`); `@AC-1 @feature-171` telemetry Resource carries no trading_mode (`platform.feature:121`)
- **PRESERVE** `@AC-8 @feature-279` "APP_ENV cannot override pipeline-generated values" (`platform.feature:1135`) — bears on how the live switch is rendered; `@AC-2 @feature-302` APP_ENV flat-key shape (`platform.feature:1494`) — becomes CHANGE if the switch is delivered as a new `KEYS` row
- **PRESERVE** `@AC-41 @feature-294` no identifier labels on metrics (`platform.feature:1356`); `@AC-10 @feature-307` theme independent of environment (`services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature:62`)

Not impacted: `fix-analysis-held-position-drains.feature` (`@feature-356`, the accepted cross-mode held drain); `fix-config-keys-contract.feature` `@AC-5` was already retired by feature 306, so FR-9's listing of that file yields no live CHANGE. No durable scenario asserts "CancelOrder is never gated" — FR-11b reverses prose only (`T/CLAUDE.md:25`).

## Dependencies

- Proto/RPC: `RegisterBrokerAccountRequest` (next free 5), `GetTradingEnvironmentResponse` (next free 3), `PlaceOrderRequest.trading_mode` (12, semantics), `GetAttributionRequest` (next free 4), `QueryPnLPatternsRequest` (next free 6); possibly `portfolio.v1.Portfolio` (next free 18). CI `buf breaking` currently excludes `trading/v1/trading.proto` (`.github/workflows/ci.yml:253-256`, marked TEMPORARY); `scripts/buf-gen.sh:37-41` checks against local `main-dev` with no exclusion. PROTO-2 (`packages/proto/docs/context-constitution.md:15`): never delete or renumber a field — deprecate
- Migration: config next number `066` (re-derive at implementation; `065` is the latest and `064` is a gap). Trading (`013`), portfolio (`019`), analysis (`034`): none needed for the mode columns
- Config keys: retire `trading.broker.paper` and `trading.reconciliation.systemic_threshold_pct`. Wiring: `scripts/config-wiring-stored.json:4900,4912,5260,5272`, `scripts/config-heal/catalog.tsv:171,186`; `scripts/config-wiring.json` has no entry for either. Regenerate with `python3 scripts/config-wiring-stored.py` (needs `DATABASE_URL`, `psql`, `migrate`); CI job `config-wiring-stored` (`ci.yml:1463-1506`) diffs it. `C/src/__tests__/brokerPaperSeedMigration.test.ts:6,27` tests migration 059's seed
- Inter-service edges: none added. One removed: trading → config `SetConfig` as `trading-reconciliation-poller` (`S:2717`)
- New env vars / ports: `LIVE_TRADING_ENABLED` (working name) on `xstockstrat-trading` only — absent from `docker-compose.yml` and `deploy/homelab/compose.yml`. `.do/*.yaml` are out of scope. `TRADING_MODE` is removed from both compose files; no service reads it at runtime (remaining hits are enum strings, telemetry tests that set it, and `scripts/integration-test.sh:24,37`, which uses it as a request value)

## Risks / Not-found

Trading:
- **Cancel is fail-open**: when `resolveAccount` fails the order is still marked CANCELED locally (`S:1385-1419`), and an order with no `BrokerOrderId` is canceled without a broker call (`S:1384`). The FR-11b gate must run before both
- **Nil client panics**: a non-offline pool entry with `client: nil` passes every `OFFLINE` filter and is dereferenced (sites `S:737,1392,1429,1437,1463,1629,1908,2009,2122,2539,2628,2640,2891,2910,3277,4092,4119,4124,4135`)
- **Omitting the pool entry** changes behaviour too: `resolveAccount` returns NotFound (`S:372`), the sole-account fallback count changes (`S:382-394`), and halt/credential state is not hydrated (`S:329-338`)
- `UpdateBrokerAccountCredentials` has no `is_active` check (`S:3131-3172`) and can re-pool a deactivated account (pre-existing; relevant because FR-11f keeps deregistration open)
- `ErrRateLimited` counts toward `systemicCount` today (`S:2547`) — conflicts with FR-13e
- No per-account consecutive-failure counter exists; candidates are keyed per mismatch
- A reconciliation finding emits two CRITICAL alerts (`emitReconciliationFinding` and `haltAccount`)
- Offline `PlaceOrder` returns at `S:507` before the halt, trading_state and approval checks (pre-existing; FR-7 covers broker orders, FR-11d covers the live offline case)
- `modeStr` maps UNSPECIFIED to `"paper"` (`trading_repo.go:491-496`): an unstamped order silently persists as paper
- `flattenAndHalt` on an account missing from the pool returns `no_broker` without halting (`S:3388-3392`)
- Events without a mode: `order.canceled`, `order.rejected`, `order.replaced`, `order.approval_requested`, mismatch_found, `account.deregistered`
- Test break radius: `T/internal/service/trading_paper_env_test.go:15-61` (whole file); `reconcileTick` signature has ~35 call sites across `trading_reconciliation_test.go`, `trading_ibkr_auth_test.go:381`, `trading_telemetry_test.go`; register calls needing a mode at `trading_broker_owner_gate_test.go:77`, `trading_ibkr_auth_test.go:315`, `trading_offline_test.go:320`, `trading_owner_scope_test.go:381`; IBKR ids without `DU` in tests (`U1`, `U123`, `val-U1`, `U1234567`)
- Not found: any `DU` prefix validation; a bool env var in trading `Config`; broker-account fixtures in `T/internal/testdata/`

Portfolio:
- `Position.trading_mode` is never populated on reads (`portfolio_repo.go:254-274`); the stop lookup at `portfolio_service.go:801` therefore keys on UNSPECIFIED and cannot match stops stored at `:436`/`:852` (pre-existing defect on the surface this feature touches)
- `GetPortfolio` without `account_id` sums Day and Total P&L over every balance and offline account regardless of mode (`:891-906,945-965`); with `account_id` it returns the balance without checking the requested mode (`:938-940`)
- `GetPnL` ignores `account_id` (`:1030`) and with UNSPECIFIED mode returns one scalar spanning both modes (`:1041-1047,1252`). No `GetPnL` caller found outside portfolio tests; the trader BFF does not register it
- `GetSnapshot` ignores mode and returns the closest snapshot of either mode (`portfolio_repo.go:185-208`)
- Consumers that write the raw payload mode with no default: position sync `:1805`, offline realized `:1835`, bracket `:1875`, balance sync `:1938`
- `DeletePositionsNotInSync` is not mode-scoped; `P/docs/context-constitution.md:45-46` records that `ListPortfolios` assumes an account never spans modes — FR-2 keeps that assumption true
- FR-14: the concentration alert aggregates by symbol across all accounts of a mode (`:1427-1442`), so there is no single account to name; portfolio has no account display name (no trading client)
- Portfolio alert bodies are pinned by durable scenarios the spec's FR-9 list does not name: `P/acceptance/fix-after-hours-positions-priced.feature:42,73`, `fix-push-untargeted-broadcast.feature:18`
- Callers that pass neither mode nor account: analysis `servicer.py:7203-7207` (`ListPositions`), agent `G/app/client.py:2659-2662` (`get_positions`), UI `usePortfolios(null)` and the `usePortfolio`/`usePositions`/`usePosition` hooks when both are null

Analysis:
- `pnl_pattern_samples` has no mode column; the filter goes in the `pnl_positions` subquery. No index on closed rows includes `trading_mode`
- Both handlers return an empty response early when the repo is None (`servicer.py:4635,4688`) — placement of the `InvalidArgument` check matters
- **Not in the spec's accepted cross-mode list**: `A/app/engine/entry_backfill.py:30-50,79-95` nets signed `filled_qty` across accounts and modes to infer entry time; paper and live fills can offset each other and move the exit-cooldown anchor
- Every existing test call omits mode (`A/tests/test_get_attribution.py:84,288,315`, `test_query_pnl_patterns.py:95,115,161,174,192`, `test_owner_header_guard.py:288`) and breaks when UNSPECIFIED is rejected

UI:
- `OrderForm` has **no pre-submit confirmation step** (`OrderForm.tsx:114-118`); the only post-submit text is `:149-153`. FR-5b names a "submit confirmation"
- `useOrders` sends `accountId` only from `filters` (`UI/src/hooks/useOrders.ts:45`); `OrderBook.tsx:21` and `positions/[symbol]/page.tsx:132` are not account-scoped today
- The dashboard's `portfolio.position.closed` payload carries `trading_mode` and `account_id` (`portfolio_service.go:590-594`) but `closedTradesFromEvents` reads neither (`UI/src/lib/performanceMetrics.ts:56-77`); `QueryEvents` has no payload filter (`packages/proto/ledger/v1/ledger.proto:60-70`) and the dashboard reads one 500-row page (`PerformanceDashboard.tsx:60-70`)
- `/trader/positions` with no account selected still queries and totals all rows (`positions/page.tsx:64,87-96`)
- `AccountPortfolioSelector.tsx:33-41` has its own `reduce`, not `sumPortfolioTotals`
- `orders/[id]/page.tsx:174` and `AccountContext.tsx:59` render UNSPECIFIED as PAPER
- `AccountManagementPanel` has no importer (definition only)
- No live-account e2e fixture; the closed-position fixture, mock and wire helper carry no mode or account (`UI/e2e/mock-backend.ts:574-596`, `fixtures/ledgerEvents.ts:94-200`)
- e2e that encode the old rule: `e2e/trader/order-form.spec.ts:200-293`, `e2e/insights/performance.spec.ts:51-70`, `e2e/alert-bell.spec.ts:94`, `e2e/theme/theme-bundle.spec.ts-snapshots/shell.aria.yml:33`

Agent:
- `G/tests/test_broker_account_client.py:286-319` is a `BrokerAccount` field-set parity guard — a new proto field on `BrokerAccount` trips it; `G/tests/test_account_tools.py:64` pins the positional register call
- Inventory surfaces for a parameter change: `G/app/tools.py` docstrings, `docs/runbooks/mcp-tools.md:1658-1766`, `G/acceptance/agent-broker-account-tools.feature:8,45`

Config:
- Seven durable config scenarios use the poller grant as their subject or example (see Existing Business Rules); `HEADER_INTERNAL_CALLER` is also used by the secret gate (`authz.ts:198,231`) and stays even if the allowlist empties
- Config tests built on the grant: `C/src/__tests__/internalCallerAuthz.test.ts:28-150`, `internalCallerSetConfig.test.ts:83-230`, `setConfigAuthz.test.ts:174-200,282`, `setConfigSpelling.test.ts:202,265`

Deploy / tooling:
- `scripts/homelab-release-env.sh`, `homelab-render-check.sh` and `homelab-render.test.sh` are `legacy` in `scripts/shell-allowlist.txt:11-13`. `docs/patterns/script-tooling.md` rule 0: "Extending an existing `legacy` script with new behaviour is the same violation in spirit — port it first." `check-shell-freeze.py` checks the allowlist only, so CI would not block an in-place edit
- No `vars.*` reaches the release script today; `sops_secrets.py` has no plain non-secret value source, and this host holds no SOPS age key
- The secret resolve runs from the workflow ref, while the release script and compose come from the image's commit (`deploy-homelab.yml:120-127`)
- `deploy/homelab/render-assert.jq:23` projects an allow-list of env keys — a new variable is invisible to the assertion unless added
- Docs stating the old rule that the spec's FR-9 list does not name: `docs/context-constitution.md:32`, `docs/patterns/ci-overview.md:80`, `docs/setup/alpaca.md:267,273`, `.claude/skills/sdd-review/reference/impl-spec-criteria.md:52,54`, `product-spec-criteria.md:43,52`, `G/app/scopes.py:26-27`, `C/docs/context-constitution.md:16,21,33`, `P/docs/context-constitution.md:45-46`
- `services/xstockstrat-marketdata/internal/config/config.go:42` defaults `ALPACA_BASE_URL` to the paper host. It is the market-data feed endpoint, not order routing, and is outside this feature
- **This host has no Go, Node, pnpm, buf, Docker, psql or migrate** (only `uv` and `python3`). Go, UI and proto-codegen checks cannot run here as-is; `/sdd-spec` must name how each step is verified (CI on the step PR, or a user-space toolchain install)

Ledger traps that apply:
- `fails.md` 2026-11-04 (homelab-compose-deploy): derive a deploy target's env from what each service reads, and assert pipeline-owned values for every service in a render test
- `fails.md` 2026-08-05 (broker-accounts-ui): a guessed broker field shipped behind a mock encoding the same guess — the IBKR `DU` prefix is a convention, not a documented guarantee (`context.md`)
- `fails.md` (config writer rename): a test asserting a retired key was in no step's Files list — every test in the break radius above must be assigned to a step
- `fails.md` 2026-10-07: a promoted durable suite kept names the design had replaced — durable CHANGE scenarios are edited in the same change

## Recommended Scope

Advisory step boundaries, in dependency order:

1. Proto: mode input on `RegisterBrokerAccountRequest`, live-enabled flag on `GetTradingEnvironmentResponse`, mode on the two analysis requests, comment corrections; regenerate stubs
2. Trading — account mode: explicit mode at registration (all broker types), IBKR `DU` check on register and credential update, order/offline/sync stamping from the account, contradicting request rejected, `environmentIsPaper` and `resolveTradingMode` removed
3. Trading — live switch: boot variable, pool behaviour for live accounts, RPC gates (register, place, replace, cancel, confirm, snapshot, credential update, resume), background loops
4. Trading — reconciliation isolation: per-account unreachable run, rate-limit skip, `escalateSystemic` and the config setter removed
5. Config: retirement migration, allowlist entry removed, wiring baselines, tests
6. Portfolio: mode-correct reads, mode populated on positions, alert text
7. Analysis: mode filter on attribution and P&L patterns
8. Agent: mode argument on the two tools
9. UI `/trader`: registration control, per-account mode display, query mode from the selected account, grouped totals
10. UI `/insights`: Paper/Live control on three pages, grouped home totals
11. Deploy tooling: `TRADING_MODE` removed, live variable wired for homelab staging, render assertions
12. Docs and durable suites (FR-9), operator note (FR-10)
