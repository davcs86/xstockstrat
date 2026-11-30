"""Feature 382 — the live loop evaluates the stored strategy definition.

Defect: docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md
"""

import json
import logging
from datetime import UTC, date, datetime
from unittest.mock import AsyncMock

import grpc
import pytest
from gen.analysis.v1 import analysis_pb2
from gen.ingest.v1 import ingest_pb2
from gen.portfolio.v1 import portfolio_pb2
from google.protobuf import json_format

from app.engine.live_loop import LiveEvaluationLoop
from app.handlers.servicer import _row_to_strategy_definition
from app.services.evaluator import StrategyEvaluator
from app.services.fundamentals_guard import Availability
from tests import test_telemetry
from tests.conftest import (
    RecordingStub,
    aio_rpc_error,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
    eval_strategy_row,
    real_live_loop,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_evaluation_end_to_end import SMA, _definition, _identity
from tests.test_evaluation_strategy import FORMULA, _formula_echo
from tests.test_live_loop_telemetry import metric_sum

metric_reader = test_telemetry.metric_reader

_ENTRY = {"fn": ">", "lhs": "a", "rhs": 100}


def _row(**overrides):
    row = eval_strategy_row("S1", "u1", components=[SMA], entry_rule=_ENTRY)
    row.update(overrides)
    return row


@pytest.mark.parametrize(
    "value",
    [json.dumps({"components": []}), "not a definition", None, [1], 3, True],
    ids=["json-text", "string", "null", "array", "number", "boolean"],
)
def test_row_to_definition_rejects_non_object(value):
    with pytest.raises(json_format.ParseError, match="u1/S1"):
        _row_to_strategy_definition(_row(definition_json=value))


def test_row_to_definition_missing_key_reads_empty():
    row = _row()
    del row["definition_json"]
    definition = _row_to_strategy_definition(row)
    assert len(definition.components) == 0
    assert (definition.strategy_id, definition.user_id) == ("S1", "u1")


def test_row_to_definition_object_parses():
    assert len(_row_to_strategy_definition(_row()).components) == 1


def _formula_definition():
    return json_format.ParseDict(
        {"components": [SMA, FORMULA], "entry_rule": json.dumps(_ENTRY)},
        analysis_pb2.StrategyDefinition(),
    )


async def _drive_indicators(evaluator):
    defn = _formula_definition()
    await evaluator.evaluate(defn, daily_bars(date(2026, 11, 27), 3, closes=[94, 95, 104]))
    await evaluator.declared_formula_warmups(defn)
    await evaluator.declared_formula_fundamentals(defn, failures={})


async def test_evaluator_sends_call_timeout_on_every_indicators_call():
    stub = eval_indicators_stub(compute=_identity, execute=_formula_echo)
    await _drive_indicators(StrategyEvaluator(stub, (), call_timeout_s=30).for_owner("u1"))
    for method in ("ComputeIndicator", "ExecuteFormula", "GetFormula"):
        mock = getattr(stub, method)
        assert mock.await_count >= 1, method
        assert all(c.kwargs.get("timeout") == 30 for c in mock.await_args_list), method


async def test_default_evaluator_sends_no_timeout():
    stub = eval_indicators_stub(compute=_identity, execute=_formula_echo)
    await _drive_indicators(StrategyEvaluator(stub, ()).for_owner("u1"))
    for method in ("ComputeIndicator", "ExecuteFormula", "GetFormula"):
        mock = getattr(stub, method)
        assert mock.await_count >= 1, method
        assert all("timeout" not in c.kwargs for c in mock.await_args_list), method


@pytest.mark.parametrize(
    ("call_timeout_s", "code", "raises"),
    [
        (30, grpc.StatusCode.DEADLINE_EXCEEDED, True),
        (None, grpc.StatusCode.DEADLINE_EXCEEDED, False),
        (30, grpc.StatusCode.UNAVAILABLE, False),
    ],
)
async def test_get_formula_deadline_reraises_only_under_call_timeout(call_timeout_s, code, raises):
    stub = eval_indicators_stub(errors={"GetFormula": aio_rpc_error(code)})
    evaluator = StrategyEvaluator(stub, (), call_timeout_s=call_timeout_s).for_owner("u1")
    failures: dict = {}
    if raises:
        with pytest.raises(grpc.aio.AioRpcError):
            await evaluator.declared_formula_fundamentals(_formula_definition(), failures=failures)
        return
    out = await evaluator.declared_formula_fundamentals(_formula_definition(), failures=failures)
    assert out == {}
    assert failures[("formula", "F1")] is Availability.UNKNOWN


S = date(2026, 11, 27)
KEY = ("u1", "S1", "AAPL")


def _text_row(sid, user, definition, *, created_at=None):
    """A live strategies row as asyncpg returns it: ``definition_json`` is JSON text."""
    return {
        "user_id": user,
        "strategy_id": sid,
        "display_name": sid,
        "active": True,
        "live_enabled": True,
        "created_at": created_at or datetime(2026, 1, 1, tzinfo=UTC),
        "definition_json": definition if isinstance(definition, str) else json.dumps(definition),
    }


def _live(rows, bars, *, watchlist=("AAPL",), ingest=None, compute=_identity):
    md = eval_marketdata_stub(bars=bars)
    indicators = eval_indicators_stub(compute=compute)
    loop = real_live_loop(
        ingest or RecordingStub(),
        indicators,
        rows,
        config_watcher=snapshot_watcher(),
        marketdata_stub=md,
    )
    loop._portfolio.ListWatchlists = AsyncMock(
        return_value=portfolio_pb2.ListWatchlistsResponse(
            watchlists=[
                portfolio_pb2.Watchlist(
                    bindings=[portfolio_pb2.WatchlistBinding(symbol=s) for s in watchlist]
                )
            ]
        )
    )
    return loop, md, indicators


def _entering_bars():
    return daily_bars(S, 2, closes=[94.0, 104.0])


async def test_ac1_text_definition_computes_and_fires_entry():
    loop, _md, indicators = _live(
        [_text_row("S1", "u1", _definition())], {"AAPL": _entering_bars()}
    )
    await loop._run_cycle()
    assert len(indicators.of("ComputeIndicator")) == 1
    assert loop._last_state[KEY] is True
    assert loop._notify.EmitAlert.await_count == 1
    assert loop._notify.EmitAlert.await_args.args[0].target_user_id == "u1"
    assert loop._ledger.AppendEvent.await_count == 1
    event = loop._ledger.AppendEvent.await_args.args[0]
    assert event.event_type == "analysis.strategy.triggered"


async def test_ac2_allowlist_minus_deny_list():
    definition = {**_definition(["AAPL", "MSFT"]), "denied_symbols": ["MSFT"]}
    bars = {"AAPL": _entering_bars(), "MSFT": _entering_bars()}
    loop, md, _ind = _live([_text_row("S1", "u1", definition)], bars, watchlist=())
    await loop._run_cycle()
    assert [r.symbol for _m, r, _meta in md.of("GetBars")] == ["AAPL"]


@pytest.mark.parametrize("stored", [json.dumps("not a definition"), "null"], ids=["string", "null"])
async def test_ac3_unreadable_row_skipped_other_evaluated(stored, caplog, metric_reader):
    rows = [
        _text_row("S1", "u1", stored, created_at=datetime(2026, 1, 1, tzinfo=UTC)),
        _text_row("S2", "u1", _definition(), created_at=datetime(2026, 1, 2, tzinfo=UTC)),
    ]
    loop, md, _ind = _live(rows, {"AAPL": _entering_bars()})
    with caplog.at_level(logging.WARNING):
        await loop._run_cycle()
    warns = [r.getMessage() for r in caplog.records if r.levelno == logging.WARNING]
    assert any("u1/S1" in m and "unreadable" in m for m in warns)
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="unreadable") == 1
    assert len(md.of("GetBars")) == 1
    assert loop._last_state[("u1", "S2", "AAPL")] is True


async def test_ac4_signal_eligible_widens_universe():
    async def _signals(req, metadata=None, **_kw):
        meta = dict(metadata or ())
        if req.scope == ingest_pb2.SIGNAL_SCOPE_OWN:
            syms = ["MSFT"] if meta.get("x-user-id") == "u1" else []
        else:
            syms = ["NVDA"]
        return ingest_pb2.QuerySignalsResponse(
            signals=[ingest_pb2.ExternalSignal(symbol=s) for s in syms]
        )

    ingest = RecordingStub()
    ingest.QuerySignals = AsyncMock(side_effect=_signals)
    definition = {**_definition(), "signal_eligible": True}
    bars = {s: _entering_bars() for s in ("AAPL", "MSFT", "NVDA")}
    loop, md, _ind = _live([_text_row("S1", "u1", definition)], bars, ingest=ingest)
    await loop._run_cycle()
    assert {r.symbol for _m, r, _meta in md.of("GetBars")} == {"AAPL", "MSFT", "NVDA"}


async def test_invalid_definition_warned_once_skipped_every_cycle(caplog, metric_reader):
    bad = {**_definition(), "entry_rule": json.dumps({"fn": ">", "lhs": "nope", "rhs": 1})}
    loop, md, _ind = _live([_text_row("S1", "u1", bad)], {"AAPL": _entering_bars()})
    with caplog.at_level(logging.WARNING):
        await loop._run_cycle()
        await loop._run_cycle()
    warns = [r.getMessage() for r in caplog.records if "u1/S1" in r.getMessage()]
    assert len(warns) == 1
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="unreadable") == 2
    assert md.of("GetBars") == []


async def test_zero_component_definition_warned_once_and_evaluated(caplog):
    empty = {"components": [], "signal_params": {"symbols": ["AAPL"]}}
    loop, md, _ind = _live([_text_row("S1", "u1", empty)], {"AAPL": _entering_bars()})
    with caplog.at_level(logging.WARNING):
        await loop._run_cycle()
        await loop._run_cycle()
    warns = [r.getMessage() for r in caplog.records if "has no components" in r.getMessage()]
    assert len(warns) == 1
    assert len(md.of("GetBars")) == 2


@pytest.mark.real_pg
async def test_real_pg_live_loop_reads_stored_definition(evaluation_pg):
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(["AAPL"]), live_enabled=True)
    indicators = eval_indicators_stub(compute=_identity)
    loop = LiveEvaluationLoop(
        config_watcher=snapshot_watcher(),
        db_pool=evaluation_pg,
        marketdata_stub=eval_marketdata_stub(bars={"AAPL": _entering_bars()}),
        ingest_stub=RecordingStub(),
        notify_stub=AsyncMock(),
        ledger_stub=AsyncMock(),
        evaluator=StrategyEvaluator(indicators, ()),
    )
    await loop._run_cycle()
    assert len(indicators.of("ComputeIndicator")) == 1
    assert loop._last_state[KEY] is True
