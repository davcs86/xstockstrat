"""The daily ensure of the symbol data stage (feature 368): the run row, its passes, finality."""

import logging
import time
import uuid
from datetime import UTC, date, datetime, timedelta

import grpc
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.engine.job_graph import Lane
from app.identity import SYSTEM_READ_META
from app.jobs.data_stage import (
    FINALITY_KIND,
    GLOBAL_SUBJECT,
    PASSES,
    UNIVERSE_KIND,
    finality_run_id,
    stage_epoch,
    stage_run_id,
)
from app.repositories.pipeline_jobs import FINISHED_STATES
from app.repositories.read_budget import bounded_txn

log = logging.getLogger(__name__)

# Fixed invariants (design.md § 12), not config keys.
ASK_PERIOD_S = 60
ASK_TIMEOUT_S = 2
PASS_CHECK_PERIOD_S = 60
ENSURE_DB_BUDGET_S = 5
PASS_SPACING = timedelta(minutes=30)
FINALITY_AFTER = timedelta(hours=16)

_RUN_COLUMNS = (
    "session_date, closed_at, day_start, day_end, delay_minutes, pass, pass_created_at, done_at"
)


def _utc_now() -> datetime:
    return datetime.now(UTC)


class DataStageRuns:
    """``analysis.data_stage_runs`` on the service pool; each method is one bounded transaction
    whose gates are decided by the database clock (D-45)."""

    def __init__(self, pool):
        self._pool = pool

    async def insert(self, session, closed_at, day_start, day_end, delay):
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            await tx.execute(
                "INSERT INTO analysis.data_stage_runs (session_date, closed_at, day_start, "
                "day_end, delay_minutes, pass, pass_created_at) "
                "SELECT $1, $2, $3, $4, $5, 1, now() "
                "WHERE now() >= $2::timestamptz + make_interval(mins => $5::int) "
                "ON CONFLICT (session_date) DO NOTHING",
                session,
                closed_at,
                day_start,
                day_end,
                delay,
            )
            return await self._read(tx, session)

    async def read(self, session):
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            return await self._read(tx, session)

    @staticmethod
    async def _read(tx, session):
        row = await tx.fetchrow(
            f"SELECT {_RUN_COLUMNS} FROM analysis.data_stage_runs WHERE session_date = $1",
            session,
        )
        return None if row is None else dict(row)

    async def pending(self, session) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            return await tx.fetchval(
                "SELECT NOT EXISTS (SELECT 1 FROM analysis.data_stage_users "
                "WHERE session_date = $1) "
                "OR EXISTS (SELECT 1 FROM analysis.data_stage_universe u "
                "WHERE u.session_date = $1 AND NOT EXISTS (SELECT 1 FROM "
                "analysis.symbol_coverage c WHERE c.symbol = u.symbol AND c.session_date = $1))",
                session,
            )

    async def mark_done(self, session, p) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            tag = await tx.execute(
                "UPDATE analysis.data_stage_runs SET done_at = now() "
                "WHERE session_date = $1 AND pass = $2 AND done_at IS NULL",
                session,
                p,
            )
        return tag == "UPDATE 1"

    async def advance(self, session, p) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            tag = await tx.execute(
                "UPDATE analysis.data_stage_runs SET pass = pass + 1, pass_created_at = now() "
                "WHERE session_date = $1 AND pass = $2 AND done_at IS NULL "
                "AND now() >= pass_created_at + $3::interval",
                session,
                p,
                PASS_SPACING,
            )
        return tag == "UPDATE 1"

    async def finality_due(self, session) -> bool:
        async with bounded_txn(self._pool, ENSURE_DB_BUDGET_S) as tx:
            return bool(
                await tx.fetchval(
                    "SELECT now() >= closed_at + $2::interval FROM analysis.data_stage_runs "
                    "WHERE session_date = $1",
                    session,
                    FINALITY_AFTER,
                )
            )


def _ts(dt: datetime) -> Timestamp:
    t = Timestamp()
    t.FromDatetime(dt)
    return t


class DataStageEnsure:
    """One ``tick`` per worker maintenance tick (design.md § 2 steps 1-8, § 9.3). Every cache is
    process state the database can rebuild; no cache decides a gate the database decides."""

    def __init__(self, repo, runs, marketdata, settings, *, now=_utc_now, monotonic=time.monotonic):
        self._repo = repo
        self._runs = runs
        self._marketdata = marketdata
        self._settings = settings
        self._now = now
        self._monotonic = monotonic
        self._asked_at: float | None = None
        self._calendar: tuple[date, datetime, datetime, datetime] | None = None
        self._run: dict | None = None
        self._enqueued: set[tuple[date, int]] = set()
        self._finality: set[date] = set()
        self._checked_at: float | None = None

    async def tick(self) -> None:
        await self._ask()
        if self._calendar is None:
            return
        session, closed_at, day_start, day_end = self._calendar
        enabled = self._settings.data_stage_enabled
        if self._run is None:
            if not enabled():
                return
            delay = self._settings.data_stage_delay_minutes()
            if self._now() < closed_at + timedelta(minutes=delay):
                return
            self._run = await self._runs.insert(session, closed_at, day_start, day_end, delay)
            if self._run is None:
                return
        if self._run["done_at"] is not None:
            await self._finality_step(session, closed_at)
            return
        p = self._run["pass"]
        if enabled() and (session, p) not in self._enqueued:
            await self._repo.enqueue(
                UNIVERSE_KIND,
                GLOBAL_SUBJECT,
                stage_epoch(session, p),
                run_id=stage_run_id(session, p),
                lane=Lane.HELD,
            )
            self._enqueued.add((session, p))
            self._checked_at = None
        mono = self._monotonic()
        if self._checked_at is not None and mono - self._checked_at < PASS_CHECK_PERIOD_S:
            return
        self._checked_at = mono
        jobs = await self._repo.list_by_run(stage_run_id(session, p))
        if not jobs:
            self._enqueued.discard((session, p))
            return
        if any(j["state"] not in FINISHED_STATES for j in jobs):
            return
        pending = await self._runs.pending(session)
        if not pending or p == PASSES:
            if await self._runs.mark_done(session, p):
                log.info("data stage run done: session=%s pass=%d", session, p)
            await self._reread(session, closed_at)
            return
        if not enabled():
            return
        if await self._runs.advance(session, p):
            log.info("data stage pass started: session=%s pass=%d", session, p + 1)
        await self._reread(session, closed_at)

    async def _ask(self) -> None:
        mono = self._monotonic()
        if self._asked_at is not None and mono - self._asked_at < ASK_PERIOD_S:
            return
        self._asked_at = mono
        try:
            resp = await self._marketdata.GetLastClosedSession(
                marketdata_pb2.GetLastClosedSessionRequest(as_of=_ts(self._now())),
                metadata=[*SYSTEM_READ_META, ("x-trace-id", uuid.uuid4().hex)],
                timeout=ASK_TIMEOUT_S,
            )
            answer = (
                date.fromisoformat(resp.session_date),
                resp.closed_at.ToDatetime(tzinfo=UTC),
                resp.day_start.ToDatetime(tzinfo=UTC),
                resp.day_end.ToDatetime(tzinfo=UTC),
            )
        except (grpc.RpcError, TimeoutError, ValueError) as e:
            log.warning("data stage: calendar ask failed (%s: %s)", type(e).__name__, e)
            return
        if self._calendar is None or self._calendar[0] != answer[0]:
            self._run = None
            self._enqueued.clear()
            self._checked_at = None
        self._calendar = answer

    async def _reread(self, session, closed_at) -> None:
        self._run = await self._runs.read(session)
        if self._run is not None and self._run["done_at"] is not None:
            await self._finality_step(session, closed_at)

    async def _finality_step(self, session, closed_at) -> None:
        if not self._settings.data_stage_enabled() or session in self._finality:
            return
        if self._now() < closed_at + FINALITY_AFTER:
            return
        if not await self._runs.finality_due(session):
            return
        await self._repo.enqueue(
            FINALITY_KIND,
            GLOBAL_SUBJECT,
            session.isoformat(),
            run_id=finality_run_id(session),
            lane=Lane.WATCHLIST,
        )
        self._finality.add(session)
