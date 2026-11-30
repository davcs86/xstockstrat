"""Feature 368 bars fetch (design.md § 6 steps 2-7) against the marketdata stub only."""

import asyncio
import logging
from datetime import UTC, date, datetime, timedelta

import grpc
import pytest
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.jobs import data_stage
from app.jobs.data_stage import (
    BarFetch,
    SymbolFetchFailed,
    check_fundamentals,
    coverage_window,
    fetch_bars,
    is_long_hole,
    read_fundamentals,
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


# Fundamentals check (design.md § 8).


def _periods(*period_ends):
    return marketdata_pb2.GetHistoricalFundamentalsResponse(
        periods=[
            marketdata_pb2.HistoricalFundamentalsPeriod(
                symbol="AAPL", period_end=_ts(datetime(d.year, d.month, d.day, tzinfo=UTC))
            )
            for d in period_ends
        ]
    )


def _stored(*period_ends):
    """A fundamentals reader: the ranged read returns the periods since S − 190 d, the unranged
    page-size-1 read returns the oldest stored period."""
    in_range = [d for d in period_ends if d >= S - timedelta(days=190)]

    def answer(request):
        if request.HasField("range_start"):
            return _periods(*in_range)
        return _periods(*sorted(period_ends)[:1])

    return answer


def _row(next_check_on):
    return {"next_check_on": next_check_on, "last_checked_on": None, "last_outcome": None}


def _filings(outcome=None):
    resp = marketdata_pb2.BackfillFundamentalsResponse()
    if outcome is not None:
        resp.symbol_results.add(symbol="AAPL", outcome=outcome)
    return resp


async def test_read_fundamentals_requests_the_recent_range_then_one_unranged_period():
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 5, 11)))
    assert await read_fundamentals(stub, list(META), "AAPL", S) == ("stale", date(2026, 5, 11))
    ranged, unranged = (req for _, req, _ in stub.of("GetHistoricalFundamentals"))
    assert ranged.symbol == "AAPL"
    assert ranged.range_start.ToDatetime(tzinfo=UTC).date() == date(2026, 5, 21)
    assert ranged.page.page_size == 50
    assert not ranged.HasField("as_of_date")
    assert not unranged.HasField("range_start")
    assert unranged.page.page_size == 1
    assert not unranged.HasField("as_of_date")
    timeouts = [c.kwargs["timeout"] for c in stub.GetHistoricalFundamentals.await_args_list]
    assert timeouts == [10, 10]


async def test_read_fundamentals_states():
    fresh = stage_marketdata_stub(fundamentals=_stored(date(2026, 5, 11), date(2026, 8, 10)))
    assert await read_fundamentals(fresh, list(META), "AAPL", S) == ("fresh", date(2026, 8, 10))
    assert len(fresh.of("GetHistoricalFundamentals")) == 1
    none = stage_marketdata_stub(fundamentals=_stored())
    assert await read_fundamentals(none, list(META), "AAPL", S) == ("unavailable", None)
    down = stage_marketdata_stub(fundamentals=aio_rpc_error(grpc.StatusCode.UNAVAILABLE))
    assert await read_fundamentals(down, list(META), "AAPL", S) == ("unavailable", None)


async def test_ac11_a_due_row_is_called_and_a_new_symbol_waits_for_its_filing():
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 8, 10)), filings=_filings())
    await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    (call,) = stub.of("BackfillFundamentals")
    assert list(call[1].symbols) == ["AAPL"]

    fresh = stage_marketdata_stub(fundamentals=_stored(date(2026, 10, 28)), filings=_filings())
    result = await check_fundamentals(fresh, list(META), "AAPL", S, None)
    assert fresh.of("BackfillFundamentals") == []
    assert result.outcome is None
    assert 0 <= (result.next_check_on - date(2027, 2, 10)).days <= 6


async def test_ac12_an_unavailable_backfill_is_an_error_retried_after_a_week():
    stub = stage_marketdata_stub(
        fundamentals=_stored(date(2026, 8, 10)),
        filings=aio_rpc_error(grpc.StatusCode.UNAVAILABLE),
    )
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert (result.state, result.outcome) == ("fresh", "error")
    assert date(2026, 12, 4) <= result.next_check_on <= date(2026, 12, 10)


async def test_ac22_a_disabled_backfill_on_a_stale_symbol():
    stub = stage_marketdata_stub(
        fundamentals=_stored(date(2026, 5, 11)),
        filings=aio_rpc_error(grpc.StatusCode.FAILED_PRECONDITION),
    )
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert (result.state, result.outcome) == ("stale", "disabled")
    assert date(2026, 12, 4) <= result.next_check_on <= date(2026, 12, 10)


async def test_ac27_no_new_filing_is_not_checked_again_for_a_week():
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 8, 10)), filings=_filings())
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert result.next_check_on >= date(2026, 12, 4)
    for offset in range(4):
        later = stage_marketdata_stub(fundamentals=_stored(date(2026, 8, 10)), filings=_filings())
        session = date(2026, 11, 30) + timedelta(days=offset)
        await check_fundamentals(later, list(META), "AAPL", session, _row(result.next_check_on))
        assert later.of("BackfillFundamentals") == []


async def test_ac28_no_stored_filings_waits_four_weeks():
    stub = stage_marketdata_stub(fundamentals=_stored(), filings=_filings(EMPTY))
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert result.state == "unavailable"
    assert result.next_check_on >= date(2026, 12, 25)
    session = S + timedelta(days=1)
    while session <= date(2026, 12, 24):
        later = stage_marketdata_stub(fundamentals=_stored(), filings=_filings())
        again = await check_fundamentals(
            later, list(META), "AAPL", session, _row(result.next_check_on)
        )
        assert later.of("BackfillFundamentals") == []
        assert again.state == "unavailable"
        session += timedelta(days=1)


@pytest.mark.parametrize(
    ("outcome", "expected"),
    [(None, "written"), (EMPTY, "empty"), (SKIPPED, "skipped"), (FAILED, "failed")],
)
async def test_backfill_outcomes(outcome, expected):
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 8, 10)), filings=_filings(outcome))
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert result.outcome == expected


async def test_the_state_is_the_one_read_before_the_call():
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 5, 11)), filings=_filings())
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert (result.state, result.outcome) == ("stale", "written")
    assert len(stub.of("GetHistoricalFundamentals")) == 2


async def test_a_row_that_is_not_due_makes_no_call_and_stores_nothing():
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 8, 10)), filings=_filings())
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S + timedelta(days=3)))
    assert stub.of("BackfillFundamentals") == []
    assert (result.state, result.outcome, result.next_check_on) == ("fresh", None, None)


async def test_the_step_is_bounded(monkeypatch):
    monkeypatch.setattr(data_stage, "FUNDAMENTALS_STEP_BUDGET_S", 0.2)
    stub = stage_marketdata_stub()

    async def stall(*_args, **_kw):
        await asyncio.sleep(10)

    stub.GetHistoricalFundamentals = stall
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert (result.state, result.outcome, result.next_check_on) == ("unavailable", None, None)


async def test_an_unexpected_exception_is_swallowed_and_keeps_the_state():
    stub = stage_marketdata_stub(
        fundamentals=_stored(date(2026, 8, 10)), filings=ValueError("boom")
    )
    result = await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    assert (result.state, result.outcome, result.next_check_on) == ("fresh", None, None)


async def test_both_calls_carry_the_metadata_and_not_the_stage_caller():
    stub = stage_marketdata_stub(fundamentals=_stored(date(2026, 8, 10)), filings=_filings())
    await check_fundamentals(stub, list(META), "AAPL", S, _row(S))
    for method in ("GetHistoricalFundamentals", "BackfillFundamentals"):
        for _, _, metadata in stub.of(method):
            assert metadata == META
            assert "analysis-data-stage" not in str(metadata)
    (call,) = stub.of("BackfillFundamentals")
    assert call[1] == marketdata_pb2.BackfillFundamentalsRequest(symbols=["AAPL"])
    assert stub.BackfillFundamentals.await_args_list[0].kwargs["timeout"] == 120
