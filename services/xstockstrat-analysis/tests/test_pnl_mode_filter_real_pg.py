"""The trading-mode filter of the two P&L reads against a real PostgreSQL (``local_pg``): feature
390 @AC-56 / @AC-97, and the typed ``$n::text`` mode parameter on a real server."""

import re
from datetime import UTC, datetime, timedelta
from pathlib import Path

import asyncpg
import pytest

from app.repositories.pnl_pattern_samples import PnLPatternSamplesRepository
from app.repositories.pnl_positions import PnLPositionsRepository
from tests.conftest import LIVE_MODE, PAPER_MODE

pytestmark = pytest.mark.real_pg

_MIGRATIONS = Path(__file__).resolve().parent.parent / "migrations"
_TABLE_RE = r"CREATE TABLE IF NOT EXISTS analysis\.{table} \(.*?\n\);"
_FEES_RE = re.compile(r"ALTER TABLE analysis\.pnl_positions\s+ADD COLUMN IF NOT EXISTS .*?;", re.S)
_T0 = datetime(2026, 1, 1, tzinfo=UTC)
_NET = {LIVE_MODE: 100.0, PAPER_MODE: -300.0}


def _ddl():
    base = (_MIGRATIONS / "016_order_snapshots_pnl_patterns.up.sql").read_text()
    tables = [
        re.search(_TABLE_RE.format(table=t), base, re.S)
        for t in ("pnl_positions", "pnl_pattern_samples")
    ]
    fees = _FEES_RE.search((_MIGRATIONS / "021_pnl_positions_fees_total.up.sql").read_text())
    assert all(tables) and fees is not None
    return [m.group(0) for m in (*tables, fees)]


async def _seeded(dsn, user):
    """A pool with ``user``'s closed AAPL positions: one live (+100.00), one paper (-300.00) and
    one stored with no mode, each with one ``rsi_14`` sample."""
    pool = await asyncpg.create_pool(dsn, min_size=1, max_size=1, statement_cache_size=0)
    await pool.execute("CREATE SCHEMA IF NOT EXISTS analysis")
    for stmt in _ddl():
        await pool.execute(stmt)
    for mode, pnl in (*_NET.items(), ("", 7.0)):
        position_id = f"{user}-{mode or 'none'}"
        await pool.execute(
            "INSERT INTO analysis.pnl_positions (position_id, user_id, account_id, symbol,"
            " trading_mode, strategy_id, opened_at, closed_at, realized_pnl)"
            " VALUES ($1, $2, 'acct-1', 'AAPL', $3, 's-1', $4, $5, $6)",
            position_id,
            user,
            mode,
            _T0 - timedelta(days=1),
            _T0,
            pnl,
        )
        await pool.execute(
            "INSERT INTO analysis.pnl_pattern_samples (symbol, strategy_id, factor_name,"
            " factor_type, indicator_value, realized_pnl, closed_at, position_id)"
            " VALUES ('AAPL', 's-1', 'rsi_14', 'indicator', 55, $1, $2, $3)",
            pnl,
            _T0,
            position_id,
        )
    return pool


_WINDOW = {"start": _T0 - timedelta(hours=1), "end": _T0 + timedelta(hours=1)}


@pytest.mark.parametrize("mode", [LIVE_MODE, PAPER_MODE])
@pytest.mark.parametrize("window", [{}, _WINDOW], ids=["no-window", "window"])
async def test_attribution_rows_come_from_one_mode(local_pg, mode, window):
    user = f"attr-{mode}-{len(window)}"
    pool = await _seeded(local_pg, user)
    try:
        rows = await PnLPositionsRepository(pool).list_closed_for_attribution(
            user_id=user, trading_mode=mode, **window
        )
        assert [(r["position_id"], float(r["realized_pnl"])) for r in rows] == [
            (f"{user}-{mode}", _NET[mode])
        ]
    finally:
        await pool.close()


_NARROWED = {
    "strategy_id": "s-1",
    "from_ts": _T0 - timedelta(hours=1),
    "to_ts": _T0 + timedelta(hours=1),
}


@pytest.mark.parametrize("mode", [LIVE_MODE, PAPER_MODE])
@pytest.mark.parametrize("narrowed", [{}, _NARROWED], ids=["symbol-only", "narrowed"])
async def test_pattern_samples_come_from_one_mode(local_pg, mode, narrowed):
    user = f"samples-{mode}-{len(narrowed)}"
    pool = await _seeded(local_pg, user)
    try:
        rows = await PnLPatternSamplesRepository(pool).query(
            user_id=user, symbol="AAPL", trading_mode=mode, **narrowed
        )
        assert [(r["factor_name"], float(r["realized_pnl"])) for r in rows] == [
            ("rsi_14", _NET[mode])
        ]
    finally:
        await pool.close()
