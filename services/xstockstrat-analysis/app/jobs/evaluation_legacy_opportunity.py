"""Feature 385 opportunity parity: the legacy compute at close versus the projection (design § 5a).

C-11 exception: the one job file allowed to call the legacy port (read-only); ends with 381.
"""

import asyncio
import logging
import time
import uuid
from collections import Counter
from dataclasses import dataclass, field
from datetime import UTC, datetime, timedelta

from app import telemetry
from app.engine.job_graph import (
    ATTEMPT_DEADLINE_S,
    HANDLER_BLOCK_CAP_S,
    STOP_GRACE_S,
    Succeeded,
)
from app.engine.projection_opportunities import projection_opportunities
from app.handlers.servicer import _definition_fingerprint, _normalize_symbol, blend_strategy_id
from app.identity import SYSTEM_IDENTITY
from app.jobs.evaluation import parse_session_epoch
from app.jobs.evaluation_legacy_report import EXISTS_SQL, write_report
from app.jobs.evaluation_parity import PARITY_DETAIL_LIMIT, _close
from app.repositories.opportunities import EVALUATION_FAILED_PROVENANCE
from app.repositories.strategies import _to_dict

log = logging.getLogger(__name__)

ASPECT = "opportunity"
# Fixed invariants (design § 5a), not config keys.
PER_USER_COMPUTE_S = 300
START_LIMIT_S = ATTEMPT_DEADLINE_S - STOP_GRACE_S - PER_USER_COMPUTE_S - 4 * HANDLER_BLOCK_CAP_S
WINDOW_HOURS = 3
MIN_COMPARED = 50
MIN_RATIO = 0.8

_START_SQL = """
SELECT r.closed_at, d.done_at
  FROM analysis.evaluation_runs r
  LEFT JOIN analysis.data_stage_runs d ON d.session_date = r.session_date
 WHERE r.session_date = $1
"""
_USERS_SQL = """
SELECT user_id, snapshotted, signals_truncated FROM analysis.data_stage_users
 WHERE session_date = $1 ORDER BY user_id
"""
_STRATEGIES_SQL = """
SELECT strategy_id, active, live_enabled, created_at, definition_json
  FROM analysis.strategies WHERE user_id = $1
"""
_HELD_SQL = """
SELECT symbol FROM analysis.data_stage_universe WHERE session_date = $1 AND user_id = $2 AND held
"""
_BINDINGS_SQL = """
SELECT symbol, strategy_id FROM analysis.data_stage_bindings
 WHERE session_date = $1 AND user_id = $2
"""
_SIGNALS_SQL = """
SELECT symbol FROM analysis.data_stage_signals WHERE session_date = $1 AND user_id IN ($2, $3)
"""

_MARKERS = ("unavailable", "fundamentals_unavailable")
_UNHELD_MARKERS = ("formula_unreadable", EVALUATION_FAILED_PROVENANCE)
_IN_DENOMINATOR = (
    "not_comparable.projection_unevaluated",
    "not_comparable.fallback",
    "legacy_only.membership",
)
_LEGACY_SUM = (
    "unattributed",
    "markers",
    "compared",
    "not_comparable.rotation_carried",
    "not_comparable.definition",
    "not_comparable.held_changed",
    "not_comparable.projection_unevaluated",
    "not_comparable.fallback",
    "changed.binding_not_live",
    "legacy_only.binding_unevaluable",
    "legacy_only.membership",
    "legacy_only.signal_snapshot_diff",
    "legacy_only.binding_changed",
    "legacy_only.strategy_after_run",
)
_PROJECTION_ONLY = (
    "blend_unverified",
    "held_changed",
    "binding_changed",
    "uncapped_live",
    "rotation_not_due",
    "signal_snapshot_diff",
    "fallback",
    "other",
)
_PROJECTION_SUM = (
    "compared",
    "not_comparable.not_snapshotted",
    "not_comparable.compute_failed",
    "not_comparable.legacy_session",
    "not_comparable.rotation_carried",
    "not_comparable.definition",
    "not_comparable.held_changed",
    "not_comparable.projection_unevaluated",
    "not_comparable.fallback",
    "changed.binding_not_live",
    "paired_with_marker",
    *(f"projection_only.{r}" for r in _PROJECTION_ONLY),
)
# Telemetry result per legacy-side and projection-side bucket (design § 5c); markers carry none.
_LEGACY_RESULTS = {
    "unattributed": "unattributed",
    "not_comparable.rotation_carried": "rotation_carried",
    "not_comparable.definition": "not_comparable_definition",
    "not_comparable.held_changed": "held_changed",
    "not_comparable.projection_unevaluated": "projection_unevaluated",
    "not_comparable.fallback": "fallback",
    "changed.binding_not_live": "binding_not_live",
    "legacy_only.binding_unevaluable": "binding_unevaluable",
    "legacy_only.membership": "membership",
    "legacy_only.signal_snapshot_diff": "signal_snapshot_diff",
    "legacy_only.binding_changed": "binding_changed",
    "legacy_only.strategy_after_run": "strategy_after_run",
}
_PROJECTION_RESULTS = {
    "paired_with_marker": "paired_with_marker",
    "not_comparable.not_snapshotted": "not_snapshotted",
    "not_comparable.compute_failed": "compute_failed",
    "not_comparable.legacy_session": "legacy_session",
    **{f"projection_only.{r}": "projection_only" for r in _PROJECTION_ONLY},
}


@dataclass
class UserResult:
    legacy: Counter = field(default_factory=Counter)
    projection: Counter = field(default_factory=Counter)
    legacy_rows: int = 0
    projection_rows: int = 0
    mismatches: int = 0
    changed_action: int = 0
    details: list = field(default_factory=list)
    per_strategy: dict = field(default_factory=dict)
    per_fn: Counter = field(default_factory=Counter)
    blend_unverified: int = 0


def _legacy_view(row) -> tuple:
    readiness = row.get("readiness_json") or {}
    return (
        float(row.get("conviction") or 0.0),
        int(readiness.get("passing_conditions") or 0),
        int(readiness.get("total_conditions") or 0),
        "denied" in (row.get("provenance") or ()),
    )


def _projection_view(p) -> tuple:
    return (p.conviction, p.passing_conditions, p.total_conditions, p.muted)


def _views_equal(a, b) -> bool:
    return _close(a[0], b[0]) and a[1:] == b[1:]


def _is_marker(row, legacy_held) -> bool:
    provenance = row.get("provenance") or ()
    if any(m in provenance for m in _MARKERS):
        return True
    return not legacy_held and any(m in provenance for m in _UNHELD_MARKERS)


def _fns(readiness) -> set:
    return {c.get("fn") for c in (readiness or {}).get("conditions") or () if c.get("fn")}


def classify_user(
    user_id,
    status,
    legacy_rows,
    projection,
    obs,
    *,
    strategies,
    held,
    bindings,
    signal_symbols,
    done_at,
) -> UserResult:
    """Design § 5a buckets for one user: legacy rows and projection rows, first match wins."""
    out = UserResult(projection_rows=len(projection))
    for sid, s in strategies.items():
        if s["active"] and s["live_enabled"]:
            out.per_strategy[f"{user_id}/{sid}"] = 0
    if status != "ok":
        out.projection[f"not_comparable.{status}"] += len(projection)
        return out
    out.legacy_rows = len(legacy_rows)
    for p in projection:
        for fn in _fns(p.readiness):
            out.per_fn[fn] += 0
    by_key = {p.key: p for p in projection}
    matched = set()

    def pair(bucket, p):
        out.legacy[bucket] += 1
        if p is not None:
            matched.add(p.key)
            out.projection[bucket] += 1

    for row in legacy_rows:
        strategy_id = row["strategy_id"]
        if strategy_id == "":
            out.legacy["unattributed"] += 1
            continue
        sym = _normalize_symbol(row["symbol"])
        p = by_key.get(row["opportunity_key"])
        legacy_held = sym in obs.held
        strategy = strategies.get(strategy_id)
        if _is_marker(row, legacy_held):
            out.legacy["markers"] += 1
            if p is not None:
                matched.add(p.key)
                out.projection["paired_with_marker"] += 1
            continue
        if row.get("computed_at") is not None:
            pair("not_comparable.rotation_carried", p)
            continue
        if p is not None and strategy is not None and strategy["fingerprint"] != p.def_fingerprint:
            pair("not_comparable.definition", p)
            continue
        snapshot_held = p.held if p is not None else sym in held
        if legacy_held != snapshot_held:
            pair("not_comparable.held_changed", p)
            continue
        legacy_bound = (sym, strategy_id) in obs.bindings
        if p is None:
            if (sym in obs.signal_symbols) != (sym in signal_symbols):
                out.legacy["legacy_only.signal_snapshot_diff"] += 1
                continue
            if legacy_bound != ((sym, strategy_id) in bindings):
                out.legacy["legacy_only.binding_changed"] += 1
                continue
            if strategy is not None and done_at is not None and strategy["created_at"] > done_at:
                out.legacy["legacy_only.strategy_after_run"] += 1
                continue
        if (
            legacy_bound
            and strategy is not None
            and strategy["active"]
            and not strategy["live_enabled"]
        ):
            pair("changed.binding_not_live", p)
            continue
        if p is None:
            if legacy_bound and (strategy is None or not strategy["active"]):
                out.legacy["legacy_only.binding_unevaluable"] += 1
            else:
                out.legacy["legacy_only.membership"] += 1
            continue
        if p.failure is not None:
            pair("not_comparable.projection_unevaluated", p)
            continue
        if p.from_fallback:
            pair("not_comparable.fallback", p)
            continue
        pair("compared", p)
        key = f"{user_id}/{strategy_id}"
        if key in out.per_strategy:
            out.per_strategy[key] += 1
        for fn in _fns(p.readiness):
            out.per_fn[fn] += 1
        if int(row.get("action") or 0) != p.action:
            out.changed_action += 1
        legacy_view, projection_view = _legacy_view(row), _projection_view(p)
        if not _views_equal(legacy_view, projection_view):
            out.mismatches += 1
            out.details.append(
                {
                    "user_id": user_id,
                    "strategy_id": strategy_id,
                    "symbol": sym,
                    "legacy": dict(zip(("conviction", "passing", "total", "muted"), legacy_view)),
                    "projection": dict(
                        zip(("conviction", "passing", "total", "muted"), projection_view)
                    ),
                }
            )

    for p in projection:
        if p.blend_unverified:
            out.blend_unverified += 1
        if p.key in matched:
            continue
        reason = _projection_only_reason(p, obs, strategies, bindings, signal_symbols)
        out.projection[f"projection_only.{reason}"] += 1
    return out


def _projection_only_reason(p, obs, strategies, bindings, signal_symbols) -> str:
    sym = p.symbol
    if p.blend_unverified:
        return "blend_unverified"
    if p.held != (sym in obs.held):
        return "held_changed"
    if ((sym, p.strategy_id) in bindings) != ((sym, p.strategy_id) in obs.bindings):
        return "binding_changed"
    strategy = strategies.get(p.strategy_id)
    capped = obs.live_by_symbol_capped.get(sym)
    if (
        strategy is not None
        and strategy["live_enabled"]
        and capped is not None
        and p.strategy_id not in capped
    ):
        return "uncapped_live"
    if sym in obs.pool and sym not in obs.chunk:
        return "rotation_not_due"
    if (sym in obs.signal_symbols) != (sym in signal_symbols):
        return "signal_snapshot_diff"
    if p.from_fallback:
        return "fallback"
    return "other"


class OpportunityTotals:
    """Session totals over every user's ``UserResult`` and the report built from them."""

    def __init__(self):
        self.legacy = Counter()
        self.projection = Counter()
        self.legacy_rows = 0
        self.projection_rows = 0
        self.mismatches = 0
        self.changed_action = 0
        self.details: list = []
        self.per_strategy: dict = {}
        self.per_fn = Counter()
        self.blend_unverified = 0
        self.users = Counter()

    def add(self, status, result: UserResult) -> None:
        self.users[status] += 1
        self.legacy.update(result.legacy)
        self.projection.update(result.projection)
        self.legacy_rows += result.legacy_rows
        self.projection_rows += result.projection_rows
        self.mismatches += result.mismatches
        self.changed_action += result.changed_action
        self.details.extend(result.details)
        self.per_strategy.update(result.per_strategy)
        for fn, n in result.per_fn.items():
            self.per_fn[fn] += n
        self.blend_unverified += result.blend_unverified

    def report(self, session, *, truncated, signals_truncated) -> dict:
        compared = self.legacy["compared"]
        denominator = compared + sum(self.legacy[b] for b in _IN_DENOMINATOR)
        ratio = compared / denominator if denominator else None
        sums = {
            "legacy": sum(self.legacy[b] for b in _LEGACY_SUM) - self.legacy_rows,
            "projection": sum(self.projection[b] for b in _PROJECTION_SUM) - self.projection_rows,
        }
        for side, off in sums.items():
            if off:
                log.warning(
                    "evaluation legacy parity buckets do not add up: session=%s aspect=%s "
                    "side=%s off_by=%d",
                    session,
                    ASPECT,
                    side,
                    off,
                )
        add_up = not any(sums.values())
        counts = (
            add_up
            and not truncated
            and ratio is not None
            and ratio >= MIN_RATIO
            and compared >= MIN_COMPARED
            and self.mismatches == 0
        )
        return {
            "session": session.isoformat(),
            "aspect": ASPECT,
            "counts": counts,
            "add_up": add_up,
            "truncated": truncated,
            "legacy_rows": self.legacy_rows,
            "projection_rows": self.projection_rows,
            "legacy": dict(sorted(self.legacy.items())),
            "projection": dict(sorted(self.projection.items())),
            "compared": compared,
            "denominator": denominator,
            "ratio": ratio,
            "mismatches": self.mismatches,
            "unexplained": self.mismatches,
            "changed_action": self.changed_action,
            "details": self.details[:PARITY_DETAIL_LIMIT],
            "per_strategy": dict(sorted(self.per_strategy.items())),
            "per_fn": dict(sorted(self.per_fn.items())),
            "users": dict(sorted(self.users.items())),
            "signals_truncated": sorted(signals_truncated),
        }

    def record(self) -> None:
        results = Counter()
        compared = self.legacy["compared"]
        results["match"] = compared - self.mismatches
        results["mismatch"] = self.mismatches
        for bucket, result in _LEGACY_RESULTS.items():
            results[result] += self.legacy[bucket]
        for bucket, result in _PROJECTION_RESULTS.items():
            results[result] += self.projection[bucket]
        for result, n in results.items():
            if n:
                telemetry.record_evaluation_parity("legacy_opportunity", result, n)
        if self.blend_unverified:
            telemetry.record_opportunity_blend_unverified(self.blend_unverified)


def _legacy_session(obs, projection, session) -> bool:
    day = session.isoformat()
    evaluated = [p for p in projection if p.session_date == day and p.bar_epoch is not None]
    if obs.session_end_seconds != max((p.bar_epoch for p in evaluated), default=0):
        return True
    firsts = [p.first_bar_time.timestamp() for p in evaluated if p.first_bar_time is not None]
    return bool(firsts) and obs.range_start > min(firsts)


def make_legacy_opportunity_handler(
    settings, *, port, cfg, monotonic=time.monotonic, utc_now=lambda: datetime.now(UTC)
):
    """The ``evaluation.legacy_parity_opportunity`` job: one report per closed session."""

    async def handler(job):
        session = parse_session_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        started = monotonic()
        async with job.db(HANDLER_BLOCK_CAP_S) as conn:
            if await conn.fetchval(EXISTS_SQL, session, ASPECT):
                return Succeeded()
            run = await conn.fetchrow(_START_SQL, session)
            users = await conn.fetch(_USERS_SQL, session)
        closed_at = run["closed_at"] if run is not None else None
        if closed_at is None or utc_now() >= closed_at + timedelta(hours=WINDOW_HOURS):
            log.warning(
                "legacy parity skipped: outside window: session=%s aspect=%s", session, ASPECT
            )
            return Succeeded()
        done_at = run["done_at"]
        blend_id = blend_strategy_id(cfg)
        blend_enabled = cfg.get_bool("engine.fundamentals_blend_enabled", True)
        trace = uuid.uuid4().hex
        totals = OpportunityTotals()
        truncated = False
        for u in users:
            user_id = u["user_id"]
            if user_id == SYSTEM_IDENTITY:
                continue
            if monotonic() - started > START_LIMIT_S:
                truncated = True
                break
            if not u["snapshotted"]:
                totals.add("not_snapshotted", UserResult())
                continue
            status, legacy_rows, obs = "ok", [], None
            try:
                legacy_rows, obs = await asyncio.wait_for(
                    port.compute_legacy(user_id, trace), PER_USER_COMPUTE_S
                )
            except Exception as e:  # noqa: BLE001 — a failed legacy compute is a bucket
                log.warning(
                    "evaluation legacy parity compute failed: session=%s user=%s error=%r",
                    session,
                    user_id,
                    e,
                )
                status = "compute_failed"
            if obs is not None and obs.drain_degraded:
                status = "compute_failed"
            async with job.db(HANDLER_BLOCK_CAP_S) as conn:
                projection = await projection_opportunities(
                    user_id,
                    session,
                    conn=conn,
                    blend_id=blend_id,
                    blend_enabled=blend_enabled,
                    retention_days=settings.retention_days(),
                )
                strategy_rows = await conn.fetch(_STRATEGIES_SQL, user_id)
                held_rows = await conn.fetch(_HELD_SQL, session, user_id)
                binding_rows = await conn.fetch(_BINDINGS_SQL, session, user_id)
                signal_rows = await conn.fetch(_SIGNALS_SQL, session, user_id, SYSTEM_IDENTITY)
            if status == "ok" and _legacy_session(obs, projection, session):
                status = "legacy_session"
            strategies = {}
            for r in strategy_rows:
                d = _to_dict(r)
                d["fingerprint"] = _definition_fingerprint(d["definition_json"])
                strategies[d["strategy_id"]] = d
            result = classify_user(
                user_id,
                status,
                legacy_rows,
                projection,
                obs,
                strategies=strategies,
                held={_normalize_symbol(r["symbol"]) for r in held_rows},
                bindings={(_normalize_symbol(r["symbol"]), r["strategy_id"]) for r in binding_rows},
                signal_symbols={_normalize_symbol(r["symbol"]) for r in signal_rows},
                done_at=done_at,
            )
            totals.add(status, result)
        signals_truncated = [u["user_id"] for u in users if u["signals_truncated"]]
        report = totals.report(session, truncated=truncated, signals_truncated=signals_truncated)
        if not await write_report(job, session, ASPECT, report["counts"], report):
            return Succeeded()
        for detail in report["details"]:
            log.warning("evaluation legacy parity mismatch: %s", detail)
        totals.record()
        return Succeeded()

    return handler
