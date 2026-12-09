"""Feature 385 stored-only legacy readiness inputs (design § 5b; AC-32, AC-40, AC-53)."""

import asyncio
from datetime import UTC, date, datetime, timedelta
from unittest.mock import MagicMock, patch

import grpc
import pytest
from gen.indicators.v1 import indicators_pb2

from app.engine import legacy_readiness_port
from app.engine.legacy_readiness_port import InputsUnknown, LegacyReadinessPort, Redraw
from app.handlers.servicer import _row_to_strategy_definition
from app.jobs.evaluation_inputs import IDENTITY_KEY, input_identity
from app.services.evaluator import StrategyEvaluator
from app.services.readiness import compute_readiness_row
from tests.conftest import (
    aio_rpc_error,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
    eval_strategy_row,
)
from tests.test_analysis_servicer import make_servicer

S = date(2026, 12, 16)
DAY_START = datetime(2026, 12, 16, 5, tzinfo=UTC)
DAY_END = datetime(2026, 12, 17, 4, 59, 59, tzinfo=UTC)
META = [("x-user-id", "u1"), ("x-trace-id", "t")]
SMA = {
    "ref_name": "a",
    "kind": "COMPONENT_KIND_BUILTIN_INDICATOR",
    "indicator": "SMA",
    "params": {"period": 1.0},
}
SPY_SMA = dict(SMA, ref_name="b", source_symbol="SPY")
FUND = {"ref_name": "pe", "kind": "COMPONENT_KIND_FUNDAMENTAL", "fundamental_metric": "pe_ratio"}
FORMULA = {"ref_name": "f", "kind": "COMPONENT_KIND_CUSTOM_FORMULA", "formula_id": "F1"}
ABOVE_100 = {"fn": ">", "lhs": "a", "rhs": 100}


def _identity(request):
    return indicators_pb2.ComputeIndicatorResponse(
        result=[indicators_pb2.IndicatorPoint(value=v) for v in request.values]
    )


def _bars(end=S):
    return daily_bars(end, 5, closes=[90.0, 92.0, 94.0, 96.0, 104.0])


def _definition(*components, **fields):
    row = eval_strategy_row("S1", "u1", components=list(components), entry_rule=ABOVE_100, **fields)
    return _row_to_strategy_definition(row)


def _port(bars, *, errors=None, fundamentals=False, formulas=None, indicator_errors=None):
    svc = make_servicer()
    svc._marketdata = eval_marketdata_stub(bars=bars, errors=errors)
    svc._indicators = eval_indicators_stub(
        compute=_identity, formulas=formulas, errors=indicator_errors
    )
    svc._cfg.get_bool = MagicMock(
        side_effect=lambda key, default=False: (
            True if key == "backtest.fundamentals.enabled" and fundamentals else default
        )
    )
    return LegacyReadinessPort(svc), svc


async def _compute(port, definition, symbol="AAPL", *, day_start=DAY_START, day_end=DAY_END):
    return await port.compute(
        "u1",
        definition,
        symbol,
        "entry",
        fingerprint="fp",
        strategy_id="S1",
        day_start=day_start,
        day_end=day_end,
        trace="t",
    )


def _without_identity(readiness):
    return {k: v for k, v in readiness.items() if k != IDENTITY_KEY}


async def _expected(svc, definition, bars, benchmark_bars=None):
    async def _fetch(_symbol, _range, _meta):
        return list(bars)

    range_msg = legacy_readiness_port.readiness_range(DAY_END)
    staged = await compute_readiness_row(
        "AAPL",
        fetch_bars=_fetch,
        bars_sem=asyncio.Semaphore(1),
        evaluator=StrategyEvaluator(svc._indicators, META, component_sem=None),
        definition=definition,
        range_msg=range_msg,
        propagation_meta=META,
        benchmark_bars=benchmark_bars,
        rule="entry",
        fingerprint="fp",
        strategy_id="S1",
        user_id="u1",
        now=DAY_END,
        valid_until=DAY_END,
        benchmark_epoch=0,
    )
    return staged["readiness_json"]


def _assert_stored_only(svc):
    calls = svc._marketdata.of("GetBars")
    assert calls
    for _name, request, metadata in calls:
        assert request.stored_only is True
        assert metadata == META


async def test_a_full_pair_matches_the_shared_compute_on_stored_bars():
    port, svc = _port({"AAPL": _bars()})
    definition = _definition(SMA)
    spy = patch.object(legacy_readiness_port, "StrategyEvaluator", wraps=StrategyEvaluator)
    with spy as evaluator:
        readiness = await _compute(port, definition)

    assert evaluator.call_args.kwargs["component_sem"] is None
    assert _without_identity(readiness) == await _expected(svc, definition, _bars())
    assert readiness["total_conditions"] == 1
    _assert_stored_only(svc)


async def test_ac40_a_missing_session_bar_redraws():
    port, svc = _port({"AAPL": _bars(S - timedelta(days=1))})
    with pytest.raises(Redraw) as raised:
        await _compute(port, _definition(SMA))
    assert raised.value.reason == "bars"
    _assert_stored_only(svc)


async def test_ac40_a_primary_bars_outage_redraws():
    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    port, _svc = _port({}, errors={("GetBars", "AAPL"): error})
    with pytest.raises(Redraw) as raised:
        await _compute(port, _definition(SMA))
    assert raised.value.reason == "bars"


async def test_ac40_a_recorded_fundamentals_failure_redraws():
    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    port, _svc = _port(
        {"AAPL": _bars()}, errors={("GetHistoricalFundamentals", "AAPL"): error}, fundamentals=True
    )
    with pytest.raises(Redraw) as raised:
        await _compute(port, _definition(SMA, FUND))
    assert raised.value.reason == "fundamentals"


async def test_ac32_a_benchmark_outage_redraws():
    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    port, _svc = _port({"AAPL": _bars()}, errors={("GetBars", "SPY"): error})
    with pytest.raises(Redraw) as raised:
        await _compute(port, _definition(SMA, SPY_SMA))
    assert raised.value.reason == "benchmark"


async def test_ac32_a_benchmark_without_the_session_bar_redraws():
    port, svc = _port({"AAPL": _bars(), "SPY": _bars(S - timedelta(days=1))})
    with pytest.raises(Redraw) as raised:
        await _compute(port, _definition(SMA, SPY_SMA))
    assert raised.value.reason == "benchmark"
    _assert_stored_only(svc)


async def test_ac53_an_empty_stored_benchmark_computes_without_it():
    port, svc = _port({"AAPL": _bars(), "SPY": []})
    definition = _definition(SMA, SPY_SMA)

    readiness = await _compute(port, definition)

    assert _without_identity(readiness) == await _expected(svc, definition, _bars())
    assert readiness[IDENTITY_KEY] == input_identity("AAPL", _bars(), {})
    assert "B:SPY" not in readiness[IDENTITY_KEY]
    _assert_stored_only(svc)


async def test_ac11_the_port_returns_the_identity_of_its_bars():
    day = date(2026, 12, 3)
    bounds = {
        "day_start": datetime(2026, 12, 3, 5, tzinfo=UTC),
        "day_end": datetime(2026, 12, 4, 4, 59, 59, tzinfo=UTC),
    }
    bac = daily_bars(day, 2, closes=[47.17, 47.49])
    port, _ = _port({"BAC": bac})
    readiness = await _compute(port, _definition(SMA), "BAC", **bounds)
    assert readiness[IDENTITY_KEY] == {
        "P": {
            "digest": "02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0",
            "last_epoch": 1796274000,
            "last_close": 47.49,
        }
    }

    port, _ = _port({"BAC": bac, "SPY": daily_bars(day, 2, closes=[600.0, 601.0])})
    readiness = await _compute(port, _definition(SMA, SPY_SMA), "BAC", **bounds)
    assert set(readiness[IDENTITY_KEY]) == {"P", "B:SPY"}


async def test_has_inputs_for_sector_overrides_and_fundamentals_formulas_only():
    overrides = {
        "sector_param_overrides": [
            {
                "component_ref": "a",
                "param_name": "period",
                "default_value": 1.0,
                "by_sector": [{"sector": "SECTOR_TECHNOLOGY", "value": 2.0}],
            }
        ]
    }
    fund_formula = indicators_pb2.FormulaDefinition(
        formula_id="F1", fundamental_inputs=[indicators_pb2.FUNDAMENTAL_METRIC_PE_RATIO]
    )
    plain, _ = _port({})
    assert await plain.has_inputs("u1", _definition(SMA), "t") is False
    assert await plain.has_inputs("u1", _definition(SMA, **overrides), "t") is True
    assert await plain.has_inputs("u1", _definition(SMA, FORMULA), "t") is False
    with_fund, svc = _port({}, formulas={"F1": fund_formula})
    assert await with_fund.has_inputs("u1", _definition(SMA, FORMULA), "t") is True
    assert svc._indicators.of("GetFormula")[0][2] == META

    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    outage, _ = _port({}, indicator_errors={"GetFormula": error})
    with pytest.raises(InputsUnknown):
        await outage.has_inputs("u1", _definition(SMA, FORMULA), "t")
