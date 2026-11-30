"""Strategy evaluation on the job graph (feature 369): kinds, keys, U(S), the run and shard jobs."""

import math
from datetime import date

from app.engine.job_graph import Child, Lane, PermanentJobError, Succeeded, WaitOn

RUN_KIND = "evaluation.run"
SHARD_KIND = "evaluation.shard"
SYMBOL_KIND = "evaluation.symbol"
CLOSE_KIND = "evaluation.close"
DISPATCH_KIND = "evaluation.dispatch"
RETENTION_KIND = "evaluation.retention"
PARITY_KIND = "evaluation.parity"

# Fixed invariants (design.md § 10), not config keys.
PASSES = 3
SHARD_SIZE = 500
LIGHT_DB_BUDGET_S = 5

UNIVERSE_SQL = """
SELECT x.symbol, bool_or(x.held AND x.user_id <> 'system') AS held
  FROM analysis.data_stage_universe x
  JOIN analysis.symbol_bar b ON b.session_date = x.session_date AND b.symbol = x.symbol
  JOIN analysis.data_stage_users u ON u.session_date = x.session_date AND u.user_id = x.user_id
 WHERE x.session_date = $1
   AND x.user_id <> 'benchmark'
   AND (x.user_id = 'system' OR u.snapshotted)
   AND EXISTS (SELECT 1 FROM analysis.data_stage_users r
                WHERE r.session_date = $1 AND r.snapshotted AND r.user_id <> 'system')
 GROUP BY x.symbol
"""

_RUN_ROW_SQL = "SELECT pass, done_at FROM analysis.evaluation_runs WHERE session_date = $1"

_COUNT_SQL = f"SELECT count(*) FROM ({UNIVERSE_SQL}) u"

_SHARD_SQL = f"""
SELECT u.symbol, u.held FROM ({UNIVERSE_SQL}) u
 WHERE u.symbol IN (SELECT symbol FROM ({UNIVERSE_SQL}) v ORDER BY symbol OFFSET $2 LIMIT $3)
   AND NOT EXISTS (SELECT 1 FROM analysis.evaluation_symbols m
                    WHERE m.session_date = $1 AND m.symbol = u.symbol AND m.complete)
 ORDER BY u.symbol
"""


def eval_epoch(session: date, n: int) -> str:
    return f"{session.isoformat()}#{n}"


def parse_eval_epoch(epoch: str) -> tuple[date, int]:
    parts = epoch.split("#")
    if len(parts) != 2:
        raise PermanentJobError(f"malformed evaluation epoch {epoch!r}")
    try:
        session = date.fromisoformat(parts[0])
        n = int(parts[1])
    except ValueError as e:
        raise PermanentJobError(f"malformed evaluation epoch {epoch!r}") from e
    if n not in range(1, PASSES + 1):
        raise PermanentJobError(f"malformed evaluation epoch {epoch!r}")
    return session, n


def parse_session_epoch(epoch: str) -> date:
    try:
        return date.fromisoformat(epoch)
    except ValueError as e:
        raise PermanentJobError(f"malformed session epoch {epoch!r}") from e


def eval_run_id(session: date, p: int) -> str:
    return f"evaluation:{eval_epoch(session, p)}"


def close_run_id(session: date, r: int) -> str:
    return f"evaluation_close:{eval_epoch(session, r)}"


def aux_run_id(kind: str, session: date) -> str:
    return f"evaluation_{kind.split('.', 1)[1]}:{session.isoformat()}"


def _superseded(row, p: int) -> bool:
    return row is None or row["pass"] != p or row["done_at"] is not None


def make_run_handler(settings):
    async def handler(job):
        session, p = parse_eval_epoch(job.epoch)
        if job.wait_round > 0 or not settings.evaluation_enabled():
            return Succeeded()
        async with job.db(LIGHT_DB_BUDGET_S) as conn:
            if _superseded(await conn.fetchrow(_RUN_ROW_SQL, session), p):
                return Succeeded()
            n = await conn.fetchval(_COUNT_SQL, session)
        if not n:
            return Succeeded()
        return WaitOn(
            tuple(
                Child(SHARD_KIND, str(k), job.epoch, Lane.HELD)
                for k in range(math.ceil(n / SHARD_SIZE))
            )
        )

    return handler


def make_shard_handler(settings):
    async def handler(job):
        session, p = parse_eval_epoch(job.epoch)
        if job.wait_round > 0 or not settings.evaluation_enabled():
            return Succeeded()
        k = int(job.subject)
        async with job.db(LIGHT_DB_BUDGET_S) as conn:
            if _superseded(await conn.fetchrow(_RUN_ROW_SQL, session), p):
                return Succeeded()
            rows = await conn.fetch(_SHARD_SQL, session, k * SHARD_SIZE, SHARD_SIZE)
        if not rows:
            return Succeeded()
        return WaitOn(
            tuple(
                Child(
                    SYMBOL_KIND, r["symbol"], job.epoch, Lane.HELD if r["held"] else Lane.WATCHLIST
                )
                for r in rows
            )
        )

    return handler
