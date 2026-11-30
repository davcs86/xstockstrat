"""Feature 369 closing job (design.md § 2 "Closing job", "The post-done writer rule")."""

import asyncio
from datetime import date, timedelta

import pytest

from app.engine.job_graph import JobGraphSettings, PermanentJobError, Succeeded, classify
from app.handlers.servicer import _definition_fingerprint
from app.jobs import evaluation
from app.jobs.evaluation import CLOSE_KIND, make_close_handler
from tests import test_telemetry
from tests.conftest import StageJob, seed_result, seed_session, seed_strategy, snapshot_watcher
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg
metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
EPOCH = "2026-11-27#1"
RUN_ID = "evaluation_close:2026-11-27#1"
DEFINITION = {"components": [{"ref_name": "a", "indicator": "SMA"}], "entry_rule": "{}"}


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


def _job(pool, epoch=EPOCH):
    return StageJob(pool, kind=CLOSE_KIND, subject="global", epoch=epoch, run_id=RUN_ID)


async def _close(pool, *, settings=None, job=None):
    job = job or _job(pool)
    return await make_close_handler(settings or _settings())(job), job


async def _keys(pool):
    rows = await pool.fetch(
        "SELECT user_id, strategy_id, symbol FROM analysis.strategy_eval_results "
        "WHERE bar_date = $1",
        S,
    )
    return {(r["user_id"], r["strategy_id"], r["symbol"]) for r in rows}


async def _closed_at(pool):
    return await pool.fetchval(
        "SELECT closed_at FROM analysis.evaluation_runs WHERE session_date = $1", S
    )


async def _done_at(pool):
    return await pool.fetchval(
        "SELECT done_at FROM analysis.evaluation_runs WHERE session_date = $1", S
    )


async def test_ac39_an_unrun_pair_gets_a_deferred_unrun_row_and_the_run_closes(
    evaluation_pg, metric_reader
):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False)],
        bars=["AAPL"],
        eval_done_age_s=60,
    )
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    result, _ = await _close(evaluation_pg)
    assert result == Succeeded()
    rows = await evaluation_pg.fetch("SELECT * FROM analysis.strategy_eval_results")
    assert len(rows) == 1
    row = rows[0]
    fp = _definition_fingerprint(DEFINITION)
    assert (row["user_id"], row["strategy_id"], row["symbol"], row["bar_date"]) == (
        "u1",
        "S1",
        "AAPL",
        S,
    )
    assert (row["failure"], row["defer_reason"]) == ("deferred", "unrun")
    assert row["fingerprint"] == row["def_fingerprint"] == fp
    assert row["run_id"] == RUN_ID
    assert row["decision"] is None and row["computed_at"] is not None
    assert await _closed_at(evaluation_pg) is not None
    assert metric_sum(metric_reader, "analysis.evaluation.strategies", outcome="unrun") == 1


async def test_ac40_a_closed_run_writes_nothing(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False)],
        bars=["AAPL"],
        eval_done_age_s=60,
        eval_closed=True,
    )
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    before = await _closed_at(evaluation_pg)
    result, _ = await _close(evaluation_pg)
    assert result == Succeeded()
    assert await _keys(evaluation_pg) == set()
    assert await _closed_at(evaluation_pg) == before


async def test_ac2_ac63_only_eligible_candidates_get_a_row(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1", "u2", "u3"],
        snapshotted=["u1", "u2"],
        universe=[
            ("u1", "AAPL", False),
            ("u1", "ZZZZ", False),
            ("system", "SPY", False),
            ("benchmark", "QQQ", False),
            ("u3", "MSFT", False),
        ],
        bars=["AAPL", "SPY", "QQQ", "MSFT"],
        eval_done_age_s=60,
    )
    done_at = await _done_at(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    await seed_strategy(evaluation_pg, "u1", "S2", DEFINITION, active=False)
    await seed_strategy(
        evaluation_pg, "u1", "S3", DEFINITION, created_at=done_at + timedelta(seconds=1)
    )
    await seed_strategy(evaluation_pg, "u1", "S4", DEFINITION, created_at=done_at)
    await seed_strategy(evaluation_pg, "u2", "S5", DEFINITION)
    await seed_strategy(evaluation_pg, "u3", "S6", DEFINITION)
    await _close(evaluation_pg)
    assert await _keys(evaluation_pg) == {
        ("u1", "S1", "AAPL"),
        ("u1", "S1", "SPY"),
        ("u1", "S4", "AAPL"),
        ("u1", "S4", "SPY"),
        ("u2", "S5", "SPY"),
    }


async def test_a_pair_with_a_row_under_another_fingerprint_gets_no_second_row(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False), ("u1", "MSFT", False)],
        bars=["AAPL", "MSFT"],
        eval_done_age_s=60,
    )
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", S, fingerprint="old", def_fingerprint="old"
    )
    await _close(evaluation_pg)
    rows = await evaluation_pg.fetch(
        "SELECT symbol, fingerprint FROM analysis.strategy_eval_results ORDER BY symbol"
    )
    assert [(r["symbol"], r["fingerprint"]) for r in rows] == [
        ("AAPL", "old"),
        ("MSFT", _definition_fingerprint(DEFINITION)),
    ]


async def test_no_outbox_row_is_written(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False)],
        bars=["AAPL"],
        eval_done_age_s=60,
    )
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    await _close(evaluation_pg)
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.strategy_eval_outbox") == 0


async def _seed_many(pool, *, strategies=12, symbols=1000):
    names = [f"S{i:04d}" for i in range(symbols)]
    await seed_session(
        pool,
        S,
        users=["u1"],
        universe=[("u1", n, False) for n in names],
        bars=names,
        eval_done_age_s=60,
    )
    for k in range(strategies):
        await seed_strategy(pool, "u1", f"T{k:02d}", DEFINITION)
    return strategies * symbols


class _Observed(StageJob):
    """Records ``closed_at`` after each block."""

    def __init__(self, pool, **kw):
        super().__init__(pool, kind=CLOSE_KIND, subject="global", epoch=EPOCH, run_id=RUN_ID, **kw)
        self.closed: list = []

    async def after_block(self):
        self.closed.append(await _closed_at(self.pool))


async def test_12000_candidates_close_in_three_blocks_and_the_last_sets_closed_at(evaluation_pg):
    total = await _seed_many(evaluation_pg)
    job = _Observed(evaluation_pg)
    result, _ = await _close(evaluation_pg, job=job)
    assert result == Succeeded()
    assert len(job.blocks) == 3
    assert [c is not None for c in job.closed] == [False, False, True]
    assert len(await _keys(evaluation_pg)) == total


async def test_a_run_not_done_writes_nothing(evaluation_pg):
    await seed_session(
        evaluation_pg, S, users=["u1"], universe=[("u1", "AAPL", False)], bars=["AAPL"]
    )
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    result, _ = await _close(evaluation_pg)
    assert result == Succeeded()
    assert await _keys(evaluation_pg) == set()
    assert await _closed_at(evaluation_pg) is None


async def test_the_switch_off_writes_nothing(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False)],
        bars=["AAPL"],
        eval_done_age_s=60,
    )
    await seed_strategy(evaluation_pg, "u1", "S1", DEFINITION)
    result, job = await _close(evaluation_pg, settings=_settings(enabled=False))
    assert result == Succeeded()
    assert job.blocks == []
    assert await _keys(evaluation_pg) == set()
    assert await _closed_at(evaluation_pg) is None


async def test_the_self_stop_raises_transient_and_the_next_attempt_resumes(
    evaluation_pg, monkeypatch
):
    total = await _seed_many(evaluation_pg)

    class _StopAfterFirst(_Observed):
        async def after_block(self):
            await super().after_block()
            monkeypatch.setattr(evaluation, "CLOSE_SELF_STOP_S", 0)

    with pytest.raises(Exception) as caught:
        await _close(evaluation_pg, job=_StopAfterFirst(evaluation_pg))
    assert classify(caught.value) == "transient"
    assert 0 < len(await _keys(evaluation_pg)) < total
    assert await _closed_at(evaluation_pg) is None
    monkeypatch.setattr(evaluation, "CLOSE_SELF_STOP_S", 300)
    result, _ = await _close(evaluation_pg)
    assert result == Succeeded()
    assert len(await _keys(evaluation_pg)) == total
    assert await _closed_at(evaluation_pg) is not None


async def test_two_concurrent_closing_attempts_write_each_candidate_once(evaluation_pg):
    total = await _seed_many(evaluation_pg, strategies=4)
    results = await asyncio.gather(_close(evaluation_pg), _close(evaluation_pg))
    assert [r for r, _ in results] == [Succeeded(), Succeeded()]
    count = await evaluation_pg.fetchval(
        "SELECT count(*) FROM analysis.strategy_eval_results WHERE bar_date = $1", S
    )
    assert count == total == len(await _keys(evaluation_pg))
    assert await _closed_at(evaluation_pg) is not None


@pytest.mark.parametrize("epoch", ["2026-11-27", "2026-11-27#4"])
async def test_a_malformed_epoch_is_permanent(evaluation_pg, epoch):
    with pytest.raises(PermanentJobError):
        await _close(evaluation_pg, job=_job(evaluation_pg, epoch))
