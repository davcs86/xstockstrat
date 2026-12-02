"""Strategy evaluation on the job graph (feature 369): kinds, keys, U(S), the run and shard jobs."""

import math
import time
from datetime import date, timedelta

from app import telemetry
from app.engine.job_graph import Child, Lane, PermanentJobError, Succeeded, WaitOn
from app.handlers.servicer import _definition_fingerprint
from app.repositories.strategies import _to_dict

RUN_KIND = "evaluation.run"
SHARD_KIND = "evaluation.shard"
SYMBOL_KIND = "evaluation.symbol"
CLOSE_KIND = "evaluation.close"
DISPATCH_KIND = "evaluation.dispatch"
RETENTION_KIND = "evaluation.retention"
PARITY_KIND = "evaluation.parity"
LEGACY_OPPORTUNITY_KIND = "evaluation.legacy_parity_opportunity"
LEGACY_READINESS_KIND = "evaluation.legacy_parity_readiness"

# Fixed invariants (design.md § 10), not config keys.
PASSES = 3
SHARD_SIZE = 500
LIGHT_DB_BUDGET_S = 5
CLOSE_ROUNDS = 3
HEAVY_DB_BUDGET_S = 30
CLOSE_BLOCK_ROWS = 5000
CLOSE_SELF_STOP_S = 300
DISPATCH_DB_BUDGET_S = 10
DISPATCH_BATCH = 1000
DISPATCH_SELF_STOP_S = 120
RESULT_KEEP_DAYS = 7
OUTBOX_KEEP_DAYS = 7
MARKER_KEEP_DAYS = 30
RETENTION_BATCH = 5000
RETENTION_SELF_STOP_S = 120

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

_CLOSE_LOCK_SQL = (
    "SELECT done_at, closed_at FROM analysis.evaluation_runs WHERE session_date = $1 FOR UPDATE"
)

_CLOSE_CANDIDATES_SQL = f"""
WITH users AS (SELECT user_id FROM analysis.data_stage_users
                WHERE session_date=$1 AND snapshotted AND user_id <> 'system'),
     pairs AS (SELECT DISTINCT u.user_id, x.symbol FROM users u
                 JOIN analysis.data_stage_universe x
                   ON x.session_date=$1 AND x.user_id IN (u.user_id,'system')
                 JOIN analysis.symbol_bar b ON b.session_date=$1 AND b.symbol=x.symbol)
SELECT p.user_id, s.strategy_id, p.symbol, s.definition_json
  FROM pairs p JOIN analysis.strategies s ON s.user_id=p.user_id AND s.active AND s.created_at <= $2
 WHERE (p.user_id, s.strategy_id, p.symbol) > ($3,$4,$5)
   AND NOT EXISTS (SELECT 1 FROM analysis.strategy_eval_results r
                    WHERE r.user_id=p.user_id AND r.strategy_id=s.strategy_id
                      AND r.symbol=p.symbol AND r.bar_date=$1)
 ORDER BY 1,2,3 LIMIT {CLOSE_BLOCK_ROWS}
"""

_CLOSE_INSERT_SQL = """
INSERT INTO analysis.strategy_eval_results (user_id, strategy_id, symbol, bar_date, fingerprint,
       def_fingerprint, run_id, failure, defer_reason, computed_at)
SELECT t.user_id, t.strategy_id, t.symbol, $1, t.fingerprint, t.fingerprint, $2,
       'deferred', 'unrun', clock_timestamp()
  FROM unnest($3::text[], $4::text[], $5::text[], $6::text[])
       AS t(user_id, strategy_id, symbol, fingerprint)
ON CONFLICT DO NOTHING
RETURNING strategy_id
"""

_CLOSE_SET_SQL = "UPDATE analysis.evaluation_runs SET closed_at = now() WHERE session_date = $1"

_DISPATCH_SQL = f"""
UPDATE analysis.strategy_eval_outbox SET state = 'suppressed', drained_at = now()
 WHERE (user_id, strategy_id, symbol, bar_date, kind) IN (
       SELECT user_id, strategy_id, symbol, bar_date, kind FROM analysis.strategy_eval_outbox
        WHERE state = 'pending' ORDER BY created_at LIMIT {DISPATCH_BATCH}
          FOR UPDATE SKIP LOCKED)
"""

# A bar's canonical row is its earliest computed_at, then its smallest fingerprint (design § 4).
_RESULT_PRUNE_SQL = f"""
WITH c AS (
  SELECT DISTINCT ON (bar_date, user_id, strategy_id, symbol)
         user_id, strategy_id, symbol, bar_date, failure, decision
    FROM analysis.strategy_eval_results
   WHERE bar_date < $1 AND bar_date >= $2
   ORDER BY bar_date, user_id, strategy_id, symbol, computed_at, fingerprint),
v AS (
  SELECT c.user_id, c.strategy_id, c.symbol, c.bar_date FROM c
   WHERE c.decision IS DISTINCT FROM 'entry' AND c.decision IS DISTINCT FROM 'exit'
     AND EXISTS (SELECT 1 FROM analysis.strategy_eval_results l
                  WHERE (l.user_id, l.strategy_id, l.symbol) = (c.user_id, c.strategy_id, c.symbol)
                    AND l.bar_date > c.bar_date)
     AND (c.failure IS NOT NULL OR EXISTS (
          SELECT 1 FROM analysis.strategy_eval_results l
           WHERE (l.user_id, l.strategy_id, l.symbol) = (c.user_id, c.strategy_id, c.symbol)
             AND l.bar_date > c.bar_date AND l.failure IS NULL
             AND NOT EXISTS (SELECT 1 FROM analysis.strategy_eval_results e
                              WHERE (e.user_id, e.strategy_id, e.symbol, e.bar_date)
                                  = (l.user_id, l.strategy_id, l.symbol, l.bar_date)
                                AND (e.computed_at, e.fingerprint)
                                  < (l.computed_at, l.fingerprint))))
   ORDER BY c.bar_date LIMIT {RETENTION_BATCH})
DELETE FROM analysis.strategy_eval_results r USING v
 WHERE (r.user_id, r.strategy_id, r.symbol, r.bar_date)
     = (v.user_id, v.strategy_id, v.symbol, v.bar_date)
RETURNING r.bar_date
"""

_OUTBOX_PRUNE_SQL = f"""
DELETE FROM analysis.strategy_eval_outbox WHERE ctid IN (
  SELECT ctid FROM analysis.strategy_eval_outbox
   WHERE state = 'suppressed' AND drained_at < now() - interval '{OUTBOX_KEEP_DAYS} days'
   LIMIT {RETENTION_BATCH})
"""

_MARKER_PRUNE_SQL = f"""
DELETE FROM analysis.evaluation_symbols WHERE ctid IN (
  SELECT ctid FROM analysis.evaluation_symbols WHERE session_date < $1 LIMIT {RETENTION_BATCH})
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


def make_close_handler(settings, *, monotonic=time.monotonic):
    async def handler(job):
        session, _ = parse_eval_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        started = monotonic()
        cursor = ("", "", "")
        while True:
            if monotonic() - started >= CLOSE_SELF_STOP_S:
                raise RuntimeError(f"evaluation close: self-stop for {session.isoformat()}")
            async with job.db(HEAVY_DB_BUDGET_S) as conn:
                run = await conn.fetchrow(_CLOSE_LOCK_SQL, session)
                if run is None or run["done_at"] is None or run["closed_at"] is not None:
                    return Succeeded()
                rows = await conn.fetch(_CLOSE_CANDIDATES_SQL, session, run["done_at"], *cursor)
                inserted = []
                if rows:
                    inserted = await conn.fetch(
                        _CLOSE_INSERT_SQL,
                        session,
                        job.run_id,
                        [r["user_id"] for r in rows],
                        [r["strategy_id"] for r in rows],
                        [r["symbol"] for r in rows],
                        [_definition_fingerprint(_to_dict(r)["definition_json"]) for r in rows],
                    )
                    last = rows[-1]
                    cursor = (last["user_id"], last["strategy_id"], last["symbol"])
                closing = len(rows) < CLOSE_BLOCK_ROWS
                if closing:
                    await conn.execute(_CLOSE_SET_SQL, session)
            for _ in inserted:
                telemetry.record_evaluation_strategy("unrun")
            if closing:
                return Succeeded()

    return handler


def make_dispatch_handler(settings, *, monotonic=time.monotonic):
    async def handler(job):
        parse_session_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        started = monotonic()
        while True:
            async with job.db(DISPATCH_DB_BUDGET_S) as conn:
                tag = await conn.execute(_DISPATCH_SQL)
            n = int(tag.split()[-1])
            if n:
                telemetry.record_evaluation_outbox("suppressed", n)
            if n < DISPATCH_BATCH or monotonic() - started >= DISPATCH_SELF_STOP_S:
                return Succeeded()

    return handler


def make_retention_handler(settings, *, monotonic=time.monotonic):
    async def handler(job):
        session = parse_session_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        started = monotonic()

        def stopped():
            return monotonic() - started >= RETENTION_SELF_STOP_S

        cutoff, cursor = session - timedelta(days=RESULT_KEEP_DAYS), date.min
        while True:
            if stopped():
                return Succeeded()
            async with job.db(HEAVY_DB_BUDGET_S) as conn:
                deleted = await conn.fetch(_RESULT_PRUNE_SQL, cutoff, cursor)
            if deleted:
                cursor = max(r["bar_date"] for r in deleted)
            if len(deleted) < RETENTION_BATCH:
                break
        marker_cutoff = session - timedelta(days=MARKER_KEEP_DAYS)
        for sql, args in ((_OUTBOX_PRUNE_SQL, ()), (_MARKER_PRUNE_SQL, (marker_cutoff,))):
            while True:
                if stopped():
                    return Succeeded()
                async with job.db(HEAVY_DB_BUDGET_S) as conn:
                    tag = await conn.execute(sql, *args)
                if int(tag.split()[-1]) < RETENTION_BATCH:
                    break
        return Succeeded()

    return handler
