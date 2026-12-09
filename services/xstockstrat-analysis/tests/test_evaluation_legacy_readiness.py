"""Feature 385 readiness parity aspect (design § 5b, § 5c)."""

import asyncio
import hashlib
import json
import logging
from datetime import date

import pytest

from app.engine.job_graph import JobGraphSettings
from app.engine.legacy_readiness_port import InputsUnknown, Redraw
from app.handlers.servicer import _definition_fingerprint, _row_to_strategy_definition
from app.jobs import evaluation_legacy_readiness as module
from app.jobs.evaluation import LEGACY_READINESS_KIND
from app.jobs.evaluation_inputs import IDENTITY_KEY
from app.jobs.evaluation_legacy_readiness import (
    Pair,
    draw,
    identity_diff,
    make_legacy_readiness_handler,
)
from tests.conftest import (
    StageJob,
    daily_bars,
    eval_strategy_row,
    seed_result,
    seed_session,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_legacy_readiness_port import _port

pytestmark = pytest.mark.real_pg

S = date(2026, 12, 16)


def _readiness(conviction=0.5, fn="crosses_above", *, lhs=1.0, passing=1):
    return {
        "conviction": conviction,
        "passing_conditions": passing,
        "total_conditions": 2,
        "conditions": [{"fn": fn, "state": "PASS", "threshold": 0.0, "lhs_value": lhs}],
    }


def _ident(p_close, *, epoch=1796274000, extra=None):
    digest = hashlib.sha256(f"{epoch}|{float(p_close).hex()}\n".encode()).hexdigest()
    return {"P": {"digest": digest, "last_epoch": epoch, "last_close": p_close}, **(extra or {})}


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


def test_identity_diff_is_empty_when_either_side_is_unusable():
    x = _ident(47.49)
    assert identity_diff(None, x) == [] and identity_diff(x, "bad") == []
    assert identity_diff({"P": {"last_close": 47.49}}, x) == []
    assert identity_diff(x, _ident(47.49)) == []


def test_identity_diff_lists_differing_series_sorted_by_key():
    spy = _ident(600.0)["P"]
    stored = _ident(47.49, extra={"B:SPY": spy, "B:QQQ": {"last_close": 1.0}})
    legacy = _ident(47.17, extra={"B:SPY": spy})

    (p,) = identity_diff(stored, legacy)
    assert p["series"] == "P" and p["last_bar_differs"] is True

    one_sided = identity_diff(_ident(47.49, extra={"B:SPY": spy, "B:AAA": spy}), _ident(47.49))
    assert [d["series"] for d in one_sided] == ["B:AAA", "B:SPY"]
    assert one_sided[1]["legacy input identity"] is None
    assert one_sided[1]["last_bar_differs"] is True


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


async def _seed(
    pool,
    strategy_id,
    symbols,
    *,
    readiness=None,
    definition=None,
    stale=False,
    user_id="u1",
    session=S,
    identities=None,
):
    definition = definition if definition is not None else {"note": strategy_id}
    await seed_strategy(pool, user_id, strategy_id, definition)
    fingerprint = "old" if stale else _definition_fingerprint(definition)
    stored = {}
    for sym in symbols:
        r = (readiness or {}).get(sym, _readiness())
        stored[sym] = r
        await seed_result(
            pool,
            user_id,
            strategy_id,
            sym,
            session,
            def_fingerprint=fingerprint,
            entry_readiness=r,
            input_identity=(identities or {}).get(sym),
        )
    return stored


async def _session(pool, session=S):
    await seed_session(pool, session, users=["u1"], universe=[], bars=[], eval_done_age_s=60)


async def _run(pool, port, settings=None, session=S):
    handler = make_legacy_readiness_handler(settings or _settings(), port=port)
    job = StageJob(pool, kind=LEGACY_READINESS_KIND, subject="global", epoch=session.isoformat())
    return await handler(job)


async def _report(pool, aspect="readiness", session=S):
    row = await pool.fetchrow(
        "SELECT counts, report FROM analysis.evaluation_legacy_parity "
        "WHERE session_date = $1 AND aspect = $2",
        session,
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


# ── feature 387: input identity, the ``bar`` bucket and report-only keys ──────────

D3, D4 = date(2026, 12, 3), date(2026, 12, 4)
FREDDIE = "80880990-2b79-4d85-8761-d8d9102c2efb"


def _bar_warnings(caplog):
    prefix = "evaluation legacy parity bar: "
    return [
        json.loads(r.getMessage()[len(prefix) :])
        for r in caplog.records
        if r.getMessage().startswith(prefix)
    ]


async def test_ac1_a_mismatch_on_different_inputs_is_bar_and_redrawn(evaluation_pg, caplog):
    await _session(evaluation_pg, D3)
    stored = await _seed(
        evaluation_pg,
        "dip_buyer_vol_stop",
        ["BAC", "CRI"],
        readiness={"BAC": _readiness(fn="<", lhs=47.49), "CRI": _readiness(fn="<")},
        identities={"BAC": _ident(47.49), "CRI": _ident(10.0)},
        user_id=FREDDIE,
        session=D3,
    )
    port = FakePort(
        stored,
        outcomes={
            "BAC": {**_readiness(fn="<", lhs=47.17), IDENTITY_KEY: _ident(47.17)},
            "CRI": {**stored["CRI"], IDENTITY_KEY: _ident(10.0)},
        },
    )

    with caplog.at_level(logging.WARNING):
        await _run(evaluation_pg, port, session=D3)

    _counts, report = await _report(evaluation_pg, session=D3)
    assert (report["compared"], report["mismatches"], report["unexplained"]) == (1, 0, 0)
    assert "BAC" not in {d["symbol"] for d in report["details"]}
    assert report["buckets"]["not_comparable.bar"] == 1
    assert report["redraw_reasons"] == {"bar": 1}
    (warn,) = _bar_warnings(caplog)
    assert (warn["session"], warn["symbol"]) == ("2026-12-03", "BAC")
    (series,) = warn["series"]
    assert series["series"] == "P" and series["last_bar_differs"] is True
    assert series["projection input identity (stored at evaluation)"]["last_close"] == 47.49
    assert series["legacy input identity"]["last_close"] == 47.17


async def test_ac2_equal_inputs_that_decide_differently_stay_a_mismatch(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(
        evaluation_pg,
        "squeeze_breakout_trend",
        ["LRCX"],
        readiness={"LRCX": _readiness(passing=0)},
        identities={"LRCX": _ident(196.40)},
    )
    legacy = {**_readiness(passing=1), IDENTITY_KEY: _ident(196.40)}

    await _run(evaluation_pg, FakePort(stored, outcomes={"LRCX": legacy}))

    counts, report = await _report(evaluation_pg)
    assert (report["compared"], report["mismatches"]) == (1, 1)
    assert "not_comparable.bar" not in report["buckets"] and counts is False


async def test_ac13_differing_inputs_with_matching_readiness_are_compared(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", ["BAC"], identities={"BAC": _ident(47.49)})
    legacy = {**_readiness(), IDENTITY_KEY: _ident(47.17)}

    await _run(evaluation_pg, FakePort(stored, outcomes={"BAC": legacy}))

    _counts, report = await _report(evaluation_pg)
    assert (report["compared"], report["mismatches"]) == (1, 0)
    assert "not_comparable.bar" not in report["buckets"]
    assert "bar" not in report["redraw_reasons"]


@pytest.mark.parametrize(
    "lrcx, unchecked, mismatches, counts", [(0, 50, 0, True), (1, 51, 1, False)]
)
async def test_ac14_pairs_without_a_stored_identity_are_compared_as_under_385(
    evaluation_pg, lrcx, unchecked, mismatches, counts
):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", [f"T{i:03d}" for i in range(50)])
    outcomes = {}
    if lrcx:
        stored |= await _seed(evaluation_pg, "squeeze_breakout_trend", ["LRCX"])
        outcomes["LRCX"] = _readiness(passing=0)

    await _run(evaluation_pg, FakePort(stored, outcomes=outcomes))

    got_counts, report = await _report(evaluation_pg)
    assert (report["unchecked_identity"], report["mismatches"]) == (unchecked, mismatches)
    assert got_counts is counts and report["counts"] is counts
    assert "not_comparable.bar" not in report["buckets"]
    assert report["per_strategy_bar"] == {} and report["bar_only_strategies"] == []


async def test_ac15_a_one_sided_series_is_a_difference_and_bar_only(evaluation_pg, caplog):
    await _session(evaluation_pg)
    x, y = _ident(190.0)["P"], _ident(600.0)["P"]
    stored = await _seed(
        evaluation_pg,
        "bench-rel",
        ["AAPL"],
        readiness={"AAPL": _readiness(0.61)},
        identities={"AAPL": {"P": x, "B:SPY": y}},
    )
    legacy = {**_readiness(0.62), IDENTITY_KEY: {"P": x}}

    with caplog.at_level(logging.WARNING):
        await _run(evaluation_pg, FakePort(stored, outcomes={"AAPL": legacy}))

    _counts, report = await _report(evaluation_pg)
    assert report["buckets"]["not_comparable.bar"] == 1
    assert report["per_strategy_bar"] == {"u1/bench-rel": 1}
    assert report["per_fn_bar"] == {"crosses_above": 1}
    assert report["bar_only_strategies"] == ["u1/bench-rel"]
    assert report["per_strategy"]["u1/bench-rel"] == 0
    (warn,) = _bar_warnings(caplog)
    assert warn["series"] == [
        {
            "series": "B:SPY",
            "projection input identity (stored at evaluation)": y,
            "legacy input identity": None,
            "last_bar_differs": True,
        }
    ]


async def test_ac16_finality_is_checked_before_identity(evaluation_pg):
    await _session(evaluation_pg)
    stored = await _seed(evaluation_pg, "sma-cross", ["BAC"], identities={"BAC": _ident(47.49)})
    await evaluation_pg.execute(
        "INSERT INTO analysis.data_stage_finality (session_date, symbol, result, open, high, low, "
        "close, volume) VALUES ($1, 'BAC', 'adjusted', 1, 1, 1, 1, 1)",
        S,
    )
    port = FakePort(stored, outcomes={"BAC": {**_readiness(0.9), IDENTITY_KEY: _ident(47.17)}})

    await _run(evaluation_pg, port)

    _counts, report = await _report(evaluation_pg)
    assert report["buckets"] == {"not_comparable.finality": 1}
    assert "BAC" not in port.computed


async def test_ac12_a_close_upserted_after_evaluation_is_bar_on_the_real_port(
    evaluation_pg, caplog
):
    await _session(evaluation_pg, D3)
    px = {
        "ref_name": "px",
        "kind": "COMPONENT_KIND_BUILTIN_INDICATOR",
        "indicator": "SMA",
        "params": {"period": 1.0},
    }
    row = eval_strategy_row(
        "dip_buyer_vol_stop", "u1", components=[px], entry_rule={"fn": "<", "lhs": "px", "rhs": 50}
    )
    window = await evaluation_pg.fetchrow(
        "SELECT day_start, day_end FROM analysis.data_stage_runs WHERE session_date = $1", D3
    )
    evaluated, _ = _port({"BAC": daily_bars(D3, 2, closes=[47.17, 47.49])})
    at_evaluation = await evaluated.compute(
        "u1",
        _row_to_strategy_definition(row),
        "BAC",
        "entry",
        fingerprint="fp",
        strategy_id="dip_buyer_vol_stop",
        day_start=window["day_start"],
        day_end=window["day_end"],
        trace="t",
    )
    identity = at_evaluation.pop(IDENTITY_KEY)
    await _seed(
        evaluation_pg,
        "dip_buyer_vol_stop",
        ["BAC"],
        readiness={"BAC": at_evaluation},
        definition=row["definition_json"],
        identities={"BAC": identity},
        session=D3,
    )
    upserted, _ = _port({"BAC": daily_bars(D3, 2, closes=[46.95, 47.17])})

    with caplog.at_level(logging.WARNING):
        await _run(evaluation_pg, upserted, session=D3)

    _counts, report = await _report(evaluation_pg, session=D3)
    assert report["buckets"]["not_comparable.bar"] == 1 and report["mismatches"] == 0
    (warn,) = _bar_warnings(caplog)
    (series,) = warn["series"]
    projection = series["projection input identity (stored at evaluation)"]
    legacy = series["legacy input identity"]
    assert series["series"] == "P"
    assert projection["last_epoch"] == legacy["last_epoch"] == 1796274000
    assert (projection["last_close"], legacy["last_close"]) == (47.49, 47.17)


async def test_ac9_existing_reports_are_not_rewritten(evaluation_pg):
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, report) "
        'VALUES ($1, \'readiness\', false, \'{"session": "2026-12-03", "compared": 3}\')',
        D3,
    )
    sql = (
        "SELECT report::text FROM analysis.evaluation_legacy_parity "
        "WHERE session_date = $1 AND aspect = 'readiness'"
    )
    before = await evaluation_pg.fetchval(sql, D3)
    await _session(evaluation_pg, D4)
    stored = await _seed(evaluation_pg, "sma-cross", ["AAPL"], session=D4)

    await _run(evaluation_pg, FakePort(stored), session=D4)

    assert await evaluation_pg.fetchval(sql, D3) == before
    keys = {"unchecked_identity", "per_strategy_bar", "per_fn_bar", "bar_only_strategies"}
    _counts, old = await _report(evaluation_pg, session=D3)
    _counts, new = await _report(evaluation_pg, session=D4)
    assert not keys & old.keys() and keys <= new.keys()


async def test_a_hundred_bar_redraws_truncate(evaluation_pg):
    await _session(evaluation_pg)
    symbols = [f"T{i:03d}" for i in range(110)]
    stored = await _seed(
        evaluation_pg, "sma-cross", symbols, identities={s: _ident(1.0) for s in symbols}
    )
    legacy = {**_readiness(0.61), IDENTITY_KEY: _ident(2.0)}

    await _run(evaluation_pg, FakePort(stored, outcomes={s: legacy for s in symbols}))

    counts, report = await _report(evaluation_pg)
    assert report["truncated"] is True and counts is False
    assert report["redraw_reasons"]["bar"] == 100 == report["buckets"]["not_comparable.bar"]
