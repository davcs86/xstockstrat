"""Feature 368 shard job (design.md § 5): the slice, the coverage filter and the lanes."""

import logging
from datetime import date

import pytest

from app.engine.job_graph import (
    HandlerRegistry,
    JobGraphSettings,
    JobGraphWorker,
    Lane,
    PermanentJobError,
    Succeeded,
    WaitOn,
)
from app.jobs.data_stage import (
    SHARD_KIND,
    SYMBOL_KIND,
    UNIVERSE_KIND,
    make_shard_handler,
    make_universe_handler,
)
from app.repositories.pipeline_jobs import PipelineJobsRepository
from tests.conftest import RecordingStub, StageJob, snapshot_watcher
from tests.test_retention_prune_job import _drain

pytestmark = pytest.mark.real_pg

S = date(2026, 11, 27)
EPOCH = "2026-11-27#1"


async def _snapshot(pool, rows, session=S):
    """Seed universe rows ``(user, symbol, held)`` and the marker."""
    await pool.execute(
        "INSERT INTO analysis.data_stage_universe (session_date, user_id, symbol, held) "
        "SELECT $1, * FROM unnest($2::text[], $3::text[], $4::boolean[])",
        session,
        [r[0] for r in rows],
        [r[1] for r in rows],
        [r[2] for r in rows],
    )
    await pool.execute(
        "INSERT INTO analysis.data_stage_users VALUES ($1, 'system', true, NULL, 0)", session
    )


def _symbols(n):
    return [f"S{i:04d}" for i in range(n)]


async def _shard(pool, subject="0", *, epoch=EPOCH, **kw):
    job = StageJob(pool, kind=SHARD_KIND, subject=subject, epoch=epoch, **kw)
    return await make_shard_handler()(job), job


async def _through_the_worker(pool):
    """Run a universe job for S through the worker until no universe or shard job is pending;
    a recording ``data_stage.symbol`` handler succeeds at once."""
    settings = JobGraphSettings(snapshot_watcher(**{"pipeline.worker_concurrency": 16}))
    seen = []

    async def symbol_handler(job):
        seen.append(job.subject)
        return Succeeded()

    registry = HandlerRegistry()
    registry.register(
        UNIVERSE_KIND,
        make_universe_handler(
            settings, portfolio=RecordingStub(), ingest=RecordingStub(), cfg=snapshot_watcher()
        ),
        child_kinds=(SHARD_KIND,),
    )
    registry.register(SHARD_KIND, make_shard_handler(), child_kinds=(SYMBOL_KIND,))
    registry.register(SYMBOL_KIND, symbol_handler)
    repo = PipelineJobsRepository(pool)
    worker = JobGraphWorker(repo, pool, settings, registry, utc_today=lambda: S)
    await repo.enqueue(UNIVERSE_KIND, "global", EPOCH, run_id="r", lane=Lane.WATCHLIST)
    for _ in range(40):
        await worker.claim_tick()
        await _drain(worker)
        pending = await pool.fetchval(
            "SELECT count(*) FROM analysis.pipeline_jobs "
            "WHERE kind = ANY($1::text[]) AND state IN ('ready', 'running')",
            [UNIVERSE_KIND, SHARD_KIND],
        )
        if pending == 0:
            await _drain(worker)
            return worker
    raise AssertionError("universe and shard jobs did not finish")


async def _jobs(pool, kind):
    return await pool.fetch(
        "SELECT subject, epoch, lane FROM analysis.pipeline_jobs WHERE kind = $1 ORDER BY subject",
        kind,
    )


async def test_ac5_a_held_symbol_gets_the_held_lane(data_stage_pg):
    pool = data_stage_pg
    await _snapshot(pool, [("u1", "AAPL", True), ("u2", "AAPL", False), ("u2", "MSFT", False)])
    out, _ = await _shard(pool)
    assert isinstance(out, WaitOn)
    assert {c.subject: c.lane for c in out.children} == {"AAPL": Lane.HELD, "MSFT": Lane.WATCHLIST}
    assert all(c.kind == SYMBOL_KIND and c.epoch == EPOCH for c in out.children)
    await _through_the_worker(pool)
    assert {r["subject"]: r["lane"] for r in await _jobs(pool, SYMBOL_KIND)} == {
        "AAPL": 20,
        "MSFT": 10,
    }


async def test_ac34_1200_symbols_make_3_shards_and_1200_data_jobs(data_stage_pg):
    pool = data_stage_pg
    await _snapshot(pool, [("u1", s, False) for s in _symbols(1200)])
    await _through_the_worker(pool)
    assert [r["subject"] for r in await _jobs(pool, SHARD_KIND)] == ["0", "1", "2"]
    assert len(await _jobs(pool, SYMBOL_KIND)) == 1200
    per_shard = await pool.fetch(
        "SELECT count(*) AS n FROM analysis.pipeline_job_deps d "
        "JOIN analysis.pipeline_jobs p ON p.job_id = d.parent_id WHERE p.kind = $1 "
        "GROUP BY d.parent_id",
        SHARD_KIND,
    )
    assert all(r["n"] <= 500 for r in per_shard)


async def test_ac4_one_data_job_per_symbol_and_epoch(data_stage_pg):
    pool = data_stage_pg
    await _snapshot(pool, [("u1", "MSFT", False), ("u2", "MSFT", False)])
    await _through_the_worker(pool)
    assert [(r["subject"], r["epoch"]) for r in await _jobs(pool, SYMBOL_KIND)] == [("MSFT", EPOCH)]
    # the same shard runs again (a takeover): it parks on the same key, no second row
    await pool.execute(
        "UPDATE analysis.pipeline_jobs SET state = 'ready', wait_round = 0, finished_at = NULL "
        "WHERE kind = $1",
        SHARD_KIND,
    )
    await _through_the_worker(pool)
    assert len(await _jobs(pool, SYMBOL_KIND)) == 1
    state = await pool.fetchval(
        "SELECT state FROM analysis.pipeline_jobs WHERE kind = $1", SHARD_KIND
    )
    assert state == "waiting"  # it ran again and re-parked on the existing child


async def test_ac30_a_system_only_symbol_gets_a_data_job(data_stage_pg):
    pool = data_stage_pg
    await _snapshot(pool, [("system", "NVDA", False)])
    await _through_the_worker(pool)
    assert [r["subject"] for r in await _jobs(pool, SYMBOL_KIND)] == ["NVDA"]


async def test_ac67_a_benchmark_only_symbol_gets_a_watchlist_data_job(data_stage_pg):
    pool = data_stage_pg
    await _snapshot(pool, [("benchmark", "SPY", False)])
    await _through_the_worker(pool)
    assert [(r["subject"], r["lane"]) for r in await _jobs(pool, SYMBOL_KIND)] == [("SPY", 10)]


async def test_shard_1_holds_symbols_501_to_1000_in_symbol_order(data_stage_pg):
    pool = data_stage_pg
    symbols = _symbols(1200)
    await _snapshot(pool, [("u1", s, False) for s in reversed(symbols)])
    out, _ = await _shard(pool, "1")
    assert [c.subject for c in out.children] == symbols[500:1000]


async def test_a_covered_symbol_is_skipped_and_a_filtered_empty_shard_succeeds(
    data_stage_pg, caplog
):
    pool = data_stage_pg
    await _snapshot(pool, [("u1", "AAPL", False), ("u1", "MSFT", False)])
    await pool.execute(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "fail_reason, fundamentals_state) VALUES ('AAPL', $1, 'r', 1, 'fetch_failed', 'rpc', "
        "'fresh')",
        S,
    )
    out, _ = await _shard(pool)
    assert [c.subject for c in out.children] == ["MSFT"]
    await pool.execute(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "fail_reason, fundamentals_state) VALUES ('MSFT', $1, 'r', 1, 'fetch_failed', 'rpc', "
        "'fresh')",
        S,
    )
    with caplog.at_level(logging.WARNING, logger="app.jobs.data_stage"):
        out, _ = await _shard(pool)
    assert out == Succeeded()
    assert not [r for r in caplog.records if r.levelno >= logging.WARNING]


async def test_an_unfiltered_empty_slice_succeeds_with_one_warn(data_stage_pg, caplog):
    pool = data_stage_pg
    await _snapshot(pool, [("u1", "AAPL", False)])
    with caplog.at_level(logging.WARNING, logger="app.jobs.data_stage"):
        out, _ = await _shard(pool, "3")
    assert out == Succeeded()
    assert len([r for r in caplog.records if r.levelno == logging.WARNING]) == 1


@pytest.mark.parametrize(
    ("subject", "epoch"), [("x", EPOCH), ("-1", EPOCH), ("0", "2026-11-27"), ("0", "2026-11-27#9")]
)
async def test_a_bad_subject_or_epoch_is_permanent(data_stage_pg, subject, epoch):
    with pytest.raises(PermanentJobError):
        await _shard(data_stage_pg, subject, epoch=epoch)


async def test_a_woken_shard_job_succeeds_without_a_read(data_stage_pg):
    out, job = await _shard(data_stage_pg, wait_round=1)
    assert out == Succeeded()
    assert job.blocks == []
