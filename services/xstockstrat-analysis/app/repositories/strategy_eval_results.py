"""Feature 369 projection reads over ``analysis.strategy_eval_results`` (design.md § 6)."""

import json
from datetime import datetime, timedelta
from zoneinfo import ZoneInfo

_NEW_YORK = ZoneInfo("America/New_York")
_ARRIVAL_WINDOW = timedelta(days=7)

_LATEST_SQL = """
SELECT DISTINCT ON (symbol) symbol, bar_date, def_fingerprint, failure, entry_readiness,
       exit_readiness, computed_at
  FROM analysis.strategy_eval_results
 WHERE user_id = $1 AND strategy_id = $2 AND symbol = ANY($3)
 ORDER BY symbol, bar_date DESC, (def_fingerprint = $4) DESC, computed_at, def_fingerprint
"""

_CAN_ARRIVE_SQL = """
WITH s AS (SELECT max(session_date) AS d FROM analysis.data_stage_users
            WHERE user_id = $1 AND snapshotted)
SELECT DISTINCT x.symbol
  FROM s JOIN analysis.data_stage_universe x ON x.session_date = s.d
 WHERE s.d >= $2
   AND x.user_id IN ($1, 'system')
   AND x.symbol = ANY($3)
   AND NOT EXISTS (SELECT 1 FROM analysis.evaluation_runs r
                    WHERE r.session_date = s.d AND r.done_at IS NOT NULL)
   AND NOT EXISTS (SELECT 1 FROM analysis.evaluation_symbols m
                    WHERE m.session_date = s.d AND m.symbol = x.symbol AND m.complete)
"""


def _decode(value):
    if isinstance(value, str):
        return json.loads(value) if value else {}
    return value


class StrategyEvalResultsRepository:
    def __init__(self, db_pool):
        self._db = db_pool

    async def latest(self, user_id, strategy_id, symbols, def_fp) -> dict[str, dict]:
        """The served row per symbol: the newest bar, then the current definition (D-28)."""
        if not symbols:
            return {}
        rows = await self._db.fetch(_LATEST_SQL, user_id, strategy_id, list(symbols), def_fp)
        out = {}
        for r in rows:
            d = dict(r)
            d["entry_readiness"] = _decode(d["entry_readiness"])
            d["exit_readiness"] = _decode(d["exit_readiness"])
            out[d["symbol"]] = d
        return out

    async def can_arrive(self, user_id, symbols, *, now: datetime) -> set[str]:
        """Symbols whose result row can still arrive (design § 6 conditions 2 to 4)."""
        if not symbols:
            return set()
        floor = now.astimezone(_NEW_YORK).date() - _ARRIVAL_WINDOW
        rows = await self._db.fetch(_CAN_ARRIVE_SQL, user_id, floor, list(symbols))
        return {r["symbol"] for r in rows}
