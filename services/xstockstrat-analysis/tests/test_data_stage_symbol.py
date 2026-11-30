"""Feature 368 data job (design.md § 6 steps 0, 1, 8, 9): the records it writes."""

import asyncio
import inspect
import logging
from datetime import UTC, date, datetime, timedelta

import grpc
import pytest
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.engine.job_graph import PermanentJobError, Succeeded
from app.jobs.data_stage import SYMBOL_KIND, coverage_window, make_symbol_handler
from tests import test_telemetry
from tests.conftest import StageJob, aio_rpc_error, pipeline_pool, stage_marketdata_stub
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
EPOCH1 = "2026-11-27#1"
EMPTY = common_pb2.BACKFILL_SYMBOL_OUTCOME_EMPTY
SKIPPED = common_pb2.BACKFILL_SYMBOL_OUTCOME_SKIPPED
ALLOWED_RPCS = {
    "BackfillBars",
    "GetDataCoverage",
    "GetHistoricalFundamentals",
    "BackfillFundamentals",
}

_BUILT: list = []


@pytest.fixture(autouse=True)
def ac56_only_the_four_marketdata_rpcs():
    """@AC-56: every stub built in this file saw only the four data-stage RPCs."""
    _BUILT.clear()
    yield
    for stub in _BUILT:
        assert {m for m, _, _ in stub.calls} <= ALLOWED_RPCS


def _ts(dt):
    t = Timestamp()
    t.FromDatetime(dt)
    return t


def _ny_midnight(d):
    return datetime(d.year, d.month, d.day, 5, tzinfo=UTC)


def _day_bounds(session):
    start = _ny_midnight(session)
    return start, start + timedelta(days=1) - timedelta(seconds=1)


def _gap(first, last):
    return common_pb2.TimeRange(
        start=_ts(_ny_midnight(first)),
        end=_ts(datetime(last.year, last.month, last.day, 17, tzinfo=UTC)),
    )


def _cov(latest=S, gaps=(), earliest=date(2024, 11, 27), total=500):
    resp = marketdata_pb2.GetDataCoverageResponse(gaps=[_gap(*g) for g in gaps], bars_total=total)
    if latest is not None:
        resp.latest.CopyFrom(_ts(_ny_midnight(latest)))
        resp.earliest.CopyFrom(_ts(_ny_midnight(earliest)))
    return resp


def _backfill(symbol, outcome=None, bars=()):
    resp = marketdata_pb2.BackfillBarsResponse(bars=list(bars))
    if outcome is not None:
        resp.symbol_results.add(symbol=symbol, outcome=outcome)
    return resp


def _bar(session, close=190.0):
    return marketdata_pb2.Bar(
        time=_ts(_ny_midnight(session)), open=188.0, high=191.0, low=187.5, close=close, volume=10
    )


def _seq(*items):
    items = list(items)
    return lambda _request: items.pop(0) if len(items) > 1 else items[0]


def _bars(final, history=None):
    def answer(request):
        item = final if request.return_bars else history
        if isinstance(item, BaseException):
            raise item
        return item

    return answer


def _periods(*period_ends):
    def answer(request):
        if request.HasField("range_start"):
            since = request.range_start.ToDatetime(tzinfo=UTC).date()
            ends = [d for d in period_ends if d >= since]
        else:
            ends = sorted(period_ends)[:1]
        return marketdata_pb2.GetHistoricalFundamentalsResponse(
            periods=[
                marketdata_pb2.HistoricalFundamentalsPeriod(
                    period_end=_ts(datetime(d.year, d.month, d.day, tzinfo=UTC))
                )
                for d in ends
            ]
        )

    return answer


def _stub(*, bars, coverage, fundamentals=None, filings=None):
    stub = stage_marketdata_stub(
        bars=bars,
        coverage=coverage,
        fundamentals=fundamentals or _periods(date(2026, 10, 28)),
        filings=filings or marketdata_pb2.BackfillFundamentalsResponse(),
    )
    _BUILT.append(stub)
    return stub


def _complete(symbol="AAPL", session=S, close=190.0):
    return _stub(bars=_bars(_backfill(symbol, bars=[_bar(session, close)])), coverage=_cov(session))


async def _seed_run(pool, session=S, *, p=1, done=False):
    day_start, day_end = _day_bounds(session)
    await pool.execute(
        "INSERT INTO analysis.data_stage_runs (session_date, closed_at, day_start, day_end, "
        "delay_minutes, pass, pass_created_at, done_at) "
        "VALUES ($1, $2, $3, $4, 30, $5, now(), CASE WHEN $6 THEN now() END)",
        session,
        datetime(session.year, session.month, session.day, 21, tzinfo=UTC),
        day_start,
        day_end,
        p,
        done,
    )


def _job(pool, symbol="AAPL", epoch=EPOCH1, cls=StageJob):
    return cls(pool, kind=SYMBOL_KIND, subject=symbol, epoch=epoch, run_id=f"data_stage:{epoch}")


async def _run(pool, stub, symbol="AAPL", epoch=EPOCH1, cls=StageJob):
    return await make_symbol_handler(marketdata=stub)(_job(pool, symbol, epoch, cls))


async def _coverage_row(pool, symbol="AAPL", session=S):
    return await pool.fetchrow(
        "SELECT * FROM analysis.symbol_coverage WHERE symbol = $1 AND session_date = $2",
        symbol,
        session,
    )


async def _bar_rows(pool, symbol="AAPL"):
    return await pool.fetch("SELECT * FROM analysis.symbol_bar WHERE symbol = $1", symbol)


async def _holes(pool, symbol="AAPL"):
    rows = await pool.fetch(
        "SELECT first_session, last_session, confirmed_on FROM analysis.symbol_bar_hole "
        "WHERE symbol = $1 ORDER BY first_session",
        symbol,
    )
    return [tuple(r) for r in rows]


async def _filings_row(pool, symbol="AAPL"):
    return await pool.fetchrow(
        "SELECT * FROM analysis.symbol_filings_check WHERE symbol = $1", symbol
    )


# 1. Bar records.


async def test_ac6_a_complete_history_writes_a_covered_row_and_the_bar(data_stage_pg):
    await _seed_run(data_stage_pg)
    assert await _run(data_stage_pg, _complete()) == Succeeded()
    row = await _coverage_row(data_stage_pg)
    assert row["bar_verdict"] == "covered"
    assert row["run_id"] == "data_stage:2026-11-27#1"
    assert row["pass"] == 1
    assert row["final_outcome"] == "written"
    assert row["history_outcome"] is None
    assert row["latest_bar"] == S
    assert row["bars_in_window"] == 500
    assert row["confirmed_gaps"] == 0
    (bar,) = await _bar_rows(data_stage_pg)
    assert bar["close"] == 190.0
    assert bar["run_id"] == "data_stage:2026-11-27#1"


async def test_ac7_a_stale_tail_is_covered_after_the_history_fetch(data_stage_pg):
    await _seed_run(data_stage_pg)
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)]), _backfill("AAPL")),
        coverage=_seq(_cov(date(2026, 11, 24), [(date(2026, 11, 25), S)]), _cov()),
    )
    await _run(data_stage_pg, stub)
    row = await _coverage_row(data_stage_pg)
    assert (row["bar_verdict"], row["history_outcome"]) == ("covered", "written")
    assert len(await _bar_rows(data_stage_pg)) == 1


@pytest.mark.parametrize(
    ("first_cov", "stored"),
    [
        ([(date(2026, 11, 23), date(2026, 11, 23))], []),  # @AC-8, history fills it
        ([], []),  # @AC-17, the holiday is no gap
        ([(date(2026, 11, 12), date(2026, 11, 12))], [(date(2026, 11, 12), date(2026, 11, 12))]),
    ],
)
async def test_ac8_ac17_ac24_the_stored_verdict_is_covered(data_stage_pg, first_cov, stored):
    await _seed_run(data_stage_pg)
    for first, last in stored:
        await data_stage_pg.execute(
            "INSERT INTO analysis.symbol_bar_hole VALUES ('AAPL', $1, $2, $3)", first, last, S
        )
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)]), _backfill("AAPL")),
        coverage=_seq(_cov(gaps=first_cov), _cov(gaps=stored)),
    )
    await _run(data_stage_pg, stub)
    assert (await _coverage_row(data_stage_pg))["bar_verdict"] == "covered"


async def test_ac9_no_vendor_bars_writes_no_bar_and_no_hole_on_the_session(data_stage_pg):
    await _seed_run(data_stage_pg)
    cov_start = coverage_window(S)[0].date()
    empty = _cov(None, [(cov_start, S)], total=0)
    stub = _stub(
        bars=_bars(_backfill("AAPL", EMPTY), _backfill("AAPL", EMPTY)), coverage=_seq(empty, empty)
    )
    await _run(data_stage_pg, stub)
    assert (await _coverage_row(data_stage_pg))["bar_verdict"] == "no_vendor_data"
    assert await _bar_rows(data_stage_pg) == []
    assert not any(first <= S <= last for first, last, _ in await _holes(data_stage_pg))


@pytest.mark.parametrize(
    "final",
    [_backfill("AAPL", SKIPPED), _backfill("AAPL", EMPTY)],  # @AC-23, @AC-25
)
async def test_ac23_ac25_no_vendor_data_writes_no_bar(data_stage_pg, final):
    await _seed_run(data_stage_pg)
    await _run(data_stage_pg, _stub(bars=_bars(final), coverage=_cov()))
    assert (await _coverage_row(data_stage_pg))["bar_verdict"] == "no_vendor_data"
    assert await _bar_rows(data_stage_pg) == []


async def test_a_covered_verdict_with_nothing_captured_writes_a_null_bar(data_stage_pg):
    await _seed_run(data_stage_pg)
    await _run(data_stage_pg, _stub(bars=_bars(_backfill("AAPL")), coverage=_cov()))
    (bar,) = await _bar_rows(data_stage_pg)
    assert [bar[c] for c in ("open", "high", "low", "close", "volume")] == [None] * 5


async def test_ac42_a_long_hole_is_stored_counted_and_logged(data_stage_pg, metric_reader, caplog):
    await _seed_run(data_stage_pg)
    hole = (date(2026, 9, 1), date(2026, 10, 30))
    stub = _stub(
        bars=_bars(_backfill("TINY", bars=[_bar(S)]), _backfill("TINY", EMPTY)),
        coverage=_seq(_cov(gaps=[hole]), _cov(gaps=[hole])),
    )
    with caplog.at_level(logging.WARNING):
        await _run(data_stage_pg, stub, "TINY")
    assert any("data stage: long hole confirmed" in r.getMessage() for r in caplog.records)
    assert metric_sum(metric_reader, "analysis.data_stage.holes_confirmed", kind="long") == 1
    assert await _holes(data_stage_pg, "TINY") == [(*hole, S)]
    assert (await _coverage_row(data_stage_pg, "TINY"))["confirmed_gaps"] == 1


async def test_the_hole_replace_keeps_runs_outside_the_history_range(data_stage_pg):
    await _seed_run(data_stage_pg)
    outside = (date(2026, 6, 1), date(2026, 6, 2))
    filled = (date(2026, 11, 10), date(2026, 11, 10))
    beyond = (date(2026, 11, 4), date(2026, 12, 1))  # not inside [history start, S − 1]
    for first, last in (outside, filled):
        await data_stage_pg.execute(
            "INSERT INTO analysis.symbol_bar_hole VALUES ('AAPL', $1, $2, $3)", first, last, S
        )
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_bar_hole VALUES ('AAPL', $1, $2, $3)",
        *beyond,
        date(2026, 12, 2),
    )
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)]), _backfill("AAPL", EMPTY)),
        coverage=_seq(
            _cov(gaps=[outside, (date(2026, 11, 3), date(2026, 11, 5)), filled]),
            _cov(gaps=[outside, (date(2026, 11, 3), date(2026, 11, 6))]),
        ),
    )
    await _run(data_stage_pg, stub)
    assert await _holes(data_stage_pg) == [
        (*outside, S),
        (date(2026, 11, 3), date(2026, 11, 6), S),
        (*beyond, date(2026, 12, 2)),
    ]
    assert (await _coverage_row(data_stage_pg))["bar_verdict"] == "covered"


async def test_a_hole_upsert_keeps_the_greater_last_session_and_confirmed_on(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_bar_hole VALUES ('AAPL', $1, $2, $3)",
        date(2026, 11, 3),
        date(2026, 12, 1),
        date(2026, 12, 2),
    )
    gap = (date(2026, 11, 2), date(2026, 11, 6))
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)]), _backfill("AAPL", EMPTY)),
        coverage=_seq(_cov(gaps=[gap]), _cov(gaps=[(date(2026, 11, 3), date(2026, 11, 6))])),
    )
    await _run(data_stage_pg, stub)
    assert await _holes(data_stage_pg) == [
        (date(2026, 11, 3), date(2026, 12, 1), date(2026, 12, 2))
    ]


# 2. The write block.


async def test_ac66_a_concurrent_writer_wins_and_nothing_else_is_written(data_stage_pg, local_pg):
    await _seed_run(data_stage_pg)
    other = await pipeline_pool(local_pg, size=1)
    try:
        conn = await other.acquire()
        tx = conn.transaction()
        await tx.start()
        await conn.execute(
            "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, "
            "bar_verdict, bars_in_window, confirmed_gaps, final_outcome, fundamentals_state) "
            "VALUES ('AAPL', $1, 'winner', 1, 'covered', 1, 0, 'written', 'fresh')",
            S,
        )
        await conn.execute(
            "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)",
            date(2027, 1, 4),
        )
        hole = (date(2026, 11, 23), date(2026, 11, 23))
        stub = _stub(
            bars=_bars(_backfill("AAPL", bars=[_bar(S)]), _backfill("AAPL", EMPTY)),
            coverage=_seq(_cov(gaps=[hole]), _cov(gaps=[hole])),
        )
        loser = asyncio.create_task(_run(data_stage_pg, stub))
        for _ in range(100):
            waiting = await data_stage_pg.fetchval(
                "SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'"
            )
            if waiting:
                break
            await asyncio.sleep(0.05)
        assert waiting
        await tx.commit()
        await other.release(conn)
        assert await loser == Succeeded()
    finally:
        await other.close()
    assert (await _coverage_row(data_stage_pg))["run_id"] == "winner"
    assert await data_stage_pg.fetchval("SELECT count(*) FROM analysis.symbol_coverage") == 1
    assert await _holes(data_stage_pg) == []
    assert (await _filings_row(data_stage_pg))["next_check_on"] == date(2027, 1, 4)
    assert await _bar_rows(data_stage_pg) == []


@pytest.mark.parametrize(
    "change",
    [
        "UPDATE analysis.data_stage_runs SET done_at = now()",
        "UPDATE analysis.data_stage_runs SET pass = 2, pass_created_at = now()",
    ],
)
async def test_a_run_row_changed_before_the_write_supersedes_the_job(data_stage_pg, change):
    await _seed_run(data_stage_pg)

    class ChangedAfterRead(StageJob):
        async def after_block(self):
            if len(self.blocks) == 1:
                await self.pool.execute(change)

    assert await _run(data_stage_pg, _complete(), cls=ChangedAfterRead) == Succeeded()
    assert await _coverage_row(data_stage_pg) is None
    assert await _bar_rows(data_stage_pg) == []
    assert await _filings_row(data_stage_pg) is None


async def test_a_missing_run_row_or_a_malformed_epoch_is_permanent(data_stage_pg):
    with pytest.raises(PermanentJobError):
        await _run(data_stage_pg, _complete())
    with pytest.raises(PermanentJobError):
        await _run(data_stage_pg, _complete(), epoch="2026-11-27")


# 3. Fundamentals, as stored.


async def test_ac11_only_the_due_symbol_is_refreshed(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    for symbol in ("AAPL", "MSFT"):
        stub = _stub(
            bars=_bars(_backfill(symbol, bars=[_bar(S)])),
            coverage=_cov(),
            fundamentals=_periods(date(2026, 10, 28)),
        )
        await _run(data_stage_pg, stub, symbol)
        assert len(stub.of("BackfillFundamentals")) == (1 if symbol == "AAPL" else 0)
    assert (await _filings_row(data_stage_pg))["last_checked_on"] == S
    msft = await _filings_row(data_stage_pg, "MSFT")
    assert 0 <= (msft["next_check_on"] - date(2027, 2, 10)).days <= 6
    assert msft["last_checked_on"] is None


async def test_ac12_an_unavailable_refresh_still_covers_the_symbol(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)])),
        coverage=_cov(),
        fundamentals=_periods(date(2026, 8, 10)),
        filings=aio_rpc_error(grpc.StatusCode.UNAVAILABLE),
    )
    assert await _run(data_stage_pg, stub) == Succeeded()
    row = await _coverage_row(data_stage_pg)
    assert (row["bar_verdict"], row["fundamentals_state"]) == ("covered", "fresh")
    filings = await _filings_row(data_stage_pg)
    assert filings["last_outcome"] == "error"
    assert date(2026, 12, 4) <= filings["next_check_on"] <= date(2026, 12, 10)
    assert len(await _bar_rows(data_stage_pg)) == 1


async def test_ac22_a_disabled_refresh_on_a_stale_symbol(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)])),
        coverage=_cov(),
        fundamentals=_periods(date(2026, 5, 11)),
        filings=aio_rpc_error(grpc.StatusCode.FAILED_PRECONDITION),
    )
    await _run(data_stage_pg, stub)
    assert (await _coverage_row(data_stage_pg))["fundamentals_state"] == "stale"
    filings = await _filings_row(data_stage_pg)
    assert filings["last_outcome"] == "disabled"
    assert date(2026, 12, 4) <= filings["next_check_on"] <= date(2026, 12, 10)


async def _later_sessions(pool, sessions, fundamentals):
    calls, states = 0, []
    for session in sessions:
        await _seed_run(pool, session)
        stub = _stub(
            bars=_bars(_backfill("AAPL", bars=[_bar(session)])),
            coverage=_cov(session),
            fundamentals=fundamentals,
        )
        await _run(pool, stub, epoch=f"{session.isoformat()}#1")
        calls += len(stub.of("BackfillFundamentals"))
        states.append((await _coverage_row(pool, session=session))["fundamentals_state"])
    return calls, states


async def test_ac27_no_new_filing_means_no_call_for_a_week(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    await _run(
        data_stage_pg,
        _stub(
            bars=_bars(_backfill("AAPL", bars=[_bar(S)])),
            coverage=_cov(),
            fundamentals=_periods(date(2026, 8, 10)),
        ),
    )
    sessions = [date(2026, 11, 30) + timedelta(days=i) for i in range(4)]
    calls, _ = await _later_sessions(data_stage_pg, sessions, _periods(date(2026, 8, 10)))
    assert calls == 0


async def test_ac28_no_stored_filings_means_no_call_for_four_weeks(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    empty = marketdata_pb2.BackfillFundamentalsResponse()
    empty.symbol_results.add(symbol="AAPL", outcome=EMPTY)
    first = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)])),
        coverage=_cov(),
        fundamentals=_periods(),
        filings=empty,
    )
    await _run(data_stage_pg, first)
    assert len(first.of("BackfillFundamentals")) == 1
    sessions = [S + timedelta(days=i) for i in range(1, 28)]  # through 2026-12-24
    calls, states = await _later_sessions(data_stage_pg, sessions, _periods())
    assert calls == 0
    assert (await _coverage_row(data_stage_pg))["fundamentals_state"] == "unavailable"
    assert set(states) == {"unavailable"}


async def test_a_filings_row_that_is_not_due_is_untouched(data_stage_pg):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check VALUES ('AAPL', $1, $2, 'written')",
        date(2026, 12, 9),
        date(2026, 11, 20),
    )
    before = dict(await _filings_row(data_stage_pg))
    await _run(data_stage_pg, _complete())
    assert dict(await _filings_row(data_stage_pg)) == before


# 4. Telemetry.


async def test_ac20_the_records_and_the_telemetry_agree(data_stage_pg, metric_reader):
    await _seed_run(data_stage_pg)
    tail = [(date(2026, 11, 25), S)]
    cases = {
        "AAPL": _complete("AAPL"),
        "MSFT": _complete("MSFT"),
        "NVDA": _stub(
            bars=_bars(_backfill("NVDA", bars=[_bar(S)]), _backfill("NVDA")),
            coverage=_seq(_cov(date(2026, 11, 24), tail), _cov()),
        ),
        "TINY": _stub(
            bars=_bars(_backfill("TINY", bars=[_bar(S)]), _backfill("TINY", SKIPPED)),
            coverage=_seq(_cov(date(2026, 11, 24), tail), _cov(date(2026, 11, 24), tail)),
        ),
    }
    for symbol, stub in cases.items():
        await _run(data_stage_pg, stub, symbol)
    counts = dict(
        await data_stage_pg.fetch(
            "SELECT bar_verdict, count(*) FROM analysis.symbol_coverage GROUP BY bar_verdict"
        )
    )
    assert counts == {"covered": 3, "no_vendor_data": 1}
    assert metric_sum(metric_reader, "analysis.data_stage.symbols", verdict="covered") == 3
    assert metric_sum(metric_reader, "analysis.data_stage.symbols", verdict="no_vendor_data") == 1
    assert metric_sum(metric_reader, "analysis.data_stage.backfills", kind="history") == 2
    assert metric_sum(metric_reader, "analysis.data_stage.backfills", kind="final") == 4
    assert metric_sum(metric_reader, "analysis.data_stage.fundamentals") == 4


async def test_filings_telemetry_counts_one_outcome_per_call(data_stage_pg, metric_reader):
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    await _run(data_stage_pg, _complete("AAPL"))
    await _run(data_stage_pg, _complete("MSFT"), "MSFT")
    assert metric_sum(metric_reader, "analysis.data_stage.filings") == 1
    assert metric_sum(metric_reader, "analysis.data_stage.filings", outcome="written") == 1
    assert metric_sum(metric_reader, "analysis.data_stage.fundamentals", state="fresh") == 2


# 5. Replays, superseded jobs, fetch failures and the pass budget (Steps 32+33).

DEFERRED = "analysis.data_stage.fetch_deferred"
UNAVAILABLE = grpc.StatusCode.UNAVAILABLE


def _attempt(pool, *, attempts, epoch=EPOCH1, symbol="AAPL"):
    return StageJob(
        pool, kind=SYMBOL_KIND, subject=symbol, epoch=epoch, run_id="r", attempts=attempts
    )


async def _overrun(pool, minutes):
    await pool.execute(
        "UPDATE analysis.data_stage_runs SET pass_created_at = now() - make_interval(mins => $1)",
        minutes,
    )


async def test_ac15_a_covered_symbol_is_not_fetched_again(data_stage_pg):
    await _seed_run(data_stage_pg)
    await _run(data_stage_pg, _complete())
    before = (
        dict(await _coverage_row(data_stage_pg)),
        [dict(r) for r in await _bar_rows(data_stage_pg)],
    )
    again = _complete(close=200.0)
    assert await _run(data_stage_pg, again) == Succeeded()
    assert again.of("BackfillBars") == []
    after = (
        dict(await _coverage_row(data_stage_pg)),
        [dict(r) for r in await _bar_rows(data_stage_pg)],
    )
    assert after == before


async def test_ac33_a_recorded_no_vendor_data_is_not_fetched_again(data_stage_pg):
    await _seed_run(data_stage_pg)
    await _run(data_stage_pg, _stub(bars=_bars(_backfill("AAPL", EMPTY)), coverage=_cov()))
    again = _complete()
    await _run(data_stage_pg, again)
    assert again.of("BackfillBars") == []
    assert await data_stage_pg.fetchval("SELECT count(*) FROM analysis.symbol_coverage") == 1


@pytest.mark.parametrize("seed", [{"p": 1, "done": True}, {"p": 2}])
async def test_ac63_a_done_or_advanced_run_supersedes_the_job(data_stage_pg, caplog, seed):
    await _seed_run(data_stage_pg, **seed)
    stub = _complete()
    with caplog.at_level(logging.INFO):
        assert await _run(data_stage_pg, stub) == Succeeded()
    assert stub.calls == []
    assert any("data stage job superseded" in r.getMessage() for r in caplog.records)
    assert await _coverage_row(data_stage_pg) is None
    assert await _bar_rows(data_stage_pg) == []


async def test_a_replay_counts_nothing_twice(data_stage_pg, metric_reader):
    await _seed_run(data_stage_pg)
    await _run(data_stage_pg, _complete())
    await _run(data_stage_pg, _complete())
    assert metric_sum(metric_reader, "analysis.data_stage.symbols") == 1
    assert metric_sum(metric_reader, "analysis.data_stage.backfills") == 1


def _failing(kind):
    """A stub whose bars fetch fails ``kind`` on the final call."""
    if kind == "rpc":
        return _stub(bars=aio_rpc_error(UNAVAILABLE), coverage=_cov())
    if kind == "deadline":
        return _stub(bars=aio_rpc_error(grpc.StatusCode.DEADLINE_EXCEEDED), coverage=_cov())
    if kind == "coverage":
        return _stub(
            bars=_bars(_backfill("AAPL", bars=[_bar(S)])), coverage=aio_rpc_error(UNAVAILABLE)
        )
    return _stub(
        bars=_bars(_backfill("AAPL", common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED)), coverage=_cov()
    )


@pytest.mark.parametrize(
    ("kind", "reason"),
    [("rpc", "rpc"), ("deadline", "rpc"), ("coverage", "rpc"), ("symbol", "symbol")],
)
async def test_ac46_a_fetch_failure_retries_then_defers(data_stage_pg, metric_reader, kind, reason):
    await _seed_run(data_stage_pg)
    handler = make_symbol_handler(marketdata=_failing(kind))
    with pytest.raises(Exception) as raised:
        await handler(_attempt(data_stage_pg, attempts=1))
    assert not isinstance(raised.value, PermanentJobError)
    handler = make_symbol_handler(marketdata=_failing(kind))
    assert await handler(_attempt(data_stage_pg, attempts=2)) == Succeeded()
    assert await _coverage_row(data_stage_pg) is None
    assert metric_sum(metric_reader, DEFERRED, reason=reason) == 1


async def test_ac10_the_last_pass_records_fetch_failed(data_stage_pg, metric_reader):
    await _seed_run(data_stage_pg, p=4)
    stub = _stub(
        bars=aio_rpc_error(UNAVAILABLE), coverage=_cov(), fundamentals=_periods(date(2026, 5, 11))
    )
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ('AAPL', $1)", S
    )
    handler = make_symbol_handler(marketdata=stub)
    assert await handler(_attempt(data_stage_pg, attempts=2, epoch="2026-11-27#4")) == Succeeded()
    row = await _coverage_row(data_stage_pg)
    assert (row["bar_verdict"], row["fail_reason"], row["pass"]) == ("fetch_failed", "rpc", 4)
    assert row["fundamentals_state"] == "stale"
    assert (row["final_outcome"], row["history_outcome"]) == (None, None)
    assert await _bar_rows(data_stage_pg) == []
    assert await _holes(data_stage_pg) == []
    assert stub.of("BackfillFundamentals") == []
    assert (await _filings_row(data_stage_pg))["last_checked_on"] is None
    assert metric_sum(metric_reader, "analysis.data_stage.symbols", verdict="fetch_failed") == 1


async def test_the_last_pass_keeps_the_outcomes_seen_before_a_history_failure(data_stage_pg):
    await _seed_run(data_stage_pg, p=4)
    stub = _stub(
        bars=_bars(_backfill("AAPL", bars=[_bar(S)]), aio_rpc_error(UNAVAILABLE)),
        coverage=_cov(gaps=[(date(2026, 11, 23), date(2026, 11, 23))]),
    )
    await make_symbol_handler(marketdata=stub)(
        _attempt(data_stage_pg, attempts=2, epoch="2026-11-27#4")
    )
    row = await _coverage_row(data_stage_pg)
    assert (row["final_outcome"], row["history_outcome"]) == ("written", None)
    assert row["bar_verdict"] == "fetch_failed"


async def test_invalid_argument_is_permanent_and_other_errors_propagate(data_stage_pg):
    await _seed_run(data_stage_pg)
    bad = _stub(bars=aio_rpc_error(grpc.StatusCode.INVALID_ARGUMENT), coverage=_cov())
    with pytest.raises(PermanentJobError):
        await make_symbol_handler(marketdata=bad)(_attempt(data_stage_pg, attempts=1))
    for attempts in (1, 2):
        boom = _stub(bars=ValueError("boom"), coverage=_cov())
        with pytest.raises(ValueError, match="boom"):
            await make_symbol_handler(marketdata=boom)(_attempt(data_stage_pg, attempts=attempts))
    assert await _coverage_row(data_stage_pg) is None


async def test_ac59_an_over_budget_pass_defers_without_a_call(data_stage_pg, metric_reader):
    await _seed_run(data_stage_pg)
    await _overrun(data_stage_pg, 31)
    stub = _complete()
    assert await make_symbol_handler(marketdata=stub)(_attempt(data_stage_pg, attempts=1)) == (
        Succeeded()
    )
    assert stub.calls == []
    assert await _coverage_row(data_stage_pg) is None
    assert metric_sum(metric_reader, DEFERRED, reason="budget") == 1


async def test_ac60_an_over_budget_last_pass_records_fetch_failed(data_stage_pg):
    await _seed_run(data_stage_pg, p=4)
    await _overrun(data_stage_pg, 31)
    stub = _complete()
    await make_symbol_handler(marketdata=stub)(
        _attempt(data_stage_pg, attempts=1, epoch="2026-11-27#4")
    )
    assert stub.calls == []
    row = await _coverage_row(data_stage_pg)
    assert (row["bar_verdict"], row["fail_reason"]) == ("fetch_failed", "budget")
    assert row["fundamentals_state"] == "unavailable"


async def test_a_pass_within_its_budget_fetches_as_usual(data_stage_pg):
    await _seed_run(data_stage_pg)
    await _overrun(data_stage_pg, 29)
    await _run(data_stage_pg, _complete())
    assert (await _coverage_row(data_stage_pg))["bar_verdict"] == "covered"


async def test_ac38_the_handler_reads_no_setting(data_stage_pg):
    assert list(inspect.signature(make_symbol_handler).parameters) == ["marketdata"]
    await _seed_run(data_stage_pg)
    await data_stage_pg.execute("UPDATE analysis.data_stage_runs SET delay_minutes = 30")
    assert await _run(data_stage_pg, _complete()) == Succeeded()
    assert (await _coverage_row(data_stage_pg))["bar_verdict"] == "covered"
