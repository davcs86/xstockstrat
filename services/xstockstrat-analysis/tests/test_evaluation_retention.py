"""Feature 369 retention (design.md § 8, FR-12)."""

from datetime import UTC, date, datetime, timedelta

import pytest

from app.engine.job_graph import JobGraphSettings, PermanentJobError, Succeeded
from app.jobs import evaluation
from app.jobs.evaluation import RETENTION_KIND, make_retention_handler
from tests.conftest import StageJob, seed_marker, seed_result, snapshot_watcher

pytestmark = pytest.mark.real_pg

S = date(2026, 11, 27)
EPOCH = "2026-11-27"
RECENT = [date(2026, 11, d) for d in (20, 23, 24, 25, 27)]


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


def _job(pool, epoch=EPOCH, cls=StageJob):
    return cls(pool, kind=RETENTION_KIND, subject="global", epoch=epoch, run_id="x")


async def _retain(pool, *, settings=None, job=None):
    job = job or _job(pool)
    return await make_retention_handler(settings or _settings())(job), job


def _weekdays_before(day, n):
    out = []
    while len(out) < n:
        day -= timedelta(days=1)
        if day.weekday() < 5:
            out.append(day)
    return sorted(out)


async def _dates(pool, strategy_id="S1", symbol="AAPL"):
    rows = await pool.fetch(
        "SELECT DISTINCT bar_date FROM analysis.strategy_eval_results "
        "WHERE strategy_id = $1 AND symbol = $2 ORDER BY bar_date",
        strategy_id,
        symbol,
    )
    return [r["bar_date"] for r in rows]


async def test_ac23_old_rows_go_and_transitions_and_the_last_week_stay(evaluation_pg):
    old = _weekdays_before(RECENT[0], 25)
    transitions = {old[5]: "entry", old[15]: "exit"}
    for d in old + RECENT:
        await seed_result(
            evaluation_pg, "u1", "S1", "AAPL", d, decision=transitions.get(d, "neither")
        )
    result, _ = await _retain(evaluation_pg)
    assert result == Succeeded()
    assert await _dates(evaluation_pg) == sorted([*transitions, *RECENT])
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.strategy_eval_results") == 7


async def test_ac65_the_latest_success_bar_survives_a_run_of_deferred_bars(evaluation_pg):
    success = date(2026, 11, 2)
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", success)
    day = success
    while day < S:
        day += timedelta(days=1)
        if day.weekday() < 5:
            await seed_result(
                evaluation_pg, "u1", "S1", "AAPL", day, failure="deferred", defer_reason="rpc"
            )
    await _retain(evaluation_pg)
    kept = await _dates(evaluation_pg)
    assert success in kept
    assert all(d >= RECENT[0] for d in kept if d != success)


async def test_a_departed_pair_keeps_its_latest_bar(evaluation_pg):
    await seed_result(evaluation_pg, "u1", "S2", "MSFT", S - timedelta(days=45))
    await seed_result(evaluation_pg, "u1", "S2", "MSFT", S - timedelta(days=40))
    await _retain(evaluation_pg)
    assert await _dates(evaluation_pg, "S2", "MSFT") == [S - timedelta(days=40)]


async def test_the_canonical_row_decides_whether_a_two_row_bar_is_kept(evaluation_pg):
    keep, drop = S - timedelta(days=20), S - timedelta(days=19)
    t0 = datetime(2026, 11, 1, tzinfo=UTC)
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", keep, fingerprint="a", decision="entry", computed_at=t0
    )
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        keep,
        fingerprint="b",
        decision="neither",
        computed_at=t0 + timedelta(seconds=1),
    )
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", drop, fingerprint="a", decision="neither", computed_at=t0
    )
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        drop,
        fingerprint="b",
        decision="exit",
        computed_at=t0 + timedelta(seconds=1),
    )
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S)
    await _retain(evaluation_pg)
    counts = {
        r["bar_date"]: r["n"]
        for r in await evaluation_pg.fetch(
            "SELECT bar_date, count(*) AS n FROM analysis.strategy_eval_results GROUP BY bar_date"
        )
    }
    assert counts == {keep: 2, S: 1}


async def _outbox(pool, strategy_id, *, state, drained_days=None, created_days=0):
    """One (u1, ``strategy_id``, AAPL, S, entry) outbox row; one consumer (C-13)."""
    await pool.execute(
        "INSERT INTO analysis.strategy_eval_outbox (user_id, strategy_id, symbol, bar_date, kind, "
        "fingerprint, bar_time, conviction, state, created_at, drained_at) "
        "VALUES ('u1', $1, 'AAPL', $2, 'entry', 'fp1', $3, 0.5, $4, "
        "now() - make_interval(days => $5), "
        "CASE WHEN $6::int IS NULL THEN NULL ELSE now() - make_interval(days => $6::int) END)",
        strategy_id,
        S,
        datetime(2026, 11, 27, 5, tzinfo=UTC),
        state,
        created_days,
        drained_days,
    )


async def test_suppressed_outbox_rows_drained_over_a_week_ago_are_deleted(evaluation_pg):
    await _outbox(evaluation_pg, "OLD", state="suppressed", drained_days=8)
    await _outbox(evaluation_pg, "RECENT", state="suppressed", drained_days=6)
    await _outbox(evaluation_pg, "PENDING", state="pending", created_days=60)
    await _retain(evaluation_pg)
    rows = await evaluation_pg.fetch(
        "SELECT strategy_id FROM analysis.strategy_eval_outbox ORDER BY strategy_id"
    )
    assert [r["strategy_id"] for r in rows] == ["PENDING", "RECENT"]


async def test_markers_older_than_30_days_go_and_runs_and_parity_stay(evaluation_pg):
    await seed_marker(evaluation_pg, S - timedelta(days=31), "AAPL")
    await seed_marker(evaluation_pg, S - timedelta(days=30), "AAPL")
    await seed_marker(evaluation_pg, S - timedelta(days=1), "AAPL")
    old = S - timedelta(days=200)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_runs (session_date, pass, pass_created_at) "
        "VALUES ($1, 1, now())",
        old,
    )
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_parity (session_date, report) VALUES ($1, '{}'::jsonb)",
        old,
    )
    await _retain(evaluation_pg)
    markers = await evaluation_pg.fetch(
        "SELECT session_date FROM analysis.evaluation_symbols ORDER BY session_date"
    )
    assert [r["session_date"] for r in markers] == [S - timedelta(days=30), S - timedelta(days=1)]
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.evaluation_runs") == 1
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.evaluation_parity") == 1


async def _bulk(pool, *, strategies=12, days=1001):
    """``strategies`` pairs with one success row per day for ``days`` days ending ``S`` − 8 days;
    all but each pair's latest bar are deletable."""
    await pool.execute(
        "INSERT INTO analysis.strategy_eval_results (user_id, strategy_id, symbol, bar_date, "
        "fingerprint, def_fingerprint, run_id, decision, in_position, state_source, bar_time, "
        "bar_epoch, first_bar_time, entry_readiness, exit_readiness, computed_at) "
        "SELECT 'u1', 'T' || k, 'AAPL', d::date, 'fp1', 'fp1', 'r', 'neither', false, 'replayed', "
        "d, extract(epoch FROM d)::bigint, d, '{}'::jsonb, '{}'::jsonb, now() "
        "FROM generate_series(1, $1) k, "
        "generate_series($2::timestamptz - make_interval(days => $3 - 1), $2::timestamptz, "
        "interval '1 day') d",
        strategies,
        datetime(2026, 11, 19, 5, tzinfo=UTC),
        days,
    )
    return strategies * (days - 1)


class _Counting(StageJob):
    """Records the result-row count after each block."""

    counts: list

    async def after_block(self):
        self.counts.append(
            await self.pool.fetchval("SELECT count(*) FROM analysis.strategy_eval_results")
        )


async def test_12000_deletable_rows_go_in_three_blocks(evaluation_pg):
    deletable = await _bulk(evaluation_pg)
    assert deletable == 12000
    job = _job(evaluation_pg, cls=_Counting)
    job.counts = []
    result, _ = await _retain(evaluation_pg, job=job)
    assert result == Succeeded()
    assert job.counts[:3] == [7012, 2012, 12]
    assert len(job.blocks) == 5


async def test_the_self_stop_succeeds_with_rows_left(evaluation_pg, monkeypatch):
    await _bulk(evaluation_pg)

    class _StopAfterFirst(StageJob):
        async def after_block(self):
            monkeypatch.setattr(evaluation, "RETENTION_SELF_STOP_S", 0)

    result, job = await _retain(evaluation_pg, job=_job(evaluation_pg, cls=_StopAfterFirst))
    assert result == Succeeded()
    assert len(job.blocks) == 1
    assert (
        await evaluation_pg.fetchval("SELECT count(*) FROM analysis.strategy_eval_results") == 7012
    )


async def test_the_switch_off_deletes_nothing(evaluation_pg):
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S - timedelta(days=30))
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S)
    result, job = await _retain(evaluation_pg, settings=_settings(enabled=False))
    assert result == Succeeded()
    assert job.blocks == []
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.strategy_eval_results") == 2


async def test_a_malformed_epoch_is_permanent(evaluation_pg):
    with pytest.raises(PermanentJobError):
        await _retain(evaluation_pg, job=_job(evaluation_pg, "2026-11-27#1"))
