# Debate Register: fix-indicator-series-sector

**State**: approved
**Mode**: full
**Rounds run**: 2

> Both rounds were run inline by the /sdd-design session acting as proposer and adversary in turn (a
> worker fork cannot spawn the `design-proposer` / `design-adversary` agents). The orchestrator then
> ran an independent `design-adversary` pass: verdict SOUND, approve-with-changes (four changes); the
> operator approved with all four (AskUserQuestion, 2026-11-30).

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-design | 1 | 0 | 1 | 5 | 0 | yes |
| 2 | 2026-11-30 | /sdd-design | 5 | 3 | 4 | 1 | 0 | yes |
| adversary | 2026-11-30 | independent design-adversary (orchestrator) | 3 | 0 | 2 | 2 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | The fix lives in `GetIndicatorSeries` only; no change to `sector_params`, the evaluator, the live loop or the readiness paths. | `servicer.py:4673-4800`; spec Out of Scope | settled |
| D-2 | 2 | Resolve the **current** sector once per RPC by replacing `definition = _row_to_strategy_definition(row)` with `definition = await self._sector_definition(_row_to_strategy_definition(row), request.symbol, propagation_meta)`, before every downstream use (formula map, `eval_dates`, fundamentals loaders, the component loop, `first_value_bars`). | `servicer.py:4698`, `:1484-1501` | settled |
| D-3 | 2 | FR-2 and FR-3 come from the reused resolver: no overrides → same object, no RPC (`:1488-1489`); RPC failure → `UNSPECIFIED` → `default_value` (`sector_params.py:186-188`); sector without an entry → `default_value` (`resolved_params`). | `servicer.py:1488-1489`; `sector_params.py:179-189` | settled |
| D-4 | 2 | FR-4 needs no code: `warmup.first_value_bars` reads `comp.params` of the resolved component. | `warmup.py:136` | settled |
| D-5 | 2 | FR-5: the resolver call sits before the per-component loop; it does not raise on `grpc.RpcError`, so per-component fault isolation (`:4791-4797`) is unchanged. A non-RPC stub failure is out of scope (the stub is always constructed). | `servicer.py:565`, `:4791-4797` | settled |
| D-6 | 2 | Merge order: soft dependency on 374 by branch topology only (this branch is stacked on `feature/fix-sector-override-reset`, so it merges after 374); the fix does not use 374's new contract. | `sector_params.py:102-113` | settled |
| D-7 | adversary | C-15 amendment: the scenario Background stores `rsi.period` 20 with override `default_value` 14 and `TECHNOLOGY` 10, so `@AC-2`/`@AC-3` are RED before the fix; P-06 RED list `@AC-1`, `@AC-2`, `@AC-3`, `@AC-5`, `@AC-6`, characterization `@AC-4`. | acceptance.feature; `sector_params.py:84` (fallback = `default_value`) | settled |
| D-8 | adversary | Docs edit pinned to `services/xstockstrat-analysis/docs/sector-overrides.md:16` (§ Live surfaces lists "indicator chart (`GetIndicatorSeries`)" + the reclassification caveat); no `CLAUDE.md` edit; the report sidecar is updated at launch. | `docs/sector-overrides.md:16` | settled |
| D-9 | adversary | At promotion, adding the chart to feature 217's durable suite is a C-16 EXTEND (new `@feature-375` scenarios, no existing text changed). | `acceptance/sector-classification-strategy-params.feature` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 2 | Per-bar as-of sectors (one `_load_sector_history` over `request.times`, `sector_by_bar`, stitch each component via `_assemble_sector_resolved`), matching the backtest. | Adds an uncached `GetSectorHistory` per chart load (`servicer.py:1503-1520`) and reworks all four loop branches to go through the stitcher (`evaluator.py:489-506`, which the default branch's `_compute_component` path does not use today); FR-4 has no single answer for a stitched component (which variant's warm-up?). The chart sits beside the current-sector readiness verdict, and `docs/sector-overrides.md` classifies chart-like snapshot surfaces as current-sector. Recorded as an open risk for reclassified symbols. | locked |
| R-2 | 2 | Resolve per component inside the loop (call `sector_params.resolved_params` per `comp`). | Duplicates `_sector_definition` (cache, degrade, no-RPC guard) — a DRY breach (CLAUDE.md DRY guard rail) for the same result. | locked |
| R-3 | 2 | Build on 374's new `apply_sector` contract (or change `apply_sector` further) as part of this fix. | Not needed: the loop computes `comp.params` directly and never re-resolves overrides, so the values are correct with or without 374 (D-6); touching `sector_params` would overlap 374's files. | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Which sector: current or per bar? The spec leaves it open. | yes | closed @ round 2 (D-2, R-1) |
| O-2 | 1 | C-10 integration: the chart becomes another live-snapshot surface; `docs/sector-overrides.md` § Live surfaces must list it, or the doc drifts from the code (fails.md 193). | no | closed @ round 2 (docs line in the fix step) |
| O-3 | 1 | FR-4 for a stitched (per-bar) component is undefined. | no | closed @ round 2 (moot under D-2; reason recorded in R-1) |
| O-4 | 1 | The resolver is called outside the per-component `try`; a raise would fail the whole RPC (FR-5). | no | closed @ round 2 (D-5) |
| O-5 | 1 | Tests must reach the RPC layer: assert `ComputeIndicator` receives `period` 10 through `GetIndicatorSeries`, `GetCurrentSector.await_count == 0` for a strategy without overrides, a failing lookup → 14 and no component error; AC-6 combines a failing formula with an overridden component. | no | open (carried to /sdd-spec as test requirements) |
| O-6 | 2 | Historical bars before a reclassification are charted with the current sector's params, so for a reclassified symbol the chart's older bars differ from the backtest's. | no | open (accepted risk; design Open Risks) |
| O-7 | adversary | With the stored param equal to the override default (14/14), `@AC-2`/`@AC-3` cannot fail before the fix (P-06). | no | closed @ adversary (D-7) |
| O-8 | adversary | `fetch_current_sector` (`sector_params.py:183-185`) has no deadline: a chart cache miss blocks on `GetCurrentSector`. | no | closed @ adversary (accepted risk, design Open Risks; same exposure as the six other callers) |

## Reopen Petitions

| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
