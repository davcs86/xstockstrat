"""Feature 368 daily ensure (design.md § 2, § 9.3): the run row, the passes and the finality job."""

import asyncio
import logging
import types
from datetime import UTC, date, datetime, timedelta

import grpc
import pytest
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.engine.data_stage_ensure import DataStageEnsure, DataStageRuns
from app.engine.job_graph import JobGraphSettings
from app.jobs.data_stage import FINALITY_KIND, UNIVERSE_KIND
from app.repositories.pipeline_jobs import PipelineJobsRepository
from tests.conftest import (
    FakeDataStageRuns,
    FakeJobRepo,
    RecordingStub,
    VirtualTime,
    aio_rpc_error,
    snapshot_watcher,
)

S = date(2026, 11, 27)
S25 = date(2026, 11, 25)
S30 = date(2026, 11, 30)


def _ny(d, h, m=0, s=0):
    """Wall time ``h:m:s`` New York (EST, UTC-5) on ``d``."""
    return datetime(d.year, d.month, d.day, h, m, s, tzinfo=UTC) + timedelta(hours=5)


def _ts(dt):
    t = Timestamp()
    t.FromDatetime(dt)
    return t


def _answer(session, closed_at=None):
    closed_at = closed_at or _ny(session, 16)
    day_start = closed_at - timedelta(hours=16)
    return marketdata_pb2.GetLastClosedSessionResponse(
        session_date=session.isoformat(),
        closed_at=_ts(closed_at),
        day_start=_ts(day_start),
        day_end=_ts(day_start + timedelta(days=1) - timedelta(seconds=1)),
    )


class _Stage:
    """One fake deployment on the virtual clock: a job repository, the run rows and a calendar."""

    def __init__(self, vt, start, *, session=S, **cfg):
        self.vt = vt
        self._t0 = vt.now
        self._w0 = start
        self.session = session
        self.ask_error = None
        self.repo = FakeJobRepo(lambda: vt.now)
        self.runs = FakeDataStageRuns(self.wall)
        self.marketdata = RecordingStub({"GetLastClosedSession": lambda request: self._ask()})
        self.watcher = snapshot_watcher(
            **{
                "pipeline.data_stage_enabled": True,
                "pipeline.data_stage_delay_minutes": 30,
                **cfg,
            }
        )
        self.settings = JobGraphSettings(self.watcher)

    def wall(self):
        return self._w0 + timedelta(seconds=self.vt.now - self._t0)

    def _ask(self):
        if self.ask_error is not None:
            raise self.ask_error
        return _answer(self.session)

    def ensure(self):
        return DataStageEnsure(
            self.repo,
            self.runs,
            self.marketdata,
            self.settings,
            now=self.wall,
            monotonic=lambda: self.vt.now,
        )

    def set(self, key, value):
        v = self.watcher._snapshot.values[key]
        if isinstance(value, bool):
            v.bool_val = value
        else:
            v.int_val = value

    async def run(self, seconds, *ensures, step=5):
        """Tick every ensure each ``step`` virtual seconds for ``seconds``."""
        end = self.vt.now + seconds
        while self.vt.now < end:
            for e in ensures:
                await e.tick()
            await self.vt.advance(step)

    async def run_until(self, wall, *ensures):
        await self.run((wall - self.wall()).total_seconds(), *ensures)

    def jobs(self, kind):
        return [j for j in self.repo.jobs.values() if j["kind"] == kind]

    def finish(self, kind=UNIVERSE_KIND):
        for j in self.jobs(kind):
            j["state"] = "succeeded"


# 1. The run row (§ 2 steps 1-2).


async def test_ac26_the_run_row_appears_at_close_plus_delay(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 29, 55), ensure)
    assert stage.runs.rows == {}
    await stage.run_until(_ny(S, 16, 30, 5), ensure)
    assert list(stage.runs.rows) == [S]
    row = stage.runs.rows[S]
    assert (row["pass"], row["delay_minutes"], row["closed_at"]) == (1, 30, _ny(S, 16))


async def test_ac43_a_half_day_session_runs_from_the_1600_close(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 13, 30))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 31), ensure)
    row = stage.runs.rows[S]
    assert row["closed_at"] == _ny(S, 16)
    assert row["pass_created_at"] == _ny(S, 16, 30)


async def test_ac16_no_run_row_for_a_weekend_day(virtual_time):
    stage = _Stage(virtual_time, _ny(date(2026, 11, 28), 10))
    await stage.run(30, stage.ensure())
    assert list(stage.runs.rows) == [S]


async def test_ac38_the_run_row_is_frozen_when_the_delay_key_changes(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 40), ensure)
    stage.set("pipeline.data_stage_delay_minutes", 120)
    stage.finish()
    await stage.run_until(_ny(S, 17, 2), ensure)
    row = stage.runs.rows[S]
    assert (row["closed_at"], row["delay_minutes"], row["pass"]) == (_ny(S, 16), 30, 2)
    assert [j["epoch"] for j in stage.jobs(UNIVERSE_KIND)] == ["2026-11-27#1", "2026-11-27#2"]


async def test_ac39_a_missed_session_gets_no_run(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 17))
    await stage.run(10, stage.ensure())
    assert list(stage.runs.rows) == [S]


def test_the_ensure_constructs_with_its_four_positional_arguments():
    stage_repo, runs = FakeJobRepo(lambda: 0.0), FakeDataStageRuns(lambda: datetime.now(UTC))
    settings = JobGraphSettings(snapshot_watcher())
    DataStageEnsure(stage_repo, runs, RecordingStub(), settings)


# 2. The ask (§ 2 step 1).


async def test_the_calendar_is_asked_at_most_once_a_minute_with_the_system_identity(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    await stage.run(300, stage.ensure())
    asks = stage.marketdata.of("GetLastClosedSession")
    assert len(asks) == 5
    _, request, metadata = asks[0]
    assert request.as_of.ToDatetime(tzinfo=UTC) == _ny(S, 16, 25)
    assert ("x-user-id", "system") in metadata
    assert len({v for _, _, md in asks for k, v in md if k == "x-trace-id"}) == 5
    timeouts = [c.kwargs["timeout"] for c in stage.marketdata.GetLastClosedSession.await_args_list]
    assert timeouts == [2] * 5


async def test_a_failing_ask_warns_once_a_minute_and_keeps_the_cached_answer(virtual_time, caplog):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run(5, ensure)
    stage.ask_error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE, "down")
    with caplog.at_level(logging.WARNING):
        await stage.run(595, ensure)
    warns = [r for r in caplog.records if "data stage: calendar ask failed" in r.getMessage()]
    assert len(warns) == 9
    assert list(stage.runs.rows) == [S]


async def test_with_no_cached_answer_nothing_is_created(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    stage.ask_error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE, "down")
    await stage.run(3600, stage.ensure())
    assert stage.runs.rows == {}
    assert stage.runs.calls == []
    assert stage.repo.jobs == {}


# 3. The enqueue and the pass check (§ 2 steps 4-5).


async def test_one_universe_job_per_pass_across_two_instances(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    await stage.run_until(_ny(S, 16, 35), stage.ensure(), stage.ensure())
    (job,) = stage.jobs(UNIVERSE_KIND)
    assert (job["subject"], job["epoch"], job["run_id"], job["lane"]) == (
        "global",
        "2026-11-27#1",
        "data_stage:2026-11-27#1",
        20,
    )


async def test_ac65_a_pass_with_no_job_rows_is_enqueued_again_and_never_done(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 17, 10))
    stage.runs.seed(S, closed_at=_ny(S, 16), p=2, pass_created_at=_ny(S, 17))
    stage.runs.pending_value = False
    ensure = stage.ensure()
    await stage.run(5, ensure)
    (job,) = stage.jobs(UNIVERSE_KIND)
    assert job["epoch"] == "2026-11-27#2"
    del stage.repo.jobs[job["job_id"]]
    await stage.run(125, ensure)
    assert [j["epoch"] for j in stage.jobs(UNIVERSE_KIND)] == ["2026-11-27#2"]
    assert "mark_done" not in stage.runs.calls


async def test_the_pass_check_runs_from_the_enqueue_at_most_once_a_minute(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 30))
    await stage.run(300, stage.ensure())
    assert stage.repo.calls.count("enqueue") == 1
    assert stage.repo.calls.count("list_by_run") == 5
    assert stage.repo.calls.index("list_by_run") == stage.repo.calls.index("enqueue") + 1
    assert "pending" not in stage.runs.calls


# 4. Done and advance (§ 2 steps 6-8).


async def test_ac64_a_run_with_nothing_pending_is_done_without_waiting_for_the_spacing(
    virtual_time, caplog
):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 36), ensure)
    stage.finish()
    stage.runs.pending_value = False
    with caplog.at_level(logging.INFO):
        await stage.run(65, ensure)
    done_at = stage.runs.rows[S]["done_at"]
    assert done_at is not None and done_at <= _ny(S, 16, 37, 5)
    assert any("data stage run done" in r.getMessage() for r in caplog.records)


async def test_ac31_an_empty_universe_pass_is_marked_done(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 29))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 30, 5), ensure)
    stage.finish()
    stage.runs.pending_value = False
    await stage.run(60, ensure)
    assert stage.runs.rows[S]["done_at"] is not None


async def test_ac50_the_last_pass_is_marked_done_with_a_symbol_still_pending(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 18, 31))
    stage.runs.seed(S, closed_at=_ny(S, 16), p=4, pass_created_at=_ny(S, 18, 30))
    ensure = stage.ensure()
    await stage.run(5, ensure)
    stage.finish()
    await stage.run(60, ensure)
    assert stage.runs.rows[S]["done_at"] is not None
    assert stage.runs.rows[S]["pass"] == 4
    assert "advance" not in stage.runs.calls


async def test_a_pending_pass_advances_only_after_the_spacing(virtual_time, caplog):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 31), ensure)
    stage.finish()
    await stage.run_until(_ny(S, 16, 59, 55), ensure)
    assert stage.runs.rows[S]["pass"] == 1
    with caplog.at_level(logging.INFO):
        await stage.run_until(_ny(S, 17, 0, 10), ensure)
    assert stage.runs.rows[S]["pass"] == 2
    assert stage.runs.rows[S]["pass_created_at"] == _ny(S, 17)
    assert any("data stage pass started" in r.getMessage() for r in caplog.records)
    # The new pass is checked on the tick of its enqueue, not a minute later.
    assert stage.repo.calls[-2:] == ["enqueue", "list_by_run"]


async def test_the_virtual_clock_keeps_whole_second_gaps_exact_from_a_fractional_start():
    # 1234.5678 is a real-clock reading whose 5 s steps drift; 12345.678901 does not.
    vt = VirtualTime(types.SimpleNamespace(time=lambda: 1234.5678, _scheduled=[]))
    seen = [vt.now]
    for _ in range(200):
        await vt.advance(5)
        seen.append(vt.now)
    assert {b - a for a, b in zip(seen, seen[12:])} == {60.0}


async def test_a_lost_advance_follows_the_row_another_instance_advanced(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 31), ensure)
    stage.finish()
    await stage.run_until(_ny(S, 16, 59, 55), ensure)
    stage.runs.rows[S].update({"pass": 2, "pass_created_at": _ny(S, 17)})
    await stage.run_until(_ny(S, 17, 1, 5), ensure)
    assert stage.runs.rows[S]["pass"] == 2
    assert [j["epoch"] for j in stage.jobs(UNIVERSE_KIND)] == ["2026-11-27#1", "2026-11-27#2"]


async def test_a_lost_mark_done_follows_the_row_another_instance_finished(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 18, 31))
    stage.runs.seed(S, closed_at=_ny(S, 16), p=4, pass_created_at=_ny(S, 18, 30))
    ensure = stage.ensure()
    await stage.run(5, ensure)
    stage.finish()
    stage.runs.rows[S]["done_at"] = _ny(S, 18, 31, 30)
    await stage.run(65, ensure)
    assert stage.runs.calls.count("mark_done") == 1
    assert stage.runs.calls[-1] != "mark_done"
    assert stage.runs.rows[S]["done_at"] == _ny(S, 18, 31, 30)


async def test_ac18_the_switch_off_stops_passes_and_runs_but_still_marks_done(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 25))
    ensure = stage.ensure()
    await stage.run_until(_ny(S, 16, 31), ensure)
    stage.finish()
    stage.set("pipeline.data_stage_enabled", False)
    await stage.run_until(_ny(S, 17, 30), ensure)
    assert stage.runs.rows[S]["pass"] == 1
    assert "advance" not in stage.runs.calls
    assert len(stage.jobs(UNIVERSE_KIND)) == 1
    stage.runs.pending_value = False
    await stage.run(65, ensure)
    assert stage.runs.rows[S]["done_at"] is not None
    stage.session = S30
    stage._w0 += timedelta(days=3)
    await stage.run(120, ensure)
    assert list(stage.runs.rows) == [S]


async def test_ac61_an_undone_run_is_abandoned_when_the_session_moves_on(virtual_time):
    stage = _Stage(virtual_time, _ny(S, 16, 35), session=S25)
    stage.runs.seed(S25, closed_at=_ny(S25, 16), p=2, pass_created_at=_ny(S25, 17))
    ensure = stage.ensure()
    await stage.run(5, ensure)
    stage.session = S
    stage.finish()
    await stage.run(65, ensure)
    assert sorted(stage.runs.rows) == [S25, S]
    old = stage.runs.rows[S25]
    assert (old["pass"], old["done_at"]) == (2, None)
    assert "2026-11-25#3" not in [j["epoch"] for j in stage.jobs(UNIVERSE_KIND)]


# 5. The finality job (§ 9.3).


def _done(stage, done_at):
    stage.runs.seed(S, closed_at=_ny(S, 16), p=1, pass_created_at=_ny(S, 16, 30), done_at=done_at)


async def test_ac55_the_finality_job_is_enqueued_once_at_close_plus_16_hours(virtual_time):
    stage = _Stage(virtual_time, _ny(date(2026, 11, 28), 7, 55))
    _done(stage, _ny(S, 16, 40))
    one, two = stage.ensure(), stage.ensure()
    await stage.run_until(_ny(date(2026, 11, 28), 7, 59, 55), one, two)
    assert stage.jobs(FINALITY_KIND) == []
    await stage.run_until(_ny(date(2026, 11, 28), 8, 3), one, two)
    (job,) = stage.jobs(FINALITY_KIND)
    assert (job["subject"], job["epoch"], job["run_id"], job["lane"]) == (
        "global",
        "2026-11-27",
        "data_stage_finality:2026-11-27",
        10,
    )
    assert stage.repo.calls.count("enqueue") == 2
    assert stage.jobs(UNIVERSE_KIND) == []


async def test_no_finality_job_for_an_undone_run(virtual_time):
    stage = _Stage(virtual_time, _ny(date(2026, 11, 28), 8))
    stage.runs.seed(S, closed_at=_ny(S, 16), p=1, pass_created_at=_ny(S, 16, 30))
    await stage.run(120, stage.ensure())
    assert stage.jobs(FINALITY_KIND) == []


async def test_no_finality_job_with_the_switch_off(virtual_time):
    stage = _Stage(
        virtual_time, _ny(date(2026, 11, 28), 8), **{"pipeline.data_stage_enabled": False}
    )
    _done(stage, _ny(S, 16, 40))
    await stage.run(120, stage.ensure())
    assert stage.jobs(FINALITY_KIND) == []


async def test_a_run_done_after_16_hours_gets_its_finality_job_at_done(virtual_time):
    stage = _Stage(virtual_time, _ny(date(2026, 11, 28), 9))
    stage.runs.seed(S, closed_at=_ny(S, 16), p=4, pass_created_at=_ny(S, 18, 30))
    ensure = stage.ensure()
    await stage.run(5, ensure)
    stage.finish()
    stage.runs.pending_value = False
    await stage.run(60, ensure)
    assert stage.runs.rows[S]["done_at"] is not None
    assert len(stage.jobs(FINALITY_KIND)) == 1


# 6. Against PostgreSQL: the real DataStageRuns and PipelineJobsRepository.


async def _db_now(pool):
    return await pool.fetchval("SELECT now()")


def _bounds(closed_at):
    return closed_at - timedelta(hours=16), closed_at + timedelta(hours=8) - timedelta(seconds=1)


@pytest.mark.real_pg
async def test_ac2_two_ensures_create_one_run_row_and_one_universe_job(data_stage_pg):
    closed_at = await _db_now(data_stage_pg) - timedelta(minutes=31)
    session = closed_at.date()
    marketdata = RecordingStub(
        {"GetLastClosedSession": lambda request: _answer(session, closed_at)}
    )
    settings = JobGraphSettings(snapshot_watcher())
    repo = PipelineJobsRepository(data_stage_pg)
    runs = DataStageRuns(data_stage_pg)
    one = DataStageEnsure(repo, runs, marketdata, settings)
    two = DataStageEnsure(repo, runs, marketdata, settings)
    await asyncio.gather(one.tick(), two.tick())
    assert await data_stage_pg.fetchval("SELECT count(*) FROM analysis.data_stage_runs") == 1
    jobs = await data_stage_pg.fetch(
        "SELECT epoch, lane FROM analysis.pipeline_jobs WHERE kind = $1", UNIVERSE_KIND
    )
    assert [tuple(j) for j in jobs] == [(f"{session}#1", 20)]


@pytest.mark.real_pg
async def test_the_run_row_gate_is_decided_by_the_database_clock(data_stage_pg):
    runs = DataStageRuns(data_stage_pg)
    early = await _db_now(data_stage_pg) - timedelta(minutes=29)
    assert await runs.insert(S, early, *_bounds(early), 30) is None
    on_time = await _db_now(data_stage_pg) - timedelta(minutes=30)
    row = await runs.insert(S, on_time, *_bounds(on_time), 30)
    assert (row["session_date"], row["pass"], row["done_at"]) == (S, 1, None)
    assert (await runs.read(S))["closed_at"] == on_time
    assert await runs.read(S30) is None


@pytest.mark.real_pg
async def test_advance_and_mark_done_are_compare_and_set(data_stage_pg):
    runs = DataStageRuns(data_stage_pg)
    closed_at = await _db_now(data_stage_pg) - timedelta(hours=2)
    await runs.insert(S, closed_at, *_bounds(closed_at), 30)
    assert await runs.advance(S, 1) is False
    await data_stage_pg.execute(
        "UPDATE analysis.data_stage_runs SET pass_created_at = now() - interval '31 minutes'"
    )
    assert sorted(await asyncio.gather(runs.advance(S, 1), runs.advance(S, 1))) == [False, True]
    assert (await runs.read(S))["pass"] == 2
    assert await runs.mark_done(S, 1) is False
    assert await runs.mark_done(S, 2) is True
    assert await runs.mark_done(S, 2) is False


@pytest.mark.real_pg
async def test_pending_follows_the_marker_and_the_coverage_rows(data_stage_pg):
    runs = DataStageRuns(data_stage_pg)
    assert await runs.pending(S) is True
    await data_stage_pg.execute(
        "INSERT INTO analysis.data_stage_users (session_date, user_id, snapshotted, symbol_count) "
        "VALUES ($1, 'u-1', true, 1)",
        S,
    )
    assert await runs.pending(S) is False
    await data_stage_pg.execute(
        "INSERT INTO analysis.data_stage_universe (session_date, user_id, symbol, held) "
        "VALUES ($1, 'u-1', 'AAPL', true)",
        S,
    )
    assert await runs.pending(S) is True
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "final_outcome, latest_bar, bars_in_window, confirmed_gaps, fundamentals_state) "
        "VALUES ('AAPL', $1, 'data_stage:2026-11-27#1', 1, 'no_vendor_data', 'empty', NULL, 0, 0, "
        "'unavailable')",
        S,
    )
    assert await runs.pending(S) is False


@pytest.mark.real_pg
async def test_finality_due_flips_at_close_plus_16_hours(data_stage_pg):
    runs = DataStageRuns(data_stage_pg)
    closed_at = await _db_now(data_stage_pg) - timedelta(hours=16) + timedelta(minutes=1)
    await runs.insert(S, closed_at, *_bounds(closed_at), 5)
    assert await runs.finality_due(S) is False
    await data_stage_pg.execute(
        "UPDATE analysis.data_stage_runs SET closed_at = now() - interval '16 hours 1 second', "
        "day_start = now() - interval '32 hours', day_end = now() - interval '8 hours'"
    )
    assert await runs.finality_due(S) is True
