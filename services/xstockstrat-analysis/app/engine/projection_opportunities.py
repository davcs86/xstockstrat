"""Feature 385 — pure-DB projection opportunity builder (381 § 4.2); not wired to any RPC."""

import json
from dataclasses import dataclass
from datetime import timedelta

from gen.analysis.v1 import analysis_pb2

from app.handlers.servicer import (
    _action_for,
    _definition_fingerprint,
    _normalize_symbol,
    _opportunity_key,
    _row_to_strategy_definition,
)
from app.identity import SYSTEM_IDENTITY
from app.repositories.strategies import _to_dict
from app.services.evaluator import _empty_readiness

FALLBACK_MIN_DAYS = 30

_GUARD_SQL = """
SELECT EXISTS (SELECT 1 FROM analysis.evaluation_runs
                WHERE session_date = $1 AND done_at IS NOT NULL)
   AND EXISTS (SELECT 1 FROM analysis.data_stage_users
                WHERE session_date = $1 AND user_id = $2 AND snapshotted)
"""

_STRATEGIES_SQL = """
SELECT user_id, strategy_id, display_name, active, live_enabled, definition_json
  FROM analysis.strategies WHERE user_id = $1 AND active
"""

_ROW_COLUMNS = """r.strategy_id, r.symbol, r.bar_date, r.failure, r.defer_reason, r.entry_denied,
       r.def_fingerprint, r.first_bar_time, r.bar_epoch, r.entry_readiness, r.exit_readiness"""

_SESSION_ROWS_SQL = f"""
SELECT DISTINCT ON (r.strategy_id, r.symbol) {_ROW_COLUMNS}
  FROM analysis.strategy_eval_results r
 WHERE r.user_id = $1 AND r.bar_date = $2 AND r.strategy_id = ANY($3::text[])
 ORDER BY r.strategy_id, r.symbol, r.computed_at, r.fingerprint
"""

_FALLBACK_ROWS_SQL = f"""
SELECT DISTINCT ON (r.strategy_id, r.symbol) {_ROW_COLUMNS}
  FROM analysis.strategy_eval_results r
  JOIN unnest($3::text[], $4::text[]) AS f(strategy_id, fp) ON f.strategy_id = r.strategy_id
 WHERE r.user_id = $1 AND r.failure IS NULL AND r.bar_date <= $2 AND r.bar_date >= $5
 ORDER BY r.strategy_id, r.symbol, r.bar_date DESC, (r.def_fingerprint = f.fp) DESC,
          r.computed_at, r.def_fingerprint
"""

_UNIVERSE_SQL = """
SELECT user_id, symbol, held FROM analysis.data_stage_universe
 WHERE session_date = $1 AND user_id IN ($2, $3)
"""

_BINDINGS_SQL = """
SELECT symbol, strategy_id FROM analysis.data_stage_bindings
 WHERE session_date = $1 AND user_id = $2
"""

_SIGNALS_SQL = """
SELECT user_id, symbol, best_conviction, best_direction, best_headline, fundsignal
  FROM analysis.data_stage_signals WHERE session_date = $1 AND user_id IN ($2, $3)
"""

_SYSTEM_USER_SQL = """
SELECT snapshotted, signals_truncated FROM analysis.data_stage_users
 WHERE session_date = $1 AND user_id = $2
"""

# The 369 row's failures served as-is; only an absent or deferred session row falls back.
_SERVED_FAILURES = (None, "evaluation_failed", "data_unavailable", "formula_unreadable")


@dataclass(frozen=True)
class ProjectionRow:
    user_id: str
    strategy_id: str
    symbol: str
    session_date: str
    action: int
    conviction: float
    passing_conditions: int
    total_conditions: int
    readiness: dict
    muted: bool
    provenance: tuple[str, ...]
    signal_confidence: float | None
    best_direction: str
    thesis: str
    blend_unverified: bool
    held: bool
    failure: str | None
    defer_reason: str | None
    def_fingerprint: str
    first_bar_time: object
    bar_epoch: int | None
    from_fallback: bool

    @property
    def key(self) -> str:
        return _opportunity_key(self.user_id, self.symbol, self.strategy_id)


def live_coverage_pre_deny(definition, symbol, *, held, in_snapshot, in_watchlist, blend_id) -> str:
    """``live_coverage`` with ``denied_symbols`` treated as empty (D-27)."""
    # Lazy: a module-level import cycles app.engine <-> app.jobs (impl-spec review W1).
    from app.jobs.evaluation_parity import live_coverage

    copy = type(definition)()
    copy.CopyFrom(definition)
    copy.ClearField("denied_symbols")
    return live_coverage(
        copy,
        symbol,
        held=held,
        in_snapshot=in_snapshot,
        in_watchlist=in_watchlist,
        blend_id=blend_id,
    )


def _decode(value) -> dict | None:
    if isinstance(value, str):
        return json.loads(value) if value else {}
    return value


def _best_signal(user_row, system_row):
    """Max conviction over the user and system rows; the user row wins a tie (D-15)."""
    if user_row is None:
        return system_row
    if system_row is None or user_row["best_conviction"] >= system_row["best_conviction"]:
        return user_row
    return system_row


async def projection_opportunities(
    user_id, session, *, conn, blend_id, blend_enabled, retention_days
) -> list[ProjectionRow]:
    """The user's projection opportunity rows for ``session`` (381 § 4.2 rules 1–7)."""
    if not await conn.fetchval(_GUARD_SQL, session, user_id):
        return []
    strategies = {}
    for r in await conn.fetch(_STRATEGIES_SQL, user_id):
        row = _to_dict(r)
        strategies[row["strategy_id"]] = (
            row,
            _row_to_strategy_definition(row),
            _definition_fingerprint(row["definition_json"]),
        )
    if not strategies:
        return []
    ids = list(strategies)
    fps = [strategies[s][2] for s in ids]
    floor = session - timedelta(days=max(FALLBACK_MIN_DAYS, retention_days))
    served = {
        (r["strategy_id"], r["symbol"]): r
        for r in await conn.fetch(_SESSION_ROWS_SQL, user_id, session, ids)
    }
    fallback = {
        (r["strategy_id"], r["symbol"]): r
        for r in await conn.fetch(_FALLBACK_ROWS_SQL, user_id, session, ids, fps, floor)
    }
    chosen = {}
    for pair in served.keys() | fallback.keys():
        s_row = served.get(pair)
        if s_row is not None and s_row["failure"] in _SERVED_FAILURES:
            chosen[pair] = (s_row, False)
        elif pair in fallback:
            chosen[pair] = (fallback[pair], True)
        else:
            chosen[pair] = (s_row, False)

    held, in_snapshot = set(), set()
    for r in await conn.fetch(_UNIVERSE_SQL, session, user_id, SYSTEM_IDENTITY):
        sym = _normalize_symbol(r["symbol"])
        in_snapshot.add(sym)
        if r["user_id"] == user_id and r["held"]:
            held.add(sym)
    bindings = {
        (_normalize_symbol(r["symbol"]), r["strategy_id"])
        for r in await conn.fetch(_BINDINGS_SQL, session, user_id)
    }
    bound_symbols = {sym for sym, _ in bindings}
    user_signals, system_signals = {}, {}
    for r in await conn.fetch(_SIGNALS_SQL, session, user_id, SYSTEM_IDENTITY):
        target = system_signals if r["user_id"] == SYSTEM_IDENTITY else user_signals
        target[_normalize_symbol(r["symbol"])] = r
    system_user = await conn.fetchrow(_SYSTEM_USER_SQL, session, SYSTEM_IDENTITY)
    fail_open = (
        system_user is None or not system_user["snapshotted"] or system_user["signals_truncated"]
    )

    out = []
    for (strategy_id, symbol), (row, from_fallback) in chosen.items():
        if strategy_id == "":
            continue
        strategy, definition, _fp = strategies[strategy_id]
        sym = _normalize_symbol(symbol)
        is_held = sym in held
        system_row = system_signals.get(sym)
        signal = _best_signal(user_signals.get(sym), system_row)
        is_blend = bool(blend_id) and strategy_id == blend_id
        live = bool(strategy["live_enabled"])
        if is_blend:
            fund = system_row is not None and system_row["fundsignal"]
            covered = live and blend_enabled and (fund or fail_open)
        else:
            coverage = live_coverage_pre_deny(
                definition,
                sym,
                held=is_held,
                in_snapshot=sym in in_snapshot,
                in_watchlist=sym in bound_symbols,
                blend_id=blend_id,
            )
            covered = live and coverage == "covered" and (is_held or signal is not None)
        if not ((sym, strategy_id) in bindings or covered):
            continue
        blend_unverified = False
        if is_blend:
            if system_row is not None:
                unavailable = row["entry_denied"] == "fundamentals_unavailable"
                if not system_row["fundsignal"] or unavailable:
                    continue
            elif fail_open:
                blend_unverified = True
            else:
                continue

        muted = row["entry_denied"] == "deny_list"
        entry = _decode(row["entry_readiness"])
        exit_ = _decode(row["exit_readiness"])
        if muted and not is_held:
            readiness = _empty_readiness(sym)
        else:
            readiness = (exit_ if is_held else entry) or _empty_readiness(sym)
        exit_fires = (
            is_held
            and bool(exit_)
            and exit_.get("total_conditions", 0) > 0
            and exit_.get("passing_conditions") == exit_.get("total_conditions")
        )
        signal_action = _action_for(signal["best_direction"], is_held) if signal else None
        if exit_fires:
            action = analysis_pb2.OPPORTUNITY_ACTION_TAG_REDUCE
        elif signal_action is not None:
            action = signal_action
        elif is_held:
            action = analysis_pb2.OPPORTUNITY_ACTION_TAG_ADD
        else:
            action = analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER
        provenance = (("position",) if is_held else ()) + (("denied",) if muted else ())
        out.append(
            ProjectionRow(
                user_id=user_id,
                strategy_id=strategy_id,
                symbol=sym,
                session_date=row["bar_date"].isoformat(),
                action=action,
                conviction=float(readiness.get("conviction") or 0.0),
                passing_conditions=int(readiness.get("passing_conditions") or 0),
                total_conditions=int(readiness.get("total_conditions") or 0),
                readiness=readiness,
                muted=muted,
                provenance=provenance,
                signal_confidence=signal["best_conviction"] if signal else None,
                best_direction=signal["best_direction"] if signal else "",
                thesis=signal["best_headline"] if signal else "",
                blend_unverified=blend_unverified,
                held=is_held,
                failure=row["failure"],
                defer_reason=row["defer_reason"],
                def_fingerprint=row["def_fingerprint"],
                first_bar_time=row["first_bar_time"],
                bar_epoch=row["bar_epoch"],
                from_fallback=from_fallback,
            )
        )
    out.sort(key=lambda r: (r.strategy_id, r.symbol))
    return out
