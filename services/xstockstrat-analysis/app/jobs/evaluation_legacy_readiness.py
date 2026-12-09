"""Feature 385 readiness parity: stored projection readiness versus legacy readiness recomputed on
stored inputs, on a stratified sample of S's evaluated pairs (design § 5b)."""

import asyncio
import hashlib
import json
import logging
import time
import uuid
from collections import Counter, deque
from dataclasses import dataclass

from app import telemetry
from app.engine.job_graph import (
    ATTEMPT_DEADLINE_S,
    HANDLER_BLOCK_CAP_S,
    STOP_GRACE_S,
    Succeeded,
)
from app.engine.legacy_readiness_port import InputsUnknown, Redraw
from app.handlers.servicer import _definition_fingerprint, _row_to_strategy_definition
from app.identity import SYSTEM_IDENTITY
from app.jobs.evaluation import parse_session_epoch
from app.jobs.evaluation_inputs import IDENTITY_KEY
from app.jobs.evaluation_legacy_report import EXISTS_SQL, write_report
from app.jobs.evaluation_parity import PARITY_DETAIL_LIMIT, readiness_equal
from app.repositories.strategies import _to_dict

log = logging.getLogger(__name__)

ASPECT = "readiness"
# Fixed invariants (design § 5b), not config keys.
PER_PAIR_S = 60
SAMPLE_SIZE = 100
REDRAW_CAP = 100
START_LIMIT_S = ATTEMPT_DEADLINE_S - STOP_GRACE_S - PER_PAIR_S - 2 * HANDLER_BLOCK_CAP_S
MIN_COMPARED = 50


def _series(identity) -> dict | None:
    if not isinstance(identity, dict):
        return None
    valid = {k: v for k, v in identity.items() if isinstance(v, dict) and "digest" in v}
    return valid or None


def identity_diff(stored, legacy) -> list:
    """Series whose digest differs or that one side lacks; empty when either side is unusable."""
    a, b = _series(stored), _series(legacy)
    if a is None or b is None:
        return []
    out = []
    for key in sorted(a.keys() | b.keys()):
        x, y = a.get(key), b.get(key)
        if x is not None and y is not None and x["digest"] == y["digest"]:
            continue
        if x is None or y is None:
            last = True
        else:
            last = (x["last_epoch"], float(x["last_close"]).hex()) != (
                y["last_epoch"],
                float(y["last_close"]).hex(),
            )
        out.append(
            {
                "series": key,
                "projection input identity (stored at evaluation)": x,
                "legacy input identity": y,
                "last_bar_differs": last,
            }
        )
    return out


_CANDIDATES_SQL = """
WITH c AS (
  SELECT DISTINCT ON (user_id, strategy_id, symbol) user_id, strategy_id, symbol, failure,
         in_position, def_fingerprint,
         CASE WHEN in_position THEN exit_readiness ELSE entry_readiness END AS readiness
    FROM analysis.strategy_eval_results
   WHERE bar_date = $1
   ORDER BY user_id, strategy_id, symbol, computed_at, fingerprint)
SELECT c.user_id, c.strategy_id, c.symbol, c.in_position, c.def_fingerprint, c.readiness,
       s.display_name, s.active, s.definition_json
  FROM c JOIN analysis.strategies s ON s.user_id = c.user_id AND s.strategy_id = c.strategy_id
 WHERE c.failure IS NULL AND s.active AND c.user_id <> $2
 ORDER BY c.user_id, c.strategy_id, c.symbol
"""
_WINDOW_SQL = "SELECT day_start, day_end FROM analysis.data_stage_runs WHERE session_date = $1"
_ADJUSTED_SQL = (
    "SELECT symbol FROM analysis.data_stage_finality "
    "WHERE session_date = $1 AND result = 'adjusted'"
)


@dataclass(frozen=True)
class Pair:
    user_id: str
    strategy_id: str
    symbol: str
    rule: str
    readiness: dict
    fns: tuple


def _fns(readiness) -> tuple:
    return tuple(sorted({c.get("fn") for c in readiness.get("conditions") or () if c.get("fn")}))


class Draw:
    """Round-robin over ``(user, strategy, fn)`` strata in ``sha256(session|user|strategy|symbol)``
    order: strata visited by their first hash, each visit takes the stratum's next untaken pair."""

    def __init__(self, pairs, session):
        hashed = sorted(
            (
                hashlib.sha256(
                    f"{session}|{p.user_id}|{p.strategy_id}|{p.symbol}".encode()
                ).hexdigest(),
                p,
            )
            for p in pairs
        )
        strata: dict = {}
        for _h, p in hashed:
            for fn in p.fns or ("",):
                strata.setdefault((p.user_id, p.strategy_id, fn), deque()).append(p)
        self._order = list(strata)  # insertion order is first-hash order
        self._queues = strata
        self._taken: set = set()
        self._turn = 0

    def next_in(self, stratum):
        queue = self._queues.get(stratum)
        while queue:
            p = queue.popleft()
            key = (p.user_id, p.strategy_id, p.symbol)
            if key not in self._taken:
                self._taken.add(key)
                return p
        return None

    def next(self):
        while self._order:
            self._turn %= len(self._order)
            stratum = self._order[self._turn]
            p = self.next_in(stratum)
            if p is None:
                self._order.pop(self._turn)
                continue
            self._turn += 1
            return stratum, p
        return None


def draw(pairs, session, n=SAMPLE_SIZE) -> list:
    """The first ``n`` pairs of the round-robin draw (no redraws)."""
    d, out = Draw(pairs, session), []
    while len(out) < n:
        nxt = d.next()
        if nxt is None:
            break
        out.append(nxt[1])
    return out


def make_legacy_readiness_handler(settings, *, port, monotonic=time.monotonic):
    """The ``evaluation.legacy_parity_readiness`` job: one report per session, next morning."""

    async def handler(job):
        session = parse_session_epoch(job.epoch)
        if not settings.evaluation_enabled():
            return Succeeded()
        started = monotonic()
        async with job.db(HANDLER_BLOCK_CAP_S) as conn:
            if await conn.fetchval(EXISTS_SQL, session, ASPECT):
                return Succeeded()
            rows = await conn.fetch(_CANDIDATES_SQL, session, SYSTEM_IDENTITY)
            window = await conn.fetchrow(_WINDOW_SQL, session)
            adjusted = {r["symbol"] for r in await conn.fetch(_ADJUSTED_SQL, session)}
        if window is None:
            log.warning(
                "legacy parity skipped: no data stage run: session=%s aspect=%s", session, ASPECT
            )
            return Succeeded()
        trace = uuid.uuid4().hex
        buckets = Counter()
        truncated = False
        strategies: dict = {}
        pairs = []
        for r in rows:
            row = _to_dict(r)
            readiness = row["readiness"]
            if isinstance(readiness, str):
                readiness = json.loads(readiness) if readiness else {}
            if not readiness:
                continue
            skey = (row["user_id"], row["strategy_id"])
            if skey not in strategies:
                strategies[skey] = {
                    "definition": _row_to_strategy_definition(row),
                    "fingerprint": _definition_fingerprint(row["definition_json"]),
                    "inputs": None,
                }
            s = strategies[skey]
            if s["fingerprint"] != row["def_fingerprint"]:
                buckets["not_comparable.definition"] += 1
                continue
            if s["inputs"] is None:
                if monotonic() - started > START_LIMIT_S:
                    truncated = True
                    break
                try:
                    async with asyncio.timeout(PER_PAIR_S):
                        s["inputs"] = await port.has_inputs(row["user_id"], s["definition"], trace)
                except (InputsUnknown, TimeoutError):
                    s["inputs"] = True
            if s["inputs"]:
                buckets["not_comparable.inputs"] += 1
                continue
            rule = "exit" if row["in_position"] else "entry"
            pairs.append(
                Pair(
                    row["user_id"],
                    row["strategy_id"],
                    row["symbol"],
                    rule,
                    readiness,
                    _fns(readiness),
                )
            )

        per_strategy = {f"{p.user_id}/{p.strategy_id}": 0 for p in pairs}
        per_fn = Counter({fn: 0 for p in pairs for fn in p.fns})
        compared = mismatches = redraws = 0
        unchecked_identity = 0
        per_strategy_bar = Counter()
        per_fn_bar = Counter()
        reasons = Counter()
        details = []
        d = Draw(pairs, session)
        taken = 0
        while not truncated and taken < SAMPLE_SIZE:
            nxt = d.next()
            if nxt is None:
                break
            stratum, p = nxt
            taken += 1
            while p is not None:
                if monotonic() - started > START_LIMIT_S:
                    truncated = True
                    break
                if p.symbol in adjusted:
                    buckets["not_comparable.finality"] += 1
                    break
                s = strategies[(p.user_id, p.strategy_id)]
                try:
                    async with asyncio.timeout(PER_PAIR_S):
                        legacy = await port.compute(
                            p.user_id,
                            s["definition"],
                            p.symbol,
                            p.rule,
                            fingerprint=s["fingerprint"],
                            strategy_id=p.strategy_id,
                            day_start=window["day_start"],
                            day_end=window["day_end"],
                            trace=trace,
                        )
                    stored = p.readiness.get(IDENTITY_KEY)
                    if _series(stored) is None:
                        unchecked_identity += 1
                    equal = readiness_equal(p.readiness, legacy)
                    if not equal and (
                        diff := identity_diff(stored, (legacy or {}).get(IDENTITY_KEY))
                    ):
                        bar = {
                            "session": session.isoformat(),
                            "user_id": p.user_id,
                            "strategy_id": p.strategy_id,
                            "symbol": p.symbol,
                            "rule": p.rule,
                            "series": diff,
                        }
                        log.warning(
                            "evaluation legacy parity bar: %s", json.dumps(bar, sort_keys=True)
                        )
                        raise Redraw("bar")
                except (Redraw, TimeoutError) as e:
                    reason = e.reason if isinstance(e, Redraw) else "timeout"
                    redraws += 1
                    reasons[reason] += 1
                    if reason == "bar":
                        buckets["not_comparable.bar"] += 1
                        per_strategy_bar[f"{p.user_id}/{p.strategy_id}"] += 1
                        for fn in p.fns:
                            per_fn_bar[fn] += 1
                    log.warning(
                        "evaluation legacy parity redraw: session=%s aspect=%s reason=%s",
                        session,
                        ASPECT,
                        reason,
                    )
                    if redraws >= REDRAW_CAP:
                        truncated = True
                        break
                    p = d.next_in(stratum)
                    continue
                compared += 1
                per_strategy[f"{p.user_id}/{p.strategy_id}"] += 1
                for fn in p.fns:
                    per_fn[fn] += 1
                if not equal:
                    mismatches += 1
                    details.append(
                        {
                            "user_id": p.user_id,
                            "strategy_id": p.strategy_id,
                            "symbol": p.symbol,
                            "rule": p.rule,
                            "projection": p.readiness,
                            "legacy": legacy,
                        }
                    )
                break

        counts = not truncated and compared >= MIN_COMPARED and mismatches == 0
        report = {
            "session": session.isoformat(),
            "aspect": ASPECT,
            "counts": counts,
            "truncated": truncated,
            "candidates": len(pairs),
            "compared": compared,
            "mismatches": mismatches,
            "unexplained": mismatches,
            "redraws": redraws,
            "redraw_reasons": dict(sorted(reasons.items())),
            "buckets": dict(sorted(buckets.items())),
            "details": details[:PARITY_DETAIL_LIMIT],
            "per_strategy": dict(sorted(per_strategy.items())),
            "per_fn": dict(sorted(per_fn.items())),
            "unchecked_identity": unchecked_identity,
            "per_strategy_bar": dict(sorted(per_strategy_bar.items())),
            "per_fn_bar": dict(sorted(per_fn_bar.items())),
            "bar_only_strategies": sorted(
                k for k, n in per_strategy_bar.items() if n and per_strategy.get(k, 0) == 0
            ),
        }
        if not await write_report(job, session, ASPECT, counts, report):
            return Succeeded()
        for detail in report["details"]:
            log.warning("evaluation legacy parity mismatch: %s", json.dumps(detail, sort_keys=True))
        results = {
            "match": compared - mismatches,
            "mismatch": mismatches,
            "not_comparable_inputs": buckets["not_comparable.inputs"],
            "not_comparable_finality": buckets["not_comparable.finality"],
            "not_comparable_definition": buckets["not_comparable.definition"],
            "not_comparable_bar": buckets["not_comparable.bar"],
            "redraw": redraws,
        }
        for result, n in results.items():
            if n:
                telemetry.record_evaluation_parity("legacy_readiness", result, n)
        return Succeeded()

    return handler
