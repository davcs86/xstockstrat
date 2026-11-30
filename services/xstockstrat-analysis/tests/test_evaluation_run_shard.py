"""Feature 369 run and shard jobs (design.md §§ 1, 2, 3.0): the keys, U(S) and the two parents."""

from datetime import date

import pytest

from app.engine.job_graph import JobGraphSettings, Lane, PermanentJobError, Succeeded, WaitOn
from app.jobs.evaluation import (
    RUN_KIND,
    SHARD_KIND,
    SYMBOL_KIND,
    UNIVERSE_SQL,
    aux_run_id,
    close_run_id,
    eval_epoch,
    eval_run_id,
    make_run_handler,
    make_shard_handler,
    parse_eval_epoch,
    parse_session_epoch,
)
from tests.conftest import StageJob, seed_marker, seed_session, snapshot_watcher

pytestmark = pytest.mark.real_pg

S = date(2026, 11, 27)
EPOCH = "2026-11-27#1"


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


async def _run(pool, *, epoch=EPOCH, settings=None, **kw):
    job = StageJob(pool, kind=RUN_KIND, subject="global", epoch=epoch, **kw)
    return await make_run_handler(settings or _settings())(job), job


async def _shard(pool, subject="0", *, epoch=EPOCH, settings=None, **kw):
    job = StageJob(pool, kind=SHARD_KIND, subject=subject, epoch=epoch, **kw)
    return await make_shard_handler(settings or _settings())(job), job


async def _universe(pool, session=S):
    return {r["symbol"]: r["held"] for r in await pool.fetch(UNIVERSE_SQL, session)}


def test_the_key_helpers_round_trip():
    assert eval_epoch(S, 2) == "2026-11-27#2"
    assert parse_eval_epoch("2026-11-27#3") == (S, 3)
    assert parse_session_epoch("2026-11-27") == S
    assert eval_run_id(S, 1) == "evaluation:2026-11-27#1"
    assert close_run_id(S, 2) == "evaluation_close:2026-11-27#2"
    assert aux_run_id("evaluation.dispatch", S) == "evaluation_dispatch:2026-11-27"
    assert aux_run_id("evaluation.parity", S) == "evaluation_parity:2026-11-27"


@pytest.mark.parametrize(
    "epoch", ["2026-11-27", "2026-11-27#0", "2026-11-27#4", "x#1", "2026-11-27#1#2"]
)
def test_a_malformed_evaluation_epoch_is_permanent(epoch):
    with pytest.raises(PermanentJobError):
        parse_eval_epoch(epoch)


def test_a_session_epoch_with_a_pass_is_permanent():
    with pytest.raises(PermanentJobError):
        parse_session_epoch("2026-11-27#1")


async def test_the_universe_is_bar_records_listed_by_system_or_a_snapshotted_user(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1", "u2"],
        snapshotted=["u1"],
        universe=[
            ("u1", "AAPL", False),
            ("u2", "MSFT", False),
            ("system", "SPY", False),
            ("benchmark", "IWM", False),
            ("u1", "NOBAR", False),
        ],
        bars=["AAPL", "MSFT", "SPY", "IWM"],
    )
    assert set(await _universe(evaluation_pg)) == {"AAPL", "SPY"}


async def test_with_no_snapshotted_real_user_the_universe_is_empty(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        snapshotted=[],
        universe=[("system", "SPY", False), ("u1", "AAPL", True)],
        bars=["SPY", "AAPL"],
    )
    assert await _universe(evaluation_pg) == {}


async def test_ac62_a_symbol_listed_only_by_system_is_in_the_universe_not_held(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1", "u2"],
        universe=[("system", "QQQ", True), ("u1", "AAPL", False)],
        bars=["QQQ", "AAPL"],
    )
    assert (await _universe(evaluation_pg))["QQQ"] is False


async def test_ac1_the_run_parks_on_one_shard_and_the_shard_on_each_symbol(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1", "u2"],
        universe=[("u1", "AAPL", False), ("u2", "AAPL", False), ("u1", "MSFT", False)],
        bars=["AAPL", "MSFT"],
    )
    run, _ = await _run(evaluation_pg)
    assert isinstance(run, WaitOn)
    assert [(c.kind, c.subject, c.epoch, c.lane) for c in run.children] == [
        (SHARD_KIND, "0", EPOCH, Lane.HELD)
    ]
    shard, _ = await _shard(evaluation_pg)
    assert isinstance(shard, WaitOn)
    assert sorted((c.kind, c.subject, c.epoch) for c in shard.children) == [
        (SYMBOL_KIND, "AAPL", EPOCH),
        (SYMBOL_KIND, "MSFT", EPOCH),
    ]


async def test_ac2_a_snapshot_symbol_with_no_bar_record_gets_no_child(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False), ("u1", "ZZZZ", False)],
        bars=["AAPL"],
    )
    shard, _ = await _shard(evaluation_pg)
    assert [c.subject for c in shard.children] == ["AAPL"]


async def test_ac3_a_symbol_held_by_a_snapshotted_user_runs_in_the_held_lane(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1", "u2"],
        universe=[
            ("u1", "AAPL", True),
            ("u2", "AAPL", False),
            ("u1", "MSFT", False),
            ("system", "SPY", True),
        ],
        bars=["AAPL", "MSFT", "SPY"],
    )
    shard, _ = await _shard(evaluation_pg)
    lanes = {c.subject: c.lane for c in shard.children}
    assert lanes == {"AAPL": Lane.HELD, "MSFT": Lane.WATCHLIST, "SPY": Lane.WATCHLIST}


async def test_ac31_a_later_pass_shard_parks_only_on_incomplete_symbols(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", "AAPL", False), ("u1", "MSFT", False)],
        bars=["AAPL", "MSFT"],
        eval_pass=2,
    )
    await seed_marker(evaluation_pg, S, "AAPL")
    shard, _ = await _shard(evaluation_pg, epoch="2026-11-27#2")
    assert [c.subject for c in shard.children] == ["MSFT"]
    await seed_marker(evaluation_pg, S, "MSFT", pass_=2)
    shard, _ = await _shard(evaluation_pg, epoch="2026-11-27#2")
    assert shard == Succeeded()


async def test_a_large_universe_is_sliced_into_disjoint_shards(evaluation_pg):
    symbols = [f"S{i:04d}" for i in range(1200)]
    await seed_session(
        evaluation_pg,
        S,
        users=["u1"],
        universe=[("u1", s, False) for s in symbols],
        bars=symbols,
    )
    run, _ = await _run(evaluation_pg)
    assert [c.subject for c in run.children] == ["0", "1", "2"]
    seen = []
    for c in run.children:
        shard, _ = await _shard(evaluation_pg, c.subject)
        seen.append({ch.subject for ch in shard.children})
    assert [len(s) for s in seen] == [500, 500, 200]
    assert set().union(*seen) == set(symbols)
    assert sum(len(s) for s in seen) == len(symbols)


@pytest.mark.parametrize("seed", [{"eval_pass": 2}, {"eval_done_age_s": 60}])
async def test_a_superseded_pass_succeeds_with_no_child(evaluation_pg, seed):
    await seed_session(
        evaluation_pg, S, users=["u1"], universe=[("u1", "AAPL", False)], bars=["AAPL"], **seed
    )
    run, _ = await _run(evaluation_pg)
    shard, _ = await _shard(evaluation_pg)
    assert run == Succeeded()
    assert shard == Succeeded()


async def test_the_switch_off_succeeds_with_no_database_read(evaluation_pg):
    await seed_session(
        evaluation_pg, S, users=["u1"], universe=[("u1", "AAPL", False)], bars=["AAPL"]
    )
    run, run_job = await _run(evaluation_pg, settings=_settings(False))
    shard, shard_job = await _shard(evaluation_pg, settings=_settings(False))
    assert (run, shard) == (Succeeded(), Succeeded())
    assert run_job.blocks == [] and shard_job.blocks == []


async def test_an_empty_universe_succeeds(evaluation_pg):
    await seed_session(evaluation_pg, S, users=["u1"], universe=[], bars=[])
    run, _ = await _run(evaluation_pg)
    assert run == Succeeded()


async def test_a_woken_parent_succeeds_without_a_read(evaluation_pg):
    await seed_session(
        evaluation_pg, S, users=["u1"], universe=[("u1", "AAPL", False)], bars=["AAPL"]
    )
    run, run_job = await _run(evaluation_pg, wait_round=1)
    shard, shard_job = await _shard(evaluation_pg, wait_round=1)
    assert (run, shard) == (Succeeded(), Succeeded())
    assert run_job.blocks == [] and shard_job.blocks == []
