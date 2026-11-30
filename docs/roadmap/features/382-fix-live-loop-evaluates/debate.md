# Debate Register: fix-live-loop-evaluates

**State**: in-debate
**Mode**: quick
**Rounds run**: 1 (proposer and adversary passes run inline by a worker fork that cannot spawn the
independent agents; the orchestrator runs an independent design-adversary at the approval gate)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-design (inline) | 6 | 4 | 4 | 5 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | The live loop reads live strategies through `StrategiesRepository(self._db).list_live_enabled()` instead of its raw `fetch`, so rows arrive decoded by `_to_dict`. Pair order is unchanged: it is set by `records.sort` on `(created_at, strategy_id, symbol)`, not by the SQL. | `live_loop.py:375-378`, `:459`; `strategies.py:22-31`, `:222-240`; precedent `entry_backfill.py:65` | settled |
| D-2 | 1 | `_row_to_strategy_definition` rejects a `definition_json` that is not a mapping by raising `json_format.ParseError` naming the strategy, instead of parsing it. This closes the case decoding alone leaves open (a JSONB string value parses to an empty definition) and turns `TypeError` on numbers/booleans into the same `ParseError` the array case already raises. `None` keeps reading as `{}`. | `servicer.py:7972-7975`; measured table in recon.md § Parser behaviour | settled |
| D-3 | 1 | The live loop parses each row inside a `try`; on `json_format.ParseError` it WARNs `live_loop: strategy <user>/<strategy> skipped — unreadable definition: <err>` and continues with the next row (FR-3), matching the existing per-row skip shape and 368's unreadable-definition WARN. | `live_loop.py:400-402`, `:425-426`; `data_stage.py:116-125` | settled |
| D-4 | 1 | Regression tests drive `_run_cycle` on `real_live_loop` with `definition_json` as JSON **text** (the driver's real shape): @AC-1 (component computed, pair in position), @AC-2 (allowlist minus deny → bars fetched for AAPL only), @AC-3 (JSONB string row skipped with WARN, other strategy evaluated); plus a unit test for D-2. @AC-1..@AC-3 are RED on today's code. | `tests/conftest.py:94`, `:773`, `:806`; reproduction in context.md | settled |
| D-5 | 1 | No throttling or budget change ships in 382; the existing `engine.max_strategies_per_cycle` and the overlap skip in `run_forever` bound the load. Post-deploy, the operator measures cycle duration (`analysis.live_loop.cycle.duration`), indicators `ComputeIndicator`/`ExecuteFormula` rates and `indicators.sandbox.queue_wait` on both staging hosts, and lowers `engine.max_strategies_per_cycle` if needed. | `live_loop.py:341-348` (skip while a cycle runs); config table in analysis `CLAUDE.md` | settled |
| D-6 | 1 | Merge order: 382 before 381 `pipeline-cutover` (381 retires `live_loop.py`; 382 also restores the transition baseline 381's parity needs). Recorded as a merge-order row at spec time. | product-spec Out of Scope; 381 branch `feature/pipeline-cutover` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Register a JSONB codec on the asyncpg pool (`init=` + `set_type_codec`). | Changes the type every raw JSONB read in the service returns (opportunities, pipeline/evaluation jobs, 368 snapshot) — a service-wide blast radius for a one-reader bug; `_to_dict` would still be needed for tests and mocks. C-18 (minimum change). | locked |
| R-2 | 1 | Decode JSON text inside `_row_to_strategy_definition` (accept `str`). | Duplicates `_to_dict`'s decode (DRY) and hides the boundary; a JSONB *string* value would still need D-2's guard. | locked |
| R-3 | 1 | Keep the raw `fetch` and wrap each row with `_to_dict`. | Equivalent behaviour but keeps a second copy of the live-strategies query and predicate; D-1 reuses the repository method that `entry_backfill` already uses. | locked |
| R-4 | 1 | A repository-wide test that forbids raw `SELECT * FROM analysis.strategies` outside `app/repositories/`. | 368's `data_stage.py:256` reads raw but decodes correctly; the guard would need an allow-list and adds a structural rule for one bug (YAGNI). D-2 already makes any future undecoded read fail loudly instead of silently. | locked |

## Objections

| ID | Round | Objection | Resolution | Status |
|---|---|---|---|---|
| O-1 | 1 | Once fixed, the loop makes the indicator calls it never made: homelab 500 pairs/cycle × 2–4 components, 1–2 sandboxed formulas each (0.65 s mean homelab, 3.95 s digitalocean). Cycles will take minutes and contend with readiness, opportunities and 369's jobs for the indicators sandbox. | Accepted risk (D-5): designed load, bounded by the existing per-cycle budget and the overlap skip; measured post-deploy with a named operator lever. | closed |
| O-2 | 1 | First cycle after deploy may burst alerts for every pair whose rule already holds. | Refuted by code: replay seeds `in_position` from `bars[:-1]` before the newest bar is read (`live_loop.py:764-777`); only genuine newest-bar transitions alert. | closed |
| O-3 | 1 | D-2 changes behaviour for the 25 servicer call sites: a JSONB string row now raises instead of returning an empty definition. | Intended fail-closed (P-03): an empty definition is never a correct reading. All servicer rows come decoded from the repository; a non-object `definition_json` cannot be written by `ManageStrategy` (it serializes a proto to an object). Recorded as an Open Risk. | closed |
| O-4 | 1 | Tests passed for 90 days because every live-loop test fed a decoded dict. Will the new tests keep the real shape? | D-4 feeds JSON text through `db.fetch`; the ledger gets a `fails.md` entry (tests must feed driver-shaped rows). | closed |
| O-5 | 1 | The intraday partial bar is `decisions[-1]`, so a live alert can fire on an unclosed bar. | Out of scope: pre-existing live-loop behaviour (program D-2 moves alerting to closed bars in 369/381). Noted in Open Risks. | open (out of scope) |

## Reopen Petitions

| ID | Round | Petition | Evidence | Status |
|---|---|---|---|---|
