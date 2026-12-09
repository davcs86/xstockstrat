"""Feature 369 symbol job (design.md § 3 steps 0-4, §§ 4-5): reads, write blocks and outbox."""

import asyncio
import contextlib
import json
from datetime import UTC, date, datetime

import grpc
import pytest
from gen.indicators.v1 import indicators_pb2

from app.engine.job_graph import JobGraphSettings, Succeeded
from app.handlers.servicer import _row_to_strategy_definition
from app.identity import SYSTEM_READ_META
from app.jobs.evaluation import SYMBOL_KIND
from app.jobs.evaluation_inputs import IDENTITY_KEY
from app.jobs.evaluation_strategy import StrategyOutcome
from app.jobs.evaluation_symbol import _column, make_symbol_handler
from tests import test_telemetry
from tests.conftest import (
    StageJob,
    aio_rpc_error,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
    eval_strategy_row,
    seed_result,
    seed_session,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_legacy_readiness_port import _port
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg
metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
EPOCH = "2026-11-27#1"
SMA = {
    "ref_name": "a",
    "kind": "COMPONENT_KIND_BUILTIN_INDICATOR",
    "indicator": "SMA",
    "params": {"period": 1.0},
}
FORMULA = {"ref_name": "f", "kind": "COMPONENT_KIND_CUSTOM_FORMULA", "formula_id": "F1"}


def _definition(entry=None, exit_=None, components=(SMA,)):
    d = {
        "components": list(components),
        "entry_rule": json.dumps(entry or {"fn": ">", "lhs": "a", "rhs": 100}),
    }
    if exit_:
        d["exit_rule"] = json.dumps(exit_)
    return d


def _identity(request):
    return indicators_pb2.ComputeIndicatorResponse(
        result=[indicators_pb2.IndicatorPoint(value=v) for v in request.values]
    )


def _entering_bars(symbol_end=S, n=6):
    """Closes below 100 except the last."""
    return daily_bars(symbol_end, n, closes=[90.0 + i for i in range(n - 1)] + [104.0])


def _drop(bars, *days):
    return [b for b in bars if b.time.ToDatetime(tzinfo=UTC).date() not in days]


def _handler(md=None, stub=None, **cfg):
    settings = JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": True}))
    return make_symbol_handler(
        settings,
        marketdata=md or eval_marketdata_stub(bars={"AAPL": _entering_bars()}),
        indicators=stub or eval_indicators_stub(compute=_identity),
        cfg=snapshot_watcher(**cfg),
    )


async def _run(pool, handler, symbol="AAPL", *, epoch=EPOCH, job_cls=StageJob, **kw):
    job = job_cls(
        pool, kind=SYMBOL_KIND, subject=symbol, epoch=epoch, run_id=f"evaluation:{epoch}", **kw
    )
    return await handler(job), job


async def _results(pool, **where):
    clause = " AND ".join(f"{k} = ${i}" for i, k in enumerate(where, start=1)) or "true"
    return await pool.fetch(
        f"SELECT * FROM analysis.strategy_eval_results WHERE {clause} "
        "ORDER BY user_id, strategy_id",
        *where.values(),
    )


async def _outbox(pool):
    return await pool.fetch(
        "SELECT * FROM analysis.strategy_eval_outbox ORDER BY user_id, strategy_id"
    )


async def _marker(pool, symbol="AAPL"):
    return await pool.fetchrow(
        "SELECT * FROM analysis.evaluation_symbols WHERE session_date = $1 AND symbol = $2",
        S,
        symbol,
    )


async def _session(pool, users=("u1",), symbol="AAPL", **kw):
    await seed_session(
        pool,
        S,
        users=list(users),
        universe=[(u, symbol, False) for u in users],
        bars=[symbol],
        **kw,
    )


async def test_ac4_every_active_strategy_gets_a_row_and_the_marker_completes(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(), live_enabled=True)
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    await seed_strategy(evaluation_pg, "u1", "S3", _definition(), active=False)
    result, _ = await _run(evaluation_pg, _handler())
    assert result == Succeeded()
    rows = await _results(evaluation_pg, symbol="AAPL", bar_date=S)
    assert [r["strategy_id"] for r in rows] == ["S1", "S2"]
    assert all(r["decision"] == "entry" for r in rows)
    assert (await _marker(evaluation_pg))["complete"] is True


def _json(value):
    return json.loads(value) if isinstance(value, str) else value


async def test_ac4_ac11_both_paths_read_the_session_bar_and_hash_it_alike(evaluation_pg):
    day = date(2026, 12, 3)
    px = dict(SMA, ref_name="px")
    rule = {"fn": "<", "lhs": "px", "rhs": 50}
    bars = daily_bars(day, 2, closes=[47.17, 47.49])
    await seed_session(
        evaluation_pg, day, users=["u1"], universe=[("u1", "BAC", False)], bars=["BAC"]
    )
    await seed_strategy(
        evaluation_pg, "u1", "dip_buyer_vol_stop", _definition(entry=rule, components=(px,))
    )
    handler = _handler(md=eval_marketdata_stub(bars={"BAC": bars}))
    result, _ = await _run(evaluation_pg, handler, "BAC", epoch="2026-12-03#1")
    assert result == Succeeded()

    (row,) = await _results(evaluation_pg, symbol="BAC", bar_date=day)
    stored = _json(row["entry_readiness"])
    assert stored["conditions"][0]["lhs_value"] == 47.49
    golden = {
        "P": {
            "digest": "02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0",
            "last_epoch": 1796274000,
            "last_close": 47.49,
        }
    }
    assert stored[IDENTITY_KEY] == golden

    run = await evaluation_pg.fetchrow(
        "SELECT day_start, day_end FROM analysis.data_stage_runs WHERE session_date = $1", day
    )
    port, _ = _port({"BAC": bars})
    definition = _row_to_strategy_definition(
        eval_strategy_row("dip_buyer_vol_stop", "u1", components=[px], entry_rule=rule)
    )
    legacy = await port.compute(
        "u1",
        definition,
        "BAC",
        "entry",
        fingerprint="fp",
        strategy_id="dip_buyer_vol_stop",
        day_start=run["day_start"],
        day_end=run["day_end"],
        trace="t",
    )
    assert legacy["conditions"][0]["lhs_value"] == 47.49
    assert legacy[IDENTITY_KEY] == stored[IDENTITY_KEY]


async def test_a_failed_or_empty_trace_stores_no_identity(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(components=(SMA, FORMULA)))
    stub = eval_indicators_stub(
        compute=_identity, formulas={"F1": aio_rpc_error(grpc.StatusCode.PERMISSION_DENIED)}
    )
    result, _ = await _run(evaluation_pg, _handler(stub=stub))
    assert result == Succeeded()
    (row,) = await _results(evaluation_pg)
    assert row["failure"] == "formula_unreadable"
    assert IDENTITY_KEY not in _json(row["entry_readiness"])
    assert IDENTITY_KEY not in _json(row["exit_readiness"])

    empty = StrategyOutcome(
        user_id="u1",
        strategy_id="S1",
        fingerprint="f",
        def_fingerprint="f",
        outcome="ok",
        entry_readiness={},
        input_identity={"P": {"digest": "d", "last_epoch": 1, "last_close": 1.0}},
    )
    assert _column(empty, "entry_readiness") == "{}"


async def test_ac27_the_bars_are_read_once_for_all_users(evaluation_pg):
    await _session(evaluation_pg, users=("u1", "u2"))
    for sid in ("A", "B", "C"):
        await seed_strategy(evaluation_pg, "u1", sid, _definition())
    for sid in ("D", "E"):
        await seed_strategy(evaluation_pg, "u2", sid, _definition())
    md = eval_marketdata_stub(bars={"AAPL": _entering_bars()})
    await _run(evaluation_pg, _handler(md))
    (call,) = md.of("GetBars")
    assert call[1].stored_only is True
    assert len(await _results(evaluation_pg)) == 5


async def test_ac62_a_system_listed_symbol_is_evaluated_for_every_snapshotted_user(evaluation_pg):
    await seed_session(
        evaluation_pg,
        S,
        users=["u1", "u2", "u3"],
        snapshotted=["u1", "u2"],
        universe=[("system", "QQQ", False)],
        bars=["QQQ"],
    )
    for user in ("u1", "u2", "u3"):
        await seed_strategy(evaluation_pg, user, "S1", _definition())
    md = eval_marketdata_stub(bars={"QQQ": _entering_bars()})
    await _run(evaluation_pg, _handler(md), "QQQ")
    rows = await _results(evaluation_pg, symbol="QQQ")
    assert [r["user_id"] for r in rows] == ["u1", "u2"]  # @AC-63: u3 is not snapshotted


async def test_ac5_ac47_a_failing_strategy_does_not_stop_the_others(evaluation_pg):
    await _session(evaluation_pg, users=("u1", "u2"))
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(components=(SMA, FORMULA)))
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    await seed_strategy(evaluation_pg, "u2", "S3", _definition())
    stub = eval_indicators_stub(
        compute=_identity, formulas={"F1": aio_rpc_error(grpc.StatusCode.PERMISSION_DENIED)}
    )
    result, _ = await _run(evaluation_pg, _handler(stub=stub))
    assert result == Succeeded()
    rows = {r["strategy_id"]: r for r in await _results(evaluation_pg)}
    assert rows["S1"]["failure"] == "formula_unreadable" and rows["S1"]["decision"] is None
    assert rows["S2"]["decision"] == "entry" and rows["S3"]["decision"] == "entry"


async def test_ac47_a_defect_is_stored_and_the_job_succeeds(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())

    def _boom(request):
        raise KeyError("x")

    result, _ = await _run(evaluation_pg, _handler(stub=eval_indicators_stub(compute=_boom)))
    assert result == Succeeded()
    (row,) = await _results(evaluation_pg)
    assert row["failure"] == "evaluation_failed" and row["decision"] is None


async def test_ac11_an_entry_writes_one_pending_outbox_row(evaluation_pg, metric_reader):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", date(2026, 11, 25), in_position=False)
    await _run(evaluation_pg, _handler())
    (row,) = await _results(evaluation_pg, bar_date=S)
    (out,) = await _outbox(evaluation_pg)
    assert (out["user_id"], out["strategy_id"], out["symbol"], out["bar_date"], out["kind"]) == (
        "u1",
        "S1",
        "AAPL",
        S,
        "entry",
    )
    assert out["state"] == "pending"
    assert (out["fingerprint"], out["bar_time"], out["conviction"]) == (
        row["fingerprint"],
        row["bar_time"],
        row["conviction"],
    )
    assert metric_sum(metric_reader, "analysis.evaluation.outbox", state="pending") == 1
    assert metric_sum(metric_reader, "analysis.evaluation.symbols", outcome="complete") == 1


async def test_ac13_ac28_a_neither_decision_writes_no_outbox_row(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(entry={"fn": ">", "lhs": "a", "rhs": 500})
    )
    await _run(evaluation_pg, _handler())
    (row,) = await _results(evaluation_pg)
    assert row["decision"] == "neither"
    assert await _outbox(evaluation_pg) == []


async def test_ac8_a_restarted_handler_chains_from_the_stored_row(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(entry={"fn": ">", "lhs": "a", "rhs": 500})
    )
    entry = datetime(2026, 11, 20, 5, tzinfo=UTC)
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", date(2026, 11, 25), in_position=True, entry_at=entry
    )
    md = eval_marketdata_stub(bars={"AAPL": _drop(_entering_bars(n=8), date(2026, 11, 26))})
    await _run(evaluation_pg, _handler(md))
    (row,) = await _results(evaluation_pg, bar_date=S)
    assert (row["in_position"], row["entry_at"], row["state_source"]) == (True, entry, "chained")
    assert len(md.of("GetBars")) == 1


async def test_ac9_the_cooldown_table_is_never_written(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await evaluation_pg.execute(
        "INSERT INTO analysis.strategy_cooldowns (user_id, strategy_id, symbol, last_exit_at) "
        "VALUES ('u1', 'S1', 'AAPL', '2026-10-01T00:00:00Z')"
    )
    before = await evaluation_pg.fetch("SELECT * FROM analysis.strategy_cooldowns")
    await _run(evaluation_pg, _handler())
    assert (await _results(evaluation_pg))[0]["decision"] == "entry"
    assert await evaluation_pg.fetch("SELECT * FROM analysis.strategy_cooldowns") == before


async def test_ac6_a_rerun_changes_nothing(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    await _run(evaluation_pg, _handler())
    cols = ("strategy_id", "decision", "in_position", "entry_at", "fingerprint", "computed_at")
    first = [tuple(r[c] for c in cols) for r in await _results(evaluation_pg)]
    await _run(evaluation_pg, _handler())
    assert [tuple(r[c] for c in cols) for r in await _results(evaluation_pg)] == first
    assert len(first) == 2


async def test_ac12_a_retry_after_a_lost_lease_writes_one_outbox_row(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await _run(evaluation_pg, _handler())
    await _run(evaluation_pg, _handler(), attempts=2)
    assert len(await _outbox(evaluation_pg)) == 1


class _FailOnBlock(StageJob):
    """A job whose ``fail_on``-th ``db()`` block raises before it opens."""

    fail_on = 0

    @contextlib.asynccontextmanager
    async def db(self, budget):
        if len(self.blocks) + 1 == self.fail_on:
            self.blocks.append(budget)
            raise RuntimeError("lease lost")
        async with super().db(budget) as tx:
            yield tx


async def test_ac50_a_retry_keeps_the_committed_user_and_writes_the_next(evaluation_pg):
    await _session(evaluation_pg, users=("u1", "u2"))
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_strategy(evaluation_pg, "u2", "S2", _definition())

    class _Job(_FailOnBlock):
        fail_on = 3  # read, u1's write, then u2's write

    with pytest.raises(RuntimeError):
        await _run(evaluation_pg, _handler(), job_cls=_Job)
    (u1,) = await _results(evaluation_pg)
    assert u1["user_id"] == "u1"
    result, _ = await _run(evaluation_pg, _handler(), attempts=2)
    assert result == Succeeded()
    rows = await _results(evaluation_pg)
    assert [r["user_id"] for r in rows] == ["u1", "u2"]
    assert rows[0]["computed_at"] == u1["computed_at"]


class _ConnProxy:
    def __init__(self, tx, on_sql):
        self._tx = tx
        self._on_sql = on_sql

    def __getattr__(self, name):
        attr = getattr(self._tx, name)

        async def call(sql, *args, **kw):
            await self._on_sql(sql)
            return await attr(sql, *args, **kw)

        return call


class _OutboxFails(StageJob):
    @contextlib.asynccontextmanager
    async def db(self, budget):
        async def _check(sql):
            if "strategy_eval_outbox" in sql:
                raise RuntimeError("outbox write failed")

        async with super().db(budget) as tx:
            yield _ConnProxy(tx, _check)


async def test_ac30_a_failed_block_writes_neither_result_nor_outbox(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    with pytest.raises(RuntimeError):
        await _run(evaluation_pg, _handler(), job_cls=_OutboxFails)
    assert await _results(evaluation_pg) == []
    assert await _outbox(evaluation_pg) == []


async def test_ac60_an_edited_strategy_gets_no_second_row_on_a_later_pass(evaluation_pg):
    await _session(evaluation_pg, eval_pass=2)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(entry={"fn": ">", "lhs": "a", "rhs": 1})
    )
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", S, fingerprint="old", def_fingerprint="old"
    )
    await _run(evaluation_pg, _handler(), epoch="2026-11-27#2")
    assert len(await _results(evaluation_pg, strategy_id="S1", bar_date=S)) == 1


async def test_ac61_an_existing_outbox_row_blocks_a_second_kind_for_the_bar(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await evaluation_pg.execute(
        "INSERT INTO analysis.strategy_eval_outbox (user_id, strategy_id, symbol, bar_date, kind, "
        "fingerprint, bar_time, conviction) "
        "VALUES ('u1', 'S1', 'AAPL', $1, 'exit', 'fp', now(), 0)",
        S,
    )
    await _run(evaluation_pg, _handler())
    assert (await _results(evaluation_pg))[0]["decision"] == "entry"
    assert [r["kind"] for r in await _outbox(evaluation_pg)] == ["exit"]


async def test_two_concurrent_writers_write_each_row_once(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    holding, release = asyncio.Event(), asyncio.Event()

    class _Holds(StageJob):
        @contextlib.asynccontextmanager
        async def db(self, budget):
            async def _after(sql):
                if "INSERT INTO analysis.strategy_eval_results" in sql:
                    holding.set()
                    await release.wait()

            async with super().db(budget) as tx:
                yield _ConnProxy(tx, _after)

    first = asyncio.create_task(_run(evaluation_pg, _handler(), job_cls=_Holds))
    await asyncio.wait_for(holding.wait(), 10)
    second = asyncio.create_task(_run(evaluation_pg, _handler()))
    await asyncio.sleep(0.3)
    release.set()
    (r1, _), (r2, _) = await asyncio.gather(first, second)
    assert (r1, r2) == (Succeeded(), Succeeded())
    assert len(await _results(evaluation_pg)) == 1
    assert len(await _outbox(evaluation_pg)) == 1


async def test_the_prior_is_the_latest_earlier_canonical_success(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(entry={"fn": ">", "lhs": "a", "rhs": 500})
    )
    entry = datetime(2026, 11, 20, 5, tzinfo=UTC)
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", date(2026, 11, 25), in_position=True, entry_at=entry
    )
    await seed_result(
        evaluation_pg, "u1", "S1", "AAPL", date(2026, 11, 26), failure="evaluation_failed"
    )
    await _run(evaluation_pg, _handler())
    (row,) = await _results(evaluation_pg, bar_date=S)
    assert (row["in_position"], row["entry_at"], row["state_source"]) == (True, entry, "caught_up")


async def test_the_earlier_computed_at_is_the_canonical_prior(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(entry={"fn": ">", "lhs": "a", "rhs": 500})
    )
    d = date(2026, 11, 26)
    entry = datetime(2026, 11, 20, 5, tzinfo=UTC)
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        d,
        fingerprint="b",
        in_position=True,
        entry_at=entry,
        computed_at=datetime(2026, 11, 26, 22, tzinfo=UTC),
    )
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        d,
        fingerprint="a",
        in_position=False,
        computed_at=datetime(2026, 11, 26, 23, tzinfo=UTC),
    )
    await _run(evaluation_pg, _handler())
    (row,) = await _results(evaluation_pg, bar_date=S)
    assert row["in_position"] is True and row["entry_at"] == entry


async def test_no_session_bar_writes_data_unavailable_for_every_pending_strategy(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    md = eval_marketdata_stub(bars={"AAPL": daily_bars(date(2026, 11, 25), 3)})
    stub = eval_indicators_stub(compute=_identity)
    await _run(evaluation_pg, _handler(md, stub))
    rows = await _results(evaluation_pg)
    assert [r["failure"] for r in rows] == ["data_unavailable", "data_unavailable"]
    assert (await _marker(evaluation_pg))["complete"] is True
    assert stub.calls == []


async def test_no_pending_strategy_completes_the_marker_with_no_rpc(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S)
    md = eval_marketdata_stub(bars={"AAPL": _entering_bars()})
    await _run(evaluation_pg, _handler(md))
    assert (await _marker(evaluation_pg))["complete"] is True
    assert md.calls == []


async def test_every_call_carries_the_right_identity_and_one_trace(evaluation_pg):
    await _session(evaluation_pg, users=("u1", "u2"))
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    sma2 = dict(SMA, params={"period": 2.0})  # a distinct request, so no shared memo hit
    await seed_strategy(evaluation_pg, "u2", "S2", _definition(components=(sma2,)))
    md = eval_marketdata_stub(bars={"AAPL": _entering_bars()})
    stub = eval_indicators_stub(compute=_identity)
    await _run(evaluation_pg, _handler(md, stub))
    traces = set()
    for _, _, meta in md.calls:
        assert meta[: len(SYSTEM_READ_META)] == list(SYSTEM_READ_META)
        assert len([v for k, v in meta if k == "x-trace-id"]) == 1
        traces |= {v for k, v in meta if k == "x-trace-id"}
    owners = set()
    for _, _, meta in stub.calls:
        users = [v for k, v in meta if k == "x-user-id"]
        assert len(users) == 1 and users[0] in ("u1", "u2")
        owners |= set(users)
        assert all(k != "x-internal-caller" for k, _ in meta)
        traces |= {v for k, v in meta if k == "x-trace-id"}
    assert owners == {"u1", "u2"}
    assert len(traces) == 1
