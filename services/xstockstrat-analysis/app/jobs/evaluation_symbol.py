"""The evaluation symbol job (feature 369): one symbol, every snapshotted user's strategies."""

import json
import time
import uuid

from app import telemetry
from app.engine.job_graph import Succeeded
from app.handlers.servicer import _definition_fingerprint, default_cooldown_days
from app.identity import SYSTEM_READ_META
from app.jobs.evaluation import parse_eval_epoch
from app.jobs.evaluation_inputs import (
    BenchmarkBars,
    JobIndicators,
    SymbolInputs,
    has_session_bar,
    load_primary_bars,
)
from app.jobs.evaluation_strategy import FormulaReads, StrategyOutcome, evaluate_strategy
from app.repositories.strategies import list_active_for_owners

# Fixed invariants (design.md § 10), not config keys.
SYMBOL_DB_BUDGET_S = 10

_BENCHMARKS = BenchmarkBars()

_RUN_SQL = """
SELECT e.pass, e.done_at, d.day_start, d.day_end
  FROM analysis.evaluation_runs e
  JOIN analysis.data_stage_runs d ON d.session_date = e.session_date
 WHERE e.session_date = $1
"""
_MARKER_SQL = (
    "SELECT complete FROM analysis.evaluation_symbols WHERE session_date = $1 AND symbol = $2"
)
_USERS_SQL = """
SELECT u.user_id FROM analysis.data_stage_users u
 WHERE u.session_date = $1 AND u.snapshotted AND u.user_id <> 'system'
   AND EXISTS (SELECT 1 FROM analysis.data_stage_universe x
                WHERE x.session_date = $1 AND x.symbol = $2 AND x.user_id IN (u.user_id, 'system'))
 ORDER BY u.user_id
"""
_KEYS_SQL = (
    "SELECT user_id, strategy_id FROM analysis.strategy_eval_results "
    "WHERE symbol = $1 AND bar_date = $2"
)
_PRIOR_SQL = """
SELECT DISTINCT ON (user_id, strategy_id) user_id, strategy_id, bar_date, in_position, entry_at,
       last_exit_at
  FROM (SELECT DISTINCT ON (user_id, strategy_id, bar_date) user_id, strategy_id, bar_date, failure,
               in_position, entry_at, last_exit_at
          FROM analysis.strategy_eval_results
         WHERE symbol = $1 AND bar_date < $2 AND user_id = ANY($3)
         ORDER BY user_id, strategy_id, bar_date, computed_at, fingerprint) c
 WHERE c.failure IS NULL
 ORDER BY user_id, strategy_id, bar_date DESC
"""
_RUN_SHARE_SQL = (
    "SELECT pass, done_at FROM analysis.evaluation_runs WHERE session_date = $1 FOR SHARE"
)
_MARKER_LOCK_SQL = """
INSERT INTO analysis.evaluation_symbols (session_date, symbol, pass, complete)
VALUES ($1, $2, $3, false)
ON CONFLICT (session_date, symbol)
DO UPDATE SET pass = GREATEST(analysis.evaluation_symbols.pass, EXCLUDED.pass)
RETURNING complete
"""
_USER_KEYS_SQL = (
    "SELECT strategy_id FROM analysis.strategy_eval_results "
    "WHERE symbol = $1 AND bar_date = $2 AND user_id = $3"
)
_RESULT_COLUMNS = (
    ("strategy_id", "text"),
    ("fingerprint", "text"),
    ("def_fingerprint", "text"),
    ("failure", "text"),
    ("defer_reason", "text"),
    ("decision", "text"),
    ("in_position", "bool"),
    ("entry_at", "timestamptz"),
    ("last_exit_at", "timestamptz"),
    ("state_source", "text"),
    ("entry_denied", "text"),
    ("inputs_differ", "bool"),
    ("bar_time", "timestamptz"),
    ("bar_epoch", "int8"),
    ("first_bar_time", "timestamptz"),
    ("conviction", "float8"),
    ("entry_readiness", "text"),
    ("exit_readiness", "text"),
)
_JSON_COLUMNS = {"entry_readiness", "exit_readiness"}
_RESULT_SQL = f"""
INSERT INTO analysis.strategy_eval_results (user_id, symbol, bar_date, run_id, computed_at,
       {", ".join(c for c, _ in _RESULT_COLUMNS)})
SELECT $1, $2, $3, $4, clock_timestamp(),
       {", ".join(f"t.{c}::jsonb" if c in _JSON_COLUMNS else f"t.{c}" for c, _ in _RESULT_COLUMNS)}
  FROM unnest({", ".join(f"${i}::{t}[]" for i, (_, t) in enumerate(_RESULT_COLUMNS, start=5))})
       AS t({", ".join(c for c, _ in _RESULT_COLUMNS)})
ON CONFLICT DO NOTHING
RETURNING strategy_id, decision, fingerprint, bar_time, conviction
"""
_OUTBOX_SQL = """
INSERT INTO analysis.strategy_eval_outbox (user_id, strategy_id, symbol, bar_date, kind,
       fingerprint, bar_time, conviction)
SELECT $1, t.strategy_id, $2, $3, t.kind, t.fingerprint, t.bar_time, t.conviction
  FROM unnest($4::text[], $5::text[], $6::text[], $7::timestamptz[], $8::float8[])
       AS t(strategy_id, kind, fingerprint, bar_time, conviction)
 WHERE NOT EXISTS (SELECT 1 FROM analysis.strategy_eval_outbox o
                    WHERE o.user_id = $1 AND o.strategy_id = t.strategy_id AND o.symbol = $2
                      AND o.bar_date = $3)
ON CONFLICT DO NOTHING
RETURNING strategy_id
"""
_COMPLETE_SQL = (
    "UPDATE analysis.evaluation_symbols SET complete = $3, deferred = $4 "
    "WHERE session_date = $1 AND symbol = $2"
)


def _column(outcome: StrategyOutcome, name: str):
    value = getattr(outcome, name)
    if name in _JSON_COLUMNS and value is not None:
        return json.dumps(value)
    return value


def _unavailable(row) -> StrategyOutcome:
    fp = _definition_fingerprint(row["definition_json"])
    telemetry.record_evaluation_strategy("data_unavailable")
    return StrategyOutcome(
        user_id=row["user_id"],
        strategy_id=row["strategy_id"],
        fingerprint=fp,
        def_fingerprint=fp,
        outcome="data_unavailable",
        failure="data_unavailable",
    )


async def _write_user(*, conn, session, p, symbol, user, outcomes, run_id):
    """Design § 3 step 4 for one user; ``None`` when the job must leave (superseded or complete),
    else the outbox rows inserted."""
    run = await conn.fetchrow(_RUN_SHARE_SQL, session)
    if run is None or run["pass"] != p or run["done_at"] is not None:
        return None
    if await conn.fetchval(_MARKER_LOCK_SQL, session, symbol, p):
        return None
    taken = {r["strategy_id"] for r in await conn.fetch(_USER_KEYS_SQL, symbol, session, user)}
    fresh = [o for o in outcomes if o.strategy_id not in taken]
    if not fresh:
        return 0
    inserted = await conn.fetch(
        _RESULT_SQL,
        user,
        symbol,
        session,
        run_id,
        *([_column(o, c) for o in fresh] for c, _ in _RESULT_COLUMNS),
    )
    moves = [r for r in inserted if r["decision"] in ("entry", "exit")]
    if not moves:
        return 0
    rows = await conn.fetch(
        _OUTBOX_SQL,
        user,
        symbol,
        session,
        [r["strategy_id"] for r in moves],
        [r["decision"] for r in moves],
        [r["fingerprint"] for r in moves],
        [r["bar_time"] for r in moves],
        [r["conviction"] for r in moves],
    )
    return len(rows)


def make_symbol_handler(settings, *, marketdata, indicators, cfg, monotonic=time.monotonic):
    async def handler(job):
        session, p = parse_eval_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        symbol = job.subject
        trace = uuid.uuid4().hex
        md_meta = [*SYSTEM_READ_META, ("x-trace-id", trace)]

        async with job.db(SYMBOL_DB_BUDGET_S) as conn:
            run = await conn.fetchrow(_RUN_SQL, session)
            if run is None or run["pass"] != p or run["done_at"] is not None:
                return Succeeded()
            if await conn.fetchval(_MARKER_SQL, session, symbol):
                return Succeeded()
            users = [r["user_id"] for r in await conn.fetch(_USERS_SQL, session, symbol)]
            strategies = await list_active_for_owners(users, conn=conn)
            existing = {
                (r["user_id"], r["strategy_id"])
                for r in await conn.fetch(_KEYS_SQL, symbol, session)
            }
            priors = {
                (r["user_id"], r["strategy_id"]): dict(r)
                for r in await conn.fetch(_PRIOR_SQL, symbol, session, users)
            }
        pending = [s for s in strategies if (s["user_id"], s["strategy_id"]) not in existing]

        by_user: dict[str, list[StrategyOutcome]] = {}
        if pending:
            bars = await load_primary_bars(
                marketdata, symbol, run["day_start"], run["day_end"], md_meta
            )
            if not has_session_bar(bars, run["day_start"], run["day_end"]):
                for row in pending:
                    by_user.setdefault(row["user_id"], []).append(_unavailable(row))
            else:
                inputs = SymbolInputs(
                    marketdata,
                    symbol,
                    session,
                    run["day_start"],
                    run["day_end"],
                    md_meta,
                    _BENCHMARKS,
                )
                job_indicators = JobIndicators(indicators, trace, monotonic=monotonic)
                formulas = FormulaReads(job_indicators)
                fundamentals_enabled = cfg.get_bool("backtest.fundamentals.enabled", False)
                default_days = default_cooldown_days(cfg)
                default_exit_days = cfg.get_int_present("strategy.default_exit_cooldown_days", 0)
                for user in sorted({s["user_id"] for s in pending}):
                    for row in (s for s in pending if s["user_id"] == user):
                        outcome = await evaluate_strategy(
                            row,
                            symbol=symbol,
                            bars=bars,
                            prior=priors.get((user, row["strategy_id"])),
                            inputs=inputs,
                            indicators=job_indicators,
                            formulas=formulas,
                            fundamentals_enabled=fundamentals_enabled,
                            default_days=default_days,
                            default_exit_days=default_exit_days,
                        )
                        by_user.setdefault(user, []).append(outcome)

        users_to_write = sorted(by_user) or [None]
        for i, user in enumerate(users_to_write):
            last = i == len(users_to_write) - 1
            async with job.db(SYMBOL_DB_BUDGET_S) as conn:
                written = await _write_user(
                    conn=conn,
                    session=session,
                    p=p,
                    symbol=symbol,
                    user=user or "",
                    outcomes=by_user.get(user, []),
                    run_id=job.run_id,
                )
                if written is None:
                    return Succeeded()
                if last:
                    await conn.execute(_COMPLETE_SQL, session, symbol, True, 0)
            if written:
                telemetry.record_evaluation_outbox("pending", written)
        telemetry.record_evaluation_symbol("complete")
        return Succeeded()

    return handler
