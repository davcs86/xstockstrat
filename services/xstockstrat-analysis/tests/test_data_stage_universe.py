"""Feature 368 universe job (design.md § 4): snapshot, attempt policy, retention and park."""

import asyncio
import inspect
import json
import logging
from datetime import date
from unittest.mock import AsyncMock

import grpc
import pytest
from gen.common.v1 import common_pb2
from gen.ingest.v1 import ingest_pb2
from gen.portfolio.v1 import portfolio_pb2

from app.engine.job_graph import JobGraphSettings, PermanentJobError, Succeeded, WaitOn
from app.jobs import data_stage
from app.jobs.data_stage import SHARD_KIND, UNIVERSE_KIND, make_universe_handler
from tests import test_telemetry
from tests.conftest import RecordingStub, StageJob, aio_rpc_error, snapshot_watcher
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
EPOCH1 = "2026-11-27#1"
EPOCH2 = "2026-11-27#2"


def _settings(**values):
    return JobGraphSettings(snapshot_watcher(**values))


class _Routed(RecordingStub):
    """A RecordingStub whose responses are routed by the call's ``x-user-id``: ``routes`` maps a
    method to ``fn(user, request)`` returning a value, an exception or an awaitable."""

    def __init__(self, routes):
        super().__init__()
        self._routes = routes

    def __getattr__(self, name):
        if name.startswith("_"):
            raise AttributeError(name)

        async def _call(request, metadata=None, **_kw):
            md = list(metadata or ())
            self.calls.append((name, request, md))
            out = self._routes[name](dict(md).get("x-user-id"), request)
            if inspect.isawaitable(out):
                out = await out
            if isinstance(out, BaseException):
                raise out
            return out

        mock = AsyncMock(side_effect=_call)
        setattr(self, name, mock)
        return mock


def _positions(*symbols):
    return portfolio_pb2.ListPositionsResponse(
        positions=[portfolio_pb2.Position(symbol=s) for s in symbols],
        page=common_pb2.PageResponse(),
    )


def _watchlists(*symbols):
    return portfolio_pb2.ListWatchlistsResponse(
        watchlists=[
            portfolio_pb2.Watchlist(
                bindings=[portfolio_pb2.WatchlistBinding(symbol=s) for s in symbols]
            )
        ],
        page=common_pb2.PageResponse(),
    )


def _signals(*symbols):
    return ingest_pb2.QuerySignalsResponse(
        signals=[ingest_pb2.ExternalSignal(symbol=s) for s in symbols],
        page=common_pb2.PageResponse(),
    )


def _doubles(held=None, watch=None, own=None, system=()):
    """Portfolio and ingest doubles from per-user symbol maps; a value may be an exception."""
    held, watch, own = held or {}, watch or {}, own or {}

    def pick(table, user, build):
        v = table.get(user, ())
        return v if isinstance(v, BaseException) else build(*v)

    portfolio = _Routed(
        {
            "ListPositions": lambda u, r: pick(held, r.user_id, _positions),
            "ListWatchlists": lambda u, r: pick(watch, u, _watchlists),
        }
    )

    def query(u, r):
        if r.scope == ingest_pb2.SIGNAL_SCOPE_SYSTEM:
            return system if isinstance(system, BaseException) else _signals(*system)
        return pick(own, u, _signals)

    ingest = _Routed({"QuerySignals": query})
    return portfolio, ingest


def _down():
    return aio_rpc_error(grpc.StatusCode.UNAVAILABLE, "down")


async def _strategy(pool, user, sid, *, active=True, definition=None):
    await pool.execute(
        "INSERT INTO analysis.strategies (user_id, strategy_id, display_name, active, "
        "definition_json) VALUES ($1, $2, $2, $3, $4::jsonb)",
        user,
        sid,
        active,
        json.dumps(definition if definition is not None else {}),
    )


def _bench(symbol):
    return {"components": [{"ref_name": "b", "source_symbol": symbol}]}


def _job(pool, *, epoch=EPOCH1, attempts=1, **kw):
    return StageJob(
        pool, kind=UNIVERSE_KIND, subject="global", epoch=epoch, attempts=attempts, **kw
    )


async def _run(pool, portfolio, ingest, settings=None, **job_kw):
    job = _job(pool, **job_kw)
    handler = make_universe_handler(settings or _settings(), portfolio=portfolio, ingest=ingest)
    return await handler(job), job


async def _universe(pool, session=S):
    rows = await pool.fetch(
        "SELECT user_id, symbol, held FROM analysis.data_stage_universe WHERE session_date = $1",
        session,
    )
    return {(r["user_id"], r["symbol"], r["held"]) for r in rows}


async def _users(pool, session=S):
    rows = await pool.fetch(
        "SELECT user_id, snapshotted, failed_source, symbol_count FROM analysis.data_stage_users "
        "WHERE session_date = $1",
        session,
    )
    return {r["user_id"]: (r["snapshotted"], r["failed_source"], r["symbol_count"]) for r in rows}


async def _view(pool, user, session=S):
    """A user's universe: their own rows union the `system` rows."""
    rows = await pool.fetch(
        "SELECT DISTINCT symbol FROM analysis.data_stage_universe "
        "WHERE session_date = $1 AND user_id IN ($2, 'system')",
        session,
        user,
    )
    return {r["symbol"] for r in rows}


async def test_ac1_the_snapshot_lists_held_watchlist_and_own_signal_symbols(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(
        held={"u1": ["AAPL"]}, watch={"u1": ["MSFT", "AAPL"]}, own={"u1": ["NVDA"]}
    )
    out, _ = await _run(pool, portfolio, ingest)
    assert await _universe(pool) == {
        ("u1", "AAPL", True),
        ("u1", "MSFT", False),
        ("u1", "NVDA", False),
    }
    assert (await _users(pool))["u1"] == (True, None, 3)
    assert isinstance(out, WaitOn)


async def test_ac29_a_holder_without_a_strategy_is_not_snapshotted(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(held={"u1": ["MSFT"], "u3": ["AAPL"]})
    await _run(pool, portfolio, ingest)
    assert all(u != "u3" for u, _, _ in await _universe(pool))
    assert "u3" not in await _users(pool)
    assert all(r.user_id != "u3" for _, r, _ in portfolio.of("ListPositions"))


async def test_ac30_system_signals_are_stored_once_under_system(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    await _strategy(pool, "u2", "s2")
    portfolio, ingest = _doubles(system=["NVDA"])
    out, _ = await _run(pool, portfolio, ingest)
    assert await _universe(pool) == {("system", "NVDA", False)}
    assert await _view(pool, "u1") == {"NVDA"}
    assert await _view(pool, "u2") == {"NVDA"}
    assert isinstance(out, WaitOn)
    assert {c.kind for c in out.children} == {SHARD_KIND}


async def test_ac67_an_active_strategy_benchmark_is_a_snapshot_symbol(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1", definition=_bench("SPY"))
    portfolio, ingest = _doubles()
    out, _ = await _run(pool, portfolio, ingest)
    assert await _universe(pool) == {("benchmark", "SPY", False)}
    assert "benchmark" not in await _users(pool)
    assert await _view(pool, "u1") == set()
    assert isinstance(out, WaitOn) and len(out.children) == 1


async def test_ac68_benchmarks_are_normalized_and_unreadable_rows_skipped(data_stage_pg, caplog):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s-qqq", definition=_bench("qqq "))
    await _strategy(pool, "u1", "s-iwm", active=False, definition=_bench("IWM"))
    await _strategy(pool, "u2", "s-bad", definition={"components": "x"})
    await _strategy(pool, "system", "s-sys", definition=_bench("DIA"))
    portfolio, ingest = _doubles()
    with caplog.at_level(logging.WARNING, logger="app.jobs.data_stage"):
        out, _ = await _run(pool, portfolio, ingest)
    assert {s for u, s, _ in await _universe(pool) if u == "benchmark"} == {"QQQ"}
    assert isinstance(out, WaitOn) and len(out.children) == 1
    warns = [
        r.getMessage()
        for r in caplog.records
        if r.getMessage().startswith("data stage: unreadable strategy definition")
    ]
    assert len(warns) == 1 and "s-bad" in warns[0]


async def test_ac41_a_pass2_job_does_not_add_a_new_benchmark(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1", definition=_bench("SPY"))
    portfolio, ingest = _doubles()
    await _run(pool, portfolio, ingest)
    await _strategy(pool, "u1", "s2", definition=_bench("XLK"))
    await _run(pool, portfolio, ingest, epoch=EPOCH2)
    assert {s for u, s, _ in await _universe(pool) if u == "benchmark"} == {"SPY"}


async def test_ac31_no_owner_succeeds_and_writes_the_system_marker(data_stage_pg):
    pool = data_stage_pg
    portfolio, ingest = _doubles()
    out, _ = await _run(pool, portfolio, ingest)
    assert out == Succeeded()
    assert await _users(pool) == {"system": (True, None, 0)}


async def test_ac44_a_failed_read_before_the_last_attempt_raises_and_writes_nothing(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(watch={"u1": _down()})
    with pytest.raises(Exception):  # noqa: B017 — any transient error
        await _run(pool, portfolio, ingest, attempts=1)
    assert await _universe(pool) == set()
    assert await _users(pool) == {}


async def test_ac3_the_last_attempt_records_a_failed_user_and_stores_the_rest(
    data_stage_pg, metric_reader
):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    await _strategy(pool, "u2", "s2")
    portfolio, ingest = _doubles(watch={"u1": _down(), "u2": ["MSFT"]})
    await _run(pool, portfolio, ingest, attempts=5)
    assert await _universe(pool) == {("u2", "MSFT", False)}
    users = await _users(pool)
    assert users["u1"] == (False, "watchlist", 0)
    assert users["u2"] == (True, None, 1)
    name = "analysis.data_stage.snapshot_users"
    assert metric_sum(metric_reader, name, outcome="ok") == 2  # u2 and system
    assert metric_sum(metric_reader, name, outcome="failed") == 1


async def test_ac62_the_read_budget_records_budget_for_users_not_fully_read(
    data_stage_pg, monkeypatch
):
    pool = data_stage_pg
    monkeypatch.setattr(data_stage, "READ_BUDGET_S", 0.2)
    for u in ("u0", "u1", "u2"):
        await _strategy(pool, u, f"s-{u}")

    async def stall():
        await asyncio.sleep(5)

    portfolio, ingest = _doubles(held={"u0": ["AAPL"]})
    base = portfolio._routes["ListPositions"]
    portfolio._routes["ListPositions"] = lambda u, r: stall() if r.user_id == "u1" else base(u, r)
    await _run(pool, portfolio, ingest, attempts=5)
    users = await _users(pool)
    assert users["u0"] == (True, None, 1)
    assert users["u1"] == (False, "budget", 0)
    assert users["u2"] == (False, "budget", 0)
    assert await _universe(pool) == {("u0", "AAPL", True)}


async def test_a_failed_system_read_on_the_last_attempt_marks_only_system(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(watch={"u1": ["MSFT"]}, system=_down())
    await _run(pool, portfolio, ingest, attempts=5)
    users = await _users(pool)
    assert users["system"] == (False, "system_signals", 0)
    assert users["u1"] == (True, None, 1)


async def test_ac40_the_kill_switch_writes_nothing_and_calls_nothing(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(watch={"u1": ["MSFT"]})
    out, _ = await _run(
        pool, portfolio, ingest, settings=_settings(**{"pipeline.data_stage_enabled": False})
    )
    assert out == Succeeded()
    assert await _users(pool) == {} and await _universe(pool) == set()
    assert portfolio.calls == [] and ingest.calls == []


async def test_ac41_with_the_marker_present_a_pass2_job_reads_nothing(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(watch={"u1": ["MSFT"]})
    await _run(pool, portfolio, ingest)
    before = await _universe(pool)
    portfolio2, ingest2 = _doubles(watch={"u1": ["AAPL"]})
    out, _ = await _run(pool, portfolio2, ingest2, epoch=EPOCH2)
    assert portfolio2.calls == [] and ingest2.calls == []
    assert await _universe(pool) == before
    assert isinstance(out, WaitOn)


async def test_a_crashed_attempts_partial_rows_are_replaced(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    await pool.execute(
        "INSERT INTO analysis.data_stage_universe VALUES ($1, 'u1', 'STALE', false)", S
    )
    portfolio, ingest = _doubles(watch={"u1": ["MSFT"]})
    await _run(pool, portfolio, ingest)
    assert await _universe(pool) == {("u1", "MSFT", False)}


async def test_the_park_creates_one_shard_per_500_symbols(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(watch={"u1": [f"S{i:04d}" for i in range(1200)]})
    out, _ = await _run(pool, portfolio, ingest)
    assert isinstance(out, WaitOn)
    assert [(c.kind, c.subject, c.epoch) for c in out.children] == [
        (SHARD_KIND, str(k), EPOCH1) for k in range(3)
    ]


@pytest.mark.parametrize("epoch", ["2026-11-27", "2026-11-27#0", "2026-11-27#5", "x#1"])
async def test_a_malformed_epoch_is_permanent(data_stage_pg, epoch):
    portfolio, ingest = _doubles()
    with pytest.raises(PermanentJobError):
        await _run(data_stage_pg, portfolio, ingest, epoch=epoch)


async def test_the_snapshot_write_at_scale_ends_with_the_marker(data_stage_pg):
    pool = data_stage_pg
    users = [f"u{i:03d}" for i in range(100)]
    for u in users:
        await _strategy(pool, u, f"s-{u}")
    portfolio, ingest = _doubles(watch={u: [f"S{i:04d}" for i in range(1000)] for u in users})
    job = _job(pool)
    seen = []

    async def after_block():
        seen.append(await pool.fetchval("SELECT count(*) FROM analysis.data_stage_users"))

    job.after_block = after_block
    handler = make_universe_handler(_settings(), portfolio=portfolio, ingest=ingest)
    out = await handler(job)
    assert await pool.fetchval("SELECT count(*) FROM analysis.data_stage_universe") == 100_000
    # blocks: 8 retention, marker check, owners, 20 snapshot chunks, the marker, the park read
    assert job.blocks == [*[30] * 8, 5, 5, *[30] * 20, 30, 5]
    assert seen[:-2] == [0] * (len(seen) - 2) and seen[-2] == 101
    assert isinstance(out, WaitOn) and len(out.children) == 2


async def test_a_woken_universe_job_succeeds_without_a_read(data_stage_pg):
    portfolio, ingest = _doubles()
    out, job = await _run(data_stage_pg, portfolio, ingest, wait_round=1)
    assert out == Succeeded()
    assert job.blocks == [] and portfolio.calls == [] and ingest.calls == []


async def test_every_read_carries_one_identity_and_the_attempts_trace(data_stage_pg):
    pool = data_stage_pg
    await _strategy(pool, "u1", "s1")
    await _strategy(pool, "u2", "s2")
    portfolio, ingest = _doubles(watch={"u1": ["MSFT"]})
    await _run(pool, portfolio, ingest)
    calls = portfolio.calls + ingest.calls
    assert len(calls) == 7  # system signals, then 3 reads per owner
    traces = set()
    for _, _, md in calls:
        assert [k for k, _ in md].count("x-user-id") == 1
        assert [k for k, _ in md].count("x-trace-id") == 1
        assert "x-access-scope" not in dict(md)
        traces.add(dict(md)["x-trace-id"])
    assert len(traces) == 1
    system = [md for _, r, md in ingest.calls if r.scope == ingest_pb2.SIGNAL_SCOPE_SYSTEM]
    assert dict(system[0])["x-user-id"] == "system"


# --- pass-1 retention (Steps 20+21, design.md § 4, D-20, D-35) --------------------------------

OLD = date(2026, 10, 20)  # S − 38 d
KEPT = date(2026, 10, 29)  # S − 29 d
_SESSION_TABLES = (
    "symbol_coverage",
    "symbol_bar",
    "data_stage_finality",
    "data_stage_universe",
    "data_stage_users",
    "data_stage_runs",
)


async def _seed_session(pool, day):
    await pool.execute(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "fail_reason, fundamentals_state) VALUES ('AAPL', $1, 'r', 1, 'fetch_failed', 'rpc', "
        "'fresh')",
        day,
    )
    await pool.execute(
        "INSERT INTO analysis.symbol_bar (symbol, session_date, run_id) VALUES ('AAPL', $1, 'r')",
        day,
    )
    await pool.execute(
        "INSERT INTO analysis.data_stage_finality (session_date, symbol, result) "
        "VALUES ($1, 'AAPL', 'unavailable')",
        day,
    )
    await pool.execute(
        "INSERT INTO analysis.data_stage_universe VALUES ($1, 'old', 'AAPL', false)", day
    )
    await pool.execute(
        "INSERT INTO analysis.data_stage_users VALUES ($1, 'system', true, NULL, 0)", day
    )
    await pool.execute(
        "INSERT INTO analysis.data_stage_runs (session_date, closed_at, day_start, day_end, "
        "delay_minutes, pass, pass_created_at) VALUES ($1::date, "
        "$1::date::timestamptz + interval '21 hours', $1::date::timestamptz, "
        "$1::date::timestamptz + interval '1 day', 30, 1, now())",
        day,
    )


async def _count(pool, table, day):
    return await pool.fetchval(
        f"SELECT count(*) FROM analysis.{table} WHERE session_date = $1", day
    )


async def test_ac36_pass1_prunes_session_rows_below_the_horizon(data_stage_pg):
    pool = data_stage_pg
    await _seed_session(pool, OLD)
    await _seed_session(pool, KEPT)
    portfolio, ingest = _doubles()
    await _run(pool, portfolio, ingest, settings=_settings(**{"pipeline.retention_days": 7}))
    for table in _SESSION_TABLES:
        assert await _count(pool, table, OLD) == 0, table
        assert await _count(pool, table, KEPT) == 1, table


async def test_a_pass2_job_prunes_nothing(data_stage_pg):
    pool = data_stage_pg
    await _seed_session(pool, OLD)
    portfolio, ingest = _doubles()
    await _run(pool, portfolio, ingest, epoch=EPOCH2)
    for table in _SESSION_TABLES:
        assert await _count(pool, table, OLD) == 1, table


async def test_the_session_horizon_is_max_30_and_retention_days(data_stage_pg):
    pool = data_stage_pg
    await _seed_session(pool, OLD)
    portfolio, ingest = _doubles()
    await _run(pool, portfolio, ingest, settings=_settings(**{"pipeline.retention_days": 60}))
    for table in _SESSION_TABLES:
        assert await _count(pool, table, OLD) == 1, table


async def test_holes_and_filings_have_their_own_horizons(data_stage_pg):
    pool = data_stage_pg
    await pool.execute(
        "INSERT INTO analysis.symbol_bar_hole VALUES "
        "('OLD', '2024-01-02', '2024-11-26', '2024-12-01'), "
        "('NEW', '2024-01-02', '2024-11-28', '2024-12-01')"
    )
    await pool.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES "
        "('OLD', '2025-11-26'), ('NEW', '2025-11-28')"
    )
    portfolio, ingest = _doubles()
    await _run(pool, portfolio, ingest)
    holes = await pool.fetch("SELECT symbol FROM analysis.symbol_bar_hole")
    filings = await pool.fetch("SELECT symbol FROM analysis.symbol_filings_check")
    assert [r["symbol"] for r in holes] == ["NEW"]
    assert [r["symbol"] for r in filings] == ["NEW"]


async def test_the_kill_switch_prunes_nothing(data_stage_pg):
    pool = data_stage_pg
    await _seed_session(pool, OLD)
    portfolio, ingest = _doubles()
    await _run(
        pool, portfolio, ingest, settings=_settings(**{"pipeline.data_stage_enabled": False})
    )
    for table in _SESSION_TABLES:
        assert await _count(pool, table, OLD) == 1, table


async def _old_universe_rows(pool, n):
    await pool.execute(
        "INSERT INTO analysis.data_stage_universe "
        "SELECT $1, 'old', 'S' || g, false FROM generate_series(1, $2::int) g",
        OLD,
        n,
    )


async def test_retention_self_stops_after_one_batch_then_snapshots(data_stage_pg, monkeypatch):
    pool = data_stage_pg
    monkeypatch.setattr(data_stage, "RETENTION_SELF_STOP_S", 0)
    monkeypatch.setattr(data_stage, "RETENTION_BATCH", 2)
    await pool.execute(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "fail_reason, fundamentals_state) SELECT 'S' || g, $1, 'r', 1, 'fetch_failed', 'rpc', "
        "'fresh' FROM generate_series(1, 5) g",
        OLD,
    )
    await _old_universe_rows(pool, 5)
    await _strategy(pool, "u1", "s1")
    portfolio, ingest = _doubles(watch={"u1": ["MSFT"]})
    out, _ = await _run(pool, portfolio, ingest)
    assert await _count(pool, "symbol_coverage", OLD) == 3  # one batch of 2
    assert await _count(pool, "data_stage_universe", OLD) == 5  # stopped before this table
    assert await _universe(pool) == {("u1", "MSFT", False)}
    assert isinstance(out, WaitOn)


async def test_retention_deletes_every_batch(data_stage_pg, monkeypatch):
    pool = data_stage_pg
    monkeypatch.setattr(data_stage, "RETENTION_BATCH", 2)
    await _old_universe_rows(pool, 5)
    portfolio, ingest = _doubles()
    await _run(pool, portfolio, ingest)
    assert await _count(pool, "data_stage_universe", OLD) == 0
