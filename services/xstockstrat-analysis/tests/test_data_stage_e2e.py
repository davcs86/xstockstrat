"""Feature 368 end to end: a real worker with the stage registry, the ensure and PostgreSQL."""

import re
from datetime import timedelta
from pathlib import Path

import grpc
import pytest
from gen.analysis.v1 import analysis_pb2
from gen.marketdata.v1 import marketdata_pb2

from app.engine.data_stage_ensure import DataStageEnsure, DataStageRuns
from app.engine.job_graph import JobGraphSettings, JobGraphWorker
from app.jobs import build_registry
from app.jobs.data_stage import SHARD_KIND, SYMBOL_KIND, UNIVERSE_KIND
from app.repositories.pipeline_jobs import PipelineJobsRepository
from tests.conftest import RecordingStub, aio_rpc_error, snapshot_watcher
from tests.test_analysis_servicer import (
    _FIRING_BARS,
    _GT_100,
    _HEADERS,
    _ctx,
    _list_opps,
    _materialized_svc,
    _strat_row,
    _wl,
)
from tests.test_data_stage_ensure import _ts
from tests.test_data_stage_symbol import EMPTY, _backfill, _bar, _cov, _day_bounds, _periods
from tests.test_data_stage_universe import _doubles, _strategy
from tests.test_retention_prune_job import _drain
from tests.test_watchlist_readiness import _cache_row, _req, _wl_svc

pytestmark = pytest.mark.real_pg

APP = Path(__file__).resolve().parent.parent / "app"
_STAGE_TABLES = {
    "data_stage_runs",
    "data_stage_users",
    "data_stage_universe",
    "symbol_coverage",
    "symbol_bar",
    "symbol_bar_hole",
    "symbol_filings_check",
    "data_stage_finality",
    "strategies",
}

# A finished pass is moved past the 30-minute spacing by the database clock, never by waiting.
_WARP_FINISHED_PASS = """
UPDATE analysis.data_stage_runs r SET pass_created_at = now() - interval '31 minutes'
 WHERE done_at IS NULL
   AND EXISTS (SELECT 1 FROM analysis.pipeline_jobs j
                WHERE j.run_id = 'data_stage:' || r.session_date || '#' || r.pass)
   AND NOT EXISTS (SELECT 1 FROM analysis.pipeline_jobs j
                    WHERE j.run_id = 'data_stage:' || r.session_date || '#' || r.pass
                      AND j.state NOT IN ('succeeded', 'failed', 'dead', 'blocked'))
"""


def _down():
    return aio_rpc_error(grpc.StatusCode.UNAVAILABLE, "down")


class _Stage:
    """The production wiring of § 18 on a test pool; ``fail[symbol](pass)`` returns an exception
    the symbol's final ``BackfillBars`` call raises in that pass, or None."""

    def __init__(self, pool, closed_at, *, portfolio, ingest, cfg=None, concurrency=16):
        self.pool = pool
        self.session = (closed_at - timedelta(hours=5)).date()
        day_start, day_end = _day_bounds(self.session)
        self.calendar = marketdata_pb2.GetLastClosedSessionResponse(
            session_date=self.session.isoformat(),
            closed_at=_ts(closed_at),
            day_start=_ts(day_start),
            day_end=_ts(day_end),
        )
        self.fail = {}
        self.pass_now = 1
        self.marketdata = RecordingStub(
            {
                "GetLastClosedSession": lambda request: self.calendar,
                "BackfillBars": lambda request: self._bars(request),
                "GetDataCoverage": _cov(latest=self.session),
                "GetHistoricalFundamentals": _periods(self.session - timedelta(days=30)),
                "BackfillFundamentals": marketdata_pb2.BackfillFundamentalsResponse(),
            }
        )
        self.watcher = snapshot_watcher(
            **{
                "pipeline.worker_concurrency": concurrency,
                "pipeline.max_attempts": 2,
                "pipeline.data_stage_enabled": True,
                **(cfg or {}),
            }
        )
        self.settings = JobGraphSettings(self.watcher)
        repo = PipelineJobsRepository(pool)
        self._mono = 0.0
        self.ensure = DataStageEnsure(
            repo, DataStageRuns(pool), self.marketdata, self.settings, monotonic=lambda: self._mono
        )
        registry = build_registry(
            self.settings,
            marketdata=self.marketdata,
            portfolio=portfolio,
            ingest=ingest,
            cfg=self.watcher,
        )
        self.worker = JobGraphWorker(
            repo,
            pool,
            self.settings,
            registry,
            utc_today=lambda: self.session,
            ensures=(self.ensure.tick,),
        )

    def _bars(self, request):
        symbol = request.symbols[0]
        if request.return_bars:
            error = self.fail.get(symbol, lambda p: None)(self.pass_now)
            if error is not None:
                raise error
            return _backfill(symbol, bars=[_bar(self.session)])
        return _backfill(symbol, EMPTY)

    async def step(self, *, warp=True):
        self._mono += 61
        if warp:
            await self.pool.execute(_WARP_FINISHED_PASS)
        await self.worker.maintenance_tick()
        await self.pool.execute(
            "UPDATE analysis.pipeline_jobs SET next_attempt_at = now() "
            "WHERE state = 'ready' AND next_attempt_at > now()"
        )
        self.pass_now = (
            await self.pool.fetchval(
                "SELECT pass FROM analysis.data_stage_runs WHERE session_date = $1", self.session
            )
            or 1
        )
        await self.worker.claim_tick()
        await _drain(self.worker)

    async def until(self, predicate, *, limit=600, warp=True):
        for _ in range(limit):
            await self.step(warp=warp)
            if await predicate():
                return
        raise AssertionError("the stage did not reach the expected state")

    async def done(self):
        return await self.pool.fetchval(
            "SELECT done_at IS NOT NULL FROM analysis.data_stage_runs WHERE session_date = $1",
            self.session,
        )

    async def pass_finished(self, p):
        return await self.pool.fetchval(
            "SELECT count(*) > 0 AND bool_and(state IN ('succeeded','failed','dead','blocked')) "
            "FROM analysis.pipeline_jobs WHERE run_id = $1",
            f"data_stage:{self.session}#{p}",
        )

    async def coverage(self, symbol):
        return await self.pool.fetchrow(
            "SELECT * FROM analysis.symbol_coverage WHERE symbol = $1 AND session_date = $2",
            symbol,
            self.session,
        )

    async def jobs(self, kind, subject=None):
        return await self.pool.fetch(
            "SELECT subject, epoch, state FROM analysis.pipeline_jobs WHERE kind = $1 "
            "AND ($2::text IS NULL OR subject = $2) ORDER BY job_id",
            kind,
            subject,
        )


async def _closed_at(pool):
    return await pool.fetchval("SELECT now()") - timedelta(minutes=31)


async def _stage(pool, symbols, **kw):
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(held={"u1": symbols})
    return _Stage(pool, await _closed_at(pool), portfolio=portfolio, ingest=ingest, **kw)


async def test_a_healthy_run_covers_every_symbol_in_one_pass(data_stage_pg):
    symbols = [f"S{i:04d}" for i in range(2000)]
    stage = await _stage(data_stage_pg, symbols)
    await stage.until(stage.done)
    assert (
        await data_stage_pg.fetchval(
            "SELECT count(*) FROM analysis.symbol_coverage "
            "WHERE session_date = $1 AND bar_verdict = 'covered'",
            stage.session,
        )
        == 2000
    )
    assert len(await stage.jobs(SHARD_KIND)) == 4
    assert len(await stage.jobs(SYMBOL_KIND)) == 2000
    states = await data_stage_pg.fetch("SELECT DISTINCT state FROM analysis.pipeline_jobs")
    assert [r["state"] for r in states] == ["succeeded"]
    run = await data_stage_pg.fetchrow("SELECT pass FROM analysis.data_stage_runs")
    assert run["pass"] == 1


async def test_ac45_an_outage_in_passes_1_and_2_is_covered_in_pass_3(data_stage_pg):
    stage = await _stage(data_stage_pg, ["AAPL", "NVDA"])
    stage.fail["NVDA"] = lambda p: _down() if p <= 2 else None
    await stage.until(lambda: stage.pass_finished(2))
    assert await stage.coverage("NVDA") is None
    await stage.until(stage.done)
    row = await stage.coverage("NVDA")
    assert (row["bar_verdict"], row["pass"]) == ("covered", 3)


async def test_ac10_an_outage_in_all_four_passes_is_fetch_failed(data_stage_pg):
    stage = await _stage(data_stage_pg, ["AAPL", "NVDA"])
    stage.fail["NVDA"] = lambda p: _down()
    await stage.until(stage.done)
    row = await stage.coverage("NVDA")
    assert (row["bar_verdict"], row["fail_reason"], row["pass"]) == ("fetch_failed", "rpc", 4)
    for table in ("symbol_bar", "symbol_bar_hole"):
        assert not await data_stage_pg.fetchval(
            f"SELECT count(*) FROM analysis.{table} WHERE symbol = 'NVDA'"
        )
    nvda = await stage.jobs(SYMBOL_KIND, "NVDA")
    assert [j["epoch"][-2:] for j in nvda] == ["#1", "#2", "#3", "#4"]
    assert {j["state"] for j in nvda} == {"succeeded"}


async def test_ac46_pass_2_creates_a_data_job_only_for_the_deferred_symbol(data_stage_pg):
    stage = await _stage(data_stage_pg, ["AAPL", "MSFT", "NVDA"])
    stage.fail["NVDA"] = lambda p: _down() if p == 1 else None
    await stage.until(stage.done)
    second = [j["subject"] for j in await stage.jobs(SYMBOL_KIND) if j["epoch"].endswith("#2")]
    assert second == ["NVDA"]


async def test_ac47_a_dead_data_job_is_retried_in_the_next_pass(data_stage_pg):
    stage = await _stage(data_stage_pg, ["AAPL", "NVDA"])
    stage.fail["NVDA"] = lambda p: ValueError("bug") if p == 1 else None
    await stage.until(stage.done)
    nvda = await stage.jobs(SYMBOL_KIND, "NVDA")
    assert (nvda[0]["epoch"], nvda[0]["state"]) == (f"{stage.session}#1", "dead")
    assert f"{stage.session}#2" in [j["epoch"] for j in nvda]


async def test_ac35_a_dead_symbol_blocks_its_shard_and_the_pass_still_finishes(data_stage_pg):
    stage = await _stage(data_stage_pg, ["AAPL", "MSFT"])
    stage.fail["AAPL"] = lambda p: ValueError("bug")
    await stage.until(lambda: stage.pass_finished(1), warp=False)
    assert await stage.coverage("MSFT") is not None
    assert await stage.coverage("AAPL") is None
    assert [j["state"] for j in await stage.jobs(SYMBOL_KIND, "AAPL")] == ["dead"]
    assert [j["state"] for j in await stage.jobs(SHARD_KIND)] == ["blocked"]
    assert [j["state"] for j in await stage.jobs(UNIVERSE_KIND)] == ["blocked"]


async def test_ac18_created_jobs_finish_after_the_switch_is_turned_off(data_stage_pg):
    stage = await _stage(data_stage_pg, ["AAPL", "MSFT", "NVDA"], concurrency=2)

    async def created():
        return len(await stage.jobs(SYMBOL_KIND)) == 3

    await stage.until(created, warp=False)
    await stage.step(warp=False)
    states = [j["state"] for j in await stage.jobs(SYMBOL_KIND)]
    assert states.count("ready") == 1
    stage.watcher._snapshot.values["pipeline.data_stage_enabled"].bool_val = False

    async def finished():
        return {j["state"] for j in await stage.jobs(SYMBOL_KIND)} == {"succeeded"}

    await stage.until(finished, warp=False)
    for symbol in ("AAPL", "MSFT", "NVDA"):
        assert await stage.coverage(symbol) is not None


async def test_ac19_the_opportunity_and_readiness_responses_are_unchanged(data_stage_pg):
    opportunities = _materialized_svc(
        watchlists=[_wl(bindings=[("AAPL", "sx"), ("MSFT", "sx")])],
        strategies={"sx": _strat_row("sx", entry=_GT_100)},
        bars={"AAPL": _FIRING_BARS, "MSFT": _FIRING_BARS},
    )
    readiness = _wl_svc(
        [("AAPL", "s1")], cache={"AAPL": _cache_row(bar_epoch=100)}, coverage={"AAPL": 100}
    )
    readiness._kick_readiness_refresh = lambda *a, **k: None
    _, before_opps = await _list_opps(opportunities)
    before_ready = await readiness.GetWatchlistReadiness(_req(), _ctx(_HEADERS))
    assert {o.symbol for o in before_opps} == {"AAPL", "MSFT"}
    assert before_ready.rows[0].state == analysis_pb2.READINESS_STATE_RESOLVED

    stage = await _stage(data_stage_pg, ["AAPL", "MSFT"])
    await stage.until(stage.done)

    _, after_opps = await _list_opps(opportunities)
    after_ready = await readiness.GetWatchlistReadiness(_req(), _ctx(_HEADERS))
    assert list(after_opps) == list(before_opps)
    assert after_ready == before_ready


def test_ac19_the_stage_sql_names_only_its_own_tables():
    names = set()
    for path in (APP / "jobs" / "data_stage.py", APP / "engine" / "data_stage_ensure.py"):
        names |= set(re.findall(r"analysis\.\{?(\w+)", path.read_text()))
    names.discard("table")  # the retention plan's f-string placeholder, bound to _SESSION_TABLES
    assert names <= _STAGE_TABLES, names - _STAGE_TABLES
