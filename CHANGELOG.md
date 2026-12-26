# Changelog

All production promotions from `main-dev` to `main` are recorded here.
Each entry corresponds to one `main-dev → main` PR merge.

## 2026-12-26

### Features
- live-paper-any-environment: Reverses the feature-147/321 rule that paper/live is derived from the deployment environment.
- ledger-go-port: Reimplement `xstockstrat-ledger` in Go, in place, with behavior identical to the Node.js service, to cut its resident memory (measured idle ~75 MiB → ~30 MiB class) and its homelab `mem_limit`.
- identity-go-port: Reimplement `xstockstrat-identity` in Go, in place, with behavior identical to the Node.js service (same gRPC contract, port, schema, config keys, JWT/bcrypt/token formats), to cut its resident memory (measured idle ~78 MiB → ~30 MiB class) and its homelab `mem_limit`.
- notify-go-port: Reimplement `xstockstrat-notify` in Go, in place, with behavior identical to the Node.js service, to cut its resident memory (measured idle ~77 MiB) and its homelab `mem_limit`.
- ingest-go-port: Reimplement `xstockstrat-ingest` in Go, in place, with behavior identical to the Python service apart from a closed lettered list of runtime-level differences, to cut its resident memory (measured idle 68 MiB, homelab cap 192m) to the Go sibling class.
- fix-go-otlp-debug-logs: The Go services exported DEBUG log records to Grafana Cloud although stdout drops them.
- fix-homelab-notify-identity: `deploy/homelab/compose.yml` gave notify no `IDENTITY_ENDPOINT`, so no alert without a target user was sent as Web Push on homelab.
- fix-ingest-running-chunk: After a restart, ingest resumed only PENDING and FAILED chunks: the chunk in flight was never fetched and the job still ended COMPLETED.
- fix-identity-audit-delivery: identity never delivered an audit event: the Node.js encoder refused each one, and the Go port kept that on purpose.
- fix-order-intent-outcomes: The outcome of an order, edit or cancel is saved, and a request that the broker refused, or an edit the order has moved on from, reaches the broker when it is sent again.
- fix-link-recovered-order: An order Alpaca accepted, but whose answer was lost, is linked to Alpaca's order: its fills are tracked, a cancel reaches Alpaca, and the account does not halt over its own order.
- fix-uncertain-cancel-status: A cancel the broker did not confirm no longer shows the order as canceled: the order keeps its real status and the cancel can be sent again.
- fix-fill-during-cancel: A canceled order is still read at the broker until the broker reports how it ended, so shares that filled before the cancel took effect are recorded and the account does not halt.

### Proto Changes
- analysis/v1/analysis.proto
- common/v1/common.proto
- config/v1/config.proto
- portfolio/v1/portfolio.proto
- trading/v1/trading.proto

### Summary
20 commits, 2 feature merges since last promotion.

---

## 2026-12-25

### Features
- eval-parity-opportunities: Precursor to 381 `pipeline-cutover`: the data stage snapshots each session's signals and watchlist bindings, a projection opportunity builder reads them, and two parity jobs compare the projection with legacy (opportunities at evaluation close against an in-process legacy compute; readiness next morning), producing the parity evidence 381's merge gate requires.
- indicators-warm-sandbox-pool: Cut `ExecuteFormula` latency on small instances by serving each formula from a pre-started, single-use sandbox child that has already imported numpy/pandas, and make a timed-out 385 legacy opportunity compute release its pooled connection cleanly.
- eval-parity-comparator-alignment: Stop the 385/369 parity comparators from reporting unexplained mismatches that are not behaviour differences: pairs whose two sides read different bars, and float noise below the comparison tolerance.
- ui-sveltekit-tenant-kit: Rewrite `xstockstrat-ui` from Next.js/React/shadcn to SvelteKit on the homelab tenant kit's design system (`@hom3lab/tenant-kit-ui`, `@hom3lab/tenant-kit-server`), porting the staging and production palettes to the kit's palette contract and adding a light theme.

### Proto Changes
- analysis/v1/analysis.proto

### Summary
12 commits, 3 feature merges since last promotion.

---

## 2026-12-02

### Features
- fix-config-ui-per-user: config-ui per-user view shows the "per-user config is self-service" paragraph to non-admins alongside "Admin only: read-only view"; the paragraph must render only when the viewer can edit.

### Summary
10 commits, 2 feature merges since last promotion.

---

## 2026-12-01

### Features
- fix-retired-surface-proto-cleanup: Residue of retired surfaces (the `trading_mode` axis, the server-side opportunity sparkline) and proto contract hygiene drift (stalled timeframe migration, orphaned common types, closed-set strings, a mislabelled `user_id`) still mislead agents copying patterns from code, docs and contracts.
- fix-ci-enforcement-gaps: Two CI gates are declared but not enforced: the Node leaves' 40% c8 line threshold (no `--check-coverage`) and ruff lint/format over `scripts/` Python (no CI job; 9 findings, 4 files unformatted).
- fix-ui-gating-gaps: Two xstockstrat-ui display gaps: the config-ui namespace editor shows Edit/Save to non-admins, and the watchlist "in queue" flag only sees the first loaded opportunity page.
- fix-agent-mcp-transport-fallthrough: With `MCP_TRANSPORT` unset or mistyped (e.g.
- metrics-host-provider-label: Make `host_provider` (`homelab` | `digitalocean` | `unknown`) a first-class label on every OTel metric series, so provider-scoped queries need no `target_info` join.
- fix-marketdata-doc-drift: Three marketdata doc/comment drifts: migration 001's `ohlcv.timeframe` comment lists the deprecated `1m`/`5m` set, `MarketDataHandler`'s comment still claims a Connect-RPC surface, and the CLAUDE.md `marketdata.fmp.enabled` row cites a drifted line number for `fundamentalsEnabled`.
- fix-edgar-fundamentals-have: The EDGAR derivation maps one tag per quantity (`NetIncomeLoss`, `StockholdersEquity`), so filers that report under `ProfitLoss`, equity-including-NCI, or the `ifrs-full` taxonomy get no `net_income` / `stockholders_equity` / `roe` (24 symbols in the feature 340 homelab audit).
- fix-live-loop-evaluates: The analysis live loop reads `analysis.strategies` with a raw `fetch`, so `definition_json` arrives as a JSONB string; `_row_to_strategy_definition` silently parses it into an empty definition.

### Proto Changes
- analysis/v1/analysis.proto
- common/v1/common.proto
- indicators/v1/indicators.proto
- marketdata/v1/marketdata.proto
- trading/v1/trading.proto

### Summary
15 commits, 1 feature merges since last promotion.

---

## 2026-11-30

### Features
- strategy-eval-projection: Evaluation jobs on the analysis job graph, one per symbol and closed daily bar, that evaluate every snapshotted user's active strategies in isolation, write one result row per strategy and send state transitions through an outbox with a dry-run dispatcher.
- fix-indicator-series-sector: `GetIndicatorSeries` (the strategy chart) computes every component with its stored params and never resolves feature-217 per-sector overrides, so the chart can disagree with what the backtest, readiness and (after feature 374) the live loop compute for the same symbol.
- fix-histogram-buckets-wrong: Six seconds-unit histograms across five services are exported on the OTel SDK default bucket boundaries, which are millisecond-scale, so their p50/p95 are interpolations inside one bucket.

### Proto Changes
- marketdata/v1/marketdata.proto

### Summary
6 commits, 2 feature merges since last promotion.

---

## 2026-11-30

### Features
- symbol-data-stage: A daily stage on the analysis job graph that snapshots the symbol universe after the close and runs one data job per symbol: a post-close fetch of the session's daily bar and of unconfirmed history from marketdata, filings refreshed on a schedule, retry passes after an outage, an automated vendor-finality check, and a durable coverage verdict and bar record per symbol that program feature 3 evaluates from.
- fix-analysis-virtual-time: The analysis test fixture `VirtualTime` starts on the real, fractional `loop.time()`, so the 5-second virtual steps accumulate float error and the feature-368 ensure test `test_a_pending_pass_advances_only_after_the_spacing` fails about 1 run in 4.

### Proto Changes
- marketdata/v1/marketdata.proto

### Summary
4 commits, 2 feature merges since last promotion.

---

## 2026-11-30

### Features
- authelia-sso: xstockstrat (prod and staging, web UI and MCP agent) can authenticate through the homelab's Authelia (OIDC) per deployment, while keeping its own password login for every user and its built-in OAuth server in `local`/`both`; `identity.users` and per-environment roles stay authoritative.
- pipeline-job-graph: A durable Postgres-backed job graph and worker runtime inside `xstockstrat-analysis`: idempotent keyed jobs, fenced leases, classified retries, park-and-wake dependencies and a dead-letter state.
- fix-sso-review-hardening: Five defense-in-depth fixes from the independent security review of feature 345 (PR #1637): UI middleware identity-header stripping, identity SSO RPCs refusing in `auth.mode` `local`, link transaction bound to the session's refresh-token hash, SSO cookie hygiene, agent JWKS `use` filter.
- fix-identity-role-enum: Identity maps the proto `Role` enum as numbers, but its grpc-js codec is ts-proto with `stringEnums=true`: every role it sends encodes as `-1` (agent SSO auth answers 503) and every role it receives is dropped (`SetUserRoles` wipes roles, `CreateUser` ignores them).
- fix-set-auth-mode-untyped-param: `manage-users.py set-auth-mode` fails on a real PostgreSQL with `IndeterminateDatatype` on `$4`, the untyped `environment` argument of `json_build_object` in its `pg_notify` payload; the break-glass `set-auth-mode local` fails the same way.

### Proto Changes
- identity/v1/identity.proto

### Summary
16 commits, 2 feature merges since last promotion.

---

## 2026-11-27

### Features
- fix-analysis-per-symbol-isolation: One failing symbol or candidate aborts a whole xstockstrat-analysis per-symbol fan-out (opportunities compute, `EvaluateReadiness`, readiness kick / materializer / opportunity heal), losing every healthy sibling's rows instead of degrading only the failing one.
- fix-fundsignal-scoring-correctness: The fundamentals signal producer and its consumers mis-score signals: absent metrics score as wire zeros on the formula path, a lone scored symbol is always `buy`, an explicit conviction 0.0 is read back as 0.5, and fabricated 0.5 signals stored before feature 246 stay active.
- fix-sandbox-result-contract: The indicators sandbox's result contract is unreliable: `exit_reason` is inferred from forgeable stderr substrings, `memory_used_bytes` is always 0, and a formula that never assigns `result` reports success with `{}`.
- fix-position-fold-correctness: The portfolio live position fold is wrong three ways: it re-applies the whole `order.filled` history on every restart (and double-applies across overlapping processes), it folds every sell as a buy, and it never sees bracket-leg exit fills because trading emits no ledger event for them.
- fix-read-path-owner-trust: Read and consume paths take ownership from somewhere other than the trusted `x-user-id` header (PLAT-11): trading `ListOrders`/`StreamOrderUpdates` and notify `ListAlerts` trust a body user id (empty = all users), and portfolio files identity-less events under placeholder owners that trading's `RegisterBrokerAccount` can produce.
- fix-system-identity-paths: Server-initiated and system-owned paths lose owner attribution: ingest's `mcp_client` poll loop writes `ingest.signal.ingested` ledger events with a NULL owner, and analysis's P&L snapshot `_compose` raises for a `system` owner instead of degrading.
- fix-mcp-deadline-budget: Deadline budgets are not enforced end to end: `extract_*` tools and `list_opportunities` can outrun the MCP client's 60 s timeout, and `SetConfig` bounds each timeout key independently so cross-hop ordering (PLAT-13) can be inverted by two individually valid writes.
- fix-alert-event-targeting: Per-account risk signals lose their owner: trading's per-account halt and reconciliation CRITICAL alerts carry no `TargetUserId` (owner gets no Web Push after feature 242), and portfolio records concentration breaches as `portfolio.risk.drawdown_breach` ledger events with no user/account/symbol attribution.
- fix-notify-stream-contract: notify's `StreamAlerts` fan-out has two contract gaps: the subscriber severity filter is typed `number[]` while string enums arrive at runtime (tested only with numbers), and `call.write()` backpressure is ignored, so a stalled client buffers every alert in notify's memory without bound.
- fix-marketdata-miss-path-noise: Repeated WARN noise masks real failures: cancel-caused WARN sites feature 290 left in marketdata and portfolio, and `GetBars` live-refetching (plus a WARN) on every call for symbols that have no stored bars and return none.
- fix-migration-tooling-safety: Migration tooling has two unguarded hazards: `db-migrate.sh` dirty-state recovery (`force 0` + `up`) replays non-idempotent up-files below the feature-225 contract floor, and a late-merging lower-numbered migration is silently skipped by golang-migrate on persistent databases with no CI ordering gate.
- fix-auth-trust-hardening: Three auth edges trust input they should verify: config's `SetConfig` internal-caller grant trusts the `x-internal-caller` header with no mTLS peer SAN, identity's `RevokeToken` acts on an unverified JWT decode, and the agent's OAuth DCR fails open (registration enabled, empty redirect allowlist) when config stalls.
- fix-trading-config-plumbing: Four xstockstrat-trading config/persistence plumbing gaps: IBKR ignores `trading.broker.timeout_ms`, int-documented keys are read with `GetFloat` (silently zeroed), `requires_approval` is always persisted `false`, and `trading.broker.paper` has an environment-derived default no catalog seed can express.
- fix-orphaned-code: Ten orphaned modules, scripts, dependencies and code paths across nine services were reported as having no runtime caller; one (portfolio `r.pool` stragglers) nil-panics under pgxmock and blocks unit testing.
- fix-analysis-evidence-dry: Two analysis single-source-of-truth gaps: the evidence-eligibility fingerprint ignores the content of referenced custom formulas (stale evidence keeps feeding the grade), and the boot entry-backfill re-types the live-enabled gate SQL instead of using `LIVE_ENABLED_PREDICATE_SQL`.
- fix-agent-bearer-secret-orphan: A signal-source bearer token is written as a per-user encrypted config secret before the ingest register call; when that call fails, nothing deletes the secret, so every failed retry leaves another unreferenced `mcp_credential.<uuid>` ciphertext row (agent `manage_signal_source` / `instantiate_template`, and the config-ui hook).
- fix-gapsonly-backfill-is: GAPS_ONLY backfill derives gaps only from a symbol's earliest/latest bar, so an interior hole (e.g.
- fix-a-filtered-listopportunities: A ListOpportunities read whose filters match no rows takes the no-rows branch and kicks a full background recompute even though the user's queue holds unexpired rows.
- opportunity-live-only-rotation: Replace the opportunity compute's live-only truncation (only the top `opportunity.max_live_only_symbols_per_compute` non-held signal symbols get live-strategy rows) with a rotation across compute passes, so every live-covered signal symbol gets its strategy rows within a bounded number of passes while per-compute cost stays capped.

### Proto Changes
- common/v1/common.proto
- ingest/v1/ingest.proto
- notify/v1/notify.proto
- trading/v1/trading.proto

### Summary
27 commits, 1 feature merges since last promotion.

---

## 2026-11-25

### Summary
3 commits, 1 feature merges since last promotion.

---

## 2026-11-23

### Summary
4 commits, 2 feature merges since last promotion.

---

## 2026-11-23

### Features
- fix-grpc-status-mapping: Two Go services collapse distinct error classes into gRPC `INTERNAL`: marketdata's `toGRPCError` maps only six connect codes (and several RPCs return raw errors), and portfolio's `CreateWatchlist` reports a duplicate-name unique violation as `INTERNAL` instead of `ALREADY_EXISTS`.
- fix-telemetry-startup-log: The Node and Python telemetry startup log prints the raw `OTEL_EXPORTER_OTLP_ENDPOINT` env var (`→ undefined` / `endpoint: None` when unset) while the SDK actually exports to its default; the UI env docs also omit that the var is required when `OTEL_ENABLED=true`.
- fix-mcp-tools-page: `/accounts/mcp-tools` is empty on homelab because the UI BFF fetches the agent's tool catalog through the public URL.

### Proto Changes
- agent/v1/agent.proto

### Summary
17 commits, 2 feature merges since last promotion.

---

## 2026-11-18

### Features
- fix-analysis-held-position-drains: Harden the two analysis consumers that page portfolio `ListPositions` (`live_loop._drain_held`, `servicer._drain_held_symbols`): reject a repeated token, make a page-cap hit visible, and stop returning a partial or duplicated held set as success.
- fix-trading-reconcile-reads: `reconcileTick` reads one 500-row `ListPositions` page per broker account and drops the token; a held symbol past row 500 reads as platform qty 0 and can raise a false quantity-discrepancy finding that halts the account.

### Summary
5 commits, 2 feature merges since last promotion.

---

## 2026-11-17

### Features
- delisted-symbol-handling: Detect a watchlist symbol that stops being servable after it was added (delisted, acquired, moved to OTC), remove it from system-managed "Signals" watchlists and mark it on user watchlists, stop watchlist-driven work from requesting it, and make backfill jobs report it as `skipped` with a per-symbol reason instead of ending `PARTIAL`.
- mediated-source-extraction-instructions: A mediated signal source's extraction logic is prose an LLM agent follows, so it gets a first-class `extraction_instructions` field, and the dead `extractor_module` (`app.extractors.noop`) stops being shown or asked for on `mediated_*` sources — the value a consuming agent reads as "no work to do".

### Proto Changes
- common/v1/common.proto
- ingest/v1/ingest.proto
- marketdata/v1/marketdata.proto
- portfolio/v1/portfolio.proto

### Summary
6 commits, 2 feature merges since last promotion.

---

## 2026-11-17

### Features
- fix-symbol-page-alerts-ui: Four trader-segment display defects: the Fundamentals card overflows at mobile width, a strategy-less opportunity chip is labelled with the ticker, the header Alerts drawer never shows stored unread alerts, and a checked switch renders unchecked.
- fix-fundamentals-roe-unit: Staging serves `roe ≈ 3.66` for LYFT (rendered `+366.34%`) because the EDGAR quarterly ROE divides a genuine TTM net income (2,809,866,000) by a comparative-column equity (767,016,000, dated 2024-12-31) instead of the `Q3-2026` quarter-end equity (2,980,873,000); the corrected LYFT value is `0.942632`.
- fix-indicator-pane-warmup: On the symbol page indicator chart, a 200-period average over a ~190-bar window renders one dot because the series is computed without a warm-up prefix.
- chart-series-palette: Give indicator chart series distinguishable colors: a dedicated 12-color categorical series palette in both themes, assigned uniquely across the whole chart, with matching legend swatches.
- backtest-inline-backfill: Let a user fix an insufficient-data backtest in place: an inline action on the symbol page Backtests card backfills from the start of the missing range through the end of the backtest window (missing bars only), shows progress, then offers a re-run.
- alert-detail-page: A dedicated, linkable page per alert showing everything the alert carries, reachable from the Notifications list, the header drawer and push notifications — plus readable backfill-failure alert text.
- alpaca-adaptive-rate-limit: Make outbound Alpaca REST calls adapt to the vendor's own rate-limit signals (`X-RateLimit-*` response headers and HTTP 429) instead of relying only on a static requests-per-second guess.
- fix-edgar-historical-fundamentals: EDGAR historical fundamentals rows are keyed by the filing's `fy`/`fp` pair, which filers repeat across years, so two fiscal periods a year apart can share one row: it carries the earlier filing's date and the later period's values (look-ahead for point-in-time reads), and one period is missing.
- fix-replace-tif-before-intent: `ReplaceOrder` claims its dedup intent and marks the order PENDING before it validates the requested time-in-force, so a TIF the broker does not allow strands a PENDING intent for a request that never reached the broker.
- fix-row-menu-stays-open: A row action that asks for confirmation (cancel an order, resume an account, and every other `confirm` action on the shared row menu) leaves the row's three-dots menu open and modal after the dialog is confirmed or cancelled, so the user's next click only closes the menu.
- ensure-signals-watchlist-on-read: The per-user system-managed "Signals" watchlist (feature 127) exists only after an agent `ingest_signal(direction="watchlist")` side effect, so users who never ingested one (Homelab staging) have none.
- fix-listpositions-nextpagetoken-skips: `PortfolioRepo.ListPositions` returns the look-ahead row's symbol as `next_page_token` (boundary row skipped) and keysets on `symbol` alone although the table is unique on (user_id, symbol, trading_mode, account_id), so multi-account symbols lose rows across page boundaries.
- fix-listwatchlists-page-token: `ListWatchlists` returns the look-ahead row's id as `next_page_token`, and the exclusive keyset filter then skips that row, so every page boundary silently drops one watchlist.

### Proto Changes
- analysis/v1/analysis.proto
- marketdata/v1/marketdata.proto
- notify/v1/notify.proto

### Summary
79 commits, 6 feature merges since last promotion.

---

## 2026-11-15

### Features
- notify-commsgun-channel: Adds the homelab `commsgun` email hub (tailnet-only, Resend-backed) as a second email provider for `xstockstrat-notify`'s external fanout, beside SendGrid.
- fix-commsgun-email-channel: Five feature-338 commsgun email defects in xstockstrat-notify: no `https:` check on `commsgun.enqueue_url`, unsanitised subjects (commsgun 422 `invalid_subject`), no standing key incident in pinned `commsgun` mode, 408 treated as permanent, three CLAUDE.md lines that say all email needs SendGrid, and (found in review) uncapped email text against commsgun's 256 KiB request limit.

### Summary
8 commits, 3 feature merges since last promotion.

---

## 2026-11-13

### Features
- seed-curated-templates: Seed the template catalog (feature 224) with 9 formula, 14 strategy and 4 signal-source templates taken from the operator's staging instances, make system templates read-only through `ManageTemplate` (with a config-ui "System" badge), seed the `fundamentals_macd_blend` strategy for `admin@localhost` and the system `fundamentals` source, and prove template-vs-staging parity from an operator-run export.

### Proto Changes
- common/v1/common.proto

### Summary
3 commits, 2 feature merges since last promotion.

---

## 2026-11-12

### Features
- webhook-fanout-callback: `trigger_backfill` accepts an optional `callback_url`; when the job reaches a terminal state, ingest hands the event to a new durable `NotifyService.FanoutWebhook` RPC and notify delivers it at-least-once over HTTPS to an allowlisted origin.

### Proto Changes
- ingest/v1/ingest.proto
- notify/v1/notify.proto

### Summary
6 commits, 1 feature merges since last promotion.

---

## 2026-11-11

### Features
- ui-env-themed-bundles: Build `xstockstrat-ui` as separate, environment-specific bundles selected by a build-time `UI_THEME` argument: staging keeps the Nocturne palette, production gets a new theme.

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-11-11

### Summary
11 commits, 0 feature merges since last promotion.

---

## 2026-11-10

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-11-10

### Features
- config-keys-alias-removal: Removes the transitional compatibility that 295 and 296 left behind once feature 304 has launched: the legacy spelling alias, the `SetConfig` write-time spelling tolerance, the trading poller canonicalisation exception and its WARN, the agent `get_config` alias filter, and the gate's alt/`form-mismatch` path.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-11-10

### Features
- fix-sandbox-memory-cap: On the DigitalOcean runtime, the indicators formula sandbox's memory cap (`RLIMIT_DATA` = baseline + headroom) is not enforced.
- batch-execute-token-reduction: Cut the token and context cost of `/sdd-batch-execute` subagents.
- fix-agent-mcp-tools: Every xstockstrat-agent MCP tool raises `RuntimeError`/`ValueError`/`PermissionError` for anticipated backend refusals; the `mcp` SDK treats those as crashes and returns only `Error executing tool <name>`, so callers never see the gRPC code or message (first seen on `set_config` `FAILED_PRECONDITION`).
- config-keys-relative-consumers: Slice B of the config-key canonicalisation: rewrites every consumer's config reads from the namespace-prefixed spelling to the namespace-relative key, drains the `prefixed-read` baseline that feature 296 generates to empty, rewrites the 11 service banners and key tables, and closes out the gate and documents (caveat removal, kind removal, wider doc scan).
- config-dead-rows-prune: Deletes the operator-signed dead config rows — `analysis/opportunity.sparkline_bars` and `marketdata/alpaca.paper`, each in staging and production (4 tuples, 2 keys) — only when a small pure evidence evaluator finds zero reads in either spelling over a full staging release and every subscriber logged read coverage, with snapshot, audit and a reversible down.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-11-09

### Features
- batch-execute-token-reduction: Cut the token and context cost of `/sdd-batch-execute` subagents.
- fix-agent-mcp-tools: Every xstockstrat-agent MCP tool raises `RuntimeError`/`ValueError`/`PermissionError` for anticipated backend refusals; the `mcp` SDK treats those as crashes and returns only `Error executing tool <name>`, so callers never see the gRPC code or message (first seen on `set_config` `FAILED_PRECONDITION`).
- config-keys-relative-consumers: Slice B of the config-key canonicalisation: rewrites every consumer's config reads from the namespace-prefixed spelling to the namespace-relative key, drains the `prefixed-read` baseline that feature 296 generates to empty, rewrites the 11 service banners and key tables, and closes out the gate and documents (caveat removal, kind removal, wider doc scan).

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-11-08

### Features
- fix-config-keys-contract: This is the **contract PR** of the config-key canonicalisation (the contract half of 295, split four ways at design approval).

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-11-07

### Features
- fix-analysis-admin-formula-refusal: Analysis folds indicators' deliberate PERMISSION_DENIED (admin may not execute another user's formula) into a data-unavailable row in `_compute_opportunities` and lets it escape as ERROR in `EvaluateReadiness`; feature 275 fixed only the backtest path.
- fix-ctx-cancel-warn-flood: On a canceled context portfolio's `ConsumePositionSyncs` and marketdata's `GetBars` cache-insert path keep iterating and log one WARN per item (3.3k + 557 lines in 7 days).
- fix-marketdata-dead-symbol-ingest: The always-on bar ingester re-requests the same ~6 symbols (AXIA, EVTV, LRHC, LXP, PSKY, RAMP) that never return bars, warning every 5-minute cycle (1,173 lines in 7 days).
- fix-analysis-live-loop-budget-seed: `analysis.engine.max_strategies_per_cycle` is read by the live loop but never registered or seeded, so it only exists where an operator ran `SetConfig create_key=true` (staging, 2026-11-04, value 200); and a fleet permanently above the budget WARNs on every cycle.
- signal-map-instrumentation: Implements the whole signal-map survey as one effort: 26 instrumentation gaps (SEV-2 first), 7 noisy-signal demotions and 5 feature gauges across all 12 services, so failures on money, auth and data-integrity paths show up as bounded counters, gauges and logs instead of an OK RPC status.
- fix-config-keys-drift: Config keys drift from their readers, about 60 read keys have no DB seed row, and several values do not update until restart (the agent has no watcher, readers cache values at startup, and a watcher can stall silently).
- flatten-homelab-app-env: Replace the nested `homelab.app_env` map in the SOPS deploy secrets (feature 286) with three flat, required `homelab` keys (`DB_PASSWORD`, `APP_URL`, `SEED_USER_ID`) in the `KEYS` table, the same pattern `common` and `digitalocean` already use; drop the legacy `APP_ENV` blob fallback.

### Proto Changes
- analysis/v1/analysis.proto

### Summary
10 commits, 0 feature merges since last promotion.

---

## 2026-11-06

### Features
- filter-otc-symbols: Keep over-the-counter (OTC) symbols out of the bar-ingestion warm set and out of watchlists, so symbols the configured Alpaca feed cannot serve stop generating failing `GetBars` calls, repeated live fetches and no-bars warnings.

### Proto Changes
- common/v1/common.proto
- marketdata/v1/marketdata.proto
- portfolio/v1/portfolio.proto

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-11-05

### Features
- fix-sandbox-seed-keys: Config migrations 001/002 seed the indicators sandbox keys bare (`sandbox.*`) while the watcher reads `indicators.sandbox.*` (CONFIG-9), so the seeded limits never apply and every environment runs on code defaults.
- signal-watchlist-expiry-pruning: Signals carry a `valid_until` expiry, but the entries that feature 127 auto-added to the per-user system-managed signal watchlist (`source = SIGNAL`) are never removed once the backing signal expires (**confirmed by recon**; an entry also has no link to its signals).

### Proto Changes
- portfolio/v1/portfolio.proto

### Summary
14 commits, 0 feature merges since last promotion.

---

## 2026-11-04

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-11-04

### Features
- block-fundamentals-strategy-on-etf: Add a guardrail so a strategy that requires fundamentals (a `fundamental` operand — the seeded `fscore` custom formula or any component declaring `fundamental_inputs`) is refused or skipped with an explicit, auditable reason when run against an ETF, instead of silently producing empty/misleading results.

### Summary
25 commits, 0 feature merges since last promotion.

---

## 2026-11-04

### Features
- fix-app-specs-omit: A production app created by `prod-up` is not attached to the managed cluster's VPC and is not a cluster trusted source, so the PRE_DEPLOY `db-migrator` times out.
- fix-deploy-wait-loop: The "Wait for deployment" step in `deploy.yml` times out (red run) when a newer push supersedes its DO deployment, because `SUPERSEDED` is not a terminal phase in the loop and no concurrency group serialises deploys to one app.

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-11-04

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-11-04

### Features
- fix-etf-flag-fill: The background ETF-flag fill in xstockstrat-marketdata never labels SCHD on staging, so feature 215's `fundamentals_gap` stays `FUNDAMENTALS_GAP_UNSPECIFIED`.
- fix-marketdata-fundamentals-cache: Five marketdata defects in the fundamentals path:
- fix-backtest-silent-symbol-skip: `RunBacktest` drops a symbol that fails with a `grpc.RpcError` or an unexpected exception without a diagnostics row, warning or gate counter, so a run in which no symbol was evaluated reports `BACKTEST_STATUS_OK` with empty diagnostics and is scored and persisted as a success.
- enforce-config-key-wiring: A deterministic check, wired into the execution/validation loop and CI, that proves every config key a feature seeds is read by code under the exact stored key (and every key code reads is seeded), so a config key can no longer ship as a silent no-op.
- expose-score-strategy-mcp: The `ScoreStrategy` RPC (manual headline-grade refresh) and its provenance fields (`evidence_symbols`, `evidence_days`, `provisional`) have no MCP tool, so an agent or operator cannot trigger or verify a grade recompute.
- legacy-authors-confirm-resolve: Let `python -m app.maintenance.legacy_authors_ops confirm` resolve `unmappable` and `ambiguous` plan rows (via `--map LEGACY=USER_ID` flags and an interactive picker) so the feature-276 repair no longer needs a hand-edit of `plan.json` in an ephemeral DO console.
- sops-secrets-migration: Move deploy-time secrets (DigitalOcean App Platform runtime secrets and homelab deploy secrets) out of GitHub secrets / 1Password into per-environment SOPS (age) files committed to the repo.

### Proto Changes
- analysis/v1/analysis.proto

### Summary
25 commits, 0 feature merges since last promotion.

---

## 2026-10-31

### Features
- fix-ibkr-request-signing: `IBKRClient.signRequest` signs plain OAuth 1.0a: query params are excluded from the base string, the HMAC key is `&` + access-token secret instead of a Live Session Token, and the header has no `realm`.
- fix-otel-metrics-logs-gap: No service exports OTel metrics or logs (traces only, per feature 226), yet the provisioned Grafana alerts and dashboards query `rpc_server_duration_milliseconds`, which nothing produces, and `docs/setup/grafana-cloud.md` claims traces, metrics and logs.
- fix-getpnl-source-service: `PortfolioService.GetPnL` queries ledger fills with `SourceService: "trading"`, but trading stamps `"xstockstrat-trading"` and the ledger filters by exact match, so `realized_pnl` is always 0 with no error.
- fix-offline-book-consistency: The offline-account books from feature 240 drift or misreport P&L in four ways:
- fix-ledger-query-pagination: Ledger `QueryEvents` emits `nextPageToken` but never reads `pageToken` (D-13).
- fix-analysis-backtest-bounds: `_fetch_bars_paged` silently returns only the first page when marketdata re-serves a page, against its own documented contract, so backtests run on a truncated window.
- otel-metrics-logs-export: Every xstockstrat runtime exports OTel metrics (including a gRPC server-duration histogram) and logs over OTLP/HTTP next to its existing traces.

### Proto Changes
- portfolio/v1/portfolio.proto
- trading/v1/trading.proto

### Summary
16 commits, 0 feature merges since last promotion.

---

## 2026-10-30

### Features
- fix-config-audit-author-spoof: `SetConfig` authorizes on the verified `x-user-id` / `x-access-scope` but records the caller-supplied free-text `author` as `updated_by` / `config_audit.changed_by`, so any admin (or a user on their own per-user row) can attribute a write to someone else.
- fix-push-untargeted-broadcast: An alert emitted with an empty `target_user_id` is Web-Pushed to every row of `notify.push_subscriptions`, so per-user content (portfolio risk breaches, owner-scoped strategy triggers) reaches every user's devices.
- fix-python-config-stored-zero: The Python `ConfigWatcher.get_int` / `get_str` / `get_float` return `v.<x>_val or default` in analysis, indicators and ingest, so an operator-stored `0`, `0.0` or `""` resolves to the coded default (e.g.
- fix-screener-symbol-isolation: `ScreenerEngine.screen()` fans out `_eval_symbol` via `asyncio.gather` with no per-symbol isolation, so one symbol raising a non-`grpc.RpcError` exception fails the whole `ScreenSymbols` RPC as gRPC UNKNOWN.
- fix-fundsignal-neutral-score: The fundamentals signal producer's `_builtin_score` returns a fabricated 0.5 for a symbol with no usable metric, which then enters the cross-sectional quantile and is emitted to ingest as a real signal.
- fix-agent-getconfig-deadline: The agent's `client.get_config_value` calls `GetConfig` with no gRPC deadline.
- fix-ledger-trimmed-notify-payload: Live `StreamEvents` forwards the trigger's trimmed NOTIFY stub (no `payload`, no `occurred_at`) for events whose `row_to_json` exceeds 7000 chars, so live consumers (analysis, portfolio) process an empty payload and an Invalid `occurredAt`, then advance their cursor past the event.
- fix-identity-ledger-test-suites: The identity and ledger unit suites run `node --experimental-strip-types` over `src/`, lazy-import a `../grpc/<impl>.js` that does not exist, and early-return when the import fails.
- fix-marketdata-secret-exposure: FMP/Finnhub transport errors wrap a `*url.Error` whose message carries the vendor API key (D-39).
- fix-config-stream-resilience: Config's LISTEN client has no error/end handling or reconnect (silent platform-wide config freeze), config `getConfig`/`setConfig` and ledger `appendEvent` await the DB outside `try` (hung RPCs), and `WatchConfig` registration and broadcast drop or never register subscribers on error without ending their call (stale streams that never reconnect).
- fix-python-loop-supervision: Analysis background loops die for good on one exception in their schedule bookkeeping, and their tasks are unretained.
- fix-fundsignal-emit-accounting: The fundamentals producer claims the day's `fundsignal_emitted` row before emitting, so a failed `IngestSignal` blocks that symbol for the rest of the day and is still counted as emitted.
- fix-ingest-poller-backfill: The ingest `mcp_client` poller drops a whole batch on one bad item, stalls every source on a hung `GetSecret` (no deadline), and ingests nothing when the result's first list key is not the signal list.
- fix-analysis-owner-scope: The analysis boot entry-backfill calls trading `ListOrders` with no owner, so one owner's live entry state can be seeded from another owner's orders.
- fix-edge-owner-scope: The trader BFF forwards any non-copilot (or empty) stream key to a ledger `QueryEvents` that has no owner filter, and the agent's `get_config` / `list_config_keys` pass a caller-chosen `user_id` that config trusts over the verified `x-user-id`; either lets a signed-in user read another user's data.
- fix-portfolio-snapshot-surface: `StreamPortfolioUpdates` fans every user's snapshot out to every subscriber, and the gRPC path accepts a subscriber with no user id.
- fix-identity-auth-code-race: `ExchangeAuthCode` checks `consumed_at` in JS after an unlocked SELECT and then consumes with an unconditional UPDATE, so concurrent exchanges of one code each mint a grant; the residual first-party mint/refresh-issue duplication (D-21) is folded in so the fix covers one shared path.
- fix-db-tls-fail-closed: Four Node services and the UI audit route set `rejectUnauthorized: !!caCert`, so a missing `DATABASE_CA_CERT` silently downgrades to unverified TLS; the UI component has no `DATABASE_CA_CERT` in either `.do` spec, so its audit route already connects unverified in both deployed environments.
- fix-trading-order-state-audit: Trading discards the error from four `UpsertOrder` writes on timeout/reject/cancel/replace paths and all results from three reactive `ReclaimOrphanIntent` calls, so order-state loss is never logged and reactive intent reclaims leave no `order_intent.reclaimed_unknown` audit event.
- fix-indicators-formula-correctness: The formula sandbox reports `success=True, output={}` when a formula exits via `SystemExit` or emits an unparseable output line (D-10); `ATR`/`VWAP` compute close-only approximations under the real indicators' names (D-18); and `UpdateFormula`/`DeleteFormula` act on pending-hidden saga copies (D-54).
- fix-template-update-metadata: `ManageTemplate` UPDATE on formula (indicators) and strategy (analysis) templates bumps `version` but never writes `name`/`description`, so an admin rename silently does nothing; ingest writes them.
- fix-ui-trader-feedback: Trader/insights UI feedback defects: a silently dropped order stream masks fresher polled statuses (D-11); orders are tagged PAPER while the environment is unknown (D-17); symbol-page backtests omit `strategyId` and earn no evidence (D-45); and three user actions fail with no visible error (D-64).
- fix-ui-transport-hardening: The UI's server-side gRPC transport has no default deadline, so a hung backend (notably identity during middleware `refreshSession`) hangs requests (D-37); the middleware matcher exempts only non-existent root-level health paths, so the eight segment health routes require auth (D-38).
- fix-agent-client-deadlines: Of the agent's 71 unary backend RPCs in `client.py`, only `ListOpportunities` has a deadline (and `get_config_value` is being fixed by feature 247); every other call hangs an MCP tool indefinitely when a backend stalls.
- fix-legacy-formula-authors: Six staging formulas store the legacy username `davcs86` as `author` instead of the owner's user id, so the owner cannot list, read or execute them and any strategy using them fails evaluation.

### Proto Changes
- analysis/v1/analysis.proto
- config/v1/config.proto
- identity/v1/identity.proto
- ledger/v1/ledger.proto

### Summary
36 commits, 0 feature merges since last promotion.

---

## 2026-10-27

### Features
- homelab-compose-deploy: Deploy xstockstrat to the homelab VMs (staging and production) through homelab-edge's tailnet and forced-command app-deploy gate, in parallel with the DigitalOcean deploys, with a digest-pinned Compose stack and a gRPC health service on the Go services so the gate's health-gated rollback covers every service.

### Summary
33 commits, 0 feature merges since last promotion.

---

## 2026-10-22

### Features
- fix-edgar-companyfacts-decode: The EDGAR companyfacts decode fails for filers whose `cik` SEC serves as a zero-padded string (CRCL, ELWT, PSKY, RDDT), so their fundamentals history is never stored and every snapshot read falls back to the vendor.

### Summary
26 commits, 3 feature merges since last promotion.

---

## 2026-10-20

### Features
- offline-account-full-pnl: Offline (`BROKER_TYPE_OFFLINE`, manually recorded) accounts show only Equity and a since-snapshot realized P&L.

### Proto Changes
- marketdata/v1/marketdata.proto
- portfolio/v1/portfolio.proto
- trading/v1/trading.proto

### DB Migrations
- xstockstrat-portfolio: 017_offline_realized_lifetime_fees.up.sql
- xstockstrat-trading: 011_offline_fees_snapshot_headers.up.sql

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-10-19

### Features
- fix-otel-trace-export: No service exports traces to Grafana Cloud: Go/Python/Node exporters use gRPC with explicit endpoint options against an OTLP/HTTP-only gateway URL, and the UI's instrumentation hook is never registered.
- fix-opportunities-read-hangs: The Decide-queue read (`ListOpportunities`, via the agent's `list_opportunities` tool and the UI) hangs past client timeouts with no log line.
- fix-indicators-sandbox-matrix: The indicators formula sandbox runs within a few MiB of its 128 MiB `RLIMIT_DATA` cap, so an 800×800 numpy matmul passes or fails depending on the host (4 of 6 CI runs on identical code failed).
- fix-book-portfolio-page: Book → Portfolio stays on "Loading portfolio…" forever.

### Proto Changes
- analysis/v1/analysis.proto
- marketdata/v1/marketdata.proto

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-10-14

### Features
- proto-deprecated-field-removal-program: `grep -rn 'deprecated = true' packages/proto/*/v1/*.proto` returns **33** fields across 8 of the 11 protos.
- private-by-default-enforce-contract: Release N+1 of feature 224 (`private-by-default-templates`).

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-10-07

### Features
- sector-classification-strategy-params: Introduce a point-in-time (Type-2 SCD) GICS-sector classification store in `xstockstrat-marketdata`, sourced from a centralized rate-limited FMP gateway, and let a strategy carry per-sector formula parameter overrides that `xstockstrat-analysis` resolves as-of each evaluated bar during scoring and backtesting.
- fix-trader-position-fundamentals: The trader position page's Fundamentals card stays on "Loading fundamentals…" forever when `GetFundamentals` stalls, because neither the trader BFF nor the browser transport sets a deadline; the card's existing error branch is never reached.
- fix-opportunity-composite-score: The opportunity composite score is coloured with the strategy-grade `scoreColor` thresholds, so its neutral point (0.500) renders red and its reachable range almost never renders green; replace it with centred diverging bands calibrated to the composite's own scale.
- fix-edgar-quarterly-roe: EDGAR quarterly periods carry a single-quarter ROE (≈¼ of the annual figure) while P/E on the same row is TTM, depressing every quarterly-derived fundamentals score — live and in point-in-time backtests — and flipping AXP-class names below the `fundamentals_macd_blend` entry gate.
- fix-stored-edgar-periods: Stored EDGAR historical periods (and the snapshot projected from them) still carry the pre-feature-211 total-liabilities D/E (AXP ≈ 8.8) instead of the launched financial-debt D/E (AXP ≈ 1.73, 211 `@AC-3`); existing rows were apparently never re-derived after 211 shipped.

### Proto Changes
- analysis/v1/analysis.proto
- common/v1/common.proto
- marketdata/v1/marketdata.proto

### Summary
32 commits, 7 feature merges since last promotion.

---

## 2026-10-06

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-10-03

### Features
- fix-setupenv-unbootable-env: `scripts/setup-env.sh` writes a `.env` that `docker compose` rejects: it never generates the two required encryption keys, and it still writes variables removed by feature 147.
- config-ui-usability: Usability pass over the `/config-ui` namespace editor: a namespace dropdown above the keys table replaces the landing card grid, each row shows a clamped description and its last-updated timestamp (new `ConfigKeyMeta.updated_at`), and inline editing stops stealing focus back to the value input.

### Proto Changes
- config/v1/config.proto

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-10-01

### Features
- extract-tool-ssrf-hardening: Harden the `xstockstrat-agent` MCP `extract_website_content` / `extract_email_content` tools against server-side request forgery: they currently fetch caller-supplied URLs and follow redirects with no egress policy, so a prompt-injected agent session can reach cloud metadata, loopback, and internal gRPC/admin surfaces on the private network.
- indicators-sandbox-os-isolation: Replace the indicators formula sandbox's in-process builtins/import **blocklist** (escapable via the `().__class__.__base__.__subclasses__()` reflection chain — no AST allowlist) with **OS-level isolation**: evaluate untrusted formula code in a locked-down child (no network namespace, no filesystem write beyond scratch, dropped Linux capabilities, RLIMIT CPU/memory/wall-clock caps) so a sandbox escape yields no code execution against the service's credentials, network, or peers.
- inter-service-mtls: All inter-service gRPC is plaintext h2c (Go `insecure.NewCredentials`, and the Python/Node equivalents) with no transport authentication, so the platform's trust in the propagated `x-user-id` / `x-access-scope` / `x-trace-id` headers rests on **network privacy alone** — any workload that reaches a backend port can forge them.
- remove-agent-postgres-mcp: Remove **all** postgres-mcp from the platform: delete the nine `db_*` tools and the `postgres-mcp` co-process from `xstockstrat-agent`, drop its `xstockstrat_agent` DB connection and connection-pool budget row, and remove the `postgres-mcp` dependency — **with no replacement SQL-over-MCP surface**.
- fix-historical-fundamentals-price-join: Backfilling a symbol's point-in-time fundamentals before its daily OHLCV bars exist leaves every price-derived metric (`price`, `market_cap`, `pe_ratio`, `pb_ratio`, `dividend_yield`) permanently `missing`, because the historical-fundamentals write is insert-only (`ON CONFLICT DO NOTHING`) and the price-join is a one-shot at insert time — so a re-backfill (even `overwrite=true`) never re-derives it.

### Summary
8 commits, 0 feature merges since last promotion.

---

## 2026-09-27

### Features
- screener-preset-criteria: Add a preset selector to the Screener page that lets the trader load a predefined multi-criterion configuration with one click instead of manually composing each row.
- edgar-fundamentals-enrichment: Make EDGAR the single, PIT-faithful source of fundamentals for both backtest and live/snapshot evaluation — fixing the hardcoded-currency bug, computing financial-debt D/E and market-derived P/B from the filing itself, adding a point-in-time dividend feed, and disabling the FMP/Finnhub fundamentals providers by config — so a symbol's backtest score and live score stop diverging.
- fix-copilotrail-duplicate-rpc: On `/insights/opportunities` two `ListOpportunities` RPCs fire because `CopilotRail`'s `useOpportunities(0)` defaults `sort=UNSPECIFIED` while the page uses `sort=CONVICTION`, so their React-Query keys differ and the intended page-1 cache share never happens.

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-09-26

### Summary
7 commits, 1 feature merges since last promotion.

---

## 2026-09-25

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-09-25

### Features
- fix-reconciliation-false-halt: The broker-state reconciliation poller (`xstockstrat-trading` feature 102) auto-halts an account on a position-side `quantity_discrepancy` when `xstockstrat-portfolio.ListPositions` reads 0 for a symbol the broker actually holds from the platform's own filled order — a false halt.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-09-24

### Features
- alert-read-unread-persistence: Turn `xstockstrat-notify` alerts into a durable per-user notification inbox by adding a per-user **read/unread** state (distinct from the existing `acknowledged` ack), so each user tracks which alerts they have seen — including their own read state on broadcast alerts.
- backfilled-data-queryable: Expose the platform's existing backfilled OHLCV bars and fundamentals data through a dedicated UI data-explorer page in the insights segment and new MCP agent tools, so users can query and analyze historical market data independently without having to run strategies or backtests.
- formula-fundamental-inputs-authoring: Expose the fundamentals-formula capability (feature 201's `fundamental_inputs` / `FundamentalMetric`) to formula **authoring** on both the MCP and the UI: let an author declare a formula's fundamental inputs, see the declared inputs on read, discover the available fundamental-metric catalog, and test a fundamentals-scoring formula with real (symbol-prefilled, editable) fundamentals values — via the agent formula tools and the `/insights` FormulaEditor.

### Proto Changes
- indicators/v1/indicators.proto
- marketdata/v1/marketdata.proto
- notify/v1/notify.proto

### Summary
4 commits, 0 feature merges since last promotion.

---

## 2026-09-24

### Features
- fix-blend-queue-fundamentals-universe: Feature 168's fundamentals-universe restriction lived in exactly one place — `live_loop._run_cycle`'s inline blend branch.
- fix-strategy-signal-params-dead-keys: `StrategyDefinition.signal_params` carries four dead feature-097 blend keys (`signal_sources`, `signal_weight`, `technical_weight`, `min_conviction`) that no consumer of a `StrategyDefinition` reads (only `symbols`/`target`/`stop` are load-bearing).
- fix-strategy-detail-definition-render: `/insights/strategies/[id]` fetched the strategy definition (`useGetStrategy`) but never rendered it: no components, no `entry_rule`, no `exit_rule` anywhere on the page — so a user could conclude a strategy "has no entry or exit rules" when both are stored and correct.
- mcp-list-correlation-prompts: Teach an AI MCP client how to use and correlate data across `list_accounts`, `get_positions`, `get_positions_by_account_id`, `list_opportunities`, and `list_strategies` — via enriched tool docstrings **and** a new MCP `prompts/list` + `prompts/get` capability that serves a correlation-guide prompt documenting the `account_id`, `strategy_id`, and `symbol` join keys and the deliberate non-joins.
- historical-fundamentals-backtest: Backfill a filing-date-aware, point-in-time historical time series of company fundamentals (income statement, balance sheet, cash flow, derived ratios — quarterly and annual) from **SEC EDGAR** (primary, as-reported statements keyed on the SEC `filed` date) enriched with **FMP Free** for derived ratios, and let backtests reference those fundamentals as they were known at each point in time — without look-ahead bias.
- opportunity-composite-score: Persist a single 0–1 composite score per opportunity row (`user × symbol_norm × strategy_id`) that fuses its multiple evidence types (readiness, decayed signal strength, fundamentals value+quality, technical signal) via breadth-aware empirical-Bayes shrinkage — computed on the existing opportunity-refresh write path in `xstockstrat-analysis`, alongside (never replacing) the existing `conviction` and `signal_axis` axes.
- symbol-opportunity-ranking: A single comparable **symbol-level** score that rolls up all of a symbol's opportunities into one number (geometric rank-decay sum of each opportunity's feature-199 `composite_score` weighted by its strategy's derived grade), so a trader can rank *which symbol to trade* across the whole queue — not just compare individual opportunities.
- fundamentals-formula-inputs: Let a **custom formula used as a strategy component** (`COMPONENT_KIND_CUSTOM_FORMULA`) consume **fundamentals as inputs** — the same input/output contract as the fundamentals *scoring formula* (feature 063: fundamentals `input_data` → composite score `output`) — so a strategist can author one fundamentals-scoring formula and use it directly in a strategy's entry/exit rules.

### Proto Changes
- analysis/v1/analysis.proto
- indicators/v1/indicators.proto
- ingest/v1/ingest.proto
- marketdata/v1/marketdata.proto

### Summary
24 commits, 2 feature merges since last promotion.

---

## 2026-09-16

### Features
- agent-postgres-mcp: Integrates the crystaldba `postgres-mcp` server into the `xstockstrat-agent` container as a co-process managed by **supervisord**, exposing its read-only database-analysis tools (EXPLAIN, health checks, index tuning, schema introspection) through the existing OAuth 2.1–protected MCP endpoint — **admin-scoped callers only**.
- fix-trading-config-key-mismatch: The trading service never resolves live config: it subscribes only to the `trading` namespace and reads full-dotted getter strings against a snapshot keyed by the raw (namespace-relative) `key` column, so `platform.trading_state` always falls to the fail-closed `HALTED` default and every exposure-increasing order is rejected.
- opportunities-server-side-filters: Move the Opportunities List page's four controls (min-conviction floor, source multi-select, action filter, sort) from client-side in-memory post-processing over a paginated infinite query into true server-side execution in `analysis.ListOpportunities`, and add a server-computed `available_sources` facet so the source chips stay complete and stable under pagination/filtering.

### Proto Changes
- analysis/v1/analysis.proto

### Summary
6 commits, 1 feature merges since last promotion.

---

## 2026-09-11

### Features
- opportunities-latency-fix: Fix the 2.9-minute ListOpportunities latency by adding batch marketdata RPCs (BatchGetBars, BatchGetLatestPrice), parallelizing sequential Phase 0 drains, aligning memo TTL with poll interval, and adding a BFF-side gRPC deadline to prevent unbounded calls that exceed the DO proxy timeout.

### Proto Changes
- marketdata/v1/marketdata.proto

### Summary
11 commits, 1 feature merges since last promotion.

---

## 2026-09-09

### Features
- mcp-user-profile-roles: New admin-gated MCP agent tools to manage users (create, list, get, set roles, activate/deactivate, reset password) and to view/edit any user's profile metadata — the last of which requires new admin cross-user identity RPCs, since today's `GetUserMetadata`/`UpdateUserMetadata` are self-only.
- opportunity-config-operability: Apply the feature-182 config-operability philosophy to the opportunities queue: register the `analysis.opportunity.*` config keys (currently the invisible no-seed pattern) via a seed migration so they appear in config-ui, and add server-side `SCALAR_BOUNDS_REGISTRY` write-bounds to the numeric footgun keys — closing the "operator can't see/tune, and can set unsafe values" gap the audit found.
- opportunity-compute-robustness: Apply the feature-181/176 correctness philosophy to the opportunities compute: give it a **data-unavailable sentinel** (so a bars-fetch failure surfaces as a terminal "unavailable" state, not a misleading `0/0` quiet row), and a **dedicated background bars-fetch semaphore** separate from the interactive read path (the feature-176/180 priority-inversion guard the materializer already has).
- fundamentals-blend-strategy-restrictions: Harden the fundamentals blend strategy (configured via `analysis.engine.fundamentals_blend_strategy_id`) so it executes exclusively against the fundamentals signal universe and cannot be deactivated, toggled non-live, or soft-deleted via `ManageStrategy`/`SetStrategyLive` RPCs.

### Proto Changes
- analysis/v1/analysis.proto
- identity/v1/identity.proto

### Summary
7 commits, 1 feature merges since last promotion.

---

## 2026-09-06

### Features
- fix-agent-trading-mode-otel-attr: `xstockstrat-agent`'s OTel init reads `TRADING_MODE` into a `trading_mode` resource attribute (`app/telemetry.py:33,39`).
- fix-portfolio-max-drawdown-unenforced: `portfolio.risk.max_drawdown_pct` is fetched (`portfolio_service.go:722` `GetFloat`) then discarded (`:750` `_ = maxDrawdownPct`).
- fix-python-config-zero-trap: The indicators and ingest config watchers use `v.int_val or default` / `v.float_val or default` / `v.string_val or default`, so a legitimately-stored `0` / `0.0` / `""` silently reverts to the coded default.
- fix-config-watcher-client-id: The analysis and ingest config watchers both build `WatchConfig` requests with `client_id=f"indicators-{id(self)}"` — copied verbatim from the indicators watcher template.
- fix-dead-code-cleanup-batch: Consolidated low-risk dead-code cleanup batching three "Cleanup"-track findings from the comment-audit report: (5) the dead `getEnvBool` in the three Go services, (6) the dead `middleware/propagation.ts` in the Node leaf services, and (7) the `@types/node ^20` pin against a Node 24 runtime.
- analysis-concurrency-offload: Parallelize the serial cross-service RPC fan-out in `xstockstrat-analysis` and move CPU-bound / blocking work (backtest simulators, the `xstockstrat-indicators` sandbox `subprocess.run`) off the single asyncio event loop, so Opportunities and Watchlist readiness load fast and per-user latency stays flat as concurrent user count grows.
- readiness-caching-poll-discipline: Eliminate redundant recompute on the decide-surface read paths: cache/materialize Watchlist readiness the way Opportunities already is, stop the every-15s recompute for empty-universe users, make warm-poll live enrichment conditional, and give the readiness client a `staleTime` so switching panes doesn't re-trigger a full fan-out.
- quote-fanout-batching: Collapse the N+1 fan-out on the portfolio→marketdata and portfolio→DB read edges: add an additive `GetLatestQuotes` batch RPC to marketdata (wrapping its existing internal `MultiSymbolSource` helper) and switch `enrichPositions` from per-position `GetLatestQuote` to it, collapse `ListWatchlists`' per-watchlist `listBindings` into one `ANY`-array query, and add single-flight to marketdata's cold-symbol live fallback.
- ui-resume-halted-account: Close the UI-side gap left explicitly out of scope by feature 169: add a browser-side Resume control (BFF route + button) for a halted account, and surface the halt indicator beside the account-management controls (not only on the positions page), so an operator can see a halt and clear it from the UI instead of falling back to the agent or a DBA.
- watchlist-readiness-precompute: Move the per-symbol strategy readiness computation off the synchronous UI render path by materializing readiness rows into `analysis.readiness_cache` in the background, so the watchlist readiness overlay reads cache-only and loads fast even for large watchlists.
- watchlist-readiness-list-ux: UI follow-up to feature 180: make the `/insights/watchlists` list render immediately with a per-row readiness **loading state** and **pagination**, instead of the current N+1 fan-out that leaves the list blank until every per-symbol `EvaluateReadiness` promise resolves.

### Proto Changes
- analysis/v1/analysis.proto
- marketdata/v1/marketdata.proto

### Summary
13 commits, 0 feature merges since last promotion.

---

## 2026-09-03

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-09-02

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-09-02

### Features
- mcp-get-positions-tools: Add two standalone MCP tools — `get_positions` and `get_positions_by_account_id` — to expose portfolio position data through the agent.

### Summary
5 commits, 2 feature merges since last promotion.

---

## 2026-09-01

### Features
- ledger-event-export: Adds a streaming export endpoint to the ledger service that produces a structured CSV or JSON file of all events (fills, signals, P&L, config changes) for a given date range and event type filter, enabling tax reporting, manual strategy review, and audit compliance.
- signal-performance-attribution: Joins ledger fill events to ingest signal records to produce per-source performance metrics (win rate, average return, total realized P&L) so that signal source weights can be tuned with real trading evidence rather than intuition.
- strategy-performance-dashboard: Adds a dedicated performance panel to the insights UI showing the strategy's cumulative equity curve, maximum drawdown, rolling Sharpe ratio, win rate, and average hold time, computed from paper trading fill events in the ledger — providing the quantitative basis for the paper-to-live trading decision.
- user-management-ui: Add a user management section to `xstockstrat-config-ui` backed by new admin RPCs on `xstockstrat-identity`, allowing administrators to create users, update passwords, assign roles, and deactivate accounts.
- opportunity-live-market-enrichment: Fill the backend data gaps (and the UI that consumes them) that feature 083 left as the deliberately un-faked Nocturne handoff extras: live price + intraday change%, a compact price sparkline, per-condition live value chips, target/stop chart-overlay lines, and risk:reward + suggested share sizing on the Decide surface (Opportunities queue + Signal detail).
- wire-signal-confidence-to-position-sizing: Wires a real, per-order confidence value — sourced from `ExternalSignal.conviction`, not the semantically-mismatched `Opportunity.conviction` — into the `PlaceOrderRequest.confidence` field that 023 (position-sizing-engine) adds, via a scoped blank-qty affordance on the signal-order-ticket UI, so FR-2's confidence-scaling formula is actually exercised instead of shipping permanently inert.
- ui-middleware-nodejs-runtime: Move `xstockstrat-ui`'s `src/middleware.ts` from the Edge runtime to the Node.js runtime (stable since Next.js 15.5) and have it call `xstockstrat-identity`'s `refreshSession()` directly, removing the self-referential HTTP loopback to `/api/auth/refresh` landed as a hotfix in PR #925.
- pwa-notifications: Turn `xstockstrat-ui` into an installable PWA (web app manifest + service worker + icons) and add a true Web Push channel so installed users receive OS-level notifications for alerts even when the app or browser is closed — delivered by a new best-effort push fanout channel in `xstockstrat-notify`, gated on VAPID keys the same way Slack/SendGrid fanout is gated on its credentials.
- mcp-client-signal-source: Let an external MCP (Model Context Protocol) server be registered as a first-class **server-side** signal source: `xstockstrat-ingest` connects to the configured MCP endpoint (bearer-auth header only), queries a configured tool, parses the result into `ExternalSignal`s, and ingests them — without routing the fetch through the Claude agent the way today's `mediated_*` sources do.
- watchlist-single-strategy-update: Change the strategy bound to a single symbol in a watchlist through a targeted `UpdateWatchlistBinding(watchlist_id, symbol, strategy_id)` RPC (a single-row `UPDATE`), and have the UI patch just that entry in its query cache — instead of re-sending the entire binding array through the replace-all `UpdateWatchlist` and refetching the whole list.
- fundamentals-blend-universe: In the live strategy evaluation loop, always additionally run the `fundamentals_macd_blend` strategy over the **fundamentals universe** — symbols that both carry an active `source == "fundamentals"` signal and actually have fundamentals data — on top of whatever strategy the user selected, while constraining `fundamentals_macd_blend` to run **only** on that universe (excluded everywhere else).

### Proto Changes
- analysis/v1/analysis.proto
- identity/v1/identity.proto
- ledger/v1/ledger.proto
- marketdata/v1/marketdata.proto
- notify/v1/notify.proto
- portfolio/v1/portfolio.proto

### Summary
15 commits, 0 feature merges since last promotion.

---

## 2026-08-30

### Features
- agent-broker-account-tools: Expose broker-account management through the MCP agent: a `manage_account` write tool (register / update-credentials / deregister a broker account) and a `list_accounts` read tool that returns the caller's broker **and** offline accounts together — all ownership-gated on the caller's `x-user-id`, with broker credentials passing through to the trading backend and never echoed back.
- fix-insights-offline-ticket: The insights Signal-detail order ticket (`/insights/market/[symbol]`) flakily renders the offline "Record Offline Order" control instead of the broker "Place Order" ticket for an offline account, despite `SignalOrderTicket` passing `allowOfflineRecord={false}` — surfacing as an intermittent failure of `e2e/trader/offline-accounts.spec.ts:257 @AC-1`.
- snapshot-offline-positions: Record an effective-dated position snapshot (statement period-end holdings — signed qty + avg cost per share per symbol) as an opening baseline for an OFFLINE account, so the position projection folds from that baseline plus only the confirmed fills dated after the snapshot's `as_of`, dissolving the double-count between seeded holdings and later-ingested confirmations while keeping the ledger append-only.

### Proto Changes
- analysis/v1/analysis.proto
- indicators/v1/indicators.proto
- portfolio/v1/portfolio.proto
- trading/v1/trading.proto

### Summary
10 commits, 0 feature merges since last promotion.

---

## 2026-08-27

### Features
- surface-signal-weight-decay-config: Clean up the dead `analysis.signals.source_weights` config key (superseded by feature 134) and fully surface the two live signal-scoring knobs — per-source `reliability_weight` (feature 134) and the `analysis.scoring.signal_decay_half_life_hours` decay half-life (feature 022) — to the config-ui and MCP-agent consumers, with brief in-UI guidance wherever they are configurable.

### Proto Changes
- config/v1/config.proto

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-08-26

### Features
- offline-account-portfolios: Adds **offline accounts** — a manually-tracked account variant with no broker credentials and no broker client — that reuses the existing per-`account_id` portfolio integrations (position tracking, P&L, portfolio cards, orders/positions pages).
- durable-loop-scheduler: Generalize feature 156's durable, crash-safe schedule (used only by the fundamentals producer today) into a reusable scheduler + a schedule table keyed by `(job_name, user_id)`, and migrate the other interval background loops onto it so every loop fires promptly on boot and keeps a redeploy-/crash-safe cadence.
- fix-offline-account-ui-gaps: Two UI-correctness gaps in the shipped-to-staging feature 157 (offline-account-portfolios): the `/trader` broker order ticket accepts orders on an offline account (one landed CANCELED instead of a recorded NEW offline order), and the portfolio surface shows broker-only equity/cash/buying-power/ day-P&L fields that don't apply to an offline account (misleading).
- fix-signal-screen-crash: Signal-weighted `ScreenSymbols` crashes with `AttributeError: timestamp` because `app/services/scoring.py` reads `bar.timestamp` while the marketdata `Bar` proto field is `time`.

### Proto Changes
- common/v1/common.proto
- portfolio/v1/portfolio.proto
- trading/v1/trading.proto

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-08-26

### Features
- watchlist-opportunity-signal-cues: Make firing/ready and in-queue states visually distinguishable with consistent color + icon coding across the Watchlists readiness panel and Opportunities cards/mobile view, add a "firing"-row jump to the symbol's order/position page, and fix three UX defects (Opportunities-origin breadcrumb, mobile Opportunities grouping/tags, and stale filter tags).
- fix-fundamentals-signal-producer: The fundamentals signal producer schedules its cycles with an in-process `asyncio.sleep` placed *before* the first run and keeps no persisted schedule, so every redeploy (CI/CD fires on every `main-dev` push) restarts a fresh full-interval sleep and the first cycle can be deferred indefinitely — the producer effectively never emits.

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-08-25

### Features
- fix-ohlcv-chunk-lock-oom: TimescaleDB "out of shared memory" (SQLSTATE 53200) recurs on `marketdata.ohlcv` bars queries: a 400-day analysis lookback against a hypertable chunked at 1 day locks ~400 chunks per query and exhausts the small lock table on the `db-s-1vcpu-1gb` cluster.
- ui-auth-improvements: Two `xstockstrat-ui` auth UX improvements: (1) a "remember me" control on the login form that persists the session across browser restarts (extended session), and (2) an automatic redirect to the login page whenever a browser data call returns Unauthorized (401 / gRPC `Unauthenticated`).
- fundsignal-watchlist-universe: Make the fundamentals signal producer's `analysis.fundsignal.universe_source=watchlists` (and `both`) resolve the real cross-user union of user watchlist symbols via a new admin/internal-scoped portfolio enumeration RPC, replacing the deferred-at-launch silent fallback to `explicit_symbols` (feature 062 FR-3).

### Proto Changes
- portfolio/v1/portfolio.proto

### Summary
4 commits, 0 feature merges since last promotion.

---

## 2026-08-24

### Features
- fix-backtest-annualized-return: `RunBacktest`'s aggregate `annualized_return` is ~30× under-scaled because it annualizes over the length of the concatenated multi-symbol equity curve (≈ N_symbols × window_days) instead of the run's real window span.
- manage-strategy-accept-object-rules: Widen the `manage_strategy` MCP tool's `entry_rule`/`exit_rule` params to accept a JSON **object** (dict) in addition to a JSON string, normalizing dicts to a JSON string in the agent wrapper, so any MCP client can register a strategy regardless of whether its transport pre-parses JSON-object arguments.
- backtest-portfolio-sizing: Replace the backtest engine's serial per-symbol equity compounding (a Π(1+rᵢ) parlay across symbols) with an opt-in real portfolio model — one shared capital pool, concurrent positions, a defined allocation policy, and a single portfolio equity curve — so aggregate `total_return` becomes a meaningful portfolio return rather than an ordering-dependent artifact.
- backtest-next-bar-fill: The backtest engine fills entries, exits, and the `vts` stop at the **same bar's close** — the very bar whose close produced the signal — a mild look-ahead / unrealistically-optimistic fill.
- market-regime-benchmark-operand: A strategy component gains an optional `source_symbol` so an indicator/formula can be computed on a fixed reference/benchmark symbol (e.g.

### Proto Changes
- analysis/v1/analysis.proto

### Summary
4 commits, 0 feature merges since last promotion.

---

## 2026-08-21

### Features
- mcp-watchlist-tools: Expose the existing `xstockstrat-portfolio` watchlist RPCs (feature 058/097/127) as new `xstockstrat-agent` MCP tools so an AI agent can list, read, create/update/delete watchlists and add/remove their symbols on behalf of the calling user.

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-08-21

### Features
- notify-external-fanout: Adds HTTP fanout to the notify service so that platform alerts are delivered to Slack and/or email (SendGrid) in addition to the existing Connect-RPC stream, ensuring traders receive time-sensitive signal and fill notifications even when not viewing the UI.
- order-snapshots-pnl-patterns: At every order event (creation, fill, cancellation), capture a snapshot of the active indicator values, signals, and market conditions for the traded symbol.
- consolidate-watchlist-signal: Signals ingested via the MCP `ingest_signal` tool with `direction="watchlist"` are currently stored in `xstockstrat-ingest`'s `newsletter_signals` table as an inert label — `xstockstrat-analysis` treats them as non-actionable and nothing connects them to the platform's real, user-owned `xstockstrat-portfolio` `Watchlist` mechanism.
- config-secrets-and-scoping: Store platform secrets encrypted at rest in `xstockstrat-config` (AES-256-GCM) and serve them only through a new authenticated `GetSecret` RPC — never broadcast on `WatchConfig` or rendered at any consumer edge — then migrate the vendor API credentials out of `type: SECRET` env vars into that store, and re-model config scoping into exactly two dimensions: **environment** (`production`/ `staging`) × **global/per-user**, with paper/live derived from environment.

### Proto Changes
- analysis/v1/analysis.proto
- common/v1/common.proto
- config/v1/config.proto
- ledger/v1/ledger.proto
- portfolio/v1/portfolio.proto

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-08-19

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as `secret.marketdata.fmp.api_key` — the only credential on the platform stored that way, and the only `is_secret = TRUE` row.
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums, but ts-proto encodes **camelCase** and (`stringEnums=true`) string enum constants.
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked for.
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28), a breaking rewrite: `FastMCP` → `MCPServer`, all 17 `@mcp.tool()` handlers gain an injected `ctx: Context` parameter, ASGI transport/mounting setup moves off the constructor (`mount_path` removed), `httpx`/`httpx-sse` are replaced by `httpx2`, the OAuth 2.1 edge-auth layer picks up several SEP-numbered behavior changes, and the protocol itself becomes stateless with no server-initiated back-channel (sampling/elicitation/roots deprecated).
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- shadcn-migration-custom-composites: Fourth and final backlog feature from "The Component Ledger" shadcn/ui gap audit: close out the Combobox finding (already resolved by `119-shadcn-ui-migration` — verification only), consolidate the app's three independent charting approaches onto the official shadcn `Chart` primitive where the shape fits, extract a shared shadcn-primitive-based composite for the app's three repeatable-row editors (`OutputEditor`, `ParameterEditor`, `RuleEditor`'s condition builder), and adopt the shadcn `Questionnaire` primitive for `StrategyWizard`'s step shell.
- unified-symbol-page: Consolidate everything the platform already knows about a single stock symbol — position, orders, a trade-entry widget, opportunity/conviction and indicator/strategy signals and fundamentals (for watchlisted symbols), screening tools (for non-watchlisted symbols), backtest history, and backfill coverage — into one page, superseding the narrower `/trader/positions/[symbol]` and `/trader/orders/[id]` pages shipped by feature 096.
- fix-signal-detail-readiness-rule: On the Signal-detail page, a held opportunity tagged `Reduce` shows a header conviction sourced from the queue's **exit-rule** trace (e.g.
- symbol-page-section-nav: Group the many stacked sections of the unified Symbol page (`/trader/positions/[symbol]`, feature 125) into a same-page navigation pattern (tabs, sticky segmented section-nav, or anchored jump-links — decided at `/sdd-design`) so a trader can move between logical section groups without scrolling the whole page, on desktop and mobile.
- fix-listorders-ambiguous-updated-at: `TradingRepo.ListOrders`/`GetOrder`/`ListSubmittedOrders` fail on every call against staging Postgres with `column reference "updated_at" is ambiguous (SQLSTATE 42702)` and silently fall back to an in-memory store, because the `intentLateralJoinSQL` LATERAL join (feature 101) exposes a second unqualified `updated_at` column that the outer SELECT collides with.
- fix-opportunities-bars-fetch-oom: `_compute_opportunities`'s per-candidate bars-fetch call to `xstockstrat-marketdata` intermittently fails with Postgres `out of shared memory (SQLSTATE 53200)`, skipping affected symbols for that cycle's opportunity scoring/readiness trace.
- daily-bars-only: Strip platform-wide support for non-daily OHLCV timeframes (`15m`/`1h`): restrict `GetBars`/`BackfillBars`/the always-on bar ingester to `1d` only, and remove the UI's 15-minute/1-hour chart timeframe options — since no trading-path consumer (the live loop, screener technical criteria, default SMA strategy) ever evaluates anything but daily bars.
- fix-screener-soft-criterion: The screener's soft/weighted-criterion scoring (`ScreenerEngine._build_result`, `services/xstockstrat-analysis/app/services/screener.py:474`) falls back to a hardcoded neutral `0.5` `technical_score` whenever a candidate has zero usable data for every configured soft criterion (e.g.
- symbol-page-panel-refinements: Refine the trader symbol page (`/trader/positions/[symbol]`, feature 139's section-nav layout) so every section follows the Card/panel pattern, redundant broken panels are removed, Fundamentals is always-on, and a single user-controllable strategy selection drives the Indicators / Backtests / "Why this fired" panels so they are no longer dead-ends for symbols like AMZN.
- unify-symbol-chart-libraries: On the trader symbol page (`/trader/positions/[symbol]`), unify the presentation of the OHLCV price chart (`lightweight-charts`) and the indicator overlay panels (`recharts`) so they read as one instrument with a single, aligned time axis and a consistent visual language — resolving the follow-up left open by PR #980, which harmonized only the panels' card framing.

### Proto Changes
- analysis/v1/analysis.proto
- common/v1/common.proto
- marketdata/v1/marketdata.proto

### Summary
19 commits, 0 feature merges since last promotion.

---

## 2026-08-16

### Features
- signal-time-decay: Adds exponential confidence decay to the Opportunities queue's `signal_axis` ranking (`_compute_opportunities`) so a signal loses ranking weight as it ages, instead of ranking equally with a fresh signal until it expires.
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as `secret.marketdata.fmp.api_key` — the only credential on the platform stored that way, and the only `is_secret = TRUE` row.
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums, but ts-proto encodes **camelCase** and (`stringEnums=true`) string enum constants.
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked for.
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28), a breaking rewrite: `FastMCP` → `MCPServer`, all 17 `@mcp.tool()` handlers gain an injected `ctx: Context` parameter, ASGI transport/mounting setup moves off the constructor (`mount_path` removed), `httpx`/`httpx-sse` are replaced by `httpx2`, the OAuth 2.1 edge-auth layer picks up several SEP-numbered behavior changes, and the protocol itself becomes stateless with no server-initiated back-channel (sampling/elicitation/roots deprecated).
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- shadcn-migration-custom-composites: Fourth and final backlog feature from "The Component Ledger" shadcn/ui gap audit: close out the Combobox finding (already resolved by `119-shadcn-ui-migration` — verification only), consolidate the app's three independent charting approaches onto the official shadcn `Chart` primitive where the shape fits, extract a shared shadcn-primitive-based composite for the app's three repeatable-row editors (`OutputEditor`, `ParameterEditor`, `RuleEditor`'s condition builder), and adopt the shadcn `Questionnaire` primitive for `StrategyWizard`'s step shell.
- live-strategy-opportunity-attribution: Attributes a held position or active signal in the Opportunities queue to a live-enabled strategy that already covers its symbol (via `signal_params.symbols`), instead of falling back to unattributed whenever the symbol isn't also watchlist-bound to that strategy.
- strategy-symbol-denylist: Replaces the opt-in `signal_params.symbols` allowlist per strategy with a deny list: a live-enabled strategy's evaluation universe becomes `union(watchlist-bound symbols, held-position symbols, active-signal symbols)` minus its own deny list, edited from both the Symbol detail page and the Strategy edit page, with denied `(symbol, strategy)` pairs surfaced as explicit skipped/muted rows in the Opportunities queue rather than silently disappearing.
- strategy-user-ownership: Makes `StrategyDefinition` user-owned: `strategy_id` becomes unique per-owner (not platform-wide), ownership gates every RPC that touches a strategy (including `RunBacktest`), and the live evaluation loop resolves each strategy's symbol universe (watchlist/held/signals) against its own owner — closing `132-strategy-symbol-denylist`'s cross-user-aggregation gap by construction instead of a new cross-user RPC.
- signal-source-reliability-weight: Makes signal-source reliability a first-class property of `ingest.SignalSource` and applies it when the analysis opportunities queue (`ListOpportunities`, feature 097) ranks candidates by `signal_axis`, which today uses raw unweighted `signal.conviction`.
- shadcn-datatable-migration: Migrate every table in `xstockstrat-ui` — native HTML markup, the shadcn `Table` primitive, or any other table implementation in use — to the shadcn `DataTable` pattern (`@tanstack/react-table` + `Table` primitive + column defs), and ensure every migrated table is horizontally responsive on narrow viewports (scrollable container, column priority, or stacked layout, as fits each table).
- fix-signal-detail-readiness-rule: On the Signal-detail page, a held opportunity tagged `Reduce` shows a header conviction sourced from the queue's **exit-rule** trace (e.g.

### Proto Changes
- analysis/v1/analysis.proto
- ingest/v1/ingest.proto

### Summary
13 commits, 1 feature merges since last promotion.

---

## 2026-07-30

### Features
- qa-capability: Replace the frontend-only `/test-data` fixture steward with a monorepo-wide QA capability: a read-only `qa-tester` subagent that designs tests, inventories coverage, and reports defects, plus a write-capable `sdd-qa` skill that writes tests, runs suites, detects flakes, and records defects to `docs/reports/` for `/sdd-triage --from-report`. (`code-completed`)

### Bug Fixes
- fix-backfill-timeframe-enum [SEV-2]: `ingest`'s `job_row_to_proto` populates only the deprecated `timeframe` string on every `BackfillJob` it returns and never sets `timeframe_enum`, so `GetBackfillStatus` and `ListBackfillJobs` always report `TIMEFRAME_UNSPECIFIED`. (`code-completed`)
- fix-fmp-config-boot-only [SEV-2]: `xstockstrat-marketdata` builds its FMP fundamentals client once at process boot, reading `marketdata.fmp.enabled` off a one-shot config fetch rather than the live `WatchConfig` stream every other config-driven behavior on the platform uses. (`code-completed`)

### Summary
8 commits, 0 feature merges since last promotion.

---

## 2026-08-14

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- shadcn-migration-custom-composites: Fourth and final backlog feature from "The Component Ledger" shadcn/ui gap audit: close out the
- user-metadata-management: Add user profile metadata (email, phone, display name) to the identity service, with a self-management UI page under /config-ui and MCP agent tools for reading and setting metadata. Admins can manage their own profile only in this phase.

### Proto Changes
- identity/v1/identity.proto

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-08-13

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- shadcn-migration-custom-composites: Fourth and final backlog feature from "The Component Ledger" shadcn/ui gap audit: close out the
- fundamentals-provider-alternative: Replace (or add as a switchable alternative behind the existing `source.FundamentalsSource`

### Proto Changes
- marketdata/v1/marketdata.proto

### Summary
8 commits, 0 feature merges since last promotion.

---

## 2026-08-10

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- shadcn-migration-medium-confidence: Add four more shadcn-style primitives (Switch, Slider, Collapsible, Navigation Menu — the latter
- shadcn-migration-low-confidence: Evaluate the 4 low-confidence occurrences the shadcn/ui gap audit found — two one-line inline
- shadcn-migration-custom-composites: Fourth and final backlog feature from "The Component Ledger" shadcn/ui gap audit: close out the
- shadcn-table-actions-responsive: Fifth feature in the shadcn/ui migration lineage (119–123): adopt `DropdownMenu` for table "Actions"
- shadcn-sidebar-visual-rewrite: Follow-up to feature 124: bring the vendored, mobile-only offcanvas `Sidebar` (`PlatformHeader.tsx`)

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-08-09

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- shadcn-migration-high-confidence: Add ten missing shadcn-style primitives to `xstockstrat-ui`'s `src/components/ui/` (Tabs, Toggle

### Summary
-4 commits, 0 feature merges since last promotion.

---

## 2026-08-09

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- screener-fundamental-metric-selector: Replace the Screener page's free-text "Fundamental" metric-name field with a select dropdown
- screener-data-readiness-polling: When a Screener criterion (fundamental or technical) can't be evaluated because its underlying
- shadcn-ui-migration: Migrate `xstockstrat-ui` from Tailwind v3 to v4 and fully adopt shadcn/ui's official CLI tooling

### Proto Changes
- config/v1/config.proto

### Summary
8 commits, 0 feature merges since last promotion.

---

## 2026-08-07

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- watchlist-screen-improvements: Rework the `/insights/watchlists` detail pane: move per-symbol edit/delete actions into the
- fix-config-ui-env: The Config UI's ENV (dev/production) and MODE (paper/live) toggle presents both options as live,

### Summary
4 commits, 0 feature merges since last promotion.

---

## 2026-08-06

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).

### Summary
-2 commits, 1 feature merges since last promotion.

---

## 2026-08-06

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-08-04

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-08-03

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),
- fix-mcp-server-input-validation: Two small independent server guards: ingest range-validates conviction to INVALID_ARGUMENT (not INTERNAL/silent NULL), and notify rejects empty title/body (INVALID_ARGUMENT).
- opportunity-universe-unification: Unify the three symbol-origins that feed the Decide → Opportunities queue (active signals, held
- remove-x-mcp-secret-header: Remove the unenforced `x-mcp-secret` gRPC metadata header that `xstockstrat-agent` currently
- screener-watchlist-fidelity: Raise the Screener and Watchlists pages to the feature-083 "Nocturne" high-fidelity design using

### Proto Changes
- analysis/v1/analysis.proto
- portfolio/v1/portfolio.proto

### Summary
6 commits, 0 feature merges since last promotion.

---

## 2026-08-02

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),

### Summary
-4 commits, 0 feature merges since last promotion.

---

## 2026-08-02

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- mcp-python-sdk-v2-upgrade: Upgrade `xstockstrat-agent` from the Python `mcp` SDK v1.27.1 to v2.0.0 (released 2026-07-28),

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-08-01

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- ui-revamp-opportunities-first: Re-frame the `xstockstrat-ui` web app around a ranked **opportunity queue** — a Decide / Discover /

### Proto Changes
- analysis/v1/analysis.proto
- ingest/v1/ingest.proto
- portfolio/v1/portfolio.proto

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-05-21

### Features
- fix-grafana-otel-variables: Fixes OTel env var configuration across docker-compose.yml and DigitalOcean app specs — runtime derivation of resource attributes in all 13 service telemetry modules, unified env var naming (OTEL_EXPORTER_OTLP_*), and SERVICE_NAME normalization. (`code-completed`)

### Summary
1 commit, 1 feature merge since last promotion.

---

## 2026-07-29

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- mcp-config-management: Add MCP tools to `xstockstrat-agent` that read and write `xstockstrat-config` values
- fix-config-write-authz: `xstockstrat-config`'s `SetConfig` RPC performs no authorization check at all, and
- fix-config-value-roundtrip: Two related defects in `xstockstrat-config`, both blocking feature 073:
- fmp-key-to-secret-env: Feature 059 routed the FMP API key through `xstockstrat-config` as
- fix-listkeys-wire-encoding: `ConfigService.ListKeys` built its response with **snake_case** field names and **numeric** enums,
- fix-config-scope-resolution: `ConfigService` resolved **every** request to the `('dev', 'all')` scope, whatever the caller asked
- remove-mcp-sse-transport: Retire the legacy HTTP+SSE MCP transport (`/sse` + `POST /messages`) from `xstockstrat-agent`,

### Summary
10 commits, 0 feature merges since last promotion.

---

## 2026-07-27

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- strategy-partial-update: Make `manage_strategy` "update" apply a **partial merge** instead of a destructive full-replace, so
- backtest-time-window: Let the `run_backtest` **MCP tool** accept an explicit `start`/`end` window, and make the engine load
- backtest-result-attachment: Make the `run_backtest` MCP tool return a **compact inline summary plus an attached file** carrying

### Proto Changes
- analysis/v1/analysis.proto

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-07-24

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- strategy-reentry-cooldown: Add a configurable per-strategy re-entry cooldown (default 31 calendar days, chosen to sit outside

### Proto Changes
- analysis/v1/analysis.proto

### Summary
-3 commits, 0 feature merges since last promotion.

---

## 2026-07-24

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- backtest-results-visualization: Make past backtest runs fully visualizable in the insights UI: persist each run's detailed

### Proto Changes
- analysis/v1/analysis.proto

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-07-20

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- cross-stock-score-derivation: Replace the last-run-wins strategy headline score with a statistically robust derivation over

### Proto Changes
- analysis/v1/analysis.proto

### Summary
4 commits, 1 feature merges since last promotion.

---

## 2026-07-12

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- backtest-debug-info: Surface full day-by-day backtest diagnostics — per-bar OHLCV, computed indicator series, warm-up
- persist-strategy-scores: Persist strategy scores computed by `ScoreStrategy` in `xstockstrat-analysis` to a DB-backed

### Proto Changes
- analysis/v1/analysis.proto
- indicators/v1/indicators.proto

### Summary
11 commits, 0 feature merges since last promotion.

---

## 2026-06-30

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-06-30

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-06-29

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- watchlist-management: Persist user-defined watchlists (named symbol groups) in `xstockstrat-portfolio` with gRPC CRUD,
- fundamentals-data-source: Add Financial Modeling Prep (FMP) as a fundamentals data source in `xstockstrat-marketdata` via a new
- screener-engine: Add an on-demand `ScreenSymbols` RPC to `xstockstrat-analysis` that ranks a symbol universe against
- screener-agent-tool: Expose `ScreenSymbols` (Feature 060) as an MCP tool in `xstockstrat-agent`, mirroring the existing
- fundamentals-signal-producer: A scheduled job in `xstockstrat-analysis` that, for a deduplicated symbol universe, reads cached
- fundamentals-scoring-model: The concrete value-plus-quality composite that turns a symbol's raw fundamentals into a single 0–1

### Proto Changes
- analysis/v1/analysis.proto
- marketdata/v1/marketdata.proto
- portfolio/v1/portfolio.proto

### Summary
8 commits, 0 feature merges since last promotion.

---

## 2026-06-26

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Proto Changes
- identity/v1/identity.proto
- portfolio/v1/portfolio.proto

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-06-15

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Proto Changes
- ledger/v1/ledger.proto
- trading/v1/trading.proto

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-06-12

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Proto Changes
- common/v1/common.proto
- marketdata/v1/marketdata.proto

### Summary
-6 commits, 0 feature merges since last promotion.

---

## 2026-06-12

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.
- orders-management-ui: A dedicated trader-segment UI page for full order lifecycle management — create, edit
- open-positions-ui: Upgrade the trader-segment Positions page to a paginated, filterable open-positions view
- backfill-management-ui: A dedicated UI page to manage per-ticker historical backfills — create, monitor live

### Proto Changes
- indicators/v1/indicators.proto
- ingest/v1/ingest.proto
- marketdata/v1/marketdata.proto
- portfolio/v1/portfolio.proto
- trading/v1/trading.proto

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-06-11

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Summary
-6 commits, 0 feature merges since last promotion.

---

## 2026-06-11

### Features
- phase7-observability: Completes the pending Phase 7 implementation roadmap item: activates the OTel SDK already stubbed in every service, routes telemetry to Grafana Cloud via the OTLP collector, and delivers service health, latency, and signal pipeline throughput dashboards — providing operational visibility before live capital is at risk.

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-06-09

### Features
- durable-observable-backfills: Make historical-backfill jobs durable and observable: persist job state to a new
- backfill-backtest-coverage: Make backtests aware of data coverage. Add a `GetDataCoverage` RPC on `xstockstrat-marketdata`,
- resumable-chunked-backfills: Make large backfills scale and survive interruption: split a job into server-side chunks

### Proto Changes
- analysis/v1/analysis.proto
- common/v1/common.proto
- indicators/v1/indicators.proto
- ingest/v1/ingest.proto
- marketdata/v1/marketdata.proto

### Summary
6 commits, 0 feature merges since last promotion.

---

## 2026-06-08

### Features
- auth2-authorized-apps-ui: Add a per-user **"My Authorized Apps"** management module (new `/accounts` segment in `xstockstrat-ui`) that lets an operator list, audit, and **revoke** the OAuth apps (e.g. Claude.ai) they've authorized against the xstockstrat MCP agent, plus connect a new one. Extends feature `049-unify-admin-auth-gates`'s identity OAuth backend with additive list/revoke RPCs + a per-user linkage migration (049 shipped no list and no revocation).

### Proto Changes
- identity/v1/identity.proto

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-06-07

### Summary
-8 commits, 0 feature merges since last promotion.

---

## 2026-06-07

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.
- unify-admin-auth-gates: **Unify agent auth across both layers** (working title: *unify-agent-auth*; directory slug retained for
- strategy-creation-flow: Adds a full strategy authoring UI to the `/insights` segment so operators can create, update, deactivate, and toggle live evaluation for strategies directly in the browser — achieving parity with the `manage_strategy`, `manage_formula`, and `set_strategy_live` MCP agent tools.

### Proto Changes
- identity/v1/identity.proto

### Summary
10 commits, 0 feature merges since last promotion.

---

## 2026-06-06

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.
- strategy-engine: Make **Strategy** a first-class, persisted entity in `xstockstrat-analysis`: a named definition
- live-strategy-alert-engine: Continuously evaluate **active strategies** (defined by feature `047-strategy-engine`) against the

### Proto Changes
- analysis/v1/analysis.proto

### Summary
4 commits, 0 feature merges since last promotion.

---

## 2026-06-05

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Proto Changes
- trading/v1/trading.proto

### Summary
1 commits, 1 feature merges since last promotion.

---

## 2026-06-05

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-06-04

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Summary
-3 commits, 0 feature merges since last promotion.

---

## 2026-06-04

### Features
- formula-management-ui: Persist indicator formulas to TimescaleDB so they survive service restarts, scope them to the owning user (`author = user_id`), and add a full CRUD management UI inside `xstockstrat-insights`.
- config-ui-weight-validation: Add client-side validation to the config-ui weight editor so that JSON weight map keys (e.g. `analysis.signals.source_weights`) reject values outside `[0.0, 1.0]` before calling `SetConfig`, giving operators immediate feedback instead of silently-clamped server-side results.
- unified-login-page: Replaces the three per-basePath login pages in the consolidated `xstockstrat-ui` (after 045) with a single shared login page at `/auth/login`, redirecting all unauthenticated requests regardless of which basePath they originate from, and adapting identity's OAuth login form (from 018) to use the unified page.
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Proto Changes
- config/v1/config.proto
- indicators/v1/indicators.proto

### Summary
-4 commits, 0 feature merges since last promotion.

---

## 2026-06-04

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.
- client-api-pattern: Standardise the **client-side** API layer across all three Next.js frontends (xstockstrat-trader, xstockstrat-insights, xstockstrat-config-ui): replace SWR with a single typed data-fetching + cache-normalization stack (library choice deferred to review), wrap every read and write in named typed hooks backed by generated `@xstockstrat/proto` types, and eliminate `any` from request/response boundaries. The server-side Connect-RPC clients are already typed with `@xstockstrat/proto`, so this feature is scoped to the client→route-handler boundary only.
- ui-consolidation-nextjs: Consolidate the three Next.js frontend services (trader, insights, config-ui) into a single Next.js service and remove the nginx reverse proxy, reducing infrastructure costs from 4 containers to 1 while preserving all existing basePaths, auth, observability, and agent SSE proxying.
- align-frontend-e2e-bff-mocks: Realign the Next.js frontend Playwright e2e backend mocks (trader, insights, config-ui) with the connect-web → BFF → backend gRPC architecture introduced by `044-client-api-pattern`, so CI validates the unified API pattern end-to-end instead of pointing at endpoint env vars that runtime code no longer reads.

### Summary
9 commits, 0 feature merges since last promotion.

---

## 2026-06-02

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.
- client-api-pattern: Standardise the **client-side** API layer across all three Next.js frontends (xstockstrat-trader, xstockstrat-insights, xstockstrat-config-ui): replace SWR with a single typed data-fetching + cache-normalization stack (library choice deferred to review), wrap every read and write in named typed hooks backed by generated `@xstockstrat/proto` types, and eliminate `any` from request/response boundaries. The server-side Connect-RPC clients are already typed with `@xstockstrat/proto`, so this feature is scoped to the client→route-handler boundary only.
- align-frontend-e2e-bff-mocks: Realign the Next.js frontend Playwright e2e backend mocks (trader, insights, config-ui) with the connect-web → BFF → backend gRPC architecture introduced by `044-client-api-pattern`, so CI validates the unified API pattern end-to-end instead of pointing at endpoint env vars that runtime code no longer reads.

### Summary
3 commits, 0 feature merges since last promotion.

---

## 2026-06-01

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.
- client-api-pattern: Standardise the **client-side** API layer across all three Next.js frontends (xstockstrat-trader, xstockstrat-insights, xstockstrat-config-ui): replace SWR with a single typed data-fetching + cache-normalization stack (library choice deferred to review), wrap every read and write in named typed hooks backed by generated `@xstockstrat/proto` types, and eliminate `any` from request/response boundaries. The server-side Connect-RPC clients are already typed with `@xstockstrat/proto`, so this feature is scoped to the client→route-handler boundary only.

### Summary
6 commits, 0 feature merges since last promotion.

---

## 2026-06-01

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-06-01

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Summary
-5 commits, 0 feature merges since last promotion.

---

## 2026-06-01

### Features
- upgrade-nextjs15: Upgrade `xstockstrat-insights` and `xstockstrat-config-ui` from Next.js 14.2.x to Next.js 15.x (the version already used by `xstockstrat-trader`). The current workaround for the pnpm workspace standalone path issue (subdirectory CMD and static COPY paths) works correctly but leaves two services on an older, unsupported Next.js major version. Upgrading aligns all three frontends on the same major version and eliminates the version split.

### Summary
6 commits, 0 feature merges since last promotion.

---

## 2026-05-30

### Summary
-14 commits, 0 feature merges since last promotion.

---

## 2026-05-30

### Summary
16 commits, 0 feature merges since last promotion.

---

## 2026-05-29

### Summary
-18 commits, 0 feature merges since last promotion.

---

## 2026-05-29

### Summary
20 commits, 0 feature merges since last promotion.

---

## 2026-05-28

### Summary
29 commits, 0 feature merges since last promotion.

---

## 2026-05-27

### Features
- ci-docker-registry-deploy: Move Docker image builds from DigitalOcean's infrastructure into GitHub Actions CI, push images to a container registry, and configure DO App Platform to deploy pre-built images. This surfaces build failures at PR time rather than during deployment and eliminates cold `pnpm install + pnpm build` runs on DO for every deploy.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-27

### Features
- ci-docker-registry-deploy: Move Docker image builds from DigitalOcean's infrastructure into GitHub Actions CI, push images to a container registry, and configure DO App Platform to deploy pre-built images. This surfaces build failures at PR time rather than during deployment and eliminates cold `pnpm install + pnpm build` runs on DO for every deploy.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-26

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-26

### Summary
0 commits, 0 feature merges since last promotion.

---

## 2026-05-26

### Summary
4 commits, 0 feature merges since last promotion.

---

## 2026-05-25

### Summary
0 commits, 0 feature merges since last promotion.

---

## 2026-05-25

### Features
- agent-mcp-server: Phase 1 of the AI agent service: a new Python MCP server (`xstockstrat-agent`) that exposes platform capabilities as MCP tools, enabling an operator to manually trigger AI-assisted signal extraction workflows from Claude.ai with no scheduler or automation infrastructure. Prerequisite: signal-source-registry (008).

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-24

### Features
- trader-chart-panel: Add an OHLCV candlestick chart panel to the `xstockstrat-trader` UI. The chart polls `GetBars` on a configurable interval (no streaming required given 5m minimum timeframe) and supports a symbol selector and timeframe switcher (1m, 5m, 15m, 1h, 1d). Backend RPCs, service logic, and DB layer are fully implemented — only the frontend component is missing.

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-05-24

### Features
- trader-chart-panel: Add an OHLCV candlestick chart panel to the `xstockstrat-trader` UI. The chart polls `GetBars` on a configurable interval (no streaming required given 5m minimum timeframe) and supports a symbol selector and timeframe switcher (1m, 5m, 15m, 1h, 1d). Backend RPCs, service logic, and DB layer are fully implemented — only the frontend component is missing.

### Summary
2 commits, -1 feature merges since last promotion.

---

## 2026-05-24

### Summary
2 commits, 2 feature merges since last promotion.

---

## 2026-05-24

### Features
- signal-source-weighting: Add per-source reliability weights to the signal aggregation in the analysis service so that higher-trust sources (e.g. Goldman) have proportionally more influence on the combined conviction score than low-quality newsletters. Weights are configurable via the config service without code changes.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-23

### Summary
-1 commits, -1 feature merges since last promotion.

---

## 2026-05-23

### Summary
2 commits, 1 feature merges since last promotion.

---

## 2026-05-22

### Features
- signal-source-registry: Add a DB-backed signal source registry to the ingest service that defines all valid sources, their types (simple_email, email_attachment, linked_email, simple_website, authenticated_website), and per-source Python extractor modules. The registry enforces canonical source slugs across ingest and analysis, and is a prerequisite for the AI agent feature and signal-source-weighting (007).

### Proto Changes
- ingest/v1/ingest.proto

### Summary
12 commits, 3 feature merges since last promotion.

---

## 2026-05-22

### Features
- phase-2-data-layer: `GetPnL` in `xstockstrat-portfolio` always returns `realized_pnl = 0` because the service never queries the ledger for closed-position fills. The root cause is in `xstockstrat-trading`: neither broker engine (`AlpacaClient` nor `IBKRClient`) populates `FilledAvgPrice` in `BrokerOrder`, so `order.filled` ledger events are always emitted with `fill_price = 0.0`. This feature fixes both bugs: the trading service broker/pollFills root cause, and the portfolio service GetPnL ledger-query gap.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-16

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-05-21

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-21

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-21

### Features
- wire-fe-auth: Wire the fully-built `xstockstrat-identity` service into all three Next.js frontends (trader, insights, config-ui) — adding login pages, route-protection middleware, JWT session management, and Bearer token injection on all Connect-RPC calls. Establish a standard `user_id` propagation convention for service-to-service gRPC calls.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-20

### Features
- wire-fe-auth: Wire the fully-built `xstockstrat-identity` service into all three Next.js frontends (trader, insights, config-ui) — adding login pages, route-protection middleware, JWT session management, and Bearer token injection on all Connect-RPC calls. Establish a standard `user_id` propagation convention for service-to-service gRPC calls.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-20

### Features
- wire-fe-auth: Wire the fully-built `xstockstrat-identity` service into all three Next.js frontends (trader, insights, config-ui) — adding login pages, route-protection middleware, JWT session management, and Bearer token injection on all Connect-RPC calls. Establish a standard `user_id` propagation convention for service-to-service gRPC calls.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-19

### Features
- wire-fe-auth: Wire the fully-built `xstockstrat-identity` service into all three Next.js frontends (trader, insights, config-ui) — adding login pages, route-protection middleware, JWT session management, and Bearer token injection on all Connect-RPC calls. Establish a standard `user_id` propagation convention for service-to-service gRPC calls.

### Summary
5 commits, 0 feature merges since last promotion.

---

## 2026-05-18

### Summary
0 commits, 0 feature merges since last promotion.

---

## 2026-05-18

### Features
- do-nginx-integration: Wire the nginx reverse proxy (established locally by feature 005-frontend-reverse-proxy) into the DigitalOcean App Platform deployment by updating `.do/app.yaml` and `.do/app.dev.yaml` so that the unified `/trader`, `/insights`, `/config-ui` routing is live in both dev and production environments.
- remove-n8n-references: Remove all n8n references from the codebase and documentation. Webhook endpoints used only by n8n (config, ledger, identity, trading, indicators) are deleted entirely — callers use Connect-RPC directly. Endpoints that serve the agent MCP server's ingestion goal (ingest, notify, analysis) are kept with the `/n8n/` path segment removed. The `packages/n8n/` directory is deleted and all docs updated.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-18

### Features
- do-nginx-integration: Wire the nginx reverse proxy (established locally by feature 005-frontend-reverse-proxy) into the DigitalOcean App Platform deployment by updating `.do/app.yaml` and `.do/app.dev.yaml` so that the unified `/trader`, `/insights`, `/config-ui` routing is live in both dev and production environments.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-16

### Summary
-4 commits, 0 feature merges since last promotion.

---

## 2026-05-12

### Features
- broker-accounts-ui: Surfaces registered broker accounts and per-account portfolio data in the `xstockstrat-trader` UI, completing the UI half of the `add-ikbr-account-support` feature which added backend RPCs but explicitly deferred all frontend changes.
- frontend-reverse-proxy: Implement a production-ready nginx reverse proxy that routes all frontend requests from a unified public URL (`/trader`, `/insights`, `/config-ui`) and centralizes authentication, CORS, rate limiting, and security middleware across all three Next.js frontends.

### Summary
10 commits, 4 feature merges since last promotion.
---

## 2026-05-15

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-12

### Summary
-3 commits, -3 feature merges since last promotion.

---

## 2026-05-12

### Summary
2 commits, 1 feature merges since last promotion.

---

## 2026-05-12

### Features
- broker-accounts-ui: Surfaces registered broker accounts and per-account portfolio data in the `xstockstrat-trader` UI, completing the UI half of the `add-ikbr-account-support` feature which added backend RPCs but explicitly deferred all frontend changes.
- make-repo-public-secure: Audit the xstockstrat repository for all hardcoded secrets, credentials, API keys, and sensitive configuration values, remove or replace them with environment variable references or safe placeholders, and update documentation to reflect public-repo best practices before making the repository public on GitHub.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-11

### Features
- broker-accounts-ui: Surfaces registered broker accounts and per-account portfolio data in the `xstockstrat-trader` UI, completing the UI half of the `add-ikbr-account-support` feature which added backend RPCs but explicitly deferred all frontend changes.

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-10

### Features
- broker-accounts-ui: Surfaces registered broker accounts and per-account portfolio data in the `xstockstrat-trader` UI, completing the UI half of the `add-ikbr-account-support` feature which added backend RPCs but explicitly deferred all frontend changes.

### Summary
2 commits, 0 feature merges since last promotion.

---

## 2026-05-07

### Summary
1 commits, 0 feature merges since last promotion.

---

## 2026-05-06

### Summary
7 commits, 0 feature merges since last promotion.

---

## 2026-05-04

### Summary
1 commit, 0 feature merges since last promotion.
