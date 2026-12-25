"""Feature 369 evaluation of one strategy and the state fold (design.md § 3 step 3, § 4)."""

import asyncio
import json
import logging
from datetime import UTC, date, datetime

import grpc
import pytest
from gen.indicators.v1 import indicators_pb2
from google.protobuf.struct_pb2 import Struct

from app.jobs.evaluation_inputs import BenchmarkBars, JobIndicators, SymbolInputs, input_identity
from app.jobs.evaluation_strategy import (
    FormulaReads,
    StrategyOutcome,
    evaluate_strategy,
    fold_state,
)
from app.services.evaluator import (
    BarDecision,
    StrategyEvaluator,
    _empty_readiness,
)
from app.services.readiness import compute_readiness_row
from tests import test_telemetry
from tests.conftest import (
    aio_rpc_error,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
    eval_strategy_row,
)
from tests.test_live_loop_telemetry import metric_sum

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
DAY_START = datetime(2026, 11, 27, 5, tzinfo=UTC)
DAY_END = datetime(2026, 11, 28, 4, 59, 59, tzinfo=UTC)
META = (("x-user-id", "system"), ("x-trace-id", "t-1"))
MARKER = {**_empty_readiness("AAPL"), "formula_unreadable": True}

SMA = {
    "ref_name": "a",
    "kind": "COMPONENT_KIND_BUILTIN_INDICATOR",
    "indicator": "SMA",
    "params": {"period": 1.0},
}
FORMULA = {"ref_name": "f", "kind": "COMPONENT_KIND_CUSTOM_FORMULA", "formula_id": "F1"}
FUND = {"ref_name": "pe", "kind": "COMPONENT_KIND_FUNDAMENTAL", "fundamental_metric": "pe_ratio"}
ABOVE_100 = {"fn": ">", "lhs": "a", "rhs": 100}
BELOW_90 = {"fn": "<", "lhs": "a", "rhs": 90}


def _identity(request):
    """Builtin compute echoes the input closes (plus an optional ``shift`` param)."""
    shift = request.params.get("shift", 0.0)
    return indicators_pb2.ComputeIndicatorResponse(
        result=[indicators_pb2.IndicatorPoint(value=v + shift) for v in request.values]
    )


def _formula_echo(request):
    out = Struct()
    out.update({"value": list(request.input_data["close"])})
    return indicators_pb2.ExecuteFormulaResponse(success=True, output=out)


def _row(strategy_id="S1", *, components=(SMA,), entry=ABOVE_100, exit_=None, **fields):
    return eval_strategy_row(
        strategy_id, "u1", components=list(components), entry_rule=entry, exit_rule=exit_, **fields
    )


def _rising(n=5, end=S):
    """Rising closes of which only the last is above 100."""
    return daily_bars(end, n, closes=[90.0 + i * 2 for i in range(n - 1)] + [104.0])


async def _evaluate(
    row,
    bars,
    *,
    md=None,
    stub=None,
    prior=None,
    fundamentals_enabled=False,
    default_days=31,
    default_exit_days=0,
    symbol="AAPL",
):
    md = md or eval_marketdata_stub()
    stub = stub or eval_indicators_stub(compute=_identity, execute=_formula_echo)
    indicators = JobIndicators(stub, "trace")
    inputs = SymbolInputs(md, symbol, S, DAY_START, DAY_END, META, BenchmarkBars())
    return await evaluate_strategy(
        row,
        symbol=symbol,
        bars=bars,
        prior=prior,
        inputs=inputs,
        indicators=indicators,
        formulas=FormulaReads(indicators),
        fundamentals_enabled=fundamentals_enabled,
        default_days=default_days,
        default_exit_days=default_exit_days,
    )


async def test_a_plain_strategy_returns_a_success_outcome(metric_reader):
    bars = _rising()
    out = await _evaluate(_row(), bars)
    assert isinstance(out, StrategyOutcome)
    assert out.failure is None
    assert out.decision == "entry"
    assert out.in_position is True
    assert out.state_source == "replayed"
    assert out.bar_time == bars[-1].time.ToDatetime(tzinfo=UTC)
    assert out.bar_epoch == bars[-1].time.seconds
    assert out.first_bar_time == bars[0].time.ToDatetime(tzinfo=UTC)
    assert out.entry_readiness["total_conditions"] == 1
    assert out.exit_readiness == _empty_readiness("AAPL")
    assert out.fingerprint == out.def_fingerprint
    assert out.inputs_differ is False
    assert out.input_identity == input_identity("AAPL", bars, {})
    assert metric_sum(metric_reader, "analysis.evaluation.strategies", outcome="ok") == 1


async def test_ac10_the_decision_uses_only_the_bars_passed():
    bars = daily_bars(date(2026, 11, 25), 3, closes=[94.0, 95.0, 95.0])
    out = await _evaluate(_row(), bars)
    assert out.decision == "neither"
    assert out.bar_time.date() == date(2026, 11, 25)


async def test_ac7_a_formula_body_change_changes_the_fingerprint_not_the_definition_hash():
    row = _row(components=(SMA, FORMULA))
    v1 = eval_indicators_stub(
        compute=_identity,
        execute=_formula_echo,
        formulas={"F1": indicators_pb2.FormulaDefinition(formula_id="F1", source="return 1")},
    )
    v2 = eval_indicators_stub(
        compute=_identity,
        execute=_formula_echo,
        formulas={"F1": indicators_pb2.FormulaDefinition(formula_id="F1", source="return 2")},
    )
    a = await _evaluate(row, _rising(), stub=v1)
    b = await _evaluate(row, _rising(), stub=v2)
    assert a.def_fingerprint == b.def_fingerprint
    assert a.fingerprint != b.fingerprint
    assert a.fingerprint != a.def_fingerprint


async def test_ac36_a_not_found_formula_is_skipped_and_its_rule_marked():
    row = _row(
        components=(SMA, FORMULA),
        entry={"fn": ">", "lhs": "f", "rhs": 0},
        exit_=BELOW_90,
    )
    stub = eval_indicators_stub(
        compute=_identity,
        execute=_formula_echo,
        formulas={"F1": aio_rpc_error(grpc.StatusCode.NOT_FOUND)},
    )
    out = await _evaluate(row, _rising(), stub=stub)
    assert out.failure is None
    assert out.decision == "neither"
    assert out.entry_readiness == MARKER
    assert out.exit_readiness["total_conditions"] == 1


@pytest.mark.parametrize("where", ["execute", "pre_read"])
async def test_ac5_a_permission_denied_formula_is_unreadable(where, metric_reader):
    row = _row(components=(SMA, FORMULA), entry={"fn": ">", "lhs": "f", "rhs": 0})
    denied = aio_rpc_error(grpc.StatusCode.PERMISSION_DENIED)
    stub = (
        eval_indicators_stub(compute=_identity, errors={"ExecuteFormula": denied})
        if where == "execute"
        else eval_indicators_stub(compute=_identity, formulas={"F1": denied})
    )
    out = await _evaluate(row, _rising(), stub=stub)
    assert out.failure == "formula_unreadable"
    assert out.decision is None
    assert out.entry_readiness == MARKER
    assert out.exit_readiness == MARKER
    assert out.input_identity is None
    assert (
        metric_sum(metric_reader, "analysis.evaluation.strategies", outcome="formula_unreadable")
        == 1
    )


@pytest.mark.parametrize(
    "error",
    [
        aio_rpc_error(grpc.StatusCode.INVALID_ARGUMENT),
        aio_rpc_error(grpc.StatusCode.FAILED_PRECONDITION),
        aio_rpc_error(grpc.StatusCode.UNIMPLEMENTED),
    ],
)
async def test_ac48_a_contract_rpc_error_is_evaluation_failed(error, metric_reader, caplog):
    stub = eval_indicators_stub(errors={"ComputeIndicator": error})
    with caplog.at_level(logging.WARNING):
        out = await _evaluate(_row(), _rising(), stub=stub)
    assert out.failure == "evaluation_failed"
    assert (
        metric_sum(metric_reader, "analysis.evaluation.strategies", outcome="evaluation_failed")
        == 1
    )
    assert any(r.levelno == logging.WARNING for r in caplog.records)


async def test_ac48_an_invalid_definition_is_evaluation_failed():
    bad = dict(SMA, indicator="NOPE")
    out = await _evaluate(_row(components=(bad,)), _rising())
    assert out.failure == "evaluation_failed"


async def test_ac48_a_non_transient_formula_failure_is_evaluation_failed():
    row = _row(components=(SMA, FORMULA), entry={"fn": ">", "lhs": "f", "rhs": 0})
    stub = eval_indicators_stub(
        compute=_identity,
        execute=indicators_pb2.ExecuteFormulaResponse(success=False, error="boom"),
    )
    out = await _evaluate(row, _rising(), stub=stub)
    assert out.failure == "evaluation_failed"


async def test_a_transient_failure_defers_with_reason_rpc(metric_reader):
    unavailable = eval_indicators_stub(
        errors={"ComputeIndicator": aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    out = await _evaluate(_row(), _rising(), stub=unavailable)
    assert (out.failure, out.defer_reason) == ("deferred", "rpc")
    timeout = eval_indicators_stub(
        compute=_identity,
        execute=indicators_pb2.ExecuteFormulaResponse(
            success=False, exit_reason=indicators_pb2.SANDBOX_EXIT_REASON_TIMEOUT
        ),
    )
    row = _row(components=(SMA, FORMULA), entry={"fn": ">", "lhs": "f", "rhs": 0})
    out = await _evaluate(row, _rising(), stub=timeout)
    assert (out.failure, out.defer_reason) == ("deferred", "rpc")
    outage = eval_indicators_stub(
        compute=_identity, formulas={"F1": aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    out = await _evaluate(row, _rising(), stub=outage)
    assert (out.failure, out.defer_reason) == ("deferred", "rpc")
    assert metric_sum(metric_reader, "analysis.evaluation.strategies", outcome="deferred") == 3


async def test_ac47_a_defect_is_evaluation_failed_with_a_traceback(metric_reader, caplog):
    def _boom(request):
        raise KeyError("missing")

    stub = eval_indicators_stub(compute=_boom)
    with caplog.at_level(logging.ERROR):
        out = await _evaluate(_row(), _rising(), stub=stub)
    assert out.failure == "evaluation_failed"
    errors = [r for r in caplog.records if r.levelno == logging.ERROR]
    assert len(errors) == 1 and errors[0].exc_info is not None
    assert metric_sum(metric_reader, "analysis.evaluation.strategies", outcome="defect") == 1


async def test_a_cancellation_is_not_caught():
    def _cancel(request):
        raise asyncio.CancelledError

    with pytest.raises(asyncio.CancelledError):
        await _evaluate(_row(), _rising(), stub=eval_indicators_stub(compute=_cancel))


def _bench(source="SPY"):
    return dict(SMA, ref_name="b", source_symbol=source)


async def test_ac34_a_benchmark_outage_or_stale_read_defers_only_its_strategy():
    s1 = _row("S1", components=(SMA, _bench()))
    s2 = _row("S2")
    for md in (
        eval_marketdata_stub(
            errors={("GetBars", "SPY"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
        ),
        eval_marketdata_stub(bars={"SPY": daily_bars(date(2026, 11, 20), 3)}),
    ):
        a = await _evaluate(s1, _rising(), md=md)
        b = await _evaluate(s2, _rising(), md=md)
        assert (a.failure, a.defer_reason) == ("deferred", "rpc")
        assert b.failure is None


async def test_ac34_an_empty_benchmark_holds_its_component():
    s1 = _row("S1", components=(SMA, _bench()), entry={"fn": ">", "lhs": "b", "rhs": 0})
    out = await _evaluate(s1, _rising(), md=eval_marketdata_stub())
    assert out.failure is None
    assert out.decision == "neither"


async def test_ac35_a_filings_outage_defers_the_fundamentals_strategy_only():
    s1 = _row("S1", components=(SMA, FUND), entry={"fn": ">", "lhs": "pe", "rhs": 10})
    s2 = _row("S2")
    md = eval_marketdata_stub(
        errors={("GetHistoricalFundamentals", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    a = await _evaluate(s1, _rising(), md=md, fundamentals_enabled=True)
    b = await _evaluate(s2, _rising(), md=md, fundamentals_enabled=True)
    assert (a.failure, a.defer_reason) == ("deferred", "rpc")
    assert b.failure is None


async def test_ac35_no_filings_holds_and_the_key_off_reads_nothing():
    s1 = _row("S1", components=(SMA, FUND), entry={"fn": ">", "lhs": "pe", "rhs": 10})
    nf = eval_marketdata_stub(
        errors={("GetHistoricalFundamentals", "AAPL"): aio_rpc_error(grpc.StatusCode.NOT_FOUND)}
    )
    out = await _evaluate(s1, _rising(), md=nf, fundamentals_enabled=True)
    assert out.failure is None
    assert out.decision == "neither"
    off = eval_marketdata_stub()
    out = await _evaluate(s1, _rising(), md=off, fundamentals_enabled=False)
    assert out.failure is None
    assert off.of("GetHistoricalFundamentals") == []


def _with_override():
    return {
        "sector_param_overrides": [
            {
                "component_ref": "a",
                "param_name": "shift",
                "default_value": 0.0,
                "by_sector": [{"sector": "SECTOR_TECHNOLOGY", "value": -50.0}],
            }
        ]
    }


async def test_ac49_a_fallback_sector_uses_the_default_bucket():
    row = _row(components=(dict(SMA, params={"period": 1.0, "shift": 0.0}),), **_with_override())
    md = eval_marketdata_stub(
        errors={("GetSectorAsOf", "AAPL"): aio_rpc_error(grpc.StatusCode.FAILED_PRECONDITION)}
    )
    stub = eval_indicators_stub(compute=_identity)
    out = await _evaluate(row, _rising(), md=md, stub=stub)
    assert out.decision == "entry"
    assert out.inputs_differ is True
    assert {c[1].params["shift"] for c in stub.of("ComputeIndicator")} == {0.0}


async def test_ac49_a_sector_outage_defers():
    row = _row(components=(dict(SMA, params={"period": 1.0, "shift": 0.0}),), **_with_override())
    md = eval_marketdata_stub(
        errors={("GetSectorAsOf", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    out = await _evaluate(row, _rising(), md=md)
    assert (out.failure, out.defer_reason) == ("deferred", "rpc")


async def test_the_guard_denies_entry_when_fundamentals_are_unavailable():
    row = _row(components=(SMA, FUND), entry=ABOVE_100)
    out = await _evaluate(row, _rising(), fundamentals_enabled=True)
    assert out.entry_denied == "fundamentals_unavailable"
    assert out.decision == "neither"
    assert out.inputs_differ is True


async def test_the_deny_list_mutes_entry_but_not_exit():
    row = _row(entry=ABOVE_100, exit_={"fn": ">", "lhs": "a", "rhs": 50}, denied_symbols=["AAPL"])
    out = await _evaluate(row, _rising())
    assert out.entry_denied == "deny_list"
    assert out.decision == "neither"
    bars = _rising()
    prior = {
        "bar_date": bars[-2].time.ToDatetime(tzinfo=UTC).date(),
        "in_position": True,
        "entry_at": datetime(2026, 11, 2, 5, tzinfo=UTC),
        "last_exit_at": None,
    }
    out = await _evaluate(row, bars, prior=prior)
    assert out.decision == "exit"


async def test_inputs_differ_only_for_fundamentals_or_sector_overrides():
    plain = await _evaluate(_row(), _rising(), fundamentals_enabled=True)
    assert plain.inputs_differ is False
    fund_off = await _evaluate(_row(components=(SMA, FUND)), _rising(), fundamentals_enabled=False)
    assert fund_off.inputs_differ is False


async def test_bar_epoch_and_first_bar_time_span_the_benchmark():
    bench_bars = daily_bars(S, 8)
    md = eval_marketdata_stub(bars={"SPY": bench_bars})
    bars = _rising()
    out = await _evaluate(_row(components=(SMA, _bench())), bars, md=md)
    assert out.bar_epoch == max(bars[-1].time.seconds, bench_bars[-1].time.seconds)
    assert out.first_bar_time == bench_bars[0].time.ToDatetime(tzinfo=UTC)
    assert set(out.input_identity) == {"P", "B:SPY"}


@pytest.mark.parametrize("rule", ["entry", "exit"])
async def test_the_trace_equals_the_legacy_readiness_trace(rule):
    row = _row(entry=ABOVE_100, exit_=BELOW_90)
    bars = _rising()
    out = await _evaluate(row, bars)
    from app.handlers.servicer import _row_to_strategy_definition

    async def _fetch(symbol, range_msg, meta):
        return bars

    legacy = await compute_readiness_row(
        "AAPL",
        fetch_bars=_fetch,
        bars_sem=asyncio.Semaphore(1),
        evaluator=StrategyEvaluator(eval_indicators_stub(compute=_identity)).for_owner("u1"),
        definition=_row_to_strategy_definition(row),
        range_msg=None,
        propagation_meta=(),
        benchmark_bars=None,
        rule=rule,
        fingerprint="fp",
        strategy_id="S1",
        user_id="u1",
        now=None,
        valid_until=None,
        benchmark_epoch=0,
    )
    ours = out.entry_readiness if rule == "entry" else out.exit_readiness
    assert json.dumps(ours, sort_keys=True) == json.dumps(legacy["readiness_json"], sort_keys=True)


def _bars_on(dates, close=100.0):
    from gen.marketdata.v1 import marketdata_pb2

    out = []
    for d in dates:
        b = marketdata_pb2.Bar(open=close, high=close, low=close, close=close)
        b.time.FromDatetime(datetime(d.year, d.month, d.day, 5, tzinfo=UTC))
        out.append(b)
    return out


def _d(entry=False, exit_=False):
    return BarDecision(bar_index=0, entry=entry, exit=exit_, conviction=1.0 if entry else 0.0)


NOV = [date(2026, 11, d) for d in (20, 23, 24, 25, 27)]


def test_ac8_a_prior_on_the_previous_session_chains():
    bars = _bars_on(NOV)
    prior = {
        "bar_date": date(2026, 11, 25),
        "in_position": True,
        "entry_at": datetime(2026, 11, 20, 5, tzinfo=UTC),
        "last_exit_at": None,
    }
    in_pos, entry_at, last_exit, decision, source = fold_state(
        prior, bars, [_d()] * len(bars), 31, 0, False
    )
    assert (in_pos, entry_at, decision, source) == (
        True,
        datetime(2026, 11, 20, 5, tzinfo=UTC),
        "neither",
        "chained",
    )
    assert last_exit is None


def test_a_prior_three_sessions_back_catches_up_without_the_deny_flag():
    bars = _bars_on(NOV)
    prior = {
        "bar_date": date(2026, 11, 20),
        "in_position": False,
        "entry_at": None,
        "last_exit_at": None,
    }
    decisions = [_d(), _d(entry=True), _d(), _d(), _d()]
    in_pos, entry_at, _, decision, source = fold_state(prior, bars, decisions, 31, 0, True)
    assert source == "caught_up"
    assert in_pos is True
    assert entry_at == datetime(2026, 11, 23, 5, tzinfo=UTC)
    assert decision == "neither"


def test_no_usable_prior_replays_from_its_anchors():
    bars = _bars_on(NOV)
    decisions = [_d(entry=True), _d(), _d(), _d(), _d()]
    *_, source = fold_state(None, bars, decisions, 31, 0, False)
    assert source == "replayed"
    old = {
        "bar_date": date(2026, 10, 1),
        "in_position": True,
        "entry_at": None,
        "last_exit_at": datetime(2026, 11, 1, 5, tzinfo=UTC),
    }
    in_pos, _, last_exit, _, source = fold_state(old, bars, decisions, 31, 0, False)
    assert source == "replayed"
    assert in_pos is False  # the cooldown from the prior anchor blocks the replayed entry
    assert last_exit == datetime(2026, 11, 1, 5, tzinfo=UTC)


def test_ac28_a_re_entry_inside_the_cooldown_is_neither():
    bars = _bars_on(NOV)
    prior = {
        "bar_date": date(2026, 11, 25),
        "in_position": False,
        "entry_at": None,
        "last_exit_at": datetime(2026, 11, 20, 5, tzinfo=UTC),
    }
    *_, decision, _ = fold_state(prior, bars, [_d()] * 4 + [_d(entry=True)], 31, 0, False)
    assert decision == "neither"


def test_ac13_in_position_with_no_rule_true_is_neither_and_unchanged():
    bars = _bars_on(NOV)
    entry = datetime(2026, 11, 20, 5, tzinfo=UTC)
    prior = {
        "bar_date": date(2026, 11, 25),
        "in_position": True,
        "entry_at": entry,
        "last_exit_at": None,
    }
    in_pos, entry_at, last_exit, decision, _ = fold_state(prior, bars, [_d()] * 5, 31, 0, False)
    assert (in_pos, entry_at, last_exit, decision) == (True, entry, None, "neither")


async def test_an_edit_does_not_reset_position():
    bars = _bars_on(NOV, close=95.0)
    entry = datetime(2026, 11, 20, 5, tzinfo=UTC)
    prior = {
        "bar_date": date(2026, 11, 25),
        "in_position": True,
        "entry_at": entry,
        "last_exit_at": None,
        "fingerprint": "an-older-definition",
    }
    out = await _evaluate(_row(entry=ABOVE_100), bars, prior=prior)
    assert out.in_position is True
    assert out.entry_at == entry
    assert out.state_source == "chained"


def test_the_deny_flag_does_not_block_exit_in_the_fold():
    bars = _bars_on(NOV)
    prior = {
        "bar_date": date(2026, 11, 25),
        "in_position": True,
        "entry_at": datetime(2026, 11, 20, 5, tzinfo=UTC),
        "last_exit_at": None,
    }
    *_, decision, _ = fold_state(prior, bars, [_d()] * 4 + [_d(exit_=True)], 31, 0, True)
    assert decision == "exit"
