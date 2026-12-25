"""Feature 385 read-only legacy opportunity compute (`observe_only`) and port (AC-65, AC-67)."""

import logging
from datetime import UTC, datetime, timedelta
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

import grpc

from app.engine.legacy_opportunity_port import LegacyOpportunityPort, Observation
from app.handlers import servicer
from tests.conftest import aio_rpc_error
from tests.test_analysis_servicer import _materialized_svc, _sig, _StampedComputeState, _wl
from tests.test_opportunity_rotation import (
    _META,
    _SHORTFALL,
    _UID,
    POOL,
    _compute,
    _rotation_svc,
)


def _state(cursor):
    state = _StampedComputeState(datetime.now(UTC) - timedelta(days=1))
    state._row["live_only_cursor"] = cursor
    return state


def _shape(rows):
    return sorted(
        (r["opportunity_key"], r["action"], r["conviction"], tuple(r["provenance"])) for r in rows
    )


def _shortfalls(caplog):
    return [r for r in caplog.records if _SHORTFALL in r.getMessage()]


async def test_ac65_kick_path_still_writes_the_cursor_and_logs_the_shortfall(caplog):
    state = _state("MSFT")
    svc = _rotation_svc(cycle_days=1, state=state)
    with caplog.at_level(logging.INFO, logger="app.handlers.servicer"):
        await _compute(svc)
    assert state._row["live_only_cursor"] == POOL[21]
    assert len(_shortfalls(caplog)) == 1

    rows, cursor = await _rotation_svc(state=_state("MSFT"))._compute_opportunities(_UID, _META)
    assert cursor == POOL[21] and rows


async def test_observe_only_returns_the_same_rows_and_writes_and_logs_nothing(caplog):
    state = _state("MSFT")
    svc = _rotation_svc(cycle_days=1, state=state)
    evaluator = patch.object(servicer, "StrategyEvaluator", wraps=servicer.StrategyEvaluator)
    before = int(datetime.now(UTC).timestamp())
    with caplog.at_level(logging.INFO, logger="app.handlers.servicer"), evaluator as spy:
        rows, obs = await svc._compute_opportunities(_UID, _META, observe_only=True)
    after = int(datetime.now(UTC).timestamp())

    assert isinstance(obs, Observation)
    assert not _shortfalls(caplog)
    assert spy.call_args.kwargs["component_sem"] is None
    assert state._row["live_only_cursor"] == "MSFT"
    assert svc._opportunities_repo.rows == {}
    assert obs.pool == tuple(POOL) and obs.chunk == tuple(POOL[2:22])
    assert obs.drain_degraded is False
    assert before <= obs.session_end_seconds <= after
    expected_start = (datetime.now(UTC) - timedelta(days=400)).timestamp()
    assert abs(obs.range_start - expected_start) < 60

    legacy_rows, _cursor = await _rotation_svc(state=_state("MSFT"))._compute_opportunities(
        _UID, _META
    )
    assert _shape(rows) == _shape(legacy_rows)


async def test_observation_carries_normalized_bindings_signals_and_held():
    svc = _materialized_svc(
        signals=[_sig("aapl", "buy", 0.4), _sig("AAPL", "sell", 0.7), _sig("AAPL", "buy", 0.7)],
        held=["MSFT"],
        watchlists=[_wl(bindings=[("aapl", "s")])],
    )

    _rows, obs = await svc._compute_opportunities(_UID, _META, observe_only=True)

    assert obs.bindings == frozenset({("AAPL", "s")})
    assert obs.signal_symbols == frozenset({"AAPL"})
    assert obs.best_signal == {"AAPL": (0.7, "sell")}
    assert obs.held == frozenset({"MSFT"})
    assert obs.session_end_seconds == 0
    assert obs.live_by_symbol_capped == {}


def _signal_page(token):
    return SimpleNamespace(
        signals=[_sig("AAPL", "buy", 0.5)], page=SimpleNamespace(next_page_token=token)
    )


async def test_ac67_a_failing_signal_drain_marks_the_observation_degraded():
    svc = _materialized_svc(watchlists=[_wl(bindings=[("AAPL", "s")])])
    error = aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    svc._ingest.QuerySignals = AsyncMock(side_effect=[_signal_page("p2"), error])

    _rows, obs = await svc._compute_opportunities(_UID, _META, observe_only=True)

    assert obs.drain_degraded is True
    assert obs.signal_symbols == frozenset({"AAPL"})


async def test_ac67_a_failing_watchlist_drain_marks_the_observation_degraded():
    svc = _materialized_svc(signals=[_sig("AAPL", "buy", 0.5)])
    svc._portfolio.ListWatchlists = AsyncMock(
        side_effect=aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    )

    _rows, obs = await svc._compute_opportunities(_UID, _META, observe_only=True)

    assert obs.drain_degraded is True


async def test_ac67_without_observe_only_a_failing_drain_returns_rows_and_cursor():
    svc = _materialized_svc(signals=[_sig("AAPL", "buy", 0.5)])
    svc._portfolio.ListWatchlists = AsyncMock(
        side_effect=aio_rpc_error(grpc.StatusCode.UNAVAILABLE)
    )

    rows, cursor = await svc._compute_opportunities(_UID, _META)

    assert isinstance(rows, list) and cursor is None


async def test_port_forwards_the_owner_header_trio_and_observe_only():
    svc = SimpleNamespace(_compute_opportunities=AsyncMock(return_value=([], "obs")))

    out = await LegacyOpportunityPort(svc).compute_legacy("u1", "t")

    assert out == ([], "obs")
    svc._compute_opportunities.assert_awaited_once_with(
        "u1", [("x-user-id", "u1"), ("x-trace-id", "t")], observe_only=True
    )
