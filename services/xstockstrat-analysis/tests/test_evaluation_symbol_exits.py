"""Feature 369 symbol job early exits, pass budget and deferral policy (design.md §§ 2-3)."""

import contextlib
import json
import logging
from datetime import date

import grpc
import pytest
from gen.indicators.v1 import indicators_pb2

from app.engine.job_graph import JobGraphSettings, Succeeded
from app.jobs import evaluation_symbol
from app.jobs.evaluation import SYMBOL_KIND
from app.jobs.evaluation_symbol import make_symbol_handler
from tests import test_telemetry
from tests.conftest import (
    StageJob,
    aio_rpc_error,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
    seed_session,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg
metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
SMA = {
    "ref_name": "a",
    "kind": "COMPONENT_KIND_BUILTIN_INDICATOR",
    "indicator": "SMA",
    "params": {"period": 1.0},
}
FORMULA = {"ref_name": "f", "kind": "COMPONENT_KIND_CUSTOM_FORMULA", "formula_id": "F1"}


def _definition(components=(SMA,), lhs="a"):
    return {
        "components": list(components),
        "entry_rule": json.dumps({"fn": ">", "lhs": lhs, "rhs": 100}),
    }


def _identity(request):
    return indicators_pb2.ComputeIndicatorResponse(
        result=[indicators_pb2.IndicatorPoint(value=v) for v in request.values]
    )


def _bars():
    return daily_bars(S, 6, closes=[90.0, 91.0, 92.0, 93.0, 94.0, 104.0])


class _Harness:
    def __init__(self, md=None, stub=None, enabled=True):
        self.watcher = snapshot_watcher(**{"pipeline.evaluation_enabled": enabled})
        self.md = md or eval_marketdata_stub(bars={"AAPL": _bars()})
        self.stub = stub or eval_indicators_stub(compute=_identity)
        self.handler = make_symbol_handler(
            JobGraphSettings(self.watcher),
            marketdata=self.md,
            indicators=self.stub,
            cfg=snapshot_watcher(),
        )

    def switch(self, on):
        self.watcher._snapshot.values["pipeline.evaluation_enabled"].bool_val = on

    async def run(self, pool, p=1, *, job_cls=StageJob, **kw):
        job = job_cls(
            pool,
            kind=SYMBOL_KIND,
            subject="AAPL",
            epoch=f"2026-11-27#{p}",
            run_id=f"evaluation:2026-11-27#{p}",
            **kw,
        )
        return await self.handler(job)


async def _session(pool, users=("u1",), **kw):
    await seed_session(
        pool,
        S,
        users=list(users),
        universe=[(u, "AAPL", False) for u in users],
        bars=["AAPL"],
        **kw,
    )


async def _results(pool):
    return await pool.fetch(
        "SELECT * FROM analysis.strategy_eval_results ORDER BY user_id, strategy_id"
    )


async def _marker(pool):
    return await pool.fetchrow(
        "SELECT * FROM analysis.evaluation_symbols WHERE session_date = $1 AND symbol = 'AAPL'", S
    )


async def _outbox(pool):
    return await pool.fetch("SELECT * FROM analysis.strategy_eval_outbox")


async def test_ac38_a_job_for_a_done_run_is_superseded(evaluation_pg, metric_reader, caplog):
    await _session(evaluation_pg, eval_done_age_s=60)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    h = _Harness()
    with caplog.at_level(logging.INFO):
        assert await h.run(evaluation_pg) == Succeeded()
    assert await _results(evaluation_pg) == [] and await _outbox(evaluation_pg) == []
    assert h.md.calls == [] and h.stub.calls == []
    assert any("evaluation job superseded" in r.getMessage() for r in caplog.records)
    assert metric_sum(metric_reader, "analysis.evaluation.symbols", outcome="superseded") == 1


async def test_a_job_of_an_older_pass_writes_nothing(evaluation_pg):
    await _session(evaluation_pg, eval_pass=2)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    h = _Harness()
    assert await h.run(evaluation_pg, 1) == Succeeded()
    assert await _results(evaluation_pg) == [] and h.md.calls == []


class _DoneBeforeWrite(StageJob):
    """Marks the run done just before the first write block opens."""

    @contextlib.asynccontextmanager
    async def db(self, budget):
        if len(self.blocks) == 1:
            await self.pool.execute(
                "UPDATE analysis.evaluation_runs SET done_at = now(), unevaluated = 0"
            )
        async with super().db(budget) as tx:
            yield tx


async def test_a_run_done_between_read_and_write_is_left_alone(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    assert await _Harness().run(evaluation_pg, job_cls=_DoneBeforeWrite) == Succeeded()
    assert await _results(evaluation_pg) == []
    assert await _marker(evaluation_pg) is None


async def test_ac43_the_switch_off_at_the_start_reads_nothing(evaluation_pg, metric_reader):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    h = _Harness(enabled=False)
    job_blocks = []

    class _Job(StageJob):
        @contextlib.asynccontextmanager
        async def db(self, budget):
            job_blocks.append(budget)
            async with super().db(budget) as tx:
                yield tx

    assert await h.run(evaluation_pg, job_cls=_Job) == Succeeded()
    assert job_blocks == [] and h.md.calls == [] and await _results(evaluation_pg) == []
    assert await _marker(evaluation_pg) is None
    assert metric_sum(metric_reader, "analysis.evaluation.symbols", outcome="disabled") == 1


async def test_ac43_the_switch_off_mid_job_writes_no_remaining_user(evaluation_pg):
    await _session(evaluation_pg, users=("u1", "u2"))
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    sma2 = dict(SMA, params={"period": 2.0})
    await seed_strategy(evaluation_pg, "u2", "S2", _definition(components=(sma2,)))
    holder = {}

    def _compute(request):
        if request.params["period"] == 2.0:
            holder["h"].switch(False)
        return _identity(request)

    h = _Harness(stub=eval_indicators_stub(compute=_compute))
    holder["h"] = h
    assert await h.run(evaluation_pg) == Succeeded()
    assert [r["user_id"] for r in await _results(evaluation_pg)] == ["u1"]
    assert not (await _marker(evaluation_pg))["complete"]


async def test_ac37_pass_3_over_budget_defers_every_pending_strategy(evaluation_pg, metric_reader):
    await _session(evaluation_pg, eval_pass=3, eval_pass_age_s=3660)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    h = _Harness()
    assert await h.run(evaluation_pg, 3) == Succeeded()
    assert h.md.calls == [] and h.stub.calls == []
    rows = await _results(evaluation_pg)
    assert [(r["strategy_id"], r["failure"], r["defer_reason"]) for r in rows] == [
        ("S1", "deferred", "budget"),
        ("S2", "deferred", "budget"),
    ]
    assert all(r["fingerprint"] == r["def_fingerprint"] for r in rows)
    assert (await _marker(evaluation_pg))["complete"] is True
    assert metric_sum(metric_reader, "analysis.evaluation.symbols", outcome="over_budget") == 1


async def test_pass_1_over_budget_writes_nothing(evaluation_pg):
    await _session(evaluation_pg, eval_pass_age_s=3660)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    h = _Harness()
    assert await h.run(evaluation_pg) == Succeeded()
    assert h.md.calls == [] and await _results(evaluation_pg) == []
    marker = await _marker(evaluation_pg)
    assert marker is None or marker["complete"] is False


async def test_the_job_yields_to_a_running_data_stage(evaluation_pg, metric_reader):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_session(
        evaluation_pg,
        date(2026, 11, 30),
        users=[],
        universe=[],
        bars=[],
        done=False,
        stage_pass_age_s=3600,
        eval_pass=None,
    )
    h = _Harness()
    assert await h.run(evaluation_pg) == Succeeded()
    assert h.md.calls == [] and h.stub.calls == [] and await _results(evaluation_pg) == []
    marker = await _marker(evaluation_pg)
    assert marker is None or marker["complete"] is False
    assert metric_sum(metric_reader, "analysis.evaluation.symbols", outcome="yielded") == 1


async def test_an_old_unfinished_data_stage_does_not_yield(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_session(
        evaluation_pg,
        date(2026, 11, 30),
        users=[],
        universe=[],
        bars=[],
        done=False,
        stage_pass_age_s=14400,
        eval_pass=None,
    )
    assert await _Harness().run(evaluation_pg) == Succeeded()
    assert len(await _results(evaluation_pg)) == 1


async def test_ac33_a_bars_outage_retries_once_then_leaves_the_marker_open(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    md = eval_marketdata_stub(
        errors={("GetBars", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    h = _Harness(md=md)
    with pytest.raises(RuntimeError):
        await h.run(evaluation_pg, attempts=1)
    assert await h.run(evaluation_pg, attempts=2) == Succeeded()
    assert await _results(evaluation_pg) == []
    marker = await _marker(evaluation_pg)
    assert marker is None or marker["complete"] is False


async def test_a_bars_outage_on_pass_3_defers_every_strategy_and_completes(evaluation_pg):
    await _session(evaluation_pg, eval_pass=3)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    md = eval_marketdata_stub(
        errors={("GetBars", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    assert await _Harness(md=md).run(evaluation_pg, 3) == Succeeded()
    rows = await _results(evaluation_pg)
    assert {(r["failure"], r["defer_reason"]) for r in rows} == {("deferred", "rpc")}
    assert len(rows) == 2
    assert (await _marker(evaluation_pg))["complete"] is True


def _formula_outage_harness():
    return _Harness(
        stub=eval_indicators_stub(
            compute=_identity, formulas={"F1": aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
        )
    )


async def test_ac32_a_formula_outage_defers_its_strategy_until_the_last_pass(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(components=(SMA, FORMULA), lhs="f"))
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    assert await _formula_outage_harness().run(evaluation_pg, attempts=2) == Succeeded()
    assert [r["strategy_id"] for r in await _results(evaluation_pg)] == ["S2"]
    marker = await _marker(evaluation_pg)
    assert (marker["complete"], marker["deferred"]) == (False, 1)
    await evaluation_pg.execute("UPDATE analysis.evaluation_runs SET pass = 3")
    assert await _formula_outage_harness().run(evaluation_pg, 3) == Succeeded()
    rows = {r["strategy_id"]: r for r in await _results(evaluation_pg)}
    assert (rows["S1"]["failure"], rows["S1"]["defer_reason"]) == ("deferred", "rpc")
    assert (await _marker(evaluation_pg))["complete"] is True


async def test_a_deferral_on_attempt_1_raises_after_committing(evaluation_pg):
    await _session(evaluation_pg)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(components=(SMA, FORMULA), lhs="f"))
    await seed_strategy(evaluation_pg, "u1", "S2", _definition())
    with pytest.raises(RuntimeError):
        await _formula_outage_harness().run(evaluation_pg, attempts=1)
    (committed,) = await _results(evaluation_pg)
    assert committed["strategy_id"] == "S2"
    h = _formula_outage_harness()
    assert await h.run(evaluation_pg, attempts=2) == Succeeded()
    (again,) = await _results(evaluation_pg)
    assert again["computed_at"] == committed["computed_at"]
    assert all(c[1].formula_id == "F1" for c in h.stub.of("GetFormula"))


async def test_the_work_budget_commits_finished_rows_and_defers_the_rest(
    evaluation_pg, monkeypatch
):
    monkeypatch.setattr(evaluation_symbol, "WORK_BUDGET_S", 0.2)
    await _session(evaluation_pg, users=("u1", "u2"), eval_pass=3)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    sma2 = dict(SMA, params={"period": 2.0})
    await seed_strategy(evaluation_pg, "u1", "S2", _definition(components=(sma2,)))
    sma3 = dict(SMA, params={"period": 3.0})
    await seed_strategy(evaluation_pg, "u2", "S3", _definition(components=(sma3,)))

    def _delay(method, request):
        return 0.5 if method == "ComputeIndicator" and request.params["period"] == 2.0 else 0

    stub = eval_indicators_stub(compute=_identity, delay=_delay)
    assert await _Harness(stub=stub).run(evaluation_pg, 3) == Succeeded()
    rows = {r["strategy_id"]: r for r in await _results(evaluation_pg)}
    assert rows["S1"]["failure"] is None
    assert (rows["S2"]["failure"], rows["S2"]["defer_reason"]) == ("deferred", "budget")
    assert (rows["S3"]["failure"], rows["S3"]["defer_reason"]) == ("deferred", "budget")
    assert (await _marker(evaluation_pg))["complete"] is True


async def test_every_last_pass_job_completes_the_marker(evaluation_pg):
    await _session(evaluation_pg, eval_pass=3)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition())
    assert await _Harness().run(evaluation_pg, 3) == Succeeded()
    assert (await _marker(evaluation_pg))["complete"] is True
