# Defect: the live loop evaluates every strategy as an empty definition

**Recorded**: 2026-11-30
**Severity**: SEV-2
**Impact type**: missing-live-alerts
**Environment**: dev (staging: homelab and digitalocean, main-dev@c5ebf026)
**Affected service(s)**: xstockstrat-analysis
**Config-only fix possible**: no

## Observed

The analysis live loop has produced no entry or exit transition for at least 90 days:
`analysis_live_loop_triggers_total` has no series in that window, so no live alert and no
`analysis.strategy.triggered` ledger event was emitted. Over the same 24 h it evaluated about 687k
pairs on homelab and 225k on digitalocean (`analysis_live_loop_pairs_total{outcome="ok"}`), one
marketdata `GetBars` per pair (687,888 and 224,803), while indicators served only 11,515 / 3,889
`ComputeIndicator` and 7,568 / 5,006 `ExecuteFormula` calls for every caller combined. Logs read
`live_loop: evaluated 500/1124 pairs in 1.3s (errors=0, no_bars=0)`: about 2.6 ms per pair, which
leaves room for `GetBars` and nothing else. The three live strategies (`squeeze_breakout_trend`,
`dip_buyer_vol_stop`, `fundamentals_macd_blend`) each have two to four components. DINO's bars show
RSI(14) below 35 above SMA200 between about 5 and 18 Nov, an entry `dip_buyer_vol_stop` never alerted.

## Expected

Each live (strategy, symbol) pair is evaluated with the strategy's stored components, rules, signal
params, deny list and cooldowns, and alerts on an entry or exit transition.

## Reproduction

1. A live `analysis.strategies` row as asyncpg returns it: `definition_json` is a JSON **string**
   (asyncpg's default JSONB decoding; measured on the repo's `local_pg` harness: `type(v) is str`).
2. `LiveEvaluationLoop._run_cycle()` with that row, a watchlist containing AAPL, bars that cross the
   entry threshold, and recording marketdata/indicators stubs.
3. Measured (throwaway test on `tests/conftest.py` `real_live_loop`): with `definition_json` as a
   dict → 1 `GetBars`, 1 `ComputeIndicator`, pair state `True`; with the same definition as a JSON
   string → 1 `GetBars`, **0** `ComputeIndicator`, pair state `False`.

## Evidence

`services/xstockstrat-analysis/app/engine/live_loop.py:375`
> rows = await self._db.fetch(

`services/xstockstrat-analysis/app/engine/live_loop.py:401-402`
> d = dict(row)
> definition = _row_to_strategy_definition(d)

`services/xstockstrat-analysis/app/handlers/servicer.py:7972-7974`
> definition_json = row.get("definition_json") or {}
> definition = json_format.ParseDict(
>     definition_json, analysis_pb2.StrategyDefinition(), ignore_unknown_fields=True

`services/xstockstrat-analysis/app/repositories/strategies.py:20-31` (`_to_dict`) decodes the JSONB
string with `json.loads`; every other reader of `analysis.strategies` goes through it (the servicer,
`entry_backfill.py:65`, 368's `data_stage.py:115`, 369's `evaluation.py`, `evaluation_parity.py:297`
and `evaluation_symbol.py` via `list_active_for_owners`). The live loop is the only raw reader.

Probe: `json_format.ParseDict('{"components": [...], "entry_rule": "x"}', StrategyDefinition(),
ignore_unknown_fields=True)` returns a message with 0 components and an empty `entry_rule`, no error.

Feature 369's evaluation job is not affected: its strategy rows come from
`StrategiesRepository`/`list_active_for_owners`, which decode `definition_json`.

## Root cause hypothesis

`live_loop.py:375` reads `analysis.strategies` with a raw `fetch` instead of `StrategiesRepository`,
so `definition_json` arrives as a string. `_row_to_strategy_definition` passes it to
`json_format.ParseDict`, which iterates a string's characters as field names; with
`ignore_unknown_fields=True` all are dropped, so every live strategy is an empty definition: no
component is computed, the empty entry/exit rules are false on every bar, and signal params, the deny
list and cooldowns are lost. Proven by the reproduction above.

## Confidence

high
