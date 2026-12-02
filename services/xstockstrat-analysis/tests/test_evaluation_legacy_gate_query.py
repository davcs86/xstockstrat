"""Feature 385 AC-13: the documented legacy parity streak query evaluates 381's merge gate."""

import re
from datetime import date, timedelta
from pathlib import Path

import pytest

pytestmark = pytest.mark.real_pg

DOC = Path(__file__).resolve().parents[1] / "docs" / "evaluation.md"
MARKER = "<!-- legacy-parity-streak-query -->"
SESSIONS = [date(2026, 12, 1) + timedelta(days=i) for i in range(11)]


def _query() -> str:
    text = DOC.read_text()
    assert MARKER in text, "the streak query marker is missing from docs/evaluation.md"
    match = re.search(r"```sql\n(.*?)```", text[text.index(MARKER) :], re.S)
    assert match, "no ```sql block follows the marker"
    return match.group(1)


async def _seed(pool):
    for s in SESSIONS:
        await pool.execute(
            "INSERT INTO analysis.evaluation_runs (session_date, pass, pass_created_at, done_at, "
            "unevaluated, closed_at) VALUES ($1, 1, now(), now(), 0, now())",
            s,
        )
        for aspect in ("opportunity", "readiness"):
            await pool.execute(
                "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, "
                "report) VALUES ($1, $2, $3, '{}')",
                s,
                aspect,
                not (s == SESSIONS[4] and aspect == "opportunity"),
            )


async def test_ac13_the_streak_query_needs_10_consecutive_counting_sessions(evaluation_pg):
    query = _query()
    await _seed(evaluation_pg)

    row = await evaluation_pg.fetchrow(query)
    assert (row["streak_sessions"], row["gate_met"]) == (6, False)
    assert (row["first_session"], row["last_session"]) == (SESSIONS[5], SESSIONS[10])

    await evaluation_pg.execute(
        "UPDATE analysis.evaluation_legacy_parity SET counts = true WHERE session_date = $1",
        SESSIONS[4],
    )
    row = await evaluation_pg.fetchrow(query)
    assert (row["streak_sessions"], row["gate_met"]) == (11, True)

    await evaluation_pg.execute(
        "DELETE FROM analysis.evaluation_legacy_parity WHERE session_date = $1 "
        "AND aspect = 'readiness'",
        SESSIONS[7],
    )
    row = await evaluation_pg.fetchrow(query)
    assert (row["streak_sessions"], row["gate_met"]) == (3, False)
