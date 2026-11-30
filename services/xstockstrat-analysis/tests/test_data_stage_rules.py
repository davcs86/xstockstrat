"""Feature 368 data job rules (design.md §§ 6, 8): pure functions, no database, no stub."""

from datetime import UTC, date, datetime, timedelta

import pytest
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.jobs.data_stage import (
    bar_verdict,
    captured_bar,
    coverage_window,
    filings_outcome_of,
    filings_weekday,
    first_check_on,
    fundamentals_state,
    holes_to_store,
    is_long_hole,
    next_check_after_call,
    shift,
    symbol_outcome,
    unconfirmed_gaps,
)

S = date(2026, 11, 27)


def _ts(dt):
    t = Timestamp()
    t.FromDatetime(dt)
    return t


def _gap(first, last):
    """A marketdata gap: NY midnight of the first missing session to NY noon of the last."""
    return common_pb2.TimeRange(
        start=_ts(datetime(first.year, first.month, first.day, 5, tzinfo=UTC)),
        end=_ts(datetime(last.year, last.month, last.day, 17, tzinfo=UTC)),
    )


def _bar(dt):
    return marketdata_pb2.Bar(symbol="AAPL", time=_ts(dt), close=1.0)


def _results(**outcomes):
    return marketdata_pb2.BackfillBarsResponse(
        symbol_results=[
            common_pb2.BackfillSymbolResult(symbol=s, outcome=o) for s, o in outcomes.items()
        ]
    )


def test_coverage_window_ends_at_the_session_close_and_spans_730_days():
    start, end = coverage_window(S)
    assert end == datetime(2026, 11, 27, 16, tzinfo=UTC)
    assert end - start == timedelta(days=730)


def test_ac8_a_gap_with_no_stored_run_is_unconfirmed_and_starts_the_history_range():
    u = unconfirmed_gaps([_gap(date(2026, 11, 23), date(2026, 11, 23))], S, [])
    assert u == [(date(2026, 11, 23), date(2026, 11, 23))]
    assert min(first for first, _ in u) == date(2026, 11, 23)


def test_ac24_a_gap_contained_by_a_stored_run_is_confirmed():
    gap = _gap(date(2026, 11, 12), date(2026, 11, 12))
    assert unconfirmed_gaps([gap], S, [(date(2026, 11, 12), date(2026, 11, 12))]) == []


def test_a_stored_run_that_only_overlaps_a_gap_leaves_it_unconfirmed():
    gap = _gap(date(2026, 11, 10), date(2026, 11, 13))
    stored = [(date(2026, 11, 12), date(2026, 11, 14))]
    assert unconfirmed_gaps([gap], S, stored) == [(date(2026, 11, 10), date(2026, 11, 13))]


def test_ac9_the_session_itself_is_never_a_gap_or_a_hole():
    only_s = _gap(S, S)
    assert unconfirmed_gaps([only_s], S, []) == []
    assert holes_to_store([only_s], date(2024, 11, 27), S) == []


def test_ac9_a_gap_running_through_the_session_is_clipped_to_the_day_before():
    through = _gap(date(2026, 11, 25), S)
    assert unconfirmed_gaps([through], S, []) == [(date(2026, 11, 25), date(2026, 11, 26))]


def test_a_62_day_head_gap_is_one_long_run_and_30_days_is_not_long():
    start = date(2026, 9, 1)
    holes = holes_to_store([_gap(start, start + timedelta(days=61))], start, S)
    assert holes == [(start, start + timedelta(days=61))]
    assert is_long_hole(*holes[0])
    assert not is_long_hole(start, start + timedelta(days=29))


def test_holes_are_clipped_to_the_history_range_and_empty_clips_are_dropped():
    history_start = date(2026, 11, 10)
    gaps = [
        _gap(date(2026, 11, 1), date(2026, 11, 5)),
        _gap(date(2026, 11, 8), date(2026, 11, 12)),
        _gap(date(2026, 11, 25), S),
    ]
    assert holes_to_store(gaps, history_start, S) == [
        (date(2026, 11, 10), date(2026, 11, 12)),
        (date(2026, 11, 25), date(2026, 11, 26)),
    ]


@pytest.mark.parametrize(
    ("outcome", "expected"),
    [
        (common_pb2.BACKFILL_SYMBOL_OUTCOME_EMPTY, "empty"),
        (common_pb2.BACKFILL_SYMBOL_OUTCOME_SKIPPED, "skipped"),
        (common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED, "failed"),
    ],
)
def test_symbol_outcome_maps_each_result_entry(outcome, expected):
    assert symbol_outcome(_results(AAPL=outcome), "AAPL") == expected
    assert filings_outcome_of(_results(AAPL=outcome), "AAPL") == expected


def test_a_symbol_with_no_result_entry_was_written():
    other = _results(MSFT=common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED)
    assert symbol_outcome(other, "AAPL") == "written"
    assert filings_outcome_of(other, "AAPL") == "written"


@pytest.mark.parametrize(
    ("final", "latest", "gaps", "contained_by", "expected"),
    [
        ("written", S, [], [], "covered"),
        (
            "written",
            S,
            [(date(2026, 11, 12), date(2026, 11, 12))],
            [(date(2026, 11, 12), date(2026, 11, 12))],
            "covered",
        ),
        ("written", S, [(date(2026, 11, 12), date(2026, 11, 12))], [], "no_vendor_data"),
        ("written", date(2026, 11, 26), [], [], "no_vendor_data"),
        ("empty", S, [], [], "no_vendor_data"),
        ("skipped", S, [], [], "no_vendor_data"),
    ],
)
def test_bar_verdict_table(final, latest, gaps, contained_by, expected):
    assert bar_verdict(final, latest, S, gaps, contained_by) == expected


def test_captured_bar_needs_exactly_one_bar_inside_the_day_bounds():
    day_start = datetime(2026, 11, 27, 5, tzinfo=UTC)
    day_end = datetime(2026, 11, 28, 4, 59, 59, tzinfo=UTC)
    inside = _bar(datetime(2026, 11, 27, 5, tzinfo=UTC))
    outside = _bar(datetime(2026, 11, 26, 5, tzinfo=UTC))
    assert captured_bar([outside, inside], day_start, day_end) is inside
    assert captured_bar([outside], day_start, day_end) is None
    assert captured_bar([], day_start, day_end) is None
    assert (
        captured_bar([inside, _bar(datetime(2026, 11, 27, 12, tzinfo=UTC))], day_start, day_end)
        is None
    )


def test_filings_weekday_is_a_stable_weekday():
    for symbol in ("AAPL", "MSFT", "BRK.B", "X"):
        w = filings_weekday(symbol)
        assert 0 <= w <= 4
        assert filings_weekday(symbol) == w


def test_shift_lands_on_the_weekday_within_six_days():
    monday = date(2026, 11, 23)
    for offset in range(7):
        d = monday + timedelta(days=offset)
        for w in range(5):
            shifted = shift(d, w)
            assert shifted.weekday() == w
            assert 0 <= (shifted - d).days <= 6


@pytest.mark.parametrize(
    ("p", "read_failed", "expected"),
    [
        (date(2026, 8, 10), False, "fresh"),  # @AC-12
        (date(2026, 5, 11), False, "stale"),  # @AC-22
        (date(2026, 5, 21), False, "fresh"),  # S − 190 d, the boundary
        (None, False, "unavailable"),  # @AC-28
        (date(2026, 8, 10), True, "unavailable"),
    ],
)
def test_fundamentals_state(p, read_failed, expected):
    assert fundamentals_state(p, S, read_failed) == expected


def test_ac11_the_first_check_is_105_days_after_the_period():
    due = date(2027, 2, 10)
    for w in range(5):
        first = first_check_on(date(2026, 10, 28), S, w)
        assert 0 <= (first - due).days <= 6


def test_an_overdue_or_empty_symbol_is_checked_from_the_session():
    for w in range(5):
        assert first_check_on(date(2026, 8, 10), S, w) == shift(S, w)
        assert first_check_on(None, S, w) == shift(S, w)


@pytest.mark.parametrize("outcome", ["error", "disabled"])
@pytest.mark.parametrize("p", [date(2026, 8, 10), date(2026, 5, 11)])  # @AC-12, @AC-22
def test_an_error_or_disabled_call_is_retried_after_a_week(p, outcome):
    for w in range(5):
        nxt = next_check_after_call(p, S, w, outcome)
        assert date(2026, 12, 4) <= nxt <= date(2026, 12, 10)


def test_ac27_a_call_that_found_no_new_filing_waits_a_week():
    for w in range(5):
        nxt = next_check_after_call(date(2026, 8, 10), S, w, "written")
        assert nxt >= date(2026, 12, 4)
        assert all(d < nxt for d in (date(2026, 11, 30) + timedelta(days=i) for i in range(4)))


def test_ac28_no_stored_filings_waits_four_weeks():
    for w in range(5):
        nxt = next_check_after_call(None, S, w, "empty")
        assert nxt >= date(2026, 12, 25)
        assert nxt > date(2026, 12, 24)


def test_a_fresh_not_overdue_symbol_is_next_checked_at_the_due_filing():
    for w in range(5):
        assert next_check_after_call(date(2026, 10, 28), S, w, "written") == shift(
            date(2026, 10, 28) + timedelta(days=105), w
        )
