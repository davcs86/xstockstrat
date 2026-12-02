"""The ensure of strategy evaluation on the job graph (feature 369): run rows, passes, closing."""

import logging
import time
from typing import NamedTuple

from app.engine.job_graph import Lane
from app.jobs.data_stage import GLOBAL_SUBJECT
from app.jobs.evaluation import (
    CLOSE_KIND,
    CLOSE_ROUNDS,
    DISPATCH_KIND,
    LEGACY_OPPORTUNITY_KIND,
    LEGACY_READINESS_KIND,
    PARITY_KIND,
    PASSES,
    RETENTION_KIND,
    RUN_KIND,
    SYMBOL_KIND,
    UNIVERSE_SQL,
    aux_run_id,
    close_run_id,
    eval_epoch,
    eval_run_id,
)
from app.repositories.pipeline_jobs import FINISHED_STATES
from app.repositories.read_budget import bounded_txn
from app.telemetry import record_evaluation_run_drain

log = logging.getLogger(__name__)

# Fixed invariants (design.md § 10), not config keys; the SQL intervals below are the window
# (7 days), the skip-log horizon (14 days), the not-done log (4 hours), the running data stage
# (3 hours) and the pass spacing (30 minutes).
ENSURE_PERIOD_S = 60
ENSURE_DB_BUDGET_S = 5

_FINISHED_SQL = "(" + ", ".join(f"'{s}'" for s in FINISHED_STATES) + ")"

# Feature 385 legacy parity windows: opportunity [closed_at, +3 h), readiness [S+1 07:00, 13:00)
# New York; each skip WARN only within 24 h after its window ends.
_READY_START = "((d.session_date + 1) + time '07:00') AT TIME ZONE 'America/New_York'"
_READY_END = "((d.session_date + 1) + time '13:00') AT TIME ZONE 'America/New_York'"
_LEGACY_ROW = (
    "EXISTS (SELECT 1 FROM analysis.evaluation_legacy_parity l "
    "WHERE l.session_date = d.session_date AND l.aspect = '{aspect}')"
)

_WINDOW_SQL = f"""
SELECT d.session_date, e.session_date IS NOT NULL AS has_run, e.pass, e.pass_created_at,
       e.done_at, e.unevaluated, e.close_round, e.closed_at,
       EXISTS (SELECT 1 FROM analysis.evaluation_parity q
                WHERE q.session_date = d.session_date) AS parity,
       {_LEGACY_ROW.format(aspect="opportunity")} AS legacy_opportunity,
       {_LEGACY_ROW.format(aspect="readiness")} AS legacy_readiness,
       COALESCE(now() < e.closed_at + interval '3 hours', false) AS opp_window,
       COALESCE(now() >= e.closed_at + interval '3 hours'
                AND now() < e.closed_at + interval '27 hours', false) AS opp_skip,
       now() >= {_READY_START} AND now() < {_READY_END} AS ready_window,
       now() >= {_READY_END} AND now() < {_READY_END} + interval '24 hours' AS ready_skip
  FROM analysis.data_stage_runs d
  LEFT JOIN analysis.evaluation_runs e ON e.session_date = d.session_date
 WHERE d.done_at >= now() - interval '7 days'
   AND (e.session_date IS NULL OR e.done_at IS NULL OR e.closed_at IS NULL
        OR NOT EXISTS (SELECT 1 FROM analysis.evaluation_parity q
                        WHERE q.session_date = d.session_date)
        OR (SELECT count(*) FROM analysis.evaluation_legacy_parity l
             WHERE l.session_date = d.session_date) < 2)
 ORDER BY d.session_date
"""
_LEGACY_FLAGS = (
    "parity",
    "legacy_opportunity",
    "legacy_readiness",
    "opp_window",
    "opp_skip",
    "ready_window",
    "ready_skip",
)

_STAGE_NOT_DONE_SQL = """
SELECT session_date FROM analysis.data_stage_runs
 WHERE done_at IS NULL AND pass_created_at >= now() - interval '7 days'
   AND pass_created_at < now() - interval '4 hours'
 ORDER BY session_date
"""

_ABANDONED_SQL = """
SELECT e.session_date FROM analysis.evaluation_runs e
  JOIN analysis.data_stage_runs d ON d.session_date = e.session_date
 WHERE e.done_at IS NULL AND d.done_at < now() - interval '7 days'
 ORDER BY e.session_date
"""

_OUTSIDE_WINDOW_SQL = """
SELECT d.session_date FROM analysis.data_stage_runs d
 WHERE d.done_at >= now() - interval '14 days' AND d.done_at < now() - interval '7 days'
   AND NOT EXISTS (SELECT 1 FROM analysis.evaluation_runs e WHERE e.session_date = d.session_date)
 ORDER BY d.session_date
"""

_NOT_CLOSED_SQL = f"""
SELECT e.session_date FROM analysis.evaluation_runs e
  JOIN analysis.data_stage_runs d ON d.session_date = e.session_date
 WHERE e.close_round = {CLOSE_ROUNDS} AND e.done_at IS NOT NULL AND e.closed_at IS NULL
   AND d.done_at >= now() - interval '7 days'
   AND NOT EXISTS (SELECT 1 FROM analysis.pipeline_jobs j
                    WHERE j.run_id
                          = 'evaluation_close:' || e.session_date::text || '#{CLOSE_ROUNDS}'
                      AND j.state NOT IN {_FINISHED_SQL})
 ORDER BY e.session_date
"""

_RUNNING_SQL = """
SELECT EXISTS (SELECT 1 FROM analysis.data_stage_runs
                WHERE done_at IS NULL AND pass_created_at > now() - interval '3 hours')
"""

_RUN_COLUMNS = "pass, pass_created_at, done_at, unevaluated, close_round, closed_at"

_PENDING_SQL = f"""
SELECT count(*) FROM ({UNIVERSE_SQL}) u
 WHERE NOT EXISTS (SELECT 1 FROM analysis.evaluation_symbols m
                    WHERE m.session_date = $1 AND m.symbol = u.symbol AND m.complete)
"""


class JobSpec(NamedTuple):
    kind: str
    subject: str
    epoch: str
    run_id: str
    lane: Lane


def run_job(session, p) -> JobSpec:
    return JobSpec(
        RUN_KIND, GLOBAL_SUBJECT, eval_epoch(session, p), eval_run_id(session, p), Lane.HELD
    )


def close_job(session, r) -> JobSpec:
    return JobSpec(
        CLOSE_KIND, GLOBAL_SUBJECT, eval_epoch(session, r), close_run_id(session, r), Lane.WATCHLIST
    )


def aux_job(kind, session) -> JobSpec:
    return JobSpec(
        kind, GLOBAL_SUBJECT, session.isoformat(), aux_run_id(kind, session), Lane.WATCHLIST
    )


class EvaluationRuns:
    """``analysis.evaluation_runs`` on the service pool; each method is one bounded transaction,
    and a method that changes the run row enqueues its job on that transaction (design § 2)."""

    def __init__(self, pool, repo):
        self._pool = pool
        self._repo = repo

    async def _enqueue(self, tx, spec: JobSpec) -> None:
        await self._repo.enqueue(
            spec.kind, spec.subject, spec.epoch, run_id=spec.run_id, lane=spec.lane, conn=tx
        )

    async def window(self) -> dict:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            sessions = []
            for r in await tx.fetch(_WINDOW_SQL):
                run = {k: r[k] for k in _RUN_COLUMNS.split(", ")} if r["has_run"] else None
                sessions.append(
                    {"session_date": r["session_date"], "run": run}
                    | {k: r[k] for k in _LEGACY_FLAGS}
                )
            facts = {}
            for name, sql in (
                ("stage_not_done", _STAGE_NOT_DONE_SQL),
                ("abandoned", _ABANDONED_SQL),
                ("outside_window", _OUTSIDE_WINDOW_SQL),
                ("not_closed", _NOT_CLOSED_SQL),
            ):
                facts[name] = [r["session_date"] for r in await tx.fetch(sql)]
        return {"sessions": sessions, **facts}

    async def data_stage_running(self) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            return bool(await tx.fetchval(_RUNNING_SQL))

    async def open_run(self, session) -> dict:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            await tx.execute(
                "INSERT INTO analysis.evaluation_runs (session_date, pass, pass_created_at) "
                "VALUES ($1, 1, now()) ON CONFLICT DO NOTHING",
                session,
            )
            row = dict(
                await tx.fetchrow(
                    f"SELECT {_RUN_COLUMNS} FROM analysis.evaluation_runs WHERE session_date = $1",
                    session,
                )
            )
            await self._enqueue(tx, run_job(session, row["pass"]))
        return row

    async def enqueue_pass(self, session, p) -> None:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            await self._enqueue(tx, run_job(session, p))

    async def pending(self, session) -> int:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            return await tx.fetchval(_PENDING_SQL, session)

    async def mark_done(self, session, p, pending, last_finished) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            tag = await tx.execute(
                "UPDATE analysis.evaluation_runs SET done_at = now(), unevaluated = $3, "
                "last_job_finished_at = $4 "
                "WHERE session_date = $1 AND pass = $2 AND done_at IS NULL",
                session,
                p,
                pending,
                last_finished,
            )
            if tag != "UPDATE 1":
                return False
            for spec in (
                close_job(session, 1),
                aux_job(DISPATCH_KIND, session),
                aux_job(RETENTION_KIND, session),
            ):
                await self._enqueue(tx, spec)
        return True

    async def advance(self, session, p) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            tag = await tx.execute(
                "UPDATE analysis.evaluation_runs SET pass = pass + 1, pass_created_at = now() "
                "WHERE session_date = $1 AND pass = $2 AND done_at IS NULL "
                "AND now() >= pass_created_at + interval '30 minutes'",
                session,
                p,
            )
            if tag != "UPDATE 1":
                return False
            await self._enqueue(tx, run_job(session, p + 1))
        return True

    async def next_close_round(self, session, r) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            tag = await tx.execute(
                "UPDATE analysis.evaluation_runs SET close_round = $2 + 1 "
                "WHERE session_date = $1 AND close_round = $2 AND closed_at IS NULL",
                session,
                r,
            )
            if tag != "UPDATE 1":
                return False
            await self._enqueue(tx, close_job(session, r + 1))
        return True

    async def enqueue_parity(self, session) -> None:
        await self.enqueue_aux(PARITY_KIND, session)

    async def enqueue_aux(self, kind, session) -> None:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            await self._enqueue(tx, aux_job(kind, session))

    async def first_bar_at(self, session):
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            return await tx.fetchval(
                "SELECT min(created_at) FROM analysis.symbol_bar WHERE session_date = $1", session
            )


_FACT_WARNINGS = (
    ("stage_not_done", "evaluation skipped: data stage run not done: session=%s"),
    ("abandoned", "evaluation run abandoned: session=%s"),
    ("outside_window", "evaluation skipped: data stage run outside the window: session=%s"),
    ("not_closed", "evaluation run not closed: session=%s"),
)


class EvaluationEnsure:
    """One ``tick`` per worker maintenance tick (design.md § 2 steps 0-8). Every cache is process
    state the database can rebuild; no cache decides a gate the database decides."""

    def __init__(self, repo, runs, settings, *, monotonic=time.monotonic):
        self._repo = repo
        self._runs = runs
        self._settings = settings
        self._monotonic = monotonic
        self._ticked_at: float | None = None
        self._enqueued: set = set()
        self._warned: set = set()

    def _warn_once(self, key, message, session) -> None:
        if (key, session) not in self._warned:
            self._warned.add((key, session))
            log.warning(message, session)

    async def tick(self) -> None:
        if not self._settings.evaluation_enabled():
            return
        mono = self._monotonic()
        if self._ticked_at is not None and mono - self._ticked_at < ENSURE_PERIOD_S:
            return
        self._ticked_at = mono
        window = await self._runs.window()
        for key, message in _FACT_WARNINGS:
            for session in window[key]:
                self._warn_once(key, message, session)
        gate = await self._runs.data_stage_running()
        open_ = next(
            (s for s in window["sessions"] if s["run"] is None or s["run"]["done_at"] is None),
            None,
        )
        if open_ is not None:
            await self._work(open_["session_date"], open_["run"], gate)
        for s in window["sessions"]:
            if s["run"] is not None and s["run"]["done_at"] is not None:
                await self._closing(s["session_date"], s["run"], s)

    async def _work(self, session, run, gate) -> None:
        if run is None:
            if gate:
                return
            run = await self._runs.open_run(session)
            self._enqueued.add((session, run["pass"]))
        p = run["pass"]
        if (session, p) not in self._enqueued:
            await self._runs.enqueue_pass(session, p)
            self._enqueued.add((session, p))
        total, unfinished = await self._repo.count_by_run(eval_run_id(session, p))
        if total == 0:
            self._enqueued.discard((session, p))
            return
        if unfinished:
            return
        pending = await self._runs.pending(session)
        if pending == 0 or p == PASSES:
            last = await self._last_symbol_finished(session, p)
            if await self._runs.mark_done(session, p, pending, last):
                log.info(
                    "evaluation run done: session=%s pass=%d unevaluated=%d", session, p, pending
                )
                first = await self._runs.first_bar_at(session)
                if first is not None and last is not None:
                    record_evaluation_run_drain((last - first).total_seconds())
                if pending:
                    log.warning(
                        "evaluation run done with unevaluated symbols: session=%s unevaluated=%d",
                        session,
                        pending,
                    )
            return
        if gate:
            return
        if await self._runs.advance(session, p):
            self._enqueued.add((session, p + 1))
            log.info("evaluation pass started: session=%s pass=%d", session, p + 1)

    async def _last_symbol_finished(self, session, p):
        finished = [
            j["finished_at"]
            for q in range(1, p + 1)
            for j in await self._repo.list_by_run(eval_run_id(session, q))
            if j["kind"] == SYMBOL_KIND and j["finished_at"] is not None
        ]
        return max(finished, default=None)

    async def _closing(self, session, run, s) -> None:
        if run["closed_at"] is None:
            r = run["close_round"]
            _, unfinished = await self._repo.count_by_run(close_run_id(session, r))
            if unfinished == 0 and r < CLOSE_ROUNDS:
                await self._runs.next_close_round(session, r)
            return
        for kind, aspect, prefix in (
            (LEGACY_OPPORTUNITY_KIND, "opportunity", "opp"),
            (LEGACY_READINESS_KIND, "readiness", "ready"),
        ):
            if s[f"legacy_{aspect}"]:
                continue
            total, unfinished = await self._repo.count_by_run(aux_run_id(kind, session))
            if total == 0 and s[f"{prefix}_window"]:
                await self._runs.enqueue_aux(kind, session)
                self._enqueued.add((kind, session))
            elif total == 0 and s[f"{prefix}_skip"]:
                self._warn_once(
                    ("legacy_skip", aspect),
                    "legacy parity skipped: outside window: session=%s aspect=" + aspect,
                    session,
                )
            elif total > 0 and unfinished == 0:
                self._warn_once(
                    ("legacy_not_written", aspect),
                    "evaluation legacy parity not written: session=%s aspect=" + aspect,
                    session,
                )
        if s["parity"]:
            return
        total, unfinished = await self._repo.count_by_run(aux_run_id(PARITY_KIND, session))
        if total == 0:
            await self._runs.enqueue_parity(session)
        elif unfinished == 0:
            self._warn_once("parity", "evaluation parity not written: session=%s", session)
