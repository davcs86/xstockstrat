"""Feature 385 projection opportunity builder (design.md § 3; 381 § 4.2 rules 1–7)."""

import inspect
from datetime import date, timedelta

import pytest
from gen.analysis.v1 import analysis_pb2
from google.protobuf.descriptor import FieldDescriptor

from app.engine import projection_opportunities as module
from app.engine.projection_opportunities import projection_opportunities
from app.handlers.servicer import _row_to_strategy_definition
from app.jobs.evaluation_parity import live_coverage
from tests.conftest import seed_result, seed_session, seed_strategy

pytestmark = pytest.mark.real_pg

S = date(2026, 12, 16)
BLEND = "blend"
ENTER = analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER
REDUCE = analysis_pb2.OPPORTUNITY_ACTION_TAG_REDUCE


def _trace(passing, total, conviction):
    return {
        "conviction": conviction,
        "passing_conditions": passing,
        "total_conditions": total,
        "conditions": [],
    }


def _definition(*, allowlist=(), denied=(), signal_eligible=False):
    d = {"denied_symbols": list(denied), "signal_eligible": signal_eligible}
    if allowlist:
        d["signal_params"] = {"symbols": list(allowlist)}
    return d


async def _session(pool, universe=(), *, session=S, users=("u1",), snapshotted=None, done=True):
    await seed_session(
        pool,
        session,
        users=list(users),
        universe=list(universe),
        bars=[],
        snapshotted=snapshotted,
        eval_done_age_s=0 if done else None,
    )


async def _signal(pool, user, symbol, conviction, direction="buy", *, headline="h", fund=False):
    await pool.execute(
        "INSERT INTO analysis.data_stage_signals (session_date, user_id, symbol, best_conviction, "
        "best_direction, best_headline, fundsignal) VALUES ($1, $2, $3, $4, $5, $6, $7)",
        S,
        user,
        symbol,
        conviction,
        direction,
        headline,
        fund,
    )


async def _bind(pool, user, symbol, strategy_id):
    await pool.execute(
        "INSERT INTO analysis.data_stage_bindings (session_date, user_id, symbol, strategy_id) "
        "VALUES ($1, $2, $3, $4)",
        S,
        user,
        symbol,
        strategy_id,
    )


async def _build(pool, user="u1", session=S, *, blend_enabled=True):
    async with pool.acquire() as conn:
        return await projection_opportunities(
            user,
            session,
            conn=conn,
            blend_id=BLEND,
            blend_enabled=blend_enabled,
            retention_days=7,
        )


def _by_symbol(rows):
    return {r.symbol: r for r in rows}


async def test_ac12_bound_pair_kept_and_unattributed_pair_dropped(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", False), ("u1", "IBM", False)])
    await seed_strategy(pool, "u1", "sma-cross", _definition())
    await _bind(pool, "u1", "AAPL", "sma-cross")
    await seed_result(pool, "u1", "sma-cross", "AAPL", S)
    await seed_result(pool, "u1", "sma-cross", "IBM", S)

    rows = await _build(pool)

    assert [(r.strategy_id, r.symbol, r.session_date) for r in rows] == [
        ("sma-cross", "AAPL", "2026-12-16")
    ]
    assert rows[0].key == "u1|AAPL|sma-cross"
    source = inspect.getsource(module)
    assert "Stub" not in source and "grpc" not in source


async def test_ac14_held_exit_fires_reduce_and_unheld_buy_enters(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", True), ("u1", "TSLA", False)])
    await seed_strategy(pool, "u1", "s1", _definition(signal_eligible=True), live_enabled=True)
    await _signal(pool, "u1", "TSLA", 0.8)
    await seed_result(pool, "u1", "s1", "AAPL", S, exit_readiness=_trace(2, 2, 0.9))
    await seed_result(pool, "u1", "s1", "TSLA", S, entry_readiness=_trace(1, 3, 0.4))

    rows = _by_symbol(await _build(pool))

    assert rows["AAPL"].action == REDUCE
    assert "position" in rows["AAPL"].provenance
    assert rows["AAPL"].signal_confidence is None
    assert rows["TSLA"].action == ENTER
    assert rows["TSLA"].signal_confidence == 0.8
    assert (rows["TSLA"].passing_conditions, rows["TSLA"].total_conditions) == (1, 3)


async def test_ac15_truncated_system_snapshot_keeps_blend_row_unverified(evaluation_pg):
    pool = evaluation_pg
    await _session(pool)
    await pool.execute(
        "UPDATE analysis.data_stage_users SET signals_truncated = true "
        "WHERE session_date = $1 AND user_id = 'system'",
        S,
    )
    await seed_strategy(pool, "u1", BLEND, _definition(), live_enabled=True)
    await seed_result(pool, "u1", BLEND, "XOM", S)

    rows = await _build(pool)

    assert [(r.symbol, r.blend_unverified) for r in rows] == [("XOM", True)]


async def test_ac16_session_date_is_the_served_rows_session(evaluation_pg):
    pool = evaluation_pg
    earlier = S - timedelta(days=1)
    await _session(pool, [("u1", "AAPL", False)], session=earlier)
    await seed_strategy(pool, "u1", "s1", _definition())
    await pool.execute(
        "INSERT INTO analysis.data_stage_bindings (session_date, user_id, symbol, strategy_id) "
        "VALUES ($1, 'u1', 'AAPL', 's1')",
        earlier,
    )
    await seed_result(pool, "u1", "s1", "AAPL", earlier)

    rows = await _build(pool, session=earlier)

    assert [r.session_date for r in rows] == ["2026-12-15"]
    field = analysis_pb2.Opportunity.DESCRIPTOR.fields_by_name["session_date"]
    assert (field.number, field.type) == (26, FieldDescriptor.TYPE_STRING)


async def test_ac28_unheld_bound_sell_signal_enters(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "NFLX", False)])
    await seed_strategy(pool, "u1", "s1", _definition())
    await _bind(pool, "u1", "NFLX", "s1")
    await _signal(pool, "u1", "NFLX", 0.7, "sell")
    await seed_result(pool, "u1", "s1", "NFLX", S)

    (row,) = await _build(pool)

    assert (row.symbol, row.action, row.best_direction) == ("NFLX", ENTER, "sell")


async def test_ac29_denied_unheld_pair_is_muted_with_zero_readiness(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "TSLA", False)])
    definition = _definition(denied=["TSLA"], signal_eligible=True)
    await seed_strategy(pool, "u1", "s1", definition, live_enabled=True)
    await _signal(pool, "u1", "TSLA", 0.9)
    await seed_result(
        pool, "u1", "s1", "TSLA", S, entry_denied="deny_list", entry_readiness=_trace(3, 4, 0.6)
    )

    (row,) = await _build(pool)

    assert row.muted is True
    assert row.provenance == ("denied",)
    assert (row.passing_conditions, row.total_conditions, row.conviction) == (0, 0, 0.0)


async def test_ac31_blend_row_follows_blend_enabled_and_system_fundsignal(evaluation_pg):
    pool = evaluation_pg
    await _session(pool)
    await seed_strategy(pool, "u1", BLEND, _definition(), live_enabled=True)
    await _signal(pool, "system", "XOM", 0.5, fund=True)
    await _signal(pool, "system", "CVX", 0.5, fund=True)
    await seed_result(pool, "u1", BLEND, "XOM", S)
    await seed_result(pool, "u1", BLEND, "CVX", S, entry_denied="fundamentals_unavailable")
    await seed_result(pool, "u1", BLEND, "IBM", S)

    rows = await _build(pool)

    assert [(r.symbol, r.blend_unverified) for r in rows] == [("XOM", False)]
    assert await _build(pool, blend_enabled=False) == []


async def test_ac38_allowlisted_denied_unheld_symbol_is_a_muted_row(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "TSLA", False)])
    definition = _definition(allowlist=["AAPL", "TSLA"], denied=["TSLA"])
    await seed_strategy(pool, "u1", "s1", definition, live_enabled=True)
    await _signal(pool, "u1", "TSLA", 0.6)
    await seed_result(
        pool, "u1", "s1", "TSLA", S, entry_denied="deny_list", entry_readiness=_trace(2, 2, 0.7)
    )

    (row,) = await _build(pool)

    assert (row.symbol, row.muted, row.passing_conditions, row.total_conditions) == (
        "TSLA",
        True,
        0,
        0,
    )
    parsed = _row_to_strategy_definition(
        {
            "user_id": "u1",
            "strategy_id": "s1",
            "display_name": "s1",
            "active": True,
            "definition_json": definition,
        }
    )
    coverage = live_coverage(
        parsed, "TSLA", held=False, in_snapshot=True, in_watchlist=False, blend_id=BLEND
    )
    assert coverage == "not_covered"


async def test_ac47_readiness_keys_on_snapshot_held_not_in_position(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", True)])
    await seed_strategy(pool, "u1", "s1", _definition())
    await _bind(pool, "u1", "AAPL", "s1")
    await seed_result(
        pool,
        "u1",
        "s1",
        "AAPL",
        S,
        in_position=False,
        entry_readiness=_trace(3, 4, 0.5),
        exit_readiness=_trace(1, 2, 0.25),
    )

    (row,) = await _build(pool)

    assert (row.passing_conditions, row.total_conditions, row.conviction) == (1, 2, 0.25)
    assert row.held is True


async def test_user_signal_wins_a_conviction_tie_with_the_system_signal(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", False)])
    await seed_strategy(pool, "u1", "s1", _definition())
    await _bind(pool, "u1", "AAPL", "s1")
    await _signal(pool, "u1", "AAPL", 0.6, "sell", headline="mine")
    await _signal(pool, "system", "AAPL", 0.6, "buy", headline="theirs")
    await seed_result(pool, "u1", "s1", "AAPL", S)

    (row,) = await _build(pool)

    assert (row.best_direction, row.thesis, row.signal_confidence) == ("sell", "mine", 0.6)


async def test_deferred_session_row_falls_back_and_never_serves_a_later_row(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", False), ("u1", "MSFT", False)])
    await seed_strategy(pool, "u1", "s1", _definition())
    await _bind(pool, "u1", "AAPL", "s1")
    await _bind(pool, "u1", "MSFT", "s1")
    await seed_result(pool, "u1", "s1", "AAPL", S, failure="deferred", defer_reason="budget")
    await seed_result(pool, "u1", "s1", "AAPL", S - timedelta(days=3))
    await seed_result(pool, "u1", "s1", "AAPL", S + timedelta(days=1))
    await seed_result(pool, "u1", "s1", "MSFT", S + timedelta(days=1))

    (row,) = await _build(pool)

    assert (row.symbol, row.from_fallback, row.session_date) == ("AAPL", True, "2026-12-13")
    assert (row.failure, row.defer_reason) == (None, None)


async def test_deferred_session_row_without_fallback_is_served_as_deferred(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", False)])
    await seed_strategy(pool, "u1", "s1", _definition())
    await _bind(pool, "u1", "AAPL", "s1")
    await seed_result(pool, "u1", "s1", "AAPL", S, failure="deferred", defer_reason="rpc")
    await seed_result(pool, "u1", "s1", "AAPL", S - timedelta(days=40))

    (row,) = await _build(pool)

    assert (row.failure, row.defer_reason, row.from_fallback) == ("deferred", "rpc", False)


async def test_read_session_guard_returns_nothing(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", False)], users=("u1", "u2"), snapshotted=["u1"])
    await seed_strategy(pool, "u2", "s1", _definition())
    await _bind(pool, "u2", "AAPL", "s1")
    await seed_result(pool, "u2", "s1", "AAPL", S)
    assert await _build(pool, user="u2") == []

    later = S + timedelta(days=1)
    await _session(pool, [("u1", "AAPL", False)], session=later, done=False)
    await seed_strategy(pool, "u1", "s1", _definition())
    await seed_result(pool, "u1", "s1", "AAPL", later)
    assert await _build(pool, session=later) == []


async def test_empty_strategy_id_is_never_emitted(evaluation_pg):
    pool = evaluation_pg
    await _session(pool, [("u1", "AAPL", True)])
    await seed_strategy(pool, "u1", "", _definition())
    await _bind(pool, "u1", "AAPL", "")
    await seed_result(pool, "u1", "", "AAPL", S)

    assert await _build(pool) == []
