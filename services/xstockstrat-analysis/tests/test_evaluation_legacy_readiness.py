"""Feature 385 readiness parity aspect (design § 5b, § 5c)."""

import asyncio
import hashlib
import json
from datetime import date

import pytest

from app.engine.job_graph import JobGraphSettings
from app.engine.legacy_readiness_port import InputsUnknown, Redraw
from app.handlers.servicer import _definition_fingerprint
from app.jobs import evaluation_legacy_readiness as module
from app.jobs.evaluation import LEGACY_READINESS_KIND
from app.jobs.evaluation_legacy_readiness import Pair, draw, make_legacy_readiness_handler
from tests.conftest import StageJob, seed_result, seed_session, seed_strategy, snapshot_watcher

pytestmark = pytest.mark.real_pg

S = date(2026, 12, 16)


def _readiness(conviction=0.5, fn="crosses_above"):
    return {
        "conviction": conviction,
        "passing_conditions": 1,
        "total_conditions": 2,
        "conditions": [{"fn": fn, "state": "PASS", "threshold": 0.0, "lhs_value": 1.0}],
    }


def _hash_order(strategy_id, symbols, user_id="u1"):
    return sorted(
        symbols,
        key=lambda s: hashlib.sha256(f"{S}|{user_id}|{strategy_id}|{s}".encode()).hexdigest(),
    )


# ── draw ──────────────────────────────────────────────────────────────────────────


def _pair(strategy_id, symbol, fn):
    return Pair("u1", strategy_id, symbol, "entry", _readiness(fn=fn), (fn,))


def test_ac18_the_sample_is_deterministic_and_covers_every_stratum():
    fns = ("crosses_above", "less_than", "greater_than")
    pairs = [_pair(f"s{i % 5}", f"T{i:03d}", fns[i % 3]) for i in range(400)]

    first, second = draw(pairs, S), draw(list(reversed(pairs)), S)

    assert first == second and len(first) == 100
    strata = {(p.strategy_id, p.fns[0]) for p in pairs}
    assert strata == {(p.strategy_id, p.fns[0]) for p in first}


def test_ac26_the_round_robin_reaches_100_with_two_strata():
    sma = [_pair("sma-cross", f"A{i:03d}", "crosses_above") for i in range(120)]
    rsi = [_pair("rsi-dip", f"B{i:02d}", "less_than") for i in range(20)]

    sample = draw(sma + rsi, S)

    taken_rsi = [p.symbol for p in sample if p.strategy_id == "rsi-dip"]
    taken_sma = [p.symbol for p in sample if p.strategy_id == "sma-cross"]
    assert len(sample) == 100 and len(taken_rsi) == 20 and len(taken_sma) == 80
    assert taken_rsi == _hash_order("rsi-dip", [p.symbol for p in rsi])
    assert taken_sma == _hash_order("sma-cross", [p.symbol for p in sma])[:80]
    assert draw(rsi + sma, S) == sample


# ── handler (real PostgreSQL) ─────────────────────────────────────────────────────


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


class FakePort:
    """``inputs`` maps strategy id → bool or exception; ``outcomes`` maps symbol → a readiness
    dict, an exception, or ``"hang"``; every other symbol returns its stored readiness."""

    def __init__(self, stored, *, inputs=None, outcomes=None):
        self.stored, self.inputs, self.outcomes = stored, inputs or {}, outcomes or {}
        self.computed, self.has_inputs_calls = [], []

    async def has_inputs(self, user_id, definition, trace):
        self.has_inputs_calls.append(definition.strategy_id)
        value = self.inputs.get(definition.strategy_id, False)
        if isinstance(value, BaseException):
            raise value
        return value

    async def compute(self, user_id, definition, symbol, rule, **kw):
        value = self.outcomes.get(symbol, self.stored.get(symbol))
        if value == "hang":
            await asyncio.sleep(1)
        if isinstance(value, BaseException):
            raise value
        self.computed.append(symbol)
        return value


async def _seed(pool, strategy_id, symbols, *, readiness=None, definition=None, stale=False):
    definition = definition if definition is not None else {"note": strategy_id}
    await seed_strategy(pool, "u1", strategy_id, definition)
    fingerprint = "old" if stale else _definition_fingerprint(definition)
    stored = {}
    for sym in symbols:
        r = (readiness or {}).get(sym, _readiness())
        stored[sym] = r
        await seed_result(
            pool, "u1", strategy_id, sym, S, def_fingerprint=fingerprint, entry_readiness=r
        )
    return stored


async def _session(pool):
    await seed_session(pool, S, users=["u1"], universe=[], bars=[], eval_done_age_s=60)


async def _run(pool, port, settings=None):
    handler = make_legacy_readiness_handler(settings or _settings(), port=port)
    job = StageJob(pool, kind=LEGACY_READINESS_KIND, subject="global", epoch=S.isoformat())
    return await handler(job)


async def _report(pool, aspect="readiness"):
    row = await pool.fetchrow(
        "SELECT counts, report FROM analysis.evaluation_legacy_parity "
        "WHERE session_date = $1 AND aspect = $2",
        S,
        aspect,
    )
    return None if row is None else (row["counts"], json.loads(row["report"]))


async def test_ac19_a_finality_adjusted_symbol_is_not_comparable(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", ["AAPL", "MSFT"])
    await evaluation_pg.execute(
        "INSERT INTO analysis.data_stage_finality (session_date, symbol, result, open, high, low, "
        "close, volume) VALUES ($1, 'AAPL', 'adjusted', 1, 1, 1, 1, 1)",
        S,
    )
    port = FakePort(stored)

    await _run(evaluation_pg, port)

    counts, report = await _report(evaluation_pg)
    assert report["buckets"] == {"not_comparable.finality": 1}
    assert (report["compared"], report["mismatches"]) == (1, 0)
    assert port.computed == ["MSFT"] and counts is False


async def test_ac20_a_readiness_mismatch_is_unexplained(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", ["AAPL"], readiness={"AAPL": _readiness(0.62)})
    port = FakePort(stored, outcomes={"AAPL": _readiness(0.61)})

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert (report["mismatches"], report["unexplained"]) == (1, 1)
    assert report["details"][0]["legacy"]["conviction"] == 0.61


async def test_ac32_a_benchmark_failure_redraws_from_the_stratum(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "bench-rel", ["AAPL", "MSFT"])
    first, second = _hash_order("bench-rel", ["AAPL", "MSFT"])
    port = FakePort(stored, outcomes={first: Redraw("benchmark")})

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert port.computed == [second]
    assert (report["compared"], report["redraws"]) == (1, 1)
    assert report["redraw_reasons"] == {"benchmark": 1}


async def test_ac39_changed_definitions_and_inputs_strategies_are_not_sampled(evaluation_pg):
    await _session(evaluation_pg)
    await _seed(evaluation_pg, "sma-cross", ["AAPL", "MSFT"], stale=True)
    await _seed(evaluation_pg, "fund-blend", ["XOM"])
    port = FakePort({}, inputs={"fund-blend": True})

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert report["buckets"] == {"not_comparable.definition": 2, "not_comparable.inputs": 1}
    assert report["compared"] == 0 and port.computed == []


async def test_an_unknown_formula_read_is_inputs_not_no_inputs(evaluation_pg):
    await _session(evaluation_pg)
    await _seed(evaluation_pg, "formula-strat", ["AAPL", "MSFT"])
    port = FakePort({}, inputs={"formula-strat": InputsUnknown()})

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert report["buckets"] == {"not_comparable.inputs": 2}
    assert port.has_inputs_calls == ["formula-strat"]


async def test_ac40_bars_fundamentals_and_timeout_each_redraw(evaluation_pg, monkeypatch):
    await _session(evaluation_pg)
    symbols = ["AAPL", "MSFT", "NVDA", "AMD"]
    stored = await _seed(evaluation_pg, "sma-cross", symbols)
    monkeypatch.setattr(module, "PER_PAIR_S", 0.05)
    port = FakePort(
        stored,
        outcomes={"AAPL": Redraw("bars"), "MSFT": Redraw("fundamentals"), "NVDA": "hang"},
    )

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert port.computed == ["AMD"]
    assert (report["compared"], report["redraws"]) == (1, 3)
    assert report["redraw_reasons"] == {"bars": 1, "fundamentals": 1, "timeout": 1}


async def test_ac41_systemic_failure_truncates_only_the_readiness_row(evaluation_pg):
    await _session(evaluation_pg)
    symbols = [f"T{i:03d}" for i in range(110)]
    await _seed(evaluation_pg, "sma-cross", symbols)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, report) "
        "VALUES ($1, 'opportunity', true, '{\"kept\": 1}')",
        S,
    )
    port = FakePort({}, outcomes={s: Redraw("bars") for s in symbols})

    await _run(evaluation_pg, port)

    counts, report = await _report(evaluation_pg)
    assert report["truncated"] is True and counts is False
    assert report["redraws"] == 100
    assert await _report(evaluation_pg, "opportunity") == (True, {"kept": 1})


async def test_ac43_evaluation_off_writes_nothing(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", ["AAPL"])

    await _run(evaluation_pg, FakePort(stored), settings=_settings(enabled=False))

    assert await _report(evaluation_pg) is None


async def test_ac53_an_empty_benchmark_pair_is_compared_without_redraw(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "bench-rel", ["AAPL"])

    await _run(evaluation_pg, FakePort(stored))

    _counts, report = await _report(evaluation_pg)
    assert (report["compared"], report["redraws"], report["mismatches"]) == (1, 0, 0)
    assert report["per_strategy"] == {"u1/bench-rel": 1}
    assert report["per_fn"] == {"crosses_above": 1}


async def test_ac54_removed_overrides_are_definition_not_inputs(evaluation_pg):
    await _session(evaluation_pg)
    await _seed(evaluation_pg, "sector-mom", ["AAPL"], stale=True)
    port = FakePort({}, inputs={"sector-mom": True})

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert report["buckets"] == {"not_comparable.definition": 1}
    assert port.has_inputs_calls == []


async def test_a_retry_after_the_row_exists_writes_nothing(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", ["AAPL"])
    await _run(evaluation_pg, FakePort(stored))
    port = FakePort(stored)

    await _run(evaluation_pg, port)

    assert port.computed == []
