"""Feature 369 dry-run dispatcher (design.md § 5 "Dispatcher", FR-7)."""

import inspect
from datetime import UTC, date, datetime, timedelta

import pytest

from app.engine.job_graph import JobGraphSettings, PermanentJobError, Succeeded
from app.jobs import evaluation
from app.jobs.evaluation import DISPATCH_KIND, make_dispatch_handler
from tests import test_telemetry
from tests.conftest import StageJob, snapshot_watcher
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg
metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
EPOCH = "2026-11-27"


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


def _job(pool, epoch=EPOCH):
    return StageJob(
        pool, kind=DISPATCH_KIND, subject="global", epoch=epoch, run_id="evaluation_dispatch:x"
    )


async def _dispatch(pool, *, settings=None, job=None):
    job = job or _job(pool)
    return await make_dispatch_handler(settings or _settings())(job), job


async def _outbox(pool, n, *, bar_date=S, state="pending", prefix="S"):
    """``n`` (u1, ``prefix``NNNN, AAPL, ``bar_date``, entry) outbox rows; one consumer (C-13)."""
    await pool.execute(
        "INSERT INTO analysis.strategy_eval_outbox (user_id, strategy_id, symbol, bar_date, kind, "
        "fingerprint, bar_time, conviction, state, drained_at) "
        "SELECT 'u1', s, 'AAPL', $1, 'entry', 'fp1', $2, 0.5, $3, "
        "CASE WHEN $3 = 'pending' THEN NULL ELSE now() - interval '1 hour' END "
        "FROM unnest($4::text[]) s",
        bar_date,
        datetime(bar_date.year, bar_date.month, bar_date.day, 5, tzinfo=UTC),
        state,
        [f"{prefix}{i:04d}" for i in range(n)],
    )


async def _states(pool):
    rows = await pool.fetch(
        "SELECT state, count(*) AS n FROM analysis.strategy_eval_outbox GROUP BY state"
    )
    return {r["state"]: r["n"] for r in rows}


async def test_ac14_a_pending_row_is_suppressed_and_drained(evaluation_pg, metric_reader):
    await _outbox(evaluation_pg, 1)
    result, _ = await _dispatch(evaluation_pg)
    assert result == Succeeded()
    row = await evaluation_pg.fetchrow(
        "SELECT state, drained_at FROM analysis.strategy_eval_outbox "
        "WHERE user_id = 'u1' AND strategy_id = 'S0000' AND symbol = 'AAPL' "
        "AND bar_date = $1 AND kind = 'entry'",
        S,
    )
    assert row["state"] == "suppressed" and row["drained_at"] is not None
    assert metric_sum(metric_reader, "analysis.evaluation.outbox", state="suppressed") == 1


def test_ac22_the_dispatcher_holds_no_stub_and_names_no_delivery_call():
    assert set(inspect.signature(make_dispatch_handler).parameters) == {"settings", "monotonic"}
    source = inspect.getsource(make_dispatch_handler)
    for name in ("notify", "ledger", "EmitAlert", "AppendEvent"):
        assert name not in source


async def test_older_bar_dates_are_drained_and_a_suppressed_row_is_left_alone(evaluation_pg):
    await _outbox(evaluation_pg, 1, bar_date=S - timedelta(days=3), prefix="OLD")
    await _outbox(evaluation_pg, 1, state="suppressed", prefix="DONE")
    before = await evaluation_pg.fetchval(
        "SELECT drained_at FROM analysis.strategy_eval_outbox WHERE strategy_id = 'DONE0000'"
    )
    await _dispatch(evaluation_pg)
    assert await _states(evaluation_pg) == {"suppressed": 2}
    assert (
        await evaluation_pg.fetchval(
            "SELECT drained_at FROM analysis.strategy_eval_outbox WHERE strategy_id = 'DONE0000'"
        )
        == before
    )


async def test_2500_pending_rows_drain_in_three_blocks(evaluation_pg, metric_reader):
    await _outbox(evaluation_pg, 2500)
    result, job = await _dispatch(evaluation_pg)
    assert result == Succeeded()
    assert len(job.blocks) == 3
    assert await _states(evaluation_pg) == {"suppressed": 2500}
    assert metric_sum(metric_reader, "analysis.evaluation.outbox", state="suppressed") == 2500


async def test_the_self_stop_succeeds_with_rows_left_pending(evaluation_pg, monkeypatch):
    await _outbox(evaluation_pg, 2500)

    class _StopAfterFirst(StageJob):
        async def after_block(self):
            monkeypatch.setattr(evaluation, "DISPATCH_SELF_STOP_S", 0)

    job = _StopAfterFirst(
        evaluation_pg, kind=DISPATCH_KIND, subject="global", epoch=EPOCH, run_id="x"
    )
    result, _ = await _dispatch(evaluation_pg, job=job)
    assert result == Succeeded()
    assert await _states(evaluation_pg) == {"suppressed": 1000, "pending": 1500}


async def test_the_switch_off_changes_nothing(evaluation_pg):
    await _outbox(evaluation_pg, 3)
    result, job = await _dispatch(evaluation_pg, settings=_settings(enabled=False))
    assert result == Succeeded()
    assert job.blocks == []
    assert await _states(evaluation_pg) == {"pending": 3}


async def test_a_malformed_epoch_is_permanent(evaluation_pg):
    with pytest.raises(PermanentJobError):
        await _dispatch(evaluation_pg, job=_job(evaluation_pg, "2026-11-27#1"))
