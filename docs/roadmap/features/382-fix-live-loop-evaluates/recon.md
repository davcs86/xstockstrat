# Recon: fix-live-loop-evaluates

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: feature/fix-live-loop-evaluates@71076313 = origin/main-dev@c5ebf026 + triage/review docs commits
**Affected services**: xstockstrat-analysis

Recon was gathered inline by a worker fork (no `codebase-discovery` / `scenario-recon` subagents);
every `path:line` below was read or grepped in this session.

---

## Objective

The live loop evaluates every live strategy as an empty definition, so no live alert has fired on
staging for at least 90 days. Make the live loop read strategy rows the way every other reader does,
and make an unreadable definition fail loudly per strategy instead of evaluating as empty.

## Codebase Map

- **`xstockstrat-analysis`** (Python)
  - Live loop cycle: `app/engine/live_loop.py:359` `_run_cycle`; raw strategies read `:375-378`
    (`self._db.fetch(f"SELECT * FROM analysis.strategies WHERE {LIVE_ENABLED_PREDICATE_SQL} ORDER BY created_at, strategy_id")`);
    per-row parse `:400-402` (`d = dict(row)`; `definition = _row_to_strategy_definition(d)`), outside any `try`.
  - Per-row owner drains: `:406-426` (`_PositionsPageError` → skip owner; `ValueError` → skip strategy).
  - Pair ordering: `:459` `records.sort(key=lambda r: (r[0], r[1], r[2]))` — the SQL `ORDER BY` does not decide pair order.
  - Pair evaluation: `:682` `_eval_pair`; `evaluator.evaluate(...)` `:745`; `if not decisions: return` `:748-749`.
  - Row → proto: `app/handlers/servicer.py:7963` `_row_to_strategy_definition`; `:7972-7975`
    `definition_json = row.get("definition_json") or {}` → `json_format.ParseDict(definition_json, StrategyDefinition(), ignore_unknown_fields=True)`.
  - Repository decode: `app/repositories/strategies.py:22-31` `_to_dict` (JSONB `str` → `json.loads`, `None` → `{}`);
    `list_live_enabled(user_id=None)` `:222-240` returns `[_to_dict(r) for r in rows]` with the same predicate and no `ORDER BY`;
    `LIVE_ENABLED_PREDICATE_SQL` `:19`.
  - Pool: `app/main.py:41-54` `_create_pool` — no `init=`/`set_type_codec`, so asyncpg returns JSONB as `str`
    (measured on the `local_pg` harness: `type(await conn.fetchval("SELECT '{}'::jsonb")) is str`).
  - Live loop construction: `app/main.py:162-172` (`db_pool`, `StrategyEvaluator(servicer._indicators, ())`).
  - Last migration: n/a (no schema change).

### Other readers of `analysis.strategies` (all decode)

| Reader | Path | Decode |
|---|---|---|
| Servicer RPCs | `app/handlers/servicer.py` (25 `_row_to_strategy_definition` call sites) | rows from `StrategiesRepository` → `_to_dict` |
| Entry backfill | `app/engine/entry_backfill.py:65` `StrategiesRepository(db_pool).list_live_enabled()`; per-row `try/except Exception` `:130-132` | `_to_dict` |
| 368 snapshot | `app/jobs/data_stage.py:256` raw fetch; `_benchmarks` `:112-127` calls `_to_dict` then catches `json_format.ParseError` | `_to_dict` |
| 369 jobs | `app/jobs/evaluation.py:10,256`, `evaluation_parity.py:17,297`, `evaluation_symbol.py:23` (`list_active_for_owners`) | `_to_dict` |
| **Live loop** | `app/engine/live_loop.py:375,401` | **none** |

### Parser behaviour on non-object `definition_json` (measured, `_row_to_strategy_definition`)

| Stored JSONB value (decoded) | Result |
|---|---|
| JSON text left as `str` (the live loop today) | empty definition, no error |
| a JSON string, e.g. `"x"` | empty definition, no error |
| an array, e.g. `[1]` | `json_format.ParseError` |
| a number / boolean | `TypeError` |
| object with a wrongly typed field | `json_format.ParseError` |

## Patterns to REUSE

- Decoding strategy rows → reuse `StrategiesRepository.list_live_enabled()` (`app/repositories/strategies.py:222`),
  exactly as `app/engine/entry_backfill.py:65` does; it uses the same `LIVE_ENABLED_PREDICATE_SQL`.
- Per-row skip with a WARN → the existing per-row `continue` + `log.warning("live_loop: strategy %s skipped — %s", …)`
  shape at `live_loop.py:425-426`.
- Unreadable-definition precedent → `data_stage.py:116-125` catches `json_format.ParseError` and WARNs
  `"data stage: unreadable strategy definition %s/%s (%s)"`.
- Test harness → `tests/conftest.py:94` `real_live_loop` (rows via `db.fetch`), `eval_indicators_stub`
  `:806`, `eval_marketdata_stub` `:773`, `daily_bars`, `snapshot_watcher`; live-loop tests set
  `loop._db.fetch = AsyncMock(...)` (`tests/test_live_loop.py:120,151,190,241,271`), which a
  repository read through the same `self._db` keeps working.

## Existing Business Rules (preserve / extend)

Inline scan of `services/xstockstrat-analysis/acceptance/*.feature` and
`docs/sdd/business-rules/platform.feature` for live-loop guarantees (15 suites mention the live loop;
most-tagged: 369, 368, 215, 356, 262, 224, 186, 374, 217).

- **PRESERVE** every live-loop scenario (e.g. 374's `fix-sector-override-reset.feature` @AC-1..@AC-7,
  215's `block-fundamentals-strategy-on-etf.feature`, 356's `fix-analysis-held-position-drains.feature`,
  262/186 live-loop budget and alert scenarios). They describe evaluation with the stored definition; the
  fix makes production match them. Their tests feed `definition_json` as a dict, which is why they never
  caught this.
- **EXTEND**: no existing scenario states what happens to an unreadable strategy row in the live loop;
  382 @AC-3 adds that case.
- **CHANGE**: none found.

## Dependencies

- Proto/RPC: none
- Migration: none
- Config keys: none
- Inter-service edges: unchanged (once fixed, the live loop resumes the `ComputeIndicator`/`ExecuteFormula`
  calls to indicators it was always meant to make: about 500 pairs per 60 s cycle on homelab — see Risks)
- New env vars / ports: none

## Risks / Not-found

- **Load on deploy.** Today indicators receives ~19k component calls/day; after the fix the live loop adds
  one call per component per pair per cycle (homelab: `engine.max_strategies_per_cycle` = 500 pairs per
  60 s; 2–4 components, 1–2 sandboxed formulas each; one sandbox run averages 0.65 s on homelab and
  3.95 s on digitalocean). The cycle will become far slower than 60 s and indicators' sandbox queue will
  fill. This is the designed load the loop never actually produced; it must be measured, not assumed.
- **No alert burst on deploy (checked).** For a key first reached since restart, `_eval_pair` replays
  `bars[:-1]` / `decisions[:-1]` through `_replay_state` (`live_loop.py:245`, called at `:764-777`) to
  seed `in_position` before reading the newest bar, so a level rule that already held on the previous
  bar seeds "in position" and does not alert. Only a genuine transition on the newest bar alerts — at
  most one per pair, the same as any restart.
- **Cooldown rows** written before the fix are absent (no transition ever fired), so no stale cooldown
  blocks re-entry — the inverse of 374's risk.
- **381 pipeline-cutover** (draft) retires `live_loop.py`; 382 must merge first.
- `fails.md` 2026-11-28 (367): pin library behaviour with a test at design time — done here for asyncpg
  JSONB decoding and `ParseDict` on non-object input.
- Not found: any existing guard that rejects a non-object `definition_json`.

## Recommended Scope

1. Test: @AC-1/@AC-2/@AC-3 on `real_live_loop` with `definition_json` as JSON text, plus a unit for the
   parser guard (RED today).
2. Service: the live loop reads through `StrategiesRepository.list_live_enabled()`; per-row parse in a
   `try` that WARNs and skips; `_row_to_strategy_definition` rejects a non-object `definition_json`.
3. Docs: analysis `CLAUDE.md`/`docs` note only if a contract changes; ledger `fails.md` entry (tests fed
   decoded dicts where production feeds driver output).
