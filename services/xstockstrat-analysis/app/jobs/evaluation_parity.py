"""Feature 369 parity report: the projection versus the live loop and the legacy readiness cache."""

import json
import logging
import math
import time
import uuid
from datetime import UTC, datetime

from app import telemetry
from app.engine.job_graph import Succeeded
from app.engine.live_loop import strategy_symbols
from app.engine.universe_reads import UniverseReadError, drain_watchlist
from app.handlers.servicer import _row_to_strategy_definition, blend_strategy_id
from app.identity import is_real_owner, owner_metadata
from app.jobs.evaluation import parse_session_epoch
from app.repositories.strategies import _to_dict
from app.services.evaluator import _empty_readiness

log = logging.getLogger(__name__)

# Fixed invariants (design.md § 10), not config keys.
PARITY_DB_BUDGET_S = 30
PARITY_PAGE = 5000
PARITY_BUDGET_S = 300
PARITY_DETAIL_LIMIT = 100
PARITY_TOLERANCE = 1e-8
DRAIN_TIMEOUT_S = 10

_BOOTED_AT = datetime.now(UTC)

_PROVES = (
    "On final daily bars, for pairs in the same state, how often the new path decides the live "
    "loop's transition; readiness equality on input-equivalent rows."
)
_CANNOT_PROVE = (
    "Intraday transitions on a forming bar, throttled alerts, pairs the live loop never reached, "
    "live state after a restart, readiness on rows whose legacy value was computed after New York "
    "midnight following the session, or anything about opportunities."
)

_EXISTS_SQL = "SELECT 1 FROM analysis.evaluation_parity WHERE session_date = $1"
_PREV_SQL = (
    "SELECT report FROM analysis.evaluation_parity WHERE session_date < $1 "
    "ORDER BY session_date DESC LIMIT 1"
)

_STAMP = "((({c}) + interval '6 hours') AT TIME ZONE 'America/New_York')::date"

_PAGE_SQL = f"""
WITH c AS (
  SELECT DISTINCT ON (user_id, strategy_id, symbol) user_id, strategy_id, symbol, failure,
         decision, in_position, inputs_differ, def_fingerprint, bar_epoch, first_bar_time,
         entry_readiness, exit_readiness
    FROM analysis.strategy_eval_results
   WHERE bar_date = $1 AND (user_id, strategy_id, symbol) > ($2, $3, $4)
   ORDER BY user_id, strategy_id, symbol, computed_at, fingerprint
   LIMIT $5)
SELECT c.*, s.strategy_id IS NOT NULL AS has_strategy, s.display_name, s.active,
       s.live_enabled, s.definition_json,
       cd.last_entry_at, cd.last_exit_at,
       {_STAMP.format(c="cd.last_entry_at")} AS entry_session,
       {_STAMP.format(c="cd.last_exit_at")} AS exit_session,
       EXISTS (SELECT 1 FROM analysis.data_stage_universe x
                WHERE x.session_date = $1 AND x.symbol = c.symbol
                  AND x.user_id IN (c.user_id, 'system')) AS in_snapshot,
       COALESCE((SELECT bool_or(x.held) FROM analysis.data_stage_universe x
                  WHERE x.session_date = $1 AND x.symbol = c.symbol
                    AND x.user_id = c.user_id), false) AS held,
       (SELECT jsonb_agg(jsonb_build_object(
                 'rule', rc.rule, 'readiness', rc.readiness_json,
                 'comparable', COALESCE(rc.computed_at >= b.created_at, false)
                   AND rc.bar_epoch = c.bar_epoch
                   AND rc.computed_at - interval '400 days' <= c.first_bar_time)
               ORDER BY rc.rule)
          FROM analysis.readiness_cache rc
          LEFT JOIN analysis.symbol_bar b ON b.symbol = c.symbol AND b.session_date = $1
         WHERE rc.user_id = c.user_id AND rc.strategy_id = c.strategy_id
           AND rc.symbol = c.symbol AND rc.def_fingerprint = c.def_fingerprint) AS legacy
  FROM c
  LEFT JOIN analysis.strategies s ON s.user_id = c.user_id AND s.strategy_id = c.strategy_id
  LEFT JOIN analysis.strategy_cooldowns cd
         ON cd.user_id = c.user_id AND cd.strategy_id = c.strategy_id AND cd.symbol = c.symbol
 ORDER BY c.user_id, c.strategy_id, c.symbol
"""

_INSERT_SQL = (
    "INSERT INTO analysis.evaluation_parity (session_date, report) VALUES ($1, $2::jsonb) "
    "ON CONFLICT DO NOTHING RETURNING session_date"
)

_TRANSITION_REASONS = ("stamp", "inputs", "membership", "drain")
_READINESS_REASONS = ("inputs", "window")


def _close(a, b) -> bool:
    if a is None or b is None:
        return a is None and b is None
    return math.isclose(a, b, rel_tol=PARITY_TOLERANCE, abs_tol=0.0)


def readiness_equal(new: dict, legacy: dict) -> bool:
    """Design § 7: counts, flags and leaf shape equal; values within relative PARITY_TOLERANCE."""
    a = new or _empty_readiness("")
    b = legacy or _empty_readiness("")
    if (a.get("passing_conditions"), a.get("total_conditions")) != (
        b.get("passing_conditions"),
        b.get("total_conditions"),
    ):
        return False
    if bool(a.get("formula_unreadable", False)) != bool(b.get("formula_unreadable", False)):
        return False
    if not _close(a.get("conviction"), b.get("conviction")):
        return False
    la, lb = a.get("conditions") or [], b.get("conditions") or []
    if len(la) != len(lb):
        return False
    for x, y in zip(la, lb, strict=True):
        if (x.get("state"), x.get("fn")) != (y.get("state"), y.get("fn")):
            return False
        if not _close(x.get("threshold"), y.get("threshold")):
            return False
        if not _close(x.get("lhs_value"), y.get("lhs_value")):
            return False
    return True


def live_coverage(definition, symbol, *, held, in_snapshot, in_watchlist, blend_id) -> str:
    """The live loop's coverage of a pair: ``covered``, ``not_covered`` or ``undecidable``."""
    if blend_id and definition.strategy_id == blend_id:
        return "not_covered"
    sym = symbol.strip().upper()
    denied = {s.strip().upper() for s in definition.denied_symbols}
    allowlist = {s.strip().upper() for s in strategy_symbols(definition)}
    if allowlist:
        if (sym in allowlist and sym not in denied) or (held and sym in denied):
            return "covered"
        return "not_covered"
    if held:
        return "covered"
    if sym in denied:
        return "not_covered"
    if definition.signal_eligible and in_snapshot:
        return "covered"
    if in_watchlist:
        return "covered" if in_snapshot else "undecidable"
    return "undecidable" if in_snapshot else "not_covered"


def _live_after(cooldown) -> bool:
    entry, exit_ = cooldown.get("last_entry_at"), cooldown.get("last_exit_at")
    return entry is not None and (exit_ is None or entry > exit_)


def classify_transition(row, cooldown, coverage, session) -> tuple[str, str | None]:
    """Design § 7 transition bucket of one candidate pair: ``(bucket, not_comparable reason)``."""
    if row.get("inputs_differ") or row.get("failure") == "formula_unreadable":
        return "not_comparable", "inputs"
    if coverage == "not_covered":
        return "new_only", None
    if coverage == "undecidable":
        return "not_comparable", "membership"
    if coverage == "drain":
        return "not_comparable", "drain"
    entry_s, exit_s = cooldown.get("entry_session"), cooldown.get("exit_session")
    if any(s is not None and s > session for s in (entry_s, exit_s)):
        return "not_comparable", "stamp"
    if entry_s == session and exit_s == session:
        return "not_comparable", "stamp"
    live_t = "entry" if entry_s == session else "exit" if exit_s == session else "neither"
    live_after = _live_after(cooldown)
    live_before = (not live_after) if live_t != "neither" else live_after
    new_after = bool(row["in_position"])
    new_before = (not new_after) if row["decision"] in ("entry", "exit") else new_after
    if live_before == new_before:
        return ("match" if live_t == row["decision"] else "mismatch"), None
    return ("reconverged" if live_after == new_after else "carried"), None


def live_transition(cooldown, session) -> str:
    """The live loop's transition on ``session`` from its stamps."""
    if cooldown.get("entry_session") == session:
        return "entry"
    if cooldown.get("exit_session") == session:
        return "exit"
    return "neither"


def _loads(value):
    return json.loads(value) if isinstance(value, str) else value


class _Counts:
    def __init__(self):
        self.transitions = {b: 0 for b in ("match", "mismatch", "carried", "reconverged")}
        self.transitions["new_only"] = 0
        self.t_reasons = dict.fromkeys(_TRANSITION_REASONS, 0)
        self.r_compared = 0
        self.r_mismatching = 0
        self.r_reasons = dict.fromkeys(_READINESS_REASONS, 0)
        self.t_details: list[str] = []
        self.r_details: list[str] = []
        self.t_details_total = 0

    def report(self, session, booted_at, restarted, truncated) -> dict:
        t = dict(self.transitions)
        t["aligned"] = t["match"] + t["mismatch"]
        t["not_comparable"] = dict(self.t_reasons)
        return {
            "session_date": session.isoformat(),
            "transitions": t,
            "readiness": {
                "compared": self.r_compared,
                "mismatching": self.r_mismatching,
                "not_comparable": dict(self.r_reasons),
            },
            "booted_at": booted_at.isoformat(),
            "restarted_since_prev_report": restarted,
            "truncated": truncated,
            "proves": _PROVES,
            "cannot_prove": _CANNOT_PROVE,
        }

    def record(self):
        for bucket, n in self.transitions.items():
            if n:
                telemetry.record_evaluation_parity("transition", bucket, n)
        nc = sum(self.t_reasons.values())
        if nc:
            telemetry.record_evaluation_parity("transition", "not_comparable", nc)
        if self.r_compared - self.r_mismatching:
            telemetry.record_evaluation_parity(
                "readiness", "match", self.r_compared - self.r_mismatching
            )
        if self.r_mismatching:
            telemetry.record_evaluation_parity("readiness", "mismatch", self.r_mismatching)
        rnc = sum(self.r_reasons.values())
        if rnc:
            telemetry.record_evaluation_parity("readiness", "not_comparable", rnc)


def _needs_watchlist(definition, held, in_snapshot, blend_id) -> bool:
    """A pair whose coverage changes with the current watchlist."""
    kw = {"held": held, "in_snapshot": in_snapshot, "blend_id": blend_id}
    return live_coverage(definition, "X", in_watchlist=False, **kw) != live_coverage(
        definition, "X", in_watchlist=True, **kw
    )


def make_parity_handler(settings, *, portfolio, cfg, monotonic=time.monotonic, booted_at=None):
    """The ``evaluation.parity`` job: one bounded report per closed session (design § 7)."""
    boot = booted_at or _BOOTED_AT

    async def drain(owner, trace):
        if not is_real_owner(owner):
            return None
        try:
            return await drain_watchlist(
                portfolio,
                [*owner_metadata(owner), ("x-trace-id", trace)],
                timeout=DRAIN_TIMEOUT_S,
            )
        except UniverseReadError:
            return None

    async def handler(job):
        session = parse_session_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        started = monotonic()
        async with job.db(PARITY_DB_BUDGET_S) as conn:
            if await conn.fetchval(_EXISTS_SQL, session):
                return Succeeded()
            prev = await conn.fetchval(_PREV_SQL, session)
        prev = _loads(prev) or {}
        restarted = bool(prev) and prev.get("booted_at") not in (None, boot.isoformat())
        blend_id = blend_strategy_id(cfg)
        trace = uuid.uuid4().hex
        watchlists: dict[str, set | None] = {}
        counts = _Counts()
        cursor = ("", "", "")
        truncated = False
        while True:
            async with job.db(PARITY_DB_BUDGET_S) as conn:
                rows = await conn.fetch(_PAGE_SQL, session, *cursor, PARITY_PAGE)
            if rows:
                last = rows[-1]
                cursor = (last["user_id"], last["strategy_id"], last["symbol"])
            pairs = []
            for r in rows:
                if not r["has_strategy"]:
                    continue
                if r["failure"] is not None and r["failure"] != "formula_unreadable":
                    continue
                definition = _row_to_strategy_definition(_to_dict(r))
                pairs.append((r, definition))
                if (
                    r["active"]
                    and r["live_enabled"]
                    and r["user_id"] not in watchlists
                    and _needs_watchlist(definition, r["held"], r["in_snapshot"], blend_id)
                ):
                    watchlists[r["user_id"]] = await drain(r["user_id"], trace)
            for r, definition in pairs:
                _compare(counts, r, definition, session, watchlists, blend_id)
            if len(rows) < PARITY_PAGE:
                break
            if monotonic() - started >= PARITY_BUDGET_S:
                truncated = True
                break
        report = counts.report(session, boot, restarted, truncated)
        async with job.db(PARITY_DB_BUDGET_S) as conn:
            inserted = await conn.fetchval(_INSERT_SQL, session, json.dumps(report))
        if inserted is None:
            return Succeeded()
        log.info("evaluation parity report: %s", json.dumps(report, sort_keys=True))
        for line in counts.t_details + counts.r_details:
            log.warning("evaluation parity mismatch: %s", line)
        counts.record()
        return Succeeded()

    return handler


def _compare(counts, r, definition, session, watchlists, blend_id):
    cooldown = {k: r[k] for k in ("last_entry_at", "last_exit_at", "entry_session", "exit_session")}
    if not (r["active"] and r["live_enabled"]):
        counts.transitions["new_only"] += 1
    else:
        drained = watchlists.get(r["user_id"], set())
        kw = {"held": r["held"], "in_snapshot": r["in_snapshot"], "blend_id": blend_id}
        if drained is None:
            off = live_coverage(definition, r["symbol"], in_watchlist=False, **kw)
            on = live_coverage(definition, r["symbol"], in_watchlist=True, **kw)
            coverage = off if off == on else "drain"
        else:
            coverage = live_coverage(
                definition, r["symbol"], in_watchlist=r["symbol"] in drained, **kw
            )
        bucket, reason = classify_transition(dict(r), cooldown, coverage, session)
        if bucket == "not_comparable":
            counts.t_reasons[reason] += 1
        else:
            counts.transitions[bucket] += 1
        if bucket == "mismatch" and len(counts.t_details) < PARITY_DETAIL_LIMIT:
            counts.t_details.append(
                f"aspect=transition user={r['user_id']} strategy={r['strategy_id']} "
                f"symbol={r['symbol']} bar_date={session.isoformat()} "
                f"live={live_transition(cooldown, session)} new={r['decision']}"
            )
    inputs = r["inputs_differ"] or r["failure"] == "formula_unreadable"
    for legacy in _loads(r["legacy"]) or []:
        if inputs:
            counts.r_reasons["inputs"] += 1
            continue
        if not legacy["comparable"]:
            counts.r_reasons["window"] += 1
            continue
        new = _loads(r[f"{legacy['rule']}_readiness"]) or {}
        old = _loads(legacy["readiness"]) or {}
        counts.r_compared += 1
        if readiness_equal(new, old):
            continue
        counts.r_mismatching += 1
        if len(counts.r_details) < PARITY_DETAIL_LIMIT:
            counts.r_details.append(
                f"aspect=readiness user={r['user_id']} strategy={r['strategy_id']} "
                f"symbol={r['symbol']} bar_date={session.isoformat()} rule={legacy['rule']} "
                f"live={json.dumps(old, sort_keys=True)} new={json.dumps(new, sort_keys=True)}"
            )
