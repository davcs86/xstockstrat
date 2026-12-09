"""Feature 369 symbol-job inputs (design.md § 3 step 2, "Compute once"): no database."""

import hashlib
import logging
from datetime import UTC, date, datetime, timedelta

import grpc
import pytest
from gen.common.v1 import common_pb2
from gen.indicators.v1 import indicators_pb2
from gen.marketdata.v1 import marketdata_pb2

from app.jobs import evaluation_inputs as ei
from app.jobs.evaluation_inputs import (
    IDENTITY_KEY,
    BenchmarkBars,
    InputOutage,
    JobIndicators,
    SymbolInputs,
    has_session_bar,
    input_identity,
    load_filings,
    load_primary_bars,
    load_sector,
)
from app.services import sector_params
from tests import test_telemetry
from tests.conftest import (
    aio_rpc_error,
    daily_bars,
    eval_indicators_stub,
    eval_marketdata_stub,
)
from tests.test_data_stage_telemetry import _points
from tests.test_live_loop_telemetry import metric_sum

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
DAY_START = datetime(2026, 11, 27, 5, tzinfo=UTC)
DAY_END = datetime(2026, 11, 28, 4, 59, 59, tzinfo=UTC)
META = (("x-user-id", "system"), ("x-trace-id", "t-1"))
TRACE = "attempt-trace"


def _ts(dt):
    return dt.replace(tzinfo=UTC) if dt.tzinfo is None else dt


def _kw(stub, method, i=0):
    return getattr(stub, method).await_args_list[i].kwargs


@pytest.fixture(autouse=True)
def _reset_sector_warn(monkeypatch):
    monkeypatch.setattr(ei, "_SECTOR_WARNED", False)


async def test_ac27_the_primary_read_is_stored_only_daily_one_page(metric_reader):
    md = eval_marketdata_stub(bars={"AAPL": daily_bars(S, 3)})
    out = await load_primary_bars(md, "AAPL", DAY_START, DAY_END, META)
    assert len(out) == 3
    (method, request, metadata) = md.calls[0]
    assert method == "GetBars"
    assert request.symbol == "AAPL"
    assert request.timeframe_enum == common_pb2.TIMEFRAME_1DAY
    assert request.range.start.ToDatetime(tzinfo=UTC) == DAY_END - timedelta(days=400)
    assert request.range.end.ToDatetime(tzinfo=UTC) == DAY_END
    assert request.page.page_size == 1000
    assert request.stored_only is True
    assert metadata == list(META)
    assert _kw(md, "GetBars")["timeout"] == 30


async def test_a_next_page_token_is_followed_with_the_same_flag():
    first = marketdata_pb2.GetBarsResponse(bars=daily_bars(S, 4)[:2])
    first.page.next_page_token = "p2"
    second = marketdata_pb2.GetBarsResponse(bars=daily_bars(S, 4)[2:])
    pages = [first, second]
    md = eval_marketdata_stub()
    md._responses["GetBars"] = lambda r: pages.pop(0)
    out = await load_primary_bars(md, "AAPL", DAY_START, DAY_END, META)
    assert len(out) == 4
    requests = [c[1] for c in md.of("GetBars")]
    assert [r.page.page_token for r in requests] == ["", "p2"]
    assert all(r.stored_only for r in requests)


async def test_ac10_a_bar_after_day_end_is_dropped():
    bars = daily_bars(S + timedelta(days=3), 4)  # ends on Monday 2026-11-30
    md = eval_marketdata_stub(bars={"AAPL": bars})
    out = await load_primary_bars(md, "AAPL", DAY_START, DAY_END, META)
    assert [b.time.ToDatetime(tzinfo=UTC).date() for b in out] == [
        date(2026, 11, 25),
        date(2026, 11, 26),
        date(2026, 11, 27),
    ]


async def test_a_bars_error_is_an_outage_and_an_empty_response_is_empty():
    md = eval_marketdata_stub(
        errors={("GetBars", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    with pytest.raises(InputOutage) as e:
        await load_primary_bars(md, "AAPL", DAY_START, DAY_END, META)
    assert e.value.input == "bars"
    assert await load_primary_bars(eval_marketdata_stub(), "MSFT", DAY_START, DAY_END, META) == []


def test_has_session_bar_needs_the_last_bar_inside_the_day():
    assert has_session_bar(daily_bars(S, 3), DAY_START, DAY_END) is True
    assert has_session_bar(daily_bars(S - timedelta(days=1), 3), DAY_START, DAY_END) is False
    assert has_session_bar([], DAY_START, DAY_END) is False


def test_ac11_the_input_identity_is_a_literal_per_series_digest():
    bars = daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])
    assert [(b.time.seconds, b.close) for b in bars] == [(1796187600, 47.17), (1796274000, 47.49)]
    digest = "02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0"
    hashed = "1796187600|0x1.795c28f5c28f6p+5\n1796274000|0x1.7beb851eb851fp+5\n"
    assert hashlib.sha256(hashed.encode()).hexdigest() == digest
    assert input_identity("BAC", bars, {"SPY": []}) == {
        "P": {"digest": digest, "last_epoch": 1796274000, "last_close": 47.49}
    }


def test_a_benchmark_series_is_its_own_entry():
    bars = daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])
    spy = daily_bars(date(2026, 12, 3), 2, closes=[600.0, 601.0])
    moved = daily_bars(date(2026, 12, 3), 2, closes=[600.0, 602.0])
    first = input_identity("BAC", bars, {"SPY": spy})
    second = input_identity("BAC", bars, {"SPY": moved})
    assert set(first) == {"P", "B:SPY"}
    assert first["P"] == second["P"]
    assert first["B:SPY"]["digest"] != second["B:SPY"]["digest"]
    assert IDENTITY_KEY == "input_identity"


async def test_ac35_filings_hold_on_not_found_or_empty_and_defer_on_an_outage():
    nf = eval_marketdata_stub(
        errors={("GetHistoricalFundamentals", "AAPL"): aio_rpc_error(grpc.StatusCode.NOT_FOUND)}
    )
    assert await load_filings(nf, "AAPL", META) == []
    assert await load_filings(eval_marketdata_stub(), "AAPL", META) == []
    down = eval_marketdata_stub(
        errors={("GetHistoricalFundamentals", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    with pytest.raises(InputOutage) as e:
        await load_filings(down, "AAPL", META)
    assert e.value.input == "filings"


def _period(filed: date, period_end: date):
    p = marketdata_pb2.HistoricalFundamentalsPeriod(symbol="AAPL", fiscal_period="Q1")
    p.filed_date.FromDatetime(datetime(filed.year, filed.month, filed.day, tzinfo=UTC))
    p.period_end.FromDatetime(
        datetime(period_end.year, period_end.month, period_end.day, tzinfo=UTC)
    )
    return p


async def test_ac35_a_stalled_filings_cursor_is_an_outage():
    page = marketdata_pb2.GetHistoricalFundamentalsResponse(
        periods=[_period(date(2026, 8, 1), date(2026, 6, 30))]
    )
    page.pagination.next_page_token = "again"
    md = eval_marketdata_stub(filings={"AAPL": page})
    with pytest.raises(InputOutage):
        await load_filings(md, "AAPL", META)


async def test_filings_return_the_periods():
    md = eval_marketdata_stub(filings={"AAPL": [_period(date(2026, 8, 1), date(2026, 6, 30))]})
    out = await load_filings(md, "AAPL", META)
    assert [p.filed_date for p in out] == [date(2026, 8, 1)]


async def test_ac49_the_sector_read_is_as_of_day_end_and_stored_only():
    md = eval_marketdata_stub(sector={"AAPL": common_pb2.SECTOR_TECHNOLOGY})
    assert await load_sector(md, "AAPL", DAY_END, META) == common_pb2.SECTOR_TECHNOLOGY
    (_, request, metadata) = md.calls[0]
    assert request.symbol == "AAPL"
    assert request.as_of.ToDatetime(tzinfo=UTC) == DAY_END
    assert request.stored_only is True
    assert metadata == list(META)
    assert _kw(md, "GetSectorAsOf")["timeout"] == 10


async def test_ac49_an_unconfigured_store_reads_the_default_bucket_and_counts(
    metric_reader, caplog
):
    md = eval_marketdata_stub(
        errors={
            ("GetSectorAsOf", "AAPL"): [
                aio_rpc_error(grpc.StatusCode.FAILED_PRECONDITION),
                aio_rpc_error(grpc.StatusCode.FAILED_PRECONDITION),
            ]
        }
    )
    with caplog.at_level(logging.WARNING):
        assert await load_sector(md, "AAPL", DAY_END, META) == sector_params.UNSPECIFIED
        assert await load_sector(md, "AAPL", DAY_END, META) == sector_params.UNSPECIFIED
    assert metric_sum(metric_reader, "analysis.evaluation.sector_unconfigured") == 2
    assert sum("classification store" in r.getMessage() for r in caplog.records) == 1


async def test_an_unspecified_sector_is_the_default_bucket_with_no_count(metric_reader):
    md = eval_marketdata_stub()
    assert await load_sector(md, "AAPL", DAY_END, META) == sector_params.UNSPECIFIED
    assert metric_sum(metric_reader, "analysis.evaluation.sector_unconfigured") == 0


async def test_a_sector_outage_raises():
    md = eval_marketdata_stub(
        errors={("GetSectorAsOf", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)}
    )
    with pytest.raises(InputOutage) as e:
        await load_sector(md, "AAPL", DAY_END, META)
    assert e.value.input == "sector"


async def test_ac34_a_benchmark_error_is_an_outage():
    md = eval_marketdata_stub(errors={("GetBars", "SPY"): aio_rpc_error(grpc.StatusCode.INTERNAL)})
    with pytest.raises(InputOutage) as e:
        await BenchmarkBars().get(md, "SPY", S, DAY_START, DAY_END, META)
    assert e.value.input == "benchmark"


async def test_ac34_a_stale_benchmark_is_an_outage_and_not_cached():
    md = eval_marketdata_stub(bars={"SPY": daily_bars(date(2026, 11, 20), 3)})
    cache = BenchmarkBars()
    for _ in range(2):
        with pytest.raises(InputOutage):
            await cache.get(md, "SPY", S, DAY_START, DAY_END, META)
    assert len(md.of("GetBars")) == 2


async def test_ac34_an_empty_benchmark_is_empty_and_not_cached():
    md = eval_marketdata_stub()
    cache = BenchmarkBars()
    assert await cache.get(md, "SPY", S, DAY_START, DAY_END, META) == []
    assert await cache.get(md, "SPY", S, DAY_START, DAY_END, META) == []
    assert len(md.of("GetBars")) == 2


async def test_ac34_a_fresh_benchmark_is_cached_with_lru_eviction():
    md = eval_marketdata_stub(bars={f"B{i}": daily_bars(S, 2) for i in range(65)})
    cache = BenchmarkBars()
    first = await cache.get(md, "B0", S, DAY_START, DAY_END, META)
    assert len(first) == 2
    assert await cache.get(md, "B0", S, DAY_START, DAY_END, META) == first
    assert len(md.of("GetBars")) == 1
    (_, request, _) = md.calls[0]
    assert request.stored_only is True
    assert request.range.end.ToDatetime(tzinfo=UTC) == DAY_END
    assert request.range.start.ToDatetime(tzinfo=UTC) == DAY_END - timedelta(days=400)
    for i in range(1, 65):
        await cache.get(md, f"B{i}", S, DAY_START, DAY_END, META)
    assert len(md.of("GetBars")) == 65
    await cache.get(md, "B0", S, DAY_START, DAY_END, META)
    assert len(md.of("GetBars")) == 66  # B0 was the least recently used and was evicted


async def test_symbol_inputs_read_once_and_remember_an_outage():
    md = eval_marketdata_stub(
        bars={"SPY": daily_bars(S, 2)},
        sector={"AAPL": common_pb2.SECTOR_ENERGY},
        errors={("GetHistoricalFundamentals", "AAPL"): aio_rpc_error(grpc.StatusCode.UNAVAILABLE)},
    )
    inputs = SymbolInputs(md, "AAPL", S, DAY_START, DAY_END, META, BenchmarkBars())
    assert md.calls == []
    assert await inputs.sector() == common_pb2.SECTOR_ENERGY
    assert await inputs.sector() == common_pb2.SECTOR_ENERGY
    assert len(await inputs.benchmark("SPY")) == 2
    await inputs.benchmark("SPY")
    for _ in range(2):
        with pytest.raises(InputOutage):
            await inputs.filings()
    assert [c[0] for c in md.calls] == ["GetSectorAsOf", "GetBars", "GetHistoricalFundamentals"]


async def test_a_benchmark_outage_is_remembered_for_the_attempt():
    md = eval_marketdata_stub(errors={("GetBars", "SPY"): aio_rpc_error(grpc.StatusCode.INTERNAL)})
    inputs = SymbolInputs(md, "AAPL", S, DAY_START, DAY_END, META, BenchmarkBars())
    for _ in range(2):
        with pytest.raises(InputOutage):
            await inputs.benchmark("SPY")
    assert len(md.of("GetBars")) == 1


def _meta(user):
    return (("x-user-id", user), ("x-access-scope", "1"))


async def test_every_forwarded_call_carries_the_metadata_and_one_trace_id():
    stub = eval_indicators_stub()
    ind = JobIndicators(stub, TRACE)
    await ind.GetFormula(indicators_pb2.GetFormulaRequest(formula_id="f1"), metadata=_meta("u1"))
    await ind.ComputeIndicator(
        indicators_pb2.ComputeIndicatorRequest(indicator="sma"), metadata=_meta("u1")
    )
    await ind.ExecuteFormula(
        indicators_pb2.ExecuteFormulaRequest(formula_id="f1"), metadata=_meta("u1")
    )
    for _, _, metadata in stub.calls:
        assert metadata[: len(_meta("u1"))] == list(_meta("u1"))
        assert [v for k, v in metadata if k == "x-trace-id"] == [TRACE]
    assert _kw(stub, "GetFormula")["timeout"] == 30


async def test_ac46_compute_is_shared_across_owners_and_formula_runs_are_not(metric_reader):
    stub = eval_indicators_stub()
    ind = JobIndicators(stub, TRACE)
    req = indicators_pb2.ComputeIndicatorRequest(indicator="sma", values=[1.0, 2.0])
    await ind.ComputeIndicator(req, metadata=_meta("u1"))
    await ind.ComputeIndicator(
        indicators_pb2.ComputeIndicatorRequest(indicator="sma", values=[1.0, 2.0]),
        metadata=_meta("u2"),
    )
    assert len(stub.of("ComputeIndicator")) == 1
    assert _kw(stub, "ComputeIndicator")["timeout"] == 30
    run = indicators_pb2.ExecuteFormulaRequest(formula_id="f1")
    await ind.ExecuteFormula(run, metadata=_meta("u1"))
    await ind.ExecuteFormula(run, metadata=_meta("u1"))
    assert len(stub.of("ExecuteFormula")) == 1
    await ind.ExecuteFormula(run, metadata=_meta("u2"))
    assert len(stub.of("ExecuteFormula")) == 2
    assert "timeout" not in _kw(stub, "ExecuteFormula")
    calls = {
        kind: metric_sum(metric_reader, "analysis.evaluation.indicator_calls", kind=kind)
        for kind in ("builtin", "builtin_memo_hit", "formula", "formula_memo_hit", "get_formula")
    }
    assert calls == {
        "builtin": 1,
        "builtin_memo_hit": 1,
        "formula": 2,
        "formula_memo_hit": 1,
        "get_formula": 0,
    }


async def test_ac46_a_failed_call_is_not_remembered():
    stub = eval_indicators_stub(
        errors={"ComputeIndicator": [aio_rpc_error(grpc.StatusCode.UNAVAILABLE)]},
        execute=indicators_pb2.ExecuteFormulaResponse(success=False),
    )
    ind = JobIndicators(stub, TRACE)
    req = indicators_pb2.ComputeIndicatorRequest(indicator="sma")
    with pytest.raises(grpc.aio.AioRpcError):
        await ind.ComputeIndicator(req, metadata=_meta("u1"))
    await ind.ComputeIndicator(req, metadata=_meta("u1"))
    assert len(stub.of("ComputeIndicator")) == 2
    run = indicators_pb2.ExecuteFormulaRequest(formula_id="f1")
    await ind.ExecuteFormula(run, metadata=_meta("u1"))
    await ind.ExecuteFormula(run, metadata=_meta("u1"))
    assert len(stub.of("ExecuteFormula")) == 2


async def test_a_remembered_compute_response_is_not_mutated_by_alignment():
    from app.services.evaluator import align_indicator_points

    resp = indicators_pb2.ComputeIndicatorResponse(
        result=[indicators_pb2.IndicatorPoint(value=1.0), indicators_pb2.IndicatorPoint(value=2.0)]
    )
    stub = eval_indicators_stub(compute=resp)
    ind = JobIndicators(stub, TRACE)
    req = indicators_pb2.ComputeIndicatorRequest(indicator="sma")
    first = await ind.ComputeIndicator(req, metadata=_meta("u1"))
    stored = first.SerializeToString(deterministic=True)
    a = align_indicator_points(first.result, 4)
    second = await ind.ComputeIndicator(req, metadata=_meta("u2"))
    b = align_indicator_points(second.result, 4)
    assert a == b
    assert second.SerializeToString(deterministic=True) == stored


async def test_ac64_each_formula_call_records_its_duration_and_a_memo_hit_none(metric_reader):
    clock = [100.0]
    durations = iter([0.4, 0.5, 0.6])

    def _execute(request):
        clock[0] += next(durations)
        return indicators_pb2.ExecuteFormulaResponse(success=True)

    stub = eval_indicators_stub(execute=_execute)
    ind = JobIndicators(stub, TRACE, monotonic=lambda: clock[0])
    for fid in ("f1", "f2", "f3"):
        await ind.ExecuteFormula(
            indicators_pb2.ExecuteFormulaRequest(formula_id=fid), metadata=_meta("u1")
        )
    await ind.ExecuteFormula(
        indicators_pb2.ExecuteFormulaRequest(formula_id="f1"), metadata=_meta("u1")
    )
    (point,) = _points(metric_reader, "analysis.evaluation.formula_call.duration")
    assert point.count == 3
    assert point.sum == pytest.approx(1.5)


async def test_get_formula_is_counted_once_per_call(metric_reader):
    stub = eval_indicators_stub()
    ind = JobIndicators(stub, TRACE)
    for _ in range(2):
        await ind.GetFormula(
            indicators_pb2.GetFormulaRequest(formula_id="f1"), metadata=_meta("u1")
        )
    assert len(stub.of("GetFormula")) == 2
    assert metric_sum(metric_reader, "analysis.evaluation.indicator_calls", kind="get_formula") == 2
