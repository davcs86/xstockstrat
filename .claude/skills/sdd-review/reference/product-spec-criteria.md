# sdd-review — product-spec review criteria (Mode A)

These are the criteria a `spec-reviewer` subagent applies to a product spec. The agent reads
this file itself, reads the spec **and the sibling `acceptance.feature`** (Constitution **C-15**),
verifies code-checkable claims, and returns a structured verdict. Keeping the tables here (not in the
router) means the orchestrator never loads them — it receives only the verdict.

For each criterion assign ✓ PASS / ⚠ WARN / ✗ FAIL. **WARN is advisory. FAIL blocks lifecycle
advancement.**

**Tag findings with the Constitution.** Where a finding maps to a binding rule in
`docs/sdd/constitution.md`, cite the ID (e.g. `C-05` for config-key naming, `C-04` for enums). A
finding that maps to a **Floor** rule (`F-*`) is a ✗ FAIL by definition — a Floor breach cannot pass
the gate (**F-11**).

## A3. Core criteria

| # | Criterion | FAIL condition |
|---|---|---|
| 1 | **Problem Statement** | Vague, no persona named, or generic ("improve performance") |
| 2 | **Functional Requirements** | Not numbered, or any requirement is non-testable / ambiguous |
| 3 | **Out of Scope** | Section missing or has no explicit exclusion |
| 4 | **Affected Services** | Any service name does not exactly match the CLAUDE.md Service Registry |
| 5 | **Proto changes** | Proto changes listed but approval gate (additive vs. breaking) not flagged |
| 6 | **Config keys** | Any config key listed without the full config-key contract — namespace, key, `value_type`, code default, reader `path:symbol`, seed migration, live mechanism — or whose stored key is not namespace-relative (the FQN `<service>.<category>.<key>` is display-only) |
| 7 | **DB changes** | Schema changes described but migration strategy (NNN naming, up+down, run order) not stated |
| 8 | **Acceptance scenarios (`C-15`)** | `acceptance.feature` is missing; OR any `FR-N` has no covering `@AC-*` scenario; OR any scenario is malformed (no `@AC-<n>` tag, no `@FR-<n>` tag, non-concrete example values, or a `Then` that states an implementation step rather than an observable outcome); OR two scenarios share an `@AC-*` ID. (The prose `## Acceptance Criteria` list is no longer expected — `acceptance.feature` is the single source; a spec that still inlines a numbered list instead of pointing at `acceptance.feature` is a WARN.) |
| 9 | **Open Questions** | Any `- [ ]` items remain unchecked and unresolved |
| 10 | **Integration completeness (`C-10`)** | Spec touches a shared/duplicated surface but omits completing it: (a) adds a new UI page/route without stating it will be registered in the shared nav (`PLATFORM_SUBNAV`) and reachable from it; (b) introduces a displayed value from an authoritative source (broker/mark-to-market) without requiring parity across **every** RPC/read path that surfaces it (e.g. `ListPositions` ↔ `ListPortfolios`); (c) seeds or depends on a shared resource other services use without a mutation-protection requirement (and, for any new ownership sentinel like `author="system"`, a governance note) |
| 11 | **Consumer surface named (`C-14`)** | `## Consumer Surface(s)` section is missing or every box is unchecked; OR the spec changes backend behavior with an end-user-visible consequence (a new/changed RPC, response field, computed value, or stored state a user would act on) yet names no UI segment and no Agent tool AND does not justify `None — internal/platform-only`; OR a surface is marked deferred without pointing at a **named follow-up feature**. (Verify against `## Affected Services` + `## Functional Requirements`: a purely internal service-to-service change may legitimately be `None`; a change a trader/analyst/operator would observe may not.) |

WARN (advisory, does not block):
- `## Consumer Surface(s)` names a surface but does not say *what* changes there (which is fine to firm up at design/spec time, but flag it)
- `## Out of Scope` has items but they seem insufficiently explicit
- Scenarios exist and are well-formed but are qualitative rather than quantitative where a number would be more testable
- `product-spec.md` still inlines a numbered `## Acceptance Criteria` list instead of pointing at `acceptance.feature`

## A3b. Trading-domain consistency checks

First detect whether the spec is trading-domain-relevant:

```bash
grep -iEq 'IBKR|Alpaca|broker|order.?type|order.?status|partial.?fill|trading_mode|LIVE_TRADING_ENABLED|is_paper|paper.?trad|live.?trad|xstockstrat-trading|xstockstrat-portfolio|filled_qty|BrokerType|OrderType|OrderStatus' "$PRODUCT_SPEC"
```

If no matches: report `Trading domain checks: skipped (non-trading feature).` and skip this
section. If matches found, apply all five. For each, run the detection grep to confirm the
sub-domain is touched, then verify the spec addresses the concern.

| # | Criterion | Detection grep | FAIL condition | WARN condition |
|---|---|---|---|---|
| C-1 | **Docker Compose ↔ DO value parity** | `grep -iE 'env.?var\|APPLICATION_ENV\|LIVE_TRADING_ENABLED\|trading_mode\|environment.?variable\|new.*port\|new.*service' "$PRODUCT_SPEC"` | Spec introduces a new env var, port, or service but does not explicitly state the expected value for each deployment target (local/compose, DO dev, DO prod), or does not note that all three deployment files need updating | Spec states env var changes but omits the per-target value of a variable whose value differs per target (e.g. `APPLICATION_ENV`: `development` in compose, `staging` in dev, `production` in prod) |
| C-2 | **Broker/Ledger provider coverage** | `grep -iE 'IBKR\|Alpaca\|broker\|BrokerType\|credential\|account.*management\|order.*routing' "$PRODUCT_SPEC"` | Spec modifies broker behavior (order routing, account management, credential storage) but does not explicitly state which `BrokerType` values are in scope (`ALPACA`, `IBKR`) and which are out of scope | Spec adds broker logic for one provider without a note that the other provider is unaffected |
| C-3 | **Trading mode (Paper vs Live)** | `grep -iE 'order.*execut\|PlaceOrder\|trade.*execut\|order.*routing\|trading_mode\|LIVE_TRADING_ENABLED\|is_paper' "$PRODUCT_SPEC"` | Spec changes order execution behavior but does not state that the paper/live mode comes from the routed broker account (never from the environment or a request default), that paper and live stay separate in any sum, or that live paths stay behind `LIVE_TRADING_ENABLED` and the trading scope | Spec does not state whether the feature is paper-safe (testable on a paper account without live market access) |
| C-4 | **Order type coverage** | `grep -iE 'order.?type\|OrderType\|MARKET\|LIMIT\|STOP\|TRAILING_STOP' "$PRODUCT_SPEC"` | Spec introduces or modifies order type handling but does not enumerate which of the five `OrderType` values are supported (MARKET, LIMIT, STOP, STOP_LIMIT, TRAILING_STOP), or does not state "existing order types unaffected" | Acceptance criteria test only one order type without confirming others are unaffected |
| C-5 | **Partial vs full fill handling** | `grep -iE 'fill\|PARTIALLY_FILLED\|filled_qty\|order.*status\|OrderStatus' "$PRODUCT_SPEC"` | Spec introduces or modifies order status lifecycle handling but does not explicitly address both `ORDER_STATUS_PARTIALLY_FILLED` and `ORDER_STATUS_FILLED`, or does not state "fill handling unaffected" | Acceptance criteria cover only the full-fill (happy-path) scenario |

FAILs in C-1 through C-5 block lifecycle advancement (same weight as A3 failures). WARNs are advisory.

## Verdict the agent returns

The agent returns a per-criterion ✓/⚠/✗ table plus an overall `PASS` / `PASS WITH WARNINGS` /
`FAIL`, in the structure below. The router uses the overall verdict to drive the A6 lifecycle
write — it does not re-derive the criteria.

```
Spec Criteria:
  ✓ Problem Statement — specific, persona named
  ✗ Config keys — key `trading.orders.retries` missing service-category-key format
  ...
Trading Domain Checks (trading feature: yes|skipped):
  ✗ Order type coverage — modifies OrderType handling but does not enumerate STOP, STOP_LIMIT, TRAILING_STOP
  ...
Overall: FAIL (1 spec failure, 1 trading-domain failure)
```
