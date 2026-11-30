"""Feature 369: ``list_active_for_owners`` on a real PostgreSQL."""

import json
from datetime import UTC, datetime, timedelta

import pytest

from app.repositories.strategies import list_active_for_owners

pytestmark = pytest.mark.real_pg

_T0 = datetime(2026, 11, 27, 12, tzinfo=UTC)


@pytest.fixture
async def strategies_pg(data_stage_pg):
    await data_stage_pg.execute(
        "ALTER TABLE analysis.strategies "
        "ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now()"
    )
    rows = [
        ("u2", "b", True, 0),
        ("u1", "z", True, 1),
        ("u1", "a", True, 2),
        ("u1", "y", True, 1),
        ("u1", "off", False, 0),
        ("u3", "c", True, 0),
    ]
    for user_id, strategy_id, active, minutes in rows:
        await data_stage_pg.execute(
            "INSERT INTO analysis.strategies "
            "(user_id, strategy_id, display_name, active, definition_json, created_at) "
            "VALUES ($1, $2, $2, $3, $4::jsonb, $5)",
            user_id,
            strategy_id,
            active,
            json.dumps({"strategy_id": strategy_id}),
            _T0 + timedelta(minutes=minutes),
        )
    yield data_stage_pg


async def test_returns_the_active_rows_of_the_owners_in_order(strategies_pg):
    async with strategies_pg.acquire() as conn:
        got = await list_active_for_owners(["u1", "u2"], conn=conn)
    assert [(r["user_id"], r["strategy_id"]) for r in got] == [
        ("u1", "y"),
        ("u1", "z"),
        ("u1", "a"),
        ("u2", "b"),
    ]
    assert got[0]["definition_json"] == {"strategy_id": "y"}


async def test_an_empty_owner_list_returns_nothing(strategies_pg):
    async with strategies_pg.acquire() as conn:
        assert await list_active_for_owners([], conn=conn) == []
