"""Feature 382 — the live loop evaluates the stored strategy definition.

Defect: docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md
"""

import asyncio
import inspect
import json
import logging
from datetime import UTC, date, datetime, timedelta
from unittest.mock import AsyncMock, MagicMock

import grpc
import pytest
from gen.analysis.v1 import analysis_pb2
from gen.indicators.v1 import indicators_pb2
from gen.ingest.v1 import ingest_pb2
from gen.portfolio.v1 import portfolio_pb2
from google.protobuf import json_format

import app.engine.live_loop as live_loop_module
import app.main as app_main
from app.engine.job_graph import JobGraphSettings
from app.engine.live_loop import ClosedBarCutoff, LiveEvaluationLoop
from app.handlers.servicer import _row_to_strategy_definition
from app.services.evaluator import StrategyEvaluator
from app.services.fundamentals_guard import Availability
from tests import test_telemetry
from tests.conftest import (
    FakeDataStageRuns,
    RecordingStub,
    admit_all_cutoff,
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
from tests.test_live_loop import (
    _DEFAULT_BAR_DT,
    _decision,
    _make_loop,
)
from tests.test_live_loop import TestLiveLoopFundamentalsDenyEntry_feature215 as _F215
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


def _live(rows, bars, *, watchlist=("AAPL",), ingest=None, compute=_identity, cutoff=None, md=None):
    md = md or eval_marketdata_stub(bars=bars)
    indicators = eval_indicators_stub(compute=compute)
    loop = real_live_loop(
        ingest or RecordingStub(),
        indicators,
        rows,
        config_watcher=snapshot_watcher(),
        marketdata_stub=md,
        cutoff=cutoff,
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
    assert len(md.of("GetBars")) == 1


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
        cutoff=admit_all_cutoff(),
    )
    await loop._run_cycle()
    assert len(indicators.of("ComputeIndicator")) == 1
    assert loop._last_state[KEY] is True


_FORMULA_ENTRY = {"fn": ">", "lhs": "f", "rhs": 100}


def _formula_live_definition():
    return {"components": [FORMULA], "entry_rule": json.dumps(_FORMULA_ENTRY)}


def _last_close(request):
    return list(request.input_data["close"])[-1]


def _formula_loop(watchlist, closes, delay):
    bars = {sym: daily_bars(S, 2, closes=closes[sym]) for sym in watchlist}
    loop, md, indicators = _live(
        [_text_row("S1", "u1", _formula_live_definition())], bars, watchlist=watchlist
    )
    indicators = eval_indicators_stub(execute=_formula_echo, delay=delay)
    loop._evaluator = StrategyEvaluator(indicators, ())
    return loop, md, indicators


async def test_ac5_hung_pair_abandoned_cycle_continues(monkeypatch, caplog, metric_reader):
    monkeypatch.setattr(live_loop_module, "_PAIR_COMPUTE_DEADLINE_S", 0.05)
    closes = {"AAPL": [94.0, 104.0], "MSFT": [95.0, 105.0]}

    def hang_aapl(method, request):
        return 3600 if method == "ExecuteFormula" and _last_close(request) == 104.0 else 0

    loop, _md, indicators = _formula_loop(("AAPL", "MSFT"), closes, hang_aapl)
    with caplog.at_level(logging.WARNING):
        await asyncio.wait_for(loop._run_cycle(), 5)
    warns = [r.getMessage() for r in caplog.records if r.levelno == logging.WARNING]
    assert any("S1,AAPL" in m and "abandoned" in m for m in warns)
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="timeout") == 1
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="ok") == 1
    assert any(_last_close(r) == 105.0 for _m, r, _meta in indicators.of("ExecuteFormula"))


async def test_five_consecutive_timeouts_end_cycle_early(monkeypatch, caplog, metric_reader):
    monkeypatch.setattr(live_loop_module, "_PAIR_COMPUTE_DEADLINE_S", 0.02)
    symbols = ("AAA", "BBB", "CCC", "DDD", "EEE", "FFF", "GGG")
    closes = {sym: [94.0, 104.0] for sym in symbols}
    loop, md, _ind = _formula_loop(
        symbols, closes, lambda m, r: 3600 if m == "ExecuteFormula" else 0
    )
    with caplog.at_level(logging.WARNING):
        await asyncio.wait_for(loop._run_cycle(), 5)
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="timeout") == 5
    early = [r for r in caplog.records if "ending cycle early" in r.getMessage()]
    assert len(early) == 1
    assert len(md.of("GetBars")) == 5
    assert loop._cursor_key[1:] == ("S1", "EEE")


@pytest.mark.parametrize(
    ("error", "outcome"),
    [
        (
            indicators_pb2.ExecuteFormulaResponse(
                success=False, exit_reason=indicators_pb2.SANDBOX_EXIT_REASON_TIMEOUT
            ),
            "timeout",
        ),
        (RuntimeError("boom"), "error"),
        (aio_rpc_error(grpc.StatusCode.DEADLINE_EXCEEDED), "timeout"),
        (aio_rpc_error(grpc.StatusCode.UNAVAILABLE), "timeout"),
        (aio_rpc_error(grpc.StatusCode.PERMISSION_DENIED), "error"),
    ],
    ids=["sandbox-timeout", "runtime-error", "deadline", "unavailable", "refusal"],
)
async def test_compute_failure_classification(error, outcome, metric_reader):
    loop, _md, _ind = _formula_loop(("AAPL",), {"AAPL": [94.0, 104.0]}, None)
    if isinstance(error, BaseException):
        indicators = eval_indicators_stub(errors={"ExecuteFormula": error})
    else:
        indicators = eval_indicators_stub(execute=error)
    loop._evaluator = StrategyEvaluator(indicators, ())
    await loop._run_cycle()
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome=outcome) == 1


# D-16/D-29: the 215 bookkeeping and its alert belong to the apply half.
_F = _F215()


async def test_compute_cancel_keeps_215_alert_for_next_visit(monkeypatch):
    monkeypatch.setattr(live_loop_module, "_PAIR_COMPUTE_DEADLINE_S", 0.02)
    loop = _F._loop(_F._not_found)
    key = ("u1", _F._SID, "SCHD")
    hang = asyncio.Event()

    async def _evaluate(*_a, **_k):
        await hang.wait()
        return [_decision(False, False)]

    loop._evaluator.evaluate = AsyncMock(side_effect=_evaluate)
    assert await loop._eval_pair(_F._blend(), "SCHD", throttle=0) == "timeout"
    assert _F._fund_alerts(loop) == []
    assert key not in loop._fund_unavailable
    hang.set()
    await loop._eval_pair(_F._blend(), "SCHD", throttle=0)
    assert len(_F._fund_alerts(loop)) == 1


async def test_get_fundamentals_carries_deadline():
    loop = _F._loop(_F._aapl_snapshot)
    loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
    await loop._eval_pair(_F._blend(), "AAPL", throttle=0)
    assert loop._marketdata.GetFundamentals.await_args.kwargs["timeout"] == 10


async def test_215_alert_when_decisions_empty():
    loop = _F._loop(_F._not_found)
    loop._evaluator.evaluate = AsyncMock(return_value=[])
    await loop._eval_pair(_F._blend(), "SCHD", throttle=0)
    assert len(_F._fund_alerts(loop)) == 1
    assert ("u1", _F._SID, "SCHD") in loop._fund_unavailable


def _alerting_loop(repo=None):
    loop = _make_loop(cooldowns_repo=repo)
    loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
    return loop


_DEFN = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")


async def test_live_calls_carry_deadlines():
    repo = MagicMock()
    repo.upsert_entry = AsyncMock()
    loop = _alerting_loop(repo)
    await loop._eval_pair(_DEFN, "AAPL", throttle=0)
    assert loop._marketdata.GetBars.await_args.kwargs["timeout"] == 10
    assert loop._notify.EmitAlert.await_args.kwargs["timeout"] == 5
    assert loop._ledger.AppendEvent.await_args.kwargs["timeout"] == 5
    assert repo.upsert_entry.await_args.kwargs["budget_s"] == 5


async def test_emit_alert_timeout_takes_alert_failed_path(metric_reader):
    loop = _alerting_loop()
    loop._notify.EmitAlert = AsyncMock(side_effect=aio_rpc_error(grpc.StatusCode.DEADLINE_EXCEEDED))
    with pytest.raises(grpc.aio.AioRpcError):
        await loop._eval_pair(_DEFN, "AAPL", throttle=0)
    triggers = "analysis.live_loop.triggers"
    assert metric_sum(metric_reader, triggers, trigger="entry", outcome="alert_failed") == 1
    assert loop._last_state.get(("u1", "s1", "AAPL")) is not True
    loop._notify.EmitAlert = AsyncMock(return_value=MagicMock())
    await loop._eval_pair(_DEFN, "AAPL", throttle=0)
    loop._notify.EmitAlert.assert_awaited_once()


@pytest.mark.parametrize(("hydrated", "alerts"), [(_DEFAULT_BAR_DT, 0), (None, 1)])
async def test_restart_entry_not_realerted(hydrated, alerts):
    repo = MagicMock()
    other = _DEFAULT_BAR_DT - timedelta(days=90)
    repo.list_all = AsyncMock(
        return_value=[
            {
                "user_id": "u1",
                "strategy_id": "s1",
                "symbol": "AAPL",
                "last_exit_at": None,
                "last_entry_at": hydrated or other,
            }
        ]
    )
    repo.upsert_entry = AsyncMock()
    loop = _alerting_loop(repo)
    await loop.hydrate_cooldowns()
    await loop._eval_pair(_DEFN, "AAPL", throttle=0)
    assert loop._last_state[("u1", "s1", "AAPL")] is True
    assert loop._notify.EmitAlert.await_count == alerts
    assert loop._ledger.AppendEvent.await_count == alerts


def test_live_evaluator_wired_with_call_timeout():
    source = "".join(inspect.getsource(app_main.serve).split())
    assert "call_timeout_s=_LIVE_CALL_TIMEOUT_S" in source


# --- closed-bar cutoff and the once-per-session memo (Steps 11-12) ---

_NOW = datetime(2026, 11, 30, 15, tzinfo=UTC)
_DAY_START = datetime(2026, 11, 27, 5, tzinfo=UTC)
_DAY_END = datetime(2026, 11, 28, 4, 59, 59, tzinfo=UTC)
_CLOSED_AT = datetime(2026, 11, 27, 21, tzinfo=UTC)


def _ts(dt):
    from google.protobuf.timestamp_pb2 import Timestamp

    t = Timestamp()
    t.FromDatetime(dt)
    return t


def _calendar_md(bars):
    from gen.marketdata.v1 import marketdata_pb2

    md = eval_marketdata_stub(bars=bars)
    md._responses["GetLastClosedSession"] = marketdata_pb2.GetLastClosedSessionResponse(
        session_date="2026-11-27",
        closed_at=_ts(_CLOSED_AT),
        day_start=_ts(_DAY_START),
        day_end=_ts(_DAY_END),
    )
    return md


def _cutoff(md, *, done=True, cfg=None, now=_NOW):
    runs = FakeDataStageRuns(lambda: now)
    runs.seed(S, closed_at=_CLOSED_AT, done_at=now if done else None)
    return ClosedBarCutoff(md, runs, JobGraphSettings(cfg or snapshot_watcher()), now=lambda: now)


@pytest.mark.parametrize(
    ("close_26", "close_27", "run_done", "used", "in_position", "alerts"),
    [
        (95.0, 95.0, True, 95.0, False, 0),
        (95.0, 101.0, True, 101.0, True, 1),
        (95.0, 101.0, False, 95.0, False, 0),
    ],
    ids=["done-no-entry", "done-entry", "not-done"],
)
async def test_ac6_decides_on_last_closed_bar_at_369_cutoff(
    close_26, close_27, run_done, used, in_position, alerts
):
    bars = daily_bars(date(2026, 11, 30), 4, closes=[94.0, close_26, close_27, 104.0])
    md = _calendar_md({"AAPL": bars})
    loop, _md, indicators = _live(
        [_text_row("S1", "u1", _definition())],
        None,
        md=md,
        cutoff=_cutoff(md, done=run_done),
    )
    await loop._run_cycle()
    _m, request, _meta = indicators.of("ComputeIndicator")[-1]
    assert list(request.values)[-1] == used
    assert loop._last_state[KEY] is in_position
    assert loop._notify.EmitAlert.await_count == alerts


@pytest.mark.parametrize(
    ("now", "expected"),
    [
        (_CLOSED_AT + timedelta(minutes=29), _DAY_START),
        (_CLOSED_AT + timedelta(minutes=30), _DAY_END + timedelta(seconds=1)),
    ],
    ids=["before-delay", "after-delay"],
)
async def test_cutoff_with_data_stage_disabled_waits_for_the_delay(now, expected):
    cfg = snapshot_watcher(**{"pipeline.data_stage_enabled": False})
    md = _calendar_md({})
    cutoff = _cutoff(md, done=False, cfg=cfg, now=now)
    assert await cutoff.current() == expected


async def test_failed_ask_reuses_last_cutoff(metric_reader):
    md = _calendar_md({})
    cutoff = _cutoff(md)
    good = await cutoff.current()
    md._responses["GetLastClosedSession"] = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    assert await cutoff.current() == good
    calendar = metric_sum(metric_reader, "analysis.live_loop.drain_failures", source="calendar")
    assert calendar == 1


async def test_cycle_skipped_until_a_cutoff_is_obtained(caplog):
    md = _calendar_md({"AAPL": _entering_bars()})
    md._responses["GetLastClosedSession"] = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    loop, _md, _ind = _live([_text_row("S1", "u1", _definition())], None, md=md, cutoff=_cutoff(md))
    with caplog.at_level(logging.WARNING):
        await loop._run_cycle()
    assert md.of("GetBars") == []
    assert loop._cursor_key is None
    assert any("skipping cycle" in r.getMessage() for r in caplog.records)


async def test_calendar_ask_carries_system_metadata_and_deadline():
    md = _calendar_md({})
    await _cutoff(md).current()
    ((_m, _req, meta),) = md.of("GetLastClosedSession")
    headers = dict(meta)
    assert headers["x-user-id"] == "system"
    assert headers["x-internal-caller"]
    assert headers["x-trace-id"]
    assert md.GetLastClosedSession.await_args.kwargs["timeout"] == 2


def _memo_loop(rows, bars=None, cutoff=None):
    return _live(rows, {"AAPL": _entering_bars()} if bars is None else bars, cutoff=cutoff)


async def test_memo_skips_unchanged_pair(metric_reader):
    loop, md, _ind = _memo_loop([_text_row("S1", "u1", _definition())])
    await loop._run_cycle()
    await loop._run_cycle()
    assert len(md.of("GetBars")) == 1
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="ok") == 1


async def test_memo_invalidated_by_definition_edit():
    rows = [_text_row("S1", "u1", _definition())]
    loop, md, _ind = _memo_loop(rows)
    await loop._run_cycle()
    edited = {**_definition(), "entry_rule": json.dumps({"fn": ">", "lhs": "a", "rhs": 200})}
    rows[0]["definition_json"] = json.dumps(edited)
    await loop._run_cycle()
    assert len(md.of("GetBars")) == 2


async def test_memo_invalidated_by_cutoff_advance():
    bound = {"value": datetime(2026, 11, 28, tzinfo=UTC)}

    async def _current():
        return bound["value"]

    cutoff = admit_all_cutoff()
    cutoff.current = _current
    loop, md, _ind = _memo_loop([_text_row("S1", "u1", _definition())], cutoff=cutoff)
    await loop._run_cycle()
    bound["value"] = datetime(2026, 12, 1, tzinfo=UTC)
    await loop._run_cycle()
    assert len(md.of("GetBars")) == 2


async def test_no_memo_after_no_bars():
    loop, md, _ind = _memo_loop([_text_row("S1", "u1", _definition())], bars={})
    await loop._run_cycle()
    await loop._run_cycle()
    assert len(md.of("GetBars")) == 2


async def test_no_memo_after_alert_failed():
    loop, md, _ind = _memo_loop([_text_row("S1", "u1", _definition())])
    loop._notify.EmitAlert = AsyncMock(side_effect=RuntimeError("notify down"))
    await loop._run_cycle()
    loop._notify.EmitAlert = AsyncMock()
    await loop._run_cycle()
    assert len(md.of("GetBars")) == 2
    assert loop._notify.EmitAlert.await_count == 1


async def test_no_memo_while_fundamentals_unavailable():
    loop, md, _ind = _memo_loop([_text_row("S1", "u1", _definition())])
    await loop._run_cycle()
    loop._fund_unavailable.add(KEY)
    await loop._run_cycle()
    assert len(md.of("GetBars")) == 2


async def test_bars_trimmed_to_zero_count_no_bars(metric_reader):
    cutoff = admit_all_cutoff()
    cutoff.current = AsyncMock(return_value=datetime(2020, 1, 1, tzinfo=UTC))
    loop, _md, indicators = _memo_loop([_text_row("S1", "u1", _definition())], cutoff=cutoff)
    await loop._run_cycle()
    assert metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="no_bars") == 1
    assert indicators.of("ComputeIndicator") == []


def test_boot_wires_closed_bar_cutoff():
    assert "cutoff=ClosedBarCutoff(" in inspect.getsource(app_main.serve)


async def test_first_alert_is_not_throttled_near_host_boot(monkeypatch):
    # time.monotonic() counts from boot; a fresh host must still alert a pair's first transition.
    monkeypatch.setattr(live_loop_module.time, "monotonic", lambda: 1.0)
    loop, _md, _indicators = _live(
        [_text_row("S1", "u1", _definition())], {"AAPL": _entering_bars()}
    )
    await loop._run_cycle()
    assert loop._last_state[KEY] is True
    assert loop._notify.EmitAlert.await_count == 1
