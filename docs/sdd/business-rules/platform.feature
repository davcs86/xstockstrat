# Cross-cutting / platform-wide business rules — the behavioral sibling of the PLAT-* structural
# invariants in docs/context-constitution.md. Rules that span more than one service live here;
# single-service rules live in services/xstockstrat-<svc>/acceptance/*.feature.
#
# Populated by scenario PROMOTION when a launched feature's acceptance.feature carries a cross-cutting
# guarantee (Constitution C-16). Source-feature provenance is carried on each scenario's `@feature-N` tag.

Feature: Platform-wide guarantees
  Cross-service behavioral rules the platform must preserve across features.

  @AC-8 @FR-7 @feature-147
  Scenario: MCP_AGENT_SECRET is absent from the codebase and deploy surfaces
    Given the repository is checked out
    When the repository is grepped for "MCP_AGENT_SECRET"
    Then there are no matches in service code, docker-compose.yml, .do/app.yaml, .do/app.dev.yaml, the deploy workflows, or do-inject-prod-secrets.py

  # Feature 282 (operator-signed C-16 CHANGE, round 1 of /sdd-design, 2026-11-01; 282 context.md) adds an unservable-symbol filter to the signal-watchlist auto-add.
  # The scenario below is left unedited; read it as follows:
  #  - 127 @AC-1: holds for servable symbols. For an unservable symbol (absent from the marketdata asset set, or
  #    exchange OTC) no binding is created, the ingest still succeeds, and the symbol is returned in
  #    watchlist_refused. Read the scenario as superseded for that case by 282 @AC-5 (agent suite).
  @AC-1 @FR-1 @FR-2 @feature-127
  Scenario: A watchlist-direction signal adds the symbol to the caller's system-managed watchlist
    Given the authenticated caller "user-42" has no NVDA entry in their system-managed signals watchlist
    When ingest_signal is called with direction="watchlist" for symbol "NVDA" and the response has deduplicated=false
    Then NVDA appears in the caller's system-managed signals watchlist bindings
    And that binding's source is WATCHLIST_ENTRY_SOURCE_SIGNAL

  @AC-2 @FR-6 @feature-127
  Scenario: Non-watchlist directions cause no watchlist mutation
    When ingest_signal is called with direction="buy" for symbol "NVDA"
    Then no watchlist binding is created or changed for the caller

  @AC-3 @FR-4 @feature-127
  Scenario: A deduplicated ingest does not re-trigger the auto-add
    When ingest_signal is called with direction="watchlist" for symbol "NVDA" and the response has deduplicated=true
    Then no watchlist binding is created or changed for the caller

  @AC-7 @FR-8 @FR-9 @feature-127
  Scenario: A system-managed watchlist cannot be deleted via API or UI
    Given the caller "user-42" owns a system_managed watchlist
    When DeleteWatchlist is called for that watchlist
    Then the RPC returns FAILED_PRECONDITION
    And the watchlist still exists
    And on /insights/watchlists the delete affordance for that watchlist is hidden or disabled
    And its rename, add-symbol, and remove-symbol affordances remain enabled

  @AC-5 @FR-4 @feature-149
  Scenario: Every documentation surface reflects the widened manage_strategy input type
    Given the manage_strategy change has been applied
    When the manage_strategy docstring, docs/runbooks/mcp-tools.md, and the strat-lab backtest skill are read
    Then each states that entry_rule/exit_rule accept a JSON string or a JSON object (dict)

  @AC-15 @FR-1 @feature-157
  Scenario: Deregistering an offline account purges its positions and realized P&L
    Given an offline account with open positions and recorded realized P&L
    When the user deregisters that offline account
    Then an account.deregistered event is emitted for that account_id
    And the account's positions and its offline_account_realized row are removed
    And the account no longer appears in ListBrokerAccounts

  @AC-18 @FR-8 @feature-163
  Scenario: Deregistering an offline account purges its baseline rows
    Given account "acc-1" holds a baseline AAPL qty 100 @ 150.00 with as_of "2026-07-31T23:59:59Z"
    When the OFFLINE account "acc-1" is deregistered
    Then no offline_position_baselines rows remain for account "acc-1"
    And the deregistration also purges the account's positions and realized P&L

  @AC-1 @FR-1 @FR-2 @feature-021
  Scenario: Date-range export streams every event as NDJSON in global-sequence order
    Given the ledger holds 1,200 events between 2026-01-01 and 2026-03-31
    And the browser has a valid authenticated session
    When the browser requests "GET .../api/ledger/export?start=2026-01-01&end=2026-03-31"
    Then the response status is 200
    And the "Content-Type" is "application/x-ndjson"
    And the body contains 1,200 newline-delimited JSON objects, one per event in that window
    And the objects appear in ascending ledger global-sequence order

  @AC-2 @FR-2 @feature-021
  Scenario: CSV format returns a header row and one data row per event
    Given the ledger holds 3 events between 2026-01-01 and 2026-03-31
    And the browser has a valid authenticated session
    When the browser requests "GET .../api/ledger/export?start=2026-01-01&end=2026-03-31&format=csv"
    Then the response status is 200
    And the "Content-Type" is "text/csv"
    And the first line is the header "event_id,event_type,occurred_at,source_service,correlation_id,sequence,stream_key,user_id,payload"
    And 3 data rows follow, one per event

  @AC-7 @FR-6 @feature-021
  Scenario: A one-million-row export streams without buffering the full result set
    Given the ledger holds 1,000,000 events between 2026-01-01 and 2026-03-31
    And the browser has a valid authenticated session
    When the browser requests "GET .../api/ledger/export?start=2026-01-01&end=2026-03-31"
    Then the response status is 200
    And all 1,000,000 rows are streamed to the client
    And the ledger reads rows from a DB cursor and emits them on the ExportEvents stream, and the BFF pipes each message straight to the HTTP response, so neither process buffers the full result set

  @AC-10 @FR-4 @feature-029
  Scenario: A per-fill fee flows through the fee-capture plumbing into the net win test
    Given a fill carrying a $1.20 fee on the "order.filled" event payload
    And that fill fully closes a position whose gross realized P&L is $1.00
    When the portfolio realized-P&L fold accumulates the fee and seals the position
    Then the "portfolio.position.closed" event carries fees_total=$1.20 and an unchanged gross realized_pnl=$1.00
    And analysis persists fees_total=$1.20 on the pnl_positions row
    And GetAttribution's win test uses net = $1.00 - $1.20 = -$0.20 and counts the trade as a loss

  @AC-3 @FR-2 @feature-110
  Scenario: A blank quantity on the symbol-page ticket triggers the auto-sizing path
    Given the /trader/positions/CAPR OrderForm ticket with a real signal confidence of 0.82 attached via the signalConfidence prop
    When the trader submits the ticket with the quantity field left blank
    Then the blank quantity is coerced to 0 (never NaN) and the PlaceOrder request is sent with qty <= 0 and confidence 0.82, and the trading service computes the quantity via ComputePositionSize rather than rejecting the order

  @AC-8 @FR-5 @feature-110
  Scenario: The symbol-page OrderForm reaches PlaceOrder while the plain /trader form's blank-qty path does not auto-size
    Given the /trader/positions/CAPR OrderForm ticket with a real signal confidence attached and the quantity field left blank
    And the plain /trader order form for "CAPR" (no signalConfidence prop) with the quantity field left blank
    When each is submitted
    Then the symbol-page OrderForm sends a PlaceOrder request that routes into 023's auto-sizing path (qty <= 0 with the real confidence)
    And the plain /trader form sends no PlaceOrder request and is rejected with a "quantity required" validation error, so it never auto-sizes

  @AC-1 @FR-1 @regression @feature-171
  Scenario Outline: A telemetry module's built Resource no longer carries the trading_mode attribute
    Given OTEL_ENABLED is "true" and TRADING_MODE is set to "paper"
    When <service> initialises telemetry and builds its OTel Resource
    Then the resource attributes do NOT include "trading_mode"
    And they still include "service.name", "deployment.environment", and "platform"

    Examples:
      | service                 |
      | xstockstrat-trading     |
      | xstockstrat-portfolio   |
      | xstockstrat-marketdata  |
      | xstockstrat-agent       |
      | xstockstrat-ingest      |
      | xstockstrat-indicators  |
      | xstockstrat-analysis    |
      | xstockstrat-ledger      |
      | xstockstrat-identity    |
      | xstockstrat-config      |
      | xstockstrat-notify      |

  @AC-2 @FR-3 @regression @feature-171
  Scenario: Telemetry init remains non-blocking after the trading_mode attribute is removed
    Given OTEL_ENABLED is "true"
    When a telemetry module builds its Resource with the trading_mode attribute removed
    Then telemetry initialisation completes without raising
    And the service proceeds to start normally

  @AC-3 @FR-2 @regression @feature-171
  Scenario: The dashboards README documents the emitted attribute set, without trading_mode
    Given packages/otel/dashboards/README.md lists the resource attributes every service attaches
    When the documented attribute list is inspected
    Then it does NOT list "trading_mode"
    And it still lists "service.name", "deployment.environment", and "platform"

  @AC-5 @FR-4 @feature-181
  Scenario: Watchlist readiness decoration introduces no analysis-to-portfolio dependency cycle
    Given xstockstrat-analysis already depends on xstockstrat-portfolio for watchlist reads
    When readiness decoration is added to the watchlist read path (GetWatchlistReadiness)
    Then xstockstrat-portfolio declares no AnalysisService client/stub and issues no outbound call to analysis
    And the root CLAUDE.md Inter-Service Dependencies graph gains no portfolio->analysis edge (stays acyclic)

  @AC-1 @FR-1 @regression @item-5 @feature-175
  Scenario: The dead getEnvBool is gone from the Go config packages
    Given the three Go services (trading, portfolio, marketdata)
    When their internal/config packages are inspected and built
    Then getEnvBool (and its suppressor and its dedicated unit test) no longer exist
    And each service still compiles, lints (golangci-lint), and passes its config-package tests

  # Changed by @feature-393 (ledger-go-port), operator-signed 2026-12-25: the ledger is Go.
  # Changed by @feature-395 (notify-go-port), operator-signed 2026-12-25: notify is Go.
  # Superseded by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-26: config, the last Node leaf, is Go, so the rule has no subject left; text intentionally not rewritten.
  @AC-2 @FR-2 @regression @item-6 @feature-175
  Scenario: The confirmed-dead propagation middleware is gone from the Node leaf services
    Given the config service
    When its src tree is inspected and built
    Then src/middleware/propagation.ts no longer exists
    And it still builds (tsc) and passes its tests
    And the identity service's propagation.ts is handled per the recorded design decision (deleted or
      documented as intentionally retained), never silently left in an undecided state

  # Changed by @feature-393 (ledger-go-port) and @feature-394 (identity-go-port), operator-signed 2026-12-25: the ledger and identity are Go.
  # Changed by @feature-395 (notify-go-port), operator-signed 2026-12-25: notify is Go.
  # Superseded by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-26: config, the last Node leaf, is Go, so the rule has no subject left; text intentionally not rewritten.
  @AC-3 @FR-3 @regression @item-7 @feature-175
  Scenario: The Node leaf type surface matches the Node 24 runtime
    Given the Node leaf service (config)
    When their package.json and lockfiles are inspected
    Then @types/node resolves to a ^24 major
    And each service typechecks (tsc via its build script — not only its test runner) and builds against it

  @AC-6 @FR-5 @feature-182
  Scenario: Docs no longer claim the readiness-materializer keys have no seed migration
    Given the analysis CLAUDE.md Config Keys table previously stated "No seed migration" for the analysis.readiness_materializer.* keys
    When feature 182 lands
    Then those four rows cite seed migration 027 instead of "No seed migration"
    And the config-governance per-feature registered-keys log records the four keys under feature 182
    And the ~5 other analysis.* / analysis.opportunity.* rows that still have no seed migration keep their "No seed migration" note unchanged

  @AC-3 @FR-2 @feature-205
  Scenario: Declared fundamental inputs round-trip on read
    Given formula "pe_value_score" has fundamental_inputs [PE_RATIO, PB_RATIO]
    When an author calls get_formula for "pe_value_score"
    Then the response carries fundamentalInputs = ["FUNDAMENTAL_METRIC_PE_RATIO", "FUNDAMENTAL_METRIC_PB_RATIO"] (camelCase key, enum NAME-strings, per MessageToDict)
    And the FormulaEditor shows both metrics as selected

  @AC-4 @FR-3 @feature-205
  Scenario: The fundamental-metric catalog is discoverable
    Given an author who has not read the proto
    When the author requests the available fundamental metrics via the MCP
    Then the response includes all 11 FundamentalMetric values with a human-readable meaning for each
    And the /insights fundamental-input picker offers the same 11 options

  @AC-7 @FR-6 @feature-205
  Scenario: An authored fundamentals formula behaves identically as a strategy component
    Given formula "pe_value_score" authored via the FormulaEditor with fundamental_inputs [PE_RATIO, PB_RATIO]
    When the same formula is used as a COMPONENT_KIND_CUSTOM_FORMULA in a strategy (feature 201)
    Then the strategy evaluator feeds it the same pe_ratio and pb_ratio snake_case data-keys
    And the component's numeric output equals the score test_formula returned for the identical input values

  # ─── Inter-service mutual TLS (feature 210) ───────────────────────────────
  # Platform-wide transport guarantee: every inter-service gRPC hop is mutually authenticated and
  # fail-closed. @AC-3 (per-RPC identity-scoped authz) was @descoped at design — no guarantee shipped,
  # not promoted. Provenance: @feature-210.

  @AC-1 @FR-1 @feature-210
  Scenario: A plaintext gRPC caller is refused in production configuration
    Given a backend gRPC server (e.g. xstockstrat-trading on :50051) configured for production mTLS enforcement
    When a client attempts a plaintext h2c connection presenting no client certificate
    Then the connection is refused at the TLS layer before any RPC is dispatched
    And no header trio (x-user-id / x-access-scope / x-trace-id) from that caller is honored

  @AC-2 @FR-1 @FR-2 @feature-210
  Scenario: A mutually-authenticated peer with a valid platform-issued identity is accepted
    Given xstockstrat-ui presenting a client certificate issued by the platform CA for its own service identity
    When it opens a gRPC channel to xstockstrat-trading, which verifies the client cert and presents its own server cert
    Then the handshake succeeds, both certs verify against the platform CA, and the RPC proceeds
    And the propagated x-user-id / x-access-scope / x-trace-id are honored on that authenticated channel

  @AC-4 @FR-4 @feature-210
  Scenario: mTLS is enforced identically in every environment; verification cannot be disabled
    Given docker-compose using dev certs from scripts/gen-dev-certs.sh (dev self-signed CA)
    When the stack is brought up locally
    Then inter-service gRPC works end to end over full mutual TLS for development
    And a service started without its MTLS_CERT/MTLS_KEY/MTLS_CA_CERT material fails to start (fail-closed)
    And no env var or flag exists in any configuration that disables peer verification or accepts plaintext
    And the production app spec loads production-CA certificates

  @AC-5 @FR-5 @feature-210
  Scenario: Header-propagation semantics are unchanged beneath mTLS
    Given an authenticated mTLS channel from xstockstrat-ui through xstockstrat-trading to xstockstrat-portfolio
    When a request carries x-user-id / x-access-scope / x-trace-id
    Then the trio is propagated across the hop exactly as before mTLS (Go interceptor / Python per-method / Node AsyncLocalStorage)
    And downstream ownership/scope checks observe the same values as before this feature

  @AC-6 @FR-6 @FR-3 @feature-210
  Scenario: A long-lived streaming RPC survives a certificate rotation
    Given an active WatchConfig (or StreamEvents) stream over mTLS
    When the platform rotates the relevant service certificate before its expiry
    Then existing streams continue or transparently re-establish without dropping data
    And new connections use the rotated certificate with no service downtime

  # ─── Private-by-default objects & template catalog (feature 224) ──────────
  # Cross-service guarantees: the SAN-bound system identity contract (analysis → indicators/ingest),
  # the strategy-template saga (analysis + indicators), reserved system slugs, the empty catalog, and
  # per-owner MCP bearer resolution (ingest + config). Single-service rules live in each service's
  # acceptance/private-by-default-templates.feature. Provenance: @feature-224.

  @AC-6 @FR-3 @FR-1 @feature-224
  Scenario: The fundamentals loop still runs the system scoring formula
    Given analysis.fundsignal.scoring_formula_id is set to system formula "d1ff5e6b-6d9c-589d-b95e-defd862c702b"
    When the fundamentals signal loop scores symbol "AAPL"
    Then ExecuteFormula for system formula "d1ff5e6b-6d9c-589d-b95e-defd862c702b" succeeds
    And indicators receives the ExecuteFormula call with x-user-id "system" and x-internal-caller "analysis-fundsignal"

  # Superseded by @feature-335 (operator-signed C-16 CHANGE): migrations now seed 9 formula, 14 strategy and 4 source
  # system templates, so the catalog is not empty after migration. Read this scenario as superseded by 335 @AC-22.
  @AC-15 @FR-7 @feature-224
  Scenario: Catalog starts empty after migration
    Given a database migrated from the pre-feature schema with 8 public formulas
    When "bob" calls ListTemplates
    Then the response contains 0 templates

  @AC-18 @FR-9 @feature-224
  Scenario: Strategy template instantiation deep-copies referenced formulas
    Given strategy template "tpl-meanrev" whose two components reference formula templates "tpl-zscore" and "tpl-er"
    When "bob" instantiates "tpl-meanrev"
    Then "bob" owns a new inactive, non-live strategy and 2 new private formulas copied from "tpl-zscore" and "tpl-er"
    And each strategy component's formula_id points to "bob"'s copies

  @AC-19 @FR-9 @feature-224
  Scenario: A failed deep copy leaves nothing behind
    Given strategy template "tpl-meanrev" whose second formula copy fails
    When "bob" instantiates "tpl-meanrev"
    Then the call fails
    And "bob" owns 0 new strategies and 0 new formulas visible via ListFormulas

  @AC-23 @FR-11 @feature-224
  Scenario: System special-cases are unchanged
    Given system formula "d1ff5e6b-6d9c-589d-b95e-defd862c702b" and "bob" owns live strategy "fundamentals_macd_blend"
    When an admin calls UpdateFormula on system formula "d1ff5e6b-6d9c-589d-b95e-defd862c702b"
    Then the call fails with PERMISSION_DENIED as before
    And "bob" calling ManageStrategy DEACTIVATE on "fundamentals_macd_blend" is refused as before

  @AC-26 @FR-6 @feature-224
  Scenario: System-owned fundamentals signals are visible to every user
    Given the fundamentals producer emitted a BUY signal for "MSFT" under a source owned by "system"
    And "bob" owns signal_eligible strategy "s-fund"
    When the live loop evaluates "s-fund" for "MSFT"
    Then the "system" signal for "MSFT" is consumed for "bob"
    And "bob" calling ManageSignalSource UPDATE on that system source fails with PERMISSION_DENIED

  @AC-32 @FR-12 @feature-224
  Scenario: Agent docs and strat-lab skill stay in parity with the tool contract
    Given the agent tool catalog includes "list_templates" and "instantiate_template"
    When docs/runbooks/mcp-tools.md and plugins/strat-lab/skills/backtest/SKILL.md are checked
    Then both list "list_templates" and "instantiate_template" and neither mentions "is_public" or "include_public"

  @AC-35 @FR-14 @feature-224 @feature-225
  Scenario: Two users with the same mcp_client slug use their own credentials
    Given "alice" and "bob" each own mcp_client source "acme-mcp" with bearers "tok-a" and "tok-b"
    When the ingest poller polls both sources
    Then the request for "alice"'s source carries "Authorization: Bearer tok-a" and "bob"'s carries "Bearer tok-b"
    And GetConfig, ListKeys and WatchConfig never return "tok-a" or "tok-b" in plaintext to any caller
    And with a global config secret under the same key alongside an owner's per-user one, ingest calls config "GetSecret" with that owner's "user_id" and sends the per-user value, not the global one

  @AC-36 @FR-4 @feature-224
  Scenario: System slugs are reserved in both directions
    Given a "system"-owned source "fundamentals" exists
    When "bob" calls ManageSignalSource REGISTER with slug "fundamentals"
    Then the call fails with ALREADY_EXISTS and no source owned by "bob" exists
    Given "bob" owns source "macro-feed" and analysis.fundsignal.source_slug is reconfigured to "macro-feed"
    When the fundamentals signal loop registers its system source
    Then the registration fails with FAILED_PRECONDITION
    And the cycle emits no signal and raises an ERROR notify alert naming slug "macro-feed"

  @AC-5 @FR-4 @regression @feature-196
  Scenario: deprecating a response field never changes the proto schema
    Given a deprecated proto field whose value is no longer populated in responses
    When the change ships
    Then no .proto field or enum value is removed and no reserved statement is added
    And buf breaking reports no change and the BSR module schema is unchanged

  @AC-3 @FR-6 @regression @feature-196
  Scenario: deprecated enum values stay defined
    Given a deprecated enum member (TIMEFRAME_*, ENVIRONMENT_DEV, VALUE_TYPE_FLOAT_MAP) with stored or wire values
    When a field is omitted from responses
    Then the enum member stays defined and [deprecated = true], and TIMEFRAME_1MIN is still emitted on streamed bars

  @AC-9 @FR-5 @regression @feature-196 @feature-390
  Scenario: request-only dead fields stay server-ignored
    Given a dead request-body field (user_id on owner-scoped requests, is_paper on RegisterBrokerAccount, or the deprecated operation string)
    When a service handles the request
    Then identity is resolved from headers and a new account's mode from the request's trading_mode (is_paper false with TRADING_MODE_PAPER registers a paper account), and no response carries the field

  # ─── Private-by-default enforce + contract (feature 225) ──────────────────
  # Platform migration tooling: the contract gate, refusing contract downs, replay-safe contract
  # up-files, and the db-migrate.sh contract-floor dirty guard. Single-service rules live in each
  # service's acceptance/private-by-default-enforce-contract.feature. Provenance: @feature-225.

  @AC-5 @FR-5 @feature-225
  Scenario: A contract migration whose expand file is not yet on main is rejected
    Given a PR adds "services/xstockstrat-analysis/migrations/027_contract_owner_dimension.up.sql" whose line 1 is "-- contract-of: services/xstockstrat-analysis/migrations/026_owner_dimension_templates.up.sql"
    And that expand file is not on "origin/main"
    When the "migration-contract-gate" CI job runs
    Then it exits non-zero naming "027_contract_owner_dimension.up.sql"

  @AC-6 @FR-5 @feature-225
  Scenario: A contract migration's down-file refuses to run
    Given analysis migration "027_contract_owner_dimension.up.sql" is applied
    When "migrate goto 26" is run for the analysis schema
    Then it exits non-zero with output containing "irreversible contract"
    And the analysis migration state is dirty
    And "analysis.backtest_runs.user_id" is still NOT NULL

  @AC-12 @FR-5 @feature-225
  Scenario: Contract up-files are replay-safe
    Given analysis 027 and ingest 014 have been applied once
    When "scripts/migration-rerun.py" replays the 224 expand and 225 contract up-files
    Then every replay succeeds, the contracted objects stay absent, and the N-1 trigger count is 0

  @AC-18 @FR-8 @feature-225
  Scenario: db-migrate refuses the force-0 replay for a dirty contract service
    Given analysis migration "027_contract_owner_dimension.up.sql" is applied
    And a refused "migrate goto 26" has left the analysis migration state dirty at version 26
    When "scripts/db-migrate.sh up" runs
    Then it exits non-zero with output naming "analysis" and "force 25"
    And the analysis migration state is still dirty at version 26
    And after "migrate force 25" for the analysis schema, "scripts/db-migrate.sh up" exits 0
    And the analysis migration state is clean at version 27 and "analysis.backtest_runs.user_id" is NOT NULL

  # Changed by @feature-318 (fix-migration-tooling-safety), operator-signed 2026-11-20 (C-16 CHANGE, 318 context.md O-3):
  # the guard no longer allows a force-0 recovery for any dirty state.
  @AC-19 @FR-8 @feature-225
  Scenario Outline: The dirty guard refuses every dirty state and names a recovery it can compute
    Given a migrations directory for schema "x" holding up-files <files>
    When the dirty guard evaluates "<version>"
    Then it exits <exit> and its output names "<names>"

    Examples:
      | files                                             | version    | exit | names                               |
      | 001, 002, 003, 005, 006                           | 5 (dirty)  | 3    | force 3                             |
      | 001, 002, 003, 005, 006                           | 1 (dirty)  | 3    | TRUNCATE public.x_schema_migrations |
      | 001, 002, 003, 005, 006                           | 4 (dirty)  | 2    | cannot compute recovery             |
      | (none)                                            | 5 (dirty)  | 2    | cannot compute recovery             |
      | 019, 020, 026, 027 (027 declares contract-of 026) | 20 (dirty) | 3    | force 19                            |

  @AC-1 @FR-1 @regression @feature-226
  Scenario Outline: A backend service exports traces over OTLP/HTTP to a path-prefixed gateway URL
    Given OTEL_ENABLED is "true"
    And OTEL_EXPORTER_OTLP_ENDPOINT is the receiver's base URL with path "/otlp"
    And OTEL_EXPORTER_OTLP_HEADERS is "<headers>"
    When the service initialises telemetry, records a span, and flushes on shutdown
    Then the receiver gets an HTTP POST to "/otlp/v1/traces"
    And the request carries the header "Authorization: Basic dGVzdDprZXk="

    Examples:
      | form    | headers                              |
      | raw     | Authorization=Basic dGVzdDprZXk=     |
      | encoded | Authorization=Basic%20dGVzdDprZXk%3D |

  @AC-3 @FR-3 @regression @feature-226
  Scenario: A failed trace export is visible in service logs
    Given OTEL_ENABLED is "true"
    And OTEL_EXPORTER_OTLP_ENDPOINT points at a receiver that rejects the export
    When the service flushes a span
    Then the service log contains an OTel export error

  @AC-4 @FR-4 @regression @feature-226
  Scenario: Local compose routes every service to the collector's OTLP/HTTP receiver
    Given the local docker-compose stack with OTEL_ENABLED "true"
    When any service's OTEL_EXPORTER_OTLP_ENDPOINT is read from docker-compose.yml
    Then it is "http://otel-collector:4318"

  # ─── setup-env produces a bootable .env (feature 218) ─────────────────────

  @AC-1 @regression @feature-218
  Scenario: A defaults-mode setup produces a .env that docker compose accepts
    Given no .env file exists at the repo root
    When the operator runs "python3 scripts/setup-env.py --defaults"
    Then the generated .env defines CONFIG_SECRETS_ENCRYPTION_KEY as 64 hex characters
    And the generated .env defines BROKER_ACCOUNTS_ENCRYPTION_KEY as 64 hex characters
    And "docker compose config" exits 0 using that .env

  @AC-2 @regression @feature-218
  Scenario: A generated .env carries none of the variables removed by feature 147
    Given no .env file exists at the repo root
    When the operator runs "python3 scripts/setup-env.py --defaults"
    Then the generated .env does not define ALPACA_API_KEY, ALPACA_API_SECRET or MCP_AGENT_SECRET

  # ─── Sector enum sentinel (feature 217) ───────────────────────────────────

  @AC-9 @FR-9 @feature-217
  Scenario: The Sector enum carries an unspecified sentinel
    Given the generated Sector proto enum
    When its zero value is inspected
    Then the zero value is SECTOR_UNSPECIFIED

  @AC-18 @FR-7 @feature-240
  Scenario: Rollout backfills fees to zero and seeds lifetime realized
    Given before migration "acc-1" has since-snapshot realized 450.00 and two confirmed offline orders
    And Alpaca account "alp-1" has one filled broker order
    When the feature's migrations are applied
    Then both "acc-1" orders have fees 0.00 and the "alp-1" order has no fees value
    And "acc-1" lifetime realized P&L is 450.00, fees_since_snapshot is 0.00, and fees_lifetime is 0.00

  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: ingest is Go.
  @AC-1 @FR-1 @regression @feature-244
  Scenario Outline: A stored zero is honoured by the Python config getters
    Given the <service> ConfigWatcher snapshot holds "<key>" as a <type> value <stored>
    When the watcher's <getter> reads "<key>" with default <default>
    Then it returns <stored>

    Examples:
      | service                | key                                     | type   | stored | getter    | default |
      | xstockstrat-analysis   | analysis.opportunity.signal_rank_weight | float  | 0.0    | get_float | 0.3     |
      | xstockstrat-analysis   | analysis.engine.alert_throttle_seconds  | int    | 0      | get_int   | 300     |
      | xstockstrat-analysis   | analysis.test.zero_string               | string | ""     | get_str   | "x"     |
      | xstockstrat-indicators | indicators.test.zero_int                | int    | 0      | get_int   | 7       |
      | xstockstrat-indicators | indicators.test.zero_float              | float  | 0.0    | get_float | 0.5     |
      | xstockstrat-indicators | indicators.test.zero_string             | string | ""     | get_str   | "x"     |
      | xstockstrat-ingest     | ingest.test.zero_int                    | int    | 0      | GetInt    | 7       |
      | xstockstrat-ingest     | ingest.test.zero_float                  | float  | 0.0    | GetFloat  | 0.5     |
      | xstockstrat-ingest     | ingest.test.zero_string                 | string | ""     | GetString | "x"     |

  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: ingest is Go.
  @AC-4 @FR-2 @regression @feature-244
  Scenario Outline: An unset or mismatched value still resolves to the coded default
    Given the <service> ConfigWatcher <state>
    When the watcher's <getter> reads "<key>" with default <default>
    Then it returns <default>

    Examples:
      | service                | state                                         | getter    | key                                      | default |
      | xstockstrat-analysis   | snapshot has no entry for the key             | get_float | analysis.backtest.default_commission_pct | 0.001   |
      | xstockstrat-analysis   | snapshot has no entry for the key             | get_int   | analysis.engine.alert_throttle_seconds   | 300     |
      | xstockstrat-analysis   | has received no snapshot                      | get_str   | analysis.test.unset_string               | "x"     |
      | xstockstrat-indicators | has received no snapshot                      | get_int   | indicators.test.unset_int                | 7       |
      | xstockstrat-indicators | snapshot holds the key as a string value "5"  | get_float | indicators.test.mismatched_float         | 0.5     |
      | xstockstrat-indicators | snapshot has no entry for the key             | get_str   | indicators.test.unset_string             | "x"     |
      | xstockstrat-ingest     | snapshot has no entry for the key             | GetString | ingest.test.unset_string                 | "x"     |
      | xstockstrat-ingest     | snapshot holds the key as a float value 2.5   | GetInt    | ingest.test.mismatched_int               | 7       |
      | xstockstrat-ingest     | snapshot has no entry for the key             | GetFloat  | ingest.test.unset_float                  | 0.5     |

  @AC-6 @FR-3 @regression @feature-244
  Scenario Outline: A trap-dependent site keeps the coded default for a stored zero
    Given "<key>" is stored as the <type> value <stored>
    When <service> resolves it for <site>
    Then the effective value is <effective>

    Examples:
      | service                | key                                              | type   | stored | site                                  | effective                 |
      | xstockstrat-ingest     | ingest.backfill.max_concurrent_chunks            | int    | 0      | the backfill chunk semaphore capacity | 3                         |
      | xstockstrat-ingest     | ingest.backfill.chunk_max_bars                   | int    | 0      | the chunk planner's bar cap           | 200000                    |
      | xstockstrat-ingest     | ingest.backfill.chunk_window_days                | int    | 0      | the chunk planner's window in days    | 90                        |
      | xstockstrat-ingest     | ingest.backfill.self_serve_max_range_days        | int    | 0      | the self-serve backfill range cap in days | 730                   |
      | xstockstrat-ingest     | ingest.mcp_client.poll_interval_seconds          | int    | 0      | the mcp_client poll loop              | 300                       |
      | xstockstrat-indicators | indicators.sandbox.timeout_ms                    | int    | 0      | ExecuteFormula                        | 5000                      |
      | xstockstrat-indicators | indicators.sandbox.memory_bytes                  | int    | 0      | ExecuteFormula                        | 134217728                 |
      | xstockstrat-indicators | indicators.sandbox.max_concurrent                | int    | 0      | the sandbox semaphore capacity        | 4                         |
      | xstockstrat-analysis   | analysis.engine.eval_interval_seconds            | int    | 0      | the live-loop sleep between cycles    | 60                        |
      | xstockstrat-analysis   | analysis.engine.max_strategies_per_cycle         | int    | 0      | the live-loop per-cycle pair budget   | 50                        |
      | xstockstrat-analysis   | analysis.engine.fundamentals_blend_strategy_id   | string | ""     | the blend-governed strategy id        | "fundamentals_macd_blend" |
      | xstockstrat-analysis   | analysis.strategy.default_cooldown_days          | int    | 0      | the default re-entry cooldown in days | 31                        |
      | xstockstrat-analysis   | analysis.scoring.shrinkage_days                  | int    | 0      | the headline-grade shrinkage k        | 250                       |
      | xstockstrat-analysis   | analysis.screener.max_duration_seconds           | int    | 0      | the ScreenSymbols deadline            | 120                       |
      | xstockstrat-analysis   | analysis.backtest.portfolio_position_weight      | float  | 0.0    | portfolio-mode sizing                 | 0.10                      |
      | xstockstrat-analysis   | analysis.backtest.detail_retention_per_strategy  | int    | 0      | backtest-detail retention             | 20                        |
      | xstockstrat-analysis   | analysis.opportunity.max_concurrent_bars_fetches | int    | 0      | the opportunity bars-fetch semaphore  | 2                         |
      | xstockstrat-analysis   | analysis.backtest.default_fill_model             | int    | 0      | a RunBacktest without fill_model      | FILL_MODEL_SAME_BAR_CLOSE |
      | xstockstrat-analysis   | analysis.backtest.max_range_days                 | int    | 0      | the RunBacktest range cap in days     | 730                       |
      | xstockstrat-analysis   | analysis.snapshot.indicator_timeout_ms           | int    | 0      | the snapshot indicator timeout in ms  | 500                       |
      | xstockstrat-analysis   | analysis.screener.max_universe_size              | int    | 0      | the ScreenSymbols universe cap        | 100                       |
      | xstockstrat-analysis   | analysis.opportunity.max_universe_size           | int    | 0      | the opportunity universe cap          | 100                       |
      | xstockstrat-analysis   | analysis.fundsignal.run_interval_hours           | int    | 0      | the fundsignal loop interval in hours | 24                        |
      | xstockstrat-analysis   | analysis.fundsignal.daily_call_budget            | int    | 0      | the fundsignal daily call budget      | 200                       |
      | xstockstrat-ingest     | ingest.mcp_client.request_timeout_seconds        | int    | 0      | the mcp_client per-call timeout       | 30                        |
      | xstockstrat-analysis   | analysis.strategy.max_concurrent_entry_backfill  | int    | 0      | the entry-backfill semaphore          | 4                         |
      | xstockstrat-analysis   | analysis.backtest.portfolio_max_concurrent       | int    | 0      | portfolio-mode max open positions     | 9                         |
      | xstockstrat-analysis   | analysis.series.max_concurrent_components        | int    | 0      | the series component semaphore        | 4                         |
      | xstockstrat-analysis   | analysis.opportunity.max_concurrent_candidates   | int    | 0      | the opportunity candidate semaphore   | 4                         |
      | xstockstrat-analysis   | analysis.compute.max_worker_threads              | int    | 0      | the compute thread pool size          | 4                         |
      | xstockstrat-analysis   | analysis.readiness_materializer.max_concurrent_bars_fetches | int | 0 | the materializer bars semaphore | 2                         |
      | xstockstrat-analysis   | analysis.screener.max_concurrent_formula_evals   | int    | 0      | the screener formula semaphore        | 4                         |
      | xstockstrat-analysis   | analysis.fundsignal.source_slug                  | string | ""     | the fundamentals source slug          | "fundamentals"            |
      | xstockstrat-analysis   | analysis.fundsignal.max_symbols_per_run          | int    | 0      | the fundsignal per-run symbol cap     | 200                       |
      | xstockstrat-analysis   | analysis.fundsignal.valid_days                   | int    | 0      | the fundsignal signal validity days   | 90                        |
      | xstockstrat-analysis   | analysis.snapshot.signal_timeout_ms              | int    | 0      | the snapshot signal timeout in ms     | 500                       |
      | xstockstrat-analysis   | analysis.patterns.indicator_bucket_count         | int    | 0      | the P&L-pattern indicator buckets     | 5                         |
      | xstockstrat-analysis   | analysis.opportunity.max_live_strategies_per_symbol | int | 0      | the per-symbol live attribution cap   | 5                         |
      | xstockstrat-analysis   | analysis.opportunity.max_live_only_symbols_per_compute | int | 0   | the live-only symbol cap per compute  | 20                        |
      | xstockstrat-analysis   | analysis.opportunity.max_live_held_symbols_per_compute | int | 0   | the held-symbol live cap per compute  | 20                        |
      | xstockstrat-analysis   | analysis.opportunity.live_only_cycle_max_days    | int    | 0      | the live-only rotation cycle bound    | 3                         |
      | xstockstrat-analysis   | analysis.opportunity.valid_window_hours          | int    | 0      | the opportunity validity window hours | 24                        |
      | xstockstrat-analysis   | analysis.opportunity.snooze_default_hours        | int    | 0      | the default snooze hours              | 24                        |
      | xstockstrat-analysis   | analysis.opportunity.read_db_budget_ms           | int    | 0      | the ListOpportunities DB read budget  | 20000                     |
      | xstockstrat-analysis   | analysis.opportunity.live_enrich_timeout_ms      | int    | 0      | the live-enrich timeout in ms         | 3000                      |

  # Promoted from feature 252 (fix-identity-ledger-test-suites): identity and ledger test-suite integrity.
  # Changed by @feature-393 (ledger-go-port), operator-signed 2026-12-25: the Go ledger leaves the Node harness rules; its cases are accounted for in docs/roadmap/features/393-ledger-go-port/ported-cases.tsv.
  # Changed by @feature-394 (identity-go-port), operator-signed 2026-12-25: identity is Go too (docs/roadmap/features/394-identity-go-port/ported-cases.tsv); notify takes its place in @AC-3..@AC-6, so the Node harness rules stay in force.
  # Changed by @feature-395 (notify-go-port), operator-signed 2026-12-25: notify is Go too (docs/roadmap/features/395-notify-go-port/ported-cases.tsv); config, the last Node service, takes its place in @AC-3..@AC-6.
  # Superseded by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-26: config is Go too (docs/roadmap/features/396-config-go-port/ported-cases.tsv), so @AC-3..@AC-6 have no Node service left; text intentionally not rewritten.
  @AC-3 @FR-3 @regression @feature-252
  Scenario Outline: an unloadable test subject fails the run instead of passing
    Given in services/<service>, the subject import in <test_file> points at the nonexistent module "<missing>"
    When "pnpm run test:coverage" runs in services/<service>
    Then the command exits non-zero
    And no test in <test_file> is reported as passed

    Examples:
      | service            | test_file                               | missing                              |
      | xstockstrat-config | src/__tests__/configServiceImpl.test.ts | ../grpc/configServiceImpl.missing.js |

  @AC-4 @FR-4 @regression @feature-252
  Scenario: the coverage gate measures the implementation
    Given each service's c8-wrapped "pnpm run test:coverage" run
    When "pnpm run test:coverage" runs in services/xstockstrat-config
    Then the config coverage report has a row with non-zero line coverage for configServiceImpl and for authz
    And "c8 check-coverage --lines 40", run in that service right after its run, exits 0 and the report shows a numeric All files % Lines of at least 40
    # Rows are matched by module name, whether c8 reports them under src/ or dist/.

  @AC-5 @FR-5 @feature-252
  Scenario Outline: existing tests still pass once they actually execute
    Given the tests in services/<service>/src/__tests__ on main-dev
    When "pnpm run test:coverage" runs in services/<service> after the fix
    Then the test summary reports 0 failed tests
    And no existing test is deleted, marked skip or todo, or has an assertion removed

    Examples:
      | service            |
      | xstockstrat-config |

  @AC-6 @FR-3 @regression @feature-252
  Scenario Outline: a compiled test whose compiled subject is missing fails instead of passing
    Given "tsc" has completed in services/<service>
    And "node --test --test-reporter=tap <compiled_test>" exits 0 with a "# pass" count above 0
    When <compiled_subject> is deleted and "node --test --test-reporter=tap <compiled_test>" runs again
    Then the command exits non-zero
    And the TAP summary reports "# pass 0"

    Examples:
      | service            | compiled_test                            | compiled_subject               |
      | xstockstrat-config | dist/__tests__/configServiceImpl.test.js | dist/grpc/configServiceImpl.js |

  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: ingest is Go. Its client stream reports every failure as an error value.
  @AC-5 @FR-3 @regression @feature-259
  Scenario Outline: A config watcher reconnects after a non-gRPC exception
    Given the <service> ConfigWatcher whose first WatchConfig stream <failure>
    And whose second WatchConfig stream yields a snapshot with version "v2"
    When the watcher runs
    Then WatchConfig is called a second time after a backoff
    And the watcher's snapshot version is "v2"

    Examples:
      | service    | failure                    |
      | analysis   | raises RuntimeError "boom" |
      | indicators | raises RuntimeError "boom" |
      | ingest     | returns the error "boom"   |

  # Changed by @feature-397 (ingest-go-port): the ingest row is gone. The Go watch loop has no exit: every stream end is logged and retried (@AC-5).
  @AC-8 @FR-3 @regression @feature-259
  Scenario Outline: A config watcher task that ends unexpectedly is retained and its exit is logged
    Given the <service> ConfigWatcher has started its watch task
    When the watch coroutine ends with RuntimeError "boom"
    Then an error naming the watch task and "boom" is logged

    Examples:
      | service    |
      | analysis   |
      | indicators |

  # ─── Database TLS fail-closed (feature 266) ───────────────────────────────
  # Node backends and the UI audit route never connect to a TLS database without verifying the certificate. Provenance: @feature-266.

  # Changed by @feature-393, @feature-394 and @feature-395: the ledger, identity and notify are Go; behavior unchanged (wording only, beyond the signed CHANGE list — session-approved).
  # Changed by @feature-396: config is Go; behavior unchanged (wording only).
  @AC-1 @FR-1 @feature-266
  Scenario Outline: A Node or direct-database Go backend refuses to boot against a TLS database with no CA configured
    Given DATABASE_URL is "postgres://u:p@db.example:25060/xstockstrat?sslmode=require"
    And DATABASE_CA_CERT is unset
    When <service> starts
    Then it exits non-zero before serving gRPC
    And it logs that DATABASE_CA_CERT is required for a TLS database connection

    Examples:
      | service               |
      | xstockstrat-ledger    |
      | xstockstrat-config    |
      | xstockstrat-identity  |
      | xstockstrat-notify    |

  # Changed by @feature-393, @feature-394 and @feature-395: the ledger, identity and notify are Go; behavior unchanged (wording only, beyond the signed CHANGE list — session-approved).
  # Changed by @feature-396: config is Go; behavior unchanged (wording only).
  @AC-2 @FR-2 @feature-266
  Scenario Outline: A Node or direct-database Go backend verifies the database certificate when a CA is configured
    Given DATABASE_URL is "postgres://u:p@db.example:25060/xstockstrat?sslmode=require"
    And DATABASE_CA_CERT holds a CA that did not sign the server's certificate
    When <service> starts
    Then the database connection is rejected with a certificate verification error
    And it exits non-zero and logs the certificate verification error

    Examples:
      | service               |
      | xstockstrat-ledger    |
      | xstockstrat-config    |
      | xstockstrat-identity  |
      | xstockstrat-notify    |

  @AC-5 @FR-5 @feature-266
  Scenario Outline: Every deployed component that reaches the database directly is given the CA
    Given the DigitalOcean app spec <spec>
    Then every component with DATABASE_URL among xstockstrat-ledger, xstockstrat-config, xstockstrat-identity, xstockstrat-notify and xstockstrat-ui also has DATABASE_CA_CERT bound to "${xstockstrat.CA_CERT}"

    Examples:
      | spec              |
      | .do/app.yaml      |
      | .do/app.dev.yaml  |

  @AC-1 @FR-1 @FR-3 @regression @feature-250
  Scenario: Every alert rule queries a metric series or log stream that some workload produces
    Given the provisioned alert rules in packages/otel/alerts/alert-rules.yaml
    And the produced-signal set: the metric names and log streams exported by the 12 runtimes or the collector, plus the metric names that a Grafana-side span-metrics path derives from exported traces, admitted only with recorded evidence (design.md) that the path returns those series for the stack
    And today that set holds no PromQL metric name and no Loki log stream, because the runtimes export traces only (feature 226)
    When each alert rule's PromQL and LogQL query is checked against that set
    Then every PromQL metric name the rule queries, including "rpc_server_duration_milliseconds_count" and "rpc_server_duration_milliseconds_bucket" if still present, is in the produced set
    And every LogQL stream selector the rule queries, including {service_name="analysis"} of "xstk-analysis-no-scoring" if still present, matches a log stream in the produced set

  @AC-2 @FR-2 @FR-3 @regression @feature-250
  Scenario: Every dashboard query targets a metric series or log stream that some workload produces
    Given the dashboards in packages/otel/dashboards/
    And the same produced-signal set as AC-1
    When each panel query and template-variable query is checked against that set
    Then no query references a PromQL metric name outside the produced set
    And every LogQL stream selector, including those of the LogQL panels in signal-pipeline-throughput.json, infrastructure.json, service-health.json and trading-service.json if still present, matches a log stream in the produced set

  @AC-3 @FR-4 @regression @feature-250
  Scenario: The observability docs list only the signals actually exported
    Given the FR-4 docs: docs/setup/grafana-cloud.md, docs/setup/CLAUDE.md, docs/patterns/observability.md, docs/launch-pdfs/product-features.md, packages/otel/alerts/README.md, packages/otel/dashboards/README.md, the packages/otel/otel-collector-config.yaml header comment, packages/otel/CLAUDE.md and packages/otel/docs/context-constitution.md
    And any other doc under docs/ or packages/otel/ outside docs/roadmap/ and docs/reports/
    When each states which OTLP signals the workloads emit, or which series or datasources the provisioned alerts and dashboards read
    Then each signal type it says a workload emits (traces, metrics, logs) has an exporter in every runtime's telemetry module, or the claim is scoped to the workloads that have one
    And each metric series, log stream or datasource it says an alert or dashboard reads is in, or holds, the produced-signal set of AC-1
    And docs/setup/grafana-cloud.md does not state that every workload "emits traces, metrics, and logs via OTLP" while no runtime exports metrics or logs

  # ─── otel metrics + logs export (feature 274) ──────────────────────────────
  # Feature 274 extends 226 @AC-1 (traces) to metrics and logs, and supersedes parts of 250:
  #  - 250 @AC-1/@AC-2: only their Given sentence "that set holds no PromQL metric name and no Loki log
  #    stream" is stale; their Then clauses are preserved and extended by 274 @AC-8 and @AC-14.
  #  - 250 @AC-3 is CHANGED by 274 @AC-9 (operator-signed C-16 CHANGE, 274 context.md R1 gate, 2026-10-21):
  #    the docs now state three signals. Read the 250 scenario as superseded by 274 @AC-9.

  @AC-2 @FR-2 @regression @feature-274
  Scenario Outline: Every gRPC backend records the server duration histogram with its status code
    Given <service> runs with OTEL_ENABLED="true"
    When a client calls one of its unary RPCs and the handler returns gRPC status NOT_FOUND (5)
    Then the next metric export contains a histogram data point for that method with rpc.grpc.status_code=5
    And in Grafana Cloud the series rpc_server_duration_milliseconds_count{service_name="<name>",rpc_grpc_status_code="5"} increases by 1
    And rpc_server_duration_milliseconds_bucket{service_name="<name>"} exists, which is the same series name the alert rules and dashboards query

    Examples:
      | service                | name        |
      | xstockstrat-trading    | trading     |
      | xstockstrat-portfolio  | portfolio   |
      | xstockstrat-marketdata | marketdata  |
      | xstockstrat-indicators | indicators  |
      | xstockstrat-ingest     | ingest      |
      | xstockstrat-analysis   | analysis    |
      | xstockstrat-ledger     | ledger      |
      | xstockstrat-identity   | identity    |
      | xstockstrat-notify     | notify      |
      | xstockstrat-config     | config      |

  @AC-8 @FR-6 @regression @feature-274
  Scenario: Restored alert rules query only produced series
    Given feature 250 has merged and this feature restores xstk-error-rate-high, xstk-p99-latency-high and the re-derived analysis scoring-stall rule
    When scripts/check-otel-produced-signals.py runs in CI
    Then it exits 0
    And adding a rule that queries the unproduced metric "rpc_client_bogus_total" makes it exit non-zero

  @AC-9 @FR-7 @regression @feature-274
  Scenario: Docs state the three exported signals
    Given docs/patterns/observability.md and docs/setup/grafana-cloud.md after this feature
    When an operator reads the signal list
    Then both list traces, metrics and logs with the endpoints "/v1/traces", "/v1/metrics" and "/v1/logs"
    And the root findings row for "metrics and logs are never sent" is marked RESOLVED (feature 274)
    And the PLAT-3 row of docs/context-constitution.md names the "/v1/metrics" and "/v1/logs" exporters
    And OTEL-1 and OTEL-2 in packages/otel/docs/context-constitution.md name rpc_server_duration_milliseconds and the service_name Loki stream as produced
    And packages/otel/CLAUDE.md and the packages/otel findings row for the unproduced RPC metric state the signals as produced

  # AC-1 and AC-10 sample one runtime per language; AC-2 exercises metric export on all 10 gRPC backends.

  @AC-10 @FR-1 @regression @feature-274
  Scenario Outline: Each runtime language exports metrics with its resource attributes
    Given <service> runs with OTEL_ENABLED="true", SERVICE_NAME="<name>" and APPLICATION_ENV="staging"
    When one metric export interval elapses
    Then the collector receives a POST to "/v1/metrics" whose resource has service.name="<name>", deployment.environment="staging" and platform="xstockstrat"

    Examples:
      | service                | name       |
      | xstockstrat-indicators | indicators |
      | xstockstrat-agent      | agent      |
      | xstockstrat-notify     | notify     |
      | xstockstrat-ui         | ui         |

  # Changed by @feature-394, operator-signed 2026-12-25: identity logs through log/slog; so does notify (@feature-395), and config carries the winston row.
  @AC-11 @FR-3 @regression @feature-274
  Scenario Outline: Each runtime language bridges its logger to OTLP with trace correlation
    Given <service> runs with OTEL_ENABLED="true"
    When it logs a WARN record through <logger> inside an active server span
    Then the collector receives a POST to "/v1/logs" containing that record with severity WARN
    And the record's trace_id equals the active span's trace_id

    Examples:
      | service                | logger           |
      | xstockstrat-trading    | log/slog         |
      | xstockstrat-agent      | Python logging   |
      | xstockstrat-identity   | log/slog         |
      | xstockstrat-notify     | log/slog         |
      | xstockstrat-config     | winston          |
      | xstockstrat-ui         | the server logger |

  @AC-14 @FR-6 @regression @feature-274
  Scenario: Restored mute timing and dashboards reference only produced series
    Given feature 250 has merged and this feature's packages/otel assets are applied
    When packages/otel/alerts/ and packages/otel/dashboards/*.json are inspected
    Then the mute timing "outside-us-market-hours" exists and is referenced by the re-derived analysis scoring-stall rule
    And the service-health dashboard's $service variable queries rpc_server_duration_milliseconds_count
    And scripts/check-otel-produced-signals.py reports 0 panel exprs targeting an unproduced series

  # Added by /sdd-design (2026-10-21, design.md § Acceptance additions)

  @AC-15 @FR-2 @regression @feature-274
  Scenario: Python and Node RPC recorders satisfy the shared status vectors
    Given scripts/testdata/rpc-status-vectors.json with vectors "ok", "abort NOT_FOUND", "unhandled ValueError", "bare Exception", "node error without code", "node string code" and "ERROR status only"
    When each vector's span is ended through the Python recorder and through the Node recorder
    Then each recorded rpc.grpc.status_code equals the vector's expected code (0, 5, 2, 2, 2, 2, 2)
    And every histogram data point uses bucket boundaries [0,5,10,25,50,75,100,250,500,750,1000,2500,5000,7500,10000]

  @AC-17 @FR-6 @regression @feature-274
  Scenario: The guard pins the proto-derived stream exclusion on every restored selector
    Given packages/otel/alerts/alert-rules.yaml restored by this feature
    When a rule's rpc_server_duration_milliseconds_sum selector omits the rpc_method stream matcher
    Then scripts/check-otel-produced-signals.py exits non-zero
    And adding "rpc StreamFoo(Req) returns (stream Resp);" to a proto without updating the matcher also makes it exit non-zero

  @AC-19 @FR-1 @regression @feature-274
  Scenario Outline: Metrics and logs honour the path-prefixed gateway and both header forms
    Given <service> runs with OTEL_ENABLED="true", OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>/otlp" and OTEL_EXPORTER_OTLP_HEADERS="<headers>"
    When it records one metric and one log record and exports
    Then the receiver gets POST "/otlp/v1/metrics" and POST "/otlp/v1/logs", each with Authorization "Basic dGVzdDprZXk="

    Examples:
      | service                | headers                                  |
      | xstockstrat-trading    | Authorization=Basic dGVzdDprZXk=         |
      | xstockstrat-analysis   | Authorization=Basic%20dGVzdDprZXk%3D     |
      | xstockstrat-ledger     | Authorization=Basic dGVzdDprZXk=         |
      | xstockstrat-ui         | Authorization=Basic%20dGVzdDprZXk%3D     |

  @AC-6 @FR-4 @feature-283
  Scenario: The tool count is unchanged and its surfaces agree
    When the tool-count statements (tools.py, CLAUDE.md, mcp-tools.md, copilot.ts, remove-agent-postgres-mcp.feature and the AgentService.ListTools catalog) are read
    Then every statement states the count 45 (in words or digits) and the registered tool count is 45

  @AC-10 @FR-4 @feature-283
  Scenario: The score operation is documented in the runbook and the strat-lab skill
    When docs/runbooks/mcp-tools.md and plugins/strat-lab/skills/backtest/SKILL.md are read
    Then both describe manage_strategy operation "score" including its side effects, and the documented operations equal the tool's accepted operations

  @AC-1 @FR-1 @feature-278
  Scenario: A key seeded bare but read dotted is reported as a form mismatch
    Given a config migration seeds namespace "ingest" with key "mcp_client.request_timeout_seconds"
    And ingest code reads the key "ingest.mcp_client.request_timeout_seconds"
    When the wiring check runs
    Then it reports one finding of kind "form-mismatch" naming both strings

  @AC-2 @FR-1 @feature-278
  Scenario: A seeded key that no code reads is reported as unread
    Given a config migration seeds namespace "ledger" with key "stream.notify_enabled"
    And no service code reads "stream.notify_enabled" or "ledger.stream.notify_enabled"
    When the wiring check runs
    Then it reports one finding of kind "seeded-unread" for "ledger" "stream.notify_enabled"

  @AC-3 @FR-1 @feature-278
  Scenario: A key that code reads but no migration seeds is reported as unseeded
    Given ingest code reads the key "ingest.backfill.retry_on_failure"
    And no config migration seeds it
    When the wiring check runs
    Then it reports one finding of kind "read-unseeded" for "ingest.backfill.retry_on_failure"

  @AC-4 @FR-2 @feature-278
  Scenario: An execute step that seeds a key is not marked done while its key has a finding
    Given a "config" step declares the key "analysis.fundsignal.enabled"
    And the wiring check reports a finding for "analysis.fundsignal.enabled"
    When /sdd-execute validates the step
    Then the step stays not-done
    And the output names the finding and the key

  @AC-5 @FR-2 @feature-278
  Scenario: A step that touches no config key is not blocked by unrelated findings
    Given the wiring check reports a finding for "ledger.stream.notify_enabled"
    And an execute step changes only a Go handler and declares no config key
    When /sdd-execute validates the step
    Then the step is marked done

  @AC-6 @FR-3 @feature-278
  Scenario: An impl-spec with a config key but no reader step fails review
    Given a product spec lists the config key "analysis.fundsignal.enabled"
    And its implementation spec has no step naming the reader file and symbol for that key
    When /sdd-review reviews the implementation spec
    Then the review reports a failing finding for "analysis.fundsignal.enabled" requiring a reader step and a snapshot-built test

  @AC-7 @FR-4 @feature-278
  Scenario: CI fails on a new finding that is not in the baseline
    Given the baseline lists every finding recorded in feature 277's sweep, including its 18 form mismatches, each with an owner
    And a pull request seeds a key that no code reads
    When the CI wiring-check job runs
    Then the job fails and names the new finding

  @AC-8 @FR-4 @feature-278
  Scenario: A baseline entry without an owner is rejected
    Given a baseline entry for "ledger" "stream.notify_enabled" that names no owning defect or feature
    When the CI wiring-check job runs
    Then the job fails and names the entry

  @AC-9 @FR-1 @feature-278
  Scenario: A read whose key is built at runtime is reported, not skipped
    Given analysis code reads a config key built with the expression f"analysis.{name}.enabled" where "name" is a function parameter
    And no baseline entry or annotation names the key set
    When the wiring check runs
    Then it reports one finding of kind "dynamic-read" naming the file and symbol

  @AC-10 @FR-2 @feature-278
  Scenario: A migration that inserts a config row triggers the check
    Given an execute step adds a migration inserting key "analysis.fundsignal.enabled" into "config.config_values"
    And the step is not typed "config"
    And the wiring check reports a finding for "analysis.fundsignal.enabled"
    When /sdd-execute validates the step
    Then the step stays not-done
    And the output names the check result for that key

  @AC-11 @FR-3 @feature-278
  Scenario: An impl-spec reader step without a snapshot-built test fails review
    Given an implementation spec names the reader file and symbol for "analysis.fundsignal.enabled"
    And no test builds a config snapshot from the seeded key and asserts the reader returns the seeded value
    When /sdd-review reviews the implementation spec
    Then the review reports a failing finding for "analysis.fundsignal.enabled" requiring a snapshot-built test

  # Feature 286 (sops-secrets-migration): deploy-time secrets come from per-environment SOPS files; @AC-24 extends @AC-8 @feature-147.

  @AC-1 @FR-1 @FR-2 @feature-286
  Scenario: Each environment key decrypts only its own file
    Given secrets/staging.enc.yaml and secrets/production.enc.yaml produced by the bootstrap
    And the staging SOPS_AGE_KEY and the production SOPS_AGE_KEY
    When "sops -d secrets/production.enc.yaml" runs with only the staging key
    Then it exits non-zero with stderr containing "identity did not match any of the recipients" and no value is printed
    And "sops -d secrets/staging.enc.yaml" with only the staging key exits 0
    And each file's sops.age metadata lists exactly 2 recipients: the env key and SOPS_OPERATOR_AGE_RECIPIENT

  @AC-2 @FR-1 @FR-3 @FR-4 @feature-286
  Scenario: Keys land in exactly one of common, digitalocean, homelab
    Given DEV_JWT_SECRET="jwt-do", DO_DEV_PROJECT_ID="proj-9", and the staging env secret TS_AUTHKEY="tskey-x"
    When the bootstrap runs for staging
    Then the decrypted file has common.JWT_SECRET="jwt-do" and digitalocean.PROJECT_ID="proj-9"
    And the file has no homelab namespace, and "tskey-x" appears nowhere in it
    And DIGITALOCEAN_ACCESS_TOKEN, GH_PAT, BUF_TOKEN and any APP_ID appear in no namespace

  @AC-20 @FR-4 @FR-5 @feature-286
  Scenario: Bootstrap seeds only common and digitalocean
    Given the staging environment holds homelab secrets TS_AUTHKEY and APP_ENV
    When the bootstrap runs for staging
    Then the job succeeds and the decrypted file's top-level keys are exactly "common" and "digitalocean"

  @AC-5 @FR-4 @FR-7 @feature-286
  Scenario: The homelab APP_ENV is rendered so compose reads every value literally
    Given homelab.app_env = {APP_URL: "https://x.example", DB_PASSWORD: "p$w #1 \"x\""} and common.JWT_SECRET="j$t"
    When deploy-homelab.yml renders the release .env for staging
    Then `docker compose config` resolves DB_PASSWORD to exactly "p$w #1 \"x\"" and JWT_SECRET to exactly "j$t"
    And common keys are rendered after app_env keys

  @AC-6 @FR-5 @feature-286
  Scenario: Bootstrap never leaks plaintext and fails on a missing required value
    Given PROD_JWT_SECRET is unset and no other source holds it
    When the bootstrap runs for production
    Then the job fails with "JWT_SECRET is required but missing" before any commit or push
    And no plaintext value appears in the job log, any uploaded artifact, or the runner cache

  @AC-7 @FR-5 @feature-286
  Scenario: Successful bootstrap opens a single PR to main-dev
    Given both matrix jobs succeed
    When the bootstrap finishes
    Then branch chore/sops-bootstrap contains .sops.yaml, secrets/staging.enc.yaml and secrets/production.enc.yaml
    And one PR from chore/sops-bootstrap targets main-dev, authored with GH_PAT
    And every value in the committed files starts with "ENC[AES256_GCM,"

  @AC-8 @FR-6 @feature-286
  Scenario: DO deploy with no SOPS file yet behaves exactly as today
    Given secrets/staging.enc.yaml does not exist and DEV_JWT_SECRET="jwt-gh"
    When deploy-dev.yml deploys staging
    Then the substituted app spec carries JWT_SECRET "jwt-gh"
    And the step summary lists "JWT_SECRET: github" for every key

  @AC-9 @FR-6 @feature-286
  Scenario: DO deploy prefers SOPS and falls back per key
    Given secrets/production.enc.yaml has common.JWT_SECRET="jwt-sops" and no SENDGRID_API_KEY
    And PROD_JWT_SECRET="jwt-gh" and PROD_SENDGRID_API_KEY="sg-gh"
    When deploy-prod.yml deploys production
    Then the app spec carries JWT_SECRET "jwt-sops" and SENDGRID_API_KEY "sg-gh"
    And the step summary lists "JWT_SECRET: sops" and "SENDGRID_API_KEY: github"
    And the log shows "***" wherever either value would appear

  @AC-10 @FR-6 @feature-286
  Scenario: DO deploy fails closed only when a required key is in neither store
    Given CONFIG_SECRETS_ENCRYPTION_KEY is in neither secrets/staging.enc.yaml nor DEV_CONFIG_SECRETS_ENCRYPTION_KEY
    When deploy-dev.yml deploys staging
    Then the job fails with "CONFIG_SECRETS_ENCRYPTION_KEY is in neither SOPS nor the GitHub secrets"
    And the DO app's active deployment ID is unchanged after the run

  @AC-11 @FR-6 @FR-9 @feature-286
  Scenario: Prod bring-up resolves secrets the same way
    Given secrets/production.enc.yaml has common.JWT_SECRET="jwt-sops"
    When prod-up.yml runs with no existing prod app
    Then the rendered spec at $RUNNER_TEMP/app.yaml carries JWT_SECRET "jwt-sops"

  @AC-12 @FR-7 @feature-286
  Scenario: Homelab deploy no longer touches 1Password
    Given secrets/staging.enc.yaml has common.MTLS_CA and the full homelab namespace
    When deploy-homelab.yml deploys staging
    And OP_SERVICE_ACCOUNT_TOKEN is unset for the staging environment
    Then the deploy succeeds and the VM reports the new release as healthy
    And the step summary lists "sops" for TS_AUTHKEY, DEPLOY_SSH_KEY, DEPLOY_KNOWN_HOSTS, APP_ENV and MTLS_CA
    And the release .env passed to the VM contains APP_URL from homelab.app_env

  @AC-13 @FR-7 @feature-286
  Scenario: Homelab deploy falls back to the GitHub environment secret per key
    Given secrets/staging.enc.yaml lacks homelab.DEPLOY_KNOWN_HOSTS and the env secret DEPLOY_KNOWN_HOSTS is set
    When deploy-homelab.yml deploys staging
    Then the step summary lists "DEPLOY_KNOWN_HOSTS: github" and the deploy proceeds

  @AC-17 @FR-11 @feature-286
  Scenario: Deploy targets the app resolved by spec name, even after a prod recreate
    Given prod-up.yml recreated the prod app, so "xstockstrat-production" now has ID "app-new"
    And the legacy secret DO_PROD_APP_ID still holds the deleted ID "app-old"
    When deploy-prod.yml deploys production
    Then app "app-new" receives the new deployment, and the step summary shows "app: xstockstrat-production → app-new"

  @AC-21 @FR-11 @feature-286
  Scenario: Deploy fails closed when the app name does not resolve to exactly one app
    Given no DigitalOcean app named "xstockstrat-staging" exists
    When deploy-dev.yml deploys staging
    Then the job fails with "expected exactly 1 app named xstockstrat-staging, found 0"
    And no app is updated

  @AC-18 @FR-10 @FR-7 @feature-286
  Scenario: Homelab mints its mTLS leaves from the shared common CA
    Given common.MTLS_CA="caDO" in secrets/staging.enc.yaml
    When deploy-homelab.yml builds the release .env for staging
    Then MTLS_CA_CERT in the release .env is the CA certificate decoded from "caDO"

  @AC-14 @FR-8 @feature-286
  Scenario: Runbook covers the full operator lifecycle
    Given docs/runbooks/sops-secrets.md
    When an operator follows it from scratch
    Then it has sections for key generation, environment setup, bootstrap, local edit, rotation, adding a key and legacy-secret removal
    And every command is macOS/Homebrew-compatible (brew install sops age)

  @AC-15 @FR-5 @feature-286
  Scenario: Bootstrap refuses to overwrite an existing SOPS file without force
    Given secrets/staging.enc.yaml exists on main-dev
    When the bootstrap is dispatched with force=false
    Then the staging job fails with "secrets/staging.enc.yaml already exists; re-run with force=true to overwrite"
    And no branch is pushed

  @AC-16 @FR-9 @feature-286
  Scenario: Prod bring-up injects the full key set including VAPID and mTLS
    Given secrets/production.enc.yaml has common.VAPID_PUBLIC_KEY="BPub" and common.MTLS_CA set
    When prod-up.yml runs with no existing prod app
    Then the rendered spec at $RUNNER_TEMP/app.yaml contains "BPub" and no "YOUR_PROD_VAPID_" or "YOUR_PROD_MTLS_" placeholder remains

  @AC-22 @FR-6 @feature-286
  Scenario: A same-named environment secret cannot shadow the DigitalOcean fallback
    Given secrets/staging.enc.yaml does not exist, DEV_MTLS_CA="caDO", and the staging environment holds a secret MTLS_CA="caOther"
    When deploy-dev.yml deploys staging
    Then the minted leaves verify against the CA decoded from "caDO"
    And the step summary lists "MTLS_CA: github"

  @AC-23 @FR-4 @FR-7 @feature-286
  Scenario: Homelab app_env may not carry a common key
    Given secrets/staging.enc.yaml has common.JWT_SECRET="jwt-do" and homelab.app_env.JWT_SECRET="jwt-x"
    When deploy-homelab.yml resolves staging
    Then the job fails with "homelab.app_env must not contain common key JWT_SECRET"
    And neither value appears in the log

  @AC-24 @FR-6 @FR-9 @feature-286
  Scenario: MCP_AGENT_SECRET stays absent from every new deploy-secret surface
    Given scripts/do-render-app-spec.py, scripts/sops_secrets.py, .github/workflows/sops-bootstrap.yml and secrets/*.enc.yaml exist and scripts/do-inject-prod-secrets.py is deleted
    When the repository is searched for "MCP_AGENT_SECRET"
    Then there are no matches in any of those files, the deploy workflows, prod-up.yml or .do/app*.yaml

  @AC-1 @regression @feature-288
  Scenario: A superseded deployment ends the wait loop immediately instead of timing out
    Given the deployment being waited on reports phase SUPERSEDED
    When the "Wait for deployment" step polls it
    Then the step exits on that poll, well before the 60-iteration timeout, and does not print the timeout message

  @AC-2 @regression @feature-288
  Scenario: Two quick pushes to main-dev deploy the same app one at a time
    Given two pushes to main-dev land within a minute
    When both "Deploy dev" runs reach the deploy job
    Then the second run's deploy job waits for the first to finish before it starts, and neither run is red

  @AC-1 @regression @feature-287
  Scenario: A rendered app spec is attached to the database cluster's VPC
    Given cluster "xstockstrat" has private network UUID "d7afff57-f807-4893-9fbf-20fff8bb82dd"
    When the deploy workflow renders .do/app.yaml or .do/app.dev.yaml with that VPC ID
    Then the rendered spec has a top-level "vpc" block whose "id" is "d7afff57-f807-4893-9fbf-20fff8bb82dd"

  @AC-2 @regression @feature-287
  Scenario: Rendering fails closed when the VPC ID cannot be resolved
    Given the VPC ID lookup returns an empty value
    When the deploy workflow renders an app spec
    Then rendering fails with an error naming the unfilled VPC placeholder
    And no spec without a "vpc" block is sent to doctl

  @AC-3 @regression @feature-287
  Scenario: prod-up makes the new app a trusted source of the cluster
    Given "Prod — bring up" has just created app "<new id>"
    When the workflow continues after "doctl apps create"
    Then it appends the firewall rule "app:<new id>" to cluster "xstockstrat"

  @AC-4 @regression @feature-287
  Scenario: prod-down removes the trusted source it added
    Given app "xstockstrat-production" exists with a cluster firewall rule "app:<its id>"
    When "Prod — tear down" runs
    Then the firewall rule for "app:<its id>" is removed and the cluster itself is untouched

# Feature 279 (homelab-compose-deploy): homelab compose deploy target, Go health probe, migrator ahead rule.

  @AC-1 @FR-1 @feature-279
  Scenario: The release .env pins every image by digest and the compose file renders without a build or a bind mount
    Given a release .env with IMAGE_TRADING=ghcr.io/davcs86/xstockstrat/xstockstrat-trading@sha256:<64 hex> and the other 12 IMAGE_* lines
    When "docker compose --env-file .env -f deploy/homelab/compose.yml config" runs
    Then it exits 0 with 13 services, every image ends in "@sha256:<64 hex>", and no service has a "build" or a "volumes" key

  @AC-2 @FR-1 @feature-279
  Scenario: A missing required value fails the render instead of starting a half-configured stack
    Given a release .env with no DB_PASSWORD line
    When "docker compose config" runs on deploy/homelab/compose.yml
    Then it exits non-zero with "required variable DB_PASSWORD is missing a value"

  @AC-3 @FR-2 @feature-279
  Scenario: Only the UI and the agent publish ports, and every long-running service is health-checked
    Given the rendered homelab compose file
    When its published ports and healthchecks are listed
    Then the published ports are exactly 3000 (xstockstrat-ui) and 9000 (xstockstrat-agent)
    And every service except db-migrator has a healthcheck

  @AC-4 @FR-3 @feature-279
  Scenario: Stateless services go through PgBouncer and LISTEN/NOTIFY services connect directly, for staging
    Given TARGET_ENV=staging and DB_PASSWORD=pw in APP_ENV
    When the release .env is built and the compose file rendered
    Then xstockstrat-trading has DATABASE_URL "postgresql://xstockstrat_staging:pw@db.ts.natanddavehouse.com:6432/xstockstrat-staging?sslmode=require" and DB_PGBOUNCER "true"
    And xstockstrat-config has DATABASE_URL "postgresql://xstockstrat_staging:pw@db.ts.natanddavehouse.com:5432/xstockstrat-staging?sslmode=require" and no DB_PGBOUNCER

  # Extended by @feature-393, @feature-394 and @feature-395: Examples rows ledger, identity and notify.
  # Extended by @feature-397: Examples row ingest.
  # Extended by @feature-396: Examples row config.
  @AC-6 @FR-5 @feature-279
  Scenario Outline: The Go healthcheck succeeds against its own SERVING health service over mTLS
    Given a <service> server on 127.0.0.1 presenting the "<service>" leaf and reporting SERVING
    When "service healthcheck" runs with the same MTLS_CERT, MTLS_KEY and MTLS_CA_CERT
    Then it exits 0

    Examples:
      | service                |
      | xstockstrat-trading    |
      | xstockstrat-portfolio  |
      | xstockstrat-marketdata |
      | xstockstrat-ledger     |
      | xstockstrat-identity   |
      | xstockstrat-ingest     |
      | xstockstrat-notify     |
      | xstockstrat-config     |

  # Extended by @feature-393, @feature-394 and @feature-395: Examples rows ledger, identity and notify.
  # Extended by @feature-397: Examples row ingest.
  # Extended by @feature-396: Examples row config.
  @AC-7 @FR-5 @feature-279
  Scenario Outline: The Go healthcheck fails while the server reports NOT_SERVING
    Given a <service> server on 127.0.0.1 reporting NOT_SERVING
    When the healthcheck probe runs
    Then it exits 1

    Examples:
      | service                |
      | xstockstrat-trading    |
      | xstockstrat-portfolio  |
      | xstockstrat-marketdata |
      | xstockstrat-ledger     |
      | xstockstrat-identity   |
      | xstockstrat-ingest     |
      | xstockstrat-notify     |
      | xstockstrat-config     |

  @AC-8 @FR-6 @feature-279
  Scenario: APP_ENV cannot override pipeline-generated values
    Given APP_ENV contains DB_NAME=evil and IMAGE_UI=evil
    When the release .env is built for staging
    Then the rendered xstockstrat-ui image is the resolved "@sha256:" digest, DB_NAME is "xstockstrat-staging" and DB_USER is "xstockstrat_staging"

  @AC-9 @FR-6 @feature-279
  Scenario: Each service gets its own leaf from the environment's CA, intact through dotenv
    Given MTLS_CA is the base64 {ca_cert, ca_key} of "xstockstrat-homelab-staging-ca"
    When the release .env is built and the compose file rendered
    Then xstockstrat-trading's MTLS_CERT verifies against MTLS_CA_CERT, matches its MTLS_KEY, and has SAN "DNS:xstockstrat-trading", and MTLS_CA_CERT is byte-identical to the CA's ca.pem
    And the release .env file mode is 0600

  @AC-10 @FR-6 @feature-279
  Scenario: An image tag that was never built stops the deploy before anything is shipped
    Given no image ghcr.io/davcs86/xstockstrat/xstockstrat-config:doesnotexist
    When the digest-resolution step runs for tag "doesnotexist"
    Then the job fails with "not found" and the gate is never called

  @AC-11 @FR-7 @feature-279
  Scenario: Homelab deploys run beside the DO deploy only when enabled
    Given repository variable HOMELAB_STAGING_ENABLED is unset
    When main-dev is pushed
    Then the "Deploy to dev" job runs, the "Deploy to homelab staging" job is skipped and no xstockstrat-db-migrator image is built

  # Changed by @feature-332: homelab OTEL_ENABLED is now "true" (host.provider telemetry to Grafana Cloud); the no-otel-collector part stands.
  @AC-13 @FR-9 @feature-279
  Scenario: OTel is on in the homelab and there is no collector service
    Given the rendered homelab compose file
    When the environment of any of the 12 runtime services (every service except db-migrator) is read
    Then OTEL_ENABLED is "true" and there is no otel-collector service

  @AC-16 @FR-3 @feature-279
  Scenario: Production uses its own database and role
    Given TARGET_ENV=production and DB_PASSWORD=pw in APP_ENV
    When the release .env is built and the compose file rendered
    Then xstockstrat-config has DATABASE_URL "postgresql://xstockstrat_production:pw@db.ts.natanddavehouse.com:5432/xstockstrat-production?sslmode=require"

  @AC-18 @FR-7 @feature-279
  Scenario: A push to main deploys homelab production only after a reviewer approves
    Given HOMELAB_PRODUCTION_ENABLED is "true" and the "production" environment requires reviewers
    When main is pushed
    Then "Deploy to prod" (DigitalOcean) runs immediately and "Deploy to homelab production" waits for approval

  # Changed by @feature-307 (ui-env-themed-bundles), operator-signed 2026-11-10
  # Example changed with the Python port of the release builder (feature 390 precondition), operator-signed 2026-12-24:
  # a commit older than scripts/homelab-release-env.py is no longer a redeploy target.
  @AC-19 @FR-7 @feature-279 @feature-390
  Scenario: A manual run redeploys an already-built SHA that contains the live-trading gate and whose UI theme label matches the target environment
    Given images tagged "<sha7>", the 7-character SHA of a commit that contains scripts/homelab-release-env.py and whose services/xstockstrat-trading/internal/config/config.go reads LIVE_TRADING_ENABLED, exist for all 13 repositories
    And the xstockstrat-ui:<sha7> image carries io.xstockstrat.ui-theme="staging"
    When "Deploy homelab" is dispatched with environment "staging" and image_tag "<sha7>"
    Then scripts/check-live-trading-gate.py exits 0 for that commit
    And every IMAGE_* line in the run summary is the digest of the "<sha7>" tag
    And the shipped compose.yml and release scripts are those of that commit, and the release name starts with its 12-character SHA

  @AC-20 @FR-6 @feature-279
  Scenario: The runner joins the tailnet as an ephemeral CI node and leaves it afterwards
    Given a valid TS_AUTHKEY minted with tags tag:ci, --reusable and --ephemeral
    When the homelab deploy runs, whether it succeeds or fails
    Then the runner registers as "gha-xstockstrat-<run id>-<attempt>" and the "Leave the tailnet" step logs it out

  # Extended by @feature-393, @feature-394 and @feature-395: Examples rows ledger, identity and notify.
  # Extended by @feature-397: Examples row ingest.
  # Extended by @feature-396: Examples row config.
  @AC-21 @FR-5 @feature-279
  Scenario Outline: The Go healthcheck fails when nothing listens on the service port
    Given nothing listening on 127.0.0.1:<port>
    When the <service> healthcheck probe runs
    Then it exits 1

    Examples:
      | service                | port  |
      | xstockstrat-trading    | 50051 |
      | xstockstrat-portfolio  | 50052 |
      | xstockstrat-marketdata | 50053 |
      | xstockstrat-ledger     | 50057 |
      | xstockstrat-identity   | 50058 |
      | xstockstrat-ingest     | 50055 |
      | xstockstrat-notify     | 50059 |
      | xstockstrat-config     | 50060 |

  # Covered by scripts/tests/test_homelab_release_env.py.
  # Changed by @feature-332: homelab staging now renders APPLICATION_ENV "staging" (was "development"), matching DO dev's deployment.environment.
  @AC-22 @FR-6 @feature-279 @feature-390
  Scenario: APP_ENV cannot change the environment, the live-trading switch or database names
    Given APP_ENV contains "APPLICATION_ENV=evil", "LIVE_TRADING_ENABLED=true", "DB_USER=evil", "DB_HOST: evil.example.test" and an "export" line that sets TRADING_MODE to paper, and the deploy job sets no LIVE_TRADING_ENABLED
    When the release .env is built for production and rendered
    Then all 12 app services have APPLICATION_ENV "production", no service has TRADING_MODE, only xstockstrat-trading has LIVE_TRADING_ENABLED and its value is "false", the .env contains no "evil", and the same build for staging renders "staging"

  @AC-23 @FR-2 @feature-279
  Scenario: The UI listens on all interfaces inside its container
    Given a rendered staging release
    When the xstockstrat-ui environment is read
    Then HOSTNAME is "0.0.0.0"

  # Covered by scripts/migration-ahead-check.test.sh and scripts/migration-rerun.py pass 4 (CI job migration-rerun).
  @AC-24 @FR-4 @feature-279
  Scenario: An older migrator skips a schema a newer release already migrated
    Given marketdata's database is clean at version 9 and the migrator image's highest marketdata file is 008
    When db-migrate.sh up runs
    Then it logs "[ahead] marketdata is at version 9", exits 0 and leaves the version at 9

  @AC-25 @FR-4 @feature-279
  Scenario: An older migrator refuses a schema a newer release left dirty
    Given marketdata's database is dirty at version 9 and the migrator image's highest marketdata file is 008
    When db-migrate.sh up runs
    Then it exits 1 without running force 0, the version stays "9 (dirty)", and stderr names "force 8" and the literal "$DATABASE_URL" but no postgres:// URL

  @AC-26 @FR-4 @feature-279
  Scenario Outline: The ahead check fails closed on input it cannot read
    Given migrations directory <files> and version output "<version>"
    When migration-ahead-check.sh runs
    Then it exits 2

    Examples:
      | files            | version       |
      | 008_a, 009_b     | garbage dirty |
      | abc_x.up.sql     | 3             |
      | (empty)          | 3             |

  @AC-27 @FR-4 @feature-279
  Scenario: Zero-padded migration versions compare as decimal numbers
    Given migrations 008_a and 009_b
    When the ahead check runs with version "9" and then with version "10"
    Then it exits 0 for "9" and 10 for "10"

  # Covered by scripts/tests/test_homelab_release_env.py.
  @AC-28 @FR-6 @feature-279
  Scenario: Building the release .env leaves no CA key behind and prints no secret
    Given a target "qa", or an MTLS_CA that is not valid base64, or a CA key that does not match its certificate
    When homelab-release-env.py runs
    Then it exits non-zero, writes no .env, leaves no file in its temp directory, and its stderr contains no input value

  @AC-29 @FR-6 @feature-279 @feature-390
  Scenario: The render check names each broken render and never passes an empty one
    Given the production render with one of: the agent service removed, ui HOSTNAME removed, trading LIVE_TRADING_ENABLED "yes" or removed, LIVE_TRADING_ENABLED "true" added to ui, TRADING_MODE added to ui, a ":latest" image, an extra published port, DB_PGBOUNCER on config, a missing healthcheck, no services at all, or a non-object input
    When render-assert.jq evaluates it
    Then the output is a non-empty label list such as "services", "ui-hostname", "live-trading:xstockstrat-trading", "live-trading:xstockstrat-ui" or "legacy-trading-mode:xstockstrat-ui" and contains no environment value

  # Covered by the CI migrator-image contents step (ci.yml).
  @AC-30 @FR-4 @feature-279
  Scenario: The migrator image carries every script db-migrate.sh calls
    Given the image built from scripts/Dockerfile.migrate
    When CI inspects /repo/scripts in the image
    Then migration-dirty-guard.sh is executable and migration-ahead-check.sh is present

  # Covered by scripts/tests/test_homelab_release_env.py.
  @AC-31 @FR-6 @feature-279
  Scenario: A line compose cannot parse fails the render without printing the .env
    Given APP_ENV contains the line "BAD!KEY=SECRETPROBE"
    When homelab-render-check.sh renders the release
    Then it exits 1 and its output contains "details suppressed" and not "SECRETPROBE"

  @AC-32 @FR-6 @feature-279
  Scenario: An unclosed quote fails the render without printing the rest of the file
    Given APP_ENV contains the line BROKEN="SECRETPROBE with no closing quote
    When homelab-render-check.sh renders the release
    Then it exits 1 and its output contains neither "SECRETPROBE" nor "PRIVATE KEY"

  # Covered by scripts/tests/test_homelab_release_env.py.
  @AC-35 @FR-3 @feature-279
  Scenario: The database user and database name are distinct and checked separately
    Given the production render
    When config's DATABASE_URL user is changed to "xstockstrat-production" or its path to "/xstockstrat_production"
    Then render-assert.jq reports "direct:xstockstrat-config"

  @AC-36 @FR-3 @feature-279
  Scenario: The direct pools stay within the homelab connection budget
    Given the production render
    When config's DB_POOL_MAX is "5", or notify's DB_POOL_MAX is removed, or trading sets DB_POOL_MAX "2"
    Then render-assert.jq reports "pool-budget" (or "pool-budget:xstockstrat-trading")

  # Static workflow assertions + live evidence.
  @AC-41 @FR-7 @feature-279
  Scenario: Homelab production cannot be enabled by the staging switch
    Given HOMELAB_STAGING_ENABLED is "true" and HOMELAB_PRODUCTION_ENABLED is unset
    When main is pushed
    Then the "Deploy to homelab production" job is skipped and no xstockstrat-db-migrator image is built

  @AC-42 @FR-7 @feature-279
  Scenario: A manual production run must come from main and deploy a commit on main
    Given "Deploy homelab" is dispatched from branch "feature/foo" with environment "production"
    When the job starts
    Then it fails with "production deploys run only from main" before any secret is loaded

  # Covered by scripts/tests/test_homelab_release_env.py.
  @AC-43 @FR-3 @feature-279
  Scenario: Every app service waits on the migrator
    Given a homelab compose render where xstockstrat-config no longer depends on db-migrator
    When render-assert.jq evaluates it
    Then it reports "depends-migrator:xstockstrat-config" and "depends-migrator:xstockstrat-trading"

  @AC-7 @FR-1 @FR-2 @FR-3 @feature-282
  Scenario: Delisted or non-tradable symbols are blocked like OTC symbols
    Given DNB is absent from the loaded active and tradable asset set
    When DNB is added to a watchlist and GetBars is called for DNB
    Then DNB is reported in refused_symbols with a reason
    And marketdata makes 0 live Alpaca fetches for DNB
    And GetBars does not add DNB to the warm set

  @AC-17 @FR-3 @feature-282 @feature-352
  Scenario: A held offline unservable symbol stays valued and warm across later refreshes
    Given an offline account holds FORL, which is unservable and has a stored 1d close
    When portfolio values the account and a later asset-set refresh runs
    Then portfolio requests FORL through GetLatestQuotes and values it from the quote or stored close
    And FORL stays in the warm set after the later refresh, or, once FORL is flagged delisted (feature 352), leaves it at each load and is re-warmed by the next quote read

  @AC-22 @FR-1 @FR-5 @feature-282
  Scenario: An oversized servability request is rejected and portfolio lets the write through
    Given a GetSymbolServability request with 1001 symbols
    Then marketdata rejects it with InvalidArgument
    And portfolio, on any error from that call, adds the symbols and logs a WARN

  @AC-7 @FR-2 @feature-294
  Scenario: Loop records use fixed loop names and loops with an existing cycle record do not double up
    Given trading, marketdata, ingest, analysis and portfolio with their background loops running
    When one successful tick of each loop completes
    Then every "loop" attribute value belongs to a fixed set of at most 8 names per service
    And no record attribute contains an account, user, symbol or order identifier
    And the analysis live loop writes only "live_loop: cycle complete" for that tick
    And trading position sync writes only "position sync cycle complete" for that tick

  @AC-39 @FR-13 @feature-294
  Scenario: Template instantiation outcomes are counted in all three handlers
    Given InstantiateTemplate is called on analysis, indicators and ingest, and the analysis call returns ALREADY_EXISTS
    When the three calls complete
    Then "template.instantiate" with service "analysis" and outcome "already_exists" increases by 1
    And "template.instantiate" with service "indicators" and outcome "ok" increases by 1
    And "template.instantiate" with service "ingest" and outcome "ok" increases by 1

  # Feature 337: apart from the platform-wide `host.provider` export label added after aggregation, the keys are unchanged (sign-off in 337 context.md).
  @AC-41 @FR-15 @feature-294
  Scenario: No new label can carry an identifier and registered signals are untouched
    Given the full set of instruments added by this feature
    When their attribute keys are listed
    Then no key is any of user_id, email, client_id, account_id, order_id, intent_id, symbol, strategy_id, stream_key, slug, category, secret key or internal_caller
    And "rpc.server.duration", "mcp.tool.duration" and "http.server.duration" keep their names and attribute keys
    And the literal "live_loop: cycle complete" still appears in live_loop.py

  @AC-42 @FR-15 @feature-294
  Scenario: Telemetry is a no-op when disabled and never blocks startup
    Given OTEL_ENABLED is "false" for a service
    When the service starts and every new instrument call site executes
    Then no exception is raised and no exporter is created
    And a failing OTel initialization still lets the service start

  @AC-43 @FR-15 @feature-294
  Scenario: The change set adds no alert, dashboard, registry row, proto, config key or migration
    Given the diff of the integration PR against main-dev
    When changed paths are listed
    Then no file under packages/otel/alerts or packages/otel/dashboards changes
    And packages/otel/produced-signals.tsv is unchanged
    And no .proto file, config migration or database migration changes
    And the OTel produced-signal guard script passes

  @AC-44 @FR-16 @feature-294
  Scenario: Every deferred behavior half is recorded
    Given the Deferred behavior follow-ups table in context.md
    When it is compared with the report IDs S-01, S-02, S-03, S-08, S-09, S-13, S-14, S-15, S-16, S-22, S-25, S-26, N-02 and N-04
    Then each of those 14 IDs has exactly one row naming the deferred behavior

  # Superseded by feature 295 (operator decision 2026-11-07) for the indicators half only: watch_core.py logs every config stream failure and reconnects after a jittered 1-30 s backoff (295 AC-11), so the indicators warn-throttling and 2 s retry clauses are removed; the portfolio clauses still hold.
  @AC-50 @FR-14 @feature-294
  Scenario: Reconnect-log reduction applies to the indicators watcher and portfolio consumers too
    Given a portfolio consumer reconnects after 10 graceful GOAWAY closes
    When the failures occur
    Then the 10 graceful portfolio reconnects write no ERROR line: the 1st and 10th are INFO and the other 8 DEBUG
    And when a healthy session follows the 10 graceful closes, exactly 1 INFO "stream resumed" is written with consecutive_graceful 10 and consecutive_failures 0
    And no "stream resumed" line is written unless 2 or more closes of the same kind preceded the healthy session
    And the retry interval of the portfolio consumer stays 2 seconds (via the sleep seam)

  @AC-56 @FR-15 @FR-2 @feature-294
  Scenario: Go server metric drop views are unchanged, no client instruments appear, and portfolio writes one record per batch
    Given each Go service's telemetry module after this feature, tested per service under GOWORK=off
    When the test reader collects, and the portfolio order-fill consumer handles 4 events within 60 seconds
    Then no rpc.client.* instrument appears, in the same reader where "portfolio.consumer.events" with consumer "order_fill" and outcome "ok" increases by 4
    And exactly 1 "loop tick ok" record with loop "order_fill" is written for the batch, not 4
    And the rpc.server.* drop views in serverMetricViews are unchanged

  # Extended by @feature-397: Examples row ingest.
  @AC-10 @FR-10 @regression @feature-295
  Scenario Outline: A silently stalled client stream is detected and recovered
    Given the <service> watcher with a liveness deadline of 30 seconds
    And its WatchConfig stream stops delivering without closing
    When 30 seconds elapse
    Then the watcher abandons the stream and redials
    And the last snapshot keeps serving reads while redialling
    And a config change made after the redial is applied

    Examples:
      | service    |
      | indicators |
      | trading    |
      | ledger     |
      | ingest     |
      | agent      |

  @AC-11 @FR-10 @regression @feature-295
  Scenario: A server that closes the stream cleanly does not cause a tight reconnect loop
    Given the config server ends every WatchConfig stream immediately after the snapshot
    When the watcher runs for 10 seconds
    Then it opens at most 5 streams
    And the delay between consecutive attempts never decreases

  @AC-13 @FR-15 @regression @feature-295
  Scenario: SDD review rejects a new config key without a complete contract
    Given a product spec whose Config Key Changes lists "trading" / "trading.order.max_retries" with no value_type, default, reader or seed migration
    When /sdd-review product-spec runs
    Then criterion 6 fails, citing the config-key contract rule

  @AC-19 @FR-13 @regression @feature-295
  Scenario: The config-wiring gate keeps only 296-owned dead rows and rejects new drift
    Given the extended scripts/check-config-wiring.mjs and scripts/config-wiring.json
    When the gate runs with --final on the feature branch
    Then it reports no failing finding and every baseline entry is a "seeded-unread" owned by "feature 296"
    And a fixture migration seeding a key no code reads fails the gate as seeded-unread
    And a fixture reader of "analysis" / "analysis.x.y" stored as "string" but read with get_int fails the gate as a type mismatch
    And a fixture getter on an unregistered receiver fails the gate as unattributed

  @AC-20 @FR-14 @regression @feature-295
  Scenario: The documented convention matches the enforced one
    Given C-05, CONFIG-9 and docs/patterns/config-governance.md after the change
    When the config-wiring gate's doc check runs
    Then each states that the stored key equals the reader's exact spelling and every read key is seeded
    And none permits unseeded read keys

  @AC-27 @FR-11 @regression @feature-295
  Scenario Outline: Every language's getters follow the uniform rule
    Given <service> stores "<key>" as int 7
    When it is read with the float getter and default 1.5
    Then the result is 7.0 with no WARN

    Examples:
      | service    | key                                   |
      | analysis   | analysis.opportunity.signal_rank_weight |
      | notify     | notify.fanout.min_confidence_threshold |
      | portfolio  | portfolio.risk.max_drawdown_pct        |

  # ─── feature 296: stored keys are namespace-relative ───
  # Feature 296 (operator-signed C-16 CHANGE, davcs86 2026-11-07, 296 context.md) renames every stored key to the
  # namespace-relative form. The scenarios below are left unedited; read each listed one as follows:
  #  - 295 @AC-19: 2026-11-10 (feature 306, operator-signed C-16, davcs86): the 305/306-owned entries are closed (the baseline holds no seeded-unread entry) and `form-mismatch` is not a baseline kind; before that, the baseline entries were owned by features 305 and 306 (seeded-unread); since feature 304 the baseline holds no prefixed-read entry and the kind is not baselinable (a baselined entry is a schema error, exit 2); the only kinds a baseline may hold are those the gate lists.
  #  - 295 @AC-20: the documented convention is the feature-296 set — the stored key is namespace-relative, the FQN is display-only, and every read key is seeded (the alias caveat was retired by feature 304); `--doc-check` enforces those sentences and scans the consumer banners, the root CLAUDE.md and the rollout runbook for the retired wording.

  # ─── homelab flat secret keys (feature 302) ────────────────────────────────
  # Feature 302 replaces the homelab.app_env map with flat homelab.<KEY> rows and supersedes parts of 286
  # (operator-signed C-16 CHANGE, 302 context.md and design.md, 2026-11-07). The 286 scenarios are left
  # unedited; read each as follows:
  #  - 286 @AC-5: only its Given (homelab.app_env as a map) is stale; its Thens are preserved and extended by
  #    302 @AC-2. Read the 286 scenario as superseded by 302 @AC-2.
  #  - 286 @AC-12: only its summary Then (the APP_ENV item) and its last Then (APP_URL from homelab.app_env)
  #    are stale. Read the 286 scenario as superseded by 302 @AC-1 and @AC-2.
  #  - 286 @AC-20: only its Given wording (a homelab secret named APP_ENV) is stale. Read the 286 scenario as
  #    superseded by 302 @AC-1 and @AC-5.
  #  - 286 @AC-23 is superseded: a homelab key that names a common key is now a precedence override, not an
  #    error. Read the 286 scenario as superseded by 302 @AC-13.
  # "AC-n" and "as in AC-n" in the 302 scenarios below mean 302 @AC-n. Their shared fixture (secrets/staging.enc.yaml):
  # common.JWT_SECRET="jwt-do", common.BROKER_ACCOUNTS_ENCRYPTION_KEY="brk-sops",
  # common.CONFIG_SECRETS_ENCRYPTION_KEY="cfg-sops", common.MTLS_CA="Y2EtYnVuZGxl", homelab.TS_AUTHKEY="tskey-sops",
  # homelab.TS_AUTHKEY_EXPIRES="2099-01-01", homelab.DEPLOY_SSH_KEY="ssh-sops",
  # homelab.DEPLOY_KNOWN_HOSTS="xstockstrat-staging ssh-ed25519 AAAAFAKE", and none of homelab.DB_PASSWORD,
  # homelab.APP_URL, homelab.SEED_USER_ID unless a scenario adds them.

  @AC-1 @FR-1 @FR-2 @feature-302
  Scenario: The three flat homelab keys resolve from SOPS and are reported one by one
    Given the file also holds homelab.DB_PASSWORD="pw-sops", homelab.APP_URL="https://stg.example.test:8443" and homelab.SEED_USER_ID="80880990-2b79-4d85-8761-d8d9102c2efb"
    When the homelab resolver runs for staging
    Then the step summary lists "DB_PASSWORD: sops", "APP_URL: sops" and "SEED_USER_ID: sops"
    And the step summary has no line for "app_env"

  @AC-2 @FR-3 @feature-302
  Scenario: APP_ENV is the three flat keys in table order, then the common tail
    Given the file also holds the three flat keys from AC-1
    When the homelab resolver runs for staging
    Then the exported APP_ENV is exactly "DB_PASSWORD='pw-sops'", "APP_URL='https://stg.example.test:8443'", "SEED_USER_ID='80880990-2b79-4d85-8761-d8d9102c2efb'", "JWT_SECRET='jwt-do'", "BROKER_ACCOUNTS_ENCRYPTION_KEY='brk-sops'", "CONFIG_SECRETS_ENCRYPTION_KEY='cfg-sops'", one per line, in that order

  @AC-3 @FR-2 @feature-302
  Scenario: A flat key falls back to the same-named environment secret
    Given the file holds homelab.APP_URL and homelab.SEED_USER_ID as in AC-1 but no homelab.DB_PASSWORD, and the environment secret DB_PASSWORD="pw-gh" is provided as LEGACY_DB_PASSWORD
    When the homelab resolver runs for staging
    Then the step summary lists "DB_PASSWORD: github"
    And the exported APP_ENV contains the line "DB_PASSWORD='pw-gh'"

  @AC-4 @FR-2 @feature-302
  Scenario: A missing flat key fails the deploy by name before anything is exported
    Given the file holds homelab.DB_PASSWORD and homelab.SEED_USER_ID as in AC-1 but no homelab.APP_URL, and no environment secret APP_URL is provided
    When the homelab resolver runs for staging
    Then it exits 1 with "APP_URL is in neither SOPS nor the GitHub secrets"
    And the GitHub env file stays empty

  @AC-5 @FR-4 @feature-302
  Scenario: The legacy APP_ENV blob is no longer read
    Given the file holds the three flat keys from AC-1 and the environment secret APP_ENV="DB_PASSWORD=old" is provided as LEGACY_APP_ENV
    When the homelab resolver runs for staging
    Then the exported APP_ENV contains the line "DB_PASSWORD='pw-sops'"
    And it contains neither the line "DB_PASSWORD='old'" nor the line "DB_PASSWORD=old"
    And the step summary has no line for "app_env"

  @AC-6 @FR-5 @feature-302
  Scenario: A stale nested app_env map is refused, not ignored
    Given the file holds the three flat keys from AC-1 and also homelab.app_env as a map with APP_URL="https://x.example"
    When the homelab resolver runs for staging
    Then it exits 1 with "homelab.app_env must be a string"
    And the GitHub env file stays empty

  @AC-7 @FR-3 @feature-302
  Scenario: A value the homelab .env cannot hold is refused by key name
    Given the file holds homelab.DB_PASSWORD="pw'x" and the other two flat keys from AC-1
    When the homelab resolver runs for staging
    Then it exits 1 with "DB_PASSWORD: value contains a quote or newline, which the homelab .env cannot hold"
    And the message does not contain "pw'x"

  @AC-8 @FR-4 @feature-302
  Scenario: The workflow carries exactly the LEGACY_ lines the KEYS table requires
    Given the KEYS table has homelab rows DB_PASSWORD, APP_URL and SEED_USER_ID
    When the workflow-consistency check reads .github/workflows/deploy-homelab.yml
    Then the workflow provides LEGACY_DB_PASSWORD, LEGACY_APP_URL and LEGACY_SEED_USER_ID from the same-named environment secrets
    And the workflow has no LEGACY_APP_ENV

  # Changed by @feature-332: the release APP_ENV fixture now also carries the two OTLP lines, because compose requires both OTEL_EXPORTER_OTLP_* variables.
  @AC-9 @FR-3 @feature-302
  Scenario: The release .env built from the flat keys still renders under compose
    Given the resolver output from AC-2 with the lines OTEL_EXPORTER_OTLP_ENDPOINT='https://otlp.example.test/otlp' and OTEL_EXPORTER_OTLP_HEADERS='Authorization=Basic dGVzdA==' appended, and a CA bundle for staging
    When scripts/homelab-release-env.py builds the release .env and "docker compose config" renders deploy/homelab/compose.yml with it
    Then compose exits 0 with no missing-variable error
    And db-migrator receives SEED_USER_ID="80880990-2b79-4d85-8761-d8d9102c2efb"

  @AC-10 @FR-6 @feature-302
  Scenario: The runbook describes the flat layout
    Given the repository after this feature
    When the case-sensitive text "app_env" is searched for in docs/runbooks/sops-secrets.md
    Then there is no match
    And the runbook's homelab row lists DB_PASSWORD, APP_URL and SEED_USER_ID
    And the runbook states that a target namespace overrides the same-named common key and shows the label "sops (homelab)"

  @AC-11 @FR-3 @feature-302
  Scenario: A value containing the reserved heredoc delimiter is refused by key name
    Given the file holds homelab.APP_URL="https://x.example/ghadelim_1" and the other two flat keys from AC-1
    When the homelab resolver runs for staging
    Then it exits 1 with "APP_URL: value contains the reserved heredoc delimiter"
    And the GitHub env file stays empty

  @AC-13 @FR-7 @feature-302
  Scenario: A declared homelab row overrides the same-named common row
    Given a test KEYS table that declares both common.JWT_SECRET and a homelab row JWT_SECRET, and the file also holds homelab.JWT_SECRET="jwt-homelab" and the three flat keys from AC-1
    When the homelab resolver runs for staging
    Then the step summary lists "JWT_SECRET: sops (homelab)"
    And the exported APP_ENV contains the line "JWT_SECRET='jwt-homelab'" exactly once, in the common-tail position (before the line "BROKER_ACCOUNTS_ENCRYPTION_KEY='brk-sops'"), and not the line "JWT_SECRET='jwt-do'"

  @AC-14 @FR-7 @feature-302
  Scenario: Without an override the common value is used and reported as before
    Given the file holds the three flat keys from AC-1 and no homelab.JWT_SECRET
    When the homelab resolver runs for staging
    Then the step summary lists "JWT_SECRET: sops"
    And the exported APP_ENV contains the line "JWT_SECRET='jwt-do'"

  @AC-15 @FR-7 @feature-302
  Scenario: A homelab value for a name KEYS does not declare under homelab is not an override
    Given the KEYS table has no homelab row SENDGRID_API_KEY, and the file holds common.SENDGRID_API_KEY="sg-do", homelab.SENDGRID_API_KEY="sg-homelab" and the three flat keys from AC-1
    When the homelab resolver runs for staging
    Then the exported APP_ENV contains the line "SENDGRID_API_KEY='sg-do'"
    And it does not contain "sg-homelab"

  @AC-16 @FR-7 @feature-302
  Scenario: The precedence rule is the same for the DigitalOcean target
    Given a test KEYS table that declares both common.PROJECT_X and a digitalocean row PROJECT_X for target do, and the file holds common.PROJECT_X="c-val" and digitalocean.PROJECT_X="d-val"
    When the DigitalOcean resolver runs for staging
    Then the resolved value of PROJECT_X is "d-val" and its source is reported "sops (digitalocean)"

  # ─── config keys contract (feature 296) ────────────────────────────────────
  # Cross-cutting: the config-wiring gate's prefixed-read relative mode, and the config-ui / agent FQN display.
  # Single-service rules live in services/xstockstrat-config/acceptance/fix-config-keys-contract.feature. Provenance: @feature-296.
  # Pre-approved CHANGEs left unedited (recon C4, C6): 278 @AC-1 (a bare seed read dotted) is now reported as a
  # prefixed-read finding (@AC-6 below); 182 @AC-6 is covered by C6 in the 296 context.md.
  # 2026-11-10 (feature 306, operator-signed C-16, davcs86): the `form-mismatch` kind is removed from the gate.
  #  - 278 @AC-1: a bare seed read dotted is a prefixed-read (above); a dotted seed read bare is seeded-unread plus read-unseeded.
  #  - 278 @AC-7: the Given's "18 form mismatches" reads as "the 277-sweep entries" (a form-mismatch baseline entry is a schema error, exit 2).
  #  - 296 @AC-24 Then 1: reads "it reports the prefixed seed as seeded-unread and the relative read as read-unseeded"; the other Thens stand.
  #  - 295 @AC-25: a prefixed key is INVALID_ARGUMENT.

  @AC-6 @FR-5 @regression @feature-296
  Scenario: The gate rejects a prefixed read of a seeded relative key
    Given namespace "ledger" seeds the relative key "export.max_window_days"
    And a fixture reader of namespace "ledger" calling getInt("ledger.export.max_window_days")
    When the config-wiring gate runs with --final and no baseline entry covers it
    Then it reports a prefixed-read finding for ledger / ledger.export.max_window_days and exits non-zero

  # Read-note (feature 304, operator-signed C-16 CHANGE 2026-11-09): since feature 304 a baselined prefixed-read entry is a schema error and "--final" exits 2; the finding is blocking and cannot be baselined.
  @AC-22 @FR-5 @regression @feature-296
  Scenario: A key read relative by one family and prefixed by another keeps the gate green once baselined
    Given namespace "ledger" seeds the relative key "export.max_window_days"
    And one reader reads "export.max_window_days" and another reads "ledger.export.max_window_days"
    When the config-wiring gate runs
    Then it reports exactly one prefixed-read finding and no read-unseeded finding
    And with that finding baselined under owner "feature 304", "--final" exits 0

  # Read-note (feature 304, operator-signed C-16 CHANGE 2026-11-09): the baseline now ends empty and a leftover prefixed-read entry is a schema error (exit 2) rather than STALE.
  @AC-23 @FR-5 @regression @feature-296
  Scenario: The prefixed-read baseline only shrinks
    Given scripts/config-wiring.json holds a prefixed-read entry owned by "feature 304" that covers the read of "ledger.export.max_window_days"
    When "--final" runs
    Then it exits 0 for the covered read
    And once the reader is rewritten to "export.max_window_days" the leftover entry is reported STALE and "--final" exits non-zero

  @AC-24 @FR-5 @regression @feature-296
  Scenario: The inverse direction and unseeded keys stay visible
    Given namespace "ledger" seeds the prefixed key "ledger.export.enabled" and a reader reads the relative "export.enabled"
    When the config-wiring gate runs
    Then it reports a form-mismatch, and when a second reader reads "ledger.export.enabled" the relative read is still reported, as read-unseeded
    And a prefixed read of an unseeded key is reported only as read-unseeded
    And a prefixed read of a secret or prefix-catalog key is not reported

  @AC-10 @FR-6 @regression @feature-296
  Scenario: config-ui and the agent show the FQN and write relative keys
    Given namespace "marketdata" stores key "backfill.batch_size"
    When an operator opens /config-ui for namespace "marketdata" and the agent runs list_config_keys
    Then both display "marketdata.backfill.batch_size"
    And saving a new value from config-ui, or calling set_config, sends key "backfill.batch_size" with namespace "marketdata"

  # ─── sdd-batch-execute token reduction (feature 301) ───────────────────────
  # Cross-cutting: internal SDD tooling (.claude/workflows/sdd-batch-execute.js, .claude/agents/sdd-batch-*,
  # the sdd-execute and sdd-distill skills, docs/patterns/context-engineering.md). No owning service.
  # Provenance: @feature-301. @AC-17, @AC-20, @AC-48 (@manual-spike) and retired @AC-36, @AC-45 are not promoted.
  # "AC-n" inside these scenarios means 301 @AC-n.
  # Sha literals used below (40-hex git SHA-1 object names):
  #   MD  = aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  (origin/main-dev)
  #   DV  = bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  (origin/feature/<slug>)
  #   SH  = cccccccccccccccccccccccccccccccccccccccc  (implementation-spec.md blob)
  #   MD2 = dddddddddddddddddddddddddddddddddddddddd  (a different, older main-dev)

  @AC-1 @FR-1 @feature-301
  Scenario: Each stage runs on its scoped agent type
    Given feature "fix-a" whose status is in-progress, whose last sdd-batch-setup fence has mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", with approval {gate:'checkpoint:2', decision:'proceed'}
    When /sdd-batch-execute runs it to the integration PR
    Then the "preflight:fix-a" agent call has agentType "sdd-batch-checker"
    And every "step:fix-a:" agent call has agentType "sdd-batch-writer"
    And the "integration-pr:fix-a" agent call has no agentType

  @AC-2 @FR-1 @feature-301
  Scenario: The scoped agents are pinned and fenced to the workflow
    Given the files .claude/agents/sdd-batch-writer.md and .claude/agents/sdd-batch-checker.md
    When their frontmatter and bodies are read
    Then both declare "model: opus"
    And both bodies contain "spawned only by .claude/workflows/sdd-batch-execute.js; never delegate from a skill session"
    And sdd-batch-checker's tools list is exactly "Bash, Read, Glob, Grep, ToolSearch, mcp__github__list_pull_requests"
    And sdd-batch-writer's tools list is exactly "Bash, Read, Edit, Write, Glob, Grep"
    And both descriptions contain "Workflow-internal" and "Never select via Task"

  @AC-3 @FR-2 @feature-301
  Scenario: A fresh run validates and halts with a record, writing nothing
    Given an implementation-ready feature "fix-a" with pending steps 1, 2, 3 and no approvals
    And preflight reports mainDevSha "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", devSha "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash "cccccccccccccccccccccccccccccccccccccccc"
    And the validate agent returns mismatches [{n:2, detail:"D"}] and tooling_blockers []
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made
    And the run halts with gate "upfront" and record {mainDev:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", dev:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash:"cccccccccccccccccccccccccccccccccccccccc", directive:"conditional", pending:[1,2,3], mismatches:[{n:2, detail:"D"}]}
    And 0 "setup:", "step:" or "write-plan:" agent calls are made

  @AC-4 @FR-2 @feature-301
  Scenario: A matching upfront record skips the second validate
    Given feature "fix-a" whose preflight reports mainDevSha "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", devSha "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash "cccccccccccccccccccccccccccccccccccccccc" and pending steps 1, 2, 3
    And approval {gate:'upfront', decision:'proceed', record:{mainDev:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", dev:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash:"cccccccccccccccccccccccccccccccccccccccc", directive:"conditional", pending:[1,2,3], mismatches:[{n:2, detail:"D"}]}}
    When /sdd-batch-execute runs it
    Then 0 "validate:fix-a" agent calls are made
    And exactly 1 "setup:fix-a" agent call is made and its prompt contains [{"n":2,"detail":"D"}]

  @AC-5 @FR-2 @feature-301
  Scenario: An upfront approval with a stale record re-halts instead of writing
    Given feature "fix-a" whose preflight reports mainDevSha "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    And approval {gate:'upfront', decision:'proceed'} carrying a record whose mainDev is "dddddddddddddddddddddddddddddddddddddddd"
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made
    And the run halts with gate "upfront" and a new record whose mainDev is "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    And 0 "setup:fix-a" agent calls are made

  @AC-6 @FR-2 @feature-301
  Scenario: An upfront approval with no record at all re-halts
    Given an implementation-ready feature "fix-a"
    And approval {gate:'upfront', decision:'proceed'} with no record
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made
    And the run halts with gate "upfront" and a record
    And 0 "setup:fix-a" agent calls are made

  @AC-7 @FR-3 @feature-301
  Scenario: A blocker approval without workflow setup goes through the Gate
    Given an implementation-ready feature "fix-a" with no sdd-batch-setup fence
    And approval {gate:'blocker:1', decision:'Option A'}
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made
    And the run halts with gate "upfront"
    And 0 "step:fix-a" agent calls are made

  @AC-8 @FR-3 @feature-301
  Scenario: A manually started in-progress feature is not offered resume
    Given feature "fix-a" whose status is in-progress and whose context.md has no sdd-batch-setup fence
    And no approvals
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made
    And the run halts with gate "upfront", not "resume"

  @AC-9 @FR-3 @feature-301
  Scenario: A workflow-set-up feature halts at resume, then resumes on approval
    Given feature "fix-a" whose status is in-progress and whose last sdd-batch-setup fence has mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    When /sdd-batch-execute runs it with no approvals
    Then the run halts with gate "resume" and 0 "validate:" or "setup:" agent calls
    When /sdd-batch-execute runs it with approval {gate:'resume', decision:'proceed'}
    Then 0 "validate:" or "setup:" agent calls are made
    And at least 1 "step:fix-a" agent call is made

  @AC-10 @FR-4 @feature-301
  Scenario: An oversized context.md halts at distill until approved
    Given feature "fix-a" with pending steps whose context.md on the dev branch is 70000 bytes
    When /sdd-batch-execute runs it with no approvals
    Then the run halts with gate "distill" and limit 65536
    And 0 "validate:" agent calls are made
    When /sdd-batch-execute runs it with approval {gate:'distill', decision:'proceed'}
    Then the run proceeds to the "upfront" halt

  @AC-11 @FR-5 @feature-301
  Scenario: Setup that did not complete blocks the step loop
    Given a matching upfront record approval for feature "fix-a"
    And the setup agent returns {commits:[], notes:["resolver exit 64"], tooling_blockers:[], stale:false, completed:false}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "setup incomplete"
    And 0 "step:fix-a" agent calls are made

  @AC-12 @FR-5 @feature-301
  Scenario: Setup that finds main-dev moved blocks with no commits
    Given a matching upfront record approval for feature "fix-a"
    And the setup agent returns {commits:[], notes:[], tooling_blockers:[], stale:true, completed:false}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "start a NEW run"
    And 0 "step:fix-a" agent calls are made

  @AC-13 @FR-5 @prompt-contract @feature-301
  Scenario: The setup prompt pins shas, guards the merge, and writes the fence last
    Given a matching upfront record approval for feature "fix-a" with mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    When the "setup:fix-a" prompt is rendered
    Then it contains "merge-train-resolve.mjs --base aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "ledger-guard.py", "--amend" and "Approved-record:"
    And it contains "git log --first-parent" and "origin/main-dev..HEAD"
    And in the text after its first "Operator approved the up-front plan", the first index of "status.md" is lower than the first index of "sdd-batch-setup"
    And it contains 'HEAD; echo "rc=$?"', '--own-slug fix-a; echo "rc=$?"' and "- rc=2:", and it does not contain "the tool reports its exit code" or "! git diff"

  @AC-18 @FR-5 @prompt-contract @feature-301
  Scenario: The setup prompt makes every item idempotent and pushed before the next
    Given a matching upfront record approval for feature "fix-a"
    When the "setup:fix-a" prompt is rendered
    Then it contains "Skip if" for the merge, the re-spec, the feature.md row and the context.md entry
    And in the text after its first "Operator approved the up-front plan", each of the column-0 numbered items 2, 3, 4, 5 and 6 contains "push"
    And it contains "completed"

  @AC-14 @FR-6 @prompt-contract @feature-301
  Scenario: The step prompt scopes its reads by heading and keeps the full context.md read
    Given an in-progress feature with a pending step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains "## PER-STEP EXECUTION", "## HARD CONSTRAINTS", "## Deviation Log", "sequential-mode.md", "§5.5", "tooling-setup.md", "repo-conventions.md" and "context.md IN FULL"

  @AC-15 @FR-7 @prompt-contract @feature-301
  Scenario: The step prompt runs Verification verbatim and judges as PHASE 3
    Given an in-progress feature with a pending step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains ") >.sdd-logs/v-<K>.log 2>&1", 'echo "exit=$?" >.sdd-logs/v-<K>.exit', "tail -n 60" and "no `set -o pipefail`"
    And it contains "no `exit=` line" and "FAILED"
    And it contains "Read the FULL log" and "red N/A — no behavior change; characterization test added"

  @AC-19 @FR-7 @feature-301
  Scenario: The skill's report-the-output rule matches log-based verification
    Given the change is applied
    When step 3 of `### PHASE 3: Execution` in .claude/skills/sdd-execute/SKILL.md (today line 301) is read
    Then it contains "Report the cited output lines, the `exit=` line and the log path (full log on request)"
    And it no longer contains "Report the exact output"

  @AC-16 @FR-8 @feature-301
  Scenario: The contract docs describe the new gates and the registry lists the agents
    Given the change is applied
    When docs/patterns/context-engineering.md §4 is read
    Then it contains "record", "{gate:'resume'", "{gate:'distill'", "sdd-batch-setup" and "not resumeFromRunId"
    And the `/sdd-batch-execute` row's `Stops at` cell names "resume", "distill" and the upfront re-halt
    And §4 names the "sdd-batch-writer" and "sdd-batch-checker" roles
    And .claude/context-map.yaml lists "sdd-batch-writer" and "sdd-batch-checker"
    And the `## HARD CONSTRAINTS` section of SKILL.md is byte-identical to origin/main-dev's
    And `python3 scripts/check-context-map.py` and `node --test scripts/workflow-tests/*.test.mjs` both exit 0

  @AC-21 @FR-4 @feature-301
  Scenario: An unreadable context.md size blocks the run
    Given feature "fix-a" with pending steps whose preflight reports contextBytes "unknown"
    When /sdd-batch-execute runs it with no approvals
    Then the run is blocked with a message matching "context.md size unreadable"
    And no gate is halted
    And 0 "validate:" agent calls are made

  @AC-22 @FR-3 @feature-301
  Scenario: A checkpoint approval on a workflow-set-up feature skips the Gate
    Given feature "fix-a" whose status is in-progress and whose last sdd-batch-setup fence has mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    And approval {gate:'checkpoint:2', decision:'proceed'}
    When /sdd-batch-execute runs it
    Then 0 "validate:" or "setup:" agent calls are made
    And the first "step:fix-a" agent call is for the step after 2

  @AC-23 @FR-7 @prompt-contract @feature-301
  Scenario: Each verification run gets its own log in the worktree's excluded .sdd-logs/
    Given an in-progress feature with a pending code-bearing step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains "NEW log" for each of the RED run, the GREEN run and every re-run
    And it contains ".sdd-logs/run-<K>.sh", ".sdd-logs/v-<K>.log" and "never reuse a K"
    And it does not contain "mktemp" or "git rev-parse --git-dir"
    And it contains "Cite ONLY lines from this run's log"

  @AC-24 @FR-5 @feature-301
  Scenario: An inert pre-commit hook blocks setup as a tooling problem
    Given a matching upfront record approval for feature "fix-a"
    And the setup agent returns {commits:[], notes:[], tooling_blockers:["pre-commit hook inert: hook-fail=hooksPath"], stale:false, completed:false}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "tooling: pre-commit hook inert"
    And 0 "step:fix-a" agent calls are made

  @AC-25 @FR-5 @prompt-contract @feature-301
  Scenario: The setup prompt turns a failing hook check into a tooling blocker before merging and never repairs it
    Given a matching upfront record approval for feature "fix-a"
    When the "setup:fix-a" prompt is rendered
    Then it contains "core.hooksPath", "git worktree list --porcelain", "pre-commit hook inert" and "tooling_blockers"
    And in the text after its first "1. Tooling (no commit)", the first index of "tooling_blockers" is lower than the first index of "merge-train-resolve.mjs"
    And it does not contain "pnpm exec husky" or "sdd-husky.lock"

  @AC-26 @FR-5 @prompt-contract @feature-301
  Scenario: Every writer prompt links the hook, keeps logs in .sdd-logs/, never installs Node packages, re-checks the precondition read-only, keys its remedy on the failing clause, and prints the status of every decision-bearing command
    Given an in-progress feature with a pending step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains "services/*/node_modules", ".husky/_", "core.hooksPath" and "pre-commit hook inert"
    And it contains "hook-fail=", "provision pnpm 9.15.9" and "from the main session (never a workflow agent)"
    And it contains "info/exclude", "hook-fail=exclude", "commit precondition unmet", "/services/*/node_modules", "/.husky/_", "/.sdd-logs" and "mkdir -p .sdd-logs"
    And it contains 'git diff --quiet; echo "rc=$?"', "never write a file under <M> yourself", "git's own object/ref writes" and "never install, repair or append anything"
    And it contains "Never run pnpm install", "main-checkout node_modules lacks <pkg>", "outside /sdd-batch-execute" and "uv sync --extra dev"
    And it does not contain "pnpm exec husky", "sdd-husky.lock", "re-send the resume approval", "<G>" or "printf '%s"
    And it contains "Never edit pnpm-lock.yaml by hand", "only this branch adds" and 'git diff --quiet origin/main-dev -- pnpm-lock.yaml; echo "rc=$?"'
    And it contains 'test -e .husky/_; echo "rc=$?"', 'test -d "<M>/.husky/_"; echo "rc=$?"' and 'ln -s "<M>/.husky/_" .husky/_', and it does not contain '[ -e .husky/_ ] ||'
    And it contains "wc -c .sdd-logs/commit-<N>.log" and "printed rc=0 with a log under 400 bytes ran no hook"
    And it contains 'git commit -F .sdd-logs/msg-<N>.txt > .sdd-logs/commit-<N>.log 2>&1; echo "rc=$?"' and 'git commit --amend --no-edit > .sdd-logs/commit-<N>.log 2>&1; echo "rc=$?"', and it does not contain "the tool reports its exit code", "! git diff" or "exits non-zero"

  @AC-27 @FR-8 @feature-301
  Scenario: Distillation keeps every workflow fence verbatim without pinning its session
    Given the change is applied
    When .claude/agents/context-distiller.md and .claude/skills/sdd-distill/SKILL.md are read
    Then both contain "sdd-batch-" and "byte-for-byte" and "in original order"
    And context-distiller.md contains "Never mark a whole session keep-verbatim only because it holds a fence"

  @AC-28 @FR-5 @feature-301
  Scenario: An unresolvable merge conflict during setup blocks with no step calls
    Given a matching upfront record approval for feature "fix-a"
    And the setup agent returns {commits:[], notes:["unresolvable: docs/x.md: off-allowlist — merge origin/main-dev into feature/fix-a by hand resolving docs/x.md, push, start a NEW run"], tooling_blockers:[], stale:false, completed:false}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "unresolvable"
    And no gate is halted
    And 0 "step:fix-a" agent calls are made

  @AC-29 @FR-3 @feature-301
  Scenario: A setup that re-spec'd ends the run at resume
    Given approval {gate:'upfront', decision:'proceed', record:{mainDev:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", dev:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash:"cccccccccccccccccccccccccccccccccccccccc", directive:"conditional", pending:[1,2,3], mismatches:[{n:2, detail:"D"}]}} for feature "fix-a" whose preflight reports those shas and pending steps 1, 2, 3
    And the setup agent returns completed:true
    When /sdd-batch-execute runs it
    Then the run halts with gate "resume"
    And 0 "step:fix-a" agent calls are made

  @AC-30 @FR-2 @feature-301
  Scenario: Directive none with mismatches blocks before setup
    Given feature "fix-a" with directive "none" and a matching upfront record approval whose mismatches are [{n:2, detail:"D"}]
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "directive none: steps 2 mismatch"
    And 0 "setup:fix-a" agent calls are made

  @AC-31 @FR-2 @feature-301
  Scenario: A non-hex preflight sha blocks before validation
    Given feature "fix-a" whose preflight reports mainDevSha "origin/main-dev"
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "non-hex sha"
    And 0 "validate:" agent calls are made

  @AC-32 @FR-6 @prompt-contract @feature-301
  Scenario: The step prompt treats discovery as advisory and replaces AskUserQuestion with a blocker
    Given an in-progress feature with a pending step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains "the discovery digest is advisory", "re-verify every not-found claim" and "A confirmed miss is a blocker (F-04)"
    And it contains "Wherever the loaded skill text says AskUserQuestion, return result:'blocker'"
    And it contains "§5.7" and "carve-outs"
    And the "discover:<slug>:s3" prompt does not contain "Tree:"

  @AC-33 @FR-7 @prompt-contract @feature-301
  Scenario: The config-key wiring gate runs log-based at step time and at --final
    Given an in-progress feature with a pending step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains "check-config-wiring.mjs", "--final" and "keeps the step not-done"

  @AC-34 @FR-1 @prompt-contract @feature-301
  Scenario: Preflight falls back to ToolSearch, retries once, and names an unavailable lookup
    Given an implementation-ready feature "fix-a"
    When the "preflight:fix-a" prompt is rendered
    Then it contains "mcp__github__list_pull_requests", "ToolSearch", "retry once" and "PR lookup unavailable"
    And it contains "git cat-file -s" and "docs/roadmap/features/"

  @AC-35 @FR-3 @feature-301
  Scenario: A resume with an inert main-checkout hook blocks before any writer runs
    Given feature "fix-a" whose status is in-progress, whose last sdd-batch-setup fence has mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", and whose preflight reports hookFail "hooksPath"
    And approval {gate:'resume', decision:'proceed'}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "pre-commit hook inert in the main checkout \(hook-fail=hooksPath\)"
    And the message contains "pnpm install --frozen-lockfile" and "from the main session"
    And 0 "validate:", "setup:", "discover:", "step:", "write-plan:" or "integration-pr:" agent calls are made

  @AC-37 @FR-3 @feature-301
  Scenario: The hook precondition blocks only runs that would commit
    Given feature "fix-a" with pending steps 1, 2, 3, no approvals and preflight hookFail "hooksPath"
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made, the run halts with gate "upfront", it is not blocked, and its tooling_blockers contains an entry containing "hook-fail=hooksPath"
    When feature "fix-a" with pending steps has a 70000-byte context.md, no approvals and preflight hookFail "hooksPath"
    Then the run halts with gate "distill", it is not blocked, and its hook contains "hook-fail=hooksPath"
    When feature "fix-a" (in-progress, sdd-batch-setup fence mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", pending steps 1, 2, 3) has no approvals and preflight hookFail "hooksPath"
    Then the run halts with gate "resume", it is not blocked, and its hook contains "hook-fail=hooksPath"
    When feature "fix-a" resumes with approval {gate:'resume', decision:'proceed'} and preflight hookFail ""
    Then the run is not blocked and at least 1 "step:fix-a" agent call is made
    When feature "fix-a" (in-progress, sdd-batch-setup fence mainDev "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", steps 1 and 2 done) has approval {gate:'checkpoint:2', decision:'stop here'} and preflight hookFail "hooksPath"
    Then the stage is "stopped" and the run is not blocked
    When feature "fix-a" has all steps done, mergeOrderBlock "230 first", no merge-order approval and preflight hookFail "hooksPath"
    Then the run halts with gate "merge-order", it is not blocked, and its hook contains "hook-fail=hooksPath"
    When feature "fix-a" has all steps done, mergeOrderBlock "", and preflight hookFail "h"
    Then the run is blocked with a message matching "\(hook-fail=h\)" and 0 "promotion-plan:" or "write-plan:" agent calls are made

  @AC-38 @FR-5 @prompt-contract @feature-301
  Scenario: One shared, read-only precondition check of plain single commands, each printing its own status, accepting both hooksPath forms, run where each agent stands
    Given a matching upfront record approval for feature "fix-a"
    When the "setup:fix-a", "preflight:fix-a" and "step:fix-a:s1" prompts are rendered
    Then all three contain 'printenv HUSKY; echo "rc=$?" — pass:', "Else hook-fail=HUSKY.", 'command -v pnpm; echo "rc=$?" — pass: rc=0. Else hook-fail=pnpm.', 'git config core.hooksPath; echo "rc=$?" — pass:' and "Else hook-fail=hooksPath."
    And all three contain 'test -f "<H>/pre-commit"; echo "rc=$?" — pass: rc=0. Else hook-fail=h.', 'test -f "<H>/h"; echo "rc=$?" — pass: rc=0. Else hook-fail=h.', 'test -f "<B>/pre-commit"; echo "rc=$?"', "Else hook-fail=pre-commit.", 'git rev-parse --git-common-dir; echo "rc=$?"' and 'grep -qxF -- /.sdd-logs "<C>/info/exclude"; echo "rc=$?" — pass: rc=0. Else hook-fail=exclude.'
    And all three contain "A refused call ends the check with hook-fail=unknown" and "never the tool's display"
    And the numbered hook-check lines (lines starting with three spaces, a number and ") ") are identical in all three prompts, and each prompt has exactly 11 of them
    And every command on those lines (the text between ") " and " — pass:") ends with exactly one '; echo "rc=$?"', and with that suffix removed contains none of "$(", "`", "case ", "${", "{ ", ";", "&&", "||", " | ", " > " or ">>"
    And no numbered hook-check line contains "exit 0"
    And none of the three contains '"$M', 'cd "<M>', 'git -C "<M>', 'echo "hook=$?"', '${H%/_}', 'case "$H"', "sdd-husky.lock" or "pnpm exec husky"
    And the preflight prompt contains "hookFail" and "no cd, no git -C"

  @AC-39 @FR-5 @prompt-contract @feature-301
  Scenario: Every writer commit writes its message with the Write tool and captures hook output in .sdd-logs/
    Given any writer prompt (setup, step, write-plan, integration-pr)
    When it is rendered
    Then it contains "with the Write tool to .sdd-logs/msg-<N>.txt", "git commit -F .sdd-logs/msg-<N>.txt > .sdd-logs/commit-<N>.log 2>&1", "tail -n 20 .sdd-logs/commit-<N>.log", "git commit --amend --no-edit > .sdd-logs/commit-<N>.log 2>&1" and "timeout 600000"
    And it contains "Never use --no-verify"
    And it does not contain "SDD_MSG_EOF" or "git rev-parse --git-dir"

  @AC-40 @FR-2 @feature-301
  Scenario: A record whose pending list is re-ordered still matches
    Given the AC-4 preflight with pending steps 1, 2, 3
    And approval {gate:'upfront', decision:'proceed', record:{mainDev:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", dev:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash:"cccccccccccccccccccccccccccccccccccccccc", directive:"conditional", pending:[3,1,2], mismatches:[]}}
    When /sdd-batch-execute runs it
    Then 0 "validate:fix-a" agent calls are made and exactly 1 "setup:fix-a" call is made
    And a fresh upfront halt's record.pending is [1,2,3] when steps are reported in the order 3, 1, 2

  @AC-41 @FR-5 @prompt-contract @feature-301
  Scenario: The ledger-guard repair is amended only when it touched the ledger alone
    Given a matching upfront record approval for feature "fix-a"
    When the "setup:fix-a" prompt is rendered
    Then in the text after its first "ledger-guard.py", it contains "git add -- docs/roadmap/ledger/"
    And in that text the first index of "git diff --quiet" is lower than the first index of "--amend"
    And in that text it contains 'git diff --cached --quiet; echo "rc=$?"', "nothing to amend", '--fix; echo "rc=$?"', "- rc=0:" and "- any other rc:"

  @AC-42 @FR-7 @prompt-contract @feature-301
  Scenario: Background verification runs go through a wrapper script and poll a sentinel
    Given an in-progress feature with a pending code-bearing step 3
    When the "step:<slug>:s3" prompt is rendered
    Then it contains "with the Write tool .sdd-logs/run-<K>.sh", "run_in_background", ".sdd-logs/v-<K>.exit", "exit=PENDING" and "540"
    And it contains "lives only until this worktree is removed"

  @AC-43 @FR-10 @feature-301
  Scenario: A write-plan that made no commit blocks instead of halting at promotion
    Given feature "fix-a" with all steps done and no promotion approval
    And the write-plan agent returns {commits:[], notes:["pre-commit hook inert (hook-fail=hooksPath)"]}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "write-plan made no commit"
    And no gate is halted
    When the write-plan agent returns nothing
    Then the run is blocked with a message matching "write-plan made no commit: writer died"

  @AC-44 @FR-10 @feature-301
  Scenario: An integration PR writer that opened no PR blocks instead of reporting done
    Given feature "fix-a" with all steps done, a recorded promotion plan and approval {gate:'promotion', decision:'proceed'}
    And the integration-pr agent returns {url:"", commits:[], notes:["pre-commit hook inert (hook-fail=h)"]}
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "integration-pr incomplete: pre-commit hook inert"
    And the stage is not "done"
    When the integration-pr agent returns {url:"", commits:[], notes:[]}
    Then the run is blocked with a message matching "integration-pr incomplete: no PR url"
    When the integration-pr agent returns {url:"https://github.com/o/r/pull/1", commits:[], notes:["plan already applied at the dev-branch tip"]}
    Then the stage is "done" and prUrl is "https://github.com/o/r/pull/1"
    And the "integration-pr:fix-a" prompt contains "Open the PR only if the promotion commit is pushed now"

  @AC-46 @FR-2 @feature-301
  Scenario: A hand-edited record whose pending or mismatches is not an array re-validates
    Given feature "fix-a" whose preflight reports mainDevSha "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", devSha "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash "cccccccccccccccccccccccccccccccccccccccc" and pending steps 1, 2, 3
    And approval {gate:'upfront', decision:'proceed', record:{mainDev:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", dev:"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", specHash:"cccccccccccccccccccccccccccccccccccccccc", directive:"conditional", pending:[1,2,3]}}
    When /sdd-batch-execute runs it
    Then exactly 1 "validate:fix-a" agent call is made
    And the run halts with gate "upfront"
    And 0 "setup:fix-a" agent calls are made

  @AC-47 @FR-3 @feature-301
  Scenario: A hook-precondition failure blocks setup with the remedy keyed on its clause
    Given a matching upfront record approval for feature "fix-a" whose preflight reports hookFail "pnpm"
    When /sdd-batch-execute runs it
    Then the run is blocked with a message matching "pre-commit hook inert in the main checkout \(hook-fail=pnpm\)"
    And the message contains "provision pnpm 9.15.9"
    And 0 "validate:", "setup:" or "step:" agent calls are made
    When the preflight reports hookFail "HUSKY"
    Then the run is blocked with a message containing "unset HUSKY"
    When the preflight reports hookFail "exclude"
    Then the run is blocked with a message matching "commit precondition unmet in the main checkout \(hook-fail=exclude\)"
    And the message contains "/.sdd-logs" and "never a workflow agent"
    When the preflight reports hookFail " hook-fail=pnpm "
    Then the run is blocked with a message containing "(hook-fail=pnpm)" and not containing "hook-fail=hook-fail"

  # ─── namespace-relative config consumers (feature 304) ──────────────────────
  # Cross-cutting: the cross-service relative-read outline, the config-wiring gate rules and characterizations,
  # registry respelling, the strat-lab skill key and the canonical config doubles. Single-service rules live in
  # services/xstockstrat-<svc>/acceptance/config-keys-relative-consumers.feature. Provenance: @feature-304.
  # Not promoted (carried by the 296 @AC-6 scenario): 304 @AC-8. "AC-n" inside these scenarios means 304 @AC-n.

  @AC-2 @FR-1 @FR-6 @feature-304
  Scenario Outline: A rewritten reader returns the stored value with the alias off
    Given the marker row "relative_keys_v1" is absent
    And namespace "<ns>" stores key "<key>" = <stored>
    When the "<service>" reader for "<key>" is evaluated
    Then it returns <stored>, not its code default <default>
    # In every row <stored> differs from <default>, so a reader that misses the key fails the row.

    Examples:
      | service    | ns         | key                      | stored | default |
      | indicators | indicators | sandbox.timeout_ms       | 15000  | 5000    |
      | ledger     | ledger     | export.max_window_days   | 30     | 365     |
      | identity   | identity   | jwt.access_ttl_seconds   | 1800   | 900     |
      | notify     | notify     | fanout.min_severity      | 3      | 2       |
      | portfolio  | portfolio  | risk.max_drawdown_pct    | 0.2    | 0.1     |

  @AC-7 @FR-3 @feature-304
  Scenario: The baseline is empty and the kind is gone
    Given every consumer literal is relative
    When "node scripts/check-config-wiring.mjs --final" runs
    Then it exits 0 and scripts/config-wiring.json holds no prefixed-read entry
    And a baseline file that still contains an entry of kind "prefixed-read" makes the gate exit 2

  @AC-9 @FR-4 @feature-304
  Scenario: A list receiver reading a relative key is unattributed
    # Characterization only: attribute() is unchanged and picks a listed namespace only by a "<ns>." key prefix;
    # no consumer reads through a list receiver after this feature (trading's s.cfgW is "trading").
    Given a registry receiver that lists the namespaces ["trading", "platform"]
    And a reader on that receiver calls GetString("trading_state", "HALTED")
    And key "trading_state" is stored in both "trading" and "platform"
    When the config-wiring gate runs with --final
    Then the read of "trading_state" on that receiver is reported as unattributed
    And the gate exits non-zero

  @AC-10 @FR-4 @feature-304
  Scenario: A relative read under a prefixed prefix-catalog row is judged by the stored set
    # Characterization only (operator sign-off 2026-11-09): excluded() is unchanged; the read is clean because
    # its relative row is stored, not because the prefix-catalog entry matches it.
    Given the heal catalog lists the prefix entry "indicators.sandbox." for namespace "indicators"
    And namespace "indicators" stores "sandbox.timeout_ms"
    And a reader on an "indicators" receiver calls getInt("sandbox.timeout_ms")
    When the config-wiring gate runs with --final
    Then no read-unseeded or prefixed-read finding is reported for it

  @AC-11 @FR-5 @feature-304
  Scenario: The caveat is gone and the scan covers consumer banners
    Given the contract release and this feature are complete
    When "node scripts/check-config-wiring.mjs --doc-check" runs
    Then it passes
    And a services/xstockstrat-trading/CLAUDE.md that contains "via the alias until" makes it fail
    And no CLAUDE.md contains "Target form is namespace-relative, cutover in feature 296"

  @AC-13 @FR-4 @feature-304
  Scenario: The registry's dynamic key lists are respelled relative
    Given scripts/config-wiring.json registers the dynamic keys of marketdata's resolveFundamentals and GetFundamentalsMulti as "marketdata.fmp.cache_ttl_hours" and "marketdata.finnhub.cache_ttl_hours"
    When the lists are respelled and "node scripts/check-config-wiring.mjs --final" runs
    Then the registered keys are "fmp.cache_ttl_hours" and "finnhub.cache_ttl_hours"
    And the gate exits 0 and reports no prefixed-read finding for them

  @AC-14 @FR-4 @feature-304 @feature-390
  Scenario: The retired broker.paper key has no baseline entry, no stored-set entry and no catalog row
    Given the key "broker.paper" of namespace "trading" is retired and no service source file reads it
    When scripts/config-wiring.json, scripts/config-wiring-stored.json and scripts/config-heal/catalog.tsv are searched for "broker.paper" and "node scripts/check-config-wiring.mjs --final" runs
    Then none of the three files contains "broker.paper"
    And the gate exits 0 and prints no STALE line for it

  @AC-15 @FR-5 @feature-304
  Scenario: The strat-lab backtest skill names the relative key
    Given plugins/strat-lab/skills/backtest/SKILL.md line 81 names the analysis key "analysis.engine.fundamentals_blend_strategy_id"
    When this feature is complete
    Then the line names key "engine.fundamentals_blend_strategy_id" under namespace "analysis"
    And the string "analysis.engine.fundamentals_blend_strategy_id" no longer appears in the file

  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: ingest is Go.
  # Extended by @feature-395: Examples row notify.
  @AC-17 @FR-2 @feature-304
  Scenario Outline: A canonical config double rejects a key spelled with a namespace prefix
    Given the <lang> canonical config double <double> for namespace "<ns>"
    When a test <trigger>s it with the key "<bad_key>"
    Then the test fails immediately, naming "<bad_key>" and its relative spelling
    And built with "any.key" = 7 it returns 7 for "any.key"
    # <trigger> is "build" for constructors (Go MustSnapshotWatcher, Python snapshot_watcher: they return a real
    # watcher whose reads go through the shared core, which is not edited) and "read" for standalone fakes.
    # trading's MustSnapshotWatcher rejects BOTH "trading." and "platform." prefixes in either namespace, so a stale
    # "platform.trading_state" fixture cannot pass and then match the HALTED code default.

    Examples:
      | lang   | double                                              | ns         | trigger | bad_key              |
      | Go     | trading config.MustSnapshotWatcher                  | trading    | build   | trading.any.key      |
      | Go     | trading config.MustSnapshotWatcher                  | trading    | build   | platform.any.key     |
      | Go     | trading config.MustSnapshotWatcher                  | platform   | build   | platform.any.key     |
      | Go     | marketdata config.MustSnapshotWatcher               | marketdata | build   | marketdata.any.key   |
      | Go     | marketdata fakeCfg                                  | marketdata | read    | marketdata.any.key   |
      | Go     | marketdata fakeIntGetter                            | marketdata | read    | marketdata.any.key   |
      | Go     | portfolio config.MustSnapshotWatcher                | portfolio  | build   | portfolio.any.key    |
      | Go     | portfolio fakeConfig                                | portfolio  | read    | portfolio.any.key    |
      | Go     | notify config.MustSnapshotWatcher                   | notify     | build   | notify.any.key       |
      | Python | analysis snapshot_watcher(namespace="analysis")     | analysis   | build   | analysis.any.key     |
      | Python | analysis snapshot_watcher(namespace="marketdata")   | marketdata | build   | marketdata.any.key   |
      | Python | indicators snapshot_watcher                         | indicators | build   | indicators.any.key   |
      | Go     | ingest config.MustSnapshotWatcher                   | ingest     | build   | ingest.any.key       |
      | Python | agent install_watcher                               | agent      | build   | agent.any.key        |
      | Python | agent install_watcher                               | indicators | build   | indicators.any.key   |

  # Promoted from docs/roadmap/features/300-fix-sandbox-memory-cap/acceptance.feature (C-16); backed by
  # scripts/tests/test_homelab_release_env.py (the mem-limit mutations next to the other render-oracle cases).
  # Value changed 2147483648 -> 805306368 with operator sign-off 2026-11-25 (C-16; 300 context.md).
  @AC-9 @FR-3 @regression @feature-300
  Scenario: The homelab render oracle asserts the indicators memory limit
    Given the rendered homelab compose configuration
    When mem_limit and memswap_limit of xstockstrat-indicators are both 805306368
    Then the render oracle passes
    When either is deleted or set to a different value
    Then the render oracle reports the label "mem-limit:xstockstrat-indicators" and prints no value

  # ─── dead config row proof (feature 305) ─────────────────────────────────────
  # Cross-cutting: the deadRowVerdict evaluator in scripts/check-config-wiring.mjs. The migration rules are in
  # services/xstockstrat-config/acceptance/config-dead-rows-prune.feature. Provenance: @feature-305.
  # Not promoted (one-time or already carried): 305 @AC-7, @AC-8, @AC-9, @AC-10. "AC-n" inside these scenarios means 305 @AC-n.

  @AC-3 @FR-3 @feature-305
  Scenario: A row is kept when a subscriber's coverage log is missing
    Given "marketdata" / "alpaca.paper" has no static reader and zero config.read_key hits in either spelling over the window
    And subscriber "analysis" did not log config.read_coverage for namespace "marketdata" in one 6 h bin
    When deadRowVerdict is evaluated for ("marketdata", "alpaca.paper")
    Then the verdict is "kept:missing-coverage" and the dead-row migration does not delete the row

  @AC-4 @FR-3 @feature-305
  Scenario: A namespace with a UI reader is never proven dead
    Given a fixture row "ui" / "fixture.unread" has no static reader in the services and zero config.read_key hits
    And xstockstrat-ui reads namespace "ui"
    When deadRowVerdict is evaluated for ("ui", "fixture.unread")
    Then the verdict is "kept:ui-reader"

  @AC-5 @FR-3 @feature-305
  Scenario: A hit in the old spelling keeps the row
    Given the evidence holds one config.read_key line "ns=analysis key=analysis.opportunity.sparkline_bars"
    When deadRowVerdict is evaluated for ("analysis", "opportunity.sparkline_bars")
    Then the verdict is "kept:read-hit"

  # ─── config keys alias removal (feature 306) ───────────────────────────────
  # Cross-cutting: the config-wiring gate (scripts/check-config-wiring.mjs, scripts/config-wiring.json) has no form-mismatch kind.
  # Single-service rules live in services/xstockstrat-config/acceptance/config-keys-alias-removal.feature and
  # services/xstockstrat-agent/acceptance/config-keys-alias-removal.feature. Provenance: @feature-306.
  # Not promoted (one-time): 306 @AC-6, @AC-7. "AC-n" inside these scenarios means 306 @AC-n.

  @AC-5 @FR-5 @feature-306
  Scenario: The gate has no form-mismatch kind
    Given a tree whose service reads key "analysis.opportunity.refresh_hour_utc" while the stored key is "opportunity.refresh_hour_utc"
    When "node scripts/check-config-wiring.mjs --final" runs
    Then the gate reports exactly one "prefixed-read" finding for analysis / analysis.opportunity.refresh_hour_utc and no "seeded-unread", "read-unseeded" or "form-mismatch" finding
    And a scripts/config-wiring.json entry of kind "form-mismatch" fails baseline validation

  # Promoted from @feature-307 (ui-env-themed-bundles): UI theme label guard and --no-ff promotion sync.
  @AC-6 @FR-6 @feature-307
  Scenario: Each deploy workflow ships its environment's themed image under unchanged tags
    Given a push to main-dev triggers deploy-dev.yml and a push to main triggers deploy-prod.yml
    When each run's xstockstrat-ui image is pulled and its /app/build/client/_app/immutable/assets is inspected
    Then the main-dev image (tags <short-sha>, latest-dev) contains the Nocturne --primary value
    And the main image (tags <short-sha>, latest) contains the production --primary value

  @AC-15 @FR-14 @feature-307
  Scenario: A tag cannot be re-themed
    Given ghcr.io/davcs86/xstockstrat/xstockstrat-ui:abc1234 exists with label io.xstockstrat.ui-theme="production"
    When docker-build.yml builds xstockstrat-ui for image_tag "abc1234" with ui_theme "staging"
    Then the job fails with "refusing to re-theme" before pushing, and the existing tag's digest is unchanged

  @AC-16 @FR-14 @feature-307
  Scenario Outline: Deploy paths enforce the UI theme label
    Given xstockstrat-ui:abc1234 carries theme label "<label>"
    When <workflow> targets environment "<target>" with image_tag "abc1234"
    Then <outcome>

    Examples:
      | workflow       | label      | target     | outcome                                                            |
      | deploy-homelab | production | staging    | the run fails before deploying, naming "production" and "staging"  |
      | deploy-homelab | staging    | production | the run fails before deploying, naming "staging" and "production"  |
      | deploy-homelab | staging    | staging    | the deploy proceeds                                                |
      | deploy-homelab | <none>     | staging    | the deploy proceeds with no warning                                |
      | deploy-homelab | <none>     | production | the deploy proceeds and logs a warning naming the unlabelled image |
      | staging-up     | production | staging    | the run fails before deploying, naming "production" and "staging"  |
      | staging-up     | staging    | staging    | the deploy proceeds                                                |
      | prod-up        | staging    | production | the run fails before deploying, naming "staging" and "production"  |
      | prod-up        | production | production | the deploy proceeds                                                |
      | deploy.yml     | staging    | production | the run fails before deploying, naming "staging" and "production"  |
      | prod-up        | <none>     | production | the deploy proceeds and logs a warning naming the unlabelled image |

  @AC-18 @FR-14 @feature-307
  Scenario: A promotion never makes dev and prod build the same SHA
    Given main-dev at commit D and a promotion that merges D into main as merge commit M
    When sync-main-to-maindev.yml syncs main back into main-dev
    Then main-dev's new tip is a merge commit whose SHA differs from M
    And deploy-dev builds xstockstrat-ui:<that SHA> with theme "staging" while deploy-prod builds xstockstrat-ui:<M> with theme "production"
    And CI fails if sync-main-to-maindev.yml's merge command lacks "--no-ff"

  @AC-19 @FR-15 @feature-307
  Scenario: Promotion detects "nothing to promote" by content, not commit count
    Given main-dev's only commits not on main are --no-ff sync merge commits with no content change since the merge base
    When promote.yml runs
    Then it exits non-zero with "Nothing to promote" and opens no PR
    And when main-dev holds one real content change since the merge base, it opens the promotion PR

  @AC-20 @FR-15 @feature-307
  Scenario: The two post-promotion sync runs land in sequence
    Given a promotion pushes merge commit M to main, followed shortly by status commit S
    When sync-main-to-maindev.yml runs for M and for S
    Then the second run starts only after the first finishes, and both runs succeed
    And main-dev ends up containing both M and S

  # ─── homelab otel host.provider (feature 332) ──────────────────────────────
  # Cross-cutting: host.provider spans all 12 runtimes, the homelab compose/SOPS/CI guard, the DO specs and
  # docs/patterns/observability.md. "AC-n" inside these scenarios means 332 @AC-n. The changes to 279 @AC-13,
  # 279 @AC-22 and 302 @AC-9 are annotated in place.

  @AC-1 @FR-1 @feature-332
  Scenario: Every runtime stamps host.provider on all three signals
    Given a service of each of the 12 runtimes starts with OTEL_ENABLED=true and HOST_PROVIDER=homelab
    When it records one span, one metric data point and one log record through an in-memory exporter
    Then each of the three exported resources contains the attribute host.provider="homelab" alongside service.name, deployment.environment and platform="xstockstrat"

  @AC-2 @FR-1 @feature-332
  Scenario: host.provider is stamped for DO as well
    Given the trading service starts with OTEL_ENABLED=true and HOST_PROVIDER=digitalocean
    When it exports a span
    Then the span's resource has host.provider="digitalocean"

  @AC-3 @FR-2 @feature-332
  Scenario: Unset HOST_PROVIDER yields the documented default and does not block startup
    Given the ingest service starts with OTEL_ENABLED=true and HOST_PROVIDER unset
    When telemetry initialises
    Then the service reaches SERVING and its exported resource has host.provider="unknown"

  @AC-4 @FR-2 @feature-332
  Scenario: Unrecognised HOST_PROVIDER is normalised, not fatal
    Given the ledger service starts with OTEL_ENABLED=true and HOST_PROVIDER="aws"
    When telemetry initialises
    Then the service reaches SERVING and exports host.provider="unknown" rather than "aws"

  @AC-13 @FR-2 @feature-332
  Scenario: Only the exact lowercase value is accepted
    Given the config service starts with OTEL_ENABLED=true and HOST_PROVIDER="Homelab"
    When telemetry initialises
    Then the service reaches SERVING and exports host.provider="unknown"

  @AC-5 @FR-2 @feature-332
  Scenario: Telemetry disabled still starts cleanly
    Given the notify service starts with OTEL_ENABLED=false and HOST_PROVIDER=homelab
    When the process initialises
    Then it reaches SERVING and exports no telemetry

  @AC-6 @FR-3 @FR-6 @feature-332
  Scenario: Rendered homelab compose enables telemetry for every service
    Given a release .env built by scripts/homelab-release-env.py from an APP_ENV carrying OTEL_EXPORTER_OTLP_ENDPOINT='https://otlp.example.test/otlp' and OTEL_EXPORTER_OTLP_HEADERS='Authorization=Basic dGVzdA=='
    When scripts/homelab-render-check.sh renders deploy/homelab/compose.yml
    Then for each of the 12 runtime services (every service except db-migrator) OTEL_ENABLED is "true", HOST_PROVIDER is "homelab", OTEL_EXPORTER_OTLP_ENDPOINT is non-empty and OTEL_EXPORTER_OTLP_HEADERS starts with "Authorization=", and the failed-check list is []

  @AC-7 @FR-3 @FR-6 @feature-332
  Scenario Outline: Render check fails when a service would ship without telemetry wiring
    Given a rendered compose in which the <service> service has <broken>
    When deploy/homelab/render-assert.jq runs
    Then its failed-check list contains "<label>", contains no environment value, and the check exits non-zero

    Examples:
      | service            | broken                                  | label                      |
      | xstockstrat-ui     | OTEL_ENABLED "false"                    | otel:xstockstrat-ui        |
      | xstockstrat-trading | OTEL_EXPORTER_OTLP_HEADERS "SECRETPROBE" | otel:xstockstrat-trading |

  @AC-14 @FR-6 @feature-332
  Scenario: Render check fails when a service would ship with the wrong host provider
    Given a rendered compose in which the xstockstrat-analysis service has HOST_PROVIDER "digitalocean"
    When deploy/homelab/render-assert.jq runs
    Then its failed-check list contains "host-provider:xstockstrat-analysis", contains no environment value, and the check exits non-zero

  @AC-8 @FR-4 @feature-332
  Scenario: Homelab resolves the OTLP keys from SOPS and never logs them
    Given a SOPS file whose common namespace holds OTEL_EXPORTER_OTLP_ENDPOINT="https://otlp.example.test/otlp" and OTEL_EXPORTER_OTLP_HEADERS="Basic dGVzdA=="
    When "sops_secrets.py resolve --env staging --target homelab" runs
    Then the APP_ENV export contains both keys, the summary lists each as "sops", and "dGVzdA==" appears in no stderr line and in no stdout line other than an "::add-mask::" command

  @AC-9 @FR-4 @feature-332
  Scenario: The homelab resolver prefixes the header exactly once
    Given the SOPS common.OTEL_EXPORTER_OTLP_HEADERS is "Basic dGVzdA=="
    When "sops_secrets.py resolve --env staging --target homelab" runs
    Then the exported APP_ENV contains the line OTEL_EXPORTER_OTLP_HEADERS='Authorization=Basic dGVzdA==', and a resolved value already starting "Authorization=" is exported with a single prefix

  @AC-16 @FR-4 @feature-332
  Scenario: A missing OTLP key fails the compose render before any ship step
    Given a release .env with OTEL_EXPORTER_OTLP_ENDPOINT but without OTEL_EXPORTER_OTLP_HEADERS
    When scripts/homelab-render-check.sh renders deploy/homelab/compose.yml
    Then it exits non-zero and its filtered output reads "required variable OTEL_EXPORTER_OTLP_HEADERS is missing a value"

  @AC-17 @FR-4 @feature-332
  Scenario: DO secret resolution is unchanged
    Given the same SOPS file
    When the DO app spec is rendered with scripts/do-render-app-spec.py
    Then OTEL_EXPORTER_OTLP_ENDPOINT and OTEL_EXPORTER_OTLP_HEADERS are filled exactly as before this feature, and the keys remain optional (required=False) for the DO target

  # Feature 337: extended by 337 @AC-9, @AC-19 and @AC-20 (label query preferred, join pre-aggregated).
  @AC-10 @FR-5 @feature-332
  Scenario: The documented PromQL query selects by host_provider within one environment
    Given the single fenced promql block tagged otel-guard:host-provider in docs/patterns/observability.md
    When scripts/check-otel-produced-signals.sh scans it
    Then its brackets balance; every metric it selects is registered in packages/otel/produced-signals.tsv (rpc_server_duration_milliseconds_count and target_info); the rpc_server_duration_milliseconds_count selector carries deployment_environment="staging" and the server-streaming rpc_method!~ exclusion byte-identical to the one in packages/otel/alerts/alert-rules.yaml; the target_info selector carries deployment_environment="staging" and host_provider="homelab"; and the join is on (job, instance, deployment_environment) group_left (host_provider) over group by (job, instance, deployment_environment, host_provider)

  @AC-11 @FR-5 @feature-332
  Scenario: The documented LogQL query selects by host_provider within one environment
    Given the single fenced logql block tagged otel-guard:host-provider in docs/patterns/observability.md
    When scripts/check-otel-produced-signals.sh scans it
    Then its brackets and quotes balance, its stream {service_name="analysis"} is registered, and it filters both deployment_environment="staging" and host_provider="homelab"

  # Feature 337: extended by 337 @AC-9, @AC-19 and @AC-20 (label query preferred, join pre-aggregated).
  # Changed by @feature-336: Python now sets service.instance.id like Go, Node and UI.
  @AC-12 @FR-7 @feature-332
  Scenario: Documentation states the attribute contract
    Given docs/patterns/observability.md after this feature
    When a reader looks up the resource attributes
    Then it lists host.provider with values "digitalocean", "homelab" and "unknown", states that an unset or unrecognised value resolves to "unknown", states that Go, Node, UI and Python set service.instance.id to "<host.provider>-<service.name>", states "Do not set OTEL_RESOURCE_ATTRIBUTES", gives one copy-paste PromQL and one LogQL example that each filter both deployment_environment and host_provider (staging and production share one Grafana instance), states the homelab egress precondition, and lists a manual post-deploy check: count(group by (job) (target_info{deployment_environment="staging", host_provider="homelab"})) returns at least 11 jobs on an idle homelab stack and 12 after one UI login, the documented PromQL returns at least 1 series after one RPC, and an empty target_info result 5 minutes after a healthy deploy means blocked egress

  @AC-15 @FR-8 @feature-332
  Scenario: Every deployment target sets HOST_PROVIDER per the target table
    Given the app specs .do/app.dev.yaml and .do/app.yaml and the local docker-compose.yml after this feature
    When their top-level envs are read
    Then .do/app.dev.yaml and .do/app.yaml each contain key HOST_PROVIDER with value "digitalocean", .do/app.yaml keeps OTEL_ENABLED "false", and docker-compose.yml sets no HOST_PROVIDER

  @AC-18 @FR-3 @feature-332 @feature-390
  Scenario: Homelab staging reports the staging environment
    Given TARGET_ENV=staging
    When scripts/homelab-release-env.py builds the release .env and scripts/homelab-render-check.sh renders it
    Then all 12 app services have APPLICATION_ENV "staging", no service has TRADING_MODE, and only xstockstrat-trading has LIVE_TRADING_ENABLED, which is "false" when the deploy job sets no value

  # Extended by @feature-336: Examples rows analysis, ingest, indicators and agent.
  @AC-19 @FR-1 @feature-332
  Scenario Outline: The series discriminator is deterministic per provider and service
    Given the <service> service starts with OTEL_ENABLED=true and HOST_PROVIDER=homelab
    When it exports a metric data point
    Then its resource has service.instance.id="<instance>"

    Examples:
      | service    | instance           |
      | trading    | homelab-trading    |
      | ledger     | homelab-ledger     |
      | ui         | homelab-ui         |
      | analysis   | homelab-analysis   |
      | ingest     | homelab-ingest     |
      | indicators | homelab-indicators |
      | agent      | homelab-agent      |

  @AC-20 @FR-3 @FR-6 @feature-332
  Scenario: A release .env cannot switch off homelab telemetry or change its provider
    Given an APP_ENV carrying OTEL_ENABLED=false and HOST_PROVIDER=digitalocean, which reach the pipeline-built release .env unchanged
    When scripts/homelab-render-check.sh renders deploy/homelab/compose.yml with that .env
    Then every one of the 12 runtime services still has OTEL_ENABLED "true" and HOST_PROVIDER "homelab", and the failed-check list is []

  # Changed by @feature-336: Python now exports "<host.provider>-<service.name>"; the SDK-generated per-process id is gone.
  @AC-21 @FR-1 @feature-332
  Scenario: A Python service's instance id is identical across process starts
    Given the indicators service starts twice in a row with OTEL_ENABLED=true and HOST_PROVIDER=homelab
    When each process exports a metric data point
    Then both exported resources have service.instance.id="homelab-indicators"

  @AC-22 @FR-1 @feature-332
  Scenario: A deploy spec that sets OTEL_RESOURCE_ATTRIBUTES is rejected
    Given deploy/homelab/compose.yml sets OTEL_RESOURCE_ATTRIBUTES to "host.provider=digitalocean"
    When scripts/check-otel-produced-signals.sh scans the deploy specs (.do/app.yaml, .do/app.dev.yaml, docker-compose.yml, deploy/homelab/compose.yml)
    Then it exits non-zero with a hit tagged "AC-22 P4-resattr" that names deploy/homelab/compose.yml and the line

  @AC-23 @FR-3 @feature-332
  Scenario: The span-derived metrics guard covers the homelab compose
    Given deploy/homelab/compose.yml sets OTEL_TRACES_SAMPLER to "traceidratio"
    When scripts/check-otel-produced-signals.sh scans the deploy specs
    Then it exits non-zero with a hit tagged "AC-17 P4-sampler" that names deploy/homelab/compose.yml and the line

  # ─── python instance id (feature 336) ───────────────────────────────────────
  # Provenance: @feature-336. "AC-n" inside these scenarios means 336 @AC-n. Not promoted: @AC-1 (carried by the 332 @AC-19
  # rows), @AC-4 (carried by 332 @AC-21), @AC-6 (carried by 332 @AC-12), @AC-5, @AC-10, @AC-12, @AC-13, @AC-14 (one-off migration
  # checks), @AC-9 (duplicates 332 @AC-4) and the @manual @AC-7, @AC-8, @AC-18.

  @AC-2 @FR-1 @feature-336
  Scenario: A Python service exports a provider-prefixed instance id on DigitalOcean
    Given the analysis service starts with OTEL_ENABLED=true, HOST_PROVIDER=digitalocean and SERVICE_NAME=analysis
    When it exports a metric data point
    Then its resource has service.instance.id "digitalocean-analysis"

  @AC-3 @FR-2 @feature-336
  Scenario Outline: An unset or unrecognised provider yields the unknown instance-id prefix
    Given the ingest service starts with OTEL_ENABLED=true, SERVICE_NAME=ingest and HOST_PROVIDER <provider_state>
    When it reaches SERVING and exports a metric data point
    Then its resource has service.instance.id "unknown-ingest"

    Examples:
      | provider_state   |
      | unset            |
      | set to "aws"     |
      | set to "Homelab" |

  @AC-11 @FR-5 @feature-336
  Scenario: The observability doc's post-deploy check adds the instance-prefix count
    Given docs/patterns/observability.md after this feature, whose existing host_provider="homelab" count is already present
    When its "Post-deploy check" list is read
    Then it adds a count by instance=~"homelab-.+" with the same thresholds: at least 11 jobs on an idle stack and 12 after one UI login

  @AC-15 @FR-4 @feature-336
  Scenario: The observability doc's relabel-once risk names the Python series
    Given docs/patterns/observability.md after this feature
    When its "Open risks" relabel-once item is read
    Then it names the Python series alongside Go, Node and UI

  @AC-16 @FR-4 @feature-336
  Scenario: The observability doc states the instance bullet for all 12 jobs
    Given docs/patterns/observability.md after this feature
    When the post-deploy bullet describing the instance label is read
    Then it says instance is homelab-<job> for all 12 jobs

  @AC-17 @FR-5 @feature-336
  Scenario: The observability doc documents the instance-prefix Loki selector
    Given docs/patterns/observability.md after this feature
    When its log-filter guidance is read
    Then it documents {service_instance_id=~"homelab-.+"} as covering all 12 services

  @AC-2 @FR-1 @FR-2 @feature-337
  Scenario Outline: Every runtime exports host.provider on each datapoint through its real init pipeline
    Given <service> starts with OTEL_ENABLED=true, HOST_PROVIDER=digitalocean and APPLICATION_ENV=staging against a local OTLP receiver
    When it records one counter increment and flushes through its real init pipeline
    Then every datapoint decoded from the /v1/metrics request body has attribute host.provider="digitalocean", equal to that request's resource host.provider

    Examples:
      | service                |
      | xstockstrat-trading    |
      | xstockstrat-portfolio  |
      | xstockstrat-marketdata |
      | xstockstrat-ledger     |
      | xstockstrat-identity   |
      | xstockstrat-notify     |
      | xstockstrat-config     |
      | xstockstrat-ui         |
      | xstockstrat-analysis   |
      | xstockstrat-ingest     |
      | xstockstrat-indicators |
      | xstockstrat-agent      |

  # Changed by @feature-396: config is Go; behavior unchanged (wording only).
  @AC-3 @FR-1 @feature-337
  Scenario: Non-RPC instruments are labeled too
    Given config initialised by telemetry.Init with HOST_PROVIDER=homelab
    When SetListenerUp(true) and RecordWatchTerminated("client_error") run and metrics flush
    Then the decoded datapoints of config.listener_up and config.watch.terminated each carry host.provider="homelab", and config.watch.terminated still carries reason="client_error"

  @AC-4 @FR-2 @feature-337
  Scenario: The label reuses the 332 normaliser
    Given the ledger service starts with OTEL_ENABLED=true and HOST_PROVIDER="Homelab"
    When it exports one counter increment and its resource
    Then the datapoint has host.provider="unknown" and the resource has host.provider="unknown"

  # Changed by @feature-393, operator-signed 2026-12-25: the ledger uses the Go telemetry seam; so do identity (@feature-394) and notify (@feature-395).
  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: ingest is Go.
  # Changed by @feature-393, operator-signed 2026-12-25: the ledger uses the Go telemetry seam; so does identity (@feature-394).
  # Changed by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-25: config uses the Go telemetry seam.
  @AC-5 @FR-3 @feature-337
  Scenario Outline: A labeling failure never loses a batch
    Given <service>'s exporter wrapper with provider "homelab" around a fake inner exporter, each batch holding 2 datapoints, and <seam> on every export
    When two batches are exported
    Then the inner exporter receives both original batches with no host.provider added and unchanged values, and exactly one warning containing "host_provider" is logged

    Examples:
      | service                | seam                                        |
      | xstockstrat-trading    | the stamp function panics from its 2nd call |
      | xstockstrat-portfolio  | the stamp function panics from its 2nd call |
      | xstockstrat-marketdata | the stamp function panics from its 2nd call |
      | xstockstrat-ledger     | the stamp function panics from its 2nd call |
      | xstockstrat-identity   | the stamp function panics from its 2nd call |
      | xstockstrat-notify     | the stamp function panics from its 2nd call |
      | xstockstrat-config     | the stamp function panics from its 2nd call |
      | xstockstrat-ui         | the scopeMetrics getter throws              |
      | xstockstrat-analysis   | _labelled raises                            |
      | xstockstrat-ingest     | the stamp function panics from its 2nd call |
      | xstockstrat-indicators | _labelled raises                            |
      | xstockstrat-agent      | _labelled raises                            |

  @AC-8 @FR-6 @feature-337
  Scenario: Existing label-allowlist tests stay green with no edit
    Given the UI bffAllowlist test and each service's telemetry label test
    When they run against the changed code
    Then they pass with no edit to any expected key set, because the label is added after aggregation and in-memory readers never see it

  @AC-9 @FR-7 @feature-337
  Scenario: The documented label query is guarded
    Given docs/patterns/observability.md has exactly one promql block tagged otel-guard:host-provider-label whose rpc_server_duration_milliseconds_count selector carries deployment_environment="staging", host_provider="homelab" and the stream exclusion, and no target_info
    When scripts/check-otel-produced-signals.py runs
    Then it exits 0, and exits 1 with a "337-AC-9 P6" row when host_provider="homelab" or deployment_environment="staging" is removed from that selector, when a second label-tagged block is added, or when target_info is added, and with an "AC-17 P4" row when the stream exclusion is removed

  # Changed by @feature-393, operator-signed 2026-12-25: the ledger uses the Go telemetry seam; so do identity (@feature-394) and notify (@feature-395).
  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: ingest is Go.
  # Changed by @feature-393, operator-signed 2026-12-25: the ledger uses the Go telemetry seam; so does identity (@feature-394).
  # Changed by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-25: config uses the Go telemetry seam.
  @AC-13 @FR-1 @FR-6 @feature-337
  Scenario Outline: A datapoint that already carries host.provider ends with exactly one such key
    Given <service> records a counter with attributes {host.provider="x", outcome="ok"} and HOST_PROVIDER=homelab
    When it is exported through its exporter wrapper
    Then the exported datapoint has exactly one host.provider key with value "homelab" and outcome="ok", and the input batch afterwards has host.provider="<input after>"

    Examples:
      | service                | input after |
      | xstockstrat-trading    | homelab     |
      | xstockstrat-portfolio  | homelab     |
      | xstockstrat-marketdata | homelab     |
      | xstockstrat-ledger     | homelab     |
      | xstockstrat-identity   | homelab     |
      | xstockstrat-notify     | homelab     |
      | xstockstrat-config     | homelab     |
      | xstockstrat-ui         | x           |
      | xstockstrat-analysis   | x           |
      | xstockstrat-ingest     | homelab     |
      | xstockstrat-indicators | x           |
      | xstockstrat-agent      | x           |

  @AC-14 @FR-6 @feature-337
  Scenario Outline: A delta temporality preference survives the wrapper
    Given OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=delta and <service> initialised with HOST_PROVIDER=homelab
    When a counter is exported through its real init pipeline
    Then the decoded sum has aggregationTemporality 1 (DELTA) and carries host.provider="homelab"

    Examples:
      | service            |
      | xstockstrat-ledger |
      | xstockstrat-ui     |

  # Extended by @feature-393, @feature-394 and @feature-395: Examples rows ledger, identity and notify.
  # Extended by @feature-397: Examples row ingest.
  # Extended by @feature-396: Examples row config.
  @AC-15 @FR-1 @feature-337
  Scenario Outline: The Go wrapper labels every data type
    Given a ResourceMetrics holding one datapoint each of Gauge, Sum, Histogram and ExponentialHistogram over int64 and float64
    When <service>'s exporter wrapper exports it
    Then all 8 datapoints carry host.provider="homelab"

    Examples:
      | service                |
      | xstockstrat-trading    |
      | xstockstrat-portfolio  |
      | xstockstrat-marketdata |
      | xstockstrat-ledger     |
      | xstockstrat-identity   |
      | xstockstrat-ingest     |
      | xstockstrat-notify     |
      | xstockstrat-config     |

  # Changed by @feature-397 (ingest-go-port), session-approved 2026-12-25 under the operator's instruction to port ingest: the ingest row is gone with its Python wrapper.
  @AC-16 @FR-6 @feature-337
  Scenario Outline: The Python wrapper forwards shutdown with a timeout keyword
    Given <service>'s MeterProvider reader uses the wrapped exporter
    When reader.shutdown() runs
    Then it returns without raising and the inner exporter's shutdown is called once with a timeout keyword

    Examples:
      | service                |
      | xstockstrat-analysis   |
      | xstockstrat-indicators |
      | xstockstrat-agent      |

  @AC-18 @FR-1 @FR-6 @feature-337
  Scenario Outline: The export adds host.provider and no other key to an existing instrument
    Given <service> initialised with OTEL_ENABLED=true and HOST_PROVIDER=homelab, exporting to a local OTLP receiver
    When one <instrument> sample is recorded and metrics are flushed
    Then the decoded datapoint's attribute keys are exactly <recorded keys> plus host.provider="homelab"
    And an in-memory reader of the same instrument records exactly <recorded keys>

    Examples:
      | service           | instrument                        | recorded keys                                             |
      | trading           | rpc.server.duration               | rpc.grpc.status_code, rpc.method, rpc.service, rpc.system |
      | agent             | mcp.tool.duration                 | gen_ai.tool.name, outcome                                 |
      | ui (REST route)   | http.server.duration              | xstk.segment, http.response.status_code, http.route       |
      | ui (Connect call) | http.server.duration              | xstk.segment, http.response.status_code, rpc.service      |
      | analysis          | analysis.live_loop.cycle.duration | (none)                                                    |

  @AC-19 @FR-7 @feature-337
  Scenario: The documented join pre-aggregates its left operand
    Given the promql block tagged otel-guard:host-provider in docs/patterns/observability.md
    When scripts/check-otel-produced-signals.py runs
    Then it exits 0, and exits 1 with a "337-AC-19 P6" row when "sum without (host_provider) (" is removed from that block

  @AC-20 @FR-7 @feature-337
  Scenario: Documentation gives the label query first and the join as fallback
    Given docs/patterns/observability.md after this feature
    When a reader looks up how to filter metrics by provider
    Then it gives the otel-guard:host-provider-label PromQL as preferred and the otel-guard:host-provider join as fallback, states that host_provider is a datapoint label on every metric the workloads export as well as a target_info attribute, and its post-deploy check states each PromQL block returns at least 1 series after one RPC

  @AC-21 @FR-6 @feature-337
  Scenario Outline: The wrapper keeps the exporter contract
    Given <service>'s exporter wrapper around a fake inner exporter that prefers DELTA for counters
    When the wrapper's temporality choice, force flush and shutdown are called
    Then it reports DELTA for a counter, and the inner exporter receives exactly one force flush and one shutdown

    Examples:
      | service                |
      | xstockstrat-trading    |
      | xstockstrat-portfolio  |
      | xstockstrat-marketdata |
      | xstockstrat-ledger     |
      | xstockstrat-identity   |
      | xstockstrat-notify     |
      | xstockstrat-config     |
      | xstockstrat-ui         |
      | xstockstrat-analysis   |
      | xstockstrat-ingest     |
      | xstockstrat-indicators |
      | xstockstrat-agent      |

  # ─── Seeded curated template catalog (feature 335) ────────────────────────
  # Cross-service guarantees of the migration-seeded system templates (indicators 008, analysis 028/029,
  # ingest 016). Supersedes 224 @AC-15 (the empty catalog). Single-service rules live in each service's
  # acceptance/seed-curated-templates.feature. Provenance: @feature-335.

  @AC-4 @FR-3 @feature-335
  Scenario: Every seeded strategy template resolves its formula references inside the seeded catalog
    Given the seeded strategy templates and the seeded formula templates
    When each strategy template's COMPONENT_KIND_CUSTOM_FORMULA components are inspected
    Then every formula_id equals the template_id of a seeded, non-retired formula template

  @AC-5 @FR-3 @FR-4 @feature-335
  Scenario: Instantiating a seeded strategy deep-copies its formulas and stays non-live
    Given the seeded strategy template for "squeeze_breakout_trend"
    When "bob" instantiates it
    Then "bob" owns a new strategy with active false and live_enabled false
    And "bob" owns 2 new private formulas copied from the "Bollinger Squeeze Percentile" and "Volatility Trailing Stop Direction" templates
    And the strategy's "sqz" and "vts" components point to "bob"'s copies

  @AC-19 @FR-10 @feature-335
  Scenario: Seeded templates carry the system author and tpl- ids
    Given a database with all three seed migrations applied
    When the template tables are queried
    Then every seeded row has created_by "system" and a template_id starting with "tpl-"
    And the strategy template for "dip_buyer_vol_stop" has template_id "tpl-dip_buyer_vol_stop"

  @AC-22 @FR-1 @FR-2 @FR-5 @FR-7 @feature-335
  Scenario: The catalog holds the seeded set after migration
    Given a database with all migrations applied and no admin-authored templates
    When "bob" calls ListTemplates on indicators, analysis and ingest
    Then the responses contain 9, 14 and 4 templates respectively
    And every one has a template_id starting with "tpl-" and read_only true

  @AC-24 @FR-6 @feature-335
  Scenario Outline: Replaying a seed migration does not un-retire a row
    Given the <service> seed has been applied and one seeded row was then given a retired_at by SQL
    When the <service> seed migration's up SQL is executed a second time
    Then <table> still holds <count> rows
    And that row still has a non-null retired_at

    Examples:
      | service    | table                       | count |
      | indicators | indicators.formula_templates | 9     |
      | analysis   | analysis.strategy_templates | 14    |
      | ingest     | ingest.source_templates     | 4     |

  @AC-26 @FR-12 @feature-335
  Scenario Outline: An admin cannot update or retire a system template
    Given the seeded <kind> template "<template_id>"
    When an admin calls ManageTemplate <operation> on it
    Then the call fails with PERMISSION_DENIED "system template '<template_id>' is read-only"
    And the row's version, payload and retired_at are unchanged

    Examples:
      | kind     | template_id                  | operation |
      | formula  | tpl-kaufman_efficiency_ratio | UPDATE    |
      | formula  | tpl-kaufman_efficiency_ratio | RETIRE    |
      | strategy | tpl-quality_dip_buyer        | UPDATE    |
      | strategy | tpl-quality_dip_buyer        | RETIRE    |
      | source   | tpl-prnewswire_releases      | UPDATE    |
      | source   | tpl-prnewswire_releases      | RETIRE    |

  @AC-37 @FR-14 @feature-335
  Scenario: A non-admin can instantiate the blend template without choosing an id
    Given the seeded template "tpl-fundamentals_macd_blend" and non-admin "bob" who owns no strategy
    When "bob" instantiates it with no strategy_id
    Then "bob" owns strategy "fundamentals_macd_blend_copy" with active false and live_enabled false
    And its "fscore" component points to "bob"'s private copy of "Fundamentals Value+Quality Composite (template)", not to "d1ff5e6b-6d9c-589d-b95e-defd862c702b"

  @AC-38 @FR-3 @feature-335
  Scenario: Every seeded strategy template instantiates into a valid definition
    Given the 14 seeded strategy templates and the 9 seeded formula templates
    When non-admin "bob" instantiates each one
    Then all 14 calls succeed and each resulting definition passes strategy validation with every custom-formula component pointing to one of "bob"'s formula copies

  # ─── Delisted symbol handling (feature 352) ────────────────────────────────
  # Cross-service guarantees of delisted-symbol handling (marketdata state, portfolio watchlists, analysis scans).
  # Single-service rules live in each service's acceptance/delisted-symbol-handling.feature. Provenance: @feature-352.
  # "AC-n" inside these scenarios means 352 @AC-n. Source Background: portfolio's delisting refresh runs after every
  # watchlist change and after every asset-set load; an asset-set load that names no date runs on a trading day.
  # Amends 282 @AC-17 above for flagged symbols only (the symbol leaves the warm set at each load, stays valued).

  @AC-8 @FR-5 @feature-352
  Scenario: Watchlist-driven work stops requesting a flagged symbol without a restart
    Given the user-created watchlist "Tech" holds "AAPL" and "ROKU"
    And both symbols are warm in marketdata
    And no quote or price read names "ROKU" after it is flagged
    When "ROKU" becomes flagged delisted
    Then "ROKU" is no longer in the warm set, with no service restart
    And the bars stored by the next bar-ingest cycle include "AAPL" and no new bar for "ROKU"
    And the opportunities listed after the next scan of "Tech" that follows xstockstrat-portfolio's next delisting refresh include "AAPL" and none for "ROKU"

  @AC-19 @FR-13 @feature-352
  Scenario: The delisted state is one record per symbol, shared by every watchlist
    Given "ROKU" is on the watchlist "Tech" owned by user A and the watchlist "Media" owned by user B
    When "ROKU" becomes flagged delisted with first-unservable date 2026-11-09
    Then the "ROKU" entries on "Tech" and on "Media" both carry delisted true and first-unservable date 2026-11-09
    And after xstockstrat-marketdata restarts, the "ROKU" entries on "Tech" and "Media" still carry delisted true and first-unservable date 2026-11-09

  # ─── telemetry startup log names the effective OTLP endpoint (feature 329) ──
  # Cross-cutting: the Node and Python telemetry modules across services. Source defect:
  # docs/reports/2026-10-19-telemetry-startup-log-raw-endpoint-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-telemetry-startup-log-raw-endpoint-defect.md`)

  # Changed by @feature-396: config is Go; behavior unchanged (Examples label only).
  @AC-1 @regression @feature-329
  Scenario Outline: the startup log names the effective export endpoint when the env var is unset
    Given OTEL_ENABLED is "true" and OTEL_EXPORTER_OTLP_ENDPOINT is unset
    When the <runtime> service <service> starts
    Then its telemetry startup log names the SDK default endpoint (or "SDK default")
    And the log contains neither "undefined" nor "None" as the endpoint

    Examples:
      | runtime | service                |
      | Node    | xstockstrat-ui         |
      | Go      | xstockstrat-config     |
      | Python  | xstockstrat-analysis   |
      | Python  | xstockstrat-agent      |

  # ─── migration tooling safety: refuse-all dirty recovery + ordering gate (feature 318) ──
  # Platform tooling: scripts/db-migrate.sh, scripts/migration-dirty-guard.sh and the CI migration-ordering check.
  # Source defects: docs/reports/2026-10-07-db-migrate-dirty-recovery-replay-unsafe-defect.md,
  # docs/reports/2026-10-19-config-seed-migration-late-lower-nnn-defect.md
  # Operator decision O-1 (2026-11-20, 318 context.md): db-migrate.sh up never recovers a dirty service by itself.
  # 318 changed 225 @AC-19 and the last clause of config 295 @AC-28 in place (operator-signed C-16 CHANGE O-3); these scenarios extend them.

  @AC-1 @regression @feature-318
  Scenario: dirty recovery for a service without a contract floor does not replay from 001
    Given services/xstockstrat-indicators/migrations has no "-- contract-of:" migration
    And the indicators schema_migrations row is "5 (dirty)"
    And indicators 001_formulas.up.sql contains a bare "CREATE TABLE indicators.formulas ("
    When scripts/db-migrate.sh up runs
    Then no "migrate ... force" command is executed for any service
    And the run exits 1 and no service after indicators is migrated
    And its output carries the line 'Recover: migrate -path services/xstockstrat-indicators/migrations -database "$DATABASE_URL&x-migrations-table=indicators_schema_migrations" force 4'

  @AC-2 @regression @feature-318
  Scenario: CI rejects a new migration numbered below the target branch maximum
    Given main-dev's services/xstockstrat-config/migrations maximum is 025
    When a PR adds services/xstockstrat-config/migrations/024_late_seed.up.sql
    Then the CI migration-ordering check fails naming 024 and the current maximum 025

  @AC-3 @regression @feature-318
  Scenario: the recovery names the previous existing version across a numbering gap
    Given a migrations directory for schema "x" holding up-files 001, 002, 003, 005 and 006
    When the dirty guard evaluates "5 (dirty)"
    Then it exits 3 with the line 'Recover: migrate -path services/xstockstrat-x/migrations -database "$DATABASE_URL&x-migrations-table=x_schema_migrations" force 3'
    And its output names "force 6" only as an escalation after "already exists" in version 6
    And its output contains the literal "$DATABASE_URL" and no "postgres://" URL

  @AC-4 @regression @feature-318
  Scenario: a service dirty at its first migration is told to empty the tracking table
    Given a migrations directory for schema "x" holding up-files 001, 002, 003, 005 and 006
    When the dirty guard evaluates "1 (dirty)"
    Then it exits 3 with the line "Recover: psql "$DATABASE_URL" -c 'TRUNCATE public.x_schema_migrations'"
    And its output contains no "force -1"

  @AC-5 @regression @feature-318
  Scenario Outline: the dirty guard fails closed when it cannot compute a recovery
    Given a migrations directory for schema "x" holding up-files <files>
    When the dirty guard evaluates "<version>"
    Then it exits 2 naming "cannot compute recovery" and prints no "Recover:" line

    Examples:
      | files                   | version   |
      | (none)                  | 5 (dirty) |
      | 001, 002, 003, 005, 006 | 4 (dirty) |
      | 001, 002, 003, 005, 006 | 7 (dirty) |

  # ─── orphaned modules, scripts and dependencies removed (feature 323) ──
  # Cross-cutting: spans config, ledger, identity, notify, marketdata, ingest and agent. Source defect:
  # docs/reports/2026-10-19-orphaned-code-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-orphaned-code-defect.md`)

  # guards: docs/reports/2026-10-19-orphaned-code-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-orphaned-code-defect.md`)
  # Then amended 2026-11-26 (operator ruling): noop.py and signal_extraction.md are kept, not deleted.
  # Changed by @feature-397 (ingest-go-port), operator sign-off 2026-12-25 as relayed by the orchestrating session ("yes, noop.py can go, keep going"): supersedes operator ruling O-2 of 323. noop.py left with the Python service; the stored label "app.extractors.noop" stays.
  # Changed by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-25: config is Go and has no package.json or lockfile importer.
  @AC-2 @regression @feature-323
  Scenario: Orphaned modules, scripts and dependencies are gone
    Given the orphaned items listed in the report (config configWatcher.ts, the ledger, config, identity and notify node-pg-migrate migrate script and devDependency, notify jsonwebtoken and bcrypt, marketdata AlpacaAsset, ingest example_simple_email.py and noop.py, agent signal_extraction.md)
    When the package.json of each touched leaf that has one and the root pnpm-lock.yaml importers are inspected, and git ls-files is searched for the deleted paths
    Then none of the deleted items exists (config configWatcher.ts and its test, the ledger, config, identity and notify migrate script and node-pg-migrate devDependency, notify jsonwebtoken and bcrypt, marketdata AlpacaAsset, ingest example_simple_email.py and tests/test_extractor.py)
    And agent signal_extraction.md still exists
    And every affected service still builds and passes its tests

  # guards: docs/reports/2026-11-06-trading-broker-paper-env-derived-default-unseedable-defect.md
  @AC-4 @regression @feature-321 @feature-390
  Scenario: trading.broker.paper is retired and each account's own mode decides paper or live
    Given the config database holds "trading" / "broker.paper" rows for staging and production
    When the config migrations run for staging and production
    Then config.config_values holds 0 rows for namespace "trading" and key "broker.paper" in staging and 0 rows in production
    And an Alpaca account registered with mode paper under APPLICATION_ENV "production" is stored with is_paper true
    And an Alpaca account registered with mode live by a caller with the trading scope under APPLICATION_ENV "staging" and LIVE_TRADING_ENABLED "true" is stored with is_paper false
    And scripts/config-wiring.json holds no entry for trading.broker.paper and "node scripts/check-config-wiring.mjs --final" exits 0 with no read-unseeded or STALE line for it

  # ─── broker-account identity is never filed under a placeholder owner (feature 312) ──
  # Cross-service: trading's RegisterBrokerAccount rejection and portfolio's event consumption are
  # one guarantee. Source defect: docs/reports/2026-10-19-portfolio-default-identity-fallback-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-portfolio-default-identity-fallback-defect.md`)

  # guards: docs/reports/2026-10-19-portfolio-default-identity-fallback-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-portfolio-default-identity-fallback-defect.md`)
  @AC-2 @regression @feature-312
  Scenario: Broker-account identity is never filed under a placeholder owner
    Given a RegisterBrokerAccount call with no x-user-id metadata
    When trading handles the call
    Then the call is rejected and no broker account is persisted
    And when portfolio consumes an account.positions.synced, account.balance.synced or account.deregistered event with user_id ""
    Then the event is acked, logged and skipped
    And no portfolio row is written or purged under user_id "default"

  # Promoted from feature 311 (fix-position-fold-correctness). Cross-service: trading emits the bracket-leg fill
  # to the ledger and portfolio folds it into positions and GetPnL realized.
  # guards: docs/reports/2026-10-21-trading-bracket-leg-fills-missing-from-realized-pnl-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-trading-bracket-leg-fills-missing-from-realized-pnl-defect.md`)
  @AC-4 @regression @feature-311
  Scenario: A bracket take-profit leg fill reaches the ledger and realized P&L
    Given trading.risk.bracket_orders_enabled is true
    And an auto-sized market buy of 10 "AAPL" at 100 with a stop price filled and recorded its legs in trading.order_brackets
    When the take-profit leg fills at the broker for 10 "AAPL" at 110
    Then the ledger holds a fill event for that leg with symbol "AAPL", side sell, qty 10, price 110, and the order's account, trading mode and user
    And GetPnL realized for the round trip is 100

  # guards: docs/reports/2026-10-21-trading-bracket-leg-fills-missing-from-realized-pnl-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-trading-bracket-leg-fills-missing-from-realized-pnl-defect.md`)
  # amended 2026-11-20 (C-15, ID kept; C-16 CHANGE signed off by the operator, design.md D-38): the full-fill
  # event carries the leg total (qty 10) at the cumulative average price, not the remaining 6, so it agrees
  # with feature 251 @AC-17 (an order.filled qty is the order total). "qty 4" is the partial's cumulative filled_qty.
  @AC-5 @regression @feature-311
  Scenario: A bracket leg that fills in two parts reaches the ledger as a partial then a full fill
    Given trading.risk.bracket_orders_enabled is true
    And an auto-sized market buy of 10 "AAPL" at 100 with a stop price filled and recorded its legs in trading.order_brackets
    When the take-profit leg reports ORDER_STATUS_PARTIALLY_FILLED for 4 "AAPL" at 110, then ORDER_STATUS_FILLED for the remaining 6 at 110
    Then the ledger holds an order.partially_filled event with qty 4 and an order.filled event with qty 10 at average fill price 110 for that leg
    And the "AAPL" position quantity is 0
    And GetPnL realized for the round trip is 100


  # Promoted from docs/roadmap/features/345-authelia-sso/acceptance.feature (C-16); staging-only, no Background.
  @AC-20 @FR-13 @feature-345
  Scenario: MCP connector setup is documented
    When an operator reads docs/runbooks/mcp-tools.md
    Then it lists client IDs "xstockstrat-mcp-claude", "xstockstrat-mcp-claude-ro", "xstockstrat-mcp-claude-code" and "xstockstrat-mcp-claude-code-ro", and the same four with the "xstockstrat-staging-" prefix
    And it gives the redirect URIs "https://claude.ai/api/mcp/auth_callback" and "https://claude.com/api/mcp/auth_callback" and the Claude Code loopback redirect
    And the runbook it links describes cutover (local, both, link, oidc), rollback and break-glass with the FR-17 command, Link SSO and unlink-sso

  @AC-36 @FR-13 @feature-345
  Scenario: The seed-owner rule and the agent's namespaces are documented
    When an engineer reads IDENTITY-15 in services/xstockstrat-identity/docs/context-constitution.md
    Then it states that new migrations resolve the seed owner by SEED_USER_ID, never by admin@localhost
    And AGENT-9 in services/xstockstrat-agent/docs/context-constitution.md lists "agent", "identity" and "indicators" as the watched namespaces
    And the identity, ui and agent CLAUDE.md files and docs/patterns/frontend-auth.md name identity/auth.mode, the ui/oidc.* and agent/oidc.issuer keys, and the Link SSO flow

  @AC-44 @FR-14 @FR-17 @feature-345
  Scenario: Setting the mode back to local rolls a deployment back
    Given staging identity/auth.mode is "oidc"
    When an operator sets it to "local" with the FR-17 command, without signing in
    Then the next login page render shows the password form and no "Sign in with single sign-on" button
    And within 60 seconds MCP accepts identity-minted tokens again

  @AC-50 @FR-12 @FR-16 @feature-345
  Scenario: unlink-sso refuses the old subject and lets the user link again
    Given staging user "alice@example.test" is linked to subject "a1b2"
    When an admin runs "uv run scripts/manage-users.py unlink-sso alice@example.test"
    Then identity.external_identities has no row for that user
    And a login for subject "a1b2" is refused as not linked
    And with staging in "both", alice can link subject "n3w0" through Link SSO

  @AC-71 @FR-17 @feature-345
  Scenario Outline: The mode command sets the mode without a login
    Given an operator on a tailnet host with access to the staging config database
    When they run the FR-17 command with "<value>" for staging
    Then <outcome>

    # "oidcc" is a deliberate misspelling: an invalid value.
    Examples:
      | value | outcome                                                                                           |
      | both  | identity/auth.mode is "both" and the running UI, identity and agent use it within 60 seconds, without a restart |
      | oidcc | the command exits non-zero, names the allowed values and changes nothing                           |

  @AC-1 @FR-1 @FR-2 @regression @feature-372
  Scenario Outline: set-auth-mode changes only the target environment and notifies readers
    Given a real PostgreSQL with the config migrations applied and identity/auth.mode "local" for production and staging
    When the operator runs set-auth-mode "both" for environment "<env>"
    Then it reports 1 row updated and 1 notification sent
    And <env>'s identity/auth.mode is "both" and <other>'s is still "local"
    And a config_changed notification is received whose payload has namespace "identity", key "auth.mode" and environment "<env>"

    Examples:
      | env        | other      |
      | staging    | production |
      | production | staging    |

  @AC-2 @FR-3 @regression @feature-372
  Scenario: set-auth-mode with no seeded row updates nothing and still notifies
    Given a real PostgreSQL with the config migrations applied and no identity/auth.mode row for staging
    When the operator runs set-auth-mode "local" for environment "staging"
    Then it reports 0 rows updated and 1 notification sent
    And a config_changed notification is received whose payload has environment "staging"

  @AC-72 @FR-9 @feature-345
  Scenario: An invalid stored mode reads as local and is logged
    Given the staging identity/auth.mode row holds "sso"
    When a user opens the login page and the agent receives an MCP call
    Then both behave as in "local"
    And the UI, identity and the agent each log "auth_mode_invalid" once


  # Feature 367 EXTEND of @AC-6 @FR-3 @feature-244 (above): the pipeline int keys clamp a stored zero.
  @FR-9 @regression @feature-367
  Scenario Outline: A stored zero or negative pipeline key reads as its coded default
    Given "<key>" is stored as the int value <stored>
    When xstockstrat-analysis reads it through int_positive in JobGraphSettings
    Then the effective value is <effective>

    Examples:
      | key                                  | stored | effective |
      | analysis.pipeline.worker_concurrency | 0      | 4         |
      | analysis.pipeline.poll_interval_ms   | -3     | 1000      |
      | analysis.pipeline.lease_seconds      | 0      | 60        |
      | analysis.pipeline.max_attempts       | 0      | 5         |
      | analysis.pipeline.retention_days     | -3     | 7         |

  @AC-5 @FR-3 @regression @feature-380
  Scenario: A millisecond-unit histogram keeps its boundaries
    Given a service records an "rpc.server.duration" observation
    When the histogram is exported
    Then its bucket boundaries are 0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1000, 2500, 5000, 7500 and 10000

  @AC-6 @FR-4 @regression @feature-380
  Scenario: Every in-scope seconds-unit histogram exports second-scale boundaries
    Given each seconds-unit histogram the design puts in scope records one observation of 0.3 seconds
    When the histograms are exported
    Then each 0.3-second observation is counted in a bucket whose upper edge is at most 1 second

# Feature 324 (fix-ci-enforcement-gaps): CI enforcement gaps — Node-leaf c8 threshold and scripts/ ruff.

  # guards: docs/reports/2026-10-28-node-leaf-c8-check-coverage-unenforced-defect.md
  # Changed by @feature-395 (notify-go-port), operator-signed 2026-12-25: the example moves to a service that is still Node.
  # Superseded by @feature-396 (config-go-port), approved by session under the operator's autonomy grant 2026-12-26: config, the last Node leaf, is Go, so the rule has no subject left; text intentionally not rewritten.
  @AC-1 @regression @feature-324
  Scenario: A Node leaf below 40% line coverage fails its coverage run
    Given services/xstockstrat-config on a tree whose line coverage is below 40%
    When pnpm run test:coverage runs as the CI node-test job does
    Then the command exits non-zero and the node-test job fails

  # guards: docs/reports/2026-10-29-scripts-ruff-lint-gap-defect.md
  @AC-2 @regression @feature-324
  Scenario: scripts/ Python is ruff-clean and CI enforces it
    Given a pull request that touches a Python file under scripts/
    When CI runs
    Then a job runs ruff check scripts/ and ruff format --check scripts/
    And both exit 0 on the fix commit, and a newly introduced unused import under scripts/ fails the job

  # ─── Retired-surface and proto contract cleanup (feature 322) ──────────────
  # Promoted from docs/roadmap/features/322-fix-retired-surface-proto-cleanup/acceptance.feature. Provenance: @feature-322.

  # guards: docs/reports/2026-10-19-trading-mode-axis-retained-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-trading-mode-axis-retained-defect.md`)
  @AC-1 @regression @feature-322
  Scenario: No service sends or documents the retired trading_mode axis except the recorded trading fallback
    Given feature 147 retired the trading_mode config axis
    When the Python, Go and Node config watchers build a WatchConfigRequest
    Then none of them sets trading_mode or keeps a resolveTradingMode resolver
    And marketdata has no Paper field derived from TRADING_MODE and no unread marketdata.alpaca.paper key
    And no service CLAUDE.md lists TRADING_MODE=paper unless it names the consumer that still reads it

  # guards: docs/reports/2026-10-19-proto-contract-hygiene-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-proto-contract-hygiene-defect.md`)
  @AC-3 @regression @feature-322
  Scenario: Proto contracts carry no stalled migrations or mislabelled caller identity
    Given the packages/proto contracts at the fix commit
    When buf lint runs and the contracts are read
    Then ComputeIndicatorRequest and BatchGetBarsRequest accept the Timeframe enum with the string field deprecated
    And SnapshotOfflinePositionsRequest.user_id is marked deprecated as resolved from x-user-id
    And common.v1.Decimal and common.v1.Error are marked deprecated with a comment naming them unused
    And buf breaking against main-dev reports no breaking change

  # ─── Feature 337 measured post-deploy scenarios (staging-only, operator-accepted 2026-11-30) ─────
  # Appended by /sdd-execute Step 15 after Step 14's operator-confirmed measurements; production not running.

  @AC-1 @FR-1 @feature-337
  Scenario: An RPC duration series is selectable by provider with no join
    Given trading runs in staging with HOST_PROVIDER=digitalocean on DO dev and HOST_PROVIDER=homelab on homelab staging, and homelab staging exports at least 11 jobs
    When sum by (host_provider) (rate(rpc_server_duration_milliseconds_count{deployment_environment="staging", service_name="trading", rpc_method!~"ExportEvents|StreamAlerts|StreamBars|StreamEvents|StreamOrderUpdates|StreamPortfolioUpdates|StreamQuotes|WatchConfig"}[5m])) runs after one RPC to trading on each stack
    Then it returns exactly the host_provider values "digitalocean" and "homelab", and no series has an empty host_provider

  @AC-6 @FR-5 @feature-337
  Scenario: Series count stays under the free-tier cap and no series is left unlabeled
    Given DO dev and homelab staging both export with the host_provider label
    When max_over_time(grafanacloud_instance_active_series[1h]) runs on datasource grafanacloud-usage
    Then the 1-hour peak is below 10000, count by (service_name) ({deployment_environment="staging", host_provider=""}) returns no series, and count({deployment_environment="staging"}) equals count({deployment_environment="staging", host_provider!=""}) at one instant

  @AC-7 @FR-6 @feature-337
  Scenario: The logs filter and the resource attribute are unchanged
    Given the change is deployed
    When the LogQL {service_name="analysis"} | host_provider="homelab" and the query target_info{host_provider="homelab"} run
    Then both still return results

  @AC-10 @FR-7 @feature-337
  Scenario: Both documented queries return the same services
    Given the otel-guard:host-provider-label block and the otel-guard:host-provider join block, homelab staging running the change, and one RPC to each of trading, portfolio, marketdata, ledger, identity, notify, config, analysis, ingest and indicators
    When count by (service_name) (<block>) is evaluated for each block 10 minutes later, count(http_server_duration_milliseconds_count{deployment_environment="staging", host_provider="homelab", service_name="ui"}) is evaluated, and the join is evaluated over a range spanning the rollout
    Then both blocks return the same 10 service_name values, the UI count is at least 1, and the range query returns no error

  @AC-11 @FR-8 @feature-337
  Scenario: Dashboards and alerts are untouched
    Given the feature's merged pull request
    When it is checked for changed paths matching packages/otel/dashboards/*.json and packages/otel/alerts/*.yaml
    Then no such path is changed

  # ─── ledger Go port (feature 393) ───
  # Not promoted: @AC-14 (one-time replay against the Node service).
  @AC-13 @FR-8 @FR-9 @feature-393
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then check-watcher-copies, config-wiring, otel produced-signals, homelab-render and the UI unit tests pass
    And deploy/homelab/compose.yml sets the ledger mem_limit to "128m" and GOMEMLIMIT to "96MiB"
    And render-assert.jq fails when either value is changed

  # Promoted from feature 390 (live-paper-any-environment).

  @AC-67 @FR-11 @feature-390
  Scenario: The release builder writes live trading on when the variable is true
    Given TARGET_ENV "staging" and LIVE_TRADING_ENABLED "true" in the deploy job
    When scripts/homelab-release-env.py builds the release .env
    Then the file contains the line "LIVE_TRADING_ENABLED=true" exactly once

  @AC-68 @FR-11 @feature-390
  Scenario Outline: An unclear live-trading value stops the release
    Given LIVE_TRADING_ENABLED "<value>" in the deploy job
    When scripts/homelab-release-env.py builds the release .env
    Then it exits non-zero with an error naming "LIVE_TRADING_ENABLED"
    And neither the release .env nor its .tmp file exists

    Examples:
      | value |
      | 1     |
      | TRUE  |
      | yes   |

  @AC-71 @FR-11 @feature-390
  Scenario: The deploy refuses a build that has no live-trading switch
    Given a commit whose services/xstockstrat-trading/internal/config/config.go does not read LIVE_TRADING_ENABLED
    When the deploy guard checks that commit
    Then it exits non-zero and the error names the commit and "LIVE_TRADING_ENABLED"
    And the result is the same with LIVE_TRADING_ENABLED unset, "false" and "true" in the job

  @AC-73 @FR-11 @feature-390
  Scenario: The production branch rule still answers first
    Given the workflow file .github/workflows/deploy-homelab.yml
    When its step "Validate the image tag (production only from main)" is read
    Then the guard call comes after the "production deploys run only from main" check
    And before "SRC_SHA=" is written to GITHUB_ENV, and before the step that checks out the images' own commit

  @AC-140 @FR-11 @feature-390
  Scenario: A repository-wide live-trading variable stops every deploy
    Given the "validate" job of .github/workflows/deploy-homelab.yml, which declares no environment
    When LIVE_TRADING_ENABLED resolves to "true" or "false" there
    Then the job fails with an error naming "LIVE_TRADING_ENABLED" and "environment", and the deploy job does not start

  # ─── identity Go port (feature 394) ───
  # The other scenarios are in services/xstockstrat-identity/acceptance/identity-go-port.feature.
  @AC-20 @FR-11 @feature-394
  Scenario: The homelab memory limit is the measured one
    Given the load measurement recorded in context.md
    When deploy/homelab/compose.yml is rendered
    Then xstockstrat-identity has mem_limit "96m" and GOMEMLIMIT "72MiB"
    And the sum of all mem_limit values is at most 3072 MiB

  # ─── ingest Go port (feature 397) ───
  # Not promoted: @AC-17 and @AC-19 (one-time replay and measurement).
  @AC-16 @FR-11 @FR-12 @feature-397
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then check-watcher-copies, config-wiring, otel produced-signals, homelab-render, the agent tests and the UI unit tests pass
    And deploy/homelab/compose.yml sets the ingest mem_limit to "96m" and GOMEMLIMIT to "72MiB"
    And render-assert.jq fails when either value is changed

  # ─── config Go port (feature 396) ───
  # Not promoted: @AC-23 (one-time replay against the Node service).
  @AC-19 @FR-11 @FR-12 @feature-396
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then config-wiring, otel produced-signals, homelab-render, the UI unit tests, the agent tests and the migration-SQL checks pass
    And deploy/homelab/compose.yml sets the config mem_limit "96m" and GOMEMLIMIT "72MiB"
    And render-assert.jq fails when either value is changed

  @AC-25 @FR-9 @feature-396
  Scenario: Every dependent service receives a snapshot from the Go service
    Given the Go config service is running in the compose stack
    When xstockstrat-ledger, a Go service and a Python service start
    Then each logs its config snapshot within 90 seconds and reports healthy

  # ─── Go log export level (feature 399) ───
  @AC-1 @FR-1 @feature-399
  Scenario: A Go service does not export DEBUG log records
    Given a Go service with OTEL_ENABLED=true and the OTLP log bridge installed
    When it logs one DEBUG and one INFO line through the default logger, a With logger and a WithGroup logger
    Then the OTLP receiver gets 0 DEBUG records and 3 INFO records

  # ─── Notify Go port (feature 395) ───
  @AC-17 @FR-8 @FR-9 @feature-395
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then check-watcher-copies, config-wiring, otel produced-signals, homelab-render and the UI unit tests pass
    And deploy/homelab/compose.yml sets the notify mem_limit to "160m" and GOMEMLIMIT to "128MiB"
    And render-assert.jq fails when either value is changed

  # ─── OAuth application approval (feature 407) ───
  # The other scenarios are in services/xstockstrat-agent/acceptance/fix-oauth-client-approval.feature.
  # Cross-service: the agent's callback issues no code and the UI shows the choice. It assumes that feature's Background:
  #   Given "auth.mode" is "local"
  #   And a registered application "Example App" with redirect URI "https://app.example/cb"
  @AC-1 @FR-1 @regression @feature-407
  Scenario: Signing in alone does not issue an authorization code
    Given I started an authorization request for "Example App" in this browser and I am signed in
    When my browser makes a GET request to the agent's callback with that request
    Then no authorization code is issued
    And I am shown "Example App" and the host "app.example" with a choice to allow or deny
