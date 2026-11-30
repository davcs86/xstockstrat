"""Feature 368 bars fetch (design.md § 6 steps 2-7) against the marketdata stub only."""

import logging
from datetime import UTC, date, datetime, timedelta

import grpc
import pytest
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.jobs.data_stage import (
    BarFetch,
    SymbolFetchFailed,
    coverage_window,
    fetch_bars,
    is_long_hole,
)
from tests.conftest import aio_rpc_error, stage_marketdata_stub

S = date(2026, 11, 27)
DAY_START = datetime(2026, 11, 27, 5, tzinfo=UTC)
DAY_END = datetime(2026, 11, 28, 4, 59, 59, tzinfo=UTC)
META = [("x-user-id", "system"), ("x-trace-id", "t-1")]
CALLER = ("x-internal-caller", "analysis-data-stage")
EMPTY = common_pb2.BACKFILL_SYMBOL_OUTCOME_EMPTY
SKIPPED = common_pb2.BACKFILL_SYMBOL_OUTCOME_SKIPPED
FAILED = common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED


def _ts(dt):
    t = Timestamp()
    t.FromDatetime(dt)
    return t


def _ny_midnight(d):
    return datetime(d.year, d.month, d.day, 5, tzinfo=UTC)


def _gap(first, last):
    return common_pb2.TimeRange(
        start=_ts(_ny_midnight(first)),
        end=_ts(datetime(last.year, last.month, last.day, 17, tzinfo=UTC)),
    )


def _cov(latest=S, gaps=()):
    resp = marketdata_pb2.GetDataCoverageResponse(symbol="AAPL", gaps=[_gap(*g) for g in gaps])
    if latest is not None:
        resp.latest.CopyFrom(_ts(_ny_midnight(latest)))
    return resp


def _backfill(outcome=None, bars=()):
    resp = marketdata_pb2.BackfillBarsResponse(bars=list(bars))
    if outcome is not None:
        resp.symbol_results.add(symbol="AAPL", outcome=outcome)
    return resp


def _bar(dt, close=190.0):
    return marketdata_pb2.Bar(symbol="AAPL", time=_ts(dt), close=close)


def _seq(*items):
    items = list(items)

    def next_item(_request):
        item = items.pop(0)
        if isinstance(item, BaseException):
            raise item
        return item

    return next_item


def _bars(final, history=None):
    def answer(request):
        item = final if request.return_bars else history
        if isinstance(item, BaseException):
            raise item
        return item

    return answer


async def _fetch(stub, stored_runs=()):
    out = BarFetch()
    await fetch_bars(stub, list(META), "AAPL", S, DAY_START, DAY_END, list(stored_runs), out)
    return out


def _history_calls(stub):
    return [req for _, req, _ in stub.of("BackfillBars") if not req.return_bars]


async def test_ac6_a_complete_history_is_covered_and_the_bar_captured():
    stub = stage_marketdata_stub(bars=_bars(_backfill(bars=[_bar(DAY_START)])), coverage=_cov())
    out = await _fetch(stub)
    assert out.final_outcome == "written"
    assert out.history_outcome is None
    assert _history_calls(stub) == []
    assert len(stub.of("GetDataCoverage")) == 1
    assert out.verdict == "covered"
    assert out.captured.close == 190.0


async def test_ac7_ac39_a_stale_tail_is_fetched_up_to_the_second_before_the_session():
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), _backfill()),
        coverage=_seq(_cov(date(2026, 11, 24), [(date(2026, 11, 25), S)]), _cov()),
    )
    out = await _fetch(stub)
    (history,) = _history_calls(stub)
    assert history.range.start.ToDatetime(tzinfo=UTC) <= _ny_midnight(date(2026, 11, 25))
    assert history.range.end.ToDatetime(tzinfo=UTC) == DAY_START - timedelta(seconds=1)
    assert not history.return_bars
    assert out.history_outcome == "written"
    assert out.verdict == "covered"


async def test_ac8_an_interior_hole_is_fetched_and_the_session_covered():
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), _backfill()),
        coverage=_seq(_cov(gaps=[(date(2026, 11, 23), date(2026, 11, 23))]), _cov()),
    )
    out = await _fetch(stub)
    (history,) = _history_calls(stub)
    assert history.range.start.ToDatetime(tzinfo=UTC) <= _ny_midnight(date(2026, 11, 23))
    assert out.history_start == date(2026, 11, 23)
    assert out.verdict == "covered"


async def test_ac9_no_vendor_bars_records_no_vendor_data_and_never_a_hole_on_the_session():
    cov_start = coverage_window(S)[0].date()
    empty = _cov(None, [(cov_start, S)])
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(EMPTY), _backfill(EMPTY)), coverage=_seq(empty, empty)
    )
    out = await _fetch(stub)
    assert (out.final_outcome, out.history_outcome) == ("empty", "empty")
    assert out.verdict == "no_vendor_data"
    assert out.captured is None
    assert out.holes
    assert not any(first <= S <= last for first, last in out.holes)


async def test_ac23_a_skipped_final_fetch_is_no_vendor_data():
    stub = stage_marketdata_stub(bars=_bars(_backfill(SKIPPED)), coverage=_cov())
    out = await _fetch(stub)
    assert out.verdict == "no_vendor_data"
    assert out.captured is None


async def test_ac24_a_stored_run_needs_no_history_call():
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)])),
        coverage=_cov(gaps=[(date(2026, 11, 12), date(2026, 11, 12))]),
    )
    out = await _fetch(stub, [(date(2026, 11, 12), date(2026, 11, 12))])
    assert _history_calls(stub) == []
    assert out.verdict == "covered"


async def test_ac25_a_stored_bar_with_an_empty_final_fetch_is_no_vendor_data():
    stub = stage_marketdata_stub(bars=_bars(_backfill(EMPTY)), coverage=_cov())
    out = await _fetch(stub)
    assert out.verdict == "no_vendor_data"
    assert out.captured is None


async def test_ac17_a_holiday_is_no_gap():
    stub = stage_marketdata_stub(bars=_bars(_backfill(bars=[_bar(DAY_START)])), coverage=_cov())
    out = await _fetch(stub)
    assert out.verdict == "covered"
    assert len(stub.of("BackfillBars")) == 1


async def test_ac42_a_vendor_hole_becomes_one_long_run():
    hole = (date(2026, 9, 1), date(2026, 10, 30))
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), _backfill(EMPTY)),
        coverage=_seq(_cov(gaps=[hole]), _cov(gaps=[hole])),
    )
    out = await _fetch(stub)
    assert out.holes == [hole]
    assert is_long_hole(*out.holes[0])
    assert out.verdict == "covered"


async def test_a_skipped_history_stores_no_hole_and_is_no_vendor_data():
    hole = (date(2026, 11, 23), date(2026, 11, 23))
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), _backfill(SKIPPED)),
        coverage=_seq(_cov(gaps=[hole]), _cov(gaps=[hole])),
    )
    out = await _fetch(stub)
    assert out.history_outcome == "skipped"
    assert out.holes == []
    assert out.verdict == "no_vendor_data"


async def test_a_written_final_bar_that_is_not_stored_warns(caplog):
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)])),
        coverage=_cov(date(2026, 11, 26), [(S, S)]),
    )
    with caplog.at_level(logging.WARNING):
        out = await _fetch(stub)
    assert out.verdict == "no_vendor_data"
    warns = [r for r in caplog.records if "final bar written but not stored" in r.getMessage()]
    assert len(warns) == 1


async def test_two_bars_inside_the_day_capture_nothing_and_keep_the_verdict():
    two = [_bar(DAY_START), _bar(DAY_START + timedelta(hours=1))]
    stub = stage_marketdata_stub(bars=_bars(_backfill(bars=two)), coverage=_cov())
    out = await _fetch(stub)
    assert out.captured is None
    assert out.verdict == "covered"


async def test_call_order_flags_timeouts_and_metadata():
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), _backfill()),
        coverage=_seq(_cov(gaps=[(date(2026, 11, 23), date(2026, 11, 23))]), _cov()),
    )
    await _fetch(stub)
    assert [m for m, _, _ in stub.calls] == [
        "BackfillBars",
        "GetDataCoverage",
        "BackfillBars",
        "GetDataCoverage",
    ]
    assert [req.return_bars for _, req, _ in stub.of("BackfillBars")] == [True, False]
    final = stub.of("BackfillBars")[0][1]
    assert final.range.start.ToDatetime(tzinfo=UTC) == DAY_START
    assert final.range.end.ToDatetime(tzinfo=UTC) == DAY_END
    assert final.symbols == ["AAPL"]
    assert final.timeframe_enum == common_pb2.Timeframe.TIMEFRAME_1DAY
    assert [c.kwargs["timeout"] for c in stub.BackfillBars.await_args_list] == [120, 120]
    assert [c.kwargs["timeout"] for c in stub.GetDataCoverage.await_args_list] == [30, 30]
    for _, _, metadata in stub.of("BackfillBars"):
        assert metadata == META + [CALLER]
    for _, req, metadata in stub.of("GetDataCoverage"):
        assert metadata == META
        assert "analysis-data-stage" not in str(metadata)
        start, end = coverage_window(S)
        assert req.range.start.ToDatetime(tzinfo=UTC) == start
        assert req.range.end.ToDatetime(tzinfo=UTC) == end


async def test_a_grpc_error_on_the_history_call_propagates_after_the_final_outcome():
    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE, "down")
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), error),
        coverage=_cov(gaps=[(date(2026, 11, 23), date(2026, 11, 23))]),
    )
    out = BarFetch()
    with pytest.raises(grpc.aio.AioRpcError) as raised:
        await fetch_bars(stub, list(META), "AAPL", S, DAY_START, DAY_END, [], out)
    assert raised.value is error
    assert (out.final_outcome, out.history_outcome) == ("written", None)


async def test_a_grpc_error_on_the_final_call_leaves_no_outcome():
    error = aio_rpc_error(grpc.StatusCode.DEADLINE_EXCEEDED)
    stub = stage_marketdata_stub(bars=_bars(error), coverage=_cov())
    out = BarFetch()
    with pytest.raises(grpc.aio.AioRpcError):
        await fetch_bars(stub, list(META), "AAPL", S, DAY_START, DAY_END, [], out)
    assert (out.final_outcome, out.history_outcome) == (None, None)


async def test_a_grpc_error_on_the_coverage_call_propagates():
    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    stub = stage_marketdata_stub(bars=_bars(_backfill(bars=[_bar(DAY_START)])), coverage=error)
    out = BarFetch()
    with pytest.raises(grpc.aio.AioRpcError):
        await fetch_bars(stub, list(META), "AAPL", S, DAY_START, DAY_END, [], out)
    assert out.final_outcome == "written"


async def test_a_failed_final_fetch_raises_symbol_fetch_failed():
    stub = stage_marketdata_stub(bars=_bars(_backfill(FAILED)), coverage=_cov())
    out = BarFetch()
    with pytest.raises(SymbolFetchFailed):
        await fetch_bars(stub, list(META), "AAPL", S, DAY_START, DAY_END, [], out)
    assert (out.final_outcome, out.history_outcome) == (None, None)
    assert stub.of("GetDataCoverage") == []


async def test_a_failed_history_fetch_raises_symbol_fetch_failed():
    stub = stage_marketdata_stub(
        bars=_bars(_backfill(bars=[_bar(DAY_START)]), _backfill(FAILED)),
        coverage=_cov(gaps=[(date(2026, 11, 23), date(2026, 11, 23))]),
    )
    out = BarFetch()
    with pytest.raises(SymbolFetchFailed):
        await fetch_bars(stub, list(META), "AAPL", S, DAY_START, DAY_END, [], out)
    assert (out.final_outcome, out.history_outcome) == ("written", None)
