"""Feature 368 vendor-finality check (design.md § 9.4-9.6): the classifier and the finality job."""

import asyncio
import logging
from datetime import UTC, date, datetime, timedelta
from unittest.mock import AsyncMock

import grpc
import pytest
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.engine.job_graph import PermanentJobError, Succeeded
from app.jobs import data_stage
from app.jobs.data_stage import FINALITY_KIND, classify_finality, make_finality_handler
from tests import test_telemetry
from tests.conftest import StageJob, aio_rpc_error, stage_marketdata_stub
from tests.test_live_loop_telemetry import metric_sum

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
S2 = date(2026, 11, 30)
FINALITY = "analysis.data_stage.finality"


# 1. The classifier (design.md § 9.5), no database.


@pytest.mark.parametrize(
    ("captured", "refetched", "result"),
    [
        # @AC-51
        ((190.0, 191.0, 187.5, 190.0, 1_000_000), (190.0, 191.0, 187.5, 190.0, 1_000_000), "match"),
        # @AC-52
        (
            (190.0, 191.0, 187.5, 190.0, 1_000_000),
            (190.0, 191.0, 187.5, 190.40, 1_000_000),
            "drift",
        ),
        ((190.0, 191.0, 187.5, 190.0, 1_000_000), (190.0, 191.0, 187.5, 190.0, 1_050_000), "drift"),
        # @AC-53: a 2:1 split, then a cent-rounded dividend adjustment
        ((100.0, 104.0, 98.0, 102.0, 1_000_000), (50.0, 52.0, 49.0, 51.0, 2_000_000), "adjusted"),
        ((3.00, 3.05, 2.95, 3.00, 500_000), (2.99, 3.03, 2.94, 2.985, 500_000), "adjusted"),
        # close-only change with volume +2%; uniform rescale with volume moved 3%, not inversely
        ((190.0, 191.0, 187.5, 190.0, 1_000_000), (190.0, 191.0, 187.5, 190.4, 1_020_000), "drift"),
        ((100.0, 104.0, 98.0, 102.0, 1_000_000), (50.0, 52.0, 49.0, 51.0, 1_030_000), "drift"),
        # inside the match tolerances
        (
            (190.0, 191.0, 187.5, 190.0, 1_000_000),
            (190.0 * (1 + 5e-7), 191.0, 187.5 * (1 - 5e-7), 190.0, 1_009_000),
            "match",
        ),
        # the zero-value rule
        ((0.0, 1.0, 0.0, 0.5, 100), (0.0, 1.0, 0.0, 0.5, 100), "match"),
        ((0.0, 1.0, 0.0, 0.5, 100), (0.0, 1.0, 0.0, 0.51, 100), "drift"),
        ((0.0, 1.0, 0.0, 0.5, 100), (0.01, 1.0, 0.0, 0.5, 100), "drift"),
        ((10.0, 11.0, 9.5, 10.5, 0), (10.0, 11.0, 9.5, 10.5, 5), "drift"),
        ((10.0, 11.0, 9.5, 10.5, 0), (10.0, 11.0, 9.5, 10.5, 0), "match"),
        # no re-fetched bar
        ((190.0, 191.0, 187.5, 190.0, 1_000_000), None, "unavailable"),
    ],
)
def test_classify_finality(captured, refetched, result):
    assert classify_finality(captured, refetched) == result


# 2. The finality job (design.md § 9.4, § 9.6), against PostgreSQL.


def _ts(dt):
    t = Timestamp()
    t.FromDatetime(dt)
    return t


def _day_bounds(session):
    start = datetime(session.year, session.month, session.day, 5, tzinfo=UTC)
    return start, start + timedelta(days=1) - timedelta(seconds=1)


CAPTURED = (188.0, 191.0, 187.5, 190.0, 1_000_000)


async def _seed_run(pool, session=S):
    day_start, day_end = _day_bounds(session)
    await pool.execute(
        "INSERT INTO analysis.data_stage_runs (session_date, closed_at, day_start, day_end, "
        "delay_minutes, pass, pass_created_at, done_at) "
        "VALUES ($1, $2, $3, $4, 30, 1, now(), now())",
        session,
        datetime(session.year, session.month, session.day, 21, tzinfo=UTC),
        day_start,
        day_end,
    )


async def _seed_bars(pool, symbols, session=S, values=CAPTURED):
    await pool.executemany(
        "INSERT INTO analysis.symbol_bar (symbol, session_date, run_id, open, high, low, close, "
        "volume) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
        [(s, session, f"data_stage:{session}#1", *values) for s in symbols],
    )


def _symbols(n):
    return [f"S{i:04d}" for i in range(n)]


def _backfill(request, values=CAPTURED, outcome=None):
    symbol = request.symbols[0]
    o, h, low, c, v = values
    resp = marketdata_pb2.BackfillBarsResponse(
        bars=[
            marketdata_pb2.Bar(time=request.range.start, open=o, high=h, low=low, close=c, volume=v)
        ]
        if outcome is None
        else []
    )
    if outcome is not None:
        resp.symbol_results.add(symbol=symbol, outcome=outcome)
    return resp


def _job(pool, session=S):
    epoch = session if isinstance(session, str) else session.isoformat()
    return StageJob(
        pool,
        kind=FINALITY_KIND,
        subject="global",
        epoch=epoch,
        run_id=f"data_stage_finality:{epoch}",
    )


async def _run(pool, stub, session=S):
    return await make_finality_handler(marketdata=stub)(_job(pool, session))


async def _finality(pool, session=S):
    rows = await pool.fetch(
        "SELECT * FROM analysis.data_stage_finality WHERE session_date = $1", session
    )
    return {r["symbol"]: r for r in rows}


def _called(stub):
    return [req.symbols[0] for _, req, _ in stub.of("BackfillBars")]


@pytest.mark.real_pg
async def test_ac57_fifty_rows_from_a_large_session_and_a_replay_counts_nothing(
    data_stage_pg, metric_reader
):
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, _symbols(1200))
    stub = stage_marketdata_stub(bars=_backfill)
    assert await _run(data_stage_pg, stub) == Succeeded()
    rows = await _finality(data_stage_pg)
    assert len(rows) == 50
    assert {r["result"] for r in rows.values()} == {"match"}
    first = _called(stub)
    assert sorted(first) == sorted(rows)
    assert metric_sum(metric_reader, FINALITY, result="match") == 50

    replay = stage_marketdata_stub(bars=_backfill)
    assert await _run(data_stage_pg, replay) == Succeeded()
    assert replay.calls == []
    assert len(await _finality(data_stage_pg)) == 50
    assert metric_sum(metric_reader, FINALITY, result="match") == 50

    await data_stage_pg.execute("DELETE FROM analysis.data_stage_finality")
    again = stage_marketdata_stub(bars=_backfill)
    assert await _run(data_stage_pg, again) == Succeeded()
    assert _called(again) == first


@pytest.mark.real_pg
async def test_ac57_a_small_session_checks_every_covered_symbol(data_stage_pg):
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, _symbols(12))
    await _seed_bars(data_stage_pg, ["NULLBAR"], values=(None,) * 5)
    stub = stage_marketdata_stub(bars=_backfill)
    assert await _run(data_stage_pg, stub) == Succeeded()
    assert sorted(_called(stub)) == _symbols(12)
    assert sorted(await _finality(data_stage_pg)) == _symbols(12)


@pytest.mark.real_pg
async def test_ac57_the_sample_rotates_across_sessions(data_stage_pg):
    for session in (S, S2):
        await _seed_run(data_stage_pg, session)
        await _seed_bars(data_stage_pg, _symbols(200), session)
    one = stage_marketdata_stub(bars=_backfill)
    two = stage_marketdata_stub(bars=_backfill)
    await _run(data_stage_pg, one, S)
    await _run(data_stage_pg, two, S2)
    assert len(_called(one)) == len(_called(two)) == 50
    assert set(_called(one)) != set(_called(two))


@pytest.mark.real_pg
async def test_an_empty_sample_succeeds_without_a_call(data_stage_pg):
    await _seed_run(data_stage_pg)
    stub = stage_marketdata_stub(bars=_backfill)
    assert await _run(data_stage_pg, stub) == Succeeded()
    assert stub.calls == []
    assert await _finality(data_stage_pg) == {}


@pytest.mark.real_pg
async def test_ac54_every_refetch_unavailable(data_stage_pg, metric_reader, caplog):
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, _symbols(50))
    stub = stage_marketdata_stub(bars=aio_rpc_error(grpc.StatusCode.UNAVAILABLE, "down"))
    with caplog.at_level(logging.WARNING):
        assert await _run(data_stage_pg, stub) == Succeeded()
    rows = await _finality(data_stage_pg)
    assert len(rows) == 50
    assert {r["result"] for r in rows.values()} == {"unavailable"}
    assert all(r["close"] is None and r["volume"] is None for r in rows.values())
    assert metric_sum(metric_reader, FINALITY, result="unavailable") == 50
    assert metric_sum(metric_reader, FINALITY, result="drift") == 0
    unavailable = [r for r in caplog.records if "data stage finality unavailable" in r.getMessage()]
    assert len(unavailable) == 1


@pytest.mark.real_pg
async def test_a_failed_or_empty_outcome_is_unavailable(data_stage_pg):
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, ["A", "B"])
    outcomes = {
        "A": common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED,
        "B": common_pb2.BACKFILL_SYMBOL_OUTCOME_EMPTY,
    }
    stub = stage_marketdata_stub(
        bars=lambda request: _backfill(request, outcome=outcomes[request.symbols[0]])
    )
    assert await _run(data_stage_pg, stub) == Succeeded()
    assert {s: r["result"] for s, r in (await _finality(data_stage_pg)).items()} == {
        "A": "unavailable",
        "B": "unavailable",
    }


@pytest.mark.real_pg
async def test_ac52_drift_is_counted_and_logged_and_changes_no_record(
    data_stage_pg, metric_reader, caplog
):
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, ["A", "B", "C"])
    await data_stage_pg.execute(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "final_outcome, latest_bar, bars_in_window, confirmed_gaps, fundamentals_state) "
        "SELECT symbol, session_date, run_id, 1, 'covered', 'written', session_date, 500, 0, "
        "'fresh' "
        "FROM analysis.symbol_bar"
    )
    before_bars = await data_stage_pg.fetch("SELECT * FROM analysis.symbol_bar ORDER BY symbol")
    before_cov = await data_stage_pg.fetch("SELECT * FROM analysis.symbol_coverage ORDER BY symbol")
    drifted = (188.0, 191.0, 187.5, 190.4, 1_000_000)
    stub = stage_marketdata_stub(
        bars=lambda request: _backfill(
            request, drifted if request.symbols[0] in ("A", "B") else CAPTURED
        )
    )
    with caplog.at_level(logging.WARNING):
        assert await _run(data_stage_pg, stub) == Succeeded()
    rows = await _finality(data_stage_pg)
    assert {s: r["result"] for s, r in rows.items()} == {"A": "drift", "B": "drift", "C": "match"}
    assert rows["A"]["close"] == 190.4
    assert metric_sum(metric_reader, FINALITY, result="drift") == 2
    drift_logs = [r for r in caplog.records if "data stage finality drift" in r.getMessage()]
    assert len(drift_logs) == 2
    assert not [r for r in caplog.records if "data stage finality unavailable" in r.getMessage()]
    assert (
        await data_stage_pg.fetch("SELECT * FROM analysis.symbol_bar ORDER BY symbol")
        == before_bars
    )
    assert (
        await data_stage_pg.fetch("SELECT * FROM analysis.symbol_coverage ORDER BY symbol")
        == before_cov
    )


@pytest.mark.real_pg
async def test_the_budget_marks_unreached_symbols_unavailable(data_stage_pg, monkeypatch):
    monkeypatch.setattr(data_stage, "FINALITY_BUDGET_S", 0.2)
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, _symbols(5))
    stub = stage_marketdata_stub()
    answered = []

    async def backfill(request, metadata=None, **_kw):
        stub.calls.append(("BackfillBars", request, list(metadata or ())))
        if answered:
            await asyncio.sleep(10)
        answered.append(request.symbols[0])
        return _backfill(request)

    stub.BackfillBars = AsyncMock(side_effect=backfill)
    assert await _run(data_stage_pg, stub) == Succeeded()
    rows = await _finality(data_stage_pg)
    assert len(rows) == 5
    assert rows[answered[0]]["result"] == "match"
    assert sorted(s for s, r in rows.items() if r["result"] == "unavailable") == sorted(
        set(_symbols(5)) - {answered[0]}
    )


@pytest.mark.real_pg
async def test_a_missing_run_row_or_a_malformed_epoch_is_permanent(data_stage_pg):
    stub = stage_marketdata_stub(bars=_backfill)
    with pytest.raises(PermanentJobError):
        await _run(data_stage_pg, stub)
    with pytest.raises(PermanentJobError):
        await _run(data_stage_pg, stub, "2026-11-27#1")
    assert stub.calls == []


@pytest.mark.real_pg
async def test_ac56_only_backfill_bars_with_return_bars_the_day_bounds_and_the_quiet_caller(
    data_stage_pg,
):
    await _seed_run(data_stage_pg)
    await _seed_bars(data_stage_pg, _symbols(3))
    stub = stage_marketdata_stub(bars=_backfill)
    assert await _run(data_stage_pg, stub) == Succeeded()
    day_start, day_end = _day_bounds(S)
    assert {m for m, _, _ in stub.calls} == {"BackfillBars"}
    traces = set()
    for _, request, metadata in stub.calls:
        assert request.return_bars
        assert request.timeframe_enum == common_pb2.Timeframe.TIMEFRAME_1DAY
        assert request.range.start.ToDatetime(tzinfo=UTC) == day_start
        assert request.range.end.ToDatetime(tzinfo=UTC) == day_end
        assert ("x-internal-caller", "analysis-data-stage") in metadata
        assert ("x-user-id", "system") in metadata
        traces.update(v for k, v in metadata if k == "x-trace-id")
    assert traces
    timeouts = [c.kwargs["timeout"] for c in stub.BackfillBars.await_args_list]
    assert timeouts == [30] * 3
