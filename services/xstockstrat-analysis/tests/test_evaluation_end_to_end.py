"""Feature 369 end to end: a real worker with the evaluation registry, the ensure and PostgreSQL."""

import inspect
import json
from datetime import date

import pytest
from gen.indicators.v1 import indicators_pb2
from gen.portfolio.v1 import portfolio_pb2

from app.engine.evaluation_ensure import EvaluationEnsure, EvaluationRuns
from app.engine.job_graph import JobGraphSettings, JobGraphWorker
from app.engine.legacy_opportunity_port import Observation
from app.jobs import build_registry
from app.jobs import evaluation as ev
from app.jobs.data_stage import FINALITY_KIND, UNIVERSE_KIND
from app.jobs.evaluation_parity import make_parity_handler
from app.jobs.evaluation_symbol import make_symbol_handler
from app.repositories.pipeline_jobs import PipelineJobsRepository
from tests.conftest import (
    RecordingStub,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
    real_live_loop,
    seed_session,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_retention_prune_job import _drain

pytestmark = pytest.mark.real_pg

S = date(2026, 11, 27)
_EVAL_KINDS = {
    ev.RUN_KIND,
    ev.SHARD_KIND,
    ev.SYMBOL_KIND,
    ev.CLOSE_KIND,
    ev.DISPATCH_KIND,
    ev.RETENTION_KIND,
    ev.PARITY_KIND,
}
SMA = {
    "ref_name": "a",
    "kind": "COMPONENT_KIND_BUILTIN_INDICATOR",
    "indicator": "SMA",
    "params": {"period": 1.0},
}


def _definition(symbols=()):
    d = {"components": [SMA], "entry_rule": json.dumps({"fn": ">", "lhs": "a", "rhs": 100})}
    if symbols:
        d["signal_params"] = {"symbols": list(symbols)}
    return d


def _identity(request):
    return indicators_pb2.ComputeIndicatorResponse(
        result=[indicators_pb2.IndicatorPoint(value=v) for v in request.values]
    )


def _entering(n=6):
    """Closes below 100 except the last, ending on S."""
    return daily_bars(S, n, closes=[90.0 + i for i in range(n - 1)] + [104.0])


def _portfolio():
    return RecordingStub({"ListWatchlists": portfolio_pb2.ListWatchlistsResponse()})


def _stubs(symbols):
    return {
        "marketdata": eval_marketdata_stub(bars={s: _entering() for s in symbols}),
        "portfolio": _portfolio(),
        "indicators": eval_indicators_stub(compute=_identity),
        "cfg": snapshot_watcher(),
    }


class _LegacyPorts:
    """Feature 385 legacy ports as production wires them: an empty legacy compute and no
    readiness inputs, so a legacy parity job enqueued by the ensure runs to completion."""

    async def compute_legacy(self, user_id, trace):
        return [], Observation(frozenset(), {}, frozenset(), frozenset(), {}, (), (), 0, 0, False)

    async def has_inputs(self, user_id, definition, trace):
        return False


class _Run:
    """The production wiring of Step 38 on a test pool, driven tick by tick."""

    def __init__(self, pool, symbols, *, enabled=True):
        self.pool = pool
        self.stubs = _stubs(symbols)
        self.settings = JobGraphSettings(
            snapshot_watcher(
                **{
                    "pipeline.worker_concurrency": 16,
                    "pipeline.max_attempts": 2,
                    "pipeline.evaluation_enabled": enabled,
                }
            )
        )
        repo = PipelineJobsRepository(pool)
        self._mono = 0.0
        self.ensure = EvaluationEnsure(
            repo, EvaluationRuns(pool, repo), self.settings, monotonic=lambda: self._mono
        )
        self.registry = build_registry(
            self.settings,
            ingest=RecordingStub(),
            legacy_opportunity=_LegacyPorts(),
            legacy_readiness=_LegacyPorts(),
            **self.stubs,
        )
        self.worker = JobGraphWorker(
            repo,
            pool,
            self.settings,
            self.registry,
            utc_today=lambda: S,
            ensures=(self.ensure.tick,),
        )

    async def step(self):
        self._mono += 61
        await self.worker.maintenance_tick()
        await self.pool.execute(
            "UPDATE analysis.pipeline_jobs SET next_attempt_at = now() "
            "WHERE state = 'ready' AND next_attempt_at > now()"
        )
        await self.worker.claim_tick()
        await _drain(self.worker)

    async def until(self, predicate, *, limit=60):
        for _ in range(limit):
            await self.step()
            if await predicate():
                return
        raise AssertionError("the evaluation did not reach the expected state")

    async def parity_written(self):
        return bool(
            await self.pool.fetchval(
                "SELECT count(*) FROM analysis.evaluation_parity WHERE session_date = $1", S
            )
        )

    async def jobs(self, kind=None):
        return await self.pool.fetch(
            "SELECT kind, subject, epoch, run_id, state FROM analysis.pipeline_jobs "
            "WHERE ($1::text IS NULL OR kind = $1) ORDER BY job_id",
            kind,
        )


async def _session(pool, symbols):
    await seed_session(
        pool,
        S,
        users=["u1"],
        universe=[("u1", s, False) for s in symbols],
        bars=list(symbols),
        eval_pass=None,
    )


def test_build_registry_registers_the_evaluation_kinds_only_with_every_stub():
    settings = JobGraphSettings(snapshot_watcher())
    stubs = {"ingest": RecordingStub(), **_stubs(["AAPL"])}
    full = build_registry(settings, **stubs)
    assert _EVAL_KINDS <= set(full.kinds())
    assert {UNIVERSE_KIND, FINALITY_KIND} <= set(full.kinds())
    assert full.child_kinds(ev.RUN_KIND) == (ev.SHARD_KIND,)
    assert full.child_kinds(ev.SHARD_KIND) == (ev.SYMBOL_KIND,)
    for missing in ("indicators", "cfg"):
        partial = build_registry(settings, **{k: v for k, v in stubs.items() if k != missing})
        assert not _EVAL_KINDS & set(partial.kinds())
        if missing == "cfg":  # feature 385 — the universe job reads the fundsignal slug from cfg
            assert UNIVERSE_KIND not in partial.kinds()
        else:
            assert {UNIVERSE_KIND, FINALITY_KIND} <= set(partial.kinds())


async def test_ac1_one_symbol_job_per_symbol_and_the_whole_path(evaluation_pg):
    await _session(evaluation_pg, ["AAPL", "MSFT"])
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(), live_enabled=True)
    run = _Run(evaluation_pg, ["AAPL", "MSFT"])
    await run.until(run.parity_written)
    symbol_jobs = await run.jobs(ev.SYMBOL_KIND)
    assert sorted(j["subject"] for j in symbol_jobs) == ["AAPL", "MSFT"]
    assert {(j["epoch"], j["run_id"]) for j in symbol_jobs} == {
        ("2026-11-27#1", "evaluation:2026-11-27#1")
    }
    for _ in range(3):
        await run.step()
    assert {j["state"] for j in await run.jobs()} == {"succeeded"}
    runs = await evaluation_pg.fetchrow(
        "SELECT done_at, closed_at FROM analysis.evaluation_runs WHERE session_date = $1", S
    )
    assert runs["done_at"] is not None and runs["closed_at"] is not None
    outbox = await evaluation_pg.fetch("SELECT state FROM analysis.strategy_eval_outbox")
    assert outbox and {r["state"] for r in outbox} == {"suppressed"}
    kinds = {j["kind"] for j in await run.jobs()}
    assert {ev.CLOSE_KIND, ev.DISPATCH_KIND, ev.RETENTION_KIND, ev.PARITY_KIND} <= kinds


async def test_ac22_transitions_reach_no_notify_or_ledger(evaluation_pg):
    symbols = [f"T{i:02d}" for i in range(12)]
    await _session(evaluation_pg, symbols)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(), live_enabled=True)
    notify, ledger = RecordingStub(), RecordingStub()
    run = _Run(evaluation_pg, symbols)
    await run.until(run.parity_written)
    transitions = await evaluation_pg.fetchval(
        "SELECT count(*) FROM analysis.strategy_eval_results WHERE decision = 'entry'"
    )
    assert transitions == 12
    assert notify.calls == [] and ledger.calls == []
    factories = (
        ev.make_run_handler,
        ev.make_shard_handler,
        make_symbol_handler,
        ev.make_close_handler,
        ev.make_dispatch_handler,
        ev.make_retention_handler,
        make_parity_handler,
    )
    for factory in factories:
        params = inspect.signature(factory).parameters
        assert not {"notify", "ledger"} & set(params), factory.__name__


async def test_ac21_the_switch_off_writes_nothing_for_the_session(evaluation_pg):
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(), live_enabled=True)
    run = _Run(evaluation_pg, ["AAPL"], enabled=False)
    for _ in range(5):
        await run.step()
    assert not [j for j in await run.jobs() if j["kind"].startswith("evaluation.")]
    for table in (
        "evaluation_runs",
        "strategy_eval_results",
        "strategy_eval_outbox",
        "evaluation_parity",
    ):
        assert await evaluation_pg.fetchval(f"SELECT count(*) FROM analysis.{table}") == 0, table


async def test_the_symbol_job_agrees_with_the_live_loop_on_final_bars(evaluation_pg):
    definition = _definition(["AAPL"])
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(evaluation_pg, "u1", "S1", definition, live_enabled=True)
    run = _Run(evaluation_pg, ["AAPL"])
    await run.until(run.parity_written)
    row = await evaluation_pg.fetchrow(
        "SELECT decision, in_position FROM analysis.strategy_eval_results "
        "WHERE user_id = 'u1' AND strategy_id = 'S1' AND symbol = 'AAPL'"
    )
    live_row = {
        "user_id": "u1",
        "strategy_id": "S1",
        "display_name": "S1",
        "active": True,
        "live_enabled": True,
        "definition_json": definition,
    }
    loop = real_live_loop(
        RecordingStub(),
        eval_indicators_stub(compute=_identity),
        [live_row],
        config_watcher=snapshot_watcher(),
        marketdata_stub=eval_marketdata_stub(bars={"AAPL": _entering()}),
    )
    await loop._run_cycle()
    key = ("u1", "S1", "AAPL")
    assert loop._last_state[key] is row["in_position"] is True
    live_decision = "entry" if key in loop._last_entry_at else "neither"
    assert live_decision == row["decision"] == "entry"
